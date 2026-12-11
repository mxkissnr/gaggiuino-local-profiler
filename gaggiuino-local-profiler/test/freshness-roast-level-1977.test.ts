import { describe, it, expect } from 'vitest';
import { ROAST_LEVELS, freshnessSourceLabelKey, normalizeRoastLevel, parseBestForUseDays } from '../public-src/utils.js';

// #1977: the roast-level helpers the browser keeps after #2388 moved the
// freshness rule (windows, override, bands) to Go (library freshness_test.go):
// level names, the served source's label key and the bean form's input check.
describe('roast levels', () => {
  it('offers exactly the five supported levels', () => {
    expect(ROAST_LEVELS).toEqual(['light', 'medium-light', 'medium', 'medium-dark', 'dark']);
  });
});

describe('freshnessSourceLabelKey', () => {
  it('names a custom window, a level window and nothing for the global set', () => {
    expect(freshnessSourceLabelKey({ source: 'custom', level: 'dark' })).toBe('freshness_source_custom');
    expect(freshnessSourceLabelKey({ source: 'level', level: 'medium-dark' })).toBe('roast_level_medium_dark');
    expect(freshnessSourceLabelKey({ source: 'global', level: null })).toBeNull();
  });
});

describe('normalizeRoastLevel', () => {
  it('accepts only known levels', () => {
    expect(normalizeRoastLevel('medium-dark')).toBe('medium-dark');
    expect(normalizeRoastLevel('Medium')).toBeNull();
    expect(normalizeRoastLevel('')).toBeNull();
    expect(normalizeRoastLevel(null)).toBeNull();
  });
});

describe('parseBestForUseDays', () => {
  it('treats two empty fields as "no override"', () => {
    expect(parseBestForUseDays('', '')).toEqual({ ok: true, from: null, until: null });
    expect(parseBestForUseDays('  ', ' ')).toEqual({ ok: true, from: null, until: null });
  });

  it('accepts a whole-day ascending pair', () => {
    expect(parseBestForUseDays('5', '10')).toEqual({ ok: true, from: 5, until: 10 });
  });

  it('rejects partial, fractional, zero, out-of-range and inverted pairs', () => {
    for (const [from, until] of [['5', ''], ['', '10'], ['5.5', '10'], ['0', '10'], ['5', '366'], ['10', '5'], ['5', '5'], ['x', '10']]) {
      expect(parseBestForUseDays(from as string, until as string).ok, `${from}-${until}`).toBe(false);
    }
  });
});
