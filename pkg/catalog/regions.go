package catalog

import "strings"

// SWRCBRegion represents a California State Water Resources Control Board (SWRCB)
// Regional Water Quality Control Board hydrologic region / basin grouping.
type SWRCBRegion struct {
	Code        string   `json:"code"`        // e.g. "R2", "R5S", "R5SJ", "R3N"
	BoardNumber int      `json:"boardNumber"` // Official SWRCB Regional Board number (2, 3, 5)
	BoardName   string   `json:"boardName"`   // e.g. "San Francisco Bay RWQCB (Region 2)"
	ShortName   string   `json:"shortName"`   // e.g. "SF Bay Area"
	DisplayName string   `json:"displayName"` // e.g. "Region 2 · San Francisco Bay"
	Counties    []string `json:"counties"`    // Uppercase California county names
	CenterLat   float64  `json:"centerLat"`
	CenterLon   float64  `json:"centerLon"`
	DefaultZoom float64  `json:"defaultZoom"`
	Description string   `json:"description"`
}

// SWRCBRegions defines the covered Northern & Central California hydrologic regions,
// organized programmatically by official SWRCB Regional Water Quality Control Board.
var SWRCBRegions = []SWRCBRegion{
	{
		Code:        "R2",
		BoardNumber: 2,
		BoardName:   "San Francisco Bay Regional Water Board (Region 2)",
		ShortName:   "SF Bay Area",
		DisplayName: "SWRCB Region 2 · San Francisco Bay",
		Counties: []string{
			"SAN FRANCISCO",
			"SAN MATEO",
			"SANTA CLARA",
			"ALAMEDA",
			"CONTRA COSTA",
			"MARIN",
			"SONOMA",
			"NAPA",
			"SOLANO",
		},
		CenterLat:   37.82,
		CenterLon:   -122.15,
		DefaultZoom: 8.3,
		Description: "9-county San Francisco Bay hydrologic basin supplied by Hetch Hetchy, Mokelumne, State Water Project, Russian River, and local reservoirs.",
	},
	{
		Code:        "R5S",
		BoardNumber: 5,
		BoardName:   "Central Valley Regional Water Board (Region 5 — Sacramento River)",
		ShortName:   "Sacramento",
		DisplayName: "SWRCB Region 5 · Sacramento River",
		Counties: []string{
			"SACRAMENTO",
			"YOLO",
			"PLACER",
			"EL DORADO",
		},
		CenterLat:   38.58,
		CenterLon:   -121.35,
		DefaultZoom: 8.8,
		Description: "Sacramento, West Sacramento, Davis, Roseville, Folsom, and foothills supplied by the American & Sacramento rivers, Folsom Lake, and groundwater basins.",
	},
	{
		Code:        "R5SJ",
		BoardNumber: 5,
		BoardName:   "Central Valley Regional Water Board (Region 5 — San Joaquin)",
		ShortName:   "Stockton / SJ",
		DisplayName: "SWRCB Region 5 · Stockton & San Joaquin",
		Counties: []string{
			"SAN JOAQUIN",
			"STANISLAUS",
		},
		CenterLat:   37.82,
		CenterLon:   -121.18,
		DefaultZoom: 8.9,
		Description: "Stockton, Lodi, Tracy, Manteca, and Modesto supplied by the San Joaquin Delta, Calaveras/Stanislaus/Tuolumne rivers, New Hogan, New Melones, and Central Valley aquifers.",
	},
	{
		Code:        "R3N",
		BoardNumber: 3,
		BoardName:   "Central Coast Regional Water Board (Region 3 — Monterey Bay)",
		ShortName:   "Monterey Bay",
		DisplayName: "SWRCB Region 3 · Santa Cruz & Monterey",
		Counties: []string{
			"SANTA CRUZ",
			"MONTEREY",
			"SAN BENITO",
		},
		CenterLat:   36.78,
		CenterLon:   -121.75,
		DefaultZoom: 8.7,
		Description: "Santa Cruz, Watsonville, Monterey Peninsula, Salinas, and Hollister supplied by Loch Lomond, San Lorenzo & Carmel rivers, Pure Water Monterey, San Felipe CVP, and coastal aquifers.",
	},
}

// DefaultNorthernCACounties lists all 18 covered Northern & Central California counties
// across SWRCB Regions 2, 3 (Monterey Bay), and 5 (Sacramento & San Joaquin).
var DefaultNorthernCACounties = func() []string {
	var all []string
	for _, r := range SWRCBRegions {
		all = append(all, r.Counties...)
	}
	return all
}()

var countyToRegion = func() map[string]*SWRCBRegion {
	m := make(map[string]*SWRCBRegion, 20)
	for i := range SWRCBRegions {
		r := &SWRCBRegions[i]
		for _, c := range r.Counties {
			m[strings.ToUpper(c)] = r
		}
	}
	return m
}()

// RegionForCounty returns the SWRCBRegion for a California county name, or nil if outside covered regions.
func RegionForCounty(county string) *SWRCBRegion {
	return countyToRegion[strings.ToUpper(strings.TrimSpace(county))]
}

// IsCoveredCounty reports whether a California county is in our 18-county SWRCB coverage area.
func IsCoveredCounty(county string) bool {
	return RegionForCounty(county) != nil
}
