package system

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// TestSyncDefaultMachineShots_CounterResetClearsBlocklist is the reporter's
// #1824 scenario end to end: a machine whose shot counter was reset reports
// latest 72 while ids 1..150 sit in the blocklist from the previous counter.
// Before the fix the sync logged "already up to date (shots: 0)" and imported
// nothing at all; now the stale entries are cleared and 1..72 come in, minus
// the two ids the fake machine cannot serve (an empty 200 and the newest id's
// 404, which #1197 deliberately retries instead of blocklisting).
func TestSyncDefaultMachineShots_CounterResetClearsBlocklist(t *testing.T) {
	p, sqlDB := newTestPoller(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	for i := 1; i <= 150; i++ {
		if err := repo.AppendToBlocklist(strconv.Itoa(i)); err != nil {
			t.Fatalf("AppendToBlocklist(%d): %v", i, err)
		}
	}

	shotsByID := map[string]string{}
	for i := 1; i <= 72; i++ {
		if i == 70 {
			shotsByID[strconv.Itoa(i)] = "" // 200 with an empty body
			continue
		}
		if i == 72 {
			continue // newest id 404s for now -> #1197 retry, never blocklisted
		}
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), strconv.Itoa(i*1000))
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":72}]`, shotsByID)
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	// 1..69 and 71 are readable; 70 (empty body) and 72 (newest 404) are not.
	for i := 1; i <= 72; i++ {
		s, err := repo.FindByID(int64(i))
		if err != nil {
			t.Fatalf("FindByID(%d): %v", i, err)
		}
		readable := i != 70 && i != 72
		if readable && s == nil {
			t.Fatalf("shot %d missing after the counter-reset sync", i)
		}
		if !readable && s != nil {
			t.Fatalf("shot %d was imported although the machine could not serve it", i)
		}
	}
	if n, err := repo.Count(); err != nil {
		t.Fatalf("Count: %v", err)
	} else if n != 70 {
		t.Fatalf("shot count = %d, want 70 (1..69 plus 71)", n)
	}

	block, err := repo.GetBlocklist()
	if err != nil {
		t.Fatalf("GetBlocklist: %v", err)
	}
	if len(block) != 0 {
		t.Fatalf("blocklist = %v, want empty (machine 1's stale entries cleared)", block)
	}
}

// TestSyncGaggiuinoMachineShots_CounterResetClearsOnlyOwnEntries is the #1824
// scoping half: machine 3's counter reset must clear machine 3's entries only.
// Another machine's global ids and a demo id stay in the blocklist, and none of
// them pull the cursor.
func TestSyncGaggiuinoMachineShots_CounterResetClearsOnlyOwnEntries(t *testing.T) {
	p, registry, repo := newOtherMachinesPoller(t)
	m3 := addOtherMachine(t, registry, "Third", "gaggiuino", "machine3.test", true)

	// Machine 3's own ids, another machine's id and a demo id share the list.
	owned := []string{
		strconv.FormatInt(shots.ToGlobalShotID(m3.ID, 1), 10),
		strconv.FormatInt(shots.ToGlobalShotID(m3.ID, 40), 10),
		strconv.FormatInt(shots.ToGlobalShotID(m3.ID, 90), 10),
	}
	otherMachine := strconv.FormatInt(shots.ToGlobalShotID(m3.ID+1, 7), 10)
	demo := "900000001"
	for _, v := range append(append([]string{}, owned...), otherMachine, demo) {
		if err := repo.AppendToBlocklist(v); err != nil {
			t.Fatalf("AppendToBlocklist(%q): %v", v, err)
		}
	}

	shotsByID := map[string]string{}
	for i := 1; i <= 5; i++ {
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), strconv.Itoa(i*1000))
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":5}]`, shotsByID)
	withOtherMachineSyncServer(t, map[int64]string{m3.ID: srv.URL})

	if err := p.syncGaggiuinoMachineShots(context.Background(), m3); err != nil {
		t.Fatalf("syncGaggiuinoMachineShots: %v", err)
	}

	for i := 1; i <= 5; i++ {
		globalID := shots.ToGlobalShotID(m3.ID, int64(i))
		if s, err := repo.FindByID(globalID); err != nil {
			t.Fatalf("FindByID(%d): %v", globalID, err)
		} else if s == nil {
			t.Fatalf("shot %d missing after the counter-reset sync", globalID)
		}
	}

	block, err := repo.GetBlocklist()
	if err != nil {
		t.Fatalf("GetBlocklist: %v", err)
	}
	for _, gone := range owned {
		if blocklistHas(block, gone) {
			t.Fatalf("blocklist = %v, want machine 3's entry %q removed", block, gone)
		}
	}
	for _, kept := range []string{otherMachine, demo} {
		if !blocklistHas(block, kept) {
			t.Fatalf("blocklist = %v, want %q left untouched", block, kept)
		}
	}
	if len(block) != 2 {
		t.Fatalf("blocklist = %v, want exactly the other machine's and the demo id", block)
	}
}

// TestBackfillShots_AllNotFoundBlocklistsNothing is the #1824 third point: a
// machine that 404s every id it was asked for is failing, not reporting
// deleted shots. Nothing is blocklisted, the error is stamped as a sync error,
// and a later run against a healthy machine imports everything.
func TestBackfillShots_AllNotFoundBlocklistsNothing(t *testing.T) {
	p, sqlDB := newTestPoller(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	notFound := func(_ context.Context, native int64) (map[string]any, int, error) {
		return nil, http.StatusNotFound, errors.New("machine returned HTTP 404")
	}
	keep := func(shot map[string]any, _ int64) (bool, error) {
		shot["machineId"] = int64(1)
		return true, nil
	}

	recordErr, err := p.backfillShots(context.Background(), 1, 4, notFound, keep, systemBackfillLogs)
	if err == nil {
		t.Fatal("backfillShots succeeded on an all-404 run, want a retryable error")
	}
	if !recordErr {
		t.Fatal("all-404 run must report recordErr=true so the caller stamps a sync error")
	}
	block, gerr := repo.GetBlocklist()
	if gerr != nil {
		t.Fatalf("GetBlocklist: %v", gerr)
	}
	if len(block) != 0 {
		t.Fatalf("blocklist = %v, want empty after an all-404 run", block)
	}

	// The machine recovers: everything is imported on the next run.
	healthy := func(_ context.Context, native int64) (map[string]any, int, error) {
		return map[string]any{"id": native, "datapoints": []any{}}, http.StatusOK, nil
	}
	if recordErr, err := p.backfillShots(context.Background(), 1, 4, healthy, keep, systemBackfillLogs); err != nil {
		t.Fatalf("backfillShots after recovery: %v (recordErr=%v)", err, recordErr)
	}
	for i := int64(1); i <= 4; i++ {
		if s, err := repo.FindByID(i); err != nil {
			t.Fatalf("FindByID(%d): %v", i, err)
		} else if s == nil {
			t.Fatalf("shot %d missing after the recovered run", i)
		}
	}
}

// TestBackfillShots_EmptyBodySkippedNotBlocklisted is the #1824 fourth point: a
// 200 with a zero-length body is skipped and logged as an empty response, and
// never blocklisted (that would mean "permanently gone", #1151).
func TestBackfillShots_EmptyBodySkippedNotBlocklisted(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	p, sqlDB := newTestPoller(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	srv := newSyncFakeMachine(t, `[{"lastShotId":3}]`, map[string]string{
		"1": shotJSON(`1`, "1000"),
		"2": "", // 200 with an empty body
		"3": shotJSON(`3`, "3000"),
	})
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	if s, err := repo.FindByID(2); err != nil {
		t.Fatalf("FindByID(2): %v", err)
	} else if s != nil {
		t.Fatal("shot 2 was imported from an empty body")
	}
	block, err := repo.GetBlocklist()
	if err != nil {
		t.Fatalf("GetBlocklist: %v", err)
	}
	if len(block) != 0 {
		t.Fatalf("blocklist = %v, want empty (an empty body is skipped, not blocklisted)", block)
	}
	if out := buf.String(); !strings.Contains(out, "empty response") {
		t.Fatalf("log does not mention the empty response:\n%s", out)
	}
}

// TestSyncDefaultMachineShots_UpToDateLogShowsCursorAndBlocklistCount is the
// #1824 first point: the "already up to date" line must report the cursor it
// actually compared and how many of this machine's blocklist entries fed it,
// not just the local max id — the misleading log that hid the wedge.
func TestSyncDefaultMachineShots_UpToDateLogShowsCursorAndBlocklistCount(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	p, sqlDB := newTestPoller(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	// Cursor 8 comes from the blocklist; an unrelated machine's id must not
	// be counted.
	for _, v := range []string{"7", "8", "20000003"} {
		if err := repo.AppendToBlocklist(v); err != nil {
			t.Fatalf("AppendToBlocklist(%q): %v", v, err)
		}
	}

	srv := newSyncFakeMachine(t, `[{"lastShotId":8}]`, map[string]string{})
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	out := buf.String()
	want := "already up to date (latest 8, cursor 8, local shots up to 0, 2 blocklisted)"
	if !strings.Contains(out, want) {
		t.Fatalf("log does not contain %q:\n%s", want, out)
	}
}

// TestBackfillShots_CounterResetKeepsOtherMachinesInSync guards the reset
// against over-clearing at the helper level: clearing machine 2's stale entries
// leaves machine 1's entries intact, so machine 1's own cursor is unaffected.
func TestBackfillShots_CounterResetScopedToMachine(t *testing.T) {
	p, sqlDB := newTestPoller(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	for _, v := range []string{"9", "20000050"} {
		if err := repo.AppendToBlocklist(v); err != nil {
			t.Fatalf("AppendToBlocklist(%q): %v", v, err)
		}
	}

	fetch := func(_ context.Context, native int64) (map[string]any, int, error) {
		return map[string]any{"id": native, "datapoints": []any{}}, http.StatusOK, nil
	}
	keep := func(shot map[string]any, native int64) (bool, error) {
		shot["id"] = shots.ToGlobalShotID(2, native)
		shot["machineId"] = int64(2)
		return true, nil
	}

	if _, err := p.backfillShots(context.Background(), 2, 3, fetch, keep, systemBackfillLogs); err != nil {
		t.Fatalf("backfillShots: %v", err)
	}

	block, err := repo.GetBlocklist()
	if err != nil {
		t.Fatalf("GetBlocklist: %v", err)
	}
	if blocklistHas(block, "20000050") {
		t.Fatalf("blocklist = %v, want machine 2's stale entry removed", block)
	}
	if !blocklistHas(block, "9") {
		t.Fatalf("blocklist = %v, want machine 1's entry 9 untouched", block)
	}
}

// TestBackfillShots_TransportErrorLeavesCollectedNotFoundUnblocklisted pins the
// documented #1824 decision: a transport error mid-run aborts it, and the 404s
// collected before it stay out of the blocklist because the run was not healthy.
func TestBackfillShots_TransportErrorLeavesCollectedNotFoundUnblocklisted(t *testing.T) {
	p, sqlDB := newTestPoller(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	fetch := func(_ context.Context, native int64) (map[string]any, int, error) {
		switch native {
		case 2:
			return nil, http.StatusNotFound, errors.New("machine returned HTTP 404")
		case 3:
			return nil, 0, errors.New("connection reset")
		}
		return map[string]any{"id": native, "datapoints": []any{}}, http.StatusOK, nil
	}
	keep := func(shot map[string]any, _ int64) (bool, error) {
		shot["machineId"] = int64(1)
		return true, nil
	}

	recordErr, err := p.backfillShots(context.Background(), 1, 3, fetch, keep, systemBackfillLogs)
	if err == nil {
		t.Fatal("backfillShots hid the transport error")
	}
	if !recordErr {
		t.Fatal("a transport error must report recordErr=true")
	}
	block, gerr := repo.GetBlocklist()
	if gerr != nil {
		t.Fatalf("GetBlocklist: %v", gerr)
	}
	if len(block) != 0 {
		t.Fatalf("blocklist = %v, want empty (the run was not healthy)", block)
	}
}

// TestBackfillShots_CounterResetRemoveErrorIsLocalDBError pins that a failed
// blocklist removal is reported like every other local DB error — recordErr
// false — so a reachable machine is not flipped offline by it.
func TestBackfillShots_CounterResetRemoveErrorIsLocalDBError(t *testing.T) {
	p, sqlDB := newTestPoller(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	if err := repo.AppendToBlocklist("150"); err != nil {
		t.Fatalf("AppendToBlocklist: %v", err)
	}
	// Replace the table with a view of the same content: GetBlocklist still
	// reads the stale entry (so the reset is detected), but RemoveFromBlocklist's
	// DELETE fails like any other local DB error.
	if _, err := sqlDB.Exec(`DROP TABLE blocklist`); err != nil {
		t.Fatalf("dropping blocklist table: %v", err)
	}
	if _, err := sqlDB.Exec(`CREATE VIEW blocklist AS SELECT '150' AS value`); err != nil {
		t.Fatalf("creating blocklist view: %v", err)
	}

	recordErr, err := p.backfillShots(context.Background(), 1, 72,
		func(_ context.Context, native int64) (map[string]any, int, error) {
			return map[string]any{"id": native, "datapoints": []any{}}, http.StatusOK, nil
		},
		func(shot map[string]any, _ int64) (bool, error) { return true, nil },
		systemBackfillLogs)
	if err == nil {
		t.Fatal("backfillShots hid the failing blocklist removal")
	}
	if recordErr {
		t.Fatal("a local DB error must report recordErr=false")
	}
}

// TestSyncDefaultMachineShots_NewestShotDeletedIsNotACounterReset is the PR
// #1826 finding: GaggiMate's latest id is just the highest id in its index, so
// permanently deleting the newest shot drops it below a blocklisted id that is
// still a genuine delete. The local state proves this — GLP already holds shots
// up to 49 and latest is 49 — so no reset is inferred, the user's permanent
// deletes (20 and 50) stay blocklisted and nothing is re-fetched.
func TestSyncDefaultMachineShots_NewestShotDeletedIsNotACounterReset(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	p, sqlDB := newTestPoller(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	for i := 1; i <= 49; i++ {
		shot := shots.Shot{"id": int64(i), "timestamp": int64(i * 1000), "datapoints": []any{}, "machineId": int64(1)}
		if err := repo.Upsert(shot); err != nil {
			t.Fatalf("Upsert(%d): %v", i, err)
		}
	}
	for _, v := range []string{"20", "50"} {
		if err := repo.AppendToBlocklist(v); err != nil {
			t.Fatalf("AppendToBlocklist(%q): %v", v, err)
		}
	}

	// The machine still serves shot 49 unchanged: the counter-reset check
	// finds no reset, so the sync is up to date.
	srv := newSyncFakeMachine(t, `[{"lastShotId":49}]`, map[string]string{"49": shotJSON("49", "49000")})
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	block, err := repo.GetBlocklist()
	if err != nil {
		t.Fatalf("GetBlocklist: %v", err)
	}
	for _, kept := range []string{"20", "50"} {
		if !blocklistHas(block, kept) {
			t.Fatalf("blocklist = %v, want the permanent delete %q kept", block, kept)
		}
	}
	if len(block) != 2 {
		t.Fatalf("blocklist = %v, want exactly the two permanent deletes", block)
	}
	if n, err := repo.Count(); err != nil {
		t.Fatalf("Count: %v", err)
	} else if n != 49 {
		t.Fatalf("shot count = %d, want 49 (nothing re-imported)", n)
	}
	if out := buf.String(); !strings.Contains(out, "already up to date") {
		t.Fatalf("log does not report the sync as up to date:\n%s", out)
	}
}

// TestSyncDefaultMachineShots_ZeroLatestKeepsBlocklist pins the other half of
// #1826: a machine reporting latest 0 has nothing to sync, and a transient 0
// must not be read as a reset that wipes the blocklist.
func TestSyncDefaultMachineShots_ZeroLatestKeepsBlocklist(t *testing.T) {
	p, sqlDB := newTestPoller(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	for _, v := range []string{"20", "50"} {
		if err := repo.AppendToBlocklist(v); err != nil {
			t.Fatalf("AppendToBlocklist(%q): %v", v, err)
		}
	}

	srv := newSyncFakeMachine(t, `[{"lastShotId":0}]`, map[string]string{})
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	block, err := repo.GetBlocklist()
	if err != nil {
		t.Fatalf("GetBlocklist: %v", err)
	}
	if len(block) != 2 {
		t.Fatalf("blocklist = %v, want both entries kept on a latest-0 report", block)
	}
	for _, kept := range []string{"20", "50"} {
		if !blocklistHas(block, kept) {
			t.Fatalf("blocklist = %v, want %q kept", block, kept)
		}
	}
}

// TestSyncDefaultMachineShots_CounterResetEmptyBlocklistStartsEpoch is the
// #2315 core: a machine whose counter was reset with an EMPTY blocklist. GLP
// holds 1..200, the machine re-issues 1..5 with new timestamps, and the new
// shots land after every number the old epoch used — their own number and
// epoch recorded, the old shots (and their annotation) untouched.
func TestSyncDefaultMachineShots_CounterResetEmptyBlocklistStartsEpoch(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	for i := int64(1); i <= 200; i++ {
		shot := shots.Shot{"id": shots.ToGlobalShotID(machineID, i), "timestamp": int64(1775000000 + i*600), "datapoints": []any{}, "machineId": machineID}
		if err := repo.Upsert(shot); err != nil {
			t.Fatalf("Upsert(%d): %v", i, err)
		}
	}
	if err := repo.SaveAnnotation(shots.ToGlobalShotID(machineID, 5), map[string]any{"rating": 4.0}); err != nil {
		t.Fatalf("SaveAnnotation(native 5): %v", err)
	}

	shotsByID := map[string]string{}
	for i := 1; i <= 5; i++ {
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), strconv.Itoa(1790000000+i*600))
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":5}]`, shotsByID)
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	for i := int64(1); i <= 5; i++ {
		globalID := shots.ToGlobalShotID(machineID, 200+i)
		s, ferr := repo.FindByID(globalID)
		if ferr != nil {
			t.Fatalf("FindByID(%d): %v", globalID, ferr)
		}
		if s == nil {
			t.Fatalf("shot %d missing after the counter-reset sync", globalID)
		}
		if got := s["nativeId"]; got != globalID {
			t.Fatalf("shot %d nativeId = %#v, want %d", globalID, got, globalID)
		}
		if got := s["machineShotId"]; got != i {
			t.Fatalf("shot %d machineShotId = %#v, want %d", globalID, got, i)
		}
		if got := s["shotEpoch"]; got != int64(1) {
			t.Fatalf("shot %d shotEpoch = %#v, want 1", globalID, got)
		}
	}

	// The old shot of the same native id keeps its data — it is never overwritten.
	old, ferr := repo.FindByID(shots.ToGlobalShotID(machineID, 5))
	if ferr != nil {
		t.Fatalf("FindByID(native 5): %v", ferr)
	}
	if old == nil {
		t.Fatal("shot 5 disappeared after the counter-reset sync")
	}
	if got := old["timestamp"]; got != int64(1775000000+5*600) {
		t.Fatalf("shot 5 timestamp = %#v, want the old %d", got, 1775000000+5*600)
	}
	ann, _ := old["annotation"].(map[string]any)
	if ann["rating"] != 4.0 {
		t.Fatalf("shot 5 annotation = %#v, want rating 4.0 kept", old["annotation"])
	}

	if n, err := repo.Count(); err != nil {
		t.Fatalf("Count: %v", err)
	} else if n != 205 {
		t.Fatalf("shot count = %d, want 205 (1..200 plus the five new ones)", n)
	}
	epoch, eerr := repo.CurrentShotEpoch(machineID)
	if eerr != nil {
		t.Fatalf("CurrentShotEpoch: %v", eerr)
	}
	if epoch.Epoch != 1 || epoch.Offset != 200 {
		t.Fatalf("CurrentShotEpoch = %+v, want {1 200}", epoch)
	}

	// A second sync finds the epoch's shots and does nothing.
	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("second syncDefaultMachineShots: %v", err)
	}
	if out := buf.String(); !strings.Contains(out, "already up to date") {
		t.Fatalf("second sync log has no \"already up to date\":\n%s", out)
	}
	if n, err := repo.Count(); err != nil {
		t.Fatalf("Count: %v", err)
	} else if n != 205 {
		t.Fatalf("shot count after the second sync = %d, want 205", n)
	}
}

// TestSyncDefaultMachineShots_CounterResetWithBlocklistContinuesPastIt pins
// #2315's offset rule: the new epoch continues after the highest GLP number
// this epoch used, stored OR blocklisted, so a blocklisted id is never reused.
// Old blocklist entries stay (they now lie at or below the offset) and do not
// wedged the new epoch's cursor.
func TestSyncDefaultMachineShots_CounterResetWithBlocklistContinuesPastIt(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	for i := int64(1); i <= 200; i++ {
		shot := shots.Shot{"id": shots.ToGlobalShotID(machineID, i), "timestamp": int64(1775000000 + i*600), "datapoints": []any{}, "machineId": machineID}
		if err := repo.Upsert(shot); err != nil {
			t.Fatalf("Upsert(%d): %v", i, err)
		}
	}
	for _, v := range []string{"150", "210"} {
		if err := repo.AppendToBlocklist(v); err != nil {
			t.Fatalf("AppendToBlocklist(%q): %v", v, err)
		}
	}

	shotsByID := map[string]string{}
	for i := 1; i <= 3; i++ {
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), strconv.Itoa(1790000000+i*600))
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":3}]`, shotsByID)
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	epoch, eerr := repo.CurrentShotEpoch(machineID)
	if eerr != nil {
		t.Fatalf("CurrentShotEpoch: %v", eerr)
	}
	if epoch.Epoch != 1 || epoch.Offset != 210 {
		t.Fatalf("CurrentShotEpoch = %+v, want {1 210}", epoch)
	}
	for i := int64(1); i <= 3; i++ {
		globalID := shots.ToGlobalShotID(machineID, 210+i)
		s, ferr := repo.FindByID(globalID)
		if ferr != nil {
			t.Fatalf("FindByID(%d): %v", globalID, ferr)
		}
		if s == nil {
			t.Fatalf("shot %d missing after the counter-reset sync", globalID)
		}
		if got := s["machineShotId"]; got != i {
			t.Fatalf("shot %d machineShotId = %#v, want %d", globalID, got, i)
		}
	}
	block, err := repo.GetBlocklist()
	if err != nil {
		t.Fatalf("GetBlocklist: %v", err)
	}
	if len(block) != 2 || !blocklistHas(block, "150") || !blocklistHas(block, "210") {
		t.Fatalf("blocklist = %v, want exactly the two old entries kept", block)
	}
}

// TestSyncDefaultMachineShots_NewestShotsDeletedOnMachineIsNotAReset pins the
// #2315 false positive: GaggiMate's latest is only the highest id in its
// index, so deleting the newest shots drops it below GLP's max while the
// overlapping shot still carries its stored timestamp. No epoch starts.
func TestSyncDefaultMachineShots_NewestShotsDeletedOnMachineIsNotAReset(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	for i := int64(1); i <= 50; i++ {
		shot := shots.Shot{"id": shots.ToGlobalShotID(machineID, i), "timestamp": int64(1775000000 + i*600), "datapoints": []any{}, "machineId": machineID}
		if err := repo.Upsert(shot); err != nil {
			t.Fatalf("Upsert(%d): %v", i, err)
		}
	}
	shotsByID := map[string]string{}
	for i := 1; i <= 48; i++ {
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), strconv.Itoa(1775000000+i*600))
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":48}]`, shotsByID)
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	epoch, eerr := repo.CurrentShotEpoch(machineID)
	if eerr != nil {
		t.Fatalf("CurrentShotEpoch: %v", eerr)
	}
	if epoch.Epoch != 0 || epoch.Offset != 0 {
		t.Fatalf("CurrentShotEpoch = %+v, want {0 0} (no reset)", epoch)
	}
	if n, err := repo.Count(); err != nil {
		t.Fatalf("Count: %v", err)
	} else if n != 50 {
		t.Fatalf("shot count = %d, want 50 (nothing re-imported)", n)
	}
	if out := buf.String(); !strings.Contains(out, "already up to date") {
		t.Fatalf("log does not report the sync as up to date:\n%s", out)
	}
}

// TestSyncDefaultMachineShots_UnreadableProbeIsNotAReset pins the #2315 probe
// fallback: a 404 on the probe shot is not an error and blocklists nothing;
// the next lower stored shot (47, unchanged) gives the "no reset" verdict.
func TestSyncDefaultMachineShots_UnreadableProbeIsNotAReset(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	for i := int64(1); i <= 50; i++ {
		shot := shots.Shot{"id": shots.ToGlobalShotID(machineID, i), "timestamp": int64(1775000000 + i*600), "datapoints": []any{}, "machineId": machineID}
		if err := repo.Upsert(shot); err != nil {
			t.Fatalf("Upsert(%d): %v", i, err)
		}
	}
	// latest 48, but shot 48 itself 404s.
	shotsByID := map[string]string{}
	for i := 1; i <= 47; i++ {
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), strconv.Itoa(1775000000+i*600))
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":48}]`, shotsByID)
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	epoch, eerr := repo.CurrentShotEpoch(machineID)
	if eerr != nil {
		t.Fatalf("CurrentShotEpoch: %v", eerr)
	}
	if epoch.Epoch != 0 || epoch.Offset != 0 {
		t.Fatalf("CurrentShotEpoch = %+v, want {0 0} (no reset)", epoch)
	}
	block, err := repo.GetBlocklist()
	if err != nil {
		t.Fatalf("GetBlocklist: %v", err)
	}
	if len(block) != 0 {
		t.Fatalf("blocklist = %v, want empty", block)
	}
	if n, cerr := repo.Count(); cerr != nil {
		t.Fatalf("Count: %v", cerr)
	} else if n != 50 {
		t.Fatalf("shot count = %d, want 50 (nothing re-imported)", n)
	}
}

// TestSyncGaggiMateShots_CounterResetStartsEpoch is the #2315 GaggiMate half:
// the counter reset is detected through the .slog timestamps too, and the new
// epoch's shots land after the old ones without touching them.
func TestSyncGaggiMateShots_CounterResetStartsEpoch(t *testing.T) {
	sqlDB := newTestDB(t)
	registry := machines.NewRegistry(sqlDB)
	if err := registry.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	name, typ, host := "GaggiMate", "gaggimate", "gaggimate.test"
	gm, err := registry.CreateMachine(machines.MachineInput{Name: &name, Type: &typ, Host: &host})
	if err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	if _, err := registry.SetDefaultMachine(gm.ID); err != nil {
		t.Fatalf("SetDefaultMachine(%d): %v", gm.ID, err)
	}

	p := NewPoller(registry, fakeAdapterProvider{adapter: &fakeAdapter{}}, newHubForTest(), newDisabledHAClient())
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	for n := int64(1); n <= 10; n++ {
		shot := shots.Shot{"id": shots.ToGlobalShotID(gm.ID, n), "timestamp": n * 1000, "datapoints": []any{}, "machineId": gm.ID}
		if err := repo.Upsert(shot); err != nil {
			t.Fatalf("Upsert(native %d): %v", n, err)
		}
	}

	withGaggiMateSyncSeams(t, 2, func(_ context.Context, _ string, nativeID int64) (map[string]any, int, error) {
		return map[string]any{"id": nativeID, "timestamp": nativeID*1000 + 999999, "datapoints": []any{}}, http.StatusOK, nil
	})

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	for n := int64(1); n <= 2; n++ {
		globalID := shots.ToGlobalShotID(gm.ID, 10+n)
		s, ferr := repo.FindByID(globalID)
		if ferr != nil {
			t.Fatalf("FindByID(%d): %v", globalID, ferr)
		}
		if s == nil {
			t.Fatalf("shot %d missing after the counter-reset sync", globalID)
		}
		if got := s["machineShotId"]; got != n {
			t.Fatalf("shot %d machineShotId = %#v, want %d", globalID, got, n)
		}
	}
	old, ferr := repo.FindByID(shots.ToGlobalShotID(gm.ID, 1))
	if ferr != nil {
		t.Fatalf("FindByID(old shot): %v", ferr)
	}
	if old == nil {
		t.Fatal("the old epoch's first shot disappeared")
	}
	if got := old["timestamp"]; got != int64(1000) {
		t.Fatalf("old shot timestamp = %#v, want 1000", got)
	}
}

// seedEpochZeroShots stores the default machine's shots from..to in epoch 0
// with the timestamps an old counter gave them.
func seedEpochZeroShots(t *testing.T, repo *shots.Repository, machineID, from, to int64) {
	t.Helper()
	for i := from; i <= to; i++ {
		shot := shots.Shot{"id": shots.ToGlobalShotID(machineID, i), "timestamp": int64(1775000000 + i*600), "datapoints": []any{}, "machineId": machineID}
		if err := repo.Upsert(shot); err != nil {
			t.Fatalf("Upsert(%d): %v", i, err)
		}
	}
}

// assertEpoch fails unless the machine's current counter epoch is want.
func assertEpoch(t *testing.T, repo *shots.Repository, machineID int64, want shots.ShotEpoch) {
	t.Helper()
	got, err := repo.CurrentShotEpoch(machineID)
	if err != nil {
		t.Fatalf("CurrentShotEpoch: %v", err)
	}
	if got != want {
		t.Fatalf("CurrentShotEpoch = %+v, want %+v", got, want)
	}
}

// assertShotCount fails unless the shots table holds want rows.
func assertShotCount(t *testing.T, repo *shots.Repository, want int) {
	t.Helper()
	n, err := repo.Count()
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if n != want {
		t.Fatalf("shot count = %d, want %d", n, want)
	}
}

// waitForShotCount waits for a sync running in the background.
func waitForShotCount(t *testing.T, repo *shots.Repository, want int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if n, err := repo.Count(); err == nil && n == want {
			return
		}
	}
	assertShotCount(t, repo, want)
}

// TestSyncDefaultMachineShots_CounterResetDetectedWhenLatestPassesLocalMax is
// the review finding: after a reset the user brewed more shots than GLP held
// before the next sync, so latest (7) is not below the local max (5). The
// probe of stored shot 5 sees another timestamp, so all seven new shots land
// in a new epoch instead of 6 and 7 continuing the old counter.
func TestSyncDefaultMachineShots_CounterResetDetectedWhenLatestPassesLocalMax(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 1, 5)

	shotsByID := map[string]string{}
	for i := 1; i <= 7; i++ {
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), strconv.Itoa(1790000000+i*600))
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":7}]`, shotsByID)
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	assertEpoch(t, repo, machineID, shots.ShotEpoch{Epoch: 1, Offset: 5})
	assertShotCount(t, repo, 12)
	for i := int64(1); i <= 7; i++ {
		s, err := repo.FindByID(shots.ToGlobalShotID(machineID, 5+i))
		if err != nil || s == nil {
			t.Fatalf("FindByID(GLP number %d) = %v, %v; want the new shot %d", 5+i, s, err, i)
		}
		if got := s["machineShotId"]; got != i {
			t.Fatalf("GLP number %d machineShotId = %#v, want %d", 5+i, got, i)
		}
	}
	old, err := repo.FindByID(shots.ToGlobalShotID(machineID, 5))
	if err != nil || old == nil {
		t.Fatalf("FindByID(5) = %v, %v", old, err)
	}
	if got := old["timestamp"]; got != int64(1775000000+5*600) {
		t.Fatalf("shot 5 timestamp = %#v, want the old one kept", got)
	}
}

// TestSyncDefaultMachineShots_NewShotsAboveLocalMaxAreNotAReset is the
// control: the machine still has shots 1..5 with their stored timestamps, so
// 6 and 7 continue epoch 0.
func TestSyncDefaultMachineShots_NewShotsAboveLocalMaxAreNotAReset(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 1, 5)

	shotsByID := map[string]string{}
	for i := 1; i <= 7; i++ {
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), strconv.Itoa(1775000000+i*600))
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":7}]`, shotsByID)
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
	assertShotCount(t, repo, 7)
	if s, err := repo.FindByID(shots.ToGlobalShotID(machineID, 7)); err != nil || s == nil {
		t.Fatalf("FindByID(7) = %v, %v; want shot 7 in epoch 0", s, err)
	}
}

// TestSyncDefaultMachineShots_CounterResetDetectedWhenLowShotsDeleted is the
// review finding: GLP holds only shots 41..50 of this epoch (1..40 deleted
// and blocklisted), so after a reset no stored shot sits at or below latest
// (3). The machine's shot 3 is newer than GLP's newest shot 50, which only a
// reset explains, so the new shots import in a new epoch.
func TestSyncDefaultMachineShots_CounterResetDetectedWhenLowShotsDeleted(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 41, 50)
	for i := int64(1); i <= 40; i++ {
		if err := repo.AppendToBlocklist(strconv.FormatInt(shots.ToGlobalShotID(machineID, i), 10)); err != nil {
			t.Fatalf("AppendToBlocklist(%d): %v", i, err)
		}
	}

	shotsByID := map[string]string{}
	for i := 1; i <= 3; i++ {
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), strconv.Itoa(1790000000+i*600))
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":3}]`, shotsByID)
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	assertEpoch(t, repo, machineID, shots.ShotEpoch{Epoch: 1, Offset: 50})
	assertShotCount(t, repo, 13)
	for i := int64(1); i <= 3; i++ {
		s, err := repo.FindByID(shots.ToGlobalShotID(machineID, 50+i))
		if err != nil || s == nil {
			t.Fatalf("FindByID(GLP number %d) = %v, %v; want the new shot %d", 50+i, s, err, i)
		}
		if got := s["machineShotId"]; got != i {
			t.Fatalf("GLP number %d machineShotId = %#v, want %d", 50+i, got, i)
		}
	}
}

// TestSyncDefaultMachineShots_OlderShotBelowDeletedRangeIsNotAReset is the
// control: no reset, the machine only lost its shots 4..50, and its shot 3
// (deleted in GLP) is older than GLP's newest shot 50. Nothing changes.
func TestSyncDefaultMachineShots_OlderShotBelowDeletedRangeIsNotAReset(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 41, 50)

	shotsByID := map[string]string{}
	for i := 1; i <= 3; i++ {
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), strconv.Itoa(1775000000+i*600))
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":3}]`, shotsByID)
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
	assertShotCount(t, repo, 10)
}

// TestSyncDefaultMachineShots_StringTimestampIsNotAReset is the review
// finding: a firmware that quotes the timestamp stores 0 (the shots package
// reads only JSON numbers), so the probe must not parse the quoted value and
// call the difference a reset. Here the machine's newest shot 5 was deleted
// (latest 4): before the fix shots 1..4 were imported again as a new epoch.
func TestSyncDefaultMachineShots_StringTimestampIsNotAReset(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	shotsByID := map[string]string{}
	for i := 1; i <= 5; i++ {
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), `"`+strconv.Itoa(1775000000+i*600)+`"`)
	}
	first := newSyncFakeMachine(t, `[{"lastShotId":5}]`, shotsByID)
	withSyncTestServer(t, first.URL)
	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("first syncDefaultMachineShots: %v", err)
	}
	assertShotCount(t, repo, 5)

	second := newSyncFakeMachine(t, `[{"lastShotId":4}]`, shotsByID)
	withSyncTestServer(t, second.URL)
	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("second syncDefaultMachineShots: %v", err)
	}

	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
	assertShotCount(t, repo, 5)
}

// TestBackfillShots_NoResetProbeIsCachedPerLatest is the review nit: while
// the machine's latest (48) sits below GLP's shots (1..50) without a reset,
// the probe shot is read once, not on every cycle; a new latest probes again.
func TestBackfillShots_NoResetProbeIsCachedPerLatest(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 1, 50)

	reads := map[int64]int{}
	fetch := func(_ context.Context, native int64) (map[string]any, int, error) {
		reads[native]++
		return map[string]any{"id": native, "timestamp": int64(1775000000 + native*600), "datapoints": []any{}}, http.StatusOK, nil
	}
	prepare := func(map[string]any, int64) (bool, error) { return true, nil }
	logs := backfillLogs{prefix: "system: sync"}

	for range 3 {
		if _, err := p.backfillShots(context.Background(), machineID, 48, fetch, prepare, logs); err != nil {
			t.Fatalf("backfillShots(latest 48): %v", err)
		}
	}
	if reads[48] != 1 {
		t.Fatalf("shot 48 read %d times over three cycles, want 1", reads[48])
	}
	if _, err := p.backfillShots(context.Background(), machineID, 47, fetch, prepare, logs); err != nil {
		t.Fatalf("backfillShots(latest 47): %v", err)
	}
	if reads[47] != 1 {
		t.Fatalf("shot 47 read %d times after latest moved to 47, want 1", reads[47])
	}
	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
}

// TestSyncDefaultMachineShots_CounterResetDetectedWhenLatestWithinBlocklistedRange
// is review finding 1: GLP holds 1..5, 6..10 were deleted in GLP
// (blocklisted, cursor 10). After a reset the user brews 7 shots: latest 7
// lies between GLP's newest stored shot and the cursor, and the check used to
// be skipped ("already up to date") until the machine passed 10.
func TestSyncDefaultMachineShots_CounterResetDetectedWhenLatestWithinBlocklistedRange(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 1, 5)
	for i := int64(6); i <= 10; i++ {
		if err := repo.AppendToBlocklist(strconv.FormatInt(shots.ToGlobalShotID(machineID, i), 10)); err != nil {
			t.Fatalf("AppendToBlocklist(%d): %v", i, err)
		}
	}
	shotsByID := map[string]string{}
	for i := 1; i <= 7; i++ {
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), strconv.Itoa(1790000000+i*600))
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":7}]`, shotsByID)
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	assertEpoch(t, repo, machineID, shots.ShotEpoch{Epoch: 1, Offset: 10})
	assertShotCount(t, repo, 12)
	for i := int64(1); i <= 7; i++ {
		s, err := repo.FindByID(shots.ToGlobalShotID(machineID, 10+i))
		if err != nil || s == nil {
			t.Fatalf("FindByID(GLP number %d) = %v, %v; want the new shot %d", 10+i, s, err, i)
		}
	}
}

// TestSyncDefaultMachineShots_UnreadableProbeFallsBackToLowerStoredShot is
// review finding 2: GLP holds 1..5, the machine was reset, the user brewed 7
// and deleted the new shot 5 on the machine. The 404 on shot 5 used to count
// as "no reset" and 6, 7 landed in epoch 0. Now the next lower stored shot
// (4) decides: another timestamp, so a reset.
func TestSyncDefaultMachineShots_UnreadableProbeFallsBackToLowerStoredShot(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 1, 5)
	shotsByID := map[string]string{}
	for i := 1; i <= 7; i++ {
		if i != 5 {
			shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), strconv.Itoa(1790000000+i*600))
		}
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":7}]`, shotsByID)
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	assertEpoch(t, repo, machineID, shots.ShotEpoch{Epoch: 1, Offset: 5})
	assertShotCount(t, repo, 11)
	for _, i := range []int64{1, 2, 3, 4, 6, 7} {
		s, err := repo.FindByID(shots.ToGlobalShotID(machineID, 5+i))
		if err != nil || s == nil {
			t.Fatalf("FindByID(GLP number %d) = %v, %v; want the new shot %d", 5+i, s, err, i)
		}
	}
}

// TestSyncDefaultMachineShots_NoResetVerdictImportsNothing is review finding
// 2: the machine serves none of GLP's shots 1..5 (all 404), only 6 and 7.
// Nothing proves the counter was not reset, so 6 and 7 must not be filed in
// epoch 0; they wait, and the log says why.
func TestSyncDefaultMachineShots_NoResetVerdictImportsNothing(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 1, 5)
	shotsByID := map[string]string{
		"6": shotJSON("6", strconv.Itoa(1775000000+6*600)),
		"7": shotJSON("7", strconv.Itoa(1775000000+7*600)),
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":7}]`, shotsByID)
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
	assertShotCount(t, repo, 5)
	if out := buf.String(); !strings.Contains(out, "nothing imported this cycle") {
		t.Fatalf("log does not say the import was postponed:\n%s", out)
	}
}

// TestSyncDefaultMachineShots_StringTimestampImportsNothingNew pins decision
// D1: a firmware that quotes the timestamp stores 0, so no stored shot can be
// compared and new shots are not imported into the old epoch.
func TestSyncDefaultMachineShots_StringTimestampImportsNothingNew(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	shotsByID := map[string]string{}
	for i := 1; i <= 7; i++ {
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), `"`+strconv.Itoa(1775000000+i*600)+`"`)
	}
	first := newSyncFakeMachine(t, `[{"lastShotId":5}]`, shotsByID)
	withSyncTestServer(t, first.URL)
	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("first syncDefaultMachineShots: %v", err)
	}
	assertShotCount(t, repo, 5)

	second := newSyncFakeMachine(t, `[{"lastShotId":7}]`, shotsByID)
	withSyncTestServer(t, second.URL)
	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("second syncDefaultMachineShots: %v", err)
	}

	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
	assertShotCount(t, repo, 5)
}

// TestBackfillShots_ResetProbeWalkContinuesNextCycle: GLP holds 1..10, the
// machine (no reset) lost 4..10 and brewed 11, 12. One cycle reads at most
// five stored shots (10..6, all 404) and imports nothing; the next cycle
// goes on below them, finds shot 3 unchanged and imports 11 and 12.
func TestBackfillShots_ResetProbeWalkContinuesNextCycle(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 1, 10)

	reads := map[int64]int{}
	fetch := func(_ context.Context, native int64) (map[string]any, int, error) {
		reads[native]++
		if native >= 4 && native <= 10 {
			return nil, http.StatusNotFound, errors.New("not found")
		}
		return map[string]any{"id": native, "timestamp": int64(1775000000 + native*600), "datapoints": []any{}}, http.StatusOK, nil
	}
	prepare := func(map[string]any, int64) (bool, error) { return true, nil }
	logs := backfillLogs{prefix: "system: sync"}

	if _, err := p.backfillShots(context.Background(), machineID, 12, fetch, prepare, logs); err != nil {
		t.Fatalf("first backfillShots: %v", err)
	}
	assertShotCount(t, repo, 10)
	total := 0
	for _, n := range reads {
		total += n
	}
	if total != 5 {
		t.Fatalf("first cycle read %d shots (%v), want 5", total, reads)
	}

	if _, err := p.backfillShots(context.Background(), machineID, 12, fetch, prepare, logs); err != nil {
		t.Fatalf("second backfillShots: %v", err)
	}
	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
	assertShotCount(t, repo, 12)
	if reads[3] != 1 || reads[10] != 1 {
		t.Fatalf("reads = %v, want shot 3 read once and shot 10 not again", reads)
	}
}

// TestSyncDefaultMachineShots_RewoundCounterKeepingOldShotsIsNotAReset is
// review finding 3: GLP holds 41..50 (1..40 deleted and blocklisted). The
// machine keeps its old shots 1 and 2, lost 3..50, and numbered a new shot
// 3. Shot 3 is newer than GLP's newest shot, but shot 1 is not, so the
// numbers were not re-issued from 1: no new epoch, and the deleted shots 1
// and 2 do not come back.
func TestSyncDefaultMachineShots_RewoundCounterKeepingOldShotsIsNotAReset(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 41, 50)
	for i := int64(1); i <= 40; i++ {
		if err := repo.AppendToBlocklist(strconv.FormatInt(shots.ToGlobalShotID(machineID, i), 10)); err != nil {
			t.Fatalf("AppendToBlocklist(%d): %v", i, err)
		}
	}
	shotsByID := map[string]string{
		"1": shotJSON("1", strconv.Itoa(1775000000+1*600)),
		"2": shotJSON("2", strconv.Itoa(1775000000+2*600)),
		"3": shotJSON("3", strconv.Itoa(1790000000)),
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":3}]`, shotsByID)
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
	assertShotCount(t, repo, 10)
}

// TestSyncDefaultMachineShots_WrongClockOnNewestStoredShotIsNotAReset is
// review finding 3: GLP's newest shot 50 carries a wrong clock (year 2000).
// The machine (no reset) only lost 4..50. Its shot 3 is newer than shot 50's
// timestamp but older than GLP's other shots, so it is not a reset.
func TestSyncDefaultMachineShots_WrongClockOnNewestStoredShotIsNotAReset(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 41, 50)
	wrong := shots.Shot{"id": shots.ToGlobalShotID(machineID, 50), "timestamp": int64(946684800), "datapoints": []any{}, "machineId": machineID}
	if err := repo.Upsert(wrong); err != nil {
		t.Fatalf("Upsert(50): %v", err)
	}
	shotsByID := map[string]string{}
	for i := 1; i <= 3; i++ {
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), strconv.Itoa(1775000000+i*600))
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":3}]`, shotsByID)
	withSyncTestServer(t, srv.URL)

	if err := p.syncDefaultMachineShots(context.Background()); err != nil {
		t.Fatalf("syncDefaultMachineShots: %v", err)
	}

	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
	assertShotCount(t, repo, 10)
}

// TestBackfillShots_NoResetCacheKeyIncludesStoredTimestamp is review nit 4:
// a "no reset" verdict for latest 48 must not survive a change of GLP's
// stored shot 48 (a restore with another shot under that number).
func TestBackfillShots_NoResetCacheKeyIncludesStoredTimestamp(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 1, 50)

	reads := map[int64]int{}
	fetch := func(_ context.Context, native int64) (map[string]any, int, error) {
		reads[native]++
		return map[string]any{"id": native, "timestamp": int64(1775000000 + native*600), "datapoints": []any{}}, http.StatusOK, nil
	}
	prepare := func(map[string]any, int64) (bool, error) { return true, nil }
	logs := backfillLogs{prefix: "system: sync"}

	if _, err := p.backfillShots(context.Background(), machineID, 48, fetch, prepare, logs); err != nil {
		t.Fatalf("first backfillShots: %v", err)
	}
	other := shots.Shot{"id": shots.ToGlobalShotID(machineID, 48), "timestamp": int64(1700000000), "datapoints": []any{}, "machineId": machineID}
	if err := repo.Upsert(other); err != nil {
		t.Fatalf("Upsert(48): %v", err)
	}
	if _, err := p.backfillShots(context.Background(), machineID, 48, fetch, prepare, logs); err != nil {
		t.Fatalf("second backfillShots: %v", err)
	}
	if reads[48] < 2 {
		t.Fatalf("shot 48 read %d times, want a new probe after the stored shot changed", reads[48])
	}
	assertEpoch(t, repo, machineID, shots.ShotEpoch{Epoch: 1, Offset: 50})
}

// TestBackfillShots_UncomparableProbeIsNotCached is review nit 4: a probe
// that could not compare (no timestamp on the machine's shots) is not a
// verdict, so the next cycle reads again instead of trusting it.
func TestBackfillShots_UncomparableProbeIsNotCached(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 1, 2)

	withTimestamp := false
	reads := map[int64]int{}
	fetch := func(_ context.Context, native int64) (map[string]any, int, error) {
		reads[native]++
		shot := map[string]any{"id": native, "datapoints": []any{}}
		if withTimestamp {
			shot["timestamp"] = int64(1775000000 + native*600)
		}
		return shot, http.StatusOK, nil
	}
	prepare := func(map[string]any, int64) (bool, error) { return true, nil }
	logs := backfillLogs{prefix: "system: sync"}

	if _, err := p.backfillShots(context.Background(), machineID, 2, fetch, prepare, logs); err != nil {
		t.Fatalf("first backfillShots: %v", err)
	}
	withTimestamp = true
	if _, err := p.backfillShots(context.Background(), machineID, 2, fetch, prepare, logs); err != nil {
		t.Fatalf("second backfillShots: %v", err)
	}
	if reads[2] != 2 {
		t.Fatalf("shot 2 read %d times over two cycles, want 2 (no cached verdict)", reads[2])
	}
	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
}

// TestBackfillShots_ImportProbesOncePerNewLatest is review nit 7: an import
// costs one probe read per new latest, not one more on the next cycle.
// Cycle 1 (latest 7) reads probe 5, then 6 and 7; cycle 2 (still 7) reads
// nothing; cycle 3 (latest 8) reads probe 7, then 8.
func TestBackfillShots_ImportProbesOncePerNewLatest(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 1, 5)

	reads := 0
	fetch := func(_ context.Context, native int64) (map[string]any, int, error) {
		reads++
		return map[string]any{"id": native, "timestamp": int64(1775000000 + native*600), "datapoints": []any{}}, http.StatusOK, nil
	}
	prepare := func(map[string]any, int64) (bool, error) { return true, nil }
	logs := backfillLogs{prefix: "system: sync"}

	for _, latest := range []int64{7, 7, 8} {
		if _, err := p.backfillShots(context.Background(), machineID, latest, fetch, prepare, logs); err != nil {
			t.Fatalf("backfillShots(latest %d): %v", latest, err)
		}
	}
	if reads != 5 {
		t.Fatalf("read %d shots over three cycles, want 5", reads)
	}
	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
	assertShotCount(t, repo, 8)
}

// newSyncStallTest wires the default machine with GLP holding its shots
// 1..5 (epoch 0), a fake machine reporting latest with shotsByID, and the
// system mux whose GET /api/status serves the machine's status (#2351).
func newSyncStallTest(t *testing.T, latest string, shotsByID map[string]string) (*Poller, *shots.Repository, *http.ServeMux, int64) {
	t.Helper()
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 1, 5)
	srv := newSyncFakeMachine(t, latest, shotsByID)
	withSyncTestServer(t, srv.URL)
	mux := newSystemMux(NewHandlers(p, NewDemoService(sqlDB, repo, nil), testAPIToken))
	return p, repo, mux, machineID
}

// stalledMachineShots is the #2351 machine: it serves none of the shots
// 1..5 GLP holds any more (SD card replaced, or the old shots deleted on the
// machine), only its new shots 6 and 7, so no stored shot can be compared
// and every counter-reset check ends without a verdict.
func stalledMachineShots() map[string]string {
	return map[string]string{
		"6": shotJSON("6", "1790000000"),
		"7": shotJSON("7", "1790000600"),
	}
}

// syncDefaultTimes runs the default machine's sync n times.
func syncDefaultTimes(t *testing.T, p *Poller, n int) {
	t.Helper()
	for range n {
		if err := p.syncDefaultMachineShots(context.Background()); err != nil {
			t.Fatalf("syncDefaultMachineShots: %v", err)
		}
	}
}

// statusMachineEntry returns machine id's entry of GET /api/status machines[].
func statusMachineEntry(t *testing.T, mux *http.ServeMux, id int64) map[string]any {
	t.Helper()
	body := decodeMap(t, doGet(mux, "/api/status").Body.Bytes())
	list, _ := body["machines"].([]any)
	for _, raw := range list {
		if m, _ := raw.(map[string]any); m != nil && m["id"] == float64(id) {
			return m
		}
	}
	t.Fatalf("machine %d missing from /api/status machines[]: %v", id, body["machines"])
	return nil
}

// TestSyncStall_ThreeUndecidedCyclesMarkTheMachine pins #2351: a sync that
// cannot tell for three cycles in a row whether the counter was reset marks
// the machine as stalled in its status, still without importing anything.
func TestSyncStall_ThreeUndecidedCyclesMarkTheMachine(t *testing.T) {
	p, repo, mux, machineID := newSyncStallTest(t, `[{"lastShotId":7}]`, stalledMachineShots())

	syncDefaultTimes(t, p, 2)
	if p.MachineStatus(machineID).SyncStalled {
		t.Fatal("SyncStalled after 2 undecided cycles, want false")
	}
	if _, present := statusMachineEntry(t, mux, machineID)["syncStalled"]; present {
		t.Fatal("/api/status machines[].syncStalled present after 2 undecided cycles, want the key absent")
	}
	syncDefaultTimes(t, p, 1)
	if !p.MachineStatus(machineID).SyncStalled {
		t.Fatal("SyncStalled after 3 undecided cycles = false, want true")
	}
	if got := statusMachineEntry(t, mux, machineID)["syncStalled"]; got != true {
		t.Fatalf("/api/status machines[].syncStalled = %v, want true", got)
	}
	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
	assertShotCount(t, repo, 5)
}

// TestSyncStall_NormalSyncShowsNoNotice pins the other half of #2351: a
// machine whose stored shots match keeps syncing and is never marked.
func TestSyncStall_NormalSyncShowsNoNotice(t *testing.T) {
	shotsByID := map[string]string{}
	for i := 1; i <= 7; i++ {
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), strconv.Itoa(1775000000+i*600))
	}
	p, repo, mux, machineID := newSyncStallTest(t, `[{"lastShotId":7}]`, shotsByID)

	syncDefaultTimes(t, p, 4)

	if p.MachineStatus(machineID).SyncStalled {
		t.Fatal("SyncStalled = true for a machine that syncs normally")
	}
	if got, present := statusMachineEntry(t, mux, machineID)["syncStalled"]; present {
		t.Fatalf("/api/status machines[].syncStalled = %v, want the key absent", got)
	}
	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
	assertShotCount(t, repo, 7)
}

// TestSyncStall_VerdictEndsTheCount pins that only cycles in a row count: a
// verdict in between starts the count again.
func TestSyncStall_VerdictEndsTheCount(t *testing.T) {
	p, _, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	p.noteResetVerdict(machineID, false)
	p.noteResetVerdict(machineID, false)
	p.noteResetVerdict(machineID, true)
	p.noteResetVerdict(machineID, false)
	p.noteResetVerdict(machineID, false)
	if p.MachineStatus(machineID).SyncStalled {
		t.Fatal("SyncStalled after a verdict and 2 undecided cycles, want false")
	}
	p.noteResetVerdict(machineID, false)
	if !p.MachineStatus(machineID).SyncStalled {
		t.Fatal("SyncStalled after 3 undecided cycles in a row = false, want true")
	}
	p.noteResetVerdict(machineID, true)
	if p.MachineStatus(machineID).SyncStalled {
		t.Fatal("SyncStalled after the stall was answered, want false")
	}
}

// postNewShotEpoch sends the stalled-sync button's request for machine id.
func postNewShotEpoch(mux *http.ServeMux, id string) *httptest.ResponseRecorder {
	return doPost(mux, "/api/machines/"+id+"/new-shot-epoch", "")
}

// TestNewShotEpoch_ImportsNewShotsUnderFreshNumbers pins #2351 end to end:
// after the stall the button starts a new epoch through the automatic
// reset's code, and the next sync imports the machine's new shots under
// fresh GLP numbers without touching the shots GLP already holds.
func TestNewShotEpoch_ImportsNewShotsUnderFreshNumbers(t *testing.T) {
	p, repo, mux, machineID := newSyncStallTest(t, `[{"lastShotId":7}]`, stalledMachineShots())
	syncDefaultTimes(t, p, syncStallCycles)
	if !p.tryStartManualSync() {
		t.Fatal("tryStartManualSync() = false, want the cooldown to start here")
	}

	rec := postNewShotEpoch(mux, strconv.FormatInt(machineID, 10))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST new-shot-epoch = %d %s, want 200", rec.Code, rec.Body.String())
	}
	if got := decodeMap(t, rec.Body.Bytes())["epoch"]; got != float64(1) {
		t.Fatalf("response epoch = %v, want 1", got)
	}
	assertEpoch(t, repo, machineID, shots.ShotEpoch{Epoch: 1, Offset: 5})
	if p.MachineStatus(machineID).SyncStalled {
		t.Fatal("SyncStalled still true after the new epoch started")
	}

	// #2585: the request starts the sync itself, also right after a manual one.
	waitForShotCount(t, repo, 7)

	for native := int64(6); native <= 7; native++ {
		s, err := repo.FindByID(shots.ToGlobalShotID(machineID, 5+native))
		if err != nil || s == nil {
			t.Fatalf("FindByID(GLP number %d) = %v, %v; want the machine's shot %d", 5+native, s, err, native)
		}
		if s["machineShotId"] != native || s["shotEpoch"] != int64(1) {
			t.Fatalf("GLP number %d: machineShotId %#v shotEpoch %#v, want %d and 1", 5+native, s["machineShotId"], s["shotEpoch"], native)
		}
	}
	for native := int64(1); native <= 5; native++ {
		s, err := repo.FindByID(shots.ToGlobalShotID(machineID, native))
		if err != nil || s == nil {
			t.Fatalf("stored shot %d gone after the new epoch: %v", native, err)
		}
		if s["timestamp"] != int64(1775000000+native*600) {
			t.Fatalf("stored shot %d timestamp = %#v, want it unchanged", native, s["timestamp"])
		}
	}
	assertShotCount(t, repo, 7)
}

// TestNewShotEpoch_DoubleClickStartsOneEpoch pins the #2351 idempotency:
// requests that arrive together, and one after them, start one epoch.
//
// The burst repeats on fresh machines, because a single burst often misses
// the interleaving that used to start a second epoch: a click that checked
// the stall before the winner cleared it and read the epoch after the winner
// committed it.
func TestNewShotEpoch_DoubleClickStartsOneEpoch(t *testing.T) {
	for round := range 5 {
		p, repo, mux, machineID := newSyncStallTest(t, `[{"lastShotId":7}]`, stalledMachineShots())
		syncDefaultTimes(t, p, syncStallCycles)
		id := strconv.FormatInt(machineID, 10)

		codes := make(chan int, 4)
		var wg sync.WaitGroup
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				codes <- postNewShotEpoch(mux, id).Code
			}()
		}
		wg.Wait()
		close(codes)
		ok := 0
		for code := range codes {
			if code == http.StatusOK {
				ok++
			} else if code != http.StatusConflict {
				t.Fatalf("round %d: concurrent POST = %d, want 200 or 409", round, code)
			}
		}
		if ok != 1 {
			t.Fatalf("round %d: %d concurrent requests answered 200, want exactly 1", round, ok)
		}

		rec := postNewShotEpoch(mux, id)
		if rec.Code != http.StatusConflict || decodeMap(t, rec.Body.Bytes())["code"] != "not_stalled" {
			t.Fatalf("round %d: click after the burst = %d %s, want 409 not_stalled", round, rec.Code, rec.Body.String())
		}
		assertEpoch(t, repo, machineID, shots.ShotEpoch{Epoch: 1, Offset: 5})
		waitForShotCount(t, repo, 7) // the started sync must not outlive its database
	}
}

// TestNewShotEpoch_RefusedWhileSyncIsNotStalled pins that the endpoint
// cannot start an epoch for a machine whose sync works.
func TestNewShotEpoch_RefusedWhileSyncIsNotStalled(t *testing.T) {
	_, repo, mux, machineID := newSyncStallTest(t, `[{"lastShotId":7}]`, stalledMachineShots())

	rec := postNewShotEpoch(mux, strconv.FormatInt(machineID, 10))
	if rec.Code != http.StatusConflict {
		t.Fatalf("POST new-shot-epoch = %d, want 409", rec.Code)
	}
	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
}

// TestNewShotEpoch_ValidatesTheMachineID pins the 400/404 answers.
func TestNewShotEpoch_ValidatesTheMachineID(t *testing.T) {
	_, _, mux, _ := newSyncStallTest(t, `[{"lastShotId":7}]`, stalledMachineShots())
	for id, want := range map[string]int{"abc": http.StatusBadRequest, "0": http.StatusBadRequest, "-3": http.StatusBadRequest, "999": http.StatusNotFound} {
		if got := postNewShotEpoch(mux, id).Code; got != want {
			t.Errorf("POST /api/machines/%s/new-shot-epoch = %d, want %d", id, got, want)
		}
	}
}

// TestSyncGaggiMateShots_UnsetClockKeepsImporting pins #2484 for a GaggiMate
// without a set clock (no NTP server in reach): the firmware stamps a shot
// with time(), the seconds since power-on, so the values are small, start
// again at every power cycle and are never 0. The stamp is written once when
// the shot starts, so number and timestamp still match GLP's copy and new
// shots keep arriving, marked "date unknown" (#2278).
func TestSyncGaggiMateShots_UnsetClockKeepsImporting(t *testing.T) {
	sqlDB := newTestDB(t)
	registry := machines.NewRegistry(sqlDB)
	if err := registry.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	name, typ, host := "GaggiMate", "gaggimate", "gaggimate.test"
	gm, err := registry.CreateMachine(machines.MachineInput{Name: &name, Type: &typ, Host: &host})
	if err != nil {
		t.Fatalf("CreateMachine: %v", err)
	}
	if _, err := registry.SetDefaultMachine(gm.ID); err != nil {
		t.Fatalf("SetDefaultMachine(%d): %v", gm.ID, err)
	}
	p := NewPoller(registry, fakeAdapterProvider{adapter: &fakeAdapter{}}, newHubForTest(), newDisabledHAClient())
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	// Three power cycles: shots 1-2, 3-4 and 5.
	secondsSincePowerOn := map[int64]int64{1: 916, 2: 1260, 3: 640, 4: 3205, 5: 16}
	fetch := func(_ context.Context, _ string, native int64) (map[string]any, int, error) {
		return map[string]any{"id": native, "timestamp": secondsSincePowerOn[native], "datapoints": []any{}}, http.StatusOK, nil
	}
	for latest := int64(2); latest <= 5; latest++ {
		withGaggiMateSyncSeams(t, latest, fetch)
		syncDefaultTimes(t, p, 1)
		assertShotCount(t, repo, int(latest))
	}

	assertEpoch(t, repo, gm.ID, shots.ShotEpoch{})
	if p.MachineStatus(gm.ID).SyncStalled {
		t.Fatal("SyncStalled = true for a machine without a set clock")
	}
	for native, ts := range secondsSincePowerOn {
		s, ferr := repo.FindByID(shots.ToGlobalShotID(gm.ID, native))
		if ferr != nil || s == nil {
			t.Fatalf("FindByID(native %d) = %v, %v; want the imported shot", native, s, ferr)
		}
		if shots.TimestampOf(s) != ts || !s.DateUnknown() {
			t.Fatalf("shot %d timestamp = %v, DateUnknown = %v; want the raw %d, marked date unknown", native, s["timestamp"], s.DateUnknown(), ts)
		}
	}
}

// TestSyncStall_UnsetClockAfterWipeAsksTheUser is the #2484 stall: GLP holds
// the dated shots 41..50, the machine was wiped, counts from 1 again and has
// no set clock. Its small timestamps used to pass for "older than GLP's
// shots", so the sync reported "up to date" for good, without a notice. They
// prove nothing: the sync counts as stalled, and the user's answer (#2351)
// brings the new shots in under fresh numbers.
func TestSyncStall_UnsetClockAfterWipeAsksTheUser(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 41, 50)
	srv := newSyncFakeMachine(t, `[{"lastShotId":2}]`, map[string]string{
		"1": shotJSON("1", "916"),
		"2": shotJSON("2", "1260"),
	})
	withSyncTestServer(t, srv.URL)

	syncDefaultTimes(t, p, syncStallCycles)
	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
	assertShotCount(t, repo, 10)
	if !p.MachineStatus(machineID).SyncStalled {
		t.Fatal("SyncStalled = false, want the user to be asked")
	}

	if _, started, err := p.startEpochForStalledSync(machineID); err != nil || !started {
		t.Fatalf("startEpochForStalledSync = %v, %v; want a new epoch", started, err)
	}
	syncDefaultTimes(t, p, syncStallCycles)
	assertEpoch(t, repo, machineID, shots.ShotEpoch{Epoch: 1, Offset: 50})
	assertShotCount(t, repo, 12)
	if p.MachineStatus(machineID).SyncStalled {
		t.Fatal("SyncStalled = true after the user's answer")
	}
}

// TestSyncDefaultMachineShots_UndatedStoredShotsAreNoResetProof: GLP's shots
// 41..50 carry no real date (#2484), so a dated machine shot is not "newer"
// than them: shots 1..3, deleted in GLP, must not come back as a new epoch.
func TestSyncDefaultMachineShots_UndatedStoredShotsAreNoResetProof(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	for i := int64(41); i <= 50; i++ {
		shot := shots.Shot{"id": shots.ToGlobalShotID(machineID, i), "timestamp": 600 + i, "datapoints": []any{}, "machineId": machineID}
		if err := repo.Upsert(shot); err != nil {
			t.Fatalf("Upsert(%d): %v", i, err)
		}
	}
	shotsByID := map[string]string{}
	for i := 1; i <= 3; i++ {
		shotsByID[strconv.Itoa(i)] = shotJSON(strconv.Itoa(i), strconv.Itoa(1775000000+i*600))
	}
	srv := newSyncFakeMachine(t, `[{"lastShotId":3}]`, shotsByID)
	withSyncTestServer(t, srv.URL)

	syncDefaultTimes(t, p, 1)

	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
	assertShotCount(t, repo, 10)
}

// TestSyncStall_OlderDatedShotSettlesAnUndatedOne: one shot without a date
// does not end the time check (#2484). The machine's shot 2 is older than
// GLP's newest shot, which is proof enough that nothing was reset, so the
// user is not asked.
func TestSyncStall_OlderDatedShotSettlesAnUndatedOne(t *testing.T) {
	p, sqlDB, machineID := newTestPollerWithMachineID(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)
	seedEpochZeroShots(t, repo, machineID, 41, 50)
	srv := newSyncFakeMachine(t, `[{"lastShotId":2}]`, map[string]string{
		"1": shotJSON("1", "916"),
		"2": shotJSON("2", strconv.Itoa(1775000000+2*600)),
	})
	withSyncTestServer(t, srv.URL)

	syncDefaultTimes(t, p, syncStallCycles)

	if p.MachineStatus(machineID).SyncStalled {
		t.Fatal("SyncStalled = true although shot 2 proves there was no reset")
	}
	assertEpoch(t, repo, machineID, shots.ShotEpoch{})
	assertShotCount(t, repo, 10)
}
