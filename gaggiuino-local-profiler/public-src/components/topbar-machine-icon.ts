// Topbar ambient machine-status widget (#837) — the animated "Instrument"
// icon (machine-icon.ts's machineIconAnimatedSvg(), #811) gets a second,
// permanent home in the app topbar (#content-topbar) so its brewing/steaming
// states are visible on every tab, not only while the Live view happens to
// be open and its own #liveMachineIcon panel isn't currently hidden behind
// the running-shot chart (see views/live.ts's handleLiveData()).
//
// Fully independent from views/live.ts's own icon instance: a separate SSE
// subscription (registered alongside live.ts's, in boot/data.ts), its
// own _lastPreheat tracking and its own cached-SVG-per-machine-id state. The
// two only share the pure resolveMachineIconState() translator and the
// setMachineIconMode()/machineIconAnimatedSvg() renderers, all in
// machine-icon.ts — #902 made isSteaming/isFlushing real signals sourced via
// the backend's deriveMachineState() (go/internal/system/derive.go) from
// sensorSnap.steamActive/sysState.operationMode, so steaming and flushing
// are now told apart from heating and from each other, not just inferred
// from temperature.
import { isPushMachine } from '../shared/push-machine.js';
import { S } from '../state/index.js';
import { t } from '../i18n.js';
import { isTokenRateLimited } from '../api/transport.js';
import { esc, html, joinHtml } from '../utils.js';
import { machineIconAnimatedSvg, setMachineIconMode, resolveMachineIconState,
         MACHINE_ICON_LIVE_CLASS } from '../machine-icon.js';
import type { MachineIconMode } from '../machine-icon.js';
import { renderCoffeeHistory } from './coffee-history.js';

function host(): HTMLElement | null {
  return document.getElementById('topbarMachineIcon');
}

// #2038: the Settings verdict is a second host of this widget — the same icon
// painted into #settingsMachineIcon. Only the easter-egg code below stays
// topbar-only and uses host() directly.
const HOSTS: readonly (readonly [string, string])[] = [
  ['topbarMachineIcon', 'topbar-machine-icon'],
  ['settingsMachineIcon', 'settings-verdict-icon'],
];

function iconHosts(): { el: HTMLElement; base: string }[] {
  const out: { el: HTMLElement; base: string }[] = [];
  for (const [id, base] of HOSTS) {
    const el = document.getElementById(id);
    if (el) out.push({ el, base });
  }
  return out;
}

// Rebuilt only when the active machine actually changes (theme/kind) — same
// caching convention as live.ts's machineIconEl(), so a state change
// mid-animation never restarts it. The class reset below mirrors
// machineIconEl()'s own host.className reset on rebuild: the freshly
// inserted SVG has no is-* state classes yet (renders as the plain 'off'
// look) until the next SSE tick or fallback poll re-applies the real state —
// same brief transient views/live.ts's own icon already has after a machine
// switch, not a new regression here.
let _iconFor: unknown = null;

function iconMachine() {
  return (S.machines || []).find(m => m.id === S.activeMachineId)
      || (S.machines || []).find(m => m.isDefault)
      || (S.machines || [])[0];
}

// SSE live data drives the icon only for the default machine (#952), so only
// while the icon shows that one. The stream also carries the machine a Live
// tab watches (#2247); those payloads are filtered by machineId below. A
// single-machine install always counts as default.
function iconShowsDefaultMachine(): boolean {
  const machines = S.machines || [];
  if (machines.length <= 1) return true;
  const machine = iconMachine();
  return !machine || machine.isDefault === true;
}

// #2247: the stream also carries the machine a Live tab watches; only the
// default machine's payloads drive this icon. No machineId (older servers,
// demo frames) counts as the default machine.
function isDefaultMachinePayload(payload: unknown): boolean {
  const id = (payload as { machineId?: unknown } | null)?.machineId;
  if (typeof id !== 'number') return true;
  const def = (S.machines || []).find(m => m.isDefault)?.id;
  return def === undefined || id === def;
}

let _lastSnapshot: unknown = null;

export function renderTopbarMachineIcon(): void {
  const hosts = iconHosts();
  if (!hosts.length) return;
  const machine = iconMachine();
  const id = machine?.id ?? null;
  if (_iconFor !== id || hosts.some(h => !h.el.firstChild)) {
    for (const { el, base } of hosts) {
      el.className = `${base} ${MACHINE_ICON_LIVE_CLASS}`;
      el.innerHTML = machineIconAnimatedSvg(machine?.theme, machine?.type);
      // #2433: the animated readout is decoration; the button's aria-label names it.
      el.firstElementChild?.setAttribute('aria-hidden', 'true');
    }
    _iconFor = id;
    if (S.sseActive && iconShowsDefaultMachine()) _applyState(_lastSnapshot);
  }
  renderSettingsVerdict();
}

let _lastPreheat: unknown = null;

// SSE push — registered once in boot/data.ts, independent of
// live.ts's own handlers for the same two event types (multiple listeners
// per event are supported, see sse.ts's onEvent()).
export function handleTopbarLiveSnapshotEvent(msg: unknown): void {
  if (!isDefaultMachinePayload(msg)) return;
  _lastSnapshot = msg;
  if (!iconShowsDefaultMachine()) return;
  _applyState(msg);
}

export function handleTopbarPreheatUpdateEvent(preheat: unknown): void {
  if (!isDefaultMachinePayload(preheat)) return;
  _lastPreheat = preheat;
  if (!iconShowsDefaultMachine()) return;
  // #1383: resolve against the last live snapshot, not null — a preheat event
  // carries no reachability of its own, so dropping it would re-light an icon
  // whose machine we already know is off.
  _applyState(_lastSnapshot);
}

// Kept so the verdict can derive its sentence from the same mode the icon shows.
let _lastMode: MachineIconMode = 'off';

function _applyState(msg: unknown): void {
  const { mode, heatFraction } = resolveMachineIconState(msg, _lastPreheat);
  _lastMode = mode;
  for (const { el } of iconHosts()) setMachineIconMode(el, mode, heatFraction);
  renderSettingsVerdict();
}

// Fallback when SSE isn't active — components/status.ts's updateStatus()
// calls this with its /api/status response's machineReachable field, the
// same source #railStatusDot already uses. Coarse on/off only: without a
// live telemetry stream there's no heat-fraction/brewing/steaming detail to
// show. 'hot' (steady full colour, no per-state animation) stands in for
// "on, detail unknown" — the same default resolveMachineIconState() itself
// falls back to once a machine is reachable but reports neither isLive nor
// an active preheat.
// #1383: only a positive reachable === true earns that colour. Unknown
// reachability (null/undefined, which a default machine's status can report
// when it never knew) stays 'off', matching resolveMachineIconState()'s own
// treatment of unknown reachability.
export function syncTopbarMachineIconFallback(reachable: unknown): void {
  if (S.sseActive && iconShowsDefaultMachine()) return;
  const hosts = iconHosts();
  if (!hosts.length) return;
  _lastMode = reachable === true ? 'hot' : 'off';
  for (const { el } of hosts) setMachineIconMode(el, _lastMode, 1);
  renderSettingsVerdict();
}

/**
 * The Settings verdict's one sentence (#2038). No machine or an empty host
 * means nothing is set up yet; otherwise the same mode the icon shows decides
 * between connected and off/not reachable.
 */
export function settingsVerdictTitle(
  // The index signature matters: with only optional properties the shape is a
  // weak type, and MachineRecord exposes name/host solely through its own
  // index signature, so it would share no property with it (TS2559).
  machine: { name?: unknown; host?: unknown; [key: string]: unknown } | undefined,
  mode: string,
): string {
  const name = typeof machine?.name === 'string' ? machine.name : '';
  if (isPushMachine(machine)) return t('settings_verdict_other', name);
  if (!machine || !machine.host) return t('settings_verdict_setup');
  if (mode === 'off') return t('settings_verdict_off', name);
  return t('settings_verdict_on', name);
}

export function renderSettingsVerdict(): void {
  const title = document.getElementById('settingsVerdictTitle');
  if (!title) return;
  // #2410: a rate-limited token fetch left the machine list unloaded, so
  // "No machine set up yet" and a count of 0 would be wrong: name the cause.
  const noToken = isTokenRateLimited();
  title.textContent = noToken ? t('token_rate_limited_title') : settingsVerdictTitle(iconMachine(), _lastMode);
  const count = (S.machines || []).length;
  const num = document.getElementById('settingsMachineCount');
  if (num) num.textContent = noToken ? '–' : String(count);
  const lbl = document.getElementById('settingsMachineCountLbl');
  if (lbl) lbl.textContent = noToken ? '' : t('settings_verdict_machines', count);
}

// Easter egg (#837): 7 clicks within 3s triggers a short, reversible
// rainbow burst — no new persistent state.
//
// #886: this used to be a `::after` overlay blended on top of the finished
// icon (style.css's now-removed .topbar-machine-icon-easter-egg), which
// read as a filter slapped over the machine rather than the machine's own
// colour changing. animateGradientRainbow() below instead rotates the
// icon's own hot-gradient `<stop>` colours (`.mi-grad-a`/`.mi-grad-b`,
// machine-icon.ts) directly, so RGB mode is genuinely the machine's theme
// cycling through the hue wheel.
const EASTER_EGG_CLICKS = 7;
const EASTER_EGG_WINDOW_MS = 3000;
const EASTER_EGG_DURATION_MS = 2500;
const RAINBOW_PERIOD_MS = 3000; // one full hue rotation
const RAINBOW_HUE_SPAN = 40;    // degrees between the two stops, keeps the two-tone gradient look while it rotates
const RAINBOW_SAT = 85;
const RAINBOW_LIGHT = 50;

function hslToHex(h: number, s: number, l: number): string {
  s /= 100; l /= 100;
  const k = (n: number): number => (n + h / 30) % 12;
  const a = s * Math.min(l, 1 - l);
  const f = (n: number): number => l - a * Math.max(-1, Math.min(k(n) - 3, Math.min(9 - k(n), 1)));
  const toHex = (x: number): string => Math.round(255 * x).toString(16).padStart(2, '0');
  return `#${toHex(f(0))}${toHex(f(8))}${toHex(f(4))}`;
}

// Rotates one icon's `.mi-grad-a`/`.mi-grad-b` stop colours through the hue
// wheel starting now. `durationMs` null means loop forever (the panel icon)
// until .stop() is called; a number auto-restores the original colours and
// calls `onDone` once elapsed (the topbar burst). Respects
// prefers-reduced-motion by applying one static rainbow hue instead of
// animating — matches this app's rule that decorative motion, not just
// state-carrying motion, still needs a reduced-motion fallback.
interface RainbowHandle {
  stop: () => void;
}

function animateGradientRainbow(
  el: Element,
  { durationMs = null, onDone = null }: { durationMs?: number | null; onDone?: (() => void) | null } = {},
): RainbowHandle | null {
  const stopA = el.querySelector('.mi-grad-a');
  const stopB = el.querySelector('.mi-grad-b');
  if (!stopA || !stopB) return null;
  const origA = stopA.getAttribute('stop-color') ?? '';
  const origB = stopB.getAttribute('stop-color') ?? '';
  const restore = (): void => {
    stopA.setAttribute('stop-color', origA);
    stopB.setAttribute('stop-color', origB);
  };
  const setHue = (hue: number): void => {
    stopA.setAttribute('stop-color', hslToHex((hue - RAINBOW_HUE_SPAN + 360) % 360, RAINBOW_SAT, RAINBOW_LIGHT));
    stopB.setAttribute('stop-color', hslToHex((hue + RAINBOW_HUE_SPAN) % 360, RAINBOW_SAT, RAINBOW_LIGHT));
  };
  if (window.matchMedia?.('(prefers-reduced-motion: reduce)').matches) {
    setHue(0);
    if (durationMs != null) setTimeout(() => { restore(); onDone?.(); }, durationMs);
    return { stop: restore };
  }
  const start = performance.now();
  let rafId: number | null = null;
  function tick(now: number): void {
    const elapsed = now - start;
    if (durationMs != null && elapsed >= durationMs) {
      restore();
      onDone?.();
      return;
    }
    setHue((elapsed / RAINBOW_PERIOD_MS) * 360 % 360);
    rafId = requestAnimationFrame(tick);
  }
  rafId = requestAnimationFrame(tick);
  return { stop() { if (rafId != null) cancelAnimationFrame(rafId); restore(); } };
}

let _clickTimes: number[] = [];
let _topbarRainbow: RainbowHandle | null = null;

export function handleTopbarMachineIconClick(): void {
  const el = host();
  if (!el) return;
  const now = Date.now();
  _clickTimes = _clickTimes.filter(ts => now - ts < EASTER_EGG_WINDOW_MS);
  _clickTimes.push(now);
  if (_clickTimes.length < EASTER_EGG_CLICKS) return;
  _clickTimes = [];
  _topbarRainbow?.stop(); // restart if a previous burst is still playing
  _topbarRainbow = animateGradientRainbow(el, {
    durationMs: EASTER_EGG_DURATION_MS,
    onDone: () => { _topbarRainbow = null; },
  });
  openEasterEggPanel();
}

// The panel's own icon copy is a second, independent instance (its own
// cached SVG, no SSE wiring) — it only ever needs to show one thing: the
// active machine, permanently colour-cycling via the same gradient-rotation
// as the topbar burst above (animateGradientRainbow()), just looping for as
// long as the panel stays open instead of the burst's fade-out/auto-stop —
// the panel itself is the "off switch" (closeEasterEggPanel() stops it). No
// new persistent state, no analytics, nothing recorded — see this module's
// top-of-file note and #845: intentionally never mentioned in
// CHANGELOG.md/whats-new.js, DOCS or release notes, it's meant to stay a secret.
let _panelIconFor: unknown = null;
let _panelRainbow: RainbowHandle | null = null;
let _coffeeHistoryStop: (() => void) | null = null;

function panelHost(): HTMLElement | null {
  return document.getElementById('easterEggPanelIcon');
}

function renderPanelIcon(): void {
  const el = panelHost();
  if (!el) return;
  const machine = (S.machines || []).find(m => m.id === S.activeMachineId)
               || (S.machines || []).find(m => m.isDefault)
               || (S.machines || [])[0];
  const id = machine?.id ?? null;
  if (_panelIconFor !== id || !el.firstChild) {
    // #848: must keep the position:relative easter-egg-panel-icon class —
    // machineIconAnimatedSvg()'s own clip-paths rely on it, and it keeps the
    // 140px icon box from resolving against the next positioned ancestor up
    // (.easter-egg-panel itself, position:fixed; inset:0 — the whole
    // viewport).
    el.className = `easter-egg-panel-icon ${MACHINE_ICON_LIVE_CLASS}`;
    el.innerHTML = machineIconAnimatedSvg(machine?.theme, machine?.type);
    // #2433: the animated readout is decoration; the button's aria-label names it.
    el.firstElementChild?.setAttribute('aria-hidden', 'true');
    _panelIconFor = id;
    _panelRainbow?.stop();
    _panelRainbow = animateGradientRainbow(el);
  }
  // #1383: this panel is decorative and always shows the active machine
  // coloured, so the resolver's 'off' -- which now also covers a null
  // snapshot (no live message yet), even with an active preheat -- is
  // rendered as the steady 'hot' look rather than a dark icon.
  const { mode, heatFraction } = resolveMachineIconState(null, _lastPreheat);
  setMachineIconMode(el, mode === 'off' ? 'hot' : mode, heatFraction || 1);
}

function machineLabel(): string {
  if (S.activeMachineId == null || S.activeMachineId === 'all') return t('machine_switcher_all');
  const machine = (S.machines || []).find(m => m.id === S.activeMachineId);
  const name = machine?.name;
  return typeof name === 'string' ? name : t('machine_switcher_all');
}

function renderPanelStats(): void {
  const el = document.getElementById('easterEggPanelStats');
  if (!el) return;
  const version = document.getElementById('glpVersionBadge')?.textContent?.trim() || '–';
  const rows: [string, string][] = [
    [t('easter_egg_stat_version'), version],
    [t('easter_egg_stat_connection'), S.sseActive ? t('easter_egg_stat_sse_live') : t('easter_egg_stat_sse_poll')],
    [t('machine_switcher_title'), machineLabel()],
  ];
  // codeql[js/xss-through-dom] false positive: esc()/escapeHtml() already applied, see #760
  el.innerHTML = joinHtml(rows.map(([label, value]) => html`<dt>${esc(label)}</dt><dd>${esc(value)}</dd>`));
}

export function openEasterEggPanel(): void {
  const panel = document.getElementById('easterEggPanel');
  if (!panel) return;
  renderPanelIcon();
  // renderPanelIcon() only (re)starts the rainbow when it rebuilds the SVG
  // (machine changed) — a reopen of the same machine's panel needs its own
  // restart since closeEasterEggPanel() below stops the previous loop.
  const el = panelHost();
  if (el && !_panelRainbow) _panelRainbow = animateGradientRainbow(el);
  renderPanelStats();
  const historyHost = document.getElementById('easterEggHistory');
  if (historyHost) _coffeeHistoryStop = renderCoffeeHistory(historyHost);
  panel.style.display = 'flex';
  document.getElementById('easterEggPanelCloseBtn')?.focus();
}

export function closeEasterEggPanel(): void {
  const panel = document.getElementById('easterEggPanel');
  if (!panel) return;
  panel.style.display = 'none';
  _panelRainbow?.stop();
  _panelRainbow = null;
  _coffeeHistoryStop?.();
  _coffeeHistoryStop = null;
}

// Called once from the boot code (boot/*.ts), not at module-import time — this
// module is imported by test files (via machines-settings.ts/status.js)
// under Node/vitest, where `document` doesn't exist.
export function bindEasterEggPanelEscape(): void {
  document.addEventListener('keydown', e => {
    if (e.key !== 'Escape') return;
    const panel = document.getElementById('easterEggPanel');
    if (panel && panel.style.display !== 'none') closeEasterEggPanel();
  });
}
