package analytics

import (
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
)

const daySeconds = 86400

var (
	errInvalidDays    = errors.New("invalid days")
	errInvalidMachine = errors.New("invalid machine")
)

// Query is one Statistics page request: the toolbar period (0 = whole
// history), the search text and the machine (0 = every machine).
type Query struct {
	Days      int
	Text      string
	MachineID int64
}

// Report is everything the Statistics page shows, computed in Go (#2320).
type Report struct {
	Summary     Summary        `json:"summary"`
	Trend       Trend          `json:"trend"`
	Recipe      Recipe         `json:"recipe"`
	Beans       []BeanRow      `json:"beans"`
	Dialin      []DialinBean   `json:"dialin"`
	Profiles    []ProfileRow   `json:"profiles"`
	Grinders    []EquipmentRow `json:"grinders"`
	Baskets     []EquipmentRow `json:"baskets"`
	PuckScreens []EquipmentRow `json:"puckScreens"`
	Machines    []MachineRow   `json:"machines"`
	DoseBins    []Bin          `json:"doseBins"`
	RatioBins   []Bin          `json:"ratioBins"`
	Hours       []HourStat     `json:"hours"`
	Heatmap     [][]int        `json:"heatmap"`
	Calendar    Calendar       `json:"calendar"`
	Facts       []Fact         `json:"facts"`
	WorldMap    WorldMap       `json:"worldMap"`
	Energy      *Energy        `json:"energy"`
}

type Summary struct {
	Shots        int           `json:"shots"`
	AvgScore     *int          `json:"avgScore"`
	Delta        *Delta        `json:"delta"`
	TrendWarning *TrendWarning `json:"trendWarning"`
}

type Delta struct {
	Bucket string `json:"bucket"` // well-above | above | on-par | below | well-below
	Avg7   int    `json:"avg7"`
}

type TrendWarning struct {
	Shots int     `json:"shots"`
	Drop  float64 `json:"drop"`
}

// Report computes the Statistics page figures for q as of now. It reads every
// machine in one pass, because later sections (the machine comparison) need
// them all in the same request.
func (s *Service) Report(q Query, now time.Time) (Report, error) {
	all, err := s.Samples(0, nil)
	if err != nil {
		return Report{}, err
	}
	scoped := forMachine(all, q.MachineID)
	page := inPeriod(scoped, q, now.Unix())
	lib, err := s.readLibrary()
	if err != nil {
		return Report{}, err
	}
	energy, err := s.energyOf(q, now)
	if err != nil {
		return Report{}, err
	}
	return Report{
		Summary:     summarize(page, q.Days, now.Unix()),
		Trend:       trendOf(page, q.Days),
		Recipe:      recipeOf(page),
		Beans:       beanRowsOf(page),
		Dialin:      dialinOf(page),
		Profiles:    profilesOf(page),
		Grinders:    equipmentOf(page, func(s Sample) (string, string) { return s.Grinder, s.Grinder }),
		Baskets:     equipmentOf(page, func(s Sample) (string, string) { return s.BasketKey, s.BasketName }),
		PuckScreens: equipmentOf(page, func(s Sample) (string, string) { return s.PuckScreenKey, s.PuckScreenName }),
		Machines:    machinesOf(all),
		DoseBins:    doseBinsOf(page),
		RatioBins:   ratioBinsOf(page),
		Hours:       hoursOf(page),
		Heatmap:     heatmapOf(page),
		Calendar:    calendarOf(scoped, now),
		Facts:       factsOf(scoped),
		WorldMap:    worldMapOf(page, lib.Beans),
		Energy:      energy,
	}, nil
}

// forMachine keeps the samples of one machine (0 = every machine), in order.
func forMachine(samples []Sample, machineID int64) []Sample {
	if machineID == 0 {
		return samples
	}
	out := make([]Sample, 0, len(samples))
	for _, s := range samples {
		if s.MachineID == machineID {
			out = append(out, s)
		}
	}
	return out
}

// inPeriod applies the Statistics page's window and search: the rolling
// days-long window (0 = whole history), future shots dropped, and the
// case-insensitive search over the bean and profile names.
func inPeriod(samples []Sample, q Query, now int64) []Sample {
	text := strings.ToLower(strings.TrimSpace(q.Text))
	var start *int64
	if q.Days > 0 {
		v := now - int64(q.Days)*daySeconds
		start = &v
	}
	out := make([]Sample, 0, len(samples))
	for _, s := range samples {
		if s.Timestamp > now {
			continue
		}
		if start != nil && s.Timestamp < *start {
			continue
		}
		if text != "" {
			byBean := strings.Contains(strings.ToLower(s.Coffee), text)
			byProfile := strings.Contains(strings.ToLower(s.Profile), text)
			byLibraryBean := strings.Contains(strings.ToLower(s.BeanName), text)
			if !byBean && !byProfile && !byLibraryBean {
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

// summarize is the verdict header: the window's shot count and mean score,
// the last 7 days against that mean, and the recent trend warning.
func summarize(page []Sample, days int, now int64) Summary {
	start7 := now - 7*daySeconds
	sum, scored := 0, 0
	sum7, scored7 := 0, 0
	scores := make([]int, 0, len(page))
	for _, s := range page {
		if s.Score == nil {
			continue
		}
		v := *s.Score
		sum += v
		scored++
		scores = append(scores, v)
		if s.Timestamp >= start7 {
			sum7 += v
			scored7++
		}
	}

	out := Summary{Shots: len(page)}
	if scored == 0 {
		return out
	}
	avg := roundInt(float64(sum) / float64(scored))
	out.AvgScore = &avg

	// Comparing a week with itself would be meaningless.
	if days != 7 && scored7 >= 3 {
		avg7 := roundInt(float64(sum7) / float64(scored7))
		out.Delta = &Delta{Bucket: deltaBucket(avg7 - avg), Avg7: avg7}
	}

	out.TrendWarning = trendWarning(scores)
	return out
}

// deltaBucket names how far the last 7 days sit above or below the window
// average.
func deltaBucket(diff int) string {
	switch {
	case diff >= 5:
		return "well-above"
	case diff >= 2:
		return "above"
	case diff > -2:
		return "on-par"
	case diff > -5:
		return "below"
	default:
		return "well-below"
	}
}

// trendWarning fits the newest up to five scored shots (oldest first) and
// warns when the score is falling faster than 1.5 points per shot.
func trendWarning(scored []int) *TrendWarning {
	recent := scored
	if len(recent) > 5 {
		recent = recent[len(recent)-5:]
	}
	n := len(recent)
	if n < 3 {
		return nil
	}
	xm := float64(n-1) / 2
	ym := 0.0
	for _, v := range recent {
		ym += float64(v)
	}
	ym /= float64(n)

	var num, den float64
	for i, v := range recent {
		dx := float64(i) - xm
		num += dx * (float64(v) - ym)
		den += dx * dx
	}
	if den == 0 {
		return nil
	}
	slope := num / den
	if slope >= -1.5 {
		return nil
	}
	return &TrendWarning{Shots: n, Drop: round1(math.Abs(slope))}
}

// roundInt rounds half up like JS Math.round.
func roundInt(v float64) int { return int(math.Floor(v + 0.5)) }

// round1 rounds to one decimal, half up.
func round1(v float64) float64 { return math.Floor(v*10+0.5) / 10 }

// Handlers serves GET /api/analytics.
type Handlers struct {
	service *Service
	combos  GrindCombosFunc
	beans   BeansFunc
}

// NewHandlers returns the Statistics page handlers reading service.
func NewHandlers(service *Service) *Handlers { return &Handlers{service: service} }

// WithGrindCombos sets the best-grind source of the bean comparison.
func (h *Handlers) WithGrindCombos(f GrindCombosFunc) *Handlers {
	h.combos = f
	return h
}

// WithBeans sets the decorated-bean source of the bean comparison's bean
// facts (#2388).
func (h *Handlers) WithBeans(f BeansFunc) *Handlers {
	h.beans = f
	return h
}

// RegisterRoutes mounts the analytics routes on mux.
func (h *Handlers) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/analytics", h.getReport)
	mux.HandleFunc("GET /api/analytics/dialin", h.getDialin)
	mux.HandleFunc("GET /api/analytics/bean-compare", h.getBeanCompare)
	mux.HandleFunc("GET /api/analytics/bean-rating", h.getBeanRating)
}

func (h *Handlers) getReport(w http.ResponseWriter, r *http.Request) {
	q, err := parseQuery(r.URL.Query())
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	report, err := h.service.Report(q, time.Now())
	if err != nil {
		httputil.InternalError(w, "analytics", err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, report)
}

// getDialin serves the Dial-In page: the shot count n (default 5, one of
// 3, 5, 10), the bean choice and the machine.
func (h *Handlers) getDialin(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	n := 5
	if raw := v.Get("n"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || (parsed != 3 && parsed != 5 && parsed != 10) {
			httputil.WriteError(w, http.StatusBadRequest, "invalid n")
			return
		}
		n = parsed
	}
	machineID, err := machineParam(v.Get("machine"))
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	page, err := h.service.DialinPage(machineID, strings.TrimSpace(v.Get("bean")), n)
	if err != nil {
		httputil.InternalError(w, "analytics", err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, page)
}

// parseQuery reads days (default 30, one of 0/7/30/90), q (free text) and
// machine (id or "all", 0 = every machine).
func parseQuery(v url.Values) (Query, error) {
	q := Query{Days: 30, Text: strings.TrimSpace(v.Get("q"))}
	if raw := v.Get("days"); raw != "" {
		days, err := strconv.Atoi(raw)
		if err != nil || (days != 0 && days != 7 && days != 30 && days != 90) {
			return Query{}, errInvalidDays
		}
		q.Days = days
	}
	machineID, err := machineParam(v.Get("machine"))
	if err != nil {
		return Query{}, err
	}
	q.MachineID = machineID
	return q, nil
}

// machineParam reads the machine parameter: absent or "all" means every
// machine (0), else a positive integer.
func machineParam(raw string) (int64, error) {
	if raw == "" || raw == "all" {
		return 0, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 {
		return 0, errInvalidMachine
	}
	return n, nil
}

// getBeanRating serves one library bean's star rating on one machine for the
// bean card (#2389), with the bean comparison's rule.
func (h *Handlers) getBeanRating(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	bean, err := strconv.ParseInt(strings.TrimSpace(v.Get("bean")), 10, 64)
	if err != nil || bean <= 0 {
		httputil.WriteError(w, http.StatusBadRequest, "invalid bean")
		return
	}
	machineID, err := machineParam(v.Get("machine"))
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	rating, err := h.service.BeanRating(bean, machineID)
	if errors.Is(err, ErrBeanNotFound) {
		httputil.WriteError(w, http.StatusNotFound, "bean not found")
		return
	}
	if err != nil {
		httputil.InternalError(w, "analytics", err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, rating)
}

// getBeanCompare serves the library's bean comparison (#2382): two distinct
// library bean ids on one machine, the shared grinder, each side's shot
// figures, the best grind and the verdict.
func (h *Handlers) getBeanCompare(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	a, err := strconv.ParseInt(strings.TrimSpace(v.Get("a")), 10, 64)
	if err != nil || a <= 0 {
		httputil.WriteError(w, http.StatusBadRequest, "invalid bean")
		return
	}
	b, err := strconv.ParseInt(strings.TrimSpace(v.Get("b")), 10, 64)
	if err != nil || b <= 0 || b == a {
		httputil.WriteError(w, http.StatusBadRequest, "invalid bean")
		return
	}
	machineID, err := machineParam(v.Get("machine"))
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	comp, err := h.service.CompareBeans(a, b, machineID, h.combos, h.beans)
	if errors.Is(err, ErrBeanNotFound) {
		httputil.WriteError(w, http.StatusNotFound, "bean not found")
		return
	}
	if err != nil {
		httputil.InternalError(w, "analytics", err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, comp)
}
