package shots

// #2511: the one rule that turns the raw glpEnergy facts the sync stamps on an
// imported shot into a shot's energy.

import (
	"math"
	"sync/atomic"
)

// maxPricePerKwh bounds a plausible electricity price in EUR per kWh.
const maxPricePerKwh = 5

// ValidPricePerKwh is the one rule for a usable electricity price: above 0
// and at most maxPricePerKwh EUR per kWh (false for NaN).
func ValidPricePerKwh(v float64) bool { return v > 0 && v <= maxPricePerKwh }

// energyPriceSource reads the user's electricity price in EUR per kWh;
// cmd/server installs it, because this package cannot read ui-prefs.
var energyPriceSource atomic.Pointer[func() (float64, bool)]

// SetEnergyPriceSource installs the user's price source; nil removes it.
func SetEnergyPriceSource(fn func() (float64, bool)) {
	if fn == nil {
		energyPriceSource.Store(nil)
		return
	}
	energyPriceSource.Store(&fn)
}

// ShotEnergyCost is a shot's energy cost in EUR: at the user's own price when
// set, else at the price the machine had when the shot was imported
// (glpEnergy.pricePerKwh). false without energy or price. It reads the
// database, so never call it while rows are open.
func ShotEnergyCost(shot Shot) (float64, bool) {
	energy, ok := ShotEnergyOf(shot)
	if !ok {
		return 0, false
	}
	wh := energy.Wh
	if src := energyPriceSource.Load(); src != nil {
		if price, ok := (*src)(); ok && ValidPricePerKwh(price) {
			return wh / 1000 * price, true
		}
	}
	e, _ := shot["glpEnergy"].(map[string]any)
	if price, ok := toFloat(e["pricePerKwh"]); ok && ValidPricePerKwh(price) {
		return wh / 1000 * price, true
	}
	return 0, false
}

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
