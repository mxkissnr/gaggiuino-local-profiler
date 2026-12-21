// #2532: the holiday decoration layer. From 1 December to 6 January (device
// date, both days included) the app shows light snow over the whole screen, a
// small tree and a snowman with a coffee cup in the bottom left corner, and
// once per app start a sleigh with coffee sacks that crosses the top, and a
// train that runs between two tunnels in the strip at the bottom. CSS does the
// rest: it pauses the moving parts while a shot runs (the live view puts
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

const TRAIN_SVG: Html = html`<svg viewBox="0 0 300 36" stroke-linecap="round" stroke-linejoin="round">
<path d="M45 28h9M221 28h6" fill="none" stroke="var(--gray-500)" stroke-width="1.6"/>
<path d="M8 17c-1-6 1-10 5-12 4 1 7 5 6 12zM21 17c-1-7 1-12 6-14 5 2 7 7 6 14z" fill="var(--holiday-sack)" stroke="var(--holiday-sack-line)"/>
<path d="M10.5 6h5M24.5 4h5" stroke="var(--holiday-sack-line)" stroke-width="1.6"/>
<path d="M3 16h43l-3 13H6z" fill="var(--ok)" stroke="var(--gray-950)" stroke-width=".8"/>
<path d="M5.5 20h38" fill="none" stroke="var(--amber)" stroke-width="1.4"/>
<g transform="translate(50)"><path d="M7 9h8l-1 13H6.5zM7 9l-2-1.5" fill="var(--paper)" stroke="var(--gray-600)" stroke-width=".9"/><path d="M15 11.5c4-.5 4 7-.6 7" fill="none" stroke="var(--gray-600)" stroke-width="1.5"/><path d="M27 20v-6h5v6zM25 20h9v2h-9z" fill="var(--paper)" stroke="var(--gray-600)" stroke-width=".8"/><path d="M26.5 13c-1-5 7-5 6 0z" fill="var(--amber-deep)" stroke="var(--gray-950)" stroke-width=".7"/><path d="M3 22h36l-2 7H5z" fill="var(--err)" stroke="var(--gray-950)" stroke-width=".8"/><path d="M39 28h9" fill="none" stroke="var(--gray-500)" stroke-width="1.6"/></g>
<g transform="translate(94)"><path d="M12 2h15l-3 7h-9z" fill="var(--holiday-sack)" stroke="var(--holiday-sack-line)" stroke-width=".9"/><path d="M14 5.5h11l-1.5 3.5h-8z" fill="var(--amber-deep)"/><path d="M14.5 9h10v11h-10z" fill="var(--accent)" stroke="var(--gray-950)" stroke-width=".8"/><path d="M24.5 11h5v2.5h-5z" fill="var(--gray-500)" stroke="var(--gray-950)" stroke-width=".6"/><path d="M12 20h20v2H12z" fill="var(--gray-600)"/><path d="M26 16h6v4h-6z" fill="var(--paper)" stroke="var(--gray-600)" stroke-width=".7"/><circle cx="19.5" cy="14.5" r="2.3" fill="var(--paper)" stroke="var(--gray-950)" stroke-width=".7"/><path d="M19.5 14.5l1.2-1.2" stroke="var(--gray-950)" stroke-width=".9"/><path d="M3 22h36l-2 7H5z" fill="var(--amber-deep)" stroke="var(--gray-950)" stroke-width=".8"/><path d="M39 28h9" fill="none" stroke="var(--gray-500)" stroke-width="1.6"/></g>
<g transform="translate(138)"><path d="M8 2h26v7H8zM8 9h7v13H8z" fill="var(--gray-300)" stroke="var(--gray-600)" stroke-width=".9"/><path d="M15 9h18v11H15z" fill="var(--scrim)"/><path d="M8 19.5h26V22H8z" fill="var(--gray-300)" stroke="var(--gray-600)" stroke-width=".9"/><path d="M20 9h8v2.5h-8z" fill="var(--gray-300)"/><path d="M21 12.5h6M27 12.5l6 .8" fill="none" stroke="var(--amber-deep)" stroke-width="1.7"/><path d="M21.5 15.5h5v3.5h-5z" fill="var(--paper)"/><path d="M10 3.3h10v4.4H10z" fill="var(--scrim)"/><path d="M11.2 6.8c2 0 1.8-2.3 3.6-2.3s2 1 4 .9" fill="none" stroke="var(--ok)" stroke-width=".9"/><circle cx="24" cy="5.5" r="1.1" fill="var(--err)"/><circle cx="27.5" cy="5.5" r="1.1" fill="var(--ok)"/><circle cx="31" cy="5.5" r="1.1" fill="var(--amber)"/><path d="M3 22h36l-2 7H5z" fill="var(--ok)" stroke="var(--gray-950)" stroke-width=".8"/><path d="M39 28h9" fill="none" stroke="var(--gray-500)" stroke-width="1.6"/></g>
<g transform="translate(132)"><path d="M57 7h12v10H57z" fill="var(--err)" stroke="var(--gray-950)" stroke-width=".8"/><path d="M63 7v10M57 11.5h12M63 7c-4-4-6-1-3 0M63 7c4-4 6-1 3 0" fill="none" stroke="var(--amber)" stroke-width="1.5"/><path d="M73 10h12v7H73z" fill="var(--accent)" stroke="var(--gray-950)" stroke-width=".8"/><path d="M79 10v7M79 10c-3-4-5-1-2 0M79 10c3-4 5-1 2 0" fill="none" stroke="var(--paper)" stroke-width="1.4"/>
<path d="M52 16h38l-2 13H54z" fill="var(--amber-deep)" stroke="var(--gray-950)" stroke-width=".8"/>
<path d="M54.5 20h33" fill="none" stroke="var(--paper)" stroke-width="1.4"/>
<path d="M95 5h24v24H95z" fill="var(--err)" stroke="var(--gray-950)" stroke-width=".8"/><path d="M92 5c7-3.5 23-3.5 30 0z" fill="var(--paper)" stroke="var(--gray-600)" stroke-width=".8"/><path d="M100 10h13v8h-13z" fill="var(--amber)"/>
<path d="M119 13h33c5 0 7 4 7 8s-2 8-7 8h-33z" fill="var(--ok)" stroke="var(--gray-950)" stroke-width=".8"/><path d="M129 13v16M143 13v16" stroke="var(--amber)" stroke-width="1.6"/>
<path d="M145 13V9h-2l-1-5h13l-1 5h-2v4z" fill="var(--paper)" stroke="var(--gray-600)" stroke-width=".8"/><path d="M155 5c3.5 0 3.5 3.5 0 3.5" fill="none" stroke="var(--paper)" stroke-width="1.3"/>
<path d="M131 13c0-4 7-4 7 0z" fill="var(--amber)"/><path d="M147 2.5c-4-1-6 1-10-1M150 1.5c-2-1-3 0-5-.8" fill="none" stroke="var(--gray-400)" stroke-width="1.3"/>
<circle cx="159.5" cy="20" r="2" fill="var(--amber)"/><path d="m158 29 8 4h-10z" fill="var(--err)"/></g>
<g fill="var(--gray-600)" stroke="var(--gray-950)"><circle cx="14" cy="30.5" r="4"/><circle cx="35" cy="30.5" r="4"/><circle cx="60" cy="30.5" r="4"/><circle cx="82" cy="30.5" r="4"/><circle cx="104" cy="30.5" r="4"/><circle cx="126" cy="30.5" r="4"/><circle cx="148" cy="30.5" r="4"/><circle cx="170" cy="30.5" r="4"/><circle cx="194" cy="30.5" r="4"/><circle cx="212" cy="30.5" r="4"/><circle cx="279" cy="30.5" r="4"/><circle cx="236" cy="29" r="5.5"/><circle cx="258" cy="29" r="5.5"/></g>
<path d="M14 30.5v.1M35 30.5v.1M60 30.5v.1M82 30.5v.1M104 30.5v.1M126 30.5v.1M148 30.5v.1M170 30.5v.1M194 30.5v.1M212 30.5v.1M279 30.5v.1M236 29v.1M258 29v.1M236 29h22" stroke="var(--gray-300)" stroke-width="2"/>
</svg>`;

const TUNNEL_SVG: Html = html`<svg viewBox="0 0 76 48" stroke-linecap="round" stroke-linejoin="round">
<path d="M0 48C2 27 12 6 34 3c20-3 36 3 39 16 2 9 2 19 3 29z" fill="var(--gray-600)" stroke="var(--gray-950)" stroke-width=".8"/>
<path d="M11 35l5-3M8 43l6 1M23 41l5-2M20 27l5 1M30 32l4-2" fill="none" stroke="var(--gray-500)" stroke-width="1.5"/>
<path d="M5 26C10 12 20 4 34 2.5 53 .5 69 6 73 18c-3 1-4-2-6-3-5-6-12-8-18-7-6 1-9 5-12 9-3 3-5-1-8 1s-3 6-7 5-4-3-8 0-5 5-9 3z" fill="var(--paper)" stroke="var(--gray-600)" stroke-width=".8"/>
<path d="M38 48V26c0-10 6-17 16-17s17 7 17 17v22z" fill="var(--gray-400)" stroke="var(--gray-950)" stroke-width=".8"/>
<path d="M38 38h4M38 29l4 .5M41 19l3.5 2.5M48 11l2 4M58 10l-1 4M66 15l-3 3.5M71 25l-4 1M71 36h-4" fill="none" stroke="var(--gray-600)" stroke-width="1"/>
<path d="M42 48V27c0-8 5-13.5 12.5-13.5S67 19 67 27v21z" fill="var(--scrim)"/>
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
  layer.innerHTML = html`<div class="holiday-snow"><i></i><i></i><i></i></div>${sleighHtml}<div class="holiday-tunnel">${TUNNEL_SVG}</div><div class="holiday-tunnel holiday-tunnel--end">${TUNNEL_SVG}</div><div class="holiday-track"><div class="holiday-train">${TRAIN_SVG}</div></div><div class="holiday-figures">${FIGURES_SVG}</div>`;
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
