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
	westSacWaterMainsURL      = "https://gis.cityofwestsacramento.org/server/rest/services/water_mains_open_data/MapServer/0/query"
	elkGrovePermitsConstURL   = "https://webmaps.elkgrove.gov/arcgis/rest/services/AGOL/Active_Encroachment_Permits/FeatureServer/0/query"
	elkGrovePermitsPreURL     = "https://webmaps.elkgrove.gov/arcgis/rest/services/AGOL/Active_Encroachment_Permits/FeatureServer/1/query"
	lodiWaterMainsURL         = "https://services2.arcgis.com/Gx8PA57brTGuyAwy/arcgis/rest/services/Lodi_Water_LGIM/FeatureServer/7/query"
	sanJoaquinWaterMainsURL   = "https://services2.arcgis.com/GQhSReJEO6f7tsvy/arcgis/rest/services/WaterPipes/FeatureServer/0/query"
	watsonvilleWaterMainsURL  = "https://services7.arcgis.com/le2IM0Vvg0WvyUPz/arcgis/rest/services/Watsnvl_Water_Mains/FeatureServer/89/query"
	hollisterWaterMainsURL    = "https://services2.arcgis.com/NjMFCzThTMQy3AJa/arcgis/rest/services/Water_Main_view/FeatureServer/26/query"
	soquelDrMainURL           = "https://services5.arcgis.com/MdlO3nlNpTp9mpIP/arcgis/rest/services/SoquelDr/FeatureServer/0/query"
	soquelCliffDrMainURL      = "https://services5.arcgis.com/MdlO3nlNpTp9mpIP/arcgis/rest/services/CliffDr/FeatureServer/0/query"
	soquelHuntingtonDrMainURL = "https://services5.arcgis.com/MdlO3nlNpTp9mpIP/arcgis/rest/services/HuntingtonDr/FeatureServer/0/query"
	soquelStAndrewsMainURL    = "https://services5.arcgis.com/MdlO3nlNpTp9mpIP/arcgis/rest/services/StAndrewsDr/FeatureServer/0/query"
	solanoTransmissionMainURL = "https://services2.arcgis.com/SCn6czzcqKAFwdGU/arcgis/rest/services/Main_Water_Conveyance/FeatureServer/2/query"
)

func (r *Runner) ingestNorCalMetroMains(ctx context.Context) int {
	total := 0
	type job struct {
		label string
		fn    func(context.Context) (int, error)
	}
	jobs := []job{
		{"West Sacramento Water Mains (SWRCB R5 · Sacramento)", r.ingestWestSacWaterMains},
		{"Elk Grove Water Encroachment Permits (SWRCB R5 · Sacramento)", r.ingestElkGroveWaterPermits},
		{"City of Lodi Potable Water Mains (SWRCB R5 · San Joaquin)", r.ingestLodiWaterMains},
		{"San Joaquin County Water Mains (SWRCB R5 · San Joaquin)", r.ingestSanJoaquinWaterMains},
		{"Watsonville & Soquel Creek Mains (SWRCB R3 · Santa Cruz)", r.ingestSantaCruzWaterMains},
		{"City of Hollister Potable Mains (SWRCB R3 · San Benito)", r.ingestHollisterWaterMains},
		{"Solano County Potable Water Transmission Mains (SWRCB R2 · Solano)", r.ingestSolanoTransmissionMains},
	}
	for _, j := range jobs {
		n, err := j.fn(ctx)
		if err != nil {
			log.Printf("[ingest/norcal-mains] WARN %s failed: %v", j.label, err)
			continue
		}
		total += n
		log.Printf("[ingest/norcal-mains] stored %d mains from %s", n, j.label)
	}
	return total
}

func (r *Runner) ingestWestSacWaterMains(ctx context.Context) (int, error) {
	type esriLineResp struct {
		Features []struct {
			Attributes map[string]any `json:"attributes"`
			Geometry   struct {
				Paths [][][]float64 `json:"paths"`
			} `json:"geometry"`
		} `json:"features"`
	}

	const pageSize = 2000
	offset := 0
	stored := 0

	for {
		params := url.Values{}
		params.Set("where", "Enabled='Yes'")
		params.Set("outFields", "OBJECTID,WSID,Material,Diameter,Subtype,RecDwg")
		params.Set("outSR", "4326")
		params.Set("geometryPrecision", "5")
		params.Set("resultOffset", strconv.Itoa(offset))
		params.Set("resultRecordCount", strconv.Itoa(pageSize))
		params.Set("f", "json")

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, westSacWaterMainsURL+"?"+params.Encode(), nil)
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
			return stored, fmt.Errorf("HTTP %d from West Sacramento", resp.StatusCode)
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
			diam := propInt(f.Attributes, "Diameter")
			if diam < 6 {
				continue
			}
			oid := propInt(f.Attributes, "OBJECTID")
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
			mat := expandMaterialCode(propStr(f.Attributes, "Material"))
			sub := propStr(f.Attributes, "Subtype")
			recDwg := propStr(f.Attributes, "RecDwg")
			recs = append(recs, waterMainRecord{
				ID:         fmt.Sprintf("westsac-%d", oid),
				PWSID:      "CA5710003",
				Street:     fmt.Sprintf("West Sacramento %d\" Water Main", diam),
				FromStreet: "West Sacramento (Yolo / Sacramento Metro)",
				Diameter:   diam,
				IsFeeder:   diam >= 12 || strings.Contains(strings.ToUpper(sub), "TRANS"),
				Material:   mat,
				Permit:     recDwg,
				Purpose:    fmt.Sprintf("City of West Sacramento potable water main (%s)", sub),
				Source:     "City of West Sacramento Open Data Water Mains GIS",
				GeomJSON:   string(gjBytes),
			})
		}
		stored += r.flushWaterMainsBatch(ctx, recs)
		if len(er.Features) < pageSize {
			break
		}
		offset += pageSize
		if offset > 35000 {
			break
		}
	}
	return stored, nil
}

func (r *Runner) ingestElkGroveWaterPermits(ctx context.Context) (int, error) {
	var recs []waterMainRecord
	for idx, endpoint := range []string{elkGrovePermitsConstURL, elkGrovePermitsPreURL} {
		params := url.Values{}
		params.Set("where", "UPPER(WORK_TYPE) LIKE '%WATER%'")
		params.Set("outFields", "OBJECTID,permit_no,PROJECT_STATUS,WORK_TYPE,APPLICANT_NAME,CONTRACTOR_NAME")
		params.Set("outSR", "4326")
		params.Set("f", "geojson")

		fc, err := r.queryArcGISGeoJSON(ctx, endpoint, params)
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
			pnum := envPropStr(f.Properties, "permit_no")
			status := envPropStr(f.Properties, "PROJECT_STATUS")
			app := envPropStr(f.Properties, "APPLICANT_NAME")
			recs = append(recs, waterMainRecord{
				ID:         fmt.Sprintf("elkgrove-%d-%d", idx, oid),
				PWSID:      "CA3410029",
				Street:     fmt.Sprintf("Elk Grove Water Main Permit %s", pnum),
				FromStreet: "Elk Grove (Sacramento County)",
				Diameter:   8,
				IsFeeder:   true,
				Permit:     pnum,
				Purpose:    fmt.Sprintf("City of Elk Grove right-of-way water encroachment permit (%s · %s)", status, app),
				Source:     "City of Elk Grove Active Encroachment Permits GIS",
				GeomJSON:   string(f.Geometry),
			})
		}
	}
	return r.flushWaterMainsBatch(ctx, recs), nil
}

func (r *Runner) ingestLodiWaterMains(ctx context.Context) (int, error) {
	const pageSize = 2000
	offset := 0
	stored := 0

	for {
		params := url.Values{}
		params.Set("where", "DIAMETER >= 6")
		params.Set("outFields", "OBJECTID,FACILITYID,DIAMETER,MATERIAL,WATERTYPE,INSTALLDATE")
		params.Set("outSR", "4326")
		params.Set("geometryPrecision", "5")
		params.Set("resultOffset", strconv.Itoa(offset))
		params.Set("resultRecordCount", strconv.Itoa(pageSize))
		params.Set("f", "geojson")

		fc, err := r.queryArcGISGeoJSON(ctx, lodiWaterMainsURL, params)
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
			wt := strings.ToLower(envPropStr(f.Properties, "WATERTYPE"))
			if strings.Contains(wt, "reclaim") || strings.Contains(wt, "recycl") || strings.Contains(wt, "storm") {
				continue
			}
			oid := propInt(f.Properties, "OBJECTID")
			if oid == 0 {
				continue
			}
			diam := propInt(f.Properties, "DIAMETER")
			mat := expandMaterialCode(envPropStr(f.Properties, "MATERIAL"))
			dt := epochMsToYear(f.Properties, "INSTALLDATE")
			recs = append(recs, waterMainRecord{
				ID:         fmt.Sprintf("lodi-%d", oid),
				PWSID:      "CA3910004",
				Street:     fmt.Sprintf("Lodi %d\" Water Main", diam),
				FromStreet: "Lodi (San Joaquin County)",
				Diameter:   diam,
				IsFeeder:   diam >= 12,
				Material:   mat,
				Date:       dt,
				Purpose:    "City of Lodi potable water distribution main",
				Source:     "City of Lodi Water Distribution GIS",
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

func (r *Runner) ingestSanJoaquinWaterMains(ctx context.Context) (int, error) {
	params := url.Values{}
	params.Set("where", "Diameter >= 6")
	params.Set("outFields", "OBJECTID,AdminArea,Material,Diameter,InstallYr,Status")
	params.Set("outSR", "4326")
	params.Set("geometryPrecision", "5")
	params.Set("resultRecordCount", "2500")
	params.Set("f", "geojson")

	fc, err := r.queryArcGISGeoJSON(ctx, sanJoaquinWaterMainsURL, params)
	if err != nil {
		return 0, err
	}

	recs := make([]waterMainRecord, 0, len(fc.Features))
	for _, f := range fc.Features {
		if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
			continue
		}
		st := strings.ToLower(envPropStr(f.Properties, "Status"))
		if st != "" && st != "active" {
			continue
		}
		oid := propInt(f.Properties, "OBJECTID")
		if oid == 0 {
			continue
		}
		diam := propInt(f.Properties, "Diameter")
		mat := expandMaterialCode(envPropStr(f.Properties, "Material"))
		area := envPropStr(f.Properties, "AdminArea")
		yr := epochMsToYear(f.Properties, "InstallYr")
		recs = append(recs, waterMainRecord{
			ID:         fmt.Sprintf("sjc-%d", oid),
			PWSID:      "CA3910012",
			Street:     fmt.Sprintf("San Joaquin %d\" Water Main (%s)", diam, area),
			FromStreet: "San Joaquin County (Stockton Metro)",
			Diameter:   diam,
			IsFeeder:   diam >= 12,
			Material:   mat,
			Date:       yr,
			Purpose:    fmt.Sprintf("San Joaquin County Public Works active potable water main (District %s)", area),
			Source:     "San Joaquin County Public Works WaterPipes GIS",
			GeomJSON:   string(f.Geometry),
		})
	}
	return r.flushWaterMainsBatch(ctx, recs), nil
}

func (r *Runner) ingestSantaCruzWaterMains(ctx context.Context) (int, error) {
	var recs []waterMainRecord

	// 1. City of Watsonville Potable Water Mains
	params := url.Values{}
	params.Set("where", "1=1")
	params.Set("outFields", "FID,FACILITYID,MATERIAL,DIAMETER,WATERTYPE")
	params.Set("outSR", "4326")
	params.Set("geometryPrecision", "5")
	params.Set("f", "geojson")
	if fc, err := r.queryArcGISGeoJSON(ctx, watsonvilleWaterMainsURL, params); err == nil {
		for i, f := range fc.Features {
			if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
				continue
			}
			wt := strings.ToLower(envPropStr(f.Properties, "WATERTYPE"))
			if strings.Contains(wt, "reclaim") || strings.Contains(wt, "recycl") {
				continue
			}
			fid := propInt(f.Properties, "FID", "OBJECTID")
			if fid == 0 {
				fid = i + 1
			}
			diam := propInt(f.Properties, "DIAMETER")
			mat := expandMaterialCode(envPropStr(f.Properties, "MATERIAL"))
			facID := envPropStr(f.Properties, "FACILITYID")
			recs = append(recs, waterMainRecord{
				ID:         fmt.Sprintf("watsonville-%d", fid),
				PWSID:      "CA4410011",
				Street:     fmt.Sprintf("Watsonville %d\" Water Main", diam),
				FromStreet: "Watsonville (Santa Cruz County)",
				Diameter:   diam,
				IsFeeder:   diam >= 12,
				Material:   mat,
				Permit:     facID,
				Purpose:    "City of Watsonville potable water main",
				Source:     "City of Watsonville Water Mains GIS",
				GeomJSON:   string(f.Geometry),
			})
		}
	}

	// 2. Soquel Creek Water District Main Replacement Corridors (Aptos / Soquel / Capitola)
	soquelProjects := []struct {
		id    string
		url   string
		title string
		diam  int
	}{
		{"soquel-dr", soquelDrMainURL, "Soquel Dr Cast Iron Main Replacement", 12},
		{"soquel-cliff", soquelCliffDrMainURL, "Cliff Dr Water Main Replacement", 8},
		{"soquel-huntington", soquelHuntingtonDrMainURL, "Huntington Dr Transmission Main Replacement", 12},
		{"soquel-standrews", soquelStAndrewsMainURL, "St. Andrews Dr Water Main Replacement", 8},
	}
	for _, sp := range soquelProjects {
		p2 := url.Values{}
		p2.Set("where", "1=1")
		p2.Set("outFields", "*")
		p2.Set("outSR", "4326")
		p2.Set("f", "geojson")
		fc, err := r.queryArcGISGeoJSON(ctx, sp.url, p2)
		if err != nil {
			continue
		}
		for i, f := range fc.Features {
			if len(f.Geometry) == 0 || string(f.Geometry) == "null" {
				continue
			}
			recs = append(recs, waterMainRecord{
				ID:         fmt.Sprintf("%s-%d", sp.id, i+1),
				PWSID:      "CA4410017",
				Street:     sp.title,
				FromStreet: "Soquel / Aptos (Santa Cruz County)",
				Diameter:   sp.diam,
				IsFeeder:   true,
				Material:   "Replacement Water Main",
				Purpose:    "Soquel Creek Water District potable water main replacement corridor",
				Source:     "Soquel Creek Water District Capital Projects GIS",
				GeomJSON:   string(f.Geometry),
				IsPolygon:  true,
			})
		}
	}

	return r.flushWaterMainsBatch(ctx, recs), nil
}

func (r *Runner) ingestHollisterWaterMains(ctx context.Context) (int, error) {
	const pageSize = 2000
	offset := 0
	stored := 0

	for {
		params := url.Values{}
		params.Set("where", "DIAMETER >= 6")
		params.Set("outFields", "OBJECTID,DIAMETER,MATERIAL,WATERTYPE")
		params.Set("outSR", "4326")
		params.Set("geometryPrecision", "5")
		params.Set("resultOffset", strconv.Itoa(offset))
		params.Set("resultRecordCount", strconv.Itoa(pageSize))
		params.Set("f", "geojson")

		fc, err := r.queryArcGISGeoJSON(ctx, hollisterWaterMainsURL, params)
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
			wt := strings.ToLower(envPropStr(f.Properties, "WATERTYPE"))
			if strings.Contains(wt, "reclaim") || strings.Contains(wt, "recycl") || strings.Contains(wt, "raw") {
				continue
			}
			oid := propInt(f.Properties, "OBJECTID")
			if oid == 0 {
				continue
			}
			diam := propInt(f.Properties, "DIAMETER")
			mat := expandMaterialCode(envPropStr(f.Properties, "MATERIAL"))
			recs = append(recs, waterMainRecord{
				ID:         fmt.Sprintf("hollister-%d", oid),
				PWSID:      "CA3510001",
				Street:     fmt.Sprintf("Hollister %d\" Water Main", diam),
				FromStreet: "Hollister (San Benito County)",
				Diameter:   diam,
				IsFeeder:   diam >= 12,
				Material:   mat,
				Purpose:    "City of Hollister potable water distribution main",
				Source:     "City of Hollister / San Benito County Water GIS",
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

func (r *Runner) ingestSolanoTransmissionMains(ctx context.Context) (int, error) {
	const pageSize = 1000
	offset := 0
	stored := 0

	for {
		params := url.Values{}
		params.Set("where", "UPPER(wat_catego)='POTABLE'")
		params.Set("outFields", "objectid,name,pipe_dia,pipe_matrl,pipe_type")
		params.Set("outSR", "4326")
		params.Set("geometryPrecision", "5")
		params.Set("resultOffset", strconv.Itoa(offset))
		params.Set("resultRecordCount", strconv.Itoa(pageSize))
		params.Set("f", "geojson")

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, solanoTransmissionMainURL+"?"+params.Encode(), nil)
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
			return stored, fmt.Errorf("HTTP %d from Solano Main_Water_Conveyance", resp.StatusCode)
		}
		var fc genericGeoJSON
		if err := json.Unmarshal(body, &fc); err != nil {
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
			oid := propInt(f.Properties, "objectid")
			if oid == 0 {
				continue
			}
			name := envPropStr(f.Properties, "name")
			if strings.Contains(strings.ToLower(name), "removed") || strings.Contains(strings.ToLower(name), "abandon") {
				continue
			}
			if name == "" {
				name = "Solano Potable Transmission Main"
			}
			diam := propInt(f.Properties, "pipe_dia")
			mat := expandMaterialCode(envPropStr(f.Properties, "pipe_matrl"))
			recs = append(recs, waterMainRecord{
				ID:         fmt.Sprintf("solano-trans-%d", oid),
				PWSID:      "CA4810007",
				Street:     name,
				FromStreet: "Solano County Regional Transmission",
				Diameter:   diam,
				IsFeeder:   diam == 0 || diam >= 12,
				Material:   mat,
				Purpose:    "Solano County potable water transmission main",
				Source:     "Solano County DoIT GIS (Main Water Conveyance)",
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
