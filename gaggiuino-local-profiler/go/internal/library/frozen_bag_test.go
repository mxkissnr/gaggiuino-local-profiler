package library

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// #2607: freezing names its bag, a portion can move to another bag, and an
// unknown bag changes nothing.
func TestFrozenPortionBag(t *testing.T) {
	h, repo, _ := newTestHandlers(t)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	bean := threeBagBean()
	for i, date := range []string{"2026-01-01", "2026-02-01", "2026-03-01"} {
		bean["bags"].([]any)[i].(Entity)["roastDate"] = date
	}
	if err := repo.Update(func(lib *Library) error { lib.Beans = []Entity{bean}; return nil }); err != nil {
		t.Fatal(err)
	}
	post := func(path string, body map[string]any) (int, Bean, Entity) {
		t.Helper()
		rec := doJSON(t, mux, http.MethodPost, "/api/library/bean/1/"+path, mustMarshal(t, body))
		var e Entity
		_ = json.Unmarshal(rec.Body.Bytes(), &e)
		return rec.Code, ReadBean(e), e
	}
	counts := func(b Bean) [3]int {
		var out [3]int
		for i, bag := range b.Bags {
			out[i] = len(bag.Portions)
		}
		return out
	}
	const frozenAt = 1773500000000 // 2026-03-14
	freeze := map[string]any{"frozenAt": frozenAt, "portionCount": 2, "portionWeight_g": 18}

	if code, b, _ := post("freeze-portions", freeze); code != 200 || counts(b) != [3]int{1, 0, 0} {
		t.Fatalf("without bagId: %d %v, want the current bag", code, counts(b))
	}
	freeze["bagId"] = 103
	code, b, raw := post("freeze-portions", freeze)
	if code != 200 || counts(b) != [3]int{1, 0, 1} {
		t.Fatalf("bagId 103: %d %v", code, counts(b))
	}
	age := func(e Entity, bag int) any {
		return e["bags"].([]any)[bag].(Entity)["frozenPortions"].([]any)[0].(Entity)["ageDays"]
	}
	ageIn103, _ := age(raw, 2).(float64)
	portion := b.Bags[2].Portions[0].ID

	code, b, raw = post("adjust-frozen-portion", map[string]any{"portionId": portion, "bagId": 102})
	if code != 200 || counts(b) != [3]int{1, 1, 0} || b.Bags[1].Portions[0].ID != portion {
		t.Fatalf("move to 102: %d %v", code, counts(b))
	}
	if ageIn102, _ := age(raw, 1).(float64); ageIn102 != ageIn103+28 {
		t.Errorf("age %v in the bag roasted 28 days earlier, was %v", ageIn102, ageIn103)
	}
	if code, _, _ := post("adjust-frozen-portion", map[string]any{"portionId": portion, "bagId": 999}); code != 404 {
		t.Errorf("move to an unknown bag = %d, want 404", code)
	}
	freeze["bagId"] = 999
	if code, _, _ := post("freeze-portions", freeze); code != 404 {
		t.Errorf("freeze from an unknown bag = %d, want 404", code)
	}
	if _, b, _ = post("adjust-frozen-portion", map[string]any{"portionId": portion}); counts(b) != [3]int{1, 1, 0} {
		t.Errorf("after refused requests: %v, want nothing moved", counts(b))
	}
}

// #2607: a portion's dose counts on the portion's bag, before or after the
// queue reaches it; what the bag cannot cover joins the queue, and the bean's
// total stays the same.
func TestSimulateBagQueue_PortionDoseCountsOnItsBag(t *testing.T) {
	bean := threeBagBean()
	bags := bean["bags"].([]any)
	bags[0].(Entity)["frozenPortions"] = []any{Entity{"id": int64(7), "frozenAt": float64(1), "portionCount": 9, "portionWeight_g": 50.0}}
	bags[2].(Entity)["frozenPortions"] = []any{Entity{"id": int64(8), "frozenAt": float64(1), "portionCount": 9, "portionWeight_g": 300.0}}
	id := int64(1)
	dose := func(g float64, at, portion int64) shots.AnnotatedDose {
		return shots.AnnotatedDose{BeanID: &id, Dose: &g, Timestamp: at, FrozenPortionID: portion}
	}
	for name, tc := range map[string]struct {
		doses []shots.AnnotatedDose
		want  [3]int64
	}{
		"old bag keeps what its portion used": {[]shots.AnnotatedDose{dose(230, 1, 0), dose(50, 2, 7)}, [3]int64{250, 30, 0}},
		"queued bag":                          {[]shots.AnnotatedDose{dose(20, 1, 8)}, [3]int64{0, 0, 20}},
		"overflow joins the queue":            {[]shots.AnnotatedDose{dose(300, 1, 8)}, [3]int64{50, 0, 250}},
		"unknown portion":                     {[]shots.AnnotatedDose{dose(20, 1, 99)}, [3]int64{20, 0, 0}},
	} {
		var got [3]int64
		var total int64
		for i, s := range SimulateBagQueue(bean, tc.doses, []Entity{bean}) {
			got[i] = s.ConsumedG
			total += s.RemainingG
		}
		if got != tc.want {
			t.Errorf("%s: consumed %v, want %v", name, got, tc.want)
		}
		if remaining, _ := ComputeBeanRemaining(bean, tc.doses, []Entity{bean}); int64(remaining) != total {
			t.Errorf("%s: bags hold %d g, the bean %v g", name, total, remaining)
		}
	}
}
