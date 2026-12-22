package library

import (
	"maps"
	"testing"
)

func TestResolveShotDefaults(t *testing.T) {
	lib := Library{
		Beans:       []Entity{{"id": int64(1), "name": "New name"}},
		Baskets:     []Entity{{"id": 5.0, "name": "18 g"}},
		PuckScreens: []Entity{},
	}
	for name, tc := range map[string]struct{ in, want map[string]any }{
		"renamed bean gets its current name": {
			map[string]any{"beanId": 1.0, "coffee": "Old name", "dose": 18.0},
			map[string]any{"beanId": 1.0, "coffee": "New name", "dose": 18.0},
		},
		"deleted bean is dropped": {
			map[string]any{"beanId": 2.0, "coffee": "Gone", "dose": 18.0},
			map[string]any{"beanId": nil, "coffee": nil, "dose": 18.0},
		},
		"name-only bean stays (#1960)": {
			map[string]any{"beanId": nil, "coffee": "Typed"},
			map[string]any{"beanId": nil, "coffee": "Typed"},
		},
		"deleted puck screen goes, basket stays": {
			map[string]any{"basketId": 5.0, "puckScreenId": 6.0},
			map[string]any{"basketId": 5.0, "puckScreenId": nil},
		},
	} {
		t.Run(name, func(t *testing.T) {
			ResolveShotDefaults(lib, tc.in)
			if !maps.Equal(tc.in, tc.want) {
				t.Errorf("got %v, want %v", tc.in, tc.want)
			}
		})
	}
}
