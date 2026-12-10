import React, { useState } from "react";
import { safeHttpUrl } from "../utils/url";
import {
  AlertTriangle,
  ArrowDown,
  Building2,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Droplets,
  ExternalLink,
  Factory,
  FileText,
  FlaskConical,
  Info,
  Layers,
  MapPin,
  Scale,
  ShieldCheck,
  Waves,
} from "lucide-react";
import type {
  EnvironmentalContext,
  FacilityDetail,
  GroundwaterBasinInfo,
  LegalWaterRecord,
  LookupResponse,
  NearbyEnvironmentalSite,
  ProductionSlice,
  SAFERRiskProfile,
  SelectedMapItem,
  WaterQualitySample,
  WaterSystemDetail,
} from "../types/water";

interface SupplyChainPanelProps {
  lookup: LookupResponse;
  onSelectPWSID: (pwsid: string) => void;
  onFlyTo: (lat: number, lon: number, zoom?: number) => void;
  onSelectItem: (item: SelectedMapItem) => void;
  onFitSupplyChain: () => void;
}

const SOURCE_COLORS: Record<string, string> = {
  SW: "bg-sky-400",
  GW: "bg-teal-400",
  PW: "bg-violet-400",
  RW: "bg-emerald-400",
  Purchased: "bg-violet-400",
};

function productionColor(typeCode: string, typeName: string): string {
  const upper = `${typeCode} ${typeName}`.toUpperCase();
  if (upper.includes("PURCHASE") || typeCode === "PW") return "bg-violet-400";
  if (upper.includes("SURFACE") || typeCode === "SW") return "bg-sky-400";
  if (upper.includes("GROUND") || typeCode === "GW") return "bg-teal-400";
  if (upper.includes("RECYC") || typeCode === "RW") return "bg-emerald-400";
  return SOURCE_COLORS[typeCode] ?? "bg-amber-400";
}

function fmtNum(n: number): string {
  if (!n) return "0";
  return n.toLocaleString("en-US");
}

function fmtGallons(g: number): string {
  if (g >= 1e9) return `${(g / 1e9).toFixed(2)}B gal`;
  if (g >= 1e6) return `${(g / 1e6).toFixed(1)}M gal`;
  if (g >= 1e3) return `${(g / 1e3).toFixed(0)}k gal`;
  return `${Math.round(g)} gal`;
}

function groupFacilities(facs: FacilityDetail[]) {
  const treatmentPlants = facs.filter((f) => f.typeCode === "TP");
  const surfaceSources = facs.filter((f) => f.typeCode === "IN" || f.typeCode === "RS" || f.typeCode === "SP");
  const wells = facs.filter((f) => f.typeCode === "WL" || f.typeCode === "IG");
  const connections = facs.filter((f) => f.typeCode === "CC");
  return { treatmentPlants, surfaceSources, wells, connections };
}

function riskBadgeClass(level?: string): string {
  const u = (level ?? "").toUpperCase();
  if (u === "HIGH") return "border-rose-500/40 bg-rose-500/15 text-rose-200";
  if (u === "MEDIUM") return "border-amber-500/40 bg-amber-500/15 text-amber-200";
  if (u === "LOW") return "border-sky-500/30 bg-sky-500/10 text-sky-200";
  return "border-emerald-500/30 bg-emerald-500/10 text-emerald-300";
}

function groupProductionByYear(slices: ProductionSlice[]): { year: number; items: ProductionSlice[] }[] {
  const byYear = new Map<number, ProductionSlice[]>();
  for (const s of slices) {
    const arr = byYear.get(s.year) ?? [];
    arr.push(s);
    byYear.set(s.year, arr);
  }
  return Array.from(byYear.entries())
    .sort((a, b) => b[0] - a[0])
    .map(([year, items]) => ({ year, items }));
}

const QualitySamplesBox: React.FC<{ samples: WaterQualitySample[] }> = ({ samples }) => {
  const [expanded, setExpanded] = useState(true);
  if (!samples || samples.length === 0) return null;
  return (
    <div className="mt-3 rounded-xl border border-slate-800 bg-slate-950/55 p-2.5">
      <button
        type="button"
        onClick={() => setExpanded((v) => !v)}
        className="flex min-h-[36px] w-full select-none items-center justify-between rounded-lg py-1 text-left text-[10px] font-semibold uppercase tracking-wider text-sky-300 active:bg-slate-800/70"
      >
        <span className="flex items-center gap-1.5">
          <FlaskConical className="h-3.5 w-3.5 text-sky-400" />
          Tap Water Quality Lab Results ({samples.length})
        </span>
        {expanded ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
      </button>
      {expanded && (
        <div className="mt-2 space-y-1.5">
          {samples.map((s) => {
            const valLabel =
              s.resultText
                ? s.resultText
                : s.resultValue !== undefined
                  ? `${Number(s.resultValue.toFixed(2))} ${s.unit ?? ""}`.trim()
                  : "—";
            return (
              <div
                key={`${s.analyteCode}-${s.source}`}
                className="rounded-lg border border-slate-800/80 bg-slate-900/60 px-2 py-1.5 text-[11px]"
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-medium text-slate-200">{s.analyteName}</span>
                  <span className="shrink-0 font-mono text-[11px] font-semibold text-white">
                    {valLabel}
                  </span>
                </div>
                {(s.mclValue !== undefined || s.phgValue !== undefined) && (
                  <div className="mt-0.5 flex flex-wrap items-center justify-between gap-1 text-[10px]">
                    <span className="text-slate-400">
                      {s.mclValue !== undefined ? `CA MCL/AL: ${s.mclValue} ${s.unit ?? ""}` : ""}
                      {s.mclValue !== undefined && s.phgValue !== undefined ? " · " : ""}
                      {s.phgValue !== undefined ? `OEHHA PHG: ${s.phgValue} ${s.unit ?? ""}` : ""}
                    </span>
                    <span
                      className={`rounded-full px-1.5 py-0.5 text-[9px] font-semibold ${
                        s.exceedsMcl
                          ? "bg-rose-500/20 text-rose-300"
                          : s.exceedsPhg
                            ? "bg-amber-500/15 text-amber-300"
                            : "bg-emerald-500/15 text-emerald-300"
                      }`}
                    >
                      {s.exceedsMcl
                        ? "Above MCL"
                        : s.exceedsPhg
                          ? "Below MCL · Above PHG"
                          : "Below PHG & MCL"}
                    </span>
                  </div>
                )}
              </div>
            );
          })}
          <div className="text-[10px] text-slate-500">
            Sources: EPA SDWIS Lead &amp; Copper Rule (90th percentile) &amp; Agency Annual CCRs vs. CA MCL &amp; OEHHA Public Health Goals.
          </div>
        </div>
      )}
    </div>
  );
};

const SAFERRiskStrip: React.FC<{ risk: SAFERRiskProfile }> = ({ risk }) => {
  const pills = [
    { label: "Water Quality", val: risk.waterQualityRisk },
    { label: "Affordability", val: risk.affordabilityRisk },
    { label: "Drought", val: risk.droughtRisk },
    { label: "TMF Capacity", val: risk.tmfRisk },
  ].filter((p) => p.val && p.val !== "Not Assessed");

  if (pills.length === 0 && risk.calEnviroScreenScore === undefined) return null;
  return (
    <div className="mt-2.5 rounded-xl border border-slate-800 bg-slate-950/50 p-2.5">
      <div className="flex items-center justify-between text-[10px] font-semibold uppercase tracking-wider text-slate-400">
        <span>SWRCB SAFER Risk Assessment</span>
        {risk.economicStatus && <span className="text-slate-300">{risk.economicStatus}</span>}
      </div>
      <div className="mt-1.5 flex flex-wrap gap-1.5">
        {pills.map((p) => (
          <span
            key={p.label}
            className={`rounded-full border px-2 py-0.5 text-[10px] font-medium ${riskBadgeClass(p.val)}`}
          >
            {p.label}: {p.val}
          </span>
        ))}
        {risk.overdraftedBasinRisk && risk.overdraftedBasinRisk !== "NONE" && (
          <span className={`rounded-full border px-2 py-0.5 text-[10px] font-medium ${riskBadgeClass(risk.overdraftedBasinRisk)}`}>
            Overdrafted Basin: {risk.overdraftedBasinRisk}
          </span>
        )}
        {risk.calEnviroScreenScore !== undefined && (
          <span className="rounded-full border border-slate-700 bg-slate-900 px-2 py-0.5 font-mono text-[10px] text-slate-300">
            CalEnviroScreen: {risk.calEnviroScreenScore.toFixed(1)}
          </span>
        )}
      </div>
    </div>
  );
};

const LegalAndAcademicCard: React.FC<{
  basin?: GroundwaterBasinInfo;
  records?: LegalWaterRecord[];
}> = ({ basin, records }) => {
  const [open, setOpen] = useState(true);
  if (!basin && (!records || records.length === 0)) return null;

  const catBadge = (cat: string) => {
    switch (cat) {
      case "water_right":
        return { label: "Water Right (eWRIMS)", cls: "bg-sky-500/15 text-sky-300 border-sky-500/30" };
      case "court_order":
        return { label: "Court Ruling", cls: "bg-violet-500/15 text-violet-300 border-violet-500/30" };
      case "swrcb_order":
        return { label: "SWRCB Order / SGMA", cls: "bg-amber-500/15 text-amber-300 border-amber-500/30" };
      case "ferc_relicensing":
        return { label: "FERC Docket", cls: "bg-cyan-500/15 text-cyan-300 border-cyan-500/30" };
      case "superfund_rod":
        return { label: "EPA Superfund ROD", cls: "bg-rose-500/15 text-rose-300 border-rose-500/30" };
      default:
        return { label: "Academic Study", cls: "bg-emerald-500/15 text-emerald-300 border-emerald-500/30" };
    }
  };

  return (
    <div className="rounded-2xl border border-slate-800 bg-slate-900/75 p-3">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="flex min-h-[36px] w-full select-none items-center justify-between rounded-lg py-1 text-left active:bg-slate-800/70"
      >
        <span className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-slate-200">
          <Scale className="h-3.5 w-3.5 text-violet-400" />
          Water Rights, SGMA Basin, Court Orders &amp; Research
        </span>
        {open ? <ChevronDown className="h-3.5 w-3.5 text-slate-400" /> : <ChevronRight className="h-3.5 w-3.5 text-slate-400" />}
      </button>

      {open && (
        <div className="mt-2.5 space-y-2.5">
          {basin && (
            <div className="rounded-xl border border-teal-500/30 bg-teal-500/10 p-2.5">
              <div className="flex flex-wrap items-center justify-between gap-1">
                <div className="text-[10px] font-semibold uppercase tracking-wider text-teal-300">
                  Underlying CA DWR B118 Groundwater Basin ({basin.basinNumber})
                </div>
                <div className="flex flex-wrap gap-1">
                  {basin.sgmaPriority && (
                    <span className="rounded-full bg-slate-900/80 px-2 py-0.5 text-[10px] font-medium text-slate-200">
                      SGMA: {basin.sgmaPriority} Priority
                    </span>
                  )}
                  {basin.criticallyOverdrafted && (
                    <span className="rounded-full bg-rose-500/20 px-2 py-0.5 text-[10px] font-semibold text-rose-300">
                      Critically Overdrafted
                    </span>
                  )}
                  {basin.isAdjudicated && (
                    <span className="rounded-full bg-violet-500/20 px-2 py-0.5 text-[10px] font-semibold text-violet-200">
                      Court-Adjudicated
                    </span>
                  )}
                </div>
              </div>
              <div className="mt-1 text-xs font-bold text-white">
                {basin.basinName}
                {basin.subbasinName && basin.subbasinName !== basin.basinName ? ` — ${basin.subbasinName}` : ""}
              </div>
              {basin.legalNotes && (
                <p className="mt-1 text-[11px] leading-relaxed text-slate-300">{basin.legalNotes}</p>
              )}
            </div>
          )}

          {records && records.length > 0 && (
            <div className="space-y-1.5">
              {records.map((rec) => {
                const badge = catBadge(rec.category);
                return (
                  <div
                    key={rec.recordKey}
                    className="rounded-xl border border-slate-800 bg-slate-950/60 p-2.5"
                  >
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className={`rounded-full border px-2 py-0.5 text-[9px] font-semibold uppercase ${badge.cls}`}>
                        {badge.label}
                      </span>
                      {rec.year && <span className="font-mono text-[10px] text-slate-400">{rec.year}</span>}
                      {rec.faceValueAf && rec.faceValueAf > 0 ? (
                        <span className="font-mono text-[10px] text-sky-300">
                          {rec.faceValueAf.toLocaleString()} AF/yr
                        </span>
                      ) : null}
                    </div>
                    <div className="mt-1 flex items-start justify-between gap-2">
                      <div className="text-xs font-semibold text-white">{rec.title}</div>
                      {safeHttpUrl(rec.url) && (
                        <a
                          href={safeHttpUrl(rec.url)}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="shrink-0 rounded-md p-1 text-sky-400 hover:bg-slate-800"
                          title="Open source document"
                        >
                          <ExternalLink className="h-3 w-3" />
                        </a>
                      )}
                    </div>
                    <div className="text-[10px] text-slate-400">
                      {rec.authority}
                      {rec.citation ? ` · ${rec.citation}` : ""}
                    </div>
                    <p className="mt-1 text-[11px] leading-relaxed text-slate-300">{rec.summary}</p>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      )}
    </div>
  );
};

const SystemCard: React.FC<{
  system: WaterSystemDetail;
  onFlyTo: (lat: number, lon: number, zoom?: number) => void;
  onSelectFeatureSlug: (slug: string) => void;
}> = ({ system, onFlyTo, onSelectFeatureSlug }) => {
  const [showAllFacilities, setShowAllFacilities] = useState(system.depth === 0);
  const { treatmentPlants, surfaceSources, wells } = groupFacilities(system.facilities);
  const isRetailer = system.depth === 0;
  const activeViolations = system.violations.filter((v) => v.isHealthBased);

  return (
    <div
      className={`rounded-2xl border p-3.5 transition ${
        isRetailer
          ? "border-emerald-500/35 bg-slate-900/90"
          : "border-sky-500/30 bg-slate-900/80"
      }`}
    >
      {/* Header */}
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-1.5">
            <span
              className={`rounded-full px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wider ${
                isRetailer
                  ? "bg-emerald-500/15 text-emerald-300 border border-emerald-500/30"
                  : "bg-sky-500/15 text-sky-300 border border-sky-500/30"
              }`}
            >
              {isRetailer ? "Your Water Utility" : "Upstream Wholesaler"}
            </span>
            <span className="font-mono text-[10px] text-slate-400">{system.pwsid}</span>
            {system.saferStatus && (
              <span
                className={`rounded-full px-2 py-0.5 text-[10px] font-medium ${
                  system.saferStatus.toLowerCase().includes("not at-risk") ||
                  system.saferStatus.toLowerCase().includes("not at risk")
                    ? "bg-emerald-500/10 text-emerald-300"
                    : system.saferStatus.toLowerCase().includes("fail")
                      ? "bg-rose-500/15 text-rose-300"
                      : "bg-amber-500/15 text-amber-300"
                }`}
              >
                SAFER: {system.saferStatus}
              </span>
            )}
          </div>
          <h3 className="mt-1.5 text-sm font-bold leading-snug text-white">
            {system.name}
          </h3>
          <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px] text-slate-400">
            <span>{[system.county, system.regulatingAgency].filter(Boolean).join(" · ")}</span>
            {system.swrcbRegionName && (
              <span className="rounded-md border border-sky-500/25 bg-sky-500/10 px-1.5 py-0.5 text-[10px] font-medium text-sky-300">
                {system.swrcbRegionName}
              </span>
            )}
          </div>
        </div>
      </div>

      {/* Key metrics strip */}
      <div className="mt-3 grid grid-cols-3 gap-1.5 rounded-xl bg-slate-950/60 p-2 text-center">
        <div>
          <div className="text-[10px] text-slate-400">Population</div>
          <div className="text-xs font-semibold text-slate-100">
            {system.population > 0 ? fmtNum(system.population) : "—"}
          </div>
        </div>
        <div>
          <div className="text-[10px] text-slate-400">Connections</div>
          <div className="text-xs font-semibold text-slate-100">
            {system.serviceConnections > 0 ? fmtNum(system.serviceConnections) : "—"}
          </div>
        </div>
        <div>
          <div className="text-[10px] text-slate-400">Primary Source</div>
          <div className="truncate text-xs font-semibold text-sky-300" title={system.primarySourceName}>
            {system.primarySourceName || system.primarySourceCode || "—"}
          </div>
        </div>
      </div>

      {/* Plain-English overview */}
      {system.summary && (
        <p className="mt-2.5 text-xs leading-relaxed text-slate-300">{system.summary}</p>
      )}

      {/* SWRCB EAR Annual Supply Mix + Multi-Year Drought Trend */}
      {system.production.length > 0 && (() => {
        const historySource =
          system.productionHistory && system.productionHistory.length > 0
            ? system.productionHistory
            : system.production;
        const byYear = groupProductionByYear(historySource);
        const latest = byYear[0];
        const latestVisible = latest.items.filter((p) => p.sharePercent >= 0.05);
        const displayLatest = latestVisible.length > 0 ? latestVisible : latest.items;
        return (
          <div className="mt-3 rounded-xl border border-slate-800 bg-slate-950/50 p-2.5">
            <div className="flex items-center justify-between text-[10px] font-semibold uppercase tracking-wider text-slate-400">
              <span>SWRCB EAR Supply Mix ({latest.year})</span>
              <span>Annual Reported</span>
            </div>
            <div className="mt-2 flex h-2.5 w-full overflow-hidden rounded-full bg-slate-800">
              {displayLatest.map((p) => (
                <div
                  key={`${p.year}-${p.typeCode}`}
                  style={{ width: `${Math.max(p.sharePercent, 1.5)}%` }}
                  className={productionColor(p.typeCode, p.typeName)}
                  title={`${p.typeName || p.typeCode}: ${p.sharePercent.toFixed(1)}%`}
                />
              ))}
            </div>
            <div className="mt-2 space-y-1">
              {displayLatest.map((p) => (
                <div
                  key={`${p.year}-${p.typeCode}`}
                  className="flex items-center justify-between gap-2 text-[11px]"
                >
                  <div className="flex min-w-0 items-center gap-1.5 text-slate-300">
                    <span
                      className={`h-2 w-2 shrink-0 rounded-full ${productionColor(p.typeCode, p.typeName)}`}
                    />
                    <span className="truncate">{p.typeName || p.typeCode}</span>
                  </div>
                  <div className="shrink-0 font-mono text-[11px] text-slate-200">
                    {p.sharePercent.toFixed(1)}%{" "}
                    <span className="text-slate-500">({fmtGallons(p.quantityGallons)})</span>
                  </div>
                </div>
              ))}
            </div>

            {byYear.length > 1 && (
              <div className="mt-2.5 border-t border-slate-800/80 pt-2">
                <div className="mb-1.5 flex items-center justify-between text-[10px] font-medium text-slate-400">
                  <span>Multi-Year Source Trend ({byYear[byYear.length - 1].year}–{latest.year})</span>
                  <span>Top source %</span>
                </div>
                <div className="space-y-1">
                  {byYear.slice(0, 6).reverse().map((yr) => {
                    const top = yr.items[0];
                    return (
                      <div key={yr.year} className="flex items-center gap-2">
                        <span className="w-8 shrink-0 font-mono text-[10px] text-slate-400">{yr.year}</span>
                        <div className="flex h-2 flex-1 overflow-hidden rounded-full bg-slate-800">
                          {yr.items
                            .filter((p) => p.sharePercent >= 0.5)
                            .map((p) => (
                              <div
                                key={`${yr.year}-${p.typeCode}`}
                                style={{ width: `${Math.max(p.sharePercent, 1.5)}%` }}
                                className={productionColor(p.typeCode, p.typeName)}
                                title={`${yr.year} ${p.typeName || p.typeCode}: ${p.sharePercent.toFixed(1)}%`}
                              />
                            ))}
                        </div>
                        <span className="w-10 shrink-0 text-right font-mono text-[10px] text-slate-300">
                          {top ? `${Math.round(top.sharePercent)}%` : "—"}
                        </span>
                      </div>
                    );
                  })}
                </div>
              </div>
            )}
          </div>
        );
      })()}

      {/* SWRCB SAFER 2026 Multi-Factor Risk Breakdown */}
      {system.saferRisk && <SAFERRiskStrip risk={system.saferRisk} />}

      {/* Measured Tap Water Quality Lab Results vs CA MCL & OEHHA PHG */}
      {system.qualitySamples && system.qualitySamples.length > 0 && (
        <QualitySamplesBox samples={system.qualitySamples} />
      )}

      {/* Treatment Plants & Sources from SDWIS */}
      {(treatmentPlants.length > 0 || surfaceSources.length > 0 || wells.length > 0) && (
        <div className="mt-3">
          <button
            type="button"
            onClick={() => setShowAllFacilities((v) => !v)}
            className="flex min-h-[38px] w-full select-none items-center justify-between rounded-lg bg-slate-800/50 px-2.5 py-2 text-xs font-semibold text-slate-200 active:bg-slate-700/80 hover:bg-slate-800"
          >
            <span className="flex items-center gap-1.5">
              <Factory className="h-3.5 w-3.5 text-amber-400" />
              Facilities & Treatment ({treatmentPlants.length} TP · {surfaceSources.length} Surface ·{" "}
              {wells.length} Wells)
            </span>
            {showAllFacilities ? (
              <ChevronDown className="h-3.5 w-3.5 text-slate-400" />
            ) : (
              <ChevronRight className="h-3.5 w-3.5 text-slate-400" />
            )}
          </button>

          {showAllFacilities && (
            <div className="mt-2 space-y-2">
              {treatmentPlants.length > 0 && (
                <div>
                  <div className="mb-1 text-[10px] font-semibold uppercase tracking-wider text-amber-300/90">
                    Water Treatment & Disinfection Plants
                  </div>
                  <div className="space-y-1.5">
                    {treatmentPlants.map((tp) => (
                      <div
                        key={tp.facilityId}
                        className="rounded-xl border border-slate-800 bg-slate-950/60 p-2"
                      >
                        <div className="flex items-start justify-between gap-2">
                          <span className="text-xs font-semibold text-slate-100">{tp.name}</span>
                          {tp.lat && tp.lon && (
                            <button
                              type="button"
                              onClick={() => {
                                onFlyTo(tp.lat!, tp.lon!, 12.5);
                                if (tp.featureSlug) onSelectFeatureSlug(tp.featureSlug);
                              }}
                              className="shrink-0 rounded-md bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-medium text-amber-300 hover:bg-amber-500/25"
                            >
                              Locate
                            </button>
                          )}
                        </div>
                        {tp.treatments.length > 0 && (
                          <div className="mt-1.5 flex flex-wrap gap-1">
                            {Array.from(
                              new Set(
                                tp.treatments
                                  .map((t) => t.description || t.objectiveName)
                                  .filter(Boolean),
                              ),
                            )
                              .slice(0, 8)
                              .map((step) => (
                                <span
                                  key={step}
                                  className="rounded-md bg-slate-800/90 px-1.5 py-0.5 text-[10px] text-slate-300"
                                >
                                  {step}
                                </span>
                              ))}
                          </div>
                        )}
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {surfaceSources.length > 0 && (
                <div>
                  <div className="mb-1 text-[10px] font-semibold uppercase tracking-wider text-sky-300/90">
                    Reservoirs, Creeks & Surface Intakes
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    {surfaceSources.map((src) => (
                      <button
                        key={src.facilityId}
                        type="button"
                        disabled={!src.lat || !src.lon}
                        onClick={() => {
                          if (src.lat && src.lon) {
                            onFlyTo(src.lat, src.lon, 11.5);
                            if (src.featureSlug) onSelectFeatureSlug(src.featureSlug);
                          }
                        }}
                        className={`inline-flex items-center gap-1 rounded-lg border px-2 py-1 text-[11px] transition ${
                          src.lat && src.lon
                            ? "border-sky-500/35 bg-sky-500/10 text-sky-200 hover:bg-sky-500/20"
                            : "border-slate-800 bg-slate-900/70 text-slate-300 cursor-default"
                        }`}
                      >
                        <Droplets className="h-3 w-3 shrink-0 text-sky-400" />
                        <span>{src.name}</span>
                      </button>
                    ))}
                  </div>
                </div>
              )}

              {wells.length > 0 && (
                <div>
                  <div className="mb-1 text-[10px] font-semibold uppercase tracking-wider text-teal-300/90">
                    Groundwater Wells ({wells.length})
                  </div>
                  <div className="flex flex-wrap gap-1">
                    {wells.slice(0, 8).map((w) => (
                      <span
                        key={w.facilityId}
                        className="rounded-md border border-teal-500/25 bg-teal-500/10 px-1.5 py-0.5 text-[10px] text-teal-200"
                      >
                        {w.name}
                        {w.availabilityCode === "E" ? " (Emergency)" : ""}
                      </span>
                    ))}
                    {wells.length > 8 && (
                      <span className="rounded-md bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-400">
                        +{wells.length - 8} more wells
                      </span>
                    )}
                  </div>
                </div>
              )}
            </div>
          )}
        </div>
      )}

      {/* Compliance & Public Reports */}
      <div className="mt-3 flex flex-wrap items-center gap-1.5 border-t border-slate-800/80 pt-2.5">
        {activeViolations.length === 0 ? (
          <span className="inline-flex items-center gap-1 rounded-md bg-emerald-500/10 px-2 py-1 text-[10px] font-medium text-emerald-300">
            <CheckCircle2 className="h-3 w-3" />
            0 Health Violations (SDWIS)
          </span>
        ) : (
          <span className="inline-flex items-center gap-1 rounded-md bg-amber-500/15 px-2 py-1 text-[10px] font-medium text-amber-300">
            <AlertTriangle className="h-3 w-3" />
            {activeViolations.length} Historical Health Alert{activeViolations.length > 1 ? "s" : ""}
          </span>
        )}

        {safeHttpUrl(system.ccrUrl) && (
          <a
            href={safeHttpUrl(system.ccrUrl)}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 rounded-md border border-sky-500/35 bg-sky-500/10 px-2 py-1 text-[10px] font-medium text-sky-200 hover:bg-sky-500/20"
          >
            <FileText className="h-3 w-3" />
            Water Quality Report (CCR)
            <ExternalLink className="h-2.5 w-2.5" />
          </a>
        )}
        {safeHttpUrl(system.earUrl) && (
          <a
            href={safeHttpUrl(system.earUrl)}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 rounded-md border border-slate-700 bg-slate-800/70 px-2 py-1 text-[10px] font-medium text-slate-200 hover:bg-slate-700"
          >
            SWRCB EAR
            <ExternalLink className="h-2.5 w-2.5" />
          </a>
        )}
        {safeHttpUrl(system.dwwUrl) && (
          <a
            href={safeHttpUrl(system.dwwUrl)}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 rounded-md border border-slate-700 bg-slate-800/70 px-2 py-1 text-[10px] font-medium text-slate-200 hover:bg-slate-700"
          >
            <ShieldCheck className="h-3 w-3 text-emerald-400" />
            Drinking Water Watch
            <ExternalLink className="h-2.5 w-2.5" />
          </a>
        )}
      </div>
    </div>
  );
};

const EnvironmentalContextCard: React.FC<{
  env: EnvironmentalContext;
  onFlyTo: (lat: number, lon: number, zoom?: number) => void;
  onSelectItem: (item: SelectedMapItem) => void;
}> = ({ env, onFlyTo, onSelectItem }) => {
  const [expanded, setExpanded] = useState(env.nearbySites.some((s) => s.containsPoint || s.distanceMiles <= 1.5) || env.pfasDetections.length > 0);
  const [showAllSites, setShowAllSites] = useState(false);

  const activeCount = env.nearbySites.filter((s) => s.isActive).length;
  const displayedSites = showAllSites ? env.nearbySites : env.nearbySites.slice(0, 5);

  const openSite = (site: NearbyEnvironmentalSite) => {
    if (site.lat && site.lon) {
      onFlyTo(site.lat, site.lon, 13.5);
    }
    onSelectItem({
      kind: "environmental_site",
      slug: site.siteKey,
      name: site.name,
      agency: site.agency,
      county: site.county,
      status: site.status,
      isActive: site.isActive,
      externalId: site.externalId,
      category: site.category,
      affectedMedia: site.affectedMedia,
      contaminants: site.contaminants,
      pfasPresence: site.pfasPresence,
      pfoaMaxPpt: site.pfoaMaxPpt,
      pfosMaxPpt: site.pfosMaxPpt,
      lat: site.lat,
      lon: site.lon,
      description: site.description,
      sourceUrl: site.reportUrl,
    });
  };

  return (
    <div className="rounded-2xl border border-rose-500/25 bg-slate-900/85 p-3">
      <button
        type="button"
        onClick={() => setExpanded((v) => !v)}
        className="flex min-h-[38px] w-full select-none items-center justify-between gap-2 rounded-lg py-1 text-left active:bg-slate-800/70"
      >
        <div className="flex items-center gap-2">
          <AlertTriangle className="h-4 w-4 shrink-0 text-rose-400" />
          <div>
            <div className="text-[11px] font-bold uppercase tracking-wider text-rose-200">
              EPA, Military Cleanup &amp; PFAS
            </div>
            <div className="text-[10px] text-slate-400">
              {env.nearbySites.length > 0
                ? `${env.nearbySites.length} site${env.nearbySites.length > 1 ? "s" : ""} within 3.5 mi (${activeCount} active)`
                : "No EPA/Military cleanup sites within 3.5 mi"}
              {env.pfasDetections.length > 0
                ? ` · ${env.pfasDetections.length} UCMR PFAS detection${env.pfasDetections.length > 1 ? "s" : ""}`
                : " · 0 UCMR PFAS detections"}
            </div>
          </div>
        </div>
        {expanded ? (
          <ChevronDown className="h-4 w-4 shrink-0 text-slate-400" />
        ) : (
          <ChevronRight className="h-4 w-4 shrink-0 text-slate-400" />
        )}
      </button>

      {expanded && (
        <div className="mt-2.5 space-y-2.5 border-t border-slate-800/90 pt-2.5">
          {/* Drinking water isolation / source explanation */}
          {env.waterIsolationNote && (
            <div className="flex items-start gap-2 rounded-xl border border-sky-500/25 bg-sky-500/10 p-2.5 text-[11px] leading-relaxed text-sky-100">
              <Info className="mt-0.5 h-3.5 w-3.5 shrink-0 text-sky-400" />
              <span>{env.waterIsolationNote}</span>
            </div>
          )}

          {/* EPA UCMR Drinking Water PFAS Results */}
          <div className="rounded-xl border border-slate-800 bg-slate-950/60 p-2.5">
            <div className="flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-wider text-fuchsia-300">
              <FlaskConical className="h-3.5 w-3.5" />
              <span>EPA UCMR Drinking Water PFAS Testing</span>
            </div>
            {env.pfasDetections.length === 0 ? (
              <div className="mt-1.5 flex items-center gap-1.5 text-[11px] text-emerald-300">
                <CheckCircle2 className="h-3.5 w-3.5 shrink-0" />
                <span>No EPA UCMR 5 PFAS detections reported at or above MRL for systems in this supply chain.</span>
              </div>
            ) : (
              <div className="mt-1.5 space-y-1.5">
                {env.pfasDetections.slice(0, 8).map((pd) => (
                  <div
                    key={`${pd.pwsid}-${pd.contaminant}`}
                    className="flex items-center justify-between gap-2 rounded-lg bg-slate-900/90 px-2 py-1.5 text-[11px]"
                  >
                    <div className="min-w-0">
                      <div className="font-semibold text-white">
                        {pd.contaminant}{" "}
                        <span className="font-normal text-slate-400">({pd.pwsName})</span>
                      </div>
                      <div className="truncate text-[10px] text-slate-400">
                        {pd.samplePoint || pd.waterType || pd.ucmrCycle}
                        {pd.latestDate ? ` · ${pd.latestDate}` : ""}
                      </div>
                    </div>
                    <span
                      className={`shrink-0 rounded-md px-1.5 py-0.5 font-mono text-[10px] font-semibold ${
                        pd.aboveHbsl
                          ? "bg-rose-500/20 text-rose-200 border border-rose-500/35"
                          : "bg-fuchsia-500/15 text-fuchsia-200 border border-fuchsia-500/30"
                      }`}
                    >
                      {pd.maxResultNgL !== undefined ? `${pd.maxResultNgL} ng/L` : "Detected"}
                    </span>
                  </div>
                ))}
              </div>
            )}
          </div>

          {/* Nearby EPA Superfund, Navy BRAC, DTSC EnviroStor, USACE FUDS sites */}
          {env.nearbySites.length > 0 && (
            <div className="space-y-1.5">
              <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-400">
                Nearby EPA Superfund, Military &amp; DTSC Sites (within 3.5 mi)
              </div>
              {displayedSites.map((site) => (
                <div
                  key={site.siteKey}
                  className="rounded-xl border border-slate-800 bg-slate-950/60 p-2.5 text-[11px]"
                >
                  <div className="flex items-start justify-between gap-2">
                    <button
                      type="button"
                      onClick={() => openSite(site)}
                      className="min-w-0 flex-1 text-left hover:text-sky-300"
                    >
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="font-semibold text-white">{site.name}</span>
                        <span
                          className={`rounded-full px-1.5 py-0.5 text-[9px] font-semibold ${
                            site.isActive
                              ? "bg-rose-500/20 text-rose-200"
                              : "bg-slate-800 text-slate-400"
                          }`}
                        >
                          {site.isActive ? "Active" : "Certified / Closed"}
                        </span>
                      </div>
                      <div className="mt-0.5 text-[10px] text-slate-400">
                        {site.agency} ·{" "}
                        {site.containsPoint ? (
                          <span className="font-semibold text-rose-300">Within site boundary</span>
                        ) : (
                          <span>{site.distanceMiles.toFixed(2)} mi away</span>
                        )}
                      </div>
                    </button>
                    <button
                      type="button"
                      onClick={() => openSite(site)}
                      className="shrink-0 rounded-md border border-slate-700 bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-200 hover:border-sky-400/50 hover:text-white"
                    >
                      Locate
                    </button>
                  </div>
                  {(site.affectedMedia || site.pfoaMaxPpt || site.pfosMaxPpt) && (
                    <div className="mt-1.5 flex flex-wrap gap-1 text-[10px]">
                      {site.affectedMedia && (
                        <span className="rounded bg-slate-900 px-1.5 py-0.5 text-slate-300">
                          {site.affectedMedia}
                        </span>
                      )}
                      {site.pfoaMaxPpt ? (
                        <span className="rounded bg-fuchsia-500/15 px-1.5 py-0.5 font-mono text-fuchsia-200">
                          GW PFOA {site.pfoaMaxPpt.toLocaleString()} ppt
                        </span>
                      ) : null}
                      {site.pfosMaxPpt ? (
                        <span className="rounded bg-fuchsia-500/15 px-1.5 py-0.5 font-mono text-fuchsia-200">
                          GW PFOS {site.pfosMaxPpt.toLocaleString()} ppt
                        </span>
                      ) : null}
                    </div>
                  )}
                  {safeHttpUrl(site.reportUrl) && (
                    <a
                      href={safeHttpUrl(site.reportUrl)}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="mt-1.5 inline-flex items-center gap-1 text-[10px] font-medium text-sky-400 hover:text-sky-300"
                    >
                      Official {site.source === "epa_superfund" ? "EPA Superfund" : site.source === "dtsc_envirostor" ? "DTSC EnviroStor" : site.source === "epa_pfas_federal" ? "Navy / EPA PFAS" : "USACE FUDS"} Report
                      <ExternalLink className="h-2.5 w-2.5" />
                    </a>
                  )}
                </div>
              ))}
              {env.nearbySites.length > 5 && (
                <button
                  type="button"
                  onClick={() => setShowAllSites((v) => !v)}
                  className="w-full rounded-lg border border-slate-800 bg-slate-900/70 py-1.5 text-[11px] font-medium text-slate-300 hover:bg-slate-800"
                >
                  {showAllSites ? "Show fewer sites" : `Show all ${env.nearbySites.length} nearby sites`}
                </button>
              )}
            </div>
          )}
        </div>
      )}
    </div>
  );
};

export const SupplyChainPanel: React.FC<SupplyChainPanelProps> = ({
  lookup,
  onSelectPWSID,
  onFlyTo,
  onSelectItem,
  onFitSupplyChain,
}) => {
  const selectFeatureBySlug = (slug: string) => {
    const feat = lookup.mapLayers.waterFeatures.features.find(
      (f) => String(f.properties?.slug ?? "") === slug,
    );
    if (!feat) return;
    const p = feat.properties ?? {};
    onSelectItem({
      kind: "water_feature",
      slug,
      name: String(p.name ?? ""),
      featureType: String(p.featureType ?? ""),
      county: String(p.county ?? ""),
      watershed: String(p.watershed ?? ""),
      capacityAf: Number(p.capacityAf ?? 0),
      capacityMgd: Number(p.capacityMgd ?? 0),
      elevationFt: Number(p.elevationFt ?? 0),
      lat: Number(p.lat ?? 0),
      lon: Number(p.lon ?? 0),
      description: String(p.description ?? ""),
      sourceUrl: String(p.sourceUrl ?? ""),
      sdwisFacilities: Array.isArray(p.sdwisFacilities) ? (p.sdwisFacilities as string[]) : [],
      treatments: Array.isArray(p.treatments) ? (p.treatments as string[]) : [],
      systemPwsids: Array.isArray(p.systemPwsids) ? (p.systemPwsids as string[]) : [],
    });
  };

  return (
    <div className="space-y-3">
      {/* Matched Address Banner */}
      <div className="rounded-xl border border-slate-700/70 bg-slate-900/90 p-3">
        <div className="flex items-start gap-2">
          <MapPin className="mt-0.5 h-4 w-4 shrink-0 text-rose-400" />
          <div className="min-w-0 flex-1">
            <div className="text-xs font-semibold text-white">{lookup.query.matchedAddress}</div>
            <div className="mt-0.5 text-[10px] text-slate-400">
              {lookup.query.lat.toFixed(4)}, {lookup.query.lon.toFixed(4)} · {lookup.query.geocoder}
            </div>
          </div>
          <div className="flex shrink-0 gap-1">
            <button
              type="button"
              onClick={() => onFlyTo(lookup.query.lat, lookup.query.lon, 13.5)}
              className="rounded-lg border border-slate-700 bg-slate-800 px-2 py-1 text-[10px] font-medium text-slate-200 hover:bg-slate-700"
            >
              Home
            </button>
            <button
              type="button"
              onClick={onFitSupplyChain}
              className="rounded-lg border border-sky-500/40 bg-sky-500/15 px-2 py-1 text-[10px] font-medium text-sky-200 hover:bg-sky-500/25"
            >
              Full Route
            </button>
          </div>
        </div>

        {/* Overlapping boundary switcher (e.g., Presidio vs SFPUC City Distribution) */}
        {lookup.overlappingSystems.length > 1 && (
          <div className="mt-2.5 border-t border-slate-800 pt-2">
            <div className="flex items-center gap-1 text-[10px] text-slate-400">
              <Layers className="h-3 w-3" />
              <span>Overlapping SWRCB SABL boundaries at this point:</span>
            </div>
            <div className="mt-1.5 flex flex-wrap gap-1">
              {lookup.overlappingSystems.map((b) => {
                const active = b.pwsid === lookup.primaryPwsid;
                return (
                  <button
                    key={b.pwsid}
                    type="button"
                    onClick={() => onSelectPWSID(b.pwsid)}
                    className={`rounded-md px-2 py-0.5 text-[10px] font-medium transition ${
                      active
                        ? "bg-emerald-500/20 text-emerald-200 border border-emerald-500/40"
                        : "bg-slate-800/80 text-slate-300 border border-slate-700 hover:border-sky-400/50"
                    }`}
                  >
                    {b.name}
                  </button>
                );
              })}
            </div>
          </div>
        )}
      </div>

      {/* Water Supply Chain Cards (Primary utility first, followed by upstream wholesalers) */}
      <div className="space-y-2">
        {lookup.systems.map((sys, idx) => (
          <React.Fragment key={sys.pwsid}>
            {idx > 0 && (
              <div className="flex flex-col items-center py-0.5">
                <div className="flex items-center gap-1.5 rounded-full border border-violet-500/30 bg-violet-500/10 px-3 py-0.5 text-[10px] font-medium text-violet-200">
                  <ArrowDown className="h-3 w-3 rotate-180 text-violet-400" />
                  <span>
                    Supplies wholesale water to {lookup.systems[idx - 1]?.name}
                  </span>
                </div>
              </div>
            )}
            <SystemCard
              system={sys}
              onFlyTo={onFlyTo}
              onSelectFeatureSlug={selectFeatureBySlug}
            />
          </React.Fragment>
        ))}
      </div>

      {/* Aqueducts feeding this address */}
      {lookup.mapLayers.aqueducts.features.length > 0 && (
        <div className="rounded-xl border border-sky-500/25 bg-sky-950/20 p-3">
          <div className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-sky-300">
            <Waves className="h-3.5 w-3.5" />
            Aqueducts & Conveyance ({lookup.mapLayers.aqueducts.features.length})
          </div>
          <div className="mt-2 space-y-1.5">
            {lookup.mapLayers.aqueducts.features.map((aq) => {
              const p = aq.properties ?? {};
              return (
                <button
                  key={String(p.slug ?? aq.id)}
                  type="button"
                  onClick={() => {
                    onFitSupplyChain();
                    onSelectItem({
                      kind: "aqueduct",
                      slug: String(p.slug ?? ""),
                      name: String(p.name ?? ""),
                      operator: String(p.operator ?? ""),
                      lengthMiles: Number(p.lengthMiles ?? 0),
                      sourceName: String(p.sourceName ?? ""),
                      destinationName: String(p.destinationName ?? ""),
                      description: String(p.description ?? ""),
                      dataSource: String(p.dataSource ?? ""),
                      systemPwsids: Array.isArray(p.systemPwsids)
                        ? (p.systemPwsids as string[])
                        : [],
                    });
                  }}
                  className="flex w-full items-center justify-between rounded-lg border border-slate-800 bg-slate-900/80 px-2.5 py-2 text-left transition hover:border-sky-400/50 hover:bg-slate-800/80"
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span
                        className="h-2.5 w-2.5 shrink-0 rounded-full"
                        style={{ backgroundColor: String(p.color ?? "#38bdf8") }}
                      />
                      <span className="truncate text-xs font-semibold text-white">
                        {String(p.name ?? "")}
                      </span>
                    </div>
                    <div className="mt-0.5 truncate pl-4 text-[10px] text-slate-400">
                      {String(p.sourceName ?? "")}
                    </div>
                  </div>
                  {Number(p.lengthMiles ?? 0) > 0 && (
                    <span className="ml-2 shrink-0 rounded-md bg-slate-800 px-1.5 py-0.5 font-mono text-[10px] text-sky-300">
                      {Number(p.lengthMiles)} mi
                    </span>
                  )}
                </button>
              );
            })}
          </div>
        </div>
      )}

      {/* Water Rights, SGMA Basin, Court Orders & Academic Research */}
      <LegalAndAcademicCard basin={lookup.groundwaterBasin} records={lookup.legalRecords} />

      {/* Quick link to mapped infrastructure points */}
      {lookup.mapLayers.waterFeatures.features.length > 0 && (
        <div className="rounded-xl border border-slate-800 bg-slate-900/70 p-3">
          <div className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-slate-300">
            <Building2 className="h-3.5 w-3.5 text-sky-400" />
            Mapped Sources & Plants ({lookup.mapLayers.waterFeatures.features.length})
          </div>
          <div className="mt-2 flex flex-wrap gap-1.5">
            {lookup.mapLayers.waterFeatures.features.map((f) => {
              const p = f.properties ?? {};
              const lat = Number(p.lat ?? 0);
              const lon = Number(p.lon ?? 0);
              return (
                <button
                  key={String(p.slug ?? f.id)}
                  type="button"
                  onClick={() => {
                    if (lat && lon) onFlyTo(lat, lon, 12);
                    selectFeatureBySlug(String(p.slug ?? ""));
                  }}
                  className="rounded-lg border border-slate-700/80 bg-slate-800/70 px-2 py-1 text-[11px] text-slate-200 transition hover:border-sky-400/60 hover:bg-slate-800"
                >
                  {String(p.name ?? "")}
                </button>
              );
            })}
          </div>
        </div>
      )}

      {/* EPA Superfund, Military Cleanup & PFAS Context */}
      {lookup.environmentalContext && (
        <EnvironmentalContextCard
          env={lookup.environmentalContext}
          onFlyTo={onFlyTo}
          onSelectItem={onSelectItem}
        />
      )}
    </div>
  );
};
