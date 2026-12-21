import { describe, it, expect, beforeEach, vi } from 'vitest';

// Only English is bundled; the other languages are chunks loaded on demand.
// test/setup.ts registers them all, so each test drops the ones it loads.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
g.window = globalThis;
g.document = {
  documentElement: { lang: '' },
  getElementById: () => null,
  querySelectorAll: () => [],
};

const { TRANSLATIONS, LOCALE_MAP, loadLanguage } = await import('../public-src/constants.js');
const { S } = await import('../public-src/state/index.js');
const { setLang, t } = await import('../public-src/i18n.js');

beforeEach(() => {
  for (const lang of Object.keys(TRANSLATIONS)) if (lang !== 'en') delete TRANSLATIONS[lang];
  S.currentLang = 'en';
});

describe('on-demand languages', () => {
  it('loads every language the app offers', async () => {
    for (const lang of Object.keys(LOCALE_MAP)) expect(await loadLanguage(lang), lang).toBe(true);
    expect(Object.keys(TRANSLATIONS).sort()).toEqual(Object.keys(LOCALE_MAP).sort());
  });

  it('refuses unknown languages, inherited property names included', async () => {
    expect(await loadLanguage('xx')).toBe(false);
    expect(await loadLanguage('constructor')).toBe(false);
  });

  it('switches once the language is there and then runs the callback', async () => {
    const applied = vi.fn();
    setLang('de', applied);
    expect(S.currentLang).toBe('en');
    await vi.waitFor(() => expect(applied).toHaveBeenCalledTimes(1));
    expect(S.currentLang).toBe('de');
    expect(t('no_sync')).toBe('kein Sync');
  });

  it('keeps the last pick when an earlier one finishes later', async () => {
    const french = vi.fn();
    setLang('fr', french);
    setLang('en');
    await loadLanguage('fr');
    await new Promise(resolve => setTimeout(resolve, 0));
    expect(S.currentLang).toBe('en');
    expect(french).not.toHaveBeenCalled();
  });
});
