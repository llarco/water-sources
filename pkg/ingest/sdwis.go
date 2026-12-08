package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"
)

const epaSDWISBase = "https://data.epa.gov/efservice"

type sdwisFacility struct {
	PWSID               string `json:"pwsid"`
	FacilityID          string `json:"facility_id"`
	StateFacilityID     string `json:"state_facility_id"`
	FacilityName        string `json:"facility_name"`
	FacilityActivity    string `json:"facility_activity_code"`
	FacilityTypeCode    string `json:"facility_type_code"`
	IsSourceInd         string `json:"is_source_ind"`
	WaterTypeCode       string `json:"water_type_code"`
	AvailabilityCode    string `json:"availability_code"`
	SellerPWSID         string `json:"seller_pwsid"`
	SellerPWSName       string `json:"seller_pws_name"`
	SellerTreatmentCode string `json:"seller_treatment_code"`
	IsSourceTreatedInd  string `json:"is_source_treated_ind"`
}

type sdwisTreatment struct {
	PWSID                  string `json:"pwsid"`
	FacilityID             string `json:"facility_id"`
	TreatmentID            string `json:"treatment_id"`
	TreatmentProcessCode   string `json:"treatment_process_code"`
	TreatmentObjectiveCode string `json:"treatment_objective_code"`
	CommentsText           string `json:"comments_text"`
}

type sdwisViolation struct {
	PWSID                  string `json:"pwsid"`
	ViolationID            string `json:"violation_id"`
	ContaminantCode        string `json:"contaminant_code"`
	ViolationCategoryCode  string `json:"violation_category_code"`
	IsHealthBasedInd       string `json:"is_health_based_ind"`
	ViolationStatus        string `json:"violation_status"`
	ComplPerBeginDate      string `json:"compl_per_begin_date"`
	ComplPerEndDate        string `json:"compl_per_end_date"`
	RuleCode               string `json:"rule_code"`
}

type sdwisWaterSystem struct {
	PWSID              string `json:"pwsid"`
	PWSName            string `json:"pws_name"`
	PWSTypeCode        string `json:"pws_type_code"`
	PWSActivityCode    string `json:"pws_activity_code"`
	OwnerTypeCode      string `json:"owner_type_code"`
	PrimarySourceCode  string `json:"primary_source_code"`
	PopulationServed   int    `json:"population_served_count"`
	ServiceConnections int    `json:"service_connections_count"`
	IsWholesalerInd    string `json:"is_wholesaler_ind"`
	CityName           string `json:"city_name"`
}

var facilityTypeNames = map[string]string{
	"TP": "Treatment Plant",
	"IN": "Surface Water Intake",
	"WL": "Groundwater Well",
	"RS": "Reservoir / Storage Basin",
	"SP": "Spring",
	"CC": "Purchased Water Connection (Intertie)",
	"ST": "Storage Tank / Reservoir",
	"DS": "Distribution System",
	"IG": "Infiltration Gallery",
	"CH": "Common Header",
	"OT": "Other Facility",
	"PC": "Pressure Control",
	"PF": "Pump Facility",
	"SS": "Sampling Station",
	"TM": "Transmission Main",
	"WH": "Wellhead",
}

var treatmentObjectiveNames = map[string]string{
	"D": "Disinfection",
	"P": "Particulate Removal / Filtration",
	"C": "Corrosion Control / pH",
	"Z": "Fluoridation / Other",
	"B": "Disinfection Byproducts Control",
	"I": "Inorganics Removal",
	"O": "Organics Removal",
	"R": "Radionuclides Removal",
	"S": "Softening",
	"T": "Taste & Odor Control",
	"F": "Iron & Manganese Removal",
}

func FacilityTypeName(code string) string {
	if name, ok := facilityTypeNames[strings.ToUpper(strings.TrimSpace(code))]; ok {
		return name
	}
	return code
}

func TreatmentObjectiveName(code string) string {
	if name, ok := treatmentObjectiveNames[strings.ToUpper(strings.TrimSpace(code))]; ok {
		return name
	}
	return code
}

// ingestSDWIS fetches active SDWIS facilities, wholesale links, treatments, and recent
// violations for all Bay Area community systems (with SABL polygons or pop >= 100)
// and recursively pulls any discovered upstream wholesalers (like CA3810001 SFPUC Regional).
func (r *Runner) ingestSDWIS(ctx context.Context, _ []string) (int, error) {
	// Select active community systems with SABL polygons (or major wholesalers) to pre-populate.
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ws.pwsid
		FROM water_systems ws
		LEFT JOIN service_boundaries sb ON sb.pwsid = ws.pwsid
		WHERE ws.pwsid = 'CA3810001'
		   OR ws.pwsid = 'CA3810700'
		   OR ws.pwsid = 'CA3810011'
		   OR (
				(sb.pwsid IS NOT NULL OR ws.population >= 500)
				AND UPPER(COALESCE(ws.federal_type, '')) LIKE 'COMM%'
		   )
		ORDER BY ws.pwsid
	`)
	if err != nil {
		return 0, err
	}
	seedPWSIDs := []string{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			seedPWSIDs = append(seedPWSIDs, id)
		}
	}
	rows.Close()

	log.Printf("[ingest/sdwis] pre-fetching SDWIS facilities & treatments for %d community water systems", len(seedPWSIDs))

	fetched := sync.Map{}
	var totalFacs atomic.Int64
	upstreamQueue := make(chan string, 1024)
	var discoveredMu sync.Mutex
	discovered := []string{}

	enqueue := func(pwsid string) {
		pwsid = strings.TrimSpace(pwsid)
		if pwsid == "" {
			return
		}
		if _, loaded := fetched.LoadOrStore(pwsid, true); !loaded {
			discoveredMu.Lock()
			discovered = append(discovered, pwsid)
			discoveredMu.Unlock()
		}
	}

	runBatch := func(ids []string) {
		sem := make(chan struct{}, 6)
		var wg sync.WaitGroup
		for _, id := range ids {
			fetched.Store(id, true)
			wg.Add(1)
			go func(pwsid string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				n, sellers, err := FetchAndStorePWSIDFromSDWIS(ctx, r.pool, r.client, pwsid)
				if err != nil {
					log.Printf("[ingest/sdwis] %s error: %v", pwsid, err)
					return
				}
				totalFacs.Add(int64(n))
				for _, s := range sellers {
					enqueue(s)
				}
			}(id)
		}
		wg.Wait()
	}

	runBatch(seedPWSIDs)

	// Drain any newly discovered upstream wholesalers (2 hops max).
	for hop := 0; hop < 2; hop++ {
		discoveredMu.Lock()
		next := discovered
		discovered = nil
		discoveredMu.Unlock()
		if len(next) == 0 {
			break
		}
		log.Printf("[ingest/sdwis] hop %d: fetching %d upstream wholesaler systems", hop+1, len(next))
		runBatch(next)
	}
	close(upstreamQueue)

	return int(totalFacs.Load()), nil
}

// FetchAndStorePWSIDFromSDWIS pulls live EPA/SWRCB SDWIS metadata, facilities,
// wholesale links, treatment processes, and recent violations for a single PWSID.
// Used both during batch ingestion and on-demand if a smaller rural PWSID is queried.
func FetchAndStorePWSIDFromSDWIS(ctx context.Context, pool *pgxpool.Pool, client *http.Client, pwsid string) (int, []string, error) {
	// 1. Water system summary (ensures upstream wholesalers outside Bay Area counties exist in water_systems)
	var systems []sdwisWaterSystem
	if err := fetchSDWISJSON(ctx, client, fmt.Sprintf("%s/WATER_SYSTEM/PWSID/%s/JSON", epaSDWISBase, pwsid), &systems); err == nil && len(systems) > 0 {
		s := systems[0]
		isWhole := strings.EqualFold(s.IsWholesalerInd, "Y")
		_, _ = pool.Exec(ctx, `
			INSERT INTO water_systems (
				pwsid, name, city, federal_type, activity_status, owner_type,
				primary_source_code, is_wholesaler, population, service_connections, updated_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW())
			ON CONFLICT (pwsid) DO UPDATE SET
				is_wholesaler = EXCLUDED.is_wholesaler OR water_systems.is_wholesaler,
				primary_source_code = CASE WHEN water_systems.primary_source_code = '' THEN EXCLUDED.primary_source_code ELSE water_systems.primary_source_code END,
				population = GREATEST(water_systems.population, EXCLUDED.population),
				service_connections = GREATEST(water_systems.service_connections, EXCLUDED.service_connections),
				updated_at = NOW()
		`, s.PWSID, s.PWSName, s.CityName, s.PWSTypeCode, s.PWSActivityCode, s.OwnerTypeCode,
			s.PrimarySourceCode, isWhole, s.PopulationServed, s.ServiceConnections)
	}

	// 2. Active facilities
	var facs []sdwisFacility
	if err := fetchSDWISJSON(ctx, client, fmt.Sprintf("%s/WATER_SYSTEM_FACILITY/PWSID/%s/FACILITY_ACTIVITY_CODE/A/JSON", epaSDWISBase, pwsid), &facs); err != nil {
		return 0, nil, err
	}

	sellersSet := map[string]bool{}
	for _, f := range facs {
		if f.FacilityID == "" {
			continue
		}
		isSource := strings.EqualFold(f.IsSourceInd, "Y")
		isTreated := strings.EqualFold(f.IsSourceTreatedInd, "Y")
		_, err := pool.Exec(ctx, `
			INSERT INTO facilities (
				pwsid, facility_id, state_facility_id, name,
				facility_type_code, facility_type_name, activity_code,
				water_type_code, availability_code, is_source, is_source_treated,
				seller_pwsid, seller_pws_name, seller_treatment_code
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
			ON CONFLICT (pwsid, facility_id) DO UPDATE SET
				name = EXCLUDED.name,
				facility_type_code = EXCLUDED.facility_type_code,
				facility_type_name = EXCLUDED.facility_type_name,
				activity_code = EXCLUDED.activity_code,
				water_type_code = EXCLUDED.water_type_code,
				availability_code = EXCLUDED.availability_code,
				is_source = EXCLUDED.is_source,
				is_source_treated = EXCLUDED.is_source_treated,
				seller_pwsid = EXCLUDED.seller_pwsid,
				seller_pws_name = EXCLUDED.seller_pws_name,
				seller_treatment_code = EXCLUDED.seller_treatment_code
		`, pwsid, f.FacilityID, f.StateFacilityID, f.FacilityName,
			f.FacilityTypeCode, FacilityTypeName(f.FacilityTypeCode), f.FacilityActivity,
			f.WaterTypeCode, f.AvailabilityCode, isSource, isTreated,
			strings.TrimSpace(f.SellerPWSID), strings.TrimSpace(f.SellerPWSName), f.SellerTreatmentCode)
		if err != nil {
			continue
		}

		seller := strings.TrimSpace(f.SellerPWSID)
		if seller != "" && seller != pwsid {
			sellersSet[seller] = true
			avail := strings.TrimSpace(f.AvailabilityCode)
			if avail == "" {
				avail = "P"
			}
			_, _ = pool.Exec(ctx, `
				INSERT INTO wholesale_links (
					buyer_pwsid, seller_pwsid, connection_name, water_type_code, availability_code, source
				) VALUES ($1, $2, $3, $4, $5, 'SDWIS')
				ON CONFLICT (buyer_pwsid, seller_pwsid, connection_name) DO UPDATE SET
					water_type_code = EXCLUDED.water_type_code,
					availability_code = EXCLUDED.availability_code
			`, pwsid, seller, f.FacilityName, f.WaterTypeCode, avail)
		}
	}

	// 3. Treatment processes
	var trts []sdwisTreatment
	if err := fetchSDWISJSON(ctx, client, fmt.Sprintf("%s/TREATMENT/PWSID/%s/JSON", epaSDWISBase, pwsid), &trts); err == nil {
		for _, t := range trts {
			if t.FacilityID == "" || t.TreatmentID == "" {
				continue
			}
			_, _ = pool.Exec(ctx, `
				INSERT INTO treatments (
					pwsid, facility_id, treatment_id, process_code,
					objective_code, objective_name, description
				) VALUES ($1, $2, $3, $4, $5, $6, $7)
				ON CONFLICT (pwsid, facility_id, treatment_id) DO UPDATE SET
					process_code = EXCLUDED.process_code,
					objective_code = EXCLUDED.objective_code,
					objective_name = EXCLUDED.objective_name,
					description = EXCLUDED.description
			`, pwsid, t.FacilityID, t.TreatmentID, t.TreatmentProcessCode,
				t.TreatmentObjectiveCode, TreatmentObjectiveName(t.TreatmentObjectiveCode), strings.TrimSpace(t.CommentsText))
		}
	}

	// 4. Health-based violations (most recent 25)
	var viols []sdwisViolation
	if err := fetchSDWISJSON(ctx, client, fmt.Sprintf("%s/VIOLATION/PWSID/%s/IS_HEALTH_BASED_IND/Y/ROWS/0:25/JSON", epaSDWISBase, pwsid), &viols); err == nil {
		for _, v := range viols {
			if v.ViolationID == "" {
				continue
			}
			_, _ = pool.Exec(ctx, `
				INSERT INTO violations (
					pwsid, violation_id, contaminant_code, category_code,
					is_health_based, status, begin_date, end_date, rule_name
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
				ON CONFLICT (pwsid, violation_id) DO UPDATE SET
					status = EXCLUDED.status,
					end_date = EXCLUDED.end_date
			`, pwsid, v.ViolationID, v.ContaminantCode, v.ViolationCategoryCode,
				strings.EqualFold(v.IsHealthBasedInd, "Y"), v.ViolationStatus,
				v.ComplPerBeginDate, v.ComplPerEndDate, v.RuleCode)
		}
	}

	sellers := make([]string, 0, len(sellersSet))
	for s := range sellersSet {
		sellers = append(sellers, s)
	}
	return len(facs), sellers, nil
}

func fetchSDWISJSON(ctx context.Context, client *http.Client, url string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "water-sources-ingestor/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d for %s", resp.StatusCode, url)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" || trimmed == "[]" {
		return nil
	}
	return json.Unmarshal(body, dst)
}
