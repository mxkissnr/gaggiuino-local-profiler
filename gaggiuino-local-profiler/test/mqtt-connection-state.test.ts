// #2658: the MQTT settings card shows the live broker connection state and
// polls after a save until the state is no longer "connecting" (or five tries
// passed). Same fake-DOM + apiFetch spy pattern as
// test/mqtt-settings-discovered-password.test.ts.
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import fr from '../public-src/i18n/fr.js';
import en from '../public-src/i18n/en.js';

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };
g.window ??= {};

const { S } = await import('../public-src/state/index.js');
const apiModule = await import('../public-src/api/transport.js');
const fetchSpy = vi.spyOn(apiModule, 'apiFetch');

class FakeEl {
  value = '';
  placeholder = '';
  checked = false;
  style: Record<string, string> = {};
  innerHTML = '';
  textContent = '';
}

const IDS = [
  'mqttHost', 'mqttPort', 'mqttUsername', 'mqttPassword', 'mqttPrefix', 'mqttTls',
  'mqttPasswordRemove', 'mqttPasswordRemoveRow', 'mqttDiscoveryHint',
  'mqttSettingsCard', 'mqttConnFields', 'mqttSettingsResult',
];
let els: Record<string, FakeEl>;

g.document = {
  getElementById: (id: string) => els[id] ?? null,
  querySelectorAll: () => [],
};

const { loadMqttSettings, saveMqttSettings, applyMqttToMachine } = await import('../public-src/components/mqtt-settings.js');

type Conn = 'off' | 'waiting' | 'connecting' | 'connected' | 'refused' | 'unreachable' | undefined;

function settingsResp(transport: 'websocket' | 'mqtt', connection: Conn) {
  return {
    ok: true,
    json: () => Promise.resolve({
      transport, host: 'broker.local', port: 1883, username: '',
      prefix: 'gaggiuino', tls: false, connection,
    }),
  } as unknown as Response;
}

function discoveryResp() {
  return { ok: true, json: () => Promise.resolve({ available: false }) } as unknown as Response;
}

let settingsGets: number;
let pollQueue: Conn[];
let postOk: boolean;

function installFetch() {
  fetchSpy.mockImplementation((url: string, opts?: RequestInit) => {
    if (url === 'api/mqtt/discovery') return Promise.resolve(discoveryResp());
    if (url === 'api/mqtt/settings' && opts?.method === 'POST') {
      return Promise.resolve(postOk
        ? { ok: true, json: () => Promise.resolve({}) } as unknown as Response
        : { ok: false, status: 500, json: () => Promise.resolve({ error: 'boom' }) } as unknown as Response);
    }
    if (url === 'api/mqtt/apply-to-machine' && opts?.method === 'POST') {
      return Promise.resolve({ ok: true, json: () => Promise.resolve({}) } as unknown as Response);
    }
    if (url === 'api/mqtt/settings') {
      const state = pollQueue[Math.min(settingsGets, pollQueue.length - 1)];
      settingsGets += 1;
      return Promise.resolve(settingsResp('mqtt', state));
    }
    return Promise.reject(new Error(`unexpected fetch ${url}`));
  });
}

async function tick(ms = 2000) {
  await vi.advanceTimersByTimeAsync(ms);
  await vi.advanceTimersByTimeAsync(0);
  for (let i = 0; i < 5; i += 1) await Promise.resolve();
}

beforeEach(() => {
  vi.useFakeTimers();
  S.currentLang = 'en';
  S.machines = [];
  fetchSpy.mockReset();
  els = {};
  for (const id of IDS) els[id] = new FakeEl();
  settingsGets = 0;
  pollQueue = [];
  postOk = true;
});

afterEach(() => {
  vi.useRealTimers();
});

describe('MQTT connection state (#2658)', () => {
  it('shows the right text for each state when MQTT is selected', async () => {
    const cases: [Conn, string][] = [
      ['waiting', en.settings_mqtt_state_waiting as string],
      ['connecting', en.settings_mqtt_state_connecting as string],
      ['connected', en.settings_mqtt_state_connected as string],
      ['refused', en.settings_mqtt_state_refused as string],
      ['unreachable', en.settings_mqtt_state_unreachable as string],
    ];
    for (const [state, expected] of cases) {
      settingsGets = 0;
      pollQueue = [state];
      installFetch();
      await loadMqttSettings();
      expect(els.mqttSettingsResult!.textContent, `state ${state}`).toBe(expected);
    }
  });

  it('leaves the element empty with the WebSocket transport', async () => {
    fetchSpy.mockImplementation((url: string) => {
      if (url === 'api/mqtt/discovery') return Promise.resolve(discoveryResp());
      return Promise.resolve(settingsResp('websocket', 'connected'));
    });
    await loadMqttSettings();
    expect(els.mqttSettingsResult!.textContent).toBe('');
  });

  it('polls after a save until the state is refused and shows that text', async () => {
    pollQueue = ['connecting', 'connecting', 'refused'];
    installFetch();
    await loadMqttSettings();
    await saveMqttSettings();

    await tick();
    expect(els.mqttSettingsResult!.textContent).toBe(en.settings_mqtt_state_connecting as string);
    await tick();
    expect(els.mqttSettingsResult!.textContent).toBe(en.settings_mqtt_state_refused as string);

    const gets = settingsGets;
    await tick();
    expect(settingsGets).toBe(gets);
  });

  it('polls after a save through waiting until it is connected', async () => {
    pollQueue = ['waiting', 'waiting', 'connected'];
    installFetch();
    await loadMqttSettings();
    await saveMqttSettings();

    await tick();
    expect(els.mqttSettingsResult!.textContent).toBe(en.settings_mqtt_state_waiting as string);
    await tick();
    expect(els.mqttSettingsResult!.textContent).toBe(en.settings_mqtt_state_connected as string);

    const gets = settingsGets;
    await tick();
    expect(settingsGets).toBe(gets);
  });

  it('stops after five tries that all say waiting', async () => {
    pollQueue = ['waiting'];
    installFetch();
    await loadMqttSettings();
    const afterLoad = settingsGets;
    await saveMqttSettings();

    for (let i = 0; i < 5; i += 1) await tick();
    expect(settingsGets - afterLoad).toBe(5);
    expect(els.mqttSettingsResult!.textContent).toBe(en.settings_mqtt_state_waiting as string);

    await tick();
    expect(settingsGets - afterLoad).toBe(5);
  });

  it('stops after five tries that all say connecting', async () => {
    pollQueue = ['connecting'];
    installFetch();
    await loadMqttSettings();
    const afterLoad = settingsGets;
    await saveMqttSettings();

    for (let i = 0; i < 5; i += 1) await tick();
    expect(settingsGets - afterLoad).toBe(5);
    expect(els.mqttSettingsResult!.textContent).toBe(en.settings_mqtt_state_connecting as string);

    await tick();
    expect(settingsGets - afterLoad).toBe(5);
  });

  it('a second save ends the first series', async () => {
    pollQueue = ['connecting'];
    installFetch();
    await loadMqttSettings();
    const afterLoad = settingsGets;

    await saveMqttSettings();
    await tick();
    expect(settingsGets - afterLoad).toBe(1);

    await saveMqttSettings();
    await tick();
    expect(settingsGets - afterLoad).toBe(2);

    await tick();
    expect(settingsGets - afterLoad).toBe(3);
  });

  it('apply ends the poll so the result is not overwritten', async () => {
    pollQueue = ['connecting'];
    installFetch();
    await loadMqttSettings();
    const afterLoad = settingsGets;
    await saveMqttSettings();
    await tick();
    expect(settingsGets - afterLoad).toBe(1);

    await applyMqttToMachine();
    expect(els.mqttSettingsResult!.innerHTML).toContain(en.settings_mqtt_applied as string);
    expect(els.mqttSettingsResult!.textContent).toBe(en.settings_mqtt_applying as string);

    const getsAfterApply = settingsGets;
    await tick(12000);
    expect(settingsGets).toBe(getsAfterApply);
    expect(els.mqttSettingsResult!.textContent).toBe(en.settings_mqtt_applying as string);
    expect(els.mqttSettingsResult!.innerHTML).toContain(en.settings_mqtt_applied as string);
  });

  it('a failed save changes nothing and starts no poll', async () => {
    pollQueue = ['connecting'];
    installFetch();
    await loadMqttSettings();
    const afterLoad = settingsGets;
    postOk = false;

    await saveMqttSettings();
    expect(els.mqttSettingsResult!.textContent).toBe('Error: boom');
    expect(vi.getTimerCount()).toBe(0);

    await tick(10000);
    expect(settingsGets - afterLoad).toBe(0);
    expect(els.mqttSettingsResult!.textContent).toBe('Error: boom');
  });
});

describe('French statistics period line (#2658)', () => {
  it('reads sur les 30 derniers jours and sur tout l’historique, never en les', () => {
    const sub = fr.analytics_verdict_sub as (n: number, period: string) => string;
    const days = fr.analytics_period_days as (n: number) => string;
    const line30 = sub(12, days(30));
    const lineAll = sub(12, fr.analytics_period_all as string);
    expect(line30).toBe('12 shots sur les 30 derniers jours');
    expect(lineAll).toBe('12 shots sur tout l’historique');
    expect(line30).not.toContain('en les');
    expect(lineAll).not.toContain('en les');
  });
});
