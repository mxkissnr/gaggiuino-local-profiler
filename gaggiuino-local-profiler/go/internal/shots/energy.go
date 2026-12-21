package shots

// #2511: the one rule that turns the raw glpEnergy facts the sync stamps on an
// imported shot into a shot's energy.

import "math"

// ShotEnergy is a shot's energy derived from its glpEnergy facts: Wh is the
// machine's energy meter difference over the brew window, PowerWh the
// live-power integral over the same window (nil when not recorded), WindowS
// the window length in seconds.
type ShotEnergy struct {
	Wh      float64
	PowerWh *float64
	WindowS float64
}

// ShotEnergyOf derives a shot's energy from shot["glpEnergy"]. false when the
// key is missing or not a map, when any of startWh/endWh/startAt/endAt is not
// a number, or when the meter or the clock went backwards.
func ShotEnergyOf(shot Shot) (ShotEnergy, bool) {
	e, ok := shot["glpEnergy"].(map[string]any)
	if !ok {
		return ShotEnergy{}, false
	}
	startWh, okStartWh := toFloat(e["startWh"])
	endWh, okEndWh := toFloat(e["endWh"])
	startAt, okStartAt := toFloat(e["startAt"])
	endAt, okEndAt := toFloat(e["endAt"])
	if !okStartWh || !okEndWh || !okStartAt || !okEndAt {
		return ShotEnergy{}, false
	}
	if endWh < startWh || endAt < startAt {
		return ShotEnergy{}, false
	}
	out := ShotEnergy{
		Wh:      math.Round((endWh-startWh)*100) / 100,
		WindowS: math.Round((endAt-startAt)/100) / 10,
	}
	if p, ok := toFloat(e["powerWh"]); ok && p >= 0 {
		v := math.Round(p*100) / 100
		out.PowerWh = &v
	}
	return out, true
}
