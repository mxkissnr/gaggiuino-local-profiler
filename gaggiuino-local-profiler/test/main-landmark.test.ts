// #2299: the app has one main landmark. It is the same element with the same
// id as before (the dev and demo banners move it by id); only the tag changed.
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const here = dirname(fileURLToPath(import.meta.url));
const indexHtml = readFileSync(join(here, '..', 'public-src', 'index.html'), 'utf8');

const count = (text: string, part: string): number => text.split(part).length - 1;

describe('main landmark (#2299)', () => {
  it('wraps the page in one main element with the id main', () => {
    expect(count(indexHtml, '<main id="main">')).toBe(1);
    expect(count(indexHtml, '</main><!-- /main -->')).toBe(1);
    expect(indexHtml.match(/<main[\s>]/g)?.length).toBe(1);
    expect(indexHtml).not.toContain('<div id="main">');
  });

  it('keeps every view inside the main element and the editors after it', () => {
    const open = indexHtml.indexOf('<main id="main">');
    const close = indexHtml.indexOf('</main><!-- /main -->');
    for (const id of ['chart-area', 'live-view', 'analytics-view', 'dialin-view', 'library-view', 'maintenance-view', 'achievements-view', 'orders-view', 'settings-view']) {
      const at = indexHtml.indexOf(`id="${id}"`);
      expect(at > open && at < close, id).toBe(true);
    }
    expect(indexHtml.indexOf('id="profileEditorModal"')).toBeGreaterThan(close);
  });
});
