// First-run onboarding + demo mode UI (#274).
import { isPushMachine } from '../shared/push-machine.js';
import { S, subscribe } from '../state/index.js';
import type { MachineRecord } from '../state/index.js';
import { t } from '../i18n.js';
import { seedDemoData, endDemoData } from '../api/system.js';
import { reserveTopBannerSpace } from './dev-banner.js';
import { themeColor } from '../utils.js';
import { CLOSE_ICON_SVG } from '../icons.js';
import { safeSessionStorage } from '../storage.js';
import { showToast } from './toast.js';
import { confirmDialog } from './confirm-dialog.js';
import { isTokenRateLimited } from '../api/transport.js';

const DISMISS_KEY = 'glp_onboarding_banner_dismissed';

interface StatusLike {
  machineReachable?: boolean | null;
  machineHostname?: string | null;
}

// ── "Machine unreachable" banner ────────────────────────────────────────
// Dismissible per session (sessionStorage), styled the same way as the
// update-available banner (components/update-check.ts) so both can coexist
// stacked at the top of the page.
export function updateMachineBanner(status: StatusLike | null = null): void {
  // status is optional: callers that just want to re-evaluate the banner after
  // S.shots changed (e.g. loadData() once shots finish loading) can call this
  // with no argument to reuse the last known machineReachable/hostname state,
  // instead of waiting for the next status poll.
  if (status) S.machineReachable = status.machineReachable ?? null;

  const existing = document.getElementById('glpOnboardingBanner');
  // #2410: without a token the shots never loaded, so an empty S.shots is no
  // sign of a fresh install; the rate-limit notice explains the state instead.
  // #2623: S.shots also starts empty, so while the list loads the banner would
  // flash and push the whole app down whenever the machine is off.
  const shouldShow = !isTokenRateLimited() && S.allShotsLoaded && S.shots.length === 0 && S.machineReachable === false
    && !safeSessionStorage.getItem(DISMISS_KEY);

  if (!shouldShow) {
    if (existing) {
      existing.remove();
      reserveTopBannerSpace();
    }
    return;
  }
  if (existing) return; // already shown this session

  const banner = document.createElement('div');
  banner.id = 'glpOnboardingBanner';
  banner.className = 'app-banner';
  Object.assign(banner.style, {
    position: 'fixed', left: '0', right: '0', zIndex: '9997',
    // #814: was a hardcoded dark surface + light text, so these banners
  // stayed dark-on-dark chips on a light page. --raised/--gray-200 are the
  // themed equivalents of exactly those two values.
  background: themeColor('--raised', '#3f3f46'), color: themeColor('--gray-200', '#e4e4e7'),
    display: 'flex', alignItems: 'center', gap: '12px',
    fontSize: '.875rem', fontWeight: '500', boxShadow: '0 2px 8px rgba(0,0,0,.35)',
  });

  const host = status?.machineHostname || t('onboarding_banner_host_fallback');
  const msg = document.createElement('span');
  msg.style.flex = '1';
  msg.textContent = t('onboarding_banner_msg', host);

  const wikiLink = document.createElement('a');
  wikiLink.href = 'https://github.com/mxkissnr/gaggiuino-local-profiler/wiki';
  wikiLink.target = '_blank';
  wikiLink.rel = 'noopener';
  wikiLink.textContent = t('onboarding_wiki_link');
  Object.assign(wikiLink.style, { color: themeColor('--gray-200', '#e4e4e7'), fontSize: '.8rem', textDecoration: 'underline', whiteSpace: 'nowrap' });

  const closeBtn = document.createElement('button');
  closeBtn.type = 'button';
  closeBtn.className = 'app-banner-close';
  closeBtn.setAttribute?.('aria-label', t('lib_sheet_close'));
  closeBtn.innerHTML = CLOSE_ICON_SVG;
  Object.assign(closeBtn.style, { background: 'none', border: 'none', cursor: 'pointer', fontSize: '1rem', color: themeColor('--gray-200', '#e4e4e7') });
  closeBtn.addEventListener('click', () => {
    safeSessionStorage.setItem(DISMISS_KEY, '1');
    banner.remove();
    reserveTopBannerSpace();
  });

  banner.append(msg, wikiLink, closeBtn);
  document.body.insertAdjacentElement('afterbegin', banner);
  // #2475: the banner pushes the topbar down instead of covering it.
  reserveTopBannerSpace();
}

// ── First-run onboarding panel (shown inside #empty-state) ─────────────
// #2283: true while no machine has an address or sends its shots itself (#2602). A fresh install always has
// machine #1 (the server seeds it with an empty host), so "no machine rows"
// never happens. The setup wizard trigger uses the same check.
export function noMachineConfigured(machines: readonly MachineRecord[] | null | undefined): boolean {
  return (machines || []).every(m => !m?.host && !isPushMachine(m));
}

// S.machines starts as [] before GET /api/machines answers; until then (or
// when that load fails) the empty state keeps the reachability hint.
let _machinesKnown = false;
subscribe('machines', () => {
  _machinesKnown = true;
  updateOnboardingPanel();
});

// No machine with an address: the set-up hint and the button to Settings >
// Machines replace the reachability hint. Otherwise the onboarding panel is
// shown when there are zero shots AND the machine has never been reachable.
export function updateOnboardingPanel(): void {
  // #2410: a rate-limited token fetch leaves machines and shots unloaded, so
  // neither the set-up hint nor the first-run panel may read them as empty.
  const noToken = isTokenRateLimited();
  const noMachine = !noToken && _machinesKnown && noMachineConfigured(S.machines);
  const desc = document.getElementById('emptyStateDesc');
  if (desc) desc.hidden = noMachine;
  const setup = document.getElementById('emptyStateSetup');
  if (setup) setup.hidden = !noMachine;
  const panel = document.getElementById('onboarding-panel');
  if (!panel) return;
  const show = !noToken && !noMachine && S.allShotsLoaded && S.shots.length === 0 && S.machineReachable === false;
  panel.style.display = show ? 'flex' : 'none';
}

export async function loadDemoData(): Promise<void> {
  const btn = document.getElementById('onboardingDemoBtn') as HTMLButtonElement | null;
  if (btn) { btn.disabled = true; btn.textContent = t('onboarding_demo_loading'); }
  try {
    const r = await seedDemoData();
    if (r.ok) {
      if (window.loadData) await window.loadData();
      if (window.loadLibrary) await window.loadLibrary();
      updateDemoBadge(true);
    } else {
      if (btn) { btn.disabled = false; btn.textContent = t('onboarding_demo_btn'); }
      showToast(t('error_generic', r.status));
    }
  } catch (e) {
    showToast(t('error_generic', (e as Error).message));
    if (btn) { btn.disabled = false; btn.textContent = t('onboarding_demo_btn'); }
  }
}

export async function endDemo(): Promise<void> {
  if (!await confirmDialog(t('demo_mode_end_confirm'), { destructive: true })) return;
  try {
    const r = await endDemoData();
    if (r.ok) {
      updateDemoBadge(false);
      if (window.loadData) await window.loadData();
      if (window.loadLibrary) await window.loadLibrary();
    } else showToast(t('error_generic', r.status));
  } catch (e) {
    showToast(t('error_generic', (e as Error).message));
  }
}

// ── "Demo mode" badge ────────────────────────────────────────────────────
export function updateDemoBadge(isDemo: unknown): void {
  S.isDemo = !!isDemo;
  const badge = document.getElementById('glpDemoBadge');
  if (badge) badge.style.display = S.isDemo ? 'flex' : 'none';
}
