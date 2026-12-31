import { afterEach, describe, expect, it } from 'vitest';
import { fmt, formatDecimal, formatShownDelta, localDecimal, setDecimalLocale } from '../public-src/utils.js';

// #2675: displayed numbers use the decimal sign of the app language.
describe('displayed decimals', () => {
  afterEach(() => { setDecimalLocale('en-US'); });

  it('follow the language that was set', () => {
    setDecimalLocale('de-DE');
    expect(formatDecimal(18.46, 1)).toBe('18,5');
    expect(fmt(7.9, ' bar')).toBe('7,9 bar');
    expect(formatShownDelta(8.5, 8.1, 1, ' bar')).toBe('+0,4 bar');
    expect(localDecimal(18)).toBe('18');

    setDecimalLocale('en-US');
    expect(fmt(7.9, ' bar')).toBe('7.9 bar');
  });
});
