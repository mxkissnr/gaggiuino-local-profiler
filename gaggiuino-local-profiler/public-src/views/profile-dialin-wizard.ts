// Profile Dial-In wizard (#313) — sibling to dialin-wizard.ts (the grind
// wizard), same session/polling/candidate-confirm architecture, adapted for
// tuning a machine profile's phases instead of a single grind number.
//
// v1 SCOPE: the primary tuning signal is a manual taste-symptom pick per
// round (sour/balanced/bitter/watery/channeling). The server decides the
// phase/field adjustment, the adjusted profile and convergence (POST
// /api/dialin/profile-next, #2482); this view only sends the picks and renders
// the answer. shot.profile.phases is intentionally NOT parsed here — its
// field shape is unverified against real hardware.
//
// Every accepted round PUTs the updated profile straight back to the
// machine (api/machine/profile/:id) before the next round starts waiting —
// there's no separate "save" step, the machine is always in sync with the
// session's current profile.
import { S, concreteActiveMachineId } from '../state/index.js';
import { t, tHtml }        from '../i18n.js';
import * as machinesApi from '../api/machines.js';
import { loadProfileForEditing } from './library-profile-editor.js';
import { esc, html, joinHtml } from '../utils.js';
import type { Html } from '../utils.js';
import { calcShotScore } from './shots/utils.js';
import type { ShotLike } from './shots/utils.js';
import { _miniShotChart } from './shots/grind.js';
import { markFieldInvalid } from '../components/field-error.js';
import { getProfileDialinNext } from '../api/shots.js';
import type { ProfileDialinAnswer, ProfileDialinRequest, ProfileDialinSuggestion } from '../api/shots.js';
import { bestRound, checkForCandidate, createWizardSession, renderChips, scoreBadgeClass, startAwaitingShot } from './wizard-session.js';
import { getShotCurve, getRawCurve } from '../shot-curves.js';
import { showToast } from '../components/toast.js';

// state/index.ts types the session as Record<string, unknown> and shot rows
// as metadata-only ShotMeta; these aliases name the fields this wizard
// actually reads/writes, same pattern as views/dialin-wizard.ts.
interface ProfileDialinShotRow extends ShotLike {
  _trashed?: boolean;
}

interface ProfileDialinRound {
  symptom?: string | undefined;
  score: number | null;
  shotId: number;
  appliedAdjustment: { phaseIndex: number | null; field: string | null; delta: number } | null;
}

interface ProfileDialinReviewRound {
  shotId: number;
  score: number | null;
  suggestion: ProfileDialinSuggestion | null;
}

// The full profile object as returned by GET /api/machine/profile/:id (must
// include a real `id` — dial-in PUTs updates back to that id).
interface DialinProfile {
  id?: string | number | null | undefined;
  name?: string | null | undefined;
  [key: string]: unknown;
}

interface ProfileDialinSession extends Record<string, unknown> {
  id: number;
  startedAt: number;
  profileId: string | number;
  // The machine the dial-in was started for; null/undefined means "no explicit
  // machine" ('all'/none selected), so the backend targets the default machine.
  machineId?: number | null;
  profileName: string;
  profile: DialinProfile;
  rounds: ProfileDialinRound[];
  reviewRound: ProfileDialinReviewRound | null;
  pendingSymptoms: string[];
  candidateShotId: number | null;
  dismissedShotIds: number[];
  awaitingShotSince: number | null;
  awaitingAfterIds?: Record<string, number> | null;
  awaitingListComplete?: boolean;
  status: string;
  // The server's text key for why the session converged (#2482); missing in
  // sessions stored before it, which then show no reason line.
  convergenceReason?: string | null;
  _profileReqToken?: number;
}

const wizard = createWizardSession<ProfileDialinSession, ProfileDialinShotRow>({
  stateKey: 'profileDialinSession',
  storageKey: 'glp_profile_dialin_session',
  overrideInputId: 'pdwOverrideInput',
  machineId: () => (S.profileDialinSession as ProfileDialinSession | null)?.machineId ?? null,
  onTick: renderProfileDialinWizard,
});

// Every text key the server's answer may carry (#2482); anything else is not
// rendered.
const PROFILE_DIALIN_REASONS: readonly string[] = [
  'profile_dialin_reason_balanced', 'profile_dialin_reason_at_limit', 'profile_dialin_no_rounds',
  'profile_dialin_reason_sour_preinf_time', 'profile_dialin_reason_sour_ramp_pressure',
  'profile_dialin_reason_bitter_temp', 'profile_dialin_reason_bitter_ramp_pressure',
  'profile_dialin_reason_bitter_decline_time', 'profile_dialin_reason_watery_ratio',
  'profile_dialin_reason_watery_decline_restriction', 'profile_dialin_reason_channeling_preinf_time',
  'profile_dialin_reason_channeling_preinf_pressure', 'profile_dialin_converged_balanced',
  'profile_dialin_converged_score', 'profile_dialin_safety_valve',
];

function _knownKey(key: string | null | undefined): string | null {
  return key && PROFILE_DIALIN_REASONS.includes(key) ? key : null;
}

// Transient state of the suggestion request for the round under review (not
// persisted): the token changes on every pick change and therefore marks both
// a pending suggestion answer and a pending Accept/Override as stale.
let _suggestToken = 0;
let _suggestState: 'idle' | 'loading' | 'error' = 'idle';

// The server request for the round under review. Rounds carry only the
// fields the rule reads, so a stored round's local score is never sent.
function _nextRequest(s: ProfileDialinSession, rr: ProfileDialinReviewRound, override: number | null): ProfileDialinRequest {
  return {
    profile: s.profile,
    rounds: s.rounds.map(r => ({
      shotId: r.shotId,
      symptom: r.symptom ?? '',
      appliedAdjustment: r.appliedAdjustment
        ? { phaseIndex: r.appliedAdjustment.phaseIndex, field: r.appliedAdjustment.field ?? '', delta: r.appliedAdjustment.delta }
        : null,
    })),
    shotId: rr.shotId,
    symptoms: (s.pendingSymptoms || []) as ProfileDialinRequest['symptoms'],
    override,
  };
}

async function _fetchNext(s: ProfileDialinSession, rr: ProfileDialinReviewRound, override: number | null): Promise<{ answer: ProfileDialinAnswer | null; status: number }> {
  try {
    return await getProfileDialinNext(_nextRequest(s, rr, override));
  } catch {
    return { answer: null, status: 0 };
  }
}

// ── Open / close ────────────────────────────────────────────────────────

// profile: the full profile object as returned by GET /api/machine/profile/:id
// (must include a real `id` — dial-in PUTs updates back to that id).
export function openProfileDialinWizard(profile: DialinProfile | null | undefined, machineId?: number | null): void {
  if (!profile?.id) return;
  if (!S.profileDialinSession || S.profileDialinSession.status !== 'active' || S.profileDialinSession.profileId !== profile.id) {
    S.profileDialinSession = {
      id: Date.now(),
      startedAt: Date.now(),
      profileId: profile.id,
      machineId: machineId ?? null,
      profileName: profile.name || '',
      profile,
      rounds: [],
      reviewRound: null,
      pendingSymptoms: [],
      candidateShotId: null,
      dismissedShotIds: [],
      awaitingShotSince: null,
      status: 'active',
    };
    startAwaitingShot(S.profileDialinSession as ProfileDialinSession);
    wizard.persist();
  }
  const modal = document.getElementById('profileDialinWizardModal') as HTMLElement;
  modal.classList.add('open');
  modal.style.display = 'flex';
  renderProfileDialinWizard();
  wizard.startPoll();
}

// Profile-list entry point ("🎯" row action) — fetches the full profile
// (the list only holds {id, name}) before opening, since dial-in needs the
// real phases to compute suggestions against.
export async function startProfileDialinFromList(id: string | number): Promise<void> {
  const machineId = concreteActiveMachineId();
  const profile = await loadProfileForEditing(id, machineId ?? undefined, 'profile_load_error');
  if (!profile) return;
  openProfileDialinWizard(profile, machineId);
}

export function closeProfileDialinWizard(): void {
  const modal = document.getElementById('profileDialinWizardModal') as HTMLElement;
  modal.classList.remove('open');
  modal.style.display = 'none';
  wizard.stopPoll();
}

export function profileDialinClose(): void {
  closeProfileDialinWizard();
}

// ── Actions (data-action wiring, see boot/delegation.ts) ──────────────────────────

// Toggles a symptom in the current round's pending pick set. "balanced" is
// exclusive with every other symptom (balanced only ever wins alone in the
// server's priority table). Each change asks the server for the suggestion.
export function profileDialinToggleSymptom(symptom: string | undefined): void {
  const s = wizard.session();
  if (!s || !s.reviewRound) return;
  // The symptom buttons always carry data-symptom (see boot/delegation.ts's [data-action]
  // handler), so this narrows to the value the untyped .js already handled.
  const sym = symptom as string;
  let picks = s.pendingSymptoms || [];
  if (sym === 'balanced') {
    picks = picks.includes('balanced') ? [] : ['balanced'];
  } else {
    picks = picks.includes('balanced') ? [sym] : (picks.includes(sym) ? picks.filter(p => p !== sym) : [...picks, sym]);
  }
  s.pendingSymptoms = picks;
  s.reviewRound.suggestion = null;
  _suggestState = picks.length ? 'loading' : 'idle';
  const token = ++_suggestToken;
  wizard.persist();
  renderProfileDialinWizard();
  if (picks.length) void _refreshSuggestion(s, s.reviewRound, token);
}

async function _refreshSuggestion(s: ProfileDialinSession, rr: ProfileDialinReviewRound, token: number): Promise<void> {
  const { answer } = await _fetchNext(s, rr, null);
  if (token !== _suggestToken || s.reviewRound !== rr) return;
  rr.suggestion = answer?.suggestion ?? null;
  _suggestState = answer ? 'idle' : 'error';
  wizard.persist();
  renderProfileDialinWizard();
}

// Guards against a double-click firing profileDialinAcceptNext()/
// profileDialinOverride() again before the first PUT resolves — the token
// lives on the session object `s` itself (not a module-level counter, since
// `s` is the single shared S.profileDialinSession instance callers pass in).
// Only the call that is still current when its response lands writes
// s.profile; a superseded call returns false without a toast (its PUT still
// reached the machine, but the newer call's profile is authoritative).
async function _sendUpdatedProfile(s: ProfileDialinSession, nextProfile: DialinProfile): Promise<boolean> {
  const token = (s._profileReqToken || 0) + 1;
  s._profileReqToken = token;
  // Target the machine the session was opened for, not whatever is active now
  // (#1605). With none captured, send no machineId so the backend uses the
  // default machine.
  const requestBody = s.machineId != null ? { ...nextProfile, machineId: s.machineId } : nextProfile;
  const r = await machinesApi.saveMachineProfile(s.profileId, requestBody);
  if (!r.ok) {
    const body = await r.json().catch(() => ({})) as { error?: string };
    showToast(t('profile_send_error') + (body.error ? `: ${body.error}` : ''));
    return false;
  }
  if (token !== s._profileReqToken) return false;
  s.profile = nextProfile;
  return true;
}

export async function profileDialinAcceptNext(): Promise<void> {
  const s = wizard.session();
  if (!s || !s.reviewRound || !s.reviewRound.suggestion) return;
  await _commitRound(s, s.reviewRound, null, null);
}

// Lets the user type a different target value for the SAME field the
// algorithm suggested, rather than accepting its computed step — mirrors
// the grind wizard's override (a manual number, not a different strategy).
// The server checks it against the field's limits.
export async function profileDialinOverride(): Promise<void> {
  const s = wizard.session();
  if (!s || !s.reviewRound || !s.reviewRound.suggestion || s.reviewRound.suggestion.type !== 'adjust') return;
  const input = document.getElementById('pdwOverrideInput') as HTMLInputElement | null;
  const val = parseFloat(input?.value as string);
  if (!Number.isFinite(val)) { markFieldInvalid(input); return; }
  await _commitRound(s, s.reviewRound, val, input);
}

// A commit whose round, picks or session changed while it waited must neither
// reach the machine nor be recorded.
function _commitStale(s: ProfileDialinSession, rr: ProfileDialinReviewRound, token: number): boolean {
  return s.reviewRound !== rr || s.status !== 'active' || token !== _suggestToken;
}

// Asks the server for the round's final answer (with the manual value, if
// any), sends the adjusted profile to the machine and records the round. It
// stops silently when the picks change or the session ends while it waits.
async function _commitRound(s: ProfileDialinSession, rr: ProfileDialinReviewRound, override: number | null, input: HTMLInputElement | null): Promise<void> {
  const token = _suggestToken;
  const { answer, status } = await _fetchNext(s, rr, override);
  if (_commitStale(s, rr, token)) return;
  if (!answer) {
    if (status === 400 && override !== null) markFieldInvalid(input);
    else showToast(t('mbk_err_generic'));
    return;
  }
  if (answer.appliedAdjustment) {
    const ok = await _sendUpdatedProfile(s, answer.nextProfile);
    if (!ok || _commitStale(s, rr, token)) return;
  }
  s.rounds.push({ symptom: answer.suggestion.symptom, score: rr.score, shotId: rr.shotId, appliedAdjustment: answer.appliedAdjustment });
  s.reviewRound = null;
  s.pendingSymptoms = [];
  s.candidateShotId = null;
  _suggestState = 'idle';

  if (answer.converged) {
    s.status = 'converged';
    s.convergenceReason = answer.convergenceReason;
    wizard.persist();
    renderProfileDialinWizard();
    return;
  }
  startAwaitingShot(s);
  wizard.persist();
  renderProfileDialinWizard();
}

export function profileDialinEnd(): void {
  const s = wizard.session();
  if (!s) return;
  s.status = 'ended';
  s.candidateShotId = null;
  wizard.persist();
  renderProfileDialinWizard();
}

// isMatch: '1' confirms the candidate as this round's dial-in shot, '0'
// dismisses it — no silent auto-matching, same reasoning as the grind
// wizard (the maintainer sometimes pulls shots for guests mid-session).
export function profileDialinConfirmShot(shotId: number, isMatch: boolean): void {
  const s = wizard.session();
  if (!s || s.status !== 'active') return;

  if (!isMatch) {
    s.dismissedShotIds = s.dismissedShotIds || [];
    s.dismissedShotIds.push(shotId);
    s.candidateShotId = null;
    wizard.persist();
    renderProfileDialinWizard();
    return;
  }

  const shot = wizard.shots().find(sh => sh.id === shotId);
  if (!shot) return;
  const score = calcShotScore(shot); // #957: server score on the metadata row, no curve fetch
  s.reviewRound = { shotId, score, suggestion: null };
  s.pendingSymptoms = [];
  _suggestState = 'idle';
  s.candidateShotId = null;
  wizard.persist();
  renderProfileDialinWizard();
}

// ── Rendering ────────────────────────────────────────────────────────────

const SYMPTOMS = ['balanced', 'sour', 'bitter', 'watery', 'channeling'];

export function renderProfileDialinWizard(): void {
  const s = wizard.session();
  const body = document.getElementById('pdwBody');
  if (!body) return;
  if (!s) { body.innerHTML = html``; return; }

  // codeql[js/xss-through-dom] false positive: esc()/escapeHtml() already applied, see #760
  if (s.status === 'converged' || s.status === 'ended') { body.innerHTML = _renderSummary(s); return; }

  if (!s.candidateShotId && !s.reviewRound) checkForCandidate(s, wizard.shots());
  // #957: the candidate mini-chart needs its curve — fetch then re-render.
  if (s.candidateShotId && !getRawCurve(s.candidateShotId)) {
    const pendingId = s.candidateShotId;
    void getShotCurve(pendingId).then(() => {
      if (S.profileDialinSession?.candidateShotId === pendingId) renderProfileDialinWizard();
    });
  }
  // codeql[js/xss-through-dom] false positive: esc()/escapeHtml() already applied, see #760
  body.innerHTML = _renderRound(s);
}

function _renderRound(s: ProfileDialinSession): Html {
  const roundNum = s.rounds.length + 1;
  const chips = renderChips(s.rounds, r => tHtml('profile_dialin_symptom_' + String(r.symptom)));

  if (s.reviewRound) {
    const rr = s.reviewRound;
    const sug = rr.suggestion;
    const symptomButtons = joinHtml(SYMPTOMS.map(sym => html`<button type="button" class="chip" aria-pressed="${esc(String((s.pendingSymptoms || []).includes(sym)))}" data-action="profile-dialin-symptom" data-symptom="${esc(sym)}">${tHtml('profile_dialin_symptom_' + sym)}</button>`));

    const key = _knownKey(sug?.reason);
    let suggestionBlock: Html = html``;
    if (sug) {
      if (sug.type === 'adjust') {
        const text = key ? t(key, sug.phaseName || t('profile_dialin_generic_field'), sug.oldValue, sug.newValue, sug.unit || '') : '';
        suggestionBlock = html`<div class="dw-suggestion">${esc(text)}</div>
          <div class="dw-actions">
            <button type="button" class="btn btn--primary" data-action="profile-dialin-accept-next">${tHtml('profile_dialin_accept_next')}</button>
            <div class="dw-override-row">
              <input type="number" step="0.1" min="${esc(sug.min ?? '')}" max="${esc(sug.max ?? '')}" id="pdwOverrideInput" aria-label="${esc(t('dialin_wizard_override'))}" placeholder="${esc(sug.newValue)}">
              <button type="button" class="btn btn--quiet" data-action="profile-dialin-override">${tHtml('dialin_wizard_override')}</button>
            </div>
          </div>`;
      } else {
        suggestionBlock = html`<div class="dw-suggestion">${esc(key ? t(key) : '')}</div>
          <div class="dw-actions"><button type="button" class="btn btn--primary" data-action="profile-dialin-accept-next">${tHtml('profile_dialin_accept_next')}</button></div>`;
      }
    } else if (_suggestState === 'loading') {
      suggestionBlock = html`<div class="dw-suggestion" role="status" aria-busy="true">${tHtml('please_wait')}</div>`;
    } else if (_suggestState === 'error') {
      suggestionBlock = html`<div class="dw-suggestion" role="alert">${tHtml('mbk_err_generic')}</div>`;
    }

    return html`<div class="dw-round">
      <div class="dw-round-label">${tHtml('dialin_wizard_round_label', roundNum)}</div>
      <div class="dw-score-row">
        <div class="${esc(scoreBadgeClass(rr.score))}">${esc(rr.score ?? '–')}</div>
      </div>
      <div class="pdw-symptom-label">${tHtml('profile_dialin_symptom_prompt')}</div>
      <div class="pdw-symptom-row">${symptomButtons}</div>
      ${suggestionBlock}
      <button type="button" class="btn btn--danger" data-action="profile-dialin-end">${tHtml('dialin_wizard_end')}</button>
      ${chips}
    </div>`;
  }

  const candidate = s.candidateShotId ? wizard.shots().find(sh => sh.id === s.candidateShotId) : null;

  return html`<div class="dw-round">
    <div class="dw-round-label">${tHtml('dialin_wizard_round_label', roundNum)}</div>
    <div class="pdw-profile-name">${esc(s.profileName)}</div>
    ${candidate ? html`
      <div class="dw-candidate">
        <div class="section-title">${tHtml('dialin_wizard_candidate_title')}</div>
        ${_miniShotChart(candidate)}
        <div class="dw-candidate-actions">
          <button type="button" class="btn btn--primary" data-action="profile-dialin-confirm-shot" data-id="${esc(candidate.id)}" data-match="1">${tHtml('dialin_wizard_candidate_confirm')}</button>
          <button type="button" class="btn btn--quiet" data-action="profile-dialin-confirm-shot" data-id="${esc(candidate.id)}" data-match="0">${tHtml('dialin_wizard_candidate_reject')}</button>
        </div>
      </div>` : html`<div class="dw-waiting">${tHtml('dialin_wizard_waiting')}</div>`}
    <button type="button" class="btn btn--danger" data-action="profile-dialin-end">${tHtml('dialin_wizard_end')}</button>
    ${chips}
  </div>`;
}

function _renderSummary(s: ProfileDialinSession): Html {
  const best = bestRound(s.rounds);
  const reasonKey = s.status === 'converged' ? _knownKey(s.convergenceReason) : null;
  // The round limit ends the session too, but without a result.
  const dialedIn = s.status === 'converged' && reasonKey !== 'profile_dialin_safety_valve';
  const title = dialedIn ? t('dialin_wizard_converged_title') : t('dialin_wizard_summary_title');
  const reasonText = reasonKey ? t(reasonKey) : '';
  return html`<div class="dw-summary">
    <div class="card-title">${esc(title)}</div>
    ${reasonText ? html`<div class="dw-summary-reason">${esc(reasonText)}</div>` : html``}
    ${best ? html`<div class="dw-summary-best">
      <div class="${esc(scoreBadgeClass(best.score))}">${esc(best.score)}</div>
      <div>${tHtml('profile_dialin_summary_best')}</div>
    </div>` : html``}
    <div class="dw-actions">
      ${best ? html`<button type="button" class="btn btn--quiet" data-action="goto-shot" data-id="${esc(best.shotId)}">${tHtml('dialin_wizard_goto_shot')}</button>` : html``}
      <button type="button" class="btn btn--quiet" data-action="profile-dialin-close">${tHtml('lib_sheet_close')}</button>
    </div>
    ${renderChips(s.rounds, r => tHtml('profile_dialin_symptom_' + String(r.symptom)))}
  </div>`;
}
