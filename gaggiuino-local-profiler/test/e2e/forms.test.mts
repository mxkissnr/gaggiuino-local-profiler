// Form click tests (#2569). The unit tests call form code without a browser, so
// they cannot see a lost click, a prefill that comes from the wrong bean or a
// value that never reaches the server. Each test here drives one form with real
// input and then reads back from the API what was stored.
//
// Clicks hold the button like a finger does: `change` fires on press, and a
// form that rebuilds itself there loses the click (#2565).

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { chromium } from 'playwright';
import type { Browser, Page } from 'playwright';
import path from 'node:path';
import { appRoot, bootServer, seed, stopServer } from '../../scripts/e2e-harness.mts';

const PRESS_MS = 120;
const BEAN_ONE = 'E2E Bean One';
const BEAN_TWO = 'E2E Bean Two';
const GRINDER_ONE = 'E2E Grinder One';
const GRINDER_TWO = 'E2E Grinder Two';

type Row = Record<string, unknown> & { id: number; name: string };
interface Library { beans: Row[]; recipes: Row[] }

let browser: Browser;
let page: Page;
let baseUrl = '';
let token = '';

async function api<T>(path: string, body?: unknown): Promise<T> {
    const headers = { 'Content-Type': 'application/json', 'X-GLP-Token': token };
    const r = await fetch(`${baseUrl}/${path}`, body === undefined ? { headers } : { method: 'POST', headers, body: JSON.stringify(body) });
    assert.ok(r.ok, `${path}: HTTP ${r.status}`);
    return (await r.json()) as T;
}

before(async () => {
    baseUrl = await bootServer();
    await seed(baseUrl);
    token = ((await (await fetch(`${baseUrl}/api/token`)).json()) as { apiToken: string }).apiToken;
    await api('api/library/grinder', { name: GRINDER_ONE });
    await api('api/library/grinder', { name: GRINDER_TWO });
    for (const [name, grinder, grindSetting] of [[BEAN_ONE, GRINDER_ONE, '8.5'], [BEAN_TWO, GRINDER_TWO, '21']]) {
        const bean = await api<Row>('api/library/bean', { name, stock_g: 250 });
        await api(`api/library/bean/${bean.id}/known-grind`, { grinder, grindSetting });
    }

    browser = await chromium.launch();
    const context = await browser.newContext({ viewport: { width: 1400, height: 900 }, serviceWorkers: 'block' });
    context.setDefaultTimeout(10000);
    // Every page load starts from the same settings, whatever a test chose before.
    await context.addInitScript(() => {
        localStorage.clear();
        localStorage.setItem('glp_lang', 'en');
        localStorage.setItem('glp_holiday_decoration', 'off');
    });
    // GET /api/token answers only 10 times a minute.
    await context.route('**/api/token', route => route.fulfill({ json: { apiToken: token } }));
    // A choice that reached the server, such as the machine, would open the next test with it.
    await context.route('**/api/ui-prefs', route => (route.request().method() === 'GET' ? route.continue() : route.fulfill({ json: {} })));
    page = await context.newPage();
});

after(async () => {
    await browser?.close();
    stopServer();
});

/* eslint-disable no-undef -- the callbacks run in the page */
async function open(mode: string): Promise<void> {
    await page.goto(baseUrl, { waitUntil: 'networkidle' });
    await page.addStyleTag({ content: '#glpUpdateBanner{display:none!important}' });
    await page.evaluate(m => { (window as unknown as { switchMode(m: string): void }).switchMode(m); }, mode);
}

const press = (selector: string): Promise<void> => page.locator(selector).click({ delay: PRESS_MS });

async function waitForValue(selector: string, value: string): Promise<void> {
    await page.waitForFunction(([s, v]) => {
        const el = document.querySelector<HTMLInputElement | HTMLSelectElement>(s!);
        const text = el instanceof HTMLSelectElement ? el.selectedOptions[0]?.text : el?.value;
        return text === v;
    }, [selector, value]).catch(async () => {
        const now = await page.locator(selector).evaluate(el => (el as HTMLInputElement).value);
        assert.fail(`${selector} is "${now}", want "${value}"`);
    });
}
/* eslint-enable no-undef */

async function eventually<T>(read: () => Promise<T>, ok: (value: T) => boolean, what: string): Promise<T> {
    let value = await read();
    for (let i = 0; i < 40 && !ok(value); i++) {
        await new Promise(resolve => setTimeout(resolve, 200));
        value = await read();
    }
    assert.ok(ok(value), `${what}: ${JSON.stringify(value)}`);
    return value;
}

void test('bean form: names a wrong value at its field and stores the corrected one', async () => {
    await open('library');
    await press('#beanAddTrigger');
    await page.fill('#beanFormName', 'E2E Bean Three');
    await press('#beanFormMore > summary');
    await page.fill('#beanFormBrewTemp', '150');
    await press('#saveBeanNoBagBtn');
    await page.waitForSelector('#beanFormBrewTempError');
    assert.ok(!(await api<Library>('api/library')).beans.some(b => b.name === 'E2E Bean Three'), 'a bean with a wrong value was stored');

    await page.fill('#beanFormBrewTemp', '93.5');
    await press('#saveBeanNoBagBtn');
    const { beans } = await eventually(() => api<Library>('api/library'), l => l.beans.some(b => b.name === 'E2E Bean Three'), 'the bean was not stored');
    assert.equal(beans.find(b => b.name === 'E2E Bean Three')?.['brewTempC'], 93.5);
});

void test('recipe form: stores what was typed', async () => {
    await open('library');
    await press('#libTabRecipes');
    await press('#recipeAddTrigger');
    await page.fill('#recipeFormName', 'E2E Recipe');
    await page.fill('#recipeFormDose', '18.5');
    await page.fill('#recipeFormYield', '40');
    await press('#saveRecipeBtn');
    const { recipes } = await eventually(() => api<Library>('api/library'), l => l.recipes.some(r => r.name === 'E2E Recipe'), 'the recipe was not stored');
    const recipe = recipes.find(r => r.name === 'E2E Recipe');
    assert.equal(recipe?.['targetDose_g'], 18.5);
    assert.equal(recipe?.['targetYield_g'], 40);
});

void test('shot notes: another bean brings its own grinder and setting, and they are stored', async () => {
    const { shots } = await api<{ shots: { id: number }[] }>('api/shots?limit=1');
    const id = shots[0]!.id;
    await open('shots');
    await press('#shotNotesOpen');
    for (const [bean, grinder, setting] of [[BEAN_ONE, GRINDER_ONE, '8.5'], [BEAN_TWO, GRINDER_TWO, '21']] as const) {
        await page.selectOption('#annCoffee', { label: bean });
        await waitForValue('#annGrinder', grinder);
        await waitForValue('#annGrindSetting', setting);
    }
    await eventually(
        () => api<{ annotation?: Record<string, unknown> }>(`api/shots/${id}`),
        s => s.annotation?.['coffee'] === BEAN_TWO && s.annotation['grinder'] === GRINDER_TWO && s.annotation['grindSetting'] === '21',
        'the notes were not stored',
    );
});

void test('live setup: another bean replaces the grinder and setting of the one before', async () => {
    await open('live');
    await press('[data-action="live-setup-open"][data-field="lsBean"]');
    for (const [bean, grinder, setting] of [[BEAN_ONE, GRINDER_ONE, '8.5'], [BEAN_TWO, GRINDER_TWO, '21']] as const) {
        await page.selectOption('#lsBean', { label: bean });
        await waitForValue('#lsGrinder', grinder);
        await waitForValue('#lsGrindSetting', setting);
    }
});

void test('guided dial-in: opens with the bean of the page and its grinder', async () => {
    await open('dialin');
    await page.selectOption('#dialinBeanSelect', { label: BEAN_TWO });
    await press('#startDialinWizardBtn');
    await waitForValue('#dwBean', BEAN_TWO);
    await waitForValue('#dwGrinder', GRINDER_TWO);
    await waitForValue('#dwStartGrind', '21');
});

void test('GaggiMate profile editor: the click after an edit counts', async () => {
    await open('library');
    await page.selectOption('#machineSwitcher', { label: 'GaggiMate Sim' });
    await press('#libTabProfiles');
    await press('#profileAddTrigger');
    const phases = page.locator('#gmEditorBody [data-action="gm-select-phase"]');
    const duration = page.locator('#gmEditorBody [data-action="gm-std-duration"]');
    const count = await phases.count();
    await duration.fill('9');
    await press('#gmEditorBody [data-action="gm-add-phase"]');
    await eventually(() => phases.count(), n => n === count + 1, `one click must add one phase to ${count}`);
    await phases.first().click({ delay: PRESS_MS });
    await waitForValue('#gmEditorBody [data-action="gm-std-duration"]', '9');
});

void test('shot photo: an upload appears next to the score at once', async () => {
    await open('shots');
    await press('#shotNotesOpen');
    await page.setInputFiles('#annPhotoInput', path.join(appRoot, 'icon.png'));
    await press('.crop-editor-apply');
    await page.waitForSelector('#shotHeroPhoto.has-photo', { state: 'attached' });
});

void test('guest kiosk: clicking again during a slow answer places one order', async () => {
    await page.goto(`${baseUrl}/kiosk.html`, { waitUntil: 'networkidle' });
    await page.fill('#nameInput', 'E2E Guest');
    await press('#nameNext');
    await press('.drink >> nth=0');
    await page.route('**/api/orders', async route => {
        if (route.request().method() === 'POST') await new Promise(resolve => setTimeout(resolve, 1000));
        await route.continue();
    });
    await press('#placeOrder');
    // Picking a drink draws the button again, which used to unlock it (#2565).
    await press('.drink >> nth=0');
    await page.locator('#placeOrder').click({ force: true });
    await page.waitForSelector('#thanksHeading:has-text("E2E Guest")');
    const orders = await api<{ customer: string }[]>('api/orders');
    assert.equal(orders.filter(o => o.customer === 'E2E Guest').length, 1);
});
