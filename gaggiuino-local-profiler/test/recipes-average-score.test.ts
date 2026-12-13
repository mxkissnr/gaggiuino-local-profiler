import { describe, it, expect, beforeEach } from 'vitest';

// #2485: the recipe card's shot count and average score come from the server
// (GET /api/library), not from the shots the browser happens to have loaded.
// renderRecipeList() is the only place that badge is built; it writes into
// #recipeListUI, faked here.

const g = globalThis as unknown as Record<string, unknown>;
g.localStorage ??= { getItem: () => null, setItem: () => {} };
g.navigator ??= { language: 'en-US' };

interface FakeEl { innerHTML: string }
let target: FakeEl = { innerHTML: '' };
g.document = {
  getElementById: (id: string): FakeEl | null => (id === 'recipeListUI' ? target : null),
};

const { S } = await import('../public-src/state/index.js');
const { renderRecipeList } = await import('../public-src/views/library/recipes.js');

describe('recipe shot count and average come from the server (#2485)', () => {
  beforeEach(() => {
    target = { innerHTML: '' };
    S.shots = [];
    S.coffeeLibrary = {
      beans: [], grinders: [],
      recipes: [{ id: 7, name: 'Test Recipe', shotCount: 3, avgScore: 7 }],
    };
  });

  it('renders the server count and average', () => {
    renderRecipeList();

    expect(target.innerHTML).toContain('3 Shots');
    expect(target.innerHTML).toContain('Ø 7.0');
  });

  it('ignores the loaded shot list', () => {
    S.coffeeLibrary.recipes = [{ id: 7, name: 'Test Recipe', shotCount: 1, avgScore: null }];
    S.shots = [
      { id: 1, timestamp: 1, score: 8, annotation: { recipeId: 7 } },
      { id: 2, timestamp: 2, score: 6, annotation: { recipeId: 7 } },
    ];

    renderRecipeList();

    expect(target.innerHTML).toContain('1 Shot');
    expect(target.innerHTML).not.toContain('Ø');
  });

  it('shows no badge without linked shots', () => {
    S.coffeeLibrary.recipes = [{ id: 7, name: 'Test Recipe', shotCount: 0, avgScore: null }];

    renderRecipeList();

    expect(target.innerHTML).not.toContain('lib-recipe-shots');
  });
});
