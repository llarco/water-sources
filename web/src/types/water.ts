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

export interface WaterSystemDetail {
  pwsid: string;
  name: string;
  role: "retailer" | "wholesaler";
  depth: number;
  county: string;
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
  production: ProductionSlice[];
  facilities: FacilityDetail[];
  wholesaleLinks: WholesaleEdge[];
  emergencyInterties: WholesaleEdge[];
  violations: ViolationDetail[];
}

export interface MapLayers {
  serviceBoundaries: GeoJSONCollection;
  aqueducts: GeoJSONCollection;
  waterFeatures: GeoJSONCollection;
  backgroundCanals: GeoJSONCollection;
}

export interface LookupResponse {
  query: QueryLocation;
  primaryPwsid: string;
  overlappingSystems: BoundaryMatch[];
  systems: WaterSystemDetail[];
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
  waterMains?: number;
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
  lastIngestRun?: IngestRunSummary;
}

export interface OverviewResponse {
  aqueducts: GeoJSONCollection;
  waterFeatures: GeoJSONCollection;
  serviceBoundaries: GeoJSONCollection;
  stats: StatusCounts;
}

export interface SuggestResponse {
  suggestions: { label: string; lat: number; lon: number }[];
  systems: { pwsid: string; name: string; county: string }[];
}

export interface SelectedMapItem {
  kind: "water_feature" | "aqueduct" | "water_main";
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
}

export type BasemapId = "dark" | "vector" | "terrain" | "satellite";

export interface LayerVisibility {
  serviceBoundaries: boolean;
  aqueducts: boolean;
  waterMains: boolean;
  backgroundCanals: boolean;
  reservoirs: boolean;
  treatmentPlants: boolean;
  intakesAndCreeks: boolean;
  intertiesAndGroundwater: boolean;
}
