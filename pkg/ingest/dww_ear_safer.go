package ingest

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const (
	dwwFacilitiesCSVURL = "https://publish.data.ca.gov/dataset/d6d3beac-6735-4127-9324-4e70f61698d9/resource/5af27515-f0da-4cc9-92c5-0cd8eeee6843/download/drinking-water-watch-public-water-system-facilities2.csv"
	ear2022ProducedURL  = "https://publish.data.ca.gov/dataset/f4d572d2-252b-4019-8820-e0782f132508/resource/37d0bcd4-8ccc-41f3-ba80-49940e219fe8/download/2022-produced-ear.csv"
	saferPackageShowURL = "https://data.ca.gov/api/3/action/package_show?id=safer-failing-and-at-risk-drinking-water-systems"
)

func countySet(counties []string) map[string]bool {
	if len(counties) == 0 {
		return nil
	}
	m := make(map[string]bool, len(counties))
	for _, c := range counties {
		m[strings.ToUpper(strings.TrimSpace(c))] = true
	}
	return m
}

func cleanHeader(s string) string {
	return strings.TrimSpace(strings.TrimPrefix(s, "\ufeff"))
}

func parseIntLoose(s string) int {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	if s == "" {
		return 0
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int(f)
	}
	return 0
}

func parseFloatLoose(s string) float64 {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	if s == "" {
		return 0
	}
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// ingestDWW loads California SWRCB Drinking Water Watch public water system metadata.
func (r *Runner) ingestDWW(ctx context.Context, counties []string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dwwFacilitiesCSVURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "water-sources-ingestor/1.0")
	resp, err := r.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("DWW CSV HTTP %d", resp.StatusCode)
	}

	cr := csv.NewReader(resp.Body)
	cr.FieldsPerRecord = -1
	headers, err := cr.Read()
	if err != nil {
		return 0, err
	}
	idx := make(map[string]int, len(headers))
	for i, h := range headers {
		idx[cleanHeader(h)] = i
	}
	get := func(row []string, name string) string {
		if i, ok := idx[name]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}

	allowed := countySet(counties)
	count := 0
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		pwsid := get(row, "Water System No")
		if pwsid == "" {
			continue
		}
		county := strings.ToUpper(get(row, "Principal County Served"))
		if allowed != nil && !allowed[county] && pwsid != "CA3810001" {
			continue
		}
		name := get(row, "Water System Name")
		tinwsys := get(row, "TINWSYS_IS_NUMBER")
		dwwURL := ""
		if tinwsys != "" {
			dwwURL = fmt.Sprintf("https://sdwis.waterboards.ca.gov/PDWW/JSP/WaterSystemDetail.jsp?tinwsys_is_number=%s&tinwsys_st_code=CA&wsnumber=%s", tinwsys, pwsid)
		}
		_, err = r.pool.Exec(ctx, `
			INSERT INTO water_systems (
				pwsid, name, county, city, regulating_agency,
				federal_type, state_type, activity_status, owner_type,
				primary_source_code, primary_source_name,
				population, service_connections,
				treatment_plant_class, distribution_system_class,
				sanitary_survey_date, tinwsys_is_number, dww_url, updated_at
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, $7, $8, $9,
				$10, $11,
				$12, $13,
				$14, $15,
				$16, $17, $18, NOW()
			)
			ON CONFLICT (pwsid) DO UPDATE SET
				name = EXCLUDED.name,
				county = EXCLUDED.county,
				city = EXCLUDED.city,
				regulating_agency = EXCLUDED.regulating_agency,
				federal_type = EXCLUDED.federal_type,
				state_type = EXCLUDED.state_type,
				activity_status = EXCLUDED.activity_status,
				owner_type = EXCLUDED.owner_type,
				primary_source_code = EXCLUDED.primary_source_code,
				primary_source_name = EXCLUDED.primary_source_name,
				population = GREATEST(EXCLUDED.population, water_systems.population),
				service_connections = GREATEST(EXCLUDED.service_connections, water_systems.service_connections),
				treatment_plant_class = EXCLUDED.treatment_plant_class,
				distribution_system_class = EXCLUDED.distribution_system_class,
				sanitary_survey_date = EXCLUDED.sanitary_survey_date,
				tinwsys_is_number = EXCLUDED.tinwsys_is_number,
				dww_url = EXCLUDED.dww_url,
				updated_at = NOW()
		`,
			pwsid, name, county, get(row, "CITY"), get(row, "Regulating Agency"),
			get(row, "Federal Water System Type"), get(row, "State Water System Type"),
			get(row, "Water System Status CODE"), get(row, "Owner Type"),
			get(row, "Primary Water Source Type CODE"), get(row, "Primary Water Source Type"),
			parseIntLoose(get(row, "Total Population")),
			parseIntLoose(get(row, "Total Number of Service Connections")),
			get(row, "Treatment Plant Class"), get(row, "Distribution System Class"),
			get(row, "Date of Sanitary Survey visit (SNSV Visit Date)"),
			tinwsys, dwwURL,
		)
		if err == nil {
			count++
		}
	}
	return count, nil
}

// ingestEAR streams SWRCB Electronic Annual Report (EAR) 2022 water production CSV
// and aggregates annual volume & supply-mix percentages for all loaded water_systems.
func (r *Runner) ingestEAR(ctx context.Context) (int, error) {
	// Fetch set of known PWSIDs so we only keep relevant systems.
	rows, err := r.pool.Query(ctx, `SELECT pwsid FROM water_systems`)
	if err != nil {
		return 0, err
	}
	known := map[string]bool{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			known[id] = true
		}
	}
	rows.Close()
	if len(known) == 0 {
		return 0, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ear2022ProducedURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "water-sources-ingestor/1.0")
	resp, err := r.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("EAR CSV HTTP %d", resp.StatusCode)
	}

	cr := csv.NewReader(resp.Body)
	cr.FieldsPerRecord = -1
	headers, err := cr.Read()
	if err != nil {
		return 0, err
	}
	idx := make(map[string]int, len(headers))
	for i, h := range headers {
		idx[cleanHeader(h)] = i
	}
	get := func(row []string, name string) string {
		if i, ok := idx[name]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}

	type aggKey struct {
		pwsid    string
		year     int
		typeCode string
	}
	type aggVal struct {
		typeName string
		af       float64
		gallons  float64
	}
	aggs := map[aggKey]*aggVal{}
	earURLs := map[string]string{}

	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		pwsid := get(row, "PWSID")
		if !known[pwsid] {
			continue
		}
		if u := get(row, "EAR URL"); u != "" {
			earURLs[pwsid] = u
		}
		typeCode := get(row, "TypeCode")
		// Exclude sold-out water from supply mix so percentages sum to 100% of water supplied.
		if typeCode == "" || strings.Contains(strings.ToUpper(typeCode), "SOLD") {
			continue
		}
		year := parseIntLoose(get(row, "Year"))
		if year == 0 {
			year = 2022
		}
		af := parseFloatLoose(get(row, "CALCULATED Quantity in AF"))
		gal := parseFloatLoose(get(row, "CALCULATED Quantity in Gallons"))
		if af <= 0 && gal <= 0 {
			continue
		}
		k := aggKey{pwsid: pwsid, year: year, typeCode: typeCode}
		v, ok := aggs[k]
		if !ok {
			v = &aggVal{typeName: get(row, "TypeName")}
			aggs[k] = v
		}
		v.af += af
		v.gallons += gal
	}

	// Compute per-(pwsid, year) totals for share percentages.
	type sysYear struct {
		pwsid string
		year  int
	}
	totals := map[sysYear]float64{}
	for k, v := range aggs {
		totals[sysYear{k.pwsid, k.year}] += v.gallons
	}

	inserted := 0
	for k, v := range aggs {
		tot := totals[sysYear{k.pwsid, k.year}]
		share := 0.0
		if tot > 0 {
			share = (v.gallons / tot) * 100.0
		}
		_, err := r.pool.Exec(ctx, `
			INSERT INTO water_production (
				pwsid, year, type_code, type_name, quantity_af, quantity_gallons, share_percent
			) VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (pwsid, year, type_code) DO UPDATE SET
				type_name = EXCLUDED.type_name,
				quantity_af = EXCLUDED.quantity_af,
				quantity_gallons = EXCLUDED.quantity_gallons,
				share_percent = EXCLUDED.share_percent
		`, k.pwsid, k.year, k.typeCode, v.typeName, v.af, v.gallons, share)
		if err == nil {
			inserted++
		}
	}

	for pwsid, u := range earURLs {
		_, _ = r.pool.Exec(ctx, `UPDATE water_systems SET ear_url = $2 WHERE pwsid = $1`, pwsid, u)
	}
	return inserted, nil
}

// ingestSAFER fetches the latest SWRCB SAFER Drinking Water Risk Assessment CSV URL
// via CKAN and updates `water_systems.safer_status`.
func (r *Runner) ingestSAFER(ctx context.Context) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, saferPackageShowURL, nil)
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
	for _, res := range pkg.Result.Resources {
		if strings.EqualFold(res.Format, "CSV") && res.URL != "" {
			csvURL = res.URL
			break
		}
	}
	if csvURL == "" {
		return 0, fmt.Errorf("no CSV resource found in SAFER CKAN package")
	}

	req2, err := http.NewRequestWithContext(ctx, http.MethodGet, csvURL, nil)
	if err != nil {
		return 0, err
	}
	resp2, err := r.client.Do(req2)
	if err != nil {
		return 0, err
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("SAFER CSV HTTP %d", resp2.StatusCode)
	}

	cr := csv.NewReader(resp2.Body)
	cr.FieldsPerRecord = -1
	headers, err := cr.Read()
	if err != nil {
		return 0, err
	}
	idx := make(map[string]int, len(headers))
	for i, h := range headers {
		idx[strings.ToUpper(cleanHeader(h))] = i
	}
	findCol := func(candidates ...string) int {
		for _, c := range candidates {
			if i, ok := idx[c]; ok {
				return i
			}
		}
		return -1
	}
	pwsCol := findCol("WATER_SYSTEM_NUMBER", "PWSID", "WATER SYSTEM NUMBER")
	statusCol := findCol("FINAL_SAFER_STATUS", "SAFER_STATUS", "SAFER STATUS", "RISK_ASSESSMENT_RESULT")
	if pwsCol < 0 || statusCol < 0 {
		return 0, fmt.Errorf("unexpected SAFER CSV columns")
	}

	updated := 0
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil || pwsCol >= len(row) || statusCol >= len(row) {
			continue
		}
		pwsid := strings.TrimSpace(row[pwsCol])
		status := strings.TrimSpace(row[statusCol])
		if pwsid == "" || status == "" {
			continue
		}
		tag, err := r.pool.Exec(ctx, `UPDATE water_systems SET safer_status = $2 WHERE pwsid = $1`, pwsid, status)
		if err == nil && tag.RowsAffected() > 0 {
			updated++
		}
	}
	return updated, nil
}
