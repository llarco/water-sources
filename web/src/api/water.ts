import type {
  AccessCodeRecord,
  AccessCodesListResponse,
  AuthStatusResponse,
  GeoJSONCollection,
  LookupResponse,
  OverviewResponse,
  ScreeningCandidate,
  StatusResponse,
  SuggestResponse,
  TriageOverviewResponse,
} from "../types/water";

/**
 * Derive API base relative to the current mount path so the app works identically
 * at `/` (local dev) and sub-path deployments (e.g. `/water/` behind a reverse proxy).
 */
function apiUrl(path: string): string {
  const clean = path.replace(/^\/+/, "");
  return `./${clean}`;
}

async function fetchJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const resp = await fetch(url, init);
  const data = await resp.json().catch(() => ({}));
  if (!resp.ok) {
    const msg =
      typeof data?.error === "string" ? data.error : `Request failed (${resp.status})`;
    throw new Error(msg);
  }
  return data as T;
}

export function fetchStatus(): Promise<StatusResponse> {
  return fetchJSON<StatusResponse>(apiUrl("api/status"));
}

export function fetchOverview(): Promise<OverviewResponse> {
  return fetchJSON<OverviewResponse>(apiUrl("api/overview"));
}

export function lookupAddress(address: string, magicKey?: string): Promise<LookupResponse> {
  const params = new URLSearchParams({ address });
  if (magicKey) params.set("magicKey", magicKey);
  return fetchJSON<LookupResponse>(apiUrl(`api/lookup?${params.toString()}`));
}

export function lookupCoords(
  lat: number,
  lon: number,
  label?: string,
): Promise<LookupResponse> {
  const params = new URLSearchParams({
    lat: lat.toFixed(6),
    lon: lon.toFixed(6),
  });
  if (label) params.set("address", label);
  return fetchJSON<LookupResponse>(apiUrl(`api/lookup?${params.toString()}`));
}

export function lookupPWSID(pwsid: string): Promise<LookupResponse> {
  return fetchJSON<LookupResponse>(
    apiUrl(`api/system/${encodeURIComponent(pwsid)}`),
  );
}

export function fetchSuggestions(
  query: string,
  signal?: AbortSignal,
): Promise<SuggestResponse> {
  const params = new URLSearchParams({ q: query });
  return fetchJSON<SuggestResponse>(apiUrl(`api/suggest?${params.toString()}`), { signal });
}

export function fetchWaterMains(
  bbox: [number, number, number, number],
  zoom: number,
): Promise<GeoJSONCollection> {
  const params = new URLSearchParams({
    bbox: bbox.map((n) => n.toFixed(5)).join(","),
    zoom: zoom.toFixed(1),
  });
  return fetchJSON<GeoJSONCollection>(apiUrl(`api/mains?${params.toString()}`));
}

export function vectorTileTemplate(layer: string): string {
  const base = new URL(apiUrl(`api/tiles/${encodeURIComponent(layer)}/`), window.location.href).href;
  return `${base}{z}/{x}/{y}.mvt`;
}

export function triggerIngest(): Promise<{ status: string }> {
  return fetchJSON<{ status: string }>(apiUrl("api/ingest"), { method: "POST" });
}

export function fetchTriageOverview(
  region?: string,
  county?: string,
): Promise<TriageOverviewResponse> {
  const params = new URLSearchParams();
  if (region && region !== "ALL") params.set("region", region);
  if (county && county !== "ALL") params.set("county", county);
  const qs = params.toString();
  return fetchJSON<TriageOverviewResponse>(apiUrl(`api/triage/overview${qs ? `?${qs}` : ""}`));
}

export function fetchTriageCandidateDetail(id: string): Promise<ScreeningCandidate> {
  return fetchJSON<ScreeningCandidate>(apiUrl(`api/triage/candidates/${encodeURIComponent(id)}`));
}

export function triageCandidateNaipUrl(id: string): string {
  return apiUrl(`api/triage/candidates/${encodeURIComponent(id)}/naip.jpg`);
}

export function fetchAuthStatus(): Promise<AuthStatusResponse> {
  return fetchJSON<AuthStatusResponse>(apiUrl("api/auth/status"), {
    credentials: "same-origin",
  });
}

export function loginWithAccessCode(code: string): Promise<AuthStatusResponse> {
  return fetchJSON<AuthStatusResponse>(apiUrl("api/auth/login"), {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json", "X-Requested-With": "fetch" },
    body: JSON.stringify({ code }),
  });
}

export function logoutAccessSession(): Promise<{ ok: boolean }> {
  return fetchJSON<{ ok: boolean }>(apiUrl("api/auth/logout"), {
    method: "POST",
    credentials: "same-origin",
    headers: { "X-Requested-With": "fetch" },
  });
}

export function fetchAdminAccessCodes(): Promise<AccessCodesListResponse> {
  return fetchJSON<AccessCodesListResponse>(apiUrl("api/admin/access-codes"));
}

export function createAdminAccessCode(input: {
  label: string;
  code?: string;
  expiresHours?: number;
}): Promise<{ code: string; record: AccessCodeRecord }> {
  return fetchJSON<{ code: string; record: AccessCodeRecord }>(apiUrl("api/admin/access-codes"), {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-Requested-With": "fetch" },
    body: JSON.stringify(input),
  });
}

export function updateAdminAccessCode(
  id: number,
  patch: { enabled?: boolean; label?: string },
): Promise<{ ok: boolean }> {
  return fetchJSON<{ ok: boolean }>(apiUrl(`api/admin/access-codes/${id}`), {
    method: "PATCH",
    headers: { "Content-Type": "application/json", "X-Requested-With": "fetch" },
    body: JSON.stringify(patch),
  });
}

export function deleteAdminAccessCode(id: number): Promise<{ ok: boolean }> {
  return fetchJSON<{ ok: boolean }>(apiUrl(`api/admin/access-codes/${id}`), {
    method: "DELETE",
    headers: { "X-Requested-With": "fetch" },
  });
}
