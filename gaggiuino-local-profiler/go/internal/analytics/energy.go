package analytics

import (
	"fmt"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

const dayLayout = "2006-01-02"

// EnergySource reads the metered energy per machine and day;
// *shots.Repository implements it.
type EnergySource interface {
	EnergyDays(machineID int64, since string) ([]shots.EnergyDay, error)
}

// Energy is the metered energy of the selected period (#2511), heating up
// and idling included.
type Energy struct {
	Wh      float64     `json:"wh"`
	CostEUR *float64    `json:"costEur"`
	Bucket  string      `json:"bucket"` // day | week
	Bars    []EnergyBar `json:"bars"`
}

// EnergyBar is one local day or week (named by its Monday).
type EnergyBar struct {
	Start   string   `json:"start"`
	Wh      float64  `json:"wh"`
	CostEUR *float64 `json:"costEur"`
}

// WithEnergy adds the energy section's source; without one it stays null.
func (s *Service) WithEnergy(src EnergySource) *Service {
	s.energy = src
	return s
}

// energyOf is the energy of the last q.Days local days (0 = all), one bar per
// day up to 30 days and per week beyond. nil when no energy was recorded.
func (s *Service) energyOf(q Query, now time.Time) (*Energy, error) {
	if s.energy == nil {
		return nil, nil
	}
	today := now.In(time.Local)
	since := ""
	if q.Days > 0 {
		since = today.AddDate(0, 0, 1-q.Days).Format(dayLayout)
	}
	days, err := s.energy.EnergyDays(q.MachineID, since)
	if err != nil {
		return nil, fmt.Errorf("analytics: reading energy: %w", err)
	}
	return energyBars(days, q.Days == 0 || q.Days > 30, today), nil
}

// energyBars sums days (oldest first) into bars from the first recorded day
// to today, without gaps. A cost is only given when every day behind it has
// one, so a sum never leaves out part of its energy.
func energyBars(days []shots.EnergyDay, weekly bool, today time.Time) *Energy {
	if len(days) == 0 {
		return nil
	}
	first, err := time.ParseInLocation(dayLayout, days[0].Day, time.Local)
	if err != nil {
		return nil
	}
	out := &Energy{Bucket: "day", CostEUR: ptrFloat(0)}
	step := 1
	if weekly {
		out.Bucket, step = "week", 7
		first = time.Unix(weekStartSeconds(first.Unix()), 0).In(time.Local)
	}
	next := 0
	for start := first; !start.After(today); start = start.AddDate(0, 0, step) {
		bar := EnergyBar{Start: start.Format(dayLayout), CostEUR: ptrFloat(0)}
		end := start.AddDate(0, 0, step).Format(dayLayout)
		for ; next < len(days) && days[next].Day < end; next++ {
			bar.Wh += days[next].Wh
			bar.CostEUR = addCost(bar.CostEUR, days[next].CostEUR)
		}
		out.Wh += bar.Wh
		out.CostEUR = addCost(out.CostEUR, bar.CostEUR)
		out.Bars = append(out.Bars, bar)
	}
	return out
}

func addCost(a, b *float64) *float64 {
	if a == nil || b == nil {
		return nil
	}
	return ptrFloat(*a + *b)
}
