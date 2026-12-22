// #2567: requests to the backend belong in public-src/api/. Lints snippets as if
// they were project files, through the real eslint.config.mts.
import { resolve } from 'node:path';
import { expect, it } from 'vitest';
import { ESLint } from 'eslint';

const appRoot = resolve(import.meta.dirname, '..');

it('rejects backend requests outside public-src/api/', async () => {
  const eslint = new ESLint({ cwd: appRoot, flags: ['unstable_native_nodejs_ts_config'] });
  const violations = async (file: string, code: string): Promise<number> => {
    const [result] = await eslint.lintText(code, { filePath: resolve(appRoot, 'public-src', file) });
    return result!.messages.filter(m => m.ruleId?.startsWith('no-restricted-')).length;
  };
  const id = 7;
  for (const code of [
    "import { apiFetch } from './api/transport.js';",
    "import { apiFetchJson } from './api/fetch.js';",
    "void fetch('api/shots');",
    `void window.fetch(\`api/shots/\${${id}}\`);`,
  ]) {
    expect(await violations('kiosk.ts', code), code).toBe(1);
  }
  for (const code of [
    "import { initToken } from './api/transport.js';",
    "void fetch('countries-110m.json');",
  ]) {
    expect(await violations('kiosk.ts', code), code).toBe(0);
  }
  expect(await violations('api/shots.ts', "void fetch('api/shots');")).toBe(0);
}, 60000);
