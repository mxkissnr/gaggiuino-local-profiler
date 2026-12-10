import { describe, it, expect } from 'vitest';
import { formatFacts } from '../public-src/views/analytics-facts.js';
import type { AnalyticsFact, Fact } from '../public-src/views/analytics-facts.js';
import { formatDate } from '../public-src/utils.js';

// analytics-facts is pure and DOM-free (only type-only imports), so the tests
// drive it directly. Go selects the facts (#2320); these cases pin the strings
// formatFacts() builds from one server fact, in the viewer's locale.

const at = (y: number, mo: number, d: number, h: number, mi: number): number =>
  Math.floor(new Date(y, mo - 1, d, h, mi, 0, 0).getTime() / 1000);

// The server drops every optional field to null, so the defaults mirror that.
function fact(partial: Partial<AnalyticsFact> & { id: string }): AnalyticsFact {
  return {
    icon: 'cups',
    textKey: `analytics_fact_${partial.id}`,
    night: false,
    gauge: null,
    at: null,
    until: null,
    score: null,
    values: {},
    rows: [],
    ...partial,
  };
}

const byId = (facts: Fact[], id: string): Fact | undefined => facts.find(f => f.id === id);

describe('formatFacts odd_hour (#2320)', () => {
  it('formats the shot time, score and usual hour span', () => {
    const ts = at(2024, 6, 17, 21, 21);
    const facts = formatFacts([
      fact({ id: 'odd_hour', icon: 'moon', textKey: 'analytics_fact_odd_hour', night: true, at: ts, score: 88, values: { p10: 480, p90: 510 } }),
    ], 'en-US');
    const odd = byId(facts, 'odd_hour');
    expect(odd?.big).toBe('21:21');
    expect(odd?.vars.score).toBe('88');
    expect(odd?.rows[2]).toEqual(['analytics_fact_row_usually', '08–09']);
  });

  it('renders the date and time in the viewer locale', () => {
    const ts = at(2024, 6, 17, 21, 21);
    const facts = formatFacts([fact({ id: 'odd_hour', at: ts, score: 88 })], 'de-DE');
    const expected = formatDate(ts * 1000, 'de-DE', 'long');
    const date = byId(facts, 'odd_hour')?.vars.date;
    expect(date).toBe(`${expected}, 21:21`);
    expect(date).toContain('Juni');
    expect(date).toContain('2024');
  });

  it('shows a dash for a missing score', () => {
    const facts = formatFacts([fact({ id: 'odd_hour', at: at(2024, 6, 17, 21, 21) })], 'en-US');
    expect(byId(facts, 'odd_hour')?.vars.score).toBe('–');
  });
});

describe('formatFacts night_round (#2320)', () => {
  it('writes the count and minutes into the big value and keeps one row per shot', () => {
    const start = at(2024, 3, 5, 23, 30);
    const facts = formatFacts([fact({
      id: 'night_round',
      night: true,
      at: start,
      until: start + 120 * 60,
      values: { n: 3, minutes: 120 },
      rows: [
        { at: start, weekday: null, shots: null, score: 80, avg: null },
        { at: start + 3600, weekday: null, shots: null, score: 81, avg: null },
        { at: start + 7200, weekday: null, shots: null, score: 82, avg: null },
      ],
    })], 'en-US');
    const night = byId(facts, 'night_round');
    expect(night?.big).toBe('3 in 120 min');
    expect(night?.rows).toEqual([
      ['23:30', '80'],
      ['00:30', '81'],
      ['01:30', '82'],
    ]);
  });

  it('puts the first and last shot times into the sentence variables', () => {
    const start = at(2024, 3, 5, 23, 30);
    const facts = formatFacts([fact({
      id: 'night_round',
      night: true,
      at: start,
      until: start + 3600,
      values: { n: 3, minutes: 60 },
    })], 'en-US');
    expect(byId(facts, 'night_round')?.vars.from).toBe('23:30');
    expect(byId(facts, 'night_round')?.vars.to).toBe('00:30');
  });
});

describe('formatFacts first_hundred (#2320)', () => {
  it('formats the shot time and a 100 score', () => {
    const facts = formatFacts([fact({ id: 'first_hundred', icon: 'clock', at: at(2024, 3, 6, 11, 11), score: 100 })], 'en-US');
    const first = byId(facts, 'first_hundred');
    expect(first?.big).toBe('11:11');
    expect(first?.vars.score).toBe(100);
    expect(first?.rows[1]).toEqual(['analytics_fact_row_score', '100']);
  });
});

describe('formatFacts hundred_run (#2320)', () => {
  it('formats the run length and its first and last dates', () => {
    const start = at(2024, 3, 6, 10, 0);
    const facts = formatFacts([fact({
      id: 'hundred_run',
      icon: 'bolt',
      at: start,
      until: start + 120,
      values: { n: 3 },
    })], 'en-US');
    const run = byId(facts, 'hundred_run');
    expect(run?.big).toBe('3 × 100');
    expect(run?.rows[0]).toEqual(['analytics_fact_row_run_length', '3']);
    expect(run?.rows[1]?.[1]).toBe(formatDate(start * 1000, 'en-US', 'long'));
  });
});

describe('formatFacts best_weekday (#2320)', () => {
  it('formats a weekday row as its shots and rounded average', () => {
    const facts = formatFacts([fact({
      id: 'best_weekday',
      icon: 'cal',
      values: { weekday: 1, avg: 95, shots: 10 },
      rows: [
        { at: null, weekday: 1, shots: 10, score: null, avg: 95 },
        { at: null, weekday: 2, shots: 5, score: null, avg: 80 },
      ],
    })], 'en-US');
    expect(byId(facts, 'best_weekday')?.rows).toEqual([
      ['analytics_fact_wd_1', '10 · Ø 95'],
      ['analytics_fact_wd_2', '5 · Ø 80'],
    ]);
  });
});

describe('formatFacts total_yield (#2320)', () => {
  it('formats litres and the average grams', () => {
    const facts = formatFacts([fact({
      id: 'total_yield',
      icon: 'jug',
      gauge: 12,
      values: { grams: 1200, shots: 3, toNext: 88, nextL: 20 },
    })], 'en-US');
    const ty = byId(facts, 'total_yield');
    expect(ty?.big).toBe('1.2 l');
    expect(ty?.gauge).toBeCloseTo(12, 5);
    expect(ty?.rows[0]).toEqual(['analytics_fact_row_total_grams', '1200 g · 3']);
    expect(ty?.rows[1]?.[1]).toBe('400.0 g');
  });

  it('uses the locale decimal separator and unit (de)', () => {
    const facts = formatFacts([fact({
      id: 'total_yield',
      gauge: 12,
      values: { grams: 1200, shots: 3, toNext: 88, nextL: 20 },
    })], 'de-DE');
    expect(byId(facts, 'total_yield')?.big).toBe('1,2 l');
  });
});

describe('formatFacts total_time (#2320)', () => {
  it('formats under two hours as one decimal of hours', () => {
    const facts = formatFacts([fact({
      id: 'total_time',
      icon: 'film',
      textKey: 'analytics_fact_total_time_movie',
      values: { seconds: 6000, shots: 6 },
    })], 'en-US');
    const tt = byId(facts, 'total_time');
    expect(tt?.big).toBe('1.7 h');
    expect(tt?.textKey).toBe('analytics_fact_total_time_movie');
    expect(tt?.rows[0]).toEqual(['analytics_fact_row_total_minutes', '100']);
    expect(tt?.rows[1]?.[1]).toBe('1000.0');
  });

  it('formats two hours or more as whole hours', () => {
    const facts = formatFacts([fact({ id: 'total_time', values: { seconds: 7200, shots: 4 } })], 'en-US');
    expect(byId(facts, 'total_time')?.big).toBe('2 h');
  });

  it('formats under an hour in minutes', () => {
    const facts = formatFacts([fact({ id: 'total_time', values: { seconds: 1800, shots: 2 } })], 'en-US');
    expect(byId(facts, 'total_time')?.big).toBe('30 min');
  });
});

describe('formatFacts longest_break (#2320)', () => {
  it('writes the gap with the language units (de, #2300)', () => {
    const ts = at(2024, 3, 4, 10, 0);
    const facts = formatFacts([fact({
      id: 'longest_break',
      at: ts,
      until: ts + 3 * 86400 + 5 * 3600,
      score: 70,
      values: { gap: 3 * 86400 + 5 * 3600 },
    })], 'de-DE');
    const lb = byId(facts, 'longest_break');
    expect(lb?.big).toBe('3 Tage');
    expect(lb?.rows[2]?.[1]).toBe('3 Tage 5 h');
  });
});

describe('formatFacts quick_refill (#2320)', () => {
  it('rounds the gap to whole seconds', () => {
    const ts = at(2024, 3, 6, 10, 0);
    const facts = formatFacts([fact({ id: 'quick_refill', icon: 'bolt', at: ts, values: { gap: 59.6 } })], 'en-US');
    const qr = byId(facts, 'quick_refill');
    expect(qr?.big).toBe('60 s');
    expect(qr?.rows[1]).toEqual(['analytics_fact_row_gap', '60 s']);
  });
});

describe('formatFacts longest_shot (#2320)', () => {
  it('rounds the brew time and keeps the score', () => {
    const facts = formatFacts([fact({
      id: 'longest_shot',
      icon: 'snail',
      at: at(2024, 3, 6, 10, 0),
      score: 100,
      values: { seconds: 70 },
    })], 'en-US');
    const ls = byId(facts, 'longest_shot');
    expect(ls?.big).toBe('70 s');
    expect(ls?.rows[1]).toEqual(['analytics_fact_row_brew_time', '70 s']);
    expect(ls?.rows[2]).toEqual(['analytics_fact_row_score', '100']);
  });
});

describe('formatFacts server values (#2320)', () => {
  it('leaves the night flag off a day fact', () => {
    const facts = formatFacts([fact({ id: 'odd_hour', textKey: 'analytics_fact_odd_hour_day', at: at(2024, 3, 6, 15, 30) })], 'en-US');
    expect(byId(facts, 'odd_hour')?.night).toBeUndefined();
  });

  it('returns nothing for an empty report', () => {
    expect(formatFacts([])).toEqual([]);
  });
});

// Go names each fact's kind and its sentence key (#2320); these cases pin how
// formatFacts() turns one server fact into the display fact the card draws.
describe('formatFacts reads the server fact (#2320)', () => {
  it('formats a longest break as days and hours in the viewer locale', () => {
    const ts = at(2024, 3, 4, 10, 0);
    const facts = formatFacts([fact({
      id: 'longest_break',
      icon: 'suitcase',
      textKey: 'analytics_fact_longest_break',
      at: ts,
      until: ts + 3 * 86400 + 2 * 3600,
      score: 88,
      values: { gap: 3 * 86400 + 2 * 3600 },
    })], 'en-US');
    const lb = byId(facts, 'longest_break');
    expect(lb?.big).toBe('3 days');
    expect(lb?.rows[2]?.[1]).toBe('3 days 2 h');
    expect(lb?.rows[2]?.[0]).toBe('analytics_fact_row_gap');
    expect(lb?.vars.score).toBe('88');
    expect(lb?.textKey).toBe('analytics_fact_longest_break');
  });

  it('formats the best weekday name from the server weekday number', () => {
    const en = formatFacts([fact({ id: 'best_weekday', values: { weekday: 1, avg: 95, shots: 10 } })], 'en-US');
    const de = formatFacts([fact({ id: 'best_weekday', values: { weekday: 1, avg: 95, shots: 10 } })], 'de-DE');
    expect(byId(en, 'best_weekday')?.big).toBe('Monday');
    expect(byId(de, 'best_weekday')?.big).toBe('Montag');
    expect(byId(en, 'best_weekday')?.vars.weekday).toBe('Monday');
  });

  it('copies text key night flag and gauge from the server fact', () => {
    const facts = formatFacts([
      fact({ id: 'night_round', textKey: 'analytics_fact_night_round', night: true, values: { n: 3, minutes: 60 } }),
      fact({ id: 'total_yield', textKey: 'analytics_fact_total_yield', gauge: 12, values: { grams: 1200, shots: 3 } }),
    ], 'en-US');
    expect(byId(facts, 'night_round')?.night).toBe(true);
    expect(byId(facts, 'night_round')?.textKey).toBe('analytics_fact_night_round');
    const ty = byId(facts, 'total_yield');
    expect(ty?.gauge).toBe(12);
    expect(ty?.textKey).toBe('analytics_fact_total_yield');
    expect(ty?.night).toBeUndefined();
  });

  it('skips an unknown fact id', () => {
    const unknown = fact({ id: 'nope' });
    expect(formatFacts([unknown])).toEqual([]);
    expect(formatFacts([unknown, fact({ id: 'longest_shot', at: at(2024, 3, 6, 10, 0), values: { seconds: 70 } })])).toHaveLength(1);
  });
});
