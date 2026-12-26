import { activeMachineIsPush } from '../shared/push-machine.js';
import { S } from '../state/index.js';
import { t } from '../i18n.js';
import { localeFor } from '../constants.js';
import {
  getStatus, getSwitch, toggleSwitch,
  triggerSync as triggerSyncRequest,
  exportDevDb as exportDevDbRequest,
  importDevDb as importDevDbRequest,
} from '../api/system.js';
import { shareOrDownloadBlob, syncInstallId } from '../utils.js';
import { markDirty, noteServerRevs } from '../live-sync.js';
import { updateMachineBanner, updateOnboardingPanel, updateDemoBadge } from './onboarding.js';
import { updateApiPortClosedBanner } from './api-port-notice.js';
import { showDevBuildBanner } from './dev-banner.js';
import { syncTopbarMachineIconFallback } from './topbar-machine-icon.js';
import { applyDevScoreSettings } from './dev-score-settings.js';
import { showToast } from './toast.js';
import { confirmDialog } from './confirm-dialog.js';
import { noteSyncStalls } from './sync-stall.js';

// /api/status and /api/switch responses are plain fetch Responses, so their
// parsed bodies are named here rather than left as `any`.
interface ProgressButton { textContent: string | null; disabled: boolean }
interface SwitchPayload { configured?: boolean | undefined; state?: boolean | null | undefined }

// One entry of /api/status's machines[] array (#317) — only the fields the
// topbar display-name logic reads.
interface StatusMachineEntry {
  id?: number;
  name?: string;
  isDefault?: boolean;
  firmwareName?: string | null;
  // #2351: the machine's sync found no counter-reset verdict for several
  // cycles in a row; Settings → Machines shows a notice at its row.
  syncStalled?: boolean;
}

// Shape of the /api/status body this module reads (Response.json() is `any`,
// so naming it here keeps the untyped boundary in one place).
interface StatusPayload {
  installId?: string | null;
  shotCount?: number;
  exposeApiPort?: boolean;
  machineOn?: boolean;
  machineOnSince?: number | null;
  lastSync?: string | number | null;
  lastSyncError?: string | null;
  machineReachable?: boolean | null;
  machineHostname?: string | null;
  machineVersion?: string | null;
  machines?: StatusMachineEntry[];
  glpVersion?: string | null;
  devBuild?: string | null;
  // #1922: the registered score-model ids, dev-channel builds only — absent on
  // stable like devBuild itself.
  scoreModels?: string[];
  ordersFeature?: boolean;
  isDemo?: boolean;
  // #1539 slice 2/3: the SSE data-change tracker's epoch and per-kind
  // revisions, so a reconnecting client can tell which kinds it missed.
  dataEpoch?: string;
  dataRevs?: Record<string, number>;
}

// Tracks the server-side shot count as of the last status poll, so the periodic
// poll below can detect a newly-finished shot even when the user isn't on the
// shots view (and thus never got the live.ts post-brew loadData() trigger) —
// see #296. A rise marks the `shots` kind dirty through live-sync instead of
// calling window.loadData() directly, so the refresh goes through the
// annotation/focus guards and never clobbers in-progress text.
let knownShotCount: number | null = null;

// #734 review / #1605: updateStatus() can be triggered from three independent
// places (the 30s setInterval, applyActiveMachineChange() on a machine switch,
// and #733's visibilitychange refocus handler) with no ordering guarantee
// between them. Overlapping calls must not each run a redundant fetch+render
// in the same tick, but they must also not be silently dropped: a scoped call
// that arrives while the unscoped poll is in flight used to vanish, leaving
// the switched-to machine showing the previous machine's status until the next
// tick. So while a call is in flight, the latest requested machine id is
// remembered and exactly one rerun is started when the in-flight call finishes
// (several calls during one flight collapse into that single rerun).
let _pendingMachineId: string | number | null | undefined;
let _rerunPending = false;
// #2284: the call in flight and the machine id it asked for. A second call
// for the same machine (page load asks from several places) joins it.
let _inFlight: Promise<void> | null = null;
let _inFlightMachineId: string | number | null | undefined;

// #464: an explicit machineId scopes the status-dot/hostname fields below to
// that machine (see go/internal/system's /api/status). #1605: an argument-less
// call now means "the machine the app is showing" — it resolves to
// S.activeMachineId instead of the default machine, so the start-up call and
// the 30s poll can no longer overwrite a selected non-default machine's status
// with the default machine's (#464 regression). 'all'/null keep the unscoped
// call, mirroring the same convention views/live.ts and views/maintenance.ts
// already use for the 'all' switcher value.
// #2284: a call for the machine already in flight joins that call.
export function updateStatus(machineId?: string | number | null): Promise<void> {
  if (machineId === undefined) machineId = S.activeMachineId;
  if (_inFlight) {
    if (machineId === _inFlightMachineId && !_rerunPending) return _inFlight;
    _pendingMachineId = machineId;
    _rerunPending = true;
    return Promise.resolve();
  }
  _inFlightMachineId = machineId;
  _inFlight = _runStatusUpdate(machineId).finally(() => {
    _inFlight = null;
    if (_rerunPending) {
      _rerunPending = false;
      const rerunMachineId = _pendingMachineId;
      _pendingMachineId = undefined;
      void updateStatus(rerunMachineId);
    }
  });
  return _inFlight;
}

async function _runStatusUpdate(machineId: string | number | null): Promise<void> {
  try {
    const [statusRes, switchRes] = await Promise.all([
      getStatus(machineId),
      getSwitch(machineId).catch(() => null)
    ]);
    if (!statusRes.ok) return;
    const s = await statusRes.json() as StatusPayload;
    // Update the machine-unreachable banner and onboarding panel first, right after
    // the status response is parsed, so a later exception in this function (e.g. from
    // DOM lookups or JSON parsing further below) can never leave them stuck in a stale
    // state — see #288.
    updateMachineBanner(s);
    updateOnboardingPanel();
    // #1539 slice 3: feed the server's data-change epoch/revisions to the
    // live-sync tracker, so a reconnect (or a missed SSE event) shows up as a
    // refetch on the next poll.
    if (s.dataEpoch != null && s.dataRevs != null) noteServerRevs(s.dataEpoch, s.dataRevs);
    // #750: must run before boot/data.ts's shouldOpenSetupWizard() check on the
    // very first status poll after boot -- see syncInstallId()'s own comment.
    syncInstallId(s.installId);
    if (typeof s.shotCount === 'number') {
      if (knownShotCount !== null && s.shotCount > knownShotCount) {
        markDirty('shots', null);
      }
      knownShotCount = s.shotCount;
    }
    // Token is no longer returned by /api/status — it comes from /api/token (initToken)
    // #803: exposeApiPort mirrors the add-on option of the same name (default
    // true if the field is somehow missing, e.g. an older server -- matches
    // the option's own default). boot/settings.ts's renderApiTokenCard() reads this to
    // tell "no token because expose_api_port is off" apart from "no token yet".
    S.apiPortExposed = s.exposeApiPort !== false;
    // #807: the app-wide banner for that state -- re-evaluated on every poll
    // (it removes itself again if the option is turned back on and a token
    // arrives), same always-run/self-correct convention as the banners above.
    updateApiPortClosedBanner();
    const railDot = document.getElementById('railStatusDot');
    const timeEl = document.getElementById('syncTime') as HTMLElement;
    // #2269: lastSync, machineOn and machineOnSince describe the default
    // machine only, so the sync text is hidden while another machine is
    // selected ('all'/null show the default machine).
    const selectedId = machineId != null && machineId !== 'all' ? String(machineId) : null;
    const selected = selectedId ? (s.machines ?? []).find(m => String(m.id) === selectedId) : undefined;
    const showsDefault = !selected || !!selected.isDefault;
    timeEl.hidden = !showsDefault;
    // #681: while the machine is on, show how long it's been on instead of
    // the last shot-sync clock time -- machineOnSince is the same
    // runtime.switchOnAt the backend already tracks for its elapsed-time
    // math, reused here rather than adding a second timestamp. Falls back
    // to the previous last-sync display whenever the machine is off (or on
    // a GLP version too old to send these fields, since they're only new
    // additive fields on this response).
    if (showsDefault && s.machineOn && s.machineOnSince) {
      const totalMin = Math.max(0, Math.floor((Date.now() - s.machineOnSince) / 60000));
      const h = Math.floor(totalMin / 60);
      const m = totalMin % 60;
      timeEl.textContent = h > 0 ? t('machine_on_duration_hours', h, m) : t('machine_on_duration', m);
    } else if (showsDefault && s.lastSync) {
      timeEl.textContent = new Date(s.lastSync)
        .toLocaleTimeString(localeFor(S.currentLang), { hour: '2-digit', minute: '2-digit' });
    }
    // #655: machineReachable === false is the strongest, most direct signal
    // (the 1s backend poll) and must win regardless of
    // lastSync/lastSyncError — those two are only updated by the 5-minute
    // shot sync, which short-circuits without
    // touching either field whenever a configured switch entity reports the
    // machine off. Without this, the dot stayed green for days after the
    // machine was switched off. machineReachable === true does NOT force
    // 'ok', though: a sync can still fail for other reasons while the
    // machine itself is reachable, so lastSyncError still applies then.
    const dotClass = s.machineReachable === false ? 'status-dot error'
                    : s.lastSyncError ? 'status-dot error'
                    : (s.lastSync ? 'status-dot ok' : 'status-dot unknown');
    const dotTitle = s.machineReachable === false ? t('machine_unreachable_title') : (s.lastSyncError || '');
    // #411/#655: the topbar dot carries the reachability class and its
    // tooltip. Since #2056 it is the only status dot; the shot list footer
    // copy is gone.
    // #2079: the sync time stays readable as the dot's tooltip when the bar
    // compacts it away -- time first, the reachability/error text after it.
    const dotTip = [showsDefault ? timeEl.textContent?.trim() : '', dotTitle].filter(Boolean).join(' · ');
    if (railDot) { railDot.className = dotClass; railDot.title = dotTip; }
    // #837: the topbar's ambient machine icon mirrors the same reachability
    // signal as its SSE-less fallback — a no-op whenever SSE is already
    // driving it with richer detail (see syncTopbarMachineIconFallback()).
    syncTopbarMachineIconFallback(s.machineReachable);
    // Skip machineSubtitle while a shot is being viewed (#344): updateView()
    // (views/shots/index.ts) owns it in that case, showing the machine that
    // actually owns the viewed shot — this global/default-machine value
    // would otherwise clobber it on the next 30s poll tick regardless of
    // which machine's shot is on screen.
    //
    // #1454: the display name prefers the name the machine reports in its own
    // firmware settings, then the name configured in GLP, and only falls back
    // to the hostname. The machines[] entries (unlike machineHostname) need no
    // auth token, so a name still renders on an unauthenticated response.
    const machineEntries = s.machines ?? [];
    noteSyncStalls(machineEntries);
    const displayNameFor = (targetId?: string | number | null): string | null => {
      const wanted = targetId != null && targetId !== 'all' ? String(targetId) : null;
      const scoped = wanted ? machineEntries.find(m => String(m.id) === wanted) : undefined;
      const entry = scoped ?? machineEntries.find(m => m.isDefault);
      if (entry) {
        const name = entry.firmwareName || entry.name;
        if (name) return name;
      }
      return s.machineHostname ?? null;
    };
    const subtitleName = displayNameFor(machineId);
    if (subtitleName && !S.primaryShotId) {
      const el = document.getElementById('machineSubtitle');
      if (el) el.textContent = s.machineVersion
        ? `${subtitleName} · ${s.machineVersion}`
        : subtitleName;
    }
    // #2269: railMachineName (topbar) names the selected machine ('all'/null:
    // the default one), like the status dot next to it. Written on every
    // call, unlike machineSubtitle above, since mobile opens straight into
    // shot detail (#431).
    const railName = displayNameFor(machineId);
    const railNameEl = document.getElementById('railMachineName');
    if (railNameEl && railName) railNameEl.textContent = railName;
    if (s.glpVersion) {
      // s.devBuild is only ever present on the dev-channel image (see
      // go/internal/system's /api/status and the Dockerfile's GLP_DEV_BUILD
      // build-arg) -- appending it here is a no-op for every real install.
      const versionText = `v${s.glpVersion}` + (s.devBuild ? ` (${s.devBuild})` : '');
      const vEl = document.getElementById('glpVersionBadge');
      if (vEl) vEl.textContent = versionText;
      // #2038: the About sub-page shows the same text, so it is not written twice.
      const aboutVersion = document.getElementById('settingsVersion');
      if (aboutVersion) aboutVersion.textContent = versionText;
    }
    // #683: same devBuild signal as the version-badge suffix above, but as a
    // persistent top-of-page banner -- much harder to miss than the small
    // badge text alone.
    if (s.devBuild) showDevBuildBanner(s.devBuild);
    // #722: raw-DB export button (Settings) is gated on the exact same
    // devBuild signal as the banner above -- never shown on a real install.
    // The backend route (go/internal/debug) independently 404s regardless of
    // this, so this toggle is UI hygiene, not the safety mechanism.
    const devToolsCard = document.getElementById('devToolsCard');
    if (devToolsCard) devToolsCard.style.display = s.devBuild ? '' : 'none';
    // #1922: same dev-channel gate as the card above. Wires the score-model
    // and blind-rating controls (ids from the slice that adds their markup),
    // and applies the blind-rating class on every build.
    applyDevScoreSettings(!!s.devBuild, s.scoreModels);
    S.ordersFeature = s.ordersFeature === true;
    const ordersBtn = document.getElementById('btnOrders');
    if (ordersBtn) ordersBtn.style.display = s.ordersFeature ? '' : 'none';
    // Bottom nav "Mehr" sheet (#403, mobile) mirrors the same feature gate.
    const bnOrders = document.getElementById('bnOrders');
    if (bnOrders) bnOrders.style.display = s.ordersFeature ? '' : 'none';
    if ('isDemo' in s) updateDemoBadge(s.isDemo);
    if (switchRes?.ok) updatePowerButton(await switchRes.json() as SwitchPayload);
    else updatePowerButton({ configured: false });
  } catch { /* ignore */ }
}

// #722: the devToolsCard button's click handler -- deliberately goes through
// apiFetch (adds X-GLP-Token) rather than a plain <a href>, since a plain
// anchor navigation wouldn't carry that header for non-Ingress direct-port
// access, only for HA Ingress traffic (which bypasses auth by Supervisor IP,
// see the backend's ingress-trust check (go/internal/auth)). The route itself (go/internal/debug)
// still 404s outright on any real install regardless of how it's called.
// #960: the Dev Tools card has no room for a progress bar, so the transfer
// state shows as the button's own label ("Downloading… 42%") while the
// button is disabled — the minimal idiomatic choice for a dev-only card.
// Restores the button's text/disabled state on every exit.
function withButtonProgress<T>(btn: ProgressButton, work: (setLabel: (text: string) => void) => Promise<T>): Promise<T> {
  const prevText = btn.textContent;
  const prevDisabled = btn.disabled;
  btn.disabled = true;
  const restore = () => { btn.textContent = prevText; btn.disabled = prevDisabled; };
  // Promise chain rather than async/await + finally so the snapshot restore
  // isn't flagged by require-atomic-updates (nothing else writes this
  // button while it's disabled anyway).
  return Promise.resolve(work((text) => { btn.textContent = text; }))
    .then((v) => { restore(); return v; }, (err) => { restore(); throw err; });
}

export async function exportDevDb(): Promise<void> {
  const btn = (document.getElementById('devExportDbBtn') || { textContent: '', disabled: false }) as ProgressButton;
  try {
    await withButtonProgress(btn, async (setLabel) => {
      const res = await exportDevDbRequest((received, total) => setLabel(total
        ? t('backup_progress_download', Math.floor((received / total) * 100))
        : t('backup_progress_preparing')));
      if (!res.ok) {
        showToast(t('settings_devtools_export_db_failed'));
        return;
      }
      const d = new Date();
      const pad = (n: number): string => String(n).padStart(2, '0');
      const filename = `glp-db-export-${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}_` +
        `${pad(d.getHours())}-${pad(d.getMinutes())}-${pad(d.getSeconds())}.db`;
      await shareOrDownloadBlob(res.blob, filename, { title: filename });
      showToast(t('backup_progress_done'));
    });
  } catch {
    showToast(t('settings_devtools_export_db_failed'));
  }
}

// #755: counterpart to exportDevDb() above -- uploads a raw .db file to
// replace the whole database. Destructive and irreversible from the UI's
// point of view (the backend keeps a timestamped safety-copy on disk, but
// there's no in-app undo), so this confirms before sending, unlike the
// export button. The backend swaps the file via a rename rather than an
// in-place write specifically so the currently-running server keeps serving
// from its already-open handle untouched -- the import only takes effect
// after a manual restart of the add-on, which this tells the user about.
export async function importDevDb(file: File): Promise<void> {
  if (!file) return;
  if (!await confirmDialog(t('settings_devtools_import_db_confirm'), { destructive: true })) return;
  const input = document.getElementById('devImportDbInput') as HTMLInputElement | null;
  const label = (document.querySelector('#devToolsCard label span[data-i18n="settings_devtools_import_db"]')
    || { textContent: '', disabled: false }) as ProgressButton;
  if (input) input.disabled = true;
  try {
    await withButtonProgress(label, async (setLabel) => {
      const res = await importDevDbRequest(await file.arrayBuffer(), (sent, total) => setLabel(sent >= total
        ? t('backup_progress_restoring')
        : t('backup_progress_upload', Math.floor((sent / total) * 100))));
      let body: { error?: string } = {};
      try { body = JSON.parse(res.text || '{}') as { error?: string }; } catch { /* non-JSON body */ }
      if (!res.ok) { showToast(body.error || t('settings_devtools_import_db_failed')); return; }
      showToast(t('settings_devtools_import_db_done'));
    });
  } catch {
    showToast(t('settings_devtools_import_db_failed'));
  } finally {
    if (input) input.disabled = false;
  }
}

// #2112: the power toggle is a shared quiet icon button; only its on/off
// class changes with the switch state.
const POWER_BTN_CLASS = 'btn btn--quiet btn--icon';

export function updatePowerButton(sw: SwitchPayload): void {
  const btn = document.getElementById('powerBtn') as HTMLButtonElement;
  if (!sw.configured) {
    btn.style.display = 'none';
    S.machinePowerState = null;
    showLiveNav(!activeMachineIsPush());
    return;
  }
  btn.style.display = '';
  S.machinePowerState = sw.state ?? null;
  btn.className = sw.state === true  ? `${POWER_BTN_CLASS} machine-on`
                : sw.state === false ? `${POWER_BTN_CLASS} machine-off` : POWER_BTN_CLASS;
  btn.title = sw.state === true  ? t('power_btn_on_title')
            : sw.state === false ? t('power_btn_off_title')
            : t('power_btn_unknown_title');

  showLiveNav(sw.state !== false && !activeMachineIsPush());
}

// Live is offered only while there can be live data: not for a machine that is
// switched off, nor for one that only sends finished shots (#2602). Bottom nav
// (#403, mobile) mirrors the topbar.
function showLiveNav(on: boolean): void {
  const liveBtn = document.getElementById('btnLive') as HTMLButtonElement;
  const bnLive  = document.getElementById('bnLive');
  liveBtn.style.display = on ? '' : 'none';
  liveBtn.disabled = false;
  liveBtn.title = '';
  if (bnLive) bnLive.style.display = on ? '' : 'none';
  if (!on && S.currentMode === 'live') {
    if (window.switchMode) window.switchMode('shots');
  }
}

export async function toggleMachinePower(): Promise<void> {
  const btn = document.getElementById('powerBtn') as HTMLButtonElement;
  // #2202: the button acts on the machine the app is showing. Captured once,
  // so a reply or the delayed re-read never paints another machine's state
  // after the user switched machines meanwhile.
  const machineId = S.activeMachineId;
  btn.disabled = true;
  try {
    const r = await toggleSwitch(machineId);
    if (r.ok) {
      const result = await r.json() as SwitchPayload;
      if (S.activeMachineId === machineId) updatePowerButton({ configured: true, state: result.state });
      setTimeout(() => { void (async () => {
        const sr = await getSwitch(machineId).catch(() => null);
        if (sr?.ok && S.activeMachineId === machineId) updatePowerButton(await sr.json() as SwitchPayload);
      })(); }, 2000);
    } else showToast(t('error_generic', r.status));
  } catch (e) { showToast(t('error_generic', (e as Error).message)); }
  finally {
    btn.disabled = false;
  }
}

export async function triggerSync(): Promise<void> {
  const btn = document.getElementById('syncBtn') as HTMLButtonElement;
  btn.disabled = true;
  btn.textContent = '↻ …';
  // On a 429 the button keeps the server's "please wait" message and stays
  // disabled until the existing 3s timeout resets it; without this flag the
  // finally block below would wipe that message in the same tick.
  let rateLimited = false;
  try {
    const r = await triggerSyncRequest();
    if (r.status === 429) {
      rateLimited = true;
      const d = await r.json() as { error?: string };
      btn.textContent = d.error || t('please_wait');
      setTimeout(() => { btn.textContent = t('btn_sync'); btn.disabled = false; }, 3000);
      return;
    }
    if (!r.ok) { showToast(t('error_generic', r.status)); return; }
    await new Promise(res => setTimeout(res, 2500));
    if (window.loadData) await window.loadData();
    await updateStatus();
  } catch (e) {
    showToast(t('error_generic', (e as Error).message));
  } finally {
    if (!rateLimited) {
      btn.disabled = false;
      btn.textContent = t('btn_sync');
    }
  }
}
