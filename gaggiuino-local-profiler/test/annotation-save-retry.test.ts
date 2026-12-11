import { describe, it, expect, beforeEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

// annotation.ts imports state/index.ts, which reads localStorage/navigator at
// module load time — same stubbing approach as annotation-taste-tags.test.ts.
// vitest's node environment has no browser globals.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator    ??= { language: 'en-US' };
g.window       ??= {};

// The post-save sidebar re-render has no DOM here; the save path itself is
// what these tests cover.
vi.mock('../public-src/components/sidebar.js', () => ({
  renderSidebar: () => {},
  updateSidebarHighlighting: () => {},
}));

// The save under test: the module mock lets one call reject (offline) and the
// retry answer with the stored annotation.
const { annotateShotMock } = vi.hoisted(() => ({
  annotateShotMock: vi.fn((..._args: unknown[]): Promise<Response> =>
    Promise.reject(new TypeError('Failed to fetch'))),
}));
vi.mock('../public-src/api/shots.js', async importOriginal => ({
  ...(await importOriginal<typeof import('../public-src/api/shots.js')>()),
  annotateShot: (...args: unknown[]) => annotateShotMock(...args) as unknown,
}));

// Module state (the failed-save record) is shared, so each test starts from a
// fresh module registry.
async function modules(): Promise<{
  S: typeof import('../public-src/state/index.js').S;
  quickRateShot: typeof import('../public-src/views/shots/annotation.js').quickRateShot;
  retryFailedSaves: typeof import('../public-src/views/shots/annotation.js').retryFailedSaves;
  failedQuickRating: typeof import('../public-src/components/quick-rating.js').failedQuickRating;
  quickRatingHtml: typeof import('../public-src/components/quick-rating.js').quickRatingHtml;
  setQuickRatingError: typeof import('../public-src/components/quick-rating.js').setQuickRatingError;
}> {
  vi.resetModules();
  const { S } = await import('../public-src/state/index.js');
  const { quickRateShot, retryFailedSaves } = await import('../public-src/views/shots/annotation.js');
  const { failedQuickRating, quickRatingHtml, setQuickRatingError } =
    await import('../public-src/components/quick-rating.js');
  return { S, quickRateShot, retryFailedSaves, failedQuickRating, quickRatingHtml, setQuickRatingError };
}

beforeEach(() => {
  annotateShotMock.mockReset();
  annotateShotMock.mockRejectedValue(new TypeError('Failed to fetch'));
});

describe('annotation save retry (#2431)', () => {
  describe('the failed quick save', () => {
    it('a failed quick save is tried again with the same patch (#2431)', async () => {
      const { S, quickRateShot, retryFailedSaves, failedQuickRating } = await modules();
      S.shots = [{ id: 7, timestamp: 1700000000, annotation: {} }];
      S.primaryShotId = 1;
      annotateShotMock
        .mockRejectedValueOnce(new TypeError('Failed to fetch'))
        .mockResolvedValueOnce({ ok: true, json: () => Promise.resolve({ annotation: { rating: 4 } }) } as unknown as Response);

      await quickRateShot(7, 'rating', '4');
      expect(failedQuickRating()).toEqual({ id: 7, field: 'rating', value: '4' });
      expect(annotateShotMock).toHaveBeenCalledWith(7, { rating: 4 });

      await retryFailedSaves();
      expect(annotateShotMock).toHaveBeenCalledTimes(2);
      expect(annotateShotMock).toHaveBeenLastCalledWith(7, { rating: 4 });
      expect(failedQuickRating()).toBeNull();
      expect(S.shots.find(s => s.id === 7)?.annotation).toEqual({ rating: 4 });
    });

    it('nothing failed means nothing is sent (#2431)', async () => {
      const { S, retryFailedSaves } = await modules();
      S.shots = [{ id: 7, timestamp: 1700000000, annotation: {} }];
      S.primaryShotId = 1;

      await retryFailedSaves();
      expect(annotateShotMock).not.toHaveBeenCalled();
    });
  });

  describe('the quick rating strip', () => {
    it('the strip offers the failed tap again (#2431)', async () => {
      const { S, quickRatingHtml, setQuickRatingError } = await modules();
      S.currentLang = 'en';
      const shot = { id: 7, timestamp: 0 };

      setQuickRatingError(7, 'x', { id: 7, field: 'tasteTag', value: 'sour' });
      const failed = String(quickRatingHtml(shot, false));
      expect(failed).toContain('data-action="quick-taste"');
      expect(failed).toContain('data-val="sour"');
      expect(failed).toContain('Retry');
      expect(failed).toContain('<button type="button" class="btn btn--quiet" data-action="quick-taste" data-id="7" data-val="sour">Retry</button>');

      setQuickRatingError(null);
      expect(String(quickRatingHtml(shot, false))).not.toContain('Retry');
    });
  });

  describe('the boot wiring', () => {
    it('the page error row has a retry button (#2431)', () => {
      const here = dirname(fileURLToPath(import.meta.url));
      const markup = readFileSync(join(here, '../public-src/index.html'), 'utf8');
      expect(markup).toContain('data-action="retry-annotation-save" data-i18n="ann_save_retry"');
    });

    it('the page row has a retry action (#2431)', () => {
      const here = dirname(fileURLToPath(import.meta.url));
      const source = (rel: string): string => readFileSync(join(here, rel), 'utf8');
      expect(source('../public-src/boot/delegation.ts')).toContain("case 'retry-annotation-save': flushAutoSave(); break;");
      expect(source('../public-src/boot/data.ts')).toContain('connectEvents(() => {}, reconnected);');
    });
  });
});
