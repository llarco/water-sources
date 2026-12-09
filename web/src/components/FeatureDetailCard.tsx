import React from "react";
import { ExternalLink, MapPin, Waves, X } from "lucide-react";
import type { SelectedMapItem } from "../types/water";

interface FeatureDetailCardProps {
  item: SelectedMapItem;
  onClose: () => void;
  onFlyTo: (lat: number, lon: number, zoom?: number) => void;
}

export const FeatureDetailCard: React.FC<FeatureDetailCardProps> = ({
  item,
  onClose,
  onFlyTo,
}) => {
  const typeLabel =
    item.kind === "aqueduct"
      ? item.accuracy === "surveyed"
        ? "Surveyed Aqueduct (GIS)"
        : "Underground / Approximate Corridor"
      : item.kind === "water_main"
        ? item.isFeeder
          ? "Feeder Water Main (Permit-Verified)"
          : "Street Water Main (Permit-Verified)"
        : (item.featureType ?? "Water Feature").replace(/_/g, " ");

  return (
    <div className="w-full max-w-md rounded-2xl border border-slate-700/80 bg-slate-950/92 p-4 shadow-2xl backdrop-blur-xl">
      <div className="flex items-start justify-between gap-2">
        <div>
          <div className="flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-wider text-sky-400">
            {item.kind === "aqueduct" ? (
              <Waves className="h-3.5 w-3.5" />
            ) : (
              <MapPin className="h-3.5 w-3.5" />
            )}
            <span>{typeLabel}</span>
            {item.county && <span className="text-slate-400">· {item.county} County</span>}
          </div>
          <h4 className="mt-1 text-sm font-bold text-white">{item.name}</h4>
          {item.watershed && (
            <div className="text-xs text-slate-400">Watershed: {item.watershed}</div>
          )}
          {item.operator && (
            <div className="text-xs text-slate-400">Operator: {item.operator}</div>
          )}
        </div>
        <button
          type="button"
          onClick={onClose}
          aria-label="Close details"
          className="rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-white"
        >
          <X className="h-4 w-4" />
        </button>
      </div>

      {/* Stats row */}
      <div className="mt-3 flex flex-wrap gap-2">
        {item.diameterInches && item.diameterInches > 0 ? (
          <span className="rounded-lg bg-cyan-500/15 border border-cyan-500/30 px-2.5 py-1 text-[11px] font-semibold text-cyan-200">
            {item.diameterInches}&quot; Pipe
          </span>
        ) : null}
        {item.material ? (
          <span className="rounded-lg bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-slate-200">
            {item.material}
          </span>
        ) : null}
        {item.latestPermit ? (
          <span className="rounded-lg bg-slate-900 px-2.5 py-1 font-mono text-[11px] text-sky-300">
            Permit {item.latestPermit}{item.latestDate ? ` (${item.latestDate})` : ""}
          </span>
        ) : null}
        {item.permitCount && item.permitCount > 1 ? (
          <span className="rounded-lg bg-slate-900 px-2.5 py-1 text-[11px] text-slate-300">
            {item.permitCount} permits on block
          </span>
        ) : null}
        {item.lengthMiles && item.lengthMiles > 0 ? (
          <span className="rounded-lg bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-sky-300">
            Length: {item.lengthMiles} miles
          </span>
        ) : null}
        {item.capacityAf && item.capacityAf > 0 ? (
          <span className="rounded-lg bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-sky-300">
            Storage: {item.capacityAf.toLocaleString()} acre-ft
          </span>
        ) : null}
        {item.capacityMgd && item.capacityMgd > 0 ? (
          <span className="rounded-lg bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-amber-300">
            Capacity: {item.capacityMgd} MGD
          </span>
        ) : null}
        {item.elevationFt && item.elevationFt > 0 ? (
          <span className="rounded-lg bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-emerald-300">
            Elevation: {item.elevationFt.toLocaleString()} ft
          </span>
        ) : null}
      </div>

      {item.sourceName && item.destinationName && (
        <div className="mt-2.5 rounded-xl bg-slate-900/80 p-2 text-[11px] text-slate-300">
          <div>
            <span className="text-slate-500">From:</span> {item.sourceName}
          </div>
          <div className="mt-0.5">
            <span className="text-slate-500">To:</span> {item.destinationName}
          </div>
        </div>
      )}

      {item.description && (
        <p className="mt-2.5 text-xs leading-relaxed text-slate-300">{item.description}</p>
      )}

      {item.treatments && item.treatments.length > 0 && (
        <div className="mt-2.5">
          <div className="text-[10px] font-semibold uppercase tracking-wider text-amber-300">
            SWRCB SDWIS Treatment Processes
          </div>
          <div className="mt-1 flex flex-wrap gap-1">
            {item.treatments.map((t) => (
              <span
                key={t}
                className="rounded-md bg-amber-500/10 border border-amber-500/25 px-1.5 py-0.5 text-[10px] text-amber-200"
              >
                {t}
              </span>
            ))}
          </div>
        </div>
      )}

      {item.sdwisFacilities && item.sdwisFacilities.length > 0 && (
        <div className="mt-2.5">
          <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-400">
            Linked SWRCB SDWIS Facilities
          </div>
          <div className="mt-1 space-y-0.5 text-[11px] text-slate-300">
            {item.sdwisFacilities.slice(0, 4).map((f) => (
              <div key={f} className="truncate">
                • {f}
              </div>
            ))}
          </div>
        </div>
      )}

      <div className="mt-3 flex items-center justify-between gap-2 border-t border-slate-800 pt-2.5">
        {item.lat && item.lon ? (
          <button
            type="button"
            onClick={() => onFlyTo(item.lat!, item.lon!, 13)}
            className="rounded-lg bg-sky-500/15 px-2.5 py-1 text-xs font-medium text-sky-300 hover:bg-sky-500/25"
          >
            Zoom In
          </button>
        ) : (
          <span className="text-[10px] text-slate-500">{item.dataSource}</span>
        )}
        {item.sourceUrl && (
          <a
            href={item.sourceUrl}
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1 text-xs font-medium text-sky-300 hover:text-sky-200"
          >
            Public Source
            <ExternalLink className="h-3 w-3" />
          </a>
        )}
      </div>
    </div>
  );
};
