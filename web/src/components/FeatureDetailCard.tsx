import React from "react";
import { safeHttpUrl } from "../utils/url";
import { AlertTriangle, ExternalLink, FlaskConical, MapPin, Waves, X } from "lucide-react";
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
        : item.kind === "environmental_site"
          ? item.category === "superfund"
            ? "EPA Superfund NPL Site"
            : item.category === "fuds"
              ? "USACE Formerly Used Defense Site"
              : item.category === "federal_pfas"
                ? "DoD / Federal PFAS Site (EPA)"
                : "DTSC Military / Environmental Cleanup"
          : item.kind === "pfas_point"
            ? item.maxResultNgL !== undefined
              ? "EPA UCMR Drinking Water PFAS"
              : "SWRCB GAMA PFAS Study Well"
            : (item.featureType ?? "Water Feature").replace(/_/g, " ");

  const headerAccent =
    item.kind === "environmental_site"
      ? item.isActive
        ? "text-rose-400"
        : "text-slate-400"
      : item.kind === "pfas_point"
        ? "text-fuchsia-400"
        : "text-sky-400";

  return (
    <div className="water-scroll max-h-[45dvh] w-full max-w-md overflow-y-auto overscroll-contain rounded-2xl border border-slate-700/80 bg-slate-950/[0.97] p-4 shadow-2xl lg:max-h-[70vh] lg:bg-slate-950/92 lg:backdrop-blur-xl">
      <div className="flex items-start justify-between gap-2">
        <div>
          <div className={`flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-wider ${headerAccent}`}>
            {item.kind === "aqueduct" ? (
              <Waves className="h-3.5 w-3.5" />
            ) : item.kind === "environmental_site" ? (
              <AlertTriangle className="h-3.5 w-3.5" />
            ) : item.kind === "pfas_point" ? (
              <FlaskConical className="h-3.5 w-3.5" />
            ) : (
              <MapPin className="h-3.5 w-3.5" />
            )}
            <span>{typeLabel}</span>
            {item.county && <span className="text-slate-400">· {item.county} County</span>}
          </div>
          <h4 className="mt-1 text-sm font-bold text-white">{item.name}</h4>
          {item.agency && (
            <div className="text-xs text-slate-400">{item.agency}</div>
          )}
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
        {item.status ? (
          <span
            className={`rounded-lg border px-2.5 py-1 text-[11px] font-semibold ${
              item.isActive
                ? "border-rose-500/35 bg-rose-500/15 text-rose-200"
                : "border-slate-700 bg-slate-900 text-slate-300"
            }`}
          >
            {item.status}
          </span>
        ) : null}
        {item.externalId ? (
          <span className="rounded-lg bg-slate-900 px-2.5 py-1 font-mono text-[11px] text-slate-300">
            ID: {item.externalId}
          </span>
        ) : null}
        {item.pfoaMaxPpt && item.pfoaMaxPpt > 0 ? (
          <span className="rounded-lg border border-fuchsia-500/35 bg-fuchsia-500/15 px-2.5 py-1 text-[11px] font-semibold text-fuchsia-200">
            GW PFOA: {item.pfoaMaxPpt.toLocaleString()} ppt
          </span>
        ) : null}
        {item.pfosMaxPpt && item.pfosMaxPpt > 0 ? (
          <span className="rounded-lg border border-fuchsia-500/35 bg-fuchsia-500/15 px-2.5 py-1 text-[11px] font-semibold text-fuchsia-200">
            GW PFOS: {item.pfosMaxPpt.toLocaleString()} ppt
          </span>
        ) : null}
        {item.maxResultNgL !== undefined && item.maxResultNgL > 0 ? (
          <span
            className={`rounded-lg border px-2.5 py-1 text-[11px] font-semibold ${
              item.aboveHbsl
                ? "border-rose-500/40 bg-rose-500/15 text-rose-200"
                : "border-fuchsia-500/35 bg-fuchsia-500/15 text-fuchsia-200"
            }`}
          >
            Max Detected: {item.maxResultNgL} ng/L (ppt)
          </span>
        ) : null}
        {item.waterType ? (
          <span className="rounded-lg bg-slate-900 px-2.5 py-1 text-[11px] text-slate-300">
            {item.waterType}
          </span>
        ) : null}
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
        {item.topScreenFt !== undefined && item.bottomScreenFt !== undefined && item.bottomScreenFt > 0 ? (
          <span className="rounded-lg border border-teal-500/35 bg-teal-500/15 px-2.5 py-1 text-[11px] font-semibold text-teal-200">
            Aquifer Screen: {Math.round(item.topScreenFt)}–{Math.round(item.bottomScreenFt)} ft deep
          </span>
        ) : item.wellDepthFt !== undefined && item.wellDepthFt > 0 ? (
          <span className="rounded-lg border border-teal-500/35 bg-teal-500/15 px-2.5 py-1 text-[11px] font-semibold text-teal-200">
            Well Depth: {Math.round(item.wellDepthFt)} ft
          </span>
        ) : null}
        {item.capacityAf && item.capacityAf > 0 ? (
          <span className="rounded-lg bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-sky-300">
            Capacity: {item.capacityAf.toLocaleString()} AF
          </span>
        ) : null}
        {item.livePctCapacity !== undefined && item.livePctCapacity > 0 ? (
          <div className="w-full rounded-xl border border-sky-500/30 bg-sky-500/10 px-3 py-2">
            <div className="flex items-center justify-between text-[11px]">
              <span className="font-semibold text-sky-200">
                Live Storage (CA DWR CDEC{item.cdecStationId ? ` · ${item.cdecStationId}` : ""})
              </span>
              <span className="font-mono font-bold text-white">
                {Math.round(item.livePctCapacity)}% full
              </span>
            </div>
            <div className="mt-1.5 h-2 w-full overflow-hidden rounded-full bg-slate-800">
              <div
                style={{ width: `${Math.min(100, Math.max(2, item.livePctCapacity))}%` }}
                className={`h-full rounded-full ${
                  item.livePctCapacity >= 65
                    ? "bg-sky-400"
                    : item.livePctCapacity >= 35
                      ? "bg-amber-400"
                      : "bg-rose-400"
                }`}
              />
            </div>
            <div className="mt-1 flex items-center justify-between text-[10px] text-slate-300">
              <span>
                {item.liveStorageAf ? `${Math.round(item.liveStorageAf).toLocaleString()} AF stored` : ""}
              </span>
              {item.liveObsDate && <span className="text-slate-400">As of {item.liveObsDate}</span>}
            </div>
          </div>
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

      {item.affectedMedia && (
        <div className="mt-2.5 rounded-xl bg-slate-900/80 p-2 text-[11px] text-slate-300">
          <span className="font-semibold text-slate-400">Affected Media: </span>
          <span>{item.affectedMedia}</span>
        </div>
      )}

      {item.contaminants && (
        <div className="mt-2 rounded-xl border border-amber-500/20 bg-amber-500/5 p-2 text-[11px] text-amber-100/90">
          <span className="font-semibold text-amber-300">Contaminants / PFAS: </span>
          <span>{item.contaminants}</span>
        </div>
      )}

      {item.samplePoint && (
        <div className="mt-2 text-[11px] text-slate-400">
          Sample Point: <span className="text-slate-200">{item.samplePoint}</span>
          {item.latestDate ? ` (${item.latestDate})` : ""}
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
        {safeHttpUrl(item.sourceUrl) && (
          <a
            href={safeHttpUrl(item.sourceUrl)}
            target="_blank"
            rel="noopener noreferrer"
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
