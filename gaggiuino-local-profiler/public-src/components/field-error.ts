import { t } from '../i18n.js';
import { localMidnightMs } from '../utils.js';

// Marks a field that failed validation, at the field (#1962, docs/DESIGN.md
// "Errors"). Clears as soon as the user types.
//
// #2279: an optional message sits right below the field in the shared
// .bf-error style (one element per field id, linked via aria-describedby),
// and clearFieldInvalid() resets a mark when a form is filled again.
const _marked = new WeakMap<HTMLElement, () => void>();

// #2279: removes a mark set by markFieldInvalid(); a no-op for an unmarked
// field, so it is safe to call whenever a form is (re)filled.
export function clearFieldInvalid(input: HTMLElement | null): void {
  if (input) _marked.get(input)?.();
}

function fieldMessage(input: HTMLElement, message: string): HTMLElement {
  const id = `${input.id}Error`;
  let note = document.getElementById(id);
  if (!note) {
    note = document.createElement('div');
    note.id = id;
    note.className = 'bf-error';
    note.setAttribute('role', 'alert');
    input.insertAdjacentElement('afterend', note);
    input.setAttribute('aria-describedby', id);
  }
  note.textContent = message;
  note.hidden = false;
  return note;
}

// `message` needs an input with an id: the message element is `<id>Error`.
// An autosave passes focus = false: the user has already moved on.
export function markFieldInvalid(input: HTMLElement | null, message?: string, focus = true): void {
  if (!input) return;
  clearFieldInvalid(input);
  input.setAttribute('aria-invalid', 'true');
  input.style.outline = '2px solid var(--err)';
  const note = message ? fieldMessage(input, message) : null;
  // #2307: a field inside a closed fold (the bean form's "More details")
  // opens it first, so the mark, its message and the focus are visible. The
  // optional call keeps the node test fakes, which have no closest(), working.
  const fold = input.closest?.('details');
  if (fold) fold.open = true;
  if (focus) input.focus();
  const clear = (): void => {
    _marked.delete(input);
    input.removeAttribute('aria-invalid');
    input.style.outline = '';
    if (note) {
      note.textContent = '';
      note.hidden = true;
    }
    input.removeEventListener('input', clear);
  };
  _marked.set(input, clear);
  input.addEventListener('input', clear);
}

// Marks the first of these inputs whose value is outside its own min/max, or
// a date in the future; false when all are fine. The server checks the same
// limits and stays the binding check; this only names the field.
export function markOutOfRange(ids: readonly string[], focus = true): boolean {
  for (const id of ids) {
    const input = document.getElementById(id) as HTMLInputElement | null;
    const raw = input?.value?.trim();
    if (!input || !raw) continue;
    if (input.type === 'date') {
      if (localMidnightMs(raw) <= Date.now()) continue;
      markFieldInvalid(input, t('date_err_future'), focus);
      return true;
    }
    const { min = '', max = '' } = input;
    const value = parseFloat(raw);
    if ((min === '' || value >= Number(min)) && (max === '' || value <= Number(max))) continue;
    markFieldInvalid(input, t('bean_err_range', min, max), focus);
    return true;
  }
  return false;
}
