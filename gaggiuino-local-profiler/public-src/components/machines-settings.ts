// Multi-machine registry UI (#319, #325) — Settings tab "Maschinen" card:
// list, add, edit, delete and test-connect the machines this GLP instance
// manages, against the /api/machines API added in #317. Also renders the
// topbar machine switcher and drives S.activeMachineId, which
// filterShotsByMachine() (state/index.ts) and applyActiveMachineChange() below
// use to keep the Shots list / Analytics / Live view scoped to the
// selected machine.
import { activeMachineIsPush, isPushMachine } from '../shared/push-machine.js';
import { S, setState, filterShotsByMachine } from '../state/index.js';
import * as machinesApi from '../api/machines.js';
import { getUiPref, setUiPref } from '../ui-prefs.js';
import { t, tHtml } from '../i18n.js';
import { loadMachineProfileList } from '../views/library-profile-editor.js';
import { CHECK_ICON_SVG, CLOSE_ICON_SVG, ICON_TRASH, STAR_ICON_SVG } from '../icons.js';
import { updateStatus } from './status.js';
import { THEME_PRESETS, getThemePreset, resolveTheme } from '../shared/theme-presets.js';
import { migrateLegacyAccent } from '../theme.js';
import { machineIconSvg, machineIconMiniSvg } from '../machine-icon.js';
import { renderTopbarMachineIcon } from './topbar-machine-icon.js';
import { confirmDialog, confirmDiscard } from './confirm-dialog.js';
import { clearFieldInvalid, markFieldInvalid } from './field-error.js';
import { confirmUpdateWithoutBackup, machineBackupsButtonHtml, openMachineBackups } from './machine-backups.js';
import { detailSheetDirty, openDetailSheet, requestCloseDetailSheet } from './detail-sheet.js';
import { localeFor } from '../constants.js';
import { esc as escapeHtml, formatDate, html, joinHtml, safeHttpUrl } from '../utils.js';
import type { Html } from '../utils.js';
import type { MachineRecord } from '../state/index.js';
import type { FirmwareProgress, FirmwareVersion, MachineDeletePreview, MachineSaveInput } from '../api/types.js';
import { safeLocalStorage } from '../storage.js';
import { applySyncStallNotice } from './sync-stall.js';
import { showToast } from './toast.js';

// The edit form's theme selection (a preset key, or custom {a,b} stops), the
// theme preset shape resolveTheme()/getThemePreset() hand back, and the
// machine fields this card reads off S.machines.
interface ThemeSelection { preset?: string | undefined; a?: string | undefined; b?: string | undefined }
interface ThemePreset { key?: string; a: string; b: string }
interface MachineView extends MachineRecord {
  name?: string;
  type?: string;
  theme?: ThemeSelection | null;
  host?: string;
  switchEntity?: string | null;
  hasWaterSensor?: boolean;
  isDefault?: boolean;
}
type FirmwareMigration = NonNullable<FirmwareProgress['migration']>;
interface FirmwarePoll {
  timer?: ReturnType<typeof setTimeout>;
  startedAt: number;
  failCount: number;
  seenActive: boolean;
}
export type FirmwarePollStep =
  | { kind: 'show'; progress: FirmwareProgress }
  | { kind: 'restarting' }
  | { kind: 'wait' }
  | { kind: 'done'; result: 'success' | 'failed' | 'error' | 'timeout'; detail?: string; stage?: string };

// preset key -> i18n label key, e.g. 'ember-espresso' -> 'theme_preset_ember_espresso'.
export function presetLabelKey(key: string): string {
  return `theme_preset_${key.replace(/-/g, '_')}`;
}

// Theme currently selected in the (single, static) machine form — kept as
// module state rather than re-read from the DOM since it isn't a plain
// input value (preset key vs. {a,b} custom colours). Reset in openMachineForm().
let _selectedTheme: ThemeSelection | null = null;

// #2038: whether the machine form is currently inside the shared detail sheet
// rather than in its own place in the Machines card.
let _formInSheet = false;

// #1044: the currently-editing gaggiuino machine's full 'system' settings
// category, as last fetched by loadReleaseChannel() -- kept so
// _saveReleaseChannel() can tell whether the channel changed. Null while a
// fetch is in flight or after a failed one.
let _machineSystemSettings: Record<string, unknown> | null = null;
// The machine id those settings belong to. _saveReleaseChannel() refuses to
// post when it does not match the machine being saved (or is null), so a fast
// switch from machine A to machine B can never write A's settings under B.
let _machineSystemSettingsMachineId: number | null = null;
// Bumped on every loadReleaseChannel() call so an in-flight response for a
// machine the form no longer shows is dropped instead of filling its fields.
let _releaseChannelReqSeq = 0;
// #2598: the release channel the edited GaggiMate reported when the form opened.
let _otaChannel: { machineId: number; channel: string } | null = null;

(function restoreActiveMachine() {
  // #1375: the selection now lives in the shared ui_prefs store (key
  // machine.active); read the old per-device key once and migrate it up.
  let stored = getUiPref<number | 'all'>('machine.active');
  if (stored === undefined) {
    const legacy = safeLocalStorage.getItem('glp_active_machine');
    if (legacy) {
      stored = legacy === 'all' ? 'all' : parseInt(legacy, 10);
      setUiPref('machine.active', stored);
    }
    safeLocalStorage.removeItem('glp_active_machine');
  }
  if (stored !== undefined) S.activeMachineId = stored;
})();

export function setActiveMachine(id: number | 'all'): void {
  setState('activeMachineId', id);
  setUiPref('machine.active', id);
}

/**
 * A machine id that is safe to select. A numeric id is kept only when the
 * loaded machine list contains it, otherwise it falls back to 'all' (#1323).
 * While the list is still empty (not loaded yet) the id is returned unchanged
 * so loadMachines() can validate it once the list arrives. This is the single
 * check shared by loadMachines() and the start-up ui-prefs callback, so a
 * server-supplied id can never bypass it.
 */
export function resolveActiveMachineId(id: number | 'all'): number | 'all' {
  if (typeof id !== 'number' || !S.machines.length) return id;
  return S.machines.some(m => m.id === id) ? id : 'all';
}

// The default machine's id, or null before /api/machines has ever loaded —
// used by views/live.ts to decide whether the currently active machine has
// real live-polling support (only the default machine does, in this round).
export function getDefaultMachineId(): number | null {
  return (S.machines || []).find(m => m.isDefault)?.id ?? null;
}

// #1019: resolves the currently ACTIVE machine object (topbar switcher,
// S.activeMachineId) rather than always the default one -- same
// null/'all'-means-default fallback semantics as views/live.ts's
// _isActiveMachineLiveCapable(), plus falling back to the default machine
// when a stale/removed id no longer matches anything. Reads S.machines/
// S.activeMachineId live on every call, never cached, since both can change
// independently of each other (machine list reload vs. topbar switch).
export function getActiveMachine(): MachineView | null {
  const machines = (S.machines || []) as MachineView[];
  const defaultMachine = machines.find(m => m.isDefault) || null;
  const active = S.activeMachineId;
  if (active == null || active === 'all') return defaultMachine;
  return machines.find(m => m.id === active) || defaultMachine;
}

// #604: parses a validated "#rrggbb" hex string (theme.a/b are guaranteed
// hex by validation by the time they reach here) into {r,g,b}, or null for
// anything else.
const HEX_RE = /^#([0-9a-f]{6})$/i;
function hexToRgb(hex: string | null | undefined): { r: number; g: number; b: number } | null {
  const m = HEX_RE.exec(hex || '');
  if (!m) return null;
  const n = parseInt(m[1] ?? '', 16);
  return { r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255 };
}

// Same relative-luminance formula as glp-card.js's _luminanceOf()
// (GLP-SHARED:contrast v1, sibling glp-lovelace-card repo) — sRGB channels
// linearized then weighted per WCAG. Reused here on raw {r,g,b} rather than
// via a computed-style probe since theme.a/b are already known-hex.
function relativeLuminance({ r, g, b }: { r: number; g: number; b: number }): number {
  const lin = (c: number): number => { c /= 255; return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4; };
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
}

// #2466: the surface accent text is hardest to read on, per theme: the
// lightest dark surface and the darkest light surface (--raised in both,
// public-src/tokens.css). A colour that clears 4.5:1 there clears it on
// every other surface of that theme; test/theme-contrast.test.ts reads the
// surfaces from tokens.css and checks every preset against all of them.
const INK_SURFACE = { dark: { r: 0x23, g: 0x26, b: 0x29 }, light: { r: 0xe6, g: 0xe6, b: 0xe3 } } as const;
const INK_MIN_CONTRAST = 4.5;

function contrastRatio(a: { r: number; g: number; b: number }, b: { r: number; g: number; b: number }): number {
  const x = relativeLuminance(a);
  const y = relativeLuminance(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

function rgbToHsl({ r, g, b }: { r: number; g: number; b: number }): [number, number, number] {
  const [rn, gn, bn] = [r / 255, g / 255, b / 255];
  const max = Math.max(rn, gn, bn);
  const min = Math.min(rn, gn, bn);
  const l = (max + min) / 2;
  if (max === min) return [0, 0, l];
  const d = max - min;
  const s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
  const h = max === rn ? (gn - bn) / d + (gn < bn ? 6 : 0) : max === gn ? (bn - rn) / d + 2 : (rn - gn) / d + 4;
  return [h / 6, s, l];
}

function hslToRgb(h: number, s: number, l: number): { r: number; g: number; b: number } {
  const q = l < 0.5 ? l * (1 + s) : l + s - l * s;
  const p = 2 * l - q;
  const channel = (t: number): number => {
    const u = t < 0 ? t + 1 : t > 1 ? t - 1 : t;
    const v = u < 1 / 6 ? p + (q - p) * 6 * u : u < 1 / 2 ? q : u < 2 / 3 ? p + (q - p) * (2 / 3 - u) * 6 : p;
    return Math.round(v * 255);
  };
  return { r: channel(h + 1 / 3), g: channel(h), b: channel(h - 1 / 3) };
}

const toHex = ({ r, g, b }: { r: number; g: number; b: number }): string =>
  '#' + [r, g, b].map(c => c.toString(16).padStart(2, '0')).join('');

// --accent-ink: the accent used as TEXT (chips, tonal and quiet buttons,
// links). The fill (--accent) stays exactly the configured colour; the ink
// moves along the accent's own hue (HSL lightness, 1 % steps) until it
// clears 4.5:1 on the theme's hardest surface: lighter in the dark theme,
// darker in the light theme. An accent that already clears it is returned
// unchanged. One rule for every preset and every custom machine colour
// (#2466; replaces #1021's hand-picked light-theme table).
export function resolveAccentInk(accentHex: string, isLightTheme: boolean): string {
  const rgb = hexToRgb(accentHex);
  if (!rgb) return accentHex;
  const surface = isLightTheme ? INK_SURFACE.light : INK_SURFACE.dark;
  const [h, s, l0] = rgbToHsl(rgb);
  const step = isLightTheme ? -0.01 : 0.01;
  let l = l0;
  let ink = rgb;
  // Ends at the latest on black (light) or white (dark), which clear both surfaces.
  while (contrastRatio(ink, surface) < INK_MIN_CONTRAST && (isLightTheme ? l > 0 : l < 1)) {
    l = Math.min(1, Math.max(0, l + step));
    ink = hslToRgb(h, s, l);
  }
  return toHex(ink);
}

// #604/#1019: reconciles the ACTIVE machine's per-machine colour theme
// (#594, previously icon-only) into the global --accent-* variables. #1019
// widened this from "only the default machine" to "whichever machine the
// topbar switcher currently has active" (getActiveMachine() above), and
// retired the style.css [data-accent="..."] swatch-preset blocks entirely —
// this function (plus the identical inline-var mechanism the user's own
// Farbschema pick now goes through below) is the SOLE place that sets these
// vars, machine-driven or user-picked alike.
//
// Sets the 5 vars as inline styles on <html>, which always outranks a
// stylesheet rule regardless of cascade order — same "inline style wins"
// pattern glp-card.js's _applySemanticColorContrast() uses. When the active
// machine has no theme of its own, falls back to resolving the user's own
// persisted Farbschema pick (post-migration, see theme.ts's
// migrateLegacyAccent()) instead of just clearing the vars — there is no
// [data-accent] stylesheet fallback to catch that any more.
//
// --accent-text uses the DARKER of the two stops (a flat theme has a===b and
// reduces to a single check) at the same 0.179 WCAG flip-point crossover
// glp-card.js's _applySemanticColorContrast() uses: pure #000/#fff at that
// luminance split is a mathematical guarantee of >=4.58:1 against any
// resulting accent colour, so no need to hand-check each preset/custom value.
// --accent-glow doesn't need the same rigor (it's a low-alpha background
// wash, not text-on-fill contrast) — a flat 15% alpha of the first stop
// matches every existing preset's own glow convention (see style.css).
// --accent-ink comes from resolveAccentInk() above (#2466): the accent moved
// along its own hue until it is readable as text in the current theme.
export function applyActiveMachineAccentTheme(): void {
  const root = document.documentElement;
  // Some test doubles for `document` (and, in principle, any non-browser
  // caller) don't provide documentElement — a no-op here rather than a
  // thrown error, since loadMachines() must still reach
  // applyActiveMachineChange() right after this call regardless.
  if (!root) return;
  const machine = getActiveMachine();
  const machineThemeRaw = (machine?.theme || null);
  const machineTheme = resolveTheme(machineThemeRaw);
  const swatchesEl = document.getElementById('accentSwatches');
  const noteEl = document.getElementById('accentMachineThemeNote');

  // getThemePreset('amber-americano') is a hardcoded, always-present
  // THEME_PRESETS entry, so this chain always resolves — there is no
  // "no accent at all" case left to handle.
  const savedKey = migrateLegacyAccent(safeLocalStorage.getItem('glp_accent_theme')) || 'amber-americano';
  const resolved = (machineTheme || getThemePreset(savedKey) || getThemePreset('amber-americano')) as ThemePreset;
  const rgbA = hexToRgb(resolved.a);
  const rgbB = hexToRgb(resolved.b);
  root.style.setProperty('--accent', resolved.a);
  root.style.setProperty('--accent-from', resolved.a);
  root.style.setProperty('--accent-to', resolved.b);
  const luminances = [rgbA, rgbB].filter((c): c is { r: number; g: number; b: number } => c !== null).map(relativeLuminance);
  const darkest = luminances.length ? Math.min(...luminances) : null;
  if (darkest != null) root.style.setProperty('--accent-text', darkest > 0.179 ? '#000' : '#fff');
  if (rgbA) root.style.setProperty('--accent-glow', `rgba(${rgbA.r},${rgbA.g},${rgbA.b},.15)`);
  // #2466: the text form of the accent, readable in the current theme.
  const isLightTheme = root.dataset?.theme === 'light';
  root.style.setProperty('--accent-ink', resolveAccentInk(resolved.a, isLightTheme));
  // The "disabled" dimmed styling + explainer note are only for when the
  // ACTIVE MACHINE's own theme is actually overriding the picker below --
  // when we fell back to the user's own pick above, that picker still
  // reflects and controls the accent normally.
  swatchesEl?.classList.toggle('accent-swatches-disabled', !!machineTheme);
  if (noteEl) noteEl.style.display = machineTheme ? '' : 'none';
}

// #2284: page load asks for the machine list from several places at once;
// concurrent calls join one request. A call after it finished loads again.
let _machinesLoad: Promise<void> | null = null;

export function loadMachines(): Promise<void> {
  _machinesLoad ??= _loadMachines().finally(() => { _machinesLoad = null; });
  return _machinesLoad;
}

async function _loadMachines(): Promise<void> {
  const list = document.getElementById('machinesList');
  if (list && list.innerHTML === '') list.innerHTML = html`<div class="loading-state">${tHtml('please_wait')}</div>`;
  try {
    const machines = await machinesApi.listMachines();
    if (!machines) return;
    setState('machines', machines);
    // #1323: a remembered machine that is no longer registered (deleted, or
    // pulled in from another device via the shared ui_prefs) must not keep
    // filtering the shot history down to nothing — fall back to "all". Uses the
    // same check as the start-up ui-prefs callback so a late server answer
    // cannot slip a stale id past it.
    if (typeof S.activeMachineId === 'number') {
      const resolved = resolveActiveMachineId(S.activeMachineId);
      if (resolved !== S.activeMachineId) setActiveMachine(resolved);
    }
    if (!S.activeMachineId) {
      const [firstMachine] = machines;
      const def = machines.find(m => m.isDefault) || firstMachine;
      if (def?.id != null) setActiveMachine(def.id);
    }
    renderMachinesList();
    renderMachineSwitcher();
    // #837: unlike renderMachineSwitcher() above, the topbar's ambient icon
    // is shown for every install (including single-machine ones), so this
    // runs unconditionally rather than being folded into that function.
    renderTopbarMachineIcon();
    // #604/#1019: recomputes on every loadMachines() completion (startup,
    // and — since saveMachineForm() on success calls loadMachines() itself —
    // every machine-edit save too) so editing the active machine's theme
    // updates the whole app's accent live, no reload. switchActiveMachine()
    // below has its own direct call for the topbar-switch case, since that
    // doesn't go through loadMachines() at all.
    applyActiveMachineAccentTheme();
    // loadData() and loadMachines() both fire around startup with no fixed
    // order — if shots already loaded before the default machine was known,
    // S.shots was filtered against a null activeMachineId (i.e. unfiltered).
    // #526: also covers a returning session that already has an
    // activeMachineId persisted (so the block above never runs) and was
    // already showing Analytics before this fetch resolved — its
    // machine-comparison card was built with S.machines still empty and had
    // nothing that re-rendered it afterwards. Unconditional and idempotent:
    // a no-op for single-machine installs and for the case where loadData()
    // simply hasn't run yet (S.allShots still empty).
    applyActiveMachineChange();
  } catch {
    if (list) list.innerHTML = html`<div class="loading-state" style="color:var(--err)">${tHtml('error_load')}</div>`;
  }
}

// Topbar switcher (#325) — only shown once >1 machine is registered, so a
// single-machine install never sees it. "All machines" is always the first
// option once the switcher is visible.
export function renderMachineSwitcher(): void {
  const el = document.getElementById('machineSwitcher') as HTMLSelectElement | null;
  if (!el) return;
  // #411: the switcher lives in #content-topbar now (moved out of the old
  // horizontal #mode-bar, removed in the rail redesign) — this element only
  // hides/shows itself; #content-topbar is a small persistent bar (it also
  // hosts #expandSidebarBtn) rather than collapsing itself away, since that
  // visibility would depend on two independently-changing things (this and
  // the sidebar's own collapsed state) for one thin, low-cost bar.
  const machines = (S.machines || []) as MachineView[];
  if (machines.length < 2) {
    el.style.display = 'none'; el.innerHTML = html``;
    return;
  }

  // codeql[js/xss-through-dom] false positive: esc()/escapeHtml() already applied, see #760
  el.innerHTML = html`<option value="all">${escapeHtml(t('machine_switcher_all'))}</option>${joinHtml(
    machines.map(m => html`<option value="${escapeHtml(m.id)}">${escapeHtml(m.name)}</option>`))}`;
  el.value = String(S.activeMachineId ?? 'all');
  el.style.display = '';
}

export function switchActiveMachine(rawValue: string): void {
  const value = rawValue === 'all' ? 'all' : parseInt(rawValue, 10);
  setActiveMachine(value);
  renderTopbarMachineIcon();
  // #1019: the actual bug fix -- switching the topbar machine used to leave
  // the app accent on whichever machine was active before (or the default
  // machine's, pre-#1019), since only loadMachines() ever recomputed it.
  applyActiveMachineAccentTheme();
  applyActiveMachineChange();
}

// Re-filters the cached shot list and refreshes whichever view is
// currently open (#325) — called after switchActiveMachine() and once
// machines first finish loading.
export function applyActiveMachineChange(): void {
  S.shots = filterShotsByMachine(S.allShots || [], S.activeMachineId);
  if (S.shots.length && !S.shots.some(s => s.id === S.primaryShotId)) {
    const last = S.shots.at(-1);
    if (last) S.primaryShotId = last.id;
    S.compareShotId = null;
  }
  // A machine without shots shows the empty state, not the other machine's
  // shot. Before the first load there is nothing to decide yet.
  if (S.allShots?.length) {
    const hasShots = S.shots.length > 0;
    if (!hasShots) S.primaryShotId = S.compareShotId = null;
    const empty = document.getElementById('empty-state');
    const chartArea = document.getElementById('chart-area');
    if (empty) empty.style.display = hasShots ? 'none' : 'flex';
    if (chartArea) chartArea.style.display = hasShots ? 'flex' : 'none';
  }
  // #2451: the sidebar render ends in syncRoute, so it runs once the shown
  // shot is chosen; before, the address kept the previous machine's shot.
  if (window.renderSidebar) window.renderSidebar();
  if (window.updateView) window.updateView();
  if (S.currentMode === 'analytics' && window.initAnalytics) window.initAnalytics();
  // #1759: the Live reference-shot dropdown is built from S.shots, so a
  // machine switch must rebuild it -- reconnecting the stream alone left
  // the previous machine's shots listed.
  if (S.currentMode === 'live') {
    if (window.populateRefSelector) window.populateRefSelector();
    if (window.connectLiveStream) window.connectLiveStream();
  }
  // #334: library bean/grinder lists are filtered by active machine too —
  // re-render so switching machine while already on that tab updates live.
  if (S.currentMode === 'library') {
    if (window.renderBeanList) window.renderBeanList();
    if (window.renderGrinderList) window.renderGrinderList();
  }
  syncProfilesTab();
  // #340: the Library "Profiles" tab shows the active machine's own live
  // profile list — refetch on switch so it doesn't keep showing whichever
  // machine was active when the tab was first opened. Fire-and-forget, but
  // caught (#846) — a network failure here shouldn't surface as an
  // unhandled rejection just because nothing else in this function awaits it.
  loadMachineProfileList().catch(() => {});
  // #464: the topbar status dot/hostname (#railStatusDot/#railMachineName)
  // used to keep showing the default machine's state until the next 30s
  // poll — refresh immediately, scoped to the newly active machine.
  void updateStatus(S.activeMachineId);
}

// #2602: a machine that only sends its shots has no profiles in GLP.
function syncProfilesTab(): void {
  const tab = document.getElementById('libTabProfiles');
  if (!tab) return;
  const push = activeMachineIsPush();
  tab.style.display = push ? 'none' : '';
  if (push && tab.classList?.contains('active')) document.getElementById('libTabBeans')?.click();
}

export function renderMachinesList(): void {
  const list = document.getElementById('machinesList');
  if (!list) return;
  // #1046: any firmware-update poll still running belongs to a row that's
  // about to be torn down below -- stop them all first rather than leave
  // them writing into detached DOM.
  stopAllFirmwarePolls();
  list.innerHTML = html``;
  ((S.machines || []) as MachineView[]).forEach(m => {
    // #334: per-machine shot count, computed client-side from S.allShots
    // (already carries machineId per shot, see ShotRepository) — no backend
    // change needed. A shot with no machineId at all belongs to the default
    // machine, matching the backend's own convention.
    const shotCount = (S.allShots || []).filter(s => (s.machineId ?? 1) === m.id).length;
    const row = document.createElement('div');
    row.className = 'machine-row';
    row.dataset.machineId = String(m.id);
    row.innerHTML = html`
      <button type="button" class="machine-row-main">
        <span class="machine-row-icon">${machineIconMiniSvg(m.theme, m.type)}</span>
        <span class="machine-row-text">
          <span class="machine-row-name">${escapeHtml(m.name)}</span>
          <span class="machine-row-sub">${m.type === 'gaggimate' ? html`GaggiMate` : isPushMachine(m) ? tHtml('settings_machine_type_other') : html`Gaggiuino`}${m.isDefault ? html` · ${tHtml('settings_machine_default')}` : html``} · ${tHtml('settings_machine_shot_count', shotCount)}</span>
        </span>
      </button>
      <span class="badge machine-row-firmware-status">${escapeHtml(t('settings_machine_firmware_checking'))}</span><button type="button" class="btn btn--tonal machine-row-firmware-update" aria-expanded="false" style="display:none"></button>`;
    row.querySelector('.machine-row-main')?.addEventListener('click', () => openMachineForm(m));
    row.querySelector<HTMLElement>('.machine-row-firmware-update')?.addEventListener('click', () => toggleMachineFirmwarePanel(row));
    if (isPushMachine(m)) row.querySelector('.machine-row-firmware-status')?.remove(); // #2602: no connection to ask
    else void loadFirmwareStatus(m.id, row, m.host ?? '');
    // #2351: a re-render keeps the stalled-sync notice the last status poll asked for.
    applySyncStallNotice(row, m.id);
    list.appendChild(row);
  });
}

// Renders the 8 preset swatches + "none" + "custom" as visual colour circles
// (not a bare <select> of names, per #594) and (re-)binds their click
// handlers — cheap enough (10 buttons) to fully re-render on every selection
// change rather than hand-tracking which button needs its `active` class
// toggled.
function renderThemeSwatches(): void {
  const wrap = document.getElementById('machineThemeSwatches');
  if (!wrap) return;
  const isCustom = !!(_selectedTheme && !_selectedTheme.preset);
  wrap.innerHTML = html`
    <button type="button" class="machine-theme-swatch machine-theme-swatch-none${!_selectedTheme ? html` active` : html``}" data-theme-action="none" title="${escapeHtml(t('settings_machine_theme_none'))}" aria-label="${escapeHtml(t('settings_machine_theme_none'))}"></button>
    ${joinHtml(THEME_PRESETS.map(p => html`<button type="button" class="machine-theme-swatch${_selectedTheme?.preset === p.key ? html` active` : html``}" data-theme-action="preset" data-preset-key="${escapeHtml(p.key)}" style="${p.a === p.b ? html`background-color:${escapeHtml(p.a)}` : html`background-image:linear-gradient(135deg,${escapeHtml(p.a)},${escapeHtml(p.b)})`}" title="${escapeHtml(t(presetLabelKey(p.key)))}" aria-label="${escapeHtml(t(presetLabelKey(p.key)))}"></button>`))}
    <button type="button" class="machine-theme-swatch machine-theme-swatch-custom${isCustom ? html` active` : html``}" data-theme-action="custom" title="${escapeHtml(t('settings_machine_theme_custom'))}" aria-label="${escapeHtml(t('settings_machine_theme_custom'))}"></button>`;
  wrap.querySelectorAll<HTMLElement>('[data-theme-action]').forEach(btn => {
    btn.addEventListener('click', () => {
      const action = btn.dataset.themeAction;
      if (action === 'none') _selectedTheme = null;
      else if (action === 'preset') _selectedTheme = { preset: btn.dataset.presetKey };
      else if (action === 'custom') {
        _selectedTheme = (_selectedTheme && !_selectedTheme.preset) ? _selectedTheme : { a: '#f59e0b', b: '#f59e0b' };
      }
      syncThemeFormUI();
    });
  });
}

// #1019: Settings -> Farbschema picker -- renders the same 8 THEME_PRESETS
// as renderThemeSwatches() above (same per-preset swatch markup shape, no
// "none"/"custom" options since this picker always resolves to a concrete
// preset), replacing the old, unrelated 6-swatch static buttons that used
// to live directly in index.html. Marks whichever preset is currently
// persisted to localStorage as .active and wires each button straight to
// window.setAccentTheme() -- there's nothing static left for main.ts to
// delegate a single click listener from, unlike the old swatches.
export function renderAccentSwatches(): void {
  const wrap = document.getElementById('accentSwatches');
  if (!wrap) return;
  const current = migrateLegacyAccent(safeLocalStorage.getItem('glp_accent_theme')) || 'amber-americano';
  wrap.innerHTML = joinHtml(THEME_PRESETS.map(p => html`<button type="button" class="accent-swatch${current === p.key ? html` active` : html``}" data-preset-key="${escapeHtml(p.key)}" style="${p.a === p.b ? html`background-color:${escapeHtml(p.a)}` : html`background-image:linear-gradient(135deg,${escapeHtml(p.a)},${escapeHtml(p.b)})`}" title="${escapeHtml(t(presetLabelKey(p.key)))}" aria-label="${escapeHtml(t(presetLabelKey(p.key)))}"></button>`));
  wrap.querySelectorAll<HTMLElement>('[data-preset-key]').forEach(btn => {
    // setAccentTheme is assigned onto window in main.ts (Object.assign).
    btn.addEventListener('click', () => window.setAccentTheme?.(btn.dataset.presetKey ?? ''));
  });
}

// Keeps the swatch active-states and the custom colour inputs in sync with
// _selectedTheme — called after every selection change (swatch click or
// custom colour/gradient-toggle edit).
function syncThemeFormUI(): void {
  renderThemeSwatches();
  const preview = document.getElementById('machineThemePreview');
  // Reads the type select directly (rather than a second module-level
  // _selectedType) — this function already runs after openMachineForm() has
  // set #machineFormType to the machine's own type (or the 'gaggiuino'
  // default for a new machine), so the DOM value is always current by the
  // time the preview is (re-)rendered.
  const previewType = (document.getElementById('machineFormType') as HTMLSelectElement | null)?.value;
  if (preview) preview.innerHTML = machineIconSvg(_selectedTheme, previewType);
  const customWrap = document.getElementById('machineThemeCustomInputs');
  const isCustom = !!(_selectedTheme && !_selectedTheme.preset);
  if (customWrap) customWrap.style.display = isCustom ? '' : 'none';
  if (!isCustom || !_selectedTheme) return;
  const aInput = document.getElementById('machineThemeCustomA') as HTMLInputElement | null;
  const bInput = document.getElementById('machineThemeCustomB') as HTMLInputElement | null;
  const gradToggle = document.getElementById('machineThemeGradientToggle') as HTMLInputElement | null;
  const isGradient = _selectedTheme.a !== _selectedTheme.b;
  if (aInput) aInput.value = _selectedTheme.a ?? '';
  if (bInput) { bInput.value = _selectedTheme.b ?? ''; bInput.style.display = isGradient ? '' : 'none'; }
  if (gradToggle) gradToggle.checked = isGradient;
}

// Static custom-colour input wiring (#machineThemeCustomA/B, the gradient
// toggle) — wired once from boot/settings.ts, same pattern as
// the other machine form buttons wired there.
export function onThemeCustomColorAChange(): void {
  if (!_selectedTheme || _selectedTheme.preset) return;
  const aInput = document.getElementById('machineThemeCustomA') as HTMLInputElement;
  const gradToggle = document.getElementById('machineThemeGradientToggle') as HTMLInputElement;
  _selectedTheme.a = aInput.value;
  if (!gradToggle.checked) _selectedTheme.b = aInput.value;
  syncThemeFormUI();
}

export function onThemeCustomColorBChange(): void {
  if (!_selectedTheme || _selectedTheme.preset) return;
  _selectedTheme.b = (document.getElementById('machineThemeCustomB') as HTMLInputElement).value;
  syncThemeFormUI();
}

export function onThemeGradientToggleChange(): void {
  if (!_selectedTheme || _selectedTheme.preset) return;
  const gradToggle = document.getElementById('machineThemeGradientToggle') as HTMLInputElement;
  if (!gradToggle.checked) _selectedTheme.b = _selectedTheme.a;
  syncThemeFormUI();
}

function syncWaterSensorRowVisibility(): void {
  const type = (document.getElementById('machineFormType') as HTMLSelectElement | null)?.value;
  const row = document.getElementById('machineWaterSensorRow');
  if (row) row.style.display = type === 'gaggimate' ? '' : 'none';
}

// #1044: the release-channel selector is Gaggiuino-only, same conditional-
// visibility pattern as the water-sensor row above -- but unlike
// hasWaterSensor (a plain field on GLP's own machine record), it proxies
// through the machine's own settings-proxy API (GET/POST
// api/machine/settings), which needs a real, already-saved machineId to
// resolve against. A brand-new, not-yet-saved machine therefore shows no
// release-channel row; editing it again after the initial save does.
// (#1046 moved the firmware-update section that used to live alongside this
// out to each machine's own row in renderMachinesList() above -- see the
// "Firmware update" block below for its row-scoped replacement.)
function syncGaggiuinoOnlyRowsVisibility(): void {
  const type = (document.getElementById('machineFormType') as HTMLSelectElement | null)?.value;
  const id = (document.getElementById('machineFormId') as HTMLInputElement | null)?.value;
  const show = type === 'gaggiuino' && !!id;
  const channelRow = document.getElementById('machineReleaseChannelRow');
  if (channelRow) channelRow.style.display = show ? '' : 'none';
  // #2598: the GaggiMate row only shows once its channel is known.
  const otaRow = document.getElementById('machineOtaChannelRow');
  if (otaRow) otaRow.style.display = type === 'gaggimate' && _otaChannel && String(_otaChannel.machineId) === id ? '' : 'none';
}

// #2598: a GaggiMate reports its release channel with the firmware version.
// Unlike the Gaggiuino channel it is not part of a settings block.
async function loadOtaChannel(machineId: number): Promise<void> {
  const seq = ++_releaseChannelReqSeq;
  const channel = (await machinesApi.getFirmwareVersion(machineId).catch(() => null))?.channel;
  const select = document.getElementById('machineFormOtaChannel') as HTMLSelectElement | null;
  if (seq !== _releaseChannelReqSeq || !channel || !select) return;
  _otaChannel = { machineId, channel };
  select.value = channel;
  syncGaggiuinoOnlyRowsVisibility();
}

async function saveOtaChannel(machineId: number): Promise<void> {
  const row = document.getElementById('machineOtaChannelRow');
  const select = document.getElementById('machineFormOtaChannel') as HTMLSelectElement | null;
  if (!row || !select || row.style.display === 'none') return;
  if (_otaChannel?.machineId !== machineId || select.value === _otaChannel.channel) return;
  const r = await machinesApi.setFirmwareChannel(machineId, select.value).catch(() => null);
  if (!r?.ok) { showToast(t('settings_machine_save_error', r?.status ?? '')); return; }
  _firmwareFetches.delete(machineId); // the next list render asks again
}

// #2280: the label the type select shows for a type ("Gaggiuino",
// "GaggiMate"), which is also that type's default machine name.
function machineTypeLabel(type: string): string {
  const options = (document.getElementById('machineFormType') as HTMLSelectElement | null)?.options;
  if (!options) return '';
  for (const option of Array.from(options)) {
    if (option.value === type) return (option.textContent ?? '').trim();
  }
  return '';
}

// #2280: a name the user has not changed (empty, or still one of the type
// labels) follows the selected type; a name the user typed stays.
function syncNameWithType(): void {
  const nameInput = document.getElementById('machineFormName') as HTMLInputElement | null;
  const select = document.getElementById('machineFormType') as HTMLSelectElement | null;
  if (!nameInput || !select?.options) return;
  const current = nameInput.value.trim();
  const defaults = Array.from(select.options, option => (option.textContent ?? '').trim());
  if (current === '' || defaults.includes(current)) nameInput.value = machineTypeLabel(select.value);
}

export function onMachineTypeChange(): void {
  syncNameWithType();
  syncWaterSensorRowVisibility();
  syncGaggiuinoOnlyRowsVisibility();
  syncPushMachineRows();
}

// #2602: a machine of type "other" has no address and no connection to test;
// it has a token instead, which its firmware sends with every shot.
function syncPushMachineRows(): void {
  const push = (document.getElementById('machineFormType') as HTMLSelectElement | null)?.value === 'other';
  for (const [id, shown] of [['machineHostRow', !push], ['machineFormTestBtn', !push], ['machineIngestRow', push]] as const) {
    const el = document.getElementById(id);
    if (el) el.style.display = shown ? '' : 'none';
  }
}

// Whether the machine in the form already has a token.
let _ingestTokenExists = false;

// The token itself is shown only right after it was created.
function renderIngestToken(token: string, exists: boolean): void {
  const input = document.getElementById('machineIngestToken') as HTMLInputElement | null;
  const result = document.getElementById('machineIngestTokenResult');
  const btn = document.getElementById('machineIngestTokenBtn') as HTMLButtonElement | null;
  if (input) input.value = token;
  if (result) result.style.display = token ? '' : 'none';
  if (btn) btn.textContent = t(exists ? 'settings_machine_ingest_renew' : 'settings_machine_ingest_create');
  _ingestTokenExists = exists;
}

async function loadIngestToken(id: string | number): Promise<void> {
  const createdAt = await machinesApi.getIngestTokenCreatedAt(id).catch(() => null);
  if (String((document.getElementById('machineFormId') as HTMLInputElement).value) !== String(id)) return;
  if ((document.getElementById('machineIngestToken') as HTMLInputElement | null)?.value) return;
  renderIngestToken('', createdAt !== null);
}

// Saves the form first, like the connection test, so a new machine gets its
// token without a second visit.
export async function createMachineIngestToken(): Promise<void> {
  const btn = document.getElementById('machineIngestTokenBtn') as HTMLButtonElement | null;
  if (!btn || btn.disabled) return;
  if (_ingestTokenExists && !await confirmDialog(t('settings_machine_ingest_renew_confirm'))) return;
  btn.disabled = true;
  try {
    const id = await _saveMachine();
    if (id === null) return;
    const idInput = document.getElementById('machineFormId') as HTMLInputElement;
    idInput.value = String(id);
    const token = await machinesApi.createIngestToken(id);
    if (idInput.value !== String(id)) return;
    if (token) renderIngestToken(token, true);
    else showToast(t('settings_machine_ingest_failed'));
    void loadMachines();
  } catch {
    showToast(t('settings_machine_ingest_failed'));
  } finally {
    btn.disabled = false;
  }
}

export function copyMachineIngestToken(): void {
  const input = document.getElementById('machineIngestToken') as HTMLInputElement | null;
  if (!input?.value) return;
  // Without HTTPS the browser has no clipboard; the selected text can be copied by hand.
  input.select();
  navigator.clipboard?.writeText(input.value)
    .then(() => showToast(t('settings_machine_ingest_copied')))
    .catch(() => {});
}

// #1044: GET api/machine/settings?category=system -- the settings-proxy
// route, consumed here for the one field this form edits (releaseChannel).
// Keeps the whole
// fetched object in _machineSystemSettings so _saveReleaseChannel() below
// knows the channel the form started with.
async function loadReleaseChannel(machineId: number): Promise<void> {
  const select = document.getElementById('machineFormReleaseChannel') as HTMLSelectElement | null;
  if (!select) return;
  const seq = ++_releaseChannelReqSeq;
  _machineSystemSettings = null;
  _machineSystemSettingsMachineId = null;
  try {
    const settings = await machinesApi.getMachineSettings(machineId, 'system');
    // The form may have been switched to another machine (or closed) while
    // this was in flight; a later call bumped the counter, so drop the answer.
    if (seq !== _releaseChannelReqSeq) return;
    if (!settings) {
      // Offline/unreachable (the API answers 502): no channel can be saved,
      // so don't let the user pick one (#1762).
      select.disabled = true;
      return;
    }
    // A previous failed load may have disabled the select (#1762).
    select.disabled = false;
    const sys = settings as Record<string, unknown>;
    _machineSystemSettings = sys;
    _machineSystemSettingsMachineId = machineId;
    const ch = Number(sys.releaseChannel);
    select.value = [0, 1, 2].includes(ch) ? String(ch) : '0';
  } catch {
    // Network/offline failure -- no channel can be saved (#1762).
    if (seq !== _releaseChannelReqSeq) return;
    select.disabled = true;
  }
}

// #1044: called from saveMachineForm() after the main machine record has
// already saved successfully. A no-op whenever the release-channel row
// isn't currently shown (GaggiMate, or a machine that hasn't been saved
// yet -- see syncGaggiuinoOnlyRowsVisibility() above), so this is safe to
// call unconditionally on every save.
async function _saveReleaseChannel(machineId: string | number): Promise<void> {
  const row = document.getElementById('machineReleaseChannelRow');
  const select = document.getElementById('machineFormReleaseChannel') as HTMLSelectElement | null;
  if (!row || !select || row.style.display === 'none') return;
  // Post only the settings fetched for the machine actually being saved --
  // after a fast form switch the held object (or null) belongs to another
  // machine, and posting it would overwrite that machine's channel here.
  if (!_machineSystemSettings || _machineSystemSettingsMachineId !== Number(machineId)) return;
  const channel = parseInt(select.value, 10);
  if (channel === Number(_machineSystemSettings.releaseChannel)) return;
  try {
    // The machine takes the whole block, so read it again: the copy from when
    // the form opened would undo settings changed since.
    const current = await machinesApi.getMachineSettings(Number(machineId), 'system');
    if (!current) return;
    await machinesApi.saveMachineSettings('system', { ...current, machineId: Number(machineId), releaseChannel: channel });
  } catch { /* best-effort -- the main machine record already saved either way */ }
}

// ── Firmware update (#1044, moved onto the machines-list row by #1046) ──
// GET api/machine/firmware/version + POST .../update + GET .../progress
// (go/internal/machines/handlers_control.go) -- status/trigger/progress for
// the machine's own OTA flow, unchanged since #1044; only the DOM this talks
// to moved, from the single #machineFormCard to each Gaggiuino machine's own
// row in renderMachinesList() above. There is no SSE push for firmware
// progress on the backend, so this is polling-only throughout.

const FIRMWARE_POLL_INTERVAL_MS = 2000;
// #1876: ~20 minutes of wall clock before giving up inconclusively -- about
// twice the ~9 minutes observed for update plus migration on main-8aaf6f0.
// Wall clock rather than successful polls, so the unreachable stretches (the
// machine reboots several times) count towards it too.
export const FIRMWARE_POLL_MAX_MS = 20 * 60 * 1000;
// #1876: the machine reboots once more right after reporting the migration
// complete, so the badge's status reload waits for that reboot to finish.
export const FIRMWARE_STATUS_RELOAD_DELAY_MS = 15000;
// #2229: after a trigger, how long an ERROR answer is read as the previous
// run's stale status rather than as this run failing. A machine whose last
// update failed keeps answering ERROR until the new run starts; on
// main-7cb0a86 it reported IN_PROGRESS within seconds. Wall clock, like
// FIRMWARE_POLL_MAX_MS.
export const FIRMWARE_ERROR_GRACE_MS = 60 * 1000;

// machineId -> { timer, startedAt, failCount, seenActive } -- one entry per
// machine currently polling update progress. Every Gaggiuino machine's row
// can poll independently now that this lives in the list rather than the
// single-machine-at-a-time edit form, so a Map replaces the old
// _firmwarePollTimer/_firmwarePollMachineId single-poll pair.
const _firmwarePolls = new Map<number, FirmwarePoll>();

// #1876: an active migration always counts as busy, whatever `status` says --
// the machine reports IDLE between the flash and the migration start.
function isMigrationBusy(migration: FirmwareMigration | undefined): boolean {
  return migration?.active === true || String(migration?.state ?? '').toLowerCase() === 'working';
}

export function isFirmwareBusy(p: FirmwareProgress): boolean {
  return String(p.status || '').toUpperCase() === 'IN_PROGRESS' || isMigrationBusy(p.migration);
}

// Machine-provided text ends up in a nowrap toast, so cap it; '' means "the
// firmware reported ERROR without a migration error to explain it".
export function firmwareErrorDetail(p: FirmwareProgress): string | null {
  const raw = p.migration?.error;
  if (typeof raw === 'string' && raw.trim()) return raw.trim().slice(0, 120);
  return String(p.status || '').toUpperCase() === 'ERROR' ? '' : null;
}

export function firmwareProgressPercent(p: FirmwareProgress): number {
  const migrationPercent = p.migration?.percent;
  const raw = isMigrationBusy(p.migration) && typeof migrationPercent === 'number' && Number.isFinite(migrationPercent)
    ? migrationPercent
    : p.progress;
  return Math.round(Math.max(0, Math.min(100, Number(raw) || 0)));
}

// #1876: one poll step, driven by what the machine reports rather than by a
// failure count. Observed on main-8aaf6f0 (2026-11-03): three update stages,
// reboot/unreachable, IDLE with migration.active, a migration outage of about
// four minutes, then SUCCESS with migration complete. Older firmware sends no
// migration at all and goes busy -> idle/success, or busy -> unreachable ->
// idle; the "seen active" rules below cover both shapes.
export function firmwarePollStep(poll: FirmwarePoll, progress: FirmwareProgress | null, now: number): FirmwarePollStep {
  let step: FirmwarePollStep;
  if (progress && isFirmwareBusy(progress)) {
    // Busy wins over an error field: never tell the user it is over while the
    // machine reports an active migration.
    poll.failCount = 0;
    poll.seenActive = true;
    step = { kind: 'show', progress };
  } else if (progress) {
    const detail = firmwareErrorDetail(progress);
    if (detail !== null) {
      // #2229: an ERROR only ends this run once the machine was seen busy in
      // it, or once the trigger had the grace period to take effect. The
      // machine answered, so the unreachable count starts over.
      poll.failCount = 0;
      const stage = firmwareFailedStageKey(progress);
      step = poll.seenActive || now - poll.startedAt >= FIRMWARE_ERROR_GRACE_MS
        ? { kind: 'done', result: 'error', detail, ...(stage ? { stage } : {}) }
        : { kind: 'wait' };
    } else if (poll.seenActive) {
      step = { kind: 'done', result: 'success' };
    } else {
      // Not started yet -- the trigger may just not have reached the machine.
      poll.failCount = 0;
      step = { kind: 'wait' };
    }
  } else if (poll.seenActive) {
    step = { kind: 'restarting' }; // expected reboot or migration outage
  } else {
    poll.failCount++;
    step = poll.failCount >= 3 ? { kind: 'done', result: 'failed' } : { kind: 'wait' };
  }
  if (step.kind !== 'done' && now - poll.startedAt >= FIRMWARE_POLL_MAX_MS) {
    return { kind: 'done', result: 'timeout' };
  }
  return step;
}

export function setFirmwareUpdateBusy(row: HTMLElement, busy: boolean): void {
  const banner = row.querySelector<HTMLElement>('.machine-firmware-update-banner');
  if (banner) banner.style.display = busy ? 'none' : '';
  const btn = row.querySelector<HTMLButtonElement>('.machine-firmware-update-btn');
  if (btn) btn.disabled = busy;
}

function stopFirmwarePolling(machineId: number): void {
  const poll = _firmwarePolls.get(machineId);
  if (poll) { clearTimeout(poll.timer); _firmwarePolls.delete(machineId); }
}

// renderMachinesList() rebuilds every row from scratch on each call -- any
// poll still running against a row that's about to be replaced would just
// keep writing into now-detached DOM, so all of them are stopped up front
// rather than left to leak.
function stopAllFirmwarePolls(): void {
  _firmwarePolls.forEach(poll => clearTimeout(poll.timer));
  _firmwarePolls.clear();
}

// #2284/#2432: renderMachinesList() runs several times during page load. Rows
// of the same machine share one firmware check while it runs and for
// FIRMWARE_REUSE_MS after it settled; a changed host or `fresh` asks again.
export const FIRMWARE_REUSE_MS = 60_000;
const _firmwareFetches = new Map<number, { host: string; request: Promise<FirmwareVersion | null> }>();

async function loadFirmwareStatus(machineId: number, row: HTMLElement, host: string, fresh = false): Promise<void> {
  let entry = _firmwareFetches.get(machineId);
  if (!entry || fresh || entry.host !== host) {
    const created = { host, request: machinesApi.getFirmwareVersion(machineId).catch(() => null) };
    _firmwareFetches.set(machineId, created);
    void created.request.then(() => {
      setTimeout(() => { if (_firmwareFetches.get(machineId) === created) _firmwareFetches.delete(machineId); }, FIRMWARE_REUSE_MS);
    });
    entry = created;
  }
  renderFirmwareRow(machineId, row, await entry.request);
}

// Updates the row's firmware status in place: a neutral badge while checking,
// when the version is unknown or up to date, and the update button (with the
// expand panel lazily inserted right after it) only once an update is actually
// available -- most rows never need that markup at all.
export function renderFirmwareRow(machineId: number, row: HTMLElement, data: FirmwareVersion | null): void {
  const status = row.querySelector<HTMLElement>('.machine-row-firmware-status');
  const update = row.querySelector<HTMLElement>('.machine-row-firmware-update');
  if (!status || !update) return; // row was already replaced by a later renderMachinesList() call
  let panel = row.querySelector<HTMLElement>('.machine-row-firmware-panel');
  // #2700: the machine is off; show what it reported last, without an update
  // button, because no update can start now.
  const last = data && !data.installed ? data.lastKnown : null;
  if (last) {
    const seen = t('settings_machine_firmware_last_known', formatDate(last.readAt, localeFor(S.currentLang), 'short', true));
    panel?.remove();
    if (last.partial && last.installedFrontend) {
      update.style.display = 'none';
      showPartialFirmwareStatus(status, `${t('settings_machine_firmware_partial', last.installed, last.installedFrontend)} ${seen}`);
      return;
    }
    showFirmwareStatus(status, update, t('settings_machine_firmware_badge_current', last.installed));
    status.title = seen;
    return;
  }
  if (!data || !data.installed) {
    showFirmwareStatus(status, update, data ? t('settings_machine_firmware_unknown') : t('settings_machine_firmware_check_failed'));
    status.removeAttribute('title');
    panel?.remove();
    return;
  }
  // #2229: controller and frontend on different hashes = a half-finished
  // update. The row shows a warning badge, next to the update button when the
  // latest release is known.
  const partialText = data.partial && data.installedFrontend
    ? t('settings_machine_firmware_partial', data.installed, data.installedFrontend)
    : null;
  if (data.updateAvailable && data.latest) {
    update.textContent = t('settings_machine_firmware_badge_update', data.latest);
    update.title = t('settings_machine_firmware_update_available', data.latest);
    if (partialText) showPartialFirmwareStatus(status, partialText);
    else status.style.display = 'none';
    update.style.display = '';
    if (!panel) {
      update.insertAdjacentHTML('afterend', renderFirmwarePanelHtml());
      update.setAttribute('aria-expanded', 'false');
      panel = row.querySelector<HTMLElement>('.machine-row-firmware-panel');
      if (!panel) return;
      (panel.querySelector('.machine-firmware-update-btn') as HTMLElement).addEventListener('click', () => void triggerMachineFirmwareUpdate(machineId, row));
    }
    const msgEl = panel.querySelector('.machine-firmware-update-msg');
    const linkEl = panel.querySelector<HTMLAnchorElement>('.machine-firmware-changelog-link');
    if (msgEl) msgEl.textContent = partialText ?? t('settings_machine_firmware_update_available', data.latest);
    if (linkEl) linkEl.href = safeHttpUrl(data.releaseUrl) ?? '#';
  } else if (partialText) {
    showPartialFirmwareStatus(status, partialText);
    update.style.display = 'none';
    panel?.remove();
  } else {
    showFirmwareStatus(status, update, t('settings_machine_firmware_badge_current', data.installed), !!data.latest);
    status.title = t('settings_machine_firmware_installed', data.installed);
    panel?.remove();
  }
}

// #2094: checking, unknown or up to date is a status badge (green only
// when up to date); only an available update shows the button.
function showFirmwareStatus(status: HTMLElement, update: HTMLElement, text: string, upToDate = false): void {
  status.textContent = text;
  status.className = upToDate ? 'badge badge--ok machine-row-firmware-status' : 'badge machine-row-firmware-status';
  status.style.display = '';
  update.style.display = 'none';
}

// #2229: warning badge for a half-finished update; the full text sits in the
// badge title and in the expanded panel's message.
function showPartialFirmwareStatus(status: HTMLElement, text: string): void {
  status.textContent = t('settings_machine_firmware_badge_partial');
  status.className = 'badge badge--warn machine-row-firmware-status';
  status.title = text;
  status.style.display = '';
}

function renderFirmwarePanelHtml(): Html {
  return html`<span class="machine-row-firmware-panel" style="display:none">
    <span class="machine-firmware-update-banner">
      <span class="machine-firmware-update-msg"></span>
      <a class="machine-firmware-changelog-link" href="#" target="_blank" rel="noopener">${escapeHtml(t('update_changelog'))}</a>
      <button type="button" class="btn btn--primary machine-firmware-update-btn">${escapeHtml(t('settings_machine_firmware_update_btn'))}</button>
    </span>
    <span class="machine-firmware-progress-bar" style="display:none">
      <span class="machine-firmware-progress-label"></span>
      <span class="sync-progress-track" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-label="${tHtml('machine_system_updating')}"><span class="sync-progress-fill"></span></span>
    </span>
    <span class="machine-firmware-power-hint" style="display:none">${escapeHtml(t('settings_machine_firmware_keep_powered'))}</span>
  </span>`;
}

// Wired to the row's update button, which only shows once an update is
// available (the only state that ever grows a panel to expand).
function toggleMachineFirmwarePanel(row: HTMLElement): void {
  const panel = row.querySelector<HTMLElement>('.machine-row-firmware-panel');
  if (!panel) return;
  const update = row.querySelector<HTMLElement>('.machine-row-firmware-update');
  const show = panel.style.display === 'none';
  panel.style.display = show ? '' : 'none';
  update?.setAttribute('aria-expanded', String(show));
}

// skipBackup is only ever true on the resend after the user confirmed updating
// without the settings backup GLP takes first (#1878).
export async function triggerMachineFirmwareUpdate(machineId: number, row: HTMLElement, skipBackup = false): Promise<void> {
  setFirmwareUpdateBusy(row, true);
  // A reload mid-update re-renders the banner with an enabled button even
  // though the machine is still flashing -- adopt the running update instead
  // of posting a second one.
  try {
    const current = await machinesApi.getFirmwareProgress(machineId);
    if (current && isFirmwareBusy(current)) {
      startFirmwarePolling(machineId, row, true);
      return;
    }
  } catch { /* fall through and post the update as usual */ }
  try {
    const r = await machinesApi.triggerFirmwareUpdate(machineId, skipBackup);
    if (!r.ok) {
      const data = await r.json().catch(() => ({})) as {
        error?: string; id?: number; reachable?: boolean; code?: string;
      };
      // #1878: the backup before the update failed, so nothing started. Only
      // the user's explicit yes in the confirm dialog resends without one.
      if (data.code === 'pre_update_backup_failed' && !skipBackup) {
        setFirmwareUpdateBusy(row, false);
        if (await confirmUpdateWithoutBackup()) await triggerMachineFirmwareUpdate(machineId, row, true);
        return;
      }
      showToast(t('settings_machine_firmware_trigger_failed', data.error || r.status));
      setFirmwareUpdateBusy(row, false);
      return;
    }
    startFirmwarePolling(machineId, row);
  } catch {
    showToast(t('settings_machine_firmware_trigger_failed', ''));
    setFirmwareUpdateBusy(row, false);
  }
}

function startFirmwarePolling(machineId: number, row: HTMLElement, seenActive = false): void {
  stopFirmwarePolling(machineId);
  setFirmwareUpdateBusy(row, true);
  const poll: FirmwarePoll = { startedAt: Date.now(), failCount: 0, seenActive };
  _firmwarePolls.set(machineId, poll);
  void _pollFirmwareProgressTick(machineId, row, poll);
}

// #1876: the machine reboots to apply the OTA and again for the migration, so
// an unreachable stretch after active progress is expected and is shown as
// "restarting", not counted as a failure. Only an ERROR answer, a migration
// error, an unreachable machine that never started, or the wall-clock cap ends
// the poll without success.
async function _pollFirmwareProgressTick(machineId: number, row: HTMLElement, poll: FirmwarePoll): Promise<void> {
  // A stale cycle (row replaced by a later renderMachinesList() call, or a
  // second trigger click that restarted polling for this machine) must not
  // keep writing into now-irrelevant DOM/state -- mirrors the connection
  // test's own still-current-machine guard.
  if (_firmwarePolls.get(machineId) !== poll) return;
  let progress: FirmwareProgress | null = null;
  try {
    progress = await machinesApi.getFirmwareProgress(machineId);
  } catch { /* treated as unreachable, same as null */ }
  if (_firmwarePolls.get(machineId) !== poll) return; // went stale while the fetch was in flight

  const step = firmwarePollStep(poll, progress, Date.now());
  if (step.kind === 'show') {
    renderFirmwareProgressBar(row, step.progress);
  } else if (step.kind === 'restarting') {
    renderFirmwareRestarting(row);
  } else if (step.kind === 'done') {
    finishFirmwarePolling(machineId, row, step.result, step.detail, step.stage);
    return;
  }
  poll.timer = setTimeout(() => void _pollFirmwareProgressTick(machineId, row, poll), FIRMWARE_POLL_INTERVAL_MS);
}

function finishFirmwarePolling(
  machineId: number,
  row: HTMLElement,
  result: 'success' | 'failed' | 'error' | 'timeout',
  detail?: string,
  stage?: string,
): void {
  stopFirmwarePolling(machineId);
  renderFirmwareProgressBar(row, null);
  if (result === 'success') {
    showToast(t('settings_machine_firmware_update_success_toast'));
    row.querySelector<HTMLElement>('.machine-row-firmware-panel')?.remove();
    const status = row.querySelector<HTMLElement>('.machine-row-firmware-status');
    const update = row.querySelector<HTMLElement>('.machine-row-firmware-update');
    if (status && update) {
      showFirmwareStatus(status, update, t('settings_machine_firmware_checking'));
      status.removeAttribute('title');
    }
    // The banner stays gone until the status reload says an update is
    // available again, so it can never offer a second start in between.
    setTimeout(() => void loadFirmwareStatus(machineId, row, ((S.machines || []) as MachineView[]).find(m => m.id === machineId)?.host ?? '', true), FIRMWARE_STATUS_RELOAD_DELAY_MS);
    return;
  }
  setFirmwareUpdateBusy(row, false);
  if (result === 'failed') {
    showToast(t('settings_machine_firmware_update_failed_toast'));
  } else if (result === 'error') {
    // #2229: name the failed stage when the machine sends no error text, and
    // keep the message in the row, where the banner is visible again.
    let message = t('settings_machine_firmware_update_failed_toast');
    if (detail) message = t('settings_machine_firmware_migration_failed_toast', detail);
    else if (stage) message = t('settings_machine_firmware_stage_failed_toast', t(stage));
    showToast(message);
    const msgEl = row.querySelector('.machine-firmware-update-msg');
    if (msgEl) msgEl.textContent = message;
  } else {
    showToast(t('settings_machine_firmware_update_timeout_toast'));
  }
}

// update-all flashes several components one after another, each restarting
// its own 0-100% cycle, and progress.type names the component currently
// being flashed. Codes come from the firmware's own REST API doc
// (GET /api/firmware/progress, field notes): C_FW | F_FW | F_FS. Without
// naming the stage, a component boundary reads as the bar silently
// resetting to 0% (#1085).
const FIRMWARE_STAGE_KEYS: Record<string, string> = {
  C_FW: 'settings_machine_firmware_stage_c_fw',
  F_FW: 'settings_machine_firmware_stage_f_fw',
  F_FS: 'settings_machine_firmware_stage_f_fs',
  D_FW: 'settings_machine_firmware_stage_d_fw', // GaggiMate (#2598)
};

// #2229: the stage label key of the step that was running when the machine
// reported ERROR, from the progress `type` only; null when the type is absent
// or unknown. migration.state is deliberately not read: on main-7cb0a86 it
// stayed "error" through a whole successful update, so it says nothing about
// the current run.
export function firmwareFailedStageKey(p: FirmwareProgress): string | null {
  return FIRMWARE_STAGE_KEYS[String(p.type || '').toUpperCase()] ?? null;
}

// #2510: on main-12fe499 the two frontend stages each reported 0 % for about
// two minutes before the first percent came. Showing that 0 % reads as stuck,
// so a stage without progress is shown as preparing. A running migration keeps
// its own label and percentage.
function isFirmwareStagePreparing(progress: FirmwareProgress | null | undefined, pct: number): boolean {
  return pct === 0 && !isMigrationBusy(progress?.migration);
}

// Named stage when the firmware reports a type this build knows, the plain
// "updating firmware" label otherwise -- an unrecognised (or absent) type
// must still render something sane rather than an empty label.
export function firmwareProgressLabel(progress: FirmwareProgress | null | undefined, pct: number): string {
  if (isMigrationBusy(progress?.migration)) {
    const op = String(progress?.migration?.operation ?? '').trim().slice(0, 80);
    return t('settings_machine_firmware_migration_label', op, pct);
  }
  const stageKey = FIRMWARE_STAGE_KEYS[String(progress?.type || '').toUpperCase()];
  if (isFirmwareStagePreparing(progress, pct)) {
    return `${t(stageKey ?? 'machine_system_updating')} · ${t('backup_progress_preparing')}`;
  }
  return stageKey
    ? t('settings_machine_firmware_progress_stage_label', t(stageKey), pct)
    : t('settings_machine_firmware_progress_label', pct);
}

// Hide-when-null / label+fill-width progress bar, reusing the shared
// .sync-progress-track/.sync-progress-fill classes (style.css), just
// against this row panel's own bar/label elements instead of the sidebar's.
function renderFirmwareProgressBar(row: HTMLElement, progress: FirmwareProgress | null): void {
  const bar = row.querySelector<HTMLElement>('.machine-firmware-progress-bar');
  if (!bar) return;
  const hint = row.querySelector<HTMLElement>('.machine-firmware-power-hint');
  if (!progress) {
    bar.style.display = 'none';
    if (hint) hint.style.display = 'none';
    return;
  }
  const label = bar.querySelector('.machine-firmware-progress-label');
  const fill = bar.querySelector<HTMLElement>('.sync-progress-fill');
  const track = bar.querySelector<HTMLElement>('.sync-progress-track');
  const pct = firmwareProgressPercent(progress);
  const preparing = isFirmwareStagePreparing(progress, pct);
  // While preparing the bar has no value: it moves, and aria-valuenow is absent.
  track?.classList.toggle('indeterminate', preparing);
  if (preparing) track?.removeAttribute('aria-valuenow');
  else track?.setAttribute('aria-valuenow', String(pct));
  if (fill) fill.style.width = `${pct}%`;
  if (label) label.textContent = firmwareProgressLabel(progress, pct);
  bar.style.display = '';
  if (hint) hint.style.display = '';
}

// The machine is unreachable between reboots: keep the bar (and the
// keep-powered hint) visible, but say what is actually happening.
function renderFirmwareRestarting(row: HTMLElement): void {
  const bar = row.querySelector<HTMLElement>('.machine-firmware-progress-bar');
  if (!bar) return;
  const label = bar.querySelector('.machine-firmware-progress-label');
  if (label) label.textContent = t('settings_machine_firmware_restarting');
  const hint = row.querySelector<HTMLElement>('.machine-firmware-power-hint');
  bar.style.display = '';
  if (hint) hint.style.display = '';
}

// #2038: the machine dialog's ⋯ menu. A saved machine's only per-machine
// actions that are not part of editing live here, in their old row order;
// "Edit" is the row tap that opened the dialog, so it has no entry.
export function machineDialogActionsHtml(m: MachineView): Html {
  // #2172: every entry has an icon; Delete sits after a separator when an entry is above it.
  const entriesAbove = m.type === 'gaggiuino' || !m.isDefault;
  return html`<details class="lib-sheet-more machine-dialog-more">
  <summary aria-label="${tHtml('lib_sheet_more')}">⋯</summary>
  <div class="lib-sheet-menu-list">
    ${m.type === 'gaggiuino' || m.type === 'gaggimate' ? machineBackupsButtonHtml() : html``}
    ${!m.isDefault ? html`<button type="button" class="lib-sheet-menu-item machine-set-default-btn">${STAR_ICON_SVG} ${tHtml('settings_machine_set_default')}</button>` : html``}
    ${entriesAbove ? html`<span class="lib-sheet-menu-sep"></span>` : html``}
    <button type="button" class="lib-sheet-menu-item del machine-delete-btn">${ICON_TRASH} ${tHtml('settings_machine_delete')}</button>
  </div>
</details>`;
}

// The Backups sheet's desktop popover anchor: the machine's row, looked up at
// click time because the list may have been re-rendered while the dialog was
// open (e.g. by Test). The id is numeric, so the selector cannot be injected.
function _machineRow(id: number): HTMLElement | null {
  return document.getElementById('machinesList')?.querySelector<HTMLElement>(`.machine-row[data-machine-id="${id}"]`) ?? null;
}

export function wireMachineDialogActions(root: HTMLElement, m: MachineView): void {
  const foldMenu = (): void => {
    const menu = root.querySelector<HTMLDetailsElement>('.machine-dialog-more');
    if (menu) menu.open = false;
  };
  const backups = root.querySelector<HTMLElement>('.machine-backups-btn');
  backups?.addEventListener('click', () => {
    foldMenu();
    const open = (): void => { void openMachineBackups(m.id, _machineRow(m.id)); };
    if (!detailSheetDirty()) { open(); return; }
    void confirmDiscard().then(discard => { if (discard) open(); });
  });
  const makeDefault = root.querySelector<HTMLButtonElement>('.machine-set-default-btn');
  makeDefault?.addEventListener('click', () => {
    foldMenu();
    // The list re-renders with the new subtitle, and the dialog has no further
    // use for the now-pointless action.
    makeDefault.hidden = true;
    void setDefaultMachine(m.id);
  });
  root.querySelector<HTMLElement>('.machine-delete-btn')?.addEventListener('click', () => {
    foldMenu();
    void deleteMachine(m.id, m.name ?? '');
  });
}

// #1547: the machine form's fields are static in index.html; this module only
// reads/writes them, so it renders no field and has no accessible name to add.
//
// #2038: unless `inline`, the form opens in the shared detail sheet — a centred
// dialog on desktop, a bottom sheet on phones — with its ⋯ menu for a saved
// machine. The setup wizard passes `inline` to keep the form in its own slot.
export function openMachineForm(machine?: MachineView | null, opts: { inline?: boolean } = {}): void {
  const card = document.getElementById('machineFormCard');
  if (!card) return;
  (document.getElementById('machineFormId') as HTMLInputElement).value = String(machine?.id || '');
  (document.getElementById('machineFormName') as HTMLInputElement).value = machine?.name || '';
  (document.getElementById('machineFormType') as HTMLSelectElement).value = machine?.type || 'gaggiuino';
  // #2280: a new machine starts with its type's default name.
  if (!machine?.name) syncNameWithType();
  (document.getElementById('machineFormHost') as HTMLInputElement).value = machine?.host || '';
  clearFieldInvalid(document.getElementById('machineFormName'));
  clearFieldInvalid(document.getElementById('machineFormHost'));
  (document.getElementById('machineFormSwitch') as HTMLInputElement).value = machine?.switchEntity || '';
  (document.getElementById('machineFormWaterSensor') as HTMLInputElement).checked = machine?.hasWaterSensor || false;
  (document.getElementById('machineFormTestResult') as HTMLElement).textContent = '';
  _selectedTheme = machine?.theme || null;
  syncThemeFormUI();
  syncWaterSensorRowVisibility();
  _otaChannel = null;
  _releaseChannelReqSeq++; // drop an answer still on its way for another machine
  syncGaggiuinoOnlyRowsVisibility();
  syncPushMachineRows();
  renderIngestToken('', false);
  if (machine?.id && isPushMachine(machine)) void loadIngestToken(machine.id);
  _machineSystemSettings = null;
  // #2422: a machine without host (the seeded default of a fresh install)
  // cannot answer its settings; asking would only log a 502.
  if (machine?.id && machine.type === 'gaggiuino' && machine.host) {
    void loadReleaseChannel(machine.id);
  } else if (machine?.id && machine.type === 'gaggimate' && machine.host) {
    void loadOtaChannel(machine.id);
  }
  _formSaved = JSON.stringify(_formPayload());
  if (!opts.inline) {
    openDetailSheet({
      title: machine?.name || t('settings_machines_add'),
      dialog: true,
      body: html``,
      content: card,
      ...(machine?.id ? { actions: machineDialogActionsHtml(machine) } : {}),
      dirty: () => _formInSheet && _formDirty(),
      onClose: () => {
        _formInSheet = false;
        card.style.display = 'none';
      },
    });
    _formInSheet = true;
    if (machine?.id) {
      const host = document.getElementById('detailSheet');
      if (host && typeof host.querySelector === 'function') wireMachineDialogActions(host, machine);
    }
  }
  // Must stay last: without a sheet host openDetailSheet() runs onClose at
  // once, and the form still has to end up shown (as the tests expect).
  card.style.display = '';
}

// #2038: the form lives in the detail sheet while it is open, so closing the
// form has to close the sheet too.
export function closeMachineForm(): void {
  const card = document.getElementById('machineFormCard');
  if (card) card.style.display = 'none';
  if (_formInSheet) {
    _formInSheet = false;
    requestCloseDetailSheet();
  }
}

// The generated request schema leaves theme.preset/a/b plain-optional, while
// the form's ThemeSelection marks them optional-with-undefined (the swatch and
// colour-input handlers assign straight from possibly-absent DOM values). Drop
// the absent keys so the form value satisfies the request schema without a
// cast; JSON.stringify already omitted undefined values, so the body is
// unchanged. openapi.yaml and the generated schema.gen.ts are intentionally
// left as-is: their theme object already matches the Go Theme's omitempty shape
// (three plain-optional strings) and openapi-typescript emits optional
// properties without an explicit `| undefined`, so the spec cannot express the
// form's values; the mismatch is resolved here, at the request boundary.
function themeForSave(theme: ThemeSelection | null): NonNullable<MachineSaveInput['theme']> | null {
  if (!theme) return null;
  const out: NonNullable<MachineSaveInput['theme']> = {};
  if (theme.preset !== undefined) out.preset = theme.preset;
  if (theme.a !== undefined) out.a = theme.a;
  if (theme.b !== undefined) out.b = theme.b;
  return out;
}

// #2279: Go refuses a blank name or host with a code; the form shows that
// answer at the field it names instead of in the result line.
const MACHINE_FIELD_ERRORS: Record<string, { field: string; key: string }> = {
  name_required: { field: 'machineFormName', key: 'settings_machine_name_required' },
  host_required: { field: 'machineFormHost', key: 'settings_machine_host_required' },
};

function _formPayload(): MachineSaveInput {
  const type = (document.getElementById('machineFormType') as HTMLSelectElement).value as NonNullable<MachineSaveInput['type']>;
  return {
    name: (document.getElementById('machineFormName') as HTMLInputElement).value.trim(),
    type,
    host: (document.getElementById('machineFormHost') as HTMLInputElement).value.trim(),
    switchEntity: (document.getElementById('machineFormSwitch') as HTMLInputElement).value.trim() || null,
    theme: themeForSave(_selectedTheme),
    hasWaterSensor: type === 'gaggimate' ? ((document.getElementById('machineFormWaterSensor') as HTMLInputElement | null)?.checked || false) : false,
  };
}

// #2625: what the form would save, to tell whether something was changed. The
// release channel loads after the form opened, so it counts against the
// channel the machine reported.
let _formSaved = '';
function _formDirty(): boolean {
  if (JSON.stringify(_formPayload()) !== _formSaved) return true;
  const id = Number((document.getElementById('machineFormId') as HTMLInputElement).value);
  const picked = (field: string): string => (document.getElementById(field) as HTMLSelectElement | null)?.value ?? '';
  if (_otaChannel?.machineId === id) return picked('machineFormOtaChannel') !== _otaChannel.channel;
  if (!_machineSystemSettings || _machineSystemSettingsMachineId !== id) return false;
  return Number(picked('machineFormReleaseChannel')) !== (Number(_machineSystemSettings.releaseChannel) || 0);
}

// #727: shared by saveMachineForm() and testMachineForm() so the
// payload-building/fetch logic (and the SSRF-guard error surfacing from
// #336) lives in exactly one place. Returns the saved machine's id on
// success (the form field's existing value when editing, the server's
// newly-assigned id when creating), or null when the save failed; the form
// then already shows why (#2279: Go's name/host verdict at the field).
//
// #731: no machine save starts a shot-history sync, the poller's regular
// sync picks the machine up -- so both callers save the same way.
async function _saveMachine(): Promise<string | number | null> {
  const id = (document.getElementById('machineFormId') as HTMLInputElement).value;
  const payload = _formPayload();
  const sent = JSON.stringify(payload);
  const resultEl = document.getElementById('machineFormTestResult');
  // #2448: a blank name or host is refused by Go anyway (#2279), so the form
  // marks the field at once instead of sending a request known to fail.
  const missing = !payload.name ? MACHINE_FIELD_ERRORS.name_required : !payload.host && !isPushMachine(payload) ? MACHINE_FIELD_ERRORS.host_required : undefined;
  if (missing) {
    if (resultEl) resultEl.textContent = '';
    markFieldInvalid(document.getElementById(missing.field), t(missing.key));
    return null;
  }
  const r = await machinesApi.saveMachine(id || null, payload);
  if (r.ok) {
    _formSaved = sent;
    const data = await r.json().catch(() => ({})) as { error?: string; id?: number; reachable?: boolean };
    return id || data?.id || null;
  }
  // #336: used to fail silently here (no visible error at all), which made
  // the SSRF-guard-blocks-LAN-hosts bug far harder to diagnose than it
  // needed to be — always surface the server's actual error now.
  const data = await r.json().catch(() => ({})) as { error?: string; code?: string };
  const fieldError = data.code ? MACHINE_FIELD_ERRORS[data.code] : undefined;
  if (fieldError) {
    if (resultEl) resultEl.textContent = '';
    markFieldInvalid(document.getElementById(fieldError.field), t(fieldError.key));
    return null;
  }
  if (resultEl) resultEl.textContent = data.code === 'type_has_shots' ? t('settings_machine_type_has_shots') : t('settings_machine_save_error', data.error || r.status);
  return null;
}

// #2521: Go sorts a failed connection test into a code; the form adds one
// sentence for it. An unknown or missing code shows "Not reachable" alone.
const TEST_FAIL_HINTS: Record<string, string> = {
  no_answer: 'settings_machine_test_no_answer',
  dns: 'settings_machine_test_dns',
  refused: 'settings_machine_test_refused',
  bad_response: 'settings_machine_test_bad_response',
};

// #727: shared by testMachineForm() — runs the connection test against a
// known machine id and renders the result into #machineFormTestResult.
//
// #734 review: #733 removed testMachineForm()'s auto-close, so the form
// (and the still-clickable machines list behind it) can now stay open long
// enough for the user to switch to editing a *different* machine while this
// test is still in flight — openMachineForm() overwrites #machineFormId
// synchronously, so by the time this resolves the form may no longer be
// showing the machine that was actually tested. Re-check #machineFormId
// still matches before writing the result, so a stale in-flight test can't
// land its result under the wrong machine's name/host.
async function _testMachine(id: string | number): Promise<void> {
  const resultEl = document.getElementById('machineFormTestResult');
  if (!resultEl) return;
  resultEl.textContent = t('settings_machine_testing');
  try {
    const r = await machinesApi.testMachine(id);
    const data = await r.json().catch(() => ({})) as { code?: string; reachable?: boolean };
    const hintKey = data.code ? TEST_FAIL_HINTS[data.code] : undefined;
    const hint = hintKey ? html`<br>${tHtml(hintKey)}` : html``;
    if (String((document.getElementById('machineFormId') as HTMLInputElement).value) !== String(id)) return;
    resultEl.innerHTML = data.reachable
      ? html`${CHECK_ICON_SVG} ${tHtml('settings_machine_test_ok')}`
      : html`${CLOSE_ICON_SVG} ${tHtml('settings_machine_test_fail')}${hint}`;
  } catch {
    if (String((document.getElementById('machineFormId') as HTMLInputElement).value) !== String(id)) return;
    resultEl.innerHTML = html`${CLOSE_ICON_SVG} ${tHtml('settings_machine_test_fail')}`;
  }
}

export async function saveMachineForm(): Promise<void> {
  const id = await _saveMachine();
  if (id !== null) {
    // #1044: a no-op unless the release-channel row is actually shown (see
    // syncGaggiuinoOnlyRowsVisibility()) -- safe to call unconditionally.
    await _saveReleaseChannel(id);
    await saveOtaChannel(Number(id));
    closeMachineForm();
    void loadMachines();
    // #748: dedicated signal for an *explicit* save, separate from the
    // generic 'machines' state that testMachineForm()'s implicit
    // save-before-test also triggers via loadMachines() — the setup wizard
    // subscribes to this one so "Test connection" can't prematurely close it.
    setState('machineExplicitSave' as Parameters<typeof setState>[0], id);
  }
}

// #753: reassigns the default machine, then reloads so both this list's
// badge/actions and getDefaultMachineId() consumers (views/live.ts,
// applyDefaultMachineAccentTheme() below) pick up the change.
export async function setDefaultMachine(id: number): Promise<void> {
  try {
    const r = await machinesApi.setDefaultMachine(id);
    if (r.ok) void loadMachines();
    else showToast(t('error_generic', r.status));
  } catch (e) {
    showToast(t('error_generic', (e as Error).message));
  }
}

// #753/#2316: a machine delete removes the machine's data, so the confirm
// names what goes (the counts the server's preview reports). The backend can
// still refuse (the default machine, or the last remaining one) -- that
// refusal is surfaced via showToast rather than silently doing nothing, same
// as the sync-failed toast pattern in components/status.ts. A refusal answers
// with a code; the text is ours, never the server's English message.
const DELETE_REFUSED_KEYS: Record<string, string> = {
  default_machine: 'settings_machine_delete_default_blocked',
  last_machine: 'settings_machine_delete_last_blocked',
};

async function showDeleteRefusal(r: Response): Promise<void> {
  const body = await r.json().catch(() => ({})) as { code?: string };
  const key = (body.code && DELETE_REFUSED_KEYS[body.code]) || 'settings_machine_delete_failed';
  showToast(t(key));
}

// #2316: deleting a machine deletes all of its data. The server counts what
// goes (and refuses the default or only machine); the dialog names it, so
// nothing is deleted unseen.
export async function deleteMachine(id: number, name: string): Promise<void> {
  const preview = await machinesApi.getMachineDeletePreview(id);
  if (!preview.ok) { await showDeleteRefusal(preview); return; }
  const c = await preview.json() as MachineDeletePreview;
  const message = t('settings_machine_delete_data_confirm', name, c.shots, c.maintenanceLog, c.profiles, c.orders);
  if (!await confirmDialog(message, { confirmLabel: t('lib_btn_delete'), destructive: true })) return;
  const r = await machinesApi.deleteMachine(id);
  if (r.ok) { closeMachineForm(); void loadMachines(); void window.loadData?.(); return; }
  await showDeleteRefusal(r);
}

// #729: saves first (create or update, same as saveMachineForm()) so a
// not-yet-saved machine can be tested too, then runs the connection test
// against the now-known id and shows the result inline.
//
// #733: unlike saveMachineForm(), this deliberately does NOT close the
// form -- testing is meant to be an in-place check the user can react to
// (e.g. fix a bad host and test again) without losing their place. #729
// originally auto-closed it to mirror Save, but that turned out to be
// confusing for a *test* action; only the explicit Save button closes now.
//
// #731: this save is only a means to get a testable id; like every machine
// save it does not start a shot import.
//
// #730 review: the form stays open (and clickable) while the request is in
// flight -- a double-click used to re-enter _saveMachine() with
// #machineFormId still empty (never written back after the first save),
// turning a single "new machine" save into two POSTs. Fixed two ways: the
// id is written back into the DOM the moment the first save succeeds (so
// even a concurrent second call would PUT, not POST again), and the button
// itself is disabled for the whole in-flight window so a second click can't
// start a second call in the first place.
export async function testMachineForm(): Promise<void> {
  const btn = document.getElementById('machineFormTestBtn') as HTMLButtonElement | null;
  if (btn) btn.disabled = true;
  const id = await _saveMachine();
  if (id === null) {
    if (btn) btn.disabled = false;
    return;
  }
  // #730: raw (uncoerced) write-back — the DOM stringifies it anyway, and the
  // id may still be the server's numeric one on create.
  (document.getElementById('machineFormId') as HTMLInputElement).value = id as string;
  await _testMachine(id);
  void loadMachines();
  if (btn) btn.disabled = false;
}
