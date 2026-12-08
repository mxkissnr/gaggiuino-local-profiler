// #1465: the Dial-In page in the Home Assistant page pattern (docs/DESIGN.md
// "Page anatomy"): one name, a sticky top app bar, filter chips, a verdict, one
// card of shot rows and one floating action button. Everything is a shared
// building block — `.settings-bar`/`.settings-group`/`.settings-row` for the bar
// and the rows, `analytics-verdict-*` for the verdict, `openDetailSheet` for the
// shot details and `_beanGroup()` for the bean grouping — the average
// pressure matches the shot page (CLAUDE.md regression rule b).
import { S } from '../state/index.js';
import { t, tHtml } from '../i18n.js';
import { localeFor } from '../constants.js';
import { esc, formatDate, formatDelta, formatTimeLabel, html, joinHtml, scoreClass, SCORE_STEPS } from '../utils.js';
import type { Html } from '../utils.js';
import { safeLocalStorage } from '../storage.js';
import { openDetailSheet } from '../components/detail-sheet.js';
import { getShotMetrics } from '../shot-curves.js';
import { COFFEE_ICON_SVG } from '../icons.js';
import { _miniShotChart, _parseGrindNum } from './shots/grind.js';
import type { GrindShot } from './shots/grind.js';
import { _beanGroup, _beans, _shots } from './analytics/shared.js';
import type { ShotAnnotation, ShotRow, SharedBean } from './analytics/shared.js';

// The bean choice lives in a module variable for the session only: no API and
// no stored-data change (#1465).
let _chosenBean: string | null = null;
let _lastShots: ShotRow[] = [];

export const DIALIN_ALL_BEANS = 'all';

export interface DialinBeanOption {
  key: string;
  label: string;
}

// One entry per bean group in first-seen order — `shots` is newest first, so the
// most recently used bean leads.
export function _dialinBeanOptions(shots: ShotRow[], beans: SharedBean[]): DialinBeanOption[] {
  const seen = new Map<string, string>();
  for (const shot of shots) {
    const group = _beanGroup(shot.annotation, beans);
    if (!group || seen.has(group.key)) continue;
    seen.set(group.key, group.label);
  }
  return [...seen.entries()].map(([key, label]) => ({ key, label }));
}

// The chosen bean while it still exists, else the newest shot's bean, else all.
export function _dialinBeanKey(
  chosen: string | null,
  options: DialinBeanOption[],
  newest: ShotRow | undefined,
  beans: SharedBean[],
): string {
  if (chosen === DIALIN_ALL_BEANS || options.some(o => o.key === chosen)) return chosen as string;
  const newestGroup = newest ? _beanGroup(newest.annotation, beans) : null;
  return newestGroup ? newestGroup.key : DIALIN_ALL_BEANS;
}

export function _dialinShots(shots: ShotRow[], key: string, n: number, beans: SharedBean[]): ShotRow[] {
  const filtered = key === DIALIN_ALL_BEANS
    ? shots
    : shots.filter(s => (_beanGroup(s.annotation, beans)?.key ?? '') === key);
  return filtered.slice(0, n);
}

export type DialinVerdictKind = 'dialled' | 'close' | 'off' | 'last';

export interface DialinVerdictState {
  kind: DialinVerdictKind;
  newest: number | null;
  trend: number | null;
  seq: number[];
}

// `scores` is newest first. No new thresholds: the shared score scale decides.
export function _dialinVerdictState(scores: (number | null)[], allBeans: boolean): DialinVerdictState {
  const scored = scores.filter((s): s is number => s != null);
  const newest = scored[0] ?? null;
  const lastThree = scored.slice(0, 3);
  // A "sequence" needs at least two values to read as one.
  const seq = lastThree.length >= 2 ? [...lastThree].reverse() : [];
  const oldest = seq[0];
  const trend = seq.length >= 2 && newest != null && oldest != null ? newest - oldest : null;

  let kind: DialinVerdictKind;
  if (allBeans || newest == null) kind = 'last';
  else if (scored.length >= 3 && lastThree.every(s => s >= SCORE_STEPS.great)) kind = 'dialled';
  else if (newest >= SCORE_STEPS.good) kind = 'close';
  else kind = 'off';

  return { kind, newest, trend, seq };
}

function _dialinBarHeight(score: number): number {
  return Math.round(Math.min(100, Math.max(8, (score - 40) * 100 / 60)));
}

// codeql[js/xss-through-dom] false positive: esc()/html already applied, see #760
export function _dialinVerdictHtml(state: DialinVerdictState, scores: (number | null)[], shown: number, facts: string): Html {
  let title: string;
  if (state.kind === 'dialled') title = t('dialin_verdict_dialled');
  else if (state.kind === 'close') title = t('dialin_verdict_close');
  else if (state.kind === 'off') title = t('dialin_verdict_off');
  else title = t('dialin_verdict_last', shown);

  const newest = state.newest;
  const trend = formatDelta(state.trend);
  return html`
    <div class="analytics-verdict-head">
      <div class="analytics-verdict-text">
        <h2 class="analytics-verdict-title">${esc(title)}</h2>
        ${state.seq.length >= 2 ? html`<p class="analytics-verdict-sub">${esc(t('dialin_verdict_seq', state.seq.join(' → '), state.seq.length))}</p>` : html``}
        ${facts ? html`<p class="analytics-verdict-sub">${esc(facts)}</p>` : html``}
      </div>
      <div class="analytics-verdict-score">
        <span class="analytics-verdict-score-num${newest != null ? html` ${esc(scoreClass(newest))}` : html``}">${esc(newest ?? '–')}</span>
        ${trend ? html`<span class="analytics-verdict-score-lbl">${esc(trend)}</span>` : html``}
      </div>
    </div>
    <div class="dialin-score-bars" aria-hidden="true">${joinHtml([...scores].reverse().map(s => s == null
      ? html`<i class="dialin-bar-none" style="height:8%"></i>`
      : html`<i class="${esc(scoreClass(s))}" style="height:${esc(_dialinBarHeight(s))}%"></i>`))}</div>`;
}

// The grind arrow only means something within one grinder's own scale.
function _dialinGrindArrow(shot: ShotRow, older: ShotRow | undefined): Html {
  if (!older) return html``;
  const grind = _parseGrindNum(shot.annotation?.grindSetting);
  const olderGrind = _parseGrindNum(older.annotation?.grindSetting);
  const grinder = shot.annotation?.grinder || '';
  const olderGrinder = older.annotation?.grinder || '';
  if (grind == null || olderGrind == null || grinder !== olderGrinder) return html``;
  if (grind < olderGrind) return html`<span class="dialin-grind-dir" aria-hidden="true">↓</span>`;
  if (grind > olderGrind) return html`<span class="dialin-grind-dir" aria-hidden="true">↑</span>`;
  return html``;
}

// codeql[js/xss-through-dom] false positive: esc()/html already applied, see #760
export function _dialinRowHtml(shot: ShotRow, older: ShotRow | undefined, score: number | null, extra: string[], locale: string): Html {
  const ann: ShotAnnotation = shot.annotation ?? {};
  const grind = _parseGrindNum(ann.grindSetting);

  const doseNum = parseFloat(String(ann.dose ?? ''));
  const dose = Number.isFinite(doseNum) && doseNum > 0 ? doseNum : null;
  const yieldNum = shot.weight != null ? shot.weight / 10 : null;
  const when = formatDate(shot.timestamp * 1000, locale, 'short', true);
  // #2295: a shot without a weight is named by its date, which then leaves
  // the sub line (nothing twice); never a bare dash.
  const title = dose != null && yieldNum != null
    ? `${String(dose)} → ${yieldNum.toFixed(1)} g · 1:${(yieldNum / dose).toFixed(1)}`
    : yieldNum != null ? `${yieldNum.toFixed(1)} g` : when;

  const sub: string[] = yieldNum != null ? [when] : [];
  if (shot.duration) sub.push(`${(shot.duration / 10).toFixed(0)} s`);
  const pressure = getShotMetrics(shot.id)?.avgPressureBar ?? null; // #2312: served
  if (pressure != null) sub.push(`${pressure.toFixed(1)} bar`);
  sub.push(...extra);

  // #2295: the avatar is the grind setting, named on hover and for screen
  // readers; a shot without one shows the coffee cup instead of a dash.
  const avatar = grind != null
    ? html`<span class="settings-row-icon dialin-grind" title="${tHtml('ann_grind_setting')}"><span class="dialin-grind-label">${tHtml('ann_grind_setting')} </span>${esc(grind)}${_dialinGrindArrow(shot, older)}</span>`
    : html`<span class="settings-row-icon" aria-hidden="true">${COFFEE_ICON_SVG}</span>`;

  return html`
    <button type="button" class="settings-row dialin-row" data-action="open-dialin-shot" data-id="${esc(shot.id)}" aria-haspopup="dialog">
      ${avatar}
      <span class="settings-row-text">
        <span class="settings-row-title">${esc(title)}</span>
        ${sub.length ? html`<span class="settings-row-sub">${esc(sub.join(' · '))}</span>` : html``}
      </span>
      <span class="settings-row-value dialin-score${score != null ? html` ${esc(scoreClass(score))}` : html``}">${esc(score ?? '–')}</span>
      <span class="settings-chev" aria-hidden="true"></span>
    </button>`;
}

// The value every shown shot agrees on — '' when they disagree or it is empty.
function _sharedValue(values: string[]): string {
  const first = values[0];
  return first && values.every(v => v === first) ? first : '';
}

// #2295: tick values 0, step, 2·step … up to max.
function _dialinTicks(max: number, step: number): number[] {
  const ticks: number[] = [];
  for (let v = 0; v <= max; v += step) ticks.push(v);
  return ticks;
}

// #1465: the desktop overlay of the shown shots' pressure curves — one small
// inline SVG, no chart instance to dispose. Shots are newest first; the newest
// is drawn last so it lies on top and gets the accent colour from CSS.
export function _dialinCurvesHtml(shots: ShotRow[]): Html | null {
  const kept = shots
    .map(s => (window.getShotDataById?.(s.id)?.pressure ?? [])
      .filter(p => Number.isFinite(p.x) && Number.isFinite(p.y) && p.y > 0))
    .filter(points => points.length >= 3);
  if (!kept.length) return null;

  const W = 300, H = 120, pad = 4;
  const allX = kept.flatMap(points => points.map(p => p.x));
  const allY = kept.flatMap(points => points.map(p => p.y));
  const xMax = Math.max(...allX) || 1;
  const yMax = Math.max(...allY, 1);

  const px = (x: number): number => pad + (x / xMax) * (W - pad * 2);
  const py = (y: number): number => H - pad - (y / yMax) * (H - pad * 2);

  const lines = kept.map((points, i) => {
    const pts = points.map(p => `${px(p.x).toFixed(1)},${py(p.y).toFixed(1)}`).join(' ');
    const opacity = i === 0 ? '1' : Math.max(0.15, 0.55 - 0.08 * i).toFixed(2);
    return html`<polyline class="dialin-curve${i === 0 ? html` dialin-curve-newest` : html``}" points="${esc(pts)}" stroke-opacity="${esc(opacity)}"/>`;
  }).reverse();

  // #2295: axes and legend. The SVG stretches (preserveAspectRatio="none"), so
  // the tick labels are HTML placed in percent of the plot, not SVG text. The
  // section title already names the unit (bar), so the y ticks are bare numbers.
  const pct = (v: number, of: number): string => (v / of * 100).toFixed(1);
  const yTicks = _dialinTicks(yMax, 3);
  const xTicks = _dialinTicks(xMax, xMax > 60 ? 20 : 10);
  const grid = yTicks.map(v => {
    const y = py(v).toFixed(1);
    return html`<line class="dialin-curves-grid" x1="${esc(pad)}" x2="${esc(W - pad)}" y1="${esc(y)}" y2="${esc(y)}"/>`;
  });

  return html`<div class="dialin-curves-plot">
      <div class="dialin-curves-y" aria-hidden="true">${joinHtml(yTicks.map(v => html`<span style="top:${esc(pct(py(v), H))}%">${esc(v)}</span>`))}</div>
      <svg class="dialin-curves-svg" viewBox="0 0 ${esc(W)} ${esc(H)}" preserveAspectRatio="none" role="img" aria-label="${tHtml('chart_pressure_unit')}">${joinHtml(grid)}${joinHtml(lines)}</svg>
      <div class="dialin-curves-x" aria-hidden="true">${joinHtml(xTicks.map(s => html`<span style="left:${esc(pct(px(s), W))}%">${esc(formatTimeLabel(s))}</span>`))}</div>
    </div>
    <div class="dialin-curves-legend">
      <span class="dialin-curves-key dialin-curves-key--newest"><i aria-hidden="true"></i>${tHtml('dialin_curves_newest')}</span>
      ${kept.length > 1 ? html`<span class="dialin-curves-key"><i aria-hidden="true"></i>${tHtml('dialin_curves_older')}</span>` : html``}
    </div>`;
}

export async function renderDialin(): Promise<void> {
  const select = document.getElementById('dialinCount') as HTMLSelectElement | null;
  const saved  = safeLocalStorage.getItem('glp_dialin_count');
  if (select && saved && select.value !== saved) select.value = saved;

  const n    = parseInt(select?.value || '5', 10);
  const grid = document.getElementById('dialinGrid');
  if (!grid) return;

  const beans = _beans();
  // Trashed shots live in S.trashedShots, so this filter is a no-op today —
  // kept because the plan spells it out and it costs one pass.
  const all = _shots()
    .filter(s => !s._trashed)
    .sort((a, b) => b.timestamp - a.timestamp);

  const options = _dialinBeanOptions(all, beans);
  const key = _dialinBeanKey(_chosenBean, options, all[0], beans);

  const beanSelect = document.getElementById('dialinBeanSelect') as HTMLSelectElement | null;
  if (beanSelect) {
    // codeql[js/xss-through-dom] false positive: esc()/html already applied, see #760
    beanSelect.innerHTML = joinHtml([
      html`<option value="${esc(DIALIN_ALL_BEANS)}">${tHtml('dialin_all_beans')}</option>`,
      ...options.map(o => html`<option value="${esc(o.key)}">${esc(o.label)}</option>`),
    ]);
    beanSelect.value = key;
  }

  const shots = _dialinShots(all, key, n, beans);
  _lastShots = shots;

  if (shots.length === 0) {
    // #1962: same three reasons as analytics — failed, still loading, or truly empty.
    const emptyKey = S.shotsLoadFailed ? 'error_load' : !S.allShotsLoaded ? 'loading' : 'empty_title';
    grid.innerHTML = html`<div class="dialin-empty">${tHtml(emptyKey)}</div>`;
    const emptyVerdict = document.getElementById('dialinVerdict');
    if (emptyVerdict) emptyVerdict.hidden = true;
    const emptyCurves = document.getElementById('dialinCurves');
    if (emptyCurves) emptyCurves.hidden = true;
    return;
  }

  const locale = localeFor(S.currentLang);

  // #957: curves are lazy per shot — fetch the handful this grid shows first.
  if (window.ensureCurves) await window.ensureCurves(shots.map(s => s.id));

  const scores = shots.map(s => (window.calcShotScore ? window.calcShotScore(s) : null));

  const allBeans = key === DIALIN_ALL_BEANS;
  const profileOf = (s: ShotRow): string => s.profile?.name || s.profileName || '';
  const beanOf = (s: ShotRow): string => _beanGroup(s.annotation, beans)?.label || s.annotation?.coffee || '';
  const grinderOf = (s: ShotRow): string => s.annotation?.grinder || '';

  // A bean the reader already picked shows in the dropdown, not in the facts.
  const sharedProfile = _sharedValue(shots.map(profileOf));
  const sharedBean    = _sharedValue(shots.map(beanOf));
  const sharedGrinder = _sharedValue(shots.map(grinderOf));
  const facts = [sharedProfile, allBeans ? sharedBean : '', sharedGrinder].filter(Boolean).join(' · ');

  const verdict = document.getElementById('dialinVerdict');
  if (verdict) {
    // codeql[js/xss-through-dom] false positive: esc()/html already applied, see #760
    verdict.innerHTML = _dialinVerdictHtml(_dialinVerdictState(scores, allBeans), scores, shots.length, facts);
    verdict.hidden = false;
  }

  // codeql[js/xss-through-dom] false positive: esc()/html already applied, see #760
  grid.innerHTML = joinHtml(shots.map((s, i) => {
    const extra = [
      sharedProfile ? '' : profileOf(s),
      allBeans && !sharedBean ? beanOf(s) : '',
      sharedGrinder ? '' : grinderOf(s),
    ].filter(Boolean);
    return _dialinRowHtml(s, shots[i + 1], scores[i] ?? null, extra, locale);
  }));

  const curves = _dialinCurvesHtml(shots);
  const curvesChart = document.getElementById('dialinCurvesChart');
  if (curvesChart) curvesChart.innerHTML = curves ?? html``;
  const curvesSection = document.getElementById('dialinCurves');
  if (curvesSection) curvesSection.hidden = curves === null;
}

export function setDialinBean(key: string): void {
  _chosenBean = key;
  void renderDialin();
}

export function openDialinShot(id: number, anchor: HTMLElement | null): void {
  const shot = _lastShots.find(s => s.id === id);
  if (!shot) return;
  const locale = localeFor(S.currentLang);
  const parts = [
    shot.profile?.name || shot.profileName || '',
    _beanGroup(shot.annotation, _beans())?.label || shot.annotation?.coffee || '',
    shot.annotation?.grinder || '',
  ].filter(Boolean);

  openDetailSheet({
    title: formatDate(shot.timestamp * 1000, locale, 'short', true),
    ...(parts.length ? { sub: parts.join(' · ') } : {}),
    body: html`<div class="dialin-sheet-chart">${_miniShotChart(shot as unknown as GrindShot)}</div>`,
    actions: html`<button type="button" class="lib-sheet-iconbtn" data-action="dialin-goto-shot" data-id="${esc(shot.id)}" aria-label="${tHtml('dialin_wizard_goto_shot')}" title="${tHtml('dialin_wizard_goto_shot')}">${COFFEE_ICON_SVG}</button>`,
    anchor,
  });
}
