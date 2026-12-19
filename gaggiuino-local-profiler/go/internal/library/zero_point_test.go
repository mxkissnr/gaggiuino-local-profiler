package library

import (
	"net/http"
	"testing"
	"time"
)

func TestCurrentGrinderZeroPoint_NoHistoryMeansFeatureInactive(t *testing.T) {
	if _, ok := currentGrinderZeroPoint(Entity{}); ok {
		t.Fatalf("expected ok=false for a grinder with no zeroPointHistory")
	}
	grinder := Entity{"zeroPointHistory": []any{
		Entity{"zeroPoint": 10.0, "since": int64(1)},
		Entity{"zeroPoint": 12.0, "since": int64(2)},
	}}
	if v, ok := currentGrinderZeroPoint(grinder); !ok || v != 12.0 {
		t.Fatalf("got (%v, %v), want (12, true) — the last entry wins", v, ok)
	}
}

func TestSetGrinderZeroPoint_HandlerAppendsHistoryAndIsIdempotentForTheSameValue(t *testing.T) {
	h, repo, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPost, "/api/library/grinder", mustMarshal(t, map[string]any{"name": "Niche Zero"}))
	grinder := decodeBody(t, rec.Body.Bytes())
	id := int64(grinder["id"].(float64))

	rec = doJSON(t, mux, http.MethodPut, "/api/library/grinder/"+itoa(id)+"/zero-point", mustMarshal(t, map[string]any{"zeroPoint": 42.0}))
	if rec.Code != http.StatusOK {
		t.Fatalf("first set status = %d; body=%s", rec.Code, rec.Body.String())
	}
	updated := decodeBody(t, rec.Body.Bytes())
	history, _ := updated["zeroPointHistory"].([]any)
	if len(history) != 1 {
		t.Fatalf("expected 1 history entry after the first set, got %d: %+v", len(history), history)
	}

	// Re-sending the same value must not grow the history.
	rec = doJSON(t, mux, http.MethodPut, "/api/library/grinder/"+itoa(id)+"/zero-point", mustMarshal(t, map[string]any{"zeroPoint": 42.0}))
	updated = decodeBody(t, rec.Body.Bytes())
	history, _ = updated["zeroPointHistory"].([]any)
	if len(history) != 1 {
		t.Fatalf("expected the repeated identical value to be a no-op, got %d entries: %+v", len(history), history)
	}

	// A genuinely different value (the post-cleaning reset) must append.
	rec = doJSON(t, mux, http.MethodPut, "/api/library/grinder/"+itoa(id)+"/zero-point", mustMarshal(t, map[string]any{"zeroPoint": 44.5}))
	updated = decodeBody(t, rec.Body.Bytes())
	history, _ = updated["zeroPointHistory"].([]any)
	if len(history) != 2 {
		t.Fatalf("expected 2 history entries after a real change, got %d: %+v", len(history), history)
	}

	// Persisted, not just returned in the response.
	lib, err := repo.GetLibrary()
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	idx := findEntityIndex(lib.Grinders, id)
	if idx == -1 {
		t.Fatalf("grinder not found after save")
	}
	persistedHistory, _ := lib.Grinders[idx]["zeroPointHistory"].([]any)
	if len(persistedHistory) != 2 {
		t.Fatalf("expected 2 persisted history entries, got %d", len(persistedHistory))
	}
}

func TestSetGrinderZeroPoint_InvalidValueRejected(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPost, "/api/library/grinder", mustMarshal(t, map[string]any{"name": "Niche Zero"}))
	grinder := decodeBody(t, rec.Body.Bytes())
	id := int64(grinder["id"].(float64))

	rec = doJSON(t, mux, http.MethodPut, "/api/library/grinder/"+itoa(id)+"/zero-point", mustMarshal(t, map[string]any{"zeroPoint": "not a number"}))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
}

func TestSetGrinderZeroPoint_UnknownGrinder404s(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPut, "/api/library/grinder/999999/zero-point", mustMarshal(t, map[string]any{"zeroPoint": 42.0}))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

// TestSetGrinderZeroPoint_PastSince verifies that a retroactive insert (since
// explicitly provided) is sorted into the correct chronological position.
func TestSetGrinderZeroPoint_PastSince(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPost, "/api/library/grinder", mustMarshal(t, map[string]any{"name": "Ode 2"}))
	grinder := decodeBody(t, rec.Body.Bytes())
	id := int64(grinder["id"].(float64))

	// Insert "current" zero point (since=0 → now).
	const nowZP = 44.5
	doJSON(t, mux, http.MethodPut, "/api/library/grinder/"+itoa(id)+"/zero-point", mustMarshal(t, map[string]any{"zeroPoint": nowZP}))

	// Retroactively insert an earlier entry (since < now).
	const pastSince = int64(1_000_000)
	const pastZP = 42.0
	rec = doJSON(t, mux, http.MethodPut, "/api/library/grinder/"+itoa(id)+"/zero-point",
		mustMarshal(t, map[string]any{"zeroPoint": pastZP, "since": pastSince}))
	if rec.Code != http.StatusOK {
		t.Fatalf("retroactive set status = %d; body=%s", rec.Code, rec.Body.String())
	}
	updated := decodeBody(t, rec.Body.Bytes())
	history, _ := updated["zeroPointHistory"].([]any)
	if len(history) != 2 {
		t.Fatalf("expected 2 history entries, got %d: %+v", len(history), history)
	}

	// First entry must be the retroactive one (smallest since).
	e0, _ := history[0].(map[string]any)
	s0, _ := jsParseFloat(e0["since"])
	if int64(s0) != pastSince {
		t.Fatalf("first entry since = %v, want %d", s0, pastSince)
	}
	zp0, _ := jsParseFloat(e0["zeroPoint"])
	if zp0 != pastZP {
		t.Fatalf("first entry zeroPoint = %v, want %v", zp0, pastZP)
	}

	// Retroactive idempotency: re-sending the same (since,value) is a no-op.
	rec = doJSON(t, mux, http.MethodPut, "/api/library/grinder/"+itoa(id)+"/zero-point",
		mustMarshal(t, map[string]any{"zeroPoint": pastZP, "since": pastSince}))
	updated = decodeBody(t, rec.Body.Bytes())
	history, _ = updated["zeroPointHistory"].([]any)
	if len(history) != 2 {
		t.Fatalf("idempotent re-send must not grow history, got %d entries", len(history))
	}
}

func TestSetGrinderZeroPoint_SinceValidation(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPost, "/api/library/grinder", mustMarshal(t, map[string]any{"name": "Ode 2"}))
	grinder := decodeBody(t, rec.Body.Bytes())
	id := int64(grinder["id"].(float64))

	cases := []struct {
		name  string
		since any
	}{
		{"negative", -1},
		{"future", time.Now().UnixMilli() + 60_000},
		{"unparseable", "not-a-number"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := doJSON(t, mux, http.MethodPut, "/api/library/grinder/"+itoa(id)+"/zero-point",
				mustMarshal(t, map[string]any{"zeroPoint": 42.0, "since": c.since}))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}

// TestSetGrinderZeroPoint_DuplicateSinceReplaces verifies that a retroactive
// insert whose since collides with an existing entry replaces that entry's
// value instead of appending a second entry at the same since.
func TestSetGrinderZeroPoint_DuplicateSinceReplaces(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPost, "/api/library/grinder", mustMarshal(t, map[string]any{"name": "Ode 2"}))
	grinder := decodeBody(t, rec.Body.Bytes())
	id := int64(grinder["id"].(float64))

	const since = int64(1_000_000)
	doJSON(t, mux, http.MethodPut, "/api/library/grinder/"+itoa(id)+"/zero-point",
		mustMarshal(t, map[string]any{"zeroPoint": 42.0, "since": since}))

	rec = doJSON(t, mux, http.MethodPut, "/api/library/grinder/"+itoa(id)+"/zero-point",
		mustMarshal(t, map[string]any{"zeroPoint": 43.5, "since": since}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rec.Code, rec.Body.String())
	}
	updated := decodeBody(t, rec.Body.Bytes())
	history, _ := updated["zeroPointHistory"].([]any)
	if len(history) != 1 {
		t.Fatalf("expected 1 entry (replace, not append), got %d: %+v", len(history), history)
	}
	entry, _ := history[0].(map[string]any)
	zp, _ := jsParseFloat(entry["zeroPoint"])
	if zp != 43.5 {
		t.Fatalf("entry zeroPoint = %v, want 43.5 (last write wins)", zp)
	}
}

// TestDeleteZeroPointEntry verifies removal of a single zero-point history
// entry via DELETE /api/library/grinder/:id/zero-point/:since.
func TestDeleteZeroPointEntry(t *testing.T) {
	h, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodPost, "/api/library/grinder", mustMarshal(t, map[string]any{"name": "Ode 2"}))
	grinder := decodeBody(t, rec.Body.Bytes())
	id := int64(grinder["id"].(float64))

	// Insert two entries.
	const since1 = int64(1_000_000)
	const since2 = int64(2_000_000)
	doJSON(t, mux, http.MethodPut, "/api/library/grinder/"+itoa(id)+"/zero-point",
		mustMarshal(t, map[string]any{"zeroPoint": 42.0, "since": since1}))
	doJSON(t, mux, http.MethodPut, "/api/library/grinder/"+itoa(id)+"/zero-point",
		mustMarshal(t, map[string]any{"zeroPoint": 44.5, "since": since2}))

	// Delete the first entry.
	rec = doJSON(t, mux, http.MethodDelete, "/api/library/grinder/"+itoa(id)+"/zero-point/"+itoa(since1), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d; body=%s", rec.Code, rec.Body.String())
	}
	updated := decodeBody(t, rec.Body.Bytes())
	history, _ := updated["zeroPointHistory"].([]any)
	if len(history) != 1 {
		t.Fatalf("expected 1 entry after delete, got %d: %+v", len(history), history)
	}
	remaining, _ := history[0].(map[string]any)
	rs, _ := jsParseFloat(remaining["since"])
	if int64(rs) != since2 {
		t.Fatalf("remaining entry since = %v, want %d", rs, since2)
	}

	// Delete of unknown since is a no-op (idempotent), not a 404.
	rec = doJSON(t, mux, http.MethodDelete, "/api/library/grinder/"+itoa(id)+"/zero-point/999999", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete unknown since status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}

	// Delete on unknown grinder returns 404.
	rec = doJSON(t, mux, http.MethodDelete, "/api/library/grinder/999999/zero-point/"+itoa(since2), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("delete on unknown grinder status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

// zeroPointGrinders is a Niche Zero whose zero point was 42 from 1000 ms and
// is 44 after a cleaning reset at 2000 ms, plus a DF64 that never tracked one.
func zeroPointGrinders() []Entity {
	return []Entity{
		{"name": "Niche Zero", "zeroPointHistory": []any{
			Entity{"zeroPoint": 44.0, "since": int64(2000)},
			Entity{"zeroPoint": 42.0, "since": int64(1000)},
		}},
		{"name": "DF64"},
	}
}

// TestGrindNormalizer_KeepsTheOffsetAcrossAReset: ground at 20 on zero point
// 42 reads as 22 once the zero point is 44 (shot at 1.5 s, in seconds 1).
func TestGrindNormalizer_KeepsTheOffsetAcrossAReset(t *testing.T) {
	toNow := GrindNormalizer(zeroPointGrinders(), 0, "Niche Zero")
	if toNow == nil {
		t.Fatal("GrindNormalizer = nil, want a mapping")
	}
	if got := toNow(20, 1); got != 22 {
		t.Fatalf("toNow(20, 1 s) = %v, want 22", got)
	}
	if got := toNow(20, 3); got != 20 {
		t.Fatalf("toNow(20, 3 s) = %v, want 20 (already on the current zero point)", got)
	}
}

// TestGrindNormalizer_BeforeTheFirstZeroPoint: a shot older than the first
// entry counts as taken on that first zero point, so it moves like the shots
// after it instead of staying raw (the old frontend rule mixed both scales).
func TestGrindNormalizer_BeforeTheFirstZeroPoint(t *testing.T) {
	toNow := GrindNormalizer(zeroPointGrinders(), 0, "Niche Zero")
	if got := toNow(20, 0); got != 22 {
		t.Fatalf("toNow(20, 0 s) = %v, want 22", got)
	}
}

// TestGrindNormalizer_NilWithoutHistoryOrGrinder: no mapping for a grinder
// without a zero point, an unknown or an empty name.
func TestGrindNormalizer_NilWithoutHistoryOrGrinder(t *testing.T) {
	for _, name := range []string{"DF64", "Some Other Grinder", "", "  "} {
		if GrindNormalizer(zeroPointGrinders(), 0, name) != nil {
			t.Errorf("GrindNormalizer(%q) != nil, want nil", name)
		}
	}
}

// TestGrindNormalizer_MatchesNamesCaseInsensitively: trimmed, any case.
func TestGrindNormalizer_MatchesNamesCaseInsensitively(t *testing.T) {
	toNow := GrindNormalizer(zeroPointGrinders(), 0, "  niche zero  ")
	if toNow == nil || toNow(20, 1) != 22 {
		t.Fatal("GrindNormalizer did not match the grinder case-insensitively")
	}
}

func TestGrindNormalizer_ByIDAfterRename(t *testing.T) {
	grinders := []Entity{{"id": float64(5), "name": "Niche Zero", "zeroPointHistory": []any{
		Entity{"zeroPoint": 2.0, "since": int64(1000)},
		Entity{"zeroPoint": 5.0, "since": int64(2_000_000)},
	}}}
	toNow := GrindNormalizer(grinders, 5, "Niche")
	if toNow == nil {
		t.Fatal("GrindNormalizer(5, Niche) = nil, want grinder 5's mapping under its old name")
	}
	if got := toNow(10, 1500); got != 13 {
		t.Fatalf("toNow(10, 1500) = %v, want 13 (zero point 2 then, 5 now)", got)
	}
	if GrindNormalizer(grinders, 9, "Niche Zero") != nil {
		t.Fatal("GrindNormalizer(9, Niche Zero) != nil, want nil for a deleted grinder's id")
	}
}
