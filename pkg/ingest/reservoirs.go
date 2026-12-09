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

	"github.com/llarco/water-sources/pkg/catalog"
)

const (
	caDamsDSODURL        = "https://services1.arcgis.com/SyUSN23vOoYdfLC8/arcgis/rest/services/California_Dams/FeatureServer/0/query"
	sanBrunoWaterTankURL = "https://services2.arcgis.com/iLsFVn6d1pmqKEfA/arcgis/rest/services/Water_Sprypoint/FeatureServer/12/query"
	fairfieldResURL      = "https://services1.arcgis.com/A14KNJpxNyBTu19J/arcgis/rest/services/Fairfield_Municipal_Utility_Water_System_Projects_Map_WFL1/FeatureServer/1/query"
)

var nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

// IngestPublicReservoirs ingests all publicly known Bay Area municipal and water-utility
// reservoirs from:
//  1. California DWR Division of Safety of Dams (DSOD) public registry
//  2. City of San Bruno Water Storage Tanks GIS
//  3. City of Fairfield Nelson Hill Reservoir GIS
//
// Deduplicates against curated catalog water_features within 600 meters so rich catalog
// entries (e.g. Sunset, University Mound, Crystal Springs, Briones, San Pablo) are preserved.
func (r *Runner) IngestPublicReservoirs(ctx context.Context) (int, error) {
	total := 0

	if n, err := r.ingestDSODReservoirs(ctx); err != nil {
		log.Printf("[ingest/reservoirs] WARN DSOD failed: %v", err)
	} else {
		log.Printf("[ingest/reservoirs] loaded %d Bay Area public reservoirs from CA DWR DSOD", n)
		total += n
	}

	if n, err := r.ingestMunicipalWaterTanks(ctx); err != nil {
		log.Printf("[ingest/reservoirs] WARN municipal tanks failed: %v", err)
	} else {
		log.Printf("[ingest/reservoirs] loaded %d municipal water storage tanks/reservoirs", n)
		total += n
	}

	return total, nil
}

func (r *Runner) ingestDSODReservoirs(ctx context.Context) (int, error) {
	type dsodResp struct {
		Features []struct {
			Attributes map[string]any `json:"attributes"`
		} `json:"features"`
	}

	const pageSize = 1000
	offset := 0
	stored := 0

	for {
		params := url.Values{}
		params.Set("where", "1=1")
		params.Set("geometry", "-123.55,35.75,-119.85,39.35")
		params.Set("geometryType", "esriGeometryEnvelope")
		params.Set("inSR", "4326")
		params.Set("spatialRel", "esriSpatialRelIntersects")
		params.Set("outFields", "OID,PopupInfo")
		params.Set("returnGeometry", "false")
		params.Set("resultOffset", strconv.Itoa(offset))
		params.Set("resultRecordCount", strconv.Itoa(pageSize))
		params.Set("f", "json")

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, caDamsDSODURL+"?"+params.Encode(), nil)
		if err != nil {
			return stored, err
		}
		req.Header.Set("User-Agent", "water-sources-ingest/1.0")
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
			return stored, fmt.Errorf("HTTP %d from DSOD", resp.StatusCode)
		}
		var dr dsodResp
		if err := json.Unmarshal(body, &dr); err != nil {
			return stored, err
		}
		if len(dr.Features) == 0 {
			break
		}

		for _, f := range dr.Features {
			info := envPropStr(f.Attributes, "PopupInfo")
			if info == "" {
				continue
			}
			kv := parseDSODPopup(info)
			county := strings.ToUpper(strings.TrimSpace(kv["County"]))
			if !catalog.IsCoveredCounty(county) {
				continue
			}
			owner := strings.TrimSpace(kv["Owner_Name"])
			ownerType := strings.TrimSpace(kv["Owner_Type"])
			damName := strings.TrimSpace(kv["Dam_Name"])
			if damName == "" || !isPublicWaterReservoir(owner, ownerType, damName) {
				continue
			}

			lat, err1 := strconv.ParseFloat(strings.TrimSpace(kv["Latitude"]), 64)
			lon, err2 := strconv.ParseFloat(strings.TrimSpace(kv["Longitude"]), 64)
			if err1 != nil || err2 != nil || lat == 0 || lon == 0 {
				continue
			}

			capAF, _ := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(kv["Capacity_acre_feet"]), ",", ""), 64)
			yearBuilt := strings.TrimSpace(kv["Year_Built"])
			damHeight := strings.TrimSpace(kv["Dam_Height_feet"])
			stateID := strings.TrimSpace(kv["State_ID"])
			natID := strings.TrimSpace(kv["National_ID"])
			cond := strings.TrimSpace(kv["Condition_Assessment"])

			// Skip if a curated catalog reservoir (non-dsod slug) already exists within 600 meters
			var nearCurated bool
			_ = r.pool.QueryRow(ctx, `
				SELECT EXISTS(
					SELECT 1 FROM water_features
					WHERE feature_type IN ('reservoir', 'treatment_plant')
					  AND slug NOT LIKE 'dsod-%'
					  AND ST_DWithin(geom::geography, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography, 600)
				)
			`, lon, lat).Scan(&nearCurated)
			if nearCurated {
				continue
			}

			displayName := formatReservoirDisplayName(damName, owner)
			slugBase := nonSlugChars.ReplaceAllString(strings.ToLower(damName+"-"+county), "-")
			slugBase = strings.Trim(slugBase, "-")
			if stateID != "" {
				slugBase = slugBase + "-" + nonSlugChars.ReplaceAllString(strings.ToLower(stateID), "")
			}
			slug := "dsod-" + slugBase
			pwsids := mapDSODOwnerToPWSIDs(owner)

			descParts := []string{fmt.Sprintf("Public water reservoir managed by %s (CA DWR DSOD ID %s).", owner, stateID)}
			if capAF > 0 {
				mg := capAF * 0.325851
				if mg >= 1000 {
					descParts = append(descParts, fmt.Sprintf("Storage capacity: %.0f acre-ft (%.1f billion gal).", capAF, mg/1000))
				} else {
					descParts = append(descParts, fmt.Sprintf("Storage capacity: %.0f acre-ft (%.1f million gal).", capAF, mg))
				}
			}
			if yearBuilt != "" && yearBuilt != "0" {
				descParts = append(descParts, fmt.Sprintf("Completed %s.", yearBuilt))
			}
			if damHeight != "" && damHeight != "0" {
				descParts = append(descParts, fmt.Sprintf("Dam height: %s ft.", damHeight))
			}
			if cond != "" && !strings.EqualFold(cond, "Not Rated") {
				descParts = append(descParts, fmt.Sprintf("DSOD condition: %s.", cond))
			}
			if natID != "" {
				descParts = append(descParts, fmt.Sprintf("NID: %s.", natID))
			}

			_, err := r.pool.Exec(ctx, `
				INSERT INTO water_features (
					slug, name, feature_type, system_pwsids, match_patterns,
					county, watershed, capacity_af, capacity_mgd, elevation_ft,
					lat, lon, description, source_url, geom
				) VALUES (
					$1, $2, 'reservoir', $3, $4,
					$5, $6, $7, 0, 0,
					$8, $9, $10, 'https://water.ca.gov/Programs/All-Programs/Division-of-Safety-of-Dams',
					ST_SetSRID(ST_MakePoint($9, $8), 4326)
				)
				ON CONFLICT (slug) DO UPDATE SET
					name = EXCLUDED.name,
					system_pwsids = EXCLUDED.system_pwsids,
					county = EXCLUDED.county,
					watershed = EXCLUDED.watershed,
					capacity_af = EXCLUDED.capacity_af,
					lat = EXCLUDED.lat,
					lon = EXCLUDED.lon,
					description = EXCLUDED.description,
					geom = EXCLUDED.geom
			`, slug, displayName, pwsids, []string{strings.ToUpper(damName)},
				county, owner, capAF, lat, lon, strings.Join(descParts, " "))
			if err != nil {
				log.Printf("[ingest/reservoirs] WARN upsert %s: %v", slug, err)
				continue
			}
			stored++
		}

		if len(dr.Features) < pageSize {
			break
		}
		offset += pageSize
	}

	return stored, nil
}

func (r *Runner) ingestMunicipalWaterTanks(ctx context.Context) (int, error) {
	stored := 0

	// 1. City of San Bruno Water Storage Tanks (San Mateo County)
	params := url.Values{}
	params.Set("where", "1=1")
	params.Set("outFields", "OBJECTID,TankNumber,TankName,PressureZone,Location")
	params.Set("outSR", "4326")
	params.Set("f", "geojson")
	if fc, err := r.queryArcGISGeoJSON(ctx, sanBrunoWaterTankURL, params); err == nil {
		for _, f := range fc.Features {
			var pt struct {
				Coordinates []float64 `json:"coordinates"`
			}
			if json.Unmarshal(f.Geometry, &pt) != nil || len(pt.Coordinates) < 2 {
				continue
			}
			lon, lat := pt.Coordinates[0], pt.Coordinates[1]
			oid := propInt(f.Properties, "OBJECTID")
			tname := envPropStr(f.Properties, "TankName")
			tnum := envPropStr(f.Properties, "TankNumber")
			loc := envPropStr(f.Properties, "Location")
			pz := envPropStr(f.Properties, "PressureZone")
			if tname == "" {
				tname = "Water Tank " + tnum
			}
			displayName := fmt.Sprintf("%s Tank (San Bruno)", titleCaseSimple(tname))
			slug := fmt.Sprintf("muni-sbruno-tank-%d", oid)
			desc := fmt.Sprintf("City of San Bruno municipal potable water storage tank (%s, Pressure Zone %s, %s).", tnum, pz, loc)
			_, err := r.pool.Exec(ctx, `
				INSERT INTO water_features (
					slug, name, feature_type, system_pwsids, match_patterns,
					county, watershed, capacity_af, capacity_mgd, elevation_ft,
					lat, lon, description, source_url, geom
				) VALUES (
					$1, $2, 'reservoir', ARRAY['CA4110023'], ARRAY[$3],
					'SAN MATEO', 'City of San Bruno Water Storage', 0, 0, 0,
					$4, $5, $6, 'https://www.sanbruno.ca.gov/',
					ST_SetSRID(ST_MakePoint($5, $4), 4326)
				)
				ON CONFLICT (slug) DO UPDATE SET
					name = EXCLUDED.name,
					lat = EXCLUDED.lat,
					lon = EXCLUDED.lon,
					description = EXCLUDED.description,
					geom = EXCLUDED.geom
			`, slug, displayName, strings.ToUpper(tname), lat, lon, desc)
			if err == nil {
				stored++
			}
		}
	}

	// 2. City of Fairfield Nelson Hill Reservoir (Solano County)
	params2 := url.Values{}
	params2.Set("where", "1=1")
	params2.Set("outFields", "OBJECTID,Name")
	params2.Set("outSR", "4326")
	params2.Set("f", "geojson")
	if fc, err := r.queryArcGISGeoJSON(ctx, fairfieldResURL, params2); err == nil {
		for _, f := range fc.Features {
			var pt struct {
				Coordinates []float64 `json:"coordinates"`
			}
			if json.Unmarshal(f.Geometry, &pt) != nil || len(pt.Coordinates) < 2 {
				continue
			}
			lon, lat := pt.Coordinates[0], pt.Coordinates[1]
			nm := envPropStr(f.Properties, "Name")
			if nm == "" {
				nm = "Nelson Hill Reservoir"
			}
			slug := "muni-fairfield-nelson-hill"
			_, err := r.pool.Exec(ctx, `
				INSERT INTO water_features (
					slug, name, feature_type, system_pwsids, match_patterns,
					county, watershed, capacity_af, capacity_mgd, elevation_ft,
					lat, lon, description, source_url, geom
				) VALUES (
					$1, $2, 'reservoir', ARRAY['CA4810003'], ARRAY['NELSON HILL'],
					'SOLANO', 'City of Fairfield Municipal Utility', 0, 0, 0,
					$3, $4, 'City of Fairfield potable water storage reservoir along the Crosstown Pipeline corridor.',
					'https://www.fairfield.ca.gov/',
					ST_SetSRID(ST_MakePoint($4, $3), 4326)
				)
				ON CONFLICT (slug) DO UPDATE SET
					name = EXCLUDED.name,
					lat = EXCLUDED.lat,
					lon = EXCLUDED.lon,
					geom = EXCLUDED.geom
			`, slug, nm+" (Fairfield)", lat, lon)
			if err == nil {
				stored++
			}
		}
	}

	return stored, nil
}

func parseDSODPopup(info string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(info, "<br>") {
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:idx])
		v := strings.TrimSpace(line[idx+1:])
		if k != "" {
			out[k] = v
		}
	}
	return out
}

func isPublicWaterReservoir(owner, ownerType, damName string) bool {
	ownL := strings.ToLower(owner)
	nameL := strings.ToLower(damName)
	if ownL == "" {
		return false
	}
	// Exclude wastewater, sanitary, stormwater detention ponds, and private ranches/wineries
	for _, skip := range []string{
		"sanitary", "sanitation", "sewer", "reclamation pond", "detention", "flood control",
		"private entity", "winery", "vineyard", "farms", "ranch", "golf", "country club",
		"school", "office of education", "airport storage", "airport reservoir", "marina lagoon",
		"shoreline lake", "parks and recreation", "regional park", "open space", "land trust",
		"hospital", "developmental center", "veteran",
	} {
		if strings.Contains(ownL, skip) || strings.Contains(nameL, skip) {
			return false
		}
	}
	for _, keep := range []string{
		"east bay municipal utility",
		"city and county of san francisco",
		"contra costa water district",
		"alameda county water district",
		"marin municipal water district",
		"north marin",
		"santa clara valley water",
		"san jose water",
		"california water service",
		"sonoma county water agency",
		"california department of water resources",
		"city of vallejo",
		"city of napa",
		"city of benicia",
		"city of fairfield",
		"city of antioch",
		"city of santa rosa",
		"city of petaluma",
		"city of calistoga",
		"city of saint helena",
		"city of san jose",
		"city of palo alto",
		"city of gilroy",
		"city of healdsburg",
		"city of hayward",
		"sea ranch water",
		"howell mountain mutual water",
		"lake lucerne mutual water",
		"solano irrigation district",
		"pacheco pass water district",
		"stanford university",
		"city of sacramento",
		"sacramento county",
		"sacramento municipal utility",
		"city of roseville",
		"city of folsom",
		"city of davis",
		"city of west sacramento",
		"placer county water",
		"el dorado irrigation",
		"nevada irrigation",
		"city of stockton",
		"stockton east water",
		"modesto irrigation",
		"turlock irrigation",
		"oakdale irrigation",
		"south san joaquin irrigation",
		"city of modesto",
		"city of santa cruz",
		"city of watsonville",
		"california american water",
		"monterey county water resources",
		"san benito county water",
		"u.s. bureau of reclamation",
		"u.s. army corps",
	} {
		if strings.Contains(ownL, keep) {
			return true
		}
	}
	return strings.Contains(ownL, "water district") || strings.Contains(ownL, "water company") || strings.Contains(ownL, "water agency")
}

func mapDSODOwnerToPWSIDs(owner string) []string {
	o := strings.ToLower(owner)
	switch {
	case strings.Contains(o, "east bay municipal"):
		return []string{"CA0110005"}
	case strings.Contains(o, "city and county of san francisco"):
		return []string{"CA3810011", "CA3810001"}
	case strings.Contains(o, "contra costa water"):
		return []string{"CA0710003"}
	case strings.Contains(o, "alameda county water"):
		return []string{"CA0110001"}
	case strings.Contains(o, "marin municipal"):
		return []string{"CA2110002"}
	case strings.Contains(o, "north marin"):
		return []string{"CA2110003"}
	case strings.Contains(o, "santa clara valley water"):
		return []string{"CA4310027", "CA4310011"}
	case strings.Contains(o, "san jose water"):
		return []string{"CA4310011"}
	case strings.Contains(o, "california water service"):
		return []string{"CA4110006", "CA4110008", "CA4110009"}
	case strings.Contains(o, "sonoma county water"):
		return []string{"CA4910020", "CA4910009"}
	case strings.Contains(o, "city of vallejo"):
		return []string{"CA4810007"}
	case strings.Contains(o, "city of napa"):
		return []string{"CA2810003"}
	case strings.Contains(o, "city of benicia"):
		return []string{"CA4810001"}
	case strings.Contains(o, "city of fairfield"):
		return []string{"CA4810003"}
	case strings.Contains(o, "city of antioch"):
		return []string{"CA0710001"}
	case strings.Contains(o, "city of santa rosa"):
		return []string{"CA4910009"}
	case strings.Contains(o, "city of petaluma"):
		return []string{"CA4910006"}
	case strings.Contains(o, "city of calistoga"):
		return []string{"CA2810002"}
	case strings.Contains(o, "saint helena"):
		return []string{"CA2810004"}
	case strings.Contains(o, "city of palo alto"):
		return []string{"CA4310009"}
	case strings.Contains(o, "city of gilroy"):
		return []string{"CA4310004"}
	case strings.Contains(o, "city of healdsburg"):
		return []string{"CA4910005"}
	case strings.Contains(o, "city of san jose"):
		return []string{"CA4310022"}
	case strings.Contains(o, "sea ranch"):
		return []string{"CA4910016"}
	case strings.Contains(o, "department of water resources"):
		return []string{"CA0110001", "CA4310027", "CA0110010", "CA4810003", "CA2810003"}
	case strings.Contains(o, "city of sacramento"):
		return []string{"CA3410020"}
	case strings.Contains(o, "sacramento county"):
		return []string{"CA3410029"}
	case strings.Contains(o, "placer county water"):
		return []string{"CA3110025", "CA3110005", "CA3110008"}
	case strings.Contains(o, "el dorado irrigation"):
		return []string{"CA0910001"}
	case strings.Contains(o, "city of roseville"):
		return []string{"CA3110008"}
	case strings.Contains(o, "city of folsom"):
		return []string{"CA3410014"}
	case strings.Contains(o, "stockton east") || strings.Contains(o, "city of stockton"):
		return []string{"CA3910012", "CA3910001"}
	case strings.Contains(o, "modesto irrigation") || strings.Contains(o, "city of modesto"):
		return []string{"CA5010010"}
	case strings.Contains(o, "turlock irrigation"):
		return []string{"CA5010019"}
	case strings.Contains(o, "south san joaquin"):
		return []string{"CA3910011", "CA3910005", "CA3910015"}
	case strings.Contains(o, "city of santa cruz"):
		return []string{"CA4410010"}
	case strings.Contains(o, "city of watsonville"):
		return []string{"CA4410011"}
	case strings.Contains(o, "california american"):
		return []string{"CA2710004"}
	case strings.Contains(o, "monterey county water"):
		return []string{"CA2710010", "CA2710001", "CA2710017"}
	case strings.Contains(o, "san benito county water"):
		return []string{"CA3510001", "CA3510003"}
	default:
		return []string{}
	}
}

func formatReservoirDisplayName(damName, owner string) string {
	n := strings.TrimSpace(damName)
	low := strings.ToLower(n)
	if !strings.Contains(low, "reservoir") && !strings.Contains(low, "lake") &&
		!strings.Contains(low, "basin") && !strings.Contains(low, "forebay") &&
		!strings.Contains(low, "clearwell") && !strings.Contains(low, "pond") &&
		!strings.Contains(low, "dam") && !strings.Contains(low, "pits") {
		n = n + " Reservoir"
	}
	o := strings.ToLower(owner)
	switch {
	case strings.Contains(o, "east bay municipal"):
		return n + " (EBMUD)"
	case strings.Contains(o, "city and county of san francisco"):
		return n + " (SFPUC)"
	case strings.Contains(o, "contra costa water"):
		return n + " (CCWD)"
	case strings.Contains(o, "alameda county water"):
		return n + " (ACWD)"
	case strings.Contains(o, "marin municipal"):
		return n + " (Marin Water)"
	case strings.Contains(o, "santa clara valley water"):
		return n + " (Valley Water)"
	case strings.Contains(o, "san jose water"):
		return n + " (SJW)"
	case strings.Contains(o, "city of vallejo"):
		return n + " (Vallejo)"
	case strings.Contains(o, "city of napa"):
		return n + " (Napa)"
	default:
		return n
	}
}

func titleCaseSimple(s string) string {
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}
