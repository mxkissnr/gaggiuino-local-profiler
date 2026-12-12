// The shot score itself is computed only by the Go backend (#2310; see
// go/internal/shots score tests and the score-parity golden fixture). This
// file pins the one shared helper that outlived the TypeScript scorer.
import { describe, it, expect } from 'vitest';
import { parseBrewRatio } from '../public-src/utils.js';

// #1622: the profile-suggestion and dial-in-wizard copies of the ratio parser
// disagreed with this one (which reads like Go's parseBrewRatioTarget). They
// now delegate here; pin the inputs where they used to differ so a future
// "cleanup" cannot silently change the chosen behaviour.
describe('parseBrewRatio (#1622 single parser)', () => {
    it('parses the canonical 1:<number> forms', () => {
        expect(parseBrewRatio('1:2')).toBe(2);
        expect(parseBrewRatio('1 : 2.5')).toBe(2.5);
        expect(parseBrewRatio(' 1:2 ')).toBe(2);
        expect(parseBrewRatio('1:2.50')).toBe(2.5);
    });

    it('accepts a zero right-hand side, unlike the removed copies', () => {
        expect(parseBrewRatio('1:0')).toBe(0);    // old copies: null / 2
        expect(parseBrewRatio('1:0.0')).toBe(0);  // old copies: null / 2
        expect(parseBrewRatio('1:00')).toBe(0);   // old copies: null / 2
    });

    it('rejects malformed numbers the old permissive regex accepted', () => {
        expect(parseBrewRatio('1:2.')).toBeNull();     // old copies: 2
        expect(parseBrewRatio('1:.5')).toBeNull();     // old copies: 0.5
        expect(parseBrewRatio('1:5.')).toBeNull();     // old copies: 5
        expect(parseBrewRatio('1:2.5.6')).toBeNull();  // old copies: 2.5
        expect(parseBrewRatio('1:2..3')).toBeNull();   // old copies: 2
    });

    it('rejects anything that is not 1:<number>', () => {
        for (const bad of ['', 'not a ratio', '2:1', '1:', 'ratio 1:2', '1,2']) {
            expect(parseBrewRatio(bad)).toBeNull();
        }
        expect(parseBrewRatio(undefined)).toBeNull();
        expect(parseBrewRatio(null)).toBeNull();
        expect(parseBrewRatio(2.5)).toBeNull();
    });
});
