// Playwright E2E smoke test (#798). Boots the throwaway, seeded instance
// from scripts/e2e-harness.mts (shared with scripts/screenshots.mts) once,
// then drives a single real headless Chromium tab through every top-level
// nav view. This is deliberately a smoke test, not a UI regression suite:
// each view only needs to (a) reach an interactive state and (b) log no
// browser console errors while doing so. (b) is the actual point — it is
// the one thing pure unit/integration tests structurally cannot see, e.g.
// a chunk 404ing under a path prefix (see #797, which moves echarts behind
// a dynamic import()) or a view throwing on mount, both of which would
// otherwise leave a view silently blank with every other test still green.
//
// One shared page/session (not a fresh page per view) mirrors how the app
// is actually used — a single load, then tab-switching — and keeps this
// fast; console errors are attributed to a view by diffing the accumulated
// error list around that view's own nav click, not by resetting per test.

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { chromium } from 'playwright';
import type { Browser, Page } from 'playwright';
import { bootServer, seed, stopServer } from '../../scripts/e2e-harness.mts';
import { openTopbarTab } from '../../scripts/topbar-nav.mts';

let browser: Browser;
let page: Page;
let baseUrl = '';
// The API token the shared page received at boot; see serveBootToken below.
let bootToken = '';
const consoleErrors: string[] = [];

before(async () => {
    baseUrl = await bootServer();
    await seed(baseUrl);

    browser = await chromium.launch();
    page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
    await hideHolidayDecoration(page);
    page.on('console', msg => { if (msg.type() === 'error') consoleErrors.push(msg.text()); });
    page.on('pageerror', err => consoleErrors.push(String(err)));

    // Read the token from the shared page's own boot request (no extra call
    // to GET /api/token, which is rate-limited; see serveBootToken).
    const tokenResponse = page.waitForResponse(r => r.url().endsWith('/api/token'));
    await page.goto(baseUrl, { waitUntil: 'networkidle' });
    bootToken = ((await (await tokenResponse).json()) as { apiToken?: string }).apiToken ?? '';
    assert.ok(bootToken, 'the shared page received no API token at boot');
    await applyOverrides();
    await page.waitForTimeout(500); // let async post-load renders settle, same as screenshots.mts
});

// Same two overrides scripts/screenshots.mts applies, for the same reasons:
// the update-check banner does a real GitHub API call and
// overlays/intercepts clicks on the nav bar whenever the checked-out
// version is ahead of the latest published release; #btnLive stays
// display:none until a switch_entity is configured, which this throwaway
// instance never has. Re-applied after every reload in the top bar test.
// The phone overflow test (#2214) passes its own page.
async function applyOverrides(target: Page = page): Promise<void> {
    await target.addStyleTag({ content: '#glpUpdateBanner{display:none!important}' });
    await target.addStyleTag({ content: '#btnLive{display:flex!important}' });
}

// #2532: the run must not depend on the date — pin the decoration off before
// any page script reads the stored switch.
async function hideHolidayDecoration(target: Page): Promise<void> {
    await target.addInitScript(() => {
        try { localStorage.setItem('glp_holiday_decoration', 'off'); } catch { /* ignore */ }
    });
}

// GET /api/token answers a direct (non-Ingress) caller only 10 times a minute
// per IP. seed(), the shared page's boot and the top bar test's reloads use
// most of that, so a later fresh page got 429, booted without a token and saw
// every API call fail with 401 (#2275). Later fresh pages therefore answer the
// token request with the token the shared page booted with. Create them with
// serviceWorkers: 'block' so a reload under the app's service worker cannot
// bypass this route.
async function serveBootToken(p: Page): Promise<void> {
    await p.route('**/api/token', async route => { await route.fulfill({ json: { apiToken: bootToken } }); });
}

after(async () => {
    await browser?.close();
    // Stop the spawned glp-server child so it doesn't linger after the run.
    // No process.exit() here on purpose — node:test needs to finish
    // computing its exit code first, so final termination is left to the
    // test:e2e script's --test-force-exit flag.
    stopServer();
});

interface View {
    name: string;
    nav: string;
    // components/mode.ts mode name; the phone overflow test (#2214) opens the
    // view with window.switchMode() because the phone has no top bar tabs.
    mode: string;
    post?: (page: Page) => Promise<void>;
    ready: () => boolean;
    // A phone-context readiness check (#2214) for a view whose desktop
    // marker depends on the desktop layout or the nav click.
    phoneReady?: () => boolean;
}

// Snapshots consoleErrors, runs the view transition, waits for its
// interactive-state marker, then returns only the errors that appeared
// during that transition.
async function gotoView({ nav, post, ready }: View): Promise<string[]> {
    const before = consoleErrors.length;
    await openTopbarTab(page, nav);
    // Analytics' #worldMapWrap only exists inside the now-visible view — it
    // must be scrolled into view AFTER the click, not before (it's not
    // "visible" per Playwright's actionability check while its view
    // container is still display:none from the previous mode).
    if (post) await post(page);
    await page.waitForFunction(ready, undefined, { timeout: 10000 });
    await page.waitForTimeout(300); // let the view's own async render finish, same margin screenshots.mts uses
    return consoleErrors.slice(before);
}

// The `ready` callbacks below run inside the browser tab via Playwright's
// page.waitForFunction(), not in this Node process -- `document` is a real
// global there, even though ESLint's static analysis (correctly, for a
// .mts file with node globals) doesn't know that.
/* eslint-disable no-undef */
const VIEWS: View[] = [
    {
        name: 'Shots',
        nav: '#btnShots',
        mode: 'shots',
        // sidebar.ts renders one `wrapper-<id>` element per shot (see
        // components/mode.ts's goToShot()) — the demo dataset seeds 12.
        ready: () => !!document.querySelector('[id^="wrapper-"]'),
    },
    {
        name: 'Library',
        nav: '#btnLibrary',
        mode: 'library',
        // renderBeanList() (views/library.ts) replaces #beanListUI's
        // content with real bean cards once S.coffeeLibrary loads —
        // checking for one of the seeded bean names proves it rendered the
        // real data, not just an empty-state placeholder. The demo dataset's
        // first bean is "GLP Demo — Ethiopia Yirgacheffe".
        ready: () => (document.getElementById('beanListUI')?.textContent || '').includes('Yirgacheffe'),
    },
    {
        name: 'Analytics',
        nav: '#btnAnalytics',
        mode: 'analytics',
        post: async p => { await p.locator('#worldMapWrap').scrollIntoViewIfNeeded(); },
        // The ECharts world map (views/analytics.ts) mounts a <canvas> into
        // #worldMapWrap once echarts.init() renders — same element
        // scripts/screenshots.mts scrolls to before its own screenshot.
        ready: () => !!document.querySelector('#worldMapWrap canvas'),
        // In a fresh phone context the map card only mounts its canvas once it
        // is scrolled into view, which this test does not do, so wait for the
        // loaded verdict plus a period section rebuildAnalyticsPage() has
        // un-hidden from its empty state.
        phoneReady: () => {
            const verdict = document.getElementById('verdictTitle')?.textContent;
            const section = document.querySelector<HTMLElement>('[data-analytics-period]');
            return !!verdict && !!section && section.offsetParent !== null;
        },
    },
    {
        name: 'Maintenance',
        nav: '#btnMaintenance',
        mode: 'maintenance',
        // renderMaintenanceDashboard() (views/maintenance.ts) fills
        // #maintVerdict once the async maintenance data loads.
        ready: () => !!document.querySelector('#maintVerdict .analytics-verdict-title'),
    },
    {
        name: 'Dialin',
        nav: '#btnDialin',
        mode: 'dialin',
        // views/dialin.ts fills #dialinGrid with real shot cards once
        // recent shots load; an empty grid would still contain a single
        // ".dialin-empty" placeholder node, so this must specifically wait
        // for that not to be the only child.
        ready: () => {
            const grid = document.getElementById('dialinGrid');
            return !!grid && grid.children.length > 0 && !grid.querySelector('.dialin-empty');
        },
    },
    {
        name: 'Live',
        nav: '#btnLive',
        mode: 'live',
        // connectLiveStream() (views/live.ts) sets the badge to 'connecting'
        // synchronously, then the first api/live/data response resolves it
        // to ready/unreachable/idle/brewing/error via setLiveBadge() — this
        // seeded instance's default machine has no host configured, so it
        // resolves to 'unreachable', but any resolved state proves the view
        // reached an interactive state, not just its initial connecting one.
        ready: () => {
            const badge = document.getElementById('live-status-badge');
            return !!badge && !badge.classList.contains('connecting');
        },
    },
    {
        name: 'Orders',
        nav: '#btnOrders',
        mode: 'orders',
        // loadOrdersView() fills the verdict title once the orders have
        // loaded (#2148).
        ready: () => !!document.getElementById('ordersVerdictTitle')?.textContent,
    },
    {
        name: 'Settings',
        // #1514: still #btnSettings — the button left the scrolling nav row,
        // but the id (and page.click()'s visibility check at 1400 px) is intact.
        nav: '#btnSettings',
        mode: 'settings',
        // renderMachinesList() (components/machines-settings.ts) renders one
        // .machine-row per machine — the default row plus the second
        // machine seed() adds.
        ready: () => document.querySelectorAll('#machinesList .machine-row').length >= 2,
    },
];
/* eslint-enable no-undef */

for (const view of VIEWS) {
    void test(`${view.name} view reaches an interactive state with no console errors`, async () => {
        const errors = await gotoView(view);
        assert.deepEqual(errors, [], `${view.name} view logged console errors: ${JSON.stringify(errors)}`);
    });
}

// ── Top bar fit at laptop widths (#2079) ─────────────────────────────────
// The smoke run above only ever looks at 1400 px in English, which is why
// tabs being cut off at 1280 px (and at 1144 px inside Home Assistant with
// its sidebar open) went unnoticed. Dutch has the longest tab labels, then
// French and Spanish; German is longer than English.

interface TopbarTabReport {
    id: string;
    visible: boolean;
    inside: boolean;
    insideList: boolean;
    leftOfSettings: boolean;
    truncated: boolean;
    overflow: boolean;
}

interface TopbarReport {
    tabs: TopbarTabReport[];
    moreShown: boolean;
    moreLeftOfSettings: boolean;
    compact: boolean;
    scrollShown: boolean;
    bottomNavShown: boolean;
    syncTimeShown: boolean;
}

interface TopbarMenuEntryReport {
    target: string;
    disabled: boolean;
}

/* eslint-disable no-undef */
// Runs in the page: one plain report of what the row currently looks like.
const readTopbar = (): TopbarReport => {
    const bar = document.getElementById('content-topbar')!;
    const scroll = document.querySelector<HTMLElement>('.topbar-nav-scroll')!;
    const scrollBox = scroll.getBoundingClientRect();
    // The list clips whatever does not fit it, so it is the tighter bound on a
    // tab that is still drawn but cut.
    const listBox = document.querySelector<HTMLElement>('.topbar-nav-list')!.getBoundingClientRect();
    const settingsBox = document.getElementById('btnSettings')!.getBoundingClientRect();
    const moreBox = document.getElementById('topbarNavMore')!.getBoundingClientRect();
    const tabs = [...document.querySelectorAll<HTMLElement>('.topbar-nav-list > .topbar-nav')];
    return {
        tabs: tabs.map(tab => {
            const box = tab.getBoundingClientRect();
            const label = tab.querySelector<HTMLElement>('.rail-label');
            return {
                id: tab.id,
                visible: box.width > 0 && box.height > 0,
                inside: box.left >= scrollBox.left - 1 && box.right <= scrollBox.right + 1,
                insideList: box.left >= listBox.left - 1 && box.right <= listBox.right + 1,
                leftOfSettings: box.right <= settingsBox.left + 1,
                truncated: !!label && label.scrollWidth > label.clientWidth + 1,
                overflow: tab.classList.contains('topbar-nav-overflow'),
            };
        }),
        moreShown: moreBox.width > 0 && moreBox.height > 0,
        moreLeftOfSettings: moreBox.right <= settingsBox.left + 1,
        compact: bar.classList.contains('topbar-compact'),
        scrollShown: scrollBox.width > 0,
        bottomNavShown: (document.getElementById('bottom-nav')?.getBoundingClientRect().width ?? 0) > 0,
        syncTimeShown: (document.getElementById('syncTime')?.getBoundingClientRect().width ?? 0) > 0,
    };
};

// The tabs marked hidden and the entries the open "More" menu offers, read in
// one go: topbar-nav-overflow.ts rebuilds the menu from those very classes
// whenever it lays the row out, so a single snapshot is the only way to
// compare them.
const readMenuAndOverflow = (): { overflow: string[]; entries: TopbarMenuEntryReport[] } => ({
    overflow: [...document.querySelectorAll<HTMLElement>('.topbar-nav-list > .topbar-nav.topbar-nav-overflow')]
        .map(tab => tab.id),
    entries: [...document.querySelectorAll<HTMLButtonElement>('#topbarNavMenu [data-nav-target]')]
        .map(el => ({ target: el.dataset['navTarget'] ?? '', disabled: el.disabled })),
});

// What the last layout decided plus the two texts it shares the bar with, as a
// short string -- see waitForStableRow(). The texts are part of it because a
// late status poll rewrites the sync time (or the machine name), and the row
// re-measures when that happens.
const readLayoutSignature = (): string => {
    const bar = document.getElementById('content-topbar');
    const moreBox = document.getElementById('topbarNavMore')!.getBoundingClientRect();
    const overflow = [...document.querySelectorAll<HTMLElement>('.topbar-nav-list > .topbar-nav.topbar-nav-overflow')]
        .map(tab => tab.id);
    return [
        bar?.classList.contains('topbar-compact') ? 'compact' : '-',
        moreBox.width > 0 ? 'more' : '-',
        overflow.join(','),
        document.getElementById('syncTime')?.textContent ?? '',
        document.getElementById('railMachineName')?.textContent ?? '',
    ].join('|');
};

// The same for the open menu: what it offers plus what the row hides, so the
// two can be compared at one moment -- see waitForStable().
const readMenuSignature = (): string => {
    const bar = document.getElementById('content-topbar');
    const overflow = [...document.querySelectorAll<HTMLElement>('.topbar-nav-list > .topbar-nav.topbar-nav-overflow')]
        .map(tab => tab.id);
    const entries = [...document.querySelectorAll<HTMLElement>('#topbarNavMenu [data-nav-target]')]
        .map(el => el.dataset['navTarget'] ?? '');
    return [overflow.join(','), entries.join(','), bar?.classList.contains('topbar-compact') ? 'compact' : '-'].join('|');
};

const readMenuState = (): { open: boolean; summaryFocused: boolean } => {
    const more = document.getElementById('topbarNavMore') as HTMLDetailsElement;
    return { open: more.open, summaryFocused: document.activeElement === more.querySelector('summary') };
};

// Waits for the <details> to be open with a rendered entry.
const readMenuOpen = (): boolean => {
    const more = document.getElementById('topbarNavMore') as HTMLDetailsElement | null;
    return more?.open === true && document.querySelectorAll('#topbarNavMenu [data-nav-target]').length > 0;
};
/* eslint-enable no-undef */

// The layout re-runs from a ResizeObserver callback, so wait two frames for
// it to land before reading the row.
/* eslint-disable no-undef */
async function settleFrame(): Promise<void> {
    await page.evaluate(() => new Promise<void>(resolve => {
        requestAnimationFrame(() => requestAnimationFrame(() => { resolve(); }));
    }));
}
/* eslint-enable no-undef */

// Reloads in `lang`, re-applying the overrides the before() hook installs
// (a reload drops them, they are per-document style tags).
/* eslint-disable no-undef */
async function useLang(lang: string): Promise<void> {
    await page.evaluate(value => { localStorage.setItem('glp_lang', value); }, lang);
    await page.reload({ waitUntil: 'networkidle' });
    await applyOverrides();
    // The row stays hidden until the first layout has run.
    await page.waitForFunction(
        () => document.getElementById('content-topbar')?.classList.contains('topbar-nav-ready') === true,
        undefined,
        { timeout: 10000 },
    );
    await page.waitForTimeout(300);
}
/* eslint-enable no-undef */

// A width change is also what makes the row lay itself out again after the
// reload re-added the forced-visible Live tab, which no inline-style mutation
// announces.
async function resizeTo(width: number, height = 900): Promise<void> {
    await page.setViewportSize({ width, height });
    await settleFrame();
    await waitForStableRow();
}

// The row shares its bar with the sync time and the machine name and re-measures
// whenever either text changes -- which a status poll landing right after the
// reload does ("kein Sync" becomes "13:16", a shorter text, so a tab can move
// back out of the menu). Reading the row and the menu at different moments then
// compares two different layouts. Poll until three reads at least a frame apart
// agree, and only then measure.
const STABLE_READS = 3;

async function waitForStable(read: () => string, what: string): Promise<void> {
    let previous: string | null = null;
    let same = 0;
    for (let attempt = 0; attempt < 60; attempt++) {
        await page.waitForTimeout(60);
        const current = await page.evaluate(read);
        same = current === previous ? same + 1 : 1;
        previous = current;
        if (same >= STABLE_READS) return;
    }
    assert.fail(`the top bar ${what} never settled (last read: ${previous})`);
}

async function waitForStableRow(): Promise<void> {
    await waitForStable(readLayoutSignature, 'layout');
}

// The <details>/<summary> toggle event is what rebuilds the menu, and the
// browser dispatches it after the click; a closed menu keeps its previous
// entries in the DOM, so wait for the open state and then for the content to
// stop changing rather than trust whatever is there. Resolves false when the
// row no longer needs the button, so the caller can skip instead of clicking a
// hidden element.
async function openMoreMenu(): Promise<boolean> {
    const toggle = page.locator('#topbarNavMore > summary');
    if (!(await toggle.isVisible())) return false;
    // Clicking the summary toggles, so only click a closed menu.
    const alreadyOpen = await page.evaluate(readMenuOpen);
    if (!alreadyOpen) await toggle.click();
    await page.waitForFunction(readMenuOpen, undefined, { timeout: 5000 });
    await waitForStable(readMenuSignature, 'menu');
    return true;
}

// Every tab that is in the row is fully inside it, left of the settings gear
// and not truncated; when tabs did move into "More", the status group
// compacted first.
async function assertTopbarFits(lang: string, width: number): Promise<TopbarReport> {
    await resizeTo(width);
    const report = await page.evaluate(readTopbar);
    const where = `${lang} at ${width} px`;

    const shown = report.tabs.filter(tab => tab.visible);
    assert.ok(shown.length > 0, `${where}: no tab is visible`);
    for (const tab of shown) {
        assert.ok(tab.inside, `${where}: tab ${tab.id} sticks out of the row`);
        assert.ok(tab.insideList, `${where}: tab ${tab.id} is cut off by its own row`);
        assert.ok(tab.leftOfSettings, `${where}: tab ${tab.id} overlaps the settings gear`);
        assert.ok(!tab.truncated, `${where}: tab ${tab.id} has a truncated label`);
    }
    if (report.moreShown) {
        assert.ok(report.moreLeftOfSettings, `${where}: the More button overlaps the settings gear`);
        assert.ok(report.compact, `${where}: tabs moved into More before the bar compacted`);
    }
    return report;
}

/* eslint-disable no-undef */
const isFocusedAndActive = (id: string): { active: boolean; focused: boolean } => {
    const el = document.getElementById(id);
    return { active: el?.classList.contains('active') === true, focused: document.activeElement === el };
};
/* eslint-enable no-undef */

void test('top bar fits at laptop widths in every language (#2079)', async () => {
    for (const lang of ['de', 'en', 'it', 'fr', 'es', 'nl']) {
        await useLang(lang);

        for (const width of [1280, 1144, 1024]) {
            await assertTopbarFits(lang, width);

            // The menu lists exactly the hidden tabs, in row order, and Escape
            // closes it leaving focus on the toggle.
            if (!(await openMoreMenu())) continue;
            const shownMenu = await page.evaluate(readMenuAndOverflow);
            assert.deepEqual(shownMenu.entries.map(entry => entry.target), shownMenu.overflow,
                `${lang} at ${width} px: the More menu does not list the hidden tabs`);

            await page.keyboard.press('Escape');
            const state = await page.evaluate(readMenuState);
            assert.equal(state.open, false, `${lang} at ${width} px: Escape did not close the More menu`);
            assert.equal(state.summaryFocused, true, `${lang} at ${width} px: Escape left focus off the More toggle`);
        }

        // A tab picked from the menu comes into the row as the active one, so
        // the page the user just opened is never hidden.
        await assertTopbarFits(lang, 1024);
        if (await openMoreMenu()) {
            const { entries } = await page.evaluate(readMenuAndOverflow);
            const pickable = entries.filter(entry => !entry.disabled).map(entry => entry.target);
            const picked = pickable[pickable.length - 1];
            assert.ok(picked, `${lang}: the More menu has no enabled entry to pick`);

            await page.locator(`#topbarNavMenu [data-nav-target="${picked}"]`).click();
            await settleFrame();
            await waitForStableRow();

            const afterPick = await page.evaluate(readTopbar);
            assert.ok(afterPick.tabs.find(tab => tab.id === picked)?.visible,
                `${lang}: the tab opened from the menu is not visible`);
            const pickedState = await page.evaluate(isFocusedAndActive, picked);
            assert.equal(pickedState.active, true, `${lang}: the tab opened from the menu is not active`);
            assert.equal(pickedState.focused, true, `${lang}: the tab opened from the menu did not take focus`);

            // The tab now sits in the row, so the menu no longer offers it. A
            // row that fits again has no menu left to open.
            if (await openMoreMenu()) {
                const relisted = (await page.evaluate(readMenuAndOverflow)).entries.map(entry => entry.target);
                assert.ok(!relisted.includes(picked), `${lang}: the tab opened from the menu is still listed`);
                await page.keyboard.press('Escape');
            }
        }
        await openTopbarTab(page, '#btnShots');
        await waitForStableRow();

        // Nothing is hidden on a wide screen in the reference language.
        if (lang === 'en') {
            await resizeTo(1920);
            const wide = await page.evaluate(readTopbar);
            assert.deepEqual(wide.tabs.filter(tab => tab.overflow), [], 'en at 1920 px: a tab moved into More');
            assert.equal(wide.moreShown, false, 'en at 1920 px: the More button is shown');
            assert.equal(wide.syncTimeShown, true, 'en at 1920 px: the sync time is hidden');
        }

        // The phone layout keeps its bottom navigation and never renders the
        // measured row, in every language.
        await resizeTo(390, 844);
        const phone = await page.evaluate(readTopbar);
        assert.equal(phone.scrollShown, false, 'phone: the desktop tab row is shown');
        assert.equal(phone.moreShown, false, 'phone: the More button is shown');
        assert.equal(phone.bottomNavShown, true, 'phone: the bottom navigation is hidden');
    }

    await resizeTo(1400);
    await useLang('en');
});

// ── No sideways scrolling on a phone (#2214) ──────────────────────────────
// On a phone nothing may scroll sideways: content flows down and the bottom
// navigation is the only way across. Every main view and the shot's "All
// notes" sheet are checked at 390 and 360 px in a mobile touch context (44 px
// controls). Its own context keeps it off the shared desktop page above.

// The context opens at this width and is resized to the others in turn; a new
// context per width would re-run the whole boot chain once more.
const PHONE_START_WIDTH = 390;
const PHONE_WIDTHS = [PHONE_START_WIDTH, 360];

/* eslint-disable no-undef */
const PHONE_VIEWS: View[] = [
    ...VIEWS,
    {
        name: 'Achievements',
        nav: '#btnAchievements',
        mode: 'achievements',
        // loadAchievementsView() replaces its loading state with the filter
        // chips once the achievements have loaded.
        ready: () => !!document.querySelector('#achievements-view .ach-chips'),
    },
];

// In-page check: one line per visible element that sticks out past the right
// edge of the screen (only the outermost one of a nested run), and one per
// visible element that scrolls sideways (overflow-x auto or scroll with content
// wider than its box). An empty list means nothing scrolls sideways.
const readHorizontalOverflow = (): string[] => {
    const vw = document.documentElement.clientWidth;
    const label = (el: Element): string => {
        let s = el.tagName.toLowerCase();
        if (el.id) s += `#${el.id}`;
        const cls = typeof el.className === 'string' ? el.className.trim().split(/\s+/).filter(Boolean).slice(0, 2) : [];
        return cls.length ? `${s}.${cls.join('.')}` : s;
    };
    const path = (el: Element): string => {
        const parts: string[] = [];
        let e: Element | null = el;
        for (let i = 0; e && i < 3; i++, e = e.parentElement) parts.unshift(label(e));
        return parts.join(' > ');
    };
    const problems: string[] = [];
    const docWidth = document.documentElement.scrollWidth;
    if (docWidth > vw + 1) problems.push(`the page is ${docWidth} px wide on a ${vw} px screen`);
    for (const el of [...document.querySelectorAll('body *')]) {
        // The holiday layer (#2532) is fixed, overflow: hidden and takes no
        // input; its snow and sleigh animate across the screen inside it and
        // cannot make the page scroll sideways.
        if (el.closest('#holidayLayer')) continue;
        const box = el.getBoundingClientRect();
        if (box.width === 0 || box.height === 0) continue;
        const style = getComputedStyle(el);
        if (style.visibility === 'hidden') continue;
        if ((style.overflowX === 'auto' || style.overflowX === 'scroll') && el.scrollWidth > el.clientWidth + 2) {
            problems.push(`${path(el)} scrolls sideways (${el.scrollWidth} px of content in ${el.clientWidth} px)`);
        }
        if (box.right <= vw + 1 || box.left >= vw) continue;
        let outermost = true;
        for (let p = el.parentElement; p; p = p.parentElement) {
            if (p.getBoundingClientRect().right > vw + 1) { outermost = false; break; }
            if (getComputedStyle(p).overflowX !== 'visible') break;
        }
        if (outermost) problems.push(`${path(el)} ends at ${Math.round(box.right)} px, past the ${vw} px screen`);
    }
    return problems;
};

// A fresh phone context has no saved "setup wizard completed" flag, and the
// first-run wizard is a full-screen overlay that would swallow every click
// this test makes. It normally stays shut because the seeded machines carry a
// host, but a boot-time machines fetch that fails leaves the list empty, which
// opens it. Close it when it is there (#2214).
async function closeSetupWizardIfOpen(p: Page): Promise<void> {
    const modal = p.locator('#setupWizardModal');
    if (!(await modal.isVisible())) return;
    // The wizard has two close actions (the header X and the welcome step's
    // "Later" link); the header X exists on every step.
    await modal.locator('.lib-sheet-close').click();
    await modal.waitFor({ state: 'hidden' });
}

// Opens the newest shot and its "All notes" sheet with every photo control
// shown (thumb, choose, take, crop, remove), as for a shot with a photo on a
// phone with a camera: the widest the photo row gets.
async function openNotesSheetWithAllPhotoControls(p: Page): Promise<void> {
    await closeSetupWizardIfOpen(p);
    await p.evaluate(() => {
        const id = Number(document.querySelector('[id^="wrapper-"]')?.id.slice('wrapper-'.length));
        (window as unknown as { goToShot(shotId: number): void }).goToShot(id);
    });
    // Centre the row before clicking. scrollIntoViewIfNeeded() stops as soon as
    // the row is technically in view, which on a phone is right behind the
    // fixed #bottom-nav — the click then never gets through (#2214).
    await p.locator('#shotNotesOpen').evaluate(el => el.scrollIntoView({ block: 'center' }));
    await p.locator('#shotNotesOpen').click();
    await p.waitForSelector('#detailSheet #shotNotesPanel');
    await p.evaluate(() => {
        for (const id of ['annPhotoThumb', 'annPhotoPickBtn', 'annPhotoCameraBtn', 'annPhotoAdjustBtn', 'annPhotoRemoveBtn']) {
            const el = document.getElementById(id);
            if (el) el.style.display = '';
        }
    });
    await p.waitForTimeout(400); // let the sheet finish sliding in
}

// The phone overflow guard (#2214). The body is a named function so its
// registration below stays a single line with the plan's exact title and a
// failure points at this check by name.
async function noSidewaysScrollingOnAPhone(): Promise<void> {
    // The nine main views, plus the opened notes sheet checked below.
    assert.equal(PHONE_VIEWS.length, 9, 'the phone test covers the nine main views');
    const failures: string[] = [];
    // One phone context, resized per width instead of a fresh context each
    // time: every context boots the whole data chain from scratch, and a
    // second cold boot in the same run left the landing view waiting for a
    // shot list that was still loading (#2214). The width is the only thing
    // under test, and a resize exercises it without paying for a second boot.
    const context = await browser.newContext({ viewport: { width: PHONE_START_WIDTH, height: 844 }, isMobile: true, hasTouch: true, serviceWorkers: 'block' });
    try {
        const phone = await context.newPage();
        await hideHolidayDecoration(phone);
        await serveBootToken(phone);
        await phone.goto(baseUrl, { waitUntil: 'networkidle' });
        await applyOverrides(phone);
        await phone.waitForTimeout(500);
        await closeSetupWizardIfOpen(phone);

        // Views paint from the shared boot data, so a view opened before that
        // data lands only shows its loading state. Settle on the landing
        // view's own data first: the shot list is filled once loadData()
        // resolved.
        try {
            await phone.waitForFunction(
                () => document.querySelectorAll('[id^="wrapper-"]').length > 0,
                undefined,
                { timeout: 60000 },
            );
        } catch {
            failures.push(`no view at ${PHONE_START_WIDTH} px: the app did not load its shot list within 60 s on a phone`);
        }

        // Without the boot data there is nothing to measure at either width.
        for (const width of failures.length ? [] : PHONE_WIDTHS) {
            await phone.setViewportSize({ width, height: 844 });
            await phone.waitForTimeout(300);

            // The check must see a real overflow, or a broken check would pass.
            await phone.evaluate(() => {
                const probe = document.createElement('div');
                probe.id = 'overflowProbe';
                // body is a flex container with overflow:hidden, so a plain
                // child shrinks to fit and is placed after the main column,
                // where the check skips elements that start past the screen.
                // Fixed at the top-left it neither shrinks nor starts off-screen.
                probe.style.position = 'fixed';
                probe.style.left = '0';
                probe.style.top = '0';
                probe.style.width = '200vw';
                probe.style.height = '1px';
                document.body.append(probe);
            });
            const probed = await phone.evaluate(readHorizontalOverflow);
            assert.ok(probed.some(line => line.includes('#overflowProbe')), `the overflow check missed a 200vw probe at ${width} px`);
            await phone.evaluate(() => { document.getElementById('overflowProbe')?.remove(); });

            for (const view of PHONE_VIEWS) {
                await phone.evaluate(mode => { (window as unknown as { switchMode(m: string): void }).switchMode(mode); }, view.mode);
                // view.post stays desktop-only: it scrolls #worldMapWrap into
                // view so the ECharts canvas mounts for the screenshot check,
                // but a fresh phone context hides every [data-analytics-period]
                // section until the analytics data loads, so scrolling there
                // just times out. This test only measures overflow.
                try {
                    await phone.waitForFunction(view.phoneReady ?? view.ready, undefined, { timeout: 10000 });
                } catch {
                    failures.push(`${view.name} at ${width} px: did not become ready within 10 s on a phone`);
                    continue;
                }
                await phone.waitForTimeout(300);
                for (const problem of await phone.evaluate(readHorizontalOverflow)) failures.push(`${view.name} at ${width} px: ${problem}`);
            }

            await openNotesSheetWithAllPhotoControls(phone);
            for (const problem of await phone.evaluate(readHorizontalOverflow)) failures.push(`All notes sheet at ${width} px: ${problem}`);
            // Close it so the next width measures the view, not the sheet on
            // top of it. The X click is what a phone user does; Esc is the
            // dialog's own close when the button is covered.
            try {
                await phone.locator('#detailSheet .lib-sheet-close').click({ timeout: 5000 });
            } catch {
                await phone.keyboard.press('Escape');
            }
            await phone.waitForSelector('#detailSheet .lib-sheet', { state: 'detached', timeout: 5000 }).catch(() => {});
        }
    } finally {
        await context.close();
    }
    assert.deepEqual(failures, [], `sideways scrolling on a phone:\n${failures.join('\n')}`);
}

void test('no view and no notes sheet scrolls sideways on a phone (#2214)', noSidewaysScrollingOnAPhone);

// #2275: what the page shows when a routing wait times out, so a CI failure
// tells a shot list that never loaded (no rows) from a router that never
// started (no stored route) or an address that was not written.
const readRouteState = (): string => JSON.stringify({
    hash: location.hash,
    historyState: history.state as unknown,
    historyLength: history.length,
    storedRoute: sessionStorage.getItem('glp_route'),
    shotsView: document.getElementById('shots-view')?.style.display ?? null,
    analyticsView: document.getElementById('analytics-view')?.style.display ?? null,
    shotRows: document.querySelectorAll('[id^="wrapper-"]').length,
    activeRow: document.querySelector('.shot-wrapper.active')?.id ?? null,
    emptyState: document.getElementById('empty-state')?.style.display ?? null,
    shotList: (document.getElementById('shots')?.textContent ?? '').trim().slice(0, 120),
    machine: (document.getElementById('machineSwitcher') as HTMLSelectElement | null)?.value ?? null,
    openSheet: !!document.querySelector('#detailSheet .lib-sheet'),
});

// waitForFunction that fails with the page state above on a timeout.
async function waitOrReport(p: Page, ready: () => boolean, timeout: number, what: string): Promise<void> {
    try {
        await p.waitForFunction(ready, undefined, { timeout });
    } catch (err) {
        throw new Error(`${what}; page state: ${await p.evaluate(readRouteState)}`, { cause: err });
    }
}

// #2275: hash routes and the Back button in a real browser, in its own page so
// the shared page's history stays untouched. Back first closes the open notes
// sheet and keeps the shot, then returns to the view before it; a reload keeps
// that view.
void test('Back closes the notes sheet, then returns to the previous view, and a reload keeps it (#2275)', async () => {
    const p = await browser.newPage({ viewport: { width: 1400, height: 900 }, serviceWorkers: 'block' });
    await hideHolidayDecoration(p);
    await serveBootToken(p);
    try {
        await p.goto(baseUrl, { waitUntil: 'networkidle' });
        await applyOverrides(p);
        await closeSetupWizardIfOpen(p);
        // A cold boot in a new context can take long to load the shot list
        // (the phone test waits 60 s for it too, #2214). Routing starts after
        // the list; the address names the open shot once it has settled.
        await waitOrReport(p, () => document.querySelectorAll('[id^="wrapper-"]').length > 0, 60000, 'the fresh page did not render its shot list');
        await waitOrReport(p, () => location.hash.startsWith('#/shots/'), 10000, 'the address does not name the open shot after the shot list loaded');
        // A late setup wizard and the start-up popups (what's new, achievements;
        // each a detail sheet that Escape closes) would take the Back presses.
        await closeSetupWizardIfOpen(p);
        for (let i = 0; i < 3; i++) {
            await p.waitForTimeout(500);
            if (!(await p.locator('#detailSheet .lib-sheet').count())) break;
            await p.keyboard.press('Escape');
            await p.waitForSelector('#detailSheet .lib-sheet', { state: 'detached', timeout: 5000 });
        }

        // Real tab clicks, so the pushed entries carry a user gesture as in use.
        await openTopbarTab(p, '#btnAnalytics');
        await waitOrReport(p, () => location.hash === '#/analytics', 5000, 'opening Analytics did not write #/analytics');
        await openTopbarTab(p, '#btnShots');
        await waitOrReport(p, () => location.hash.startsWith('#/shots/'), 5000, 'opening Shots did not write #/shots/<id>');
        await p.locator('#shotNotesOpen').evaluate(el => { (el as HTMLElement).click(); });
        await p.waitForSelector('#detailSheet #shotNotesPanel');

        await p.evaluate(() => { history.back(); });
        await p.waitForSelector('#detailSheet #shotNotesPanel', { state: 'detached', timeout: 5000 });
        assert.ok((await p.evaluate(() => location.hash)).startsWith('#/shots/'), `Back with the notes sheet open left the shot: ${await p.evaluate(readRouteState)}`);
        assert.equal(await p.evaluate(() => document.getElementById('shots-view')?.style.display), 'flex');

        await p.evaluate(() => { history.back(); });
        await waitOrReport(p, () => document.getElementById('analytics-view')?.style.display === 'flex', 5000, 'the second Back did not return to Analytics');
        assert.equal(await p.evaluate(() => location.hash), '#/analytics');

        await p.reload({ waitUntil: 'networkidle' });
        await waitOrReport(p, () => document.getElementById('analytics-view')?.style.display === 'flex', 60000, 'the reload did not reopen Analytics');
    } finally {
        await p.close();
    }
});
/* eslint-enable no-undef */
