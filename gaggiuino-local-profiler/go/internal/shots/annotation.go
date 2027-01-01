package shots

import (
	"math"
	"slices"
	"strconv"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/jsnum"
)

// Annotation is the typed view of a stored annotation: the one place that
// decides how each value is read (#2571). A missing, null or unusable value
// reads as the zero value, so no reader has to check the JSON type again.
//
// It is read-only. The stored form stays a JSON object, because an annotation
// may carry keys this version does not know, and a write must keep them.
type Annotation struct {
	Coffee       string
	Grinder      string
	GrindSetting string // a number stored by an old client reads as its text
	Notes        string
	DrinkType    string
	Machine      string
	TasteTag     string // "" for a tag this version does not know

	BeanID          int64
	GrinderID       int64
	MilkType        int64
	FrozenPortionID int64
	BasketID        int64
	PuckScreenID    int64

	Dose   float64 // grams; a number stored as text counts as well
	Yield  float64 // grams, for a shot without a scale curve
	TDS    float64
	Rating int // 1 to 5, 0 for none

	BeanAgeDays *int
	Mix         []BeanMixPart // two or more parts, or nil
}

// Annotation reads the shot's annotation.
func (s Shot) Annotation() Annotation {
	m, _ := s["annotation"].(map[string]any)
	return ReadAnnotation(m)
}

// ReadAnnotation reads a decoded annotation object; nil gives the zero value.
func ReadAnnotation(m map[string]any) Annotation {
	if len(m) == 0 {
		return Annotation{}
	}
	a := Annotation{
		Coffee:       annotationStr(m, "coffee"),
		Grinder:      annotationStr(m, "grinder"),
		GrindSetting: annotationStr(m, "grindSetting"),
		Notes:        annotationStr(m, "notes"),
		DrinkType:    annotationStr(m, "drinkType"),
		Machine:      annotationStr(m, "machine"),

		BeanID:          annotationID(m["beanId"]),
		GrinderID:       annotationID(m["grinderId"]),
		MilkType:        annotationID(m["milkType"]),
		FrozenPortionID: annotationID(m["frozenPortionId"]),
		BasketID:        annotationID(m["basketId"]),
		PuckScreenID:    annotationID(m["puckScreenId"]),

		Dose:  annotationAmount(m["dose"]),
		Yield: annotationAmount(m["totalWeight"]),
		TDS:   annotationAmount(m["tds"]),
		Mix:   beanMixParts(m["beanMix"]),
	}
	if a.Yield == 0 {
		a.Yield = annotationAmount(m["yield"])
	}
	if n, ok := toFloat(m["grindSetting"]); ok {
		a.GrindSetting = strconv.FormatFloat(n, 'f', -1, 64)
	}
	if tag := annotationStr(m, "tasteTag"); slices.Contains(tasteTags, tag) {
		a.TasteTag = tag
	}
	if n, ok := toFloat(m["rating"]); ok && n >= 1 && n <= 5 && n == math.Trunc(n) {
		a.Rating = int(n)
	}
	if n, ok := toFloat(m["beanAgeDays"]); ok && n >= 0 && n <= math.MaxInt32 && n == math.Trunc(n) {
		days := int(n)
		a.BeanAgeDays = &days
	}
	return a
}

// NamesBean reports whether the annotation names a bean at all.
func (a Annotation) NamesBean() bool {
	return a.Coffee != "" || a.BeanID != 0 || a.IsMix()
}

// annotationStr reads ann[key] as a string, or "" if absent/not a string.
func annotationStr(ann map[string]any, key string) string {
	v, _ := ann[key].(string)
	return v
}

// annotationID reads a library id: a positive whole number, else 0.
func annotationID(v any) int64 {
	f, ok := toFloat(v)
	if !ok || f <= 0 || f != math.Trunc(f) || f >= math.MaxInt64 {
		return 0
	}
	return int64(f)
}

// annotationAmount reads a positive amount, else 0. Clients may store a number
// as text ("18.3"), which the validation accepts.
func annotationAmount(v any) float64 {
	f, ok := toFloat(v)
	if !ok {
		f, ok = jsnum.ParseFloat(v)
	}
	if !ok || !(f > 0) || math.IsInf(f, 0) {
		return 0
	}
	return f
}
