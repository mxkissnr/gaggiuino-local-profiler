import { apiFetch, apiFetchJson, pathSeg } from './fetch.js';
import type {
  MenuItem, MilkStock, NotifyMapping, NotifyMappingView, NotifyService, NotifySettings,
  NotifySettingsUpdate, Order, OrderStats, OrdersSettings, OrdersSettingsUpdate, QueueEta,
} from './types.js';

// Typed client for the `orders` domain (go/internal/orders — every /api/orders*
// route, plus the deliberately-ungated GET /api/menu and /api/notify/settings
// that package also owns).
// Package A3b of the TS migration (#1110).
//
// Same contract as api/shots.ts: URL building and the JSON-headers boilerplate
// live here, and each helper keeps the error handling of the call it replaced —
// the Response-returning ones let the caller inspect `ok`/`status`, the rest
// parse their body via apiFetchJson (see api/fetch.ts).

// ── Settings ─────────────────────────────────────────────────────────────

/** GET /api/orders/settings. */
export function getOrdersSettings(): Promise<OrdersSettings> {
  return apiFetchJson<OrdersSettings>('api/orders/settings');
}

/** GET /api/orders/settings as a response: the kiosk tells "orders are off" (404) from a failure. */
export function fetchOrdersSettings(): Promise<Response> {
  return apiFetch('api/orders/settings');
}

/**
 * POST /api/orders/settings — the backend overwrites the stored blob, so
 * callers round-trip the keys they want to keep and `enabled` is required.
 */
export function postOrdersSettings(settings: OrdersSettingsUpdate): Promise<Response> {
  return apiFetch('api/orders/settings', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(settings),
  });
}

// ── Notification settings (#2359) ────────────────────────────────────────

/**
 * GET /api/notify/settings — the preheat-ready and low-stock toggles and the
 * notify device they go to. Not gated on the orders feature, unlike every
 * /api/orders* route.
 */
export function getNotifySettings(): Promise<NotifySettings> {
  return apiFetchJson<NotifySettings>('api/notify/settings');
}

/**
 * PUT /api/notify/settings — a partial update of the three toggles; the device
 * is read-only here. Go rejects any other key or a bad value with 400 and
 * stores nothing.
 */
export function putNotifySettings(update: NotifySettingsUpdate): Promise<Response> {
  return apiFetch('api/notify/settings', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(update),
  });
}

// ── Kiosk key ────────────────────────────────────────────────────────────

/** GET/POST /api/orders/kiosk-key body: the guest kiosk's orders-only key. */
export interface KioskKey {
  kioskKey: string;
}

/**
 * GET /api/orders/kiosk-key — the key a kiosk tablet authenticates with. The
 * backend creates one on the first call, so simply reading it here mints one.
 */
export function getKioskKey(): Promise<KioskKey> {
  return apiFetchJson<KioskKey>('api/orders/kiosk-key');
}

/** POST /api/orders/kiosk-key/rotate — a fresh key; the previous one stops working at once. */
export function rotateKioskKey(): Promise<KioskKey> {
  return apiFetchJson<KioskKey>('api/orders/kiosk-key/rotate', { method: 'POST' });
}

// ── Orders / queue / stats ───────────────────────────────────────────────

/** GET /api/orders — active (pending + accepted) orders, newest-first. */
export function listOrders(): Promise<Order[]> {
  return apiFetchJson<Order[]>('api/orders?history=1');
}

/**
 * POST /api/orders — place a guest order. Returns the raw Response so the
 * caller can tell a 429 (rate-limited) from any other failure and read the
 * server's `error` body.
 */
export function placeOrder(body: {
  item: string;
  customer: string;
  note?: string;
  variant?: string;
}): Promise<Response> {
  return apiFetch('api/orders', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
}

/** GET /api/orders/queue-eta. */
export function getQueueEta(): Promise<QueueEta> {
  return apiFetchJson<QueueEta>('api/orders/queue-eta');
}

/** GET /api/orders/milk-stock — per-milk stock left after active-order demand. */
export function getMilkStock(): Promise<MilkStock[]> {
  return apiFetchJson<MilkStock[]>('api/orders/milk-stock');
}

/** GET /api/orders/stats — completed-order rollups. */
export function getOrdersStats(): Promise<OrderStats> {
  return apiFetchJson<OrderStats>('api/orders/stats');
}

/** POST /api/orders/{id}/accept. */
export function postOrderAccept(id: string, eta: number): Promise<Response> {
  return apiFetch(`api/orders/${pathSeg(id)}/accept`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ eta }),
  });
}

/** POST /api/orders/{id}/decline. */
export function postOrderDecline(id: string, reason: string): Promise<Response> {
  return apiFetch(`api/orders/${pathSeg(id)}/decline`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ reason }),
  });
}

/** POST /api/orders/{id}/complete. */
export function postOrderComplete(id: string): Promise<Response> {
  return apiFetch(`api/orders/${pathSeg(id)}/complete`, { method: 'POST' });
}

/** DELETE /api/orders/{id}. */
export function deleteOrderById(id: string): Promise<Response> {
  return apiFetch(`api/orders/${pathSeg(id)}`, { method: 'DELETE' });
}

/** DELETE /api/orders/history — clears every done/declined order. */
export function deleteOrderHistory(): Promise<Response> {
  return apiFetch('api/orders/history', { method: 'DELETE' });
}

// ── Menu ─────────────────────────────────────────────────────────────────

/**
 * GET /api/menu — the public, deliberately-ungated drink menu: the kiosk page
 * and the annotation panel's drink pills both read it. Rejects on a non-ok
 * status (apiFetchJson); both callers catch that.
 */
export function getMenu(): Promise<MenuItem[]> {
  return apiFetchJson<MenuItem[]>('api/menu');
}

/** GET /api/orders/menu (the gated twin of GET /api/menu). */
export function getOrdersMenu(): Promise<MenuItem[]> {
  return apiFetchJson<MenuItem[]>('api/orders/menu');
}

/** POST /api/orders/menu — add a drink to the menu. */
export function postOrdersMenu({ name, emoji }: { name: string; emoji: string }): Promise<Response> {
  return apiFetch('api/orders/menu', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name, emoji }),
  });
}

/** PUT /api/orders/menu/{id} — patch one menu item (trending/milkMl/variants/useBeans/useMilks). */
export function putMenuItem(id: string, patch: Partial<MenuItem>): Promise<Response> {
  return apiFetch(`api/orders/menu/${pathSeg(id)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(patch),
  });
}

/** DELETE /api/orders/menu/{id}. */
export function deleteMenuItem(id: string): Promise<Response> {
  return apiFetch(`api/orders/menu/${pathSeg(id)}`, { method: 'DELETE' });
}

// ── Notifications ────────────────────────────────────────────────────────

/** GET /api/orders/notify-services — the HA notify.* services (empty when HA is off). */
export function getNotifyServices(): Promise<NotifyService[]> {
  return apiFetchJson<NotifyService[]>('api/orders/notify-services');
}

/** GET /api/orders/notify-mapping — saved haUserId→service map plus known customer names. */
export function getNotifyMapping(): Promise<NotifyMappingView> {
  return apiFetchJson<NotifyMappingView>('api/orders/notify-mapping');
}

/** POST /api/orders/notify-mapping — replace the haUserId→service map. */
export function postNotifyMapping(mapping: NotifyMapping): Promise<Response> {
  return apiFetch('api/orders/notify-mapping', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(mapping),
  });
}
