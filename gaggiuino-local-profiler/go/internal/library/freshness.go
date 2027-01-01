package library

import (
	"errors"
	"log"
	"maps"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// #2388: the bean freshness rule (#1835, #1977), defined once, on the server.
// GET /api/library serves every bean's roast age and freshness band, and on
// every frozen portion its own age and band; the bean
// comparison reads the same decorated beans. The browser only renders them.
//
// Resolution order: a valid per-bean "best for use" override (bestFromDays,
// bestUntilDays) replaces the peak band and keeps the level's degassing and
// fading bounds around it; otherwise a known roast level picks its window
// (the user's `bean_freshness_<level>` ui pref, else the built-in
// suggestion); otherwise the global window (`bean_freshness`, else the
// default set).

// FreshnessWindows are the band bounds in days since roast.
type FreshnessWindows struct {
	DegasUntil  int `json:"degasUntil"`
	PeakFrom    int `json:"peakFrom"`
	PeakUntil   int `json:"peakUntil"`
	FadingUntil int `json:"fadingUntil"`
}

// Freshness is a roast age judged against the bean's resolved windows.
type Freshness struct {
	AgeDays int              `json:"ageDays"`
	State   string           `json:"state"` // degassing | almost | peak | fading | old
	Windows FreshnessWindows `json:"windows"`
	Source  string           `json:"source"` // custom | level | global
	Level   *string          `json:"level"`
}

// FreshnessJudgement answers GET /api/library/freshness: the windows that
// apply to a library bean, a roast level or the global set, the built-in set
// they replace, and the band of an age when one is asked for. The shot page
// badge, the annotation's degassing tracker, the bean form's hint and the
// Settings card read it.
type FreshnessJudgement struct {
	State    *string          `json:"state"`
	Windows  FreshnessWindows `json:"windows"`
	Defaults FreshnessWindows `json:"defaults"`
	Source   string           `json:"source"`
	Level    *string          `json:"level"`
}

// maxFreshnessDay bounds every window day and override day.
const maxFreshnessDay = 365

var defaultFreshnessWindows = FreshnessWindows{DegasUntil: 4, PeakFrom: 7, PeakUntil: 21, FadingUntil: 35}

// defaultLevelFreshnessWindows are the built-in suggestions per roast level:
// darker roasts degas faster, so each step starts and ends its peak sooner.
var defaultLevelFreshnessWindows = map[string]FreshnessWindows{
	"light":        {DegasUntil: 14, PeakFrom: 21, PeakUntil: 45, FadingUntil: 70},
	"medium-light": {DegasUntil: 10, PeakFrom: 17, PeakUntil: 38, FadingUntil: 58},
	"medium":       {DegasUntil: 8, PeakFrom: 13, PeakUntil: 30, FadingUntil: 48},
	"medium-dark":  {DegasUntil: 6, PeakFrom: 10, PeakUntil: 24, FadingUntil: 38},
	"dark":         {DegasUntil: 5, PeakFrom: 8, PeakUntil: 18, FadingUntil: 30},
}

// FreshnessPrefs reads the ui prefs that hold the freshness windows. A nil
// source or a failed read gives nil, which means the built-in windows.
func FreshnessPrefs(get func() (map[string]any, error)) map[string]any {
	if get == nil {
		return nil
	}
	prefs, err := get()
	if err != nil {
		log.Printf("library: reading ui prefs for the bean freshness, using the built-in windows: %v", err)
		return nil
	}
	return prefs
}

// DecorateBeans returns beans with every read-time field GET /api/library
// serves: stock and bag status (decorateBeanStatus) plus the freshness.
func DecorateBeans(beans []Entity, doseRows []shots.AnnotatedDose, prefs map[string]any, now time.Time) []Entity {
	out := make([]Entity, len(beans))
	for i, b := range beans {
		out[i] = decorateBean(b, doseRows, beans, prefs, now)
	}
	return out
}

// decorateBean is one bean's decoration; allBeans resolves the dose rows.
func decorateBean(bean Entity, doseRows []shots.AnnotatedDose, allBeans []Entity, prefs map[string]any, now time.Time) Entity {
	return withFreshness(decorateBeanStatus(bean, doseRows, allBeans), prefs, now)
}

// withFreshness adds `freshness` to a bean decorateBeanStatus just copied
// (it changes that copy), and `ageDays` plus `freshness` (the band) to every
// frozen portion of every bag, read at now.
func withFreshness(bean Entity, prefs map[string]any, now time.Time) Entity {
	bag := flaggedCurrentBag(bean)
	roastDate := bagRoastDate(bean, bag)
	if days, ok := RoastAgeDays(roastDate, now); ok {
		f := resolveFreshness(days, bean, prefs)
		bean["freshness"] = &f
	}
	bags := bagsOf(bean)
	outBags := make([]any, len(bags))
	for i, raw := range bags {
		outBags[i] = raw
		b, _ := raw.(Entity)
		portions, _ := b["frozenPortions"].([]any)
		if len(portions) == 0 {
			continue
		}
		// Only the current bag may borrow the bean's own roast date.
		rd, _ := b["roastDate"].(string)
		if b["current"] == true {
			rd = roastDate
		}
		// A copy: decorateBeanStatus leaves an untracked bag as the stored one.
		nb := maps.Clone(b)
		nb["frozenPortions"] = decoratePortions(portions, rd, bean, prefs, now)
		outBags[i] = nb
	}
	if len(bags) > 0 {
		bean["bags"] = outBags
	}
	return bean
}

// decoratePortions returns copies of a bag's portions with their own age and
// band at now.
func decoratePortions(portions []any, roastDate string, bean Entity, prefs map[string]any, now time.Time) []any {
	out := make([]any, len(portions))
	for i, raw := range portions {
		portion, _ := raw.(Entity)
		if portion == nil {
			out[i] = raw
			continue
		}
		np := maps.Clone(portion)
		if days, ok := frozenPortionAgeDays(roastDate, readPortion(portion), now.UnixMilli()); ok {
			np["ageDays"] = days
			np["freshness"] = resolveFreshness(days, bean, prefs).State
		}
		out[i] = np
	}
	return out
}

// flaggedCurrentBag is the decorated bean's bag flagged current, else nil
// (unlike currentBag, no fallback for an untracked bean: the bean sheet
// reads the flag the same way).
func flaggedCurrentBag(bean Entity) Entity {
	for _, raw := range bagsOf(bean) {
		if bag, _ := raw.(Entity); bag != nil && bag["current"] == true {
			return bag
		}
	}
	return nil
}

// bagRoastDate is the bag's roast date, else the bean's own.
func bagRoastDate(bean, bag Entity) string {
	if rd, _ := bag["roastDate"].(string); rd != "" {
		return rd
	}
	rd, _ := bean["roastDate"].(string)
	return rd
}

// resolveFreshness judges a roast age for the bean's roast level and its
// optional override.
func resolveFreshness(days int, bean Entity, prefs map[string]any) Freshness {
	level, _ := bean["roastLevel"].(string)
	if !roastLevels[level] {
		level = ""
	}
	w := freshnessWindowsFor(prefs, level)
	source := "global"
	if level != "" {
		source = "level"
	}
	from, okFrom := freshnessDay(bean["bestFromDays"])
	until, okUntil := freshnessDay(bean["bestUntilDays"])
	if okFrom && okUntil && from >= 1 && from < until {
		w = FreshnessWindows{
			DegasUntil:  max(0, min(w.DegasUntil, from-1)),
			PeakFrom:    from,
			PeakUntil:   until,
			FadingUntil: max(until, min(maxFreshnessDay, max(w.FadingUntil, until+1))),
		}
		source = "custom"
	}
	f := Freshness{AgeDays: days, State: freshnessBand(days, w), Windows: w, Source: source}
	if level != "" {
		f.Level = &level
	}
	return f
}

// freshnessWindowsFor is the user's window set for a known roast level, else
// the level's suggestion; without a level the global set, else the default.
func freshnessWindowsFor(prefs map[string]any, level string) FreshnessWindows {
	if w, ok := validWindows(prefs[freshnessPrefKey(level)]); ok {
		return w
	}
	if level != "" {
		return defaultLevelFreshnessWindows[level]
	}
	return defaultFreshnessWindows
}

// freshnessPrefKey is the ui pref holding a level's window set
// (`bean_freshness_medium_light`), or the global set's for "".
func freshnessPrefKey(level string) string {
	if level == "" {
		return "bean_freshness"
	}
	return "bean_freshness_" + strings.ReplaceAll(level, "-", "_")
}

// freshnessWindowFields are the window days in band order with the code
// prefix that names each one's field in the Settings card (#2417).
var freshnessWindowFields = [4]struct{ key, code string }{
	{"degasUntil", "degas_until"},
	{"peakFrom", "peak_from"},
	{"peakUntil", "peak_until"},
	{"fadingUntil", "fading_until"},
}

// checkWindows is the one rule for a window set, used for the stored sets
// (validWindows) and the Settings save (putFreshness, #2417): four whole days
// from 1 to maxFreshnessDay, strictly ascending. A broken set gives the code
// of its first broken day in band order: "<field>_range" for a missing,
// non-whole or out-of-range day, "<field>_order" for a day not after the one
// before it.
func checkWindows(raw any) (FreshnessWindows, string) {
	m, _ := raw.(map[string]any)
	var d [4]int
	for i, f := range freshnessWindowFields {
		v, ok := freshnessDay(m[f.key])
		if !ok || v < 1 {
			return FreshnessWindows{}, f.code + "_range"
		}
		if i > 0 && v <= d[i-1] {
			return FreshnessWindows{}, f.code + "_order"
		}
		d[i] = v
	}
	return FreshnessWindows{DegasUntil: d[0], PeakFrom: d[1], PeakUntil: d[2], FadingUntil: d[3]}, ""
}

// validWindows reads one stored window set. A broken set is rejected as a
// whole: a half-applied set would shift bands the user never touched.
func validWindows(raw any) (FreshnessWindows, bool) {
	w, code := checkWindows(raw)
	return w, code == ""
}

// freshnessDay reads a window or override day: a whole number (JSON numbers
// arrive as float64) from 0 to maxFreshnessDay.
func freshnessDay(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		if n != math.Trunc(n) || n < 0 || n > maxFreshnessDay {
			return 0, false
		}
		return int(n), true
	case int:
		if n < 0 || n > maxFreshnessDay {
			return 0, false
		}
		return n, true
	case int64:
		if n < 0 || n > maxFreshnessDay {
			return 0, false
		}
		return int(n), true
	}
	return 0, false
}

// freshnessBand is the band a roast age falls in.
func freshnessBand(days int, w FreshnessWindows) string {
	switch {
	case days < w.DegasUntil:
		return "degassing"
	case days < w.PeakFrom:
		return "almost"
	case days <= w.PeakUntil:
		return "peak"
	case days <= w.FadingUntil:
		return "fading"
	}
	return "old"
}

// judgeFreshness resolves the windows for bean (a library bean, or a stand-in
// carrying only a roastLevel) and bands days when it is given.
func judgeFreshness(days *int, bean Entity, prefs map[string]any) FreshnessJudgement {
	f := resolveFreshness(0, bean, prefs)
	j := FreshnessJudgement{Windows: f.Windows, Defaults: defaultFreshnessWindows, Source: f.Source, Level: f.Level}
	if f.Level != nil {
		j.Defaults = defaultLevelFreshnessWindows[*f.Level]
	}
	if days != nil {
		state := freshnessBand(*days, f.Windows)
		j.State = &state
	}
	return j
}

// getFreshness serves GET /api/library/freshness. `bean` is a library bean id
// (its roast level and override decide; an id the library does not hold reads
// as the global set), else `level` is a roast level, else the global set
// applies; `days` (0..730) adds its band.
func (h *Handlers) getFreshness(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var days *int
	if raw := q.Get("days"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > maxRoastAgeDays {
			writeError(w, http.StatusBadRequest, "invalid days")
			return
		}
		days = &n
	}
	bean := Entity{}
	if raw := q.Get("bean"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "invalid bean")
			return
		}
		lib, err := h.repo.GetLibrary()
		if err != nil {
			internalError(w, err)
			return
		}
		if found := findBean(lib.Beans, beanQuery{id: id, hasID: true}); found != nil {
			bean = found
		}
	} else if level := q.Get("level"); level != "" {
		if !roastLevels[level] {
			writeError(w, http.StatusBadRequest, "invalid level")
			return
		}
		bean = Entity{"roastLevel": level}
	}
	writeJSON(w, http.StatusOK, judgeFreshness(days, bean, FreshnessPrefs(h.freshnessPrefs)))
}

// putFreshness serves PUT /api/library/freshness (#2417): the Settings card
// saves the global window set (no `level`) or a roast level's. The set is
// checked by the rule the stored sets are read with (checkWindows); a broken
// set answers 400 with the code of its first broken day so the card marks
// that field. A valid set is stored under its ui pref and the answer is the
// scope's judgement (windows, built-in set, source), which the card refills
// from.
func (h *Handlers) putFreshness(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeJSONBody(w, r)
	if !ok {
		return
	}
	level := ""
	switch v := body["level"].(type) {
	case nil:
	case string:
		if v != "" && !roastLevels[v] {
			writeError(w, http.StatusBadRequest, "invalid level")
			return
		}
		level = v
	default:
		writeError(w, http.StatusBadRequest, "invalid level")
		return
	}
	windows, code := checkWindows(map[string]any(body))
	if code != "" {
		httputil.WriteValidationError(w, &ValidationError{Message: "invalid freshness windows", Code: code})
		return
	}
	if h.freshnessSave == nil {
		internalError(w, errors.New("no ui prefs store for the freshness windows"))
		return
	}
	if err := h.freshnessSave(freshnessPrefKey(level), map[string]any{
		"degasUntil":  windows.DegasUntil,
		"peakFrom":    windows.PeakFrom,
		"peakUntil":   windows.PeakUntil,
		"fadingUntil": windows.FadingUntil,
	}); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, judgeFreshness(nil, Entity{"roastLevel": level}, FreshnessPrefs(h.freshnessPrefs)))
}

// deleteFreshness serves DELETE /api/library/freshness (#2427): the
// Settings reset removes the stored window set of a roast level (`level`)
// or the global set (no level), so the built-in set applies again and a
// later change of the defaults reaches this user. Answers the scope's
// judgement like the save.
func (h *Handlers) deleteFreshness(w http.ResponseWriter, r *http.Request) {
	level := r.URL.Query().Get("level")
	if level != "" && !roastLevels[level] {
		writeError(w, http.StatusBadRequest, "invalid level")
		return
	}
	if h.freshnessSave == nil {
		internalError(w, errors.New("no ui prefs store for the freshness windows"))
		return
	}
	if err := h.freshnessSave(freshnessPrefKey(level), nil); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, judgeFreshness(nil, Entity{"roastLevel": level}, FreshnessPrefs(h.freshnessPrefs)))
}
