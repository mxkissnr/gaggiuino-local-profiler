// #614: notify_preheat_ready/notify_low_stock moved from the Orders admin
// panel (only rendered when enable_orders: true) to an always-visible
// "Notifications" Settings card. #2359: the card reads and writes them through
// GET/PUT /api/notify/settings, which Go serves whether or not the orders
// feature is on (every /api/orders* route answers 404 while it is off), and
// shows the notify device they go to. Same apiFetch-spy pattern as the other
// settings-card tests, same fake-DOM pattern as
// test/machines-settings-theme-form.test.ts.
import { describe, it, expect, beforeEach, vi } from 'vitest';

// The tests watch toasts on their window stub.
vi.mock('../public-src/components/toast.js', () => ({
  showToast: (...args: unknown[]) => { (globalThis as unknown as { window?: { showToast?: (...a: unknown[]) => void } }).window?.showToast?.(...args); },
}));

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


// The device line (#notifySettingsTargetRow holding #notifySettingsTarget)
// and the no-device hint (#notifySettingsNoTarget), both hidden in markup.
class FakeLine {
  hidden = true;
  textContent = '';
}

const showToast = vi.fn();

let list: FakeList | undefined;
let targetRow: FakeLine;
let target: FakeLine;
let noTarget: FakeLine;
g.document = {
  getElementById: (id: string) => {
    if (id === 'notifySettingsList') return list;
    if (id === 'notifySettingsTargetRow') return targetRow;
    if (id === 'notifySettingsTarget') return target;
    if (id === 'notifySettingsNoTarget') return noTarget;
    return undefined;
  },
};

const { loadNotifySettingsCard, saveNotifySwitch } = await import('../public-src/components/notify-settings.js');

function answer(body: unknown): void {
  fetchSpy.mockResolvedValue({ ok: true, json: () => Promise.resolve(body) } as unknown as Response);
}

beforeEach(() => {
  S.currentLang = 'en';
  S.ordersFeature = null;
  fetchSpy.mockReset();
  showToast.mockReset();
  g.window = { showToast };
  list = new FakeList(['notify_preheat_ready', 'notify_low_stock', 'notify_maintenance_due']);
  targetRow = new FakeLine();
  target = new FakeLine();
  noTarget = new FakeLine();
});

describe('loadNotifySettingsCard', () => {
  it('reads the notify settings route, not the orders settings route (#2359)', async () => {
    answer({ notify_preheat_ready: true, notify_low_stock: true, notify_maintenance_due: true, baristaNotifyService: null });
    await loadNotifySettingsCard();
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    expect(fetchSpy.mock.calls[0]?.[0]).toBe('api/notify/settings');
  });

  it('loads the toggles while the orders feature is off (#2359)', async () => {
    S.ordersFeature = false;
    answer({ notify_preheat_ready: false, notify_low_stock: true, notify_maintenance_due: true, baristaNotifyService: 'notify.barista' });
    await loadNotifySettingsCard();
    expect(fetchSpy.mock.calls[0]?.[0]).toBe('api/notify/settings');
    expect(list!.querySelector('[data-notify-key="notify_preheat_ready"]').checked).toBe(false);
    expect(list!.querySelector('[data-notify-key="notify_low_stock"]').checked).toBe(true);
  });

  it('shows the notify device the server reports (#2359)', async () => {
    answer({ notify_preheat_ready: true, notify_low_stock: true, notify_maintenance_due: true, baristaNotifyService: 'notify.mobile_app_pixel' });
    await loadNotifySettingsCard();
    expect(target.textContent).toBe('notify.mobile_app_pixel');
    expect(targetRow.hidden).toBe(false);
    expect(noTarget.hidden).toBe(true);
  });

  it('shows the no-device hint when the server reports no device (#2359)', async () => {
    answer({ notify_preheat_ready: true, notify_low_stock: true, notify_maintenance_due: true, baristaNotifyService: null });
    await loadNotifySettingsCard();
    expect(targetRow.hidden).toBe(true);
    expect(noTarget.hidden).toBe(false);
  });

  it('keeps both boxes on and shows no device line when the load fails', async () => {
    fetchSpy.mockResolvedValue({ ok: false, status: 500, json: () => Promise.resolve({}) } as unknown as Response);
    await loadNotifySettingsCard();
    expect(list!.querySelector('[data-notify-key="notify_preheat_ready"]').checked).toBe(true);
    expect(list!.querySelector('[data-notify-key="notify_low_stock"]').checked).toBe(true);
    expect(targetRow.hidden).toBe(true);
    expect(noTarget.hidden).toBe(true);
  });

  it('is a no-op when the card is not in the DOM (e.g. view not yet rendered) — does not throw', async () => {
    list = undefined;
    await expect(loadNotifySettingsCard()).resolves.toBeUndefined();
    expect(fetchSpy).not.toHaveBeenCalled();
  });
});

describe('saveNotifySwitch (#2589)', () => {
  const ok = () => ({ ok: true, json: () => Promise.resolve({}) } as unknown as Response);
  const failed = () => ({ ok: false, status: 500, json: () => Promise.resolve({}) } as unknown as Response);
  const box = (key: string) => list!.querySelector(`[data-notify-key="${key}"]`);
  const flip = (key: string, on: boolean) => {
    box(key).checked = on;
    return saveNotifySwitch(box(key) as unknown as HTMLInputElement);
  };

  beforeEach(async () => {
    answer({ notify_preheat_ready: true, notify_low_stock: true, notify_maintenance_due: true, baristaNotifyService: null });
    await loadNotifySettingsCard();
    fetchSpy.mockReset();
  });

  it('stores only the flipped switch, also while the orders feature is off', async () => {
    S.ordersFeature = false;
    fetchSpy.mockResolvedValueOnce(ok());
    await flip('notify_maintenance_due', false);
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    expect(fetchSpy).toHaveBeenCalledWith('api/notify/settings', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ notify_maintenance_due: false }),
    });
    expect(box('notify_maintenance_due').checked).toBe(false);
    expect(showToast).not.toHaveBeenCalled();
  });

  it('puts the switch back and shows an error when the server refuses', async () => {
    fetchSpy.mockResolvedValueOnce(failed());
    await flip('notify_low_stock', false);
    expect(box('notify_low_stock').checked).toBe(true);
    expect(showToast).toHaveBeenCalledWith('Error: 500');
  });

  it('puts the switch back and says so when the app is unreachable', async () => {
    fetchSpy.mockRejectedValueOnce(new Error('offline'));
    await flip('notify_low_stock', false);
    expect(box('notify_low_stock').checked).toBe(true);
    expect(showToast).toHaveBeenCalledWith('Not saved');
  });

  it('goes back to the last stored value, not to the one from the page load', async () => {
    fetchSpy.mockResolvedValueOnce(ok()).mockResolvedValueOnce(failed());
    await flip('notify_low_stock', false);
    await flip('notify_low_stock', true);
    expect(box('notify_low_stock').checked).toBe(false);
  });

  it('sends quick flips one after the other', async () => {
    let release: (r: Response) => void = () => {};
    fetchSpy.mockReturnValueOnce(new Promise<Response>(resolve => { release = resolve; })).mockResolvedValueOnce(ok());
    const first = flip('notify_low_stock', false);
    const second = flip('notify_preheat_ready', false);
    await Promise.resolve();
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    release(ok());
    await Promise.all([first, second]);
    expect(fetchSpy).toHaveBeenCalledTimes(2);
  });
});
