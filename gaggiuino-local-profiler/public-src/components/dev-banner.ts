// #683: persistent identity marker for the dev-channel image, so it's never
// mistaken for a real release build. Non-dismissible -- unlike the
// update-available (components/update-check.ts) and machine-unreachable
// (components/onboarding.ts) banners, this describes a fact about the build
// itself for the whole session, not a transient/actionable state the user
// might want to hide. Styled to match the existing yellow update banner
// (same accent color / dark text), positioned above it so it reads as the
// most fundamental of the stacked banners.
// #704 follow-up: takes the same `devBuild` string already shown in the
// small version-badge suffix (e.g. "dev-20260809_0800") and repeats it here
// too -- the badge is easy to miss, this banner isn't, and telling two
// dev builds apart at a glance (did my latest push actually land?) was
// otherwise only possible by digging into the version badge or the
// container tag.
import { WARNING_ICON_SVG } from '../icons.js';
import { esc, html } from '../utils.js';


export function showDevBuildBanner(devBuild?: string | null): void {
  if (document.getElementById('glpDevBanner')) return;

  const banner = document.createElement('div');
  banner.id = 'glpDevBanner';
  banner.className = 'app-banner';
  Object.assign(banner.style, {
    position: 'fixed', top: '0', left: '0', right: '0', zIndex: '9999',
    background: '#f5c518', color: '#000',
    textAlign: 'center',
    fontSize: '.8rem', fontWeight: '700', letterSpacing: '.02em',
    boxShadow: '0 2px 8px rgba(0,0,0,.35)',
  });
  // #811: the ⚠ glyph becomes the drawn warning icon. innerHTML is safe here
  // -- devBuild comes from the build metadata, and is escaped anyway.
  banner.innerHTML = html`${WARNING_ICON_SVG} UNSTABLE DEV BUILD${devBuild ? html` (${esc(String(devBuild))})` : html``}`;
  document.body.insertAdjacentElement('afterbegin', banner);
  // #683 follow-up: body is `height: 100vh; overflow: hidden` with global
  // `box-sizing: border-box` (style.css), so padding-top here shrinks the
  // flex layout's available height by the banner's own height instead of
  // pushing it off-screen -- the fixed banner would otherwise sit on top of
  // (not above) the topbar/sidebar, hiding the nav entirely rather than
  // just visually overlapping a corner of it.
  reserveTopBannerSpace();
}

// #2475: every app banner, top to bottom. reserveTopBannerSpace() stacks
// them (each one's `top` is the height of the banners above it) and pushes
// the app down by all of them, so no banner ever covers the topbar.
const TOP_BANNER_IDS = ['glpDevBanner', 'glpUpdateBanner', 'glpOnboardingBanner', 'glpApiPortClosedBanner'];

// Called whenever any app banner appears or goes (#2456, #2475).
export function reserveTopBannerSpace(): void {
  let h = 0;
  for (const id of TOP_BANNER_IDS) {
    const banner = document.getElementById(id);
    if (!banner) continue;
    banner.style.top = `${h}px`;
    h += banner.offsetHeight || 0;
  }
  // No banner: drop the inline values so the stylesheet applies unchanged.
  const px = h ? `${h}px` : '';
  document.body.style.paddingTop = px;
  // #861: on mobile, #main and #sidebar switch to `position: fixed; inset:
  // 0` (style.css, full-screen views below the 640px breakpoint), which
  // positions them against the viewport rather than body's content box --
  // body's padding-top above has zero effect on them there, so the banner
  // sits on top of (and hides) the topbar/sidebar header instead of pushing
  // it down. An inline `top` always wins over the mobile media query's
  // `inset: 0` shorthand, so set it directly; on desktop neither element has
  // an explicit `position` (default `static`), so this is a harmless no-op
  // there.
  const mainEl = document.getElementById('main');
  if (mainEl) mainEl.style.top = px;
  const sidebarEl = document.getElementById('sidebar');
  if (sidebarEl) sidebarEl.style.top = px;
  // #1372: expose the banner height as a CSS variable so fixed overlays that
  // sit against the viewport (sheet backdrops, the desktop bean sheet, the
  // guided-maintenance overlay, the flavour wheel) can start below the banner
  // instead of hiding under it. Unset on real installs, where the fallback 0px
  // keeps every rule exactly as before.
  if (px) document.documentElement.style.setProperty('--dev-banner-h', px);
  else document.documentElement.style.removeProperty('--dev-banner-h');
}
