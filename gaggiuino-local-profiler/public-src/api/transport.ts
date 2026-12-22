import { S } from '../state/index.js';
import { safeLocalStorage } from '../storage.js';

// #1539: a random per-page id sent as X-GLP-Client so the server can attach it
// to the data-changed event a write produced (DataChanged.src) and this page
// can skip reacting to its own write. 16 bytes of crypto.getRandomValues, hex —
// deliberately not randomUUID(), which is unavailable on plain-http LAN pages
// (window.crypto.randomUUID is only exposed in secure contexts).
function _makeClientId(): string {
  const bytes = new Uint8Array(16);
  crypto.getRandomValues(bytes);
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
}

export const CLIENT_ID = _makeClientId();

// #1539 slice 3: the time of this page's most recent mutating request, or null
// before the first one. The status poll (live-sync's noteServerRevs) reads it so
// the revision this page's own write produced does not mark the kind dirty
// again before that write's SSE echo lands -- the echo records the revision.
let _lastWriteAt: number | null = null;

export function lastWriteAt(): number | null {
  return _lastWriteAt;
}

// #2396: GET /api/token allows 10 requests per minute per IP on the direct
// port (a fixed one-minute window; the server sends no Retry-After). A 429
// is retried once after this delay -- every token-gated boot task waits for
// the token, so a longer wait would hold the whole first render -- and a
// second refusal is explained to the user (isTokenRateLimited) instead of
// every view failing with a bare 401.
export const TOKEN_RETRY_DELAY_MS = 5000;

let _tokenRateLimited = false;

async function _fetchTokenWithRetry(headers: Record<string, string>): Promise<Response> {
  const first = await fetch('api/token', { headers });
  if (first.status !== 429) return first;
  await new Promise<void>(resolve => { setTimeout(resolve, TOKEN_RETRY_DELAY_MS); });
  return fetch('api/token', { headers });
}

export async function initToken(): Promise<void> {
  // Migration for pre-#522 installs: the token used to be cached in
  // localStorage under this key. Idempotent no-op once the key is gone.
  safeLocalStorage.removeItem('glp_token');
  try {
    // /api/token answers any caller that can reach the port by default (#533),
    // so a fresh token is normally available on every load — no need to
    // persist it (#522). #803: if the add-on's expose_api_port option is
    // turned off, this fetch 403s for a session that didn't arrive via HA
    // Ingress, and S.glpToken simply stays empty for the rest of this
    // session — see the backend's ingress-trust check (go/internal/auth) and go/internal/system's
    // GET /api/token.
    const headers: Record<string, string> = S.glpToken ? { 'X-GLP-Token': S.glpToken } : {};
    const r = await _fetchTokenWithRetry(headers);
    // #2396: remembered so the views can explain the missing token instead
    // of showing a bare "HTTP 401" (see isTokenRateLimited below).
    _tokenRateLimited = r.status === 429;
    if (r.ok) {
      const s = (await r.json()) as { apiToken?: string };
      // Re-check against the current value (not the pre-fetch snapshot used for
      // `headers` above) before writing — required by require-atomic-updates:
      // S.glpToken could have been changed by a concurrent initToken() call
      // while this fetch was in flight, and this keeps the write correct
      // instead of racing on stale data.
      if (s.apiToken && s.apiToken !== S.glpToken) {
        S.glpToken = s.apiToken;
      }
    }
  } catch { /* ignore */ }
}

// #1615: a caller's headers as a plain record, whichever HeadersInit form
// they came in. Spreading a Headers instance (or an entries array) into an
// object literal silently drops its entries; a plain object passes through
// unchanged, names and all.
function _headerRecord(init: HeadersInit | undefined): Record<string, string> {
  if (init instanceof Headers) return Object.fromEntries(init.entries());
  if (Array.isArray(init)) return Object.fromEntries(init);
  return { ...init };
}

export async function apiFetch(url: string, opts: RequestInit = {}): Promise<Response> {
  // #1539: identify this page on writes only (GET/HEAD are not data changes),
  // so the server can tag the resulting data-changed event with our id and we
  // skip the echo. Same header merge as the token below.
  const method = (opts.method ?? 'GET').toUpperCase();
  if (method !== 'GET' && method !== 'HEAD') {
    _lastWriteAt = Date.now();
    opts = { ...opts, headers: { ..._headerRecord(opts.headers), 'X-GLP-Client': CLIENT_ID } };
  }
  if (S.glpToken) opts = { ...opts, headers: { ..._headerRecord(opts.headers), 'X-GLP-Token': S.glpToken } };
  return fetch(url, opts);
}

// #1626: not through apiFetch, which would count the ticket as a data write.
export function fetchEventTicket(token: string): Promise<Response> {
  return fetch('api/events/ticket', { method: 'POST', headers: { 'X-GLP-Token': token } });
}

export interface ApiFetchToBlobOptions {
  opts?: RequestInit | undefined;
  onProgress?: ((received: number, total: number | null) => void) | undefined;
  estimateHeader?: string | undefined;
}

export type ApiFetchToBlobResult =
  | { ok: false; status: number; errorText: string }
  | { ok: true; status: number; blob: Blob; headers: Headers };

// apiFetchToBlob runs a request through apiFetch and reads the response body
// as a Blob, reporting download progress along the way. `total` passed to
// onProgress is the Content-Length if present, else the value of the
// `estimateHeader` response header (POST /api/backup's approximate
// X-GLP-Backup-Estimate — the Node backend never sends it), else null for
// "indeterminate". A non-numeric/zero header is treated as null too.
//
// The whole body is buffered in browser memory before the caller builds an
// object-URL download from the returned Blob. That is acceptable for the
// tens-of-MB database/backup files this is used for, not for a
// general-purpose streaming download.
export async function apiFetchToBlob(
  url: string,
  { opts = {}, onProgress, estimateHeader }: ApiFetchToBlobOptions = {},
): Promise<ApiFetchToBlobResult> {
  const r = await apiFetch(url, opts);
  if (!r.ok) {
    return { ok: false, status: r.status, errorText: await r.text().catch(() => '') };
  }
  // Safari <14.1 / JSDOM: no streaming body reader — fall back to r.blob(),
  // which still works, just without progress events.
  if (!r.body || typeof r.body.getReader !== 'function') {
    return { ok: true, status: r.status, blob: await r.blob(), headers: r.headers };
  }

  const finitePositive = (v: number): number | null => (Number.isFinite(v) && v > 0 ? v : null);
  const total = finitePositive(Number(r.headers.get('Content-Length')))
    ?? (estimateHeader ? finitePositive(Number(r.headers.get(estimateHeader))) : null);

  const reader = r.body.getReader();
  const chunks: Uint8Array<ArrayBuffer>[] = [];
  let received = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    chunks.push(value);
    received += value.length;
    onProgress?.(received, total);
  }
  const type = r.headers.get('Content-Type') || 'application/octet-stream';
  return { ok: true, status: r.status, blob: new Blob(chunks, { type }), headers: r.headers };
}

export interface ApiUploadOptions {
  method?: string;
  headers?: Record<string, string>;
  body?: XMLHttpRequestBodyInit | null;
  onProgress?: (loaded: number, total: number) => void;
}

export interface ApiUploadResult {
  ok: boolean;
  status: number;
  text: string;
}

// apiUpload sends a body via XMLHttpRequest so upload progress
// (xhr.upload.onprogress) is observable — fetch() has no equivalent. It
// mirrors apiFetch's X-GLP-Token injection and forwards any custom headers.
// All mutable state stays inside the executor (require-atomic-updates).
export function apiUpload(
  url: string,
  { method = 'POST', headers = {}, body, onProgress }: ApiUploadOptions = {},
): Promise<ApiUploadResult> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open(method, url);
    // #1539: apiUpload is always a write, so it always identifies this page.
    _lastWriteAt = Date.now();
    xhr.setRequestHeader('X-GLP-Client', CLIENT_ID);
    if (S.glpToken) xhr.setRequestHeader('X-GLP-Token', S.glpToken);
    for (const [k, v] of Object.entries(headers)) xhr.setRequestHeader(k, v);
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) onProgress?.(e.loaded, e.total);
    };
    xhr.onload = () => resolve({
      ok: xhr.status >= 200 && xhr.status < 300,
      status: xhr.status,
      text: xhr.responseText,
    });
    xhr.onerror = () => reject(new Error('network error'));
    // #1615: an aborted request (e.g. the page navigating away) fires neither
    // onload nor onerror, so without this the promise never settled.
    xhr.onabort = () => reject(new Error('upload aborted'));
    xhr.send(body);
  });
}

// #807: "this session can't talk to the API because expose_api_port is off".
// Both inputs are already client-side: S.apiPortExposed mirrors the add-on
// option via the deliberately-public /api/status (components/status.ts), and
// an empty S.glpToken means initToken()'s /api/token fetch was refused for
// this (non-Ingress) session. Callers pass the failed response's status so a
// plain 401/403 from any other cause still surfaces as itself; omitting it
// asks the plain "is this session in that state" question, which is what the
// app-wide banner needs.
export function isApiPortBlocked(status?: number | null): boolean {
  if (status != null && status !== 401 && status !== 403) return false;
  return S.apiPortExposed === false && !S.glpToken;
}

// #2396: "this session has no token because GET /api/token answered 429,
// its one retry included". Same contract as isApiPortBlocked(): a passed
// status other than 401 stays itself, no status asks the plain session
// question, and a held token always wins. A 403 never counts here: that is
// the closed direct port, which isApiPortBlocked() explains.
export function isTokenRateLimited(status?: number | null): boolean {
  if (status != null && status !== 401) return false;
  return _tokenRateLimited && !S.glpToken;
}
