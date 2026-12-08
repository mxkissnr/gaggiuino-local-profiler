import { esc, html, joinHtml }             from '../../utils.js';
import type { Html }                       from '../../utils.js';
import type { ShotLike }                   from './utils.js';
import { getRawCurve, getScoreHints }      from '../../shot-curves.js';
import { grindPosition } from '../../grind-scale.js';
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
