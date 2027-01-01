package machines

import (
	"errors"
	"net/http"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/auth"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
)

// This file is the machine-registry CRUD + probe endpoints (#317). A save
// does not start a catch-up shot-history sync (#729/#731); the poller's
// regular sync picks up a new or changed machine.

func (h *Handlers) registerRegistryRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/machines", h.listMachines)
	mux.HandleFunc("POST /api/machines", h.createMachine)
	mux.HandleFunc("PUT /api/machines/{id}", h.updateMachine)
	mux.HandleFunc("DELETE /api/machines/{id}", h.deleteMachine)
	mux.HandleFunc("GET /api/machines/{id}/delete-preview", h.deleteMachinePreview)
	mux.HandleFunc("POST /api/machines/{id}/default", h.setDefaultMachine)
	mux.HandleFunc("POST /api/machines/{id}/test", h.testMachine)
}

// writeValidationError answers a rejected machine save with 400 and, for a
// rule the form shows at a field, its code (#2279). Shared with the bean
// form's saves (#2277).
var writeValidationError = httputil.WriteValidationError

func (h *Handlers) listMachines(w http.ResponseWriter, r *http.Request) {
	if err := h.registry.EnsureDefaultMachine(); err != nil {
		internalError(w, err)
		return
	}
	list, err := h.registry.ListMachines()
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// createMachine serves POST /api/machines — a thin wrapper around
// CreateMachineChecked (create.go), the validate/SSRF-check/create
// sequence.
func (h *Handlers) createMachine(w http.ResponseWriter, r *http.Request) {
	var in MachineInput
	if !decodeJSONBody(w, r, &in) {
		return
	}
	if !switchEntityChangeAllowed(w, r, nil, in.SwitchEntity) {
		return
	}
	machine, err := CreateMachineChecked(r.Context(), h.registry, in)
	if err != nil {
		var verr *ValidationError
		if errors.As(err, &verr) {
			writeValidationError(w, verr)
			return
		}
		internalError(w, err)
		return
	}
	h.registry.LogRegistrySnapshot()
	writeJSON(w, http.StatusOK, machine)
}

// updateMachine serves PUT /api/machines/{id}.
//
// #901 code review flagged this handler's up-front GetMachine as a
// "redundant" duplicate of the GetMachine Registry.UpdateMachine already
// does internally, suggesting it be dropped and 404 left to
// UpdateMachine's own not-found return. It is kept deliberately: the
// existence check must run first so an unknown id 404s even when the
// request body also fails validation — 404 always wins over 400 for a bad
// id + bad body. Registry.UpdateMachine's own internal GetMachine
// (registry.go) can't cover that ordering — it only runs after this handler
// has already decoded and validated the body — so dropping this check
// would flip that combination's response from 404 to 400, a real behavior
// change despite the duplicate-looking query. The "redundant" DB round
// trip is a single indexed lookup by primary key, not a meaningful cost.
func (h *Handlers) updateMachine(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID64(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	existing, err := h.registry.GetMachine(id)
	if err != nil {
		internalError(w, err)
		return
	}
	if existing == nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}

	var in MachineInput
	if !decodeJSONBody(w, r, &in) {
		return
	}
	if !switchEntityChangeAllowed(w, r, existing.SwitchEntity, in.SwitchEntity) {
		return
	}
	machine, found, err := UpdateMachineChecked(r.Context(), h.registry, id, in, h.disconnectLiveForHost)
	if err != nil {
		var verr *ValidationError
		if errors.As(err, &verr) {
			writeValidationError(w, verr)
			return
		}
		internalError(w, err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	h.registry.LogRegistrySnapshot()
	writeJSON(w, http.StatusOK, machine)
}

// switchEntityChangeAllowed answers 403 and returns false when next would
// change the machine's switch entity and the request is not an owner request
// (auth.IsOwnerRequest): the entity decides what GLP switches in Home
// Assistant. Sending the current value back, as the form does, is no change.
func switchEntityChangeAllowed(w http.ResponseWriter, r *http.Request, current, next *string) bool {
	if next == nil || auth.IsOwnerRequest(r) {
		return true
	}
	stored := ""
	if current != nil {
		stored = *current
	}
	if *next == stored {
		return true
	}
	writeError(w, http.StatusForbidden, "The switch entity can only be changed when GLP is opened in Home Assistant")
	return false
}

func (h *Handlers) deleteMachine(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID64(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	deleted, err := h.registry.DeleteMachine(id, h.disconnectLiveForHost)
	if err != nil {
		if !writeDeleteGuardError(w, err) {
			internalError(w, err)
		}
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	h.registry.LogRegistrySnapshot()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// deleteMachinePreview serves GET /api/machines/{id}/delete-preview: the
// counts the delete confirmation names (#2316), or the same 400 the delete
// itself would answer.
func (h *Handlers) deleteMachinePreview(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID64(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	counts, err := h.registry.DeletePreview(id)
	if err != nil {
		if !writeDeleteGuardError(w, err) {
			internalError(w, err)
		}
		return
	}
	if counts == nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	writeJSON(w, http.StatusOK, counts)
}

// writeDeleteGuardError answers a refused machine delete with 400 and a code
// the frontend turns into its own text (#2316); false for any other error.
func writeDeleteGuardError(w http.ResponseWriter, err error) bool {
	code := ""
	switch {
	case errors.Is(err, ErrCannotDeleteDefault):
		code = "default_machine"
	case errors.Is(err, ErrCannotDeleteLastMachine):
		code = "last_machine"
	default:
		return false
	}
	writeValidationError(w, &ValidationError{Message: err.Error(), Code: code})
	return true
}

func (h *Handlers) setDefaultMachine(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID64(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	previous, err := h.registry.GetDefaultMachine()
	if err != nil {
		internalError(w, err)
		return
	}
	machine, err := h.registry.SetDefaultMachine(id)
	if err != nil {
		internalError(w, err)
		return
	}
	if machine == nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	// #1543: notify the poller only on an actual change, so re-selecting the
	// current default never restarts an in-progress preheat session.
	if h.onDefaultChanged != nil && (previous == nil || previous.ID != machine.ID) {
		h.onDefaultChanged()
	}
	h.registry.LogRegistrySnapshot()
	writeJSON(w, http.StatusOK, machine)
}

func (h *Handlers) testMachine(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID64(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	machine, err := h.registry.GetMachine(id)
	if err != nil {
		internalError(w, err)
		return
	}
	if machine == nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	adapter, err := h.GetAdapter(machine)
	if err != nil {
		writeAdapterError(w, err)
		return
	}
	status, err := adapter.GetStatus(r.Context(), machine)
	if err != nil {
		body := map[string]any{"ok": true, "reachable": false, "error": err.Error()}
		if code := connectionErrorCode(err); code != "" {
			body["code"] = code
		}
		writeJSON(w, http.StatusOK, body)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "reachable": true, "status": status})
}
