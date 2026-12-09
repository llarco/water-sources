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
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	ebmudOaklandMainsURL     = "https://services.arcgis.com/9tC74aDHuml0x5Yz/arcgis/rest/services/EBMUD_Oakland__FY22_IR_Construction/FeatureServer/0/query"
	ebmudOaklandDesignURL    = "https://services.arcgis.com/9tC74aDHuml0x5Yz/arcgis/rest/services/EBMUD_Oakland_FY22_IR_Design/FeatureServer/0/query"
	ebmudFY19ProjectsURL     = "https://services2.arcgis.com/AhHMUmDoudKVXiUl/arcgis/rest/services/EBMUD_Utility_FY19/FeatureServer/0/query"
	berkeleyEBMUDMainsURL    = "https://gis.cityofberkeley.info/arcgis/rest/services/PublicWorks/PubWorks/MapServer/27/query"
	ccwdMainLinesURL         = "https://services9.arcgis.com/8EQdJpBWbqhcKJsK/arcgis/rest/services/CCWD_shapefiles/FeatureServer/2/query"
	sjwcReplacementURL       = "https://services5.arcgis.com/ixApgzWW1LUCWXMY/arcgis/rest/services/SJWC_WaterMainReplacementProjects/FeatureServer/4/query"
	epaWaterPipesURL         = "https://services9.arcgis.com/fwb6kqEYoYAQZwKL/arcgis/rest/services/EastPaloAlto_WaterUtilties/FeatureServer/5/query"
	sanBrunoWaterMainsURL    = "https://services2.arcgis.com/iLsFVn6d1pmqKEfA/arcgis/rest/services/Water_Sprypoint/FeatureServer/0/query"
	brisbaneWaterMainsURL    = "https://services9.arcgis.com/UGpGSV1ugL0pHSgX/arcgis/rest/services/WaterDistributionSystem_viewing_46829e5879a84906b7216f4e44fce74a/FeatureServer/515001/query"
	marinDPWEncroachmentURL  = "https://gis.marinpublic.com/arcgis/rest/services/DPW/DPW_encroachment_permits/FeatureServer/0/query"
	fairfieldCrosstownURL    = "https://services1.arcgis.com/A14KNJpxNyBTu19J/arcgis/rest/services/Fairfield_Municipal_Utility_Water_System_Projects_Map_WFL1/FeatureServer/4/query"
	fairfieldNTexasMainsURL  = "https://services1.arcgis.com/A14KNJpxNyBTu19J/arcgis/rest/services/Fairfield_Municipal_Utility_Water_System_Projects_Map_WFL1/FeatureServer/6/query"
)

type waterMainRecord struct {
	ID         string
	PWSID      string
	Street     string
	FromStreet string
	ToStreet   string
	Diameter   int
	IsFeeder   bool
	Material   string
	Permit     string
	Date       string
	Purpose    string
	Source     string
	GeomJSON   string
	IsPolygon  bool
}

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
			s := strings.TrimSpace(strings.TrimSuffix(t, "\""))
			if n, err := strconv.Atoi(s); err == nil {
				return n
			}
			if f, err := strconv.ParseFloat(s, 64); err == nil {
				return int(f)
			}
		}
	}
	return 0
}

func expandMaterialCode(code string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "CI", "CIP":
		return "Cast Iron (CI)"
	case "DI", "DIP", "DICL":
		return "Ductile Iron (DI)"
	case "AC", "ACP":
		return "Asbestos Cement (AC)"
	case "PVC", "PVCO":
		return "PVC"
	case "ST", "STL", "WS", "MLSC", "SP":
		return "Steel"
	case "SCC", "CCP", "PCCP", "RCP":
		return "Steel Cylinder Concrete (SCC)"
	case "HDPE", "PE":
		return "HDPE"
	case "CU":
		return "Copper"
	case "GI", "GALV":
		return "Galvanized Iron"
	case "UNK", "UNKNOWN", "", "0":
		return ""
	default:
		return strings.TrimSpace(code)
	}
}

func epochMsToYear(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case float64:
		if t > 1e11 {
			return time.UnixMilli(int64(t)).UTC().Format("2006-01-02")
		}
		if t >= 1880 && t <= 2100 {
			return fmt.Sprintf("%d", int(t))
		}
	case int:
		if t >= 1880 && t <= 2100 {
			return fmt.Sprintf("%d", t)
		}
	case string:
		return strings.TrimSpace(t)
	}
	return ""
}

// ingestBayAreaAgencyMains ingests verified public Bay Area water main & excavation permit datasets across:
//   - Alameda County: Berkeley EBMUD Water Mains (13k+), EBMUD Oakland/San Leandro Replacement Projects
//   - Contra Costa County: Contra Costa Water District Main Lines (35k+)
//   - San Mateo County: San Bruno Water Mains (3.6k+), East Palo Alto / Menlo Park Pipes (2.5k+), Brisbane Water Mains (790+)
//   - Santa Clara County: San Jose Water Main Replacement Corridors (200+)
//   - Marin County: Marin County DPW Water Main Encroachment Permits (permit-reconstructed like SF)
//   - Solano County: Fairfield Municipal Utility Crosstown & N Texas St Water Mains
func (r *Runner) ingestBayAreaAgencyMains(ctx context.Context) (int, error) {
	total := 0

	type job struct {
		label string
		fn    func(context.Context) (int, error)
	}
	jobs := []job{
		{"EBMUD Oakland FY22 Construction", r.ingestEBMUDOaklandMains},
		{"EBMUD East Bay Replacement Projects (FY19/FY22)", r.ingestEBMUDEastBayProjects},
		{"Berkeley EBMUD Water Mains (Alameda Co)", r.ingestBerkeleyEBMUDMains},
		{"Contra Costa Water District Mains (CCWD)", r.ingestCCWDWaterMains},
		{"San Jose Water Replacement Corridors (Santa Clara Co)", r.ingestSJWCReplacementMains},
		{"East Palo Alto / Menlo Park Pipes (San Mateo Co)", r.ingestEastPaloAltoPipes},
		{"San Bruno Water Mains (San Mateo Co)", r.ingestSanBrunoWaterMains},
		{"Brisbane Water Mains (San Mateo Co)", r.ingestBrisbaneWaterMains},
		{"Marin County DPW Water Encroachment Permits (Marin Co)", r.ingestMarinWaterPermits},
		{"Fairfield Water Mains (Solano Co)", r.ingestFairfieldWaterMains},
	}

	for _, j := range jobs {
		n, err := j.fn(ctx)
		if err != nil {
			log.Printf("[ingest/bay-mains] WARN %s failed: %v", j.label, err)
			continue
		}
		total += n
		log.Printf("[ingest/bay-mains] stored %d mains from %s", n, j.label)
	}

	total += r.ingestNorCalMetroMains(ctx)
	return total, nil
}

func (r *Runner) flushWaterMainsBatch(ctx context.Context, recs []waterMainRecord) int {
	if len(recs) == 0 {
		return 0
	}
	const chunkSize = 400
	stored := 0
	for start := 0; start < len(recs); start += chunkSize {
		end := start + chunkSize
		if end > len(recs) {
			end = len(recs)
		}
		batch := &pgx.Batch{}
		for _, rec := range recs[start:end] {
			if rec.IsPolygon {
				batch.Queue(`
					WITH g AS (
						SELECT ST_MakeValid(ST_Force2D(ST_SetSRID(ST_GeomFromGeoJSON($12), 4326))) AS poly
					),
					line AS (
						SELECT CASE
							WHEN ST_Length(ST_LongestLine(poly, poly)::geography) >= 5
							THEN ST_LongestLine(poly, poly)
							ELSE ST_GeometryN(ST_CollectionExtract(ST_Boundary(poly), 2), 1)
						END AS geom
						FROM g
					)
					INSERT INTO water_mains (
						cnn, pwsid, street_name, from_street, to_street,
						diameter_inches, is_feeder, material,
						latest_permit, latest_date, purpose, permit_count, source, geom
					)
					SELECT
						$1, $2, $3, $4, $5,
						$6, $7, $8,
						$9, $10, $11, 1, $13,
						ST_SimplifyPreserveTopology(line.geom, 0.00003)
					FROM line
					WHERE line.geom IS NOT NULL AND NOT ST_IsEmpty(line.geom)
					ON CONFLICT (cnn) DO UPDATE SET
						pwsid = EXCLUDED.pwsid,
						street_name = EXCLUDED.street_name,
						from_street = EXCLUDED.from_street,
						to_street = EXCLUDED.to_street,
						diameter_inches = EXCLUDED.diameter_inches,
						is_feeder = EXCLUDED.is_feeder,
						material = EXCLUDED.material,
						latest_permit = EXCLUDED.latest_permit,
						latest_date = EXCLUDED.latest_date,
						purpose = EXCLUDED.purpose,
						source = EXCLUDED.source,
						geom = EXCLUDED.geom
				`, rec.ID, rec.PWSID, rec.Street, rec.FromStreet, rec.ToStreet,
					rec.Diameter, rec.IsFeeder, rec.Material,
					rec.Permit, rec.Date, rec.Purpose, rec.GeomJSON, rec.Source)
			} else {
				batch.Queue(`
					INSERT INTO water_mains (
						cnn, pwsid, street_name, from_street, to_street,
						diameter_inches, is_feeder, material,
						latest_permit, latest_date, purpose, permit_count, source, geom
					)
					SELECT
						$1, $2, $3, $4, $5,
						$6, $7, $8,
						$9, $10, $11, 1, $13,
						ST_GeometryN(ST_CollectionExtract(ST_Force2D(ST_SetSRID(ST_GeomFromGeoJSON($12), 4326)), 2), 1)
					WHERE ST_GeometryN(ST_CollectionExtract(ST_Force2D(ST_SetSRID(ST_GeomFromGeoJSON($12), 4326)), 2), 1) IS NOT NULL
					ON CONFLICT (cnn) DO UPDATE SET
						pwsid = EXCLUDED.pwsid,
						street_name = EXCLUDED.street_name,
						from_street = EXCLUDED.from_street,
						to_street = EXCLUDED.to_street,
						diameter_inches = EXCLUDED.diameter_inches,
						is_feeder = EXCLUDED.is_feeder,
						material = EXCLUDED.material,
						latest_permit = EXCLUDED.latest_permit,
						latest_date = EXCLUDED.latest_date,
						purpose = EXCLUDED.purpose,
						source = EXCLUDED.source,
						geom = EXCLUDED.geom
				`, rec.ID, rec.PWSID, rec.Street, rec.FromStreet, rec.ToStreet,
					rec.Diameter, rec.IsFeeder, rec.Material,
					rec.Permit, rec.Date, rec.Purpose, rec.GeomJSON, rec.Source)
			}
		}
		br := r.pool.SendBatch(ctx, batch)
		for range recs[start:end] {
			if tag, err := br.Exec(); err == nil && tag.RowsAffected() > 0 {
				stored++
			}
		}
		_ = br.Close()
	}
	return stored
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

	var recs []waterMainRecord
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
		recs = append(recs, waterMainRecord{
			ID:         fmt.Sprintf("ebmud-oak-%d", fid),
			PWSID:      "CA0110005",
			Street:     street,
			FromStreet: "Oakland (Alameda County)",
			Diameter:   8,
			IsFeeder:   true,
			Material:   "EBMUD Replacement Main",
			Permit:     wnum,
			Date:       "2022",
			Purpose:    fmt.Sprintf("EBMUD Oakland Pipeline Replacement Project (%s)", wnum),
			Source:     "EBMUD Oakland Pipeline Construction GIS",
			GeomJSON:   string(f.Geometry),
		})
	}
	return r.flushWaterMainsBatch(ctx, recs), nil
}

func (r *Runner) ingestEBMUDEastBayProjects(ctx context.Context) (int, error) {
	total := 0

	// 1. EBMUD FY19 Infrastructure Replacement Projects across Alameda & Contra Costa
	params := url.Values{}
	params.Set("where", "1=1")
	params.Set("outFields", "OBJECTID,CluterName,City,StreetName,Limits,PIPE_SIZE,Length_ft")
	params.Set("outSR", "4326")
	params.Set("f", "geojson")
	if fc, err := r.queryArcGISGeoJSON(ctx, ebmudFY19ProjectsURL, params); err == nil {
		var recs []waterMainRecord
		for i, f := range fc.Features {
			if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
				continue
			}
			oid := propInt(f.Properties, "OBJECTID")
			if oid == 0 {
				oid = i + 1
			}
			street := propStr(f.Properties, "StreetName")
			if street == "" {
				street = propStr(f.Properties, "CluterName")
			}
			if street == "" {
				street = "EBMUD Replacement Main"
			}
			city := propStr(f.Properties, "City")
			limits := propStr(f.Properties, "Limits")
			diam := propInt(f.Properties, "PIPE_SIZE")
			cluster := propStr(f.Properties, "CluterName")
			recs = append(recs, waterMainRecord{
				ID:         fmt.Sprintf("ebmud-fy19-%d", oid),
				PWSID:      "CA0110005",
				Street:     street,
				FromStreet: city,
				ToStreet:   limits,
				Diameter:   diam,
				IsFeeder:   diam >= 12 || diam == 0,
				Material:   "EBMUD Replacement Main",
				Permit:     cluster,
				Date:       "2019",
				Purpose:    fmt.Sprintf("EBMUD Pipeline Replacement (%s · %s)", cluster, limits),
				Source:     "EBMUD East Bay Pipeline Replacement GIS",
				GeomJSON:   string(f.Geometry),
			})
		}
		total += r.flushWaterMainsBatch(ctx, recs)
	}

	// 2. EBMUD Oakland FY22/FY23 Design Replacement Clusters
	params2 := url.Values{}
	params2.Set("where", "1=1")
	params2.Set("outFields", "FID,WNUMBER,PIPESUPPLI,EMAIL_LOGS")
	params2.Set("outSR", "4326")
	params2.Set("f", "geojson")
	if fc, err := r.queryArcGISGeoJSON(ctx, ebmudOaklandDesignURL, params2); err == nil {
		var recs []waterMainRecord
		for i, f := range fc.Features {
			if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
				continue
			}
			fid := propInt(f.Properties, "FID", "OBJECTID")
			if fid == 0 {
				fid = i + 1
			}
			cluster := propStr(f.Properties, "PIPESUPPLI")
			wnum := propStr(f.Properties, "WNUMBER")
			if cluster == "" {
				cluster = "EBMUD Oakland Water Main"
			}
			recs = append(recs, waterMainRecord{
				ID:         fmt.Sprintf("ebmud-des-%d", fid),
				PWSID:      "CA0110005",
				Street:     cluster,
				FromStreet: "Oakland (Alameda County)",
				Diameter:   8,
				IsFeeder:   true,
				Material:   "EBMUD Pipeline Cluster",
				Permit:     wnum,
				Date:       "2023",
				Purpose:    fmt.Sprintf("EBMUD Oakland Pipeline Replacement Design (%s)", wnum),
				Source:     "EBMUD Oakland Pipeline Design GIS",
				GeomJSON:   string(f.Geometry),
			})
		}
		total += r.flushWaterMainsBatch(ctx, recs)
	}

	return total, nil
}

func (r *Runner) ingestBerkeleyEBMUDMains(ctx context.Context) (int, error) {
	// Berkeley's older ArcGIS Enterprise MapServer crashes its GeoJSON encoder on a few
	// multi-part rows, whereas standard Esri JSON (f=json) returns all 1,000-row pages cleanly.
	type esriLineResp struct {
		Features []struct {
			Attributes map[string]any `json:"attributes"`
			Geometry   struct {
				Paths [][][]float64 `json:"paths"`
			} `json:"geometry"`
		} `json:"features"`
	}

	const pageSize = 1000
	offset := 0
	stored := 0

	for {
		params := url.Values{}
		params.Set("where", "NOMINALDIA >= 6")
		params.Set("outFields", "OBJECTID,FACILITYID,STREETNAME,NOMINALDIA,MATERIALTY,PRESSUREZO,INSTALLATI,PIPEEXTENS")
		params.Set("outSR", "4326")
		params.Set("geometryPrecision", "5")
		params.Set("resultOffset", strconv.Itoa(offset))
		params.Set("resultRecordCount", strconv.Itoa(pageSize))
		params.Set("f", "json")

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, berkeleyEBMUDMainsURL+"?"+params.Encode(), nil)
		if err != nil {
			return stored, err
		}
		req.Header.Set("User-Agent", "water-sources-ingestor/1.0")
		resp, err := r.client.Do(req)
		if err != nil {
			return stored, err
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return stored, err
		}
		if resp.StatusCode != http.StatusOK {
			return stored, fmt.Errorf("HTTP %d from Berkeley EBMUD", resp.StatusCode)
		}
		var er esriLineResp
		if err := json.Unmarshal(body, &er); err != nil {
			return stored, err
		}
		if len(er.Features) == 0 {
			break
		}

		recs := make([]waterMainRecord, 0, len(er.Features))
		for _, f := range er.Features {
			if len(f.Geometry.Paths) == 0 || len(f.Geometry.Paths[0]) < 2 {
				continue
			}
			oid := propInt(f.Attributes, "OBJECTID", "FACILITYID")
			if oid == 0 {
				continue
			}
			gjBytes, err := json.Marshal(map[string]any{
				"type":        "MultiLineString",
				"coordinates": f.Geometry.Paths,
			})
			if err != nil {
				continue
			}
			street := propStr(f.Attributes, "STREETNAME")
			if street == "" {
				street = "Berkeley EBMUD Water Main"
			}
			diam := propInt(f.Attributes, "NOMINALDIA")
			mat := expandMaterialCode(propStr(f.Attributes, "MATERIALTY"))
			pz := propStr(f.Attributes, "PRESSUREZO")
			inst := epochMsToYear(f.Attributes, "INSTALLATI")
			ext := propStr(f.Attributes, "PIPEEXTENS")
			purpose := fmt.Sprintf("EBMUD Potable Water Main · Berkeley (Pressure Zone %s)", pz)
			if pz == "" {
				purpose = "EBMUD Potable Water Main · Berkeley"
			}
			recs = append(recs, waterMainRecord{
				ID:         fmt.Sprintf("brk-ebmud-%d", oid),
				PWSID:      "CA0110005",
				Street:     street,
				FromStreet: "Berkeley (Alameda County)",
				Diameter:   diam,
				IsFeeder:   diam >= 12,
				Material:   mat,
				Permit:     ext,
				Date:       inst,
				Purpose:    purpose,
				Source:     "City of Berkeley Public Works / EBMUD Water Mains GIS",
				GeomJSON:   string(gjBytes),
			})
		}
		stored += r.flushWaterMainsBatch(ctx, recs)
		if len(er.Features) < pageSize {
			break
		}
		offset += pageSize
		if offset > 30000 {
			break
		}
	}
	return stored, nil
}

func (r *Runner) ingestCCWDWaterMains(ctx context.Context) (int, error) {
	const pageSize = 2000
	offset := 0
	stored := 0

	for {
		params := url.Values{}
		params.Set("where", "LIFECYCLES='ACT' AND DIAMETER >= 6")
		params.Set("outFields", "FID,FACILITYID,DIAMETER,MATERIAL,INSTALLYEA,PRESSUREZO,PROJECTNO,PIPELENGTH")
		params.Set("outSR", "4326")
		params.Set("geometryPrecision", "5")
		params.Set("resultOffset", strconv.Itoa(offset))
		params.Set("resultRecordCount", strconv.Itoa(pageSize))
		params.Set("f", "geojson")

		fc, err := r.queryArcGISGeoJSON(ctx, ccwdMainLinesURL, params)
		if err != nil {
			return stored, err
		}
		if len(fc.Features) == 0 {
			break
		}

		recs := make([]waterMainRecord, 0, len(fc.Features))
		for _, f := range fc.Features {
			if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
				continue
			}
			fid := propInt(f.Properties, "FID", "OBJECTID")
			if fid == 0 {
				continue
			}
			diam := propInt(f.Properties, "DIAMETER")
			mat := expandMaterialCode(propStr(f.Properties, "MATERIAL"))
			inst := epochMsToYear(f.Properties, "INSTALLYEA")
			pz := propStr(f.Properties, "PRESSUREZO")
			proj := propStr(f.Properties, "PROJECTNO")
			street := fmt.Sprintf("CCWD %d\" Water Main", diam)
			if pz != "" {
				street = fmt.Sprintf("CCWD %d\" Main (Zone %s)", diam, pz)
			}
			purpose := "Contra Costa Water District active potable water main"
			if proj != "" {
				purpose = fmt.Sprintf("CCWD active potable water main (Project #%s, Zone %s)", proj, pz)
			}
			recs = append(recs, waterMainRecord{
				ID:         fmt.Sprintf("ccwd-%d", fid),
				PWSID:      "CA0710003",
				Street:     street,
				FromStreet: "Contra Costa County",
				Diameter:   diam,
				IsFeeder:   diam >= 12,
				Material:   mat,
				Permit:     proj,
				Date:       inst,
				Purpose:    purpose,
				Source:     "Contra Costa Water District (CCWD) Distribution GIS",
				GeomJSON:   string(f.Geometry),
			})
		}
		stored += r.flushWaterMainsBatch(ctx, recs)
		if len(fc.Features) < pageSize {
			break
		}
		offset += pageSize
		if offset > 50000 {
			break
		}
	}
	return stored, nil
}

func (r *Runner) ingestSanBrunoWaterMains(ctx context.Context) (int, error) {
	const pageSize = 2000
	offset := 0
	stored := 0

	for {
		params := url.Values{}
		params.Set("where", "Diameter >= 6")
		params.Set("outFields", "OBJECTID,WtrMainID,Diameter,Material,PressureZone,Location,StreetName")
		params.Set("outSR", "4326")
		params.Set("geometryPrecision", "5")
		params.Set("resultOffset", strconv.Itoa(offset))
		params.Set("resultRecordCount", strconv.Itoa(pageSize))
		params.Set("f", "geojson")

		fc, err := r.queryArcGISGeoJSON(ctx, sanBrunoWaterMainsURL, params)
		if err != nil {
			return stored, err
		}
		if len(fc.Features) == 0 {
			break
		}

		recs := make([]waterMainRecord, 0, len(fc.Features))
		for _, f := range fc.Features {
			if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
				continue
			}
			oid := propInt(f.Properties, "OBJECTID", "WtrMainID")
			if oid == 0 {
				continue
			}
			loc := propStr(f.Properties, "Location")
			if loc == "" {
				loc = propStr(f.Properties, "StreetName")
			}
			if loc == "" {
				loc = "San Bruno Water Main"
			}
			diam := propInt(f.Properties, "Diameter")
			mat := expandMaterialCode(propStr(f.Properties, "Material"))
			pz := propStr(f.Properties, "PressureZone")
			mid := propStr(f.Properties, "WtrMainID")
			recs = append(recs, waterMainRecord{
				ID:         fmt.Sprintf("sbruno-%d", oid),
				PWSID:      "CA4110023",
				Street:     loc,
				FromStreet: "San Bruno (San Mateo County)",
				Diameter:   diam,
				IsFeeder:   diam >= 12,
				Material:   mat,
				Permit:     mid,
				Purpose:    fmt.Sprintf("City of San Bruno potable water main (Pressure Zone %s)", pz),
				Source:     "City of San Bruno Water Distribution GIS",
				GeomJSON:   string(f.Geometry),
			})
		}
		stored += r.flushWaterMainsBatch(ctx, recs)
		if len(fc.Features) < pageSize {
			break
		}
		offset += pageSize
		if offset > 10000 {
			break
		}
	}
	return stored, nil
}

func (r *Runner) ingestBrisbaneWaterMains(ctx context.Context) (int, error) {
	params := url.Values{}
	params.Set("where", "diameter >= 6")
	params.Set("outFields", "OBJECTID,diameter,material,lifecyclestatus")
	params.Set("outSR", "4326")
	params.Set("geometryPrecision", "5")
	params.Set("f", "geojson")

	fc, err := r.queryArcGISGeoJSON(ctx, brisbaneWaterMainsURL, params)
	if err != nil {
		return 0, err
	}

	recs := make([]waterMainRecord, 0, len(fc.Features))
	for _, f := range fc.Features {
		if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
			continue
		}
		oid := propInt(f.Properties, "OBJECTID")
		if oid == 0 {
			continue
		}
		diam := propInt(f.Properties, "diameter")
		recs = append(recs, waterMainRecord{
			ID:         fmt.Sprintf("brisbane-%d", oid),
			PWSID:      "CA4110002",
			Street:     fmt.Sprintf("Brisbane %d\" Water Main", diam),
			FromStreet: "Brisbane (San Mateo County)",
			Diameter:   diam,
			IsFeeder:   diam >= 12,
			Purpose:    "City of Brisbane potable water distribution main",
			Source:     "City of Brisbane Public Works Water Distribution GIS",
			GeomJSON:   string(f.Geometry),
		})
	}
	return r.flushWaterMainsBatch(ctx, recs), nil
}

func (r *Runner) ingestMarinWaterPermits(ctx context.Context) (int, error) {
	where := "UPPER(ApplicantName) LIKE '%MMWD%' OR UPPER(ApplicantName) LIKE '%WATER%' OR UPPER(ApplicantName) LIKE '%NMWD%' OR UPPER(WorkToBeDone) LIKE '%WATER MAIN%' OR UPPER(WorkToBeDone) LIKE '%WATER LINE%' OR UPPER(WorkToBeDone) LIKE '%WATER SERVICE%' OR UPPER(WorkToBeDone) LIKE '%HYDRANT%' OR UPPER(WorkToBeDone) LIKE '%MMWD%'"
	params := url.Values{}
	params.Set("where", where)
	params.Set("outFields", "OBJECTID,EPNumber,ApplicantName,LocationOfWork,WorkToBeDone,DateIssued")
	params.Set("outSR", "4326")
	params.Set("geometryPrecision", "5")
	params.Set("f", "geojson")

	fc, err := r.queryArcGISGeoJSON(ctx, marinDPWEncroachmentURL, params)
	if err != nil {
		return 0, err
	}

	recs := make([]waterMainRecord, 0, len(fc.Features))
	for _, f := range fc.Features {
		if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
			continue
		}
		oid := propInt(f.Properties, "OBJECTID")
		if oid == 0 {
			continue
		}
		work := propStr(f.Properties, "WorkToBeDone")
		loc := propStr(f.Properties, "LocationOfWork")
		if loc == "" {
			loc = "Marin County Water Main Permit"
		}
		epNum := propStr(f.Properties, "EPNumber")
		dt := epochMsToYear(f.Properties, "DateIssued")
		diam, mat, isFeeder := extractPipeDetails(work)
		if diam >= 12 || strings.Contains(strings.ToLower(work), "main") {
			isFeeder = true
		}
		recs = append(recs, waterMainRecord{
			ID:         fmt.Sprintf("marin-ep-%d", oid),
			PWSID:      "CA2110002",
			Street:     loc,
			FromStreet: "Marin County",
			Diameter:   diam,
			IsFeeder:   isFeeder,
			Material:   mat,
			Permit:     "EP " + epNum,
			Date:       dt,
			Purpose:    work,
			Source:     "Marin County DPW Right-of-Way Encroachment Permits",
			GeomJSON:   string(f.Geometry),
			IsPolygon:  true,
		})
	}
	return r.flushWaterMainsBatch(ctx, recs), nil
}

func (r *Runner) ingestFairfieldWaterMains(ctx context.Context) (int, error) {
	var recs []waterMainRecord
	sources := []struct {
		url    string
		prefix string
		title  string
		diam   int
	}{
		{fairfieldCrosstownURL, "ff-xtown", "Fairfield Crosstown Transmission Pipeline", 36},
		{fairfieldNTexasMainsURL, "ff-ntexas", "Fairfield N Texas St Water Main", 12},
	}
	for _, src := range sources {
		params := url.Values{}
		params.Set("where", "1=1")
		params.Set("outFields", "OBJECTID,Name")
		params.Set("outSR", "4326")
		params.Set("geometryPrecision", "5")
		params.Set("f", "geojson")
		fc, err := r.queryArcGISGeoJSON(ctx, src.url, params)
		if err != nil {
			continue
		}
		for i, f := range fc.Features {
			if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
				continue
			}
			oid := propInt(f.Properties, "OBJECTID")
			if oid == 0 {
				oid = i + 1
			}
			nm := propStr(f.Properties, "Name")
			diam, mat, _ := extractPipeDetails(nm)
			if diam == 0 {
				diam = src.diam
			}
			label := src.title
			if nm != "" {
				label = fmt.Sprintf("%s (%s)", src.title, nm)
			}
			recs = append(recs, waterMainRecord{
				ID:         fmt.Sprintf("%s-%d", src.prefix, oid),
				PWSID:      "CA4810003",
				Street:     label,
				FromStreet: "Fairfield (Solano County)",
				Diameter:   diam,
				IsFeeder:   true,
				Material:   mat,
				Purpose:    "City of Fairfield Municipal Utility potable water transmission/distribution pipeline",
				Source:     "City of Fairfield Municipal Utility Water Projects GIS",
				GeomJSON:   string(f.Geometry),
			})
		}
	}
	return r.flushWaterMainsBatch(ctx, recs), nil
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

	var recs []waterMainRecord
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
		recs = append(recs, waterMainRecord{
			ID:         fmt.Sprintf("sjw-%d", pid),
			PWSID:      "CA4310011",
			Street:     name,
			FromStreet: "San Jose Water (Santa Clara County)",
			Diameter:   diam,
			IsFeeder:   isFeeder,
			Material:   mat,
			Permit:     pnum,
			Date:       yearStr,
			Purpose:    purpose,
			Source:     "San Jose Water Main Replacement Projects GIS (SJWC)",
			GeomJSON:   string(f.Geometry),
			IsPolygon:  true,
		})
	}
	return r.flushWaterMainsBatch(ctx, recs), nil
}

func (r *Runner) ingestEastPaloAltoPipes(ctx context.Context) (int, error) {
	const pageSize = 1000
	offset := 0
	stored := 0

	for {
		params := url.Values{}
		params.Set("where", "nominal_di >= 6 AND length >= 25 AND operationa = 'Active'")
		params.Set("outFields", "OBJECTID,id,owner,location,use_,nominal_di,material,length")
		params.Set("outSR", "4326")
		params.Set("geometryPrecision", "5")
		params.Set("resultOffset", strconv.Itoa(offset))
		params.Set("resultRecordCount", strconv.Itoa(pageSize))
		params.Set("f", "geojson")

		fc, err := r.queryArcGISGeoJSON(ctx, epaWaterPipesURL, params)
		if err != nil {
			return stored, err
		}
		if len(fc.Features) == 0 {
			break
		}

		recs := make([]waterMainRecord, 0, len(fc.Features))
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
			recs = append(recs, waterMainRecord{
				ID:         fmt.Sprintf("epa-%d", oid),
				PWSID:      "CA4110024",
				Street:     street,
				FromStreet: owner + " (San Mateo County)",
				Diameter:   diam,
				IsFeeder:   diam >= 12,
				Material:   mat,
				Permit:     assetID,
				Purpose:    fmt.Sprintf("Potable water main (%s, owner: %s)", useType, owner),
				Source:     "East Palo Alto / Menlo Park Public Water Utilities GIS",
				GeomJSON:   string(f.Geometry),
			})
		}
		stored += r.flushWaterMainsBatch(ctx, recs)

		if len(fc.Features) < pageSize {
			break
		}
		offset += pageSize
	}

	return stored, nil
}
