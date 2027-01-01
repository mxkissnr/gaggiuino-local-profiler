package shots

// maxBrewRatio is the profile editor's own limit for a ratio (#2548).
const maxBrewRatio = 30

// BrewRatio reads a bean's "1:N" brew ratio, N above 0 and up to maxBrewRatio
// (parseBrewRatioTarget, the one ratio parser): the profile draft's output
// weight (#2494). The score reads a stored ratio without the upper limit.
func BrewRatio(s string) (float64, bool) {
	n, ok := parseBrewRatioTarget(s)
	if !ok || n > maxBrewRatio {
		return 0, false
	}
	return n, true
}

// IsBrewRatio reports whether s is a brew ratio the score reads as a bean's
// target, "1:N" with N above 0 and up to maxBrewRatio. The bean API accepts
// exactly these, so a saved ratio is never ignored without a word (#2277).
func IsBrewRatio(s string) bool {
	_, ok := BrewRatio(s)
	return ok
}
