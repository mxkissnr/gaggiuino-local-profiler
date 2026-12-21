import { apiFetch, apiFetchJson, jsonBody, jsonOrNull, pathSeg } from './fetch.js';
import type { components, paths } from './schema.gen.js';
import type {
  AdjustFrozenPortionInput, BagUpdateInput, Basket, Bean, CoffeeLibrary, FreezePortionsInput,
  Grinder, Milk, NewBagInput, PuckScreen, Recipe, ReorderBagsInput, ThawPortionInput,
} from './types.js';

// Typed client for the `library` domain (go/internal/library — every route
// that package registers under /api/library*). Package A3c of the TS
// migration (#1110).
//
// URL building and the JSON-headers boilerplate live here so the views never
// assemble an endpoint string or repeat the fetch options. Helpers whose
// result the caller inspects (`ok`/`status`/`statusText`/`json` for an error
// body) return the raw Response unchanged; the rest parse their body into the
// domain type and keep the error semantics of the call they replaced — a null
// on a non-ok response, matching api/shots.ts.

// ── Whole library ────────────────────────────────────────────────────────

/**
 * GET /api/library — the full snapshot (beans, grinders, baskets, puck
 * screens, recipes, milks). Null on a non-ok response so the caller can keep
 * whatever it already has in S.coffeeLibrary.
 */
export async function getLibrary(): Promise<CoffeeLibrary | null> {
  return jsonOrNull<CoffeeLibrary>(await apiFetch('api/library'));
}

// ── Photos (#1845) ───────────────────────────────────────────────────────

/** The library entity kinds that carry a photo. */
export type LibraryPhotoKind = 'bean' | 'grinder' | 'basket' | 'puckscreen';

/**
 * GET/POST /api/library/{kind}/{id}/image — the entity's photo route.
 * `photo-upload.ts` appends the `?original=1` / `?crop=` queries.
 */
export function libraryImageUrl(kind: LibraryPhotoKind, id: number): string {
  return `api/library/${pathSeg(kind)}/${pathSeg(id)}/image`;
}

// ── Beans ────────────────────────────────────────────────────────────────

/**
 * POST/PUT /api/library/bean[/{id}] — create (`id` null) or update a bean.
 * `payload` is the form's field set (see the Bean schema); returns the saved
 * bean, or throws an Error carrying the server's `error` string (or
 * `HTTP <status>`) on a non-ok response.
 */
export async function saveBean(id: number | null, payload: unknown): Promise<Bean> {
  const url = id != null ? `api/library/bean/${pathSeg(id)}` : 'api/library/bean';
  return apiFetchJson<Bean>(url, jsonBody(payload, id != null ? 'PUT' : 'POST'));
}

/** POST /api/library/bean/{id}/new-bag — append a bag to the bean. */
export async function addBeanBag(id: number, payload: NewBagInput): Promise<Bean | null> {
  return jsonOrNull<Bean>(await apiFetch(`api/library/bean/${pathSeg(id)}/new-bag`, jsonBody(payload)));
}

/** DELETE /api/library/bean/{beanId}/bag/{bagId} — drop one bag; returns the updated bean. */
export async function deleteBeanBag(beanId: number, bagId: number): Promise<Bean | null> {
  return jsonOrNull<Bean>(await apiFetch(`api/library/bean/${pathSeg(beanId)}/bag/${pathSeg(bagId)}`, { method: 'DELETE' }));
}

/** PUT /api/library/bean/{beanId}/bag/{bagId} — edit a bag's mutable fields (full-replace; sortOrder optional/partial). */
export async function updateBeanBag(beanId: number, bagId: number, payload: BagUpdateInput): Promise<Bean | null> {
  return jsonOrNull<Bean>(await apiFetch(`api/library/bean/${pathSeg(beanId)}/bag/${pathSeg(bagId)}`, jsonBody(payload, 'PUT')));
}

/** POST /api/library/bean/{id}/reorder-bags — bulk-reassign queue order for upcoming bags. */
export async function reorderBeanBags(id: number, bagIds: ReorderBagsInput['bagIds']): Promise<Bean | null> {
  return jsonOrNull<Bean>(await apiFetch(`api/library/bean/${pathSeg(id)}/reorder-bags`, jsonBody({ bagIds })));
}

/** POST /api/library/bean/{id}/freeze-portions — split part of the active bag into dated frozen portions. */
export async function freezeBeanPortions(id: number, payload: FreezePortionsInput): Promise<Bean | null> {
  return jsonOrNull<Bean>(await apiFetch(`api/library/bean/${pathSeg(id)}/freeze-portions`, jsonBody(payload)));
}

/** POST /api/library/bean/{beanId}/thaw-portion — thaw one portion of a frozen batch. */
export async function thawBeanPortion(beanId: number, payload: ThawPortionInput): Promise<Bean | null> {
  return jsonOrNull<Bean>(await apiFetch(`api/library/bean/${pathSeg(beanId)}/thaw-portion`, jsonBody(payload)));
}

/** POST /api/library/bean/{beanId}/adjust-frozen-portion — correct a frozen-portion entry after the fact. */
export async function adjustFrozenPortion(beanId: number, payload: AdjustFrozenPortionInput): Promise<Bean | null> {
  return jsonOrNull<Bean>(await apiFetch(`api/library/bean/${pathSeg(beanId)}/adjust-frozen-portion`, jsonBody(payload)));
}

/** POST /api/library/bean/{id}/known-grind — remember a (grinder, grindSetting) pair. */
export async function saveBeanKnownGrind(
  id: number,
  payload: { grinder?: string; grindSetting?: string | number },
): Promise<Bean | null> {
  return jsonOrNull<Bean>(await apiFetch(`api/library/bean/${pathSeg(id)}/known-grind`, jsonBody(payload)));
}

/** POST /api/library/bean/{id}/toggle-active — manual override for the order card's bean picker (#578). */
export async function toggleBeanActive(id: number): Promise<Bean | null> {
  return jsonOrNull<Bean>(await apiFetch(`api/library/bean/${pathSeg(id)}/toggle-active`, { method: 'POST' }));
}

/** POST /api/library/bean/{id}/delete — permanently delete a bean. */
export function deleteBeanPermanently(id: number): Promise<Response> {
  return apiFetch(`api/library/bean/${pathSeg(id)}/delete`, { method: 'POST' });
}

// ── Grinders ─────────────────────────────────────────────────────────────

/** POST/PUT /api/library/grinder[/{id}] — create (`id` null) or update a grinder. */
export async function saveGrinder(id: number | null, payload: unknown): Promise<Grinder | null> {
  const url = id != null ? `api/library/grinder/${pathSeg(id)}` : 'api/library/grinder';
  return jsonOrNull<Grinder>(await apiFetch(url, jsonBody(payload, id != null ? 'PUT' : 'POST')));
}

/** POST /api/library/grinder/{id}/reset-burrs — start a fresh burr-wear counting window. */
export async function resetGrinderBurrs(id: number): Promise<Grinder | null> {
  return jsonOrNull<Grinder>(await apiFetch(`api/library/grinder/${pathSeg(id)}/reset-burrs`, { method: 'POST' }));
}

/**
 * PUT /api/library/grinder/{id}/zero-point — record a new zero-point
 * activation. `since` (ms epoch) inserts retroactively; omit for "now".
 */
export async function setGrinderZeroPoint(id: number, zeroPoint: number, since?: number): Promise<Grinder | null> {
  const body: { zeroPoint: number; since?: number } = { zeroPoint };
  if (since) body.since = since;
  return jsonOrNull<Grinder>(await apiFetch(`api/library/grinder/${pathSeg(id)}/zero-point`, jsonBody(body, 'PUT')));
}

/** DELETE /api/library/grinder/{id}/zero-point/{since} — remove one history entry. */
export async function deleteGrinderZeroPoint(id: number, since: number): Promise<Grinder | null> {
  return jsonOrNull<Grinder>(await apiFetch(`api/library/grinder/${pathSeg(id)}/zero-point/${pathSeg(since)}`, { method: 'DELETE' }));
}

/** POST /api/library/grinder/{id}/delete — permanently delete a grinder. */
export function deleteGrinderPermanently(id: number): Promise<Response> {
  return apiFetch(`api/library/grinder/${pathSeg(id)}/delete`, { method: 'POST' });
}

// ── Recipes ──────────────────────────────────────────────────────────────

/** POST/PUT /api/library/recipe[/{id}] — create (`id` null) or update a recipe. */
export async function saveRecipe(id: number | null, payload: unknown): Promise<Recipe | null> {
  const url = id != null ? `api/library/recipe/${pathSeg(id)}` : 'api/library/recipe';
  return jsonOrNull<Recipe>(await apiFetch(url, jsonBody(payload, id != null ? 'PUT' : 'POST')));
}

/** POST /api/library/recipe/{id}/delete — permanently delete a recipe. */
export function deleteRecipePermanently(id: number): Promise<Response> {
  return apiFetch(`api/library/recipe/${pathSeg(id)}/delete`, { method: 'POST' });
}

// ── Milk ─────────────────────────────────────────────────────────────────

/** GET /api/library/milks — just the milk list (the annotation panel's pill source). */
export async function listMilks(): Promise<Milk[] | null> {
  return jsonOrNull<Milk[]>(await apiFetch('api/library/milks'));
}

/** POST /api/library/milk — create a milk. */
export async function createMilk(payload: unknown): Promise<Milk | null> {
  return jsonOrNull<Milk>(await apiFetch('api/library/milk', jsonBody(payload)));
}

/** POST /api/library/milk/{id}/restock — add `ml` to the milk's stock. */
export async function restockMilk(id: number, ml: number): Promise<Milk | null> {
  return jsonOrNull<Milk>(await apiFetch(`api/library/milk/${pathSeg(id)}/restock`, jsonBody({ ml })));
}

/** DELETE /api/library/milk/{id} — permanently delete a milk. */
export function deleteMilkById(id: number): Promise<Response> {
  return apiFetch(`api/library/milk/${pathSeg(id)}`, { method: 'DELETE' });
}

// ── Baskets (#635) ───────────────────────────────────────────────────────

/** POST/PUT /api/library/basket[/{id}] — create (`id` null) or update a basket. */
export async function saveBasket(id: number | null, payload: unknown): Promise<Basket | null> {
  const url = id != null ? `api/library/basket/${pathSeg(id)}` : 'api/library/basket';
  return jsonOrNull<Basket>(await apiFetch(url, jsonBody(payload, id != null ? 'PUT' : 'POST')));
}

/** DELETE /api/library/basket/{id} — permanently delete a basket. */
export function deleteBasketById(id: number): Promise<Response> {
  return apiFetch(`api/library/basket/${pathSeg(id)}`, { method: 'DELETE' });
}

// ── Puck screens (#635) ──────────────────────────────────────────────────

/** POST/PUT /api/library/puckscreen[/{id}] — create (`id` null) or update a puck screen. */
export async function savePuckScreen(id: number | null, payload: unknown): Promise<PuckScreen | null> {
  const url = id != null ? `api/library/puckscreen/${pathSeg(id)}` : 'api/library/puckscreen';
  return jsonOrNull<PuckScreen>(await apiFetch(url, jsonBody(payload, id != null ? 'PUT' : 'POST')));
}

/** DELETE /api/library/puckscreen/{id} — permanently delete a puck screen. */
export function deletePuckScreenById(id: number): Promise<Response> {
  return apiFetch(`api/library/puckscreen/${pathSeg(id)}`, { method: 'DELETE' });
}

// ── Barcode scan ─────────────────────────────────────────────────────────

/**
 * GET /api/library/scan/{barcode} — the Open Food Facts proxy lookup. Returns
 * the raw Response: the caller distinguishes "not found" (404) from any other
 * failure and reads the `{ name, roaster, notes }` body itself.
 */
export function scanBarcode(barcode: string): Promise<Response> {
  return apiFetch(`api/library/scan/${pathSeg(barcode)}`);
}

// ── Profile draft (#2494) ────────────────────────────────────────────────

export type ProfileDraft = components['schemas']['ProfileDraft'];

// A new machine profile drafted from a library bean by the server (#2494).
// null when the request fails or the bean is unknown.
export async function getProfileDraft(beanId: number, lang: string): Promise<ProfileDraft | null> {
  try {
    return await jsonOrNull<ProfileDraft>(await apiFetch(`api/library/bean/${pathSeg(beanId)}/profile-draft?lang=${encodeURIComponent(lang)}`));
  } catch {
    return null;
  }
}

// ── Grind suggestions (#2329) ────────────────────────────────────────────

export type GrindSuggestion = components['schemas']['GrindSuggestion'];
export type GrindCombo = components['schemas']['GrindCombo'];
export type GrindPrefill = components['schemas']['GrindPrefill'];

// A bean's grind suggestions, decided by the server (#2329): best combos, the
// annotation prefill and the Dial-In start grind. null when the request fails.
export async function getGrindSuggestion(q: { beanId?: number | null; bean?: string | null; grinder?: string | null }): Promise<GrindSuggestion | null> {
  const params = new URLSearchParams();
  if (q.beanId != null) params.set('beanId', String(q.beanId));
  if (q.bean) params.set('bean', q.bean);
  if (q.grinder) params.set('grinder', q.grinder);
  return jsonOrNull<GrindSuggestion>(await apiFetch(`api/library/grind-suggestion?${params}`));
}

// ── Freshness (#2388) ────────────────────────────────────────────────────

export type FreshnessJudgement = components['schemas']['FreshnessJudgement'];

// The freshness windows the server applies to a library bean (else a roast
// level, else the global set), the built-in set they replace and, with days,
// that age's band. null when the request fails.
export async function getFreshness(q: { days?: number | null; bean?: number | null; level?: string | null }): Promise<FreshnessJudgement | null> {
  const params = new URLSearchParams();
  if (q.bean != null) params.set('bean', String(q.bean));
  else if (q.level) params.set('level', q.level);
  if (q.days != null) params.set('days', String(q.days));
  try {
    return await jsonOrNull<FreshnessJudgement>(await apiFetch(`api/library/freshness?${params}`));
  } catch {
    return null;
  }
}

export type FreshnessSave = paths['/api/library/freshness']['put']['requestBody']['content']['application/json'];

// PUT /api/library/freshness (#2417): stores the global or a roast level's
// window set and answers that scope's windows. The server checks the set by
// its one rule; a refused set throws an ApiError whose code names the first
// broken day (`peak_until_order`, `degas_until_range`, ...).
export async function saveFreshness(body: FreshnessSave): Promise<FreshnessJudgement> {
  return apiFetchJson<FreshnessJudgement>('api/library/freshness', jsonBody(body, 'PUT'));
}

// DELETE /api/library/freshness (#2427): removes the global (null) or a roast
// level's stored window set so the built-in set applies again; answers that
// scope's windows.
export async function resetFreshness(level: string | null): Promise<FreshnessJudgement> {
  const qs = level ? `?level=${encodeURIComponent(level)}` : '';
  return apiFetchJson<FreshnessJudgement>(`api/library/freshness${qs}`, { method: 'DELETE' });
}
