package ingest

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/llarco/water-sources/pkg/catalog"
)

const (
	swrcbGAMAAllWellsURL = "https://gispublic.waterboards.ca.gov/portalserver/rest/services/GAMA/All_Wells_on_the_GAMA_Groundwater_Information_System/MapServer/4/query"
	ewrimsPODPackageURL  = "https://data.ca.gov/api/3/action/package_show?id=california-water-rights-points-of-diversion"
)

// IngestGAMADDWWells paginates through CA SWRCB's public GAMA / Division of Drinking Water (DDW)
// municipal supply well GIS layer across all 18 covered counties (~7,758 public supply wells),
// capturing public well coordinates, aquifer screen depths, DWR subbasin, and GSA, and also
// links matching `facilities` rows to their coordinates.
func (r *Runner) IngestGAMADDWWells(ctx context.Context) (int, error) {
	// Load known PWSIDs so we prioritize covered systems (and also keep all DDW wells in our 18 counties).
	where := fmt.Sprintf("GM_DATASET_NAME='DDW' AND UPPER(GM_GIS_COUNTY) IN %s", coveredCountiesSQL)
	pageSize := 1000
	offset := 0
	stored := 0

	for {
		params := url.Values{}
		params.Set("where", where)
		params.Set("outFields", "GM_WELL_ID,GM_LATITUDE,GM_LONGITUDE,GM_WELL_DEPTH_FT,GM_TOP_DEPTH_OF_SCREEN_FT,GM_BOTTOM_DEPTH_OF_SCREEN_FT,GM_GIS_COUNTY,GM_GIS_DWR_BASIN,GM_GIS_GSA")
		params.Set("returnGeometry", "false")
		params.Set("resultOffset", strconv.Itoa(offset))
		params.Set("resultRecordCount", strconv.Itoa(pageSize))
		params.Set("orderByFields", "OBJECTID ASC")
		params.Set("f", "json")

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, swrcbGAMAAllWellsURL+"?"+params.Encode(), nil)
		if err != nil {
			return stored, err
		}
		req.Header.Set("User-Agent", "water-sources-ingestor/1.0")
		resp, err := r.client.Do(req)
		if err != nil {
			return stored, err
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return stored, err
		}
		if resp.StatusCode != http.StatusOK {
			return stored, fmt.Errorf("GAMA DDW wells HTTP %d", resp.StatusCode)
		}

		var payload struct {
			Features []struct {
				Attributes map[string]any `json:"attributes"`
			} `json:"features"`
			ExceededTransferLimit bool `json:"exceededTransferLimit"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return stored, err
		}
		if len(payload.Features) == 0 {
			break
		}

		for _, f := range payload.Features {
			a := f.Attributes
			wellID := propStr(a, "GM_WELL_ID")
			lat, okLat := propFloatPtr(a, "GM_LATITUDE")
			lon, okLon := propFloatPtr(a, "GM_LONGITUDE")
			if wellID == "" || !okLat || !okLon || *lat < 32 || *lat > 42 || *lon < -125 || *lon > -114 {
				continue
			}
			// DDW well IDs look like CA4810004_014_014 or 4810004-014
			pwsid, stateFac := parseDDWWellID(wellID)
			if pwsid == "" {
				continue
			}
			county := strings.ToUpper(propStr(a, "GM_GIS_COUNTY"))
			basin := propStr(a, "GM_GIS_DWR_BASIN")
			gsa := propStr(a, "GM_GIS_GSA")
			depth, _ := propFloatPtr(a, "GM_WELL_DEPTH_FT")
			topScr, _ := propFloatPtr(a, "GM_TOP_DEPTH_OF_SCREEN_FT")
			botScr, _ := propFloatPtr(a, "GM_BOTTOM_DEPTH_OF_SCREEN_FT")

			_, err := r.pool.Exec(ctx, `
				INSERT INTO public_wells (
					well_id, pwsid, state_facility_id, well_name, county,
					dwr_basin, gsa_name, well_depth_ft, top_screen_ft, bottom_screen_ft,
					lat, lon, geom
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12, ST_SetSRID(ST_Point($12,$11),4326))
				ON CONFLICT (well_id) DO UPDATE SET
					pwsid = EXCLUDED.pwsid,
					state_facility_id = EXCLUDED.state_facility_id,
					county = EXCLUDED.county,
					dwr_basin = EXCLUDED.dwr_basin,
					gsa_name = EXCLUDED.gsa_name,
					well_depth_ft = EXCLUDED.well_depth_ft,
					top_screen_ft = EXCLUDED.top_screen_ft,
					bottom_screen_ft = EXCLUDED.bottom_screen_ft,
					lat = EXCLUDED.lat,
					lon = EXCLUDED.lon,
					geom = EXCLUDED.geom
			`, wellID, pwsid, stateFac, "Public Supply Well "+stateFac, county,
				basin, gsa, depth, topScr, botScr, *lat, *lon)
			if err == nil {
				stored++
			}
		}

		offset += len(payload.Features)
		if len(payload.Features) < pageSize && !payload.ExceededTransferLimit {
			break
		}
		if offset >= 15000 {
			break
		}
	}

	// Enrich public_wells.well_name from SDWIS facilities (match on pwsid + state_facility_id or facility_id)
	// AND backfill missing lat/lon on facilities rows!
	_, _ = r.pool.Exec(ctx, `
		UPDATE public_wells pw
		SET well_name = f.name
		FROM facilities f
		WHERE f.pwsid = pw.pwsid
		  AND f.facility_type_code = 'WL'
		  AND pw.state_facility_id <> ''
		  AND (
				LTRIM(f.state_facility_id, '0') = LTRIM(pw.state_facility_id, '0')
				OR LTRIM(f.facility_id, '0') = LTRIM(pw.state_facility_id, '0')
		  )
	`)
	_, _ = r.pool.Exec(ctx, `
		UPDATE facilities f
		SET lat = pw.lat, lon = pw.lon, geom = pw.geom, location_source = 'swrcb_gama_ddw'
		FROM public_wells pw
		WHERE f.pwsid = pw.pwsid
		  AND f.lat IS NULL
		  AND f.facility_type_code = 'WL'
		  AND pw.state_facility_id <> ''
		  AND (
				LTRIM(f.state_facility_id, '0') = LTRIM(pw.state_facility_id, '0')
				OR LTRIM(f.facility_id, '0') = LTRIM(pw.state_facility_id, '0')
		  )
	`)

	log.Printf("[ingest/wells] stored %d SWRCB GAMA/DDW public supply wells across covered counties", stored)
	return stored, nil
}

func parseDDWWellID(raw string) (pwsid string, stateFac string) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	// Common formats: CA4810004_014_014, 4810004-014, CA4310011_001_001
	var parts []string
	if strings.Contains(s, "_") {
		parts = strings.Split(s, "_")
	} else if strings.Contains(s, "-") {
		parts = strings.Split(s, "-")
	} else {
		return "", ""
	}
	if len(parts) < 2 {
		return "", ""
	}
	p := parts[0]
	if len(p) == 7 && isAllDigits(p) {
		p = "CA" + p
	}
	if !strings.HasPrefix(p, "CA") || len(p) != 9 {
		return "", ""
	}
	return p, parts[1]
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func propFloatPtr(m map[string]any, key string) (*float64, bool) {
	v, ok := m[key]
	if !ok || v == nil {
		return nil, false
	}
	switch n := v.(type) {
	case float64:
		return &n, true
	case int:
		f := float64(n)
		return &f, true
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(n), 64); err == nil {
			return &f, true
		}
	}
	return nil, false
}

// IngestEWRIMSSurfaceIntakes streams SWRCB's eWRIMS Points of Diversion flat CSV (~61MB)
// to extract active Municipal / PWS-linked surface water intakes across our 18 counties
// (with exact river/creek name, watershed, priority date, face value AF/yr, and lat/lon).
func (r *Runner) IngestEWRIMSSurfaceIntakes(ctx context.Context) (int, error) {
	// Build lookup maps of known PWSIDs and normalized water-system owner names by county
	knownPWSIDs := map[string]bool{}
	ownerToPWSIDs := map[string][]string{}
	rows, err := r.pool.Query(ctx, `SELECT pwsid, UPPER(name), UPPER(county) FROM water_systems WHERE population >= 200 OR is_wholesaler = TRUE`)
	if err == nil {
		for rows.Next() {
			var pwsid, name, county string
			if rows.Scan(&pwsid, &name, &county) == nil {
				knownPWSIDs[pwsid] = true
				norm := normalizeAgencyName(name)
				if len(norm) >= 5 {
					key := county + "|" + norm
					ownerToPWSIDs[key] = append(ownerToPWSIDs[key], pwsid)
				}
			}
		}
		rows.Close()
	}

	// Discover latest CSV download URL from data.ca.gov CKAN
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ewrimsPODPackageURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "water-sources-ingestor/1.0")
	resp, err := r.client.Do(req)
	if err != nil {
		return 0, err
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		return 0, err
	}
	var pkg struct {
		Result struct {
			Resources []struct {
				Format string `json:"format"`
				URL    string `json:"url"`
			} `json:"resources"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &pkg); err != nil {
		return 0, err
	}
	csvURL := ""
	for _, rx := range pkg.Result.Resources {
		if strings.EqualFold(rx.Format, "CSV") && rx.URL != "" {
			csvURL = rx.URL
			break
		}
	}
	if csvURL == "" {
		return 0, fmt.Errorf("no CSV resource found for eWRIMS POD")
	}

	streamClient := &http.Client{Timeout: 3 * time.Minute}
	req2, err := http.NewRequestWithContext(ctx, http.MethodGet, csvURL, nil)
	if err != nil {
		return 0, err
	}
	req2.Header.Set("User-Agent", "water-sources-ingestor/1.0")
	resp2, err := streamClient.Do(req2)
	if err != nil {
		return 0, err
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("eWRIMS POD CSV HTTP %d", resp2.StatusCode)
	}

	cr := csv.NewReader(resp2.Body)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	headers, err := cr.Read()
	if err != nil {
		return 0, err
	}
	idx := map[string]int{}
	for i, h := range headers {
		idx[strings.ToUpper(cleanHeader(h))] = i
	}
	get := func(row []string, col string) string {
		if i, ok := idx[col]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}

	type podAgg struct {
		podID     string
		name      string
		source    string
		watershed string
		county    string
		owner     string
		applID    string
		priority  string
		faceAF    float64
		lat, lon  float64
		pwsids    map[string]bool
	}
	pods := map[string]*podAgg{}

	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		county := strings.ToUpper(get(row, "COUNTY"))
		if !catalog.IsCoveredCounty(county) {
			continue
		}
		podStatus := strings.ToUpper(get(row, "POD_STATUS"))
		wrStatus := strings.ToUpper(get(row, "WATER_RIGHT_STATUS"))
		if podStatus == "INACTIVE" || wrStatus == "CANCELLED" || wrStatus == "REVOKED" || wrStatus == "REJECTED" || wrStatus == "INACTIVE" {
			continue
		}
		srcType := strings.ToUpper(get(row, "SOURCE_TYPE"))
		if !strings.Contains(srcType, "SURFACE") {
			continue
		}
		useCode := strings.ToUpper(get(row, "USE_CODE"))
		pwssRaw := strings.ToUpper(get(row, "PWSS_ID"))
		owner := get(row, "PRIMARY_OWNER_NAME")
		if owner == "" {
			owner = get(row, "APPLICATION_PRIMARY_OWNER")
		}
		isMuni := strings.Contains(useCode, "MUNICIPAL") || pwssRaw != "" || isMunicipalOwner(owner)
		if !isMuni {
			continue
		}

		lat := parseFloatLoose(get(row, "LATITUDE"))
		lon := parseFloatLoose(get(row, "LONGITUDE"))
		if lat < catalog.CoveredMinLat || lat > catalog.CoveredMaxLat || lon < catalog.CoveredMinLon || lon > catalog.CoveredMaxLon {
			continue
		}

		podID := get(row, "POD_ID")
		if podID == "" {
			continue
		}
		agg, ok := pods[podID]
		if !ok {
			srcName := get(row, "SOURCE_NAME")
			podName := get(row, "POD_NAME")
			if podName == "" {
				podName = get(row, "DIVERSION_SITE_NAME")
			}
			displayName := srcName
			if podName != "" && !strings.EqualFold(podName, srcName) {
				if displayName != "" {
					displayName = fmt.Sprintf("%s (%s)", srcName, podName)
				} else {
					displayName = podName
				}
			}
			if displayName == "" {
				displayName = "Surface Water Diversion " + podID
			}
			wshed := get(row, "WATERSHED")
			if wshed == "" {
				wshed = get(row, "HUC_8_NAME")
			}
			agg = &podAgg{
				podID:     podID,
				name:      displayName,
				source:    srcName,
				watershed: wshed,
				county:    county,
				owner:     owner,
				applID:    get(row, "APPLICATION_NUMBER"),
				priority:  get(row, "PRIORITY_DATE"),
				faceAF:    parseFloatLoose(get(row, "FACE_VALUE_AMOUNT")),
				lat:       lat,
				lon:       lon,
				pwsids:    map[string]bool{},
			}
			pods[podID] = agg
		}

		// Link PWSID directly via PWSS_ID or normalized owner match in same county
		if pwssRaw != "" {
			cand := pwssRaw
			if len(cand) == 7 && isAllDigits(cand) {
				cand = "CA" + cand
			}
			if knownPWSIDs[cand] {
				agg.pwsids[cand] = true
			}
		}
		normOwner := normalizeAgencyName(owner)
		if matches, ok := ownerToPWSIDs[county+"|"+normOwner]; ok {
			for _, pid := range matches {
				agg.pwsids[pid] = true
			}
		}
	}

	stored := 0
	for _, p := range pods {
		pwsids := make([]string, 0, len(p.pwsids))
		for id := range p.pwsids {
			pwsids = append(pwsids, id)
		}
		// Keep PODs linked to a known water system OR large municipal diversions (>= 50 AF/yr)
		if len(pwsids) == 0 && p.faceAF < 50 {
			continue
		}
		slug := "ewrims-pod-" + p.podID
		desc := fmt.Sprintf("Active SWRCB eWRIMS surface water diversion on %s operated by %s.", p.source, p.owner)
		if p.applID != "" {
			desc += fmt.Sprintf(" Water Right %s", p.applID)
			if p.priority != "" {
				desc += fmt.Sprintf(" (priority %s)", p.priority)
			}
			if p.faceAF > 0 {
				desc += fmt.Sprintf(", face value %.0f AF/yr", p.faceAF)
			}
			desc += "."
		}
		_, err := r.pool.Exec(ctx, `
			INSERT INTO water_features (
				slug, name, feature_type, system_pwsids, match_patterns,
				county, watershed, capacity_af, capacity_mgd, elevation_ft,
				lat, lon, description, source_url, geom
			) VALUES (
				$1, $2, 'intake', $3, $4,
				$5, $6, $7, 0, 0,
				$8, $9, $10, 'https://ciwqs.waterboards.ca.gov/ciwqs/ewrims/',
				ST_SetSRID(ST_Point($9, $8), 4326)
			)
			ON CONFLICT (slug) DO UPDATE SET
				name = EXCLUDED.name,
				system_pwsids = EXCLUDED.system_pwsids,
				watershed = EXCLUDED.watershed,
				capacity_af = EXCLUDED.capacity_af,
				description = EXCLUDED.description,
				geom = EXCLUDED.geom
		`, slug, p.name, pwsids, []string{p.source},
			p.county, p.watershed, p.faceAF,
			p.lat, p.lon, desc)
		if err == nil {
			stored++
		}
	}

	log.Printf("[ingest/ewrims-pods] stored %d active municipal surface water intakes from SWRCB eWRIMS", stored)
	return stored, nil
}

func isMunicipalOwner(owner string) bool {
	u := strings.ToUpper(owner)
	for _, kw := range []string{"CITY OF ", "WATER DISTRICT", "WATER AGENCY", "WATER DEPT", "WATER COMPANY", "IRRIGATION DISTRICT", "PUBLIC UTILITIES", "COMMUNITY SERVICES DISTRICT", "MUNICIPAL UTILITY", "CALIFORNIA WATER SERVICE", "CALIFORNIA AMERICAN WATER", "SAN JOSE WATER"} {
		if strings.Contains(u, kw) {
			return true
		}
	}
	return false
}

func normalizeAgencyName(s string) string {
	u := strings.ToUpper(strings.TrimSpace(s))
	for _, rep := range []string{
		"CITY OF ", "TOWN OF ", "COUNTY OF ",
		" WATER DEPARTMENT", " WATER DEPT", " WATER UTILITY", " WATER SYSTEM",
		" MUNICIPAL WATER DISTRICT", " WATER DISTRICT", " WATER AGENCY",
		" IRRIGATION DISTRICT", " COMMUNITY SERVICES DISTRICT",
		" - MAIN", " MAIN", ",", ".", "'",
	} {
		u = strings.ReplaceAll(u, rep, " ")
	}
	return strings.Join(strings.Fields(u), " ")
}
