import { describe, it, expect, vi } from 'vitest';

// #2565: `change` fires while the button of the next click is still down.
// Rebuilding the editor then removed the pressed control and lost the click.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };

type Handler = (e: unknown) => void;
const handlers: Record<string, Handler> = {};
g.addEventListener = (type: string, fn: Handler) => { handlers[type] = fn; };
const els: Record<string, { innerHTML: string }> = {};
g.document = {
  getElementById: (id: string) => (id === 'gmProfileChart' ? undefined : (els[id] ??= {
    innerHTML: '', style: {}, textContent: '', dataset: {},
    addEventListener(type: string, fn: Handler) { handlers[`${id}:${type}`] = fn; },
  } as unknown as { innerHTML: string })),
  querySelectorAll: () => [],
};
const { openNewGaggiMateProfile, _currentGmProfile } = await import('../public-src/views/gaggimate-profile-editor.js');

describe('GaggiMate editor: a click right after an edit', () => {
  it('rebuilds only after the button is released', () => {
    vi.useFakeTimers();
    openNewGaggiMateProfile();
    const before = els.gmEditorBody!.innerHTML;
    handlers['gmProfileEditorModal:pointerdown']!({});
    handlers['gmEditorBody:change']!({ target: { value: '9', dataset: { action: 'gm-std-duration', idx: '0' } } });
    vi.advanceTimersByTime(500);
    expect(_currentGmProfile()?.phases?.[0]?.duration).toBe(9);
    expect(els.gmEditorBody!.innerHTML).toBe(before);
    handlers.pointerup!({});
    vi.advanceTimersByTime(50);
    expect(els.gmEditorBody!.innerHTML).not.toBe(before);
    vi.useRealTimers();
  });
});
