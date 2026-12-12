import { describe, it, expect, vi } from 'vitest';
import { installBootStubs, stub } from './helpers/boot-stub-dom.js';

// #2410: GET /api/token answers 429 (its one retry included), so every
// token-gated request of the boot answers 401. Booting on the Settings route
// must not read those failures as an empty install: no setup wizard, no
// machine-unreachable banner, no "No machine set up yet" with 0 machines, and
// the app-wide notice offers the page reload.
describe('data boot with a rate-limited token (#2410)', () => {
  it('boots a settings route without onboarding and shows the reload notice', async () => {
    const { doc, element, requested } = installBootStubs({
      missingIds: ['glpApiPortClosedBanner', 'glpOnboardingBanner'],
      bodies: { 'api/status': { machineReachable: false, machineHostname: 'gaggiuino.local' } },
    });
    const g = globalThis as unknown as Record<string, unknown>;
    (g.location as { hash: string }).hash = '#/settings';
    g.history = { state: null, replaceState: () => {}, pushState: () => {} };
    const store = new Map<string, string>();
    g.localStorage = {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => { store.set(k, v); },
      removeItem: (k: string) => { store.delete(k); },
    };
    const stubFetch = g.fetch as (url: string) => Promise<unknown>;
    g.fetch = vi.fn((url: string) => {
      const path = String(url).split('?')[0] ?? '';
      if (path === 'api/status' || path === 'api/version') return stubFetch(url);
      requested.push(path);
      const status = path === 'api/token' ? 429 : 401;
      return Promise.resolve({
        ok: false, status, headers: new Headers(),
        json: () => Promise.resolve({ error: 'denied' }), text: () => Promise.resolve('denied'),
      });
    });
    const created: Record<string, unknown>[] = [];
    (doc as unknown as Record<string, unknown>).createElement = () => {
      const el = stub() as Record<string, unknown>;
      created.push(el);
      return el;
    };
    const { S } = await import('../public-src/state/index.js');
    const { t } = await import('../public-src/i18n.js');

    await import('../public-src/main.js');
    doc.dispatchEvent(new Event('DOMContentLoaded'));

    await vi.waitFor(() => expect(requested).toContain('api/version'), { timeout: 20000 });
    await new Promise(resolve => setTimeout(resolve, 50));

    expect(requested.filter(p => p === 'api/token')).toHaveLength(2);
    expect(S.currentMode).toBe('settings');
    expect(S.setupWizardOpen).toBe(false);
    const ids = created.map(el => el.id);
    expect(ids).not.toContain('glpOnboardingBanner');
    expect(ids).toContain('glpApiPortClosedBanner');
    const actions = created.map(el => (el.dataset as Record<string, unknown>).action);
    expect(actions).toContain('reload-page');
    expect(actions).not.toContain('goto-settings');
    const title = element('settingsVerdictTitle') as unknown as { textContent: unknown };
    expect(title.textContent).toBe(t('token_rate_limited_title'));
    expect((element('settingsMachineCount') as unknown as { textContent: unknown }).textContent).not.toBe('0');
  }, 40_000); // a 5 s token retry plus importing the whole main.ts module graph
});
