// #1762: GET api/machine/settings?category=system now fails fast (502) when
// the machine is known offline, and the release-channel select must be
// disabled after that failure so nobody picks a channel whose save would
// silently fail. A later successful load must re-enable it.
import { describe, it, expect, beforeEach, vi } from 'vitest';

// vitest's node environment has no browser globals; stub them through a loose
// view of globalThis (same bridge as machines-settings-theme-form.test.ts).
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };
g.window ??= globalThis;

// Minimal fake DOM: enough for openMachineForm()/syncThemeFormUI() to run and
// for loadReleaseChannel() to read/write the select's value and disabled flag.
class FakeEl {
  value = '';
  innerHTML = '';
  textContent = '';
  style: Record<string, string> = {};
  disabled = false;
  setAttribute(): void {}
  removeAttribute(): void {}
  addEventListener(): void {}
  removeEventListener(): void {}
  focus(): void {}
  constructor() {
    this.value = '';
    this.innerHTML = '';
    this.textContent = '';
    this.style = {};
  }
  querySelectorAll(): unknown[] { return []; }
}

const elements: Record<string, FakeEl> = {};
function fakeElement(id: string): FakeEl { return (elements[id] ??= new FakeEl()); }

g.document = { getElementById: fakeElement };

const okJson = (body: unknown) => Promise.resolve({ ok: true, json: () => Promise.resolve(body) });
const errorJson = (status: number, body: unknown) =>
  Promise.resolve({ ok: false, status, json: () => Promise.resolve(body) });

const { openMachineForm, saveMachineForm } = await import('../public-src/components/machines-settings.js');

type MachineFormArg = NonNullable<Parameters<typeof openMachineForm>[0]>;

const machine = { id: 7, name: 'Fake', type: 'gaggiuino', host: '192.168.1.50' } as unknown as MachineFormArg;

describe('release-channel select while the machine is offline (#1762)', () => {
  beforeEach(() => {
    for (const key of Object.keys(elements)) delete elements[key];
  });

  it('disables the select when the settings fetch answers 502, and re-enables it on the next successful load', async () => {
    g.fetch = () => errorJson(502, { error: 'machine offline' });
    openMachineForm(machine);
    const select = fakeElement('machineFormReleaseChannel');
    await vi.waitFor(() => expect(select.disabled).toBe(true));

    g.fetch = () => okJson({ releaseChannel: 1 });
    openMachineForm(machine);
    await vi.waitFor(() => expect(select.disabled).toBe(false));
    expect(select.value).toBe('1');
  });

  it('disables the select when the fetch rejects (network failure)', async () => {
    g.fetch = () => Promise.reject(new Error('network down'));
    openMachineForm(machine);
    const select = fakeElement('machineFormReleaseChannel');
    await vi.waitFor(() => expect(select.disabled).toBe(true));
  });
});

// #2422: a fresh install seeds a default machine (id 1, type gaggiuino) with no
// host yet. Asking for its system settings can only answer 502, so the form
// must skip the request until an address is set.
describe('opening the form of a machine without host asks for no machine settings (#2422)', () => {
  beforeEach(() => {
    for (const key of Object.keys(elements)) delete elements[key];
  });

  it('sends no settings request without a host, and one with it', async () => {
    const calls: string[] = [];
    g.fetch = (url: string) => {
      calls.push(url);
      return okJson({ releaseChannel: 1 });
    };

    openMachineForm({ id: 1, name: 'Gaggiuino', type: 'gaggiuino', host: '' }, { inline: true });
    await Promise.resolve();
    expect(calls.filter(u => u.startsWith('api/machine/settings'))).toEqual([]);

    openMachineForm({ id: 1, name: 'Gaggiuino', type: 'gaggiuino', host: 'gaggiuino.local' }, { inline: true });
    await vi.waitFor(() => expect(calls).toContain('api/machine/settings?machineId=1&category=system'));
    expect(calls.filter(u => u.startsWith('api/machine/settings'))).toHaveLength(1);
  });
});

// The machine takes the whole system block, so saving the form must neither
// write it for nothing nor send back the copy from when the form opened.
describe('saving the form writes the release channel only when it changed', () => {
  let system: Record<string, unknown>;
  let posted: Record<string, unknown>[];

  beforeEach(async () => {
    for (const key of Object.keys(elements)) delete elements[key];
    system = { releaseChannel: 1, mqttHost: 'old' };
    posted = [];
    g.fetch = (url: string, opts?: RequestInit) => {
      if (!String(url).startsWith('api/machine/settings')) return okJson(String(url) === 'api/machines' && !opts?.method ? [] : { id: 7 });
      if (opts?.method === 'POST') {
        posted.push(JSON.parse(opts.body as string) as Record<string, unknown>);
        return okJson({});
      }
      return okJson({ ...system });
    };
    openMachineForm(machine);
    await vi.waitFor(() => expect(fakeElement('machineFormReleaseChannel').value).toBe('1'));
  });

  it('writes nothing for an unchanged channel', async () => {
    await saveMachineForm();
    expect(posted).toEqual([]);
  });

  it('keeps settings changed since the form was opened', async () => {
    system.mqttHost = 'new';
    fakeElement('machineFormReleaseChannel').value = '2';
    await saveMachineForm();
    expect(posted).toEqual([{ releaseChannel: 2, mqttHost: 'new', machineId: 7 }]);
  });
});
