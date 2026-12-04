// #2291 and #2306: the shot page on a phone. The rating is the first task
// after a shot, so on a phone it follows the verdict; from 880 px the page
// keeps its two columns. The order lives only in the stylesheet, so these
// pins read the final style.css.
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import postcss, { type AtRule } from 'postcss';

const here = dirname(fileURLToPath(import.meta.url));
const SRC = join(here, '..', 'public-src');
const css = readFileSync(join(SRC, 'style.css'), 'utf8');
const indexHtml = readFileSync(join(SRC, 'index.html'), 'utf8');

const norm = (s: string): string => s.trim().replace(/\s+/g, ' ');

interface Found { context: string; value: string }

// Every declaration of `prop` in a rule whose selector list holds `selector`,
// with where it sits: 'root' or the at-rule around it.
function declsOf(selector: string, prop: string): Found[] {
  const out: Found[] = [];
  postcss.parse(css).walkRules(rule => {
    if (!rule.selectors.map(norm).includes(selector)) return;
    const parent = rule.parent;
    const context = parent?.type === 'atrule' ? norm(`${(parent as AtRule).name} ${(parent as AtRule).params}`) : 'root';
    rule.walkDecls(prop, d => { out.push({ context, value: norm(d.value) }); });
  });
  return out;
}

const WIDE = 'container (min-width: 880px)';
const PHONE_AREAS = ['verdict', 'notes', 'figures', 'chart', 'coffee', 'process', 'similar'];

describe('shot page on a phone (#2291)', () => {
  it('puts the rating right after the verdict on a phone', () => {
    expect(declsOf('.shot-grid', 'grid-template-areas')).toEqual([
      { context: 'root', value: PHONE_AREAS.map(a => `"${a}"`).join(' ') },
      { context: WIDE, value: '"verdict figures" "chart side" "similar side"' },
    ]);
  });

  it('hands Notes, Coffee and Process to the phone grid and keeps the side column from 880 px', () => {
    expect(declsOf('.shot-side', 'display')).toEqual([
      { context: 'root', value: 'contents' },
      { context: WIDE, value: 'flex' },
    ]);
    expect(declsOf('.shot-side', 'grid-area')).toEqual([{ context: WIDE, value: 'side' }]);
    expect(declsOf('.shot-notes', 'grid-area')).toEqual([{ context: 'root', value: 'notes' }]);
    expect(declsOf('.shot-coffee', 'grid-area')).toEqual([{ context: 'root', value: 'coffee' }]);
    expect(declsOf('.shot-process', 'grid-area')).toEqual([{ context: 'root', value: 'process' }]);
  });

  it('has exactly one element for every phone grid area in the shot page markup', () => {
    for (const area of PHONE_AREAS) {
      const re = new RegExp(`class="(?:[^"]*\\s)?shot-${area}(?=[\\s"])`, 'g');
      expect(indexHtml.match(re)?.length ?? 0, area).toBe(1);
    }
  });
});

describe('Process rows on a phone (#2306)', () => {
  it('lets a Process label wrap instead of cutting it', () => {
    expect(declsOf('.shot-process .settings-row-title', 'white-space')).toEqual([{ context: 'root', value: 'normal' }]);
  });
});
