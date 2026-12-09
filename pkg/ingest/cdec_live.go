package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

type cdecStationDef struct {
	ID          string
	Name        string
	FeatureSlug string
	Kind        string // reservoir | snowpack
	CapacityAF  float64
}

var cdecStations = []cdecStationDef{
	// Major Northern & Central CA drinking-water reservoirs
	{ID: "HTH", Name: "Hetch Hetchy Reservoir", FeatureSlug: "hetch-hetchy-reservoir", Kind: "reservoir", CapacityAF: 360360},
	{ID: "PRD", Name: "Pardee Reservoir", FeatureSlug: "pardee-reservoir", Kind: "reservoir", CapacityAF: 203795},
	{ID: "CMN", Name: "Camanche Reservoir", FeatureSlug: "camanche-reservoir", Kind: "reservoir", CapacityAF: 417120},
	{ID: "FOL", Name: "Folsom Lake", FeatureSlug: "folsom-lake", Kind: "reservoir", CapacityAF: 977000},
	{ID: "ORO", Name: "Lake Oroville (SWP)", FeatureSlug: "lake-oroville", Kind: "reservoir", CapacityAF: 3537577},
	{ID: "SHA", Name: "Shasta Lake (CVP)", FeatureSlug: "shasta-lake", Kind: "reservoir", CapacityAF: 4552000},
	{ID: "SNL", Name: "San Luis Reservoir", FeatureSlug: "san-luis-reservoir", Kind: "reservoir", CapacityAF: 2041000},
	{ID: "NHG", Name: "New Hogan Lake", FeatureSlug: "new-hogan-lake", Kind: "reservoir", CapacityAF: 317100},
	{ID: "NML", Name: "New Melones Reservoir", FeatureSlug: "new-melones", Kind: "reservoir", CapacityAF: 2400000},
	{ID: "DNP", Name: "Don Pedro Reservoir", FeatureSlug: "don-pedro-reservoir", Kind: "reservoir", CapacityAF: 2030000},
	{ID: "WAR", Name: "Lake Sonoma (Warm Springs)", FeatureSlug: "lake-sonoma", Kind: "reservoir", CapacityAF: 381000},
	{ID: "COY", Name: "Lake Mendocino", FeatureSlug: "lake-mendocino", Kind: "reservoir", CapacityAF: 116500},
	{ID: "BER", Name: "Lake Berryessa", FeatureSlug: "lake-berryessa", Kind: "reservoir", CapacityAF: 1602000},
	{ID: "LVQ", Name: "Los Vaqueros Reservoir", FeatureSlug: "los-vaqueros-reservoir", Kind: "reservoir", CapacityAF: 160000},
	{ID: "WHI", Name: "Whiskeytown Lake", FeatureSlug: "whiskeytown-lake", Kind: "reservoir", CapacityAF: 241100},
	{ID: "BUL", Name: "New Bullards Bar Reservoir", FeatureSlug: "new-bullards-bar-reservoir", Kind: "reservoir", CapacityAF: 966103},
	{ID: "ALM", Name: "Lake Almanor", FeatureSlug: "lake-almanor", Kind: "reservoir", CapacityAF: 1143000},
	{ID: "EXC", Name: "Lake McClure (Exchequer)", FeatureSlug: "lake-mcclure-exchequer", Kind: "reservoir", CapacityAF: 1024600},
	{ID: "MIL", Name: "Millerton Lake (Friant Dam)", FeatureSlug: "millerton-lake-friant", Kind: "reservoir", CapacityAF: 520528},
	{ID: "PNF", Name: "Pine Flat Reservoir (Kings River)", FeatureSlug: "pine-flat-reservoir", Kind: "reservoir", CapacityAF: 1000000},
	{ID: "TRM", Name: "Lake Kaweah (Terminus)", FeatureSlug: "lake-kaweah-terminus", Kind: "reservoir", CapacityAF: 185600},
	{ID: "SCC", Name: "Lake Success (Tule River)", FeatureSlug: "lake-success-tule", Kind: "reservoir", CapacityAF: 82300},
	{ID: "ISB", Name: "Lake Isabella (Kern River)", FeatureSlug: "lake-isabella-kern", Kind: "reservoir", CapacityAF: 568000},
	{ID: "NCM", Name: "Lake Nacimiento", FeatureSlug: "lake-nacimiento", Kind: "reservoir", CapacityAF: 377900},
	{ID: "CCH", Name: "Lake Cachuma (Santa Barbara)", FeatureSlug: "lake-cachuma", Kind: "reservoir", CapacityAF: 193305},
	// Key Sierra Nevada Snowpack (Snow Water Equivalent) index stations
	{ID: "BLC", Name: "Blue Canyon (American River Snowpack)", Kind: "snowpack"},
	{ID: "CAP", Name: "Caples Lake (American / Mokelumne Snowpack)", Kind: "snowpack"},
	{ID: "TUM", Name: "Tuolumne Meadows (Hetch Hetchy Snowpack)", Kind: "snowpack"},
	{ID: "CSR", Name: "Central Sierra Snow Lab (Donner Summit)", Kind: "snowpack"},
}

type cdecRecord struct {
	StationID string  `json:"stationId"`
	ObsDate   string  `json:"obsDate"`
	Date      string  `json:"date"`
	Value     float64 `json:"value"`
	Units     string  `json:"units"`
}

// IngestCDECLive fetches real-time daily reservoir storage (Sensor 15, AF) and
// Sierra Nevada Snow Water Equivalent (Sensor 3, inches) from California DWR CDEC.
func (r *Runner) IngestCDECLive(ctx context.Context) (int, error) {
	now := time.Now().UTC()
	start := now.AddDate(0, 0, -14).Format("2006-01-02")
	end := now.Format("2006-01-02")

	resIDs := []string{}
	snowIDs := []string{}
	byID := map[string]cdecStationDef{}
	for _, st := range cdecStations {
		byID[st.ID] = st
		if st.Kind == "reservoir" {
			resIDs = append(resIDs, st.ID)
		} else {
			snowIDs = append(snowIDs, st.ID)
		}
	}

	updated := 0
	fetchBatch := func(ids []string, sensorNum int) map[string]cdecRecord {
		latest := map[string]cdecRecord{}
		if len(ids) == 0 {
			return latest
		}
		u := fmt.Sprintf(
			"https://cdec.water.ca.gov/dynamicapp/req/JSONDataServlet?Stations=%s&SensorNums=%d&dur_code=D&Start=%s&End=%s",
			strings.Join(ids, ","), sensorNum, start, end,
		)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return latest
		}
		req.Header.Set("User-Agent", "water-sources-ingestor/1.0")
		resp, err := r.client.Do(req)
		if err != nil {
			log.Printf("[ingest/cdec] sensor %d fetch error: %v", sensorNum, err)
			return latest
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			return latest
		}
		var recs []cdecRecord
		if err := json.Unmarshal(body, &recs); err != nil {
			return latest
		}
		for _, rec := range recs {
			// CDEC uses -9999 for missing readings
			if rec.Value < 0 || rec.Value > 1e8 {
				continue
			}
			id := strings.ToUpper(strings.TrimSpace(rec.StationID))
			if id == "" {
				continue
			}
			latest[id] = rec
		}
		return latest
	}

	// 1. Reservoir storage (Sensor 15)
	for id, rec := range fetchBatch(resIDs, 15) {
		def := byID[id]
		pct := 0.0
		if def.CapacityAF > 0 {
			pct = (rec.Value / def.CapacityAF) * 100.0
			if pct > 105 {
				pct = 105
			}
		}
		obs := strings.Split(rec.ObsDate, " ")[0]
		if obs == "" {
			obs = strings.Split(rec.Date, " ")[0]
		}
		_, err := r.pool.Exec(ctx, `
			INSERT INTO reservoir_live_levels (
				station_id, feature_slug, station_name, kind,
				storage_af, capacity_af, pct_capacity, swe_inches, obs_date, updated_at
			) VALUES ($1,$2,$3,'reservoir',$4,$5,$6,NULL,$7,NOW())
			ON CONFLICT (station_id) DO UPDATE SET
				feature_slug = EXCLUDED.feature_slug,
				station_name = EXCLUDED.station_name,
				storage_af = EXCLUDED.storage_af,
				capacity_af = EXCLUDED.capacity_af,
				pct_capacity = EXCLUDED.pct_capacity,
				obs_date = EXCLUDED.obs_date,
				updated_at = NOW()
		`, id, def.FeatureSlug, def.Name, rec.Value, def.CapacityAF, pct, obs)
		if err == nil {
			updated++
		}
	}

	// 2. Sierra Nevada snowpack SWE (Sensor 3)
	for id, rec := range fetchBatch(snowIDs, 3) {
		def := byID[id]
		obs := strings.Split(rec.ObsDate, " ")[0]
		if obs == "" {
			obs = strings.Split(rec.Date, " ")[0]
		}
		_, err := r.pool.Exec(ctx, `
			INSERT INTO reservoir_live_levels (
				station_id, feature_slug, station_name, kind,
				storage_af, capacity_af, pct_capacity, swe_inches, obs_date, updated_at
			) VALUES ($1,'',$2,'snowpack',NULL,NULL,NULL,$3,$4,NOW())
			ON CONFLICT (station_id) DO UPDATE SET
				station_name = EXCLUDED.station_name,
				swe_inches = EXCLUDED.swe_inches,
				obs_date = EXCLUDED.obs_date,
				updated_at = NOW()
		`, id, def.Name, rec.Value, obs)
		if err == nil {
			updated++
		}
	}
	return updated, nil
}
