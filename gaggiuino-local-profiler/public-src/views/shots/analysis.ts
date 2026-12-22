// A shot's saved analysis: text an AI assistant stored over MCP, shown apart
// from the user's own notes as a row of the Notes card that opens the full
// text. Read and delete only; the server writes source and date. The text is
// untrusted: it is escaped and shown as plain text.
import { S } from '../../state/index.js';
import { t, tHtml } from '../../i18n.js';
import { esc, formatDate, html } from '../../utils.js';
import { localeFor } from '../../constants.js';
import { ICON_TRASH } from '../../icons.js';
import { annotateShot, getShot } from '../../api/shots.js';
import type { AnnotateResult, ShotAnnotation } from '../../api/types.js';
import { confirmDialog } from '../../components/confirm-dialog.js';
import { closeDetailSheet, openDetailSheet } from '../../components/detail-sheet.js';
import { markDirty } from '../../live-sync.js';
import { annotationSaveErrorText } from './annotation.js';
import { _shots } from './shared.js';
import { showToast } from '../../components/toast.js';

type StoredAnalysis = NonNullable<ShotAnnotation['analysis']>;

/** The annotation's analysis, or null for none or one without a text (a hand-edited backup). */
export function analysisOf(ann: { analysis?: unknown } | null | undefined): StoredAnalysis | null {
  const a = ann?.analysis as Partial<StoredAnalysis> | null | undefined;
  return typeof a?.text === 'string' && a.text !== '' ? { ...a, text: a.text, source: String(a.source ?? '') } : null;
}

/** "Claude Opus 5.5 · 13 Dec 2026": who wrote it and when, as far as known. */
export function analysisMetaText(a: StoredAnalysis): string {
  const ms = Date.parse(a.savedAt ?? '');
  return [a.source, Number.isNaN(ms) ? '' : formatDate(ms, localeFor(S.currentLang), 'short', true)].filter(Boolean).join(' · ');
}

// The shot and analysis the open sheet shows, null while it is closed. The
// delete acts on exactly this one.
let _shown: { id: number; analysis: StoredAnalysis } | null = null;

const _same = (a: StoredAnalysis | null, b: StoredAnalysis | null): boolean =>
  a?.text === b?.text && a?.source === b?.source && a?.savedAt === b?.savedAt;

// Brings the open sheet in line with the open shot's analysis: a new one
// replaces the text in place (a confirmation on top keeps its focus), a
// deleted one closes the sheet.
function _syncSheet(a: StoredAnalysis | null): void {
  if (!_shown || _shown.id !== S.primaryShotId || _same(_shown.analysis, a)) return;
  if (!a) { closeDetailSheet(); return; }
  _shown.analysis = a;
  const text = document.querySelector('#detailSheet .shot-analysis-text');
  const meta = document.querySelector('#detailSheet .detail-sheet-sub');
  if (text) text.textContent = a.text;
  if (meta) meta.textContent = analysisMetaText(a);
}

/** Shows the Notes card's analysis row for the open shot's annotation, or hides it; an open sheet follows. */
export function syncAnalysisRow(ann: { analysis?: unknown } | null | undefined): void {
  const a = analysisOf(ann);
  _syncSheet(a);
  const row = document.getElementById('shotAnalysisOpen');
  const meta = document.getElementById('shotAnalysisMeta');
  const preview = document.getElementById('shotAnalysisPreview');
  if (!row || !meta || !preview) return;
  row.hidden = !a;
  meta.textContent = a ? analysisMetaText(a) : '';
  preview.textContent = a ? (a.text.split('\n')[0] ?? '').trim() : '';
}

/** Opens the open shot's analysis in the detail sheet. */
export function openShotAnalysis(): void {
  const id = S.primaryShotId;
  const a = analysisOf(_shots().find(s => s.id === id)?.annotation);
  if (id == null || !a) return;
  const shown = { id, analysis: a };
  openDetailSheet({
    title: t('shot_analysis_title'),
    sub: analysisMetaText(a),
    body: html`<p class="shot-analysis-text">${esc(a.text)}</p>`,
    actions: html`<button type="button" class="lib-sheet-iconbtn" data-action="delete-shot-analysis" aria-label="${tHtml('shot_analysis_delete')}" title="${tHtml('shot_analysis_delete')}">${ICON_TRASH}</button>`,
    dialog: true,
    onClose: () => { if (_shown === shown) _shown = null; },
  });
  _shown = shown;
}

/**
 * Deletes the analysis the sheet shows, after a confirmation; everything else
 * in the annotation stays. The stored one is read first: an analysis saved
 * since the sheet was opened was never seen, so it is shown instead of deleted.
 */
export async function deleteShotAnalysis(): Promise<void> {
  const shown = _shown;
  if (!shown) return;
  const { id, analysis } = shown;
  if (!await confirmDialog(t('shot_analysis_delete_confirm'), { confirmLabel: t('lib_btn_delete'), destructive: true })) return;
  const store = (ann: ShotAnnotation): void => {
    const entry = _shots().find(s => s.id === id);
    if (entry) entry.annotation = ann;
    if (S.primaryShotId === id) syncAnalysisRow(ann);
  };
  try {
    const current = await getShot(id);
    if (!current) { showToast(annotationSaveErrorText(false)); return; }
    const stored = analysisOf(current.annotation);
    if (stored && !_same(stored, analysis)) {
      store(current.annotation ?? {});
      showToast(t('shot_analysis_changed'));
      return;
    }
    const r = await annotateShot(id, { analysis: null });
    if (!r.ok) { showToast(annotationSaveErrorText(false)); return; }
    store((await r.json() as AnnotateResult).annotation);
  } catch { showToast(annotationSaveErrorText(true)); return; }
  // A panel save running next to the delete can answer later with the old
  // analysis. This page's own writes are not echoed back, so read the shot
  // again; the live-sync handler waits until no save is running.
  markDirty('shot', [String(id)]);
  // Only this sheet: the user may have opened another one meanwhile.
  if (_shown === shown) closeDetailSheet();
}
