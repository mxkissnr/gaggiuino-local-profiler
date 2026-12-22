package maintenance

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/jsnum"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// This file wires the maintenance HTTP handlers onto Go 1.22+'s
// method-and-wildcard http.ServeMux, the same pattern as the other
// handlers.
const jsonBodyLimit = 16 * 1024 // 16kb global JSON body limit.

// Handlers wires Repository (+ the shots/library/machines cross-domain
// dependencies computeMaintenanceStats/canonicalTask/machineHostname need)
// into net/http handlers.
type Handlers struct {
	repo      *Repository
	shotsRepo *shots.Repository
	libRepo   *library.Repository
	registry  *machines.Registry
}

// NewHandlers builds Handlers around the same *sql.DB-backed dependencies
// cmd/server already opens once and shares across every domain package.
func NewHandlers(repo *Repository, shotsRepo *shots.Repository, libRepo *library.Repository, registry *machines.Registry) *Handlers {
	return &Handlers{repo: repo, shotsRepo: shotsRepo, libRepo: libRepo, registry: registry}
}

// RegisterRoutes registers every /api/maintenance* route onto mux.
func (h *Handlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/maintenance", h.getMaintenance)
	mux.HandleFunc("POST /api/maintenance/{task}/done", h.taskDone)
	mux.HandleFunc("POST /api/maintenance/{task}/threshold", h.taskThreshold)
	mux.HandleFunc("POST /api/maintenance/custom", h.customCreate)
	mux.HandleFunc("DELETE /api/maintenance/custom/{key}", h.customDelete)
	mux.HandleFunc("GET /api/maintenance/log", h.getLog)
	mux.HandleFunc("POST /api/maintenance/log", h.postLog)
	mux.HandleFunc("DELETE /api/maintenance/log/{id}", h.deleteLog)
}

// ── response/body helpers (see internal/httputil) ───────────────────────

var (
	writeJSON  = httputil.WriteJSON
	writeError = httputil.WriteError
)

func internalError(w http.ResponseWriter, err error) {
	httputil.InternalError(w, "maintenance", err)
}

// decodeJSONBody tolerates a genuinely empty body (no Content-Length/no
// bytes at all) as {} rather than 400ing -- see httputil.DecodeJSONBody's
// doc comment. Originally fixed locally here first (glp-integration's
// maintenance_done service call sends no body at all, unlike its other POST
// calls, which all pass `json={}`/`json={...}` explicitly -- #901), then
// extracted to httputil once the same latent bug turned up in every other
// domain's decodeJSONBody too.
func decodeJSONBody(w http.ResponseWriter, r *http.Request) (map[string]any, bool) {
	body, ok := httputil.DecodeJSONBody[map[string]any](w, r, jsonBodyLimit)
	if !ok {
		return nil, false
	}
	if body == nil {
		body = map[string]any{}
	}
	return body, true
}

// hostnameFromHost turns a machine's stored host (with or without a scheme)
// into a bare hostname, reporting whether that succeeded.
func hostnameFromHost(raw string) (string, bool) {
	if raw == "" {
		return "", false
	}
	if !strings.HasPrefix(strings.ToLower(raw), "http://") && !strings.HasPrefix(strings.ToLower(raw), "https://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return "", false
	}
	return u.Hostname(), true
}

// machineHostname returns the default machine's host, as a bare hostname,
// falling back to "gaggiuino" on any error — cosmetic display/log text
// stored on newly-written maintenance_log rows; no behavior depends on it.
// A standalone function (not a *Handlers method) so service.go's
// MarkTaskDone can call it without needing a *Handlers instance.
func machineHostname(registry *machines.Registry) string {
	m, err := registry.GetDefaultMachine()
	if err != nil || m == nil {
		return "gaggiuino"
	}
	if host, ok := hostnameFromHost(m.Host); ok {
		return host
	}
	return "gaggiuino"
}

// machineHostnameFor returns the bare hostname of the machine a maintenance
// log entry is for, falling back to the default machine's host only when the
// machine cannot be looked up or has no usable host.
func machineHostnameFor(registry *machines.Registry, machineID int64) string {
	m, err := registry.GetMachine(machineID)
	if err == nil && m != nil {
		if host, ok := hostnameFromHost(m.Host); ok {
			return host
		}
	}
	return machineHostname(registry)
}

// readMachineID is the machine a maintenance read is for: 'all', the given id,
// or the registry's default machine, the same one writeMachineID picks.
func (h *Handlers) readMachineID(r *http.Request) (id int64, isAll bool, err error) {
	raw := r.URL.Query().Get("machineId")
	if raw == "all" {
		return 0, true, nil
	}
	if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return v, false, nil
	}
	m, err := h.registry.GetDefaultMachine()
	if err != nil {
		return 0, false, err
	}
	if m == nil {
		return 1, false, nil
	}
	return m.ID, false, nil
}

// writeMachineID resolves the concrete target machine for a mutating
// maintenance route. An absent machineId means the registry's default
// machine; "all" or an unparseable value is a 400, and an id that names no
// machine is a 404 -- a write must never silently land on a different
// machine than the one asked for. It writes the error response itself and
// returns ok == false when it did.
func (h *Handlers) writeMachineID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := r.URL.Query().Get("machineId")
	if raw == "" {
		m, err := h.registry.GetDefaultMachine()
		if err != nil {
			internalError(w, err)
			return 0, false
		}
		if m == nil {
			internalError(w, errors.New("maintenance: no default machine"))
			return 0, false
		}
		return m.ID, true
	}
	if raw == "all" {
		writeError(w, http.StatusBadRequest, "Invalid machineId")
		return 0, false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid machineId")
		return 0, false
	}
	m, err := h.registry.GetMachine(id)
	if err != nil {
		internalError(w, err)
		return 0, false
	}
	if m == nil {
		writeError(w, http.StatusNotFound, "Unknown machine")
		return 0, false
	}
	return id, true
}

func (h *Handlers) getMaintenance(w http.ResponseWriter, r *http.Request) {
	machineID, isAll, err := h.readMachineID(r)
	if err != nil {
		internalError(w, err)
		return
	}
	if isAll {
		result, err := ComputeAllMachinesMaintenance(h.repo, h.shotsRepo, h.registry)
		if err != nil {
			internalError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
		return
	}
	maint, err := h.repo.GetMaintenance(machineID)
	if err != nil {
		internalError(w, err)
		return
	}
	stats, err := ComputeMaintenanceStats(h.shotsRepo, h.libRepo, maint, machineID)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// taskDone ports POST /api/maintenance/:task/done — thin wrapper around
// MarkTaskDone (service.go), the business logic lives in the service
// layer, mirroring internal/orders' AcceptOrder/CompleteOrder/
// DeclineOrder service-layer extraction.
func (h *Handlers) taskDone(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeJSONBody(w, r)
	if !ok {
		return
	}
	notes, _ := body["notes"].(string)
	machineID, ok := h.writeMachineID(w, r)
	if !ok {
		return
	}
	stats, err := MarkTaskDone(h.repo, h.shotsRepo, h.libRepo, h.registry, r.PathValue("task"), notes, machineID)
	if err != nil {
		if errors.Is(err, ErrUnknownTask) {
			writeError(w, http.StatusNotFound, "Unknown task")
			return
		}
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// ShotCountFor computes the shot count a maintenance_log entry records.
// Counting rule (#2318), shared with ComputeMaintenanceStats: only
// non-trashed shots count; waterfilter/grinder_* (shared equipment) count
// shots across every machine, everything else scopes to the given machine.
// A count error is returned, never recorded as 0. A standalone
// function (not a *Handlers method) for the same reason machineHostname is
// above — MarkTaskDone (service.go) needs it without a *Handlers instance,
// and cmd/server's firmware-update hook (a task outside this package) reuses
// the exact same scoping rather than duplicating it.
func ShotCountFor(shotsRepo *shots.Repository, task string, machineID int64) (int64, error) {
	return shotCountUntil(shotsRepo, task, machineID, math.MaxInt64)
}

// shotCountUntil is ShotCountFor up to untilSec (Unix seconds), so a back-dated
// entry records the count of its own day and not today's.
func shotCountUntil(shotsRepo *shots.Repository, task string, machineID, untilSec int64) (int64, error) {
	if IsGlobalTask(task) {
		machineID = 0
	}
	// COUNT(*) instead of loading every shot just for len() (#1616).
	n, err := shotsRepo.CountExcludingTrash(machineID, untilSec)
	if err != nil {
		return 0, fmt.Errorf("maintenance: counting shots for %s: %w", task, err)
	}
	return int64(n), nil
}

// FirmwareUpdateNote formats the maintenance-log note for a `firmware_update`
// entry as "from → to". Either version may be unknown (an offline machine, a
// failed release lookup), in which case the known side is still shown (e.g.
// "aaa1111 →" or "→ bbb2222"); when neither is known the note is empty, the
// same neutral state #1136 shipped with.
func FirmwareUpdateNote(from, to string) string {
	switch {
	case from != "" && to != "":
		return from + " → " + to
	case from != "":
		return from + " →"
	case to != "":
		return "→ " + to
	default:
		return ""
	}
}

func (h *Handlers) taskThreshold(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeJSONBody(w, r)
	if !ok {
		return
	}
	machineID, ok := h.writeMachineID(w, r)
	if !ok {
		return
	}
	maint, err := h.repo.GetMaintenance(machineID)
	if err != nil {
		internalError(w, err)
		return
	}
	task, valid := canonicalTask(h.libRepo, maint, r.PathValue("task"))
	if !valid {
		writeError(w, http.StatusNotFound, "Unknown task")
		return
	}
	t := maint[task]
	if t == nil {
		t = Task{}
	}
	// delta collects only the keys this request actually changes. SaveTask
	// merges it onto the stored row, so writing one task can neither clobber a
	// concurrent edit to another nor freeze GetMaintenance's defaults into the
	// DB. The in-memory t/maint copy below still drives the returned stats.
	delta := Task{}
	keys := []string{"threshold_shots", "threshold_days"}
	if strings.HasPrefix(task, "grinder_") {
		keys = append(keys, "threshold_g")
	}
	for _, key := range keys {
		v, present := body[key]
		if !present {
			continue
		}
		c, ok := parseThreshold(key, v)
		if !ok {
			writeError(w, http.StatusBadRequest, "Invalid "+key)
			return
		}
		t[key] = c
		delta[key] = c
	}
	if v, present := body["disabled"]; present {
		if b, ok := v.(bool); ok {
			if b {
				t["disabled"] = true
			} else {
				delete(t, "disabled")
			}
			delta["disabled"] = b
		}
	}
	if v, present := body["paused"]; present {
		if b, ok := v.(bool); ok {
			for k, val := range applyPause(t, b, time.Now().UnixMilli()) {
				delta[k] = val
			}
		}
	}
	if isCustomTask(task) {
		if v, present := body["label"]; present {
			if s, ok := v.(string); ok {
				s = strings.TrimSpace(s)
				if s != "" && utf8.RuneCountInString(s) <= 100 {
					t["label"] = s
					delta["label"] = s
				}
			}
		}
	}
	maint[task] = t
	if err := h.repo.SaveTask(machineID, task, delta); err != nil {
		internalError(w, err)
		return
	}
	stats, err := ComputeMaintenanceStats(h.shotsRepo, h.libRepo, maint, machineID)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// thresholdMax is the largest value each interval accepts; the smallest is 1.
// The task sheet's inputs carry the same limits.
var thresholdMax = map[string]int64{"threshold_shots": 10000, "threshold_days": 3650, "threshold_g": 100000}

// parseThreshold reads one interval from a request body. An absent or empty
// value clears it (nil). Anything else must be a whole number in range; ok is
// false otherwise, so a typo never silently deletes the interval.
func parseThreshold(key string, v any) (value any, ok bool) {
	if v == nil || v == "" {
		return nil, true
	}
	n, ok := jsParseIntAny(v)
	if !ok || n < 1 || n > thresholdMax[key] {
		return nil, false
	}
	return n, true
}

// jsParseIntAny mirrors JS's parseInt over a body/query value; see jsnum.ParseIntAny.
var jsParseIntAny = jsnum.ParseIntAny

func (h *Handlers) getLog(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("machineId")
	var machineID int64
	if raw != "" && raw != "all" {
		machineID, _ = strconv.ParseInt(raw, 10, 64)
	}
	log, err := h.repo.GetMaintenanceLog(machineID)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, log)
}

var dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func (h *Handlers) postLog(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeJSONBody(w, r)
	if !ok {
		return
	}
	machineID, ok := h.writeMachineID(w, r)
	if !ok {
		return
	}
	maint, err := h.repo.GetMaintenance(machineID)
	if err != nil {
		internalError(w, err)
		return
	}
	rawTask, _ := body["task"].(string)
	task, valid := canonicalTask(h.libRepo, maint, rawTask)
	if !valid {
		writeError(w, http.StatusBadRequest, "Invalid task")
		return
	}
	// An explicit earlier date back-dates the entry: it means that day at 12:00
	// UTC. No date, or today's, means "now". The date is the browser's local
	// one, which can be a day ahead of UTC (up to UTC+14), so only a date that
	// is in the future everywhere is rejected, like a malformed one.
	at := time.Now()
	now := at.UTC()
	countUntil := int64(math.MaxInt64)
	date, _ := body["date"].(string)
	if date != "" {
		if !dateRe.MatchString(date) || date > now.Add(14*time.Hour).Format("2006-01-02") {
			writeError(w, http.StatusBadRequest, "Invalid date")
			return
		}
		parsed, err := time.Parse("2006-01-02", date)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid date")
			return
		}
		if date < now.Format("2006-01-02") {
			at = parsed.Add(12 * time.Hour)
			countUntil = at.Unix()
		}
	}
	notes, _ := body["notes"].(string)
	if runes := []rune(notes); len(runes) > 500 {
		notes = string(runes[:500])
	}
	shotCount, err := shotCountUntil(h.shotsRepo, task, machineID, countUntil)
	if err != nil {
		internalError(w, err)
		return
	}
	entry, err := h.repo.AddMaintenanceLogEntry(task, notes, machineHostnameFor(h.registry, machineID), shotCount, machineID, at)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (h *Handlers) deleteLog(w http.ResponseWriter, r *http.Request) {
	idParam := r.PathValue("id")
	id, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	deleted, err := h.repo.DeleteMaintenanceLog(id)
	if err != nil {
		internalError(w, err)
		return
	}
	if deleted == 0 {
		writeError(w, http.StatusNotFound, "Not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// customCreate handles POST /api/maintenance/custom — creates a user-defined
// maintenance task. Body: { label: string, threshold_shots?: number, threshold_days?: number }
func (h *Handlers) customCreate(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeJSONBody(w, r)
	if !ok {
		return
	}
	label, _ := body["label"].(string)
	label = strings.TrimSpace(label)
	if label == "" {
		writeError(w, http.StatusBadRequest, "label required")
		return
	}
	if runes := []rune(label); len(runes) > 100 {
		label = string(runes[:100])
	}
	key := slugifyLabel(label)
	if key == "" {
		writeError(w, http.StatusBadRequest, "label produced empty key")
		return
	}
	machineID, ok := h.writeMachineID(w, r)
	if !ok {
		return
	}
	maint, err := h.repo.GetMaintenance(machineID)
	if err != nil {
		internalError(w, err)
		return
	}
	if _, exists := maint[key]; exists {
		writeError(w, http.StatusConflict, "task with this key already exists")
		return
	}
	task := Task{"label": label, "lastDate": nil}
	for _, field := range []string{"threshold_shots", "threshold_days"} {
		v, ok := parseThreshold(field, body[field])
		if !ok {
			writeError(w, http.StatusBadRequest, "Invalid "+field)
			return
		}
		task[field] = v
	}
	if err := h.repo.SaveTask(machineID, key, task); err != nil {
		internalError(w, err)
		return
	}
	maint[key] = task
	stats, err := ComputeMaintenanceStats(h.shotsRepo, h.libRepo, maint, machineID)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// customDelete handles DELETE /api/maintenance/custom/{key}.
func (h *Handlers) customDelete(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if !isCustomTask(key) {
		writeError(w, http.StatusBadRequest, "Invalid custom task key")
		return
	}
	machineID, ok := h.writeMachineID(w, r)
	if !ok {
		return
	}
	if err := h.repo.DeleteCustomTask(machineID, key); err != nil {
		internalError(w, err)
		return
	}
	maint, err := h.repo.GetMaintenance(machineID)
	if err != nil {
		internalError(w, err)
		return
	}
	stats, err := ComputeMaintenanceStats(h.shotsRepo, h.libRepo, maint, machineID)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}
