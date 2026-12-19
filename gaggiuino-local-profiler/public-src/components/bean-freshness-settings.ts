// Settings → "Bean freshness" card (#1835, part B; per-roast-level scopes
// #1977): the days that separate the freshness bands and the grams below which
// a bag counts as running low. The global set lives under `bean_freshness`, each
// roast level's override under `bean_freshness_<level>` — the same keys the Go
// freshness rule (library freshness.go, #2388) and the Go low-stock check read.
// The windows the app applies and the built-in sets come from GET
// /api/library/freshness; a window set is saved and checked by PUT
// /api/library/freshness (#2417), which names the first broken day so the card
// marks that field, and the reset removes it again through DELETE
// /api/library/freshness (#2427). Only the low-stock grams are still saved as
// a ui pref here.
import { setUiPref, getUiPref } from '../ui-prefs.js';
import { t, tHtml } from '../i18n.js';
import { getFreshness, resetFreshness, saveFreshness } from '../api/library.js';
import type { FreshnessJudgement } from '../api/library.js';
import { ApiError } from '../api/fetch.js';
import { clearFieldInvalid, markFieldInvalid } from './field-error.js';
import { ROAST_LEVELS, html } from '../utils.js';
import type { RoastLevel } from '../utils.js';
import { CHECK_ICON_SVG } from '../icons.js';
import { requestCloseDetailSheet } from './detail-sheet.js';

/** Mirror of the Go backend's library.DefaultLowStockThresholdG. */
export const DEFAULT_LOW_STOCK_G = 100;

const MAX_GRAMS = 5000;

export type FreshnessScope = '' | RoastLevel;

export interface BeanFreshnessInputs {
  degasUntil: number;
  peakFrom: number;
  peakUntil: number;
  fadingUntil: number;
  lowStockG: number;
}

export type BeanFreshnessForm = Record<keyof BeanFreshnessInputs, string>;

/** A usable low-stock threshold, mirroring the Go side's 1..5000 whole grams. */
function _validGrams(v: unknown): v is number {
  return typeof v === 'number' && Number.isInteger(v) && v >= 1 && v <= MAX_GRAMS;
}

/** The saved low-stock threshold, else the default. */
function _currentLowStockG(): number {
  const grams = getUiPref<unknown>('bean_low_stock_g');
  return _validGrams(grams) ? grams : DEFAULT_LOW_STOCK_G;
}

export interface LoadedBeanFreshness {
  /** The set the server applies for the scope (defaults when unusable). */
  current: BeanFreshnessInputs;
  /** The scope's built-in set with the default threshold. */
  defaults: BeanFreshnessInputs;
}

/** Reads a scope's applied and built-in windows from the server; null without an answer. */
export async function loadBeanFreshness(scope: FreshnessScope = ''): Promise<LoadedBeanFreshness | null> {
  const judged = await getFreshness({ level: scope || null });
  if (!judged) return null;
  return {
    current: { ...judged.windows, lowStockG: _currentLowStockG() },
    defaults: { ...judged.defaults, lowStockG: DEFAULT_LOW_STOCK_G },
  };
}

function _wholeNumber(raw: string): number | null {
  if (!/^\d+$/.test(raw)) return null;
  const n = Number(raw);
  return Number.isSafeInteger(n) ? n : null;
}

function _inputValue(id: string): string {
  return (document.getElementById(id) as HTMLInputElement | null)?.value.trim() ?? '';
}

/** Which window set the card is editing; anything unknown means the global set. */
function _selectedScope(): FreshnessScope {
  const el = document.getElementById('bfLevel') as HTMLSelectElement | null;
  const value = el?.value ?? '';
  return (ROAST_LEVELS as readonly string[]).includes(value) ? value as RoastLevel : '';
}

function _readForm(): BeanFreshnessForm {
  return {
    degasUntil: _inputValue('bfDegasUntil'),
    peakFrom: _inputValue('bfPeakFrom'),
    peakUntil: _inputValue('bfPeakUntil'),
    fadingUntil: _inputValue('bfFadingUntil'),
    lowStockG: _inputValue('bfLowStock'),
  };
}

function _fillForm(values: BeanFreshnessInputs): void {
  const set = (id: string, value: number): void => {
    const el = document.getElementById(id) as HTMLInputElement | null;
    if (el) el.value = String(value);
  };
  set('bfDegasUntil', values.degasUntil);
  set('bfPeakFrom', values.peakFrom);
  set('bfPeakUntil', values.peakUntil);
  set('bfFadingUntil', values.fadingUntil);
  set('bfLowStock', values.lowStockG);
}

// The low-stock grams are one global threshold, not part of a level's window
// set (#1977): a level scope edits only the four days, so the grams row is
// hidden there instead of pretending to belong to the scope. Saving or
// resetting a level must never rewrite the user's global grams.
function _syncLowStockRow(scope: FreshnessScope): void {
  const row = document.getElementById('bfLowStockRow');
  if (row) row.style.display = scope ? 'none' : '';
}

const FIELD_IDS = ['bfDegasUntil', 'bfPeakFrom', 'bfPeakUntil', 'bfFadingUntil', 'bfLowStock'] as const;

// The day fields by the field part of the server's codes (#2417).
const DAY_FIELD_IDS: Record<string, string> = {
  degas_until: 'bfDegasUntil',
  peak_from: 'bfPeakFrom',
  peak_until: 'bfPeakUntil',
  fading_until: 'bfFadingUntil',
};

// Shows one message under the card and marks the field it is about; null
// clears the message and every mark.
function _showError(messageKey: string | null, fieldId: string | null): void {
  for (const id of FIELD_IDS) clearFieldInvalid(document.getElementById(id));
  const el = document.getElementById('bfError');
  if (el) {
    el.textContent = messageKey ? t(messageKey) : '';
    el.style.display = messageKey ? '' : 'none';
  }
  if (fieldId) markFieldInvalid(document.getElementById(fieldId));
}

// The message and field for a refused save: the server's code is
// `<field>_range` or `<field>_order`; anything else (no answer, a server
// error) did not save.
function _saveError(err: unknown): { key: string; fieldId: string | null } {
  const code = err instanceof ApiError ? err.code : '';
  const match = /^([a-z_]+)_(range|order)$/.exec(code);
  const fieldId = match ? DAY_FIELD_IDS[match[1] ?? ''] : undefined;
  if (!match || !fieldId) return { key: 'autosave_failed', fieldId: null };
  return { key: match[2] === 'order' ? 'bf_err_order' : 'bf_err_days', fieldId };
}

// #2448: the instant hint before a save. Go stays the binding check (#2417)
// with the same rules: whole days 1-365, strictly ascending. Returns the first
// broken field, or null when the server may be asked.
export function freshnessFormError(form: BeanFreshnessForm): { key: string; fieldId: string } | null {
  const days: Array<[string, string]> = [
    [form.degasUntil, 'bfDegasUntil'], [form.peakFrom, 'bfPeakFrom'],
    [form.peakUntil, 'bfPeakUntil'], [form.fadingUntil, 'bfFadingUntil'],
  ];
  let prev = 0;
  for (const [raw, fieldId] of days) {
    const n = _wholeNumber(raw);
    if (n === null || n < 1 || n > 365) return { key: 'bf_err_days', fieldId };
    if (n <= prev) return { key: 'bf_err_order', fieldId };
    prev = n;
  }
  return null;
}

// #2455: a save or reset from the settings dialog closes it, which refills the
// card and the row summary from the stored set (the dialog's onClose) and so
// confirms the change. Outside a dialog the card stays as it is.
function _closeDialog(): void {
  if (document.getElementById('beanFreshnessCard')?.closest?.('.lib-sheet')) requestCloseDetailSheet();
}

// Guards the card against a slower answer for an earlier scope.
let _fillToken = 0;

/** Fills the fields with the set the server applies for the selected scope. */
async function _fillFromServer(): Promise<void> {
  const scope = _selectedScope();
  const token = ++_fillToken;
  _syncLowStockRow(scope);
  _showError(null, null);
  const loaded = await loadBeanFreshness(scope);
  if (token !== _fillToken || !loaded) return;
  _fillForm(loaded.current);
}

/**
 * Fills the card from the current applied set; no-op when the card is absent.
 * Resolves once the fields hold the server's answer, so a caller that reads
 * them right after (the settings row, on dialog close) sees the stored values.
 */
export function renderBeanFreshnessSettings(): Promise<void> {
  if (!document.getElementById('beanFreshnessCard')) return Promise.resolve();
  return _fillFromServer();
}

/** Refills the day fields after the scope picker changed (global ↔ a level). */
export function refreshBeanFreshnessScope(): void {
  if (!document.getElementById('beanFreshnessCard')) return;
  void _fillFromServer();
}

export function saveBeanFreshnessSettings(): void {
  void _save();
}

async function _save(): Promise<void> {
  const scope = _selectedScope();
  const form = _readForm();
  // The global low-stock grams stay a ui pref checked here; a level scope
  // never touches them (#1977).
  const grams = _wholeNumber(form.lowStockG);
  if (!scope && !_validGrams(grams)) {
    _showError('bf_err_grams', 'bfLowStock');
    return;
  }
  const invalid = freshnessFormError(form);
  if (invalid) {
    _showError(invalid.key, invalid.fieldId);
    return;
  }
  const token = ++_fillToken;
  let judged: FreshnessJudgement;
  try {
    // A field that is not a whole number goes as null; the server names it.
    judged = await saveFreshness({
      level: scope || null,
      degasUntil: _wholeNumber(form.degasUntil),
      peakFrom: _wholeNumber(form.peakFrom),
      peakUntil: _wholeNumber(form.peakUntil),
      fadingUntil: _wholeNumber(form.fadingUntil),
    });
  } catch (err) {
    const { key, fieldId } = _saveError(err);
    _showError(key, fieldId);
    return;
  }
  _showError(null, null);
  if (!scope && _validGrams(grams)) setUiPref('bean_low_stock_g', grams);
  if (token === _fillToken) _fillForm({ ...judged.windows, lowStockG: _currentLowStockG() });
  // #2388: the server applies the windows, so the bean cards recolour once the
  // library is reloaded; the shot badge and the annotation tracker ask the
  // server on their next render.
  void window.loadLibrary?.();
  const btn = document.getElementById('bfSaveBtn');
  if (btn) {
    btn.innerHTML = html`${CHECK_ICON_SVG} ${tHtml('bf_saved')}`;
    setTimeout(() => { btn.textContent = t('bf_save'); }, 2000);
  }
  _closeDialog();
}

/** Removes the stored windows for the selected scope so the built-in set applies again. */
export function resetBeanFreshnessSettings(): void {
  void _resetToDefaults();
}

async function _resetToDefaults(): Promise<void> {
  const scope = _selectedScope();
  const token = ++_fillToken;
  let judged: FreshnessJudgement;
  try {
    judged = await resetFreshness(scope || null);
  } catch (err) {
    const { key, fieldId } = _saveError(err);
    _showError(key, fieldId);
    return;
  }
  _showError(null, null);
  // #2427: a reset removes the stored set instead of saving the built-in
  // numbers; the global reset also drops the user's low-stock grams. A
  // level reset never touches the grams.
  if (!scope) setUiPref('bean_low_stock_g', null);
  if (token === _fillToken) _fillForm({ ...judged.windows, lowStockG: _currentLowStockG() });
  void window.loadLibrary?.();
  _closeDialog();
}
