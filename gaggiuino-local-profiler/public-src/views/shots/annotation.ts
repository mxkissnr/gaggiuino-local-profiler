import { markOutOfRange } from '../../components/field-error.js';
import { S }                              from '../../state/index.js';
import type { LibraryRow, ShotMeta } from '../../state/index.js';
import { t, tHtml }                       from '../../i18n.js';
import { getMenu }                        from '../../api/orders.js';
import { listMilks, getFreshness, getGrindSuggestion } from '../../api/library.js';
import { annotateShot, getShotDefaults, deleteShotImage, shotImageUrl } from '../../api/shots.js';
import type { AnnotateResult, ImageCrop, ShotDefaults } from '../../api/types.js';
import { esc, formatDate, germanToIso, html, joinHtml } from '../../utils.js';
import { renderSidebar, updateSidebarHighlighting } from '../../components/sidebar.js';
import { _roastDateFromLibrary, resolveBeanForAnnotation, freshnessBeanId } from './utils.js';
import { defaultGrinderName, TASTE_TAGS, TASTE_TAG_LABELS, tasteTagOf } from './grind.js';
import type { TasteTag } from './grind.js';
import { loadShotImageBlobUrl, invalidateShotImage } from '../../bean-image.js';
import { openLightbox } from '../../components/lightbox.js';
import { BEAN_ICON_SVG, CHECK_ICON_SVG, MILK_ICON_SVG } from '../../icons.js';
import { failedQuickRating, setQuickRatingError } from '../../components/quick-rating.js';
import { localeFor } from '../../constants.js';
import type { BeanMixPartInput, BeanMixPartPayload } from '../../shared/bean-mix.js';
import { getGrindFieldValue, renderGrindField } from './grind-field.js';
import { initBeanMix, loadBeanMix, mixFields, mixParts, resetBeanMix } from './annotation-mix.js';
import { cropAndUploadPhoto, adjustPhoto, savedPhotoRow } from '../../photo-upload.js';
import type { PhotoCropShape } from '../../photo-upload.js';
import { showToast } from '../../components/toast.js';

// state/index.ts types shot rows as metadata-only ShotMeta (id/timestamp plus
// an index signature) and the library rows as Record<string, unknown>; these
// local aliases name the fields this panel actually reads, same pattern as
// views/shots/utils.ts and components/shot-defaults-settings.ts.
interface OrderedBy {
  customer?: string;
  item?: string;
  variant?: string;
  note?: string;
}

interface AnnotationData {
  rating?: number | null;
  coffee?: string | null;
  beanId?: number | null;
  basketId?: number | null;
  puckScreenId?: number | null;
  grinder?: string | null;
  grindSetting?: string | number | null;
  dose?: number | null;
  tds?: number | null;
  notes?: string | null;
  drinkType?: string | null;
  milkType?: number | string | null;
  recipeId?: number | null;
  frozenPortionId?: number | null;
  beanAgeDays?: number | null;
  // #1957: one taste tag per shot; it only feeds the grind advice.
  tasteTag?: string | null;
  // An assistant's saved analysis; this panel never edits or sends it.
  analysis?: unknown;
  // #1837: 2-4 per-bean shares of the dose; absent on a single-bean shot.
  beanMix?: readonly BeanMixPartInput[] | null;
  orderedBy?: OrderedBy | null;
}

interface AnnotationShot {
  id: number;
  timestamp?: number;
  image?: string | null;
  annotation?: AnnotationData | null | undefined;
}

// S.shots is typed metadata-only (ShotMeta); this view reads the annotation
// fields through this alias, same pattern as analytics.ts's _shots().
interface AnnotationShotRow extends ShotMeta {
  image?: string | null;
  imageCrop?: ImageCrop | null;
  annotation?: AnnotationData | null | undefined;
}
function _shots(): AnnotationShotRow[] { return S.shots; }

// What _buildAnnotationPayload() posts. Matches api/types.ts's ShotAnnotation
// except for the nullable fields the hand-maintained type (see its header) and
// the generated Annotation schema still type as non-nullable.
interface AnnotationPayload {
  rating: number | null;
  coffee: string;
  beanId: number | null;
  basketId: number | null;
  puckScreenId: number | null;
  grinder: string;
  grindSetting: string;
  dose: number | null;
  roastDate: string | null;
  tds: number | null;
  notes: string;
  tasteTag: TasteTag | null;
  drinkType: string | null;
  milkType: number | null;
  recipeId: number | null;
  frozenPortionId: number | null;
  // #1837: null clears a previously saved mix (PatchAnnotation drops null keys).
  beanMix: BeanMixPartPayload[] | null;
}

interface DrinkRow extends LibraryRow { id: string; name?: string; emoji?: string; milkMl?: number }
interface MilkRow extends LibraryRow { id: number; name?: string; emoji?: string }
interface CatalogRow { id: number; name: string }
interface CatalogLibrary {
  beans?: LibraryRow[];
  baskets?: LibraryRow[];
  puckScreens?: LibraryRow[];
  recipes?: CatalogRow[];
}

interface FrozenPortion { id: number; frozenAt: number; portionCount: number; remainingCount?: number | null }

// _renderBeanSelect's candidate list: a real bean (id set) or a stale/renamed
// selection carried over as a name-only entry.
interface BeanOption { name: string; id: number | null; empty: boolean }

// A library bean row plus the server-computed remainingG stock total
// (GET /api/library, see #1223); null/undefined when the bean isn't
// stock-tracked.
type BeanRow = LibraryRow & { remainingG?: number | null };

// ── Auto-save ─────────────────────────────────────────────────────────────

let _autoSaveTimer: ReturnType<typeof setTimeout> | null = null;
// Number of POST /annotate requests in flight. A counter, not a flag: a flush
// that lands while the debounce's own save is still running must not clear
// annotationBusy() while that first save is still writing.
let _saveCount = 0;

// #2267: the open shot whose last panel save failed. Its notes-sheet fields
// keep what the user entered until a save succeeds or another shot opens.
let _unsavedShotId: number | null = null;

// #2458: the stars and taste tag of that failed save. The panel shows the
// stored values again, so a retry must send these instead of the reset form;
// a new tap on stars or tags replaces its value.
let _unsavedChoice: { rating?: number | null; tasteTag?: TasteTag | null } = {};

// #2458: the user picked stars or a taste tag again after a failed save, so
// the retry sends the new pick from the panel.
export function panelChoiceEdited(field: 'rating' | 'tasteTag'): void {
  delete _unsavedChoice[field];
}

// #2463: the shot the notes form shows. A render of that same shot is a
// refresh (reconnect resync, a late updateView), not a newly opened shot.
let _panelShotId: number | null = null;

// #2614: the stored annotation the notes form was drawn from, plus what this
// page has saved since. A save sends only the fields that differ from it, so a
// page showing an old state never overwrites what another device saved.
let _panelBase: AnnotationData & { roastDate?: string | null } = {};

// True while this page has an annotation change that has not reached the
// server yet: the 1 s autosave debounce is pending, or a save request is in
// flight. The live-sync `shot` handler's canRun defers its refresh until this
// clears, so a remote change never overwrites an edit this page is saving.
// #2267: a failed save of the open shot counts too, so a refresh cannot
// overwrite the entry the page kept for the next try.
export function annotationBusy(): boolean {
  return _autoSaveTimer !== null || _saveCount > 0 || (_unsavedShotId !== null && _unsavedShotId === S.primaryShotId);
}

// #2267: the text a failed annotation save shows at the edited control. A
// request that never reached the server (offline) says so; a server error
// keeps the short form the edit forms use.
export function annotationSaveErrorText(offline: boolean): string {
  return offline ? t('ann_save_offline') : t('autosave_failed');
}

// #1411: the server books milk stock and frozen-portion counts while it
// saves; bean stock (#1958) derives from the bean, the dose and the mix, so the
// library only needs a reload when one of those fields changed.
// #2485: a recipe's shot count and average come with the library too, so the linked recipe counts as well.
export function _stockFieldsChanged(prev: AnnotationData | null | undefined, next: AnnotationData | null | undefined): boolean {
  const key = (a: AnnotationData | null | undefined): string =>
    [a?.drinkType || '', String(a?.milkType ?? ''), String(a?.frozenPortionId ?? ''),
      a?.coffee || '', String(a?.beanId ?? ''), String(a?.dose ?? ''), JSON.stringify(a?.beanMix ?? null),
      String(a?.recipeId ?? '')].join('|');
  return key(prev) !== key(next);
}

// Reads every annotation field's current DOM value into the API payload
// shape — the single source of truth for both the debounced auto-save and
// its immediate flush, so neither path can silently build a different
// payload than the other (#430, was previously duplicated between
// scheduleAutoSave and the now-removed explicit saveAnnotation()).
function _buildAnnotationPayload(shot: AnnotationShot | undefined): AnnotationPayload {
  const coffeeSelect = document.getElementById('annCoffee') as HTMLSelectElement;
  const coffee = coffeeSelect.value.trim();
  // #456: the select's chosen <option> carries data-bean-id (see
  // _renderBeanSelect) when the value matches a real library bean — null for
  // an empty selection or a stale name no longer in the library.
  const beanIdAttr = coffeeSelect.selectedOptions[0]?.dataset.beanId;
  const beanId = beanIdAttr ? parseInt(beanIdAttr, 10) : null;
  // #635: same data-attribute pattern as beanId above — real <select>s, ID-
  // based, no free-text/name matching involved.
  const basketSelect = document.getElementById('annBasket') as HTMLSelectElement | null;
  const basketIdAttr = basketSelect?.selectedOptions[0]?.dataset.basketId;
  const basketId = basketIdAttr ? parseInt(basketIdAttr, 10) : null;
  const puckScreenSelect = document.getElementById('annPuckScreen') as HTMLSelectElement | null;
  const puckScreenIdAttr = puckScreenSelect?.selectedOptions[0]?.dataset.puckscreenId;
  const puckScreenId = puckScreenIdAttr ? parseInt(puckScreenIdAttr, 10) : null;
  // #1837: two or more rows with a bean and grams make a mixed shot. Its dose
  // is the rows' sum and its top-level bean is the part with the most grams
  // (ties keep the earlier row), so mix-unaware readers still see one bean.
  const mix         = mixFields(mixParts());
  const shotCoffee  = mix ? mix.coffee : coffee;
  const shotBeanId  = mix ? mix.beanId : beanId;
  const frozenPortionId = parseInt((document.getElementById('annFrozenPortionId') as HTMLSelectElement | null)?.value as string, 10) || null;
  return {
    rating:       S.currentRating || null,
    coffee:       shotCoffee,
    beanId:       shotBeanId,
    basketId,
    puckScreenId,
    grinder:      getGrinderFieldValue('annGrinder', 'annGrinderOther'),
    grindSetting: getGrindFieldValue('annGrindSetting'),
    dose:         mix ? mix.dose : parseFloat((document.getElementById('annDose') as HTMLInputElement).value) || null,
    roastDate:    germanToIso(_roastDateFromLibrary(shotCoffee, shot?.timestamp, shotBeanId) || '') || null,
    tds:          parseFloat((document.getElementById('annTds') as HTMLInputElement).value) || null,
    notes:        (document.getElementById('annNotes') as HTMLInputElement).value.trim(),
    tasteTag:     tasteTagOf({ tasteTag: (document.getElementById('annTasteTag') as HTMLInputElement | null)?.value }),
    drinkType:    (document.getElementById('annDrinkType') as HTMLSelectElement | null)?.value || null,
    milkType:     (document.getElementById('annMilkType') as HTMLSelectElement | null)?.value ? parseInt((document.getElementById('annMilkType') as HTMLSelectElement).value) : null,
    recipeId:     parseInt((document.getElementById('annRecipe') as HTMLSelectElement | null)?.value as string) || null,
    frozenPortionId,
    beanMix:      mix ? mix.beanMix : null,
  };
}

// Fields that mean something only together: the server drops a bean link when
// the name comes without its id, and a mix carries its own dose.
const LINKED_FIELDS: readonly (readonly (keyof AnnotationPayload)[])[] = [
  ['coffee', 'beanId', 'beanMix'],
  ['grinder', 'grindSetting'],
];

function _comparable(v: unknown): string {
  if (v === null || v === undefined) return '';
  if (typeof v === 'string') return v;
  // Key order and empty members of a mix part do not make a difference.
  return JSON.stringify(v, (_k, x: unknown) => x !== null && typeof x === 'object' && !Array.isArray(x)
    ? Object.fromEntries(Object.entries(x).filter(([, y]) => y !== null && y !== undefined).sort(([a], [b]) => (a < b ? -1 : 1)))
    : x);
}

// #2614: the part of the form's values the user changed.
function _changedFields(payload: AnnotationPayload): Partial<AnnotationPayload> {
  if (_panelShotId !== S.primaryShotId) return payload;
  const changed = new Set((Object.keys(payload) as (keyof AnnotationPayload)[])
    .filter(k => _comparable(payload[k]) !== _comparable(_panelBase[k])));
  for (const group of LINKED_FIELDS) {
    if (group.some(k => changed.has(k))) group.forEach(k => changed.add(k));
  }
  if (payload.beanMix && changed.has('beanMix')) changed.add('dose');
  return Object.fromEntries([...changed].map(k => [k, payload[k]]));
}

// #430: #autoSaveStatus is now the only save feedback (the explicit Save
// button is gone) — it carries the full lifecycle: pending while a save is
// in flight, a confirmation on success, hidden otherwise. 'idle' explicitly
// hides it, used when a freshly-selected shot has no in-flight save of its
// own to report.
type AutoSaveState = 'pending' | 'saved' | 'idle' | 'failed';

// #autoSaveStatus carries its own hide timer on the element (the untyped .js
// read/wrote status._hideTimer directly).
interface AutoSaveStatusEl extends HTMLElement { _hideTimer?: ReturnType<typeof setTimeout> }

function _setAutoSaveStatus(state: AutoSaveState, message = ''): void {
  const status: AutoSaveStatusEl | null = document.getElementById('autoSaveStatus');
  if (!status) return;
  clearTimeout(status._hideTimer);
  status.classList.remove('failed');
  if (state === 'failed') {
    // #2267: stays until the next save; no hide timer.
    status.textContent = message;
    status.classList.add('visible', 'failed');
  } else if (state === 'pending') {
    status.textContent = t('autosave_pending');
    status.classList.add('visible');
  } else if (state === 'saved') {
    status.innerHTML = html`${CHECK_ICON_SVG} ${esc(t('autosave_saved'))}`;
    status.classList.add('visible');
    status._hideTimer = setTimeout(() => status.classList.remove('visible'), 1800);
  } else {
    status.classList.remove('visible');
  }
}

// #2267: the lasting error row under the stars and taste tags of the open
// shot (index.html #shotSaveError); hidden again by a successful save or when
// another shot opens.
function _showSaveError(message: string): void {
  const text = document.getElementById('shotSaveErrorText');
  if (text) text.textContent = message;
  const row = document.getElementById('shotSaveError');
  if (row) row.hidden = false;
  _setAutoSaveStatus('failed', message);
}

function _clearSaveError(): void {
  if (_unsavedShotId === null) return;
  _unsavedShotId = null;
  _unsavedChoice = {};
  const row = document.getElementById('shotSaveError');
  if (row) row.hidden = true;
}

// #2267: a panel save that did not reach the server. The stars and the taste
// tag go back to the last saved values (S.shots, which only a successful save
// changes), so the page agrees with the shot list; the notes-sheet fields keep
// what the user entered. No queue: the next edit, a field blur, closing the
// sheet or leaving the shot runs flushAutoSave(), which tries again. A shot
// that is no longer open has nothing left to mark, so it gets a toast.
function _panelSaveFailed(id: number, prev: AnnotationData | null | undefined, offline: boolean, payload: AnnotationPayload): void {
  const message = annotationSaveErrorText(offline);
  if (S.primaryShotId !== id) { showToast(message); return; }
  if (_autoSaveTimer === null) {
    _unsavedChoice = { rating: payload.rating ?? null, tasteTag: payload.tasteTag ?? null };
    const savedRating = Number(prev?.rating) || 0;
    if (S.currentRating !== savedRating) { S.currentRating = savedRating; renderStars(savedRating); }
    const savedTag = tasteTagOf(prev) ?? '';
    const hiddenTag = document.getElementById('annTasteTag') as HTMLInputElement | null;
    if (hiddenTag && hiddenTag.value !== savedTag) _renderTasteTagPills(savedTag);
  }
  _unsavedShotId = id;
  _showSaveError(message);
}

async function _performAnnotationSave(): Promise<void> {
  if (!S.primaryShotId) return;
  const id   = S.primaryShotId;
  const shot = _shots().find(s => s.id === id);
  const prev = shot?.annotation;
  const payload = _buildAnnotationPayload(shot);
  if (_unsavedShotId === id) {
    if ('rating' in _unsavedChoice) payload.rating = _unsavedChoice.rating ?? null;
    if ('tasteTag' in _unsavedChoice) payload.tasteTag = _unsavedChoice.tasteTag ?? null;
  }
  const changed = _changedFields(payload);
  if (!Object.keys(changed).length) {
    if (_unsavedShotId === id) _clearSaveError();
    _setAutoSaveStatus('saved');
    return;
  }
  _saveCount++;
  try {
    let r: Response;
    try { r = await annotateShot(id, changed); }
    catch { _panelSaveFailed(id, prev, true, payload); return; }
    if (r.ok) {
      const saved = await r.json().catch(() => null) as AnnotateResult | null;
      const next = (saved?.annotation ?? { ...prev, ...changed }) as AnnotationData;
      // #2614: a field this save did not send came back with another value, so
      // another device changed it; the form has to show that value.
      let changedElsewhere = false;
      if (_panelShotId === id) {
        changedElsewhere = saved?.annotation != null && (Object.keys(payload) as (keyof AnnotationPayload)[])
          .some(k => !(k in changed) && _comparable((next as typeof _panelBase)[k]) !== _comparable(_panelBase[k]));
        _panelBase = { ..._panelBase, ...changed };
      }
      let scoreChanged = false;
      const idx = S.shots.findIndex(s => s.id === id);
      if (idx !== -1) {
        const entry = S.shots[idx];
        if (entry) {
          entry.annotation = next;
          if (saved) {
            scoreChanged = (entry.score ?? null) !== (saved.score ?? null) || (entry.usedBeanTarget ?? null) !== (saved.usedBeanTarget ?? null);
            entry.score = saved.score;
            entry.usedBeanTarget = saved.usedBeanTarget;
          }
        }
      }
      if (_stockFieldsChanged(prev, next) || (scoreChanged && next.recipeId)) void window.loadLibrary?.();
      // #2481: the age at the shot is the server's answer to this save.
      if (id === S.primaryShotId) applyServedBeanAge(prev, next);
      // #1957: the advice is built by updateView, so a new tag must rerun it. It
      // re-renders this panel from the saved values, so never while an edit waits.
      // A new server score or bean-target hint changes the verdict header too (#2310).
      const tagChanged = (prev?.tasteTag ?? null) !== (next.tasteTag ?? null);
      if ((tagChanged || scoreChanged || changedElsewhere) && _autoSaveTimer === null) window.updateView?.();
      renderSidebar();
      updateSidebarHighlighting();
      // #2463: the retry saved the kept stars or tag, which the form stopped
      // showing when the save failed; show them unless a newer tap replaced them.
      if (_unsavedShotId === id && S.primaryShotId === id) {
        const savedRating = Number(next.rating) || 0;
        if ('rating' in _unsavedChoice && S.currentRating !== savedRating) { S.currentRating = savedRating; renderStars(savedRating); }
        if ('tasteTag' in _unsavedChoice) _renderTasteTagPills(tasteTagOf(next) ?? '');
      }
      if (_unsavedShotId === id) _clearSaveError();
      if (S.primaryShotId === id) _setAutoSaveStatus('saved');
    } else {
      _panelSaveFailed(id, prev, false, payload);
      // #2622: name the allowed range at the field the server refused.
      if (_panelShotId === id) markOutOfRange(['annDose', 'annTds', 'annMixGrams0', 'annMixGrams1', 'annMixGrams2', 'annMixGrams3'], false);
    }
  } finally { _saveCount--; }
}

export function scheduleAutoSave(): void {
  clearTimeout(_autoSaveTimer ?? undefined);
  _setAutoSaveStatus('pending');
  _autoSaveTimer = setTimeout(() => { _autoSaveTimer = null; void _performAnnotationSave(); }, 1000);
}

// Immediately runs a pending debounced save instead of waiting out the rest
// of its 1s delay — called on field blur, tab/page hide (visibilitychange)
// and mode-switch away from Shots (#430). Without this, editing a field and
// switching away inside that 1s window used to silently drop the edit; the
// removed explicit Save button was the only thing that had covered that gap
// before, so this flush takes over that responsibility explicitly rather
// than leaving it implicit in a button click.
// #2267: with no edit waiting it retries the open shot's failed save, unless a
// save is already running.
export function flushAutoSave(): void {
  if (_autoSaveTimer) {
    clearTimeout(_autoSaveTimer);
    _autoSaveTimer = null;
  } else if (_unsavedShotId === null || _unsavedShotId !== S.primaryShotId || _saveCount > 0) {
    return;
  }
  void _performAnnotationSave();
}

// #2431: the connection is back (SSE reconnect or the browser's online
// event): try the failed saves again. A success clears their messages
// through the normal save paths; another failure keeps them.
export async function retryFailedSaves(): Promise<void> {
  flushAutoSave();
  const quick = failedQuickRating();
  if (quick) await quickRateShot(quick.id, quick.field, quick.value);
}

// #2226: one tap in the quick rating strip (live view after a shot, newest
// unrated shot in the shot list) saves one field through the same merge
// endpoint as the autosave above; the stored star or tag tapped again clears
// it, as in this panel. When the strip's shot is the one open here, the panel
// takes the value first and a pending autosave is flushed, so this panel's own
// saves carry the new value instead of the old one.
export async function quickRateShot(id: number, field: 'rating' | 'tasteTag', value: string): Promise<void> {
  const ann = _shots().find(s => s.id === id)?.annotation;
  let patch: { rating: number | null } | { tasteTag: TasteTag | null };
  if (field === 'rating') {
    const n = parseInt(value, 10);
    if (!(n >= 1 && n <= 5)) return;
    patch = { rating: Number(ann?.rating) === n ? null : n };
  } else {
    const tag = tasteTagOf({ tasteTag: value });
    if (!tag) return;
    patch = { tasteTag: tasteTagOf(ann) === tag ? null : tag };
  }
  if (S.primaryShotId === id) {
    if ('rating' in patch) { S.currentRating = patch.rating ?? 0; renderStars(S.currentRating); }
    else _renderTasteTagPills(patch.tasteTag ?? '');
    panelChoiceEdited(field);
    flushAutoSave();
  }
  setQuickRatingError(null);
  // #2267: a failed quick save puts the open panel back to the stored value
  // (unless a newer panel edit waits) and leaves a lasting error in the strip
  // the user tapped; the shot list rows never changed, so they still agree.
  const failed = (offline: boolean): void => {
    if (S.primaryShotId === id && _autoSaveTimer === null) {
      if ('rating' in patch) { S.currentRating = Number(ann?.rating) || 0; renderStars(S.currentRating); }
      else _renderTasteTagPills(tasteTagOf(ann) ?? '');
    }
    setQuickRatingError(id, annotationSaveErrorText(offline), { id, field, value });
    renderSidebar();
  };
  _saveCount++;
  try {
    let r: Response;
    try { r = await annotateShot(id, patch); }
    catch { failed(true); return; }
    if (!r.ok) { failed(false); return; }
    const saved = await r.json().catch(() => null) as AnnotateResult | null;
    if (_panelShotId === id) _panelBase = { ..._panelBase, ...patch };
    let scoreChanged = false;
    const entry = _shots().find(s => s.id === id);
    if (entry) {
      entry.annotation = saved?.annotation ?? { ...entry.annotation, ...patch };
      if (saved) {
        scoreChanged = (entry.score ?? null) !== (saved.score ?? null) || (entry.usedBeanTarget ?? null) !== (saved.usedBeanTarget ?? null);
        entry.score = saved.score;
        entry.usedBeanTarget = saved.usedBeanTarget;
      }
    }
    // #1957: a new tag changes the grind advice of the open shot.
    if (('tasteTag' in patch || scoreChanged) && S.primaryShotId === id && _autoSaveTimer === null) window.updateView?.();
    renderSidebar();
    updateSidebarHighlighting();
  } finally { _saveCount--; }
}

// ── Drink & milk pills ────────────────────────────────────────────────────

export async function loadDrinkMenu(): Promise<void> {
  try {
    S.drinkMenu = await getMenu();
  } catch { /* non-critical */ }
}

// #654: optional per-install defaults auto-prefilled into a brand-new shot's
// annotation panel — loaded once at app init (boot/data.ts), same as
// loadDrinkMenu()/loadMilkTypes() above, and refreshed by
// components/shot-defaults-settings.ts whenever the Settings card saves.
export async function loadShotDefaults(): Promise<void> {
  try {
    const defaults = await getShotDefaults();
    if (defaults) S.shotDefaults = defaults;
  } catch { /* non-critical */ }
}

// Merges the configured shot defaults into a shot's annotation, but only
// when that annotation is genuinely empty — i.e. this shot has never been
// annotated (see go/internal/shots: a synced-but-untouched shot's annotation
// is always {}). Any existing annotation, even a single field, is returned
// completely untouched: a configured default must never overwrite something
// the user already recorded. Applied fields stay fully editable afterward —
// this only changes what the form starts out showing.
// An assistant's saved analysis is not the user's entry, so it does not count.
// #1954: with a default grinder a new shot opens with that grinder, the same
// one bean selection prefills from.
export function _applyShotDefaults(ann: AnnotationData | null | undefined): AnnotationData | null | undefined {
  if (ann && Object.keys(ann).some(k => k !== 'analysis')) return ann;
  const d = S.shotDefaults as Partial<ShotDefaults> | null;
  if (!d) return ann;
  return {
    drinkType:    d.drinkType    || null,
    coffee:       d.coffee       || null,
    beanId:       d.beanId       ?? null,
    basketId:     d.basketId     ?? null,
    puckScreenId: d.puckScreenId ?? null,
    grinder:      defaultGrinderName(S.coffeeLibrary) || d.grinder || '',
    dose:         d.dose         ?? null,
  };
}

export async function loadMilkTypes(): Promise<void> {
  try {
    const milks = await listMilks();
    if (milks) S.milkTypes = milks;
  } catch { /* non-critical */ }
}

export function _renderDrinkPills(selectedId: string): void {
  const container = document.getElementById('drinkPillsContainer');
  const hidden    = document.getElementById('annDrinkType') as HTMLInputElement | null;
  if (!container) return;
  if (!S.drinkMenu?.length) { container.innerHTML = html``; return; }
  container.innerHTML = joinHtml((S.drinkMenu as DrinkRow[]).map(m =>
    html`<button type="button" class="chip" aria-pressed="${esc(String(selectedId === m.id))}"
      data-action="select-drink" data-id="${esc(m.id)}">${esc(m.emoji)} ${esc(m.name)}</button>`
  ));
  if (hidden) hidden.value = selectedId || '';
}

export function selectDrinkType(id: string): void {
  const hidden = document.getElementById('annDrinkType') as HTMLInputElement | null;
  if (!hidden) return;
  const newVal = hidden.value === id ? '' : id;
  _renderDrinkPills(newVal);
  _updateMilkFieldVisibility();
  scheduleAutoSave();
}

export function _renderMilkPills(selectedId: string): void {
  const container = document.getElementById('milkPillsContainer');
  const hidden    = document.getElementById('annMilkType') as HTMLInputElement | null;
  if (!container) return;
  if (!S.milkTypes?.length) { container.innerHTML = html``; return; }
  container.innerHTML = joinHtml((S.milkTypes as MilkRow[]).map(m =>
    html`<button type="button" class="chip" aria-pressed="${esc(String(selectedId === String(m.id)))}"
      data-action="select-milk" data-id="${esc(String(m.id))}">${m.emoji ? esc(m.emoji) : MILK_ICON_SVG} ${esc(m.name)}</button>`
  ));
  if (hidden) hidden.value = selectedId || '';
}

export function selectMilkType(id: string): void {
  const hidden = document.getElementById('annMilkType') as HTMLInputElement | null;
  if (!hidden) return;
  const newVal = hidden.value === id ? '' : id;
  _renderMilkPills(newVal);
  scheduleAutoSave();
}

// ── Taste tag (#1957): at most one per shot, feeds the grind advice only ───

export function _renderTasteTagPills(selected: string): void {
  const container = document.getElementById('tasteTagPillsContainer');
  const hidden    = document.getElementById('annTasteTag') as HTMLInputElement | null;
  if (!container) return;
  container.innerHTML = joinHtml(TASTE_TAGS.map(tag =>
    html`<button type="button" class="chip" aria-pressed="${esc(String(selected === tag))}"
      data-action="select-taste-tag" data-id="${esc(tag)}">${esc(t(TASTE_TAG_LABELS[tag]))}</button>`
  ));
  if (hidden) hidden.value = selected;
}

export function selectTasteTag(id: string): void {
  const hidden = document.getElementById('annTasteTag') as HTMLInputElement | null;
  if (!hidden) return;
  _renderTasteTagPills(hidden.value === id ? '' : id);
  panelChoiceEdited('tasteTag');
  scheduleAutoSave();
}

// ── Frozen-portion pill (which pool of this bean's stock a shot used) ──────

// The portions of every bag that existed at the shot's time: portions stay in
// the freezer when a newer bag is added. Only portions with remaining stock are
// offered (a fully-thawed one has nothing left to pick).
function _activeFrozenPortionsForBean(bean: LibraryRow | null | undefined, shotMs: number): FrozenPortion[] {
  if (!bean) return [];
  const bags = Array.isArray(bean.bags) ? bean.bags as LibraryRow[] : [];
  const portions = bags.filter(b => ((b.openedAt as number) || 0) <= shotMs)
    .flatMap(b => Array.isArray(b.frozenPortions) ? b.frozenPortions as FrozenPortion[] : []);
  return portions.filter(p => (Number.isFinite(p.remainingCount) ? p.remainingCount as number : p.portionCount) > 0);
}

// #502: an explicit "not frozen" pill is always offered alongside any active
// frozen batches — the maintainer wants that to be a deliberate recorded choice, not
// just the absence of a selection. The whole field hides when the bean has
// no active frozen stock at all, since there'd be nothing to choose between.
export function _renderFrozenPortionPills(beanName: string | null, shotMs: number, selectedId: number | string | null | undefined, beanId?: number | null): void {
  const field     = document.getElementById('frozenPortionField');
  const container = document.getElementById('frozenPortionPillsContainer');
  const hidden    = document.getElementById('annFrozenPortionId') as HTMLInputElement | null;
  if (!field || !container || !hidden) return;
  // #1625: link the pills to the bean by its stable id when the annotation has
  // one, so a renamed bean still offers the same frozen batches.
  const bean = resolveBeanForAnnotation({ coffee: beanName, beanId }, S.coffeeLibrary?.beans);
  const portions = _activeFrozenPortionsForBean(bean, shotMs ?? Date.now());
  // A shot that used the last portion of a batch still holds that choice:
  // clearing the field here would auto-save `frozenPortionId: null` on the
  // next edit and book the portion back into stock.
  const selected = selectedId != null ? String(selectedId) : '';
  if (!portions.length) { field.style.display = 'none'; container.innerHTML = html``; hidden.value = selected; return; }
  field.style.display = '';
  const locale = localeFor(S.currentLang);
  const options = [{ id: '', label: t('ann_frozen_portion_none') }, ...portions.map(p => {
    const dateStr    = formatDate(p.frozenAt, locale);
    const remaining  = Number.isFinite(p.remainingCount) ? p.remainingCount as number : p.portionCount;
    // #811: no glyph in the label -- this string is rendered as an <option>
    // text node in one place and as escaped markup in another, and an <option>
    // cannot carry an inline SVG. The frozen state is already carried by the
    // portion count and date, and by the icon on the badge itself.
    return { id: String(p.id), label: `${remaining}/${p.portionCount} · ${dateStr}` };
  })];
  container.innerHTML = joinHtml(options.map(o =>
    html`<button type="button" class="chip" aria-pressed="${esc(String(selected === o.id))}" data-action="select-frozen-portion" data-id="${esc(o.id)}">${esc(o.label)}</button>`
  ));
  hidden.value = selected;
}

export function selectFrozenPortion(id: string | null | undefined): void {
  const hidden = document.getElementById('annFrozenPortionId');
  if (!hidden) return;
  const coffeeSelect = document.getElementById('annCoffee') as HTMLSelectElement | null;
  const beanName = coffeeSelect?.value?.trim() || null;
  // #456: the select's chosen option carries data-bean-id (see _renderBeanSelect),
  // so a renamed bean still resolves to the same frozen batches.
  const beanIdAttr = coffeeSelect ? coffeeSelect.selectedOptions[0]?.dataset.beanId : undefined;
  const beanId = beanIdAttr ? parseInt(beanIdAttr, 10) : null;
  const shot     = S.primaryShotId ? _shots().find(s => s.id === S.primaryShotId) : null;
  _renderFrozenPortionPills(beanName, shot ? shot.timestamp * 1000 : Date.now(), id || null, beanId);
  // #2481: the tracker follows the server's answer to the save below
  // (applyServedBeanAge); the old portion's age must not show until then.
  void updateDegassing(null);
  scheduleAutoSave();
}

export function _updateMilkFieldVisibility(): void {
  const field   = document.getElementById('milkTypeField');
  if (!field) return;
  const drinkId = (document.getElementById('annDrinkType') as HTMLSelectElement | null)?.value;
  const drink   = drinkId ? (S.drinkMenu as DrinkRow[] | undefined)?.find(d => d.id === drinkId) : undefined;
  // #1453: the backend books milk stock only when the drink's milkMl > 0, so
  // only offer the milk picker for a drink that actually uses milk.
  // A drink missing from S.drinkMenu (the menu has not loaded yet, or it was
  // removed) keeps the pre-#1453 behaviour: show the picker whenever milk types
  // exist, and never clear the saved milk, so opening such a shot cannot
  // autosave milkType: null.
  // No drink selected also keeps the saved milk: the picker is hidden as before,
  // but a shot annotated with a milk but no drink (older data, MCP annotate)
  // must not lose its milk on the next autosave. The milk is cleared only for a
  // known drink that does not use it.
  const unknownDrink = !!drinkId && !drink;
  const drinkUsesMilk = Number(drink?.milkMl) > 0;
  const visible      = unknownDrink
    ? !!S.milkTypes?.length
    : !!(S.milkTypes?.length && drinkId && drinkUsesMilk);
  field.style.display = visible ? '' : 'none';
  if (drink && !drinkUsesMilk) {
    const hidden = document.getElementById('annMilkType') as HTMLInputElement | null;
    if (hidden?.value) _renderMilkPills('');
  }
}

// Ported from PR #1120 (contributor branch origin/ppops-src/live-shot-setup)
// onto this TypeScript module by the ppops/port-1120-live-shot-setup branch:
// dev no longer has the contributor's public-src/views/shots/annotation.ts,
// so the three grinder-field helpers below and the selectId/fieldId arguments
// on the render helpers further down live here instead.
//
// The select-with-"Other…" grinder field. It fills an existing <select>/<input>
// pair by id, so the markup can stay static in index.html.
export function renderGrinderField(selectId: string, otherId: string, currentValue: string): void {
  const select = document.getElementById(selectId) as HTMLSelectElement | null;
  const other  = document.getElementById(otherId) as HTMLInputElement | null;
  if (!select) return;
  const grinders    = S.coffeeLibrary?.grinders || [];
  const knownNames  = new Set(grinders.map(g => g.name));
  // #1960: without library grinders the free-text input is the whole field.
  const isOther     = !grinders.length || (!!currentValue && !knownNames.has(currentValue));
  // #1960: the blank option keeps a shot without a grinder from taking the first one.
  select.innerHTML = html`<option value=""></option>${joinHtml(grinders.map(g =>
    html`<option value="${esc(g.name as string)}"${esc(!isOther && currentValue === g.name ? ' selected' : '')}>${esc(g.name as string)}</option>`
  ))}<option value="__other__"${esc(isOther ? ' selected' : '')}>${tHtml('dialin_wizard_grinder_other')}</option>`;
  select.value  = isOther ? '__other__' : currentValue;
  select.hidden = !grinders.length;
  if (other) {
    other.style.display = isOther ? '' : 'none';
    other.value = isOther ? currentValue : '';
    other.setAttribute('aria-label', t('dialin_wizard_grinder_other_ph'));
  }
}

// #1960: re-fills the options after the library changed and keeps the current
// choice. Leaves the field alone while it is being filled in: the text input has
// focus, or "Other…" was just picked and nothing is typed yet.
export function refreshGrinderField(selectId: string, otherId: string): void {
  const select = document.getElementById(selectId) as HTMLSelectElement | null;
  const other  = document.getElementById(otherId) as HTMLInputElement | null;
  if (!select) return;
  if (other && document.activeElement === other) return;
  if (!select.hidden && select.value === '__other__' && !other?.value.trim()) return;
  renderGrinderField(selectId, otherId, getGrinderFieldValue(selectId, otherId));
}

// Resolves the field's effective value: the select's own value, or the
// free-text fallback input's value when "other…" is selected.
export function getGrinderFieldValue(selectId: string, otherId: string): string {
  const select = document.getElementById(selectId) as HTMLSelectElement | null;
  const other  = document.getElementById(otherId) as HTMLInputElement | null;
  if (!select) return '';
  if (select.value === '__other__') return other?.value.trim() || '';
  return select.value;
}

// Toggles the free-text fallback input's visibility on select change.
export function handleGrinderFieldChange(selectId: string, otherId: string): void {
  const select = document.getElementById(selectId) as HTMLSelectElement | null;
  const other  = document.getElementById(otherId) as HTMLInputElement | null;
  if (!select || !other) return;
  other.style.display = select.value === '__other__' ? '' : 'none';
}

// selectedBeanId, when given, takes priority over selectedName: id survives
// a bean rename, name does not. Without it (or when it no longer resolves
// in the current library — e.g. a deleted bean), falls back to matching by
// name, same as before this second parameter existed.
// selectId defaults to the annotation panel's own #annCoffee — views/live.ts's
// pre-shot setup panel passes '#lsBean' to reuse this same in-stock/exhausted
// bean-listing logic instead of duplicating it.
export function _renderBeanSelect(selectedName: string | null, selectedBeanId: number | null, selectId = 'annCoffee'): void {
  const select = document.getElementById(selectId) as HTMLSelectElement | null;
  if (!select) return;
  const allBeans = (S.coffeeLibrary?.beans || []) as BeanRow[];
  // #933 (was #915): exhausted (zero-stock) beans used to be dropped from
  // the candidate list entirely -- but that also blocked logging the very
  // last shot against a bean that's genuinely down to 0 g. They now stay
  // selectable, just sorted after every in-stock bean and labelled "Empty"
  // so the common case (picking an in-stock bean) still reads cleanly.
  // null/undefined means untracked/unlimited stock and always sorts as
  // in-stock. #1225: remainingG is the server-computed total (SimulateBagQueue,
  // go/internal/library) returned by GET /api/library, so the "Empty" marker no
  // longer depends on which shots happen to be loaded in the browser.
  const inStock: LibraryRow[] = [];
  const exhausted: LibraryRow[] = [];
  for (const b of allBeans) {
    // #1958: an archived bean is no longer offered, unless it is the one already
    // chosen, so an old shot, draft, recipe or default never loses its bean.
    if (b.enabled === false && b.id !== selectedBeanId && b.name !== selectedName) continue;
    const remainingG = b.remainingG;
    (remainingG == null || remainingG > 0 ? inStock : exhausted).push(b);
  }
  // #456: data-bean-id lets _buildAnnotationPayload read off the currently
  // selected bean's stable id — only real library beans get one; a stale
  // name kept around because it no longer matches any current bean does not.
  const options: BeanOption[] = [
    ...inStock.map(b => ({ name: b.name as string, id: b.id as number, empty: false })),
    ...exhausted.map(b => ({ name: b.name as string, id: b.id as number, empty: true })),
  ];
  // A stale/renamed selection (no longer matching any current bean by name)
  // still needs its own carve-out entry, same as before #933.
  if (selectedName && !options.some(o => o.name === selectedName)) {
    const stale = allBeans.find(b => b.name === selectedName);
    options.push({ name: selectedName, id: stale ? stale.id as number : null, empty: false });
  }
  // Two beans can share a name, so exactly one option is marked: the one with
  // this id, else the first with this name.
  const selected = (selectedBeanId != null ? options.find(o => o.id === selectedBeanId) : undefined)
    ?? options.find(o => o.name === selectedName);
  // #946: built via the DOM API rather than an innerHTML string — every value
  // is already esc()'d, but the innerHTML sink makes CodeQL re-raise
  // js/xss-through-dom on every code move (#760, #93). textContent/value
  // assignments carry no such sink.
  const frag = document.createDocumentFragment();
  frag.append(new Option('', ''));
  for (const o of options) {
    const label = o.name + (o.empty ? ` (${t('lib_milk_empty')})` : '');
    const opt = new Option(label, o.name, false, o === selected);
    if (o.id != null) (opt.dataset as Record<string, unknown>).beanId = o.id;
    frag.append(opt);
  }
  select.replaceChildren(frag);
}

// #946: shared builder for the pure ID-based library <select>s below. `data`
// keys become data-* attributes (dataset.basketId -> data-basket-id), read
// back by _buildAnnotationPayload via selectedOptions[0].dataset.
function _fillIdSelect(select: HTMLSelectElement, noneLabel: string, items: LibraryRow[], selectedId: number | null, datasetKey: 'basketId' | 'puckscreenId'): void {
  const frag = document.createDocumentFragment();
  frag.append(new Option(noneLabel, ''));
  for (const it of items) {
    const opt = new Option(it.name as string, String(it.id), false, selectedId === it.id);
    // Raw value, exactly as the untyped .js assigned it: the real DOMStringMap
    // stringifies, while the select tests' fake DOM stores it verbatim — hence
    // the Record cast off DOMStringMap's string-only type.
    (opt.dataset as Record<string, unknown>)[datasetKey] = it.id;
    frag.append(opt);
  }
  select.replaceChildren(frag);
}

// #635: baskets/puck screens are pure ID-based library selections (unlike
// beans, there's no free-text legacy value to preserve) — value and
// data-basket-id/data-puckscreen-id both carry the id, mirroring
// _renderBeanSelect's data-attribute pattern for _buildAnnotationPayload.
// selectId/fieldId default to the annotation panel's own elements —
// views/live.ts's pre-shot setup panel (#lsBasket/#lsPuckScreen/#lsRecipe)
// passes its own ids to reuse this same library-backed population logic
// instead of duplicating it.
export function _renderBasketSelect(selectedId: number | null, selectId = 'annBasket'): void {
  const select = document.getElementById(selectId) as HTMLSelectElement | null;
  if (!select) return;
  const lib: CatalogLibrary = S.coffeeLibrary;
  _fillIdSelect(select, t('ann_basket_none'), lib.baskets || [], selectedId, 'basketId');
}

export function _renderPuckScreenSelect(selectedId: number | null, selectId = 'annPuckScreen'): void {
  const select = document.getElementById(selectId) as HTMLSelectElement | null;
  if (!select) return;
  const lib: CatalogLibrary = S.coffeeLibrary;
  _fillIdSelect(select, t('ann_puckscreen_none'), lib.puckScreens || [], selectedId, 'puckscreenId');
}

export function _renderRecipeSelect(selectedId: number | null, fieldId = 'recipeField', selectId = 'annRecipe'): void {
  const field  = document.getElementById(fieldId);
  const select = document.getElementById(selectId) as HTMLSelectElement | null;
  if (!field || !select) return;
  const lib: CatalogLibrary = S.coffeeLibrary;
  const recipes = lib.recipes || [];
  if (!recipes.length) { field.style.display = 'none'; return; }
  field.style.display = '';
  // #946: DOM API, not an innerHTML string (see _renderBeanSelect). Recipes
  // carry no data-* attribute — _buildAnnotationPayload reads annRecipe.value.
  const frag = document.createDocumentFragment();
  frag.append(new Option(t('ann_recipe_none'), ''));
  for (const r of recipes) frag.append(new Option(r.name, String(r.id), false, r.id === selectedId));
  select.replaceChildren(frag);
}

// ── Annotation panel ──────────────────────────────────────────────────────

export function renderStars(rating: number): void {
  document.querySelectorAll<HTMLElement>('#starRating .star').forEach(s => {
    const on = parseInt(s.dataset.val as string) <= rating;
    s.classList.toggle('active', on);
    s.setAttribute('aria-pressed', String(on));
  });
}

// #2416/#2481: the degassing tracker shows the bean's age at the shot, the
// served age the shot page badge shows (the stored beanAgeDays the server
// keeps current), never the age today. null when the shot has none; the
// tracker then hides.
export function _shotTrackerAge(ann: AnnotationData | null | undefined): number | null {
  return ann?.beanAgeDays ?? null;
}

// #2481: after a save the tracker shows the age the server answered, and a
// changed bean shows it as the hint under the bean select too.
export function applyServedBeanAge(prev: AnnotationData | null | undefined, next: AnnotationData): void {
  void updateDegassing(_shotTrackerAge(next), freshnessBeanId(next));
  const beanChanged = (prev?.beanId ?? null) !== (next.beanId ?? null)
    || (prev?.coffee ?? null) !== (next.coffee ?? null);
  const hintEl = document.getElementById('beanAgeHint');
  if (!beanChanged || !hintEl) return;
  const days = _shotTrackerAge(next);
  if (days != null) {
    hintEl.innerHTML = html`${BEAN_ICON_SVG} ${tHtml('bean_age_at_shot', days)}`;
    hintEl.style.display = '';
  } else {
    hintEl.style.display = 'none';
  }
}

// Guards the tracker against a slower answer for an earlier age.
let _degasToken = 0;

// `days` is the bean's age at the shot as the server serves it (_shotTrackerAge),
// so the tracker and the shot page badge always agree
// (#1953, #2416); without one the tracker hides.
export async function updateDegassing(days: number | null | undefined, beanId?: number | null): Promise<void> {
  const token = ++_degasToken;
  const tracker = document.getElementById('degassingTracker');
  const fill    = document.getElementById('degassingFill');
  const label   = document.getElementById('degassingLabel');
  if (!tracker || !fill || !label) return;
  if (days == null || days < 0 || days > 180) { tracker.style.display = 'none'; return; }
  // #1835/#1977/#2388: the server judges the age by the same windows as the
  // badge — per-bean override → roast level → global; the bar keeps its 42-day
  // scale, measured from the end of the fading band so a wider window still
  // fills the bar at the same point.
  const judged = await getFreshness({ days, bean: beanId ?? null });
  if (token !== _degasToken) return;
  if (!judged) { tracker.style.display = 'none'; return; }
  tracker.style.display = 'block';
  const w = judged.windows;
  const pct = Math.min(100, (days / (w.fadingUntil + 7)) * 100);
  fill.style.width = pct + '%';
  const state = judged.state ?? 'old';
  let color: string, text: string;
  switch (state) {
    case 'degassing': color = '#52525b'; text = t('degas_too_fresh', days); break;
    case 'almost':    color = '#eab308'; text = t('degas_almost',    days); break;
    case 'peak':      color = '#22c55e'; text = t('degas_optimal',   days); break;
    case 'fading':    color = '#f97316'; text = t('degas_aging',     days); break;
    default:          color = '#ef4444'; text = t('degas_old',       days);
  }
  fill.style.background = color;
  label.style.color     = color;
  label.textContent     = text;
}

// ── Shot photo ────────────────────────────────────────────────────────────

// Same crop as the shot photo always had: circle guide, square export.
const SHOT_PHOTO: PhotoCropShape = { shape: 'circle' };

// The photo as the verdict's round avatar; null hides it.
export function renderHeroPhoto(shotId: number | null): void {
  const el = document.getElementById('shotHeroPhoto') as HTMLImageElement | null;
  if (!el) return;
  if (shotId === null) {
    el.classList.remove('has-photo');
    el.removeAttribute('src');
    el.onclick = null;
    return;
  }
  el.onclick = () => { if (el.src) openLightbox(el.src); };
  void loadShotImageBlobUrl(shotId).then(url => {
    // Not the photo of a shot opened before this one, nor a ring without one.
    if (S.primaryShotId !== shotId) return;
    el.classList.toggle('has-photo', !!url);
    if (url) el.src = url;
  });
}

// Exported for the tests, same as the other underscore helpers here.
export function _renderShotPhoto(shot: { id: number; image?: string | null | undefined }): void {
  const thumb  = document.getElementById('annPhotoThumb') as HTMLImageElement;
  const remove = document.getElementById('annPhotoRemoveBtn') as HTMLElement;
  if (!thumb || !remove) return;
  if (shot.image) {
    thumb.style.display  = '';
    remove.style.display = '';
    thumb.setAttribute('data-clickable', '');
    void loadShotImageBlobUrl(shot.id).then(url => { if (url) thumb.src = url; });
  } else {
    thumb.style.display  = 'none';
    thumb.removeAttribute('src');
    thumb.removeAttribute('data-clickable');
    remove.style.display = 'none';
  }
  const adjust = document.getElementById('annPhotoAdjustBtn');
  if (adjust) {
    adjust.style.display = shot.image ? '' : 'none';
    // `onclick`, not addEventListener: re-rendering the panel must not stack handlers.
    adjust.onclick = () => { void adjustShotImage(); };
  }
}

export function openShotPhotoLightbox(): void {
  const thumb = document.getElementById('annPhotoThumb') as HTMLImageElement | null;
  if (!thumb || !thumb.hasAttribute('data-clickable') || !thumb.src) return;
  openLightbox(thumb.src);
}

export async function uploadShotImage(input: HTMLInputElement): Promise<void> {
  const file = input.files?.[0];
  if (!file || !S.primaryShotId) return;
  const id = S.primaryShotId;
  const r = await cropAndUploadPhoto(shotImageUrl(id), file, SHOT_PHOTO);
  input.value = '';
  if (!r) return;
  await _storeShotPhoto(id, r);
}

/** Reopen the crop dialog on the shot photo, re-cropping its stored original. */
export async function adjustShotImage(): Promise<void> {
  const id = S.primaryShotId;
  if (!id) return;
  const row = _shots().find(s => s.id === id);
  if (!row?.image) return;
  const r = await adjustPhoto(shotImageUrl(id), row.imageCrop, SHOT_PHOTO);
  if (!r) return;
  await _storeShotPhoto(id, r);
}

// Patches only the two photo fields: the response is the whole shot, datapoints included.
async function _storeShotPhoto(id: number, r: Response): Promise<void> {
  const saved = await savedPhotoRow<{ image?: string | null; imageCrop?: ImageCrop | null }>(r);
  if (!saved) return;
  const entry = _shots().find(s => s.id === id);
  if (entry) {
    entry.image = saved.image ?? null;
    if (saved.imageCrop) entry.imageCrop = saved.imageCrop;
    else delete entry.imageCrop;
  }
  invalidateShotImage(id);
  // The open panel may show another shot by now.
  if (S.primaryShotId === id) {
    _renderShotPhoto({ id, image: saved.image });
    if (S.compareShotId == null) renderHeroPhoto(saved.image ? id : null);
  }
  renderSidebar();
  updateSidebarHighlighting();
}

export async function removeShotImage(): Promise<void> {
  if (!S.primaryShotId) return;
  const id = S.primaryShotId;
  const r = await deleteShotImage(id);
  if (!r.ok) { showToast(t('error_generic', r.status)); return; }
  const idx = S.shots.findIndex(s => s.id === id);
  if (idx !== -1) {
    const entry = S.shots[idx];
    // The server drops the image and the original together.
    if (entry) { delete entry.image; delete entry.imageCrop; }
  }
  invalidateShotImage(id);
  _renderShotPhoto({ id, image: null });
  if (S.primaryShotId === id) renderHeroPhoto(null);
  renderSidebar();
  updateSidebarHighlighting();
}

export function renderAnnotationPanel(shot: AnnotationShot): void {
  // #2463: a refresh of the open shot must not overwrite an edit that waits
  // for its save or is being saved; that save brings form and list in line.
  // #2469: nor the entries of a failed save kept for the retry.
  const sameShot = shot.id === _panelShotId;
  if (sameShot && (_autoSaveTimer !== null || _saveCount > 0 || _unsavedShotId === shot.id)) return;
  const ann = _applyShotDefaults(shot.annotation || {}) || {};
  _renderShotPhoto(shot);
  S.currentRating = ann.rating || 0;
  renderStars(S.currentRating);
  _renderBeanSelect(ann.coffee || null, ann.beanId ?? null);
  _renderBasketSelect(ann.basketId ?? null);
  _renderPuckScreenSelect(ann.puckScreenId ?? null);
  _renderFrozenPortionPills(ann.coffee || null, shot?.timestamp ? shot.timestamp * 1000 : Date.now(), ann.frozenPortionId ?? null, ann.beanId ?? null);
  renderGrinderField('annGrinder', 'annGrinderOther', ann.grinder || '');
  renderGrindField('annGrindSetting', ann.grinder || '', ann.grindSetting ?? '');
  (document.getElementById('annDose') as HTMLInputElement).value         = String(ann.dose        || '');
  // #1837: after the bean select and the dose it renders row 1 from — a saved
  // mix restores its rows and takes the dose over as their sum.
  loadBeanMix(ann);
  void updateDegassing(_shotTrackerAge(ann), freshnessBeanId(ann));
  (document.getElementById('annTds') as HTMLInputElement).value          = String(ann.tds         || '');
  (document.getElementById('annNotes') as HTMLInputElement).value        = ann.notes        || '';
  _renderTasteTagPills(tasteTagOf(ann) ?? '');
  _renderDrinkPills(ann.drinkType || '');
  _renderMilkPills(ann.milkType ? String(ann.milkType) : '');
  _updateMilkFieldVisibility();
  _renderRecipeSelect(ann.recipeId || null);
  if (!sameShot) {
    _clearSaveError(); // #2267: a failed save of the previous shot ends here
    _setAutoSaveStatus('idle'); // #430: clear any leftover status from the previously viewed shot
  }
  _panelShotId = shot.id;
  _panelBase = { ...shot.annotation };
  // #2152: who ordered the shot shows once, as a row of the page's Coffee
  // group (updateView), no longer as a second badge here.
}

export async function quickClone(): Promise<void> {
  const primaryId = S.primaryShotId;
  if (!primaryId) return;
  const currentShot = _shots().find(s => s.id === primaryId);
  // Only the same machine's earlier shot: global ids put every machine-2 shot
  // above all machine-1 shots, so an id-only search crosses machines.
  const prev = _shots()
    .filter(s => s.id < primaryId && s.machineId === currentShot?.machineId)
    .sort((a, b) => b.id - a.id)[0];
  if (!prev) return;
  const ann         = prev.annotation || {};
  // Prefer the currently-viewed shot's own bean when it already has one
  // annotated — only fall back to the previous shot's bean otherwise (#389).
  const currentAnn   = currentShot?.annotation || {};
  const useCurrentAnn = !!currentAnn.coffee;
  const beanName      = currentAnn.coffee || ann.coffee || null;
  // #456: beanId mirrors the same currentAnn/ann precedence as beanName.
  // Passed into _renderBeanSelect() below so it matches by id against the
  // CURRENT library (handles a bean renamed since either annotation was
  // saved), and passed through explicitly too for the grind/degassing
  // lookups that run before the DOM has been re-rendered with the new
  // selection.
  const beanId = useCurrentAnn ? (currentAnn.beanId ?? null) : (ann.beanId ?? null);
  _renderBeanSelect(beanName, beanId);
  // #1837: a clone is a single-bean shot again — the previous shot's mix rows
  // never carry over (the bean select above already shows its primary bean).
  resetBeanMix();
  // Grinder/grind setting/dose come from this bean's own history, not
  // blindly from prev — prev may have used a different bean entirely.
  // "↩ Letzten" means the grind last used for this bean, so prefer the
  // bean's most recently annotated shot over the best-scoring combo here.
  // #2329: the server picks the bean's most recent setting (#389).
  const served = beanName ? await getGrindSuggestion({ beanId, bean: beanName }).catch(() => null) : null;
  const suggested = served?.recent ?? { grinder: '', grindSetting: '', dose: '' };
  // #1954: with a default grinder, a clone always uses that grinder and only
  // its own setting — the previous shot's value is on another scale, so an
  // empty suggestion stays empty instead of copying ann.
  const defaultGrinder = defaultGrinderName(S.coffeeLibrary);
  const clonedGrinder = defaultGrinder || suggested.grinder || ann.grinder || '';
  renderGrinderField('annGrinder', 'annGrinderOther', clonedGrinder);
  renderGrindField('annGrindSetting', clonedGrinder, defaultGrinder ? suggested.grindSetting : (suggested.grindSetting || ann.grindSetting || ''));
  (document.getElementById('annDose') as HTMLInputElement).value         = String(suggested.dose         || ann.dose         || '');
  void updateDegassing(null); // #2481: the save answer brings the age
  // Basket/puck screen are equipment, not per-shot state — carried over from
  // the previous shot like the grinder above, rather than reset like the
  // frozen-portion choice below.
  _renderBasketSelect(ann.basketId ?? null);
  _renderPuckScreenSelect(ann.puckScreenId ?? null);
  _renderDrinkPills(ann.drinkType || '');
  _renderMilkPills('');
  _updateMilkFieldVisibility();
  _renderRecipeSelect(ann.recipeId || null);
  // Frozen-portion choice is per-shot, not carried over from prev — a clone
  // starts unset (like milk above), even if prev used a frozen portion.
  _renderFrozenPortionPills(beanName, currentShot?.timestamp ? currentShot.timestamp * 1000 : Date.now(), null, beanId);
  // #430: quickClone sets field values programmatically (no 'input' event
  // fires), so it must schedule the save itself — there's no explicit Save
  // button left to catch this otherwise.
  scheduleAutoSave();
}

// #1837: the mix editor needs a bean <select> renderer and the panel's save
// scheduler; annotation-mix.ts cannot import them (that would close an import
// cycle), so they are handed over here.
initBeanMix(_renderBeanSelect, scheduleAutoSave);
