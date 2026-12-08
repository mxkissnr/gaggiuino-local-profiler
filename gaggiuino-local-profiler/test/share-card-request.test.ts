import { describe, it, expect, beforeEach, vi } from 'vitest';

// #2166, #2327: the share card request carries only the look and the
// language — the server computes the compared shot, the delta and the vs line.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
g.navigator ??= { language: 'en-US' };

let fetchMock: ReturnType<typeof vi.fn>;
beforeEach(() => {
  fetchMock = vi.fn(() => Promise.resolve({ ok: true }));
  g.fetch = fetchMock;
});

const { getShotCard, getShotAdvice } = await import('../public-src/api/shots.js');

function sentUrl(): string {
  return fetchMock.mock.calls[0]?.[0] as string;
}

function sentParams(): URLSearchParams {
  return new URLSearchParams(sentUrl().split('?')[1] ?? '');
}

describe('share card request (#2166)', () => {
  it('sends only format, accent, theme and lang without a verdict', async () => {
    await getShotCard(3, { format: 'square', accent: '#5b21b6', theme: 'dark', lang: 'de' });
    expect(sentUrl()).toBe('api/shots/3/card?format=square&accent=%235b21b6&theme=dark&lang=de');
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('never sends verdict, delta or vs (#2327: the server computes them)', async () => {
    await getShotCard(3, { format: 'story', accent: '#5b21b6', theme: 'light', lang: 'de' });
    expect([...sentParams().keys()]).toEqual(['format', 'accent', 'theme', 'lang']);
  });
});

// #2311: the shot page reads its verdict and comparison from this route.
describe('shot advice request (#2311)', () => {
  it('getShotAdvice asks for the advice in the UI language', async () => {
    fetchMock.mockResolvedValue({
      ok: true, json: () => Promise.resolve({ verdict: null, comparative: null }),
    });
    await getShotAdvice(7, 'de');
    expect(sentUrl()).toBe('api/shots/7/advice?lang=de');
    expect(sentParams().get('lang')).toBe('de');
    expect([...sentParams().keys()]).toEqual(['lang']);
  });

  it('passes a regional language tag through for the server to normalise', async () => {
    await getShotAdvice(7, 'de-DE');
    expect(sentUrl()).toBe('api/shots/7/advice?lang=de-DE');
    expect(sentParams().get('lang')).toBe('de-DE');
  });
});
