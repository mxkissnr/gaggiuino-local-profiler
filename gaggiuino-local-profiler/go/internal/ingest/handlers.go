package ingest

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/ratelimit"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

const (
	maxBody      = 1 << 20
	maxPerMinute = 60
)

// Handlers serves the open interface: the ingest route itself, authenticated
// by a machine token, and the token routes the machine settings use.
type Handlers struct {
	tokens   tokenStore
	registry *machines.Registry
	shots    *shots.Repository
	limiter  *ratelimit.KeyedLimiter
	onStored func()
}

// NewHandlers wires the routes; onStored runs after a new shot was stored.
func NewHandlers(db *sql.DB, registry *machines.Registry, repo *shots.Repository, onStored func()) *Handlers {
	return &Handlers{tokens: tokenStore{db}, registry: registry, shots: repo, limiter: ratelimit.NewKeyed(), onStored: onStored}
}

// RegisterRoutes registers the open interface. auth.RequireToken lets the
// ingest route (auth.IngestShotsPath) through; its handler checks the token.
func (h *Handlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/ingest/v0/shots", h.postShot)
	mux.HandleFunc("GET /api/machines/{id}/ingest-token", h.getToken)
	mux.HandleFunc("POST /api/machines/{id}/ingest-token", h.createToken)
}

func (h *Handlers) postShot(w http.ResponseWriter, r *http.Request) {
	machineID, enabled, err := h.tokens.machine(r)
	if err != nil {
		httputil.InternalError(w, "ingest", err)
		return
	}
	if machineID == 0 {
		w.Header().Set("WWW-Authenticate", "Bearer")
		httputil.WriteError(w, http.StatusUnauthorized, "Unknown machine token. Send it as the header Authorization: Bearer <token>; it is shown once in GLP under Settings, Machines.")
		return
	}
	if !enabled {
		httputil.WriteError(w, http.StatusForbidden, "This machine is disabled in GLP")
		return
	}
	if !h.limiter.Allow("ingest:"+strconv.FormatInt(machineID, 10), maxPerMinute) {
		w.Header().Set("Retry-After", "60")
		httputil.WriteError(w, http.StatusTooManyRequests, "Too many requests, try again in a minute")
		return
	}
	body, ok := httputil.DecodeJSONBody[json.RawMessage](w, r, maxBody)
	if !ok {
		return
	}
	shot, problems, ignored := parse(body, time.Now())
	if len(problems) > 0 {
		httputil.WriteJSON(w, http.StatusBadRequest, map[string]any{"error": "The shot does not match the format", "problems": problems, "ignored": list(ignored)})
		return
	}
	if r.URL.Query().Get("dryRun") == "1" {
		httputil.WriteJSON(w, http.StatusOK, map[string]any{"status": "valid", "ignored": list(ignored)})
		return
	}
	id, stored, err := h.shots.StoreIngested(machineID, shot.externalID, shot.contentHash, shot.shot)
	if errors.Is(err, shots.ErrIngestIDReused) {
		httputil.WriteJSON(w, http.StatusConflict, map[string]any{
			"error": "shotId was already used for another shot of this machine. Do not send it again; make the id unique, for example by adding the start time or a random number made at boot.",
			"code":  "shot_id_reused", "id": id,
		})
		return
	}
	if err != nil {
		httputil.InternalError(w, "ingest", err)
		return
	}
	if !stored {
		httputil.WriteJSON(w, http.StatusOK, map[string]any{"status": "duplicate", "id": id, "ignored": list(ignored)})
		return
	}
	if h.onStored != nil {
		h.onStored()
	}
	httputil.WriteJSON(w, http.StatusCreated, map[string]any{"status": "stored", "id": id, "ignored": list(ignored)})
}

// list keeps an empty list a list in JSON, never null.
func list(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// otherMachine reads the {id} machine, which must be of type "other"; it
// answers the request itself and returns nil when it is not.
func (h *Handlers) otherMachine(w http.ResponseWriter, r *http.Request) *machines.Machine {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httputil.WriteError(w, http.StatusNotFound, "not found")
		return nil
	}
	m, err := h.registry.GetMachine(id)
	switch {
	case err != nil:
		httputil.InternalError(w, "ingest", err)
	case m == nil:
		httputil.WriteError(w, http.StatusNotFound, "not found")
	case m.Type != machines.TypeOther:
		httputil.WriteError(w, http.StatusBadRequest, "only a machine of type \"other\" has a token")
	default:
		return m
	}
	return nil
}

func (h *Handlers) getToken(w http.ResponseWriter, r *http.Request) {
	m := h.otherMachine(w, r)
	if m == nil {
		return
	}
	at, err := h.tokens.createdAt(m)
	if err != nil {
		httputil.InternalError(w, "ingest", err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"createdAt": at})
}

func (h *Handlers) createToken(w http.ResponseWriter, r *http.Request) {
	m := h.otherMachine(w, r)
	if m == nil {
		return
	}
	token, err := h.tokens.create(m)
	if err != nil {
		httputil.InternalError(w, "ingest", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"token": token})
}
