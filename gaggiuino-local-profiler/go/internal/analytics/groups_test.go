package analytics

import (
	stdjson "encoding/json"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// Ported from the browser tests this package replaces, slice 8/14 of #2320:
//
//   - test/analytics-equipment-stats.test.ts: _computeEquipmentStats' baskets,
//     puck screens and grinders (TestEquipmentGroupsBasketsByID,
//     TestEquipmentDropsDeletedBasket, TestEquipmentPuckScreensAndGrinders,
//     TestEquipmentFigures).
//   - test/analytics-new-charts.test.ts: the machine comparison block
//     (TestMachinesCompareEveryMachine) and the profile bars
//     (TestProfilesOrderedByAverage).
//   - the per-shot temperature deviation the machine block averaged
//     (TestTempStabilityFromDatapoints).
//
// Those TypeScript files stay untouched in this slice; slice 10 switches the
// page to the report, and the last slice of #2320 deletes their code.
//
// annotationShot is a counted shot at ts with an annotation, a score (nil
// when unscored) and a duration in seconds.
func annotationShot(ts int64, ann map[string]any, score *int, durationS float64) fakeRow {
	return fakeRow{
		shot:  shots.Shot{"id": ts, "timestamp": ts, "duration": durationS * 10, "annotation": ann},
		score: score,
	}
}

// equipmentSample is a Sample of the grinder group at ts, with a score (nil
// when unscored) and a duration in seconds (nil when zero). It builds the
// sample directly because a counted shot never has a duration under 8 s
// (those are aborted and never reach Samples), while the short-shot cut for
// avgDuration is 5 s.
func equipmentSample(ts int64, grinder string, score *int, durationS float64) Sample {
	s := Sample{ID: ts, Timestamp: ts, Grinder: grinder, Score: score}
	if durationS > 0 {
		v := durationS
		s.DurationS = &v
	}
	return s
}

func TestEquipmentGroupsBasketsByID(t *testing.T) {
	lib := library.Library{Baskets: []library.Entity{
		{"id": int64(1), "name": "VST 18"},
		{"id": int64(2), "name": "VST 18"},
	}}
	svc := NewService(fakeShots{
		annotationShot(jan2026+1, map[string]any{"basketId": int64(1)}, intPtr(80), 30),
		annotationShot(jan2026+2, map[string]any{"basketId": int64(1)}, intPtr(90), 30),
		annotationShot(jan2026+3, map[string]any{"basketId": int64(2)}, intPtr(70), 30),
		annotationShot(jan2026+4, map[string]any{}, intPtr(60), 30),
	}, fakeLibrary{lib: lib})

	samples, err := svc.Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples: %v", err)
	}
	rows := equipmentOf(samples, func(s Sample) (string, string) { return s.BasketKey, s.BasketName })
	if len(rows) != 2 {
		t.Fatalf("len(rows) = %d, want 2 (grouped by id)", len(rows))
	}
	if rows[0].Name != "VST 18" || rows[0].Shots != 2 {
		t.Fatalf("rows[0] = %+v, want VST 18 with 2 shots", rows[0])
	}
	if rows[1].Name != "VST 18" || rows[1].Shots != 1 {
		t.Fatalf("rows[1] = %+v, want VST 18 with 1 shot", rows[1])
	}
}

func TestEquipmentDropsDeletedBasket(t *testing.T) {
	svc := NewService(fakeShots{
		annotationShot(jan2026+1, map[string]any{"basketId": int64(9)}, intPtr(80), 30),
		annotationShot(jan2026+2, map[string]any{}, intPtr(70), 30),
	}, fakeLibrary{})

	samples, err := svc.Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples: %v", err)
	}
	rows := equipmentOf(samples, func(s Sample) (string, string) { return s.BasketKey, s.BasketName })
	if len(rows) != 0 {
		t.Fatalf("rows = %+v, want none (deleted id and no id are dropped)", rows)
	}
}

func TestEquipmentPuckScreensAndGrinders(t *testing.T) {
	lib := library.Library{PuckScreens: []library.Entity{{"id": int64(4), "name": "Puck"}}}
	svc := NewService(fakeShots{
		annotationShot(jan2026+1, map[string]any{"puckScreenId": int64(4)}, intPtr(80), 30),
		annotationShot(jan2026+2, map[string]any{"puckScreenId": int64(4)}, intPtr(90), 30),
		annotationShot(jan2026+3, map[string]any{"grinder": "Niche"}, intPtr(80), 30),
		annotationShot(jan2026+4, map[string]any{"grinder": "Niche"}, intPtr(90), 30),
		annotationShot(jan2026+5, map[string]any{"grinder": "DF64"}, intPtr(70), 30),
		annotationShot(jan2026+6, map[string]any{}, intPtr(60), 30),
	}, fakeLibrary{lib: lib})

	samples, err := svc.Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples: %v", err)
	}
	pucks := equipmentOf(samples, func(s Sample) (string, string) { return s.PuckScreenKey, s.PuckScreenName })
	if len(pucks) != 1 || pucks[0].Name != "Puck" || pucks[0].Shots != 2 {
		t.Fatalf("puck rows = %+v, want one Puck with 2 shots", pucks)
	}
	grinders := equipmentOf(samples, func(s Sample) (string, string) { return s.Grinder, s.Grinder })
	if len(grinders) != 2 {
		t.Fatalf("grinder rows = %+v, want Niche and DF64", grinders)
	}
	if grinders[0].Name != "Niche" || grinders[0].Shots != 2 {
		t.Fatalf("grinders[0] = %+v, want Niche with 2 shots", grinders[0])
	}
	if grinders[1].Name != "DF64" || grinders[1].Shots != 1 {
		t.Fatalf("grinders[1] = %+v, want DF64 with 1 shot", grinders[1])
	}
}

func TestEquipmentFigures(t *testing.T) {
	rows := equipmentOf([]Sample{
		equipmentSample(1, "Niche", intPtr(80), 4),
		equipmentSample(2, "Niche", intPtr(90), 28),
		equipmentSample(3, "Niche", nil, 30),
		equipmentSample(4, "Empty", nil, 4),
	}, func(s Sample) (string, string) { return s.Grinder, s.Grinder })
	if len(rows) != 2 {
		t.Fatalf("rows = %+v, want two grinders", rows)
	}
	niche := rows[0]
	if niche.Name != "Niche" || niche.Shots != 3 {
		t.Fatalf("niche = %+v, want 3 shots", niche)
	}
	if niche.AvgScore == nil || *niche.AvgScore != 85 {
		t.Fatalf("avgScore = %v, want 85", niche.AvgScore)
	}
	if niche.BestScore == nil || *niche.BestScore != 90 {
		t.Fatalf("bestScore = %v, want 90", niche.BestScore)
	}
	if niche.AvgDuration == nil || *niche.AvgDuration != 29 {
		t.Fatalf("avgDuration = %v, want 29 (the 4 s shot is cut)", niche.AvgDuration)
	}
	empty := rows[1]
	if empty.AvgScore != nil || empty.BestScore != nil || empty.AvgDuration != nil {
		t.Fatalf("empty = %+v, want nil figures", empty)
	}
}

func TestProfilesOrderedByAverage(t *testing.T) {
	svc := NewService(fakeShots{
		scoredShot(jan2026+1, 70, map[string]any{"profile": map[string]any{"name": "A"}}),
		scoredShot(jan2026+2, 80, map[string]any{"profile": map[string]any{"name": "A"}}),
		scoredShot(jan2026+3, 90, map[string]any{"profile": map[string]any{"name": "B"}}),
		// C carries only an unscored shot, so the chart leaves it out.
		{shot: shots.Shot{"id": jan2026 + 4, "timestamp": jan2026 + 4, "duration": 300.0,
			"annotation": map[string]any{"profile": map[string]any{"name": "C"}}}},
		scoredShot(jan2026+5, 60, nil),
	}, fakeLibrary{})

	samples, err := svc.Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples: %v", err)
	}
	rows := profilesOf(samples)
	if len(rows) != 3 {
		t.Fatalf("rows = %+v, want B, A and the empty profile (C is unscored)", rows)
	}
	if rows[0].Name != "B" || rows[0].AvgScore != 90 {
		t.Fatalf("rows[0] = %+v, want B 90", rows[0])
	}
	if rows[1].Name != "A" || rows[1].AvgScore != 75 {
		t.Fatalf("rows[1] = %+v, want A 75", rows[1])
	}
	if rows[2].Name != "" || rows[2].AvgScore != 60 {
		t.Fatalf("rows[2] = %+v, want the empty profile with 60", rows[2])
	}
}

func TestMachinesCompareEveryMachine(t *testing.T) {
	now := time.Unix(jan2026+40*86400, 0)
	svc := NewService(fakeShots{
		scoredShot(now.Unix()-86400, 80, nil),
		scoredShot(now.Unix()-2*86400, 90, map[string]any{"machineId": int64(2)}),
	}, fakeLibrary{})

	report, err := svc.Report(Query{MachineID: 2, Days: 7}, now)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if len(report.Machines) != 2 {
		t.Fatalf("machines = %+v, want both machines regardless of the filter", report.Machines)
	}
	if report.Machines[0].MachineID != 1 || report.Machines[0].Shots != 1 || *report.Machines[0].AvgScore != 80 {
		t.Fatalf("machines[0] = %+v, want machine 1 with one 80", report.Machines[0])
	}
	if report.Machines[1].MachineID != 2 || report.Machines[1].Shots != 1 || *report.Machines[1].AvgScore != 90 {
		t.Fatalf("machines[1] = %+v, want machine 2 with one 90", report.Machines[1])
	}
	if report.Machines[0].AvgDuration == nil || *report.Machines[0].AvgDuration != 30 {
		t.Fatalf("machine 1 avgDuration = %v, want 30", report.Machines[0].AvgDuration)
	}
}

func TestTempStabilityFromDatapoints(t *testing.T) {
	svc := NewService(fakeShots{
		{shot: shots.Shot{
			"id":        int64(1),
			"timestamp": jan2026 + 1,
			"duration":  300.0,
			"datapoints": map[string]any{
				"temperature":       []any{930.0, 940.0, 0.0},
				"targetTemperature": []any{935.0, 935.0, 935.0},
			},
		}, score: intPtr(80)},
	}, fakeLibrary{})

	samples, err := svc.Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples: %v", err)
	}
	if len(samples) != 1 || samples[0].TempStability == nil || *samples[0].TempStability != 0.5 {
		t.Fatalf("tempStability = %v, want 0.5 (the 0 dropout is skipped)", samples[0].TempStability)
	}
	machines := machinesOf(samples)
	if len(machines) != 1 || machines[0].AvgStability == nil || *machines[0].AvgStability != 0.5 {
		t.Fatalf("machines = %+v, want avgStability 0.5", machines)
	}

	// hydrateRow keeps a stored shot's datapoints as raw JSON bytes, not a map,
	// and chartStats decodes that shape; the exported helper must accept both.
	hydrated := shots.Shot{"datapoints": stdjson.RawMessage(`{"temperature":[930,940,0],"targetTemperature":[935,935,935]}`)}
	if dev := shots.TempStabilityDev(hydrated); dev == nil || *dev != 0.5 {
		t.Fatalf("hydrated tempStability = %v, want 0.5", dev)
	}
	if dev := shots.TempStabilityDev(shots.Shot{}); dev != nil {
		t.Fatalf("tempStability without datapoints = %v, want nil", dev)
	}
}
