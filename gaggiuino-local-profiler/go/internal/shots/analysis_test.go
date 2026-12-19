package shots

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

// TestAnnotate_Analysis drives the analysis through the annotate endpoint:
// the server dates it, other fields stay, the panel's autosave (which never
// sends it) keeps it, and null deletes only it.
func TestAnnotate_Analysis(t *testing.T) {
	h, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "Espresso", nil, map[string]any{"notes": "mine", "rating": float64(4), "tasteTag": "sour"})
	mux := newMux(h)
	annotate := func(body string) map[string]any {
		t.Helper()
		rec := doJSON(t, mux, http.MethodPost, "/api/shots/1/annotate", []byte(body))
		if rec.Code != http.StatusOK {
			t.Fatalf("annotate %s: status = %d; body=%s", body, rec.Code, rec.Body.String())
		}
		ann, err := repo.GetAnnotation(1)
		if err != nil {
			t.Fatalf("GetAnnotation: %v", err)
		}
		return ann
	}

	before := time.Now().Add(-time.Second)
	ann := annotate(`{"analysis":{"text":"  Ran fast.\nGrind finer. ","source":" Claude\nOpus 5.5 ","savedAt":"2001-01-01T00:00:00Z","extra":1}}`)
	a, ok := AnalysisOf(ann)
	if !ok || a.Text != "Ran fast.\nGrind finer." || a.Source != "Claude Opus 5.5" {
		t.Fatalf("stored analysis = %#v", ann["analysis"])
	}
	if at, err := time.Parse(time.RFC3339, a.SavedAt); err != nil || at.Before(before) {
		t.Fatalf("savedAt = %q, want the server's time (err %v)", a.SavedAt, err)
	}
	if m := ann["analysis"].(map[string]any); len(m) != 3 {
		t.Fatalf("stored analysis carries unknown keys: %#v", m)
	}

	ann = annotate(`{"rating":5,"notes":"mine, edited"}`)
	if got, _ := AnalysisOf(ann); got != a {
		t.Fatalf("an edit without the key changed the analysis: %#v", got)
	}

	ann = annotate(`{"analysis":null}`)
	want := map[string]any{"notes": "mine, edited", "rating": float64(5), "tasteTag": "sour"}
	if !reflect.DeepEqual(ann, want) {
		t.Fatalf("after deleting: %#v, want %#v", ann, want)
	}
}

// TestApplyAnalysis_SavedAt: only a changed text or source gets a new date.
func TestApplyAnalysis_SavedAt(t *testing.T) {
	prev := Analysis{Text: "t", Source: "s", SavedAt: "2026-01-01T00:00:00Z"}
	now := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct{ text, source, want string }{
		{"t", "s", prev.SavedAt},
		{"t2", "s", "2026-02-01T00:00:00Z"},
		{"t", "s2", "2026-02-01T00:00:00Z"},
	} {
		ann := map[string]any{}
		applied := map[string]any{"analysis": map[string]any{"text": c.text, "source": c.source}}
		if issues := applyAnalysis(ann, applied, prev, now); len(issues) > 0 {
			t.Fatalf("issues: %v", issues)
		}
		if a, _ := AnalysisOf(ann); a.SavedAt != c.want {
			t.Errorf("%q/%q: savedAt = %q, want %q", c.text, c.source, a.SavedAt, c.want)
		}
	}
}

// TestAnnotate_AnalysisRejected: an invalid analysis is a 400 and leaves the
// stored one; the limit counts characters, not bytes.
func TestAnnotate_AnalysisRejected(t *testing.T) {
	h, repo, sqlDB := newTestHandlers(t)
	stored := map[string]any{"analysis": map[string]any{"text": "old", "source": "A", "savedAt": "2026-01-01T00:00:00Z"}}
	insertShot(t, sqlDB, 1, 1000, nil, "Espresso", nil, stored)
	mux := newMux(h)
	for _, body := range []string{
		`{"analysis":"text only"}`,
		`{"analysis":{"text":"new"}}`,
		`{"analysis":{"text":"new","source":"  "}}`,
		`{"analysis":{"text":"  ","source":"A"}}`,
		`{"analysis":{"text":5,"source":"A"}}`,
		`{"analysis":{"text":"` + strings.Repeat("x", MaxAnalysisText+1) + `","source":"A"}}`,
		`{"analysis":{"text":"new","source":"` + strings.Repeat("x", MaxAnalysisSource+1) + `"}}`,
	} {
		rec := doJSON(t, mux, http.MethodPost, "/api/shots/1/annotate", []byte(body))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"path":"analysis`) {
			t.Errorf("%.60s: status = %d; body=%s", body, rec.Code, rec.Body.String())
		}
	}
	if ann, _ := repo.GetAnnotation(1); !reflect.DeepEqual(ann, stored) {
		t.Fatalf("a rejected write changed the annotation: %#v", ann)
	}
	rec := doJSON(t, mux, http.MethodPost, "/api/shots/1/annotate", []byte(`{"analysis":{"text":"`+strings.Repeat("ü", MaxAnalysisText)+`","source":"A"}}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("a text of exactly the limit was refused: %s", rec.Body.String())
	}
}
