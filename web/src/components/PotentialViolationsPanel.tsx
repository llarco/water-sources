import React, { useEffect, useMemo, useState } from "react";
import {
  ArrowLeft,
  Building2,
  CheckCircle2,
  Download,
  ExternalLink,
  Eye,
  FileWarning,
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
  selectedCandidateId: string | null;
  triageLayers: TriageLayerVisibility;
  onSelectRegion: (regionCode: string) => void;
  onSelectCounty: (county: string) => void;
  onSelectCandidateId: (id: string | null) => void;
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
  if (tier === "High") return "border-rose-500/40 bg-rose-500/15 text-rose-200";
  if (tier === "Medium") return "border-amber-500/40 bg-amber-500/15 text-amber-200";
  return "border-sky-500/40 bg-sky-500/15 text-sky-200";
}

function riskBadgeClass(risk: string): string {
  const lower = (risk || "").toLowerCase();
  if (lower === "failing" || lower === "at-risk" || lower === "high") {
    return "border-rose-500/40 bg-rose-500/15 text-rose-200";
  }
  if (lower.includes("potentially") || lower === "medium") {
    return "border-amber-500/40 bg-amber-500/15 text-amber-200";
  }
  return "border-slate-700 bg-slate-800/80 text-slate-300";
}

export const PotentialViolationsPanel: React.FC<PotentialViolationsPanelProps> = ({
  data,
  loading,
  error,
  regionsMeta,
  selectedRegion,
  selectedCounty,
  selectedCandidateId,
  triageLayers,
  onSelectRegion,
  onSelectCounty,
  onSelectCandidateId,
  onToggleTriageLayer,
  onFlyTo,
  onInspectPWSID,
}) => {
  const [activeTab, setActiveTab] = useState<"queue" | "failing" | "audit" | "ssws">("queue");
  const [bucketFilter, setBucketFilter] = useState<"all" | "unregistered" | "gap" | "facility" | "census">("all");
  const [priorityFilter, setPriorityFilter] = useState<"all" | "High" | "Medium" | "Low">("all");
  const [searchText, setSearchText] = useState("");
  const [showCvOverlay, setShowCvOverlay] = useState(true);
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

  // Hydrate full candidate detail if selected from map click or not in current filtered slice
  useEffect(() => {
    if (!selectedCandidateId) {
      setHydratedCandidate(null);
      return;
    }
    const existing = dispositions[selectedCandidateId];
    setDispDraftStatus(existing?.status || "Unreviewed");
    setDispDraftNote(existing?.note || "");
    setSavedNotice(false);
    setNaipLoading(true);
    let cancelled = false;
    fetchTriageCandidateDetail(selectedCandidateId)
      .then((detail) => {
        if (!cancelled) setHydratedCandidate(detail);
      })
      .catch(() => {
        // fallback to list copy
      });
    return () => {
      cancelled = true;
    };
  }, [selectedCandidateId]); // eslint-disable-line react-hooks/exhaustive-deps

  const filteredCandidates = useMemo(() => {
    if (!data) return [];
    const q = searchText.trim().toLowerCase();
    return data.candidates.filter((c) => {
      if (bucketFilter === "unregistered" && c.triageBucket !== "Potential Unregistered System") return false;
      if (bucketFilter === "gap" && c.triageBucket !== "SABL Boundary Gap Check") return false;
      if (bucketFilter === "facility" && c.sourceTrack === "Census Residential Cluster") return false;
      if (bucketFilter === "census" && c.sourceTrack !== "Census Residential Cluster") return false;
      if (priorityFilter !== "all" && c.priorityTier !== priorityFilter) return false;
      if (q) {
        const hay = `${c.candidateId} ${c.name} ${c.county} ${c.place} ${c.category} ${c.nearestPwsName} ${(c.sampleAddresses || []).join(" ")} ${(c.useDescriptions || []).join(" ")}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
  }, [data, bucketFilter, priorityFilter, searchText]);

  const filteredFailing = useMemo(() => {
    if (!data) return [];
    const q = searchText.trim().toLowerCase();
    if (!q) return data.failingSystems;
    return data.failingSystems.filter((s) =>
      `${s.pwsid} ${s.name} ${s.county} ${s.saferStatus} ${s.primarySource}`.toLowerCase().includes(q),
    );
  }, [data, searchText]);

  const filteredAudit = useMemo(() => {
    if (!data) return [];
    const q = searchText.trim().toLowerCase();
    if (!q) return data.missingSabl;
    return data.missingSabl.filter((m) =>
      `${m.pwsid} ${m.name} ${m.county} ${m.city} ${m.federalType}`.toLowerCase().includes(q),
    );
  }, [data, searchText]);

  const filteredSSWS = useMemo(() => {
    if (!data) return [];
    const q = searchText.trim().toLowerCase();
    if (!q) return data.ssws;
    return data.ssws.filter((s) =>
      `${s.pwsid} ${s.name} ${s.county} ${s.city} ${s.address} ${s.combinedRisk}`.toLowerCase().includes(q),
    );
  }, [data, searchText]);

  const exportCsv = () => {
    if (!data) return;
    const rows: (string | number)[][] = [
      [
        "Candidate_ID",
        "Rank",
        "County",
        "Region",
        "Priority_Tier",
        "Composite_Score",
        "Triage_Bucket",
        "Source_Track",
        "Name",
        "Place",
        "Statute",
        "Census_HU",
        "Census_Pop",
        "Bldg_SqFt",
        "Nearest_CWS_km",
        "Nearest_CWS",
        "PLSS_GW_Risk",
        "NAIP_CV_Score",
        "NAIP_Tanks",
        "NAIP_Roofs",
        "Sample_Address",
        "APNs",
        "Lat",
        "Lon",
        "Disposition",
        "Inspector_Note",
      ],
    ];
    for (const c of filteredCandidates) {
      const d = dispositions[c.candidateId];
      rows.push([
        c.candidateId,
        c.rank,
        c.county,
        c.regionCode,
        c.priorityTier,
        c.compositeScore,
        c.triageBucket,
        c.sourceTrack,
        c.name,
        c.place,
        c.statute,
        c.hu2020,
        c.pop2020,
        c.totalBldgSqFt,
        c.nearestPwsKm,
        c.nearestPwsName,
        c.plssRisk?.combined_risk || "Not Assessed",
        c.naipCv ? c.naipCv.cv_score : "",
        c.naipCv ? c.naipCv.tank_count : "",
        c.naipCv ? c.naipCv.roof_count : "",
        c.sampleAddresses?.[0] || "",
        (c.apns || []).join("; "),
        c.lat,
        c.lon,
        d?.status || "Unreviewed",
        d?.note || "",
      ]);
    }
    const csv = rows
      .map((r) => r.map((v) => `"${String(v ?? "").replace(/"/g, '""')}"`).join(","))
      .join("\n");
    const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = `ca_water_potential_violations_${(selectedCounty !== "ALL" ? selectedCounty : selectedRegion).toLowerCase()}.csv`;
    a.click();
  };

  if (loading && !data) {
    return (
      <div className="flex items-center justify-center gap-2 py-12 text-xs text-slate-300">
        <Loader2 className="h-4 w-4 animate-spin text-rose-400" />
        <span>Loading regulatory screening across covered SWRCB regions…</span>
      </div>
    );
  }

  if (error) {
    return (
      <div className="rounded-xl border border-rose-500/35 bg-rose-500/10 p-3 text-xs text-rose-200">
        {error}
      </div>
    );
  }

  if (!data) return null;

  const s = data.summary;

  // Candidate Inspector Sub-View
  if (activeCandidate) {
    const cv = activeCandidate.naipCv;
    return (
      <div className="space-y-3">
        <div className="flex items-center justify-between gap-2">
          <button
            type="button"
            onClick={() => onSelectCandidateId(null)}
            className="inline-flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-800/90 px-2.5 py-1.5 text-xs font-medium text-slate-200 hover:bg-slate-700"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            Back to Queue
          </button>
          <span className="font-mono text-[11px] text-slate-400">
            {activeCandidate.candidateId} · #{activeCandidate.rank}
          </span>
        </div>

        <div className="rounded-2xl border border-slate-700/80 bg-slate-900/90 p-3.5">
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0">
              <div className="text-[10px] font-semibold uppercase tracking-wider text-rose-300">
                {activeCandidate.county} COUNTY · {activeCandidate.triageBucket}
              </div>
              <h3 className="mt-0.5 text-sm font-bold text-white">{activeCandidate.name}</h3>
              <div className="mt-0.5 text-xs text-slate-400">
                {activeCandidate.category} · {activeCandidate.place}
              </div>
            </div>
            <div className="shrink-0 text-right">
              <span
                className={`inline-block rounded-full border px-2 py-0.5 text-[10px] font-semibold ${tierBadgeClass(activeCandidate.priorityTier)}`}
              >
                {activeCandidate.priorityTier}
              </span>
              <div className="mt-1 font-mono text-lg font-bold text-white">
                {activeCandidate.compositeScore}
                <span className="text-[10px] font-normal text-slate-400">/100</span>
              </div>
            </div>
          </div>

          <div className="mt-2.5 rounded-xl border border-sky-500/25 bg-sky-500/10 px-2.5 py-2 text-[11px] text-sky-100">
            <div>
              <span className="font-semibold text-sky-300">Statutory Trigger:</span>{" "}
              {activeCandidate.statute}
            </div>
            <div className="mt-0.5 text-slate-300">
              <span className="font-semibold text-sky-300">Track:</span>{" "}
              {activeCandidate.sourceTrack}
            </div>
          </div>

          {/* 0.3 m USGS NAIP Aerial Chip + Tank/Pad Overlay */}
          <div className="mt-3">
            <div className="mb-1.5 flex items-center justify-between gap-2">
              <span className="text-[10px] font-semibold uppercase tracking-wider text-slate-300">
                0.3 m USGS NAIP Aerial Inspection {cv ? `(${cv.window_m} m window)` : ""}
              </span>
              {cv && cv.tank_count > 0 && (
                <label className="inline-flex cursor-pointer items-center gap-1 text-[10px] text-slate-300">
                  <input
                    type="checkbox"
                    checked={showCvOverlay}
                    onChange={(e) => setShowCvOverlay(e.target.checked)}
                    className="h-3 w-3 accent-rose-400"
                  />
                  Tank/Pad Rings
                </label>
              )}
            </div>
            <div className="relative overflow-hidden rounded-xl border border-slate-700/80 bg-slate-950">
              {naipLoading && (
                <div className="flex h-44 items-center justify-center gap-2 text-xs text-slate-400">
                  <Loader2 className="h-4 w-4 animate-spin text-sky-400" />
                  <span>Loading 0.3 m USGS NAIP aerial chip…</span>
                </div>
              )}
              <img
                src={triageCandidateNaipUrl(activeCandidate.candidateId)}
                alt={`0.3 m USGS NAIP aerial imagery of ${activeCandidate.name}`}
                onLoad={() => {
                  setNaipLoading(false);
                  if (!activeCandidate.naipCv) {
                    fetchTriageCandidateDetail(activeCandidate.candidateId)
                      .then(setHydratedCandidate)
                      .catch(() => {});
                  }
                }}
                onError={() => setNaipLoading(false)}
                className={`block w-full object-cover ${naipLoading ? "hidden" : ""}`}
              />
              {!naipLoading &&
                showCvOverlay &&
                cv?.tank_candidates?.map((t, i) => {
                  const sz = Math.max(14, Math.min(34, t.diam_m * 1.4));
                  return (
                    <div
                      key={i}
                      title={`Circular bright tank/pad candidate (~${t.diam_m} m)`}
                      style={{
                        left: `${t.x_pct}%`,
                        top: `${t.y_pct}%`,
                        width: `${sz}px`,
                        height: `${sz}px`,
                        transform: "translate(-50%, -50%)",
                      }}
                      className="pointer-events-none absolute rounded-full border-2 border-rose-400 shadow-[0_0_8px_rgba(244,63,94,0.8)]"
                    />
                  );
                })}
            </div>
            {cv && (
              <div className="mt-1.5 grid grid-cols-4 gap-1 rounded-lg bg-slate-950/70 p-2 text-center text-[10px]">
                <div>
                  <div className="text-slate-400">CV Score</div>
                  <div className="font-mono font-bold text-white">{cv.cv_score}/20</div>
                </div>
                <div>
                  <div className="text-slate-400">Tanks/Pads</div>
                  <div className="font-mono font-bold text-rose-300">{cv.tank_count}</div>
                </div>
                <div>
                  <div className="text-slate-400">Roofs</div>
                  <div className="font-mono font-bold text-sky-300">{cv.roof_count}</div>
                </div>
                <div>
                  <div className="text-slate-400">Impervious</div>
                  <div className="font-mono font-bold text-slate-200">{cv.impervious_pct}%</div>
                </div>
              </div>
            )}
          </div>

          {/* Key Metrics & SB 88 Consolidation */}
          <div className="mt-3 grid grid-cols-2 gap-2 text-[11px]">
            <div className="rounded-xl border border-slate-800 bg-slate-950/60 p-2">
              <div className="text-[10px] text-slate-400">2020 Census HU / Pop</div>
              <div className="mt-0.5 font-semibold text-white">
                {activeCandidate.hu2020 || "—"} HU / {activeCandidate.pop2020 || "—"} pop
              </div>
            </div>
            <div className="rounded-xl border border-slate-800 bg-slate-950/60 p-2">
              <div className="text-[10px] text-slate-400">PLSS Groundwater Risk</div>
              <div className="mt-0.5 font-semibold text-white">
                {activeCandidate.plssRisk?.combined_risk || "Not Assessed"}
                {activeCandidate.plssRisk?.domestic_wells
                  ? ` (${activeCandidate.plssRisk.domestic_wells} wells)`
                  : ""}
              </div>
            </div>
            <div className="col-span-2 rounded-xl border border-slate-800 bg-slate-950/60 p-2">
              <div className="flex items-center justify-between gap-2">
                <div className="min-w-0">
                  <div className="text-[10px] text-slate-400">
                    Nearest Registered CWS (SB 88 Consolidation)
                  </div>
                  <div className="mt-0.5 truncate font-semibold text-white">
                    {activeCandidate.nearestPwsKm} km · {activeCandidate.nearestPwsName || "N/A"}
                  </div>
                </div>
                {activeCandidate.nearestPwsId && (
                  <button
                    type="button"
                    onClick={() => onInspectPWSID(activeCandidate.nearestPwsId)}
                    className="shrink-0 rounded-lg border border-sky-500/40 bg-sky-500/15 px-2 py-1 text-[10px] font-semibold text-sky-200 hover:bg-sky-500/25"
                  >
                    Inspect CWS
                  </button>
                )}
              </div>
            </div>
          </div>

          {/* Parcel / Facility Details */}
          <div className="mt-3 space-y-1 rounded-xl border border-slate-800 bg-slate-950/50 p-2.5 text-[11px] text-slate-300">
            <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-400">
              Parcel &amp; Facility Evidence
            </div>
            {activeCandidate.useDescriptions?.length > 0 && (
              <div>
                <span className="text-slate-400">Use:</span>{" "}
                {activeCandidate.useDescriptions.join("; ")}
              </div>
            )}
            {activeCandidate.sampleAddresses?.length > 0 && (
              <div>
                <span className="text-slate-400">Addresses:</span>{" "}
                {activeCandidate.sampleAddresses.join(" | ")}
              </div>
            )}
            {activeCandidate.apns?.length > 0 && (
              <div>
                <span className="text-slate-400">APNs:</span>{" "}
                <span className="font-mono">{activeCandidate.apns.join(", ")}</span>
              </div>
            )}
            <div className="flex items-center justify-between pt-1">
              <span className="font-mono text-[10px] text-slate-400">
                {activeCandidate.lat.toFixed(5)}, {activeCandidate.lon.toFixed(5)}
              </span>
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => onFlyTo(activeCandidate.lat, activeCandidate.lon, 15.5)}
                  className="inline-flex items-center gap-1 rounded-md border border-slate-700 bg-slate-800 px-2 py-0.5 text-[10px] font-medium text-slate-200 hover:bg-slate-700"
                >
                  <MapPin className="h-3 w-3 text-rose-400" />
                  Zoom Map
                </button>
                {activeCandidate.assrUrl && (
                  <a
                    href={activeCandidate.assrUrl}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex items-center gap-1 rounded-md border border-slate-700 bg-slate-800 px-2 py-0.5 text-[10px] font-medium text-sky-300 hover:bg-slate-700"
                  >
                    Assessor <ExternalLink className="h-2.5 w-2.5" />
                  </a>
                )}
              </div>
            </div>
          </div>

          {/* Auditable Scoring Rationale */}
          <div className="mt-3">
            <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-400">
              Auditable Scoring Rationale
            </div>
            <ul className="mt-1.5 list-disc space-y-1 pl-4 text-[11px] text-slate-300">
              {activeCandidate.reasons.map((r, i) => (
                <li key={i}>{r}</li>
              ))}
              {cv?.cv_signals?.map((sig, i) => (
                <li key={`cv-${i}`} className="text-sky-200">
                  <span className="font-semibold text-sky-400">[NAIP CV]</span> {sig}
                </li>
              ))}
            </ul>
          </div>

          {/* Local Regulator Disposition */}
          <div className="mt-3 rounded-xl border border-slate-800 bg-slate-950/60 p-2.5">
            <div className="mb-1.5 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
              Regulator Triage Disposition (Saved Locally)
            </div>
            <select
              value={dispDraftStatus}
              onChange={(e) => setDispDraftStatus(e.target.value)}
              className="w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-slate-100 outline-none focus:border-sky-400"
            >
              {[
                "Unreviewed",
                "Field Inspection Needed",
                "SABL Boundary Update Only",
                "Verified Individual Domestic Wells",
                "Confirmed Unregistered PWS",
                "Confirmed Unregistered SSWS (LPA)",
              ].map((opt) => (
                <option key={opt} value={opt}>
                  {opt}
                </option>
              ))}
            </select>
            <textarea
              value={dispDraftNote}
              onChange={(e) => setDispDraftNote(e.target.value)}
              rows={2}
              placeholder="Inspector notes (parcel check, well permit lookup, district engineer)…"
              className="mt-1.5 w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-slate-100 placeholder-slate-500 outline-none focus:border-sky-400"
            />
            <button
              type="button"
              onClick={() => {
                const next = {
                  ...dispositions,
                  [activeCandidate.candidateId]: {
                    status: dispDraftStatus,
                    note: dispDraftNote.trim(),
                    updatedAt: new Date().toISOString().slice(0, 10),
                  },
                };
                setDispositions(next);
                saveDispositions(next);
                setSavedNotice(true);
                window.setTimeout(() => setSavedNotice(false), 1400);
              }}
              className="mt-1.5 inline-flex items-center gap-1 rounded-lg bg-sky-500 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:bg-sky-400"
            >
              {savedNotice ? (
                <>
                  <CheckCircle2 className="h-3.5 w-3.5" /> Saved
                </>
              ) : (
                "Save Disposition"
              )}
            </button>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-3">
      {/* Intro & Disclaimer */}
      <div className="rounded-xl border border-rose-500/25 bg-rose-950/20 p-3">
        <div className="flex items-start justify-between gap-2">
          <div>
            <div className="flex items-center gap-1.5 text-xs font-bold text-white">
              <ShieldAlert className="h-4 w-4 text-rose-400" />
              <span>Potential Water System Violations &amp; Screening</span>
            </div>
            <p className="mt-1 text-[11px] leading-relaxed text-slate-300">
              Screens all covered SWRCB regions (43 counties) for{" "}
              <strong className="text-white">potentially unregistered water systems</strong> under
              CA HSC § 116275 (spatial subtraction of SABL, SAFER Layer 24 &amp; SSWS + 0.3 m USGS
              NAIP aerial CV), <strong className="text-white">SAFER Failing/At-Risk</strong>{" "}
              utilities, and <strong className="text-white">SABL registry gaps</strong>.
            </p>
          </div>
        </div>
      </div>

      {/* SWRCB Region Filter Pills */}
      <div>
        <div className="mb-1.5 flex items-center justify-between text-[10px] font-semibold uppercase tracking-wider text-slate-400">
          <span>Filter by SWRCB Region</span>
          {data.counties.length > 0 && (
            <select
              value={selectedCounty}
              onChange={(e) => onSelectCounty(e.target.value)}
              className="rounded-md border border-slate-700 bg-slate-900 px-1.5 py-0.5 text-[10px] font-medium text-slate-200 outline-none"
            >
              <option value="ALL">All Counties ({data.counties.length})</option>
              {data.counties.map((cc) => (
                <option key={cc.county} value={cc.county}>
                  {cc.county} ({cc.candidates} · {cc.high} High)
                </option>
              ))}
            </select>
          )}
        </div>
        <div className="no-scrollbar flex flex-wrap gap-1">
          <button
            type="button"
            onClick={() => {
              onSelectCounty("ALL");
              onSelectRegion("ALL");
            }}
            className={`rounded-full border px-2.5 py-1 text-[10px] font-semibold transition ${
              selectedRegion === "ALL" && selectedCounty === "ALL"
                ? "border-rose-400/70 bg-rose-500/20 text-rose-100"
                : "border-slate-700/80 bg-slate-900/80 text-slate-300 hover:border-slate-600"
            }`}
          >
            All Covered ({data.regions.reduce((acc, r) => acc + r.candidates, 0)})
          </button>
          {data.regions.map((r) => {
            const active = selectedRegion === r.code && selectedCounty === "ALL";
            return (
              <button
                key={r.code}
                type="button"
                onClick={() => {
                  onSelectCounty("ALL");
                  onSelectRegion(active ? "ALL" : r.code);
                  const meta = regionsMeta.find((m) => m.code === r.code);
                  if (!active && meta) {
                    onFlyTo(meta.centerLat, meta.centerLon, meta.defaultZoom);
                  }
                }}
                className={`rounded-full border px-2.5 py-1 text-[10px] font-semibold transition ${
                  active
                    ? "border-rose-400/70 bg-rose-500/20 text-rose-100"
                    : "border-slate-700/80 bg-slate-900/80 text-slate-300 hover:border-slate-600"
                }`}
              >
                R{r.boardNumber} · {r.shortName}{" "}
                <span className="text-slate-400">({r.candidates})</span>
              </button>
            );
          })}
        </div>
      </div>

      {/* KPI Grid */}
      <div className="grid grid-cols-2 gap-2">
        <div className="rounded-xl border border-rose-500/30 bg-slate-900/85 p-2.5">
          <div className="text-[10px] text-slate-400">Flagged Triage Sites</div>
          <div className="mt-0.5 text-base font-bold text-rose-300">
            {s.highPriority} High{" "}
            <span className="text-xs font-medium text-slate-400">/ {s.totalCandidates}</span>
          </div>
          <div className="mt-0.5 text-[10px] text-slate-400">
            {s.unregisteredBucket} unregistered · {s.boundaryGapBucket} SABL gaps
          </div>
        </div>
        <div className="rounded-xl border border-amber-500/30 bg-slate-900/85 p-2.5">
          <div className="text-[10px] text-slate-400">SAFER Failing / At-Risk</div>
          <div className="mt-0.5 text-base font-bold text-amber-300">
            {s.failingPwsCount}{" "}
            <span className="text-xs font-medium text-slate-400">
              failing · {s.atRiskPwsCount} at-risk
            </span>
          </div>
          <div className="mt-0.5 text-[10px] text-slate-400">
            {s.activeSdwisSystems.toLocaleString()} active PWS in scope
          </div>
        </div>
        <div className="rounded-xl border border-slate-800 bg-slate-900/85 p-2.5">
          <div className="text-[10px] text-slate-400">SABL Coverage Gaps</div>
          <div className="mt-0.5 text-base font-bold text-amber-200">
            {s.sdwisMissingSabl.toLocaleString()}
          </div>
          <div className="mt-0.5 text-[10px] text-slate-400">
            Active SDWIS missing SABL polygons
          </div>
        </div>
        <div className="rounded-xl border border-slate-800 bg-slate-900/85 p-2.5">
          <div className="text-[10px] text-slate-400">State Small (LPA)</div>
          <div className="mt-0.5 text-base font-bold text-teal-300">
            {s.stateSmallSystems.toLocaleString()}
          </div>
          <div className="mt-0.5 text-[10px] text-slate-400">
            {s.plssAtRiskSections.toLocaleString()} PLSS at-risk sections
          </div>
        </div>
      </div>

      {/* Overlay Layer Quick Toggles */}
      <div className="flex flex-wrap items-center gap-1.5 rounded-xl border border-slate-800 bg-slate-950/60 px-2.5 py-2 text-[10px]">
        <Layers className="h-3.5 w-3.5 text-slate-400" />
        {(
          [
            ["candidates", "Flagged Sites", "bg-rose-400"],
            ["saferRisk", "SAFER Failing/At-Risk", "bg-amber-400"],
            ["ssws", "State Small (SSWS)", "bg-teal-400"],
            ["plssRisk", "PLSS GW Risk", "bg-orange-400"],
          ] as const
        ).map(([key, label, dot]) => (
          <button
            key={key}
            type="button"
            onClick={() => onToggleTriageLayer(key)}
            className={`inline-flex items-center gap-1 rounded-full border px-2 py-0.5 font-medium transition ${
              triageLayers[key]
                ? "border-slate-600 bg-slate-800 text-slate-100"
                : "border-slate-800 bg-slate-950 text-slate-500"
            }`}
          >
            <span className={`h-2 w-2 rounded-full ${triageLayers[key] ? dot : "bg-slate-700"}`} />
            {label}
          </button>
        ))}
      </div>

      {/* Sub-Tabs */}
      <div className="grid grid-cols-4 gap-1 rounded-xl border border-slate-800 bg-slate-950/70 p-1 text-[11px]">
        {(
          [
            ["queue", `Queue (${s.totalCandidates})`],
            ["failing", `SAFER (${s.failingPwsCount + s.atRiskPwsCount})`],
            ["audit", `No SABL (${s.sdwisMissingSabl})`],
            ["ssws", `SSWS (${s.stateSmallSystems})`],
          ] as const
        ).map(([key, label]) => (
          <button
            key={key}
            type="button"
            onClick={() => setActiveTab(key)}
            className={`rounded-lg px-1.5 py-1.5 font-semibold transition ${
              activeTab === key
                ? "bg-rose-500/20 text-rose-200 border border-rose-500/40"
                : "text-slate-400 hover:text-slate-200"
            }`}
          >
            {label}
          </button>
        ))}
      </div>

      {/* Search + Export */}
      <div className="flex items-center gap-1.5">
        <div className="relative flex-1">
          <Search className="pointer-events-none absolute left-2.5 top-2.5 h-3.5 w-3.5 text-slate-400" />
          <input
            type="search"
            value={searchText}
            onChange={(e) => setSearchText(e.target.value)}
            placeholder="Filter by address, county, marina, school, PWSID…"
            className="w-full rounded-lg border border-slate-700/80 bg-slate-900/90 py-1.5 pl-8 pr-3 text-xs text-slate-100 placeholder-slate-500 outline-none focus:border-sky-400"
          />
        </div>
        {activeTab === "queue" && filteredCandidates.length > 0 && (
          <button
            type="button"
            onClick={exportCsv}
            title="Export filtered screening queue as CSV"
            className="inline-flex shrink-0 items-center gap-1 rounded-lg border border-slate-700 bg-slate-800 px-2.5 py-1.5 text-[11px] font-medium text-slate-200 hover:bg-slate-700"
          >
            <Download className="h-3.5 w-3.5 text-sky-400" />
            CSV
          </button>
        )}
      </div>

      {/* TAB 1: Screening Queue */}
      {activeTab === "queue" && (
        <div className="space-y-2">
          <div className="flex flex-wrap gap-1">
            {(
              [
                ["all", "All Buckets"],
                ["unregistered", "Unregistered"],
                ["gap", "SABL Gaps"],
                ["facility", "Facilities"],
                ["census", "Census Clusters"],
              ] as const
            ).map(([k, lbl]) => (
              <button
                key={k}
                type="button"
                onClick={() => setBucketFilter(k)}
                className={`rounded-full border px-2 py-0.5 text-[10px] font-medium ${
                  bucketFilter === k
                    ? "border-sky-400/60 bg-sky-500/20 text-sky-200"
                    : "border-slate-800 bg-slate-900 text-slate-400"
                }`}
              >
                {lbl}
              </button>
            ))}
          </div>
          <div className="flex flex-wrap gap-1">
            {(["all", "High", "Medium", "Low"] as const).map((p) => (
              <button
                key={p}
                type="button"
                onClick={() => setPriorityFilter(p)}
                className={`rounded-full border px-2 py-0.5 text-[10px] font-medium ${
                  priorityFilter === p
                    ? "border-rose-400/60 bg-rose-500/20 text-rose-200"
                    : "border-slate-800 bg-slate-900 text-slate-400"
                }`}
              >
                {p === "all" ? "All Priorities" : `${p} Priority`}
              </button>
            ))}
          </div>

          {filteredCandidates.length === 0 ? (
            <div className="rounded-xl border border-slate-800 bg-slate-900/60 p-4 text-center text-xs text-slate-400">
              {s.totalCandidates === 0
                ? "Screening candidates are still being computed for this region — check back shortly."
                : "No flagged sites match the active filters."}
            </div>
          ) : (
            <div className="space-y-1.5">
              {filteredCandidates.slice(0, 120).map((c) => {
                const disp = dispositions[c.candidateId]?.status;
                return (
                  <button
                    key={c.candidateId}
                    type="button"
                    onClick={() => {
                      onSelectCandidateId(c.candidateId);
                      onFlyTo(c.lat, c.lon, 15.2);
                    }}
                    className="w-full rounded-xl border border-slate-800 bg-slate-900/80 p-2.5 text-left transition hover:border-rose-400/50 hover:bg-slate-800/80"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="truncate text-xs font-semibold text-white">{c.name}</div>
                        <div className="mt-0.5 truncate text-[11px] text-slate-400">
                          {c.category} · {c.place} ({c.county})
                        </div>
                      </div>
                      <div className="flex shrink-0 items-center gap-1">
                        <span
                          className={`rounded-full border px-1.5 py-0.5 text-[10px] font-semibold ${tierBadgeClass(c.priorityTier)}`}
                        >
                          {c.priorityTier}
                        </span>
                        <span className="rounded-md bg-slate-800 px-1.5 py-0.5 font-mono text-[10px] text-slate-200">
                          {c.compositeScore}
                        </span>
                      </div>
                    </div>
                    <div className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[10px] text-slate-400">
                      <span>{c.statute.split(":")[0]}</span>
                      {c.hu2020 > 0 && (
                        <span>
                          · {c.hu2020} HU / {c.pop2020} pop
                        </span>
                      )}
                      {c.totalBldgSqFt > 0 && (
                        <span>· {c.totalBldgSqFt.toLocaleString()} sq ft</span>
                      )}
                      <span>· GW: {c.plssRisk?.combined_risk || "Not Assessed"}</span>
                      {c.naipCv && (
                        <span className="text-sky-300">
                          · NAIP: {c.naipCv.tank_count} tanks, {c.naipCv.roof_count} roofs
                        </span>
                      )}
                      {disp && disp !== "Unreviewed" && (
                        <span className="rounded bg-emerald-500/15 px-1.5 py-0.5 text-emerald-300">
                          {disp}
                        </span>
                      )}
                    </div>
                  </button>
                );
              })}
              {filteredCandidates.length > 120 && (
                <div className="py-1 text-center text-[10px] text-slate-500">
                  Showing top 120 of {filteredCandidates.length} filtered sites (use County filter or
                  CSV export for all)
                </div>
              )}
            </div>
          )}
        </div>
      )}

      {/* TAB 2: SAFER Failing / At-Risk Registered Systems */}
      {activeTab === "failing" && (
        <div className="space-y-1.5">
          {filteredFailing.map((fs) => (
            <div
              key={fs.pwsid}
              className="rounded-xl border border-slate-800 bg-slate-900/80 p-2.5 text-xs"
            >
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="truncate font-semibold text-white">{fs.name}</div>
                  <div className="mt-0.5 text-[11px] text-slate-400">
                    {fs.pwsid} · {fs.county} · {fs.federalType}
                  </div>
                </div>
                <span
                  className={`shrink-0 rounded-full border px-2 py-0.5 text-[10px] font-semibold ${riskBadgeClass(fs.saferStatus)}`}
                >
                  {fs.saferStatus}
                </span>
              </div>
              <div className="mt-1.5 flex items-center justify-between gap-2 text-[10px] text-slate-400">
                <span>
                  Pop {fs.population.toLocaleString()} · {fs.connections.toLocaleString()} conn
                </span>
                <div className="flex items-center gap-1.5">
                  {fs.lat && fs.lon && (
                    <button
                      type="button"
                      onClick={() => onFlyTo(fs.lat!, fs.lon!, 13)}
                      className="rounded-md border border-slate-700 bg-slate-800 px-2 py-0.5 text-[10px] text-slate-200 hover:bg-slate-700"
                    >
                      Locate
                    </button>
                  )}
                  <button
                    type="button"
                    onClick={() => onInspectPWSID(fs.pwsid)}
                    className="inline-flex items-center gap-1 rounded-md border border-sky-500/40 bg-sky-500/15 px-2 py-0.5 text-[10px] font-semibold text-sky-200 hover:bg-sky-500/25"
                  >
                    <Eye className="h-3 w-3" />
                    Supply Chain
                  </button>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* TAB 3: SABL Registry Audit (Active SDWIS Missing SABL Polygons) */}
      {activeTab === "audit" && (
        <div className="space-y-1.5">
          <div className="rounded-xl border border-amber-500/25 bg-amber-950/20 p-2.5 text-[11px] text-amber-100/90">
            <div className="flex items-center gap-1.5 font-semibold text-amber-300">
              <FileWarning className="h-3.5 w-3.5" />
              Active SWRCB SDWIS Systems Missing SABL Polygons
            </div>
            <p className="mt-0.5 text-[10px] text-slate-300">
              Formally registered systems lacking a boundary polygon in SWRCB SABL. Reconciling
              these via SAFER Layer 24 coordinates prevents false-positive unregistered flags.
            </p>
          </div>
          {filteredAudit.map((m) => (
            <div
              key={m.pwsid}
              className="rounded-xl border border-slate-800 bg-slate-900/80 p-2.5 text-xs"
            >
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="truncate font-semibold text-white">{m.name}</div>
                  <div className="mt-0.5 text-[10px] text-slate-400">
                    {m.county} · {m.federalType || "PWS"} · Pop {m.population.toLocaleString()} ·{" "}
                    {m.connections.toLocaleString()} conn
                  </div>
                </div>
                <span className="shrink-0 rounded-md border border-amber-500/35 bg-amber-500/15 px-1.5 py-0.5 font-mono text-[10px] text-amber-200">
                  {m.pwsid}
                </span>
              </div>
              <div className="mt-1.5 flex items-center justify-between gap-2 text-[10px] text-slate-400">
                <span>SAFER Geom: {m.saferGeomSource}</span>
                <div className="flex items-center gap-1.5">
                  {m.lat && m.lon && (
                    <button
                      type="button"
                      onClick={() => onFlyTo(m.lat!, m.lon!, 14)}
                      className="rounded-md border border-slate-700 bg-slate-800 px-2 py-0.5 text-[10px] text-slate-200 hover:bg-slate-700"
                    >
                      Locate
                    </button>
                  )}
                  <button
                    type="button"
                    onClick={() => onInspectPWSID(m.pwsid)}
                    className="rounded-md border border-sky-500/40 bg-sky-500/15 px-2 py-0.5 text-[10px] font-semibold text-sky-200 hover:bg-sky-500/25"
                  >
                    Details
                  </button>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* TAB 4: State Small Water Systems (SSWS — County LPA) */}
      {activeTab === "ssws" && (
        <div className="space-y-1.5">
          {filteredSSWS.map((ss) => (
            <button
              key={ss.pwsid}
              type="button"
              onClick={() => onFlyTo(ss.lat, ss.lon, 15)}
              className="w-full rounded-xl border border-slate-800 bg-slate-900/80 p-2.5 text-left text-xs transition hover:border-teal-400/50 hover:bg-slate-800/80"
            >
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5 font-semibold text-white">
                    <Building2 className="h-3.5 w-3.5 shrink-0 text-teal-400" />
                    <span className="truncate">{ss.name}</span>
                  </div>
                  <div className="mt-0.5 text-[10px] text-slate-400">
                    {ss.county} · {ss.connections} conn · {ss.city || ss.address || ss.pwsid}
                  </div>
                </div>
                <span
                  className={`shrink-0 rounded-full border px-2 py-0.5 text-[10px] font-semibold ${riskBadgeClass(ss.combinedRisk)}`}
                >
                  {ss.combinedRisk || "Not Assessed"}
                </span>
              </div>
            </button>
          ))}
        </div>
      )}
    </div>
  );
};
