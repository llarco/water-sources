package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

const (
	epaNPLBoundariesURL = "https://services.arcgis.com/cJ9YHowT8TU7DUyn/arcgis/rest/services/FAC_Superfund_Site_Boundaries_EPA_Public/FeatureServer/0/query"
	dtscEnviroStorURL   = "https://services3.arcgis.com/Oy2JTCD10wkoelxS/arcgis/rest/services/Envirostor_Public_Data_Export/FeatureServer/0/query"
	usaceFUDSURL        = "https://services7.arcgis.com/n1YM8pTrFmm7L4hs/arcgis/rest/services/fuds/FeatureServer/4/query"
	epaPFASFederalURL   = "https://services.arcgis.com/cJ9YHowT8TU7DUyn/arcgis/rest/services/PFAS_Analytic_Tools_Layers/FeatureServer/13/query"
	epaUCMRPFASURL      = "https://services.arcgis.com/cJ9YHowT8TU7DUyn/arcgis/rest/services/PFAS_Analytic_Tools_Layers/FeatureServer/1/query"
	swrcbGAMAPFASURL    = "https://gispublic.waterboards.ca.gov/portalserver/rest/services/GAMA/PFAS_Data_Release_2023/MapServer/3/query"
)

type envGeoJSONFeature struct {
	Type       string          `json:"type"`
	Geometry   json.RawMessage `json:"geometry"`
	Properties map[string]any  `json:"properties"`
}

type envGeoJSONCollection struct {
	Type                  string              `json:"type"`
	Features              []envGeoJSONFeature `json:"features"`
	ExceededTransferLimit bool                `json:"exceededTransferLimit"`
}

// IngestEnvironmentalAndPFAS loads public EPA Superfund NPL boundaries, DTSC EnviroStor
// military/Superfund sites, USACE FUDS polygons, EPA DoD/Federal PFAS sites, EPA UCMR
// drinking-water PFAS detections, and SWRCB GAMA PFAS groundwater study wells for the Bay Area.
func (r *Runner) IngestEnvironmentalAndPFAS(ctx context.Context) (int, int, error) {
	siteCount := 0
	pfasCount := 0
	var errs []string

	if n, err := r.ingestEPANPLSuperfund(ctx); err != nil {
		log.Printf("[ingest] WARN: EPA NPL Superfund failed: %v", err)
		errs = append(errs, fmt.Sprintf("epa_npl: %v", err))
	} else {
		log.Printf("[ingest] loaded %d EPA NPL Superfund polygon sites", n)
		siteCount += n
	}

	if n, err := r.ingestDTSCEnviroStor(ctx); err != nil {
		log.Printf("[ingest] WARN: DTSC EnviroStor failed: %v", err)
		errs = append(errs, fmt.Sprintf("dtsc_envirostor: %v", err))
	} else {
		log.Printf("[ingest] loaded %d DTSC EnviroStor military & Superfund sites", n)
		siteCount += n
	}

	if n, err := r.ingestUSACEFUDS(ctx); err != nil {
		log.Printf("[ingest] WARN: USACE FUDS failed: %v", err)
		errs = append(errs, fmt.Sprintf("usace_fuds: %v", err))
	} else {
		log.Printf("[ingest] loaded %d USACE FUDS defense site polygons", n)
		siteCount += n
	}

	if n, err := r.ingestEPAFederalPFAS(ctx); err != nil {
		log.Printf("[ingest] WARN: EPA Federal/Military PFAS failed: %v", err)
		errs = append(errs, fmt.Sprintf("epa_federal_pfas: %v", err))
	} else {
		log.Printf("[ingest] loaded %d EPA Federal/Military PFAS sites", n)
		siteCount += n
	}

	if n, err := r.ingestEPAUCMRPFAS(ctx); err != nil {
		log.Printf("[ingest] WARN: EPA UCMR drinking water PFAS failed: %v", err)
		errs = append(errs, fmt.Sprintf("epa_ucmr: %v", err))
	} else {
		log.Printf("[ingest] loaded %d EPA UCMR drinking-water PFAS detections", n)
		pfasCount += n
	}

	if n, err := r.ingestSWRCBGAMAPFAS(ctx); err != nil {
		log.Printf("[ingest] WARN: SWRCB GAMA PFAS wells failed: %v", err)
		errs = append(errs, fmt.Sprintf("swrcb_gama_pfas: %v", err))
	} else {
		log.Printf("[ingest] loaded %d SWRCB GAMA PFAS study wells", n)
		pfasCount += n
	}

	if siteCount == 0 && pfasCount == 0 && len(errs) > 0 {
		return 0, 0, fmt.Errorf("all environmental ingests failed: %s", strings.Join(errs, "; "))
	}
	return siteCount, pfasCount, nil
}

func (r *Runner) fetchArcGISGeoJSONAll(ctx context.Context, baseURL string, baseParams url.Values, pageSize int) ([]envGeoJSONFeature, error) {
	if pageSize <= 0 {
		pageSize = 250
	}
	var all []envGeoJSONFeature
	offset := 0
	for {
		q := url.Values{}
		for k, vals := range baseParams {
			q[k] = append([]string(nil), vals...)
		}
		q.Set("f", "geojson")
		q.Set("outSR", "4326")
		q.Set("resultOffset", strconv.Itoa(offset))
		q.Set("resultRecordCount", strconv.Itoa(pageSize))

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"?"+q.Encode(), nil)
		if err != nil {
			return all, err
		}
		req.Header.Set("User-Agent", "water-sources-ingest/1.0")
		resp, err := r.client.Do(req)
		if err != nil {
			return all, err
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return all, err
		}
		if resp.StatusCode != http.StatusOK {
			return all, fmt.Errorf("HTTP %d from %s: %.200s", resp.StatusCode, baseURL, string(body))
		}
		var fc envGeoJSONCollection
		if err := json.Unmarshal(body, &fc); err != nil {
			return all, fmt.Errorf("decode geojson: %w", err)
		}
		if len(fc.Features) == 0 {
			break
		}
		all = append(all, fc.Features...)
		if !fc.ExceededTransferLimit && len(fc.Features) < pageSize {
			break
		}
		offset += len(fc.Features)
		if offset > 10000 {
			break
		}
	}
	return all, nil
}

func (r *Runner) upsertEnvSite(ctx context.Context,
	siteKey, source, category, externalID, name, agency, county, city, status string,
	isActive, isFederal bool,
	affectedMedia, contaminants, pfasPresence string,
	pfoaMax, pfosMax *float64,
	reportURL, description string,
	geomJSON []byte,
) error {
	if len(geomJSON) == 0 || string(geomJSON) == "null" {
		return nil
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO environmental_sites (
			site_key, source, category, external_id, name, agency, county, city, status,
			is_active, is_federal, affected_media, contaminants, pfas_presence,
			pfoa_max_ppt, pfos_max_ppt, report_url, description, geom, centroid
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9,
			$10, $11, $12, $13, $14,
			$15, $16, $17, $18,
			ST_MakeValid(ST_SetSRID(ST_GeomFromGeoJSON($19), 4326)),
			ST_PointOnSurface(ST_MakeValid(ST_SetSRID(ST_GeomFromGeoJSON($19), 4326)))
		)
		ON CONFLICT (site_key) DO UPDATE SET
			source = EXCLUDED.source,
			category = EXCLUDED.category,
			external_id = EXCLUDED.external_id,
			name = EXCLUDED.name,
			agency = EXCLUDED.agency,
			county = EXCLUDED.county,
			city = EXCLUDED.city,
			status = EXCLUDED.status,
			is_active = EXCLUDED.is_active,
			is_federal = EXCLUDED.is_federal,
			affected_media = EXCLUDED.affected_media,
			contaminants = EXCLUDED.contaminants,
			pfas_presence = EXCLUDED.pfas_presence,
			pfoa_max_ppt = EXCLUDED.pfoa_max_ppt,
			pfos_max_ppt = EXCLUDED.pfos_max_ppt,
			report_url = EXCLUDED.report_url,
			description = EXCLUDED.description,
			geom = EXCLUDED.geom,
			centroid = EXCLUDED.centroid
	`, siteKey, source, category, externalID, name, agency, county, city, status,
		isActive, isFederal, affectedMedia, contaminants, pfasPresence,
		pfoaMax, pfosMax, reportURL, description, string(geomJSON))
	return err
}

const coveredCountiesSQL = "('SAN FRANCISCO','SAN MATEO','SANTA CLARA','ALAMEDA','CONTRA COSTA','MARIN','SONOMA','NAPA','SOLANO','SACRAMENTO','YOLO','PLACER','EL DORADO','SAN JOAQUIN','STANISLAUS','SANTA CRUZ','MONTEREY','SAN BENITO')"

const coveredBBoxEnvelope = "-123.55,35.75,-119.85,39.35"

func (r *Runner) ingestEPANPLSuperfund(ctx context.Context) (int, error) {
	params := url.Values{}
	params.Set("where", "STATE_CODE='CA' AND UPPER(COUNTY) IN "+coveredCountiesSQL)
	params.Set("outFields", "OBJECTID,EPA_ID,SITE_NAME,NPL_STATUS_CODE,FEDERAL_FACILITY_DETER_CODE,COUNTY,CITY_NAME,URL_ALIAS_TXT,SITE_FEATURE_DESCRIPTION")
	params.Set("geometryPrecision", "5")

	feats, err := r.fetchArcGISGeoJSONAll(ctx, epaNPLBoundariesURL, params, 100)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, f := range feats {
		p := f.Properties
		epaID := envPropStr(p, "EPA_ID")
		name := envPropStr(p, "SITE_NAME")
		if name == "" {
			continue
		}
		oid := envPropStr(p, "OBJECTID")
		key := "epa-npl:" + epaID
		if epaID == "" {
			key = "epa-npl:" + oid
		}
		statusCode := strings.ToUpper(envPropStr(p, "NPL_STATUS_CODE"))
		status, active := decodeNPLStatus(statusCode)
		isFed := strings.EqualFold(envPropStr(p, "FEDERAL_FACILITY_DETER_CODE"), "Y")
		agency := "U.S. EPA Superfund"
		if isFed {
			agency = "Federal Facility / U.S. EPA Superfund"
		}
		reportURL := envPropStr(p, "URL_ALIAS_TXT")
		if reportURL == "" && epaID != "" {
			reportURL = "https://cumulis.epa.gov/supercpad/cursites/csitinfo.cfm?id=" + url.QueryEscape(epaID)
		}
		desc := envPropStr(p, "SITE_FEATURE_DESCRIPTION")
		if desc == "" {
			if isFed {
				desc = "U.S. EPA National Priorities List (NPL) Federal Facility Superfund site boundary."
			} else {
				desc = "U.S. EPA National Priorities List (NPL) Superfund site boundary."
			}
		}

		if err := r.upsertEnvSite(
			ctx, key, "epa_superfund", "superfund", epaID, name, agency,
			strings.ToUpper(envPropStr(p, "COUNTY")), envPropStr(p, "CITY_NAME"),
			status, active, isFed, "Groundwater / Soil (Superfund NPL)", "", "",
			nil, nil, reportURL, desc, f.Geometry,
		); err != nil {
			log.Printf("[ingest] WARN: upsert EPA NPL %s: %v", key, err)
			continue
		}
		count++
	}
	return count, nil
}

func (r *Runner) ingestDTSCEnviroStor(ctx context.Context) (int, error) {
	where := "UPPER(county) IN " + coveredCountiesSQL + " " +
		"AND (site_type IN ('Federal Superfund','Military Evaluation','Military Cleanup') " +
		"OR UPPER(project_name) LIKE '%PRESIDIO%' " +
		"OR UPPER(project_name) LIKE '%TREASURE ISLAND%' " +
		"OR UPPER(project_name) LIKE '%HUNTERS POINT%' " +
		"OR UPPER(project_name) LIKE '%ALAMEDA NAS%' " +
		"OR UPPER(project_name) LIKE '%ALAMEDA NAVY%' " +
		"OR UPPER(project_name) LIKE '%ALAMEDA POINT%' " +
		"OR UPPER(project_name) LIKE '%MOFFETT%' " +
		"OR UPPER(project_name) LIKE '%MARE ISL%' " +
		"OR UPPER(project_name) LIKE '%CONCORD NAVAL%' " +
		"OR UPPER(project_name) LIKE '%TRAVIS%' " +
		"OR UPPER(project_name) LIKE '%HAMILTON%' " +
		"OR UPPER(project_name) LIKE '%OAKLAND ARMY%' " +
		"OR UPPER(project_name) LIKE '%FORT ORD%' " +
		"OR UPPER(project_name) LIKE '%MCCLELLAN%' " +
		"OR UPPER(project_name) LIKE '%MATHER%' " +
		"OR UPPER(project_name) LIKE '%SACRAMENTO ARMY%' " +
		"OR UPPER(project_name) LIKE '%SHARPE%' " +
		"OR UPPER(project_name) LIKE '%TRACY DEFENSE%' " +
		"OR UPPER(project_name) LIKE '%ROUGH AND READY%')"

	params := url.Values{}
	params.Set("where", where)
	params.Set("outFields", "envirostor_id,project_name,city,county,site_type,lead_agency,status,past_uses,potential_media_affected,potential_coc,confirmed_coc,latitude,longitude")

	feats, err := r.fetchArcGISGeoJSONAll(ctx, dtscEnviroStorURL, params, 250)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, f := range feats {
		p := f.Properties
		eid := envPropStr(p, "envirostor_id")
		name := envPropStr(p, "project_name")
		if eid == "" || name == "" {
			continue
		}
		geom := f.Geometry
		if len(geom) == 0 || string(geom) == "null" {
			lat, ok1 := propFloat(p, "latitude")
			lon, ok2 := propFloat(p, "longitude")
			if !ok1 || !ok2 || lat == 0 || lon == 0 {
				continue
			}
			geom, _ = json.Marshal(map[string]any{
				"type":        "Point",
				"coordinates": []float64{lon, lat},
			})
		}
		siteType := envPropStr(p, "site_type")
		status := envPropStr(p, "status")
		active := isEnviroStorActive(status)
		isFed := strings.Contains(strings.ToLower(siteType), "military") ||
			strings.Contains(strings.ToLower(siteType), "federal") ||
			isMilitaryBaseName(name)
		category := "military_cleanup"
		if strings.EqualFold(siteType, "Federal Superfund") && !isMilitaryBaseName(name) {
			category = "superfund"
		}
		media := decodeEnviroStorMedia(envPropStr(p, "potential_media_affected"))
		cocs := cleanEnviroStorList(envPropStr(p, "confirmed_coc"))
		if cocs == "" {
			cocs = cleanEnviroStorList(envPropStr(p, "potential_coc"))
		}
		pastUses := cleanEnviroStorList(envPropStr(p, "past_uses"))
		agency := envPropStr(p, "lead_agency")
		if agency == "" {
			agency = "CA DTSC EnviroStor"
		} else {
			agency = "CA DTSC (" + agency + ")"
		}
		desc := siteType
		if pastUses != "" {
			desc = fmt.Sprintf("%s · Past uses: %s", siteType, pastUses)
		}
		reportURL := "https://www.envirostor.dtsc.ca.gov/public/profile_report?global_id=" + url.QueryEscape(eid)

		if err := r.upsertEnvSite(
			ctx, "envirostor:"+eid, "dtsc_envirostor", category, eid, name, agency,
			strings.ToUpper(envPropStr(p, "county")), envPropStr(p, "city"),
			status, active, isFed, media, cocs, "",
			nil, nil, reportURL, desc, geom,
		); err != nil {
			log.Printf("[ingest] WARN: upsert EnviroStor %s: %v", eid, err)
			continue
		}
		count++
	}
	return count, nil
}

func (r *Runner) ingestUSACEFUDS(ctx context.Context) (int, error) {
	params := url.Values{}
	params.Set("where", "STATE='CA' AND UPPER(COUNTY) IN "+coveredCountiesSQL)
	params.Set("outFields", "FUDSUNIQUEPROPERTYNUMBER,FEATURENAME,CLOSESTCITY,COUNTY,CURRENTOWNER,STATUS,HASPROJECTS,NOFURTHERACTION,FEATUREDESCRIPTION,EMSMGMTACTIONPLANLINK")
	params.Set("geometryPrecision", "5")

	feats, err := r.fetchArcGISGeoJSONAll(ctx, usaceFUDSURL, params, 100)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, f := range feats {
		p := f.Properties
		propNo := envPropStr(p, "FUDSUNIQUEPROPERTYNUMBER")
		name := envPropStr(p, "FEATURENAME")
		if propNo == "" || name == "" {
			continue
		}
		rawStatus := envPropStr(p, "STATUS")
		hasProj := strings.EqualFold(envPropStr(p, "HASPROJECTS"), "Yes")
		nfa := strings.EqualFold(envPropStr(p, "NOFURTHERACTION"), "Yes")
		status := "Closed / No Further Action"
		active := false
		if strings.EqualFold(rawStatus, "hasProjects") || (hasProj && !nfa && !strings.EqualFold(rawStatus, "allCloseout")) {
			status = "Active USACE FUDS Remediation"
			active = true
		} else if strings.EqualFold(rawStatus, "allCloseout") {
			status = "Closeout Complete (FUDS)"
		} else if rawStatus != "" {
			status = rawStatus
		}
		owner := envPropStr(p, "CURRENTOWNER")
		desc := envPropStr(p, "FEATUREDESCRIPTION")
		if desc == "" {
			desc = "U.S. Army Corps of Engineers Formerly Used Defense Site (FUDS)."
		}
		if owner != "" {
			desc += " Current owner: " + owner + "."
		}
		reportURL := envPropStr(p, "EMSMGMTACTIONPLANLINK")
		if reportURL == "" || reportURL == "-" {
			reportURL = "https://www.usace.army.mil/Missions/Environmental/Formerly-Used-Defense-Sites/"
		}

		if err := r.upsertEnvSite(
			ctx, "fuds:"+propNo, "usace_fuds", "fuds", propNo, name, "U.S. Army Corps of Engineers (FUDS)",
			strings.ToUpper(envPropStr(p, "COUNTY")), envPropStr(p, "CLOSESTCITY"),
			status, active, true, "Soil / Groundwater / Former Defense Property", "", "",
			nil, nil, reportURL, desc, f.Geometry,
		); err != nil {
			log.Printf("[ingest] WARN: upsert FUDS %s: %v", propNo, err)
			continue
		}
		count++
	}
	return count, nil
}

func (r *Runner) ingestEPAFederalPFAS(ctx context.Context) (int, error) {
	params := url.Values{}
	params.Set("where", "1=1")
	params.Set("geometry", coveredBBoxEnvelope)
	params.Set("geometryType", "esriGeometryEnvelope")
	params.Set("inSR", "4326")
	params.Set("spatialRel", "esriSpatialRelIntersects")
	params.Set("outFields", "OBJECTID,F_Site_Name,Federal_Agency,PFAS_Presence,Link,Property_Type,Federal_Facility_ID,DoW_Reported_Cleanup_Status,PFOA_Maximum_Detected_in_Groundwater__ppt_,PFOS_Maximum_Detected_in_Groundwater__ppt_,Latitude,Longitude")

	feats, err := r.fetchArcGISGeoJSONAll(ctx, epaPFASFederalURL, params, 100)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, f := range feats {
		p := f.Properties
		name := envPropStr(p, "F_Site_Name")
		if name == "" {
			continue
		}
		oid := envPropStr(p, "OBJECTID")
		ffid := envPropStr(p, "Federal_Facility_ID")
		if ffid == "-" {
			ffid = ""
		}
		agency := envPropStr(p, "Federal_Agency")
		if agency == "" {
			agency = "Federal / DoD"
		} else {
			agency = "DoD / " + agency + " (EPA PFAS)"
		}
		presence := envPropStr(p, "PFAS_Presence")
		status := envPropStr(p, "DoW_Reported_Cleanup_Status")
		if status == "" || status == "-" {
			if presence != "" {
				status = "PFAS " + presence
			} else {
				status = "Under Evaluation"
			}
		}
		active := !strings.Contains(strings.ToLower(status), "no further action")
		var pfoaPtr, pfosPtr *float64
		if v, ok := propFloat(p, "PFOA_Maximum_Detected_in_Groundwater__ppt_"); ok && v > 0 {
			pfoaPtr = &v
		}
		if v, ok := propFloat(p, "PFOS_Maximum_Detected_in_Groundwater__ppt_"); ok && v > 0 {
			pfosPtr = &v
		}
		var contamParts []string
		if presence != "" {
			contamParts = append(contamParts, "PFAS: "+presence)
		}
		if pfoaPtr != nil {
			contamParts = append(contamParts, fmt.Sprintf("Groundwater PFOA max %.0f ppt", *pfoaPtr))
		}
		if pfosPtr != nil {
			contamParts = append(contamParts, fmt.Sprintf("Groundwater PFOS max %.0f ppt", *pfosPtr))
		}
		reportURL := envPropStr(p, "Link")
		if reportURL == "-" {
			reportURL = "https://echo.epa.gov/trends/pfas-tools"
		}
		propType := envPropStr(p, "Property_Type")
		desc := "U.S. EPA PFAS Analytic Tools Federal/DoD Installation record."
		if propType != "" && propType != "-" {
			desc = fmt.Sprintf("Federal %s installation tracked in EPA PFAS Analytic Tools (%s).", propType, status)
		}

		if err := r.upsertEnvSite(
			ctx, "epa-pfas-fed:"+oid, "epa_pfas_federal", "federal_pfas", ffid, name, agency,
			"", "", status, active, true, "Groundwater (PFAS Investigation)",
			strings.Join(contamParts, " · "), presence, pfoaPtr, pfosPtr, reportURL, desc, f.Geometry,
		); err != nil {
			log.Printf("[ingest] WARN: upsert EPA Federal PFAS %s: %v", oid, err)
			continue
		}
		count++
	}
	return count, nil
}

func (r *Runner) ingestEPAUCMRPFAS(ctx context.Context) (int, error) {
	// Load known Bay Area PWSIDs so we only ingest drinking water PFAS detections
	// belonging to systems in our Bay Area scope.
	knownPWSIDs := map[string]bool{}
	rows, err := r.pool.Query(ctx, `SELECT pwsid FROM water_systems`)
	if err == nil {
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				knownPWSIDs[strings.TrimSpace(id)] = true
			}
		}
		rows.Close()
	}

	params := url.Values{}
	params.Set("where", "Result_At_or_Above_UCMR_MRL='Yes'")
	params.Set("geometry", coveredBBoxEnvelope)
	params.Set("geometryType", "esriGeometryEnvelope")
	params.Set("inSR", "4326")
	params.Set("spatialRel", "esriSpatialRelIntersects")
	params.Set("outFields", "OBJECTID,F_PWS_ID,PWS_Name,Facility_Name,Sample_Point_Name,Facility_Water_Type,Contaminant,Analytical_Result_Value__ng_L_,Minimum_Reporting_Level__ng_L_,Result_Above_HBSL,Collection_Date,UCMR_Cycle")

	feats, err := r.fetchArcGISGeoJSONAll(ctx, epaUCMRPFASURL, params, 250)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, f := range feats {
		p := f.Properties
		pwsid := strings.TrimSpace(envPropStr(p, "F_PWS_ID"))
		if len(knownPWSIDs) > 0 && !knownPWSIDs[pwsid] {
			continue
		}
		oid := envPropStr(p, "OBJECTID")
		var resVal, mrlVal *float64
		if v, ok := propFloat(p, "Analytical_Result_Value__ng_L_"); ok {
			resVal = &v
		}
		if v, ok := propFloat(p, "Minimum_Reporting_Level__ng_L_"); ok {
			mrlVal = &v
		}
		aboveHBSL := strings.EqualFold(envPropStr(p, "Result_Above_HBSL"), "Yes")

		geomStr := string(f.Geometry)
		if len(f.Geometry) == 0 || geomStr == "null" {
			geomStr = ""
		}

		_, err := r.pool.Exec(ctx, `
			INSERT INTO pfas_detections (
				detection_key, source, pwsid, pws_name, facility_name, sample_point_name,
				water_type, contaminant, result_ng_l, mrl_ng_l, above_hbsl,
				collection_date, ucmr_cycle, geom
			) VALUES (
				$1, 'epa_ucmr', $2, $3, $4, $5,
				$6, $7, $8, $9, $10,
				$11, $12,
				CASE WHEN $13 <> '' THEN ST_SetSRID(ST_GeomFromGeoJSON($13), 4326) ELSE NULL END
			)
			ON CONFLICT (detection_key) DO UPDATE SET
				pwsid = EXCLUDED.pwsid,
				pws_name = EXCLUDED.pws_name,
				facility_name = EXCLUDED.facility_name,
				sample_point_name = EXCLUDED.sample_point_name,
				water_type = EXCLUDED.water_type,
				contaminant = EXCLUDED.contaminant,
				result_ng_l = EXCLUDED.result_ng_l,
				mrl_ng_l = EXCLUDED.mrl_ng_l,
				above_hbsl = EXCLUDED.above_hbsl,
				collection_date = EXCLUDED.collection_date,
				ucmr_cycle = EXCLUDED.ucmr_cycle,
				geom = EXCLUDED.geom
		`, "ucmr:"+oid, pwsid, envPropStr(p, "PWS_Name"), envPropStr(p, "Facility_Name"),
			envPropStr(p, "Sample_Point_Name"), envPropStr(p, "Facility_Water_Type"),
			envPropStr(p, "Contaminant"), resVal, mrlVal, aboveHBSL,
			envPropStr(p, "Collection_Date"), envPropStr(p, "UCMR_Cycle"), geomStr)
		if err != nil {
			log.Printf("[ingest] WARN: upsert UCMR %s: %v", oid, err)
			continue
		}
		count++
	}
	return count, nil
}

func (r *Runner) ingestSWRCBGAMAPFAS(ctx context.Context) (int, error) {
	params := url.Values{}
	params.Set("where", "1=1")
	params.Set("geometry", coveredBBoxEnvelope)
	params.Set("geometryType", "esriGeometryEnvelope")
	params.Set("inSR", "4326")
	params.Set("spatialRel", "esriSpatialRelIntersects")
	params.Set("outFields", "FID,GAMA_ID,GAMA_study,Site_type,GAMA_PBP_n,Classified,Well_depth,Latitude,Longitude")

	feats, err := r.fetchArcGISGeoJSONAll(ctx, swrcbGAMAPFASURL, params, 200)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, f := range feats {
		p := f.Properties
		gid := envPropStr(p, "GAMA_ID")
		if gid == "" {
			gid = envPropStr(p, "FID")
		}
		geomStr := string(f.Geometry)
		if len(f.Geometry) == 0 || geomStr == "null" {
			continue
		}
		siteType := envPropStr(p, "Site_type")
		if cls := envPropStr(p, "Classified"); cls != "" {
			siteType = cls
		}
		study := envPropStr(p, "GAMA_PBP_n")
		if study == "" {
			study = envPropStr(p, "GAMA_study")
		}
		depth := envPropStr(p, "Well_depth")
		samplePt := gid
		if depth != "" && depth != "0" {
			samplePt = fmt.Sprintf("%s (depth %s ft)", gid, depth)
		}

		_, err := r.pool.Exec(ctx, `
			INSERT INTO pfas_detections (
				detection_key, source, pwsid, pws_name, facility_name, sample_point_name,
				water_type, contaminant, result_ng_l, mrl_ng_l, above_hbsl,
				collection_date, ucmr_cycle, geom
			) VALUES (
				$1, 'swrcb_gama_pfas', '', $2, $3, $4,
				$5, 'PFAS Study Well (SWRCB GAMA)', NULL, NULL, FALSE,
				'2023 Data Release', 'SWRCB GAMA PFAS',
				ST_SetSRID(ST_GeomFromGeoJSON($6), 4326)
			)
			ON CONFLICT (detection_key) DO UPDATE SET
				pws_name = EXCLUDED.pws_name,
				facility_name = EXCLUDED.facility_name,
				sample_point_name = EXCLUDED.sample_point_name,
				water_type = EXCLUDED.water_type,
				geom = EXCLUDED.geom
		`, "gama-pfas:"+gid, study, "SWRCB GAMA PFAS Well", samplePt, siteType, geomStr)
		if err != nil {
			log.Printf("[ingest] WARN: upsert GAMA PFAS %s: %v", gid, err)
			continue
		}
		count++
	}
	return count, nil
}

func envPropStr(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return strings.TrimSpace(fmt.Sprintf("%v", t))
	}
}

func propFloat(m map[string]any, key string) (float64, bool) {
	v, ok := m[key]
	if !ok || v == nil {
		return 0, false
	}
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case string:
		s := strings.TrimSpace(strings.ReplaceAll(t, ",", ""))
		if s == "" || s == "-" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func decodeNPLStatus(code string) (string, bool) {
	switch code {
	case "F":
		return "Final NPL Superfund (Active)", true
	case "P":
		return "Proposed NPL Superfund", true
	case "A":
		return "Superfund Alternative (Active)", true
	case "D":
		return "Deleted from NPL (Remediation Completed)", false
	case "R":
		return "Removed from Proposed NPL", false
	default:
		if code == "" {
			return "EPA Superfund Site", true
		}
		return "EPA Superfund (" + code + ")", true
	}
}

func isEnviroStorActive(status string) bool {
	s := strings.ToLower(strings.TrimSpace(status))
	if s == "" {
		return true
	}
	for _, closed := range []string{"no further action", "certified", "inactive", "no action required"} {
		if strings.Contains(s, closed) {
			return false
		}
	}
	return true
}

func isMilitaryBaseName(name string) bool {
	u := strings.ToUpper(name)
	for _, kw := range []string{
		"PRESIDIO", "TREASURE ISLAND", "HUNTERS POINT", "ALAMEDA NAS", "ALAMEDA NAVY",
		"MOFFETT", "MARE ISL", "CONCORD NAVAL", "TRAVIS", "HAMILTON", "OAKLAND ARMY",
		"FORT ORD", "MCCLELLAN", "MATHER", "SACRAMENTO ARMY", "SHARPE", "TRACY DEFENSE",
		"NAVAL", "AIR FORCE", "ARMY", "MILITARY", "BATTERY", "NIKE",
	} {
		if strings.Contains(u, kw) {
			return true
		}
	}
	return false
}

func decodeEnviroStorMedia(raw string) string {
	if strings.TrimSpace(raw) == "" || strings.EqualFold(strings.TrimSpace(raw), "NONE SPECIFIED") {
		return ""
	}
	codeMap := map[string]string{
		"AQUI":  "Aquifer / Groundwater",
		"SURFW": "Surface Water",
		"SOIL":  "Soil",
		"SED":   "Sediment",
		"SV":    "Soil Vapor",
		"IA":    "Indoor Air",
		"OTH":   "Other Media",
		"GW":    "Groundwater",
		"DW":    "Drinking Water",
	}
	seen := map[string]bool{}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		k := strings.ToUpper(strings.TrimSpace(part))
		if k == "" || k == "NMA" || k == "NONE SPECIFIED" {
			continue
		}
		label := codeMap[k]
		if label == "" {
			label = k
		}
		if !seen[label] {
			seen[label] = true
			out = append(out, label)
		}
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

func cleanEnviroStorList(raw string) string {
	if strings.TrimSpace(raw) == "" || strings.EqualFold(strings.TrimSpace(raw), "NONE SPECIFIED") {
		return ""
	}
	seen := map[string]bool{}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		s := strings.TrimSpace(part)
		if s == "" || strings.EqualFold(s, "NONE SPECIFIED") {
			continue
		}
		key := strings.ToUpper(s)
		if !seen[key] {
			seen[key] = true
			out = append(out, s)
		}
		if len(out) >= 8 {
			break
		}
	}
	return strings.Join(out, ", ")
}
