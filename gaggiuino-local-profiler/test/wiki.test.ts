import { describe, it, expect } from 'vitest';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { resolve } from 'node:path';
import de from '../public-src/i18n/de.js';
import en from '../public-src/i18n/en.js';

// #2646: docs/wiki/ is the source of the GitHub wiki. These checks fail when a
// change to the app leaves the pages behind: a renamed button, a removed
// option, a moved heading. They cannot tell whether a sentence is true.
const appDir = resolve(import.meta.dirname, '..');
const repoDir = resolve(appDir, '..');
const wikiDir = resolve(repoDir, 'docs/wiki');
const read = (file: string): string => readFileSync(file, 'utf8');

const pages = new Map(readdirSync(wikiDir)
    .filter(f => f.endsWith('.md') && f !== 'README.md')
    .map(f => [f.slice(0, -3), read(resolve(wikiDir, f))]));
const isGerman = (page: string): boolean => page.endsWith('-de');

const headings = (text: string): { level: number; text: string }[] =>
    [...text.replace(/^```.*?^```/gms, '').matchAll(/^(#+) (.+)$/gm)]
        .map(m => ({ level: m[1]!.length, text: m[2]! }));

// GitHub's heading anchors: link text only, lower case, no punctuation, every
// space becomes a hyphen, repeated headings get -1, -2, …
function anchors(text: string): Set<string> {
    const seen = new Map<string, number>();
    return new Set(headings(text).map(h => {
        const slug = h.text.replace(/\[([^\]]*)\]\([^)]*\)/g, '$1').toLowerCase()
            .replace(/[^\p{L}\p{N}\p{M}_\- ]/gu, '').trim().replace(/ /g, '-');
        const n = seen.get(slug) ?? 0;
        seen.set(slug, n + 1);
        return n ? `${slug}-${n}` : slug;
    }));
}

const REPO_URL = 'https://github.com/mxkissnr/gaggiuino-local-profiler/';

function brokenLink(page: string, target: string): boolean {
    if (target.startsWith(`${REPO_URL}blob/main/`)) {
        const [path = '', anchor] = target.slice(`${REPO_URL}blob/main/`.length).split('#');
        const file = resolve(repoDir, path);
        return !existsSync(file) || (anchor !== undefined && !anchors(read(file)).has(anchor));
    }
    if (target.startsWith('http')) return false;
    if (target.startsWith('images/')) {
        return !existsSync(resolve(appDir, 'docs/screenshots', target.slice('images/'.length)));
    }
    const [name, anchor] = target.split('#');
    const text = pages.get(name || page);
    return text === undefined || (anchor !== undefined && !anchors(text).has(anchor));
}

// Bold text that names something outside GLP's own texts.
const OTHER_NAMES = new Set([
    'English', 'Deutsch', 'Gaggiuino Local Profiler', 'Gaggiuino', 'GaggiMate',
    // Home Assistant
    'Apps', 'App Store', '⋮', 'Repositories', 'Open Web UI', 'Web-Oberfläche öffnen', 'Log', 'Protokoll',
]);

const labels = (translations: object): Set<string> => new Set(Object.values(translations)
    .filter((v): v is string => typeof v === 'string')
    .map(v => v.replace(/<svg.*?<\/svg>/gs, '').trim()));

describe('wiki pages (docs/wiki)', () => {
    it('exist in English and German with the same heading levels', () => {
        const problems = [...pages.keys()].filter(page => {
            const twin = pages.get(isGerman(page) ? page.slice(0, -3) : `${page}-de`);
            const levels = (text: string): string => headings(text).map(h => h.level).join();
            return twin === undefined || levels(twin) !== levels(pages.get(page)!);
        });
        expect(pages.size).toBeGreaterThan(0);
        expect(problems).toEqual([]);
    });

    it('link only to pages, headings, images and files that exist', () => {
        const broken = [...pages].flatMap(([page, text]) => [...text.matchAll(/\]\(([^)\s]+)\)/g)]
            .map(m => m[1]!).filter(target => brokenLink(page, target)).map(target => `${page}: ${target}`));
        expect(broken).toEqual([]);
    });

    it('name buttons, tabs and settings as the app does', () => {
        const known = { de: labels(de), en: labels(en) };
        const unknown = [...pages].flatMap(([page, text]) => [...text.matchAll(/\*\*([^*\n]+)\*\*(:?)/g)]
            // A lead-in or a whole sentence in bold is not a name.
            .filter(m => !/[:.?]$/.test(m[1]!) && !m[2])
            .flatMap(m => m[1]!.split(' → '))
            .filter(name => !OTHER_NAMES.has(name) && !known[isGerman(page) ? 'de' : 'en'].has(name))
            .map(name => `${page}: ${name}`));
        expect(unknown).toEqual([]);
    });

    it('list exactly the options of the app', () => {
        const schema = read(resolve(appDir, 'config.yaml')).split(/^schema:$/m)[1]!.split(/^\S/m)[0]!;
        const options = [...schema.matchAll(/^ {2}(\w+):/gm)].map(m => m[1]).sort();
        expect(options.length).toBeGreaterThan(0);
        for (const page of ['Configuration', 'Configuration-de']) {
            const listed = [...pages.get(page)!.matchAll(/^\| `(\w+)` \|/gm)].map(m => m[1]).sort();
            expect(listed, page).toEqual(options);
        }
    });
});
