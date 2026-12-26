package system

// #2511: energy per machine and local day, from the machine's own cumulative
// meter as the live poll reads it.

import (
	"log"
	"time"
)

const (
	energyFlushMs = 60_000
	// A meter step is only believed up to this load over the time since the
	// last sample. A meter that reads 0 while the machine boots and then
	// jumps back to its real count would otherwise book its whole lifetime
	// on one day. The slack covers the meter's own 5 s cadence.
	maxMeterWatts       = 3000
	meterSlackMs  int64 = 10_000
)

// energyMeter is one machine's meter baseline and the energy counted since
// the last write. The first sample after a start is only a baseline.
type energyMeter struct {
	lastWh    *float64
	lastAt    int64
	day       string
	pendingWh float64
	writtenAt int64
}

// energyBooking is energy due to be written for one day.
type energyBooking struct {
	day string
	wh  float64
}

// add counts one meter sample taken at now (unix ms) and returns what is due
// to be written: at most one booking a minute, plus the finished day when the
// day changes. A meter that went back (a reset) is only a new baseline.
func (m *energyMeter) add(now int64, meterWh float64) []energyBooking {
	var due []energyBooking
	flush := func() {
		if m.pendingWh > 0 {
			due = append(due, energyBooking{m.day, m.pendingWh})
			m.pendingWh = 0
			m.writtenAt = now
		}
	}
	if day := time.UnixMilli(now).In(time.Local).Format("2006-01-02"); day != m.day {
		flush()
		m.day = day
	}
	if m.lastWh != nil {
		step := meterWh - *m.lastWh
		limit := maxMeterWatts * float64(now-m.lastAt+meterSlackMs) / 3_600_000
		if step > 0 && step <= limit {
			m.pendingWh += step
		}
	}
	m.lastWh, m.lastAt = &meterWh, now
	if now-m.writtenAt >= energyFlushMs {
		flush()
	}
	return due
}

// recordEnergy books machineID's meter reading; nil (no meter) is ignored.
func (p *Poller) recordEnergy(machineID, now int64, meterWh *float64) {
	if meterWh == nil || p.shots == nil {
		return
	}
	p.state.mu.Lock()
	ms := p.state.machine(machineID)
	due, price := ms.energyMeter.add(now, *meterWh), ms.pricePerKwh
	p.state.mu.Unlock()
	for _, b := range due {
		if err := p.shots.AddEnergyDay(machineID, b.day, b.wh, price); err != nil {
			log.Printf("system: %v", err)
		}
	}
}
