package shots

import (
	"encoding/json"
	"math"
	"testing"
)

func TestShotEnergyOfCounterDelta(t *testing.T) {
	shot := Shot{"glpEnergy": map[string]any{
		"startWh": 20461.0,
		"endWh":   20466.48,
		"startAt": int64(1797000000000),
		"endAt":   int64(1797000030000),
		"powerWh": 5.3149,
	}}
	got, ok := ShotEnergyOf(shot)
	if !ok {
		t.Fatalf("ShotEnergyOf = false, want true")
	}
	if got.Wh != 5.48 {
		t.Fatalf("Wh = %v, want 5.48", got.Wh)
	}
	if got.WindowS != 30 {
		t.Fatalf("WindowS = %v, want 30", got.WindowS)
	}
	if got.PowerWh == nil || *got.PowerWh != 5.31 {
		t.Fatalf("PowerWh = %v, want 5.31", got.PowerWh)
	}
}

func TestShotEnergyOfAfterJSONRoundTrip(t *testing.T) {
	raw := map[string]any{
		"startWh": 20461.0,
		"endWh":   20466.48,
		"startAt": int64(1797000000000),
		"endAt":   int64(1797000027450),
		"powerWh": 5.3149,
	}
	b, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got, ok := ShotEnergyOf(Shot{"glpEnergy": decoded})
	if !ok {
		t.Fatalf("ShotEnergyOf = false, want true")
	}
	if got.Wh != 5.48 {
		t.Fatalf("Wh = %v, want 5.48", got.Wh)
	}
	if got.WindowS != 27.5 {
		t.Fatalf("WindowS = %v, want 27.5", got.WindowS)
	}
}

func TestShotEnergyOfMissingOrBroken(t *testing.T) {
	cases := []struct {
		name string
		shot Shot
	}{
		{"no key", Shot{"timestamp": int64(1000)}},
		{"not a map", Shot{"glpEnergy": "20461"}},
		{"missing endWh", Shot{"glpEnergy": map[string]any{
			"startWh": 20461.0, "startAt": int64(1797000000000), "endAt": int64(1797000030000),
		}}},
		{"string startWh", Shot{"glpEnergy": map[string]any{
			"startWh": "20461", "endWh": 20466.48, "startAt": int64(1797000000000), "endAt": int64(1797000030000),
		}}},
		{"endWh below startWh", Shot{"glpEnergy": map[string]any{
			"startWh": 20461.0, "endWh": 20400.0, "startAt": int64(1797000000000), "endAt": int64(1797000030000),
		}}},
		{"endAt before startAt", Shot{"glpEnergy": map[string]any{
			"startWh": 20461.0, "endWh": 20466.48, "startAt": int64(1797000030000), "endAt": int64(1797000000000),
		}}},
	}
	for _, tc := range cases {
		if _, ok := ShotEnergyOf(tc.shot); ok {
			t.Errorf("%s: ShotEnergyOf = true, want false", tc.name)
		}
	}
}

func TestShotEnergyOfWithoutPower(t *testing.T) {
	without := Shot{"glpEnergy": map[string]any{
		"startWh": 20461.0, "endWh": 20466.48, "startAt": int64(1797000000000), "endAt": int64(1797000030000),
	}}
	got, ok := ShotEnergyOf(without)
	if !ok {
		t.Fatalf("no powerWh: ShotEnergyOf = false, want true")
	}
	if got.PowerWh != nil {
		t.Fatalf("no powerWh: PowerWh = %v, want nil", *got.PowerWh)
	}
	negative := Shot{"glpEnergy": map[string]any{
		"startWh": 20461.0, "endWh": 20466.48, "startAt": int64(1797000000000), "endAt": int64(1797000030000), "powerWh": -1.0,
	}}
	got, ok = ShotEnergyOf(negative)
	if !ok {
		t.Fatalf("negative powerWh: ShotEnergyOf = false, want true")
	}
	if got.PowerWh != nil {
		t.Fatalf("negative powerWh: PowerWh = %v, want nil", *got.PowerWh)
	}
}

// TestEnergyCostPrice (#2511): the user's price wins over the machine's, an
// unusable price counts as none, and no price or no energy gives no cost.
func TestEnergyCostPrice(t *testing.T) {
	t.Cleanup(func() { SetEnergyPriceSource(nil) })
	shot := func(price any) Shot {
		e := map[string]any{"startWh": 100.0, "endWh": 110.0, "startAt": 1000.0, "endAt": 31000.0}
		if price != nil {
			e["pricePerKwh"] = price
		}
		return Shot{"glpEnergy": e}
	}
	user := func(v float64, ok bool) func() (float64, bool) {
		return func() (float64, bool) { return v, ok }
	}
	for _, tc := range []struct {
		name   string
		source func() (float64, bool)
		shot   Shot
		want   float64
		ok     bool
	}{
		{"machine price", nil, shot(0.3), 0.003, true},
		{"user price wins", user(0.4, true), shot(0.3), 0.004, true},
		{"user price unset", user(0, false), shot(0.3), 0.003, true},
		{"user price out of range", user(30, true), shot(0.3), 0.003, true},
		{"machine price 0", nil, shot(0.0), 0, false},
		{"no price", nil, shot(nil), 0, false},
		{"no energy", user(0.4, true), Shot{}, 0, false},
	} {
		SetEnergyPriceSource(tc.source)
		cost, ok := ShotEnergyCost(tc.shot)
		if ok != tc.ok || math.Abs(cost-tc.want) > 1e-9 {
			t.Errorf("%s: cost = %v (%v), want %v (%v)", tc.name, cost, ok, tc.want, tc.ok)
		}
	}
}

// TestShotMetricsReadNoPrice (#2511): the statistics compute the metrics while
// a shot cursor is open, so reading the price from the database there could
// block for good once the connection pool is used up.
func TestShotMetricsReadNoPrice(t *testing.T) {
	t.Cleanup(func() { SetEnergyPriceSource(nil) })
	SetEnergyPriceSource(func() (float64, bool) {
		t.Error("ComputeShotMetrics read the price")
		return 0, false
	})
	m := ComputeShotMetrics(Shot{"glpEnergy": map[string]any{"startWh": 100.0, "endWh": 110.0, "startAt": 1000.0, "endAt": 31000.0}})
	if !m.HasEnergy || m.EnergyWh != 10 {
		t.Errorf("energy = %v (%v), want 10", m.EnergyWh, m.HasEnergy)
	}
}
