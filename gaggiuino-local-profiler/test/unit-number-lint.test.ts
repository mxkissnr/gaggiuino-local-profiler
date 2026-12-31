// #2685: proves the `unit-number` ESLint rule (eslint-rules/unit-number.mts) reports
// a raw number in front of a unit and accepts the shared formatters. It lints the
// fixture through the project's real eslint.config.mts.
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join, resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { ESLint } from 'eslint';

const here = dirname(fileURLToPath(import.meta.url));
const appRoot = resolve(here, '..');
const fixturePath = join(here, 'fixtures', 'unit-number-cases.ts');
const fixtureCode = readFileSync(fixturePath, 'utf8');

const REJECTED = '// rejected';
const ACCEPTED = '// accepted';
const RULE = 'local/unit-number';

describe('local/unit-number (#2685)', () => {
  // Type-aware linting loads the TS program, which is slower than the default
  // 5s vitest budget on a cold cache.
  it('reports raw numbers with a unit and accepts formatted ones', async () => {
    const eslint = new ESLint({ cwd: appRoot, ignore: false, flags: ['unstable_native_nodejs_ts_config'] });
    const results = await eslint.lintFiles([fixturePath]);
    const messages = results
      .flatMap((result) => result.messages)
      .filter((message) => message.ruleId === RULE);

    const ruleIdsByLine = new Map<number, string[]>();
    for (const message of messages) {
      const ruleIds = ruleIdsByLine.get(message.line) ?? [];
      ruleIds.push(message.ruleId ?? '');
      ruleIdsByLine.set(message.line, ruleIds);
    }

    let rejected = 0;
    let accepted = 0;
    fixtureCode.split('\n').forEach((text, index) => {
      const line = index + 1;
      const trimmed = text.trimEnd();
      if (trimmed.endsWith(REJECTED)) {
        rejected += 1;
        expect(ruleIdsByLine.get(line) ?? [], `line ${line}: ${trimmed}`).toEqual([RULE]);
      } else if (trimmed.endsWith(ACCEPTED)) {
        accepted += 1;
        expect(ruleIdsByLine.get(line) ?? [], `line ${line}: ${trimmed}`).toEqual([]);
      }
    });

    expect(rejected).toBeGreaterThan(0);
    expect(accepted).toBeGreaterThan(0);
  }, 60000);
});
