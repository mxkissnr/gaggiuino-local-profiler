package shots

import (
	"errors"
	"testing"
)

// The stored bean age (#2025): PatchAnnotation derives it from the installed
// source so every client of the annotation endpoint stores the same number,
// and an age the source cannot resolve never disturbs the merged value.

// withBeanAgeSource installs a source for one test and removes it afterwards.
func withBeanAgeSource(t *testing.T, fn func() (func(map[string]any, int64) (int, bool), error)) {
	t.Helper()
	SetBeanAgeSource(fn)
	t.Cleanup(func() { SetBeanAgeSource(nil) })
}

// fixedBeanAgeSource installs a source that always reports days/ok and records
// the shot timestamp it was asked about.
func fixedBeanAgeSource(t *testing.T, days int, ok bool, gotSec *int64) {
	t.Helper()
	withBeanAgeSource(t, func() (func(map[string]any, int64) (int, bool), error) {
		return func(_ map[string]any, shotSec int64) (int, bool) {
			if gotSec != nil {
				*gotSec = shotSec
			}
			return days, ok
		}, nil
	})
}

func TestPatchAnnotation_StoresDerivedBeanAge(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, nil)
	var gotSec int64
	fixedBeanAgeSource(t, 12, true, &gotSec)
	svc := NewService(repo)

	if _, err := svc.PatchAnnotation(1, map[string]any{"rating": float64(4)}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann, err := repo.GetAnnotation(1)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if ann["beanAgeDays"] != float64(12) {
		t.Fatalf("beanAgeDays = %v, want 12", ann["beanAgeDays"])
	}
	if gotSec != 1000 {
		t.Fatalf("age asked about timestamp %d, want the shot's own 1000", gotSec)
	}
}

func TestPatchAnnotation_DerivedAgeOverridesClientValue(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, nil)
	fixedBeanAgeSource(t, 12, true, nil)
	svc := NewService(repo)

	if _, err := svc.PatchAnnotation(1, map[string]any{"beanAgeDays": float64(30)}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann, err := repo.GetAnnotation(1)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if ann["beanAgeDays"] != float64(12) {
		t.Fatalf("beanAgeDays = %v, want the derived 12", ann["beanAgeDays"])
	}
}

func TestPatchAnnotation_UnresolvedAgeKeepsStoredValue(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, map[string]any{"beanAgeDays": float64(77)})
	fixedBeanAgeSource(t, 0, false, nil)
	svc := NewService(repo)

	if _, err := svc.PatchAnnotation(1, map[string]any{"rating": float64(4)}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann, err := repo.GetAnnotation(1)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if ann["beanAgeDays"] != float64(77) {
		t.Fatalf("beanAgeDays = %v, want the stored 77", ann["beanAgeDays"])
	}
}

func TestPatchAnnotation_UnresolvedAgeLetsClientClear(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, map[string]any{"beanAgeDays": float64(77)})
	fixedBeanAgeSource(t, 0, false, nil)
	svc := NewService(repo)

	if _, err := svc.PatchAnnotation(1, map[string]any{"beanAgeDays": nil}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann, err := repo.GetAnnotation(1)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if v, present := ann["beanAgeDays"]; present {
		t.Fatalf("beanAgeDays = %v, want the key deleted", v)
	}
}

func TestPatchAnnotation_FailingSourceDoesNotFailTheSave(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, map[string]any{"beanAgeDays": float64(77)})
	withBeanAgeSource(t, func() (func(map[string]any, int64) (int, bool), error) {
		return nil, errors.New("library unavailable")
	})
	svc := NewService(repo)

	if _, err := svc.PatchAnnotation(1, map[string]any{"rating": float64(4)}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann, err := repo.GetAnnotation(1)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if ann["rating"] != float64(4) {
		t.Fatalf("rating = %v, want the patch saved anyway", ann["rating"])
	}
	if ann["beanAgeDays"] != float64(77) {
		t.Fatalf("beanAgeDays = %v, want the stored 77 untouched", ann["beanAgeDays"])
	}
}

func TestPatchAnnotation_NoSourceStoresNoAge(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, nil)
	SetBeanAgeSource(nil)
	svc := NewService(repo)

	if _, err := svc.PatchAnnotation(1, map[string]any{"rating": float64(4)}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann, err := repo.GetAnnotation(1)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if v, present := ann["beanAgeDays"]; present {
		t.Fatalf("beanAgeDays = %v, want no key without a source", v)
	}
}

func TestPatchAnnotation_ClearedBeanDropsStoredAge(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, map[string]any{"coffee": "Kenya", "beanId": float64(3), "beanAgeDays": float64(6)})
	fixedBeanAgeSource(t, 0, false, nil)
	svc := NewService(repo)

	if _, err := svc.PatchAnnotation(1, map[string]any{"coffee": "", "beanId": nil}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann, err := repo.GetAnnotation(1)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if v, present := ann["beanAgeDays"]; present {
		t.Fatalf("beanAgeDays = %v, want it dropped with the bean (#2452)", v)
	}
}

func TestPatchAnnotation_NamedBeanOutsideLibraryKeepsAge(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, map[string]any{"coffee": "Kenya", "beanAgeDays": float64(6)})
	fixedBeanAgeSource(t, 0, false, nil)
	svc := NewService(repo)

	if _, err := svc.PatchAnnotation(1, map[string]any{"coffee": "Kenya", "beanId": nil}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann, err := repo.GetAnnotation(1)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if ann["beanAgeDays"] != float64(6) {
		t.Fatalf("beanAgeDays = %v, want the stored 6 (#1788)", ann["beanAgeDays"])
	}
}

// beanLinkedAnnotation is the stored annotation the bean-link tests start
// from: a named coffee, its linked bean and the age derived for it.
func beanLinkedAnnotation() map[string]any {
	return map[string]any{"coffee": "Kenya", "beanId": float64(3), "beanAgeDays": float64(9)}
}

func TestPatchAnnotation_ClearedCoffeeAloneDropsBeanIDAndAge(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, beanLinkedAnnotation())
	fixedBeanAgeSource(t, 0, false, nil)
	svc := NewService(repo)

	if _, err := svc.PatchAnnotation(1, map[string]any{"coffee": ""}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann, err := repo.GetAnnotation(1)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	for _, k := range []string{"coffee", "beanId", "beanAgeDays"} {
		if v, present := ann[k]; present {
			t.Fatalf("%s = %v, want it cleared (#2468)", k, v)
		}
	}
}

func TestPatchAnnotation_RenamedCoffeeAloneDropsBeanIDAndOldAge(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, beanLinkedAnnotation())
	fixedBeanAgeSource(t, 0, false, nil)
	svc := NewService(repo)

	if _, err := svc.PatchAnnotation(1, map[string]any{"coffee": "Ethiopia"}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann, err := repo.GetAnnotation(1)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	for _, k := range []string{"beanId", "beanAgeDays"} {
		if v, present := ann[k]; present {
			t.Fatalf("%s = %v, want it cleared (#2471)", k, v)
		}
	}
	if ann["coffee"] != "Ethiopia" {
		t.Fatalf("coffee = %v, want the new name", ann["coffee"])
	}
}

func TestPatchAnnotation_RenamedCoffeeAloneTakesTheNewBeanAge(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, beanLinkedAnnotation())
	fixedBeanAgeSource(t, 4, true, nil)
	svc := NewService(repo)

	if _, err := svc.PatchAnnotation(1, map[string]any{"coffee": "Ethiopia"}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann, err := repo.GetAnnotation(1)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	for _, k := range []string{"beanId"} {
		if v, present := ann[k]; present {
			t.Fatalf("%s = %v, want it cleared (#2471)", k, v)
		}
	}
	if ann["beanAgeDays"] != float64(4) {
		t.Fatalf("beanAgeDays = %v, want the new bean age 4", ann["beanAgeDays"])
	}
}

func TestPatchAnnotation_SameCoffeeNameKeepsBeanID(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, beanLinkedAnnotation())
	fixedBeanAgeSource(t, 0, false, nil)
	svc := NewService(repo)

	if _, err := svc.PatchAnnotation(1, map[string]any{"coffee": "Kenya"}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann, err := repo.GetAnnotation(1)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if ann["beanId"] != float64(3) || ann["beanAgeDays"] != float64(9) {
		t.Fatalf("annotation = %v, want beanId 3 and age 9 kept (#2471)", ann)
	}
}

func TestPatchAnnotation_ChangedCoffeeWithBeanIDKeepsSentBeanID(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, beanLinkedAnnotation())
	fixedBeanAgeSource(t, 0, false, nil)
	svc := NewService(repo)

	if _, err := svc.PatchAnnotation(1, map[string]any{"coffee": "Ethiopia", "beanId": float64(5)}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann, err := repo.GetAnnotation(1)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if ann["beanId"] != float64(5) {
		t.Fatalf("beanId = %v, want the sent 5 kept", ann["beanId"])
	}
	if v, present := ann["beanAgeDays"]; present {
		t.Fatalf("beanAgeDays = %v, want the old bean's age dropped (#2481)", v)
	}
}

// TestPatchAnnotation_UnresolvedAgeFollowsTheBean (#2481): clients need not
// send beanAgeDays, so when no age resolves the stored one stays with its bean
// and goes when the patch names another bean.
func TestPatchAnnotation_UnresolvedAgeFollowsTheBean(t *testing.T) {
	mix := func(mainID, otherID float64) []any {
		return []any{
			map[string]any{"beanId": mainID, "coffee": "Main", "grams": float64(12)},
			map[string]any{"beanId": otherID, "coffee": "Other", "grams": float64(6)},
		}
	}
	nameOnly := map[string]any{"coffee": "Kenya", "beanAgeDays": float64(9)}
	tests := []struct {
		name   string
		stored map[string]any
		patch  map[string]any
		want   any
	}{
		{"other bean", beanLinkedAnnotation(), map[string]any{"coffee": "Ethiopia", "beanId": float64(5), "beanMix": nil}, nil},
		{"other bean of the same name", beanLinkedAnnotation(), map[string]any{"coffee": "Kenya", "beanId": float64(5)}, nil},
		{"other main bean of a mix", beanLinkedAnnotation(), map[string]any{"coffee": "Ethiopia", "beanId": float64(5), "beanMix": mix(5, 3)}, nil},
		{"other bean with an age sent", beanLinkedAnnotation(), map[string]any{"coffee": "Ethiopia", "beanId": float64(5), "beanAgeDays": float64(4)}, float64(4)},
		{"same bean", beanLinkedAnnotation(), map[string]any{"coffee": "Kenya", "beanId": float64(3), "beanMix": nil}, float64(9)},
		{"same bean renamed", beanLinkedAnnotation(), map[string]any{"coffee": "Kenya AA", "beanId": float64(3)}, float64(9)},
		{"same bean left the library", beanLinkedAnnotation(), map[string]any{"coffee": "Kenya", "beanId": nil}, float64(9)},
		{"same main bean of a mix", beanLinkedAnnotation(), map[string]any{"coffee": "Kenya", "beanId": float64(3), "beanMix": mix(3, 5)}, float64(9)},
		{"name-only bean gets its id", nameOnly, map[string]any{"coffee": "kenya", "beanId": float64(3)}, float64(9)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, repo, sqlDB := newTestHandlers(t)
			insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, tc.stored)
			fixedBeanAgeSource(t, 0, false, nil)

			ann, err := NewService(repo).PatchAnnotation(1, tc.patch)
			if err != nil {
				t.Fatalf("PatchAnnotation: %v", err)
			}
			if ann["beanAgeDays"] != tc.want {
				t.Fatalf("beanAgeDays = %v, want %v", ann["beanAgeDays"], tc.want)
			}
		})
	}
}

// TestPatchAnnotation_UnresolvedAgeOtherBean pins the "other ..." cases from
// the plan: when no age resolves, a patch naming another bean drops the stored
// age (#2481). The sent-age case stays with
// TestPatchAnnotation_UnresolvedAgeFollowsTheBean.
func TestPatchAnnotation_UnresolvedAgeOtherBean(t *testing.T) {
	t.Run("other ...", func(t *testing.T) {
		mix := func(mainID, otherID float64) []any {
			return []any{
				map[string]any{"beanId": mainID, "coffee": "Main", "grams": float64(12)},
				map[string]any{"beanId": otherID, "coffee": "Other", "grams": float64(6)},
			}
		}
		tests := []struct {
			name  string
			patch map[string]any
		}{
			{"other bean", map[string]any{"coffee": "Ethiopia", "beanId": float64(5), "beanMix": nil}},
			{"other bean of the same name", map[string]any{"coffee": "Kenya", "beanId": float64(5)}},
			{"other main bean of a mix", map[string]any{"coffee": "Ethiopia", "beanId": float64(5), "beanMix": mix(5, 3)}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				_, repo, sqlDB := newTestHandlers(t)
				insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, beanLinkedAnnotation())
				fixedBeanAgeSource(t, 0, false, nil)

				ann, err := NewService(repo).PatchAnnotation(1, tc.patch)
				if err != nil {
					t.Fatalf("PatchAnnotation: %v", err)
				}
				if v, present := ann["beanAgeDays"]; present {
					t.Fatalf("beanAgeDays = %v, want the old bean's age dropped (#2481)", v)
				}
			})
		}
	})
}

func TestPatchAnnotation_RenamedCoffeeKeepsBeanMix(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, map[string]any{"coffee": "Kenya", "beanId": float64(3), "beanMix": []any{map[string]any{"beanId": float64(3), "grams": float64(9)}, map[string]any{"beanId": float64(4), "grams": float64(9)}}})
	fixedBeanAgeSource(t, 0, false, nil)
	svc := NewService(repo)

	if _, err := svc.PatchAnnotation(1, map[string]any{"coffee": "Ethiopia"}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann, err := repo.GetAnnotation(1)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	mix, ok := ann["beanMix"].([]any)
	if !ok || len(mix) != 2 {
		t.Fatalf("beanMix = %v, want both parts kept", ann["beanMix"])
	}
	if v, present := ann["beanId"]; present {
		t.Fatalf("beanId = %v, want it cleared with the rename (#2471)", v)
	}
}

func TestPatchAnnotation_OtherPatchKeepsBeanID(t *testing.T) {
	_, repo, sqlDB := newTestHandlers(t)
	insertShot(t, sqlDB, 1, 1000, nil, "V60", nil, beanLinkedAnnotation())
	fixedBeanAgeSource(t, 0, false, nil)
	svc := NewService(repo)

	if _, err := svc.PatchAnnotation(1, map[string]any{"rating": float64(4)}); err != nil {
		t.Fatalf("PatchAnnotation: %v", err)
	}
	ann, err := repo.GetAnnotation(1)
	if err != nil {
		t.Fatalf("GetAnnotation: %v", err)
	}
	if ann["beanId"] != float64(3) || ann["coffee"] != "Kenya" || ann["beanAgeDays"] != float64(9) {
		t.Fatalf("annotation = %v, want coffee, beanId and age untouched", ann)
	}
}
