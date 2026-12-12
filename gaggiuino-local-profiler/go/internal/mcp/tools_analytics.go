package mcp

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/analytics"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// get_analytics_summary is a compact, Go-computed aggregate over the shot
// history — deliberately not a port of the frontend analytics view. The
// aggregation is analytics.Summarize, which takes every figure the Statistics
// page also shows from the page's own report sections (#2382);
// getAnalyticsSummary reads the counted shots through the analytics package
// (aborted and date-unknown shots count nowhere, #2320) and applies the window.
//
// Beans group and filter by library bean id and days and weeks follow the
// app's local time zone (time.Local, set from TZ), the same rules as the app's
// statistics (#2319).
const defaultAnalyticsDays = 30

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
	AverageScore *float64 `json:"average_score,omitempty" jsonschema:"mean score of this bean's scored shots, a whole number as on the Statistics page"`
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
	AverageScore     *float64            `json:"average_score,omitempty" jsonschema:"mean GLP score over the scored shots, a whole number as on the Statistics page"`
	MedianScore      *float64            `json:"median_score,omitempty" jsonschema:"median GLP score over the scored shots"`
	AverageRating    *float64            `json:"average_rating,omitempty" jsonschema:"mean 1-5 star rating over the rated shots"`
	AverageRatio     *float64            `json:"average_ratio,omitempty" jsonschema:"the Statistics page's recipe ratio (as 1:X): mean yield over mean dose of the scored shots, to 0.1"`
	AverageDurationS *float64            `json:"average_duration_s,omitempty" jsonschema:"mean pump time of the scored shots, whole seconds, as on the Statistics page"`
	TopBeans         []analyticsBeanStat `json:"top_beans" jsonschema:"most-pulled beans, shot count descending; mixed shots count in the totals but in no bean row"`
	Weekly           []analyticsWeekStat `json:"weekly" jsonschema:"one entry per week that has shots, oldest first"`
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
	if deps.Shots == nil {
		return analyticsSummaryOutput{}, fmt.Errorf("shot history is not available")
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

	var lib analytics.LibrarySource
	if deps.Library != nil {
		lib = deps.Library
	}
	samples, err := analytics.NewService(deps.Shots, lib).Samples(in.MachineID, filter.matches)
	if err != nil {
		log.Printf("mcp: get_analytics_summary: %v", err)
		return analyticsSummaryOutput{}, fmt.Errorf("could not read shot history; try again")
	}

	sum := analytics.Summarize(samples, sinceSec, untilSec)
	out := analyticsSummaryOutput{
		Since:            since.UTC().Format(time.RFC3339),
		Until:            until.UTC().Format(time.RFC3339),
		ShotCount:        sum.ShotCount,
		AverageScore:     sum.AverageScore,
		MedianScore:      sum.MedianScore,
		AverageRating:    sum.AverageRating,
		AverageRatio:     sum.AverageRatio,
		AverageDurationS: sum.AverageDurationS,
		TopBeans:         make([]analyticsBeanStat, 0, len(sum.TopBeans)),
		Weekly:           make([]analyticsWeekStat, 0, len(sum.Weekly)),
	}
	for _, b := range sum.TopBeans {
		out.TopBeans = append(out.TopBeans, analyticsBeanStat{
			BeanID:       b.BeanID,
			Bean:         b.Bean,
			Shots:        b.Shots,
			AverageScore: b.AverageScore,
		})
	}
	for _, w := range sum.Weekly {
		out.Weekly = append(out.Weekly, analyticsWeekStat{
			WeekStart:    w.WeekStart,
			Shots:        w.Shots,
			AverageScore: w.AverageScore,
		})
	}
	return out, nil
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
