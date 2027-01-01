import { describe, it, expect, beforeAll, beforeEach, vi } from 'vitest';

// #2511: the electricity price field (Settings > Machines).
const prefs = vi.hoisted(() => new Map<string, unknown>());
vi.mock('../public-src/ui-prefs.js', () => ({
  getUiPref: (k: string) => prefs.get(k),
  setUiPref: vi.fn((k: string, v: unknown) => { prefs.set(k, v); }),
}));
const markOutOfRange = vi.hoisted(() => vi.fn(() => false));
vi.mock('../public-src/components/field-error.js', () => ({ clearFieldInvalid: vi.fn(), markOutOfRange }));

let mod: typeof import('../public-src/boot/energy-price.js');
let input: EventTarget & { value: string; validity: { badInput: boolean } };
let doc: { getElementById: (id: string) => unknown; activeElement: unknown };

beforeAll(async () => { mod = await import('../public-src/boot/energy-price.js'); });

beforeEach(() => {
  prefs.clear();
  markOutOfRange.mockReturnValue(false);
  input = Object.assign(new EventTarget(), { value: '', validity: { badInput: false } });
  doc = { getElementById: id => (id === 'settingsEnergyPrice' ? input : null), activeElement: null };
  Object.defineProperty(globalThis, 'document', { value: doc, configurable: true, writable: true });
});

function commit(value: string): void {
  input.value = value;
  input.dispatchEvent(new Event('change'));
}

describe('electricity price setting (#2511)', () => {
  it('shows the stored price, but never overwrites the field being edited', () => {
    prefs.set('energy_price_kwh', 0.29);
    mod.syncEnergyPriceSetting();
    expect(input.value).toBe('0.29');
    prefs.set('energy_price_kwh', 0.35);
    doc.activeElement = input;
    mod.syncEnergyPriceSetting();
    expect(input.value).toBe('0.29');
  });

  it('stores a price and removes it when the field is emptied', () => {
    mod.wireEnergyPriceSetting();
    commit('0.32');
    expect(prefs.get('energy_price_kwh')).toBe(0.32);
    commit('');
    expect(prefs.get('energy_price_kwh')).toBeNull();
  });

  it('keeps the stored price when the entry is out of range or no number', () => {
    prefs.set('energy_price_kwh', 0.29);
    mod.wireEnergyPriceSetting();
    markOutOfRange.mockReturnValue(true);
    commit('29');
    expect(prefs.get('energy_price_kwh')).toBe(0.29);
    markOutOfRange.mockReturnValue(false);
    input.validity.badInput = true;
    commit('');
    expect(prefs.get('energy_price_kwh')).toBe(0.29);
  });
});
