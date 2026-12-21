// Package analytics computes the shot statistics of the Statistics page and
// the MCP analytics tool with one set of rules (#2320): beans group by
// library bean id, local days and weeks follow time.Local (#2274), and an
// aborted (#2272) or date-unknown (#2278) shot counts in no figure. Every
// statistic reads Samples, built in one streamed pass over the history.
package analytics

import (
	"fmt"
	"math"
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
func (s *Service) Samples(machineID int64, keep func(shot shots.Shot, beans []library.Entity) bool) ([]Sample, error) {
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
	coffee, _ := annotationOf(shot)["coffee"].(string)
	s := Sample{
		ID:        int64Of(shot["id"]),
		Timestamp: int64Of(shot["timestamp"]),
		MachineID: machineOf(shot),
		Profile:   profileOf(shot),
		Coffee:    coffee,
	}
	if score != nil {
		v := *score
		s.Score = &v
	}
	if r, ok := RatingValue(annotationOf(shot)["rating"]); ok {
		s.Rating = &r
	}
	s.TasteTag = shots.TasteTagOf(annotationOf(shot))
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
	ann := annotationOf(shot)
	s.Grind, s.GrindNum = grindOf(ann["grindSetting"])
	s.BeanKey, s.BeanName, s.BeanID = BeanGroup(shot, lib.Beans)
	grinder, _ := ann["grinder"].(string)
	s.Grinder = strings.TrimSpace(grinder)
	s.BasketKey, s.BasketName = equipmentLabelOf(ann["basketId"], lib.Baskets)
	s.PuckScreenKey, s.PuckScreenName = equipmentLabelOf(ann["puckScreenId"], lib.PuckScreens)
	s.TempStability = shots.TempStabilityDev(shot)
	return s
}

// equipmentLabelOf resolves an annotation's equipment id to its group key (the id
// as decimal text, "" when unset) and current library name ("" when the entry
// is gone or unnamed), mirroring _equipmentName from the shots view.
func equipmentLabelOf(v any, list []library.Entity) (key, name string) {
	id := int64Of(v)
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
func grindOf(v any) (string, *float64) {
	var text string
	var n float64
	switch g := v.(type) {
	case nil:
		return "", nil
	case float64:
		text, n = strconv.FormatFloat(g, 'f', -1, 64), g
	case int:
		text, n = strconv.FormatFloat(float64(g), 'f', -1, 64), float64(g)
	case int64:
		text, n = strconv.FormatFloat(float64(g), 'f', -1, 64), float64(g)
	case string:
		if g == "" {
			return "", nil
		}
		text = g
		pos, ok := grindscale.Position(nil, g)
		if !ok {
			return text, nil
		}
		n = pos
	default:
		return "", nil
	}
	return text, &n
}

// BeanGroup is the group a shot's bean counts under (#1625, #2319): the
// resolved library bean's id with its current name as the label, else the
// lower-cased name on the shot. A mixed shot names several beans, so it
// belongs to no bean row (#1837); a shot without a bean neither.
func BeanGroup(shot shots.Shot, beans []library.Entity) (key, name string, id *int64) {
	ann := annotationOf(shot)
	if shots.IsBeanMix(ann) {
		return "", "", nil
	}
	coffee, _ := ann["coffee"].(string)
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

func annotationOf(shot shots.Shot) map[string]any {
	m, _ := shot["annotation"].(map[string]any)
	return m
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

// RatingValue parses a stored annotation rating as an integer in 1..5, the one
// rating parser, also used by the MCP tools (fractional and out-of-range
// values are no rating).
func RatingValue(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		if !(n >= 1 && n <= 5) || n != math.Trunc(n) {
			return 0, false
		}
		return int(n), true
	case int:
		if n < 1 || n > 5 {
			return 0, false
		}
		return n, true
	case int64:
		if n < 1 || n > 5 {
			return 0, false
		}
		return int(n), true
	}
	return 0, false
}
