package server

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/llarco/water-sources/pkg/catalog"
	"github.com/llarco/water-sources/pkg/ingest"
)

func (s *Server) lookupByPoint(ctx context.Context, q QueryLocation) (*LookupResponse, error) {
	matches, matchType, err := s.findBoundariesForPoint(ctx, q.Lat, q.Lon)
	if err != nil {
		return nil, err
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("no covered water system boundary found near (%.5f, %.5f) — try an address in SWRCB Regions 2, 3 (Monterey Bay), or 5 (Sacramento & San Joaquin / Stockton)", q.Lat, q.Lon)
	}
	q.MatchType = matchType
	return s.buildLookupResponse(ctx, q, matches[0].PWSID, matches)
}

func (s *Server) lookupByPWSID(ctx context.Context, pwsid string) (*LookupResponse, error) {
	pwsid = strings.ToUpper(strings.TrimSpace(pwsid))
	var name string
	var lat, lon *float64
	err := s.pool.QueryRow(ctx, `
		SELECT ws.name,
			ST_Y(ST_Centroid(sb.geom)),
			ST_X(ST_Centroid(sb.geom))
		FROM water_systems ws
		LEFT JOIN service_boundaries sb ON sb.pwsid = ws.pwsid
		WHERE ws.pwsid = $1
		ORDER BY sb.area_sq_m ASC NULLS LAST
		LIMIT 1
	`, pwsid).Scan(&name, &lat, &lon)
	if err == pgx.ErrNoRows {
		return nil, fmt.Errorf("water system %q not found", pwsid)
	}
	if err != nil {
		return nil, err
	}
	q := QueryLocation{
		Input:          pwsid,
		MatchedAddress: name,
		Geocoder:       "PWSID Lookup",
		MatchType:      "pwsid",
	}
	if lat != nil && lon != nil {
		q.Lat = *lat
		q.Lon = *lon
	} else {
		q.Lat = 37.7749
		q.Lon = -122.4194
	}
	return s.buildLookupResponse(ctx, q, pwsid, nil)
}

func (s *Server) findBoundariesForPoint(ctx context.Context, lat, lon float64) ([]BoundaryMatch, string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT pwsid, water_system_name, boundary_type, verified_status, county, area_sq_m / 1e6
		FROM service_boundaries
		WHERE ST_Contains(geom, ST_SetSRID(ST_MakePoint($1, $2), 4326))
		ORDER BY
			CASE
				WHEN LOWER(boundary_type) = 'water service area' THEN 0
				WHEN LOWER(boundary_type) = 'jurisdictional area' THEN 1
				ELSE 2
			END,
			CASE WHEN LOWER(verified_status) = 'verified' THEN 0 ELSE 1 END,
			area_sq_m ASC
		LIMIT 8
	`, lon, lat)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()

	var matches []BoundaryMatch
	seen := map[string]bool{}
	for rows.Next() {
		var m BoundaryMatch
		if err := rows.Scan(&m.PWSID, &m.Name, &m.BoundaryType, &m.VerifiedStatus, &m.County, &m.AreaSqKm); err != nil {
			continue
		}
		if !seen[m.PWSID] {
			seen[m.PWSID] = true
			matches = append(matches, m)
		}
	}
	if len(matches) > 0 {
		return matches, "contains", nil
	}

	// Fallback: nearest boundary within 2.5km (helpful for waterfronts / parks / rural edges)
	// Pre-filter with geometry GiST index (~0.03 deg ≈ 3.3km) before exact geography distance.
	rows2, err := s.pool.Query(ctx, `
		SELECT pwsid, water_system_name, boundary_type, verified_status, county, area_sq_m / 1e6
		FROM service_boundaries
		WHERE ST_DWithin(geom, ST_SetSRID(ST_MakePoint($1, $2), 4326), 0.03)
		  AND ST_DWithin(geom::geography, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography, 2500)
		ORDER BY ST_Distance(geom::geography, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography) ASC
		LIMIT 5
	`, lon, lat)
	if err != nil {
		return nil, "", err
	}
	defer rows2.Close()

	for rows2.Next() {
		var m BoundaryMatch
		if err := rows2.Scan(&m.PWSID, &m.Name, &m.BoundaryType, &m.VerifiedStatus, &m.County, &m.AreaSqKm); err != nil {
			continue
		}
		if !seen[m.PWSID] {
			seen[m.PWSID] = true
			matches = append(matches, m)
		}
	}
	return matches, "nearest", nil
}

func (s *Server) buildLookupResponse(ctx context.Context, q QueryLocation, primaryPWSID string, overlapping []BoundaryMatch) (*LookupResponse, error) {
	// 1. BFS traversal over primary wholesale links (depth 0 = retailer, depth 1+ = wholesalers).
	type queueItem struct {
		pwsid string
		depth int
	}
	queue := []queueItem{{pwsid: primaryPWSID, depth: 0}}
	visited := map[string]bool{primaryPWSID: true}
	orderedPWSIDs := []string{}
	depthByPWSID := map[string]int{}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		orderedPWSIDs = append(orderedPWSIDs, cur.pwsid)
		depthByPWSID[cur.pwsid] = cur.depth

		// On-demand SDWIS enrichment if a small system wasn't pre-fetched during ingest.
		s.ensureFacilitiesLoaded(ctx, cur.pwsid)

		if cur.depth >= 3 {
			continue
		}

		// Follow primary / seasonal / interim wholesale connections (skip Emergency 'E' interties from graph expansion).
		rows, err := s.pool.Query(ctx, `
			SELECT DISTINCT seller_pwsid
			FROM wholesale_links
			WHERE buyer_pwsid = $1
			  AND seller_pwsid <> ''
			  AND UPPER(COALESCE(availability_code, 'P')) <> 'E'
			ORDER BY seller_pwsid
		`, cur.pwsid)
		if err != nil {
			continue
		}
		var sellers []string
		for rows.Next() {
			var seller string
			if rows.Scan(&seller) == nil && seller != "" {
				sellers = append(sellers, seller)
			}
		}
		rows.Close()

		for _, seller := range sellers {
			if !visited[seller] {
				visited[seller] = true
				queue = append(queue, queueItem{pwsid: seller, depth: cur.depth + 1})
			}
		}
	}

	// 2. Load full details for each water system in the chain.
	systems := make([]WaterSystemDetail, 0, len(orderedPWSIDs))
	featureFacs := map[string][]string{}
	featureTreatments := map[string]map[string]bool{}

	for _, pwsid := range orderedPWSIDs {
		sys, err := s.loadSystemDetail(ctx, pwsid, depthByPWSID[pwsid])
		if err != nil {
			continue
		}
		for _, f := range sys.Facilities {
			if f.FeatureSlug != "" {
				featureFacs[f.FeatureSlug] = append(featureFacs[f.FeatureSlug], fmt.Sprintf("%s (%s)", f.Name, sys.Name))
				if featureTreatments[f.FeatureSlug] == nil {
					featureTreatments[f.FeatureSlug] = map[string]bool{}
				}
				for _, tr := range f.Treatments {
					label := tr.Description
					if label == "" {
						label = tr.ObjectiveName
					}
					if label != "" {
						featureTreatments[f.FeatureSlug][label] = true
					}
				}
			}
		}
		systems = append(systems, *sys)
	}

	// 3. Assemble GeoJSON map layers & compute bounding box.
	layers := MapLayers{
		ServiceBoundaries:  emptyFeatureCollection(),
		GroundwaterBasin:   emptyFeatureCollection(),
		Aqueducts:          emptyFeatureCollection(),
		WaterFeatures:      emptyFeatureCollection(),
		BackgroundCanals:   emptyFeatureCollection(),
		EnvironmentalSites: emptyFeatureCollection(),
		PFASPoints:         emptyFeatureCollection(),
	}

	bbox := newBBox()
	if q.Lat != 0 && q.Lon != 0 {
		bbox.add(q.Lon, q.Lat)
	}

	// 3a. Service area boundaries for the systems in the chain
	bRows, err := s.pool.Query(ctx, `
		SELECT pwsid, water_system_name, boundary_type, verified_status, county,
			ST_AsGeoJSON(ST_SimplifyPreserveTopology(geom, 0.00015), 5),
			ST_XMin(geom), ST_YMin(geom), ST_XMax(geom), ST_YMax(geom)
		FROM service_boundaries
		WHERE pwsid = ANY($1)
	`, orderedPWSIDs)
	if err == nil {
		for bRows.Next() {
			var pwsid, name, btype, verified, county, gj string
			var x1, y1, x2, y2 float64
			if err := bRows.Scan(&pwsid, &name, &btype, &verified, &county, &gj, &x1, &y1, &x2, &y2); err != nil {
				continue
			}
			role := "wholesaler"
			if pwsid == primaryPWSID {
				role = "retailer"
				bbox.add(x1, y1)
				bbox.add(x2, y2)
			}
			layers.ServiceBoundaries.Features = append(layers.ServiceBoundaries.Features, GeoJSONFeature{
				Type:     "Feature",
				ID:       "boundary-" + pwsid,
				Geometry: json.RawMessage(gj),
				Properties: map[string]any{
					"pwsid":          pwsid,
					"name":           name,
					"boundaryType":   btype,
					"verifiedStatus": verified,
					"county":         county,
					"role":           role,
				},
			})
		}
		bRows.Close()
	}

	// 3b. Aqueducts linked to ANY system in the supply chain (plus background aqueducts)
	aRows, err := s.pool.Query(ctx, `
		SELECT slug, name, operator, system_pwsids, length_miles,
			source_name, destination_name, color, description, data_source, COALESCE(accuracy, 'approximate'),
			ST_AsGeoJSON(geom, 5),
			ST_XMin(geom), ST_YMin(geom), ST_XMax(geom), ST_YMax(geom),
			(system_pwsids && $1::text[]) AS is_matched
		FROM aqueducts
		ORDER BY is_matched DESC, accuracy DESC, length_miles DESC
	`, orderedPWSIDs)
	if err == nil {
		for aRows.Next() {
			var slug, name, op, src, dst, color, desc, dataSrc, accuracy, gj string
			var pwsids []string
			var lengthMi, x1, y1, x2, y2 float64
			var isMatched bool
			if err := aRows.Scan(&slug, &name, &op, &pwsids, &lengthMi, &src, &dst, &color, &desc, &dataSrc, &accuracy, &gj, &x1, &y1, &x2, &y2, &isMatched); err != nil {
				continue
			}
			feat := GeoJSONFeature{
				Type:     "Feature",
				ID:       "aqueduct-" + slug,
				Geometry: json.RawMessage(gj),
				Properties: map[string]any{
					"slug":            slug,
					"kind":            "aqueduct",
					"name":            name,
					"operator":        op,
					"systemPwsids":    pwsids,
					"lengthMiles":     lengthMi,
					"sourceName":      src,
					"destinationName": dst,
					"color":           color,
					"description":     desc,
					"dataSource":      dataSrc,
					"accuracy":        accuracy,
					"matched":         isMatched,
				},
			}
			if isMatched {
				layers.Aqueducts.Features = append(layers.Aqueducts.Features, feat)
				bbox.add(x1, y1)
				bbox.add(x2, y2)
			} else {
				layers.BackgroundCanals.Features = append(layers.BackgroundCanals.Features, feat)
			}
		}
		aRows.Close()
	}

	// 3c. Verified public water features (reservoirs, creeks, WTPs, disinfection, intakes, groundwater)
	fRows, err := s.pool.Query(ctx, `
		SELECT slug, name, feature_type, system_pwsids, county, watershed,
			capacity_af, capacity_mgd, elevation_ft, lat, lon, description, source_url,
			ST_AsGeoJSON(geom, 5)
		FROM water_features
		WHERE system_pwsids && $1::text[]
		ORDER BY CASE WHEN slug NOT LIKE 'dsod-%' AND slug NOT LIKE 'muni-%' THEN 0 ELSE 1 END,
			capacity_af DESC, feature_type, name
	`, orderedPWSIDs)
	if err == nil {
		for fRows.Next() {
			var slug, name, ftype, county, watershed, desc, srcURL, gj string
			var pwsids []string
			var capAF, capMGD, elevFt, lat, lon float64
			if err := fRows.Scan(&slug, &name, &ftype, &pwsids, &county, &watershed, &capAF, &capMGD, &elevFt, &lat, &lon, &desc, &srcURL, &gj); err != nil {
				continue
			}
			bbox.add(lon, lat)
			trts := make([]string, 0, len(featureTreatments[slug]))
			for t := range featureTreatments[slug] {
				trts = append(trts, t)
			}
			layers.WaterFeatures.Features = append(layers.WaterFeatures.Features, GeoJSONFeature{
				Type:     "Feature",
				ID:       "feature-" + slug,
				Geometry: json.RawMessage(gj),
				Properties: map[string]any{
					"slug":            slug,
					"kind":            "water_feature",
					"name":            name,
					"featureType":     ftype,
					"systemPwsids":    pwsids,
					"county":          county,
					"watershed":       watershed,
					"capacityAf":      capAF,
					"capacityMgd":     capMGD,
					"elevationFt":     elevFt,
					"lat":             lat,
					"lon":             lon,
					"description":     desc,
					"sourceUrl":       srcURL,
					"sdwisFacilities": featureFacs[slug],
					"treatments":      trts,
				},
			})
		}
		fRows.Close()
	}

	// Attach live CDEC reservoir storage onto matched reservoir features
	_, _, liveBySlug := s.loadLiveCDECReadings(ctx)
	if len(liveBySlug) > 0 {
		for i := range layers.WaterFeatures.Features {
			props := layers.WaterFeatures.Features[i].Properties
			if slug, ok := props["slug"].(string); ok {
				if live, exists := liveBySlug[slug]; exists {
					if live.StorageAF != nil {
						props["liveStorageAf"] = *live.StorageAF
					}
					if live.PctCapacity != nil {
						props["livePctCapacity"] = *live.PctCapacity
					}
					if live.ObsDate != "" {
						props["liveObsDate"] = live.ObsDate
					}
					props["cdecStationId"] = live.StationID
				}
			}
		}
	}

	// 3d. Public drinking-water supply wells from CA SWRCB GAMA / DDW for systems in the supply chain
	pwRows, err := s.pool.Query(ctx, `
		SELECT well_id, pwsid, well_name, county, dwr_basin, gsa_name,
			well_depth_ft, top_screen_ft, bottom_screen_ft, lat, lon, ST_AsGeoJSON(geom, 5)
		FROM public_wells
		WHERE pwsid = ANY($1)
		ORDER BY (bottom_screen_ft IS NOT NULL) DESC, well_name
		LIMIT 150
	`, orderedPWSIDs)
	if err == nil {
		for pwRows.Next() {
			var wid, pwsid, wname, county, basin, gsa, gj string
			var depth, topScr, botScr *float64
			var lat, lon float64
			if pwRows.Scan(&wid, &pwsid, &wname, &county, &basin, &gsa, &depth, &topScr, &botScr, &lat, &lon, &gj) != nil {
				continue
			}
			bbox.add(lon, lat)
			desc := "Public drinking-water supply well registered with California SWRCB Division of Drinking Water (DDW) / GAMA."
			if basin != "" {
				desc += " Pumps groundwater from the " + basin + " aquifer"
				if topScr != nil && botScr != nil && *botScr > 0 {
					desc += fmt.Sprintf(" at %.0f–%.0f ft depth", *topScr, *botScr)
				} else if depth != nil && *depth > 0 {
					desc += fmt.Sprintf(" (well depth %.0f ft)", *depth)
				}
				desc += "."
			}
			if gsa != "" {
				desc += " Managed under SGMA by " + gsa + "."
			}
			props := map[string]any{
				"slug":         "well-" + wid,
				"kind":         "water_feature",
				"name":         wname,
				"featureType":  "well",
				"systemPwsids": []string{pwsid},
				"county":       county,
				"watershed":    basin,
				"agency":       gsa,
				"lat":          lat,
				"lon":          lon,
				"description":  desc,
				"sourceUrl":    "https://gamagroundwater.waterboards.ca.gov/gama/gamamap/public/",
			}
			if topScr != nil {
				props["topScreenFt"] = *topScr
			}
			if botScr != nil {
				props["bottomScreenFt"] = *botScr
			}
			if depth != nil {
				props["wellDepthFt"] = *depth
			}
			layers.WaterFeatures.Features = append(layers.WaterFeatures.Features, GeoJSONFeature{
				Type:       "Feature",
				ID:         "well-" + wid,
				Geometry:   json.RawMessage(gj),
				Properties: props,
			})
		}
		pwRows.Close()
	}

	// 4. Nearby EPA Superfund, DoD/Military cleanup sites & EPA UCMR PFAS drinking-water detections
	envCtx, envGeo := s.loadEnvironmentalContext(ctx, q.Lat, q.Lon, orderedPWSIDs, systems)
	layers.EnvironmentalSites = envGeo

	// 5. Underlying CA DWR Bulletin 118 / SGMA Groundwater Basin (point-in-polygon + polygon geometry for lookup highlight)
	var gwBasin *GroundwaterBasinInfo
	var gb GroundwaterBasinInfo
	var gbGeoJSON string
	if err := s.pool.QueryRow(ctx, `
		SELECT basin_subbasin_number, basin_name, subbasin_name,
			sgma_priority, critically_overdrafted, is_adjudicated, legal_notes,
			ST_AsGeoJSON(ST_SimplifyPreserveTopology(geom, 0.001), 4)
		FROM groundwater_basins
		WHERE ST_Intersects(geom, ST_SetSRID(ST_Point($1, $2), 4326))
		LIMIT 1
	`, q.Lon, q.Lat).Scan(&gb.BasinNumber, &gb.BasinName, &gb.SubbasinName,
		&gb.SGMAPriority, &gb.CriticallyOverdrafted, &gb.IsAdjudicated, &gb.LegalNotes, &gbGeoJSON); err == nil {
		gwBasin = &gb
		if gbGeoJSON != "" {
			layers.GroundwaterBasin.Features = append(layers.GroundwaterBasin.Features, GeoJSONFeature{
				Type:     "Feature",
				ID:       "gw-basin-" + gb.BasinNumber,
				Geometry: json.RawMessage(gbGeoJSON),
				Properties: map[string]any{
					"basinNumber":           gb.BasinNumber,
					"basinName":             gb.BasinName,
					"subbasinName":          gb.SubbasinName,
					"sgmaPriority":          gb.SGMAPriority,
					"criticallyOverdrafted": gb.CriticallyOverdrafted,
					"isAdjudicated":         gb.IsAdjudicated,
					"legalNotes":            gb.LegalNotes,
				},
			})
		}
	}

	// 6. Relevant Water Rights (eWRIMS), Court Adjudications, SWRCB Orders, FERC, Superfund RODs & Academic Studies
	primaryRegion := ""
	if len(systems) > 0 {
		primaryRegion = systems[0].SWRCBRegionCode
	}
	legalRecords := []LegalWaterRecord{}
	lRows, err := s.pool.Query(ctx, `
		SELECT record_key, category, title, authority, year, citation, summary, url, priority_date, face_value_af
		FROM legal_water_records
		WHERE system_pwsids && $1::text[]
		   OR ($2 <> '' AND $2 = ANY(region_codes))
		ORDER BY
			CASE WHEN system_pwsids && $1::text[] THEN 0 ELSE 1 END,
			CASE category
				WHEN 'water_right' THEN 0
				WHEN 'court_order' THEN 1
				WHEN 'swrcb_order' THEN 2
				WHEN 'ferc_relicensing' THEN 3
				WHEN 'superfund_rod' THEN 4
				ELSE 5
			END,
			title
		LIMIT 10
	`, orderedPWSIDs, primaryRegion)
	if err == nil {
		for lRows.Next() {
			var lr LegalWaterRecord
			if lRows.Scan(&lr.RecordKey, &lr.Category, &lr.Title, &lr.Authority, &lr.Year,
				&lr.Citation, &lr.Summary, &lr.URL, &lr.PriorityDate, &lr.FaceValueAF) == nil {
				legalRecords = append(legalRecords, lr)
			}
		}
		lRows.Close()
	}

	if overlapping == nil {
		overlapping = []BoundaryMatch{}
	}

	return &LookupResponse{
		Query:                q,
		PrimaryPWSID:         primaryPWSID,
		OverlappingSystems:   overlapping,
		Systems:              systems,
		GroundwaterBasin:     gwBasin,
		LegalRecords:         legalRecords,
		EnvironmentalContext: envCtx,
		MapLayers:            layers,
		Bounds:               bbox.bounds(),
	}, nil
}

func (s *Server) ensureFacilitiesLoaded(ctx context.Context, pwsid string) {
	var cnt int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM facilities WHERE pwsid = $1`, pwsid).Scan(&cnt); err == nil && cnt > 0 {
		return
	}
	subCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	httpClient := &http.Client{Timeout: 8 * time.Second}
	if n, _, err := ingest.FetchAndStorePWSIDFromSDWIS(subCtx, s.pool, httpClient, pwsid); err == nil && n > 0 {
		_, _ = s.pool.Exec(subCtx, `
			UPDATE facilities f
			SET lat = wf.lat, lon = wf.lon, geom = wf.geom, feature_slug = wf.slug,
				location_source = 'catalog',
				description = CASE WHEN f.description = '' THEN wf.description ELSE f.description END
			FROM water_features wf
			WHERE f.pwsid = $1
			  AND f.pwsid = ANY(wf.system_pwsids)
			  AND EXISTS (SELECT 1 FROM unnest(wf.match_patterns) pat WHERE UPPER(f.name) LIKE '%' || UPPER(pat) || '%')
		`, pwsid)
	}
}

func (s *Server) loadSystemDetail(ctx context.Context, pwsid string, depth int) (*WaterSystemDetail, error) {
	var sys WaterSystemDetail
	sys.PWSID = pwsid
	sys.Depth = depth
	if depth == 0 {
		sys.Role = "retailer"
	} else {
		sys.Role = "wholesaler"
	}

	var risk SAFERRiskProfile
	err := s.pool.QueryRow(ctx, `
		SELECT name, county, city, regulating_agency, federal_type, owner_type,
			primary_source_code, primary_source_name, is_wholesaler,
			population, service_connections, treatment_plant_class,
			distribution_system_class, sanitary_survey_date, safer_status,
			address, phone, email, ccr_url, website_url, ear_url, dww_url, summary,
			COALESCE(water_quality_risk, ''), COALESCE(affordability_risk, ''),
			COALESCE(accessibility_risk, ''), COALESCE(tmf_risk, ''),
			COALESCE(drought_risk, ''), COALESCE(overdrafted_basin_risk, ''),
			COALESCE(economic_status, ''), calenviroscreen_score,
			COALESCE(primary_mcl_violation, ''), COALESCE(cec_risk, '')
		FROM water_systems
		WHERE pwsid = $1
	`, pwsid).Scan(
		&sys.Name, &sys.County, &sys.City, &sys.RegulatingAgency, &sys.FederalType, &sys.OwnerType,
		&sys.PrimarySourceCode, &sys.PrimarySourceName, &sys.IsWholesaler,
		&sys.Population, &sys.ServiceConnections, &sys.TreatmentPlantClass,
		&sys.DistributionSystemClass, &sys.SanitarySurveyDate, &sys.SAFERStatus,
		&sys.Address, &sys.Phone, &sys.Email, &sys.CCRURL, &sys.WebsiteURL, &sys.EARURL, &sys.DWWURL, &sys.Summary,
		&risk.WaterQualityRisk, &risk.AffordabilityRisk, &risk.AccessibilityRisk, &risk.TMFRisk,
		&risk.DroughtRisk, &risk.OverdraftedBasinRisk, &risk.EconomicStatus, &risk.CalEnviroScreenScore,
		&risk.PrimaryMCLViolation, &risk.CECRisk,
	)
	if err != nil {
		return nil, err
	}
	if risk.WaterQualityRisk != "" || risk.AffordabilityRisk != "" || risk.DroughtRisk != "" || risk.CalEnviroScreenScore != nil {
		sys.SAFERRisk = &risk
	}
	if reg := catalog.RegionForCounty(sys.County); reg != nil {
		sys.SWRCBRegionCode = reg.Code
		sys.SWRCBRegionName = reg.DisplayName
	}

	// Measured tap water quality lab results: deduplicate by analyte_code preferring
	// real CA SWRCB EDT lab results (edt:) and EPA LCR samples (lcr:) over curated CCR fallbacks (ccr:).
	sys.QualitySamples = []WaterQualitySample{}
	qRows, err := s.pool.Query(ctx, `
		SELECT DISTINCT ON (analyte_code)
			analyte_code, analyte_name, result_value, result_text, unit,
			mcl_value, phg_value, exceeds_mcl, exceeds_phg, sample_date, source
		FROM water_quality_samples
		WHERE pwsid = $1
		ORDER BY
			analyte_code,
			CASE
				WHEN sample_key LIKE 'lcr:%' THEN 0
				WHEN sample_key LIKE 'edt:%' THEN 1
				ELSE 2
			END
	`, pwsid)
	if err == nil {
		byCode := map[string]WaterQualitySample{}
		for qRows.Next() {
			var qs WaterQualitySample
			if qRows.Scan(&qs.AnalyteCode, &qs.AnalyteName, &qs.ResultValue, &qs.ResultText, &qs.Unit,
				&qs.MCLValue, &qs.PHGValue, &qs.ExceedsMCL, &qs.ExceedsPHG, &qs.SampleDate, &qs.Source) == nil {
				byCode[qs.AnalyteCode] = qs
			}
		}
		qRows.Close()
		order := []string{"DISINFECTANT", "HARDNESS", "PB90", "CU90", "ARSENIC", "NITRATE", "CR6", "TCP123", "TTHM", "HAA5", "FLUORIDE", "URANIUM", "PERCHLORATE", "MANGANESE", "IRON", "TDS"}
		seen := map[string]bool{}
		for _, code := range order {
			if qs, ok := byCode[code]; ok {
				sys.QualitySamples = append(sys.QualitySamples, qs)
				seen[code] = true
			}
		}
		for code, qs := range byCode {
			if !seen[code] {
				sys.QualitySamples = append(sys.QualitySamples, qs)
			}
		}
	}

	// Treatments grouped by facility_id
	trtsByFac := map[string][]TreatmentDetail{}
	tRows, err := s.pool.Query(ctx, `
		SELECT facility_id, treatment_id, process_code, objective_code, objective_name, description
		FROM treatments
		WHERE pwsid = $1
		ORDER BY objective_code, description
	`, pwsid)
	if err == nil {
		for tRows.Next() {
			var fid string
			var tr TreatmentDetail
			if tRows.Scan(&fid, &tr.TreatmentID, &tr.ProcessCode, &tr.ObjectiveCode, &tr.ObjectiveName, &tr.Description) == nil {
				trtsByFac[fid] = append(trtsByFac[fid], tr)
			}
		}
		tRows.Close()
	}

	// Active facilities
	sys.Facilities = []FacilityDetail{}
	fRows, err := s.pool.Query(ctx, `
		SELECT facility_id, name, facility_type_code, facility_type_name,
			water_type_code, availability_code, is_source, is_source_treated,
			seller_pwsid, seller_pws_name, lat, lon, feature_slug, description
		FROM facilities
		WHERE pwsid = $1 AND activity_code = 'A'
		ORDER BY
			CASE facility_type_code
				WHEN 'TP' THEN 0
				WHEN 'IN' THEN 1
				WHEN 'RS' THEN 2
				WHEN 'CC' THEN 3
				WHEN 'WL' THEN 4
				WHEN 'SP' THEN 5
				ELSE 6
			END,
			name
	`, pwsid)
	if err == nil {
		for fRows.Next() {
			var f FacilityDetail
			if fRows.Scan(&f.FacilityID, &f.Name, &f.TypeCode, &f.TypeName,
				&f.WaterTypeCode, &f.AvailabilityCode, &f.IsSource, &f.IsSourceTreated,
				&f.SellerPWSID, &f.SellerPWSName, &f.Lat, &f.Lon, &f.FeatureSlug, &f.Description) == nil {
				f.Treatments = trtsByFac[f.FacilityID]
				if f.Treatments == nil {
					f.Treatments = []TreatmentDetail{}
				}
				sys.Facilities = append(sys.Facilities, f)
			}
		}
		fRows.Close()
	}

	// Wholesale links (split primary vs emergency)
	sys.WholesaleLinks = []WholesaleEdge{}
	sys.EmergencyInterties = []WholesaleEdge{}
	wRows, err := s.pool.Query(ctx, `
		SELECT wl.buyer_pwsid, wl.seller_pwsid, COALESCE(ws.name, wl.seller_pwsid),
			wl.connection_name, wl.water_type_code, wl.availability_code, wl.notes, wl.source
		FROM wholesale_links wl
		LEFT JOIN water_systems ws ON ws.pwsid = wl.seller_pwsid
		WHERE wl.buyer_pwsid = $1
		ORDER BY wl.seller_pwsid, wl.connection_name
	`, pwsid)
	if err == nil {
		for wRows.Next() {
			var e WholesaleEdge
			if wRows.Scan(&e.BuyerPWSID, &e.SellerPWSID, &e.SellerName, &e.ConnectionName,
				&e.WaterTypeCode, &e.AvailabilityCode, &e.Notes, &e.Source) == nil {
				if strings.EqualFold(e.AvailabilityCode, "E") {
					sys.EmergencyInterties = append(sys.EmergencyInterties, e)
				} else {
					sys.WholesaleLinks = append(sys.WholesaleLinks, e)
				}
			}
		}
		wRows.Close()
	}

	// EAR water production breakdown: `production` holds ONLY the latest year (clean single-year mix),
	// while `productionHistory` holds all multi-year drought/wet trend rows.
	sys.Production = []ProductionSlice{}
	sys.ProductionHistory = []ProductionSlice{}
	pRows, err := s.pool.Query(ctx, `
		SELECT year, type_code, type_name, quantity_af, quantity_gallons, share_percent
		FROM water_production
		WHERE pwsid = $1
		ORDER BY year DESC, share_percent DESC
	`, pwsid)
	if err == nil {
		latestYear := 0
		for pRows.Next() {
			var p ProductionSlice
			if pRows.Scan(&p.Year, &p.TypeCode, &p.TypeName, &p.QuantityAF, &p.QuantityGallons, &p.SharePercent) == nil {
				if latestYear == 0 {
					latestYear = p.Year
				}
				sys.ProductionHistory = append(sys.ProductionHistory, p)
				if p.Year == latestYear {
					sys.Production = append(sys.Production, p)
				}
			}
		}
		pRows.Close()
	}

	// Recent health-based violations
	sys.Violations = []ViolationDetail{}
	vRows, err := s.pool.Query(ctx, `
		SELECT violation_id, contaminant_code, category_code, is_health_based, status, begin_date, end_date, rule_name
		FROM violations
		WHERE pwsid = $1
		ORDER BY begin_date DESC
		LIMIT 15
	`, pwsid)
	if err == nil {
		for vRows.Next() {
			var v ViolationDetail
			if vRows.Scan(&v.ViolationID, &v.ContaminantCode, &v.CategoryCode, &v.IsHealthBased, &v.Status, &v.BeginDate, &v.EndDate, &v.RuleName) == nil {
				sys.Violations = append(sys.Violations, v)
			}
		}
		vRows.Close()
	}

	return &sys, nil
}

type bboxAccum struct {
	empty bool
	minX  float64
	minY  float64
	maxX  float64
	maxY  float64
}

func newBBox() *bboxAccum {
	return &bboxAccum{empty: true}
}

func (b *bboxAccum) add(lon, lat float64) {
	if math.IsNaN(lon) || math.IsNaN(lat) || lon == 0 || lat == 0 {
		return
	}
	if b.empty {
		b.minX, b.maxX = lon, lon
		b.minY, b.maxY = lat, lat
		b.empty = false
		return
	}
	if lon < b.minX {
		b.minX = lon
	}
	if lon > b.maxX {
		b.maxX = lon
	}
	if lat < b.minY {
		b.minY = lat
	}
	if lat > b.maxY {
		b.maxY = lat
	}
}

func (b *bboxAccum) bounds() *[4]float64 {
	if b.empty {
		return nil
	}
	return &[4]float64{b.minX, b.minY, b.maxX, b.maxY}
}
