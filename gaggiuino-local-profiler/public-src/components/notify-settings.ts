// Machine/library notification toggles: the Settings -> Notifications card
// (#614). notify_preheat_ready, notify_low_stock and notify_maintenance_due
// (#2587) fire whether or not the orders feature is on, so their toggles live in this always-visible card
// rather than in the Orders panel. The card reads and writes them through
// GET/PUT /api/notify/settings (#2359), which Go does not gate on
// enable_orders (every /api/orders* route answers 404 while orders are off).
// Go keeps them in the same stored settings as the Orders panel's other three
// toggles and resolves an absent toggle to on. The device these notifications
// go to is chosen in the Orders panel; this card only shows it, so a user with
// orders off still sees where they go and can switch them off. Loaded at app
// init (boot/data.ts), so it doesn't depend on views/orders.ts's code ever
// having run. Each switch is stored as soon as it is flipped (#2589).
import { getNotifySettings, putNotifySettings } from '../api/orders.js';
import type { NotifySettings, NotifySettingsUpdate } from '../api/types.js';
import { t } from '../i18n.js';
import { showToast } from './toast.js';

type NotifyKey = 'notify_preheat_ready' | 'notify_low_stock' | 'notify_maintenance_due';

const KEYS: NotifyKey[] = ['notify_preheat_ready', 'notify_low_stock', 'notify_maintenance_due'];

// Shows the notify device under the toggles: its service name (textContent,
// never markup), or the "no device" hint when the server reports none.
// undefined (the load failed) hides both lines.
function renderNotifyTarget(service: string | null | undefined): void {
  const row = document.getElementById('notifySettingsTargetRow');
  const name = document.getElementById('notifySettingsTarget');
  const none = document.getElementById('notifySettingsNoTarget');
  if (name) name.textContent = service ?? '';
  if (row) row.hidden = !service;
  if (none) none.hidden = service !== null;
}

// What the server stores; a failed save puts the switch back to it.
const _stored: Partial<Record<NotifyKey, boolean>> = {};
// One save at a time: the server merges each one into the stored settings.
let _saving: Promise<void> = Promise.resolve();

function _box(key: NotifyKey): HTMLInputElement | null {
  return document.getElementById('notifySettingsList')?.querySelector<HTMLInputElement>(`[data-notify-key="${key}"]`) ?? null;
}

export async function loadNotifySettingsCard(): Promise<void> {
  if (!document.getElementById('notifySettingsList')) return;
  // A failed load shows every switch on (the server's default for an unset
  // toggle) and no device line.
  const settings: NotifySettings | null = await getNotifySettings().catch(() => null);
  KEYS.forEach(key => {
    _stored[key] = settings ? settings[key] : true;
    const box = _box(key);
    if (box) box.checked = _stored[key];
  });
  renderNotifyTarget(settings ? settings.baristaNotifyService : undefined);
}

async function _save(key: NotifyKey, on: boolean): Promise<void> {
  const update: NotifySettingsUpdate = { [key]: on };
  const r = await putNotifySettings(update).catch(() => null);
  if (r?.ok) { _stored[key] = on; return; }
  const box = _box(key);
  if (box) box.checked = _stored[key] ?? true;
  showToast(r ? t('error_generic', r.status) : t('autosave_failed'));
}

/** Stores one flipped switch; the change listener on the card's list calls it. */
export function saveNotifySwitch(box: HTMLInputElement): Promise<void> {
  const key = KEYS.find(k => k === box.dataset.notifyKey);
  if (!key) return Promise.resolve();
  const on = box.checked;
  _saving = _saving.then(() => _save(key, on));
  return _saving;
}
