package shots

// BrewRatio reads a bean's "1:N" brew ratio, N above 0 (parseBrewRatioTarget,
// the one ratio parser): the score's ratio target and the profile draft's
// output weight (#2494).
func BrewRatio(s string) (float64, bool) {
	return parseBrewRatioTarget(s)
}

// IsBrewRatio reports whether s is a brew ratio the score reads as a bean's
// target, "1:N" with N above 0 (parseBrewRatioTarget). The bean API accepts
// exactly these, so a saved ratio is never ignored without a word (#2277).
func IsBrewRatio(s string) bool {
	_, ok := BrewRatio(s)
	return ok
}
