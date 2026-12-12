// #807: explaining the "expose_api_port is off and this session isn't
// Ingress" state wherever it is actually noticed, instead of only in the
// Settings API-token card (#803). Two surfaces, one message:
//   - apiPortClosedHtml(): the in-view replacement for a raw "HTTP 401",
//     used by the Shots view (the landing view, so it is where the failure
//     is seen first).
//   - updateApiPortClosedBanner(): an app-wide, dismissible banner, because
//     most other views don't render an error at all in this state — they
//     just come up empty (library, orders, maintenance, analytics all
//     `return` on a failed fetch), which is just as unexplained.
// #2396: tokenRateLimitedHtml() is the same kind of in-view notice for a
// session whose GET /api/token was refused with 429 (its one retry
// included), so it also boots without a token. #2410: the app-wide banner
// covers that state too, so every view explains it.
import { t, tHtml } from '../i18n.js';
import { isApiPortBlocked, isTokenRateLimited } from '../api/transport.js';
import { devBannerHeight, reserveTopBannerSpace } from './dev-banner.js';
import { themeColor, html } from '../utils.js';
import type { Html } from '../utils.js';
import { CLOSE_ICON_SVG } from '../icons.js';
import { safeSessionStorage } from '../storage.js';

const DISMISS_KEY = 'glp_api_port_closed_banner_dismissed';

export function apiPortClosedHtml(): Html {
  return html`<div class="loading-state" style="max-width:520px;margin:0 auto;text-align:center">
    <div style="font-weight:600;margin-bottom:6px">${tHtml('api_port_closed_title')}</div>
    <div style="font-size:var(--fs-2);line-height:1.45">${tHtml('api_port_closed_desc')}</div>
    <button type="button" data-action="goto-settings" class="btn btn--tonal" style="margin-top:var(--sp-3)">${tHtml('api_port_closed_settings_btn')}</button>
  </div>`;
}

// #2396: the in-view replacement for "HTTP 401" when the token fetch was
// rate-limited. Same layout as apiPortClosedHtml(); instead of a Settings
// button it offers a page reload (there is nothing to change, only to wait
// and reload), because an installed app has no browser reload control.
export function tokenRateLimitedHtml(): Html {
  return html`<div class="loading-state" style="max-width:520px;margin:0 auto;text-align:center">
    <div style="font-weight:600;margin-bottom:6px">${tHtml('token_rate_limited_title')}</div>
    <div style="font-size:var(--fs-2);line-height:1.45">${tHtml('token_rate_limited_desc')}</div>
    <button type="button" data-action="reload-page" class="btn btn--tonal" style="margin-top:var(--sp-3)">${tHtml('btn_reload')}</button>
  </div>`;
}

// #2396: the notice's reload button (delegation action 'reload-page'). A
// full reload, not a list refetch: only a new page load fetches the token.
export function reloadPage(): void {
  location.reload();
}

// Same shape/stacking convention as the machine-unreachable and legacy-
// machine-options banners in components/onboarding.ts. Called from the
// status poll, right after S.apiPortExposed is refreshed, so it appears as
// soon as /api/status (which stays public precisely for this) answers.
// #2410: a rate-limited token fetch shows the same banner with the
// rate-limit text and a Reload button instead of Settings, and without the
// close button: only a reload ends that state, and an installed app has no
// browser reload control.
export function updateApiPortClosedBanner(): void {
  const existing = document.getElementById('glpApiPortClosedBanner');
  const rateLimited = isTokenRateLimited();
  const shouldShow = rateLimited || (isApiPortBlocked() && !safeSessionStorage.getItem(DISMISS_KEY));

  if (!shouldShow) {
    if (existing) {
      existing.remove();
      reserveTopBannerSpace();
    }
    return;
  }
  if (existing) return; // already shown this session

  const banner = document.createElement('div');
  banner.id = 'glpApiPortClosedBanner';
  banner.className = 'app-banner';
  Object.assign(banner.style, {
    position: 'fixed', left: '0', right: '0', zIndex: '9995',
    top: `${devBannerHeight()
      + (document.getElementById('glpUpdateBanner')?.offsetHeight || 0)
      + (document.getElementById('glpOnboardingBanner')?.offsetHeight || 0)}px`,
    // #814: was a hardcoded dark surface + light text, so these banners
  // stayed dark-on-dark chips on a light page. --raised/--gray-200 are the
  // themed equivalents of exactly those two values.
  background: themeColor('--raised', '#3f3f46'), color: themeColor('--gray-200', '#e4e4e7'),
    display: 'flex', alignItems: 'center', gap: '12px',
    fontSize: '.875rem', fontWeight: '500', boxShadow: '0 2px 8px rgba(0,0,0,.35)',
  });

  const msg = document.createElement('span');
  msg.style.flex = '1';
  msg.textContent = t(rateLimited ? 'token_rate_limited_desc' : 'api_port_closed_desc');

  const actionBtn = document.createElement('button');
  actionBtn.type = 'button';
  actionBtn.className = 'app-banner-action';
  actionBtn.dataset.action = rateLimited ? 'reload-page' : 'goto-settings';
  actionBtn.textContent = t(rateLimited ? 'btn_reload' : 'api_port_closed_settings_btn');
  Object.assign(actionBtn.style, {
    background: themeColor('--gray-900', '#18181b'), color: themeColor('--gray-200', '#e4e4e7'), border: `1px solid ${themeColor('--gray-700', '#52525b')}`,
    cursor: 'pointer',
    fontSize: '.8rem', whiteSpace: 'nowrap',
  });

  const closeBtn = document.createElement('button');
  closeBtn.type = 'button';
  closeBtn.className = 'app-banner-close';
  closeBtn.setAttribute?.('aria-label', t('lib_sheet_close'));
  closeBtn.innerHTML = CLOSE_ICON_SVG;
  Object.assign(closeBtn.style, { background: 'none', border: 'none', cursor: 'pointer', fontSize: '1rem', color: themeColor('--gray-200', '#e4e4e7') });
  closeBtn.addEventListener('click', () => {
    safeSessionStorage.setItem(DISMISS_KEY, '1');
    banner.remove();
    reserveTopBannerSpace();
  });

  if (rateLimited) banner.append(msg, actionBtn);
  else banner.append(msg, actionBtn, closeBtn);
  document.body.insertAdjacentElement('afterbegin', banner);
  // #2456: the banner pushes the topbar down instead of covering it.
  reserveTopBannerSpace();
}
