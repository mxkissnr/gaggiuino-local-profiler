package system

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/auth"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/db"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/ratelimit"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/redact"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

const jsonBodyLimit = 16 * 1024 // 16kb global JSON body limit.

// machineStatusProbeTimeout bounds GET /api/status's ?machineId live
// reachability probe (#464) — short enough that one slow/unreachable
// non-default machine can't make the whole status poll (glp-integration's
// GlpDataCoordinator, every 10s) hang.
const machineStatusProbeTimeout = 5 * time.Second

// Handlers wires Poller + DemoService into net/http handlers (see doc.go for
// the full list of what's in vs. out of scope). token is the same
// *auth.LoadOrCreateToken result cmd/server passes to auth.RequireToken —
// GET /api/token serves it back, and GET /api/status recomputes X-GLP-Token
// validity itself (independent of Ingress) to decide whether to include its
// authenticated-only fields (#803).
type Handlers struct {
	poller *Poller
	demo   *DemoService
	vc     *versionChecker
	token  string
	rl     *ratelimit.KeyedLimiter

	// dataRevs, when set, returns the SSE data-change tracker's epoch and a
	// snapshot of its per-kind revisions for GET /api/status (#1539 slice 2).
	// A func field rather than a direct *sse.DataChanges so internal/system
	// does not import internal/sse; nil leaves the status fields empty.
	dataRevs func() (string, map[string]int64)
}

func NewHandlers(poller *Poller, demo *DemoService, token string) *Handlers {
	return &Handlers{poller: poller, demo: demo, vc: newVersionChecker(), token: token, rl: ratelimit.NewKeyed()}
}

// SetDataRevs wires the SSE data-change tracker's revision snapshot into
// GET /api/status, so a reconnecting client can compare the server's per-kind
// revisions with the ones it last saw and refetch only what it missed. Nil (the
// default) leaves dataEpoch empty and dataRevs an empty object.
func (h *Handlers) SetDataRevs(fn func() (string, map[string]int64)) {
	h.dataRevs = fn
}

// RegisterRoutes registers every route this package owns onto mux.
func (h *Handlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/machine/status", h.machineStatus)
	mux.HandleFunc("GET /api/live/data", h.liveData)
	mux.HandleFunc("GET /api/preheat", h.getPreheat)
	mux.HandleFunc("POST /api/preheat/ready-by", h.postPreheatReadyBy)
	mux.HandleFunc("GET /api/version", h.getVersion)
	mux.HandleFunc("POST /api/demo/seed", h.postDemoSeed)
	mux.HandleFunc("POST /api/demo/end", h.postDemoEnd)
	mux.HandleFunc("GET /api/token", h.getToken)
	mux.HandleFunc("GET /api/status", h.getStatus)

	// The remaining endpoints the embedded frontend / glp-integration call
	// — see switch.go, openapi.go, sync.go.
	mux.HandleFunc("GET /api/switch", h.getSwitch)
	mux.HandleFunc("POST /api/switch/toggle", h.postSwitchToggle)
	mux.HandleFunc("GET /api/openapi.json", h.getOpenAPI)
	mux.HandleFunc("POST /api/sync", h.postSync)
	mux.HandleFunc("POST /api/machines/{id}/new-shot-epoch", h.postNewShotEpoch)
}

// postSync serves POST /api/sync: a 30s-cooldown manual trigger of the
// shot-history pull loop. Responds 200 `{ ok: true }` immediately and runs the
// sync un-awaited (so the response is not blocked on the sync), or 429 with the
// German cooldown message. See sync.go for the pull loop itself and what of the
// sync engine it does and does not implement.
func (h *Handlers) postSync(w http.ResponseWriter, r *http.Request) {
	if !h.poller.tryStartManualSync() {
		writeError(w, http.StatusTooManyRequests, "Bitte 30 Sekunden zwischen manuellen Syncs warten.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	h.poller.goBackground("system: manual sync", func() { h.poller.RunManualSync(h.poller.syncCtx()) })
}

// machineStatus serves GET /api/machine/status: the default machine's latest
// cached live status, polled every 5s by glp-integration's
// machine_coordinator.py. Always 200 — `available: false` (no other fields)
// means no status has been received yet since startup, `stale: true` once the
// cached status is more than 10 seconds old.
// machineStatusResponse is the `{ available: true, stale, ...machineStatus }`
// object: available/stale plus every MachineStatus field flattened into the
// same JSON level (Go's anonymous-embedding promotion acts as the object
// spread).
type machineStatusResponse struct {
	Available bool `json:"available"`
	Stale     bool `json:"stale"`
	MachineStatus
}

func (h *Handlers) machineStatus(w http.ResponseWriter, r *http.Request) {
	snap := h.poller.Runtime().Get()
	if snap.MachineStatus == nil {
		writeJSON(w, http.StatusOK, map[string]any{"available": false})
		return
	}
	staleSec := float64(time.Now().UnixMilli()-snap.MachineStatus.UpdatedAt) / 1000
	writeJSON(w, http.StatusOK, machineStatusResponse{
		Available:     true,
		Stale:         staleSec > 10,
		MachineStatus: *snap.MachineStatus,
	})
}

// liveData serves GET /api/live/data for the ?machineId machine (#2247),
// the default machine without one. A non-default machine's read renews its
// REST watch lease (#2253), so the Live tab's polling fallback keeps it live.
func (h *Handlers) liveData(w http.ResponseWriter, r *http.Request) {
	t, ok := h.targetForRequest(w, r)
	if !ok {
		return
	}
	h.poller.leaseWatch(t)
	writeJSON(w, http.StatusOK, h.poller.buildLiveDataResponseFor(t))
}

// getPreheat serves GET /api/preheat for the ?machineId machine (#2247), the
// default machine without one. Renews the REST watch lease like liveData.
func (h *Handlers) getPreheat(w http.ResponseWriter, r *http.Request) {
	t, ok := h.targetForRequest(w, r)
	if !ok {
		return
	}
	h.poller.leaseWatch(t)
	writeJSON(w, http.StatusOK, h.poller.buildPreheatResponseFor(t))
}

// postPreheatReadyBy serves POST /api/preheat/ready-by (#541) for the
// ?machineId machine (#2247), the default machine without one.
func (h *Handlers) postPreheatReadyBy(w http.ResponseWriter, r *http.Request) {
	t, ok := h.targetForRequest(w, r)
	if !ok {
		return
	}
	body, ok := decodeOptionalJSONBody(w, r)
	if !ok {
		return
	}
	raw, present := body["targetAt"]
	if !present {
		raw = nil
	}
	var targetAt *int64
	if raw != nil {
		n, isNum := raw.(float64)
		if !isNum {
			writeError(w, http.StatusBadRequest, "targetAt must be an epoch-ms number or null")
			return
		}
		v := int64(n)
		targetAt = &v
	}
	if targetAt != nil && readyByExpired(*targetAt, time.Now()) {
		writeError(w, http.StatusBadRequest, "targetAt must not be in the past")
		return
	}
	if targetAt != nil && (!h.poller.ha.Enabled() || t.switchEntity == "") {
		writeError(w, http.StatusBadRequest, "switch_entity nicht konfiguriert")
		return
	}
	h.poller.SetReadyByTarget(t, targetAt)
	writeJSON(w, http.StatusOK, h.poller.buildPreheatResponseFor(t))
}

// getVersion serves GET /api/version.
func (h *Handlers) getVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.vc.CheckForUpdate(r.Context()))
}

// postDemoSeed serves POST /api/demo/seed (#274).
func (h *Handlers) postDemoSeed(w http.ResponseWriter, r *http.Request) {
	empty, err := h.demo.IsEmpty()
	if err != nil {
		internalError(w, err)
		return
	}
	if !empty {
		writeError(w, http.StatusConflict, "Database is not empty")
		return
	}
	if err := h.demo.SeedDemoData(); err != nil {
		log.Printf("system: demo seed error: %v", err)
		internalError(w, err)
		return
	}
	log.Printf("system: demo data seeded")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "isDemo": true})
}

// postDemoEnd serves POST /api/demo/end (#274).
func (h *Handlers) postDemoEnd(w http.ResponseWriter, r *http.Request) {
	if err := h.demo.EndDemo(); err != nil {
		log.Printf("system: demo end error: %v", err)
		internalError(w, err)
		return
	}
	log.Printf("system: demo data removed")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "isDemo": false})
}

// tokenRateLimitDirect is the original 10/min-per-IP cap, still applied to
// non-Ingress (direct-port/LAN) callers — see getToken's doc comment.
//
// tokenRateLimitIngress applies to HA Ingress callers (#901). Every Ingress
// request arrives from the one shared Supervisor address (see
// auth.IsSupervisorIP), so the token:<ip> bucket is shared by every browser
// tab and user of the same HA instance, and each SPA load fetches the token
// once. 10/min was too tight for that; 120/min still bounds a runaway client
// well below the app-wide 600/min backstop (ratelimit.DefaultMax).
const (
	tokenRateLimitDirect  = 10
	tokenRateLimitIngress = 120
)

// getToken serves GET /api/token (#803, #533): the API token to any caller
// that can reach this port, rate-limited per IP (see
// tokenRateLimitDirect/tokenRateLimitIngress above) — unless the
// expose_api_port add-on option has been explicitly turned off for a direct
// (non-Ingress) caller.
//
// This deliberately reverses the older #276 restriction to HA-internal
// callers. Direct-port access (http://<host>:8099) is how the installable PWA
// runs, and it has no other way to obtain a token: the UI has no token input,
// and a token is no longer cached client-side since #524. The trade-off,
// accepted knowingly for a home LAN: anything that can reach this port can
// obtain the token and therefore call every endpoint, so token auth is no
// longer a boundary within the LAN by default — reaching the port at all is
// the boundary. expose_api_port (#803) is the opt-in escape hatch instead:
// default true (identical to the behavior above, so no existing install
// regresses), and only when a user explicitly sets it to false does this
// endpoint start rejecting non-Ingress callers. See auth.RequireToken for why
// this path (like GET /api/status) bypasses the app-wide token-auth middleware
// entirely.
func (h *Handlers) getToken(w http.ResponseWriter, r *http.Request) {
	ip := auth.RemoteIP(r)
	ingress := auth.IsIngressRequest(r)
	limit := tokenRateLimitDirect
	if ingress {
		limit = tokenRateLimitIngress
	}
	if !h.rl.Allow("token:"+ip, limit) {
		writeError(w, http.StatusTooManyRequests, "Rate limit exceeded")
		return
	}
	if !ingress && !isApiPortExposed() {
		writeError(w, http.StatusForbidden, "API token endpoint disabled for direct-port access (expose_api_port=false); use HA Ingress")
		return
	}
	var apiToken any
	if h.token != "" {
		apiToken = h.token
	}
	writeJSON(w, http.StatusOK, map[string]any{"apiToken": apiToken})
}

// getStatus serves GET /api/status (public — no auth required per
// openapi.yaml's `security: []`): glp-integration's config-flow discovery
// probe and every GlpDataCoordinator poll (every 10s) depend on this endpoint
// responding successfully, making it the actual bootstrap dependency.
//
// Sensitive fields (machineUrl/machineHostname/lastSyncError/
// lastMachineError/switchEntity/isDemo) are only included when the request
// carries a valid X-GLP-Token header — checked here independently of the
// middleware, so an HA Ingress request without the header is not treated as
// authenticated.
//
// lastSync/lastSyncError come from the default machine's shot-history pull
// (sync.go — manual, post-brew and scheduled), null until one has run.
//
// #1201, follow-up on PR #1221: GET /api/status's `machines[]` array now
// reports each machine's own reachable/firmwareVersion (buildStatusMachines,
// fed by Poller.MachineStatus), plus its own lastError for authenticated
// callers only (H1 -- the error string can embed the machine's host). The
// flat top-level fields above stay default-machine aliases for backward
// compatibility, and `on` remains populated only for the default machine.
func (h *Handlers) getStatus(w http.ResponseWriter, r *http.Request) {
	registry := h.poller.registry

	shotCount, err := h.demo.shots.Count()
	if err != nil {
		shotCount = 0
	}

	installID, err := db.EnsureInstallID(h.demo.db)
	if err != nil {
		internalError(w, err)
		return
	}

	defaultMachine, err := registry.GetDefaultMachine()
	if err != nil {
		internalError(w, err)
		return
	}
	var defaultHost string
	if defaultMachine != nil {
		defaultHost = defaultMachine.Host
	}
	machineURL, machineHostname := apiURLAndHostnameFor(defaultHost)

	info := h.poller.StatusInfo()
	syncInfo := h.poller.SyncState()
	snap := h.poller.Runtime().Get()
	machineReachable := info.MachineReachable
	lastMachineError := info.LastMachineError

	// machines[].lastError can embed a machine host, so it is gated the same
	// way the top-level sensitive block below is: computed once here so
	// both (and the ?machineId probe gate just below) use the same
	// authentication decision.
	authenticated := auth.IsTokenValid(h.token, r.Header.Get("X-GLP-Token"))

	// #464: ?machineId for a non-default machine live-probes THAT machine
	// (same adapter.GetStatus() call POST /api/machines/:id/test uses)
	// instead of describing the default one. No machineId, or one that
	// resolves back to the default machine, keeps the behavior above
	// unchanged — this endpoint is polled unparameterized by every other
	// caller (glp-integration included).
	//
	// #1626: /api/status answers without a token, but only a caller with the
	// token, or one arriving through HA Ingress, may make it reach out to a
	// machine. Anyone else gets that machine's last polled state instead of
	// a fresh outbound probe.
	probeAllowed := authenticated || auth.IsIngressRequest(r)
	if raw := r.URL.Query().Get("machineId"); raw != "" {
		if id, perr := strconv.ParseInt(raw, 10, 64); perr == nil {
			if requested, rerr := registry.ResolveMachine(&id); rerr == nil && requested != nil && !requested.IsDefault {
				machineHostname = hostnameOnly(requested.Host)
				if probeAllowed {
					machineReachable, lastMachineError = h.probeMachine(r.Context(), requested)
				} else {
					st := h.poller.MachineStatus(requested.ID)
					machineReachable, lastMachineError = st.Reachable, st.LastError
				}
			}
		}
	}

	machinesList, err := registry.ListMachines()
	if err != nil {
		machinesList = nil
	}

	// #1539 slice 2: the SSE tracker's epoch and per-kind revisions, so a client
	// that reconnects (or falls back to polling) can compare them with the ones
	// it last saw and refetch only the kinds that changed. Both stay empty until
	// cmd/server wires SetDataRevs, and a nil hook reports an empty object rather
	// than null.
	dataEpoch := ""
	dataRevs := map[string]int64{}
	if h.dataRevs != nil {
		dataEpoch, dataRevs = h.dataRevs()
		if dataRevs == nil {
			dataRevs = map[string]int64{}
		}
	}

	resp := map[string]any{
		"shotCount":          shotCount,
		"lastSync":           nullableStr(syncInfo.LastSync),
		"machineVersion":     info.CachedMachineVersion,
		"syncInterval":       loadSyncIntervalMinutes(),
		"haConnected":        h.poller.ha.Enabled(),
		"glpVersion":         glpVersion,
		"ordersFeature":      isOrdersEnabled(),
		"exposeApiPort":      isApiPortExposed(),
		"machineReachable":   machineReachable,
		"lastMachineSuccess": info.LastMachineSuccess,
		"machineOn":          snap.MachineOn,
		"machineOnSince":     snap.SwitchOnAt,
		"installId":          installID,
		"dataEpoch":          dataEpoch,
		"dataRevs":           dataRevs,
		"machines":           buildStatusMachines(machinesList, machineReachable, snap.MachineOn, authenticated, h.poller.MachineStatus),
	}
	if devBuild := os.Getenv("GLP_DEV_BUILD"); devBuild != "" {
		resp["devBuild"] = devBuild
		// #1922: the dev-only score-model setting lists these; absent on stable
		// like devBuild, so a stable-build client never sees a score model to pick.
		resp["scoreModels"] = shots.ScoreModelIDs()
	}

	// Sensitive fields only exposed to authenticated callers (H1).
	if authenticated {
		resp["machineUrl"] = machineURL
		resp["machineHostname"] = machineHostname
		resp["lastSyncError"] = nullableStr(syncInfo.LastSyncError)
		resp["lastMachineError"] = lastMachineError
		var switchEntity any
		if entity := h.poller.defaultSwitchEntity(); entity != "" {
			switchEntity = entity
		}
		resp["switchEntity"] = switchEntity
		resp["isDemo"] = h.demo.IsDemoActive()
	}

	writeJSON(w, http.StatusOK, resp)
}

// probeMachine live-probes one machine for GET /api/status?machineId (#464)
// and reports its reachability and redacted error. A GetAdapter failure (e.g.
// an orphaned registry row with an empty/unknown Type from an incomplete
// migration) reports as a probe failure for THIS machine, same as a reachable
// probe that errors out -- never silently falls through to leave
// machineReachable/lastMachineError describing the default machine while
// machineHostname already switched to the requested one (#901 code review).
func (h *Handlers) probeMachine(ctx context.Context, m *machines.Machine) (*bool, *string) {
	adapter, err := h.poller.adapters.GetAdapter(m)
	if errors.Is(err, machines.ErrNoConnection) {
		return nil, nil // neither reachable nor unreachable (#2602)
	}
	if err == nil {
		probeCtx, cancel := context.WithTimeout(ctx, machineStatusProbeTimeout)
		_, err = adapter.GetStatus(probeCtx, m)
		cancel()
	}
	reachable := err == nil
	if reachable {
		return &reachable, nil
	}
	// #1626: the same redaction the poller applies to a recorded machine
	// error.
	msg := redact.Redact(err.Error())
	return &reachable, &msg
}

// ── response/body helpers (see internal/httputil: WriteJSON/WriteError were
// byte-identical copies across every domain package's handlers.go; this
// package's own internalError stays a one-line wrapper so every call site
// below keeps its existing internalError(w, err) shape) ──────────────────

var (
	writeJSON  = httputil.WriteJSON
	writeError = httputil.WriteError
)

func internalError(w http.ResponseWriter, err error) {
	httputil.InternalError(w, "system", err)
}

// nullableStr renders a *string as its value or JSON null — GET /api/status's
// lastSync/lastSyncError, which are null until the first manual sync runs.
func nullableStr(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request) (map[string]any, bool) {
	return httputil.DecodeJSONObject(w, r, jsonBodyLimit)
}

// decodeOptionalJSONBody mirrors internal/orders/handlers.go's own helper of
// the same name: a request body that's allowed to be entirely absent
// (POST /api/preheat/ready-by tolerates no body at all) decodes to {} instead
// of a 400. decodeJSONBody itself is now equally EOF-tolerant
// (httputil.DecodeJSONBody), so this ContentLength==0 short-circuit is no
// longer load-bearing -- kept as a distinct name at this call site for
// readability (it documents that an absent body is expected/fine here), not
// because the behavior differs.
func decodeOptionalJSONBody(w http.ResponseWriter, r *http.Request) (map[string]any, bool) {
	if r.ContentLength == 0 {
		return map[string]any{}, true
	}
	return decodeJSONBody(w, r)
}
