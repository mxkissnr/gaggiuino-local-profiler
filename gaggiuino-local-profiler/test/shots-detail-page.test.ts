// #2152: the shot detail in the Home Assistant page pattern (design doc,
// "Page anatomy"). Pins what the shot page module builds or opens: the notes
// sheet (the static note fields moved into the shared detail sheet, a pending
// save flushed on close and the page redrawn once a changed note has saved),
// the share menu, the compare sheet, the Process group, the verdict's
// comparison line and the similar-shots title. Fake DOM, no jsdom (same style as the
// orders page test).
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import type { ShotMetrics } from '../public-src/api/types.js';
import type { CompareSide } from '../public-src/views/shots/detail-page.js';
import type { ShotRow } from '../public-src/views/shots/shared.js';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import postcss from 'postcss';

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {}, removeItem: () => {} };
g.navigator ??= { language: 'en-US' };
g.window ??= globalThis;

interface SheetOptions {
  title: string;
  body: string;
  sub?: string;
  dialog?: boolean;
  content?: unknown;
  anchor?: unknown;
  onClose?: () => void;
}

const sheet = vi.hoisted(() => ({
  openDetailSheet: vi.fn<(opts: SheetOptions) => void>(),
  requestCloseDetailSheet: vi.fn<() => void>(),
  closeDetailSheet: vi.fn<() => void>(),
}));
vi.mock('../public-src/components/detail-sheet.js', () => sheet);

// The annotation module runs the real autosave; the page module only needs
// its flush and its busy flag.
const ann = vi.hoisted(() => ({
  flushAutoSave: vi.fn<() => void>(),
  annotationBusy: vi.fn<() => boolean>(() => false),
}));
vi.mock('../public-src/views/shots/annotation.js', () => ann);

const list = vi.hoisted(() => ({ toggleCompare: vi.fn<(id: number) => void>() }));
vi.mock('../public-src/components/sidebar.js', () => list);

const card = vi.hoisted(() => ({ shareCard: vi.fn<(format?: string) => Promise<void>>(() => Promise.resolve()) }));
vi.mock('../public-src/views/shots/export.js', () => card);

const { S } = await import('../public-src/state/index.js');
const { t } = await import('../public-src/i18n.js');
const page = await import('../public-src/views/shots/detail-page.js');
const { formatDate } = await import('../public-src/utils.js');
const { shotSubtitleText, shotDateText } = page;

interface FakeEl {
  id: string;
  innerHTML: string;
  title: string;
  attrs: Record<string, string>;
  setAttribute: (name: string, value: string) => void;
}

function fakeEl(id: string): FakeEl {
  const el: FakeEl = {
    id,
    innerHTML: '',
    title: '',
    attrs: {},
    setAttribute: (name: string, value: string) => { el.attrs[name] = value; },
  };
  return el;
}

interface FieldEl {
  hidden: boolean;
  style: { display: string };
  focus: ReturnType<typeof vi.fn>;
  box: { scrollIntoView: ReturnType<typeof vi.fn> };
  closest: ReturnType<typeof vi.fn>;
}

// A note field in the sheet: the page focuses it and centres its block.
function fieldEl(hidden = false, display = ''): FieldEl {
  const box = { scrollIntoView: vi.fn() };
  return { hidden, style: { display }, focus: vi.fn(), box, closest: vi.fn(() => box) };
}

let els: Record<string, FakeEl> = {};
function installDoc(ids: string[]): void {
  els = Object.fromEntries(ids.map(id => [id, fakeEl(id)]));
  g.document = { getElementById: (id: string) => els[id] ?? null };
}

function shot(id: number, over: Record<string, unknown> = {}): Record<string, unknown> {
  return { id, nativeId: id, timestamp: 1_700_000_000 + id * 60, profileName: 'Adaptive', score: 80, annotation: { coffee: 'Guji' }, ...over };
}

function setShots(rows: Record<string, unknown>[]): void {
  S.shots = rows as typeof S.shots;
}

function lastSheet(): SheetOptions {
  const call = sheet.openDetailSheet.mock.calls.at(-1);
  if (!call) throw new Error('openDetailSheet was not called');
  return call[0];
}

const count = (text: string, part: string): number => text.split(part).length - 1;

beforeEach(() => {
  vi.clearAllMocks();
  ann.annotationBusy.mockImplementation(() => false);
  S.currentLang = 'en';
  S.primaryShotId = null;
  S.compareShotId = null;
  setShots([]);
  installDoc([]);
});

afterEach(() => {
  vi.useRealTimers();
  delete g.updateView;
});

describe('notes sheet (#2152)', () => {
  it('opens the static note fields in the detail sheet, a dialog on desktop', () => {
    installDoc(['shotNotesPanel']);
    setShots([shot(1)]);
    S.primaryShotId = 1;
    page.openShotNotes();
    expect(sheet.openDetailSheet).toHaveBeenCalledTimes(1);
    const opts = lastSheet();
    expect(opts.content).toBe(els.shotNotesPanel);
    expect(opts.dialog).toBe(true);
    expect(opts.title).toBe(t('shot_notes_all'));
  });

  it('opens nothing without the panel or an open shot', () => {
    setShots([shot(1)]);
    S.primaryShotId = 1;
    page.openShotNotes();
    installDoc(['shotNotesPanel']);
    S.primaryShotId = null;
    page.openShotNotes();
    expect(sheet.openDetailSheet).not.toHaveBeenCalled();
  });

  it('saves a pending edit on close and redraws the page once the changed note has saved', () => {
    const updateView = vi.fn();
    g.updateView = updateView;
    installDoc(['shotNotesPanel']);
    const row = shot(1, { annotation: { notes: 'thin' } });
    setShots([row]);
    S.primaryShotId = 1;
    page.openShotNotes();
    row.annotation = { notes: 'sweet' };
    lastSheet().onClose?.();
    expect(ann.flushAutoSave).toHaveBeenCalledTimes(1);
    expect(updateView).toHaveBeenCalledTimes(1);
  });

  it('leaves the page alone when nothing changed', () => {
    const updateView = vi.fn();
    g.updateView = updateView;
    installDoc(['shotNotesPanel']);
    setShots([shot(1)]);
    S.primaryShotId = 1;
    page.openShotNotes();
    lastSheet().onClose?.();
    expect(ann.flushAutoSave).toHaveBeenCalledTimes(1);
    expect(updateView).not.toHaveBeenCalled();
  });

  it('waits for a running save before it redraws', () => {
    vi.useFakeTimers();
    const updateView = vi.fn();
    g.updateView = updateView;
    installDoc(['shotNotesPanel']);
    const row = shot(1);
    setShots([row]);
    S.primaryShotId = 1;
    page.openShotNotes();
    row.annotation = { coffee: 'Santos' };
    ann.annotationBusy.mockReturnValueOnce(true).mockReturnValueOnce(true);
    lastSheet().onClose?.();
    expect(updateView).not.toHaveBeenCalled();
    vi.advanceTimersByTime(100);
    expect(updateView).not.toHaveBeenCalled();
    vi.advanceTimersByTime(100);
    expect(updateView).toHaveBeenCalledTimes(1);
  });
});

describe('notes sheet at a field (#2164)', () => {
  it('opens at the bean field and focuses its select', () => {
    installDoc(['shotNotesPanel']);
    const bean = fieldEl();
    els.annCoffee = bean as unknown as FakeEl;
    setShots([shot(1)]);
    S.primaryShotId = 1;
    page.openShotNotes('bean');
    expect(sheet.openDetailSheet).toHaveBeenCalledTimes(1);
    expect(lastSheet().title).toBe(t('shot_notes_all'));
    expect(lastSheet().dialog).toBe(true);
    expect(bean.focus).toHaveBeenCalledWith({ preventScroll: true });
    expect(bean.box.scrollIntoView).toHaveBeenCalledWith({ block: 'center' });
    const open = sheet.openDetailSheet.mock.invocationCallOrder[0]!;
    expect(bean.focus.mock.invocationCallOrder[0]!).toBeGreaterThan(open);
  });

  it('opens at the dose field (#2273)', () => {
    installDoc(['shotNotesPanel']);
    const dose = fieldEl();
    els.annDose = dose as unknown as FakeEl;
    setShots([shot(1)]);
    S.primaryShotId = 1;
    page.openShotNotes('dose');
    expect(sheet.openDetailSheet).toHaveBeenCalledTimes(1);
    expect(lastSheet().title).toBe(t('shot_notes_all'));
    expect(dose.focus).toHaveBeenCalledWith({ preventScroll: true });
    expect(dose.box.scrollIntoView).toHaveBeenCalledWith({ block: 'center' });
  });

  it('opens at the grinder select when the library has grinders', () => {
    installDoc(['shotNotesPanel']);
    const grinder = fieldEl();
    const other = fieldEl(false, 'none');
    els.annGrinder = grinder as unknown as FakeEl;
    els.annGrinderOther = other as unknown as FakeEl;
    setShots([shot(1)]);
    S.primaryShotId = 1;
    page.openShotNotes('grinder');
    expect(grinder.focus).toHaveBeenCalledWith({ preventScroll: true });
    expect(grinder.box.scrollIntoView).toHaveBeenCalledWith({ block: 'center' });
    expect(other.focus).not.toHaveBeenCalled();
  });

  it('falls back to the free-text grinder input when the select is hidden', () => {
    installDoc(['shotNotesPanel']);
    const grinder = fieldEl(true);
    const other = fieldEl();
    els.annGrinder = grinder as unknown as FakeEl;
    els.annGrinderOther = other as unknown as FakeEl;
    setShots([shot(1)]);
    S.primaryShotId = 1;
    page.openShotNotes('grinder');
    expect(other.focus).toHaveBeenCalledWith({ preventScroll: true });
    expect(other.box.scrollIntoView).toHaveBeenCalledWith({ block: 'center' });
    expect(grinder.focus).not.toHaveBeenCalled();
  });

  it('All notes opens at the top and moves no focus', () => {
    installDoc(['shotNotesPanel']);
    const bean = fieldEl();
    const grinder = fieldEl();
    els.annCoffee = bean as unknown as FakeEl;
    els.annGrinder = grinder as unknown as FakeEl;
    setShots([shot(1)]);
    S.primaryShotId = 1;
    page.openShotNotes();
    expect(sheet.openDetailSheet).toHaveBeenCalledTimes(1);
    expect(lastSheet().title).toBe(t('shot_notes_all'));
    expect(bean.focus).not.toHaveBeenCalled();
    expect(grinder.focus).not.toHaveBeenCalled();
    expect(bean.box.scrollIntoView).not.toHaveBeenCalled();
    expect(grinder.box.scrollIntoView).not.toHaveBeenCalled();
  });

  it('opening at a field writes nothing', () => {
    installDoc(['shotNotesPanel']);
    els.annGrinder = fieldEl() as unknown as FakeEl;
    setShots([shot(1)]);
    S.primaryShotId = 1;
    page.openShotNotes('grinder');
    expect(sheet.openDetailSheet).toHaveBeenCalledTimes(1);
    expect(ann.flushAutoSave).not.toHaveBeenCalled();
  });
});

describe('Coffee rows (#2164)', () => {
  it('shows the saved label as it is', () => {
    expect(page.coffeeRowText('K6 · Grind 12', 'Niche', 'Add bean')).toEqual({ text: 'K6 · Grind 12', prefilled: false });
    expect(page.coffeeRowText('K6 · Grind 12', '', 'Add bean')).toEqual({ text: 'K6 · Grind 12', prefilled: false });
  });

  it('shows the prefilled default, marked, instead of a dash', () => {
    expect(page.coffeeRowText(null, 'Niche', 'Add bean')).toEqual({ text: 'Niche', prefilled: true });
    expect(page.coffeeRowText('', 'Guji', 'Add bean')).toEqual({ text: 'Guji', prefilled: true });
    expect(page.coffeeRowText('Huila', 'Guji', 'Add bean')).toEqual({ text: 'Huila', prefilled: false });
  });

  it('shows the call to add one when nothing is saved or prefilled', () => {
    expect(page.coffeeRowText(null, '', 'Add bean')).toEqual({ text: 'Add bean', prefilled: false });
    expect(page.coffeeRowText('', '', 'Add grinder')).toEqual({ text: 'Add grinder', prefilled: false });
  });

  it('mutes a default and shows its hint, and clears both for a saved value', () => {
    installDoc([]);
    const value = { textContent: '', className: '', hidden: false };
    const hint = { textContent: '', className: '', hidden: true };
    els.beanVal = value as unknown as FakeEl;
    els.beanDefaultHint = hint as unknown as FakeEl;
    page.showCoffeeRow('beanVal', 'beanDefaultHint', '', 'Guji');
    expect(value.textContent).toBe('Guji');
    expect(value.className).toBe('settings-row-title settings-row-title--muted');
    expect(hint.hidden).toBe(false);
    expect(hint.textContent).toBe('');
    page.showCoffeeRow('beanVal', 'beanDefaultHint', 'Huila', 'Guji');
    expect(value.textContent).toBe('Huila');
    expect(value.className).toBe('settings-row-title');
    expect(hint.hidden).toBe(true);
  });

  it('an empty row invites adding a bean or a grinder, muted, without the default hint', () => {
    installDoc([]);
    const beanVal = { textContent: '', className: '', hidden: false };
    const beanHint = { textContent: '', className: '', hidden: false };
    const grinderVal = { textContent: '', className: '', hidden: false };
    const grinderHint = { textContent: '', className: '', hidden: false };
    els.beanVal = beanVal as unknown as FakeEl;
    els.beanDefaultHint = beanHint as unknown as FakeEl;
    els.grinderVal = grinderVal as unknown as FakeEl;
    els.grinderDefaultHint = grinderHint as unknown as FakeEl;
    page.showCoffeeRow('beanVal', 'beanDefaultHint', null, '');
    expect(beanVal.textContent).toBe(t('shot_add_bean'));
    expect(beanVal.textContent).not.toBe('–');
    expect(beanVal.className).toBe('settings-row-title settings-row-title--muted');
    expect(beanHint.hidden).toBe(true);
    page.showCoffeeRow('grinderVal', 'grinderDefaultHint', '', '');
    expect(grinderVal.textContent).toBe(t('shot_add_grinder'));
    expect(grinderVal.className).toBe('settings-row-title settings-row-title--muted');
    expect(grinderHint.hidden).toBe(true);
  });

  it('the page feeds both rows from the same defaults as the notes sheet', () => {
    const src = read('views/shots/index.ts');
    expect(src).toContain('const prefill = _applyShotDefaults(ann);');
    expect(src).toContain("import { renderAnnotationPanel, annotationBusy, _applyShotDefaults, renderHeroPhoto } from './annotation.js';");
    expect(src).toContain("showCoffeeRow('beanVal', 'beanDefaultHint', beanLabel(ann, true), beanLabel(prefill, true));");
    expect(src).toContain("showCoffeeRow('grinderVal', 'grinderDefaultHint', grinderLabel, prefill?.grinder || '');");
  });
});

describe('share menu (#2165)', () => {
  it('shares the chosen format without a sheet', () => {
    page.chooseShareFormat('story');
    expect(card.shareCard).toHaveBeenCalledWith('story');
    expect(sheet.openDetailSheet).not.toHaveBeenCalled();
    expect(sheet.closeDetailSheet).not.toHaveBeenCalled();
  });

  it('has no share sheet any more', () => {
    expect('openShotShare' in page).toBe(false);
  });

  it('shares the card without client-side verdict values (#2327)', () => {
    S.primaryShotId = 7;
    page.chooseShareFormat('square');
    expect(card.shareCard).toHaveBeenCalledWith('square');
    expect('rememberShotVerdict' in page).toBe(false);
    expect('cardVerdictFor' in page).toBe(false);
    const view = read('views/shots/index.ts');
    expect(view).not.toContain('rememberShotVerdict');
    expect(view).not.toContain('findPreviousComparableShot');
    expect(view).toContain('const compare = shotAdvice?.compare ?? null;');
    expect(read('views/shots/export.ts')).toContain("getPropertyValue('--accent')");
  });
});

describe('compare (#2152)', () => {
  it('lists the newest other shots, newest first, without the open one', () => {
    setShots([shot(1), shot(2, { score: 91 }), shot(3)]);
    S.primaryShotId = 3;
    const anchor = fakeEl('shotCompareBtn');
    page.onShotCompareClick(anchor as unknown as HTMLElement);
    const opts = lastSheet();
    expect(opts.title).toBe(t('shot_compare_pick'));
    expect(opts.anchor).toBe(anchor);
    const two = opts.body.indexOf('data-action="pick-compare-shot" data-id="2"');
    const one = opts.body.indexOf('data-action="pick-compare-shot" data-id="1"');
    expect(two).toBeGreaterThan(-1);
    expect(one).toBeGreaterThan(two);
    expect(opts.body).not.toContain('data-id="3"');
    expect(opts.body).toContain('>91</span>');
  });

  it('offers at most COMPARE_PICK_LIMIT shots', () => {
    setShots(Array.from({ length: 40 }, (_, i) => shot(i + 1)));
    S.primaryShotId = 40;
    page.onShotCompareClick(null);
    expect(page.COMPARE_PICK_LIMIT).toBe(30);
    expect(count(lastSheet().body, 'data-action="pick-compare-shot"')).toBe(30);
  });

  it('says so when there is no other shot', () => {
    setShots([shot(1)]);
    S.primaryShotId = 1;
    page.onShotCompareClick(null);
    expect(lastSheet().body).toContain(t('shot_compare_none'));
  });

  it('ends a running comparison instead of opening the picker', () => {
    setShots([shot(1), shot(2)]);
    S.primaryShotId = 1;
    S.compareShotId = 2;
    page.onShotCompareClick(null);
    expect(list.toggleCompare).toHaveBeenCalledWith(2);
    expect(sheet.openDetailSheet).not.toHaveBeenCalled();
  });

  it('compares with the picked shot and closes the sheet', () => {
    page.pickCompareShot(2);
    expect(sheet.closeDetailSheet).toHaveBeenCalledTimes(1);
    expect(list.toggleCompare).toHaveBeenCalledWith(2);
  });

  it('names the bar button after what a click does', () => {
    installDoc(['shotCompareBtn']);
    page.syncShotCompareButton(true);
    expect(els.shotCompareBtn?.attrs['aria-label']).toBe(t('shot_compare_end'));
    expect(els.shotCompareBtn?.title).toBe(t('shot_compare_end'));
    expect(els.shotCompareBtn?.innerHTML).toContain('M6 6l12 12');
    page.syncShotCompareButton(false);
    expect(els.shotCompareBtn?.attrs['aria-label']).toBe(t('shot_compare_pick'));
    expect(els.shotCompareBtn?.innerHTML).toContain('M7 7h11');
  });
});

describe('Process group (#2152)', () => {
  it('renders one row per value with its change and the channeling warning', () => {
    const markup = page.processGroupHtml([
      { titleKey: 'process_pressure', value: '8.7 bar / 9.0 bar', delta: '+0.3 bar', deltaTitle: 'vs. Shot 41', channeling: true },
      { titleKey: 'process_flow', value: '2.3 ml/s / 2.0 ml/s', delta: null, deltaTitle: '' },
    ]);
    expect(markup).toContain(`<h2 class="section-title">${t('shot_section_process')}</h2>`);
    expect(count(markup, 'class="settings-row settings-row-static"')).toBe(2);
    expect(markup).toContain(t('process_pressure'));
    expect(markup).toContain('8.7 bar / 9.0 bar');
    expect(markup).toContain('<span class="badge shot-delta" title="vs. Shot 41">+0.3 bar</span>');
    expect(count(markup, 'shot-delta')).toBe(1);
    expect(count(markup, 'badge badge--err')).toBe(1);
  });
});

describe('Process targets (#2298)', () => {
  it('shows the target after the value when the profile sets one', () => {
    const markup = page.processGroupHtml([{ titleKey: 'process_flow', value: '2.3 ml/s', target: 2, unit: ' ml/s', delta: null, deltaTitle: '' }]);
    expect(markup).toContain('<span class="settings-row-value">2.3 ml/s / 2.0 ml/s</span>');
  });

  it('leaves out a target that is missing or zero', () => {
    const markup = page.processGroupHtml([
      { titleKey: 'process_flow', value: '2.5 ml/s', target: 0, unit: ' ml/s', delta: null, deltaTitle: '' },
      { titleKey: 'process_flow', value: '2.5 ml/s', target: null, unit: ' ml/s', delta: null, deltaTitle: '' },
      { titleKey: 'process_flow', value: '2.5 ml/s', target: 0.04, unit: ' ml/s', delta: null, deltaTitle: '' },
      { titleKey: 'process_flow', value: '2.5 ml/s', delta: null, deltaTitle: '' },
    ]);
    expect(count(markup, '<span class="settings-row-value">2.5 ml/s</span>')).toBe(4);
    expect(markup).not.toContain('2.5 ml/s / ');
    expect(page.processTarget(0)).toBeNull();
    expect(page.processTarget(null)).toBeNull();
    expect(page.processTarget(Number.NaN)).toBeNull();
    expect(page.processTarget(9)).toBe(9);
  });

  it('the shot page hands each target to the Process group', () => {
    const src = read('views/shots/index.ts');
    expect(src).toContain('target: mA?.targetPressureBar ?? null,');
    expect(src).toContain('target: mA?.targetFlowMlS ?? null,');
    expect(src).toContain('target: mA?.targetTempC ?? null,');
    expect(src).not.toContain("' ml/s')} / ${fmt(");
  });

  it('names the target in the title only when the row shows one', () => {
    const withTarget = page.processGroupHtml([
      { titleKey: 'process_flow', value: '2.3 ml/s', target: 2, unit: ' ml/s', delta: null, deltaTitle: '' },
      { titleKey: 'process_temp', value: '93.0 °C', target: 93, unit: ' °C', delta: null, deltaTitle: '' },
      { titleKey: 'process_pressure', value: '8.7 bar', target: 9, unit: ' bar', delta: null, deltaTitle: '' },
    ]);
    expect(withTarget).toContain(t('process_flow_target'));
    expect(withTarget).toContain(t('process_temp_target'));
    expect(withTarget).toContain(t('process_pressure_target'));
    const withoutTarget = page.processGroupHtml([
      { titleKey: 'process_flow', value: '2.3 ml/s', target: 0, unit: ' ml/s', delta: null, deltaTitle: '' },
      { titleKey: 'process_temp', value: '93.0 °C', target: 0, unit: ' °C', delta: null, deltaTitle: '' },
      { titleKey: 'process_pressure', value: '8.7 bar', target: 0, unit: ' bar', delta: null, deltaTitle: '' },
    ]);
    expect(withoutTarget).toContain(t('process_flow'));
    expect(withoutTarget).toContain(t('process_temp'));
    expect(withoutTarget).toContain(t('process_pressure'));
    expect(withoutTarget).not.toContain(t('process_flow_target'));
    expect(withoutTarget).not.toContain(t('process_temp_target'));
    expect(withoutTarget).not.toContain(t('process_pressure_target'));
  });
});

describe('Energy of a brew (#2511)', () => {
  it('shows the energy, its cost only with a price, and nothing without a reading', () => {
    const text = page.energyText;
    expect(text(metrics({}))).toBe('-');
    expect(text(null)).toBe('-');
    expect(text(metrics({ energyWh: 7.25 }))).toMatch(/^7\.[23] Wh$/);
    const priced = text(metrics({ energyWh: 7.25, energyCostEur: 0.0021025 }));
    expect(priced).toMatch(/Wh · .*0[.,]0021/);
    expect(priced).toContain('€');
  });
});

// #2312: the Recipe zone reads the figures the server serves, so the page
// keeps no rule of its own. Every field starts null/off unless overridden.
const metrics = (over: Partial<ShotMetrics>): ShotMetrics => ({
  doseG: null, yieldG: null, ratio: null, eyPct: null, eyBand: null,
  preinfusionS: null, extractionS: null, channeling: false,
  avgPressureBar: null, avgFlowMlS: null, avgTempC: null, sdTempC: null,
  targetPressureBar: null, targetFlowMlS: null, targetTempC: null, energyWh: null, energyCostEur: null, ...over,
});

describe('Recipe figures from the served metrics (#2312)', () => {
  it('recipe figures come from the served metrics (#2312)', () => {
    expect(page.recipeFigures(metrics({ doseG: 18, yieldG: 36.2, ratio: 36.2 / 18, eyPct: 20, eyBand: 'great' })))
      .toEqual({ doseYield: '18.0 g → 36.2 g', addDose: false, ratio: '1:2.0', ey: { text: 'EY 20.0 %', cls: 'score-great' } });
    expect(page.recipeFigures(metrics({ yieldG: 40, ratio: 2, eyPct: 17, eyBand: 'ok' })).ey?.cls).toBe('score-ok');
    expect(page.recipeFigures(metrics({ yieldG: 40, ratio: 2, eyPct: 12, eyBand: 'bad' })).ey?.cls).toBe('score-bad');
  });

  it('shows the yield without a dose and offers to add one (#2273)', () => {
    expect(page.recipeFigures(metrics({ yieldG: 36 })))
      .toEqual({ doseYield: '- → 36.0 g', addDose: true, ratio: null, ey: null });
  });

  it('updateView shows the add-dose button only when the figures ask for it (#2273)', () => {
    expect(read('views/shots/index.ts')).toContain("toggleAttribute('hidden', !recipe.addDose)");
  });

  it('no yield, no recipe figures', () => {
    const none = { doseYield: null, addDose: false, ratio: null, ey: null };
    expect(page.recipeFigures(null)).toEqual(none);
    expect(page.recipeFigures(undefined)).toEqual(none);
    expect(page.recipeFigures(metrics({ doseG: 18 }))).toEqual(none);
  });

  it('the shot page computes no metrics itself (#2312)', () => {
    const src = read('views/shots/index.ts');
    for (const call of ['avgActive(', 'stddev(', 'detectPhases(', 'detectChanneling(', 'dA.weight.map']) {
      expect(src).not.toContain(call);
    }
    expect(src).toContain('recipeFigures(shotB ? null : mA)');
  });
});

describe('dial-in wizard and exports render served metrics (#2312)', () => {
  it('the remaining callers keep no TS metric math', () => {
    for (const file of ['views/dialin-wizard.ts', 'views/shots/export.ts', 'views/live.ts', 'views/dialin.ts']) {
      const src = read(file);
      for (const call of ['calcBrewRatio(', 'detectChanneling(', 'detectPhases(', 'avgActive(']) {
        expect(src, `${file} still calls ${call}`).not.toContain(call);
      }
    }
  });

  it('the CSV header names the served yield', () => {
    const src = read('views/shots/export.ts');
    expect(src).toContain("'Yield (g)'");
    expect(src).not.toContain('Max Weight (g)');
  });
});

describe('verdict line and similar shots (#2152)', () => {
  it('names the compared shot and whether it shares the bean', () => {
    expect(page.verdictComparisonText(null)).toBe('');
    expect(page.verdictComparisonText({ shotNumber: 41, sameBean: true }))
      .toBe('vs. Shot 41, the last one with this profile and bean');
    expect(page.verdictComparisonText({ shotNumber: 41, sameBean: false }))
      .toBe('vs. Shot 41, the last one with this profile');
  });

  it('titles the similar shots fold with their number', () => {
    expect(page.similarShotsTitle(4)).toBe('Similar shots · 4');
  });
});

const SRC = join(import.meta.dirname, '..', 'public-src');
const read = (rel: string): string => readFileSync(join(SRC, rel), 'utf8');
const indexHtml = read('index.html');
const between = (from: string, to: string): string => {
  const start = indexHtml.indexOf(from);
  const end = start === -1 ? -1 : indexHtml.indexOf(to, start);
  return end === -1 ? '' : indexHtml.slice(start, end);
};

// #2152, #2327: the rule itself (same profile and machine, same bean when the
// shot names one) lives in Go (Service.GetPreviousComparable); the page only
// reads the shot the server serves with the advice.
describe('the shot the verdict compares against (#2152)', () => {
  it('takes the newest earlier shot with the same profile, machine and bean', async () => {
    const view = read('views/shots/index.ts');
    expect(view).toContain('const compare = shotAdvice?.compare ?? null;');
    expect(view).toContain('const previousShot = compare ? { id: compare.shotId, number: compare.shotNumber } : null;');
    expect(view).toContain("await ensureCurves([shotA.id, shotB && shotB.id].filter(Boolean));");
    expect(view).toContain("t('delta_vs_shot', previousShot.number)");
    expect(view).toContain("t('chart_prev_suffix', previousShot.number)");
    expect(view).toContain('const mPrev = previousShot ? getShotMetrics(previousShot.id) : null;');
    const utils = await import('../public-src/views/shots/utils.js');
    expect('findPreviousComparableShot' in utils).toBe(false);
    expect('findPreviousShot' in utils).toBe(false);
    expect(read('views/shots/utils.ts')).not.toContain('findPreviousComparableShot');
  });
});

describe('shot page markup (#2152)', () => {
  const bar = between('<div class="shot-bar">', '<div class="shot-layout">');
  const layout = between('<div class="shot-layout">', '<div class="shot-notes-panels" hidden>');
  const panel = between('<div class="shot-notes-panels" hidden>', '</div><!-- #shots-view -->');

  it('opens with a top app bar: title, compare, share and the downloads in the overflow menu', () => {
    expect(bar).toContain('<h1 id="topTitle" class="settings-bar-title">');
    expect(bar).toContain('class="lib-sheet-iconbtn" id="shotCompareBtn"');
    expect(bar).toContain('<summary id="shareCardBtn"');
    const more = between('<details class="lib-sheet-more shot-more" id="shotMore">', '</details>');
    for (const id of ['exportShotBtn', 'exportProfileBtn', 'exportAllCsvBtn']) {
      expect(more, id).toContain(`class="lib-sheet-menu-item" id="${id}"`);
    }
  });

  it('puts the share formats into a menu in the shared pattern (#2165)', () => {
    const share = between('<details class="lib-sheet-more shot-share" id="shotShare">', '</details>');
    expect(share).toContain('<summary id="shareCardBtn" data-i18n-title="share_card_tooltip"');
    expect(share).toContain('<button type="button" class="lib-sheet-menu-item" data-action="share-shot-card" data-format="square">');
    expect(share).toContain('<button type="button" class="lib-sheet-menu-item" data-action="share-shot-card" data-format="story">');
    expect(share).toContain('<span data-i18n="card_fmt_square">');
    expect(share).toContain('<span data-i18n="card_fmt_story">');
    expect(count(share, '<svg class="rail-icon sm"')).toBe(2);
    expect(count(indexHtml, 'id="shareCardBtn"')).toBe(1);
  });

  it('gives every download an icon and a label that says what it does (#2165)', () => {
    const more = between('<details class="lib-sheet-more shot-more" id="shotMore">', '</details>');
    expect(count(more, '<svg class="rail-icon sm"')).toBe(3);
    for (const key of ['export_shot_menu', 'btn_export_profile', 'export_csv_title']) {
      expect(more, key).toContain(`<span data-i18n="${key}">`);
    }
    expect(more).not.toContain('\u2193');
    for (const lang of ['de', 'en', 'es', 'fr', 'it', 'nl']) {
      const locale = read('i18n/' + lang + '.ts');
      expect(locale, lang).toContain(`export_shot_menu:'`);
      expect(locale, lang).not.toContain(`btn_export_profile:'\u2193`);
    }
  });

  it('keeps the stars and the taste tag on the page and every other note field in the notes sheet', () => {
    for (const id of ['starRating', 'tasteTagPillsContainer', 'quickCloneBtn', 'shotNotesOpen']) {
      expect(layout, id).toContain(`id="${id}"`);
      expect(panel, id).not.toContain(`id="${id}"`);
    }
    for (const id of ['annDrinkType', 'annCoffee', 'annBasket', 'annPuckScreen', 'annGrinder', 'annGrindSetting', 'annDose', 'annTds', 'annNotes', 'annPhotoPickBtn', 'autoSaveStatus']) {
      expect(panel, id).toContain(`id="${id}"`);
      expect(layout, id).not.toContain(`id="${id}"`);
    }
    // #2273 adds the yield card's Add dose button to the three sheet openers.
    expect(count(layout, 'data-shot-notes-open')).toBe(4);
  });

  it('heads Notes, Coffee and Process with the shared section title', () => {
    expect(layout).toContain('<h2 class="section-title" data-i18n="ann_title">');
    expect(layout).toContain('<h2 class="section-title" data-i18n="settings_group_coffee">');
    expect(layout).toContain('<section class="shot-process" id="shotProcess"></section>');
  });

  it('gives the bean and grinder rows their own field and distinct icons (#2164)', () => {
    const coffee = between('<section class="shot-coffee">', '</section>');
    expect(coffee).toContain('data-shot-notes-open="bean"');
    expect(coffee).toContain('data-shot-notes-open="grinder"');
    expect(coffee).toContain('M6 12c0-4 3-7.5 7-7.5S19 8 19 12s-3.5 7-7.5 7A6.5 6.5 0 0 1 6 12z');
    expect(count(coffee, 'M6 12c0-4 3-7.5 7-7.5')).toBe(1);
    expect(coffee).toContain('M12 6.5V3.5h5.5');
    expect(coffee).not.toContain('M17 8h1a3 3 0 0 1 0 6h-1');
    expect(coffee).not.toContain('M12 4v4M12 16v4');
    expect(read('icons.ts')).toContain('M6 12c0-4 3-7.5 7-7.5S19 8 19 12s-3.5 7-7.5 7A6.5 6.5 0 0 1 6 12z');
  });

  it('marks a default bean or grinder with the shared hint (#2164)', () => {
    const coffee = between('<section class="shot-coffee">', '</section>');
    expect(coffee).toContain('<span class="settings-row-value" id="beanDefaultHint" data-i18n="lib_grinder_default" hidden>');
    expect(coffee).toContain('<span class="settings-row-value" id="grinderDefaultHint" data-i18n="lib_grinder_default" hidden>');
    expect(count(indexHtml, 'id="beanDefaultHint"')).toBe(1);
    expect(count(indexHtml, 'id="grinderDefaultHint"')).toBe(1);
    expect(read('style.css')).toContain('.settings-row-title--muted { color: var(--gray-400); }');
    expect(count(read('style.css'), '.settings-row-title--muted { color: var(--gray-400); }')).toBe(1);
  });

  it('the yield card offers to add a missing dose (#2273)', () => {
    const card = between('id="doseYieldCard"', 'id="ratioCard"');
    expect(card).toContain('id="addDoseBtn" data-shot-notes-open="dose"');
    expect(card).toContain('class="btn btn--quiet recipe-card-action"');
    expect(card).toContain(' hidden ');
    expect(card).toContain('data-i18n="shot_add_dose"');
  });

  it('shows nothing twice', () => {
    for (const id of ['verdictRingVal', 'verdictDeltaChip', 'doseYieldVal', 'beanVal', 'grinderVal', 'orderedByInfo', 'shotHeroPhoto', 'freshnessBadge', 'grindAdviceComparative']) {
      expect(count(indexHtml, `id="${id}"`), id).toBe(1);
    }
    expect(indexHtml).not.toContain('orderedByBadge');
    expect(indexHtml).not.toContain('shotHeaderThumb');
  });
});

describe('shot page wiring (#2152)', () => {
  it('routes the compare picker and share rows through the click delegation', () => {
    const src = read('boot/delegation.ts');
    expect(src).toContain("case 'pick-compare-shot':  pickCompareShot(numId()); break;");
    expect(src).toContain("case 'share-shot-card':    chooseShareFormat(el.dataset.format ?? 'square'); break;");
    expect(src).not.toContain('toggle-comp-grind');
  });

  it('wires the bar buttons and the rows that open the notes', () => {
    const src = read('boot/shot-detail.ts');
    expect(src).toContain('onShotCompareClick(compareBtn)');
    expect(src).not.toContain('openShotShare');
    expect(src).not.toContain("getElementById('shotMore')");
    expect(src).toContain("if (row) openShotNotes(row.dataset.shotNotesOpen || undefined);");
    expect(src).not.toContain('cardFmtMenu');
  });
});

describe('shot page classes only lay out (#2152)', () => {
  it('sets no colour, background, border, radius, padding or font on a shot page class', () => {
    const LAYOUT = /^(?:--[\w-]+|display|flex(?:-[a-z]+)?|grid(?:-[a-z]+)*|gap|row-gap|column-gap|align-[a-z]+|justify-[a-z]+|place-[a-z]+|order|margin(?:-[a-z]+)*|(?:min-|max-)?(?:width|height)|position|top|right|bottom|left|inset|z-index|overflow(?:-[xy])?|white-space|text-overflow|text-align|cursor|container-type|list-style|transform)$/;
    const found: string[] = [];
    postcss.parse(read('style.css')).walkRules(rule => {
      if (!/\.shot-(?:bar|layout|grid|verdict|figures|chart|side|similar|rating|taste|more)\b/.test(rule.selector)) return;
      rule.walkDecls(decl => {
        if (!LAYOUT.test(decl.prop)) found.push(`${rule.selector} { ${decl.prop} }`);
      });
    });
    expect(found).toEqual([]);
  });
});

describe('shot title on a phone (#2430)', () => {
  it('lets the shot title wrap so the shot number stays visible (#2430)', () => {
    let ruleFound = false;
    postcss.parse(read('style.css')).walkRules(rule => {
      if (rule.selector.trim() !== '.shot-bar .settings-bar-title') return;
      ruleFound = true;
      const decls: string[] = [];
      rule.walkDecls(decl => { decls.push(`${decl.prop}: ${decl.value}`); });
      expect(decls).toContain('white-space: normal');
    });
    expect(ruleFound).toBe(true);
  });
});

describe('machine shot number (#2315)', () => {
  it("names the machine's own number in the subtitle after a counter reset (#2315)", () => {
    // #2412: the subtitle line is built by shotSubtitleText in the detail page module.
    const page = read('views/shots/detail-page.ts');
    expect(page).toContain("typeof shot.machineShotId === 'number'");
    expect(page).toContain("t('shot_machine_number', shot.machineShotId)");
    expect(t('shot_machine_number', 5)).toBe('No. 5 on the machine');
  });
});

// #2278: the shot page header shows "Date unknown" for a shot whose machine
// clock was never set. The helper is separate from updateView so the badge can
// be tested without the chart-heavy render.
describe('date unknown badge on the shot page (#2278)', () => {
  const { syncShotDateBadge } = page;

  function installBadge(): { style: { display: string } } {
    const badge = { style: { display: 'none' } };
    g.document = { getElementById: (id: string) => (id === 'shotDateUnknownBadge' ? badge : null) };
    return badge;
  }

  it("shows the Date unknown badge only for a date-unknown shot", () => {
    const badge = installBadge();
    syncShotDateBadge(true);
    expect(badge.style.display).toBe('');
    syncShotDateBadge(false);
    expect(badge.style.display).toBe('none');
  });

  it('leaves a page without the badge untouched', () => {
    expect(() => syncShotDateBadge(true)).not.toThrow();
  });

  it('passes false in compare mode, so a comparison never shows the badge', () => {
    expect(read('views/shots/index.ts')).toContain('syncShotDateBadge(!shotB && shotA.dateUnknown === true);');
  });

  it('marks the badge with the shared key in the shot bar', () => {
    expect(indexHtml).toContain('id="shotDateUnknownBadge"');
    expect(indexHtml).toContain('data-i18n="shot_date_unknown"');
  });
});

describe('shot header date (#2289)', () => {
  const now = Date.UTC(2026, 11, 5, 12, 0, 0);
  const sec = (ms: number): number => ms / 1000;
  const norm = (s: string): string => s.replace(/\s/g, ' ');

  describe('shotSubtitleText', () => {
    it('shows date and time for every shot, today included, and never the machine host (#2412)', () => {
      S.currentLang = 'en';
      const recent = now - 30 * 60000;
      expect(shotSubtitleText({ timestamp: sec(recent), machineShotId: 12 }, 'Gaggia', 'en-US'))
        .toBe(`${formatDate(recent, 'en-US', 'short', true)} · Gaggia · ${t('shot_machine_number', 12)}`);
      const older = now - 2 * 86400000;
      expect(shotSubtitleText({ timestamp: sec(older) }, 'Gaggia', 'en-US')).toBe(`${formatDate(older, 'en-US', 'short', true)} · Gaggia`);
      expect(norm(shotSubtitleText({ timestamp: sec(recent) }, null, 'en-US'))).not.toMatch(/ago/);
      // index.ts passes the machine name only; the host is not in the header code.
      expect(read('views/shots/index.ts')).not.toMatch(/machine\.host/);
    });

    it('leaves the date out for a date-unknown shot (its badge says it)', () => {
      S.currentLang = 'en';
      expect(shotSubtitleText({ timestamp: 16, dateUnknown: true, machineShotId: 3 }, 'Gaggia', 'en-US')).toBe(`Gaggia · ${t('shot_machine_number', 3)}`);
      expect(shotSubtitleText({ timestamp: 16, dateUnknown: true }, null, 'en-US')).toBe('');
    });
  });

  describe('shotDateText', () => {
    it('names a date-unknown shot instead of a 1970 date in the compare picker', () => {
      S.currentLang = 'en';
      expect(shotDateText({ id: 1, timestamp: 16, dateUnknown: true }, 'en-US')).toBe('Date unknown');
      const dated = now - 86400000;
      expect(shotDateText({ id: 2, timestamp: sec(dated) }, 'en-US')).toBe(formatDate(dated, 'en-US', 'short', true));
      // The flag decides, not the value: the same 1970 timestamp without it is dated.
      expect(shotDateText({ id: 3, timestamp: 16, dateUnknown: false }, 'en-US')).toBe(formatDate(16000, 'en-US', 'short', true));
    });
  });
});

// #2276: a manual comparison shows both shots side by side, A (the open shot)
// and B (the picked one), with the change from B to A, instead of the
// single-shot rows.
describe('A/B comparison (#2276)', () => {
  const MINUS = '−';
  const sideOf = (over: Partial<CompareSide>): CompareSide => ({
    number: 1, score: null, rating: null, tasteTag: null, bean: '', grinder: null, durationS: null, metrics: null, ...over,
  });

  it('shows the temperature spread only while the shot held it within 5 °C', (): void => {
    expect(page.tempText(metrics({ avgTempC: 93, sdTempC: 0.4 }))).toBe('93.0 °C ±0.4');
    expect(page.tempText(metrics({ avgTempC: 93, sdTempC: 5 }))).toBe('93.0 °C');
    expect(page.tempText(null)).toBe('-');
  });

  it('builds a side from the shot row and its served metrics', (): void => {
    const m = metrics({ yieldG: 36 });
    const row = shot(12, { duration: 284, score: 81, annotation: { rating: 4, tasteTag: 'bitter', coffee: 'Guji', grinder: 'Niche', grindSetting: '14' } });
    expect(page.compareSide(row as ShotRow, m)).toEqual({
      number: 12, score: 81, rating: 4, tasteTag: 'bitter', bean: 'Guji', grinder: t('recipe_grinder_grind', 'Niche', '14'), durationS: 28.4, metrics: m,
    });
    const bare = page.compareSide(shot(13, { score: null, annotation: null }) as ShotRow, null);
    expect(bare).toEqual({ number: 13, score: null, rating: null, tasteTag: null, bean: '', grinder: null, durationS: null, metrics: null });
  });

  it('draws every row with its title, A, B and the change against B', (): void => {
    const markup = page.compareGroupsHtml(sideOf({ number: 12, score: 82, rating: 4 }), sideOf({ number: 15, score: 76 }));
    expect(count(markup, '<h2 class="section-title">')).toBe(1);
    expect(markup).toContain(`<h2 class="section-title">${t('shot_section_result')}</h2>`);
    expect(count(markup, '<div class="settings-row settings-row-static shot-ab-row">')).toBe(2);
    expect(markup).toContain('<span class="settings-row-value shot-ab-a"><span class="shot-ab-key">A</span> 82</span>');
    expect(markup).toContain('<span class="settings-row-value shot-ab-b"><span class="shot-ab-key">B</span> 76</span>');
    expect(markup).toContain('<span class="badge shot-delta badge--score-great" title="vs. Shot 15">+6</span>');
    expect(markup).toContain('<span class="settings-row-value shot-ab-b"><span class="shot-ab-key">B</span> -</span>');
    expect(count(markup, 'shot-delta')).toBe(1);
  });

  it('headlines which shot scored higher and by how much', (): void => {
    expect(page.compareVerdictText(sideOf({ number: 12, score: 82 }), sideOf({ number: 15, score: 76 }))).toBe('Shot 12 scored 6 points higher');
    expect(page.compareVerdictText(sideOf({ number: 12, score: 70 }), sideOf({ number: 15, score: 71 }))).toBe('Shot 15 scored 1 point higher');
    expect(page.compareVerdictText(sideOf({ score: 80 }), sideOf({ score: 80 }))).toBe('Both shots scored the same: 80');
    expect(page.compareVerdictText(sideOf({ score: 80 }), sideOf({ score: null }))).toBe('One of the two shots has no score');
  });

  it('colours only the score change, down as bad and none as ok', (): void => {
    const down = page.compareGroups(sideOf({ score: 60 }), sideOf({ score: 75 })).flatMap(g => g.rows);
    expect(down).toEqual([{ titleKey: 'sort_score', a: '60', b: '75', delta: `${MINUS}15`, deltaCls: 'badge--score-bad' }]);
    const same = page.compareGroups(sideOf({ score: 75 }), sideOf({ score: 75 })).flatMap(g => g.rows);
    expect(same[0]?.deltaCls).toBe('badge--score-ok');
    expect(page.scoreDeltaTone(3)).toBe('score-great');
    expect(page.scoreDeltaTone(-1)).toBe('score-bad');
    expect(page.scoreDeltaTone(0)).toBe('score-ok');
  });

  it('computes the change from the values as shown (#2457)', (): void => {
    const rows = Object.fromEntries(page.compareGroups(
      sideOf({ metrics: metrics({ avgPressureBar: 8.46 }) }),
      sideOf({ metrics: metrics({ avgPressureBar: 8.14 }) }),
    ).flatMap(g => g.rows).map(r => [r.titleKey, r]));
    expect(rows.process_pressure).toMatchObject({ a: '8.5 bar', b: '8.1 bar', delta: '+0.4 bar' });
  });

  it('leaves out what neither shot has, and the change when one shot lacks the value', (): void => {
    const groups = page.compareGroups(sideOf({ number: 3, score: 70, metrics: metrics({ yieldG: 36 }) }), sideOf({ number: 4 }));
    expect(groups.map(g => g.titleKey)).toEqual(['shot_section_recipe', 'shot_section_result']);
    expect(groups.flatMap(g => g.rows)).toEqual([
      { titleKey: 'compare_row_yield', a: '36.0 g', b: '-', delta: null, deltaCls: '' },
      { titleKey: 'sort_score', a: '70', b: '-', delta: null, deltaCls: '' },
    ]);
  });

  it('shows both shots with the change from B to A in Recipe, Process and Result', (): void => {
    const a = sideOf({
      number: 12, score: 82, rating: 4, tasteTag: 'balanced', bean: 'Guji', grinder: 'Niche · grind 14', durationS: 28.4,
      metrics: metrics({ doseG: 18, yieldG: 36, ratio: 2, eyPct: 20.4, avgPressureBar: 8.7, avgFlowMlS: 2.1, avgTempC: 93, sdTempC: 0.4, energyWh: 7.25, energyCostEur: 0.0021 }),
    });
    const b = sideOf({
      number: 15, score: 76, rating: 3, tasteTag: 'sour', bean: 'Guji', grinder: 'Niche · grind 16', durationS: 24.1,
      metrics: metrics({ doseG: 18, yieldG: 40, ratio: 40 / 18, eyPct: 19.6, avgPressureBar: 8.1, avgFlowMlS: 2.6, avgTempC: 92.5, sdTempC: 0.6, energyWh: 6.9 }),
    });
    const groups = page.compareGroups(a, b);
    expect(groups.map(g => g.titleKey)).toEqual(['shot_section_recipe', 'shot_section_process', 'shot_section_result']);
    const rows = Object.fromEntries(groups.flatMap(g => g.rows).map(r => [r.titleKey, r] as const));
    expect(rows.recipe_bean).toEqual({ titleKey: 'recipe_bean', a: 'Guji', b: 'Guji', delta: null, deltaCls: '' });
    expect(rows.recipe_grinder).toMatchObject({ a: 'Niche · grind 14', b: 'Niche · grind 16', delta: null });
    expect(rows.compare_row_dose).toMatchObject({ a: '18.0 g', b: '18.0 g', delta: '±0.0 g' });
    expect(rows.compare_row_yield).toMatchObject({ a: '36.0 g', b: '40.0 g', delta: `${MINUS}4.0 g` });
    expect(rows.recipe_ratio).toMatchObject({ a: '1:2.0', b: '1:2.2', delta: `${MINUS}0.2` });
    expect(rows.meta_duration).toMatchObject({ a: '00:28', b: '00:24', delta: '+4 s' });
    const rounded = Object.fromEntries(page.compareGroups(
      sideOf({ number: 12, durationS: 26.6 }), sideOf({ number: 15, durationS: 20.4 }),
    ).flatMap(g => g.rows).map(r => [r.titleKey, r] as const));
    expect(rounded.meta_duration).toMatchObject({ a: '00:27', b: '00:20', delta: '+7 s' });
    expect(rows.process_pressure).toMatchObject({ a: '8.7 bar', b: '8.1 bar', delta: '+0.6 bar' });
    expect(rows.process_flow).toMatchObject({ a: '2.1 ml/s', b: '2.6 ml/s', delta: `${MINUS}0.5 ml/s` });
    expect(rows.process_temp).toMatchObject({ a: '93.0 °C ±0.4', b: '92.5 °C ±0.6', delta: '+0.5 °C' });
    expect(rows.process_energy).toMatchObject({ a: page.energyText(a.metrics), b: '6.9 Wh' });
    expect(rows.sort_score).toEqual({ titleKey: 'sort_score', a: '82', b: '76', delta: '+6', deltaCls: 'badge--score-great' });
    expect(rows.sort_rating).toMatchObject({ a: '4/5', b: '3/5', delta: '+1', deltaCls: '' });
    expect(rows.compare_row_taste).toMatchObject({ a: t('profile_dialin_symptom_balanced'), b: t('profile_dialin_symptom_sour'), delta: null });
    expect(rows.compare_row_ey).toMatchObject({ a: '20.4 %', b: '19.6 %', delta: '+0.8 %' });
  });
});

describe('A/B comparison on the shot page (#2276)', () => {
  it('fills the A/B section and the verdict headline in a comparison', () => {
    const src = read('views/shots/index.ts');
    // A is the open shot, B the picked one; both sides come from slice 1.
    expect(src).toContain(
      'const ab = shotB ? { a: compareSide(shotA, mA), b: compareSide(shotB, getShotMetrics(shotB.id)) } : null;',
    );
    // The section is written on every render, empty without a comparison, and
    // only `hidden` decides whether the stylesheet shows it.
    expect(src).toContain('abEl.innerHTML = ab ? compareGroupsHtml(ab.a, ab.b) : html``;');
    expect(src).toContain('abEl.hidden = ab === null;');
    expect(src).toContain("_el('verdictHeadline').textContent = compareVerdictText(ab.a, ab.b);");
  });

  it('shares the temperature text and the score colour with the single-shot view', () => {
    const src = read('views/shots/index.ts');
    // One helper each; the inline ternaries are gone from the view module.
    expect(src).toContain('value: tempText(mA),');
    expect(src).not.toContain('sdTemp');
    expect(src).toContain('badge--${scoreDeltaTone(scoreDelta)}');
  });

  it('shows the freshness badge of a single shot only', () => {
    // The badge described shot A, so a comparison hides it.
    expect(read('views/shots/index.ts')).toContain(
      'if (!shotB && beanAge != null && beanAge >= 0 && beanAge <= 365) {',
    );
    // #2546: only an undated single shot with a bean and no stored age says why.
    expect(read('views/shots/index.ts')).toContain(
      'if (!shotB && beanAge == null && shotA.dateUnknown === true && (ann.beanId != null || ann.coffee)) {',
    );
  });
});

// #2474: a failed shot detail keeps the list summary, says so in the verdict
// with a Reload button, and hides the chart and the Process rows.
describe('failed shot detail (#2474)', () => {
  interface ErrEl { textContent: string; hidden: boolean; style: { display: string } }
  function errorDoc(): Record<string, ErrEl> {
    const ids = ['verdictHeadline', 'verdictSubText', 'verdictDeltaChip', 'shotVerdictSub', 'shotDetailRetry', 'shotChart', 'shotProcess'];
    const nodes: Record<string, ErrEl> = Object.fromEntries(ids.map(id => [id, { textContent: '', hidden: true, style: { display: '' } }]));
    g.document = { getElementById: (id: string) => nodes[id] ?? null };
    return nodes;
  }

  it('says the shot data failed to load, why and the status, with Reload instead of the chart', () => {
    const n = errorDoc();
    page.syncShotDetailError({ status: 429 });
    expect(n.verdictHeadline!.textContent).toBe(t('shot_load_error_title'));
    expect(n.verdictHeadline!.textContent).not.toBe(t('verdict_no_data'));
    expect(n.verdictSubText!.textContent).toBe(`${t('load_error_rate_limited')} (HTTP 429)`);
    expect(n.shotVerdictSub!.hidden).toBe(false);
    expect(n.verdictDeltaChip!.style.display).toBe('none');
    expect(n.shotDetailRetry!.hidden).toBe(false);
    expect(n.shotChart!.style.display).toBe('none');
    expect(n.shotProcess!.style.display).toBe('none');
  });

  it('names a request without an answer as a connection problem and shows no status', () => {
    const n = errorDoc();
    page.syncShotDetailError({ status: null });
    expect(n.verdictSubText!.textContent).toBe(t('conn_error'));
  });

  it('ends the error state once the detail loaded', () => {
    const n = errorDoc();
    page.syncShotDetailError({ status: 500 });
    page.syncShotDetailError(null);
    expect(n.shotDetailRetry!.hidden).toBe(true);
    expect(n.shotChart!.style.display).toBe('');
    expect(n.shotProcess!.style.display).toBe('');
  });

  it('offers Reload for a failed verdict and keeps chart and process (#2615)', () => {
    const n = errorDoc();
    page.syncShotDetailError(null, true);
    expect(n.shotDetailRetry!.hidden).toBe(false);
    expect(n.shotChart!.style.display).toBe('');
    expect(read('views/shots/index.ts')).toContain("t(verdictFailed ? 'verdict_load_failed' : 'verdict_no_data')");
  });

  it('wires the failed state into the page and Reload into the click delegation', () => {
    const view = read('views/shots/index.ts');
    expect(view).toContain('const detailError = !shotB ? getCurveError(shotA.id) : null;');
    expect(view).toContain('const shotAdvice = detailError ? null : await advicePromise;');
    expect(view).toContain('syncShotDetailError(detailError, verdictFailed);');
    expect(read('boot/delegation.ts')).toContain("case 'retry-shot-detail':  void updateView(); break;");
    expect(indexHtml).toContain('<div class="shot-chart" id="shotChart">');
    expect(indexHtml).toContain('id="shotDetailRetry" data-action="retry-shot-detail" data-i18n="btn_reload" hidden>');
    expect(count(indexHtml, 'id="shotDetailRetry"')).toBe(1);
  });
});
