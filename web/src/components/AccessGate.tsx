import React, { useState } from "react";
import { AlertCircle, Droplets, KeyRound, Loader2 } from "lucide-react";
import { loginWithAccessCode } from "../api/water";
import type { AuthStatusResponse } from "../types/water";

interface AccessGateProps {
  onAuthenticated: (status: AuthStatusResponse) => void;
}

export const AccessGate: React.FC<AccessGateProps> = ({ onAuthenticated }) => {
  const [code, setCode] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = code.trim();
    if (!trimmed) {
      setError("Please enter your access code.");
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const status = await loginWithAccessCode(trimmed);
      onAuthenticated(status);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Invalid access code");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 flex items-center justify-center bg-[#090d16] px-4">
      <div className="w-full max-w-sm rounded-3xl border border-slate-800 bg-[#0b1120] p-6 shadow-2xl">
        <div className="flex items-center gap-3">
          <div className="flex h-10 w-10 items-center justify-center rounded-2xl border border-sky-500/35 bg-sky-500/15 text-sky-400">
            <Droplets className="h-5 w-5" />
          </div>
          <div>
            <h1 className="text-base font-bold text-white">California Water Sources</h1>
            <p className="text-xs text-slate-400">Private Preview · Access Code Required</p>
          </div>
        </div>

        <p className="mt-4 text-xs leading-relaxed text-slate-300">
          Enter an access code to explore California public drinking water utilities, aqueducts,
          reservoirs, and SWRCB data.
        </p>

        <form onSubmit={handleSubmit} className="mt-4 space-y-3">
          <div className="relative">
            <KeyRound className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-500" />
            <input
              type="text"
              autoFocus
              autoComplete="one-time-code"
              autoCapitalize="characters"
              spellCheck={false}
              value={code}
              onChange={(e) => setCode(e.target.value)}
              placeholder="e.g. WTR-XXXX-XXXX"
              className="w-full rounded-xl border border-slate-700 bg-slate-950 py-2.5 pl-9 pr-3 font-mono text-sm tracking-wider text-white placeholder:font-sans placeholder:tracking-normal placeholder:text-slate-500 focus:border-sky-400 focus:outline-none"
            />
          </div>

          {error && (
            <div className="flex items-start gap-2 rounded-xl border border-rose-500/35 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
              <AlertCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-rose-400" />
              <span>{error}</span>
            </div>
          )}

          <button
            type="submit"
            disabled={submitting}
            className="flex w-full items-center justify-center gap-2 rounded-xl bg-sky-500 py-2.5 text-sm font-semibold text-slate-950 transition hover:bg-sky-400 disabled:opacity-60"
          >
            {submitting ? (
              <>
                <Loader2 className="h-4 w-4 animate-spin" />
                Verifying…
              </>
            ) : (
              "Continue"
            )}
          </button>
        </form>
      </div>
    </div>
  );
};
