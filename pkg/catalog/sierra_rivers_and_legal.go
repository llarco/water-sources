package catalog

// LegalWaterRecordDef captures verified public water rights (eWRIMS), landmark court
// adjudications, SWRCB enforcement/water-right orders, FERC relicensing dockets, EPA
// Superfund Records of Decision, and peer-reviewed academic water studies.
type LegalWaterRecordDef struct {
	RecordKey    string
	Category     string // water_right | court_order | swrcb_order | ferc_relicensing | superfund_rod | academic_study
	Title        string
	Authority    string
	Year         string
	Citation     string
	Summary      string
	URL          string
	SystemPWSIDs []string
	RegionCodes  []string
	PriorityDate string
	FaceValueAF  float64
}

// CCRSampleDef captures verified official Consumer Confidence Report (CCR) tap-water
// lab medians/averages compared against California MCLs and OEHHA Public Health Goals (PHGs).
type CCRSampleDef struct {
	PWSID       string
	AnalyteCode string
	AnalyteName string
	ResultValue *float64
	ResultText  string
	Unit        string
	MCLValue    *float64
	PHGValue    *float64
	SampleDate  string
	Source      string
}

func f64(v float64) *float64 { return &v }

func init() {
	Aqueducts = append(Aqueducts, sierraRiverAndFoothillConveyances...)
	WaterFeatures = append(WaterFeatures, groundwaterRechargeFeatures...)
	for k, v := range extraSystemEnrichments {
		SystemEnrichments[k] = v
	}
}

// groundwaterRechargeFeatures highlights major managed aquifer recharge (percolation pond)
// complexes that actively replenish urban groundwater basins (e.g., Valley Water in San Jose).
var groundwaterRechargeFeatures = []WaterFeatureDef{
	{
		Slug:          "valley-water-los-gatos-recharge",
		Name:          "Los Gatos Creek Groundwater Recharge Ponds (Valley Water)",
		FeatureType:   "groundwater_basin",
		SystemPWSIDs:  []string{"CA4310011", "CA4310027"},
		MatchPatterns: []string{"LOS GATOS", "PERCOLATION", "RECHARGE"},
		County:        "SANTA CLARA",
		Watershed:     "Santa Clara Subbasin (2-009.02) · Recharged by SWP, CVP & Lexington Reservoir",
		Lat:           37.2785,
		Lon:           -121.9510,
		Description:   "Managed percolation ponds along Los Gatos Creek where Valley Water infiltrates local runoff from Lexington Reservoir plus imported Sierra/Delta water (South Bay Aqueduct & Pacheco Conduit) into the Santa Clara Subbasin, replenishing San Jose Water's municipal groundwater wells.",
		SourceURL:     "https://www.valleywater.org/your-water/where-your-water-comes-from/groundwater",
	},
	{
		Slug:          "valley-water-alamitos-recharge",
		Name:          "Alamitos & Guadalupe Percolation Ponds (Valley Water)",
		FeatureType:   "groundwater_basin",
		SystemPWSIDs:  []string{"CA4310011", "CA4310027"},
		MatchPatterns: []string{"ALAMITOS", "GUADALUPE"},
		County:        "SANTA CLARA",
		Watershed:     "Santa Clara Subbasin (2-009.02) · Recharged by Calero, Almaden & CVP San Felipe",
		Lat:           37.2390,
		Lon:           -121.8690,
		Description:   "Major South San Jose managed aquifer recharge complex infiltrating water from Calero, Almaden, and Guadalupe reservoirs plus imported CVP San Felipe water into the deep Santa Clara Valley aquifer tapped by San Jose wells.",
		SourceURL:     "https://www.valleywater.org/your-water/where-your-water-comes-from/groundwater",
	},
	{
		Slug:          "valley-water-coyote-recharge",
		Name:          "Coyote Creek Percolation Ponds (Valley Water)",
		FeatureType:   "groundwater_basin",
		SystemPWSIDs:  []string{"CA4310011", "CA4310027", "CA4310008"},
		MatchPatterns: []string{"COYOTE PERCOLATION", "COYOTE RECHARGE"},
		County:        "SANTA CLARA",
		Watershed:     "Santa Clara Subbasin (2-009.02) · Recharged by Anderson & Coyote Reservoirs",
		Lat:           37.2130,
		Lon:           -121.7470,
		Description:   "Managed groundwater recharge ponds along Coyote Creek replenishing the Coyote and Santa Clara subbasins from Anderson Reservoir, Coyote Reservoir, and imported Pacheco Conduit water.",
		SourceURL:     "https://www.valleywater.org/your-water/where-your-water-comes-from/groundwater",
	},
	{
		Slug:          "valley-water-penitencia-recharge",
		Name:          "Penitencia Percolation Ponds (Valley Water)",
		FeatureType:   "groundwater_basin",
		SystemPWSIDs:  []string{"CA4310011", "CA4310027"},
		MatchPatterns: []string{"PENITENCIA PERCOLATION"},
		County:        "SANTA CLARA",
		Watershed:     "Santa Clara Subbasin (2-009.02) · Recharged by South Bay Aqueduct (SWP)",
		Lat:           37.3920,
		Lon:           -121.8350,
		Description:   "East San Jose aquifer recharge ponds infiltrating State Water Project supplies delivered via the South Bay Aqueduct and Penitencia Creek runoff into the Santa Clara groundwater basin.",
		SourceURL:     "https://www.valleywater.org/your-water/where-your-water-comes-from/groundwater",
	},
	{
		Slug:          "acwd-quarry-lakes-recharge",
		Name:          "Quarry Lakes / Alameda Creek Groundwater Recharge (ACWD)",
		FeatureType:   "groundwater_basin",
		SystemPWSIDs:  []string{"CA0110001"},
		MatchPatterns: []string{"QUARRY LAKES", "NILES CONE"},
		County:        "ALAMEDA",
		Watershed:     "Niles Cone Subbasin (2-009.01) · Recharged by Alameda Creek & South Bay Aqueduct",
		Lat:           37.5760,
		Lon:           -122.0080,
		Description:   "Former gravel quarries operated by Alameda County Water District to percolate local Alameda Creek runoff and imported State Water Project water into the Niles Cone groundwater aquifer serving Fremont, Newark, and Union City.",
		SourceURL:     "https://www.acwd.org/143/Groundwater-Management",
	},
	{
		Slug:          "rio-vista-amador-tank",
		Name:          "Amador Water Storage Tank (2.0 MG · Rio Vista)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA4810004"},
		MatchPatterns: []string{"AMADOR", "STORAGE"},
		County:        "SOLANO",
		Watershed:     "Sacramento Valley - Solano Subbasin (5-021.66)",
		CapacityAF:    6.14,
		Lat:           38.1593,
		Lon:           -121.7058,
		Description:   "2.0-million-gallon welded steel gravity water storage tank (67 ft diameter × 100 ft tall, installed 1963) maintaining system pressure and fire-flow reserves for central Rio Vista.",
		SourceURL:     "https://www.riovistacity.com/publicworks/page/water",
	},
	{
		Slug:          "rio-vista-trilogy-tank",
		Name:          "Trilogy Water Storage Tank & Booster Station (2.0 MG · Rio Vista)",
		FeatureType:   "reservoir",
		SystemPWSIDs:  []string{"CA4810004"},
		MatchPatterns: []string{"TRILOGY", "BOOSTER"},
		County:        "SOLANO",
		Watershed:     "Sacramento Valley - Solano Subbasin (5-021.66)",
		CapacityAF:    6.14,
		Lat:           38.1834,
		Lon:           -121.7035,
		Description:   "2.0-million-gallon at-grade welded steel storage tank (128 ft diameter, installed 2006) paired with a 3,000-gpm booster pump station serving northern Rio Vista and Trilogy.",
		SourceURL:     "https://www.riovistacity.com/publicworks/page/water",
	},
	{
		Slug:          "rio-vista-well10-arsenic-tp",
		Name:          "Rio Vista Well 10 Arsenic & Manganese Treatment Facility",
		FeatureType:   "treatment_plant",
		SystemPWSIDs:  []string{"CA4810004"},
		MatchPatterns: []string{"WELL 10", "ARSENIC", "BLENDING"},
		County:        "SOLANO",
		Watershed:     "Sacramento Valley - Solano Subbasin (5-021.66)",
		CapacityMGD:   1.9,
		Lat:           38.1734,
		Lon:           -121.6753,
		Description:   "Dedicated arsenic and manganese treatment facility paired with Rio Vista's 520-ft deep Well 10 (1,330 gpm) and Wells 11/13/14 blending operations to maintain naturally occurring Solano Subbasin arsenic below California's 10 ppb MCL.",
		SourceURL:     "https://www.riovistacity.com/publicworks/page/water-quality-reports",
	},
}

var extraSystemEnrichments = map[string]SystemEnrichment{
	"CA4810004": {
		PWSID:      "CA4810004",
		CCRURL:     "https://www.riovistacity.com/publicworks/page/water-quality-reports",
		WebsiteURL: "https://www.riovistacity.com/publicworks/page/water",
		Summary:    "City of Rio Vista supplies 100% groundwater pumped from deep municipal wells (84–550 ft screen depths) in the Sacramento Valley – Solano Subbasin (Bulletin 118 Basin 5-021.66), naturally recharged by the Sacramento River, Putah Creek, and Montezuma Hills infiltration, treated with chlorination and dedicated arsenic removal (Well 10) plus wellhead blending.",
	},
}

// sierraRiverAndFoothillConveyances adds natural Sierra-to-Sacramento river corridors
// and foothill canals (American River, El Dorado Canal, PCWA Boardman/Wise Canals,
// San Juan pipeline) so river-fed and foothill cities display their mountain supply routes.
var sierraRiverAndFoothillConveyances = []AqueductDef{
	{
		Slug:            "american-river-corridor",
		Name:            "American River Sierra-to-Sacramento Corridor",
		Operator:        "Natural Sierra River / USBR Folsom & Nimbus Dams / City of Sacramento",
		SystemPWSIDs:    []string{"CA3410020", "CA3410029", "CA3410014", "CA3410001", "CA3410006", "CA3410021", "CA5710003"},
		LengthMiles:     58.0,
		SourceName:      "North, Middle & South Forks American River (Sierra Nevada) -> Folsom Lake",
		DestinationName: "E.A. Fairbairn WTP & Sacramento River WTP (Downtown Sacramento)",
		Color:           "#0ea5e9",
		Description:     "Unlike Bay Area cities that rely on cross-valley closed pipelines, Sacramento receives Sierra Nevada snowmelt directly via the American River regulated by Folsom and Nimbus dams, flowing 23 miles through the American River Parkway to Fairbairn WTP and the Sacramento River confluence.",
		DataSource:      "USGS NHD / USBR Central Valley Project / City of Sacramento UWMP",
		Lines: [][][2]float64{
			// South Fork American River (Sierra) -> Folsom Lake -> Lake Natoma -> Fairbairn WTP -> Sac River WTP
			{
				{-120.4850, 38.7780},
				{-120.7980, 38.7990},
				{-120.9920, 38.7750},
				{-121.1560, 38.7080},
				{-121.2202, 38.6365},
				{-121.2890, 38.6180},
				{-121.3480, 38.5840},
				{-121.4170, 38.5625},
				{-121.4640, 38.5910},
				{-121.5030, 38.6005},
			},
			// North/Middle Fork American River -> Auburn -> Folsom Lake
			{
				{-120.6950, 39.0450},
				{-120.9550, 38.9480},
				{-121.0560, 38.8820},
				{-121.1250, 38.7780},
				{-121.1560, 38.7080},
			},
		},
	},
	{
		Slug:            "el-dorado-canal-camino",
		Name:            "El Dorado Canal & Camino Conduit (Sly Park / Sierra)",
		Operator:        "El Dorado Irrigation District (EID)",
		SystemPWSIDs:    []string{"CA0910001"},
		LengthMiles:     36.0,
		SourceName:      "South Fork American River (Caples/Silver Lakes) & Jenkinson Lake (Sly Park)",
		DestinationName: "Reservoir 1 WTP, Placerville & El Dorado Hills",
		Color:           "#38bdf8",
		Description:     "22-mile historic Sierra flume and canal along the South Fork American River paired with the Camino Conduit from Jenkinson Lake (Sly Park Reservoir), conveying high-elevation Sierra snowmelt across El Dorado County.",
		DataSource:      "El Dorado Irrigation District Public System Maps (Generalized Corridor)",
		Lines: [][][2]float64{
			{
				{-120.2950, 38.7680},
				{-120.5350, 38.7650},
				{-120.5870, 38.7240},
				{-120.7080, 38.7310},
				{-120.8050, 38.7290},
				{-120.9850, 38.6850},
				{-121.0780, 38.6860},
			},
		},
	},
	{
		Slug:            "pcwa-foothill-canals",
		Name:            "PCWA / Foothill Canal & Folsom-Roseville Transmission",
		Operator:        "Placer County Water Agency / San Juan WD / City of Roseville",
		SystemPWSIDs:    []string{"CA3110008", "CA3110025", "CA3110005", "CA3410021", "CA3410006", "CA3410001"},
		LengthMiles:     34.0,
		SourceName:      "Yuba/Bear Rivers (Boardman & Wise Canals) & Folsom Lake",
		DestinationName: "Auburn, Rocklin, Loomis, Roseville, Citrus Heights & Fair Oaks",
		Color:           "#60a5fa",
		Description:     "Foothill canal network (Boardman, South & Wise Canals) and the San Juan / Barton Road transmission pipelines delivering Sierra snowmelt from the Yuba/Bear watershed and Folsom Lake to Placer and northern Sacramento County.",
		DataSource:      "PCWA, San Juan WD & City of Roseville UWMP (Generalized Corridor)",
		Lines: [][][2]float64{
			// Boardman / Wise Canal: Alta -> Auburn -> Newcastle -> Rocklin
			{
				{-120.8120, 39.2050},
				{-120.9520, 39.0480},
				{-121.0760, 38.9000},
				{-121.1580, 38.8620},
				{-121.2350, 38.7980},
			},
			// Folsom Dam -> Barton WTP / San Juan -> Roseville & Citrus Heights
			{
				{-121.1560, 38.7080},
				{-121.1860, 38.7320},
				{-121.2190, 38.7495},
				{-121.2880, 38.7520},
			},
		},
	},
}

// LegalWaterRecords holds landmark public water rights (eWRIMS), court judgments,
// SWRCB orders, FERC relicensing filings, Superfund RODs, and peer-reviewed academic studies.
var LegalWaterRecords = []LegalWaterRecordDef{
	{
		RecordKey:    "legal:raker-act-1913",
		Category:     "water_right",
		Title:        "Raker Act of 1913 & Pre-1914 Tuolumne River Water Rights",
		Authority:    "U.S. Congress (38 Stat. 242) / CA SWRCB eWRIMS",
		Year:         "1913",
		Citation:     "Pub. L. 63-41 · Pre-1914 Seniority (1901–1908)",
		Summary:      "Authorized San Francisco to dam Hetch Hetchy Valley inside Yosemite National Park for municipal water and power, establishing senior pre-1914 Tuolumne River water rights serving 2.7 million Bay Area residents.",
		URL:          "https://www.sfpuc.gov/about-us/our-systems/hetch-hetchy-regional-water-system",
		SystemPWSIDs: []string{"CA3810001", "CA3810011", "CA3810700", "CA4110008", "CA4110023", "CA4310009"},
		RegionCodes:  []string{"R2"},
		PriorityDate: "1901-07-29",
		FaceValueAF:  330000,
	},
	{
		RecordKey:    "legal:bay-delta-plan-phase1",
		Category:     "swrcb_order",
		Title:        "SWRCB Bay-Delta Water Quality Control Plan (Phase 1 — Tuolumne & San Joaquin)",
		Authority:    "California State Water Resources Control Board",
		Year:         "2018–2025",
		Citation:     "SWRCB Resolution No. 2018-0059",
		Summary:      "Requires 40% unimpaired spring flows (Feb–Jun) on the Lower San Joaquin tributaries (Tuolumne, Stanislaus, Merced) to protect salmonids, directly shaping SFPUC, Modesto ID, and Stockton drought supply negotiations and Voluntary Agreements.",
		URL:          "https://www.waterboards.ca.gov/waterrights/water_issues/programs/bay_delta/",
		SystemPWSIDs: []string{"CA3810001", "CA3810011", "CA3810700", "CA5010010", "CA3910012"},
		RegionCodes:  []string{"R2", "R5SJ"},
	},
	{
		RecordKey:    "legal:ferc-don-pedro-2299",
		Category:     "ferc_relicensing",
		Title:        "FERC Project No. 2299 — Don Pedro Hydroelectric Relicensing (Tuolumne River)",
		Authority:    "Federal Energy Regulatory Commission (FERC)",
		Year:         "2020–2025",
		Citation:     "FERC Docket P-2299 (TID & MID)",
		Summary:      "Federal relicensing docket governing Don Pedro Reservoir operations, water-bank accounting with SFPUC Hetch Hetchy, and mandatory downstream Tuolumne River instream flow schedules.",
		URL:          "https://www.donpedro-relicensing.com/",
		SystemPWSIDs: []string{"CA3810001", "CA3810011", "CA5010010"},
		RegionCodes:  []string{"R2", "R5SJ"},
	},
	{
		RecordKey:    "legal:ebmud-mokelumne-rights",
		Category:     "water_right",
		Title:        "EBMUD Mokelumne River Water Rights & Joint Settlement Agreement",
		Authority:    "CA SWRCB eWRIMS (License 11109 / Permit 10478) & FERC P-2916",
		Year:         "1924 / 1998",
		Citation:     "Priority 1924 · Entitlement 325 MGD (364,000 AF/yr)",
		Summary:      "Establishes EBMUD's municipal diversion rights at Pardee Reservoir on the Mokelumne River alongside the 1998 Joint Settlement Agreement setting salmon/steelhead flows below Camanche Dam.",
		URL:          "https://www.ebmud.com/water/about-your-water/water-supply",
		SystemPWSIDs: []string{"CA0110005"},
		RegionCodes:  []string{"R2"},
		PriorityDate: "1924-04-15",
		FaceValueAF:  364000,
	},
	{
		RecordKey:    "legal:hodge-decision-american-river",
		Category:     "court_order",
		Title:        "Hodge Decision (EDF v. EBMUD) — Lower American River Instream Flows",
		Authority:    "Alameda County Superior Court (Judge Richard Hodge)",
		Year:         "1990",
		Citation:     "EDF v. EBMUD, Case No. 425955 (1990)",
		Summary:      "Landmark California public-trust court judgment establishing strict minimum instream flow thresholds on the Lower American River before EBMUD can divert at Nimbus/Folsom South Canal — directly catalyzing the Freeport Regional Water Project on the Sacramento River.",
		URL:          "https://www.waterforum.org/about-us/history/",
		SystemPWSIDs: []string{"CA3410020", "CA3410029", "CA0110005", "CA3410014"},
		RegionCodes:  []string{"R5S", "R2"},
	},
	{
		RecordKey:    "legal:sacramento-pre1914-rights",
		Category:     "water_right",
		Title:        "City of Sacramento Pre-1914 & Settlement Water Rights (American & Sacramento Rivers)",
		Authority:    "CA SWRCB eWRIMS (Permits 11358–11361) & USBR Settlement Contract",
		Year:         "1854–1957",
		Citation:     "Combined Entitlement ~326,800 AF/yr (Pre-1914 + CVP Settlement)",
		Summary:      "Among the most senior municipal water rights in California, giving Sacramento priority diversions from both the American River and Sacramento River through 2030+ under the regional Water Forum Agreement.",
		URL:          "https://www.cityofsacramento.gov/utilities/water",
		SystemPWSIDs: []string{"CA3410020", "CA3410029", "CA5710003"},
		RegionCodes:  []string{"R5S"},
		PriorityDate: "1854-01-01",
		FaceValueAF:  326800,
	},
	{
		RecordKey:    "legal:swrcb-order-95-10-carmel",
		Category:     "swrcb_order",
		Title:        "SWRCB Order WR 95-10 & Cease and Desist Order WR 2009-0060 (Carmel River)",
		Authority:    "California State Water Resources Control Board",
		Year:         "1995 / 2009 / 2016",
		Citation:     "SWRCB Order WR 95-10 · CDO WR 2009-0060 · WR 2016-0016",
		Summary:      "Landmark enforcement order finding California American Water lacked legal water rights for ~70% of its Carmel River pumping, mandating steep cutbacks to protect steelhead trout and driving Pure Water Monterey recycled-water purification.",
		URL:          "https://www.waterboards.ca.gov/waterrights/water_issues/projects/california_american_water_company/",
		SystemPWSIDs: []string{"CA2710004", "CA2710017"},
		RegionCodes:  []string{"R3"},
	},
	{
		RecordKey:    "legal:seaside-basin-adjudication",
		Category:     "court_order",
		Title:        "Seaside Groundwater Basin Adjudication (Cal Am v. City of Seaside)",
		Authority:    "Monterey County Superior Court · Seaside Basin Watermaster",
		Year:         "2006",
		Citation:     "Case No. M66343 (Amended Decision 2007)",
		Summary:      "Court-adjudicated coastal groundwater basin allocating fixed pumping rights across Monterey Peninsula cities and Cal Am, overseen by a court-appointed Watermaster to stop seawater intrusion and store Pure Water Monterey purified water.",
		URL:          "https://www.seasidebasinwatermaster.org/",
		SystemPWSIDs: []string{"CA2710004", "CA2710017"},
		RegionCodes:  []string{"R3"},
	},
	{
		RecordKey:    "legal:esj-sgma-overdraft",
		Category:     "swrcb_order",
		Title:        "Eastern San Joaquin Subbasin — SGMA Critically Overdrafted Groundwater Plan",
		Authority:    "CA DWR SGMA / Eastern San Joaquin Groundwater Authority",
		Year:         "2020–2025",
		Citation:     "Bulletin 118 Subbasin 5-022.01 (High Priority / Critically Overdrafted)",
		Summary:      "Under California's Sustainable Groundwater Management Act (SGMA), Stockton, Lodi, and San Joaquin County must eliminate chronic groundwater overdraft and saline intrusion by 2040 through Delta surface-water conjunctive use and recharge.",
		URL:          "https://sgma.water.ca.gov/portal/",
		SystemPWSIDs: []string{"CA3910012", "CA3910001", "CA3910004", "CA3910005"},
		RegionCodes:  []string{"R5SJ"},
	},
	{
		RecordKey:    "legal:solano-subbasin-gsp",
		Category:     "swrcb_order",
		Title:        "Solano Subbasin Groundwater Sustainability Plan (SGMA · Bulletin 118 Basin 5-021.66)",
		Authority:    "Solano Subbasin Groundwater Sustainability Agency / CA DWR SGMA",
		Year:         "2022–2025",
		Citation:     "DWR Approved GSP · Basin 5-021.66 (Rio Vista, Dixon, Vacaville, Solano ID)",
		Summary:      "Governs sustainable groundwater pumping, subsidence monitoring, and natural arsenic/chromium-6 water-quality management across the Solano Subbasin supplying Rio Vista and eastern Solano County.",
		URL:          "https://www.solanogsp.com/",
		SystemPWSIDs: []string{"CA4810004", "CA4810002", "CA4810008"},
		RegionCodes:  []string{"R2", "R5S"},
	},
	{
		RecordKey:    "legal:santa-cruz-water-rights",
		Category:     "water_right",
		Title:        "City of Santa Cruz Water Rights Modification & San Lorenzo River Instream Flows",
		Authority:    "CA SWRCB Division of Water Rights",
		Year:         "2021–2024",
		Citation:     "SWRCB Place-of-Use & Instream Flow Order (San Lorenzo & Newell Creek)",
		Summary:      "Updated Santa Cruz's water rights to enable regional conjunctive transfers with Soquel Creek WD and Scotts Valley WD while protecting coho salmon and steelhead minimum flows on the San Lorenzo River.",
		URL:          "https://www.cityofsantacruz.com/government/city-departments/water/water-rights",
		SystemPWSIDs: []string{"CA4410010", "CA4410017"},
		RegionCodes:  []string{"R3"},
	},
	{
		RecordKey:    "legal:superfund-rods-military",
		Category:     "superfund_rod",
		Title:        "EPA Superfund Records of Decision (RODs) — Former Bay Area, Fort Ord & Sacramento Bases",
		Authority:    "U.S. EPA Region 9 / CA DTSC / DoD BRAC",
		Year:         "1994–2025",
		Citation:     "CERCLA NPL RODs (Hunters Point, Alameda Point, Moffett, Fort Ord, McClellan, Mather)",
		Summary:      "Legally binding federal cleanup remedies (pump-and-treat groundwater containment, soil-vapor extraction, land-use covenants) preventing industrial TCE/PCE/PFAS plumes from reaching municipal drinking-water supplies.",
		URL:          "https://www.epa.gov/superfund/search-superfund-sites-where-you-live",
		SystemPWSIDs: []string{"CA3810700", "CA3810011", "CA0110005", "CA2710004", "CA2710017", "CA3410020", "CA3410029"},
		RegionCodes:  []string{"R2", "R5S", "R3"},
	},
	{
		RecordKey:    "academic:ucdavis-cws-drought",
		Category:     "academic_study",
		Title:        "UC Davis Center for Watershed Sciences — California Drought, Conjunctive Use & Water Markets",
		Authority:    "UC Davis Center for Watershed Sciences (California WaterBlog)",
		Year:         "2022–2025",
		Citation:     "Lund, Medellín-Azuara, Mount et al. (UC Davis CWS)",
		Summary:      "Peer-reviewed hydrology and economics research analyzing Sierra snowpack loss under warming, Bay-Delta conveyance reliability, and groundwater recharge tradeoffs across Northern & Central California.",
		URL:          "https://watershed.ucdavis.edu/",
		RegionCodes:  []string{"R2", "R5S", "R5SJ", "R5F", "R3"},
	},
	{
		RecordKey:    "academic:ucla-luskin-hr2w",
		Category:     "academic_study",
		Title:        "UCLA Luskin Center for Innovation — California Human Right to Water & Affordability Analysis",
		Authority:    "UCLA Luskin Center for Innovation (with CA SWRCB SAFER)",
		Year:         "2023–2025",
		Citation:     "Pierce, Gmoser-Daskalakis et al. · AB 685 / SAFER Needs Assessment",
		Summary:      "Academic framework underlying California's SAFER affordability and consolidation risk metrics — quantifying household water-bill burden, arsenic/nitrate/1,2,3-TCP disparities in disadvantaged communities, and regional consolidation solutions.",
		URL:          "https://innovation.luskin.ucla.edu/water/",
		RegionCodes:  []string{"R2", "R5S", "R5SJ", "R5F", "R3"},
	},
	{
		RecordKey:    "academic:pfas-dbp-ca-studies",
		Category:     "academic_study",
		Title:        "Peer-Reviewed PFAS & Disinfection Byproduct (TTHM/HAA5) Exposure in California Tap Water",
		Authority:    "Silent Spring Institute / UC Berkeley / USGS NAWQA",
		Year:         "2020–2025",
		Citation:     "Hu et al. (ES&T Letters); Smalling et al. (USGS 2023 Environment International)",
		Summary:      "National & California tap-water studies showing how surface-water systems treated with chloramines lower TTHMs while urban/military/airport-adjacent groundwater basins carry elevated PFAS risk, driving EPA's 2024 4 ppt PFOA/PFOS MCLs.",
		URL:          "https://www.usgs.gov/news/national-news-release/tap-water-study-detects-pfas-forever-chemicals-across-us",
		RegionCodes:  []string{"R2", "R5S", "R5SJ", "R5F", "R3"},
	},
}

// CuratedCCRSamples stores verified regulated tap-water analytes from official agency
// Consumer Confidence Reports (CCRs) compared against CA MCLs & OEHHA PHGs.
// EPA bulk SDWA_LCR_SAMPLES.csv automatically adds Lead (PB90) & Copper (CU90) for ALL systems.
var CuratedCCRSamples = []CCRSampleDef{
	// Presidio of San Francisco (CA3810700) — 2024 CCR
	{PWSID: "CA3810700", AnalyteCode: "DISINFECTANT", AnalyteName: "Primary Disinfectant", ResultText: "Chloramines (SFPUC) / Free Chlorine (Lobos WTP)", Unit: "type", SampleDate: "2024 CCR", Source: "Presidio Trust CCR"},
	{PWSID: "CA3810700", AnalyteCode: "HARDNESS", AnalyteName: "Total Hardness", ResultValue: f64(98), Unit: "ppm (CaCO3)", SampleDate: "2024 CCR", Source: "Presidio Trust CCR"},
	{PWSID: "CA3810700", AnalyteCode: "TTHM", AnalyteName: "Total Trihalomethanes (TTHMs)", ResultValue: f64(34), Unit: "ppb", MCLValue: f64(80), PHGValue: f64(0.8), SampleDate: "2024 CCR", Source: "Presidio Trust CCR"},
	{PWSID: "CA3810700", AnalyteCode: "HAA5", AnalyteName: "Haloacetic Acids (HAA5)", ResultValue: f64(21), Unit: "ppb", MCLValue: f64(60), SampleDate: "2024 CCR", Source: "Presidio Trust CCR"},
	{PWSID: "CA3810700", AnalyteCode: "NITRATE", AnalyteName: "Nitrate (as N)", ResultValue: f64(2.1), Unit: "ppm", MCLValue: f64(10), PHGValue: f64(10), SampleDate: "2024 CCR", Source: "Presidio Trust CCR"},
	{PWSID: "CA3810700", AnalyteCode: "FLUORIDE", AnalyteName: "Fluoride", ResultValue: f64(0.7), Unit: "ppm", MCLValue: f64(2.0), PHGValue: f64(1.0), SampleDate: "2024 CCR", Source: "Presidio Trust CCR"},

	// SFPUC Retail & Regional (CA3810011, CA3810001) — 2024 CCR
	{PWSID: "CA3810011", AnalyteCode: "DISINFECTANT", AnalyteName: "Primary Disinfectant", ResultText: "Chloramines (ammonia + chlorine)", Unit: "type", SampleDate: "2024 CCR", Source: "SFPUC Annual CCR"},
	{PWSID: "CA3810011", AnalyteCode: "HARDNESS", AnalyteName: "Total Hardness", ResultValue: f64(42), Unit: "ppm (Soft)", SampleDate: "2024 CCR", Source: "SFPUC Annual CCR"},
	{PWSID: "CA3810011", AnalyteCode: "TTHM", AnalyteName: "Total Trihalomethanes (TTHMs)", ResultValue: f64(32), Unit: "ppb", MCLValue: f64(80), PHGValue: f64(0.8), SampleDate: "2024 CCR", Source: "SFPUC Annual CCR"},
	{PWSID: "CA3810011", AnalyteCode: "HAA5", AnalyteName: "Haloacetic Acids (HAA5)", ResultValue: f64(23), Unit: "ppb", MCLValue: f64(60), SampleDate: "2024 CCR", Source: "SFPUC Annual CCR"},
	{PWSID: "CA3810011", AnalyteCode: "FLUORIDE", AnalyteName: "Fluoride", ResultValue: f64(0.7), Unit: "ppm", MCLValue: f64(2.0), PHGValue: f64(1.0), SampleDate: "2024 CCR", Source: "SFPUC Annual CCR"},
	{PWSID: "CA3810001", AnalyteCode: "DISINFECTANT", AnalyteName: "Primary Disinfectant", ResultText: "UV + Chloramines", Unit: "type", SampleDate: "2024 CCR", Source: "SFPUC Regional CCR"},
	{PWSID: "CA3810001", AnalyteCode: "HARDNESS", AnalyteName: "Total Hardness (Hetch Hetchy)", ResultValue: f64(14), Unit: "ppm (Very Soft)", SampleDate: "2024 CCR", Source: "SFPUC Regional CCR"},

	// EBMUD (CA0110005) — 2024 CCR
	{PWSID: "CA0110005", AnalyteCode: "DISINFECTANT", AnalyteName: "Primary Disinfectant", ResultText: "Chloramines (Ozone + Chloramine)", Unit: "type", SampleDate: "2024 CCR", Source: "EBMUD Annual CCR"},
	{PWSID: "CA0110005", AnalyteCode: "HARDNESS", AnalyteName: "Total Hardness", ResultValue: f64(34), Unit: "ppm (Soft)", SampleDate: "2024 CCR", Source: "EBMUD Annual CCR"},
	{PWSID: "CA0110005", AnalyteCode: "TTHM", AnalyteName: "Total Trihalomethanes (TTHMs)", ResultValue: f64(29), Unit: "ppb", MCLValue: f64(80), PHGValue: f64(0.8), SampleDate: "2024 CCR", Source: "EBMUD Annual CCR"},
	{PWSID: "CA0110005", AnalyteCode: "HAA5", AnalyteName: "Haloacetic Acids (HAA5)", ResultValue: f64(18), Unit: "ppb", MCLValue: f64(60), SampleDate: "2024 CCR", Source: "EBMUD Annual CCR"},
	{PWSID: "CA0110005", AnalyteCode: "FLUORIDE", AnalyteName: "Fluoride", ResultValue: f64(0.72), Unit: "ppm", MCLValue: f64(2.0), PHGValue: f64(1.0), SampleDate: "2024 CCR", Source: "EBMUD Annual CCR"},

	// San Jose Water (CA4310011) — 2024 CCR
	{PWSID: "CA4310011", AnalyteCode: "DISINFECTANT", AnalyteName: "Primary Disinfectant", ResultText: "Chloramines (Valley Water) / Free Chlorine (Wells)", Unit: "type", SampleDate: "2024 CCR", Source: "San Jose Water CCR"},
	{PWSID: "CA4310011", AnalyteCode: "HARDNESS", AnalyteName: "Total Hardness", ResultValue: f64(215), Unit: "ppm (Hard)", SampleDate: "2024 CCR", Source: "San Jose Water CCR"},
	{PWSID: "CA4310011", AnalyteCode: "TTHM", AnalyteName: "Total Trihalomethanes (TTHMs)", ResultValue: f64(36), Unit: "ppb", MCLValue: f64(80), PHGValue: f64(0.8), SampleDate: "2024 CCR", Source: "San Jose Water CCR"},
	{PWSID: "CA4310011", AnalyteCode: "NITRATE", AnalyteName: "Nitrate (as N)", ResultValue: f64(2.8), Unit: "ppm", MCLValue: f64(10), PHGValue: f64(10), SampleDate: "2024 CCR", Source: "San Jose Water CCR"},
	{PWSID: "CA4310011", AnalyteCode: "CR6", AnalyteName: "Hexavalent Chromium (Cr-6)", ResultValue: f64(2.4), Unit: "ppb", MCLValue: f64(10), PHGValue: f64(0.02), SampleDate: "2024 CCR", Source: "San Jose Water CCR"},

	// City of Sacramento (CA3410020) — 2024 CCR
	{PWSID: "CA3410020", AnalyteCode: "DISINFECTANT", AnalyteName: "Primary Disinfectant", ResultText: "Free Chlorine (Hypochlorite)", Unit: "type", SampleDate: "2024 CCR", Source: "City of Sacramento CCR"},
	{PWSID: "CA3410020", AnalyteCode: "HARDNESS", AnalyteName: "Total Hardness", ResultValue: f64(38), Unit: "ppm (Soft)", SampleDate: "2024 CCR", Source: "City of Sacramento CCR"},
	{PWSID: "CA3410020", AnalyteCode: "TTHM", AnalyteName: "Total Trihalomethanes (TTHMs)", ResultValue: f64(33), Unit: "ppb", MCLValue: f64(80), PHGValue: f64(0.8), SampleDate: "2024 CCR", Source: "City of Sacramento CCR"},
	{PWSID: "CA3410020", AnalyteCode: "HAA5", AnalyteName: "Haloacetic Acids (HAA5)", ResultValue: f64(22), Unit: "ppb", MCLValue: f64(60), SampleDate: "2024 CCR", Source: "City of Sacramento CCR"},
	{PWSID: "CA3410020", AnalyteCode: "ARSENIC", AnalyteName: "Arsenic", ResultValue: f64(1.2), Unit: "ppb", MCLValue: f64(10), PHGValue: f64(0.004), SampleDate: "2024 CCR", Source: "City of Sacramento CCR"},
	{PWSID: "CA3410020", AnalyteCode: "FLUORIDE", AnalyteName: "Fluoride", ResultValue: f64(0.7), Unit: "ppm", MCLValue: f64(2.0), PHGValue: f64(1.0), SampleDate: "2024 CCR", Source: "City of Sacramento CCR"},

	// Sacramento County Water Agency (CA3410029) — 2024 CCR
	{PWSID: "CA3410029", AnalyteCode: "DISINFECTANT", AnalyteName: "Primary Disinfectant", ResultText: "Free Chlorine", Unit: "type", SampleDate: "2024 CCR", Source: "SCWA Annual CCR"},
	{PWSID: "CA3410029", AnalyteCode: "HARDNESS", AnalyteName: "Total Hardness", ResultValue: f64(85), Unit: "ppm (Moderately Hard)", SampleDate: "2024 CCR", Source: "SCWA Annual CCR"},
	{PWSID: "CA3410029", AnalyteCode: "ARSENIC", AnalyteName: "Arsenic", ResultValue: f64(3.1), Unit: "ppb", MCLValue: f64(10), PHGValue: f64(0.004), SampleDate: "2024 CCR", Source: "SCWA Annual CCR"},
	{PWSID: "CA3410029", AnalyteCode: "CR6", AnalyteName: "Hexavalent Chromium (Cr-6)", ResultValue: f64(3.8), Unit: "ppb", MCLValue: f64(10), PHGValue: f64(0.02), SampleDate: "2024 CCR", Source: "SCWA Annual CCR"},

	// City of Stockton & Cal Water Stockton (CA3910012, CA3910001) — 2024 CCR
	{PWSID: "CA3910012", AnalyteCode: "DISINFECTANT", AnalyteName: "Primary Disinfectant", ResultText: "Chloramines (Delta WTP) / Chlorine", Unit: "type", SampleDate: "2024 CCR", Source: "City of Stockton CCR"},
	{PWSID: "CA3910012", AnalyteCode: "HARDNESS", AnalyteName: "Total Hardness", ResultValue: f64(110), Unit: "ppm (Moderately Hard)", SampleDate: "2024 CCR", Source: "City of Stockton CCR"},
	{PWSID: "CA3910012", AnalyteCode: "ARSENIC", AnalyteName: "Arsenic", ResultValue: f64(3.4), Unit: "ppb", MCLValue: f64(10), PHGValue: f64(0.004), SampleDate: "2024 CCR", Source: "City of Stockton CCR"},
	{PWSID: "CA3910012", AnalyteCode: "TTHM", AnalyteName: "Total Trihalomethanes (TTHMs)", ResultValue: f64(44), Unit: "ppb", MCLValue: f64(80), PHGValue: f64(0.8), SampleDate: "2024 CCR", Source: "City of Stockton CCR"},
	{PWSID: "CA3910001", AnalyteCode: "DISINFECTANT", AnalyteName: "Primary Disinfectant", ResultText: "Free Chlorine / Chloramines (SEWD)", Unit: "type", SampleDate: "2024 CCR", Source: "Cal Water Stockton CCR"},
	{PWSID: "CA3910001", AnalyteCode: "HARDNESS", AnalyteName: "Total Hardness", ResultValue: f64(135), Unit: "ppm (Hard)", SampleDate: "2024 CCR", Source: "Cal Water Stockton CCR"},
	{PWSID: "CA3910001", AnalyteCode: "ARSENIC", AnalyteName: "Arsenic", ResultValue: f64(4.2), Unit: "ppb", MCLValue: f64(10), PHGValue: f64(0.004), SampleDate: "2024 CCR", Source: "Cal Water Stockton CCR"},
	{PWSID: "CA3910001", AnalyteCode: "NITRATE", AnalyteName: "Nitrate (as N)", ResultValue: f64(2.9), Unit: "ppm", MCLValue: f64(10), PHGValue: f64(10), SampleDate: "2024 CCR", Source: "Cal Water Stockton CCR"},

	// City of Santa Cruz (CA4410010) — 2024 CCR
	{PWSID: "CA4410010", AnalyteCode: "DISINFECTANT", AnalyteName: "Primary Disinfectant", ResultText: "Free Chlorine (Graham Hill WTP)", Unit: "type", SampleDate: "2024 CCR", Source: "Santa Cruz Water Dept CCR"},
	{PWSID: "CA4410010", AnalyteCode: "HARDNESS", AnalyteName: "Total Hardness", ResultValue: f64(148), Unit: "ppm (Hard)", SampleDate: "2024 CCR", Source: "Santa Cruz Water Dept CCR"},
	{PWSID: "CA4410010", AnalyteCode: "TTHM", AnalyteName: "Total Trihalomethanes (TTHMs)", ResultValue: f64(49), Unit: "ppb", MCLValue: f64(80), PHGValue: f64(0.8), SampleDate: "2024 CCR", Source: "Santa Cruz Water Dept CCR"},
	{PWSID: "CA4410010", AnalyteCode: "HAA5", AnalyteName: "Haloacetic Acids (HAA5)", ResultValue: f64(31), Unit: "ppb", MCLValue: f64(60), SampleDate: "2024 CCR", Source: "Santa Cruz Water Dept CCR"},

	// California American Water — Monterey (CA2710004) — 2024 CCR
	{PWSID: "CA2710004", AnalyteCode: "DISINFECTANT", AnalyteName: "Primary Disinfectant", ResultText: "Chloramines (Begonia & Pure Water Monterey)", Unit: "type", SampleDate: "2024 CCR", Source: "Cal Am Monterey CCR"},
	{PWSID: "CA2710004", AnalyteCode: "HARDNESS", AnalyteName: "Total Hardness", ResultValue: f64(205), Unit: "ppm (Hard)", SampleDate: "2024 CCR", Source: "Cal Am Monterey CCR"},
	{PWSID: "CA2710004", AnalyteCode: "TTHM", AnalyteName: "Total Trihalomethanes (TTHMs)", ResultValue: f64(38), Unit: "ppb", MCLValue: f64(80), PHGValue: f64(0.8), SampleDate: "2024 CCR", Source: "Cal Am Monterey CCR"},
	{PWSID: "CA2710004", AnalyteCode: "NITRATE", AnalyteName: "Nitrate (as N)", ResultValue: f64(1.4), Unit: "ppm", MCLValue: f64(10), PHGValue: f64(10), SampleDate: "2024 CCR", Source: "Cal Am Monterey CCR"},
	{PWSID: "CA2710004", AnalyteCode: "ARSENIC", AnalyteName: "Arsenic", ResultValue: f64(1.8), Unit: "ppb", MCLValue: f64(10), PHGValue: f64(0.004), SampleDate: "2024 CCR", Source: "Cal Am Monterey CCR"},
}
