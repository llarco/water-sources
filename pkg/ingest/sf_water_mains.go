package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const (
	dataSFPermitsURL = "https://data.sfgov.org/resource/b6tj-gt35.json"
	dataSFStreetsURL = "https://data.sfgov.org/resource/3psu-pn9h.json"
)

var (
	reDiameter = regexp.MustCompile(`(?i)\b(6|8|10|12|16|18|20|24|30|36|42|44|48|54|60)\s*(?:-|\s)?(?:in(?:ch(?:es)?)?|")`)
)

type sfPermitAgg struct {
	CNN            string
	StreetName     string
	FromStreet     string
	ToStreet       string
	DiameterInches int
	IsFeeder       bool
	Material       string
	LatestPermit   string
	LatestDate     string
	Purpose        string
	Count          int
}

func extractPipeDetails(purpose string) (diameter int, material string, isFeeder bool) {
	up := strings.ToUpper(purpose)
	if m := reDiameter.FindStringSubmatch(purpose); len(m) >= 2 {
		if d, err := strconv.Atoi(m[1]); err == nil {
			diameter = d
		}
	}
	switch {
	case strings.Contains(up, "ERDIP") || strings.Contains(up, "EARTHQUAKE RESISTANT"):
		material = "Earthquake-Resistant Ductile Iron (ERDIP)"
	case strings.Contains(up, "DUCTILE IRON") || strings.Contains(up, " DIP"):
		material = "Ductile Iron (DIP)"
	case strings.Contains(up, "WELDED STEEL") || strings.Contains(up, "STEEL"):
		material = "Steel"
	case strings.Contains(up, "CAST IRON"):
		material = "Cast Iron"
	case strings.Contains(up, "HDPE"):
		material = "HDPE"
	}
	isFeeder = diameter >= 12 ||
		strings.Contains(up, "FEEDER") ||
		strings.Contains(up, "TRANSMISSION") ||
		strings.Contains(up, "TRUNK")
	return diameter, material, isFeeder
}

// ingestSFWaterMains reconstructs street-level San Francisco water mains from public
// DataSF Street-Use Permits (`b6tj-gt35`) joined on street centerline ID (`cnn`) against
// SF Active & Retired Street Centerlines (`3psu-pn9h`).
func (r *Runner) ingestSFWaterMains(ctx context.Context) (int, error) {
	// 1. Fetch all explicit water main installation/replacement/feeder permits from DataSF.
	aggs := map[string]*sfPermitAgg{}
	const pageSize = 5000
	offset := 0
	for {
		params := url.Values{}
		params.Set("$select", "cnn,streetname,cross_street_1,cross_street_2,permit_number,permit_purpose,approved_date")
		params.Set("$where", "cnn IS NOT NULL AND (upper(permit_purpose) like '%WATER MAIN%' OR upper(permit_purpose) like '%FEEDER MAIN%' OR upper(permit_purpose) like '%DUCTILE IRON%' OR upper(permit_purpose) like '%ERDIP%')")
		params.Set("$order", "approved_date DESC")
		params.Set("$limit", fmt.Sprintf("%d", pageSize))
		params.Set("$offset", fmt.Sprintf("%d", offset))

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, dataSFPermitsURL+"?"+params.Encode(), nil)
		if err != nil {
			return 0, err
		}
		req.Header.Set("User-Agent", "water-sources-ingestor/1.0")
		resp, err := r.client.Do(req)
		if err != nil {
			return 0, fmt.Errorf("fetch DataSF permits offset %d: %w", offset, err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return 0, err
		}
		if resp.StatusCode != http.StatusOK {
			return 0, fmt.Errorf("DataSF permits HTTP %d", resp.StatusCode)
		}

		var rows []struct {
			CNN          string `json:"cnn"`
			StreetName   string `json:"streetname"`
			Cross1       string `json:"cross_street_1"`
			Cross2       string `json:"cross_street_2"`
			PermitNumber string `json:"permit_number"`
			Purpose      string `json:"permit_purpose"`
			ApprovedDate string `json:"approved_date"`
		}
		if err := json.Unmarshal(body, &rows); err != nil {
			return 0, fmt.Errorf("decode DataSF permits: %w", err)
		}
		if len(rows) == 0 {
			break
		}

		for _, row := range rows {
			cnn := strings.TrimSpace(row.CNN)
			if cnn == "" {
				continue
			}
			diam, mat, feeder := extractPipeDetails(row.Purpose)
			dateStr := strings.TrimSpace(row.ApprovedDate)
			if len(dateStr) >= 10 {
				dateStr = dateStr[:10]
			}
			existing, ok := aggs[cnn]
			if !ok {
				aggs[cnn] = &sfPermitAgg{
					CNN:            cnn,
					StreetName:     strings.TrimSpace(row.StreetName),
					FromStreet:     strings.TrimSpace(row.Cross1),
					ToStreet:       strings.TrimSpace(row.Cross2),
					DiameterInches: diam,
					IsFeeder:       feeder,
					Material:       mat,
					LatestPermit:   strings.TrimSpace(row.PermitNumber),
					LatestDate:     dateStr,
					Purpose:        strings.TrimSpace(row.Purpose),
					Count:          1,
				}
				continue
			}
			existing.Count++
			if diam > existing.DiameterInches {
				existing.DiameterInches = diam
			}
			if feeder {
				existing.IsFeeder = true
			}
			if existing.Material == "" && mat != "" {
				existing.Material = mat
			}
			if dateStr > existing.LatestDate {
				existing.LatestDate = dateStr
				existing.LatestPermit = strings.TrimSpace(row.PermitNumber)
				if strings.TrimSpace(row.Purpose) != "" {
					existing.Purpose = strings.TrimSpace(row.Purpose)
				}
			}
		}

		if len(rows) < pageSize {
			break
		}
		offset += pageSize
	}

	log.Printf("[ingest/sf-mains] aggregated %d unique SF street blocks (CNNs) with water main permits", len(aggs))
	if len(aggs) == 0 {
		return 0, nil
	}

	// 2. Fetch SF Street Centerlines (`3psu-pn9h`) and join exact LineString geometry on `cnn`.
	inserted := 0
	offset = 0
	for {
		params := url.Values{}
		params.Set("$select", "cnn,streetname,f_st,t_st,line")
		params.Set("$limit", fmt.Sprintf("%d", pageSize))
		params.Set("$offset", fmt.Sprintf("%d", offset))

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, dataSFStreetsURL+"?"+params.Encode(), nil)
		if err != nil {
			return inserted, err
		}
		req.Header.Set("User-Agent", "water-sources-ingestor/1.0")
		resp, err := r.client.Do(req)
		if err != nil {
			return inserted, fmt.Errorf("fetch DataSF streets offset %d: %w", offset, err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return inserted, err
		}
		if resp.StatusCode != http.StatusOK {
			return inserted, fmt.Errorf("DataSF streets HTTP %d", resp.StatusCode)
		}

		var streets []struct {
			CNN        string          `json:"cnn"`
			StreetName string          `json:"streetname"`
			FromSt     string          `json:"f_st"`
			ToSt       string          `json:"t_st"`
			Line       json.RawMessage `json:"line"`
		}
		if err := json.Unmarshal(body, &streets); err != nil {
			return inserted, fmt.Errorf("decode DataSF streets: %w", err)
		}
		if len(streets) == 0 {
			break
		}

		for _, st := range streets {
			cnn := strings.TrimSpace(st.CNN)
			agg, ok := aggs[cnn]
			if !ok || len(st.Line) == 0 || string(st.Line) == "null" {
				continue
			}
			stName := agg.StreetName
			if stName == "" {
				stName = strings.TrimSpace(st.StreetName)
			}
			fromSt := agg.FromStreet
			if fromSt == "" {
				fromSt = strings.TrimSpace(st.FromSt)
			}
			toSt := agg.ToStreet
			if toSt == "" {
				toSt = strings.TrimSpace(st.ToSt)
			}

			_, err := r.pool.Exec(ctx, `
				INSERT INTO water_mains (
					cnn, pwsid, street_name, from_street, to_street,
					diameter_inches, is_feeder, material,
					latest_permit, latest_date, purpose, permit_count, geom
				)
				SELECT
					$1, 'CA3810011', $2, $3, $4,
					$5, $6, $7,
					$8, $9, $10, $11,
					ST_GeometryN(ST_CollectionExtract(ST_Force2D(ST_SetSRID(ST_GeomFromGeoJSON($12), 4326)), 2), 1)
				WHERE ST_GeometryN(ST_CollectionExtract(ST_Force2D(ST_SetSRID(ST_GeomFromGeoJSON($12), 4326)), 2), 1) IS NOT NULL
				ON CONFLICT (cnn) DO UPDATE SET
					street_name = EXCLUDED.street_name,
					from_street = EXCLUDED.from_street,
					to_street = EXCLUDED.to_street,
					diameter_inches = EXCLUDED.diameter_inches,
					is_feeder = EXCLUDED.is_feeder,
					material = EXCLUDED.material,
					latest_permit = EXCLUDED.latest_permit,
					latest_date = EXCLUDED.latest_date,
					purpose = EXCLUDED.purpose,
					permit_count = EXCLUDED.permit_count,
					geom = EXCLUDED.geom
			`, cnn, stName, fromSt, toSt,
				agg.DiameterInches, agg.IsFeeder, agg.Material,
				agg.LatestPermit, agg.LatestDate, agg.Purpose, agg.Count, string(st.Line))
			if err == nil {
				inserted++
			}
		}

		if len(streets) < pageSize {
			break
		}
		offset += pageSize
	}

	log.Printf("[ingest/sf-mains] stored %d permit-verified SF street water mains in PostGIS", inserted)
	return inserted, nil
}
