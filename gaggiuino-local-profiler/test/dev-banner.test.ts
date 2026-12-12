// #683: persistent yellow "UNSTABLE DEV BUILD" banner, shown only on the
// dev-channel image (driven by s.devBuild from GET /api/status).
import { describe, it, expect, beforeEach } from 'vitest';

const { showDevBuildBanner, reserveTopBannerSpace } = await import('../public-src/components/dev-banner.js');

// vitest's node environment has no browser globals; stub document through a
// loose view of globalThis (the same bridge test/helpers/fake-option-dom.ts
// uses), so the minimal fake below need not satisfy the full Document shape.
const g = globalThis as unknown as Record<string, unknown>;

interface FakeBannerElement {
  id: string;
  style: Record<string, string>;
  textContent: string;
  innerHTML: string;
  offsetHeight: number;
}

function makeFakeDocument() {
  const registry = new Map<string, FakeBannerElement>();
  const rootProps: Record<string, string> = {};
  const body = {
    style: {} as Record<string, string>,
    insertAdjacentElement: (_pos: string, el: FakeBannerElement) => { registry.set(el.id, el); },
  };
  const documentElement = {
    style: {
      setProperty: (key: string, value: string) => { rootProps[key] = value; },
      removeProperty: (key: string) => { delete rootProps[key]; },
    },
  };
  return {
    body,
    documentElement,
    rootProps,
    getElementById: (id: string): FakeBannerElement => registry.get(id)!,
    createElement: (): FakeBannerElement => ({ id: '', style: {}, textContent: '', innerHTML: '', offsetHeight: 34 }),
  };
}

describe('dev-build banner (#683)', () => {
  let doc: ReturnType<typeof makeFakeDocument>;

  beforeEach(() => {
    doc = makeFakeDocument();
    g.document = doc;
  });

  it('creates a banner with the expected warning text', () => {
    showDevBuildBanner();
    const banner = doc.getElementById('glpDevBanner');
    expect(banner).toBeDefined();
    // #811: the ⚠ text glyph is now the drawn warning icon, so the banner
    // is built with innerHTML. Assert on both parts rather than one string:
    // an icon that silently stops rendering should fail this test.
    expect(banner.innerHTML).toContain('UNSTABLE DEV BUILD');
    expect(banner.innerHTML).toContain('<svg');
    expect(banner.innerHTML).not.toContain('⚠');
  });

  it('uses a yellow background with black text', () => {
    showDevBuildBanner();
    const banner = doc.getElementById('glpDevBanner');
    expect(banner.style.background).toBe('#f5c518');
    expect(banner.style.color).toBe('#000');
  });

  it('is idempotent -- calling it twice does not create a second banner', () => {
    showDevBuildBanner();
    const first = doc.getElementById('glpDevBanner');
    showDevBuildBanner();
    expect(doc.getElementById('glpDevBanner')).toBe(first);
  });

  it('sits at the very top as the first banner', () => {
    showDevBuildBanner();
    expect(doc.getElementById('glpDevBanner').style.top).toBe('0px');
  });

  // Reported by the maintainer on GLP DEV: the banner sat on top of (not above) the
  // topbar/menus, hiding them entirely instead of just occupying its own
  // strip at the top of the page.
  it('pushes page content down by the banner height instead of overlaying it', () => {
    showDevBuildBanner();
    expect(doc.body.style.paddingTop).toBe('34px');
  });

  // #1372: fixed overlays (sheet backdrop, desktop sheet, flavour wheel) read
  // this variable so they start below the banner instead of under it.
  it('publishes the banner height as the --dev-banner-h CSS variable', () => {
    showDevBuildBanner();
    expect(doc.rootProps['--dev-banner-h']).toBe('34px');
  });

  it('reserves no space when no banner exists (real installs)', () => {
    reserveTopBannerSpace();
    expect(doc.body.style.paddingTop).toBe('');
    expect(doc.rootProps['--dev-banner-h']).toBeUndefined();
  });

  // #704 follow-up: shows which dev build is actually running, so it's
  // immediately visible from the banner alone (previously only in the
  // small version-badge suffix).
  it('appends the devBuild string to the banner text when given', () => {
    showDevBuildBanner('dev-20260809_0800');
    const banner = doc.getElementById('glpDevBanner');
    expect(banner.innerHTML).toContain('UNSTABLE DEV BUILD (dev-20260809_0800)');
    expect(banner.innerHTML).toContain('<svg');
  });
});
