import { describe, it, expect, beforeEach, vi } from 'vitest';
import { installBootStubs } from './helpers/boot-stub-dom.js';

// #2699: the API token is in the page only while the eye button is pressed.
const g = globalThis as unknown as Record<string, unknown>;
const copied: string[] = [];
g.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
vi.stubGlobal('navigator', { language: 'en-US', clipboard: { writeText: (v: string) => { copied.push(v); return Promise.resolve(); } } });

interface FakeEl { textContent: string; innerHTML: string; style: { display: string }; attrs: Record<string, string>; setAttribute(k: string, v: string): void }
const els = new Map<string, FakeEl>();
function fakeEl(): FakeEl {
  const attrs: Record<string, string> = {};
  return { textContent: '', innerHTML: '', style: { display: '' }, attrs, setAttribute: (k, v) => { attrs[k] = v; } };
}
const el = (id: string): FakeEl => els.get(id)!;

installBootStubs();
const { S } = await import('../public-src/state/index.js');
const { renderApiTokenCard, toggleApiToken, hideApiToken, copyApiToken } = await import('../public-src/components/api-token-card.js');
const { closeSettingsPage, showSettingsPage } = await import('../public-src/boot/settings-page.js');

const TOKEN = 'secret-token-123';
const inPage = (): boolean => [...els.values()].some(e => JSON.stringify([e.textContent, e.innerHTML, e.attrs]).includes(TOKEN));

beforeEach(() => {
  els.clear();
  for (const id of ['apiTokenCard', 'apiTokenValue', 'apiTokenRow', 'apiTokenShowBtn', 'apiTokenPortClosedNotice']) els.set(id, fakeEl());
  const page = { hidden: false };
  const view = { dataset: {}, querySelector: () => page, querySelectorAll: () => [] };
  g.document = { getElementById: (id: string) => (id === 'settings-view' ? view : els.get(id) ?? null), querySelector: () => null, querySelectorAll: () => [], addEventListener: () => {} };
  copied.length = 0;
  S.glpToken = TOKEN;
  hideApiToken();
  renderApiTokenCard();
});

describe('API token card (#2699)', () => {
  it('hides the token behind a fixed number of dots', () => {
    const dots = el('apiTokenValue').textContent;
    expect(dots).toMatch(/^•+$/);
    expect(inPage()).toBe(false);
    S.glpToken = 'x';
    renderApiTokenCard();
    expect(el('apiTokenValue').textContent).toBe(dots);
  });

  it('shows and hides the token with the eye button', () => {
    toggleApiToken();
    expect(el('apiTokenValue').textContent).toBe(TOKEN);
    expect(el('apiTokenShowBtn').attrs['aria-pressed']).toBe('true');
    toggleApiToken();
    expect(inPage()).toBe(false);
    expect(el('apiTokenShowBtn').attrs['aria-pressed']).toBe('false');
  });

  it('hides the token when the settings page is changed or closed', () => {
    for (const leave of [() => showSettingsPage('appearance'), closeSettingsPage]) {
      toggleApiToken();
      expect(inPage()).toBe(true);
      leave();
      expect(inPage()).toBe(false);
    }
  });

  it('copies the real token while it is hidden', () => {
    copyApiToken();
    expect(copied).toEqual([TOKEN]);
    expect(inPage()).toBe(false);
  });

  it('keeps the notice for a closed API port', () => {
    S.glpToken = '';
    S.apiPortExposed = false;
    renderApiTokenCard();
    expect(el('apiTokenRow').style.display).toBe('none');
    expect(el('apiTokenPortClosedNotice').style.display).toBe('');
  });
});
