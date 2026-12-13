import { describe, it, expect, beforeEach, vi } from 'vitest';
import type { ShotMetrics } from '../public-src/api/types.js';

// state/index.ts/i18n.ts touch localStorage/navigator at module load — stub them
// so the module graph imports under vitest's node environment (same pattern
// as test/shots-load-data-race.test.ts).
// globalThis carries the full DOM type; stub only the sliver state/index.ts reads.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator    ??= { language: 'en-US' };

const apiModule = await import('../public-src/api/transport.js');
const fetchSpy = vi.spyOn(apiModule, 'apiFetch');
const curves = await import('../public-src/shot-curves.js');

const dp = (id: number) => ({ timeInShot: [0, 10, 20], pressure: [90, 90, 90], __id: id });

beforeEach(() => {
  fetchSpy.mockReset();
  curves.__resetCurveCacheForTests();
});

describe('shot-curves cache (#957)', () => {
  it('memoises: one fetch per id no matter how many callers', async () => {
    fetchSpy.mockImplementation(url => {
      const id = Number(url.split('/').pop());
      return Promise.resolve({ ok: true, json: () => Promise.resolve({ id, datapoints: dp(id) }) } as unknown as Response);
    });

    const [a, b, c] = await Promise.all([
      curves.getShotCurve(7), curves.getShotCurve(7), curves.getShotCurve(7),
    ]);
    expect(a).toBe(b);
    expect(b).toBe(c);
    expect((a as unknown as { __id: number }).__id).toBe(7);
    expect(fetchSpy).toHaveBeenCalledTimes(1);

    await curves.getShotCurve(7); // still cached
    expect(fetchSpy).toHaveBeenCalledTimes(1);
  });

  it('ensureCurves caps concurrency at 6', async () => {
    let inFlight = 0, peak = 0;
    fetchSpy.mockImplementation(async url => {
      inFlight++; peak = Math.max(peak, inFlight);
      await new Promise(r => setTimeout(r, 5));
      inFlight--;
      const id = Number(url.split('/').pop());
      return { ok: true, json: () => Promise.resolve({ id, datapoints: dp(id) }) } as unknown as Response;
    });

    await curves.ensureCurves([1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12]);
    expect(peak).toBeLessThanOrEqual(6);
    expect(fetchSpy).toHaveBeenCalledTimes(12);
  });

  it('primeCurve seeds the cache with no fetch, readable synchronously', async () => {
    curves.primeCurve(42, dp(42));
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(await curves.getShotCurve(42)).toEqual(dp(42));
    expect(curves.getRawCurve(42)).toEqual(dp(42));
    expect(curves.getCachedShotData(42)!.pressure.length).toBe(3);
  });

  it('draws a 0 temperature sample as a gap (#2425)', async () => {
    const datapoints = { timeInShot: [0, 10, 20], temperature: [930, 0, 931], targetTemperature: [930, 0, 930], pressure: [90, 90, 90] };
    curves.primeCurve(43, datapoints);
    await curves.getShotCurve(43); // primed: no fetch, and the resolved entry is readable
    expect(fetchSpy).not.toHaveBeenCalled();

    const series = curves.getCachedShotData(43)!;
    // The 0 sample is dropped, so the curve does not dive to the axis.
    expect(series.temp).toEqual([{ x: 0, y: 93 }, { x: 2, y: 93.1 }]);
    // Presentation only: the raw series still carries the missing reading, and
    // the target curve keeps its zeros (a 0 target is not a dropout).
    expect(curves.getRawCurve(43)!.temperature).toEqual([930, 0, 931]);
    expect(series.targetTemp).toEqual([{ x: 0, y: 93 }, { x: 1, y: 0 }, { x: 2, y: 93 }]);
  });

  it('draws an all-zero temperature series as an empty curve (#2425)', async () => {
    curves.primeCurve(44, { timeInShot: [0, 10, 20], temperature: [0, 0, 0], pressure: [90, 90, 90] });
    await curves.getShotCurve(44);
    expect(curves.getCachedShotData(44)!.temp).toEqual([]);
  });

  it('evictCurve drops the entry so the next get refetches', async () => {
    fetchSpy.mockImplementation(url => {
      const id = Number(url.split('/').pop());
      return Promise.resolve({ ok: true, json: () => Promise.resolve({ id, datapoints: dp(id) }) } as unknown as Response);
    });
    await curves.getShotCurve(5);
    expect(fetchSpy).toHaveBeenCalledTimes(1);
    expect(curves.getRawCurve(5)).not.toBeNull();

    curves.evictCurve(5);
    expect(curves.getRawCurve(5)).toBeNull();
    await curves.getShotCurve(5);
    expect(fetchSpy).toHaveBeenCalledTimes(2);
  });

  it('a failed fetch is not cached (retries next call) and resolves to {}', async () => {
    fetchSpy.mockResolvedValueOnce({ ok: false } as unknown as Response);
    expect(await curves.getShotCurve(9)).toEqual({});
    fetchSpy.mockResolvedValueOnce({ ok: true, json: () => Promise.resolve({ id: 9, datapoints: dp(9) }) } as unknown as Response);
    expect(await curves.getShotCurve(9)).toEqual(dp(9));
  });

  it('remembers the status of a failed detail fetch until a retry loads it (#2474)', async () => {
    fetchSpy.mockResolvedValueOnce({ ok: false, status: 429 } as unknown as Response);
    await curves.getShotCurve(12);
    expect(curves.getCurveError(12)).toEqual({ status: 429 });
    fetchSpy.mockResolvedValueOnce({ ok: true, status: 200, json: () => Promise.resolve({ id: 12, datapoints: dp(12) }) } as unknown as Response);
    expect(await curves.getShotCurve(12)).toEqual(dp(12));
    expect(curves.getCurveError(12)).toBeNull();
  });

  it('reports a detail request without an answer with status null (#2474)', async () => {
    fetchSpy.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    await curves.getShotCurve(13);
    expect(curves.getCurveError(13)).toEqual({ status: null });
  });

  it('has no failure for a loaded, primed or evicted curve (#2474)', async () => {
    expect(curves.getCurveError(14)).toBeNull();
    fetchSpy.mockResolvedValueOnce({ ok: false, status: 500 } as unknown as Response);
    await curves.getShotCurve(14);
    curves.evictCurve(14);
    expect(curves.getCurveError(14)).toBeNull();
    fetchSpy.mockResolvedValueOnce({ ok: false, status: 500 } as unknown as Response);
    await curves.getShotCurve(15);
    curves.primeCurve(15, dp(15));
    expect(curves.getCurveError(15)).toBeNull();
  });

  it('seeds the previousShot the detail endpoint ships alongside', async () => {
    fetchSpy.mockResolvedValueOnce({
      ok: true,
      json: () => Promise.resolve({ id: 20, datapoints: dp(20), previousShot: { id: 19, datapoints: dp(19) } }),
    } as unknown as Response);
    await curves.getShotCurve(20);
    // 19 should now be cached without its own fetch
    expect(curves.getRawCurve(19)).toEqual(dp(19));
    await curves.getShotCurve(19);
    expect(fetchSpy).toHaveBeenCalledTimes(1);
  });

  it('keeps the score hints of the detail response and its previousShot (#2310)', async () => {
    fetchSpy.mockResolvedValueOnce({
      ok: true,
      json: () => Promise.resolve({
        id: 30, datapoints: dp(30), pressureNote: 'omitted', noExtraction: false,
        previousShot: { id: 29, datapoints: dp(29), pressureNote: null, noExtraction: true },
      }),
    } as unknown as Response);
    expect(curves.getScoreHints(30)).toBeNull();
    await curves.getShotCurve(30);
    expect(curves.getScoreHints(30)).toEqual({ pressureNote: 'omitted', noExtraction: false });
    expect(curves.getScoreHints(29)).toEqual({ pressureNote: null, noExtraction: true });
    curves.evictCurve(30);
    expect(curves.getScoreHints(30)).toBeNull();
    curves.primeCurve(29, dp(29));
    expect(curves.getScoreHints(29)).toBeNull();
  });

  it('keeps the metrics of the detail response and its previousShot (#2312)', async () => {
    const M30 = { doseG: 18, yieldG: 36 } as unknown as ShotMetrics;
    const M29 = { doseG: 17, yieldG: 34 } as unknown as ShotMetrics;
    fetchSpy.mockResolvedValueOnce({
      ok: true,
      json: () => Promise.resolve({
        id: 30, datapoints: dp(30), metrics: M30,
        previousShot: { id: 29, datapoints: dp(29), metrics: M29 },
      }),
    } as unknown as Response);
    expect(curves.getShotMetrics(30)).toBeNull();
    await curves.getShotCurve(30);
    expect(curves.getShotMetrics(30)).toBe(M30);
    expect(curves.getShotMetrics(29)).toBe(M29);
    curves.evictCurve(30);
    expect(curves.getShotMetrics(30)).toBeNull();
    curves.primeCurve(29, dp(29));
    expect(curves.getShotMetrics(29)).toBeNull();
    curves.primeCurve(28, dp(28), undefined, M29);
    expect(curves.getShotMetrics(28)).toBe(M29);
  });
});
