import React, { useCallback, useEffect, useState } from "react";
import {
  Check,
  Copy,
  KeyRound,
  Loader2,
  Plus,
  ShieldCheck,
  Trash2,
  X,
} from "lucide-react";
import {
  createAdminAccessCode,
  deleteAdminAccessCode,
  fetchAdminAccessCodes,
  updateAdminAccessCode,
} from "../api/water";
import type { AccessCodeRecord } from "../types/water";

interface AccessAdminModalProps {
  open: boolean;
  onClose: () => void;
}

function formatDateShort(iso?: string): string {
  if (!iso) return "Never";
  try {
    return new Date(iso).toLocaleDateString(undefined, {
      month: "short",
      day: "numeric",
      hour: "numeric",
      minute: "2-digit",
    });
  } catch {
    return iso;
  }
}

export const AccessAdminModal: React.FC<AccessAdminModalProps> = ({ open, onClose }) => {
  const [codes, setCodes] = useState<AccessCodeRecord[]>([]);
  const [gatedHosts, setGatedHosts] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [label, setLabel] = useState("");
  const [customCode, setCustomCode] = useState("");
  const [expiresHours, setExpiresHours] = useState<number>(0);
  const [creating, setCreating] = useState(false);
  const [newlyCreatedCode, setNewlyCreatedCode] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  const loadCodes = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await fetchAdminAccessCodes();
      setCodes(res.codes || []);
      setGatedHosts(res.gatedHosts || []);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load access codes");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!open) return;
    setNewlyCreatedCode(null);
    loadCodes();
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, loadCodes, onClose]);

  if (!open) return null;

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    setCreating(true);
    setError(null);
    try {
      const res = await createAdminAccessCode({
        label: label.trim() || "Guest",
        code: customCode.trim() || undefined,
        expiresHours: expiresHours || undefined,
      });
      setNewlyCreatedCode(res.code);
      setCopied(false);
      setLabel("");
      setCustomCode("");
      await loadCodes();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to create access code");
    } finally {
      setCreating(false);
    }
  };

  const handleCopy = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      // clipboard API unavailable
    }
  };

  const handleToggle = async (rec: AccessCodeRecord) => {
    try {
      await updateAdminAccessCode(rec.id, { enabled: !rec.enabled });
      await loadCodes();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to update code");
    }
  };

  const handleDelete = async (rec: AccessCodeRecord) => {
    try {
      await deleteAdminAccessCode(rec.id);
      await loadCodes();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to delete code");
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/75 p-4 backdrop-blur-sm"
      onClick={onClose}
    >
      <div
        className="flex max-h-[86dvh] w-full max-w-lg flex-col overflow-hidden rounded-3xl border border-slate-700/80 bg-[#0b1120] shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-slate-800 px-5 py-3.5">
          <div className="flex items-center gap-2.5">
            <div className="flex h-8 w-8 items-center justify-center rounded-xl border border-sky-500/35 bg-sky-500/15 text-sky-400">
              <KeyRound className="h-4 w-4" />
            </div>
            <div>
              <h2 className="text-sm font-bold text-white">Public Access Codes</h2>
              <p className="text-[11px] text-slate-400">
                {gatedHosts.length > 0
                  ? `Gating: ${gatedHosts.join(", ")}`
                  : "Internal management · Revoking a code ends active sessions immediately"}
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="water-scroll flex-1 space-y-4 overflow-y-auto p-5">
          {/* Create Form */}
          <form
            onSubmit={handleCreate}
            className="space-y-2.5 rounded-2xl border border-slate-800 bg-slate-900/70 p-3.5"
          >
            <div className="text-xs font-semibold text-white">Create Access Code</div>
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <input
                type="text"
                value={label}
                onChange={(e) => setLabel(e.target.value)}
                placeholder="Label (e.g. Friends, Demo)"
                className="rounded-xl border border-slate-700 bg-slate-950 px-3 py-1.5 text-xs text-white placeholder:text-slate-500 focus:border-sky-400 focus:outline-none"
              />
              <input
                type="text"
                value={customCode}
                onChange={(e) => setCustomCode(e.target.value)}
                placeholder="Custom code (optional — auto if blank)"
                className="rounded-xl border border-slate-700 bg-slate-950 px-3 py-1.5 font-mono text-xs text-white placeholder:font-sans placeholder:text-slate-500 focus:border-sky-400 focus:outline-none"
              />
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <select
                value={expiresHours}
                onChange={(e) => setExpiresHours(Number(e.target.value))}
                className="rounded-xl border border-slate-700 bg-slate-950 px-2.5 py-1.5 text-xs text-slate-200"
              >
                <option value={0}>Expires: Never</option>
                <option value={24}>Expires: 24 hours</option>
                <option value={24 * 7}>Expires: 7 days</option>
                <option value={24 * 30}>Expires: 30 days</option>
              </select>
              <button
                type="submit"
                disabled={creating}
                className="inline-flex items-center gap-1.5 rounded-xl bg-sky-500 px-3.5 py-1.5 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
              >
                {creating ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Plus className="h-3.5 w-3.5" />}
                Generate Code
              </button>
            </div>
          </form>

          {/* One-time Plaintext Display */}
          {newlyCreatedCode && (
            <div className="rounded-2xl border border-emerald-500/40 bg-emerald-950/30 p-3.5">
              <div className="flex items-center gap-1.5 text-xs font-bold text-emerald-200">
                <ShieldCheck className="h-4 w-4 text-emerald-400" />
                New Access Code Created (copy now — stored hashed)
              </div>
              <div className="mt-2 flex items-center justify-between gap-2 rounded-xl border border-emerald-500/30 bg-slate-950 px-3 py-2">
                <span className="select-all font-mono text-sm font-bold tracking-wider text-white">
                  {newlyCreatedCode}
                </span>
                <button
                  type="button"
                  onClick={() => handleCopy(newlyCreatedCode)}
                  className="inline-flex items-center gap-1 rounded-lg bg-emerald-500/20 px-2.5 py-1 text-xs font-semibold text-emerald-200 hover:bg-emerald-500/30"
                >
                  {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                  {copied ? "Copied" : "Copy"}
                </button>
              </div>
            </div>
          )}

          {error && (
            <div className="rounded-xl border border-rose-500/35 bg-rose-500/10 p-2.5 text-xs text-rose-200">
              {error}
            </div>
          )}

          {/* Existing Codes List */}
          <div className="space-y-2">
            <div className="flex items-center justify-between text-[11px] font-semibold uppercase tracking-wider text-slate-400">
              <span>Configured Codes ({codes.length})</span>
              {loading && <Loader2 className="h-3.5 w-3.5 animate-spin text-sky-400" />}
            </div>

            {codes.length === 0 && !loading ? (
              <div className="rounded-xl border border-slate-800 bg-slate-900/50 p-4 text-center text-xs text-slate-400">
                No access codes yet. Generate one above before sharing the public URL.
              </div>
            ) : (
              codes.map((rec) => {
                const expired = Boolean(rec.expiresAt && new Date(rec.expiresAt) < new Date());
                return (
                  <div
                    key={rec.id}
                    className="flex items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-900/70 px-3 py-2.5"
                  >
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="truncate text-xs font-bold text-white">
                          {rec.label || "Guest"}
                        </span>
                        <span className="font-mono text-[10px] text-slate-400">
                          {rec.codePreview}
                        </span>
                        <span
                          className={`rounded-full border px-1.5 py-0.5 text-[9px] font-semibold uppercase ${
                            !rec.enabled
                              ? "border-rose-500/40 bg-rose-500/15 text-rose-200"
                              : expired
                                ? "border-amber-500/40 bg-amber-500/15 text-amber-200"
                                : "border-emerald-500/40 bg-emerald-500/15 text-emerald-200"
                          }`}
                        >
                          {!rec.enabled ? "Revoked" : expired ? "Expired" : "Active"}
                        </span>
                      </div>
                      <div className="mt-0.5 text-[10px] text-slate-400">
                        Uses: {rec.useCount}
                        {rec.lastUsedAt ? ` · Last: ${formatDateShort(rec.lastUsedAt)}` : ""}
                        {rec.expiresAt ? ` · Exp: ${formatDateShort(rec.expiresAt)}` : ""}
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-1.5">
                      <button
                        type="button"
                        onClick={() => handleToggle(rec)}
                        className={`rounded-lg border px-2 py-1 text-[10px] font-semibold transition ${
                          rec.enabled
                            ? "border-amber-500/40 bg-amber-500/15 text-amber-200 hover:bg-amber-500/25"
                            : "border-emerald-500/40 bg-emerald-500/15 text-emerald-200 hover:bg-emerald-500/25"
                        }`}
                      >
                        {rec.enabled ? "Revoke" : "Re-enable"}
                      </button>
                      <button
                        type="button"
                        onClick={() => handleDelete(rec)}
                        title="Delete code"
                        className="rounded-lg border border-slate-700 bg-slate-950 p-1.5 text-slate-400 hover:border-rose-500/50 hover:text-rose-300"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                );
              })
            )}
          </div>
        </div>
      </div>
    </div>
  );
};
