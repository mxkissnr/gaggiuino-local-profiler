import { describe, it, expect } from 'vitest';

// #2449: the bean sheet's meta line and import line print their dates in the
// UI language, never as raw ISO. Same module stubbing as
// library-roastdate-esc.test.ts.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };
const { S } = await import('../public-src/state/index.js');
interface LibraryModule {
  renderBeanCard: (b: unknown, beans: unknown[]) => string;
}
const { renderBeanCard } = (await import('../public-src/views/library.js')) as unknown as LibraryModule;

function render(lang: string): string {
  g.document = { getElementById: () => undefined, querySelectorAll: () => [] };
  S.currentLang = lang;
  S.shots = [];
  const bean = {
    id: 1, name: 'Test Bean', roaster: 'Roastery', roastDate: '2026-09-17',
    source: 'Shop', importedAt: '2026-07-07', bags: [],
  };
  S.coffeeLibrary = { beans: [bean], grinders: [] };
  return String(renderBeanCard(bean, [bean]));
}

describe('bean sheet dates (#2449)', () => {
  it('shows the roast and import dates in German', () => {
    const out = render('de');
    expect(out).toContain('Roastery · 17.09.2026');
    expect(out).toContain('07.07.2026');
    expect(out).not.toMatch(/2026-0[79]-/);
  });

  it('shows the roast and import dates in English', () => {
    const out = render('en');
    expect(out).toContain('09/17/2026');
    expect(out).toContain('07/07/2026');
    expect(out).not.toMatch(/2026-0[79]-/);
  });
});
