package mcp

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// get_analytics_summary is a compact, Go-computed aggregate over the shot
// history — deliberately not a port of the frontend analytics view. The
// aggregation itself is the pure aggregateAnalytics function below (unit-
// tested against a fixed sample set); getAnalyticsSummary only walks the
// page cursor, maps rows to samples and applies the window.
//
// Beans group and filter by library bean id and days and weeks follow the
// app's local time zone (time.Local, set from TZ), the same rules as the app's
// statistics (#2319).
const (
	defaultAnalyticsDays = 30
	maxTopBeans          = 10
)

type analyticsSummaryInput struct {
	Since     string `json:"since,omitempty" jsonschema:"start of the window, RFC 3339; defaults to 30 days before until"`
	Until     string `json:"until,omitempty" jsonschema:"end of the window (exclusive), RFC 3339; defaults to now"`
	MachineID int64  `json:"machine_id,omitempty" jsonschema:"only shots pulled on this machine id; omit or 0 for all machines"`
	Bean      string `json:"bean,omitempty" jsonschema:"exact bean (coffee) name, case-insensitive: the library bean's current name or the name on the shot; a mixed shot matches on any of its beans"`
	BeanID    int64  `json:"bean_id,omitempty" jsonschema:"only shots with this library bean id (see list_beans); a mixed shot matches on any of its beans; omit or 0 for all beans"`
}

type analyticsBeanStat struct {
	BeanID       *int64   `json:"bean_id,omitempty" jsonschema:"library bean id; omitted for a bean name that matches no library bean"`
	Bean         string   `json:"bean" jsonschema:"the library bean's current name, else the bean (coffee) name on the shot"`
	Shots        int      `json:"shots" jsonschema:"shots with this bean in the window"`
	AverageScore *float64 `json:"average_score,omitempty" jsonschema:"mean score of this bean's scored shots"`
}

type analyticsWeekStat struct {
	WeekStart    string   `json:"week_start" jsonschema:"Monday that starts the week, YYYY-MM-DD in the app's local time zone"`
	Shots        int      `json:"shots" jsonschema:"shots that week"`
	AverageScore *float64 `json:"average_score,omitempty" jsonschema:"mean score of that week's scored shots"`
}

type analyticsSummaryOutput struct {
	Since            string              `json:"since" jsonschema:"window start, RFC 3339"`
	Until            string              `json:"until" jsonschema:"window end (exclusive), RFC 3339"`
	ShotCount        int                 `json:"shot_count" jsonschema:"number of shots in the window"`
	AverageScore     *float64            `json:"average_score,omitempty" jsonschema:"mean GLP score over the scored shots"`
	MedianScore      *float64            `json:"median_score,omitempty" jsonschema:"median GLP score over the scored shots"`
	AverageRating    *float64            `json:"average_rating,omitempty" jsonschema:"mean 1-5 star rating over the rated shots"`
	AverageRatio     *float64            `json:"average_ratio,omitempty" jsonschema:"mean yield-to-dose ratio (as 1:X) over scored shots"`
	AverageDurationS *float64            `json:"average_duration_s,omitempty" jsonschema:"mean pump time, seconds, over timed shots"`
	TopBeans         []analyticsBeanStat `json:"top_beans" jsonschema:"most-pulled beans, shot count descending; mixed shots count in the totals but in no bean row"`
	Weekly           []analyticsWeekStat `json:"weekly" jsonschema:"one entry per week that has shots, oldest first"`
}

// analyticsSample is the subset of a shot the aggregation needs. Keeping it
// separate from shots.Shot makes the aggregation a pure function over a
// fixed sample set, independent of the database.
type analyticsSample struct {
	Timestamp int64
	Score     *int
	Rating    *int
	Ratio     *float64
	DurationS *float64
	// BeanKey groups the shot's bean ("id:<id>" or "name:<lower-cased name>");
	// empty for a mixed shot or a shot without a bean. BeanName is the row
	// label and BeanID the library id when the bean resolved to one.
	BeanKey  string
	BeanName string
	BeanID   *int64
}

func registerAnalyticsTools(srv *mcpsdk.Server, deps Deps) {
	mcpsdk.AddTool(srv, &mcpsdk.Tool{
		Name:        "get_analytics_summary",
		Title:       "Get analytics summary",
		Description: "Summarise the user's espresso shots over a time window (default the last 30 days): shot count, average and median score, average rating, average ratio and duration, the most-pulled beans with their average score, and a per-week series of shot count and average score. Beans are grouped by library bean, so a renamed bean keeps one row; weeks start on Monday in the app's local time zone. Optionally restrict to one machine and/or one bean (exact name or bean_id). Use this for trends instead of paging through list_shots.",
		Annotations: readOnlyAnnotations("Get analytics summary"),
		InputSchema: mustSchema[analyticsSummaryInput](),
	}, func(_ context.Context, _ *mcpsdk.CallToolRequest, in analyticsSummaryInput) (*mcpsdk.CallToolResult, analyticsSummaryOutput, error) {
		out, err := getAnalyticsSummary(deps, in)
		return nil, out, err
	})
}

func getAnalyticsSummary(deps Deps, in analyticsSummaryInput) (analyticsSummaryOutput, error) {
	svc := deps.Shots
	if svc == nil {
		return analyticsSummaryOutput{}, fmt.Errorf("shot history is not available")
	}
	var beans []library.Entity
	if deps.Library != nil {
		lib, err := deps.Library.GetLibrary()
		if err != nil {
			log.Printf("mcp: get_analytics_summary: reading library: %v", err)
			return analyticsSummaryOutput{}, fmt.Errorf("could not read the coffee library; try again")
		}
		beans = lib.Beans
	}
	until := time.Now().UTC()
	if strings.TrimSpace(in.Until) != "" {
		t, err := time.Parse(time.RFC3339, in.Until)
		if err != nil {
			return analyticsSummaryOutput{}, fmt.Errorf("invalid until %q: expected an RFC 3339 date-time such as 2026-01-31T00:00:00Z", in.Until)
		}
		until = t
	}
	since := until.AddDate(0, 0, -defaultAnalyticsDays)
	if strings.TrimSpace(in.Since) != "" {
		t, err := time.Parse(time.RFC3339, in.Since)
		if err != nil {
			return analyticsSummaryOutput{}, fmt.Errorf("invalid since %q: expected an RFC 3339 date-time such as 2026-01-31T00:00:00Z", in.Since)
		}
		since = t
	}
	if !since.Before(until) {
		return analyticsSummaryOutput{}, fmt.Errorf("since must be before until")
	}
	sinceSec, untilSec := since.Unix(), until.Unix()
	filter := analyticsBeanFilter{id: in.BeanID, name: strings.ToLower(strings.TrimSpace(in.Bean))}

	var samples []analyticsSample
	var cursor shots.Cursor
	for {
		page, err := svc.GetPage(cursor, shots.MaxPageLimit, in.MachineID)
		if err != nil {
			log.Printf("mcp: get_analytics_summary: reading shots: %v", err)
			return analyticsSummaryOutput{}, fmt.Errorf("could not read shot history; try again")
		}
		if len(page.Rows) == 0 {
			break
		}
		oldest := int64(0)
		for _, row := range page.Rows {
			ts, _ := row.Shot["timestamp"].(int64)
			oldest = ts
			if ts < sinceSec || ts >= untilSec {
				continue
			}
			if !filter.matches(row.Shot, beans) {
				continue
			}
			samples = append(samples, analyticsSampleOf(row, beans))
		}
		// Pages are newest-first: once the oldest row predates the window (or
		// the history is exhausted) nothing older can match.
		if !page.HasMore || oldest < sinceSec {
			break
		}
		cursor = page.NextCursor
	}

	out := aggregateAnalytics(samples, sinceSec, untilSec)
	out.Since = since.UTC().Format(time.RFC3339)
	out.Until = until.UTC().Format(time.RFC3339)
	return out, nil
}

func analyticsSampleOf(row shots.PageRow, beans []library.Entity) analyticsSample {
	ts, _ := row.Shot["timestamp"].(int64)
	s := analyticsSample{
		Timestamp: ts,
		Score:     row.Score,
	}
	s.BeanKey, s.BeanName, s.BeanID = analyticsBeanGroup(row.Shot, beans)
	if r, ok := ratingOf(row.Shot); ok {
		s.Rating = &r
	}
	m := shots.ComputeShotMetrics(row.Shot)
	s.Ratio = optionalFloat(m.HasRatio, m.Ratio)
	s.DurationS = optionalFloat(m.DurationSecs > 0, m.DurationSecs)
	return s
}

// analyticsBeanGroup is the group a shot's bean counts under, the rule of the
// app's statistics (analytics shared module _beanGroup, #1625): the resolved
// library bean's id with its current name as the label, else the
// lower-cased coffee name. A mixed shot names several beans, so it belongs to
// no bean row (#1837); a shot without a bean neither.
func analyticsBeanGroup(shot shots.Shot, beans []library.Entity) (key, name string, id *int64) {
	if shots.IsBeanMix(annotationMap(shot)) {
		return "", "", nil
	}
	coffee := annotationString(shot, "coffee")
	if bean := library.ResolveBeanForShot(shot, beans); bean != nil {
		bid := entityID(bean)
		name = entityStr(bean, "name")
		if name == "" {
			name = coffee
		}
		return fmt.Sprintf("id:%d", bid), name, &bid
	}
	if coffee == "" {
		return "", "", nil
	}
	return "name:" + strings.ToLower(coffee), coffee, nil
}

// analyticsBeanFilter is the summary's bean filter: id (bean_id) and name
// (bean, lower-cased and trimmed); zero values match every shot. A shot
// matches when one of its beans (the single bean, or any part of a mixed
// shot) has that library id and/or exactly that name, case-insensitive: the
// library bean's current name or the name on the shot. Unlike list_shots'
// substring search, "kenia" does not match "Kenia Decaf".
type analyticsBeanFilter struct {
	id   int64
	name string
}

func (f analyticsBeanFilter) matches(shot shots.Shot, beans []library.Entity) bool {
	if f.id == 0 && f.name == "" {
		return true
	}
	// One ref per bean: the annotation itself, or one per mixed-shot part
	// (whose own bean id counts even when the library no longer has it).
	type beanRef struct {
		ann map[string]any
		id  int64
	}
	ann := annotationMap(shot)
	refs := []beanRef{{ann: ann}}
	if parts := shots.BeanMix(ann); len(parts) > 0 {
		refs = refs[:0]
		for _, part := range parts {
			ref := beanRef{ann: map[string]any{"coffee": part.Coffee}}
			if part.BeanID != nil {
				ref.id = *part.BeanID
				ref.ann["beanId"] = *part.BeanID
			}
			refs = append(refs, ref)
		}
	}
	for _, ref := range refs {
		coffee, _ := ref.ann["coffee"].(string)
		id := ref.id
		names := []string{coffee}
		if bean := library.ResolveBeanForShot(shots.Shot{"annotation": ref.ann}, beans); bean != nil {
			id = entityID(bean)
			names = append(names, entityStr(bean, "name"))
		}
		if f.id != 0 && id != f.id {
			continue
		}
		if f.name == "" {
			return true
		}
		for _, n := range names {
			if strings.ToLower(strings.TrimSpace(n)) == f.name {
				return true
			}
		}
	}
	return false
}

// aggregateAnalytics is the pure aggregation: a summary over every sample
// whose timestamp falls in [sinceSec, untilSec). Deterministic output:
// top beans by count descending then name ascending, weekly buckets oldest
// first. Bean rows group by BeanKey; weeks are local (weekStartSeconds).
func aggregateAnalytics(samples []analyticsSample, sinceSec, untilSec int64) analyticsSummaryOutput {
	out := analyticsSummaryOutput{
		TopBeans: []analyticsBeanStat{},
		Weekly:   []analyticsWeekStat{},
	}
	var (
		scores                      []int
		ratingSum, ratioSum, durSum float64
		ratingN, ratioN, durN       int
		beanShots                   = map[string]int{}
		beanFirst                   = map[string]analyticsSample{}
		beanScoreSum, beanScoreN    = map[string]int{}, map[string]int{}
		weekShots                   = map[int64]int{}
		weekScoreSum, weekScoreN    = map[int64]int{}, map[int64]int{}
	)
	for _, s := range samples {
		if s.Timestamp < sinceSec || s.Timestamp >= untilSec {
			continue
		}
		out.ShotCount++
		if s.Score != nil {
			scores = append(scores, *s.Score)
		}
		if s.Rating != nil {
			ratingSum += float64(*s.Rating)
			ratingN++
		}
		if s.Ratio != nil {
			ratioSum += *s.Ratio
			ratioN++
		}
		if s.DurationS != nil {
			durSum += *s.DurationS
			durN++
		}
		if s.BeanKey != "" {
			if _, seen := beanFirst[s.BeanKey]; !seen {
				beanFirst[s.BeanKey] = s
			}
			beanShots[s.BeanKey]++
			if s.Score != nil {
				beanScoreSum[s.BeanKey] += *s.Score
				beanScoreN[s.BeanKey]++
			}
		}
		week := weekStartSeconds(s.Timestamp)
		weekShots[week]++
		if s.Score != nil {
			weekScoreSum[week] += *s.Score
			weekScoreN[week]++
		}
	}
	if len(scores) > 0 {
		out.AverageScore = ptrFloat(meanInts(scores))
		out.MedianScore = ptrFloat(medianInts(scores))
	}
	if ratingN > 0 {
		out.AverageRating = ptrFloat(ratingSum / float64(ratingN))
	}
	if ratioN > 0 {
		out.AverageRatio = ptrFloat(ratioSum / float64(ratioN))
	}
	if durN > 0 {
		out.AverageDurationS = ptrFloat(durSum / float64(durN))
	}

	// Top beans: count descending, then name and key ascending for
	// determinism. The label and id come from the first sample of the group
	// (pages are newest-first, so the newest shot's name for a name group).
	type beanCount struct {
		key, name string
		id        *int64
		count     int
	}
	beans := make([]beanCount, 0, len(beanShots))
	for key, count := range beanShots {
		first := beanFirst[key]
		beans = append(beans, beanCount{key: key, name: first.BeanName, id: first.BeanID, count: count})
	}
	sort.Slice(beans, func(i, j int) bool {
		if beans[i].count != beans[j].count {
			return beans[i].count > beans[j].count
		}
		if beans[i].name != beans[j].name {
			return beans[i].name < beans[j].name
		}
		return beans[i].key < beans[j].key
	})
	for i, b := range beans {
		if i >= maxTopBeans {
			break
		}
		stat := analyticsBeanStat{BeanID: b.id, Bean: b.name, Shots: b.count}
		if beanScoreN[b.key] > 0 {
			stat.AverageScore = ptrFloat(float64(beanScoreSum[b.key]) / float64(beanScoreN[b.key]))
		}
		out.TopBeans = append(out.TopBeans, stat)
	}

	// Weekly series, oldest first.
	weeks := make([]int64, 0, len(weekShots))
	for week := range weekShots {
		weeks = append(weeks, week)
	}
	sort.Slice(weeks, func(i, j int) bool { return weeks[i] < weeks[j] })
	for _, week := range weeks {
		stat := analyticsWeekStat{
			WeekStart: time.Unix(week, 0).In(time.Local).Format("2006-01-02"),
			Shots:     weekShots[week],
		}
		if weekScoreN[week] > 0 {
			stat.AverageScore = ptrFloat(float64(weekScoreSum[week]) / float64(weekScoreN[week]))
		}
		out.Weekly = append(out.Weekly, stat)
	}
	return out
}

// weekStartSeconds returns the Unix time of Monday 00:00 local time
// (time.Local, the app's time zone from TZ, #2274) of the week containing ts,
// the week the app's statistics show (#2319).
func weekStartSeconds(ts int64) int64 {
	t := time.Unix(ts, 0).In(time.Local)
	offsetDays := (int(t.Weekday()) + 6) % 7 // Monday == 0
	start := time.Date(t.Year(), t.Month(), t.Day()-offsetDays, 0, 0, 0, 0, time.Local)
	return start.Unix()
}

func meanInts(values []int) float64 {
	var sum int
	for _, v := range values {
		sum += v
	}
	return float64(sum) / float64(len(values))
}

func medianInts(values []int) float64 {
	sorted := make([]int, len(values))
	copy(sorted, values)
	sort.Ints(sorted)
	n := len(sorted)
	if n%2 == 1 {
		return float64(sorted[n/2])
	}
	return (float64(sorted[n/2-1]) + float64(sorted[n/2])) / 2
}

func ptrFloat(v float64) *float64 {
	return &v
}
