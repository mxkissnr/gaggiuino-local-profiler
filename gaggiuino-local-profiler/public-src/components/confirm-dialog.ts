import { t } from '../i18n.js';
import { attachDialogKeyboard } from './dialog-a11y.js';

// The app's one confirmation dialog (#1962, docs/DESIGN.md "Confirming"). The
// message is set as text, so it can never carry markup. Cancel is the initial
// focus: Enter on an unread dialog must not delete anything.

export interface ConfirmDialogOptions {
  /** Label of the confirm button; defaults to OK. Use lib_btn_delete (with destructive) for a delete. */
  confirmLabel?: string;
  /** A heading above the message, for a message that is a list. */
  title?: string;
  /** Only an OK button: for a message the user must see before the page changes. */
  acknowledgeOnly?: boolean;
  /** The action deletes, replaces or overwrites data, or skips a backup: the confirm button is .btn--danger, not .btn--primary (#2111). */
  destructive?: boolean;
}

// Only one dialog may be up at a time (#2026): a quick double tap on delete
// used to stack two overlays, and answering both sent the request twice. A call
// while one is open resolves false at once, which is the same as "no".
let _open = false;

export function confirmDialogOpen(): boolean {
  return _open;
}

export function confirmDialog(message: string, opts: ConfirmDialogOptions = {}): Promise<boolean> {
  if (_open) return Promise.resolve(false);
  _open = true;
  return new Promise(resolve => {
    const overlay = document.createElement('div');
    overlay.className = 'guided-maint-overlay';
    overlay.setAttribute('role', 'dialog');
    overlay.setAttribute('aria-modal', 'true');

    const box = document.createElement('div');
    box.className = 'guided-maint-modal';
    const text = document.createElement('p');
    text.className = 'settings-card-desc';
    text.style.whiteSpace = 'pre-line';
    text.textContent = message;
    // #2419: without a title the message names the dialog: a screen reader
    // announces what is asked (e.g. the restore result), not a bare "dialog".
    // One dialog at a time (#2026), so the fixed id is unique.
    text.id = 'confirmDialogMessage';
    overlay.setAttribute('aria-labelledby', text.id);
    if (opts.title !== undefined) {
      const heading = document.createElement('h3');
      heading.className = 'card-title';
      heading.id = 'confirmDialogTitle';
      heading.textContent = opts.title;
      overlay.setAttribute('aria-labelledby', heading.id);
      overlay.setAttribute('aria-describedby', text.id);
      box.appendChild(heading);
    }

    const actions = document.createElement('div');
    actions.className = 'lib-form-actions';
    const accept = document.createElement('button');
    accept.type = 'button';
    accept.className = opts.destructive === true ? 'btn btn--danger' : 'btn btn--primary';
    accept.textContent = opts.confirmLabel ?? t('maint_ok');

    let cancel: HTMLButtonElement | null = null;
    if (!opts.acknowledgeOnly) {
      cancel = document.createElement('button');
      cancel.type = 'button';
      cancel.className = 'btn btn--quiet';
      cancel.textContent = t('lib_cancel');
      actions.appendChild(cancel);
    }
    actions.appendChild(accept);
    box.appendChild(text);
    box.appendChild(actions);
    overlay.appendChild(box);
    document.body.appendChild(overlay);

    // Escape and a backdrop click mean "no" everywhere except an acknowledgement,
    // which has no "no": closing it is the only way to continue.
    const dismissed = opts.acknowledgeOnly === true;
    let settled = false;
    const finish = (result: boolean): void => {
      if (settled) return;
      settled = true;
      _open = false;
      keyboard.release();
      overlay.remove();
      resolve(result);
    };
    const keyboard = attachDialogKeyboard(overlay, () => { finish(dismissed); }, { initialFocus: cancel ?? accept });
    accept.addEventListener('click', () => { finish(true); });
    cancel?.addEventListener('click', () => { finish(false); });
    overlay.addEventListener('click', e => { if (e.target === overlay) finish(dismissed); });
  });
}

// The one question before a form with unsaved changes closes.
export function confirmDiscard(): Promise<boolean> {
  return confirmDialog(t('lib_form_discard_q'), { confirmLabel: t('lib_form_discard'), destructive: true });
}
