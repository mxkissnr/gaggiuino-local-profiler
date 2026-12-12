// #1954 — once the library names a default grinder, the guided dial-in
// wizard must not leak another grinder's numbers or another bean's.
//
// #2329: the start grind now comes from the server (getGrindSuggestion), so
// these cases mock that call; the start-grind rules themselves are tested in
// Go.
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';

vi.mock('../public-src/api/library.js', async importOriginal => ({
  ...(await importOriginal<typeof import('../public-src/api/library.js')>()),
  getGrindSuggestion: vi.fn(),
}));

// Same bridge as the sibling tests: state/index.ts and i18n.ts read
// localStorage/navigator at module load, and renderDialinWizard() returns
// early unless #dwBody exists — a modal-only fake document is enough.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
g.navigator ??= { language: 'en-US' };

const modalStub = (): { classList: { add: () => void; remove: () => void }; style: Record<string, string> } => ({
  classList: { add() {}, remove() {} },
  style: {},
});
g.document = {
  getElementById: (id: string) => (id === 'dialinWizardModal' ? modalStub() : null),
};

const { S } = await import('../public-src/state/index.js');
const { openDialinWizard, closeDialinWizard } = await import('../public-src/views/dialin-wizard.js');
const { getGrindSuggestion } = await import('../public-src/api/library.js');
const grindSuggestion = vi.mocked(getGrindSuggestion);

interface SessionView {
  beanId: number | null;
  bean: string;
  grinder: string;
  startGrind: number | string;
  pendingGrind: number | string;
  status: string;
}

function session(): SessionView {
  if (!S.dialinSession) throw new Error('dialin session was not created');
  return S.dialinSession as unknown as SessionView;
}

function library(grinders: { name: string; isDefault?: boolean }[], beans: unknown[]) {
  return { grinders, beans } as unknown as typeof S.coffeeLibrary;
}

function shots(value: unknown[]) {
  return value as unknown as typeof S.shots;
}

function suggestion(startGrind: string | null) {
  const empty = { grinder: '', grindSetting: '', dose: '' };
  return { combos: [], prefill: empty, recent: empty, startGrind };
}

// A suggestion the test releases by hand, to keep the request in flight.
function deferredSuggestion() {
  let release: (value: ReturnType<typeof suggestion>) => void = () => {};
  const promise = new Promise<ReturnType<typeof suggestion>>(resolve => { release = resolve; });
  return { promise, release };
}

// Lets every pending microtask settle, so an answered request has landed.
const flushTasks = (): Promise<void> => new Promise<void>(resolve => { setTimeout(resolve, 0); });

describe('dial-in wizard start grind with a default grinder (#1954)', () => {
  beforeEach(() => {
    S.dialinSession = null;
    S.shots = shots([]);
    grindSuggestion.mockReset();
    grindSuggestion.mockResolvedValue(null);
  });

  afterEach(() => {
    closeDialinWizard();
    S.dialinSession = null;
  });

  it('sets the default grinder but no start grind for a bean-less session', () => {
    S.coffeeLibrary = library(
      [{ name: 'New Grinder', isDefault: true }],
      [],
    );

    openDialinWizard();

    expect(session().grinder).toBe('New Grinder');
    expect(session().startGrind).toBe('');
  });

  // #1960: the setup step now fills its two library fields through the DOM
  // (_fillSetupFields) instead of rendering them as one markup string. This
  // file's fake document is the one place the setup step renders against a
  // page with no field elements, so pin that the new path handles them
  // missing: the wizard must still open and keep the flagged grinder.
  it('keeps the default grinder when the setup field elements are missing', () => {
    const body: { innerHTML: string } = { innerHTML: '' };
    g.document = {
      getElementById: (id: string) => {
        if (id === 'dialinWizardModal') return modalStub();
        if (id === 'dwBody') return body;
        return null;
      },
    };
    try {
      S.coffeeLibrary = library(
        [{ name: 'Old Grinder' }, { name: 'New Grinder', isDefault: true }],
        [{ id: 1, name: 'Bean A' }],
      );

      expect(() => openDialinWizard({ beanName: 'Bean A', beanId: 1 })).not.toThrow();
      expect(session().grinder).toBe('New Grinder');
      expect(session().startGrind).toBe('');
      // The setup step did render, so _fillSetupFields really ran.
      expect(body.innerHTML).toContain('dwGrinder');
    } finally {
      g.document = {
        getElementById: (id: string) => (id === 'dialinWizardModal' ? modalStub() : null),
      };
    }
  });

  it('fills the served start grind into a new session', async () => {
    S.coffeeLibrary = library(
      [{ name: 'New Grinder', isDefault: true }],
      [{ id: 1, name: 'Bean A' }],
    );
    grindSuggestion.mockResolvedValue(suggestion('24'));

    openDialinWizard({ beanName: 'Bean A', beanId: 1 });

    await vi.waitFor(() => expect(session().pendingGrind).toBe('24'));
    expect(session().startGrind).toBe('24');
    expect(grindSuggestion).toHaveBeenCalledWith({ beanId: 1, bean: 'Bean A', grinder: 'New Grinder' });
  });

  it('keeps a start grind the caller passed and asks nothing', async () => {
    S.coffeeLibrary = library(
      [{ name: 'New Grinder', isDefault: true }],
      [{ id: 1, name: 'Bean A' }],
    );

    // A start grind from the caller is final: the wizard inherits it as the
    // pending value and never asks the server to compute one.
    openDialinWizard({ beanName: 'Bean A', beanId: 1, startGrind: 33 });
    await flushTasks();

    expect(session().startGrind).toBe(33);
    expect(session().pendingGrind).toBe(33);
    expect(grindSuggestion).not.toHaveBeenCalled();
  });

  it('does not overwrite a start grind once the session left setup', async () => {
    const pending = deferredSuggestion();
    grindSuggestion.mockReturnValue(pending.promise);
    S.coffeeLibrary = library(
      [{ name: 'New Grinder', isDefault: true }],
      [{ id: 1, name: 'Bean A' }],
    );

    openDialinWizard({ beanName: 'Bean A', beanId: 1 });
    // The wizard moves on while the request is still in flight; the late
    // answer must not touch a session that is no longer in setup.
    session().status = 'active';
    pending.release(suggestion('24'));
    await flushTasks();

    expect(session().startGrind).toBe('');
    expect(session().pendingGrind).toBe('');
  });
});
