package db

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Config holds PostgreSQL connection parameters.
type Config struct {
	Host     string
	Port     string
	User     string
	Password string
	Database string
	SSLMode  string
}

var validDBName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// ConfigFromEnv builds a Config from environment variables synced into the pod.
func ConfigFromEnv() Config {
	host := envOr("POSTGRES_HOST", "localhost")
	password := strings.TrimSpace(os.Getenv("POSTGRES_PASSWORD"))
	if password == "" && (host == "localhost" || host == "127.0.0.1") {
		password = "postgres"
	}
	return Config{
		Host:     host,
		Port:     envOr("POSTGRES_PORT", "5432"),
		User:     envOr("POSTGRES_USER", "postgres"),
		Password: password,
		Database: envOr("POSTGRES_DB", "water_sources"),
		SSLMode:  envOr("POSTGRES_SSLMODE", "prefer"),
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// ConnString returns a libpq/pgx URL for the specified database name.
func (c Config) ConnString(dbName string) string {
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.User, c.Password),
		Host:   fmt.Sprintf("%s:%s", c.Host, c.Port),
		Path:   "/" + dbName,
	}
	q := u.Query()
	if c.SSLMode != "" {
		q.Set("sslmode", c.SSLMode)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// EnsureDatabaseAndMigrate connects to the shared Postgres instance's default
// `postgres` maintenance database, creates the application database if needed,
// enables PostGIS, runs idempotent schema migrations, and returns a live pool.
func EnsureDatabaseAndMigrate(ctx context.Context, cfg Config) (*pgxpool.Pool, error) {
	if !validDBName.MatchString(cfg.Database) {
		return nil, fmt.Errorf("invalid database name %q", cfg.Database)
	}

	// Retry initial connection briefly so pod startup survives Postgres boot.
	var adminConn *pgx.Conn
	var err error
	for attempt := 1; attempt <= 20; attempt++ {
		adminConn, err = pgx.Connect(ctx, cfg.ConnString("postgres"))
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		time.Sleep(time.Duration(min(attempt, 5)) * time.Second)
	}
	if err != nil {
		return nil, fmt.Errorf("connect to postgres maintenance db: %w", err)
	}

	var exists bool
	if err := adminConn.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)", cfg.Database).Scan(&exists); err != nil {
		_ = adminConn.Close(ctx)
		return nil, fmt.Errorf("check database existence: %w", err)
	}
	if !exists {
		if _, err := adminConn.Exec(ctx, fmt.Sprintf(`CREATE DATABASE "%s"`, cfg.Database)); err != nil {
			_ = adminConn.Close(ctx)
			return nil, fmt.Errorf("create database %q: %w", cfg.Database, err)
		}
	}
	_ = adminConn.Close(ctx)

	poolCfg, err := pgxpool.ParseConfig(cfg.ConnString(cfg.Database))
	if err != nil {
		return nil, fmt.Errorf("parse pool config: %w", err)
	}
	poolCfg.MaxConns = 12
	poolCfg.MinConns = 1
	poolCfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database %q: %w", cfg.Database, err)
	}

	if err := Migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate schema: %w", err)
	}
	return pool, nil
}

// Migrate applies idempotent DDL statements for the PostGIS schema.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	for i, stmt := range schemaStatements {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("schema statement #%d failed: %w", i+1, err)
		}
	}
	return nil
}

var schemaStatements = []string{
	`CREATE EXTENSION IF NOT EXISTS postgis`,

	`CREATE TABLE IF NOT EXISTS water_systems (
		pwsid TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		county TEXT DEFAULT '',
		city TEXT DEFAULT '',
		regulating_agency TEXT DEFAULT '',
		federal_type TEXT DEFAULT '',
		state_type TEXT DEFAULT '',
		activity_status TEXT DEFAULT 'A',
		owner_type TEXT DEFAULT '',
		primary_source_code TEXT DEFAULT '',
		primary_source_name TEXT DEFAULT '',
		is_wholesaler BOOLEAN DEFAULT FALSE,
		population INTEGER DEFAULT 0,
		service_connections INTEGER DEFAULT 0,
		treatment_plant_class TEXT DEFAULT '',
		distribution_system_class TEXT DEFAULT '',
		sanitary_survey_date TEXT DEFAULT '',
		tinwsys_is_number TEXT DEFAULT '',
		safer_status TEXT DEFAULT '',
		address TEXT DEFAULT '',
		phone TEXT DEFAULT '',
		email TEXT DEFAULT '',
		ccr_url TEXT DEFAULT '',
		website_url TEXT DEFAULT '',
		ear_url TEXT DEFAULT '',
		dww_url TEXT DEFAULT '',
		summary TEXT DEFAULT '',
		updated_at TIMESTAMPTZ DEFAULT NOW()
	)`,

	`CREATE INDEX IF NOT EXISTS idx_water_systems_county ON water_systems (UPPER(county))`,

	`CREATE TABLE IF NOT EXISTS service_boundaries (
		id BIGSERIAL PRIMARY KEY,
		pwsid TEXT NOT NULL,
		water_system_name TEXT DEFAULT '',
		boundary_type TEXT DEFAULT '',
		verified_status TEXT DEFAULT '',
		county TEXT DEFAULT '',
		area_sq_m DOUBLE PRECISION DEFAULT 0,
		geom geometry(MultiPolygon, 4326) NOT NULL
	)`,

	`CREATE INDEX IF NOT EXISTS idx_service_boundaries_geom ON service_boundaries USING GIST (geom)`,
	`CREATE INDEX IF NOT EXISTS idx_service_boundaries_pwsid ON service_boundaries (pwsid)`,

	`CREATE TABLE IF NOT EXISTS facilities (
		pwsid TEXT NOT NULL,
		facility_id TEXT NOT NULL,
		state_facility_id TEXT DEFAULT '',
		name TEXT NOT NULL,
		facility_type_code TEXT NOT NULL,
		facility_type_name TEXT DEFAULT '',
		activity_code TEXT DEFAULT 'A',
		water_type_code TEXT DEFAULT '',
		availability_code TEXT DEFAULT '',
		is_source BOOLEAN DEFAULT FALSE,
		is_source_treated BOOLEAN DEFAULT FALSE,
		seller_pwsid TEXT DEFAULT '',
		seller_pws_name TEXT DEFAULT '',
		seller_treatment_code TEXT DEFAULT '',
		lat DOUBLE PRECISION,
		lon DOUBLE PRECISION,
		location_source TEXT DEFAULT '',
		description TEXT DEFAULT '',
		feature_slug TEXT DEFAULT '',
		geom geometry(Point, 4326),
		PRIMARY KEY (pwsid, facility_id)
	)`,

	`CREATE INDEX IF NOT EXISTS idx_facilities_pwsid ON facilities (pwsid)`,
	`CREATE INDEX IF NOT EXISTS idx_facilities_seller ON facilities (seller_pwsid)`,
	`CREATE INDEX IF NOT EXISTS idx_facilities_geom ON facilities USING GIST (geom)`,

	`CREATE TABLE IF NOT EXISTS treatments (
		pwsid TEXT NOT NULL,
		facility_id TEXT NOT NULL,
		treatment_id TEXT NOT NULL,
		process_code TEXT DEFAULT '',
		objective_code TEXT DEFAULT '',
		objective_name TEXT DEFAULT '',
		description TEXT DEFAULT '',
		PRIMARY KEY (pwsid, facility_id, treatment_id)
	)`,

	`CREATE INDEX IF NOT EXISTS idx_treatments_pwsid ON treatments (pwsid)`,

	`CREATE TABLE IF NOT EXISTS wholesale_links (
		buyer_pwsid TEXT NOT NULL,
		seller_pwsid TEXT NOT NULL,
		connection_name TEXT NOT NULL DEFAULT '',
		water_type_code TEXT DEFAULT '',
		availability_code TEXT DEFAULT 'P',
		share_percent DOUBLE PRECISION,
		notes TEXT DEFAULT '',
		source TEXT DEFAULT 'SDWIS',
		PRIMARY KEY (buyer_pwsid, seller_pwsid, connection_name)
	)`,

	`CREATE INDEX IF NOT EXISTS idx_wholesale_buyer ON wholesale_links (buyer_pwsid)`,
	`CREATE INDEX IF NOT EXISTS idx_wholesale_seller ON wholesale_links (seller_pwsid)`,

	`CREATE TABLE IF NOT EXISTS water_production (
		pwsid TEXT NOT NULL,
		year INTEGER NOT NULL,
		type_code TEXT NOT NULL,
		type_name TEXT DEFAULT '',
		quantity_af DOUBLE PRECISION DEFAULT 0,
		quantity_gallons DOUBLE PRECISION DEFAULT 0,
		share_percent DOUBLE PRECISION DEFAULT 0,
		PRIMARY KEY (pwsid, year, type_code)
	)`,

	`CREATE INDEX IF NOT EXISTS idx_water_production_pwsid ON water_production (pwsid)`,

	`CREATE TABLE IF NOT EXISTS violations (
		pwsid TEXT NOT NULL,
		violation_id TEXT NOT NULL,
		contaminant_code TEXT DEFAULT '',
		contaminant_name TEXT DEFAULT '',
		category_code TEXT DEFAULT '',
		is_health_based BOOLEAN DEFAULT FALSE,
		status TEXT DEFAULT '',
		begin_date TEXT DEFAULT '',
		end_date TEXT DEFAULT '',
		rule_name TEXT DEFAULT '',
		PRIMARY KEY (pwsid, violation_id)
	)`,

	`CREATE INDEX IF NOT EXISTS idx_violations_pwsid ON violations (pwsid)`,

	`CREATE TABLE IF NOT EXISTS aqueducts (
		slug TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		operator TEXT DEFAULT '',
		system_pwsids TEXT[] DEFAULT '{}',
		length_miles DOUBLE PRECISION DEFAULT 0,
		source_name TEXT DEFAULT '',
		destination_name TEXT DEFAULT '',
		color TEXT DEFAULT '#38bdf8',
		description TEXT DEFAULT '',
		data_source TEXT DEFAULT '',
		accuracy TEXT DEFAULT 'approximate',
		geom geometry(MultiLineString, 4326) NOT NULL
	)`,

	`ALTER TABLE aqueducts ADD COLUMN IF NOT EXISTS accuracy TEXT DEFAULT 'approximate'`,

	`CREATE INDEX IF NOT EXISTS idx_aqueducts_geom ON aqueducts USING GIST (geom)`,

	`CREATE TABLE IF NOT EXISTS water_mains (
		cnn TEXT PRIMARY KEY,
		pwsid TEXT DEFAULT 'CA3810011',
		street_name TEXT DEFAULT '',
		from_street TEXT DEFAULT '',
		to_street TEXT DEFAULT '',
		diameter_inches INTEGER DEFAULT 0,
		is_feeder BOOLEAN DEFAULT FALSE,
		material TEXT DEFAULT '',
		latest_permit TEXT DEFAULT '',
		latest_date TEXT DEFAULT '',
		purpose TEXT DEFAULT '',
		permit_count INTEGER DEFAULT 1,
		source TEXT DEFAULT 'DataSF Street-Use Permits + SF Street Centerlines',
		geom geometry(LineString, 4326) NOT NULL
	)`,

	`CREATE INDEX IF NOT EXISTS idx_water_mains_geom ON water_mains USING GIST (geom)`,
	`CREATE INDEX IF NOT EXISTS idx_water_mains_feeder ON water_mains (is_feeder)`,

	`CREATE TABLE IF NOT EXISTS water_features (
		slug TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		feature_type TEXT NOT NULL,
		system_pwsids TEXT[] DEFAULT '{}',
		match_patterns TEXT[] DEFAULT '{}',
		county TEXT DEFAULT '',
		watershed TEXT DEFAULT '',
		capacity_af DOUBLE PRECISION DEFAULT 0,
		capacity_mgd DOUBLE PRECISION DEFAULT 0,
		elevation_ft DOUBLE PRECISION DEFAULT 0,
		lat DOUBLE PRECISION NOT NULL,
		lon DOUBLE PRECISION NOT NULL,
		description TEXT DEFAULT '',
		source_url TEXT DEFAULT '',
		geom geometry(Point, 4326) NOT NULL
	)`,

	`CREATE INDEX IF NOT EXISTS idx_water_features_geom ON water_features USING GIST (geom)`,

	`CREATE TABLE IF NOT EXISTS environmental_sites (
		site_key TEXT PRIMARY KEY,
		source TEXT NOT NULL,
		category TEXT NOT NULL,
		external_id TEXT DEFAULT '',
		name TEXT NOT NULL,
		agency TEXT DEFAULT '',
		county TEXT DEFAULT '',
		city TEXT DEFAULT '',
		status TEXT DEFAULT '',
		is_active BOOLEAN DEFAULT TRUE,
		is_federal BOOLEAN DEFAULT FALSE,
		affected_media TEXT DEFAULT '',
		contaminants TEXT DEFAULT '',
		pfas_presence TEXT DEFAULT '',
		pfoa_max_ppt DOUBLE PRECISION,
		pfos_max_ppt DOUBLE PRECISION,
		report_url TEXT DEFAULT '',
		description TEXT DEFAULT '',
		geom geometry(Geometry, 4326) NOT NULL,
		centroid geometry(Point, 4326) NOT NULL
	)`,

	`CREATE INDEX IF NOT EXISTS idx_env_sites_geom ON environmental_sites USING GIST (geom)`,
	`CREATE INDEX IF NOT EXISTS idx_env_sites_centroid ON environmental_sites USING GIST (centroid)`,
	`CREATE INDEX IF NOT EXISTS idx_env_sites_category ON environmental_sites (category)`,

	`CREATE TABLE IF NOT EXISTS pfas_detections (
		detection_key TEXT PRIMARY KEY,
		source TEXT NOT NULL,
		pwsid TEXT DEFAULT '',
		pws_name TEXT DEFAULT '',
		facility_name TEXT DEFAULT '',
		sample_point_name TEXT DEFAULT '',
		water_type TEXT DEFAULT '',
		contaminant TEXT DEFAULT '',
		result_ng_l DOUBLE PRECISION,
		mrl_ng_l DOUBLE PRECISION,
		above_hbsl BOOLEAN DEFAULT FALSE,
		collection_date TEXT DEFAULT '',
		ucmr_cycle TEXT DEFAULT '',
		geom geometry(Point, 4326)
	)`,

	`CREATE INDEX IF NOT EXISTS idx_pfas_pwsid ON pfas_detections (pwsid)`,
	`CREATE INDEX IF NOT EXISTS idx_pfas_geom ON pfas_detections USING GIST (geom)`,

	`CREATE TABLE IF NOT EXISTS ingest_runs (
		id BIGSERIAL PRIMARY KEY,
		started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		finished_at TIMESTAMPTZ,
		status TEXT NOT NULL,
		counties TEXT DEFAULT '',
		systems_count INTEGER DEFAULT 0,
		boundaries_count INTEGER DEFAULT 0,
		facilities_count INTEGER DEFAULT 0,
		aqueducts_count INTEGER DEFAULT 0,
		error_text TEXT DEFAULT ''
	)`,

	// Rich SWRCB SAFER 2026 Risk Assessment columns on water_systems
	`ALTER TABLE water_systems ADD COLUMN IF NOT EXISTS water_quality_risk TEXT DEFAULT ''`,
	`ALTER TABLE water_systems ADD COLUMN IF NOT EXISTS affordability_risk TEXT DEFAULT ''`,
	`ALTER TABLE water_systems ADD COLUMN IF NOT EXISTS accessibility_risk TEXT DEFAULT ''`,
	`ALTER TABLE water_systems ADD COLUMN IF NOT EXISTS tmf_risk TEXT DEFAULT ''`,
	`ALTER TABLE water_systems ADD COLUMN IF NOT EXISTS drought_risk TEXT DEFAULT ''`,
	`ALTER TABLE water_systems ADD COLUMN IF NOT EXISTS overdrafted_basin_risk TEXT DEFAULT ''`,
	`ALTER TABLE water_systems ADD COLUMN IF NOT EXISTS economic_status TEXT DEFAULT ''`,
	`ALTER TABLE water_systems ADD COLUMN IF NOT EXISTS calenviroscreen_score DOUBLE PRECISION`,
	`ALTER TABLE water_systems ADD COLUMN IF NOT EXISTS primary_mcl_violation TEXT DEFAULT ''`,
	`ALTER TABLE water_systems ADD COLUMN IF NOT EXISTS cec_risk TEXT DEFAULT ''`,

	// Persistent Postgres geocode cache (protects upstream Photon/Census/Nominatim across restarts)
	`CREATE TABLE IF NOT EXISTS geocode_cache (
		cache_key TEXT PRIMARY KEY,
		matched_address TEXT NOT NULL,
		lat DOUBLE PRECISION NOT NULL,
		lon DOUBLE PRECISION NOT NULL,
		source TEXT NOT NULL,
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,

	// Measured tap water quality lab samples (EPA SDWIS LCR Lead/Copper + CCR regulated analytes vs CA MCL & OEHHA PHG)
	`CREATE TABLE IF NOT EXISTS water_quality_samples (
		sample_key TEXT PRIMARY KEY,
		pwsid TEXT NOT NULL,
		analyte_code TEXT NOT NULL,
		analyte_name TEXT NOT NULL,
		result_value DOUBLE PRECISION,
		result_text TEXT DEFAULT '',
		unit TEXT DEFAULT '',
		mcl_value DOUBLE PRECISION,
		phg_value DOUBLE PRECISION,
		exceeds_mcl BOOLEAN DEFAULT FALSE,
		exceeds_phg BOOLEAN DEFAULT FALSE,
		sample_date TEXT DEFAULT '',
		source TEXT DEFAULT ''
	)`,

	`CREATE INDEX IF NOT EXISTS idx_water_quality_samples_pwsid ON water_quality_samples (pwsid)`,

	// Live CA DWR CDEC daily reservoir storage & Sierra snowpack SWE
	`CREATE TABLE IF NOT EXISTS reservoir_live_levels (
		station_id TEXT PRIMARY KEY,
		feature_slug TEXT DEFAULT '',
		station_name TEXT NOT NULL,
		kind TEXT NOT NULL,
		storage_af DOUBLE PRECISION,
		capacity_af DOUBLE PRECISION,
		pct_capacity DOUBLE PRECISION,
		swe_inches DOUBLE PRECISION,
		obs_date TEXT DEFAULT '',
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,

	`CREATE INDEX IF NOT EXISTS idx_reservoir_live_slug ON reservoir_live_levels (feature_slug)`,

	// CA DWR Bulletin 118 / SGMA Groundwater Basins
	`CREATE TABLE IF NOT EXISTS groundwater_basins (
		basin_subbasin_number TEXT PRIMARY KEY,
		basin_name TEXT NOT NULL,
		subbasin_name TEXT DEFAULT '',
		region_office TEXT DEFAULT '',
		sgma_priority TEXT DEFAULT '',
		critically_overdrafted BOOLEAN DEFAULT FALSE,
		is_adjudicated BOOLEAN DEFAULT FALSE,
		legal_notes TEXT DEFAULT '',
		geom geometry(MultiPolygon, 4326) NOT NULL
	)`,

	`CREATE INDEX IF NOT EXISTS idx_groundwater_basins_geom ON groundwater_basins USING GIST (geom)`,

	// Water Rights (eWRIMS), Landmark Court Orders, SWRCB CDOs, FERC Relicensing, Superfund RODs & Academic Studies
	`CREATE TABLE IF NOT EXISTS legal_water_records (
		record_key TEXT PRIMARY KEY,
		category TEXT NOT NULL,
		title TEXT NOT NULL,
		authority TEXT NOT NULL,
		year TEXT DEFAULT '',
		citation TEXT DEFAULT '',
		summary TEXT NOT NULL,
		url TEXT DEFAULT '',
		system_pwsids TEXT[] DEFAULT '{}',
		region_codes TEXT[] DEFAULT '{}',
		priority_date TEXT DEFAULT '',
		face_value_af DOUBLE PRECISION DEFAULT 0
	)`,

	`CREATE INDEX IF NOT EXISTS idx_legal_records_pwsids ON legal_water_records USING GIN (system_pwsids)`,
	`CREATE INDEX IF NOT EXISTS idx_legal_records_regions ON legal_water_records USING GIN (region_codes)`,

	// Public drinking-water supply wells from CA SWRCB GAMA / DDW (fuzzed public coordinates + aquifer screen depths)
	`CREATE TABLE IF NOT EXISTS public_wells (
		well_id TEXT PRIMARY KEY,
		pwsid TEXT NOT NULL,
		state_facility_id TEXT DEFAULT '',
		well_name TEXT DEFAULT '',
		county TEXT DEFAULT '',
		dwr_basin TEXT DEFAULT '',
		gsa_name TEXT DEFAULT '',
		well_depth_ft DOUBLE PRECISION,
		top_screen_ft DOUBLE PRECISION,
		bottom_screen_ft DOUBLE PRECISION,
		lat DOUBLE PRECISION NOT NULL,
		lon DOUBLE PRECISION NOT NULL,
		geom geometry(Point, 4326) NOT NULL
	)`,

	`CREATE INDEX IF NOT EXISTS idx_public_wells_pwsid ON public_wells (pwsid)`,
	`CREATE INDEX IF NOT EXISTS idx_public_wells_geom ON public_wells USING GIST (geom)`,

	// Census TIGERweb county boundaries for spatial-intersect SABL & per-county regulatory screening
	`CREATE TABLE IF NOT EXISTS county_boundaries (
		fips TEXT PRIMARY KEY,
		county TEXT NOT NULL,
		region_code TEXT DEFAULT '',
		geom geometry(MultiPolygon, 4326) NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_county_boundaries_geom ON county_boundaries USING GIST (geom)`,

	// SWRCB SAFER Water System Outreach Tool (Layer 24) — distinguishes SABL polygons vs point-only SDWIS systems
	`CREATE TABLE IF NOT EXISTS safer_outreach_geometries (
		pwsid TEXT PRIMARY KEY,
		name TEXT NOT NULL DEFAULT '',
		county TEXT DEFAULT '',
		safer_status TEXT DEFAULT '',
		geometry_source TEXT DEFAULT '',
		primary_source TEXT DEFAULT '',
		federal_type TEXT DEFAULT '',
		population INTEGER DEFAULT 0,
		connections INTEGER DEFAULT 0,
		lat DOUBLE PRECISION,
		lon DOUBLE PRECISION,
		geom geometry(Geometry, 4326)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_safer_outreach_geom ON safer_outreach_geometries USING GIST (geom)`,
	`CREATE INDEX IF NOT EXISTS idx_safer_outreach_county ON safer_outreach_geometries (UPPER(county))`,

	// SWRCB State Small Water Systems (SSWS — HSC § 116275(n), 5–14 connections, County LPA regulated)
	`CREATE TABLE IF NOT EXISTS state_small_water_systems (
		pwsid TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		county TEXT DEFAULT '',
		region_code TEXT DEFAULT '',
		connections INTEGER DEFAULT 0,
		population INTEGER DEFAULT 0,
		owner_type TEXT DEFAULT '',
		address TEXT DEFAULT '',
		city TEXT DEFAULT '',
		combined_risk TEXT DEFAULT '',
		wq_risk TEXT DEFAULT '',
		ws_risk TEXT DEFAULT '',
		se_risk TEXT DEFAULT '',
		lat DOUBLE PRECISION NOT NULL,
		lon DOUBLE PRECISION NOT NULL,
		geom geometry(Point, 4326) NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_ssws_geom ON state_small_water_systems USING GIST (geom)`,
	`CREATE INDEX IF NOT EXISTS idx_ssws_county ON state_small_water_systems (UPPER(county))`,

	// SWRCB PLSS Domestic Well Groundwater Quality & Water Shortage Risk Sections (1-sq-mi grid)
	`CREATE TABLE IF NOT EXISTS plss_domestic_well_risk (
		mtrs TEXT PRIMARY KEY,
		county TEXT DEFAULT '',
		region_code TEXT DEFAULT '',
		domestic_wells INTEGER DEFAULT 0,
		combined_risk TEXT DEFAULT '',
		wq_risk TEXT DEFAULT '',
		ws_risk TEXT DEFAULT '',
		se_risk TEXT DEFAULT '',
		geom geometry(MultiPolygon, 4326) NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_plss_risk_geom ON plss_domestic_well_risk USING GIST (geom)`,
	`CREATE INDEX IF NOT EXISTS idx_plss_risk_county ON plss_domestic_well_risk (UPPER(county))`,

	// Regulatory Screening Candidates — Potential Unregistered Water Systems (HSC § 116275) & SABL Boundary Gap Checks
	`CREATE TABLE IF NOT EXISTS screening_candidates (
		candidate_id TEXT PRIMARY KEY,
		rank INTEGER DEFAULT 0,
		county TEXT NOT NULL,
		region_code TEXT NOT NULL DEFAULT '',
		source_track TEXT NOT NULL,
		triage_bucket TEXT NOT NULL,
		name TEXT NOT NULL,
		place TEXT DEFAULT '',
		category TEXT NOT NULL,
		statute TEXT NOT NULL,
		vector_score INTEGER DEFAULT 0,
		cv_score INTEGER DEFAULT 0,
		composite_score INTEGER DEFAULT 0,
		priority_tier TEXT NOT NULL DEFAULT 'Low',
		pop_2020 INTEGER DEFAULT 0,
		hu_2020 INTEGER DEFAULT 0,
		density_hu_acre DOUBLE PRECISION DEFAULT 0,
		land_acres DOUBLE PRECISION DEFAULT 0,
		parcel_count INTEGER DEFAULT 0,
		total_bldg_sqft INTEGER DEFAULT 0,
		use_descriptions TEXT[] DEFAULT '{}',
		sample_addresses TEXT[] DEFAULT '{}',
		apns TEXT[] DEFAULT '{}',
		assr_url TEXT DEFAULT '',
		nearest_pws_km DOUBLE PRECISION DEFAULT 0,
		nearest_pws_name TEXT DEFAULT '',
		nearest_pws_id TEXT DEFAULT '',
		plss_risk_json JSONB DEFAULT '{}'::jsonb,
		reasons TEXT[] DEFAULT '{}',
		naip_cv_json JSONB,
		naip_jpeg BYTEA,
		lat DOUBLE PRECISION NOT NULL,
		lon DOUBLE PRECISION NOT NULL,
		geom geometry(Geometry, 4326) NOT NULL,
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	`CREATE INDEX IF NOT EXISTS idx_screening_candidates_geom ON screening_candidates USING GIST (geom)`,
	`CREATE INDEX IF NOT EXISTS idx_screening_candidates_county ON screening_candidates (UPPER(county))`,
	`CREATE INDEX IF NOT EXISTS idx_screening_candidates_region ON screening_candidates (region_code)`,
	`CREATE INDEX IF NOT EXISTS idx_screening_candidates_score ON screening_candidates (composite_score DESC)`,

	// Application settings (e.g. persistent HMAC signing key for guest access sessions)
	`CREATE TABLE IF NOT EXISTS app_settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL,
		updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,

	// Public host access codes managed internally via private LAN interface
	`CREATE TABLE IF NOT EXISTS access_codes (
		id SERIAL PRIMARY KEY,
		label TEXT NOT NULL DEFAULT '',
		code_hash TEXT NOT NULL UNIQUE,
		code_preview TEXT NOT NULL DEFAULT '',
		enabled BOOLEAN NOT NULL DEFAULT TRUE,
		expires_at TIMESTAMPTZ,
		use_count INTEGER NOT NULL DEFAULT 0,
		last_used_at TIMESTAMPTZ,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	`CREATE INDEX IF NOT EXISTS idx_access_codes_hash ON access_codes (code_hash)`,

	// Security & access audit log (logins, failed/blocked attempts, admin changes, lookups, SSO visits)
	`CREATE TABLE IF NOT EXISTS access_audit_events (
		id BIGSERIAL PRIMARY KEY,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		event_type TEXT NOT NULL,
		severity TEXT NOT NULL DEFAULT 'info',
		host TEXT NOT NULL DEFAULT '',
		actor TEXT NOT NULL DEFAULT '',
		code_preview TEXT NOT NULL DEFAULT '',
		client_ip TEXT NOT NULL DEFAULT '',
		country TEXT NOT NULL DEFAULT '',
		user_agent TEXT NOT NULL DEFAULT '',
		path TEXT NOT NULL DEFAULT '',
		detail TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE INDEX IF NOT EXISTS idx_access_audit_created ON access_audit_events (created_at DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_access_audit_type ON access_audit_events (event_type)`,
}
