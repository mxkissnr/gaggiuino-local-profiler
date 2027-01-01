import { describe, it, expect, vi, beforeEach } from 'vitest';

// A failed action must say so instead of leaving the user guessing.

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };

const toast = vi.hoisted(() => vi.fn());
vi.mock('../public-src/components/toast.js', () => ({ showToast: toast }));
vi.mock('../public-src/components/confirm-dialog.js', () => ({ confirmDialog: () => Promise.resolve(true) }));

const els: Record<string, unknown> = {};
g.document = {
  getElementById: (id: string) => (els[id] ??= {
    style: {}, classList: { toggle() {}, add() {}, remove() {} }, setAttribute() {}, removeAttribute() {}, addEventListener() {}, innerHTML: '', textContent: '',
  }),
  querySelectorAll: () => [],
};
g.window = Object.assign(globalThis, { showToast: toast });

const { S } = await import('../public-src/state/index.js');
S.currentLang = 'en';
const status = await import('../public-src/components/status.js');
const { setDefaultMachine } = await import('../public-src/components/machines-settings.js');
const { loadDemoData, endDemo } = await import('../public-src/components/onboarding.js');

const actions: Record<string, () => Promise<void>> = {
  'switching the machine': status.toggleMachinePower,
  'sync': status.triggerSync,
  'default machine': () => setDefaultMachine(2),
  'loading the demo': loadDemoData,
  'ending the demo': endDemo,
};

beforeEach(() => { toast.mockClear(); });

describe.each(Object.entries(actions))('%s', (_name, run) => {
  it('reports a refused request', async () => {
    g.fetch = () => Promise.resolve({ ok: false, status: 502, json: () => Promise.resolve({}), text: () => Promise.resolve('') });
    await run();
    expect(toast).toHaveBeenCalledWith('Error: 502');
  });

  it('reports a lost connection', async () => {
    g.fetch = () => Promise.reject(new Error('offline'));
    await run();
    expect(toast).toHaveBeenCalledWith('Error: offline');
  });
});
