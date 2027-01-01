// Hash routes and the Back button (#2275). Every main view has an address
// (`#/analytics`); the Shots view also names its shot (`#/shots/123`). Only
// the fragment ever changes, never the path, so the addresses work under any
// Home Assistant ingress prefix and never reach the server.
//  - Opening another view adds a history entry. Another shot in the same view
//    only rewrites the current entry, so Back returns to the previous view
//    instead of stepping through every shot looked at.
//  - A comparison of two shots has its own address (#/shots/A/compare/B,
//    #2487). Starting one adds an entry, so Back returns to shot A; another
//    shot B rewrites it; ending one the user started steps back over its own
//    entry, any other end rewrites the entry. A loaded comparison address
//    restores the comparison and wins over the stored one.
//  - Back first closes the topmost open sheet or dialog and keeps the view;
//    the boot step passes in the function that does that.
//  - The start only rewrites the page's own entry and adds none: Chrome lets
//    Back skip entries a page adds without a user gesture, so a start entry
//    would not hold Back anyway. Back from the first view leaves the app the
//    browser's normal way.
//  - The address follows the open shot whenever it settles, also when the
//    shot list arrives after routing started (the list load ends in the
//    sidebar highlight, which calls syncRoute and rewrites the same entry).
//  - A reload keeps the address. Home Assistant reloads its own page and
//    recreates the app frame without the fragment, so the last route is also
//    kept for the tab session and used when the address carries none.
// Views and shots are switched through the window globals main.ts already
// sets, so this module stays off the view graph (same as mode.ts).
import { confirmDialogOpen } from './confirm-dialog.js';
import { S } from '../state/index.js';
import { safeSessionStorage } from '../storage.js';
import { t } from '../i18n.js';
import { showToast } from './toast.js';

export const ROUTE_MODES: readonly string[] = [
  'shots', 'live', 'analytics', 'dialin', 'library', 'maintenance', 'achievements', 'orders', 'settings',
];

export const ROUTE_STORAGE_KEY = 'glp_route';

export interface Route {
  mode: string;
  shotId: number | null;
  compareId: number | null;
}

// '#/analytics', '#/shots/42' or '#/shots/42/compare/41'; anything else (an
// empty or foreign fragment, an unknown view, a shot id on another view, a
// comparison with the same shot) is null.
export function parseRoute(hash: string): Route | null {
  const m = /^#\/([a-z]+)(?:\/(\d+)(?:\/compare\/(\d+))?)?$/.exec(hash);
  if (!m) return null;
  const mode = m[1] ?? '';
  if (!ROUTE_MODES.includes(mode)) return null;
  if (m[2] === undefined) return { mode, shotId: null, compareId: null };
  if (mode !== 'shots') return null;
  const id = Number(m[2]);
  if (!Number.isSafeInteger(id) || id <= 0) return null;
  if (m[3] === undefined) return { mode, shotId: id, compareId: null };
  const compareId = Number(m[3]);
  if (!Number.isSafeInteger(compareId) || compareId <= 0 || compareId === id) return null;
  return { mode, shotId: id, compareId };
}

export function routeHash(mode: string, shotId: number | null, compareId: number | null = null): string {
  if (mode !== 'shots' || shotId === null) return `#/${mode}`;
  return compareId !== null ? `#/shots/${shotId}/compare/${compareId}` : `#/shots/${shotId}`;
}

let _started = false;
let _applying = false;
let _lastHash = '';
// The current history entry is one syncRoute pushed for a comparison in this
// page session (ending that comparison steps back over it).
let _compareEntry = false;
// syncRoute called history.back() to end a comparison; its popstate only
// re-syncs the address.
let _ownBack = false;
let _closeTopOverlay: () => boolean = () => false;
let _showMachine: (machineId: number) => void = () => {};
let _showCompare: (shotId: number | null) => void = () => {};

// A routed shot the machine-filtered list does not show (#2408). A shot of
// another machine opens with its machine selected. A shot the list does not
// hold at all waits while older pages are still loading, and once the whole
// list is in and still lacks it (unknown, or in the trash) a short notice
// says so. Until then, or after the notice, the address keeps naming the
// routed shot rather than the one on screen, until the user opens another
// shot or view. A routed shot B is held the same way while older pages are
// still loading (shot A already open).
interface HeldShot {
  id: number;
  compareId: number | null;
  shown: number | null;
  compareShown: number | null;
  waiting: boolean;
}
let _held: HeldShot | null = null;

function _hasHistory(): boolean {
  return typeof history !== 'undefined' && typeof location !== 'undefined'
    && typeof window !== 'undefined' && typeof window.addEventListener === 'function';
}

function _currentHash(): string {
  const compare = S.compareShotId !== null && S.compareShotId !== S.primaryShotId && S.shots.some(s => s.id === S.compareShotId) ? S.compareShotId : null;
  return routeHash(S.currentMode, S.primaryShotId, compare);
}

// The address to show: the held shot's while its shot is still the one on
// screen in Shots, otherwise the current view and shot (and the hold ends).
function _wantedHash(): string {
  if (_held && S.currentMode === 'shots' && S.primaryShotId === _held.shown && S.compareShotId === _held.compareShown) {
    return routeHash('shots', _held.id, _held.compareId);
  }
  _held = null;
  return _currentHash();
}

// The orders view only exists while the orders feature is on.
function _available(mode: string): boolean {
  return mode !== 'orders' || S.ordersFeature === true;
}

// Opens a routed shot, selecting its machine first when the filtered list
// does not show it; otherwise holds the route (see HeldShot).
function _openShot(id: number, compareId: number | null): void {
  if (id === S.primaryShotId) return;
  const row = S.allShots.find(s => s.id === id);
  if (row && !S.shots.some(s => s.id === id)) _showMachine(row.machineId ?? 1);
  if (S.shots.some(s => s.id === id)) {
    window.selectShot?.(id);
    return;
  }
  const waiting = !row && !S.allShotsLoaded;
  _held = { id, compareId, shown: S.primaryShotId, compareShown: S.compareShotId, waiting };
  if (!row && !waiting) showToast(t('route_shot_missing'));
}

// Opens or ends a comparison for the routed shot (#2487). A shot B the list
// does not show yet waits (see HeldShot); once the whole list is in and still
// lacks it, a notice says so. Shot B of another machine is filtered out and
// leaves shot A alone.
function _openCompare(id: number, compareId: number | null): void {
  if (compareId === null) {
    if (S.compareShotId !== null) _showCompare(null);
    return;
  }
  if (S.shots.some(s => s.id === compareId)) {
    if (S.compareShotId !== compareId) _showCompare(compareId);
    return;
  }
  if (S.compareShotId !== null) _showCompare(null);
  const known = S.allShots.some(s => s.id === compareId);
  if (!known && !S.allShotsLoaded) {
    _held = { id, compareId, shown: id, compareShown: null, waiting: true };
    return;
  }
  if (!known) showToast(t('route_shot_missing'));
}

// Opens a routed shot and, once it is the open one, its comparison.
function _openRoute(id: number, compareId: number | null): void {
  _openShot(id, compareId);
  if (S.primaryShotId === id) _openCompare(id, compareId);
}

// Opens the view (and shot) a route names; an unknown or unavailable route
// opens Shots.
function _applyRoute(route: Route | null): void {
  _applying = true;
  _held = null;
  try {
    const mode = route && _available(route.mode) ? route.mode : 'shots';
    if (mode !== S.currentMode) window.switchMode?.(mode);
    const id = route?.shotId ?? null;
    if (mode === 'shots' && id !== null) _openRoute(id, route?.compareId ?? null);
  } finally {
    _applying = false;
  }
}

// The shot list load calls this once every page is in: a route that waited
// for it opens its shot now or shows the notice.
export function resolveHeldRoute(): void {
  if (!_started || !_held?.waiting) return;
  const { id, compareId, shown, compareShown } = _held;
  _held = null;
  if (S.currentMode !== 'shots' || S.primaryShotId !== shown || S.compareShotId !== compareShown) return;
  _applying = true;
  try {
    _openRoute(id, compareId);
  } finally {
    _applying = false;
  }
  syncRoute();
}

// Writes the current view's route to the address bar: another view or the
// start of a comparison pushes an entry, ending a comparison the user started
// steps back over its own entry, everything else (another shot, another shot
// B, the shot settling after the start) replaces the current one.
export function syncRoute(): void {
  if (!_started || _applying) return;
  const want = _wantedHash();
  _lastHash = want;
  safeSessionStorage.setItem(ROUTE_STORAGE_KEY, want);
  if (_ownBack) return;
  if (location.hash === want) return;
  const shown = parseRoute(location.hash);
  const next = parseRoute(want);
  if (_compareEntry && shown?.compareId != null && next !== null && next.compareId === null
    && next.mode === shown.mode && next.shotId === shown.shotId) {
    _compareEntry = false;
    _ownBack = true;
    history.back();
    return;
  }
  if (shown && (shown.mode !== S.currentMode || (shown.compareId === null && next?.compareId != null))) {
    history.pushState(null, '', want);
    _compareEntry = next?.compareId != null;
  } else {
    history.replaceState(history.state, '', want);
    if (next?.compareId == null) _compareEntry = false;
  }
}

// #2617: true while the last navigation was a step through the history (Back,
// Forward). popstate fires for a followed link as well; only the browser's
// Navigation API tells the two apart. Without it every step counts as Back.
let _traversed = true;

function _watchNavigation(): void {
  const nav = (window as { navigation?: { addEventListener?: (type: 'navigate', fn: (e: { navigationType: string }) => void) => void } }).navigation;
  nav?.addEventListener?.('navigate', e => { _traversed = e.navigationType === 'traverse'; });
}

// Longer than a sheet takes to slide out (sheet-swipe.ts).
const OVERLAY_CLOSE_MS = 300;

// A link opened over a sheet or dialog: close what is open, then follow it. A
// form that asks about unsaved changes keeps the page instead.
async function _followLink(route: Route | null): Promise<void> {
  while (_closeTopOverlay()) {
    if (confirmDialogOpen()) {
      history.replaceState(null, '', _lastHash);
      return;
    }
    await new Promise(resolve => { setTimeout(resolve, OVERLAY_CLOSE_MS); });
  }
  _applyRoute(route);
  syncRoute();
}

function _onPopState(): void {
  // Our own history.back() that ended a comparison: the state is already right.
  if (_ownBack) {
    _ownBack = false;
    syncRoute();
    return;
  }
  _compareEntry = false;
  const route = parseRoute(location.hash);
  if (!_traversed && route) { void _followLink(route); return; }
  // Back with a sheet or dialog open closes it and puts the left address back.
  if (_closeTopOverlay()) {
    history.pushState(null, '', _lastHash);
    _compareEntry = parseRoute(_lastHash)?.compareId != null;
    return;
  }
  _applyRoute(route);
  syncRoute();
}

// The view and shot this page load opens, null for the default.
export function bootRoute(): Route | null {
  if (!_hasHistory()) return null;
  return parseRoute(location.hash) ?? parseRoute(safeSessionStorage.getItem(ROUTE_STORAGE_KEY) ?? '');
}

// #2623: the first paint shows Shots until startRouting() runs. A page load
// that goes to another view keeps the desktop shot list out until then
// (style.css), or the content would jump sideways when the list goes. main.ts
// calls this before it takes `booting` off the body, which shows the page.
export function markPendingRoute(): void {
  const route = bootRoute();
  if (route && route.mode !== 'shots') document.body.classList.add('route-pending');
}

// Boot step, once the shot list and the status (orders feature) are known.
// `showMachine` selects a machine in the topbar (a routed shot of another
// machine), `showCompare` opens or ends a comparison (shot B, null ends it)
// like a click in the app; the boot step passes them in, like the overlay
// closer.
export function startRouting(
  closeTopOverlay: () => boolean,
  showMachine: (machineId: number) => void = () => {},
  showCompare: (shotId: number | null) => void = () => {},
): void {
  if (_started || !_hasHistory()) return;
  _closeTopOverlay = closeTopOverlay;
  _showMachine = showMachine;
  _showCompare = showCompare;
  const route = bootRoute();
  if (route) _applyRoute(route);
  if (typeof document !== 'undefined') document.body.classList.remove('route-pending');
  _started = true;
  window.addEventListener('popstate', _onPopState);
  _watchNavigation();
  // The page's own entry takes the address. A shot list that is still loading
  // fills in its shot later through syncRoute (same entry).
  const want = _wantedHash();
  _lastHash = want;
  safeSessionStorage.setItem(ROUTE_STORAGE_KEY, want);
  if (location.hash !== want) history.replaceState(history.state, '', want);
}
