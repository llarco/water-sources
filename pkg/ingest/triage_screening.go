package ingest

import (
	"context"
	"regexp"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/llarco/water-sources/pkg/catalog"
)

const (
	tigerCountyURL        = "https://tigerweb.geo.census.gov/arcgis/rest/services/TIGERweb/State_County/MapServer/1/query"
	tigerPlacesBaseURL    = "https://tigerweb.geo.census.gov/arcgis/rest/services/TIGERweb/Places_CouSub_ConCity_SubMCD/MapServer"
	tigerBlocks2020URL    = "https://tigerweb.geo.census.gov/arcgis/rest/services/TIGERweb/Tracts_Blocks/MapServer/2/query"
	saferLayer24URL       = "https://gispublic.waterboards.ca.gov/portalserver/rest/services/Hosted/CA_Drinking_Water_Systems_for_SAFER_Water_System_Outreach_Tool/FeatureServer/24/query"
	sswsFeatureServerURL  = "https://gispublic.waterboards.ca.gov/portalserver/rest/services/Hosted/Combined_Risk_Domestic_Wells_and_State_Small_Water_Systems/FeatureServer/0/query"
	plssRiskServerURL     = "https://gispublic.waterboards.ca.gov/portalserver/rest/services/Hosted/Combined_Risk_Domestic_Wells_and_State_Small_Water_Systems/FeatureServer/1/query"
	ccAssessorParcelsURL  = "https://gis.cccounty.us/arcgis/rest/services/CCMAP/Assessment_Parcels_ArcPro/MapServer/0/query"
	caCDESchoolsURL       = "https://services3.arcgis.com/fdvHcZVgB2QSRNkL/arcgis/rest/services/SchoolSites2324/FeatureServer/0/query"
	caCalHHSFacilitiesURL = "https://services5.arcgis.com/fMBfBrOnc6OOzh7V/arcgis/rest/services/facilitylist/FeatureServer/0/query"
)

// nonCampusSchoolRe filters virtual / independent-study / administrative school records that have no
// physical campus water service.
var nonCampusSchoolRe = regexp.MustCompile(`(?i)\b(online|virtual|independent study|home ?school|distance learning|adult (school|education)|community day|court school|county office)\b`)

type ccUseCodeMeta struct {
	Category string
	Statute  string
	BasePts  int
}

var contraCostaHighSignalUseCodes = map[int]ccUseCodeMeta{
	44: {"Potential CWS (Mobile Home / Lodging)", "HSC § 116275(i)", 34},
	28: {"Potential CWS (Apartments 60+ Units)", "HSC § 116275(i)", 36},
	27: {"Potential CWS (Apartments 25-59 Units)", "HSC § 116275(i)", 34},
	26: {"Potential CWS (Apartments 13-24 Units)", "HSC § 116275(i)", 30},
	25: {"Potential SSWS/CWS (Apartments 5-12 Units)", "HSC § 116275(n)", 24},
	76: {"Potential CWS (Residential Care / Assisted Living)", "HSC § 116275(i)", 32},
	70: {"Potential CWS/NTNCWS (Care / Rehab Facility)", "HSC § 116275(i)/(k)", 30},
	72: {"Potential NTNCWS (School / College)", "HSC § 116275(k)", 35},
	73: {"Potential NTNCWS (Hospital / Medical)", "HSC § 116275(k)", 32},
	51: {"Potential NTNCWS (Industrial Park)", "HSC § 116275(k)", 24},
	53: {"Potential NTNCWS (Light Industrial Workplace)", "HSC § 116275(k)", 20},
	54: {"Potential NTNCWS (Heavy Industrial Workplace)", "HSC § 116275(k)", 22},
	71: {"Potential TNCWS (Church / Religious)", "HSC § 116275(o)", 28},
	40: {"Potential TNCWS (Boat Harbor / Marina)", "HSC § 116275(o)", 30},
	47: {"Potential TNCWS (Restaurant)", "HSC § 116275(o)", 26},
	46: {"Potential TNCWS (Drive-In Restaurant)", "HSC § 116275(o)", 24},
	37: {"Potential TNCWS (Community / Rec Facility)", "HSC § 116275(o)", 24},
	38: {"Potential TNCWS (Golf Course)", "HSC § 116275(o)", 24},
}

type geoJSONFeat struct {
	Geometry   json.RawMessage `json:"geometry"`
	Properties map[string]any  `json:"properties"`
}

func triageStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			switch t := v.(type) {
			case string:
				s := strings.TrimSpace(t)
				if s != "" && !strings.EqualFold(s, "null") && !strings.EqualFold(s, "nullvalue") {
					return s
				}
			case float64:
				if t != 0 {
					return fmt.Sprintf("%.0f", t)
				}
			}
		}
	}
	return ""
}

func triageFloat(m map[string]any, keys ...string) float64 {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			switch t := v.(type) {
			case float64:
				return t
			case string:
				return parseFloatLoose(t)
			}
		}
	}
	return 0
}

func triageInt(m map[string]any, keys ...string) int {
	return int(math.Round(triageFloat(m, keys...)))
}

func (r *Runner) fetchArcGISPaginated(ctx context.Context, baseURL string, params map[string]string, pageSize int, maxPages int) ([]geoJSONFeat, error) {
	if pageSize <= 0 {
		pageSize = 1000
	}
	if maxPages <= 0 {
		maxPages = 80
	}
	var all []geoJSONFeat
	offset := 0
	for page := 0; page < maxPages; page++ {
		q := url.Values{}
		q.Set("f", "geojson")
		q.Set("outSR", "4326")
		q.Set("resultOffset", fmt.Sprintf("%d", offset))
		q.Set("resultRecordCount", fmt.Sprintf("%d", pageSize))
		for k, v := range params {
			q.Set(k, v)
		}
		fullURL := baseURL + "?" + q.Encode()

		var body []byte
		var lastErr error
		for attempt := 0; attempt < 3; attempt++ {
			if attempt > 0 {
				select {
				case <-ctx.Done():
					return all, ctx.Err()
				case <-time.After(time.Duration(attempt) * 700 * time.Millisecond):
				}
			}
			reqCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
			req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, fullURL, nil)
			if err != nil {
				cancel()
				return all, err
			}
			req.Header.Set("User-Agent", "water-sources-ingestor/1.0")
			resp, err := r.client.Do(req)
			if err != nil {
				cancel()
				lastErr = err
				continue
			}
			b, rerr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			cancel()
			if rerr != nil {
				lastErr = rerr
				continue
			}
			if resp.StatusCode == http.StatusOK {
				body = b
				lastErr = nil
				break
			}
			lastErr = fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(b[:min(len(b), 200)]))
			if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != 429 {
				break
			}
		}
		if lastErr != nil {
			return all, lastErr
		}
		var fc struct {
			Features []geoJSONFeat `json:"features"`
			Error    *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(body, &fc); err != nil {
			return all, fmt.Errorf("decode geojson: %w", err)
		}
		if fc.Error != nil {
			return all, fmt.Errorf("arcgis error %d: %s", fc.Error.Code, fc.Error.Message)
		}
		if len(fc.Features) == 0 {
			break
		}
		all = append(all, fc.Features...)
		if len(fc.Features) < pageSize {
			break
		}
		offset += pageSize
	}
	return all, nil
}

// TriageIngestResult summarizes the regulatory screening run.
type TriageIngestResult struct {
	CountiesProcessed int `json:"countiesProcessed"`
	SAFERLayer24      int `json:"saferLayer24"`
	SSWSCount         int `json:"sswsCount"`
	PLSSCount         int `json:"plssCount"`
	CandidatesTotal   int `json:"candidatesTotal"`
	HighPriority      int `json:"highPriority"`
	NAIPScored        int `json:"naipScored"`
}

// RunTriageScreening runs the full multi-region regulatory water-violation & unregistered-system
// screening pipeline across the requested counties (or all 43 covered counties when empty).
func (r *Runner) RunTriageScreening(ctx context.Context, counties []string) (*TriageIngestResult, error) {
	if len(counties) == 0 {
		counties = append([]string(nil), catalog.DefaultNorthernCACounties...)
	}
	res := &TriageIngestResult{}

	// 1. County boundaries (Census TIGERweb)
	log.Printf("[triage] 1/6 Fetching Census TIGERweb county boundaries for %d counties...", len(counties))
	if n, err := r.ingestCountyBoundaries(ctx, counties); err != nil {
		log.Printf("[triage] WARN county boundaries: %v", err)
	} else {
		log.Printf("[triage] loaded %d county boundaries", n)
	}

	// 2. SWRCB SAFER Outreach Tool Layer 24 (gives geometry_source & point/buffer for non-SABL systems)
	log.Printf("[triage] 2/6 Fetching SWRCB SAFER Outreach Layer 24 across covered regions...")
	if n, err := r.ingestSAFEROutreachLayer24(ctx); err != nil {
		log.Printf("[triage] WARN SAFER Layer 24: %v", err)
	} else {
		res.SAFERLayer24 = n
		log.Printf("[triage] loaded %d SAFER Layer 24 geometries", n)
	}

	// 3. SWRCB State Small Water Systems (SSWS — 5-14 connections)
	log.Printf("[triage] 3/6 Fetching SWRCB State Small Water Systems (SSWS)...")
	if n, err := r.ingestSSWS(ctx); err != nil {
		log.Printf("[triage] WARN SSWS: %v", err)
	} else {
		res.SSWSCount = n
		log.Printf("[triage] loaded %d State Small Water Systems", n)
	}

	// 4. SWRCB PLSS Domestic Well Groundwater Risk Sections
	log.Printf("[triage] 4/6 Fetching SWRCB PLSS Domestic Well Risk sections...")
	if n, err := r.ingestPLSSDomesticWellRisk(ctx); err != nil {
		log.Printf("[triage] WARN PLSS risk: %v", err)
	} else {
		res.PLSSCount = n
		log.Printf("[triage] loaded %d PLSS domestic well risk sections", n)
	}

	// 5. Track A (High-Signal Facilities) + Track B (2020 Census Compact Clusters) in PostGIS
	log.Printf("[triage] 5/6 Running PostGIS spatial subtraction & Track A/B screening for %d counties...", len(counties))
	candCount, err := r.detectAndScoreCandidates(ctx, counties)
	if err != nil {
		return res, fmt.Errorf("detect candidates: %w", err)
	}
	res.CountiesProcessed = len(counties)
	res.CandidatesTotal = candCount

	// 6. Pure Go 0.3 m USGS NAIP Aerial CV scoring on top candidates per county
	log.Printf("[triage] 6/6 Scoring top candidates with 0.3 m USGS NAIP aerial imagery CV...")
	naipCount := r.scoreCandidatesWithNAIP(ctx, counties)
	res.NAIPScored = naipCount

	// Recompute global ranks across all stored candidates
	_, _ = r.pool.Exec(ctx, `
		WITH ranked AS (
			SELECT candidate_id,
				ROW_NUMBER() OVER (ORDER BY composite_score DESC, vector_score DESC, candidate_id ASC) AS rn
			FROM screening_candidates
		)
		UPDATE screening_candidates sc
		SET rank = ranked.rn
		FROM ranked
		WHERE sc.candidate_id = ranked.candidate_id
	`)

	_ = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM screening_candidates WHERE priority_tier = 'High'`).Scan(&res.HighPriority)
	_ = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM screening_candidates`).Scan(&res.CandidatesTotal)

	log.Printf("[triage] DONE! counties=%d saferL24=%d ssws=%d plss=%d candidates=%d high=%d naip=%d",
		res.CountiesProcessed, res.SAFERLayer24, res.SSWSCount, res.PLSSCount, res.CandidatesTotal, res.HighPriority, res.NAIPScored)
	return res, nil
}

func (r *Runner) ingestCountyBoundaries(ctx context.Context, counties []string) (int, error) {
	fipsList := make([]string, 0, len(counties))
	fipsToCounty := map[string]string{}
	for _, c := range counties {
		cu := strings.ToUpper(strings.TrimSpace(c))
		if f, ok := catalog.CountyFIPS[cu]; ok {
			fipsList = append(fipsList, "'"+f+"'")
			fipsToCounty[f] = cu
		}
	}
	if len(fipsList) == 0 {
		return 0, nil
	}
	feats, err := r.fetchArcGISPaginated(ctx, tigerCountyURL, map[string]string{
		"where":     fmt.Sprintf("STATE='06' AND COUNTY IN (%s)", strings.Join(fipsList, ",")),
		"outFields": "NAME,COUNTY,GEOID",
	}, 100, 2)
	if err != nil {
		return 0, err
	}
	inserted := 0
	for _, f := range feats {
		if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
			continue
		}
		fips := triageStr(f.Properties, "COUNTY")
		county := fipsToCounty[fips]
		if county == "" {
			county = strings.ToUpper(triageStr(f.Properties, "NAME"))
		}
		regCode := ""
		if reg := catalog.RegionForCounty(county); reg != nil {
			regCode = reg.Code
		}
		_, err := r.pool.Exec(ctx, `
			INSERT INTO county_boundaries (fips, county, region_code, geom)
			SELECT $1, $2, $3, g
			FROM (
				SELECT ST_Multi(ST_CollectionExtract(ST_MakeValid(ST_SetSRID(ST_GeomFromGeoJSON($4), 4326)), 3)) AS g
			) sub
			WHERE NOT ST_IsEmpty(g)
			ON CONFLICT (fips) DO UPDATE SET
				county = EXCLUDED.county,
				region_code = EXCLUDED.region_code,
				geom = EXCLUDED.geom
		`, fips, county, regCode, string(f.Geometry))
		if err == nil {
			inserted++
		}
	}
	return inserted, nil
}

func (r *Runner) ingestSAFEROutreachLayer24(ctx context.Context) (int, error) {
	feats, err := r.fetchArcGISPaginated(ctx, saferLayer24URL, map[string]string{
		"geometry":      catalog.CoveredBBoxEnvelope,
		"geometryType":  "esriGeometryEnvelope",
		"inSR":          "4326",
		"spatialRel":    "esriSpatialRelIntersects",
		"orderByFields": "objectid",
		"outFields":     "water_system_number,water_system_name,county,safer_or_aquifer_status,geometry_source,primary_water_source,pws_federal_type,population,service_connections,latitude,longitude",
	}, 1000, 15)
	if err != nil {
		return 0, err
	}
	inserted := 0
	const batchSize = 500
	batch := &pgx.Batch{}
	flush := func() {
		if batch.Len() == 0 {
			return
		}
		br := r.pool.SendBatch(ctx, batch)
		for i := 0; i < batch.Len(); i++ {
			if _, err := br.Exec(); err == nil {
				inserted++
			}
		}
		_ = br.Close()
		batch = &pgx.Batch{}
	}
	for _, f := range feats {
		pwsid := triageStr(f.Properties, "water_system_number")
		if pwsid == "" {
			continue
		}
		county := strings.ToUpper(triageStr(f.Properties, "county"))
		name := triageStr(f.Properties, "water_system_name")
		status := triageStr(f.Properties, "safer_or_aquifer_status")
		geomSrc := triageStr(f.Properties, "geometry_source")
		primSrc := triageStr(f.Properties, "primary_water_source")
		fedType := triageStr(f.Properties, "pws_federal_type")
		pop := triageInt(f.Properties, "population")
		conns := triageInt(f.Properties, "service_connections")
		lat := triageFloat(f.Properties, "latitude")
		lon := triageFloat(f.Properties, "longitude")

		gj := string(f.Geometry)
		if len(f.Geometry) == 0 || gj == "null" {
			if lat == 0 && lon == 0 {
				continue
			}
			gj = fmt.Sprintf(`{"type":"Point","coordinates":[%.6f,%.6f]}`, lon, lat)
		}
		batch.Queue(`
			INSERT INTO safer_outreach_geometries (
				pwsid, name, county, safer_status, geometry_source, primary_source,
				federal_type, population, connections, lat, lon, geom
			)
			SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9,
				CASE WHEN $10 <> 0 THEN $10 ELSE ST_Y(ST_PointOnSurface(g)) END,
				CASE WHEN $11 <> 0 THEN $11 ELSE ST_X(ST_PointOnSurface(g)) END,
				g
			FROM (SELECT ST_MakeValid(ST_SetSRID(ST_GeomFromGeoJSON($12), 4326)) AS g) sub
			WHERE NOT ST_IsEmpty(g)
			ON CONFLICT (pwsid) DO UPDATE SET
				name = EXCLUDED.name,
				county = EXCLUDED.county,
				safer_status = EXCLUDED.safer_status,
				geometry_source = EXCLUDED.geometry_source,
				primary_source = EXCLUDED.primary_source,
				federal_type = EXCLUDED.federal_type,
				population = EXCLUDED.population,
				connections = EXCLUDED.connections,
				lat = EXCLUDED.lat,
				lon = EXCLUDED.lon,
				geom = EXCLUDED.geom
		`, pwsid, name, county, status, geomSrc, primSrc, fedType, pop, conns, lat, lon, gj)
		if batch.Len() >= batchSize {
			flush()
		}
	}
	flush()
	// Backfill safer_status on water_systems where missing
	_, _ = r.pool.Exec(ctx, `
		UPDATE water_systems ws
		SET safer_status = sog.safer_status
		FROM safer_outreach_geometries sog
		WHERE ws.pwsid = sog.pwsid
		  AND (ws.safer_status IS NULL OR ws.safer_status = '')
		  AND sog.safer_status <> ''
	`)
	return inserted, nil
}

func (r *Runner) ingestSSWS(ctx context.Context) (int, error) {
	feats, err := r.fetchArcGISPaginated(ctx, sswsFeatureServerURL, map[string]string{
		"geometry":      catalog.CoveredBBoxEnvelope,
		"geometryType":  "esriGeometryEnvelope",
		"inSR":          "4326",
		"spatialRel":    "esriSpatialRelIntersects",
		"orderByFields": "objectid",
		"outFields":     "pwsid,system_nam,county,connection,owner_type,population,physical,admin_city,latitude,longitude,crbin,wq_2023,ws_risk,se_risk",
	}, 2000, 5)
	if err != nil {
		return 0, err
	}
	inserted := 0
	for _, f := range feats {
		county := strings.ToUpper(triageStr(f.Properties, "county"))
		reg := catalog.RegionForCounty(county)
		if reg == nil {
			continue
		}
		pwsid := triageStr(f.Properties, "pwsid")
		name := triageStr(f.Properties, "system_nam")
		if name == "" {
			name = "Unnamed State Small System"
		}
		lat := triageFloat(f.Properties, "latitude")
		lon := triageFloat(f.Properties, "longitude")
		if (lat == 0 || lon == 0) && len(f.Geometry) > 0 && string(f.Geometry) != "null" {
			var pt struct {
				Coordinates []float64 `json:"coordinates"`
			}
			if json.Unmarshal(f.Geometry, &pt) == nil && len(pt.Coordinates) >= 2 {
				lon, lat = pt.Coordinates[0], pt.Coordinates[1]
			}
		}
		if lat == 0 || lon == 0 {
			continue
		}
		if pwsid == "" {
			pwsid = fmt.Sprintf("SSWS-%s-%.4f-%.4f", reg.Code, lat, lon)
		}
		_, err := r.pool.Exec(ctx, `
			INSERT INTO state_small_water_systems (
				pwsid, name, county, region_code, connections, population, owner_type,
				address, city, combined_risk, wq_risk, ws_risk, se_risk, lat, lon, geom
			) VALUES (
				$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15,
				ST_SetSRID(ST_MakePoint($15, $14), 4326)
			)
			ON CONFLICT (pwsid) DO UPDATE SET
				name = EXCLUDED.name,
				county = EXCLUDED.county,
				region_code = EXCLUDED.region_code,
				connections = EXCLUDED.connections,
				population = EXCLUDED.population,
				owner_type = EXCLUDED.owner_type,
				address = EXCLUDED.address,
				city = EXCLUDED.city,
				combined_risk = EXCLUDED.combined_risk,
				wq_risk = EXCLUDED.wq_risk,
				ws_risk = EXCLUDED.ws_risk,
				se_risk = EXCLUDED.se_risk,
				lat = EXCLUDED.lat,
				lon = EXCLUDED.lon,
				geom = EXCLUDED.geom
		`, pwsid, name, county, reg.Code,
			triageInt(f.Properties, "connection"),
			triageInt(f.Properties, "population"),
			triageStr(f.Properties, "owner_type"),
			triageStr(f.Properties, "physical"),
			triageStr(f.Properties, "admin_city"),
			triageStr(f.Properties, "crbin"),
			triageStr(f.Properties, "wq_2023"),
			triageStr(f.Properties, "ws_risk"),
			triageStr(f.Properties, "se_risk"),
			lat, lon)
		if err == nil {
			inserted++
		}
	}
	return inserted, nil
}

func (r *Runner) ingestPLSSDomesticWellRisk(ctx context.Context) (int, error) {
	// Fetch only PLSS sections with domestic wells or elevated risk to keep storage & MVT tiles crisp.
	feats, err := r.fetchArcGISPaginated(ctx, plssRiskServerURL, map[string]string{
		"where":         "crbin IN ('At-risk','Potentially At-risk') OR dwr_dm_ > 0",
		"geometry":      catalog.CoveredBBoxEnvelope,
		"geometryType":  "esriGeometryEnvelope",
		"inSR":          "4326",
		"spatialRel":    "esriSpatialRelIntersects",
		"orderByFields": "objectid",
		"outFields":     "mtrs,dwr_dm_,crbin,wq_2023,ws_risk,se_risk",
	}, 2000, 20)
	if err != nil {
		return 0, err
	}
	inserted := 0
	const batchSize = 500
	batch := &pgx.Batch{}
	flush := func() {
		if batch.Len() == 0 {
			return
		}
		br := r.pool.SendBatch(ctx, batch)
		for i := 0; i < batch.Len(); i++ {
			if _, err := br.Exec(); err == nil {
				inserted++
			}
		}
		_ = br.Close()
		batch = &pgx.Batch{}
	}
	for _, f := range feats {
		mtrs := triageStr(f.Properties, "mtrs")
		if mtrs == "" || len(f.Geometry) == 0 || string(f.Geometry) == "null" {
			continue
		}
		batch.Queue(`
			INSERT INTO plss_domestic_well_risk (
				mtrs, domestic_wells, combined_risk, wq_risk, ws_risk, se_risk, geom
			)
			SELECT $1, $2, $3, $4, $5, $6, g
			FROM (
				SELECT ST_Multi(ST_CollectionExtract(ST_MakeValid(ST_SetSRID(ST_GeomFromGeoJSON($7), 4326)), 3)) AS g
			) sub
			WHERE NOT ST_IsEmpty(g)
			ON CONFLICT (mtrs) DO UPDATE SET
				domestic_wells = EXCLUDED.domestic_wells,
				combined_risk = EXCLUDED.combined_risk,
				wq_risk = EXCLUDED.wq_risk,
				ws_risk = EXCLUDED.ws_risk,
				se_risk = EXCLUDED.se_risk,
				geom = EXCLUDED.geom
		`, mtrs,
			triageInt(f.Properties, "dwr_dm_"),
			triageStr(f.Properties, "crbin"),
			triageStr(f.Properties, "wq_2023"),
			triageStr(f.Properties, "ws_risk"),
			triageStr(f.Properties, "se_risk"),
			string(f.Geometry))
		if batch.Len() >= batchSize {
			flush()
		}
	}
	flush()
	// Assign county & region_code via PostGIS spatial join against county_boundaries.
	_, _ = r.pool.Exec(ctx, `
		UPDATE plss_domestic_well_risk p
		SET county = cb.county, region_code = cb.region_code
		FROM county_boundaries cb
		WHERE p.county = ''
		  AND ST_Intersects(ST_PointOnSurface(p.geom), cb.geom)
	`)
	return inserted, nil
}

type rawTrackAFacility struct {
	County      string
	Name        string
	Category    string
	Statute     string
	BasePts     int
	UseDesc     string
	Address     string
	APN         string
	AssrURL     string
	BldgSqFt    int
	Acres       float64
	GeomGeoJSON string
}

type candidateDraft struct {
	CandidateID     string
	County          string
	RegionCode      string
	SourceTrack     string
	TriageBucket    string
	Name            string
	Place           string
	Category        string
	Statute         string
	VectorScore     int
	Pop2020         int
	HU2020          int
	DensityHUAcre   float64
	LandAcres       float64
	ParcelCount     int
	TotalBldgSqFt   int
	UseDescriptions []string
	SampleAddresses []string
	APNs            []string
	AssrURL         string
	NearestPWSKm    float64
	NearestPWSName  string
	NearestPWSID    string
	PLSSRiskJSON    []byte
	Reasons         []string
	Lat             float64
	Lon             float64
	GeomGeoJSON     string
}

func (r *Runner) detectAndScoreCandidates(ctx context.Context, counties []string) (int, error) {
	countyFilter := make([]string, 0, len(counties))
	countySetMap := make(map[string]bool, len(counties))
	for _, c := range counties {
		cu := strings.ToUpper(strings.TrimSpace(c))
		if cu != "" && catalog.CountyFIPS[cu] != "" {
			countyFilter = append(countyFilter, cu)
			countySetMap[cu] = true
		}
	}
	if len(countyFilter) == 0 {
		return 0, nil
	}

	// Build reusable PostGIS staging tables on a single pinned connection or regular unlogged tables.
	// Using a dedicated pgx connection guarantees temp tables stay alive for all queries.
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Release()

	// 1. Unified registered coverage mask (SABL + 130m non-SABL SAFER + 130m SSWS),
	// subdivided to <=128 vertices per tile so GiST spatial subtraction runs 100x+ faster.
	_, err = conn.Exec(ctx, `
		CREATE TEMP TABLE tmp_reg_mask (geom geometry(Geometry, 4326)) ON COMMIT PRESERVE ROWS;
		INSERT INTO tmp_reg_mask (geom)
		SELECT ST_Subdivide(ST_MakeValid(geom), 128) FROM service_boundaries WHERE geom IS NOT NULL AND NOT ST_IsEmpty(geom)
		UNION ALL
		SELECT ST_Subdivide(ST_MakeValid(ST_Buffer(geom::geography, 130)::geometry), 128)
		FROM safer_outreach_geometries
		WHERE COALESCE(UPPER(geometry_source), '') <> 'SABL' AND geom IS NOT NULL AND NOT ST_IsEmpty(geom)
		UNION ALL
		SELECT ST_Subdivide(ST_MakeValid(geom), 128)
		FROM safer_outreach_geometries
		WHERE COALESCE(UPPER(geometry_source), '') = 'SABL' AND geom IS NOT NULL AND NOT ST_IsEmpty(geom)
		UNION ALL
		SELECT ST_Subdivide(ST_MakeValid(ST_Buffer(geom::geography, 130)::geometry), 128)
		FROM state_small_water_systems WHERE geom IS NOT NULL;
		CREATE INDEX idx_tmp_reg_mask_g ON tmp_reg_mask USING GIST (geom);
		ANALYZE tmp_reg_mask;
	`)
	if err != nil {
		return 0, fmt.Errorf("create tmp_reg_mask: %w", err)
	}

	// 2. Load TIGERweb Cities & CDPs across covered bbox for human-readable place labels
	_, _ = conn.Exec(ctx, `
		CREATE TEMP TABLE tmp_places (
			name TEXT,
			place_type TEXT,
			geom geometry(Geometry, 4326)
		) ON COMMIT PRESERVE ROWS;
	`)
	for _, layer := range []struct {
		id    int
		ptype string
	}{{25, "City"}, {26, "CDP"}} {
		feats, ferr := r.fetchArcGISPaginated(ctx, fmt.Sprintf("%s/%d/query", tigerPlacesBaseURL, layer.id), map[string]string{
			"where":        "STATE='06'",
			"geometry":     catalog.CoveredBBoxEnvelope,
			"geometryType": "esriGeometryEnvelope",
			"inSR":         "4326",
			"spatialRel":   "esriSpatialRelIntersects",
			"outFields":    "BASENAME,NAME",
		}, 500, 5)
		if ferr != nil {
			log.Printf("[triage] WARN places layer %d: %v", layer.id, ferr)
			continue
		}
		pBatch := &pgx.Batch{}
		flushPlaces := func() {
			if pBatch.Len() == 0 {
				return
			}
			br := conn.SendBatch(ctx, pBatch)
			for i := 0; i < pBatch.Len(); i++ {
				_, _ = br.Exec()
			}
			_ = br.Close()
			pBatch = &pgx.Batch{}
		}
		for _, f := range feats {
			if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
				continue
			}
			nm := triageStr(f.Properties, "BASENAME", "NAME")
			if nm == "" {
				continue
			}
			pBatch.Queue(`
				INSERT INTO tmp_places (name, place_type, geom)
				SELECT $1, $2, ST_MakeValid(ST_SetSRID(ST_GeomFromGeoJSON($3), 4326))
			`, nm, layer.ptype, string(f.Geometry))
			if pBatch.Len() >= 250 {
				flushPlaces()
			}
		}
		flushPlaces()
	}
	_, _ = conn.Exec(ctx, `CREATE INDEX idx_tmp_places_g ON tmp_places USING GIST (geom); ANALYZE tmp_places;`)

	// Helper: enrich geometry with place, nearest CWS, major muni edge, and PLSS risk via PostGIS.
	type enrichInfo struct {
		Place          string
		NearestPWSKm   float64
		NearestPWSName string
		NearestPWSID   string
		IsMuniEdge     bool
		PLSSMTRS       string
		PLSSWells      int
		PLSSRisk       string
		PLSSWQ         string
		PLSSWS         string
		PLSSSE         string
	}
	enrichGeom := func(gj string) enrichInfo {
		var ei enrichInfo
		ei.Place = "Unincorporated"
		ei.PLSSRisk = "Not Assessed"
		_ = conn.QueryRow(ctx, `
			WITH q AS (SELECT ST_MakeValid(ST_SetSRID(ST_GeomFromGeoJSON($1), 4326)) AS g),
			pt AS (SELECT ST_PointOnSurface(g) AS p FROM q),
			pl AS (
				SELECT
					CASE
						WHEN ST_Contains(tp.geom, pt.p) THEN
							CASE WHEN tp.place_type = 'CDP' THEN tp.name || ' (CDP)' ELSE tp.name END
						ELSE 'Near ' || tp.name
					END AS label
				FROM tmp_places tp, pt
				ORDER BY ST_Contains(tp.geom, pt.p) DESC, tp.geom <-> pt.p
				LIMIT 1
			),
			cws AS (
				SELECT
					sb.pwsid,
					sb.water_system_name,
					ROUND((ST_Distance(sb.geom::geography, q.g::geography) / 1000.0)::numeric, 2)::double precision AS dist_km,
					COALESCE(ws.population, 0) AS pop
				FROM service_boundaries sb
				LEFT JOIN water_systems ws ON ws.pwsid = sb.pwsid
				CROSS JOIN q
				WHERE UPPER(COALESCE(ws.federal_type, '')) = 'COMMUNITY' OR COALESCE(ws.population, 0) >= 500
				ORDER BY sb.geom <-> q.g
				LIMIT 1
			),
			plss AS (
				SELECT mtrs, domestic_wells, combined_risk, wq_risk, ws_risk, se_risk
				FROM plss_domestic_well_risk p, q
				WHERE ST_Intersects(p.geom, q.g)
				ORDER BY domestic_wells DESC
				LIMIT 1
			)
			SELECT
				COALESCE((SELECT label FROM pl), 'Unincorporated'),
				COALESCE((SELECT dist_km FROM cws), 0),
				COALESCE((SELECT water_system_name FROM cws), ''),
				COALESCE((SELECT pwsid FROM cws), ''),
				COALESCE((SELECT ((dist_km <= 0.05 AND pop >= 1000) OR (dist_km <= 0.3 AND pop >= 5000)) FROM cws), FALSE),
				COALESCE((SELECT mtrs FROM plss), ''),
				COALESCE((SELECT domestic_wells FROM plss), 0),
				COALESCE((SELECT NULLIF(combined_risk, '') FROM plss), 'Not Assessed'),
				COALESCE((SELECT wq_risk FROM plss), ''),
				COALESCE((SELECT ws_risk FROM plss), ''),
				COALESCE((SELECT se_risk FROM plss), '')
		`, gj).Scan(
			&ei.Place,
			&ei.NearestPWSKm, &ei.NearestPWSName, &ei.NearestPWSID, &ei.IsMuniEdge,
			&ei.PLSSMTRS, &ei.PLSSWells, &ei.PLSSRisk, &ei.PLSSWQ, &ei.PLSSWS, &ei.PLSSSE,
		)
		return ei
	}

	allDrafts := make([]candidateDraft, 0, 512)

	// -------------------------------------------------------------------------
	// TRACK A-1: Contra Costa Live County Assessor Parcels (full pilot parity)
	// -------------------------------------------------------------------------
	if countySetMap["CONTRA COSTA"] {
		log.Printf("[triage] Track A (Contra Costa Assessor): fetching high-signal USE_CODE parcels...")
		useCodes := make([]string, 0, len(contraCostaHighSignalUseCodes))
		for uc := range contraCostaHighSignalUseCodes {
			useCodes = append(useCodes, fmt.Sprintf("%d", uc))
		}
		sort.Strings(useCodes)
		feats, ferr := r.fetchArcGISPaginated(ctx, ccAssessorParcelsURL, map[string]string{
			"where":         fmt.Sprintf("USE_CODE IN (%s) AND (IMP_VAL > 0 OR BLDG_SQFT > 0)", strings.Join(useCodes, ",")),
			"orderByFields": "OBJECTID",
			"outFields":     "APN,parcel_dashes,USE_CODE,Description,full_address_display,s_city,ACREAGE,BLDG_SQFT,IMP_VAL,assr_url",
		}, 1000, 15)
		if ferr != nil {
			log.Printf("[triage] WARN Contra Costa Assessor: %v", ferr)
		} else {
			_, _ = conn.Exec(ctx, `
				CREATE TEMP TABLE tmp_cc_parcels (
					apn TEXT, use_code INT, use_desc TEXT, addr TEXT, city TEXT,
					acres DOUBLE PRECISION, bldg_sqft INT, assr_url TEXT,
					geom geometry(Geometry, 4326)
				) ON COMMIT PRESERVE ROWS;
			`)
			for _, f := range feats {
				if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
					continue
				}
				apn := triageStr(f.Properties, "parcel_dashes", "APN")
				uc := triageInt(f.Properties, "USE_CODE")
				desc := triageStr(f.Properties, "Description")
				addr := triageStr(f.Properties, "full_address_display")
				city := triageStr(f.Properties, "s_city")
				acres := triageFloat(f.Properties, "ACREAGE")
				sqft := triageInt(f.Properties, "BLDG_SQFT")
				aurl := triageStr(f.Properties, "assr_url")
				_, _ = conn.Exec(ctx, `
					INSERT INTO tmp_cc_parcels
					SELECT $1, $2, $3, $4, $5, $6, $7, $8, g
					FROM (SELECT ST_MakeValid(ST_SetSRID(ST_GeomFromGeoJSON($9), 4326)) AS g) s
					WHERE NOT ST_IsEmpty(g)
					  AND NOT EXISTS (
						SELECT 1 FROM tmp_reg_mask m
						WHERE ST_DWithin(m.geom, ST_PointOnSurface(g), 0.0005)
						  AND ST_DWithin(m.geom::geography, ST_PointOnSurface(g)::geography, 45)
					  )
				`, apn, uc, desc, addr, city, acres, sqft, aurl, string(f.Geometry))
			}

			rows, qerr := conn.Query(ctx, `
				WITH clustered AS (
					SELECT *,
						ST_ClusterDBSCAN(ST_Transform(geom, 3857), eps := 150, minpoints := 1) OVER () AS cid
					FROM tmp_cc_parcels
				),
				agg AS (
					SELECT
						cid,
						COUNT(*) AS parcel_count,
						COALESCE(SUM(bldg_sqft), 0)::int AS total_sqft,
						ROUND(COALESCE(SUM(acres), 0)::numeric, 2)::double precision AS total_acres,
						ARRAY_AGG(DISTINCT use_desc) FILTER (WHERE use_desc <> '') AS use_descs,
						ARRAY_AGG(DISTINCT addr) FILTER (WHERE addr <> '' AND UPPER(addr) NOT LIKE '%NO ADDRESS%') AS addrs,
						ARRAY_AGG(DISTINCT apn) FILTER (WHERE apn <> '') AS apns,
						(ARRAY_AGG(use_code ORDER BY bldg_sqft DESC))[1] AS top_uc,
						(ARRAY_AGG(city ORDER BY bldg_sqft DESC))[1] AS top_city,
						COALESCE((ARRAY_AGG(assr_url ORDER BY bldg_sqft DESC) FILTER (WHERE assr_url <> ''))[1], '') AS top_url,
						ST_SimplifyPreserveTopology(ST_Union(geom), 0.00005) AS ugeom
					FROM clustered
					GROUP BY cid
				)
				SELECT
					parcel_count, total_sqft, total_acres,
					COALESCE(use_descs, '{}'), COALESCE(addrs, '{}'), COALESCE(apns, '{}'),
					top_uc, COALESCE(top_city, ''), top_url,
					ST_Y(ST_PointOnSurface(ugeom)), ST_X(ST_PointOnSurface(ugeom)),
					ST_AsGeoJSON(ugeom, 5)
				FROM agg
			`)
			if qerr == nil {
				type ccClusterRow struct {
					pcnt, sqft, topUC int
					acres, lat, lon   float64
					useDescs, addrs, apns []string
					topCity, topURL, gj   string
				}
				var ccRows []ccClusterRow
				for rows.Next() {
					var rRow ccClusterRow
					if rows.Scan(&rRow.pcnt, &rRow.sqft, &rRow.acres, &rRow.useDescs, &rRow.addrs, &rRow.apns, &rRow.topUC, &rRow.topCity, &rRow.topURL, &rRow.lat, &rRow.lon, &rRow.gj) == nil {
						ccRows = append(ccRows, rRow)
					}
				}
				rows.Close()

				ccCount := 0
				for _, rRow := range ccRows {
					pcnt, sqft, topUC := rRow.pcnt, rRow.sqft, rRow.topUC
					acres, lat, lon := rRow.acres, rRow.lat, rRow.lon
					useDescs, addrs, apns := rRow.useDescs, rRow.addrs, rRow.apns
					topCity, topURL, gj := rRow.topCity, rRow.topURL, rRow.gj
					meta, ok := contraCostaHighSignalUseCodes[topUC]
					if !ok {
						meta = ccUseCodeMeta{"Unserved Facility", "HSC § 116275", 20}
					}
					ei := enrichGeom(gj)
					score := meta.BasePts + 18
					if ei.IsMuniEdge {
						score = meta.BasePts + 4
					}
					reasons := []string{
						fmt.Sprintf("Improved Assessor parcel (%s) outside all registered SABL/SAFER/SSWS boundaries", strings.Join(firstN(useDescs, 2), ", ")),
					}
					bucket := "Potential Unregistered System"
					cat := meta.Category
					if ei.IsMuniEdge {
						bucket = "SABL Boundary Gap Check"
						cat = "Verify Municipal Connection / " + meta.Category
						reasons = append(reasons, fmt.Sprintf("Borders %s (%.2f km) — verify municipal tie-in (SABL gap) vs onsite well", ei.NearestPWSName, ei.NearestPWSKm))
					} else {
						reasons = append(reasons, fmt.Sprintf("Isolated %.2f km from nearest registered CWS (%s) — high likelihood of onsite well/private water system", ei.NearestPWSKm, ei.NearestPWSName))
					}
					if sqft >= 10000 {
						score += 14
						reasons = append(reasons, fmt.Sprintf("Large structure footprint (%d sq ft) strongly indicates ≥25 occupants/visitors", sqft))
					} else if sqft >= 2500 {
						score += 8
						reasons = append(reasons, fmt.Sprintf("Structure footprint (%d sq ft)", sqft))
					}
					if pcnt >= 2 {
						score += 6
						reasons = append(reasons, fmt.Sprintf("Multi-parcel complex (%d contiguous high-signal parcels)", pcnt))
					}
					if ei.PLSSRisk == "At-risk" || ei.PLSSRisk == "High" {
						score += 14
						reasons = append(reasons, fmt.Sprintf("Located in SWRCB '%s' groundwater risk PLSS section (%d mapped domestic wells)", ei.PLSSRisk, ei.PLSSWells))
					} else if ei.PLSSRisk == "Potentially At-risk" || ei.PLSSRisk == "Medium" {
						score += 8
						reasons = append(reasons, fmt.Sprintf("Located in SWRCB '%s' groundwater risk PLSS section", ei.PLSSRisk))
					}
					if score > 95 {
						score = 95
					}
					shortUse := "Facility"
					if len(useDescs) > 0 {
						shortUse = strings.TrimSpace(strings.Split(strings.Split(useDescs[0], "(")[0], ",")[0])
					}
					addrTag := ei.Place
					if len(addrs) > 0 {
						addrTag = strings.TrimSpace(strings.Split(addrs[0], ",")[0])
					} else if len(apns) > 0 {
						if topCity != "" {
							addrTag = fmt.Sprintf("%s (APN %s)", topCity, apns[0])
						} else {
							addrTag = fmt.Sprintf("%s (APN %s)", ei.Place, apns[0])
						}
					}
					plssJSON, _ := json.Marshal(map[string]any{
						"mtrs":           ei.PLSSMTRS,
						"domestic_wells": ei.PLSSWells,
						"combined_risk":  ei.PLSSRisk,
						"wq_risk":        ei.PLSSWQ,
						"ws_risk":        ei.PLSSWS,
						"se_risk":        ei.PLSSSE,
					})
					allDrafts = append(allDrafts, candidateDraft{
						County:          "CONTRA COSTA",
						RegionCode:      "R2",
						SourceTrack:     "Assessor Facility",
						TriageBucket:    bucket,
						Name:            fmt.Sprintf("%s — %s", shortUse, addrTag),
						Place:           ei.Place,
						Category:        cat,
						Statute:         meta.Statute,
						VectorScore:     score,
						LandAcres:       acres,
						ParcelCount:     pcnt,
						TotalBldgSqFt:   sqft,
						UseDescriptions: firstN(useDescs, 3),
						SampleAddresses: firstN(addrs, 4),
						APNs:            firstN(apns, 6),
						AssrURL:         topURL,
						NearestPWSKm:    ei.NearestPWSKm,
						NearestPWSName:  ei.NearestPWSName,
						NearestPWSID:    ei.NearestPWSID,
						PLSSRiskJSON:    plssJSON,
						Reasons:         reasons,
						Lat:             lat,
						Lon:             lon,
						GeomGeoJSON:     gj,
					})
					ccCount++
				}
				log.Printf("[triage] Track A (Contra Costa Assessor): %d unserved facility sites", ccCount)
			}
		}
	}

	// -------------------------------------------------------------------------
	// TRACK A-2: Statewide CA CDE Active Public Schools + CalHHS Healthcare Facilities
	// across ALL target counties!
	// -------------------------------------------------------------------------
	log.Printf("[triage] Track A (Statewide CDE Schools + CalHHS Healthcare) across %d counties...", len(countyFilter))
	stateFacAdded := 0
	type stateFacRow struct {
		county, name, cat, statute, useDesc, addr string
		basePts                                   int
		lat, lon                                  float64
	}
	var stateFacs []stateFacRow

	// 2a. CA CDE Active Schools
	if schoolFeats, err := r.fetchArcGISPaginated(ctx, caCDESchoolsURL, map[string]string{
		"where":         "Status='Active'",
		"geometry":      catalog.CoveredBBoxEnvelope,
		"geometryType":  "esriGeometryEnvelope",
		"inSR":          "4326",
		"spatialRel":    "esriSpatialRelIntersects",
		"orderByFields": "OBJECTID",
		"outFields":     "SchoolName,CountyName,DistrictName,SchoolType,SchoolLevel,EnrollTotal",
	}, 1000, 10); err == nil {
		for _, f := range schoolFeats {
			cu := strings.ToUpper(triageStr(f.Properties, "CountyName"))
			if !countySetMap[cu] {
				continue
			}
			var pt struct {
				Coordinates []float64 `json:"coordinates"`
			}
			if json.Unmarshal(f.Geometry, &pt) != nil || len(pt.Coordinates) < 2 {
				continue
			}
			name := triageStr(f.Properties, "SchoolName")
			if name == "" || nonCampusSchoolRe.MatchString(name) {
				continue
			}
			enroll := triageInt(f.Properties, "EnrollTotal")
			pts := 35
			if enroll >= 100 {
				pts = 40
			}
			desc := fmt.Sprintf("CA CDE Public School (%s)", triageStr(f.Properties, "SchoolLevel", "SchoolType"))
			if enroll > 0 {
				desc = fmt.Sprintf("CA CDE Public School (%d students)", enroll)
			}
			stateFacs = append(stateFacs, stateFacRow{
				county:  cu,
				name:    name,
				cat:     "Potential NTNCWS (Public School)",
				statute: "HSC § 116275(k)",
				useDesc: desc,
				addr:    triageStr(f.Properties, "DistrictName"),
				basePts: pts,
				lat:     pt.Coordinates[1],
				lon:     pt.Coordinates[0],
			})
		}
	} else {
		log.Printf("[triage] WARN CDE Schools: %v", err)
	}

	// 2b. CalHHS Active Licensed Healthcare / Care Facilities
	if hhsFeats, err := r.fetchArcGISPaginated(ctx, caCalHHSFacilitiesURL, map[string]string{
		"where":         "FacilityStatus='A'",
		"geometry":      catalog.CoveredBBoxEnvelope,
		"geometryType":  "esriGeometryEnvelope",
		"inSR":          "4326",
		"spatialRel":    "esriSpatialRelIntersects",
		"orderByFields": "ObjectId",
		"outFields":     "FacilityName,LicenseType,StreetNbr,StreetName,City,County",
	}, 1000, 10); err == nil {
		for _, f := range hhsFeats {
			cu := strings.ToUpper(triageStr(f.Properties, "County"))
			if !countySetMap[cu] {
				continue
			}
			var pt struct {
				Coordinates []float64 `json:"coordinates"`
			}
			if json.Unmarshal(f.Geometry, &pt) != nil || len(pt.Coordinates) < 2 {
				continue
			}
			name := triageStr(f.Properties, "FacilityName")
			if name == "" {
				continue
			}
			lic := triageStr(f.Properties, "LicenseType")
			addr := strings.TrimSpace(triageStr(f.Properties, "StreetNbr") + " " + triageStr(f.Properties, "StreetName") + ", " + triageStr(f.Properties, "City"))
			stateFacs = append(stateFacs, stateFacRow{
				county:  cu,
				name:    name,
				cat:     "Potential CWS/NTNCWS (Healthcare / Care Facility)",
				statute: "HSC § 116275(i)/(k)",
				useDesc: fmt.Sprintf("CalHHS Licensed Facility (%s)", lic),
				addr:    strings.Trim(addr, ", "),
				basePts: 32,
				lat:     pt.Coordinates[1],
				lon:     pt.Coordinates[0],
			})
		}
	} else {
		log.Printf("[triage] WARN CalHHS Facilities: %v", err)
	}

	for _, sf := range stateFacs {
		var covered bool
		err := conn.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM tmp_reg_mask m
				WHERE ST_DWithin(m.geom, ST_SetSRID(ST_MakePoint($1, $2), 4326), 0.0012)
				  AND ST_DWithin(m.geom::geography, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography, 100)
			)
		`, sf.lon, sf.lat).Scan(&covered)
		if err != nil || covered {
			continue
		}
		// Avoid duplicating a Contra Costa Assessor site already within 120m
		dup := false
		for _, existing := range allDrafts {
			if existing.County == sf.county && math.Abs(existing.Lat-sf.lat) < 0.0011 && math.Abs(existing.Lon-sf.lon) < 0.0014 {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		gj := fmt.Sprintf(`{"type":"Point","coordinates":[%.6f,%.6f]}`, sf.lon, sf.lat)
		ei := enrichGeom(gj)
		regCode := ""
		if reg := catalog.RegionForCounty(sf.county); reg != nil {
			regCode = reg.Code
		}
		score := sf.basePts + 16
		bucket := "Potential Unregistered System"
		cat := sf.cat
		reasons := []string{
			fmt.Sprintf("%s located outside all registered SWRCB SABL, SAFER Layer 24, and SSWS boundaries", sf.useDesc),
		}
		if ei.IsMuniEdge {
			bucket = "SABL Boundary Gap Check"
			cat = "Verify Municipal Connection / " + sf.cat
			score = sf.basePts + 4
			reasons = append(reasons, fmt.Sprintf("Borders %s (%.2f km) — verify municipal tie-in (SABL gap) vs onsite well", ei.NearestPWSName, ei.NearestPWSKm))
		} else {
			reasons = append(reasons, fmt.Sprintf("Isolated %.2f km from nearest registered CWS (%s)", ei.NearestPWSKm, ei.NearestPWSName))
		}
		if ei.PLSSRisk == "At-risk" || ei.PLSSRisk == "High" {
			score += 14
			reasons = append(reasons, fmt.Sprintf("Located in SWRCB '%s' groundwater risk PLSS section (%d mapped domestic wells)", ei.PLSSRisk, ei.PLSSWells))
		} else if ei.PLSSRisk == "Potentially At-risk" || ei.PLSSRisk == "Medium" {
			score += 8
			reasons = append(reasons, fmt.Sprintf("Located in SWRCB '%s' groundwater risk PLSS section", ei.PLSSRisk))
		}
		if score > 95 {
			score = 95
		}
		plssJSON, _ := json.Marshal(map[string]any{
			"mtrs":           ei.PLSSMTRS,
			"domestic_wells": ei.PLSSWells,
			"combined_risk":  ei.PLSSRisk,
			"wq_risk":        ei.PLSSWQ,
			"ws_risk":        ei.PLSSWS,
			"se_risk":        ei.PLSSSE,
		})
		addrs := []string{}
		if sf.addr != "" {
			addrs = []string{sf.addr}
		}
		allDrafts = append(allDrafts, candidateDraft{
			County:          sf.county,
			RegionCode:      regCode,
			SourceTrack:     "Institutional Facility",
			TriageBucket:    bucket,
			Name:            sf.name,
			Place:           ei.Place,
			Category:        cat,
			Statute:         sf.statute,
			VectorScore:     score,
			ParcelCount:     1,
			UseDescriptions: []string{sf.useDesc},
			SampleAddresses: addrs,
			NearestPWSKm:    ei.NearestPWSKm,
			NearestPWSName:  ei.NearestPWSName,
			NearestPWSID:    ei.NearestPWSID,
			PLSSRiskJSON:    plssJSON,
			Reasons:         reasons,
			Lat:             sf.lat,
			Lon:             sf.lon,
			GeomGeoJSON:     gj,
		})
		stateFacAdded++
	}
	log.Printf("[triage] Track A (Statewide Schools + Healthcare): %d unserved facilities", stateFacAdded)

	// -------------------------------------------------------------------------
	// TRACK B: 2020 Census Compact Populated Blocks Outside Coverage (ALL counties!)
	// -------------------------------------------------------------------------
	_, _ = conn.Exec(ctx, `
		CREATE TEMP TABLE tmp_blocks (
			county TEXT,
			geoid TEXT,
			pop INT,
			hu INT,
			arealand DOUBLE PRECISION,
			geom geometry(Geometry, 4326)
		) ON COMMIT PRESERVE ROWS;
	`)

	for ci, county := range countyFilter {
		fips := catalog.CountyFIPS[county]
		if fips == "" {
			continue
		}
		// Only compact blocks (<= 80 acres = 324,000 m²) with population or housing units.
		feats, ferr := r.fetchArcGISPaginated(ctx, tigerBlocks2020URL, map[string]string{
			"where":         fmt.Sprintf("STATE='06' AND COUNTY='%s' AND (POP100 > 0 OR HU100 > 0) AND AREALAND <= 324000", fips),
			"orderByFields": "OBJECTID",
			"outFields":     "GEOID,POP100,HU100,AREALAND",
		}, 1000, 35)
		if ferr != nil {
			log.Printf("[triage] WARN Track B blocks %s: %v", county, ferr)
			continue
		}
		_, _ = conn.Exec(ctx, `TRUNCATE TABLE tmp_blocks`)
		_, _ = conn.Exec(ctx, `DROP INDEX IF EXISTS idx_tmp_blocks_g`)
		bBatch := &pgx.Batch{}
		flushBlocks := func() {
			if bBatch.Len() == 0 {
				return
			}
			br := conn.SendBatch(ctx, bBatch)
			for i := 0; i < bBatch.Len(); i++ {
				_, _ = br.Exec()
			}
			_ = br.Close()
			bBatch = &pgx.Batch{}
		}
		for _, f := range feats {
			if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
				continue
			}
			pop := triageInt(f.Properties, "POP100")
			hu := triageInt(f.Properties, "HU100")
			if pop <= 0 && hu <= 0 {
				continue
			}
			bBatch.Queue(`
				INSERT INTO tmp_blocks (county, geoid, pop, hu, arealand, geom)
				SELECT $1, $2, $3, $4, $5, g
				FROM (SELECT ST_MakeValid(ST_SetSRID(ST_GeomFromGeoJSON($6), 4326)) AS g) s
				WHERE NOT ST_IsEmpty(g)
			`, county, triageStr(f.Properties, "GEOID"), pop, hu, triageFloat(f.Properties, "AREALAND"), string(f.Geometry))
			if bBatch.Len() >= 500 {
				flushBlocks()
			}
		}
		flushBlocks()
		_, _ = conn.Exec(ctx, `CREATE INDEX idx_tmp_blocks_g ON tmp_blocks USING GIST (geom); ANALYZE tmp_blocks;`)

		// Spatial subtraction & DBSCAN clustering directly in PostGIS!
		rows, qerr := conn.Query(ctx, `
			WITH pts AS (
				SELECT b.geoid, b.pop, b.hu, b.arealand, b.geom, ST_PointOnSurface(b.geom) AS pt
				FROM tmp_blocks b
			),
			outside_pts AS (
				SELECT p.geoid, p.pop, p.hu, p.arealand, p.geom
				FROM pts p
				WHERE NOT EXISTS (
					SELECT 1 FROM tmp_reg_mask m
					WHERE ST_DWithin(m.geom, p.pt, 0.00045)
				)
			),
			uncov AS (
				SELECT b.geoid, b.pop, b.hu, b.arealand, b.geom
				FROM outside_pts b
				WHERE (
					COALESCE((
						SELECT ST_Area(ST_Intersection(b.geom, ST_Union(m.geom)))
						FROM tmp_reg_mask m
						WHERE ST_Intersects(m.geom, b.geom)
					), 0) / GREATEST(ST_Area(b.geom), 1e-12)
				) <= 0.35
			),
			clustered AS (
				SELECT *,
					ST_ClusterDBSCAN(ST_Transform(geom, 3857), eps := 160, minpoints := 1) OVER () AS cid
				FROM uncov
			),
			agg AS (
				SELECT
					cid,
					SUM(pop)::int AS pop_2020,
					SUM(hu)::int AS hu_2020,
					COUNT(*)::int AS block_count,
					ROUND((SUM(arealand) / 4046.856)::numeric, 1)::double precision AS land_acres,
					ST_SimplifyPreserveTopology(ST_Union(geom), 0.00010) AS ugeom
				FROM clustered
				GROUP BY cid
				HAVING SUM(hu) >= 5 OR SUM(pop) >= 15
			)
			SELECT
				pop_2020, hu_2020, block_count, GREATEST(land_acres, 0.25),
				ST_Y(ST_PointOnSurface(ugeom)), ST_X(ST_PointOnSurface(ugeom)),
				ST_AsGeoJSON(ugeom, 4)
			FROM agg
			ORDER BY (hu_2020 * 2 + pop_2020) DESC
			LIMIT 45
		`)
		if qerr != nil {
			log.Printf("[triage] WARN Track B cluster %s: %v", county, qerr)
			continue
		}
		regCode := ""
		if reg := catalog.RegionForCounty(county); reg != nil {
			regCode = reg.Code
		}
		type tbClusterRow struct {
			pop, hu, bcnt   int
			acres, lat, lon float64
			gj              string
		}
		var tbRows []tbClusterRow
		for rows.Next() {
			var rRow tbClusterRow
			if rows.Scan(&rRow.pop, &rRow.hu, &rRow.bcnt, &rRow.acres, &rRow.lat, &rRow.lon, &rRow.gj) == nil {
				tbRows = append(tbRows, rRow)
			}
		}
		rows.Close()

		cCount := 0
		for _, rRow := range tbRows {
			pop, hu := rRow.pop, rRow.hu
			acres, lat, lon, gj := rRow.acres, rRow.lat, rRow.lon, rRow.gj
			dens := math.Round((float64(hu)/math.Max(acres, 0.25))*100.0) / 100.0
			ei := enrichGeom(gj)
			reasons := []string{}
			score := 0
			bucket := "Potential Unregistered System"
			var category, statute string
			if ei.IsMuniEdge {
				bucket = "SABL Boundary Gap Check"
				category = "Unmapped Subdivision / SABL Boundary Gap"
				statute = "SABL Verification / HSC § 116275(i)"
				if hu >= 15 || pop >= 25 {
					score += 24
				} else {
					score += 14
				}
				reasons = append(reasons, fmt.Sprintf("%d HU / %d residents (%.2f HU/acre) directly bordering %s — check if served by municipal main or unincorporated enclave", hu, pop, dens, ei.NearestPWSName))
			} else if hu >= 15 || pop >= 25 {
				if dens >= 0.45 {
					category = "Potential Unregistered CWS (Dense Residential)"
					statute = "HSC § 116275(i): ≥15 connections or ≥25 residents"
					score += 48
					reasons = append(reasons, fmt.Sprintf("Exceeds PWS threshold (%d HU / %d residents) at compact density (%.2f HU/acre), %.2f km outside nearest CWS", hu, pop, dens, ei.NearestPWSKm))
				} else {
					category = "Rural Residential Cluster (Verify Shared vs Domestic Wells)"
					statute = "HSC § 116275(i) / (n): Verify piped distribution"
					bucket = "Likely Private Wells"
					score += 34
					reasons = append(reasons, fmt.Sprintf("%d HU / %d residents outside SABL (%.2f HU/acre), %.2f km from %s", hu, pop, dens, ei.NearestPWSKm, ei.NearestPWSName))
				}
			} else {
				category = "Potential Unregistered SSWS (5–14 Connections)"
				statute = "HSC § 116275(n): 5–14 service connections (County LPA)"
				if dens >= 0.30 {
					score += 30
				} else {
					score += 20
				}
				reasons = append(reasons, fmt.Sprintf("%d HU / %d residents in SSWS statutory range (%.2f HU/acre), %.2f km from %s", hu, pop, dens, ei.NearestPWSKm, ei.NearestPWSName))
			}
			if pop >= 100 {
				score += 12
			} else if pop >= 50 {
				score += 8
			} else if pop >= 25 {
				score += 4
			}
			if ei.PLSSRisk == "At-risk" || ei.PLSSRisk == "High" {
				score += 14
				reasons = append(reasons, fmt.Sprintf("SWRCB PLSS groundwater risk is '%s' (%d mapped domestic wells)", ei.PLSSRisk, ei.PLSSWells))
			} else if ei.PLSSRisk == "Potentially At-risk" || ei.PLSSRisk == "Medium" {
				score += 8
				reasons = append(reasons, fmt.Sprintf("SWRCB PLSS groundwater risk is '%s'", ei.PLSSRisk))
			}
			if score > 95 {
				score = 95
			}
			plssJSON, _ := json.Marshal(map[string]any{
				"mtrs":           ei.PLSSMTRS,
				"domestic_wells": ei.PLSSWells,
				"combined_risk":  ei.PLSSRisk,
				"wq_risk":        ei.PLSSWQ,
				"ws_risk":        ei.PLSSWS,
				"se_risk":        ei.PLSSSE,
			})
			allDrafts = append(allDrafts, candidateDraft{
				County:          county,
				RegionCode:      regCode,
				SourceTrack:     "Census Residential Cluster",
				TriageBucket:    bucket,
				Name:            fmt.Sprintf("%s (%d HU / %d pop)", ei.Place, hu, pop),
				Place:           ei.Place,
				Category:        category,
				Statute:         statute,
				VectorScore:     score,
				Pop2020:         pop,
				HU2020:          hu,
				DensityHUAcre:   dens,
				LandAcres:       acres,
				NearestPWSKm:    ei.NearestPWSKm,
				NearestPWSName:  ei.NearestPWSName,
				NearestPWSID:    ei.NearestPWSID,
				PLSSRiskJSON:    plssJSON,
				Reasons:         reasons,
				Lat:             lat,
				Lon:             lon,
				GeomGeoJSON:     gj,
			})
			cCount++
		}
		log.Printf("[triage] Track B [%d/%d] %s: %d blocks fetched -> %d unserved clusters", ci+1, len(countyFilter), county, len(feats), cCount)
	}

	// Sort drafts per county and assign deterministic candidate IDs (e.g. CA-013-001)
	sort.Slice(allDrafts, func(i, j int) bool {
		if allDrafts[i].County != allDrafts[j].County {
			return allDrafts[i].County < allDrafts[j].County
		}
		ui := allDrafts[i].TriageBucket == "Potential Unregistered System"
		uj := allDrafts[j].TriageBucket == "Potential Unregistered System"
		if ui != uj {
			return ui
		}
		return allDrafts[i].VectorScore > allDrafts[j].VectorScore
	})

	// Replace existing candidates for the processed counties cleanly.
	_, err = r.pool.Exec(ctx, `DELETE FROM screening_candidates WHERE UPPER(county) = ANY($1)`, countyFilter)
	if err != nil {
		return 0, fmt.Errorf("clear old candidates: %w", err)
	}

	perCountyIdx := map[string]int{}
	inserted := 0
	for i := range allDrafts {
		d := &allDrafts[i]
		perCountyIdx[d.County]++
		fips := catalog.CountyFIPS[d.County]
		if fips == "" {
			fips = "000"
		}
		d.CandidateID = fmt.Sprintf("CA-%s-%03d", fips, perCountyIdx[d.County])
		comp, tier := ComputeCompositeScore(d.VectorScore, 0, false)
		_, err := r.pool.Exec(ctx, `
			INSERT INTO screening_candidates (
				candidate_id, county, region_code, source_track, triage_bucket,
				name, place, category, statute, vector_score, cv_score, composite_score, priority_tier,
				pop_2020, hu_2020, density_hu_acre, land_acres, parcel_count, total_bldg_sqft,
				use_descriptions, sample_addresses, apns, assr_url,
				nearest_pws_km, nearest_pws_name, nearest_pws_id, plss_risk_json, reasons,
				lat, lon, geom, updated_at
			)
			SELECT
				$1, $2, $3, $4, $5,
				$6, $7, $8, $9, $10, 0, $11, $12,
				$13, $14, $15, $16, $17, $18,
				$19, $20, $21, $22,
				$23, $24, $25, $26::jsonb, $27,
				$28, $29, ST_MakeValid(ST_SetSRID(ST_GeomFromGeoJSON($30), 4326)), NOW()
		`,
			d.CandidateID, d.County, d.RegionCode, d.SourceTrack, d.TriageBucket,
			d.Name, d.Place, d.Category, d.Statute, d.VectorScore, comp, tier,
			d.Pop2020, d.HU2020, d.DensityHUAcre, d.LandAcres, d.ParcelCount, d.TotalBldgSqFt,
			d.UseDescriptions, d.SampleAddresses, d.APNs, d.AssrURL,
			d.NearestPWSKm, d.NearestPWSName, d.NearestPWSID, string(d.PLSSRiskJSON), d.Reasons,
			d.Lat, d.Lon, d.GeomGeoJSON,
		)
		if err == nil {
			inserted++
		}
	}
	return inserted, nil
}

func (r *Runner) scoreCandidatesWithNAIP(ctx context.Context, counties []string) int {
	// Score top 28 candidates for Contra Costa and top 8 per other county concurrently.
	type job struct {
		id          string
		lat, lon    float64
		vectorScore int
		halfW       float64
	}
	var jobs []job
	rows, err := r.pool.Query(ctx, `
		WITH ranked AS (
			SELECT candidate_id, county, source_track, lat, lon, vector_score,
				ROW_NUMBER() OVER (
					PARTITION BY county
					ORDER BY (triage_bucket = 'Potential Unregistered System') DESC, vector_score DESC
				) AS rn
			FROM screening_candidates
			WHERE UPPER(county) = ANY($1)
			  AND naip_cv_json IS NULL
		)
		SELECT candidate_id, source_track, lat, lon, vector_score
		FROM ranked
		WHERE (county = 'CONTRA COSTA' AND rn <= 32) OR rn <= 8
		ORDER BY vector_score DESC
	`, counties)
	if err != nil {
		log.Printf("[triage/naip] query jobs failed: %v", err)
		return 0
	}
	for rows.Next() {
		var j job
		var track string
		if rows.Scan(&j.id, &track, &j.lat, &j.lon, &j.vectorScore) == nil {
			j.halfW = 120.0
			if track != "Census Residential Cluster" {
				j.halfW = 95.0
			}
			jobs = append(jobs, j)
		}
	}
	rows.Close()

	if len(jobs) == 0 {
		return 0
	}
	log.Printf("[triage/naip] scoring %d top candidates with 0.3 m USGS NAIP imagery (6 workers)...", len(jobs))

	jobCh := make(chan job, len(jobs))
	for _, j := range jobs {
		jobCh <- j
	}
	close(jobCh)

	var scoredMu sync.Mutex
	scored := 0
	var wg sync.WaitGroup
	workers := 6
	if len(jobs) < workers {
		workers = len(jobs)
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobCh {
				metrics, jpgBytes, err := FetchAndAnalyzeNAIP(ctx, r.client, j.lat, j.lon, j.halfW)
				if err != nil || metrics == nil {
					continue
				}
				cvJSON, _ := json.Marshal(metrics)
				comp, tier := ComputeCompositeScore(j.vectorScore, metrics.CVScore, true)
				_, err = r.pool.Exec(ctx, `
					UPDATE screening_candidates
					SET cv_score = $2,
						composite_score = $3,
						priority_tier = $4,
						naip_cv_json = $5::jsonb,
						naip_jpeg = $6,
						updated_at = NOW()
					WHERE candidate_id = $1
				`, j.id, metrics.CVScore, comp, tier, string(cvJSON), jpgBytes)
				if err == nil {
					scoredMu.Lock()
					scored++
					scoredMu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	return scored
}

func firstN(s []string, n int) []string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
