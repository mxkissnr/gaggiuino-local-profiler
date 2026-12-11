import { describe, it, expect } from 'vitest';
import { join, resolve } from 'node:path';
import { contentTypeFor, resolveRequestPath, chartFitProblem, chartSettled, isDesignedMissUrl, isDesignedMissConsoleError } from '../scripts/demo-smoke.mts';

// Part of #1193 (S4): the pure helpers behind scripts/demo-smoke.mts. The
// smoke test itself serves demo-dist/ and drives Chromium, so only the two
// helpers that decide what the server reads and how it labels it get unit
// coverage here; the full run is exercised by the deploy workflow.

describe('demo-smoke contentTypeFor (#1193)', () => {
    it('maps the demo asset extensions to their media types', () => {
        expect(contentTypeFor('index.html')).toBe('text/html; charset=utf-8');
        expect(contentTypeFor('assets/index-abc123.js')).toBe('text/javascript; charset=utf-8');
        expect(contentTypeFor('style.css')).toBe('text/css; charset=utf-8');
        expect(contentTypeFor('fixtures/manifest.json')).toBe('application/json; charset=utf-8');
        expect(contentTypeFor('icon.svg')).toBe('image/svg+xml');
        expect(contentTypeFor('photo.png')).toBe('image/png');
        expect(contentTypeFor('photo.webp')).toBe('image/webp');
        expect(contentTypeFor('figtree-400-latin.woff2')).toBe('font/woff2');
    });

    it('matches the extension case-insensitively', () => {
        expect(contentTypeFor('SHOT.PNG')).toBe('image/png');
        expect(contentTypeFor('Index.HTML')).toBe('text/html; charset=utf-8');
    });

    it('falls back to the generic binary type for an unknown extension', () => {
        expect(contentTypeFor('archive.tar')).toBe('application/octet-stream');
        expect(contentTypeFor('LICENSE')).toBe('application/octet-stream');
    });
});

describe('demo-smoke resolveRequestPath (#1193)', () => {
    const root = resolve('/tmp/demo-dist');

    it('resolves a nested path under the root', () => {
        expect(resolveRequestPath(root, '/assets/index-abc123.js')).toBe(
            join(root, 'assets', 'index-abc123.js'),
        );
    });

    it('resolves the bare root to the root directory itself', () => {
        expect(resolveRequestPath(root, '/')).toBe(root);
    });

    it('treats a missing leading slash as relative to the root', () => {
        expect(resolveRequestPath(root, 'index.html')).toBe(join(root, 'index.html'));
    });

    it('strips a query string and a hash', () => {
        expect(resolveRequestPath(root, '/index.html?cache=1#top')).toBe(join(root, 'index.html'));
    });

    it('decodes percent-encoded names', () => {
        expect(resolveRequestPath(root, '/a%20b/c%2Bd.js')).toBe(join(root, 'a b', 'c+d.js'));
    });

    it('refuses a .. traversal', () => {
        expect(resolveRequestPath(root, '/../../etc/passwd')).toBeNull();
        expect(resolveRequestPath(root, '/assets/../../../secret')).toBeNull();
    });

    it('refuses an encoded .. traversal', () => {
        expect(resolveRequestPath(root, '/%2e%2e/%2e%2e/etc/passwd')).toBeNull();
    });

    it('keeps an absolute path inside the root instead of escaping it', () => {
        expect(resolveRequestPath(root, '/etc/passwd')).toBe(join(root, 'etc', 'passwd'));
    });

    it('refuses malformed percent-encoding', () => {
        expect(resolveRequestPath(root, '/%zz')).toBeNull();
    });

    it('refuses a null byte', () => {
        expect(resolveRequestPath(root, '/index%00.html')).toBeNull();
    });
});

// #2097: the desktop smoke pass compares the shot canvas with its container.
describe('demo-smoke chartFitProblem (#2097)', () => {
    it('accepts a chart that matches its container', () => {
        expect(chartFitProblem('after a wider window', { container: 945, canvas: 945 })).toBeNull();
    });

    it('accepts a sub-pixel difference', () => {
        expect(chartFitProblem('after a wider window', { container: 945, canvas: 945.6 })).toBeNull();
    });

    it('names the step and both widths when the chart is too narrow', () => {
        const problem = chartFitProblem('after a wider window', { container: 945, canvas: 625 });
        expect(problem).toContain('625');
        expect(problem).toContain('945');
        expect(problem).toContain('after a wider window');
    });

    it('reports a chart wider than its container', () => {
        const problem = chartFitProblem('after the list folds', { container: 1035, canvas: 1200 });
        expect(problem).not.toBeNull();
        expect(problem).toContain('1200');
        expect(problem).toContain('1035');
    });
});

// #2175: the fit check only trusts a reading taken once the layout settled.
describe('demo-smoke chartSettled (#2175)', () => {
    it('is not settled while the list still slides, even when the widths match', () => {
        expect(chartSettled({ container: 614, canvas: 614, sidebarAnimating: true })).toBe(false);
    });

    it('is settled once the list stopped and the chart fits', () => {
        expect(chartSettled({ container: 614, canvas: 614.4, sidebarAnimating: false })).toBe(true);
    });

    it('is not settled while the chart is wider than its container', () => {
        expect(chartSettled({ container: 614, canvas: 616, sidebarAnimating: false })).toBe(false);
    });
});

// #2388: the demo answers no fixture for the freshness query on purpose, so
// the smoke run has to let that one miss through — and nothing else.
describe('demo-smoke designed freshness miss (#2388)', () => {
    const url = 'http://127.0.0.1:42041/gaggiuino-local-profiler/api/library/freshness?bean=7&days=17';

    it('recognises the freshness query with and without a query string', () => {
        expect(isDesignedMissUrl(url)).toBe(true);
        expect(isDesignedMissUrl('http://127.0.0.1:1/gaggiuino-local-profiler/api/library/freshness')).toBe(true);
    });

    it('leaves every other request alone', () => {
        expect(isDesignedMissUrl('http://127.0.0.1:1/gaggiuino-local-profiler/api/library?lang=en')).toBe(false);
        expect(isDesignedMissUrl('http://127.0.0.1:1/gaggiuino-local-profiler/api/library/freshness-report')).toBe(false);
    });

    it('blames the console 404 on the miss that just happened', () => {
        const line = 'Failed to load resource: the server responded with a status of 404 ()';
        expect(isDesignedMissConsoleError('', line, true)).toBe(true);
        expect(isDesignedMissConsoleError(url, line, false)).toBe(true);
    });

    it('still reports a 404 nothing explains', () => {
        const line = 'Failed to load resource: the server responded with a status of 404 ()';
        expect(isDesignedMissConsoleError('', line, false)).toBe(false);
        expect(isDesignedMissConsoleError('http://127.0.0.1:1/app.js', line, true)).toBe(false);
    });

    it('lets the worker\'s own warning about the freshness miss through', () => {
        expect(isDesignedMissUrl('[glp-demo] no fixture for GET /api/library/freshness?bean=7&days=17')).toBe(true);
        expect(isDesignedMissUrl('[glp-demo] no fixture for GET /api/shots/9')).toBe(false);
    });

    it('does not excuse anything but a 404 load failure', () => {
        expect(isDesignedMissConsoleError('', 'Uncaught TypeError: x is undefined', true)).toBe(false);
        expect(isDesignedMissConsoleError('', 'Failed to load resource: the server responded with a status of 500 ()', true)).toBe(false);
    });
});
