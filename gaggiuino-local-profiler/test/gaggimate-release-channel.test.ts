// #2598: the release channel of a GaggiMate in the machine form. The machine
// reports it with the firmware version; the form writes it only when changed.
import { describe, it, expect, beforeEach, vi } from 'vitest';
import type { FirmwareVersion } from '../public-src/api/types.js';

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };

const api = vi.hoisted(() => ({
  getFirmwareVersion: vi.fn<(id: string | number) => Promise<FirmwareVersion | null>>(),
  setFirmwareChannel: vi.fn<(id: number, channel: string) => Promise<Response>>(),
  saveMachine: vi.fn<() => Promise<Response>>(),
}));
const toast = vi.hoisted(() => vi.fn<(message: string) => void>());

vi.mock('../public-src/components/toast.js', () => ({ showToast: toast }));
vi.mock('../public-src/api/machines.js', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../public-src/api/machines.js')>()), ...api,
}));

interface Field {
  value: string; checked: boolean; textContent: string; innerHTML: string; className: string;
  style: Record<string, string>; classList: { add(): void; remove(): void };
  querySelectorAll(): unknown[]; querySelector(): null; addEventListener(): void;
  removeAttribute(): void; setAttribute(): void;
}
const field = (): Field => ({
  value: '', checked: false, textContent: '', innerHTML: '', className: '', style: {},
  classList: { add() {}, remove() {} }, querySelectorAll: () => [], querySelector: () => null,
  addEventListener() {}, removeAttribute() {}, setAttribute() {},
});
let fields: Record<string, Field> = {};
const el = (id: string): Field => (fields[id] ??= field());
const FORM = /^machine(Form|OtaChannelRow|ReleaseChannelRow)/;
g.window = { matchMedia: () => ({ matches: false }), setTimeout, clearTimeout };
g.document = {
  getElementById: (id: string) => (FORM.test(id) ? el(id) : undefined),
  querySelectorAll: () => [], body: { classList: { add() {}, remove() {} } },
};
g.fetch = () => Promise.resolve({ ok: false, status: 502, json: () => Promise.resolve({}) });

const { S } = await import('../public-src/state/index.js');
const { openMachineForm, saveMachineForm } = await import('../public-src/components/machines-settings.js');
S.currentLang = 'en';

const version = (channel: string | null): FirmwareVersion =>
  ({ installed: 'v1.10.0', latest: 'v1.10.0', updateAvailable: false, releaseUrl: null, channel });
const response = (status: number): Response => new Response('{}', { status });
const open = (id: number, type = 'gaggimate'): void =>
  openMachineForm({ id, name: 'Mate', type, host: 'mate.example' } as Parameters<typeof openMachineForm>[0], { inline: true });
const row = 'machineOtaChannelRow';
const select = 'machineFormOtaChannel';

describe('GaggiMate release channel in the machine form (#2598)', () => {
  beforeEach(() => {
    fields = {};
    toast.mockReset();
    api.getFirmwareVersion.mockReset().mockResolvedValue(version('nightly'));
    api.setFirmwareChannel.mockReset().mockResolvedValue(response(200));
    api.saveMachine.mockReset().mockResolvedValue(response(200));
  });

  it('shows the reported channel and saves nothing when it is unchanged', async () => {
    open(2);
    expect(el(row).style.display).toBe('none');
    await vi.waitFor(() => expect(el(row).style.display).toBe(''));
    expect(el(select).value).toBe('nightly');
    await saveMachineForm();
    expect(api.saveMachine).toHaveBeenCalledTimes(1);
    expect(api.setFirmwareChannel).not.toHaveBeenCalled();
  });

  it('writes a changed channel to the machine', async () => {
    open(2);
    await vi.waitFor(() => expect(el(row).style.display).toBe(''));
    el(select).value = 'latest';
    await saveMachineForm();
    expect(api.setFirmwareChannel).toHaveBeenCalledWith(2, 'latest');
    expect(toast).not.toHaveBeenCalled();
  });

  it('says so when the machine does not take the channel', async () => {
    api.setFirmwareChannel.mockResolvedValue(response(502));
    open(2);
    await vi.waitFor(() => expect(el(row).style.display).toBe(''));
    el(select).value = 'latest';
    await saveMachineForm();
    expect(toast).toHaveBeenCalledTimes(1);
  });

  it('keeps the row hidden while the machine is not connected', async () => {
    api.getFirmwareVersion.mockResolvedValue(version(null));
    open(2);
    await vi.waitFor(() => expect(api.getFirmwareVersion).toHaveBeenCalled());
    await Promise.resolve();
    expect(el(row).style.display).toBe('none');
  });

  it('drops a late answer for a machine the form no longer shows', async () => {
    let answer: (v: FirmwareVersion) => void = () => {};
    api.getFirmwareVersion.mockReturnValueOnce(new Promise(resolve => { answer = resolve; }));
    open(2);
    open(3, 'gaggiuino');
    answer(version('nightly'));
    await new Promise(resolve => setTimeout(resolve, 0));
    expect(el(row).style.display).toBe('none');
  });
});
