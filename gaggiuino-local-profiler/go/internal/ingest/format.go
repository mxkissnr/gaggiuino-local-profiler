package ingest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

const (
	maxShotIDLen      = 64
	maxProfileNameLen = 200
	maxFirmwareLen    = 64
	maxDurationS      = 600
	maxEnergyWh       = 1000
	minSamples        = 2
	maxSamples        = 5000
	maxProblems       = 50
)

// series are the sample series of the format: the field a firmware sends, the
// GLP datapoint it becomes and the values that can be real. A small negative
// reading is sensor noise and allowed.
var series = []struct {
	field, datapoint string
	min, max         float64
}{
	{"pressureBar", "pressure", -1, 25},
	{"flowMlS", "pumpFlow", -5, 50},
	{"temperatureC", "temperature", -10, 200},
	{"weightG", "shotWeight", -500, 2000},
}

// problem is one thing wrong with a request, told so that a developer, or the
// AI assistant writing the firmware, can fix it from the answer alone.
type problem struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// parsed is a request that passed every check.
type parsed struct {
	externalID, contentHash string
	shot                    shots.Shot
}

type parser struct {
	problems []problem
	ignored  []string
}

func (p *parser) fail(field, format string, args ...any) {
	if len(p.problems) < maxProblems {
		p.problems = append(p.problems, problem{field, fmt.Sprintf(format, args...)})
	}
}

// object reads raw as an object, notes the fields the format does not know and
// drops the null ones: null means "not measured", the same as leaving it out.
func (p *parser) object(raw json.RawMessage, field string, known ...string) map[string]json.RawMessage {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		p.fail(field, "must be a JSON object")
		return nil
	}
	isKnown := map[string]bool{}
	for _, k := range known {
		isKnown[k] = true
	}
	prefix := ""
	if field != "" {
		prefix = field + "."
	}
	for k, v := range obj {
		if !isKnown[k] {
			if len(p.ignored) < maxProblems && utf8.RuneCountInString(k) <= maxFirmwareLen {
				p.ignored = append(p.ignored, prefix+k)
			}
			delete(obj, k)
		} else if string(v) == "null" {
			delete(obj, k)
		}
	}
	return obj
}

func (p *parser) text(raw json.RawMessage, field string, maxLen int) string {
	if raw == nil {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		p.fail(field, "must be a string in quotes")
		return ""
	}
	if utf8.RuneCountInString(s) > maxLen {
		p.fail(field, "must be at most %d characters", maxLen)
		return ""
	}
	for _, c := range s {
		if unicode.IsControl(c) {
			p.fail(field, "must not contain control characters")
			return ""
		}
	}
	return s
}

func (p *parser) number(raw json.RawMessage, field string, lo, hi float64) (float64, bool) {
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil {
		p.fail(field, "must be a number")
		return 0, false
	}
	if v < lo || v > hi {
		p.fail(field, "must be between %g and %g, got %g", lo, hi, v)
		return 0, false
	}
	return v, true
}

// samples reads one series. Only the first wrong value of a series is named.
func (p *parser) samples(raw json.RawMessage, field string, lo, hi float64) []*float64 {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		p.fail(field, "must be a list of numbers")
		return nil
	}
	if len(items) > maxSamples {
		p.fail(field, "must have at most %d values, got %d", maxSamples, len(items))
		return nil
	}
	out := make([]*float64, len(items))
	for i, item := range items {
		if string(item) == "null" {
			continue
		}
		v, ok := p.number(item, fmt.Sprintf("%s[%d]", field, i), lo, hi)
		if !ok {
			return nil
		}
		out[i] = &v
	}
	return out
}

// parse checks a request body against the format and builds the GLP shot. It
// goes through the whole body, so one answer names every problem. now is the
// time of arrival. The result is nil when there is a problem.
func parse(body json.RawMessage, now time.Time) (*parsed, []problem, []string) {
	p := &parser{}
	root := p.object(body, "", "shotId", "startedAt", "durationS", "profileName", "firmware", "samples", "energyWh")
	if root == nil {
		p.problems[0].Field = "body"
		return nil, p.problems, nil
	}

	id := p.text(root["shotId"], "shotId", maxShotIDLen)
	if root["shotId"] == nil || string(root["shotId"]) == `""` {
		p.fail("shotId", "is required: your own id of this shot, unique for this machine for ever")
	}

	var duration float64
	if root["durationS"] == nil {
		p.fail("durationS", "is required: how long the shot took, in seconds")
	} else if v, ok := p.number(root["durationS"], "durationS", 0, maxDurationS); ok && v == 0 {
		p.fail("durationS", "must be greater than 0")
	} else {
		duration = v
	}

	started := now.Add(-time.Duration(duration * float64(time.Second)))
	if raw := root["startedAt"]; raw != nil {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			p.fail("startedAt", `must be a string like "2026-01-31T08:15:00Z"`)
		} else if at, err := time.Parse(time.RFC3339, s); err != nil {
			p.fail("startedAt", `must be a date and time with time zone like "2026-01-31T08:15:00Z"`)
		} else if at.Year() < 2020 || at.After(now.Add(24*time.Hour)) {
			p.fail("startedAt", "is not a plausible time; leave it out when the machine's clock is not set")
		} else {
			started = at
		}
	}

	shot := shots.Shot{"machineType": machines.TypeOther, "timestamp": started.Unix(), "duration": tenths(duration)}
	if name := p.text(root["profileName"], "profileName", maxProfileNameLen); name != "" {
		shot["profileName"] = name
	}
	if raw := root["firmware"]; raw != nil {
		fw := p.object(raw, "firmware", "name", "version")
		name := p.text(fw["name"], "firmware.name", maxFirmwareLen)
		version := p.text(fw["version"], "firmware.version", maxFirmwareLen)
		if name != "" {
			shot["firmwareName"] = name
		}
		if version != "" {
			shot["glpFirmwareVersion"] = version
		}
	}
	if raw := root["energyWh"]; raw != nil {
		if wh, ok := p.number(raw, "energyWh", 0, maxEnergyWh); ok {
			// The facts shots.ShotEnergyOf reads, as the live poll stamps them.
			shot["glpEnergy"] = map[string]any{
				"startWh": 0.0, "endWh": wh,
				"startAt": started.UnixMilli(), "endAt": started.UnixMilli() + int64(duration*1000),
			}
		}
	}

	datapoints, content := p.datapoints(root["samples"], duration)
	sort.Strings(p.ignored)
	if len(p.problems) > 0 {
		return nil, p.problems, p.ignored
	}
	shot["datapoints"] = datapoints
	return &parsed{externalID: id, contentHash: content, shot: shot}, nil, p.ignored
}

// datapoints turns the samples into GLP's series, in tenths of the unit, and
// returns the hash that recognises the same shot sent again. A series the
// machine does not measure stays out, so nothing reads it as 0.
func (p *parser) datapoints(raw json.RawMessage, duration float64) (map[string]any, string) {
	if raw == nil {
		p.fail("samples", "is required: an object with timeS and at least one more series")
		return nil, ""
	}
	known := []string{"timeS"}
	for _, s := range series {
		known = append(known, s.field)
	}
	obj := p.object(raw, "samples", known...)
	if obj == nil {
		return nil, ""
	}
	if obj["timeS"] == nil {
		p.fail("samples.timeS", "is required: the time of every sample in seconds since the start of the shot")
		return nil, ""
	}
	times := p.samples(obj["timeS"], "samples.timeS", 0, maxDurationS)
	if times == nil {
		return nil, ""
	}
	if len(times) < minSamples {
		p.fail("samples.timeS", "must have at least %d values", minSamples)
	}
	for i, t := range times {
		if t == nil {
			p.fail(fmt.Sprintf("samples.timeS[%d]", i), "must not be null")
			break
		}
		if i > 0 && *t < *times[i-1] {
			p.fail(fmt.Sprintf("samples.timeS[%d]", i), "must not be smaller than the value before it")
			break
		}
	}

	out := map[string]any{"timeInShot": allTenths(times)}
	sent := map[string][]*float64{"timeS": times, "durationS": {&duration}}
	present := 0
	for _, s := range series {
		if obj[s.field] == nil {
			continue
		}
		present++
		field := "samples." + s.field
		vals := p.samples(obj[s.field], field, s.min, s.max)
		if vals == nil {
			continue
		}
		if len(vals) != len(times) {
			p.fail(field, "must have as many values as timeS (%d), got %d; use null for a missing reading", len(times), len(vals))
			continue
		}
		out[s.datapoint], sent[s.field] = allTenths(vals), vals
	}
	if present == 0 {
		p.fail("samples", "needs at least one series besides timeS: pressureBar, flowMlS, temperatureC or weightG")
	}
	b, err := json.Marshal(sent)
	if err != nil { // cannot happen: finite numbers only
		p.fail("samples", "cannot be read")
		return nil, ""
	}
	sum := sha256.Sum256(b)
	return out, hex.EncodeToString(sum[:])
}

func tenths(v float64) int64 { return int64(math.Round(v * 10)) }

func allTenths(vals []*float64) []any {
	out := make([]any, len(vals))
	for i, v := range vals {
		if v != nil {
			out[i] = tenths(*v)
		}
	}
	return out
}
