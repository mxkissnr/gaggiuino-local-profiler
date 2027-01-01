import { S } from '../state/index.js';
import { t, tHtml } from '../i18n.js';
import { localeFor } from '../constants.js';
import { esc, html, joinHtml, scoreClass, formatTimeLabel, groupShotsByDay, formatDecimal } from '../utils.js';
import type { Html, ShotGroup } from '../utils.js';
import { STAR_ICON_SVG , SNOWFLAKE_ICON_SVG, CLOSE_ICON_SVG} from '../icons.js';
import { calcShotScore, resolveBeanForAnnotation } from '../views/shots/utils.js';
import { beanLabel, beanMix } from '../shared/bean-mix.js';
import type { BeanMixPartInput } from '../shared/bean-mix.js';
import type { ShotMeta } from '../state/index.js';
import { safeLocalStorage } from '../storage.js';
import { newestUnratedShotId, quickRatingHtml } from './quick-rating.js';
import { syncRoute } from './route.js';

// state/index.ts types shot rows as metadata-only `ShotMeta` with an index
// signature; these local aliases name the fields the sidebar actually reads.
interface ShotAnnotation {
  dose?: string | number | null;
  coffee?: string | null;
  grinder?: string | null;
  rating?: number | null;
  notes?: string | null;
  grindSetting?: string | null;
  frozenPortionId?: number | null;
  beanMix?: readonly BeanMixPartInput[] | null;
}

interface SidebarShot extends ShotMeta {
  profile?: { name?: string | null } | null;
  profileName?: string | null;
  duration?: number | null;
  // #2278: set by GET /api/shots for a shot stamped before 2020 (machine
  // clock not set); the list shows "Date unknown" instead of its time.
  dateUnknown?: boolean;
  // #2272: set by GET /api/shots for a shot under 8 s (it has no score).
  aborted?: boolean;
  // The machine's own shot number; the list id is a global one (#2315).
  nativeId?: number | null;
  annotation?: ShotAnnotation | null;
}

// These are imported lazily via window to avoid circular dependencies
// updateView is on window, calcShotScore/getShotData are set from shots.ts

// #969: a collapsed month group appends an empty body and stashes its shot
// list here; toggleMonthGroup() drains its entry on first expand.
// Module-level rather than on the DOM node because a dataset can't hold
// objects.
const _pendingMonthShots = new Map<string, SidebarShot[]>();

// #2656: the list is built from the shots that match the current search and
// bean filter, at most CHUNK_SIZE rows at a time. `_rowsToCome` holds the ids
// of the rows still to build, so buildShotRow() can tell whether a shot is in
// the current list and can be reached without building a collapsed month.
const CHUNK_SIZE = 100;
let _listEl: HTMLElement | null = null;
let _listIterator: Generator<number, void, void> | null = null;
let _listObserver: IntersectionObserver | null = null;
let _listSentinel: HTMLElement | null = null;
const _rowsToCome = new Set<number>();
let _monthKeyByShotId = new Map<number, string>();
let _reachedMonths = new Set<string>();
let _builtRowCount = 0;

function starRepeat(n: number): Html {
  return joinHtml(Array.from({ length: n }, () => STAR_ICON_SVG));
}

// #2226: the newest shot, while it has no rating, carries the quick rating
// strip; renderSidebar() picks it once per render, _buildShotWrapper() (also
// used for lazily built month groups) reads it.
let _quickRateShotId: number | null = null;

// #2152: a day group is headed by the shared section title with a counter of
// its shots; a search builds the groups from matching shots only, so the
// counter is the size of the day group. #2278 heads the date-unknown shots
// the same way.
function _daySeparator(key: string, label: string, count: number): HTMLElement {
  const sep = document.createElement('div');
  sep.className = 'section-title day-sep';
  sep.dataset.dayKey = key;
  sep.textContent = label;
  const counter = document.createElement('span');
  counter.className = 'section-title__count';
  counter.textContent = String(count);
  sep.appendChild(counter);
  return sep;
}

function _stopList(): void {
  _listObserver?.disconnect();
  _listObserver = null;
  _listSentinel?.remove();
  _listSentinel = null;
  _listIterator = null;
  _rowsToCome.clear();
}

function _finishList(): void {
  if (_listObserver && _listSentinel) _listObserver.unobserve(_listSentinel);
  _listObserver?.disconnect();
  _listObserver = null;
  _listSentinel?.remove();
  _listSentinel = null;
  _listIterator = null;
  _rowsToCome.clear();
}

function _advanceChunk(limit: number): void {
  if (!_listIterator) return;
  const observer = _listObserver;
  const sentinel = _listSentinel;
  const el = _listEl;
  if (sentinel) {
    observer?.unobserve(sentinel);
    sentinel.remove();
  }
  for (let i = 0; i < limit; i++) {
    if (!_listIterator) break;
    const next = _listIterator.next();
    if (next.done) { _listIterator = null; break; }
    _rowsToCome.delete(next.value);
    _builtRowCount++;
  }
  if (!_listIterator) { _finishList(); return; }
  if (observer && sentinel && el) {
    el.appendChild(sentinel);
    observer.observe(sentinel);
  }
}

function _startObserver(): void {
  if (!_listEl || !_listIterator) return;
  if (typeof IntersectionObserver === 'undefined') {
    while (_listIterator) _advanceChunk(CHUNK_SIZE);
    return;
  }
  const sentinel = document.createElement('div');
  sentinel.setAttribute('aria-hidden', 'true');
  sentinel.style.height = '1px';
  _listEl.appendChild(sentinel);
  const observer = new IntersectionObserver(entries => {
    if (observer !== _listObserver) return;
    if (!entries.some(e => e.isIntersecting)) return;
    _advanceChunk(CHUNK_SIZE);
  });
  _listObserver = observer;
  _listSentinel = sentinel;
  observer.observe(sentinel);
}

function* _walkShotList(
  el: HTMLElement,
  flatShots: SidebarShot[] | null,
  groups: ShotGroup<SidebarShot>[] | null,
  undated: SidebarShot[],
  filtering: boolean,
): Generator<number, void, void> {
  if (groups === null) {
    for (const shot of flatShots ?? []) {
      el.appendChild(_buildShotWrapper(shot));
      yield shot.id;
    }
    return;
  }
  for (const group of groups) {
    if (group.tier === 'month') {
      // #439: month-tier groups collapse behind a clickable header,
      // restoring the pre-#399 accordion — collapsed by default unless this
      // session already expanded it (S._expandedMonths survives re-renders
      // but resets on a fresh page load). While a search or bean filter is
      // active every month group is open.
      const expanded = filtering || S._expandedMonths.has(group.key);
      const header = document.createElement('button');
      header.type = 'button';
      header.className = 'sidebar-month-header';
      header.dataset.action = 'toggle-month-group';
      header.dataset.id = group.key;
      header.textContent = `${expanded ? '▾' : '▸'} ${group.label}`;
      el.appendChild(header);

      const body = document.createElement('div');
      body.className = 'sidebar-month-body';
      body.id = `monthGroup-${group.key}`;
      body.style.display = expanded ? '' : 'none';
      el.appendChild(body);
      _reachedMonths.add(group.key);
      // #969: only an expanded month builds its rows — a collapsed one appends
      // an empty body and stashes its shots, then builds on first expand, so a
      // long history never builds wrappers it isn't showing.
      if (expanded) {
        for (const shot of group.shots) {
          body.appendChild(_buildShotWrapper(shot));
          yield shot.id;
        }
      } else {
        _pendingMonthShots.set(group.key, group.shots);
      }
    } else {
      el.appendChild(_daySeparator(group.key, group.label, group.shots.length));
      for (const shot of group.shots) {
        el.appendChild(_buildShotWrapper(shot));
        yield shot.id;
      }
    }
  }
  if (undated.length) {
    el.appendChild(_daySeparator('unknown', t('shot_date_unknown'), undated.length));
    for (const shot of undated) {
      el.appendChild(_buildShotWrapper(shot));
      yield shot.id;
    }
  }
}

function _renderShotList(reset: boolean): void {
  const previousBuilt = _builtRowCount;
  _stopList();
  const el = document.getElementById('shots');
  if (!el) return;
  _pendingMonthShots.clear();
  _reachedMonths = new Set();
  _monthKeyByShotId = new Map();
  _builtRowCount = 0;
  _listEl = el;
  el.innerHTML = html``;
  if (reset) el.scrollTop = 0;

  const q = S.currentFilter.trim().toLowerCase();
  const shots = sortedShots().filter(shot => shotMatchesFilter(shot, q));
  const filtering = !!q || !!S.beanFilter;

  // #2675: say why the list is empty instead of leaving it blank.
  if (filtering && !shots.length && S.shots.length) {
    el.innerHTML = html`<div class="shots-no-match"><p class="empty-note">${tHtml('shots_no_match')}</p><button type="button" class="btn btn--quiet" data-action="clear-shot-filter">${tHtml('bean_filter_clear')}</button></div>`;
    return;
  }

  let flatShots: SidebarShot[] | null = null;
  let groups: ShotGroup<SidebarShot>[] | null = null;
  let undated: SidebarShot[] = [];
  if (S.currentSort !== 'newest') {
    flatShots = shots;
    for (const shot of shots) _rowsToCome.add(shot.id);
  } else {
    const locale = localeFor(S.currentLang);
    const formatRecent = (d: Date): string => d.toLocaleDateString(locale, { weekday: 'long', day: '2-digit', month: '2-digit' });
    const formatOlder = (d: Date): string => d.toLocaleDateString(locale, { month: 'long', year: 'numeric' });
    // #2278: a shot the server marks dateUnknown (machine clock not set) has
    // no real day; it goes under its own header after every dated group
    // instead of into a "January 1970" month.
    undated = shots.filter(shot => shot.dateUnknown === true);
    const dated = undated.length ? shots.filter(shot => shot.dateUnknown !== true) : shots;
    groups = groupShotsByDay(dated, new Date(), t('day_today'), t('day_yesterday'), formatRecent, formatOlder);
    for (const group of groups) {
      if (group.tier === 'month') {
        const expanded = filtering || S._expandedMonths.has(group.key);
        for (const shot of group.shots) {
          _monthKeyByShotId.set(shot.id, group.key);
          if (expanded) _rowsToCome.add(shot.id);
        }
      } else {
        for (const shot of group.shots) _rowsToCome.add(shot.id);
      }
    }
    for (const shot of undated) _rowsToCome.add(shot.id);
  }

  _listIterator = _walkShotList(el, flatShots, groups, undated, filtering);
  const target = reset ? CHUNK_SIZE : Math.max(CHUNK_SIZE, previousBuilt);
  while (_listIterator && _builtRowCount < target) _advanceChunk(CHUNK_SIZE);
  if (_listIterator) _startObserver();
}

export function renderSidebar(reset = false): void {
  updateFlapCounter(S.shots.length);
  _quickRateShotId = newestUnratedShotId(S.shots);
  _renderShotList(reset);
  updateSidebarHighlighting();
  updateBeanFilterIndicator();
}

function _buildShotWrapper(shot: SidebarShot): HTMLElement {
    const wrapper = document.createElement('div');
    wrapper.className = 'shot-wrapper';
    wrapper.id = `wrapper-${shot.id}`;
    if (shot.id === S.primaryShotId) wrapper.classList.add('active');
    if (shot.id === S.compareShotId) wrapper.classList.add('compare-active');

    const divShot = document.createElement('div');
    divShot.className = 'shot';

    const date = new Date(shot.timestamp * 1000);
    const profileName = shot.profile?.name || shot.profileName || 'Unknown Profile';
    const ann = shot.annotation || {};

    // #412: rich 3-line card (partial revert of #399's flattened 2-line
    // row) — line 1 is name + right-aligned score (+ machine badge), line 2
    // is coffee + dose, line 3 is star rating + grinder + time-of-day. The
    // date itself now lives in the day-separator header above the group
    // (renderSidebar()), not per-row.
    // #957: the row badge uses the server-computed score straight off the
    // metadata row — no curve fetch, list rows never carry datapoints.
    const sc   = calcShotScore(shot);
    // #2272: an aborted shot has no score; the server marks it and the row
    // shows that mark in the score's place.
    const scoreHtml = sc !== null && sc !== undefined
      ? html`<span class="sidebar-score ${esc(scoreClass(sc))}">${esc(sc)}</span>`
      : shot.aborted === true
        ? html`<span class="badge">${tHtml('shot_aborted')}</span>`
        : html``;

      const dose = parseFloat(String(ann.dose ?? ''));
    const durLabel = shot.duration ? formatTimeLabel(shot.duration / 10) : null;
    // #1837: a mixed shot lists every bean it used ("A + B") instead of only
    // its primary one; a single-bean shot keeps its plain coffee name.
    const line2 = [beanLabel(ann) || null, dose ? `${formatDecimal(dose, 1)} g` : null].filter(Boolean).join(' · ') || durLabel || '';
    // #502: which frozen-portion batch (if any) this shot's dose came from —
    // an explicit annotation-panel choice, shown at a glance in the list too.
    const frozenBadge = ann.frozenPortionId ? html`<span class="shot-frozen-icon" title="${esc(t('ann_frozen_portion'))}">${SNOWFLAKE_ICON_SVG}</span>` : html``;

      const rating = parseInt(String(ann.rating ?? '')) || 0;
    const starsHtml = rating > 0
      ? html`<span class="stars">${starRepeat(rating)}<span class="off">${starRepeat(5 - rating)}</span></span>`
      : html``;
    const timeLabel = date.toLocaleTimeString(localeFor(S.currentLang), { hour: '2-digit', minute: '2-digit' });
    // #2278: a date-unknown shot shows the badge instead of a time of day
    // that only says when the unset machine clock started.
    const timeHtml = shot.dateUnknown === true
      ? html`<span class="badge">${tHtml('shot_date_unknown')}</span>`
      : html`<span class="shot-time">${esc(timeLabel)}</span>`;
    // #838: grind setting moves into its own compact badge next to the score
    // (line 1) so it's visible at a glance without opening the shot — the
    // grinder name itself is relegated to the badge's title tooltip, since
    // it changes far less often than the grind setting does.
    const grindBadgeHtml = ann.grindSetting
      ? html`<span class="badge"${ann.grinder ? html` title="${esc(ann.grinder)}"` : html``}>${esc(ann.grindSetting)}</span>`
      : html``;

    // Multi-machine badge (#325): only shown in "all machines" mode with
    // more than one machine registered — a machine-scoped list already
    // implies every visible shot is from that machine, so the badge would
    // be redundant noise there.
    const machineRec = S.machines.find(m => m.id === shot.machineId) as { name?: string } | undefined;
    const machineBadge = ((S.machines?.length ?? 0) > 1 && S.activeMachineId === 'all' && shot.machineId != null)
      ? html`<span class="badge">${esc(machineRec?.name || '?')}</span>` : html``;
    // #816: the bean-photo/avatar circle (.shot-thumb) is gone — the
    // prototype's rail-item mockup is text-only, no image or colored circle
    // (Border-Diät extends to photos, not just boxes). The photo itself is
    // still viewable from the annotation panel (shots/annotation.ts), which
    // is a separate, unrelated element.
    divShot.innerHTML = html`
      <div class="shot-row">
        <div class="shot-text">
          <div class="shot-line1">
            <span class="shot-line1-name"><span class="profile-name-sidebar">${esc(profileName)}</span></span>
            ${grindBadgeHtml}${scoreHtml}
          </div>
          <div class="shot-line2">${frozenBadge}${esc(line2)}</div>
          <div class="shot-line3">${starsHtml}${machineBadge}${timeHtml}</div>
        </div>
      </div>
    `;

    divShot.onclick = e => {
      if (e.ctrlKey || e.metaKey) { toggleCompare(shot.id); }
      else {
        // #430: flush a pending annotation edit on the shot being switched
        // away from before its DOM fields get overwritten by the new shot.
        if (S.primaryShotId !== shot.id && window.flushAutoSave) window.flushAutoSave();
        S.primaryShotId = shot.id; S.compareShotId = null;
        safeLocalStorage.setItem('glp_primaryShotId', String(shot.id));
        safeLocalStorage.removeItem('glp_compareShotId');
        updateSidebarHighlighting();
        if (S.currentMode !== 'shots' && window.switchMode) window.switchMode('shots');
        // #410/#461: on mobile the shot list is only ever reached via the
        // burger drawer overlay — tapping a shot here just makes sure the
        // full-screen detail view (#shots-view) is showing underneath.
        if (window.innerWidth <= 768) {
          updateMobileShotSidebarVisibility();
          setTimeout(() => { if (window.updateView) window.updateView(); }, 50);
        } else {
          // #2115: a pick from the list itself keeps the list open — it is the
          // control used to browse shot after shot, so folding it away after
          // every click would hide the very rows the user is comparing. The
          // detail panel still re-lays out at the list's width. Only
          // goToShot() (a shot opened from a link elsewhere) folds it away,
          // and the collapse button in the list header stays available.
          if (window.updateView) window.updateView();
        }
      }
    };

    const btnCmp = document.createElement('button');
    btnCmp.type = 'button';
    // #2095: compare stays on until it is switched off, so it is a chip.
    btnCmp.className = 'chip shot-compare';
    btnCmp.dataset.shotId = String(shot.id);
    btnCmp.innerHTML = html`⇄`;
    btnCmp.title = t('btn_compare_tooltip');
    btnCmp.setAttribute('aria-pressed', String(shot.id === S.compareShotId));
    // #2420: the glyph alone gave every row the same name; the label names the
    // shot by the number its detail page shows.
    btnCmp.ariaLabel = t('shot_compare_with', shot.nativeId ?? shot.id);
    btnCmp.onclick = e => { e.stopPropagation(); toggleCompare(shot.id); };

    const btnDel = document.createElement('button');
    btnDel.type = 'button';
    btnDel.className = 'btn btn--quiet btn--icon';
    btnDel.innerHTML = html`<svg viewBox="0 0 24 24" fill="currentColor" width="16" height="16" aria-hidden="true"><path d="M6,19A2,2 0 0,0 8,21H16A2,2 0 0,0 18,19V7H6V19M8,9H10V19H8V9M14,9H16V19H14V9M15.5,4L14.5,3H9.5L8.5,4H5V6H19V4H15.5Z"/></svg>`;
    btnDel.title = t('btn_delete_tooltip');
    btnDel.onclick = e => { e.stopPropagation(); if (window.trashShot) window.trashShot(shot.id); };

    wrapper.appendChild(divShot);
    wrapper.appendChild(btnCmp);
    wrapper.appendChild(btnDel);
    // #2226: outside .shot, so a tap in the strip never opens the shot.
    if (shot.id === _quickRateShotId) {
      const rate = document.createElement('div');
      rate.className = 'shot-quick-rating';
      rate.innerHTML = quickRatingHtml(shot, false);
      wrapper.classList.add('shot-wrapper--rate');
      wrapper.appendChild(rate);
    }
    return wrapper;
}

// #439: restores the pre-#399 month-accordion toggle — flips the body's
// display and the header's chevron, and tracks expanded state in the
// in-memory S._expandedMonths Set so it survives renderSidebar() re-renders
// within the session (never persisted to localStorage).
export function toggleMonthGroup(key: string): void {
  const body = document.getElementById(`monthGroup-${key}`);
  const btn = document.querySelector(`[data-action="toggle-month-group"][data-id="${key}"]`);
  if (!body) return;
  const willExpand = body.style.display === 'none';
  // #969: a collapsed month's rows are built lazily — materialise the stashed
  // shots the first time it opens, then drop the stash. Subsequent toggles
  // just flip display, as before.
  const pending = willExpand ? _pendingMonthShots.get(key) : undefined;
  if (pending) {
    pending.forEach(shot => body.appendChild(_buildShotWrapper(shot)));
    _builtRowCount += pending.length;
    _pendingMonthShots.delete(key);
  }
  body.style.display = willExpand ? '' : 'none';
  if (btn) btn.textContent = `${willExpand ? '▾' : '▸'} ${btn.textContent.replace(/^[▾▸]\s*/, '')}`;
  if (willExpand) S._expandedMonths.add(key); else S._expandedMonths.delete(key);
}

function _advanceUntilMonth(key: string): void {
  while (_listIterator && !_reachedMonths.has(key)) _advanceChunk(CHUNK_SIZE);
}

export function buildShotRow(id: number): void {
  if (!_rowsToCome.has(id)) return;
  while (_listIterator && _rowsToCome.has(id)) _advanceChunk(CHUNK_SIZE);
}

// #2621: opens the month the shot is in, so its row exists and can be seen.
export function revealShotMonth(id: number | null): void {
  if (id === null) return;
  const key = _monthKeyByShotId.get(id);
  if (key !== undefined) {
    _advanceUntilMonth(key);
    if (_pendingMonthShots.has(key)) { toggleMonthGroup(key); return; }
  }
  buildShotRow(id);
}

// Opens a comparison with shot B (null, or the open shot itself, ends it):
// state, stored choice, list marks and the page. The router calls it for a
// comparison address (#2487), toggleCompare for a click.
export function showCompareShot(id: number | null): void {
  S.compareShotId = id !== null && id !== S.primaryShotId ? id : null;
  if (S.compareShotId) safeLocalStorage.setItem('glp_compareShotId', String(S.compareShotId));
  else safeLocalStorage.removeItem('glp_compareShotId');
  updateSidebarHighlighting();
  if (window.updateView) window.updateView();
}

export function toggleCompare(id: number): void {
  if (S.primaryShotId === id) return;
  showCompareShot(S.compareShotId === id ? null : id);
}

export function updateSidebarHighlighting(): void {
  document.querySelectorAll('.shot-wrapper').forEach(x => {
    x.classList.remove('active', 'compare-active');
    const id = parseInt(x.id.replace('wrapper-', ''));
    if (id === S.primaryShotId) x.classList.add('active');
    if (id === S.compareShotId) x.classList.add('compare-active');
  });
  document.querySelectorAll<HTMLElement>('.shot-compare').forEach(btn => {
    btn.setAttribute('aria-pressed', String(Number(btn.dataset.shotId) === S.compareShotId));
  });
  // #2275: every change of the open shot passes here, so the address follows
  // it (the same view only rewrites the current history entry).
  syncRoute();
}

// Bean filter (shot history) — set via a bean click in the Library view
// (library.ts filterShotsByBean()). Structured, ANDed with the free-text
// search below rather than replacing it, mirroring how the machine filter
// (filterShotsByMachine, state/index.ts) sits alongside search instead of
// competing with it. Indicator lives in the sidebar's search area.
export function setBeanFilter(id: number, name: string): void {
  S.beanFilter = { id, name };
  updateBeanFilterIndicator();
  filterShots(S.currentFilter);
}

export function clearBeanFilter(): void {
  S.beanFilter = null;
  updateBeanFilterIndicator();
  filterShots(S.currentFilter);
}

// #2675: the empty list's button clears the search text and the bean filter.
export function clearShotFilter(): void {
  const search = document.getElementById('shotSearch') as HTMLInputElement | null;
  if (search) { search.value = ''; search.focus(); }
  S.currentFilter = '';
  clearBeanFilter();
}

function updateBeanFilterIndicator(): void {
  const el = document.getElementById('beanFilterIndicator');
  if (!el) return;
  if (!S.beanFilter) { el.style.display = 'none'; el.innerHTML = html``; return; }
  el.style.display = '';
  el.innerHTML = html`<span class="bean-filter-label">${tHtml('bean_filter_active', esc(S.beanFilter.name))}</span><button type="button" class="bean-filter-clear" data-action="clear-bean-filter" title="${tHtml('bean_filter_clear')}">${CLOSE_ICON_SVG}</button>`;
}

function shotMatchesBeanFilter(shot: SidebarShot): boolean {
  if (!S.beanFilter) return true;
  const filter = S.beanFilter;
  // #1837: a mixed shot was pulled from every one of its beans, so it matches
  // the filter through any part — resolved by beanId first, then by the name
  // recorded on that part.
  const parts = beanMix(shot.annotation);
  if (parts) {
    return parts.some(part => {
      const partBean = resolveBeanForAnnotation(part, S.coffeeLibrary?.beans);
      if (partBean) return partBean.id === filter.id;
      return part.coffee.toLowerCase() === filter.name.toLowerCase();
    });
  }
  const resolved = resolveBeanForAnnotation(shot.annotation, S.coffeeLibrary?.beans);
  if (resolved) return resolved.id === filter.id;
  // No library bean resolves for this shot (predates beanId, or its bean
  // was since deleted/renamed) — fall back to the raw annotated name so a
  // filter set from a still-existing bean can still match its own history.
  return (shot.annotation?.coffee || '').toLowerCase() === filter.name.toLowerCase();
}

function shotMatchesQuery(shot: SidebarShot, q: string): boolean {
  if (!q) return true;
  const ann = shot.annotation || {};
  // #1837: a search matches any bean of a mixed shot, not just its primary one.
  const partNames = (beanMix(ann) || []).map(p => p.coffee);
  const haystack = [
    shot.profile?.name || shot.profileName || '',
    ann.coffee || '',
    ...partNames,
    ann.grinder || '',
    ann.notes || ''
  ].join(' ').toLowerCase();
  return haystack.includes(q);
}

function shotMatchesFilter(shot: SidebarShot, q: string): boolean {
  return shotMatchesQuery(shot, q) && shotMatchesBeanFilter(shot);
}

// #2656: a search or bean filter rebuilds the list from the matching shots,
// starting with the first 100 rows at the top. With no shots loaded the list
// is left alone, so a loading or error message stays.
export function filterShots(query: string): void {
  S.currentFilter = query;
  if (!S.shots.length) return;
  _renderShotList(true);
}

export function setSortMode(mode: string): void {
  if (S.currentSort === mode) {
    S.sortAsc = !S.sortAsc;
  } else {
    S.currentSort = mode;
    S.sortAsc = false;
  }
  const arrow = S.sortAsc ? ' ↑' : ' ↓';
  const labels: Record<string, Html> = { newest: tHtml('sort_newest'), score: tHtml('sort_score'), rating: html`${STAR_ICON_SVG} ${tHtml('sort_rating')}`, duration: tHtml('sort_duration') };
  const map: Record<string, string> = { newest: 'sortNewest', score: 'sortScore', rating: 'sortRating', duration: 'sortDur' };
  // #2093: the chosen sort is pressed through aria-pressed only.
  for (const [key, id] of Object.entries(map)) {
    document.getElementById(id)?.setAttribute('aria-pressed', String(key === mode));
  }
  const domId = map[mode];
  const activeBtn = domId ? document.getElementById(domId) : null;
  if (activeBtn) activeBtn.innerHTML = html`${labels[mode] || esc(mode)}${esc(arrow)}`;
  renderSidebar(true);
}

export function sortedShots(): SidebarShot[] {
  const list = [...S.shots] as SidebarShot[];
  const dir = S.sortAsc ? 1 : -1;
  if (S.currentSort === 'newest')
    return S.sortAsc ? list : list.reverse();
  if (S.currentSort === 'score')
    return list.sort((a, b) => dir * (
      (calcShotScore(a) ?? -1) -
      (calcShotScore(b) ?? -1)
    ));
  if (S.currentSort === 'rating')
    return list.sort((a, b) => dir * ((a.annotation?.rating || 0) - (b.annotation?.rating || 0)));
  if (S.currentSort === 'duration')
    return list.sort((a, b) => dir * ((a.duration || 0) - (b.duration || 0)));
  return list.reverse();
}

// ── Shot count (#823: flattened from the old split-flap odometer to plain
// text) ─────────────────────────────────────────────────────────────────
// #333 originally guarded against a startup race between loadData() and
// loadMachines() clobbering the count back to zero: the flap animation
// deferred its flip by a timeout, so a stale "0" call whose deferred flip
// fired *after* the real count arrived could overwrite it, and a tracked
// timeout let the later call cancel and win instead. That guard is dropped
// here on purpose, not silently: a plain textContent write is synchronous
// and unconditional, so whichever call runs last always wins — the same
// property the guard existed to simulate for the flap animation.
export function updateFlapCounter(count: number): void {
  const el = document.getElementById('flapDigits');
  if (!el) return;
  el.textContent = String(count).padStart(Math.max(String(count).length, 4), '0');
}

// ── Desktop sidebar collapse ──────────────────────────────────────────────
// #2056: one state for the desktop list on the Shots page, the existing
// `desktop-collapsed` class, never stored. switchMode() opens it on every page
// switch (entering Shots shows the list; other pages hide #sidebar anyway, see
// updateMobileShotSidebarVisibility()), and #2115: only goToShot() (a shot
// opened from a link elsewhere) folds it away — a pick inside the list keeps
// it open, and the collapse button in the list header still folds it by hand.
export function setDesktopSidebarCollapsed(collapsed: boolean): void {
  document.getElementById('sidebar')?.classList.toggle('desktop-collapsed', collapsed);
  document.getElementById('expandSidebarBtn')?.classList.toggle('visible', collapsed);
}

export function toggleDesktopSidebar(): void {
  const collapsed = !document.getElementById('sidebar')?.classList.contains('desktop-collapsed');
  setDesktopSidebarCollapsed(collapsed);
  if (!collapsed) setTimeout(() => { if (window.updateView) window.updateView(); }, 320);
}

// ── Mobile shot list / detail (#410, #461) ────────────────────────────────
// On mobile, the Shots tab always shows the shot detail (#shots-view) full
// screen — the shot list (#sidebar) is reachable only via the burger drawer
// overlay (#425, openShotDrawer()/closeShotDrawer() below), not as a second
// full-screen alternate. On desktop the list sits next to the shot detail on
// the Shots page only and is hidden on every other page (#2056).
export function updateMobileShotSidebarVisibility() {
  const sidebar = document.getElementById('sidebar');
  const shotsView = document.getElementById('shots-view');
  if (!sidebar) return;
  // This function is the single authority for what mobile should show for
  // the current mode — any leftover burger-drawer overlay state (#425) is
  // stale the moment mode changes, so drop it instantly rather than
  // waiting for its own close animation.
  if (sidebar.classList.contains('sidebar-drawer-mode')) {
    sidebar.classList.remove('sidebar-drawer-mode', 'sidebar-drawer-open');
    document.getElementById('sidebar-drawer-backdrop')?.classList.remove('visible');
    document.getElementById('mobileDrawerBtn')?.setAttribute('aria-expanded', 'false');
  }
  if (window.innerWidth > 768) {
    // Desktop: clear any mobile-only inline override so the normal flex
    // column layout (set purely via CSS) applies again, e.g. after a
    // window resize back up past the breakpoint. #shots-view's own display
    // is switchMode()'s responsibility on desktop (mode === 'shots' or not).
    // #2056: every page except Shots hides the list and gets the full width.
    sidebar.style.display = S.currentMode === 'shots' ? '' : 'none';
    return;
  }
  const inShotsMode = S.currentMode === 'shots';
  sidebar.style.display = 'none';
  // #410: mode.ts already set #shots-view to display:flex for mode==='shots'
  // (side-by-side with the sidebar on desktop) — on mobile it's the only
  // full-screen view for the Shots tab, so make sure it's shown.
  if (shotsView && inShotsMode) shotsView.style.display = 'flex';
}

// ── Mobile burger drawer (#425) ───────────────────────────────────────────
// Additive access path to the shot list from any view/mode on mobile — the
// bottom-nav-driven Shots-primary-screen flow above is untouched by this;
// the drawer just layers #sidebar on top as an overlay with a backdrop,
// then hands back to updateMobileShotSidebarVisibility() once fully closed
// so whatever the current mode/subview would normally show resumes.
let _drawerTouchStartX: number | null = null;

export function openShotDrawer(): void {
  const sidebar = document.getElementById('sidebar');
  const backdrop = document.getElementById('sidebar-drawer-backdrop');
  const btn = document.getElementById('mobileDrawerBtn');
  if (!sidebar || window.innerWidth > 768) return;
  // #446: the drawer used to just toggle visibility, trusting the 30s
  // status.ts poll to keep S.shots fresh — but that poll can lag or get
  // throttled while the tab is backgrounded, so a shot finished just before
  // opening the drawer could be missing. Refresh on open instead of waiting.
  if (window.loadData) void window.loadData();
  sidebar.classList.add('sidebar-drawer-mode');
  sidebar.style.display = 'flex';
  backdrop?.classList.add('visible');
  btn?.setAttribute('aria-expanded', 'true');
  // Force layout before adding the open class so the transform transition
  // actually plays instead of starting already-open.
  requestAnimationFrame(() => sidebar.classList.add('sidebar-drawer-open'));
}

export function closeShotDrawer(): void {
  const sidebar = document.getElementById('sidebar');
  const backdrop = document.getElementById('sidebar-drawer-backdrop');
  const btn = document.getElementById('mobileDrawerBtn');
  if (!sidebar || !sidebar.classList.contains('sidebar-drawer-mode')) return;
  sidebar.classList.remove('sidebar-drawer-open');
  backdrop?.classList.remove('visible');
  btn?.setAttribute('aria-expanded', 'false');
  setTimeout(() => {
    sidebar.classList.remove('sidebar-drawer-mode');
    updateMobileShotSidebarVisibility();
  }, 260); // matches the CSS slide transition duration
}

export function handleDrawerTouchStart(e: TouchEvent): void {
  const sidebar = document.getElementById('sidebar');
  if (!sidebar?.classList.contains('sidebar-drawer-open')) return;
  const touch = e.touches[0];
  if (!touch) return;
  _drawerTouchStartX = touch.clientX;
}

export function handleDrawerTouchEnd(e: TouchEvent): void {
  if (_drawerTouchStartX == null) return;
  const touch = e.changedTouches[0];
  if (!touch) return;
  const deltaX = touch.clientX - _drawerTouchStartX;
  _drawerTouchStartX = null;
  if (deltaX < -60) closeShotDrawer(); // swipe left closes (drawer opens from the left edge)
}

// #682: mirror gesture to the swipe-left-to-close pair above -- starting a
// touch within a narrow zone at the left screen edge and dragging right
// opens the drawer, closer to how edge-swipe navigation drawers feel on
// mobile OSes. Bound to `document` (not #sidebar, which is off-screen and
// therefore untouchable while closed), so this only ever activates for a
// touch that starts genuinely at the edge -- openShotDrawer() itself already
// no-ops above the 768px mobile breakpoint, and the `sidebar-drawer-open`
// check here prevents double-handling once handleDrawerTouchStart/End above
// take over for an already-open drawer.
const EDGE_SWIPE_ZONE_PX = 24;
let _edgeSwipeStartX: number | null = null;

export function handleEdgeSwipeStart(e: TouchEvent): void {
  if (window.innerWidth > 768) return;
  const sidebar = document.getElementById('sidebar');
  if (sidebar?.classList.contains('sidebar-drawer-open')) return;
  const touch = e.touches[0];
  if (!touch) return;
  const x = touch.clientX;
  _edgeSwipeStartX = x <= EDGE_SWIPE_ZONE_PX ? x : null;
}

export function handleEdgeSwipeEnd(e: TouchEvent): void {
  if (_edgeSwipeStartX == null) return;
  const touch = e.changedTouches[0];
  if (!touch) return;
  const deltaX = touch.clientX - _edgeSwipeStartX;
  _edgeSwipeStartX = null;
  if (deltaX > 60) openShotDrawer();
}

// ── selectShot (used from dialin onclick) ────────────────────────────────
export function selectShot(id: number): void {
  if (S.primaryShotId !== id && window.flushAutoSave) window.flushAutoSave(); // #430
  S.primaryShotId = id;
  S.compareShotId = null;
  safeLocalStorage.setItem('glp_primaryShotId', String(id));
  safeLocalStorage.removeItem('glp_compareShotId');
  revealShotMonth(id);
  updateSidebarHighlighting();
  if (window.updateView) window.updateView();
}
