package analytics

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

func compareTestService() *Service {
	shot := func(id int64, ts int64, beanID float64, score int) fakeRow {
		return fakeRow{shot: shots.Shot{"id": id, "timestamp": ts, "duration": 300.0,
			"annotation": map[string]any{"beanId": beanID}}, score: intPtr(score)}
	}
	return NewService(fakeShots{
		shot(1, jan2026+1, 1, 80),
		shot(2, jan2026+2, 1, 90),
		shot(3, jan2026+3, 1, 70),
		shot(4, jan2026+4, 2, 60),
		shot(5, jan2026+5, 2, 60),
		shot(6, jan2026+6, 2, 60),
	}, fakeLibrary{lib: library.Library{Beans: []library.Entity{
		{"id": float64(1), "name": "Kenya"},
		{"id": float64(2), "name": "Brazil"},
	}}})
}

func TestCompareRouteServesComparison(t *testing.T) {
	mux := http.NewServeMux()
	NewHandlers(compareTestService()).RegisterRoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/analytics/compare?a=1&b=2&machine=all", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body.String())
	}
	var body struct {
		A *struct {
			Shots *int `json:"shots"`
		} `json:"a"`
		B *struct {
			Shots *int `json:"shots"`
		} `json:"b"`
		Verdict *struct {
			Kind     string `json:"kind"`
			Winner   string `json:"winner"`
			MinShots int    `json:"minShots"`
		} `json:"verdict"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	if body.A == nil || body.A.Shots == nil || *body.A.Shots != 3 {
		t.Fatalf("a = %+v, want 3 shots", body.A)
	}
	if body.B == nil || body.B.Shots == nil || *body.B.Shots != 3 {
		t.Fatalf("b = %+v, want 3 shots", body.B)
	}
	if body.Verdict == nil || body.Verdict.Kind != "winner" || body.Verdict.Winner != "a" || body.Verdict.MinShots != minVerdictShots {
		t.Fatalf("verdict = %+v, want a wins with minShots %d", body.Verdict, minVerdictShots)
	}
}

func TestCompareRouteRejectsBadParameters(t *testing.T) {
	mux := http.NewServeMux()
	NewHandlers(compareTestService()).RegisterRoutes(mux)

	for _, target := range []string{
		"/api/analytics/compare",
		"/api/analytics/compare?a=x&b=2",
		"/api/analytics/compare?a=1&b=0",
		"/api/analytics/compare?a=1&b=2&machine=x",
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400", target, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/analytics/compare?a=1&b=99", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown bean status = %d, want 404", rec.Code)
	}
}

// beanCompareMux serves bean-compare with a stub best-grind source.
func beanCompareMux() *http.ServeMux {
	mux := http.NewServeMux()
	NewHandlers(compareTestService()).
		WithGrindCombos(func(library.Library, int64, string) ([]library.GrindCombo, error) {
			return []library.GrindCombo{{Grinder: "Niche", GrindSetting: "18", AvgScore: 90, ShotCount: 3}}, nil
		}).
		RegisterRoutes(mux)
	return mux
}

func TestBeanCompareHandlerValidates(t *testing.T) {
	mux := beanCompareMux()
	for _, target := range []string{
		"/api/analytics/bean-compare",
		"/api/analytics/bean-compare?a=1&b=1",
		"/api/analytics/bean-compare?a=x&b=2",
		"/api/analytics/bean-compare?a=1&b=2&machine=0",
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400 (body %s)", target, rec.Code, rec.Body.String())
		}
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/analytics/bean-compare?a=1&b=99", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown bean status = %d, want 404 (body %s)", rec.Code, rec.Body.String())
	}
}

func TestBeanCompareHandlerServesTheComparison(t *testing.T) {
	mux := beanCompareMux()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/analytics/bean-compare?a=1&b=2&machine=all", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body.String())
	}
	var body struct {
		A *struct {
			Shots     *int `json:"shots"`
			BestGrind *struct {
				Grinder      string `json:"grinder"`
				GrindSetting string `json:"grindSetting"`
			} `json:"bestGrind"`
		} `json:"a"`
		B *struct {
			Shots *int `json:"shots"`
		} `json:"b"`
		Verdict *struct {
			MinShots int `json:"minShots"`
		} `json:"verdict"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	if body.A == nil || body.A.Shots == nil || *body.A.Shots != 3 {
		t.Fatalf("a = %+v, want 3 shots", body.A)
	}
	if body.B == nil || body.B.Shots == nil || *body.B.Shots != 3 {
		t.Fatalf("b = %+v, want 3 shots", body.B)
	}
	if body.Verdict == nil || body.Verdict.MinShots != minVerdictShots {
		t.Fatalf("verdict = %+v, want minShots %d", body.Verdict, minVerdictShots)
	}
	if body.A.BestGrind == nil || body.A.BestGrind.GrindSetting != "18" {
		t.Fatalf("a.bestGrind = %+v, want the stub combos' setting", body.A.BestGrind)
	}
}
