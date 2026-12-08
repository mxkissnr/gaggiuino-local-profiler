package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // Europe/Berlin must load on hosts without a tz database

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/analytics"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/db"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/maintenance"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/system"
)

type fakePoller struct {
	reachable   *bool
	lastErr     *string
	lastSuccess *int64
	version     *string
	ready       bool
	remaining   int
}

func (f fakePoller) StatusInfo() system.StatusInfo {
	return system.StatusInfo{
		MachineReachable:     f.reachable,
		LastMachineError:     f.lastErr,
		LastMachineSuccess:   f.lastSuccess,
		CachedMachineVersion: f.version,
	}
}

func (f fakePoller) PreheatInfo() (bool, int) { return f.ready, f.remaining }

func newReadServer(t *testing.T, poller MachineStatus) (*httptest.Server, *library.Repository, *maintenance.Repository, *machines.Registry) {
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
		Shots:       shots.NewService(shotsRepo),
		ShotsRepo:   shotsRepo,
		Library:     libRepo,
		Maintenance: maintRepo,
		Registry:    registry,
		Poller:      poller,
		Version:     "test",
		Settings:    settingsSource(true, false, false),
	}))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts, libRepo, maintRepo, registry
}

func strptr(s string) *string { return &s }
func boolptr(b bool) *bool    { return &b }

func TestReadToolsListed(t *testing.T) {
	ts, _, _, _ := newReadServer(t, fakePoller{})
	session := connect(t, ts.URL+Path)
	res, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	names := make([]string, 0, len(res.Tools))
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		if !tool.Annotations.ReadOnlyHint || !tool.Annotations.IdempotentHint {
			t.Fatalf("tool %s missing read-only/idempotent hints", tool.Name)
		}
		if tool.Annotations.OpenWorldHint == nil || *tool.Annotations.OpenWorldHint {
			t.Fatalf("tool %s should be closed-world", tool.Name)
		}
		if tool.OutputSchema == nil {
			t.Fatalf("tool %s has no output schema", tool.Name)
		}
	}
	want := "compare_shots,get_analytics_summary,get_library,get_machine_status,get_maintenance_status,get_shot,list_beans,list_shots"
	if got := strings.Join(names, ","); got != want {
		t.Fatalf("tool order = %v, want %v", names, want)
	}
}

func TestReadToolSchemas(t *testing.T) {
	ts, _, _, _ := newReadServer(t, fakePoller{})
	session := connect(t, ts.URL+Path)
	res, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	for _, tool := range res.Tools {
		switch tool.Name {
		case "list_beans":
			limit := schemaProperty(t, tool.InputSchema, "limit")
			if got := numberField(t, limit, "maximum"); got != 100 {
				t.Fatalf("list_beans limit maximum = %v, want 100", got)
			}
			if got := numberField(t, limit, "default"); got != 20 {
				t.Fatalf("list_beans limit default = %v, want 20", got)
			}
			active := schemaProperty(t, tool.InputSchema, "active_only")
			if active["default"] != true {
				t.Fatalf("list_beans active_only default = %v, want true", active["default"])
			}
		case "get_library":
			section := schemaProperty(t, tool.InputSchema, "section")
			if got := strings.Join(stringList(section, "enum"), ","); got != "grinders,baskets,puck_screens,milks,recipes" {
				t.Fatalf("get_library section enum = %v", got)
			}
		}
	}
}

func TestListBeansFilterAndPaging(t *testing.T) {
	ts, libRepo, _, _ := newReadServer(t, fakePoller{})
	lib, err := libRepo.GetLibrary()
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	lib.Beans = []library.Entity{
		{"id": int64(1), "name": "Alpha", "roaster": "Acme", "origin": "ET", "enabled": true, "stock_g": float64(100), "bags": []any{map[string]any{"stock_g": float64(100)}}},
		{"id": int64(2), "name": "Beta", "roaster": "Brew", "origin": "BR", "enabled": false},
		{"id": int64(3), "name": "Gamma", "roaster": "Acme", "origin": "CO", "enabled": true},
	}
	if err := libRepo.SaveLibrary(lib); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}
	session := connect(t, ts.URL+Path)

	// active_only defaults to true.
	out := structured(t, call(t, session, "list_beans", map[string]any{}))
	if got := len(objects(out, "beans")); got != 2 {
		t.Fatalf("default list_beans = %d beans, want 2 (active only)", got)
	}

	// Query matches roaster as well as name.
	filtered := structured(t, call(t, session, "list_beans", map[string]any{"query": "acme"}))
	if got := len(objects(filtered, "beans")); got != 2 {
		t.Fatalf("query=acme = %d beans, want 2", got)
	}

	// Disabled beans included when asked.
	all := structured(t, call(t, session, "list_beans", map[string]any{"active_only": false}))
	if got := len(objects(all, "beans")); got != 3 {
		t.Fatalf("active_only=false = %d beans, want 3", got)
	}

	// Paging over the full set.
	first := structured(t, call(t, session, "list_beans", map[string]any{"limit": 1, "active_only": false}))
	if got := len(objects(first, "beans")); got != 1 {
		t.Fatalf("first page = %d beans, want 1", got)
	}
	cursor, _ := first["next_cursor"].(string)
	if cursor == "" {
		t.Fatalf("expected a next_cursor")
	}
	second := structured(t, call(t, session, "list_beans", map[string]any{"limit": 1, "active_only": false, "cursor": cursor}))
	beans := objects(second, "beans")
	if len(beans) != 1 {
		t.Fatalf("second page = %d beans, want 1", len(beans))
	}
	secondBean := beans[0].(map[string]any)
	if name, _ := secondBean["name"].(string); name != "Beta" {
		t.Fatalf("second page bean = %v, want Beta (name order)", name)
	}

	// Stock-tracked bean reports its remaining grams.
	alpha := findBean(objects(all, "beans"), "Alpha")
	if alpha == nil {
		t.Fatalf("Alpha not found in bean list")
	}
	if got := numberField(t, alpha, "remaining_g"); got != 100 {
		t.Fatalf("Alpha remaining_g = %v, want 100", got)
	}
}

// TestListBeansReportsOriginsAndFlavors covers #2066: list_beans used to
// report only the scalar origin and no flavour notes, so a caller could not
// tell a blend's countries apart or match a bean by its second origin.
func TestListBeansReportsOriginsAndFlavors(t *testing.T) {
	ts, libRepo, _, _ := newReadServer(t, fakePoller{})
	lib, err := libRepo.GetLibrary()
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	lib.Beans = []library.Entity{
		{"id": int64(1), "name": "House Blend", "roaster": "Acme", "enabled": true, "origin": "BR", "origins": []any{map[string]any{"code": "BR", "percent": float64(60)}, map[string]any{"code": "ET", "percent": float64(40)}, map[string]any{"code": ""}}, "flavors": []any{"Chocolate", "Cherry", ""}},
		{"id": int64(2), "name": "Old Single", "roaster": "Acme", "enabled": true, "origin": "CO"},
		{"id": int64(3), "name": "Plain", "roaster": "Acme", "enabled": true},
		{"id": int64(4), "name": "Night Owl", "roaster": "Acme", "enabled": true, "origin": "MX", "decaf": true},
	}
	if err := libRepo.SaveLibrary(lib); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}
	session := connect(t, ts.URL+Path)
	all := structured(t, call(t, session, "list_beans", map[string]any{}))
	beans := objects(all, "beans")

	house := findBean(beans, "House Blend")
	if house == nil {
		t.Fatalf("House Blend not found in bean list")
	}
	if got, _ := house["origin"].(string); got != "BR" {
		t.Fatalf("House Blend origin = %q, want BR", got)
	}
	origins := objects(house, "origins")
	if len(origins) != 2 {
		t.Fatalf("House Blend origins = %v, want 2 entries (the empty code is skipped)", origins)
	}
	first := origins[0].(map[string]any)
	if got, _ := first["code"].(string); got != "BR" {
		t.Fatalf("House Blend first origin = %q, want BR", got)
	}
	if got := numberField(t, first, "percent"); got != 60 {
		t.Fatalf("House Blend first origin percent = %v, want 60", got)
	}
	second := origins[1].(map[string]any)
	if got, _ := second["code"].(string); got != "ET" {
		t.Fatalf("House Blend second origin = %q, want ET", got)
	}
	if got := numberField(t, second, "percent"); got != 40 {
		t.Fatalf("House Blend second origin percent = %v, want 40", got)
	}
	if got := stringList(house, "flavors"); strings.Join(got, ",") != "Chocolate,Cherry" {
		t.Fatalf("House Blend flavors = %v, want [Chocolate Cherry] (the empty string is skipped)", got)
	}
	if _, ok := house["decaf"]; ok {
		t.Fatalf("House Blend should not report decaf: %v", house["decaf"])
	}

	// A bean saved before blends existed only carries the scalar origin.
	old := findBean(beans, "Old Single")
	if old == nil {
		t.Fatalf("Old Single not found in bean list")
	}
	oldOrigins := objects(old, "origins")
	if len(oldOrigins) != 1 {
		t.Fatalf("Old Single origins = %v, want 1 entry (legacy fallback)", oldOrigins)
	}
	oldOrigin := oldOrigins[0].(map[string]any)
	if got, _ := oldOrigin["code"].(string); got != "CO" {
		t.Fatalf("Old Single origin code = %q, want CO", got)
	}
	if _, ok := oldOrigin["percent"]; ok {
		t.Fatalf("Old Single origin should have no percent: %v", oldOrigin["percent"])
	}
	if _, ok := old["flavors"]; ok {
		t.Fatalf("Old Single should not report flavors: %v", old["flavors"])
	}

	// A bean without origin or flavour notes omits every new key.
	plain := findBean(beans, "Plain")
	if plain == nil {
		t.Fatalf("Plain not found in bean list")
	}
	for _, key := range []string{"origin", "origins", "flavors", "decaf"} {
		if _, ok := plain[key]; ok {
			t.Fatalf("Plain should not report %q: %v", key, plain[key])
		}
	}

	nightOwl := findBean(beans, "Night Owl")
	if nightOwl == nil {
		t.Fatalf("Night Owl not found in bean list")
	}
	if decaf, _ := nightOwl["decaf"].(bool); !decaf {
		t.Fatalf("Night Owl decaf = %v, want true", nightOwl["decaf"])
	}

	// The query matches any origin country, not just the first one.
	byET := objects(structured(t, call(t, session, "list_beans", map[string]any{"query": "et"})), "beans")
	if len(byET) != 1 {
		t.Fatalf("query=et = %d beans, want 1 (matched via House Blend's second origin)", len(byET))
	}
	if got, _ := byET[0].(map[string]any)["name"].(string); got != "House Blend" {
		t.Fatalf("query=et bean = %q, want House Blend", got)
	}

	// Legacy beans still match through the scalar origin; flavours are not searched.
	byCO := objects(structured(t, call(t, session, "list_beans", map[string]any{"query": "co"})), "beans")
	if len(byCO) != 1 {
		t.Fatalf("query=co = %d beans, want 1 (legacy origin only, flavours are not searched)", len(byCO))
	}
	if got, _ := byCO[0].(map[string]any)["name"].(string); got != "Old Single" {
		t.Fatalf("query=co bean = %q, want Old Single", got)
	}
}

// TestListBeansReportsRoastLevel covers #1977: roast_level used to echo the
// legacy roastType label ("espresso"), so a caller asking for the bean's roast
// level got a process-style value instead.
func TestListBeansReportsRoastLevel(t *testing.T) {
	bean := library.Entity{
		"id": int64(1), "name": "Alpha", "enabled": true,
		"roastType": "espresso", "roastLevel": "medium-light",
	}
	info := toBeanInfo(bean, []library.Entity{bean}, nil, time.Now())
	if info.RoastLevel != "medium-light" {
		t.Fatalf("roast_level = %q, want medium-light (the roastLevel field)", info.RoastLevel)
	}

	// A bean saved before #1977 has no roastLevel: report no level rather than
	// falling back to the unrelated roastType.
	legacy := library.Entity{"id": int64(2), "name": "Beta", "enabled": true, "roastType": "espresso"}
	if got := toBeanInfo(legacy, []library.Entity{legacy}, nil, time.Now()).RoastLevel; got != "" {
		t.Fatalf("legacy roast_level = %q, want empty (roastType must not be used)", got)
	}
}

// TestToBeanInfoDaysSinceRoast is the #2025 slice-3 outcome: days_since_roast
// used to parse the roast date as UTC midnight and truncate the hours, so a
// bean roasted 2026-07-09 and first reported at 00:30 Berlin on 2026-07-19 read
// 9 days instead of the bean card's 10. It also reported a future roast date as
// 0 and ignored a German-format date. The field now uses the shared rule.
func TestToBeanInfoDaysSinceRoast(t *testing.T) {
	prev := time.Local
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatalf("LoadLocation(Europe/Berlin): %v", err)
	}
	time.Local = loc
	t.Cleanup(func() { time.Local = prev })

	at := func(y int, mo time.Month, d, h, mi int) time.Time {
		return time.Date(y, mo, d, h, mi, 0, 0, loc)
	}
	cases := []struct {
		name      string
		roastDate string
		now       time.Time
		want      *int
	}{
		{"local midnight boundary", "2026-07-09", at(2026, time.July, 19, 0, 30), intPtr(10)},
		{"german roast date", "09.07.2026", at(2026, time.July, 19, 0, 30), intPtr(10)},
		{"future roast date", "2026-12-01", at(2026, time.November, 3, 8, 0), nil},
		{"over two years", "2020-01-01", at(2026, time.November, 3, 8, 0), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bean := library.Entity{"id": int64(1), "name": "Alpha", "roastDate": tc.roastDate, "enabled": true}
			info := toBeanInfo(bean, []library.Entity{bean}, nil, tc.now)
			if info.RoastDate != tc.roastDate {
				t.Fatalf("roast_date = %q, want %q", info.RoastDate, tc.roastDate)
			}
			switch {
			case tc.want == nil && info.DaysSinceRoast != nil:
				t.Fatalf("days_since_roast = %d, want nil", *info.DaysSinceRoast)
			case tc.want != nil && info.DaysSinceRoast == nil:
				t.Fatalf("days_since_roast = nil, want %d", *tc.want)
			case tc.want != nil && *info.DaysSinceRoast != *tc.want:
				t.Fatalf("days_since_roast = %d, want %d", *info.DaysSinceRoast, *tc.want)
			}
		})
	}
}

func intPtr(v int) *int { return &v }

func findBean(beans []any, name string) map[string]any {
	for _, raw := range beans {
		b, _ := raw.(map[string]any)
		if n, _ := b["name"].(string); n == name {
			return b
		}
	}
	return nil
}

// TestListBeansReportsCurrentBagsRoastDate covers #1622: list_beans derives the
// roast date from the bag actually being drawn from — the bag queue's current
// bag — not simply the array-last bag.
func TestListBeansReportsCurrentBagsRoastDate(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "glp.db")
	sqlDB, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	shotsRepo := shots.NewRepository(sqlDB)
	libRepo := library.NewRepository(sqlDB)

	// The bean tracks stock only per bag (no bean-level stock_g), like the
	// canonical three-bag shape, so the doses must still be loaded. Two doses
	// exhaust the queue's first bag and partly consume the second, so the second
	// bag — not the array-last third one — is the current bag.
	for i, dose := range []float64{250, 100} {
		id := int64(i + 1)
		if err := shotsRepo.Upsert(shots.Shot{"id": id, "timestamp": id}); err != nil {
			t.Fatalf("Upsert shot %d: %v", id, err)
		}
		if err := shotsRepo.SaveAnnotation(id, map[string]any{"coffee": "Test Bean", "beanId": int64(1), "dose": dose}); err != nil {
			t.Fatalf("SaveAnnotation shot %d: %v", id, err)
		}
	}

	lib, err := libRepo.GetLibrary()
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	lib.Beans = []library.Entity{{
		"id": int64(1), "name": "Test Bean", "enabled": true,
		"bags": []any{
			library.Entity{"id": int64(101), "stock_g": float64(250), "sortOrder": int64(0), "openedAt": int64(1000), "roastDate": "2026-01-01"},
			library.Entity{"id": int64(102), "stock_g": float64(250), "sortOrder": int64(1), "openedAt": int64(2000), "roastDate": "2026-09-10"},
			library.Entity{"id": int64(103), "stock_g": float64(250), "sortOrder": int64(2), "openedAt": int64(3000), "roastDate": "2026-12-31"},
		},
	}}
	if err := libRepo.SaveLibrary(lib); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}

	out, err := listBeans(Deps{Library: libRepo, ShotsRepo: shotsRepo}, listBeansInput{})
	if err != nil {
		t.Fatalf("listBeans: %v", err)
	}
	if len(out.Beans) != 1 {
		t.Fatalf("listBeans returned %d beans, want 1", len(out.Beans))
	}
	if got := out.Beans[0].RoastDate; got != "2026-09-10" {
		t.Fatalf("roast_date = %q, want 2026-09-10 (the current bag 102's, not the last bag 103's 2026-12-31)", got)
	}
}

func TestGetLibrarySection(t *testing.T) {
	ts, libRepo, _, _ := newReadServer(t, fakePoller{})
	lib, err := libRepo.GetLibrary()
	if err != nil {
		t.Fatalf("GetLibrary: %v", err)
	}
	lib.Grinders = []library.Entity{{
		"id": int64(1), "name": "Niche", "burrType": "conical",
		"zeroPointHistory": []any{map[string]any{"zeroPoint": float64(4.5), "since": int64(100)}},
	}}
	lib.Baskets = []library.Entity{{"id": int64(2), "name": "18g", "wallType": "straight"}}
	lib.Milks = []library.Entity{{"id": int64(3), "name": "Oat", "stockMl": float64(750)}}
	lib.Recipes = []library.Entity{{"id": int64(4), "name": "Flat White", "brewMethod": "espresso"}}
	if err := libRepo.SaveLibrary(lib); err != nil {
		t.Fatalf("SaveLibrary: %v", err)
	}
	session := connect(t, ts.URL+Path)

	only := structured(t, call(t, session, "get_library", map[string]any{"section": "grinders"}))
	grinders := objects(only, "grinders")
	if len(grinders) != 1 {
		t.Fatalf("grinders = %d, want 1", len(grinders))
	}
	if got := len(objects(only, "baskets")); got != 0 {
		t.Fatalf("section=grinders returned %d baskets, want 0", got)
	}
	g := grinders[0].(map[string]any)
	if got := numberField(t, g, "zero_point"); got != 4.5 {
		t.Fatalf("grinder zero_point = %v, want 4.5", got)
	}

	full := structured(t, call(t, session, "get_library", map[string]any{}))
	if got := len(objects(full, "baskets")); got != 1 {
		t.Fatalf("full get_library baskets = %d, want 1", got)
	}
	if got := len(objects(full, "milks")); got != 1 {
		t.Fatalf("full get_library milks = %d, want 1", got)
	}
	if got := len(objects(full, "recipes")); got != 1 {
		t.Fatalf("full get_library recipes = %d, want 1", got)
	}

	// Unknown section is a tool error, not a silent empty result.
	if res := call(t, session, "get_library", map[string]any{"section": "spoons"}); !res.IsError {
		t.Fatalf("expected isError for unknown section")
	}
}

func TestGetMachineStatusFakePoller(t *testing.T) {
	lastSuccess := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).UnixMilli()
	poller := fakePoller{
		reachable:   boolptr(true),
		version:     strptr("1.2.3"),
		lastSuccess: &lastSuccess,
		ready:       true,
		remaining:   7,
	}
	ts, _, _, registry := newReadServer(t, poller)
	if err := registry.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	session := connect(t, ts.URL+Path)

	out := structured(t, call(t, session, "get_machine_status", map[string]any{}))
	machines := objects(out, "machines")
	if len(machines) != 1 {
		t.Fatalf("machines = %d, want 1", len(machines))
	}
	m := machines[0].(map[string]any)
	if name, _ := m["name"].(string); name != "Gaggiuino" {
		t.Fatalf("machine name = %v, want Gaggiuino", m["name"])
	}
	if reachable, _ := m["reachable"].(bool); !reachable {
		t.Fatalf("machine should be reachable")
	}
	if ver, _ := m["firmware_version"].(string); ver != "1.2.3" {
		t.Fatalf("firmware_version = %v, want 1.2.3", m["firmware_version"])
	}
	if success, _ := m["last_success"].(string); success != "2026-01-02T03:04:05Z" {
		t.Fatalf("last_success = %v, want RFC 3339", m["last_success"])
	}
	if ready, _ := m["preheat_ready"].(bool); !ready {
		t.Fatalf("preheat_ready = %v, want true", m["preheat_ready"])
	}
	if got := numberField(t, m, "preheat_remaining_min"); got != 7 {
		t.Fatalf("preheat_remaining_min = %v, want 7", got)
	}

	if res := call(t, session, "get_machine_status", map[string]any{"machine_id": 4242}); !res.IsError {
		t.Fatalf("expected isError for unknown machine id")
	}
}

func TestGetMaintenanceStatus(t *testing.T) {
	ts, _, _, registry := newReadServer(t, fakePoller{})
	if err := registry.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	session := connect(t, ts.URL+Path)

	out := structured(t, call(t, session, "get_maintenance_status", map[string]any{}))
	if got := len(objects(out, "machines")); got == 0 {
		t.Fatalf("expected at least one machine's maintenance tasks")
	}
	global := objects(out, "global")
	if !hasTask(global, "waterfilter") {
		t.Fatalf("expected the global waterfilter task, got %v", global)
	}

	single := structured(t, call(t, session, "get_maintenance_status", map[string]any{"machine_id": 1}))
	if got := len(objects(single, "machines")); got != 1 {
		t.Fatalf("machine_id=1 returned %d machines, want 1", got)
	}
	if got := len(objects(single, "global")); got == 0 {
		t.Fatalf("machine_id=1 should still report the global tasks")
	}

	if res := call(t, session, "get_maintenance_status", map[string]any{"machine_id": 999}); !res.IsError {
		t.Fatalf("expected isError for unknown machine id")
	}
}

// TestGetMaintenanceStatus_ReportsPaused: a paused task reports "paused" and
// a pause-free day count, while the same last-done date without a pause is due.
func TestGetMaintenanceStatus_ReportsPaused(t *testing.T) {
	ts, _, maintRepo, registry := newReadServer(t, fakePoller{})
	if err := registry.EnsureDefaultMachine(); err != nil {
		t.Fatalf("EnsureDefaultMachine: %v", err)
	}
	last := time.Now().Add(-100 * 24 * time.Hour)
	iso := last.UTC().Format("2006-01-02T15:04:05.000Z")
	pausedAt := time.Now().Add(-60 * 24 * time.Hour).UnixMilli()
	if err := maintRepo.SaveTask(1, "descaling", maintenance.Task{
		"lastDate": iso, "threshold_days": int64(60), "pausedAt": pausedAt,
	}); err != nil {
		t.Fatalf("SaveTask descaling: %v", err)
	}
	if err := maintRepo.SaveTask(1, "grouphead", maintenance.Task{
		"lastDate": iso, "threshold_days": int64(60),
	}); err != nil {
		t.Fatalf("SaveTask grouphead: %v", err)
	}
	session := connect(t, ts.URL+Path)

	out := structured(t, call(t, session, "get_maintenance_status", map[string]any{"machine_id": 1}))
	machines := objects(out, "machines")
	if len(machines) != 1 {
		t.Fatalf("machines = %d, want 1", len(machines))
	}
	list, _ := machines[0].(map[string]any)["tasks"].([]any)

	paused := taskByName(t, list, "descaling")
	if got, _ := paused["status"].(string); got != "paused" {
		t.Fatalf("descaling status = %q, want paused", got)
	}
	if got := numberField(t, paused, "days_since"); got != 40 {
		t.Fatalf("descaling days_since = %v, want 40", got)
	}

	unpaused := taskByName(t, list, "grouphead")
	if got, _ := unpaused["status"].(string); got != "due" {
		t.Fatalf("grouphead status = %q, want due", got)
	}
}

func taskByName(t *testing.T, tasks []any, name string) map[string]any {
	t.Helper()
	for _, raw := range tasks {
		m, _ := raw.(map[string]any)
		if key, _ := m["task"].(string); key == name {
			return m
		}
	}
	t.Fatalf("task %q not found in %v", name, tasks)
	return nil
}

func hasTask(tasks []any, name string) bool {
	for _, raw := range tasks {
		m, _ := raw.(map[string]any)
		if t, _ := m["task"].(string); t == name {
			return true
		}
	}
	return false
}

// beanMixAnnotation is a two-part mixed shot: Alpha Blend as the primary bean
// (most grams), Beta Roast as the second part.
func beanMixAnnotation() map[string]any {
	return map[string]any{
		"coffee": "Alpha Blend",
		"beanMix": []any{
			map[string]any{"coffee": "Alpha Blend", "beanId": float64(1), "grams": float64(12)},
			map[string]any{"coffee": "Beta Roast", "beanId": float64(2), "grams": float64(6)},
		},
	}
}

// TestShotReadToolsShowBeanMix covers #1837: a mixed shot reads as "A + B",
// get_shot lists its parts, and the bean filter matches any part. A
// single-bean shot keeps its old output, with no bean_components key.
func TestShotReadToolsShowBeanMix(t *testing.T) {
	ts, sqlDB := newTestServer(t)
	insertShot(t, sqlDB, 1, 1000, nil, beanMixAnnotation())
	insertShot(t, sqlDB, 2, 1001, nil, map[string]any{"coffee": "Gamma Light"})
	session := connect(t, ts.URL+Path)

	detail := structured(t, call(t, session, "get_shot", map[string]any{"id": 1}))
	if got, _ := detail["bean"].(string); got != "Alpha Blend + Beta Roast" {
		t.Fatalf("mixed shot bean = %q, want \"Alpha Blend + Beta Roast\"", got)
	}
	components := objects(detail, "bean_components")
	if len(components) != 2 {
		t.Fatalf("bean_components = %d entries, want 2", len(components))
	}
	first := components[0].(map[string]any)
	if got, _ := first["bean"].(string); got != "Alpha Blend" {
		t.Fatalf("component[0].bean = %v, want Alpha Blend", got)
	}
	if got, ok := first["bean_id"].(float64); !ok || got != 1 {
		t.Fatalf("component[0].bean_id = %v, want 1", first["bean_id"])
	}
	if got, ok := first["grams"].(float64); !ok || got != 12 {
		t.Fatalf("component[0].grams = %v, want 12", first["grams"])
	}
	second := components[1].(map[string]any)
	if got, _ := second["bean"].(string); got != "Beta Roast" {
		t.Fatalf("component[1].bean = %v, want Beta Roast", got)
	}

	single := structured(t, call(t, session, "get_shot", map[string]any{"id": 2}))
	if got, _ := single["bean"].(string); got != "Gamma Light" {
		t.Fatalf("single shot bean = %q, want Gamma Light", got)
	}
	if _, ok := single["bean_components"]; ok {
		t.Fatalf("single-bean shot carries a bean_components key")
	}

	mixedFilter := structured(t, call(t, session, "list_shots", map[string]any{"bean": "beta"}))
	if got := len(objects(mixedFilter, "shots")); got != 1 {
		t.Fatalf("bean=beta = %d shots, want 1 (any part matches)", got)
	}
	summary := objects(mixedFilter, "shots")[0].(map[string]any)
	if got, _ := summary["bean"].(string); got != "Alpha Blend + Beta Roast" {
		t.Fatalf("summary bean = %q, want the mix label", got)
	}

	singleFilter := structured(t, call(t, session, "list_shots", map[string]any{"bean": "gamma"}))
	if got := len(objects(singleFilter, "shots")); got != 1 {
		t.Fatalf("bean=gamma = %d shots, want 1", got)
	}
	if got, _ := objects(singleFilter, "shots")[0].(map[string]any)["bean"].(string); got != "Gamma Light" {
		t.Fatalf("single summary bean = %q, want Gamma Light", got)
	}

	compared := structured(t, call(t, session, "compare_shots", map[string]any{"ids": []int64{1, 2}}))
	comparedShots := objects(compared, "shots")
	if len(comparedShots) != 2 {
		t.Fatalf("compare_shots returned %d shots, want 2", len(comparedShots))
	}
	if got, _ := comparedShots[0].(map[string]any)["bean"].(string); got != "Alpha Blend + Beta Roast" {
		t.Fatalf("compare bean = %q, want the mix label", got)
	}

	// #2320: a shot stamped before 2020 has no real date and counts in no
	// statistic, so the analytics checks use dated copies of shots 1 and 2.
	old := structured(t, call(t, session, "get_analytics_summary", map[string]any{
		"since": "1970-01-01T00:00:00Z",
		"until": "1970-01-02T00:00:00Z",
	}))
	if got := numberField(t, old, "shot_count"); got != 0 {
		t.Fatalf("analytics over date-unknown shots shot_count = %v, want 0", got)
	}
	insertShot(t, sqlDB, 3, 1767225600, nil, beanMixAnnotation())
	insertShot(t, sqlDB, 4, 1767225601, nil, map[string]any{"coffee": "Gamma Light"})
	// #2320: the same window now holds the two dated copies, so only the
	// pre-2020 shots are gone from the figures.
	dated := structured(t, call(t, session, "get_analytics_summary", map[string]any{
		"since": "2026-01-01T00:00:00Z",
		"until": "2026-01-02T00:00:00Z",
	}))
	if got := numberField(t, dated, "shot_count"); got != 2 {
		t.Fatalf("analytics over dated shots shot_count = %v, want 2", got)
	}
	// #2319: the analytics bean filter is an exact name, and a mixed shot
	// counts in the totals but in no bean row, as in the app's statistics.
	analytics := structured(t, call(t, session, "get_analytics_summary", map[string]any{
		"since": "2026-01-01T00:00:00Z",
		"until": "2026-01-02T00:00:00Z",
		"bean":  "beta roast",
	}))
	if got := numberField(t, analytics, "shot_count"); got != 1 {
		t.Fatalf("analytics bean=beta roast shot_count = %v, want 1 (any part matches)", got)
	}
	if got := len(objects(analytics, "top_beans")); got != 0 {
		t.Fatalf("top_beans = %d entries, want 0 (a mixed shot has no bean row)", got)
	}
	partial := structured(t, call(t, session, "get_analytics_summary", map[string]any{
		"since": "2026-01-01T00:00:00Z",
		"until": "2026-01-02T00:00:00Z",
		"bean":  "beta",
	}))
	if got := numberField(t, partial, "shot_count"); got != 0 {
		t.Fatalf("analytics bean=beta shot_count = %v, want 0 (no substring match)", got)
	}
}

func TestAggregateAnalytics(t *testing.T) {
	pinLocal(t, time.UTC)
	// 2026-01-05 is a Monday; +2d stays in the same ISO week, +8d moves to
	// the next one.
	monday := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC).Unix()
	day := int64(86400)
	samples := []analytics.Sample{
		{Timestamp: monday, Score: intptr(80), Rating: intptr(4), Ratio: floatptr(2.0), DurationS: floatptr(30), BeanKey: "name:alpha", BeanName: "Alpha"},
		{Timestamp: monday + day, Score: intptr(90), Rating: intptr(5), Ratio: floatptr(2.5), DurationS: floatptr(28), BeanKey: "name:alpha", BeanName: "Alpha"},
		{Timestamp: monday + 2*day, Score: intptr(70), BeanKey: "name:beta", BeanName: "Beta"},
		{Timestamp: monday + 8*day, Score: intptr(60), BeanKey: "name:beta", BeanName: "Beta"},
		{Timestamp: monday - 100, Score: intptr(10), BeanKey: "name:ignored", BeanName: "Ignored"},
	}
	out := aggregateAnalytics(samples, monday, monday+10*day)

	if out.ShotCount != 4 {
		t.Fatalf("shot_count = %d, want 4", out.ShotCount)
	}
	if out.AverageScore == nil || *out.AverageScore != 75 {
		t.Fatalf("average_score = %v, want 75", out.AverageScore)
	}
	if out.MedianScore == nil || *out.MedianScore != 75 {
		t.Fatalf("median_score = %v, want 75", out.MedianScore)
	}
	if out.AverageRating == nil || *out.AverageRating != 4.5 {
		t.Fatalf("average_rating = %v, want 4.5", out.AverageRating)
	}
	if out.AverageRatio == nil || *out.AverageRatio != 2.25 {
		t.Fatalf("average_ratio = %v, want 2.25", out.AverageRatio)
	}
	if out.AverageDurationS == nil || *out.AverageDurationS != 29 {
		t.Fatalf("average_duration_s = %v, want 29", out.AverageDurationS)
	}
	if len(out.TopBeans) != 2 {
		t.Fatalf("top_beans = %d, want 2", len(out.TopBeans))
	}
	if out.TopBeans[0].Bean != "Alpha" || out.TopBeans[0].Shots != 2 || *out.TopBeans[0].AverageScore != 85 {
		t.Fatalf("top bean[0] = %+v, want Alpha 2 shots avg 85", out.TopBeans[0])
	}
	if out.TopBeans[1].Bean != "Beta" || *out.TopBeans[1].AverageScore != 65 {
		t.Fatalf("top bean[1] = %+v, want Beta avg 65", out.TopBeans[1])
	}
	if len(out.Weekly) != 2 {
		t.Fatalf("weekly = %d weeks, want 2", len(out.Weekly))
	}
	if out.Weekly[0].WeekStart != "2026-01-05" || out.Weekly[0].Shots != 3 || *out.Weekly[0].AverageScore != 80 {
		t.Fatalf("week[0] = %+v, want 2026-01-05 3 shots avg 80", out.Weekly[0])
	}
	if out.Weekly[1].WeekStart != "2026-01-12" || out.Weekly[1].Shots != 1 {
		t.Fatalf("week[1] = %+v, want 2026-01-12 1 shot", out.Weekly[1])
	}
}

// pinLocal sets time.Local for one test; the analytics weeks follow it.
func pinLocal(t *testing.T, loc *time.Location) {
	t.Helper()
	prev := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = prev })
}

// TestAnalyticsWeekStartsAtLocalMidnight is #2319: weeks start on Monday
// 00:00 in the app's local time zone, not UTC. 00:30 Berlin on Monday
// 2026-01-12 is still Sunday in UTC.
func TestAnalyticsWeekStartsAtLocalMidnight(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatalf("LoadLocation(Europe/Berlin): %v", err)
	}
	pinLocal(t, berlin)
	mondayEarly := time.Date(2026, 1, 12, 0, 30, 0, 0, berlin).Unix()
	sundayLate := time.Date(2026, 1, 11, 23, 30, 0, 0, berlin).Unix()
	out := aggregateAnalytics([]analytics.Sample{
		{Timestamp: sundayLate, Score: intptr(70)},
		{Timestamp: mondayEarly, Score: intptr(90)},
	}, sundayLate, mondayEarly+1)
	if len(out.Weekly) != 2 {
		t.Fatalf("weekly = %+v, want 2 weeks", out.Weekly)
	}
	if out.Weekly[0].WeekStart != "2026-01-05" || out.Weekly[1].WeekStart != "2026-01-12" {
		t.Fatalf("week starts = %s, %s, want 2026-01-05, 2026-01-12", out.Weekly[0].WeekStart, out.Weekly[1].WeekStart)
	}
}

// TestAnalyticsBeanGroupFollowsLibraryID is #2319: a shot groups under its
// library bean's id with the bean's current name, so a renamed bean keeps
// one row; an unlinked name groups case-insensitively; a mixed shot has no
// bean row.
func TestAnalyticsBeanGroupFollowsLibraryID(t *testing.T) {
	pinLocal(t, time.UTC)
	beans := []library.Entity{{"id": float64(1), "name": "Kenia AA"}}
	annotated := func(ann map[string]any) shots.Shot { return shots.Shot{"annotation": ann} }
	oldName := annotated(map[string]any{"beanId": float64(1), "coffee": "Kenia"})
	newName := annotated(map[string]any{"beanId": float64(1), "coffee": "Kenia AA"})
	unlinked := annotated(map[string]any{"coffee": "Gamma"})
	unlinkedUpper := annotated(map[string]any{"coffee": "GAMMA"})
	mixed := annotated(beanMixAnnotation())

	var samples []analytics.Sample
	for i, shot := range []shots.Shot{oldName, newName, unlinked, unlinkedUpper, mixed} {
		s := analytics.Sample{Timestamp: int64(1000 + i), Score: intptr(80)}
		s.BeanKey, s.BeanName, s.BeanID = analytics.BeanGroup(shot, beans)
		samples = append(samples, s)
	}
	if samples[4].BeanKey != "" {
		t.Fatalf("mixed shot key = %q, want empty", samples[4].BeanKey)
	}
	out := aggregateAnalytics(samples, 0, 2000)
	if out.ShotCount != 5 {
		t.Fatalf("shot_count = %d, want 5 (the mixed shot still counts)", out.ShotCount)
	}
	if len(out.TopBeans) != 2 {
		t.Fatalf("top_beans = %+v, want 2 rows", out.TopBeans)
	}
	first := out.TopBeans[0]
	if first.Bean != "Gamma" || first.Shots != 2 || first.BeanID != nil {
		t.Fatalf("top bean[0] = %+v, want Gamma, 2 shots, no id", first)
	}
	second := out.TopBeans[1]
	if second.Bean != "Kenia AA" || second.Shots != 2 || second.BeanID == nil || *second.BeanID != 1 {
		t.Fatalf("top bean[1] = %+v, want Kenia AA, 2 shots, id 1", second)
	}
}

// TestAnalyticsBeanFilterIsExact is #2319: the bean filter matches a whole
// name (the library bean's current name or the name on the shot) or a bean
// id, never a substring, and any part of a mixed shot.
func TestAnalyticsBeanFilterIsExact(t *testing.T) {
	beans := []library.Entity{
		{"id": float64(1), "name": "Kenia"},
		{"id": float64(2), "name": "Kenia Decaf"},
	}
	annotated := func(ann map[string]any) shots.Shot { return shots.Shot{"annotation": ann} }
	kenia := annotated(map[string]any{"beanId": float64(1), "coffee": "Kenia"})
	decaf := annotated(map[string]any{"beanId": float64(2), "coffee": "Kenia Decaf"})
	renamed := annotated(map[string]any{"beanId": float64(1), "coffee": "Old Kenia"})
	mixed := annotated(beanMixAnnotation())

	byName := analyticsBeanFilter{name: "kenia"}
	if !byName.matches(kenia, beans) || byName.matches(decaf, beans) {
		t.Fatalf("name filter kenia: kenia=%v decaf=%v, want true false", byName.matches(kenia, beans), byName.matches(decaf, beans))
	}
	if !byName.matches(renamed, beans) {
		t.Fatalf("name filter kenia misses a shot whose bean was renamed to Kenia")
	}
	byID := analyticsBeanFilter{id: 2}
	if byID.matches(kenia, beans) || !byID.matches(decaf, beans) {
		t.Fatalf("id filter 2: kenia=%v decaf=%v, want false true", byID.matches(kenia, beans), byID.matches(decaf, beans))
	}
	if !(analyticsBeanFilter{id: 2}).matches(mixed, nil) || !(analyticsBeanFilter{name: "beta roast"}).matches(mixed, nil) {
		t.Fatalf("a mixed shot must match on any part, by id and by name")
	}
	if !(analyticsBeanFilter{}).matches(annotated(nil), nil) {
		t.Fatalf("an empty filter must match every shot")
	}
}

func intptr(v int) *int           { return &v }
func floatptr(v float64) *float64 { return &v }
