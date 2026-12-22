// A shot's saved analysis (written over MCP): the Notes card's row, the sheet
// with the full text, and the delete, which must leave every other field
// alone. Fake DOM, no jsdom (same style as shots-detail-page.test.ts).
import { describe, it, expect, vi, beforeEach } from 'vitest';

// The tests watch toasts on their window stub.
vi.mock('../public-src/components/toast.js', () => ({
  showToast: (...args: unknown[]) => { (globalThis as unknown as { window?: { showToast?: (...a: unknown[]) => void } }).window?.showToast?.(...args); },
}));

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {}, removeItem: () => {} };
g.navigator ??= { language: 'en-US' };
g.window ??= globalThis;

const sheet = vi.hoisted(() => ({
  openDetailSheet: vi.fn<(opts: { title: string; sub?: string; body: string; actions?: string; onClose?: () => void }) => void>(),
  closeDetailSheet: vi.fn<() => void>(),
  requestCloseDetailSheet: vi.fn<() => void>(),
}));
vi.mock('../public-src/components/detail-sheet.js', () => sheet);
vi.mock('../public-src/components/sidebar.js', () => ({ renderSidebar: () => {}, updateSidebarHighlighting: () => {} }));
const dialog = vi.hoisted(() => ({ confirmDialog: vi.fn<() => Promise<boolean>>() }));
vi.mock('../public-src/components/confirm-dialog.js', () => dialog);

const sync = vi.hoisted(() => ({ markDirty: vi.fn<(kind: string, ids: string[]) => void>() }));
vi.mock('../public-src/live-sync.js', () => sync);

const { S } = await import('../public-src/state/index.js');
const { t } = await import('../public-src/i18n.js');
const transport = await import('../public-src/api/transport.js');
const fetchSpy = vi.spyOn(transport, 'apiFetch');
const { analysisOf, syncAnalysisRow, openShotAnalysis, deleteShotAnalysis } = await import('../public-src/views/shots/analysis.js');
const { _applyShotDefaults } = await import('../public-src/views/shots/annotation.js');

const ANALYSIS = { text: 'Ran fast.\n<img src=x onerror=alert(1)>', source: '<b>Claude</b>', savedAt: '2026-12-13T12:00:00Z' };
let sheetEls: Record<string, { textContent: string }>;
let els: Record<string, { hidden: boolean; textContent: string }>;
const row = (): { annotation?: Record<string, unknown> } => S.shots[0] as unknown as { annotation?: Record<string, unknown> };

beforeEach(() => {
  vi.clearAllMocks();
  S.currentLang = 'en';
  els = Object.fromEntries(['shotAnalysisOpen', 'shotAnalysisMeta', 'shotAnalysisPreview'].map(id => [id, { hidden: true, textContent: '' }]));
  sheetEls = { '#detailSheet .shot-analysis-text': { textContent: '' }, '#detailSheet .detail-sheet-sub': { textContent: '' } };
  g.document = { getElementById: (id: string) => els[id] ?? null, querySelector: (sel: string) => sheetEls[sel] ?? null };
  // The real sheet runs the open one's onClose when it closes.
  sheet.closeDetailSheet.mockImplementation(() => { sheet.openDetailSheet.mock.calls.at(-1)?.[0].onClose?.(); });
  g.showToast = vi.fn();
  S.primaryShotId = 1;
  S.shots = [{ id: 1, annotation: { notes: 'mine', rating: 4, analysis: ANALYSIS } }] as unknown as typeof S.shots;
});

describe('analysis row', () => {
  it('shows source, date and first line, and hides without an analysis', () => {
    syncAnalysisRow({ analysis: ANALYSIS });
    expect(els.shotAnalysisOpen?.hidden).toBe(false);
    expect(els.shotAnalysisMeta?.textContent).toMatch(/^<b>Claude<\/b> · .*2026/);
    expect(els.shotAnalysisPreview?.textContent).toBe('Ran fast.');
    syncAnalysisRow({});
    expect(els.shotAnalysisOpen?.hidden).toBe(true);
    expect(els.shotAnalysisPreview?.textContent).toBe('');
  });

  it('treats a value without a text as no analysis', () => {
    for (const analysis of [null, 'text', 5, {}, { text: '' }, { text: 5 }]) expect(analysisOf({ analysis })).toBeNull();
    expect(analysisOf(null)).toBeNull();
  });
});

describe('analysis sheet', () => {
  it('shows the full text escaped, with a delete button', () => {
    openShotAnalysis();
    const opts = sheet.openDetailSheet.mock.calls[0]?.[0];
    expect(opts?.title).toBe(t('shot_analysis_title'));
    expect(String(opts?.body)).toContain('Ran fast.\n&lt;img src=x');
    expect(String(opts?.body)).not.toContain('<img');
    expect(String(opts?.actions)).toContain('data-action="delete-shot-analysis"');
  });

  it('opens nothing for a shot without one', () => {
    row().annotation = { notes: 'mine' };
    openShotAnalysis();
    expect(sheet.openDetailSheet).not.toHaveBeenCalled();
  });
});

// A newer analysis than the one the sheet was opened with.
const NEWER = { text: 'Second look.', source: 'Other', savedAt: '2026-12-13T13:00:00Z' };
const REST = { notes: 'mine', rating: 4 };

function reply(body: unknown, ok = true): Response {
  return { ok, status: ok ? 200 : 500, json: () => Promise.resolve(body) } as Response;
}

describe('an open sheet follows the stored analysis', () => {
  it('shows a newer analysis in place', () => {
    openShotAnalysis();
    syncAnalysisRow({ analysis: NEWER });
    expect(sheetEls['#detailSheet .shot-analysis-text']?.textContent).toBe('Second look.');
    expect(sheetEls['#detailSheet .detail-sheet-sub']?.textContent).toContain('Other');
    expect(sheet.openDetailSheet).toHaveBeenCalledTimes(1);
  });

  it('closes when the analysis is gone', () => {
    openShotAnalysis();
    syncAnalysisRow({});
    expect(sheet.closeDetailSheet).toHaveBeenCalledTimes(1);
  });

  it('leaves the sheet alone for another shot', () => {
    openShotAnalysis();
    S.primaryShotId = 2;
    syncAnalysisRow({});
    expect(sheet.closeDetailSheet).not.toHaveBeenCalled();
  });
});

describe('deleting an analysis', () => {
  // The stored shot the delete reads first, then the annotate reply.
  let stored: unknown;
  let annotate: () => Promise<Response>;
  const posts = (): unknown[] => fetchSpy.mock.calls.filter(c => c[1]?.method === 'POST').map(c => JSON.parse(c[1]?.body as string) as unknown);
  beforeEach(() => {
    stored = ANALYSIS;
    annotate = () => Promise.resolve(reply({ ok: true, annotation: REST }));
    fetchSpy.mockImplementation((_url, init) => init?.method === 'POST' ? annotate() : Promise.resolve(reply({ id: 1, annotation: { ...REST, analysis: stored } })));
    dialog.confirmDialog.mockResolvedValue(true);
    els.shotAnalysisOpen!.hidden = false;
    openShotAnalysis();
  });

  it('sends only the analysis key, hides the row and reads the shot again', async () => {
    await deleteShotAnalysis();
    expect(posts()).toEqual([{ analysis: null }]);
    expect(row().annotation).toEqual(REST);
    expect(els.shotAnalysisOpen?.hidden).toBe(true);
    expect(sheet.closeDetailSheet).toHaveBeenCalledTimes(1);
    // A late autosave reply cannot bring it back for good.
    expect(sync.markDirty).toHaveBeenCalledWith('shot', ['1']);
  });

  it('does nothing when the confirmation is declined', async () => {
    dialog.confirmDialog.mockResolvedValue(false);
    await deleteShotAnalysis();
    expect(fetchSpy).not.toHaveBeenCalled();
  });

  it('shows an analysis saved since the sheet was opened instead of deleting it', async () => {
    stored = NEWER;
    await deleteShotAnalysis();
    expect(posts()).toEqual([]);
    expect(g.showToast).toHaveBeenCalledWith(t('shot_analysis_changed'));
    expect(row().annotation?.analysis).toEqual(NEWER);
    expect(sheetEls['#detailSheet .shot-analysis-text']?.textContent).toBe('Second look.');
  });

  it('does not delete one that replaced the shown one while the confirmation was open', async () => {
    stored = NEWER;
    dialog.confirmDialog.mockImplementation(() => { syncAnalysisRow({ analysis: NEWER }); return Promise.resolve(true); });
    await deleteShotAnalysis();
    expect(posts()).toEqual([]);
  });

  it('leaves another sheet open that replaced this one meanwhile', async () => {
    annotate = () => { sheet.openDetailSheet.mock.calls[0]?.[0].onClose?.(); return Promise.resolve(reply({ ok: true, annotation: REST })); };
    await deleteShotAnalysis();
    expect(els.shotAnalysisOpen?.hidden).toBe(true);
    expect(sheet.closeDetailSheet).not.toHaveBeenCalled();
  });

  it('keeps the analysis and says so when the request fails', async () => {
    annotate = () => Promise.resolve(reply(null, false));
    await deleteShotAnalysis();
    annotate = () => Promise.reject(new Error('offline'));
    await deleteShotAnalysis();
    expect(g.showToast).toHaveBeenNthCalledWith(1, t('autosave_failed'));
    expect(g.showToast).toHaveBeenNthCalledWith(2, t('ann_save_offline'));
    expect(row().annotation?.analysis).toEqual(ANALYSIS);
    expect(sheet.closeDetailSheet).not.toHaveBeenCalled();
  });
});

it('keeps the shot logging defaults for a shot that carries only an analysis', () => {
  S.shotDefaults = { coffee: 'House Bean', dose: 18 };
  expect(_applyShotDefaults({ analysis: ANALYSIS })).toMatchObject({ coffee: 'House Bean', dose: 18 });
  expect(_applyShotDefaults({ rating: 4 })).toEqual({ rating: 4 });
  S.shotDefaults = null;
});
