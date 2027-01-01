import { S } from './state/index.js';
import { TRANSLATIONS, loadLanguage, localeFor } from './constants.js';
import { STAR_ICON_SVG } from './icons.js';
import { html, setDecimalLocale } from './utils.js';
import type { Html } from './utils.js';
import { safeLocalStorage } from './storage.js';

// Cross-module entry points main.ts wires onto `window` (kept off direct
// imports to avoid circular deps); declared so the calls below stay typed.
declare global {
  interface Window {
    t?: (key: string, ...args: unknown[]) => string;
    renderSidebar?: () => void;
    updateView?: () => void;
    initAnalytics?: () => void;
    renderBeanList?: () => void;
    renderGrinderList?: () => void;
    renderDialin?: () => void;
  }
}

// A translated entry: static text, or a formatter for parameterised strings.
// Formatters take per-key argument tuples, so their parameters can't be typed
// more precisely through this shared alias than `any[]`.
// eslint-disable-next-line @typescript-eslint/no-explicit-any -- formatter signatures are per-key; t() forwards the caller's args verbatim
export type TranslationValue = string | ((...args: any[]) => string);

// The interpolation object the "Did you know?" fact sentences receive (#1467).
// Every field is required so the formatter parameters are typed instead of
// `any`, which keeps the lint rules (no-unsafe-member-access,
// restrict-template-expressions) happy. A caller only fills the fields its own
// sentence reads.
export interface FactVars {
  avg: string | number;
  count: string | number;
  date: string;
  days: string | number;
  from: string;
  hours: string | number;
  len: string | number;
  litres: string;
  min: string | number;
  minutes: string | number;
  n: string | number;
  nextL: string | number;
  score: string | number;
  seconds: string | number;
  shots: string | number;
  to: string;
  toNext: string | number;
  weekday: string;
}

// Canonical dictionary shape, anchored to the en locale (t()'s fallback
// source). Indexable by string so dynamic keys (data-i18n attributes) work.
export interface Translations {
  [key: string]: TranslationValue | undefined;
}

function dictionary(lang: string): Translations | undefined {
  return TRANSLATIONS[lang] as Translations | undefined;
}

export function t(key: string, ...args: unknown[]): string {
  // Falls back to English, not German, for a key missing in the active
  // language's file, and for a language whose chunk could not be loaded.
  const val = dictionary(S.currentLang)?.[key] ?? dictionary('en')?.[key] ?? key;
  return typeof val === 'function' ? val(...args) : val;
}

// t() for markup contexts: dictionary entries are bundled at build time and
// may carry trusted markup (icon SVGs), so the result is Html. #1626: the
// arguments land in that markup unescaped, so they must be numbers or Html
// already — a string goes through esc() at the call site, which the type
// enforces.
export function tHtml(key: string, ...args: (Html | number | null | undefined)[]): Html {
  return t(key, ...args) as Html; // static dictionaries, never user data
}

// The language picked last: a slower download of an earlier pick must not win.
let _wantedLang = '';

export function setLang(lang: string, onApplied?: () => void): void {
  _wantedLang = lang;
  if (!TRANSLATIONS[lang]) {
    void loadLanguage(lang).then(ok => {
      if (_wantedLang !== lang) return;
      if (ok) setLang(lang, onApplied);
      else applyTranslations(); // puts the language select back
    });
    return;
  }
  S.currentLang = lang;
  safeLocalStorage.setItem('glp_lang', lang);
  applyTranslations();
  // Lazy imports to avoid circular deps — call via window assignments set in main.ts
  if (window.renderSidebar) window.renderSidebar();
  // Shot detail (Chart.js legend, phase tags, grind advice) is rendered to canvas/innerHTML
  // once per shot selection, not scanned by applyTranslations() — must be rebuilt explicitly.
  if (S.currentMode === 'shots' && window.updateView) window.updateView();
  if (S.currentMode === 'analytics' && window.initAnalytics) window.initAnalytics();
  if (S.currentMode === 'library') {
    if (window.renderBeanList) window.renderBeanList();
    if (window.renderGrinderList) window.renderGrinderList();
  }
  if (S.currentMode === 'dialin' && window.renderDialin) window.renderDialin();
  onApplied?.();
}

// The #syncTime text index.html ships with, before any language is applied.
const NO_SYNC_HTML = 'kein Sync';

export function applyTranslations(): void {
  setDecimalLocale(localeFor(S.currentLang));
  // Elements with IDs — #411: the rail/bottom-nav/more-sheet nav labels used
  // to live here as direct textContent (with special-casing to preserve a
  // nested live-dot/badge span), but the rail redesign gave every nav
  // button a dedicated data-i18n label span instead, so the generic
  // data-i18n scan below now handles them without clobbering the icon SVG
  // or badge siblings.
  const idMap: Record<string, string> = {
    sortNewest: 'sort_newest', sortScore: 'sort_score', sortDur: 'sort_duration',
    syncBtn: 'btn_sync',
  };
  for (const [id, key] of Object.entries(idMap)) {
    const el = document.getElementById(id);
    if (el) el.textContent = t(key);
  }
  // sortRating carries a decorative star icon (#417) that plain textContent
  // can't hold — same pattern setSortMode() (sidebar.ts) uses when this
  // button is the active sort.
  const sortRatingEl = document.getElementById('sortRating');
  if (sortRatingEl) sortRatingEl.innerHTML = html`${STAR_ICON_SVG} ${tHtml('sort_rating')}`;
  // Search placeholder
  const searchEl = document.getElementById('shotSearch') as HTMLInputElement | null;
  if (searchEl) searchEl.placeholder = t('search_placeholder');
  // Sync time — only replace if it shows the "no sync" sentinel
  const stEl = document.getElementById('syncTime');
  if (stEl) {
    const allNoSync = Object.values(TRANSLATIONS).map(tr => (tr as Translations | undefined)?.no_sync);
    allNoSync.push(NO_SYNC_HTML);
    const current = stEl.textContent;
    if (current !== null && allNoSync.includes(current)) stEl.textContent = t('no_sync');
  }
  // Keep the settings language dropdown in step with the active language
  const langSelect = document.getElementById('settingsLang') as HTMLSelectElement | null;
  if (langSelect) langSelect.value = S.currentLang;
  // data-i18n elements
  document.querySelectorAll<HTMLElement>('[data-i18n]').forEach(el => {
    const key = el.dataset.i18n;
    if (key) el.textContent = t(key);
  });
  // #1620: index.html also uses the short data-i18n-ph form for placeholders.
  document.querySelectorAll<HTMLInputElement | HTMLTextAreaElement>('[data-i18n-placeholder], [data-i18n-ph]').forEach(el => {
    const key = el.dataset.i18nPlaceholder ?? el.dataset.i18nPh;
    if (key) el.placeholder = t(key);
  });
  document.querySelectorAll<HTMLElement>('[data-i18n-title]').forEach(el => {
    const key = el.dataset.i18nTitle;
    if (key) el.title = t(key);
  });
  // #1514: same treatment for aria-label. An icon-only button (the fixed
  // Settings gear) has no text node for the data-i18n scan to localize, so
  // its only accessible name would otherwise stay hard-coded German.
  document.querySelectorAll<HTMLElement>('[data-i18n-aria-label]').forEach(el => {
    const key = el.dataset.i18nAriaLabel;
    if (key) el.setAttribute('aria-label', t(key));
  });
  document.querySelectorAll<HTMLElement>('[data-i18n-html]').forEach(el => {
    const key = el.dataset.i18nHtml;
    if (key) el.innerHTML = tHtml(key);
  });
  // #1619: the rating buttons need a parameterised "n of 5" label, which
  // data-i18n-aria-label cannot build (it calls t() without arguments).
  document.querySelectorAll<HTMLElement>('#starRating .star').forEach(el => {
    const n = Number(el.dataset.val);
    if (Number.isFinite(n)) el.setAttribute('aria-label', t('ann_rating_star', n));
  });
  // The easter-egg close button's aria-label is set by id (#1499); it
  // predates data-i18n-aria-label and its text node is the × glyph.
  const easterEggCloseBtn = document.getElementById('easterEggPanelCloseBtn');
  if (easterEggCloseBtn) easterEggCloseBtn.setAttribute('aria-label', t('easter_egg_close'));
  // Keep <html lang> in sync so browsers don't treat an English UI as German
  // and offer/auto-apply page translation (#1499); kiosk.ts does the same.
  document.documentElement.lang = S.currentLang;
}
