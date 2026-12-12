// #811: WCAG audit of the design-token palette, computed from the values
// actually declared in public-src/tokens.css rather than from a copy kept
// alongside them.
//
// This exists because the previous audits (#397, #404) checked the gray
// scale only. Nothing ever checked the semantic colours or the accent
// against the surfaces they sit on, and both were failing in production:
// --ok measured 3.00:1 on every light surface, --err 3.96:1 on the dark
// card surface, and the accent used as text ran as low as 1.54:1 in the
// light theme (forest), where four of the six accents had no light-theme
// definition at all and simply kept their dark values on white.
//
// The scale is ROLE-based and inverts between themes: --gray-200 is always
// primary text, --gray-900 always the page background. So the roles, not
// the numbers, decide what is compared against what.
import { describe, it, expect } from 'vitest';
import fs from 'node:fs';
import path from 'node:path';

// #1021: resolveAccentInk() (components/machines-settings.ts) is the module
// under test for the "accent used as text" describe block below -- that
// module's own top-level IIFE reads localStorage on import (restoreActive
// Machine()), so it needs the same minimal fake-DOM globals
// test/machine-accent-theme.test.ts already sets up, imported here first.
const g = globalThis as unknown as Record<string, unknown>;

const _localStorageStore: Record<string, string> = {};
g.localStorage ??= {
  getItem: (k: string) => (k in _localStorageStore ? _localStorageStore[k] : null),
  setItem: (k: string, v: string) => { _localStorageStore[k] = String(v); },
};
g.navigator ??= { language: 'en-US' };
g.window ??= globalThis;
g.document ??= { documentElement: {}, getElementById: () => undefined };

const { resolveAccentInk } = await import('../public-src/components/machines-settings.js');
const { THEME_PRESETS } = await import('../public-src/shared/theme-presets.js');

const CSS = fs.readFileSync(
  path.join(import.meta.dirname, '..', 'public-src', 'tokens.css'), 'utf8');
// #1912: the kiosk's e-ink mode forces a white page in both themes, so it has
// to ask for the light control style explicitly.
const KIOSK_CSS = fs.readFileSync(
  path.join(import.meta.dirname, '..', 'public-src', 'kiosk.css'), 'utf8');

// Pulls one selector block's custom properties out of the stylesheet. Later
// declarations win, matching the cascade for identical specificity.
function tokensOf(selector: string): Record<string, string> {
  // Tolerant of the alignment whitespace between selector and brace — the
  // first version of this matched a single space and reported two perfectly
  // good accents as missing.
  const at = CSS.search(new RegExp(selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '\\s*\\{'));
  const i = at;
  if (i === -1) throw new Error(`selector not found: ${selector}`);
  const body = CSS.slice(i, CSS.indexOf('}', i));
  const out: Record<string, string> = {};
  // Three-digit hex counts: --on-fill is declared as #000/#fff, and a
  // six-digit-only pattern silently reported it as undefined.
  for (const m of body.matchAll(/(--[\w-]+):\s*(#[0-9a-fA-F]{3,6})\b/g)) {
    const key = m[1];
    const value = m[2];
    if (key === undefined || value === undefined) continue;
    out[key] = expand(value);
  }
  return out;
}

// #rgb -> #rrggbb so everything downstream can assume six digits.
function expand(hex: string): string {
  return hex.length === 4
    ? '#' + [...hex.slice(1)].map(c => c + c).join('')
    : hex;
}

const lin = (c: number): number => { c /= 255; return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4; };
function luminance(hex: string): number {
  const [r = 0, g = 0, b = 0] = [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16));
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
}
function contrast(a: string, b: string): number {
  const x = luminance(a);
  const y = luminance(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}
// tokens is a plain Record, so tokens[role] is `string | undefined` under
// noUncheckedIndexedAccess; this narrows it back by throwing on a missing
// token instead of letting the absent value become a NaN contrast ratio.
function token(tokens: Record<string, string>, role: string): string {
  const v = tokens[role];
  if (v === undefined) throw new Error(`token not defined: ${role}`);
  return v;
}

// A variant is the full set of tokens in effect for one theme combination:
// its own block layered over the blocks it inherits from.
//
// #1019: dropped the crema-only dark/light variants along with Crema's
// whole special-cased accent behavior (the [data-accent="crema"] /
// [data-theme="light"][data-accent="crema"] blocks these used to layer in
// no longer exist) -- the 8 new THEME_PRESETS are all plain accent swaps of
// these same two base gray/semantic scales, same as every other retired
// legacy accent already was.
const BASE = tokensOf(':root');
const VARIANTS = {
  dark:  BASE,
  light: { ...BASE, ...tokensOf('[data-theme="light"]') },
};

const TEXT_ROLES    = ['--gray-100', '--gray-200', '--gray-300', '--gray-400',
                       '--gray-500', '--gray-600', '--ok', '--score-good', '--warn',
                       '--score-low', '--err'];
const SURFACE_ROLES = ['--gray-950', '--gray-900', '--gray-800', '--raised'];
const AA = 4.5;

describe('design token contrast (#811)', () => {
  for (const [name, tokens] of Object.entries(VARIANTS)) {
    describe(name, () => {
      it('defines every role it needs', () => {
        for (const role of [...TEXT_ROLES, ...SURFACE_ROLES]) {
          expect(tokens[role], `${name} is missing ${role}`).toBeDefined();
        }
      });

      for (const text of TEXT_ROLES) {
        it(`${text} clears ${AA}:1 on every surface`, () => {
          for (const surface of SURFACE_ROLES) {
            const ratio = contrast(token(tokens, text), token(tokens, surface));
            expect(ratio, `${name}: ${text} (${tokens[text]}) on ${surface} (${tokens[surface]}) = ${ratio.toFixed(2)}:1`)
              .toBeGreaterThanOrEqual(AA);
          }
        });
      }

      it('--raised is distinguishable from --gray-800 without a border', () => {
        // The whole point of the surface step is to replace nested 1px
        // borders, so it has to be perceivable on its own. This is not a
        // WCAG threshold — no standard covers "two adjacent large fills" —
        // it just must not be the same colour twice.
        const ratio = contrast(token(tokens, '--raised'), token(tokens, '--gray-800'));
        expect(ratio, `${name}: --raised vs --gray-800 = ${ratio.toFixed(3)}:1`)
          .toBeGreaterThan(1.05);
      });
    });
  }

  // The other direction: a semantic colour used as a FILL with text on top
  // (the dial-in score chip and score pill). #397/#404 only ever checked
  // these tokens as text ON a surface, never as a surface UNDER text, and
  // white-on-fill measured 2.37:1 in the dark theme before --on-fill existed.
  describe('text on a semantic fill (--on-fill)', () => {
    const FILL_ROLES = ['--ok', '--score-good', '--warn', '--score-low', '--err', '--gray-600'];
    for (const [name, tokens] of Object.entries(VARIANTS)) {
      it(`${name}: --on-fill is readable on every semantic fill`, () => {
        expect(tokens['--on-fill'], `${name} has no --on-fill`).toBeDefined();
        for (const fill of FILL_ROLES) {
          const ratio = contrast(token(tokens, '--on-fill'), token(tokens, fill));
          expect(ratio, `${name}: --on-fill (${tokens['--on-fill']}) on ${fill} (${tokens[fill]}) = ${ratio.toFixed(2)}:1`)
            .toBeGreaterThanOrEqual(AA);
        }
      });
    }
  });

  // #2466: resolveAccentInk() (components/machines-settings.ts) derives the
  // accent's text form for every accent, preset or custom, in both themes
  // (it replaced #1021's hand-picked light-theme table). Reads the surfaces
  // straight from the parsed tokens above, so this stays correct if the
  // surface values themselves ever move.
  describe('accent used as text (--accent-ink, #2466)', () => {
    const THEMES = [['dark', false], ['light', true]] as const;

    function presetAccent(key: string): string {
      const preset = THEME_PRESETS.find(p => p.key === key);
      if (preset === undefined) throw new Error(`preset not found: ${key}`);
      return preset.a;
    }

    // color-mix(in srgb, a p%, b) on six-digit hex, as the browser mixes it.
    function mix(a: string, b: string, p: number): string {
      const ch = (hex: string, i: number): number => parseInt(hex.slice(i, i + 2), 16);
      return '#' + [1, 3, 5].map(i => Math.round(ch(a, i) * p + ch(b, i) * (1 - p)).toString(16).padStart(2, '0')).join('');
    }

    function expectInkClears(key: string, isLight: boolean): void {
      const tokens = VARIANTS[isLight ? 'light' : 'dark'];
      const accentHex = presetAccent(key);
      const ink = resolveAccentInk(accentHex, isLight);
      for (const surface of SURFACE_ROLES) {
        const ratio = contrast(ink, token(tokens, surface));
        expect(ratio, `${key} ink ${ink} (raw ${accentHex}) on ${surface} (${tokens[surface]}) = ${ratio.toFixed(2)}:1`)
          .toBeGreaterThanOrEqual(AA);
      }
    }

    // .btn--tonal and .chip[aria-pressed="true"] (style.css): text
    // color-mix(--accent-ink 80%, --gray-100) on color-mix(--accent 15%,
    // transparent) over the surface; Lighthouse measured 3.01:1 here.
    function expectTonalClears(key: string, isLight: boolean): void {
      const tokens = VARIANTS[isLight ? 'light' : 'dark'];
      const accentHex = presetAccent(key);
      const text = mix(resolveAccentInk(accentHex, isLight), token(tokens, '--gray-100'), 0.8);
      for (const surface of SURFACE_ROLES) {
        const bg = mix(accentHex, token(tokens, surface), 0.15);
        const ratio = contrast(text, bg);
        expect(ratio, `${key} tonal text ${text} on ${bg} (${surface}) = ${ratio.toFixed(2)}:1`)
          .toBeGreaterThanOrEqual(AA);
      }
    }

    // Literal titles on purpose: the plan names these tests, and the pipeline
    // matches them as text.
    it('amber-americano ink clears 4.5:1 on every dark surface', () => expectInkClears('amber-americano', false));
    it('amber-americano ink clears 4.5:1 on every light surface', () => expectInkClears('amber-americano', true));
    it('amber-americano tonal button and pressed chip text clear 4.5:1 on every dark surface', () => expectTonalClears('amber-americano', false)); // --gray-100
    it('amber-americano tonal button and pressed chip text clear 4.5:1 on every light surface', () => expectTonalClears('amber-americano', true)); // --gray-100
    it('ruby-ristretto ink clears 4.5:1 on every dark surface', () => expectInkClears('ruby-ristretto', false));
    it('ruby-ristretto ink clears 4.5:1 on every light surface', () => expectInkClears('ruby-ristretto', true));
    it('ruby-ristretto tonal button and pressed chip text clear 4.5:1 on every dark surface', () => expectTonalClears('ruby-ristretto', false)); // --gray-100
    it('ruby-ristretto tonal button and pressed chip text clear 4.5:1 on every light surface', () => expectTonalClears('ruby-ristretto', true)); // --gray-100
    it('copper-cortado ink clears 4.5:1 on every dark surface', () => expectInkClears('copper-cortado', false));
    it('copper-cortado ink clears 4.5:1 on every light surface', () => expectInkClears('copper-cortado', true));
    it('copper-cortado tonal button and pressed chip text clear 4.5:1 on every dark surface', () => expectTonalClears('copper-cortado', false)); // --gray-100
    it('copper-cortado tonal button and pressed chip text clear 4.5:1 on every light surface', () => expectTonalClears('copper-cortado', true)); // --gray-100
    it('twilight-turkish ink clears 4.5:1 on every dark surface', () => expectInkClears('twilight-turkish', false));
    it('twilight-turkish ink clears 4.5:1 on every light surface', () => expectInkClears('twilight-turkish', true));
    it('twilight-turkish tonal button and pressed chip text clear 4.5:1 on every dark surface', () => expectTonalClears('twilight-turkish', false)); // --gray-100
    it('twilight-turkish tonal button and pressed chip text clear 4.5:1 on every light surface', () => expectTonalClears('twilight-turkish', true)); // --gray-100
    it('marbled-macchiato ink clears 4.5:1 on every dark surface', () => expectInkClears('marbled-macchiato', false));
    it('marbled-macchiato ink clears 4.5:1 on every light surface', () => expectInkClears('marbled-macchiato', true));
    it('marbled-macchiato tonal button and pressed chip text clear 4.5:1 on every dark surface', () => expectTonalClears('marbled-macchiato', false)); // --gray-100
    it('marbled-macchiato tonal button and pressed chip text clear 4.5:1 on every light surface', () => expectTonalClears('marbled-macchiato', true)); // --gray-100
    it('ember-espresso ink clears 4.5:1 on every dark surface', () => expectInkClears('ember-espresso', false));
    it('ember-espresso ink clears 4.5:1 on every light surface', () => expectInkClears('ember-espresso', true));
    it('ember-espresso tonal button and pressed chip text clear 4.5:1 on every dark surface', () => expectTonalClears('ember-espresso', false)); // --gray-100
    it('ember-espresso tonal button and pressed chip text clear 4.5:1 on every light surface', () => expectTonalClears('ember-espresso', true)); // --gray-100
    it('mulberry-mocha ink clears 4.5:1 on every dark surface', () => expectInkClears('mulberry-mocha', false));
    it('mulberry-mocha ink clears 4.5:1 on every light surface', () => expectInkClears('mulberry-mocha', true));
    it('mulberry-mocha tonal button and pressed chip text clear 4.5:1 on every dark surface', () => expectTonalClears('mulberry-mocha', false)); // --gray-100
    it('mulberry-mocha tonal button and pressed chip text clear 4.5:1 on every light surface', () => expectTonalClears('mulberry-mocha', true)); // --gray-100
    it('frosty-flat-white ink clears 4.5:1 on every dark surface', () => expectInkClears('frosty-flat-white', false));
    it('frosty-flat-white ink clears 4.5:1 on every light surface', () => expectInkClears('frosty-flat-white', true));
    it('frosty-flat-white tonal button and pressed chip text clear 4.5:1 on every dark surface', () => expectTonalClears('frosty-flat-white', false)); // --gray-100
    it('frosty-flat-white tonal button and pressed chip text clear 4.5:1 on every light surface', () => expectTonalClears('frosty-flat-white', true)); // --gray-100

    it('leaves an accent that already clears the floor unchanged', () => {
      // amber in dark stays #f59e0b; ruby and mulberry in light stay raw.
      expect(presetAccent('amber-americano')).toBe('#f59e0b');
      expect(resolveAccentInk('#f59e0b', false)).toBe('#f59e0b');
      for (const key of ['ruby-ristretto', 'mulberry-mocha']) {
        expect(resolveAccentInk(presetAccent(key), true)).toBe(presetAccent(key));
      }
    });

    it('derives a readable ink for a custom machine colour in both themes', () => {
      for (const [name, isLight] of THEMES) {
        for (const custom of ['#1a1a80', '#ffff00', '#000000', '#ffffff']) {
          const ink = resolveAccentInk(custom, isLight);
          for (const surface of SURFACE_ROLES) {
            expect(contrast(ink, token(VARIANTS[name], surface)), `${custom} -> ${ink} on ${name} ${surface}`)
              .toBeGreaterThanOrEqual(AA);
          }
        }
      }
    });
  });
});

describe('color-scheme (#1912)', () => {
  const block = (sel: RegExp): string => { const i = CSS.search(sel); return i === -1 ? '' : CSS.slice(i, CSS.indexOf('}', i)); };
  const kioskBlock = (sel: RegExp): string => { const i = KIOSK_CSS.search(sel); return i === -1 ? '' : KIOSK_CSS.slice(i, KIOSK_CSS.indexOf('}', i)); };

  it('lets native controls follow the dark and the light theme', () => {
    expect(block(/:root\s*\{/)).toMatch(/color-scheme:\s*dark\s*;/);
    expect(block(/\[data-theme="light"\]\s*\{/)).toMatch(/color-scheme:\s*light\s*;/);
  });

  it('keeps the kiosk e-ink page on the light control style', () => {
    const eink = kioskBlock(/html\.eink\s*,\s*html\.eink body\s*\{/);
    expect(eink, 'html.eink rule not found in kiosk.css').not.toBe('');
    expect(eink).toMatch(/color-scheme:\s*light\s*;/);
  });
});
