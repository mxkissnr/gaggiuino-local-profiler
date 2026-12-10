package analytics

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// dialinSample is one sample with only the fields these tests read.
func dialinSample(id, ts int64, beanKey, beanName, coffee string) Sample {
	return Sample{ID: id, Timestamp: ts, BeanKey: beanKey, BeanName: beanName, Coffee: coffee}
}

// TestDialinBeanOptionsNewestFirst keeps one option per bean group, most recently used first.
func TestDialinBeanOptionsNewestFirst(t *testing.T) {
	page := dialinPageOf([]Sample{
		dialinSample(1, 1, "id:1", "A", ""),
		dialinSample(2, 2, "id:2", "B", ""),
		dialinSample(3, 3, "", "", "mix"),
		dialinSample(4, 4, "id:1", "A", ""),
	}, "", 5)
	if len(page.Beans) != 2 {
		t.Fatalf("beans = %+v, want two", page.Beans)
	}
	if page.Beans[0].Key != "id:1" || page.Beans[0].Label != "A" {
		t.Fatalf("first bean = %+v, want id:1/A (most recently used)", page.Beans[0])
	}
	if page.Beans[1].Key != "id:2" || page.Beans[1].Label != "B" {
		t.Fatalf("second bean = %+v, want id:2/B", page.Beans[1])
	}
}

// TestDialinBeanKeyFallsBack pins the shown bean: the choice while it exists, else the newest shot's bean, else all.
func TestDialinBeanKeyFallsBack(t *testing.T) {
	samples := []Sample{
		dialinSample(1, 1, "id:1", "A", ""),
		dialinSample(2, 2, "id:2", "B", ""),
	}
	if got := dialinPageOf(samples, "", 5).Bean; got != "id:2" {
		t.Fatalf("no choice = %q, want the newest shot's bean id:2", got)
	}
	if got := dialinPageOf(samples, "id:gone", 5).Bean; got != "id:2" {
		t.Fatalf("unknown choice = %q, want the newest shot's bean id:2", got)
	}
	if got := dialinPageOf(samples, DialinAllBeans, 5).Bean; got != DialinAllBeans {
		t.Fatalf("all choice = %q, want all", got)
	}
	mixed := []Sample{dialinSample(1, 1, "", "", "mix")}
	if got := dialinPageOf(mixed, "", 5).Bean; got != DialinAllBeans {
		t.Fatalf("newest without a bean = %q, want all", got)
	}
}

// TestDialinShotsKeepTheBeanAndCount keeps the shown bean's newest n rows.
func TestDialinShotsKeepTheBeanAndCount(t *testing.T) {
	var samples []Sample
	for i := int64(1); i <= 6; i++ {
		samples = append(samples, dialinSample(i, i, "id:1", "A", ""))
	}
	for i := int64(7); i <= 8; i++ {
		samples = append(samples, dialinSample(i, i, "id:2", "B", ""))
	}

	a := dialinPageOf(samples, "id:1", 5)
	if len(a.Shots) != 5 {
		t.Fatalf("chosen A n=5 rows = %d, want 5", len(a.Shots))
	}
	for i, row := range a.Shots {
		if row.Bean != "A" {
			t.Fatalf("row %d bean = %q, want A", i, row.Bean)
		}
	}
	if a.Shots[0].ID != 6 || a.Shots[4].ID != 2 {
		t.Fatalf("A rows = %d..%d newest first, want 6..2", a.Shots[0].ID, a.Shots[4].ID)
	}

	all := dialinPageOf(samples, DialinAllBeans, 3)
	if len(all.Shots) != 3 {
		t.Fatalf("all n=3 rows = %d, want 3", len(all.Shots))
	}
	if all.Shots[0].ID != 8 || all.Shots[2].ID != 6 {
		t.Fatalf("all rows = %d..%d, want the 3 newest 8..6", all.Shots[0].ID, all.Shots[2].ID)
	}
}

// TestDialinGrindDirection pins the arrow: only within one grinder, by the number.
func TestDialinGrindDirection(t *testing.T) {
	grind := func(v float64) *float64 { return &v }
	dir := func(newer, older Sample) string {
		return dialinPageOf([]Sample{newer, older}, "", 5).Shots[0].GrindDir
	}

	older := dialinSample(1, 1, "id:1", "A", "")
	older.GrindNum, older.Grinder = grind(2.5), "G"

	down := dialinSample(2, 2, "id:1", "A", "")
	down.GrindNum, down.Grinder = grind(2.0), "G"
	if got := dir(down, older); got != "down" {
		t.Fatalf("2.0 newer than 2.5 = %q, want down", got)
	}

	up := dialinSample(2, 2, "id:1", "A", "")
	up.GrindNum, up.Grinder = grind(3.0), "G"
	if got := dir(up, older); got != "up" {
		t.Fatalf("3.0 newer than 2.5 = %q, want up", got)
	}

	other := dialinSample(2, 2, "id:1", "A", "")
	other.GrindNum, other.Grinder = grind(2.0), "Other"
	if got := dir(other, older); got != "" {
		t.Fatalf("different grinder = %q, want empty", got)
	}

	noGrind := dialinSample(2, 2, "id:1", "A", "")
	noGrind.Grinder = "G"
	if got := dir(noGrind, older); got != "" {
		t.Fatalf("newer without a grind = %q, want empty", got)
	}

	olderNoGrind := dialinSample(1, 1, "id:1", "A", "")
	olderNoGrind.Grinder = "G"
	if got := dir(down, olderNoGrind); got != "" {
		t.Fatalf("older without a grind = %q, want empty", got)
	}

	page := dialinPageOf([]Sample{down, older}, "", 5)
	if page.Shots[1].GrindDir != "" {
		t.Fatalf("oldest row direction = %q, want empty", page.Shots[1].GrindDir)
	}
}

// TestDialinRowsTakeYieldFromMetrics takes dose, yield and ratio from the shot metrics, never the row weight.
func TestDialinRowsTakeYieldFromMetrics(t *testing.T) {
	dose, yield, ratio := 18.0, 36.0, 2.0
	s := dialinSample(1, 1, "id:1", "A", "")
	s.Dose, s.Yield, s.Ratio = &dose, &yield, &ratio

	page := dialinPageOf([]Sample{s}, "", 5)
	row := page.Shots[0]
	if row.Dose == nil || *row.Dose != dose || row.Yield == nil || *row.Yield != yield || row.Ratio == nil || *row.Ratio != ratio {
		t.Fatalf("row = %+v, want dose 18, yield 36, ratio 2", row)
	}

	mixed := dialinPageOf([]Sample{dialinSample(2, 2, "", "", "House blend")}, DialinAllBeans, 5)
	if mixed.Shots[0].Bean != "House blend" {
		t.Fatalf("mixed shot bean = %q, want its coffee name", mixed.Shots[0].Bean)
	}
}

// TestDialinSharedValues keeps only the values every shown row agrees on; bean only while all beans show.
func TestDialinSharedValues(t *testing.T) {
	samples := []Sample{
		dialinSample(1, 1, "id:1", "A", ""),
		dialinSample(2, 2, "id:1", "A", ""),
	}
	samples[0].Profile, samples[0].Grinder = "P", "G"
	samples[1].Profile, samples[1].Grinder = "P", "G"

	all := dialinPageOf(samples, DialinAllBeans, 5)
	if all.Shared.Profile != "P" || all.Shared.Grinder != "G" || all.Shared.Bean != "A" {
		t.Fatalf("all-beans shared = %+v, want P/G/A", all.Shared)
	}

	one := dialinPageOf(samples, "id:1", 5)
	if one.Shared.Profile != "P" || one.Shared.Grinder != "G" {
		t.Fatalf("chosen-bean shared = %+v, want P/G", one.Shared)
	}
	if one.Shared.Bean != "" {
		t.Fatalf("chosen-bean shared bean = %q, want empty (the picker shows it)", one.Shared.Bean)
	}

	samples[1].Grinder = "Other"
	if got := dialinPageOf(samples, "id:1", 5).Shared.Grinder; got != "" {
		t.Fatalf("differing grinder = %q, want empty", got)
	}
}

// TestDialinVerdictRisingSequenceIsClose reads 80/70/60 as close with seq [60 70 80] and trend 20.
func TestDialinVerdictRisingSequenceIsClose(t *testing.T) {
	v := dialinVerdictOf([]*int{intPtr(80), intPtr(70), intPtr(60)}, false)
	if v.Kind != "close" {
		t.Fatalf("kind = %q, want close", v.Kind)
	}
	if v.Newest == nil || *v.Newest != 80 {
		t.Fatalf("newest = %v, want 80", v.Newest)
	}
	if v.Trend == nil || *v.Trend != 20 {
		t.Fatalf("trend = %v, want 20", v.Trend)
	}
	if len(v.Seq) != 3 || v.Seq[0] != 60 || v.Seq[1] != 70 || v.Seq[2] != 80 {
		t.Fatalf("seq = %v, want [60 70 80]", v.Seq)
	}
}

// TestDialinVerdictThreeGreatIsDialled needs three scores at the great step for dialled.
func TestDialinVerdictThreeGreatIsDialled(t *testing.T) {
	v := dialinVerdictOf([]*int{intPtr(90), intPtr(92), intPtr(88)}, false)
	if v.Kind != "dialled" {
		t.Fatalf("kind = %q, want dialled", v.Kind)
	}
}

// TestDialinVerdictNewestBelowGoodIsOff reads a newest score below the good step as off.
func TestDialinVerdictNewestBelowGoodIsOff(t *testing.T) {
	v := dialinVerdictOf([]*int{intPtr(70), intPtr(90), intPtr(95)}, false)
	if v.Kind != "off" {
		t.Fatalf("kind = %q, want off", v.Kind)
	}
	if v.Trend == nil || *v.Trend != -25 {
		t.Fatalf("trend = %v, want -25", v.Trend)
	}
}

// TestDialinVerdictAllBeansIsLast pins last: every bean shown, nothing scored, or a single score.
func TestDialinVerdictAllBeansIsLast(t *testing.T) {
	all := dialinVerdictOf([]*int{intPtr(90), intPtr(95)}, true)
	if all.Kind != "last" {
		t.Fatalf("all-beans kind = %q, want last", all.Kind)
	}

	none := dialinVerdictOf([]*int{nil, nil}, false)
	if none.Kind != "last" || none.Newest != nil || none.Trend != nil {
		t.Fatalf("unscored verdict = %+v, want last with nil newest and trend", none)
	}
	if none.Seq == nil || len(none.Seq) != 0 {
		t.Fatalf("unscored seq = %v, want an empty non-nil slice", none.Seq)
	}

	one := dialinVerdictOf([]*int{intPtr(80)}, false)
	if one.Kind != "close" {
		t.Fatalf("single-score kind = %q, want close", one.Kind)
	}
	if one.Trend != nil || len(one.Seq) != 0 {
		t.Fatalf("single-score trend/seq = %v/%v, want nil and empty", one.Trend, one.Seq)
	}
}

// TestDialinHandlerValidatesQuery pins the route's n, machine and default answers.
func TestDialinHandlerValidatesQuery(t *testing.T) {
	mux := http.NewServeMux()
	NewHandlers(NewService(fakeShots{
		scoredShot(jan2026+40*86400-86400, 80, nil),
	}, nil)).RegisterRoutes(mux)

	for _, target := range []string{"/api/analytics/dialin?n=4", "/api/analytics/dialin?machine=x"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400", target, rec.Code)
		}
	}

	for _, target := range []string{"/api/analytics/dialin", "/api/analytics/dialin?n=3&bean=&machine=all"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", target, rec.Code)
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("GET %s decode body %q: %v", target, rec.Body.String(), err)
		}
		for _, key := range []string{"beans", "bean", "shots", "verdict", "shared"} {
			if _, ok := body[key]; !ok {
				t.Fatalf("GET %s body missing %q: %s", target, key, rec.Body.String())
			}
		}
	}
}
