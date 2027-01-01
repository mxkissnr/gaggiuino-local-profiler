// #1962 slice 6: markFieldInvalid is the one place a failed field is marked
// and focused, and it clears on the next input. The node test env has no DOM,
// so this fake stands in for the few methods the helper touches.
import { describe, it, expect } from 'vitest';

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };
const { clearFieldInvalid, markFieldInvalid, markOutOfRange } = await import('../public-src/components/field-error.js');

class FakeInput {
  id = '';
  inserted: Array<{ where: string; el: FakeNote }> = [];
  readonly style: Record<string, string> = {};
  readonly attrs: Record<string, string> = {};
  focusCount = 0;
  removed = 0;
  private listeners: Array<() => void> = [];

  setAttribute(name: string, value: string): void { this.attrs[name] = value; }
  removeAttribute(name: string): void { this.removed += 1; delete this.attrs[name]; }
  focus(): void { this.focusCount += 1; }
  addEventListener(type: string, fn: () => void): void { if (type === 'input') this.listeners.push(fn); }
  removeEventListener(type: string, fn: () => void): void {
    if (type === 'input') this.listeners = this.listeners.filter(l => l !== fn);
  }
  insertAdjacentElement(where: string, el: FakeNote): void { this.inserted.push({ where, el }); }
  fire(): void { for (const fn of [...this.listeners]) fn(); }
  get listenerCount(): number { return this.listeners.length; }
}

const asField = (input: FakeInput): HTMLElement => input as unknown as HTMLElement;

// #2279: the message element markFieldInvalid creates below the field.
class FakeNote {
  id = '';
  className = '';
  textContent = '';
  hidden = true;
  readonly attrs: Record<string, string> = {};
  setAttribute(name: string, value: string): void { this.attrs[name] = value; }
}

// A document that knows only the notes created through it.
function installNoteDocument(): { created: FakeNote[] } {
  const created: FakeNote[] = [];
  (globalThis as unknown as Record<string, unknown>).document = {
    getElementById: (id: string) => created.find(n => n.id === id) ?? null,
    createElement: () => { const note = new FakeNote(); created.push(note); return note; },
  };
  return { created };
}

describe('markFieldInvalid (#1962)', () => {
  it('opens a closed fold around the field before focusing (#2307)', () => {
    const input = new FakeInput();
    const fold = { open: false };
    Object.assign(input, { closest: (selector: string) => (selector === 'details' ? fold : null) });

    markFieldInvalid(asField(input));

    expect(fold.open).toBe(true);
    expect(input.focusCount).toBe(1);
  });

  it('marks the field invalid and focuses it', () => {
    const input = new FakeInput();

    markFieldInvalid(asField(input));

    expect(input.attrs['aria-invalid']).toBe('true');
    expect(input.style.outline).toBe('2px solid var(--err)');
    expect(input.focusCount).toBe(1);
    expect(input.listenerCount).toBe(1);
  });

  it('clears the mark on the first input and does nothing on the next one', () => {
    const input = new FakeInput();
    markFieldInvalid(asField(input));

    input.fire();

    expect(input.attrs['aria-invalid']).toBeUndefined();
    expect(input.style.outline).toBe('');
    expect(input.listenerCount).toBe(0);

    input.fire();

    expect(input.removed).toBe(1);
  });

  it('does nothing without a field', () => {
    expect(() => markFieldInvalid(null)).not.toThrow();
  });

  it('shows the message below the field and links it with aria-describedby (#2279)', () => {
    const { created } = installNoteDocument();
    const input = new FakeInput();
    input.id = 'machineFormHost';

    markFieldInvalid(asField(input), 'Enter a host');

    expect(created).toHaveLength(1);
    const note = created[0]!;
    expect(note.id).toBe('machineFormHostError');
    expect(note.className).toBe('bf-error');
    expect(note.attrs['role']).toBe('alert');
    expect(note.textContent).toBe('Enter a host');
    expect(note.hidden).toBe(false);
    expect(input.inserted).toEqual([{ where: 'afterend', el: note }]);
    expect(input.attrs['aria-describedby']).toBe('machineFormHostError');
  });

  it('hides the message on the next input and reuses it for a second mark (#2279)', () => {
    const { created } = installNoteDocument();
    const input = new FakeInput();
    input.id = 'machineFormName';
    markFieldInvalid(asField(input), 'Enter a name');

    input.fire();

    expect(created[0]!.hidden).toBe(true);
    expect(created[0]!.textContent).toBe('');

    markFieldInvalid(asField(input), 'Enter a name');

    expect(created).toHaveLength(1);
    expect(created[0]!.hidden).toBe(false);
  });

  it('clearFieldInvalid clears a marked field and leaves an unmarked one alone (#2279)', () => {
    const marked = new FakeInput();
    markFieldInvalid(asField(marked));

    clearFieldInvalid(asField(marked));

    expect(marked.attrs['aria-invalid']).toBeUndefined();
    expect(marked.listenerCount).toBe(0);

    const untouched = new FakeInput();
    clearFieldInvalid(asField(untouched));
    clearFieldInvalid(null);
    expect(untouched.removed).toBe(0);
  });
});

describe('markOutOfRange', () => {
  function check(props: { value: string; min?: string; max?: string; type?: string }): { bad: boolean; note: string | undefined } {
    const { created } = installNoteDocument();
    const input = Object.assign(new FakeInput(), { id: 'f' }, props);
    const doc = globalThis.document as unknown as { getElementById: (id: string) => unknown };
    const notes = doc.getElementById;
    doc.getElementById = id => (id === 'f' ? input : notes(id));
    return { bad: markOutOfRange(['missing', 'f']), note: created[0]?.textContent };
  }

  it('names the range at a number outside it and accepts blank and boundary values', () => {
    expect(check({ value: '-5', min: '0', max: '100' })).toEqual({ bad: true, note: 'Enter a value from 0 to 100.' });
    expect(check({ value: '101', min: '0', max: '100' }).bad).toBe(true);
    for (const value of ['', '0', '100']) expect(check({ value, min: '0', max: '100' }).bad).toBe(false);
  });

  it('leaves the focus alone when asked to (#2622)', () => {
    const { created } = installNoteDocument();
    const input = Object.assign(new FakeInput(), { id: 'f', value: '900', min: '0', max: '100', focus: () => { throw new Error('focused'); } });
    const doc = globalThis.document as unknown as { getElementById: (id: string) => unknown };
    const notes = doc.getElementById;
    doc.getElementById = id => (id === 'f' ? input : notes(id));
    expect(markOutOfRange(['f'], false)).toBe(true);
    expect(created[0]?.textContent).toBe('Enter a value from 0 to 100.');
  });

  it('refuses a date in the future', () => {
    expect(check({ value: '2999-01-01', type: 'date' }).bad).toBe(true);
    expect(check({ value: '2024-05-01', type: 'date' }).bad).toBe(false);
  });
});
