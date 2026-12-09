package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/llarco/water-sources/pkg/catalog"
	"github.com/llarco/water-sources/pkg/geocode"
	"github.com/llarco/water-sources/pkg/ingest"
)

// Server hosts the Water Sources HTTP API and static React SPA.
type Server struct {
	pool           *pgxpool.Pool
	geocoder       *geocode.Client
	ingestor       *ingest.Runner
	staticDir      string
	ingestCounties []string

	httpRequests  atomic.Int64
	lookupQueries atomic.Int64
}

// New creates a configured Server.
func New(pool *pgxpool.Pool, ingestor *ingest.Runner, staticDir string, ingestCounties []string) *Server {
	return &Server{
		pool:           pool,
		geocoder:       geocode.NewClient(),
		ingestor:       ingestor,
		staticDir:      staticDir,
		ingestCounties: ingestCounties,
	}
}

// Handler returns the root http.Handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /metrics", s.handleMetrics)
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("GET /api/overview", s.handleOverview)
	mux.HandleFunc("GET /api/lookup", s.handleLookup)
	mux.HandleFunc("GET /api/system/{pwsid}", s.handleSystem)
	mux.HandleFunc("GET /api/suggest", s.handleSuggest)
	mux.HandleFunc("GET /api/mains", s.handleWaterMains)
	mux.HandleFunc("POST /api/ingest", s.handleTriggerIngest)
	mux.HandleFunc("/", s.handleSPA)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.httpRequests.Add(1)
		mux.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.pool.Ping(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "postgres unavailable: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	counts := s.getCounts(r.Context())
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	fmt.Fprintf(w, "# HELP water_sources_http_requests_total Total HTTP requests served.\n")
	fmt.Fprintf(w, "# TYPE water_sources_http_requests_total counter\n")
	fmt.Fprintf(w, "water_sources_http_requests_total %d\n", s.httpRequests.Load())
	fmt.Fprintf(w, "# HELP water_sources_lookups_total Total address/system water lookups served.\n")
	fmt.Fprintf(w, "# TYPE water_sources_lookups_total counter\n")
	fmt.Fprintf(w, "water_sources_lookups_total %d\n", s.lookupQueries.Load())
	fmt.Fprintf(w, "# HELP water_sources_systems_stored Number of public water systems stored in Postgres.\n")
	fmt.Fprintf(w, "# TYPE water_sources_systems_stored gauge\n")
	fmt.Fprintf(w, "water_sources_systems_stored %d\n", counts.WaterSystems)
	fmt.Fprintf(w, "# HELP water_sources_boundaries_stored Number of SWRCB SABL polygons stored in PostGIS.\n")
	fmt.Fprintf(w, "# TYPE water_sources_boundaries_stored gauge\n")
	fmt.Fprintf(w, "water_sources_boundaries_stored %d\n", counts.ServiceBoundaries)
	fmt.Fprintf(w, "# HELP water_sources_facilities_stored Number of SDWIS facilities stored in Postgres.\n")
	fmt.Fprintf(w, "# TYPE water_sources_facilities_stored gauge\n")
	fmt.Fprintf(w, "water_sources_facilities_stored %d\n", counts.Facilities)
}

func (s *Server) getCounts(ctx context.Context) StatusCounts {
	var c StatusCounts
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM water_systems`).Scan(&c.WaterSystems)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM service_boundaries`).Scan(&c.ServiceBoundaries)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM facilities`).Scan(&c.Facilities)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM treatments`).Scan(&c.Treatments)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM wholesale_links`).Scan(&c.WholesaleLinks)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM aqueducts`).Scan(&c.Aqueducts)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM water_features`).Scan(&c.WaterFeatures)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM water_mains`).Scan(&c.WaterMains)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM environmental_sites`).Scan(&c.EnvironmentalSites)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM pfas_detections`).Scan(&c.PFASDetections)
	return c
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	running, stage := s.ingestor.State()
	counts := s.getCounts(ctx)

	var lastRun *IngestRunSummary
	var run IngestRunSummary
	var startedAt time.Time
	var finishedAt *time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT id, started_at, finished_at, status, counties,
			systems_count, boundaries_count, facilities_count, aqueducts_count, error_text
		FROM ingest_runs
		ORDER BY id DESC
		LIMIT 1
	`).Scan(&run.ID, &startedAt, &finishedAt, &run.Status, &run.Counties,
		&run.SystemsCount, &run.BoundariesCount, &run.FacilitiesCount, &run.AqueductsCount, &run.ErrorText)
	if err == nil {
		run.StartedAt = startedAt.UTC().Format(time.RFC3339)
		if finishedAt != nil {
			f := finishedAt.UTC().Format(time.RFC3339)
			run.FinishedAt = &f
		}
		lastRun = &run
	} else if err != pgx.ErrNoRows {
		log.Printf("[api/status] query ingest_runs: %v", err)
	}

	writeJSON(w, http.StatusOK, StatusResponse{
		OK:            true,
		IngestRunning: running,
		IngestStage:   stage,
		Counts:        counts,
		Regions:       s.getRegionSummaries(ctx),
		LastIngestRun: lastRun,
	})
}

func (s *Server) getRegionSummaries(ctx context.Context) []RegionSummary {
	sysByCounty := map[string]int{}
	if rows, err := s.pool.Query(ctx, `SELECT UPPER(county), COUNT(*) FROM water_systems GROUP BY UPPER(county)`); err == nil {
		for rows.Next() {
			var c string
			var n int
			if rows.Scan(&c, &n) == nil {
				sysByCounty[c] = n
			}
		}
		rows.Close()
	}
	bndByCounty := map[string]int{}
	if rows, err := s.pool.Query(ctx, `SELECT UPPER(county), COUNT(*) FROM service_boundaries GROUP BY UPPER(county)`); err == nil {
		for rows.Next() {
			var c string
			var n int
			if rows.Scan(&c, &n) == nil {
				bndByCounty[c] = n
			}
		}
		rows.Close()
	}
	resByCounty := map[string]int{}
	if rows, err := s.pool.Query(ctx, `SELECT UPPER(county), COUNT(*) FROM water_features WHERE feature_type = 'reservoir' GROUP BY UPPER(county)`); err == nil {
		for rows.Next() {
			var c string
			var n int
			if rows.Scan(&c, &n) == nil {
				resByCounty[c] = n
			}
		}
		rows.Close()
	}
	envByCounty := map[string]int{}
	if rows, err := s.pool.Query(ctx, `SELECT UPPER(county), COUNT(*) FROM environmental_sites GROUP BY UPPER(county)`); err == nil {
		for rows.Next() {
			var c string
			var n int
			if rows.Scan(&c, &n) == nil {
				envByCounty[c] = n
			}
		}
		rows.Close()
	}

	out := make([]RegionSummary, 0, len(catalog.SWRCBRegions))
	for _, r := range catalog.SWRCBRegions {
		rs := RegionSummary{
			Code:        r.Code,
			BoardNumber: r.BoardNumber,
			BoardName:   r.BoardName,
			ShortName:   r.ShortName,
			DisplayName: r.DisplayName,
			Counties:    r.Counties,
			CenterLat:   r.CenterLat,
			CenterLon:   r.CenterLon,
			DefaultZoom: r.DefaultZoom,
			Description: r.Description,
		}
		for _, c := range r.Counties {
			rs.WaterSystems += sysByCounty[c]
			rs.ServiceBoundaries += bndByCounty[c]
			rs.Reservoirs += resByCounty[c]
			rs.EnvironmentalSites += envByCounty[c]
		}
		out = append(out, rs)
	}
	return out
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	resp := OverviewResponse{
		Aqueducts:          emptyFeatureCollection(),
		WaterFeatures:      emptyFeatureCollection(),
		ServiceBoundaries:  emptyFeatureCollection(),
		EnvironmentalSites: s.loadAllEnvironmentalGeoJSON(ctx),
		PFASPoints:         s.loadAllPFASGeoJSON(ctx),
		Regions:            s.getRegionSummaries(ctx),
		Stats:              s.getCounts(ctx),
	}

	aRows, err := s.pool.Query(ctx, `
		SELECT slug, name, operator, system_pwsids, length_miles,
			source_name, destination_name, color, description, data_source, COALESCE(accuracy, 'approximate'),
			ST_AsGeoJSON(geom, 5)
		FROM aqueducts
		ORDER BY accuracy DESC, length_miles DESC
	`)
	if err == nil {
		for aRows.Next() {
			var slug, name, op, src, dst, color, desc, dataSrc, accuracy, gj string
			var pwsids []string
			var lengthMi float64
			if aRows.Scan(&slug, &name, &op, &pwsids, &lengthMi, &src, &dst, &color, &desc, &dataSrc, &accuracy, &gj) == nil {
				resp.Aqueducts.Features = append(resp.Aqueducts.Features, GeoJSONFeature{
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
						"matched":         true,
					},
				})
			}
		}
		aRows.Close()
	}

	fRows, err := s.pool.Query(ctx, `
		SELECT slug, name, feature_type, system_pwsids, county, watershed,
			capacity_af, capacity_mgd, elevation_ft, lat, lon, description, source_url,
			ST_AsGeoJSON(geom, 5)
		FROM water_features
		ORDER BY CASE WHEN slug NOT LIKE 'dsod-%' AND slug NOT LIKE 'muni-%' THEN 0 ELSE 1 END,
			capacity_af DESC, feature_type, name
	`)
	if err == nil {
		for fRows.Next() {
			var slug, name, ftype, county, watershed, desc, srcURL, gj string
			var pwsids []string
			var capAF, capMGD, elevFt, lat, lon float64
			if fRows.Scan(&slug, &name, &ftype, &pwsids, &county, &watershed, &capAF, &capMGD, &elevFt, &lat, &lon, &desc, &srcURL, &gj) == nil {
				resp.WaterFeatures.Features = append(resp.WaterFeatures.Features, GeoJSONFeature{
					Type:     "Feature",
					ID:       "feature-" + slug,
					Geometry: json.RawMessage(gj),
					Properties: map[string]any{
						"slug":         slug,
						"kind":         "water_feature",
						"name":         name,
						"featureType":  ftype,
						"systemPwsids": pwsids,
						"county":       county,
						"watershed":    watershed,
						"capacityAf":   capAF,
						"capacityMgd":  capMGD,
						"elevationFt":  elevFt,
						"lat":          lat,
						"lon":          lon,
						"description":  desc,
						"sourceUrl":    srcURL,
					},
				})
			}
		}
		fRows.Close()
	}

	// Include simplified service boundaries for major Northern/Central CA systems (population >= 3000) for clickable overview!
	bRows, err := s.pool.Query(ctx, `
		SELECT sb.pwsid, sb.water_system_name, sb.county, COALESCE(ws.population, 0),
			ST_AsGeoJSON(ST_SimplifyPreserveTopology(sb.geom, 0.001), 4)
		FROM service_boundaries sb
		JOIN water_systems ws ON ws.pwsid = sb.pwsid
		WHERE LOWER(sb.boundary_type) = 'water service area'
		  AND (ws.population >= 3000 OR sb.pwsid IN ('CA3810700', 'CA3810702', 'CA0110016'))
		ORDER BY ws.population DESC
		LIMIT 180
	`)
	if err == nil {
		for bRows.Next() {
			var pwsid, name, county, gj string
			var pop int
			if bRows.Scan(&pwsid, &name, &county, &pop, &gj) == nil {
				regCode := ""
				if reg := catalog.RegionForCounty(county); reg != nil {
					regCode = reg.Code
				}
				resp.ServiceBoundaries.Features = append(resp.ServiceBoundaries.Features, GeoJSONFeature{
					Type:     "Feature",
					ID:       "overview-boundary-" + pwsid,
					Geometry: json.RawMessage(gj),
					Properties: map[string]any{
						"pwsid":           pwsid,
						"name":            name,
						"county":          county,
						"swrcbRegionCode": regCode,
						"population":      pop,
					},
				})
			}
		}
		bRows.Close()
	}

	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleLookup(w http.ResponseWriter, r *http.Request) {
	s.lookupQueries.Add(1)
	ctx := r.Context()

	address := strings.TrimSpace(r.URL.Query().Get("address"))
	latStr := strings.TrimSpace(r.URL.Query().Get("lat"))
	lonStr := strings.TrimSpace(r.URL.Query().Get("lon"))
	pwsid := strings.TrimSpace(r.URL.Query().Get("pwsid"))

	if pwsid != "" {
		resp, err := s.lookupByPWSID(ctx, pwsid)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}

	var q QueryLocation
	if latStr != "" && lonStr != "" {
		lat, err1 := strconv.ParseFloat(latStr, 64)
		lon, err2 := strconv.ParseFloat(lonStr, 64)
		if err1 != nil || err2 != nil {
			writeError(w, http.StatusBadRequest, "invalid lat/lon coordinates")
			return
		}
		label := address
		geocoderName := "Map Pin"
		if label == "" {
			if rev := s.geocoder.ReverseGeocode(ctx, lat, lon); rev != "" {
				label = rev
				geocoderName = "GPS / Reverse Geocode"
			} else {
				label = fmt.Sprintf("%.5f, %.5f", lat, lon)
			}
		}
		q = QueryLocation{
			Input:          label,
			MatchedAddress: label,
			Lat:            lat,
			Lon:            lon,
			Geocoder:       geocoderName,
		}
	} else if address != "" {
		res, err := s.geocoder.Geocode(ctx, address)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		q = QueryLocation{
			Input:          res.Input,
			MatchedAddress: res.MatchedAddress,
			Lat:            res.Lat,
			Lon:            res.Lon,
			Geocoder:       res.Source,
		}
	} else {
		writeError(w, http.StatusBadRequest, "provide ?address=..., ?lat=...&lon=..., or ?pwsid=...")
		return
	}

	resp, err := s.lookupByPoint(ctx, q)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSystem(w http.ResponseWriter, r *http.Request) {
	s.lookupQueries.Add(1)
	pwsid := r.PathValue("pwsid")
	resp, err := s.lookupByPWSID(r.Context(), pwsid)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSuggest(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) < 3 {
		writeJSON(w, http.StatusOK, map[string]any{"suggestions": []any{}, "systems": []any{}})
		return
	}
	ctx := r.Context()

	// Fast local water system search
	type sysMatch struct {
		PWSID  string `json:"pwsid"`
		Name   string `json:"name"`
		County string `json:"county"`
	}
	sysMatches := []sysMatch{}
	rows, err := s.pool.Query(ctx, `
		SELECT pwsid, name, county
		FROM water_systems
		WHERE UPPER(name) LIKE '%' || UPPER($1) || '%'
		   OR UPPER(pwsid) LIKE '%' || UPPER($1) || '%'
		ORDER BY population DESC
		LIMIT 5
	`, q)
	if err == nil {
		for rows.Next() {
			var sm sysMatch
			if rows.Scan(&sm.PWSID, &sm.Name, &sm.County) == nil {
				sysMatches = append(sysMatches, sm)
			}
		}
		rows.Close()
	}

	// Address suggestions from Nominatim
	suggestions, _ := s.geocoder.Suggest(ctx, q)
	if suggestions == nil {
		suggestions = []geocode.Suggestion{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"suggestions": suggestions,
		"systems":     sysMatches,
	})
}

func (s *Server) handleWaterMains(w http.ResponseWriter, r *http.Request) {
	bboxStr := strings.TrimSpace(r.URL.Query().Get("bbox"))
	parts := strings.Split(bboxStr, ",")
	if len(parts) != 4 {
		writeError(w, http.StatusBadRequest, "bbox=minLon,minLat,maxLon,maxLat is required")
		return
	}
	minLon, e1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	minLat, e2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	maxLon, e3 := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
	maxLat, e4 := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
		writeError(w, http.StatusBadRequest, "invalid bbox coordinates")
		return
	}
	zoom, _ := strconv.ParseFloat(r.URL.Query().Get("zoom"), 64)
	feedersOnly := zoom > 0 && zoom < 13.0

	query := `
		SELECT cnn, street_name, from_street, to_street,
			diameter_inches, is_feeder, material,
			latest_permit, latest_date, purpose, permit_count, source,
			ST_AsGeoJSON(geom, 5)
		FROM water_mains
		WHERE geom && ST_MakeEnvelope($1, $2, $3, $4, 4326)
	`
	if feedersOnly {
		query += ` AND is_feeder = TRUE`
	}
	query += ` ORDER BY is_feeder DESC, diameter_inches DESC, permit_count DESC LIMIT 2500`

	fc := emptyFeatureCollection()
	rows, err := s.pool.Query(r.Context(), query, minLon, minLat, maxLon, maxLat)
	if err == nil {
		for rows.Next() {
			var cnn, street, fromSt, toSt, mat, permit, dt, purpose, src, gj string
			var diam, pcnt int
			var feeder bool
			if rows.Scan(&cnn, &street, &fromSt, &toSt, &diam, &feeder, &mat, &permit, &dt, &purpose, &pcnt, &src, &gj) == nil {
				fc.Features = append(fc.Features, GeoJSONFeature{
					Type:     "Feature",
					ID:       "main-" + cnn,
					Geometry: json.RawMessage(gj),
					Properties: map[string]any{
						"cnn":            cnn,
						"kind":           "water_main",
						"streetName":     street,
						"fromStreet":     fromSt,
						"toStreet":       toSt,
						"diameterInches": diam,
						"isFeeder":       feeder,
						"material":       mat,
						"latestPermit":   permit,
						"latestDate":     dt,
						"purpose":        purpose,
						"permitCount":    pcnt,
						"dataSource":     src,
						"accuracy":       "permit",
					},
				})
			}
		}
		rows.Close()
	}
	writeJSON(w, http.StatusOK, fc)
}

func (s *Server) handleTriggerIngest(w http.ResponseWriter, r *http.Request) {
	only := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("only")))
	if only == "aqueducts" {
		n, err := s.ingestor.RunAqueductsOnly(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":            "completed",
			"upgradedAqueducts": n,
		})
		return
	}
	if only == "agency_mains" {
		n, err := s.ingestor.RunBayAreaAgencyMainsOnly(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":      "completed",
			"agencyMains": n,
		})
		return
	}
	if only == "mains" {
		n, err := s.ingestor.RunMainsOnly(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":     "completed",
			"waterMains": n,
		})
		return
	}
	if only == "env" || only == "environmental" || only == "pfas" {
		sites, pfas, err := s.ingestor.RunEnvironmentalOnly(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":             "completed",
			"environmentalSites": sites,
			"pfasDetections":     pfas,
		})
		return
	}
	if only == "reservoirs" {
		n, err := s.ingestor.RunReservoirsOnly(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":     "completed",
			"reservoirs": n,
		})
		return
	}
	running, stage := s.ingestor.State()
	if running {
		writeJSON(w, http.StatusConflict, map[string]any{
			"status": "already_running",
			"stage":  stage,
		})
		return
	}
	counties := s.ingestCounties
	if raw := strings.TrimSpace(r.URL.Query().Get("counties")); raw != "" {
		counties = ingest.ParseCounties(raw)
	}
	go func() {
		if err := s.ingestor.Run(context.Background(), ingest.Options{Counties: counties}); err != nil {
			log.Printf("[api/ingest] background ingest failed: %v", err)
		}
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":   "started",
		"counties": counties,
	})
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, "unknown API route")
		return
	}
	if s.staticDir == "" {
		writeError(w, http.StatusNotFound, "static frontend not configured")
		return
	}

	clean := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
	if clean == "." {
		clean = "index.html"
	}
	fullPath := filepath.Join(s.staticDir, clean)
	if st, err := os.Stat(fullPath); err == nil && !st.IsDir() {
		http.ServeFile(w, r, fullPath)
		return
	}
	indexPath := filepath.Join(s.staticDir, "index.html")
	if _, err := os.Stat(indexPath); err != nil {
		writeError(w, http.StatusNotFound, "index.html not found")
		return
	}
	http.ServeFile(w, r, indexPath)
}
