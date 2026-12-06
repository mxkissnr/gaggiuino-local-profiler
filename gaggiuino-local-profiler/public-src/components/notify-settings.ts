// Machine/library notification toggles — Settings page card (#614).
// notify_preheat_ready and notify_low_stock fire regardless of
// enable_orders, but #603 originally placed their toggles inside the Orders
// admin panel's
// "Benachrichtigungstypen" section, which only renders when Orders is
// enabled — users without Orders had no way to reach them. This card is
// always visible and reads/writes the same /api/orders/settings blob as
// views/orders.ts's saveNotifyToggles() for the remaining 3 order-specific
// toggles. Go gates that route on enable_orders like every /api/orders* route
// (404 while off), so the card only reads it while orders are on (#2302).
// Loaded at app init after the status poll (boot/data.ts), so it doesn't
// depend on views/orders.ts's code ever having run.
import { getOrdersSettings, postOrdersSettings } from '../api/orders.js';
import { S } from '../state/index.js';
import type { OrdersSettings, OrdersSettingsUpdate } from '../api/types.js';
import { t, tHtml } from '../i18n.js';
import { html } from '../utils.js';
import { CHECK_ICON_SVG } from '../icons.js';

// The boolean toggles this card owns (the remaining order-specific ones live
// in views/orders.ts's saveNotifyToggles()).
type NotifyKey =
  | 'notify_preheat_ready'
  | 'notify_low_stock'
  | 'notify_shop_state'
  | 'notify_new_order'
  | 'notify_order_status';

const KEYS: NotifyKey[] = ['notify_preheat_ready', 'notify_low_stock'];

export async function loadNotifySettingsCard(): Promise<void> {
  const list = document.getElementById('notifySettingsList');
  if (!list) return;
  // #2302: Go answers every /api/orders* route with 404 while the orders
  // feature is off, so the card does not ask then and shows the defaults.
  const settings: OrdersSettings = S.ordersFeature === false ? {} : await getOrdersSettings().catch(() => ({}));
  KEYS.forEach(key => {
    const cb = list.querySelector<HTMLInputElement>(`[data-notify-key="${key}"]`);
    if (cb) cb.checked = settings[key] !== false;
  });
}

export async function saveNotifySettings(): Promise<void> {
  const list = document.getElementById('notifySettingsList');
  if (!list) return;
  const body: OrdersSettingsUpdate = {};
  list.querySelectorAll<HTMLInputElement>('[data-notify-key]').forEach(cb => {
    const key = cb.dataset.notifyKey as NotifyKey;
    body[key] = cb.checked;
  });
  const r = await postOrdersSettings(body);
  if (!r.ok) { window.showToast?.(t('error_generic', r.status)); return; }
  const btn = document.getElementById('notifySettingsSaveBtn');
  if (btn) {
    btn.innerHTML = html`${CHECK_ICON_SVG} ${tHtml('orders_types_saved')}`;
    setTimeout(() => { btn.textContent = t('orders_types_save'); }, 2000);
  }
}
