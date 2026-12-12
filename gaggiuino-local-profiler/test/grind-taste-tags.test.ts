import { describe, it, expect, beforeAll } from 'vitest';

// Taste tags (#1957): the tag reader the shot view uses. The advice itself is
// computed in Go since #2311; its tests live with the Go ports.

type GrindModule = typeof import('../public-src/views/shots/grind.js');

let tasteTagOf: GrindModule['tasteTagOf'];
let TASTE_TAGS: GrindModule['TASTE_TAGS'];

// grind.ts pulls in state/index.ts and i18n.ts, which read localStorage and
// navigator at module load — same stub as bean-mix-learning.test.ts.
beforeAll(async () => {
  Object.defineProperty(globalThis, 'localStorage', {
    value: { getItem: () => null, setItem: () => {} },
    configurable: true, writable: true,
  });
  Object.defineProperty(globalThis, 'navigator', {
    value: { language: 'en' },
    configurable: true, writable: true,
  });
  Object.defineProperty(globalThis, 'window', {
    value: {
      calcShotScore: (shot: { score?: number | null }) => shot.score ?? null,
      getShotData: () => ({}),
    },
    configurable: true, writable: true,
  });
  ({ tasteTagOf, TASTE_TAGS } = await import('../public-src/views/shots/grind.js'));
});

describe('tasteTagOf', () => {
  it('returns every valid tag', () => {
    for (const tag of TASTE_TAGS) expect(tasteTagOf({ tasteTag: tag })).toBe(tag);
  });

  it('treats absent and unknown values as no tag', () => {
    expect(tasteTagOf({})).toBeNull();
    expect(tasteTagOf({ tasteTag: '' })).toBeNull();
    expect(tasteTagOf({ tasteTag: 3 })).toBeNull();
    expect(tasteTagOf({ tasteTag: 'astringent' })).toBeNull();
    expect(tasteTagOf(null)).toBeNull();
    expect(tasteTagOf(undefined)).toBeNull();
  });
});
