// Configurable mobile bottom navigation (#443) — replaces the 8 hand-authored
// bnShots/bnLive/.../bnSettings buttons that used to be split hardcoded
// across #bottom-nav (4 main-bar buttons) and #moreSheet (4 "Mehr" buttons)
// in index.html. Same 8 DOM ids, same icons, same #bottom-nav-item/
// .more-sheet-item classes — only WHERE each id ends up (main bar vs. Mehr
// sheet) is now driven by a user-chosen, localStorage-persisted order
// instead of being fixed in markup. mode.ts's active-state toggling and
// status.ts's Live/Orders capability gating both keep reading these ids via
// getElementById() exactly as before and need no changes.
import { S } from '../state/index.js';
import { t, tHtml } from '../i18n.js';
import { esc, html } from '../utils.js';
import type { Html } from '../utils.js';
import { switchMode } from './mode.js';

export const STORAGE_KEY = 'glp_bottom_nav_config';
export const MAX_MAIN_BAR = 4;

export interface NavItem {
  id: string;
  i18nKey: string;
  label: string;
  iconPaths: Html;
  hasLiveDot?: boolean;
  hiddenByDefault?: boolean;
}

// Canonical list of all 8 possible nav destinations, in the same order
// they appeared in the old static markup (main-bar 4, then Mehr-sheet 4).
// iconPaths is the raw inner SVG markup (paths/circles only) so the same
// icon can be wrapped differently for a main-bar button (.bn-icon, 20px,
// class "rail-icon") vs. a Mehr-sheet row (class "rail-icon sm") without
// duplicating the vector data.
export const NAV_ITEMS: NavItem[] = [
  { id: 'shots', i18nKey: 'nav_shots', label: 'Shots',
    iconPaths: html`<path d="M17 8h1a3 3 0 0 1 0 6h-1M4 8h13v7a4 4 0 0 1-4 4H8a4 4 0 0 1-4-4V8z"/><path d="M8 2v2M12 2v2"/>` },
  { id: 'live', i18nKey: 'nav_live', label: 'Live', hasLiveDot: true, hiddenByDefault: true,
    iconPaths: html`<path d="M22 12h-4l-3 9L9 3l-3 9H2"/>` },
  { id: 'library', i18nKey: 'nav_library', label: 'Bibliothek',
    iconPaths: html`<path d="M2 4h6a4 4 0 0 1 4 4v13a3 3 0 0 0-3-3H2zM22 4h-6a4 4 0 0 0-4 4v13a3 3 0 0 1 3-3h7z"/>` },
  { id: 'analytics', i18nKey: 'nav_analytics', label: 'Statistiken',
    iconPaths: html`<path d="M6 20v-5M12 20V9M18 20V4"/>` },
  { id: 'dialin', i18nKey: 'nav_dialin', label: 'Dial-In',
    iconPaths: html`<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="5"/><circle cx="12" cy="12" r="1"/>` },
  { id: 'maintenance', i18nKey: 'nav_maintenance', label: 'Wartung',
    iconPaths: html`<path d="M14.7 6.3a4.8 4.8 0 0 0-6.4 6.4L3 18l3 3 5.3-5.3a4.8 4.8 0 0 0 6.4-6.4l-3 3-2.7-2.7z"/>` },
  // #812: no hiddenByDefault here on purpose — that flag is for a capability
  // that gets revealed later by other code (status.ts un-hides Live/Orders
  // once the machine/orders capability is known). Achievements has no such
  // gate, and nothing would ever un-hide it, so it would render permanently
  // invisible in the "Mehr" sheet too, not just absent from the main bar.
  // Placement in the main bar is already config-driven (getBottomNavConfig()
  // only returns ids from an explicit user selection or DEFAULT_MAIN_BAR,
  // neither of which can contain a brand-new id) — a new destination always
  // lands in the "Mehr" sheet by construction, so existing users' main-bar
  // layout can't shift under them regardless of this flag.
  { id: 'achievements', i18nKey: 'nav_achievements', label: 'Achievements',
    iconPaths: html`<path d="M12 3 14.6 8.3 20.4 9.2 16.2 13.3 17.2 19 12 16.3 6.8 19 7.8 13.3 3.6 9.2 9.4 8.3z"/>` },
  { id: 'orders', i18nKey: 'nav_orders', label: 'Bestellungen', hiddenByDefault: true,
    iconPaths: html`<path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4a2 2 0 0 0 1-1.73z"/><path d="m3.3 7 8.7 5 8.7-5"/><path d="M12 22V12"/>` },
  { id: 'settings', i18nKey: 'nav_settings', label: 'Einstellungen',
    iconPaths: html`<path d="M4 8h10M18 8h2M4 16h2M10 16h10"/><circle cx="16" cy="8" r="2"/><circle cx="8" cy="16" r="2"/>` },
];

const NAV_ITEM_MAP: Record<string, NavItem> = Object.fromEntries(NAV_ITEMS.map(i => [i.id, i]));
export const ALL_IDS = NAV_ITEMS.map(i => i.id);

// #2285: a destination whose feature the server reports off (S.ordersFeature
// from GET /api/status) is neither offered in the nav editor nor kept in the
// main bar. null = not known yet, so nothing is dropped before the first poll.
function isOffered(id: string): boolean {
  return id !== 'orders' || S.ordersFeature !== false;
}

// Today's fixed set, reproduced exactly whenever the stored config is
// missing, empty or corrupted — the regression-safety-net default.
export const DEFAULT_MAIN_BAR = ['shots', 'live', 'library', 'analytics'];

function bnDomId(id: string): string {
  return 'bn' + id.charAt(0).toUpperCase() + id.slice(1);
}

// Parses+validates the persisted main-bar selection: drops unknown/duplicate
// ids, forces "shots" to always be present and first (#431 — it's the
// mandatory primary mobile screen), and caps the result at MAX_MAIN_BAR.
// Same JSON-blob-with-try/catch-fallback convention as state/index.ts's
// dialinSession/profileDialinSession.
export function getBottomNavConfig(): string[] {
  let parsed: unknown = null;
  try {
    parsed = JSON.parse(localStorage.getItem(STORAGE_KEY) || 'null');
  } catch { /* leave parsed at its null initializer */ }
  if (!Array.isArray(parsed) || parsed.length === 0) return [...DEFAULT_MAIN_BAR];

  const seen = new Set<string>();
  const valid: string[] = [];
  for (const id of parsed as unknown[]) {
    if (typeof id !== 'string' || !NAV_ITEM_MAP[id] || seen.has(id) || !isOffered(id)) continue;
    seen.add(id);
    valid.push(id);
  }
  if (valid.length === 0) return [...DEFAULT_MAIN_BAR];

  const withoutShots = valid.filter(id => id !== 'shots');
  return ['shots', ...withoutShots].slice(0, MAX_MAIN_BAR);
}

export function setBottomNavConfig(ids: unknown): string[] {
  const normalized: unknown[] = Array.isArray(ids) ? ids : [];
  const seen = new Set<string>();
  const valid: string[] = [];
  for (const id of normalized) {
    if (typeof id !== 'string' || !NAV_ITEM_MAP[id] || seen.has(id)) continue;
    seen.add(id);
    valid.push(id);
  }
  const withoutShots = valid.filter(id => id !== 'shots');
  const finalIds = ['shots', ...withoutShots].slice(0, MAX_MAIN_BAR);
  try { localStorage.setItem(STORAGE_KEY, JSON.stringify(finalIds)); } catch { /* ignore */ }
  return finalIds;
}

function buildIcon(item: NavItem, sizeClass: string): Html {
  const dot = item.hasLiveDot ? html`<span class="live-dot"></span>` : html``;
  return html`<svg class="${esc(sizeClass)}" viewBox="0 0 24 24" aria-hidden="true">${item.iconPaths}</svg>${dot}`;
}

function buildMainBarButton(item: NavItem): HTMLButtonElement {
  const btn = document.createElement('button');
  btn.className = 'bottom-nav-item';
  btn.id = bnDomId(item.id);
  if (item.hiddenByDefault) btn.style.display = 'none';
  btn.innerHTML = html`<span class="bn-icon" aria-hidden="true">${buildIcon(item, 'rail-icon')}</span><span class="bn-label" data-i18n="${esc(item.i18nKey)}">${tHtml(item.i18nKey)}</span>`;
  return btn;
}

function buildMoreSheetButton(item: NavItem): HTMLButtonElement {
  const btn = document.createElement('button');
  btn.className = 'more-sheet-item';
  btn.id = bnDomId(item.id);
  if (item.hiddenByDefault) btn.style.display = 'none';
  btn.innerHTML = html`${buildIcon(item, 'rail-icon sm')}<span data-i18n="${esc(item.i18nKey)}">${tHtml(item.i18nKey)}</span>`;
  return btn;
}

// "Mehr" sheet open/close (#403, mobile) — moved here from main.ts since the
// sheet is now owned by this module's render function.
export function toggleMoreSheet(): void {
  const open = (document.getElementById('moreSheet') as HTMLElement).classList.toggle('open');
  (document.getElementById('more-sheet-backdrop') as HTMLElement).classList.toggle('visible', open);
  (document.getElementById('bnMore') as HTMLElement).setAttribute('aria-expanded', open ? 'true' : 'false');
}

export function closeMoreSheet(): void {
  (document.getElementById('moreSheet') as HTMLElement).classList.remove('open');
  (document.getElementById('more-sheet-backdrop') as HTMLElement).classList.remove('visible');
  (document.getElementById('bnMore') as HTMLElement).setAttribute('aria-expanded', 'false');
}

function onNavClick(id: string): void {
  switchMode(id);
}

function onMoreSheetClick(id: string): void {
  closeMoreSheet();
  switchMode(id);
}

// Reflects `mode` as .active across all 8 bn* ids plus bnMore. Each bn* id
// is a direct mode-name match (mode names equal NAV_ITEMS ids); bnMore
// lights up instead whenever the active id's button currently lives inside
// #moreSheet — a DOM containment check rather than a static list of mode
// names, since #443 made main-bar-vs-Mehr placement user-configurable (a
// mode that defaults into the sheet, e.g. "maintenance", can now render in
// the main bar instead, and vice versa; a hardcoded mode-name list would
// desync from wherever the item actually renders).
//
// Exported so mode.ts's switchMode() calls this directly instead of
// duplicating the projection inline — this used to be a private
// applyActiveState() re-run after every renderBottomNav() rebuild (nav
// re-renders replace the DOM nodes, which would otherwise drop whichever
// bn* button was showing .active), and mode.ts had its own separate,
// hardcoded copy of the same logic; keeping one implementation avoids the
// two copies drifting out of sync.
export function applyBottomNavActiveState(mode: string): void {
  ALL_IDS.forEach(id => {
    document.getElementById(bnDomId(id))?.classList.toggle('active', mode === id);
  });
  const activeEl = document.getElementById(bnDomId(mode));
  const moreSheetEl = document.getElementById('moreSheet');
  const inMoreSheet = !!(activeEl && moreSheetEl && moreSheetEl.contains(activeEl));
  document.getElementById('bnMore')?.classList.toggle('active', inMoreSheet);
}

// Builds #bottom-nav (main-bar items + the always-present "Mehr" control)
// and #moreSheet (everything not currently in the main bar) from the
// persisted config. Capability gating (Live/Orders visibility) is untouched
// here — every one of the 8 ids is always rendered somewhere, with the same
// hiddenByDefault inline display:none the old static markup used, and
// status.ts's updateStatus()/updatePowerButton() (which run right after
// this on every load, and again on every ~30s poll) apply the real
// show/hide state on top, same as before.
export function renderBottomNav(): void {
  const bar = document.getElementById('bottom-nav');
  const sheet = document.getElementById('moreSheet');
  if (!bar || !sheet) return;

  const mainBarIds = getBottomNavConfig();
  const moreSheetIds = ALL_IDS.filter(id => !mainBarIds.includes(id));

  // status.ts shows or hides Live and Orders; a rebuild keeps that until its
  // next run, up to 30 s later.
  const shown = new Map(ALL_IDS.map(id => [id, document.getElementById(bnDomId(id))?.style.display]));

  bar.innerHTML = html``;
  mainBarIds.forEach(id => {
    const item = NAV_ITEM_MAP[id];
    if (item) bar.appendChild(buildMainBarButton(item));
  });
  const moreBtn = document.createElement('button');
  moreBtn.className = 'bottom-nav-item';
  moreBtn.id = 'bnMore';
  moreBtn.setAttribute('aria-haspopup', 'true');
  moreBtn.setAttribute('aria-expanded', 'false');
  moreBtn.innerHTML = html`<span class="bn-icon" aria-hidden="true"><svg class="rail-icon" viewBox="0 0 24 24"><circle cx="5" cy="12" r="1.6"/><circle cx="12" cy="12" r="1.6"/><circle cx="19" cy="12" r="1.6"/></svg></span><span class="bn-label" data-i18n="nav_more">${tHtml('nav_more')}</span>`;
  bar.appendChild(moreBtn);

  sheet.innerHTML = html``;
  moreSheetIds.forEach(id => {
    const item = NAV_ITEM_MAP[id];
    if (item) sheet.appendChild(buildMoreSheetButton(item));
  });

  mainBarIds.forEach(id => (document.getElementById(bnDomId(id)) as HTMLElement).addEventListener('click', () => onNavClick(id)));
  moreBtn.addEventListener('click', toggleMoreSheet);
  moreSheetIds.forEach(id => (document.getElementById(bnDomId(id)) as HTMLElement).addEventListener('click', () => onMoreSheetClick(id)));

  shown.forEach((display, id) => {
    const btn = document.getElementById(bnDomId(id));
    if (btn && display !== undefined) btn.style.display = display;
  });

  applyBottomNavActiveState(S.currentMode);
}

// Pure projection of the persisted config into what the settings list needs
// to render: selected (main-bar) items first in their current bar order,
// then everything else in canonical order. Kept separate from DOM building
// below so the max-4/shots-pinned/reorder-boundary rules are unit-testable
// without a DOM. Max-4 enforcement strategy: disable further checkboxes
// once 4 are selected, rather than silently bumping the oldest pick out — a
// disabled control is a visible, predictable limit, whereas an
// auto-evicted earlier choice would look like the maintainer's own selection got lost.
export interface SettingsRow {
  id: string;
  isSelected: boolean;
  isShots: boolean;
  checkDisabled: boolean;
  canMoveUp: boolean;
  canMoveDown: boolean;
}

export function computeSettingsRows(selected: string[] = getBottomNavConfig()): SettingsRow[] {
  const unselected = ALL_IDS.filter(id => isOffered(id) && !selected.includes(id));
  return [...selected, ...unselected].map(id => {
    const isSelected = selected.includes(id);
    const selIdx = selected.indexOf(id);
    const isShots = id === 'shots';
    return {
      id,
      isSelected,
      isShots,
      checkDisabled: isShots || (!isSelected && selected.length >= MAX_MAIN_BAR),
      // Slot 0 is always "shots" — reordering never touches it.
      canMoveUp: isSelected && !isShots && selIdx > 1,
      canMoveDown: isSelected && !isShots && selIdx < selected.length - 1,
    };
  });
}

function moveSelectedItem(id: string, dir: 'up' | 'down'): void {
  const cur = getBottomNavConfig();
  const i = cur.indexOf(id);
  if (i <= 0) return; // not selected, or "shots" (always index 0)
  const j = dir === 'up' ? i - 1 : i + 1;
  if (j <= 0 || j >= cur.length) return; // never swap into/out of the shots slot
  const a = cur[i], b = cur[j];
  if (a === undefined || b === undefined) return;
  cur[i] = b; cur[j] = a;
  setBottomNavConfig(cur);
  renderBottomNav();
  renderBottomNavSettings();
}

function buildReorderButton(dir: 'up' | 'down', row: SettingsRow, label: string): HTMLButtonElement {
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'btn btn--quiet btn--icon';
  btn.dataset.dir = dir;
  btn.setAttribute('aria-label', label);
  btn.disabled = dir === 'up' ? !row.canMoveUp : !row.canMoveDown;
  btn.innerHTML = dir === 'up' ? html`&#8593;` : html`&#8595;`;
  btn.addEventListener('click', () => moveSelectedItem(row.id, dir));
  return btn;
}

// Settings view "Mobile Navigationsleiste" card (#443): a checkbox +
// up/down reorder pair per destination, built from computeSettingsRows().
export function renderBottomNavSettings(): void {
  const container = document.getElementById('bottomNavConfigList');
  if (!container) return;

  container.innerHTML = html``;
  computeSettingsRows().forEach(row => {
    const item = NAV_ITEM_MAP[row.id];
    if (!item) return;
    const name = t(item.i18nKey);
    const rowEl = document.createElement('div');
    rowEl.className = 'bottom-nav-config-row';

    const label = document.createElement('label');
    label.className = 'bottom-nav-config-check';
    label.title = t('settings_bottom_nav_checkbox_label', name);
    const checkbox = document.createElement('input');
    checkbox.type = 'checkbox';
    checkbox.checked = row.isSelected;
    checkbox.disabled = row.checkDisabled;
    checkbox.setAttribute('aria-label', t('settings_bottom_nav_checkbox_label', name));
    checkbox.addEventListener('change', () => {
      let next = getBottomNavConfig();
      if (checkbox.checked) {
        if (!next.includes(row.id) && next.length < MAX_MAIN_BAR) next = [...next, row.id];
      } else {
        next = next.filter(x => x !== row.id);
      }
      setBottomNavConfig(next);
      renderBottomNav();
      renderBottomNavSettings();
    });
    // A row that applies at once is a switch, not a form checkbox (#1962,
    // docs/DESIGN.md "Switches").
    const toggle = document.createElement('span');
    toggle.className = 'toggle-switch';
    toggle.appendChild(checkbox);
    const track = document.createElement('span');
    track.className = 'toggle-track';
    if (row.checkDisabled) track.style.opacity = '0.5';
    toggle.appendChild(track);

    const labelText = document.createElement('span');
    labelText.setAttribute('data-i18n', item.i18nKey);
    labelText.textContent = name;
    label.appendChild(toggle);
    label.appendChild(labelText);

    const reorder = document.createElement('span');
    reorder.className = 'bottom-nav-config-reorder';
    reorder.appendChild(buildReorderButton('up', row, t('settings_bottom_nav_move_up', name)));
    reorder.appendChild(buildReorderButton('down', row, t('settings_bottom_nav_move_down', name)));

    rowEl.appendChild(label);
    rowEl.appendChild(reorder);
    container.appendChild(rowEl);
  });
}
