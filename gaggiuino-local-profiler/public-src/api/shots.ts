import { apiFetch, jsonBody, jsonOrNull, pathSeg } from './fetch.js';
import type { components } from './schema.gen.js';
import type { HydratedShot, ShotAnnotationInput, ShotDefaults } from './types.js';

// Typed client for the `shots` domain (go/internal/shots — every route that
// package registers: /shots.json plus /api/shots*). Package A3b of the TS
// migration (#1110).
//
// URL building lives here so the views never assemble an endpoint string or
// repeat the JSON-headers boilerplate. Helpers whose result the caller
// inspects (`ok`/`status`/`text`/`blob`) return the raw Response unchanged;
// the rest parse their body into the domain type and keep the error semantics
// of the call they replaced — see api/fetch.ts.

/** Query parameters for GET /api/shots — the keyset-paginated metadata list. */
export interface ListShotsParams {
  /** Page size. */
  limit: number;
  /** Opaque cursor from the previous page's `nextCursor`. */
  cursor?: string | null;
  /** List trashed shots instead of live ones. */
  trash?: boolean;
}

/**
 * GET /api/shots — one page of shot METADATA (no `datapoints`), newest-first.
 * Body: `{ shots: HydratedShot[]; nextCursor: string | null; hasMore: boolean }`.
 *
 * Returns the raw Response because the caller reports the failing status
 * through the page state.
 */
export function listShots({ limit, cursor, trash = false }: ListShotsParams): Promise<Response> {
  const params = new URLSearchParams({ limit: String(limit) });
  if (cursor) params.set('cursor', cursor);
  if (trash) params.set('trash', '1');
  return apiFetch(`api/shots?${params}`);
}

/**
 * GET /api/shots/{id} — the full hydrated shot including `datapoints` and the
 * previous same-profile shot, with the HTTP status kept: `shot` is null when
 * the request was answered with an error status, so the curve cache can tell
 * the shot page why a detail failed (#2474). A network error rejects.
 */
export async function fetchShotDetail(id: number): Promise<{ shot: HydratedShot | null; status: number }> {
  const r = await apiFetch(`api/shots/${pathSeg(id)}`);
  return { shot: r.ok ? ((await r.json()) as HydratedShot) : null, status: r.status };
}

/** fetchShotDetail without the status: null when the shot isn't there or the request was rejected. */
export async function getShot(id: number): Promise<HydratedShot | null> {
  return (await fetchShotDetail(id)).shot;
}

/** The grind advice GET /api/shots/{id}/advice serves (#2311). */
export type ShotAdvice = components['schemas']['ShotAdvice'];

/**
 * GET /api/shots/{id}/advice — the shot's grind verdict and comparative
 * advice in `lang`. Resolves to null on any failure, so the page shows its
 * "no verdict yet" text instead.
 */
export async function getShotAdvice(id: number, lang: string): Promise<ShotAdvice | null> {
  try {
    // The lang is encoded inline: the #1747 path guard accepts only
    // pathSeg/encodeURIComponent interpolations in an api/ template literal.
    return await jsonOrNull<ShotAdvice>(await apiFetch(`api/shots/${pathSeg(id)}/advice?lang=${encodeURIComponent(lang)}`));
  } catch {
    // Network error or unreadable body: the page shows its "no verdict yet" text.
    return null;
  }
}

/**
 * URL of the stored shot photo (GET /api/shots/{id}/image). The route is
 * token-gated, so callers fetch it as a blob rather than using it as an
 * `<img src>`.
 */
export function shotImageUrl(id: number): string {
  return `api/shots/${pathSeg(id)}/image`;
}

/** POST /api/shots/{id}/annotate — upsert the shot's annotation. */
export function annotateShot(id: number, annotation: ShotAnnotationInput): Promise<Response> {
  return apiFetch(`api/shots/${pathSeg(id)}/annotate`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(annotation),
  });
}

/**
 * GET /api/shots/defaults — the per-install annotation defaults (#654).
 * Resolves to null on a non-ok response so the caller keeps the defaults it
 * already has cached.
 */
export async function getShotDefaults(): Promise<ShotDefaults | null> {
  const r = await apiFetch('api/shots/defaults');
  return r.ok ? ((await r.json()) as ShotDefaults) : null;
}

/**
 * POST /api/shots/defaults — save the defaults and return what was stored;
 * null when the save failed, so the caller keeps its previous state.
 */
export async function saveShotDefaults(defaults: ShotDefaults): Promise<ShotDefaults | null> {
  const r = await apiFetch('api/shots/defaults', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(defaults),
  });
  return r.ok ? ((await r.json()) as ShotDefaults) : null;
}

/** One per-profile target time window (#1504). */
export type ProfileTimeTarget = components['schemas']['ProfileTimeTarget'];

/**
 * GET /api/profile-time-targets?machineId= — that machine's windows; null on a
 * non-ok response so the caller keeps what it already has cached.
 */
export async function getProfileTimeTargets(machineId: number): Promise<ProfileTimeTarget[] | null> {
  const params = new URLSearchParams({ machineId: String(machineId) });
  const r = await apiFetch(`api/profile-time-targets?${params}`);
  return r.ok ? ((await r.json()) as ProfileTimeTarget[]) : null;
}

/**
 * PUT /api/profile-time-targets — set (both numbers) or remove (both null) one
 * window. Raw Response: the caller reads 400 vs other failures.
 */
export function putProfileTimeTarget(body: { machineId: number; profileName: string; minS: number | null; maxS: number | null }): Promise<Response> {
  return apiFetch('api/profile-time-targets', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

/** POST /api/shots/{id}/trash — soft-delete. */
export function sendShotToTrash(id: number): Promise<Response> {
  return apiFetch(`api/shots/${pathSeg(id)}/trash`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
  });
}

/** POST /api/shots/{id}/restore — undo {@link sendShotToTrash}. */
export function restoreShotFromTrash(id: number): Promise<Response> {
  return apiFetch(`api/shots/${pathSeg(id)}/restore`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
  });
}

/** POST /api/shots/{id}/delete — permanently delete an already-trashed shot. */
export function deleteShotPermanently(id: number): Promise<Response> {
  return apiFetch(`api/shots/${pathSeg(id)}/delete`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
  });
}

/** Options for {@link getShotCard} — the share-card renderer's query parameters. */
export interface ShotCardOptions {
  /** Card aspect/layout preset. */
  format: string;
  /** Palette accent, matching the viewer's current Farbschema. */
  accent: string;
  /** "dark" | "light". */
  theme: string;
  /** Viewer's UI language (de/en/es/fr/it/nl/pt); the backend falls back to English. */
  lang: string;
}

/**
 * GET /api/shots/{id}/card — the rendered PNG. Returns the raw Response: the
 * caller streams the body as a Blob and reads the JSON error on a non-ok.
 */
export function getShotCard(id: number, { format, accent, theme, lang }: ShotCardOptions): Promise<Response> {
  const params = new URLSearchParams({ format, accent, theme, lang });
  return apiFetch(`api/shots/${pathSeg(id)}/card?${params}`);
}

/** DELETE /api/shots/{id}/image — remove the shot's photo. */
export function deleteShotImage(id: number): Promise<Response> {
  return apiFetch(shotImageUrl(id), { method: 'DELETE' });
}

export type DialinSuggestion = components['schemas']['DialinSuggestion'];
export type DialinNextGrindRequest = components['schemas']['DialinNextGrindRequest'];

// The Dial-In wizard's next grind, decided by the server (#2372); null when
// the request fails.
export async function getDialinNextGrind(body: DialinNextGrindRequest): Promise<DialinSuggestion | null> {
  return jsonOrNull<DialinSuggestion>(await apiFetch('api/dialin/next-grind', jsonBody(body)));
}

export type ProfileDialinRequest = components['schemas']['ProfileDialinRequest'];
export type ProfileDialinAnswer = components['schemas']['ProfileDialinAnswer'];
export type ProfileDialinSuggestion = components['schemas']['ProfileDialinSuggestion'];

// The Profile Dial-In wizard's next step, decided by the server (#2482).
// answer is null when the server rejects the request; status 400 then means
// a manual value outside the field's limits. Rejects on a network failure.
export async function getProfileDialinNext(body: ProfileDialinRequest): Promise<{ answer: ProfileDialinAnswer | null; status: number }> {
  const r = await apiFetch('api/dialin/profile-next', jsonBody(body));
  if (!r.ok) return { answer: null, status: r.status };
  return { answer: await r.json() as ProfileDialinAnswer, status: r.status };
}
