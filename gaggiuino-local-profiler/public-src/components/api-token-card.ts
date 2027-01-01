// The API token card under Settings → Developer.
import { S } from '../state/index.js';
import { t } from '../i18n.js';
import { EYE_ICON_SVG, EYE_OFF_ICON_SVG } from '../icons.js';
import { showToast } from './toast.js';

// #2699: a fixed number of dots, so not even the token's length shows.
const MASK = '•'.repeat(24);

let _shown = false;

// Shows the token once the session holds one. #803: when expose_api_port is
// off, a direct-port session (no Ingress) never gets a token at all — this
// card then shows an explanation instead of just disappearing, since a
// silently-hidden card here is exactly what would leave someone setting up
// the installable PWA or a direct-URL Order Card with no idea why. A session
// that reached Settings via Ingress is unaffected either way (Ingress always
// gets a token, expose_api_port or not) and still shows the token normally.
// #2699: the token enters the page only while the eye button is pressed.
export function renderApiTokenCard(): void {
  const card = document.getElementById('apiTokenCard');
  const valueEl = document.getElementById('apiTokenValue');
  const rowEl = document.getElementById('apiTokenRow');
  const noticeEl = document.getElementById('apiTokenPortClosedNotice');
  if (!card || !valueEl) return;
  if (S.glpToken) {
    valueEl.textContent = _shown ? S.glpToken : MASK;
    const eye = document.getElementById('apiTokenShowBtn');
    if (eye) {
      eye.setAttribute('aria-pressed', String(_shown));
      eye.innerHTML = _shown ? EYE_OFF_ICON_SVG : EYE_ICON_SVG;
    }
    card.style.display = '';
    if (rowEl) rowEl.style.display = '';
    if (noticeEl) noticeEl.style.display = 'none';
    return;
  }
  if (S.apiPortExposed === false) {
    card.style.display = '';
    if (rowEl) rowEl.style.display = 'none';
    if (noticeEl) noticeEl.style.display = '';
    return;
  }
  card.style.display = 'none';
}

export function toggleApiToken(): void {
  _shown = !_shown;
  renderApiTokenCard();
}

// Called whenever the Developer page is left.
export function hideApiToken(): void {
  if (_shown) toggleApiToken();
}

export function copyApiToken(): void {
  if (!S.glpToken) return;
  navigator.clipboard?.writeText(S.glpToken)
    .then(() => showToast(t('settings_api_token_copied')))
    .catch(() => {});
}
