// Shared detail popover (#1467): one overlay for small title/sub/body details,
// first used by the coffee-year day cells and reused by the score-trend point
// popover, the origin-map country click-through, the bean shelf and the
// "Did you know?" fact cards. On phones it is a bottom sheet; from 900px up,
// when an anchor is given, it becomes a popover floating next to that anchor.
// #1923: an optional `actions` slot renders the sheet bar's icon buttons.
// #2038: `dialog` centres it on desktop without an anchor, `content` moves a
// live element into the body while open and puts it back on close.

import { tHtml } from '../i18n.js';
import { esc, html } from '../utils.js';
import type { Html } from '../utils.js';
import { CLOSE_ICON_SVG } from '../icons.js';
import { attachSheetSwipe, attachSheetScrollState, animateSheetOut, isPhoneSheetWidth, settleSheetOut, startSheetEnter } from './sheet-swipe.js';
import { confirmDiscard } from './confirm-dialog.js';
import { attachDialogKeyboard } from './dialog-a11y.js';
import type { DialogKeyboardHandle } from './dialog-a11y.js';

// A viewport-coordinate point (e.g. the clicked point on a chart); positioned
// like a zero-size rect, for when there is no element to anchor the popover to.
export interface DetailAnchorPoint {
  x: number;
  y: number;
}

export interface DetailSheetOptions {
  title: string;
  sub?: string;
  body: Html;
  // Main actions for the sheet bar, right of the title (44px icons, #1923).
  actions?: Html;
  anchor?: HTMLElement | DetailAnchorPoint | null;
  // Centred dialog on desktop when there is no anchor; phones keep the bottom
  // sheet (#2038).
  dialog?: boolean;
  // A live element moved into the body while the sheet is open and returned to
  // its place on close (#2038).
  content?: HTMLElement;
  // #2625: true while the content holds unsaved changes; every user close then
  // asks before it discards them.
  dirty?: () => boolean;
  // Runs once when this sheet is gone: closed, or replaced by a later open.
  onClose?: () => void;
}

let _dialogKeyboard: DialogKeyboardHandle | null = null;
// #1912: watches the open popover's size, see openDetailSheet.
let _popResize: ResizeObserver | null = null;
let _onClose: (() => void) | null = null;
let _dirty: (() => boolean) | null = null;
// #2038: where an options.content node came from, so it can go back there.
let _content: { node: HTMLElement; parent: Node; next: Node | null } | null = null;

function _returnContent(): void {
  const held = _content;
  if (!held) return;
  _content = null;
  held.parent.insertBefore(held.node, held.next);
}

function _fireOnClose(): void {
  const fn = _onClose;
  _onClose = null;
  fn?.();
}

function _host(): HTMLElement | null {
  return typeof document !== 'undefined' ? document.getElementById('detailSheet') : null;
}

function _isDesktop(): boolean {
  return typeof window !== 'undefined'
    && typeof window.matchMedia === 'function'
    && !isPhoneSheetWidth();
}

function _isPointAnchor(anchor: HTMLElement | DetailAnchorPoint): anchor is DetailAnchorPoint {
  const a = anchor as DetailAnchorPoint;
  return typeof a.x === 'number' && typeof a.y === 'number'
    && typeof (anchor as HTMLElement).getBoundingClientRect !== 'function';
}

// Keeps a popover of height h inside a viewport of height vh with the 12px
// margin: shifted up when its bottom would cross the edge, never above the
// top margin (#1912).
export function clampPopTop(top: number, h: number, vh: number): number {
  return Math.max(12, Math.min(top, vh - 12 - h));
}

// Place the popover next to its anchor: right of it when it fits, else left,
// vertically centred and clamped 12px inside the viewport. A point anchor is
// treated as a zero-size rect at those viewport coordinates.
function _positionPop(sheet: HTMLElement, anchor: HTMLElement | DetailAnchorPoint): void {
  const point = _isPointAnchor(anchor);
  if (!point && typeof anchor.getBoundingClientRect !== 'function') return;
  const r = point
    ? { left: anchor.x, right: anchor.x, top: anchor.y, height: 0 }
    : anchor.getBoundingClientRect();
  const vw = window.innerWidth || 0;
  const vh = window.innerHeight || 0;
  const w = sheet.offsetWidth || 360;
  const h = sheet.offsetHeight || 300;
  let left = r.right + 12;
  if (left + w > vw - 12) left = r.left - w - 12;
  if (left < 12) left = 12;
  if (left + w > vw - 12) left = Math.max(12, vw - 12 - w);
  const top = clampPopTop(r.top + r.height / 2 - h / 2, h, vh);
  sheet.style.left = `${Math.round(left)}px`;
  sheet.style.top = `${Math.round(top)}px`;
}

// Opens the overlay, replacing its content in place on a second call. `anchor`
// is what the desktop popover floats next to — a coffee-year day cell, or the
// clicked viewport point for a trend chart shot — and is ignored on phone
// widths, where the overlay is always a bottom sheet.
export function openDetailSheet(opts: DetailSheetOptions): void {
  // A previous close may still be sliding; finish it before painting the new
  // sheet so its timer cannot empty the host we are about to fill.
  settleSheetOut();
  const host = _host();
  if (!host) { opts.onClose?.(); return; }
  _returnContent();
  _fireOnClose();
  _onClose = opts.onClose ?? null;
  _dirty = opts.dirty ?? null;

  const anchor = opts.anchor ?? null;
  const desktop = _isDesktop() && anchor !== null;
  const centred = !desktop && opts.dialog === true && _isDesktop();

  host.innerHTML = html`
    <div class="lib-sheet-backdrop${desktop ? html` detail-backdrop` : esc('')}"></div>
    <section class="lib-sheet${desktop ? html` detail-pop` : esc('')}${centred ? html` detail-dialog` : esc('')}" role="dialog" aria-modal="true" aria-labelledby="detailSheetTitle">
      <div class="lib-sheet-grab" aria-hidden="true"></div>
      <div class="lib-sheet-bar">
        <button type="button" class="lib-sheet-close" aria-label="${tHtml('lib_sheet_close')}">${CLOSE_ICON_SVG}</button>
        <h2 id="detailSheetTitle" class="lib-sheet-bar-title">${esc(opts.title)}</h2>
        ${opts.actions ? html`<div class="lib-sheet-bar-actions">${opts.actions}</div>` : esc('')}
      </div>
      <div class="detail-sheet-body">${opts.sub ? html`<p class="detail-sheet-sub">${esc(opts.sub)}</p>` : esc('')}${opts.body}</div>
    </section>`;
  host.classList?.add('open');
  if (typeof document !== 'undefined') document.body?.classList?.add('lib-sheet-open');

  const sheet = typeof host.querySelector === 'function' ? host.querySelector<HTMLElement>('.lib-sheet') : null;
  const backdrop = typeof host.querySelector === 'function' ? host.querySelector<HTMLElement>('.lib-sheet-backdrop') : null;
  if (opts.content && typeof host.querySelector === 'function' && opts.content.parentNode) {
    const body = host.querySelector<HTMLElement>('.detail-sheet-body');
    if (body && typeof body.appendChild === 'function') {
      _content = { node: opts.content, parent: opts.content.parentNode, next: opts.content.nextSibling };
      body.appendChild(opts.content);
    }
  }
  // #1488: one sheet-level drag covers the grab pill, the head and the content.
  if (sheet && typeof sheet.addEventListener === 'function') attachSheetSwipe(sheet, backdrop, requestCloseDetailSheet);
  attachSheetScrollState(sheet);
  _popResize?.disconnect();
  _popResize = null;
  if (desktop && sheet && anchor) {
    _positionPop(sheet, anchor);
    // #1912: content that arrives after opening (a list that finished loading,
    // an opened fold) makes the popover taller than when it was placed. Shift it
    // up so it stays inside the window and its content scrolls inside it.
    if (typeof ResizeObserver !== 'undefined') {
      _popResize = new ResizeObserver(() => {
        const top = clampPopTop(parseFloat(sheet.style.top) || 0, sheet.offsetHeight, window.innerHeight || 0);
        sheet.style.top = `${Math.round(top)}px`;
      });
      _popResize.observe(sheet);
    }
  }
  startSheetEnter(sheet, backdrop);

  const closeBtn = typeof host.querySelector === 'function' ? host.querySelector<HTMLElement>('.lib-sheet-close') : null;
  backdrop?.addEventListener?.('click', requestCloseDetailSheet);
  closeBtn?.addEventListener?.('click', requestCloseDetailSheet);

  // Only the first open attaches the keyboard handler (and captures the
  // return target); a second open replaces the content in place.
  if (_dialogKeyboard) closeBtn?.focus?.();
  else _dialogKeyboard = attachDialogKeyboard(host, requestCloseDetailSheet, { initialFocus: closeBtn });
}

// True while the open sheet holds unsaved changes. Whoever replaces its content
// asks first, as closing it does (#2644).
export function detailSheetDirty(): boolean {
  return _dirty?.() === true;
}

// Every user close (X, backdrop tap, Esc, swipe) slides the sheet out first;
// the sync close stays for internal callers (view switch, content replacement).
// Returns false while it asks about unsaved changes, so a swipe springs back.
export function requestCloseDetailSheet(): boolean {
  const dirty = _dirty;
  if (dirty?.()) {
    void confirmDiscard().then(discard => {
      if (!discard || _dirty !== dirty) return;
      _dirty = null;
      requestCloseDetailSheet();
    });
    return false;
  }
  const host = _host();
  const sheet = host && typeof host.querySelector === 'function' ? host.querySelector<HTMLElement>('.lib-sheet') : null;
  if (!host || !sheet) { closeDetailSheet(); return true; }
  const backdrop = typeof host.querySelector === 'function' ? host.querySelector<HTMLElement>('.lib-sheet-backdrop') : null;
  animateSheetOut(sheet, backdrop, closeDetailSheet);
  return true;
}

export function closeDetailSheet(): void {
  _dirty = null;
  _returnContent();
  _popResize?.disconnect();
  _popResize = null;
  _dialogKeyboard?.release();
  _dialogKeyboard = null;
  const host = _host();
  if (host) {
    host.innerHTML = html``;
    host.classList?.remove('open');
  }
  if (typeof document !== 'undefined') document.body?.classList?.remove('lib-sheet-open');
  _fireOnClose();
}
