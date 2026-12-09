package server

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

func (s *Server) loadAllEnvironmentalGeoJSON(ctx context.Context) GeoJSONCollection {
	fc := emptyFeatureCollection()
	rows, err := s.pool.Query(ctx, `
		SELECT site_key, source, category, external_id, name, agency, county, city,
			status, is_active, is_federal, affected_media, contaminants, pfas_presence,
			pfoa_max_ppt, pfos_max_ppt, report_url, description,
			ST_Y(centroid), ST_X(centroid),
			GeometryType(geom),
			ST_AsGeoJSON(
				CASE
					WHEN GeometryType(geom) IN ('POLYGON', 'MULTIPOLYGON')
					THEN ST_SimplifyPreserveTopology(geom, 0.0001)
					ELSE geom
				END, 5
			)
		FROM environmental_sites
		ORDER BY is_active DESC, category, name
	`)
	if err != nil {
		return fc
	}
	defer rows.Close()

	for rows.Next() {
		var key, src, cat, extID, name, agency, county, city, status, media, contam, pfas, url, desc, gtype, gj string
		var isActive, isFed bool
		var pfoa, pfos *float64
		var lat, lon float64
		if err := rows.Scan(&key, &src, &cat, &extID, &name, &agency, &county, &city,
			&status, &isActive, &isFed, &media, &contam, &pfas,
			&pfoa, &pfos, &url, &desc, &lat, &lon, &gtype, &gj); err != nil {
			continue
		}
		isPoly := strings.Contains(strings.ToUpper(gtype), "POLYGON")
		props := map[string]any{
			"siteKey":       key,
			"kind":          "environmental_site",
			"source":        src,
			"category":      cat,
			"externalId":    extID,
			"name":          name,
			"agency":        agency,
			"county":        county,
			"city":          city,
			"status":        status,
			"isActive":      isActive,
			"isFederal":     isFed,
			"isPolygon":     isPoly,
			"affectedMedia": media,
			"contaminants":  contam,
			"pfasPresence":  pfas,
			"reportUrl":     url,
			"description":   desc,
			"lat":           lat,
			"lon":           lon,
		}
		if pfoa != nil {
			props["pfoaMaxPpt"] = *pfoa
		}
		if pfos != nil {
			props["pfosMaxPpt"] = *pfos
		}
		fc.Features = append(fc.Features, GeoJSONFeature{
			Type:       "Feature",
			ID:         "env-" + key,
			Geometry:   json.RawMessage(gj),
			Properties: props,
		})
	}
	return fc
}

func (s *Server) loadAllPFASGeoJSON(ctx context.Context) GeoJSONCollection {
	fc := emptyFeatureCollection()
	// Group UCMR detections by (pwsid, sample_point_name) so the map shows crisp unique points,
	// plus individual SWRCB GAMA PFAS study wells.
	rows, err := s.pool.Query(ctx, `
		WITH ucmr_pts AS (
			SELECT
				'ucmr-pt:' || COALESCE(pwsid,'') || ':' || COALESCE(sample_point_name, facility_name) AS pt_key,
				'epa_ucmr' AS source,
				pwsid,
				MAX(pws_name) AS name,
				MAX(sample_point_name) AS sample_point,
				MAX(water_type) AS water_type,
				STRING_AGG(DISTINCT contaminant, ', ' ORDER BY contaminant) AS contaminants,
				MAX(result_ng_l) AS max_ng_l,
				BOOL_OR(above_hbsl) AS above_hbsl,
				COUNT(*) AS sample_count,
				MAX(collection_date) AS latest_date,
				MAX(ucmr_cycle) AS cycle,
				ST_Y(ST_Centroid(ST_Collect(geom))) AS lat,
				ST_X(ST_Centroid(ST_Collect(geom))) AS lon,
				ST_AsGeoJSON(ST_Centroid(ST_Collect(geom)), 5) AS gj
			FROM pfas_detections
			WHERE source = 'epa_ucmr' AND geom IS NOT NULL
			GROUP BY pwsid, COALESCE(sample_point_name, facility_name)
		),
		gama_pts AS (
			SELECT
				detection_key AS pt_key,
				'swrcb_gama_pfas' AS source,
				'' AS pwsid,
				pws_name AS name,
				sample_point_name AS sample_point,
				water_type,
				contaminant AS contaminants,
				result_ng_l AS max_ng_l,
				above_hbsl,
				1 AS sample_count,
				collection_date AS latest_date,
				ucmr_cycle AS cycle,
				ST_Y(geom) AS lat,
				ST_X(geom) AS lon,
				ST_AsGeoJSON(geom, 5) AS gj
			FROM pfas_detections
			WHERE source = 'swrcb_gama_pfas' AND geom IS NOT NULL
		)
		SELECT * FROM ucmr_pts
		UNION ALL
		SELECT * FROM gama_pts
	`)
	if err != nil {
		return fc
	}
	defer rows.Close()

	for rows.Next() {
		var key, src, pwsid, name, samplePt, wtype, contams, latest, cycle, gj string
		var maxVal *float64
		var aboveHBSL bool
		var cnt int
		var lat, lon float64
		if err := rows.Scan(&key, &src, &pwsid, &name, &samplePt, &wtype, &contams,
			&maxVal, &aboveHBSL, &cnt, &latest, &cycle, &lat, &lon, &gj); err != nil {
			continue
		}
		props := map[string]any{
			"siteKey":      key,
			"kind":         "pfas_point",
			"source":       src,
			"pwsid":        pwsid,
			"name":         name,
			"samplePoint":  samplePt,
			"waterType":    wtype,
			"contaminants": contams,
			"aboveHbsl":    aboveHBSL,
			"sampleCount":  cnt,
			"latestDate":   latest,
			"ucmrCycle":    cycle,
			"lat":          lat,
			"lon":          lon,
		}
		if maxVal != nil {
			props["maxResultNgL"] = *maxVal
		}
		fc.Features = append(fc.Features, GeoJSONFeature{
			Type:       "Feature",
			ID:         "pfas-" + key,
			Geometry:   json.RawMessage(gj),
			Properties: props,
		})
	}
	return fc
}

func (s *Server) loadEnvironmentalContext(
	ctx context.Context,
	lat, lon float64,
	orderedPWSIDs []string,
	systems []WaterSystemDetail,
) (*EnvironmentalContext, GeoJSONCollection) {
	envCtx := &EnvironmentalContext{
		NearbySites:    []NearbyEnvironmentalSite{},
		PFASDetections: []PFASDetectionSummary{},
	}
	envGeo := emptyFeatureCollection()

	// 1. Nearby EPA Superfund, DTSC EnviroStor military cleanup, USACE FUDS, and EPA DoD PFAS sites within 3.5 miles (5633m)
	rows, err := s.pool.Query(ctx, `
		SELECT site_key, source, category, external_id, name, agency, county, city,
			status, is_active, is_federal, affected_media, contaminants, pfas_presence,
			pfoa_max_ppt, pfos_max_ppt, report_url, description,
			ST_Y(centroid), ST_X(centroid),
			ST_Contains(geom, ST_SetSRID(ST_MakePoint($1, $2), 4326)) AS contains_pt,
			ST_Distance(geom::geography, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography) / 1609.344 AS dist_mi,
			GeometryType(geom),
			ST_AsGeoJSON(
				CASE
					WHEN GeometryType(geom) IN ('POLYGON', 'MULTIPOLYGON')
					THEN ST_SimplifyPreserveTopology(geom, 0.0001)
					ELSE geom
				END, 5
			)
		FROM environmental_sites
		WHERE ST_DWithin(geom::geography, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography, 5633)
		ORDER BY contains_pt DESC, is_active DESC, dist_mi ASC
		LIMIT 35
	`, lon, lat)
	if err == nil {
		for rows.Next() {
			var ns NearbyEnvironmentalSite
			var gtype, gj string
			if err := rows.Scan(
				&ns.SiteKey, &ns.Source, &ns.Category, &ns.ExternalID, &ns.Name, &ns.Agency,
				&ns.County, &ns.City, &ns.Status, &ns.IsActive, &ns.IsFederal,
				&ns.AffectedMedia, &ns.Contaminants, &ns.PFASPresence,
				&ns.PFOAMaxPPT, &ns.PFOSMaxPPT, &ns.ReportURL, &ns.Description,
				&ns.Lat, &ns.Lon, &ns.ContainsPoint, &ns.DistanceMiles, &gtype, &gj,
			); err != nil {
				continue
			}
			ns.DistanceMiles = math.Round(ns.DistanceMiles*100) / 100
			envCtx.NearbySites = append(envCtx.NearbySites, ns)

			isPoly := strings.Contains(strings.ToUpper(gtype), "POLYGON")
			props := map[string]any{
				"siteKey":       ns.SiteKey,
				"kind":          "environmental_site",
				"source":        ns.Source,
				"category":      ns.Category,
				"externalId":    ns.ExternalID,
				"name":          ns.Name,
				"agency":        ns.Agency,
				"county":        ns.County,
				"city":          ns.City,
				"status":        ns.Status,
				"isActive":      ns.IsActive,
				"isFederal":     ns.IsFederal,
				"isPolygon":     isPoly,
				"affectedMedia": ns.AffectedMedia,
				"contaminants":  ns.Contaminants,
				"pfasPresence":  ns.PFASPresence,
				"reportUrl":     ns.ReportURL,
				"description":   ns.Description,
				"distanceMiles": ns.DistanceMiles,
				"containsPoint": ns.ContainsPoint,
				"lat":           ns.Lat,
				"lon":           ns.Lon,
			}
			if ns.PFOAMaxPPT != nil {
				props["pfoaMaxPpt"] = *ns.PFOAMaxPPT
			}
			if ns.PFOSMaxPPT != nil {
				props["pfosMaxPpt"] = *ns.PFOSMaxPPT
			}
			envGeo.Features = append(envGeo.Features, GeoJSONFeature{
				Type:       "Feature",
				ID:         "env-" + ns.SiteKey,
				Geometry:   json.RawMessage(gj),
				Properties: props,
			})
		}
		rows.Close()
	}

	// 2. EPA UCMR Drinking Water PFAS Detections for ANY system in the resolved supply chain
	pRows, err := s.pool.Query(ctx, `
		SELECT pwsid, MAX(pws_name), contaminant,
			MAX(result_ng_l), MIN(mrl_ng_l), COUNT(*),
			BOOL_OR(above_hbsl), MAX(collection_date),
			MAX(sample_point_name), MAX(water_type), MAX(ucmr_cycle)
		FROM pfas_detections
		WHERE source = 'epa_ucmr' AND pwsid = ANY($1)
		GROUP BY pwsid, contaminant
		ORDER BY MAX(result_ng_l) DESC NULLS LAST, contaminant ASC
	`, orderedPWSIDs)
	if err == nil {
		for pRows.Next() {
			var pd PFASDetectionSummary
			if err := pRows.Scan(
				&pd.PWSID, &pd.PWSName, &pd.Contaminant,
				&pd.MaxResultNgL, &pd.MRLNgL, &pd.SampleCount,
				&pd.AboveHBSL, &pd.LatestDate,
				&pd.SamplePoint, &pd.WaterType, &pd.UCMRCycle,
			); err != nil {
				continue
			}
			envCtx.PFASDetections = append(envCtx.PFASDetections, pd)
		}
		pRows.Close()
	}

	// 3. Build clear, factual drinking-water isolation / exposure context note
	envCtx.WaterIsolationNote = buildWaterIsolationNote(systems, len(envCtx.NearbySites))
	return envCtx, envGeo
}

func buildWaterIsolationNote(systems []WaterSystemDetail, nearbySiteCount int) string {
	if len(systems) == 0 {
		return ""
	}
	retailer := systems[0]
	var purchasedPct, surfacePct, groundPct float64
	for _, p := range retailer.Production {
		u := strings.ToUpper(p.TypeCode + " " + p.TypeName)
		switch {
		case strings.Contains(u, "PURCHASE") || p.TypeCode == "PW":
			purchasedPct += p.SharePercent
		case strings.Contains(u, "GROUND") || p.TypeCode == "GW":
			groundPct += p.SharePercent
		case strings.Contains(u, "SURFACE") || p.TypeCode == "SW":
			surfacePct += p.SharePercent
		}
	}
	srcCode := strings.ToUpper(retailer.PrimarySourceCode)

	if groundPct >= 5 || srcCode == "GW" || srcCode == "GWP" {
		if nearbySiteCount > 0 {
			return fmt.Sprintf(
				"%s uses local groundwater as part of its supply. Regional water districts and EPA/DTSC oversee extraction barriers, monitoring wells, and treatment near nearby cleanup sites.",
				retailer.Name,
			)
		}
		return fmt.Sprintf("%s includes local groundwater in its supply mix; check the CCR and EPA UCMR 5 testing summary below.", retailer.Name)
	}

	if surfacePct >= 10 && purchasedPct > 0 {
		return fmt.Sprintf(
			"%s blends local surface water/creek sources (treated at its own water treatment plant) with piped regional wholesale water. Local groundwater beneath former military cleanup sites is not pumped directly into taps without dedicated treatment and regulatory monitoring.",
			retailer.Name,
		)
	}

	if purchasedPct >= 95 || srcCode == "SWP" || len(systems) > 1 {
		if nearbySiteCount > 0 {
			return fmt.Sprintf(
				"Important context: %s delivers treated water piped in from regional surface reservoirs (such as Hetch Hetchy or Mokelumne), NOT local groundwater from beneath nearby Superfund or former military cleanup sites.",
				retailer.Name,
			)
		}
		return fmt.Sprintf("%s supplies treated regional surface water imported via regional aqueducts.", retailer.Name)
	}

	return fmt.Sprintf("%s primarily supplies treated surface water monitored under SWRCB and EPA drinking water standards.", retailer.Name)
}
