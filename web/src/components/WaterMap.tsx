import React, { useEffect, useRef } from "react";
import maplibregl, { type StyleSpecification } from "maplibre-gl";
import { vectorTileTemplate } from "../api/water";
import { escapeHtml, safeCssColor } from "../utils/url";
import type {
  AppSection,
  BasemapId,
  GeoJSONCollection,
  LayerVisibility,
  LookupResponse,
  OverviewResponse,
  SelectedMapItem,
  TriageLayerVisibility,
} from "../types/water";

interface WaterMapProps {
  appSection: AppSection;
  basemap: BasemapId;
  layers: LayerVisibility;
  triageLayers: TriageLayerVisibility;
  triageRegion?: string;
  triageCounty?: string;
  includeBoundaryGaps?: boolean;
  selectedCandidateId: string | null;
  selectedCandidateGeometry?: unknown | null;
  overview: OverviewResponse | null;
  lookup: LookupResponse | null;
  selectedItem: SelectedMapItem | null;
  userLocation: { lat: number; lon: number } | null;
  flyToTarget: { lat: number; lon: number; zoom?: number; seq: number } | null;
  fitBoundsSeq: number;
  resetViewSeq: number;
  onSelectItem: (item: SelectedMapItem | null) => void;
  onMapClickLookup: (lat: number, lon: number) => void;
  onSelectPWSID: (pwsid: string) => void;
  onSelectCandidateId?: (id: string) => void;
}

const EMPTY_FC: GeoJSONCollection = { type: "FeatureCollection", features: [] };

function buildBasemapStyle(basemap: BasemapId): StyleSpecification | string {
  // OpenFreeMap vector styles: 100% free, keyless, open-source OSM vector tiles (crisp at all zoom levels)
  if (basemap === "dark") {
    return "https://tiles.openfreemap.org/styles/dark";
  }
  if (basemap === "vector") {
    return "https://tiles.openfreemap.org/styles/liberty";
  }

  const glyphs = "https://tiles.openfreemap.org/fonts/{fontstack}/{range}.pbf";

  if (basemap === "satellite") {
    return {
      version: 8,
      glyphs,
      sources: {
        base: {
          type: "raster",
          tiles: [
            "https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}",
          ],
          tileSize: 256,
          maxzoom: 17,
          attribution: "Imagery &copy; Esri, Maxar, Earthstar Geographics",
        },
        labels: {
          type: "raster",
          tiles: [
            "https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Dark_Gray_Reference/MapServer/tile/{z}/{y}/{x}",
          ],
          tileSize: 256,
          maxzoom: 14,
        },
      },
      layers: [
        { id: "basemap-base", type: "raster", source: "base", minzoom: 0, maxzoom: 22 },
        {
          id: "basemap-labels",
          type: "raster",
          source: "labels",
          minzoom: 0,
          maxzoom: 22,
          paint: { "raster-opacity": 0.85 },
        },
      ],
    };
  }

  return {
    version: 8,
    glyphs,
    sources: {
      base: {
        type: "raster",
        tiles: [
          "https://server.arcgisonline.com/ArcGIS/rest/services/World_Topo_Map/MapServer/tile/{z}/{y}/{x}",
        ],
        tileSize: 256,
        maxzoom: 17,
        attribution: "Tiles &copy; Esri &mdash; USGS, NOAA",
      },
    },
    layers: [
      { id: "basemap-base", type: "raster", source: "base", minzoom: 0, maxzoom: 22 },
    ],
  };
}

function parseArrayProp(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map(String);
  if (typeof raw === "string" && raw.startsWith("[")) {
    try {
      const parsed = JSON.parse(raw);
      if (Array.isArray(parsed)) return parsed.map(String);
    } catch {
      return [];
    }
  }
  return [];
}

function featureTypeColor(ftype: string): string {
  switch (ftype) {
    case "reservoir":
      return "#38bdf8"; // sky-400
    case "creek":
    case "river":
    case "intake":
      return "#10b981"; // emerald-500
    case "treatment_plant":
      return "#f59e0b"; // amber-500
    case "disinfection":
      return "#a855f7"; // purple-500
    case "intertie":
      return "#22d3ee"; // cyan-400
    case "groundwater_basin":
    case "well":
      return "#14b8a6"; // teal-500
    default:
      return "#94a3b8";
  }
}

function filterFeaturesByVisibility(
  fc: GeoJSONCollection,
  layers: LayerVisibility,
): GeoJSONCollection {
  return {
    type: "FeatureCollection",
    features: fc.features.filter((f) => {
      const ft = String(f.properties?.featureType ?? "");
      if (ft === "reservoir") return layers.reservoirs;
      if (ft === "treatment_plant" || ft === "disinfection") return layers.treatmentPlants;
      if (ft === "creek" || ft === "river" || ft === "intake") return layers.intakesAndCreeks;
      if (ft === "intertie" || ft === "groundwater_basin" || ft === "well") return layers.intertiesAndGroundwater;
      return true;
    }),
  };
}

export const WaterMap: React.FC<WaterMapProps> = ({
  appSection,
  basemap,
  layers,
  triageLayers,
  triageRegion = "ALL",
  triageCounty = "ALL",
  includeBoundaryGaps = false,
  selectedCandidateId,
  selectedCandidateGeometry = null,
  overview,
  lookup,
  selectedItem,
  userLocation,
  flyToTarget,
  fitBoundsSeq,
  resetViewSeq,
  onSelectItem,
  onMapClickLookup,
  onSelectPWSID,
  onSelectCandidateId,
}) => {
  const containerRef = useRef<HTMLDivElement>(null);
  const mapRef = useRef<maplibregl.Map | null>(null);
  const addressMarkerRef = useRef<maplibregl.Marker | null>(null);
  const userMarkerRef = useRef<maplibregl.Marker | null>(null);
  const animFrameRef = useRef<number | null>(null);
  const styleLoadedRef = useRef(false);
  const refreshMainsRef = useRef<(() => void) | null>(null);

  const callbacksRef = useRef({
    onSelectItem,
    onMapClickLookup,
    onSelectPWSID,
    onSelectCandidateId,
  });
  callbacksRef.current = {
    onSelectItem,
    onMapClickLookup,
    onSelectPWSID,
    onSelectCandidateId,
  };

  const dataRef = useRef({
    appSection,
    overview,
    lookup,
    layers,
    triageLayers,
    triageRegion,
    triageCounty,
    includeBoundaryGaps,
    selectedCandidateId,
    selectedCandidateGeometry,
    selectedItem,
    userLocation,
  });
  dataRef.current = {
    appSection,
    overview,
    lookup,
    layers,
    triageLayers,
    triageRegion,
    triageCounty,
    includeBoundaryGaps,
    selectedCandidateId,
    selectedCandidateGeometry,
    selectedItem,
    userLocation,
  };

  const syncDataToMap = () => {
    const map = mapRef.current;
    if (!map || !styleLoadedRef.current) return;

    const {
      appSection: section,
      overview: ov,
      lookup: lk,
      layers: vis,
      triageLayers: tVis,
      triageRegion: tReg,
      triageCounty: tCnty,
      includeBoundaryGaps: showGaps,
      selectedCandidateId: selCandId,
      selectedCandidateGeometry: selCandGeom,
    } = dataRef.current;
    const isViolations = section === "violations";

    const boundariesFC = isViolations
      ? tVis.registeredBoundaries
        ? ov?.serviceBoundaries ?? EMPTY_FC
        : EMPTY_FC
      : vis.serviceBoundaries
        ? lk
          ? lk.mapLayers.serviceBoundaries
          : ov?.serviceBoundaries ?? EMPTY_FC
        : EMPTY_FC;

    const aqueductsFC =
      !isViolations && vis.aqueducts
        ? (lk ? lk.mapLayers.aqueducts : ov?.aqueducts ?? EMPTY_FC)
        : EMPTY_FC;

    const bgCanalsFC =
      !isViolations && vis.backgroundCanals && lk ? lk.mapLayers.backgroundCanals : EMPTY_FC;

    const rawFeatures = isViolations
      ? EMPTY_FC
      : lk
        ? lk.mapLayers.waterFeatures
        : ov?.waterFeatures ?? EMPTY_FC;
    const featuresFC = filterFeaturesByVisibility(rawFeatures, vis);

    const setSrc = (id: string, fc: GeoJSONCollection) => {
      const src = map.getSource(id) as maplibregl.GeoJSONSource | undefined;
      if (src) src.setData(fc as unknown as GeoJSON.GeoJSON);
    };

    setSrc("service-boundaries", boundariesFC);
    setSrc("lookup-gw-basin", !isViolations ? lk?.mapLayers.groundwaterBasin ?? EMPTY_FC : EMPTY_FC);
    setSrc("background-canals", bgCanalsFC);
    setSrc("aqueducts", aqueductsFC);
    setSrc("water-features", featuresFC);

    // Toggle PostGIS Binary MVT Vector Tile layers cleanly
    const setVis = (layerId: string, visible: boolean) => {
      if (map.getLayer(layerId)) {
        map.setLayoutProperty(layerId, "visibility", visible ? "visible" : "none");
      }
    };
    setVis("water-mains-local", !isViolations && vis.waterMains);
    setVis("water-mains-feeder", !isViolations && vis.waterMains);
    setVis("gw-basins-fill", !isViolations && vis.groundwaterBasins);
    setVis("gw-basins-line", !isViolations && vis.groundwaterBasins);

    // Potential Violations / Regulatory Screening MVT vector tile layers
    setVis("plss-risk-fill", isViolations && tVis.plssRisk);
    setVis("plss-risk-line", isViolations && tVis.plssRisk);
    setVis("safer-risk-fill", isViolations && tVis.saferRisk);
    setVis("safer-risk-outline", isViolations && tVis.saferRisk);
    setVis("ssws-dot", isViolations && tVis.ssws);
    setVis("triage-candidates-fill", isViolations && tVis.candidates);
    setVis("triage-candidates-outline", isViolations && tVis.candidates);
    setVis("triage-candidates-pin", isViolations && tVis.candidates);
    setVis("triage-candidates-selected", isViolations && tVis.candidates && Boolean(selCandId));

    // Apply region / county / bucket filter to MVT candidate layers so map stays clutter-free
    const candFilters: maplibregl.FilterSpecification[] = [];
    if (!showGaps) {
      candFilters.push(["==", ["get", "triageBucket"], "Potential Unregistered System"]);
    }
    if (tReg && tReg !== "ALL") {
      candFilters.push(["==", ["get", "regionCode"], tReg]);
    }
    if (tCnty && tCnty !== "ALL") {
      candFilters.push(["==", ["get", "county"], tCnty]);
    }
    const combinedFilter: maplibregl.FilterSpecification | null =
      candFilters.length === 0
        ? null
        : candFilters.length === 1
          ? candFilters[0]
          : (["all", ...candFilters] as maplibregl.FilterSpecification);
    for (const lid of ["triage-candidates-fill", "triage-candidates-outline", "triage-candidates-pin"]) {
      if (map.getLayer(lid)) {
        map.setFilter(lid, combinedFilter);
      }
    }
    if (map.getLayer("triage-candidates-selected")) {
      map.setFilter("triage-candidates-selected", [
        "==",
        ["get", "candidateId"],
        selCandId ?? "",
      ]);
    }

    // Highlighted exact area polygon of the currently selected candidate
    const selGeomFC: GeoJSONCollection =
      isViolations && selCandGeom
        ? {
            type: "FeatureCollection",
            features: [
              {
                type: "Feature",
                geometry: selCandGeom as { type: string; coordinates: unknown },
                properties: { candidateId: selCandId ?? "" },
              },
            ],
          }
        : EMPTY_FC;
    setSrc("selected-candidate-geom", selGeomFC);

    // Environmental / Military Cleanup Sites (EPA Superfund NPL, USACE FUDS, DTSC EnviroStor, EPA DoD PFAS)
    const envRaw =
      !isViolations && vis.environmentalSites
        ? (ov?.environmentalSites?.features?.length
            ? ov.environmentalSites
            : lk?.mapLayers.environmentalSites ?? EMPTY_FC)
        : EMPTY_FC;
    const envPolys: GeoJSONCollection = {
      type: "FeatureCollection",
      features: envRaw.features.filter(
        (f) => f.geometry?.type === "Polygon" || f.geometry?.type === "MultiPolygon",
      ),
    };
    const envPts: GeoJSONCollection = {
      type: "FeatureCollection",
      features: envRaw.features.filter((f) => f.geometry?.type === "Point"),
    };
    setSrc("env-sites-polygons", envPolys);
    setSrc("env-sites-points", envPts);

    const pfasFC = !isViolations && vis.pfasLayer ? (ov?.pfasPoints ?? EMPTY_FC) : EMPTY_FC;
    setSrc("pfas-points", pfasFC);

    // User GPS blue dot (when location detected and not duplicating the lookup pin)
    if (userMarkerRef.current) {
      userMarkerRef.current.remove();
      userMarkerRef.current = null;
    }
    const ul = dataRef.current.userLocation;
    if (ul && !lk && !isViolations) {
      const uEl = document.createElement("div");
      uEl.className = "relative flex items-center justify-center";
      uEl.innerHTML = `
        <span class="address-pulse-ring absolute h-7 w-7 rounded-full bg-sky-400/50"></span>
        <span class="relative flex h-3.5 w-3.5 rounded-full border-2 border-white bg-sky-500 shadow-lg"></span>
      `;
      userMarkerRef.current = new maplibregl.Marker({ element: uEl })
        .setLngLat([ul.lon, ul.lat])
        .addTo(map);
    }

    // Address pin marker
    if (addressMarkerRef.current) {
      addressMarkerRef.current.remove();
      addressMarkerRef.current = null;
    }
    if (!isViolations && lk && lk.query.lat && lk.query.lon) {
      const el = document.createElement("div");
      el.className = "relative flex items-center justify-center";
      el.innerHTML = `
        <span class="address-pulse-ring absolute h-8 w-8 rounded-full bg-rose-500/60"></span>
        <span class="relative flex h-4 w-4 items-center justify-center rounded-full border-2 border-white bg-rose-500 shadow-lg"></span>
      `;
      addressMarkerRef.current = new maplibregl.Marker({ element: el })
        .setLngLat([lk.query.lon, lk.query.lat])
        .setPopup(
          new maplibregl.Popup({ offset: 14, closeButton: false }).setHTML(
            `<div class="text-xs font-semibold text-white">${escapeHtml(lk.query.matchedAddress)}</div>
             <div class="mt-0.5 text-[10px] text-slate-400">${escapeHtml(lk.query.geocoder)}</div>`,
          ),
        )
        .addTo(map);
    }
  };

  const installVectorLayers = (map: maplibregl.Map) => {
    if (map.getSource("service-boundaries")) return;
    // 1. Service Area Boundaries
    map.addSource("service-boundaries", { type: "geojson", data: EMPTY_FC as unknown as GeoJSON.GeoJSON });
    map.addLayer({
      id: "service-boundaries-fill",
      type: "fill",
      source: "service-boundaries",
      paint: {
        "fill-color": [
          "case",
          ["==", ["get", "role"], "retailer"],
          "#10b981",
          ["==", ["get", "role"], "wholesaler"],
          "#38bdf8",
          "#38bdf8",
        ],
        "fill-opacity": [
          "case",
          ["==", ["get", "role"], "retailer"],
          0.22,
          ["==", ["get", "role"], "wholesaler"],
          0.07,
          0.09,
        ],
      },
    });
    map.addLayer({
      id: "service-boundaries-line",
      type: "line",
      source: "service-boundaries",
      paint: {
        "line-color": [
          "case",
          ["==", ["get", "role"], "retailer"],
          "#34d399",
          "#38bdf8",
        ],
        "line-width": [
          "case",
          ["==", ["get", "role"], "retailer"],
          2.5,
          1.1,
        ],
        "line-opacity": [
          "case",
          ["==", ["get", "role"], "retailer"],
          0.95,
          0.45,
        ],
      },
    });

    // 1a. CA DWR Bulletin 118 / SGMA Groundwater Basins (PostGIS ST_AsMVT binary vector tiles)
    map.addSource("groundwater-basins-mvt", {
      type: "vector",
      tiles: [vectorTileTemplate("groundwater_basins")],
      minzoom: 5,
      maxzoom: 14,
    });
    map.addLayer({
      id: "gw-basins-fill",
      type: "fill",
      source: "groundwater-basins-mvt",
      "source-layer": "groundwater_basins",
      paint: {
        "fill-color": [
          "case",
          ["==", ["get", "criticallyOverdrafted"], true],
          "#f43f5e",
          ["==", ["get", "isAdjudicated"], true],
          "#a855f7",
          ["==", ["get", "sgmaPriority"], "High"],
          "#f59e0b",
          "#14b8a6",
        ],
        "fill-opacity": 0.11,
      },
    });
    map.addLayer({
      id: "gw-basins-line",
      type: "line",
      source: "groundwater-basins-mvt",
      "source-layer": "groundwater_basins",
      paint: {
        "line-color": [
          "case",
          ["==", ["get", "criticallyOverdrafted"], true],
          "#fb7185",
          ["==", ["get", "isAdjudicated"], true],
          "#c084fc",
          ["==", ["get", "sgmaPriority"], "High"],
          "#fbbf24",
          "#2dd4bf",
        ],
        "line-width": 1.3,
        "line-dasharray": [4, 3],
        "line-opacity": 0.55,
      },
    });

    // 1a2. Highlighted underlying Groundwater Basin polygon for active lookup (shows aquifer for Rio Vista, San Jose, etc.)
    map.addSource("lookup-gw-basin", { type: "geojson", data: EMPTY_FC as unknown as GeoJSON.GeoJSON });
    map.addLayer({
      id: "lookup-gw-basin-fill",
      type: "fill",
      source: "lookup-gw-basin",
      paint: {
        "fill-color": [
          "case",
          ["==", ["get", "criticallyOverdrafted"], true],
          "#f43f5e",
          ["==", ["get", "isAdjudicated"], true],
          "#a855f7",
          "#14b8a6",
        ],
        "fill-opacity": 0.1,
      },
    });
    map.addLayer({
      id: "lookup-gw-basin-line",
      type: "line",
      source: "lookup-gw-basin",
      paint: {
        "line-color": [
          "case",
          ["==", ["get", "criticallyOverdrafted"], true],
          "#fb7185",
          ["==", ["get", "isAdjudicated"], true],
          "#c084fc",
          "#2dd4bf",
        ],
        "line-width": 1.6,
        "line-dasharray": [4, 3],
        "line-opacity": 0.72,
      },
    });

    // 1b. EPA Superfund NPL & USACE FUDS Polygon Footprints
    map.addSource("env-sites-polygons", { type: "geojson", data: EMPTY_FC as unknown as GeoJSON.GeoJSON });
    map.addLayer({
      id: "env-sites-poly-fill",
      type: "fill",
      source: "env-sites-polygons",
      paint: {
        "fill-color": [
          "case",
          ["==", ["get", "isActive"], false],
          "#94a3b8",
          ["==", ["get", "category"], "superfund"],
          "#f43f5e",
          "#f97316",
        ],
        "fill-opacity": [
          "case",
          ["==", ["get", "isActive"], false],
          0.1,
          0.22,
        ],
      },
    });
    map.addLayer({
      id: "env-sites-poly-line",
      type: "line",
      source: "env-sites-polygons",
      paint: {
        "line-color": [
          "case",
          ["==", ["get", "isActive"], false],
          "#94a3b8",
          ["==", ["get", "category"], "superfund"],
          "#fb7185",
          "#fb923c",
        ],
        "line-width": 1.8,
        "line-dasharray": [3, 2],
        "line-opacity": [
          "case",
          ["==", ["get", "isActive"], false],
          0.55,
          0.9,
        ],
      },
    });
    map.addLayer({
      id: "env-sites-poly-label",
      type: "symbol",
      source: "env-sites-polygons",
      minzoom: 10.2,
      layout: {
        "text-field": ["get", "name"],
        "text-font": ["Noto Sans Bold"],
        "text-size": 10,
        "text-max-width": 12,
        "text-allow-overlap": false,
      },
      paint: {
        "text-color": "#fda4af",
        "text-halo-color": "rgba(9, 13, 22, 0.92)",
        "text-halo-width": 1.4,
      },
    });

    // 1c. DTSC EnviroStor Military Cleanup Parcels & EPA DoD PFAS Installations (Points)
    map.addSource("env-sites-points", { type: "geojson", data: EMPTY_FC as unknown as GeoJSON.GeoJSON });
    map.addLayer({
      id: "env-sites-federal-pfas",
      type: "circle",
      source: "env-sites-points",
      filter: ["==", ["get", "category"], "federal_pfas"],
      minzoom: 7.2,
      paint: {
        "circle-radius": ["interpolate", ["linear"], ["zoom"], 7.5, 4.5, 12, 7.5],
        "circle-color": "#f97316",
        "circle-stroke-color": "#090d16",
        "circle-stroke-width": 1.8,
        "circle-opacity": 0.92,
      },
    });
    map.addLayer({
      id: "env-sites-parcels",
      type: "circle",
      source: "env-sites-points",
      filter: ["!=", ["get", "category"], "federal_pfas"],
      minzoom: 9.8,
      paint: {
        "circle-radius": ["interpolate", ["linear"], ["zoom"], 10, 3.8, 14, 6.2],
        "circle-color": [
          "case",
          ["==", ["get", "isActive"], true],
          "#fb7185",
          "#94a3b8",
        ],
        "circle-stroke-color": "#090d16",
        "circle-stroke-width": 1.5,
        "circle-opacity": [
          "case",
          ["==", ["get", "isActive"], true],
          0.9,
          0.6,
        ],
      },
    });

    // 1d. EPA UCMR Drinking Water PFAS Detections & SWRCB GAMA PFAS Study Wells
    map.addSource("pfas-points", { type: "geojson", data: EMPTY_FC as unknown as GeoJSON.GeoJSON });
    map.addLayer({
      id: "pfas-points-dot",
      type: "circle",
      source: "pfas-points",
      minzoom: 9.2,
      paint: {
        "circle-radius": [
          "case",
          ["==", ["get", "source"], "epa_ucmr"],
          5.5,
          3.8,
        ],
        "circle-color": [
          "case",
          ["==", ["get", "source"], "epa_ucmr"],
          "#e879f9",
          "#c084fc",
        ],
        "circle-stroke-color": "#090d16",
        "circle-stroke-width": 1.4,
        "circle-opacity": 0.88,
      },
    });

    // 2. Background Regional Aqueducts (dimmed context when viewing a specific address)
    map.addSource("background-canals", { type: "geojson", data: EMPTY_FC as unknown as GeoJSON.GeoJSON });
    map.addLayer({
      id: "background-canals-line",
      type: "line",
      source: "background-canals",
      paint: {
        "line-color": "#64748b",
        "line-width": 1.6,
        "line-opacity": 0.35,
        "line-dasharray": [4, 4],
      },
    });

    // 2b. Permit-Verified & Agency GIS Street Water Mains (PostGIS ST_AsMVT binary vector tiles)
    map.addSource("water-mains-mvt", {
      type: "vector",
      tiles: [vectorTileTemplate("water_mains")],
      minzoom: 11,
      maxzoom: 15,
    });
    map.addLayer({
      id: "water-mains-local",
      type: "line",
      source: "water-mains-mvt",
      "source-layer": "water_mains",
      filter: ["!=", ["get", "isFeeder"], true],
      minzoom: 13,
      layout: { "line-cap": "round", "line-join": "round" },
      paint: {
        "line-color": "#38bdf8",
        "line-width": ["interpolate", ["linear"], ["zoom"], 13, 1.1, 15, 2.2],
        "line-opacity": 0.62,
      },
    });
    map.addLayer({
      id: "water-mains-feeder",
      type: "line",
      source: "water-mains-mvt",
      "source-layer": "water_mains",
      filter: ["==", ["get", "isFeeder"], true],
      minzoom: 11.2,
      layout: { "line-cap": "round", "line-join": "round" },
      paint: {
        "line-color": "#22d3ee",
        "line-width": ["interpolate", ["linear"], ["zoom"], 11.2, 1.6, 14.5, 3.2],
        "line-opacity": 0.88,
      },
    });

    // 3. Active Aqueducts & Conveyance Pipelines
    //    - accuracy == "surveyed": SOLID glowing line + animated flow dashes
    //    - accuracy != "surveyed": DASHED line (underground tunnels / approximate corridors)
    map.addSource("aqueducts", { type: "geojson", data: EMPTY_FC as unknown as GeoJSON.GeoJSON });
    map.addLayer({
      id: "aqueducts-glow",
      type: "line",
      source: "aqueducts",
      filter: ["==", ["get", "accuracy"], "surveyed"],
      layout: { "line-cap": "round", "line-join": "round" },
      paint: {
        "line-color": ["coalesce", ["get", "color"], "#38bdf8"],
        "line-width": 10,
        "line-blur": 6,
        "line-opacity": 0.4,
      },
    });
    map.addLayer({
      id: "aqueducts-core",
      type: "line",
      source: "aqueducts",
      filter: ["==", ["get", "accuracy"], "surveyed"],
      layout: { "line-cap": "round", "line-join": "round" },
      paint: {
        "line-color": ["coalesce", ["get", "color"], "#38bdf8"],
        "line-width": 3.6,
        "line-opacity": 0.95,
      },
    });
    map.addLayer({
      id: "aqueducts-flow",
      type: "line",
      source: "aqueducts",
      filter: ["==", ["get", "accuracy"], "surveyed"],
      layout: { "line-cap": "round", "line-join": "round" },
      paint: {
        "line-color": "#ffffff",
        "line-width": 2,
        "line-opacity": 0.72,
        "line-dasharray": [0, 4, 3],
      },
    });
    map.addLayer({
      id: "aqueducts-approx",
      type: "line",
      source: "aqueducts",
      filter: ["!=", ["get", "accuracy"], "surveyed"],
      layout: { "line-cap": "butt", "line-join": "round" },
      paint: {
        "line-color": ["coalesce", ["get", "color"], "#38bdf8"],
        "line-width": 2.8,
        "line-opacity": 0.85,
        "line-dasharray": [3, 2.5],
      },
    });

    // 4. Water Features (Reservoirs, Creeks, Intakes, Treatment Plants, Disinfection, Interties)
    map.addSource("water-features", { type: "geojson", data: EMPTY_FC as unknown as GeoJSON.GeoJSON });
    map.addLayer({
      id: "water-features-halo",
      type: "circle",
      source: "water-features",
      paint: {
        "circle-radius": [
          "case",
          ["==", ["get", "featureType"], "reservoir"],
          ["case", [">=", ["coalesce", ["get", "capacityAf"], 0], 1000], 13, 9.5],
          ["==", ["get", "featureType"], "treatment_plant"],
          12,
          ["==", ["get", "featureType"], "disinfection"],
          12,
          ["==", ["get", "featureType"], "well"],
          7.5,
          10,
        ],
        "circle-color": [
          "match",
          ["get", "featureType"],
          "reservoir",
          "#38bdf8",
          "creek",
          "#10b981",
          "river",
          "#10b981",
          "intake",
          "#10b981",
          "treatment_plant",
          "#f59e0b",
          "disinfection",
          "#a855f7",
          "intertie",
          "#22d3ee",
          "groundwater_basin",
          "#14b8a6",
          "well",
          "#14b8a6",
          "#94a3b8",
        ],
        "circle-opacity": 0.24,
      },
    });
    map.addLayer({
      id: "water-features-dot",
      type: "circle",
      source: "water-features",
      paint: {
        "circle-radius": [
          "case",
          ["==", ["get", "featureType"], "reservoir"],
          ["case", [">=", ["coalesce", ["get", "capacityAf"], 0], 1000], 7.5, 5.5],
          ["==", ["get", "featureType"], "treatment_plant"],
          7,
          ["==", ["get", "featureType"], "disinfection"],
          7,
          ["==", ["get", "featureType"], "well"],
          4.5,
          6,
        ],
        "circle-color": [
          "match",
          ["get", "featureType"],
          "reservoir",
          "#38bdf8",
          "creek",
          "#10b981",
          "river",
          "#10b981",
          "intake",
          "#10b981",
          "treatment_plant",
          "#f59e0b",
          "disinfection",
          "#a855f7",
          "intertie",
          "#22d3ee",
          "groundwater_basin",
          "#14b8a6",
          "well",
          "#14b8a6",
          "#94a3b8",
        ],
        "circle-stroke-color": "#090d16",
        "circle-stroke-width": 2,
      },
    });
    map.addLayer({
      id: "water-features-label",
      type: "symbol",
      source: "water-features",
      layout: {
        "text-field": ["get", "name"],
        "text-font": ["Noto Sans Bold"],
        "text-size": 11,
        "text-offset": [0, 1.35],
        "text-anchor": "top",
        "text-max-width": 14,
        "text-allow-overlap": false,
      },
      paint: {
        "text-color": "#f8fafc",
        "text-halo-color": "rgba(9, 13, 22, 0.92)",
        "text-halo-width": 1.6,
      },
    });

    // 5. Potential Violations & Regulatory Screening PostGIS MVT Layers (visible in "violations" section)
    map.addSource("plss-risk-mvt", {
      type: "vector",
      tiles: [vectorTileTemplate("plss_risk")],
      minzoom: 6,
      maxzoom: 14,
    });
    map.addLayer({
      id: "plss-risk-fill",
      type: "fill",
      source: "plss-risk-mvt",
      "source-layer": "plss_risk",
      layout: { visibility: "none" },
      paint: {
        "fill-color": [
          "case",
          ["==", ["get", "combinedRisk"], "At-risk"],
          "#ef4444",
          "#f97316",
        ],
        "fill-opacity": [
          "case",
          ["==", ["get", "combinedRisk"], "At-risk"],
          0.26,
          0.16,
        ],
      },
    });
    map.addLayer({
      id: "plss-risk-line",
      type: "line",
      source: "plss-risk-mvt",
      "source-layer": "plss_risk",
      layout: { visibility: "none" },
      paint: {
        "line-color": [
          "case",
          ["==", ["get", "combinedRisk"], "At-risk"],
          "#f87171",
          "#fb923c",
        ],
        "line-width": 0.9,
        "line-opacity": 0.45,
      },
    });

    map.addSource("safer-risk-mvt", {
      type: "vector",
      tiles: [vectorTileTemplate("safer_risk_boundaries")],
      minzoom: 5,
      maxzoom: 14,
    });
    map.addLayer({
      id: "safer-risk-fill",
      type: "fill",
      source: "safer-risk-mvt",
      "source-layer": "safer_risk_boundaries",
      layout: { visibility: "none" },
      paint: {
        "fill-color": [
          "case",
          ["==", ["downcase", ["coalesce", ["get", "saferStatus"], ""]], "failing"],
          "#dc2626",
          "#d97706",
        ],
        "fill-opacity": 0.34,
      },
    });
    map.addLayer({
      id: "safer-risk-outline",
      type: "line",
      source: "safer-risk-mvt",
      "source-layer": "safer_risk_boundaries",
      layout: { visibility: "none" },
      paint: {
        "line-color": [
          "case",
          ["==", ["downcase", ["coalesce", ["get", "saferStatus"], ""]], "failing"],
          "#fb7185",
          "#fbbf24",
        ],
        "line-width": 1.8,
        "line-opacity": 0.92,
      },
    });

    map.addSource("ssws-mvt", {
      type: "vector",
      tiles: [vectorTileTemplate("ssws")],
      minzoom: 5,
      maxzoom: 15,
    });
    map.addLayer({
      id: "ssws-dot",
      type: "circle",
      source: "ssws-mvt",
      "source-layer": "ssws",
      layout: { visibility: "none" },
      paint: {
        "circle-radius": ["interpolate", ["linear"], ["zoom"], 6, 3.2, 11, 5.5, 14, 7],
        "circle-color": "#14b8a6",
        "circle-stroke-color": "#042f2e",
        "circle-stroke-width": 1.6,
        "circle-opacity": 0.92,
      },
    });

    map.addSource("triage-candidates-mvt", {
      type: "vector",
      tiles: [vectorTileTemplate("triage_candidates")],
      minzoom: 5,
      maxzoom: 15,
    });
    map.addLayer({
      id: "triage-candidates-fill",
      type: "fill",
      source: "triage-candidates-mvt",
      "source-layer": "triage_candidates",
      layout: { visibility: "none" },
      paint: {
        "fill-color": [
          "match",
          ["get", "priorityTier"],
          "High",
          "#ef4444",
          "Medium",
          "#f59e0b",
          "#38bdf8",
        ],
        "fill-opacity": 0.32,
      },
    });
    map.addLayer({
      id: "triage-candidates-outline",
      type: "line",
      source: "triage-candidates-mvt",
      "source-layer": "triage_candidates",
      layout: { visibility: "none" },
      paint: {
        "line-color": [
          "match",
          ["get", "priorityTier"],
          "High",
          "#fca5a5",
          "Medium",
          "#fcd34d",
          "#7dd3fc",
        ],
        "line-width": 1.8,
        "line-opacity": 0.92,
      },
    });

    map.addSource("triage-candidate-points-mvt", {
      type: "vector",
      tiles: [vectorTileTemplate("triage_candidate_points")],
      minzoom: 5,
      maxzoom: 15,
    });
    map.addLayer({
      id: "triage-candidates-pin",
      type: "circle",
      source: "triage-candidate-points-mvt",
      "source-layer": "triage_candidate_points",
      layout: { visibility: "none" },
      paint: {
        "circle-radius": [
          "interpolate",
          ["linear"],
          ["zoom"],
          5.5,
          ["case", ["==", ["get", "priorityTier"], "High"], 4.8, 3.4],
          10,
          ["case", ["==", ["get", "priorityTier"], "High"], 7.5, 5.5],
          14,
          ["case", ["==", ["get", "priorityTier"], "High"], 9.5, 7.2],
        ],
        "circle-color": [
          "match",
          ["get", "priorityTier"],
          "High",
          "#ef4444",
          "Medium",
          "#f59e0b",
          "#38bdf8",
        ],
        "circle-stroke-color": [
          "case",
          ["==", ["get", "triageBucket"], "SABL Boundary Gap Check"],
          "#fde68a",
          "#090d16",
        ],
        "circle-stroke-width": [
          "case",
          ["==", ["get", "triageBucket"], "SABL Boundary Gap Check"],
          2.2,
          1.8,
        ],
        "circle-opacity": 0.94,
      },
    });
    map.addLayer({
      id: "triage-candidates-selected",
      type: "circle",
      source: "triage-candidate-points-mvt",
      "source-layer": "triage_candidate_points",
      filter: ["==", ["get", "candidateId"], ""],
      layout: { visibility: "none" },
      paint: {
        "circle-radius": 13,
        "circle-color": "rgba(255, 255, 255, 0.14)",
        "circle-stroke-color": "#ffffff",
        "circle-stroke-width": 2.8,
      },
    });

    // Dedicated glowing polygon highlight for the actively selected site's area in question
    map.addSource("selected-candidate-geom", {
      type: "geojson",
      data: EMPTY_FC as unknown as GeoJSON.GeoJSON,
    });
    map.addLayer({
      id: "selected-candidate-fill",
      type: "fill",
      source: "selected-candidate-geom",
      paint: {
        "fill-color": "#f43f5e",
        "fill-opacity": 0.28,
      },
    });
    map.addLayer({
      id: "selected-candidate-glow",
      type: "line",
      source: "selected-candidate-geom",
      paint: {
        "line-color": "#fb7185",
        "line-width": 8,
        "line-blur": 4,
        "line-opacity": 0.65,
      },
    });
    map.addLayer({
      id: "selected-candidate-outline",
      type: "line",
      source: "selected-candidate-geom",
      paint: {
        "line-color": "#ffffff",
        "line-width": 2.5,
        "line-opacity": 0.98,
      },
    });
  };

  // Register interactive handlers ONCE per MapLibre instance (survives all basemap switches cleanly)
  const bindMapInteractions = (map: maplibregl.Map) => {
    const queryLayers = (point: maplibregl.PointLike, ids: string[]) => {
      const existing = ids.filter((id) => Boolean(map.getLayer(id)));
      if (existing.length === 0) return [];
      return map.queryRenderedFeatures(point, { layers: existing });
    };

    // Hover popup for markers & aqueducts
    const hoverPopup = new maplibregl.Popup({
      closeButton: false,
      closeOnClick: false,
      offset: 12,
    });

    map.on("mouseenter", "water-features-dot", (e) => {
      map.getCanvas().style.cursor = "pointer";
      const feat = e.features?.[0];
      if (!feat) return;
      const p = feat.properties ?? {};
      const coords = (feat.geometry as GeoJSON.Point).coordinates as [number, number];
      const ftype = String(p.featureType ?? "").replace(/_/g, " ");
      const color = safeCssColor(featureTypeColor(String(p.featureType ?? "")));
      hoverPopup
        .setLngLat(coords)
        .setHTML(
          `<div class="flex items-center gap-1.5">
             <span style="background:${color}" class="inline-block h-2 w-2 rounded-full"></span>
             <span class="text-[10px] font-semibold uppercase tracking-wider text-slate-300">${escapeHtml(ftype)}</span>
           </div>
           <div class="mt-0.5 text-xs font-semibold text-white">${escapeHtml(p.name)}</div>
           ${p.watershed ? `<div class="text-[10px] text-slate-400">${escapeHtml(p.watershed)}</div>` : ""}`,
        )
        .addTo(map);
    });
    map.on("mouseleave", "water-features-dot", () => {
      map.getCanvas().style.cursor = "";
      hoverPopup.remove();
    });

    for (const aqLayer of ["aqueducts-core", "aqueducts-approx"]) {
      map.on("mouseenter", aqLayer, (e) => {
        map.getCanvas().style.cursor = "pointer";
        const feat = e.features?.[0];
        if (!feat) return;
        const p = feat.properties ?? {};
        const acc = String(p.accuracy ?? "") === "surveyed" ? "Surveyed GIS Path" : "Underground / Approximate";
        hoverPopup
          .setLngLat(e.lngLat)
          .setHTML(
            `<div class="text-[10px] font-semibold uppercase tracking-wider text-sky-400">${escapeHtml(acc)}</div>
             <div class="mt-0.5 text-xs font-semibold text-white">${escapeHtml(p.name)}</div>
             <div class="text-[10px] text-slate-400">${escapeHtml(p.operator)}${p.lengthMiles ? ` · ${escapeHtml(p.lengthMiles)} mi` : ""}</div>`,
          )
          .addTo(map);
      });
      map.on("mouseleave", aqLayer, () => {
        map.getCanvas().style.cursor = "";
        hoverPopup.remove();
      });
    }

    for (const envLayer of ["env-sites-federal-pfas", "env-sites-parcels", "env-sites-poly-fill"]) {
      map.on("mouseenter", envLayer, (e) => {
        map.getCanvas().style.cursor = "pointer";
        const feat = e.features?.[0];
        if (!feat) return;
        const p = feat.properties ?? {};
        const badgeColor = p.isActive ? "#fb7185" : "#94a3b8";
        hoverPopup
          .setLngLat(e.lngLat)
          .setHTML(
            `<div class="flex items-center gap-1.5">
               <span style="background:${badgeColor}" class="inline-block h-2 w-2 rounded-full"></span>
               <span class="text-[10px] font-semibold uppercase tracking-wider text-rose-300">${escapeHtml(p.agency ?? "EPA / Military Site")}</span>
             </div>
             <div class="mt-0.5 text-xs font-semibold text-white">${escapeHtml(p.name)}</div>
             <div class="text-[10px] text-slate-400">${escapeHtml(p.status)}${p.affectedMedia ? ` · ${escapeHtml(p.affectedMedia)}` : ""}</div>`,
          )
          .addTo(map);
      });
      map.on("mouseleave", envLayer, () => {
        map.getCanvas().style.cursor = "";
        hoverPopup.remove();
      });
    }

    map.on("mouseenter", "pfas-points-dot", (e) => {
      map.getCanvas().style.cursor = "pointer";
      const feat = e.features?.[0];
      if (!feat) return;
      const p = feat.properties ?? {};
      const maxVal = p.maxResultNgL ? ` · Max ${escapeHtml(p.maxResultNgL)} ng/L` : "";
      hoverPopup
        .setLngLat(e.lngLat)
        .setHTML(
          `<div class="text-[10px] font-semibold uppercase tracking-wider text-fuchsia-300">${p.source === "epa_ucmr" ? "EPA UCMR PFAS Detection" : "SWRCB GAMA PFAS Well"}</div>
           <div class="mt-0.5 text-xs font-semibold text-white">${escapeHtml(p.name)}</div>
           <div class="text-[10px] text-slate-400">${escapeHtml(p.contaminants)}${maxVal}</div>`,
        )
        .addTo(map);
    });
    map.on("mouseleave", "pfas-points-dot", () => {
      map.getCanvas().style.cursor = "";
      hoverPopup.remove();
    });

    for (const mLayer of ["water-mains-feeder", "water-mains-local"]) {
      map.on("mouseenter", mLayer, (e) => {
        map.getCanvas().style.cursor = "pointer";
        const feat = e.features?.[0];
        if (!feat) return;
        const p = feat.properties ?? {};
        const diam = Number(p.diameterInches ?? 0);
        const badge = p.isFeeder ? "Feeder Water Main" : "Street Water Main";
        hoverPopup
          .setLngLat(e.lngLat)
          .setHTML(
            `<div class="text-[10px] font-semibold uppercase tracking-wider text-cyan-300">${badge}${diam ? ` · ${escapeHtml(diam)}"` : ""}</div>
             <div class="mt-0.5 text-xs font-semibold text-white">${escapeHtml(p.streetName)}</div>
             <div class="text-[10px] text-slate-400">${p.fromStreet && p.toStreet ? `${escapeHtml(p.fromStreet)} – ${escapeHtml(p.toStreet)}` : escapeHtml(p.fromStreet || p.material || "Public Water Main GIS")}</div>`,
          )
          .addTo(map);
      });
      map.on("mouseleave", mLayer, () => {
        map.getCanvas().style.cursor = "";
        hoverPopup.remove();
      });
    }

    // Hover tooltips for Potential Violations layers (candidates, SAFER Failing/At-Risk, SSWS)
    for (const cLayer of ["triage-candidates-pin", "triage-candidates-fill"]) {
      map.on("mouseenter", cLayer, (e) => {
        map.getCanvas().style.cursor = "pointer";
        const feat = e.features?.[0];
        if (!feat) return;
        const p = feat.properties ?? {};
        const tier = String(p.priorityTier ?? "Low");
        const color = tier === "High" ? "#f87171" : tier === "Medium" ? "#fbbf24" : "#38bdf8";
        hoverPopup
          .setLngLat(e.lngLat)
          .setHTML(
            `<div class="flex items-center gap-1.5">
               <span style="background:${color}" class="inline-block h-2 w-2 rounded-full"></span>
               <span class="text-[10px] font-semibold uppercase tracking-wider text-slate-300">${escapeHtml(tier)} Priority · Score ${escapeHtml(p.compositeScore)}</span>
             </div>
             <div class="mt-0.5 text-xs font-semibold text-white">${escapeHtml(p.name ?? p.candidateId)}</div>
             <div class="text-[10px] text-slate-400">${escapeHtml(p.triageBucket)} · ${escapeHtml(p.county)}</div>`,
          )
          .addTo(map);
      });
      map.on("mouseleave", cLayer, () => {
        map.getCanvas().style.cursor = "";
        hoverPopup.remove();
      });
    }

    map.on("mouseenter", "ssws-dot", (e) => {
      map.getCanvas().style.cursor = "pointer";
      const feat = e.features?.[0];
      if (!feat) return;
      const p = feat.properties ?? {};
      hoverPopup
        .setLngLat(e.lngLat)
        .setHTML(
          `<div class="text-[10px] font-semibold uppercase tracking-wider text-teal-300">State Small Water System (SSWS)</div>
           <div class="mt-0.5 text-xs font-semibold text-white">${escapeHtml(p.name)}</div>
           <div class="text-[10px] text-slate-400">${escapeHtml(p.county)}${p.connections ? ` · ${escapeHtml(p.connections)} conn` : ""}${p.combinedRisk ? ` · Risk: ${escapeHtml(p.combinedRisk)}` : ""}</div>`,
        )
        .addTo(map);
    });
    map.on("mouseleave", "ssws-dot", () => {
      map.getCanvas().style.cursor = "";
      hoverPopup.remove();
    });

    map.on("mouseenter", "safer-risk-fill", (e) => {
      map.getCanvas().style.cursor = "pointer";
      const feat = e.features?.[0];
      if (!feat) return;
      const p = feat.properties ?? {};
      const statusText = String(p.saferStatus ?? "At-Risk");
      const badgeColor = statusText.toLowerCase() === "failing" ? "#fb7185" : "#fbbf24";
      hoverPopup
        .setLngLat(e.lngLat)
        .setHTML(
          `<div class="flex items-center gap-1.5">
             <span style="background:${badgeColor}" class="inline-block h-2 w-2 rounded-full"></span>
             <span class="text-[10px] font-semibold uppercase tracking-wider text-rose-200">SAFER ${escapeHtml(statusText)}</span>
           </div>
           <div class="mt-0.5 text-xs font-semibold text-white">${escapeHtml(p.name)}</div>
           <div class="text-[10px] text-slate-400">${escapeHtml(p.pwsid)} · ${escapeHtml(p.county)}${p.population ? ` · Pop ${escapeHtml(Number(p.population).toLocaleString())}` : ""}</div>`,
        )
        .addTo(map);
    });
    map.on("mouseleave", "safer-risk-fill", () => {
      map.getCanvas().style.cursor = "";
      hoverPopup.remove();
    });

    // Water mains & groundwater basins are now served natively via PostGIS ST_AsMVT vector tiles.
    refreshMainsRef.current = null;

    // Click handlers (priority: violations candidates -> water-feature -> env-points -> pfas -> aqueduct -> water-main -> env-poly -> boundary)
    map.on("click", (e) => {
      if (dataRef.current.appSection === "violations") {
        const candFeatures = queryLayers(e.point, [
          "triage-candidates-pin",
          "triage-candidates-fill",
        ]);
        if (candFeatures.length > 0) {
          const cid = String(candFeatures[0].properties?.candidateId ?? "");
          if (cid) {
            callbacksRef.current.onSelectCandidateId?.(cid);
            return;
          }
        }
        const saferFeatures = queryLayers(e.point, ["safer-risk-fill"]);
        if (saferFeatures.length > 0) {
          const pwsid = String(saferFeatures[0].properties?.pwsid ?? "");
          if (pwsid) {
            callbacksRef.current.onSelectPWSID(pwsid);
            return;
          }
        }
        return;
      }

      const pointFeatures = queryLayers(e.point, ["water-features-dot", "water-features-halo"]);
      if (pointFeatures.length > 0) {
        const p = pointFeatures[0].properties ?? {};
        callbacksRef.current.onSelectItem({
          kind: "water_feature",
          slug: String(p.slug ?? ""),
          name: String(p.name ?? ""),
          featureType: String(p.featureType ?? ""),
          county: String(p.county ?? ""),
          watershed: String(p.watershed ?? ""),
          capacityAf: Number(p.capacityAf ?? 0),
          capacityMgd: Number(p.capacityMgd ?? 0),
          elevationFt: Number(p.elevationFt ?? 0),
          liveStorageAf: p.liveStorageAf !== undefined ? Number(p.liveStorageAf) : undefined,
          livePctCapacity: p.livePctCapacity !== undefined ? Number(p.livePctCapacity) : undefined,
          liveObsDate: p.liveObsDate ? String(p.liveObsDate) : undefined,
          cdecStationId: p.cdecStationId ? String(p.cdecStationId) : undefined,
          topScreenFt: p.topScreenFt !== undefined ? Number(p.topScreenFt) : undefined,
          bottomScreenFt: p.bottomScreenFt !== undefined ? Number(p.bottomScreenFt) : undefined,
          wellDepthFt: p.wellDepthFt !== undefined ? Number(p.wellDepthFt) : undefined,
          agency: p.agency ? String(p.agency) : undefined,
          lat: Number(p.lat ?? 0),
          lon: Number(p.lon ?? 0),
          description: String(p.description ?? ""),
          sourceUrl: String(p.sourceUrl ?? ""),
          sdwisFacilities: parseArrayProp(p.sdwisFacilities),
          treatments: parseArrayProp(p.treatments),
          systemPwsids: parseArrayProp(p.systemPwsids),
        });
        return;
      }

      const envPtFeatures = queryLayers(e.point, ["env-sites-federal-pfas", "env-sites-parcels"]);
      if (envPtFeatures.length > 0) {
        const p = envPtFeatures[0].properties ?? {};
        callbacksRef.current.onSelectItem({
          kind: "environmental_site",
          slug: String(p.siteKey ?? ""),
          name: String(p.name ?? ""),
          agency: String(p.agency ?? ""),
          county: String(p.county ?? ""),
          status: String(p.status ?? ""),
          isActive: Boolean(p.isActive),
          externalId: String(p.externalId ?? ""),
          category: String(p.category ?? ""),
          affectedMedia: String(p.affectedMedia ?? ""),
          contaminants: String(p.contaminants ?? ""),
          pfasPresence: String(p.pfasPresence ?? ""),
          pfoaMaxPpt: p.pfoaMaxPpt ? Number(p.pfoaMaxPpt) : undefined,
          pfosMaxPpt: p.pfosMaxPpt ? Number(p.pfosMaxPpt) : undefined,
          lat: Number(p.lat ?? 0),
          lon: Number(p.lon ?? 0),
          description: String(p.description ?? ""),
          sourceUrl: String(p.reportUrl ?? ""),
        });
        return;
      }

      const pfasFeatures = queryLayers(e.point, ["pfas-points-dot"]);
      if (pfasFeatures.length > 0) {
        const p = pfasFeatures[0].properties ?? {};
        callbacksRef.current.onSelectItem({
          kind: "pfas_point",
          slug: String(p.siteKey ?? ""),
          name: String(p.name ?? "PFAS Monitoring Point"),
          agency: p.source === "epa_ucmr" ? "U.S. EPA UCMR 5 Drinking Water Testing" : "CA SWRCB GAMA Groundwater Program",
          contaminants: String(p.contaminants ?? ""),
          maxResultNgL: p.maxResultNgL !== undefined ? Number(p.maxResultNgL) : undefined,
          aboveHbsl: Boolean(p.aboveHbsl),
          samplePoint: String(p.samplePoint ?? ""),
          waterType: String(p.waterType ?? ""),
          latestDate: String(p.latestDate ?? ""),
          lat: Number(p.lat ?? 0),
          lon: Number(p.lon ?? 0),
          description: p.source === "epa_ucmr"
            ? `EPA Unregulated Contaminant Monitoring Rule (${p.ucmrCycle ?? "UCMR 5"}) confirmed PFAS detection at or above Minimum Reporting Level.`
            : "Groundwater well included in California SWRCB GAMA 2023 PFAS data release.",
          sourceUrl: p.source === "epa_ucmr"
            ? "https://echo.epa.gov/trends/pfas-tools"
            : "https://www.waterboards.ca.gov/gama/",
        });
        return;
      }

      const aqFeatures = queryLayers(e.point, ["aqueducts-core", "aqueducts-glow", "aqueducts-approx"]);
      if (aqFeatures.length > 0) {
        const p = aqFeatures[0].properties ?? {};
        callbacksRef.current.onSelectItem({
          kind: "aqueduct",
          slug: String(p.slug ?? ""),
          name: String(p.name ?? ""),
          operator: String(p.operator ?? ""),
          lengthMiles: Number(p.lengthMiles ?? 0),
          sourceName: String(p.sourceName ?? ""),
          destinationName: String(p.destinationName ?? ""),
          description: String(p.description ?? ""),
          dataSource: String(p.dataSource ?? ""),
          accuracy: String(p.accuracy ?? "approximate"),
          systemPwsids: parseArrayProp(p.systemPwsids),
        });
        return;
      }

      const mainFeatures = queryLayers(e.point, ["water-mains-feeder", "water-mains-local"]);
      if (mainFeatures.length > 0) {
        const p = mainFeatures[0].properties ?? {};
        const between =
          p.fromStreet && p.toStreet
            ? ` (${p.fromStreet} to ${p.toStreet})`
            : p.fromStreet
              ? ` · ${p.fromStreet}`
              : "";
        callbacksRef.current.onSelectItem({
          kind: "water_main",
          slug: String(p.cnn ?? ""),
          name: `${p.streetName ?? "Water Main"}${between}`,
          diameterInches: Number(p.diameterInches ?? 0),
          material: String(p.material ?? ""),
          isFeeder: Boolean(p.isFeeder),
          latestPermit: String(p.latestPermit ?? ""),
          latestDate: String(p.latestDate ?? ""),
          permitCount: Number(p.permitCount ?? 1),
          description: String(p.purpose ?? "Potable water main verified via public agency GIS or excavation permit."),
          dataSource: String(p.dataSource ?? "Public Utility GIS / Permit Record"),
          accuracy: "permit",
        });
        return;
      }

      const envPolyFeatures = queryLayers(e.point, ["env-sites-poly-fill"]);
      if (envPolyFeatures.length > 0) {
        const p = envPolyFeatures[0].properties ?? {};
        callbacksRef.current.onSelectItem({
          kind: "environmental_site",
          slug: String(p.siteKey ?? ""),
          name: String(p.name ?? ""),
          agency: String(p.agency ?? ""),
          county: String(p.county ?? ""),
          status: String(p.status ?? ""),
          isActive: Boolean(p.isActive),
          externalId: String(p.externalId ?? ""),
          category: String(p.category ?? ""),
          affectedMedia: String(p.affectedMedia ?? ""),
          contaminants: String(p.contaminants ?? ""),
          pfasPresence: String(p.pfasPresence ?? ""),
          pfoaMaxPpt: p.pfoaMaxPpt ? Number(p.pfoaMaxPpt) : undefined,
          pfosMaxPpt: p.pfosMaxPpt ? Number(p.pfosMaxPpt) : undefined,
          lat: Number(p.lat ?? 0),
          lon: Number(p.lon ?? 0),
          description: String(p.description ?? ""),
          sourceUrl: String(p.reportUrl ?? ""),
        });
        return;
      }

      // Clicking a service area boundary in overview mode looks up that exact point!
      const bFeatures = queryLayers(e.point, ["service-boundaries-fill"]);
      if (bFeatures.length > 0 && !dataRef.current.lookup) {
        callbacksRef.current.onMapClickLookup(e.lngLat.lat, e.lngLat.lng);
        return;
      }

      // Otherwise clicking anywhere on the map lets you drop a pin & inspect that address's water!
      callbacksRef.current.onSelectItem(null);
    });

    // Double-click / context menu (right-click) anywhere looks up water at that coordinate
    map.on("contextmenu", (e) => {
      e.preventDefault();
      callbacksRef.current.onMapClickLookup(e.lngLat.lat, e.lngLat.lng);
    });

    // Animated water-flow dash along aqueducts
    const dashArraySequence = [
      [0, 4, 3],
      [0.5, 4, 2.5],
      [1, 4, 2],
      [1.5, 4, 1.5],
      [2, 4, 1],
      [2.5, 4, 0.5],
      [3, 4, 0],
      [0, 0.5, 3, 3.5],
      [0, 1, 3, 3],
      [0, 1.5, 3, 2.5],
      [0, 2, 3, 2],
      [0, 2.5, 3, 1.5],
      [0, 3, 3, 1],
      [0, 3.5, 3, 0.5],
    ];
    // On mobile/touch devices, skip continuous WebGL dash-array repaints so iOS WebKit
    // never drops or delays single taps on overlaid sheets, inputs, or collapsible buttons.
    const isCoarsePointer =
      window.innerWidth < 1024 ||
      (typeof window.matchMedia === "function" && window.matchMedia("(pointer: coarse)").matches);
    if (!isCoarsePointer) {
      let step = 0;
      let lastTs = 0;
      const animate = (ts: number) => {
        if (ts - lastTs > 85 && map.getLayer("aqueducts-flow")) {
          lastTs = ts;
          step = (step + 1) % dashArraySequence.length;
          try {
            map.setPaintProperty("aqueducts-flow", "line-dasharray", dashArraySequence[step]);
          } catch {
            // style reloading
          }
        }
        animFrameRef.current = requestAnimationFrame(animate);
      };
      if (animFrameRef.current) cancelAnimationFrame(animFrameRef.current);
      animFrameRef.current = requestAnimationFrame(animate);
    }
  };

  // Initialize MapLibre once (centered on full Northern & Central CA SWRCB overview by default)
  useEffect(() => {
    if (!containerRef.current || mapRef.current) return;
    const isDesktop = window.innerWidth >= 1024;
    const map = new maplibregl.Map({
      container: containerRef.current,
      style: buildBasemapStyle(basemap),
      center: isDesktop ? [-120.75, 37.85] : [-120.95, 37.85],
      zoom: isDesktop ? 5.9 : 5.4,
      minZoom: 5,
      maxZoom: 19,
      attributionControl: { compact: true },
    });
    map.addControl(new maplibregl.NavigationControl({ showCompass: false }), "top-right");

    const ensureCustomLayersReady = () => {
      styleLoadedRef.current = true;
      installVectorLayers(map);
      syncDataToMap();
      refreshMainsRef.current?.();
    };

    bindMapInteractions(map);
    map.on("style.load", ensureCustomLayersReady);
    map.on("idle", () => {
      if (!map.getSource("service-boundaries")) {
        ensureCustomLayersReady();
      }
    });

    mapRef.current = map;
    return () => {
      if (animFrameRef.current) cancelAnimationFrame(animFrameRef.current);
      if (addressMarkerRef.current) addressMarkerRef.current.remove();
      if (userMarkerRef.current) userMarkerRef.current.remove();
      refreshMainsRef.current = null;
      map.remove();
      mapRef.current = null;
      styleLoadedRef.current = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Switch basemap cleanly (diff: false guarantees style.load fires reliably across all vector/raster styles)
  const prevBasemapRef = useRef<BasemapId>(basemap);
  useEffect(() => {
    const map = mapRef.current;
    if (!map || prevBasemapRef.current === basemap) return;
    prevBasemapRef.current = basemap;
    styleLoadedRef.current = false;
    map.setStyle(buildBasemapStyle(basemap), { diff: false });
  }, [basemap]);

  // Sync GeoJSON data & visibility whenever overview / lookup / layers / triage state change
  useEffect(() => {
    syncDataToMap();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [
    appSection,
    overview,
    lookup,
    layers,
    triageLayers,
    triageRegion,
    triageCounty,
    includeBoundaryGaps,
    selectedCandidateId,
    selectedCandidateGeometry,
    userLocation,
  ]);

  // Auto fit bounds when a new lookup arrives or fitBounds button is pressed
  useEffect(() => {
    const map = mapRef.current;
    if (!map || !lookup?.bounds) return;
    const [minLon, minLat, maxLon, maxLat] = lookup.bounds;
    const isDesktop = window.innerWidth >= 1024;
    map.fitBounds(
      [
        [minLon, minLat],
        [maxLon, maxLat],
      ],
      {
        padding: isDesktop
          ? { top: 70, bottom: 70, left: 450, right: 60 }
          : { top: 72, bottom: Math.round(window.innerHeight * 0.42), left: 28, right: 28 },
        maxZoom: 12.5,
        duration: 1000,
      },
    );
  }, [lookup, fitBoundsSeq]);

  // Fly back to full Northern & Central CA overview when user resets
  useEffect(() => {
    const map = mapRef.current;
    if (!map || resetViewSeq === 0) return;
    const isDesktop = window.innerWidth >= 1024;
    map.flyTo({
      center: isDesktop ? [-120.75, 37.85] : [-120.95, 37.85],
      zoom: isDesktop ? 5.9 : 5.4,
      padding: { top: 0, bottom: 0, left: 0, right: 0 },
      duration: 900,
    });
  }, [resetViewSeq]);

  // Fly to a specific feature or address when clicked in the sidebar
  useEffect(() => {
    const map = mapRef.current;
    if (!map || !flyToTarget) return;
    const isDesktop = window.innerWidth >= 1024;
    map.flyTo({
      center: [flyToTarget.lon, flyToTarget.lat],
      zoom: flyToTarget.zoom ?? 12.2,
      padding: isDesktop
        ? { left: 420, top: 40, right: 40, bottom: 40 }
        : { left: 20, top: 70, right: 20, bottom: Math.round(window.innerHeight * 0.36) },
      duration: 950,
    });
  }, [flyToTarget]);

  return <div ref={containerRef} className="h-full w-full" />;
};
