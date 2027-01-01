import type { Chart, ChartType, Plugin } from 'chart.js';
import en from './i18n/en.js';
import { themeColor } from './utils.js';

// The corsair crosshair plugin stashes its transient {x,y,draw} state directly
// on the chart instance, which Chart.js's own type has no member for.
declare module 'chart.js' {
  interface Chart {
    corsair?: { x?: number; y?: number; draw?: boolean };
  }
}

export const LOCALE_MAP: Record<string, string> = { de: 'de-DE', en: 'en-US', it: 'it-IT', fr: 'fr-FR', es: 'es-ES', nl: 'nl-NL', pt: 'pt-BR' };

// The dictionaries loaded so far. English is bundled as t()'s fallback; every
// other language is its own chunk, fetched by loadLanguage() when it is used.
export const TRANSLATIONS: Record<string, unknown> = { en };

const LANGUAGE_LOADERS: Record<string, () => Promise<{ default: unknown }>> = {
  de: () => import('./i18n/de.js'),
  it: () => import('./i18n/it.js'),
  fr: () => import('./i18n/fr.js'),
  es: () => import('./i18n/es.js'),
  nl: () => import('./i18n/nl.js'),
  pt: () => import('./i18n/pt.js'),
};

// Makes a language's dictionary available to t(). Resolves to false, leaving
// the UI in English, for an unknown language or a failed download.
export async function loadLanguage(lang: string): Promise<boolean> {
  if (Object.prototype.hasOwnProperty.call(TRANSLATIONS, lang)) return true;
  if (!Object.prototype.hasOwnProperty.call(LANGUAGE_LOADERS, lang)) return false;
  try {
    TRANSLATIONS[lang] = (await LANGUAGE_LOADERS[lang]!()).default;
    return true;
  } catch (e) {
    console.error(`loading language ${lang} failed`, e);
    return false;
  }
}

// Single source of truth for "which BCP-47 locale does Intl/toLocale*()
// get for the active UI language". An unknown language falls back to
// English (never German), matching S.currentLang (state/index.ts) and t()
// (i18n.ts). Since #2232 the UI language picks the words and the browser's
// region the conventions: English UI in a German browser is en-DE, so a
// 24-hour clock and day-first dates. The region is the first one in the
// browser's language list (many browsers list a bare "de" first, #2238),
// else the system locale's, else the likely region of the first browser
// language ("de" -> DE, #2240). Without a usable region, or when Intl does not
// support the combined tag, the LOCALE_MAP entry applies as before.
const localeCache = new Map<string, string>();

export function localeFor(lang: string): string {
  const base = LOCALE_MAP[lang] || LOCALE_MAP.en || 'en-US';
  const browser = browserLanguages();
  const key = `${base}|${browser.join(',')}`;
  let locale = localeCache.get(key);
  if (locale === undefined) {
    locale = withBrowserRegion(base, browser);
    localeCache.set(key, locale);
  }
  return locale;
}

function browserLanguages(): string[] {
  try {
    // navigator.languages is typed non-nullable but older engines omit it.
    const nav: { languages?: readonly string[] } = navigator;
    return [...(nav.languages ?? []), navigator.language];
  } catch {
    return []; // no navigator (tests, workers without one)
  }
}

function regionOf(tag: string): string | undefined {
  try {
    return new Intl.Locale(tag).region;
  } catch {
    return undefined; // an empty or invalid tag
  }
}

function likelyRegionOf(tag: string): string | undefined {
  try {
    return new Intl.Locale(tag).maximize().region;
  } catch {
    return undefined; // an empty or invalid tag
  }
}

function withBrowserRegion(base: string, browser: string[]): string {
  try {
    // The system locale is read only on a cache miss: it is slow to resolve.
    const region = browser.map(regionOf).find(Boolean)
      ?? regionOf(Intl.DateTimeFormat().resolvedOptions().locale)
      ?? browser.map(likelyRegionOf).find(Boolean);
    if (!region) return base;
    const tag = `${new Intl.Locale(base).language}-${region}`;
    return Intl.DateTimeFormat.supportedLocalesOf(tag).length > 0 ? tag : base;
  } catch {
    return base;
  }
}

// ── Coffee origin countries (ISO 3166-1 alpha-2 + numeric for topojson) ───
export const COFFEE_COUNTRIES: { code: string; num: string }[] = [
  { code: 'AO', num: '024' }, { code: 'BI', num: '108' }, { code: 'BO', num: '068' },
  { code: 'BR', num: '076' }, { code: 'CD', num: '180' }, { code: 'CI', num: '384' },
  { code: 'CM', num: '120' }, { code: 'CN', num: '156' }, { code: 'CO', num: '170' },
  { code: 'CR', num: '188' }, { code: 'CU', num: '192' }, { code: 'DO', num: '214' },
  { code: 'EC', num: '218' }, { code: 'ET', num: '231' }, { code: 'GH', num: '288' },
  { code: 'GT', num: '320' }, { code: 'HN', num: '340' }, { code: 'HT', num: '332' },
  { code: 'ID', num: '360' }, { code: 'IN', num: '356' }, { code: 'JM', num: '388' },
  { code: 'KE', num: '404' }, { code: 'KH', num: '116' }, { code: 'LA', num: '418' },
  { code: 'LK', num: '144' }, { code: 'MM', num: '104' }, { code: 'MW', num: '454' },
  { code: 'MX', num: '484' }, { code: 'MZ', num: '508' }, { code: 'NI', num: '558' },
  { code: 'NP', num: '524' }, { code: 'PA', num: '591' }, { code: 'PE', num: '604' },
  { code: 'PG', num: '598' }, { code: 'PH', num: '608' }, { code: 'RW', num: '646' },
  { code: 'SV', num: '222' }, { code: 'TH', num: '764' }, { code: 'TL', num: '626' },
  { code: 'TZ', num: '834' }, { code: 'UG', num: '800' }, { code: 'US', num: '840' },
  { code: 'VE', num: '862' }, { code: 'VN', num: '704' }, { code: 'YE', num: '887' },
  { code: 'ZM', num: '894' }, { code: 'ZW', num: '716' },
];

// Fallback map point per origin country [lon, lat] — used when a bean has no
// geocoded region yet. Hand-picked toward the coffee-growing area rather than
// the capital where it matters (US → Hawaii/Kona, not Washington DC).
export const COUNTRY_CENTROIDS: Record<string, [number, number]> = {
  AO: [17.87, -11.20], BI: [29.92, -3.37],  BO: [-63.59, -16.29], BR: [-51.93, -14.24],
  CD: [21.76, -4.04],  CI: [-5.55, 7.54],   CM: [12.35, 7.37],    CN: [101.5, 24.5],
  CO: [-74.30, 4.57],  CR: [-83.75, 9.75],  CU: [-77.78, 21.52],  DO: [-70.16, 18.74],
  EC: [-78.18, -1.83], ET: [40.49, 9.15],   GH: [-1.02, 7.95],    GT: [-90.23, 15.78],
  HN: [-86.24, 15.20], HT: [-72.29, 18.97], ID: [113.92, -0.79],  IN: [78.96, 20.59],
  JM: [-77.30, 18.11], KE: [37.91, -0.02],  KH: [104.99, 12.57],  LA: [102.50, 19.86],
  LK: [80.77, 7.87],   MM: [95.96, 21.91],  MW: [34.30, -13.25],  MX: [-96.7, 17.1],
  MZ: [35.53, -18.67], NI: [-85.21, 12.87], NP: [84.12, 28.39],   PA: [-80.78, 8.54],
  PE: [-75.02, -9.19], PG: [143.96, -6.31], PH: [121.77, 12.88],  RW: [29.87, -1.94],
  SV: [-88.90, 13.79], TH: [100.99, 15.87], TL: [125.73, -8.87],  TZ: [34.89, -6.37],
  UG: [32.29, 1.37],   US: [-155.5, 19.6],  VE: [-66.59, 6.42],   VN: [108.28, 14.06],
  YE: [48.52, 15.55],  ZM: [27.85, -13.13], ZW: [29.15, -19.02],
};

// ── Home countries (ISO alpha-2 → topojson numeric id) ────────────────────
// The country the user brews in, resolved from the browser locale (#1467):
// routes on the world map run from each origin to this home point. Kept
// separate from COFFEE_COUNTRIES (that list is origins only) and small on
// purpose — an unknown home simply means the map draws no routes.
export const HOME_COUNTRY_NUM: Record<string, string> = {
  DE: '276', AT: '040', CH: '756', NL: '528', BE: '056', FR: '250', IT: '380',
  ES: '724', GB: '826', US: '840', CA: '124', AU: '036', PL: '616', SE: '752',
  DK: '208', NO: '578', FI: '246', IE: '372', PT: '620', CZ: '203',
  BR: '076',
};

export const VARIETY_SUGGESTIONS: string[] = ['Bourbon', 'Geisha',
  'Typica', 'Caturra', 'Catuai', 'SL28', 'SL34', 'Pacamara', 'Maragogype'];

export const PROCESS_SUGGESTIONS: string[] = ['Washed', 'Natural', 'Honey', 'Anaerobic'];

const _isCountryCode = (c: unknown): c is string => typeof c === 'string' && /^[A-Z]{2}$/.test(c);

export function countryName(code: string | null | undefined, lang?: string): string {
  if (!_isCountryCode(code)) return code || '';
  try { return new Intl.DisplayNames([lang || 'en'], { type: 'region' }).of(code) || code; }
  catch { return code; }
}

// #811: flagEmoji() removed. It assembled a regional-indicator flag from the
// country code at render time, so no source-level emoji scan ever saw it — not
// the one that scoped this issue, and not the one in either card repo, where
// the same helper was removed for the same reasons. It rendered in the OS font
// (a different visual language from every drawn icon beside it), degrades to a
// bare two-letter box on Windows, and is politically loaded for several
// coffee-growing regions in a way a plain country name is not. Every call site
// rendered countryName() immediately after it, so nothing is lost.

// #417 sweep: the `icon` emoji fields these entries used to carry were dead
// data — no consumer ever read MAINT_META[task].icon, since maintenance.ts's
// own taskIconSvg()/TASK_ICON_PATHS (#393) already renders the real stroke-SVG
// task icons. Dropped rather than replaced.
export const MAINT_META: Record<string, { key: string }> = {
  descaling:   { key: 'maint_descaling'   },
  backflush:   { key: 'maint_backflush'   },
  grouphead:   { key: 'maint_grouphead'   },
  gaskets:     { key: 'maint_gaskets'     },
  waterfilter: { key: 'maint_waterfilter' },
  // #1136: the one task with no tile — an app-triggered machine firmware
  // update writes it to the maintenance log, so it only ever needs a
  // display title for the log row.
  firmware_update: { key: 'maint_firmware_update' },
};

// Guided maintenance walkthroughs: i18n keys per step. Tasks without an entry
// have no guide button.
export const GUIDED_MAINT_STEPS: Record<string, string[]> = {
  backflush: ['guided_backflush_1', 'guided_backflush_2', 'guided_backflush_3', 'guided_backflush_4', 'guided_backflush_5'],
  descaling: ['guided_descaling_1', 'guided_descaling_2', 'guided_descaling_3', 'guided_descaling_4', 'guided_descaling_5', 'guided_descaling_6'],
};

// phases[] -> {name, phaseType, t0, t1} ranges for phasePlugin's
// gaggimatePhases option. Shared by the profile editor and shot chart.
export interface GmPhaseInput {
  duration?: number | undefined;
  name?: string | undefined;
  phase?: string | undefined;
}

export interface GmPhaseRange {
  name: string;
  phaseType: string;
  t0: number;
  t1: number;
}

export function buildGmPhaseRanges(phases: GmPhaseInput[] | null | undefined): GmPhaseRange[] {
  const ranges: GmPhaseRange[] = [];
  let t = 0;
  (phases || []).forEach((ph, i) => {
    const dur = ph.duration || 5;
    ranges.push({ name: ph.name || `Phase ${i + 1}`, phaseType: ph.phase || 'brew', t0: t, t1: t + dur });
    t += dur;
  });
  return ranges;
}

// A phase transition recorded in a shot log. `t` is deciseconds, the same unit
// as timeInShot; `reason` is a PHASE_EXIT_REASON_* code from GaggiMate's
// shot_log_format.h (see exitReasonKey).
export interface RecordedPhaseTransition {
  t: number;
  phase: number;
  name?: string;
  reason?: number;
}

// Recorded transitions -> {name, phaseType, t0, t1} ranges in seconds, so a
// shot's phases are shaded from the log's own timings. profileRanges (when
// present) supplies each phase's type by index.
export function buildRecordedGmPhaseRanges(
  transitions: RecordedPhaseTransition[] | null | undefined,
  endSec: number,
  profileRanges?: GmPhaseRange[] | null,
): GmPhaseRange[] {
  const list = transitions || [];
  return list.map((tr, i) => {
    const t0 = tr.t / 10;
    const next = list[i + 1];
    const t1 = next ? next.t / 10 : Math.max(endSec, t0);
    return {
      name: tr.name || `Phase ${tr.phase + 1}`,
      phaseType: profileRanges?.[tr.phase]?.phaseType ?? 'brew',
      t0,
      t1,
    };
  });
}

// PHASE_EXIT_REASON_* code (1..9) -> i18n key, else null.
export function exitReasonKey(code: unknown): string | null {
  return typeof code === 'number' && Number.isInteger(code) && code >= 1 && code <= 9 ? `exit_reason_${code}` : null;
}

// ── Phase background plugin ───────────────────────────────────────────────
// #814: the phase shading draws straight onto the canvas, so it cannot inherit
// anything from CSS. Its label text and divider were fixed light-on-dark values
// (rgba(147,197,253,.9) / rgba(251,191,36,.9) text, rgba(255,255,255,.35)
// divider) which disappeared against a light chart area. The translucent fills
// are fine either way — a 10-13% tint reads as a tint on any ground — so only
// the text and the divider switch.
interface PhaseInk {
  pre: string;
  ext: string;
  divider: string;
}

const PHASE_INK: Record<'dark' | 'light', PhaseInk> = {
  dark:  { pre: 'rgba(147,197,253,0.9)',  ext: 'rgba(251,191,36,0.9)',  divider: 'rgba(255,255,255,0.35)' },
  light: { pre: 'rgba(21,79,138,0.95)',   ext: 'rgba(124,72,4,0.95)',   divider: 'rgba(0,0,0,0.35)' },
};
const _currentInk = (): PhaseInk => PHASE_INK[document.documentElement.dataset.theme === 'light' ? 'light' : 'dark'];

export interface PhasePluginOptions {
  gaggimatePhases?: GmPhaseRange[];
  preinfusion?: number;
  extraction?: number;
}

// #2309: a rotated phase label is one 10 px text line wide. A label whose
// centre sits closer than this to the last drawn label would overlap it.
const PHASE_LABEL_GAP_PX = 14;

export const phasePlugin: Plugin<ChartType, PhasePluginOptions> = {
  id: 'phases',
  beforeDatasetsDraw(chart, _args, opts) {
    const { ctx, chartArea: { top, bottom, left, right } } = chart;
    const x = chart.scales.x;
    if (!x) return;

    // GaggiMate: shade one region per named phase, before the datasets draw.
    const gmPhases = opts?.gaggimatePhases;
    if (gmPhases && Array.isArray(gmPhases) && gmPhases.length > 0) {
      ctx.save();
      for (const ph of gmPhases) {
        const px0 = Math.min(Math.max(x.getPixelForValue(ph.t0), left), right);
        const px1 = Math.min(Math.max(x.getPixelForValue(ph.t1), left), right);
        const w   = px1 - px0;
        if (w <= 0) continue;
        ctx.fillStyle = ph.phaseType === 'preinfusion' ? 'rgba(52,152,219,0.13)' : 'rgba(243,156,18,0.10)';
        ctx.fillRect(px0, top, w, bottom - top);
      }
      ctx.restore();
      return;
    }

    // Gaggiuino: two-region preinfusion/extraction shading.
    if (!opts?.preinfusion) return;
    const ink = _currentInk();
    const extraction = opts.extraction ?? 0;
    const preEnd   = Math.min(Math.max(x.getPixelForValue(opts.preinfusion), left), right);
    const totalEnd = Math.min(Math.max(x.getPixelForValue(opts.preinfusion + extraction), left), right);

    ctx.save();

    if (preEnd > left) {
      ctx.fillStyle = 'rgba(52,152,219,0.13)';
      ctx.fillRect(left, top, preEnd - left, bottom - top);
    }
    if (totalEnd > preEnd) {
      ctx.fillStyle = 'rgba(243,156,18,0.10)';
      ctx.fillRect(preEnd, top, totalEnd - preEnd, bottom - top);
    }

    ctx.beginPath();
    ctx.strokeStyle = ink.divider;
    ctx.setLineDash([5, 4]);
    ctx.lineWidth = 1.5;
    ctx.moveTo(preEnd, top);
    ctx.lineTo(preEnd, bottom);
    ctx.stroke();

    ctx.setLineDash([]);
    ctx.font = '600 11px Figtree, sans-serif';
    const labelY = top + 34;
    if (preEnd - left > 40) {
      const lbl = window.t ? window.t('phase_preinfusion') : 'Preinfusion';
      const w   = ctx.measureText(lbl).width;
      ctx.fillStyle = 'rgba(52,152,219,0.22)';
      ctx.beginPath(); ctx.roundRect(left + 6, labelY - 12, w + 12, 16, 4); ctx.fill();
      ctx.fillStyle = ink.pre;
      ctx.textAlign = 'left'; ctx.fillText(lbl, left + 12, labelY);
    }
    if (totalEnd - preEnd > 60) {
      const lbl = window.t ? window.t('phase_extraction') : 'Extraktion';
      const w   = ctx.measureText(lbl).width;
      ctx.fillStyle = 'rgba(243,156,18,0.22)';
      ctx.beginPath(); ctx.roundRect(preEnd + 6, labelY - 12, w + 12, 16, 4); ctx.fill();
      ctx.fillStyle = ink.ext;
      ctx.textAlign = 'left'; ctx.fillText(lbl, preEnd + 12, labelY);
    }

    ctx.restore();
  },
  afterDatasetsDraw(chart, _args, opts) {
    const gmPhases = opts?.gaggimatePhases;
    if (!gmPhases || !Array.isArray(gmPhases) || gmPhases.length === 0) return;

    const { ctx, chartArea: { top, bottom, left, right } } = chart;
    const x = chart.scales.x;
    if (!x) return;
    const ink = _currentInk();

    // Dividers + labels, drawn after the lines so they sit on top.
    ctx.save();
    ctx.font = '600 10px Figtree, sans-serif';

    // #2309: short phases would stack their labels on top of each other.
    // Left to right, a label too close to the last drawn one is skipped;
    // its divider and shading stay, and the tooltip names the phase.
    let lastLabelX = -Infinity;
    for (const [i, ph] of gmPhases.entries()) {
      const px0 = Math.min(Math.max(x.getPixelForValue(ph.t0), left), right);
      const px1 = Math.min(Math.max(x.getPixelForValue(ph.t1), left), right);
      const w   = px1 - px0;
      if (w <= 0) continue;

      const isPreinf = ph.phaseType === 'preinfusion';

      if (i > 0) {
        ctx.beginPath();
        ctx.strokeStyle = ink.divider;
        ctx.setLineDash([5, 4]);
        ctx.lineWidth = 1;
        ctx.moveTo(px0, top);
        ctx.lineTo(px0, bottom);
        ctx.stroke();
        ctx.setLineDash([]);
      }

      // Rotated label fits narrower columns than a horizontal pill would.
      const labelX = px0 + Math.min(10, w / 2);
      if (w > 10 && ph.name && labelX - lastLabelX >= PHASE_LABEL_GAP_PX) {
        // #2430: a name is drawn whole or not at all; a cut name ("Pre-infu")
        // reads wrong. The tooltip still names a skipped phase.
        const text = ph.name;
        const textWidth = ctx.measureText(text).width;
        if (textWidth <= bottom - top - 16) {
          ctx.save();
          // Anchor `textWidth` below the top edge, text grows upward from
          // there (rotate(-90) convention) — keeps it flush against the top.
          ctx.translate(labelX, top + 8 + textWidth);
          ctx.rotate(-Math.PI / 2);
          ctx.textAlign = 'left';
          ctx.textBaseline = 'middle';
          ctx.fillStyle = isPreinf ? ink.pre : ink.ext;
          ctx.fillText(text, 0, 0);
          ctx.restore();
          lastLabelX = labelX;
        }
      }
    }

    ctx.restore();
  }
};

// ── Mobile: clear tooltip + crosshair on touchend ─────────────────────────
// #1615: the shot chart's canvas is reused for every rebuild, so one listener
// per canvas reads whichever chart is current at touch time. Adding one per
// build piled up listeners whose closures kept every destroyed chart alive.
// A destroyed chart (Chart.js nulls its canvas) is skipped until the next
// build registers its replacement.
const _touchEndChart = new WeakMap<HTMLCanvasElement, Chart>();
export function clearChartOnTouchEnd(chart: Chart): void {
  const canvas = chart.canvas;
  const wired = _touchEndChart.has(canvas);
  _touchEndChart.set(canvas, chart);
  if (wired) return;
  canvas.addEventListener('touchend', () => {
    const current = _touchEndChart.get(canvas);
    if (!current?.canvas) return;
    if (current.corsair) current.corsair = { draw: false };
    current.tooltip?.setActiveElements([], { x: 0, y: 0 });
    current.update('none');
  }, { passive: true });
}

// ── Corsair crosshair ─────────────────────────────────────────────────────
interface CorsairOptions {
  width: number;
  color: string;
  dash: number[];
}

// #1618: the crosshair used to be a fixed white, which disappears on the
// light theme's near-white chart surface. themeColor() (utils.ts) resolves it
// from the live theme at draw time, so a theme switch is picked up by the next
// render.
export const corsairPlugin: Plugin<ChartType, CorsairOptions> = {
  id: 'corsair',
  defaults: { width: 1, color: '', dash: [4,4] },
  afterInit:  c => { c.corsair = { x: 0, y: 0 }; },
  // #1618: Chart.js renders after afterEvent itself. Asking for that render
  // (args.changed) replaces the extra draw() that painted the chart a second
  // time on every pointer move.
  afterEvent: (c, args) => {
    c.corsair = { x: args.event.x ?? 0, y: args.event.y ?? 0, draw: args.inChartArea };
    args.changed = true;
  },
  beforeDatasetsDraw: (c, _a, opts) => {
    if (!c.corsair) return;
    const { ctx } = c;
    const { top, bottom } = c.chartArea;
    const { x = 0, draw } = c.corsair;
    if (!draw) return;
    ctx.save();
    ctx.beginPath();
    ctx.lineWidth = opts.width;
    ctx.strokeStyle = opts.color || themeColor('--gray-500', 'rgba(255,255,255,0.35)');
    ctx.setLineDash(opts.dash);
    ctx.moveTo(x, bottom); ctx.lineTo(x, top); ctx.stroke();
    ctx.restore();
  }
};
