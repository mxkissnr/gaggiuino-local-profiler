// #2532: the holiday decoration layer. From 1 December to 6 January (device
// date, both days included) the app shows light snow over the whole screen, a
// small tree and a snowman with a coffee cup in the bottom left corner, and
// once per app start a sleigh with coffee sacks that crosses the top. CSS does
// the rest: it pauses the moving parts while a shot runs (the live view puts
// `live-brewing` on #btnLive) and hides snow and sleigh under reduced motion.
import { safeLocalStorage } from '../storage.js';
import { html } from '../utils.js';
import type { Html } from '../utils.js';

// Per device on purpose, never through the shared ui-prefs. Only 'off' is off;
// anything else, or nothing stored, is on.
export const HOLIDAY_DECORATION_KEY = 'glp_holiday_decoration';

const FIGURES_SVG: Html = html`<svg viewBox="0 0 92 48" stroke-linecap="round" stroke-linejoin="round">
<path d="M0 48c8-5 20-6 32-5s18-2 30-1 22 2 30 6z" fill="var(--paper)" stroke="var(--gray-600)" stroke-width=".8"/>
<path d="M20 38h5v6h-5z" fill="var(--amber-deep)"/>
<path d="M22.5 4 31 16h-4l7 10h-5l8 12.5c-9 2-20 2-29 0L16 26h-5l7-10h-4z" fill="var(--ok)" stroke="var(--gray-950)" stroke-width=".8"/>
<path d="M17 16.5c4 1.8 8 1.5 11-1M13.5 27c6 2.4 13 2 18-1.5" fill="none" stroke="var(--paper)" stroke-width="1.6"/>
<path d="m22.5.8 1.2 2.5 2.7.3-2 1.9.6 2.7-2.5-1.4-2.5 1.4.6-2.7-2-1.9 2.7-.3z" fill="var(--amber)"/>
<circle cx="19" cy="22" r="1.5" fill="var(--err)"/><circle cx="26" cy="31.5" r="1.5" fill="var(--amber)"/><circle cx="16.5" cy="34" r="1.5" fill="var(--err)"/>
<path d="M48.5 28 43 22.5M44.8 24.3l-2.6.2" fill="none" stroke="var(--amber-deep)" stroke-width="1.4"/>
<circle cx="57" cy="34.5" r="9.5" fill="var(--paper)" stroke="var(--gray-600)" stroke-width=".8"/>
<circle cx="57" cy="20" r="6.8" fill="var(--paper)" stroke="var(--gray-600)" stroke-width=".8"/>
<path d="M51 14.5c4-1.6 8.5-1.6 12.5 0M53 14l.8-7.5c2.2-.8 5-.8 7.2 0l.8 7.5" fill="var(--scrim)" stroke="var(--gray-600)" stroke-width="1.2"/>
<path d="M51.2 25c3.8 2.4 8 2.4 11.6 0M61 26.5l1.8 6" fill="none" stroke="var(--err)" stroke-width="2.6"/>
<path d="m57.5 20.3 6 1.6-6 .9z" fill="var(--amber-deep)"/>
<path d="M54.6 18.2v.1M59.6 18.2v.1M57 32.5v.1M57 37v.1" stroke="var(--scrim)" stroke-width="1.7"/>
<path d="m65.5 31.5 6-1" fill="none" stroke="var(--amber-deep)" stroke-width="1.4"/>
<path d="M71 25h10v4.5a4.5 4.5 0 0 1-4.5 4.5h-1a4.5 4.5 0 0 1-4.5-4.5z" fill="var(--accent)"/><path d="M81 26.5c3.8-.6 3.8 4.6 0 4" fill="none" stroke="var(--accent)" stroke-width="1.4"/>
<path d="M74 22c-1-1.5 1-2.2 0-4M78 22c-1-1.5 1-2.2 0-4" fill="none" stroke="var(--gray-400)" stroke-width="1.2"/>
</svg>`;

const SLEIGH_SVG: Html = html`<svg viewBox="0 0 134 52" stroke-linecap="round" stroke-linejoin="round">
<path d="M52 30c14 4 26 3 40 0" fill="none" stroke="var(--gray-500)" stroke-width="1.2"/>
<path d="M11 24c-1-6 1-11 5-13 4 1 7 5 6 11zM24 24c-2-8 1-14 6-16 6 2 8 8 6 16z" fill="var(--holiday-sack)" stroke="var(--holiday-sack-line)"/>
<path d="M13.5 11.5h5M27 8.5h6" stroke="var(--holiday-sack-line)" stroke-width="1.8"/>
<path d="M28.5 18.5c0-2 1.2-3.4 2.3-3.4s2 1.4 2 3.2-1 3-2.1 3-2.2-1-2.2-2.8zM31.2 15.6c-1.2 1.8.8 3-.4 5" fill="none" stroke="var(--holiday-sack-line)"/>
<path d="M3 18c0-3 4-3 4 0 0 4 3 5 8 5h26c5 0 8-3 9-8 .6-3 5-2.4 4.5.8C53 27 50 38 40 38H16C7 38 3 30 3 18z" fill="var(--err)" stroke="var(--gray-950)" stroke-width=".8"/>
<path d="M9 27c10 2.5 28 2.5 38 0" fill="none" stroke="var(--amber)" stroke-width="1.6"/>
<path d="M15 38v6M38 38v6M5 44h42c5 0 8-2 9-6" fill="none" stroke="var(--gray-400)" stroke-width="2"/>
<path d="m97 34-5 9 1 6M103 35l3 7-2 7M117 34l5 6 5-1M113 35l5 9-1 5M92 27l-3-3" fill="none" stroke="var(--holiday-deer)" stroke-width="2.6"/>
<path d="M92 29c0-4 4-6 9-6h11c3-1 5-4 6-8l7 1c-1 8-2 20-12 20H99c-4 0-7-3-7-7zM117 16c0-4 3-6 6.5-6 3 0 4 1.5 6.5 3s3 4.5.5 5c-4 .8-7 1.5-10 1z" fill="var(--holiday-deer)"/>
<path d="M120.5 10c-3-2-4.5-5-4-8M118 6.5l-3.5-.8M124 9.5c0-3 1-5.5 3.5-7M125 6l3.5.4" fill="none" stroke="var(--holiday-sack)" stroke-width="1.4"/>
<path d="m116.5 22 7 1.5" stroke="var(--err)" stroke-width="2.2"/>
<circle cx="131.3" cy="14.3" r="1.9" fill="var(--err)"/><path d="M125 13v.1" stroke="var(--scrim)" stroke-width="1.7"/>
</svg>`;

let sleighRendered = false;

export function isHolidaySeason(now: Date): boolean {
  const month = now.getMonth();
  const day = now.getDate();
  return month === 11 || (month === 0 && day <= 6);
}

export function renderHolidayDecoration(now: Date = new Date()): void {
  document.getElementById('holidayLayer')?.remove();
  if (safeLocalStorage.getItem(HOLIDAY_DECORATION_KEY) === 'off' || !isHolidaySeason(now)) return;

  const layer = document.createElement('div');
  layer.id = 'holidayLayer';
  layer.className = 'holiday-layer';
  layer.setAttribute('aria-hidden', 'true');
  const showSleigh = !sleighRendered;
  sleighRendered = true;
  const sleighHtml: Html = showSleigh ? html`<div class="holiday-sleigh">${SLEIGH_SVG}</div>` : html``;
  layer.innerHTML = html`<div class="holiday-snow"><i></i><i></i><i></i></div>${sleighHtml}<div class="holiday-figures">${FIGURES_SVG}</div>`;
  document.body.appendChild(layer);
  const sleigh = layer.querySelector('.holiday-sleigh');
  sleigh?.addEventListener('animationend', () => sleigh.remove());
}

export function wireHolidayDecoration(): void {
  const toggle = document.getElementById('holidayDecorationToggle') as HTMLInputElement | null;
  if (toggle) {
    toggle.checked = safeLocalStorage.getItem(HOLIDAY_DECORATION_KEY) !== 'off';
    toggle.addEventListener('change', () => {
      safeLocalStorage.setItem(HOLIDAY_DECORATION_KEY, toggle.checked ? 'on' : 'off');
      renderHolidayDecoration();
    });
  }
  renderHolidayDecoration();
}
