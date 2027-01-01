// Guided Dial-In wizard (#310) — a step-by-step "set grind → pull shot →
// evaluate → next grind" loop, built on top of the existing passive dial-in
// helpers (calcGrindAdvice etc. in ./shots/grind.ts) and the existing
// annotate flow (POST api/shots/:id/annotate). The wizard itself never
// writes shot data directly — it only prefills the same annotate payload
// the manual panel would send.
//
// Session state (S.dialinSession) is client-only and mirrored to
// localStorage.glp_dialin_session (see state/index.ts) so a reload mid-session
// doesn't lose progress. It only ever references real shot ids; annotation
// data lives on the shot itself via the normal annotate endpoint.
import { S, concreteActiveMachineId } from '../state/index.js';
import { t, tHtml }              from '../i18n.js';
import { getGrindSuggestion, saveBeanKnownGrind } from '../api/library.js';
import type { GrindSuggestion } from '../api/library.js';
import { annotateShot, getDialinNextGrind } from '../api/shots.js';
import type { DialinNextGrindRequest, DialinSuggestion } from '../api/shots.js';
import type { ShotAnnotationInput } from '../api/types.js';
import { esc, html, parseBrewRatio, formatDecimal, localDecimal } from '../utils.js';
import { markFieldInvalid, markOutOfRange } from '../components/field-error.js';
import { attachDialogKeyboard } from '../components/dialog-a11y.js';
import type { DialogKeyboardHandle } from '../components/dialog-a11y.js';
import type { Html } from '../utils.js';
import { calcShotScore } from './shots/utils.js';
import type { ShotLike } from './shots/utils.js';
import { getShotCurve, getShotMetrics, getRawCurve } from '../shot-curves.js';
import { defaultGrinderName, _miniShotChart } from './shots/grind.js';
import { formatGrind, grindPosition, prefillGrind, scaleForGrinder } from '../grind-scale.js';
import type { GrindScale } from '../grind-scale.js';
import { renderSidebar, updateSidebarHighlighting } from '../components/sidebar.js';
import { renderGrinderField, getGrinderFieldValue, handleGrinderFieldChange, _renderBeanSelect } from './shots/annotation.js';
import { checkGrindField, forgetGrindField, getGrindFieldValue, grindFieldInvalid, grindSelectId, refreshGrindField, renderGrindField } from './shots/grind-field.js';
import { bestRound, checkForCandidate, createWizardSession, renderChips, scoreBadgeClass, startAwaitingShot } from './wizard-session.js';
import { showToast } from '../components/toast.js';

// An extraction-time window in seconds (#1504).
export interface DialinBand { low: number; high: number }

// state/index.ts types the session as Record<string, unknown> and shot rows
// as metadata-only ShotMeta; these aliases name the fields this wizard
// actually reads/writes, same pattern as views/shots/annotation.ts.
interface DialinShotAnnotation {
  coffee?: string | null;
  beanId?: number | null;
  grinder?: string | null;
  grindSetting?: string | number | null;
  dose?: string | number | null;
}

interface DialinShotRow extends ShotLike {
  duration?: number | null;
  _trashed?: boolean;
  annotation?: DialinShotAnnotation | null;
}

interface DialinReviewRound {
  grindSetting: number;
  shotId: number;
  score: number | null;
  seconds: number;
  ratio: number | null;
  channeling: boolean;
  suggestion?: DialinSuggestion | null;
}

interface DialinSession extends Record<string, unknown> {
  id: number;
  startedAt: number;
  bean: string;
  beanId: number | null;
  grinder: string;
  dose: string | number | null;
  targetRatio: number;
  recipeId: number | null;
  startGrind: number | string | null;
  rounds: DialinReviewRound[];
  pendingGrind: number | string | null;
  candidateShotId: number | null;
  reviewRound: DialinReviewRound | null;
  awaitingShotSince: number | null;
  awaitingAfterIds?: Record<string, number> | null;
  awaitingListComplete?: boolean;
  status: string;
  dismissedShotIds?: number[];
  // The profile window snapshotted from the first confirmed round's shot
  // (#1504); undefined until then, null when that shot had none.
  timeBand?: DialinBand | null;
  // #2409: the start grind and dose the server last filled into the setup
  // step; a field that still shows them may take the next answer.
  autoGrind?: string;
  autoDose?: string;
  // The user chose the grinder in the setup step, so no answer replaces it.
  grinderPicked?: boolean;
}

export interface DialinPrefill {
  beanName?: string;
  beanId?: number | null;
  grinderName?: string;
  dose?: string | number;
  startGrind?: number | string | null;
  recipeId?: number | null;
}

const wizard = createWizardSession<DialinSession, DialinShotRow>({
  stateKey: 'dialinSession',
  storageKey: 'glp_dialin_session',
  overrideInputId: 'dwOverrideInput',
  machineId: concreteActiveMachineId,
  onTick: renderDialinWizard,
});

// ── Open / close ────────────────────────────────────────────────────────

// #2418: the open wizard's place on the shared dialog stack (Escape, Back,
// focus trap); null while it is closed.
let _keyboard: DialogKeyboardHandle | null = null;

// prefill: { beanName, beanId, grinderName, dose, startGrind, recipeId }
export function openDialinWizard(prefill: DialinPrefill = {}): void {
  if (!S.dialinSession || S.dialinSession.status !== 'active') {
    const bean = prefill.beanId != null
      ? S.coffeeLibrary?.beans?.find(b => b.id === prefill.beanId)
      : (prefill.beanName ? S.coffeeLibrary?.beans?.find(b => b.name === prefill.beanName) : null);
    // #456: beanId (#310's session field) carries the stable link forward to
    // the final annotate payload in dialinConfirmShot below.
    const beanId = prefill.beanId ?? (bean?.id as number | undefined) ?? null;
    // #1954: once the library names a default grinder, it overrides whatever
    // grinder the caller suggested — a bean's first known setting or its last
    // shot may belong to a grinder the user no longer pulls on.
    const grinderName = defaultGrinderName(S.coffeeLibrary) || prefill.grinderName;
    const startGrind = prefill.startGrind ?? null;
    S.dialinSession = {
      id: Date.now(),
      startedAt: Date.now(),
      bean: prefill.beanName || '',
      beanId,
      grinder: grinderName || (bean?.knownGrindSettings as { grinder?: string }[] | undefined)?.[0]?.grinder
        || S.coffeeLibrary?.grinders?.[0]?.name || '',
      dose: prefill.dose ?? '',
      // `|| 2` (not `?? 2`): the shared parser yields 0 for "1:0", which is
      // not a usable target — keep the old fallback to 2 for non-positive ratios.
      targetRatio: bean?.brewRatio ? parseBrewRatio(bean.brewRatio as string | number | null | undefined) || 2 : 2,
      recipeId: prefill.recipeId ?? null,
      startGrind: startGrind ?? '',
      rounds: [],
      pendingGrind: startGrind ?? '',
      candidateShotId: null,
      reviewRound: null,
      awaitingShotSince: null,
      status: 'setup',
    };
    wizard.persist();
    // #2329: the server picks the start grind when the caller gave none.
    if (startGrind === null) void _loadStartGrind(wizard.session());
  }
  const modal = document.getElementById('dialinWizardModal') as HTMLElement;
  modal.classList.add('open');
  modal.style.display = 'flex';
  renderDialinWizard();
  wizard.startPoll();
  // #2418: a modal dialog like the setup wizard (role="dialog" in index.html):
  // focus moves to the close button, Tab stays inside, Escape and Back close
  // it like the header X, and closing returns focus to the opener. Attached
  // after the render, so the opener is still the focused element.
  _keyboard?.release();
  _keyboard = attachDialogKeyboard(modal, closeDialinWizard);
}

// Bean-card entry point (library.ts's start-dialin-from-bean button) —
// prefills the bean (and its id, #456) and, if known, the grinder from
// bean.knownGrindSettings.
export function startDialinFromBean(beanId: number): void {
  const bean = S.coffeeLibrary?.beans?.find(b => b.id === beanId);
  if (!bean) return;
  // A running session is only continued for its own bean.
  if (S.dialinSession && S.dialinSession.beanId !== bean.id) S.dialinSession = null;
  openDialinWizard({
    beanName: bean.name as string,
    beanId: bean.id as number,
    grinderName: (bean.knownGrindSettings as { grinder?: string }[] | undefined)?.[0]?.grinder || '',
  });
}

export function closeDialinWizard(): void {
  const modal = document.getElementById('dialinWizardModal');
  if (modal) { modal.classList.remove('open'); modal.style.display = 'none'; }
  wizard.stopPoll();
  // Released after the dialog is hidden, so focus goes back to the opener.
  _keyboard?.release();
  _keyboard = null;
  updateDialinStartButton();
}

// #2673: with a session running, the Dial-In page's button continues it and
// says so. The key goes into data-i18n, so a language switch keeps the label.
export function updateDialinStartButton(): void {
  const label = document.getElementById('startDialinWizardLabel');
  if (!label) return;
  const key = S.dialinSession?.status === 'active' ? 'dialin_wizard_continue_btn' : 'dialin_wizard_start_btn';
  label.dataset.i18n = key;
  label.textContent = t(key);
}

// #2409: only the newest request may fill the setup step, so a slow answer
// for the bean chosen before cannot overwrite the one for the bean chosen now.
let _startGrindAsk = 0;

// #2329, #2409: the server's start grind and dose fill the setup step when it
// opens and whenever bean or grinder change there. A value the user typed is
// never overwritten: only an empty field, or one that still shows the
// previous answer, takes the new one.
async function _loadStartGrind(s: DialinSession | null): Promise<void> {
  if (!s) return;
  const ask = ++_startGrindAsk;
  let answer: GrindSuggestion | null;
  try {
    answer = await getGrindSuggestion({ beanId: s.beanId, bean: s.bean, grinder: s.grinder });
    // Until the user picks a grinder, the one this bean was ground on is right.
    const suggested = answer?.prefill.grinder;
    if (suggested && suggested !== s.grinder && !s.grinderPicked && ask === _startGrindAsk && wizard.session() === s && s.status === 'setup') {
      s.grinder = suggested;
      if (document.getElementById('dwGrinder')) {
        renderGrinderField('dwGrinder', 'dwGrinderOther', suggested);
        refreshGrindField('dwStartGrind', suggested);
      }
      answer = await getGrindSuggestion({ beanId: s.beanId, bean: s.bean, grinder: suggested });
    }
  } catch {
    return;
  }
  if (!answer || ask !== _startGrindAsk || wizard.session() !== s || s.status !== 'setup') return;
  const doseEl = document.getElementById('dwDose') as HTMLInputElement | null;
  const grindNow = document.getElementById('dwStartGrind') ? getGrindFieldValue('dwStartGrind') : String(s.pendingGrind ?? '');
  const doseNow = doseEl ? doseEl.value.trim() : String(s.dose ?? '');
  const untouched = (now: string, filled: string | undefined): boolean => now === '' || now === filled;
  if (untouched(grindNow, s.autoGrind)) {
    const grind = answer.startGrind ?? '';
    s.startGrind = grind;
    s.pendingGrind = grind;
    _showStartGrind(s);
    // Remember what the field shows, not the raw answer: on a grinder scale
    // the shown value is the snapped one, and that is what a later answer
    // must be allowed to replace.
    s.autoGrind = getGrindFieldValue('dwStartGrind');
  }
  if (untouched(doseNow, s.autoDose)) {
    s.dose = answer.prefill.dose;
    s.autoDose = answer.prefill.dose;
    if (doseEl) doseEl.value = answer.prefill.dose;
  }
  wizard.persist();
}

// A round's position written for the session's grinder; the number itself
// without a scale.
function _grindText(s: DialinSession, v: number | null | undefined): string | number {
  if (v === null || v === undefined) return '';
  const scale = _sessionScale(s);
  return scale ? formatGrind(scale, v) : v;
}

// #1961: read fresh, so a scale edited during a session takes effect at once.
function _sessionScale(s: DialinSession): GrindScale | null {
  return scaleForGrinder(S.coffeeLibrary?.grinders, s.grinder);
}

export function dialinBandFromShot(shot: { timeTarget?: { minS: number; maxS: number } | null } | null | undefined): DialinBand | null {
  const tt = shot?.timeTarget;
  return tt && Number.isFinite(tt.minS) && Number.isFinite(tt.maxS) && tt.minS < tt.maxS ? { low: tt.minS, high: tt.maxS } : null;
}

// #2372: the server decides the next grind; these are the reason keys it
// sends. A key this build does not know shows no text.
const DIALIN_REASONS: readonly string[] = [
  'dialin_no_rounds', 'dialin_converged_hold', 'dialin_converged_score', 'dialin_channeling',
  'dialin_no_extraction', 'dialin_step_floor', 'dialin_safety_valve', 'dialin_hold_repeat',
  'dialin_suggest_finer', 'dialin_suggest_coarser',
];

function _reasonKey(sug: DialinSuggestion | null | undefined): string | null {
  return sug && DIALIN_REASONS.includes(sug.reason) ? sug.reason : null;
}

// The next-grind request for the session's rounds (the review round included).
export function dialinNextGrindRequest(s: DialinSession, rounds: DialinReviewRound[]): DialinNextGrindRequest {
  return {
    grinder: s.grinder,
    band: s.timeBand ?? null,
    rounds: rounds.map(r => ({ shotId: r.shotId, grindSetting: r.grindSetting })),
  };
}

async function _fetchSuggestion(s: DialinSession, rounds: DialinReviewRound[]): Promise<DialinSuggestion | null> {
  try {
    return await getDialinNextGrind(dialinNextGrindRequest(s, rounds));
  } catch {
    return null;
  }
}

// ── Round evaluation ────────────────────────────────────────────────────

async function _evalShot(shot: DialinShotRow): Promise<{ secs: number; channeling: boolean; ratio: number | null; score: number | null }> {
  await getShotCurve(shot.id); // #957: curve is lazy per shot; #2312: its served metrics come with it
  const m = getShotMetrics(shot.id);
  const secs  = (shot.duration || 0) / 10;
  const channeling = m?.channeling === true;
  const ratio = m?.ratio ?? null;
  const score = calcShotScore(shot);
  return { secs, channeling, ratio, score };
}

// ── Actions (data-action wiring, see boot/delegation.ts) ──────────────────────────

// #2624: a grind without a number on the session's grinder cannot be compared
// between rounds, so it is refused at the field; 0 is a real setting.
function _refuseGrind(s: DialinSession, inputId: string, value: string): boolean {
  if (grindFieldInvalid(inputId)) { checkGrindField(inputId); return true; }
  if (grindPosition(_sessionScale(s), value) !== null) return false;
  const input = document.getElementById(inputId);
  markFieldInvalid(input?.hidden ? document.getElementById(grindSelectId(inputId)) : input, t('dialin_wizard_grind_number'));
  return true;
}

// Setup step's "Start round 1" reuses the same action as "accept & move
// to the next round" — both mean "lock in the current grind and start
// waiting for a shot".
export function dialinAcceptNext(): void {
  const s = wizard.session();
  if (!s) return;

  if (s.status === 'setup') {
    if (markOutOfRange(['dwDose', 'dwRatio'])) return;
    _readSetupChoice(s);
    s.dose        = parseFloat((document.getElementById('dwDose') as HTMLInputElement | null)?.value as string) || null;
    s.targetRatio = parseFloat((document.getElementById('dwRatio') as HTMLInputElement | null)?.value as string) || 2;
    const grind = getGrindFieldValue('dwStartGrind');
    // #2673: a round needs both, so a missing one is named at its field.
    if (!s.bean) { markFieldInvalid(document.getElementById('dwBean'), t('dialin_wizard_bean_required')); return; }
    if (!s.dose) { markFieldInvalid(document.getElementById('dwDose'), t('dialin_wizard_dose_required')); return; }
    if (_refuseGrind(s, 'dwStartGrind', grind)) return;
    s.pendingGrind = grind;
    s.startGrind   = grind;
    s.status = 'active';
    startAwaitingShot(s);
    wizard.persist();
    renderDialinWizard();
    return;
  }

  if (!s.reviewRound) return;
  // #2372: the server's answer for this round, fetched when it was confirmed.
  const suggestion = s.reviewRound.suggestion ?? null;
  s.rounds.push(s.reviewRound);
  s.reviewRound = null;
  s.candidateShotId = null;
  if (suggestion?.converged) {
    s.status = 'converged';
    wizard.persist();
    renderDialinWizard();
    return;
  }
  s.pendingGrind = suggestion?.nextGrind != null ? _grindText(s, suggestion.nextGrind) : s.pendingGrind;
  startAwaitingShot(s);
  wizard.persist();
  renderDialinWizard();
}

export function dialinOverride(): void {
  const s = wizard.session();
  if (!s || !s.reviewRound) return;
  const val = getGrindFieldValue('dwOverrideInput');
  if (_refuseGrind(s, 'dwOverrideInput', val)) return;
  s.rounds.push(s.reviewRound);
  s.reviewRound = null;
  s.candidateShotId = null;
  s.pendingGrind = val;
  startAwaitingShot(s);
  wizard.persist();
  renderDialinWizard();
}

export function dialinEnd(): void {
  const s = wizard.session();
  if (!s) return;
  if (s.reviewRound) { s.rounds.push(s.reviewRound); s.reviewRound = null; }
  s.status = 'ended';
  s.candidateShotId = null;
  wizard.persist();
  renderDialinWizard();
}

// isMatch: '1' confirms the candidate shot as this round's dial-in shot,
// '0' dismisses it (the maintainer sometimes pulls shots for guests mid-session — no
// silent auto-matching, see plan).
export async function dialinConfirmShot(shotId: number, isMatch: boolean): Promise<void> {
  const s = wizard.session();
  if (!s || s.status !== 'active') return;

  if (!isMatch) {
    s.dismissedShotIds = s.dismissedShotIds || [];
    s.dismissedShotIds.push(shotId);
    s.candidateShotId = null;
    wizard.persist();
    renderDialinWizard();
    return;
  }

  const shot = wizard.shots().find(sh => sh.id === shotId);
  if (!shot) return;

  const payload: ShotAnnotationInput = {
    coffee: s.bean, beanId: s.beanId ?? null, grinder: s.grinder, grindSetting: String(s.pendingGrind),
    dose: s.dose || null, recipeId: s.recipeId || null,
  };
  try {
    // ShotAnnotationInput types dose as the raw form value (string or number)
    // the wizard passes straight through (#1103).
    const r = await annotateShot(shotId, payload);
    if (r.ok) {
      const rows = wizard.shots();
      const idx = rows.findIndex(sh => sh.id === shotId);
      if (idx !== -1) {
        const row = rows[idx];
        if (row) row.annotation = { ...row.annotation, ...payload };
      }
      renderSidebar();
      updateSidebarHighlighting();
      // #1958: the annotation just booked bean stock server-side, and this
      // device skips the echo of its own write, so reload it here.
      void window.loadLibrary?.();
    } else {
      showToast(t('error_generic', r.status));
    }
  } catch {
    // Keep going (the local round below still renders) but tell the user the
    // annotation wasn't persisted.
    showToast(t('error_generic', ''));
  }

  // #1504: the first confirmed round snapshots the profile window into the
  // session, so later window edits do not move the band mid-session.
  const shotRow = wizard.shots().find(sh => sh.id === shotId) || shot;
  if (s.timeBand === undefined) s.timeBand = dialinBandFromShot(shotRow);
  const evald = await _evalShot(shotRow);
  // grindPosition already returns a finite number or null, so fall back to
  // 0 only when there is no usable setting (never send NaN).
  const grindNum = grindPosition(_sessionScale(s), s.pendingGrind);
  const round: DialinReviewRound = {
    grindSetting: grindNum !== null && Number.isFinite(grindNum) ? grindNum : 0,
    shotId, score: evald.score, seconds: evald.secs, ratio: evald.ratio, channeling: evald.channeling,
  };
  round.suggestion = await _fetchSuggestion(s, [...s.rounds, round]);
  s.reviewRound = round;
  s.candidateShotId = null;
  wizard.persist();
  renderDialinWizard();
}

export async function dialinSaveKnownGrind(): Promise<void> {
  const s = wizard.session();
  if (!s) return;
  const bean = s.beanId != null
    ? S.coffeeLibrary?.beans?.find(b => b.id === s.beanId)
    : S.coffeeLibrary?.beans?.find(b => b.name === s.bean);
  const best = bestRound(s.rounds);
  if (!bean || !best) return;
  // saveBeanKnownGrind's grindSetting accepts the round's numeric value too,
  // so the wire body stays identical to the untyped .js.
  const updated = await saveBeanKnownGrind(bean.id as number, { grinder: s.grinder, grindSetting: _grindText(s, best.grindSetting) });
  if (updated) {
    const idx = S.coffeeLibrary.beans.findIndex(b => b.id === bean.id);
    if (idx !== -1) S.coffeeLibrary.beans[idx] = updated;
    showToast(t('dialin_wizard_save_known_done'));
    renderDialinWizard();
  }
}

export function dialinClose(): void {
  closeDialinWizard();
}

// ── Rendering ────────────────────────────────────────────────────────────

export function renderDialinWizard(): void {
  const s = wizard.session();
  const body = document.getElementById('dwBody');
  if (!body) return;
  if (!s) { body.innerHTML = html``; return; }

  // codeql[js/xss-through-dom] false positive: esc()/escapeHtml() already applied, see #760
  if (s.status === 'setup')                       { body.innerHTML = _renderSetup(s); _fillSetupFields(s); return; }
  // codeql[js/xss-through-dom] false positive: esc()/escapeHtml() already applied, see #760
  if (s.status === 'converged' || s.status === 'ended') { body.innerHTML = _renderSummary(s); return; }

  // active
  if (!s.candidateShotId && !s.reviewRound) checkForCandidate(s, wizard.shots());
  // #957: the candidate's mini-chart needs its curve — fetch it, then
  // re-render so the thumbnail fills in (it shows a placeholder until then).
  if (s.candidateShotId && !getRawCurve(s.candidateShotId)) {
    const pendingId = s.candidateShotId;
    void getShotCurve(pendingId).then(() => {
      if (S.dialinSession?.candidateShotId === pendingId) renderDialinWizard();
    });
  }
  // codeql[js/xss-through-dom] false positive: esc()/escapeHtml() already applied, see #760
  body.innerHTML = _renderRound(s);
  if (s.reviewRound) renderGrindField('dwOverrideInput', s.grinder, '');
}

// #1960: the setup step's bean (with its library id) and grinder, read off the form.
function _readSetupChoice(s: DialinSession): void {
  const beanEl = document.getElementById('dwBean') as HTMLSelectElement | HTMLInputElement | null;
  s.bean = beanEl?.value.trim() || '';
  // #1960: the select's chosen option carries the bean's id, as in the annotation
  // panel. A saved name no longer in the library, and the text input an empty
  // library falls back to, have none.
  const beanIdAttr = beanEl?.tagName === 'SELECT' ? (beanEl as HTMLSelectElement).selectedOptions[0]?.dataset.beanId : undefined;
  s.beanId = beanIdAttr ? parseInt(beanIdAttr, 10) : null;
  s.grinder = getGrinderFieldValue('dwGrinder', 'dwGrinderOther');
}

// #2409: the session's start grind in the setup field, on the scale of the
// grinder the form shows.
function _showStartGrind(s: DialinSession): void {
  const grinder = getGrinderFieldValue('dwGrinder', 'dwGrinderOther');
  const scale = scaleForGrinder(S.coffeeLibrary?.grinders, grinder);
  const text = String(s.pendingGrind ?? '');
  renderGrindField('dwStartGrind', grinder, scale ? prefillGrind(scale, grindPosition(scale, text)) : text);
}

// #1960: the setup step's two library fields use the same helpers as the
// annotation panel. With nothing chosen yet openDialinWizard() preselects the
// first grinder.
function _fillSetupFields(s: DialinSession): void {
  if (S.coffeeLibrary?.beans?.length) _renderBeanSelect(s.bean || null, s.beanId, 'dwBean');
  const grinder = s.grinder;
  renderGrinderField('dwGrinder', 'dwGrinderOther', grinder);
  // #1961: this is a suggestion, not a saved value, so it must be a valid one.
  const scale = scaleForGrinder(S.coffeeLibrary?.grinders, grinder);
  // Without a scale the markup's value attribute already shows the suggestion.
  if (scale) renderGrindField('dwStartGrind', grinder, prefillGrind(scale, grindPosition(scale, s.pendingGrind)));
  else forgetGrindField('dwStartGrind');
}

// #2409: a new bean or grinder in the setup step asks the server again.
// Wired via the document-level [data-action] change delegation.
export function dialinSetupChoiceChange(): void {
  const s = wizard.session();
  if (!s || s.status !== 'setup') return;
  _readSetupChoice(s);
  wizard.persist();
  void _loadStartGrind(s);
}

// Wired via the document-level [data-action] change delegation.
export function dialinGrinderChange(): void {
  handleGrinderFieldChange('dwGrinder', 'dwGrinderOther');
  const s = wizard.session();
  if (s) s.grinderPicked = true;
  refreshGrindField('dwStartGrind', getGrinderFieldValue('dwGrinder', 'dwGrinderOther'));
  dialinSetupChoiceChange();
}

function _renderSetup(s: DialinSession): Html {
  // #1960: a library without beans keeps the text field, or the wizard could never start.
  const hasBeans = !!S.coffeeLibrary?.beans?.length;
  return html`<div class="dw-setup">
    <div class="lib-form-field">
      <label for="dwBean">${tHtml('dialin_wizard_setup_bean')}</label>
      ${hasBeans ? html`<select id="dwBean" data-action="dialin-bean-select"></select>` : html`<input type="text" id="dwBean" data-action="dialin-bean-select" value="${esc(s.bean)}">`}
    </div>
    <div class="lib-form-field">
      <label for="dwGrinder">${tHtml('dialin_wizard_setup_grinder')}</label>
      <select id="dwGrinder" data-action="dialin-grinder-select"></select>
      <input type="text" id="dwGrinderOther" data-action="dialin-grinder-select" aria-label="${esc(t('dialin_wizard_grinder_other_ph'))}" placeholder="${tHtml('dialin_wizard_grinder_other_ph')}" style="display:none;margin-top:6px">
    </div>
    <div class="lib-form-field">
      <label for="dwDose">${tHtml('dialin_wizard_setup_dose')}</label>
      <input type="number" step="0.1" min="0" max="100" id="dwDose" value="${esc(s.dose)}">
    </div>
    <div class="lib-form-field">
      <label for="dwRatio">${tHtml('dialin_wizard_setup_ratio')}</label>
      <input type="number" step="0.1" min="0" max="30" id="dwRatio" value="${esc(s.targetRatio ?? 2)}">
    </div>
    <div class="lib-form-field">
      <label for="dwStartGrind">${tHtml('dialin_wizard_setup_start_grind')}</label>
      <input type="text" id="dwStartGrind" value="${esc(String(s.pendingGrind ?? ''))}">
      <select id="grindSelect-dwStartGrind" aria-label="${esc(t('dialin_wizard_setup_start_grind'))}" hidden></select>
      <div class="bf-error" id="grindHint-dwStartGrind" role="alert" hidden></div>
    </div>
  </div>
  <div class="lib-form-actions">
    <button type="button" class="btn btn--primary" data-action="dialin-accept-next">${tHtml('dialin_wizard_setup_start_btn')}</button>
  </div>`;
}

function _renderRound(s: DialinSession): Html {
  const roundNum = s.rounds.length + 1;
  const chips = renderChips(s.rounds, r => esc(_grindText(s, r.grindSetting)));

  if (s.reviewRound) {
    const rr  = s.reviewRound;
    const sug = rr.suggestion ?? null;
    const key = _reasonKey(sug);
    const sugText = !sug || !key ? ''
      : (sug.type === 'finer' || sug.type === 'coarser')
        ? t(key, _grindText(s, rr.grindSetting), _grindText(s, sug.nextGrind))
        : t(key);
    return html`<div class="dw-round">
      <div class="dw-round-label">${tHtml('dialin_wizard_round_label', roundNum)}</div>
      <div class="dw-score-row">
        <div class="${esc(scoreBadgeClass(rr.score))}">${esc(rr.score ?? '–')}</div>
        <div class="dw-score-meta">${esc(formatDecimal(rr.seconds, 0))} s${rr.ratio ? html` · 1:${esc(formatDecimal(rr.ratio, 1))}` : html``}${rr.channeling ? html` · ${tHtml('grind_channeling_full')}` : html``}</div>
      </div>
      <div class="dw-suggestion">${esc(sugText)}</div>
      <div class="dw-actions">
        <button type="button" class="btn btn--primary" data-action="dialin-accept-next">${tHtml('dialin_wizard_accept_next')}</button>
        <div class="dw-override-row">
          <input type="text" id="dwOverrideInput" aria-label="${esc(t('dialin_wizard_override'))}" placeholder="${tHtml('dialin_wizard_override')}">
          <select id="grindSelect-dwOverrideInput" class="machine-form-input" style="flex:1 1 auto" aria-label="${esc(t('dialin_wizard_override'))}" hidden></select>
          <button type="button" class="btn btn--quiet" data-action="dialin-override">${tHtml('dialin_wizard_override')}</button>
        </div>
        <div class="bf-error" id="grindHint-dwOverrideInput" role="alert" hidden></div>
        <button type="button" class="btn btn--danger" data-action="dialin-end">${tHtml('dialin_wizard_end')}</button>
      </div>
      ${chips}
    </div>`;
  }

  const candidate = s.candidateShotId ? wizard.shots().find(sh => sh.id === s.candidateShotId) : null;

  return html`<div class="dw-round">
    <div class="dw-round-label">${tHtml('dialin_wizard_round_label', roundNum)}</div>
    <div class="dw-grind-display">${esc(String(s.pendingGrind ?? ''))}</div>
    ${s.dose ? html`<div class="dw-score-meta">${esc(`${localDecimal(s.dose)} g → ${formatDecimal(Number(s.dose) * s.targetRatio, 1)} g · 1:${localDecimal(s.targetRatio)}`)}</div>` : html``}
    ${candidate ? html`
      <div class="dw-candidate">
        <div class="section-title">${tHtml('dialin_wizard_candidate_title')}</div>
        ${_miniShotChart(candidate)}
        <div class="dw-candidate-actions">
          <button type="button" class="btn btn--primary" data-action="dialin-confirm-shot" data-id="${esc(candidate.id)}" data-match="1">${tHtml('dialin_wizard_candidate_confirm')}</button>
          <button type="button" class="btn btn--quiet" data-action="dialin-confirm-shot" data-id="${esc(candidate.id)}" data-match="0">${tHtml('dialin_wizard_candidate_reject')}</button>
        </div>
      </div>` : html`<div class="dw-waiting">${tHtml('dialin_wizard_waiting')}</div>`}
    <button type="button" class="btn btn--danger" data-action="dialin-end">${tHtml('dialin_wizard_end')}</button>
    ${chips}
  </div>`;
}

function _renderSummary(s: DialinSession): Html {
  const best = bestRound(s.rounds);
  const lastKey = s.status === 'converged' ? _reasonKey(s.rounds.at(-1)?.suggestion) : null;
  // The round limit ends the session too, but without a result.
  const dialedIn = s.status === 'converged' && lastKey !== 'dialin_safety_valve';
  const title = dialedIn ? tHtml('dialin_wizard_converged_title') : tHtml('dialin_wizard_summary_title');
  const reasonText = lastKey ? t(lastKey) : '';
  return html`<div class="dw-summary">
    <div class="card-title">${title}</div>
    ${reasonText ? html`<div class="dw-summary-reason">${esc(reasonText)}</div>` : html``}
    ${best ? html`<div class="dw-summary-best">
      <div class="${esc(scoreBadgeClass(best.score))}">${esc(best.score)}</div>
      <div>${tHtml('dialin_wizard_summary_best')}: ${esc(_grindText(s, best.grindSetting))} · ${esc(best.seconds.toFixed(0))} s</div>
    </div>` : html``}
    <div class="dw-actions">
      ${best ? html`<button type="button" class="btn btn--primary" data-action="dialin-save-known-grind">${tHtml('dialin_wizard_save_known')}</button>` : html``}
      ${best ? html`<button type="button" class="btn btn--quiet" data-action="goto-shot" data-id="${esc(best.shotId)}">${tHtml('dialin_wizard_goto_shot')}</button>` : html``}
      <button type="button" class="btn btn--quiet" data-action="dialin-close">${tHtml('lib_sheet_close')}</button>
    </div>
    ${renderChips(s.rounds, r => esc(_grindText(s, r.grindSetting)))}
  </div>`;
}

