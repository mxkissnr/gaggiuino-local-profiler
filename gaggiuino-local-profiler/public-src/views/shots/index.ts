import Chart from 'chart.js/auto';
import { S, filterShotsByMachine }                            from '../../state/index.js';
import * as chartRegistry                                     from '../../state/charts.js';
import { t, tHtml }                                           from '../../i18n.js';
import { isApiPortBlocked, isTokenRateLimited }               from '../../api/transport.js';
import { listShots, sendShotToTrash, restoreShotFromTrash, deleteShotPermanently, getShot, getShotAdvice } from '../../api/shots.js';
import { fetchMachineProfilesResponse, fetchMachineProfileResponse } from '../../api/machines.js';
import { localeFor, phasePlugin, corsairPlugin, clearChartOnTouchEnd, buildGmPhaseRanges, buildRecordedGmPhaseRanges, exitReasonKey } from '../../constants.js';
import {
  esc, max, fmt, formatTimeLabel, formatDelta, formatShownDelta,
  scoreClass,
  chartColors, html, joinHtml
} from '../../utils.js';
import { renderSidebar, revealShotMonth, updateSidebarHighlighting } from '../../components/sidebar.js';
import type { HydratedShot } from '../../api/types.js';
import { bootRoute, resolveHeldRoute } from '../../components/route.js';
import { apiPortClosedHtml, tokenRateLimitedHtml }            from '../../components/api-port-notice.js';
import { calcShotScore, shotUsedBeanTarget, shotPressureNote, buildGrinderGrindLabel, freshnessBeanId } from './utils.js';
import type { ShotLike } from './utils.js';
import { formatTimeWindow } from '../library/profile-time-target.js';
import { mapShotDatapoints } from '../../utils.js';
import { ensureCurves, fetchShotWithCurve, getRawCurve, getCachedShotData, getShotMetrics, evictCurve, getCurveError } from '../../shot-curves.js';
import { shotHasNoExtraction, _miniShotChart } from './grind.js';
import { renderAnnotationPanel, annotationBusy, _applyShotDefaults, renderHeroPhoto } from './annotation.js';
import { syncAnalysisRow } from './analysis.js';
import { markDirty }                                          from '../../live-sync.js';
import { updatePQChart }                                      from './charts.js';
import { renderFreshnessBadge, renderUnknownBeanAge, hideFreshnessBadge, processGroupHtml, shotSubtitleText, similarShotsTitle, syncShotCompareButton, syncShotDateBadge, verdictComparisonText, showCoffeeRow, recipeFigures, compareSide, compareGroupsHtml, compareVerdictText, scoreDeltaTone, energyText, tempText, loadErrorText, syncShotDetailError } from './detail-page.js';
import { updateMachineBanner, updateOnboardingPanel }          from '../../components/onboarding.js';
import { GEAR_ICON_SVG, COFFEE_ICON_SVG, TARGET_ICON_SVG, LIGHTNING_ICON_SVG, SCALE_ICON_SVG, BAR_CHART_ICON_SVG } from '../../icons.js';
import { invalidateShotImage } from '../../bean-image.js';
import { showToast }                                          from '../../components/toast.js';
import { confirmDialog }                                      from '../../components/confirm-dialog.js';
import type { Html } from '../../utils.js';
import type { ChartConfiguration } from 'chart.js';
import { beanLabel }                                          from '../../shared/bean-mix.js';
import { _shots }                                             from './shared.js';
import type { ShotRow }                                       from './shared.js';
import { safeLocalStorage } from '../../storage.js';

export { _equipmentName } from './shared.js';
export { exportAllCSV, exportCSV, exportProfile, exportShot, shareCard } from './export.js';

// fetchShotsPage()'s normalised page: either a page of rows, or a transport
// error code the callers surface.
interface ShotsPage { shots?: ShotRow[]; nextCursor?: string | null; hasMore?: boolean; error?: number }

type GmPhaseRanges = ReturnType<typeof buildGmPhaseRanges>;

interface GmPhasesOption {
  preinfusion?: number;
  extraction?: number;
  gaggimatePhases?: GmPhaseRanges;
}

// ── Data loading ──────────────────────────────────────────────────────────

// Guards against overlapping calls (loadData() is fired unawaited from at
// least 6 independent triggers — the boot data chain, the reload-data button, live.ts's
// post-brew setTimeout, status.ts, sidebar.ts, onboarding.ts — with no
// coordination between them): a monotonic token is captured before the fetch
// and only the call that is still the latest one when its response lands is
// allowed to write state, same pattern as loadMachineProfileList() in
// library-profile-editor.ts (#521, #644).
let _loadDataReqToken = 0;
// True while a loadData() request is in flight. A live-sync reload defers on
// shotsLoadInProgress() so it never starts mid-walk and truncates S.allShots
// back to the first page.
let _loadDataInFlight = false;

// #2628: at boot the open shot is requested on its own, next to the settings
// and the library, and drawn before the much larger shot list is asked for.
let _openShot: Promise<HydratedShot | null> | null = null;
let _openShotAdvice: { id: number; lang: string; advice: ReturnType<typeof getShotAdvice> } | null = null;
// S.allShots holds only that shot; the first list load clears this.
let _onlyOpenShot = false;

// Boot step: asks for the shot this page load opens, when that is known
// without the list. A comparison needs the list and is left to it.
export function requestOpenShot(): void {
  const route = bootRoute();
  if (route && (route.mode !== 'shots' || route.compareId !== null)) return;
  if (safeLocalStorage.getItem('glp_compareShotId')) return;
  const id = route?.shotId ?? (Number(safeLocalStorage.getItem('glp_primaryShotId')) || null);
  if (id === null) return;
  _openShot = fetchShotWithCurve(id);
  _openShotAdvice = { id, lang: S.currentLang, advice: getShotAdvice(id, S.currentLang) };
}

// Boot step: draws it. The list load then replaces S.allShots.
export async function showOpenShot(): Promise<void> {
  const shot = await _openShot;
  _openShot = null;
  if (!shot || S.allShots.length > 0 || _loadDataInFlight) return;
  const { datapoints: _datapoints, previousShot: _previousShot, ...row } = shot;
  const shown = filterShotsByMachine([row as ShotRow], S.activeMachineId);
  if (!shown.length) return;
  _onlyOpenShot = true;
  S.allShots = shown;
  S.shots = shown;
  S.primaryShotId = shot.id;
  void updateView();
}

// GaggiMate phase-name lookup cache, keyed by `${machineId}:${profileName}`.
// Invalidated by invalidateGmPhaseCache() after a profile save.
const _gmPhaseCache = new Map<string, GmPhaseRanges>();

// getElementById() returns HTMLElement|null and every id in this view is a
// static element from index.html, so it is asserted once here rather than at
// each of the ~40 lookups (the genuinely optional elements — trash section,
// shot photo, fw badge — still keep their own `if (el)` guards).
const _el = (id: string): HTMLElement => document.getElementById(id) as HTMLElement;

export function invalidateGmPhaseCache(machineId: number): void {
  const prefix = `${machineId}:`;
  for (const key of _gmPhaseCache.keys()) {
    if (key.startsWith(prefix)) _gmPhaseCache.delete(key);
  }
}

// GaggiMate only serves one WS request at a time — an overlapping call
// (e.g. the live-status poll) can 503 even though the machine is fine.
// Retries up to 3x; a real 4xx/other 5xx returns immediately.
async function _fetchWithRetry(fetcher: (signal: AbortSignal) => Promise<Response>, signal: AbortSignal) {
  for (let attempt = 1; attempt <= 3; attempt++) {
    try {
      const r = await fetcher(signal);
      if (r.ok || r.status < 500 || attempt === 3) return r;
    } catch (e) {
      if (attempt === 3 || signal?.aborted) throw e;
    }
    await new Promise(res => setTimeout(res, 400 * attempt));
  }
}

// Resolves shotA's named GaggiMate profile phases, cache-first. Null on any
// miss/failure — callers treat that as "no enhancement", not an error.
// Exported for test/gaggimate-phase-lookup.test.ts.
export async function _loadGmPhases(shotA: ShotRow, token: number): Promise<GmPhaseRanges | null> {
  const mid = shotA.machineId as number;
  const cacheKey = `${mid}:${shotA.profileName}`;
  if (_gmPhaseCache.has(cacheKey)) return _gmPhaseCache.get(cacheKey) ?? null;

  let gmPhases = null;
  try {
    // #2432: the Library profile list of the active machine is already loaded
    // at boot; reuse it instead of asking the machine for the same list again.
    let profiles: { name?: string | null; id?: string | number }[];
    if (S.activeMachineId === mid && S.machineProfiles.length) {
      profiles = S.machineProfiles.map(p => {
        const id = p.id;
        return (typeof id === 'string' && id !== '') || typeof id === 'number' ? { name: p.name, id } : { name: p.name };
      });
    } else {
      const r1 = (await _fetchWithRetry(signal => fetchMachineProfilesResponse(mid, signal), AbortSignal.timeout(6000)))!;
      ({ optionsRaw: profiles = [] } = (r1.ok && token === _updateViewToken ? await r1.json() : {}) as { optionsRaw?: { name?: string | null; id?: string | number }[] });
    }
    const match = profiles.find(p => p.name === shotA.profileName || p.id === shotA.profileName);
    const profileId = match?.id;
    const r2 = profileId !== undefined && profileId !== ''
      ? (await _fetchWithRetry(signal => fetchMachineProfileResponse(profileId, mid, signal), AbortSignal.timeout(6000)))!
      : null;
    const prof = (r2?.ok ? await r2.json() : null) as { phases?: Parameters<typeof buildGmPhaseRanges>[0] } | null;
    if (prof?.phases?.length) gmPhases = buildGmPhaseRanges(prof.phases);
  } catch (e) {
    console.warn('[GLP] GaggiMate phase-name lookup failed:', e);
  }
  if (gmPhases) _gmPhaseCache.set(cacheKey, gmPhases); // only cache a hit — don't stick a transient failure
  return gmPhases;
}

// #957: GET /api/shots is keyset-paginated and metadata-only (no curve
// blobs). loadData() paints from page 1; loadAllShotMeta() then walks every
// following page in the background so S.allShots ends up holding the full
// shot-metadata history the non-visual consumers (analytics, dial-in
// wizards, per-machine counts) still expect. Curve data is
// fetched per shot on demand via shot-curves.ts.
const SHOTS_PAGE_LIMIT = 60;

// #969: renderSidebar() rebuilds a DOM wrapper for every visible shot, so
// calling it after every page of loadAllShotMeta()'s background walk made a
// large history (e.g. 15k shots / 250 pages) effectively O(n^2) in render
// work. Rebuild at most once per this interval during the walk instead.
const RENDER_THROTTLE_MS = 400;

// `trash` toggles the trashed list. Returns a normalised page:
// { shots: <newest-first, metadata-only>, nextCursor, hasMore }.
async function fetchShotsPage({ cursor = null, trash = false }: { cursor?: string | null; trash?: boolean } = {}): Promise<ShotsPage> {
  const r = await listShots({ limit: SHOTS_PAGE_LIMIT, cursor, trash });
  if (!r.ok) return { error: r.status };
  const page = await r.json() as { shots?: ShotRow[]; nextCursor?: string | null; hasMore?: boolean };
  return { shots: page.shots || [], nextCursor: page.nextCursor ?? null, hasMore: !!page.hasMore };
}

// `quiet` skips the "Loading…" placeholder: the live-sync refresh calls it to
// re-fetch the list behind an already-painted sidebar, where flashing the
// placeholder would read as a reload.
export async function loadData(opts?: { quiet?: boolean }): Promise<void> {
  const token = ++_loadDataReqToken;
  _loadDataInFlight = true;
  try {
    await _loadDataBody(opts, token);
  } finally {
    // A superseded call must not clear the flag a newer loadData() still owns.
    if (token === _loadDataReqToken) _loadDataInFlight = false;
  }
}

// The body of loadData(), separated so the in-flight flag above is cleared on
// every early return too.
async function _loadDataBody(opts: { quiet?: boolean } | undefined, token: number): Promise<void> {
  const shotsEl = _el('shots');
  if (!opts?.quiet) shotsEl.innerHTML = html`<div class="loading-state">${tHtml('loading')}</div>`;

  let fetched;
  try {
    const page = await fetchShotsPage();
    if (token !== _loadDataReqToken) return;
    if (page.error != null) {
      S.shotsLoadFailed = true;
      // A quiet reload is best-effort: keep the painted sidebar/list untouched
      // rather than replacing them with an error card.
      if (opts?.quiet) return;
      // #807: Shots is the landing view, so a session that arrived on the
      // direct port with expose_api_port off sees this 401 before it ever
      // sees the Settings card that explains it. Everything needed to
      // explain it is already client-side (see isApiPortBlocked), so say it
      // here instead of showing a bare status code.
      // #2396: a token refused with 429 at boot (one retry included) gets
      // its own explanation, not a bare status code either.
      _showShotsLoadError(page.error);
      return;
    }
    S.shotsLoadFailed = false;
    fetched = [...(page.shots || [])].reverse(); // page is newest-first; keep S.allShots oldest-first
    S.shotsPageCursor = page.hasMore ? (page.nextCursor ?? null) : null;
    S.shotsHasMore    = !!page.hasMore;
    S.allShotsLoaded  = !page.hasMore;
  } catch {
    if (token !== _loadDataReqToken) return;
    S.shotsLoadFailed = true;
    if (opts?.quiet) return;
    _showShotsLoadError(null);
    return;
  }

  // Multi-machine filtering (#325): S.allShots is the true unfiltered
  // fetch; S.shots (what every existing view already reads) becomes the
  // machine-filtered projection, re-derived whenever the active machine
  // changes (see applyActiveMachineChange() in components/machines-settings.ts).
  //
  // A quiet reload re-fetches only the newest pages, so it would briefly drop
  // every older shot the sidebar already shows. Keep the already-loaded entries
  // older than this page's oldest id appended for now; the walk below drops the
  // ones the fresh pages no longer contain once it finishes (#1614 slice 4).
  const oldestFetchedId = fetched[0]?.id;
  // The open shot drawn at boot may be older than the first page too (#2628).
  const olderEntries = (opts?.quiet || _onlyOpenShot) && oldestFetchedId != null
    ? (S.allShots as ShotRow[]).filter(s => Number(s.id) < Number(oldestFetchedId))
    : [];
  _onlyOpenShot = false;
  S.allShots = [...olderEntries, ...fetched];
  S.shots = filterShotsByMachine(S.allShots, S.activeMachineId);
  renderSidebar();
  void loadTrashData();

  const loadError = document.getElementById('shotsLoadError');
  if (loadError) loadError.hidden = true;
  _showShotsOrEmpty();
  updateOnboardingPanel();
  // Re-evaluate the machine-unreachable banner as soon as shots finish loading,
  // instead of waiting for the next 30s updateStatus() poll (#288).
  updateMachineBanner();

  // Background: pull every remaining page of shot metadata so S.allShots
  // holds the full history for analytics / dial-in wizard / per-machine
  // counts, without blocking first paint. A quiet reload
  // that kept older entries uses replaceOlder so the walk commits the full
  // fresh list once instead of prepending page by page.
  void loadAllShotMeta(token, S.shotsPageCursor, { replaceOlder: olderEntries.length > 0, fetched });
}

// Opens the last selected (else the newest) shot of the active machine, or
// shows the empty state when none of its shots is loaded.
function _showShotsOrEmpty(): void {
  const empty     = _el('empty-state');
  const chartArea = _el('chart-area');
  if (S.shots.length > 0) {
    empty.style.display     = 'none';
    chartArea.style.display = 'flex';
    const shownId = S.primaryShotId;
    const savedCompare = parseInt(safeLocalStorage.getItem('glp_compareShotId') as string);
    // #431: the mobile Shots tab now opens straight to a shot's detail (no
    // list step in between), so the initial selection needs to actually
    // honor the last-selected shot (persisted on every selection, see
    // selectShot()/the sidebar row click handler) rather than always
    // resetting to the newest one.
    const savedPrimary = parseInt(safeLocalStorage.getItem('glp_primaryShotId') as string);
    S.primaryShotId = (savedPrimary && S.shots.find(s => s.id === savedPrimary))
      ? savedPrimary
      : (S.shots.at(-1)?.id ?? null);
    if (savedCompare && S.shots.find(s => s.id === savedCompare) && savedCompare !== S.primaryShotId) {
      S.compareShotId = savedCompare;
    }
    // #2275: the open shot is only known now (renderSidebar above ran before it
    // was chosen): mark its row, and the address names it (syncRoute).
    revealShotMonth(S.primaryShotId);
    updateSidebarHighlighting();
    // #2628: the shot drawn at boot can already be in edit; a redraw would
    // take the input away.
    if (S.primaryShotId !== shownId || !annotationBusy()) void updateView();
  } else {
    empty.style.display     = 'flex';
    chartArea.style.display = 'none';
  }
}

// #2476: what failed, why and the way out (loadErrorText), the HTTP status as
// a small line, and the one Reload button.
function _listLoadErrorHtml(status: number | null): Html {
  const m = loadErrorText('list', status);
  return html`<div class="load-error"><p class="load-error-title">${esc(m.title)}</p><p class="load-error-cause">${esc(m.cause)}</p>${m.detail ? html`<p class="load-error-detail">${esc(m.detail)}</p>` : html``}<button type="button" data-action="reload-data" class="btn btn--tonal">${tHtml('btn_reload')}</button></div>`;
}

// #2464: a failed list load shows one error state in place of the shot
// page: what failed and the way out (Reload; Settings for a closed API port).
// The shot header, figures and chart are hidden, so the page never shows the
// template's empty values, and the sidebar list is emptied rather than
// repeating the message. `status` is the HTTP status, null when the request
// itself failed. #814: the error colour is the --err token; #2095: the shared
// button is the one way out.
function _showShotsLoadError(status: number | null): void {
  const body: Html = status != null && isApiPortBlocked(status)
    ? apiPortClosedHtml()
    : status != null && isTokenRateLimited(status)
      ? tokenRateLimitedHtml()
      : _listLoadErrorHtml(status);
  _el('shots').innerHTML = html``;
  _el('empty-state').style.display = 'none';
  _el('chart-area').style.display = 'none';
  const host = document.getElementById('shotsLoadError');
  if (!host) return;
  host.innerHTML = body;
  host.hidden = false;
}

// #1539 slice 4: refetch the shots a live-sync `shot`/`shots` event dirtied and
// patch the already-loaded rows in place, so another device's annotation (or
// photo) lands without a full list reload. No library reload is needed here:
// the server publishes `library` together with `shot` for an annotation, which
// covers the derived stock/wear change.
//  - null, or more than REFRESH_INLINE_MAX ids, is not worth a per-shot fetch,
//    so the list is re-fetched quietly (no loading placeholder).
//  - an id the server no longer has (trashed/deleted between the event and the
//    fetch) falls back to the quiet list reload, since the row left the page.
//  - an id outside S.allShots (older than the loaded window) is ignored.
//  - otherwise every field the detail returns is patched: annotation, score,
//    usedBeanTarget, and the image with its imageCrop (each deleted when the
//    payload no longer has it, e.g. a removed photo). The cached photo and
//    thumbnail are dropped, the sidebar and its highlighting re-render once
//    after the loop, and the open shot's panel refreshes once. The scheduler's
//    canRun held this run back while an edit or save was pending, so it cannot
//    clobber one; and because the loop's sequential fetches give an edit time
//    to start mid-run, the guard is re-checked for the open shot right before
//    it is patched (see below).
const REFRESH_INLINE_MAX = 5;

export async function refreshShots(ids: string[] | null): Promise<void> {
  if (!ids || ids.length > REFRESH_INLINE_MAX) {
    await loadData({ quiet: true });
    return;
  }
  let changed = false;
  let openEntry: ShotRow | null = null;
  for (const raw of ids) {
    const id = Number(raw);
    const shot = await getShot(id);
    if (!shot) {
      await loadData({ quiet: true });
      return;
    }
    const entry = (S.allShots as ShotRow[]).find(s => s.id === id);
    if (!entry) continue;
    // The `shot` handler's canRun checked the edit guard once before this loop
    // started, but up to five sequential getShot round-trips can elapse before
    // this id is reached. If the user began editing the open shot meanwhile,
    // patching it now would clobber that edit: leave it untouched and re-dirty
    // it so the scheduler retries once the edit clears.
    if (id === S.primaryShotId && annotationBusy()) {
      markDirty('shot', [String(id)]);
      continue;
    }
    entry.annotation = shot.annotation ?? null;
    entry.score = shot.score;
    entry.usedBeanTarget = shot.usedBeanTarget;
    if (shot.image) entry.image = shot.image;
    else delete entry.image;
    // #1845: the crop marks the stored original. A missing one would send Crop
    // photo down the older-photo path and overwrite the real original; a stale
    // one would open the dialog at the wrong crop.
    if (shot.imageCrop) entry.imageCrop = shot.imageCrop;
    else delete entry.imageCrop;
    invalidateShotImage(id);
    changed = true;
    if (id === S.primaryShotId) openEntry = entry;
  }
  if (!changed) return;
  renderSidebar();
  updateSidebarHighlighting();
  if (openEntry) { renderAnnotationPanel(openEntry); syncAnalysisRow(openEntry.annotation); }
}

// loadAllShotMeta walks api/shots page by page (oldest direction) from
// startCursor until the server reports no more, concatenating each page into
// S.allShots and re-deriving S.shots. Guarded by the same _loadDataReqToken
// as loadData, so a newer loadData() abandons a superseded walk. The loop is
// driven entirely by the local `cursor` (never re-read from S across an
// await), and every S write takes its value from the just-fetched page, so
// there is no read-then-write race on S.
// Walk ownership is keyed by that same token rather than a single boolean: a
// walk for the SAME token is already running (the no-op guard below), but a
// walk for an OLDER token is already exiting on its own token check, so a newer
// loadData() (or a live-sync quiet reload) starts its own walk instead of
// returning early and leaving the list cut to page 1 (#1614 slice 4). null when
// no walk is running.
let _metaWalkToken: number | null = null;

// True while the shots list is being (re)loaded: a loadData() request is in
// flight, or loadAllShotMeta() is still walking older pages. The live-sync
// `shots` handler's canRun defers a reload until this clears, so a quiet
// reload cannot cut S.allShots back to the first page mid-walk.
export function shotsLoadInProgress(): boolean {
  return _loadDataInFlight || _metaWalkToken !== null;
}

// `replaceOlder` is the quiet-reload mode: the caller already painted
// [...older entries, ...page 1] optimistically, so this walk collects the
// remaining pages locally and commits [...collected, ...fetched] only once it
// finishes, dropping any older shot the fresh pages no longer contain and
// letting a superseded walk write nothing. Non-quiet loads
// keep the per-page prepend instead.
export async function loadAllShotMeta(
  token: number,
  startCursor: string | null,
  opts?: { replaceOlder?: boolean; fetched?: ShotRow[] },
): Promise<void> {
  if (_metaWalkToken === token) return;
  _metaWalkToken = token;
  const replaceOlder = !!opts?.replaceOlder;
  const fetched = opts?.fetched ?? [];
  const collected: ShotRow[] = [];
  let cursor = startCursor;
  // With replaceOlder and no cursor there are no pages to walk, yet the
  // optimistic older entries still have to be dropped: treat the walk as done.
  let done = replaceOlder && !startCursor;
  // #969: per-page state (S.allShots/S.shots/S.shotsPageCursor/S.shotsHasMore)
  // still updates every page — cheap. Only the DOM rebuild is throttled;
  // renderedSinceStart tracks whether the trailing render below has anything
  // new to paint at all (a superseded/errored walk that never got a page
  // shouldn't render).
  let lastRenderAt = 0;
  let renderedSinceStart = false;
  try {
    while (cursor && token === _loadDataReqToken) {
      let page: ShotsPage;
      try {
        page = await fetchShotsPage({ cursor });
      } catch { return; }
      if (token !== _loadDataReqToken) return;
      if (page.error != null) break;

      // Each page is newest-first and older than everything already loaded —
      // reverse it to oldest-first.
      const older = [...(page.shots || [])].reverse();
      cursor = page.hasMore ? (page.nextCursor ?? null) : null;
      done = !page.hasMore;
      if (replaceOlder) {
        collected.unshift(...older);
      } else {
        const merged = [...older, ...S.allShots];
        S.allShots        = merged;
        S.shots           = filterShotsByMachine(merged, S.activeMachineId);
        S.shotsPageCursor = cursor;
        S.shotsHasMore    = !!page.hasMore;
        renderedSinceStart = true;
        // The newest page may hold only other machines' shots.
        if (S.shots.length && _el('empty-state').style.display === 'flex') _showShotsOrEmpty();
        const now = Date.now();
        if (now - lastRenderAt >= RENDER_THROTTLE_MS) {
          renderSidebar();
          lastRenderAt = now;
        }
      }
    }
    if (token === _loadDataReqToken && done) {
      if (replaceOlder) {
        const merged = [...collected, ...fetched];
        S.allShots        = merged;
        S.shots           = filterShotsByMachine(merged, S.activeMachineId);
        S.shotsPageCursor = cursor;
        S.shotsHasMore    = false;
        renderedSinceStart = true;
      } else {
        S.shotsHasMore = false;
      }
      S.allShotsLoaded = true;
      // Analytics gates its builders on S.allShotsLoaded — let it re-run now
      // that the full history is in memory.
      window.onAllShotMetaLoaded?.();
      // #2408: a shot route that waited for the full list decides now.
      resolveHeldRoute();
    }
  } finally {
    // Release ownership only if this walk still holds it; a newer walk that
    // took over (different token) clears its own.
    if (_metaWalkToken === token) _metaWalkToken = null;
    // #969: a trailing render covers both the throttle window swallowing the
    // final page's paint, and the loop exiting early (superseded token or a
    // fetch error) after it already mutated S.allShots/S.shots — but only
    // when there's something new to show and this token is still current
    // (a loadData() that superseded this walk owns the next render instead).
    if (renderedSinceStart && token === _loadDataReqToken) renderSidebar();
  }
}

// ── Trash ─────────────────────────────────────────────────────────────────

export async function loadTrashData(): Promise<void> {
  try {
    // The trash TTL is 30 days, so a single page is plenty in practice.
    const page = await fetchShotsPage({ trash: true });
    if (page.error != null) return;
    S.trashedShots = page.shots || [];
    renderTrash();
  } catch (e) { showToast(t('error_generic', (e as Error).message)); }
}

export function renderTrash(): void {
  const section = _el('trash-section');
  const countEl = _el('trash-count');
  const listEl  = _el('trash-list');
  const count   = S.trashedShots.length;

  section.style.display = count > 0 ? 'block' : 'none';
  countEl.textContent   = String(count);

  listEl.innerHTML = html``;
  (S.trashedShots as ShotRow[]).forEach(shot => {
    // The machine's shot number, not the global id (#2268); the server
    // computes the days left until the purge, so a row without it shows
    // only the number.
    const number = shot.nativeId ?? shot.id;
    const daysLeft = shot.daysLeft != null ? html` · ${tHtml('trash_days_left', shot.daysLeft)}` : html``;
    const name = shot.profile?.name || shot.profileName || `Shot ${number}`;
    const row  = document.createElement('div');
    row.className = 'trash-item';
    // codeql[js/xss-through-dom] false positive: esc()/escapeHtml() already applied, see #760
    row.innerHTML = html`
      <div class="trash-item-info">
        <div class="trash-item-name">${esc(name)}</div>
        <div class="trash-item-days">Shot ${esc(number)}${daysLeft}</div>
      </div>
      <button type="button" class="btn btn--tonal" data-action="restore-shot" data-id="${esc(shot.id)}">${tHtml('trash_restore_label')}</button>
      <button type="button" class="btn btn--danger btn--icon" title="${tHtml('trash_delete_title')}" data-action="perm-delete-shot" data-id="${esc(shot.id)}"><svg viewBox="0 0 24 24" fill="currentColor" width="16" height="16" aria-hidden="true"><path d="M6,19A2,2 0 0,0 8,21H16A2,2 0 0,0 18,19V7H6V19M8,9H10V19H8V9M14,9H16V19H14V9M15.5,4L14.5,3H9.5L8.5,4H5V6H19V4H15.5Z"/></svg></button>
    `;
    listEl.appendChild(row);
  });
}

export function toggleTrash(): void {
  S.trashOpen = !S.trashOpen;
  _el('trash-list').style.display = S.trashOpen ? 'block' : 'none';
}

// How long the "moved to trash" toast keeps its Undo button (#1716).
const TRASH_UNDO_MS = 6000;

export async function trashShot(id: number): Promise<void> {
  try {
    const r = await sendShotToTrash(id);
    if (!r.ok) throw new Error(await r.text());
    evictCurve(id);
    const row = (S.allShots as ShotRow[]).find(s => s.id === id) ?? (S.shots as ShotRow[]).find(s => s.id === id);
    const wasPrimary = S.primaryShotId === id;
    // #1625: pick the neighbour of the trashed shot before removing it — the
    // next newer one if there is one, otherwise the next older one. S.shots is
    // oldest-first, so a higher index is newer; null when nothing is left.
    const idx = S.shots.findIndex(s => s.id === id);
    const neighbourId = idx === -1 ? null : (S.shots[idx + 1] ?? S.shots[idx - 1] ?? null)?.id ?? null;
    S.shots = S.shots.filter(s => s.id !== id);
    S.allShots = (S.allShots || []).filter(s => s.id !== id);
    if (S.primaryShotId === id) {
      S.primaryShotId = neighbourId;
      if (S.primaryShotId) safeLocalStorage.setItem('glp_primaryShotId', String(S.primaryShotId));
      else safeLocalStorage.removeItem('glp_primaryShotId');
    }
    if (S.compareShotId === id) {
      S.compareShotId = null;
      safeLocalStorage.removeItem('glp_compareShotId');
    }
    renderSidebar();
    void updateView();
    // #1716: a single click trashes, so offer a short Undo instead of a
    // confirm dialog. One toast element: trashing another shot replaces it,
    // and the earlier one stays restorable from the trash section.
    if (row) {
      showToast(t('trash_moved_toast'), {
        duration: TRASH_UNDO_MS,
        action: { label: t('trash_undo_label'), onClick: () => { void undoTrashShot(row, wasPrimary); } },
      });
    }
    await loadTrashData();
  } catch (e) {
    showToast(t('error_generic', (e as Error).message));
  }
}

// Undo for trashShot() (#1716): restore through the existing endpoint, put the
// saved row back at its place in the oldest-first lists and reselect it when it
// was the open shot. The restore route has no existence check, so a shot that
// was permanently deleted meanwhile is confirmed gone with getShot() and left
// out; one already restored elsewhere (a live-sync reload put it back) is not
// inserted twice. Failures only show the generic error toast.
export async function undoTrashShot(row: ShotRow, wasPrimary: boolean): Promise<void> {
  const id = row.id;
  try {
    const r = await restoreShotFromTrash(id);
    if (!r.ok) throw new Error(await r.text());
    if (!(await getShot(id))) { await loadTrashData(); return; }
    if (!(S.allShots as ShotRow[]).some(s => s.id === id)) {
      const all = S.allShots as ShotRow[];
      const at = all.findIndex(s => Number(s.id) > Number(id));
      S.allShots = at === -1 ? [...all, row] : [...all.slice(0, at), row, ...all.slice(at)];
      S.shots = filterShotsByMachine(S.allShots, S.activeMachineId);
    }
    if (wasPrimary && S.shots.some(s => s.id === id)) {
      S.primaryShotId = id;
      if (S.compareShotId === id) S.compareShotId = null;
      safeLocalStorage.setItem('glp_primaryShotId', String(id));
    }
    renderSidebar();
    void updateView();
    await loadTrashData();
  } catch (e) {
    showToast(t('error_generic', (e as Error).message));
  }
}

export async function restoreShot(id: number): Promise<void> {
  try {
    const r = await restoreShotFromTrash(id);
    if (!r.ok) throw new Error(await r.text());
    await loadData();
  } catch (e) {
    showToast(t('error_generic', (e as Error).message));
  }
}

export async function permanentDeleteShot(id: number): Promise<void> {
  if (!await confirmDialog(t('confirm_perm_delete', id), { confirmLabel: t('lib_btn_delete'), destructive: true })) return;
  try {
    const r = await deleteShotPermanently(id);
    if (!r.ok) throw new Error(await r.text());
    evictCurve(id);
    S.trashedShots = S.trashedShots.filter(s => s.id !== id);
    renderTrash();
  } catch (e) {
    showToast(t('error_generic', (e as Error).message));
  }
}

// ── Main view ─────────────────────────────────────────────────────────────

let _updateViewToken = 0;

// #2311: the server names the verdict's symbol; the page only draws it.
const ADVICE_ICONS: Partial<Record<string, Html>> = {
  finer: html`↓`, coarser: html`↑`, ok: html`✓`, conflict: html`↕`,
  channeling: LIGHTNING_ICON_SVG, ratio: SCALE_ICON_SVG,
};

function _adviceHtml(advice: { icon: string; text: string }): Html {
  const icon = ADVICE_ICONS[advice.icon];
  return icon ? html`${icon} ${esc(advice.text)}` : html`${esc(advice.text)}`;
}

// Language the shot detail was last fully rendered in (#1760). updateView()
// builds the detail imperatively (Chart.js legend, phase tags, stop-reason
// line), so nothing else re-translates it; mode.ts compares this against
// S.currentLang when the Shots tab is entered.
let _renderedLang: string | null = null;

export function shotsRenderedLang(): string | null {
  return _renderedLang;
}

// Set per updateView() call — lets the async GaggiMate-phases callback
// rebuild the chart once gmPhases lands (see below for why rebuild, not mutate).
let _buildShotChart: ((phasesOpt: GmPhasesOption) => void) | null = null;

export async function updateView(): Promise<void> {
  // #814: resolved per render, never at module load — the value has to be
  // whatever the ACTIVE theme resolves to right now.
  const C = chartColors();
  const shotA = _shots().find(s => s.id === S.primaryShotId);
  const shotB = S.compareShotId ? _shots().find(s => s.id === S.compareShotId) : null;
  if (!shotA) return;

  // #957: curve data is lazy per shot now. Fetch the ones this render needs
  // (A and the B comparand; the compared shot for the ghost curve arrives with
  // the advice below) before building anything that reads a sample series. A
  // newer updateView() call supersedes this one via the token guard.
  const token = ++_updateViewToken;
  // Captured before any await: the language this render requests and then
  // uses, so a setLang() during the request cannot mix the two.
  const renderedLang = S.currentLang;
  // #2311: the grind verdict and the comparison come from the server in the
  // UI language, fetched on every render; null when the request failed. Both
  // round trips run at once — the advice does not wait for the curves.
  const early = _openShotAdvice?.id === shotA.id && _openShotAdvice.lang === renderedLang ? _openShotAdvice.advice : null;
  _openShotAdvice = null;
  const advicePromise = !shotB ? early ?? getShotAdvice(shotA.id, renderedLang) : Promise.resolve(null);
  await ensureCurves([shotA.id, shotB && shotB.id].filter(Boolean));
  if (token !== _updateViewToken) return;

  // #2474: the open shot's detail request failed: the page keeps the list
  // row's summary and says so with a Reload button (syncShotDetailError
  // below); the advice is left out, so there is no grind verdict, no
  // previous shot's ghost curve and no similar-shots row while it is missing.
  const detailError = !shotB ? getCurveError(shotA.id) : null;
  const shotAdvice = detailError ? null : await advicePromise;
  if (token !== _updateViewToken) return;

  // #402, #2152, #2327: the server picks the earlier shot this one is
  // compared with (same profile and machine, and the same bean when the shot
  // names one) and serves it with the advice, with the score change. The
  // verdict's delta, the Process deltas and the ghost curve all read it.
  // A's detail response usually primed its curve already.
  const compare = shotAdvice?.compare ?? null;
  // #2615: no answer at all is a failed request; a shot without a verdict
  // still gets an answer, with verdict null.
  const verdictFailed = !shotB && !detailError && shotAdvice === null && !shotHasNoExtraction(shotA);
  const previousShot = compare ? { id: compare.shotId, number: compare.shotNumber } : null;
  if (previousShot) {
    await ensureCurves([previousShot.id]);
    if (token !== _updateViewToken) return;
  }

  // #2628: until here the page shows its loading line.
  document.getElementById('chart-area')?.removeAttribute?.('aria-busy');

  const dA    = getCachedShotData(shotA.id) || mapShotDatapoints({});
  const dB    = shotB ? (getCachedShotData(shotB.id) || mapShotDatapoints({})) : null;
  const dPrev = previousShot ? (getCachedShotData(previousShot.id) || mapShotDatapoints({})) : null;
  const rawA  = getRawCurve(shotA.id) || {};
  const rawB  = shotB ? (getRawCurve(shotB.id) || {}) : {};

  const maxTempA = max((rawA.temperature || []).map(v => v / 10)) || 0;
  const maxTempB = shotB ? (max((rawB.temperature || []).map(v => v / 10)) || 0) : 0;
  const tempMaxScale = Math.ceil(Math.max(maxTempA, maxTempB) + 5) || 100;

  const nameA = shotA.profile?.name || shotA.profileName || t('profile_unknown');
  // Shot N always shows the machine's own native shot number (#359), never
  // the synthetic global id (machineId * 10,000,000 + nativeId) used
  // internally so multi-machine shots never collide — that raw id would be
  // confusing to show ("Shot 20000003") when the machine name is already
  // in the subtitle. nativeId falls back to id for older cached shots.
  if (shotB) {
    _el('topTitle').innerText = t('compare_title', shotA.nativeId ?? shotA.id, shotB.nativeId ?? shotB.id);
  } else {
    _el('topTitle').innerText = `${nameA} – Shot ${shotA.nativeId ?? shotA.id}`;
  }

  // machineSubtitle (#344): make it reflect the machine that actually owns
  // the shot being viewed, not the global default machine from status.ts's
  // periodic poll — see that file's updateStatus() for the corresponding
  // guard (`!S.primaryShotId`) that keeps it from clobbering this back.
  // In compare mode there's no single "owning" machine worth naming, so it
  // shows the two profile names being compared instead (#398 dropped the
  // separate "Profil" meta row that used to carry this).
  const subtitleEl = _el('machineSubtitle');
  if (subtitleEl) {
    if (shotB) {
      const nameB = shotB.profile?.name || shotB.profileName || t('profile_unknown');
      subtitleEl.textContent = `${nameA} vs. ${nameB}`;
    } else {
      const machine = S.machines?.find(m => m.id === (shotA.machineId ?? 1));
      // #2412: date and time, machine name and the machine's own shot number
      // (#2315: it differs from the title's after a counter reset); never the
      // machine's host address.
      const text = shotSubtitleText(shotA, machine ? machine.name as string : null, localeFor(S.currentLang));
      if (text) subtitleEl.textContent = text;
    }
  }

  // #2152: the bar's compare button picks a shot, or ends the comparison.
  syncShotCompareButton(!!shotB);
  // #2278: a single date-unknown shot gets the "Date unknown" badge.
  syncShotDateBadge(!shotB && shotA.dateUnknown === true);

  const totalSecs = (shotA.duration || 0) / 10;
  // #1504: name the profile's target window next to the time it was judged against.
  // ShotRow itself carries no window field; it comes in on the shot response.
  const timeWindow = !shotB ? (shotA as ShotLike).timeTarget ?? null : null;
  _el('duration').innerText = formatTimeLabel(totalSecs) + (timeWindow ? ` / ${formatTimeWindow(timeWindow.minS, timeWindow.maxS)}` : '');

  // #2312: every figure below comes from the server's metrics (one Go rule);
  // the page only formats them.
  const mA    = getShotMetrics(shotA.id);
  const mPrev = previousShot ? getShotMetrics(previousShot.id) : null;
  const channeling = !shotB && mA?.channeling === true;

  // #2276: a manual comparison shows both shots side by side, A (this shot)
  // and B (the picked one), in the A/B section; while it is shown the
  // stylesheet hides the single-shot figures and rows.
  const ab = shotB ? { a: compareSide(shotA, mA), b: compareSide(shotB, getShotMetrics(shotB.id)) } : null;
  const abEl = _el('shotAb');
  // codeql[js/xss-through-dom] false positive: esc()/html already applied, see #760
  abEl.innerHTML = ab ? compareGroupsHtml(ab.a, ab.b) : html``;
  abEl.hidden = ab === null;

  // #2152: the Process group, one row per value against its target. The
  // change against the compared shot (#402) is signed and neutral -- no
  // quality judgment, so no score colour -- and left out without one.
  const prevTitle = previousShot ? t('delta_vs_shot', previousShot.number) : '';
  const deltaOf = (now: number | null | undefined, before: number | null | undefined, unit: string): string | null =>
    mPrev && now != null && before != null ? formatShownDelta(now, before, 1, unit) : null;
  // codeql[js/xss-through-dom] false positive: esc()/html already applied, see #760
  _el('shotProcess').innerHTML = processGroupHtml([
    {
      titleKey: 'process_pressure',
      value: fmt(mA?.avgPressureBar, ' bar'),
      target: mA?.targetPressureBar ?? null,
      unit: ' bar',
      delta: deltaOf(mA?.avgPressureBar, mPrev?.avgPressureBar, ' bar'),
      deltaTitle: prevTitle,
      channeling,
    },
    {
      titleKey: 'process_flow',
      value: fmt(mA?.avgFlowMlS, ' ml/s'),
      target: mA?.targetFlowMlS ?? null,
      unit: ' ml/s',
      delta: deltaOf(mA?.avgFlowMlS, mPrev?.avgFlowMlS, ' ml/s'),
      deltaTitle: prevTitle,
    },
    {
      titleKey: 'process_temp',
      value: tempText(mA),
      target: mA?.targetTempC ?? null,
      unit: ' °C',
      delta: deltaOf(mA?.avgTempC, mPrev?.avgTempC, ' °C'),
      deltaTitle: prevTitle,
    },
    // #2511: only for a shot with a recorded energy; others show no row.
    ...(mA?.energyWh != null ? [{
      titleKey: 'process_energy',
      value: energyText(mA),
      delta: deltaOf(mA.energyWh, mPrev?.energyWh, ' Wh'),
      deltaTitle: prevTitle,
    }] : []),
  ]);

  const ann         = shotA.annotation || {};

  // Recipe zone (#398), #2312: dose -> yield, ratio and EY come from the
  // server (the yield rule the share card and MCP use too). #2273: the yield
  // shows without a dose and offers to add one; the ratio waits for a dose.
  const recipe        = recipeFigures(shotB ? null : mA);
  const doseYieldCard = _el('doseYieldCard');
  const ratioCard     = _el('ratioCard');
  doseYieldCard.style.display = recipe.doseYield ? '' : 'none';
  _el('doseYieldVal').textContent = recipe.doseYield ?? '-';
  // #2273: the offer sits inside the yield card and only the figures decide
  // it -- a yield without a dose shows it, a dose or compare mode hides it.
  const addDoseBtn = document.getElementById('addDoseBtn');
  addDoseBtn?.toggleAttribute('hidden', !recipe.addDose);
  ratioCard.style.display = recipe.ratio ? '' : 'none';
  _el('ratioVal').textContent = recipe.ratio ?? '-';
  const eySub = _el('eySub');
  eySub.textContent = recipe.ey?.text ?? '';
  eySub.className   = recipe.ey ? `recipe-card-sub ${recipe.ey.cls}` : 'recipe-card-sub';

  // Bean + grinder + grind setting (#429) — the shot's own annotation,
  // shown regardless of compare mode. #838: when this is the newest shot for
  // its bean and a previous grind setting is on record, the baseline is
  // folded straight into this label ("Mahlgrad X (zuletzt Y)") instead of
  // a separate chip — one place to look instead of two.
  const grinderLabel = buildGrinderGrindLabel(_shots(), shotA, !shotB, t);
  // #1837: a mixed shot names every bean and its share ("A 10 g + B 8 g").
  // #2164: an unannotated shot shows what the notes sheet prefills from the
  // shot logging defaults, muted and marked "Default"; nothing is saved.
  const prefill = _applyShotDefaults(ann);
  showCoffeeRow('beanVal', 'beanDefaultHint', beanLabel(ann, true), beanLabel(prefill, true));
  showCoffeeRow('grinderVal', 'grinderDefaultHint', grinderLabel, prefill?.grinder || '');

  // Freshness badge (#1788, #2481): the bean's age at the shot as the server
  // serves it (the stored beanAgeDays, kept current with the library).
  const freshEl  = _el('freshnessBadge');
  const beanAge  = ann.beanAgeDays ?? null;
  if (!shotB && beanAge != null && beanAge >= 0 && beanAge <= 365) {
    void renderFreshnessBadge(freshEl, beanAge, freshnessBeanId(ann));
  } else if (!shotB && beanAge == null && shotA.dateUnknown === true && (ann.beanId != null || ann.coffee)) {
    renderUnknownBeanAge(freshEl);
  } else { hideFreshnessBadge(freshEl); }

  // Firmware version badge
  const fwEl = _el('firmwareVersionBadge');
  if (fwEl) {
    const fw = !shotB && shotA.glpFirmwareVersion;
    fwEl.textContent = fw ? `fw ${fw}` : '';
    fwEl.setAttribute('aria-label', fw ? t('settings_machine_firmware_badge_current', fw) : '');
    fwEl.style.display = fw ? '' : 'none';
  }

  // Shot photo (#448, #850), #2152: the same image the note fields show
  // (_renderShotPhoto() in annotation.ts) is the verdict's round avatar,
  // hidden in A/B compare mode; a click opens it full screen.
  renderHeroPhoto(!shotB && shotA.image ? shotA.id : null);

  // Phases -> a compact sub-line on the Recipe zone's duration card (#398).
  // The GaggiMate named-phase lookup below upgrades this later if it lands.
  const phases    = !shotB && mA?.preinfusionS != null && mA.extractionS != null ? { preinfusion: mA.preinfusionS, extraction: mA.extractionS } : null;
  const phasesSub = _el('phasesSub');
  phasesSub.textContent = phases
    ? `${t('phase_preinfusion')} ${formatTimeLabel(phases.preinfusion)} · ${t('phase_extraction')} ${formatTimeLabel(phases.extraction)}`
    : '';

  // #1409: a v1.9.0+ GaggiMate shot records its own phase transitions, so the
  // chart is shaded from the log's timings (and names) instead of the
  // pressure-derived preinfusion/extraction split. Gaggiuino shots and older
  // GaggiMate shots carry none and keep the served preinfusion/extraction split.
  const recordedTransitions = !shotB ? rawA.phaseTransitions : null;
  const endSecA = dA.rawTimes.at(-1) ?? 0;
  const recordedRanges = buildRecordedGmPhaseRanges(recordedTransitions, endSecA);
  if (recordedRanges.length) {
    phasesSub.textContent = recordedRanges.map(p => p.name).join(' · ');
  }

  const stopKey = !shotB ? exitReasonKey(rawA.finalExitReason) : null;
  _el('stopReasonSub').textContent = stopKey ? t('shot_end_reason', t(stopKey)) : '';

  // Verdict header (#398): score + the dial-in advice as one plain-language
  // line (#816: de-boxed — was a score badge beside a boxed advice line).
  const verdictHeader = _el('verdictHeader');
  if (!shotB) {
    const advice = shotAdvice?.verdict ?? null;
    const sc     = calcShotScore(shotA);
    // #813, #2152: the score is the verdict's big number, in the score colour
    // (the shared score classes, like the dial-in verdict).
    const ringVal  = _el('verdictRingVal');
    ringVal.className = `analytics-verdict-score-num${sc !== null ? ` ${scoreClass(sc)}` : ''}`;
    ringVal.textContent = sc !== null ? String(sc) : '–';

    // Score delta chip (#402) and the line naming the compared shot (#2152):
    // the server serves the delta with this shot's advice and leaves it null
    // when either score is unknown; the unified score scale (#397) colours
    // the chip.
    const scoreDelta = compare?.scoreDelta ?? null;
    const verdictDeltaChip = _el('verdictDeltaChip');
    const verdictSub = _el('shotVerdictSub');
    if (compare && scoreDelta != null) {
      verdictDeltaChip.textContent = formatDelta(scoreDelta);
      verdictDeltaChip.className   = `badge shot-delta badge--${scoreDeltaTone(scoreDelta)}`;
      verdictDeltaChip.style.display = '';
      _el('verdictSubText').textContent = verdictComparisonText(compare);
      verdictSub.hidden = false;
    } else {
      verdictDeltaChip.style.display = 'none';
      verdictSub.hidden = true;
    }

    // #457: compact hint icon when the score was weighed against the bean's
    // own brewTempC/brewRatio recommendation (#450) rather than the generic
    // fallback band — native title tooltip, no new permanent header text.
    // #1538/#1628: a sub-5-bar shot's pressure scored against the profile's
    // own target (or left out) shares the same icon — one icon, every
    // applicable reason in its tooltip, never two identical icons side by side.
    const pressureNote = shotPressureNote(shotA);
    const hintTitles = [
      shotUsedBeanTarget(shotA) ? t('verdict_bean_target_hint') : '',
      pressureNote ? t(pressureNote === 'profile' ? 'verdict_pressure_profile_hint' : 'verdict_pressure_omitted_hint') : '',
    ].filter(Boolean);
    const scoreHint: Html = hintTitles.length
      ? html`<span class="verdict-bean-target-hint" title="${esc(hintTitles.join('\n'))}">${TARGET_ICON_SVG}</span>` : html``;
    // #2248: a shot in which nothing was extracted has no score and no grind
    // verdict; the header and the share card say so instead.
    const noExtraction = shotHasNoExtraction(shotA);
    const fallbackText = noExtraction ? t('verdict_no_extraction') : t(verdictFailed ? 'verdict_load_failed' : 'verdict_no_data');
    _el('verdictHeadline').innerHTML = html`${advice ? _adviceHtml(advice) : esc(fallbackText)}${scoreHint}`;
    // #838: duration and avg pressure dropped — they're already shown once
    // each, in the Dauer recipe card (incl. phase breakdown) and the
    // Process group's pressure row, so repeating them here was pure duplication.
    // #841: profile name + shot number (topTitle, one element above) and the
    // bean name (beanVal, in the recipe zone below) were the only
    // things left in this subline — both already shown elsewhere, so the
    // subline itself is retired (stays hidden, see index.html/style.css).
    verdictHeader.style.display = '';
  } else if (ab) {
    // #2276: a comparison's verdict says which shot scored higher and by how
    // much; both scores sit in the Result rows, so the big number is hidden.
    _el('verdictHeadline').textContent = compareVerdictText(ab.a, ab.b);
    _el('verdictDeltaChip').style.display = 'none';
    _el('shotVerdictSub').hidden = true;
    verdictHeader.style.display = '';
  } else {
    verdictHeader.style.display = 'none';
  }

  // #2474: after the verdict, so a failed detail overwrites its text; a
  // loaded detail shows the chart and the Process rows again.
  syncShotDetailError(detailError, verdictFailed);

  // #2152: the comparative grind advice is the similar shots fold row: its
  // title counts the shots, its sub line is the advice, and opening it shows
  // the thumbnails.
  const compEl  = _el('grindAdviceComparative');
  // #2311: the fold row only exists while the server names comparable shots;
  // an empty sibling list would otherwise show a titled row with no thumbs.
  const compAdv = shotAdvice?.comparative?.siblings.length ? shotAdvice.comparative : null;
  if (compAdv) {
    _el('grindAdviceComparativeIcon').innerHTML = BAR_CHART_ICON_SVG;
    _el('grindAdviceComparativeTitle').textContent = similarShotsTitle(compAdv.siblings.length);
    _el('grindAdviceComparativeText').textContent = compAdv.text;

    // #957: the comparative thumbnails each need their shot's curve — fetch
    // the handful (typically 1-8) before rendering; _miniShotChart falls
    // back to a no-data placeholder for any that are still missing.
    await ensureCurves(compAdv.siblings.map(x => x.shotId));
    if (token !== _updateViewToken) return;

    const locale   = localeFor(S.currentLang);
    const rows     = new Map<number, ShotRow>(_shots().map(r => [r.id, r] as const));
    const listHtml = joinHtml(compAdv.siblings.map(({ shotId, grind, score, timestamp, duration }) => {
      const s     = rows.get(shotId);
      // #2311 review: the metadata comes from the sibling itself — a sibling
      // outside the loaded page has no row in _shots().
      const date  = timestamp ? new Date(timestamp * 1000).toLocaleDateString(locale, { day: '2-digit', month: '2-digit' }) : '';
      const dur   = duration ? `${(duration / 10).toFixed(0)}s` : '';
      const cls   = scoreClass(score);
      const chart = _miniShotChart(s ?? { id: shotId });
      return html`<div class="comp-thumb" role="button" tabindex="0" data-action="goto-shot" data-id="${esc(shotId)}" title="Shot ${esc(shotId)} — ${esc(date)}">
        <div class="comp-thumb-chart">${chart}</div>
        <div class="comp-thumb-meta">
          <span class="comp-shot-date">${esc(date)}</span>
          <span class="comp-shot-grind">${GEAR_ICON_SVG} ${esc(grind)}</span>
          <span class="comp-shot-score ${esc(cls)}">${esc(score)}</span>
          ${dur ? html`<span class="comp-shot-dur">${esc(dur)}</span>` : html``}
        </div>
      </div>`;
    }));

    _el('grindAdviceComparativePanel').innerHTML = listHtml;
    compEl.hidden = false;
  } else {
    compEl.hidden = true;
  }

  // Ordered-by info — #2152: a row of the Coffee group, the only place it shows.
  const obEl = _el('orderedByInfo');
  const ob = !shotB ? shotA.annotation?.orderedBy : null;
  if (ob?.customer) {
    const drink = ob.item ? (ob.variant ? `${ob.item} · ${ob.variant}` : ob.item) : null;
    // codeql[js/xss-through-dom] false positive: esc()/html already applied, see #760
    obEl.innerHTML = html`<span class="settings-row-icon" aria-hidden="true">${COFFEE_ICON_SVG}</span><span class="settings-row-text"><span class="settings-row-title">${esc(ob.customer)}</span><span class="settings-row-sub">${tHtml('ann_ordered_by')}${drink ? html` · ${esc(drink)}` : html``}${ob.note ? html` · ${esc(ob.note)}` : html``}</span></span>`;
    obEl.hidden = false;
  } else {
    obEl.hidden = true;
  }

  // #2152: the All notes row previews the first line of the shot's notes.
  const notesPreview = _el('shotNotesPreview');
  const firstLine = (shotA.annotation?.notes ?? '').split('\n')[0]?.trim() ?? '';
  notesPreview.textContent = firstLine;
  notesPreview.hidden = firstLine === '';
  syncAnalysisRow(shotA.annotation);

  renderAnnotationPanel(shotA);

  // Build main chart datasets
  const maxTimeA    = dA.rawTimes.at(-1) ?? 0;
  const maxTimeB    = dB ? (dB.rawTimes.at(-1) ?? 0) : 0;
  const maxTimePrev = dPrev ? (dPrev.rawTimes.at(-1) ?? 0) : 0;

  const sfx = shotB ? ' (A)' : '';
  const datasets = [
    { label:t('chart_pressure')   + sfx, data: dA.pressure,  yAxisID:'y',  borderWidth:2.5, tension:.1, borderColor:'#3498db', backgroundColor:'transparent', pointStyle:false },
    { label:t('chart_flow')       + sfx, data: dA.flow,       yAxisID:'y',  borderWidth:2,   tension:.1, borderColor:'#f39c12', backgroundColor:'transparent', pointStyle:false },
    { label:t('chart_weightflow') + sfx, data: dA.weightFlow, yAxisID:'y',  borderWidth:2,   tension:.1, borderColor:'#9b59b6', backgroundColor:'transparent', pointStyle:false },
    { label:t(dA.weightIsReal ? 'chart_weight' : 'chart_weight_estimated') + sfx, data: dA.weight, yAxisID:'y1', borderWidth:2,   tension:.1, borderColor:'#2ecc71', backgroundColor:'transparent', pointStyle:false, ...(dA.weightIsReal ? {} : { borderDash:[5,5] }) },
    { label:t('chart_temp')       + sfx, data: dA.temp,       yAxisID:'y1', borderWidth:2.5, tension:.1, borderColor:'#e74c3c', backgroundColor:'transparent', pointStyle:false }
  ];

  if (!shotB) {
    datasets.push(
      { label:t('chart_target_pressure'), data: dA.targetPressure, yAxisID:'y',  borderDash:[5,5], borderWidth:1.5, tension:.1, borderColor:'#3498db', backgroundColor:'transparent', pointStyle:false },
      { label:t('chart_target_flow'),     data: dA.targetFlow,     yAxisID:'y',  borderDash:[5,5], borderWidth:1.5, tension:.1, borderColor:'#f39c12', backgroundColor:'transparent', pointStyle:false },
      { label:t('chart_target_temp'),     data: dA.targetTemp,     yAxisID:'y1', borderDash:[5,5], borderWidth:1.5, tension:.1, borderColor:'#e74c3c', backgroundColor:'transparent', pointStyle:false }
    );
  }
  if (shotB && dB) {
    datasets.push(
      { label:t('chart_pressure')   + ' (B)', data: dB.pressure,  yAxisID:'y',  borderDash:[3,3], borderWidth:2,   tension:.1, borderColor:'rgba(52,152,219,.65)',  backgroundColor:'transparent', pointStyle:false },
      { label:t('chart_flow')       + ' (B)', data: dB.flow,       yAxisID:'y',  borderDash:[3,3], borderWidth:1.5, tension:.1, borderColor:'rgba(243,156,18,.65)',  backgroundColor:'transparent', pointStyle:false },
      { label:t('chart_weightflow') + ' (B)', data: dB.weightFlow, yAxisID:'y',  borderDash:[3,3], borderWidth:1.5, tension:.1, borderColor:'rgba(155,89,182,.65)',  backgroundColor:'transparent', pointStyle:false },
      { label:t(dB.weightIsReal ? 'chart_weight' : 'chart_weight_estimated') + ' (B)', data: dB.weight, yAxisID:'y1', borderDash:[3,3], borderWidth:1.5, tension:.1, borderColor:'rgba(46,204,113,.65)',  backgroundColor:'transparent', pointStyle:false },
      { label:t('chart_temp')       + ' (B)', data: dB.temp,       yAxisID:'y1', borderDash:[3,3], borderWidth:2,   tension:.1, borderColor:'rgba(231,76,60,.65)',   backgroundColor:'transparent', pointStyle:false }
    );
  }

  // Ghost overlay (#402): previous same-profile shot's pressure/flow/weight
  // curves, dashed + low-opacity, feeding into the chart's existing legend
  // (dataset label carries the "(Shot N)" suffix so it's self-explanatory).
  if (dPrev && previousShot) {
    const ghostSfx = t('chart_prev_suffix', previousShot.number);
    datasets.push(
      { label:t('chart_pressure') + ghostSfx, data: dPrev.pressure, yAxisID:'y',  borderDash:[2,3], borderWidth:1.5, tension:.1, borderColor:'rgba(52,152,219,.35)', backgroundColor:'transparent', pointStyle:false },
      { label:t('chart_flow')     + ghostSfx, data: dPrev.flow,     yAxisID:'y',  borderDash:[2,3], borderWidth:1.5, tension:.1, borderColor:'rgba(243,156,18,.35)', backgroundColor:'transparent', pointStyle:false },
      { label:t(dPrev.weightIsReal ? 'chart_weight' : 'chart_weight_estimated') + ghostSfx, data: dPrev.weight, yAxisID:'y1', borderDash:[2,3], borderWidth:1.5, tension:.1, borderColor:'rgba(46,204,113,.35)', backgroundColor:'transparent', pointStyle:false }
    );
  }

  chartRegistry.dispose('pqChart');
  if (S.currentChartTab === 'pq') updatePQChart();

  const ctx = _el('espressoShotChart') as HTMLCanvasElement;

  // Rebuild rather than mutate options.plugins.phases in place — Chart.js
  // doesn't reliably pick up in-place mutation on the next draw.
  _buildShotChart = (phasesOpt) => {
    const existing = Chart.getChart(ctx);
    if (existing) existing.destroy();
    try {
      chartRegistry.set('chart', new Chart(ctx, ({
        type: 'line',
        plugins: [corsairPlugin, phasePlugin],
        data: { datasets },
        options: {
          // #2097: no animation, so a container resize is applied at once instead of waiting for Chart.js's animation loop.
          ...chartRegistry.chartBaseOptions(),
          layout: { padding: { bottom: 20 } },
          interaction: { mode: 'index', intersect: false },
          plugins: {
            phases: phasesOpt,
            legend:  {
              display: true,
              position: 'bottom',
              labels: { color: C.text, font: { family: 'Figtree', size: window.innerWidth <= 600 ? 9 : 11 }, boxWidth: window.innerWidth <= 600 ? 8 : 12, padding: window.innerWidth <= 600 ? 4 : 8 }
            },
            tooltip: {
              callbacks: {
                title: (ctx: { parsed: { x: number } }[]) => {
                  const time = ctx[0]?.parsed.x ?? 0;
                  const ph = phasesOpt.gaggimatePhases?.find(p => time >= p.t0 && time <= p.t1);
                  const timeLabel = t('chart_time', formatTimeLabel(time));
                  return ph?.name ? `${ph.name} — ${timeLabel}` : timeLabel;
                },
              },
            }
          },
          scales: {
            x:  { type:'linear', min:0, max:Math.max(maxTimeA, maxTimeB, maxTimePrev), clip:false,
                  ticks:{ color:C.tick, font:{family:'Figtree'}, ...chartRegistry.chartTimeTicks(), maxTicksLimit: window.innerWidth <= 600 ? 6 : 12 },
                  grid:{ color:C.grid } },
            y:  { type:'linear', position:'left',  min:0, max:12, ticks:{color:C.tick, maxTicksLimit:6}, grid:{color:C.grid} },
            y1: { type:'linear', position:'right', min:0, max:Number(tempMaxScale), ticks:{color:C.tick, maxTicksLimit:6}, grid:{drawOnChartArea:false} }
          }
        }
      } as unknown as ChartConfiguration<'line'>)));
      const builtChart = chartRegistry.get('chart');
      if (builtChart) clearChartOnTouchEnd(builtChart);
    } catch (e) {
      console.error('Chart creation error:', e);
    }
  };
  chartRegistry.dispose('chart');
  _buildShotChart(
    recordedRanges.length ? { gaggimatePhases: recordedRanges }
      : phases ? { preinfusion: phases.preinfusion, extraction: phases.extraction }
      : {},
  );

  // GaggiMate: upgrade sub-line + chart once named phases land. Not awaited;
  // must stay after _buildShotChart exists (a cache hit can resolve before
  // it otherwise, since this fn has earlier awaits). Shots have no
  // machineType of their own, hence the S.machines lookup.
  const shotMachine = !shotB ? S.machines?.find(m => m.id === (shotA.machineId ?? 1)) : null;
  if (shotMachine?.type === 'gaggimate' && shotA.machineId) {
    void _loadGmPhases(shotA, token).then(gmPhases => {
      if (!gmPhases || token !== _updateViewToken) return;
      // #1409: when the log recorded its own transitions they win; the profile
      // lookup only supplies each phase's type (preinfusion/brew tint) by index.
      const ranges = recordedRanges.length
        ? buildRecordedGmPhaseRanges(recordedTransitions, endSecA, gmPhases)
        : gmPhases;
      phasesSub.textContent = ranges.map(p => p.name).join(' · ');
      _buildShotChart!({ gaggimatePhases: ranges });
    });
  }

  _renderedLang = renderedLang;
}
