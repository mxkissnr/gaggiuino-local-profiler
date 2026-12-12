// #2290: on a phone every top bar control is a 44 px touch target
// (docs/DESIGN.md: --ctl-height is 44 px with a touch pointer). Measured in
// the browser at 390 px before the fix: menu 32 x 32, Sync 36 x 44, machine
// switcher 34 x 33.
// #2304: with two or more machines the switcher already names the active
// machine, so the status name beside it is hidden above the phone layout.
// The rule keys on the switcher having options, which renderMachineSwitcher()
// only writes while it shows the switcher; the last test pins that contract.
import { describe, it, expect, beforeEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

// machines-settings.ts reads localStorage at import time; stub the browser
// globals the way the other machine-switch tests do.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {}, removeItem: () => {} };
g.navigator ??= { language: 'en-US' };
g.window ??= globalThis;

const { S } = await import('../public-src/state/index.js');
const { renderMachineSwitcher } = await import('../public-src/components/machines-settings.js');

const here = dirname(fileURLToPath(import.meta.url));
// Comments are dropped so a comment that names a selector is not read as a rule.
const CSS = readFileSync(join(here, '..', 'public-src', 'style.css'), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');

/** Body of the block whose `{` is at `open`, found by brace depth. */
function bodyAt(css: string, open: number): string {
  let depth = 0;
  for (let i = open; i < css.length; i += 1) {
    const ch = css.charAt(i);
    if (ch === '{') depth += 1;
    else if (ch === '}') {
      depth -= 1;
      if (depth === 0) return css.slice(open + 1, i);
    }
  }
  return '';
}

/** Bodies of every `@media <query>` block, in file order. */
function mediaBlocks(query: string): string[] {
  const head = `@media ${query} {`;
  const out: string[] = [];
  for (let at = CSS.indexOf(head); at !== -1; at = CSS.indexOf(head, at + 1)) {
    out.push(bodyAt(CSS, at + head.length - 1));
  }
  return out;
}

/** Declarations of the first rule in `css` whose selector ends with `selector`. */
function ruleBody(css: string, selector: string): string {
  const at = css.indexOf(`${selector} {`);
  expect(at, selector).toBeGreaterThan(-1);
  return bodyAt(css, at + selector.length + 1);
}

// The phone block is the max-width: 768px block that swaps the tab row for the menu button.
const PHONE = mediaBlocks('(max-width: 768px)').find(b => b.includes('.topbar-nav-scroll { display: none; }')) ?? '';

describe('top bar touch targets (#2290)', () => {
  it('makes the phone menu button a touch-sized square', () => {
    const body = ruleBody(CSS, '.mobile-drawer-toggle');
    expect(body).toContain('width: var(--ctl-height); height: var(--ctl-height);');
    expect(body).not.toContain('32px');
    // The square is sizeable only where the phone block shows the burger.
    expect(PHONE).toContain('.mobile-drawer-toggle { display: flex; }');
  });

  it('shows the icon-only Sync button as a touch-sized square', () => {
    const narrow = mediaBlocks('(max-width: 999px)')[0] ?? '';
    const rules = [ruleBody(narrow, '#syncBtn'), ruleBody(CSS, '#content-topbar.topbar-compact #syncBtn')];
    for (const body of rules) {
      expect(body).toContain('width: var(--ctl-height);');
      expect(body).toContain('padding: 0;');
      // The button text stays the accessible name; only its glyph is drawn.
      expect(body).toContain('font-size: 0;');
      expect(body).not.toContain('var(--sp-1) var(--sp-2)');
    }
  });

  it('gives the machine switcher the touch height and a square on phones', () => {
    expect(ruleBody(CSS, '.machine-switcher')).toContain('min-height: var(--ctl-height);');
    const phone = ruleBody(PHONE, '.machine-switcher:focus-visible');
    expect(phone).toContain('width: var(--ctl-height);');
    expect(phone).toContain('padding: 0;');
    expect(phone).not.toContain('34px');
    expect(phone).not.toContain('var(--sp-2) 0');
  });
});

describe('machine name once beside the switcher (#2304)', () => {
  it('hides the status name above the phone layout while the switcher has options', () => {
    const wide = mediaBlocks('(min-width: 769px)')[0] ?? '';
    expect(ruleBody(wide, '.topbar-machine:has(> #machineSwitcher > option) .topbar-machine-name')).toContain('display: none;');
  });

  describe('renderMachineSwitcher', () => {
    let select: { style: { display: string }; innerHTML: string; value: string };

    beforeEach(() => {
      select = { style: { display: 'none' }, innerHTML: '', value: '' };
      g.document = { getElementById: (id: string) => (id === 'machineSwitcher' ? select : null) };
      S.activeMachineId = 'all';
    });

    it('fills the switcher with options only while it is shown', () => {
      S.machines = [{ id: 1, name: 'Gaggiuino' }];
      renderMachineSwitcher();
      expect(select.style.display).toBe('none');
      expect(select.innerHTML).toBe('');

      S.machines = [{ id: 1, name: 'Gaggiuino' }, { id: 2, name: 'GaggiMate' }];
      renderMachineSwitcher();
      expect(select.style.display).toBe('');
      expect(select.innerHTML).toContain('<option value="all">');
      expect(select.innerHTML).toContain('>GaggiMate</option>');

      S.machines = [{ id: 1, name: 'Gaggiuino' }];
      renderMachineSwitcher();
      expect(select.style.display).toBe('none');
      expect(select.innerHTML).toBe('');
    });
  });
});
