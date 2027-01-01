package analytics

import (
	"errors"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

type fakeRow struct {
	shot  shots.Shot
	score *int
}

type fakeShots []fakeRow

func (f fakeShots) EachScoredExcludingTrash(_ func(shots.Shot) *shots.Bean, fn func(shots.Shot, *int) error) error {
	for _, r := range f {
		if err := fn(r.shot, r.score); err != nil {
			return err
		}
	}
	return nil
}

type fakeLibrary struct {
	lib library.Library
	err error
}

func (f fakeLibrary) GetLibrary() (library.Library, error) { return f.lib, f.err }

const jan2026 = int64(1767225600) // 2026-01-01 00:00 UTC

func intPtr(v int) *int { return &v }

func TestSamplesSkipAbortedAndDateUnknownShots(t *testing.T) {
	svc := NewService(fakeShots{
		{shot: shots.Shot{"id": int64(1), "timestamp": jan2026 + 1, "duration": 300.0}},
		{shot: shots.Shot{"id": int64(2), "timestamp": jan2026 + 2, "duration": 50.0}},
		{shot: shots.Shot{"id": int64(3), "timestamp": int64(1000), "duration": 300.0}},
		{shot: shots.Shot{"id": int64(4), "timestamp": jan2026 + 4}},
	}, nil)

	samples, err := svc.Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples: %v", err)
	}
	if len(samples) != 2 {
		t.Fatalf("len(samples) = %d, want 2 (aborted and date-unknown shots count nowhere)", len(samples))
	}
	if samples[0].Timestamp != jan2026+1 || samples[1].Timestamp != jan2026+4 {
		t.Fatalf("timestamps = %d, %d, want %d, %d", samples[0].Timestamp, samples[1].Timestamp, jan2026+1, jan2026+4)
	}
	if samples[0].DurationS == nil || *samples[0].DurationS != 30 {
		t.Fatalf("duration = %v, want 30", samples[0].DurationS)
	}
	if samples[1].DurationS != nil {
		t.Fatalf("duration without a duration key = %v, want nil", samples[1].DurationS)
	}
}

func TestSamplesFilterByMachine(t *testing.T) {
	svc := NewService(fakeShots{
		{shot: shots.Shot{"id": int64(1), "timestamp": jan2026 + 1, "duration": 300.0, "machineId": int64(2)}, score: intPtr(80)},
		{shot: shots.Shot{"id": int64(2), "timestamp": jan2026 + 2, "duration": 300.0}},
	}, nil)

	one, err := svc.Samples(1, nil)
	if err != nil {
		t.Fatalf("Samples(1): %v", err)
	}
	if len(one) != 1 || one[0].Timestamp != jan2026+2 || one[0].MachineID != 1 {
		t.Fatalf("Samples(1) = %+v, want only the shot without a machine id on machine 1", one)
	}

	two, err := svc.Samples(2, nil)
	if err != nil {
		t.Fatalf("Samples(2): %v", err)
	}
	if len(two) != 1 || two[0].Timestamp != jan2026+1 || two[0].MachineID != 2 {
		t.Fatalf("Samples(2) = %+v, want only the machine 2 shot", two)
	}
	if two[0].Score == nil || *two[0].Score != 80 {
		t.Fatalf("machine 2 score = %v, want 80", two[0].Score)
	}

	all, err := svc.Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples(0): %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("Samples(0) = %d samples, want 2", len(all))
	}
}

func TestSamplesKeepCallback(t *testing.T) {
	svc := NewService(fakeShots{
		{shot: shots.Shot{"id": int64(1), "timestamp": jan2026 + 1, "duration": 300.0, "annotation": map[string]any{"coffee": "A"}}},
		{shot: shots.Shot{"id": int64(2), "timestamp": jan2026 + 2, "duration": 300.0, "annotation": map[string]any{"coffee": "B"}}},
	}, nil)

	samples, err := svc.Samples(0, func(shot shots.Shot, _ []library.Entity) bool {
		return shot["annotation"].(map[string]any)["coffee"] != "B"
	})
	if err != nil {
		t.Fatalf("Samples: %v", err)
	}
	if len(samples) != 1 {
		t.Fatalf("len(samples) = %d, want 1", len(samples))
	}
	if samples[0].BeanName != "A" {
		t.Fatalf("sample bean = %q, want A", samples[0].BeanName)
	}
	if samples[0].Timestamp != jan2026+1 {
		t.Fatalf("kept timestamp = %d, want %d", samples[0].Timestamp, jan2026+1)
	}
}

func TestSamplesGroupBeansByLibraryID(t *testing.T) {
	lib := library.Library{Beans: []library.Entity{{"id": float64(1), "name": "Kenia AA"}}}
	linked := shots.Shot{"id": int64(1), "timestamp": jan2026 + 1, "duration": 300.0,
		"annotation": map[string]any{"beanId": float64(1), "coffee": "Kenia"}}
	unlinked := shots.Shot{"id": int64(2), "timestamp": jan2026 + 2, "duration": 300.0,
		"annotation": map[string]any{"coffee": "Gamma"}}

	samples, err := NewService(fakeShots{{shot: linked}, {shot: unlinked}}, fakeLibrary{lib: lib}).Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples: %v", err)
	}
	if len(samples) != 2 {
		t.Fatalf("len(samples) = %d, want 2", len(samples))
	}
	if samples[0].BeanKey != "id:1" || samples[0].BeanName != "Kenia AA" || samples[0].BeanID == nil || *samples[0].BeanID != 1 {
		t.Fatalf("linked shot group = %q, %q, %v, want id:1, Kenia AA, 1", samples[0].BeanKey, samples[0].BeanName, samples[0].BeanID)
	}
	if samples[1].BeanKey != "name:gamma" || samples[1].BeanName != "Gamma" || samples[1].BeanID != nil {
		t.Fatalf("unlinked shot group = %q, %q, %v, want name:gamma, Gamma, nil", samples[1].BeanKey, samples[1].BeanName, samples[1].BeanID)
	}

	noLib, err := NewService(fakeShots{{shot: linked}}, nil).Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples without a library: %v", err)
	}
	if noLib[0].BeanKey != "name:kenia" || noLib[0].BeanName != "Kenia" || noLib[0].BeanID != nil {
		t.Fatalf("group without a library = %q, %q, %v, want name:kenia, Kenia, nil", noLib[0].BeanKey, noLib[0].BeanName, noLib[0].BeanID)
	}
}

func TestSamplesTakeRatioFromShotYield(t *testing.T) {
	measured := shots.Shot{
		"id": int64(1), "timestamp": jan2026 + 1, "duration": 300.0, "weight": 999.0,
		"annotation": map[string]any{"dose": 18.0, "yield": 36.0, "rating": 4.0},
	}
	fractional := shots.Shot{
		"id": int64(2), "timestamp": jan2026 + 2, "duration": 300.0,
		"annotation": map[string]any{"rating": 3.5},
	}
	score := intPtr(85)
	samples, err := NewService(fakeShots{{shot: measured, score: score}, {shot: fractional}}, nil).Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples: %v", err)
	}
	if samples[0].Ratio == nil || *samples[0].Ratio != 2.0 {
		t.Fatalf("ratio = %v, want 2.0 (the row weight is not the yield)", samples[0].Ratio)
	}
	if samples[0].DurationS == nil || *samples[0].DurationS != 30 {
		t.Fatalf("duration = %v, want 30", samples[0].DurationS)
	}
	if samples[0].Score == nil || *samples[0].Score != 85 {
		t.Fatalf("score = %v, want 85", samples[0].Score)
	}
	if samples[0].Rating == nil || *samples[0].Rating != 4 {
		t.Fatalf("rating = %v, want 4", samples[0].Rating)
	}
	if samples[1].Rating != nil {
		t.Fatalf("fractional rating = %v, want nil", samples[1].Rating)
	}
}

func TestSamplesLibraryError(t *testing.T) {
	svc := NewService(fakeShots{}, fakeLibrary{err: errors.New("boom")})
	if _, err := svc.Samples(0, nil); err == nil {
		t.Fatal("Samples with a failing library returned no error")
	}
}

// "niche " and "Niche" are the same grinder; the library's spelling is shown.
func TestSamplesJoinGrinderSpellings(t *testing.T) {
	row := func(id int64, grinder string) fakeRow {
		return fakeRow{shot: shots.Shot{"id": id, "timestamp": jan2026 + id, "duration": 300.0, "annotation": map[string]any{"grinder": grinder}}}
	}
	svc := NewService(fakeShots{row(1, "niche "), row(2, "NICHE"), row(3, "k6"), row(4, "K6"), row(5, "")},
		fakeLibrary{lib: library.Library{Grinders: []library.Entity{{"id": 1.0, "name": "Niche"}}}})
	samples, err := svc.Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples: %v", err)
	}
	for i, want := range []string{"Niche", "Niche", "k6", "k6", ""} {
		if samples[i].Grinder != want {
			t.Errorf("shot %d: grinder = %q, want %q", i+1, samples[i].Grinder, want)
		}
	}
}
