import type { AnalyticsReport } from '../api/analytics.js';
import { TRANSLATIONS } from '../constants.js';
import type { Translations } from '../i18n.js';
import { formatDate, formatDecimal } from '../utils.js';

// "Did you know?" facts (#1467, #2320). Go picks the facts and returns their
// raw values; this module only formats them in the viewer's locale. Pure and
// DOM-free, like analytics-summary.ts: formatFacts() maps each server fact to
// the display-ready Fact the renderer and detail sheet draw.

export type AnalyticsFact = AnalyticsReport['facts'][number];

export type FactIcon =
  | 'moon' | 'cups' | 'clock' | 'bolt' | 'cal' | 'jug' | 'film' | 'suitcase' | 'snail';

// A row is [i18n label key, display-ready value]. The renderer resolves known
// keys through t(); a literal (a time, a date) passes through unchanged.
export interface Fact {
  id: string;
  icon: FactIcon;
  big: string;
  textKey: string;
  vars: Record<string, string | number>;
  rows: [string, string][];
  night?: boolean;
  gauge?: number;
}

function _pad2(n: number): string {
  return n < 10 ? `0${n}` : String(n);
}

function _timeStr(tsSeconds: number): string {
  const d = new Date(tsSeconds * 1000);
  return `${_pad2(d.getHours())}:${_pad2(d.getMinutes())}`;
}

// Unit words and the few templated big values come from the same i18n
// dictionaries the renderer's t() reads, so a locale's units never drift from
// its sentences. Selecting by the locale's language keeps formatFacts pure.
const _FACT_DICTS = TRANSLATIONS as Record<string, Translations | undefined>;
const _EN_DICT: Translations = _FACT_DICTS['en'] ?? {};

function _langOf(locale: string): string {
  const lang = locale.split('-')[0] ?? 'en';
  return Object.prototype.hasOwnProperty.call(_FACT_DICTS, lang) ? lang : 'en';
}

function _dict(lang: string): Translations {
  return _FACT_DICTS[lang] ?? _EN_DICT;
}

function _bigText(locale: string, key: string, vars: Record<string, string | number>): string {
  const val = _dict(_langOf(locale))[key];
  return typeof val === 'function' ? val(vars) : typeof val === 'string' ? val : '';
}

function _unit(locale: string, key: string, n?: number): string {
  const val = _dict(_langOf(locale))[key];
  if (typeof val === 'function') return val(n);
  return typeof val === 'string' ? val : '';
}

function _formatNumber(locale: string, value: number, opts?: Intl.NumberFormatOptions): string {
  return new Intl.NumberFormat(locale, opts).format(value);
}

function _dateStr(tsSeconds: number, locale: string): string {
  return formatDate(tsSeconds * 1000, locale, 'long');
}

function _dateTimeStr(tsSeconds: number, locale: string): string {
  return `${formatDate(tsSeconds * 1000, locale, 'long')}, ${_timeStr(tsSeconds)}`;
}

function _hourSpan(loMin: number, hiMin: number): string {
  const lo = Math.round(loMin / 60) % 24;
  const hi = Math.round(hiMin / 60) % 24;
  return `${_pad2(lo)}–${_pad2(hi)}`;
}

function _scoreStr(sc: number | null): string {
  return sc === null ? '–' : String(sc);
}

function _formatOddHour(fact: AnalyticsFact, locale: string): Fact {
  const at = fact.at ?? 0;
  const score = _scoreStr(fact.score);
  const dateTime = _dateTimeStr(at, locale);
  const out: Fact = {
    id: fact.id,
    icon: fact.icon as FactIcon,
    big: _timeStr(at),
    textKey: fact.textKey,
    vars: { date: dateTime, score },
    rows: [
      ['analytics_fact_row_date_time', dateTime],
      ['analytics_fact_row_score', score],
      ['analytics_fact_row_usually', _hourSpan(fact.values['p10'] ?? 0, fact.values['p90'] ?? 0)],
    ],
  };
  if (fact.night) out.night = true;
  return out;
}

function _formatNightRound(fact: AnalyticsFact, locale: string): Fact {
  const at = fact.at ?? 0;
  const until = fact.until ?? at;
  const vars: Record<string, string | number> = {
    date: _dateStr(at, locale),
    n: fact.values['n'] ?? 0,
    min: fact.values['minutes'] ?? 0,
    from: _timeStr(at),
    to: _timeStr(until),
  };
  const out: Fact = {
    id: fact.id,
    icon: fact.icon as FactIcon,
    big: _bigText(locale, 'analytics_fact_big_night_round', vars),
    textKey: fact.textKey,
    vars,
    rows: fact.rows.map(r => [_timeStr(r.at ?? 0), _scoreStr(r.score)] as [string, string]),
  };
  if (fact.night) out.night = true;
  return out;
}

function _formatFirstHundred(fact: AnalyticsFact, locale: string): Fact {
  const at = fact.at ?? 0;
  const dateTime = _dateTimeStr(at, locale);
  return {
    id: fact.id,
    icon: fact.icon as FactIcon,
    big: _timeStr(at),
    textKey: fact.textKey,
    vars: { date: dateTime, score: 100 },
    rows: [
      ['analytics_fact_row_date_time', dateTime],
      ['analytics_fact_row_score', '100'],
    ],
  };
}

function _formatHundredRun(fact: AnalyticsFact, locale: string): Fact {
  const n = fact.values['n'] ?? 0;
  return {
    id: fact.id,
    icon: fact.icon as FactIcon,
    big: `${_formatNumber(locale, n)} × 100`,
    textKey: fact.textKey,
    vars: { n },
    rows: [
      ['analytics_fact_row_run_length', String(n)],
      ['analytics_fact_row_first', _dateStr(fact.at ?? 0, locale)],
      ['analytics_fact_row_last', _dateStr(fact.until ?? 0, locale)],
    ],
  };
}

function _formatBestWeekday(fact: AnalyticsFact, locale: string): Fact {
  const weekday = fact.values['weekday'] ?? 0;
  const weekdayName = new Date(2024, 0, 7 + weekday).toLocaleDateString(locale, { weekday: 'long' });
  return {
    id: fact.id,
    icon: fact.icon as FactIcon,
    big: weekdayName,
    textKey: fact.textKey,
    vars: { weekday: weekdayName, avg: fact.values['avg'] ?? 0, shots: fact.values['shots'] ?? 0 },
    rows: fact.rows.map(r => [
      `analytics_fact_wd_${r.weekday ?? 0}`,
      `${r.shots ?? 0} · Ø ${r.avg ?? 0}`,
    ] as [string, string]),
  };
}

function _formatTotalYield(fact: AnalyticsFact, locale: string): Fact {
  const grams = fact.values['grams'] ?? 0;
  const shots = fact.values['shots'] ?? 0;
  const toNext = fact.values['toNext'] ?? 0;
  const nextL = fact.values['nextL'] ?? 0;
  const litres = grams / 1000;
  const avgG = shots > 0 ? grams / shots : 0;
  return {
    id: fact.id,
    icon: fact.icon as FactIcon,
    big: `${_formatNumber(locale, litres, { minimumFractionDigits: 1, maximumFractionDigits: 1 })} ${_unit(locale, 'analytics_unit_litres')}`,
    textKey: fact.textKey,
    vars: { toNext, nextL },
    rows: [
      ['analytics_fact_row_total_grams', `${Math.round(grams)} g · ${shots}`],
      ['analytics_fact_row_avg_grams', `${_formatNumber(locale, avgG, { minimumFractionDigits: 1, maximumFractionDigits: 1 })} g`],
      ['analytics_fact_row_to_next', String(toNext)],
    ],
  };
}

function _formatTotalTime(fact: AnalyticsFact, locale: string): Fact {
  const seconds = fact.values['seconds'] ?? 0;
  const shots = fact.values['shots'] ?? 0;
  const minutes = Math.round(seconds / 60);
  let big: string;
  if (minutes >= 120) {
    big = `${_formatNumber(locale, Math.round(minutes / 60))} ${_unit(locale, 'analytics_unit_hours')}`;
  } else if (minutes >= 60) {
    big = `${_formatNumber(locale, minutes / 60, { minimumFractionDigits: 1, maximumFractionDigits: 1 })} ${_unit(locale, 'analytics_unit_hours')}`;
  } else {
    big = `${_formatNumber(locale, minutes)} ${_unit(locale, 'analytics_unit_minutes')}`;
  }
  return {
    id: fact.id,
    icon: fact.icon as FactIcon,
    big,
    textKey: fact.textKey,
    vars: {},
    rows: [
      ['analytics_fact_row_total_minutes', String(minutes)],
      ['analytics_fact_row_avg_seconds', formatDecimal(shots > 0 ? seconds / shots : 0, 1)],
    ],
  };
}

function _formatLongestBreak(fact: AnalyticsFact, locale: string): Fact {
  const gap = fact.values['gap'] ?? 0;
  const days = Math.floor(gap / 86400);
  const hours = Math.floor((gap % 86400) / 3600);
  const daysText = `${_formatNumber(locale, days)} ${_unit(locale, 'analytics_unit_days', days)}`;
  const from = _dateTimeStr(fact.at ?? 0, locale);
  const to = _dateTimeStr(fact.until ?? 0, locale);
  const score = _scoreStr(fact.score);
  return {
    id: fact.id,
    icon: fact.icon as FactIcon,
    big: daysText,
    textKey: fact.textKey,
    vars: { from, to, score },
    rows: [
      ['analytics_fact_row_before', from],
      ['analytics_fact_row_after', `${to} · ${score}`],
      ['analytics_fact_row_gap', `${daysText} ${_formatNumber(locale, hours)} ${_unit(locale, 'analytics_unit_hours')}`],
    ],
  };
}

function _formatQuickRefill(fact: AnalyticsFact, locale: string): Fact {
  const secs = Math.round(fact.values['gap'] ?? 0);
  const dateTime = _dateTimeStr(fact.at ?? 0, locale);
  return {
    id: fact.id,
    icon: fact.icon as FactIcon,
    big: `${_formatNumber(locale, secs)} ${_unit(locale, 'analytics_unit_seconds')}`,
    textKey: fact.textKey,
    vars: { date: dateTime },
    rows: [
      ['analytics_fact_row_date_time', dateTime],
      ['analytics_fact_row_gap', `${secs} s`],
    ],
  };
}

function _formatLongestShot(fact: AnalyticsFact, locale: string): Fact {
  const secs = Math.round(fact.values['seconds'] ?? 0);
  const dateTime = _dateTimeStr(fact.at ?? 0, locale);
  return {
    id: fact.id,
    icon: fact.icon as FactIcon,
    big: `${_formatNumber(locale, secs)} ${_unit(locale, 'analytics_unit_seconds')}`,
    textKey: fact.textKey,
    vars: { date: dateTime, score: _scoreStr(fact.score) },
    rows: [
      ['analytics_fact_row_date_time', dateTime],
      ['analytics_fact_row_brew_time', `${secs} s`],
      ['analytics_fact_row_score', _scoreStr(fact.score)],
    ],
  };
}

const _FORMATTERS: Record<string, (fact: AnalyticsFact, locale: string) => Fact> = {
  odd_hour: _formatOddHour,
  night_round: _formatNightRound,
  first_hundred: _formatFirstHundred,
  hundred_run: _formatHundredRun,
  best_weekday: _formatBestWeekday,
  total_yield: _formatTotalYield,
  total_time: _formatTotalTime,
  longest_break: _formatLongestBreak,
  quick_refill: _formatQuickRefill,
  longest_shot: _formatLongestShot,
};

export function formatFacts(facts: readonly AnalyticsFact[], locale = 'en-US'): Fact[] {
  const out: Fact[] = [];
  for (const fact of facts) {
    const format = _FORMATTERS[fact.id];
    if (!format) continue;
    const display = format(fact, locale);
    if (typeof fact.gauge === 'number') display.gauge = fact.gauge;
    out.push(display);
  }
  return out;
}
