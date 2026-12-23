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
// init (boot/data.ts) and by the Settings page's push row, so it doesn't
// depend on views/orders.ts's code ever having run.
import { getNotifySettings, putNotifySettings } from '../api/orders.js';
import type { NotifySettings, NotifySettingsUpdate } from '../api/types.js';
import { t, tHtml } from '../i18n.js';
import { html } from '../utils.js';
import { CHECK_ICON_SVG } from '../icons.js';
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

export async function loadNotifySettingsCard(): Promise<void> {
  const list = document.getElementById('notifySettingsList');
  if (!list) return;
  // A failed load shows every toggle on (the server's default for an unset
  // toggle) and no device line.
  const settings: NotifySettings | null = await getNotifySettings().catch(() => null);
  KEYS.forEach(key => {
    const cb = list.querySelector<HTMLInputElement>(`[data-notify-key="${key}"]`);
    if (cb) cb.checked = settings ? settings[key] : true;
  });
  renderNotifyTarget(settings ? settings.baristaNotifyService : undefined);
}

export async function saveNotifySettings(): Promise<void> {
  const list = document.getElementById('notifySettingsList');
  if (!list) return;
  const body: NotifySettingsUpdate = {};
  list.querySelectorAll<HTMLInputElement>('[data-notify-key]').forEach(cb => {
    const key = cb.dataset.notifyKey as NotifyKey;
    body[key] = cb.checked;
  });
  const r = await putNotifySettings(body);
  if (!r.ok) { showToast(t('error_generic', r.status)); return; }
  const btn = document.getElementById('notifySettingsSaveBtn');
  if (btn) {
    btn.innerHTML = html`${CHECK_ICON_SVG} ${tHtml('orders_types_saved')}`;
    setTimeout(() => { btn.textContent = t('orders_types_save'); }, 2000);
  }
}
