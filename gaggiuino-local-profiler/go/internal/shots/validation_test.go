package shots

import (
	"strings"
	"testing"
)

func hasIssue(issues []ValidationIssue, path string) bool {
	for _, i := range issues {
		if i.Path == path {
			return true
		}
	}
	return false
}

func TestValidateAnnotation_ValidFullPayload(t *testing.T) {
	body := map[string]any{
		"coffee":          "Some Bean",
		"grindSetting":    "12",
		"notes":           "tasty",
		"drinkType":       nil, // explicit null must be accepted (nullable)
		"milkType":        float64(1700000000123),
		"rating":          float64(5),
		"score":           float64(87.5),
		"recipeId":        float64(42),
		"beanId":          float64(1),
		"beanBagId":       nil,
		"frozenPortionId": nil,
		"basketId":        float64(2),
		"puckScreenId":    float64(3),
		// passthrough field score.js reads but the schema never declares —
		// must not produce an issue.
		"dose": float64(18.5),
		"tds":  float64(9.2),
	}
	if issues := ValidateAnnotation(body); len(issues) != 0 {
		t.Errorf("expected no issues, got %+v", issues)
	}
}

func TestValidateAnnotation_EmptyBodyIsValid(t *testing.T) {
	// Every annotationSchema field is .optional() — an empty object must
	// validate cleanly (a shot can be annotated with nothing at all).
	if issues := ValidateAnnotation(map[string]any{}); len(issues) != 0 {
		t.Errorf("expected no issues for an empty body, got %+v", issues)
	}
}

func TestValidateAnnotation_RatingOutOfRange(t *testing.T) {
	for _, v := range []float64{0, 6, -1} {
		issues := ValidateAnnotation(map[string]any{"rating": v})
		if !hasIssue(issues, "rating") {
			t.Errorf("rating=%v: expected a rating issue, got %+v", v, issues)
		}
	}
}

func TestValidateAnnotation_WrongTypes(t *testing.T) {
	cases := []struct {
		name string
		body map[string]any
		path string
	}{
		{"coffee not a string", map[string]any{"coffee": float64(5)}, "coffee"},
		{"beanId not an integer", map[string]any{"beanId": float64(1.5)}, "beanId"},
		{"beanId not a number", map[string]any{"beanId": "1"}, "beanId"},
		{"rating null but not nullable-violating (should pass)", map[string]any{"rating": nil}, ""},
		{"notes too long", map[string]any{"notes": stringOfLen(2001)}, "notes"},
		{"coffee too long", map[string]any{"coffee": stringOfLen(201)}, "coffee"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			issues := ValidateAnnotation(c.body)
			if c.path == "" {
				if len(issues) != 0 {
					t.Errorf("expected no issues, got %+v", issues)
				}
				return
			}
			if !hasIssue(issues, c.path) {
				t.Errorf("expected an issue on %q, got %+v", c.path, issues)
			}
		})
	}
}

func TestValidateAnnotation_NonNullableRejectsNull(t *testing.T) {
	// coffee/grindSetting/notes are optional but NOT nullable in the Zod
	// schema (no .nullable()) — an explicit null must fail, unlike an
	// absent key.
	issues := ValidateAnnotation(map[string]any{"coffee": nil})
	if !hasIssue(issues, "coffee") {
		t.Errorf("expected explicit null on non-nullable coffee to fail, got %+v", issues)
	}
}

// #1620: length limits count characters, not bytes. "ü" is two bytes in
// UTF-8, so a byte count rejected a 200-umlaut coffee name at half its limit.
func TestValidateLengthLimitsCountCharacters(t *testing.T) {
	cases := []struct {
		name     string
		validate func(map[string]any) []ValidationIssue
		key      string
		max      int
	}{
		{"annotation coffee", ValidateAnnotation, "coffee", 200},
		{"annotation grindSetting", ValidateAnnotation, "grindSetting", 50},
		{"annotation notes", ValidateAnnotation, "notes", 2000},
		{"annotation drinkType", ValidateAnnotation, "drinkType", 50},
		{"defaults coffee", ValidateShotDefaults, "coffee", 200},
		{"defaults drinkType", ValidateShotDefaults, "drinkType", 50},
		{"defaults grinder", ValidateShotDefaults, "grinder", 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			atLimit := strings.Repeat("ü", tc.max)
			if issues := tc.validate(map[string]any{tc.key: atLimit}); hasIssue(issues, tc.key) {
				t.Errorf("%d umlauts (%d bytes) should fit a %d-character limit, got %+v", tc.max, len(atLimit), tc.max, issues)
			}
			if issues := tc.validate(map[string]any{tc.key: atLimit + "ö"}); !hasIssue(issues, tc.key) {
				t.Errorf("%d umlauts should exceed a %d-character limit", tc.max+1, tc.max)
			}
		})
	}
}

func TestValidateShotDefaults_Valid(t *testing.T) {
	body := map[string]any{
		"drinkType":    "espresso",
		"coffee":       nil,
		"beanId":       float64(7),
		"basketId":     nil,
		"puckScreenId": nil,
		"grinder":      "Niche Zero",
		"dose":         float64(18),
	}
	if issues := ValidateShotDefaults(body); len(issues) != 0 {
		t.Errorf("expected no issues, got %+v", issues)
	}
}

func TestValidateShotDefaults_DoseMustBePositive(t *testing.T) {
	for _, v := range []float64{0, -1} {
		issues := ValidateShotDefaults(map[string]any{"dose": v})
		if !hasIssue(issues, "dose") {
			t.Errorf("dose=%v: expected a dose issue, got %+v", v, issues)
		}
	}
}

func TestValidateShotDefaults_DoseNullIsFine(t *testing.T) {
	if issues := ValidateShotDefaults(map[string]any{"dose": nil}); len(issues) != 0 {
		t.Errorf("expected null dose to be valid (nullable), got %+v", issues)
	}
}

func stringOfLen(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = 'x'
	}
	return string(b)
}

func TestValidateAnnotation_DoseAndTDSRange(t *testing.T) {
	for _, tc := range []struct {
		key string
		v   any
		ok  bool
	}{
		{"dose", 0.0, true}, {"dose", 100.0, true}, {"dose", "18.5", true}, {"dose", "", true}, {"dose", nil, true},
		{"dose", -3.0, false}, {"dose", 150.0, false}, {"dose", "18,5", false}, {"dose", true, false}, {"dose", "NaN", false},
		{"tds", 30.0, true}, {"tds", 40.0, false},
		{"grinder", strings.Repeat("ü", 200), true}, {"grinder", strings.Repeat("ü", 201), false}, {"grinder", nil, true},
		{"roastDate", "2026-01-02", true}, {"roastDate", "2026-01-02T00:00", false}, {"roastDate", nil, true},
	} {
		if got := !hasIssue(ValidateAnnotation(map[string]any{tc.key: tc.v}), tc.key); got != tc.ok {
			t.Errorf("%s=%v accepted = %v, want %v", tc.key, tc.v, got, tc.ok)
		}
	}
	if !hasIssue(ValidateShotDefaults(map[string]any{"dose": 101.0}), "dose") {
		t.Error("shot defaults accept a dose of 101 g")
	}
	ann := map[string]any{"dose": "18,5", "tds": 9.0, "notes": "keep", "roastDate": "2026-01-02T00:00"}
	DropUnusableFields(ann)
	_, hasDate := ann["roastDate"]
	if _, has := ann["dose"]; has || hasDate || ann["tds"] != 9.0 || ann["notes"] != "keep" {
		t.Errorf("after DropUnusableFields: %v", ann)
	}
}
