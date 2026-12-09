package server

import "encoding/json"

// GeoJSONFeature is a standard RFC 7946 GeoJSON feature.
type GeoJSONFeature struct {
	Type       string          `json:"type"`
	ID         string          `json:"id,omitempty"`
	Geometry   json.RawMessage `json:"geometry"`
	Properties map[string]any  `json:"properties"`
}

// GeoJSONCollection is a standard RFC 7946 FeatureCollection.
type GeoJSONCollection struct {
	Type     string           `json:"type"`
	Features []GeoJSONFeature `json:"features"`
}

func emptyFeatureCollection() GeoJSONCollection {
	return GeoJSONCollection{
		Type:     "FeatureCollection",
		Features: []GeoJSONFeature{},
	}
}

type QueryLocation struct {
	Input          string  `json:"input"`
	MatchedAddress string  `json:"matchedAddress"`
	Lat            float64 `json:"lat"`
	Lon            float64 `json:"lon"`
	Geocoder       string  `json:"geocoder"`
	MatchType      string  `json:"matchType"` // contains | nearest | pwsid
}

type BoundaryMatch struct {
	PWSID          string  `json:"pwsid"`
	Name           string  `json:"name"`
	BoundaryType   string  `json:"boundaryType"`
	VerifiedStatus string  `json:"verifiedStatus"`
	County         string  `json:"county"`
	AreaSqKm       float64 `json:"areaSqKm"`
}

type TreatmentDetail struct {
	TreatmentID   string `json:"treatmentId"`
	ProcessCode   string `json:"processCode"`
	ObjectiveCode string `json:"objectiveCode"`
	ObjectiveName string `json:"objectiveName"`
	Description   string `json:"description"`
}

type FacilityDetail struct {
	FacilityID       string            `json:"facilityId"`
	Name             string            `json:"name"`
	TypeCode         string            `json:"typeCode"`
	TypeName         string            `json:"typeName"`
	WaterTypeCode    string            `json:"waterTypeCode"`
	AvailabilityCode string            `json:"availabilityCode"`
	IsSource         bool              `json:"isSource"`
	IsSourceTreated  bool              `json:"isSourceTreated"`
	SellerPWSID      string            `json:"sellerPwsid,omitempty"`
	SellerPWSName    string            `json:"sellerPwsName,omitempty"`
	Lat              *float64          `json:"lat,omitempty"`
	Lon              *float64          `json:"lon,omitempty"`
	FeatureSlug      string            `json:"featureSlug,omitempty"`
	Description      string            `json:"description,omitempty"`
	Treatments       []TreatmentDetail `json:"treatments"`
}

type WholesaleEdge struct {
	BuyerPWSID       string `json:"buyerPwsid"`
	SellerPWSID      string `json:"sellerPwsid"`
	SellerName       string `json:"sellerName"`
	ConnectionName   string `json:"connectionName"`
	WaterTypeCode    string `json:"waterTypeCode"`
	AvailabilityCode string `json:"availabilityCode"`
	Notes            string `json:"notes,omitempty"`
	Source           string `json:"source"`
}

type ProductionSlice struct {
	Year            int     `json:"year"`
	TypeCode        string  `json:"typeCode"`
	TypeName        string  `json:"typeName"`
	QuantityAF      float64 `json:"quantityAf"`
	QuantityGallons float64 `json:"quantityGallons"`
	SharePercent    float64 `json:"sharePercent"`
}

type ViolationDetail struct {
	ViolationID     string `json:"violationId"`
	ContaminantCode string `json:"contaminantCode"`
	CategoryCode    string `json:"categoryCode"`
	IsHealthBased   bool   `json:"isHealthBased"`
	Status          string `json:"status"`
	BeginDate       string `json:"beginDate"`
	EndDate         string `json:"endDate"`
	RuleName        string `json:"ruleName"`
}

type RegionSummary struct {
	Code               string   `json:"code"`
	BoardNumber        int      `json:"boardNumber"`
	BoardName          string   `json:"boardName"`
	ShortName          string   `json:"shortName"`
	DisplayName        string   `json:"displayName"`
	Counties           []string `json:"counties"`
	CenterLat          float64  `json:"centerLat"`
	CenterLon          float64  `json:"centerLon"`
	DefaultZoom        float64  `json:"defaultZoom"`
	Description        string   `json:"description"`
	WaterSystems       int      `json:"waterSystems"`
	ServiceBoundaries  int      `json:"serviceBoundaries"`
	Reservoirs         int      `json:"reservoirs"`
	EnvironmentalSites int      `json:"environmentalSites"`
}

type SAFERRiskProfile struct {
	WaterQualityRisk     string   `json:"waterQualityRisk,omitempty"`
	AffordabilityRisk    string   `json:"affordabilityRisk,omitempty"`
	AccessibilityRisk    string   `json:"accessibilityRisk,omitempty"`
	TMFRisk              string   `json:"tmfRisk,omitempty"`
	DroughtRisk          string   `json:"droughtRisk,omitempty"`
	OverdraftedBasinRisk string   `json:"overdraftedBasinRisk,omitempty"`
	EconomicStatus       string   `json:"economicStatus,omitempty"`
	CalEnviroScreenScore *float64 `json:"calEnviroScreenScore,omitempty"`
	PrimaryMCLViolation  string   `json:"primaryMclViolation,omitempty"`
	CECRisk              string   `json:"cecRisk,omitempty"`
}

type WaterQualitySample struct {
	AnalyteCode string   `json:"analyteCode"`
	AnalyteName string   `json:"analyteName"`
	ResultValue *float64 `json:"resultValue,omitempty"`
	ResultText  string   `json:"resultText,omitempty"`
	Unit        string   `json:"unit,omitempty"`
	MCLValue    *float64 `json:"mclValue,omitempty"`
	PHGValue    *float64 `json:"phgValue,omitempty"`
	ExceedsMCL  bool     `json:"exceedsMcl"`
	ExceedsPHG  bool     `json:"exceedsPhg"`
	SampleDate  string   `json:"sampleDate,omitempty"`
	Source      string   `json:"source,omitempty"`
}

type LiveStationReading struct {
	StationID   string   `json:"stationId"`
	FeatureSlug string   `json:"featureSlug,omitempty"`
	StationName string   `json:"stationName"`
	Kind        string   `json:"kind"` // reservoir | snowpack
	StorageAF   *float64 `json:"storageAf,omitempty"`
	CapacityAF  *float64 `json:"capacityAf,omitempty"`
	PctCapacity *float64 `json:"pctCapacity,omitempty"`
	SWEInches   *float64 `json:"sweInches,omitempty"`
	ObsDate     string   `json:"obsDate,omitempty"`
}

type GroundwaterBasinInfo struct {
	BasinNumber           string `json:"basinNumber"`
	BasinName             string `json:"basinName"`
	SubbasinName          string `json:"subbasinName,omitempty"`
	SGMAPriority          string `json:"sgmaPriority,omitempty"`
	CriticallyOverdrafted bool   `json:"criticallyOverdrafted"`
	IsAdjudicated         bool   `json:"isAdjudicated"`
	LegalNotes            string `json:"legalNotes,omitempty"`
}

type LegalWaterRecord struct {
	RecordKey    string  `json:"recordKey"`
	Category     string  `json:"category"` // water_right | court_order | swrcb_order | ferc_relicensing | superfund_rod | academic_study
	Title        string  `json:"title"`
	Authority    string  `json:"authority"`
	Year         string  `json:"year,omitempty"`
	Citation     string  `json:"citation,omitempty"`
	Summary      string  `json:"summary"`
	URL          string  `json:"url,omitempty"`
	PriorityDate string  `json:"priorityDate,omitempty"`
	FaceValueAF  float64 `json:"faceValueAf,omitempty"`
}

type WaterSystemDetail struct {
	PWSID                   string            `json:"pwsid"`
	Name                    string            `json:"name"`
	Role                    string            `json:"role"` // retailer | wholesaler
	Depth                   int               `json:"depth"`
	County                  string            `json:"county"`
	SWRCBRegionCode         string            `json:"swrcbRegionCode,omitempty"`
	SWRCBRegionName         string            `json:"swrcbRegionName,omitempty"`
	City                    string            `json:"city"`
	RegulatingAgency        string            `json:"regulatingAgency"`
	FederalType             string            `json:"federalType"`
	OwnerType               string            `json:"ownerType"`
	PrimarySourceCode       string            `json:"primarySourceCode"`
	PrimarySourceName       string            `json:"primarySourceName"`
	IsWholesaler            bool              `json:"isWholesaler"`
	Population              int               `json:"population"`
	ServiceConnections      int               `json:"serviceConnections"`
	TreatmentPlantClass     string            `json:"treatmentPlantClass"`
	DistributionSystemClass string            `json:"distributionSystemClass"`
	SanitarySurveyDate      string            `json:"sanitarySurveyDate"`
	SAFERStatus             string            `json:"saferStatus"`
	Address                 string            `json:"address"`
	Phone                   string            `json:"phone"`
	Email                   string            `json:"email"`
	CCRURL                  string            `json:"ccrUrl"`
	WebsiteURL              string            `json:"websiteUrl"`
	EARURL                  string            `json:"earUrl"`
	DWWURL                  string            `json:"dwwUrl"`
	Summary                 string               `json:"summary"`
	SAFERRisk               *SAFERRiskProfile    `json:"saferRisk,omitempty"`
	QualitySamples          []WaterQualitySample `json:"qualitySamples,omitempty"`
	Production              []ProductionSlice    `json:"production"`
	ProductionHistory       []ProductionSlice    `json:"productionHistory,omitempty"`
	Facilities              []FacilityDetail     `json:"facilities"`
	WholesaleLinks          []WholesaleEdge      `json:"wholesaleLinks"`
	EmergencyInterties      []WholesaleEdge      `json:"emergencyInterties"`
	Violations              []ViolationDetail    `json:"violations"`
}

type NearbyEnvironmentalSite struct {
	SiteKey       string   `json:"siteKey"`
	Source        string   `json:"source"`   // epa_superfund | dtsc_envirostor | usace_fuds | epa_pfas_federal
	Category      string   `json:"category"` // superfund | military_cleanup | fuds | federal_pfas
	ExternalID    string   `json:"externalId,omitempty"`
	Name          string   `json:"name"`
	Agency        string   `json:"agency"`
	County        string   `json:"county,omitempty"`
	City          string   `json:"city,omitempty"`
	Status        string   `json:"status"`
	IsActive      bool     `json:"isActive"`
	IsFederal     bool     `json:"isFederal"`
	AffectedMedia string   `json:"affectedMedia,omitempty"`
	Contaminants  string   `json:"contaminants,omitempty"`
	PFASPresence  string   `json:"pfasPresence,omitempty"`
	PFOAMaxPPT    *float64 `json:"pfoaMaxPpt,omitempty"`
	PFOSMaxPPT    *float64 `json:"pfosMaxPpt,omitempty"`
	ReportURL     string   `json:"reportUrl,omitempty"`
	Description   string   `json:"description,omitempty"`
	DistanceMiles float64  `json:"distanceMiles"`
	ContainsPoint bool     `json:"containsPoint"`
	Lat           float64  `json:"lat"`
	Lon           float64  `json:"lon"`
}

type PFASDetectionSummary struct {
	PWSID        string   `json:"pwsid"`
	PWSName      string   `json:"pwsName"`
	Contaminant  string   `json:"contaminant"`
	MaxResultNgL *float64 `json:"maxResultNgL,omitempty"`
	MRLNgL       *float64 `json:"mrlNgL,omitempty"`
	SampleCount  int      `json:"sampleCount"`
	AboveHBSL    bool     `json:"aboveHbsl"`
	LatestDate   string   `json:"latestDate,omitempty"`
	SamplePoint  string   `json:"samplePoint,omitempty"`
	WaterType    string   `json:"waterType,omitempty"`
	UCMRCycle    string   `json:"ucmrCycle,omitempty"`
}

type EnvironmentalContext struct {
	WaterIsolationNote string                    `json:"waterIsolationNote"`
	NearbySites        []NearbyEnvironmentalSite `json:"nearbySites"`
	PFASDetections     []PFASDetectionSummary    `json:"pfasDetections"`
}

type MapLayers struct {
	ServiceBoundaries  GeoJSONCollection `json:"serviceBoundaries"`
	GroundwaterBasin   GeoJSONCollection `json:"groundwaterBasin"`
	Aqueducts          GeoJSONCollection `json:"aqueducts"`
	WaterFeatures      GeoJSONCollection `json:"waterFeatures"`
	BackgroundCanals   GeoJSONCollection `json:"backgroundCanals"`
	EnvironmentalSites GeoJSONCollection `json:"environmentalSites"`
	PFASPoints         GeoJSONCollection `json:"pfasPoints"`
}

type LookupResponse struct {
	Query                QueryLocation         `json:"query"`
	PrimaryPWSID         string                `json:"primaryPwsid"`
	OverlappingSystems   []BoundaryMatch       `json:"overlappingSystems"`
	Systems              []WaterSystemDetail   `json:"systems"`
	GroundwaterBasin     *GroundwaterBasinInfo `json:"groundwaterBasin,omitempty"`
	LegalRecords         []LegalWaterRecord    `json:"legalRecords,omitempty"`
	EnvironmentalContext *EnvironmentalContext `json:"environmentalContext,omitempty"`
	MapLayers            MapLayers             `json:"mapLayers"`
	Bounds               *[4]float64           `json:"bounds,omitempty"` // [minLon, minLat, maxLon, maxLat]
}

type OverviewResponse struct {
	Aqueducts          GeoJSONCollection    `json:"aqueducts"`
	WaterFeatures      GeoJSONCollection    `json:"waterFeatures"`
	ServiceBoundaries  GeoJSONCollection    `json:"serviceBoundaries"`
	EnvironmentalSites GeoJSONCollection    `json:"environmentalSites"`
	PFASPoints         GeoJSONCollection    `json:"pfasPoints"`
	LiveReservoirs     []LiveStationReading `json:"liveReservoirs,omitempty"`
	Snowpack           []LiveStationReading `json:"snowpack,omitempty"`
	Regions            []RegionSummary      `json:"regions"`
	Stats              StatusCounts         `json:"stats"`
}

type StatusCounts struct {
	WaterSystems       int `json:"waterSystems"`
	ServiceBoundaries  int `json:"serviceBoundaries"`
	Facilities         int `json:"facilities"`
	Treatments         int `json:"treatments"`
	WholesaleLinks     int `json:"wholesaleLinks"`
	Aqueducts          int `json:"aqueducts"`
	WaterFeatures      int `json:"waterFeatures"`
	PublicWells        int `json:"publicWells"`
	WaterMains         int `json:"waterMains"`
	EnvironmentalSites int `json:"environmentalSites"`
	PFASDetections     int `json:"pfasDetections"`
}

type IngestRunSummary struct {
	ID              int64   `json:"id"`
	StartedAt       string  `json:"startedAt"`
	FinishedAt      *string `json:"finishedAt,omitempty"`
	Status          string  `json:"status"`
	Counties        string  `json:"counties"`
	SystemsCount    int     `json:"systemsCount"`
	BoundariesCount int     `json:"boundariesCount"`
	FacilitiesCount int     `json:"facilitiesCount"`
	AqueductsCount  int     `json:"aqueductsCount"`
	ErrorText       string  `json:"errorText,omitempty"`
}

type StatusResponse struct {
	OK            bool              `json:"ok"`
	IngestRunning bool              `json:"ingestRunning"`
	IngestStage   string            `json:"ingestStage"`
	Counts        StatusCounts      `json:"counts"`
	Regions       []RegionSummary   `json:"regions"`
	LastIngestRun *IngestRunSummary `json:"lastIngestRun,omitempty"`
}
