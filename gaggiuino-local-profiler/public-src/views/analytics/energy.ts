import Chart from 'chart.js/auto';
import type { ChartConfiguration, TooltipItem } from 'chart.js';
import { S } from '../../state/index.js';
import * as chartRegistry from '../../state/charts.js';
import { t } from '../../i18n.js';
import { localeFor } from '../../constants.js';
import { formatDate, themeColor } from '../../utils.js';
import { _analyticsReport, _chartCanvas, _counterText, _dateFromKey, _mutedTickColor } from './shared.js';

// "1.24 kWh · €0.36", "4.2 Wh" below 10 Wh, or the energy alone without a price.
export function energySumText(wh: number, costEur: number | null): string {
  const locale = localeFor(S.currentLang);
  const energy = wh > 0 && wh < 10
    ? `${wh.toLocaleString(locale, { minimumFractionDigits: 1, maximumFractionDigits: 1 })} Wh`
    : `${(wh / 1000).toLocaleString(locale, { minimumFractionDigits: 2, maximumFractionDigits: 2 })} kWh`;
  if (costEur === null) return energy;
  const cost = costEur > 0 && costEur < 0.01
    ? new Intl.NumberFormat(locale, { style: 'currency', currency: 'EUR', maximumSignificantDigits: 2 }).format(costEur)
    : costEur.toLocaleString(locale, { style: 'currency', currency: 'EUR' });
  return `${energy} · ${cost}`;
}

// ── Energy (#2511) ──────────────────────────────────────────────────────────
// The machines' own meters per day or week. Hidden until one reported energy.
export function buildEnergy(): void {
  const card = document.getElementById('analyticsEnergyCard');
  if (!card) return;
  const energy = _analyticsReport()?.energy;
  card.style.display = energy ? '' : 'none';
  chartRegistry.dispose('energyChart');
  if (!energy) return;

  const weekly = energy.bucket === 'week';
  const sumEl = document.getElementById('analyticsEnergySum');
  if (sumEl) sumEl.textContent = energySumText(energy.wh, energy.costEur);
  const counterEl = document.getElementById('analyticsEnergyCount');
  if (counterEl) counterEl.textContent = _counterText(t(weekly ? 'analytics_energy_week' : 'analytics_energy_day'));

  const ctx = _chartCanvas('energyChart');
  if (!ctx) return;
  const locale = localeFor(S.currentLang);
  const bars = energy.bars;
  chartRegistry.set('energyChart', new Chart(ctx, {
    type: 'bar',
    data: {
      labels: bars.map(b => _dateFromKey(b.start).toLocaleDateString(locale, { day: 'numeric', month: 'numeric' })),
      datasets: [{ data: bars.map(b => b.wh / 1000), backgroundColor: themeColor('--accent', '#e8663c'), borderRadius: 3, borderSkipped: false, maxBarThickness: 40 }],
    },
    options: { responsive: true, maintainAspectRatio: false,
      plugins: { legend: { display: false },
        tooltip: { callbacks: {
          title: (items: TooltipItem<'bar'>[]) => {
            const bar = bars[items[0]?.dataIndex ?? -1];
            return bar ? formatDate(_dateFromKey(bar.start), locale, 'long') : '';
          },
          label: (c: TooltipItem<'bar'>) => {
            const bar = bars[c.dataIndex];
            return bar ? energySumText(bar.wh, bar.costEur) : '';
          },
        } },
      },
      scales: {
        x: { ticks: { color: _mutedTickColor(), font: { size: 10 }, maxRotation: 0 }, grid: { display: false } },
        y: { beginAtZero: true, title: { display: true, text: 'kWh', color: _mutedTickColor(), font: { size: 10 } }, ticks: { color: _mutedTickColor(), font: { size: 10 }, maxTicksLimit: 5 }, grid: { color: themeColor('--gray-700', '#2b2f33') } },
      },
    },
  } satisfies ChartConfiguration<'bar'>));
}
