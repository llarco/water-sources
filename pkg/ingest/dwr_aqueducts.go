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
// Centerline`) and stores surveyed segments with accuracy='surveyed' (solid lines) while
// separating underground tunnels & generalized connectors as accuracy='approximate' (dashed lines).
func (r *Runner) ingestDWRAqueducts(ctx context.Context) (int, error) {
	upgraded := 0

	if n, err := r.ingestDWRLocalCanals(ctx); err != nil {
		log.Printf("[ingest/dwr] WARN: i12 local canals failed: %v", err)
	} else {
		upgraded += n
	}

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
	folsomSouthGeoms := []string{}
	freeportGeoms := []string{}
	modestoMainGeoms := []string{}
	crossValleyGeoms := []string{}
	tehamaColusaGeoms := []string{}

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
		case strings.Contains(name, "FOLSOM SOUTH"):
			folsomSouthGeoms = append(folsomSouthGeoms, string(f.Geometry))
		case strings.Contains(name, "FREEPORT REGIONAL"):
			freeportGeoms = append(freeportGeoms, string(f.Geometry))
		case strings.Contains(name, "MODESTO MAIN CANAL"):
			modestoMainGeoms = append(modestoMainGeoms, string(f.Geometry))
		case strings.Contains(name, "CROSS VALLEY CANAL"):
			crossValleyGeoms = append(crossValleyGeoms, string(f.Geometry))
		case strings.Contains(name, "TEHAMA-COLUSA CANAL"):
			tehamaColusaGeoms = append(tehamaColusaGeoms, string(f.Geometry))
		}
	}

	upgraded := 0

	// 1. Hetch Hetchy Aqueduct:
	//    - `hetch-hetchy-aqueduct` = EXACT DWR surveyed GIS centerline (accuracy='surveyed', SOLID line)
	//    - `hetch-hetchy-tunnels-corridor` = Canyon Tunnel, Dumbarton Bay Tunnel, Peninsula buried mains & local feeders (accuracy='approximate', DASHED line)
	if len(hetchGeoms) > 0 {
		// Flows east -> west from Early Intake (-119.966, 37.874) to Pulgas Water Temple (-122.317, 37.483)
		if err := r.replaceAqueductWithGeoJSONs(ctx, "hetch-hetchy-aqueduct", hetchGeoms,
			"California DWR GIS (i12 Canals & Aqueducts — Surveyed Centerline)", "surveyed",
			-119.9661, 37.8736, -122.3172, 37.4833,
		); err != nil {
			log.Printf("[ingest/dwr] WARN hetch-hetchy-aqueduct: %v", err)
		} else {
			upgraded++
		}

		corridorJSON, _ := json.Marshal(map[string]any{
			"type": "MultiLineString",
			"coordinates": [][][2]float64{
				// Dumbarton Bay Tunnel (underwater crossing bridging exact DWR endpoints)
				{{-122.10776, 37.49995}, {-122.11690, 37.49480}, {-122.12609, 37.48974}},
				// Canyon Tunnel: O'Shaughnessy Dam -> exact DWR Early Intake start
				{{-119.7877, 37.9475}, {-119.8650, 37.9120}, {-119.96609, 37.87363}},
				// Cherry Lake & Lake Eleanor feeders to Early Intake
				{{-119.9145, 37.9735}, {-119.9420, 37.9260}, {-119.96609, 37.87363}},
				{{-119.8780, 37.9765}, {-119.9145, 37.9735}},
				// Calaveras & San Antonio feeders into Sunol Valley WTP
				{{-121.8169, 37.4926}, {-121.8450, 37.5420}, {-121.8832, 37.5855}},
				{{-121.8490, 37.5730}, {-121.8832, 37.5855}},
				// Peninsula underground transmission (Pulgas Water Temple -> Crystal Springs -> San Andreas -> Harry Tracy WTP -> Merced Manor -> Sunset Reservoir -> Arguello Gate)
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
				// Crystal Springs East Branch -> University Mound Reservoir
				{{-122.4357, 37.6247}, {-122.4210, 37.6760}, {-122.41241, 37.72680}},
				// Pilarcitos feeder
				{{-122.4214, 37.5476}, {-122.4112, 37.5825}},
			},
		})
		_ = r.upsertCompanionCorridor(ctx,
			"hetch-hetchy-tunnels-corridor",
			"Hetch Hetchy Tunnels & Peninsula Transmission (Approximate)",
			"San Francisco Public Utilities Commission (SFPUC)",
			[]string{"CA3810001", "CA3810011", "CA3810700"},
			45,
			"Canyon Tunnel, Dumbarton Bay Tunnel & Pulgas Water Temple",
			"Harry Tracy WTP, Sunset & University Mound Reservoirs, Arguello Gate",
			"#38bdf8",
			"Underground tunnels and Peninsula buried transmission mains connecting the surveyed DWR Hetch Hetchy Aqueduct centerline to O'Shaughnessy Dam, Bay Tunnel, local reservoirs, and San Francisco.",
			"SFPUC Public System Atlas (Generalized Underground Corridor)",
			string(corridorJSON),
		)
	}

	// 2. Mokelumne Aqueduct: surveyed DWR centerline (SOLID) + East Bay tunnel/reservoir spur (DASHED)
	if len(mokelumneGeoms) > 0 {
		// Flows east -> west from Pardee Reservoir (-120.850, 38.257) to Orinda/Walnut Creek (-122.147, 37.892)
		if err := r.replaceAqueductWithGeoJSONs(ctx, "mokelumne-aqueduct", mokelumneGeoms,
			"California DWR GIS (i12 Canals & Aqueducts — Surveyed Centerline)", "surveyed",
			-120.8501, 38.2571, -122.1471, 37.8921,
		); err != nil {
			log.Printf("[ingest/dwr] WARN mokelumne-aqueduct: %v", err)
		} else {
			upgraded++
		}
		spurJSON, _ := json.Marshal(map[string]any{
			"type": "MultiLineString",
			"coordinates": [][][2]float64{
				{{-122.14709, 37.89210}, {-122.1818, 37.8780}, {-122.2480, 37.8550}},
				{{-122.1818, 37.8780}, {-122.2085, 37.9125}, {-122.2602, 37.9441}, {-122.2886, 37.9688}},
			},
		})
		_ = r.upsertCompanionCorridor(ctx,
			"mokelumne-east-bay-corridor",
			"Mokelumne Claremont Tunnel & Terminal Reservoirs (Approximate)",
			"East Bay Municipal Utility District (EBMUD)",
			[]string{"CA0110005"},
			14,
			"Lafayette & Orinda WTP",
			"Oakland/Berkeley (Claremont Tunnel), Briones & San Pablo Reservoirs",
			"#818cf8",
			"Underground Claremont Tunnel and East Bay terminal reservoir distribution connectors.",
			"EBMUD Public System Map (Generalized Corridor)",
			string(spurJSON),
		)
	}

	// 3. Los Vaqueros Pipeline (SOLID DWR) + Contra Costa Canal corridor (DASHED approximate)
	if len(losVaquerosGeoms) > 0 {
		// Flows northeast -> southwest from Old River/Transfer Station (-121.690, 37.877) to Los Vaqueros (-121.730, 37.833)
		if err := r.replaceAqueductWithGeoJSONs(ctx, "contra-costa-canal", losVaquerosGeoms,
			"California DWR GIS (i12 Los Vaqueros Pipeline — Surveyed Centerline)", "surveyed",
			-121.6900, 37.8770, -121.7300, 37.8330,
		); err != nil {
			log.Printf("[ingest/dwr] WARN contra-costa-canal: %v", err)
		} else {
			upgraded++
		}
		canalJSON, _ := json.Marshal(map[string]any{
			"type": "MultiLineString",
			"coordinates": [][][2]float64{
				{{-121.69595, 37.87928}, {-121.69002, 37.87705}},
				{{-121.69595, 37.87928}, {-121.7120, 37.9340}, {-121.7244, 37.9882}},
				{{-121.6085, 37.9772}, {-121.6850, 37.9890}, {-121.7244, 37.9882}, {-121.8150, 38.0050}, {-121.9020, 38.0180}, {-122.0120, 37.9920}, {-122.0558, 37.9793}, {-122.1180, 37.9960}},
			},
		})
		_ = r.upsertCompanionCorridor(ctx,
			"contra-costa-canal-corridor",
			"Contra Costa Canal & Transfer Pipeline (Approximate)",
			"Contra Costa Water District (CCWD) / USBR",
			[]string{"CA0710003", "CA0710010"},
			48,
			"Rock Slough & Los Vaqueros Transfer Station",
			"Randall-Bold WTP, Bollman WTP & Martinez Reservoir",
			"#14b8a6",
			"Generalized alignment of the Contra Costa Canal and Los Vaqueros Transfer Pipeline.",
			"CCWD Public System Map (Generalized Corridor)",
			string(canalJSON),
		)
	}

	// 4. Folsom South Canal (SOLID DWR surveyed — Nimbus Dam north -> south)
	if len(folsomSouthGeoms) > 0 {
		if err := r.replaceAqueductWithGeoJSONs(ctx, "folsom-south-canal", folsomSouthGeoms,
			"California DWR GIS (i12 Canals & Aqueducts — Surveyed Centerline)", "surveyed",
			-121.2202, 38.6365, -121.2460, 38.3520,
		); err != nil {
			log.Printf("[ingest/dwr] WARN folsom-south-canal: %v", err)
		} else {
			upgraded++
		}
	}

	// 5. Freeport Regional Water Authority Pipeline (SOLID DWR surveyed — Sacramento River west -> Vineyard east)
	if len(freeportGeoms) > 0 {
		if err := r.replaceAqueductWithGeoJSONs(ctx, "freeport-regional-pipeline", freeportGeoms,
			"California DWR GIS (i12 Canals & Aqueducts — Surveyed Centerline)", "surveyed",
			-121.5008, 38.4660, -121.2580, 38.4880,
		); err != nil {
			log.Printf("[ingest/dwr] WARN freeport-regional-pipeline: %v", err)
		} else {
			upgraded++
		}
	}

	// 6. Modesto Main Canal (SOLID DWR surveyed — La Grange east -> Modesto west)
	if len(modestoMainGeoms) > 0 {
		if err := r.replaceAqueductWithGeoJSONs(ctx, "modesto-main-canal", modestoMainGeoms,
			"California DWR GIS (i12 Canals & Aqueducts — Surveyed Centerline)", "surveyed",
			-120.4420, 37.6650, -120.9960, 37.6400,
		); err != nil {
			log.Printf("[ingest/dwr] WARN modesto-main-canal: %v", err)
		} else {
			upgraded++
		}
	}

	// 7. Cross Valley Canal (SOLID DWR surveyed — California Aqueduct west -> Bakersfield east)
	if len(crossValleyGeoms) > 0 {
		if err := r.replaceAqueductWithGeoJSONs(ctx, "cross-valley-canal", crossValleyGeoms,
			"California DWR GIS (i12 Canals & Aqueducts — Surveyed Centerline)", "surveyed",
			-119.3550, 35.2980, -119.0150, 35.3980,
		); err != nil {
			log.Printf("[ingest/dwr] WARN cross-valley-canal: %v", err)
		} else {
			upgraded++
		}
	}

	// 8. Tehama-Colusa Canal (SOLID DWR surveyed — Red Bluff north -> Colusa/Yolo south)
	if len(tehamaColusaGeoms) > 0 {
		if err := r.replaceAqueductWithGeoJSONs(ctx, "tehama-colusa-canal", tehamaColusaGeoms,
			"California DWR GIS (i12 Canals & Aqueducts — Surveyed Centerline)", "surveyed",
			-122.2030, 40.1550, -122.0600, 38.8900,
		); err != nil {
			log.Printf("[ingest/dwr] WARN tehama-colusa-canal: %v", err)
		} else {
			upgraded++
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
	coastalBranch := []string{}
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
		case strings.Contains(conv, "COASTAL BRANCH"):
			coastalBranch = append(coastalBranch, string(f.Geometry))
		case strings.Contains(conv, "CALIFORNIA AQUEDUCT"):
			caAqNorth = append(caAqNorth, string(f.Geometry))
		}
	}

	upgraded := 0
	if len(southBay) > 0 {
		// Flows northeast -> southwest from Bethany Forebay (-121.614, 37.781) toward San Jose (-121.850, 37.280)
		if err := r.replaceAqueductWithGeoJSONs(ctx, "south-bay-aqueduct", southBay,
			"California DWR Geodetic Centerline (i17 State Water Project)", "surveyed",
			-121.6135, 37.7810, -121.8500, 37.2800,
		); err != nil {
			log.Printf("[ingest/dwr] WARN south-bay-aqueduct: %v", err)
		} else {
			upgraded++
		}
	}
	if len(northBay) > 0 {
		// Flows east -> west from Barker Slough (-121.796, 38.274) to Napa/Vallejo (-122.225, 38.226)
		if err := r.replaceAqueductWithGeoJSONs(ctx, "north-bay-aqueduct", northBay,
			"California DWR Geodetic Centerline (i17 State Water Project)", "surveyed",
			-121.7960, 38.2740, -122.2250, 38.2260,
		); err != nil {
			log.Printf("[ingest/dwr] WARN north-bay-aqueduct: %v", err)
		} else {
			upgraded++
		}
	}
	if len(caAqNorth) > 0 {
		dx := -120.8830 - (-121.5940)
		dy := 36.9800 - 37.8380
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
			),
			oriented AS (
				SELECT ST_Multi(ST_Collect(
					CASE
						WHEN ((ST_X(ST_EndPoint(d.geom)) - ST_X(ST_StartPoint(d.geom))) * $4::double precision
							+ (ST_Y(ST_EndPoint(d.geom)) - ST_Y(ST_StartPoint(d.geom))) * $5::double precision) < 0
						THEN ST_Reverse(d.geom)
						ELSE d.geom
					END
				)) AS geom
				FROM merged, LATERAL ST_Dump(merged.geom) AS d
			)
			UPDATE aqueducts
			SET geom = ST_Multi(ST_SimplifyPreserveTopology(oriented.geom, 0.00008)),
				data_source = $3,
				accuracy = 'surveyed'
			FROM oriented
			WHERE aqueducts.slug = $1
			  AND oriented.geom IS NOT NULL
			  AND NOT ST_IsEmpty(oriented.geom)
		`, "california-aqueduct-north", caAqNorth, "California DWR Geodetic Centerline (i17 State Water Project)", dx, dy)
		if err != nil {
			log.Printf("[ingest/dwr] WARN california-aqueduct-north: %v", err)
		} else {
			upgraded++
		}

		// Also upgrade the San Luis -> Kern County mainstem reach of the California Aqueduct
		dxSJ := -119.0500 - (-121.0280)
		dySJ := 34.9500 - 37.0680
		_, errSJ := r.pool.Exec(ctx, `
			WITH raw AS (
				SELECT ST_Force2D(ST_SetSRID(ST_GeomFromGeoJSON(g), 4326)) AS geom
				FROM unnest($2::text[]) AS g
			),
			clipped AS (
				SELECT ST_Intersection(geom, ST_MakeEnvelope(-121.2, 34.90, -118.8, 37.05, 4326)) AS geom
				FROM raw
				WHERE ST_Intersects(geom, ST_MakeEnvelope(-121.2, 34.90, -118.8, 37.05, 4326))
			),
			merged AS (
				SELECT ST_Multi(ST_CollectionExtract(ST_LineMerge(ST_Collect(geom)), 2)) AS geom
				FROM clipped
				WHERE NOT ST_IsEmpty(geom)
			),
			oriented AS (
				SELECT ST_Multi(ST_Collect(
					CASE
						WHEN ((ST_X(ST_EndPoint(d.geom)) - ST_X(ST_StartPoint(d.geom))) * $4::double precision
							+ (ST_Y(ST_EndPoint(d.geom)) - ST_Y(ST_StartPoint(d.geom))) * $5::double precision) < 0
						THEN ST_Reverse(d.geom)
						ELSE d.geom
					END
				)) AS geom
				FROM merged, LATERAL ST_Dump(merged.geom) AS d
			)
			UPDATE aqueducts
			SET geom = ST_Multi(ST_SimplifyPreserveTopology(oriented.geom, 0.00012)),
				data_source = $3,
				accuracy = 'surveyed'
			FROM oriented
			WHERE aqueducts.slug = $1
			  AND oriented.geom IS NOT NULL
			  AND NOT ST_IsEmpty(oriented.geom)
		`, "california-aqueduct-san-joaquin", caAqNorth, "California DWR Geodetic Centerline (i17 State Water Project)", dxSJ, dySJ)
		if errSJ != nil {
			log.Printf("[ingest/dwr] WARN california-aqueduct-san-joaquin: %v", errSJ)
		} else {
			upgraded++
		}
	}
	if len(coastalBranch) > 0 {
		// Flows northeast -> southwest from Devil's Den (-119.92, 35.80) to Lake Cachuma (-119.98, 34.58)
		if err := r.replaceAqueductWithGeoJSONs(ctx, "swp-coastal-branch", coastalBranch,
			"California DWR Geodetic Centerline (i17 State Water Project)", "surveyed",
			-119.9200, 35.8000, -120.4350, 34.9530,
		); err != nil {
			log.Printf("[ingest/dwr] WARN swp-coastal-branch: %v", err)
		} else {
			upgraded++
		}
	}

	return upgraded, nil
}

// replaceAqueductWithGeoJSONs merges surveyed DWR segments and orients every LineString part
// so its vertices run from upstream source (srcLon, srcLat) toward downstream destination
// (dstLon, dstLat), ensuring animated water-flow dashes travel in the true physical flow direction.
func (r *Runner) replaceAqueductWithGeoJSONs(
	ctx context.Context,
	slug string,
	geojsons []string,
	dataSource, accuracy string,
	srcLon, srcLat, dstLon, dstLat float64,
) error {
	dx := dstLon - srcLon
	dy := dstLat - srcLat
	_, err := r.pool.Exec(ctx, `
		WITH raw AS (
			SELECT ST_Force2D(ST_SetSRID(ST_GeomFromGeoJSON(g), 4326)) AS geom
			FROM unnest($2::text[]) AS g
		),
		merged AS (
			SELECT ST_Multi(ST_CollectionExtract(ST_LineMerge(ST_Collect(geom)), 2)) AS geom
			FROM raw
			WHERE NOT ST_IsEmpty(geom)
		),
		oriented AS (
			SELECT ST_Multi(ST_Collect(
				CASE
					WHEN ((ST_X(ST_EndPoint(d.geom)) - ST_X(ST_StartPoint(d.geom))) * $5::double precision
						+ (ST_Y(ST_EndPoint(d.geom)) - ST_Y(ST_StartPoint(d.geom))) * $6::double precision) < 0
					THEN ST_Reverse(d.geom)
					ELSE d.geom
				END
			)) AS geom
			FROM merged, LATERAL ST_Dump(merged.geom) AS d
		)
		UPDATE aqueducts
		SET geom = ST_Multi(ST_SimplifyPreserveTopology(oriented.geom, 0.00008)),
			data_source = $3,
			accuracy = $4
		FROM oriented
		WHERE aqueducts.slug = $1
		  AND oriented.geom IS NOT NULL
		  AND NOT ST_IsEmpty(oriented.geom)
	`, slug, geojsons, dataSource, accuracy, dx, dy)
	return err
}

func (r *Runner) upsertCompanionCorridor(
	ctx context.Context,
	slug, name, operator string,
	pwsids []string,
	lengthMiles float64,
	sourceName, destName, color, desc, dataSource, geojson string,
) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO aqueducts (
			slug, name, operator, system_pwsids, length_miles,
			source_name, destination_name, color, description, data_source, accuracy, geom
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'approximate',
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
			accuracy = 'approximate',
			geom = EXCLUDED.geom
	`, slug, name, operator, pwsids, lengthMiles, sourceName, destName, color, desc, dataSource, geojson)
	return err
}
