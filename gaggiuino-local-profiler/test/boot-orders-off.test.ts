import { describe, it, expect, vi } from 'vitest';
import { installBootStubs } from './helpers/boot-stub-dom.js';

// #2302: with the orders feature off, Go answers every /api/orders* route with
// 404 (a console error on each load). The notification card waits for the
// status poll and then does not ask for the orders settings.
describe('data boot with the orders feature off (#2302)', () => {
  it('never requests the orders settings', async () => {
    const { doc, requested } = installBootStubs({ bodies: { 'api/status': { ordersFeature: false } } });
    const g = globalThis as unknown as Record<string, unknown>;
    const store = new Map<string, string>();
    g.localStorage = {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => { store.set(k, v); },
      removeItem: (k: string) => { store.delete(k); },
    };
    const { S } = await import('../public-src/state/index.js');

    await import('../public-src/main.js');
    doc.dispatchEvent(new Event('DOMContentLoaded'));

    await vi.waitFor(() => expect(requested).toContain('api/version'), { timeout: 20000 });
    expect(S.ordersFeature).toBe(false);
    await new Promise(resolve => setTimeout(resolve, 50));
    expect(requested).not.toContain('api/orders/settings');
  }, 30_000); // importing the whole main.ts module graph is slow under a parallel suite run
});
