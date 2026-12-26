// A machine whose shots are all older than the newest page must not keep the
// "no shots" page once the background walk has loaded them.
import { it, expect, vi } from 'vitest';
import { FakeOption } from './helpers/fake-option-dom.js';
import { stub } from './helpers/boot-stub-dom.js';

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };
g.window ??= {};
g.Option = FakeOption;
const els: Record<string, { style: { display: string } }> = {
  'empty-state': { style: { display: 'flex' } },
  'chart-area': { style: { display: 'none' } },
};
g.document = stub({ getElementById: (id: string) => els[id] ?? stub(), querySelectorAll: () => [] });

vi.mock('../public-src/components/sidebar.js', () => ({ renderSidebar: vi.fn(), revealShotMonth: vi.fn(), updateSidebarHighlighting: vi.fn() }));

const { S } = await import('../public-src/state/index.js');
const transport = await import('../public-src/api/transport.js');
const { loadAllShotMeta } = await import('../public-src/views/shots/index.js');

it('opens the newest shot once a later page brings shots of the active machine', async () => {
  S.activeMachineId = 2;
  S.allShots = [{ id: 500, machineId: 1, timestamp: 500 }];
  S.shots = [];
  S.primaryShotId = null;
  const page = { shots: [{ id: 20000003, machineId: 2, timestamp: 3 }, { id: 20000002, machineId: 2, timestamp: 2 }], nextCursor: null, hasMore: false };
  vi.spyOn(transport, 'apiFetch').mockResolvedValue({ ok: true, json: () => Promise.resolve(page) } as unknown as Response);

  await loadAllShotMeta(0, 'c0');

  expect(els['empty-state']?.style.display).toBe('none');
  expect(els['chart-area']?.style.display).toBe('flex');
  expect(S.primaryShotId).toBe(20000003);
});
