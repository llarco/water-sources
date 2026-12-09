package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	ebmudOaklandMainsURL = "https://services.arcgis.com/9tC74aDHuml0x5Yz/arcgis/rest/services/EBMUD_Oakland__FY22_IR_Construction/FeatureServer/0/query"
	sjwcReplacementURL   = "https://services5.arcgis.com/ixApgzWW1LUCWXMY/arcgis/rest/services/SJWC_WaterMainReplacementProjects/FeatureServer/4/query"
	epaWaterPipesURL     = "https://services9.arcgis.com/fwb6kqEYoYAQZwKL/arcgis/rest/services/EastPaloAlto_WaterUtilties/FeatureServer/5/query"
)

func propInt(m map[string]any, keys ...string) int {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case float64:
			return int(t)
		case int:
			return t
		case string:
			if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
				return n
			}
		}
	}
	return 0
}

func expandMaterialCode(code string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "CI":
		return "Cast Iron (CI)"
	case "DI", "DIP", "DICL":
		return "Ductile Iron (DI)"
	case "AC":
		return "Asbestos Cement (AC)"
	case "PVC":
		return "PVC"
	case "ST", "STL", "WS":
		return "Steel"
	case "HDPE":
		return "HDPE"
	case "CU":
		return "Copper"
	case "UNK", "":
		return ""
	default:
		return strings.TrimSpace(code)
	}
}

// ingestBayAreaAgencyMains ingests verified public Bay Area water main datasets from:
// 1. EBMUD Oakland Water Main Construction (`EBMUD_Oakland__FY22_IR_Construction`)
// 2. San Jose Water Main Replacement Corridors (`SJWC_WaterMainReplacementProjects`)
// 3. East Palo Alto / Menlo Park Potable Water Pipes (`EastPaloAlto_WaterUtilties`)
func (r *Runner) ingestBayAreaAgencyMains(ctx context.Context) (int, error) {
	total := 0

	if n, err := r.ingestEBMUDOaklandMains(ctx); err != nil {
		log.Printf("[ingest/bay-mains] WARN EBMUD Oakland failed: %v", err)
	} else {
		total += n
		log.Printf("[ingest/bay-mains] stored %d EBMUD Oakland water mains", n)
	}

	if n, err := r.ingestSJWCReplacementMains(ctx); err != nil {
		log.Printf("[ingest/bay-mains] WARN SJWC replacement projects failed: %v", err)
	} else {
		total += n
		log.Printf("[ingest/bay-mains] stored %d San Jose Water replacement corridors", n)
	}

	if n, err := r.ingestEastPaloAltoPipes(ctx); err != nil {
		log.Printf("[ingest/bay-mains] WARN East Palo Alto pipes failed: %v", err)
	} else {
		total += n
		log.Printf("[ingest/bay-mains] stored %d East Palo Alto / Menlo Park potable water mains", n)
	}

	return total, nil
}

func (r *Runner) queryArcGISGeoJSON(ctx context.Context, baseURL string, params url.Values) (*genericGeoJSON, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "water-sources-ingestor/1.0")
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, baseURL)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var fc genericGeoJSON
	if err := json.Unmarshal(body, &fc); err != nil {
		return nil, err
	}
	return &fc, nil
}

func (r *Runner) ingestEBMUDOaklandMains(ctx context.Context) (int, error) {
	params := url.Values{}
	params.Set("where", "1=1")
	params.Set("outFields", "*")
	params.Set("outSR", "4326")
	params.Set("f", "geojson")

	fc, err := r.queryArcGISGeoJSON(ctx, ebmudOaklandMainsURL, params)
	if err != nil {
		return 0, err
	}

	inserted := 0
	for i, f := range fc.Features {
		if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
			continue
		}
		fid := propInt(f.Properties, "FID", "OBJECTID")
		if fid == 0 {
			fid = i + 1
		}
		street := propStr(f.Properties, "PIPESUPPLI")
		if street == "" {
			street = "EBMUD Oakland Water Main"
		}
		wnum := propStr(f.Properties, "WNUMBER")
		purpose := fmt.Sprintf("EBMUD Oakland Pipeline Replacement Project (%s)", wnum)
		id := fmt.Sprintf("ebmud-oak-%d", fid)

		// Split MultiLineStrings if needed so each LineString part fits cleanly in water_mains.geom
		_, err := r.pool.Exec(ctx, `
			INSERT INTO water_mains (
				cnn, pwsid, street_name, from_street, to_street,
				diameter_inches, is_feeder, material,
				latest_permit, latest_date, purpose, permit_count, source, geom
			)
			SELECT
				$1, 'CA0110005', $2, 'Oakland', '',
				8, TRUE, 'EBMUD Replacement Main',
				$3, '2022', $4, 1, 'EBMUD Oakland Pipeline Construction GIS',
				ST_GeometryN(ST_CollectionExtract(ST_Force2D(ST_SetSRID(ST_GeomFromGeoJSON($5), 4326)), 2), 1)
			WHERE ST_GeometryN(ST_CollectionExtract(ST_Force2D(ST_SetSRID(ST_GeomFromGeoJSON($5), 4326)), 2), 1) IS NOT NULL
			ON CONFLICT (cnn) DO UPDATE SET
				street_name = EXCLUDED.street_name,
				latest_permit = EXCLUDED.latest_permit,
				purpose = EXCLUDED.purpose,
				source = EXCLUDED.source,
				geom = EXCLUDED.geom
		`, id, street, wnum, purpose, string(f.Geometry))
		if err == nil {
			inserted++
		}
	}
	return inserted, nil
}

func (r *Runner) ingestSJWCReplacementMains(ctx context.Context) (int, error) {
	params := url.Values{}
	params.Set("where", "1=1")
	params.Set("outFields", "PROJECT_ID,PROJECT_NUMBER,DESCRIPTION,BUDGET_YEAR,CONSTRUCTION_YEAR,STATUS,TYPE_OF_PROJECT")
	params.Set("outSR", "4326")
	params.Set("f", "geojson")

	fc, err := r.queryArcGISGeoJSON(ctx, sjwcReplacementURL, params)
	if err != nil {
		return 0, err
	}

	inserted := 0
	for i, f := range fc.Features {
		if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
			continue
		}
		pid := propInt(f.Properties, "PROJECT_ID", "OBJECTID")
		if pid == 0 {
			pid = i + 1
		}
		pnum := propStr(f.Properties, "PROJECT_NUMBER")
		desc := propStr(f.Properties, "DESCRIPTION")
		status := propStr(f.Properties, "STATUS")
		year := propInt(f.Properties, "CONSTRUCTION_YEAR", "BUDGET_YEAR")
		yearStr := ""
		if year > 0 {
			yearStr = fmt.Sprintf("%d", year)
		}
		diam, mat, isFeeder := extractPipeDetails(desc)
		if mat == "" && strings.Contains(strings.ToUpper(desc), "DICL") {
			mat = "Ductile Iron Cement-Lined (DICL)"
		}
		if diam >= 12 {
			isFeeder = true
		}
		name := fmt.Sprintf("SJW Pipeline Project #%s", pnum)
		if pnum == "" {
			name = fmt.Sprintf("SJW Pipeline Project #%d", pid)
		}
		purpose := desc
		if status != "" {
			purpose = fmt.Sprintf("[%s] %s", status, desc)
		}
		id := fmt.Sprintf("sjw-%d", pid)

		// SJWC corridors are narrow street-width polygons; extract their simplified exterior boundary line
		// so they render crisply along the exact street corridor.
		_, err := r.pool.Exec(ctx, `
			WITH g AS (
				SELECT ST_MakeValid(ST_Force2D(ST_SetSRID(ST_GeomFromGeoJSON($9), 4326))) AS poly
			),
			line AS (
				SELECT ST_GeometryN(ST_CollectionExtract(ST_Boundary(poly), 2), 1) AS geom
				FROM g
			)
			INSERT INTO water_mains (
				cnn, pwsid, street_name, from_street, to_street,
				diameter_inches, is_feeder, material,
				latest_permit, latest_date, purpose, permit_count, source, geom
			)
			SELECT
				$1, 'CA4310011', $2, 'San Jose Water', '',
				$3, $4, $5,
				$6, $7, $8, 1, 'San Jose Water Main Replacement Projects GIS (SJWC)',
				ST_SimplifyPreserveTopology(line.geom, 0.00003)
			FROM line
			WHERE line.geom IS NOT NULL AND NOT ST_IsEmpty(line.geom)
			ON CONFLICT (cnn) DO UPDATE SET
				street_name = EXCLUDED.street_name,
				diameter_inches = EXCLUDED.diameter_inches,
				is_feeder = EXCLUDED.is_feeder,
				material = EXCLUDED.material,
				latest_permit = EXCLUDED.latest_permit,
				latest_date = EXCLUDED.latest_date,
				purpose = EXCLUDED.purpose,
				source = EXCLUDED.source,
				geom = EXCLUDED.geom
		`, id, name, diam, isFeeder, mat, pnum, yearStr, purpose, string(f.Geometry))
		if err == nil {
			inserted++
		}
	}
	return inserted, nil
}

func (r *Runner) ingestEastPaloAltoPipes(ctx context.Context) (int, error) {
	// Fetch active street distribution & transmission mains (diameter >= 6" and length >= 25 ft
	// so we skip tiny 5-foot house/hydrant lateral stubs).
	const pageSize = 1000
	offset := 0
	inserted := 0

	for {
		params := url.Values{}
		params.Set("where", "nominal_di >= 6 AND length >= 25 AND operationa = 'Active'")
		params.Set("outFields", "OBJECTID,id,owner,location,use_,nominal_di,material,length")
		params.Set("outSR", "4326")
		params.Set("resultOffset", fmt.Sprintf("%d", offset))
		params.Set("resultRecordCount", fmt.Sprintf("%d", pageSize))
		params.Set("f", "geojson")

		fc, err := r.queryArcGISGeoJSON(ctx, epaWaterPipesURL, params)
		if err != nil {
			return inserted, err
		}
		if len(fc.Features) == 0 {
			break
		}

		for _, f := range fc.Features {
			if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
				continue
			}
			oid := propInt(f.Properties, "OBJECTID")
			if oid == 0 {
				continue
			}
			street := propStr(f.Properties, "location")
			owner := propStr(f.Properties, "owner")
			if street == "" {
				street = owner + " Water Main"
			}
			diam := propInt(f.Properties, "nominal_di")
			mat := expandMaterialCode(propStr(f.Properties, "material"))
			useType := propStr(f.Properties, "use_")
			assetID := propStr(f.Properties, "id")
			isFeeder := diam >= 12
			purpose := fmt.Sprintf("Potable water main (%s, owner: %s)", useType, owner)
			id := fmt.Sprintf("epa-%d", oid)

			_, err := r.pool.Exec(ctx, `
				INSERT INTO water_mains (
					cnn, pwsid, street_name, from_street, to_street,
					diameter_inches, is_feeder, material,
					latest_permit, latest_date, purpose, permit_count, source, geom
				)
				SELECT
					$1, 'CA4110024', $2, $3, '',
					$4, $5, $6,
					$7, '', $8, 1, 'East Palo Alto / Menlo Park Public Water Utilities GIS',
					ST_GeometryN(ST_CollectionExtract(ST_Force2D(ST_SetSRID(ST_GeomFromGeoJSON($9), 4326)), 2), 1)
				WHERE ST_GeometryN(ST_CollectionExtract(ST_Force2D(ST_SetSRID(ST_GeomFromGeoJSON($9), 4326)), 2), 1) IS NOT NULL
				ON CONFLICT (cnn) DO UPDATE SET
					street_name = EXCLUDED.street_name,
					diameter_inches = EXCLUDED.diameter_inches,
					is_feeder = EXCLUDED.is_feeder,
					material = EXCLUDED.material,
					purpose = EXCLUDED.purpose,
					source = EXCLUDED.source,
					geom = EXCLUDED.geom
			`, id, street, owner, diam, isFeeder, mat, assetID, purpose, string(f.Geometry))
			if err == nil {
				inserted++
			}
		}

		if len(fc.Features) < pageSize {
			break
		}
		offset += pageSize
	}

	return inserted, nil
}
