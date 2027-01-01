// #807: surfacing the "expose_api_port is off and this session isn't
// Ingress" state where it is actually noticed (in-view notice + app-wide
// banner), instead of only in the Settings API-token card (#803).
//
// The module graph under test touches localStorage/navigator at import time
// (state/index.ts) and document/sessionStorage at call time, so the browser
// globals are stubbed the same way test/api-token-client-storage.test.ts and
// test/dev-banner.test.ts already do under vitest's node environment.
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

// vitest's node environment has no browser globals; stub them through a loose
// view of globalThis (the same bridge test/helpers/fake-option-dom.ts uses).
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
g.navigator ??= { language: 'en-US' };

const _session = new Map<string, string>();
g.sessionStorage = {
  getItem: (k: string) => (_session.has(k) ? _session.get(k) : null),
  setItem: (k: string, v: string) => _session.set(k, String(v)),
  removeItem: (k: string) => _session.delete(k),
};

const { S } = await import('../public-src/state/index.js');
const { isApiPortBlocked } = await import('../public-src/api/transport.js');
const { apiPortClosedHtml, updateApiPortClosedBanner, tokenRateLimitedHtml, reloadPage } =
  await import('../public-src/components/api-port-notice.js');
const transport = await import('../public-src/api/transport.js');
const { updateMachineBanner } = await import('../public-src/components/onboarding.js');
const { showDevBuildBanner } = await import('../public-src/components/dev-banner.js');
const { checkForUpdate } = await import('../public-src/components/update-check.js');

// The DOM stand-in the banner component builds against: only the members the
// component and these tests touch.
interface FakeNode {
  id?: string;
  style: Record<string, unknown>;
  textContent: string;
  dataset: Record<string, unknown>;
  offsetHeight: number;
  children: FakeNode[];
  _listeners: Record<string, () => void>;
  append: (...kids: FakeNode[]) => void;
  addEventListener: (ev: string, fn: () => void) => void;
  remove: () => void;
}

interface FakeDocument {
  body: { style: Record<string, unknown>; insertAdjacentElement: (position: string, el: FakeNode) => void };
  documentElement: { style: { vars: Record<string, string>; setProperty: (k: string, v: string) => void; removeProperty: (k: string) => void } };
  getElementById: (id: string) => FakeNode | undefined;
  createElement: () => FakeNode;
}

function makeFakeDocument(): FakeDocument {
  const registry = new Map<string, FakeNode>();
  const body = {
    style: {},
    insertAdjacentElement: (_pos: string, el: FakeNode) => { registry.set(el.id as string, el); },
  };
  const vars: Record<string, string> = {};
  return {
    body,
    documentElement: { style: {
      vars,
      setProperty: (k, v) => { vars[k] = v; },
      removeProperty: k => { delete vars[k]; },
    } },
    getElementById: id => registry.get(id),
    createElement: () => {
      const el: FakeNode = {
        style: {}, textContent: '', dataset: {}, offsetHeight: 34, children: [],
        _listeners: {},
        append: (...kids) => { el.children.push(...kids); },
        addEventListener: (ev, fn) => { el._listeners[ev] = fn; },
        remove: () => { registry.delete(el.id as string); },
      };
      return el;
    },
  };
}

let doc: FakeDocument;

beforeEach(() => {
  _session.clear();
  doc = makeFakeDocument();
  g.document = doc;
  S.glpToken = '';
  S.apiPortExposed = true;
});

describe('isApiPortBlocked() (#807)', () => {
  it('is true for a 401 when the port is closed and the session has no token', () => {
    S.apiPortExposed = false;
    expect(isApiPortBlocked(401)).toBe(true);
    expect(isApiPortBlocked(403)).toBe(true);
  });

  it('is false while expose_api_port is on — the default, so a real 401 stays a real 401', () => {
    expect(isApiPortBlocked(401)).toBe(false);
  });

  it('is false for an Ingress session, which holds a token even with the port closed', () => {
    S.apiPortExposed = false;
    S.glpToken = 'ingress-session-token';
    expect(isApiPortBlocked(401)).toBe(false);
  });

  it('does not claim unrelated failures (500, 404) as port-closed', () => {
    S.apiPortExposed = false;
    expect(isApiPortBlocked(500)).toBe(false);
    expect(isApiPortBlocked(404)).toBe(false);
  });

  it('answers the plain session question when no status is passed', () => {
    S.apiPortExposed = false;
    expect(isApiPortBlocked()).toBe(true);
    S.apiPortExposed = true;
    expect(isApiPortBlocked()).toBe(false);
  });
});

describe('in-view notice (#807)', () => {
  it('explains the state and offers a jump to Settings instead of a bare status code', () => {
    const html = apiPortClosedHtml();
    expect(html).toContain('expose_api_port');
    expect(html).toContain('Ingress');
    expect(html).toContain('data-action="goto-settings"');
    expect(html).not.toContain('HTTP 401');
  });
});

describe('token rate-limited notice (#2396)', () => {
  it('explains the refused token instead of a bare status code', () => {
    S.currentLang = 'en';
    const html = tokenRateLimitedHtml();
    expect(html).toContain('Too many requests');
    expect(html).toContain('reload the page');
    expect(html).not.toContain('HTTP 401');
    expect(html).not.toContain('expose_api_port');
    expect(html).not.toContain('goto-settings');
  });

  it('offers a reload button wired to the reload-page action', () => {
    S.currentLang = 'en';
    const html = tokenRateLimitedHtml();
    expect(html).toContain('data-action="reload-page"');
    expect(html).toContain('type="button"');
    expect(html).toContain('↻ Reload');
  });

  it('reloadPage() reloads the page', () => {
    const reload = vi.fn();
    const g2 = globalThis as unknown as Record<string, unknown>;
    const prev = g2.location;
    g2.location = { reload };
    try {
      reloadPage();
    } finally {
      g2.location = prev;
    }
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('routes the reload-page action to reloadPage() in the click delegation', () => {
    const src = readFileSync(
      fileURLToPath(new URL('../public-src/boot/delegation.ts', import.meta.url)),
      'utf8',
    );
    expect(src).toContain("case 'reload-page':        reloadPage(); break;");
    expect(src).toContain("import { reloadPage } from '../components/api-port-notice.js';");
  });
});

describe('app-wide banner (#807)', () => {
  it('appears once the status poll reports the port closed for a token-less session', () => {
    S.apiPortExposed = false;
    updateApiPortClosedBanner();
    const banner = doc.getElementById('glpApiPortClosedBanner');
    expect(banner).toBeDefined();
    expect(banner?.children.some(c => c.dataset.action === 'goto-settings')).toBe(true);
    expect(banner?.children[0]?.textContent).toContain('expose_api_port');
  });

  it('is not shown in the default (port exposed) state', () => {
    updateApiPortClosedBanner();
    expect(doc.getElementById('glpApiPortClosedBanner')).toBeUndefined();
  });

  it('removes itself again once the option is turned back on and a token arrives', () => {
    S.apiPortExposed = false;
    updateApiPortClosedBanner();
    expect(doc.getElementById('glpApiPortClosedBanner')).toBeDefined();

    S.apiPortExposed = true;
    S.glpToken = 'token-after-reenable';
    updateApiPortClosedBanner();
    expect(doc.getElementById('glpApiPortClosedBanner')).toBeUndefined();
  });

  it('stays dismissed for the rest of the session, across further status polls', () => {
    S.apiPortExposed = false;
    updateApiPortClosedBanner();
    // Without these two guards the optional chaining used to swallow a banner
    // that never rendered or a missing close button, so the dismissal could
    // "pass" without ever having been clicked.
    const banner = doc.getElementById('glpApiPortClosedBanner');
    expect(banner).toBeDefined();
    const closeBtn = banner!.children[banner!.children.length - 1];
    expect(closeBtn).toBeDefined();
    expect(closeBtn!._listeners.click).toBeTypeOf('function');
    closeBtn!._listeners.click!();

    expect(doc.getElementById('glpApiPortClosedBanner')).toBeUndefined();
    updateApiPortClosedBanner();
    expect(doc.getElementById('glpApiPortClosedBanner')).toBeUndefined();
  });

  it('pushes the app down while shown instead of covering the topbar (#2456)', () => {
    S.apiPortExposed = false;
    updateApiPortClosedBanner();
    expect(doc.body.style.paddingTop).toBe('34px');
    expect(doc.documentElement.style.vars['--dev-banner-h']).toBe('34px');

    S.apiPortExposed = true;
    S.glpToken = 'token-after-reenable';
    updateApiPortClosedBanner();
    expect(doc.body.style.paddingTop).toBe('');
    expect(doc.documentElement.style.vars['--dev-banner-h']).toBeUndefined();
  });

  it('does not stack duplicates across repeated polls', () => {
    S.apiPortExposed = false;
    updateApiPortClosedBanner();
    const first = doc.getElementById('glpApiPortClosedBanner');
    updateApiPortClosedBanner();
    expect(doc.getElementById('glpApiPortClosedBanner')).toBe(first);
  });
});

// #2475: every app banner pushes the app down and sits below the ones above
// it, so none covers the topbar.
describe('app banners stack above the topbar (#2475)', () => {
  beforeEach(() => { S.shots = []; S.allShotsLoaded = true; });

  it('waits for the shot list before it shows the machine-unreachable banner (#2623)', () => {
    S.allShotsLoaded = false;
    updateMachineBanner({ machineReachable: false, machineHostname: 'gaggia.local' });
    expect(doc.getElementById('glpOnboardingBanner')).toBeUndefined();
    S.allShotsLoaded = true;
    updateMachineBanner();
    expect(doc.getElementById('glpOnboardingBanner')).toBeDefined();
    doc.getElementById('glpOnboardingBanner')!.remove();
  });

  it('pushes the app down while the machine-unreachable banner is shown and not after it is dismissed', () => {
    updateMachineBanner({ machineReachable: false, machineHostname: 'gaggia.local' });
    const banner = doc.getElementById('glpOnboardingBanner');
    expect(banner).toBeDefined();
    expect(banner!.style.top).toBe('0px');
    expect(doc.body.style.paddingTop).toBe('34px');
    banner!.children[banner!.children.length - 1]!._listeners.click!();
    expect(doc.getElementById('glpOnboardingBanner')).toBeUndefined();
    expect(doc.body.style.paddingTop).toBe('');
  });

  it('stacks every banner below the ones above it and sums their heights', () => {
    showDevBuildBanner();
    updateMachineBanner({ machineReachable: false, machineHostname: 'gaggia.local' });
    S.apiPortExposed = false;
    updateApiPortClosedBanner();
    expect(doc.getElementById('glpOnboardingBanner')!.style.top).toBe('34px');
    expect(doc.getElementById('glpApiPortClosedBanner')!.style.top).toBe('68px');
    expect(doc.body.style.paddingTop).toBe('102px');
    const onboarding = doc.getElementById('glpOnboardingBanner')!;
    onboarding.children[onboarding.children.length - 1]!._listeners.click!();
    expect(doc.getElementById('glpApiPortClosedBanner')!.style.top).toBe('34px');
    expect(doc.body.style.paddingTop).toBe('68px');
  });

  it('pushes the app down while the update banner is shown and not after it is closed', async () => {
    const spy = vi.spyOn(transport, 'apiFetch').mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ update_available: true, current: '3.11.0', latest: '3.12.0', release_url: 'https://example.com/r' }),
    } as unknown as Response);
    await checkForUpdate();
    spy.mockRestore();
    const banner = doc.getElementById('glpUpdateBanner');
    expect(banner).toBeDefined();
    expect(doc.body.style.paddingTop).toBe('34px');
    banner!.children[banner!.children.length - 1]!._listeners.click!();
    expect(doc.body.style.paddingTop).toBe('');
  });
});
