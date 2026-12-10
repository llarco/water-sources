package server

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/llarco/water-sources/pkg/catalog"
	"github.com/llarco/water-sources/pkg/ingest"
)

// TriageSummary holds top-level KPI metrics for the Potential Violations & Regulatory Screening view.
type TriageSummary struct {
	ActiveSDWISSystems int `json:"activeSdwisSystems"`
	SABLPolygons       int `json:"sablPolygons"`
	SDWISMissingSABL   int `json:"sdwisMissingSabl"`
	StateSmallSystems  int `json:"stateSmallSystems"`
	PLSSAtRiskSections int `json:"plssAtRiskSections"`
	TotalCandidates    int `json:"totalCandidates"`
	HighPriority       int `json:"highPriority"`
	MediumPriority     int `json:"mediumPriority"`
	LowPriority        int `json:"lowPriority"`
	UnregisteredBucket int `json:"unregisteredBucket"`
	BoundaryGapBucket  int `json:"boundaryGapBucket"`
	FailingPWSCount    int `json:"failingPwsCount"`
	AtRiskPWSCount     int `json:"atRiskPwsCount"`
}

// TriageRegionRollup summarizes screening counts per SWRCB hydrologic region.
type TriageRegionRollup struct {
	Code        string `json:"code"`
	BoardNumber int    `json:"boardNumber"`
	ShortName   string `json:"shortName"`
	DisplayName string `json:"displayName"`
	Candidates  int    `json:"candidates"`
	High        int    `json:"high"`
	SSWS        int    `json:"ssws"`
	MissingSABL int    `json:"missingSabl"`
	FailingPWS  int    `json:"failingPws"`
}

// TriageCountyCount summarizes flagged candidate counts per county.
type TriageCountyCount struct {
	County     string `json:"county"`
	RegionCode string `json:"regionCode"`
	Candidates int    `json:"candidates"`
	High       int    `json:"high"`
}

// ScreeningCandidate is a flagged unregistered-system or SABL-gap site from PostGIS screening.
type ScreeningCandidate struct {
	CandidateID     string                `json:"candidateId"`
	Rank            int                   `json:"rank"`
	County          string                `json:"county"`
	RegionCode      string                `json:"regionCode"`
	SourceTrack     string                `json:"sourceTrack"`
	TriageBucket    string                `json:"triageBucket"`
	Name            string                `json:"name"`
	Place           string                `json:"place"`
	Category        string                `json:"category"`
	Statute         string                `json:"statute"`
	VectorScore     int                   `json:"vectorScore"`
	CVScore         int                   `json:"cvScore"`
	CompositeScore  int                   `json:"compositeScore"`
	PriorityTier    string                `json:"priorityTier"`
	Pop2020         int                   `json:"pop2020"`
	HU2020          int                   `json:"hu2020"`
	DensityHUAcre   float64               `json:"densityHuAcre"`
	LandAcres       float64               `json:"landAcres"`
	ParcelCount     int                   `json:"parcelCount"`
	TotalBldgSqFt   int                   `json:"totalBldgSqFt"`
	UseDescriptions []string              `json:"useDescriptions"`
	SampleAddresses []string              `json:"sampleAddresses"`
	APNs            []string              `json:"apns"`
	AssrURL         string                `json:"assrUrl,omitempty"`
	NearestPWSKm    float64               `json:"nearestPwsKm"`
	NearestPWSName  string                `json:"nearestPwsName"`
	NearestPWSID    string                `json:"nearestPwsId"`
	PLSSRisk        map[string]any        `json:"plssRisk"`
	Reasons         []string              `json:"reasons"`
	NAIPCV          *ingest.NAIPCVMetrics `json:"naipCv,omitempty"`
	HasNAIP         bool                  `json:"hasNaip"`
	Lat             float64               `json:"lat"`
	Lon             float64               `json:"lon"`
	Geometry        json.RawMessage       `json:"geometry,omitempty"`
}

// MissingSABLSystem represents an active SWRCB SDWIS system that lacks a SABL boundary polygon.
type MissingSABLSystem struct {
	PWSID           string   `json:"pwsid"`
	Name            string   `json:"name"`
	County          string   `json:"county"`
	RegionCode      string   `json:"regionCode"`
	FederalType     string   `json:"federalType"`
	Population      int      `json:"population"`
	Connections     int      `json:"connections"`
	City            string   `json:"city"`
	SAFERStatus     string   `json:"saferStatus"`
	SAFERGeomSource string   `json:"saferGeomSource"`
	Lat             *float64 `json:"lat,omitempty"`
	Lon             *float64 `json:"lon,omitempty"`
}

// StateSmallSystem represents a county-regulated State Small Water System (5-14 connections).
type StateSmallSystem struct {
	PWSID        string  `json:"pwsid"`
	Name         string  `json:"name"`
	County       string  `json:"county"`
	RegionCode   string  `json:"regionCode"`
	Connections  int     `json:"connections"`
	Population   int     `json:"population"`
	City         string  `json:"city"`
	Address      string  `json:"address"`
	CombinedRisk string  `json:"combinedRisk"`
	WQRisk       string  `json:"wqRisk"`
	WSRisk       string  `json:"wsRisk"`
	Lat          float64 `json:"lat"`
	Lon          float64 `json:"lon"`
}

// SAFERFlaggedSystem represents a registered PWS with SAFER Failing or At-Risk status.
type SAFERFlaggedSystem struct {
	PWSID         string   `json:"pwsid"`
	Name          string   `json:"name"`
	County        string   `json:"county"`
	RegionCode    string   `json:"regionCode"`
	FederalType   string   `json:"federalType"`
	Population    int      `json:"population"`
	Connections   int      `json:"connections"`
	SAFERStatus   string   `json:"saferStatus"`
	PrimarySource string   `json:"primarySource"`
	WQRisk        string   `json:"waterQualityRisk"`
	Lat           *float64 `json:"lat,omitempty"`
	Lon           *float64 `json:"lon,omitempty"`
}

// TriageOverviewResponse powers the Potential Violations section across all covered regions.
type TriageOverviewResponse struct {
	RegionFilter   string               `json:"regionFilter"`
	CountyFilter   string               `json:"countyFilter"`
	Summary        TriageSummary        `json:"summary"`
	Regions        []TriageRegionRollup `json:"regions"`
	Counties       []TriageCountyCount  `json:"counties"`
	Candidates     []ScreeningCandidate `json:"candidates"`
	MissingSABL    []MissingSABLSystem  `json:"missingSabl"`
	SSWS           []StateSmallSystem   `json:"ssws"`
	FailingSystems []SAFERFlaggedSystem `json:"failingSystems"`
}

func (s *Server) handleTriageOverview(w http.ResponseWriter, r *http.Request) {
	if !s.triageLimiter.allow(clientIP(r)) {
		w.Header().Set("Retry-After", "5")
		writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
		return
	}
	regionCode := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("region")))
	if regionCode == "ALL" {
		regionCode = ""
	}
	county := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("county")))
	if county == "ALL" {
		county = ""
	}
	// Validate region & county against known catalog allowlist before caching to prevent cache churn.
	if regionCode != "" {
		valid := false
		for _, reg := range catalog.SWRCBRegions {
			if strings.EqualFold(reg.Code, regionCode) {
				regionCode = reg.Code
				valid = true
				break
			}
		}
		if !valid {
			writeError(w, http.StatusBadRequest, "unknown SWRCB region")
			return
		}
	}
	if county != "" && catalog.CountyFIPS[county] == "" {
		writeError(w, http.StatusBadRequest, "unknown county")
		return
	}

	cacheKey := "triage:" + regionCode + ":" + county
	if cached := s.lookupCache.get(cacheKey); cached != nil {
		serveCachedJSON(w, r, cached, s.cacheControl(r, 120, 300))
		return
	}

	ctx := r.Context()
	// Build target counties list from region/county filters.
	var filterCounties []string
	if county != "" {
		filterCounties = []string{county}
	} else if regionCode != "" {
		for _, reg := range catalog.SWRCBRegions {
			if strings.EqualFold(reg.Code, regionCode) {
				filterCounties = append(filterCounties, reg.Counties...)
				break
			}
		}
	} else {
		filterCounties = append([]string(nil), catalog.DefaultNorthernCACounties...)
	}

	resp := TriageOverviewResponse{
		RegionFilter:   regionCode,
		CountyFilter:   county,
		Regions:        []TriageRegionRollup{},
		Counties:       []TriageCountyCount{},
		Candidates:     []ScreeningCandidate{},
		MissingSABL:    []MissingSABLSystem{},
		SSWS:           []StateSmallSystem{},
		FailingSystems: []SAFERFlaggedSystem{},
	}

	// 1. Summary KPIs scoped to filterCounties
	_ = s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE UPPER(activity_status) = 'A' OR activity_status = ''),
			COUNT(*) FILTER (WHERE (UPPER(activity_status) = 'A' OR activity_status = '')
				AND NOT EXISTS (SELECT 1 FROM service_boundaries sb WHERE sb.pwsid = ws.pwsid)),
			COUNT(*) FILTER (WHERE LOWER(safer_status) = 'failing'),
			COUNT(*) FILTER (WHERE LOWER(safer_status) = 'at-risk')
		FROM water_systems ws
		WHERE UPPER(ws.county) = ANY($1)
	`, filterCounties).Scan(
		&resp.Summary.ActiveSDWISSystems,
		&resp.Summary.SDWISMissingSABL,
		&resp.Summary.FailingPWSCount,
		&resp.Summary.AtRiskPWSCount,
	)

	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM service_boundaries WHERE UPPER(county) = ANY($1)`, filterCounties).Scan(&resp.Summary.SABLPolygons)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM state_small_water_systems WHERE UPPER(county) = ANY($1)`, filterCounties).Scan(&resp.Summary.StateSmallSystems)
	_ = s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM plss_domestic_well_risk
		WHERE UPPER(county) = ANY($1) AND combined_risk IN ('At-risk', 'Potentially At-risk')
	`, filterCounties).Scan(&resp.Summary.PLSSAtRiskSections)

	_ = s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE priority_tier = 'High'),
			COUNT(*) FILTER (WHERE priority_tier = 'Medium'),
			COUNT(*) FILTER (WHERE priority_tier = 'Low'),
			COUNT(*) FILTER (WHERE triage_bucket = 'Potential Unregistered System'),
			COUNT(*) FILTER (WHERE triage_bucket = 'SABL Boundary Gap Check')
		FROM screening_candidates
		WHERE UPPER(county) = ANY($1)
	`, filterCounties).Scan(
		&resp.Summary.TotalCandidates,
		&resp.Summary.HighPriority,
		&resp.Summary.MediumPriority,
		&resp.Summary.LowPriority,
		&resp.Summary.UnregisteredBucket,
		&resp.Summary.BoundaryGapBucket,
	)

	// 2. Per-region rollups across all 5 SWRCB regions (counts potential unregistered systems by default)
	candByRegion := map[string][2]int{}
	if rows, err := s.pool.Query(ctx, `
		SELECT region_code,
			COUNT(*) FILTER (WHERE triage_bucket = 'Potential Unregistered System'),
			COUNT(*) FILTER (WHERE triage_bucket = 'Potential Unregistered System' AND priority_tier = 'High')
		FROM screening_candidates GROUP BY region_code
	`); err == nil {
		for rows.Next() {
			var rc string
			var tot, hi int
			if rows.Scan(&rc, &tot, &hi) == nil {
				candByRegion[rc] = [2]int{tot, hi}
			}
		}
		rows.Close()
	}
	sswsByRegion := map[string]int{}
	if rows, err := s.pool.Query(ctx, `SELECT region_code, COUNT(*) FROM state_small_water_systems GROUP BY region_code`); err == nil {
		for rows.Next() {
			var rc string
			var n int
			if rows.Scan(&rc, &n) == nil {
				sswsByRegion[rc] = n
			}
		}
		rows.Close()
	}
	missingByCounty := map[string]int{}
	failingByCounty := map[string]int{}
	if rows, err := s.pool.Query(ctx, `
		SELECT UPPER(ws.county),
			COUNT(*) FILTER (WHERE (UPPER(activity_status) = 'A' OR activity_status = '')
				AND NOT EXISTS (SELECT 1 FROM service_boundaries sb WHERE sb.pwsid = ws.pwsid)),
			COUNT(*) FILTER (WHERE LOWER(safer_status) = 'failing')
		FROM water_systems ws
		GROUP BY UPPER(ws.county)
	`); err == nil {
		for rows.Next() {
			var c string
			var miss, fail int
			if rows.Scan(&c, &miss, &fail) == nil {
				missingByCounty[c] = miss
				failingByCounty[c] = fail
			}
		}
		rows.Close()
	}
	for _, reg := range catalog.SWRCBRegions {
		roll := TriageRegionRollup{
			Code:        reg.Code,
			BoardNumber: reg.BoardNumber,
			ShortName:   reg.ShortName,
			DisplayName: reg.DisplayName,
			Candidates:  candByRegion[reg.Code][0],
			High:        candByRegion[reg.Code][1],
			SSWS:        sswsByRegion[reg.Code],
		}
		for _, c := range reg.Counties {
			roll.MissingSABL += missingByCounty[c]
			roll.FailingPWS += failingByCounty[c]
		}
		resp.Regions = append(resp.Regions, roll)
	}

	// 3. Per-county candidate breakdown
	if rows, err := s.pool.Query(ctx, `
		SELECT UPPER(county), region_code, COUNT(*), COUNT(*) FILTER (WHERE priority_tier = 'High')
		FROM screening_candidates
		WHERE UPPER(county) = ANY($1)
		GROUP BY UPPER(county), region_code
		ORDER BY COUNT(*) FILTER (WHERE priority_tier = 'High') DESC, COUNT(*) DESC, UPPER(county) ASC
	`, filterCounties); err == nil {
		for rows.Next() {
			var cc TriageCountyCount
			if rows.Scan(&cc.County, &cc.RegionCode, &cc.Candidates, &cc.High) == nil {
				resp.Counties = append(resp.Counties, cc)
			}
		}
		rows.Close()
	}

	// 4. Ranked screening candidates (up to 600 for fast client-side filtering)
	if rows, err := s.pool.Query(ctx, `
		SELECT
			candidate_id, rank, county, region_code, source_track, triage_bucket,
			name, place, category, statute, vector_score, cv_score, composite_score, priority_tier,
			pop_2020, hu_2020, density_hu_acre, land_acres, parcel_count, total_bldg_sqft,
			COALESCE(use_descriptions, '{}'), COALESCE(sample_addresses, '{}'), COALESCE(apns, '{}'), COALESCE(assr_url, ''),
			nearest_pws_km, nearest_pws_name, nearest_pws_id,
			COALESCE(plss_risk_json, '{}'::jsonb), COALESCE(reasons, '{}'),
			naip_cv_json, (naip_jpeg IS NOT NULL AND octet_length(naip_jpeg) > 0),
			lat, lon
		FROM screening_candidates
		WHERE UPPER(county) = ANY($1)
		ORDER BY composite_score DESC, vector_score DESC, candidate_id ASC
		LIMIT 600
	`, filterCounties); err == nil {
		for rows.Next() {
			var c ScreeningCandidate
			var plssRaw, cvRaw []byte
			if err := rows.Scan(
				&c.CandidateID, &c.Rank, &c.County, &c.RegionCode, &c.SourceTrack, &c.TriageBucket,
				&c.Name, &c.Place, &c.Category, &c.Statute, &c.VectorScore, &c.CVScore, &c.CompositeScore, &c.PriorityTier,
				&c.Pop2020, &c.HU2020, &c.DensityHUAcre, &c.LandAcres, &c.ParcelCount, &c.TotalBldgSqFt,
				&c.UseDescriptions, &c.SampleAddresses, &c.APNs, &c.AssrURL,
				&c.NearestPWSKm, &c.NearestPWSName, &c.NearestPWSID,
				&plssRaw, &c.Reasons, &cvRaw, &c.HasNAIP, &c.Lat, &c.Lon,
			); err != nil {
				continue
			}
			c.PLSSRisk = map[string]any{}
			if len(plssRaw) > 0 {
				_ = json.Unmarshal(plssRaw, &c.PLSSRisk)
			}
			if len(cvRaw) > 0 {
				var cv ingest.NAIPCVMetrics
				if json.Unmarshal(cvRaw, &cv) == nil {
					c.NAIPCV = &cv
				}
			}
			resp.Candidates = append(resp.Candidates, c)
		}
		rows.Close()
	}

	// 5. Active SDWIS systems missing SABL polygons (Registry Audit)
	if rows, err := s.pool.Query(ctx, `
		SELECT
			ws.pwsid, ws.name, UPPER(ws.county), COALESCE(ws.federal_type, ''),
			ws.population, ws.service_connections, COALESCE(ws.city, ''),
			COALESCE(NULLIF(ws.safer_status, ''), NULLIF(sog.safer_status, ''), 'Not Listed'),
			COALESCE(NULLIF(sog.geometry_source, ''), 'None'),
			sog.lat, sog.lon
		FROM water_systems ws
		LEFT JOIN safer_outreach_geometries sog ON sog.pwsid = ws.pwsid
		WHERE UPPER(ws.county) = ANY($1)
		  AND (UPPER(ws.activity_status) = 'A' OR ws.activity_status = '')
		  AND NOT EXISTS (SELECT 1 FROM service_boundaries sb WHERE sb.pwsid = ws.pwsid)
		ORDER BY
			CASE WHEN LOWER(COALESCE(ws.safer_status, '')) = 'failing' THEN 0
			     WHEN LOWER(COALESCE(ws.safer_status, '')) = 'at-risk' THEN 1
			     ELSE 2 END,
			ws.population DESC, ws.name ASC
		LIMIT 250
	`, filterCounties); err == nil {
		for rows.Next() {
			var m MissingSABLSystem
			if rows.Scan(&m.PWSID, &m.Name, &m.County, &m.FederalType,
				&m.Population, &m.Connections, &m.City,
				&m.SAFERStatus, &m.SAFERGeomSource, &m.Lat, &m.Lon) == nil {
				if reg := catalog.RegionForCounty(m.County); reg != nil {
					m.RegionCode = reg.Code
				}
				resp.MissingSABL = append(resp.MissingSABL, m)
			}
		}
		rows.Close()
	}

	// 6. State Small Water Systems (SSWS)
	if rows, err := s.pool.Query(ctx, `
		SELECT pwsid, name, county, region_code, connections, population,
			city, address, combined_risk, wq_risk, ws_risk, lat, lon
		FROM state_small_water_systems
		WHERE UPPER(county) = ANY($1)
		ORDER BY
			CASE WHEN combined_risk = 'At-risk' THEN 0
			     WHEN combined_risk = 'Potentially At-risk' THEN 1
			     ELSE 2 END,
			connections DESC, name ASC
		LIMIT 500
	`, filterCounties); err == nil {
		for rows.Next() {
			var ss StateSmallSystem
			if rows.Scan(&ss.PWSID, &ss.Name, &ss.County, &ss.RegionCode, &ss.Connections, &ss.Population,
				&ss.City, &ss.Address, &ss.CombinedRisk, &ss.WQRisk, &ss.WSRisk, &ss.Lat, &ss.Lon) == nil {
				resp.SSWS = append(resp.SSWS, ss)
			}
		}
		rows.Close()
	}

	// 7. Registered PWS with SAFER Failing / At-Risk status
	if rows, err := s.pool.Query(ctx, `
		SELECT
			ws.pwsid, ws.name, UPPER(ws.county), COALESCE(ws.federal_type, ''),
			ws.population, ws.service_connections, ws.safer_status,
			COALESCE(ws.primary_source_name, ''), COALESCE(ws.water_quality_risk, ''),
			COALESCE(sog.lat, (SELECT ST_Y(ST_PointOnSurface(sb.geom)) FROM service_boundaries sb WHERE sb.pwsid = ws.pwsid LIMIT 1)),
			COALESCE(sog.lon, (SELECT ST_X(ST_PointOnSurface(sb.geom)) FROM service_boundaries sb WHERE sb.pwsid = ws.pwsid LIMIT 1))
		FROM water_systems ws
		LEFT JOIN safer_outreach_geometries sog ON sog.pwsid = ws.pwsid
		WHERE UPPER(ws.county) = ANY($1)
		  AND LOWER(ws.safer_status) IN ('failing', 'at-risk')
		ORDER BY
			CASE WHEN LOWER(ws.safer_status) = 'failing' THEN 0 ELSE 1 END,
			ws.population DESC
		LIMIT 250
	`, filterCounties); err == nil {
		for rows.Next() {
			var fs SAFERFlaggedSystem
			if rows.Scan(&fs.PWSID, &fs.Name, &fs.County, &fs.FederalType,
				&fs.Population, &fs.Connections, &fs.SAFERStatus,
				&fs.PrimarySource, &fs.WQRisk, &fs.Lat, &fs.Lon) == nil {
				if reg := catalog.RegionForCounty(fs.County); reg != nil {
					fs.RegionCode = reg.Code
				}
				resp.FailingSystems = append(resp.FailingSystems, fs)
			}
		}
		rows.Close()
	}

	if payload, err := buildCachedPayload(resp, 5*time.Minute); err == nil {
		s.lookupCache.set(cacheKey, payload)
		serveCachedJSON(w, r, payload, s.cacheControl(r, 120, 300))
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleTriageCandidateNAIP serves the 0.3 m USGS NAIP JPEG chip for a screening candidate,
// fetching & scoring on-demand via pure Go NAIP CV (deduplicated per candidate) if not yet cached.
func (s *Server) handleTriageCandidateNAIP(w http.ResponseWriter, r *http.Request) {
	if !s.naipLimiter.allow(clientIP(r)) {
		w.Header().Set("Retry-After", "5")
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" || len(id) > 32 {
		http.Error(w, "candidate id required", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	var jpg []byte
	var lat, lon float64
	var track string
	var vecScore int
	err := s.pool.QueryRow(ctx, `
		SELECT naip_jpeg, lat, lon, source_track, vector_score
		FROM screening_candidates
		WHERE candidate_id = $1
	`, id).Scan(&jpg, &lat, &lon, &track, &vecScore)
	if err != nil {
		http.Error(w, "candidate not found", http.StatusNotFound)
		return
	}
	if len(jpg) == 0 {
		// Singleflight deduplication per candidate_id so concurrent requests share one USGS fetch.
		s.naipFlightMu.Lock()
		call, inFlight := s.naipFlight[id]
		if !inFlight {
			call = &naipFlightCall{done: make(chan struct{})}
			s.naipFlight[id] = call
		}
		s.naipFlightMu.Unlock()

		if inFlight {
			select {
			case <-call.done:
			case <-ctx.Done():
				http.Error(w, "request canceled", http.StatusRequestTimeout)
				return
			}
		} else {
			halfW := 120.0
			if track != "Census Residential Cluster" {
				halfW = 95.0
			}
			fetchCtx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			httpClient := &http.Client{Timeout: 25 * time.Second}
			metrics, freshJPG, ferr := ingest.FetchAndAnalyzeNAIP(fetchCtx, httpClient, lat, lon, halfW)
			cancel()
			if ferr != nil || len(freshJPG) == 0 {
				call.err = ferr
				log.Printf("[triage/naip] on-demand fetch failed for %s: %v", id, ferr)
			} else {
				call.jpg = freshJPG
				cvJSON, _ := json.Marshal(metrics)
				comp, tier := ingest.ComputeCompositeScore(vecScore, metrics.CVScore, true)
				dbCtx, dbCancel := context.WithTimeout(context.Background(), 5*time.Second)
				_, _ = s.pool.Exec(dbCtx, `
					UPDATE screening_candidates
					SET cv_score = $2,
						composite_score = $3,
						priority_tier = $4,
						naip_cv_json = $5::jsonb,
						naip_jpeg = $6,
						updated_at = NOW()
					WHERE candidate_id = $1
				`, id, metrics.CVScore, comp, tier, string(cvJSON), freshJPG)
				dbCancel()
			}
			close(call.done)
			s.naipFlightMu.Lock()
			delete(s.naipFlight, id)
			s.naipFlightMu.Unlock()
		}

		if call.err != nil || len(call.jpg) == 0 {
			http.Error(w, "NAIP imagery temporarily unavailable", http.StatusBadGateway)
			return
		}
		jpg = call.jpg
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", s.cacheControl(r, 86400, 0))
	w.Header().Set("Content-Length", strconv.Itoa(len(jpg)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(jpg)
}

// handleTriageCandidateDetail returns up-to-date metadata & NAIP CV metrics for one candidate
// (useful right after on-demand NAIP chip scoring).
func (s *Server) handleTriageCandidateDetail(w http.ResponseWriter, r *http.Request) {
	if !s.triageLimiter.allow(clientIP(r)) {
		w.Header().Set("Retry-After", "5")
		writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" || len(id) > 32 {
		writeError(w, http.StatusBadRequest, "invalid candidate id")
		return
	}
	ctx := r.Context()
	var c ScreeningCandidate
	var plssRaw, cvRaw []byte
	var geomRaw string
	err := s.pool.QueryRow(ctx, `
		SELECT
			candidate_id, rank, county, region_code, source_track, triage_bucket,
			name, place, category, statute, vector_score, cv_score, composite_score, priority_tier,
			pop_2020, hu_2020, density_hu_acre, land_acres, parcel_count, total_bldg_sqft,
			COALESCE(use_descriptions, '{}'), COALESCE(sample_addresses, '{}'), COALESCE(apns, '{}'), COALESCE(assr_url, ''),
			nearest_pws_km, nearest_pws_name, nearest_pws_id,
			COALESCE(plss_risk_json, '{}'::jsonb), COALESCE(reasons, '{}'),
			naip_cv_json, (naip_jpeg IS NOT NULL AND octet_length(naip_jpeg) > 0),
			lat, lon, COALESCE(ST_AsGeoJSON(geom, 5), '')
		FROM screening_candidates
		WHERE candidate_id = $1
	`, id).Scan(
		&c.CandidateID, &c.Rank, &c.County, &c.RegionCode, &c.SourceTrack, &c.TriageBucket,
		&c.Name, &c.Place, &c.Category, &c.Statute, &c.VectorScore, &c.CVScore, &c.CompositeScore, &c.PriorityTier,
		&c.Pop2020, &c.HU2020, &c.DensityHUAcre, &c.LandAcres, &c.ParcelCount, &c.TotalBldgSqFt,
		&c.UseDescriptions, &c.SampleAddresses, &c.APNs, &c.AssrURL,
		&c.NearestPWSKm, &c.NearestPWSName, &c.NearestPWSID,
		&plssRaw, &c.Reasons, &cvRaw, &c.HasNAIP, &c.Lat, &c.Lon, &geomRaw,
	)
	if err != nil {
		writeError(w, http.StatusNotFound, "candidate not found")
		return
	}
	if geomRaw != "" {
		c.Geometry = json.RawMessage(geomRaw)
	}
	c.PLSSRisk = map[string]any{}
	if len(plssRaw) > 0 {
		_ = json.Unmarshal(plssRaw, &c.PLSSRisk)
	}
	if len(cvRaw) > 0 {
		var cv ingest.NAIPCVMetrics
		if json.Unmarshal(cvRaw, &cv) == nil {
			c.NAIPCV = &cv
		}
	}
	writeJSON(w, http.StatusOK, c)
}
