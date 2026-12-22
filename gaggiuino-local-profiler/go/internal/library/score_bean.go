package library

import (
	"encoding/json"
	"strings"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// This file holds the shared shot→bean resolution the server-side scorer and
// the achievement checks both use. It used to live in internal/achievements,
// but internal/shots cannot import internal/library (library imports shots),
// so the one implementation lives here and shots receives it through an
// injected bean source — see shots.SetBeanSource. Moving it out of
// achievements also means the badge checks and the score agree by
// construction instead of by copy.

// ResolveBeanForShot resolves a shot's bean, nil when its annotation matches
// no library bean.
func ResolveBeanForShot(shot shots.Shot, beans []Entity) Entity {
	ann := shot.Annotation()
	return FindAnnotatedBean(beans, ann.BeanID, ann.Coffee)
}

// FindAnnotatedBean finds the bean an annotation or one part of a mix names:
// by id first, else by its name, ignoring case.
func FindAnnotatedBean(beans []Entity, id int64, coffee string) Entity {
	if id != 0 {
		for _, b := range beans {
			if bid, ok := beanRefID(b["id"]); ok && bid == id {
				return b
			}
		}
	}
	if coffee == "" {
		return nil
	}
	key := strings.ToLower(coffee)
	for _, b := range beans {
		name, _ := b["name"].(string)
		if strings.ToLower(name) == key {
			return b
		}
	}
	return nil
}

// ScoreBean resolves shot's library bean (beanId-first, coffee-name
// fallback) and converts its brewTempC/brewRatio targets into the subset of
// fields shots.CalcShotScoreDetail scores against (#450). A nil result means
// "no bean resolved" — the caller then scores against the generic bands. A
// resolved bean with no targets still yields a non-nil *shots.Bean with nil/
// empty fields, exactly as the achievement checks did before the move.
func ScoreBean(shot shots.Shot, beans []Entity) *shots.Bean {
	resolved := ResolveBeanForShot(shot, beans)
	if resolved == nil {
		return nil
	}
	b := shots.Bean{}
	if id, ok := beanRefID(resolved["id"]); ok {
		b.ID = id
	}
	if t, ok := scoreBeanFloat(resolved["brewTempC"]); ok && t > 0 {
		b.BrewTempC = &t
	}
	if r, _ := resolved["brewRatio"].(string); r != "" {
		b.BrewRatio = r
	}
	return &b
}

// beanRefID reads a bean id: the int64 a handler sets in memory, the float64
// encoding/json produces, or a json.Number.
func beanRefID(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	}
	return 0, false
}

// scoreBeanFloat mirrors the achievements asFloat64 bean-target conversion
// used before the move: any JSON numeric type, but never a string (a numeric
// string such as "93" is not a temperature here — that would silently change
// which beans get a target).
func scoreBeanFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}
