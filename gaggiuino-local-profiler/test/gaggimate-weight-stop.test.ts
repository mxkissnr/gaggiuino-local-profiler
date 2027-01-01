import { describe, it, expect, vi } from 'vitest';

// Editing the weight stop of a standard phase must keep its other stops.

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };

type Handler = (e: unknown) => void;
let onChange: Handler = () => {};
const els: Record<string, unknown> = {};
g.document = {
  getElementById: (id: string) => (id === 'gmProfileChart' ? undefined : (els[id] ??= {
    innerHTML: '', style: {}, textContent: '',
    addEventListener(type: string, fn: Handler) { if (id === 'gmEditorBody' && type === 'change') onChange = fn; },
  })),
  querySelectorAll: () => [],
};

const apiModule = await import('../public-src/api/transport.js');
const fetchSpy = vi.spyOn(apiModule, 'apiFetch');
const { openGaggiMateProfileEditor, _currentGmProfile } = await import('../public-src/views/gaggimate-profile-editor.js');

const PRESSURE = { type: 'pressure', operator: 'gte', value: 4 };

async function edit(targets: unknown[], value: string): Promise<unknown> {
  fetchSpy.mockResolvedValueOnce({ ok: true, json: () => Promise.resolve({
    id: 'gm', label: 'Turbo', temperature: 93, type: 'standard',
    phases: [{ name: 'Brew', phase: 'brew', valve: 1, pump: 100, duration: 24, targets }],
  }) } as unknown as Response);
  await openGaggiMateProfileEditor('gm');
  onChange({ target: { value, dataset: { action: 'gm-std-vol-target', idx: '0' } } });
  return _currentGmProfile()?.phases?.[0]?.targets;
}

describe('GaggiMate standard phase: weight stop', () => {
  it('changes only the weight', async () => {
    expect(await edit([PRESSURE, { type: 'volumetric', operator: 'gte', value: 36 }], '40'))
      .toEqual([PRESSURE, { type: 'volumetric', operator: 'gte', value: 40 }]);
  });

  it('adds a weight next to the other stops, and 0 removes only the weight', async () => {
    expect(await edit([PRESSURE], '30')).toEqual([PRESSURE, { type: 'volumetric', operator: 'gte', value: 30 }]);
    expect(await edit([{ type: 'volumetric', operator: 'gte', value: 36 }, PRESSURE], '0')).toEqual([PRESSURE]);
  });
});
