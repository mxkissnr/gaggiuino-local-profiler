import { describe, it, expect, beforeEach, vi } from 'vitest';

// The tests watch toasts on their window stub.
vi.mock('../public-src/components/toast.js', () => ({
  showToast: (...args: unknown[]) => { (globalThis as unknown as { window?: { showToast?: (...a: unknown[]) => void } }).window?.showToast?.(...args); },
}));

// profile-dialin-wizard.ts imports state/index.ts/i18n.ts/api/transport.ts, which read
// localStorage/navigator at module load time — stub the minimum browser
// globals needed so the module graph can be imported under vitest's node
// environment (same pattern as test/library-profile-editor.test.ts).
// vitest's node environment has no browser globals; stub them through a loose
// view of globalThis (the same bridge the other typed fixtures use).
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator    ??= { language: 'en-US' };

const { S } = await import('../public-src/state/index.js');
const apiModule = await import('../public-src/api/transport.js');
const fetchSpy = vi.spyOn(apiModule, 'apiFetch');
const shotsApi = await import('../public-src/api/shots.js');
const nextSpy = vi.spyOn(shotsApi, 'getProfileDialinNext');
const { profileDialinOverride, openProfileDialinWizard, closeProfileDialinWizard, startProfileDialinFromList,
  profileDialinToggleSymptom, profileDialinAcceptNext, profileDialinEnd, renderProfileDialinWizard } = await import('../public-src/views/profile-dialin-wizard.js');
const { t } = await import('../public-src/i18n.js');

type NextBody = Parameters<typeof shotsApi.getProfileDialinNext>[0];

// The server's answer for a waterTemperature suggestion 92 -> override (or 94):
// the wizard sends answer.nextProfile to the machine and records the change.
function fakeNext(body: NextBody): Promise<Awaited<ReturnType<typeof shotsApi.getProfileDialinNext>>> {
  const value = body.override ?? 94;
  return Promise.resolve({
    status: 200,
    answer: {
      suggestion: {
        type: 'adjust', symptom: 'bitter', phaseIndex: null, phaseName: null, field: 'waterTemperature', unit: 'C',
        oldValue: 92, newValue: value, delta: value - 92, min: 85, max: 96, reason: 'profile_dialin_reason_bitter_temp',
      },
      appliedAdjustment: { phaseIndex: null, field: 'waterTemperature', delta: value - 92 },
      nextProfile: { ...body.profile, waterTemperature: value },
      converged: false,
      convergenceReason: '',
    },
  });
}

// _sendUpdatedProfile isn't exported — drive the race through
// profileDialinOverride(), the exported click handler that calls it.
// profileDialinOverride() reads its target value off #pdwOverrideInput
// synchronously (before any await), so a fake input whose .value we mutate
// between the two overlapping calls lets each call compute a distinct
// nextProfile, the same "fake minimal document" approach used elsewhere in
// this suite instead of pulling in jsdom.
function fakeDocument(overrideValue: string) {
  const input = { value: overrideValue };
  return {
    getElementById: (id: string) => (id === 'pdwOverrideInput' ? input : undefined),
    querySelectorAll: () => [],
  };
}

// state/index.ts types the session as Record<string, unknown>; name only the
// fields this test reads after the two racing calls settle.
interface DialinSessionView {
  profile: { waterTemperature: number };
  rounds: { appliedAdjustment: { delta: number } }[];
}

describe('profileDialinOverride / _sendUpdatedProfile (#521 race)', () => {
  beforeEach(() => {
    fetchSpy.mockReset();
    nextSpy.mockReset();
    nextSpy.mockImplementation(fakeNext);
    S.profileDialinSession = {
      profileId: 42,
      profile: { waterTemperature: 92 },
      rounds: [],
      reviewRound: {
        shotId: 1,
        score: 70,
        suggestion: {
          type: 'adjust', phaseIndex: null, field: 'waterTemperature',
          oldValue: 92, unit: 'C', reason: 'test_reason',
        },
      },
      pendingSymptoms: [],
      candidateShotId: null,
      status: 'active',
    };
  });

  it('the later-fired override call wins even when its PUT resolves before the earlier call\'s', async () => {
    let resolveA!: (value: Response) => void;
    let resolveB!: (value: Response) => void;
    const pA = new Promise<Response>(res => { resolveA = res; });
    const pB = new Promise<Response>(res => { resolveB = res; });
    fetchSpy.mockImplementationOnce(() => pA); // call A — fired first, target 94
    fetchSpy.mockImplementationOnce(() => pB); // call B — fired second (still while A pending), target 96

    g.document = fakeDocument('94');
    const callA = profileDialinOverride();

    g.document = fakeDocument('96');
    const callB = profileDialinOverride();

    // B (the later-fired call) resolves first...
    resolveB({ ok: true } as unknown as Response);
    await callB;
    // ...and A's stale response arrives after — it must not clobber B's write.
    resolveA({ ok: true } as unknown as Response);
    await callA;

    const session = S.profileDialinSession as unknown as DialinSessionView;
    expect(session.profile.waterTemperature).toBe(96);
    // Only B's round should have been recorded — A's write lost the race and
    // bailed out via `if (!ok) return;` before pushing its round.
    expect(session.rounds).toHaveLength(1);
    expect(session.rounds.at(0)?.appliedAdjustment.delta).toBe(4); // 96 - 92
  });
});

// The 3s poll re-renders the whole modal, which would clear a manual override
// value already typed into #pdwOverrideInput. The poll must hold the render back
// until the input is empty again.
describe('profile dial-in poll holds back while the override input has a value', () => {
  let renders = 0;

  function pollDocument(input: { value: string }): Record<string, unknown> {
    const modal = { classList: { add: () => {}, remove: () => {} }, style: {} as Record<string, string> };
    const body = {
      get innerHTML(): string { return ''; },
      set innerHTML(_value: string) { renders++; },
    };
    return {
      activeElement: null,
      getElementById: (id: string) => {
        if (id === 'pdwOverrideInput') return input;
        if (id === 'pdwBody') return body;
        if (id === 'profileDialinWizardModal') return modal;
        return undefined;
      },
      querySelectorAll: () => [],
    };
  }

  it('skips the re-render while the override holds a value, renders once it is cleared', async () => {
    vi.useFakeTimers();
    renders = 0;
    try {
      const input = { value: '' };
      g.document = pollDocument(input);
      S.profileDialinSession = {
        id: 1, startedAt: 1, profileId: 42, profileName: 'P',
        profile: { id: 42, name: 'P', phases: [] },
        rounds: [],
        reviewRound: {
          shotId: 1, score: 70,
          suggestion: {
            type: 'adjust', phaseIndex: null, field: 'waterTemperature',
            oldValue: 92, newValue: 94, unit: 'C', reason: 'test_reason',
          },
        },
        pendingSymptoms: [], candidateShotId: null, dismissedShotIds: [], awaitingShotSince: 0,
        status: 'active',
      };

      openProfileDialinWizard({ id: 42, name: 'P', phases: [] });
      const afterOpen = renders;
      expect(afterOpen).toBeGreaterThan(0);

      input.value = '94';
      await vi.advanceTimersByTimeAsync(3000);
      expect(renders).toBe(afterOpen);

      input.value = '';
      await vi.advanceTimersByTimeAsync(3000);
      expect(renders).toBe(afterOpen + 1);
    } finally {
      closeProfileDialinWizard();
      vi.useRealTimers();
    }
  });
});

// #1605: a dial-in started from the profile list must target the machine the
// list was showing (the active machine) — both the profile GET and every round
// PUT — even if the active machine changes mid-session.
describe('profile dial-in captures the machine it was started for (#1605)', () => {
  function dialinDocument(overrideValue: string): Record<string, unknown> {
    const input = { value: overrideValue };
    const modal = { classList: { add: () => {}, remove: () => {} }, style: {} as Record<string, string> };
    return {
      // #pdwBody absent -> renderProfileDialinWizard() bails on the first lookup.
      getElementById: (id: string) => {
        if (id === 'pdwOverrideInput') return input;
        if (id === 'profileDialinWizardModal') return modal;
        return undefined;
      },
      querySelectorAll: () => [],
    };
  }

  // The two requests the wizard makes against the machine: GET the full profile
  // (startProfileDialinFromList), then PUT one round's adjustment
  // (profileDialinOverride, which calls the unexported _sendUpdatedProfile).
  async function startAndSendOneRound(): Promise<void> {
    g.document = dialinDocument('94');
    fetchSpy.mockResolvedValueOnce({
      ok: true,
      json: () => Promise.resolve({ id: 42, name: 'Turbo', waterTemperature: 92, phases: [] }),
    } as unknown as Response);
    fetchSpy.mockResolvedValueOnce({ ok: true, json: () => Promise.resolve({}) } as unknown as Response);

    await startProfileDialinFromList(42);
    S.profileDialinSession!.reviewRound = {
      shotId: 1, score: 70,
      suggestion: {
        type: 'adjust', phaseIndex: null, field: 'waterTemperature',
        oldValue: 92, unit: 'C', reason: 'test_reason',
      },
    };
    await profileDialinOverride();
    closeProfileDialinWizard();
  }

  beforeEach(() => {
    fetchSpy.mockReset();
    nextSpy.mockReset();
    nextSpy.mockImplementation(fakeNext);
    S.profileDialinSession = null;
  });

  it('carries machineId on the profile GET and the round PUT when a machine is active', async () => {
    S.activeMachineId = 2;
    await startAndSendOneRound();

    expect(String(fetchSpy.mock.calls[0]?.[0])).toBe('api/machine/profile/42?machineId=2');
    const put = fetchSpy.mock.calls[1];
    expect(String(put?.[0])).toBe('api/machine/profile/42');
    const body = JSON.parse((put?.[1] as RequestInit).body as string) as { machineId?: number };
    expect(body.machineId).toBe(2);
  });

  it("carries no machineId when the active machine is 'all'", async () => {
    S.activeMachineId = 'all';
    await startAndSendOneRound();

    expect(String(fetchSpy.mock.calls[0]?.[0])).toBe('api/machine/profile/42');
    const put = fetchSpy.mock.calls[1];
    const body = JSON.parse((put?.[1] as RequestInit).body as string) as Record<string, unknown>;
    expect('machineId' in body).toBe(false);
  });

  it('startProfileDialinFromList shows the not-stored toast on a 503 and opens no wizard', async () => {
    g.document = dialinDocument('94');
    g.window = { showToast: vi.fn() };
    S.activeMachineId = 2;
    fetchSpy.mockResolvedValueOnce({
      ok: false,
      status: 503,
      json: () => Promise.resolve({ error: 'x' }),
    } as unknown as Response);

    await startProfileDialinFromList(42);

    expect(S.profileDialinSession).toBeNull();
    expect((g.window as { showToast: ReturnType<typeof vi.fn> }).showToast)
      .toHaveBeenCalledWith(t('profile_not_stored_offline'));
    expect(fetchSpy).toHaveBeenCalledTimes(1);
  });
});

// #2482: the server decides the suggestion, the adjusted profile and
// convergence; the wizard sends the picks and renders the answer.
describe('profile dial-in asks the server (#2482)', () => {
  function roundDocument(overrideValue: string): { body: { innerHTML: string }; input: Record<string, unknown>; doc: Record<string, unknown> } {
    const body = { innerHTML: '' };
    const input: Record<string, unknown> = {
      value: overrideValue, style: {},
      setAttribute: vi.fn(), removeAttribute: vi.fn(), focus: vi.fn(), addEventListener: vi.fn(), removeEventListener: vi.fn(),
    };
    const doc = {
      activeElement: null,
      getElementById: (id: string) => (id === 'pdwBody' ? body : id === 'pdwOverrideInput' ? input : undefined),
      querySelectorAll: () => [],
    };
    return { body, input, doc };
  }

  function reviewSession(): void {
    S.profileDialinSession = {
      id: 1, startedAt: 1, profileId: 42, profileName: 'P', machineId: null,
      profile: { id: 42, name: 'P', waterTemperature: 92, phases: [] },
      rounds: [{ symptom: 'sour', score: 90, shotId: 7, appliedAdjustment: null }],
      reviewRound: { shotId: 8, score: 85, suggestion: null },
      pendingSymptoms: [], candidateShotId: null, dismissedShotIds: [], awaitingShotSince: 0,
      status: 'active',
    };
  }

  beforeEach(() => {
    fetchSpy.mockReset();
    nextSpy.mockReset();
    g.window = { showToast: vi.fn() };
    reviewSession();
  });

  it('shows the loading line while the server works out the suggestion, then its text', async () => {
    const { body, doc } = roundDocument('');
    g.document = doc;
    let release!: () => void;
    nextSpy.mockImplementation(b => new Promise(res => { release = () => { void fakeNext(b).then(res); }; }));

    profileDialinToggleSymptom('bitter');
    expect(body.innerHTML).toContain(t('please_wait'));

    release();
    await vi.waitFor(() => { expect(body.innerHTML).toContain('92 → 94'); });
    expect(body.innerHTML).toContain('min="85" max="96"');
    expect(body.innerHTML).not.toContain(t('please_wait'));
  });

  it('sends rounds without their local score and the picked symptoms', async () => {
    const { doc } = roundDocument('');
    g.document = doc;
    nextSpy.mockImplementation(fakeNext);

    profileDialinToggleSymptom('bitter');
    await vi.waitFor(() => { expect(nextSpy).toHaveBeenCalledTimes(1); });
    const sent = nextSpy.mock.calls[0]?.[0];
    expect(sent?.shotId).toBe(8);
    expect(sent?.symptoms).toEqual(['bitter']);
    expect(sent?.override).toBeNull();
    expect(sent?.rounds).toEqual([{ shotId: 7, symptom: 'sour', appliedAdjustment: null }]);
  });

  it('shows the error line when the suggestion request fails', async () => {
    const { body, doc } = roundDocument('');
    g.document = doc;
    nextSpy.mockResolvedValue({ answer: null, status: 500 });

    profileDialinToggleSymptom('bitter');
    await vi.waitFor(() => { expect(body.innerHTML).toContain(t('mbk_err_generic')); });
  });

  it('marks an override outside the field limits invalid and sends nothing to the machine', async () => {
    const { input, doc } = roundDocument('120');
    g.document = doc;
    nextSpy.mockResolvedValue({ answer: null, status: 400 });
    S.profileDialinSession!.reviewRound = { shotId: 8, score: 85, suggestion: (await fakeNext({ profile: {}, shotId: 8, symptoms: ['bitter'] })).answer!.suggestion };

    await profileDialinOverride();

    expect(input.setAttribute).toHaveBeenCalledWith('aria-invalid', 'true');
    expect(fetchSpy).not.toHaveBeenCalled();
    expect((S.profileDialinSession as unknown as { rounds: unknown[] }).rounds).toHaveLength(1);
  });

  it('ends the session with the server convergence reason', async () => {
    const { body, doc } = roundDocument('');
    g.document = doc;
    nextSpy.mockResolvedValue({
      status: 200,
      answer: {
        suggestion: { type: 'hold', symptom: 'balanced', phaseIndex: null, phaseName: null, field: null, unit: '', oldValue: null, newValue: null, delta: 0, min: null, max: null, reason: 'profile_dialin_reason_balanced' },
        appliedAdjustment: null, nextProfile: {}, converged: true, convergenceReason: 'profile_dialin_converged_score',
      },
    });
    S.profileDialinSession!.pendingSymptoms = ['balanced'];
    S.profileDialinSession!.reviewRound = { shotId: 8, score: 85, suggestion: { type: 'hold', reason: 'profile_dialin_reason_balanced' } };

    await profileDialinAcceptNext();

    const s = S.profileDialinSession as unknown as { status: string; convergenceReason: string; rounds: { appliedAdjustment: unknown }[] };
    expect(s.status).toBe('converged');
    expect(s.convergenceReason).toBe('profile_dialin_converged_score');
    expect(s.rounds.at(-1)?.appliedAdjustment).toBeNull();
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(body.innerHTML).toContain(t('profile_dialin_converged_score'));
  });

  it('drops the accepted change when the taste picks change while the server answers', async () => {
    const { doc } = roundDocument('');
    g.document = doc;
    fetchSpy.mockResolvedValue({ ok: true, json: () => Promise.resolve({}) } as unknown as Response);
    nextSpy.mockImplementation(fakeNext);
    let release!: () => void;
    nextSpy.mockImplementationOnce(b => new Promise(res => { release = () => { void fakeNext(b).then(res); }; }));
    const suggestion = (await fakeNext({ profile: {}, shotId: 8, symptoms: ['bitter'] })).answer!.suggestion;
    const s = S.profileDialinSession as Record<string, unknown>;
    const reviewRound = { shotId: 8, score: 85, suggestion };
    s.pendingSymptoms = ['bitter'];
    s.reviewRound = reviewRound;
    s.profile = { id: 42, name: 'P', waterTemperature: 92, phases: [] };

    const commit = profileDialinAcceptNext();
    profileDialinToggleSymptom('sour');
    release();
    await commit;
    await vi.waitFor(() => { expect(nextSpy).toHaveBeenCalledTimes(2); });

    expect(fetchSpy).not.toHaveBeenCalled();
    expect((s.rounds as unknown[]).length).toBe(1);
    expect((s.profile as { waterTemperature: number }).waterTemperature).toBe(92);
    expect((s.reviewRound as { shotId: number }).shotId).toBe(8);
    expect(s.pendingSymptoms).toEqual(['bitter', 'sour']);
  });

  it('drops the accepted change when the session ends while the server answers', async () => {
    const { doc } = roundDocument('');
    g.document = doc;
    fetchSpy.mockResolvedValue({ ok: true, json: () => Promise.resolve({}) } as unknown as Response);
    nextSpy.mockImplementation(fakeNext);
    let release!: () => void;
    nextSpy.mockImplementationOnce(b => new Promise(res => { release = () => { void fakeNext(b).then(res); }; }));
    const suggestion = (await fakeNext({ profile: {}, shotId: 8, symptoms: ['bitter'] })).answer!.suggestion;
    const s = S.profileDialinSession as Record<string, unknown>;
    s.pendingSymptoms = ['bitter'];
    s.reviewRound = { shotId: 8, score: 85, suggestion };

    const commit = profileDialinAcceptNext();
    profileDialinEnd();
    release();
    await commit;

    expect(fetchSpy).not.toHaveBeenCalled();
    expect((s.rounds as unknown[]).length).toBe(1);
    expect(s.status).toBe('ended');
    expect(s.convergenceReason).toBeUndefined();
  });
});

it('does not call a profile session dialed in when the round limit ended it (#2581)', () => {
  const body = { innerHTML: '' };
  g.document = { getElementById: (id: string) => (id === 'pdwBody' ? body : null), querySelectorAll: () => [] };
  const summary = (convergenceReason: string): string => {
    S.profileDialinSession = { status: 'converged', convergenceReason, rounds: [{ symptom: 'sour', score: 59, shotId: 5, appliedAdjustment: null }] };
    renderProfileDialinWizard();
    return body.innerHTML;
  };
  expect(summary('profile_dialin_converged_balanced')).toContain(t('dialin_wizard_converged_title'));
  expect(summary('profile_dialin_safety_valve')).not.toContain(t('dialin_wizard_converged_title'));
});
