import { describe, it, expect, beforeEach, vi } from 'vitest';

// library.ts's import chain touches state/index.ts/i18n.ts, which read
// localStorage/navigator at module load time — stub the minimum browser
// globals so the module graph can be imported under vitest's node
// environment (same pattern as test/library-roastdate-esc.test.ts).
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };

const { S } = await import('../public-src/state/index.js');
interface LibraryModule {
  renderBeanCard: (b: unknown, beans: unknown[]) => string;
}
const { renderBeanCard } = (await import('../public-src/views/library.js')) as unknown as LibraryModule;
// Roast dates below are built with todayIsoDate() (local YYYY-MM-DD, not
// Date#toISOString()'s UTC date): roastAgeDays() reparses the stored date in
// local time, so a UTC date string rolls a day early/late outside UTC.
const { todayIsoDate } = await import('../public-src/utils.js');

interface FakeDocument {
  beanListUI: { innerHTML: string };
  document: {
    getElementById: (id: string) => { innerHTML: string } | undefined;
    querySelectorAll: () => never[];
  };
}

function fakeDocument(): FakeDocument {
  const beanListUI = { innerHTML: '' };
  const elements: Record<string, { innerHTML: string }> = { beanListUI };
  return {
    beanListUI,
    document: {
      getElementById: (id: string) => elements[id],
      querySelectorAll: () => [],
    },
  };
}

const DAY = 86400000;
// #1600: pin the clock at local noon well away from any DST switch. The
// dates below are whole 24 h offsets from "now" but are compared against
// local calendar midnights, so a 23/25 h DST day would shift a computed age
// by one and flake the assertion on a few days of the year.
const NOW = new Date(2026, 5, 15, 12, 0, 0);
const NOW_MS = NOW.getTime();

// #2388: the library serves each current-bag portion's ageDays and freshness
// band; the fixtures carry the values the server computes for these dates.
// #856: a frozen portion's own paused age (frozenPortionAgeDays) was only
// ever surfaced as a tooltip — nothing on screen distinguished it from a
// portion that kept aging at the bag's normal rate. Now it also renders as
// a visible badge, reusing the bag-level freshness badge variants.
describe('renderBeanList (#856 frozen-portion age badge)', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(NOW);
    S.shots = [];
  });

  it('renders a fresh-badge with the paused age for a still-frozen portion', () => {
    const { beanListUI, document } = fakeDocument();
    g.document = document;

    const now = NOW_MS;
    S.coffeeLibrary = {
      beans: [{
        id: 1,
        name: 'Test Bean',
        // consumedG/remainingG/current are backend-computed (SimulateBagQueue)
        // and attached to every bag on load — this bag must be "current" for
        // activeBag (frozenPortions' source) to resolve to it at all.
        bags: [{
          id: 1,
          roastDate: todayIsoDate(now - 10 * DAY),
          stock_g: 250,
          consumedG: 100,
          remainingG: 150,
          current: true,
          frozenPortions: [
            { id: 1, frozenAt: now - 5 * DAY, portionCount: 4, remainingCount: 4, portionWeight_g: 18, ageDays: 5, freshness: 'almost' },
          ],
        }],
      }],
      grinders: [],
    };

    beanListUI.innerHTML = renderBeanCard(S.coffeeLibrary.beans[0], S.coffeeLibrary.beans);

    const html = beanListUI.innerHTML;
    expect(html).toContain('class="badge badge--info lib-frozen"');
    // the portion's own paused age (5d, held flat since freezing) rendered
    // as its own freshness badge, distinct from the bag-level badge
    expect(html).toMatch(/<span class="badge[^"]*" title="[^"]*">5d<\/span>/);
  });

  it('renders the age badge for an already-thawed portion too', () => {
    const { beanListUI, document } = fakeDocument();
    g.document = document;

    const now = NOW_MS;
    S.coffeeLibrary = {
      beans: [{
        id: 2,
        name: 'Test Bean',
        bags: [{
          id: 1,
          roastDate: todayIsoDate(now - 20 * DAY),
          stock_g: 250,
          consumedG: 100,
          remainingG: 150,
          current: true,
          frozenPortions: [
            { id: 2, frozenAt: now - 15 * DAY, thawedAt: now - 2 * DAY, portionCount: 2, remainingCount: 0, portionWeight_g: 18, ageDays: 7, freshness: 'peak' },
          ],
        }],
      }],
      grinders: [],
    };

    beanListUI.innerHTML = renderBeanCard(S.coffeeLibrary.beans[0], S.coffeeLibrary.beans);

    const html = beanListUI.innerHTML;
    expect(html).toContain('class="badge lib-frozen"');
    // age at freeze (5d) + 2 days since thaw = 7d
    expect(html).toMatch(/<span class="badge[^"]*" title="[^"]*">7d<\/span>/);
  });

  it('shows the served portion age, not one computed from the dates', () => {
    const { beanListUI, document } = fakeDocument();
    g.document = document;

    const now = NOW_MS;
    S.coffeeLibrary = {
      beans: [{
        id: 3,
        name: 'Test Bean',
        bags: [{
          id: 1,
          roastDate: todayIsoDate(now - 10 * DAY),
          stock_g: 250,
          consumedG: 100,
          remainingG: 150,
          current: true,
          frozenPortions: [
            { id: 3, frozenAt: now - 5 * DAY, portionCount: 4, remainingCount: 4, portionWeight_g: 18, ageDays: 9, freshness: 'peak' },
            { id: 4, frozenAt: now - 5 * DAY, portionCount: 1, remainingCount: 1, portionWeight_g: 18 },
          ],
        }],
      }],
      grinders: [],
    };

    beanListUI.innerHTML = renderBeanCard(S.coffeeLibrary.beans[0], S.coffeeLibrary.beans);

    const html = beanListUI.innerHTML;
    expect(html).toMatch(/<span class="badge badge--ok" title="[^"]*">9d<\/span>/);
    expect(html).not.toMatch(/>5d<\/span>/);
  });

  // #2607: a portion keeps its bag's date and stays reachable once the next bag is current.
  it('shows the portions left in another bag, with a bag selection', () => {
    const portion = (id: number, remainingCount: number) =>
      ({ id, frozenAt: NOW_MS - 5 * DAY, portionCount: 2, remainingCount, portionWeight_g: 18 });
    const old = { id: 1, roastDate: '2026-01-10', stock_g: 250, remainingG: 36, frozenPortions: [portion(71, 2), portion(72, 0)] };
    const next = { id: 2, roastDate: '2026-05-20', stock_g: 250, remainingG: 200, current: true };
    const card = (bags: unknown[]) => { const bean = { id: 9, name: 'Test Bean', bags }; return String(renderBeanCard(bean, [bean])); };

    const both = card([old, next]);
    expect(both).toContain('data-portion-id="71"');
    expect(both).not.toContain('data-portion-id="72"');
    const options = (id: string) => new RegExp(`id="${id}">(.*?)</select>`).exec(both)?.[1] ?? '';
    expect(options('editFrozenBag71')).toContain('<option value="1" selected>');
    expect(options('freezeBag9')).toContain('<option value="2" selected>');

    expect(card([{ ...old, current: true }])).not.toContain('<select');
  });

  it('splits the stock bar into loose and frozen over the total (#2610, #2698)', () => {
    const bean = { id: 1, name: 'Test Bean', remainingG: 213, consumedG: 37, bags: [{ id: 1, stock_g: 250, consumedG: 37, remainingG: 213, current: true }] };
    S.currentLang = 'de';
    try {
      const card = renderBeanCard({ ...bean, frozenG: 203.5, looseG: 9.5, loosePct: 3.8, frozenPct: 81.4, fullBags: 0 }, []);
      expect(String(card)).toContain('aria-label="9.5 g lose · 203.5 g eingefroren"');
      expect(String(card)).toContain('width:3.8%');
      expect(String(card)).toContain('width:81.4%');
      expect(String(card)).toContain('>85%<');
      expect(String(renderBeanCard(bean, []))).not.toContain('eingefroren');
    } finally {
      S.currentLang = 'en';
    }
  });
});
