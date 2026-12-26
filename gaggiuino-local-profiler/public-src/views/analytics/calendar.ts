import { S } from '../../state/index.js';
import { t } from '../../i18n.js';
import { localeFor } from '../../constants.js';
import { esc, formatDate, html, joinHtml, localDateKey, scoreClass } from '../../utils.js';
import type { Html } from '../../utils.js';
import { openDetailSheet } from '../../components/detail-sheet.js';
import type { DetailAnchorPoint } from '../../components/detail-sheet.js';
import type { AnalyticsReport } from '../../api/analytics.js';
import { calcShotScore } from '../shots/utils.js';
import { _analyticsReport, _dateFromKey, _dayKeyNum, _fmtCalendarDay, _keyFromNum } from './shared.js';
import type { ShotRow } from './shared.js';

// The coffee year's data comes from the Go report (#2320); the page only draws
// it, so its day keys follow time.Local like every other figure.
type CalendarReport = AnalyticsReport['calendar'];

export function buildCalendar() {
  // #2214: a new build (period, filter or data change) starts at the newest weeks.
  _calPage = 0;
  _renderCalendar();
}

// One cup per day of a streak, up to a week (inline SVG, accent when filled).
function _cups(n: number): Html {
  const cups: Html[] = [];
  for (let i = 0; i < 7; i++) {
    const cls = i < n ? 'cal-cup filled' : 'cal-cup';
    cups.push(html`<svg class="${esc(cls)}" viewBox="0 0 24 24" aria-hidden="true"><path d="M5 8h11v5a4 4 0 0 1-4 4H9a4 4 0 0 1-4-4z" fill="currentColor"/><path d="M16 9h1.5a2.5 2.5 0 0 1 0 5H16" fill="none" stroke="currentColor" stroke-width="1.8"/></svg>`);
  }
  return html`<span class="cal-cups">${joinHtml(cups)}</span>`;
}

export function _renderStreaks(stats: CalendarReport['stats'], locale: string): Html {
  const longest = stats.longest;
  const longestLbl = longest
    ? t('analytics_streak_longest', _fmtCalendarDay(longest.start, locale), _fmtCalendarDay(longest.end, locale))
    : '';
  const busiestLbl = stats.busiest ? t('analytics_busiest', _fmtCalendarDay(stats.busiest.day, locale)) : '';
  return html`
    <div class="cal-fig cal-fig-current">
      <span class="cal-fig-num">${esc(stats.current)}<span class="cal-fig-unit">${esc(t('analytics_unit_days', stats.current))}</span></span>
      <span class="cal-fig-lbl">${esc(t('analytics_streak_current'))}</span>
      ${_cups(stats.current)}
    </div>
    <div class="cal-fig cal-fig-longest" tabindex="0">
      <span class="cal-fig-num">${esc(longest ? longest.len : 0)}<span class="cal-fig-unit">${esc(t('analytics_unit_days', longest ? longest.len : 0))}</span></span>
      <span class="cal-fig-lbl">${esc(longestLbl)}</span>
      ${_cups(longest ? longest.len : 0)}
    </div>
    <div class="cal-fig cal-fig-busiest">
      <span class="cal-fig-num">${esc(stats.busiest ? stats.busiest.count : 0)}<span class="cal-fig-unit">${esc(t('analytics_unit_shots', stats.busiest ? stats.busiest.count : 0))}</span></span>
      <span class="cal-fig-lbl">${esc(busiestLbl)}</span>
    </div>
    <div class="cal-fig cal-fig-perfect">
      <span class="cal-fig-num">${esc(stats.perfect)}<span class="cal-fig-unit">${esc(t('analytics_unit_shots', stats.perfect))}</span></span>
      <span class="cal-fig-lbl">${esc(t('analytics_perfect', stats.perfectShare))}</span>
    </div>`;
}

// Hover/focus on the longest-streak figure marks the run's cells and dims the
// rest of the grid.
function _wireStreakHover(grid: HTMLElement, figure: HTMLElement, longest: CalendarReport['stats']['longest']): void {
  if (!longest || typeof grid.querySelectorAll !== 'function') return;
  const run = new Set<string>();
  for (let n = _dayKeyNum(longest.start); n <= _dayKeyNum(longest.end); n++) run.add(_keyFromNum(n));
  const paint = (on: boolean): void => {
    for (const cell of Array.from(grid.querySelectorAll<HTMLElement>('.cal-day'))) {
      const day = cell.dataset?.day;
      if (!on) { cell.classList?.remove('in-run'); cell.classList?.remove('cal-dim'); }
      else if (day && run.has(day)) cell.classList?.add('in-run');
      else cell.classList?.add('cal-dim');
    }
  };
  figure.addEventListener('mouseenter', () => paint(true));
  figure.addEventListener('mouseleave', () => paint(false));
  figure.addEventListener('focus', () => paint(true));
  figure.addEventListener('blur', () => paint(false));
}

// #2485: the day sheet's count and mean are the report's, the same the
// calendar cell draws, so the sheet never averages a partial shot list.
export function _calendarDaySub(day: CalendarReport['days'][number] | undefined): string {
  const count = day?.count ?? 0;
  const avg = day?.avgScore ?? null;
  return `${count} ${t('analytics_unit_shots', count)}${avg !== null ? ` · Ø ${avg}` : ''}`;
}

// #2619: the days with shots before and after `day` (the report lists them
// oldest first). The day sheet steps through them with full-size buttons,
// because a year of day cells is too small to hit one reliably.
export function _calendarNeighbours(days: readonly { date: string }[], day: string): { prev: string | null; next: string | null } {
  return {
    prev: days.filter(d => d.date < day).pop()?.date ?? null,
    next: days.find(d => d.date > day)?.date ?? null,
  };
}

function _calendarStepButton(day: string | null, dir: 'prev' | 'next', locale: string): Html {
  if (!day) return html`<span></span>`;
  const date = formatDate(_dateFromKey(day), locale);
  const label = `${t(dir === 'prev' ? 'analytics_day_prev' : 'analytics_day_next')}: ${_fmtCalendarDay(day, locale)}`;
  return html`<button type="button" class="btn btn--quiet" data-action="analytics-day-step" data-day="${esc(day)}" data-dir="${esc(dir)}" aria-label="${esc(label)}" title="${esc(label)}">${dir === 'prev' ? CAL_CHEVRON_EARLIER : esc('')}${esc(date)}${dir === 'next' ? CAL_CHEVRON_LATER : esc('')}</button>`;
}

function _calendarDayContent(day: string): { title: string; body: Html } {
  // The day's figures and shot ids come from the Go report; the rows below
  // are display data read off the loaded shot list.
  const days = _analyticsReport()?.calendar.days ?? [];
  const entry = days.find(d => d.date === day);
  const ids = new Set(entry?.shotIds ?? []);
  const shots = (S.allShots as ShotRow[]).filter(s => ids.has(s.id));
  const locale = localeFor(S.currentLang);
  const rows = shots.map(s => {
    const time = new Date(s.timestamp * 1000).toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' });
    const name = s.annotation?.coffee || s.profile?.name || s.profileName || '';
    const sc = calcShotScore(s);
    const scHtml = sc !== null ? html`<span class="${esc(scoreClass(sc))}">${esc(sc)}</span>` : esc('—');
    return html`<div class="bests-row"><span class="bests-lbl">${esc(time)} · ${esc(name)}</span><span class="bests-val">${scHtml} <button type="button" class="bests-link" data-action="goto-shot" data-id="${esc(s.id)}">→</button></span></div>`;
  });
  const { prev, next } = _calendarNeighbours(days, day);
  return {
    title: formatDate(_dateFromKey(day), locale, 'long'),
    body: html`<p class="detail-sheet-sub">${esc(_calendarDaySub(entry))}</p><div class="detail-rows">${joinHtml(rows)}</div><div class="cal-day-nav">${_calendarStepButton(prev, 'prev', locale)}${_calendarStepButton(next, 'next', locale)}</div>`,
  };
}

export function openCalendarDayDetail(day: string, anchor: HTMLElement | DetailAnchorPoint | null): void {
  openDetailSheet({ ..._calendarDayContent(day), anchor });
}

// Swaps the day inside the open sheet, so it neither slides in again nor jumps
// to another place. The focus stays on the pressed direction, or goes to the
// other one at the end of the history.
export function stepCalendarDay(day: string, dir: string): void {
  const host = document.getElementById('detailSheet');
  const title = host?.querySelector<HTMLElement>('#detailSheetTitle');
  const body = host?.querySelector<HTMLElement>('.detail-sheet-body');
  if (!title || !body) return;
  const content = _calendarDayContent(day);
  title.textContent = content.title;
  body.innerHTML = content.body;
  const buttons = Array.from(body.querySelectorAll<HTMLElement>('.cal-day-nav button'));
  (buttons.find(b => b.dataset.dir === dir) ?? buttons[0])?.focus();
}

// #1490, #2214: below 900 px the coffee year draws 22 weeks at a time, sized to
// fill the wrapper, and a pager steps through the rest of the year, so the grid
// never scrolls sideways on a phone. The grid is max-content, which rules out a
// percentage track size — measure the wrapper and set the cell in px. From
// 900 px up the whole year keeps the stylesheet's fixed cell size.
const CAL_DESKTOP_MIN_WIDTH = 900;
const CAL_PHONE_WEEKS = 22;
// Weekday column + the gap after it + the 21 gaps between the 22 week columns
// + the 12 px (--sp-3) the grid and the month row keep free on the right, so a
// month label that starts in the newest shown week still fits the wrapper.
const CAL_PHONE_GUTTER = 26 + 3 + (CAL_PHONE_WEEKS - 1) * 3 + 12;

const CAL_CHEVRON_EARLIER = html`<svg class="rail-icon" viewBox="0 0 24 24" aria-hidden="true"><path d="m15 18-6-6 6-6"/></svg>`;
const CAL_CHEVRON_LATER = html`<svg class="rail-icon" viewBox="0 0 24 24" aria-hidden="true"><path d="m9 18 6-6-6-6"/></svg>`;

export interface CalendarWindow<T> { weeks: T[]; page: number; pages: number }

// The weeks the grid draws (pure, for the tests). From CAL_DESKTOP_MIN_WIDTH
// up: every week, one page. Below: page 0 is the newest CAL_PHONE_WEEKS weeks,
// page 1 the 22 before them, and so on; the oldest page is the first 22 weeks
// of the range (it may overlap the page after it), so every page is a full
// grid. `page` is clamped to the pages that exist.
export function _calendarWindow<T>(weeks: readonly T[], viewportWidth: number, page: number): CalendarWindow<T> {
  if (viewportWidth < CAL_DESKTOP_MIN_WIDTH) {
    const pages = Math.max(1, Math.ceil(weeks.length / CAL_PHONE_WEEKS));
    const p = Math.min(Math.max(0, Math.trunc(page)), pages - 1);
    const start = Math.max(0, weeks.length - CAL_PHONE_WEEKS * (p + 1));
    return { weeks: weeks.slice(start, start + CAL_PHONE_WEEKS), page: p, pages };
  }
  return { weeks: weeks.slice(), page: 0, pages: 1 };
}

function _sizeCalendarCells(el: HTMLElement): void {
  if (window.innerWidth >= CAL_DESKTOP_MIN_WIDTH) el.style.removeProperty('--cal-cell');
  else el.style.setProperty('--cal-cell', `${Math.max(6, Math.floor((el.clientWidth - CAL_PHONE_GUTTER) / CAL_PHONE_WEEKS))}px`);
}

// Which 22-week page the phone grid shows (0 = the newest weeks).
let _calPage = 0;
// Whether the last render drew the phone range (true) or the whole year
// (false); null before the first render.
let _calPhoneRange: boolean | null = null;

// The pager: one page back (+1, earlier weeks) or forward (-1, later weeks).
// The pressed button gets the focus back after the redraw, or its partner when
// the pressed one is now disabled at the end of the range.
function _stepCalendarPage(delta: 1 | -1): void {
  _calPage += delta;
  _renderCalendar();
  const el = document.getElementById('shotCalendar');
  if (!el || typeof el.querySelector !== 'function') return;
  const pressed = el.querySelector<HTMLButtonElement>(`[data-cal-page="${delta > 0 ? 'earlier' : 'later'}"]`);
  const partner = el.querySelector<HTMLButtonElement>(`[data-cal-page="${delta > 0 ? 'later' : 'earlier'}"]`);
  (pressed && !pressed.disabled ? pressed : partner)?.focus();
}

// A mobile browser's URL bar showing or hiding fires `resize` while the viewer
// is mid-scroll, so re-measure the cells but leave the horizontal position
// alone — snapping back to the newest week there would yank the grid out from
// under them. Only the initial render pins to the newest week.
// Crossing 900 px draws the grid again: phone and desktop show different weeks.
function _onCalendarResize(): void {
  const el = document.getElementById('shotCalendar');
  if (!el) return;
  if ((window.innerWidth < CAL_DESKTOP_MIN_WIDTH) !== _calPhoneRange) { _renderCalendar(); return; }
  _sizeCalendarCells(el);
}

let _calResizeBound = false;
function _bindCalendarResize(): void {
  if (_calResizeBound) return;
  _calResizeBound = true;
  window.addEventListener('resize', _onCalendarResize);
}

// A month label is drawn at the first week column of its month. Short locale
// names ("Mär", "Apr") are wider than one column, so two labels whose months
// start in adjacent columns would draw over each other ("MärApr"). A label is
// kept only when it starts at least this many columns after the previous one.
export const _MONTH_LABEL_MIN_COLUMNS = 3;

export interface MonthLabelStart { col: number; label: string }

// Pick the month labels to draw from the first-week column of each month. A
// label is dropped when it would start fewer than _MONTH_LABEL_MIN_COLUMNS
// columns after the last kept label, but the last visible month always keeps
// its label: when it collides with the label before it, that earlier label
// gives way instead. A dropped month still occupies its columns, so the next
// label keeps its own column and the month runs stay aligned with the grid.
export function _monthLabelsToDraw(starts: MonthLabelStart[]): MonthLabelStart[] {
  const kept: MonthLabelStart[] = [];
  for (const start of starts) {
    const prev = kept[kept.length - 1];
    if (!prev || start.col - prev.col >= _MONTH_LABEL_MIN_COLUMNS) kept.push(start);
  }
  const last = starts[starts.length - 1];
  if (last && kept[kept.length - 1] !== last) {
    let prev = kept[kept.length - 1];
    while (prev && last.col - prev.col < _MONTH_LABEL_MIN_COLUMNS) {
      kept.pop();
      prev = kept[kept.length - 1];
    }
    kept.push(last);
  }
  return kept;
}

export function _renderCalendar() {
  const el = document.getElementById('shotCalendar');
  if (!el) return;

  // #2320: the days come from the Go report (machine-scoped whole history), so
  // the page never derives a local day from a timestamp here again.
  const cal = _analyticsReport()?.calendar;
  if (!cal) return;

  interface DayAgg { count: number; avgScore: number | null; hasPerfect: boolean; }
  const dayMap = new Map<string, DayAgg>();
  for (const d of cal.days) {
    dayMap.set(d.date, { count: d.count, avgScore: d.avgScore, hasPerfect: d.perfect });
  }

  const today = _dateFromKey(cal.today);
  const todayKey = cal.today;

  // Range: Monday on/before the later of (first day, today - 364 days) to the
  // Sunday of the current week.
  const cutoff = new Date(today);
  cutoff.setDate(cutoff.getDate() - 364);
  let rangeStart = cutoff;
  const firstKey = cal.days[0]?.date;
  if (firstKey) {
    const firstDay = _dateFromKey(firstKey);
    if (firstDay > cutoff) rangeStart = firstDay;
  }
  const start = new Date(rangeStart);
  start.setDate(start.getDate() - ((start.getDay() + 6) % 7));
  const end = new Date(today);
  end.setDate(end.getDate() + (6 - ((today.getDay() + 6) % 7)));

  const locale = localeFor(S.currentLang);
  const cls = (c: number): string => c === 0 ? 'cal-0' : c === 1 ? 'cal-1' : c === 2 ? 'cal-2' : c === 3 ? 'cal-3' : 'cal-4';

  interface CalDay { date: Date; key: string; count: number; avg: number | null; hasPerfect: boolean; isFuture: boolean; isToday: boolean; }
  const allWeeks: CalDay[][] = [];
  const cur = new Date(start);
  while (cur <= end) {
    const week: CalDay[] = [];
    for (let d = 0; d < 7; d++) {
      const key = localDateKey(cur);
      const agg = dayMap.get(key);
      const count = agg ? agg.count : 0;
      const avg = agg ? agg.avgScore : null;
      week.push({ date: new Date(cur), key, count, avg, hasPerfect: !!agg?.hasPerfect, isFuture: cur > today, isToday: key === todayKey });
      cur.setDate(cur.getDate() + 1);
    }
    allWeeks.push(week);
  }

  const isPhone = window.innerWidth < CAL_DESKTOP_MIN_WIDTH;
  const shown = _calendarWindow(allWeeks, window.innerWidth, _calPage);
  _calPage = shown.page;
  _calPhoneRange = isPhone;
  const weeks = shown.weeks;

  // #2214: pager above the phone grid, only when there is more than one page.
  let pager: Html = html``;
  if (isPhone && shown.pages > 1) {
    const first = weeks[0]?.[0]?.date;
    const last = weeks[weeks.length - 1]?.filter(d => !d.isFuture).pop()?.date;
    const range = first && last ? `${formatDate(first, locale)} – ${formatDate(last, locale)}` : '';
    const earlier = t('analytics_cal_earlier');
    const later = t('analytics_cal_later');
    pager = html`<div class="cal-pager"><button type="button" class="btn btn--quiet btn--icon" data-cal-page="earlier" aria-label="${esc(earlier)}" title="${esc(earlier)}"${shown.page >= shown.pages - 1 ? html` disabled` : html``}>${CAL_CHEVRON_EARLIER}</button><span class="cal-pager-range" aria-live="polite">${esc(range)}</span><button type="button" class="btn btn--quiet btn--icon" data-cal-page="later" aria-label="${esc(later)}" title="${esc(later)}"${shown.page === 0 ? html` disabled` : html``}>${CAL_CHEVRON_LATER}</button></div>`;
  }

  // Month labels above the first week of each month. Overlapping short names
  // are suppressed (their columns stay reserved by the span).
  const monthRuns: { col: number; span: number; label: string }[] = [];
  let lastMonth = -1;
  for (let w = 0; w < weeks.length; w++) {
    const monday = weeks[w]?.[0];
    if (!monday) continue;
    const label = monday.date.toLocaleDateString(locale, { month: 'short' });
    if (monday.date.getMonth() !== lastMonth) { monthRuns.push({ col: w, span: 1, label }); lastMonth = monday.date.getMonth(); }
    else { const run = monthRuns[monthRuns.length - 1]; if (run) run.span++; }
  }
  const drawnCols = new Set(_monthLabelsToDraw(monthRuns).map(m => m.col));
  const monthItems = monthRuns.map(m => html`<span class="cal-month" style="grid-column: span ${esc(m.span)}">${drawnCols.has(m.col) ? esc(m.label) : esc('')}</span>`);

  // First grid column: Monday/Wednesday/Friday labels; the rest empty.
  const cells: Html[] = [];
  for (let r = 0; r < 7; r++) {
    const label = (r === 0 || r === 2 || r === 4)
      ? new Date(2024, 0, 1 + r).toLocaleDateString(locale, { weekday: 'short' })
      : '';
    cells.push(html`<span class="cal-weekday">${esc(label)}</span>`);
  }

  for (const week of weeks) {
    for (const day of week) {
      if (day.isFuture) { cells.push(html`<span class="cal-day cal-future" aria-hidden="true"></span>`); continue; }
      const classes = ['cal-day', cls(day.count)];
      if (day.hasPerfect) classes.push('cal-crema');
      if (day.isToday) classes.push('cal-today');
      if (day.count > 0) {
        classes.push('cal-day-link');
        const dateStr = formatDate(day.date, locale, 'long');
        const aria = `${dateStr} · ${day.count} ${t('analytics_unit_shots', day.count)}${day.avg !== null ? ` · Ø ${day.avg}` : ''}`;
        cells.push(html`<button type="button" class="${esc(classes.join(' '))}" data-action="analytics-day" data-day="${esc(day.key)}" aria-label="${esc(aria)}"></button>`);
      } else {
        cells.push(html`<span class="${esc(classes.join(' '))}" aria-hidden="true"></span>`);
      }
    }
  }

  el.innerHTML = html`${pager}<div class="cal-months">${joinHtml(monthItems)}</div><div class="cal-grid">${joinHtml(cells)}</div>`;
  // The grid's innerHTML is replaced on every render, so these listeners never stack.
  if (typeof el.querySelectorAll === 'function') {
    for (const btn of Array.from(el.querySelectorAll<HTMLButtonElement>('[data-cal-page]'))) {
      btn.onclick = () => { _stepCalendarPage(btn.dataset.calPage === 'earlier' ? 1 : -1); };
    }
  }
  // Size the phone cells to the wrapper, then pin to the newest week. Only this
  // initial render scrolls; resize keeps whatever position the viewer has.
  _bindCalendarResize();
  _sizeCalendarCells(el);
  el.scrollLeft = el.scrollWidth;

  const streaksEl = document.getElementById('calStreaks');
  if (streaksEl) {
    const stats = cal.stats;
    streaksEl.innerHTML = _renderStreaks(stats, locale);
    const fig = typeof streaksEl.querySelector === 'function' ? streaksEl.querySelector<HTMLElement>('.cal-fig-longest') : null;
    if (fig) _wireStreakHover(el, fig, stats.longest);
  }
}
