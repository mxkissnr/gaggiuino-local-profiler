package shots

import (
	"encoding/json"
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
