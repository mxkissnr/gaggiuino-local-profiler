// #1962: formatDate() is the one display date format (docs/DESIGN.md "Dates").
import { describe, it, expect } from 'vitest';
import { formatDate, formatDayLabel, formatTimeLabel } from '../public-src/utils';

const MS = new Date(2026, 2, 7, 14, 5).getTime();

describe('formatDate', () => {
  it('formats the short form for de-DE and en-US', () => {
    expect(formatDate(MS, 'de-DE')).toBe('07.03.2026');
    expect(formatDate(MS, 'en-US')).toBe('03/07/2026');
  });

  it('formats the long form for de-DE and en-US', () => {
    expect(formatDate(MS, 'de-DE', 'long')).toBe('7. März 2026');
    expect(formatDate(MS, 'en-US', 'long')).toBe('March 7, 2026');
  });

  it('accepts a Date and a number alike', () => {
    expect(formatDate(new Date(MS), 'de-DE', 'long')).toBe(formatDate(MS, 'de-DE', 'long'));
  });

  it('appends the time with withTime', () => {
    expect(formatDate(MS, 'de-DE', 'long', true)).toMatch(/^7\. März 2026 \d{2}:\d{2}$/);
  });

  it('keeps formatDayLabel on the short form', () => {
    expect(formatDayLabel(MS, 'de-DE')).toBe(formatDate(MS, 'de-DE'));
  });
});

// #2467: the shot duration tile and the server's grind verdict ("27 s") use
// the same rounding, so a 26.7 s shot reads 00:27 in both places.
describe('formatTimeLabel', () => {
  it('rounds a fractional duration to the whole second like the verdict', () => {
    expect(formatTimeLabel(26.7)).toBe('00:27');
    expect(formatTimeLabel(26.4)).toBe('00:26');
    expect(formatTimeLabel(26.5)).toBe('00:27');
  });

  it('carries a rounded-up second into the minute', () => {
    // 59.6 s rounds to 60 s: the seconds field must never read 00:60.
    expect(formatTimeLabel(59.6)).toBe('01:00');
    expect(formatTimeLabel(125.2)).toBe('02:05');
    expect(formatTimeLabel(119.9)).toBe('02:00');
  });

  it('shows 00:00 for a missing duration', () => {
    expect(formatTimeLabel(null)).toBe('00:00');
    expect(formatTimeLabel(undefined)).toBe('00:00');
    expect(formatTimeLabel(Number.NaN)).toBe('00:00');
    expect(formatTimeLabel(0)).toBe('00:00');
  });
});
