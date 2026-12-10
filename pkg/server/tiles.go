package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// handleVectorTile serves binary Mapbox Vector Tiles (MVT) generated directly inside PostGIS
// via ST_AsMVT / ST_AsMVTGeom / ST_TileEnvelope for high-scale map layers (water_mains,
// service_boundaries, groundwater_basins) with aggressive HTTP caching & gzip compression.
func (s *Server) handleVectorTile(w http.ResponseWriter, r *http.Request) {
	if !s.tileLimiter.allow(clientIP(r)) {
		w.Header().Set("Retry-After", "5")
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		return
	}
	layer := strings.ToLower(strings.TrimSpace(r.PathValue("layer")))
	zStr := r.PathValue("z")
	xStr := r.PathValue("x")
	yRaw := strings.TrimSuffix(r.PathValue("y"), ".mvt")

	z, e1 := strconv.Atoi(zStr)
	x, e2 := strconv.Atoi(xStr)
	y, e3 := strconv.Atoi(yRaw)
	if e1 != nil || e2 != nil || e3 != nil || z < 0 || z > 20 || x < 0 || y < 0 || x >= (1<<z) || y >= (1<<z) {
		http.Error(w, "invalid tile z/x/y", http.StatusBadRequest)
		return
	}

	var query string
	switch layer {
	case "water_mains":
		if z < 11 {
			w.Header().Set("Content-Type", "application/vnd.mapbox-vector-tile")
			w.Header().Set("Cache-Control", s.cacheControl(r, 3600, 0))
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if z < 13 {
			query = `
				WITH bounds AS (SELECT ST_TileEnvelope($1, $2, $3) AS geom3857),
				mvtgeom AS (
					SELECT
						cnn, street_name AS "streetName", from_street AS "fromStreet", to_street AS "toStreet",
						diameter_inches AS "diameterInches", is_feeder AS "isFeeder", material,
						latest_permit AS "latestPermit", latest_date AS "latestDate",
						purpose, permit_count AS "permitCount", source AS "dataSource",
						ST_AsMVTGeom(ST_Transform(wm.geom, 3857), bounds.geom3857, 4096, 64, true) AS geom
					FROM water_mains wm, bounds
					WHERE wm.is_feeder = TRUE
					  AND wm.geom && ST_Transform(bounds.geom3857, 4326)
					LIMIT 3500
				)
				SELECT COALESCE(ST_AsMVT(mvtgeom.*, 'water_mains', 4096, 'geom'), ''::bytea) FROM mvtgeom
			`
		} else {
			query = `
				WITH bounds AS (SELECT ST_TileEnvelope($1, $2, $3) AS geom3857),
				mvtgeom AS (
					SELECT
						cnn, street_name AS "streetName", from_street AS "fromStreet", to_street AS "toStreet",
						diameter_inches AS "diameterInches", is_feeder AS "isFeeder", material,
						latest_permit AS "latestPermit", latest_date AS "latestDate",
						purpose, permit_count AS "permitCount", source AS "dataSource",
						ST_AsMVTGeom(ST_Transform(wm.geom, 3857), bounds.geom3857, 4096, 64, true) AS geom
					FROM water_mains wm, bounds
					WHERE wm.geom && ST_Transform(bounds.geom3857, 4326)
					LIMIT 6000
				)
				SELECT COALESCE(ST_AsMVT(mvtgeom.*, 'water_mains', 4096, 'geom'), ''::bytea) FROM mvtgeom
			`
		}
	case "service_boundaries":
		if z < 5 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		query = `
			WITH bounds AS (SELECT ST_TileEnvelope($1, $2, $3) AS geom3857),
			mvtgeom AS (
				SELECT
					sb.pwsid, sb.water_system_name AS name, sb.county,
					COALESCE(ws.population, 0) AS population,
					ST_AsMVTGeom(ST_Transform(sb.geom, 3857), bounds.geom3857, 4096, 64, true) AS geom
				FROM service_boundaries sb
				LEFT JOIN water_systems ws ON ws.pwsid = sb.pwsid
				CROSS JOIN bounds
				WHERE LOWER(sb.boundary_type) = 'water service area'
				  AND sb.geom && ST_Transform(bounds.geom3857, 4326)
			)
			SELECT COALESCE(ST_AsMVT(mvtgeom.*, 'service_boundaries', 4096, 'geom'), ''::bytea) FROM mvtgeom
		`
	case "groundwater_basins":
		if z < 5 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		query = `
			WITH bounds AS (SELECT ST_TileEnvelope($1, $2, $3) AS geom3857),
			mvtgeom AS (
				SELECT
					basin_subbasin_number AS "basinNumber",
					basin_name AS "basinName",
					subbasin_name AS "subbasinName",
					sgma_priority AS "sgmaPriority",
					critically_overdrafted AS "criticallyOverdrafted",
					is_adjudicated AS "isAdjudicated",
					legal_notes AS "legalNotes",
					ST_AsMVTGeom(ST_Transform(gb.geom, 3857), bounds.geom3857, 4096, 64, true) AS geom
				FROM groundwater_basins gb, bounds
				WHERE gb.geom && ST_Transform(bounds.geom3857, 4326)
			)
			SELECT COALESCE(ST_AsMVT(mvtgeom.*, 'groundwater_basins', 4096, 'geom'), ''::bytea) FROM mvtgeom
		`
	case "public_wells":
		if z < 9 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		query = `
			WITH bounds AS (SELECT ST_TileEnvelope($1, $2, $3) AS geom3857),
			mvtgeom AS (
				SELECT
					well_id AS "wellId",
					pwsid,
					well_name AS name,
					county,
					dwr_basin AS "dwrBasin",
					gsa_name AS "gsaName",
					top_screen_ft AS "topScreenFt",
					bottom_screen_ft AS "bottomScreenFt",
					well_depth_ft AS "wellDepthFt",
					ST_AsMVTGeom(ST_Transform(pw.geom, 3857), bounds.geom3857, 4096, 64, true) AS geom
				FROM public_wells pw, bounds
				WHERE pw.geom && ST_Transform(bounds.geom3857, 4326)
				LIMIT 4000
			)
			SELECT COALESCE(ST_AsMVT(mvtgeom.*, 'public_wells', 4096, 'geom'), ''::bytea) FROM mvtgeom
		`
	case "plss_risk":
		if z < 6 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		query = `
			WITH bounds AS (SELECT ST_TileEnvelope($1, $2, $3) AS geom3857),
			mvtgeom AS (
				SELECT
					mtrs,
					county,
					region_code AS "regionCode",
					domestic_wells AS "domesticWells",
					combined_risk AS "combinedRisk",
					wq_risk AS "wqRisk",
					ws_risk AS "wsRisk",
					ST_AsMVTGeom(ST_Transform(p.geom, 3857), bounds.geom3857, 4096, 64, true) AS geom
				FROM plss_domestic_well_risk p, bounds
				WHERE p.geom && ST_Transform(bounds.geom3857, 4326)
				  AND p.combined_risk IN ('At-risk', 'Potentially At-risk')
				LIMIT 4500
			)
			SELECT COALESCE(ST_AsMVT(mvtgeom.*, 'plss_risk', 4096, 'geom'), ''::bytea) FROM mvtgeom
		`
	case "ssws":
		if z < 5 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		query = `
			WITH bounds AS (SELECT ST_TileEnvelope($1, $2, $3) AS geom3857),
			mvtgeom AS (
				SELECT
					pwsid, name, county, region_code AS "regionCode",
					connections, population, city, address,
					combined_risk AS "combinedRisk", lat, lon,
					ST_AsMVTGeom(ST_Transform(s.geom, 3857), bounds.geom3857, 4096, 64, true) AS geom
				FROM state_small_water_systems s, bounds
				WHERE s.geom && ST_Transform(bounds.geom3857, 4326)
				LIMIT 2000
			)
			SELECT COALESCE(ST_AsMVT(mvtgeom.*, 'ssws', 4096, 'geom'), ''::bytea) FROM mvtgeom
		`
	case "triage_candidates":
		if z < 5 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		query = `
			WITH bounds AS (SELECT ST_TileEnvelope($1, $2, $3) AS geom3857),
			mvtgeom AS (
				SELECT
					candidate_id AS "candidateId",
					name, county, region_code AS "regionCode",
					priority_tier AS "priorityTier",
					composite_score AS "compositeScore",
					triage_bucket AS "triageBucket",
					source_track AS "sourceTrack",
					category, lat, lon,
					ST_AsMVTGeom(ST_Transform(sc.geom, 3857), bounds.geom3857, 4096, 64, true) AS geom
				FROM screening_candidates sc, bounds
				WHERE sc.geom && ST_Transform(bounds.geom3857, 4326)
				LIMIT 2500
			)
			SELECT COALESCE(ST_AsMVT(mvtgeom.*, 'triage_candidates', 4096, 'geom'), ''::bytea) FROM mvtgeom
		`
	case "triage_candidate_points":
		if z < 5 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		query = `
			WITH bounds AS (SELECT ST_TileEnvelope($1, $2, $3) AS geom3857),
			mvtgeom AS (
				SELECT
					candidate_id AS "candidateId",
					name, county, region_code AS "regionCode",
					priority_tier AS "priorityTier",
					composite_score AS "compositeScore",
					triage_bucket AS "triageBucket",
					source_track AS "sourceTrack",
					category, lat, lon,
					ST_AsMVTGeom(ST_Transform(ST_SetSRID(ST_MakePoint(sc.lon, sc.lat), 4326), 3857), bounds.geom3857, 4096, 64, true) AS geom
				FROM screening_candidates sc, bounds
				WHERE ST_SetSRID(ST_MakePoint(sc.lon, sc.lat), 4326) && ST_Transform(bounds.geom3857, 4326)
				LIMIT 2500
			)
			SELECT COALESCE(ST_AsMVT(mvtgeom.*, 'triage_candidate_points', 4096, 'geom'), ''::bytea) FROM mvtgeom
		`
	case "safer_risk_boundaries":
		if z < 5 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		query = `
			WITH bounds AS (SELECT ST_TileEnvelope($1, $2, $3) AS geom3857),
			mvtgeom AS (
				SELECT
					sb.pwsid, sb.water_system_name AS name, sb.county,
					ws.safer_status AS "saferStatus",
					COALESCE(ws.population, 0) AS population,
					ST_AsMVTGeom(ST_Transform(sb.geom, 3857), bounds.geom3857, 4096, 64, true) AS geom
				FROM service_boundaries sb
				JOIN water_systems ws ON ws.pwsid = sb.pwsid
				CROSS JOIN bounds
				WHERE LOWER(ws.safer_status) IN ('failing', 'at-risk')
				  AND sb.geom && ST_Transform(bounds.geom3857, 4326)
			)
			SELECT COALESCE(ST_AsMVT(mvtgeom.*, 'safer_risk_boundaries', 4096, 'geom'), ''::bytea) FROM mvtgeom
		`
	default:
		http.Error(w, "unknown vector tile layer", http.StatusNotFound)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	var tile []byte
	if err := s.pool.QueryRow(ctx, query, z, x, y).Scan(&tile); err != nil {
		http.Error(w, "tile query failed", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/vnd.mapbox-vector-tile")
	w.Header().Set("Cache-Control", s.cacheControl(r, 3600, 86400))
	w.Header().Set("Vary", "Accept-Encoding")
	if len(tile) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if acceptsGzip(r) {
		var buf bytes.Buffer
		gw := gzip.NewWriter(&buf)
		_, _ = gw.Write(tile)
		_ = gw.Close()
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(tile)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(tile)
}

func (s *Server) loadLiveCDECReadings(ctx context.Context) (reservoirs []LiveStationReading, snowpack []LiveStationReading, bySlug map[string]LiveStationReading) {
	reservoirs = []LiveStationReading{}
	snowpack = []LiveStationReading{}
	bySlug = map[string]LiveStationReading{}

	rows, err := s.pool.Query(ctx, `
		SELECT station_id, feature_slug, station_name, kind,
			storage_af, capacity_af, pct_capacity, swe_inches, obs_date
		FROM reservoir_live_levels
		ORDER BY kind, COALESCE(capacity_af, 0) DESC, station_name
	`)
	if err != nil {
		return
	}
	defer rows.Close()

	for rows.Next() {
		var r LiveStationReading
		if rows.Scan(&r.StationID, &r.FeatureSlug, &r.StationName, &r.Kind,
			&r.StorageAF, &r.CapacityAF, &r.PctCapacity, &r.SWEInches, &r.ObsDate) == nil {
			if r.Kind == "snowpack" {
				snowpack = append(snowpack, r)
			} else {
				reservoirs = append(reservoirs, r)
				if r.FeatureSlug != "" {
					bySlug[r.FeatureSlug] = r
				}
			}
		}
	}
	return
}
