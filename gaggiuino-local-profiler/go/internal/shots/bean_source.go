package shots

import (
	"log"
	"sync"
	"sync/atomic"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/grindscale"
)

// The bean target a shot was brewed against lives in internal/library, but
// this package can't import it (library imports shots). cmd/server installs a
// loader here at startup via SetBeanSource; everything else falls back to the
// generic fixed bands when no source is set, exactly as before.

// beanLookup resolves one shot to its library bean's target fields, or nil.
type beanLookup func(Shot) *Bean

// beanSourceFn is the shape cmd/server installs: it loads whatever a lookup
// needs (the bean list) once and returns a per-shot lookup over that
// snapshot. Kept as a plain func type (not a named one) so SetBeanSource's
// exported signature and the stored pointer share the exact type — a named
// result type would not be convertible from the caller's literal.
var beanSource atomic.Pointer[func() (func(Shot) *Bean, error)]

// beanSourceErrOnce logs a failing source only once — a DB read error would
// otherwise print on every request without ever being actionable.
var beanSourceErrOnce sync.Once

// SetBeanSource installs the process-wide bean source. It is intended to be
// called once at startup; passing nil restores the no-source behaviour
// (generic bands), which tests and tools rely on.
func SetBeanSource(fn func() (func(Shot) *Bean, error)) {
	if fn == nil {
		beanSource.Store(nil)
		return
	}
	beanSource.Store(&fn)
}

// loadBeanLookup calls the installed source once, returning a per-shot
// lookup. No source, a nil lookup, or an error all yield a lookup that
// returns nil — the shot is scored against the generic bands and the request
// never fails over a bean-lookup problem.
func loadBeanLookup() beanLookup {
	src := beanSource.Load()
	if src == nil {
		return func(Shot) *Bean { return nil }
	}
	lookup, err := (*src)()
	if err != nil {
		beanSourceErrOnce.Do(func() {
			log.Printf("shots: bean source unavailable, scoring against generic bands: %v", err)
		})
		return func(Shot) *Bean { return nil }
	}
	if lookup == nil {
		return func(Shot) *Bean { return nil }
	}
	return lookup
}

// timeTargetLookup loads the profile time windows once (#1504); a service
// without a repository scores without windows.
func (s *Service) timeTargetLookup() func(Shot) *TimeTarget {
	if s == nil || s.repo == nil {
		return func(Shot) *TimeTarget { return nil }
	}
	return s.repo.loadTimeTargetLookup()
}

// DetailScorer returns a per-shot ScoreDetail function that resolves each
// shot's bean and profile time window through one load each, scoring with
// the active score model resolved once here (#1922, #1504). Callers scoring
// many shots in one request should call this once and reuse the result,
// instead of ComputeScoreDetail per shot (which reloads the bean list and
// the windows each time). The resolved window is handed back on the detail
// so the response can report it.
func (s *Service) DetailScorer() func(Shot) ScoreDetail {
	return s.detailScorer(loadBeanLookup())
}

// detailScorer is DetailScorer over a bean lookup the caller already loaded,
// so GET /api/shots/{id} reads the library once for the comparable shot and
// both scores (#2480).
func (s *Service) detailScorer(lookup beanLookup) func(Shot) ScoreDetail {
	times := s.timeTargetLookup()
	model := activeScoreModel()
	return func(shot Shot) ScoreDetail {
		targets := ScoreTargets{Bean: lookup(shot), Time: times(shot)}
		detail := model.Score(shot, targets)
		detail.TimeTarget, detail.Bean = targets.Time, targets.Bean
		return detail
	}
}

// Scorer returns the score-only counterpart of DetailScorer — the same one
// bean load, reduced to the ScoreDetail's Score.
func (s *Service) Scorer() func(Shot) *int {
	detail := s.DetailScorer()
	return func(shot Shot) *int {
		return detail(shot).Score
	}
}

// grinderScaleSource resolves a grinder's scale (#1961) from internal/library,
// which this package can't import, the same way beanSource does. cmd/server
// installs it at startup; without one every grinder counts as having no scale.
// A shot's grinder is resolved by its stored grinderId when it has one, else
// by name (#2328).
var grinderScaleSource atomic.Pointer[func(grinderID int64, grinder string) *grindscale.Scale]

// SetGrinderScaleSource installs the process-wide grinder-scale source; nil
// restores the no-source behaviour.
func SetGrinderScaleSource(fn func(grinderID int64, grinder string) *grindscale.Scale) {
	if fn == nil {
		grinderScaleSource.Store(nil)
		return
	}
	grinderScaleSource.Store(&fn)
}

func loadGrinderScale(grinderID int64, grinder string) *grindscale.Scale {
	src := grinderScaleSource.Load()
	if src == nil {
		return nil
	}
	return (*src)(grinderID, grinder)
}

// grindNormalizerSource resolves a grinder's zero-point mapping (#2311) from
// internal/library, the same injection as grinderScaleSource. The returned
// func moves a setting recorded at shotUnixSec to the grinder's current zero
// point; nil means the grinder has no zero-point history (or no source is
// installed) and settings compare as recorded.
var grindNormalizerSource atomic.Pointer[func(grinderID int64, grinder string) func(position float64, shotUnixSec int64) float64]

// SetGrindNormalizerSource installs the process-wide zero-point source; nil
// restores the no-source behaviour.
func SetGrindNormalizerSource(fn func(grinderID int64, grinder string) func(position float64, shotUnixSec int64) float64) {
	if fn == nil {
		grindNormalizerSource.Store(nil)
		return
	}
	grindNormalizerSource.Store(&fn)
}
