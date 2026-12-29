// Package analytics computes the shot statistics of the Statistics page and
// the MCP analytics tool with one set of rules (#2320): beans group by
// library bean id, local days and weeks follow time.Local (#2274), and an
// aborted (#2272) or date-unknown (#2278) shot counts in no figure. Every
// statistic reads Samples, built in one streamed pass over the history.
package analytics

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/grindscale"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// ShotSource is the one shot read the statistics need; *shots.Service
// implements it.
type ShotSource interface {
	EachScoredExcludingTrash(lookup func(shots.Shot) *shots.Bean, fn func(shot shots.Shot, score *int) error) error
}

// LibrarySource reads the coffee library; *library.Repository implements it.
type LibrarySource interface {
	GetLibrary() (library.Library, error)
}

// Service computes the statistics. A nil library source means no library
// beans: every bean then groups by the name on the shot.
type Service struct {
	shots   ShotSource
	library LibrarySource
	energy  EnergySource   // nil: no energy section, see WithEnergy
	cache   *samplesCache // nil: no samples cache, see WithCache
}

// NewService returns a Service reading shotSource and lib (lib may be nil).
func NewService(shotSource ShotSource, lib LibrarySource) *Service {
	return &Service{shots: shotSource, library: lib}
}

// readLibrary is the coffee library; an empty one without a library source.
func (s *Service) readLibrary() (library.Library, error) {
	if s.library == nil {
		return library.Library{}, nil
	}
	lib, err := s.library.GetLibrary()
	if err != nil {
		return library.Library{}, fmt.Errorf("analytics: reading library: %w", err)
	}
	return lib, nil
}

// Sample is the part of one shot the statistics read.
type Sample struct {
	ID        int64  // shot id
	Timestamp int64  // Unix seconds
	MachineID int64  // 1 when the shot carries none
	Profile   string // profile.name, else top-level profileName
	Coffee    string // bean name on the annotation
	Score     *int
	Rating    *int
	TasteTag  string   // known taste tag, "" for none
	Dose      *float64 // dose in grams from shots.ComputeShotMetrics
	Yield     *float64 // yield in grams from shots.ComputeShotMetrics
	Ratio     *float64 // yield / dose from shots.ComputeShotMetrics
	DurationS *float64
	Grind     string   // the stored grind setting as text, "" when absent
	GrindNum  *float64 // the grind position without a scale, nil when unreadable
	// BeanKey groups the shot's bean ("id:<id>" or "name:<lower-cased name>");
	// empty for a mixed shot or a shot without a bean. BeanName is the row
	// label and BeanID the library id when the bean resolved to one.
	BeanKey  string
	BeanName string
	BeanID   *int64
	// Grinder is the free-text grinder name on the annotation, "" without
	// one. Basket and PuckScreen carry the annotation's library id as decimal
	// text (Key, "" when unset) and that entry's name (Name, "" when the
	// entry is gone or unnamed), the _equipmentName lookup.
	Grinder        string
	BasketKey      string
	BasketName     string
	PuckScreenKey  string
	PuckScreenName string
	// TempStability is the shot's temperature stability (mean absolute
	// deviation from target), nil without a usable temperature pair.
	TempStability *float64
}

// Samples returns one Sample per counted shot of machineID (0 = every
// machine), oldest first. keep, when non-nil, sees the raw shot and the
// library beans and drops the shot when it returns false.
//
// With a cache (see WithCache) and no keep filter, the samples of the last
// pass are reused while the database version stays the same. The cached pass
// covers every machine, so the grinder spelling shown is picked among all
// machines' shots rather than only the selected machine's; the answers are
// the same otherwise.
func (s *Service) Samples(machineID int64, keep func(shot shots.Shot, beans []library.Entity) bool) ([]Sample, error) {
	if s.cache != nil && keep == nil {
		return s.cache.samples(func() ([]Sample, error) {
			return s.pass(0, nil)
		}, machineID)
	}
	return s.pass(machineID, keep)
}

// pass runs the streamed read of the shots and builds their samples.
func (s *Service) pass(machineID int64, keep func(shot shots.Shot, beans []library.Entity) bool) ([]Sample, error) {
	lib, err := s.readLibrary()
	if err != nil {
		return nil, err
	}
	beans := lib.Beans
	samples := []Sample{}
	spelling := map[string]string{} // lower-case grinder name -> name shown
	for _, g := range lib.Grinders {
		if name, _ := g["name"].(string); strings.TrimSpace(name) != "" {
			spelling[strings.ToLower(strings.TrimSpace(name))] = strings.TrimSpace(name)
		}
	}
	err = s.shots.EachScoredExcludingTrash(
		func(shot shots.Shot) *shots.Bean { return library.ScoreBean(shot, beans) },
		func(shot shots.Shot, score *int) error {
			if !shot.CountsInStatistics() {
				return nil
			}
			if machineID != 0 && machineOf(shot) != machineID {
				return nil
			}
			if keep != nil && !keep(shot, beans) {
				return nil
			}
			sample := sampleOf(shot, score, lib)
			// One grinder in different spellings is one grinder.
			key := strings.ToLower(sample.Grinder)
			if _, known := spelling[key]; !known {
				spelling[key] = sample.Grinder
			}
			sample.Grinder = spelling[key]
			samples = append(samples, sample)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("analytics: reading shots: %w", err)
	}
	return samples, nil
}

// sampleOf copies what the statistics need out of shot, which is only valid
// during the EachScoredExcludingTrash callback.
func sampleOf(shot shots.Shot, score *int, lib library.Library) Sample {
	ann := shot.Annotation()
	s := Sample{
		ID:        int64Of(shot["id"]),
		Timestamp: int64Of(shot["timestamp"]),
		MachineID: machineOf(shot),
		Profile:   profileOf(shot),
		Coffee:    ann.Coffee,
	}
	if score != nil {
		v := *score
		s.Score = &v
	}
	if ann.Rating != 0 {
		s.Rating = &ann.Rating
	}
	s.TasteTag = ann.TasteTag
	m := shots.ComputeShotMetrics(shot)
	if m.HasDose {
		v := m.DoseG
		s.Dose = &v
	}
	if m.HasYield {
		v := m.YieldG
		s.Yield = &v
	}
	if m.HasRatio {
		v := m.Ratio
		s.Ratio = &v
	}
	if m.DurationSecs > 0 {
		v := m.DurationSecs
		s.DurationS = &v
	}
	s.Grind, s.GrindNum = grindOf(ann.GrindSetting)
	s.BeanKey, s.BeanName, s.BeanID = BeanGroup(shot, lib.Beans)
	s.Grinder = strings.TrimSpace(ann.Grinder)
	s.BasketKey, s.BasketName = equipmentLabelOf(ann.BasketID, lib.Baskets)
	s.PuckScreenKey, s.PuckScreenName = equipmentLabelOf(ann.PuckScreenID, lib.PuckScreens)
	s.TempStability = shots.TempStabilityDev(shot)
	return s
}

// equipmentLabelOf resolves an annotation's equipment id to its group key (the id
// as decimal text, "" when unset) and current library name ("" when the entry
// is gone or unnamed), mirroring _equipmentName from the shots view.
func equipmentLabelOf(id int64, list []library.Entity) (key, name string) {
	if id <= 0 {
		return "", ""
	}
	key = strconv.FormatInt(id, 10)
	for _, e := range list {
		if int64Of(e["id"]) == id {
			name, _ = e["name"].(string)
			break
		}
	}
	return key, name
}

// grindOf reads an annotation grindSetting as text and as a grinder position
// without a scale (the browser's _parseGrindNum): a number is its own
// position, and any other text is read for a number, so "Setting 13,5" gives
// 13.5. No setting gives "", nil; text without a number gives the text alone.
func grindOf(setting string) (string, *float64) {
	pos, ok := grindscale.Position(nil, setting)
	if !ok {
		return setting, nil
	}
	return setting, &pos
}

// BeanGroup is the group a shot's bean counts under (#1625, #2319): the
// resolved library bean's id with its current name as the label, else the
// lower-cased name on the shot. A mixed shot names several beans, so it
// belongs to no bean row (#1837); a shot without a bean neither.
func BeanGroup(shot shots.Shot, beans []library.Entity) (key, name string, id *int64) {
	ann := shot.Annotation()
	if ann.IsMix() {
		return "", "", nil
	}
	coffee := ann.Coffee
	if bean := library.ResolveBeanForShot(shot, beans); bean != nil {
		bid := int64Of(bean["id"])
		name, _ = bean["name"].(string)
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

// profileOf is the shot's profile name: profile.name, else the top-level
// profileName (a Gaggiuino history shot may carry only one of them).
func profileOf(shot shots.Shot) string {
	if p, ok := shot["profile"].(map[string]any); ok {
		if n, _ := p["name"].(string); n != "" {
			return n
		}
	}
	n, _ := shot["profileName"].(string)
	return n
}

// machineOf is the shot's machine id; a shot without one belongs to
// machine 1, as everywhere else in the app.
func machineOf(shot shots.Shot) int64 {
	if v := int64Of(shot["machineId"]); v > 0 {
		return v
	}
	return 1
}

// int64Of reads a JSON number that may arrive as int64, int or float64 (a
// legacy blob's own keys override the columns).
func int64Of(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	}
	return 0
}
