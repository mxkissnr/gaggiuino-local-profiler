// #614: notify_preheat_ready/notify_low_stock moved from the Orders admin
// panel (only rendered when enable_orders: true) to an always-visible
// "Notifications" Settings card. This tests that the card reads/writes the
// same /api/orders/settings blob independently of views/orders.ts — same
// apiFetch-spy pattern as the other settings-card tests, same fake-DOM
// pattern as test/machines-settings-theme-form.test.ts.
import { describe, it, expect, beforeEach, vi } from 'vitest';

// vitest's node environment has no browser globals; stub them through a loose
// view of globalThis so the minimal fakes below need not satisfy the full
// Storage/Navigator shapes.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };

const { S } = await import('../public-src/state/index.js');
const apiModule = await import('../public-src/api/transport.js');
const fetchSpy = vi.spyOn(apiModule, 'apiFetch');

// Minimal fake checkbox + container, just enough for querySelector(All)
// on [data-notify-key="..."]/[data-notify-key] to work.
class FakeCheckbox {
  dataset: { notifyKey: string };
  checked = false;
  constructor(key: string) {
    this.dataset = { notifyKey: key };
  }
}
class FakeList {
  _boxes: FakeCheckbox[];
  constructor(keys: string[]) {
    this._boxes = keys.map((k) => new FakeCheckbox(k));
  }
  querySelector(sel: string): FakeCheckbox {
    const key = /data-notify-key="([^"]+)"/.exec(sel)?.[1];
    return this._boxes.find((b) => b.dataset.notifyKey === key)!;
  }
  querySelectorAll(): FakeCheckbox[] { return this._boxes; }
}
class FakeButton {
  textContent = '';
  innerHTML = '';
}

const showToast = vi.fn();

let list: FakeList | undefined;
let btn: FakeButton;
g.document = {
  getElementById: (id: string) => {
    if (id === 'notifySettingsList') return list;
    if (id === 'notifySettingsSaveBtn') return btn;
    return undefined;
  },
};

const { loadNotifySettingsCard, saveNotifySettings } = await import('../public-src/components/notify-settings.js');

beforeEach(() => {
  S.currentLang = 'en';
  S.ordersFeature = null;
  fetchSpy.mockReset();
  showToast.mockReset();
  g.window = { showToast };
  list = new FakeList(['notify_preheat_ready', 'notify_low_stock']);
  btn = new FakeButton();
});

describe('loadNotifySettingsCard', () => {
  it('checks both boxes when the settings blob has no explicit false (undefined == on, #603 convention)', async () => {
    fetchSpy.mockResolvedValue({ ok: true, json: () => Promise.resolve({ enabled: true }) } as unknown as Response);
    await loadNotifySettingsCard();
    expect(list!.querySelector('[data-notify-key="notify_preheat_ready"]').checked).toBe(true);
    expect(list!.querySelector('[data-notify-key="notify_low_stock"]').checked).toBe(true);
  });

  it('unchecks a box whose key is explicitly false in the settings blob', async () => {
    fetchSpy.mockResolvedValue({ ok: true, json: () => Promise.resolve({ enabled: true, notify_low_stock: false }) } as unknown as Response);
    await loadNotifySettingsCard();
    expect(list!.querySelector('[data-notify-key="notify_preheat_ready"]').checked).toBe(true);
    expect(list!.querySelector('[data-notify-key="notify_low_stock"]').checked).toBe(false);
  });

  it('does not request the orders settings while the orders feature is off (#2302)', async () => {
    S.ordersFeature = false;
    // The boxes start unchecked here, so "stays checked" can only come from
    // the card's own `settings[key] !== false` defaulting over {}.
    list!.querySelector('[data-notify-key="notify_preheat_ready"]').checked = false;
    list!.querySelector('[data-notify-key="notify_low_stock"]').checked = false;
    await loadNotifySettingsCard();
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(list!.querySelector('[data-notify-key="notify_preheat_ready"]').checked).toBe(true);
    expect(list!.querySelector('[data-notify-key="notify_low_stock"]').checked).toBe(true);
  });

  it('reads the orders settings while the orders feature is on (#2302)', async () => {
    S.ordersFeature = true;
    fetchSpy.mockResolvedValue({ ok: true, json: () => Promise.resolve({ notify_low_stock: false }) } as unknown as Response);
    await loadNotifySettingsCard();
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    expect(fetchSpy.mock.calls[0]?.[0]).toBe('api/orders/settings');
    expect(list!.querySelector('[data-notify-key="notify_preheat_ready"]').checked).toBe(true);
    expect(list!.querySelector('[data-notify-key="notify_low_stock"]').checked).toBe(false);
  });

  it('asks for the orders settings while the feature state is still unknown (#2302)', async () => {
    // null = the status poll has not answered yet; the card keeps its pre-slice
    // behaviour instead of silently showing defaults forever.
    S.ordersFeature = null;
    fetchSpy.mockResolvedValue({ ok: true, json: () => Promise.resolve({ notify_preheat_ready: false }) } as unknown as Response);
    await loadNotifySettingsCard();
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    expect(list!.querySelector('[data-notify-key="notify_preheat_ready"]').checked).toBe(false);
    expect(list!.querySelector('[data-notify-key="notify_low_stock"]').checked).toBe(true);
  });

  it('is a no-op when the card is not in the DOM (e.g. view not yet rendered) — does not throw', async () => {
    list = undefined;
    await expect(loadNotifySettingsCard()).resolves.toBeUndefined();
    expect(fetchSpy).not.toHaveBeenCalled();
  });
});

describe('saveNotifySettings', () => {
  it('POSTs only the two toggle keys — no settings GET and no enabled round-trip', async () => {
    list!.querySelector('[data-notify-key="notify_preheat_ready"]').checked = true;
    list!.querySelector('[data-notify-key="notify_low_stock"]').checked = false;
    fetchSpy.mockResolvedValueOnce({ ok: true, json: () => Promise.resolve({}) } as unknown as Response);

    await saveNotifySettings();

    expect(fetchSpy).toHaveBeenCalledTimes(1);
    expect(fetchSpy).toHaveBeenNthCalledWith(1, 'api/orders/settings', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ notify_preheat_ready: true, notify_low_stock: false }),
    });
  });

  it('does not clobber unrelated settings keys — only sends the two toggle keys', async () => {
    fetchSpy.mockResolvedValueOnce({ ok: true, json: () => Promise.resolve({}) } as unknown as Response);

    await saveNotifySettings();

    const postCall = fetchSpy.mock.calls[0];
    const postBody = JSON.parse(postCall?.[1]?.body as string) as Record<string, unknown>;
    expect(postBody).toEqual({ notify_preheat_ready: false, notify_low_stock: false });
  });

  it('shows the saved confirmation as a drawn icon plus text, not a baked-in glyph (#811)', async () => {
    fetchSpy.mockResolvedValue({ ok: true, json: () => Promise.resolve({}) } as unknown as Response);
    await saveNotifySettings();
    expect(btn.innerHTML).toContain('Saved');
    expect(btn.innerHTML).toContain('<svg');
    expect(btn.innerHTML).not.toContain('✓'); // no leftover '✓' glyph
  });

  it('shows the error toast and not the saved state when the POST fails', async () => {
    fetchSpy.mockResolvedValueOnce({ ok: false, status: 500, json: () => Promise.resolve({}) } as unknown as Response);

    await saveNotifySettings();

    expect(showToast).toHaveBeenCalledWith('Error: 500');
    expect(btn.innerHTML).not.toContain('Saved');
  });
});
