import React from "react";
import {
  ArrowRight,
  Building2,
  ChevronUp,
  Droplets,
  Factory,
  Globe,
  MapPin,
  Search,
  Waves,
} from "lucide-react";
import type { LookupResponse } from "../types/water";

interface HighLevelFlowCardProps {
  lookup: LookupResponse;
  onExpand: () => void;
  onChangeAddress: () => void;
  onFitFullRoute: () => void;
  onResetOverview: () => void;
}

function productionColor(typeCode: string, typeName: string): string {
  const upper = `${typeCode} ${typeName}`.toUpperCase();
  if (upper.includes("PURCHASE") || typeCode === "PW") return "bg-violet-400";
  if (upper.includes("SURFACE") || typeCode === "SW") return "bg-sky-400";
  if (upper.includes("GROUND") || typeCode === "GW") return "bg-teal-400";
  if (upper.includes("RECYC") || typeCode === "RW") return "bg-emerald-400";
  return "bg-amber-400";
}

function shortSourceLabel(typeCode: string, typeName: string): string {
  const upper = `${typeCode} ${typeName}`.toUpperCase();
  if (upper.includes("PURCHASE") || typeCode === "PW") return "Purchased";
  if (upper.includes("SURFACE") || typeCode === "SW") return "Surface";
  if (upper.includes("GROUND") || typeCode === "GW") return "Groundwater";
  if (upper.includes("RECYC") || typeCode === "RW") return "Recycled";
  return typeName || typeCode;
}

export const HighLevelFlowCard: React.FC<HighLevelFlowCardProps> = ({
  lookup,
  onExpand,
  onChangeAddress,
  onFitFullRoute,
  onResetOverview,
}) => {
  const retailer = lookup.systems[0];
  const wholesalers = lookup.systems.slice(1);
  const aqueducts = lookup.mapLayers.aqueducts.features;
  const features = lookup.mapLayers.waterFeatures.features;

  const sourceFeatures = features.filter((f) => {
    const t = String(f.properties?.featureType ?? "");
    return t === "reservoir" || t === "creek" || t === "river" || t === "intake" || t === "groundwater_basin" || t === "well";
  });
  const treatmentFeatures = features.filter((f) => {
    const t = String(f.properties?.featureType ?? "");
    return t === "treatment_plant" || t === "disinfection";
  });

  const topSources = sourceFeatures.slice(0, 2).map((f) => String(f.properties?.name ?? "").split(" (")[0]);
  const extraSources = Math.max(0, sourceFeatures.length - topSources.length);
  const topAqueduct = aqueducts[0] ? String(aqueducts[0].properties?.name ?? "") : null;
  const topTreatment = treatmentFeatures[0]
    ? String(treatmentFeatures[0].properties?.name ?? "").split(" (")[0]
    : null;

  const envSitesCount = lookup.environmentalContext?.nearbySites.length ?? 0;
  const pfasCount = lookup.environmentalContext?.pfasDetections.length ?? 0;

  return (
    <div className="space-y-2.5">
      {/* Top Row: Primary Utility + Actions */}
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-1.5 text-[11px] text-slate-400">
            <MapPin className="h-3 w-3 shrink-0 text-rose-400" />
            <span className="truncate">{lookup.query.matchedAddress}</span>
          </div>
          <div className="mt-0.5 flex flex-wrap items-center gap-1.5">
            <h2 className="truncate text-sm font-bold text-white">
              {retailer?.name ?? lookup.primaryPwsid}
            </h2>
            {retailer?.saferStatus && (() => {
              const lower = retailer.saferStatus.toLowerCase();
              const cls = lower.includes("failing")
                ? "border border-rose-500/35 bg-rose-500/15 text-rose-200"
                : lower.includes("at-risk") && !lower.includes("not at-risk")
                  ? "border border-amber-500/35 bg-amber-500/15 text-amber-200"
                  : lower.includes("not at-risk")
                    ? "border border-emerald-500/35 bg-emerald-500/15 text-emerald-300"
                    : "border border-slate-700 bg-slate-800/80 text-slate-300";
              return (
                <span className={`rounded-full px-1.5 py-0.5 text-[10px] font-medium ${cls}`}>
                  {retailer.saferStatus}
                </span>
              );
            })()}
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-1">
          <button
            type="button"
            onClick={onResetOverview}
            title="Full Bay Area View"
            className="inline-flex items-center gap-1 rounded-xl border border-slate-700/80 bg-slate-800/80 px-2 py-1.5 text-[11px] font-medium text-slate-200 hover:bg-slate-700 hover:text-white"
          >
            <Globe className="h-3.5 w-3.5 text-sky-400" />
            All
          </button>
          <button
            type="button"
            onClick={onChangeAddress}
            title="Change address"
            className="rounded-xl border border-slate-700/80 bg-slate-800/80 p-2 text-slate-300 hover:bg-slate-700 hover:text-white"
          >
            <Search className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={onFitFullRoute}
            className="rounded-xl border border-sky-500/35 bg-sky-500/15 px-2.5 py-1.5 text-[11px] font-semibold text-sky-200 hover:bg-sky-500/25"
          >
            Fit Map
          </button>
        </div>
      </div>

      {/* High-Level Water Journey Flow */}
      <div className="no-scrollbar flex items-center gap-1.5 overflow-x-auto pb-0.5">
        {/* Step 1: Natural Sources */}
        <div className="flex shrink-0 items-center gap-1.5 rounded-xl border border-sky-500/30 bg-sky-500/10 px-2.5 py-1.5">
          <Droplets className="h-3.5 w-3.5 shrink-0 text-sky-400" />
          <div className="leading-tight">
            <div className="text-[9px] font-semibold uppercase tracking-wider text-sky-300/80">
              Sources ({sourceFeatures.length || 1})
            </div>
            <div className="max-w-[140px] truncate text-[11px] font-semibold text-white">
              {topSources.length > 0
                ? `${topSources.join(" + ")}${extraSources > 0 ? ` +${extraSources}` : ""}`
                : retailer?.primarySourceName || "Local Supply"}
            </div>
          </div>
        </div>

        {topAqueduct && (
          <>
            <ArrowRight className="h-3.5 w-3.5 shrink-0 text-slate-500" />
            <div className="flex shrink-0 items-center gap-1.5 rounded-xl border border-cyan-500/30 bg-cyan-500/10 px-2.5 py-1.5">
              <Waves className="h-3.5 w-3.5 shrink-0 text-cyan-400" />
              <div className="leading-tight">
                <div className="text-[9px] font-semibold uppercase tracking-wider text-cyan-300/80">
                  Aqueduct{aqueducts.length > 1 ? `s (${aqueducts.length})` : ""}
                </div>
                <div className="max-w-[130px] truncate text-[11px] font-semibold text-white">
                  {topAqueduct}
                </div>
              </div>
            </div>
          </>
        )}

        {(treatmentFeatures.length > 0 || wholesalers.length > 0) && (
          <>
            <ArrowRight className="h-3.5 w-3.5 shrink-0 text-slate-500" />
            <div className="flex shrink-0 items-center gap-1.5 rounded-xl border border-amber-500/30 bg-amber-500/10 px-2.5 py-1.5">
              <Factory className="h-3.5 w-3.5 shrink-0 text-amber-400" />
              <div className="leading-tight">
                <div className="text-[9px] font-semibold uppercase tracking-wider text-amber-300/80">
                  Treatment ({treatmentFeatures.length})
                </div>
                <div className="max-w-[140px] truncate text-[11px] font-semibold text-white">
                  {topTreatment || wholesalers[0]?.name}
                  {treatmentFeatures.length > 1 ? ` +${treatmentFeatures.length - 1}` : ""}
                </div>
              </div>
            </div>
          </>
        )}

        <ArrowRight className="h-3.5 w-3.5 shrink-0 text-slate-500" />
        <div className="flex shrink-0 items-center gap-1.5 rounded-xl border border-emerald-500/35 bg-emerald-500/10 px-2.5 py-1.5">
          <Building2 className="h-3.5 w-3.5 shrink-0 text-emerald-400" />
          <div className="leading-tight">
            <div className="text-[9px] font-semibold uppercase tracking-wider text-emerald-300/80">
              Your Utility
            </div>
            <div className="max-w-[130px] truncate text-[11px] font-semibold text-white">
              {retailer?.name}
            </div>
          </div>
        </div>
      </div>

      {/* Compact EAR Supply Mix Bar (latest reported year only) */}
      {retailer && retailer.production.length > 0 && (() => {
        const latestYear = retailer.production[0].year;
        const latestSlices = retailer.production.filter((p) => p.year === latestYear && p.sharePercent >= 0.5);
        const slices = latestSlices.length > 0 ? latestSlices : retailer.production.filter((p) => p.year === latestYear);
        return (
          <div className="space-y-1">
            <div className="flex h-2 w-full overflow-hidden rounded-full bg-slate-800">
              {slices.map((p) => (
                <div
                  key={`${p.year}-${p.typeCode}`}
                  style={{ width: `${Math.max(p.sharePercent, 2)}%` }}
                  className={productionColor(p.typeCode, p.typeName)}
                />
              ))}
            </div>
            <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[10px] text-slate-300">
              {slices.map((p) => (
                <span key={`${p.year}-${p.typeCode}`} className="inline-flex items-center gap-1">
                  <span className={`h-1.5 w-1.5 rounded-full ${productionColor(p.typeCode, p.typeName)}`} />
                  <span>
                    {shortSourceLabel(p.typeCode, p.typeName)}{" "}
                    <strong className="text-white">{p.sharePercent.toFixed(0)}%</strong>
                  </span>
                </span>
              ))}
              {wholesalers.length > 0 && (
                <span className="ml-auto text-slate-400">
                  +{wholesalers.length} wholesaler{wholesalers.length > 1 ? "s" : ""}
                </span>
              )}
            </div>
          </div>
        );
      })()}

      {/* Expand CTA */}
      <button
        type="button"
        onClick={onExpand}
        className="flex w-full items-center justify-center gap-1.5 rounded-xl border border-slate-700/80 bg-slate-800/80 py-2 text-xs font-semibold text-slate-100 transition hover:border-sky-400/60 hover:bg-slate-800"
      >
        <ChevronUp className="h-4 w-4 text-sky-400" />
        <span>
          Expand Full Details ({lookup.systems.length} system{lookup.systems.length > 1 ? "s" : ""}
          {envSitesCount > 0 ? `, ${envSitesCount} EPA/Military` : `, ${treatmentFeatures.length} plants`}
          {pfasCount > 0 ? `, ${pfasCount} PFAS` : ""})
        </span>
      </button>
    </div>
  );
};
