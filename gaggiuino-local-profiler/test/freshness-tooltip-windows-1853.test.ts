import { describe, it, expect, beforeEach } from 'vitest';

// #1853 part 2: the freshness badge tooltip hard-coded "7-21". It names the
// bean's peak window, so the badge can no longer disagree with the Settings ->
// "Bean freshness" card. #2388: the library serves the age, the band and the
// resolved windows (Go library freshness rule, tested in freshness_test.go);
// the badge only renders them.

type LibraryModule = typeof import('../public-src/views/library/bean-card.js');
type BeanRow = Parameters<LibraryModule['beanFreshBadge']>[0];
type Freshness = NonNullable<BeanRow['freshness']>;

// bean-card pulls in state/index.ts and i18n.ts, which read localStorage and
// navigator at module load - stub those two only, same approach as
// bean-mix-learning.test.ts. `document` is deliberately left undefined so the
// module-level pointerdown listener in bags.ts guards itself out.
function stub(name: string, value: unknown): void {
  Object.defineProperty(globalThis, name, { value, configurable: true, writable: true });
}
stub('localStorage', { getItem: () => null, setItem: () => {}, removeItem: () => {} });
stub('navigator', { language: 'en' });
stub('window', { calcShotScore: () => null, getShotData: () => ({}) });

const { S } = await import('../public-src/state/index.js');
const { t } = await import('../public-src/i18n.js');
const { beanFreshBadge } = await import('../public-src/views/library/bean-card.js');

const DEFAULT_WINDOWS = { degasUntil: 4, peakFrom: 7, peakUntil: 21, fadingUntil: 35 };
const CUSTOM_WINDOWS = { degasUntil: 2, peakFrom: 10, peakUntil: 25, fadingUntil: 40 };

function served(over: Partial<Freshness> = {}): Freshness {
  return { ageDays: 12, state: 'peak', windows: DEFAULT_WINDOWS, source: 'global', level: null, ...over };
}

function bean(freshness: Freshness | undefined, extra: Partial<BeanRow> = {}): BeanRow {
  return {
    id: 1,
    name: 'Test Bean',
    stock_g: 250,
    remainingG: 240,
    bags: [{ id: 7, roastDate: '2026-01-01', stock_g: 250, consumedG: 10, remainingG: 240, current: true }],
    ...(freshness ? { freshness } : {}),
    ...extra,
  };
}

function badgeTitle(b: BeanRow = bean(served())): string {
  const match = /title="([^"]*)"/.exec(beanFreshBadge(b));
  expect(match, 'no title attribute rendered').not.toBeNull();
  return match?.[1] ?? '';
}

function badgeClass(b: BeanRow): string {
  const match = /class="(badge[^"]*)"/.exec(beanFreshBadge(b));
  return match?.[1] ?? '';
}

beforeEach(() => {
  S.currentLang = 'en';
});

describe('freshness tooltip follows the served windows (#1853)', () => {
  it('names the served peak window', () => {
    expect(badgeTitle()).toContain('7–21');
    const title = badgeTitle(bean(served({ windows: CUSTOM_WINDOWS })));
    expect(title).toContain('10–25');
    expect(title).not.toContain('7–21');
  });

  it("keeps every language's own wording around the two bounds", () => {
    const expected: Record<string, string> = {
      de: 'Optimum: 10–25 Tage',
      en: 'optimal: 10–25 days',
      es: 'óptimo: 10–25 días',
      fr: 'optimal: 10–25 jours',
      it: 'ottimale: 10–25 giorni',
      nl: 'optimum: 10–25 dagen',
    };
    for (const [lang, phrase] of Object.entries(expected)) {
      S.currentLang = lang;
      expect(badgeTitle(bean(served({ windows: CUSTOM_WINDOWS }))), lang).toContain(phrase);
    }
  });

  it('never leaves an uninterpolated bound in the tooltip', () => {
    for (const lang of ['de', 'en', 'es', 'fr', 'it', 'nl']) {
      S.currentLang = lang;
      expect(badgeTitle(), lang).not.toContain('undefined');
    }
  });
});

describe('freshness badge renders the served band and source (#1977, #2388)', () => {
  it('names the roast level of a level window', () => {
    const title = badgeTitle(bean(served({ state: 'degassing', source: 'level', level: 'light', windows: { degasUntil: 14, peakFrom: 21, peakUntil: 45, fadingUntil: 70 } })));
    expect(title).toContain('21–45');
    expect(title).toContain('Light');
  });

  it('names a custom window', () => {
    const title = badgeTitle(bean(served({ source: 'custom', level: 'light', windows: { degasUntil: 7, peakFrom: 8, peakUntil: 10, fadingUntil: 70 } })));
    expect(title).toContain('8–10');
    expect(title).toContain('custom window');
  });

  it('colours the badge by the served band', () => {
    expect(badgeClass(bean(served({ state: 'degassing' })))).toBe('badge');
    expect(badgeClass(bean(served({ state: 'almost' })))).toBe('badge badge--warn');
    expect(badgeClass(bean(served({ state: 'peak' })))).toBe('badge badge--ok');
    expect(badgeClass(bean(served({ state: 'fading' })))).toBe('badge badge--warn');
    expect(badgeClass(bean(served({ state: 'old' })))).toBe('badge badge--err');
  });

  it('shows the served age, and no badge without a served freshness or with the stock used up', () => {
    expect(String(beanFreshBadge(bean(served({ ageDays: 12 }))))).toContain(`>${t('freshness_badge', 12)}</span>`);
    expect(String(beanFreshBadge(bean(undefined)))).toBe('');
    expect(String(beanFreshBadge(bean(served(), { remainingG: 0 })))).toBe('');
  });
});
