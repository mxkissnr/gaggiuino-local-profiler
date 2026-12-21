import { describe, it, expect } from 'vitest';

// The next guest must not send the previous guest's note.

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };

const els: Record<string, { value: string }> = {};
let booted = false;
g.document = {
  documentElement: {},
  getElementById: (id: string) => (!booted ? null : (els[id] ??= {
    value: '', innerHTML: '', disabled: false, focus() {},
    classList: { toggle() {} }, querySelectorAll: () => [],
  } as { value: string })),
};

const { changeName } = await import('../public-src/kiosk.js');
booted = true;

describe('kiosk: change name', () => {
  it('clears the name and the note', () => {
    els.nameInput = Object.assign(document.getElementById('nameInput')!, { value: 'Ada' });
    els.noteInput = Object.assign(document.getElementById('noteInput')!, { value: 'extra hot' });

    changeName();

    expect(els.nameInput.value).toBe('');
    expect(els.noteInput.value).toBe('');
  });
});
