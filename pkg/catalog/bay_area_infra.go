package catalog

// DefaultBayAreaCounties lists the 9 San Francisco Bay Area counties used for initial ingestion.
var DefaultBayAreaCounties = []string{
	"SAN FRANCISCO",
	"SAN MATEO",
	"SANTA CLARA",
	"ALAMEDA",
	"CONTRA COSTA",
	"MARIN",
	"SONOMA",
	"NAPA",
	"SOLANO",
}

// SystemEnrichment holds curated public report URLs and plain-English descriptions
// sourced from official public Consumer Confidence Reports (CCRs) and SWRCB filings.
type SystemEnrichment struct {
	PWSID      string
	CCRURL     string
	WebsiteURL string
	Summary    string
}

// AqueductDef defines a major California/Bay Area water conveyance corridor.
type AqueductDef struct {
	Slug            string
	Name            string
	Operator        string
	SystemPWSIDs    []string
	LengthMiles     float64
	SourceName      string
	DestinationName string
	Color           string
	Description     string
	DataSource      string
	// Lines is a MultiLineString in [lon, lat] WGS84 order.
	Lines [][][2]float64
}

// WaterFeatureDef defines a verified public reservoir, creek, river intake,
// treatment plant, disinfection station, or groundwater basin.
type WaterFeatureDef struct {
	Slug          string
	Name          string
	FeatureType   string // reservoir | creek | river | treatment_plant | disinfection | intake | groundwater_basin | intertie | watershed
	SystemPWSIDs  []string
	MatchPatterns []string
	County        string
	Watershed     string
	CapacityAF    float64
	CapacityMGD   float64
	ElevationFt   float64
	Lat           float64
	Lon           float64
	Description   string
	SourceURL     string
}

// ExtraWholesaleLink captures verified public regional wholesale relationships
// where a retailer draws from a major regional agency even when SDWIS lists a
// different facility code or wholesaler structure.
type ExtraWholesaleLink struct {
	BuyerPWSID       string
	SellerPWSID      string
	ConnectionName   string
	WaterTypeCode    string
	AvailabilityCode string
	Notes            string
}

// SystemEnrichments maps major Bay Area PWSIDs to their public CCR / agency links.
var SystemEnrichments = map[string]SystemEnrichment{
	"CA3810700": {
		PWSID:      "CA3810700",
		CCRURL:     "https://presidio.gov/about/water-quality-reports",
		WebsiteURL: "https://presidio.gov/about/utilities",
		Summary:    "Operated by the Presidio Trust. Roughly 70-80% of potable water comes locally from Lobos Creek (San Francisco's last free-flowing natural creek), treated at the Presidio Water Treatment Plant, supplemented by treated Hetch Hetchy regional water purchased from SFPUC via the Arguello Gate intertie.",
	},
	"CA3810011": {
		PWSID:      "CA3810011",
		CCRURL:     "https://www.sfpuc.gov/accounts-services/water-quality/annual-water-quality-reports",
		WebsiteURL: "https://www.sfpuc.gov/learning/how-you-get-your-water",
		Summary:    "San Francisco's retail municipal water distribution system (SFPUC). Receives ~95%+ of its supply from the SFPUC Regional Water System (Hetch Hetchy, Alameda, and Peninsula watersheds), blended with local Westside Basin groundwater wells.",
	},
	"CA3810001": {
		PWSID:      "CA3810001",
		CCRURL:     "https://www.sfpuc.gov/accounts-services/water-quality/annual-water-quality-reports",
		WebsiteURL: "https://www.sfpuc.gov/about-us/our-systems/water-system",
		Summary:    "The San Francisco Regional Water System (SFPUC) supplies 2.7 million residents across San Francisco, the Peninsula, South Bay, and Alameda County. Roughly 85% originates as snowmelt in the Tuolumne River watershed (Hetch Hetchy Reservoir in Yosemite National Park), flowing 167 miles by gravity through the Hetch Hetchy Aqueduct, supplemented by 15% from local Alameda (Calaveras, San Antonio) and Peninsula (Crystal Springs, San Andreas, Pilarcitos) reservoirs.",
	},
	"CA0110005": {
		PWSID:      "CA0110005",
		CCRURL:     "https://www.ebmud.com/water/about-your-water/water-quality/water-quality-report",
		WebsiteURL: "https://www.ebmud.com/water/about-your-water/water-supply",
		Summary:    "East Bay Municipal Utility District (EBMUD) serves ~1.4 million customers in Alameda and Contra Costa counties. About 90% of its water originates as Sierra Nevada snowmelt in the Mokelumne River watershed stored at Pardee Reservoir, transported 95 miles via the Mokelumne Aqueduct and supplemented by East Bay watershed reservoirs.",
	},
	"CA4310011": {
		PWSID:      "CA4310011",
		CCRURL:     "https://www.sjwater.com/water-quality-reports",
		WebsiteURL: "https://www.sjwater.com/our-water",
		Summary:    "San Jose Water serves ~1 million residents in the San Jose metro area using a blend of local Santa Clara Valley groundwater, Los Gatos Creek surface water (Montevina WTP), and imported treated water purchased from Valley Water (State Water Project & Central Valley Project).",
	},
	"CA4310027": {
		PWSID:      "CA4310027",
		CCRURL:     "https://www.valleywater.org/your-water/water-quality",
		WebsiteURL: "https://www.valleywater.org/your-water/where-your-water-comes",
		Summary:    "Santa Clara Valley Water District (Valley Water) is the wholesale water supplier and groundwater steward for Santa Clara County, importing Sierra snowmelt via both the State Water Project (South Bay Aqueduct) and Central Valley Project (San Felipe / Pacheco Tunnel) and treating it at Rinconada, Penitencia, and Santa Teresa WTPs.",
	},
	"CA2110002": {
		PWSID:      "CA2110002",
		CCRURL:     "https://www.marinwater.org/water-quality-reports",
		WebsiteURL: "https://www.marinwater.org/where-our-water-comes",
		Summary:    "Marin Municipal Water District (Marin Water) supplies ~75% of its water from seven local Mt. Tamalpais and West Marin reservoirs (Kent, Alpine, Bon Tempe, Lagunitas, Phoenix, Nicasio, Soulajule) treated at San Geronimo and Bon Tempe WTPs, plus ~25% imported from Sonoma Water's Russian River system.",
	},
	"CA4910020": {
		PWSID:      "CA4910020",
		CCRURL:     "https://www.sonomawater.org/water-quality",
		WebsiteURL: "https://www.sonomawater.org/water-supply",
		Summary:    "Sonoma Water wholesales naturally riverbed-filtered Russian River water collected via Ranney infiltration collectors at Wohler and Mirabel (supplied by releases from Lake Sonoma and Lake Mendocino) to over 600,000 residents across Sonoma and Marin counties.",
	},
	"CA0710003": {
		PWSID:      "CA0710003",
		CCRURL:     "https://www.ccwater.com/150/Annual-Water-Quality-Report",
		WebsiteURL: "https://www.ccwater.com/149/Water-Supply",
		Summary:    "Contra Costa Water District (CCWD) serves ~520,000 residents in central and eastern Contra Costa County using Sacramento-San Joaquin Delta surface water (Old River, Middle River, Rock Slough, Mallard Slough), off-stream storage in Los Vaqueros Reservoir, the 48-mile Contra Costa Canal, and the Bollman & Randall-Bold WTPs.",
	},
	"CA0710010": {
		PWSID:      "CA0710010",
		CCRURL:     "https://www.ccwater.com/150/Annual-Water-Quality-Report",
		WebsiteURL: "https://www.ccwater.com/165/Randall-Bold-Water-Treatment-Plant",
		Summary:    "Randall-Bold Water Treatment Plant is jointly owned by Contra Costa Water District and Diablo Water District, treating Delta and Los Vaqueros water via ozonation and conventional filtration.",
	},
	"CA0110001": {
		PWSID:      "CA0110001",
		CCRURL:     "https://www.acwd.org/128/Water-Quality-Reports",
		WebsiteURL: "https://www.acwd.org/125/Water-Supply",
		Summary:    "Alameda County Water District (Fremont, Newark, Union City) combines State Water Project supply (South Bay Aqueduct), SFPUC Hetch Hetchy water, local Alameda Creek runoff, and Niles Cone groundwater/desalination.",
	},
	"CA4310009": {
		PWSID:      "CA4310009",
		CCRURL:     "https://www.cityofpaloalto.org/Departments/Utilities/Water/Water-Quality",
		WebsiteURL: "https://www.cityofpaloalto.org/Departments/Utilities/Water",
		Summary:    "City of Palo Alto receives 100% of its normal drinking water supply from the SFPUC Regional Water System (Hetch Hetchy), with local emergency groundwater wells maintained for drought/seismic backup.",
	},
	"CA4110022": {
		PWSID:      "CA4110022",
		CCRURL:     "https://www.redwoodcity.org/departments/public-works/water/water-quality",
		WebsiteURL: "https://www.redwoodcity.org/departments/public-works/water",
		Summary:    "City of Redwood City purchases 100% of its potable drinking water from the SFPUC Regional Water System (Hetch Hetchy, Alameda, and Peninsula watersheds).",
	},
	"CA2810003": {
		PWSID:      "CA2810003",
		CCRURL:     "https://www.cityofnapa.org/231/Water-Quality",
		WebsiteURL: "https://www.cityofnapa.org/224/Water-Division",
		Summary:    "City of Napa draws local watershed runoff from Lake Hennessey and Milliken Reservoir alongside State Water Project water delivered through the North Bay Aqueduct, treated at Hennessey, Milliken, and Jamieson Canyon WTPs.",
	},
	"CA4810007": {
		PWSID:      "CA4810007",
		CCRURL:     "https://www.cityofvallejo.net/our_city/departments_divisions/water",
		WebsiteURL: "https://www.cityofvallejo.net/our_city/departments_divisions/water",
		Summary:    "City of Vallejo relies on Cache Slough / North Bay Aqueduct (State Water Project), Lake Berryessa (Solano Project), and local Lakes Curry and Frey, treated at the Fleming Hill and Travis WTPs.",
	},
	"CA4810003": {
		PWSID:      "CA4810003",
		CCRURL:     "https://www.fairfield.ca.gov/government/city-departments/public-works/water",
		WebsiteURL: "https://www.fairfield.ca.gov/government/city-departments/public-works/water",
		Summary:    "City of Fairfield sources water from Lake Berryessa (Putah South Canal) and the North Bay Aqueduct (State Water Project), treated at Waterman and North Bay Regional WTPs.",
	},
}

// ExtraWholesaleLinks fills known regional links if not explicitly active in SDWIS CC rows.
var ExtraWholesaleLinks = []ExtraWholesaleLink{
	{
		BuyerPWSID:       "CA3810700",
		SellerPWSID:      "CA3810001",
		ConnectionName:   "METERED SFWD - ARGUELLO GATE - TREATED",
		WaterTypeCode:    "SW",
		AvailabilityCode: "P",
		Notes:            "Presidio purchases supplemental treated regional water from SFPUC via Arguello Gate (~20-30% of annual demand).",
	},
	{
		BuyerPWSID:       "CA3810011",
		SellerPWSID:      "CA3810001",
		ConnectionName:   "SFPUC REGIONAL WATER SYSTEM TRANSMISSION",
		WaterTypeCode:    "SW",
		AvailabilityCode: "P",
		Notes:            "SFPUC Regional Water System supplies ~95%+ of San Francisco's retail drinking water.",
	},
}

// Aqueducts holds accurate public conveyance alignments across the Bay Area and Sierra Nevada.
var Aqueducts = []AqueductDef{
	{
		Slug:            "hetch-hetchy-aqueduct",
		Name:            "Hetch Hetchy Aqueduct",
		Operator:        "San Francisco Public Utilities Commission (SFPUC)",
		SystemPWSIDs:    []string{"CA3810001", "CA3810011", "CA3810700"},
		LengthMiles:     167,
		SourceName:      "Hetch Hetchy Reservoir (O'Shaughnessy Dam, Yosemite)",
		DestinationName: "San Francisco & Bay Area Peninsula / South Bay",
		Color:           "#38bdf8",
		Description:     "167-mile gravity-fed aqueduct carrying Sierra Nevada snowmelt from O'Shaughnessy Dam in Yosemite National Park through Canyon Tunnel, Mountain Tunnel, Moccasin Reservoir, Foothill Tunnel, San Joaquin Pipelines, Tesla Portal Disinfection Facility, Coast Range Tunnel, Sunol Valley, and Bay Division Pipelines into the Peninsula and San Francisco.",
		DataSource:      "SFPUC Regional Water System Public Atlas & USGS NHD",
		Lines: [][][2]float64{
			// Main trunk: O'Shaughnessy Dam -> Early Intake -> Priest -> Moccasin -> Oakdale Portal -> San Joaquin Pipelines -> Tesla Portal -> Alameda East Portal -> Sunol Valley -> Irvington Portal -> Bay Division -> Pulgas Water Temple -> Crystal Springs -> San Andreas -> Harry Tracy WTP -> SF Sunset Reservoir
			{
				{-119.7877, 37.9475}, // O'Shaughnessy Dam (Hetch Hetchy)
				{-119.8650, 37.9120}, // Canyon Tunnel
				{-119.9675, 37.8788}, // Early Intake / Kirkwood Powerhouse
				{-120.1150, 37.8450}, // Mountain Tunnel
				{-120.2683, 37.8135}, // Priest Reservoir
				{-120.3016, 37.8109}, // Moccasin Powerhouse & Reservoir
				{-120.4850, 37.7980}, // Foothill Tunnel
				{-120.6650, 37.7858}, // Oakdale Portal
				{-120.8950, 37.7420}, // Riverbank / San Joaquin Pipelines
				{-121.1250, 37.7100}, // San Joaquin River Crossing
				{-121.3400, 37.6760}, // Vernalis / Tracy Plain
				{-121.5293, 37.6512}, // Tesla Portal Disinfection Facility
				{-121.6800, 37.6180}, // Coast Range Tunnel
				{-121.8295, 37.5892}, // Alameda East Portal
				{-121.8832, 37.5855}, // Sunol Valley WTP / Chloramination
				{-121.9465, 37.5238}, // Irvington Portal (Fremont)
				{-122.0550, 37.5030}, // Newark / Bay Division Pipelines
				{-122.1480, 37.4840}, // Dumbarton Bay Crossing
				{-122.2480, 37.4790}, // Redwood City / Emerald Hills
				{-122.3183, 37.4793}, // Pulgas Water Temple
				{-122.3627, 37.5284}, // Crystal Springs Reservoir
				{-122.4112, 37.5825}, // San Andreas Reservoir
				{-122.4357, 37.6247}, // Harry Tracy WTP (San Bruno)
				{-122.4560, 37.6880}, // Daly City / Colma Transmission
				{-122.4786, 37.7333}, // Merced Manor Reservoir (San Francisco)
				{-122.4838, 37.7510}, // Sunset Reservoir (San Francisco)
				{-122.4586, 37.7891}, // Arguello Gate Intertie (Presidio)
			},
			// Crystal Springs Pipeline East Branch -> University Mound Reservoir (Downtown / East SF)
			{
				{-122.4357, 37.6247}, // Harry Tracy WTP
				{-122.4210, 37.6760}, // San Bruno / South SF Corridor
				{-122.4124, 37.7268}, // University Mound Reservoir (San Francisco)
			},
			// Cherry Lake & Lake Eleanor feeder to Early Intake
			{
				{-119.9145, 37.9735}, // Cherry Lake
				{-119.9420, 37.9260}, // Holm Powerhouse / Cherry Creek
				{-119.9675, 37.8788}, // Early Intake
			},
			{
				{-119.8780, 37.9765}, // Lake Eleanor
				{-119.9145, 37.9735}, // Eleanor-Cherry Tunnel
			},
			// Calaveras & San Antonio Reservoirs feeder into Sunol Valley WTP
			{
				{-121.8169, 37.4926}, // Calaveras Reservoir
				{-121.8450, 37.5420}, // Calaveras Pipeline
				{-121.8832, 37.5855}, // Sunol Valley WTP
			},
			{
				{-121.8490, 37.5730}, // San Antonio Reservoir
				{-121.8832, 37.5855}, // Sunol Valley WTP
			},
			// Pilarcitos Reservoir feeder into San Andreas / Crystal Springs
			{
				{-122.4214, 37.5476}, // Pilarcitos Reservoir
				{-122.4112, 37.5825}, // San Andreas Reservoir
			},
		},
	},
	{
		Slug:            "lobos-creek-presidio-conveyance",
		Name:            "Lobos Creek & Presidio Supply Line",
		Operator:        "Presidio Trust",
		SystemPWSIDs:    []string{"CA3810700"},
		LengthMiles:     1.8,
		SourceName:      "Lobos Creek (Presidio Southwest) & Arguello Gate Intertie",
		DestinationName: "Presidio Water Treatment Plant & Presidio Distribution",
		Color:           "#10b981",
		Description:     "Local conveyance drawing raw surface water from Lobos Creek to the Presidio Water Treatment Plant, plus treated SFPUC interconnection from Arguello Gate.",
		DataSource:      "Presidio Trust Public Water Quality Reports",
		Lines: [][][2]float64{
			{
				{-122.4810, 37.7897}, // Lobos Creek Intake
				{-122.4803, 37.7912}, // Presidio Water Treatment Plant
				{-122.4730, 37.7975}, // Presidio Main Distribution Trunk
				{-122.4675, 37.8015}, // Presidio Main Post / Reservoirs
			},
			{
				{-122.4586, 37.7891}, // Arguello Gate SFPUC Intertie
				{-122.4690, 37.7940}, // Presidio Intertie Blending Line
				{-122.4803, 37.7912}, // Presidio WTP / Blending Vault
			},
		},
	},
	{
		Slug:            "mokelumne-aqueduct",
		Name:            "Mokelumne Aqueduct",
		Operator:        "East Bay Municipal Utility District (EBMUD)",
		SystemPWSIDs:    []string{"CA0110005"},
		LengthMiles:     95,
		SourceName:      "Pardee Reservoir (Mokelumne River, Sierra Foothills)",
		DestinationName: "East Bay Treatment Plants (Walnut Creek, Lafayette, Orinda)",
		Color:           "#818cf8",
		Description:     "Three parallel steel pipelines stretching 95 miles from Pardee Reservoir across the San Joaquin Delta to EBMUD's East Bay water treatment plants and terminal reservoirs.",
		DataSource:      "EBMUD Public System Maps & DWR",
		Lines: [][][2]float64{
			{
				{-120.8501, 38.2571}, // Pardee Reservoir
				{-120.9950, 38.2210}, // Camanche South / Wallace
				{-121.1850, 38.1350}, // Lockeford / Lodi South
				{-121.3750, 38.0150}, // Stockton / Holt
				{-121.5350, 37.9450}, // Woodward Island / Delta Crossing
				{-121.6600, 37.9520}, // Brentwood
				{-121.8150, 37.9720}, // Antioch / Pittsburg South
				{-121.9700, 37.9680}, // Concord / Clyde
				{-122.0540, 37.9165}, // Walnut Creek WTP
				{-122.1194, 37.8938}, // Lafayette WTP
				{-122.1818, 37.8780}, // Orinda WTP
				{-122.2480, 37.8550}, // Claremont Tunnel / Oakland-Berkeley
			},
			// Briones & San Pablo Terminal Reservoir Spur
			{
				{-122.1818, 37.8780}, // Orinda WTP
				{-122.2085, 37.9125}, // Briones Reservoir
				{-122.2602, 37.9441}, // San Pablo Reservoir
				{-122.2886, 37.9688}, // Sobrante WTP
			},
		},
	},
	{
		Slug:            "south-bay-aqueduct",
		Name:            "South Bay Aqueduct (State Water Project)",
		Operator:        "California Department of Water Resources (DWR)",
		SystemPWSIDs:    []string{"CA4310027", "CA4310011", "CA0110001", "CA0110010"},
		LengthMiles:     43,
		SourceName:      "Banks Pumping Plant / Bethany Reservoir (Sacramento-San Joaquin Delta)",
		DestinationName: "Tri-Valley, Fremont (ACWD), and Santa Clara Valley (Valley Water)",
		Color:           "#f59e0b",
		Description:     "43-mile branch of the State Water Project delivering Delta water pumped from Feather River / Lake Oroville through Bethany Reservoir, Lake Del Valle, Livermore Valley, and Fremont down to Santa Clara County.",
		DataSource:      "California DWR State Water Project Centerline",
		Lines: [][][2]float64{
			{
				{-121.5570, 37.8295}, // Clifton Court Forebay
				{-121.6225, 37.7800}, // Banks Pumping Plant / Bethany Reservoir
				{-121.6850, 37.7280}, // Altamont / Dyer Reservoir
				{-121.7450, 37.6650}, // Patterson Pass / Livermore
				{-121.7010, 37.5828}, // Lake Del Valle Branch
				{-121.8250, 37.6020}, // Vallecitos / Sunol South
				{-121.9250, 37.5420}, // Mission San Jose / Fremont
				{-121.8750, 37.4580}, // Milpitas Foothills
				{-121.8323, 37.3924}, // Penitencia WTP (San Jose)
			},
		},
	},
	{
		Slug:            "san-felipe-pacheco-conduit",
		Name:            "San Felipe Division / Pacheco Conduit (CVP)",
		Operator:        "U.S. Bureau of Reclamation & Valley Water",
		SystemPWSIDs:    []string{"CA4310027", "CA4310011"},
		LengthMiles:     40,
		SourceName:      "San Luis Reservoir (Central Valley Project / Delta-Mendota)",
		DestinationName: "Santa Clara Valley Water Treatment Plants",
		Color:           "#fb7185",
		Description:     "Federal Central Valley Project conveyance carrying water from San Luis Reservoir through the 5.3-mile Pacheco Tunnel under Pacheco Pass to Coyote Pumping Plant and Valley Water's Santa Teresa and Rinconada treatment plants.",
		DataSource:      "USBR & Valley Water Public Maps",
		Lines: [][][2]float64{
			{
				{-121.1162, 37.0585}, // San Luis Reservoir
				{-121.2450, 37.0640}, // Pacheco Pumping Plant & Tunnel
				{-121.4350, 37.0420}, // Santa Clara Conduit (Gilroy East)
				{-121.6230, 37.1480}, // Coyote Pumping Plant / Anderson Dam
				{-121.8058, 37.2271}, // Santa Teresa WTP
				{-121.9765, 37.2562}, // Rinconada WTP (Los Gatos)
			},
		},
	},
	{
		Slug:            "california-aqueduct-north",
		Name:            "California Aqueduct (Northern Delta–San Luis Reach)",
		Operator:        "California Department of Water Resources (DWR)",
		SystemPWSIDs:    []string{"CA4310027", "CA4310011", "CA0110001"},
		LengthMiles:     70,
		SourceName:      "Sacramento-San Joaquin Delta (Clifton Court Forebay)",
		DestinationName: "San Luis Reservoir",
		Color:           "#f97316",
		Description:     "Northern trunk of California's 444-mile State Water Project canal conveying Sierra Nevada water from Lake Oroville via the Delta southward to Bethany Reservoir and San Luis Reservoir.",
		DataSource:      "California DWR State Water Project Centerline",
		Lines: [][][2]float64{
			{
				{-121.5570, 37.8295}, // Clifton Court Forebay
				{-121.6225, 37.7800}, // Banks Pumping Plant
				{-121.5050, 37.6520}, // Tracy West
				{-121.3050, 37.4750}, // Patterson West
				{-121.1520, 37.2850}, // Newman / Gustine West
				{-121.1162, 37.0585}, // San Luis Reservoir / O'Neill Forebay
			},
		},
	},
	{
		Slug:            "contra-costa-canal",
		Name:            "Contra Costa Canal & Los Vaqueros Pipeline",
		Operator:        "Contra Costa Water District (CCWD) / USBR",
		SystemPWSIDs:    []string{"CA0710003", "CA0710010"},
		LengthMiles:     48,
		SourceName:      "Sacramento-San Joaquin Delta (Rock Slough & Old River) + Los Vaqueros",
		DestinationName: "Randall-Bold WTP, Bollman WTP & Martinez Reservoir",
		Color:           "#14b8a6",
		Description:     "48-mile canal and pipeline system drawing water from the Sacramento-San Joaquin Delta and Los Vaqueros off-stream reservoir to serve central and eastern Contra Costa County.",
		DataSource:      "CCWD Public System Map & DWR",
		Lines: [][][2]float64{
			{
				{-121.6085, 37.9772}, // Rock Slough Intake
				{-121.6850, 37.9890}, // Oakley
				{-121.7244, 37.9882}, // Randall-Bold WTP
				{-121.8150, 38.0050}, // Antioch
				{-121.9020, 38.0180}, // Pittsburg / Bay Point
				{-122.0120, 37.9920}, // Concord
				{-122.0558, 37.9793}, // Bollman WTP (Concord)
				{-122.1180, 37.9960}, // Martinez Reservoir
			},
			// Old River -> Los Vaqueros Reservoir -> Contra Costa Canal
			{
				{-121.5632, 37.8878}, // Old River Intake
				{-121.7324, 37.8295}, // Los Vaqueros Reservoir
				{-121.7244, 37.9882}, // Los Vaqueros Transfer Pipeline to Randall-Bold
			},
		},
	},
	{
		Slug:            "sonoma-marin-aqueduct",
		Name:            "Russian River / Sonoma-Marin Aqueduct",
		Operator:        "Sonoma Water",
		SystemPWSIDs:    []string{"CA4910020", "CA2110002"},
		LengthMiles:     62,
		SourceName:      "Lake Sonoma & Russian River Collectors (Wohler / Mirabel)",
		DestinationName: "Santa Rosa, Petaluma, Novato & Marin Water (Ignacio)",
		Color:           "#22d3ee",
		Description:     "Regional transmission aqueduct carrying naturally riverbed-filtered Russian River water from Wohler and Mirabel collector wells southward through Sonoma County and into Marin County.",
		DataSource:      "Sonoma Water Public Facilities Map",
		Lines: [][][2]float64{
			{
				{-123.0124, 38.7185}, // Lake Sonoma (Warm Springs Dam)
				{-122.9200, 38.6100}, // Dry Creek
				{-122.8856, 38.5030}, // Wohler / Mirabel Collectors (Russian River)
				{-122.7900, 38.4580}, // Forestville / Santa Rosa West
				{-122.7140, 38.4404}, // Santa Rosa
				{-122.6950, 38.3396}, // Rohnert Park / Cotati
				{-122.6367, 38.2324}, // Petaluma
				{-122.5697, 38.1074}, // Novato
				{-122.5418, 38.0755}, // Ignacio Pump Station (Marin Water Intertie)
				{-122.5311, 37.9735}, // San Rafael
			},
		},
	},
	{
		Slug:            "north-bay-aqueduct",
		Name:            "North Bay Aqueduct (State Water Project)",
		Operator:        "California Department of Water Resources (DWR)",
		SystemPWSIDs:    []string{"CA2810003", "CA4810007", "CA4810003"},
		LengthMiles:     27,
		SourceName:      "Barker Slough Pumping Plant (North Delta)",
		DestinationName: "Fairfield, Vacaville, Vallejo & Napa",
		Color:           "#a78bfa",
		Description:     "27-mile underground pipeline delivering State Water Project water from Barker Slough in the northern Delta to Solano and Napa county water agencies.",
		DataSource:      "California DWR State Water Project Centerline",
		Lines: [][][2]float64{
			{
				{-121.7928, 38.2755}, // Barker Slough Pumping Plant
				{-121.9300, 38.2680}, // Travis AFB / North Bay Regional WTP
				{-122.0450, 38.2500}, // Fairfield
				{-122.1422, 38.2250}, // Cordelia Forebay
				{-122.2122, 38.2155}, // Jamieson Canyon WTP (Napa)
				{-122.2780, 38.2800}, // Napa Terminal Tank
			},
		},
	},
	{
		Slug:            "putah-south-canal",
		Name:            "Putah South Canal (Solano Project)",
		Operator:        "Solano County Water Agency / USBR",
		SystemPWSIDs:    []string{"CA4810007", "CA4810003"},
		LengthMiles:     33,
		SourceName:      "Lake Berryessa (Monticello Dam)",
		DestinationName: "Vacaville, Fairfield, Vallejo & Benicia",
		Color:           "#eab308",
		Description:     "33-mile concrete-lined canal conveying water released from Lake Berryessa at Monticello Dam via Putah Diversion Dam to Solano County cities and farms.",
		DataSource:      "Solano County Water Agency & USBR",
		Lines: [][][2]float64{
			{
				{-122.1043, 38.5133}, // Monticello Dam (Lake Berryessa)
				{-122.0020, 38.4910}, // Putah Diversion Dam (Winters)
				{-121.9850, 38.3620}, // Vacaville
				{-122.0420, 38.2680}, // Fairfield (Waterman WTP)
				{-122.1422, 38.2250}, // Cordelia / Benicia Spur
				{-122.1586, 38.0750}, // Benicia Terminal Reservoir
			},
		},
	},
}

// WaterFeatures lists verified public reservoirs, creeks, rivers, treatment plants,
// and disinfection stations for Bay Area water systems (with match patterns to link SDWIS rows).
var WaterFeatures = []WaterFeatureDef{
	// === Presidio of San Francisco (CA3810700) ===
	{
		Slug:          "lobos-creek",
		Name:          "Lobos Creek (Presidio)",
		FeatureType:   "creek",
		SystemPWSIDs:  []string{"CA3810700"},
		MatchPatterns: []string{"LOBOS CREEK"},
		County:        "SAN FRANCISCO",
		Watershed:     "Lobos Creek Coastal Aquifer",
		CapacityMGD:   1.5,
		ElevationFt:   45,
		Lat:           37.7897,
		Lon:           -122.4810,
		Description:   "San Francisco's last free-flowing natural surface creek, fed by the Lobos Creek coastal sand-dune aquifer in the southwest Presidio. Provides ~70-80% of the Presidio's drinking water.",
		SourceURL:     "https://presidio.gov/about/water-quality-reports",
	},
	{
		Slug:          "presidio-wtp",
		Name:          "Presidio Water Treatment Plant",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA3810700"},
		MatchPatterns: []string{"PRESIDIO WTP"},
		County:        "SAN FRANCISCO",
		Watershed:     "Lobos Creek",
		CapacityMGD:   2.5,
		ElevationFt:   60,
		Lat:           37.7912,
		Lon:           -122.4803,
		Description:   "Conventional surface water treatment facility at 1773 Gibson Rd in the Presidio (coagulation, rapid mix, flocculation, sedimentation, granular media filtration, pre/post chlorination, pH adjustment, and fluoridation) treating Lobos Creek water.",
		SourceURL:     "https://presidio.gov/about/water-quality-reports",
	},
	{
		Slug:          "presidio-arguello-gate-intertie",
		Name:          "Arguello Gate SFPUC Intertie",
		FeatureType:   "intertie",
		SystemPWSIDs:  []string{"CA3810700", "CA3810001"},
		MatchPatterns: []string{"ARGUELLO GATE", "METERED SFWD"},
		County:        "SAN FRANCISCO",
		Watershed:     "SFPUC Regional Intertie",
		Lat:           37.7891,
		Lon:           -122.4586,
		Description:   "Metered wholesale interconnection where the Presidio purchases treated SFPUC Regional Water System (Hetch Hetchy) water to supplement Lobos Creek supply.",
		SourceURL:     "https://presidio.gov/about/water-quality-reports",
	},

	// === SFPUC Regional Water System (CA3810001) & City Distribution (CA3810011) ===
	{
		Slug:          "hetch-hetchy-reservoir",
		Name:          "Hetch Hetchy Reservoir (O'Shaughnessy Dam)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810001"},
		MatchPatterns: []string{"HETCH HETCHY"},
		County:        "TUOLUMNE",
		Watershed:     "Upper Tuolumne River (Yosemite National Park)",
		CapacityAF:    360360,
		ElevationFt:   3812,
		Lat:           37.9475,
		Lon:           -119.7877,
		Description:   "Primary Sierra Nevada snowmelt reservoir in Yosemite National Park providing ~85% of the SFPUC Regional Water System's supply. Its pristine granite watershed is one of only a handful of unfiltered drinking water sources in the U.S.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "cherry-lake",
		Name:          "Cherry Lake (Cherry Valley Reservoir)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810001"},
		MatchPatterns: []string{"CHERRY RESERVOIR", "CHERRY CREEK"},
		County:        "TUOLUMNE",
		Watershed:     "Cherry Creek / Tuolumne River",
		CapacityAF:    273300,
		ElevationFt:   4700,
		Lat:           37.9735,
		Lon:           -119.9145,
		Description:   "Largest reservoir in the Hetch Hetchy Regional Water System (Stanislaus National Forest), providing drought storage, hydropower, and Tuolumne River releases.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "lake-eleanor",
		Name:          "Lake Eleanor",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810001"},
		MatchPatterns: []string{"LAKE ELEANOR"},
		County:        "TUOLUMNE",
		Watershed:     "Eleanor Creek / Yosemite National Park",
		CapacityAF:    27100,
		ElevationFt:   4660,
		Lat:           37.9765,
		Lon:           -119.8780,
		Description:   "High-Sierra reservoir inside Yosemite National Park connected via tunnel to Cherry Lake to support SFPUC power generation and water supply.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "early-intake-reservoir",
		Name:          "Early Intake Reservoir",
		FeatureType:   "intake",
		SystemPWSIDs:  []string{"CA3810001"},
		MatchPatterns: []string{"EARLY INTAKE"},
		County:        "TUOLUMNE",
		Watershed:     "Tuolumne River",
		ElevationFt:   2346,
		Lat:           37.8788,
		Lon:           -119.9675,
		Description:   "Diversion reservoir and Kirkwood Powerhouse junction where Hetch Hetchy water enters the 19-mile Mountain Tunnel.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "moccasin-reservoir",
		Name:          "Moccasin Reservoir",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810001"},
		MatchPatterns: []string{"MOCCASIN RESERVOIR"},
		County:        "TUOLUMNE",
		Watershed:     "Tuolumne River / Sierra Foothills",
		CapacityAF:    505,
		ElevationFt:   924,
		Lat:           37.8109,
		Lon:           -120.3016,
		Description:   "Afterbay and regulating reservoir below Moccasin Powerhouse where Hetch Hetchy snowmelt enters the Foothill Tunnel toward the Central Valley.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "tesla-disinfection-facility",
		Name:          "Tesla Disinfection Facility (UV & Chlorine)",
		FeatureType:   "disinfection",
		SystemPWSIDs:  []string{"CA3810001"},
		MatchPatterns: []string{"TESLA DISINFECTION", "TESLA"},
		County:        "SAN JOAQUIN",
		Watershed:     "Hetch Hetchy Aqueduct",
		CapacityMGD:   315,
		ElevationFt:   400,
		Lat:           37.6512,
		Lon:           -121.5293,
		Description:   "One of the largest ultraviolet (UV) disinfection facilities in North America (315 MGD capacity). Treats unfiltered Hetch Hetchy water with UV light, chlorine, sodium hydroxide (pH), and fluoride before it enters the Coast Range Tunnel.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "rock-river-lime-station",
		Name:          "Rock River Lime Station",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA3810001"},
		MatchPatterns: []string{"ROCK RIVER LIME"},
		County:        "STANISLAUS",
		Watershed:     "Hetch Hetchy Aqueduct",
		Lat:           37.7520,
		Lon:           -120.8580,
		Description:   "SFPUC corrosion-control and pH adjustment lime dosing facility along the San Joaquin Pipelines.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "alameda-east-portal",
		Name:          "Alameda East Portal Terminus",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA3810001"},
		MatchPatterns: []string{"ALAMEDA EAST PORTAL"},
		County:        "ALAMEDA",
		Watershed:     "Alameda Creek Watershed",
		Lat:           37.5892,
		Lon:           -121.8295,
		Description:   "Western exit of the 25-mile Coast Range Tunnel where Hetch Hetchy water enters Sunol Valley and receives chlorination management.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "sunol-valley-wtp",
		Name:          "Sunol Valley Water Treatment Plant",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA3810001"},
		MatchPatterns: []string{"SUNOL VALLEY WATER TREATMENT", "SUNOL VALLEY CHLORAMINATION", "SUNOL FILTERS"},
		County:        "ALAMEDA",
		Watershed:     "Alameda Creek Watershed",
		CapacityMGD:   160,
		ElevationFt:   340,
		Lat:           37.5855,
		Lon:           -121.8832,
		Description:   "Major SFPUC filtration and chloramination plant (160 MGD) treating local runoff from Calaveras and San Antonio reservoirs and blending it with Hetch Hetchy water.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "calaveras-reservoir",
		Name:          "Calaveras Reservoir",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810001"},
		MatchPatterns: []string{"CALAVERAS RESERVOIR"},
		County:        "ALAMEDA",
		Watershed:     "Alameda Creek Watershed",
		CapacityAF:    96850,
		ElevationFt:   756,
		Lat:           37.4926,
		Lon:           -121.8169,
		Description:   "Largest local Bay Area reservoir in the SFPUC system (straddling Alameda & Santa Clara counties), supplying raw water to Sunol Valley WTP.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "san-antonio-reservoir",
		Name:          "San Antonio Reservoir",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810001"},
		MatchPatterns: []string{"SAN ANTONIO RESERVOIR"},
		County:        "ALAMEDA",
		Watershed:     "Alameda Creek Watershed",
		CapacityAF:    50500,
		ElevationFt:   460,
		Lat:           37.5730,
		Lon:           -121.8490,
		Description:   "Local SFPUC Alameda watershed reservoir storing both local runoff and Hetch Hetchy water before treatment at Sunol Valley WTP.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "crystal-springs-reservoir",
		Name:          "Crystal Springs Reservoir (Upper & Lower)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810001"},
		MatchPatterns: []string{"CRYSTAL SPRINGS"},
		County:        "SAN MATEO",
		Watershed:     "Peninsula Watershed (San Mateo Creek)",
		CapacityAF:    69300,
		ElevationFt:   285,
		Lat:           37.5284,
		Lon:           -122.3627,
		Description:   "Iconic San Andreas Rift Valley reservoir storing Peninsula watershed runoff and Hetch Hetchy deliveries arriving through Pulgas Water Temple.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "san-andreas-reservoir",
		Name:          "San Andreas Reservoir",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810001"},
		MatchPatterns: []string{"SAN ANDREAS RESERVOIR"},
		County:        "SAN MATEO",
		Watershed:     "Peninsula Watershed",
		CapacityAF:    19000,
		ElevationFt:   446,
		Lat:           37.5825,
		Lon:           -122.4112,
		Description:   "Peninsula terminal reservoir feeding raw water directly to the Harry Tracy Water Treatment Plant in San Bruno.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "pilarcitos-reservoir",
		Name:          "Pilarcitos Reservoir",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810001"},
		MatchPatterns: []string{"PILARCITOS RESERVOIR"},
		County:        "SAN MATEO",
		Watershed:     "Pilarcitos Creek Coastal Watershed",
		CapacityAF:    3100,
		ElevationFt:   698,
		Lat:           37.5476,
		Lon:           -122.4214,
		Description:   "Coastal Santa Cruz Mountains reservoir (built 1866) conveying local rainfall into San Andreas and Crystal Springs reservoirs.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "harry-tracy-wtp",
		Name:          "Harry Tracy Water Treatment Plant",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA3810001"},
		MatchPatterns: []string{"HARRY TRACY"},
		County:        "SAN MATEO",
		Watershed:     "Peninsula Watershed",
		CapacityMGD:   140,
		ElevationFt:   495,
		Lat:           37.6247,
		Lon:           -122.4357,
		Description:   "Primary SFPUC Peninsula water treatment plant (140 MGD) in San Bruno using ozonation, coagulation, flocculation, anthracite/sand filtration, fluoridation, and chloramination for San Francisco and northern Peninsula cities.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "sf-sunset-reservoir",
		Name:          "Sunset Reservoir (San Francisco)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810011", "CA3810001", "CA3810700"},
		MatchPatterns: []string{"SUNSET RESERVOIR"},
		County:        "SAN FRANCISCO",
		Watershed:     "SFPUC Terminal Storage (Sunset District)",
		CapacityAF:    542,
		ElevationFt:   385,
		Lat:           37.75099,
		Lon:           -122.48380,
		Description:   "San Francisco's largest in-city drinking water reservoir (176.7 million gallons across North & South basins between 24th–28th Ave and Ortega–Quintara). Receives treated Hetch Hetchy & Peninsula water from Harry Tracy WTP blended with Westside groundwater, and is topped with a 5-megawatt solar array.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "sf-university-mound-reservoir",
		Name:          "University Mound Reservoir (San Francisco)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810011", "CA3810001"},
		MatchPatterns: []string{"UNIVERSITY MOUND"},
		County:        "SAN FRANCISCO",
		Watershed:     "SFPUC Terminal Storage (Portola)",
		CapacityAF:    432,
		ElevationFt:   172,
		Lat:           37.72680,
		Lon:           -122.41241,
		Description:   "Major 140.9-million-gallon covered SFPUC terminal reservoir in the Portola district supplying downtown, Mission, SoMa, and eastern San Francisco.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "sf-merced-manor-reservoir",
		Name:          "Merced Manor Reservoir (San Francisco)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810011", "CA3810001"},
		MatchPatterns: []string{"MERCED MANOR"},
		County:        "SAN FRANCISCO",
		Watershed:     "SFPUC Terminal Storage (Parkside)",
		CapacityAF:    29,
		ElevationFt:   188,
		Lat:           37.73334,
		Lon:           -122.47856,
		Description:   "9.5-million-gallon covered SFPUC storage reservoir at Sloat Blvd & 22nd Ave along the Sunset transmission corridor serving southwestern San Francisco.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "sf-college-hill-reservoir",
		Name:          "College Hill Reservoir (San Francisco)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810011", "CA3810001"},
		MatchPatterns: []string{"COLLEGE HILL"},
		County:        "SAN FRANCISCO",
		Watershed:     "SFPUC In-City Distribution Storage (Bernal Heights)",
		CapacityAF:    40,
		ElevationFt:   255,
		Lat:           37.74300,
		Lon:           -122.41700,
		Description:   "13-million-gallon covered SFPUC distribution reservoir in Bernal Heights near Cortland Ave & Elsie St serving central and eastern San Francisco.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "sf-lombard-reservoir",
		Name:          "Lombard Reservoir (San Francisco)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810011", "CA3810001"},
		MatchPatterns: []string{"LOMBARD"},
		County:        "SAN FRANCISCO",
		Watershed:     "SFPUC In-City Distribution Storage (Russian Hill)",
		CapacityAF:    18,
		ElevationFt:   305,
		Lat:           37.80146,
		Lon:           -122.42010,
		Description:   "6-million-gallon covered SFPUC distribution reservoir on Russian Hill (Lombard & Hyde St), topped by George Sterling Park, serving northern San Francisco.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},
	{
		Slug:          "ybi-water-storage-tanks",
		Name:          "Yerba Buena Island Water Storage Tanks (Treasure Island)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810702", "CA3810011"},
		MatchPatterns: []string{"YERBA BUENA", "TREASURE ISLAND"},
		County:        "SAN FRANCISCO",
		Watershed:     "SFPUC / TIDA Bay Bridge Water Supply",
		CapacityAF:    12,
		ElevationFt:   240,
		Lat:           37.81130,
		Lon:           -122.36597,
		Description:   "SFPUC/TIDA hilltop potable water storage tanks on Yerba Buena Island fed by the Bay Bridge water transmission pipeline from San Francisco, providing drinking water and 3-day emergency/firefighting storage for Treasure Island and YBI.",
		SourceURL:     "https://www.sfpuc.gov/construction-contracts/construction-projects/treasure-island-infrastructure",
	},
	{
		Slug:          "presidio-main-post-reservoir",
		Name:          "Presidio Drinking Water Reservoir (6 MG)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA3810700"},
		MatchPatterns: []string{"PRESIDIO RESERVOIR", "MAIN POST RESERVOIR"},
		County:        "SAN FRANCISCO",
		Watershed:     "Presidio Trust Potable Storage",
		CapacityAF:    18.4,
		ElevationFt:   335,
		Lat:           37.79500,
		Lon:           -122.46600,
		Description:   "6-million-gallon covered potable water storage reservoir operated by the Presidio Trust, storing treated Lobos Creek and supplemental SFPUC water for gravity-fed distribution across the Presidio.",
		SourceURL:     "https://presidio.gov/about/water-quality-reports",
	},
	{
		Slug:          "sf-westside-groundwater",
		Name:          "San Francisco Westside Groundwater Basin Wells",
		FeatureType:   "groundwater_basin",
		SystemPWSIDs:  []string{"CA3810011", "CA3810001"},
		MatchPatterns: []string{"WEST SUNSET", "SOUTH SUNSET", "LAKE MERCED", "ZOO WELL", "COLMA BART", "SERRAMONTE", "HICKEY WELL", "MILLBRAE YARD", "MISSION WELL"},
		County:        "SAN FRANCISCO",
		Watershed:     "Westside Groundwater Basin",
		CapacityMGD:   4.0,
		Lat:           37.7345,
		Lon:           -122.4950,
		Description:   "Local groundwater supply wells in western San Francisco (Sunset, Zoo, Lake Merced) and northern San Mateo County providing drought resilience blended into SFPUC's Sunset Reservoir.",
		SourceURL:     "https://www.sfpuc.gov/about-us/our-systems/water-system",
	},

	// === EBMUD (CA0110005) ===
	{
		Slug:          "pardee-reservoir",
		Name:          "Pardee Reservoir (Mokelumne River)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA0110005"},
		MatchPatterns: []string{"PARDEE RESERVOIR"},
		County:        "AMADOR",
		Watershed:     "Mokelumne River Watershed (Sierra Nevada)",
		CapacityAF:    197950,
		ElevationFt:   568,
		Lat:           38.2571,
		Lon:           -120.8501,
		Description:   "EBMUD's primary Sierra Nevada snowmelt reservoir on the Mokelumne River, feeding ~90% of the East Bay's drinking water via the 95-mile Mokelumne Aqueduct.",
		SourceURL:     "https://www.ebmud.com/water/about-your-water/water-supply",
	},
	{
		Slug:          "briones-reservoir",
		Name:          "Briones Reservoir",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA0110005"},
		MatchPatterns: []string{"BRIONES RESERVOIR"},
		County:        "CONTRA COSTA",
		Watershed:     "Bear Creek / East Bay Hills",
		CapacityAF:    60510,
		ElevationFt:   576,
		Lat:           37.9125,
		Lon:           -122.2085,
		Description:   "EBMUD's largest local East Bay terminal reservoir, storing both local runoff and Mokelumne water for peak summer and emergency supply.",
		SourceURL:     "https://www.ebmud.com/water/about-your-water/water-supply",
	},
	{
		Slug:          "san-pablo-reservoir",
		Name:          "San Pablo Reservoir",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA0110005"},
		MatchPatterns: []string{"SAN PABLO RESERVOIR", "SAN PABLO WTP"},
		County:        "CONTRA COSTA",
		Watershed:     "San Pablo Creek",
		CapacityAF:    38600,
		ElevationFt:   315,
		Lat:           37.9441,
		Lon:           -122.2602,
		Description:   "Local EBMUD terminal reservoir supplying the Sobrante and San Pablo water treatment plants.",
		SourceURL:     "https://www.ebmud.com/water/about-your-water/water-supply",
	},
	{
		Slug:          "ebmud-summit-reservoir-berkeley",
		Name:          "Summit Reservoir (Berkeley Hills · EBMUD)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA0110005"},
		MatchPatterns: []string{"SUMMIT RESERVOIR"},
		County:        "ALAMEDA",
		Watershed:     "EBMUD Distribution Storage (Berkeley / Kensington)",
		CapacityAF:    10.7,
		ElevationFt:   815,
		Lat:           37.90395,
		Lon:           -122.27062,
		Description:   "EBMUD's iconic Berkeley Hills distribution reservoir at 416 Spruce St & Grizzly Peak Blvd. Originally built in 1891 as a 37-million-gallon open-cut basin and replaced in 2019–2020 with a modern seismic 3.5-million-gallon partially buried concrete tank and upgraded pumping plants.",
		SourceURL:     "https://www.ebmud.com/water/about-your-water/water-supply",
	},
	{
		Slug:          "ebmud-berryman-reservoir-berkeley",
		Name:          "Berryman Reservoir (Berkeley Hills · EBMUD)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA0110005"},
		MatchPatterns: []string{"BERRYMAN RESERVOIR"},
		County:        "ALAMEDA",
		Watershed:     "EBMUD Distribution Storage (North Berkeley)",
		CapacityAF:    8.0,
		ElevationFt:   510,
		Lat:           37.88414,
		Lon:           -122.26197,
		Description:   "EBMUD potable distribution storage reservoir on Euclid Ave in North Berkeley, seismically rebuilt as a 2.6-million-gallon tank engineered for proximity to the Hayward Fault.",
		SourceURL:     "https://www.ebmud.com/water/about-your-water/water-supply",
	},
	{
		Slug:          "ebmud-claremont-reservoir",
		Name:          "Claremont Reservoir (Berkeley / Oakland · EBMUD)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA0110005"},
		MatchPatterns: []string{"CLAREMONT RESERVOIR"},
		County:        "ALAMEDA",
		Watershed:     "EBMUD Claremont Pressure Zone",
		CapacityAF:    9.0,
		ElevationFt:   440,
		Lat:           37.85754,
		Lon:           -122.23823,
		Description:   "EBMUD covered drinking-water distribution reservoir serving the Claremont pressure zone along the Berkeley/Oakland hills border.",
		SourceURL:     "https://www.ebmud.com/water/about-your-water/water-supply",
	},
	{
		Slug:          "upper-san-leandro-reservoir",
		Name:          "Upper San Leandro Reservoir & WTP",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA0110005"},
		MatchPatterns: []string{"UPPER SAN LEANDRO"},
		County:        "ALAMEDA",
		Watershed:     "San Leandro Creek",
		CapacityAF:    41436,
		CapacityMGD:   70,
		Lat:           37.7755,
		Lon:           -122.1260,
		Description:   "Local EBMUD watershed reservoir and conventional water treatment plant serving Oakland, San Leandro, Castro Valley, and Alameda.",
		SourceURL:     "https://www.ebmud.com/water/about-your-water/water-supply",
	},
	{
		Slug:          "orinda-wtp",
		Name:          "Orinda Water Treatment Plant (EBMUD)",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA0110005"},
		MatchPatterns: []string{"ORINDA WTP"},
		County:        "CONTRA COSTA",
		Watershed:     "Mokelumne Aqueduct",
		CapacityMGD:   200,
		Lat:           37.8780,
		Lon:           -122.1818,
		Description:   "EBMUD's largest inline filtration and UV/chloramination treatment plant (200 MGD), treating Mokelumne Aqueduct water for Oakland, Berkeley, Emeryville, Piedmont, and Alameda.",
		SourceURL:     "https://www.ebmud.com/water/about-your-water/water-supply",
	},
	{
		Slug:          "walnut-creek-wtp",
		Name:          "Walnut Creek Water Treatment Plant (EBMUD)",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA0110005"},
		MatchPatterns: []string{"WALNUT CREEK WTP"},
		County:        "CONTRA COSTA",
		Watershed:     "Mokelumne Aqueduct",
		CapacityMGD:   115,
		Lat:           37.9165,
		Lon:           -122.0540,
		Description:   "EBMUD inline filtration plant treating Mokelumne River snowmelt for Walnut Creek, San Ramon Valley, Alamo, and Danville.",
		SourceURL:     "https://www.ebmud.com/water/about-your-water/water-supply",
	},
	{
		Slug:          "lafayette-wtp",
		Name:          "Lafayette Water Treatment Plant (EBMUD)",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA0110005"},
		MatchPatterns: []string{"LAFAYETTE WTP"},
		County:        "CONTRA COSTA",
		Watershed:     "Mokelumne Aqueduct",
		CapacityMGD:   50,
		Lat:           37.8938,
		Lon:           -122.1194,
		Description:   "EBMUD treatment facility serving Lafayette, Moraga, and Orinda along the Mokelumne Aqueduct corridor.",
		SourceURL:     "https://www.ebmud.com/water/about-your-water/water-supply",
	},
	{
		Slug:          "sobrante-wtp",
		Name:          "Sobrante Water Treatment Plant (EBMUD)",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA0110005"},
		MatchPatterns: []string{"SOBRANTE WTP"},
		County:        "CONTRA COSTA",
		Watershed:     "San Pablo Creek",
		CapacityMGD:   60,
		Lat:           37.9688,
		Lon:           -122.2886,
		Description:   "EBMUD ozone & filtration plant treating San Pablo and Briones reservoir water for Richmond, El Cerrito, Pinole, and Hercules.",
		SourceURL:     "https://www.ebmud.com/water/about-your-water/water-supply",
	},

	// === Valley Water (CA4310027) & San Jose Water (CA4310011) ===
	{
		Slug:          "san-luis-reservoir",
		Name:          "San Luis Reservoir (SWP / CVP)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA4310027", "CA4310011"},
		MatchPatterns: []string{"SAN LUIS", "PACHECO"},
		County:        "MERCED",
		Watershed:     "Sacramento-San Joaquin Delta (SWP & CVP)",
		CapacityAF:    2041000,
		ElevationFt:   544,
		Lat:           37.0585,
		Lon:           -121.1162,
		Description:   "Massive 2-million-acre-foot off-stream reservoir jointly operated by DWR and USBR, storing Sierra snowmelt pumped from the Delta for delivery into Santa Clara County via the San Felipe / Pacheco Tunnel.",
		SourceURL:     "https://www.valleywater.org/your-water/where-your-water-comes",
	},
	{
		Slug:          "banks-pumping-plant-delta",
		Name:          "Harvey O. Banks Pumping Plant (Sacramento-San Joaquin Delta)",
		FeatureType:   "intake",
		SystemPWSIDs:  []string{"CA4310027", "CA0110001"},
		MatchPatterns: []string{"SOUTH BAY AQUEDUCT", "STATE WATER PROJECT", "DELTA"},
		County:        "ALAMEDA",
		Watershed:     "Sacramento-San Joaquin Delta / Feather River",
		Lat:           37.7800,
		Lon:           -121.6225,
		Description:   "Headworks of the California Aqueduct and South Bay Aqueduct, lifting Feather River / Lake Oroville water from Clifton Court Forebay into Bethany Reservoir.",
		SourceURL:     "https://water.ca.gov/Programs/State-Water-Project",
	},
	{
		Slug:          "rinconada-wtp",
		Name:          "Rinconada Water Treatment Plant (Valley Water)",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA4310027", "CA4310011"},
		MatchPatterns: []string{"RINCONADA"},
		County:        "SANTA CLARA",
		Watershed:     "SWP / CVP Imported Supply",
		CapacityMGD:   80,
		Lat:           37.2562,
		Lon:           -121.9765,
		Description:   "Valley Water's west-side treatment plant in Los Gatos serving San Jose, Sunnyvale, Santa Clara, Cupertino, Campbell, and Saratoga.",
		SourceURL:     "https://www.valleywater.org/your-water/water-treatment",
	},
	{
		Slug:          "penitencia-wtp",
		Name:          "Penitencia Water Treatment Plant (Valley Water)",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA4310027", "CA4310011"},
		MatchPatterns: []string{"PENITENCIA"},
		County:        "SANTA CLARA",
		Watershed:     "South Bay Aqueduct (SWP)",
		CapacityMGD:   40,
		Lat:           37.3924,
		Lon:           -121.8323,
		Description:   "Ozone + conventional filtration plant in East San Jose treating State Water Project water from the South Bay Aqueduct.",
		SourceURL:     "https://www.valleywater.org/your-water/water-treatment",
	},
	{
		Slug:          "santa-teresa-wtp",
		Name:          "Santa Teresa Water Treatment Plant (Valley Water)",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA4310027", "CA4310011"},
		MatchPatterns: []string{"SANTA TERESA"},
		County:        "SANTA CLARA",
		Watershed:     "San Felipe (CVP) & Local Reservoirs",
		CapacityMGD:   100,
		Lat:           37.2271,
		Lon:           -121.8058,
		Description:   "Valley Water's largest treatment plant (100 MGD) in South San Jose using ozone, filtration, and chloramination.",
		SourceURL:     "https://www.valleywater.org/your-water/water-treatment",
	},
	{
		Slug:          "montevina-saratoga-wtp",
		Name:          "Montevina & Saratoga Water Treatment Plants (San Jose Water)",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA4310011"},
		MatchPatterns: []string{"MONTEVINA", "SARATOGA WTP"},
		County:        "SANTA CLARA",
		Watershed:     "Los Gatos Creek / Santa Cruz Mountains",
		CapacityMGD:   30,
		Lat:           37.2036,
		Lon:           -121.9942,
		Description:   "Ultrafiltration surface water treatment facilities treating local Santa Cruz Mountains runoff from Los Gatos Creek and Saratoga Creek.",
		SourceURL:     "https://www.sjwater.com/our-water",
	},
	{
		Slug:          "santa-clara-groundwater-basin",
		Name:          "Santa Clara Subbasin Groundwater Aquifer",
		FeatureType:   "groundwater_basin",
		SystemPWSIDs:  []string{"CA4310011", "CA4310027"},
		MatchPatterns: []string{"WELL", "CHLORINATION STATION"},
		County:        "SANTA CLARA",
		Watershed:     "Santa Clara Valley Groundwater Subbasin",
		Lat:           37.3100,
		Lon:           -121.9200,
		Description:   "Deep alluvial aquifer recharged by Valley Water percolation ponds, supplying roughly 40% of San Jose Water's potable water.",
		SourceURL:     "https://www.valleywater.org/your-water/where-your-water-comes",
	},

	// === Contra Costa Water District (CA0710003 / CA0710010) ===
	{
		Slug:          "los-vaqueros-reservoir",
		Name:          "Los Vaqueros Reservoir",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA0710003", "CA0710010"},
		MatchPatterns: []string{"LOS VAQUEROS"},
		County:        "CONTRA COSTA",
		Watershed:     "Kellogg Creek / Delta Off-Stream Storage",
		CapacityAF:    160000,
		ElevationFt:   472,
		Lat:           37.8295,
		Lon:           -121.7324,
		Description:   "160,000 acre-foot off-stream reservoir filled when Delta water quality is highest, providing salinity control and drought protection for Contra Costa County.",
		SourceURL:     "https://www.ccwater.com/149/Water-Supply",
	},
	{
		Slug:          "ccwd-old-river-intake",
		Name:          "Old River & Rock Slough Delta Intakes",
		FeatureType:   "intake",
		SystemPWSIDs:  []string{"CA0710003"},
		MatchPatterns: []string{"OLD RIVER", "ROCK SLOUGH", "MIDDLE RIVER", "MALLARD SLOUGH"},
		County:        "CONTRA COSTA",
		Watershed:     "Sacramento-San Joaquin Delta",
		Lat:           37.8878,
		Lon:           -121.5632,
		Description:   "Primary Sacramento-San Joaquin Delta surface water intakes supplying raw water to Los Vaqueros Reservoir and the Contra Costa Canal.",
		SourceURL:     "https://www.ccwater.com/149/Water-Supply",
	},
	{
		Slug:          "bollman-wtp",
		Name:          "Ralph D. Bollman Water Treatment Plant (CCWD)",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA0710003"},
		MatchPatterns: []string{"BOLLMAN"},
		County:        "CONTRA COSTA",
		Watershed:     "Contra Costa Canal",
		CapacityMGD:   75,
		Lat:           37.9793,
		Lon:           -122.0558,
		Description:   "CCWD's flagship 75 MGD ozone and deep-bed granular activated carbon (GAC) filtration facility in Concord.",
		SourceURL:     "https://www.ccwater.com/164/Bollman-Water-Treatment-Plant",
	},
	{
		Slug:          "randall-bold-wtp",
		Name:          "Randall-Bold Water Treatment Plant",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA0710010", "CA0710003"},
		MatchPatterns: []string{"RANDALL-BOLD", "RANDALL BOLD"},
		County:        "CONTRA COSTA",
		Watershed:     "Contra Costa Canal",
		CapacityMGD:   50,
		Lat:           37.9882,
		Lon:           -121.7244,
		Description:   "50 MGD ozone & filtration treatment plant in Oakley jointly operated by CCWD and Diablo Water District.",
		SourceURL:     "https://www.ccwater.com/165/Randall-Bold-Water-Treatment-Plant",
	},

	// === Marin Water (CA2110002) & Sonoma Water (CA4910020) ===
	{
		Slug:          "kent-lake",
		Name:          "Kent Lake (Mt. Tamalpais Watershed)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA2110002"},
		MatchPatterns: []string{"KENT LAKE"},
		County:        "MARIN",
		Watershed:     "Lagunitas Creek / Mt. Tamalpais",
		CapacityAF:    32895,
		ElevationFt:   356,
		Lat:           37.9940,
		Lon:           -122.7010,
		Description:   "Marin Water's largest local reservoir on Lagunitas Creek, capturing coastal rainfall from the slopes of Mt. Tamalpais.",
		SourceURL:     "https://www.marinwater.org/where-our-water-comes",
	},
	{
		Slug:          "alpine-lake",
		Name:          "Alpine Lake",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA2110002"},
		MatchPatterns: []string{"ALPINE LAKE"},
		County:        "MARIN",
		Watershed:     "Lagunitas Creek / Mt. Tamalpais",
		CapacityAF:    8891,
		ElevationFt:   646,
		Lat:           37.9395,
		Lon:           -122.6370,
		Description:   "Upper Lagunitas Creek watershed reservoir feeding into Bon Tempe and Kent lakes.",
		SourceURL:     "https://www.marinwater.org/where-our-water-comes",
	},
	{
		Slug:          "bon-tempe-lake-wtp",
		Name:          "Bon Tempe Lake & Water Treatment Plant",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA2110002"},
		MatchPatterns: []string{"BON TEMPE", "BTTP"},
		County:        "MARIN",
		Watershed:     "Mt. Tamalpais Watershed",
		CapacityAF:    4017,
		CapacityMGD:   20,
		Lat:           37.9570,
		Lon:           -122.6085,
		Description:   "Local Marin Water reservoir and treatment plant serving southern and central Marin County.",
		SourceURL:     "https://www.marinwater.org/where-our-water-comes",
	},
	{
		Slug:          "san-geronimo-wtp",
		Name:          "San Geronimo Water Treatment Plant (Marin Water)",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA2110002"},
		MatchPatterns: []string{"SAN GERONIMO", "NICASIO"},
		County:        "MARIN",
		Watershed:     "Lagunitas & Nicasio Creeks",
		CapacityMGD:   35,
		Lat:           38.0128,
		Lon:           -122.6512,
		Description:   "Marin Water's primary surface water treatment plant treating Kent Lake, Nicasio, and Soulajule reservoir water.",
		SourceURL:     "https://www.marinwater.org/where-our-water-comes",
	},
	{
		Slug:          "ignacio-pump-station",
		Name:          "Ignacio Pump Station (Sonoma–Marin Intertie)",
		FeatureType:   "intertie",
		SystemPWSIDs:  []string{"CA2110002", "CA4910020"},
		MatchPatterns: []string{"IGNACIO PUMP"},
		County:        "MARIN",
		Watershed:     "Russian River Intertie",
		Lat:           38.0755,
		Lon:           -122.5418,
		Description:   "Interconnection station where Marin Water receives treated Russian River water imported from Sonoma Water.",
		SourceURL:     "https://www.marinwater.org/where-our-water-comes",
	},
	{
		Slug:          "russian-river-wohler-collectors",
		Name:          "Russian River Ranney Collectors (Wohler & Mirabel)",
		FeatureType:   "intake",
		SystemPWSIDs:  []string{"CA4910020"},
		MatchPatterns: []string{"WOHLER", "MIRABEL", "COLLECTOR", "RUSSIAN RIVER"},
		County:        "SONOMA",
		Watershed:     "Russian River Watershed",
		CapacityMGD:   92,
		Lat:           38.5030,
		Lon:           -122.8856,
		Description:   "Six deep Ranney collector wells 60-90 feet beneath the Russian River gravel bed that naturally filter river water before chlorination and pH adjustment.",
		SourceURL:     "https://www.sonomawater.org/water-supply",
	},
	{
		Slug:          "lake-sonoma",
		Name:          "Lake Sonoma (Warm Springs Dam)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA4910020"},
		MatchPatterns: []string{"LAKE SONOMA", "WARM SPRINGS"},
		County:        "SONOMA",
		Watershed:     "Dry Creek / Russian River",
		CapacityAF:    381000,
		ElevationFt:   451,
		Lat:           38.7185,
		Lon:           -123.0124,
		Description:   "Major reservoir operated by the U.S. Army Corps of Engineers & Sonoma Water, sustaining summer Russian River flows for over 600,000 Sonoma & Marin residents.",
		SourceURL:     "https://www.sonomawater.org/water-supply",
	},

	// === Napa & Solano ===
	{
		Slug:          "lake-hennessey-wtp",
		Name:          "Lake Hennessey & Treatment Plant (Napa)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA2810003"},
		MatchPatterns: []string{"HENNESSEY", "CONN DAM"},
		County:        "NAPA",
		Watershed:     "Conn Creek / Napa River",
		CapacityAF:    31000,
		CapacityMGD:   20,
		Lat:           38.4852,
		Lon:           -122.3690,
		Description:   "City of Napa's primary local surface water reservoir and treatment plant in Conn Valley.",
		SourceURL:     "https://www.cityofnapa.org/224/Water-Division",
	},
	{
		Slug:          "jamieson-canyon-wtp",
		Name:          "Edward I. Barwick Jamieson Canyon WTP (Napa)",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA2810003"},
		MatchPatterns: []string{"JAMIESON", "JAMESON"},
		County:        "NAPA",
		Watershed:     "North Bay Aqueduct (SWP)",
		CapacityMGD:   20,
		Lat:           38.2155,
		Lon:           -122.2122,
		Description:   "Ozone and filtration plant treating State Water Project water delivered via the North Bay Aqueduct for Napa.",
		SourceURL:     "https://www.cityofnapa.org/224/Water-Division",
	},
	{
		Slug:          "lake-berryessa",
		Name:          "Lake Berryessa (Monticello Dam)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA4810007", "CA4810003"},
		MatchPatterns: []string{"BERRYESSA", "PUTAH", "SOLANO"},
		County:        "NAPA",
		Watershed:     "Putah Creek",
		CapacityAF:    1602000,
		ElevationFt:   440,
		Lat:           38.5133,
		Lon:           -122.1043,
		Description:   "1.6 million acre-foot Solano Project reservoir feeding the Putah South Canal for Vacaville, Fairfield, Vallejo, Suisun City, and Benicia.",
		SourceURL:     "https://www.scwa2.com/water-supply/",
	},
	{
		Slug:          "barker-slough-intake",
		Name:          "Barker Slough Pumping Plant (North Bay Aqueduct)",
		FeatureType:   "intake",
		SystemPWSIDs:  []string{"CA2810003", "CA4810007", "CA4810003"},
		MatchPatterns: []string{"BARKER SLOUGH", "NORTH BAY AQUEDUCT", "CACHE SLOUGH"},
		County:        "SOLANO",
		Watershed:     "North Sacramento-San Joaquin Delta",
		Lat:           38.2755,
		Lon:           -121.7928,
		Description:   "Northern Delta intake pumping State Water Project water into the 27-mile North Bay Aqueduct.",
		SourceURL:     "https://water.ca.gov/Programs/State-Water-Project",
	},
	{
		Slug:          "acwd-wtp2-fremont",
		Name:          "ACWD Water Treatment Plant No. 2 (Fremont)",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA0110001"},
		MatchPatterns: []string{"WTP2", "WATER TREATMENT PLANT NO. 2", "MISSION SAN JOSE"},
		County:        "ALAMEDA",
		Watershed:     "South Bay Aqueduct (SWP)",
		CapacityMGD:   28,
		Lat:           37.5470,
		Lon:           -121.9265,
		Description:   "Alameda County Water District's ozone & filtration treatment plant treating State Water Project water from the South Bay Aqueduct.",
		SourceURL:     "https://www.acwd.org/125/Water-Supply",
	},
}
