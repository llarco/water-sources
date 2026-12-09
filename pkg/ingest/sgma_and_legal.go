package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/llarco/water-sources/pkg/catalog"
)

const dwrB118BasinsGeoJSONURL = "https://gis.data.cnra.ca.gov/api/download/v1/items/49807a1fbc584631bdf88d9ca71dd083/geojson?layers=0"

type sgmaBasinMeta struct {
	Priority    string
	Overdrafted bool
	Adjudicated bool
	LegalNotes  string
}

// Known SGMA high-priority, critically overdrafted, and court-adjudicated basins across our 4 SWRCB regions.
var sgmaOverrides = map[string]sgmaBasinMeta{
	"3-004.08": {Priority: "Medium", Adjudicated: true, LegalNotes: "Court-adjudicated (Cal Am v. City of Seaside, 2006); overseen by Seaside Basin Watermaster and replenished by Pure Water Monterey."},
	"3-004.01": {Priority: "High", Overdrafted: true, LegalNotes: "SGMA Critically Overdrafted (Salinas Valley 180/400-Foot Aquifer); seawater intrusion management & Salinas River diversion projects."},
	"3-002.01": {Priority: "High", Overdrafted: true, LegalNotes: "SGMA Critically Overdrafted (Pajaro Valley); managed by PV Water with Harkins Slough recharge & recycled water."},
	"3-001":    {Priority: "Medium", LegalNotes: "Santa Cruz Mid-County Basin (Soquel Creek WD & Santa Cruz); Pure Water Soquel seawater-intrusion barrier."},
	"5-022.01": {Priority: "High", Overdrafted: true, LegalNotes: "SGMA Critically Overdrafted (Eastern San Joaquin Subbasin); Stockton, Lodi & SEWD conjunctive Delta/river surface-water offset program."},
	"5-022.02": {Priority: "High", LegalNotes: "Modesto Subbasin (SGMA High Priority); managed jointly by City of Modesto & MID."},
	"5-021.64": {Priority: "High", LegalNotes: "North American Subbasin (Sacramento / Placer / Sutter); managed under Sacramento Groundwater Authority GSP."},
	"5-021.65": {Priority: "High", LegalNotes: "South American Subbasin (Sacramento / Elk Grove / SCWA); conjunctive use with Vineyard SWTP & Freeport pipeline."},
	"5-021.67": {Priority: "High", LegalNotes: "Yolo Subbasin (Davis, Woodland, West Sacramento); conjunctive use with Woodland-Davis Clean Water Agency."},
	"2-009.02": {Priority: "High", LegalNotes: "Santa Clara Subbasin (Valley Water Alternative GSP); actively recharged via percolation ponds & Silicon Valley Advanced Water Purification Center."},
	"2-009.01": {Priority: "Medium", LegalNotes: "Niles Cone Subbasin (Alameda County Water District); active saltwater intrusion barrier & Niles Cone recharge."},
	"2-035":    {Priority: "Very Low", LegalNotes: "Westside Basin (SFPUC & Daly City/San Bruno); Regional Groundwater Storage & Recovery conjunctive-use project."},
	"2-002.01": {Priority: "High", LegalNotes: "Napa Valley Subbasin (SGMA High Priority); active Napa County Groundwater Sustainability Plan."},
	"1-055.01": {Priority: "Medium", LegalNotes: "Santa Rosa Plain Subbasin (Sonoma Water / Santa Rosa); SGMA GSP."},
	"5-021.66": {Priority: "Medium", LegalNotes: "Solano Subbasin (Rio Vista, Vacaville, Dixon); managed under Solano Subbasin GSP (2022)."},
	"5-021.57": {Priority: "High", LegalNotes: "Vina Subbasin (Chico / Butte County); SGMA High Priority basin managed by Vina GSA."},
	"5-022.04": {Priority: "High", Overdrafted: true, LegalNotes: "SGMA Critically Overdrafted (Merced Subbasin); Merced & MID recharge and groundwater allocation program."},
	"5-022.05": {Priority: "High", Overdrafted: true, LegalNotes: "SGMA Critically Overdrafted (Chowchilla Subbasin); Madera Canal recharge & GSP pumping reductions."},
	"5-022.06": {Priority: "High", Overdrafted: true, LegalNotes: "SGMA Critically Overdrafted (Madera Subbasin); City of Madera & MID recharge projects."},
	"5-022.08": {Priority: "High", Overdrafted: true, LegalNotes: "SGMA Critically Overdrafted (Kings Subbasin); Fresno & Clovis Recharge Fresno surface-water offset program."},
	"5-022.11": {Priority: "High", Overdrafted: true, LegalNotes: "SGMA Critically Overdrafted (Kaweah Subbasin); Visalia & Tulare Kaweah River / Friant-Kern recharge."},
	"5-022.12": {Priority: "High", Overdrafted: true, LegalNotes: "SGMA Critically Overdrafted (Tulare Lake Subbasin); Hanford / Kings County subject to SWRCB SGMA probation."},
	"5-022.13": {Priority: "High", Overdrafted: true, LegalNotes: "SGMA Critically Overdrafted (Tule Subbasin); Porterville & Tule River recharge / SWRCB probationary basin."},
	"5-022.14": {Priority: "High", Overdrafted: true, LegalNotes: "SGMA Critically Overdrafted (Kern County Subbasin); Bakersfield 2,800-acre recharge & Kern Water Bank."},
	"3-004.06": {Priority: "High", Overdrafted: true, LegalNotes: "SGMA Critically Overdrafted (Paso Robles Area Subbasin); offset by 45-mile Nacimiento Water Project pipeline."},
	"3-012":    {Priority: "Very Low", Adjudicated: true, LegalNotes: "Court-adjudicated Santa Maria River Valley Groundwater Basin (2008 Judgment); supplemented by SWP Coastal Branch."},
	"3-013":    {Priority: "High", Overdrafted: true, LegalNotes: "SGMA Critically Overdrafted (Cuyama Valley Basin); active pumping allocation under Cuyama Basin GSA."},
	"3-016":    {Priority: "Very Low", Adjudicated: true, LegalNotes: "Court-adjudicated Goleta Groundwater Basin (Wright Judgment); managed conjunctively with Lake Cachuma & SWP."},
}

// IngestSGMABasins fetches CA DWR Bulletin 118 groundwater basin polygons intersecting
// our 18-county Northern & Central California bounding box.
func (r *Runner) IngestSGMABasins(ctx context.Context) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dwrB118BasinsGeoJSONURL, nil)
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
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("DWR B118 HTTP %d", resp.StatusCode)
	}

	var fc genericGeoJSON
	if err := json.Unmarshal(body, &fc); err != nil {
		return 0, err
	}

	count := 0
	for _, f := range fc.Features {
		num := propStr(f.Properties, "Basin_Subbasin_Number", "BASIN_SUBBASIN_NUMBER")
		name := propStr(f.Properties, "Basin_Name", "BASIN_NAME")
		sub := propStr(f.Properties, "Basin_Subbasin_Name", "BASIN_SUBBASIN_NAME")
		region := propStr(f.Properties, "Region_Office", "REGION_OFFICE")
		if num == "" || len(f.Geometry) == 0 {
			continue
		}
		meta := sgmaOverrides[num]
		if meta.Priority == "" {
			meta.Priority = "Low"
		}

		// Filter spatially to our covered 43-county SWRCB Regions 2, 3 & 5 envelope.
		tag, err := r.pool.Exec(ctx, `
			WITH g AS (
				SELECT ST_Multi(ST_MakeValid(ST_SetSRID(ST_GeomFromGeoJSON($8), 4326))) AS geom
			)
			INSERT INTO groundwater_basins (
				basin_subbasin_number, basin_name, subbasin_name, region_office,
				sgma_priority, critically_overdrafted, is_adjudicated, legal_notes, geom
			)
			SELECT $1, $2, $3, $4, $5, $6, $7, $9, geom
			FROM g
			WHERE geom && ST_MakeEnvelope($10, $11, $12, $13, 4326)
			ON CONFLICT (basin_subbasin_number) DO UPDATE SET
				basin_name = EXCLUDED.basin_name,
				subbasin_name = EXCLUDED.subbasin_name,
				region_office = EXCLUDED.region_office,
				sgma_priority = EXCLUDED.sgma_priority,
				critically_overdrafted = EXCLUDED.critically_overdrafted,
				is_adjudicated = EXCLUDED.is_adjudicated,
				legal_notes = EXCLUDED.legal_notes,
				geom = EXCLUDED.geom
		`, num, name, sub, region, meta.Priority, meta.Overdrafted, meta.Adjudicated, string(f.Geometry), meta.LegalNotes,
			catalog.CoveredMinLon, catalog.CoveredMinLat, catalog.CoveredMaxLon, catalog.CoveredMaxLat)
		if err == nil && tag.RowsAffected() > 0 {
			count++
		}
	}
	log.Printf("[ingest/sgma] loaded %d CA DWR Bulletin 118 groundwater basins", count)
	return count, nil
}

// SeedLegalAndQualityCatalog upserts landmark water rights, court orders, academic studies,
// and official utility CCR water-quality sample profiles into Postgres.
func (r *Runner) SeedLegalAndQualityCatalog(ctx context.Context) (legalCount int, ccrCount int) {
	for _, rec := range catalog.LegalWaterRecords {
		pwsids := rec.SystemPWSIDs
		if pwsids == nil {
			pwsids = []string{}
		}
		regions := rec.RegionCodes
		if regions == nil {
			regions = []string{}
		}
		_, err := r.pool.Exec(ctx, `
			INSERT INTO legal_water_records (
				record_key, category, title, authority, year, citation,
				summary, url, system_pwsids, region_codes, priority_date, face_value_af
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
			ON CONFLICT (record_key) DO UPDATE SET
				category = EXCLUDED.category,
				title = EXCLUDED.title,
				authority = EXCLUDED.authority,
				year = EXCLUDED.year,
				citation = EXCLUDED.citation,
				summary = EXCLUDED.summary,
				url = EXCLUDED.url,
				system_pwsids = EXCLUDED.system_pwsids,
				region_codes = EXCLUDED.region_codes,
				priority_date = EXCLUDED.priority_date,
				face_value_af = EXCLUDED.face_value_af
		`, rec.RecordKey, rec.Category, rec.Title, rec.Authority, rec.Year, rec.Citation,
			rec.Summary, rec.URL, pwsids, regions, rec.PriorityDate, rec.FaceValueAF)
		if err == nil {
			legalCount++
		}
	}

	for _, s := range catalog.CuratedCCRSamples {
		exMCL := false
		exPHG := false
		if s.ResultValue != nil && s.MCLValue != nil && *s.ResultValue > *s.MCLValue {
			exMCL = true
		}
		if s.ResultValue != nil && s.PHGValue != nil && *s.ResultValue > *s.PHGValue {
			exPHG = true
		}
		key := fmt.Sprintf("ccr:%s:%s", s.PWSID, strings.ToUpper(s.AnalyteCode))
		_, err := r.pool.Exec(ctx, `
			INSERT INTO water_quality_samples (
				sample_key, pwsid, analyte_code, analyte_name,
				result_value, result_text, unit, mcl_value, phg_value,
				exceeds_mcl, exceeds_phg, sample_date, source
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
			ON CONFLICT (sample_key) DO UPDATE SET
				analyte_name = EXCLUDED.analyte_name,
				result_value = EXCLUDED.result_value,
				result_text = EXCLUDED.result_text,
				unit = EXCLUDED.unit,
				mcl_value = EXCLUDED.mcl_value,
				phg_value = EXCLUDED.phg_value,
				exceeds_mcl = EXCLUDED.exceeds_mcl,
				exceeds_phg = EXCLUDED.exceeds_phg,
				sample_date = EXCLUDED.sample_date,
				source = EXCLUDED.source
		`, key, s.PWSID, s.AnalyteCode, s.AnalyteName,
			s.ResultValue, s.ResultText, s.Unit, s.MCLValue, s.PHGValue,
			exMCL, exPHG, s.SampleDate, s.Source)
		if err == nil {
			ccrCount++
		}
	}
	return legalCount, ccrCount
}
