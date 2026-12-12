import { t, tHtml } from '../../i18n.js';
import { esc, html, joinHtml, scoreClass, scoreColor } from '../../utils.js';
import type { Html } from '../../utils.js';
import { openDetailSheet } from '../../components/detail-sheet.js';
import { shelfBagImage } from '../library/shelf.js';
import type { ShelfBagImageBean } from '../library/shelf.js';
import { loadBeanImageBlobUrl } from '../../bean-image.js';
import { _analyticsReport, _beans, _counterText, _pageFilter } from './shared.js';
import type { SharedBean } from './shared.js';
import type { AnalyticsReport } from '../../api/analytics.js';

// The row the shelf renders: the Go report's bean row (#2320).
type ShelfRow = AnalyticsReport['beans'][number];

// Sort rows for the shelf. Score keeps the server order (the report arrives
// sorted by average score, nulls last, then shot count); shots sorts by count
// with a stable sort, so equal counts keep the server's score order.
export function _sortBeanShelfRows(rows: readonly ShelfRow[], key: 'score' | 'shots'): ShelfRow[] {
  const copy = [...rows];
  if (key === 'shots') copy.sort((a, b) => b.shots - a.shots);
  return copy;
}

// The library bean a shelf row belongs to: by the row's beanId first, else by
// case-insensitive name.
function _matchLibraryBean(row: ShelfRow): SharedBean | null {
  const beans = _beans();
  if (row.beanId !== null) {
    const byId = beans.find(b => b.id === row.beanId);
    if (byId) return byId;
  }
  const name = row.name.toLowerCase();
  return beans.find(b => String(b.name || '').toLowerCase() === name) ?? null;
}

function _shelfImageBean(row: ShelfRow, bean: SharedBean | null): ShelfBagImageBean {
  if (!bean) return { name: row.name };
  return {
    id: typeof bean.id === 'number' ? bean.id : null,
    name: bean.name,
    roaster: typeof bean.roaster === 'string' ? bean.roaster : null,
    image: typeof bean.image === 'string' ? bean.image : null,
    imageSticker: bean.imageSticker === true,
  };
}

const _BEAN_SHELF_LIMIT = 16;
let _beanShelfSort: 'score' | 'shots' = 'score';
let _beanShelfColumnsWired = false;

// The shelf grid is 3 columns on phones and 8 from 900px up. Showing a
// partial last row leaves a lone tile on the second row, so the visible
// shelf carries only complete rows; the rest waits behind "show all".
function _beanShelfColumns(): number {
  return typeof window.matchMedia === 'function' && window.matchMedia('(min-width: 900px)').matches ? 8 : 3;
}

function _beanShelfHeadCount(total: number): number {
  const columns = _beanShelfColumns();
  const cap = Math.min(_BEAN_SHELF_LIMIT, total);
  if (cap < columns) return cap; // fewer beans than one row: show them all
  return Math.floor(cap / columns) * columns;
}

// Re-render when the grid crosses the 900px 3→8 column breakpoint.
function _watchBeanShelfColumns(): void {
  if (_beanShelfColumnsWired || typeof window.matchMedia !== 'function') return;
  _beanShelfColumnsWired = true;
  window.matchMedia('(min-width: 900px)').addEventListener('change', () => buildBeanShelf());
}

// Bean photos need the auth token, so <img src> can't point at the API
// (see bean-image.ts). Load them directly here rather than through
// views/library.ts, whose loadBeanThumbnails would pull in the whole
// Library module (and its lightbox) just to fill these tiles.
function _loadBeanShelfThumbnails(): void {
  document.querySelectorAll<HTMLImageElement>('#beanShelf .lib-shelf-img[data-bean-id]').forEach(img => {
    const id = Number(img.dataset.beanId);
    void loadBeanImageBlobUrl(id).then(url => { if (url) img.src = url; });
  });
}

function _beanShelfTile(row: ShelfRow, rank: number): Html {
  const bean = _matchLibraryBean(row);
  const avg = row.avgScore;
  const score = avg !== null
    ? html`<span class="analytics-shelf-score" style="color:${esc(scoreColor(avg))}">${esc(avg)}</span>`
    : html`<span class="analytics-shelf-score">–</span>`;
  const crema = row.hundreds > 0
    ? html`<span class="analytics-shelf-crema" title="${esc(t('analytics_shelf_perfect'))}"></span>`
    : esc('');
  return html`<button type="button" class="analytics-shelf-tile" data-action="analytics-bean" data-name="${esc(row.name)}">
    <span class="analytics-shelf-rank${esc(rank <= 3 ? ' top' : '')}">${esc(rank)}</span>
    <span class="analytics-shelf-bag">${shelfBagImage(_shelfImageBean(row, bean))}</span>
    <span class="analytics-shelf-name serif-display">${esc(row.name)}</span>
    <span class="analytics-shelf-row2">${score}${crema}</span>
    <span class="analytics-shelf-shots">${esc(row.shots)} ${esc(t('analytics_unit_shots', row.shots))}</span>
  </button>`;
}

export function buildBeanShelf(): void {
  const el = document.getElementById('beanShelf');
  if (!el) return;
  _watchBeanShelfColumns();

  const rows = _sortBeanShelfRows(_analyticsReport()?.beans ?? [], _beanShelfSort);
  const countEl = document.getElementById('beanShelfCount');
  if (countEl) countEl.textContent = rows.length ? _counterText(t('analytics_counter_beans', rows.length)) : '';
  if (!rows.length) {
    // #2424: rows are the period's beans only, so name the period; all time keeps the plain line.
    const days = _pageFilter.days;
    el.innerHTML = days === 0
      ? html`<p class="empty-note">${tHtml('analytics_no_beans')}</p>`
      : html`<p class="empty-note">${esc(t('analytics_no_beans_in', t('analytics_period_days', days)))}</p>`;
    return;
  }

  const total = rows.length;
  const headCount = _beanShelfHeadCount(total);
  const head = rows.slice(0, headCount);
  const rest = rows.slice(headCount);
  el.innerHTML = html`
    <div class="analytics-shelf">${joinHtml(head.map((r, i) => _beanShelfTile(r, i + 1)))}</div>
    ${rest.length ? html`
      <div class="analytics-shelf analytics-shelf-rest" id="beanShelfRest" style="display:none">${joinHtml(rest.map((r, i) => _beanShelfTile(r, headCount + i + 1)))}</div>
      <button type="button" class="analytics-shelf-more" id="beanShelfMore" data-action="expand-bean-shelf">${tHtml('analytics_shelf_show_all', total)}</button>` : esc('')}`;

  _loadBeanShelfThumbnails();
}

export function setBeanShelfSort(key: 'score' | 'shots'): void {
  _beanShelfSort = key;
  document.querySelectorAll<HTMLElement>('[data-action="set-bean-shelf-sort"]').forEach(chip => {
    const on = chip.dataset.sort === key;
    chip.setAttribute('aria-pressed', on ? 'true' : 'false');
  });
  buildBeanShelf();
}

export function expandBeanShelf(): void {
  const rest = document.getElementById('beanShelfRest');
  if (rest) rest.style.display = '';
  document.getElementById('beanShelfMore')?.remove();
}

// Detail sheet for one bean on the shelf: its numbers, its dial-in figure and
// trend — and, when the bean exists in the library, a shortcut to its sheet.
export function openBeanShelfDetail(name: string, anchor: HTMLElement | null): void {
  const row = (_analyticsReport()?.beans ?? []).find(r => r.name === name);
  if (!row) return;
  const bean = _matchLibraryBean(row);
  const line = (lbl: string, val: Html): Html =>
    html`<div class="bests-row"><span class="bests-lbl">${esc(lbl)}</span><span class="bests-val">${val}</span></div>`;

  const parts: Html[] = [line(t('bean_stat_shots'), esc(row.shots))];
  if (row.avgScore !== null) parts.push(line(t('bean_stat_avg'), html`<span class="${esc(scoreClass(row.avgScore))}">${esc(row.avgScore)}</span>`));
  if (row.best !== null) parts.push(line(t('bean_stat_best'), html`<span class="${esc(scoreClass(row.best))}">${esc(row.best)}</span>`));
  if (row.hundreds > 0) parts.push(line(t('analytics_shelf_perfect'), esc(row.hundreds)));
  if (row.avgTime !== null) parts.push(line(t('bean_stat_duration'), esc(`${row.avgTime} s`)));
  if (row.lastGrind != null && row.lastGrind !== '') parts.push(line(t('ann_grind_setting'), esc(String(row.lastGrind))));
  if (row.firstGood !== null) parts.push(line(t('analytics_bean_dialed_in'), tHtml('analytics_bean_dialed_in_at', row.firstGood)));
  if (row.trend !== null) {
    const color = row.trend > 0 ? scoreColor(100) : row.trend < 0 ? scoreColor(0) : 'var(--gray-500)';
    const sign = row.trend > 0 ? '+' : '';
    parts.push(line(t('analytics_bean_rank_trend'), html`<span style="color:${esc(color)}">${esc(`${sign}${row.trend}`)}</span>`));
  }
  if (bean && typeof bean.id === 'number') {
    parts.push(html`<div class="bests-row"><span class="bests-lbl"></span><span class="bests-val"><button type="button" class="bests-link" data-action="open-bean-shelf-in-library" data-id="${esc(bean.id)}">${tHtml('analytics_open_in_library')}</button></span></div>`);
  }

  const roaster = bean && typeof bean.roaster === 'string' ? bean.roaster : '';
  openDetailSheet({
    title: row.name,
    sub: roaster,
    body: html`<div class="detail-rows">${joinHtml(parts)}</div>`,
    anchor,
  });
}
