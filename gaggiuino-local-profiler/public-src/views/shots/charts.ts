import { attachDialogKeyboard } from '../../components/dialog-a11y.js';
import type { DialogKeyboardHandle } from '../../components/dialog-a11y.js';
import Chart from 'chart.js/auto';
import type { ChartDataset } from 'chart.js';
import { S }                                              from '../../state/index.js';
import type { ShotMeta }                                  from '../../state/index.js';
import * as chartRegistry                                 from '../../state/charts.js';
import { t }                                              from '../../i18n.js';
import { corsairPlugin, clearChartOnTouchEnd } from '../../constants.js';
import { formatTimeLabel, chartColors, mapShotDatapoints, formatDecimal } from '../../utils.js';
import type { ShotDatapoints, ShotSeries } from '../../utils.js';
import { getRawCurve, getCachedShotData }                 from '../../shot-curves.js';

// state/index.ts types shot rows as metadata-only `ShotMeta`; charts read the
// shot's own curve blob as the synthetic/demo fallback.
interface ChartShot extends ShotMeta {
  nativeId?: number | null;
  datapoints?: ShotDatapoints;
}

interface PQPoint { x: number; y: number }

// #957: curves are lazy. updateView() (index.ts) ensureCurves() for the
// selected + comparand shots before switching to the P·Q / fullscreen chart,
// so these synchronous cache reads hit; a synthetic/demo shot still carries
// its own datapoints, used as the fallback.
function _rawCurve(shot: ChartShot): ShotDatapoints {
  return getRawCurve(shot.id) || shot.datapoints || {};
}
function _xyCurve(shot: ChartShot): ShotSeries {
  return getCachedShotData(shot.id) || mapShotDatapoints(shot.datapoints);
}

// ── Chart tab switching ───────────────────────────────────────────────

export function switchChartTab(tab: string): void {
  S.currentChartTab = tab;
  (document.getElementById('tabZeit') as HTMLElement).setAttribute('aria-pressed', String(tab === 'zeit'));
  (document.getElementById('tabPQ') as HTMLElement).setAttribute('aria-pressed', String(tab === 'pq'));
  (document.getElementById('zeitContainer') as HTMLElement).style.display = tab === 'zeit' ? '' : 'none';
  (document.getElementById('pqContainer') as HTMLElement).style.display   = tab === 'pq'   ? '' : 'none';
  if (tab === 'pq') updatePQChart();
}

// ── P·Q Chart ─────────────────────────────────────────────────────────

function getPQData(shot: ChartShot): PQPoint[] {
  const d = _rawCurve(shot);
  const tm = d.timeInShot || [];
  const p  = d.pressure   || [];
  const f  = d.pumpFlow   || [];
  const n  = Math.min(tm.length, p.length, f.length);
  const result: PQPoint[] = [];
  for (let i = 0; i < n; i++) {
    const pv = p[i];
    const fv = f[i];
    if (pv != null && fv != null && pv >= 30 && fv > 0)
      result.push({ x: fv / 10, y: pv / 10 });
  }
  return result;
}

// The P/Q curves of the shown shot and, when comparing, the second one; the
// small and the fullscreen chart draw the same.
function _pqDatasets(shotA: ChartShot): { datasets: ChartDataset<'scatter'>[]; xMax: number } {
  const shotB: ChartShot | null | undefined = S.compareShotId ? S.shots.find(s => s.id === S.compareShotId) : null;
  const dataA = getPQData(shotA);
  const dataB = shotB ? getPQData(shotB) : [];

  const allFlow = [...dataA, ...dataB].map(d => d.x);
  const xMax = allFlow.length ? Math.max(3, Math.ceil(Math.max(...allFlow) * 1.1 * 2) / 2) : 5;

  const datasets: ChartDataset<'scatter'>[] = [
    { label: `Shot ${shotA.nativeId ?? shotA.id}`, data: dataA,
      showLine: true, tension: 0.2, fill: false,
      borderColor: '#3498db', backgroundColor: '#3498db',
      borderWidth: 2, pointRadius: 1.5, pointHoverRadius: 4 }
  ];
  if (shotB && dataB.length) datasets.push(
    { label: `Shot ${shotB.nativeId ?? shotB.id}`, data: dataB,
      showLine: true, tension: 0.2, fill: false,
      borderColor: 'rgba(52,152,219,.55)', backgroundColor: 'rgba(52,152,219,.55)',
      borderDash: [4,3], borderWidth: 2, pointRadius: 1, pointHoverRadius: 3 }
  );
  return { datasets, xMax };
}

export function updatePQChart(): void {
  // #814: resolved per render, never at module load — the value has to be
  // whatever the ACTIVE theme resolves to right now.
  const C = chartColors();
  const shotA = S.shots.find(s => s.id === S.primaryShotId);
  if (!shotA) return;

  const canvas = document.getElementById('pqChart') as HTMLCanvasElement;
  chartRegistry.dispose('pqChart');

  const { datasets, xMax } = _pqDatasets(shotA);

  const pqChart = new Chart(canvas, {
    type: 'scatter',
    data: { datasets },
    options: {
      ...chartRegistry.chartBaseOptions(),
      plugins: {
        legend: { labels: chartRegistry.chartLegendLabels(C.text) },
        tooltip: { callbacks: { label: c => `${formatDecimal(c.parsed.y as number, 1)} bar @ ${formatDecimal(c.parsed.x as number, 1)} ml/s` } }
      },
      scales: {
        x: { type: 'linear', min: 0, max: xMax,
             title: { display: true, text: t('chart_flow_unit'), color: '#71717a', font: { family: 'Figtree' } },
             ticks: { color: C.tick }, grid: { color: C.grid } },
        y: { type: 'linear', min: 0, max: 12,
             title: { display: true, text: t('chart_pressure_unit'), color: '#71717a', font: { family: 'Figtree' } },
             ticks: { color: C.tick }, grid: { color: C.grid } }
      }
    }
  });
  chartRegistry.set('pqChart', pqChart);
}

// ── Fullscreen chart ──────────────────────────────────────────────────

let _fsKeyboard: DialogKeyboardHandle | null = null;

export function openChartFullscreen(): void {
  (document.getElementById('chartFullscreen') as HTMLElement).classList.add('open');
  document.body.style.overflow = 'hidden';
  S.currentFsTab = S.currentChartTab;
  (document.getElementById('fsTabZeit') as HTMLElement).setAttribute('aria-pressed', String(S.currentFsTab === 'zeit'));
  (document.getElementById('fsTabPQ') as HTMLElement).setAttribute('aria-pressed', String(S.currentFsTab === 'pq'));
  (screen.orientation as unknown as { lock?: (o: string) => Promise<void> } | undefined)?.lock?.('landscape').catch(() => {});
  _fsKeyboard?.release();
  _fsKeyboard = attachDialogKeyboard(document.getElementById('chartFullscreen'), closeChartFullscreen, {
    initialFocus: document.getElementById('closeFullscreenBtn'),
  });
  renderFsChart();
}

export function closeChartFullscreen(): void {
  _fsKeyboard?.release();
  _fsKeyboard = null;
  (document.getElementById('chartFullscreen') as HTMLElement).classList.remove('open');
  document.body.style.overflow = '';
  chartRegistry.dispose('fsChart');
  (screen.orientation as unknown as { unlock?: () => void } | undefined)?.unlock?.();
}

export function switchFsTab(tab: string): void {
  S.currentFsTab = tab;
  (document.getElementById('fsTabZeit') as HTMLElement).setAttribute('aria-pressed', String(tab === 'zeit'));
  (document.getElementById('fsTabPQ') as HTMLElement).setAttribute('aria-pressed', String(tab === 'pq'));
  renderFsChart();
}

function renderFsChart(): void {
  // #814: resolved per render, never at module load — the value has to be
  // whatever the ACTIVE theme resolves to right now.
  const C = chartColors();
  const shotA = S.shots.find(s => s.id === S.primaryShotId);
  if (!shotA) return;
  chartRegistry.dispose('fsChart');

  const canvas = document.getElementById('espressoShotChartFs') as HTMLCanvasElement;

  if (S.currentFsTab === 'pq') {
    const { datasets, xMax } = _pqDatasets(shotA);
    const fsChart = new Chart(canvas, {
      type: 'scatter',
      data: { datasets },
      options: {
        ...chartRegistry.chartBaseOptions(),
        plugins: {
          legend: { labels: chartRegistry.chartLegendLabels(C.text) },
          tooltip: { callbacks: { label: c => `${formatDecimal(c.parsed.y as number, 1)} bar @ ${formatDecimal(c.parsed.x as number, 1)} ml/s` } }
        },
        scales: {
          x: { type: 'linear', min: 0, max: xMax,
               title: { display: true, text: t('chart_flow_unit'), color: '#71717a', font: { family: 'Figtree' } },
               ticks: { color: C.tick }, grid: { color: C.grid } },
          y: { type: 'linear', min: 0, max: 12,
               title: { display: true, text: t('chart_pressure_unit'), color: '#71717a', font: { family: 'Figtree' } },
               ticks: { color: C.tick }, grid: { color: C.grid } }
        }
      }
    });
    chartRegistry.set('fsChart', fsChart);
    clearChartOnTouchEnd(fsChart);
    return;
  }

  const shotChart = chartRegistry.get('chart') as Chart<'line'> | null;
  if (!shotChart) return;
  const dA     = _xyCurve(shotA);
  const maxTempA = Math.max(...(_rawCurve(shotA).temperature || []).map(v => v / 10), 0);
  const tms    = Math.ceil(maxTempA + 5) || 100;
  const maxTime = dA.rawTimes.at(-1) ?? 60;
  const datasets = shotChart.data.datasets.map(ds => ({ ...ds, data: [...ds.data] }));

  const fsChart = new Chart(canvas, {
    type: 'line',
    plugins: [corsairPlugin],
    data: { datasets },
    options: {
      ...chartRegistry.chartBaseOptions(),
      interaction: { mode: 'index', intersect: false },
      plugins: {
        legend: { display: true, position: 'bottom',
          labels: { color: C.text, font: { family: 'Figtree', size: 11 }, boxWidth: 12, padding: 8 } },
        tooltip: { callbacks: { title: c => t('chart_time', formatTimeLabel(c[0]?.parsed.x ?? 0)) } }
      },
      scales: {
        x:  { type:'linear', min:0, max:maxTime, clip:false,
              ticks:{ color:C.tick, font:{family:'Figtree'}, ...chartRegistry.chartTimeTicks() },
              grid:{ color:C.grid } },
        y:  { type:'linear', position:'left',  min:0, max:12, ticks:{color:C.tick}, grid:{color:C.grid} },
        y1: { type:'linear', position:'right', min:0, max:tms, ticks:{color:C.tick}, grid:{drawOnChartArea:false} }
      }
    }
  });
  chartRegistry.set('fsChart', fsChart);
  clearChartOnTouchEnd(fsChart);
}
