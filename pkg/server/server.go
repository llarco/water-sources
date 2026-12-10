package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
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

	overviewMu         sync.RWMutex
	overviewBuildMu    sync.Mutex
	overviewCache      *cachedPayload
	overviewRefreshing atomic.Bool

	statusMu         sync.RWMutex
	statusCache      *cachedPayload
	statusRefreshing atomic.Bool

	lookupCache  *ttlPayloadCache
	suggestCache *ttlPayloadCache

	lookupLimiter  *ipRateLimiter
	suggestLimiter *ipRateLimiter
	loginLimiter   *ipRateLimiter
	loginGuard     *loginBruteForceGuard
	tileLimiter    *ipRateLimiter
	triageLimiter  *ipRateLimiter
	naipLimiter    *ipRateLimiter

	accessGateHosts      map[string]bool
	internalAllowedHosts map[string]bool
	adminAllowedEmails   map[string]bool
	cfVerifier           *cfAccessVerifier
	accessKeyMu          sync.Mutex
	accessSigningKey     []byte
	auditDedupMu         sync.Mutex
	auditDedup           map[string]time.Time
	auditWorkerOnce      sync.Once
	auditCh              chan auditEventItem
	naipFlightMu         sync.Mutex
	naipFlight           map[string]*naipFlightCall

	httpRequests  atomic.Int64
	lookupQueries atomic.Int64
}

type naipFlightCall struct {
	done chan struct{}
	jpg  []byte
	err  error
}

// New creates a configured Server.
func New(pool *pgxpool.Pool, ingestor *ingest.Runner, staticDir string, ingestCounties []string) *Server {
	s := &Server{
		pool:                 pool,
		geocoder:             geocode.NewClient(),
		ingestor:             ingestor,
		staticDir:            staticDir,
		ingestCounties:       ingestCounties,
		lookupCache:          newTTLPayloadCache(512),
		suggestCache:         newTTLPayloadCache(256),
		lookupLimiter:        newIPRateLimiter(30, 12),
		suggestLimiter:       newIPRateLimiter(60, 20),
		loginLimiter:         newIPRateLimiter(6, 10),
		loginGuard:           newLoginBruteForceGuard(),
		tileLimiter:          newIPRateLimiter(600, 120),
		triageLimiter:        newIPRateLimiter(60, 20),
		naipLimiter:          newIPRateLimiter(30, 12),
		accessGateHosts:      parseHostSet(os.Getenv("ACCESS_GATE_HOSTS")),
		internalAllowedHosts: parseHostSet(os.Getenv("INTERNAL_ALLOWED_HOSTS")),
		adminAllowedEmails:   parseAllowedEmails(os.Getenv("ADMIN_ALLOWED_EMAILS")),
		cfVerifier:           newCFAccessVerifierFromEnv(),
		naipFlight:           make(map[string]*naipFlightCall),
	}
	return s
}

// WarmCache pre-computes the heavy /api/overview and /api/status payloads into RAM
// so the very first page load is served in milliseconds.
func (s *Server) WarmCache(ctx context.Context) {
	t0 := time.Now()
	warmCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if _, err := s.getOrBuildOverview(warmCtx); err != nil {
		log.Printf("[cache] warm overview failed: %v", err)
		return
	}
	_, _ = s.getOrBuildStatus(warmCtx)
	log.Printf("[cache] warmed /api/overview and /api/status in %s", time.Since(t0).Round(time.Millisecond))
}

// InvalidateCaches clears all in-memory API response caches (called after ingestion finishes).
func (s *Server) InvalidateCaches() {
	s.overviewMu.Lock()
	s.overviewCache = nil
	s.overviewMu.Unlock()

	s.statusMu.Lock()
	s.statusCache = nil
	s.statusMu.Unlock()

	s.lookupCache.clear()
	s.suggestCache.clear()
}

// Handler returns the root http.Handler wrapped with gzip compression.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /metrics", s.handleMetrics)
	mux.HandleFunc("GET /api/auth/status", s.handleAuthStatus)
	mux.HandleFunc("POST /api/auth/login", s.handleAuthLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleAuthLogout)
	mux.HandleFunc("GET /api/admin/access-codes", s.handleAdminListAccessCodes)
	mux.HandleFunc("POST /api/admin/access-codes", s.handleAdminCreateAccessCode)
	mux.HandleFunc("PATCH /api/admin/access-codes/{id}", s.handleAdminUpdateAccessCode)
	mux.HandleFunc("DELETE /api/admin/access-codes/{id}", s.handleAdminDeleteAccessCode)
	mux.HandleFunc("GET /api/admin/audit", s.handleAdminListAudit)
	mux.HandleFunc("POST /api/admin/audit", s.handleAdminIngestAudit)
	mux.HandleFunc("POST /api/admin/lockouts/clear", s.handleAdminClearLockouts)
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("GET /api/overview", s.handleOverview)
	mux.HandleFunc("GET /api/lookup", s.handleLookup)
	mux.HandleFunc("GET /api/system/{pwsid}", s.handleSystem)
	mux.HandleFunc("GET /api/suggest", s.handleSuggest)
	mux.HandleFunc("GET /api/mains", s.handleWaterMains)
	mux.HandleFunc("GET /api/tiles/{layer}/{z}/{x}/{y}", s.handleVectorTile)
	mux.HandleFunc("GET /api/triage/overview", s.handleTriageOverview)
	mux.HandleFunc("GET /api/triage/candidates/{id}", s.handleTriageCandidateDetail)
	mux.HandleFunc("GET /api/triage/candidates/{id}/naip.jpg", s.handleTriageCandidateNAIP)
	mux.HandleFunc("POST /api/ingest", s.handleTriggerIngest)
	mux.HandleFunc("/", s.handleSPA)

	return securityHeadersMiddleware(gzipMiddleware(s.accessGateMiddleware(s.csrfProtectionMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.httpRequests.Add(1)
		mux.ServeHTTP(w, r)
	})))))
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
		log.Printf("[healthz] postgres ping failed: %v", err)
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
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
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM public_wells`).Scan(&c.PublicWells)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM water_mains`).Scan(&c.WaterMains)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM environmental_sites`).Scan(&c.EnvironmentalSites)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM pfas_detections`).Scan(&c.PFASDetections)
	return c
}

func (s *Server) buildStatusResponse(ctx context.Context) StatusResponse {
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

	return StatusResponse{
		OK:            true,
		IngestRunning: running,
		IngestStage:   stage,
		Counts:        counts,
		Regions:       s.getRegionSummaries(ctx),
		LastIngestRun: lastRun,
	}
}

func (s *Server) getOrBuildStatus(ctx context.Context) (*cachedPayload, error) {
	running, _ := s.ingestor.State()
	if !running {
		s.statusMu.RLock()
		cached := s.statusCache
		s.statusMu.RUnlock()
		if cached != nil {
			if time.Now().Before(cached.expiresAt) {
				return cached, nil
			}
			// Stale-while-revalidate: serve immediately and refresh in background.
			if s.statusRefreshing.CompareAndSwap(false, true) {
				go func() {
					defer s.statusRefreshing.Store(false)
					bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
					defer cancel()
					resp := s.buildStatusResponse(bgCtx)
					if payload, err := buildCachedPayload(resp, 60*time.Second); err == nil {
						s.statusMu.Lock()
						s.statusCache = payload
						s.statusMu.Unlock()
					}
				}()
			}
			return cached, nil
		}
	}
	resp := s.buildStatusResponse(ctx)
	ttl := 60 * time.Second
	if resp.IngestRunning {
		ttl = 0
	}
	payload, err := buildCachedPayload(resp, ttl)
	if err != nil {
		return nil, err
	}
	if !resp.IngestRunning {
		s.statusMu.Lock()
		s.statusCache = payload
		s.statusMu.Unlock()
	}
	return payload, nil
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	running, _ := s.ingestor.State()
	payload, err := s.getOrBuildStatus(r.Context())
	if err != nil {
		log.Printf("[status] build failed: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to load status")
		return
	}
	cc := s.cacheControl(r, 15, 30)
	if running {
		cc = "no-cache"
	}
	serveCachedJSON(w, r, payload, cc)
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

func (s *Server) buildOverviewResponse(ctx context.Context) OverviewResponse {
	resp := OverviewResponse{
		Aqueducts:         emptyFeatureCollection(),
		WaterFeatures:     emptyFeatureCollection(),
		ServiceBoundaries: emptyFeatureCollection(),
	}

	var wg sync.WaitGroup

	var liveBySlug map[string]LiveStationReading
	wg.Add(1)
	go func() {
		defer wg.Done()
		res, snow, m := s.loadLiveCDECReadings(ctx)
		resp.LiveReservoirs = res
		resp.Snowpack = snow
		liveBySlug = m
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		resp.EnvironmentalSites = s.loadAllEnvironmentalGeoJSON(ctx)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		resp.PFASPoints = s.loadAllPFASGeoJSON(ctx)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		resp.Regions = s.getRegionSummaries(ctx)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		resp.Stats = s.getCounts(ctx)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		fc := emptyFeatureCollection()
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
					fc.Features = append(fc.Features, GeoJSONFeature{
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
		resp.Aqueducts = fc
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		fc := emptyFeatureCollection()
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
					fc.Features = append(fc.Features, GeoJSONFeature{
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
		resp.WaterFeatures = fc
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		fc := emptyFeatureCollection()
		// Simplified service boundaries for major Northern/Central CA systems (population >= 3000) for clickable overview!
		bRows, err := s.pool.Query(ctx, `
			SELECT sb.pwsid, sb.water_system_name, sb.county, COALESCE(ws.population, 0),
				ST_AsGeoJSON(ST_SimplifyPreserveTopology(sb.geom, 0.0012), 4)
			FROM service_boundaries sb
			JOIN water_systems ws ON ws.pwsid = sb.pwsid
			WHERE LOWER(sb.boundary_type) = 'water service area'
			  AND (ws.population >= 3000 OR sb.pwsid IN ('CA3810700', 'CA3810702', 'CA0110016'))
			ORDER BY ws.population DESC
			LIMIT 320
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
					fc.Features = append(fc.Features, GeoJSONFeature{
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
		resp.ServiceBoundaries = fc
	}()

	wg.Wait()
	// Attach live CDEC reservoir storage (% capacity, AF, obsDate) onto matching reservoir map features.
	if len(liveBySlug) > 0 {
		for i := range resp.WaterFeatures.Features {
			props := resp.WaterFeatures.Features[i].Properties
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
	return resp
}

func (s *Server) getOrBuildOverview(ctx context.Context) (*cachedPayload, error) {
	s.overviewMu.RLock()
	cached := s.overviewCache
	s.overviewMu.RUnlock()
	if cached != nil {
		if time.Now().Before(cached.expiresAt) {
			return cached, nil
		}
		// Stale-while-revalidate: never block a user for ~2.4s on cache expiry;
		// serve the cached payload immediately and rebuild asynchronously.
		if s.overviewRefreshing.CompareAndSwap(false, true) {
			go func() {
				defer s.overviewRefreshing.Store(false)
				bgCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				_, _ = s.rebuildOverviewCache(bgCtx)
			}()
		}
		return cached, nil
	}
	return s.rebuildOverviewCache(ctx)
}

func (s *Server) rebuildOverviewCache(ctx context.Context) (*cachedPayload, error) {
	// Singleflight lock so concurrent requests on cold start don't stampede PostGIS.
	s.overviewBuildMu.Lock()
	defer s.overviewBuildMu.Unlock()

	s.overviewMu.RLock()
	cached := s.overviewCache
	s.overviewMu.RUnlock()
	if cached != nil && time.Now().Before(cached.expiresAt) {
		return cached, nil
	}

	resp := s.buildOverviewResponse(ctx)
	ttl := 15 * time.Minute
	if running, _ := s.ingestor.State(); running {
		ttl = 15 * time.Second
	}
	payload, err := buildCachedPayload(resp, ttl)
	if err != nil {
		return nil, err
	}
	s.overviewMu.Lock()
	s.overviewCache = payload
	s.overviewMu.Unlock()
	return payload, nil
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	payload, err := s.getOrBuildOverview(r.Context())
	if err != nil {
		log.Printf("[overview] build failed: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to load overview")
		return
	}
	serveCachedJSON(w, r, payload, s.cacheControl(r, 120, 600))
}

func (s *Server) handleLookup(w http.ResponseWriter, r *http.Request) {
	if !s.lookupLimiter.allow(clientIP(r)) {
		w.Header().Set("Retry-After", "10")
		writeError(w, http.StatusTooManyRequests, "rate limit exceeded — please wait a few seconds before searching again")
		return
	}
	s.lookupQueries.Add(1)
	ctx := r.Context()

	address := strings.TrimSpace(r.URL.Query().Get("address"))
	magicKey := strings.TrimSpace(r.URL.Query().Get("magicKey"))
	latStr := strings.TrimSpace(r.URL.Query().Get("lat"))
	lonStr := strings.TrimSpace(r.URL.Query().Get("lon"))
	pwsid := strings.TrimSpace(r.URL.Query().Get("pwsid"))
	if len(address) > 200 {
		writeError(w, http.StatusBadRequest, "address too long")
		return
	}
	if len(magicKey) > 256 || len(pwsid) > 32 {
		writeError(w, http.StatusBadRequest, "invalid query parameter length")
		return
	}

	if pwsid != "" {
		cacheKey := "pwsid:" + strings.ToUpper(pwsid)
		if cached := s.lookupCache.get(cacheKey); cached != nil {
			serveCachedJSON(w, r, cached, s.cacheControl(r, 120, 0))
			return
		}
		resp, err := s.lookupByPWSID(ctx, pwsid)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		if payload, err := buildCachedPayload(resp, 15*time.Minute); err == nil {
			s.lookupCache.set(cacheKey, payload)
			serveCachedJSON(w, r, payload, s.cacheControl(r, 120, 0))
			return
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}

	var q QueryLocation
	var cacheKey string
	hasCoords := false
	var parsedLat, parsedLon float64
	if latStr != "" && lonStr != "" {
		lat, err1 := strconv.ParseFloat(latStr, 64)
		lon, err2 := strconv.ParseFloat(lonStr, 64)
		if err1 != nil || err2 != nil || math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lon) || math.IsInf(lon, 0) || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
			writeError(w, http.StatusBadRequest, "invalid lat/lon coordinates")
			return
		}
		// Guard against Null Island (0,0) sent by stale clients when an address is also present.
		if !(lat == 0 && lon == 0 && address != "") {
			parsedLat, parsedLon = lat, lon
			hasCoords = true
		}
	}
	if hasCoords {
		lat, lon := parsedLat, parsedLon
		if s.isPublicGatedRequest(r) {
			_, lbl := s.validateSessionCookie(ctx, r)
			detail := address
			if detail == "" {
				detail = fmt.Sprintf("%.4f, %.4f", lat, lon)
			}
			s.recordAuditFromRequest(r, "water_lookup", "info", lbl, "", "Looked up "+detail)
		}
		cacheKey = fmt.Sprintf("pt:%.4f,%.4f:%s", lat, lon, strings.ToLower(address))
		if cached := s.lookupCache.get(cacheKey); cached != nil {
			serveCachedJSON(w, r, cached, s.cacheControl(r, 120, 0))
			return
		}
		label := address
		geocoderName := "Map Pin"
		if label == "" {
			if rev := s.reverseGeocodeCached(ctx, lat, lon); rev != "" {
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
		if s.isPublicGatedRequest(r) {
			_, lbl := s.validateSessionCookie(ctx, r)
			s.recordAuditFromRequest(r, "water_lookup", "info", lbl, "", "Looked up "+address)
		}
		cacheKey = "addr:" + strings.ToLower(address)
		if cached := s.lookupCache.get(cacheKey); cached != nil {
			serveCachedJSON(w, r, cached, s.cacheControl(r, 120, 0))
			return
		}
		res, err := s.geocodeCached(ctx, address, magicKey)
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
	if payload, err := buildCachedPayload(resp, 15*time.Minute); err == nil {
		s.lookupCache.set(cacheKey, payload)
		serveCachedJSON(w, r, payload, s.cacheControl(r, 120, 0))
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSystem(w http.ResponseWriter, r *http.Request) {
	if !s.lookupLimiter.allow(clientIP(r)) {
		w.Header().Set("Retry-After", "10")
		writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
		return
	}
	s.lookupQueries.Add(1)
	pwsid := strings.TrimSpace(r.PathValue("pwsid"))
	if len(pwsid) == 0 || len(pwsid) > 32 {
		writeError(w, http.StatusBadRequest, "invalid pwsid")
		return
	}
	if s.isPublicGatedRequest(r) && pwsid != "" {
		_, lbl := s.validateSessionCookie(r.Context(), r)
		s.recordAuditFromRequest(r, "water_lookup", "info", lbl, "", "Inspected water system "+strings.ToUpper(pwsid))
	}
	cacheKey := "pwsid:" + strings.ToUpper(pwsid)
	if cached := s.lookupCache.get(cacheKey); cached != nil {
		serveCachedJSON(w, r, cached, s.cacheControl(r, 120, 0))
		return
	}
	resp, err := s.lookupByPWSID(r.Context(), pwsid)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if payload, err := buildCachedPayload(resp, 15*time.Minute); err == nil {
		s.lookupCache.set(cacheKey, payload)
		serveCachedJSON(w, r, payload, s.cacheControl(r, 120, 0))
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSuggest(w http.ResponseWriter, r *http.Request) {
	if !s.suggestLimiter.allow(clientIP(r)) {
		w.Header().Set("Retry-After", "5")
		writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) < 2 {
		writeJSON(w, http.StatusOK, map[string]any{"suggestions": []any{}, "systems": []any{}})
		return
	}
	if len(q) > 120 {
		q = q[:120]
	}
	cacheKey := "suggest:" + strings.ToLower(q)
	if cached := s.suggestCache.get(cacheKey); cached != nil {
		serveCachedJSON(w, r, cached, s.cacheControl(r, 120, 0))
		return
	}
	ctx := r.Context()

	type sysMatch struct {
		PWSID  string `json:"pwsid"`
		Name   string `json:"name"`
		County string `json:"county"`
	}
	sysMatches := []sysMatch{}
	var suggestions []geocode.Suggestion
	suggestComplete := true
	var suggestErr error

	// Run fast local Postgres water-system lookup and external address autocomplete
	// concurrently so total latency is bounded by the single fastest upstream.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		rows, err := s.pool.Query(ctx, `
			SELECT ws.pwsid, ws.name, ws.county
			FROM water_systems ws
			WHERE UPPER(ws.name) LIKE '%' || UPPER($1) || '%'
			   OR UPPER(ws.city) LIKE '%' || UPPER($1) || '%'
			   OR UPPER(ws.pwsid) LIKE '%' || UPPER($1) || '%'
			ORDER BY
				CASE
					WHEN UPPER(ws.name) LIKE UPPER($1) || '%' OR UPPER(ws.city) LIKE UPPER($1) || '%' THEN 0
					ELSE 1
				END,
				EXISTS (SELECT 1 FROM service_boundaries sb WHERE sb.pwsid = ws.pwsid) DESC,
				ws.population DESC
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
	}()

	if len(q) >= 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			suggestions, suggestComplete, suggestErr = s.geocoder.Suggest(ctx, q)
		}()
	}
	wg.Wait()

	if len(suggestions) > 0 {
		suggestions = s.filterCoveredSuggestions(ctx, suggestions)
	}
	if suggestions == nil {
		suggestions = []geocode.Suggestion{}
	}
	resp := map[string]any{
		"suggestions": suggestions,
		"systems":     sysMatches,
	}
	// Only long-cache complete lookups so an occasional upstream timeout on one
	// candidate never poisons the suggest cache with missing top matches.
	if suggestErr == nil && suggestComplete {
		if payload, err := buildCachedPayload(resp, 10*time.Minute); err == nil {
			s.suggestCache.set(cacheKey, payload)
			serveCachedJSON(w, r, payload, s.cacheControl(r, 120, 0))
			return
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// filterCoveredSuggestions keeps only autocomplete suggestions whose coordinates fall
// inside (or within 2.5km of) a covered SWRCB service_boundaries polygon — matching the
// exact coverage rule enforced by lookupByPoint — and annotates each with its primary
// water system name.
func (s *Server) filterCoveredSuggestions(ctx context.Context, raw []geocode.Suggestion) []geocode.Suggestion {
	if len(raw) == 0 {
		return nil
	}
	idxs := make([]int32, 0, len(raw))
	lons := make([]float64, 0, len(raw))
	lats := make([]float64, 0, len(raw))
	for i, sg := range raw {
		if sg.Lat == 0 && sg.Lon == 0 {
			continue
		}
		idxs = append(idxs, int32(i))
		lons = append(lons, sg.Lon)
		lats = append(lats, sg.Lat)
	}
	if len(idxs) == 0 {
		return nil
	}

	rows, err := s.pool.Query(ctx, `
		WITH pts AS (
			SELECT idx, ST_SetSRID(ST_MakePoint(lon, lat), 4326) AS pt
			FROM UNNEST($1::int[], $2::double precision[], $3::double precision[]) AS t(idx, lon, lat)
		)
		SELECT pts.idx, m.water_system_name
		FROM pts
		JOIN LATERAL (
			SELECT sb.water_system_name
			FROM service_boundaries sb
			WHERE ST_DWithin(sb.geom, pts.pt, 0.03)
			  AND (
				ST_Contains(sb.geom, pts.pt)
				OR ST_DWithin(sb.geom::geography, pts.pt::geography, 2500)
			  )
			ORDER BY
				CASE WHEN ST_Contains(sb.geom, pts.pt) THEN 0 ELSE 1 END,
				CASE
					WHEN LOWER(sb.boundary_type) = 'water service area' THEN 0
					WHEN LOWER(sb.boundary_type) = 'jurisdictional area' THEN 1
					ELSE 2
				END,
				sb.area_sq_m ASC
			LIMIT 1
		) m ON TRUE
		ORDER BY pts.idx ASC
	`, idxs, lons, lats)
	if err != nil {
		log.Printf("[api/suggest] coverage filter query failed: %v", err)
		return nil
	}
	defer rows.Close()

	out := make([]geocode.Suggestion, 0, 5)
	for rows.Next() {
		var idx int32
		var sysName string
		if err := rows.Scan(&idx, &sysName); err != nil {
			continue
		}
		if int(idx) >= 0 && int(idx) < len(raw) {
			sg := raw[idx]
			sg.SystemName = strings.TrimSpace(sysName)
			out = append(out, sg)
			if len(out) >= 5 {
				break
			}
		}
	}
	return out
}

func (s *Server) handleWaterMains(w http.ResponseWriter, r *http.Request) {
	if !s.lookupLimiter.allow(clientIP(r)) {
		w.Header().Set("Retry-After", "5")
		writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
		return
	}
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
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil ||
		math.IsNaN(minLon) || math.IsNaN(minLat) || math.IsNaN(maxLon) || math.IsNaN(maxLat) ||
		math.IsInf(minLon, 0) || math.IsInf(minLat, 0) || math.IsInf(maxLon, 0) || math.IsInf(maxLat, 0) ||
		minLon >= maxLon || minLat >= maxLat ||
		minLon < -180 || maxLon > 180 || minLat < -90 || maxLat > 90 ||
		(maxLon-minLon) > 2.5 || (maxLat-minLat) > 2.5 {
		writeError(w, http.StatusBadRequest, "invalid or oversized bbox coordinates")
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
	if !s.isIngestAuthorized(r) {
		writeError(w, http.StatusUnauthorized, "unauthorized: ingest requires admin bearer token or internal cluster access")
		return
	}
	only := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("only")))
	if only == "aqueducts" {
		n, err := s.ingestor.RunAqueductsOnly(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.InvalidateCaches()
		go s.WarmCache(context.Background())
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
		s.InvalidateCaches()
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
		s.InvalidateCaches()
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
		s.InvalidateCaches()
		go s.WarmCache(context.Background())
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
		s.InvalidateCaches()
		go s.WarmCache(context.Background())
		writeJSON(w, http.StatusOK, map[string]any{
			"status":     "completed",
			"reservoirs": n,
		})
		return
	}
	if only == "cdec" {
		n, err := s.ingestor.RunCDECOnly(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.InvalidateCaches()
		go s.WarmCache(context.Background())
		writeJSON(w, http.StatusOK, map[string]any{
			"status":       "completed",
			"cdecStations": n,
		})
		return
	}
	if only == "edt_labs" {
		res, err := s.ingestor.RunEDTLabsOnly(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.InvalidateCaches()
		go s.WarmCache(context.Background())
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "completed",
			"result": res,
		})
		return
	}
	if only == "sources" {
		res, err := s.ingestor.RunSourcesOnly(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.InvalidateCaches()
		go s.WarmCache(context.Background())
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "completed",
			"result": res,
		})
		return
	}
	if only == "triage" {
		counties := s.ingestCounties
		if raw := strings.TrimSpace(r.URL.Query().Get("counties")); raw != "" {
			counties = ingest.ParseCounties(raw)
		}
		go func() {
			res, err := s.ingestor.RunTriageOnly(context.Background(), counties)
			if err != nil {
				log.Printf("[api/ingest] background triage screening failed: %v", err)
				return
			}
			log.Printf("[api/ingest] background triage screening completed: %+v", res)
			s.InvalidateCaches()
			s.WarmCache(context.Background())
		}()
		writeJSON(w, http.StatusAccepted, map[string]any{
			"status":   "started",
			"only":     "triage",
			"counties": counties,
		})
		return
	}
	if only == "enrichment" {
		res, err := s.ingestor.RunEnrichmentRefresh(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.InvalidateCaches()
		go s.WarmCache(context.Background())
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "completed",
			"result": res,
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
			return
		}
		s.InvalidateCaches()
		s.WarmCache(context.Background())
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
	if clean == "." || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		clean = "index.html"
	}
	absStatic, err1 := filepath.Abs(s.staticDir)
	fullPath, err2 := filepath.Abs(filepath.Join(s.staticDir, clean))
	if err1 != nil || err2 != nil {
		writeError(w, http.StatusNotFound, "static frontend unavailable")
		return
	}
	rel, relErr := filepath.Rel(absStatic, fullPath)
	if relErr != nil || strings.HasPrefix(rel, "..") {
		writeError(w, http.StatusForbidden, "invalid path")
		return
	}
	if st, err := os.Stat(fullPath); err == nil && !st.IsDir() {
		if strings.HasPrefix(clean, "assets"+string(filepath.Separator)) || strings.HasPrefix(clean, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else if clean == "index.html" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFile(w, r, fullPath)
		return
	}
	indexPath := filepath.Join(s.staticDir, "index.html")
	if _, err := os.Stat(indexPath); err != nil {
		writeError(w, http.StatusNotFound, "index.html not found")
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, indexPath)
}
