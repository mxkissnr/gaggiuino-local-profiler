import { apiFetch, jsonBody, pathSeg } from './fetch.js';
import { apiFetchToBlob, apiUpload } from './transport.js';
import type { ApiFetchToBlobResult, ApiUploadResult } from './transport.js';
import type { UiPrefs } from './types.js';

// Catch-all typed client for the `system` domain (go/internal/system — the
// routes that package registers outside dedicated feature packages) plus the
// remaining small domains: status, switch/preheat/live-data, version, menu,
// achievements, import, demo, backup and the Dev Tools debug endpoints.
// Package A3d of the TS migration (#1110).
//
// Two shapes, chosen per call site exactly as in A3b/A3c:
//   - a helper returns the raw Response when the caller inspects `ok`/status
//     or reads the server's error body;
//   - a helper resolves to a typed domain value (or null) when the caller
//     only consumes the parsed body.
// The progress-aware transfers go through api/transport.ts's
// apiFetchToBlob/apiUpload, which is why the URL/header building for them
// lives here rather than in the components.

// ── Status / power / sync ────────────────────────────────────────────────

// 'all'/null/undefined mean "no machine given": the server then uses the
// default machine. Shared by the status and switch helpers below.
function machineQuery(machineId?: string | number | null): string {
  return (machineId != null && machineId !== 'all')
    ? `?machineId=${encodeURIComponent(String(machineId))}`
    : '';
}

/**
 * GET /api/status[/?machineId=...] — the app-wide status poll. An explicit
 * `machineId` scopes the status dot/hostname fields to that machine;
 * 'all'/null/undefined fall back to the unscoped (default-machine) call.
 */
export function getStatus(machineId?: string | number | null): Promise<Response> {
  const qs = machineQuery(machineId);
  return apiFetch(`api/status${qs}`);
}

/** GET /api/switch[?machineId=...] — a machine's power-switch state
 *  (`{ configured, state }`); 'all'/null/undefined read the default machine's (#2202). */
export function getSwitch(machineId?: string | number | null): Promise<Response> {
  const qs = machineQuery(machineId);
  return apiFetch(`api/switch${qs}`);
}

/** POST /api/switch/toggle[?machineId=...] — flip a machine's power switch;
 *  'all'/null/undefined flip the default machine's (#2202). */
export function toggleSwitch(machineId?: string | number | null): Promise<Response> {
  const qs = machineQuery(machineId);
  return apiFetch(`api/switch/toggle${qs}`, { method: 'POST' });
}

/** POST /api/sync — force a shot sync; a 429 carries the throttle error body. */
export function triggerSync(): Promise<Response> {
  return apiFetch('api/sync', { method: 'POST' });
}

// ── Live data (#325) ─────────────────────────────────────────────────────

/** GET /api/preheat — the preheat widget's data; machineId reads a non-default machine (#2247). */
export function getPreheat(machineId?: number): Promise<Response> {
  return apiFetch(machineId === undefined ? 'api/preheat' : `api/preheat?machineId=${pathSeg(machineId)}`);
}

/** GET /api/live/data — one poll of the live shot state; machineId reads a non-default machine (#2247). */
export function getLiveData(machineId?: number): Promise<Response> {
  return apiFetch(machineId === undefined ? 'api/live/data' : `api/live/data?machineId=${pathSeg(machineId)}`);
}

// ── Version / menu / achievements ────────────────────────────────────────

/** GET /api/version — the add-on's update-check payload. */
export function getVersion(): Promise<Response> {
  return apiFetch('api/version');
}

/** GET /api/achievements?lang=... — the badge catalogue, localized. */
export function getAchievements(lang: string): Promise<Response> {
  return apiFetch(`api/achievements?lang=${encodeURIComponent(lang)}`);
}

// ── Import-from-URL provider settings (go/internal/import) ───────────────

/** GET /api/import/url?url=... — parse a shop URL; a 400 means "unsupported URL". */
export function importFromUrl(url: string): Promise<Response> {
  return apiFetch(`api/import/url?url=${encodeURIComponent(url)}`);
}

/** POST /api/import/paste — parse product data the user pasted; stores nothing. */
export function importFromPaste(url: string, text: string): Promise<Response> {
  return apiFetch('api/import/paste', jsonBody({ url, text }));
}

/** GET /api/import/settings — enabled providers and custom Shopify domains. */
export function getImportSettings(): Promise<Response> {
  return apiFetch('api/import/settings');
}

/** POST /api/import/settings — save provider toggles / custom domains (a partial body is deliberate). */
export function saveImportSettings(payload: unknown): Promise<Response> {
  return apiFetch('api/import/settings', jsonBody(payload));
}

// ── Shared UI preferences (#1375) ────────────────────────────────────────

/**
 * GET /api/ui-prefs — the per-install UI choices (a flat key/value object).
 * The response body is the generated `UiPrefs` map (schema.gen.ts).
 */
export function getUiPrefs(): Promise<Response> {
  return apiFetch('api/ui-prefs');
}

export interface SaveUiPrefsOptions {
  /** Send with `keepalive` so the browser may finish the PUT while the page unloads. */
  keepalive?: boolean | undefined;
}

/** PUT /api/ui-prefs — partial update; a `null` value deletes that key. */
export function saveUiPrefs(payload: UiPrefs, opts: SaveUiPrefsOptions = {}): Promise<Response> {
  const init: RequestInit = {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  };
  if (opts.keepalive) init.keepalive = true;
  return apiFetch('api/ui-prefs', init);
}

// ── Demo mode (#274) ─────────────────────────────────────────────────────

/** POST /api/demo/seed — seed the demo dataset. */
export function seedDemoData(): Promise<Response> {
  return apiFetch('api/demo/seed', { method: 'POST' });
}

/** POST /api/demo/end — tear the demo dataset back down. */
export function endDemoData(): Promise<Response> {
  return apiFetch('api/demo/end', { method: 'POST' });
}

// ── Backup / restore (go/internal/backup) ────────────────────────────────

export interface BackupRequestOptions {
  sections?: unknown;
  passphrase?: string | undefined;
  onProgress?: ((received: number, total: number | null) => void) | undefined;
}

/**
 * POST /api/backup — build and download the zip bundle. Buffered through
 * apiFetchToBlob, so the caller gets the progress events and the whole Blob
 * at once. X-GLP-Backup-Estimate is the Go backend's approximate size (the
 * frozen Node backend omits it, leaving the bar indeterminate).
 */
export function requestBackup({ sections, passphrase, onProgress }: BackupRequestOptions): Promise<ApiFetchToBlobResult> {
  return apiFetchToBlob('api/backup', {
    opts: {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ sections, passphrase }),
    },
    estimateHeader: 'X-GLP-Backup-Estimate',
    onProgress,
  });
}

/** GET /api/shot-donation — the anonymised shot donation file (#2220); since = YYYY-MM-DD, or null for all rated shots. */
export function getShotDonation(since: string | null): Promise<Response> {
  return apiFetch(since ? `api/shot-donation?since=${encodeURIComponent(since)}` : 'api/shot-donation');
}

/**
 * The restore result shape: a real Response for the JSON/dry-run paths, or
 * the `{ ok, status, json() }` facade apiUpload is adapted into for the
 * progress-reporting zip upload — the shape backup-modal.ts already expects.
 */
export type RestoreResponse = {
  ok: boolean;
  status: number;
  json: () => Promise<unknown>;
};

export interface RestoreRequestOptions {
  /** Full restore bundle (non-zip path). */
  bundle?: Record<string, unknown> | undefined;
  zipBytes?: ArrayBuffer | null;
  sections?: unknown;
  passphrase?: string | undefined;
  dryRun?: boolean | undefined;
  /** #2288: also apply the backup's MQTT broker settings and login. */
  restoreMqtt?: boolean | undefined;
  onProgress?: ((loaded: number, total: number) => void) | undefined;
}

/**
 * Standard base64 of a passphrase's UTF-8 bytes for the X-GLP-Passphrase-B64
 * header. A header value can only carry ISO-8859-1 bytes, so a non-ASCII
 * passphrase (umlauts, €, …) would otherwise arrive mangled or make the
 * request itself throw; TextEncoder + btoa over the byte string is used
 * instead of Uint8Array.prototype.toBase64, which older HA companion-app
 * webviews lack.
 */
function passphraseToBase64(passphrase: string): string {
  const bytes = new TextEncoder().encode(passphrase);
  let binary = '';
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary);
}

/**
 * POST /api/restore — preview (dryRun) or apply a restore. A zip upload with
 * a progress callback goes through apiUpload (XHR) and is adapted to the
 * Response-like facade; everything else uses apiFetch. Header building for
 * the zip path (sections/passphrase/dry-run) is centralized here.
 */
export function postRestore({
  bundle, zipBytes, sections, passphrase, dryRun, restoreMqtt, onProgress,
}: RestoreRequestOptions): Promise<RestoreResponse> {
  if (zipBytes) {
    const headers: Record<string, string> = { 'Content-Type': 'application/zip' };
    if (sections !== undefined) headers['X-GLP-Sections'] = JSON.stringify(sections);
    if (passphrase !== undefined) headers['X-GLP-Passphrase-B64'] = passphraseToBase64(passphrase);
    if (dryRun) headers['X-GLP-Dry-Run'] = 'true';
    if (restoreMqtt) headers['X-GLP-Restore-Mqtt'] = 'true';
    if (onProgress) {
      return apiUpload('api/restore', { method: 'POST', headers, body: zipBytes, onProgress })
        .then(res => ({
          ok: res.ok,
          status: res.status,
          json: () => Promise.resolve(JSON.parse(res.text || '{}') as unknown),
        }));
    }
    return apiFetch('api/restore', { method: 'POST', headers, body: zipBytes });
  }
  return apiFetch('api/restore', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    // restoreMqtt is always sent as a boolean, after the bundle, so a
    // restoreMqtt key inside an uploaded .json file can never opt in (#2288).
    body: JSON.stringify({ ...bundle, dryRun, sections, passphrase, restoreMqtt: restoreMqtt === true }),
  });
}

// ── Dev Tools database transfer (#960, #755) ─────────────────────────────

/** GET /api/debug/export-db — stream the SQLite file down with progress. */
export function exportDevDb(
  onProgress: (received: number, total: number | null) => void,
): Promise<ApiFetchToBlobResult> {
  return apiFetchToBlob('api/debug/export-db', { onProgress });
}

/** POST /api/debug/import-db — upload a replacement SQLite file with progress. */
export function importDevDb(
  bytes: ArrayBuffer,
  onProgress: (loaded: number, total: number) => void,
): Promise<ApiUploadResult> {
  return apiUpload('api/debug/import-db', {
    method: 'POST',
    headers: { 'Content-Type': 'application/octet-stream' },
    body: bytes,
    onProgress,
  });
}
