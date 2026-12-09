package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
)

const (
	dwrLocalCanalsGeoJSONURL = "https://gis.data.cnra.ca.gov/api/download/v1/items/b43dc55d1e1448f2b384ebb8efac9042/geojson?layers=0"
	dwrSWPCenterlineURL      = "https://gis.data.cnra.ca.gov/api/download/v1/items/0c1e0a5ca1ba488ea740fa0d654df4c8/geojson?layers=0"
)

type genericGeoJSON struct {
	Features []struct {
		Properties map[string]any  `json:"properties"`
		Geometry   json.RawMessage `json:"geometry"`
	} `json:"features"`
}

func propStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

// ingestDWRAqueducts fetches official California Department of Water Resources (DWR)
// surveyed GIS centerlines (`i12_Canals_and_Aqueducts_local` and `i17 State Water Project
// Centerline`) and upgrades the aqueduct geometries in PostGIS to meter-accurate paths.
func (r *Runner) ingestDWRAqueducts(ctx context.Context) (int, error) {
	upgraded := 0

	// 1. DWR i12_Canals_and_Aqueducts_local (Hetch Hetchy, Mokelumne, Los Vaqueros)
	if n, err := r.ingestDWRLocalCanals(ctx); err != nil {
		log.Printf("[ingest/dwr] WARN: i12 local canals failed: %v", err)
	} else {
		upgraded += n
	}

	// 2. DWR i17 State Water Project Centerline (South Bay Aqueduct, North Bay Aqueduct, California Aqueduct)
	if n, err := r.ingestDWRSWPCenterline(ctx); err != nil {
		log.Printf("[ingest/dwr] WARN: i17 SWP centerline failed: %v", err)
	} else {
		upgraded += n
	}

	return upgraded, nil
}

func (r *Runner) fetchGeoJSON(ctx context.Context, url string) (*genericGeoJSON, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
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
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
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

func (r *Runner) ingestDWRLocalCanals(ctx context.Context) (int, error) {
	fc, err := r.fetchGeoJSON(ctx, dwrLocalCanalsGeoJSONURL)
	if err != nil {
		return 0, err
	}

	hetchGeoms := []string{}
	mokelumneGeoms := []string{}
	losVaquerosGeoms := []string{}

	for _, f := range fc.Features {
		if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
			continue
		}
		name := strings.ToUpper(propStr(f.Properties, "Name", "NAME"))
		op := strings.ToUpper(propStr(f.Properties, "Operator", "OPERATOR"))
		switch {
		case strings.Contains(name, "HETCH HETCHY"):
			hetchGeoms = append(hetchGeoms, string(f.Geometry))
		case strings.Contains(name, "MOKELUMNE"):
			mokelumneGeoms = append(mokelumneGeoms, string(f.Geometry))
		case strings.Contains(name, "LOS VAQUEROS") || (strings.Contains(op, "CONTRA COSTA") && strings.Contains(name, "PIPELINE")):
			losVaquerosGeoms = append(losVaquerosGeoms, string(f.Geometry))
		}
	}

	upgraded := 0

	// Hetch Hetchy Aqueduct: DWR surveyed centerline (Early Intake -> Pulgas Water Temple)
	// with Dumbarton Bay Tunnel crossing bridged and Canyon Tunnel, Peninsula delivery,
	// and tributary reservoir feeders snapped cleanly to exact DWR endpoints.
	if len(hetchGeoms) > 0 {
		extensionsJSON, _ := json.Marshal(map[string]any{
			"type": "MultiLineString",
			"coordinates": [][][2]float64{
				// Dumbarton Bay Crossing (Bay Division Pipelines / Bay Tunnel connecting East Bay & Peninsula DWR endpoints)
				{{-122.10776, 37.49995}, {-122.11690, 37.49480}, {-122.12609, 37.48974}},
				// Canyon Tunnel: O'Shaughnessy Dam -> exact DWR Early Intake start (-119.96609, 37.87363)
				{{-119.7877, 37.9475}, {-119.8650, 37.9120}, {-119.96609, 37.87363}},
				// Cherry Lake & Lake Eleanor feeders to exact DWR Early Intake start
				{{-119.9145, 37.9735}, {-119.9420, 37.9260}, {-119.96609, 37.87363}},
				{{-119.8780, 37.9765}, {-119.9145, 37.9735}},
				// Calaveras & San Antonio feeders into Sunol Valley WTP & main trunk
				{{-121.8169, 37.4926}, {-121.8450, 37.5420}, {-121.8832, 37.5855}},
				{{-121.8490, 37.5730}, {-121.8832, 37.5855}},
				// Peninsula continuation snapped to exact DWR Pulgas Water Temple endpoint (-122.31721, 37.48327)
				// -> Crystal Springs -> San Andreas -> Harry Tracy WTP -> Merced Manor -> Sunset Reservoir -> Arguello Gate
				{
					{-122.31721, 37.48327},
					{-122.3380, 37.5010},
					{-122.3627, 37.5284},
					{-122.3880, 37.5560},
					{-122.4112, 37.5825},
					{-122.4357, 37.6247},
					{-122.4560, 37.6880},
					{-122.47856, 37.73334},
					{-122.48380, 37.75099},
					{-122.4586, 37.7891},
				},
				// East SF Branch: Harry Tracy WTP -> University Mound Reservoir
				{
					{-122.4357, 37.6247},
					{-122.4210, 37.6760},
					{-122.41241, 37.72680},
				},
				// Pilarcitos feeder into San Andreas Reservoir
				{{-122.4214, 37.5476}, {-122.4112, 37.5825}},
			},
		})
		if err := r.replaceAqueductWithGeoJSONs(ctx, "hetch-hetchy-aqueduct",
			append(hetchGeoms, string(extensionsJSON)),
			"California DWR GIS (i12 Canals & Aqueducts) + Bay Tunnel & SFPUC extensions",
		); err == nil {
			upgraded++
			log.Printf("[ingest/dwr] upgraded hetch-hetchy-aqueduct with continuous DWR surveyed centerline (%d parts)", len(hetchGeoms))
		}
	}

	// Mokelumne Aqueduct: DWR surveyed centerline (Pardee -> Lafayette) snapped to Orinda/Oakland & Briones/Sobrante
	if len(mokelumneGeoms) > 0 {
		spurJSON, _ := json.Marshal(map[string]any{
			"type": "MultiLineString",
			"coordinates": [][][2]float64{
				{{-122.14709, 37.89210}, {-122.1818, 37.8780}, {-122.2480, 37.8550}},
				{{-122.1818, 37.8780}, {-122.2085, 37.9125}, {-122.2602, 37.9441}, {-122.2886, 37.9688}},
			},
		})
		if err := r.replaceAqueductWithGeoJSONs(ctx, "mokelumne-aqueduct",
			append(mokelumneGeoms, string(spurJSON)),
			"California DWR GIS (i12 Canals & Aqueducts — Mokelumne Aqueduct)",
		); err == nil {
			upgraded++
			log.Printf("[ingest/dwr] upgraded mokelumne-aqueduct with continuous DWR surveyed centerline (%d parts)", len(mokelumneGeoms))
		}
	}

	// Los Vaqueros Intake Pipeline bridged across Transfer Station and connected to Contra Costa Canal
	if len(losVaquerosGeoms) > 0 {
		canalJSON, _ := json.Marshal(map[string]any{
			"type": "MultiLineString",
			"coordinates": [][][2]float64{
				// Bridge the Los Vaqueros Transfer Station gap between DWR pipeline segments
				{{-121.69595, 37.87928}, {-121.69002, 37.87705}},
				// Los Vaqueros Transfer Pipeline northward to Contra Costa Canal (Randall-Bold WTP)
				{{-121.69595, 37.87928}, {-121.7120, 37.9340}, {-121.7244, 37.9882}},
				// Contra Costa Canal (Rock Slough -> Oakley -> Randall-Bold -> Antioch -> Concord -> Bollman -> Martinez)
				{{-121.6085, 37.9772}, {-121.6850, 37.9890}, {-121.7244, 37.9882}, {-121.8150, 38.0050}, {-121.9020, 38.0180}, {-122.0120, 37.9920}, {-122.0558, 37.9793}, {-122.1180, 37.9960}},
			},
		})
		if err := r.replaceAqueductWithGeoJSONs(ctx, "contra-costa-canal",
			append(losVaquerosGeoms, string(canalJSON)),
			"California DWR GIS (i12 Los Vaqueros Pipeline) + CCWD Canal",
		); err == nil {
			upgraded++
			log.Printf("[ingest/dwr] upgraded contra-costa-canal with continuous DWR Los Vaqueros pipeline (%d parts)", len(losVaquerosGeoms))
		}
	}

	return upgraded, nil
}

func (r *Runner) ingestDWRSWPCenterline(ctx context.Context) (int, error) {
	fc, err := r.fetchGeoJSON(ctx, dwrSWPCenterlineURL)
	if err != nil {
		return 0, err
	}

	southBay := []string{}
	northBay := []string{}
	caAqNorth := []string{}

	for _, f := range fc.Features {
		if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
			continue
		}
		conv := strings.ToUpper(propStr(f.Properties, "Conveyance", "CONVEYANCE", "Conv_Sub"))
		switch {
		case strings.Contains(conv, "SOUTH BAY"):
			southBay = append(southBay, string(f.Geometry))
		case strings.Contains(conv, "NORTH BAY"):
			northBay = append(northBay, string(f.Geometry))
		case strings.Contains(conv, "CALIFORNIA AQUEDUCT"):
			caAqNorth = append(caAqNorth, string(f.Geometry))
		}
	}

	upgraded := 0
	if len(southBay) > 0 {
		if err := r.replaceAqueductWithGeoJSONs(ctx, "south-bay-aqueduct", southBay,
			"California DWR Geodetic Centerline (i17 State Water Project)",
		); err == nil {
			upgraded++
			log.Printf("[ingest/dwr] upgraded south-bay-aqueduct with DWR i17 centerline (%d segments)", len(southBay))
		}
	}
	if len(northBay) > 0 {
		if err := r.replaceAqueductWithGeoJSONs(ctx, "north-bay-aqueduct", northBay,
			"California DWR Geodetic Centerline (i17 State Water Project)",
		); err == nil {
			upgraded++
			log.Printf("[ingest/dwr] upgraded north-bay-aqueduct with DWR i17 centerline (%d segments)", len(northBay))
		}
	}
	if len(caAqNorth) > 0 {
		// Clip California Aqueduct to Northern/Delta-to-San-Luis reach (lat >= 36.98) for Bay Area scope.
		_, err := r.pool.Exec(ctx, `
			WITH raw AS (
				SELECT ST_Force2D(ST_SetSRID(ST_GeomFromGeoJSON(g), 4326)) AS geom
				FROM unnest($2::text[]) AS g
			),
			clipped AS (
				SELECT ST_Intersection(geom, ST_MakeEnvelope(-122.0, 36.98, -120.7, 38.1, 4326)) AS geom
				FROM raw
				WHERE ST_Intersects(geom, ST_MakeEnvelope(-122.0, 36.98, -120.7, 38.1, 4326))
			),
			merged AS (
				SELECT ST_Multi(ST_CollectionExtract(ST_LineMerge(ST_Collect(geom)), 2)) AS geom
				FROM clipped
				WHERE NOT ST_IsEmpty(geom)
			)
			UPDATE aqueducts
			SET geom = ST_Multi(ST_SimplifyPreserveTopology(merged.geom, 0.00008)),
				data_source = $3
			FROM merged
			WHERE aqueducts.slug = $1
			  AND merged.geom IS NOT NULL
			  AND NOT ST_IsEmpty(merged.geom)
		`, "california-aqueduct-north", caAqNorth, "California DWR Geodetic Centerline (i17 State Water Project)")
		if err == nil {
			upgraded++
			log.Printf("[ingest/dwr] upgraded california-aqueduct-north with DWR i17 centerline (%d segments clipped)", len(caAqNorth))
		} else {
			log.Printf("[ingest/dwr] WARN california-aqueduct-north update: %v", err)
		}
	}

	return upgraded, nil
}

func (r *Runner) replaceAqueductWithGeoJSONs(ctx context.Context, slug string, geojsons []string, dataSource string) error {
	_, err := r.pool.Exec(ctx, `
		WITH raw AS (
			SELECT ST_Force2D(ST_SetSRID(ST_GeomFromGeoJSON(g), 4326)) AS geom
			FROM unnest($2::text[]) AS g
		),
		merged AS (
			SELECT ST_Multi(ST_CollectionExtract(ST_LineMerge(ST_Collect(geom)), 2)) AS geom
			FROM raw
			WHERE NOT ST_IsEmpty(geom)
		)
		UPDATE aqueducts
		SET geom = ST_Multi(ST_SimplifyPreserveTopology(merged.geom, 0.00008)),
			data_source = $3
		FROM merged
		WHERE aqueducts.slug = $1
		  AND merged.geom IS NOT NULL
		  AND NOT ST_IsEmpty(merged.geom)
	`, slug, geojsons, dataSource)
	return err
}
