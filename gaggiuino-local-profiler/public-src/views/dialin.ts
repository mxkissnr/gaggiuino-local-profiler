// #1465: the Dial-In page in the Home Assistant page pattern (docs/DESIGN.md
// "Page anatomy"): one name, a sticky top app bar, filter chips, a verdict, one
// card of shot rows and one floating action button. Everything is a shared
// building block — `.settings-bar`/`.settings-group`/`.settings-row` for the bar
// and the rows, `analytics-verdict-*` for the verdict, `openDetailSheet` for the
// shot details and GET /api/analytics/dialin for every decision (#2382) — the
// average pressure matches the shot page (CLAUDE.md regression rule b).
import { S } from '../state/index.js';
import { t, tHtml } from '../i18n.js';
import { localeFor } from '../constants.js';
import { esc, formatDate, formatDelta, formatTimeLabel, html, joinHtml, scoreClass, formatDecimal, localDecimal } from '../utils.js';
import type { Html } from '../utils.js';
import { safeLocalStorage } from '../storage.js';
import { openDetailSheet } from '../components/detail-sheet.js';
import { getShotMetrics, ensureCurves, getCachedShotData } from '../shot-curves.js';
import { COFFEE_ICON_SVG } from '../icons.js';
import { _miniShotChart } from './shots/grind.js';
import { getDialinPage } from '../api/analytics.js';
import type { DialinRow, DialinVerdict } from '../api/analytics.js';
import { updateDialinStartButton } from './dialin-wizard.js';
import type { DialinPrefill } from './dialin-wizard.js';

// The bean choice lives in a module variable for the session only: no API and
// no stored-data change (#1465).
let _chosenBean: string | null = null;
let _lastShots: DialinRow[] = [];

export const DIALIN_ALL_BEANS = 'all';

function _dialinBarHeight(score: number): number {
  return Math.round(Math.min(100, Math.max(8, (score - 40) * 100 / 60)));
}

// codeql[js/xss-through-dom] false positive: esc()/html already applied, see #760
export function _dialinVerdictHtml(state: DialinVerdict, scores: (number | null)[], shown: number, facts: string): Html {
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

// codeql[js/xss-through-dom] false positive: esc()/html already applied, see #760
export function _dialinRowHtml(row: DialinRow, score: number | null, extra: string[], locale: string): Html {
  const grind = row.grind;

  const when = formatDate(row.timestamp * 1000, locale, 'short', true);
  const title = row.dose != null && row.yield != null && row.ratio != null
    ? `${localDecimal(row.dose)} → ${formatDecimal(row.yield, 1)} g · 1:${formatDecimal(row.ratio, 1)}`
    : row.yield != null ? `${formatDecimal(row.yield, 1)} g` : when;

  const sub: string[] = row.yield != null ? [when] : [];
  if (row.durationS != null) sub.push(`${row.durationS.toFixed(0)} s`);
  const pressure = getShotMetrics(row.id)?.avgPressureBar ?? null; // #2312: served
  if (pressure != null) sub.push(`${formatDecimal(pressure, 1)} bar`);
  sub.push(...extra);

  // #2295: the avatar is the grind setting, named on hover and for screen
  // readers; a shot without one shows the coffee cup instead of a dash.
  const arrow = row.grindDir === 'down' ? html`<span class="dialin-grind-dir" aria-hidden="true">↓</span>`
    : row.grindDir === 'up' ? html`<span class="dialin-grind-dir" aria-hidden="true">↑</span>`
    : html``;
  const avatar = grind != null
    ? html`<span class="settings-row-icon dialin-grind" title="${tHtml('ann_grind_setting')}"><span class="dialin-grind-label">${tHtml('ann_grind_setting')} </span>${esc(grind)}${arrow}</span>`
    : html`<span class="settings-row-icon" aria-hidden="true">${COFFEE_ICON_SVG}</span>`;

  return html`
    <button type="button" class="settings-row dialin-row" data-action="open-dialin-shot" data-id="${esc(row.id)}" aria-haspopup="dialog">
      ${avatar}
      <span class="settings-row-text">
        <span class="settings-row-title">${esc(title)}</span>
        ${sub.length ? html`<span class="settings-row-sub">${esc(sub.join(' · '))}</span>` : html``}
      </span>
      <span class="settings-row-value dialin-score${score != null ? html` ${esc(scoreClass(score))}` : html``}">${esc(score ?? '–')}</span>
      <span class="settings-chev" aria-hidden="true"></span>
    </button>`;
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
export function _dialinCurvesHtml(shots: { id: number }[]): Html | null {
  const kept = shots
    .map(s => (getCachedShotData(s.id)?.pressure ?? [])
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

let _renderToken = 0;

export async function renderDialin(): Promise<void> {
  updateDialinStartButton();
  const select = document.getElementById('dialinCount') as HTMLSelectElement | null;
  const saved  = safeLocalStorage.getItem('glp_dialin_count');
  if (select && saved && select.value !== saved) select.value = saved;

  const n    = parseInt(select?.value || '5', 10);
  const grid = document.getElementById('dialinGrid');
  if (!grid) return;

  const token = ++_renderToken;
  const id = S.activeMachineId;
  const machine = id === null || id === 'all' ? null : id;
  const page = await getDialinPage({ bean: _chosenBean ?? '', n, machine }).catch(() => null);
  if (token !== _renderToken) return; // a newer render took over

  const shown = page?.beans.find(b => b.key === page.bean);
  const shownId = Number(shown?.key.match(/^id:(\d+)$/)?.[1]);
  _shownBean = shown ? { beanName: shown.label, ...(shownId ? { beanId: shownId } : {}) } : {};

  const beanSelect = document.getElementById('dialinBeanSelect') as HTMLSelectElement | null;
  if (beanSelect) {
    // codeql[js/xss-through-dom] false positive: esc()/html already applied, see #760
    beanSelect.innerHTML = joinHtml([
      html`<option value="${esc(DIALIN_ALL_BEANS)}">${tHtml('dialin_all_beans')}</option>`,
      ...(page?.beans ?? []).map(o => html`<option value="${esc(o.key)}">${esc(o.label)}</option>`),
    ]);
    if (page) beanSelect.value = page.bean;
  }

  const rows = page?.shots ?? [];
  _lastShots = rows;

  if (page === null || rows.length === 0) {
    grid.innerHTML = html`<div class="dialin-empty">${tHtml(page === null ? 'error_load' : 'empty_title')}</div>`;
    const emptyVerdict = document.getElementById('dialinVerdict');
    if (emptyVerdict) emptyVerdict.hidden = true;
    const emptyCurves = document.getElementById('dialinCurves');
    if (emptyCurves) emptyCurves.hidden = true;
    return;
  }

  const locale = localeFor(S.currentLang);

  // #957: curves are lazy per shot — fetch the handful this grid shows first.
  await ensureCurves(rows.map(r => r.id));
  if (token !== _renderToken) return;

  const scores = rows.map(r => r.score);

  const allBeans = page.bean === DIALIN_ALL_BEANS;
  const facts = [page.shared.profile, page.shared.bean, page.shared.grinder].filter(Boolean).join(' · ');

  const verdict = document.getElementById('dialinVerdict');
  if (verdict) {
    // codeql[js/xss-through-dom] false positive: esc()/html already applied, see #760
    verdict.innerHTML = _dialinVerdictHtml(page.verdict, scores, rows.length, facts);
    verdict.hidden = false;
  }

  // codeql[js/xss-through-dom] false positive: esc()/html already applied, see #760
  grid.innerHTML = joinHtml(rows.map(r => {
    const extra = [
      page.shared.profile ? '' : r.profile,
      allBeans && !page.shared.bean ? r.bean : '',
      page.shared.grinder ? '' : r.grinder,
    ].filter(Boolean);
    return _dialinRowHtml(r, r.score, extra, locale);
  }));

  const curves = _dialinCurvesHtml(rows);
  const curvesChart = document.getElementById('dialinCurvesChart');
  if (curvesChart) curvesChart.innerHTML = curves ?? html``;
  const curvesSection = document.getElementById('dialinCurves');
  if (curvesSection) curvesSection.hidden = curves === null;
}

// The bean the page shows, as the wizard's prefill; nothing for all beans.
let _shownBean: DialinPrefill = {};

export function shownDialinBean(): DialinPrefill {
  return _shownBean;
}

export function setDialinBean(key: string): void {
  _chosenBean = key;
  void renderDialin();
}

export function openDialinShot(id: number, anchor: HTMLElement | null): void {
  const row = _lastShots.find(s => s.id === id);
  if (!row) return;
  const locale = localeFor(S.currentLang);
  const parts = [row.profile, row.bean, row.grinder].filter(Boolean);

  openDetailSheet({
    title: formatDate(row.timestamp * 1000, locale, 'short', true),
    ...(parts.length ? { sub: parts.join(' · ') } : {}),
    body: html`<div class="dialin-sheet-chart">${_miniShotChart({ id: row.id })}</div>`,
    actions: html`<button type="button" class="lib-sheet-iconbtn" data-action="dialin-goto-shot" data-id="${esc(row.id)}" aria-label="${tHtml('dialin_wizard_goto_shot')}" title="${tHtml('dialin_wizard_goto_shot')}">${COFFEE_ICON_SVG}</button>`,
    anchor,
  });
}
