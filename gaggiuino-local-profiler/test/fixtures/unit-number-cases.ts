// Fixture for test/unit-number-lint.test.ts (#2685). ESLint ignores this file as
// project code (see eslint.config.mts) but tsc still type-checks it, and the test
// lints it through ESLint with ignore disabled. Lines ending in "// rejected"
// must be reported by the rule; lines ending in "// accepted" must not.
declare const dose: number;
declare const has: boolean;
declare function esc(v: unknown): string;
declare function formatDecimal(v: number, decimals: number): string;
declare function localDecimal(v: number | string): string;
const shown = formatDecimal(dose, 1);
const raw = dose * 2;

export const a = `${dose} g`; // rejected
export const b = `${dose}g`; // rejected
export const c = `${dose.toFixed(1)} bar`; // rejected
export const d = `<b>${esc(dose)} ml</b>`; // rejected
export const e = `${raw} °C`; // rejected
export const f = `${has ? dose : localDecimal(dose)} kg`; // rejected
export const g = `${localDecimal(dose)} g → ${dose} g`; // rejected

export const h = `${formatDecimal(dose, 1)} g`; // accepted
export const i = `<b>${esc(localDecimal(dose))} €</b>`; // accepted
export const j = `${shown} g`; // accepted
export const k = `${Math.round(dose)} g`; // accepted
export const l = `${dose} grinders`; // accepted
export const m = `${dose} shots`; // accepted
