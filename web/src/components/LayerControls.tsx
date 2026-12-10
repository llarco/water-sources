import React, { useEffect, useRef, useState } from "react";
import { Layers, Map as MapIcon } from "lucide-react";
import type {
  AppSection,
  BasemapId,
  LayerVisibility,
  TriageLayerVisibility,
} from "../types/water";

interface LayerControlsProps {
  appSection?: AppSection;
  basemap: BasemapId;
  layers: LayerVisibility;
  triageLayers?: TriageLayerVisibility;
  onBasemapChange: (b: BasemapId) => void;
  onToggleLayer: (k: keyof LayerVisibility) => void;
  onToggleTriageLayer?: (k: keyof TriageLayerVisibility) => void;
}

const LAYER_ITEMS: { key: keyof LayerVisibility; label: string; color: string }[] = [
  { key: "aqueducts", label: "Aqueducts & Tunnels", color: "bg-sky-400" },
  { key: "waterMains", label: "Street Water Mains (Permits & GIS)", color: "bg-cyan-300" },
  { key: "reservoirs", label: "Reservoirs", color: "bg-sky-300" },
  { key: "treatmentPlants", label: "Treatment & UV Plants", color: "bg-amber-400" },
  { key: "intakesAndCreeks", label: "Creeks & Intakes", color: "bg-emerald-400" },
  { key: "intertiesAndGroundwater", label: "Interties & Wells", color: "bg-cyan-400" },
  { key: "environmentalSites", label: "EPA Superfund & Military Sites", color: "bg-rose-400" },
  { key: "pfasLayer", label: "PFAS Detections & GAMA Wells", color: "bg-fuchsia-400" },
  { key: "serviceBoundaries", label: "Service Boundaries (SABL)", color: "bg-emerald-500/70" },
  { key: "groundwaterBasins", label: "SGMA Groundwater Basins (B118)", color: "bg-teal-400/80" },
  { key: "backgroundCanals", label: "Other Regional Canals", color: "bg-slate-400" },
];

const VIOLATION_LAYER_ITEMS: {
  key: keyof TriageLayerVisibility;
  label: string;
  color: string;
}[] = [
  { key: "candidates", label: "Potential Unregistered Sites", color: "bg-rose-400" },
  { key: "registeredBoundaries", label: "Registered Boundaries (SABL)", color: "bg-sky-400/70" },
  { key: "plssRisk", label: "Groundwater Risk (PLSS)", color: "bg-orange-400" },
];

const BASEMAPS: BasemapId[] = ["dark", "vector", "terrain", "satellite"];

export const LayerControls: React.FC<LayerControlsProps> = ({
  appSection = "sources",
  basemap,
  layers,
  triageLayers,
  onBasemapChange,
  onToggleLayer,
  onToggleTriageLayer,
}) => {
  const [open, setOpen] = useState(false);
  const wrapRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onDocDown = (e: Event) => {
      if (wrapRef.current && !wrapRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener("pointerdown", onDocDown);
    return () => document.removeEventListener("pointerdown", onDocDown);
  }, [open]);

  return (
    <div ref={wrapRef} className="relative flex flex-col items-end">
      {/* Desktop: full basemap switcher + Layers toggle; Mobile: compact single button */}
      <div className="flex items-center gap-1 rounded-xl border border-slate-700/80 bg-slate-950/92 p-1 shadow-xl lg:backdrop-blur-xl">
        <MapIcon className="mx-1.5 hidden h-3.5 w-3.5 text-slate-400 md:block" />
        <div className="hidden items-center gap-1 md:flex">
          {BASEMAPS.map((id) => (
            <button
              key={id}
              type="button"
              onClick={() => onBasemapChange(id)}
              className={`rounded-lg px-2.5 py-1 text-[11px] font-medium capitalize transition ${
                basemap === id
                  ? "bg-sky-500 text-slate-950 font-semibold"
                  : "text-slate-300 hover:bg-slate-800 hover:text-white"
              }`}
            >
              {id}
            </button>
          ))}
        </div>
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          className={`inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-lg border px-2.5 py-1 text-[11px] font-medium transition md:ml-1 ${
            open
              ? "border-sky-400/60 bg-sky-500/20 text-sky-200"
              : "border-slate-700 bg-slate-900 text-slate-200 hover:bg-slate-800"
          }`}
        >
          <Layers className="h-3.5 w-3.5" />
          <span>Map</span>
        </button>
      </div>

      {/* Expandable Basemap (mobile) + Legend & Layer Toggles */}
      {open && (
        <div className="water-scroll absolute right-0 top-full z-50 mt-2 max-h-[72dvh] w-64 max-w-[calc(100vw-24px)] overflow-y-auto overscroll-contain rounded-2xl border border-slate-700/80 bg-slate-950/[0.97] p-3 shadow-2xl lg:bg-slate-950/94 lg:backdrop-blur-xl">
          <div className="mb-3 md:hidden">
            <div className="mb-1.5 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
              Map Style
            </div>
            <div className="grid grid-cols-4 gap-1 rounded-xl bg-slate-900 p-1">
              {BASEMAPS.map((id) => (
                <button
                  key={id}
                  type="button"
                  onClick={() => onBasemapChange(id)}
                  className={`rounded-lg py-1 text-[11px] font-medium capitalize transition ${
                    basemap === id
                      ? "bg-sky-500 text-slate-950 font-semibold"
                      : "text-slate-300 hover:bg-slate-800"
                  }`}
                >
                  {id}
                </button>
              ))}
            </div>
          </div>

          <div className="mb-2 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
            {appSection === "violations" ? "Violations Map & Legend" : "Map Layers & Legend"}
          </div>
          {appSection === "violations" && triageLayers && onToggleTriageLayer ? (
            <>
              <div className="space-y-1">
                {VIOLATION_LAYER_ITEMS.map((item) => (
                  <label
                    key={item.key}
                    className="flex cursor-pointer items-center justify-between rounded-lg px-1.5 py-1 text-xs text-slate-200 hover:bg-slate-800/70"
                  >
                    <span className="flex items-center gap-2">
                      <span className={`h-2.5 w-2.5 rounded-full ${item.color}`} />
                      <span>{item.label}</span>
                    </span>
                    <input
                      type="checkbox"
                      checked={triageLayers[item.key]}
                      onChange={() => onToggleTriageLayer(item.key)}
                      className="h-3.5 w-3.5 accent-amber-400"
                    />
                  </label>
                ))}
              </div>
              <div className="mt-2.5 space-y-1.5 border-t border-slate-800 pt-2 text-[10px] text-slate-400">
                <div className="flex items-center gap-2">
                  <span className="h-2.5 w-2.5 rounded-full bg-rose-500" />
                  <span>High Priority (Score ≥ 70)</span>
                </div>
                <div className="flex items-center gap-2">
                  <span className="h-2.5 w-2.5 rounded-full bg-amber-400" />
                  <span>Medium Priority (Score 48–69)</span>
                </div>
                <div className="flex items-center gap-2">
                  <span className="h-2.5 w-2.5 rounded-full bg-sky-400" />
                  <span>Low Priority (&lt; 48)</span>
                </div>
                <div className="pt-0.5 text-slate-500">
                  Click any site to highlight its exact area polygon and review the reasoning.
                </div>
              </div>
            </>
          ) : (
            <>
              <div className="space-y-1">
                {LAYER_ITEMS.map((item) => (
                  <label
                    key={item.key}
                    className="flex cursor-pointer items-center justify-between rounded-lg px-1.5 py-1 text-xs text-slate-200 hover:bg-slate-800/70"
                  >
                    <span className="flex items-center gap-2">
                      <span className={`h-2.5 w-2.5 rounded-full ${item.color}`} />
                      <span>{item.label}</span>
                    </span>
                    <input
                      type="checkbox"
                      checked={layers[item.key]}
                      onChange={() => onToggleLayer(item.key)}
                      className="h-3.5 w-3.5 accent-sky-400"
                    />
                  </label>
                ))}
              </div>
              <div className="mt-2.5 space-y-1 border-t border-slate-800 pt-2 text-[10px] text-slate-400">
                <div className="flex items-center gap-2">
                  <span className="inline-block h-0.5 w-6 bg-sky-400" />
                  <span>Solid = Surveyed GIS / Permit-Verified</span>
                </div>
                <div className="flex items-center gap-2">
                  <span className="inline-block h-0.5 w-6 border-t-2 border-dashed border-sky-400/80" />
                  <span>Dashed = Underground / Approximate</span>
                </div>
                <div className="pt-0.5 text-slate-500">
                  Zoom in to reveal street water mains, DTSC military parcels &amp; PFAS wells.
                </div>
              </div>
            </>
          )}
        </div>
      )}
    </div>
  );
};
