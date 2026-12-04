package shots

// IsBrewRatio reports whether s is a brew ratio the score reads as a bean's
// target, "1:N" with N above 0 (parseBrewRatioTarget). The bean API accepts
// exactly these, so a saved ratio is never ignored without a word (#2277).
func IsBrewRatio(s string) bool {
	v, ok := parseBrewRatioTarget(s)
	return ok && v > 0
}
