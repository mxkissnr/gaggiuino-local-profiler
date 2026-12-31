// GaggiMate profile editor — Standard + Pro. _profile is the source of
// truth; _render() rebuilds #gmEditorBody from it on every change. #2154:
// the layout both profile editors share (chart, phase timeline, the
// selected phase, recipe rows); selecting a phase or opening its stop
// conditions never writes _profile.
import Chart from 'chart.js/auto';
import type { ChartConfiguration } from 'chart.js';
import { concreteActiveMachineId } from '../state/index.js';
import { t, tHtml } from '../i18n.js';
import * as machinesApi from '../api/machines.js';
import type { MachineProfile } from '../api/types.js';
import { esc, html, joinHtml, formatDecimal } from '../utils.js';
import type { Html } from '../utils.js';
import { phasePlugin, buildGmPhaseRanges } from '../constants.js';
import type { GmPhaseRange } from '../constants.js';
import { bindPillSelects } from '../components/pill-select.js';
import { markFieldInvalid, markOutOfRange } from '../components/field-error.js';
import { attachDialogKeyboard } from '../components/dialog-a11y.js';
import { confirmDiscard } from '../components/confirm-dialog.js';
import type { DialogKeyboardHandle } from '../components/dialog-a11y.js';
import { loadMachineProfileList, loadProfileForEditing } from './library-profile-editor.js';
import { invalidateGmPhaseCache } from './shots/index.js';
import { phaseTimelineHtml, phaseHeadHtml, stopsFoldHtml, removePhaseButtonHtml, recipeTitleHtml } from '../components/phase-timeline.js';
import { showToast } from '../components/toast.js';

// The GaggiMate phase shape this editor reads and writes. api/types.ts's
// MachineProfile documents this variant (label/description/temperature/phases)
// but types `phases` as the Gaggiuino MachineProfileInput shape, so name the
// GaggiMate phase fields here — the same "local interface for the fields the
// view reads" pattern as views/shots/annotation.ts.
interface GmPump {
  target?: string | undefined;
  pressure?: number | undefined;
  flow?: number | undefined;
}

interface GmTarget {
  type?: string | undefined;
  operator?: string | undefined;
  value?: number | undefined;
}

interface GmTransition {
  type?: string | undefined;
  duration?: number | undefined;
  adaptive?: boolean | undefined;
  target?: string | undefined;
}

interface GmPhase {
  name?: string | undefined;
  phase?: string | undefined;
  valve?: number | undefined;
  pump?: number | GmPump | undefined;
  duration?: number | undefined;
  temperature?: number | undefined;
  targets?: GmTarget[] | undefined;
  transition?: GmTransition | undefined;
}

type Loose<T> = { [K in keyof T]?: T[K] | undefined };

interface GmProfile extends Loose<Pick<MachineProfile, 'id' | 'label' | 'description' | 'temperature' | 'type' | 'utility' | 'favorite'>> {
  phases?: GmPhase[] | undefined;
}

// ── State ─────────────────────────────────────────────────────────────────

let _profile: GmProfile | null = null;

// Exported for testing.
export function _currentGmProfile(): GmProfile | null { return _profile; }
let _currentPhaseIdx = 0; // the phase whose fields show (#2154: both types)
let _stopsOpen = false;   // #2154: the selected phase's stop conditions fold
let _saving = false;
let _chart: Chart | null = null;
let _inputsBound = false; // guards against accumulating body change-listeners across renders
// The machine the editor was opened for, captured at open so a topbar machine
// switch mid-edit cannot retarget the save (#1605). null = no explicit machine
// ('all'/none selected), so the save sends no machineId and the backend uses
// the default machine.
let _editorMachineId: number | null = null;

let _editorKeyboard: DialogKeyboardHandle | null = null;

// ── Entry points ──────────────────────────────────────────────────────────

export async function openGaggiMateProfileEditor(id: string): Promise<void> {
  _editorMachineId = concreteActiveMachineId();
  const profile = await loadProfileForEditing(id, _editorMachineId ?? undefined, 'gm_toast_load_error');
  if (!profile) return;
  _openEditor(profile);
}

// Same "fresh unsaved copy" contract as library-profile-editor.ts's
// duplicateProfile: id cleared so saveGaggiMateProfile() POSTs instead of
// PUTting over the original, label suffixed so it's never confused with
// its source in the list.
export async function duplicateGaggiMateProfile(id: string): Promise<void> {
  _editorMachineId = concreteActiveMachineId();
  const profile = await loadProfileForEditing(id, _editorMachineId ?? undefined, 'gm_toast_load_error');
  if (!profile) return;
  _openEditor({ ...profile, id: undefined, label: `${profile.label ?? ''}${t('profile_duplicate_suffix')}` });
}

export function openNewGaggiMateProfile(): void {
  _editorMachineId = concreteActiveMachineId();
  _openEditor({
    label: t('gm_new_profile_label'),
    description: '',
    temperature: 93,
    type: 'standard',
    utility: false,
    favorite: false,
    phases: [_newStandardPhase(t('gm_phase_type_preinfusion'), 'preinfusion'), _newStandardPhase(t('gm_phase_type_brew'), 'brew')],
  });
}

// #2625: the profile as it was opened; closing asks when it differs.
let _openedAs = '';

export async function requestCloseGaggiMateEditor(): Promise<void> {
  // A typed value reaches the profile when its field loses the focus.
  (document.activeElement as HTMLElement | null)?.blur?.();
  if (_profile && JSON.stringify(_profile) !== _openedAs && !await confirmDiscard()) return;
  if (_profile) closeGaggiMateEditor();
}

export function closeGaggiMateEditor(): void {
  _editorKeyboard?.release();
  _editorKeyboard = null;
  (document.getElementById('gmProfileEditorModal') as HTMLElement).style.display = 'none';
  _profile = null;
  _saving = false;
  _inputsBound = false;
  _stopsOpen = false;
  _editorMachineId = null;
  if (_chart) { _chart.destroy(); _chart = null; }
}

export async function saveGaggiMateProfile(): Promise<void> {
  if (!_profile || _saving) return;
  if (!_profile.label?.trim()) { markFieldInvalid(document.getElementById('gmLabel')); return; }
  if (!_profile.phases?.length) { showToast(t('gm_toast_phase_required')); return; }
  if (_markBadNumber()) return;
  _saving = true;
  _render();

  const machineId = _editorMachineId;
  const body = machineId != null ? { ..._profile, machineId } : { ..._profile };

  try {
    const r = await machinesApi.saveMachineProfile(_profile.id ?? null, body);
    if (!r.ok) {
      const errBody: unknown = await r.json().catch(() => null);
      const err = (errBody as { error?: string } | null)?.error;
      showToast(err || t('gm_toast_save_error'));
      return;
    }
    // The backend now saves locally first and only degrades to
    // syncStatus !== 'synced' when the machine itself couldn't be reached —
    // still a 200, not an error (see handlers_profiles.go's offline-editor
    // rework). Only a real validation/unsupported error (400/501, handled
    // above) is still a hard failure here.
    const savedBody: unknown = await r.json().catch(() => null);
    if (machineId != null) invalidateGmPhaseCache(machineId);
    closeGaggiMateEditor();
    await loadMachineProfileList();
    const syncStatus = (savedBody as { syncStatus?: string } | null)?.syncStatus;
    if (syncStatus && syncStatus !== 'synced') {
      showToast(t('gm_toast_saved_offline'));
    }
  } catch {
    showToast(t('gm_toast_save_error'));
  } finally {
    // eslint-disable-next-line require-atomic-updates -- guarded by _saving check at entry
    _saving = false;
    if (_profile) _render();
  }
}

// Names the first number outside its field's min/max. Only one phase is in the
// page at a time, so each is shown in turn.
function _markBadNumber(): boolean {
  const shown = _currentPhaseIdx;
  for (let i = 0; i < (_profile?.phases?.length ?? 0); i++) {
    _currentPhaseIdx = i;
    _render();
    const inputs = document.getElementById('gmEditorBody')?.querySelectorAll?.<HTMLInputElement>('input[type=number]') ?? [];
    if (markOutOfRange([...inputs].map(el => el.id))) return true;
  }
  _currentPhaseIdx = shown;
  return false;
}

// ── Internal ──────────────────────────────────────────────────────────────

function _openEditor(profile: GmProfile): void {
  _profile = profile;
  _currentPhaseIdx = 0;
  _stopsOpen = false;
  _saving = false;
  _inputsBound = false;
  const modal = document.getElementById('gmProfileEditorModal') as HTMLElement;
  modal.style.display = 'flex';
  _trackPointer(modal);
  (document.getElementById('gmEditorTitle') as HTMLElement).textContent =
    profile.id != null ? t('gm_editor_title_edit') : t('gm_editor_title_new');
  _render();
  _openedAs = JSON.stringify(_profile);
  _editorKeyboard?.release();
  _editorKeyboard = attachDialogKeyboard(modal, () => { void requestCloseGaggiMateEditor(); }, {
    initialFocus: typeof modal.querySelector === 'function'
      ? modal.querySelector<HTMLElement>('.lib-sheet-close')
      : null,
  });
}

// A typed value (`change`, fired as the field loses focus).
function _set(updates: Partial<GmProfile>): void {
  _profile = { ..._profile, ...updates };
  _renderAfterEdit();
}

function _updatePhase(idx: number, updates: Partial<GmPhase>): void {
  const phases = [...(_profile!.phases || [])];
  const prev = phases[idx] ?? {};
  phases[idx] = { ...prev, ...updates };
  _profile = { ..._profile, phases };
}

function _setPhase(idx: number, updates: Partial<GmPhase>): void {
  _updatePhase(idx, updates);
  _render();
}

function _editPhase(idx: number, updates: Partial<GmPhase>): void {
  _updatePhase(idx, updates);
  _renderAfterEdit();
}

let _pointerDown = false;
let _renderQueued = false;

// `change` fires between the press and the release of the click that ended
// the edit, or before Tab moves the focus. Rebuilding the body right then
// would remove the pressed button or the next field, so it waits for both.
function _renderAfterEdit(): void {
  if (_renderQueued) return;
  _renderQueued = true;
  const run = (): void => {
    if (_pointerDown) { setTimeout(run, 30); return; }
    _renderQueued = false;
    if (_profile) _render();
  };
  setTimeout(run, 0);
}

function _trackPointer(modal: HTMLElement): void {
  if (modal.dataset?.gmPointer) return;
  if (modal.dataset) modal.dataset.gmPointer = '1';
  modal.addEventListener?.('pointerdown', () => { _pointerDown = true; }, true);
  for (const type of ['pointerup', 'pointercancel']) {
    globalThis.addEventListener?.(type, () => { _pointerDown = false; }, true);
  }
}

// The focused control, found again after the rebuild by its id or its data-*.
function _focusSelector(body: HTMLElement): string | null {
  const el = document.activeElement as HTMLElement | null;
  if (!el || typeof body.contains !== 'function' || !body.contains(el)) return null;
  if (el.id) return `#${el.id}`;
  const keys = ['action', 'idx', 'val', 'tidx'].filter(k => el.dataset[k] !== undefined);
  return el.dataset.action ? keys.map(k => `[data-${k}="${el.dataset[k] ?? ''}"]`).join('') : null;
}

function _addPhase(): void {
  const isPro = _profile!.type === 'pro';
  const phase = isPro ? _newProPhase(t('gm_new_phase_label'), 'brew') : _newStandardPhase(t('gm_new_phase_label'), 'brew');
  const phases = [...(_profile!.phases || []), phase];
  _profile = { ..._profile, phases };
  _currentPhaseIdx = phases.length - 1;
  _stopsOpen = false;
  _render();
}

function _removePhase(idx: number): void {
  const phases = (_profile!.phases || []).filter((_, i) => i !== idx);
  _profile = { ..._profile, phases };
  _currentPhaseIdx = Math.min(_currentPhaseIdx, Math.max(0, phases.length - 1));
  _render();
}

function _newStandardPhase(name: string, phase: string): GmPhase {
  return { name, phase, valve: 1, pump: 100, duration: 5, targets: [] };
}

function _newProPhase(name: string, phase: string): GmPhase {
  return {
    name, phase, valve: 1, pump: 100, duration: 5, temperature: 0,
    targets: [],
    transition: { type: 'instant', duration: 0, adaptive: true, target: 'time' },
  };
}

// ── Render ────────────────────────────────────────────────────────────────

function _render(): void {
  const body = document.getElementById('gmEditorBody');
  if (!body || !_profile) return;
  const isPro = _profile.type === 'pro';
  const focused = _focusSelector(body);
  try {
    body.innerHTML = _renderBody(isPro);
    _initChart();
  } catch (e) {
    console.error('[GLP] GaggiMate editor render error:', e);
    body.innerHTML = html`<div class="gm-render-error">${tHtml('gm_render_error', esc(e instanceof Error ? e.message : String(e)))}</div>`;
  }
  // Stub DOMs in other views' tests hand over a body without querySelectorAll.
  if (typeof body.querySelectorAll === 'function') bindPillSelects(body);
  _bindInputs();
  if (focused) {
    const el = body.querySelector<HTMLElement>(focused);
    el?.focus({ preventScroll: true });
    if (el instanceof HTMLInputElement) el.select();
  }
}

function _renderBody(isPro: boolean): Html {
  const phases = _profile!.phases || [];
  // #2154: the layout both profile editors share (stylesheet, "Machine
  // profile editors"): chart, timeline, the selected phase, recipe.
  return html`<div class="pe-layout">
    ${_renderChart()}
    <div class="pe-timeline">${_renderTimeline(phases, isPro)}</div>
    <div class="pe-phase">${_renderSelectedPhase(phases, isPro)}</div>
    <div class="pe-recipe">
      ${_renderInfo()}
      ${_saving ? html`<div class="gm-note">${tHtml('autosave_pending')}</div>` : html``}
    </div>
  </div>`;
}

// One chip per phase, as wide as its share of the time the chart draws.
function _renderTimeline(phases: GmPhase[], isPro: boolean): Html {
  return phaseTimelineHtml(phases.map(ph => ({ name: ph.name ?? '', seconds: _phaseDur(ph) })), _currentPhaseIdx, {
    title: t(isPro ? 'gm_phases_pro_header' : 'gm_phases_header'),
    selectAction: 'gm-select-phase',
    addAction: 'gm-add-phase',
    addLabel: t('gm_add_phase'),
    emptyText: t(isPro ? 'gm_no_phases_add' : 'gm_no_phases'),
  });
}

// Only the selected phase's fields, under "Phase 2 of 3".
function _renderSelectedPhase(phases: GmPhase[], isPro: boolean): Html {
  const i = _currentPhaseIdx;
  const ph = phases[i];
  if (!ph) return html``;
  return html`${phaseHeadHtml(i, phases.length)}
    ${isPro ? _renderProPhase(ph, i) : _renderStandardPhase(ph, i)}
    ${removePhaseButtonHtml('gm-remove-phase', i)}`;
}

// ── Profile chart (Chart.js) ───────────────────────────────────────────────

const MAX_PHASE_DUR = 300; // s — chart preview cap; prevents multi-million-point arrays on typos
function _phaseDur(ph: GmPhase): number { return Math.min(ph.duration || 5, MAX_PHASE_DUR); }

function _easeLinear(x: number): number { return x; }
function _easeIn(x: number): number { return x * x; }
function _easeOut(x: number): number { return 1 - (1 - x) * (1 - x); }
function _easeInOut(x: number): number { return x < 0.5 ? 2 * x * x : 1 - 2 * (1 - x) * (1 - x); }
function _applyEasing(x: number, type: string | undefined): number {
  if (x <= 0) return 0;
  if (x >= 1) return 1;
  switch (type) {
    case 'linear': return _easeLinear(x);
    case 'ease-in': return _easeIn(x);
    case 'ease-out': return _easeOut(x);
    case 'ease-in-out': return _easeInOut(x);
    case 'instant':
    default: return 1;
  }
}

// #2163: the preview's time axis steps in whole seconds, at most 8 steps,
// so Chart.js never falls back to a fractional spacing.
const TIME_AXIS_STEPS = [5, 10, 15, 20, 30, 60, 120];
export function gmTimeAxisStep(totalSeconds: number): number {
  return TIME_AXIS_STEPS.find(s => totalSeconds / s <= 8) ?? 120;
}
// A tick label: whole seconds; the unit sits in the axis title.
export function gmTimeTickLabel(value: number): string {
  return String(Math.round(value));
}
// #2163: a profile whose pump sets a pressure or flow target is charted and
// edited with targets: every Pro profile, and a standard profile as soon as
// one phase has an object pump (GaggiMate runs it the same way).
function _usesPumpTargets(p: GmProfile): boolean {
  return p.type === 'pro' || (p.phases ?? []).some(ph => typeof ph.pump === 'object');
}

const CHART_POINT_INTERVAL = 0.1; // s — matches GaggiMate's ExtendedProfileChart

// Port of GaggiMate's ExtendedProfileChart.jsx prepareData(). `target` on
// each point marks whether it's the phase's actively controlled parameter
// (drawn solid) vs a held/incidental value (drawn dashed).
function _preparePumpSeries(phases: GmPhase[], target: string): { x: number; y: number; target: boolean }[] {
  if (!phases.length) return [];
  const data: { x: number; y: number; target: boolean }[] = [];
  let time = 0, phaseTime = 0, phaseIndex = 0;
  const firstPhase = phases[phaseIndex];
  if (!firstPhase) return [];
  let currentPressure: number, currentFlow: number;
  let phaseStartFlow = 0, phaseStartPressure = 0;
  let effectiveFlow = (firstPhase.pump as GmPump | undefined)?.flow || 0;
  let effectivePressure = (firstPhase.pump as GmPump | undefined)?.pressure || 0;

  do {
    const currentPhase = phases[phaseIndex];
    if (!currentPhase) break;
    const dur = _phaseDur(currentPhase);
    const alpha = _applyEasing(
      phaseTime / (currentPhase.transition?.duration || dur),
      currentPhase.transition?.type || 'linear',
    );
    currentFlow = (currentPhase.pump as GmPump | undefined)?.target === 'flow'
      ? phaseStartFlow + (effectiveFlow - phaseStartFlow) * alpha
      : ((currentPhase.pump as GmPump | undefined)?.flow || 0);
    currentPressure = (currentPhase.pump as GmPump | undefined)?.target === 'pressure'
      ? phaseStartPressure + (effectivePressure - phaseStartPressure) * alpha
      : ((currentPhase.pump as GmPump | undefined)?.pressure || 0);
    data.push({
      x: time,
      y: target === 'pressure' ? currentPressure : currentFlow,
      target: (currentPhase.pump as GmPump | undefined)?.target === target,
    });
    time += CHART_POINT_INTERVAL;
    phaseTime += CHART_POINT_INTERVAL;
    if (phaseTime >= dur) {
      phaseTime = 0;
      phaseIndex++;
      if (phaseIndex < phases.length) {
        phaseStartFlow = currentFlow;
        phaseStartPressure = currentPressure;
        const nextPhase = phases[phaseIndex];
        if (nextPhase) {
          const nextPump = nextPhase.pump as GmPump | undefined;
          effectiveFlow = nextPump?.flow === -1 ? currentFlow : (nextPump?.flow || 0);
          effectivePressure = nextPump?.pressure === -1 ? currentPressure : (nextPump?.pressure || 0);
        }
      }
    }
  } while (phaseIndex < phases.length);

  return data;
}

export interface GmChartData {
  pressureData: { x: number; y: number; target: boolean }[];
  flowData: { x: number; y: number; target: boolean }[];
  powerData: { x: number; y: number }[];
  gmPhases: GmPhaseRange[];
  totalTime: number;
  pumpChart: boolean;
}

export function buildGmChartData(profile: GmProfile | null): GmChartData | null {
  const phases = profile?.phases || [];
  if (!phases.length) return null;
  const pumpChart = _usesPumpTargets(profile!);

  const gmPhases = buildGmPhaseRanges(phases);
  const lastGmPhase = gmPhases.at(-1);
  const totalTime = lastGmPhase ? lastGmPhase.t1 : 0;

  if (pumpChart) {
    const pressureData = _preparePumpSeries(phases, 'pressure');
    const flowData = _preparePumpSeries(phases, 'flow');
    return { pressureData, flowData, powerData: [], gmPhases, totalTime, pumpChart: true };
  }

  // Standard with numeric pumps only: a plain 0-100 power % (0 = off). GaggiMate itself
  // doesn't chart these — GLP shows a simple stepped power line instead.
  const powerData: { x: number; y: number }[] = [];
  let running = 0, lastPct = 0;
  for (const ph of phases) {
    const pct = typeof ph.pump === 'number' ? ph.pump : 0;
    powerData.push({ x: running, y: pct });
    lastPct = pct;
    running += _phaseDur(ph);
  }
  if (powerData.length) powerData.push({ x: running, y: lastPct });

  return { pressureData: [], flowData: [], powerData, gmPhases, totalTime, pumpChart: false };
}

function _renderChart(): Html {
  const phases = _profile?.phases || [];
  if (!phases.length) return html``;
  return html`<div class="pe-preview"><canvas id="gmProfileChart"></canvas></div>`;
}

function _initChart(): void {
  // #gmEditorBody's innerHTML is fully replaced each render, so this canvas
  // is always fresh — only our own tracked `_chart` needs disposal.
  const canvas = document.getElementById('gmProfileChart');
  if (!canvas) return;
  if (_chart) { _chart.destroy(); _chart = null; }

  const d = buildGmChartData(_profile);
  if (!d) return;

  const { pressureData, flowData, powerData, gmPhases, totalTime, pumpChart } = d;

  // Dashed+dimmed where the point isn't the phase's controlled parameter.
  const dashed = (color: string | number[]) => (ctx: { p0: { raw: { target: boolean } } }): string | number[] | undefined =>
    (!ctx.p0.raw.target ? color : undefined);

  const datasets: Record<string, unknown>[] = [];
  if (pumpChart) {
    datasets.push({
      label: t('gm_chart_pressure'),
      data: pressureData,
      yAxisID: 'y',
      borderWidth: 2.5,
      tension: 0.4,
      cubicInterpolationMode: 'monotone',
      borderColor: '#3498db',
      backgroundColor: 'transparent',
      segment: {
        borderColor: dashed('rgba(52,152,219,0.45)'),
        borderDash: dashed([6, 6]),
      },
      spanGaps: true,
      fill: false,
      pointStyle: false,
    });
    datasets.push({
      label: t('gm_chart_flow'),
      data: flowData,
      yAxisID: 'y1',
      borderWidth: 2,
      tension: 0.4,
      cubicInterpolationMode: 'monotone',
      borderColor: '#f39c12',
      backgroundColor: 'transparent',
      segment: {
        borderColor: dashed('rgba(243,156,18,0.45)'),
        borderDash: dashed([6, 6]),
      },
      spanGaps: true,
      fill: false,
      pointStyle: false,
    });
  } else {
    datasets.push({
      label: t('gm_chart_power'),
      data: powerData,
      yAxisID: 'y',
      borderWidth: 2.5,
      tension: 0,
      stepped: true,
      borderColor: '#ed8936',
      backgroundColor: 'rgba(237,137,54,0.12)',
      fill: 'origin',
      pointStyle: false,
    });
  }

  const C = {
    tick: 'rgba(160,160,160,0.75)',
    grid: 'rgba(90,90,90,0.5)',
    text: 'rgba(180,180,180,0.85)',
  };

  const yMax = pumpChart ? 12 : 100;
  const y1Max = 10;
  const yTickCb = pumpChart ? (v: number): string => `${v}` : (v: number): string => `${v}%`;

  try {
    _chart = new Chart(canvas as HTMLCanvasElement, {
      type: 'line',
      plugins: [phasePlugin],
      data: { datasets },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        animation: false,
        layout: { padding: { bottom: 4 } },
        interaction: { mode: 'index', intersect: false },
        plugins: {
          phases: { gaggimatePhases: gmPhases },
          legend: {
            display: pumpChart,
            position: 'bottom',
            labels: { color: C.text, font: { family: 'Figtree', size: 10 }, boxWidth: 10, padding: 6 },
          },
          tooltip: {
            callbacks: {
              title: (ctx: { parsed: { x: number } }[]) => {
                const time = ctx[0]?.parsed.x ?? 0;
                const ph = gmPhases.find(p => time >= p.t0 && time <= p.t1);
                return ph?.name ? `${ph.name} — ${formatDecimal(time, 1)}s` : `${formatDecimal(time, 1)}s`;
              },
            },
          },
        },
        scales: {
          x: {
            type: 'linear', min: 0, max: totalTime, clip: false,
            title: { display: true, text: t('profile_preview_x_axis'), color: C.tick, font: { family: 'Figtree' } },
            ticks: { color: C.tick, font: { family: 'Figtree' }, stepSize: gmTimeAxisStep(totalTime), callback: (v: number): string => gmTimeTickLabel(v) },
            grid: { color: C.grid },
          },
          y: {
            type: 'linear', position: 'left', min: 0, max: yMax,
            ticks: { color: C.tick, maxTicksLimit: 6, callback: yTickCb },
            grid: { color: C.grid },
          },
          ...(pumpChart ? {
            y1: {
              type: 'linear', position: 'right', min: 0, max: y1Max,
              ticks: { color: C.tick, maxTicksLimit: 6 },
              grid: { drawOnChartArea: false },
            },
          } : {}),
        },
      },
    } as unknown as ChartConfiguration<'line'>);
  } catch(e) {
    console.error('[GLP initChart] Chart.js error:', e instanceof Error ? e.message : e, 'datasets:', datasets.length);
  }
}

// Shared toggle-button-group markup. `idx` omitted for profile-level toggles.
function _toggleGroup(action: string, options: { val: string; label: string }[], activeVal: string | number | undefined, idx?: number): Html {
  const idxAttr: Html = idx != null ? html` data-idx="${esc(idx)}"` : html``;
  return html`<div class="gm-toggle-group">${joinHtml(options.map(o =>
    html`<button type="button" class="chip" aria-pressed="${esc(String(o.val === activeVal))}" data-action="${esc(action)}"${idxAttr} data-val="${esc(o.val)}">${esc(o.label)}</button>`
  ))}</div>`;
}

// Identical between Standard and Pro phases (only data-action differs).
function _phaseTypeSelect(ph: GmPhase, i: number, action: string): Html {
  return html`<select class="lib-select" aria-label="${tHtml('profile_phase_type')}" data-pills data-action="${esc(action)}" data-idx="${esc(i)}">
      <option value="preinfusion"${ph.phase === 'preinfusion' ? html` selected` : html``}>${tHtml('gm_phase_type_preinfusion')}</option>
      <option value="brew"${ph.phase === 'brew' ? html` selected` : html``}>${tHtml('gm_phase_type_brew')}</option>
    </select>`;
}
function _durationField(ph: GmPhase, i: number, action: string): Html {
  return html`<div class="lib-form-field">
      <label for="gm-duration-${esc(i)}">${tHtml('gm_field_duration')}</label>
      <input type="number" class="lib-input" value="${esc(ph.duration ?? 0)}" min="0.1" max="3600" step="1" id="gm-duration-${esc(i)}"
        data-action="${esc(action)}" data-idx="${esc(i)}">
    </div>`;
}
function _valveToggle(ph: GmPhase, i: number, action: string): Html {
  return _toggleGroup(action, [{ val: '0', label: t('gm_valve_closed') }, { val: '1', label: t('gm_valve_open') }], ph.valve ? '1' : '0', i);
}

// Pro layers hold-pressure/hold-flow detection on top of this.
function _pumpMode(ph: GmPhase): { pumpIsNumber: boolean; mode: string | undefined; pumpPower: number } {
  const pump = ph.pump;
  const pumpIsNumber = typeof pump === 'number';
  return {
    pumpIsNumber,
    mode: pumpIsNumber ? (pump === 0 ? 'off' : 'power') : pump?.target,
    pumpPower: pumpIsNumber ? pump : 100,
  };
}

// #2154: the profile-level values as grouped rows, label left, control right.
function _renderInfo(): Html {
  const p = _profile!;
  return html`${recipeTitleHtml()}
    <div class="settings-group">
      <div class="settings-row settings-row-static">
        <label class="settings-row-title" for="gmLabel">${tHtml('gm_field_name')}</label>
        <input type="text" id="gmLabel" class="lib-input pe-row-input pe-row-name" value="${esc(p.label || '')}" maxlength="48" title="${esc(t('gm_toast_name_required'))}" placeholder="${esc(t('gm_field_name_placeholder'))}">
      </div>
      <div class="settings-row settings-row-static">
        <label class="settings-row-title" for="gmTemperature">${tHtml('gm_field_temperature')}</label>
        <input type="number" id="gmTemperature" class="lib-input pe-row-input" value="${esc(p.temperature ?? 93)}" min="0" max="150" step="0.5">
      </div>
    </div>
    <div class="settings-group">
      <div class="settings-row settings-row-static">
        <span class="settings-row-title">${tHtml('gm_field_type')}</span>
        ${_toggleGroup('gm-type', [{ val: 'standard', label: t('gm_type_standard') }, { val: 'pro', label: t('gm_type_pro') }], p.type)}
      </div>
      <div class="settings-row settings-row-static">
        <label class="settings-row-title" for="gmFavorite">${tHtml('gm_field_favorite')}</label>
        <input type="checkbox" id="gmFavorite" class="toggle toggle-sm" ${p.favorite ? html`checked` : html``}>
      </div>
      <div class="settings-row settings-row-static">
        <label class="settings-row-title" for="gmUtility">${tHtml('gm_field_utility')}</label>
        <input type="checkbox" id="gmUtility" class="toggle toggle-sm" ${p.utility ? html`checked` : html``}>
      </div>
      <div class="settings-row settings-row-static pe-row-stack">
        <label class="settings-row-title" for="gmDescription">${tHtml('gm_field_description')}</label>
        <textarea id="gmDescription" class="lib-input" rows="2">${esc(p.description || '')}</textarea>
      </div>
    </div>`;
}

// ── Standard profile phases ───────────────────────────────────────────────

// The pressure and flow fields of a pump target; `prefix` names the view
// ('std' or 'pro') in the ids and actions.
function _pumpTargetFields(mode: string | undefined, pressure: number, flow: number, i: number, prefix: 'std' | 'pro'): Html {
  return html`
    <div style="display:grid;grid-template-columns:1fr 1fr;gap:.5rem;margin-bottom:.5rem">
      <div class="lib-form-field">
        <label for="gm-${esc(prefix)}-pressure-${esc(i)}">${mode === 'pressure' ? tHtml('gm_field_pressure_target') : tHtml('gm_field_pressure_max')} (bar)</label>
        <input type="number" class="lib-input" value="${esc(pressure)}" min="0" max="20" step="0.01" id="gm-${esc(prefix)}-pressure-${esc(i)}"
          data-action="gm-${esc(prefix)}-pressure" data-idx="${esc(i)}">
      </div>
      <div class="lib-form-field">
        <label for="gm-${esc(prefix)}-flow-${esc(i)}">${mode === 'flow' ? tHtml('gm_field_flow_target') : tHtml('gm_field_flow_max')} (ml/s)</label>
        <input type="number" class="lib-input" value="${esc(flow)}" min="0" max="20" step="0.01" id="gm-${esc(prefix)}-flow-${esc(i)}"
          data-action="gm-${esc(prefix)}-flow" data-idx="${esc(i)}">
      </div>
    </div>`;
}

function _renderStandardPhase(ph: GmPhase, i: number): Html {
  const { mode, pumpPower } = _pumpMode(ph);
  // #2163: a standard profile with pump targets (GaggiMate's Pressure/Flow
  // modes) shows and edits them like GaggiMate's own standard form.
  const withTargets = _usesPumpTargets(_profile!);
  const pressure = typeof ph.pump === 'object' ? (ph.pump.pressure ?? 0) : 0;
  const flow = typeof ph.pump === 'object' ? (ph.pump.flow ?? 0) : 0;
  const pumpModes = [{ val: 'off', label: t('gm_pump_off') }, { val: 'power', label: t('gm_pump_power') }];
  if (withTargets) pumpModes.push({ val: 'pressure', label: t('gm_pump_pressure') }, { val: 'flow', label: t('gm_pump_flow') });
  const volTarget = (ph.targets || []).find(tg => tg.type === 'volumetric');
  const volValue = volTarget?.value ?? 0;

  return html`
    <div class="gm-phase" data-phase-idx="${esc(i)}">
      <div style="display:flex;gap:.5rem;margin-bottom:.5rem">
        ${_phaseTypeSelect(ph, i, 'gm-std-phase-type')}
        <input type="text" class="lib-input flex-1" aria-label="${esc(t('gm_phase_name_placeholder'))}" value="${esc(ph.name || '')}"
          data-action="gm-std-phase-name" data-idx="${esc(i)}" placeholder="${esc(t('gm_phase_name_placeholder'))}">
      </div>
      <div style="display:grid;grid-template-columns:1fr 1fr;gap:.5rem;margin-bottom:.5rem">
        ${_durationField(ph, i, 'gm-std-duration')}
        <div class="lib-form-field">
          <label>${tHtml('gm_field_valve')}</label>
          ${_valveToggle(ph, i, 'gm-std-valve')}
        </div>
      </div>
      <div class="lib-form-field">
        <label>${tHtml('gm_field_pump')}</label>
        ${_toggleGroup('gm-std-pump-mode', pumpModes, mode, i)}
      </div>
      ${mode === 'power' ? html`
        <div class="lib-form-field" style="margin-top:.5rem">
          <label for="gm-std-pump-power-${esc(i)}">${tHtml('gm_field_pump_power')}</label>
          <input type="number" class="lib-input" value="${esc(pumpPower)}" min="0" max="100" step="1" id="gm-std-pump-power-${esc(i)}"
            data-action="gm-std-pump-power" data-idx="${esc(i)}">
        </div>` : html``}
      ${(mode === 'pressure' || mode === 'flow') ? _pumpTargetFields(mode, pressure, flow, i, 'std') : html``}
      ${stopsFoldHtml(html`<div class="lib-form-field">
          <label for="gm-std-vol-${esc(i)}">${tHtml('gm_field_stop_weight')}</label>
          <input type="number" class="lib-input" value="${esc(volValue)}" min="0" max="2000" step="0.1" id="gm-std-vol-${esc(i)}"
            data-action="gm-std-vol-target" data-idx="${esc(i)}">
        </div>`, _stopsOpen)}
    </div>
  `;
}

// ── Pro (Extended) profile phases ─────────────────────────────────────────

// Function, not a constant — labels must re-resolve on language change.
function _targetTypes() {
  return [
    { label: t('gm_target_pumped_gte'),     type: 'pumped',     operator: 'gte', unit: 'ml'   },
    { label: t('gm_target_volumetric_gte'), type: 'volumetric', operator: 'gte', unit: 'g'    },
    { label: t('gm_target_pressure_gte'),   type: 'pressure',   operator: 'gte', unit: 'bar'  },
    { label: t('gm_target_pressure_lte'),   type: 'pressure',   operator: 'lte', unit: 'bar'  },
    { label: t('gm_target_flow_gte'),       type: 'flow',       operator: 'gte', unit: 'ml/s' },
    { label: t('gm_target_flow_lte'),       type: 'flow',       operator: 'lte', unit: 'ml/s' },
  ];
}

function _renderProPhase(ph: GmPhase, i: number): Html {
  const { pumpIsNumber, pumpPower, mode: baseMode } = _pumpMode(ph);
  let mode = baseMode;
  const pressure = pumpIsNumber ? 0 : ((ph.pump as GmPump | undefined)?.pressure ?? 0);
  const flow = pumpIsNumber ? 0 : ((ph.pump as GmPump | undefined)?.flow ?? 0);
  if (mode === 'pressure' && pressure === -1) mode = 'hold-pressure';
  if (mode === 'flow' && flow === -1) mode = 'hold-flow';
  const trans: GmTransition = ph.transition || {};
  const rampType = trans.type || 'instant';
  const rampTarget = trans.target || 'time';
  const rampUnit = rampTarget === 'volumetric' ? 'g' : rampTarget === 'pumped' ? 'ml' : 's';
  const targets = ph.targets || [];
  const usedKeys = new Set(targets.map(tg => `${tg.type ?? ''}:${tg.operator ?? ''}`));
  const availTargets = _targetTypes().filter(tt => !usedKeys.has(`${tt.type}:${tt.operator}`));

  return html`
    <div class="gm-phase">
      <div style="display:flex;gap:.5rem;margin-bottom:.5rem">
        ${_phaseTypeSelect(ph, i, 'gm-pro-phase-type')}
        <input type="text" class="lib-input flex-1" aria-label="${esc(t('gm_phase_name_placeholder'))}" value="${esc(ph.name || '')}"
          data-action="gm-pro-phase-name" data-idx="${esc(i)}" placeholder="${esc(t('gm_phase_name_placeholder'))}">
      </div>

      <div style="display:grid;grid-template-columns:1fr 1fr;gap:.5rem;margin-bottom:.5rem">
        ${_durationField(ph, i, 'gm-pro-duration')}
        <div class="lib-form-field">
          <label for="gm-pro-temperature-${esc(i)}">${tHtml('gm_field_temperature_pro')}</label>
          <input type="number" class="lib-input" value="${esc(ph.temperature ?? 0)}" min="0" max="150" step="0.5" id="gm-pro-temperature-${esc(i)}"
            data-action="gm-pro-temperature" data-idx="${esc(i)}">
        </div>
      </div>

      <div class="lib-form-field" style="margin-bottom:.5rem">
        <label>${tHtml('gm_field_valve')}</label>
        ${_valveToggle(ph, i, 'gm-pro-valve')}
      </div>

      <div class="lib-form-field" style="margin-bottom:.5rem">
        <label>${tHtml('gm_field_pump_mode')}</label>
        ${_toggleGroup('gm-pro-pump-mode', [
          { val: 'off', label: t('gm_pump_off') }, { val: 'power', label: t('gm_pump_power') },
          { val: 'pressure', label: t('gm_pump_pressure') }, { val: 'flow', label: t('gm_pump_flow') },
          { val: 'hold-pressure', label: t('gm_pump_hold_pressure') }, { val: 'hold-flow', label: t('gm_pump_hold_flow') },
        ], mode, i)}
      </div>

      ${mode === 'power' ? html`
        <div class="lib-form-field" style="margin-bottom:.5rem">
          <label for="gm-pro-pump-power-${esc(i)}">${tHtml('gm_field_pump_power')}</label>
          <input type="number" class="lib-input" value="${esc(pumpPower)}" min="0" max="100" step="1" id="gm-pro-pump-power-${esc(i)}"
            data-action="gm-pro-pump-power" data-idx="${esc(i)}">
        </div>` : html``}

      ${(mode === 'pressure' || mode === 'flow') ? _pumpTargetFields(mode, pressure, flow, i, 'pro') : html``}

      <div class="lib-form-field" style="margin-bottom:.5rem">
        <label>${tHtml('gm_field_ramp_style')}</label>
        ${_toggleGroup('gm-pro-ramp-type',
          ['instant', 'linear', 'ease-in', 'ease-out', 'ease-in-out'].map(v => ({ val: v, label: _rampLabel(v) })),
          rampType, i)}
      </div>

      ${rampType !== 'instant' ? html`
        <div style="display:grid;grid-template-columns:1fr 1fr;gap:.5rem;margin-bottom:.5rem">
          <div class="lib-form-field">
            <label for="gm-pro-ramp-duration-${esc(i)}">${tHtml('gm_field_ramp_length')} (${esc(rampUnit)})</label>
            <input type="number" class="lib-input" value="${esc(trans.duration ?? 0)}" min="0" max="120" step="0.1" id="gm-pro-ramp-duration-${esc(i)}"
              data-action="gm-pro-ramp-duration" data-idx="${esc(i)}">
          </div>
          <div class="lib-form-field">
            <label title="${tHtml('gm_ramp_start_hint')}">${tHtml('gm_field_ramp_start')} <span class="gm-field-hint">ⓘ</span></label>
            ${_toggleGroup('gm-pro-ramp-adaptive',
              [{ val: '0', label: t('gm_ramp_start_prev') }, { val: '1', label: t('gm_ramp_start_current') }],
              trans.adaptive ? '1' : '0', i)}
          </div>
        </div>
        <div class="lib-form-field" style="margin-bottom:.5rem">
          <label>${tHtml('gm_field_ramp_target')}</label>
          ${_toggleGroup('gm-pro-ramp-target',
            ['time', 'volumetric', 'pumped'].map(v => ({ val: v, label: _rampTargetLabel(v) })),
            rampTarget, i)}
        </div>` : html``}

      ${stopsFoldHtml(html`
        ${availTargets.length ? html`
          <details class="lib-sheet-more gm-stop-add">
            <summary class="btn btn--tonal">${tHtml('gm_add_condition')}</summary>
            <div class="lib-sheet-menu-list">
              ${joinHtml(availTargets.map(tt => html`
                <button type="button" class="lib-sheet-menu-item" data-action="gm-pro-add-target"
                  data-idx="${esc(i)}" data-type="${esc(tt.type)}" data-op="${esc(tt.operator)}">${esc(tt.label)}</button>`))}
            </div>
          </details>` : html``}
        ${joinHtml(targets.map((tg, ti) => (ti ? html`<div style="text-align:center;font-size:.8em;opacity:.5">${tHtml('gm_or')}</div>${_renderProTarget(tg, i, ti)}` : _renderProTarget(tg, i, ti))))}
        ${!targets.length ? html`<div style="opacity:.5;font-size:.85em">${tHtml('gm_no_stop_conditions')}</div>` : html``}`, _stopsOpen)}
    </div>
  `;
}

function _renderProTarget(tg: GmTarget, phaseIdx: number, targetIdx: number): Html {
  const types = _targetTypes();
  const tt = types.find(o => o.type === tg.type && o.operator === (tg.operator || 'gte')) ?? types[0];
  if (!tt) return html``;
  return html`
    <div style="display:flex;align-items:center;gap:.5rem;margin-bottom:.25rem">
      <span style="flex:1;font-size:.9em">${esc(tt.label)}</span>
      <input type="number" class="lib-input" style="width:80px" aria-label="${esc(tt.label)}" value="${esc(tg.value ?? 0)}" min="${esc(tt.operator === 'gte' ? 0.1 : 0)}" max="2000" step="0.1" id="gm-target-${esc(phaseIdx)}-${esc(targetIdx)}"
        data-action="gm-pro-target-value" data-idx="${esc(phaseIdx)}" data-tidx="${esc(targetIdx)}">
      <span style="opacity:.6;font-size:.85em">${esc(tt.unit)}</span>
      <button type="button" class="btn btn--danger btn--icon" data-action="gm-pro-remove-target"
        data-idx="${esc(phaseIdx)}" data-tidx="${esc(targetIdx)}">✕</button>
    </div>
  `;
}

function _rampLabel(v: string): string {
  return ({
    instant: t('gm_ramp_instant'), linear: t('gm_ramp_linear'), 'ease-in': t('gm_ramp_ease_in'),
    'ease-out': t('gm_ramp_ease_out'), 'ease-in-out': t('gm_ramp_ease_in_out'),
  } as Record<string, string>)[v] || v;
}
function _rampTargetLabel(v: string): string {
  return ({ time: t('gm_ramp_target_time'), volumetric: t('gm_ramp_target_volumetric'), pumped: t('gm_ramp_target_pumped') } as Record<string, string>)[v] || v;
}

// ── Input bindings (called after each _render) ────────────────────────────

function _bindInputs(): void {
  // `change`, not `input` — every callback rebuilds the body, which must not
  // happen per keystroke.
  _bind('gmLabel', 'change', e => _set({ label: (e.target as HTMLInputElement).value }));
  _bind('gmDescription', 'change', e => _set({ description: (e.target as HTMLInputElement).value }));
  _bind('gmTemperature', 'change', e => _set({ temperature: parseFloat((e.target as HTMLInputElement).value) || 0 }));
  _bind('gmFavorite', 'change', e => _set({ favorite: (e.target as HTMLInputElement).checked }));
  _bind('gmUtility', 'change', e => _set({ utility: (e.target as HTMLInputElement).checked }));

  // One delegated `change` listener for every phase field, keyed by data-action.
  // #gmEditorBody itself is never replaced (only its innerHTML), so guard against
  // accumulating a new listener on every render call.
  if (_inputsBound) return;
  _inputsBound = true;
  const body = document.getElementById('gmEditorBody');
  // #2154: the stop conditions fold is re-rendered on every change; remember
  // whether it is open. `toggle` does not bubble, so listen while capturing.
  body?.addEventListener('toggle', e => {
    const fold = e.target as HTMLElement;
    if (fold.classList?.contains('pe-stops')) _stopsOpen = (fold as HTMLDetailsElement).open;
  }, true);
  body?.addEventListener('change', e => {
    const el = e.target as HTMLInputElement;
    const action = el.dataset.action;
    if (!action) return;
    const idx = Number(el.dataset.idx);
    const ph = (): GmPhase => (_profile!.phases || [])[idx] ?? {};
    const num = () => parseFloat(el.value) || 0;

    switch (action) {
      case 'gm-std-phase-name':
      case 'gm-pro-phase-name':   _editPhase(idx, { name: el.value }); break;
      case 'gm-std-duration':
      case 'gm-pro-duration':     _editPhase(idx, { duration: num() }); break;
      case 'gm-pro-temperature':  _editPhase(idx, { temperature: num() }); break;
      case 'gm-std-pump-power':
      case 'gm-pro-pump-power': { const pv = parseFloat(el.value); _editPhase(idx, { pump: isNaN(pv) ? 100 : pv }); break; }
      case 'gm-std-pressure':
      case 'gm-pro-pressure': { const pump = ph().pump; _editPhase(idx, { pump: { ...(typeof pump === 'object' ? pump : {}), pressure: num() } }); break; }
      case 'gm-std-flow':
      case 'gm-pro-flow':     { const pump = ph().pump; _editPhase(idx, { pump: { ...(typeof pump === 'object' ? pump : {}), flow: num() } }); break; }
      case 'gm-pro-ramp-duration':
        _editPhase(idx, { transition: { ...(ph().transition ?? {}), duration: num() } });
        break;
      case 'gm-std-vol-target': {
        const val = num();
        // Only the weight stop is edited here; the phase's other stops stay.
        const targets = [...(ph().targets || [])];
        const at = targets.findIndex(tg => tg.type === 'volumetric');
        if (val <= 0) { if (at >= 0) targets.splice(at, 1); }
        else if (at >= 0) targets[at] = { ...targets[at], value: val };
        else targets.push({ type: 'volumetric', operator: 'gte', value: val });
        _editPhase(idx, { targets });
        break;
      }
      case 'gm-pro-target-value': {
        const tidx = Number(el.dataset.tidx);
        const targets = [...(ph().targets || [])];
        const prevTarget = targets[tidx] ?? {};
        targets[tidx] = { ...prevTarget, value: num() };
        _editPhase(idx, { targets });
        break;
      }
    }
  });
}

function _bind(id: string, evt: string, fn: (e: Event) => void): void {
  const el = document.getElementById(id);
  if (el) el.addEventListener(evt, fn);
}

// ── Event delegation (wired by boot/delegation.ts via body click) ────────────────────

export function handleGmEditorAction(action: string, el: HTMLElement): void {
  if (!_profile) return;
  const idx = Number(el.dataset.idx ?? 0);
  const ph = (): GmPhase => (_profile!.phases || [])[idx] ?? {};
  const existingPower = (): number => {
    const pump = ph().pump;
    return typeof pump === 'number' && pump > 0 ? pump : 100;
  };

  switch (action) {
    case 'gm-editor-close': void requestCloseGaggiMateEditor(); break;
    case 'gm-editor-save':  void saveGaggiMateProfile(); break;

    case 'gm-type': {
      const val = el.dataset.val;
      // Converting to pro: give every phase a transition field if it lacks one.
      const phases = (_profile.phases || []).map(p => {
        if (val === 'pro' && !p.transition) {
          return { ...p, temperature: p.temperature ?? 0, transition: { type: 'instant', duration: 0, adaptive: true, target: 'time' } };
        }
        return p;
      });
      _profile = { ..._profile, type: val, phases };
      _render();
      break;
    }

    case 'gm-add-phase':     _addPhase(); break;
    case 'gm-remove-phase':  _removePhase(idx); break;
    // #2154: a timeline chip shows that phase's fields; the profile is untouched.
    case 'gm-select-phase':
      _currentPhaseIdx = Math.max(0, Math.min(idx, (_profile.phases?.length ?? 1) - 1));
      _stopsOpen = false;
      _render();
      break;

    // Shared between Standard and Pro — identical body either way.
    case 'gm-std-phase-type':
    case 'gm-pro-phase-type': _setPhase(idx, { phase: (el as HTMLInputElement).value }); break;
    case 'gm-std-valve':
    case 'gm-pro-valve':      _setPhase(idx, { valve: Number(el.dataset.val) }); break;

    case 'gm-std-pump-mode': {
      const v = el.dataset.val;
      // #2163: the selected mode keeps its values; Pressure <-> Flow keeps both numbers.
      if (v === _pumpMode(ph()).mode) break;
      const pump = ph().pump;
      const keep: GmPump = typeof pump === 'object' ? pump : {};
      _setPhase(idx, { pump: v === 'off' ? 0 : v === 'power' ? existingPower() : { target: v, pressure: keep.pressure ?? 0, flow: keep.flow ?? 0 } });
      break;
    }
    case 'gm-pro-pump-mode': {
      const v = el.dataset.val;
      const pump = ph().pump;
      const existingP = typeof pump === 'object' ? ((pump.pressure ?? 0) > 0 ? (pump.pressure ?? 0) : 0) : 0;
      const existingF = typeof pump === 'object' ? ((pump.flow ?? 0) > 0 ? (pump.flow ?? 0) : 0) : 0;
      let next: number | GmPump;
      if (v === 'off') next = 0;
      else if (v === 'power') next = existingPower();
      else if (v === 'hold-pressure') next = { target: 'pressure', pressure: -1, flow: existingF };
      else if (v === 'hold-flow')     next = { target: 'flow', pressure: existingP, flow: -1 };
      else next = { target: v, pressure: existingP, flow: existingF };
      _setPhase(idx, { pump: next });
      break;
    }
    case 'gm-pro-ramp-type': {
      const rt = el.dataset.val;
      _setPhase(idx, { transition: { ...(ph().transition ?? {}), type: rt, duration: rt === 'instant' ? 0 : ph().transition?.duration || 0 } });
      break;
    }
    case 'gm-pro-ramp-adaptive':
      _setPhase(idx, { transition: { ...(ph().transition ?? {}), adaptive: el.dataset.val === '1' } });
      break;
    case 'gm-pro-ramp-target':
      _setPhase(idx, { transition: { ...(ph().transition ?? {}), target: el.dataset.val } });
      break;
    case 'gm-pro-add-target':
      _setPhase(idx, { targets: [...(ph().targets || []), { type: el.dataset.type, operator: el.dataset.op, value: 0 }] });
      break;
    case 'gm-pro-remove-target': {
      const tidx = Number(el.dataset.tidx);
      _setPhase(idx, { targets: (ph().targets || []).filter((_, i) => i !== tidx) });
      break;
    }
  }
}
