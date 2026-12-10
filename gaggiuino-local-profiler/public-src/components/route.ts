// Hash routes and the Back button (#2275). Every main view has an address
// (`#/analytics`); the Shots view also names its shot (`#/shots/123`). Only
// the fragment ever changes, never the path, so the addresses work under any
// Home Assistant ingress prefix and never reach the server.
//  - Opening another view adds a history entry. Another shot in the same view
//    only rewrites the current entry, so Back returns to the previous view
//    instead of stepping through every shot looked at.
//  - Back first closes the topmost open sheet or dialog and keeps the view;
//    the boot step passes in the function that does that.
//  - The app's first entry sits on a marked base entry: Back from there
//    leaves the app as before, but only once nothing is open any more.
//  - A reload keeps the address. Home Assistant reloads its own page and
//    recreates the app frame without the fragment, so the last route is also
//    kept for the tab session and used when the address carries none.
// Views and shots are switched through the window globals main.ts already
// sets, so this module stays off the view graph (same as mode.ts).
import { S } from '../state/index.js';
import { safeSessionStorage } from '../storage.js';

export const ROUTE_MODES: readonly string[] = [
  'shots', 'live', 'analytics', 'dialin', 'library', 'maintenance', 'achievements', 'orders', 'settings',
];

export const ROUTE_STORAGE_KEY = 'glp_route';

export interface Route {
  mode: string;
  shotId: number | null;
}

type EntryKind = 'base' | 'app';

const BASE_STATE = { glpRoute: 'base' };
const APP_STATE = { glpRoute: 'app' };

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

function _hasHistory(): boolean {
  return typeof history !== 'undefined' && typeof location !== 'undefined'
    && typeof window !== 'undefined' && typeof window.addEventListener === 'function';
}

function _entryKind(state: unknown): EntryKind | null {
  const kind = (state as { glpRoute?: unknown } | null)?.glpRoute;
  return kind === 'base' || kind === 'app' ? kind : null;
}

function _currentHash(): string {
  return routeHash(S.currentMode, S.primaryShotId);
}

// The orders view only exists while the orders feature is on.
function _available(mode: string): boolean {
  return mode !== 'orders' || S.ordersFeature === true;
}

// Opens the view (and shot) a route names; an unknown or unavailable route
// opens Shots. A shot the list does not hold keeps the current one.
function _applyRoute(route: Route | null): void {
  _applying = true;
  try {
    const mode = route && _available(route.mode) ? route.mode : 'shots';
    if (mode !== S.currentMode) window.switchMode?.(mode);
    const id = route?.shotId ?? null;
    if (mode === 'shots' && id !== null && id !== S.primaryShotId && S.shots.some(s => s.id === id)) {
      window.selectShot?.(id);
    }
  } finally {
    _applying = false;
  }
}

// Writes the current view's route to the address bar: another view pushes an
// entry, the same view (another shot) replaces the current one.
export function syncRoute(): void {
  if (!_started || _applying) return;
  const want = _currentHash();
  _lastHash = want;
  safeSessionStorage.setItem(ROUTE_STORAGE_KEY, want);
  if (location.hash === want) return;
  const shown = parseRoute(location.hash);
  if (shown && shown.mode !== S.currentMode) history.pushState(APP_STATE, '', want);
  else history.replaceState(history.state, '', want);
}

function _onPopState(): void {
  // Back with a sheet or dialog open closes it and puts the left address back.
  if (_closeTopOverlay()) {
    history.pushState(APP_STATE, '', _lastHash);
    return;
  }
  // Nothing open and back on the base entry: leave the app as before.
  if (_entryKind(history.state) === 'base') {
    history.back();
    return;
  }
  _applyRoute(parseRoute(location.hash));
  syncRoute();
}

// Boot step, once the shot list and the status (orders feature) are known.
export function startRouting(closeTopOverlay: () => boolean): void {
  if (_started || !_hasHistory()) return;
  _closeTopOverlay = closeTopOverlay;
  const route = parseRoute(location.hash) ?? parseRoute(safeSessionStorage.getItem(ROUTE_STORAGE_KEY) ?? '');
  if (route) _applyRoute(route);
  _started = true;
  const want = _currentHash();
  if (_entryKind(history.state) === 'app') {
    // A reload of an app entry: the history below it is already set up.
    history.replaceState(history.state, '', want);
  } else {
    history.replaceState(BASE_STATE, '', want);
    history.pushState(APP_STATE, '', want);
  }
  _lastHash = want;
  safeSessionStorage.setItem(ROUTE_STORAGE_KEY, want);
  window.addEventListener('popstate', _onPopState);
}
