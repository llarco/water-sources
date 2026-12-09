package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/llarco/water-sources/pkg/catalog"
)

// Options controls which California counties and sources are ingested.
type Options struct {
	Counties []string // uppercase county names, or empty / ["ALL"] for statewide
}

// ParseCounties parses a comma-separated county list; empty defaults to all 18 covered Northern/Central CA counties.
func ParseCounties(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return append([]string(nil), catalog.DefaultNorthernCACounties...)
	}
	if strings.EqualFold(raw, "ALL") {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.ToUpper(strings.TrimSpace(p))
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return append([]string(nil), catalog.DefaultNorthernCACounties...)
	}
	return out
}

// Runner executes idempotent public data ingestion into PostGIS.
type Runner struct {
	pool   *pgxpool.Pool
	client *http.Client

	mu      sync.Mutex
	running bool
	stage   string
}

// NewRunner creates an ingestion runner.
func NewRunner(pool *pgxpool.Pool) *Runner {
	return &Runner{
		pool: pool,
		client: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

// State reports whether an ingestion is currently running and its current phase.
func (r *Runner) State() (bool, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running, r.stage
}

func (r *Runner) setStage(stage string) {
	r.mu.Lock()
	r.stage = stage
	r.mu.Unlock()
	log.Printf("[ingest] stage: %s", stage)
}

// Run executes the full public California/Bay Area ingestion pipeline.
func (r *Runner) Run(ctx context.Context, opts Options) error {
	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return fmt.Errorf("ingestion already running (stage: %s)", r.stage)
	}
	r.running = true
	r.stage = "starting"
	r.mu.Unlock()

	defer func() {
		r.mu.Lock()
		r.running = false
		r.stage = "idle"
		r.mu.Unlock()
	}()

	countiesLabel := "ALL"
	if len(opts.Counties) > 0 {
		countiesLabel = strings.Join(opts.Counties, ",")
	}

	var runID int64
	_ = r.pool.QueryRow(ctx,
		`INSERT INTO ingest_runs (status, counties) VALUES ('running', $1) RETURNING id`,
		countiesLabel,
	).Scan(&runID)

	fail := func(err error) error {
		if runID > 0 {
			_, _ = r.pool.Exec(context.Background(),
				`UPDATE ingest_runs SET finished_at = NOW(), status = 'failed', error_text = $2 WHERE id = $1`,
				runID, err.Error(),
			)
		}
		return err
	}

	// 1. Seed curated verified public infrastructure catalog (aqueducts, reservoirs, WTPs, CCR links)
	r.setStage("seeding Bay Area & Sierra infrastructure catalog")
	aqCount, featCount, err := r.seedCatalog(ctx)
	if err != nil {
		return fail(fmt.Errorf("seed catalog: %w", err))
	}
	log.Printf("[ingest] seeded %d aqueducts, %d verified public water features", aqCount, featCount)

	// 1b. Upgrade aqueduct paths with official California DWR surveyed GIS centerlines
	r.setStage("fetching California DWR surveyed aqueduct centerlines (i12 & i17)")
	if dwrCount, err := r.ingestDWRAqueducts(ctx); err != nil {
		log.Printf("[ingest] WARN: DWR aqueduct centerline upgrade partial error: %v", err)
	} else {
		log.Printf("[ingest] upgraded %d aqueducts with official DWR surveyed GIS geometry", dwrCount)
	}

	// 1c. Ingest public Bay Area municipal reservoirs (CA DWR DSOD + municipal tanks)
	r.setStage("fetching California DWR DSOD & municipal reservoirs")
	if resCount, err := r.IngestPublicReservoirs(ctx); err != nil {
		log.Printf("[ingest] WARN: public reservoirs ingest partial error: %v", err)
	} else {
		log.Printf("[ingest] loaded %d public Bay Area reservoirs/tanks", resCount)
	}

	// 2. Ingest SWRCB Drinking Water Watch (DWW) Public Water System metadata CSV
	r.setStage("fetching SWRCB Drinking Water Watch CSV")
	sysCount, err := r.ingestDWW(ctx, opts.Counties)
	if err != nil {
		log.Printf("[ingest] WARN: DWW CSV ingest failed (continuing): %v", err)
	} else {
		log.Printf("[ingest] upserted %d water systems from SWRCB DWW", sysCount)
	}

	// 3. Ingest SWRCB SABL (System Area Boundary Layer) PostGIS polygons
	r.setStage("fetching SWRCB SABL service area boundary polygons")
	boundCount, err := r.ingestSABL(ctx, opts.Counties)
	if err != nil {
		return fail(fmt.Errorf("ingest SABL: %w", err))
	}
	log.Printf("[ingest] loaded %d SWRCB SABL service boundaries", boundCount)

	// 4. Apply curated CCR URLs, official website URLs, and summaries onto water_systems
	r.setStage("applying public Consumer Confidence Report (CCR) links")
	if err := r.applySystemEnrichments(ctx); err != nil {
		log.Printf("[ingest] WARN: system enrichments: %v", err)
	}

	// 5. Ingest EPA/SWRCB SDWIS facilities, wholesale links, treatments & violations
	r.setStage("fetching EPA/SWRCB SDWIS facilities, wholesale connections & treatments")
	facCount, err := r.ingestSDWIS(ctx, opts.Counties)
	if err != nil {
		log.Printf("[ingest] WARN: SDWIS ingest partial error: %v", err)
	}
	log.Printf("[ingest] upserted %d SDWIS facilities", facCount)

	// 6. Match SDWIS facilities to verified spatial coordinates (water_features)
	r.setStage("linking SDWIS facilities to geographic coordinates")
	linked, err := r.linkFacilitiesToFeatures(ctx)
	if err != nil {
		log.Printf("[ingest] WARN: link facilities to features: %v", err)
	} else {
		log.Printf("[ingest] linked %d SDWIS facilities to verified spatial coordinates", linked)
	}

	// 7. Ingest SWRCB Electronic Annual Report (EAR) water production by source type
	r.setStage("fetching SWRCB Electronic Annual Report (EAR) supply mix")
	earCount, err := r.ingestEAR(ctx)
	if err != nil {
		log.Printf("[ingest] WARN: EAR ingest failed (continuing): %v", err)
	} else {
		log.Printf("[ingest] upserted %d EAR water production breakdown rows", earCount)
	}

	// 8. Ingest SWRCB SAFER Risk Assessment status
	r.setStage("fetching SWRCB SAFER drinking water status")
	saferCount, err := r.ingestSAFER(ctx)
	if err != nil {
		log.Printf("[ingest] WARN: SAFER ingest failed (continuing): %v", err)
	} else {
		log.Printf("[ingest] updated SAFER risk status for %d systems", saferCount)
	}

	// 9. Reconstruct street-level water mains from SF excavation permits + Bay Area agency GIS
	r.setStage("reconstructing Bay Area street water mains from permits & agency GIS")
	if mainsCount, err := r.ingestSFWaterMains(ctx); err != nil {
		log.Printf("[ingest] WARN: SF water mains ingest failed (continuing): %v", err)
	} else {
		log.Printf("[ingest] loaded %d permit-verified SF street water mains", mainsCount)
	}
	if agencyMains, err := r.ingestBayAreaAgencyMains(ctx); err != nil {
		log.Printf("[ingest] WARN: Bay Area agency water mains ingest failed (continuing): %v", err)
	} else {
		log.Printf("[ingest] loaded %d Bay Area agency water mains (SJW, EBMUD, East Palo Alto)", agencyMains)
	}

	// 10. Ingest EPA Superfund NPL, DTSC EnviroStor military cleanup, USACE FUDS, DoD PFAS & UCMR/GAMA PFAS
	r.setStage("fetching EPA Superfund, DoD/Military cleanup sites & PFAS detections")
	if envSites, pfasRows, err := r.IngestEnvironmentalAndPFAS(ctx); err != nil {
		log.Printf("[ingest] WARN: environmental/PFAS ingest partial error: %v", err)
	} else {
		log.Printf("[ingest] loaded %d EPA/military environmental sites and %d PFAS detections/wells", envSites, pfasRows)
	}

	// Final counts from DB
	var dbSystems, dbBoundaries, dbFacilities, dbAqueducts int
	_ = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM water_systems`).Scan(&dbSystems)
	_ = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM service_boundaries`).Scan(&dbBoundaries)
	_ = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM facilities`).Scan(&dbFacilities)
	_ = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM aqueducts`).Scan(&dbAqueducts)

	if runID > 0 {
		_, _ = r.pool.Exec(ctx, `
			UPDATE ingest_runs
			SET finished_at = NOW(), status = 'completed',
				systems_count = $2, boundaries_count = $3,
				facilities_count = $4, aqueducts_count = $5
			WHERE id = $1`,
			runID, dbSystems, dbBoundaries, dbFacilities, dbAqueducts,
		)
	}
	log.Printf("[ingest] DONE! systems=%d boundaries=%d facilities=%d aqueducts=%d",
		dbSystems, dbBoundaries, dbFacilities, dbAqueducts)
	return nil
}

// RunAqueductsOnly refreshes the catalog and official California DWR surveyed aqueduct centerlines.
func (r *Runner) RunAqueductsOnly(ctx context.Context) (int, error) {
	if _, _, err := r.seedCatalog(ctx); err != nil {
		return 0, err
	}
	return r.ingestDWRAqueducts(ctx)
}

// RunBayAreaAgencyMainsOnly ingests non-SF Bay Area agency water main GIS layers (SJW, EBMUD, East Palo Alto).
func (r *Runner) RunBayAreaAgencyMainsOnly(ctx context.Context) (int, error) {
	return r.ingestBayAreaAgencyMains(ctx)
}

// RunMainsOnly ingests permit-verified & agency GIS street-level water mains across the Bay Area.
func (r *Runner) RunMainsOnly(ctx context.Context) (int, error) {
	sfCount, err1 := r.ingestSFWaterMains(ctx)
	agCount, err2 := r.ingestBayAreaAgencyMains(ctx)
	if err1 != nil && err2 != nil {
		return 0, fmt.Errorf("sf: %v; bay_area: %w", err1, err2)
	}
	return sfCount + agCount, nil
}

// RunEnvironmentalOnly ingests EPA Superfund NPL, DTSC EnviroStor military cleanup sites,
// USACE FUDS polygons, EPA Federal/Military PFAS sites, and EPA UCMR + SWRCB GAMA PFAS detections.
func (r *Runner) RunEnvironmentalOnly(ctx context.Context) (int, int, error) {
	return r.IngestEnvironmentalAndPFAS(ctx)
}

// RunReservoirsOnly refreshes the curated infrastructure catalog (including covered urban
// distribution reservoirs like Summit Reservoir in Berkeley) and ingests all Bay Area public
// reservoirs from CA DWR DSOD + municipal water tank GIS feeds.
func (r *Runner) RunReservoirsOnly(ctx context.Context) (int, error) {
	if _, _, err := r.seedCatalog(ctx); err != nil {
		return 0, err
	}
	return r.IngestPublicReservoirs(ctx)
}

func (r *Runner) seedCatalog(ctx context.Context) (int, int, error) {
	for _, aq := range catalog.Aqueducts {
		geojsonBytes, err := json.Marshal(map[string]any{
			"type":        "MultiLineString",
			"coordinates": aq.Lines,
		})
		if err != nil {
			return 0, 0, err
		}
		_, err = r.pool.Exec(ctx, `
			INSERT INTO aqueducts (
				slug, name, operator, system_pwsids, length_miles,
				source_name, destination_name, color, description, data_source, geom
			) VALUES (
				$1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
				ST_Multi(ST_SetSRID(ST_GeomFromGeoJSON($11), 4326))
			)
			ON CONFLICT (slug) DO UPDATE SET
				name = EXCLUDED.name,
				operator = EXCLUDED.operator,
				system_pwsids = EXCLUDED.system_pwsids,
				length_miles = EXCLUDED.length_miles,
				source_name = EXCLUDED.source_name,
				destination_name = EXCLUDED.destination_name,
				color = EXCLUDED.color,
				description = EXCLUDED.description,
				data_source = EXCLUDED.data_source,
				geom = EXCLUDED.geom
		`, aq.Slug, aq.Name, aq.Operator, aq.SystemPWSIDs, aq.LengthMiles,
			aq.SourceName, aq.DestinationName, aq.Color, aq.Description, aq.DataSource, string(geojsonBytes))
		if err != nil {
			return 0, 0, fmt.Errorf("upsert aqueduct %s: %w", aq.Slug, err)
		}
	}

	for _, f := range catalog.WaterFeatures {
		_, err := r.pool.Exec(ctx, `
			INSERT INTO water_features (
				slug, name, feature_type, system_pwsids, match_patterns,
				county, watershed, capacity_af, capacity_mgd, elevation_ft,
				lat, lon, description, source_url, geom
			) VALUES (
				$1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
				$11, $12, $13, $14,
				ST_SetSRID(ST_MakePoint($12, $11), 4326)
			)
			ON CONFLICT (slug) DO UPDATE SET
				name = EXCLUDED.name,
				feature_type = EXCLUDED.feature_type,
				system_pwsids = EXCLUDED.system_pwsids,
				match_patterns = EXCLUDED.match_patterns,
				county = EXCLUDED.county,
				watershed = EXCLUDED.watershed,
				capacity_af = EXCLUDED.capacity_af,
				capacity_mgd = EXCLUDED.capacity_mgd,
				elevation_ft = EXCLUDED.elevation_ft,
				lat = EXCLUDED.lat,
				lon = EXCLUDED.lon,
				description = EXCLUDED.description,
				source_url = EXCLUDED.source_url,
				geom = EXCLUDED.geom
		`, f.Slug, f.Name, f.FeatureType, f.SystemPWSIDs, f.MatchPatterns,
			f.County, f.Watershed, f.CapacityAF, f.CapacityMGD, f.ElevationFt,
			f.Lat, f.Lon, f.Description, f.SourceURL)
		if err != nil {
			return 0, 0, fmt.Errorf("upsert feature %s: %w", f.Slug, err)
		}
	}

	for _, link := range catalog.ExtraWholesaleLinks {
		_, err := r.pool.Exec(ctx, `
			INSERT INTO wholesale_links (
				buyer_pwsid, seller_pwsid, connection_name, water_type_code, availability_code, notes, source
			) VALUES ($1, $2, $3, $4, $5, $6, 'CATALOG')
			ON CONFLICT (buyer_pwsid, seller_pwsid, connection_name) DO UPDATE SET
				notes = CASE WHEN EXCLUDED.notes <> '' THEN EXCLUDED.notes ELSE wholesale_links.notes END
		`, link.BuyerPWSID, link.SellerPWSID, link.ConnectionName, link.WaterTypeCode, link.AvailabilityCode, link.Notes)
		if err != nil {
			return 0, 0, fmt.Errorf("upsert wholesale link %s->%s: %w", link.BuyerPWSID, link.SellerPWSID, err)
		}
	}

	return len(catalog.Aqueducts), len(catalog.WaterFeatures), nil
}

func (r *Runner) applySystemEnrichments(ctx context.Context) error {
	for pwsid, e := range catalog.SystemEnrichments {
		_, err := r.pool.Exec(ctx, `
			UPDATE water_systems
			SET ccr_url = $2,
				website_url = $3,
				summary = $4,
				updated_at = NOW()
			WHERE pwsid = $1
		`, pwsid, e.CCRURL, e.WebsiteURL, e.Summary)
		if err != nil {
			return err
		}
	}
	return nil
}

// linkFacilitiesToFeatures matches SDWIS facilities against verified public spatial
// features (by system PWSID + uppercase substring match pattern) so facilities
// automatically inherit exact geographic coordinates and descriptions.
func (r *Runner) linkFacilitiesToFeatures(ctx context.Context) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE facilities f
		SET lat = wf.lat,
			lon = wf.lon,
			geom = wf.geom,
			feature_slug = wf.slug,
			location_source = 'catalog',
			description = CASE WHEN f.description = '' THEN wf.description ELSE f.description END
		FROM water_features wf
		WHERE f.pwsid = ANY(wf.system_pwsids)
		  AND EXISTS (
			SELECT 1 FROM unnest(wf.match_patterns) pat
			WHERE UPPER(f.name) LIKE '%' || UPPER(pat) || '%'
		  )
	`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
