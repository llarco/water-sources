export interface GeoJSONFeature {
  type: "Feature";
  id?: string;
  geometry: {
    type: string;
    coordinates: unknown;
  };
  properties: Record<string, unknown>;
}

export interface GeoJSONCollection {
  type: "FeatureCollection";
  features: GeoJSONFeature[];
}

export interface QueryLocation {
  input: string;
  matchedAddress: string;
  lat: number;
  lon: number;
  geocoder: string;
  matchType: string;
}

export interface BoundaryMatch {
  pwsid: string;
  name: string;
  boundaryType: string;
  verifiedStatus: string;
  county: string;
  areaSqKm: number;
}

export interface TreatmentDetail {
  treatmentId: string;
  processCode: string;
  objectiveCode: string;
  objectiveName: string;
  description: string;
}

export interface FacilityDetail {
  facilityId: string;
  name: string;
  typeCode: string;
  typeName: string;
  waterTypeCode: string;
  availabilityCode: string;
  isSource: boolean;
  isSourceTreated: boolean;
  sellerPwsid?: string;
  sellerPwsName?: string;
  lat?: number;
  lon?: number;
  featureSlug?: string;
  description?: string;
  treatments: TreatmentDetail[];
}

export interface WholesaleEdge {
  buyerPwsid: string;
  sellerPwsid: string;
  sellerName: string;
  connectionName: string;
  waterTypeCode: string;
  availabilityCode: string;
  notes?: string;
  source: string;
}

export interface ProductionSlice {
  year: number;
  typeCode: string;
  typeName: string;
  quantityAf: number;
  quantityGallons: number;
  sharePercent: number;
}

export interface ViolationDetail {
  violationId: string;
  contaminantCode: string;
  categoryCode: string;
  isHealthBased: boolean;
  status: string;
  beginDate: string;
  endDate: string;
  ruleName: string;
}

export interface RegionSummary {
  code: string;
  boardNumber: number;
  boardName: string;
  shortName: string;
  displayName: string;
  counties: string[];
  centerLat: number;
  centerLon: number;
  defaultZoom: number;
  description: string;
  waterSystems: number;
  serviceBoundaries: number;
  reservoirs: number;
  environmentalSites: number;
}

export interface SAFERRiskProfile {
  waterQualityRisk?: string;
  affordabilityRisk?: string;
  accessibilityRisk?: string;
  tmfRisk?: string;
  droughtRisk?: string;
  overdraftedBasinRisk?: string;
  economicStatus?: string;
  calEnviroScreenScore?: number;
  primaryMclViolation?: string;
  cecRisk?: string;
}

export interface WaterQualitySample {
  analyteCode: string;
  analyteName: string;
  resultValue?: number;
  resultText?: string;
  unit?: string;
  mclValue?: number;
  phgValue?: number;
  exceedsMcl: boolean;
  exceedsPhg: boolean;
  sampleDate?: string;
  source?: string;
}

export interface LiveStationReading {
  stationId: string;
  featureSlug?: string;
  stationName: string;
  kind: "reservoir" | "snowpack" | string;
  storageAf?: number;
  capacityAf?: number;
  pctCapacity?: number;
  sweInches?: number;
  obsDate?: string;
}

export interface GroundwaterBasinInfo {
  basinNumber: string;
  basinName: string;
  subbasinName?: string;
  sgmaPriority?: string;
  criticallyOverdrafted: boolean;
  isAdjudicated: boolean;
  legalNotes?: string;
}

export interface LegalWaterRecord {
  recordKey: string;
  category: "water_right" | "court_order" | "swrcb_order" | "ferc_relicensing" | "superfund_rod" | "academic_study" | string;
  title: string;
  authority: string;
  year?: string;
  citation?: string;
  summary: string;
  url?: string;
  priorityDate?: string;
  faceValueAf?: number;
}

export interface WaterSystemDetail {
  pwsid: string;
  name: string;
  role: "retailer" | "wholesaler";
  depth: number;
  county: string;
  swrcbRegionCode?: string;
  swrcbRegionName?: string;
  city: string;
  regulatingAgency: string;
  federalType: string;
  ownerType: string;
  primarySourceCode: string;
  primarySourceName: string;
  isWholesaler: boolean;
  population: number;
  serviceConnections: number;
  treatmentPlantClass: string;
  distributionSystemClass: string;
  sanitarySurveyDate: string;
  saferStatus: string;
  address: string;
  phone: string;
  email: string;
  ccrUrl: string;
  websiteUrl: string;
  earUrl: string;
  dwwUrl: string;
  summary: string;
  saferRisk?: SAFERRiskProfile;
  qualitySamples?: WaterQualitySample[];
  production: ProductionSlice[];
  productionHistory?: ProductionSlice[];
  facilities: FacilityDetail[];
  wholesaleLinks: WholesaleEdge[];
  emergencyInterties: WholesaleEdge[];
  violations: ViolationDetail[];
}

export interface NearbyEnvironmentalSite {
  siteKey: string;
  source: "epa_superfund" | "dtsc_envirostor" | "usace_fuds" | "epa_pfas_federal" | string;
  category: "superfund" | "military_cleanup" | "fuds" | "federal_pfas" | string;
  externalId?: string;
  name: string;
  agency: string;
  county?: string;
  city?: string;
  status: string;
  isActive: boolean;
  isFederal: boolean;
  affectedMedia?: string;
  contaminants?: string;
  pfasPresence?: string;
  pfoaMaxPpt?: number;
  pfosMaxPpt?: number;
  reportUrl?: string;
  description?: string;
  distanceMiles: number;
  containsPoint: boolean;
  lat: number;
  lon: number;
}

export interface PFASDetectionSummary {
  pwsid: string;
  pwsName: string;
  contaminant: string;
  maxResultNgL?: number;
  mrlNgL?: number;
  sampleCount: number;
  aboveHbsl: boolean;
  latestDate?: string;
  samplePoint?: string;
  waterType?: string;
  ucmrCycle?: string;
}

export interface EnvironmentalContext {
  waterIsolationNote: string;
  nearbySites: NearbyEnvironmentalSite[];
  pfasDetections: PFASDetectionSummary[];
}

export interface MapLayers {
  serviceBoundaries: GeoJSONCollection;
  groundwaterBasin?: GeoJSONCollection;
  aqueducts: GeoJSONCollection;
  waterFeatures: GeoJSONCollection;
  backgroundCanals: GeoJSONCollection;
  environmentalSites?: GeoJSONCollection;
  pfasPoints?: GeoJSONCollection;
}

export interface LookupResponse {
  query: QueryLocation;
  primaryPwsid: string;
  overlappingSystems: BoundaryMatch[];
  systems: WaterSystemDetail[];
  groundwaterBasin?: GroundwaterBasinInfo;
  legalRecords?: LegalWaterRecord[];
  environmentalContext?: EnvironmentalContext;
  mapLayers: MapLayers;
  bounds?: [number, number, number, number];
}

export interface StatusCounts {
  waterSystems: number;
  serviceBoundaries: number;
  facilities: number;
  treatments: number;
  wholesaleLinks: number;
  aqueducts: number;
  waterFeatures: number;
  publicWells?: number;
  waterMains?: number;
  environmentalSites?: number;
  pfasDetections?: number;
}

export interface IngestRunSummary {
  id: number;
  startedAt: string;
  finishedAt?: string;
  status: string;
  counties: string;
  systemsCount: number;
  boundariesCount: number;
  facilitiesCount: number;
  aqueductsCount: number;
  errorText?: string;
}

export interface StatusResponse {
  ok: boolean;
  ingestRunning: boolean;
  ingestStage: string;
  counts: StatusCounts;
  regions?: RegionSummary[];
  lastIngestRun?: IngestRunSummary;
}

export interface OverviewResponse {
  aqueducts: GeoJSONCollection;
  waterFeatures: GeoJSONCollection;
  serviceBoundaries: GeoJSONCollection;
  environmentalSites?: GeoJSONCollection;
  pfasPoints?: GeoJSONCollection;
  liveReservoirs?: LiveStationReading[];
  snowpack?: LiveStationReading[];
  stats: StatusCounts;
  regions?: RegionSummary[];
}

export interface SuggestResponse {
  suggestions: {
    label: string;
    lat: number;
    lon: number;
    magicKey?: string;
    systemName?: string;
  }[];
  systems: { pwsid: string; name: string; county: string }[];
}

export interface SelectedMapItem {
  kind: "water_feature" | "aqueduct" | "water_main" | "environmental_site" | "pfas_point";
  slug: string;
  name: string;
  featureType?: string;
  operator?: string;
  lengthMiles?: number;
  sourceName?: string;
  destinationName?: string;
  county?: string;
  watershed?: string;
  capacityAf?: number;
  capacityMgd?: number;
  elevationFt?: number;
  liveStorageAf?: number;
  livePctCapacity?: number;
  liveObsDate?: string;
  cdecStationId?: string;
  topScreenFt?: number;
  bottomScreenFt?: number;
  wellDepthFt?: number;
  lat?: number;
  lon?: number;
  description?: string;
  sourceUrl?: string;
  dataSource?: string;
  accuracy?: string;
  diameterInches?: number;
  material?: string;
  isFeeder?: boolean;
  latestPermit?: string;
  latestDate?: string;
  permitCount?: number;
  sdwisFacilities?: string[];
  treatments?: string[];
  systemPwsids?: string[];
  // Environmental / Military / PFAS fields
  agency?: string;
  status?: string;
  isActive?: boolean;
  externalId?: string;
  category?: string;
  affectedMedia?: string;
  contaminants?: string;
  pfasPresence?: string;
  pfoaMaxPpt?: number;
  pfosMaxPpt?: number;
  maxResultNgL?: number;
  samplePoint?: string;
  waterType?: string;
  aboveHbsl?: boolean;
}

export type BasemapId = "dark" | "vector" | "terrain" | "satellite";

export type AppSection = "sources" | "violations";

export interface TriageSummary {
  activeSdwisSystems: number;
  sablPolygons: number;
  sdwisMissingSabl: number;
  stateSmallSystems: number;
  plssAtRiskSections: number;
  totalCandidates: number;
  highPriority: number;
  mediumPriority: number;
  lowPriority: number;
  unregisteredBucket: number;
  boundaryGapBucket: number;
  failingPwsCount: number;
  atRiskPwsCount: number;
}

export interface TriageRegionRollup {
  code: string;
  boardNumber: number;
  shortName: string;
  displayName: string;
  candidates: number;
  high: number;
  ssws: number;
  missingSabl: number;
  failingPws: number;
}

export interface TriageCountyCount {
  county: string;
  regionCode: string;
  candidates: number;
  high: number;
}

export interface NAIPTankCandidate {
  x_pct: number;
  y_pct: number;
  diam_m: number;
  circularity: number;
}

export interface NAIPCVMetrics {
  cv_score: number;
  tank_candidates: NAIPTankCandidate[];
  tank_count: number;
  roof_count: number;
  impervious_pct: number;
  green_pct: number;
  cv_signals: string[];
  window_m: number;
  m_per_px: number;
}

export interface ScreeningCandidate {
  candidateId: string;
  rank: number;
  county: string;
  regionCode: string;
  sourceTrack: string;
  triageBucket: string;
  name: string;
  place: string;
  category: string;
  statute: string;
  vectorScore: number;
  cvScore: number;
  compositeScore: number;
  priorityTier: "High" | "Medium" | "Low" | string;
  pop2020: number;
  hu2020: number;
  densityHuAcre: number;
  landAcres: number;
  parcelCount: number;
  totalBldgSqFt: number;
  useDescriptions: string[];
  sampleAddresses: string[];
  apns: string[];
  assrUrl?: string;
  nearestPwsKm: number;
  nearestPwsName: string;
  nearestPwsId: string;
  plssRisk: {
    mtrs?: string;
    domestic_wells?: number;
    combined_risk?: string;
    wq_risk?: string;
    ws_risk?: string;
    se_risk?: string;
  };
  reasons: string[];
  naipCv?: NAIPCVMetrics;
  hasNaip: boolean;
  lat: number;
  lon: number;
  geometry?: { type: string; coordinates: unknown };
}

export interface MissingSABLSystem {
  pwsid: string;
  name: string;
  county: string;
  regionCode: string;
  federalType: string;
  population: number;
  connections: number;
  city: string;
  saferStatus: string;
  saferGeomSource: string;
  lat?: number;
  lon?: number;
}

export interface StateSmallSystem {
  pwsid: string;
  name: string;
  county: string;
  regionCode: string;
  connections: number;
  population: number;
  city: string;
  address: string;
  combinedRisk: string;
  wqRisk: string;
  wsRisk: string;
  lat: number;
  lon: number;
}

export interface SAFERFlaggedSystem {
  pwsid: string;
  name: string;
  county: string;
  regionCode: string;
  federalType: string;
  population: number;
  connections: number;
  saferStatus: string;
  primarySource: string;
  waterQualityRisk: string;
  lat?: number;
  lon?: number;
}

export interface TriageOverviewResponse {
  regionFilter: string;
  countyFilter: string;
  summary: TriageSummary;
  regions: TriageRegionRollup[];
  counties: TriageCountyCount[];
  candidates: ScreeningCandidate[];
  missingSabl: MissingSABLSystem[];
  ssws: StateSmallSystem[];
  failingSystems: SAFERFlaggedSystem[];
}

export interface TriageLayerVisibility {
  candidates: boolean;
  registeredBoundaries: boolean;
  plssRisk: boolean;
  saferRisk: boolean;
  ssws: boolean;
}

export interface AuthStatusResponse {
  gated: boolean;
  authenticated: boolean;
  publicMode: boolean;
  adminAllowed: boolean;
  label?: string;
}

export interface AccessCodeRecord {
  id: number;
  label: string;
  codePreview: string;
  enabled: boolean;
  expiresAt?: string;
  useCount: number;
  lastUsedAt?: string;
  createdAt: string;
}

export interface AccessCodesListResponse {
  codes: AccessCodeRecord[];
  gatedHosts: string[];
}

export interface LayerVisibility {
  serviceBoundaries: boolean;
  groundwaterBasins: boolean;
  aqueducts: boolean;
  waterMains: boolean;
  backgroundCanals: boolean;
  reservoirs: boolean;
  treatmentPlants: boolean;
  intakesAndCreeks: boolean;
  intertiesAndGroundwater: boolean;
  environmentalSites: boolean;
  pfasLayer: boolean;
}
