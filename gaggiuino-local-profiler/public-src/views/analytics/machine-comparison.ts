import { tHtml } from '../../i18n.js';
import { esc, html, joinHtml, scoreClass } from '../../utils.js';
import { _analyticsReport, _machines } from './shared.js';

// ── Machine comparison ──────────────────────────────────────────────────────
// The Go report computes one row per machine over the whole history (#2320),
// ignoring the machine filter and the period. Only rendered once >=2 machines
// are registered.
export function buildMachineComparison() {
  const card = document.getElementById('machineComparisonCard');
  if (!card) return;
  const machines = _machines() || [];
  if (machines.length < 2) { card.style.display = 'none'; return; }
  card.style.display = '';

  const el = document.getElementById('machineComparison');
  if (!el) return;

  const byId = new Map((_analyticsReport()?.machines ?? []).map(r => [r.machineId, r] as const));
  const rows = machines.map(m => {
    const row = byId.get(m.id);
    return {
      name: m.name,
      count: row?.shots ?? 0,
      avgScore: row?.avgScore ?? null,
      avgDuration: row?.avgDuration ?? null,
      avgStability: row?.avgStability ?? null,
    };
  });
  if (!rows.some(r => r.count > 0)) {
    el.innerHTML = html`<p class="empty-note">${tHtml('analytics_no_machine_data')}</p>`;
    return;
  }

  const rowsHtml = joinHtml(rows.map(r => html`<tr>
    <td>${esc(r.name)}</td>
    <td class="num">${esc(r.count)}</td>
    <td class="num">${r.avgScore !== null ? html`<span class="${esc(scoreClass(r.avgScore))}">${esc(r.avgScore)}</span>` : esc('–')}</td>
    <td class="num">${esc(r.avgDuration !== null ? r.avgDuration + 's' : '–')}</td>
    <td class="num">${esc(r.avgStability !== null ? '±' + r.avgStability + '°' : '–')}</td>
  </tr>`));

  el.innerHTML = html`<div class="analytics-table-wrap"><table class="analytics-table">
    <thead><tr>
      <th>${tHtml('maint_log_machine')}</th><th>${tHtml('bean_stat_shots')}</th><th>${tHtml('bean_stat_avg')}</th>
      <th>${tHtml('bean_stat_duration')}</th><th>${tHtml('analytics_machine_stability')}</th>
    </tr></thead>
    <tbody>${rowsHtml}</tbody>
  </table></div>`;
}
