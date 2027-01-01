import { describe, it, expect, beforeEach } from 'vitest';
import { installFakeOptionDom } from './helpers/fake-option-dom.js';
import type { FakeOption, FakeSelect } from './helpers/fake-option-dom.js';

// Same module-load stubbing as annotation-basket-puckscreen-save.test.ts —
// annotation.ts imports state/index.ts, which reads localStorage/navigator at
// module load time.
const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator    ??= { language: 'en-US' };

const { S } = await import('../public-src/state/index.js');
const { _renderBeanSelect } = await import('../public-src/views/shots/annotation.js');

// fake-option-dom types each select's captured options as unknown[]; narrow
// them back to the FakeOption instances the render path actually created.
const optionsOf = (select: FakeSelect): FakeOption[] => (select.options ?? []) as FakeOption[];

// installFakeOptionDom() returns a Record, so with noUncheckedIndexedAccess a
// looked-up id is possibly-undefined. The helper always installs the ids it is
// given, so make a miss fail loudly instead of asserting.
function at(selects: Record<string, FakeSelect>, id: string): FakeSelect {
  const el = selects[id];
  if (el === undefined) throw new Error(`fake select #${id} was not installed`);
  return el;
}

let selectEl: FakeSelect;

beforeEach(() => {
  selectEl = at(installFakeOptionDom(['annCoffee']), 'annCoffee');
});

// The single option _renderBeanSelect() marked selected (#946: option
// objects now, not an HTML string).
function selectedOption(): FakeOption {
  return optionsOf(selectEl).find(o => o.selected)!;
}

describe('_renderBeanSelect — match by beanId, not just name (#654/#668 review)', () => {
  it('selects by beanId even when the given name is stale (bean renamed since)', () => {
    S.coffeeLibrary = { beans: [{ id: 7, name: 'Kenya AA (renamed)' }] } as unknown as typeof S.coffeeLibrary;
    _renderBeanSelect('Kenya AA', 7); // "Kenya AA" no longer matches any current bean name
    const opt = selectedOption();
    expect(opt.value).toBe('Kenya AA (renamed)');
    expect(opt.dataset.beanId).toBe(7);
  });

  it('falls back to matching by name when no beanId is given', () => {
    S.coffeeLibrary = { beans: [{ id: 7, name: 'Kenya AA' }] } as unknown as typeof S.coffeeLibrary;
    _renderBeanSelect('Kenya AA', null);
    const opt = selectedOption();
    expect(opt.value).toBe('Kenya AA');
    expect(opt.dataset.beanId).toBe(7);
  });

  it('falls back to matching by name when the given beanId no longer resolves (deleted bean)', () => {
    S.coffeeLibrary = { beans: [{ id: 7, name: 'Kenya AA' }] } as unknown as typeof S.coffeeLibrary;
    _renderBeanSelect('Kenya AA', 999);
    expect(selectedOption().value).toBe('Kenya AA');
  });

  it('a fully unmatched stale name/id combination keeps the free-text option, with no data-bean-id (#456 preserved)', () => {
    S.coffeeLibrary = { beans: [{ id: 7, name: 'Kenya AA' }] } as unknown as typeof S.coffeeLibrary;
    _renderBeanSelect('Deleted Bean', 999);
    const opt = selectedOption();
    expect(opt.value).toBe('Deleted Bean');
    expect(opt.dataset.beanId).toBeUndefined();
  });

  it('marks only the bean with the given id when two beans share a name', () => {
    S.coffeeLibrary = { beans: [{ id: 7, name: 'House' }, { id: 8, name: 'House' }] } as unknown as typeof S.coffeeLibrary;
    _renderBeanSelect('House', 7);
    expect(optionsOf(selectEl).filter(o => o.selected).map(o => o.dataset.beanId)).toEqual([7]);
    _renderBeanSelect('House', 8);
    expect(optionsOf(selectEl).filter(o => o.selected).map(o => o.dataset.beanId)).toEqual([8]);
  });
});
