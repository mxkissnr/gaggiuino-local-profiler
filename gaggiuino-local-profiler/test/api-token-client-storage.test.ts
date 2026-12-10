import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';

// api/transport.ts/state.js's import chain touches localStorage/navigator at module
// load time — stub the minimum browser globals so the module graph can be
// imported under vitest's node environment, same pattern as
// test/bottom-nav-config.test.ts. Backed by a real Map store (not an
// always-null stub) so the migration-cleanup test below can pre-seed a
// legacy token and assert it actually gets removed.
// vitest's node environment has no browser globals; stub them through a loose
// view of globalThis (the same bridge test/helpers/fake-option-dom.ts uses).
const g = globalThis as unknown as Record<string, unknown>;
const _store = new Map<string, string>();
const localStorageCalls: unknown[][] = [];
g.localStorage = {
  getItem: (k: string) => { localStorageCalls.push(['getItem', k]); return _store.has(k) ? _store.get(k) : null; },
  setItem: (k: string, v: string) => { localStorageCalls.push(['setItem', k, v]); _store.set(k, String(v)); },
  removeItem: (k: string) => { localStorageCalls.push(['removeItem', k]); _store.delete(k); },
};
g.navigator ??= { language: 'en-US' };

const { S } = await import('../public-src/state/index.js');
const { initToken, apiFetch, isTokenRateLimited, TOKEN_RETRY_DELAY_MS } =
  await import('../public-src/api/transport.js');

// Snapshot the calls made while the modules above were *imported* (i.e.
// state/index.ts's module-level `glpToken: ...` initializer) before beforeEach
// clears the log. This is intentionally never reset, so it stays a live
// check on state/index.ts's own module-load-time behavior rather than a
// tautology — see the first test below.
const importTimeCalls = [...localStorageCalls];

beforeEach(() => {
  localStorageCalls.length = 0;
  _store.clear();
  S.glpToken = '';
  vi.unstubAllGlobals();
});

afterEach(() => {
  vi.useRealTimers();
});

describe('GLP API token — client-side storage (#522, CodeQL js/clear-text-storage-of-sensitive-data)', () => {
  it('state.js never reads glp_token from localStorage at module-load time', () => {
    expect(importTimeCalls.filter(c => c[1] === 'glp_token')).toEqual([]);
  });

  it('starts with an in-memory-only, empty token', () => {
    expect(S.glpToken).toBe('');
  });

  it('initToken() populates S.glpToken from /api/token and never reads/writes it in localStorage', async () => {
    vi.stubGlobal('fetch', vi.fn(() =>
      Promise.resolve({ ok: true, json: () => Promise.resolve({ apiToken: 'fresh-token-xyz' }) })
    ));

    await initToken();

    expect(S.glpToken).toBe('fresh-token-xyz');
    expect(localStorageCalls.filter(c => c[1] === 'glp_token' && c[0] !== 'removeItem')).toEqual([]);
  });

  it('a repeat initToken() call still refetches — no reliance on a cached value', async () => {
    const fetchMock = vi.fn(() =>
      Promise.resolve({ ok: true, json: () => Promise.resolve({ apiToken: 'fresh-token-xyz' }) })
    );
    vi.stubGlobal('fetch', fetchMock);

    await initToken();
    await initToken();

    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(localStorageCalls.filter(c => c[1] === 'glp_token' && c[0] !== 'removeItem')).toEqual([]);
  });

  it('initToken() removes a pre-existing legacy token from localStorage (migration for pre-#522 installs)', async () => {
    _store.set('glp_token', 'stale-plaintext-token-from-before-522');
    vi.stubGlobal('fetch', vi.fn(() => Promise.resolve({ ok: false })));

    await initToken();

    expect(_store.has('glp_token')).toBe(false);
    expect(localStorageCalls).toContainEqual(['removeItem', 'glp_token']);
  });

  it('apiFetch() sends the in-memory token as a header without touching localStorage', async () => {
    S.glpToken = 'in-memory-token';
    const fetchMock = vi.fn(() => Promise.resolve({ ok: true }));
    vi.stubGlobal('fetch', fetchMock);

    await apiFetch('/api/shots');

    expect(fetchMock).toHaveBeenCalledWith('/api/shots', {
      headers: { 'X-GLP-Token': 'in-memory-token' },
    });
    expect(localStorageCalls.filter(c => c[1] === 'glp_token')).toEqual([]);
  });
});

// #2396: GET /api/token is limited to 10 requests per minute per IP on the
// direct port and answers 429 without Retry-After. initToken() retries such a
// refusal exactly once after TOKEN_RETRY_DELAY_MS and remembers a second one,
// which isTokenRateLimited() reports so the views can explain it.
describe('GLP API token: rate-limited boot (#2396)', () => {
  it('retries a 429 once after the delay and boots with the token', async () => {
    vi.useFakeTimers();
    const fetchMock = vi.fn()
      .mockResolvedValueOnce({ ok: false, status: 429 })
      .mockResolvedValueOnce({ ok: true, status: 200, json: () => Promise.resolve({ apiToken: 'retry-token' }) });
    vi.stubGlobal('fetch', fetchMock);

    const p = initToken();
    await vi.advanceTimersByTimeAsync(TOKEN_RETRY_DELAY_MS - 1);
    expect(fetchMock).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(1);
    await p;

    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(S.glpToken).toBe('retry-token');
    expect(isTokenRateLimited(401)).toBe(false);
  });

  it('gives up after one retry and reports the rate limit', async () => {
    vi.useFakeTimers();
    const fetchMock = vi.fn()
      .mockResolvedValueOnce({ ok: false, status: 429 })
      .mockResolvedValueOnce({ ok: false, status: 429 });
    vi.stubGlobal('fetch', fetchMock);

    const p = initToken();
    await vi.advanceTimersByTimeAsync(TOKEN_RETRY_DELAY_MS);
    await p;

    expect(fetchMock).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(TOKEN_RETRY_DELAY_MS);
    expect(fetchMock).toHaveBeenCalledTimes(2);

    expect(S.glpToken).toBe('');
    expect(isTokenRateLimited(401)).toBe(true);
    expect(isTokenRateLimited()).toBe(true);
    expect(isTokenRateLimited(500)).toBe(false);
  });

  it('does not retry a 403 from a closed direct port', async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: false, status: 403 });
    vi.stubGlobal('fetch', fetchMock);

    await initToken();

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(isTokenRateLimited(401)).toBe(false);
  });

  it('a later successful token fetch clears the rate-limited state', async () => {
    vi.useFakeTimers();
    const fetchMock = vi.fn()
      .mockResolvedValueOnce({ ok: false, status: 429 })
      .mockResolvedValueOnce({ ok: false, status: 429 });
    vi.stubGlobal('fetch', fetchMock);

    const p = initToken();
    await vi.advanceTimersByTimeAsync(TOKEN_RETRY_DELAY_MS);
    await p;
    expect(isTokenRateLimited(401)).toBe(true);

    vi.useRealTimers();
    fetchMock.mockResolvedValueOnce({ ok: true, status: 200, json: () => Promise.resolve({ apiToken: 'later-token' }) });
    await initToken();

    expect(S.glpToken).toBe('later-token');
    expect(isTokenRateLimited(401)).toBe(false);
  });
});
