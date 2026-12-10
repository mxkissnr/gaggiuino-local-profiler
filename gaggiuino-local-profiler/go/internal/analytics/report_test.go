package analytics

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// scoredShot is a counted shot at ts with score, plus any extra keys.
func scoredShot(ts int64, score int, extra map[string]any) fakeRow {
	shot := shots.Shot{"id": ts, "timestamp": ts, "duration": 300.0}
	for k, v := range extra {
		shot[k] = v
	}
	return fakeRow{shot: shot, score: intPtr(score)}
}

// unscoredShot is a counted shot at ts without a score.
func unscoredShot(ts int64) fakeRow {
	return fakeRow{shot: shots.Shot{"id": ts, "timestamp": ts, "duration": 300.0}}
}

func TestReportSummaryCountsThePeriod(t *testing.T) {
	now := time.Unix(jan2026+40*86400, 0)
	svc := NewService(fakeShots{
		scoredShot(now.Unix()-86400, 80, nil),
		scoredShot(now.Unix()-2*86400, 90, nil),
		unscoredShot(now.Unix() - 3*86400),
		scoredShot(now.Unix()-40*86400, 10, nil),
	}, nil)

	last30, err := svc.Report(Query{Days: 30}, now)
	if err != nil {
		t.Fatalf("Report(days 30): %v", err)
	}
	if last30.Summary.Shots != 3 {
		t.Fatalf("days 30 shots = %d, want 3", last30.Summary.Shots)
	}
	if last30.Summary.AvgScore == nil || *last30.Summary.AvgScore != 85 {
		t.Fatalf("days 30 avgScore = %v, want 85", last30.Summary.AvgScore)
	}

	all, err := svc.Report(Query{Days: 0}, now)
	if err != nil {
		t.Fatalf("Report(days 0): %v", err)
	}
	if all.Summary.Shots != 4 {
		t.Fatalf("days 0 shots = %d, want 4", all.Summary.Shots)
	}
	if all.Summary.AvgScore == nil || *all.Summary.AvgScore != 60 {
		t.Fatalf("days 0 avgScore = %v, want 60", all.Summary.AvgScore)
	}
}

func TestReportDropsFutureShots(t *testing.T) {
	now := time.Unix(jan2026+40*86400, 0)
	svc := NewService(fakeShots{scoredShot(now.Unix()+3600, 70, nil)}, nil)

	for _, days := range []int{30, 0} {
		report, err := svc.Report(Query{Days: days}, now)
		if err != nil {
			t.Fatalf("Report(days %d): %v", days, err)
		}
		if report.Summary.Shots != 0 {
			t.Fatalf("days %d shots = %d, want 0 (a future shot counts nowhere)", days, report.Summary.Shots)
		}
	}
}

func TestReportSearchMatchesBeanOrProfile(t *testing.T) {
	now := time.Unix(jan2026+40*86400, 0)
	svc := NewService(fakeShots{
		scoredShot(now.Unix()-86400, 80, map[string]any{"annotation": map[string]any{"coffee": "Kenia AA"}}),
		scoredShot(now.Unix()-2*86400, 80, map[string]any{"profile": map[string]any{"name": "Turbo Shot"}}),
		scoredShot(now.Unix()-3*86400, 80, map[string]any{"profileName": "Blooming"}),
	}, nil)

	for _, text := range []string{"kenia", "TURBO", "bloom"} {
		report, err := svc.Report(Query{Days: 30, Text: text}, now)
		if err != nil {
			t.Fatalf("Report(q %q): %v", text, err)
		}
		if report.Summary.Shots != 1 {
			t.Fatalf("q %q shots = %d, want 1", text, report.Summary.Shots)
		}
	}

	none, err := svc.Report(Query{Days: 30, Text: "zzz"}, now)
	if err != nil {
		t.Fatalf("Report(q zzz): %v", err)
	}
	if none.Summary.Shots != 0 || none.Summary.AvgScore != nil {
		t.Fatalf("q zzz = %d shots, avg %v, want 0 and nil", none.Summary.Shots, none.Summary.AvgScore)
	}
}

func TestReportSearchMatchesRenamedLibraryBean(t *testing.T) {
	now := time.Unix(jan2026+40*86400, 0)
	row := scoredShot(now.Unix()-86400, 80, map[string]any{
		"annotation": map[string]any{"beanId": float64(1), "coffee": "Kenia"},
	})
	lib := library.Library{Beans: []library.Entity{{"id": float64(1), "name": "Kenya Nyeri"}}}
	svc := NewService(fakeShots{row}, fakeLibrary{lib: lib})

	report, err := svc.Report(Query{Days: 30, Text: "nyeri"}, now)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if report.Summary.Shots != 1 {
		t.Fatalf("renamed bean shots = %d, want 1 (its current library name matches)", report.Summary.Shots)
	}
}

func TestReportMachineFilter(t *testing.T) {
	now := time.Unix(jan2026+40*86400, 0)
	svc := NewService(fakeShots{
		scoredShot(now.Unix()-86400, 80, map[string]any{"machineId": int64(2)}),
		scoredShot(now.Unix()-2*86400, 90, nil),
	}, nil)

	for _, c := range []struct {
		machine int64
		want    int
	}{{2, 1}, {1, 1}, {0, 2}} {
		report, err := svc.Report(Query{Days: 30, MachineID: c.machine}, now)
		if err != nil {
			t.Fatalf("Report(machine %d): %v", c.machine, err)
		}
		if report.Summary.Shots != c.want {
			t.Fatalf("machine %d shots = %d, want %d", c.machine, report.Summary.Shots, c.want)
		}
	}
}

func TestReportDeltaBuckets(t *testing.T) {
	for _, c := range []struct {
		diff int
		want string
	}{{5, "well-above"}, {2, "above"}, {1, "on-par"}, {-1, "on-par"}, {-2, "below"}, {-5, "well-below"}} {
		if got := deltaBucket(c.diff); got != c.want {
			t.Fatalf("deltaBucket(%d) = %q, want %q", c.diff, got, c.want)
		}
	}

	now := time.Unix(jan2026+40*86400, 0)
	// Three recent 90s (last 7 days) and two older 60s in the 30-day window:
	// window mean 78, last-7 mean 90, diff 12 => well-above.
	svc := NewService(fakeShots{
		scoredShot(now.Unix()-86400, 90, nil),
		scoredShot(now.Unix()-2*86400, 90, nil),
		scoredShot(now.Unix()-3*86400, 90, nil),
		scoredShot(now.Unix()-10*86400, 60, nil),
		scoredShot(now.Unix()-11*86400, 60, nil),
	}, nil)

	report, err := svc.Report(Query{Days: 30}, now)
	if err != nil {
		t.Fatalf("Report(days 30): %v", err)
	}
	if report.Summary.AvgScore == nil || *report.Summary.AvgScore != 78 {
		t.Fatalf("avgScore = %v, want 78", report.Summary.AvgScore)
	}
	if report.Summary.Delta == nil || report.Summary.Delta.Bucket != "well-above" || report.Summary.Delta.Avg7 != 90 {
		t.Fatalf("delta = %+v, want well-above/90", report.Summary.Delta)
	}

	// Only two recent scored shots: no delta.
	few := NewService(fakeShots{
		scoredShot(now.Unix()-86400, 90, nil),
		scoredShot(now.Unix()-2*86400, 90, nil),
		scoredShot(now.Unix()-10*86400, 60, nil),
	}, nil)
	fewReport, err := few.Report(Query{Days: 30}, now)
	if err != nil {
		t.Fatalf("Report(few): %v", err)
	}
	if fewReport.Summary.Delta != nil {
		t.Fatalf("delta with two recent shots = %+v, want nil", fewReport.Summary.Delta)
	}

	// A 7-day window never carries a delta.
	week, err := svc.Report(Query{Days: 7}, now)
	if err != nil {
		t.Fatalf("Report(days 7): %v", err)
	}
	if week.Summary.Delta != nil {
		t.Fatalf("days 7 delta = %+v, want nil", week.Summary.Delta)
	}
}

func TestReportTrendWarning(t *testing.T) {
	now := time.Unix(jan2026+40*86400, 0)

	// Oldest first, scores falling from 90 to 70: slope -5 per shot.
	falling := NewService(fakeShots{
		scoredShot(now.Unix()-5*86400, 90, nil),
		scoredShot(now.Unix()-4*86400, 85, nil),
		scoredShot(now.Unix()-3*86400, 80, nil),
		scoredShot(now.Unix()-2*86400, 75, nil),
		scoredShot(now.Unix()-1*86400, 70, nil),
	}, nil)
	report, err := falling.Report(Query{Days: 30}, now)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if report.Summary.TrendWarning == nil {
		t.Fatal("trend warning = nil, want {Shots 5, Drop 5}")
	}
	if report.Summary.TrendWarning.Shots != 5 || report.Summary.TrendWarning.Drop != 5 {
		t.Fatalf("trend warning = %+v, want {Shots 5, Drop 5}", *report.Summary.TrendWarning)
	}

	// Flat enough to stay under the threshold.
	flat := NewService(fakeShots{
		scoredShot(now.Unix()-3*86400, 80, nil),
		scoredShot(now.Unix()-2*86400, 80, nil),
		scoredShot(now.Unix()-1*86400, 79, nil),
	}, nil)
	flatReport, err := flat.Report(Query{Days: 30}, now)
	if err != nil {
		t.Fatalf("Report(flat): %v", err)
	}
	if flatReport.Summary.TrendWarning != nil {
		t.Fatalf("flat trend warning = %+v, want nil", flatReport.Summary.TrendWarning)
	}

	// Fewer than three scored shots never warn.
	two := NewService(fakeShots{
		scoredShot(now.Unix()-2*86400, 90, nil),
		scoredShot(now.Unix()-1*86400, 60, nil),
	}, nil)
	twoReport, err := two.Report(Query{Days: 30}, now)
	if err != nil {
		t.Fatalf("Report(two): %v", err)
	}
	if twoReport.Summary.TrendWarning != nil {
		t.Fatalf("two-shot trend warning = %+v, want nil", twoReport.Summary.TrendWarning)
	}
}

func TestAnalyticsRouteValidatesQuery(t *testing.T) {
	mux := http.NewServeMux()
	NewHandlers(NewService(fakeShots{
		scoredShot(jan2026+40*86400-86400, 80, nil),
	}, nil)).RegisterRoutes(mux)

	for _, target := range []string{"/api/analytics?days=12", "/api/analytics?machine=x"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400", target, rec.Code)
		}
	}

	// The toolbar sends every parameter, empty ones included: days falls back
	// to 30 and machine "all" to every machine.
	for _, target := range []string{"/api/analytics", "/api/analytics?days=&q=&machine=", "/api/analytics?days=90&machine=all"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", target, rec.Code)
		}
		var body struct {
			Summary *struct {
				Shots *int `json:"shots"`
			} `json:"summary"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("GET %s decode body %q: %v", target, rec.Body.String(), err)
		}
		if body.Summary == nil || body.Summary.Shots == nil {
			t.Fatalf("GET %s summary = %+v, want an object with shots", target, body.Summary)
		}
	}
}
