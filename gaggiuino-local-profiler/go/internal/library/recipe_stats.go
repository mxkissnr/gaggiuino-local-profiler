package library

import "github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"

// recipeTally is one library recipe's linked shots (#2485): every
// non-trashed shot whose annotation stores the recipe's id, and the score
// sum of the scored ones.
type recipeTally struct {
	shots, scored, sum int
}

// shotRecipeID is the library recipe id a shot's annotation stores
// ("recipeId"), false when it stores none.
func shotRecipeID(shot shots.Shot) (int64, bool) {
	ann, _ := shot["annotation"].(map[string]any)
	if ann == nil {
		return 0, false
	}
	id, ok := beanRefID(ann["recipeId"])
	return id, ok && id > 0
}

// recipeTallies counts every non-trashed shot linked to a recipe, keyed
// by recipe id, every machine. Only the linked shots are hydrated, and
// only for their cached score.
func recipeTallies(repo *shots.Repository) (map[int64]recipeTally, error) {
	rows, err := repo.ScoredAnnotatedShots(func(s shots.Shot) bool {
		_, ok := shotRecipeID(s)
		return ok
	})
	if err != nil {
		return nil, err
	}
	out := map[int64]recipeTally{}
	for _, r := range rows {
		id, _ := shotRecipeID(r.Shot)
		t := out[id]
		t.shots++
		if r.Score != nil {
			t.scored++
			t.sum += *r.Score
		}
		out[id] = t
	}
	return out, nil
}

// withRecipeStats returns a copy of recipe with the read-time, never
// stored shotCount and avgScore: the mean score of the scored linked
// shots, nil (JSON null) when none is scored (#1625: an unscored shot is
// not a 0).
func withRecipeStats(recipe Entity, t recipeTally) Entity {
	out := make(Entity, len(recipe)+2)
	for k, v := range recipe {
		out[k] = v
	}
	out["shotCount"] = t.shots
	if t.scored > 0 {
		out["avgScore"] = float64(t.sum) / float64(t.scored)
	} else {
		out["avgScore"] = nil
	}
	return out
}
