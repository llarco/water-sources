import React, { useEffect, useRef, useState } from "react";
import { Building2, Loader2, LocateFixed, MapPin, Search, X } from "lucide-react";
import { fetchSuggestions } from "../api/water";
import type { SuggestResponse } from "../types/water";

interface SearchBarProps {
  value: string;
  loading: boolean;
  locating?: boolean;
  dropdownDirection?: "up" | "down";
  compactPresets?: boolean;
  onChange: (v: string) => void;
  onSearchAddress: (address: string, magicKey?: string) => void;
  onSelectCoords: (lat: number, lon: number, label: string) => void;
  onSelectPWSID: (pwsid: string) => void;
  onUseMyLocation?: () => void;
}

const PRESETS = [
  {
    label: "Presidio SF",
    address: "1235 Ramsel Ct, San Francisco, CA 94129",
  },
  {
    label: "Oakland",
    address: "1 Frank H Ogawa Plaza, Oakland, CA 94612",
  },
  {
    label: "Sacramento",
    address: "1315 10th St, Sacramento, CA 95814",
  },
  {
    label: "Fresno",
    address: "2600 Fresno St, Fresno, CA 93721",
  },
  {
    label: "Bakersfield",
    address: "1600 Truxtun Ave, Bakersfield, CA 93301",
  },
  {
    label: "Santa Barbara",
    address: "735 Anacapa St, Santa Barbara, CA 93101",
  },
  {
    label: "Monterey",
    address: "580 Pacific St, Monterey, CA 93940",
  },
  {
    label: "Redding",
    address: "777 Cypress Ave, Redding, CA 96001",
  },
];

export const SearchBar: React.FC<SearchBarProps> = ({
  value,
  loading,
  locating = false,
  dropdownDirection = "down",
  compactPresets = false,
  onChange,
  onSearchAddress,
  onSelectCoords,
  onSelectPWSID,
  onUseMyLocation,
}) => {
  const [suggest, setSuggest] = useState<SuggestResponse | null>(null);
  const [open, setOpen] = useState(false);
  const [suggesting, setSuggesting] = useState(false);
  const timerRef = useRef<number | null>(null);
  const abortRef = useRef<AbortController | null>(null);
  const wrapRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const touchStartRef = useRef<{ x: number; y: number } | null>(null);
  const lastTouchSelectRef = useRef<number>(0);

  useEffect(() => {
    const onDocPointerDown = (e: Event) => {
      if (wrapRef.current && !wrapRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener("pointerdown", onDocPointerDown);
    return () => {
      document.removeEventListener("pointerdown", onDocPointerDown);
      if (timerRef.current) window.clearTimeout(timerRef.current);
      abortRef.current?.abort();
    };
  }, []);

  const cancelPendingSuggest = () => {
    if (timerRef.current) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    if (abortRef.current) {
      abortRef.current.abort();
      abortRef.current = null;
    }
    setSuggesting(false);
  };

  const handleInputChange = (next: string) => {
    onChange(next);
    cancelPendingSuggest();
    const trimmed = next.trim();
    if (trimmed.length < 2) {
      setSuggest(null);
      setOpen(false);
      return;
    }
    setSuggesting(true);
    timerRef.current = window.setTimeout(async () => {
      const controller = new AbortController();
      abortRef.current = controller;
      try {
        const res = await fetchSuggestions(trimmed, controller.signal);
        if (controller.signal.aborted) return;
        setSuggest(res);
        setOpen(
          res.suggestions.length > 0 ||
            res.systems.length > 0 ||
            trimmed.length >= 3,
        );
      } catch (err) {
        if (err instanceof DOMException && err.name === "AbortError") return;
        setSuggest(null);
      } finally {
        if (abortRef.current === controller) {
          setSuggesting(false);
        }
      }
    }, 150);
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!value.trim()) return;
    cancelPendingSuggest();
    setOpen(false);
    inputRef.current?.blur();
    onSearchAddress(value.trim());
  };

  const selectAddressSuggestion = (s: SuggestResponse["suggestions"][number]) => {
    cancelPendingSuggest();
    setOpen(false);
    onChange(s.label);
    inputRef.current?.blur();
    if (s.lat !== 0 || s.lon !== 0) {
      onSelectCoords(s.lat, s.lon, s.label);
    } else {
      onSearchAddress(s.label, s.magicKey);
    }
  };

  const selectSystemSuggestion = (sys: SuggestResponse["systems"][number]) => {
    cancelPendingSuggest();
    setOpen(false);
    onChange(sys.name);
    inputRef.current?.blur();
    onSelectPWSID(sys.pwsid);
  };

  const makeTapHandlers = (action: () => void) => ({
    onMouseDown: (e: React.MouseEvent) => {
      // Prevent input blur before click fires so the viewport/keyboard doesn't shift.
      e.preventDefault();
    },
    onTouchStart: (e: React.TouchEvent) => {
      const t = e.touches[0];
      touchStartRef.current = t ? { x: t.clientX, y: t.clientY } : null;
    },
    onTouchEnd: (e: React.TouchEvent) => {
      const start = touchStartRef.current;
      touchStartRef.current = null;
      const t = e.changedTouches[0];
      if (start && t) {
        const dx = Math.abs(t.clientX - start.x);
        const dy = Math.abs(t.clientY - start.y);
        if (dx > 12 || dy > 12) return; // user was scrolling the dropdown
      }
      e.preventDefault();
      e.stopPropagation();
      lastTouchSelectRef.current = Date.now();
      action();
    },
    onClick: (e: React.MouseEvent) => {
      if (Date.now() - lastTouchSelectRef.current < 500) {
        e.preventDefault();
        return;
      }
      action();
    },
  });

  const renderDropdownPanel = (inFlowMobile: boolean) => {
    if (!open || !suggest) return null;
    return (
      <div
        className={
          inFlowMobile
            ? "water-scroll mb-2 max-h-[42dvh] overflow-y-auto overscroll-contain rounded-xl border border-slate-700/80 bg-slate-900/95 shadow-2xl touch-manipulation"
            : "water-scroll absolute left-0 right-0 top-full z-50 mt-1.5 max-h-[55vh] overflow-y-auto overscroll-contain rounded-xl border border-slate-700/80 bg-slate-900/95 shadow-2xl backdrop-blur-xl touch-manipulation"
        }
      >
        {suggest.suggestions.length === 0 && suggest.systems.length === 0 ? (
          <div className="px-3 py-2.5 text-xs text-slate-400">
            No covered CA addresses or water systems match{" "}
            <span className="font-medium text-slate-200">&ldquo;{value.trim()}&rdquo;</span>.
          </div>
        ) : (
          <>
            {suggest.suggestions.length > 0 && (
              <div className="p-1.5">
                <div className="px-2 py-1 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
                  Covered Addresses
                </div>
                {suggest.suggestions.map((s, idx) => (
                  <button
                    key={idx}
                    type="button"
                    {...makeTapHandlers(() => selectAddressSuggestion(s))}
                    className="flex w-full touch-manipulation items-start gap-2 rounded-lg px-2 py-2 text-left text-xs text-slate-200 active:bg-slate-700/80 hover:bg-slate-800"
                  >
                    <MapPin className="mt-0.5 h-3.5 w-3.5 shrink-0 text-rose-400" />
                    <div className="min-w-0 flex-1">
                      <div className="line-clamp-2">{s.label}</div>
                      {s.systemName && (
                        <div className="truncate text-[10px] text-sky-400/90">
                          {s.systemName}
                        </div>
                      )}
                    </div>
                  </button>
                ))}
              </div>
            )}
            {suggest.systems.length > 0 && (
              <div
                className={`${
                  suggest.suggestions.length > 0 ? "border-t border-slate-800 " : ""
                }p-1.5`}
              >
                <div className="px-2 py-1 text-[10px] font-semibold uppercase tracking-wider text-slate-400">
                  Water Systems (SWRCB)
                </div>
                {suggest.systems.map((sys) => (
                  <button
                    key={sys.pwsid}
                    type="button"
                    {...makeTapHandlers(() => selectSystemSuggestion(sys))}
                    className="flex w-full touch-manipulation items-center gap-2 rounded-lg px-2 py-2 text-left text-xs text-slate-200 active:bg-slate-700/80 hover:bg-slate-800"
                  >
                    <Building2 className="h-3.5 w-3.5 shrink-0 text-sky-400" />
                    <span className="truncate font-medium">{sys.name}</span>
                    <span className="ml-auto shrink-0 font-mono text-[10px] text-slate-400">
                      {sys.pwsid}
                    </span>
                  </button>
                ))}
              </div>
            )}
          </>
        )}
      </div>
    );
  };

  return (
    <div ref={wrapRef} className="space-y-2">
      {/* On mobile (dropdownDirection === "up"), render suggestions IN FLOW inside the bottom sheet
          so iOS WebKit never clips/swallows taps outside a backdrop-blur container or during keyboard dismiss. */}
      {dropdownDirection === "up" && renderDropdownPanel(true)}

      <div className="flex items-center gap-1.5">
        <form onSubmit={handleSubmit} className="relative flex-1">
          <div className="relative flex items-center">
            {suggesting ? (
              <Loader2 className="pointer-events-none absolute left-3 h-4 w-4 animate-spin text-sky-400" />
            ) : (
              <Search className="pointer-events-none absolute left-3 h-4 w-4 text-slate-400" />
            )}
            <input
              ref={inputRef}
              type="search"
              enterKeyHint="search"
              autoComplete="off"
              autoCorrect="off"
              spellCheck={false}
              value={value}
              onChange={(e) => handleInputChange(e.target.value)}
              onFocus={() => {
                if (suggest && (suggest.suggestions.length > 0 || suggest.systems.length > 0)) {
                  setOpen(true);
                }
              }}
              placeholder="Enter CA address or water system..."
              className="w-full touch-manipulation rounded-xl border border-slate-700/80 bg-slate-900/90 py-2.5 pl-9 pr-20 text-base sm:text-sm text-slate-100 placeholder-slate-400 shadow-inner outline-none transition focus:border-sky-400/80 focus:ring-2 focus:ring-sky-500/20 [&::-webkit-search-cancel-button]:hidden"
            />
            {value && !loading && (
              <button
                type="button"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => {
                  cancelPendingSuggest();
                  onChange("");
                  setSuggest(null);
                  setOpen(false);
                }}
                aria-label="Clear search"
                className="absolute right-14 touch-manipulation rounded-md p-1 text-slate-400 hover:bg-slate-800 hover:text-slate-200"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            )}
            <button
              type="submit"
              disabled={loading || !value.trim()}
              className="absolute right-1.5 inline-flex touch-manipulation items-center gap-1 rounded-lg bg-sky-500 px-2.5 py-1.5 text-xs font-semibold text-slate-950 transition hover:bg-sky-400 disabled:cursor-not-allowed disabled:opacity-50"
            >
              {loading ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : "Trace"}
            </button>
          </div>

          {dropdownDirection === "down" && renderDropdownPanel(false)}
        </form>

        {onUseMyLocation && (
          <button
            type="button"
            disabled={loading || locating}
            onClick={() => {
              setOpen(false);
              onUseMyLocation();
            }}
            title="Use my current location"
            aria-label="Use my current location"
            className="inline-flex h-[42px] shrink-0 items-center justify-center gap-1.5 rounded-xl border border-sky-500/40 bg-sky-500/15 px-3 text-xs font-semibold text-sky-200 transition hover:bg-sky-500/25 disabled:opacity-50"
          >
            {locating ? (
              <Loader2 className="h-4 w-4 animate-spin text-sky-300" />
            ) : (
              <LocateFixed className="h-4 w-4 text-sky-300" />
            )}
            <span className="hidden sm:inline">Locate</span>
          </button>
        )}
      </div>

      <div
        className={
          compactPresets
            ? "no-scrollbar flex items-center gap-1.5 overflow-x-auto pb-0.5"
            : "flex flex-wrap items-center gap-1.5"
        }
      >
        <span className="shrink-0 text-[11px] font-medium text-slate-400">Try:</span>
        {PRESETS.map((p) => (
          <button
            key={p.label}
            type="button"
            disabled={loading}
            onClick={() => {
              onChange(p.address);
              setOpen(false);
              onSearchAddress(p.address);
            }}
            className="shrink-0 rounded-full border border-slate-700/70 bg-slate-800/70 px-2.5 py-0.5 text-[11px] font-medium text-slate-300 transition hover:border-sky-400/60 hover:bg-sky-500/15 hover:text-sky-200 disabled:opacity-50"
          >
            {p.label}
          </button>
        ))}
      </div>
    </div>
  );
};
