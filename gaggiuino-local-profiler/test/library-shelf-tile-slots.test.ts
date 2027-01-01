import { describe, it, expect, beforeEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

// shelf.ts's import chain (bags.ts -> views/library.ts -> state/i18n) reads
// localStorage/navigator at module load time — stub the minimum browser
// globals so the module graph can be imported under vitest's node environment
// (same pattern as test/library-shelf-icicles.test.ts).
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };

interface SlotModule {
  renderShelfTile: (b: unknown, opts: { muted: boolean }) => string;
}
const { renderShelfTile } =
  (await import('../public-src/views/library/shelf.js')) as unknown as SlotModule;

const { S } = (await import('../public-src/state/index.js')) as unknown as {
  S: { currentLang: string };
};

const __dirname = dirname(fileURLToPath(import.meta.url));
const CSS = readFileSync(join(__dirname, '../public-src/style.css'), 'utf8');

const VOID_TAGS = new Set(['img', 'br', 'hr', 'input', 'meta', 'link', 'source', 'track', 'wbr']);

// Every element that is a direct child of the tile button, in document order.
// Tracking tag depth keeps nested markup (the bag image, the icicle SVG) from
// being counted as tile rows.
function topLevelChildTags(tile: string): string[] {
  const inner = tile.slice(tile.indexOf('>') + 1, tile.lastIndexOf('</button>'));
  const out: string[] = [];
  let depth = 0;
  let i = 0;
  while (i < inner.length) {
    const lt = inner.indexOf('<', i);
    if (lt < 0) break;
    const gt = inner.indexOf('>', lt);
    if (gt < 0) break;
    const tag = inner.slice(lt, gt + 1);
    const name = (tag.match(/^<\/?\s*([a-zA-Z][\w-]*)/)?.[1] ?? '').toLowerCase();
    const selfClosing = tag.endsWith('/>') || VOID_TAGS.has(name);
    if (tag.startsWith('</')) {
      if (depth > 0) depth--;
    } else if (depth === 0) {
      out.push(name);
      if (!selfClosing) depth++;
    } else if (!selfClosing) {
      depth++;
    }
    i = gt + 1;
  }
  return out;
}

function bean(over: Record<string, unknown>): Record<string, unknown> {
  return { id: 1, name: 'Bean', bags: [], ...over };
}

describe('shelf tile subgrid slots (#1460)', () => {
  beforeEach(() => { S.currentLang = 'en'; });

  it('emits six direct children for a bean with roaster, stock and frozen portions', () => {
    const b = bean({
      id: 9,
      name: 'Red Brick',
      roaster: 'Square Mile',
      frozenG: 40,
      bags: [{
        id: 1, stock_g: 250, consumedG: 100, remainingG: 100, current: true,
        frozenPortions: [{ id: 1, frozenAt: 1, portionCount: 4, portionWeight_g: 20, remainingCount: 2 }],
      }],
    });
    const kids = topLevelChildTags(renderShelfTile(b, { muted: false }));
    expect(kids).toHaveLength(6);
    expect(kids.every(t => t === 'span')).toBe(true);
    expect(renderShelfTile(b, { muted: false })).not.toContain('lib-shelf-slot');
  });

  it('emits six direct children for a bean without roaster, stock or frozen portions', () => {
    const b = bean({ id: 10, name: 'Plain', bags: [] });
    const tile = renderShelfTile(b, { muted: false });
    const kids = topLevelChildTags(tile);
    expect(kids).toHaveLength(6);
    expect(kids.every(t => t === 'span')).toBe(true);
    // roaster, stock bar, stock line and frozen line become empty placeholders.
    expect((tile.match(/lib-shelf-slot/g) ?? []).length).toBe(4);
  });

  // #2293: every bag is used up and only frozen portions are left.
  it('gives a frozen-only bean the stock bar and a 0 g line in the same slots', () => {
    const b = bean({
      id: 11,
      name: 'Frozen Only',
      roaster: 'Square Mile',
      remainingG: 0,
      frozenG: 18.5,
      bags: [{ id: 1, stock_g: 250, consumedG: 250, remainingG: 0, current: false }],
    });
    const tile = renderShelfTile(b, { muted: false });
    const kids = topLevelChildTags(tile);
    expect(kids).toHaveLength(6);
    expect(tile).not.toContain('lib-shelf-slot');
    expect(tile).toContain('<span class="lib-shelf-bar"><span class="lib-shelf-bar-fill low" style="width:0%"></span></span>');
    expect(tile).toContain('<span class="lib-shelf-stock-line">0 g</span>');
    expect(tile).toMatch(/<span class="lib-shelf-frozen-line">.*18\.5 g<\/span>/s);
  });

  it('shows loose grams and a two-part bar for a bean with frozen stock (#2698)', () => {
    const b = bean({
      id: 12, name: 'Split', roaster: 'Square Mile', remainingG: 296, frozenG: 277.5,
      looseG: 18.5, loosePct: 3.7, frozenPct: 55.5, fullBags: 0,
      bags: [
        { id: 1, stock_g: 250, consumedG: 204, remainingG: 46, current: true },
        { id: 2, stock_g: 250, consumedG: 0, remainingG: 250, current: false },
      ],
    });
    const tile = renderShelfTile(b, { muted: false });
    expect(topLevelChildTags(tile)).toHaveLength(6);
    expect(tile).toContain('<span class="lib-shelf-stock-line">18.5 g loose</span>');
    expect(tile).toContain('aria-label="18.5 g loose · 277.5 g frozen"');
    expect(tile).toContain('<span class="lib-shelf-bar-fill" style="width:3.7%"></span><span class="lib-shelf-bar-fill frozen" style="width:55.5%"></span>');
    expect(tile).not.toContain('lib-shelf-mark-top');
    expect(renderShelfTile({ ...b, fullBags: 1 }, { muted: false })).toContain('+1');
  });

  // #2292: the sort must not look like the filter chips next to it.
  it('styles the shelf sort as the shared dropdown, not as a chip', () => {
    const shared = CSS.match(/\.dialin-bean-select, \.lib-shelf-sort\s*\{[^}]*\}/)?.[0] ?? '';
    expect(shared).toContain('min-height: var(--ctl-height)');
    expect(shared).toContain('border-radius: var(--radius-ctl)');
    expect(shared).toContain('appearance: none');
    expect(CSS).toMatch(/\.lib-shelf-sort-label\s*\{[^}]*color: var\(--gray-400\)/);
    expect(CSS).not.toMatch(/\.lib-shelf-sort\s*\{\s*min-height:44px/);
  });

  it('keeps the shelf tile on subgrid rows in the stylesheet', () => {
    const tile = CSS.match(/\.lib-shelf-tile\s*\{[^}]*\}/)?.[0] ?? '';
    expect(tile).toContain('grid-template-rows: subgrid');
    expect(CSS).not.toMatch(/\.lib-shelf-view-btn\s*\+\s*\.lib-shelf-view-btn\s*\{[^}]*border-left\s*:\s*none/);
  });
});
