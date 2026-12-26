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

// userEnergyPrice is the user's own price per kWh, nil when unset or unusable.
// It reads the database, so never call it while rows are open.
func userEnergyPrice() *float64 {
	if src := energyPriceSource.Load(); src != nil {
		if price, ok := (*src)(); ok && ValidPricePerKwh(price) {
			return &price
		}
	}
	return nil
}

// energyCost is the cost of wh in EUR at the user's price, else at the
// machine's; nil when neither is usable.
func energyCost(wh float64, userPrice, machinePrice *float64) *float64 {
	for _, price := range []*float64{userPrice, machinePrice} {
		if price != nil && ValidPricePerKwh(*price) {
			c := wh / 1000 * *price
			return &c
		}
	}
	return nil
}

// ShotEnergyCost is a shot's energy cost in EUR: at the user's own price when
// set, else at the price the machine had when the shot was imported
// (glpEnergy.pricePerKwh). false without energy or price. Never call it while
// rows are open, see userEnergyPrice.
func ShotEnergyCost(shot Shot) (float64, bool) {
	energy, ok := ShotEnergyOf(shot)
	if !ok {
		return 0, false
	}
	var machinePrice *float64
	e, _ := shot["glpEnergy"].(map[string]any)
	if price, ok := toFloat(e["pricePerKwh"]); ok {
		machinePrice = &price
	}
	cost := energyCost(energy.Wh, userEnergyPrice(), machinePrice)
	if cost == nil {
		return 0, false
	}
	return *cost, true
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
