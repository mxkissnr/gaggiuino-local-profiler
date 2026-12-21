package achievements

import (
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// The badge takes the price per gram from the bag in use at the shot: beans
// carry no weight of their own.
func TestPriceLowUsesTheBagInUse(t *testing.T) {
	var check func(*Context) bool
	for _, b := range badges() {
		if b.ID == "price_low" {
			check = b.Check
		}
	}
	bag := func(openedAt int64, price, grams any) library.Entity {
		return library.Entity{"id": openedAt, "openedAt": openedAt, "price_eur": price, "stock_g": grams}
	}
	cases := []struct {
		name      string
		beanPrice any
		bags      []any
		want      bool
	}{
		{"cheap bag", nil, []any{bag(1000, 15.0, 1000.0)}, true},
		{"expensive bag", nil, []any{bag(1000, 15.0, 250.0)}, false},
		{"bean price for a bag without one", 15.0, []any{bag(1000, nil, 1000.0)}, true},
		{"cheap bag opened after the shot", nil, []any{bag(1000, 15.0, 250.0), bag(9_000_000, 15.0, 1000.0)}, false},
		{"bag without a weight", nil, []any{bag(1000, 1.0, nil)}, false},
		{"no bag", 1.0, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := check(&Context{
				Shots: []shots.Shot{{"id": int64(1), "timestamp": int64(5000), "annotation": map[string]any{"coffee": "Alpha", "dose": 18.0}}},
				Beans: []library.Entity{{"id": int64(1), "name": "Alpha", "price_eur": tc.beanPrice, "bags": tc.bags}},
			})
			if got != tc.want {
				t.Errorf("price_low = %v, want %v", got, tc.want)
			}
		})
	}
}
