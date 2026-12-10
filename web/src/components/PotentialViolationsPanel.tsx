import React, { useEffect, useMemo, useState } from "react";
import {
  ArrowLeft,
  Building2,
  CheckCircle2,
  Download,
  ExternalLink,
  Eye,
  Layers,
  Loader2,
  MapPin,
  Search,
  ShieldAlert,
} from "lucide-react";
import { fetchTriageCandidateDetail, triageCandidateNaipUrl } from "../api/water";
import type {
  RegionSummary,
  ScreeningCandidate,
  TriageLayerVisibility,
  TriageOverviewResponse,
} from "../types/water";

interface PotentialViolationsPanelProps {
  data: TriageOverviewResponse | null;
  loading: boolean;
  error: string | null;
  regionsMeta: RegionSummary[];
  selectedRegion: string;
  selectedCounty: string;
  includeBoundaryGaps: boolean;
  selectedCandidateId: string | null;
  triageLayers: TriageLayerVisibility;
  onSelectRegion: (regionCode: string) => void;
  onSelectCounty: (county: string) => void;
  onToggleIncludeBoundaryGaps: () => void;
  onSelectCandidateId: (id: string | null) => void;
  onSelectedCandidateDetail: (candidate: ScreeningCandidate | null) => void;
  onToggleTriageLayer: (key: keyof TriageLayerVisibility) => void;
  onFlyTo: (lat: number, lon: number, zoom?: number) => void;
  onInspectPWSID: (pwsid: string) => void;
}

const DISPOSITION_STORAGE_KEY = "water_sources_triage_dispositions_v1";

interface DispositionEntry {
  status: string;
  note: string;
  updatedAt: string;
}

function loadDispositions(): Record<string, DispositionEntry> {
  try {
    return JSON.parse(localStorage.getItem(DISPOSITION_STORAGE_KEY) || "{}");
  } catch {
    return {};
  }
}

function saveDispositions(d: Record<string, DispositionEntry>) {
  try {
    localStorage.setItem(DISPOSITION_STORAGE_KEY, JSON.stringify(d));
  } catch {
    // ignore storage quota errors
  }
}

function tierBadgeClass(tier: string): string {
  if (tier === "High") return "border-rose-500/45 bg-rose-500/15 text-rose-200";
  if (tier === "Medium") return "border-amber-500/45 bg-amber-500/15 text-amber-200";
  return "border-sky-500/40 bg-sky-500/15 text-sky-200";
}

function tierDotClass(tier: string): string {
  if (tier === "High") return "bg-rose-500";
  if (tier === "Medium") return "bg-amber-400";
  return "bg-sky-400";
}

export const PotentialViolationsPanel: React.FC<PotentialViolationsPanelProps> = ({
  data,
  loading,
  error,
  regionsMeta,
  selectedRegion,
  selectedCounty,
  includeBoundaryGaps,
  selectedCandidateId,
  triageLayers,
  onSelectRegion,
  onSelectCounty,
  onToggleIncludeBoundaryGaps,
  onSelectCandidateId,
  onSelectedCandidateDetail,
  onToggleTriageLayer,
  onFlyTo,
  onInspectPWSID,
}) => {
  const [priorityFilter, setPriorityFilter] = useState<"all" | "High" | "Medium" | "Low">("all");
  const [searchText, setSearchText] = useState("");
  const [showCvOverlay, setShowCvOverlay] = useState(true);
  const [detailLoading, setDetailLoading] = useState(false);
  const [naipLoading, setNaipLoading] = useState(false);
  const [hydratedCandidate, setHydratedCandidate] = useState<ScreeningCandidate | null>(null);
  const [dispositions, setDispositions] = useState<Record<string, DispositionEntry>>(loadDispositions);
  const [dispDraftStatus, setDispDraftStatus] = useState("Unreviewed");
  const [dispDraftNote, setDispDraftNote] = useState("");
  const [savedNotice, setSavedNotice] = useState(false);

  const selectedFromList = useMemo(() => {
    if (!selectedCandidateId || !data) return null;
    return data.candidates.find((c) => c.candidateId === selectedCandidateId) ?? null;
  }, [selectedCandidateId, data]);

  const activeCandidate =
    hydratedCandidate && hydratedCandidate.candidateId === selectedCandidateId
      ? hydratedCandidate
      : selectedFromList;

  // Hydrate full candidate detail (including exact area polygon geometry + reasons + NAIP CV)
  useEffect(() => {
    if (!selectedCandidateId) {
      setHydratedCandidate(null);
      onSelectedCandidateDetail(null);
      return;
    }
    let cancelled = false;
    setDetailLoading(true);
    setNaipLoading(true);
    fetchTriageCandidateDetail(selectedCandidateId)
      .then((detail) => {
        if (cancelled) return;
        setHydratedCandidate(detail);
        onSelectedCandidateDetail(detail);
        if (detail.lat && detail.lon) {
          const z = detail.sourceTrack === "Census Residential Cluster" ? 14.6 : 15.6;
          onFlyTo(detail.lat, detail.lon, z);
        }
      })
      .catch(() => {
        // fall back to list item if detail fetch fails
      })
      .finally(() => {
        if (!cancelled) setDetailLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [selectedCandidateId, onSelectedCandidateDetail, onFlyTo]);

  useEffect(() => {
    if (!selectedCandidateId) return;
    const saved = dispositions[selectedCandidateId];
    setDispDraftStatus(saved?.status || "Unreviewed");
    setDispDraftNote(saved?.note || "");
    setSavedNotice(false);
  }, [selectedCandidateId, dispositions]);

  const handleSaveDisposition = () => {
    if (!selectedCandidateId) return;
    const next = {
      ...dispositions,
      [selectedCandidateId]: {
        status: dispDraftStatus,
        note: dispDraftNote.trim(),
        updatedAt: new Date().toISOString(),
      },
    };
    setDispositions(next);
    saveDispositions(next);
    setSavedNotice(true);
    window.setTimeout(() => setSavedNotice(false), 2000);
  };

  // Pool of candidates respecting includeBoundaryGaps toggle
  const scopedCandidates = useMemo(() => {
    if (!data) return [];
    if (includeBoundaryGaps) return data.candidates;
    return data.candidates.filter((c) => c.triageBucket === "Potential Unregistered System");
  }, [data, includeBoundaryGaps]);

  const tierCounts = useMemo(() => {
    let high = 0;
    let medium = 0;
    let low = 0;
    for (const c of scopedCandidates) {
      if (c.priorityTier === "High") high++;
      else if (c.priorityTier === "Medium") medium++;
      else low++;
    }
    return { total: scopedCandidates.length, high, medium, low };
  }, [scopedCandidates]);

  const filteredCandidates = useMemo(() => {
    const q = searchText.trim().toLowerCase();
    return scopedCandidates.filter((c) => {
      if (priorityFilter !== "all" && c.priorityTier !== priorityFilter) return false;
      if (q) {
        const hay = [
          c.candidateId,
          c.name,
          c.county,
          c.place,
          c.category,
          c.statute,
          ...(c.sampleAddresses || []),
          ...(c.apns || []),
          ...(c.useDescriptions || []),
        ]
          .join(" ")
          .toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [scopedCandidates, priorityFilter, searchText]);

  const availableCounties = useMemo(() => {
    if (!data) return [];
    return data.counties.filter((c) => selectedRegion === "ALL" || c.regionCode === selectedRegion);
  }, [data, selectedRegion]);

  const handleExportCSV = () => {
    const cols = [
      "Candidate_ID",
      "Priority",
      "Score",
      "Region",
      "County",
      "Place",
      "Name",
      "Category",
      "Statute",
      "Triage_Bucket",
      "Housing_Units",
      "Population",
      "Bldg_SqFt",
      "Acres",
      "Nearest_CWS",
      "Nearest_CWS_km",
      "PLSS_GW_Risk",
      "Reasons",
      "Lat",
      "Lon",
    ];
    const esc = (v: unknown) => `"${String(v ?? "").replace(/"/g, '""')}"`;
    const lines = [cols.map(esc).join(",")];
    for (const c of filteredCandidates) {
      lines.push(
        [
          c.candidateId,
          c.priorityTier,
          c.compositeScore,
          c.regionCode,
          c.county,
          c.place,
          c.name,
          c.category,
          c.statute,
          c.triageBucket,
          c.hu2020,
          c.pop2020,
          c.totalBldgSqFt,
          c.landAcres,
          c.nearestPwsName,
          c.nearestPwsKm,
          c.plssRisk?.combined_risk || "",
          (c.reasons || []).join(" | "),
          c.lat,
          c.lon,
        ]
          .map(esc)
          .join(","),
      );
    }
    const blob = new Blob([lines.join("\n")], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `potential_unregistered_water_systems_${selectedRegion.toLowerCase()}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  };

  // ==================== SITE INSPECTOR (DETAIL VIEW) ====================
  if (activeCandidate) {
    const cv = activeCandidate.naipCv;
    const saved = dispositions[activeCandidate.candidateId];
    const plssRisk = activeCandidate.plssRisk?.combined_risk || "Not Assessed";
    const plssWells = activeCandidate.plssRisk?.domestic_wells ?? 0;

    return (
      <div className="space-y-3">
        <div className="flex items-center justify-between gap-2">
          <button
            type="button"
            onClick={() => onSelectCandidateId(null)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700/80 bg-slate-900 px-2.5 py-1.5 text-xs font-semibold text-slate-200 hover:border-sky-400/50 hover:text-white"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            All Flagged Sites
          </button>
          <button
            type="button"
            onClick={() =>
              onFlyTo(
                activeCandidate.lat,
                activeCandidate.lon,
                activeCandidate.sourceTrack === "Census Residential Cluster" ? 14.8 : 15.8,
              )
            }
            className="inline-flex items-center gap-1 rounded-lg border border-rose-500/40 bg-rose-500/15 px-2.5 py-1.5 text-xs font-semibold text-rose-200 hover:bg-rose-500/25"
          >
            <MapPin className="h-3.5 w-3.5" />
            Zoom to Area
          </button>
        </div>

        {/* Site Identity Card */}
        <div className="rounded-2xl border border-slate-800 bg-slate-900/80 p-3.5">
          <div className="flex flex-wrap items-center gap-1.5">
            <span
              className={`rounded-full border px-2 py-0.5 text-[10px] font-bold uppercase ${tierBadgeClass(
                activeCandidate.priorityTier,
              )}`}
            >
              {activeCandidate.priorityTier} Priority · {activeCandidate.compositeScore}/100
            </span>
            <span className="rounded-full border border-slate-700 bg-slate-950/70 px-2 py-0.5 font-mono text-[10px] text-slate-300">
              {activeCandidate.candidateId}
            </span>
            {detailLoading && <Loader2 className="h-3.5 w-3.5 animate-spin text-sky-400" />}
          </div>

          <h3 className="mt-2 text-sm font-bold leading-snug text-white">
            {activeCandidate.name}
          </h3>
          <div className="mt-0.5 text-xs text-slate-400">
            {activeCandidate.place} · {activeCandidate.county} County ({activeCandidate.regionCode})
          </div>

          <div className="mt-2.5 rounded-xl border border-amber-500/25 bg-amber-500/10 px-2.5 py-1.5 text-[11px] text-amber-200">
            <span className="font-semibold">{activeCandidate.category}</span>
            <span className="text-amber-300/80"> · {activeCandidate.statute}</span>
          </div>

          {/* External Field Investigation Links: Google Maps Satellite + Street View */}
          <div className="mt-2.5 flex flex-wrap items-center gap-1.5">
            <a
              href={`https://maps.google.com/?q=${activeCandidate.lat.toFixed(6)},${activeCandidate.lon.toFixed(6)}&t=k&z=18`}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1.5 rounded-lg border border-sky-500/35 bg-sky-500/15 px-2.5 py-1.5 text-[11px] font-semibold text-sky-200 transition hover:bg-sky-500/25"
            >
              <MapPin className="h-3.5 w-3.5 text-sky-400" />
              Google Maps Satellite
              <ExternalLink className="h-3 w-3 opacity-80" />
            </a>
            <a
              href={`https://www.google.com/maps/@?api=1&map_action=pano&viewpoint=${activeCandidate.lat.toFixed(6)},${activeCandidate.lon.toFixed(6)}`}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1.5 rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-[11px] font-semibold text-slate-200 transition hover:border-sky-400/50 hover:text-white"
            >
              <Eye className="h-3.5 w-3.5 text-amber-300" />
              Street View
              <ExternalLink className="h-3 w-3 opacity-75" />
            </a>
          </div>
        </div>

        {/* Primary Reasoning Card: Why we believe this may be an unregistered water system */}
        <div className="rounded-2xl border border-rose-500/30 bg-rose-950/20 p-3.5">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-1.5 text-xs font-bold text-rose-200">
              <ShieldAlert className="h-4 w-4 text-rose-400" />
              Why This Area Is Flagged
            </div>
            <span className="font-mono text-[10px] text-slate-400">
              Vector {activeCandidate.vectorScore}
              {cv ? ` + Aerial ${cv.cv_score}` : ""}
            </span>
          </div>
          <ul className="mt-2 space-y-2 text-xs leading-relaxed text-slate-200">
            {(activeCandidate.reasons || []).map((reason, idx) => (
              <li key={idx} className="flex items-start gap-2">
                <span className="mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full bg-rose-400" />
                <span>{reason}</span>
              </li>
            ))}
            {cv && cv.cv_signals && cv.cv_signals.length > 0 &&
              cv.cv_signals.map((sig, idx) => (
                <li key={`cv-${idx}`} className="flex items-start gap-2 text-sky-200">
                  <span className="mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full bg-sky-400" />
                  <span>Aerial imagery: {sig}</span>
                </li>
              ))}
          </ul>
          <div className="mt-3 flex flex-wrap gap-1.5 border-t border-rose-500/20 pt-2.5">
            <button
              type="button"
              onClick={() => onToggleTriageLayer("registeredBoundaries")}
              className={`inline-flex items-center gap-1 rounded-lg border px-2 py-1 text-[10px] font-semibold transition ${
                triageLayers.registeredBoundaries
                  ? "border-sky-400/50 bg-sky-500/20 text-sky-200"
                  : "border-slate-700 bg-slate-900 text-slate-300 hover:border-slate-600"
              }`}
            >
              <Layers className="h-3 w-3" />
              {triageLayers.registeredBoundaries
                ? "Hide Nearby Registered Boundaries"
                : "Show Nearby Registered Boundaries (SABL)"}
            </button>
          </div>
        </div>

        {/* Area & Property Evidence */}
        <div className="rounded-2xl border border-slate-800 bg-slate-900/75 p-3.5">
          <div className="text-[11px] font-bold uppercase tracking-wider text-slate-300">
            Area in Question (Highlighted on Map)
          </div>
          <div className="mt-2 grid grid-cols-2 gap-2 text-[11px]">
            {activeCandidate.sourceTrack === "Census Residential Cluster" ? (
              <>
                <div className="rounded-xl bg-slate-950/70 p-2">
                  <div className="text-[10px] text-slate-400">2020 Census</div>
                  <div className="font-semibold text-white">
                    {activeCandidate.hu2020} homes · {activeCandidate.pop2020} pop
                  </div>
                </div>
                <div className="rounded-xl bg-slate-950/70 p-2">
                  <div className="text-[10px] text-slate-400">Area &amp; Density</div>
                  <div className="font-semibold text-white">
                    {activeCandidate.landAcres.toFixed(1)} ac · {activeCandidate.densityHuAcre.toFixed(2)} HU/ac
                  </div>
                </div>
              </>
            ) : (
              <>
                <div className="rounded-xl bg-slate-950/70 p-2">
                  <div className="text-[10px] text-slate-400">Building Footprint</div>
                  <div className="font-semibold text-white">
                    {activeCandidate.totalBldgSqFt > 0
                      ? `${activeCandidate.totalBldgSqFt.toLocaleString()} sq ft`
                      : activeCandidate.sourceTrack}
                  </div>
                </div>
                <div className="rounded-xl bg-slate-950/70 p-2">
                  <div className="text-[10px] text-slate-400">Parcels &amp; Area</div>
                  <div className="font-semibold text-white">
                    {activeCandidate.parcelCount || 1} parcel{(activeCandidate.parcelCount || 1) > 1 ? "s" : ""}
                    {activeCandidate.landAcres > 0 ? ` · ${activeCandidate.landAcres.toFixed(1)} ac` : ""}
                  </div>
                </div>
              </>
            )}

            <div className="rounded-xl bg-slate-950/70 p-2">
              <div className="text-[10px] text-slate-400">Distance Outside CWS</div>
              <div className="font-semibold text-white">
                {activeCandidate.nearestPwsKm.toFixed(2)} km
              </div>
            </div>
            <div className="rounded-xl bg-slate-950/70 p-2">
              <div className="text-[10px] text-slate-400">SWRCB GW Risk</div>
              <div className="font-semibold text-white">
                {plssRisk}
                {plssWells > 0 ? ` (${plssWells} wells)` : ""}
              </div>
            </div>
          </div>

          {activeCandidate.sampleAddresses && activeCandidate.sampleAddresses.length > 0 && (
            <div className="mt-2.5 text-[11px] text-slate-300">
              <span className="font-semibold text-slate-400">Addresses: </span>
              {activeCandidate.sampleAddresses.join(" · ")}
            </div>
          )}

          {activeCandidate.apns && activeCandidate.apns.length > 0 && (
            <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-[11px]">
              <span className="font-semibold text-slate-400">APNs:</span>
              {activeCandidate.apns.slice(0, 6).map((apn) => (
                <span
                  key={apn}
                  className="rounded border border-slate-700 bg-slate-950 px-1.5 py-0.5 font-mono text-[10px] text-slate-200"
                >
                  {apn}
                </span>
              ))}
              {activeCandidate.assrUrl && (
                <a
                  href={activeCandidate.assrUrl}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1 text-[10px] font-semibold text-sky-400 hover:underline"
                >
                  Assessor Record <ExternalLink className="h-3 w-3" />
                </a>
              )}
            </div>
          )}

          {activeCandidate.nearestPwsId && (
            <div className="mt-2.5 flex items-center justify-between gap-2 rounded-xl border border-slate-800 bg-slate-950/70 px-2.5 py-2">
              <div className="min-w-0">
                <div className="text-[10px] text-slate-400">Nearest Registered Utility</div>
                <div className="truncate text-xs font-semibold text-white">
                  {activeCandidate.nearestPwsName || activeCandidate.nearestPwsId}
                </div>
              </div>
              <button
                type="button"
                onClick={() => onInspectPWSID(activeCandidate.nearestPwsId)}
                className="inline-flex shrink-0 items-center gap-1 rounded-lg border border-sky-500/35 bg-sky-500/15 px-2 py-1 text-[10px] font-semibold text-sky-200 hover:bg-sky-500/25"
              >
                <Building2 className="h-3 w-3" />
                Inspect Utility
              </button>
            </div>
          )}
        </div>

        {/* 0.3 m USGS NAIP Aerial Chip + CV Tank/Pad Overlay */}
        <div className="rounded-2xl border border-slate-800 bg-slate-900/75 p-3">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-1.5 text-xs font-semibold text-white">
              <Eye className="h-3.5 w-3.5 text-sky-400" />
              0.3 m USGS NAIP Aerial View
            </div>
            {cv && cv.tank_candidates && cv.tank_candidates.length > 0 && (
              <button
                type="button"
                onClick={() => setShowCvOverlay((v) => !v)}
                className={`rounded-md border px-2 py-0.5 text-[10px] font-semibold ${
                  showCvOverlay
                    ? "border-amber-400/50 bg-amber-500/15 text-amber-200"
                    : "border-slate-700 bg-slate-950 text-slate-400"
                }`}
              >
                {showCvOverlay ? `Tank/Pad Rings (${cv.tank_count})` : "Show CV Rings"}
              </button>
            )}
          </div>
          <div className="relative mt-2 overflow-hidden rounded-xl border border-slate-800 bg-slate-950">
            {naipLoading && (
              <div className="absolute inset-0 z-10 flex items-center justify-center bg-slate-950/75 text-xs text-slate-300">
                <Loader2 className="mr-2 h-4 w-4 animate-spin text-sky-400" />
                Loading 0.3 m NAIP imagery…
              </div>
            )}
            <img
              src={triageCandidateNaipUrl(activeCandidate.candidateId)}
              alt={`USGS NAIP aerial of ${activeCandidate.name}`}
              onLoad={() => setNaipLoading(false)}
              onError={() => setNaipLoading(false)}
              className="block aspect-square w-full object-cover"
            />
            {showCvOverlay && cv && cv.tank_candidates && cv.tank_candidates.length > 0 && (
              <svg
                viewBox="0 0 100 100"
                className="pointer-events-none absolute inset-0 h-full w-full"
              >
                {cv.tank_candidates.map((t, idx) => (
                  <g key={idx}>
                    <circle
                      cx={t.x_pct}
                      cy={t.y_pct}
                      r={Math.max(2.6, Math.min(8, (t.diam_m / Math.max(cv.window_m || 240, 1)) * 100))}
                      fill="rgba(251, 191, 36, 0.14)"
                      stroke="#fbbf24"
                      strokeWidth="0.6"
                    />
                    <text
                      x={t.x_pct + 3.4}
                      y={t.y_pct + 1.1}
                      fill="#fef08a"
                      fontSize="3.1"
                      fontWeight="700"
                      stroke="#090d16"
                      strokeWidth="0.6"
                      paintOrder="stroke"
                    >
                      {t.diam_m.toFixed(1)}m
                    </text>
                  </g>
                ))}
              </svg>
            )}
          </div>
          {cv && (
            <div className="mt-2 flex flex-wrap gap-x-3 gap-y-1 text-[10px] text-slate-400">
              <span>Circular tanks/pads: <strong className="text-amber-300">{cv.tank_count}</strong></span>
              <span>Roofs: <strong className="text-sky-300">{cv.roof_count}</strong></span>
              <span>Impervious: <strong className="text-white">{cv.impervious_pct.toFixed(0)}%</strong></span>
            </div>
          )}
        </div>

        {/* Lightweight Local Review Notes */}
        <details className="rounded-2xl border border-slate-800 bg-slate-900/60 p-3">
          <summary className="cursor-pointer list-none text-xs font-semibold text-slate-300">
            Field Review Note {saved && saved.status !== "Unreviewed" ? `· ${saved.status}` : ""}
          </summary>
          <div className="mt-2.5 space-y-2">
            <select
              value={dispDraftStatus}
              onChange={(e) => setDispDraftStatus(e.target.value)}
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white"
            >
              <option value="Unreviewed">Unreviewed</option>
              <option value="Confirm — Needs Inspection">Confirm — Needs Inspection</option>
              <option value="Confirmed Municipal Tie-In">Confirmed Municipal Tie-In</option>
              <option value="Confirmed Domestic Wells Only">Confirmed Domestic Wells Only</option>
              <option value="False Positive / Non-Potable">False Positive / Non-Potable</option>
            </select>
            <textarea
              rows={2}
              value={dispDraftNote}
              onChange={(e) => setDispDraftNote(e.target.value)}
              placeholder="Optional notes (stored locally in your browser)…"
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-white placeholder:text-slate-500"
            />
            <div className="flex items-center justify-between">
              <button
                type="button"
                onClick={handleSaveDisposition}
                className="inline-flex items-center gap-1.5 rounded-lg bg-sky-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-sky-400"
              >
                <CheckCircle2 className="h-3.5 w-3.5" />
                Save Note
              </button>
              {savedNotice && <span className="text-[11px] text-emerald-300">Saved</span>}
            </div>
          </div>
        </details>
      </div>
    );
  }

  // ==================== CLEAN MAIN LIST VIEW ====================
  return (
    <div className="space-y-3">
      {/* Focused Intro */}
      <div className="rounded-2xl border border-amber-500/30 bg-amber-950/20 p-3">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-1.5 text-xs font-bold text-amber-200">
            <ShieldAlert className="h-4 w-4 text-amber-400" />
            Potential Unregistered Water Systems
          </div>
          {data && filteredCandidates.length > 0 && (
            <button
              type="button"
              onClick={handleExportCSV}
              title="Export filtered sites as CSV"
              className="inline-flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-900 px-2 py-0.5 text-[10px] font-semibold text-slate-300 hover:border-sky-400/50 hover:text-white"
            >
              <Download className="h-3 w-3" />
              CSV
            </button>
          )}
        </div>
        <p className="mt-1 text-[11px] leading-relaxed text-slate-300">
          Areas outside registered SWRCB boundaries that appear to meet California HSC § 116275
          registration thresholds. Click any site on the map or list to highlight its exact area
          polygon and inspect why it was flagged.
        </p>
      </div>

      {/* SWRCB Region Filter Pills */}
      <div className="space-y-1.5">
        <div className="flex flex-wrap gap-1.5">
          <button
            type="button"
            onClick={() => onSelectRegion("ALL")}
            className={`rounded-full border px-2.5 py-1 text-[10px] font-semibold transition ${
              selectedRegion === "ALL"
                ? "border-amber-400/70 bg-amber-500/20 text-amber-200"
                : "border-slate-700/80 bg-slate-900/80 text-slate-300 hover:border-slate-600"
            }`}
          >
            All Covered ({data ? data.summary.unregisteredBucket.toLocaleString() : "…"})
          </button>
          {(data?.regions && data.regions.length > 0
            ? data.regions
            : regionsMeta.map((r) => ({
                code: r.code,
                boardNumber: r.boardNumber,
                shortName: r.shortName,
                displayName: r.displayName,
                candidates: 0,
                high: 0,
              }))
          ).map((r) => (
            <button
              key={r.code}
              type="button"
              onClick={() => onSelectRegion(selectedRegion === r.code ? "ALL" : r.code)}
              className={`rounded-full border px-2.5 py-1 text-[10px] font-semibold transition ${
                selectedRegion === r.code
                  ? "border-amber-400/70 bg-amber-500/20 text-amber-200"
                  : "border-slate-700/80 bg-slate-900/80 text-slate-300 hover:border-slate-600"
              }`}
            >
              R{r.boardNumber} · {r.shortName} ({r.candidates})
            </button>
          ))}
        </div>

        {/* County Selector + Search */}
        <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
          {availableCounties.length > 0 && (
            <select
              value={selectedCounty}
              onChange={(e) => onSelectCounty(e.target.value)}
              aria-label="Filter by county"
              className="w-full rounded-xl border border-slate-700/80 bg-slate-950 px-2.5 py-1.5 text-xs text-white"
            >
              <option value="ALL">
                All Counties ({availableCounties.length})
              </option>
              {availableCounties.map((c) => (
                <option key={c.county} value={c.county}>
                  {c.county} ({c.candidates})
                </option>
              ))}
            </select>
          )}
          <div className="relative">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-500" />
            <input
              type="text"
              value={searchText}
              onChange={(e) => setSearchText(e.target.value)}
              placeholder="Search place, address, APN…"
              className="w-full rounded-xl border border-slate-700/80 bg-slate-950 py-1.5 pl-8 pr-2.5 text-xs text-white placeholder:text-slate-500 focus:border-amber-400/60 focus:outline-none"
            />
          </div>
        </div>
      </div>

      {/* Priority Filter Strip + Boundary Gaps Opt-In */}
      <div className="flex flex-wrap items-center justify-between gap-1.5">
        <div className="flex flex-wrap gap-1">
          {(
            [
              ["all", `All (${tierCounts.total})`],
              ["High", `High (${tierCounts.high})`],
              ["Medium", `Med (${tierCounts.medium})`],
              ["Low", `Low (${tierCounts.low})`],
            ] as const
          ).map(([val, label]) => (
            <button
              key={val}
              type="button"
              onClick={() => setPriorityFilter(val)}
              className={`rounded-full border px-2 py-0.5 text-[10px] font-semibold transition ${
                priorityFilter === val
                  ? val === "High"
                    ? "border-rose-400/70 bg-rose-500/20 text-rose-200"
                    : val === "Medium"
                      ? "border-amber-400/70 bg-amber-500/20 text-amber-200"
                      : "border-sky-400/70 bg-sky-500/20 text-sky-200"
                  : "border-slate-800 bg-slate-900/70 text-slate-400 hover:text-slate-200"
              }`}
            >
              {label}
            </button>
          ))}
        </div>

        <label className="flex cursor-pointer items-center gap-1.5 text-[10px] text-slate-400 hover:text-slate-200">
          <input
            type="checkbox"
            checked={includeBoundaryGaps}
            onChange={onToggleIncludeBoundaryGaps}
            className="h-3 w-3 accent-amber-400"
          />
          <span>Include boundary gaps</span>
        </label>
      </div>

      {error && (
        <div className="rounded-xl border border-rose-500/35 bg-rose-500/10 p-3 text-xs text-rose-200">
          {error}
        </div>
      )}

      {loading && !data && (
        <div className="flex items-center justify-center gap-2 py-8 text-xs text-slate-400">
          <Loader2 className="h-4 w-4 animate-spin text-amber-400" />
          Loading screening results…
        </div>
      )}

      {/* Flagged Sites List */}
      {data && (
        <div className="space-y-1.5">
          {filteredCandidates.length === 0 ? (
            <div className="rounded-xl border border-slate-800 bg-slate-900/60 p-4 text-center text-xs text-slate-400">
              {data.summary.totalCandidates === 0
                ? "Screening across all 43 counties is currently running — sites will appear here automatically once complete."
                : "No potential unregistered sites match the current filters."}
            </div>
          ) : (
            filteredCandidates.slice(0, 200).map((c) => {
              const saved = dispositions[c.candidateId];
              const topReason = c.reasons?.[0] || c.category;
              return (
                <button
                  key={c.candidateId}
                  type="button"
                  onClick={() => onSelectCandidateId(c.candidateId)}
                  className="w-full rounded-xl border border-slate-800/90 bg-slate-900/75 p-2.5 text-left transition hover:border-amber-400/50 hover:bg-slate-900"
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5">
                        <span className={`h-2 w-2 shrink-0 rounded-full ${tierDotClass(c.priorityTier)}`} />
                        <span className="truncate text-xs font-semibold text-white">{c.name}</span>
                      </div>
                      <div className="mt-0.5 truncate text-[10px] text-slate-400">
                        {c.county} · {c.place} · {c.statute.split(":")[0]}
                      </div>
                    </div>
                    <span
                      className={`shrink-0 rounded-full border px-1.5 py-0.5 font-mono text-[10px] font-bold ${tierBadgeClass(
                        c.priorityTier,
                      )}`}
                    >
                      {c.compositeScore}
                    </span>
                  </div>
                  <p className="mt-1.5 line-clamp-2 text-[11px] leading-snug text-slate-300">
                    {topReason}
                  </p>
                  {saved && saved.status !== "Unreviewed" && (
                    <div className="mt-1.5 inline-flex rounded border border-emerald-500/35 bg-emerald-500/10 px-1.5 py-0.5 text-[9px] font-semibold text-emerald-300">
                      {saved.status}
                    </div>
                  )}
                </button>
              );
            })
          )}
        </div>
      )}
    </div>
  );
};
