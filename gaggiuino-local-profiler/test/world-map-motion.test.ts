import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';

// #2620: the map animates only for a few rounds after it scrolls into view.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };

let reducedMotion = false;
let onChange: ((entries: { isIntersecting: boolean }[]) => void) | null = null;
const disconnect = vi.fn();
g.window = { matchMedia: () => ({ matches: !reducedMotion }) };
g.IntersectionObserver = class {
  constructor(cb: typeof onChange) { onChange = cb; }
  observe(): void { /* driven by the tests */ }
  disconnect = disconnect;
};

const { watchMapMotion } = await import('../public-src/views/analytics/world-map.js');
const box = {} as HTMLElement;

beforeEach(() => { vi.useFakeTimers(); onChange = null; reducedMotion = false; });
afterEach(() => { vi.useRealTimers(); });

describe('watchMapMotion (#2620)', () => {
  it('rests after three rounds and at once when the map leaves the screen', () => {
    watchMapMotion(box);
    onChange?.([{ isIntersecting: true }]);
    expect(vi.getTimerCount()).toBe(1);
    vi.advanceTimersByTime(18_000);
    expect(vi.getTimerCount()).toBe(0);

    onChange?.([{ isIntersecting: true }]);
    onChange?.([{ isIntersecting: false }]);
    expect(vi.getTimerCount()).toBe(0);
  });

  it('does not watch at all with reduced motion', () => {
    reducedMotion = true;
    watchMapMotion(box);
    expect(onChange).toBeNull();
  });
});
