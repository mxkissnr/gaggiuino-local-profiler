// #2511: Settings > Machines > Electricity price. The value lives in the shared
// UI prefs (every device, every backup); Go reads it for the energy cost of a
// shot. An empty field removes it, then the machine's own price counts.
import { clearFieldInvalid, markOutOfRange } from '../components/field-error.js';
import { getUiPref, setUiPref } from '../ui-prefs.js';

const INPUT_ID = 'settingsEnergyPrice';
const ENERGY_PRICE_PREF = 'energy_price_kwh';

function _input(): HTMLInputElement | null {
  return document.getElementById(INPUT_ID) as HTMLInputElement | null;
}

/** Shows the stored price; also after a server load or a change elsewhere. */
export function syncEnergyPriceSetting(): void {
  const input = _input();
  if (!input || document.activeElement === input) return;
  const price = getUiPref<unknown>(ENERGY_PRICE_PREF);
  clearFieldInvalid(input);
  input.value = typeof price === 'number' ? String(price) : '';
}

/** Boot: fills the field and stores each committed change. */
export function wireEnergyPriceSetting(): void {
  syncEnergyPriceSetting();
  const input = _input();
  input?.addEventListener('change', () => {
    // badInput: text the browser refuses as a number reads as empty.
    if (input.validity.badInput || markOutOfRange([INPUT_ID])) return;
    setUiPref(ENERGY_PRICE_PREF, input.value.trim() === '' ? null : parseFloat(input.value));
  });
}
