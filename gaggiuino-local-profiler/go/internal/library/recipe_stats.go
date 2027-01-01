package library

import "github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"

// recipeTally is one library recipe's linked shots (#2485): every
// non-trashed shot whose annotation stores the recipe's id and that counts in
// the statistics (#2547), and the score sum of the scored ones.
type recipeTally struct {
	shots, scored, sum int
}

// recipeTallies counts the shots linked to a recipe, keyed
// by recipe id, every machine. uses is GrinderUses' read of the whole
// history, which getLibrary already holds for the grinder wear (#2480); a
// shot is linked when its recipeId is a number above 0. Only the linked
// shots are hydrated, and only for their cached score.
func recipeTallies(repo *shots.Repository, uses []shots.GrinderUse) (map[int64]recipeTally, error) {
	var shotIDs []int64
	recipeOf := map[int64]int64{}
	for _, u := range uses {
		if id, ok := beanRefID(u.RecipeID); ok && id > 0 {
			shotIDs = append(shotIDs, u.ShotID)
			recipeOf[u.ShotID] = id
		}
	}
	scores, err := repo.CachedScores(shotIDs)
	if err != nil {
		return nil, err
	}
	out := map[int64]recipeTally{}
	for shotID, score := range scores {
		id := recipeOf[shotID]
		t := out[id]
		t.shots++
		if score != nil {
			t.scored++
			t.sum += *score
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
