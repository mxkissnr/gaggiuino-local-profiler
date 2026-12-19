package analytics

import (
	"sort"
)

// The "More insights" folds moved from the browser to the report (#2320):
// the profile score bars, the grinder/basket/puck-screen cards and the
// machine comparison. Profiles and equipment read the window; the machine
// comparison reads every machine's whole history.

// ProfileRow is one profile's score bar: its shots and their mean score.
type ProfileRow struct {
	Name     string `json:"name"`
	Shots    int    `json:"shots"`
	AvgScore int    `json:"avgScore"`
}

// EquipmentRow is one grinder/basket/puck screen's card.
type EquipmentRow struct {
	Name        string   `json:"name"`
	Shots       int      `json:"shots"`
	AvgScore    *int     `json:"avgScore"`
	BestScore   *int     `json:"bestScore"`
	AvgDuration *float64 `json:"avgDuration"`
}

// MachineRow is one machine's comparison row.
type MachineRow struct {
	MachineID    int64    `json:"machineId"`
	Shots        int      `json:"shots"`
	AvgScore     *int     `json:"avgScore"`
	AvgDuration  *float64 `json:"avgDuration"`
	AvgStability *float64 `json:"avgStability"`
}

// profilesOf groups the window's page (oldest first) by profile name, drops
// the groups without a scored shot, and orders the rest by average score
// (highest first), then name. A shot without a profile groups under "".
func profilesOf(page []Sample) []ProfileRow {
	groups := make(map[string][]Sample)
	names := make([]string, 0, len(page))
	for _, s := range page {
		if _, ok := groups[s.Profile]; !ok {
			names = append(names, s.Profile)
		}
		groups[s.Profile] = append(groups[s.Profile], s)
	}

	rows := make([]ProfileRow, 0, len(names))
	for _, name := range names {
		scored := scoredOf(groups[name])
		if len(scored) == 0 {
			continue
		}
		rows = append(rows, ProfileRow{
			Name:     name,
			Shots:    len(groups[name]),
			AvgScore: roundInt(meanOf(scored)),
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].AvgScore != rows[j].AvgScore {
			return rows[i].AvgScore > rows[j].AvgScore
		}
		return rows[i].Name < rows[j].Name
	})
	return rows
}

// equipmentOf aggregates the window's page into one row per group key for
// all three equipment folds: key returns a shot's group key and its display
// name, and a shot with either empty counts in no row. The grinder key is the
// free-text name; a basket/puck screen's key is the library id, so two
// same-named baskets stay two rows while the name is resolved for display.
// Rows are ordered by shot count (highest first), then name, then key.
func equipmentOf(page []Sample, key func(Sample) (groupKey, name string)) []EquipmentRow {
	type group struct {
		key   string
		name  string
		shots []Sample
	}
	groups := make(map[string]*group)
	order := make([]*group, 0, len(page))
	for _, s := range page {
		k, name := key(s)
		if k == "" || name == "" {
			continue
		}
		g, ok := groups[k]
		if !ok {
			g = &group{key: k, name: name}
			groups[k] = g
			order = append(order, g)
		}
		g.shots = append(g.shots, s)
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if len(a.shots) != len(b.shots) {
			return len(a.shots) > len(b.shots)
		}
		if a.name != b.name {
			return a.name < b.name
		}
		return a.key < b.key
	})

	rows := make([]EquipmentRow, 0, len(order))
	for _, g := range order {
		row := EquipmentRow{Name: g.name, Shots: len(g.shots)}
		if scored := scoredOf(g.shots); len(scored) > 0 {
			avg := roundInt(meanOf(scored))
			best := scored[0]
			for _, v := range scored[1:] {
				if v > best {
					best = v
				}
			}
			row.AvgScore, row.BestScore = &avg, &best
		}
		if times := longDurations(g.shots); len(times) > 0 {
			v := round1(meanOfFloat(times))
			row.AvgDuration = &v
		}
		rows = append(rows, row)
	}
	return rows
}

// machinesOf builds one comparison row per machine id that has counted
// shots, ordered by id, over the whole history (the browser read every shot,
// never the machine filter or period). avgStability is the mean per-shot
// temperature deviation, null when no shot has a usable one.
func machinesOf(all []Sample) []MachineRow {
	groups := make(map[int64][]Sample)
	ids := make([]int64, 0)
	for _, s := range all {
		if _, ok := groups[s.MachineID]; !ok {
			ids = append(ids, s.MachineID)
		}
		groups[s.MachineID] = append(groups[s.MachineID], s)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	rows := make([]MachineRow, 0, len(ids))
	for _, id := range ids {
		shots := groups[id]
		row := MachineRow{MachineID: id, Shots: len(shots)}
		if scored := scoredOf(shots); len(scored) > 0 {
			v := roundInt(meanOf(scored))
			row.AvgScore = &v
		}
		if times := longDurations(shots); len(times) > 0 {
			v := round1(meanOfFloat(times))
			row.AvgDuration = &v
		}
		deviations := make([]float64, 0, len(shots))
		for _, s := range shots {
			if s.TempStability != nil {
				deviations = append(deviations, *s.TempStability)
			}
		}
		if len(deviations) > 0 {
			v := round1(meanOfFloat(deviations))
			row.AvgStability = &v
		}
		rows = append(rows, row)
	}
	return rows
}

// scoredOf returns the scores of the samples that carry one.
func scoredOf(samples []Sample) []int {
	out := make([]int, 0, len(samples))
	for _, s := range samples {
		if s.Score != nil {
			out = append(out, *s.Score)
		}
	}
	return out
}

// longDurations returns the shot durations above 5 s, the aborted-shot noise
// cut the bean shelf and the recipe use.
func longDurations(samples []Sample) []float64 {
	out := make([]float64, 0, len(samples))
	for _, s := range samples {
		if s.DurationS != nil && *s.DurationS > 5 {
			out = append(out, *s.DurationS)
		}
	}
	return out
}
