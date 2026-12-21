package shots

import (
	"database/sql"
	"fmt"
	"strings"
)

// previous_comparable.go holds the one rule for the earlier shot a shot is
// compared with (#2327; the shot page decided it in TypeScript since #2152):
// the shot page's ghost curve and Process deltas and the share card's score
// delta and "vs" line all read it.

// GetPreviousComparable returns the most recent earlier shot with the same
// profile on the same machine and, when shot names one bean, the same bean
// (sameBean below). A shot without a bean, or a mixed one, falls back to the
// same profile alone (FindPreviousByProfile); sameBean reports which rule
// matched. "Earlier" orders by (timestamp, id) like FindPreviousByProfile;
// trashed shots never count.
func (s *Service) GetPreviousComparable(shot Shot) (Shot, bool, error) {
	return s.previousComparable(shot, loadBeanLookup)
}

// previousComparable is GetPreviousComparable with the bean lookup supplied
// by the caller; beans is only called when shot names one bean, before the
// candidate query opens (the database has a single connection, so nothing
// may read it while the candidate rows are open).
func (s *Service) previousComparable(shot Shot, beans func() beanLookup) (Shot, bool, error) {
	if shot == nil {
		return nil, false, nil
	}
	profileName := shot.profileName()
	if profileName == "" {
		return nil, false, nil
	}
	ann, _ := shot["annotation"].(map[string]any)
	if !namesOneBean(ann) {
		prev, err := s.repo.FindPreviousByProfile(shot.id(), profileName, shot.machineID())
		return prev, false, err
	}
	lookup := beans()
	id, found, err := s.repo.firstEarlierSameProfile(shot.id(), profileName, shot.machineID(), func(c Shot) bool {
		return sameBean(lookup, shot, c)
	})
	if err != nil || !found {
		return nil, false, err
	}
	prev, err := s.repo.FindByID(id)
	return prev, prev != nil, err
}

// namesOneBean reports whether an annotation names a bean (a coffee name or a
// beanId) and is not a mix.
func namesOneBean(ann map[string]any) bool {
	if ann == nil || IsBeanMix(ann) {
		return false
	}
	coffee, _ := ann["coffee"].(string)
	return coffee != "" || ann["beanId"] != nil
}

// sameBean reports whether two shots were brewed from the same bean: both
// resolve to a library bean with the same id (#456, so a renamed bean keeps
// its history), or, when either does not resolve, both name the same coffee
// (trimmed, case-insensitive, never empty). A mixed shot is never the same
// bean as anything (#1837).
func sameBean(lookup beanLookup, a, b Shot) bool {
	annA, _ := a["annotation"].(map[string]any)
	annB, _ := b["annotation"].(map[string]any)
	if IsBeanMix(annA) || IsBeanMix(annB) {
		return false
	}
	if beanA, beanB := lookup(a), lookup(b); beanA != nil && beanB != nil {
		return beanA.ID == beanB.ID
	}
	nameA, _ := annA["coffee"].(string)
	nameB, _ := annB["coffee"].(string)
	nameA = strings.ToLower(strings.TrimSpace(nameA))
	return nameA != "" && nameA == strings.ToLower(strings.TrimSpace(nameB))
}

// firstEarlierSameProfile walks the shots before shotID with the same
// profile on the same machine, newest first, in FindPreviousByProfile's
// order and without trashed shots, and returns the id of the first one
// match accepts (#2480: it stops there instead of decoding every earlier
// annotation). match sees light rows (id, profileName and annotation only)
// and must not read the database: the rows are still open.
func (r *Repository) firstEarlierSameProfile(shotID int64, profileName string, machineID int64, match func(Shot) bool) (int64, bool, error) {
	var refTimestamp int64
	if err := r.db.QueryRow(`SELECT timestamp FROM shots WHERE id = ?`, shotID).Scan(&refTimestamp); err != nil {
		if err == sql.ErrNoRows {
			return 0, false, nil
		}
		return 0, false, fmt.Errorf("shots: reading timestamp of shot %d: %w", shotID, err)
	}
	rows, err := r.db.Query(`SELECT s.id, s.profile_name, a.shot_id IS NOT NULL, `+hydratedAnnotationSQL+`
		FROM shots s LEFT JOIN annotations a ON a.shot_id = s.id
		WHERE s.machine_id = ?
		  AND s.profile_name = ?
		  AND (s.timestamp < ? OR (s.timestamp = ? AND s.id < ?))
		  AND s.id NOT IN (SELECT shot_id FROM trash)
		ORDER BY s.timestamp DESC, s.id DESC`,
		machineID, profileName, refTimestamp, refTimestamp, shotID)
	if err != nil {
		return 0, false, fmt.Errorf("shots: listing earlier shots for profile %q: %w", profileName, err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id     int64
			pn     sql.NullString
			hasRow bool
			ann    sql.NullString
		)
		if err := rows.Scan(&id, &pn, &hasRow, &ann); err != nil {
			return 0, false, fmt.Errorf("shots: scanning earlier shot: %w", err)
		}
		light, err := lightShot(id, pn, hasRow, ann)
		if err != nil {
			return 0, false, err
		}
		if match(light) {
			return id, true, nil
		}
	}
	return 0, false, rows.Err()
}

// Comparison is what the shot page and the share card show about the
// comparable shot (#2327): which shot it is, whether it shares the bean, and
// the score change against it.
type Comparison struct {
	ShotID     int64 // the compared shot's global id
	ShotNumber int64 // the number the app shows for it: the machine's own shot number, else the id
	SameBean   bool
	ScoreDelta *int // this shot's score minus the compared one's; nil when either has no score
}

// GetComparison returns shot's Comparison, or nil when no earlier shot is
// comparable. detail scores both shots (pass the request's DetailScorer).
func (s *Service) GetComparison(shot Shot, detail func(Shot) ScoreDetail) (*Comparison, error) {
	prev, sameBean, err := s.GetPreviousComparable(shot)
	if err != nil || prev == nil {
		return nil, err
	}
	c := &Comparison{ShotID: prev.id(), ShotNumber: nativeShotID(prev), SameBean: sameBean}
	if a, b := detail(shot).Score, detail(prev).Score; a != nil && b != nil {
		d := *a - *b
		c.ScoreDelta = &d
	}
	return c, nil
}
