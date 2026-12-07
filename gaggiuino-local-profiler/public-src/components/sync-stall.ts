// #2351: Go marks a machine whose shot sync found no counter-reset verdict for
// several cycles in a row (GET /api/status machines[].syncStalled). Its row in
// Settings → Machines then shows a notice with one action that starts a new
// shot numbering on the server. Go decides both; this module only renders the
// notice, keyed by machine id, and sends the click.
import { t, tHtml } from '../i18n.js';
import { html } from '../utils.js';
import * as machinesApi from '../api/machines.js';
import { triggerSync } from '../api/system.js';
import { confirmDialog } from './confirm-dialog.js';
import { showToast } from './toast.js';

/** The part of a GET /api/status machines[] entry this module reads. */
export interface SyncStallEntry {
  id?: number;
  syncStalled?: boolean;
}

// The machine ids the last status poll reported as stalled.
let _stalled = new Set<number>();

/** Machine ids whose sync the server reports as stalled. */
export function stalledMachineIds(entries: readonly SyncStallEntry[]): Set<number> {
  const ids = new Set<number>();
  for (const e of entries) {
    if (e.syncStalled === true && typeof e.id === 'number') ids.add(e.id);
  }
  return ids;
}

/**
 * Adds the notice to a machine row of #machinesList when the machine is
 * stalled and removes it when it is not. An existing notice is kept, so a
 * status poll never resets a button the user is pressing.
 */
export function applySyncStallNotice(row: HTMLElement, machineId: number): void {
  const existing = row.querySelector<HTMLElement>('.machine-row-sync-stall');
  if (!_stalled.has(machineId)) {
    existing?.remove();
    return;
  }
  if (existing) return;
  const box = document.createElement('div');
  box.className = 'machine-row-sync-stall';
  box.setAttribute('role', 'status');
  box.innerHTML = html`<span class="badge badge--warn">${tHtml('settings_machine_sync_stall_badge')}</span>
    <p class="settings-card-desc">${tHtml('settings_machine_sync_stall_desc')}</p>
    <button type="button" class="btn btn--tonal machine-row-sync-stall-action">${tHtml('settings_machine_sync_stall_action')}</button>`;
  const button = box.querySelector<HTMLButtonElement>('.machine-row-sync-stall-action');
  button?.addEventListener('click', () => { void startNewNumbering(machineId, row, button); });
  row.appendChild(box);
}

/** Takes the status poll's machines[] and updates every rendered machine row. */
export function noteSyncStalls(entries: readonly SyncStallEntry[]): void {
  _stalled = stalledMachineIds(entries);
  const list = document.getElementById('machinesList');
  list?.querySelectorAll<HTMLElement>('.machine-row').forEach(row => {
    const id = Number(row.dataset.machineId);
    if (Number.isInteger(id)) applySyncStallNotice(row, id);
  });
}

// The button: confirm, ask the server for a new shot numbering, then start a
// sync so the new shots arrive now. A 409 (not_stalled) means another click
// or the sync itself already resolved it, so it is treated like success.
async function startNewNumbering(machineId: number, row: HTMLElement, button: HTMLButtonElement): Promise<void> {
  button.disabled = true;
  try {
    const ok = await confirmDialog(t('settings_machine_sync_stall_confirm'), { confirmLabel: t('settings_machine_sync_stall_action') });
    if (!ok) return;
    const r = await machinesApi.startNewShotEpoch(machineId).catch(() => null);
    if (!r || (!r.ok && r.status !== 409)) {
      showToast(t('settings_machine_sync_stall_failed'));
      return;
    }
    _stalled.delete(machineId);
    row.querySelector('.machine-row-sync-stall')?.remove();
    showToast(t('settings_machine_sync_stall_done'));
    triggerSync().catch(() => {});
  } finally {
    button.disabled = false;
  }
}
