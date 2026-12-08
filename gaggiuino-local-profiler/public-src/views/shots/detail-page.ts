// The shot detail in the Home Assistant page pattern (#2152): the parts of
// the page that open a sheet or are built from data -- the notes sheet, the
// share menu, the compare sheet, the Process group, the verdict's comparison
// line and the similar-shots title. The static parts of the page are markup;
// updateView() fills them and calls the builders here.
import { S } from '../../state/index.js';
import { t, tHtml } from '../../i18n.js';
import { esc, fmt, formatDate, html, joinHtml, relativeTime, scoreClass } from '../../utils.js';
import type { Html } from '../../utils.js';
import { localeFor } from '../../constants.js';
import { LIGHTNING_ICON_SVG } from '../../icons.js';
import { openDetailSheet, closeDetailSheet } from '../../components/detail-sheet.js';
import { toggleCompare } from '../../components/sidebar.js';
import { beanLabel } from '../../shared/bean-mix.js';
import { annotationBusy, flushAutoSave } from './annotation.js';
import { shareCard } from './export.js';
import { calcShotScore } from './utils.js';
import { _shots } from './shared.js';
import type { ShotRow } from './shared.js';
import type { ShotMetrics } from '../../api/types.js';

// Two arrows: compare with another shot.
const ICON_COMPARE = html`<svg class="rail-icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M7 7h11l-3-3M17 17H6l3 3"/></svg>`;
// A cross: end the running comparison.
const ICON_COMPARE_END = html`<svg class="rail-icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18"/></svg>`;

// How many of the newest shots the compare picker offers.
export const COMPARE_PICK_LIMIT = 30;

// ── Verdict ──────────────────────────────────────────────────────────────

// The verdict's sub line next to the score delta: which earlier shot the
// delta is measured against. Empty when there is none.
export function verdictComparisonText(found: { shot: { id?: number; nativeId?: number | null }; sameBean: boolean } | null): string {
  if (!found) return '';
  const n = found.shot.nativeId ?? found.shot.id;
  return t(found.sameBean ? 'shot_verdict_vs_bean' : 'shot_verdict_vs_profile', n);
}

// What the share card takes from the page (#2166): the score change against
// the compared shot and the line naming it. The sentence comes from the
// server's grind advice (#2311).
export interface CardVerdict {
  delta: number | null;
  vs: string;
}

let _cardVerdict: { shotId: number; verdict: CardVerdict } | null = null;

export function rememberShotVerdict(shotId: number, verdict: CardVerdict | null): void {
  _cardVerdict = verdict ? { shotId, verdict } : null;
}

export function cardVerdictFor(shotId: number | null): CardVerdict | null {
  return _cardVerdict && _cardVerdict.shotId === shotId ? _cardVerdict.verdict : null;
}

// ── Process ──────────────────────────────────────────────────────────────

// One row of the Process group: the label, the measured value against its
// target, the signed change against the compared shot (null: none) and, on
// the pressure row, the channeling warning.
export interface ProcessRow {
  titleKey: string;
  value: string;
  // #2298: the profile's target for this value and its unit. The row shows
  // "value / target" only when the profile sets one (see processTarget).
  target?: number | null;
  unit?: string;
  delta: string | null;
  deltaTitle: string;
  channeling?: boolean;
}

// #2298: a target that is missing or would print as 0.0 means the profile
// sets none (a pressure profile has no flow target), so the row leaves it out.
export function processTarget(target: number | null | undefined): number | null {
  return target != null && Number.isFinite(target) && target >= 0.05 ? target : null;
}

// #2298: the title names every value the row shows: with a target the
// shot view's measured-only title is swapped for the one naming the target.
const PROCESS_TARGET_TITLE: Readonly<Partial<Record<string, string>>> = {
  process_pressure: 'process_pressure_target',
  process_flow: 'process_flow_target',
  process_temp: 'process_temp_target',
};

// The change is neutral (no quality judgment), so the badge has no colour.
export function processGroupHtml(rows: readonly ProcessRow[]): Html {
  return html`<h2 class="section-title">${tHtml('shot_section_process')}</h2>
    <div class="settings-group">${joinHtml(rows.map(r => {
      const target = processTarget(r.target);
      const value = target !== null ? `${r.value} / ${fmt(target, r.unit ?? '')}` : r.value;
      const titleKey = target !== null ? PROCESS_TARGET_TITLE[r.titleKey] ?? r.titleKey : r.titleKey;
      return html`<div class="settings-row settings-row-static">
      <span class="settings-row-text"><span class="settings-row-title">${tHtml(titleKey)}</span></span>
      <span class="settings-row-value">${esc(value)}</span>${r.delta !== null ? html`<span class="badge shot-delta" title="${esc(r.deltaTitle)}">${esc(r.delta)}</span>` : html``}${r.channeling ? html`<span class="badge badge--err">${LIGHTNING_ICON_SVG} Channeling</span>` : html``}
    </div>`;
    }))}</div>`;
}

// ── Similar shots ────────────────────────────────────────────────────────

export function similarShotsTitle(count: number): string {
  return t('shot_similar_title', count);
}

// ── Compare ──────────────────────────────────────────────────────────────

// #2289: when the shot was pulled, for the shot page header: relative under
// a day ("3 hours ago"), else the date with the time.
const SHOT_WHEN_RELATIVE_MS = 24 * 60 * 60 * 1000;
export function shotWhenText(timestampS: number, nowMs: number, locale: string): string {
  const ms = timestampS * 1000;
  const age = nowMs - ms;
  return age >= 0 && age < SHOT_WHEN_RELATIVE_MS
    ? relativeTime(ms, nowMs, locale)
    : formatDate(ms, locale, 'short', true);
}

// #2278: a picker row's date, or "Date unknown" for a shot the server marks
// dateUnknown (machine clock not set) instead of a 1970 date.
export function shotDateText(shot: ShotRow, locale: string): string {
  return shot.dateUnknown === true ? t('shot_date_unknown') : formatDate(shot.timestamp * 1000, locale, 'short', true);
}

// The picker's rows: the newest shots other than the open one, newest first.
export function comparePickerHtml(shots: readonly ShotRow[], primaryId: number | null): Html {
  const rows = shots
    .filter(s => s.id !== primaryId)
    .sort((a, b) => b.timestamp - a.timestamp)
    .slice(0, COMPARE_PICK_LIMIT);
  if (!rows.length) return html`<p class="settings-card-desc">${tHtml('shot_compare_none')}</p>`;
  const locale = localeFor(S.currentLang);
  return html`<div class="settings-group">${joinHtml(rows.map(s => {
    const name = s.profile?.name || s.profileName || t('profile_unknown');
    const sub = [shotDateText(s, locale), beanLabel(s.annotation)].filter(Boolean).join(' · ');
    const score = calcShotScore(s);
    return html`<button type="button" class="settings-row" data-action="pick-compare-shot" data-id="${esc(s.id)}">
      <span class="settings-row-text"><span class="settings-row-title">${esc(name)} · Shot ${esc(s.nativeId ?? s.id)}</span><span class="settings-row-sub">${esc(sub)}</span></span>
      ${score !== null ? html`<span class="settings-row-value ${esc(scoreClass(score))}">${esc(score)}</span>` : html``}
    </button>`;
  }))}</div>`;
}

// #2278: the header shows "Date unknown" instead of a date for a shot the
// server marks dateUnknown (machine clock not set); the caller passes false
// in compare mode.
export function syncShotDateBadge(dateUnknown: boolean): void {
  const el = document.getElementById('shotDateUnknownBadge');
  if (el) el.style.display = dateUnknown ? '' : 'none';
}

// The bar's compare button: opens the picker, or ends a running comparison.
export function onShotCompareClick(anchor: HTMLElement | null): void {
  if (S.compareShotId != null) {
    toggleCompare(S.compareShotId);
    return;
  }
  openDetailSheet({
    title: t('shot_compare_pick'),
    body: comparePickerHtml(_shots(), S.primaryShotId),
    anchor,
  });
}

// A picker row: compare the open shot with that one.
export function pickCompareShot(id: number): void {
  closeDetailSheet();
  toggleCompare(id);
}

// updateView() keeps the button's icon and name in step with the comparison.
export function syncShotCompareButton(comparing: boolean): void {
  const btn = document.getElementById('shotCompareBtn');
  if (!btn) return;
  const label = t(comparing ? 'shot_compare_end' : 'shot_compare_pick');
  btn.setAttribute('aria-label', label);
  btn.title = label;
  btn.innerHTML = comparing ? ICON_COMPARE_END : ICON_COMPARE;
}

// ── Share ────────────────────────────────────────────────────────────────

// A share menu entry (#2165): share the card in that format. The shared
// menu component has already closed the menu.
export function chooseShareFormat(format: string): void {
  void shareCard(format, cardVerdictFor(S.primaryShotId));
}

// ── Notes ────────────────────────────────────────────────────────────────

// Runs fn once no annotation save waits or runs, checking every 100 ms for
// at most five seconds.
function _whenSaved(fn: () => void, tries = 50): void {
  if (!annotationBusy() || tries <= 0) { fn(); return; }
  setTimeout(() => _whenSaved(fn, tries - 1), 100);
}

// #2312: the class each served EY rating gets (the shared score colours).
const EY_BAND_CLASS = { great: 'score-great', ok: 'score-ok', bad: 'score-bad' } as const;

export interface RecipeFigures {
  doseYield: string | null;
  addDose: boolean;
  ratio: string | null;
  ey: { text: string; cls: string } | null;
}

// The Recipe zone's dose -> yield, ratio and EY texts from the served
// metrics (#2312). #2273: a shot with a yield but no dose still shows the
// yield ("- → 36.0 g") and offers to add the dose; ratio and EY wait for a
// dose. No yield, no figures.
export function recipeFigures(m: ShotMetrics | null | undefined): RecipeFigures {
  if (m?.yieldG == null) return { doseYield: null, addDose: false, ratio: null, ey: null };
  return {
    doseYield: `${fmt(m.doseG, ' g')} → ${fmt(m.yieldG, ' g')}`,
    addDose: m.doseG == null,
    ratio: m.ratio != null ? `1:${m.ratio.toFixed(1)}` : null,
    ey: m.eyPct != null && m.eyBand != null ? { text: `EY ${m.eyPct.toFixed(1)} %`, cls: EY_BAND_CLASS[m.eyBand] } : null,
  };
}

// #2164: the Coffee rows open the notes sheet at their own field. Each entry
// lists the control ids to try in order; the first one that is shown gets the
// focus (the grinder falls back to its free-text input when the library has
// no grinders). Focusing writes nothing: the autosave only runs on a change.
const NOTES_FIELDS: Record<string, readonly string[]> = {
  bean: ['annCoffee'],
  grinder: ['annGrinder', 'annGrinderOther'],
  dose: ['annDose'],
};

function _focusNotesField(field: string): void {
  for (const id of NOTES_FIELDS[field] ?? []) {
    const el = document.getElementById(id);
    if (!el || el.hidden || el.style.display === 'none') continue;
    el.focus({ preventScroll: true });
    (el.closest('.annotation-field') ?? el).scrollIntoView({ block: 'center' });
    return;
  }
}

// #2305: what an empty Coffee row says instead of a dash: a call to add a
// bean or a grinder. The row stays the tap target into the notes sheet.
const COFFEE_ROW_EMPTY_KEY = { beanVal: 'shot_add_bean', grinderVal: 'shot_add_grinder' } as const;

// #2164: what a Coffee row (bean, grinder) shows. A shot that names nothing
// yet shows what the notes sheet prefills from the shot logging defaults
// (#654, #1954), marked as a default, instead of a dash, so the row and the
// sheet never disagree; and a row with neither shows `emptyText` (#2305).
export function coffeeRowText(label: string | null, prefill: string, emptyText: string): { text: string; prefilled: boolean } {
  if (label) return { text: label, prefilled: false };
  if (prefill) return { text: prefill, prefilled: true };
  return { text: emptyText, prefilled: false };
}

// Writes one Coffee row: its title (muted while it shows a default or the
// call to add one, #2305) and its "Default" hint. Nothing is saved by
// showing a default.
export function showCoffeeRow(valueId: keyof typeof COFFEE_ROW_EMPTY_KEY, hintId: string, label: string | null, prefill: string): void {
  const row = coffeeRowText(label, prefill, t(COFFEE_ROW_EMPTY_KEY[valueId]));
  const value = document.getElementById(valueId);
  if (value) {
    value.textContent = row.text;
    value.className = label ? 'settings-row-title' : 'settings-row-title settings-row-title--muted';
  }
  const hint = document.getElementById(hintId);
  if (hint) hint.hidden = !row.prefilled;
}

// "All notes" and the Coffee rows: every note field except the stars and the
// taste tag, in the shared detail sheet (a centred dialog on desktop, a
// bottom sheet on phones). The fields are the static form in #shotNotesPanel,
// moved in while the sheet is open, so their autosave keeps working
// unchanged. Closing saves a pending edit at once and, once the save has
// landed, redraws the page when the shot's saved notes changed, so the
// Coffee rows and the figures show them.
// #2164: a Coffee row passes its field, the sheet then opens at that field.
export function openShotNotes(field?: string): void {
  const panel = document.getElementById('shotNotesPanel');
  const id = S.primaryShotId;
  if (!panel || id == null) return;
  const saved = (): string => JSON.stringify(_shots().find(s => s.id === id)?.annotation ?? null);
  const before = saved();
  openDetailSheet({
    title: t('shot_notes_all'),
    body: html``,
    content: panel,
    dialog: true,
    onClose: () => {
      flushAutoSave();
      _whenSaved(() => {
        if (S.primaryShotId === id && !annotationBusy() && saved() !== before) window.updateView?.();
      });
    },
  });
  if (field) _focusNotesField(field);
}
