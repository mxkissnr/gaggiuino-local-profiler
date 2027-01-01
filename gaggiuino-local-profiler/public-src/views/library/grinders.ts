// Grinder list + grinder form sections of the Library view, split out of
// views/library.ts. Pure move + type port (Part of #1115); no behavior change.
import { S } from '../../state/index.js';
import { t, tHtml } from '../../i18n.js';
import * as libraryApi from '../../api/library.js';
import { esc, html, joinHtml, toIsoDateInput, localMidnightMs, formatDate, formatDecimal } from '../../utils.js';
import { localeFor } from '../../constants.js';
import { WRENCH_ICON_SVG, ICON_TRASH } from '../../icons.js';
import { attachAutocomplete } from '../../components/autocomplete.js';
import { showToast } from '../../components/toast.js';
import { confirmDialog } from '../../components/confirm-dialog.js';
import { cropAndUploadPhoto, adjustPhoto, savedPhotoRow } from '../../photo-upload.js';
import type { PhotoCropShape } from '../../photo-upload.js';
import { openLightbox } from '../../components/lightbox.js';
import { loadGrinderImageBlobUrl, invalidateGrinderImage, whenNearScreen } from '../../bean-image.js';
import { markFieldInvalid, markOutOfRange } from '../../components/field-error.js';
import { bindFormAutosave } from '../../components/form-autosave.js';
import { renderGrinderScaleForm, readGrinderScaleForm } from '../shots/grind-field.js';
import type { Grinder } from '../../api/types.js';
import * as library from '../library.js';

// Circular with library.ts (it re-exports this module): the namespace is read
// only at call time, never copied at module load.

// Same 1:1 crop the grinder photo always had.
const GRINDER_PHOTO: PhotoCropShape = { shape: 'square' };


// Burr-type suggestions for the grinder form (moved out of the old <datalist>
// markup in index.html). Resolved on open so they follow a language change.
function _burrTypeSuggestions(): string[] {
  return [
    t('grinder_burr_conical_steel'), t('grinder_burr_conical_ceramic'),
    t('grinder_burr_flat_steel'), t('grinder_burr_flat_ceramic'),
  ];
}

// Narrows the generated Grinder schema to what the runtime sends:
// zeroPointHistory entries always carry both fields (the spec marks neither
// required), and wear is always { shotsSinceBurrs, gramsSinceBurrs }.
export type GrinderRow = Omit<Grinder, 'wear' | 'zeroPointHistory'> & {
  zeroPointHistory?: { zeroPoint: number; since: number }[];
  wear?: { shotsSinceBurrs: number; gramsSinceBurrs: number } | undefined;
};

// state/index.ts types library rows as opaque LibraryRow records; this section
// owns the grinder shape, reached through one typed view of the same array.
function _grinders(): GrinderRow[] {
  return S.coffeeLibrary.grinders as GrinderRow[];
}

// Same reason as GrinderRow: the API client returns the lagging generated type.
function _asRow(grinder: Grinder): GrinderRow {
  return grinder as GrinderRow;
}

// Every form field read/written here is an <input>; the shared .value API is
// all that is used. The grinder form's markup is static in index.html, so this
// module renders no field and has no accessible name to add (#1547).
function _input(id: string): HTMLInputElement {
  return document.getElementById(id) as HTMLInputElement;
}

function _el(id: string): HTMLElement {
  return document.getElementById(id) as HTMLElement;
}

// The zero point shown for a grinder: the newest entry of its history (#2329:
// display only; grind settings are moved to it on the server).
function _currentZeroPoint(grinder: { zeroPointHistory?: unknown } | null | undefined): number | null {
  const history = Array.isArray(grinder?.zeroPointHistory) ? grinder.zeroPointHistory as { zeroPoint: number; since: number }[] : [];
  let newest: { zeroPoint: number; since: number } | null = null;
  for (const e of history) if (!newest || e.since >= newest.since) newest = e;
  return newest ? newest.zeroPoint : null;
}

function _zeroPointValue(grinder: GrinderRow | null | undefined): string {
  const zeroPoint = _currentZeroPoint(grinder);
  return zeroPoint != null ? String(zeroPoint) : '';
}

// ── Grinder list ──────────────────────────────────────────────────────────
// The purchase date in the app's language; free text from older versions as is.
function _dateText(raw: string | null | undefined): string {
  const ms = localMidnightMs(toIsoDateInput(raw));
  return Number.isNaN(ms) ? raw || '' : formatDate(ms, localeFor(S.currentLang));
}

export function renderGrinderList(): void {
  const el = document.getElementById('grinderListUI');
  if (!el) return;
  // Grinders are shared equipment, not scoped to the active machine — always
  // render the full library regardless of S.activeMachineId. This reverts
  // the display-filtering part of #334; see #339 for why that filter was
  // wrong (it hid nearly the whole library once a second machine existed).
  const grinders = _grinders();
  if (!grinders.length) {
    el.innerHTML = html`<div class="lib-empty">${tHtml('lib_empty_grinders')}</div>`;
    return;
  }
  // codeql[js/xss-through-dom] false positive: esc()/escapeHtml() already applied, see #760
  el.innerHTML = joinHtml(grinders.map(g => {
    const extra = [g.burrType, _dateText(g.purchaseDate)].filter(Boolean).join(' · ');
    const zeroPoint = _currentZeroPoint(g);
    return html`
    <div class="lib-item">
      ${g.image ? html`<img class="lib-grinder-thumb" data-grinder-id="${esc(g.id)}" alt="">` : html``}
      <button type="button" class="lib-item-open" data-action="edit-grinder" data-id="${esc(g.id)}">
        <span class="lib-item-name-row">
          <span class="lib-item-name">${esc(g.name)}</span>
          ${g.isDefault === true ? html`<span class="badge">${tHtml('lib_grinder_default')}</span>` : html``}
        </span>
        ${extra ? html`<span class="lib-item-sub lib-item-extra">${esc(extra)}</span>` : html``}
        ${g.notes ? html`<span class="lib-item-sub">${esc(g.notes)}</span>` : html``}
        ${zeroPoint != null ? html`<span class="lib-item-sub">${tHtml('lib_grinder_zero_point')}: ${esc(String(zeroPoint))}</span>` : html``}
        ${g.wear ? html`<span class="lib-item-sub lib-grinder-wear"><span>${WRENCH_ICON_SVG} ${tHtml('lib_grinder_wear', g.wear.shotsSinceBurrs, esc(formatWearGrams(g.wear.gramsSinceBurrs)))}</span></span>` : html``}
      </button>
      <details class="lib-sheet-more">
        <summary aria-label="${tHtml('lib_sheet_more')}">⋯</summary>
        <div class="lib-sheet-menu-list">
          ${g.wear ? html`<button type="button" class="lib-sheet-menu-item" data-action="reset-grinder-burrs" data-id="${esc(g.id)}">${WRENCH_ICON_SVG} ${tHtml('lib_grinder_reset_burrs')}</button>
          <span class="lib-sheet-menu-sep"></span>` : html``}
          <button type="button" class="lib-sheet-menu-item del" data-action="delete-grinder" data-id="${esc(g.id)}">${ICON_TRASH} ${tHtml('lib_btn_delete')}</button>
        </div>
      </details>
    </div>`;
  }));
  loadGrinderThumbnails();
}

// Mirrors the g/kg formatting used by the analytics "Total Coffee" tile.
function formatWearGrams(g: number): string {
  return g >= 1000 ? formatDecimal(g / 1000, 1) + ' kg' : Math.round(g) + ' g';
}

// Grinder images need the auth token, so <img src> can't point at the API
// directly (see bean-image.ts) — set the blob-url src async after render.
// #441: click opens the fullscreen lightbox, same as bean photos (#440).
function loadGrinderThumbnails(): void {
  document.querySelectorAll<HTMLImageElement>('.lib-grinder-thumb[data-grinder-id]').forEach(img => {
    const id = Number(img.dataset.grinderId);
    whenNearScreen(img, () => {
      void loadGrinderImageBlobUrl(id).then(url => {
        if (!url) return;
        img.src = url;
        img.onclick = e => { e.stopPropagation(); openLightbox(img.src); };
      });
    });
  });
}

// ── Grinder form ──────────────────────────────────────────────────────────
// The form saves itself while editing (#1962); the save button stays for
// creating. Bound once, on the first open (the form element is persistent);
// the returned reset runs on every open so the last entry's state never shows
// on the next one (#2098).
let _resetAutosave: (() => void) | null = null;

export function openGrinderForm(grinder?: GrinderRow | null): void {
  S.grinderEditId = grinder ? grinder.id : null;
  _input('grinderFormName').value  = grinder?.name  || '';
  _input('grinderFormNotes').value = grinder?.notes || '';
  _input('grinderFormBurrType').value     = grinder?.burrType || '';
  attachAutocomplete(_input('grinderFormBurrType'), () => _burrTypeSuggestions());
  _input('grinderFormPurchaseDate').value = toIsoDateInput(grinder?.purchaseDate);
  renderGrinderScaleForm(grinder?.scale);
  _el('grinderFormImageField').style.display = grinder ? '' : 'none';
  _el('grinderFormImageAdjustBtn').style.display = grinder?.image ? '' : 'none';
  // onclick, not addEventListener: reopening the form must not stack handlers.
  _el('grinderFormImageAdjustBtn').onclick = () => { if (S.grinderEditId) void _adjustGrinderImage(S.grinderEditId); };
  // Zero-point tracking only makes sense once a grinder already has shot
  // history to correct — hidden for a brand-new grinder, same as the photo
  // field above.
  _el('grinderFormZeroPointField').style.display = grinder ? '' : 'none';
  _input('grinderFormZeroPoint').value = _zeroPointValue(grinder);
  _input('grinderFormZeroPointSince').value = '';
  renderGrinderZeroPointHistory(grinder);
  // Editing saves itself, so the button would only be a second way to save.
  const saveBtn = document.getElementById('saveGrinderBtn');
  if (saveBtn) saveBtn.style.display = grinder ? 'none' : '';
  _resetAutosave ??= bindFormAutosave(_el('grinderAddForm'), {
    isEditing: () => !!S.grinderEditId,
    save: async () => { const ok = await _persistGrinder(); if (ok) renderGrinderList(); return ok; },
  });
  _resetAutosave();
  _el('grinderAddForm').classList.add('open');
  _el('grinderAddTrigger').style.display = 'none';
  _input('grinderFormName').focus();
}

export function closeGrinderForm(): void {
  S.grinderEditId = null;
  _el('grinderAddForm').classList.remove('open');
  _el('grinderAddTrigger').style.display = '';
}

export function editGrinder(id: number): void {
  const g = _grinders().find(g => g.id === id);
  if (g) openGrinderForm(g);
}

function renderGrinderZeroPointHistory(grinder: GrinderRow | null | undefined): void {
  const el = document.getElementById('grinderFormZeroPointHistory');
  if (!el) return;
  const history = grinder?.zeroPointHistory;
  if (!Array.isArray(history) || !history.length) { el.innerHTML = html``; return; }
  const sorted = [...history].sort((a, b) => a.since - b.since);
  el.innerHTML = html`<div class="zp-history">${joinHtml(sorted.map(e => {
    const date = formatDate(e.since, localeFor(S.currentLang));
    return html`<div class="zp-history-entry">
      <span>${esc(String(e.zeroPoint))} &mdash; ${esc(date)}</span>
      <button type="button" class="btn btn--danger btn--icon" data-action="delete-grinder-zero-point" data-id="${esc(grinder?.id)}" data-since="${esc(e.since)}" title="${tHtml('lib_grinder_zero_point_delete')}">&#x2715;</button>
    </div>`;
  }))}</div>`;
}

export async function deleteGrinderZeroPointEntry(grinderId: number, since: number): Promise<void> {
  const result = await libraryApi.deleteGrinderZeroPoint(grinderId, since);
  if (!result) return;
  const updated = _asRow(result);
  const grinders = _grinders();
  const idx = grinders.findIndex(g => g.id === grinderId);
  if (idx !== -1) {
    const existing = grinders[idx];
    if (existing) grinders[idx] = { ...updated, wear: existing.wear };
  }
  renderGrinderList();
  // Refresh history in open form if editing the same grinder.
  if (S.grinderEditId === grinderId) {
    _input('grinderFormZeroPoint').value = _zeroPointValue(updated);
    renderGrinderZeroPointHistory(updated);
  }
}

// A second Save while the first request is pending must not create the grinder
// twice (#2022); same guard as the bean form's _beanSaveInFlight. The form
// saves through more than one request, so the flag covers the whole sequence.
let _grinderSaveInFlight = false;

// Reads, validates and persists the form; leaves the form open and does not
// clear the edit id, so autosave can keep saving the same grinder (#1962).
async function _persistGrinder(): Promise<boolean> {
  if (_grinderSaveInFlight) return false;
  const name         = _input('grinderFormName').value.trim();
  const notes        = _input('grinderFormNotes').value.trim();
  const burrType     = _input('grinderFormBurrType').value.trim();
  const purchaseDate = _input('grinderFormPurchaseDate').value.trim();
  if (!name) { markFieldInvalid(_input('grinderFormName')); return false; }
  if (markOutOfRange(['grinderFormPurchaseDate'])) return false;
  // #1961: undefined means the scale fields are invalid and already say so.
  const scale = readGrinderScaleForm();
  if (scale === undefined) return false;
  const editId = S.grinderEditId;
  _grinderSaveInFlight = true;
  const saveBtn = document.getElementById('saveGrinderBtn') as HTMLButtonElement | null;
  if (saveBtn) saveBtn.disabled = true;
  try {
    const first = await libraryApi.saveGrinder(editId, { name, notes, burrType, purchaseDate, scale });
    if (!first) { showToast(t('gm_toast_save_error')); return false; }
    let saved = _asRow(first);

    if (editId) {
      const zpRaw    = _input('grinderFormZeroPoint').value.trim();
      const sinceRaw = _input('grinderFormZeroPointSince').value.trim();
      if (zpRaw !== '') {
        const zeroPoint = parseFloat(zpRaw);
        const sinceMs   = sinceRaw ? localMidnightMs(sinceRaw) : 0;
        // For "now" inserts (sinceMs=0) the backend deduplicates on value;
        // for retroactive inserts we always send (dedup is on exact since+value pair).
        const isRetroactive = sinceMs > 0;
        if (!Number.isNaN(zeroPoint) && (isRetroactive || zeroPoint !== _currentZeroPoint(saved))) {
          const updated = await libraryApi.setGrinderZeroPoint(editId, zeroPoint, isRetroactive ? sinceMs : undefined);
          if (updated) saved = _asRow(updated);
        }
      }
    }

    const grinders = _grinders();
    if (editId) {
      const idx = grinders.findIndex(g => g.id === editId);
      // The PUT response doesn't recompute wear stats — keep the existing ones
      // until the next full library load rather than dropping the card.
      if (idx !== -1) {
        const existing = grinders[idx];
        if (existing) grinders[idx] = { ...saved, wear: existing.wear };
      }
    } else {
      grinders.push(saved);
    }
    library.updateLibraryDatalist();
    return true;
  } catch {
    // A throw in any of these requests left the user with no message.
    showToast(t('gm_toast_save_error'));
    return false;
  } finally {
    _grinderSaveInFlight = false;
    if (saveBtn) saveBtn.disabled = false;
  }
}

export async function saveGrinder(): Promise<void> {
  const ok = await _persistGrinder();
  if (!ok) return;
  closeGrinderForm();
  renderGrinderList();
}

export async function resetGrinderBurrs(id: number): Promise<void> {
  if (!await confirmDialog(t('lib_grinder_confirm_reset_burrs'))) return;
  const saved = await libraryApi.resetGrinderBurrs(id);
  if (!saved) { showToast(t('gm_toast_save_error')); return; }
  const grinders = _grinders();
  const idx = grinders.findIndex(g => g.id === id);
  if (idx !== -1) grinders[idx] = _asRow(saved);
  renderGrinderList();
}

export async function uploadGrinderImage(id: number, input: HTMLInputElement): Promise<void> {
  const file = input.files![0];
  if (!file) return;
  const r = await cropAndUploadPhoto(libraryApi.libraryImageUrl('grinder', id), file, GRINDER_PHOTO);
  // eslint-disable-next-line require-atomic-updates -- `input` is a per-call function parameter (the DOM element passed in), not shared state
  input.value = '';
  if (!r) return;
  await _storeGrinderPhoto(id, r);
}

async function _adjustGrinderImage(id: number): Promise<void> {
  const grinder = _grinders().find(g => g.id === id);
  if (!grinder?.image) return;
  const r = await adjustPhoto(libraryApi.libraryImageUrl('grinder', id), grinder.imageCrop, GRINDER_PHOTO);
  if (!r) return;
  await _storeGrinderPhoto(id, r);
}

async function _storeGrinderPhoto(id: number, r: Response): Promise<void> {
  const saved = await savedPhotoRow<GrinderRow>(r);
  if (!saved) return;
  const grinders = _grinders();
  const idx = grinders.findIndex(g => g.id === id);
  if (idx !== -1) grinders[idx] = saved;
  invalidateGrinderImage(id);
  renderGrinderList();
  if (S.grinderEditId === id) _el('grinderFormImageAdjustBtn').style.display = '';
}

export async function deleteGrinder(id: number): Promise<void> {
  if (!await confirmDialog(t('lib_confirm_delete_grinder'), { confirmLabel: t('lib_btn_delete'), destructive: true })) return;
  const r = await libraryApi.deleteGrinderPermanently(id);
  if (!r.ok) { showToast(t('error_generic', r.status)); return; }
  S.coffeeLibrary.grinders = S.coffeeLibrary.grinders.filter(g => g.id !== id);
  library.updateLibraryDatalist();
  renderGrinderList();
}
