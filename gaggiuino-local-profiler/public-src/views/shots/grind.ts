import { S }                               from '../../state/index.js';
import { esc, html, joinHtml }             from '../../utils.js';
import type { Html }                       from '../../utils.js';
import { calcShotScore }                   from './utils.js';
import type { ShotLike }                   from './utils.js';
import { getRawCurve, getScoreHints }      from '../../shot-curves.js';
import { normalizeGrindToNow }             from '../../grind-zero.js';
import { formatGrind, grindPosition, inGrindRange, prefillGrind, scaleForGrinder, snapGrind } from '../../grind-scale.js';
import type { GrindScale } from '../../grind-scale.js';
import { isBeanMix } from '../../shared/bean-mix.js';
import type { BeanMixPartInput } from '../../shared/bean-mix.js';

interface GrindAnnotation {
  coffee?: string | null;
  beanId?: number | null;
  grinder?: string | null;
  dose?: string | number | null;
  grindSetting?: string | number | null;
  beanMix?: readonly BeanMixPartInput[] | null;
  tasteTag?: string | null;
}

export interface GrindShot extends ShotLike {
  id?: number;
  duration?: number | null;
  profile?: { name?: string | null } | null;
  annotation?: GrindAnnotation | null;
}

interface XYPoint { x: number; y: number }

interface GrindCombo {
  grinder: string;
  grindSetting: string | number;
  avgScore: number;
  shotCount: number;
}

interface GrindBean {
  id?: unknown;
  name?: unknown;
  knownGrindSettings?: { grinder: string; grindSetting: string }[];
}

interface GrindLibrary {
  beans?: GrindBean[];
  grinders?: { name?: unknown; isDefault?: unknown; scale?: unknown }[];
}

// The library's default grinder (#1954), or '' when none is set.
export function defaultGrinderName(library: GrindLibrary | null | undefined): string {
  const name = library?.grinders?.find(g => g.isDefault === true)?.name;
  return typeof name === 'string' ? name.trim() : '';
}

export interface GrindSuggestion {
  grinder: string;
  grindSetting: string | number;
  dose: string | number;
}

// ── Mini chart thumbnail ───────────────────────────────────────────────────

// #957: curves are lazy — callers (index.ts updateView) ensureCurves() for
// every comparable shot before rendering the panel, so the cache read is
// synchronous here; a still-missing curve falls back to the shot's own
// datapoints (synthetic/demo) and finally to the no-data placeholder.
export function _miniShotChart(shot: GrindShot): Html {
  const d  = getRawCurve(shot.id) || shot.datapoints || {};
  const tm = d.timeInShot || [];
  const series = [
    { vals: (d.pressure  || []).map((v, i) => ({ x: (tm[i] ?? NaN) / 10, y: v / 10 })).filter(p => p.y > 0), color: '#60a5fa' },
    { vals: (d.pumpFlow  || []).map((v, i) => ({ x: (tm[i] ?? NaN) / 10, y: v / 10 })).filter(p => p.y >= 0), color: '#fb923c' },
  ].filter(s => s.vals.length >= 3);
  if (!series.length) return html`<div class="comp-thumb-no-data">–</div>`;

  const W = 140, H = 65, pad = 2;
  const allX = series.flatMap(s => s.vals.map(p => p.x));
  const allY = series.flatMap(s => s.vals.map(p => p.y));
  const xMin = Math.min(...allX), xMax = Math.max(...allX) || 1;
  const yMax = Math.max(...allY, 1);

  const px = (x: number): number => pad + ((x - xMin) / (xMax - xMin)) * (W - pad * 2);
  const py = (y: number): number => H - pad - (y / yMax) * (H - pad * 2);

  const polyline = ({ vals, color }: { vals: XYPoint[]; color: string }): Html => {
    const pts = vals.map(p => `${px(p.x).toFixed(1)},${py(p.y).toFixed(1)}`).join(' ');
    return html`<polyline points="${esc(pts)}" fill="none" stroke="${esc(color)}" stroke-width="1.5" stroke-linejoin="round" stroke-linecap="round" opacity=".9"/>`;
  };
  return html`<svg viewBox="0 0 ${esc(W)} ${esc(H)}" preserveAspectRatio="none" style="width:100%;height:${esc(H)}px;display:block">${joinHtml(series.map(polyline))}</svg>`;
}

// ── Grind setting parser ───────────────────────────────────────────────────

// The first number of a free-text setting; grind-scale.ts holds the one parser.
export function _parseGrindNum(s: string | number | null | undefined): number | null {
  return grindPosition(null, s);
}

// #2225: a setting the way the grinder's scale writes it (8.0, 8.2,5, 12E),
// the plain number without a scale.
function _grindLabel(scale: GrindScale | null, v: number): string | number {
  return scale ? formatGrind(scale, v) : v;
}

// ── Taste tags (#1957) ─────────────────────────────────────────────────────

export const TASTE_TAGS = ['sour', 'bitter', 'balanced', 'thin'] as const;
export type TasteTag = typeof TASTE_TAGS[number];

// The chips' i18n keys; three are shared with the Profile Dial-In wizard.
export const TASTE_TAG_LABELS: Record<TasteTag, string> = {
  sour: 'profile_dialin_symptom_sour',
  bitter: 'profile_dialin_symptom_bitter',
  balanced: 'profile_dialin_symptom_balanced',
  thin: 'taste_tag_thin',
};

// An absent or unknown value is no tag: a backup from a newer version may carry
// a tag this one does not know.
export function tasteTagOf(ann: { tasteTag?: unknown } | null | undefined): TasteTag | null {
  const tag = ann?.tasteTag;
  return TASTE_TAGS.find(known => known === tag) ?? null;
}

// #2248: a shot in which nothing was extracted (the score's rule, so a shot
// without a score gets no grind verdict either). The server serves the rule as
// noExtraction with the shot's curve (#2310); the page uses it for its fallback
// text when the server advice has not loaded.
export function shotHasNoExtraction(shot: GrindShot): boolean {
  return getScoreHints(shot.id)?.noExtraction === true;
}

// Normalizes a shot's own recorded setting to today's zero point for the
// best-combo and suggestion helpers below; the grind advice does this on the
// server (#2311).
function _currentGrindNum(grinderName: string | null | undefined, grindSettingStr: string | number | null | undefined, shotTimestampSec: number | undefined): number | null {
  // #2225: a dial setting is read on the grinder's scale, as a position.
  const raw = grindPosition(scaleForGrinder(S.coffeeLibrary?.grinders, grinderName), grindSettingStr);
  return normalizeGrindToNow(S.coffeeLibrary?.grinders, grinderName, raw, shotTimestampSec != null ? shotTimestampSec * 1000 : undefined) ?? null;
}

// ── Best grinder+grind-setting combo per bean (Coffee Library) ────────────
// Unlike the comparative advice (one shot vs. its comparable siblings, which
// the server computes since #2311), this aggregates a bean's *entire* shot
// history, grouped by (grinder, grind setting), to answer "which combo works
// best for this bean overall" — independent of any single shot being viewed.
//
// A combo needs at least MIN_COMBO_SAMPLES shots to be reported: with just
// 1-2 shots a single channeling pour or a bad tamp can make a mediocre combo
// look best, so 3 is the smallest sample that gives a believable average.
const MIN_COMBO_SAMPLES = 3;

export function calcBestGrindCombosForBean(
  beanName: string | null | undefined,
  allShots: GrindShot[] | null | undefined,
  beanId?: number | null,
): GrindCombo[] | null {
  const name = beanName?.trim().toLowerCase();
  if (!name || !Array.isArray(allShots)) return null;

  const scored = allShots.filter(s => {
    const a = s.annotation || {};
    // #1837: a mixed shot's grind says nothing about how THIS bean dials in —
    // only the primary part is named at the top level, so skip it entirely.
    if (isBeanMix(s.annotation)) return false;
    // #456: beanId-first, name fallback — the same rule the server's advice uses.
    const sameBean = beanId != null && a.beanId != null
      ? a.beanId === beanId
      : (a.coffee || '').trim().toLowerCase() === name;
    if (!sameBean) return false;
    if (!a.grinder?.trim()) return false;
    if (_currentGrindNum(a.grinder, a.grindSetting, s.timestamp) === null) return false;
    return calcShotScore(s) !== null;
  });
  if (!scored.length) return null;

  const byCombo: Record<string, { grinder: string; grindSetting: string | number; scores: number[] }> = {};
  scored.forEach(s => {
    const grinder = (s.annotation?.grinder as string).trim();
    const scale    = scaleForGrinder(S.coffeeLibrary?.grinders, grinder);
    const current  = _currentGrindNum(grinder, s.annotation?.grindSetting, s.timestamp) as number;
    if (scale && !inGrindRange(scale, current)) return;
    const grind    = scale ? snapGrind(scale, current) : Math.round(current * 2) / 2;
    const key      = `${grinder.toLowerCase()}${grind}`;
    const combo    = (byCombo[key] ??= { grinder, grindSetting: _grindLabel(scale, grind), scores: [] });
    combo.scores.push(calcShotScore(s) as number);
  });

  const combos = Object.values(byCombo)
    .filter(c => c.scores.length >= MIN_COMBO_SAMPLES)
    .map(c => ({
      grinder:      c.grinder,
      grindSetting: c.grindSetting,
      avgScore:     Math.round(c.scores.reduce((a, b) => a + b, 0) / c.scores.length),
      shotCount:    c.scores.length,
    }))
    .sort((a, b) => b.avgScore - a.avgScore);

  return combos.length ? combos : null;
}

// ── Bean-aware grinder/grind/dose suggestion ───────────────────────────────
// Same priority order as dialin-wizard.ts's _suggestStartGrind (best
// historical combo, then knownGrindSettings), extended with a "last shot
// with this exact bean" fallback for dose — neither memory source above
// tracks dose. Used to prefill the annotation panel per-bean instead of
// blindly copying whatever the literal previous shot used.
//
// `preferMostRecent` (#389) flips grinder/grindSetting priority to the
// bean's most recently annotated shot FIRST, for quickClone's "↩ Letzten"
// prefill — users expect that action to mean "the grind I last used for
// this bean", not "the statistically best-scoring one". Every other caller
// (e.g. the bean-select change handler, which wants the best-known setting
// when picking a new bean) omits this flag and keeps the original priority.
export function suggestGrindDoseForBean(
  beanName: string | null | undefined,
  coffeeLibrary: GrindLibrary | null | undefined,
  allShots: GrindShot[] | null | undefined,
  { preferMostRecent = false, beanId = null }: { preferMostRecent?: boolean; beanId?: number | null } = {},
): GrindSuggestion {
  const name = beanName?.trim();
  if (!name) return { grinder: '', grindSetting: '', dose: '' };

  const bean = beanId != null
    ? coffeeLibrary?.beans?.find(b => b.id === beanId)
    : coffeeLibrary?.beans?.find(b => b.name === name);
  let grinder = '', grindSetting: string | number = '';

  // #456: beanId-first, name fallback — the same rule the server's advice uses.
  const beanShots = [...(allShots || [])]
    .filter(s => {
      const a = s.annotation || {};
      // #1837: never prefill from a mixed shot — the dose/grind it recorded are
      // the mix's, not this bean's on its own.
      if (isBeanMix(s.annotation)) return false;
      return beanId != null && a.beanId != null
        ? a.beanId === beanId
        : (a.coffee || '').trim().toLowerCase() === name.toLowerCase();
    })
    .sort((a, b) => (b.timestamp as number) - (a.timestamp as number));
  const lastForBean = beanShots[0];

  const defaultGrinder = defaultGrinderName(coffeeLibrary);
  const onDefault = (g: string | null | undefined) =>
    (g || '').trim().toLowerCase() === defaultGrinder.toLowerCase();
  // #1954: with a default grinder only its own shots may supply a grind
  // setting — another grinder's numbers are on a different scale.
  const lastGrindShot = defaultGrinder
    ? beanShots.find(s => onDefault(s.annotation?.grinder) && !!s.annotation?.grindSetting)
    : lastForBean;
  const comboShots = defaultGrinder ? allShots?.filter(s => onDefault(s.annotation?.grinder)) : allShots;

  if (preferMostRecent && lastGrindShot?.annotation?.grindSetting) {
    grinder      = lastGrindShot.annotation.grinder      || '';
    grindSetting = lastGrindShot.annotation.grindSetting;
  }

  if (!grindSetting) {
    const combos = calcBestGrindCombosForBean(name, comboShots, beanId);
    const bestCombo = combos?.[0];
    if (bestCombo) {
      grinder = bestCombo.grinder;
      grindSetting = String(bestCombo.grindSetting);
    } else {
      const known = defaultGrinder
        ? bean?.knownGrindSettings?.find(k => onDefault(k.grinder))
        : bean?.knownGrindSettings?.[0];
      if (known) {
        grinder = known.grinder;
        grindSetting = known.grindSetting;
      }
    }
  }

  if (!grinder)      grinder      = lastGrindShot?.annotation?.grinder      || '';
  if (!grindSetting) grindSetting = lastGrindShot?.annotation?.grindSetting || '';
  const dose = lastForBean?.annotation?.dose || '';

  // #1961: a prefill is about to be saved, so on a scaled grinder it must be a
  // valid value; one that cannot be stays empty, as in #1954.
  const finalGrinder = defaultGrinder || grinder;
  const scale = scaleForGrinder(coffeeLibrary?.grinders, finalGrinder);
  return { grinder: finalGrinder, grindSetting: scale ? prefillGrind(scale, grindPosition(scale, grindSetting)) : grindSetting, dose };
}
