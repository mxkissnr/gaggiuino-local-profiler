package analytics

import (
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// Ported from collectWorldMapData in test/analytics-world-map*.test.ts, slice
// 1/8 of #2382: the countries' weighted shot counts, their scores and beans,
// and one point per brewed bean in library order.

func beanRef(id int64) *int64 { return &id }

func TestWorldMapSplitsBlendsByShare(t *testing.T) {
	beans := []library.Entity{
		{"id": float64(1), "name": "Yirga", "origins": []any{map[string]any{"code": "ET"}}},
		{"id": float64(4), "name": "Blend", "origins": []any{
			map[string]any{"code": "ET", "percent": float64(70)},
			map[string]any{"code": "KE", "percent": float64(30)},
		}},
	}
	page := []Sample{
		{ID: 1, BeanID: beanRef(1), Score: intPtr(80)},
		{ID: 2, BeanID: beanRef(1), Score: intPtr(90)},
		{ID: 3, BeanID: beanRef(4), Score: intPtr(70)},
	}

	got := worldMapOf(page, beans)

	if len(got.Countries) != 2 || got.Countries[0].Code != "ET" || got.Countries[1].Code != "KE" {
		t.Fatalf("countries = %+v, want [ET, KE]", got.Countries)
	}
	et := got.Countries[0]
	if et.Shots != 2.7 {
		t.Fatalf("ET shots = %v, want 2.7", et.Shots)
	}
	if et.AvgScore == nil || *et.AvgScore != 80 {
		t.Fatalf("ET avgScore = %v, want 80", et.AvgScore)
	}
	if len(et.Beans) != 2 || et.Beans[0].Name != "Yirga" || et.Beans[0].Shots != 2 {
		t.Fatalf("ET beans = %+v, want Yirga with 2 shots first", et.Beans)
	}
	if et.Beans[1].Name != "Blend" || et.Beans[1].Shots != 0.7 || et.Beans[1].AvgScore == nil || *et.Beans[1].AvgScore != 70 {
		t.Fatalf("ET blend = %+v, want 0.7 shots and avgScore 70", et.Beans[1])
	}
	ke := got.Countries[1]
	if ke.Shots != 0.3 || ke.AvgScore == nil || *ke.AvgScore != 70 {
		t.Fatalf("KE = %+v, want 0.3 shots and avgScore 70", ke)
	}
}

func TestWorldMapSplitsEquallyWithoutPercent(t *testing.T) {
	beans := []library.Entity{
		{"id": float64(1), "name": "Two", "origins": []any{
			map[string]any{"code": "ET"},
			map[string]any{"code": "CO"},
		}},
	}
	page := []Sample{{ID: 1, BeanID: beanRef(1), Score: intPtr(80)}}

	got := worldMapOf(page, beans)

	if len(got.Countries) != 2 {
		t.Fatalf("countries = %+v, want ET and CO", got.Countries)
	}
	for _, c := range got.Countries {
		if c.Shots != 0.5 {
			t.Fatalf("%s shots = %v, want 0.5", c.Code, c.Shots)
		}
	}
}

func TestWorldMapShowsOnlyBrewedBeans(t *testing.T) {
	beans := []library.Entity{
		{"id": float64(1), "name": "Unbrewed", "origins": []any{map[string]any{"code": "ET"}}},
		{"id": float64(2), "name": "NoOrigin"},
	}
	page := []Sample{
		{ID: 1, BeanID: beanRef(2)},
		{ID: 2, BeanID: nil},
	}

	got := worldMapOf(page, beans)

	if got.Countries == nil || len(got.Countries) != 0 {
		t.Fatalf("countries = %+v, want an empty non-nil slice", got.Countries)
	}
	if got.Points == nil || len(got.Points) != 0 {
		t.Fatalf("points = %+v, want an empty non-nil slice", got.Points)
	}
}

func TestWorldMapPointsInLibraryOrder(t *testing.T) {
	beans := []library.Entity{
		{"id": float64(2), "name": "B", "origins": []any{map[string]any{"code": "CO"}},
			"location": map[string]any{"lat": float64(2.5), "lon": float64(-76.1)}, "region": "Huila"},
		{"id": float64(1), "name": "A", "origins": []any{map[string]any{"code": "ET"}}},
	}
	page := []Sample{
		{ID: 1, BeanID: beanRef(1)},
		{ID: 2, BeanID: beanRef(2)},
		{ID: 3, BeanID: beanRef(1)},
	}

	got := worldMapOf(page, beans)

	if len(got.Points) != 2 {
		t.Fatalf("points = %+v, want two", got.Points)
	}
	b := got.Points[0]
	if b.BeanID != 2 || b.Name != "B" || b.Code != "CO" || b.Region != "Huila" || b.Shots != 1 {
		t.Fatalf("point B = %+v, want CO/Huila with 1 shot", b)
	}
	if b.Lat == nil || *b.Lat != 2.5 || b.Lon == nil || *b.Lon != -76.1 {
		t.Fatalf("point B location = %v, %v, want 2.5, -76.1", b.Lat, b.Lon)
	}
	a := got.Points[1]
	if a.BeanID != 1 || a.Code != "ET" || a.Shots != 2 {
		t.Fatalf("point A = %+v, want ET with 2 shots", a)
	}
	if a.Lat != nil || a.Lon != nil {
		t.Fatalf("point A location = %v, %v, want nil", a.Lat, a.Lon)
	}
}

func TestWorldMapReadsLegacyOrigin(t *testing.T) {
	beans := []library.Entity{{"id": float64(1), "name": "Old", "origin": "BR"}}
	page := []Sample{{ID: 1, BeanID: beanRef(1)}}

	got := worldMapOf(page, beans)

	if len(got.Countries) != 1 || got.Countries[0].Code != "BR" || got.Countries[0].Shots != 1 {
		t.Fatalf("countries = %+v, want BR with 1 shot", got.Countries)
	}
}

func TestReportCarriesWorldMapForThePeriod(t *testing.T) {
	lib := library.Library{Beans: []library.Entity{
		{"id": float64(1), "name": "Yirga", "origins": []any{map[string]any{"code": "ET"}}},
		{"id": float64(2), "name": "Huila", "origins": []any{map[string]any{"code": "CO"}}},
	}}
	now := time.Unix(jan2026+40*86400, 0)
	svc := NewService(fakeShots{
		{shot: shots.Shot{"id": int64(1), "timestamp": now.Unix() - 86400, "duration": 300.0,
			"annotation": map[string]any{"beanId": float64(1), "coffee": "Yirga"}}},
		{shot: shots.Shot{"id": int64(2), "timestamp": now.Unix() - 40*86400, "duration": 300.0,
			"annotation": map[string]any{"beanId": float64(2), "coffee": "Huila"}}},
	}, fakeLibrary{lib: lib})

	last30, err := svc.Report(Query{Days: 30}, now)
	if err != nil {
		t.Fatalf("Report(days 30): %v", err)
	}
	if len(last30.WorldMap.Countries) != 1 || last30.WorldMap.Countries[0].Code != "ET" {
		t.Fatalf("days 30 countries = %+v, want only ET", last30.WorldMap.Countries)
	}

	all, err := svc.Report(Query{Days: 0}, now)
	if err != nil {
		t.Fatalf("Report(days 0): %v", err)
	}
	if len(all.WorldMap.Countries) != 2 {
		t.Fatalf("days 0 countries = %+v, want ET and CO", all.WorldMap.Countries)
	}
}
