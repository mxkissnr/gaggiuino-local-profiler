package shots

import (
	"math"
	"testing"
)

// TestReadAnnotationRating: only a whole number from 1 to 5 is a rating.
func TestReadAnnotationRating(t *testing.T) {
	for _, tt := range []struct {
		in   any
		want int
	}{
		{float64(3), 3}, {int64(5), 5}, {4, 4},
		{3.5, 0}, {float64(0), 0}, {float64(6), 0}, {math.NaN(), 0}, {"4", 0}, {nil, 0},
	} {
		if got := ReadAnnotation(map[string]any{"rating": tt.in}).Rating; got != tt.want {
			t.Errorf("rating %#v reads as %d, want %d", tt.in, got, tt.want)
		}
	}
}

// TestReadAnnotationMixedTypes (#2571): an amount stored as text and a grind
// setting stored as a number read like their usual form.
func TestReadAnnotationMixedTypes(t *testing.T) {
	usual := ReadAnnotation(map[string]any{"dose": 18.3, "tds": 8.9, "grindSetting": "21.5"})
	other := ReadAnnotation(map[string]any{"dose": "18.3", "tds": " 8.9 ", "grindSetting": 21.5})
	if usual.Dose != 18.3 || usual.TDS != 8.9 || usual.GrindSetting != "21.5" {
		t.Fatalf("usual form reads as %+v", usual)
	}
	if other.Dose != usual.Dose || other.TDS != usual.TDS || other.GrindSetting != usual.GrindSetting {
		t.Errorf("other form reads as %+v, want %+v", other, usual)
	}
	for _, bad := range []any{"", "abc", -1.0, float64(0), nil, true, math.Inf(1), math.NaN()} {
		if got := ReadAnnotation(map[string]any{"dose": bad}).Dose; got != 0 {
			t.Errorf("dose %#v reads as %v, want 0", bad, got)
		}
	}
}

// TestReadAnnotationIDs: an id is a positive whole number.
func TestReadAnnotationIDs(t *testing.T) {
	for _, bad := range []any{nil, "12", 1.5, float64(0), float64(-3), math.Inf(1), math.NaN(), 1e300} {
		if got := ReadAnnotation(map[string]any{"beanId": bad}).BeanID; got != 0 {
			t.Errorf("beanId %#v reads as %d, want 0", bad, got)
		}
	}
	if got := ReadAnnotation(map[string]any{"beanId": 1797930731141.0}).BeanID; got != 1797930731141 {
		t.Errorf("beanId reads as %d", got)
	}
}

// TestPatchAnnotationTextDoseCounts (#2571): a dose sent as text is accepted,
// so it has to give a ratio and is stored as a number.
func TestPatchAnnotationTextDoseCounts(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1_700_000_000, nil, "V60", map[string]any{"datapoints": map[string]any{
		"timeInShot": []any{0.0, 100.0, 280.0}, "pressure": []any{20.0, 90.0, 80.0}, "shotWeight": []any{0.0, 100.0, 360.0},
	}}, nil)
	ann, err := NewService(repo).PatchAnnotation(1, map[string]any{"dose": "18"})
	if err != nil {
		t.Fatal(err)
	}
	if ann["dose"] != float64(18) {
		t.Errorf("stored dose = %#v, want the number 18", ann["dose"])
	}
	shot, err := repo.FindByID(1)
	if err != nil {
		t.Fatal(err)
	}
	if m := ComputeShotMetrics(shot); !m.HasRatio || m.Ratio != 2 {
		t.Errorf("ratio = %v (%v), want 2", m.Ratio, m.HasRatio)
	}
}
