package shots

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/auth"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/img"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/jsnum"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/ratelimit"
)

// This file is the shots HTTP router, built on Go 1.22+'s
// method-and-wildcard-pattern http.ServeMux (see RegisterRoutes).
//
// One binding requirement is worth spelling out: POST /api/shots/{id}/annotate
// validates the body *before* parsing the id, so a malformed body on an
// invalid-id request gets the validation 400, not the "Invalid shot ID" 400.
// annotate() below preserves that order even though the mux has already routed
// the request by then.
const jsonBodyLimit = 16 * 1024 // limit for JSON request bodies; the shots routes never override the global 16kb default.

// Handlers wires Service (+ its Repository, for the defaults/blocklist
// calls that don't go through Service) into net/http handlers.
type Handlers struct {
	service  *Service
	repo     *Repository
	imageDir string
	card     cardDeps
	rl       *ratelimit.KeyedLimiter
}

// cardRateLimitPerMin is the dedicated per-IP ceiling for
// GET /api/shots/{id}/card (#999, security audit #977 round 3 finding 3.2).
// The share-card render drives an SVG→PNG pass through the resvg-wasm pool
// — a measured concurrency hot-spot (#977's c=10 card-render regression) —
// so it gets its own feature limiter on top of the app-wide 600/min backstop.
// 600 renders/min from one socket is a cheap local DoS; 30/min covers any
// legitimate share/preview burst.
//
// A var, not a const, purely so the card-render benchmarks
// (card_perf_test.go) can raise it past their request volume without a real
// 60s wait — the same pattern as internal/debug's importDBMaxBytes.
var cardRateLimitPerMin = 30

// imageRateLimitPerMin is the dedicated per-IP ceiling for
// POST /api/shots/{id}/image (#1056). Every upload runs a full decode,
// downscale, re-encode and thumbnail pass (img.Save -> img.Optimize) on up
// to img.MaxBytes — the most CPU-expensive authenticated route in the app
// without a feature limit before this. Set to the same ceiling as
// cardRateLimitPerMin: a legitimate client never needs to burst uploads
// faster than the share-card renderer's own limit.
const imageRateLimitPerMin = 30

// SetCardDeps wires the two cross-domain lookups the share-card renderer
// (GET /api/shots/{id}/card) needs — the install-id short code and a
// bean-name → origin-country-code resolver. cmd/server passes closures over
// internal/db and internal/library so this package imports neither; either
// closure may be nil, in which case the card omits that piece (the lookups
// are best-effort). Optional: an unwired Handlers still renders a card, just
// without the footer install code / origin chip.
func (h *Handlers) SetCardDeps(installCode func() string, beanOriginCode func(coffeeName string) string) {
	h.card = cardDeps{installCode: installCode, beanOriginCode: beanOriginCode}
}

// NewHandlers builds Handlers around repo — the single DB-backed
// dependency every handler needs, matching cmd/server's existing
// db.Open()-then-wire-everything-else pattern. Image uploads are written
// under DefaultImageDir; tests construct a Handlers directly and override
// the unexported imageDir field to point at a throwaway directory instead
// (see helpers_test.go).
func NewHandlers(repo *Repository) *Handlers {
	return &Handlers{service: NewService(repo), repo: repo, imageDir: DefaultImageDir, rl: ratelimit.NewKeyed()}
}

// RegisterRoutes registers every /shots.json and /api/shots/* route onto
// mux — see cmd/server's main.go for the middleware chain (security
// headers -> rate limit -> token auth) these routes run behind.
func (h *Handlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /shots.json", h.listShots)
	mux.HandleFunc("GET /api/shots", h.listShotsPage)
	mux.HandleFunc("GET /api/shots/last", h.lastShot)
	mux.HandleFunc("GET /api/shots/defaults", h.getDefaults)
	mux.HandleFunc("POST /api/shots/defaults", h.postDefaults)
	mux.HandleFunc("GET /api/profile-time-targets", h.getProfileTimeTargets)
	mux.HandleFunc("PUT /api/profile-time-targets", h.putProfileTimeTarget)
	mux.HandleFunc("GET /api/shots/{id}", h.getShot)
	mux.HandleFunc("GET /api/shots/{id}/card", h.getCard)
	mux.HandleFunc("GET /api/shots/{id}/advice", h.getAdvice)
	mux.HandleFunc("POST /api/dialin/next-grind", h.dialinNextGrind)
	mux.HandleFunc("POST /api/dialin/profile-next", h.profileDialinNext)
	mux.HandleFunc("GET /api/shots/{id}/chart.png", h.getChartPNG)
	mux.HandleFunc("POST /api/shots/{id}/annotate", h.annotate)
	mux.HandleFunc("POST /api/shots/{id}/trash", h.trash)
	mux.HandleFunc("POST /api/shots/{id}/restore", h.restore)
	mux.HandleFunc("POST /api/shots/{id}/delete", h.delete)
	mux.HandleFunc("GET /api/shots/{id}/image", h.getImage)
	mux.HandleFunc("POST /api/shots/{id}/image", h.postImage)
	mux.HandleFunc("DELETE /api/shots/{id}/image", h.deleteImage)
}

// ── response helpers ────────────────────────────────────────────────────
//
// writeJSON / writeError live in json.go — the package-local goccy-backed
// equivalents of httputil.WriteJSON / httputil.WriteError (#951).

func withScore(shot Shot, detail ScoreDetail) Shot {
	out := shot.clone()
	out["score"] = detail.Score
	out["usedBeanTarget"] = detail.UsedBeanTarget
	return out
}

// withScoreHints adds the two score facts the shot page reads (#2310):
// pressureNote, why the pressure part of a sub-5-bar shot was scored against
// the profile's own target ("profile") or left out ("omitted"), else null; and
// noExtraction, whether nothing was extracted. noExtraction follows the same
// ScoreDetail that produced the served score (#2330): it is true only when that
// score is null and the no-extraction rule holds, so a score model that scores
// such a shot never shows a score and "nothing extracted" together. Only GET
// /api/shots/{id} and its previousShot carry them; /shots.json keeps its shape
// for the HA integration.
func withScoreHints(out Shot, detail ScoreDetail) Shot {
	if detail.PressureNote == "" {
		out["pressureNote"] = nil
	} else {
		out["pressureNote"] = detail.PressureNote
	}
	out["noExtraction"] = detail.Score == nil && noExtraction(extractScoreSeries(out["datapoints"]))
	return out
}

// withTimeTarget adds the shot's resolved profile time window (#1504), or
// null. Never used by /shots.json, whose shape is fixed for the HA
// integration.
func withTimeTarget(out Shot, t *TimeTarget) Shot {
	if t == nil {
		out["timeTarget"] = nil
	} else {
		out["timeTarget"] = map[string]any{"minS": t.MinS, "maxS": t.MaxS}
	}
	return out
}

// withMetrics adds the shot's derived figures (#2312) from ComputeShotMetrics,
// the one Go rule for dose, yield (shotYield), ratio, extraction yield,
// phases, channeling and the Process figures; the shot page only formats
// them. A figure the shot has no data for is null. Only GET /api/shots/{id}
// and its previousShot carry it; /shots.json keeps its shape for the HA
// integration.
func withMetrics(out Shot, m ShotMetrics) Shot {
	opt := func(has bool, v float64) any {
		if !has {
			return nil
		}
		return v
	}
	var band any
	if m.HasEY {
		band = eyBand(m.EY)
	}
	out["metrics"] = map[string]any{
		"doseG":             opt(m.HasDose, m.DoseG),
		"yieldG":            opt(m.HasYield, m.YieldG),
		"ratio":             opt(m.HasRatio, m.Ratio),
		"eyPct":             opt(m.HasEY, m.EY),
		"eyBand":            band,
		"preinfusionS":      opt(m.HasPhases, m.PreinfusionSecs),
		"extractionS":       opt(m.HasPhases, m.ExtractionSecs),
		"channeling":        m.Channeling,
		"avgPressureBar":    opt(m.HasAvgPressure, m.AvgPressureBar),
		"avgFlowMlS":        opt(m.HasAvgFlow, m.AvgFlowMlS),
		"avgTempC":          opt(m.HasTemp, m.AvgTempC),
		"sdTempC":           opt(m.HasTemp, m.SdTempC),
		"targetPressureBar": opt(m.HasTargetPressure, m.TargetPressureBar),
		"targetFlowMlS":     opt(m.HasTargetFlow, m.TargetFlowMlS),
		"targetTempC":       opt(m.HasTargetTemp, m.TargetTempC),
	}
	return out
}

// ── id parsing ──────────────────────────────────────────────────────────

// jsParseInt mirrors JS's parseInt(s, 10); see jsnum.ParseInt.
var jsParseInt = jsnum.ParseInt

// parseID accepts a real shot id (1..MaxShotID) or a demo-seed shot id (the
// tight demoIDBase..demoIDMax band, which sits far above MaxShotID — see
// model.go for why the route must reach these). Everything else —
// non-numeric, < 1, or a value between MaxShotID and the demo band — is
// rejected.
func parseID(param string) (int64, bool) {
	id, ok := jsParseInt(param)
	if !ok || id < 1 {
		return 0, false
	}
	if id > MaxShotID && (id < demoIDBase || id >= demoIDMax) {
		return 0, false
	}
	return id, true
}

// ── body decoding ───────────────────────────────────────────────────────

// decodeJSONBody has two failure modes: a body over the limit becomes a 413
// (entity too large), anything else that fails to parse becomes a 400. It
// writes the error response itself and returns ok=false on either.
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

// ── handlers ────────────────────────────────────────────────────────────

// shotsTodayHeader carries GET /shots.json's shotsToday count (#1616): the
// number of non-trashed shots stamped today (server-local calendar day,
// every machine). The body is a bare JSON array that existing clients
// parse as-is, so the count travels as a header rather than a field.
const shotsTodayHeader = "X-Shots-Today"

// listShots serves the shot list; ?trash=1 selects the trash list. An
// optional ?limit=N (a positive integer) returns only the newest N active
// shots, still oldest first — the tail of the full list (#1616); an absent
// or invalid limit, or one with ?trash=1, returns the full list as before.
func (h *Handlers) listShots(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var out []Shot
	if q.Get("trash") == "1" {
		list, err := h.service.GetTrash()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		detail := h.service.DetailScorer()
		out = make([]Shot, len(list))
		for i, shot := range list {
			out[i] = withScore(shot, detail(shot))
		}
	} else {
		// The active list's scores come from the score cache (#1616) — the
		// values the per-shot DetailScorer computes, without rescoring the
		// whole history on every integration poll.
		rows, err := h.service.GetAllScored(listLimit(q.Get("limit")))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		out = make([]Shot, len(rows))
		for i, row := range rows {
			out[i] = withScore(row.Shot, ScoreDetail{Score: row.Score, UsedBeanTarget: row.UsedBeanTarget})
			// The integration's pressure sensor shows the app's figure (the
			// extraction's mean), not a mean over pre-infusion and tail.
			if p, ok := extractionPressure(divAll(extractScoreSeries(row.Shot["datapoints"]).pressure, 10)); ok {
				out[i]["avgPressureBar"] = p
			}
		}
	}
	today, err := h.service.CountToday(time.Now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	w.Header().Set(shotsTodayHeader, strconv.Itoa(today))
	writeJSON(w, http.StatusOK, out)
}

// listLimit parses /shots.json's ?limit=: a positive base-10 integer, or 0
// for anything else (absent, malformed, zero, negative), which means "no
// limit".
func listLimit(v string) int {
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0
	}
	return n
}

// listShotsPage serves GET /api/shots (#957): a keyset-paginated,
// newest-first list of shot METADATA — every hydrated-shot field except the
// `datapoints` curve blob, plus score/usedBeanTarget/hasChartData/aborted/dateUnknown. Unlike
// /shots.json (full dump, kept byte-for-byte for the HA integration) no
// response here carries the full-history curve payload, and no request
// decodes more than one page of datapoints.
//
// Query params: limit (default 60, clamped 1..200), cursor (opaque, empty =
// first page), machine (int; absent or "all" = every machine), trash ("1" =
// the trash list). A malformed cursor is a 400 — a client paging with a
// stale cursor should find out, not silently restart at page 1.
func (h *Handlers) listShotsPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	limit := 0
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}

	cursor, err := DecodeCursor(q.Get("cursor"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid cursor")
		return
	}

	var machineID int64
	if m := q.Get("machine"); m != "" && m != "all" {
		n, err := strconv.ParseInt(m, 10, 64)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "Invalid machine")
			return
		}
		machineID = n
	}

	var page Page
	if q.Get("trash") == "1" {
		page, err = h.service.GetTrashPage(cursor, limit, machineID)
	} else {
		page, err = h.service.GetPage(cursor, limit, machineID)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	now := time.Now()
	shotsOut := make([]Shot, len(page.Rows))
	for i, row := range page.Rows {
		out := row.Shot.clone()
		stripDatapoints(out)
		// Trash rows: when the shot was trashed and how many days remain
		// until the purge, so the client only prints them (#2268).
		if row.TrashedAt != nil {
			out["trashedAt"] = *row.TrashedAt
			out["daysLeft"] = trashDaysLeft(*row.TrashedAt, now)
		}
		out["score"] = row.Score
		out["usedBeanTarget"] = row.UsedBeanTarget
		out["hasChartData"] = row.HasChartData
		out["tempStabilityDev"] = row.TempStabilityDev
		out["aborted"] = isAbortedShot(row.Shot)
		out["dateUnknown"] = row.Shot.DateUnknown()
		shotsOut[i] = withTimeTarget(out, row.TimeTarget)
	}

	var nextCursor *string
	if page.HasMore {
		s := EncodeCursor(page.NextCursor)
		nextCursor = &s
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"shots":      shotsOut,
		"nextCursor": nextCursor,
		"hasMore":    page.HasMore,
	})
}

// lastShot serves GET /api/shots/last. It fetches only the one newest shot
// (see Service.GetLast / Repository.FindLastExcludingTrash) instead of
// hydrating the whole history to discard all but the newest (#951).
func (h *Handlers) lastShot(w http.ResponseWriter, r *http.Request) {
	last, err := h.service.GetLast()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if last == nil {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	d := h.service.ComputeScoreDetail(last)
	writeJSON(w, http.StatusOK, withTimeTarget(withScore(last, d), d.TimeTarget))
}

// getDefaults serves GET /api/shots/defaults (#654).
func (h *Handlers) getDefaults(w http.ResponseWriter, r *http.Request) {
	defaults, err := h.repo.GetShotDefaults()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	writeJSON(w, http.StatusOK, defaults)
}

// shotDefaultsFromBody picks the known shot-defaults fields out of a request
// body, with null / empty-string fallbacks for the ones that are absent.
func shotDefaultsFromBody(body map[string]any) map[string]any {
	get := func(key string) any {
		if v, ok := body[key]; ok {
			return v
		}
		return nil
	}
	grinder := ""
	if v, ok := body["grinder"]; ok {
		if s, ok2 := v.(string); ok2 {
			grinder = s
		}
	}
	return map[string]any{
		"drinkType":    get("drinkType"),
		"coffee":       get("coffee"),
		"beanId":       get("beanId"),
		"basketId":     get("basketId"),
		"puckScreenId": get("puckScreenId"),
		"grinder":      grinder,
		"dose":         get("dose"),
	}
}

// postDefaults serves POST /api/shots/defaults.
func (h *Handlers) postDefaults(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeJSONBody(w, r)
	if !ok {
		return
	}
	if issues := ValidateShotDefaults(body); len(issues) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Validation failed", "issues": issues})
		return
	}
	defaults := shotDefaultsFromBody(body)
	if err := h.repo.SaveShotDefaults(defaults); err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	writeJSON(w, http.StatusOK, defaults)
}

// getShot serves GET /api/shots/{id}. Note this returns 200 null for both an
// invalid id AND a valid-but-nonexistent one — never a 400/404.
func (h *Handlers) getShot(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	shot, err := h.service.GetByID(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if shot == nil {
		writeJSON(w, http.StatusOK, nil)
		return
	}

	// #2480: one library read serves the comparable shot and both scores.
	beans := loadBeanLookup()
	previous, _, err := h.service.previousComparable(shot, func() beanLookup { return beans })
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}

	detail := h.service.detailScorer(beans)
	shotDetail := detail(shot)
	resp := withMetrics(withScoreHints(withTimeTarget(withScore(shot, shotDetail), shotDetail.TimeTarget), shotDetail), ComputeShotMetrics(shot))
	if previous != nil {
		prevDetail := detail(previous)
		resp["previousShotId"] = previous["id"]
		resp["previousShot"] = withMetrics(withScoreHints(withTimeTarget(withScore(previous, prevDetail), prevDetail.TimeTarget), prevDetail), ComputeShotMetrics(previous))
	} else {
		resp["previousShotId"] = nil
		resp["previousShot"] = nil
	}
	writeJSON(w, http.StatusOK, resp)
}

// getAdvice serves GET /api/shots/{id}/advice (#2311): the shot's own grind
// verdict (ShotGrindAdvice) and its comparative advice against the machine's
// comparable shots, phrased in ?lang= (English for anything unknown). The
// shot page renders both as served; nothing is cached. The response is
// marked no-cache so neither a proxy nor an HTTP cache can serve a stale
// verdict after a taste tag, a grind edit or a language switch.
func (h *Handlers) getAdvice(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "Invalid shot ID")
		return
	}
	shot, err := h.service.GetByID(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if shot == nil {
		writeError(w, http.StatusNotFound, "Shot not found")
		return
	}
	lang := r.URL.Query().Get("lang")
	resp := map[string]any{"verdict": nil, "comparative": nil, "compare": nil}
	detail := h.service.DetailScorer()
	if a := ShotGrindAdvice(shot, detail(shot).Targets(), lang); a != nil {
		resp["verdict"] = map[string]any{"type": a.Type, "icon": a.Icon, "text": a.Text}
	}
	// #2327: the earlier shot the page compares this one with (ghost curve,
	// Process deltas, score delta chip and its line).
	cmp, err := h.service.GetComparison(shot, detail)
	if err != nil {
		log.Printf("shots: comparison for shot %d failed: %v", id, err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if cmp != nil {
		resp["compare"] = map[string]any{
			"shotId": cmp.ShotID, "shotNumber": cmp.ShotNumber, "sameBean": cmp.SameBean, "scoreDelta": cmp.ScoreDelta,
		}
	}
	comp, err := h.service.GetComparativeGrindAdvice(shot, lang)
	if err != nil {
		log.Printf("shots: comparative advice for shot %d failed: %v", id, err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	if comp != nil {
		siblings := make([]map[string]any, len(comp.Siblings))
		for i, s := range comp.Siblings {
			siblings[i] = map[string]any{
				"shotId": s.ShotID, "grind": s.Grind, "score": s.Score,
				"timestamp": s.Timestamp, "duration": s.Duration,
			}
		}
		resp["comparative"] = map[string]any{
			"type": comp.Type, "text": comp.Text, "sampleCount": comp.SampleCount, "siblings": siblings,
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// getCard serves GET /api/shots/{id}/card — the share-card PNG. See
// internal/shots/card.go for the SVG-template + resvg-wasm approach and the
// list of deliberate cosmetic deviations.
//
// There is no "card unavailable" 503 branch: the renderer is always compiled
// into this binary. The frontend treats 501/503 identically ("card
// unavailable"), so a partial Go rollout is safe regardless. The response sets
// no Cache-Control, only Content-Type + Content-Disposition.
func (h *Handlers) getCard(w http.ResponseWriter, r *http.Request) {
	if !h.rl.Allow("card:"+auth.RemoteIP(r), cardRateLimitPerMin) {
		writeError(w, http.StatusTooManyRequests, "Rate limit exceeded")
		return
	}
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "Invalid shot ID")
		return
	}
	shot, err := h.service.GetByID(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if shot == nil {
		writeError(w, http.StatusNotFound, "Shot not found")
		return
	}

	format := "square"
	if r.URL.Query().Get("format") == "story" {
		format = "story"
	}
	accent := r.URL.Query().Get("accent")
	theme := r.URL.Query().Get("theme")
	lang := r.URL.Query().Get("lang")
	// #2327: the score change and the compared-shot line come from the
	// server's comparison. Older cached frontends still send delta and vs
	// in the query; they are ignored, like verdict and verdictType (#2311).
	detail := h.service.DetailScorer()
	shotDetail := detail(shot)
	cmp, err := h.service.GetComparison(shot, detail)
	if err != nil {
		log.Printf("shots: comparison for share card of shot %d failed: %v", id, err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	verdict := shotCardVerdict(shot, shotDetail.Targets(), lang, cmp)

	png, err := renderShareCard(shot, shotDetail.Score, format, accent, theme, lang, verdict, h.card)
	if err != nil {
		log.Printf("shots: share-card render for shot %d failed: %v", id, err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="glp-shot-%d-%s.png"`, id, format))
	w.WriteHeader(http.StatusOK)
	w.Write(png)
}

// getChartPNG serves GET /api/shots/{id}/chart.png (#1851): a shot's curves
// as a fixed 960x480 PNG on a light background, for Home Assistant. The only
// parameter is `lang` (the legend language); the chart is rendered on every
// request, see chart_png.go for why there is no cache.
//
// It mirrors getCard's order and messages, but uses its own limiter bucket
// ("chart:<ip>") so a dashboard refreshing charts never starves share cards.
func (h *Handlers) getChartPNG(w http.ResponseWriter, r *http.Request) {
	if !h.rl.Allow("chart:"+auth.RemoteIP(r), cardRateLimitPerMin) {
		writeError(w, http.StatusTooManyRequests, "Rate limit exceeded")
		return
	}
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "Invalid shot ID")
		return
	}
	shot, err := h.service.GetByID(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if shot == nil {
		writeError(w, http.StatusNotFound, "Shot not found")
		return
	}

	png, err := renderShotChart(shot, r.URL.Query().Get("lang"))
	if err != nil {
		log.Printf("shots: chart render for shot %d failed: %v", id, err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="glp-shot-%d-chart.png"`, id))
	w.WriteHeader(http.StatusOK)
	w.Write(png)
}

// annotationSavedHook is the process-wide "a shot's annotation was just
// saved" callback. cmd/server installs it through SetAnnotationSavedHook to
// run the fire-and-forget low-stock notification, which needs
// internal/library and cannot live in this package.
var annotationSavedHook atomic.Pointer[func(shotID int64)]

// SetAnnotationSavedHook installs the process-wide post-annotate hook,
// given the saved shot's id. Passing nil removes it. annotate runs it in its
// own goroutine (via httputil.SafeGo) so it never blocks or fails the
// response; see annotate's doc comment.
func SetAnnotationSavedHook(fn func(shotID int64)) {
	if fn == nil {
		annotationSavedHook.Store(nil)
		return
	}
	annotationSavedHook.Store(&fn)
}

// annotate serves POST /api/shots/{id}/annotate. Body validation runs before
// id parsing — see this file's header comment for why that order matters. The
// body is then *merged* into the stored annotation (Service.PatchAnnotation,
// #1273): keys absent from the body are kept, keys present as null or ""
// clear, and server-owned keys (orderedBy) are ignored. The merged result is
// validated again before it is written; a merge that fails validation is the
// same 400 shape the body check above returns.
//
// The same save also books milk stock and frozen portions (#1411) when the
// body changes drinkType, milkType or frozenPortionId: the previous choice is
// booked back and the new one booked out, via the hook PatchAnnotation runs
// under its lock.
//
// The response carries the merged annotation, the shot's recomputed score
// (null when there is too little data to score) and usedBeanTarget, whether
// that score used the bean's own target (#2310); ok is kept for existing
// callers. A failed score lookup leaves the saved annotation in place and must
// not turn the response into a 500.
//
// Annotating an id that isn't a stored shot is a 404.
//
// The fire-and-forget low-stock notification runs through the installed
// annotation-saved hook (SetAnnotationSavedHook, #1671): once the save above
// succeeds, the hook is handed the shot id on its own goroutine and there
// checks the shot's bean against the library, sending the "bean running low"
// push via HA when it crosses the threshold. It never blocks this response,
// and a failure is logged there — never surfaced here.
func (h *Handlers) annotate(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeJSONBody(w, r)
	if !ok {
		return
	}
	if issues := ValidateAnnotation(body); len(issues) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Validation failed", "issues": issues})
		return
	}
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "Invalid shot ID")
		return
	}
	ann, err := h.service.PatchAnnotation(id, body)
	if err != nil {
		var verr *AnnotationValidationError
		if errors.As(err, &verr) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Validation failed", "issues": verr.Issues})
			return
		}
		if errors.Is(err, ErrShotNotFound) {
			writeError(w, http.StatusNotFound, "Shot not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	var score *int
	usedBeanTarget := false
	if shot, gerr := h.service.GetByID(id); gerr == nil && shot != nil {
		d := h.service.ComputeScoreDetail(shot)
		score, usedBeanTarget = d.Score, d.UsedBeanTarget
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "annotation": ann, "score": score, "usedBeanTarget": usedBeanTarget})
	RunAnnotationSavedHook(id)
}

// RunAnnotationSavedHook hands shotID to the installed annotation-saved hook
// on its own goroutine; without a hook it does nothing. annotate calls it
// after every successful save, the MCP annotate_shot tool after a save that
// set the bean or the dose (#1991), so both send the same low-stock push.
func RunAnnotationSavedHook(shotID int64) {
	if hook := annotationSavedHook.Load(); hook != nil {
		httputil.SafeGo("shots: low-stock notification", func() { (*hook)(shotID) })
	}
}

// trash serves POST /api/shots/{id}/trash.
func (h *Handlers) trash(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "Invalid shot ID")
		return
	}
	if err := h.service.TrashShot(id); err != nil {
		if errors.Is(err, ErrShotNotFound) {
			writeError(w, http.StatusNotFound, "Shot not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// restore serves POST /api/shots/{id}/restore — no existence check.
func (h *Handlers) restore(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "Invalid shot ID")
		return
	}
	if err := h.service.RestoreShot(id); err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// delete serves POST /api/shots/{id}/delete: permanently deletes the shot and
// adds its id to the blocklist so a later re-import/re-sync never resurrects
// it. The delete and the blocklist insert run in one transaction
// (Service.PermanentDelete → Repository.DeleteAndBlocklist, #1609), so a sync
// running in between can neither see the shot gone-but-not-blocklisted and
// re-import it nor observe a blocklist entry for a shot that is still there.
func (h *Handlers) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "Invalid shot ID")
		return
	}
	shot, err := h.service.GetByID(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if shot == nil {
		writeError(w, http.StatusNotFound, "Shot not found")
		return
	}
	if err := h.service.PermanentDelete(id); err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	// #1525: the shot row is gone, so its stored photo and thumbnail are now
	// orphaned — remove them here, only after the delete+blocklist transaction
	// committed, rather than waiting for the startup sweep.
	if ext := shot.imageExt(); ext != "" {
		img.Delete(h.imageDir, id, ext, "shot-")
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// getImage serves GET /api/shots/{id}/image. An invalid id is treated exactly
// like "no image" (404), not a 400: it short-circuits to a nil shot before
// the 404 check, the same outcome as a valid id with no shot. The image is
// served with a revalidation-only cache header: the URL stays the same when a
// photo is replaced, so clients must revalidate. http.ServeFile already sets
// Last-Modified and answers If-Modified-Since with 304.
//
// `?original=1` serves the uncropped original instead of the cropped main
// image — but only when the shot records a valid imageCrop, the invariant
// that ties an original file to a shot. It wins over `?thumb=1`; a thumbnail
// of an original is never generated.
func (h *Handlers) getImage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	var shot Shot
	if ok {
		var err error
		shot, err = h.service.GetByID(id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
	}
	ext := shot.imageExt()
	contentType, known := img.ExtContentType[ext]
	if ext == "" || !known {
		writeError(w, http.StatusNotFound, "no image")
		return
	}
	if r.URL.Query().Get("original") == "1" {
		h.serveOriginal(w, r, shot, id)
		return
	}
	// `?thumb=1` serves the downscaled variant when present and otherwise
	// falls back to the full image — a missing thumbnail never 404s.
	thumb := r.URL.Query().Get("thumb") == "1"
	path := img.ServePath(h.imageDir, id, ext, "shot-", thumb)
	if _, err := os.Stat(path); err != nil {
		writeError(w, http.StatusNotFound, "no image")
		return
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Content-Type", contentType)
	http.ServeFile(w, r, path)
}

// serveOriginal serves the uncropped original behind a cropped main image.
// The crop is what the client re-crops against, so a shot without a valid
// imageCrop has no original to serve even if a stray file exists.
func (h *Handlers) serveOriginal(w http.ResponseWriter, r *http.Request, shot Shot, id int64) {
	if _, ok := shotCrop(shot); !ok {
		writeError(w, http.StatusNotFound, "no image")
		return
	}
	path := img.OriginalPath(h.imageDir, id, "shot-")
	if _, err := os.Stat(path); err != nil {
		writeError(w, http.StatusNotFound, "no image")
		return
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Content-Type", "image/jpeg")
	http.ServeFile(w, r, path)
}

// postImage serves POST /api/shots/{id}/image (raw body upload, no URL fetch
// — see image.go's doc comment).
//
// The ordering is part of the contract and must stay: rate limit -> parse id ->
// existence check before the upload is read/validated -> dispatch on the query
// -> read/validate the body -> write files -> write the row. The 30/min limit
// covers every variant.
//
// The query selects one of three variants; anything else is a 400:
//   - none: a new photo, which also drops any previous original and crop.
//   - crop=x,y,w,h: re-crop the stored original, body ignored.
//   - original=1&crop=x,y,w,h: keep this upload as the uncropped original of
//     the current photo; the main image is untouched.
func (h *Handlers) postImage(w http.ResponseWriter, r *http.Request) {
	if !h.rl.Allow("image:"+auth.RemoteIP(r), imageRateLimitPerMin) {
		writeError(w, http.StatusTooManyRequests, "Rate limit exceeded")
		return
	}
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "Invalid shot ID")
		return
	}
	shot, err := h.service.GetByID(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if shot == nil {
		writeError(w, http.StatusNotFound, "Shot not found")
		return
	}

	q := r.URL.Query()
	if !validImageQuery(q) {
		writeError(w, http.StatusBadRequest, "invalid image request")
		return
	}
	// validImageQuery has already rejected a repeated `crop`, so Get returns
	// the single value.
	_, hasCrop := q["crop"]
	switch {
	case q.Get("original") == "1" && hasCrop:
		h.storeOriginal(w, r, id, shot, q.Get("crop"))
	case q.Get("original") == "1":
		writeError(w, http.StatusBadRequest, "invalid crop")
	case hasCrop:
		h.recropImage(w, id, shot, q.Get("crop"))
	default:
		h.replaceImage(w, r, id, shot)
	}
}

// replaceImage stores a newly uploaded photo as the main image, dropping the
// previous crop and the previous uncropped original (both describe the picture
// being replaced).
func (h *Handlers) replaceImage(w http.ResponseWriter, r *http.Request, id int64, shot Shot) {
	data, contentType, ok := readShotImageBody(w, r)
	if !ok {
		return
	}
	ext, ok := img.Save(h.imageDir, "shot-", id, data, contentType, img.ModeUpload)
	if !ok {
		writeError(w, http.StatusBadRequest, "unsupported image")
		return
	}
	if oldExt := shot.imageExt(); oldExt != "" && oldExt != ext {
		img.Delete(h.imageDir, id, oldExt, "shot-")
	}
	updated, err := h.service.SetImage(id, ext)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if updated == nil {
		// The shot vanished between the existence check and the write; the
		// just-saved file has no owner, so drop it.
		img.Delete(h.imageDir, id, ext, "shot-")
		writeError(w, http.StatusNotFound, "Shot not found")
		return
	}
	img.DeleteOriginal(h.imageDir, id, "shot-")
	h.writeImageResponse(w, updated)
}

// recropImage rebuilds the main image from the stored uncropped original. The
// upload body is ignored: a re-crop is a pure server-side operation on bytes
// that are already on disk.
func (h *Handlers) recropImage(w http.ResponseWriter, id int64, shot Shot, raw string) {
	crop, ok := parseCropParam(raw)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid crop")
		return
	}
	original, err := img.ReadOriginal(h.imageDir, "shot-", id)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeError(w, http.StatusConflict, "no original")
			return
		}
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	data, err := img.CropJPEG(original, crop)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	ext, ok := img.Save(h.imageDir, "shot-", id, data, "image/jpeg", img.ModeUpload)
	if !ok {
		writeError(w, http.StatusBadRequest, "unsupported image")
		return
	}
	updated, err := h.service.SetImageCrop(id, ext, crop)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if updated == nil {
		// The shot vanished between the read and the write; the fresh main image
		// has no owner. DeleteMain, never Delete: the stored original still
		// belongs to it if the shot comes back (e.g. a concurrent restore).
		img.DeleteMain(h.imageDir, id, ext, "shot-")
		writeError(w, http.StatusNotFound, "Shot not found")
		return
	}
	if oldExt := shot.imageExt(); oldExt != "" && oldExt != ext {
		// DeleteMain, never Delete: the original is what future re-crops read.
		img.DeleteMain(h.imageDir, id, oldExt, "shot-")
	}
	h.writeImageResponse(w, updated)
}

// storeOriginal keeps an upload as the uncropped original of the shot's
// current photo and records the crop that produced that photo. The main image
// is untouched.
func (h *Handlers) storeOriginal(w http.ResponseWriter, r *http.Request, id int64, shot Shot, raw string) {
	crop, ok := parseCropParam(raw)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid crop")
		return
	}
	if shot.imageExt() == "" {
		writeError(w, http.StatusConflict, "no image")
		return
	}
	data, _, ok := readShotImageBody(w, r)
	if !ok {
		return
	}
	if err := img.WriteOriginal(h.imageDir, "shot-", id, data); err != nil {
		writeError(w, http.StatusBadRequest, "unsupported image")
		return
	}
	updated, err := h.service.SetCrop(id, crop)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if updated == nil {
		// No shot to own the original we just wrote.
		img.DeleteOriginal(h.imageDir, id, "shot-")
		writeError(w, http.StatusNotFound, "Shot not found")
		return
	}
	h.writeImageResponse(w, updated)
}

// readShotImageBody reads the raw upload the image routes accept: an
// unrecognized Content-Type or an empty body is "no image data" (400), an
// oversized body is rejected by MaxBytesReader before img's own size check.
func readShotImageBody(w http.ResponseWriter, r *http.Request) (data []byte, contentType string, ok bool) {
	contentType = r.Header.Get("Content-Type")
	_, typeKnown := img.ContentTypeKnown(contentType)
	r.Body = http.MaxBytesReader(w, r.Body, img.MaxBytes)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "request entity too large")
		return nil, "", false
	}
	// An unrecognized content type reaches the same "no image data" branch an
	// empty body does, distinctly from img.Save's own "unsupported image" check:
	// the raw body is only accepted for a known content type.
	if !typeKnown || len(data) == 0 {
		writeError(w, http.StatusBadRequest, "no image data")
		return nil, "", false
	}
	return data, contentType, true
}

// writeImageResponse answers an image write with the updated shot. Only
// `score` is added here, not `usedBeanTarget`.
func (h *Handlers) writeImageResponse(w http.ResponseWriter, updated Shot) {
	resp := updated.clone()
	resp["score"] = h.service.ComputeScore(updated)
	writeJSON(w, http.StatusOK, resp)
}

// deleteImage serves DELETE /api/shots/{id}/image.
func (h *Handlers) deleteImage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusBadRequest, "Invalid shot ID")
		return
	}
	shot, err := h.service.GetByID(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	if shot == nil {
		writeError(w, http.StatusNotFound, "Shot not found")
		return
	}
	if ext := shot.imageExt(); ext != "" {
		img.Delete(h.imageDir, id, ext, "shot-")
	}
	updated, err := h.service.ClearImage(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "shot": updated})
}

// dialinNextGrindRequest is POST /api/dialin/next-grind's body (#2372): the
// session's grinder, its time window (null for the default) and its rounds,
// oldest first.
type dialinNextGrindRequest struct {
	Grinder string             `json:"grinder"`
	Band    *DialinBand        `json:"band"`
	Rounds  []DialinRoundInput `json:"rounds"`
}

// dialinMaxRequestRounds bounds one request; the wizard ends a session after
// six rounds.
const dialinMaxRequestRounds = 50

// dialinNextGrind serves POST /api/dialin/next-grind — the Dial-In wizard's
// next grind (#2372). The wizard renders the answer; it decides nothing.
func (h *Handlers) dialinNextGrind(w http.ResponseWriter, r *http.Request) {
	body, ok := httputil.DecodeJSONBody[dialinNextGrindRequest](w, r, jsonBodyLimit)
	if !ok {
		return
	}
	if len(body.Rounds) > dialinMaxRequestRounds {
		writeError(w, http.StatusBadRequest, "Too many rounds")
		return
	}
	for _, rd := range body.Rounds {
		if rd.ShotID <= 0 {
			writeError(w, http.StatusBadRequest, "Invalid shot ID")
			return
		}
	}
	out, err := h.service.DialinNextGrind(body.Grinder, body.Band, body.Rounds)
	if err != nil {
		log.Printf("shots: dial-in next grind failed: %v", err)
		writeError(w, http.StatusInternalServerError, "Internal server error")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}
