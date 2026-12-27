package machines

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"time"
)

// profileLiveFetchTimeout bounds every live GetStatus/ListProfiles/GetProfile
// call in this file — matches system/handlers.go's machineStatusProbeTimeout.
// Without it, an unreachable machine (e.g. gaggimate.local's mDNS name not
// resolving) blocks on the OS resolver's own multi-retry timeout (tens of
// seconds, observed hanging past 60s in the wild) before the offline
// local-cache fallback below ever gets a chance to run — turning what's
// supposed to be an instant "stale" response into an apparent total outage.
// A guardVar (registry.go), not a const, so a test can shrink it to
// milliseconds — the atomic wrapper keeps a concurrent reassignment
// race-free under -race. Production value: 5s.
var profileLiveFetchTimeout = newGuardVar[time.Duration](5 * time.Second)

// profileLiveWriteTimeout bounds every live SelectProfile/CreateProfile/
// UpdateProfile/DeleteProfile call in this file — and, via its own local copy,
// the background sweep in system/profile_sync.go. A var, not a const, so a test
// can shrink it. A write gets twice the read budget: pushing a full profile
// body to a busy machine can legitimately take longer than a status fetch.
var profileLiveWriteTimeout = 10 * time.Second

// This file is the "Machine profiles" section
// (GET /api/machine/profiles, POST /api/machine/profile/set,
// GET/POST/PUT/DELETE /api/machine/profile[/{id}]).
//
// 2026-09-09 offline-editor rework: every write (create/update/delete) now
// lands in ProfilesRepository FIRST — a local SQLite table, so it can never
// fail just because the machine is unreachable — then attempts a live push
// opportunistically. On push failure the row stays dirty/pending_* and the
// HTTP response is still 200 (with syncStatus reflecting that), not the old
// hard 502; only a genuine validation error (400) or unsupported-capability
// error (501) is still a real failure. getMachineProfile also gained an
// offline fallback it never had before (see its own comment below —
// opening the editor for an existing profile was completely broken
// offline, not just saving).
//
// setMachineProfile (select the machine's active profile) is deliberately
// NOT changed — it switches what the physical machine is brewing with
// right now, which has no meaningful offline/local-first equivalent.

func (h *Handlers) registerProfileRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/machine/profiles", h.listMachineProfiles)
	mux.HandleFunc("POST /api/machine/profile/set", h.setMachineProfile)
	mux.HandleFunc("GET /api/machine/profile/{id}", h.getMachineProfile)
	mux.HandleFunc("POST /api/machine/profile", h.createMachineProfile)
	mux.HandleFunc("PUT /api/machine/profile/{id}", h.updateMachineProfile)
	mux.HandleFunc("DELETE /api/machine/profile/{id}", h.deleteMachineProfile)
}

func (h *Handlers) listMachineProfiles(w http.ResponseWriter, r *http.Request) {
	machineID, valid := queryMachineID(r)
	machine, adapter, ok := h.resolveWithAdapter(w, r, machineID, valid)
	if !ok {
		return
	}

	var currentID *int
	var currentName *string

	respond := func(rows []ProfileRow, stale bool) {
		options := make([]string, len(rows))
		optionsRaw := make([]map[string]any, len(rows))
		for i, row := range rows {
			options[i] = row.Name
			optionsRaw[i] = map[string]any{
				"id": row.PublicID(), "name": row.Name, "utility": row.Utility,
				"syncStatus": row.SyncStatus,
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"available":  len(rows) > 0,
			"stale":      stale,
			"current":    nullOr(currentName),
			"currentId":  nullOrInt(currentID),
			"options":    options,
			"optionsRaw": optionsRaw,
		})
	}

	// #1572: when the poller already knows this machine is unreachable, serve
	// the local cache right away — same shape as the post-failure fallback
	// below (cached rows, stale: true, no current profile) — instead of paying
	// the live GetStatus/ListProfiles timeouts. Reachable or unknown machines
	// fall through to the live path unchanged.
	if h.machineKnownOffline(machine.ID) {
		cached, err := h.profilesRepo.ListByMachine(machine.ID)
		if err != nil {
			internalError(w, err)
			return
		}
		respond(cached, true)
		return
	}

	liveCtx, cancel := context.WithTimeout(r.Context(), profileLiveFetchTimeout.get())
	defer cancel()

	status, err := adapter.GetStatus(liveCtx, machine)
	if err == nil {
		currentID, currentName = status.ProfileID, status.ProfileName
	} // machine unreachable — profile list can still come from the local cache, current stays nil

	raw, err := adapter.ListProfiles(liveCtx, machine)
	if err != nil {
		slog.Warn("listing machine profiles failed", "machineId", machine.ID, "err", err)
		cached, lerr := h.profilesRepo.ListByMachine(machine.ID)
		if lerr != nil {
			internalError(w, lerr)
			return
		}
		respond(cached, true)
		return
	}
	// Reconcile: every profile the machine currently reports gets a local
	// row (summary only — ListProfiles never carries the full body, see
	// UpsertListSummary's own doc comment for why `data` isn't touched here).
	remoteIDs := make([]string, len(raw))
	for i, p := range raw {
		if err := h.profilesRepo.UpsertListSummary(machine.ID, p.ID, p.Name, p.Utility); err != nil {
			slog.Warn("reconciling local profile list failed", "machineId", machine.ID, "profileId", p.ID, "err", err)
		}
		remoteIDs[i] = p.ID
	}
	if len(raw) == 0 {
		// #1610: a machine always has at least one profile, so an empty list is
		// far more likely a broken or truncated answer than a real state. Pruning
		// on it would delete every synced local row on one malformed response.
		slog.Warn("skipping stale-profile prune for an empty machine profile list", "machineId", machine.ID)
	} else if err := h.profilesRepo.PruneStaleSynced(machine.ID, remoteIDs); err != nil {
		slog.Warn("pruning stale local profiles failed", "machineId", machine.ID, "err", err)
	}
	if len(raw) > 0 {
		// #2162: store the full body of every summary-only row in the
		// background, so the editor can open it later with the machine off.
		h.startProfilePrefetch(machine, adapter)
	}
	cached, err := h.profilesRepo.ListByMachine(machine.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	respond(cached, len(raw) == 0)
}

func nullOrInt(n *int) any {
	if n == nil {
		return nil
	}
	return *n
}

func (h *Handlers) setMachineProfile(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Option    *string         `json:"option"`
		IDRaw     json.RawMessage `json:"id"`
		MachineID *int64          `json:"machineId"`
	}
	if !decodeJSONBody(w, r, &body) {
		return
	}
	if body.Option == nil && body.IDRaw == nil {
		writeError(w, http.StatusBadRequest, "option or id required")
		return
	}
	machine, adapter, ok := h.resolveWithAdapter(w, r, body.MachineID, true)
	if !ok {
		return
	}

	var profileID string
	if body.IDRaw != nil {
		profileID = jsonRawToProfileID(body.IDRaw)
	} else {
		rows, err := h.profilesRepo.ListByMachine(machine.ID)
		if err != nil {
			internalError(w, err)
			return
		}
		if len(rows) == 0 {
			fetched, err := adapter.ListProfiles(r.Context(), machine)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			for _, p := range fetched {
				_ = h.profilesRepo.UpsertListSummary(machine.ID, p.ID, p.Name, p.Utility)
			}
			rows, err = h.profilesRepo.ListByMachine(machine.ID)
			if err != nil {
				internalError(w, err)
				return
			}
		}
		var match *ProfileRow
		for i := range rows {
			if rows[i].Name == *body.Option {
				match = &rows[i]
				break
			}
		}
		if match == nil {
			writeError(w, http.StatusNotFound, "Profile not found: "+*body.Option)
			return
		}
		profileID = match.PublicID()
	}

	if _, isLocal := parseLocalPlaceholder(profileID); isLocal {
		writeError(w, http.StatusConflict, "profile has not synced to the machine yet")
		return
	}
	selectCtx, cancel := context.WithTimeout(r.Context(), profileLiveWriteTimeout)
	err := adapter.SelectProfile(selectCtx, machine, profileID)
	cancel()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "profileId": profileID})
}

// getMachineProfile: previously hard-502'd on any adapter error with no
// fallback whatsoever — opening the editor for an existing profile was
// completely broken while the machine was unreachable, not just saving one.
// Now falls back to the local row's stored body. #2162: a known-offline
// machine is answered from the local copy at once, and only a full local body
// is served; a missing or summary-only copy is a 503.
func (h *Handlers) getMachineProfile(w http.ResponseWriter, r *http.Request) {
	id := pathIDStr(r)
	if id == "" {
		writeError(w, http.StatusBadGateway, "invalid profile id")
		return
	}
	machineID, valid := queryMachineID(r)
	machine, adapter, ok := h.resolveWithAdapter(w, r, machineID, valid)
	if !ok {
		return
	}

	if _, isLocal := parseLocalPlaceholder(id); isLocal {
		// A profile that's never synced to the machine only exists locally
		// — there's nothing to fetch live for it at all.
		row, err := h.profilesRepo.Get(machine.ID, id)
		if err != nil {
			internalError(w, err)
			return
		}
		if row == nil {
			writeError(w, http.StatusNotFound, "profile not found")
			return
		}
		writeRawProfile(w, row.Data)
		return
	}

	// #2162: the poller already knows the machine is off; answer from the
	// local copy without paying the live-fetch timeout (same shortcut as
	// listMachineProfiles, #1572).
	if h.machineKnownOffline(machine.ID) {
		h.writeLocalProfileCopy(w, machine.ID, id)
		return
	}

	liveCtx, cancel := context.WithTimeout(r.Context(), profileLiveFetchTimeout.get())
	defer cancel()
	// #2632: a machine does not answer a request for a profile it does not have,
	// which looks like an offline machine after the full timeout. The list
	// tells the two apart, and is only asked for an id GLP does not know.
	row, err := h.profilesRepo.Get(machine.ID, id)
	if err != nil {
		internalError(w, err)
		return
	}
	if row == nil {
		listed, err := adapter.ListProfiles(liveCtx, machine)
		if err == nil && len(listed) > 0 && !slices.ContainsFunc(listed, func(p ProfileSummary) bool { return p.ID == id }) {
			writeError(w, http.StatusNotFound, "profile not found")
			return
		}
	}
	profile, err := adapter.GetProfile(liveCtx, machine, id)
	if err != nil {
		slog.Warn("fetching machine profile failed, falling back to local copy", "machineId", machine.ID, "profileId", id, "err", err)
		h.writeLocalProfileCopy(w, machine.ID, id)
		return
	}
	if name := profileName(machine.Type, profile); name != "" {
		var flags struct {
			Utility bool `json:"utility"`
		}
		_ = json.Unmarshal(profile, &flags)
		if err := h.profilesRepo.UpsertSynced(machine.ID, id, name, profile, flags.Utility); err != nil {
			slog.Warn("caching fetched profile locally failed", "machineId", machine.ID, "profileId", id, "err", err)
		}
	}
	writeRawProfile(w, profile)
}

func writeRawProfile(w http.ResponseWriter, body json.RawMessage) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(body)
}

// profileNotStoredMessage is the 503 answer of GET /api/machine/profile/{id}
// when the machine cannot be asked and GLP holds no full copy (#2162).
const profileNotStoredMessage = "the machine is offline and this profile is not stored locally yet"

// writeLocalProfileCopy answers GET /api/machine/profile/{id} from the local
// row when the machine cannot be asked (#2162). Only a full body is served: a
// missing row or a list-summary row (UpsertListSummary's {} placeholder) is a
// 503, never a 200 {} that would open an empty editor.
func (h *Handlers) writeLocalProfileCopy(w http.ResponseWriter, machineID int64, id string) {
	row, err := h.profilesRepo.Get(machineID, id)
	if err != nil {
		internalError(w, err)
		return
	}
	if row == nil || !hasFullProfileBody(row.Data) {
		writeError(w, http.StatusServiceUnavailable, profileNotStoredMessage)
		return
	}
	writeRawProfile(w, row.Data)
}

// hasFullProfileBody reports whether raw is a complete profile rather than a
// list-summary placeholder: a JSON object with a "phases" array. Both machine
// types' profile bodies carry one; an empty array still counts as a profile.
func hasFullProfileBody(raw json.RawMessage) bool {
	var body struct {
		Phases json.RawMessage `json:"phases"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || len(body.Phases) == 0 {
		return false
	}
	var phases []json.RawMessage
	return json.Unmarshal(body.Phases, &phases) == nil && phases != nil
}

// startProfilePrefetch runs prefetchProfileBodies in the background after a
// successful live list reconcile (#2162): at most one run per machine at a
// time, and the list response never waits for it.
func (h *Handlers) startProfilePrefetch(machine *Machine, adapter Adapter) {
	if _, running := h.profilePrefetching.LoadOrStore(machine.ID, struct{}{}); running {
		return
	}
	h.profilePrefetchWG.Add(1)
	go func() {
		defer h.profilePrefetchWG.Done()
		defer h.profilePrefetching.Delete(machine.ID)
		h.prefetchProfileBodies(machine, adapter)
	}()
}

// prefetchProfileBodies fetches and stores the full body of every synced row
// that still holds only the list summary, so the editor can open the profile
// later while the machine is off (#2162). One profile at a time (GaggiMate
// serves one WebSocket request at a time), each bounded by
// profileLiveFetchTimeout. The first failed fetch ends the run: the machine is
// gone again, and the next list reconcile tries again. Local edits
// (dirty/pending_*), local placeholders and rows with a full body are
// skipped, and FillProfileBody writes only if the row did not change
// meanwhile.
func (h *Handlers) prefetchProfileBodies(machine *Machine, adapter Adapter) {
	rows, err := h.profilesRepo.ListByMachine(machine.ID)
	if err != nil {
		slog.Warn("listing local profiles for the body prefetch failed", "machineId", machine.ID, "err", err)
		return
	}
	for _, row := range rows {
		if row.SyncStatus != ProfileSyncSynced || row.RemoteID == nil || hasFullProfileBody(row.Data) {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), profileLiveFetchTimeout.get())
		body, err := adapter.GetProfile(ctx, machine, *row.RemoteID)
		cancel()
		if err != nil {
			slog.Warn("prefetching machine profile failed, stopping", "machineId", machine.ID, "profileId", *row.RemoteID, "err", err)
			return
		}
		if !hasFullProfileBody(body) {
			continue
		}
		if _, err := h.profilesRepo.FillProfileBody(row.LocalID, row.Data, body); err != nil {
			slog.Warn("storing prefetched machine profile failed", "machineId", machine.ID, "profileId", *row.RemoteID, "err", err)
		}
	}
}

// profileName extracts the display name out of a raw profile body —
// GaggiMate uses "label", Gaggiuino uses "name".
func profileName(machineType string, raw json.RawMessage) string {
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		return ""
	}
	key := "name"
	if machineType == "gaggimate" {
		key = "label"
	}
	name, _ := body[key].(string)
	return name
}

// notifyProfileSaved runs the onProfileSaved hook (if wired) after a profile
// create or update has fully succeeded. It is synchronous and best-effort by
// design: the hook is a single achievements DB pass, and its outcome must
// never change the response the save already earned.
func (h *Handlers) notifyProfileSaved(action string) {
	if h.onProfileSaved != nil {
		h.onProfileSaved(action)
	}
}

func (h *Handlers) createMachineProfile(w http.ResponseWriter, r *http.Request) {
	rawBody, ok := readRawJSONBody(w, r)
	if !ok {
		return
	}
	machineID, rawBody := takeMachineID(rawBody)
	machine, adapter, ok := h.resolveWithAdapter(w, r, machineID, true)
	if !ok {
		return
	}
	if !requireProfileEditSupport(w, adapter, machine) {
		return
	}

	// Serialize the local write + live push against the background sweep
	// (system.Poller.PushDirtyProfiles): both take the same per-machine lock
	// from the repository, so a sweep can't push this same pending row (and
	// leave a duplicate on the machine) while this handler is mid-flight.
	mu := h.profilesRepo.MachineLock(machine.ID)
	mu.Lock()
	defer mu.Unlock()

	if machine.Type == "gaggimate" {
		if err := validateGaggiMateProfileBody(rawBody); err != nil {
			writeError(w, http.StatusBadRequest, "invalid profile: "+err.Error())
			return
		}
		name := profileName("gaggimate", rawBody)
		row, err := h.profilesRepo.UpsertDirty(machine.ID, nil, nil, name, rawBody)
		if err != nil {
			internalError(w, err)
			return
		}
		createCtx, cancel := context.WithTimeout(r.Context(), profileLiveWriteTimeout)
		created, err := adapter.CreateProfile(createCtx, machine, ProfileInput{RawBody: rawBody})
		cancel()
		if err != nil {
			slog.Warn("creating machine profile failed, saved locally instead", "machineId", machine.ID, "err", err)
			if merr := h.profilesRepo.MarkSyncError(row.LocalID, err.Error()); merr != nil {
				slog.Warn("recording profile sync error also failed", "localId", row.LocalID, "err", merr)
			}
			writeJSON(w, http.StatusOK, map[string]any{"id": row.PublicID(), "name": row.Name, "utility": false, "syncStatus": row.SyncStatus})
			return
		}
		if err := h.profilesRepo.ReplaceRemoteID(row.LocalID, row.UpdatedAt, created.ID, created.Name); err != nil {
			internalError(w, err)
			return
		}
		h.notifyProfileSaved("create")
		writeJSON(w, http.StatusOK, map[string]any{"id": created.ID, "name": created.Name, "utility": created.Utility, "syncStatus": ProfileSyncSynced})
		return
	}

	var in ProfileInput
	if err := json.Unmarshal(rawBody, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "invalid profile: "+err.Error())
		return
	}
	row, err := h.profilesRepo.UpsertDirty(machine.ID, nil, nil, in.Name, rawBody)
	if err != nil {
		internalError(w, err)
		return
	}
	createCtx, cancel := context.WithTimeout(r.Context(), profileLiveWriteTimeout)
	created, err := adapter.CreateProfile(createCtx, machine, in)
	cancel()
	if err != nil {
		slog.Warn("creating machine profile failed, saved locally instead", "machineId", machine.ID, "err", err)
		if merr := h.profilesRepo.MarkSyncError(row.LocalID, err.Error()); merr != nil {
			slog.Warn("recording profile sync error also failed", "localId", row.LocalID, "err", merr)
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": row.PublicID(), "name": row.Name, "utility": false, "syncStatus": row.SyncStatus})
		return
	}
	if err := h.profilesRepo.ReplaceRemoteID(row.LocalID, row.UpdatedAt, created.ID, created.Name); err != nil {
		internalError(w, err)
		return
	}
	h.notifyProfileSaved("create")
	writeJSON(w, http.StatusOK, map[string]any{"id": created.ID, "name": created.Name, "utility": created.Utility, "syncStatus": ProfileSyncSynced})
}

func (h *Handlers) updateMachineProfile(w http.ResponseWriter, r *http.Request) {
	rawBody, ok := readRawJSONBody(w, r)
	if !ok {
		return
	}
	machineID, rawBody := takeMachineID(rawBody)
	machine, adapter, ok := h.resolveWithAdapter(w, r, machineID, true)
	if !ok {
		return
	}
	if !requireProfileEditSupport(w, adapter, machine) {
		return
	}

	// Same per-machine lock as createMachineProfile (and the sweep) — see its
	// comment for why the handlers and PushDirtyProfiles must share it.
	mu := h.profilesRepo.MachineLock(machine.ID)
	mu.Lock()
	defer mu.Unlock()

	pathID := pathIDStr(r)
	existing, err := h.profilesRepo.Get(machine.ID, pathID)
	if err != nil {
		internalError(w, err)
		return
	}
	var localID *int64
	var remoteID *string
	if existing != nil {
		localID = &existing.LocalID
		remoteID = existing.RemoteID
	} else if _, isLocal := parseLocalPlaceholder(pathID); isLocal {
		// local:<n> placeholder not found in our DB → the profile never existed;
		// return 404 rather than silently creating an unrelated pending_create row.
		writeError(w, http.StatusNotFound, "profile not found")
		return
	} else {
		// pathID is a real machine-assigned remote id that was never locally
		// cached (e.g. it existed before the offline-editor feature shipped)
		// — without this, UpsertDirty below sees remoteID == nil and treats
		// this as a brand-new profile (pending_create), so the next sync
		// creates a duplicate on the machine instead of updating this one.
		remoteIDVal := pathID
		remoteID = &remoteIDVal
	}

	if machine.Type == "gaggimate" {
		if err := validateGaggiMateProfileBody(rawBody); err != nil {
			writeError(w, http.StatusBadRequest, "invalid profile: "+err.Error())
			return
		}
		name := profileName("gaggimate", rawBody)
		row, err := h.profilesRepo.UpsertDirty(machine.ID, localID, remoteID, name, rawBody)
		if err != nil {
			internalError(w, err)
			return
		}
		if row.RemoteID == nil {
			// Never made it to the machine yet — nothing to PUT; the next
			// sync sweep will CreateProfile it instead once reachable.
			writeJSON(w, http.StatusOK, map[string]any{"id": row.PublicID(), "name": row.Name, "utility": false, "syncStatus": row.SyncStatus})
			return
		}
		// Inject the id into the body when the client omitted it — without
		// one GaggiMate's save creates a duplicate instead of updating.
		pushBody := InjectIDIfAbsent(rawBody, *row.RemoteID)
		updateCtx, cancel := context.WithTimeout(r.Context(), profileLiveWriteTimeout)
		updated, err := adapter.UpdateProfile(updateCtx, machine, ProfileInput{RawBody: pushBody})
		cancel()
		if err != nil {
			slog.Warn("updating machine profile failed, saved locally instead", "machineId", machine.ID, "profileId", *row.RemoteID, "err", err)
			if merr := h.profilesRepo.MarkSyncError(row.LocalID, err.Error()); merr != nil {
				slog.Warn("recording profile sync error also failed", "localId", row.LocalID, "err", merr)
			}
			writeJSON(w, http.StatusOK, map[string]any{"id": row.PublicID(), "name": row.Name, "utility": false, "syncStatus": row.SyncStatus})
			return
		}
		if err := h.profilesRepo.MarkSynced(row.LocalID, row.UpdatedAt); err != nil {
			internalError(w, err)
			return
		}
		h.notifyProfileSaved("update")
		writeJSON(w, http.StatusOK, map[string]any{"id": updated.ID, "name": updated.Name, "utility": updated.Utility, "syncStatus": ProfileSyncSynced})
		return
	}

	// Gaggiuino: if this is still a local:N placeholder (pending_create, never
	// pushed to the machine), validate and save locally — the sync sweep will
	// create it on the remote side later. pathID64 would fail on "local:N".
	if _, isLocal := parseLocalPlaceholder(pathID); isLocal {
		var in ProfileInput
		if err := json.Unmarshal(rawBody, &in); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		if err := in.Validate(); err != nil {
			writeError(w, http.StatusBadRequest, "invalid profile: "+err.Error())
			return
		}
		row, err := h.profilesRepo.UpsertDirty(machine.ID, localID, remoteID, in.Name, rawBody)
		if err != nil {
			internalError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": row.PublicID(), "name": row.Name, "utility": false, "syncStatus": row.SyncStatus})
		return
	}

	// Gaggiuino: numeric path ID used as the canonical profile ID.
	numericID, ok := pathID64(r)
	if !ok {
		writeError(w, http.StatusBadGateway, "invalid profile id")
		return
	}
	var in ProfileInput
	if err := json.Unmarshal(rawBody, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	in.ID = &numericID
	if err := in.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, "invalid profile: "+err.Error())
		return
	}
	row, err := h.profilesRepo.UpsertDirty(machine.ID, localID, remoteID, in.Name, rawBody)
	if err != nil {
		internalError(w, err)
		return
	}
	updateCtx, cancel := context.WithTimeout(r.Context(), profileLiveWriteTimeout)
	updated, err := adapter.UpdateProfile(updateCtx, machine, in)
	cancel()
	if err != nil {
		slog.Warn("updating machine profile failed, saved locally instead", "machineId", machine.ID, "profileId", numericID, "err", err)
		if merr := h.profilesRepo.MarkSyncError(row.LocalID, err.Error()); merr != nil {
			slog.Warn("recording profile sync error also failed", "localId", row.LocalID, "err", merr)
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": row.PublicID(), "name": row.Name, "utility": false, "syncStatus": row.SyncStatus})
		return
	}
	if err := h.profilesRepo.MarkSynced(row.LocalID, row.UpdatedAt); err != nil {
		internalError(w, err)
		return
	}
	h.notifyProfileSaved("update")
	writeJSON(w, http.StatusOK, map[string]any{"id": updated.ID, "name": updated.Name, "utility": updated.Utility, "syncStatus": ProfileSyncSynced})
}

func (h *Handlers) deleteMachineProfile(w http.ResponseWriter, r *http.Request) {
	id := pathIDStr(r)
	if id == "" {
		writeError(w, http.StatusBadGateway, "invalid profile id")
		return
	}
	// Best-effort, non-failing body read: a body-less DELETE (or one with a
	// malformed body) is common and must not itself error out.
	var body struct {
		MachineID *int64 `json:"machineId"`
	}
	if raw, err := io.ReadAll(io.LimitReader(r.Body, jsonBodyLimit)); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &body)
	}
	machineID := body.MachineID
	valid := true
	if machineID == nil {
		machineID, valid = queryMachineID(r)
	}
	machine, adapter, ok := h.resolveWithAdapter(w, r, machineID, valid)
	if !ok {
		return
	}
	if !requireProfileEditSupport(w, adapter, machine) {
		return
	}

	// Same per-machine lock as createMachineProfile (and the sweep) — see its
	// comment for why the handlers and PushDirtyProfiles must share it.
	mu := h.profilesRepo.MachineLock(machine.ID)
	mu.Lock()
	defer mu.Unlock()

	row, err := h.profilesRepo.Get(machine.ID, id)
	if err != nil {
		internalError(w, err)
		return
	}
	if row == nil {
		writeError(w, http.StatusNotFound, "profile not found")
		return
	}
	wasRemoteID := row.RemoteID
	if err := h.profilesRepo.MarkPendingDelete(machine.ID, id); err != nil {
		internalError(w, err)
		return
	}
	if wasRemoteID == nil {
		// Never synced — MarkPendingDelete already hard-deleted the local
		// row, nothing to push remotely.
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "syncStatus": "deleted"})
		return
	}
	deleteCtx, cancel := context.WithTimeout(r.Context(), profileLiveWriteTimeout)
	remaining, err := adapter.DeleteProfile(deleteCtx, machine, *wasRemoteID)
	cancel()
	if err != nil {
		slog.Warn("deleting machine profile failed, queued for later", "machineId", machine.ID, "profileId", *wasRemoteID, "err", err)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "syncStatus": ProfileSyncPendingDelete})
		return
	}
	if err := h.profilesRepo.HardDelete(row.LocalID); err != nil {
		internalError(w, err)
		return
	}
	for _, p := range remaining {
		_ = h.profilesRepo.UpsertListSummary(machine.ID, p.ID, p.Name, p.Utility)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "remaining": remaining, "syncStatus": "deleted"})
}
