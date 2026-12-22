package main

import (
	"log"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/sse"
)

// #2481: a shot's bean age is served as its stored beanAgeDays; the browser
// computes none. A library edit (a corrected roast date, a bag's openedAt, a
// freeze or a thaw) can change the age of shots saved before it, so after
// every library change the stored ages are re-derived with the shared rule.
// RecomputeStoredBeanAges rewrites only rows that differ and keeps the stored
// value of a shot whose bean no longer resolves. When any row changed, `shots`
// is published, so every open page, the editing one included, refetches its
// list. A burst of changes runs one pass, beanAgeRefreshWait after the last.
const beanAgeRefreshWait = 2 * time.Second

// startBeanAgeRefresher runs the pass after each burst of `library` (or
// `all`) data changes published on hub. The returned stop ends it.
func startBeanAgeRefresher(hub *sse.Hub, changes *sse.DataChanges, repo *shots.Repository,
	load func() (func(shots.Annotation, int64) (int, bool), error), wait time.Duration) (stop func()) {
	events, unsubscribe := hub.Subscribe()
	httputil.SafeGo("bean ages: refresher", func() {
		var timer *time.Timer
		for ev := range events {
			if !isLibraryChange(ev) {
				continue
			}
			if timer != nil {
				timer.Stop()
			}
			timer = time.AfterFunc(wait, func() {
				httputil.SafeCall("bean ages: refresh", func() { refreshStoredBeanAges(changes, repo, load) })
			})
		}
		if timer != nil {
			timer.Stop()
		}
	})
	return unsubscribe
}

// isLibraryChange reports whether ev is a data change that can move a shot's
// bean age: any library write, or `all` (a restore).
func isLibraryChange(ev sse.Event) bool {
	if ev.Type != sse.EventDataChanged {
		return false
	}
	dc, ok := ev.Data.(sse.DataChanged)
	return ok && (dc.Kind == "library" || dc.Kind == sse.KindAll)
}

// refreshStoredBeanAges is one pass: load the library's age function,
// re-derive the stored ages, publish `shots` when any row changed. Errors are
// logged; the next library change tries again.
func refreshStoredBeanAges(changes *sse.DataChanges, repo *shots.Repository,
	load func() (func(shots.Annotation, int64) (int, bool), error)) {
	fn, err := load()
	if err != nil {
		log.Printf("bean ages: library unavailable, stored ages stay until the next library change: %v", err)
		return
	}
	if fn == nil {
		return
	}
	changed, err := repo.RecomputeStoredBeanAges(fn)
	if err != nil {
		log.Printf("bean ages: re-deriving the stored shot ages: %v", err)
		return
	}
	if changed > 0 {
		changes.Publish("shots", "", "")
	}
}
