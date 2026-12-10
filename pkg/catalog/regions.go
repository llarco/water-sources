package catalog

import (
	"fmt"
	"strings"
)

// Authoritative geographic bounding box spanning 100% of SWRCB Regions 2 (SF Bay),
// 3 (Central Coast), and 5 (Central Valley — Sacramento, San Joaquin, and Tulare Lake).
const (
	CoveredMinLon = -123.70
	CoveredMinLat = 34.35
	CoveredMaxLon = -117.60
	CoveredMaxLat = 42.02
)

// CoveredBBoxEnvelope returns "minLon,minLat,maxLon,maxLat" for ArcGIS/ESRI envelope filters.
var CoveredBBoxEnvelope = fmt.Sprintf("%.2f,%.2f,%.2f,%.2f", CoveredMinLon, CoveredMinLat, CoveredMaxLon, CoveredMaxLat)

// CoveredNominatimViewbox returns "minLon,maxLat,maxLon,minLat" for OSM Nominatim viewbox filters.
var CoveredNominatimViewbox = fmt.Sprintf("%.2f,%.2f,%.2f,%.2f", CoveredMinLon, CoveredMaxLat, CoveredMaxLon, CoveredMinLat)

// SWRCBRegion represents a California State Water Resources Control Board (SWRCB)
// Regional Water Quality Control Board hydrologic region / basin grouping.
type SWRCBRegion struct {
	Code        string   `json:"code"`        // e.g. "R2", "R3", "R5S", "R5SJ", "R5F"
	BoardNumber int      `json:"boardNumber"` // Official SWRCB Regional Board number (2, 3, 5)
	BoardName   string   `json:"boardName"`   // e.g. "San Francisco Bay Regional Water Board (Region 2)"
	ShortName   string   `json:"shortName"`   // e.g. "SF Bay Area"
	DisplayName string   `json:"displayName"` // e.g. "SWRCB Region 2 · San Francisco Bay"
	Counties    []string `json:"counties"`    // Uppercase California county names
	CenterLat   float64  `json:"centerLat"`
	CenterLon   float64  `json:"centerLon"`
	DefaultZoom float64  `json:"defaultZoom"`
	Description string   `json:"description"`
}

// SWRCBRegions defines 100% coverage of SWRCB Regions 2 (San Francisco Bay),
// 3 (Central Coast), and 5 (Central Valley: Sacramento River, San Joaquin River,
// and Tulare Lake basins) across 43 California counties.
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
		Description: "All 9 San Francisco Bay counties supplied by Hetch Hetchy, Mokelumne, State Water Project, Russian River, and local reservoirs.",
	},
	{
		Code:        "R3",
		BoardNumber: 3,
		BoardName:   "Central Coast Regional Water Board (Region 3)",
		ShortName:   "Central Coast",
		DisplayName: "SWRCB Region 3 · Central Coast",
		Counties: []string{
			"SANTA CRUZ",
			"MONTEREY",
			"SAN BENITO",
			"SAN LUIS OBISPO",
			"SANTA BARBARA",
		},
		CenterLat:   35.65,
		CenterLon:   -120.75,
		DefaultZoom: 7.4,
		Description: "All 5 Central Coast counties (Santa Cruz through Santa Barbara) supplied by SWP Coastal Branch, Lake Cachuma, Nacimiento, Pure Water Monterey, Santa Barbara desalination, and coastal aquifers.",
	},
	{
		Code:        "R5S",
		BoardNumber: 5,
		BoardName:   "Central Valley Regional Water Board (Region 5 — Sacramento River)",
		ShortName:   "Sacramento Valley",
		DisplayName: "SWRCB Region 5 · Sacramento River Basin",
		Counties: []string{
			"SACRAMENTO",
			"YOLO",
			"PLACER",
			"EL DORADO",
			"SHASTA",
			"TEHAMA",
			"GLENN",
			"BUTTE",
			"COLUSA",
			"SUTTER",
			"YUBA",
			"LAKE",
			"NEVADA",
			"SIERRA",
			"PLUMAS",
			"LASSEN",
			"MODOC",
		},
		CenterLat:   39.65,
		CenterLon:   -121.65,
		DefaultZoom: 7.1,
		Description: "Full Sacramento River Basin from the Oregon border (Shasta, Redding, Chico, Oroville) through Yuba City, Sacramento, Davis, and the northern Sierra foothills.",
	},
	{
		Code:        "R5SJ",
		BoardNumber: 5,
		BoardName:   "Central Valley Regional Water Board (Region 5 — San Joaquin River)",
		ShortName:   "San Joaquin",
		DisplayName: "SWRCB Region 5 · San Joaquin River & Foothills",
		Counties: []string{
			"SAN JOAQUIN",
			"STANISLAUS",
			"MERCED",
			"MADERA",
			"MARIPOSA",
			"TUOLUMNE",
			"CALAVERAS",
			"AMADOR",
		},
		CenterLat:   37.55,
		CenterLon:   -120.55,
		DefaultZoom: 7.8,
		Description: "Stockton, Modesto, Merced, Madera, and Mother Lode foothills supplied by the Delta, Mokelumne, Calaveras, Stanislaus, Tuolumne, Merced, and San Joaquin rivers plus valley aquifers.",
	},
	{
		Code:        "R5F",
		BoardNumber: 5,
		BoardName:   "Central Valley Regional Water Board (Region 5 — Tulare Lake)",
		ShortName:   "Fresno / Kern",
		DisplayName: "SWRCB Region 5 · Tulare Lake (Fresno & Bakersfield)",
		Counties: []string{
			"FRESNO",
			"KINGS",
			"TULARE",
			"KERN",
		},
		CenterLat:   36.15,
		CenterLon:   -119.35,
		DefaultZoom: 7.5,
		Description: "Fresno, Clovis, Visalia, Tulare, Hanford, Porterville, and Bakersfield supplied by Millerton Lake (Friant-Kern Canal), Kings River (Pine Flat), Kern River (Isabella), SWP California Aqueduct, and SGMA subbasins.",
	},
}

// DefaultNorthernCACounties lists all 43 covered California counties across 100% of
// SWRCB Regions 2 (San Francisco Bay), 3 (Central Coast), and 5 (Central Valley).
var DefaultNorthernCACounties = func() []string {
	var all []string
	for _, r := range SWRCBRegions {
		all = append(all, r.Counties...)
	}
	return all
}()

// CoveredCountiesSQL returns a SQL IN-list tuple ('SAN FRANCISCO',...) for ArcGIS/SQL WHERE filters.
var CoveredCountiesSQL = func() string {
	quoted := make([]string, 0, len(DefaultNorthernCACounties))
	for _, c := range DefaultNorthernCACounties {
		quoted = append(quoted, "'"+strings.ReplaceAll(c, "'", "''")+"'")
	}
	return "(" + strings.Join(quoted, ",") + ")"
}()

var countyToRegion = func() map[string]*SWRCBRegion {
	m := make(map[string]*SWRCBRegion, 48)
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

// IsCoveredCounty reports whether a California county is in our covered SWRCB Regions 2, 3, and 5.
func IsCoveredCounty(county string) bool {
	return RegionForCounty(county) != nil
}

// CountyFIPS maps every covered uppercase California county name (43 counties across
// SWRCB Regions 2, 3, and 5) to its 3-digit US Census county FIPS code (state FIPS = "06").
var CountyFIPS = map[string]string{
	"ALAMEDA":         "001",
	"AMADOR":          "005",
	"BUTTE":           "007",
	"CALAVERAS":       "009",
	"COLUSA":          "011",
	"CONTRA COSTA":    "013",
	"EL DORADO":       "017",
	"FRESNO":          "019",
	"GLENN":           "021",
	"KERN":            "029",
	"KINGS":           "031",
	"LAKE":            "033",
	"LASSEN":          "035",
	"MADERA":          "039",
	"MARIN":           "041",
	"MARIPOSA":        "043",
	"MERCED":          "047",
	"MODOC":           "049",
	"MONTEREY":        "053",
	"NAPA":            "055",
	"NEVADA":          "057",
	"PLACER":          "061",
	"PLUMAS":          "063",
	"SACRAMENTO":      "067",
	"SAN BENITO":      "069",
	"SAN FRANCISCO":   "075",
	"SAN JOAQUIN":     "077",
	"SAN LUIS OBISPO": "079",
	"SAN MATEO":       "081",
	"SANTA BARBARA":   "083",
	"SANTA CLARA":     "085",
	"SANTA CRUZ":      "087",
	"SHASTA":          "089",
	"SIERRA":          "091",
	"SOLANO":          "095",
	"SONOMA":          "097",
	"STANISLAUS":      "099",
	"SUTTER":          "101",
	"TEHAMA":          "103",
	"TULARE":          "107",
	"TUOLUMNE":        "109",
	"YOLO":            "113",
	"YUBA":            "115",
}
