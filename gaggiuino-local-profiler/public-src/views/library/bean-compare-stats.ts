// Bean comparison (#2119): the library-bean facts the compare page shows next
// to the served shot figures (#2382): roast age, price per shot, grams left and
// shared aromas, read with the same helpers as the bean sheet. No DOM here.
import { freshnessOverrideFrom, resolveFreshness, roastAgeDays } from '../../utils.js';
import type { FreshnessBand } from '../../utils.js';
import { matchFlavors } from '../../flavor-match.js';
import { classifyBeanBags } from './bags.js';
import type { BeanListRow } from './bean-shared.js';

export type Side = 'a' | 'b';

// The freshness wording the shot annotation uses for a band.
export const FRESHNESS_TEXT_KEYS: Record<FreshnessBand, string> = {
  degassing: 'degas_too_fresh',
  almost: 'degas_almost',
  peak: 'degas_optimal',
  fading: 'degas_aging',
  old: 'degas_old',
};

// Price per shot: the bag's price per gram times the average dose, rounded to
// cents. The bag is the one being drawn from, else the next full one (the bag
// the shelf's stock line describes). Null without a price, a bag weight or a
// dose.
export function pricePerShot(bean: BeanListRow, dose: number | null): number | null {
  const { current, upcoming } = classifyBeanBags(bean);
  const bag = (current ?? upcoming[0] ?? null)?.bg;
  const price = Number(bag?.price_eur);
  const grams = parseFloat(String(bag?.stock_g ?? ''));
  if (!(price > 0) || !(grams > 0) || dose === null || !(dose > 0)) return null;
  return Math.round((price / grams) * dose * 100) / 100;
}

// Roast age of the bag being drawn from (else the bean's roast date) and its
// freshness band, read like the bean sheet's freshness badge.
export function roastAgeOf(bean: BeanListRow): { days: number | null; band: FreshnessBand | null } {
  const { current } = classifyBeanBags(bean);
  const days = roastAgeDays(current?.bg.roastDate || bean.roastDate);
  return { days, band: resolveFreshness(days, bean.roastLevel, freshnessOverrideFrom(bean)).state };
}

// Freshness for the better mark: inside the peak window beats almost ready or
// fading, which beat too fresh or too old. Lower is better.
export function freshnessRank(band: FreshnessBand | null): number | null {
  if (band === null) return null;
  if (band === 'peak') return 0;
  return band === 'almost' || band === 'fading' ? 1 : 2;
}

// One key per aroma: the flavour-wheel node it matches, so "Blueberry" and
// "Blaubeere" are the same aroma; an unmatched aroma by its trimmed,
// lower-cased text.
export function aromaKey(raw: string): string {
  const node = [...matchFlavors([raw]).matched][0];
  return node ?? `text:${raw.trim().toLowerCase()}`;
}

// The aroma keys both beans list.
export function sharedAromaKeys(a: readonly string[] | null | undefined, b: readonly string[] | null | undefined): Set<string> {
  const bKeys = new Set((b ?? []).map(aromaKey));
  return new Set((a ?? []).map(aromaKey).filter(key => bKeys.has(key)));
}

// Which side a row marks as better: null when either value is missing or
// both are equal.
export function betterSide(a: number | null, b: number | null, better: 'higher' | 'lower'): Side | null {
  if (a === null || b === null || a === b) return null;
  return (a > b) === (better === 'higher') ? 'a' : 'b';
}

export interface BeanFacts {
  pricePerShot: number | null;
  gramsLeft: number | null;
  roastAgeDays: number | null;
  freshness: FreshnessBand | null;
}

// The bean's own facts; `dose` is the served average dose on the compared grinder.
export function beanFacts(bean: BeanListRow, dose: number | null): BeanFacts {
  const age = roastAgeOf(bean);
  return {
    pricePerShot: pricePerShot(bean, dose),
    gramsLeft: bean.remainingG != null ? Math.max(0, Math.round(bean.remainingG)) : null,
    roastAgeDays: age.days,
    freshness: age.band,
  };
}
