package maintenance

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// This file pins GET /api/maintenance's per-task shape against openapi.yaml's
// MaintenanceTask schema — the same "pin the essential shape, not the whole
// grammar" approach shots/contract_test.go applies.

// TestContract_MaintenanceTaskShape pins every key openapi.yaml's
// MaintenanceTask schema marks required (lastDate, threshold_shots,
// threshold_days, daysSince, shotsSince, pct, status, global) plus the
// status enum.
func TestContract_MaintenanceTaskShape(t *testing.T) {
	h, _, _, _ := newTestHandlers(t)
	mux := newMux(h)

	rec := doJSON(t, mux, http.MethodGet, "/api/maintenance", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	tasks := decodeBody(t, rec.Body.Bytes())
	if len(tasks) == 0 {
		t.Fatal("expected the seeded default maintenance tasks")
	}
	for name, raw := range tasks {
		task, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("task %q: expected an object, got %T", name, raw)
		}
		requireTaskShape(t, task)
	}
}

// TestContract_MaintenanceServesGlobalPerTask: every task entry carries the
// server's shared-equipment decision (#2353), in the single-machine map and in
// the grouped ?machineId=all shape (machines[] tasks false, global tasks true).
func TestContract_MaintenanceServesGlobalPerTask(t *testing.T) {
	h, _, libRepo, sqlDB := newTestHandlers(t)
	maint := map[string]Task{"waterfilter": {}, "grinder_5": {}, "descaling": {}, "backflush": {}, "custom_x": {}}
	stats, err := ComputeMaintenanceStats(shots.NewRepository(sqlDB), libRepo, maint, 1)
	if err != nil {
		t.Fatalf("ComputeMaintenanceStats: %v", err)
	}
	want := map[string]bool{"waterfilter": true, "grinder_5": true, "descaling": false, "backflush": false, "custom_x": false}
	for key, w := range want {
		if got, ok := stats[key]["global"].(bool); !ok || got != w {
			t.Errorf("stats[%q].global = %#v, want %v", key, stats[key]["global"], w)
		}
	}

	rec := doJSON(t, newMux(h), http.MethodGet, "/api/maintenance?machineId=all", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET ?machineId=all: status = %d; body=%s", rec.Code, rec.Body.String())
	}
	var all struct {
		Machines []struct {
			Tasks map[string]map[string]any `json:"tasks"`
		} `json:"machines"`
		Global map[string]map[string]any `json:"global"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &all); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(all.Machines) == 0 || len(all.Global) == 0 {
		t.Fatalf("expected machine and global tasks, got %s", rec.Body.String())
	}
	for _, m := range all.Machines {
		for key, task := range m.Tasks {
			if task["global"] != false {
				t.Errorf("machines[].tasks[%q].global = %#v, want false", key, task["global"])
			}
		}
	}
	for key, task := range all.Global {
		if task["global"] != true {
			t.Errorf("global[%q].global = %#v, want true", key, task["global"])
		}
	}
}

func requireTaskShape(t *testing.T, task map[string]any) {
	t.Helper()
	requireNullableStringField(t, task, "lastDate")
	requireNullableNumberField(t, task, "threshold_shots")
	requireNullableNumberField(t, task, "threshold_days")
	requireNullableNumberField(t, task, "daysSince")
	requireNumberField(t, task, "shotsSince")
	requireNumberField(t, task, "pct")
	if _, ok := task["global"].(bool); !ok {
		t.Errorf("expected global to be a boolean, got %T (%v)", task["global"], task["global"])
	}
	status, ok := task["status"].(string)
	if !ok {
		t.Fatalf("expected status to be a string, got %T (%v)", task["status"], task["status"])
	}
	switch status {
	case "never", "ok", "soon", "due", "paused":
	default:
		t.Errorf("unexpected maintenance status %q", status)
	}
}

func requireNumberField(t *testing.T, body map[string]any, key string) {
	t.Helper()
	v, ok := body[key]
	if !ok {
		t.Errorf("expected required field %q, got %+v", key, body)
		return
	}
	if _, ok := v.(float64); !ok {
		t.Errorf("expected %q to be a number, got %T (%v)", key, v, v)
	}
}

func requireNullableNumberField(t *testing.T, body map[string]any, key string) {
	t.Helper()
	v, ok := body[key]
	if !ok {
		t.Errorf("expected required field %q, got %+v", key, body)
		return
	}
	if v == nil {
		return
	}
	if _, ok := v.(float64); !ok {
		t.Errorf("expected %q to be a number or null, got %T (%v)", key, v, v)
	}
}

func requireNullableStringField(t *testing.T, body map[string]any, key string) {
	t.Helper()
	v, ok := body[key]
	if !ok {
		t.Errorf("expected required field %q, got %+v", key, body)
		return
	}
	if v == nil {
		return
	}
	if _, ok := v.(string); !ok {
		t.Errorf("expected %q to be a string or null, got %T (%v)", key, v, v)
	}
}
