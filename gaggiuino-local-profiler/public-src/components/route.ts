// Hash routes and the Back button (#2275). Every main view has an address
// (`#/analytics`); the Shots view also names its shot (`#/shots/123`). Only
// the fragment ever changes, never the path, so the addresses work under any
// Home Assistant ingress prefix and never reach the server.
//  - Opening another view adds a history entry. Another shot in the same view
//    only rewrites the current entry, so Back returns to the previous view
//    instead of stepping through every shot looked at.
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
}

// '#/analytics' or '#/shots/42'; anything else (an empty or foreign fragment,
// an unknown view, a shot id on another view) is null.
export function parseRoute(hash: string): Route | null {
  const m = /^#\/([a-z]+)(?:\/(\d+))?$/.exec(hash);
  if (!m) return null;
  const mode = m[1] ?? '';
  if (!ROUTE_MODES.includes(mode)) return null;
  if (m[2] === undefined) return { mode, shotId: null };
  if (mode !== 'shots') return null;
  const id = Number(m[2]);
  return Number.isSafeInteger(id) && id > 0 ? { mode, shotId: id } : null;
}

export function routeHash(mode: string, shotId: number | null): string {
  return mode === 'shots' && shotId !== null ? `#/shots/${shotId}` : `#/${mode}`;
}

let _started = false;
let _applying = false;
let _lastHash = '';
let _closeTopOverlay: () => boolean = () => false;
let _showMachine: (machineId: number) => void = () => {};

// A routed shot the machine-filtered list does not show (#2408). A shot of
// another machine opens with its machine selected. A shot the list does not
// hold at all waits while older pages are still loading, and once the whole
// list is in and still lacks it (unknown, or in the trash) a short notice
// says so. Until then, or after the notice, the address keeps naming the
// routed shot rather than the one on screen, until the user opens another
// shot or view.
interface HeldShot { id: number; shown: number | null; waiting: boolean }
let _held: HeldShot | null = null;

function _hasHistory(): boolean {
  return typeof history !== 'undefined' && typeof location !== 'undefined'
    && typeof window !== 'undefined' && typeof window.addEventListener === 'function';
}

function _currentHash(): string {
  return routeHash(S.currentMode, S.primaryShotId);
}

// The address to show: the held shot's while its shot is still the one on
// screen in Shots, otherwise the current view and shot (and the hold ends).
function _wantedHash(): string {
  if (_held && S.currentMode === 'shots' && S.primaryShotId === _held.shown) return routeHash('shots', _held.id);
  _held = null;
  return _currentHash();
}

// The orders view only exists while the orders feature is on.
function _available(mode: string): boolean {
  return mode !== 'orders' || S.ordersFeature === true;
}

// Opens a routed shot, selecting its machine first when the filtered list
// does not show it; otherwise holds the route (see HeldShot).
function _openShot(id: number): void {
  if (id === S.primaryShotId) return;
  const row = S.allShots.find(s => s.id === id);
  if (row && !S.shots.some(s => s.id === id)) _showMachine(row.machineId ?? 1);
  if (S.shots.some(s => s.id === id)) {
    window.selectShot?.(id);
    return;
  }
  const waiting = !row && !S.allShotsLoaded;
  _held = { id, shown: S.primaryShotId, waiting };
  if (!row && !waiting) showToast(t('route_shot_missing'));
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
    if (mode === 'shots' && id !== null) _openShot(id);
  } finally {
    _applying = false;
  }
}

// The shot list load calls this once every page is in: a route that waited
// for it opens its shot now or shows the notice.
export function resolveHeldRoute(): void {
  if (!_started || !_held?.waiting) return;
  const { id, shown } = _held;
  _held = null;
  if (S.currentMode !== 'shots' || S.primaryShotId !== shown) return;
  _applying = true;
  try {
    _openShot(id);
  } finally {
    _applying = false;
  }
  syncRoute();
}

// Writes the current view's route to the address bar: another view pushes an
// entry, the same view (another shot, or the shot settling after the start)
// replaces the current one.
export function syncRoute(): void {
  if (!_started || _applying) return;
  const want = _wantedHash();
  _lastHash = want;
  safeSessionStorage.setItem(ROUTE_STORAGE_KEY, want);
  if (location.hash === want) return;
  const shown = parseRoute(location.hash);
  if (shown && shown.mode !== S.currentMode) history.pushState(null, '', want);
  else history.replaceState(history.state, '', want);
}

function _onPopState(): void {
  // Back with a sheet or dialog open closes it and puts the left address back.
  if (_closeTopOverlay()) {
    history.pushState(null, '', _lastHash);
    return;
  }
  _applyRoute(parseRoute(location.hash));
  syncRoute();
}

// Boot step, once the shot list and the status (orders feature) are known.
// `showMachine` selects a machine in the topbar (a routed shot of another
// machine); the boot step passes it in, like the overlay closer.
export function startRouting(closeTopOverlay: () => boolean, showMachine: (machineId: number) => void = () => {}): void {
  if (_started || !_hasHistory()) return;
  _closeTopOverlay = closeTopOverlay;
  _showMachine = showMachine;
  const route = parseRoute(location.hash) ?? parseRoute(safeSessionStorage.getItem(ROUTE_STORAGE_KEY) ?? '');
  if (route) _applyRoute(route);
  _started = true;
  window.addEventListener('popstate', _onPopState);
  // The page's own entry takes the address. A shot list that is still loading
  // fills in its shot later through syncRoute (same entry).
  const want = _wantedHash();
  _lastHash = want;
  safeSessionStorage.setItem(ROUTE_STORAGE_KEY, want);
  if (location.hash !== want) history.replaceState(history.state, '', want);
}
