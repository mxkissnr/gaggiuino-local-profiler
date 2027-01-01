import { apiFetch, jsonBody, jsonOrNull, pathSeg } from './fetch.js';
import type {
  FirmwareProgress, FirmwareVersion, Machine, MachineControlSettings, MachineProfile, MachineProfileList,
  MachineSaveInput, MachineSystemSettings,
} from './types.js';

// Typed client for the `machines` domain (go/internal/machines — every route
// that package registers: /api/machines* plus /api/machine/*). Package A3c of
// the TS migration (#1110).
//
// Note the deliberate split: `api/switch`, `api/preheat` and `api/live/data`
// are NOT here even though they sound machine-related — actual route
// registration puts them in go/internal/system (system/switch.go,
// system/preheat.go, system/poll.go), so they stay for A3d's system client.
//
// URL building and the `?machineId=` query-param handling live here so the
// views/components never assemble an endpoint string. Helpers whose result the
// caller inspects (ok/status/json for an error body) return the raw Response
// unchanged; the rest parse their body into the domain type and resolve to
// null on a non-ok response, matching api/shots.ts.

// ── Machine registry ─────────────────────────────────────────────────────

/** GET /api/machines — every registered machine. Null on a non-ok response. */
export async function listMachines(): Promise<Machine[] | null> {
  return jsonOrNull<Machine[]>(await apiFetch('api/machines'));
}

/**
 * POST/PUT /api/machines[/{id}] — create (`id` null) or update a machine. A
 * save never starts a shot import; the poller's regular sync picks the
 * machine up (#731). Returns the raw Response: the caller reads the saved
 * id and the server's error body off it.
 */
export function saveMachine(id: string | number | null, payload: MachineSaveInput): Promise<Response> {
  return apiFetch(id ? `api/machines/${pathSeg(id)}` : 'api/machines', jsonBody(payload, id ? 'PUT' : 'POST'));
}

/** POST /api/machines/{id}/test — connection test; the caller reads `{ reachable }` off the raw Response. */
export function testMachine(id: string | number): Promise<Response> {
  return apiFetch(`api/machines/${pathSeg(id)}/test`, { method: 'POST' });
}

/** POST /api/machines/{id}/new-shot-epoch — the stalled-sync button (#2351); 409 with code not_stalled means nothing was left to do. */
export function startNewShotEpoch(id: string | number): Promise<Response> {
  return apiFetch(`api/machines/${pathSeg(id)}/new-shot-epoch`, { method: 'POST' });
}

/** GET /api/machines/{id}/ingest-token — when an "other" machine's token was created (#2602); null without one. */
export async function getIngestTokenCreatedAt(id: string | number): Promise<number | null> {
  const body = await jsonOrNull<{ createdAt: number | null }>(await apiFetch(`api/machines/${pathSeg(id)}/ingest-token`));
  return body?.createdAt ?? null;
}

/** POST /api/machines/{id}/ingest-token — a new token, readable this once; ends the old one. Null on a non-ok response. */
export async function createIngestToken(id: string | number): Promise<string | null> {
  const body = await jsonOrNull<{ token: string }>(await apiFetch(`api/machines/${pathSeg(id)}/ingest-token`, { method: 'POST' }));
  return body?.token ?? null;
}

/** POST /api/machines/{id}/default — reassign the default machine (#753). */
export function setDefaultMachine(id: string | number): Promise<Response> {
  return apiFetch(`api/machines/${pathSeg(id)}/default`, { method: 'POST' });
}

/**
 * GET /api/machines/{id}/delete-preview — what deleting the machine removes
 * with it (#2316); the caller reads the error body (code) on a non-ok.
 */
export function getMachineDeletePreview(id: string | number): Promise<Response> {
  return apiFetch(`api/machines/${pathSeg(id)}/delete-preview`);
}

/** DELETE /api/machines/{id} — remove a machine; the caller reads the error body on a non-ok. */
export function deleteMachine(id: string | number): Promise<Response> {
  return apiFetch(`api/machines/${pathSeg(id)}`, { method: 'DELETE' });
}

// ── Settings control proxy ───────────────────────────────────────────────

/**
 * GET /api/machine/settings?machineId=...&category=... — one settings
 * category off the machine. Null on a non-ok response.
 */
export async function getMachineSettings(
  machineId: string | number,
  category: string,
): Promise<MachineSystemSettings | null> {
  return jsonOrNull<MachineSystemSettings>(
    await apiFetch(`api/machine/settings?machineId=${pathSeg(machineId)}&category=${pathSeg(category)}`),
  );
}

/**
 * POST /api/machine/settings/{category} — write one settings category back.
 * The caller builds the full body (including `machineId`) itself and only
 * awaits the result, so the raw Response is enough.
 */
export function saveMachineSettings(category: string, payload: unknown): Promise<Response> {
  return apiFetch(`api/machine/settings/${pathSeg(category)}`, jsonBody(payload));
}

// ── Firmware OTA (#1044) ─────────────────────────────────────────────────

/** GET /api/machine/firmware/version?machineId=... — installed/latest version info. Null on a non-ok. */
export async function getFirmwareVersion(machineId: string | number): Promise<FirmwareVersion | null> {
  return jsonOrNull<FirmwareVersion>(await apiFetch(`api/machine/firmware/version?machineId=${pathSeg(machineId)}`));
}

/** POST /api/machine/firmware/update — trigger the machine's OTA update. skipBackup is sent only when the user
 *  confirmed updating without the settings backup GLP takes first (#1878). Raw Response (the caller reads the
 *  error body and its `code` on a non-ok). */
export function triggerFirmwareUpdate(machineId: string | number, skipBackup = false): Promise<Response> {
  const body = skipBackup ? { machineId: Number(machineId), skipBackup: true } : { machineId: Number(machineId) };
  return apiFetch('api/machine/firmware/update', jsonBody(body));
}

/** PUT /api/machine/firmware/channel — release channel of a GaggiMate (#2598), `latest` or `nightly`. */
export function setFirmwareChannel(machineId: number, channel: string): Promise<Response> {
  return apiFetch('api/machine/firmware/channel', jsonBody({ machineId, channel }, 'PUT'));
}

/** GET /api/machine/firmware/progress?machineId=... — poll update progress. Null on a non-ok or an unparseable body (treated as a transient failure by the poller). */
export async function getFirmwareProgress(machineId: string | number): Promise<FirmwareProgress | null> {
  const r = await apiFetch(`api/machine/firmware/progress?machineId=${pathSeg(machineId)}`);
  if (!r.ok) return null;
  return (await r.json().catch(() => null)) as FirmwareProgress | null;
}

// ── Machine profiles (#307) ──────────────────────────────────────────────

/**
 * GET /api/machine/profiles?machineId=... — the profile list. `optionsRaw` is
 * the raw machine options array and `stale` marks a cached/offline answer.
 */
export async function listMachineProfiles(machineId: string | number): Promise<MachineProfileList | null> {
  return jsonOrNull<MachineProfileList>(await apiFetch(`api/machine/profiles?machineId=${pathSeg(machineId)}`));
}

/**
 * Result of {@link getMachineProfileResult}. `notStored` (#2162): the server
 * answered 503, the machine is off and GLP has no full local copy of this
 * profile yet.
 */
export type MachineProfileResult =
  | { profile: MachineProfile; notStored: false }
  | { profile: null; notStored: boolean };

/**
 * GET /api/machine/profile/{id} — one full profile. `machineId` is optional:
 * the profile-dialin wizard fetches without it, while the editors scope to the
 * active machine. A body without a `phases` array (an old summary-only answer,
 * #2162) never counts as a profile.
 */
export async function getMachineProfileResult(
  id: string | number,
  machineId?: string | number,
): Promise<MachineProfileResult> {
  const url = machineId === undefined
    ? `api/machine/profile/${pathSeg(id)}`
    : `api/machine/profile/${pathSeg(id)}?machineId=${pathSeg(machineId)}`;
  const r = await apiFetch(url);
  const body = r.ok ? ((await r.json().catch(() => null)) as MachineProfile | null) : null;
  if (body && Array.isArray(body.phases)) return { profile: body, notStored: false };
  return { profile: null, notStored: r.status === 503 };
}

/**
 * Low-level GET /api/machine/profiles — the raw Response, for the GaggiMate
 * phase-name lookup in views/shots/index.ts. That caller retries on a
 * transient 5xx (GaggiMate serves one WS request at a time) and inspects
 * `.ok` itself, so it can't go through {@link listMachineProfiles}'s
 * parse-to-null wrapper. Passing `signal` lets the caller time the attempt
 * out.
 */
export function fetchMachineProfilesResponse(
  machineId: string | number,
  signal?: AbortSignal,
): Promise<Response> {
  return apiFetch(`api/machine/profiles?machineId=${pathSeg(machineId)}`, signal ? { signal } : undefined);
}

/** Low-level GET /api/machine/profile/{id} counterpart to {@link fetchMachineProfilesResponse}. */
export function fetchMachineProfileResponse(
  id: string | number,
  machineId: string | number,
  signal?: AbortSignal,
): Promise<Response> {
  return apiFetch(`api/machine/profile/${pathSeg(id)}?machineId=${pathSeg(machineId)}`, signal ? { signal } : undefined);
}

/**
 * POST/PUT /api/machine/profile[/{id}] — create (`id` null) or update a
 * profile and push it to the machine. The caller reads the server's error body
 * on a non-ok, so this returns the raw Response.
 */
export function saveMachineProfile(id: string | number | null, body: unknown): Promise<Response> {
  const url = id != null ? `api/machine/profile/${pathSeg(id)}` : 'api/machine/profile';
  return apiFetch(url, jsonBody(body, id != null ? 'PUT' : 'POST'));
}

/** DELETE /api/machine/profile/{id}?machineId=... — delete a profile; raw Response so the caller distinguishes the failure. */
export function deleteMachineProfile(id: string | number, machineId: string | number): Promise<Response> {
  return apiFetch(`api/machine/profile/${pathSeg(id)}?machineId=${pathSeg(machineId)}`, { method: 'DELETE' });
}

// ── Machine control (#1324) ──────────────────────────────────────────────

/**
 * GET /api/machine/control/settings — the opt-in machine-control toggle
 * (flush, brew confirmation). Null on a non-ok response.
 */
export async function getMachineControlSettings(): Promise<MachineControlSettings | null> {
  return jsonOrNull<MachineControlSettings>(await apiFetch('api/machine/control/settings'));
}

/** POST /api/machine/control/settings — set the opt-in toggle; raw Response so the caller reads the error body. */
export function saveMachineControlSettings(enabled: boolean): Promise<Response> {
  return apiFetch('api/machine/control/settings', jsonBody({ enabled }));
}

/** POST /api/machine/flush/start — start a flush on the machine; raw Response so the caller reads the error body. */
export function startFlush(machineId: number): Promise<Response> {
  return apiFetch('api/machine/flush/start', jsonBody({ machineId }));
}

/** POST /api/machine/flush/stop — end a hold-to-flush; raw Response so the caller reads the error body. */
export function stopFlush(machineId: number): Promise<Response> {
  return apiFetch('api/machine/flush/stop', jsonBody({ machineId }));
}

/** POST /api/machine/brew-confirm/confirm — accept the pending brew confirmation; raw Response. */
export function confirmBrew(machineId: number): Promise<Response> {
  return apiFetch('api/machine/brew-confirm/confirm', jsonBody({ machineId }));
}

/** POST /api/machine/brew-confirm/cancel — decline the pending brew confirmation for every UI; raw Response. */
export function cancelBrewConfirm(machineId: number): Promise<Response> {
  return apiFetch('api/machine/brew-confirm/cancel', jsonBody({ machineId }));
}
