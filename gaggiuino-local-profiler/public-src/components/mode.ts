import { hideApiToken } from './api-token-card.js';
import { S } from '../state/index.js';
import { setDesktopSidebarCollapsed, updateMobileShotSidebarVisibility, buildShotRow } from './sidebar.js';
import { applyBottomNavActiveState } from './bottom-nav.js';
import { layoutTopbarNav } from './topbar-nav-overflow.js';
import { shotsRenderedLang } from '../views/shots/index.js';
import { syncRoute } from './route.js';
import { closeDialinWizard } from '../views/dialin-wizard.js';

export function goToShot(id: number): void {
  switchMode('shots');
  if (window.selectShot) window.selectShot(id);
  // #2056/#2115: a shot opened from a link elsewhere (Analytics, Dial-In,
  // Orders, or the advice panel on the shot page itself) still gets the full
  // width; a pick inside the list no longer folds it.
  setDesktopSidebarCollapsed(true);
  setTimeout(() => {
    buildShotRow(id);
    const el = document.getElementById(`wrapper-${id}`);
    if (el) el.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
  }, 50);
}

export function switchMode(mode: string): void {
  hideApiToken();
  // #1543: a top-level tab switch must not leave an open bean detail sheet or
  // large flavour wheel from the old view hanging over the new one. Both
  // existing close helpers no-op when nothing is open (reached via window, the
  // same way this module already calls the library view's renderers, so the
  // mode -> library import stays off the module graph and its cycles).
  window.closeBeanSheet?.();
  window.closeFlavorWheel?.();
  // #2418: the guided dial-in wizard is a full-screen dialog outside every
  // view, so it must not stay on top of the new one. Closing keeps its
  // session; the Dial-In start button reopens it where it was.
  closeDialinWizard();
  // #430: flush any pending debounced annotation save before leaving Shots —
  // the annotation panel (and its auto-save) only exists there, so this is
  // the mode-switch equivalent of the blur/visibilitychange flushes wired in
  // boot/annotation.ts and boot/shell.ts.
  if (S.currentMode === 'shots' && mode !== 'shots' && window.flushAutoSave) window.flushAutoSave();
  S.currentMode = mode;
  (document.getElementById('btnShots') as HTMLElement).classList.toggle('active',       mode === 'shots');
  (document.getElementById('btnLive') as HTMLElement).classList.toggle('active',        mode === 'live');
  (document.getElementById('btnAnalytics') as HTMLElement).classList.toggle('active',   mode === 'analytics');
  (document.getElementById('btnDialin') as HTMLElement).classList.toggle('active',      mode === 'dialin');
  (document.getElementById('btnLibrary') as HTMLElement).classList.toggle('active',     mode === 'library');
  (document.getElementById('btnMaintenance') as HTMLElement).classList.toggle('active', mode === 'maintenance');
  (document.getElementById('btnAchievements') as HTMLElement).classList.toggle('active', mode === 'achievements');
  (document.getElementById('btnOrders') as HTMLElement).classList.toggle('active',      mode === 'orders');
  (document.getElementById('btnSettings') as HTMLElement).classList.toggle('active',    mode === 'settings');

  // Bottom nav (#403, #443, mobile) — mirrors the rail's active state above.
  // Which bn* id is active vs. which container it's currently rendered in
  // (main bar or "Mehr" sheet) is user-configurable since #443, so this is
  // delegated to bottom-nav.ts's own DOM-containment-based projection
  // instead of a hardcoded mode-name list here.
  applyBottomNavActiveState(mode);

  (document.getElementById('shots-view') as HTMLElement).style.display       = mode === 'shots'       ? 'flex' : 'none';
  (document.getElementById('live-view') as HTMLElement).style.display        = mode === 'live'        ? 'flex' : 'none';
  (document.getElementById('analytics-view') as HTMLElement).style.display   = mode === 'analytics'   ? 'flex' : 'none';
  (document.getElementById('dialin-view') as HTMLElement).style.display      = mode === 'dialin'      ? 'flex' : 'none';
  (document.getElementById('library-view') as HTMLElement).style.display     = mode === 'library'     ? 'flex' : 'none';
  (document.getElementById('maintenance-view') as HTMLElement).style.display = mode === 'maintenance' ? 'flex' : 'none';
  (document.getElementById('achievements-view') as HTMLElement).style.display = mode === 'achievements' ? 'flex' : 'none';
  (document.getElementById('orders-view') as HTMLElement).style.display      = mode === 'orders'      ? 'flex' : 'none';
  (document.getElementById('settings-view') as HTMLElement).style.display    = mode === 'settings'    ? 'grid' : 'none';

  // #2056: every page switch opens the desktop shot list again (entering Shots
  // shows it; every other desktop page hides #sidebar in
  // updateMobileShotSidebarVisibility()). Both run before the view init calls
  // below, which measure their containers synchronously (the analytics world
  // map), so they see the final width.
  setDesktopSidebarCollapsed(false);
  // #410/#461: mobile shows #shots-view full screen only while
  // mode === 'shots' — re-evaluate on every mode switch, e.g. so a leftover
  // burger-drawer overlay closes when leaving Shots for Library.
  updateMobileShotSidebarVisibility();

  if (mode === 'live') {
    if (window.populateRefSelector) window.populateRefSelector();
    if (window.connectLiveStream) window.connectLiveStream();
  } else {
    if (window.disconnectLiveStream) window.disconnectLiveStream();
  }
  if (mode === 'shots') {
    // #1760: setLang() only re-renders while Shots is already active, and this
    // switch had no shots branch — entering the tab after a language change
    // left the imperatively-rendered detail in the old language. Re-render
    // once, only when the detail's recorded render language is stale.
    if (S.primaryShotId != null && shotsRenderedLang() !== S.currentLang && window.updateView) window.updateView();
  }
  if (mode === 'analytics')   { if (window.initAnalytics) window.initAnalytics(); }
  if (mode === 'dialin')      { if (window.renderDialin) window.renderDialin(); }
  if (mode === 'library')     {
    if (window.renderBeanList) window.renderBeanList();
    if (window.renderGrinderList) window.renderGrinderList();
  }
  if (mode === 'maintenance') { if (window.loadMaintenanceView) window.loadMaintenanceView(); }
  if (mode === 'achievements') { if (window.loadAchievementsView) window.loadAchievementsView(); }
  // #334: re-render on every entry so the per-machine shot count reflects
  // S.allShots as of now, not whatever it was at the initial loadMachines()
  // call (which can race loadData() on startup — see #333).
  if (mode === 'settings')    { if (window.renderMachinesList) window.renderMachinesList(); }
  if (mode === 'orders') {
    if (window.startOrdersPolling) window.startOrdersPolling();
  } else {
    if (window.stopOrdersPolling) window.stopOrdersPolling();
  }

  // #2079: the row is measured, not scrolled — the active tab never sits in
  // the "More" menu, so this is also what brings a tab opened from the menu
  // back into the row.
  layoutTopbarNav();
  // #2275: the view's address, a new history entry for a new view.
  syncRoute();
}
