import { S } from '../../state/index.js';
import { t } from '../../i18n.js';
import { confirmDialog } from '../../components/confirm-dialog.js';
import { showToast } from '../../components/toast.js';
import { html, toIsoDateInput, parseBestForUseDays } from '../../utils.js';
import type { RoastLevel } from '../../utils.js';
import { CLOSE_ICON_SVG } from '../../icons.js';
import { attachSheetSwipe, attachSheetScrollState, animateSheetOut, settleSheetOut, startSheetEnter } from '../../components/sheet-swipe.js';
import { classifyBeanBags } from './bags.js';
import type { BeanRow } from './bags.js';
import { _beanList, _state, _field, _el } from './bean-shared.js';
import type { BeanListRow } from './bean-shared.js';
import { populateOriginSelect, bindOriginInput, setFormOrigins, populateSuggestionDatalists, bindFlavorInput, setFormFlavors, commitFlavorInput, formFlavors, formOrigins } from './bean-form-chips.js';
import { updateStickerButton, clearStagedBeanImage, stagedBeanImage, adjustBeanImage } from './bean-sticker.js';
import {
  sheetBeanId, forgetSheetReturnFocus, openBeanSheet, closeBeanSheet,
  _overlayShieldsSheets, _trapTab, _dropNewShelfTile,
} from './bean-sheet.js';
import * as libraryApi from '../../api/library.js';
import { saveNewPhoto, savedPhotoRow } from '../../photo-upload.js';
import type { Bean } from '../../api/types.js';
import { invalidateBeanImage } from '../../bean-image.js';
import { markFieldInvalid, clearFieldInvalid } from '../../components/field-error.js';
import { ApiError } from '../../api/fetch.js';
import { bindFormAutosave } from '../../components/form-autosave.js';
import { renderRecipeList } from './recipes.js';
import { openNewBagForm } from './bean-card.js';
import * as library from '../library.js';

// Circular with library.ts (it re-exports this module): the namespace is read
// only at call time, never copied at module load.

// ── Bean form sheet (#1349) ───────────────────────────────────────────────
// The bean form is static markup in index.html. Rather than re-template it,
// opening the form moves that same node into this sheet and closing moves it
// back, so every input value, id and listener survives untouched.
let _formSheetHost: HTMLElement | null = null;
let _formSheetBody: HTMLElement | null = null;
let _formSheetBackdrop: HTMLElement | null = null;
let _formSheetSection: HTMLElement | null = null;
let _formSheetTitle: HTMLElement | null = null;
let _formSheetKeyHandler: ((e: KeyboardEvent) => void) | null = null;
let _formHomeParent: Node | null = null;
let _formHomeNext: Node | null = null;
let _formReturnBeanId: number | null = null;
let _beanFormDirty = false;
let _beanFormDirtyBound = false;
// The roast date the form was prefilled with (the current bag's, see
// openBeanForm). saveBeanInternal compares against it so an edit that leaves
// the field untouched sends no roastDate at all (#1606).
let _beanFormPrefilledRoastDate = '';
// True from just before the save POST until it settles. A second Save tap
// while the first is pending is ignored instead of creating the bean twice
// (#1614 slice 4).
let _beanSaveInFlight = false;
// An autosave that arrived while the previous one was still in flight. Only an
// edit queues: the edit form must end with the user's last keystroke on the
// server, whereas a create is submitted explicitly.
let _beanSaveQueued = false;
// The form saves itself while editing (#1962); the save button stays for
// creating. Bound once, on the first open (the form element is persistent);
// the returned reset runs on every open so the last entry's state never shows
// on the next one (#2098).
let _resetAutosave: (() => void) | null = null;
// The sheet bar's action row, kept so the autosave status can sit in the bar:
// the form's own action row is hidden while editing.
let _formSheetHeadActions: HTMLElement | null = null;
// True while the discard question is up (#2144): a second close neither
// asks twice nor lets the sheet's own keys act under the dialog.
let _askingDiscard = false;

function _rememberFormHome(): void {
  const form = typeof document !== 'undefined' ? document.getElementById('beanAddForm') : null;
  if (!form || !form.parentNode) return;
  // While the form sits in our own sheet body there is no home to learn;
  // re-recording on every other open also keeps the reference valid if the
  // library markup around the form is ever rebuilt.
  if (_formSheetBody && form.parentNode === _formSheetBody) return;
  _formHomeParent = form.parentNode;
  _formHomeNext = form.nextSibling;
}

function _restoreFormHome(): void {
  const form = typeof document !== 'undefined' ? document.getElementById('beanAddForm') : null;
  if (!form || !_formHomeParent) return;
  form.classList?.remove('open');
  if (_formHomeNext && _formHomeNext.parentNode === _formHomeParent) {
    _formHomeParent.insertBefore(form, _formHomeNext);
  } else {
    _formHomeParent.appendChild(form);
  }
}

// Persistent host, built once from the same classes as the detail sheet.
function _beanFormSheetHost(): HTMLElement | null {
  if (_formSheetHost) return _formSheetHost;
  if (typeof document === 'undefined'
    || typeof document.createElement !== 'function'
    || !document.body
    || typeof document.body.appendChild !== 'function') return null;

  const host = document.createElement('div');
  host.id = 'beanFormSheet';
  host.className = 'lib-sheet-host';

  const backdrop = document.createElement('div');
  backdrop.className = 'lib-sheet-backdrop';
  backdrop.setAttribute('data-action', 'close-bean-form-sheet');
  host.appendChild(backdrop);

  const section = document.createElement('section');
  section.className = 'lib-sheet lib-form-sheet';
  section.setAttribute('role', 'dialog');
  section.setAttribute('aria-modal', 'true');
  section.setAttribute('aria-labelledby', 'beanFormSheetTitle');

  // #1374: the same grab handle and swipe-to-close as the detail sheet; the
  // form's dirty guard (requestCloseBeanForm) still asks before discarding.
  const grab = document.createElement('div');
  grab.className = 'lib-sheet-grab';
  grab.setAttribute('aria-hidden', 'true');
  section.appendChild(grab);

  const head = document.createElement('div');
  head.className = 'lib-sheet-bar';
  const close = document.createElement('button');
  close.type = 'button';
  close.className = 'lib-sheet-close';
  close.setAttribute('data-action', 'close-bean-form-sheet');
  close.setAttribute('aria-label', t('lib_sheet_close'));
  close.setAttribute('data-i18n-aria-label', 'lib_sheet_close');
  close.innerHTML = CLOSE_ICON_SVG;
  head.appendChild(close);
  const title = document.createElement('h2');
  title.id = 'beanFormSheetTitle';
  title.className = 'lib-sheet-bar-title';
  head.appendChild(title);
  const headActions = document.createElement('div');
  headActions.className = 'lib-sheet-bar-actions';
  // The bar has no Save (#2135): editing saves itself and shows its saved
  // state here (#1962, #2098); creating uses the form's own two saves,
  // "save without bag" and "save and add bag", so the bar repeats neither.
  _formSheetHeadActions = headActions;
  head.appendChild(headActions);
  section.appendChild(head);

  const body = document.createElement('div');
  body.className = 'lib-form-sheet-body';
  section.appendChild(body);

  host.appendChild(section);
  document.body.appendChild(host);

  // #1488: one sheet-level listener covers the grab pill, the head and the
  // form content (while it is scrolled to the top).
  attachSheetSwipe(section, backdrop, requestCloseBeanForm);
  attachSheetScrollState(section);

  _formSheetHost = host;
  _formSheetBody = body;
  _formSheetBackdrop = backdrop;
  _formSheetSection = section;
  _formSheetTitle = title;
  return host;
}

// One delegated listener: anything the user touches inside the form marks it
// dirty. Programmatic prefill (imports) fires no event and stays clean.
function _bindBeanFormDirty(): void {
  if (_beanFormDirtyBound) return;
  const form = typeof document !== 'undefined' ? document.getElementById('beanAddForm') : null;
  if (!form || typeof form.addEventListener !== 'function') return;
  _beanFormDirtyBound = true;
  const mark = (): void => { _beanFormDirty = true; };
  form.addEventListener('input', mark);
  form.addEventListener('change', (e): void => {
    mark();
    // #1977: the "best for use" hint follows the roast level's window.
    if ((e.target as HTMLElement | null)?.id === 'beanFormRoastLevel') _renderBeanBestHint();
  });
}

function _formSheetVisible(): boolean {
  return !!_formSheetHost && _formSheetHost.classList?.contains('open') === true;
}

// #2275: the Back button closes an open form sheet first.
export function beanFormOpen(): boolean {
  return _formSheetVisible();
}

function _onFormSheetKeydown(e: KeyboardEvent): void {
  // While the discard question is up, the dialog owns Esc and Tab (#2144).
  if (!_formSheetVisible() || _askingDiscard) return;
  if (e.key === 'Escape') {
    if (_overlayShieldsSheets()) return;
    const tag = document.activeElement?.tagName?.toLowerCase() || '';
    if (tag === 'input' || tag === 'textarea' || tag === 'select') return;
    e.preventDefault();
    requestCloseBeanForm();
    return;
  }
  if (e.key !== 'Tab') return;
  _trapTab(e, _formSheetHost);
}

function _wireFormSheetKeys(): void {
  if (_formSheetKeyHandler || typeof document === 'undefined' || typeof document.addEventListener !== 'function') return;
  _formSheetKeyHandler = _onFormSheetKeydown;
  document.addEventListener('keydown', _formSheetKeyHandler);
}

function _unwireFormSheetKeys(): void {
  const handler = _formSheetKeyHandler;
  _formSheetKeyHandler = null;
  if (!handler || typeof document === 'undefined' || typeof document.removeEventListener !== 'function') return;
  document.removeEventListener('keydown', handler);
}

// Moves the form into the sheet, shows it and wires the sheet keyboard.
function _showBeanFormSheet(): void {
  const host = _beanFormSheetHost();
  if (!host) return;
  _rememberFormHome();
  const isEdit = S.beanEditId != null;
  // #1620: data-i18n lets applyTranslations() retitle an open sheet on a language change.
  const titleKey = isEdit ? 'lib_form_sheet_edit' : 'lib_form_sheet_new';
  if (_formSheetTitle) {
    _formSheetTitle.setAttribute('data-i18n', titleKey);
    _formSheetTitle.textContent = t(titleKey);
  }
  // #1489: hide the form's own action row only when editing; creating keeps it
  // so both "save without / with a bag" choices stay reachable. Editing saves
  // itself and the bar shows the saved state (#2098).
  _formSheetSection?.classList?.toggle('is-editing', isEdit);
  const form = document.getElementById('beanAddForm');
  if (form) {
    const photo = document.getElementById('beanFormImageField');
    if (photo && typeof form.insertBefore === 'function' && form.firstChild !== photo) {
      form.insertBefore(photo, form.firstChild);
    }
    (_formSheetBody ?? host).appendChild(form);
    form.classList?.add('open');
  }
  host.classList?.add('open');
  document.body?.classList?.add('lib-sheet-open');
  startSheetEnter(_formSheetSection, _formSheetBackdrop);
  _formReturnBeanId = S.beanEditId;
  _wireFormSheetKeys();
  _moveAutosaveStatusToBar();
  _field('beanFormName').focus();
}

// bindFormAutosave puts the status into the form's action row, which the sheet
// hides while editing (#1489); the bar keeps it visible instead.
function _moveAutosaveStatusToBar(): void {
  const form = typeof document !== 'undefined' ? document.getElementById('beanAddForm') : null;
  // The DOM fakes in the unit tests have no querySelector at all, so check first.
  const status = (form as Partial<Element> | null)?.querySelector?.('.autosave-status') ?? null;
  const head = _formSheetHeadActions;
  if (!status || !head || status.parentNode === head) return;
  // Tests' minimal fake elements carry appendChild only.
  const slot = head as HTMLElement & { prepend?: (node: Node) => void };
  if (typeof slot.prepend === 'function') slot.prepend(status);
  else head.appendChild(status);
}

// Guards the hint against a slower answer for an earlier roast level.
let _bestHintToken = 0;

// #1977: show the roast level's suggestion under the optional "best for use"
// fields, so the user can see what leaving them empty will do. The suggestion
// follows the Settings card's per-level window (built-in until customised),
// resolved by the server (#2388); without an answer the plain hint stays.
function _renderBeanBestHint(): void {
  const hint = document.getElementById('beanFormBestHint');
  if (!hint) return;
  const token = ++_bestHintToken;
  const level = _field('beanFormRoastLevel').value as RoastLevel | '';
  if (!level) { hint.textContent = t('bean_best_hint'); return; }
  void libraryApi.getFreshness({ level }).then(judged => {
    if (token !== _bestHintToken) return;
    hint.textContent = judged
      ? t('bean_best_hint_level', t(`roast_level_${level.replace(/-/g, '_')}`), judged.windows.peakFrom, judged.windows.peakUntil)
      : t('bean_best_hint');
  });
}

export function openBeanForm(bean?: BeanRow | null): void {
  // Finish a still-sliding close before painting, so its timer cannot wipe the
  // sheet we are about to open.
  settleSheetOut();
  _bindBeanFormDirty();
  // #1349: the form opens in its own sheet. When the detail sheet is up, hand
  // over to the form without bouncing focus back to the shelf tile first.
  if (sheetBeanId() != null) { forgetSheetReturnFocus(); closeBeanSheet(); }
  S.beanEditId = bean ? bean.id : null;
  const importNotice = document.getElementById('beanFormImportNotice');
  if (importNotice) { importNotice.style.display = 'none'; importNotice.innerHTML = html``; }
  const dupWarning = document.getElementById('beanFormDuplicateWarning');
  if (dupWarning) { dupWarning.style.display = 'none'; dupWarning.innerHTML = html``; }
  const extraRecipes = document.getElementById('beanFormExtraRecipes');
  if (extraRecipes) { extraRecipes.style.display = 'none'; extraRecipes.innerHTML = html``; }
  _state()._urlImportExtraRecipes = null;
  // #1606: the form's roast date is the current bag's, not the bean-level
  // field — once the queue has advanced through doses the bean-level date is
  // the old bag's, and saving a pure name edit would write it back over the
  // new current bag's. Fall back to the bean-level date when the current bag
  // has none.
  const activeEditBag = bean ? classifyBeanBags(bean).current?.bg : null;
  _beanFormPrefilledRoastDate = toIsoDateInput(activeEditBag?.roastDate || bean?.roastDate);
  _field('beanFormName').value      = bean?.name      || '';
  _field('beanFormRoaster').value   = bean?.roaster   || '';
  _field('beanFormRoastDate').value = _beanFormPrefilledRoastDate;
  _field('beanFormNotes').value     = bean?.notes     || '';
  // Stock and batch number are bag-only now (see classifyBeanBags/
  // renderBagCard's own "Bestand anpassen"/bag-dialog fields) — neither
  // field exists on the bean form at all.
  _field('beanFormDecaf').checked   = !!bean?.decaf;
  populateOriginSelect();
  bindOriginInput();
  setFormOrigins(bean);
  populateSuggestionDatalists();
  _field('beanFormVariety').value   = bean?.variety || '';
  _field('beanFormSpecies').value   = bean?.species || '';
  _field('beanFormCategory').value  = bean?.category || 'normal';
  _field('beanFormProcess').value   = bean?.process || '';
  bindFlavorInput();
  setFormFlavors(bean?.flavors);
  _field('beanFormFlavorInput').value = '';
  _field('beanFormRoastType').value = bean?.roastType || '';
  _field('beanFormRoastLevel').value = bean?.roastLevel || '';
  _field('beanFormBestFrom').value  = bean?.bestFromDays != null ? String(bean.bestFromDays) : '';
  _field('beanFormBestUntil').value = bean?.bestUntilDays != null ? String(bean.bestUntilDays) : '';
  _renderBeanBestHint();
  _field('beanFormRegion').value    = bean?.region || '';
  _field('beanFormAltitude').value      = String(bean?.altitude_m ?? '');
  _field('beanFormImporter').value      = bean?.importer || '';
  _field('beanFormHarvest').value       = bean?.harvest || '';
  _field('beanFormPrice').value = String(activeEditBag?.price_eur ?? bean?.price_eur ?? '');
  _field('beanFormProducer').value      = bean?.producer || '';
  _field('beanFormCertification').value = bean?.certification || '';
  _field('beanFormBrewTemp').value  = String(bean?.brewTempC ?? '');
  _field('beanFormBrewRatio').value = bean?.brewRatio || '';
  _field('beanFormBrewTime').value  = String(bean?.brewTimeS ?? '');
  _field('beanFormBrewNotes').value = bean?.brewNotes || '';
  // #2277: marks from an earlier save do not carry over to this bean.
  for (const id of ['beanFormName', 'beanFormBestFrom', 'beanFormBestUntil', ...Object.values(BEAN_FIELD_ERRORS)]) {
    clearFieldInvalid(_field(id));
  }
  // #2307: rare fields stay folded, unless the edited bean already uses one.
  const more = document.getElementById('beanFormMore') as HTMLDetailsElement | null;
  if (more) more.open = S.beanEditId != null && _beanMoreDetailsFilled();
  // #1329 part 2: the photo picker is offered when creating too — the chosen
  // (cropped) blob is staged and uploaded right after the bean is saved.
  _el('beanFormImageField').style.display = '';
  const stagedHint = document.getElementById('beanFormImageStaged');
  if (stagedHint) stagedHint.style.display = 'none';
  void updateStickerButton();
  // `onclick`, not `addEventListener`, so reopening the form never stacks
  // handlers (same as the grinder form).
  const adjustBtn = document.getElementById('beanFormImageAdjustBtn');
  if (adjustBtn) adjustBtn.onclick = () => { void adjustBeanImage(); };
  // Editing saves itself (#1962), so it has no action-row button; creating
  // instead offers "Speichern ohne Packung" / "Speichern und Packung
  // hinzufügen" — there's no bag dialog to combine with once the bean exists.
  // Reads S.beanEditId (set above), not the raw `bean` param — the
  // "+ Bohne hinzufügen" trigger button is wired directly as a click
  // listener, so `bean` there is the MouseEvent, not undefined/null.
  const isEdit = S.beanEditId != null;
  const saveBtn       = document.getElementById('saveBeanBtn');
  const saveNoBagBtn  = document.getElementById('saveBeanNoBagBtn');
  const saveAddBagBtn = document.getElementById('saveBeanAddBagBtn');
  if (saveBtn)       saveBtn.style.display       = 'none';
  if (saveNoBagBtn)  saveNoBagBtn.style.display  = isEdit ? 'none' : '';
  if (saveAddBagBtn) saveAddBagBtn.style.display = isEdit ? 'none' : '';
  const form = document.getElementById('beanAddForm');
  if (form) {
    _resetAutosave ??= bindFormAutosave(form, {
      isEditing: () => !!S.beanEditId,
      save: async () => { const row = await _persistBean(); if (row) library.renderBeanList(); return row !== null; },
    });
    _resetAutosave();
  }
  _el('beanAddTrigger').style.display = 'none';
  _beanFormDirty = false;
  _showBeanFormSheet();
}

export function closeBeanForm(): void {
  S.beanEditId        = null;
  S._urlImportSource   = null;
  S._urlImportedAt     = null;
  _state()._urlImportImageUrl = null;
  S._urlImportSourceUrl = null;
  _state()._urlImportExtraRecipes = null;
  clearStagedBeanImage();
  const stagedHint = document.getElementById('beanFormImageStaged');
  if (stagedHint) stagedHint.style.display = 'none';
  const stickerBtn = document.getElementById('beanFormStickerBtn');
  if (stickerBtn) stickerBtn.style.display = 'none';
  const adjustBtn = document.getElementById('beanFormImageAdjustBtn');
  if (adjustBtn) adjustBtn.style.display = 'none';
  const extraEl = document.getElementById('beanFormExtraRecipes');
  if (extraEl) { extraEl.style.display = 'none'; extraEl.innerHTML = html``; }
  _restoreFormHome();
  _formSheetHost?.classList?.remove('open');
  _unwireFormSheetKeys();
  if (typeof document !== 'undefined') document.body?.classList?.remove('lib-sheet-open');
  _el('beanAddTrigger').style.display = '';
  _beanFormDirty = false;
  const returnId = _formReturnBeanId;
  _formReturnBeanId = null;
  if (returnId != null && _beanList().some(b => b.id === returnId)) {
    openBeanSheet(returnId);
    // The form's Save button is hidden again now; don't hand focus back to it
    // when this detail sheet is later closed.
    forgetSheetReturnFocus();
  }
}

// Slides the form sheet out from wherever it is, then runs the sync close.
function _animateFormSheetOut(done: () => void): void {
  const section = _formSheetSection;
  if (!section) { done(); return; }
  animateSheetOut(section, _formSheetBackdrop, done);
}

// Dirty-aware close (X, backdrop, Esc, swipe): an untouched form slides out at
// once; a form with unsaved edits stays open and asks in the shared confirm
// dialog (#2144). Returns false while it asks, so a swipe springs back.
export function requestCloseBeanForm(): boolean {
  if (_beanFormDirty) { void _askDiscardBeanForm(); return false; }
  _animateFormSheetOut(closeBeanForm);
  return true;
}

async function _askDiscardBeanForm(): Promise<void> {
  if (_askingDiscard) return;
  _askingDiscard = true;
  try {
    const discard = await confirmDialog(t('lib_form_discard_q'), { confirmLabel: t('lib_form_discard'), destructive: true });
    // Nothing to discard once the sheet has closed meanwhile.
    if (discard && _formSheetVisible()) discardBeanForm();
  } finally {
    _askingDiscard = false;
  }
}

// The discard question's "Discard": an explicit "throw my edits away".
export function discardBeanForm(): void {
  _beanFormDirty = false;
  _animateFormSheetOut(closeBeanForm);
}

export function editBean(id: number): void {
  const bean = _beanList().find(b => b.id === id);
  if (bean) openBeanForm(bean);
}

export async function saveBean(): Promise<void> { return saveBeanInternal(false); }
// Create-only entry points (see openBeanForm's mode-conditional buttons) —
// both save the bean identically, they only differ in what happens right
// after: opening the existing new-bag dialog, or not.
export async function saveBeanNoBag(): Promise<void> { return saveBeanInternal(false); }
export async function saveBeanAddBag(): Promise<void> { return saveBeanInternal(true); }

// #2277: Go refuses a bean value it would otherwise drop with a code; the form
// shows that answer at the field it names, never as a toast (autosave would
// repeat it). The range text reads the field's own min/max, which match the
// Go ranges.
const BEAN_FIELD_ERRORS: Record<string, string> = {
  altitude_range: 'beanFormAltitude',
  price_range: 'beanFormPrice',
  brew_temp_range: 'beanFormBrewTemp',
  brew_time_range: 'beanFormBrewTime',
  brew_ratio_format: 'beanFormBrewRatio',
  roast_date_invalid: 'beanFormRoastDate',
};

// Marks the field a rejected save names; false when the error names none.
function _markBeanFieldError(e: unknown): boolean {
  const id = e instanceof ApiError ? BEAN_FIELD_ERRORS[e.code] : undefined;
  if (!id) return false;
  const input = _field(id);
  const message = id === 'beanFormBrewRatio'
    ? t('bean_err_ratio')
    : id === 'beanFormRoastDate' ? t('date_err_future')
    : t('bean_err_range', input.getAttribute('min') ?? '', input.getAttribute('max') ?? '');
  markFieldInvalid(input, message);
  return true;
}

// #2307: the fields under "More details" (details#beanFormMore); an edit
// opens the fold when one of them holds a value. The category counts once it
// is not the default.
const BEAN_MORE_FIELDS = [
  'beanFormSpecies', 'beanFormVariety', 'beanFormProcess', 'beanFormRegion',
  'beanFormBestFrom', 'beanFormBestUntil', 'beanFormAltitude', 'beanFormImporter',
  'beanFormHarvest', 'beanFormPrice', 'beanFormProducer', 'beanFormCertification',
  'beanFormBrewTemp', 'beanFormBrewRatio', 'beanFormBrewTime', 'beanFormBrewNotes',
];

function _beanMoreDetailsFilled(): boolean {
  return _field('beanFormCategory').value !== 'normal'
    || BEAN_MORE_FIELDS.some(id => _field(id).value.trim() !== '');
}

// Enables/disables every Save control the bean form can be submitted with (the
// create/edit action-row buttons) so a double tap during an in-flight save is
// visibly a no-op (#1614 slice 4).
function _setBeanSaveButtonsDisabled(disabled: boolean): void {
  for (const id of ['saveBeanBtn', 'saveBeanNoBagBtn', 'saveBeanAddBagBtn']) {
    const btn = document.getElementById(id) as HTMLButtonElement | null;
    if (btn) btn.disabled = disabled;
  }
}

// Reads, validates and persists the form; leaves the form open and does not
// clear the edit id, so autosave can keep saving the same bean (#1962). The
// create-only follow-ups (photo, extra recipes, new-bag dialog) stay in
// saveBeanInternal, which is the button path.
async function _persistBean(reportIncomplete = false): Promise<Bean | null> {
  // A save while the previous request is still pending must not race it:
  // without this the second POST creates the bean a second time (#1614 slice
  // 4). An edit instead remembers that one more save is wanted and runs it
  // once the request in flight has settled (#2016).
  if (_beanSaveInFlight) {
    if (S.beanEditId != null) _beanSaveQueued = true;
    return null;
  }
  const name      = _field('beanFormName').value.trim();
  const roaster   = _field('beanFormRoaster').value.trim();
  const roastDate = _field('beanFormRoastDate').value.trim();
  const notes     = _field('beanFormNotes').value.trim();
  const decaf     = _field('beanFormDecaf').checked;
  const variety   = _field('beanFormVariety').value.trim();
  const species   = _field('beanFormSpecies').value;
  const category  = _field('beanFormCategory').value;
  const process   = _field('beanFormProcess').value.trim();
  const roastType = _field('beanFormRoastType').value;
  const roastLevel = _field('beanFormRoastLevel').value;
  // #1977: the per-bean override is optional, but both bounds must be present
  // and ascending — a lone or inverted bound would silently mis-age the badge.
  const bestFromRaw = _field('beanFormBestFrom').value.trim();
  const bestUntilRaw = _field('beanFormBestUntil').value.trim();
  const best = parseBestForUseDays(bestFromRaw, bestUntilRaw);
  if (!best.ok) {
    // A half-typed pair is not an error yet: autosave stays quiet while the
    // second bound is still empty, and the form stays dirty so closing still
    // asks before dropping it. The create button has no such second chance,
    // so it points at the empty field instead. A complete-but-invalid pair is
    // reported at the fields, not in a toast autosave would repeat (#1962
    // "Errors").
    if (!bestFromRaw || !bestUntilRaw) {
      if (!reportIncomplete) return null;
      markFieldInvalid(_field(bestFromRaw ? 'beanFormBestUntil' : 'beanFormBestFrom'));
      return null;
    }
    markFieldInvalid(_field('beanFormBestFrom'));
    markFieldInvalid(_field('beanFormBestUntil'));
    return null;
  }
  const bestFromDays = best.from;
  const bestUntilDays = best.until;
  const region    = _field('beanFormRegion').value.trim();
  const altitude_m    = _field('beanFormAltitude').value;
  const importer      = _field('beanFormImporter').value.trim();
  const harvest       = _field('beanFormHarvest').value.trim();
  const price_eur     = _field('beanFormPrice').value;
  const producer      = _field('beanFormProducer').value.trim();
  const certification = _field('beanFormCertification').value.trim();
  const brewTempC  = _field('beanFormBrewTemp').value;
  const brewRatio  = _field('beanFormBrewRatio').value.trim();
  const brewTimeS  = _field('beanFormBrewTime').value;
  const brewNotes  = _field('beanFormBrewNotes').value.trim();
  commitFlavorInput(); // take a still-typed flavor along
  if (!name) { markFieldInvalid(_field('beanFormName')); return null; }
  const payload: Record<string, unknown> = {
    name, roaster, roastDate, notes, decaf, origins: formOrigins(), variety, species, category, process, flavors: formFlavors(), roastType, roastLevel,
    bestFromDays, bestUntilDays, region,
    altitude_m, importer, harvest, price_eur, producer, certification,
    brewTempC, brewRatio, brewTimeS, brewNotes,
  };
  // #1606: on an edit, send roastDate only when the user actually changed it.
  // The prefill is the current bag's date, so re-sending the unchanged field
  // would overwrite the current bag's roast date with the (possibly stale)
  // bean-level one once the queue has advanced past it. Creating a bean still
  // sends it.
  const editId = S.beanEditId;
  if (editId != null && roastDate === _beanFormPrefilledRoastDate) {
    delete payload.roastDate;
  }
  if (!editId && S._urlImportSource) {
    payload.source     = S._urlImportSource;
    payload.importedAt = S._urlImportedAt;
    // A photo the user staged for this create wins over the import's image URL.
    if (_state()._urlImportImageUrl && !stagedBeanImage()) payload.imageUrl = _state()._urlImportImageUrl;
    if (S._urlImportSourceUrl) payload.sourceUrl = S._urlImportSourceUrl;
  }
  _beanSaveInFlight = true;
  _setBeanSaveButtonsDisabled(true);
  try {
    let saved: Bean;
    try {
      saved = await libraryApi.saveBean(editId, payload);
    } catch (e) {
      if (!_markBeanFieldError(e)) window.showToast?.(t('error_generic', (e as Error).message));
      return null;
    }
    if (editId) {
      const idx = _beanList().findIndex(b => b.id === editId);
      if (idx !== -1) _beanList()[idx] = saved;
    } else {
      _beanList().push(saved);
    }
    // Also persist price_eur to the current bag so per-bag price stays in sync
    // — but only when it actually differs, so saving any other field leaves the
    // bag untouched (#2018).
    if (editId && price_eur) {
      const activeBagForSave = classifyBeanBags(saved).current?.bg || null;
      const nextPrice = parseFloat(price_eur) || null;
      // The server may send a price as a string; a missing one counts as null.
      const bagPrice = parseFloat(String(activeBagForSave?.price_eur ?? '')) || null;
      if (activeBagForSave && nextPrice !== bagPrice) {
        // A failed bag update leaves the price on the bean but not on the bag.
        // Keep the form unsaved so the next save retries it (#2022); the bean
        // row already stored above stays in the list.
        let savedWithBag: Bean | null = null;
        try {
          savedWithBag = await libraryApi.updateBeanBag(editId, activeBagForSave.id as number, {
            roastDate: activeBagForSave.roastDate || '', stock_g: activeBagForSave.stock_g ?? null,
            batchNumber: activeBagForSave.batchNumber || '', price_eur: nextPrice,
          });
        } catch {
          savedWithBag = null;
        }
        if (!savedWithBag) {
          showToast(t('gm_toast_save_error'));
          _beanFormDirty = true;
          return null;
        }
        const idx2 = _beanList().findIndex(b => b.id === editId);
        if (idx2 !== -1) _beanList()[idx2] = savedWithBag;
        saved = savedWithBag;
      }
    }
    // Everything the user typed is on the server, so a close must not ask
    // about discarding it any more (#1962).
    _beanFormDirty = false;
    return saved;
  } finally {
    _beanSaveInFlight = false;
    _setBeanSaveButtonsDisabled(false);
    if (_beanSaveQueued) {
      _beanSaveQueued = false;
      if (S.beanEditId != null) void _persistBean().then(row => { if (row) library.renderBeanList(); });
    }
  }
}

async function saveBeanInternal(openBagDialogAfter: boolean): Promise<void> {
  const wasCreate = !S.beanEditId;
  const roastDate = _field('beanFormRoastDate').value.trim();
  // #451: capture which opt-in Brew Guide recipe candidates are still
  // checked before closeBeanForm() clears both the DOM and this state.
  const extraRecipesToImport = (_state()._urlImportExtraRecipes || []).filter((_, i) =>
    document.querySelector<HTMLInputElement>(`[data-extra-recipe-idx="${i}"]`)?.checked);
  const saved = await _persistBean(true);
  if (!saved) return;
  // #1329 part 2: upload a photo staged while creating, now that the bean has
  // an id. A failed upload must not lose the bean — it stays in the list and
  // the user gets the same generic error an edit-mode upload shows.
  const staged = stagedBeanImage();
  if (wasCreate && staged) {
    clearStagedBeanImage();
    const r = await saveNewPhoto(libraryApi.libraryImageUrl('bean', saved.id), staged);
    const withImage = await savedPhotoRow<BeanListRow>(r);
    if (withImage) {
      const imgIdx = _beanList().findIndex(b => b.id === saved.id);
      if (imgIdx !== -1) _beanList()[imgIdx] = withImage;
      invalidateBeanImage(saved.id);
    }
  }
  for (const recipe of extraRecipesToImport) {
    const importedRecipe = await libraryApi.saveRecipe(null, { ...recipe, brewMethod: 'espresso', beanName: saved.name });
    if (importedRecipe) {
      const lib = _state().coffeeLibrary;
      if (!lib.recipes) lib.recipes = [];
      lib.recipes.push(importedRecipe);
    }
  }
  library.updateLibraryDatalist();
  closeBeanForm();
  library.renderBeanList();
  if (wasCreate) _dropNewShelfTile(saved.id);
  if (extraRecipesToImport.length) renderRecipeList();
  // #1398: the new bean's inline #newBagForm<id> only exists inside its
  // detail sheet (renderBeanCard), so with a plain
  // openNewBagForm the element was missing and the call threw. Open the
  // fresh sheet first and reveal the form once its content has painted.
  // #1933: the form's roast date carries over into the bag form, which then
  // only needs the weight and the batch number.
  if (wasCreate && openBagDialogAfter) openBeanSheet(saved.id, () => openNewBagForm(saved.id, roastDate));
}

export async function deleteBean(id: number): Promise<void> {
  if (!await confirmDialog(t('lib_confirm_delete_bean'), { confirmLabel: t('lib_btn_delete'), destructive: true })) return;
  const r = await libraryApi.deleteBeanPermanently(id);
  if (!r.ok) { showToast(t('error_generic', r.status)); return; }
  S.coffeeLibrary.beans = S.coffeeLibrary.beans.filter(b => b.id !== id);
  library.updateLibraryDatalist();
  library.renderBeanList();
}
