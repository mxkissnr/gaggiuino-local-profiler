package shots

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/grindscale"
)

// Ported from the frontend's dialin-convergence tests (#2372).

func dr(grind, secs float64) DialinRound { return DialinRound{Grind: grind, Seconds: secs} }

func scored(r DialinRound, score int) DialinRound { r.Score = &score; return r }

func nextOf(t *testing.T, s DialinSuggestion) float64 {
	t.Helper()
	if s.NextGrind == nil {
		t.Fatalf("nextGrind is nil: %+v", s)
	}
	return *s.NextGrind
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.05 }

var (
	stepped060 = &grindscale.Scale{Type: grindscale.TypeStepped, Min: 0, Max: 60, Step: 1}
	stepless09 = &grindscale.Scale{Type: grindscale.TypeStepless, Min: 0, Max: 9, Step: 0.1}
)

func TestDialinSingleHoldIsNotConverged(t *testing.T) {
	s := NextDialinGrind([]DialinRound{dr(20, 28)}, nil, nil)
	if s.Type != "hold" || s.Delta != 0 || nextOf(t, s) != 20 || s.Converged {
		t.Fatalf("got %+v", s)
	}
}

// #2630: the wizard and the shot page read the same time the same way.
func TestDialinDirectionMatchesShotAdvice(t *testing.T) {
	want := map[string]string{"finer": "finer", "coarser": "coarser", "ok": "hold"}
	for _, win := range []*TimeTarget{nil, {MinS: 40, MaxS: 50}} {
		var band *DialinBand
		if win != nil {
			band = &DialinBand{Low: float64(win.MinS), High: float64(win.MaxS)}
		}
		for tenths := 100.0; tenths <= 700; tenths++ {
			advice := ShotGrindAdvice(adviceShot(tenths, ""), ScoreTargets{Time: win}, "en")
			got := NextDialinGrind([]DialinRound{dr(20, tenths/10)}, nil, band)
			if got.Type != want[advice.Type] {
				t.Fatalf("%.1f s, window %v: page %q, wizard %q", tenths/10, win, advice.Type, got.Type)
			}
		}
	}
}

func TestDialinHalvesStepOnDirectionFlip(t *testing.T) {
	r1 := dr(20, 20)
	s1 := NextDialinGrind([]DialinRound{r1}, nil, nil)
	if s1.Type != "finer" || nextOf(t, s1) != 18.6 {
		t.Fatalf("round 1: %+v", s1)
	}
	s2 := NextDialinGrind([]DialinRound{r1, dr(18.6, 45)}, nil, nil)
	if s2.Type != "coarser" || !near(s2.Delta, 0.7) || !near(nextOf(t, s2), 19.3) {
		t.Fatalf("round 2: %+v", s2)
	}
}

func TestDialinKeepsStepWhenDirectionRepeats(t *testing.T) {
	s := NextDialinGrind([]DialinRound{dr(20, 20), dr(18.6, 22)}, nil, nil)
	if s.Type != "finer" || !near(s.Delta, -1.4) || !near(nextOf(t, s), 17.2) {
		t.Fatalf("got %+v", s)
	}
}

func TestDialinConvergesOnTwoHolds(t *testing.T) {
	s := NextDialinGrind([]DialinRound{dr(20, 28), dr(20, 29)}, nil, nil)
	if s.Type != "converged" || s.Reason != "dialin_converged_hold" || !s.Converged {
		t.Fatalf("got %+v", s)
	}
}

func TestDialinConvergesOnTwoHighScores(t *testing.T) {
	s := NextDialinGrind([]DialinRound{scored(dr(20, 20), 82), scored(dr(20.3, 20), 85)}, nil, nil)
	if s.Type != "converged" || s.Reason != "dialin_converged_score" || !s.Converged {
		t.Fatalf("got %+v", s)
	}
	far := NextDialinGrind([]DialinRound{scored(dr(20, 20), 82), scored(dr(21, 20), 85)}, nil, nil)
	if far.Converged {
		t.Fatalf("a grind move of 1 must not converge: %+v", far)
	}
}

func TestDialinSafetyValveAfterSixRounds(t *testing.T) {
	var rounds []DialinRound
	for i := 0; i < 6; i++ {
		rounds = append(rounds, scored(dr(20-float64(i)*0.1, 15), 50))
	}
	s := NextDialinGrind(rounds, nil, nil)
	if s.Type != "insufficient-data" || s.Reason != "dialin_safety_valve" || s.NextGrind != nil || !s.Converged {
		t.Fatalf("got %+v", s)
	}
}

func TestDialinChannelingRoundHoldsAndIsSkipped(t *testing.T) {
	ch := DialinRound{Grind: 20, Seconds: 20, Channeling: true}
	s := NextDialinGrind([]DialinRound{ch}, nil, nil)
	if s.Type != "hold" || s.Delta != 0 || nextOf(t, s) != 20 || s.Reason != "dialin_channeling" || s.Converged {
		t.Fatalf("got %+v", s)
	}
	mid := DialinRound{Grind: 18.6, Seconds: 99, Channeling: true}
	s3 := NextDialinGrind([]DialinRound{dr(20, 20), mid, dr(18.6, 22)}, nil, nil)
	if s3.Type != "finer" || !near(s3.Delta, -1.4) {
		t.Fatalf("got %+v", s3)
	}
}

func TestDialinNoExtractionRoundHoldsTheGrind(t *testing.T) {
	none := DialinRound{Grind: 20, Seconds: 3, NoExtraction: true}
	s := NextDialinGrind([]DialinRound{none}, nil, nil)
	if s.Type != "hold" || s.Delta != 0 || nextOf(t, s) != 20 || s.Reason != "dialin_no_extraction" || s.Converged {
		t.Fatalf("got %+v", s)
	}
	// It gives no direction and no step update: the round after it keeps the step.
	s3 := NextDialinGrind([]DialinRound{dr(20, 20), {Grind: 18.6, Seconds: 2, NoExtraction: true}, dr(18.6, 22)}, nil, nil)
	if s3.Type != "finer" || !near(s3.Delta, -1.4) {
		t.Fatalf("got %+v", s3)
	}
	onScale := NextDialinGrind([]DialinRound{dr(8.3, 20), {Grind: 8, Seconds: 1, NoExtraction: true}}, stepless09, nil)
	if onScale.Type != "hold" || nextOf(t, onScale) != 8 || onScale.Reason != "dialin_no_extraction" {
		t.Fatalf("got %+v", onScale)
	}
}

func TestDialinProfileWindowReplacesBand(t *testing.T) {
	band := &DialinBand{Low: 40, High: 48}
	hold := NextDialinGrind([]DialinRound{dr(10, 44)}, nil, band)
	if hold.Type != "hold" || nextOf(t, hold) != 10 || hold.Band != *band {
		t.Fatalf("got %+v", hold)
	}
	if s := NextDialinGrind([]DialinRound{dr(10, 44)}, nil, nil); s.Type != "coarser" || s.Band != defaultDialinBand {
		t.Fatalf("without a band: %+v", s)
	}
	finer := NextDialinGrind([]DialinRound{dr(10, 29)}, nil, band)
	if finer.Type != "finer" || nextOf(t, finer) >= 10 {
		t.Fatalf("got %+v", finer)
	}
	if s := NextDialinGrind([]DialinRound{dr(10, 44)}, nil, &DialinBand{Low: 48, High: 40}); s.Band != defaultDialinBand {
		t.Fatalf("an inverted window must fall back to 25-32: %+v", s)
	}
}

func TestDialinNoRounds(t *testing.T) {
	s := NextDialinGrind(nil, nil, nil)
	if s.Type != "insufficient-data" || s.Reason != "dialin_no_rounds" || s.NextGrind != nil || s.Converged {
		t.Fatalf("got %+v", s)
	}
}

func onGrid(s *grindscale.Scale, v float64) bool {
	steps := (v - s.Min) / s.Step
	return math.Abs(steps-math.Round(steps)) < 1e-9
}

func TestDialinSteppedDialMovesWholeClicks(t *testing.T) {
	rounds := []DialinRound{dr(33, 20)}
	for i := 0; i < 4; i++ {
		s := NextDialinGrind(rounds, stepped060, nil)
		next := nextOf(t, s)
		if next != math.Trunc(next) || next < 0 || next > 60 || math.Abs(s.Delta) < 1 {
			t.Fatalf("round %d: %+v", i, s)
		}
		rounds = append(rounds, dr(next, 20))
	}
}

func TestDialinSteplessDialMovesTenths(t *testing.T) {
	rounds := []DialinRound{dr(8.3, 20)}
	for i := 0; i < 4; i++ {
		next := nextOf(t, NextDialinGrind(rounds, stepless09, nil))
		if !onGrid(stepless09, next) || math.Abs(next-rounds[len(rounds)-1].Grind) < 0.1-1e-9 {
			t.Fatalf("round %d: next %v", i, next)
		}
		rounds = append(rounds, dr(next, 20))
	}
	mild := NextDialinGrind([]DialinRound{dr(8.3, 22)}, stepless09, nil)
	if mild.Delta != -0.2 || nextOf(t, mild) != 8.1 {
		t.Fatalf("mild: %+v", mild)
	}
}

func TestDialinThreeDialsThreeAnswers(t *testing.T) {
	rounds := []DialinRound{dr(8.3, 20)}
	if got := nextOf(t, NextDialinGrind(rounds, nil, nil)); got != 6.9 {
		t.Fatalf("no scale: %v", got)
	}
	if got := nextOf(t, NextDialinGrind(rounds, stepless09, nil)); got != 8 {
		t.Fatalf("stepless: %v", got)
	}
	if got := nextOf(t, NextDialinGrind(rounds, stepped060, nil)); got != 6 {
		t.Fatalf("stepped: %v", got)
	}
}

func TestDialinHoldsAtEitherEndOfRange(t *testing.T) {
	atMin := NextDialinGrind([]DialinRound{dr(0, 20)}, stepless09, nil)
	if atMin.Type != "hold" || atMin.Delta != 0 || nextOf(t, atMin) != 0 || atMin.Reason != "dialin_hold_repeat" {
		t.Fatalf("at min: %+v", atMin)
	}
	atMax := NextDialinGrind([]DialinRound{dr(9, 45)}, stepless09, nil)
	if atMax.Type != "hold" || nextOf(t, atMax) != 9 || atMax.Reason != "dialin_hold_repeat" {
		t.Fatalf("at max: %+v", atMax)
	}
}

func TestDialinKeepsOffScaleRoundInRange(t *testing.T) {
	if got := nextOf(t, NextDialinGrind([]DialinRound{dr(12, 20)}, stepless09, nil)); got > 9 {
		t.Fatalf("got %v", got)
	}
	if got := nextOf(t, NextDialinGrind([]DialinRound{dr(8.34, 20)}, stepless09, nil)); !onGrid(stepless09, got) {
		t.Fatalf("got %v", got)
	}
}

func TestDialinScaleKeepsChannelingHoldAndValve(t *testing.T) {
	if s := NextDialinGrind([]DialinRound{{Grind: 8.3, Seconds: 20, Channeling: true}}, stepless09, nil); s.Type != "hold" {
		t.Fatalf("channeling: %+v", s)
	}
	if s := NextDialinGrind([]DialinRound{dr(8.3, 28), dr(8.3, 29)}, stepless09, nil); s.Type != "converged" {
		t.Fatalf("holds: %+v", s)
	}
	var long []DialinRound
	for _, g := range []float64{10, 9, 8, 7, 6, 5} {
		long = append(long, dr(g, 20))
	}
	if s := NextDialinGrind(long, stepped060, nil); s.Type != "insufficient-data" || s.Reason != "dialin_safety_valve" {
		t.Fatalf("valve: %+v", s)
	}
}

func TestDialinHighScoresOneStepApartOnScale(t *testing.T) {
	one := NextDialinGrind([]DialinRound{scored(dr(8.3, 20), 85), scored(dr(8.4, 20), 85)}, stepless09, nil)
	if !one.Converged {
		t.Fatalf("one step apart: %+v", one)
	}
	three := NextDialinGrind([]DialinRound{scored(dr(8.3, 20), 85), scored(dr(8.6, 20), 85)}, stepless09, nil)
	if three.Converged {
		t.Fatalf("three steps apart: %+v", three)
	}
}

func TestDialinSavedScaleStepsFromEight(t *testing.T) {
	rounds := []DialinRound{dr(8, 20)}
	if s := NextDialinGrind(rounds, stepped060, nil); nextOf(t, s) != 6 || s.Delta != -2 {
		t.Fatalf("stepped: %+v", s)
	}
	if s := NextDialinGrind(rounds, stepless09, nil); nextOf(t, s) != 7.7 || s.Delta != -0.3 {
		t.Fatalf("stepless: %+v", s)
	}
}

func TestDialinRingDialMovesWholeHalfQuarterTicks(t *testing.T) {
	ring := func(resolution float64, stepless bool) *grindscale.Scale {
		return grindscale.Parse(map[string]any{
			"type":  "dial",
			"parts": []any{map[string]any{"count": nil, "start": 0.0}, map[string]any{"count": 6.0, "labels": "number"}},
			"min":   "0.0", "max": "12.5", "stepless": stepless, "resolution": resolution,
		})
	}
	for _, c := range []struct {
		scale *grindscale.Scale
		per   float64
	}{{ring(1, false), 1}, {ring(2, true), 2}, {ring(4, true), 4}} {
		if c.scale == nil {
			t.Fatal("ring scale did not parse")
		}
		next := nextOf(t, NextDialinGrind([]DialinRound{dr(51, 20)}, c.scale, nil))
		if next*c.per != math.Trunc(next*c.per) || next >= 51 {
			t.Fatalf("resolution %v: next %v", c.per, next)
		}
	}
}

func TestDialinNextGrindRouteSkipsShotWithoutExtraction(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	dur := int64(200)
	full := fullScoreShot(200)
	insertShot(t, sqlDB, 1, 1_700_000_000, &dur, "P", map[string]any{"datapoints": full["datapoints"]}, map[string]any{"dose": 18.0})
	zero := make([]any, 20)
	times := make([]any, 20)
	for i := range zero {
		zero[i] = 0.0
		times[i] = float64(i) * 10
	}
	insertShot(t, sqlDB, 2, 1_700_000_100, &dur, "P", map[string]any{"datapoints": map[string]any{"pressure": zero, "timeInShot": times}}, nil)
	post := func(body string) (int, DialinSuggestion) {
		req := httptest.NewRequest(http.MethodPost, "/api/dialin/next-grind", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()
		newMux(h).ServeHTTP(rec, req)
		var out DialinSuggestion
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	code, s := post(`{"grinder":"","band":null,"rounds":[{"shotId":1,"grindSetting":20}]}`)
	if code != http.StatusOK || s.Type != "finer" || s.NextGrind == nil {
		t.Fatalf("a 20 s shot must go finer: %d %+v", code, s)
	}
	code, s = post(`{"grinder":"","rounds":[{"shotId":1,"grindSetting":20},{"shotId":2,"grindSetting":18.6}]}`)
	if code != http.StatusOK || s.Type != "hold" || s.Reason != "dialin_no_extraction" || s.NextGrind == nil || *s.NextGrind != 18.6 {
		t.Fatalf("a shot without extraction must hold: %d %+v", code, s)
	}
	if code, _ := post(`{"rounds":[{"shotId":0,"grindSetting":1}]}`); code != http.StatusBadRequest {
		t.Fatalf("shot id 0: %d", code)
	}
}
