import React, { useCallback, useEffect, useState } from "react";
import {
  AlertCircle,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ChevronUp,
  Compass,
  Database,
  Droplets,
  Home,
  KeyRound,
  Loader2,
  LocateFixed,
  LogOut,
  RefreshCw,
  ShieldAlert,
} from "lucide-react";
import {
  fetchAuthStatus,
  fetchOverview,
  fetchStatus,
  fetchTriageCandidateDetail,
  fetchTriageOverview,
  logoutAccessSession,
  lookupAddress,
  lookupCoords,
  lookupPWSID,
} from "./api/water";
import { AccessAdminModal } from "./components/AccessAdminModal";
import { AccessGate } from "./components/AccessGate";
import { FeatureDetailCard } from "./components/FeatureDetailCard";
import { HighLevelFlowCard } from "./components/HighLevelFlowCard";
import { LayerControls } from "./components/LayerControls";
import { PotentialViolationsPanel } from "./components/PotentialViolationsPanel";
import { SearchBar } from "./components/SearchBar";
import { SupplyChainPanel } from "./components/SupplyChainPanel";
import { WaterMap } from "./components/WaterMap";
import type {
  AppSection,
  AuthStatusResponse,
  BasemapId,
  LayerVisibility,
  LookupResponse,
  OverviewResponse,
  RegionSummary,
  ScreeningCandidate,
  SelectedMapItem,
  StatusResponse,
  TriageLayerVisibility,
  TriageOverviewResponse,
} from "./types/water";

function isInCoveredRegion(lat: number, lon: number): boolean {
  return lat >= 34.35 && lat <= 42.02 && lon >= -123.7 && lon <= -117.6;
}

export const App: React.FC = () => {
  const [auth, setAuth] = useState<AuthStatusResponse | null>(null);
  const [adminModalOpen, setAdminModalOpen] = useState(false);

  const [queryText, setQueryText] = useState("");
  const [loading, setLoading] = useState(false);
  const [locating, setLocating] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [status, setStatus] = useState<StatusResponse | null>(null);
  const [overview, setOverview] = useState<OverviewResponse | null>(null);
  const [lookup, setLookup] = useState<LookupResponse | null>(null);
  const [selectedItem, setSelectedItem] = useState<SelectedMapItem | null>(null);
  const [userLocation, setUserLocation] = useState<{ lat: number; lon: number } | null>(null);
  const [activeRegion, setActiveRegion] = useState<string>("ALL");

  // Top-level section ("sources" vs "violations")
  const [appSection, setAppSection] = useState<AppSection>(() => {
    const params = new URLSearchParams(window.location.search);
    return params.get("view") === "violations" ? "violations" : "sources";
  });
  const [triageData, setTriageData] = useState<TriageOverviewResponse | null>(null);
  const [triageLoading, setTriageLoading] = useState(false);
  const [triageError, setTriageError] = useState<string | null>(null);
  const [triageRegion, setTriageRegion] = useState<string>("ALL");
  const [triageCounty, setTriageCounty] = useState<string>("ALL");
  const [includeBoundaryGaps, setIncludeBoundaryGaps] = useState(false);
  const [selectedCandidateId, setSelectedCandidateId] = useState<string | null>(null);
  const [selectedCandidateDetail, setSelectedCandidateDetail] = useState<ScreeningCandidate | null>(null);
  const [candidateDetailLoading, setCandidateDetailLoading] = useState(false);
  const [triageLayers, setTriageLayers] = useState<TriageLayerVisibility>({
    candidates: true,
    registeredBoundaries: false,
    plssRisk: false,
    saferRisk: false,
    ssws: false,
  });
  const [mobileViolationsOpen, setMobileViolationsOpen] = useState(true);

  // Desktop sidebar state
  const [sidebarOpen, setSidebarOpen] = useState(true);
  // Mobile bottom sheet state: "search" (initial or changing address), "summary" (compact high-level flow), "detail" (expanded)
  const [mobileSheet, setMobileSheet] = useState<"search" | "summary" | "detail">("search");

  const [basemap, setBasemap] = useState<BasemapId>("dark");
  const [layers, setLayers] = useState<LayerVisibility>({
    serviceBoundaries: true,
    groundwaterBasins: false,
    aqueducts: true,
    waterMains: true,
    backgroundCanals: true,
    reservoirs: true,
    treatmentPlants: true,
    intakesAndCreeks: true,
    intertiesAndGroundwater: true,
    environmentalSites: true,
    pfasLayer: true,
  });
  const [flyToTarget, setFlyToTarget] = useState<{
    lat: number;
    lon: number;
    zoom?: number;
    seq: number;
  } | null>(null);
  const [fitBoundsSeq, setFitBoundsSeq] = useState(0);
  const [resetViewSeq, setResetViewSeq] = useState(0);

  const loadInitialData = useCallback(async () => {
    try {
      const [st, ov] = await Promise.all([fetchStatus(), fetchOverview()]);
      setStatus(st);
      setOverview(ov);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to connect to Water Sources API");
    }
  }, []);

  useEffect(() => {
    fetchAuthStatus()
      .then((res) => setAuth(res))
      .catch(() =>
        setAuth({
          gated: false,
          authenticated: true,
          publicMode: false,
          adminAllowed: false,
        }),
      );
  }, []);

  const canLoadData = Boolean(auth && (!auth.gated || auth.authenticated));

  useEffect(() => {
    if (!canLoadData) return;
    loadInitialData();
  }, [canLoadData, loadInitialData]);

  useEffect(() => {
    if (!status?.ingestRunning) return;
    const id = window.setInterval(async () => {
      try {
        const st = await fetchStatus();
        setStatus(st);
        if (!st.ingestRunning) {
          const ov = await fetchOverview();
          setOverview(ov);
        }
      } catch {
        // ignore transient poll errors
      }
    }, 4000);
    return () => window.clearInterval(id);
  }, [status?.ingestRunning]);

  const handleFlyTo = useCallback((lat: number, lon: number, zoom?: number) => {
    setFlyToTarget({ lat, lon, zoom, seq: Date.now() });
    // On mobile, collapse expanded detail sheet so the user sees the map fly to the feature
    setMobileSheet((prev) => (prev === "detail" ? "summary" : prev));
    if (window.innerWidth < 1024) {
      setMobileViolationsOpen(false);
    }
  }, []);

  const handleSwitchSection = useCallback((section: AppSection) => {
    setAppSection(section);
    setSelectedItem(null);
    const url = new URL(window.location.href);
    if (section === "violations") {
      url.searchParams.set("view", "violations");
      setMobileViolationsOpen(true);
    } else {
      url.searchParams.delete("view");
    }
    window.history.replaceState({}, "", url.toString());
  }, []);

  // Load Potential Violations / Regulatory Triage overview whenever Violations section or filters change
  useEffect(() => {
    if (!canLoadData || appSection !== "violations") return;
    let cancelled = false;
    setTriageLoading(true);
    setTriageError(null);
    fetchTriageOverview(triageRegion, triageCounty)
      .then((res) => {
        if (!cancelled) setTriageData(res);
      })
      .catch((err) => {
        if (!cancelled) {
          setTriageError(
            err instanceof Error ? err.message : "Failed to load Potential Violations screening data",
          );
        }
      })
      .finally(() => {
        if (!cancelled) setTriageLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [canLoadData, appSection, triageRegion, triageCounty]);

  // Hydrate full candidate detail (polygon geometry + reasons + NAIP CV) in one place
  // so toggling the mobile sheet open/closed never re-triggers a fly-to collapse loop.
  useEffect(() => {
    if (!canLoadData || !selectedCandidateId) {
      setSelectedCandidateDetail(null);
      setCandidateDetailLoading(false);
      return;
    }
    let cancelled = false;
    setCandidateDetailLoading(true);
    fetchTriageCandidateDetail(selectedCandidateId)
      .then((detail) => {
        if (cancelled) return;
        setSelectedCandidateDetail(detail);
        if (detail.lat && detail.lon) {
          const z = detail.sourceTrack === "Census Residential Cluster" ? 14.6 : 15.6;
          setFlyToTarget({ lat: detail.lat, lon: detail.lon, zoom: z, seq: Date.now() });
        }
      })
      .catch(() => {
        // fall back to summary item in PotentialViolationsPanel
      })
      .finally(() => {
        if (!cancelled) setCandidateDetailLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [canLoadData, selectedCandidateId]);

  const handleToggleTriageLayer = useCallback((key: keyof TriageLayerVisibility) => {
    setTriageLayers((prev) => ({ ...prev, [key]: !prev[key] }));
  }, []);

  const runSearchAddress = useCallback(async (address: string, magicKey?: string) => {
    setLoading(true);
    setError(null);
    setSelectedItem(null);
    try {
      const res = await lookupAddress(address, magicKey);
      setLookup(res);
      setSidebarOpen(true);
      setMobileSheet("summary");
      const url = new URL(window.location.href);
      url.searchParams.set("address", address);
      url.searchParams.delete("pwsid");
      window.history.replaceState({}, "", url.toString());
    } catch (err) {
      setError(err instanceof Error ? err.message : "Lookup failed");
    } finally {
      setLoading(false);
    }
  }, []);

  const runSearchCoords = useCallback(async (lat: number, lon: number, label?: string) => {
    setLoading(true);
    setError(null);
    setSelectedItem(null);
    try {
      const res = await lookupCoords(lat, lon, label);
      setLookup(res);
      setQueryText(res.query.matchedAddress);
      setSidebarOpen(true);
      setMobileSheet("summary");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Location lookup failed");
    } finally {
      setLoading(false);
    }
  }, []);

  const runSearchPWSID = useCallback(async (pwsid: string) => {
    setAppSection("sources");
    setLoading(true);
    setError(null);
    setSelectedItem(null);
    try {
      const res = await lookupPWSID(pwsid);
      setLookup(res);
      setSidebarOpen(true);
      setMobileSheet("summary");
      const url = new URL(window.location.href);
      url.searchParams.set("pwsid", pwsid);
      url.searchParams.delete("address");
      url.searchParams.delete("view");
      window.history.replaceState({}, "", url.toString());
    } catch (err) {
      setError(err instanceof Error ? err.message : "System lookup failed");
    } finally {
      setLoading(false);
    }
  }, []);

  const requestUserLocation = useCallback(
    (interactive: boolean) => {
      if (!("geolocation" in navigator)) {
        if (interactive) {
          setError("Geolocation is not supported by your browser. Enter an address below.");
        }
        return;
      }
      setLocating(true);
      if (interactive) setError(null);

      navigator.geolocation.getCurrentPosition(
        (pos) => {
          const lat = pos.coords.latitude;
          const lon = pos.coords.longitude;
          setLocating(false);
          setUserLocation({ lat, lon });
          setFlyToTarget({ lat, lon, zoom: 11.5, seq: Date.now() });

          if (isInCoveredRegion(lat, lon)) {
            runSearchCoords(lat, lon);
          } else if (interactive) {
            setError(
              "Detected your location outside our 43 covered counties (SWRCB Regions 2, 3 & 5). Try entering a Bay Area, Central Coast, or Central Valley address below.",
            );
          }
        },
        (geoErr) => {
          setLocating(false);
          if (interactive) {
            if (!window.isSecureContext) {
              setError(
                "Location detection requires HTTPS in your browser. Enter a California address below.",
              );
            } else if (geoErr.code === geoErr.PERMISSION_DENIED) {
              setError("Location permission was denied. Enter a California address below.");
            } else {
              setError("Could not detect your location. Enter a California address below.");
            }
          }
        },
        {
          enableHighAccuracy: false,
          timeout: 7000,
          maximumAge: 300_000,
        },
      );
    },
    [runSearchCoords],
  );

  // On initial mount: support shareable deep links (?address=..., ?pwsid=..., ?region=...).
  useEffect(() => {
    if (!canLoadData) return;
    const params = new URLSearchParams(window.location.search);
    const initialAddr = params.get("address");
    const initialPwsid = params.get("pwsid");
    if (initialAddr) {
      setQueryText(initialAddr);
      runSearchAddress(initialAddr);
    } else if (initialPwsid) {
      setQueryText(initialPwsid);
      runSearchPWSID(initialPwsid);
    }
  }, [canLoadData, runSearchAddress, runSearchPWSID]);

  const handleToggleLayer = useCallback((key: keyof LayerVisibility) => {
    setLayers((prev) => ({ ...prev, [key]: !prev[key] }));
  }, []);

  const handleReset = useCallback(() => {
    setLookup(null);
    setSelectedItem(null);
    setUserLocation(null);
    setActiveRegion("ALL");
    setQueryText("");
    setError(null);
    setMobileSheet("search");
    setResetViewSeq((s) => s + 1);
    const url = new URL(window.location.href);
    url.searchParams.delete("address");
    url.searchParams.delete("pwsid");
    url.searchParams.delete("region");
    window.history.replaceState({}, "", url.toString());
  }, []);

  const regions: RegionSummary[] = overview?.regions ?? status?.regions ?? [];
  const activeRegionObj = regions.find((r) => r.code === activeRegion) ?? null;
  const totalCoveredCounties =
    regions.reduce((sum, r) => sum + (r.counties?.length ?? 0), 0) || 43;

  const handleSelectRegion = useCallback((reg: RegionSummary | null) => {
    setLookup(null);
    setSelectedItem(null);
    setError(null);
    if (!reg) {
      setActiveRegion("ALL");
      setResetViewSeq((s) => s + 1);
      return;
    }
    setActiveRegion(reg.code);
    setFlyToTarget({
      lat: reg.centerLat,
      lon: reg.centerLon,
      zoom: reg.defaultZoom,
      seq: Date.now(),
    });
  }, []);

  const handleSelectTriageRegion = useCallback(
    (code: string) => {
      setTriageRegion(code);
      setTriageCounty("ALL");
      setSelectedCandidateId(null);
      setSelectedCandidateDetail(null);
      if (code === "ALL") {
        setResetViewSeq((s) => s + 1);
        return;
      }
      const reg = regions.find((r) => r.code === code);
      if (reg) {
        setFlyToTarget({
          lat: reg.centerLat,
          lon: reg.centerLon,
          zoom: reg.defaultZoom,
          seq: Date.now(),
        });
      }
    },
    [regions],
  );

  const handleSelectCandidateFromMap = useCallback((id: string) => {
    setSelectedCandidateId(id);
    setSidebarOpen(true);
    setMobileViolationsOpen(true);
  }, []);

  const handleLogout = useCallback(async () => {
    try {
      await logoutAccessSession();
    } catch {
      // ignore
    }
    setAuth((prev) =>
      prev ? { ...prev, authenticated: false, label: undefined } : prev,
    );
  }, []);

  if (!auth) {
    return (
      <div className="fixed inset-0 flex items-center justify-center bg-[#090d16] text-xs text-slate-400">
        <Loader2 className="mr-2 h-4 w-4 animate-spin text-sky-400" />
        Loading…
      </div>
    );
  }

  if (auth.gated && !auth.authenticated) {
    return <AccessGate onAuthenticated={(next) => setAuth(next)} />;
  }

  return (
    <div className="fixed inset-0 overflow-hidden bg-[#090d16]">
      {/* Full-bleed MapLibre GL JS Map */}
      <WaterMap
        appSection={appSection}
        basemap={basemap}
        layers={layers}
        triageLayers={triageLayers}
        triageRegion={triageRegion}
        triageCounty={triageCounty}
        includeBoundaryGaps={includeBoundaryGaps}
        selectedCandidateId={selectedCandidateId}
        selectedCandidateGeometry={selectedCandidateDetail?.geometry ?? null}
        overview={overview}
        lookup={lookup}
        selectedItem={selectedItem}
        userLocation={userLocation}
        flyToTarget={flyToTarget}
        fitBoundsSeq={fitBoundsSeq}
        resetViewSeq={resetViewSeq}
        onSelectItem={setSelectedItem}
        onMapClickLookup={(lat, lon) => runSearchCoords(lat, lon)}
        onSelectPWSID={runSearchPWSID}
        onSelectCandidateId={handleSelectCandidateFromMap}
      />

      {/* Mobile Top Floating Bar (compact pill on left + Map button on right) */}
      <div className="pointer-events-none safe-top absolute inset-x-3 top-0 z-40 flex items-start justify-between gap-2 lg:hidden">
        <div className="pointer-events-auto flex items-center gap-2 rounded-xl border border-slate-700/80 bg-slate-950/88 px-2.5 py-1.5 shadow-xl backdrop-blur-xl">
          <button
            type="button"
            onClick={handleReset}
            title="Show Full Northern CA Overview"
            className="flex items-center gap-2 text-left"
          >
            <div className="flex h-6 w-6 items-center justify-center rounded-lg border border-sky-500/35 bg-sky-500/15 text-sky-400">
              <Droplets className="h-3.5 w-3.5" />
            </div>
            <div className="leading-tight">
              <div className="text-xs font-bold text-white">Water Sources</div>
              <div className="text-[9px] text-sky-300/90">
                {lookup
                  ? "Tap for Full View"
                  : activeRegionObj
                    ? activeRegionObj.displayName
                    : "Northern CA · SWRCB"}
              </div>
            </div>
          </button>
          {auth.adminAllowed && (
            <button
              type="button"
              onClick={() => setAdminModalOpen(true)}
              title="Manage Public Access Codes"
              className="ml-1 rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-sky-300"
            >
              <KeyRound className="h-3.5 w-3.5" />
            </button>
          )}
          {!auth.publicMode && (
            <a
              href="/"
              title="Home"
              className="ml-1 rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-white"
            >
              <Home className="h-3.5 w-3.5" />
            </a>
          )}
          {auth.gated && auth.authenticated && (
            <button
              type="button"
              onClick={handleLogout}
              title="Sign Out"
              className="ml-1 rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-rose-300"
            >
              <LogOut className="h-3.5 w-3.5" />
            </button>
          )}
        </div>

        <div className="pointer-events-auto">
          <LayerControls
            appSection={appSection}
            basemap={basemap}
            layers={layers}
            triageLayers={triageLayers}
            onBasemapChange={setBasemap}
            onToggleLayer={handleToggleLayer}
            onToggleTriageLayer={handleToggleTriageLayer}
          />
        </div>
      </div>

      {/* Desktop Top-Right Map Basemap & Layer Controls */}
      <div className="pointer-events-auto absolute right-3 top-3 z-40 hidden lg:block">
        <LayerControls
          appSection={appSection}
          basemap={basemap}
          layers={layers}
          triageLayers={triageLayers}
          onBasemapChange={setBasemap}
          onToggleLayer={handleToggleLayer}
          onToggleTriageLayer={handleToggleTriageLayer}
        />
      </div>

      {/* Desktop Sidebar Expand Toggle (when collapsed) */}
      {!sidebarOpen && (
        <button
          type="button"
          onClick={() => setSidebarOpen(true)}
          className="absolute left-3 top-3 z-30 hidden items-center gap-2 rounded-xl border border-slate-700/80 bg-slate-950/90 px-3 py-2 text-xs font-semibold text-white shadow-xl backdrop-blur-xl hover:bg-slate-900 lg:inline-flex"
        >
          {appSection === "violations" ? (
            <ShieldAlert className="h-4 w-4 text-amber-400" />
          ) : (
            <Droplets className="h-4 w-4 text-sky-400" />
          )}
          <span>{appSection === "violations" ? "Potential Violations" : "Water Sources"}</span>
          <ChevronRight className="h-4 w-4 text-slate-400" />
        </button>
      )}

      {/* ==================== DESKTOP LEFT EXPLORER PANEL (lg+) ==================== */}
      {sidebarOpen && (
        <aside className="pointer-events-auto absolute bottom-3 left-3 top-3 z-30 hidden w-[420px] flex-col overflow-hidden rounded-2xl border border-slate-700/75 bg-[#0b1120]/90 shadow-2xl backdrop-blur-xl lg:flex">
          <div className="flex items-center justify-between gap-2 border-b border-slate-800/90 px-4 py-3">
            <button
              type="button"
              onClick={handleReset}
              title="Show Full Northern CA Overview"
              className="flex min-w-0 items-center gap-2.5 text-left"
            >
              <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl border border-sky-500/35 bg-sky-500/15 text-sky-400">
                <Droplets className="h-4 w-4" />
              </div>
              <div className="min-w-0">
                <div className="flex items-center gap-1.5">
                  <h1 className="whitespace-nowrap text-sm font-bold tracking-tight text-white">
                    Water Sources
                  </h1>
                  {!lookup && (
                    <span className="truncate rounded-full border border-sky-500/30 bg-sky-500/10 px-1.5 py-0.5 text-[10px] font-semibold text-sky-300">
                      {activeRegionObj ? activeRegionObj.shortName : "Northern CA · SWRCB"}
                    </span>
                  )}
                </div>
                <p className="truncate text-[11px] text-slate-400">
                  SWRCB · SDWIS · Aqueducts & Treatment
                </p>
              </div>
            </button>
            <div className="flex shrink-0 items-center gap-1">
              {lookup && (
                <button
                  type="button"
                  onClick={handleReset}
                  title="Return to Full Northern CA Overview"
                  className="inline-flex items-center gap-1 whitespace-nowrap rounded-lg border border-slate-700/80 bg-slate-800/80 px-2 py-1 text-[11px] font-medium text-slate-200 hover:border-sky-400/50 hover:text-white"
                >
                  <RefreshCw className="h-3 w-3 shrink-0" />
                  Full View
                </button>
              )}
              {auth.adminAllowed && (
                <button
                  type="button"
                  onClick={() => setAdminModalOpen(true)}
                  title="Manage Public Access Codes"
                  className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-sky-300"
                >
                  <KeyRound className="h-4 w-4" />
                </button>
              )}
              {!auth.publicMode && (
                <a
                  href="/"
                  title="Home"
                  className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white"
                >
                  <Home className="h-4 w-4" />
                </a>
              )}
              {auth.gated && auth.authenticated && (
                <button
                  type="button"
                  onClick={handleLogout}
                  title="Sign Out"
                  className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-rose-300"
                >
                  <LogOut className="h-4 w-4" />
                </button>
              )}
              <button
                type="button"
                onClick={() => setSidebarOpen(false)}
                title="Collapse panel"
                className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white"
              >
                <ChevronLeft className="h-4 w-4" />
              </button>
            </div>
          </div>

          {/* Top-level Section Switcher: Water Sources vs Potential Violations */}
          <div className="border-b border-slate-800/80 px-4 py-2">
            <div className="grid grid-cols-2 gap-1.5 rounded-xl border border-slate-800 bg-slate-950/85 p-1">
              <button
                type="button"
                onClick={() => handleSwitchSection("sources")}
                className={`flex items-center justify-center gap-1.5 rounded-lg px-2.5 py-1.5 text-[11px] font-semibold transition ${
                  appSection === "sources"
                    ? "bg-sky-500/20 text-sky-200 shadow-sm ring-1 ring-sky-400/40"
                    : "text-slate-400 hover:bg-slate-900 hover:text-slate-200"
                }`}
              >
                <Droplets className="h-3.5 w-3.5" />
                Water Sources
              </button>
              <button
                type="button"
                onClick={() => handleSwitchSection("violations")}
                className={`flex items-center justify-center gap-1.5 rounded-lg px-2.5 py-1.5 text-[11px] font-semibold transition ${
                  appSection === "violations"
                    ? "bg-amber-500/20 text-amber-200 shadow-sm ring-1 ring-amber-400/45"
                    : "text-slate-400 hover:bg-slate-900 hover:text-slate-200"
                }`}
              >
                <ShieldAlert className="h-3.5 w-3.5" />
                Potential Violations
              </button>
            </div>
          </div>

          {appSection === "sources" && (
            <div className="border-b border-slate-800/80 px-4 py-3">
              <SearchBar
                value={queryText}
                loading={loading}
                locating={locating}
                dropdownDirection="down"
                onChange={setQueryText}
                onSearchAddress={runSearchAddress}
                onSelectCoords={runSearchCoords}
                onSelectPWSID={runSearchPWSID}
                onUseMyLocation={() => requestUserLocation(true)}
              />
            </div>
          )}

          <div className="water-scroll flex-1 overflow-y-auto px-4 py-3">
            {appSection === "violations" ? (
              <PotentialViolationsPanel
                data={triageData}
                loading={triageLoading}
                error={triageError}
                regionsMeta={regions}
                selectedRegion={triageRegion}
                selectedCounty={triageCounty}
                includeBoundaryGaps={includeBoundaryGaps}
                selectedCandidateId={selectedCandidateId}
                selectedCandidateDetail={selectedCandidateDetail}
                candidateDetailLoading={candidateDetailLoading}
                triageLayers={triageLayers}
                onSelectRegion={handleSelectTriageRegion}
                onSelectCounty={(c) => {
                  setTriageCounty(c);
                  setSelectedCandidateId(null);
                  setSelectedCandidateDetail(null);
                }}
                onToggleIncludeBoundaryGaps={() => setIncludeBoundaryGaps((v) => !v)}
                onSelectCandidateId={setSelectedCandidateId}
                onToggleTriageLayer={handleToggleTriageLayer}
                onFlyTo={handleFlyTo}
                onInspectPWSID={runSearchPWSID}
              />
            ) : (
              <>
                {status?.ingestRunning && (
              <div className="mb-3 flex items-center gap-2.5 rounded-xl border border-sky-500/35 bg-sky-500/10 p-3 text-xs text-sky-200">
                <Loader2 className="h-4 w-4 shrink-0 animate-spin text-sky-400" />
                <div>
                  <div className="font-semibold">Loading SWRCB Public Data…</div>
                  <div className="text-[11px] text-sky-300/80">{status.ingestStage}</div>
                </div>
              </div>
            )}

            {error && (
              <div className="mb-3 flex items-start gap-2 rounded-xl border border-rose-500/35 bg-rose-500/10 p-3 text-xs text-rose-200">
                <AlertCircle className="mt-0.5 h-4 w-4 shrink-0 text-rose-400" />
                <span>{error}</span>
              </div>
            )}

            {lookup ? (
              <SupplyChainPanel
                lookup={lookup}
                onSelectPWSID={runSearchPWSID}
                onFlyTo={handleFlyTo}
                onSelectItem={setSelectedItem}
                onFitSupplyChain={() => setFitBoundsSeq((s) => s + 1)}
              />
            ) : (
              <div className="space-y-3">
                <div className="rounded-2xl border border-slate-800 bg-slate-900/70 p-4">
                  <h2 className="text-sm font-bold text-white">
                    Where does your tap water come from?
                  </h2>
                  <p className="mt-1.5 text-xs leading-relaxed text-slate-300">
                    Enter any address across {totalCoveredCounties} California counties covering 100%
                    of SWRCB Regions 2 (SF Bay Area), 3 (Central Coast: Santa Cruz to Santa Barbara),
                    and 5 (Central Valley: Redding to Bakersfield), share your location, or click a
                    service area on the map.
                  </p>
                  <div className="mt-3 grid grid-cols-2 gap-2 text-[11px]">
                    <div className="rounded-xl bg-slate-950/60 p-2.5">
                      <div className="text-slate-400">Water Systems</div>
                      <div className="mt-0.5 text-base font-bold text-white">
                        {status?.counts.waterSystems.toLocaleString() ?? "—"}
                      </div>
                    </div>
                    <div className="rounded-xl bg-slate-950/60 p-2.5">
                      <div className="text-slate-400">SABL Boundaries</div>
                      <div className="mt-0.5 text-base font-bold text-emerald-300">
                        {status?.counts.serviceBoundaries.toLocaleString() ?? "—"}
                      </div>
                    </div>
                    <div className="rounded-xl bg-slate-950/60 p-2.5">
                      <div className="text-slate-400">Public Reservoirs</div>
                      <div className="mt-0.5 text-base font-bold text-sky-300">
                        {status?.counts.waterFeatures.toLocaleString() ?? "—"}
                      </div>
                    </div>
                    <div className="rounded-xl bg-slate-950/60 p-2.5">
                      <div className="text-slate-400">Mapped Aqueducts</div>
                      <div className="mt-0.5 text-base font-bold text-amber-300">
                        {status?.counts.aqueducts.toLocaleString() ?? "—"}
                      </div>
                    </div>
                  </div>
                </div>

                {regions.length > 0 && (
                  <div className="rounded-2xl border border-slate-800 bg-slate-900/65 p-3.5">
                    <div className="flex items-center justify-between">
                      <div className="flex items-center gap-1.5 text-[11px] font-semibold text-slate-200">
                        <Compass className="h-3.5 w-3.5 text-sky-400" />
                        SWRCB Hydrologic Regions
                      </div>
                      {activeRegion !== "ALL" && (
                        <button
                          type="button"
                          onClick={() => handleSelectRegion(null)}
                          className="text-[10px] font-semibold text-sky-400 hover:text-sky-300"
                        >
                          All {totalCoveredCounties} Counties
                        </button>
                      )}
                    </div>
                    <div className="mt-2 space-y-1.5">
                      {regions.map((r) => {
                        const isActive = activeRegion === r.code;
                        return (
                          <button
                            key={r.code}
                            type="button"
                            onClick={() => handleSelectRegion(isActive ? null : r)}
                            className={`w-full rounded-xl border px-2.5 py-2 text-left transition ${
                              isActive
                                ? "border-sky-400/60 bg-sky-500/15"
                                : "border-slate-800 bg-slate-950/50 hover:border-slate-700 hover:bg-slate-900/80"
                            }`}
                          >
                            <div className="flex items-center justify-between gap-2">
                              <span className="text-xs font-semibold text-white">
                                {r.displayName}
                              </span>
                              <span className="shrink-0 font-mono text-[10px] text-sky-300">
                                {r.counties.length} counties
                              </span>
                            </div>
                            <div className="mt-0.5 text-[10px] text-slate-400">
                              {r.waterSystems.toLocaleString()} systems ·{" "}
                              {r.serviceBoundaries.toLocaleString()} boundaries ·{" "}
                              {r.reservoirs.toLocaleString()} reservoirs
                            </div>
                          </button>
                        );
                      })}
                    </div>
                  </div>
                )}

                {/* Live CA DWR CDEC Reservoir Storage & Sierra Nevada Snowpack */}
                {((overview?.liveReservoirs && overview.liveReservoirs.length > 0) ||
                  (overview?.snowpack && overview.snowpack.length > 0)) && (
                  <div className="rounded-2xl border border-slate-800 bg-slate-900/65 p-3.5">
                    <div className="flex items-center justify-between text-[11px] font-semibold text-slate-200">
                      <span className="flex items-center gap-1.5">
                        <Droplets className="h-3.5 w-3.5 text-sky-400" />
                        Live Sierra Reservoirs &amp; Snowpack (DWR CDEC)
                      </span>
                      <span className="font-mono text-[10px] text-slate-400">
                        {overview.liveReservoirs?.[0]?.obsDate ?? ""}
                      </span>
                    </div>
                    {overview.liveReservoirs && overview.liveReservoirs.length > 0 && (
                      <div className="mt-2 space-y-1.5">
                        {overview.liveReservoirs.slice(0, 6).map((res) => {
                          const pct = Math.round(res.pctCapacity ?? 0);
                          return (
                            <div key={res.stationId} className="space-y-0.5">
                              <div className="flex items-center justify-between text-[11px]">
                                <span className="truncate text-slate-300">{res.stationName}</span>
                                <span className="shrink-0 font-mono text-[10px] text-white">
                                  {pct}%{" "}
                                  <span className="text-slate-500">
                                    ({Math.round((res.storageAf ?? 0) / 1000).toLocaleString()}k AF)
                                  </span>
                                </span>
                              </div>
                              <div className="h-1.5 w-full overflow-hidden rounded-full bg-slate-800">
                                <div
                                  style={{ width: `${Math.min(100, Math.max(2, pct))}%` }}
                                  className={`h-full rounded-full ${
                                    pct >= 65 ? "bg-sky-400" : pct >= 35 ? "bg-amber-400" : "bg-rose-400"
                                  }`}
                                />
                              </div>
                            </div>
                          );
                        })}
                      </div>
                    )}
                    {overview.snowpack && overview.snowpack.length > 0 && (
                      <div className="mt-2.5 flex flex-wrap gap-1.5 border-t border-slate-800 pt-2">
                        {overview.snowpack.map((sn) => (
                          <span
                            key={sn.stationId}
                            className="rounded-lg border border-sky-500/25 bg-sky-500/10 px-2 py-0.5 text-[10px] text-sky-200"
                          >
                            {sn.stationId}:{" "}
                            <strong className="font-mono">{(sn.sweInches ?? 0).toFixed(1)}&quot; SWE</strong>
                          </span>
                        ))}
                      </div>
                    )}
                  </div>
                )}

                <div className="rounded-2xl border border-slate-800/80 bg-slate-900/50 p-3.5 text-[11px] text-slate-400">
                  <div className="flex items-center gap-1.5 font-semibold text-slate-200">
                    <Database className="h-3.5 w-3.5 text-sky-400" />
                    100% Public Data Sources
                  </div>
                  <ul className="mt-1.5 space-y-1 pl-1">
                    <li>• California SWRCB SABL, Drinking Water Watch, EAR &amp; SAFER</li>
                    <li>• CA DWR i12 Surveyed Aqueducts &amp; DSOD Public Reservoirs</li>
                    <li>• EPA SDWIS Treatments, Superfund NPL, USACE FUDS &amp; DTSC EnviroStor</li>
                    <li>• EPA UCMR 5 &amp; SWRCB GAMA PFAS + Municipal Water Main GIS/Permits</li>
                    <li>• Public CCRs (SF Bay, Sacramento, Stockton/SJ &amp; Monterey Bay)</li>
                  </ul>
                </div>
              </div>
            )}
              </>
            )}
          </div>

          <div className="flex items-center justify-between border-t border-slate-800/90 px-4 py-2 text-[10px] text-slate-400">
            <span className="flex items-center gap-1.5">
              <span
                className={`h-2 w-2 rounded-full ${status?.ok ? "bg-emerald-400" : "bg-amber-400"}`}
              />
              {status?.counts.serviceBoundaries
                ? `PostGIS · ${status.counts.serviceBoundaries.toLocaleString()} boundaries (${totalCoveredCounties} counties)`
                : "PostGIS connected"}
            </span>
            {lookup && (
              <button
                type="button"
                onClick={handleReset}
                className="inline-flex items-center gap-1 text-slate-300 hover:text-white"
              >
                <RefreshCw className="h-3 w-3" />
                Reset Overview
              </button>
            )}
          </div>
        </aside>
      )}

      {/* ==================== MOBILE BOTTOM SHEET (< lg) ==================== */}
      <section className="pointer-events-none absolute inset-x-0 bottom-0 z-30 flex flex-col justify-end lg:hidden">
        <div
          onTouchStart={(e) => e.stopPropagation()}
          className={`pointer-events-auto flex touch-manipulation flex-col rounded-t-3xl border-t border-slate-700/80 bg-[#0b1120]/[0.98] shadow-[0_-12px_40px_rgba(0,0,0,0.7)] ${
            mobileSheet === "detail" ? "max-h-[84dvh]" : "max-h-[82dvh]"
          }`}
        >
          {/* Tap handle bar */}
          <button
            type="button"
            onClick={() => {
              if (appSection === "violations") {
                setMobileViolationsOpen((v) => !v);
                return;
              }
              if (!lookup) return;
              setMobileSheet((s) => (s === "detail" ? "summary" : "detail"));
            }}
            aria-label="Toggle details sheet"
            className="flex w-full items-center justify-center pb-1.5 pt-2.5"
          >
            <span className="h-1 w-10 rounded-full bg-slate-600/80" />
          </button>

          {/* Mobile Section Switcher */}
          <div className="px-4 pb-2">
            <div className="grid grid-cols-2 gap-1 rounded-xl border border-slate-800 bg-slate-950/90 p-0.5">
              <button
                type="button"
                onClick={() => handleSwitchSection("sources")}
                className={`flex touch-manipulation items-center justify-center gap-1.5 rounded-lg px-2 py-1 text-[11px] font-semibold transition ${
                  appSection === "sources"
                    ? "bg-sky-500/20 text-sky-200 ring-1 ring-sky-400/40"
                    : "text-slate-400"
                }`}
              >
                <Droplets className="h-3.5 w-3.5" />
                Water Sources
              </button>
              <button
                type="button"
                onClick={() => handleSwitchSection("violations")}
                className={`flex touch-manipulation items-center justify-center gap-1.5 rounded-lg px-2 py-1 text-[11px] font-semibold transition ${
                  appSection === "violations"
                    ? "bg-amber-500/20 text-amber-200 ring-1 ring-amber-400/45"
                    : "text-slate-400"
                }`}
              >
                <ShieldAlert className="h-3.5 w-3.5" />
                Potential Violations
              </button>
            </div>
          </div>

          {/* MOBILE POTENTIAL VIOLATIONS VIEW */}
          {appSection === "violations" && (
            <>
              <div className="flex items-center justify-between gap-2 border-b border-slate-800/80 px-4 pb-2">
                <div className="min-w-0">
                  <div className="truncate text-xs font-bold text-white">
                    {selectedCandidateDetail
                      ? selectedCandidateDetail.name
                      : "Potential Unregistered Systems"}
                  </div>
                  <div className="truncate text-[10px] text-slate-400">
                    {triageData
                      ? `${triageData.summary.unregisteredBucket.toLocaleString()} unregistered sites · ${triageData.summary.highPriority} high priority`
                      : "SWRCB Regions 2, 3 & 5 screening"}
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => setMobileViolationsOpen((v) => !v)}
                  className="inline-flex shrink-0 items-center gap-1 rounded-lg border border-amber-500/40 bg-amber-500/15 px-2.5 py-1 text-[11px] font-semibold text-amber-200"
                >
                  {mobileViolationsOpen ? (
                    <>
                      <ChevronDown className="h-3.5 w-3.5" />
                      Map
                    </>
                  ) : (
                    <>
                      <ChevronUp className="h-3.5 w-3.5" />
                      Sites
                    </>
                  )}
                </button>
              </div>
              {mobileViolationsOpen && (
                <div className="water-scroll safe-bottom max-h-[64dvh] flex-1 overflow-y-auto px-4 py-3">
                  <PotentialViolationsPanel
                    data={triageData}
                    loading={triageLoading}
                    error={triageError}
                    regionsMeta={regions}
                    selectedRegion={triageRegion}
                    selectedCounty={triageCounty}
                    includeBoundaryGaps={includeBoundaryGaps}
                    selectedCandidateId={selectedCandidateId}
                    selectedCandidateDetail={selectedCandidateDetail}
                    candidateDetailLoading={candidateDetailLoading}
                    triageLayers={triageLayers}
                    onSelectRegion={handleSelectTriageRegion}
                    onSelectCounty={(c) => {
                      setTriageCounty(c);
                      setSelectedCandidateId(null);
                      setSelectedCandidateDetail(null);
                    }}
                    onToggleIncludeBoundaryGaps={() => setIncludeBoundaryGaps((v) => !v)}
                    onSelectCandidateId={setSelectedCandidateId}
                    onToggleTriageLayer={handleToggleTriageLayer}
                    onFlyTo={handleFlyTo}
                    onInspectPWSID={runSearchPWSID}
                  />
                </div>
              )}
            </>
          )}

          {/* STATE 1: Initial / Change Address Bottom Box */}
          {appSection === "sources" && (!lookup || mobileSheet === "search") && (
            <div className="safe-bottom space-y-2.5 px-4 pb-3 pt-1">
              <div className="flex items-center justify-between">
                <h2 className="text-xs font-bold text-white">
                  {lookup ? "Search another address" : "Find where your water comes from"}
                </h2>
                {lookup ? (
                  <button
                    type="button"
                    onClick={() => setMobileSheet("summary")}
                    className="text-[11px] font-semibold text-sky-400"
                  >
                    Back to Result
                  </button>
                ) : (
                  <button
                    type="button"
                    disabled={locating || loading}
                    onClick={() => requestUserLocation(true)}
                    className="inline-flex items-center gap-1 text-[11px] font-semibold text-sky-300 disabled:opacity-50"
                  >
                    {locating ? (
                      <Loader2 className="h-3 w-3 animate-spin" />
                    ) : (
                      <LocateFixed className="h-3 w-3" />
                    )}
                    {locating ? "Locating…" : "Use My Location"}
                  </button>
                )}
              </div>

              {error && (
                <div className="flex items-start gap-2 rounded-xl border border-rose-500/35 bg-rose-500/10 px-2.5 py-2 text-[11px] text-rose-200">
                  <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-rose-400" />
                  <span>{error}</span>
                </div>
              )}

              {!lookup && (
                <div className="no-scrollbar flex min-h-[26px] items-center gap-1.5 overflow-x-auto pb-0.5">
                  <button
                    type="button"
                    onClick={() => handleSelectRegion(null)}
                    className={`shrink-0 touch-manipulation rounded-full border px-2.5 py-0.5 text-[10px] font-semibold transition ${
                      activeRegion === "ALL"
                        ? "border-sky-400/70 bg-sky-500/20 text-sky-200"
                        : "border-slate-700/80 bg-slate-900/80 text-slate-400"
                    }`}
                  >
                    All CA ({totalCoveredCounties})
                  </button>
                  {regions.length > 0 ? (
                    regions.map((r) => (
                      <button
                        key={r.code}
                        type="button"
                        onClick={() => handleSelectRegion(activeRegion === r.code ? null : r)}
                        className={`shrink-0 touch-manipulation rounded-full border px-2.5 py-0.5 text-[10px] font-semibold transition ${
                          activeRegion === r.code
                            ? "border-sky-400/70 bg-sky-500/20 text-sky-200"
                            : "border-slate-700/80 bg-slate-900/80 text-slate-300"
                        }`}
                      >
                        R{r.boardNumber} · {r.shortName}
                      </button>
                    ))
                  ) : (
                    <span className="text-[10px] text-slate-500">Loading SWRCB regions…</span>
                  )}
                </div>
              )}

              <SearchBar
                value={queryText}
                loading={loading}
                locating={locating}
                dropdownDirection="up"
                compactPresets={true}
                onChange={setQueryText}
                onSearchAddress={runSearchAddress}
                onSelectCoords={runSearchCoords}
                onSelectPWSID={runSearchPWSID}
                onUseMyLocation={() => requestUserLocation(true)}
              />
            </div>
          )}

          {/* STATE 2: Compact High-Level Flow Summary (Map stays prominently visible!) */}
          {appSection === "sources" && lookup && mobileSheet === "summary" && (
            <div className="safe-bottom px-4 pb-3 pt-1">
              {error && (
                <div className="mb-2 flex items-start gap-2 rounded-xl border border-rose-500/35 bg-rose-500/10 px-2.5 py-1.5 text-[11px] text-rose-200">
                  <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-rose-400" />
                  <span>{error}</span>
                </div>
              )}
              <HighLevelFlowCard
                lookup={lookup}
                onExpand={() => setMobileSheet("detail")}
                onChangeAddress={() => setMobileSheet("search")}
                onFitFullRoute={() => setFitBoundsSeq((s) => s + 1)}
                onResetOverview={handleReset}
              />
            </div>
          )}

          {/* STATE 3: Expanded Full Details Sheet */}
          {appSection === "sources" && lookup && mobileSheet === "detail" && (
            <>
              <div className="flex items-center justify-between gap-2 border-b border-slate-800/90 px-4 pb-2.5 pt-0.5">
                <div className="min-w-0">
                  <div className="truncate text-xs font-bold text-white">Full Supply Chain &amp; Reports</div>
                  <div className="truncate text-[10px] text-slate-400">
                    Tap Locate to view on map
                  </div>
                </div>
                <div className="flex shrink-0 items-center gap-1.5">
                  <button
                    type="button"
                    onClick={handleReset}
                    className="whitespace-nowrap rounded-lg border border-slate-700 bg-slate-800 px-2 py-1 text-[11px] font-medium text-slate-200"
                  >
                    Full View
                  </button>
                  <button
                    type="button"
                    onClick={() => setMobileSheet("search")}
                    className="whitespace-nowrap rounded-lg border border-slate-700 bg-slate-800 px-2 py-1 text-[11px] font-medium text-slate-200"
                  >
                    Search
                  </button>
                  <button
                    type="button"
                    onClick={() => setMobileSheet("summary")}
                    className="inline-flex items-center gap-1 whitespace-nowrap rounded-lg border border-sky-500/40 bg-sky-500/15 px-2.5 py-1 text-[11px] font-semibold text-sky-200"
                  >
                    <ChevronDown className="h-3.5 w-3.5" />
                    Map
                  </button>
                </div>
              </div>
              <div className="water-scroll safe-bottom flex-1 overflow-y-auto px-4 py-3">
                <SupplyChainPanel
                  lookup={lookup}
                  onSelectPWSID={runSearchPWSID}
                  onFlyTo={handleFlyTo}
                  onSelectItem={(item) => {
                    setSelectedItem(item);
                    setMobileSheet("summary");
                  }}
                  onFitSupplyChain={() => {
                    setFitBoundsSeq((s) => s + 1);
                    setMobileSheet("summary");
                  }}
                />
              </div>
            </>
          )}
        </div>
      </section>

      {/* Selected Map Feature / Aqueduct Inspector Card */}
      {selectedItem && (
        <div className="pointer-events-auto absolute bottom-[210px] left-3 right-3 z-30 mx-auto max-w-md lg:bottom-10 lg:left-auto lg:right-3 lg:z-40 lg:mx-0">
          <FeatureDetailCard
            item={selectedItem}
            onClose={() => setSelectedItem(null)}
            onFlyTo={handleFlyTo}
          />
        </div>
      )}
      {/* Internal Public Access Code Manager Modal (never rendered on public host) */}
      {auth.adminAllowed && (
        <AccessAdminModal
          open={adminModalOpen}
          onClose={() => setAdminModalOpen(false)}
        />
      )}
    </div>
  );
};

export default App;
