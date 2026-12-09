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

var earMultiYearURLs = []struct {
	Year int
	URL  string
}{
	{2015, "https://publish.data.ca.gov/dataset/f4d572d2-252b-4019-8820-e0782f132508/resource/c2e00395-3a29-4d61-a3fc-5bc1c54500c7/download/2015-produced-ear.csv"},
	{2017, "https://publish.data.ca.gov/dataset/f4d572d2-252b-4019-8820-e0782f132508/resource/2102d23a-8eed-4ea8-b8f0-a1499ec24bc9/download/2017-produced-ear.csv"},
	{2019, "https://publish.data.ca.gov/dataset/f4d572d2-252b-4019-8820-e0782f132508/resource/4e544c30-42e0-41f5-9341-adab94c1a0c2/download/2019-produced-ear.csv"},
	{2020, "https://publish.data.ca.gov/dataset/f4d572d2-252b-4019-8820-e0782f132508/resource/2a1b28fc-9fbb-4268-9c5b-e157cd4837ca/download/2020-produced-ear.csv"},
	{2021, "https://publish.data.ca.gov/dataset/f4d572d2-252b-4019-8820-e0782f132508/resource/296a3a40-efc7-4e93-b983-2a5e1c8cb479/download/2021-produced-ear.csv"},
	{2022, "https://publish.data.ca.gov/dataset/f4d572d2-252b-4019-8820-e0782f132508/resource/37d0bcd4-8ccc-41f3-ba80-49940e219fe8/download/2022-produced-ear.csv"},
}

// ingestEAR streams multi-year SWRCB Electronic Annual Report (EAR) water production CSVs
// (2015–2022 drought & wet years) and aggregates annual volume & supply-mix percentages.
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

	for _, src := range earMultiYearURLs {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.URL, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "water-sources-ingestor/1.0")
		resp, err := r.client.Do(req)
		if err != nil {
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			continue
		}
		cr := csv.NewReader(resp.Body)
		cr.FieldsPerRecord = -1
		headers, err := cr.Read()
		if err != nil {
			_ = resp.Body.Close()
			continue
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
			if typeCode == "" || strings.Contains(strings.ToUpper(typeCode), "SOLD") {
				continue
			}
			year := parseIntLoose(get(row, "Year"))
			if year == 0 {
				year = src.Year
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
		_ = resp.Body.Close()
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
	wqCol := findCol("WATER_QUALITY_RISK_LEVEL")
	affCol := findCol("AFFORDABILITY_RISK_LEVEL")
	accCol := findCol("ASSESSIBILITY_RISK_LEVEL", "ACCESSIBILITY_RISK_LEVEL")
	tmfCol := findCol("TMF_CAPACITY_RISK_LEVEL")
	droughtCol := findCol("DWR_DROUGHT_AND_WATER_SHORTAGE_RISK_ASSESSMENT_PERCENTILE_RISK_LEVEL")
	overdraftCol := findCol("CRITICALLY_OVERDRAFTED_GROUNDWATER_BASIN_RISK_LEVEL")
	econCol := findCol("SERVICE_AREA_ECONOMIC_STATUS")
	cesCol := findCol("CALENVIRO_SCREEN_SCORE")
	mclCol := findCol("PRIMARY_MCL_VIOLATION")
	cecCol := findCol("CONSTITUENTS_OF_EMERGING_CONCERN_RISK_LEVEL")

	colVal := func(row []string, c int) string {
		if c >= 0 && c < len(row) {
			return strings.TrimSpace(row[c])
		}
		return ""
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
		var cesPtr *float64
		if rawCES := colVal(row, cesCol); rawCES != "" {
			if f, err := strconv.ParseFloat(rawCES, 64); err == nil {
				cesPtr = &f
			}
		}
		tag, err := r.pool.Exec(ctx, `
			UPDATE water_systems SET
				safer_status = $2,
				water_quality_risk = $3,
				affordability_risk = $4,
				accessibility_risk = $5,
				tmf_risk = $6,
				drought_risk = $7,
				overdrafted_basin_risk = $8,
				economic_status = $9,
				calenviroscreen_score = $10,
				primary_mcl_violation = $11,
				cec_risk = $12
			WHERE pwsid = $1
		`, pwsid, status,
			colVal(row, wqCol), colVal(row, affCol), colVal(row, accCol),
			colVal(row, tmfCol), colVal(row, droughtCol), colVal(row, overdraftCol),
			colVal(row, econCol), cesPtr, colVal(row, mclCol), colVal(row, cecCol),
		)
		if err == nil && tag.RowsAffected() > 0 {
			updated++
		}
	}
	return updated, nil
}
