import type { Chart } from 'chart.js';
import type { RecordedPhaseTransition } from './constants.js';
import { safeLocalStorage } from './storage.js';
import { isBeanMix } from './shared/bean-mix.js';
import type { BeanMixPartInput } from './shared/bean-mix.js';

// #1547: this module holds pure helpers and renders no <input>/<select>/<textarea>,
// so there is no form field here to give an accessible name.

// ── Link targets ──────────────────────────────────────────────────────────
// #1408: safeHttpUrl returns u only when it parses as an absolute http(s)
// URL, so a stored javascript:/data: value renders as plain text, never as a
// clickable link. #1626: every href built from stored or fetched data goes
// through it.
export function safeHttpUrl(u: string | null | undefined): string | null {
  if (!u) return null;
  try {
    const parsed = new URL(u);
    if (parsed.protocol === 'http:' || parsed.protocol === 'https:') return u;
  } catch { /* not a URL */ }
  return null;
}

// ── HTML escaping (XSS prevention) ───────────────────────────────────────
// Branded marker for a string known to be safe to interpolate into markup
// (either escaped by esc() or authored as trusted HTML). A plain string is
// not assignable to it, so the only producers are esc() and html() below.
export type Html = string & { readonly __html: unique symbol };

export function esc(str: string | number | bigint | boolean | null | undefined): Html {
  if (str == null) return '' as Html;
  return String(str)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;') as Html;
}

// Trusted-markup template tag. Every interpolated value must already be an
// `Html`, so the tag never escapes anything itself. The seam for migrating
// innerHTML call sites (#1104) onto a typed builder.
export function html(strings: TemplateStringsArray, ...values: Html[]): Html {
  let out = strings[0] ?? '';
  for (let i = 0; i < values.length; i++) out += (values[i] ?? '') + (strings[i + 1] ?? '');
  return out as Html;
}

// Concatenation of Html parts is itself Html (Array.join returns a plain string).
export function joinHtml(parts: readonly Html[]): Html {
  return parts.join('') as Html; // every part is already Html
}

// ── Roast freshness ───────────────────────────────────────────────────────
// Roast dates appear in two formats across the app: DD.MM.YYYY (bean form,
// TT.MM.JJJJ placeholder) and YYYY-MM-DD (ISO, bags & imports). Returns the
// bean's age in whole local calendar days, or null when unparseable /
// implausible (>2 years) / in the future.
//
// Whole local calendar days (i.e. rounded down from local midnight of the
// roast day) is the one plain-age rule for every browser path: the bean card
// badge, the shelf sort, the shot badge and the degassing tracker. Counting
// calendar dates rather than elapsed milliseconds keeps a daylight-saving
// switch from taking a day off. The Go twin (go/internal/library/bean_age.go,
// RoastAgeDays) and the shared parity fixture
// (test/fixtures/bean-age-parity.json) must change together with this.
export function roastAgeDays(str: string | null | undefined, nowMs: number = Date.now()): number | null {
  const d = parseRoastDate(str);
  if (!d) return null;
  const at = new Date(nowMs);
  const days = Math.round(
    (Date.UTC(at.getFullYear(), at.getMonth(), at.getDate())
      - Date.UTC(d.getFullYear(), d.getMonth(), d.getDate())) / 86400000,
  );
  return days >= 0 && days <= 730 ? days : null;
}

// ── Date-input helpers (#473) ────────────────────────────────────────────
// Native <input type="date"> always reads/writes ISO YYYY-MM-DD via .value
// (roastAgeDays above already parses that alongside the legacy DD.MM.YYYY
// text-field format, so no backend change was needed for existing fields).
// This normalizes either stored format into the YYYY-MM-DD a date input
// needs to pre-fill correctly when opening an edit form; returns '' (an
// empty, unset date input) when the string doesn't parse.
export function toIsoDateInput(str: string | null | undefined): string {
  if (!str || typeof str !== 'string') return '';
  const s = str.trim();
  let m = s.match(/^(\d{4})-(\d{2})-(\d{2})/);
  if (m) {
    const [, yy = '', mm = '', dd = ''] = m;
    return `${yy}-${mm}-${dd}`;
  }
  m = s.match(/^(\d{1,2})[.\-/](\d{1,2})[.\-/](\d{2,4})$/);
  if (m) {
    const [, dd = '', mm = '', yy = ''] = m;
    const y = yy.length === 2 ? 2000 + parseInt(yy) : parseInt(yy);
    return `${y}-${mm.padStart(2, '0')}-${dd.padStart(2, '0')}`;
  }
  return '';
}

// A Date's calendar day as YYYY-MM-DD in local time (not UTC —
// Date#toISOString() would roll over a day early/late depending on the
// user's timezone).
export function localDateKey(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

// The same key in UTC. Kept separate on purpose: analytics steps over serial
// UTC day numbers, so its synthetic dates must not shift with the local zone.
export function utcDateKey(d: Date): string {
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, '0')}-${String(d.getUTCDate()).padStart(2, '0')}`;
}

// A Date's local calendar month as YYYY-MM (the sidebar's month-group keys).
export function localMonthKey(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
}

// A timestamp's date as YYYY-MM-DD in local time.
export function localIsoDate(ms: number): string {
  return localDateKey(new Date(ms));
}

// Today's local date — used as both the default value and the `max` of
// freeze-date-style pickers that shouldn't accept a future date.
export function todayIsoDate(nowMs: number = Date.now()): string {
  return localIsoDate(nowMs);
}

// A YYYY-MM-DD date-input value as the epoch ms of local midnight (not UTC —
// `new Date('2026-10-12')` parses as UTC midnight and lands on the previous
// day for users east of UTC). Returns NaN for an empty/invalid value.
export function localMidnightMs(isoDate: string): number {
  const m = isoDate.match(/^(\d{4})-(\d{2})-(\d{2})$/);
  if (!m) return NaN;
  const [, yy = '', mm = '', dd = ''] = m;
  return new Date(parseInt(yy), parseInt(mm) - 1, parseInt(dd)).getTime();
}

// Parses a date-input's YYYY-MM-DD value into a local-noon epoch ms
// timestamp (noon, not midnight, sidesteps DST-transition edge cases where
// local midnight doesn't exist or is ambiguous) — used wherever a picked
// date needs to become the epoch-ms timestamp the backend stores (e.g.
// frozenAt). Returns null for an empty/invalid value.
export function isoDateInputToMs(value: string | null | undefined): number | null {
  const m = typeof value === 'string' && value.match(/^(\d{4})-(\d{2})-(\d{2})$/);
  if (!m) return null;
  const [, yy = '', mm = '', dd = ''] = m;
  const d = new Date(parseInt(yy), parseInt(mm) - 1, parseInt(dd), 12, 0, 0);
  return isNaN(d.getTime()) ? null : d.getTime();
}

// One source for the freshness bands: the shot badge, the annotation panel's
// degassing tracker and the bean cards all read these windows instead of
// carrying their own copies of the same numbers (#1835, #1977). The values live
// in the server-synced ui-prefs store, so they follow the user across devices
// and ride along in backup/restore.
//
// #1977 adds two layers on top of the one global set:
//   - a bean's roast level picks a per-level window (`bean_freshness_<level>`),
//     falling back to a built-in suggestion when the user has not customised it;
//   - an optional per-bean "best for use" from/until overrides the peak band,
//     keeping the level's degassing/fading bounds around it.
// Resolution order in the UI is always: per-bean override → roast level → global.
export interface FreshnessWindows {
  /** Days below this still count as degassing. */
  degasUntil: number;
  /** Days from this on are past degassing ("almost"). */
  peakFrom: number;
  /** Last day that still counts as peak. */
  peakUntil: number;
  /** Last day that still counts as fading; beyond it the beans are old. */
  fadingUntil: number;
}

export type RoastLevel = 'light' | 'medium-light' | 'medium' | 'medium-dark' | 'dark';

export const ROAST_LEVELS: readonly RoastLevel[] = ['light', 'medium-light', 'medium', 'medium-dark', 'dark'];

export const DEFAULT_FRESHNESS_WINDOWS: FreshnessWindows = {
  degasUntil: 4,
  peakFrom: 7,
  peakUntil: 21,
  fadingUntil: 35,
};

// Suggested windows per roast level (degassing until / peak from / peak until /
// fading until). Only the direction is well established: darker roasts are more
// porous and release CO2 faster, so each step down this list starts its peak
// earlier and ends it sooner. The exact days are a cautious starting point, not
// a measurement — the #1977 discussion put a dark roast's peak at roughly days
// 4-7, but a bag that young still tastes gassy to many, so every suggestion
// opens the peak later than that and the Settings card lets each level be
// tuned. Beans without a roast level never see these values.
export const DEFAULT_LEVEL_FRESHNESS_WINDOWS: Record<RoastLevel, FreshnessWindows> = {
  // Densest bean, slowest CO2 release and the longest opening.
  'light':        { degasUntil: 14, peakFrom: 21, peakUntil: 45, fadingUntil: 70 },
  // One step quicker than light, still weeks of peak.
  'medium-light': { degasUntil: 10, peakFrom: 17, peakUntil: 38, fadingUntil: 58 },
  // The balanced middle of the scale.
  'medium':       { degasUntil: 8,  peakFrom: 13, peakUntil: 30, fadingUntil: 48 },
  // More porous: settles visibly sooner than medium.
  'medium-dark':  { degasUntil: 6,  peakFrom: 10, peakUntil: 24, fadingUntil: 38 },
  // Fastest degassing, but still not "past peak" in the first week.
  'dark':         { degasUntil: 5,  peakFrom: 8,  peakUntil: 18, fadingUntil: 30 },
};

// One ui-pref key per level. uiprefs only stores flat objects (no nesting), so
// the per-level sets sit beside `bean_freshness` rather than inside it.
export const LEVEL_FRESHNESS_PREF: Record<RoastLevel, string> = {
  'light':        'bean_freshness_light',
  'medium-light': 'bean_freshness_medium_light',
  'medium':       'bean_freshness_medium',
  'medium-dark':  'bean_freshness_medium_dark',
  'dark':         'bean_freshness_dark',
};

/** The optional per-bean "best for use" window (days since roast). */
export interface FreshnessOverride {
  from: number;
  until: number;
}

// Mirror of ui-prefs.ts's STORAGE_KEY. utils.ts cannot import getUiPref()
// directly: constants.ts imports this module and ui-prefs.ts reaches
// state/index.ts, which reads TRANSLATIONS at module-eval time — the resulting
// cycle throws a ReferenceError in every entry point that starts at
// constants.ts. The localStorage cache is written on every setUiPref() and
// every server merge, so reading it here sees the same values.
const UI_PREFS_STORAGE_KEY = 'glp_ui_prefs';
const MAX_FRESHNESS_DAY = 365;

let _prefsCacheRaw: string | null = null;
let _prefsCache: Record<string, unknown> | null = null;

/** Reads one key from the cached ui-prefs object (see the cycle note above). */
function _readUiPref(key: string): unknown {
  const raw = safeLocalStorage.getItem(UI_PREFS_STORAGE_KEY);
  if (raw !== _prefsCacheRaw) {
    _prefsCacheRaw = raw;
    _prefsCache = null;
    if (raw) {
      try {
        const parsed = JSON.parse(raw) as unknown;
        if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
          _prefsCache = parsed as Record<string, unknown>;
        }
      } catch {
        // A corrupt cache reads as "unset".
      }
    }
  }
  return _prefsCache?.[key];
}

// A window bound is a whole number of days, within a range no real roast can
// exceed. Anything else (a string, a negative, a fraction) makes the whole
// stored set untrustworthy.
function _isWindowDay(v: unknown): v is number {
  return typeof v === 'number' && Number.isInteger(v) && v >= 0 && v <= MAX_FRESHNESS_DAY;
}

/**
 * Validates one stored window set. A missing, partial, non-numeric or
 * non-ascending set is rejected as a whole — a half-applied set would silently
 * shift bands the user never touched.
 */
function _validWindows(raw: unknown): FreshnessWindows | null {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return null;
  const { degasUntil, peakFrom, peakUntil, fadingUntil } = raw as Record<string, unknown>;
  if (!_isWindowDay(degasUntil) || !_isWindowDay(peakFrom) || !_isWindowDay(peakUntil) || !_isWindowDay(fadingUntil)) {
    return null;
  }
  if (!(degasUntil < peakFrom && peakFrom < peakUntil && peakUntil < fadingUntil)) return null;
  return { degasUntil, peakFrom, peakUntil, fadingUntil };
}

/**
 * The configured freshness windows for a roast level, or the global set when no
 * level is given. A level the user has customised uses that set; otherwise the
 * level's built-in suggestion applies (the global set stays the fallback for
 * beans without a level).
 */
/** Normalises a stored/API roast level to a known level, or null. */
export function normalizeRoastLevel(level?: string | null): RoastLevel | null {
  return level && (ROAST_LEVELS as readonly string[]).includes(level) ? level as RoastLevel : null;
}

export function freshnessWindows(level?: string | null): FreshnessWindows {
  const known = normalizeRoastLevel(level);
  if (known) {
    return _validWindows(_readUiPref(LEVEL_FRESHNESS_PREF[known])) ?? { ...DEFAULT_LEVEL_FRESHNESS_WINDOWS[known] };
  }
  return _validWindows(_readUiPref('bean_freshness')) ?? { ...DEFAULT_FRESHNESS_WINDOWS };
}

export type FreshnessSource = 'custom' | 'level' | 'global';

export interface ResolvedFreshnessWindows {
  windows: FreshnessWindows;
  /** Which layer supplied the set, so the tooltip can name it. */
  source: FreshnessSource;
  level: RoastLevel | null;
}

/** Whether an override is a usable peak window (whole days, ascending). */
export function isValidFreshnessOverride(override: FreshnessOverride | null | undefined): override is FreshnessOverride {
  return !!override
    && Number.isInteger(override.from) && Number.isInteger(override.until)
    && override.from >= 1 && override.until <= MAX_FRESHNESS_DAY
    && override.from < override.until;
}

/**
 * Resolves the windows the UI should use: a valid per-bean override wins,
 * otherwise the bean's roast level, otherwise the global set. An override only
 * replaces the peak band; the level's degassing and fading bounds are kept,
 * clamped so the resulting set stays ordered.
 */
export function resolveFreshnessWindows(
  level?: string | null,
  override?: FreshnessOverride | null,
): ResolvedFreshnessWindows {
  const resolvedLevel = normalizeRoastLevel(level);
  const base = freshnessWindows(resolvedLevel);
  if (!isValidFreshnessOverride(override)) {
    return { windows: base, source: resolvedLevel ? 'level' : 'global', level: resolvedLevel };
  }
  const peakFrom = override.from;
  const peakUntil = override.until;
  const degasUntil = Math.max(0, Math.min(base.degasUntil, peakFrom - 1));
  const fadingUntil = Math.max(peakUntil, Math.min(MAX_FRESHNESS_DAY, Math.max(base.fadingUntil, peakUntil + 1)));
  return { windows: { degasUntil, peakFrom, peakUntil, fadingUntil }, source: 'custom', level: resolvedLevel };
}

/** Reads an override pair off a bean, or null when it is not fully set. */
export function freshnessOverrideFrom(
  bean: { bestFromDays?: number | null; bestUntilDays?: number | null } | null | undefined,
): FreshnessOverride | null {
  const from = bean?.bestFromDays;
  const until = bean?.bestUntilDays;
  if (typeof from !== 'number' || typeof until !== 'number') return null;
  return { from, until };
}

export interface BestForUseParse {
  /** Both fields parse (or both are empty); false means show the error. */
  ok: boolean;
  from: number | null;
  until: number | null;
}

/**
 * Parses the bean form's optional "best for use" from/until inputs (#1977).
 * Empty/empty means "no override". Any other combination must be whole days
 * 1..365 with from < until; a partial or inverted pair is rejected as a whole.
 */
export function parseBestForUseDays(fromRaw: string, untilRaw: string): BestForUseParse {
  const from = fromRaw.trim();
  const until = untilRaw.trim();
  if (!from && !until) return { ok: true, from: null, until: null };
  if (!/^\d+$/.test(from) || !/^\d+$/.test(until)) return { ok: false, from: null, until: null };
  const f = Number(from);
  const u = Number(until);
  if (f < 1 || u > MAX_FRESHNESS_DAY || f >= u) return { ok: false, from: null, until: null };
  return { ok: true, from: f, until: u };
}

/** i18n key naming where a resolved window came from, or null for the global set. */
export function freshnessSourceLabelKey(resolved: ResolvedFreshnessWindows): string | null {
  if (resolved.source === 'custom') return 'freshness_source_custom';
  if (resolved.source === 'level' && resolved.level) return `roast_level_${resolved.level.replace(/-/g, '_')}`;
  return null;
}

export type FreshnessBand = 'degassing' | 'almost' | 'peak' | 'fading' | 'old';

/** Band a roast age falls in for an already-resolved window set. */
function _freshnessBand(days: number | null | undefined, w: FreshnessWindows): FreshnessBand | null {
  if (days == null) return null;
  if (days < w.degasUntil) return 'degassing';
  if (days < w.peakFrom)   return 'almost';
  if (days <= w.peakUntil) return 'peak';
  if (days <= w.fadingUntil) return 'fading';
  return 'old';
}

export interface BeanFreshness extends ResolvedFreshnessWindows {
  /** Band for the given age, or null when there is no age to judge. */
  state: FreshnessBand | null;
}

/**
 * The one freshness read (#1977): resolves the windows and the band from the
 * same level/override pair, so a badge plus its tooltip never resolve twice.
 */
export function resolveFreshness(
  days: number | null | undefined,
  level?: string | null,
  override?: FreshnessOverride | null,
): BeanFreshness {
  const resolved = resolveFreshnessWindows(level, override);
  return { ...resolved, state: _freshnessBand(days, resolved.windows) };
}

/** Freshness band for a roast age in days, using the resolved windows. */
export function freshnessState(
  days: number | null | undefined,
  level?: string | null,
  override?: FreshnessOverride | null,
): FreshnessBand | null {
  return resolveFreshness(days, level, override).state;
}

// ── Frozen portions (freeze/thaw) ────────────────────────────────────────
// #477: an earlier version discounted the bag's own freshness badge by the
// total time ANY portion spent frozen — but that badge represents the whole
// bag, including coffee that was never frozen and keeps aging normally.
// Freezing 20 of 500g doesn't pause the other 480g's clock, so the bag-level
// badge must always use plain roastAgeDays(), never an offset one.
//
// A frozen portion's OWN effective age is tracked separately here instead:
// full calendar age up to frozenAt, frozen time at FROZEN_AGE_FACTOR (so 20
// frozen days count as one), then normal ageing after a thaw (#1953). Rounding
// happens once, at the end, and only by flooring.
export const FROZEN_AGE_FACTOR = 0.05;

export function frozenPortionAgeDays(
  roastDateStr: string | null | undefined,
  portion: { frozenAt: number; thawedAt?: number } | null | undefined,
  nowMs: number = Date.now(),
): number | null {
  if (!portion || !(portion.frozenAt > 0)) return null;
  if (nowMs < portion.frozenAt) return roastAgeDays(roastDateStr, nowMs);
  const ageAtFreeze = roastAgeDays(roastDateStr, portion.frozenAt);
  if (ageAtFreeze == null) return null;
  const thawedAt = portion.thawedAt ?? 0;
  const frozenEnd = thawedAt > portion.frozenAt ? Math.min(thawedAt, nowMs) : nowMs;
  const elapsedMs = (frozenEnd - portion.frozenAt) * FROZEN_AGE_FACTOR + (nowMs - frozenEnd);
  return ageAtFreeze + Math.floor(elapsedMs / 86400000);
}

// A stock-tracked bean with nothing left shouldn't nag about freshness — the
// badge is only meaningful while there's still coffee to brew. Beans with no
// stock tracking at all (stock_g unset, remaining is null) keep showing it.
export function shouldShowFreshBadge(stock_g: number | null | undefined, remaining: number | null | undefined): boolean {
  return !(stock_g != null && stock_g > 0 && remaining != null && remaining <= 0);
}

// ── Brew ratio ────────────────────────────────────────────────────────────
// "1:2.4" -> 2.4, the bean form's own brewRatio convention. Anything that does
// not match (empty, freeform notes, old data predating the field) yields null
// so callers fall back cleanly. The single brew-ratio parser (#1622) of the
// profile suggestion and the dial-in wizard; it reads like Go's
// parseBrewRatioTarget (go/internal/shots/score.go), which scores the bean
// ratio target.
export function parseBrewRatio(brewRatio: string | number | null | undefined): number | null {
  if (!brewRatio) return null;
  const m = String(brewRatio).match(/^\s*1\s*:\s*(\d+(?:\.\d+)?)\s*$/);
  const captured = m?.[1];
  return captured !== undefined ? parseFloat(captured) : null;
}

// Final weight / annotated dose; null when either side is missing or absurd.
export function calcBrewRatio(
  shot: { annotation?: { dose?: string | number | null } | null } | null | undefined,
  data: { weight?: { y: number }[] } | null | undefined,
): number | null {
  const dose = parseFloat(String(shot?.annotation?.dose ?? ''));
  if (!dose || dose < 5 || dose > 30) return null;
  const w = data?.weight;
  const yieldG = w?.length ? w.at(-1)?.y ?? null : null;
  if (!yieldG || yieldG < 5) return null;
  const ratio = yieldG / dose;
  return ratio > 0.5 && ratio < 6 ? ratio : null;
}

// ── Bean identity (#456) ───────────────────────────────────────────────────
// Resolve an annotation to its library bean, preferring the stable beanId
// link over the free-text coffee name — the rule the backend's
// LibraryService.resolveBeanForAnnotation mirrors. This is the single
// implementation; views/shots/utils.ts's exported resolveBeanForAnnotation
// wraps it to default the bean list to the current library. Kept here, in the
// pure helper module (beans are passed in), so calcBeanRating below does not
// pull the state-backed shots utils into the import graph of modules that
// only need utils. When beanId resolves to a bean it is trusted exclusively;
// only an absent, or dangling, beanId falls back to a case-insensitive name
// match (recovering a delete+reimport under the same name, and covering
// annotations that predate beanId).
export function resolveBeanForAnnotation(
  annotation: unknown,
  beans?: unknown,
): { id?: number | null; name?: string | null } | null {
  const ann = annotation as { beanId?: number | null; coffee?: string | null } | null | undefined;
  const list = (Array.isArray(beans) ? beans : []) as { id?: number | null; name?: string | null }[];
  if (ann?.beanId != null) {
    const byId = list.find(b => b.id === ann.beanId);
    if (byId) return byId;
  }
  const name = ann?.coffee;
  if (!name) return null;
  const key = String(name).toLowerCase();
  return list.find(b => String(b.name || '').toLowerCase() === key) || null;
}

// ── Bean rating ───────────────────────────────────────────────────────────
// Average star rating (1-5) across all shots that belong to this bean, joined
// through resolveBeanForAnnotation so a renamed bean (or a reimport under a
// new name) keeps its history: a shot counts when it links to bean.id, and
// only shots that resolve to no bean at all fall back to the name comparison.
// Takes the library bean ({ id, name }); a bare name string is still accepted
// for the name-only path. Returns { avg, count } or null when nothing matches.
export function calcBeanRating(
  bean: { id?: number | null; name?: string | null } | string | null | undefined,
  shots: { annotation?: { coffee?: string | null; beanId?: number | null; rating?: string | null; beanMix?: readonly BeanMixPartInput[] | null | undefined } | null }[] | null | undefined,
  beans?: unknown,
): { avg: number; count: number } | null {
  const beanId = bean && typeof bean === 'object' ? bean.id ?? null : null;
  const name = ((typeof bean === 'string' ? bean : bean?.name) || '').toLowerCase();
  if ((!name && beanId == null) || !Array.isArray(shots)) return null;
  const ratings = shots
    .filter(s => {
      // #1837: a mixed shot has no single bean to rate — it names only its
      // primary part at the top level, which would skew that bean's rating.
      if (isBeanMix(s.annotation)) return false;
      const resolved = resolveBeanForAnnotation(s.annotation, beans);
      if (resolved) return beanId != null && resolved.id === beanId;
      return (s.annotation?.coffee || '').toLowerCase() === name;
    })
    .map(s => parseFloat(s.annotation?.rating ?? ''))
    .filter(r => r >= 1 && r <= 5);
  if (!ratings.length) return null;
  const mean = ratings.reduce((a, b) => a + b, 0) / ratings.length;
  return { avg: Math.round(mean * 10) / 10, count: ratings.length };
}

// ── Share-or-download a file blob ──────────────────────────────────────────
// Plain Blob + <a download> + click() is unreliable on mobile Safari and
// in-app browsers (silently no-ops instead of saving the file). Prefer the
// native Web Share sheet when the platform supports sharing files, falling
// back to the classic anchor-click download otherwise (typically desktop).
//
// fallbackOnError: when navigator.share() itself fails for a reason other
// than the user cancelling (AbortError), default behavior falls back to the
// anchor download so the user still gets their file; pass false to instead
// let the error propagate to the caller (e.g. to show its own alert).
export async function shareOrDownloadBlob(
  blob: Blob,
  filename: string,
  { title, fallbackOnError = true }: { title?: string | undefined; fallbackOnError?: boolean } = {},
): Promise<void> {
  const file = new File([blob], filename, { type: blob.type || 'application/octet-stream' });
  if (navigator.canShare?.({ files: [file] })) {
    try {
      await navigator.share({ files: [file], ...(title !== undefined && { title }) });
      return;
    } catch (e) {
      if ((e as { name?: string } | null)?.name === 'AbortError') return; // user cancelled — respect it, no fallback
      if (!fallbackOnError) throw e;
      // else: fall through to the anchor-download fallback below
    }
  }
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url; a.download = filename; a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

// ── Install-id sync / setup-wizard completed flag (#750) ──────────────────
// glp_setup_wizard_completed lives in the browser, not the app's DB — an HA
// Supervisor-level "uninstall + delete add-on data" wipes /data/glp.db
// server-side but leaves the browser's localStorage untouched, so a user who
// completed the wizard once and later wipes the add-on's data for a genuine
// fresh start never sees it again; the stale flag silently suppresses it
// forever. installId (served on every
// GET /api/status) is a random id generated once per DB file — a mismatch
// against the locally-remembered one means "this isn't the DB this browser
// last saw", so the stale completed flag gets cleared before
// shouldOpenSetupWizard() runs. A normal user whose DB file is untouched
// keeps a stable installId, so this is a no-op for them on every call.
//
// #757: comparison must be unconditional (`stored !== installId`, not
// `stored && stored !== installId`) -- glp_install_id never existed in any
// browser before this feature shipped, so `stored` is always null on the
// very first status poll after deploying it. The old guard treated that as
// "nothing to compare, skip" and just recorded the current installId as the
// new baseline -- a no-op for exactly the case this was built for (a browser
// with an already-stale completed flag from before this fix existed, hitting
// a genuine data wipe). A missing stored value is never equal to a real
// installId string, so the unconditional comparison clears it here too; this
// stays safe for an already-configured install because
// shouldOpenSetupWizard()'s own host check keeps the wizard closed
// regardless of the completed flag once a real host exists.
//
// Lives here rather than in views/setup-wizard.ts so components/status.ts can
// call it from updateStatus() without importing the wizard back: the wizard
// already imports components/machines-settings.ts, which imports
// components/status.ts, so that edge closed an import cycle (#1102).
// views/setup-wizard.ts re-exports it for its existing importers.
export const COMPLETED_KEY = 'glp_setup_wizard_completed';
export const INSTALL_ID_KEY = 'glp_install_id';

export function syncInstallId(installId?: string | null): void {
  if (!installId) return;
  const stored = safeLocalStorage.getItem(INSTALL_ID_KEY);
  if (stored !== installId) safeLocalStorage.removeItem(COMPLETED_KEY);
  safeLocalStorage.setItem(INSTALL_ID_KEY, installId);
}

// ── Math helpers ──────────────────────────────────────────────────────────
export function avg(arr: number[] | null | undefined): number | null {
  if (!arr?.length) return null;
  return arr.reduce((a, b) => a + b, 0) / arr.length;
}

export function avgActive(arr: number[] | null | undefined, t: number = 0.5): number | null {
  if (!arr?.length) return null;
  const active = arr.filter(v => v > t);
  return active.length ? active.reduce((a, b) => a + b, 0) / active.length : arr.at(-1) ?? null;
}

export function max(arr: number[] | null | undefined): number | null {
  if (!arr?.length) return null;
  return arr.reduce((m, v) => v > m ? v : m);
}

export function safeLast(arr: (number | null | undefined)[] | null | undefined): number | null {
  if (!arr?.length) return null;
  for (let i = arr.length - 1; i >= 0; i--) {
    const v = arr[i];
    if (v != null && !isNaN(v)) return v;
  }
  return null;
}

export function stddev(arr: number[] | null | undefined): number | null {
  if (!arr?.length) return null;
  const m = arr.reduce((a, b) => a + b, 0) / arr.length;
  return Math.sqrt(arr.reduce((a, b) => a + (b - m) ** 2, 0) / arr.length);
}

// ── Formatting ────────────────────────────────────────────────────────────
export function fmt(v: number | null | undefined, unit: string = ''): string {
  return v == null ? '-' : `${v.toFixed(1)}${unit}`;
}

export function formatTimeLabel(s: number | null | undefined): string {
  if (s == null || isNaN(s)) return '00:00';
  return `${Math.floor(s / 60).toString().padStart(2, '0')}:${Math.floor(s % 60).toString().padStart(2, '0')}`;
}

// ── Data mapping ──────────────────────────────────────────────────────────
export function mapToXY(
  timeArr: number[] | null | undefined,
  dataArr: (number | null | undefined)[] | null | undefined,
): { x: number; y: number }[] {
  if (!timeArr || !dataArr) return [];
  return timeArr
    .map((t, i) => {
      const v = dataArr[i];
      return { x: t / 10, y: v != null ? v / 10 : null };
    })
    .filter((pt): pt is { x: number; y: number } => pt.y !== null);
}

// mapShotDatapoints(datapoints) -> the XY-series bundle the shot charts and
// metrics read. Split out of views/shots/utils.ts's getShotData (#957) so the
// per-shot curve cache (shot-curves.ts) maps a lazily-fetched datapoints
// object through the exact same shape. Pure; a missing/empty datapoints
// yields all-empty series, never null. Kept in this leaf module (no imports)
// so shot-curves.ts can depend on it without an import cycle.
export interface ShotDatapoints {
  timeInShot?: number[];
  pressure?: number[];
  targetPressure?: number[];
  phaseIndex?: number[];
  pumpFlow?: number[];
  targetPumpFlow?: number[];
  waterPumped?: number[];
  shotWeight?: number[];
  weight?: number[];
  bleScaleConnected?: boolean | null;
  weightFlow?: number[];
  temperature?: number[];
  targetTemperature?: number[];
  phaseTransitions?: RecordedPhaseTransition[] | null;
  finalExitReason?: number | null;
}

export type XYSeries = { x: number; y: number }[];

export interface ShotSeries {
  rawTimes: number[];
  pressure: XYSeries;
  targetPressure: XYSeries;
  flow: XYSeries;
  targetFlow: XYSeries;
  weight: XYSeries;
  weightIsReal: boolean;
  weightFlow: XYSeries;
  temp: XYSeries;
  targetTemp: XYSeries;
}

export function mapShotDatapoints(datapoints: ShotDatapoints | null | undefined): ShotSeries {
  const d = datapoints || {};
  const t = d.timeInShot || [];
  return {
    rawTimes:       t.map(v => v / 10),
    pressure:       mapToXY(t, d.pressure),
    targetPressure: mapToXY(t, d.targetPressure),
    flow:           mapToXY(t, d.pumpFlow),
    targetFlow:     mapToXY(t, d.targetPumpFlow),
    weight:         mapToXY(t, d.shotWeight || d.weight),
    // bleScaleConnected is set by GaggiMate shots: true = real BLE scale weight,
    // false = volumetric estimate. For Gaggiuino shots (no flag), fall back to
    // checking whether shotWeight is present (Gaggiuino only stores shotWeight
    // when a real BLE scale was connected during that shot).
    weightIsReal:   d.bleScaleConnected != null ? d.bleScaleConnected === true : !!(d.shotWeight?.length),
    weightFlow:     mapToXY(t, d.weightFlow),
    temp:           mapToXY(t, d.temperature),
    targetTemp:     mapToXY(t, d.targetTemperature),
  };
}

// ── Phase detection ───────────────────────────────────────────────────────
export function detectPhases(times: number[], pressures: number[]): { preinfusion: number; extraction: number } | null {
  if (!times?.length || pressures?.length < 5) return null;
  const THRESH = 3.5;
  const endIdx = pressures.findIndex((p, i) => (times[i] ?? 0) >= 1 && p >= THRESH);
  if (endIdx <= 0) return null;
  const preinfusion = times[endIdx];
  const lastTime = times[times.length - 1];
  if (preinfusion === undefined || lastTime === undefined) return null;
  if (preinfusion < 1.5) return null;
  return { preinfusion, extraction: lastTime - preinfusion };
}

// ── Channeling detection ──────────────────────────────────────────────────
export function detectChanneling(times: number[], pressures: number[]): boolean {
  if (!times?.length || pressures?.length < 5) return false;
  for (let i = 1; i < pressures.length; i++) {
    const pPrev = pressures[i - 1];
    const pCur = pressures[i];
    const tPrev = times[i - 1];
    const tCur = times[i];
    if (pPrev === undefined || pCur === undefined || tPrev === undefined || tCur === undefined) continue;
    if (pPrev < 5) continue;
    const dt = tCur - tPrev;
    if (dt <= 0 || dt > 3) continue;
    if (pPrev - pCur > 1.5) return true;
  }
  return false;
}

// ── Date helpers ──────────────────────────────────────────────────────────
export function isoToGerman(iso: string | null | undefined): string {
  if (!iso) return '';
  const m = iso.match(/^(\d{4})-(\d{2})-(\d{2})$/);
  if (!m) return iso;
  const [, yy = '', mm = '', dd = ''] = m;
  return `${dd}.${mm}.${yy}`;
}

export type DateForm = 'short' | 'long';

const DATE_FORMS: Record<DateForm, Intl.DateTimeFormatOptions> = {
  short: { day: '2-digit', month: '2-digit', year: 'numeric' },
  long: { day: 'numeric', month: 'long', year: 'numeric' },
};

/** The one date format for display (#1962, docs/DESIGN.md "Dates"). */
export function formatDate(value: number | Date, locale: string, form: DateForm = 'short', withTime = false): string {
  const d = new Date(value);
  const date = d.toLocaleDateString(locale, DATE_FORMS[form]);
  return withTime ? `${date} ${d.toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' })}` : date;
}

/** Locale-aware short date for a Unix-ms timestamp (#1351 coffee-history tiles). */
export function formatDayLabel(ms: number, locale: string): string {
  return formatDate(ms, locale);
}

/** Relative time ("3 hours ago", "yesterday") for display (#2289 moved it here from the machine backups sheet). */
export function relativeTime(ms: number, nowMs: number, locale: string): string {
  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });
  const minutes = Math.round((ms - nowMs) / 60000);
  if (Math.abs(minutes) < 60) return rtf.format(minutes, 'minute');
  const hours = Math.round(minutes / 60);
  if (Math.abs(hours) < 48) return rtf.format(hours, 'hour');
  return rtf.format(Math.round(hours / 24), 'day');
}

export function germanToIso(s: string | null | undefined): string | null {
  if (!s) return null;
  const m = s.match(/^(\d{1,2})\.(\d{1,2})\.(\d{4})$/);
  if (!m) return null;
  const [, dd = '', mm = '', yy = ''] = m;
  return `${yy}-${mm.padStart(2, '0')}-${dd.padStart(2, '0')}`;
}

// One parser for both roast-date formats the app stores and accepts: ISO
// `YYYY-MM-DD...` (bags, imports) or typed DMY `D.M.YY` / `DD.MM.YYYY` with
// `.`, `-` or `/` separators (a two-digit year means 20YY). Returns local
// midnight, or null when the input is empty/unparseable/invalid.
export function parseRoastDate(s: string | null | undefined): Date | null {
  if (!s || typeof s !== 'string') return null;
  const str = s.trim();
  let m = str.match(/^(\d{1,2})[.\-/](\d{1,2})[.\-/](\d{2,4})$/);
  if (m) {
    const [, dd = '', mm = '', yy = ''] = m;
    const y = yy.length === 2 ? 2000 + parseInt(yy) : parseInt(yy);
    const d = new Date(y, parseInt(mm) - 1, parseInt(dd));
    return isNaN(d.getTime()) ? null : d;
  }
  m = str.match(/^(\d{4})-(\d{2})-(\d{2})/);
  if (m) {
    const [, yy = '', mm = '', dd = ''] = m;
    const d = new Date(parseInt(yy), parseInt(mm) - 1, parseInt(dd));
    return isNaN(d.getTime()) ? null : d;
  }
  return null;
}

// ── Day-separator grouping (#412, hybrid grouping #426) ─────────────────
// Buckets a shot list (any order — each shot just needs a `timestamp`, unix
// seconds) into contiguous groups for the sidebar's separator headers. Pure
// function: the "today" reference and all labels/formatters are passed in
// rather than read from Date.now()/i18n, so boundary behavior is testable
// without faking globals.
//
// Grouping tiers:
//   - today / yesterday  -> todayLabel / yesterdayLabel, one bucket each,
//                           tier: 'day'
//   - 2..13 days ago      -> per-day bucket, label = formatRecent(date),
//                            tier: 'day'
//   - 14+ days ago        -> per-MONTH bucket (multiple old days in the same
//                            month merge into one group), label =
//                            formatOlder(date), tier: 'month'
// Letting the caller supply formatRecent/formatOlder keeps this module free
// of locale/i18n knowledge (e.g. LOCALE_MAP + toLocaleDateString).
// The `tier` field (#439) lets the sidebar tell recent day-headers (always
// expanded, non-interactive) apart from month-headers (collapsible
// accordion, restoring pre-#399 behavior) without inferring it from key
// shape/length.
const RECENT_WINDOW_DAYS: number = 14; // today(0) + yesterday(1) + 12 more per-day buckets

export type ShotGroup<T> = { key: string; label: string; tier: 'day' | 'month'; shots: T[] };

export function groupShotsByDay<T extends { timestamp: number }>(
  shots: T[] | null | undefined,
  now: Date,
  todayLabel: string,
  yesterdayLabel: string,
  formatRecent: (date: Date) => string,
  formatOlder: (date: Date) => string,
): ShotGroup<T>[] {
  const startOfDay = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate());

  const today = localDateKey(now);
  const yesterdayDate = new Date(now);
  yesterdayDate.setDate(now.getDate() - 1);
  const yesterday = localDateKey(yesterdayDate);
  const todayStart = startOfDay(now);

  const groups: ShotGroup<T>[] = [];
  let current: ShotGroup<T> | null = null;
  (shots || []).forEach(shot => {
    const d = new Date(shot.timestamp * 1000);
    const dKey = localDateKey(d);
    const daysAgo = Math.round((todayStart.getTime() - startOfDay(d).getTime()) / 86400000);
    const isRecent = daysAgo < RECENT_WINDOW_DAYS;
    const key = isRecent ? dKey : localMonthKey(d);
    if (!current || current.key !== key) {
      const label = dKey === today ? todayLabel
        : dKey === yesterday ? yesterdayLabel
        : isRecent ? formatRecent(d)
        : formatOlder(d);
      current = { key, label, tier: isRecent ? 'day' : 'month', shots: [] };
      groups.push(current);
    }
    current.shots.push(shot);
  });
  return groups;
}

// ── Score helpers ─────────────────────────────────────────────────────────
// #1622: the one five-step score scale, shared by every view and the Go share
// card (card_palette.go). The thresholds live here so nothing else hard-codes
// them: >=88 great, >=75 good, >=60 ok, >=45 low, below bad.
export const SCORE_STEPS = { great: 88, good: 75, ok: 60, low: 45 } as const;

// The same five steps as CSS classes (#1622), so a score is coloured by the
// .score-* rules in style.css instead of a per-view threshold. Kept in
// lockstep with scoreColor() below by reading SCORE_STEPS.
export function scoreClass(n: number): string {
  return n >= SCORE_STEPS.great ? 'score-great'
       : n >= SCORE_STEPS.good  ? 'score-good'
       : n >= SCORE_STEPS.ok    ? 'score-ok'
       : n >= SCORE_STEPS.low   ? 'score-low'
       : 'score-bad';
}

// Returns a CSS custom-property reference so callers stay theme-aware
// (accent/light-dark) instead of a hardcoded hex.
export function scoreColor(sc: number | null | undefined): string {
  if (sc == null) return 'var(--gray-600)';
  return sc >= SCORE_STEPS.great ? 'var(--ok)'
       : sc >= SCORE_STEPS.good  ? 'var(--score-good)'
       : sc >= SCORE_STEPS.ok    ? 'var(--warn)'
       : sc >= SCORE_STEPS.low   ? 'var(--score-low)'
       : 'var(--err)';
}

// Signed delta formatting for the same-profile auto-compare chips (#402):
// "+2", "−0.3 bar", "±0" — a real minus sign (−, U+2212) rather than a
// hyphen, matching how the rest of the app renders negative deltas.
export function formatDelta(value: number | null | undefined, decimals: number = 0, unit: string = ''): string | null {
  if (value == null) return null;
  const rounded = Number(value.toFixed(decimals));
  const sign = rounded > 0 ? '+' : rounded < 0 ? '−' : '±';
  return `${sign}${Math.abs(rounded).toFixed(decimals)}${unit}`;
}

// #814: Chart.js cannot read CSS custom properties — it needs resolved colour
// values at construction time. Every chart in the app was therefore configured
// with hardcoded dark-theme hexes (#e4e4e7 legend, #a1a1aa ticks, #27272a
// grid), which meant charts kept dark chrome on a light page: the legend and
// axis labels measured roughly 1.3:1 against the light background, i.e.
// effectively invisible.
//
// Resolve them from the tokens instead. MUST be called at render time, not at
// module load: the value is whatever the active theme resolves to right now,
// and a value captured at import time would be frozen to whichever theme
// happened to be active when the module first loaded.
export function themeColor(varName: string, fallback: string = ''): string {
  if (typeof getComputedStyle !== 'function' || typeof document === 'undefined') return fallback;
  return getComputedStyle(document.documentElement).getPropertyValue(varName).trim() || fallback;
}

// The three roles every chart needs. Fallbacks are the old dark-theme values,
// so a chart still renders sanely if this is somehow called before the
// stylesheet has applied.
export function chartColors(): { text: string; tick: string; grid: string } {
  return {
    text: themeColor('--gray-200', '#e4e4e7'),  // legend / dataset labels
    tick: themeColor('--gray-500', '#a1a1aa'),  // axis tick labels
    grid: themeColor('--gray-700', '#27272a'),  // grid lines
  };
}

// #814: fired by theme.ts's applyTheme() (and main.ts's setAccentTheme) after
// the theme changes.
// A chart already on screen keeps the colours it was built with, so views
// holding a live Chart instance listen for this and rebuild — without it,
// switching theme in Settings leaves every open chart on the old palette
// until something else happens to re-render it.
export const THEME_CHANGE_EVENT: string = 'glp-theme-change';

export function onThemeChange(handler: EventListener): () => void {
  window.addEventListener(THEME_CHANGE_EVENT, handler);
  return () => window.removeEventListener(THEME_CHANGE_EVENT, handler);
}

// #814: repaints a live Chart.js instance's CHROME (legend, ticks, grid) to the
// current theme. Only touches the three chrome roles — dataset colours are the
// Okabe-Ito series palette and are deliberately theme-independent, so a series
// keeps meaning the same thing in both themes.
//
// Updating in place rather than rebuilding: a rebuild would lose zoom/pan
// state and restart the intro animation on every theme switch, and there is
// nothing about a colour change that requires new geometry.
export function applyChartTheme(chart: Chart): void {
  if (!chart || !chart.options) return;
  const C = chartColors();
  const legend = chart.options.plugins?.legend?.labels;
  if (legend) legend.color = C.text;
  for (const axis of Object.values(chart.options.scales || {})) {
    if (!axis) continue;
    if (axis.ticks) axis.ticks.color = C.tick;
    // Leave grid.color alone where the axis deliberately draws no grid
    // (drawOnChartArea:false) — writing a colour there would be harmless but
    // misleading to read later.
    if (axis.grid && axis.grid.drawOnChartArea !== false) axis.grid.color = C.grid;
  }
  chart.update('none');   // 'none' = no animation; this is a repaint, not a transition
}
