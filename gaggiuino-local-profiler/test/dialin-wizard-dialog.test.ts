// #2418: the guided dial-in wizard is a modal dialog like the setup wizard:
// role="dialog" + aria-modal + a title, Escape and Back through the shared
// dialog stack (components/dialog-a11y.ts), and closing leaves the stack.
// The keyboard helper is mocked so its Escape callback can be fired directly.
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';

const h = vi.hoisted(() => ({
  hosts: [] as unknown[],
  escapes: [] as Array<() => void>,
  release: vi.fn(),
}));

vi.mock('../public-src/components/dialog-a11y.js', async importOriginal => ({
  ...(await importOriginal<typeof import('../public-src/components/dialog-a11y.js')>()),
  attachDialogKeyboard: (host: unknown, onEscape: () => void) => {
    h.hosts.push(host);
    h.escapes.push(onEscape);
    return { release: h.release };
  },
}));

// The start grind is asked from the server when the wizard opens; it never
// answers here, the setup step is not under test.
vi.mock('../public-src/api/library.js', async importOriginal => ({
  ...(await importOriginal<typeof import('../public-src/api/library.js')>()),
  getGrindSuggestion: vi.fn(() => new Promise(() => {})),
}));

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
g.navigator ??= { language: 'en-US' };

const classes = new Set<string>();
const modal = {
  style: {} as Record<string, string>,
  classList: { add: (c: string) => { classes.add(c); }, remove: (c: string) => { classes.delete(c); } },
};
g.document = {
  getElementById: (id: string) => (id === 'dialinWizardModal' ? modal : null),
};

const { S } = await import('../public-src/state/index.js');
const { openDialinWizard, closeDialinWizard } = await import('../public-src/views/dialin-wizard.js');

beforeEach(() => {
  S.dialinSession = null;
  h.hosts = [];
  h.escapes = [];
  h.release.mockClear();
  modal.style = {};
  classes.clear();
});

afterEach(() => {
  closeDialinWizard();
});

describe('guided dial-in wizard dialog (#2418)', () => {
  it('joins the shared dialog stack when it opens', () => {
    openDialinWizard();
    expect(modal.style.display).toBe('flex');
    expect(h.hosts).toEqual([modal]);
  });

  it('closes on Escape and leaves the dialog stack', () => {
    openDialinWizard();
    const escape = h.escapes[0];
    if (!escape) throw new Error('no Escape handler attached');
    escape();
    expect(modal.style.display).toBe('none');
    expect(classes.has('open')).toBe(false);
    expect(h.release).toHaveBeenCalledTimes(1);
  });

  it('is a labelled modal dialog in index.html', () => {
    const index = readFileSync(new URL('../public-src/index.html', import.meta.url), 'utf8');
    const tag = index.match(/<div id="dialinWizardModal"[^>]*>/)?.[0] ?? '';
    expect(tag).toContain('role="dialog"');
    expect(tag).toContain('aria-modal="true"');
    expect(tag).toContain('aria-labelledby="dialinWizardTitle"');
    expect(index).toContain('<h3 class="lib-sheet-bar-title" data-i18n="dialin_wizard_title" id="dialinWizardTitle">');
  });
});
