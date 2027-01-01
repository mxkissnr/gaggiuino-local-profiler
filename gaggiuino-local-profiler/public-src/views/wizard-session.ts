// Shared session/polling plumbing for the two dial-in wizards (#1622).
//
// The grind wizard (views/dialin-wizard.ts, #310) and the profile wizard
// (views/profile-dialin-wizard.ts, #313) serve different purposes and keep
// their own session shapes and renderers, but the persist/poll/candidate
// machinery around the session was near line-for-line identical. This module
// holds that shared part; each wizard instantiates the factory with its own
// state slot, localStorage key and override-input id.
//
// The localStorage keys are deliberately unchanged from the pre-consolidation
// copies so an in-progress dial-in survives the update.
import { S } from '../state/index.js';
import { setWatchedMachine } from '../sse.js';
import { textEntryFocused } from '../live-sync.js';
import { esc, html, joinHtml, scoreClass } from '../utils.js';
import type { Html } from '../utils.js';
import { safeLocalStorage } from '../storage.js';
import { grindSelectId } from './shots/grind-field.js';

const POLL_MS = 3000;

export interface WizardSessionConfig {
  // Which slot on S holds the session; both are typed Record<string, unknown>
  // in state/index.ts and narrowed by the caller's TSession.
  stateKey: 'dialinSession' | 'profileDialinSession';
  storageKey: string;
  // The manual-override <input> the poll must not re-render over.
  overrideInputId: string;
  // The machine whose shots the wizard waits for; null or undefined for the default one.
  machineId: () => number | null | undefined;
  // Renderer the poll tick calls when a re-render is safe.
  onTick: () => void;
}

export interface WizardSession<TSession, TShot> {
  session(): TSession | null;
  shots(): TShot[];
  persist(): void;
  startPoll(): void;
  stopPoll(): void;
  overrideHasValue(): boolean;
}

export function createWizardSession<TSession extends Record<string, unknown>, TShot>(
  { stateKey, storageKey, overrideInputId, machineId, onTick }: WizardSessionConfig,
): WizardSession<TSession, TShot> {
  let pollTimer: ReturnType<typeof setInterval> | null = null;

  const stopPoll = (): void => {
    if (pollTimer) clearInterval(pollTimer);
    pollTimer = null;
  };

  // A manual override value the user has typed but not yet committed: the poll
  // must not re-render the wizard over it.
  const overrideHasValue = (): boolean => {
    const input = document.getElementById(overrideInputId) as HTMLInputElement | null;
    if (document.activeElement && document.activeElement === document.getElementById(grindSelectId(overrideInputId))) return true;
    return input !== null && input.value !== '';
  };

  const startPoll = (): void => {
    stopPoll();
    // #2673: the server polls a machine other than the default one only while
    // it is watched. Without this its shot arrives with the next periodic sync.
    const id = machineId() ?? null;
    setWatchedMachine(S.machines.find(m => m.id === id)?.isDefault ? null : id);
    pollTimer = setInterval(() => {
      const s = S[stateKey];
      if (!s || s.status !== 'active') return;
      if (textEntryFocused() || overrideHasValue()) return;
      onTick();
    }, POLL_MS);
  };

  return {
    session: () => S[stateKey] as TSession | null,
    shots: () => S.shots as unknown as TShot[],
    persist: () => {
      const s = S[stateKey];
      if (s) safeLocalStorage.setItem(storageKey, JSON.stringify(s));
      else safeLocalStorage.removeItem(storageKey);
    },
    startPoll,
    stopPoll: () => {
      stopPoll();
      setWatchedMachine(null);
    },
    overrideHasValue,
  };
}

// ── Shared round helpers ───────────────────────────────────────────────────

export interface WizardCandidateSession {
  awaitingShotSince: number | null;
  // #2483: the highest shot id per machine (key String(machineId ?? 1))
  // when the wait started. Missing in a session saved before #2483.
  awaitingAfterIds?: Record<string, number> | null;
  // #2538: whether the whole shot list was loaded when the wait started;
  // missing in older sessions.
  awaitingListComplete?: boolean;
  dismissedShotIds?: number[];
  rounds: { shotId: number }[];
  candidateShotId: number | null;
}

export interface WizardShot {
  id?: number;
  machineId?: number | null;
  timestamp?: number;
  _trashed?: boolean;
}

// #2483: demo shots live at 900_000_000+ yet are stored under machine 1 (the
// machine_id default), so a demo seed would push machine 1's mark into that
// band and hide every real shot of that machine. Demo shots are excluded from
// both the mark and the candidate scan — hiding them only from the mark would
// make every demo shot look new and sort first.
const DEMO_SHOT_ID_BASE = 900_000_000;

function isDemoShotId(id: number): boolean {
  return id >= DEMO_SHOT_ID_BASE;
}

// #2483: shot ids live in per-machine ranges (machine N > 1 starts at
// N * 10_000_000), so the "seen so far" mark is kept per machine. A shot
// without machineId counts as machine 1.
export function newestShotIdsByMachine(
  shots: readonly { id?: number; machineId?: number | null }[],
): Record<string, number> {
  const marks: Record<string, number> = {};
  for (const sh of shots) {
    if (typeof sh.id !== 'number' || isDemoShotId(sh.id)) continue;
    const key = String(sh.machineId ?? 1);
    if (sh.id > (marks[key] ?? 0)) marks[key] = sh.id;
  }
  return marks;
}

// Starts waiting for the next shot. Every wait site of both wizards calls
// this, so the id mark is always written together with the waiting flag.
export function startAwaitingShot(s: WizardCandidateSession): void {
  s.awaitingShotSince = Math.floor(Date.now() / 1000);
  s.awaitingAfterIds = newestShotIdsByMachine(S.allShots);
  s.awaitingListComplete = S.allShotsLoaded;
}

// The newest not-yet-dismissed shot above its machine's id mark becomes the
// candidate round, identical in both wizards. #2483: detected by id, as the
// Live tab does, never by comparing the machine clock with the browser
// clock. A session saved before #2483 has no mark and keeps the old
// timestamp rule until its next wait starts. #2538: when the shot list was
// still loading at the wait start, a machine with no mark yet (its old shots
// may not have arrived) uses the timestamp rule instead of mark 0, so its
// whole history is not taken as new.
export function checkForCandidate<TSession extends WizardCandidateSession>(
  s: TSession,
  shots: readonly WizardShot[],
): void {
  if (!s.awaitingShotSince) return;
  const since = s.awaitingShotSince;
  const marks = s.awaitingAfterIds;
  const dismissed = new Set(s.dismissedShotIds || []);
  const already = new Set((s.rounds || []).map(r => r.shotId));
  const isNew = (sh: WizardShot): boolean => {
    const key = String(sh.machineId ?? 1);
    if (marks && (marks[key] !== undefined || s.awaitingListComplete !== false)) {
      return (sh.id as number) > (marks[key] ?? 0);
    }
    return typeof sh.timestamp === 'number' && sh.timestamp >= since;
  };
  const candidate = [...shots]
    .filter(sh => {
      const id = sh.id as number;
      return !sh._trashed && typeof sh.id === 'number' && !isDemoShotId(id)
        && isNew(sh) && !dismissed.has(id) && !already.has(id);
    })
    .sort((a, b) => (b.id as number) - (a.id as number))[0];
  if (candidate) s.candidateShotId = candidate.id as number;
}

export interface WizardScoredRound {
  score: number | null;
}

export function bestRound<TRound extends WizardScoredRound>(rounds: readonly TRound[] | null | undefined): TRound | null {
  const best = [...(rounds || [])]
    .filter(r => r.score != null)
    .sort((a, b) => (b.score as number) - (a.score as number))[0];
  return best ?? null;
}

// #2094: a round's score as a status badge on the shared score scale; a
// round without a score stays neutral.
export function scoreBadgeClass(score: number | null | undefined): string {
  return score == null ? 'badge' : `badge badge--${scoreClass(score)}`;
}

// The chip strip differs only in its label expression (grind number vs taste
// symptom), so the caller supplies that as `label`.
export function renderChips<TRound extends WizardScoredRound>(
  rounds: readonly TRound[] | null | undefined,
  label: (round: TRound) => Html,
): Html {
  if (!rounds?.length) return html``;
  return html`<div class="dw-chip-strip">${joinHtml(rounds.map(r =>
    html`<div class="${esc(scoreBadgeClass(r.score))}">${label(r)} → ${esc(r.score ?? '–')}</div>`
  ))}</div>`;
}
