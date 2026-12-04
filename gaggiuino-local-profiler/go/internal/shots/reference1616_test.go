package shots

import (
	"reflect"
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/perfseed"
)

// Reference implementations kept for tests only (#1616): production paths
// reach the same results without hydrating or rescoring the whole history,
// and the equivalence tests compare them against these.

// CalcShotScore is the score-only wrapper of CalcShotScoreDetail.
func CalcShotScore(shot Shot, bean *Bean) *int {
	return CalcShotScoreDetail(shot, bean).Score
}

// ComputeComparativeGrindAdvice computes the advice for shot from allShots —
// every other shot on shot's own machine
// (internal/shots.Repository.FindAllExcludingTrashByMachine), already
// machine-filtered before reaching this function. Each comparable shot is
// scored against its own bean target (one loadBeanLookup snapshot for the
// whole pass), so the ranking matches the bean-aware list and detail scores
// rather than the generic bands. It is the pre-#1616 call path, kept here as
// the reference Service.GetComparativeGrindAdvice must match (it reaches the
// same result without hydrating the whole history).
func ComputeComparativeGrindAdvice(shot Shot, allShots []Shot) *ComparativeGrindAdvice {
	m := newComparativeMatch(shot)
	if m == nil {
		return nil
	}
	lookup := loadBeanLookup()
	var comparable []comparableSibling
	for _, s := range allShots {
		if _, ok := m.grindOf(s); !ok {
			continue
		}
		if sib, ok := m.sibling(s, CalcShotScore(s, lookup(s))); ok {
			comparable = append(comparable, sib)
		}
	}
	return m.advice(comparable, "en")
}

// TestEquivalence1616_ComparativeAdvice pins that the reference computation
// over a machine's fully hydrated history and Service's candidates-only path
// return the same comparative advice on the #1616 equivalence dataset, on a
// cold and then a warm score cache. The same shot sampling as the golden
// test, so every sampled shot the golden pins is also checked against the
// reference path (including the newest annotated shot).
func TestEquivalence1616_ComparativeAdvice(t *testing.T) {
	perfseed.PinUTC(t)
	sqlDB, info := perfseed.OpenSeeded(t, perfseed.Equivalence)
	repo := NewRepository(sqlDB)
	svc := NewService(repo)

	check := func(phase string) {
		t.Helper()
		advised := 0
		for i, id := range info.ShotIDs {
			if i%3 != 0 && id != info.LatestAnnotatedID {
				continue
			}
			shot, err := svc.GetByID(id)
			if err != nil {
				t.Fatal(err)
			}
			if shot == nil {
				continue
			}
			got, err := svc.GetComparativeGrindAdvice(shot, "en")
			if err != nil {
				t.Fatal(err)
			}
			history, err := repo.FindAllExcludingTrashByMachine(shot.machineID())
			if err != nil {
				t.Fatal(err)
			}
			want := ComputeComparativeGrindAdvice(shot, history)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s shot %d: advice = %+v, reference computation %+v", phase, id, got, want)
			}
			if want != nil {
				advised++
			}
		}
		if advised == 0 {
			t.Fatalf("%s: no shot had advice - check the seed", phase)
		}
	}

	check("cold")
	var cur Cursor
	for {
		page, err := svc.GetPage(cur, MaxPageLimit, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !page.HasMore {
			break
		}
		cur = page.NextCursor
	}
	check("warm")
}
