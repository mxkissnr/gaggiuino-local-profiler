package shots

import (
	stdjson "encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// ── Cursor round-trip ──────────────────────────────────────────────────

func TestCursor_RoundTrips(t *testing.T) {
	in := Cursor{Timestamp: 1_700_000_123, ID: 42, Set: true}
	tok := EncodeCursor(in)
	if tok == "" {
		t.Fatal("EncodeCursor of a set cursor returned empty")
	}
	got, err := DecodeCursor(tok)
	if err != nil {
		t.Fatalf("DecodeCursor: %v", err)
	}
	if got != in {
		t.Fatalf("round trip: got %+v, want %+v", got, in)
	}

	if EncodeCursor(Cursor{}) != "" {
		t.Error("EncodeCursor of the zero cursor should be empty")
	}
	if z, err := DecodeCursor(""); err != nil || z.Set {
		t.Errorf("DecodeCursor(\"\") = %+v, %v; want zero cursor, nil", z, err)
	}
	if _, err := DecodeCursor("not-base64!!"); err == nil {
		t.Error("DecodeCursor of garbage should error")
	}
	if _, err := DecodeCursor(EncodeCursor(Cursor{Timestamp: 1, ID: 2, Set: true})[:3]); err == nil {
		t.Error("DecodeCursor of a truncated token should error")
	}
}

// ── FindPageExcludingTrash ─────────────────────────────────────────────

func seedShots(t testing.TB, r *Repository, n int) {
	t.Helper()
	dur := int64(300)
	for i := 1; i <= n; i++ {
		insertShot(t, r.db, int64(i), int64(i*1000), &dur, "V60",
			map[string]any{"datapoints": bigDatapoints(40)},
			map[string]any{"dose": 18.0})
	}
}

func TestFindPage_NewestFirstAndPaginatesToExhaustion(t *testing.T) {
	_, repo, _ := newTestHandlers(t)
	seedShots(t, repo, 25)

	var seen []int64
	cur := Cursor{}
	pages := 0
	for {
		page, err := repo.FindPageExcludingTrash(cur, 10, 0)
		if err != nil {
			t.Fatalf("FindPageExcludingTrash: %v", err)
		}
		pages++
		for _, row := range page.Rows {
			seen = append(seen, row.Shot.id())
		}
		if !page.HasMore {
			break
		}
		cur = page.NextCursor
		if pages > 10 {
			t.Fatal("paging did not terminate")
		}
	}
	if len(seen) != 25 {
		t.Fatalf("saw %d shots across pages, want 25", len(seen))
	}
	for i := 1; i < len(seen); i++ {
		if seen[i-1] <= seen[i] {
			t.Fatalf("not newest-first at %d: %v", i, seen)
		}
	}
	if seen[0] != 25 || seen[24] != 1 {
		t.Fatalf("boundaries wrong: first=%d last=%d", seen[0], seen[24])
	}
}

func TestFindPage_HasMoreLookahead(t *testing.T) {
	_, repo, _ := newTestHandlers(t)
	seedShots(t, repo, 6)

	page, err := repo.FindPageExcludingTrash(Cursor{}, 6, 0)
	if err != nil {
		t.Fatalf("FindPageExcludingTrash: %v", err)
	}
	if page.HasMore {
		t.Error("exactly limit rows should not report HasMore")
	}
	if len(page.Rows) != 6 {
		t.Fatalf("got %d rows, want 6", len(page.Rows))
	}

	page, _ = repo.FindPageExcludingTrash(Cursor{}, 5, 0)
	if !page.HasMore {
		t.Error("more rows than limit should report HasMore")
	}
	if len(page.Rows) != 5 {
		t.Fatalf("got %d rows, want limit 5", len(page.Rows))
	}
}

func TestFindPage_TimestampTieBreaksOnID(t *testing.T) {
	_, repo, _ := newTestHandlers(t)
	dur := int64(300)
	for _, id := range []int64{3, 7, 5} {
		insertShot(t, repo.db, id, 9000, &dur, "V60", nil, nil)
	}

	// Page size 2 so the page boundary lands mid-tie.
	p1, _ := repo.FindPageExcludingTrash(Cursor{}, 2, 0)
	if p1.Rows[0].Shot.id() != 7 || p1.Rows[1].Shot.id() != 5 {
		t.Fatalf("page 1 = [%d,%d], want [7,5]", p1.Rows[0].Shot.id(), p1.Rows[1].Shot.id())
	}
	if !p1.HasMore {
		t.Fatal("expected HasMore after 2 of 3 tied rows")
	}
	p2, _ := repo.FindPageExcludingTrash(p1.NextCursor, 2, 0)
	if len(p2.Rows) != 1 || p2.Rows[0].Shot.id() != 3 {
		t.Fatalf("page 2 = %v, want [3]", p2.Rows)
	}
}

func TestFindPage_MachineFilterAndTrash(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	dur := int64(300)
	insertShot(t, sqlDB, 1, 1000, &dur, "V60", nil, nil)
	insertShot(t, sqlDB, 2, 2000, &dur, "V60", nil, nil)
	if _, err := sqlDB.Exec(`UPDATE shots SET machine_id = 2 WHERE id = 2`); err != nil {
		t.Fatal(err)
	}
	insertShot(t, sqlDB, 3, 3000, &dur, "V60", nil, nil)
	if err := repo.MoveToTrash(3); err != nil {
		t.Fatal(err)
	}

	all, _ := repo.FindPageExcludingTrash(Cursor{}, 60, 0)
	if len(all.Rows) != 2 {
		t.Fatalf("all-machine live page = %d rows, want 2 (3 is trashed)", len(all.Rows))
	}
	m2, _ := repo.FindPageExcludingTrash(Cursor{}, 60, 2)
	if len(m2.Rows) != 1 || m2.Rows[0].Shot.id() != 2 {
		t.Fatalf("machine-2 page = %v, want [2]", m2.Rows)
	}
	trash, _ := repo.findTrashedPage(Cursor{}, 60, 0, nil)
	if len(trash.Rows) != 1 || trash.Rows[0].Shot.id() != 3 {
		t.Fatalf("trash page = %v, want [3]", trash.Rows)
	}
}

func TestFindPage_EmptyDB(t *testing.T) {
	_, repo, _ := newTestHandlers(t)
	page, err := repo.FindPageExcludingTrash(Cursor{}, 60, 0)
	if err != nil {
		t.Fatalf("FindPageExcludingTrash on empty DB: %v", err)
	}
	if len(page.Rows) != 0 || page.HasMore || page.NextCursor.Set {
		t.Fatalf("empty DB page = %+v", page)
	}
}

// ── shot_score_cache read-through ──────────────────────────────────────

func cachedScoreRow(t testing.TB, r *Repository, shotID int64) (fp string, ok bool) {
	t.Helper()
	var fpv string
	err := r.db.QueryRow(`SELECT fingerprint FROM shot_score_cache WHERE shot_id = ?`, shotID).Scan(&fpv)
	if err != nil {
		return "", false
	}
	return fpv, true
}

func TestScoreCache_BackfilledOnReadThenReused(t *testing.T) {
	_, repo, _ := newTestHandlers(t)
	seedShots(t, repo, 3)

	if _, ok := cachedScoreRow(t, repo, 2); ok {
		t.Fatal("cache should be empty before the first list read")
	}

	p1, _ := repo.FindPageExcludingTrash(Cursor{}, 60, 0)
	want := p1.Rows[0].Score

	fp1, ok := cachedScoreRow(t, repo, 3)
	if !ok {
		t.Fatal("expected a cache row after the first read")
	}

	// Second read: same fingerprint -> served from cache, identical score.
	p2, _ := repo.FindPageExcludingTrash(Cursor{}, 60, 0)
	got := p2.Rows[0].Score
	switch {
	case want == nil && got == nil:
	case want == nil || got == nil || *want != *got:
		t.Fatalf("cached score diverged: first=%v second=%v", want, got)
	}
	if fp2, _ := cachedScoreRow(t, repo, 3); fp2 != fp1 {
		t.Fatalf("fingerprint changed across identical reads: %q -> %q", fp1, fp2)
	}
}

func TestScoreCache_PageReusesTheBeanAwareEntry(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	seedShots(t, repo, 1)

	temp := 90.0
	SetBeanSource(func() (func(Shot) *Bean, error) {
		bean := &Bean{BrewTempC: &temp}
		return func(Shot) *Bean { return bean }, nil
	})
	t.Cleanup(func() { SetBeanSource(nil) })

	svc := NewService(repo)
	if _, err := svc.GetPage(Cursor{}, 60, 0); err != nil {
		t.Fatalf("GetPage: %v", err)
	}
	if _, ok := cachedScoreRow(t, repo, 1); !ok {
		t.Fatal("expected a cache row after the first GetPage")
	}

	// Poison the cached score: a cache miss recomputes and overwrites it.
	if _, err := sqlDB.Exec(`UPDATE shot_score_cache SET score = 999 WHERE shot_id = 1`); err != nil {
		t.Fatalf("poisoning the cached score: %v", err)
	}

	// A second GetPage must reuse the same bean-aware entry rather than
	// overwrite it with a different (generic-band) cache key.
	if _, err := svc.GetPage(Cursor{}, 10, 0); err != nil {
		t.Fatalf("GetPage: %v", err)
	}

	page, err := svc.GetPage(Cursor{}, 60, 0)
	if err != nil {
		t.Fatalf("GetPage: %v", err)
	}
	if len(page.Rows) != 1 || page.Rows[0].Score == nil || *page.Rows[0].Score != 999 {
		t.Fatalf("second GetPage score = %v, want the cached sentinel 999 (a rewrite means the cache key changed)", page.Rows[0].Score)
	}
}

func TestScoreCache_InvalidatedByAnnotation(t *testing.T) {
	_, repo, _ := newTestHandlers(t)
	seedShots(t, repo, 1)

	repo.FindPageExcludingTrash(Cursor{}, 60, 0) // backfill
	if _, ok := cachedScoreRow(t, repo, 1); !ok {
		t.Fatal("expected cache row after read")
	}

	if err := repo.SaveAnnotation(1, map[string]any{"dose": 20.0}); err != nil {
		t.Fatalf("SaveAnnotation: %v", err)
	}
	if _, ok := cachedScoreRow(t, repo, 1); ok {
		t.Fatal("SaveAnnotation must drop the cached score row")
	}
}

func TestTempStabilityDev_MeanAbsDeviationOverTen(t *testing.T) {
	// temp - target: |950-940|,|960-940|,|930-940| = 10,20,10 -> mean 13.33
	// /10 -> 1.333 (analytics.js _tempStability convention).
	dp := map[string]any{
		"temperature":       []any{950.0, 960.0, 930.0},
		"targetTemperature": []any{940.0, 940.0, 940.0},
		"pressure":          []any{90.0, 90.0, 90.0},
		"timeInShot":        []any{0.0, 10.0, 20.0},
	}
	got := tempStabilityDev(map[string]any(dp))
	if got == nil || *got < 1.33 || *got > 1.34 {
		t.Fatalf("tempStabilityDev = %v, want ~1.333", got)
	}
	// A zero target sample is skipped, not counted as a huge deviation.
	if d := tempStabilityDev(map[string]any{"temperature": []any{950.0}, "targetTemperature": []any{0.0}}); d != nil {
		t.Fatalf("all-zero-target series should yield nil, got %v", *d)
	}
	// raw-bytes path matches the map path.
	raw := stdjson.RawMessage(`{"temperature":[950,960,930],"targetTemperature":[940,940,940]}`)
	if d := tempStabilityDev(raw); d == nil || *d < 1.33 || *d > 1.34 {
		t.Fatalf("raw path tempStabilityDev = %v, want ~1.333", d)
	}
}

// #1688: an isolated thermocouple dropout reads as exactly 0 and must not be
// counted as a ~93 C deviation from the target.
func TestTempStabilityDev_IgnoresZeroTemperatureSamples(t *testing.T) {
	dp := map[string]any{
		"temperature":       []any{930.0, 0.0, 935.0, 0.0, 940.0},
		"targetTemperature": []any{930.0, 930.0, 930.0, 930.0, 930.0},
	}
	got := tempStabilityDev(map[string]any(dp))
	// deviations 0, 0.5, 1.0 -> mean 0.5, the two 0.0 samples are skipped.
	if got == nil || *got < 0.49 || *got > 0.51 {
		t.Fatalf("tempStabilityDev = %v, want ~0.5 (zero-temperature samples skipped)", got)
	}
}

// ── GET /api/shots handler ────────────────────────────────────────────

func TestListShotsPage_EnvelopeAndSlimRows(t *testing.T) {
	h, repo, _ := newTestHandlers(t)
	mux := newMux(h)
	seedShots(t, repo, 3)

	rec := doJSON(t, mux, http.MethodGet, "/api/shots?limit=2", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Shots      []map[string]any `json:"shots"`
		NextCursor *string          `json:"nextCursor"`
		HasMore    bool             `json:"hasMore"`
	}
	if err := stdjson.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(env.Shots) != 2 || !env.HasMore || env.NextCursor == nil {
		t.Fatalf("envelope = %+v", env)
	}
	for _, row := range env.Shots {
		if _, ok := row["datapoints"]; ok {
			t.Errorf("row %v still carries datapoints", row["id"])
		}
		for _, k := range []string{"score", "usedBeanTarget", "hasChartData", "tempStabilityDev"} {
			if _, ok := row[k]; !ok {
				t.Errorf("row %v missing %q", row["id"], k)
			}
		}
		if row["hasChartData"] != true {
			t.Errorf("row %v hasChartData = %v, want true (seeded with a pressure series)", row["id"], row["hasChartData"])
		}
	}
	if int64(env.Shots[0]["id"].(float64)) != 3 {
		t.Errorf("first row id = %v, want newest (3)", env.Shots[0]["id"])
	}

	// Follow the cursor to exhaustion.
	rec = doJSON(t, mux, http.MethodGet, "/api/shots?limit=2&cursor="+*env.NextCursor, nil)
	stdjson.Unmarshal(rec.Body.Bytes(), &env)
	if len(env.Shots) != 1 || env.HasMore {
		t.Fatalf("last page = %+v", env)
	}
}

func TestListShotsPage_LimitClampingAndBadCursor(t *testing.T) {
	h, repo, _ := newTestHandlers(t)
	mux := newMux(h)
	seedShots(t, repo, 5)

	// limit above the max clamps rather than erroring.
	rec := doJSON(t, mux, http.MethodGet, "/api/shots?limit=99999", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("clamp: status = %d", rec.Code)
	}
	// limit=0 -> default.
	rec = doJSON(t, mux, http.MethodGet, "/api/shots?limit=0", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("limit=0: status = %d", rec.Code)
	}
	// Bad cursor -> 400. "Z2FyYmFnZQ" is valid base64url but decodes to
	// "garbage", which has no "<ts>.<id>" shape.
	rec = doJSON(t, mux, http.MethodGet, "/api/shots?cursor=Z2FyYmFnZQ", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad cursor: status = %d, want 400", rec.Code)
	}
	// Not even base64 -> 400.
	rec = doJSON(t, mux, http.MethodGet, "/api/shots?cursor=abc.def.ghi", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("non-base64 cursor: status = %d, want 400", rec.Code)
	}
}

func TestListShotsPage_TrashAndMachineParams(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	mux := newMux(h)
	dur := int64(300)
	insertShot(t, sqlDB, 1, 1000, &dur, "V60", nil, nil)
	insertShot(t, sqlDB, 2, 2000, &dur, "V60", nil, nil)
	sqlDB.Exec(`UPDATE shots SET machine_id = 2 WHERE id = 2`)
	insertShot(t, sqlDB, 3, 3000, &dur, "V60", nil, nil)
	if err := NewRepository(sqlDB).MoveToTrash(3); err != nil {
		t.Fatal(err)
	}

	get := func(q string) []map[string]any {
		rec := doJSON(t, mux, http.MethodGet, "/api/shots"+q, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", q, rec.Code)
		}
		var env struct {
			Shots []map[string]any `json:"shots"`
		}
		stdjson.Unmarshal(rec.Body.Bytes(), &env)
		return env.Shots
	}

	if rows := get("?machine=2"); len(rows) != 1 || int64(rows[0]["id"].(float64)) != 2 {
		t.Errorf("?machine=2 = %v", rows)
	}
	if rows := get("?machine=all"); len(rows) != 2 {
		t.Errorf("?machine=all = %d rows, want 2", len(rows))
	}
	if rows := get("?trash=1"); len(rows) != 1 || int64(rows[0]["id"].(float64)) != 3 {
		t.Errorf("?trash=1 = %v", rows)
	}
}

// TestListShotsPage_DoesNotShadowSiblingRoutes pins that registering
// "GET /api/shots" leaves "/api/shots/{id}", "/last" and "/defaults"
// reachable (Go's ServeMux prefers the more specific pattern, but assert it).
func TestListShotsPage_DoesNotShadowSiblingRoutes(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	mux := newMux(h)
	dur := int64(300)
	insertShot(t, sqlDB, 1, 1000, &dur, "V60", map[string]any{"datapoints": bigDatapoints(40)}, map[string]any{"dose": 18.0})

	for _, tc := range []struct{ path, wantKey string }{
		{"/api/shots/1", "previousShotId"},
		{"/api/shots/last", "id"},
		{"/api/shots/defaults", "grinder"},
	} {
		rec := doJSON(t, mux, http.MethodGet, tc.path, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", tc.path, rec.Code)
		}
		body := decodeBody(t, rec.Body.Bytes())
		if _, ok := body[tc.wantKey]; !ok {
			t.Errorf("%s: response missing %q -> route shadowed? body=%s", tc.path, tc.wantKey, rec.Body.String())
		}
	}
}

// TestProfileTimeTarget_EveryReadPathFollows proves a stored per-profile
// time window reaches every score-backed read path (#1504), is folded into
// the score cache fingerprint, and that clearing the store restores the
// classic scores.
func TestProfileTimeTarget_EveryReadPathFollows(t *testing.T) {
	_, repo, _ := newTestHandlers(t)
	seedShots(t, repo, 3)
	svc := NewService(repo)

	classicPage, err := repo.FindPageExcludingTrash(Cursor{}, 60, 0)
	if err != nil {
		t.Fatalf("FindPageExcludingTrash: %v", err)
	}
	if len(classicPage.Rows) != 3 {
		t.Fatalf("seeded 3 shots, read %d", len(classicPage.Rows))
	}
	classicScores := map[int64]*int{}
	var shot Shot
	for _, row := range classicPage.Rows {
		classicScores[row.Shot["id"].(int64)] = row.Score
		if shot == nil {
			shot = row.Shot
		}
		if row.TimeTarget != nil {
			t.Fatalf("shot %v: TimeTarget = %+v with none stored", row.Shot["id"], row.TimeTarget)
		}
	}

	timeWindow := &TimeTarget{MinS: 40, MaxS: 48}
	if err := repo.SaveProfileTimeTargets(map[string][]ProfileTimeTarget{
		"1": {{ProfileName: " v60 ", MinS: 40, MaxS: 48}},
	}); err != nil {
		t.Fatalf("SaveProfileTimeTargets: %v", err)
	}
	wantDetail := CalcShotScoreTargets(shot, ScoreTargets{Time: timeWindow})
	if wantDetail.Score == nil {
		t.Fatal("windowed score is nil")
	}
	want := *wantDetail.Score
	classic := classicScores[shot["id"].(int64)]
	if sameScore(&want, classic) {
		t.Fatalf("window score %d equals the classic score, the fixture proves nothing", want)
	}

	page, err := repo.FindPageExcludingTrash(Cursor{}, 60, 0)
	if err != nil {
		t.Fatalf("FindPageExcludingTrash: %v", err)
	}
	for _, row := range page.Rows {
		if row.Score == nil || *row.Score != want {
			t.Errorf("page read: shot %v score = %v, want %d", row.Shot["id"], row.Score, want)
		}
		if row.TimeTarget == nil || *row.TimeTarget != *timeWindow {
			t.Errorf("page read: shot %v TimeTarget = %+v, want %+v", row.Shot["id"], row.TimeTarget, timeWindow)
		}
	}
	if fp, ok := cachedScoreRow(t, repo, 3); !ok {
		t.Fatal("expected a cache row")
	} else if !strings.Contains(fp, "|w=40-48") {
		t.Fatalf("fingerprint %q does not carry the time window", fp)
	}

	scored, err := svc.GetAllScored(0)
	if err != nil {
		t.Fatalf("GetAllScored: %v", err)
	}
	if len(scored) != 3 {
		t.Fatalf("GetAllScored returned %d rows", len(scored))
	}
	for _, row := range scored {
		if row.Score == nil || *row.Score != want {
			t.Errorf("GetAllScored: shot %v score = %v, want %d", row.Shot["id"], row.Score, want)
		}
	}

	if err := repo.EachScoredExcludingTrash(nil, func(s Shot, score *int) error {
		if score == nil || *score != want {
			t.Errorf("achievements stream: shot %v score = %v, want %d", s["id"], score, want)
		}
		return nil
	}); err != nil {
		t.Fatalf("EachScoredExcludingTrash: %v", err)
	}

	candidates, err := repo.comparativeCandidates(1, func(Shot) bool { return true }, nil)
	if err != nil {
		t.Fatalf("comparativeCandidates: %v", err)
	}
	if len(candidates) != 3 {
		t.Fatalf("comparativeCandidates returned %d", len(candidates))
	}
	for _, c := range candidates {
		if c.score == nil || *c.score != want {
			t.Errorf("comparative advice: shot %v score = %v, want %d", c.light["id"], c.score, want)
		}
	}

	if got := svc.ComputeScoreDetail(shot); got.Score == nil || *got.Score != want {
		t.Errorf("ComputeScoreDetail = %+v, want score %d", got, want)
	} else if got.TimeTarget == nil || *got.TimeTarget != *timeWindow {
		t.Errorf("ComputeScoreDetail TimeTarget = %+v, want %+v", got.TimeTarget, timeWindow)
	}

	// A window stored only for machine 2 must not touch machine 1's shots.
	if err := repo.SaveProfileTimeTargets(map[string][]ProfileTimeTarget{
		"1": {{ProfileName: "another profile", MinS: 40, MaxS: 48}},
		"2": {{ProfileName: "V60", MinS: 40, MaxS: 48}},
	}); err != nil {
		t.Fatalf("SaveProfileTimeTargets: %v", err)
	}
	page, err = repo.FindPageExcludingTrash(Cursor{}, 60, 0)
	if err != nil {
		t.Fatalf("FindPageExcludingTrash: %v", err)
	}
	for _, row := range page.Rows {
		if c := classicScores[row.Shot["id"].(int64)]; !sameScore(row.Score, c) {
			t.Fatalf("shot %v: score for another machine's window = %v, want classic %v", row.Shot["id"], row.Score, c)
		}
		if row.TimeTarget != nil {
			t.Fatalf("shot %v: TimeTarget = %+v from another machine's window", row.Shot["id"], row.TimeTarget)
		}
	}

	if err := repo.SaveProfileTimeTargets(nil); err != nil {
		t.Fatalf("SaveProfileTimeTargets(nil): %v", err)
	}
	page, err = repo.FindPageExcludingTrash(Cursor{}, 60, 0)
	if err != nil {
		t.Fatalf("FindPageExcludingTrash: %v", err)
	}
	for _, row := range page.Rows {
		if c := classicScores[row.Shot["id"].(int64)]; !sameScore(row.Score, c) {
			t.Fatalf("shot %v: score after clearing = %v, want classic %v", row.Shot["id"], row.Score, c)
		}
	}
}

// TestListShotsPage_TrashRowsCarryTrashedAtAndDaysLeft: ?trash=1 rows carry
// the trash entry's deleted_at as trashedAt and the days left until the
// purge; active rows carry neither (#2268).
func TestListShotsPage_TrashRowsCarryTrashedAtAndDaysLeft(t *testing.T) {
	h, _, sqlDB := newTestHandlers(t)
	mux := newMux(h)
	dur := int64(300)
	insertShot(t, sqlDB, 1, 1000, &dur, "V60", nil, nil)
	insertShot(t, sqlDB, 2, 2000, &dur, "V60", nil, nil)
	insertShot(t, sqlDB, 3, 3000, &dur, "V60", nil, nil)
	recent := time.Now().Add(-(2*24 + 12) * time.Hour).UnixMilli()
	expired := time.Now().Add(-31 * 24 * time.Hour).UnixMilli()
	insertTrashEntry(t, sqlDB, 2, recent)
	insertTrashEntry(t, sqlDB, 3, expired)

	get := func(t *testing.T, q string) map[int64]map[string]any {
		t.Helper()
		rec := doJSON(t, mux, http.MethodGet, "/api/shots"+q, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d; body=%s", q, rec.Code, rec.Body.String())
		}
		var env struct {
			Shots []map[string]any `json:"shots"`
		}
		if err := stdjson.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		byID := make(map[int64]map[string]any, len(env.Shots))
		for _, row := range env.Shots {
			id, ok := row["id"].(float64)
			if !ok {
				t.Fatalf("%s: row without a numeric id: %v", q, row)
			}
			byID[int64(id)] = row
		}
		return byID
	}

	t.Run("trash rows carry the trash time and countdown", func(t *testing.T) {
		trash := get(t, "?trash=1")
		if len(trash) != 2 {
			t.Fatalf("?trash=1 = %d rows, want 2", len(trash))
		}
		for _, tc := range []struct {
			id        int64
			deletedAt int64
			daysLeft  float64
		}{
			{2, recent, 28},
			{3, expired, 0},
		} {
			row, ok := trash[tc.id]
			if !ok {
				t.Fatalf("?trash=1 missing shot %d", tc.id)
			}
			if got, want := row["trashedAt"], float64(tc.deletedAt); got != want {
				t.Errorf("shot %d: trashedAt = %v, want %v", tc.id, got, want)
			}
			if got := row["daysLeft"]; got != tc.daysLeft {
				t.Errorf("shot %d: daysLeft = %v, want %v", tc.id, got, tc.daysLeft)
			}
		}
	})

	t.Run("active rows carry neither key", func(t *testing.T) {
		active := get(t, "")
		row, ok := active[1]
		if !ok {
			t.Fatalf("active list missing shot 1: %v", active)
		}
		if v, ok := row["trashedAt"]; ok {
			t.Errorf("active row has trashedAt = %v", v)
		}
		if v, ok := row["daysLeft"]; ok {
			t.Errorf("active row has daysLeft = %v", v)
		}
	})
}

func TestScoredAnnotatedShots_EveryMachineWithoutTrash(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	full := fullScoreShot(300)
	dur := int64(300)
	insertShot(t, sqlDB, 1, 1_700_000_000, &dur, "P", map[string]any{"datapoints": full["datapoints"]}, map[string]any{"coffee": "A", "dose": 18.0})
	insertShot(t, sqlDB, 2, 1_700_000_100, &dur, "P", map[string]any{"datapoints": full["datapoints"]}, map[string]any{"coffee": "A", "dose": 18.0})
	insertShot(t, sqlDB, 3, 1_700_000_200, &dur, "P", map[string]any{"datapoints": full["datapoints"]}, map[string]any{"coffee": "B"})
	if _, err := sqlDB.Exec(`UPDATE shots SET machine_id = 2 WHERE id = 2`); err != nil {
		t.Fatal(err)
	}
	insertTrashEntry(t, sqlDB, 1, 1_700_000_300)
	insertShot(t, sqlDB, 4, 1_700_000_400, &dur, "P", map[string]any{"datapoints": full["datapoints"]}, map[string]any{"coffee": "A", "dose": 18.0})
	rows, err := repo.ScoredAnnotatedShots(func(s Shot) bool {
		ann, _ := s["annotation"].(map[string]any)
		return ann["coffee"] == "A"
	})
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]bool{}
	for _, r := range rows {
		got[r.Shot.id()] = r.Score != nil
	}
	if len(got) != 2 || !got[2] || !got[4] {
		t.Fatalf("want shots 2 (machine 2) and 4 scored, trashed 1 and bean B left out: %v", got)
	}
}
