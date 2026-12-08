// #1961 slice 3: the wizard reads the grinder's scale fresh on every action, so
// editing the scale mid-session changes the next pending grind at once.
import { describe, it, expect, beforeEach, afterEach } from 'vitest';

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
g.navigator ??= { language: 'en-US' };

const modalStub = (): { classList: { add: () => void; remove: () => void }; style: Record<string, string> } => ({
  classList: { add() {}, remove() {} },
  style: {},
});
// No #dwBody: the renderer returns early, so the action under test is all that runs.
g.document = {
  getElementById: (id: string) => (id === 'dialinWizardModal' ? modalStub() : null),
};

const { S } = await import('../public-src/state/index.js');
const { dialinAcceptNext, dialinBandFromShot, dialinNextGrindRequest } = await import('../public-src/views/dialin-wizard.js');

const GRINDER = 'Lagom';
const REVIEW_GRIND = 8.3;
const STEPLESS = { type: 'stepless', min: 0, max: 9, step: 0.1 };

interface SessionView {
  grinder: string;
  pendingGrind: number | string;
  status: string;
  rounds: { grindSetting: number; seconds: number }[];
  reviewRound: { grindSetting: number; seconds: number; shotId: number; score: number | null; ratio: number | null; channeling: boolean; suggestion?: Record<string, unknown> | null } | null;
  timeBand?: { low: number; high: number } | null;
}

// A session already waiting on confirmation of one 20 s shot at 8.3.
function startSession(scale: unknown): SessionView {
  S.coffeeLibrary = { grinders: [{ name: GRINDER, isDefault: true, scale }], beans: [] };
  const session = {
    id: Date.now(),
    startedAt: Date.now(),
    bean: 'Bean A',
    beanId: 1,
    grinder: GRINDER,
    dose: 18,
    targetRatio: 2,
    recipeId: null,
    startGrind: REVIEW_GRIND,
    rounds: [],
    pendingGrind: REVIEW_GRIND,
    candidateShotId: null,
    reviewRound: {
      grindSetting: REVIEW_GRIND,
      shotId: 42,
      score: 70,
      seconds: 20,
      ratio: null,
      channeling: false,
    },
    awaitingShotSince: null,
    status: 'active',
  };
  S.dialinSession = session;
  return session;
}

describe('the dial-in wizard shows the server next grind (#2372)', () => {
  beforeEach(() => { S.dialinSession = null; });

  afterEach(() => { S.dialinSession = null; });

  // The served finer answer wins over the old local rule: on a stepless
  // scale the pending grind is the formatted position the server sent.
  it('accepting moves to the served next grind on the grinder scale', () => {
    const session = startSession(STEPLESS);
    session.reviewRound!.suggestion = {
      type: 'finer', nextGrind: 8.1, delta: -0.2, reason: 'dialin_suggest_finer',
      band: { low: 25, high: 32 }, converged: false,
    };
    dialinAcceptNext();
    expect(session.pendingGrind).toBe('8.1');
    expect(session.rounds).toHaveLength(1);
    expect(session.reviewRound).toBeNull();
  });

  // Grinder without a scale: the served number is used as it is, not stringified
  // through a formatter.
  it('without a scale the served number becomes the pending grind', () => {
    const session = startSession(undefined);
    session.reviewRound!.suggestion = {
      type: 'finer', nextGrind: 8.1, delta: -0.2, reason: 'dialin_suggest_finer',
      band: { low: 25, high: 32 }, converged: false,
    };
    dialinAcceptNext();
    const pending = session.pendingGrind;
    expect(pending).toBe(8.1);
    expect(typeof pending).toBe('number');
    expect(session.rounds).toHaveLength(1);
    expect(session.reviewRound).toBeNull();
  });

  // The server marks the round as converged, so accepting it ends the session
  // instead of asking for another shot.
  it('a converged answer ends the session', () => {
    const session = startSession(STEPLESS);
    session.reviewRound!.suggestion = {
      type: 'converged', nextGrind: null, delta: 0, reason: 'dialin_converged_hold',
      band: { low: 25, high: 32 }, converged: true,
    };
    dialinAcceptNext();
    expect(session.status).toBe('converged');
    expect(session.pendingGrind).toBe(REVIEW_GRIND);
    expect(session.rounds).toHaveLength(1);
    expect(session.reviewRound).toBeNull();
  });

  // A failed or missing server answer leaves the pending grind alone and keeps
  // the session active.
  it('a round without a served answer keeps the pending grind', () => {
    const session = startSession(STEPLESS);
    session.reviewRound!.suggestion = null;
    dialinAcceptNext();
    const pending = session.pendingGrind;
    expect(pending).toBe(8.3);
    expect(session.status).toBe('active');
    expect(session.rounds).toHaveLength(1);
    expect(session.reviewRound).toBeNull();
  });

  // The request carries what the server needs: the grinder, the session's time
  // band and every round with the grind position it was pulled at.
  it('the request carries the grinder, the session band and every round', () => {
    const session = startSession(STEPLESS);
    session.timeBand = { low: 40, high: 48 };
    type ReqArgs = Parameters<typeof dialinNextGrindRequest>;
    const rounds = [session.reviewRound] as unknown as ReqArgs[1];
    const req = dialinNextGrindRequest(session as unknown as ReqArgs[0], rounds);
    expect(req.grinder).toBe('Lagom');
    expect(req.band).toEqual({ low: 40, high: 48 });
    expect(req.rounds).toEqual([{ shotId: 42, grindSetting: 8.3 }]);
    expect(req).toEqual({
      grinder: 'Lagom',
      band: { low: 40, high: 48 },
      rounds: [{ shotId: 42, grindSetting: 8.3 }],
    });

    session.timeBand = null;
    const noBand = dialinNextGrindRequest(session as unknown as ReqArgs[0], rounds);
    expect(noBand.band).toBeNull();
  });
});

describe('the dial-in band follows the profile window (#1504)', () => {
  beforeEach(() => { S.dialinSession = null; });
  afterEach(() => { S.dialinSession = null; });

  it("dialinBandFromShot reads the shot's window", () => {
    expect(dialinBandFromShot({ timeTarget: { minS: 40, maxS: 48 } })).toEqual({ low: 40, high: 48 });
    expect(dialinBandFromShot({ timeTarget: null })).toBeNull();
    expect(dialinBandFromShot({})).toBeNull();
    expect(dialinBandFromShot(null)).toBeNull();
    expect(dialinBandFromShot(undefined)).toBeNull();
    expect(dialinBandFromShot({ timeTarget: { minS: 48, maxS: 48 } })).toBeNull();
    expect(dialinBandFromShot({ timeTarget: { minS: 48, maxS: 40 } })).toBeNull();
    expect(dialinBandFromShot({ timeTarget: { minS: Number.NaN, maxS: 48 } })).toBeNull();
  });
});
