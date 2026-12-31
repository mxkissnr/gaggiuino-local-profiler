// The shot detail in the Home Assistant page pattern (#2152): the parts of
// the page that open a sheet or are built from data -- the notes sheet, the
// share menu, the compare sheet, the Process group, the verdict's comparison
// line and the similar-shots title. The static parts of the page are markup;
// updateView() fills them and calls the builders here.
import { S } from '../../state/index.js';
import { t, tHtml } from '../../i18n.js';
import { esc, fmt, formatDate, formatDelta, formatShownDelta, formatTimeLabel, freshnessBadgeClass, freshnessSourceLabelKey, freshnessTextKey, html, joinHtml, scoreClass, formatDecimal } from '../../utils.js';
import type { Html } from '../../utils.js';
import { localeFor } from '../../constants.js';
import { LIGHTNING_ICON_SVG } from '../../icons.js';
import { openDetailSheet, closeDetailSheet } from '../../components/detail-sheet.js';
import { toggleCompare } from '../../components/sidebar.js';
import { beanLabel } from '../../shared/bean-mix.js';
import { annotationBusy, flushAutoSave } from './annotation.js';
import { shareCard } from './export.js';
import { buildGrinderGrindLabel, calcShotScore } from './utils.js';
import { getFreshness } from '../../api/library.js';
import { TASTE_TAG_LABELS, tasteTagOf } from './grind.js';
import type { TasteTag } from './grind.js';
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
// delta is measured against (served by the advice route, #2327). Empty when
// there is none.
export function verdictComparisonText(compare: { shotNumber: number; sameBean: boolean } | null): string {
  if (!compare) return '';
  return t(compare.sameBean ? 'shot_verdict_vs_bean' : 'shot_verdict_vs_profile', compare.shotNumber);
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

// #2276: the temperature value -- the average and, while the shot held it
// within 5 °C, its spread. The Process group and the A/B comparison share it.
export function tempText(m: ShotMetrics | null | undefined): string {
  const sd = m?.sdTempC ?? null;
  return `${fmt(m?.avgTempC, ' °C')}${sd != null && sd < 5 ? ` ±${formatDecimal(sd, 1)}` : ''}`;
}

// #2511: the brew's energy and, with a price, its cost. A shot costs a
// fraction of a cent, so the cost keeps two significant digits.
export function energyText(m: ShotMetrics | null | undefined): string {
  if (m?.energyWh == null) return NONE;
  const wh = fmt(m.energyWh, ' Wh');
  if (m.energyCostEur == null) return wh;
  const cost = new Intl.NumberFormat(localeFor(S.currentLang), { style: 'currency', currency: 'EUR', maximumSignificantDigits: 2 });
  return `${wh} · ${cost.format(m.energyCostEur)}`;
}

// The score colour of a score change (#402): up great, down bad, none ok.
export function scoreDeltaTone(delta: number): 'score-great' | 'score-bad' | 'score-ok' {
  return delta > 0 ? 'score-great' : delta < 0 ? 'score-bad' : 'score-ok';
}

// ── A/B comparison (#2276) ───────────────────────────────────────────────

// One shot of a manual comparison as the page shows it: the served score and
// metrics (#2310, #2312) and the shot's own notes. A is the open shot, B the
// picked one; every change reads "A minus B", like the auto-compare deltas.
export interface CompareSide {
  number: number;
  score: number | null;
  rating: number | null;
  tasteTag: TasteTag | null;
  bean: string;
  grinder: string | null;
  durationS: number | null;
  metrics: ShotMetrics | null;
}

export function compareSide(shot: ShotRow, metrics: ShotMetrics | null): CompareSide {
  const ann = shot.annotation ?? null;
  return {
    number: shot.nativeId ?? shot.id,
    score: calcShotScore(shot),
    rating: ann?.rating ?? null,
    tasteTag: tasteTagOf(ann as { tasteTag?: unknown } | null),
    bean: beanLabel(ann, true),
    grinder: buildGrinderGrindLabel(_shots(), shot, false, t),
    durationS: shot.duration != null ? shot.duration / 10 : null,
    metrics,
  };
}

export interface CompareRow {
  titleKey: string;
  a: string;
  b: string;
  delta: string | null;
  // Badge variant of the change: only the score's change is coloured.
  deltaCls: string;
}

export interface CompareGroup {
  titleKey: string;
  rows: CompareRow[];
}

const NONE = '-';

const row = (titleKey: string, a: string, b: string, delta: string | null, deltaCls = ''): CompareRow => ({ titleKey, a, b, delta, deltaCls });

// The change from B to A as shown (#2457), or null when either shot has no value.
function change(a: number | null | undefined, b: number | null | undefined, decimals: number, unit = ''): string | null {
  return a != null && b != null ? formatShownDelta(a, b, decimals, unit) : null;
}

// The duration shows whole seconds (mm:ss), rounded like formatTimeLabel, so its change does too (#2457).
const wholeSeconds = (s: number | null): number | null => (s != null ? Math.round(s) : null);

const ratioText = (r: number | null | undefined): string => (r != null ? `1:${formatDecimal(r, 1)}` : NONE);
const timeText = (s: number | null): string => (s != null ? formatTimeLabel(s) : NONE);
const eyText = (m: ShotMetrics | null): string => (m?.eyPct != null ? `${formatDecimal(m.eyPct, 1)} %` : NONE);
const tasteText = (tag: TasteTag | null): string => (tag ? t(TASTE_TAG_LABELS[tag]) : NONE);

// Recipe, Process and Result, each value for A and B with the change. A row
// neither shot has a value for is left out, and so is a group without rows.
export function compareGroups(a: CompareSide, b: CompareSide): CompareGroup[] {
  const ma = a.metrics;
  const mb = b.metrics;
  const scoreDelta = a.score != null && b.score != null ? a.score - b.score : null;
  const groups: CompareGroup[] = [
    { titleKey: 'shot_section_recipe', rows: [
      row('recipe_bean', a.bean || NONE, b.bean || NONE, null),
      row('recipe_grinder', a.grinder || NONE, b.grinder || NONE, null),
      row('compare_row_dose', fmt(ma?.doseG, ' g'), fmt(mb?.doseG, ' g'), change(ma?.doseG, mb?.doseG, 1, ' g')),
      row('compare_row_yield', fmt(ma?.yieldG, ' g'), fmt(mb?.yieldG, ' g'), change(ma?.yieldG, mb?.yieldG, 1, ' g')),
      row('recipe_ratio', ratioText(ma?.ratio), ratioText(mb?.ratio), change(ma?.ratio, mb?.ratio, 1)),
      row('meta_duration', timeText(a.durationS), timeText(b.durationS), change(wholeSeconds(a.durationS), wholeSeconds(b.durationS), 0, ' s')),
    ] },
    { titleKey: 'shot_section_process', rows: [
      row('process_pressure', fmt(ma?.avgPressureBar, ' bar'), fmt(mb?.avgPressureBar, ' bar'), change(ma?.avgPressureBar, mb?.avgPressureBar, 1, ' bar')),
      row('process_flow', fmt(ma?.avgFlowMlS, ' ml/s'), fmt(mb?.avgFlowMlS, ' ml/s'), change(ma?.avgFlowMlS, mb?.avgFlowMlS, 1, ' ml/s')),
      row('process_temp', tempText(ma), tempText(mb), change(ma?.avgTempC, mb?.avgTempC, 1, ' °C')),
      row('process_energy', energyText(ma), energyText(mb), change(ma?.energyWh, mb?.energyWh, 1, ' Wh')),
    ] },
    { titleKey: 'shot_section_result', rows: [
      row('sort_score', a.score != null ? String(a.score) : NONE, b.score != null ? String(b.score) : NONE,
        scoreDelta != null ? formatDelta(scoreDelta) : null, scoreDelta != null ? `badge--${scoreDeltaTone(scoreDelta)}` : ''),
      row('sort_rating', a.rating != null ? `${a.rating}/5` : NONE, b.rating != null ? `${b.rating}/5` : NONE, change(a.rating, b.rating, 0)),
      row('compare_row_taste', tasteText(a.tasteTag), tasteText(b.tasteTag), null),
      row('compare_row_ey', eyText(ma), eyText(mb), change(ma?.eyPct, mb?.eyPct, 1, ' %')),
    ] },
  ];
  return groups
    .map(g => ({ titleKey: g.titleKey, rows: g.rows.filter(r => r.a !== NONE || r.b !== NONE) }))
    .filter(g => g.rows.length > 0);
}

// The verdict headline of a comparison: which shot scored higher and by how
// much, from the two served scores.
export function compareVerdictText(a: CompareSide, b: CompareSide): string {
  if (a.score == null || b.score == null) return t('compare_verdict_no_score');
  const d = a.score - b.score;
  if (d === 0) return t('compare_verdict_equal', a.score);
  return t('compare_verdict_higher', d > 0 ? a.number : b.number, Math.abs(d));
}

// The groups as the page draws them: a section title and a group of rows,
// each row the title on top and A, B and the change below it.
export function compareGroupsHtml(a: CompareSide, b: CompareSide): Html {
  const deltaTitle = t('delta_vs_shot', b.number);
  return joinHtml(compareGroups(a, b).map(g => html`<div class="shot-ab-group"><h2 class="section-title">${tHtml(g.titleKey)}</h2>
    <div class="settings-group">${joinHtml(g.rows.map(r => html`<div class="settings-row settings-row-static shot-ab-row">
      <span class="settings-row-text"><span class="settings-row-title">${tHtml(r.titleKey)}</span></span>
      <span class="settings-row-value shot-ab-a"><span class="shot-ab-key">A</span> ${esc(r.a)}</span>
      <span class="settings-row-value shot-ab-b"><span class="shot-ab-key">B</span> ${esc(r.b)}</span>${r.delta !== null ? html`<span class="badge shot-delta${esc(r.deltaCls ? ` ${r.deltaCls}` : '')}" title="${esc(deltaTitle)}">${esc(r.delta)}</span>` : html``}
    </div>`))}</div></div>`));
}

// ── Load errors ──────────────────────────────────────────────────────────

/** What a failed shots request was loading: the shot list or one shot's data. */
export type LoadErrorSubject = 'list' | 'shot';

/** The three parts of a load error message (#2476). */
export interface LoadErrorText {
  title: string;
  cause: string;
  detail: string;
}

// #2476: the error message rule for a failed shots request: what failed
// (title), why and the way out (cause), and the HTTP status as a small
// detail line, empty when the request got no answer at all (status null).
// The shot list (#2464) and the shot page (#2474) both read it.
export function loadErrorText(subject: LoadErrorSubject, status: number | null): LoadErrorText {
  const title = t(subject === 'list' ? 'shots_load_error_title' : 'shot_load_error_title');
  const cause = status == null ? t('conn_error')
    : status === 429 ? t('load_error_rate_limited')
      : status >= 500 ? t('load_error_server')
        : t('load_error_other');
  return { title, cause, detail: status == null ? '' : `HTTP ${status}` };
}

// #2474: the shot page while the open shot's detail request failed. The list
// row's summary (title, date, score, duration) stays; the verdict says what
// failed, why and the status, the Reload button retries the request, and the
// chart and Process rows, which only the detail fills, are hidden instead of
// showing an empty chart. `error` null ends that state. Called by updateView()
// after it wrote the verdict, so the failed state overwrites that text.
// #2615: a failed verdict request keeps the page but offers the same reload.
export function syncShotDetailError(error: { status: number | null } | null, verdictFailed = false): void {
  const retry = document.getElementById('shotDetailRetry');
  if (retry) retry.hidden = error === null && !verdictFailed;
  for (const id of ['shotChart', 'shotProcess']) {
    const el = document.getElementById(id);
    if (el) el.style.display = error ? 'none' : '';
  }
  if (!error) return;
  const m = loadErrorText('shot', error.status);
  const headline = document.getElementById('verdictHeadline');
  if (headline) headline.textContent = m.title;
  const subText = document.getElementById('verdictSubText');
  if (subText) subText.textContent = m.detail ? `${m.cause} (${m.detail})` : m.cause;
  const chip = document.getElementById('verdictDeltaChip');
  if (chip) chip.style.display = 'none';
  const sub = document.getElementById('shotVerdictSub');
  if (sub) sub.hidden = false;
}

// ── Similar shots ────────────────────────────────────────────────────────

export function similarShotsTitle(count: number): string {
  return t('shot_similar_title', count);
}

// ── Compare ──────────────────────────────────────────────────────────────

// #2289/#2412: the shot page header line: the date and time the shot was
// pulled (today's shots too), the machine's name and its own shot number
// (#2315). A date-unknown shot shows its badge instead of a date (#2278).
// The machine's network address stays in Settings, out of screenshots.
export function shotSubtitleText(shot: { timestamp: number; dateUnknown?: boolean; machineShotId?: number | null }, machineName: string | null, locale: string): string {
  const parts: string[] = [];
  if (shot.dateUnknown !== true) parts.push(formatDate(shot.timestamp * 1000, locale, 'short', true));
  if (machineName) parts.push(machineName);
  if (typeof shot.machineShotId === 'number') parts.push(t('shot_machine_number', shot.machineShotId));
  return parts.join(' · ');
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
  void shareCard(format);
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
    ratio: m.ratio != null ? `1:${formatDecimal(m.ratio, 1)}` : null,
    ey: m.eyPct != null && m.eyBand != null ? { text: `EY ${formatDecimal(m.eyPct, 1)} %`, cls: EY_BAND_CLASS[m.eyBand] } : null,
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

// Guards the freshness badge against a slower answer for an earlier shot.
let _freshnessToken = 0;

// #1835/#1977/#2388: the server judges the shot's bean age by the same windows
// as the annotation panel's tracker — per-bean override → roast level →
// global. #2415: the badge takes the bean card's tone for the band (degassing
// neutral) and its tooltip names the band and, when not the global set, the
// source of the window. The badge stays hidden when the server does not answer.
export async function renderFreshnessBadge(freshEl: HTMLElement, days: number, beanId: number | null): Promise<void> {
  const token = ++_freshnessToken;
  const judged = await getFreshness({ days, bean: beanId });
  if (token !== _freshnessToken) return;
  if (!judged) { freshEl.style.display = 'none'; return; }
  const age = days;
  const sourceKey = freshnessSourceLabelKey(judged);
  freshEl.className   = freshnessBadgeClass(judged.state);
  freshEl.textContent = t('bean_age_badge', age);
  freshEl.title       = t(freshnessTextKey(judged.state), age) + (sourceKey ? ` · ${t(sourceKey)}` : '');
  freshEl.style.display = '';
}

// #2546: a shot without a real date has a bean but no age at the shot; the
// badge says so instead of staying away without a reason.
export function renderUnknownBeanAge(freshEl: HTMLElement): void {
  _freshnessToken++;
  freshEl.className = 'badge';
  freshEl.textContent = t('bean_age_unknown');
  freshEl.title = '';
  freshEl.style.display = '';
}

// A shot without a bean age (or a comparison) shows no badge, and a still
// pending answer for the previous shot must not bring it back.
export function hideFreshnessBadge(freshEl: HTMLElement): void {
  _freshnessToken++;
  freshEl.style.display = 'none';
}
