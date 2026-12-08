import { describe, it, expect } from 'vitest';
import { filterAnalyticsShots, type SummaryShot } from '../public-src/views/analytics-summary.js';

// Local wall-clock timestamp, so the local-date bucketing under test matches
// what the builders see at runtime.
function ts(y: number, month: number, d: number, h = 12, mi = 0): number {
  return Math.floor(new Date(y, month, d, h, mi, 0, 0).getTime() / 1000);
}

describe('filterAnalyticsShots', () => {
  const now = ts(2024, 2, 20, 12) * 1000;
  const nameOf = (s: SummaryShot): string => s.profileName ?? '';

  it('keeps only shots in the period (0 = all) and drops future shots', () => {
    const shots: SummaryShot[] = [
      { id: 1, timestamp: ts(2024, 2, 1) },   // outside 7 days, inside 30
      { id: 2, timestamp: ts(2024, 2, 15) },  // inside 7 days
      { id: 3, timestamp: ts(2024, 0, 1) },   // outside 30 days
      { id: 4, timestamp: ts(2024, 2, 21) },  // future-dated
    ];
    const ids = (days: 0 | 7 | 30 | 90) =>
      filterAnalyticsShots(shots, { days, query: '' }, now, nameOf).map(s => s.id);
    expect(ids(30)).toEqual([1, 2]);
    expect(ids(7)).toEqual([2]);
    expect(ids(0)).toEqual([1, 2, 3]);
  });

  it('keeps a shot exactly on the period boundary', () => {
    const boundary = Math.floor((now - 7 * 86400000) / 1000);
    const shots: SummaryShot[] = [
      { id: 1, timestamp: boundary },
      { id: 2, timestamp: boundary - 1 },
    ];
    expect(filterAnalyticsShots(shots, { days: 7, query: '' }, now, nameOf).map(s => s.id)).toEqual([1]);
  });

  it('keeps a shot without annotation or profile name, but the search never matches it', () => {
    const shots: SummaryShot[] = [
      { id: 1, timestamp: ts(2024, 2, 15) },
      { id: 2, timestamp: ts(2024, 2, 15), annotation: null, profileName: null },
    ];
    expect(filterAnalyticsShots(shots, { days: 30, query: '' }, now, nameOf).map(s => s.id)).toEqual([1, 2]);
    expect(filterAnalyticsShots(shots, { days: 30, query: 'bean' }, now, nameOf)).toEqual([]);
  });

  it('matches the query against bean name or profile name, case-insensitively', () => {
    const shots: SummaryShot[] = [
      { id: 1, timestamp: ts(2024, 2, 15), annotation: { coffee: 'Ethiopia Guji' }, profileName: 'Turbo' },
      { id: 2, timestamp: ts(2024, 2, 15), annotation: { coffee: 'Brazil' }, profileName: 'Londinium' },
    ];
    const ids = (query: string) =>
      filterAnalyticsShots(shots, { days: 30, query }, now, nameOf).map(s => s.id);
    expect(ids('guji')).toEqual([1]);
    expect(ids('Guji')).toEqual([1]);
    expect(ids('BRAZIL')).toEqual([2]);
    expect(ids('ethiopia')).toEqual([1]);
    expect(ids('londin')).toEqual([2]);
    expect(ids('LONDINIUM')).toEqual([2]);
    expect(ids('  ')).toEqual([1, 2]);
    expect(ids('nomatch')).toEqual([]);
  });

  it('reads the profile name through the projection the caller passes', () => {
    const shots: SummaryShot[] = [
      { id: 1, timestamp: ts(2024, 2, 15), profile: { name: 'Turbo' } },
      { id: 2, timestamp: ts(2024, 2, 15), profile: { name: 'Londinium' } },
    ];
    const byProfile = (s: SummaryShot): string => s.profile?.name ?? '';
    expect(filterAnalyticsShots(shots, { days: 30, query: 'turbo' }, now, byProfile).map(s => s.id)).toEqual([1]);
  });
});
