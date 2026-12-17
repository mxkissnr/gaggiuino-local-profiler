import { describe, it, expect, beforeAll } from 'vitest';

// analytics.ts pulls in state/index.ts/i18n.ts (localStorage/navigator at module
// load) — same minimal stub other analytics test files use (see
// world-map-antimeridian.test.ts, world-map-theme-colors.test.ts).
let homeCountryFromLocale: (typeof import('../public-src/views/analytics.js'))['homeCountryFromLocale'];
let featureLabelPoint: (typeof import('../public-src/views/analytics.js'))['featureLabelPoint'];
let greatCircleKm: (typeof import('../public-src/views/analytics.js'))['greatCircleKm'];
let computeMapBoundingCoords: (typeof import('../public-src/views/analytics.js'))['computeMapBoundingCoords'];
let originFrameCoords: (typeof import('../public-src/views/analytics.js'))['originFrameCoords'];
let featureBounds: (typeof import('../public-src/views/analytics.js'))['featureBounds'];
let resolveHomeCountry: (typeof import('../public-src/views/analytics/world-map.js'))['resolveHomeCountry'];
let homePointFor: (typeof import('../public-src/views/analytics/world-map.js'))['homePointFor'];
let refreshWorldMapHome: (typeof import('../public-src/views/analytics/world-map.js'))['refreshWorldMapHome'];

beforeAll(async () => {
  Object.defineProperty(globalThis, 'localStorage', {
    value: { getItem: () => null, setItem: () => {} },
    configurable: true, writable: true,
  });
  Object.defineProperty(globalThis, 'navigator', {
    value: { language: 'en' },
    configurable: true, writable: true,
  });
  const mod = await import('../public-src/views/analytics.js');
  homeCountryFromLocale = mod.homeCountryFromLocale;
  featureLabelPoint = mod.featureLabelPoint;
  greatCircleKm = mod.greatCircleKm;
  computeMapBoundingCoords = mod.computeMapBoundingCoords;
  originFrameCoords = mod.originFrameCoords;
  featureBounds = mod.featureBounds;
  const wm = await import('../public-src/views/analytics/world-map.js');
  resolveHomeCountry = wm.resolveHomeCountry;
  homePointFor = wm.homePointFor;
  refreshWorldMapHome = wm.refreshWorldMapHome;
});

describe('homeCountryFromLocale (#1467)', () => {
  it('resolves a full locale tag', () => {
    expect(homeCountryFromLocale('de-DE')).toBe('DE');
  });

  it('maximizes a bare language tag to its likely region', () => {
    expect(homeCountryFromLocale('de')).toBe('DE');
    expect(homeCountryFromLocale('nl')).toBe('NL');
  });

  it('resolves a non-German locale too', () => {
    expect(homeCountryFromLocale('en-US')).toBe('US');
  });

  it('returns null for an empty or missing tag', () => {
    expect(homeCountryFromLocale('')).toBeNull();
    expect(homeCountryFromLocale(undefined)).toBeNull();
  });

  it('returns null when no region can be inferred', () => {
    expect(homeCountryFromLocale('xx')).toBeNull();
  });
});

describe('featureLabelPoint (#1467)', () => {
  it('returns the bounding-box centre of a simple polygon', () => {
    const square = [[[0, 0], [0, 2], [2, 2], [2, 0], [0, 0]]];
    expect(featureLabelPoint({ type: 'Polygon', coordinates: square })).toEqual([1, 1]);
  });

  it('picks the largest part of a multipolygon, not its smaller territories', () => {
    const small = [[[0, 0], [0, 1], [1, 1], [1, 0], [0, 0]]];
    const large = [[[10, 10], [10, 14], [14, 14], [14, 10], [10, 10]]];
    expect(featureLabelPoint({ type: 'MultiPolygon', coordinates: [small, large] })).toEqual([12, 12]);
  });

  it('returns null without usable coordinates', () => {
    expect(featureLabelPoint(null)).toBeNull();
    expect(featureLabelPoint({ type: 'Polygon', coordinates: [] })).toBeNull();
  });
});

describe('greatCircleKm (#1467)', () => {
  it('is zero for the same point', () => {
    expect(greatCircleKm([13.405, 52.52], [13.405, 52.52])).toBe(0);
  });

  // Berlin (52.52 N, 13.405 E) to Addis Ababa (9.02 N, 38.75 E) is ~5,351 km
  // along a great circle — the plan's "roughly 5,000 km", rounded.
  it('measures Berlin to Addis Ababa at about 5,350 km', () => {
    const d = greatCircleKm([13.405, 52.52], [38.7525, 9.0192]);
    expect(d).toBeGreaterThan(5250);
    expect(d).toBeLessThan(5450);
  });
});

describe('computeMapBoundingCoords (#1467)', () => {
  it('frames a single origin with a symmetric minimum span', () => {
    expect(computeMapBoundingCoords([[0, 0]])).toEqual([[-15, 10], [15, -10]]);
  });

  it('frames two far-apart origins without falling back to the whole globe', () => {
    // Central America and Ethiopia: wide in longitude, but the box stays tight
    // in latitude (widened only to the 20 degree minimum).
    expect(computeMapBoundingCoords([[-90, 15], [40, 9]])).toEqual([[-98, 22], [48, 2]]);
  });

  it('clamps the box to valid longitude and latitude', () => {
    expect(computeMapBoundingCoords([[175, 0]])).toEqual([[160, 10], [180, -10]]);
  });

  it('returns undefined when there are no usable coordinates', () => {
    expect(computeMapBoundingCoords(null)).toBeUndefined();
    expect(computeMapBoundingCoords([[NaN, 5], null])).toBeUndefined();
  });
});

// #1543: the frame must cover each origin country's full extent, not just its
// centroid, or a country wider than the padding (India) is cut off at the edge.
describe('originFrameCoords / featureBounds (#1543)', () => {
  it('emits both diagonal corners of an origin country, not just its centre', () => {
    const india: [number, number, number, number] = [68.1, 8.0, 97.4, 35.5];
    const coords = originFrameCoords(['IN'], new Map([['IN', india]]));
    expect(coords).toEqual([[68.1, 8.0], [97.4, 35.5]]);
  });

  it('keeps India fully inside the computed frame (before: only its centre)', () => {
    const india: [number, number, number, number] = [68.1, 8.0, 97.4, 35.5];
    const box = computeMapBoundingCoords(originFrameCoords(['IN'], new Map([['IN', india]])))!;
    expect(box).toBeDefined();
    const [[west, north], [east, south]] = box;
    // India's whole extent, not only its centre [78.96, 20.59], is inside.
    expect(west).toBeLessThanOrEqual(68.1);
    expect(east).toBeGreaterThanOrEqual(97.4);
    expect(south).toBeLessThanOrEqual(8.0);
    expect(north).toBeGreaterThanOrEqual(35.5);
  });

  it('shows a centroid-only frame leaves India\'s east edge outside (old behaviour)', () => {
    // India's centre [78.96, 20.59] framed alone: the east edge lands below
    // the country's ~97.4 E extent, so the centroid frame cut India short.
    const centroidOnly = computeMapBoundingCoords([[78.96, 20.59]])!;
    expect(centroidOnly[1][0]).toBeLessThan(97.4);
  });

  it('skips a country whose bounds are unknown', () => {
    expect(originFrameCoords(['IN', 'ZZ'], new Map([['IN', [68.1, 8.0, 97.4, 35.5]]])))
      .toEqual([[68.1, 8.0], [97.4, 35.5]]);
  });

  it('featureBounds spans a MultiPolygon and tolerates an empty geometry', () => {
    type GeometryArg = Parameters<typeof featureBounds>[0];
    const emptyPolygon = { type: 'Polygon', coordinates: [] } as unknown as GeometryArg;
    const multi = {
      type: 'MultiPolygon',
      coordinates: [
        [[[0, 0], [2, 0], [2, 2], [0, 2], [0, 0]]],
        [[[10, 10], [14, 10], [14, 12], [10, 12], [10, 10]]],
      ],
    } as unknown as GeometryArg;
    expect(featureBounds(null)).toBeNull();
    expect(featureBounds(emptyPolygon)).toBeNull();
    expect(featureBounds(multi)).toEqual([0, 0, 14, 12]);
  });
});

// #2210: the home country setting resolves to the code the map places its home
// point in — Automatic keeps the browser-language guess.
describe('resolveHomeCountry (#2210)', () => {
  it('resolveHomeCountry: Automatic keeps the browser-language guess', () => {
    expect(resolveHomeCountry(undefined, 'de-DE')).toBe('DE');
    expect(resolveHomeCountry('', 'en-US')).toBe('US');
  });

  it('resolveHomeCountry: Automatic gives null for a country without a map entry', () => {
    expect(resolveHomeCountry(undefined, 'ja-JP')).toBeNull();
  });

  it('resolveHomeCountry: a chosen country wins over the browser language', () => {
    expect(resolveHomeCountry('FR', 'en-US')).toBe('FR');
  });

  it('resolveHomeCountry: Brazil can be a home country, chosen or from the browser language', () => {
    expect(resolveHomeCountry('BR', 'en-US')).toBe('BR');
    expect(resolveHomeCountry(undefined, 'pt-BR')).toBe('BR');
    expect(resolveHomeCountry('', 'pt')).toBe('BR');
  });

  it('resolveHomeCountry: None gives no home', () => {
    expect(resolveHomeCountry('none', 'de-DE')).toBeNull();
  });

  it('resolveHomeCountry: an unknown value behaves as Automatic', () => {
    expect(resolveHomeCountry('XX', 'de-DE')).toBe('DE');
    expect(resolveHomeCountry('de', 'nl-NL')).toBe('NL');
    expect(resolveHomeCountry(42, 'de-DE')).toBe('DE');
    expect(resolveHomeCountry('constructor', 'de-DE')).toBe('DE');
  });
});

describe('homePointFor (#2210)', () => {
  const square = [[[0, 0], [0, 2], [2, 2], [2, 0], [0, 0]]];
  const features = [{
    id: '276',
    properties: {},
    geometry: { type: 'Polygon', coordinates: square },
  }] as unknown as Parameters<typeof homePointFor>[1];

  it("homePointFor places the home point on the country's feature", () => {
    expect(homePointFor('DE', features)).toEqual([1, 1]);
  });

  it('homePointFor places a Brazilian home point on the Brazil feature', () => {
    const withBrazil = [...features, {
      id: '076',
      properties: {},
      geometry: { type: 'Polygon', coordinates: [[[10, 10], [10, 14], [14, 14], [14, 10], [10, 10]]] },
    }] as unknown as Parameters<typeof homePointFor>[1];
    expect(homePointFor('BR', withBrazil)).toEqual([12, 12]);
    expect(homePointFor('DE', withBrazil)).toEqual([1, 1]);
  });

  it('homePointFor gives null without a code or a matching feature', () => {
    expect(homePointFor(null, features)).toBeNull();
    expect(homePointFor('FR', features)).toBeNull();
  });
});

describe('refreshWorldMapHome (#2210)', () => {
  it('refreshWorldMapHome does nothing before the map was drawn', () => {
    expect(refreshWorldMapHome()).toBe(false);
  });
});
