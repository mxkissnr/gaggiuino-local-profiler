import { getVersion } from '../api/system.js';
import { t } from '../i18n.js';
import { reserveTopBannerSpace } from './dev-banner.js';
import { CLOSE_ICON_SVG } from '../icons.js';
import { safeHttpUrl } from '../utils.js';

interface UpdateAvailablePayload {
    update_available?: boolean;
    current?: string;
    latest?: string;
    release_url?: string;
}

export async function checkForUpdate(): Promise<void> {
    try {
        const r = await getVersion();
        if (!r.ok) return;
        const data = await r.json() as UpdateAvailablePayload;
        if (data.update_available) {
            showUpdateBanner({
                current: data.current ?? '',
                latest: data.latest ?? '',
                release_url: data.release_url ?? '',
            });
        }
    } catch { /* ignore */ }
}

function showUpdateBanner({ current, latest, release_url }: { current: string; latest: string; release_url: string }): void {
    if (document.getElementById('glpUpdateBanner')) return;

    const banner = document.createElement('div');
    banner.id = 'glpUpdateBanner';
    banner.className = 'app-banner';
    Object.assign(banner.style, {
        position: 'fixed', left: '0', right: '0', zIndex: '9998',
        background: 'var(--accent)', color: 'var(--accent-text)',
        display: 'flex', alignItems: 'center', gap: '12px',
        fontSize: '.875rem', fontWeight: '500', boxShadow: '0 2px 8px rgba(0,0,0,.35)',
    });

    const msg = document.createElement('span');
    msg.style.flex = '1';
    msg.textContent = `${t('update_banner', current, latest)} ${t('update_via_store')}`;

    // #1626: a release URL that is not plain http(s) gets no link at all.
    const changelogHref = safeHttpUrl(release_url);
    const changelogLink = document.createElement('a');
    if (changelogHref) changelogLink.href = changelogHref;
    changelogLink.target = '_blank';
    changelogLink.rel = 'noopener';
    changelogLink.textContent = t('update_changelog');
    Object.assign(changelogLink.style, {
        color: 'var(--accent-text)', fontSize: '.8rem', textDecoration: 'underline', whiteSpace: 'nowrap',
    });

    const closeBtn = document.createElement('button');
    closeBtn.type = 'button';
    closeBtn.className = 'app-banner-close';
    closeBtn.setAttribute?.('aria-label', t('lib_sheet_close'));
    closeBtn.innerHTML = CLOSE_ICON_SVG;
    Object.assign(closeBtn.style, {
        background: 'none', border: 'none', cursor: 'pointer', fontSize: '1rem', color: 'var(--accent-text)',
    });
    closeBtn.addEventListener('click', () => { banner.remove(); reserveTopBannerSpace(); });

    if (changelogHref) banner.append(msg, changelogLink, closeBtn);
    else banner.append(msg, closeBtn);
    document.body.insertAdjacentElement('afterbegin', banner);
    // #2475: the banner pushes the topbar down instead of covering it.
    reserveTopBannerSpace();
}
