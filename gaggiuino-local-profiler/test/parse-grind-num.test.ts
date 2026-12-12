// #1625: a grind setting of 0 is a real setting, not "unset" — the old
// `if (!s)` guard turned the number 0 (and "0") into null.
import { describe, it, expect, beforeAll } from 'vitest';

type GrindModule = typeof import('../public-src/views/shots/grind.js');
let _parseGrindNum: GrindModule['_parseGrindNum'];

beforeAll(async () => {
  // shots/grind.ts pulls in state/index.ts/i18n.ts (localStorage/navigator at module
  // load), so stub the minimum browser globals before importing — same
  // approach as best-grind-combo.test.ts.
  Object.defineProperty(globalThis, 'localStorage', {
    value: { getItem: () => null, setItem: () => {} },
    configurable: true, writable: true,
  });
  Object.defineProperty(globalThis, 'navigator', {
    value: { language: 'en' },
    configurable: true, writable: true,
  });
  ({ _parseGrindNum } = await import('../public-src/views/shots/grind.js'));
});

describe('_parseGrindNum keeps a grind setting of 0', () => {
  it('returns the number 0 as-is', () => {
    expect(_parseGrindNum(0)).toBe(0);
    expect(_parseGrindNum('0')).toBe(0);
  });

  it('treats a blank value as no setting', () => {
    expect(_parseGrindNum('')).toBeNull();
    expect(_parseGrindNum('   ')).toBeNull();
    expect(_parseGrindNum(null)).toBeNull();
    expect(_parseGrindNum(undefined)).toBeNull();
  });

  it('still parses a comma decimal', () => {
    expect(_parseGrindNum('12,5')).toBe(12.5);
  });
});
