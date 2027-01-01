import Chart from 'chart.js/auto';
import { S } from '../state/index.js';
import * as chartRegistry from '../state/charts.js';
import { t, tHtml } from '../i18n.js';
import { localeFor } from '../constants.js';
import { esc, formatDate, html, joinHtml, scoreClass, chartColors, themeColor, formatDecimal, localDecimal } from '../utils.js';
import type { Html } from '../utils.js';
import type { AnalyticsPageFilter } from './analytics-summary.js';
import { WARNING_ICON_SVG } from '../icons.js';
import { openDetailSheet } from '../components/detail-sheet.js';
import type { DetailAnchorPoint } from '../components/detail-sheet.js';
import type { ChartConfiguration, ScriptableScaleContext, TooltipItem } from 'chart.js';
import { getAnalyticsFilter, _analyticsReport, _chartCanvas, _counterPeriod, _counterText, _dateFromKey, _machineScopeSuffix, _machines, _mutedTickColor, _pageFilter, _saveAnalyticsFilter, _scoreChartColor, loadAnalyticsReport } from './analytics/shared.js';
import type { AnalyticsReport } from '../api/analytics.js';
import { buildCalendar, openCalendarDayDetail } from './analytics/calendar.js';
import { buildWorldMap } from './analytics/world-map.js';
import { buildBeanShelf } from './analytics/bean-shelf.js';
import { buildFacts } from './analytics/facts.js';
import { buildMachineComparison } from './analytics/machine-comparison.js';
import { buildEnergy } from './analytics/energy.js';
import { buildDialinProgression } from './analytics/dialin-progression.js';

export { getAnalyticsFilter } from './analytics/shared.js';
export { _MONTH_LABEL_MIN_COLUMNS, _monthLabelsToDraw, _renderCalendar, _renderStreaks, buildCalendar, openCalendarDayDetail, stepCalendarDay } from './analytics/calendar.js';
export type { MonthLabelStart } from './analytics/calendar.js';
export { buildWorldMap, computeMapBoundingCoords, featureBounds, featureLabelPoint, greatCircleKm, homeCountryFromLocale, originFrameCoords, resolveWorldMapColors, splitAntimeridianRing, worldMapTooltipFormatter } from './analytics/world-map.js';
export { _sortBeanShelfRows, buildBeanShelf, expandBeanShelf, openBeanShelfDetail, setBeanShelfSort } from './analytics/bean-shelf.js';
export { buildFacts, openFactDetail, shuffleFacts } from './analytics/facts.js';
export { buildMachineComparison } from './analytics/machine-comparison.js';
export { buildDialinProgression, setDialinProgressionBean } from './analytics/dialin-progression.js';

// Whether the viewer left the "More insights" fold open (#1467).
const ANALYTICS_MORE_KEY = 'glp.analyticsMore.open';

// Toolbar entry point: updates the shared filter, persists it and re-runs the
// whole page once.
export function setAnalyticsFilter(patch: Partial<AnalyticsPageFilter>): void {
  if (patch.days === 7 || patch.days === 30 || patch.days === 90 || patch.days === 0) _pageFilter.days = patch.days;
  if (typeof patch.query === 'string') _pageFilter.query = patch.query;
  _saveAnalyticsFilter();
  void rebuildAnalyticsPage();
}

// ── "More insights" fold (#1467) ───────────────────────────────────────────
// The rarer charts live in a <details> that is closed by default. Chart.js and
// ECharts cannot measure a hidden canvas, so their builders run only once the
// fold is open — and on later filter changes only while it stays open. The
// viewer's open/closed choice is remembered across visits.
function _moreFold(): HTMLDetailsElement | null {
  return document.getElementById('analyticsMore') as HTMLDetailsElement | null;
}

// Pure decision behind the lazy fold, exported so a test can pin "closed → no
// build, first open → build" without a DOM.
export function shouldBuildAnalyticsMore(foldOpen: boolean, pageEmpty: boolean): boolean {
  return foldOpen && !pageEmpty;
}

function _saveMoreOpen(open: boolean): void {
  try { localStorage.setItem(ANALYTICS_MORE_KEY, open ? '1' : '0'); } catch { /* private mode / quota */ }
}

let _moreWired = false;

// Pure decision behind the fold's grey counter, exported for the test: the
// machine comparison stays hidden until >= 2 machines exist, and a section the
// empty filter hid is left out.
export function countVisibleMoreSections(sections: { id: string; periodHidden: boolean }[], machineCount: number): number {
  return sections.filter(s => !(s.id === 'machineComparisonCard' && machineCount < 2) && !s.periodHidden).length;
}

function _moreSectionCount(fold: HTMLElement): number {
  const sections = Array.from(fold.querySelectorAll<HTMLElement>('.analytics-sec')).map(el => {
    const periodWrap = el.closest<HTMLElement>('[data-analytics-period]');
    return { id: el.id, periodHidden: !!periodWrap && periodWrap.style.display === 'none' };
  });
  return countVisibleMoreSections(sections, (_machines() || []).length);
}

function _updateMoreCount(): void {
  const fold = _moreFold();
  const countEl = document.getElementById('analyticsMoreCount');
  if (!fold || !countEl) return;
  countEl.textContent = t('analytics_more_count', _moreSectionCount(fold));
}

function _rebuildMore(): void {
  const fold = _moreFold();
  if (!fold || !fold.open) return;
  // The machine comparison reads the whole history and renders a table, not a
  // canvas, so it belongs to no filter and stays correct for an empty filter.
  // The filter-bound charts below only run when the filter has shots.
  buildMachineComparison();
  _updateMoreCount();
  if (!shouldBuildAnalyticsMore(fold.open, (_analyticsReport()?.summary.shots ?? 0) === 0)) return;
  buildProfileChart();
  buildGrinderStats();
  buildBasketStats();
  buildPuckScreenStats();
  buildDistribution();
  buildTimeOfDay();
  buildWeekdayHourHeatmap();
  buildDialinProgression();
}

// Restore the remembered fold state, wire its toggle and keep the grey section
// counter in the viewer's language. boot/views.ts calls this with the rest of the
// analytics toolbar wiring; initAnalytics() calls it again (it is idempotent)
// so the counter follows a language switch.
export function initAnalyticsMoreFold(): void {
  const fold = _moreFold();
  if (!fold) return;
  if (!_moreWired) {
    _moreWired = true;
    try { fold.open = localStorage.getItem(ANALYTICS_MORE_KEY) === '1'; } catch { /* private mode */ }
    fold.addEventListener('toggle', () => {
      _saveMoreOpen(fold.open);
      // Only build while the analytics view is on screen: a programmatic open
      // at startup must not measure hidden canvases.
      if (fold.open && S.currentMode === 'analytics') _rebuildMore();
    });
  }
  _updateMoreCount();
}

// ── Analytics entry point ─────────────────────────────────────────────────
export function initAnalytics() {
  // #957: S.allShots is filled by a background page walk after the Shots tab
  // first paints. Analytics is a whole-history view — build from whatever is
  // loaded now, and re-run once the walk finishes so the numbers settle on
  // the full history. The figure builders read the Go report, which the walk's
  // completion re-fetches with the fuller history.
  if (!S.allShotsLoaded) {
    window.onAllShotMetaLoaded = () => { window.onAllShotMetaLoaded = null; initAnalytics(); };
  }
  initAnalyticsMoreFold();
  void rebuildAnalyticsPage().then(() => { buildCalendar(); buildFacts(); });
}

// Re-runs every builder that honours the toolbar's period/query, and applies
// the empty state: an all-empty filter shows one quiet line and hides those
// sections instead of drawing empty charts. The whole-history sections
// (coffee year, lifetime facts) are rebuilt separately by initAnalytics(); the
// folded charts run only while the fold is open, with the machine comparison
// exempt from the empty state because it reads the whole history.
export async function rebuildAnalyticsPage(): Promise<void> {
  const report = await loadAnalyticsReport();
  if (report === undefined) return; // a newer rebuild draws the page
  document.getElementById('analyticsContainer')?.removeAttribute('aria-busy');
  const empty = !report || report.summary.shots === 0;
  const emptyEl = document.getElementById('analyticsFilterEmpty');
  if (emptyEl) {
    emptyEl.style.display = empty ? '' : 'none';
    // The server holds the whole history, so an empty period has exactly one
    // reason: the filter matches nothing (or the request failed). The markup's
    // own data-i18n key is that text, so it comes back after a reload.
    const ownKey = emptyEl.dataset.i18n ?? 'analytics_filter_empty';
    emptyEl.textContent = !report ? t('error_load') : t(ownKey);
  }
  const showAll = document.getElementById('analyticsShowAll');
  const filter = getAnalyticsFilter();
  if (showAll) showAll.hidden = !report || !empty || (filter.days === 0 && !filter.query);
  document.querySelectorAll<HTMLElement>('[data-analytics-period]').forEach(el => {
    el.style.display = empty ? 'none' : '';
  });

  // Runs before the empty-state return: the fold's machine comparison is not
  // filter-bound, and the filter-bound charts inside the fold skip themselves.
  _rebuildMore();
  // #2511: energy also flows on days without a shot.
  buildEnergy();
  if (empty) return;

  buildSummaryKpis();
  buildTrendChart();
  buildRecipeSummary();
  buildBeanShelf();
  void buildWorldMap();
}

// ── Verdict header (#1467) ────────────────────────────────────────────────
// Replaces the old one-line "Übersicht" card: a plain-language verdict on the
// left (title + sub line) and the period's average score on the right. Reads
// the Go report (GET /api/analytics) so its numbers match the toolbar.
export function buildSummaryKpis() {
  const titleEl = document.getElementById('verdictTitle');
  const subEl = document.getElementById('verdictSub');
  const scoreEl = document.getElementById('verdictScore');
  if (!titleEl || !subEl || !scoreEl) return;

  // #2320: the verdict figures come from the Go report, not from the browser
  // shot list, so the header matches what GET /api/analytics counted.
  const summary = _analyticsReport()?.summary;
  if (!summary) return;

  const days = _pageFilter.days;
  const bucket = summary.delta?.bucket;
  titleEl.textContent = t(
    bucket === 'well-above' || bucket === 'above' ? 'analytics_verdict_title_up'
    : bucket === 'on-par' ? 'analytics_verdict_title_steady'
    : bucket === 'below' || bucket === 'well-below' ? 'analytics_verdict_title_down'
    : 'analytics_verdict_title_none',
  );

  const period = days === 0 ? t('analytics_period_all') : t('analytics_period_days', days);
  subEl.textContent = t('analytics_verdict_sub', summary.shots, period)
    + (summary.delta ? ` · ${t(`analytics_summary_delta_${summary.delta.bucket}`, summary.delta.avg7)}` : '')
    + _machineScopeSuffix();

  const avg = summary.avgScore;
  scoreEl.className = avg !== null ? `analytics-verdict-score-num ${scoreClass(avg)}` : 'analytics-verdict-score-num';
  scoreEl.textContent = avg !== null ? String(avg) : '—';

  const warnEl = document.getElementById('trendWarning');
  if (warnEl) {
    const warn = summary.trendWarning;
    if (warn) {
      warnEl.className = 'trend-warning';
      // #811: the ⚠ glyph came out of the translated string; the icon is
      // rendered here instead so translators never carry markup. `shots`/`drop`
      // are numbers computed by the server, so there is no untrusted input.
      warnEl.innerHTML = html`${WARNING_ICON_SVG} ${esc(t('analytics_trend_warning', warn.shots, formatDecimal(warn.drop, 1)))}`;
      warnEl.style.display = '';
    } else {
      warnEl.style.display = 'none';
    }
  }
}

// ── Grinder, Basket & Puck Screen Stats (#668, #674) ────────────────────────
// The Go report groups the window's shots by grinder name, basket library id
// and puck-screen library id, ordered by shot count (#2320); this view only
// draws the cards.
function _renderEquipmentStats(containerId: string, entries: AnalyticsReport['grinders'], emptyKey: string): void {
  const el = document.getElementById(containerId);
  if (!el) return;
  if (entries.length === 0) {
    el.innerHTML = html`<p class="empty-note">${tHtml(emptyKey)}</p>`;
    return;
  }
  const cards = entries.map(d => html`<div class="bean-card">
      <div class="bean-card-name" title="${esc(d.name)}">${esc(d.name)}</div>
      <div class="bean-card-stats">
        <div class="bean-stat"><span class="bean-stat-val">${esc(d.shots)}</span><span class="bean-stat-lbl">${tHtml('bean_stat_shots')}</span></div>
        ${d.avgScore    !== null ? html`<div class="bean-stat"><span class="bean-stat-val ${esc(scoreClass(d.avgScore))}">${esc(d.avgScore)}</span><span class="bean-stat-lbl">${tHtml('bean_stat_avg')}</span></div>` : esc('')}
        ${d.bestScore   !== null ? html`<div class="bean-stat"><span class="bean-stat-val">${esc(d.bestScore)}</span><span class="bean-stat-lbl">${tHtml('bean_stat_best')}</span></div>` : esc('')}
        ${d.avgDuration !== null ? html`<div class="bean-stat"><span class="bean-stat-val">${esc(d.avgDuration)}s</span><span class="bean-stat-lbl">${tHtml('bean_stat_duration')}</span></div>` : esc('')}
      </div>
    </div>`);
  el.innerHTML = html`<div class="bean-cards">${joinHtml(cards)}</div>`;
}

export function buildGrinderStats() {
  _renderEquipmentStats('grinderStats', _analyticsReport()?.grinders ?? [], 'analytics_no_grinders');
}

export function buildBasketStats() {
  _renderEquipmentStats('basketStats', _analyticsReport()?.baskets ?? [], 'analytics_no_baskets');
}

export function buildPuckScreenStats() {
  _renderEquipmentStats('puckScreenStats', _analyticsReport()?.puckScreens ?? [], 'analytics_no_puckscreens');
}

// ── Distributions ─────────────────────────────────────────────────────────
export function buildDistribution() {
  _buildDoseDist();
  _buildRatioDist();
}

function _buildDoseDist() {
  const ctx = _chartCanvas('doseDistChart');
  if (!ctx) return;
  chartRegistry.dispose('doseDistChart');
  const bins = _analyticsReport()?.doseBins ?? [];
  if (bins.length === 0) {
    ctx.parentElement!.innerHTML = html`<p class="empty-note pad-top">${tHtml('analytics_no_distribution')}</p>`;
    return;
  }
  chartRegistry.set('doseDistChart', new Chart(ctx, {
    type: 'bar',
    data: { labels: bins.map(b => formatDecimal(b.value, 1) + 'g'),
            datasets: [{ data: bins.map(b => b.count), backgroundColor: 'rgba(239,68,68,.6)', borderRadius: 3, borderSkipped: false }] },
    options: { responsive: true, maintainAspectRatio: false,
      plugins: { legend: { display: false } },
      scales: {
        x: { ticks: { color: _mutedTickColor(), font: { size: 10 } }, grid: { display: false } },
        y: { ticks: { color: _mutedTickColor(), font: { size: 10 }, precision: 0 }, grid: { color: themeColor('--gray-700', '#2b2f33') } }
      }
    }
  } satisfies ChartConfiguration<'bar'>));
}

function _buildRatioDist() {
  const ctx = _chartCanvas('ratioDistChart');
  if (!ctx) return;
  chartRegistry.dispose('ratioDistChart');
  const bins = _analyticsReport()?.ratioBins ?? [];
  if (bins.length === 0) {
    ctx.parentElement!.innerHTML = html`<p class="empty-note pad-top">${tHtml('analytics_no_distribution')}</p>`;
    return;
  }
  chartRegistry.set('ratioDistChart', new Chart(ctx, {
    type: 'bar',
    data: { labels: bins.map(b => '1:' + formatDecimal(b.value, 1)),
            datasets: [{ data: bins.map(b => b.count), backgroundColor: 'rgba(132,204,22,.6)', borderRadius: 3, borderSkipped: false }] },
    options: { responsive: true, maintainAspectRatio: false,
      plugins: { legend: { display: false } },
      scales: {
        x: { ticks: { color: _mutedTickColor(), font: { size: 10 } }, grid: { display: false } },
        y: { ticks: { color: _mutedTickColor(), font: { size: 10 }, precision: 0 }, grid: { color: themeColor('--gray-700', '#2b2f33') } }
      }
    }
  } satisfies ChartConfiguration<'bar'>));
}

// ── Time of Day ───────────────────────────────────────────────────────────
export function buildTimeOfDay() {
  const ctx = _chartCanvas('timeOfDayChart');
  if (!ctx) return;
  chartRegistry.dispose('timeOfDayChart');
  const hours = _analyticsReport()?.hours ?? [];
  if (!hours.some(h => h.count > 0)) {
    ctx.parentElement!.innerHTML = html`<p class="empty-note pad-top">${tHtml('analytics_no_time')}</p>`;
    return;
  }
  chartRegistry.set('timeOfDayChart', new Chart(ctx, {
    type: 'bar',
    data: {
      labels: hours.map((_, i) => String(i).padStart(2, '0') + ':00'),
      datasets: [{ data: hours.map(h => h.count), backgroundColor: hours.map(h => _withAlpha(_scoreChartColor(h.avgScore), 0.7)), borderRadius: 3, borderSkipped: false }]
    },
    options: { responsive: true, maintainAspectRatio: false,
      plugins: { legend: { display: false },
        tooltip: { callbacks: { label: (c: TooltipItem<'bar'>) => {
          const h = hours[c.dataIndex];
          return `${h?.count ?? 0} ${t('analytics_unit_shots', h?.count ?? 0)}${h?.avgScore != null ? ' · Ø ' + h.avgScore : ''}`;
        }}}
      },
      scales: {
        x: { ticks: { color: _mutedTickColor(), font: { size: 9 }, maxRotation: 0 }, grid: { display: false } },
        y: { ticks: { color: _mutedTickColor(), font: { size: 10 }, precision: 0 }, grid: { color: themeColor('--gray-700', '#2b2f33') } }
      }
    }
  } satisfies ChartConfiguration<'bar'>));
}

// Y-axis floor for the score trend: 5 below the lowest shown score, rounded
// down to a multiple of 5, never below 0 (empty window stays at 0).
export function _trendAxisMin(scores: number[]): number {
  if (scores.length === 0) return 0;
  return Math.max(0, Math.floor((Math.min(...scores) - 5) / 5) * 5);
}

// #2201: tick text for the per-shot trend (7 and 30 days). The axis has one
// category per shot, so a day with several shots repeated its date. Only the
// first shot of a day carries the date, and a date is left out while it is
// fewer than ceil(n / maxLabels) points after the last drawn one, so at most
// maxLabels flat labels are drawn on any width. The labels, data, tooltip and
// click indices stay per shot; only the drawn tick text changes.
export function trendDateTickLabels(labels: readonly string[], maxLabels: number): string[] {
  const minGap = Math.max(1, Math.ceil(labels.length / Math.max(1, maxLabels)));
  let lastShown = -Infinity;
  return labels.map((label, i) => {
    if (i > 0 && label === labels[i - 1]) return '';
    if (i - lastShown < minGap) return '';
    lastShown = i;
    return label;
  });
}

// Canvas can't paint `color-mix` or a CSS var, so the band fill needs the
// resolved --ok turned into a translucent rgba string.
function _withAlpha(color: string, alpha: number): string {
  const hex = color.trim();
  const m = /^#([0-9a-f]{6})$/i.exec(hex);
  const cap = m?.[1];
  if (cap) {
    const v = parseInt(cap, 16);
    return `rgba(${(v >> 16) & 255}, ${(v >> 8) & 255}, ${v & 255}, ${alpha})`;
  }
  const rgb = /^rgba?\(([^)]+)\)$/i.exec(hex);
  const inner = rgb?.[1];
  if (inner) {
    const [r = '0', g = '0', b = '0'] = inner.split(',');
    return `rgba(${r.trim()}, ${g.trim()}, ${b.trim()}, ${alpha})`;
  }
  return hex;
}

type TrendPoint = AnalyticsReport['trend']['points'][number];

// Point popover for the score trend: the shot's recipe (score, brew time,
// dose -> yield with ratio, grind, profile) plus a shortcut to the shot. The
// figures come from the Go report's trend point (#2320).
function _openTrendShotDetail(point: TrendPoint, anchor: HTMLElement | DetailAnchorPoint | null): void {
  const locale = localeFor(S.currentLang);
  const dose = point.dose;
  const yieldG = point.yield;
  const grind = point.grind;
  const profile = point.profile;
  const row = (lbl: string, val: Html): Html =>
    html`<div class="bests-row"><span class="bests-lbl">${esc(lbl)}</span><span class="bests-val">${val}</span></div>`;
  const scHtml = html`<span class="${esc(scoreClass(point.score))}">${esc(point.score)}</span>`;
  const recipeVal = dose !== null && yieldG !== null
    ? html`${esc(formatDecimal(dose, 1))} g → ${esc(formatDecimal(yieldG, 1))} g${point.ratio !== null ? html` · 1:${esc(formatDecimal(point.ratio, 1))}` : esc('')}`
    : esc('');
  const durSecs = point.durationS !== null ? Math.round(point.durationS) : null;
  // Screenshot review (#1467): only show rows that carry a value — a missing
  // field is omitted, not rendered as a "—" placeholder — while the open-shot
  // shortcut stays.
  openDetailSheet({
    title: formatDate(point.timestamp * 1000, locale, 'long', true),
    sub: point.coffee || profile,
    body: html`<div class="detail-rows">
      ${row(t('sort_score'), scHtml)}
      ${durSecs !== null ? row(t('analytics_recipe_time'), esc(`${durSecs} s`)) : esc('')}
      ${dose !== null && yieldG !== null ? row(t('recipe_dose_yield'), recipeVal) : esc('')}
      ${grind !== '' ? row(t('ann_grind_setting'), esc(grind)) : esc('')}
      ${profile ? row(t('meta_profile'), esc(profile)) : esc('')}
      <div class="bests-row"><span class="bests-lbl"></span><span class="bests-val"><button type="button" class="bests-link" data-action="goto-shot" data-id="${esc(point.id)}">→</button></span></div>
    </div>`,
    anchor,
  });
}

export function buildTrendChart() {
  // #814: resolved per render, never at module load — the value has to be
  // whatever the ACTIVE theme resolves to right now.
  const C = chartColors();
  const ctx = _chartCanvas('trendChart');
  if (!ctx) return;
  chartRegistry.dispose('trendChart');

  // #2320: the trend figures come from the Go report — points on 7 and 30
  // days, one entry per calendar day on 90 days and "All".
  const trend = _analyticsReport()?.trend;
  if (!trend) return;

  // #1490: the heading carries the "7-day average" counter only for the long view.
  const longView = trend.long;
  const counterEl = document.getElementById('trendCounter');
  if (counterEl) counterEl.textContent = longView ? _counterText(t('analytics_trend_weekly')) : _counterPeriod();

  if (longView ? trend.days.filter(d => d.mean !== null).length < 2 : trend.points.length < 2) {
    ctx.parentElement!.innerHTML = html`<p class="empty-note pad-top">${tHtml('analytics_no_trend')}</p>`;
    return;
  }

  const locale    = localeFor(S.currentLang);
  const points    = trend.points;
  const scoreData = points.map(p => p.score);
  const avg       = trend.avg ?? 0;
  const avgLine   = { label: t('analytics_trend_avg', avg), data: scoreData.map(() => avg),
    borderColor: themeColor('--gray-500', '#a1a1aa'), borderDash: [4, 4],
    pointRadius: 0, pointStyle: 'line' as const, fill: false, borderWidth: 2, order: 1 };

  if (longView) {
    const band = trend.days;
    const ok = themeColor('--ok', '#5cb98a');
    // Anchor the popover at the tapped point (canvas-local x/y plus the canvas
    // offset) rather than the whole canvas.
    chartRegistry.set('trendChart', new Chart(ctx, {
      type: 'line',
      data: {
        labels: band.map(d => d.date),
        datasets: [
          // The band is two invisible lines; the lower one fills to the upper.
          { label: '', data: band.map(d => d.max), borderWidth: 0, pointRadius: 0, backgroundColor: 'transparent', fill: false, spanGaps: true, order: 3 },
          { label: '', data: band.map(d => d.min), borderWidth: 0, pointRadius: 0, backgroundColor: _withAlpha(ok, 0.16), fill: '-1', spanGaps: true, order: 3 },
          { label: t('analytics_trend_weekly'), data: band.map(d => d.mean), borderColor: ok, borderWidth: 2,
            pointRadius: 0, pointHoverRadius: 4, pointStyle: 'circle', fill: false, spanGaps: true,
            tension: 0.3, cubicInterpolationMode: 'monotone', order: 2 },
          { ...avgLine, data: band.map(() => avg) },
        ],
      },
      options: {
        responsive: true, maintainAspectRatio: false,
        // The mean line and the band have no points to hit, so the default
        // nearest/intersect test would almost never fire; hit by index across
        // the day's datasets instead (elements[0] may be a band dataset, but
        // its index is still the day).
        interaction: { mode: 'index', intersect: false },
        onClick: (_: unknown, elements: { index: number; element?: { x?: number; y?: number } }[]) => {
          const first = elements[0];
          if (!first) return;
          const dayKey = band[first.index]?.date;
          if (!dayKey) return;
          const el = first.element;
          if (el && typeof el.x === 'number' && typeof el.y === 'number') {
            const rect = ctx.getBoundingClientRect();
            openCalendarDayDetail(dayKey, { x: rect.left + el.x, y: rect.top + el.y });
          } else {
            openCalendarDayDetail(dayKey, ctx);
          }
        },
        plugins: {
          legend: { labels: { color: C.tick, font: { size: 11 }, usePointStyle: true, filter: (item) => item.text !== '' } },
          tooltip: {
            filter: (item) => (item.dataset.label ?? '') !== '',
            callbacks: { title: (items) => {
              const i = items[0]?.dataIndex;
              const dayKey = i != null ? band[i]?.date : undefined;
              return dayKey ? formatDate(_dateFromKey(dayKey), locale, 'long') : '';
            } },
          },
        },
        scales: {
          // One label per day, but only the first of each month is drawn, so the
          // axis stays quiet however long the period is.
          x: { ticks: { color: _mutedTickColor(), font: { size: 10 }, autoSkip: false, maxRotation: 0,
              callback: (_value: string | number, index: number) => {
                const dayKey = band[index]?.date;
                if (!dayKey) return '';
                const d = _dateFromKey(dayKey);
                return d.getDate() === 1 ? d.toLocaleDateString(locale, { month: 'short' }) : '';
              } },
            // A line per day would drown the calm; the month labels carry the axis.
            grid: { display: false } },
          y: { min: _trendAxisMin(band.flatMap(d => d.min === null ? [] : [d.min])), max: 100, ticks: { color: _mutedTickColor(), font: { size: 10 }, stepSize: 20 }, grid: { color: themeColor('--gray-700', '#2b2f33') } }
        }
      }
    } satisfies ChartConfiguration<'line'>));
    return;
  }

  // 7 and 30 days keep the per-shot line from #1467.
  const labels    = points.map(p => new Date(p.timestamp * 1000).toLocaleDateString(locale, { day: '2-digit', month: '2-digit' }));
  // #2201: each date once, thinned to fit; same width rule as the shot chart.
  const tickLabels = trendDateTickLabels(labels, window.innerWidth <= 600 ? 6 : 12);
  const gridColor  = themeColor('--gray-700', '#2b2f33');
  const pointColors = scoreData.map(_scoreChartColor);
  const pointRadii  = scoreData.map((sc, i) => (i === scoreData.length - 1 ? 6 : 4) + (sc >= 100 ? 1 : 0));

  chartRegistry.set('trendChart', new Chart(ctx, {
    type: 'line',
    data: {
      labels,
      datasets: [
        { label: t('sort_score'), data: scoreData, clip: false, borderColor: themeColor('--gray-600', '#52525b'),
          pointBackgroundColor: pointColors,
          pointBorderColor: scoreData.map(sc => sc >= 100 ? '#f3e1c0' : _scoreChartColor(sc)),
          pointBorderWidth: scoreData.map(sc => sc >= 100 ? 2 : 1),
          pointRadius: pointRadii, pointHoverRadius: 7, pointStyle: 'circle',
          fill: false, tension: 0.3, cubicInterpolationMode: 'monotone', order: 2 },
        avgLine
      ]
    },
    options: {
      responsive: true, maintainAspectRatio: false,
      onClick: (_: unknown, elements: { index: number; element?: { x?: number; y?: number } }[]) => {
        const first = elements[0];
        const point = first ? points[first.index] : undefined;
        if (!point) return;
        // Anchor the popover at the clicked point (canvas-local x/y plus the
        // canvas offset), not at the whole canvas, which on desktop would park
        // the popover beside the full-width chart.
        const el = first?.element;
        if (el && typeof el.x === 'number' && typeof el.y === 'number') {
          const rect = ctx.getBoundingClientRect();
          _openTrendShotDetail(point, { x: rect.left + el.x, y: rect.top + el.y });
        } else {
          _openTrendShotDetail(point, ctx);
        }
      },
      plugins: {
        // A line sample: a point would take the first shot's score colour.
        legend: { labels: { color: C.tick, font: { size: 11 }, boxWidth: 16, boxHeight: 0 } },
      },
      scales: {
        x: { ticks: { color: _mutedTickColor(), font: { size: 10 }, autoSkip: false, maxRotation: 0,
            callback: (_value: string | number, index: number) => tickLabels[index] ?? '' },
          // Grid lines only under a drawn date, as before when autoSkip thinned the ticks.
          grid: { color: (c: ScriptableScaleContext) => (tickLabels[c.index] ? gridColor : 'transparent') } },
        y: { min: _trendAxisMin(scoreData), max: 100, ticks: { color: _mutedTickColor(), font: { size: 10 }, stepSize: 20 }, grid: { color: themeColor('--gray-700', '#2b2f33') } }
      }
    }
  } satisfies ChartConfiguration<'line'>));
}

// ── Your recipe on average ────────────────────────────────────────────────
export function buildRecipeSummary() {
  const el = document.getElementById('recipeRows');
  if (!el) return;
  // #2320: the averages come from the Go report's recipe section.
  const r = _analyticsReport()?.recipe;
  if (!r) {
    const card = document.getElementById('recipeCard');
    if (card) card.style.display = 'none';
    return;
  }

  const rows: Html[] = [];
  if (r.dose !== null && r.yield !== null) {
    // #2414, #2651: dose, yield and ratio (and its shot count) come from the same shots.
    const ratioPart = r.ratio !== null ? ` · 1:${formatDecimal(r.ratio, 1)} (${r.ratioShots} ${t('analytics_unit_shots', r.ratioShots)})` : '';
    rows.push(html`<div class="bests-row"><span class="bests-lbl">${tHtml('analytics_recipe_recipe')}</span><span class="bests-val">${esc(formatDecimal(r.dose, 1))} g → ${esc(formatDecimal(r.yield, 1))} g${esc(ratioPart)}</span></div>`);
  } else if (r.dose !== null) {
    // #2651: no shot has both dose and yield, so the dose stands alone.
    rows.push(html`<div class="bests-row"><span class="bests-lbl">${tHtml('compare_row_dose')}</span><span class="bests-val">${esc(formatDecimal(r.dose, 1))} g</span></div>`);
  } else if (r.yield !== null) {
    // #2651: no shot has both dose and yield, so the yield stands alone.
    rows.push(html`<div class="bests-row"><span class="bests-lbl">${tHtml('compare_row_yield')}</span><span class="bests-val">${esc(formatDecimal(r.yield, 1))} g</span></div>`);
  }
  if (r.time !== null) {
    rows.push(html`<div class="bests-row"><span class="bests-lbl">${tHtml('analytics_recipe_time')}</span><span class="bests-val">${esc(r.time)} s</span></div>`);
  }
  if (r.grindMin !== null) {
    const label = localDecimal(r.grindMin) + (r.grindMin === r.grindMax ? '' : `–${localDecimal(r.grindMax!)}`);
    rows.push(html`<div class="bests-row"><span class="bests-lbl">${tHtml('analytics_recipe_grind')}</span><span class="bests-val">${esc(label)}</span></div>`);
  }

  const card = document.getElementById('recipeCard');
  if (card) card.style.display = rows.length ? '' : 'none';
  const countEl = document.getElementById('recipeCount');
  if (countEl) countEl.textContent = _counterPeriod();
  el.innerHTML = rows.length ? html`<div class="bests-list">${joinHtml(rows)}</div>` : html``;
}

export function buildProfileChart() {
  // #814: resolved per render, never at module load — the value has to be
  // whatever the ACTIVE theme resolves to right now.
  const C = chartColors();
  const entries = _analyticsReport()?.profiles ?? [];

  const wrap = document.getElementById('profileChartWrap')!;
  const ctx  = _chartCanvas('profileChart');
  if (!ctx) return;
  chartRegistry.dispose('profileBarChart');

  if (entries.length === 0) {
    wrap.innerHTML = html`<p class="empty-note">${tHtml('analytics_no_profiles')}</p>`;
    return;
  }

  wrap.style.height = Math.max(120, entries.length * 36 + 20) + 'px';

  chartRegistry.set('profileBarChart', new Chart(ctx, {
    type: 'bar',
    data: {
      labels:   entries.map(e => { const n = e.name || '—'; return n.length > 20 ? n.slice(0, 19) + '…' : n; }),
      datasets: [{ label: t('analytics_verdict_avg'), data: entries.map(e => e.avgScore),
                   backgroundColor: entries.map(e => _withAlpha(_scoreChartColor(e.avgScore), 0.7)), borderRadius: 4 }]
    },
    options: {
      indexAxis: 'y', responsive: true, maintainAspectRatio: false,
      plugins: {
        legend: { display: false },
        tooltip: { callbacks: { afterLabel: (c: { dataIndex: number }) => {
          const e = entries[c.dataIndex];
          return `${e ? e.shots : 0} ${t('analytics_unit_shots', e ? e.shots : 0)}`;
        } } }
      },
      scales: {
        x: { min: 0, max: 100, ticks: { color: _mutedTickColor(), font: { size: 10 } }, grid: { color: themeColor('--gray-700', '#2b2f33') } },
        y: { ticks: { color: C.tick, font: { size: 11 } }, grid: { display: false } }
      }
    }
  } satisfies ChartConfiguration<'bar'>));
}

// ── Weekday x Hour heatmap ─────────────────────────────────────────────────
// True 7x24 matrix of shot counts, in the same visual language as the
// calendar heatmap above (intensity buckets of the same red). The matrix comes
// from the Go report (#2320), which already honours the machine scope, the
// period and the search.
export function buildWeekdayHourHeatmap() {
  const el = document.getElementById('weekdayHourHeatmap');
  if (!el) return;

  if ((_analyticsReport()?.summary.shots ?? 0) === 0) {
    el.innerHTML = html`<p class="empty-note">${tHtml('analytics_no_time')}</p>`;
    return;
  }

  const matrix = _analyticsReport()?.heatmap ?? [];
  const max = Math.max(1, ...matrix.flat());
  const level = (c: number): number => c === 0 ? 0 : Math.min(4, Math.ceil((c / max) * 4));

  const locale = localeFor(S.currentLang);
  // 2024-01-01 is a Monday — used purely as a reference date to get a
  // locale-correct short weekday name via Intl, same approach the calendar
  // above uses for month labels (no hardcoded weekday translation keys).
  const refMonday = new Date(2024, 0, 1);
  const weekdayLabels = Array.from({ length: 7 }, (_, i) => {
    const d = new Date(refMonday); d.setDate(d.getDate() + i);
    return d.toLocaleDateString(locale, { weekday: 'short' });
  });

  const hourLabels: Html[] = [];
  for (let h = 0; h < 24; h++) hourLabels.push(html`<div class="wh-hourlabel">${esc(h % 3 === 0 ? h : '')}</div>`);
  const dayRows: Html[] = [];
  for (let wd = 0; wd < 7; wd++) {
    const cells: Html[] = [];
    for (let h = 0; h < 24; h++) {
      const c = matrix[wd]?.[h] ?? 0;
      const title = `${weekdayLabels[wd]} ${String(h).padStart(2, '0')}:00 — ${c} ${t('analytics_unit_shots', c)}`;
      cells.push(html`<div class="wh-cell wh-l${esc(level(c))}" title="${esc(title)}"></div>`);
    }
    dayRows.push(html`<div class="wh-row"><div class="wh-label">${esc(weekdayLabels[wd])}</div>${joinHtml(cells)}</div>`);
  }
  el.innerHTML = html`<div class="wh-heatmap"><div class="wh-row wh-header"><div class="wh-label"></div>${joinHtml(hourLabels)}</div>${joinHtml(dayRows)}</div>`;
}
