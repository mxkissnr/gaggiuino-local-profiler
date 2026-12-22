package mcp

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/db"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/maintenance"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// newWriteServer mirrors newReadServer but wires the write tools' allow flag,
// so the same DB backs the handler and the assertions.
func newWriteServer(t *testing.T, allowWrite bool) (*httptest.Server, *sql.DB, *library.Repository, *maintenance.Repository, *machines.Registry) {
	t.Helper()
	return newWriteServerHook(t, allowWrite, nil)
}

// newWriteServerHook is newWriteServer with a data-change hook wired into the
// MCP deps, so a test can assert what the write tools publish.
func newWriteServerHook(t *testing.T, allowWrite bool, onDataChanged func(kind, id string)) (*httptest.Server, *sql.DB, *library.Repository, *maintenance.Repository, *machines.Registry) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "glp.db")
	sqlDB, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	shotsRepo := shots.NewRepository(sqlDB)
	libRepo := library.NewRepository(sqlDB)
	maintRepo := maintenance.NewRepository(sqlDB, libRepo)
	registry := machines.NewRegistry(sqlDB)
	mux := http.NewServeMux()
	mux.Handle(Path, NewHandler(Deps{
		Shots:         shots.NewService(shotsRepo),
		ShotsRepo:     shotsRepo,
		Library:       libRepo,
		Maintenance:   maintRepo,
		Registry:      registry,
		Poller:        fakePoller{},
		Version:       "test",
		Settings:      settingsSource(true, allowWrite, false),
		OnDataChanged: onDataChanged,
	}))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts, sqlDB, libRepo, maintRepo, registry
}

func toolNames(t *testing.T, session *mcpsdk.ClientSession) []string {
	t.Helper()
	res, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	names := make([]string, 0, len(res.Tools))
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func listToolsByName(t *testing.T, session *mcpsdk.ClientSession) map[string]*mcpsdk.Tool {
	t.Helper()
	res, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	out := make(map[string]*mcpsdk.Tool, len(res.Tools))
	for _, tool := range res.Tools {
		out[tool.Name] = tool
	}
	return out
}

func errorText(t *testing.T, res *mcpsdk.CallToolResult) string {
	t.Helper()
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcpsdk.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func checkWriteAnnotations(t *testing.T, tool *mcpsdk.Tool, idempotent bool) {
	t.Helper()
	if tool == nil {
		t.Fatalf("write tool is missing from tools/list")
	}
	a := tool.Annotations
	if a == nil {
		t.Fatalf("tool %s has no annotations", tool.Name)
	}
	if a.ReadOnlyHint {
		t.Fatalf("tool %s should not be read-only", tool.Name)
	}
	if a.OpenWorldHint == nil || *a.OpenWorldHint {
		t.Fatalf("tool %s should be closed-world", tool.Name)
	}
	if a.DestructiveHint == nil || *a.DestructiveHint {
		t.Fatalf("tool %s should be non-destructive", tool.Name)
	}
	if a.IdempotentHint != idempotent {
		t.Fatalf("tool %s idempotentHint = %v, want %v", tool.Name, a.IdempotentHint, idempotent)
	}
	if tool.OutputSchema == nil {
		t.Fatalf("tool %s has no output schema", tool.Name)
	}
}

func TestWriteToolsHiddenWithoutOptIn(t *testing.T) {
	ts, _, _, _, _ := newWriteServer(t, false)
	session := connect(t, ts.URL+Path)
	names := toolNames(t, session)
	want := "compare_shots,get_analytics_summary,get_library,get_machine_status,get_maintenance_status,get_shot,list_beans,list_shots"
	if got := strings.Join(names, ","); got != want {
		t.Fatalf("tool list = %v, want exactly the 8 read tools %v", names, want)
	}
	for _, name := range []string{"annotate_shot", "set_known_grind", "mark_maintenance_done"} {
		if strings.Contains(","+strings.Join(names, ",")+",", ","+name+",") {
			t.Fatalf("write tool %s is listed without the write opt-in", name)
		}
	}
}

func TestWriteToolsListedWithOptIn(t *testing.T) {
	ts, _, _, _, _ := newWriteServer(t, true)
	session := connect(t, ts.URL+Path)
	names := toolNames(t, session)
	if len(names) != 11 {
		t.Fatalf("tool count = %d, want 11", len(names))
	}
	// The SDK lists tools sorted by name (featureSet.all), so the write tools
	// interleave with the read tools rather than trailing them.
	want := "annotate_shot,compare_shots,get_analytics_summary,get_library,get_machine_status,get_maintenance_status,get_shot,list_beans,list_shots,mark_maintenance_done,set_known_grind"
	if got := strings.Join(names, ","); got != want {
		t.Fatalf("tool order = %v, want %v", names, want)
	}
	byName := listToolsByName(t, session)
	checkWriteAnnotations(t, byName["annotate_shot"], true)
	checkWriteAnnotations(t, byName["set_known_grind"], true)
	checkWriteAnnotations(t, byName["mark_maintenance_done"], false)

	// The task enum is derived from the maintenance package's static keys.
	task := schemaProperty(t, byName["mark_maintenance_done"].InputSchema, "task")
	if got := strings.Join(stringList(task, "enum"), ","); got != "backflush,descaling,gaskets,grouphead,waterfilter" {
		t.Fatalf("mark_maintenance_done task enum = %v", got)
	}
}

func TestAnnotateShotMergesAndKeepsForeignKeys(t *testing.T) {
	ts, sqlDB, _, _, _ := newWriteServer(t, true)
	insertShot(t, sqlDB, 21, 1000, nil, map[string]any{
		"coffee":    "Alpha",
		"rating":    float64(4),
		"beanId":    float64(7),
		"recipeId":  float64(3),
		"orderedBy": map[string]any{"customer": "Sam", "item": "Flat White"},
	})
	session := connect(t, ts.URL+Path)

	res := call(t, session, "annotate_shot", map[string]any{"id": 21, "notes": "bright", "grind_setting": "12.5"})
	if res.IsError {
		t.Fatalf("annotate_shot failed: %s", errorText(t, res))
	}
	out := structured(t, res)
	if got := numberField(t, out, "id"); got != 21 {
		t.Fatalf("output id = %v, want 21", got)
	}
	if notes, _ := out["notes"].(string); notes != "bright" {
		t.Fatalf("output notes = %v, want bright", out["notes"])
	}
	// rating was not passed, so the stored 4 is reported unchanged.
	if got := numberField(t, out, "rating"); got != 4 {
		t.Fatalf("output rating = %v, want 4", got)
	}

	ann, err := shots.NewRepository(sqlDB).GetAnnotation(21)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if notes, _ := ann["notes"].(string); notes != "bright" {
		t.Fatalf("stored notes = %v, want bright", ann["notes"])
	}
	if setting, _ := ann["grindSetting"].(string); setting != "12.5" {
		t.Fatalf("stored grindSetting = %v, want 12.5", ann["grindSetting"])
	}
	if rating, _ := ann["rating"].(float64); rating != 4 {
		t.Fatalf("stored rating = %v, want 4", ann["rating"])
	}
	// Keys the tool does not manage must survive the merge untouched.
	orderedBy, _ := ann["orderedBy"].(map[string]any)
	if orderedBy == nil || orderedBy["customer"] != "Sam" {
		t.Fatalf("orderedBy not preserved: %v", ann["orderedBy"])
	}
	if beanID, _ := ann["beanId"].(float64); beanID != 7 {
		t.Fatalf("beanId not preserved: %v", ann["beanId"])
	}
	if recipeID, _ := ann["recipeId"].(float64); recipeID != 3 {
		t.Fatalf("recipeId not preserved: %v", ann["recipeId"])
	}
}

func TestAnnotateShotErrors(t *testing.T) {
	ts, sqlDB, _, _, _ := newWriteServer(t, true)
	insertShot(t, sqlDB, 22, 1000, nil, map[string]any{"coffee": "Alpha"})
	session := connect(t, ts.URL+Path)

	if res := call(t, session, "annotate_shot", map[string]any{"id": 22}); !res.IsError {
		t.Fatalf("expected isError for an empty update")
	}
	for _, rating := range []int{0, 6} {
		if res := call(t, session, "annotate_shot", map[string]any{"id": 22, "rating": rating}); !res.IsError {
			t.Fatalf("expected isError for out-of-range rating %d", rating)
		}
	}
	res := call(t, session, "annotate_shot", map[string]any{"id": 424242, "rating": 3})
	if !res.IsError {
		t.Fatalf("expected isError for an unknown shot id")
	}
	if msg := errorText(t, res); !strings.Contains(msg, "not found; use list_shots") {
		t.Fatalf("unknown-shot error = %q, want it to mention list_shots", msg)
	}
}

func TestAnnotateShotRunsStockHook(t *testing.T) {
	ts, sqlDB, _, _, _ := newWriteServer(t, true)
	insertShot(t, sqlDB, 23, 1000, nil, map[string]any{"rating": float64(2)})
	var (
		calls int
		prev  map[string]any
		next  map[string]any
	)
	shots.SetAnnotationStockHook(func(p, n map[string]any) error {
		calls++
		prev, next = p, n
		return nil
	})
	t.Cleanup(func() { shots.SetAnnotationStockHook(nil) })
	session := connect(t, ts.URL+Path)
	res := call(t, session, "annotate_shot", map[string]any{"id": 23, "rating": 5})
	if res.IsError {
		t.Fatalf("annotate_shot failed: %s", errorText(t, res))
	}
	if calls != 1 {
		t.Fatalf("stock hook calls = %d, want 1", calls)
	}
	if prev["rating"] != float64(2) {
		t.Errorf("hook prev rating = %v, want 2", prev["rating"])
	}
	if next["rating"] != float64(5) {
		t.Errorf("hook next rating = %v, want 5", next["rating"])
	}
}

func TestAnnotateShotTasteTag(t *testing.T) {
	ts, sqlDB, _, _, _ := newWriteServer(t, true)
	insertShot(t, sqlDB, 24, 1000, nil, map[string]any{"coffee": "Alpha"})
	session := connect(t, ts.URL+Path)

	res := call(t, session, "annotate_shot", map[string]any{"id": 24, "taste_tag": "sour"})
	if res.IsError {
		t.Fatalf("annotate_shot failed: %s", errorText(t, res))
	}
	if tag, _ := structured(t, res)["taste_tag"].(string); tag != "sour" {
		t.Fatalf("output taste_tag = %v, want sour", structured(t, res)["taste_tag"])
	}
	ann, err := shots.NewRepository(sqlDB).GetAnnotation(24)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if tag, _ := ann["tasteTag"].(string); tag != "sour" {
		t.Fatalf("stored tasteTag = %v, want sour", ann["tasteTag"])
	}
	if coffee, _ := ann["coffee"].(string); coffee != "Alpha" {
		t.Fatalf("stored coffee = %v, want Alpha", ann["coffee"])
	}

	// An empty string clears the key, as it does for notes.
	res = call(t, session, "annotate_shot", map[string]any{"id": 24, "taste_tag": ""})
	if res.IsError {
		t.Fatalf("clearing annotate_shot failed: %s", errorText(t, res))
	}
	if _, ok := structured(t, res)["taste_tag"]; ok {
		t.Fatalf("output still carries taste_tag after clearing: %v", structured(t, res))
	}
	ann, err = shots.NewRepository(sqlDB).GetAnnotation(24)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if _, ok := ann["tasteTag"]; ok {
		t.Fatalf("tasteTag not cleared: %v", ann["tasteTag"])
	}
	if coffee, _ := ann["coffee"].(string); coffee != "Alpha" {
		t.Fatalf("coffee lost while clearing the tag: %v", ann["coffee"])
	}
}

func TestAnnotateShotRejectsUnknownTasteTag(t *testing.T) {
	ts, sqlDB, _, _, _ := newWriteServer(t, true)
	insertShot(t, sqlDB, 25, 1000, nil, map[string]any{"coffee": "Alpha", "tasteTag": "sour"})
	session := connect(t, ts.URL+Path)

	res := call(t, session, "annotate_shot", map[string]any{"id": 25, "taste_tag": "astringent"})
	if !res.IsError {
		t.Fatalf("expected isError for an unknown taste tag")
	}
	ann, err := shots.NewRepository(sqlDB).GetAnnotation(25)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if tag, _ := ann["tasteTag"].(string); tag != "sour" {
		t.Fatalf("stored tasteTag = %v, want the unchanged sour", ann["tasteTag"])
	}
}

func TestAnnotateShotSchemaListsTasteTags(t *testing.T) {
	ts, _, _, _, _ := newWriteServer(t, true)
	session := connect(t, ts.URL+Path)
	tool := listToolsByName(t, session)["annotate_shot"]
	if tool == nil {
		t.Fatalf("annotate_shot is missing from tools/list")
	}
	tag := schemaProperty(t, tool.InputSchema, "taste_tag")
	got := strings.Join(stringList(tag, "enum"), ",")
	if want := "sour,bitter,balanced,thin,"; got != want {
		t.Fatalf("annotate_shot taste_tag enum = %q, want %q", got, want)
	}
}

func TestGetShotReturnsTasteTag(t *testing.T) {
	ts, sqlDB, _, _, _ := newWriteServer(t, true)
	insertShot(t, sqlDB, 26, 1000, nil, map[string]any{"coffee": "Alpha", "tasteTag": "bitter"})
	session := connect(t, ts.URL+Path)

	res := call(t, session, "get_shot", map[string]any{"id": 26})
	if res.IsError {
		t.Fatalf("get_shot failed: %s", errorText(t, res))
	}
	out := structured(t, res)
	ann := object(out, "annotation")
	if ann == nil {
		t.Fatalf("get_shot returned no annotation: %v", out)
	}
	if tag, _ := ann["tasteTag"].(string); tag != "bitter" {
		t.Fatalf("annotation.tasteTag = %v, want bitter", ann["tasteTag"])
	}
}

func TestSetKnownGrindUpsert(t *testing.T) {
	ts, _, libRepo, _, _ := newWriteServer(t, true)
	lib, err := libRepo.GetLibrary()
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	lib.Beans = []library.Entity{{"id": int64(1), "name": "Alpha", "enabled": true}}
	if err := libRepo.SaveLibrary(lib); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}
	session := connect(t, ts.URL+Path)

	res := call(t, session, "set_known_grind", map[string]any{"bean_id": 1, "grinder": "Niche", "grind_setting": "12"})
	if res.IsError {
		t.Fatalf("set_known_grind failed: %s", errorText(t, res))
	}
	settings := objects(structured(t, res), "known_grind_settings")
	if len(settings) != 1 {
		t.Fatalf("known_grind_settings = %d, want 1", len(settings))
	}
	first, _ := settings[0].(map[string]any)
	if grinder, _ := first["grinder"].(string); grinder != "Niche" {
		t.Fatalf("grinder = %v, want Niche", first["grinder"])
	}
	if setting, _ := first["grind_setting"].(string); setting != "12" {
		t.Fatalf("grind_setting = %v, want 12", first["grind_setting"])
	}

	// Same grinder, different casing: overwrite the entry, do not duplicate it.
	res = call(t, session, "set_known_grind", map[string]any{"bean_id": 1, "grinder": "niche", "grind_setting": "14"})
	if res.IsError {
		t.Fatalf("set_known_grind overwrite failed: %s", errorText(t, res))
	}
	settings = objects(structured(t, res), "known_grind_settings")
	if len(settings) != 1 {
		t.Fatalf("known_grind_settings after overwrite = %d, want 1", len(settings))
	}
	second, _ := settings[0].(map[string]any)
	if setting, _ := second["grind_setting"].(string); setting != "14" {
		t.Fatalf("grind_setting after overwrite = %v, want 14", second["grind_setting"])
	}

	if res := call(t, session, "set_known_grind", map[string]any{"bean_id": 999, "grinder": "Niche", "grind_setting": "12"}); !res.IsError {
		t.Fatalf("expected isError for an unknown bean")
	}
}

func TestMarkMaintenanceDoneLogsAndRejectsUnknownTask(t *testing.T) {
	ts, _, _, maintRepo, registry := newWriteServer(t, true)
	if err := registry.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	defaultMachine, err := registry.GetDefaultMachine()
	if err != nil || defaultMachine == nil {
		t.Fatalf("GetDefaultMachine: %v", err)
	}
	session := connect(t, ts.URL+Path)

	res := call(t, session, "mark_maintenance_done", map[string]any{"task": "descaling", "notes": "integration test"})
	if res.IsError {
		t.Fatalf("mark_maintenance_done failed: %s", errorText(t, res))
	}
	out := structured(t, res)
	if task, _ := out["task"].(string); task != "descaling" {
		t.Fatalf("task = %v, want descaling", out["task"])
	}
	if status, _ := out["status"].(string); status != "ok" {
		t.Fatalf("status = %v, want ok right after marking done", out["status"])
	}

	logs, err := maintRepo.GetMaintenanceLog(defaultMachine.ID)
	if err != nil {
		t.Fatalf("GetMaintenanceLog: %v", err)
	}
	found := false
	for _, entry := range logs {
		if entry.Task == "descaling" && entry.Notes == "integration test" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("no maintenance_log entry for descaling: %+v", logs)
	}

	if res := call(t, session, "mark_maintenance_done", map[string]any{"task": "bogus"}); !res.IsError {
		t.Fatalf("expected isError for an unknown task")
	}
}

// TestMarkMaintenanceDoneCallsTaskDoneHook is the MCP half of #2138: the tool
// goes through the same task-done hook as the REST route (both run
// maintenance.MarkTaskDone on the shared repository), once per successful
// call and never on a rejected one.
func TestMarkMaintenanceDoneCallsTaskDoneHook(t *testing.T) {
	ts, _, _, maintRepo, registry := newWriteServer(t, true)
	if err := registry.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	defaultMachine, err := registry.GetDefaultMachine()
	if err != nil || defaultMachine == nil {
		t.Fatalf("GetDefaultMachine: %v", err)
	}
	type hookCall struct {
		machineID int64
		task      string
	}
	var mu sync.Mutex
	var calls []hookCall
	maintRepo.SetOnTaskDone(func(machineID int64, task string) {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, hookCall{machineID: machineID, task: task})
	})
	session := connect(t, ts.URL+Path)

	if res := call(t, session, "mark_maintenance_done", map[string]any{"task": "backflush"}); res.IsError {
		t.Fatalf("mark_maintenance_done failed: %s", errorText(t, res))
	}
	if res := call(t, session, "mark_maintenance_done", map[string]any{"task": "bogus"}); !res.IsError {
		t.Fatalf("expected isError for an unknown task")
	}

	mu.Lock()
	got := append([]hookCall(nil), calls...)
	mu.Unlock()
	want := []hookCall{{machineID: defaultMachine.ID, task: "backflush"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("task-done hook calls = %+v, want %+v", got, want)
	}
}

// dataChangedRecorder collects the (kind, id) pairs the write tools publish
// through Deps.OnDataChanged, so a test can assert the exact sequence. The MCP
// handler runs on its own goroutine, so access is mutex-guarded for -race.
type dataChangedRecorder struct {
	mu     sync.Mutex
	events [][2]string
}

func (r *dataChangedRecorder) record(kind, id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, [2]string{kind, id})
}

func (r *dataChangedRecorder) snapshot() [][2]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([][2]string, len(r.events))
	copy(out, r.events)
	return out
}

// TestWriteToolsPublishDataChanged pins the #1539 slice-2 contract: each write
// tool publishes its change exactly once on success, and annotate_shot publishes
// both the shot and the library because a shot's dose drives bag stock.
func TestWriteToolsPublishDataChanged(t *testing.T) {
	rec := &dataChangedRecorder{}
	ts, sqlDB, libRepo, _, registry := newWriteServerHook(t, true, rec.record)
	if err := registry.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	insertShot(t, sqlDB, 41, 1000, nil, map[string]any{"coffee": "Alpha"})
	lib, err := libRepo.GetLibrary()
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	lib.Beans = []library.Entity{{"id": int64(1), "name": "Alpha", "enabled": true}}
	if err := libRepo.SaveLibrary(lib); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}
	session := connect(t, ts.URL+Path)

	if res := call(t, session, "annotate_shot", map[string]any{"id": 41, "rating": 4}); res.IsError {
		t.Fatalf("annotate_shot failed: %s", errorText(t, res))
	}
	if res := call(t, session, "set_known_grind", map[string]any{"bean_id": 1, "grinder": "Niche", "grind_setting": "12"}); res.IsError {
		t.Fatalf("set_known_grind failed: %s", errorText(t, res))
	}
	if res := call(t, session, "mark_maintenance_done", map[string]any{"task": "descaling"}); res.IsError {
		t.Fatalf("mark_maintenance_done failed: %s", errorText(t, res))
	}

	want := [][2]string{{"shot", "41"}, {"library", ""}, {"library", ""}, {"maintenance", ""}}
	if got := rec.snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("published %v, want %v", got, want)
	}
}

// TestWriteToolsDoNotPublishOnError proves a rejected write publishes nothing.
func TestWriteToolsDoNotPublishOnError(t *testing.T) {
	rec := &dataChangedRecorder{}
	ts, _, _, _, _ := newWriteServerHook(t, true, rec.record)
	session := connect(t, ts.URL+Path)

	if res := call(t, session, "annotate_shot", map[string]any{"id": 424242, "rating": 3}); !res.IsError {
		t.Fatalf("expected isError for an unknown shot id")
	}
	if res := call(t, session, "set_known_grind", map[string]any{"bean_id": 999, "grinder": "Niche", "grind_setting": "12"}); !res.IsError {
		t.Fatalf("expected isError for an unknown bean")
	}
	if res := call(t, session, "mark_maintenance_done", map[string]any{"task": "bogus"}); !res.IsError {
		t.Fatalf("expected isError for an unknown task")
	}

	if got := rec.snapshot(); len(got) != 0 {
		t.Fatalf("published %v on failed writes, want none", got)
	}
}

// TestAnnotateShotStoresBeanAge is the #2025 slice-2 outcome: a shot annotated
// through the MCP tool (what Home Assistant's assistant uses) stores the same
// beanAgeDays the browser would compute, so get_shot reports it too. The age
// source is installed exactly as cmd/server does.
//
// The expectation is the shared rule's own answer rather than a literal 10: the
// rule counts whole LOCAL calendar days, and this test cannot pin time.Local --
// writing that global while the httptest server below is live is a data race
// against net/http's own time.Now reads (-race caught exactly that).
func TestAnnotateShotStoresBeanAge(t *testing.T) {
	ts, sqlDB, libRepo, _, _ := newWriteServer(t, true)

	lib, err := libRepo.GetLibrary()
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	lib.Beans = []library.Entity{{"id": int64(1), "name": "Alpha", "roastDate": "2026-07-09", "enabled": true}}
	if err := libRepo.SaveLibrary(lib); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}
	shots.SetBeanAgeSource(func() (func(shots.Annotation, int64) (int, bool), error) {
		loaded, err := libRepo.GetLibrary()
		if err != nil {
			return nil, err
		}
		beans := loaded.Beans
		return func(ann shots.Annotation, shotSec int64) (int, bool) {
			return library.BeanAgeForAnnotation(beans, ann, shotSec)
		}, nil
	})
	t.Cleanup(func() { shots.SetBeanAgeSource(nil) })

	shotSec := time.Date(2026, 7, 19, 12, 0, 0, 0, time.UTC).Unix()
	want, ok := library.RoastAgeDays("2026-07-09", time.Unix(shotSec, 0))
	if !ok {
		t.Fatal("the shared rule resolved no age for the fixture bean")
	}
	insertShot(t, sqlDB, 31, shotSec, nil, map[string]any{
		"beanId": float64(1),
		"coffee": "Alpha",
	})
	session := connect(t, ts.URL+Path)

	if res := call(t, session, "annotate_shot", map[string]any{"id": 31, "rating": 4}); res.IsError {
		t.Fatalf("annotate_shot failed: %s", errorText(t, res))
	}

	ann, err := shots.NewRepository(sqlDB).GetAnnotation(31)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if ann["beanAgeDays"] != float64(want) {
		t.Fatalf("stored beanAgeDays = %v, want %d", ann["beanAgeDays"], want)
	}

	res := call(t, session, "get_shot", map[string]any{"id": 31})
	if res.IsError {
		t.Fatalf("get_shot failed: %s", errorText(t, res))
	}
	out := structured(t, res)
	if got := numberField(t, object(out, "annotation"), "beanAgeDays"); got != float64(want) {
		t.Fatalf("get_shot annotation.beanAgeDays = %v, want %d", got, want)
	}
}

// TestSetKnownGrindStoresTheGrinderID (#2379): set_known_grind links a library
// grinder by id, a rename keeps the remembered setting, and a grinder outside
// the library has no id.
func TestSetKnownGrindStoresTheGrinderID(t *testing.T) {
	ts, _, libRepo, _, _ := newWriteServer(t, true)
	lib, err := libRepo.GetLibrary()
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	lib.Grinders = []library.Entity{{"id": int64(5), "name": "Niche Zero"}}
	lib.Beans = []library.Entity{{"id": int64(1), "name": "Alpha", "enabled": true}}
	if err := libRepo.SaveLibrary(lib); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}
	session := connect(t, ts.URL+Path)

	res := call(t, session, "set_known_grind", map[string]any{"bean_id": 1, "grinder": "niche zero", "grind_setting": "12"})
	if res.IsError {
		t.Fatalf("set_known_grind failed: %s", errorText(t, res))
	}
	got := objects(structured(t, res), "known_grind_settings")
	if len(got) != 1 {
		t.Fatalf("known_grind_settings = %v, want one entry", got)
	}
	first, _ := got[0].(map[string]any)
	if first["grinder_id"] != float64(5) || first["grinder"] != "niche zero" || first["grind_setting"] != "12" {
		t.Fatalf("first = %v, want grinder_id 5 with the saved name and setting", first)
	}

	if _, _, err := library.UpdateGrinder(libRepo, 5, library.Entity{"name": "Niche Duo"}); err != nil {
		t.Fatalf("rename: %v", err)
	}
	res = call(t, session, "set_known_grind", map[string]any{"bean_id": 1, "grinder": "Niche Duo", "grind_setting": "14"})
	if res.IsError {
		t.Fatalf("set_known_grind after the rename failed: %s", errorText(t, res))
	}
	settings := objects(structured(t, res), "known_grind_settings")
	if len(settings) != 1 {
		t.Fatalf("after the rename = %v, want one entry", settings)
	}
	first, _ = settings[0].(map[string]any)
	if first["grinder"] != "Niche Duo" || first["grinder_id"] != float64(5) || first["grind_setting"] != "14" {
		t.Fatalf("after the rename = %v, want the setting on grinder 5", settings)
	}

	res = call(t, session, "set_known_grind", map[string]any{"bean_id": 1, "grinder": "Hand grinder", "grind_setting": "3"})
	if res.IsError {
		t.Fatalf("set_known_grind free text failed: %s", errorText(t, res))
	}
	got = objects(structured(t, res), "known_grind_settings")
	if len(got) != 2 {
		t.Fatalf("known_grind_settings = %v, want the free-text entry on top of the linked one", got)
	}
	first, _ = got[0].(map[string]any)
	if first["grinder"] != "Hand grinder" {
		t.Fatalf("first = %v, want the free-text grinder", first)
	}
	if _, has := first["grinder_id"]; has {
		t.Fatalf("free-text grinder = %v, want no grinder_id", first)
	}
	if first["grind_setting"] != "3" {
		t.Fatalf("first = %v, want the free-text setting kept", first)
	}
	linked, _ := got[1].(map[string]any)
	if linked["grinder_id"] != float64(5) || linked["grinder"] != "Niche Duo" {
		t.Fatalf("linked = %v, want the library grinder entry still there", linked)
	}
}

// TestAnnotateShotAnalysis: the analysis is saved apart from the notes, comes
// back in full from get_shot, replaces the earlier one and clears with "".
func TestAnnotateShotAnalysis(t *testing.T) {
	ts, sqlDB, _, _, _ := newWriteServer(t, true)
	insertShot(t, sqlDB, 27, 1000, nil, map[string]any{"coffee": "Alpha", "notes": "mine", "rating": float64(4)})
	session := connect(t, ts.URL+Path)
	long := strings.Repeat("Ran fast. ", 399) + "Finer next"

	for _, text := range []string{"first try", long} {
		res := call(t, session, "annotate_shot", map[string]any{"id": 27, "analysis": text, "analysis_source": "Claude Opus 5.5"})
		if res.IsError {
			t.Fatalf("annotate_shot failed: %s", errorText(t, res))
		}
		out, _ := structured(t, res)["analysis"].(map[string]any)
		if out["text"] != text || out["source"] != "Claude Opus 5.5" || out["saved_at"] == "" {
			t.Fatalf("output analysis = %.200v", out)
		}
	}
	ann, _ := structured(t, call(t, session, "get_shot", map[string]any{"id": 27}))["annotation"].(map[string]any)
	read, _ := ann["analysis"].(map[string]any)
	if read["text"] != long || read["source"] != "Claude Opus 5.5" {
		t.Fatalf("get_shot analysis = %.200v, want the full text", read)
	}
	if ann["notes"] != "mine" || ann["rating"] != float64(4) || ann["coffee"] != "Alpha" {
		t.Fatalf("saving an analysis changed other fields: %.200v", ann)
	}

	res := call(t, session, "annotate_shot", map[string]any{"id": 27, "analysis": ""})
	if res.IsError {
		t.Fatalf("clearing failed: %s", errorText(t, res))
	}
	stored, err := shots.NewRepository(sqlDB).GetAnnotation(27)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if _, ok := stored["analysis"]; ok || stored["notes"] != "mine" {
		t.Fatalf("after clearing: %v", stored)
	}
}

// TestAnnotateShotAnalysisRejected: a call without a source, without a text
// or with a blank one changes nothing, the saved analysis included.
func TestAnnotateShotAnalysisRejected(t *testing.T) {
	ts, sqlDB, _, _, _ := newWriteServer(t, true)
	insertShot(t, sqlDB, 28, 1000, nil, map[string]any{"analysis": map[string]any{"text": "kept", "source": "A"}})
	session := connect(t, ts.URL+Path)
	for _, args := range []map[string]any{
		{"id": 28, "rating": 5, "analysis": "text"},
		{"id": 28, "rating": 5, "analysis": "text", "analysis_source": " "},
		{"id": 28, "rating": 5, "analysis_source": "Claude"},
		{"id": 28, "rating": 5, "analysis": " \n ", "analysis_source": "Claude"},
		{"id": 28, "rating": 5, "analysis": strings.Repeat("x", 4001), "analysis_source": "Claude"},
	} {
		if res := call(t, session, "annotate_shot", args); !res.IsError || !strings.Contains(errorText(t, res), "analysis") {
			t.Fatalf("%.80v: want an error naming analysis", args)
		}
	}
	ann, _ := shots.NewRepository(sqlDB).GetAnnotation(28)
	if a, _ := shots.AnalysisOf(ann); len(ann) != 1 || a.Text != "kept" {
		t.Fatalf("a refused call changed the shot: %v", ann)
	}
}

// seedStockBeans stores two library beans that track stock (250 g each, no
// bags), so list_beans reports their remaining grams (#1991).
func seedStockBeans(t *testing.T, libRepo *library.Repository) {
	t.Helper()
	lib, err := libRepo.GetLibrary()
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	lib.Beans = []library.Entity{
		{"id": int64(1), "name": "Alpha", "stock_g": float64(250), "enabled": true},
		{"id": int64(2), "name": "Beta", "stock_g": float64(250), "enabled": true},
	}
	if err := libRepo.SaveLibrary(lib); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}
}

// remainingByBean reads every bean's remaining_g through list_beans.
func remainingByBean(t *testing.T, session *mcpsdk.ClientSession) map[string]float64 {
	t.Helper()
	res := call(t, session, "list_beans", map[string]any{"active_only": false})
	if res.IsError {
		t.Fatalf("list_beans failed: %s", errorText(t, res))
	}
	out := map[string]float64{}
	beans, _ := structured(t, res)["beans"].([]any)
	for _, raw := range beans {
		bean, _ := raw.(map[string]any)
		name, _ := bean["name"].(string)
		out[name] = numberField(t, bean, "remaining_g")
	}
	return out
}

// TestAnnotateShotSetsBeanAndDose (#1991): bean_id stores the library bean's
// id and name, dose_g the dose, and the bean's stock follows.
func TestAnnotateShotSetsBeanAndDose(t *testing.T) {
	ts, sqlDB, libRepo, _, _ := newWriteServer(t, true)
	seedStockBeans(t, libRepo)
	insertShot(t, sqlDB, 41, 1000, nil, map[string]any{"rating": float64(3)})
	session := connect(t, ts.URL+Path)

	res := call(t, session, "annotate_shot", map[string]any{"id": 41, "bean_id": 1, "dose_g": 18})
	if res.IsError {
		t.Fatalf("annotate_shot failed: %s", errorText(t, res))
	}
	out := structured(t, res)
	if got := numberField(t, out, "bean_id"); got != 1 {
		t.Fatalf("output bean_id = %v, want 1", got)
	}
	if bean, _ := out["bean"].(string); bean != "Alpha" {
		t.Fatalf("output bean = %v, want Alpha", out["bean"])
	}
	if got := numberField(t, out, "dose_g"); got != 18 {
		t.Fatalf("output dose_g = %v, want 18", got)
	}
	if got := numberField(t, out, "rating"); got != 3 {
		t.Fatalf("output rating = %v, want the stored 3", got)
	}

	ann, err := shots.NewRepository(sqlDB).GetAnnotation(41)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if ann["beanId"] != float64(1) || ann["coffee"] != "Alpha" || ann["dose"] != float64(18) {
		t.Fatalf("stored annotation = %v, want beanId 1, coffee Alpha, dose 18", ann)
	}
	if got := remainingByBean(t, session); got["Alpha"] != 232 || got["Beta"] != 250 {
		t.Fatalf("remaining = %v, want Alpha 232 and Beta 250", got)
	}
}

// TestAnnotateShotSameBeanTwiceDeductsOnce (#1991): annotate_shot is
// idempotent, so the same call twice leaves the stock where one call put it.
func TestAnnotateShotSameBeanTwiceDeductsOnce(t *testing.T) {
	ts, sqlDB, libRepo, _, _ := newWriteServer(t, true)
	seedStockBeans(t, libRepo)
	insertShot(t, sqlDB, 42, 1000, nil, nil)
	session := connect(t, ts.URL+Path)

	for i := 0; i < 2; i++ {
		if res := call(t, session, "annotate_shot", map[string]any{"id": 42, "bean_id": 1, "dose_g": 18}); res.IsError {
			t.Fatalf("annotate_shot call %d failed: %s", i+1, errorText(t, res))
		}
	}
	if got := remainingByBean(t, session); got["Alpha"] != 232 || got["Beta"] != 250 {
		t.Fatalf("remaining after two identical calls = %v, want Alpha 232 and Beta 250", got)
	}
}

// TestAnnotateShotBeanChangeMovesTheDose (#1991): a new bean_id moves the
// stored dose from the old bean's stock to the new one and drops what only
// described the old bean (frozen portion, bean age, roast date).
func TestAnnotateShotBeanChangeMovesTheDose(t *testing.T) {
	ts, sqlDB, libRepo, _, _ := newWriteServer(t, true)
	seedStockBeans(t, libRepo)
	insertShot(t, sqlDB, 43, 1000, nil, map[string]any{
		"beanId":          float64(1),
		"coffee":          "Alpha",
		"dose":            float64(18),
		"frozenPortionId": float64(77),
		"beanAgeDays":     float64(10),
		"roastDate":       "2026-07-01",
	})
	session := connect(t, ts.URL+Path)

	// The same bean again keeps what belongs to it.
	if res := call(t, session, "annotate_shot", map[string]any{"id": 43, "bean_id": 1}); res.IsError {
		t.Fatalf("annotate_shot same bean failed: %s", errorText(t, res))
	}
	repo := shots.NewRepository(sqlDB)
	ann, err := repo.GetAnnotation(43)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if ann["frozenPortionId"] != float64(77) || ann["roastDate"] != "2026-07-01" {
		t.Fatalf("same bean = %v, want frozenPortionId and roastDate kept", ann)
	}

	if res := call(t, session, "annotate_shot", map[string]any{"id": 43, "bean_id": 2}); res.IsError {
		t.Fatalf("annotate_shot bean change failed: %s", errorText(t, res))
	}
	ann, err = repo.GetAnnotation(43)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if ann["beanId"] != float64(2) || ann["coffee"] != "Beta" || ann["dose"] != float64(18) {
		t.Fatalf("stored annotation = %v, want beanId 2, coffee Beta, dose 18 kept", ann)
	}
	for _, key := range []string{"frozenPortionId", "beanAgeDays", "roastDate"} {
		if _, has := ann[key]; has {
			t.Fatalf("stored annotation = %v, want %s of the old bean cleared", ann, key)
		}
	}
	if got := remainingByBean(t, session); got["Alpha"] != 250 || got["Beta"] != 232 {
		t.Fatalf("remaining = %v, want Alpha 250 and Beta 232", got)
	}
}

// TestAnnotateShotRejectsUnknownBeanAndBadDose (#1991): an unknown bean id
// or an out-of-range dose is an error and nothing is stored.
func TestAnnotateShotRejectsUnknownBeanAndBadDose(t *testing.T) {
	ts, sqlDB, libRepo, _, _ := newWriteServer(t, true)
	seedStockBeans(t, libRepo)
	insertShot(t, sqlDB, 44, 1000, nil, map[string]any{"coffee": "Alpha", "dose": float64(18)})
	session := connect(t, ts.URL+Path)

	res := call(t, session, "annotate_shot", map[string]any{"id": 44, "bean_id": 999})
	if !res.IsError {
		t.Fatalf("expected isError for an unknown bean id")
	}
	if msg := errorText(t, res); !strings.Contains(msg, "bean 999 not found; use list_beans") {
		t.Fatalf("unknown-bean error = %q, want it to mention list_beans", msg)
	}
	for _, args := range []map[string]any{
		{"id": 44, "bean_id": 0},
		{"id": 44, "dose_g": 0},
		{"id": 44, "dose_g": -5},
		{"id": 44, "dose_g": 100.5},
	} {
		if res := call(t, session, "annotate_shot", args); !res.IsError {
			t.Fatalf("expected isError for %v", args)
		}
	}
	ann, err := shots.NewRepository(sqlDB).GetAnnotation(44)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if _, has := ann["beanId"]; has || ann["coffee"] != "Alpha" || ann["dose"] != float64(18) {
		t.Fatalf("stored annotation = %v, want it unchanged", ann)
	}
}

// TestAnnotateShotRejectsBeanAndDoseForMixedShot (#1991): a mixed shot keeps
// its beans and dose; other fields still change.
func TestAnnotateShotRejectsBeanAndDoseForMixedShot(t *testing.T) {
	ts, sqlDB, libRepo, _, _ := newWriteServer(t, true)
	seedStockBeans(t, libRepo)
	mix := []any{
		map[string]any{"coffee": "Alpha", "beanId": float64(1), "grams": float64(10)},
		map[string]any{"coffee": "Beta", "beanId": float64(2), "grams": float64(8)},
	}
	insertShot(t, sqlDB, 45, 1000, nil, map[string]any{"coffee": "Alpha", "beanId": float64(1), "dose": float64(18), "beanMix": mix})
	session := connect(t, ts.URL+Path)

	for _, args := range []map[string]any{
		{"id": 45, "bean_id": 2},
		{"id": 45, "dose_g": 20},
	} {
		res := call(t, session, "annotate_shot", args)
		if !res.IsError {
			t.Fatalf("expected isError for %v on a mixed shot", args)
		}
		if msg := errorText(t, res); !strings.Contains(msg, "mixed shot") {
			t.Fatalf("mixed-shot error = %q, want it to say mixed shot", msg)
		}
	}
	if res := call(t, session, "annotate_shot", map[string]any{"id": 45, "rating": 5}); res.IsError {
		t.Fatalf("annotate_shot rating on a mixed shot failed: %s", errorText(t, res))
	}
	ann, err := shots.NewRepository(sqlDB).GetAnnotation(45)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if !shots.ReadAnnotation(ann).IsMix() || ann["dose"] != float64(18) || ann["rating"] != float64(5) {
		t.Fatalf("stored annotation = %v, want the mix and dose kept and rating 5", ann)
	}
}

// TestAnnotateShotSchemaBoundsBeanAndDose (#1991): the input schema carries
// the bean id and dose bounds.
func TestAnnotateShotSchemaBoundsBeanAndDose(t *testing.T) {
	ts, _, _, _, _ := newWriteServer(t, true)
	session := connect(t, ts.URL+Path)
	tool := listToolsByName(t, session)["annotate_shot"]
	if tool == nil {
		t.Fatalf("annotate_shot is missing from tools/list")
	}
	if got := numberField(t, schemaProperty(t, tool.InputSchema, "bean_id"), "minimum"); got != 1 {
		t.Fatalf("bean_id minimum = %v, want 1", got)
	}
	dose := schemaProperty(t, tool.InputSchema, "dose_g")
	if got := numberField(t, dose, "exclusiveMinimum"); got != 0 {
		t.Fatalf("dose_g exclusiveMinimum = %v, want 0", got)
	}
	if got := numberField(t, dose, "maximum"); got != 100 {
		t.Fatalf("dose_g maximum = %v, want 100", got)
	}
}

// TestAnnotateShotBeanOrDoseRunsLowStockHook (#1991): a bean or dose change
// hands the shot to the annotation-saved hook (the low-stock push), like the
// app's annotate.
func TestAnnotateShotBeanOrDoseRunsLowStockHook(t *testing.T) {
	ts, sqlDB, libRepo, _, _ := newWriteServer(t, true)
	seedStockBeans(t, libRepo)
	insertShot(t, sqlDB, 46, 1000, nil, nil)
	got := make(chan int64, 4)
	shots.SetAnnotationSavedHook(func(shotID int64) { got <- shotID })
	t.Cleanup(func() { shots.SetAnnotationSavedHook(nil) })
	session := connect(t, ts.URL+Path)

	if res := call(t, session, "annotate_shot", map[string]any{"id": 46, "bean_id": 1, "dose_g": 18}); res.IsError {
		t.Fatalf("annotate_shot failed: %s", errorText(t, res))
	}
	select {
	case id := <-got:
		if id != 46 {
			t.Fatalf("hook shot id = %d, want 46", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("annotation-saved hook did not run after a bean and dose change")
	}
}

// TestAnnotateShotBeanKeepsTheAnalysis (#1991, #2497): bean, dose and analysis
// share one call, a bean change leaves the saved analysis alone, and a refused
// bean stores no analysis either.
func TestAnnotateShotBeanKeepsTheAnalysis(t *testing.T) {
	ts, sqlDB, libRepo, _, _ := newWriteServer(t, true)
	seedStockBeans(t, libRepo)
	insertShot(t, sqlDB, 47, 1000, nil, nil)
	session := connect(t, ts.URL+Path)

	if res := call(t, session, "annotate_shot", map[string]any{"id": 47, "bean_id": 1, "dose_g": 18, "analysis": "ran fast", "analysis_source": "A"}); res.IsError {
		t.Fatalf("annotate_shot with bean and analysis failed: %s", errorText(t, res))
	}
	res := call(t, session, "annotate_shot", map[string]any{"id": 47, "bean_id": 2})
	if res.IsError {
		t.Fatalf("annotate_shot bean change failed: %s", errorText(t, res))
	}
	if out, _ := structured(t, res)["analysis"].(map[string]any); out["text"] != "ran fast" {
		t.Fatalf("output analysis = %v, want it kept", out)
	}
	if res := call(t, session, "annotate_shot", map[string]any{"id": 47, "bean_id": 999, "analysis": "other", "analysis_source": "A"}); !res.IsError {
		t.Fatal("expected isError for an unknown bean id next to an analysis")
	}
	ann, err := shots.NewRepository(sqlDB).GetAnnotation(47)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if a, _ := shots.AnalysisOf(ann); a.Text != "ran fast" || ann["beanId"] != float64(2) || ann["dose"] != float64(18) {
		t.Fatalf("stored annotation = %v, want the first analysis, beanId 2 and dose 18", ann)
	}
}
