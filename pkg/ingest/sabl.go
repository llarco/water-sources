package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
)

const sablFeatureServerQueryURL = "https://gispublic.waterboards.ca.gov/portalserver/rest/services/Drinking_Water/California_Drinking_Water_System_Area_Boundaries/FeatureServer/0/query"

type sablGeoJSON struct {
	Features []struct {
		Geometry   json.RawMessage `json:"geometry"`
		Properties struct {
			SABLPWSID        string  `json:"SABL_PWSID"`
			WaterSystemNo    string  `json:"WATER_SYSTEM_NUMBER"`
			WaterSystemName  string  `json:"WATER_SYSTEM_NAME"`
			BoundaryType     string  `json:"BOUNDARY_TYPE"`
			VerifiedStatus   string  `json:"VERIFIED_STATUS"`
			County           string  `json:"COUNTY"`
			Population       float64 `json:"POPULATION"`
			ServiceConns     float64 `json:"SERVICE_CONNECTIONS"`
			RegulatingAgency string  `json:"REGULATING_AGENCY"`
			FederalClass     string  `json:"FEDERAL_CLASSIFICATION"`
			StateClass       string  `json:"STATE_CLASSIFICATION"`
			ActivityStatus   string  `json:"ACTIVITY_STATUS_CD"`
			OwnerTypeCode    string  `json:"OWNER_TYPE_CODE"`
			AddrLineOne      string  `json:"ADDR_LINE_ONE_TXT"`
			AddrLineTwo      string  `json:"ADDR_LINE_TWO_TXT"`
			AddrCity         string  `json:"ADDRESS_CITY_NAME"`
			AddrZip          string  `json:"ADDRESS_ZIP_CODE"`
			Phone            string  `json:"AC_PHONE_NUMBER"`
			Email            string  `json:"AC_EMAIL"`
		} `json:"properties"`
	} `json:"features"`
}

func buildSABLWhereClause(counties []string) string {
	if len(counties) == 0 {
		return "1=1"
	}
	quoted := make([]string, 0, len(counties))
	for _, c := range counties {
		quoted = append(quoted, "'"+strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(c)), "'", "''")+"'")
	}
	return fmt.Sprintf("UPPER(COUNTY) IN (%s)", strings.Join(quoted, ","))
}

// ingestSABL downloads SWRCB System Area Boundary Layer (SABL) polygons via ArcGIS REST
// GeoJSON pagination and loads them into PostGIS `service_boundaries`.
func (r *Runner) ingestSABL(ctx context.Context, counties []string) (int, error) {
	where := buildSABLWhereClause(counties)
	const pageSize = 200
	offset := 0

	// Stage into a transaction-safe clean replacement for the target counties.
	if len(counties) == 0 {
		if _, err := r.pool.Exec(ctx, `TRUNCATE TABLE service_boundaries RESTART IDENTITY`); err != nil {
			return 0, err
		}
	} else {
		if _, err := r.pool.Exec(ctx, `DELETE FROM service_boundaries WHERE UPPER(county) = ANY($1)`, counties); err != nil {
			return 0, err
		}
	}

	totalInserted := 0
	for {
		params := url.Values{}
		params.Set("where", where)
		params.Set("orderByFields", "OBJECTID_1")
		params.Set("outFields", "SABL_PWSID,WATER_SYSTEM_NUMBER,WATER_SYSTEM_NAME,BOUNDARY_TYPE,VERIFIED_STATUS,COUNTY,POPULATION,SERVICE_CONNECTIONS,REGULATING_AGENCY,FEDERAL_CLASSIFICATION,STATE_CLASSIFICATION,ACTIVITY_STATUS_CD,OWNER_TYPE_CODE,ADDR_LINE_ONE_TXT,ADDR_LINE_TWO_TXT,ADDRESS_CITY_NAME,ADDRESS_ZIP_CODE,AC_PHONE_NUMBER,AC_EMAIL")
		params.Set("outSR", "4326")
		params.Set("f", "geojson")
		params.Set("resultOffset", fmt.Sprintf("%d", offset))
		params.Set("resultRecordCount", fmt.Sprintf("%d", pageSize))

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, sablFeatureServerQueryURL+"?"+params.Encode(), nil)
		if err != nil {
			return totalInserted, err
		}
		req.Header.Set("User-Agent", "water-sources-ingestor/1.0")

		resp, err := r.client.Do(req)
		if err != nil {
			return totalInserted, fmt.Errorf("fetch SABL offset %d: %w", offset, err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return totalInserted, fmt.Errorf("read SABL offset %d: %w", offset, err)
		}
		if resp.StatusCode != http.StatusOK {
			return totalInserted, fmt.Errorf("SABL HTTP %d: %s", resp.StatusCode, string(body[:min(len(body), 300)]))
		}

		var fc sablGeoJSON
		if err := json.Unmarshal(body, &fc); err != nil {
			return totalInserted, fmt.Errorf("decode SABL GeoJSON at offset %d: %w", offset, err)
		}
		if len(fc.Features) == 0 {
			break
		}

		for _, feat := range fc.Features {
			pwsid := strings.TrimSpace(feat.Properties.SABLPWSID)
			if pwsid == "" {
				pwsid = strings.TrimSpace(feat.Properties.WaterSystemNo)
			}
			if pwsid == "" || len(feat.Geometry) == 0 || string(feat.Geometry) == "null" {
				continue
			}
			name := strings.TrimSpace(feat.Properties.WaterSystemName)
			if name == "" {
				name = pwsid
			}
			county := strings.ToUpper(strings.TrimSpace(feat.Properties.County))
			btype := strings.TrimSpace(feat.Properties.BoundaryType)
			verified := strings.TrimSpace(feat.Properties.VerifiedStatus)

			_, err := r.pool.Exec(ctx, `
				INSERT INTO service_boundaries (
					pwsid, water_system_name, boundary_type, verified_status, county, area_sq_m, geom
				)
				SELECT
					$1, $2, $3, $4, $5,
					ST_Area(g::geography),
					g
				FROM (
					SELECT ST_Multi(ST_CollectionExtract(ST_MakeValid(ST_SetSRID(ST_GeomFromGeoJSON($6), 4326)), 3)) AS g
				) sub
				WHERE NOT ST_IsEmpty(g)
			`, pwsid, name, btype, verified, county, string(feat.Geometry))
			if err != nil {
				log.Printf("[ingest/sabl] skipping invalid geometry for %s (%s): %v", pwsid, name, err)
				continue
			}
			totalInserted++

			// Also ensure water_systems has a row and contact info from SABL.
			addr := formatAddress(
				feat.Properties.AddrLineOne,
				feat.Properties.AddrLineTwo,
				feat.Properties.AddrCity,
				feat.Properties.AddrZip,
			)
			phone := strings.TrimSpace(feat.Properties.Phone)
			email := strings.TrimSpace(feat.Properties.Email)
			actStatus := strings.TrimSpace(feat.Properties.ActivityStatus)
			if actStatus == "" {
				actStatus = "A"
			}
			_, _ = r.pool.Exec(ctx, `
				INSERT INTO water_systems (
					pwsid, name, county, city, regulating_agency,
					federal_type, state_type, activity_status, owner_type,
					population, service_connections, address, phone, email
				) VALUES (
					$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
				)
				ON CONFLICT (pwsid) DO UPDATE SET
					address = CASE WHEN EXCLUDED.address <> '' THEN EXCLUDED.address ELSE water_systems.address END,
					phone = CASE WHEN EXCLUDED.phone <> '' THEN EXCLUDED.phone ELSE water_systems.phone END,
					email = CASE WHEN EXCLUDED.email <> '' THEN EXCLUDED.email ELSE water_systems.email END,
					updated_at = NOW()
			`, pwsid, name, county, strings.TrimSpace(feat.Properties.AddrCity),
				strings.TrimSpace(feat.Properties.RegulatingAgency),
				strings.TrimSpace(feat.Properties.FederalClass),
				strings.TrimSpace(feat.Properties.StateClass),
				actStatus,
				strings.TrimSpace(feat.Properties.OwnerTypeCode),
				int(feat.Properties.Population),
				int(feat.Properties.ServiceConns),
				addr, phone, email)
		}

		log.Printf("[ingest/sabl] fetched %d features (total=%d)", len(fc.Features), totalInserted)
		if len(fc.Features) < pageSize {
			break
		}
		offset += pageSize
	}

	return totalInserted, nil
}

func formatAddress(l1, l2, city, zip string) string {
	parts := []string{}
	for _, s := range []string{l1, l2} {
		s = strings.TrimSpace(s)
		if s != "" {
			parts = append(parts, s)
		}
	}
	cityZip := strings.TrimSpace(strings.TrimSpace(city) + " " + strings.TrimSpace(zip))
	if cityZip != "" {
		parts = append(parts, cityZip)
	}
	return strings.Join(parts, ", ")
}
