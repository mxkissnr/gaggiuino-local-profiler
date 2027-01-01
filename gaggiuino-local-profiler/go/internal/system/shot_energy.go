package system

// #2511: record each brew's energy meter window from the live poll and stamp
// it into the shot when the sync imports it.

import (
	"math"
	"strconv"
	"strings"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

const (
	brewEnergyKeep               = 8
	brewEnergyMatchSlackMs int64 = 15_000
)

// brewEnergyWindow is one finished brew's energy meter reading: startAt/endAt
// are unix ms on the GLP clock, startWh/endWh the meter in Wh as reported.
// powerWh is the live-power integral over the brew, nil when a brewing poll
// had no livePowerWatts.
type brewEnergyWindow struct {
	startAt int64
	endAt   int64
	startWh float64
	endWh   float64
	powerWh *float64
}

// looseFloatPtr mirrors the machines package's loose float parse for status
// fields that arrive as number or string. nil for anything else, a parse
// error, NaN, ±Inf or a negative value.
func looseFloatPtr(v any) *float64 {
	switch t := v.(type) {
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) || t < 0 {
			return nil
		}
		return &t
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
			return nil
		}
		return &f
	}
	return nil
}

// addPower integrates the live power over the brew (rectangle rule: the power
// read now stands for the interval since the last sample).
func (a *liveAccumState) addPower(now int64, watts *float64) {
	if watts == nil {
		a.powerMissing = true
	} else if now > a.powerAt {
		a.powerWh += *watts * float64(now-a.powerAt) / 3_600_000
	}
	a.powerAt = now
}

// finishBrewEnergy closes the accum's energy window at now. false when the
// meter was not reported at start or end, or the counter went back (a reset,
// not energy).
func finishBrewEnergy(a *liveAccumState, now int64, endWh, watts *float64) (brewEnergyWindow, bool) {
	a.addPower(now, watts)
	if a.startWh == nil || endWh == nil || *endWh < *a.startWh {
		return brewEnergyWindow{}, false
	}
	w := brewEnergyWindow{
		startAt: a.startTime,
		endAt:   now,
		startWh: *a.startWh,
		endWh:   *endWh,
	}
	if !a.powerMissing {
		p := math.Round(a.powerWh*100) / 100
		w.powerWh = &p
	}
	return w, true
}

// appendBrewEnergy appends w and keeps only the last brewEnergyKeep entries.
func appendBrewEnergy(ring []brewEnergyWindow, w brewEnergyWindow) []brewEnergyWindow {
	ring = append(ring, w)
	if len(ring) > brewEnergyKeep {
		trimmed := make([]brewEnergyWindow, brewEnergyKeep)
		copy(trimmed, ring[len(ring)-brewEnergyKeep:])
		ring = trimmed
	}
	return ring
}

// matchBrewEnergy returns the window whose span contains tsMs within
// brewEnergyMatchSlackMs on both sides; the nearest start wins.
func matchBrewEnergy(ring []brewEnergyWindow, tsMs int64) (brewEnergyWindow, bool) {
	var best brewEnergyWindow
	found := false
	bestDist := int64(0)
	for _, w := range ring {
		if tsMs < w.startAt-brewEnergyMatchSlackMs || tsMs > w.endAt+brewEnergyMatchSlackMs {
			continue
		}
		dist := tsMs - w.startAt
		if dist < 0 {
			dist = -dist
		}
		if !found || dist < bestDist {
			best, found, bestDist = w, true, dist
		}
	}
	return best, found
}

// stampShotEnergy stamps shot with the energy meter window of machineID that
// matches the shot's timestamp (Unix seconds). The 15 s slack on both sides
// covers clock skew and whether the timestamp marks the shot's start or end.
// No matching window (live polling was off, GLP restarted, undated timestamp,
// other machine) leaves the shot without glpEnergy. A later re-upsert of the
// same shot without a window would drop the key, the same limit as
// glpFirmwareVersion; the sync normally imports each shot once.
func (p *Poller) stampShotEnergy(machineID int64, shot map[string]any) {
	ts, ok := jsNumberToInt64(shot["timestamp"])
	if !ok || !shots.DatedTimestamp(ts) {
		return
	}
	p.state.mu.Lock()
	ms := p.state.machine(machineID)
	ring, price := ms.brewEnergy, ms.pricePerKwh
	p.state.mu.Unlock()
	w, found := matchBrewEnergy(ring, ts*1000)
	if !found {
		return
	}
	e := map[string]any{
		"startWh": w.startWh,
		"endWh":   w.endWh,
		"startAt": w.startAt,
		"endAt":   w.endAt,
	}
	if w.powerWh != nil {
		e["powerWh"] = *w.powerWh
	}
	if price != nil {
		// The price of the day: a later change does not rewrite old shots.
		e["pricePerKwh"] = *price
	}
	shot["glpEnergy"] = e
}
