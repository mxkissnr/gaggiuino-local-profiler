package analytics

import (
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// Ported from the browser tests this package replaces, slice 6/14 of #2320:
//
//   - test/analytics-bean-shelf.test.ts: _computeBeanRanking's shelf fields
//     (bean id, best, 100-count, first good shot, average time, trend) and
//     _sortBeanShelfRows' order (TestBeanRowsOrder).
//   - test/analytics-new-charts.test.ts: grouping, counting shots, averaging
//     scores, ignoring shots without a bean, the newest grind and the trend
//     window (TestBeanRowsCountAndAverage, TestBeanRowsLastGrindIsNewest,
//     TestBeanRowsTrend).
//   - test/analytics-bean-ranking-by-id.test.ts: one row for a renamed bean
//     grouped by its resolved id (#1625), plus the same grouping in the
//     dial-in progression (TestBeanRowsMergeRenamedBean,
//     TestDialinGroupsByBeanKey).
//
// Those TypeScript files stay untouched in this slice; slice 7 switches the
// page to the report, and the last slice of #2320 deletes their code.
//
// beanShot is a Sample of the bean key/name at ts with score.
func beanShot(id, ts int64, key, name string, score *int) Sample {
	return Sample{ID: id, Timestamp: ts, BeanKey: key, BeanName: name, Score: score}
}

func TestBeanRowsCountAndAverage(t *testing.T) {
	page := []Sample{
		beanShot(1, 10, "name:a", "A", intPtr(80)),
		beanShot(2, 20, "name:a", "A", intPtr(90)),
		beanShot(3, 30, "name:a", "A", intPtr(70)),
		beanShot(4, 40, "name:b", "B", intPtr(60)),
		{ID: 5, Timestamp: 50},
	}

	rows := beanRowsOf(page)
	if len(rows) != 2 {
		t.Fatalf("len(rows) = %d, want 2 (a shot without a bean is in no row)", len(rows))
	}
	if rows[0].Name != "A" || rows[0].Shots != 3 || rows[0].AvgScore == nil || *rows[0].AvgScore != 80 {
		t.Fatalf("row A = %+v, want 3 shots and avgScore 80", rows[0])
	}
	if rows[1].Name != "B" || rows[1].Shots != 1 || rows[1].AvgScore == nil || *rows[1].AvgScore != 60 {
		t.Fatalf("row B = %+v, want 1 shot and avgScore 60", rows[1])
	}
}

func TestBeanRowsMergeRenamedBean(t *testing.T) {
	lib := library.Library{Beans: []library.Entity{{"id": float64(1), "name": "Kenia AA"}}}
	page, err := NewService(fakeShots{
		{shot: shots.Shot{"id": int64(1), "timestamp": jan2026 + 1, "duration": 300.0,
			"annotation": map[string]any{"beanId": float64(1), "coffee": "Kenia"}}},
		{shot: shots.Shot{"id": int64(2), "timestamp": jan2026 + 2, "duration": 300.0,
			"annotation": map[string]any{"beanId": float64(1), "coffee": "Kenia AA"}}},
	}, fakeLibrary{lib: lib}).Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples: %v", err)
	}

	rows := beanRowsOf(page)
	if len(rows) != 1 {
		t.Fatalf("len(rows) = %d, want 1 (both names share the library bean)", len(rows))
	}
	row := rows[0]
	if row.Name != "Kenia AA" || row.Shots != 2 || row.BeanID == nil || *row.BeanID != 1 {
		t.Fatalf("row = %+v, want Kenia AA, 2 shots, beanId 1", row)
	}
}

func TestBeanRowsBestHundredsFirstGood(t *testing.T) {
	page := []Sample{
		beanShot(1, 10, "name:a", "A", intPtr(60)),
		beanShot(2, 20, "name:a", "A", intPtr(85)),
		beanShot(3, 30, "name:a", "A", intPtr(100)),
		beanShot(4, 40, "name:a", "A", intPtr(100)),
	}
	rows := beanRowsOf(page)
	if len(rows) != 1 {
		t.Fatalf("len(rows) = %d, want 1", len(rows))
	}
	row := rows[0]
	if row.Best == nil || *row.Best != 100 {
		t.Fatalf("best = %v, want 100", row.Best)
	}
	if row.Hundreds != 2 {
		t.Fatalf("hundreds = %d, want 2", row.Hundreds)
	}
	if row.FirstGood == nil || *row.FirstGood != 2 {
		t.Fatalf("firstGood = %v, want 2", row.FirstGood)
	}

	unscored := beanRowsOf([]Sample{beanShot(1, 10, "name:a", "A", nil)})
	if len(unscored) != 1 {
		t.Fatalf("len(unscored) = %d, want 1", len(unscored))
	}
	if unscored[0].Best != nil || unscored[0].FirstGood != nil || unscored[0].AvgScore != nil {
		t.Fatalf("unscored row = %+v, want nil best, firstGood and avgScore", unscored[0])
	}
}

func TestBeanRowsAvgTimeIgnoresShortShots(t *testing.T) {
	page := []Sample{
		{ID: 1, Timestamp: 10, BeanKey: "name:a", BeanName: "A", DurationS: floatPtr(4)},
		{ID: 2, Timestamp: 20, BeanKey: "name:a", BeanName: "A", DurationS: floatPtr(28)},
		{ID: 3, Timestamp: 30, BeanKey: "name:a", BeanName: "A", DurationS: floatPtr(30)},
	}
	rows := beanRowsOf(page)
	if rows[0].AvgTime == nil || *rows[0].AvgTime != 29 {
		t.Fatalf("avgTime = %v, want 29 (the 4 s shot is noise)", rows[0].AvgTime)
	}

	short := beanRowsOf([]Sample{
		{ID: 1, Timestamp: 10, BeanKey: "name:a", BeanName: "A", DurationS: floatPtr(4)},
		{ID: 2, Timestamp: 20, BeanKey: "name:a", BeanName: "A", DurationS: floatPtr(3)},
	})
	if short[0].AvgTime != nil {
		t.Fatalf("avgTime with only short shots = %v, want nil", short[0].AvgTime)
	}
}

func TestBeanRowsLastGrindIsNewest(t *testing.T) {
	page := []Sample{
		{ID: 1, Timestamp: 10, BeanKey: "name:a", BeanName: "A", Grind: "10"},
		{ID: 3, Timestamp: 30, BeanKey: "name:a", BeanName: "A"},
		{ID: 2, Timestamp: 20, BeanKey: "name:a", BeanName: "A", Grind: "12"},
	}
	rows := beanRowsOf(page)
	if rows[0].LastGrind == nil || *rows[0].LastGrind != "12" {
		t.Fatalf("lastGrind = %v, want 12 (the newest shot carries no grind)", rows[0].LastGrind)
	}
}

func TestBeanRowsTrend(t *testing.T) {
	three := []Sample{
		beanShot(1, 10, "name:a", "A", intPtr(70)),
		beanShot(2, 20, "name:a", "A", intPtr(80)),
		beanShot(3, 30, "name:a", "A", intPtr(90)),
	}
	if got := beanRowsOf(three)[0].Trend; got != nil {
		t.Fatalf("trend with three scored shots = %v, want nil", got)
	}

	var rising []Sample
	for i := 0; i < 5; i++ {
		rising = append(rising, beanShot(int64(i+1), int64(10*(i+1)), "name:a", "A", intPtr(70)))
	}
	for i := 5; i < 10; i++ {
		rising = append(rising, beanShot(int64(i+1), int64(10*(i+1)), "name:a", "A", intPtr(80)))
	}
	if got := beanRowsOf(rising)[0].Trend; got == nil || *got != 10 {
		t.Fatalf("trend = %v, want 10 (the newest five score 10 above the five before)", got)
	}

	four := []Sample{
		beanShot(1, 10, "name:a", "A", intPtr(70)),
		beanShot(2, 20, "name:a", "A", intPtr(70)),
		beanShot(3, 30, "name:a", "A", intPtr(80)),
		beanShot(4, 40, "name:a", "A", intPtr(80)),
	}
	if got := beanRowsOf(four)[0].Trend; got != nil {
		t.Fatalf("trend with four scored shots = %v, want nil (no previous five)", got)
	}
}

func TestBeanRowsOrder(t *testing.T) {
	page := []Sample{
		beanShot(1, 10, "name:a", "A", intPtr(90)),
		beanShot(2, 20, "name:b", "B", nil),
		beanShot(3, 30, "name:c", "C", intPtr(80)),
	}
	rows := beanRowsOf(page)
	if len(rows) != 3 {
		t.Fatalf("len(rows) = %d, want 3", len(rows))
	}
	if rows[0].Name != "A" || rows[1].Name != "C" || rows[2].Name != "B" {
		t.Fatalf("order = %s, %s, %s, want A, C, B (null average last)", rows[0].Name, rows[1].Name, rows[2].Name)
	}

	equal := []Sample{
		beanShot(1, 10, "name:few", "Few", intPtr(80)),
		beanShot(2, 20, "name:many", "Many", intPtr(80)),
		beanShot(3, 30, "name:many", "Many", intPtr(80)),
		beanShot(4, 40, "name:many", "Many", intPtr(80)),
	}
	ordered := beanRowsOf(equal)
	if ordered[0].Name != "Many" || ordered[1].Name != "Few" {
		t.Fatalf("equal averages order = %s, %s, want Many then Few (more shots first)", ordered[0].Name, ordered[1].Name)
	}
}

func TestDialinGroupsByBeanKey(t *testing.T) {
	lib := library.Library{Beans: []library.Entity{{"id": float64(1), "name": "Kenia AA"}}}
	page, err := NewService(fakeShots{
		{shot: shots.Shot{"id": int64(1), "timestamp": jan2026 + 30, "duration": 300.0,
			"annotation": map[string]any{"beanId": float64(1), "coffee": "Kenia", "grindSetting": "12"}}, score: intPtr(70)},
		{shot: shots.Shot{"id": int64(2), "timestamp": jan2026 + 10, "duration": 300.0,
			"annotation": map[string]any{"beanId": float64(1), "coffee": "Kenia AA", "grindSetting": "11"}}, score: intPtr(80)},
		{shot: shots.Shot{"id": int64(3), "timestamp": jan2026 + 20, "duration": 300.0,
			"annotation": map[string]any{"coffee": "Gamma"}}},
	}, fakeLibrary{lib: lib}).Samples(0, nil)
	if err != nil {
		t.Fatalf("Samples: %v", err)
	}

	dialin := dialinOf(page)
	if len(dialin) != 2 {
		t.Fatalf("len(dialin) = %d, want 2", len(dialin))
	}
	if dialin[0].Name != "Gamma" || dialin[1].Name != "Kenia AA" {
		t.Fatalf("order = %q, %q, want Gamma then Kenia AA (lower-cased name)", dialin[0].Name, dialin[1].Name)
	}
	if len(dialin[0].Shots) != 1 || dialin[0].Shots[0].ID != 3 {
		t.Fatalf("Gamma shots = %+v, want just shot 3", dialin[0].Shots)
	}
	if len(dialin[1].Shots) != 2 {
		t.Fatalf("len(Kenia AA shots) = %d, want 2 (both names of the renamed bean)", len(dialin[1].Shots))
	}
	if dialin[1].Shots[0].ID != 2 || dialin[1].Shots[1].ID != 1 {
		t.Fatalf("Kenia AA shots = %+v, want oldest first (2 then 1)", dialin[1].Shots)
	}
	if dialin[1].Shots[0].Grind == nil || *dialin[1].Shots[0].Grind != 11 {
		t.Fatalf("first grind = %v, want 11", dialin[1].Shots[0].Grind)
	}
	if dialin[1].Shots[1].Grind == nil || *dialin[1].Shots[1].Grind != 12 {
		t.Fatalf("second grind = %v, want 12", dialin[1].Shots[1].Grind)
	}
}
