import { describe, it, expect, vi } from 'vitest';
import { installBootStubs } from './helpers/boot-stub-dom.js';

// #2432: a page load asked the server twice for the drink menu (the boot task
// and the shot-defaults card the settings task awaits) and twice for the
// firmware status (once inside the machines load, once in the later machine
// list render for the shot counts). This boots the real main.ts and counts
// both requests over the whole load.

describe('boot requests every shared resource once (#2432)', () => {
  it('a page load requests the drink menu and the firmware status once (#2432)', async () => {
    const { doc, requested } = installBootStubs({
      bodies: {
        'api/machines': [{ id: 1, name: 'G', type: 'gaggiuino', isDefault: true, host: 'g.local' }],
      },
    });
    const g = globalThis as unknown as Record<string, unknown>;
    const store = new Map<string, string>();
    g.localStorage = {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => { store.set(k, v); },
      removeItem: (k: string) => { store.delete(k); },
    };

    await import('../public-src/main.js');
    doc.dispatchEvent(new Event('DOMContentLoaded'));

    // The popups task runs after the shots and after the second machine list
    // render, so its achievements request marks the whole load as done.
    await vi.waitFor(() => expect(requested).toContain('api/achievements'), { timeout: 20000 });
    expect(requested.filter(p => p === 'api/menu')).toHaveLength(1);
    expect(requested.filter(p => p === 'api/machine/firmware/version')).toHaveLength(1);
  }, 30_000); // importing the whole main.ts module graph is slow under a parallel suite run
});
