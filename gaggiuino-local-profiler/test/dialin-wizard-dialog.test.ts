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
const body = { innerHTML: '' };
const startLabel = { textContent: '', dataset: {} as Record<string, string> };
g.document = {
  getElementById: (id: string) => (id === 'dialinWizardModal' ? modal : id === 'dwBody' ? body : id === 'startDialinWizardLabel' ? startLabel : null),
};

const { S } = await import('../public-src/state/index.js');
const { t } = await import('../public-src/i18n.js');
const { openDialinWizard, closeDialinWizard, startDialinFromBean, renderDialinWizard } = await import('../public-src/views/dialin-wizard.js');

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

describe('guided dial-in session (#2581)', () => {
  const active = { status: 'active', bean: 'A', beanId: 1, grinder: '', rounds: [], pendingGrind: '10', candidateShotId: null, reviewRound: null, awaitingShotSince: null, targetRatio: 2 };

  it("opens another bean's setup and continues the session of the same bean", () => {
    S.coffeeLibrary = { beans: [{ id: 1, name: 'A' }, { id: 2, name: 'B' }], grinders: [] };
    S.dialinSession = { ...active };
    startDialinFromBean(1);
    expect(S.dialinSession).toMatchObject({ status: 'active', beanId: 1 });
    try { startDialinFromBean(2); } catch { /* the setup fields need a real DOM */ }
    expect(S.dialinSession).toMatchObject({ status: 'setup', beanId: 2 });
  });

  it('labels the start button by whether a session is running (#2673)', () => {
    S.dialinSession = { ...active };
    closeDialinWizard();
    expect(startLabel).toEqual({ textContent: t('dialin_wizard_continue_btn'), dataset: { i18n: 'dialin_wizard_continue_btn' } });
    S.dialinSession = { ...active, status: 'ended' };
    closeDialinWizard();
    expect(startLabel.textContent).toBe(t('dialin_wizard_start_btn'));
  });

  it('does not call a session dialed in when the round limit ended it', () => {
    const summary = (reason: string): string => {
      const round = { grindSetting: 8, shotId: 5, score: 59, seconds: 15, ratio: 2, channeling: false, suggestion: { type: 'x', reason, converged: true } };
      S.dialinSession = { ...active, status: 'converged', rounds: [round] };
      renderDialinWizard();
      return body.innerHTML;
    };
    expect(summary('dialin_converged_hold')).toContain(t('dialin_wizard_converged_title'));
    const limit = summary('dialin_safety_valve');
    expect(limit).toContain(t('dialin_wizard_summary_title'));
    expect(limit).not.toContain(t('dialin_wizard_converged_title'));
    expect(limit).toContain(t('lib_sheet_close'));
  });
});
