package analytics

import (
	"errors"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
)

// The library's bean comparison (#2119, #2382): two library beans' shot
// figures on the active machine and which one wins.

const minVerdictShots = 3

// ErrBeanNotFound reports a compared bean id the library does not hold.
var ErrBeanNotFound = errors.New("bean not found")

// GrindCombosFunc returns a bean's best grind combos, best first (the
// library's grind suggestion rule, #2329).
type GrindCombosFunc func(lib library.Library, beanID int64, beanName string) ([]library.GrindCombo, error)

type BeanComparison struct {
	A       CompareSide    `json:"a"`
	B       CompareSide    `json:"b"`
	Grinder *string        `json:"grinder"`
	Verdict CompareVerdict `json:"verdict"`
}

type CompareSide struct {
	Shots       int           `json:"shots"`
	ScoredShots int           `json:"scoredShots"`
	AvgScore    *int          `json:"avgScore"`
	Best        *int          `json:"best"`
	Rating      *float64      `json:"rating"`
	Taste       *string       `json:"taste"`
	BestGrind   *CompareGrind `json:"bestGrind"`
	Dose        *float64      `json:"dose"`
	Yield       *float64      `json:"yield"`
	AvgTime     *float64      `json:"avgTime"`
	FirstGood   *int          `json:"firstGood"`
}

type CompareGrind struct {
	Grinder      string `json:"grinder"`
	GrindSetting string `json:"grindSetting"`
}

type CompareVerdict struct {
	Kind     string `json:"kind"`   // few | tie | winner
	Side     string `json:"side"`   // few: the side with too few scored shots
	Winner   string `json:"winner"` // winner: a | b
	Diff     int    `json:"diff"`
	Reason   string `json:"reason"` // dialin-same-grinder | dialin | best | rating | score
	MinShots int    `json:"minShots"`
}
