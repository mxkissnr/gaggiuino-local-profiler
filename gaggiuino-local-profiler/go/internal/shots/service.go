package shots

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/img"
)

// This file is the shot service: the DB-facing operations the HTTP handlers
// call. The shot-history sync writes through Repository.Upsert directly.
// Trash purging (#1152): see PurgeExpiredTrash/StartTrashPurge below, wired
// into cmd/server's startup.

// ErrShotNotFound is the 404 returned when a shot does not exist. The trash
// handler has no existence check of its own, so this error comes from the
// service layer and is mapped to a 404 by the HTTP layer.
var ErrShotNotFound = errors.New("Shot not found")

// Service composes Repository with score.go's pure scoring functions.
type Service struct {
	repo *Repository
	// imageDir is where the entity photos live. It is only needed to remove a
	// purged shot's photo (#1525); it defaults to DefaultImageDir, and tests
	// point it elsewhere by setting the field directly.
	imageDir string
}

// NewService wraps repo.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo, imageDir: DefaultImageDir}
}

// GetAllScored returns every non-trashed shot (or, with limit > 0, only the newest
// limit of them, still oldest first) with each shot's score taken from the
// score cache — the same values ComputeScoreDetail yields, without
// rescoring the whole history on every GET /shots.json (#1616).
func (s *Service) GetAllScored(limit int) ([]PageRow, error) {
	return s.repo.FindAllScoredExcludingTrash(limit, loadBeanLookup())
}

// EachScoredExcludingTrash streams every non-trashed shot, oldest first, with
// its cached score (Repository.EachScoredExcludingTrash) — the statistics
// read (#2320).
func (s *Service) EachScoredExcludingTrash(lookup func(Shot) *Bean, fn func(shot Shot, score *int) error) error {
	return s.repo.EachScoredExcludingTrash(lookup, fn)
}

// CountToday counts the non-trashed shots (every machine) stamped on now's
// local calendar day, server time.
func (s *Service) CountToday(now time.Time) (int, error) {
	y, m, d := now.Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	return s.repo.CountExcludingTrashBetween(start.Unix(), start.AddDate(0, 0, 1).Unix())
}

// DefaultPageLimit / MaxPageLimit bound GET /api/shots's ?limit= (#957).
const (
	DefaultPageLimit = 60
	MaxPageLimit     = 200
)

// ClampPageLimit applies the DefaultPageLimit / MaxPageLimit policy: a
// non-positive or absent limit becomes the default, anything above the max
// is capped.
func ClampPageLimit(limit int) int {
	if limit <= 0 {
		return DefaultPageLimit
	}
	if limit > MaxPageLimit {
		return MaxPageLimit
	}
	return limit
}

// GrinderUses returns every non-trashed shot's grinder-wear input without
// hydrating the history — see Repository.GrinderUses.
func (s *Service) GrinderUses() ([]GrinderUse, error) {
	return s.repo.GrinderUses()
}

// GetPage serves the GET /api/shots list (#957): one keyset page of
// non-trashed shot metadata, newest first, each row carrying a
// cache-resolved score. machineID == 0 lists every machine. limit is
// clamped by ClampPageLimit.
func (s *Service) GetPage(cur Cursor, limit int, machineID int64) (Page, error) {
	return s.repo.findPage(cur, ClampPageLimit(limit), machineID, loadBeanLookup())
}

// GetTrashPage is GetPage against the trash list.
func (s *Service) GetTrashPage(cur Cursor, limit int, machineID int64) (Page, error) {
	return s.repo.findTrashedPage(cur, ClampPageLimit(limit), machineID, loadBeanLookup())
}

// GetByID returns one hydrated shot, or (nil, nil) when it does not exist.
func (s *Service) GetByID(id int64) (Shot, error) {
	return s.repo.FindByID(id)
}

// GetLast returns the newest non-trashed shot for GET /api/shots/last,
// fetching only that row (see Repository.FindLastExcludingTrash). Returns
// (nil, nil) for an empty shot history.
func (s *Service) GetLast() (Shot, error) {
	return s.repo.FindLastExcludingTrash()
}

// GetTrash returns every trashed shot, hydrated, skipping any id whose shot
// row is somehow already gone. See Repository.FindTrashed's doc comment for
// why this is one joined query instead of a per-id FindByID loop.
func (s *Service) GetTrash() ([]Shot, error) {
	return s.repo.FindTrashed()
}

// GetComparativeGrindAdvice is the history-aware call path for the comparative
// grind advice (#901, design pass 4 follow-up — see comparative.go's own doc
// comment for why this needs the full shot history): compares shot against
// every other shot on its own machine. Returns nil, nil (not an error)
// when there are no comparable shots or no coffee/grinder is set; nil is
// a legitimate, common answer.
//
// It returns exactly what scoring every comparable shot of the machine's
// fully hydrated history would (the pre-#1616 path, kept as the test
// reference ComputeComparativeGrindAdvice in reference1616_test.go), but
// hydrates only the comparable shots and takes their scores from the score
// cache: a cached score is CalcShotScoreDetail's score against the same
// bean target, guarded by the same fingerprint GET /api/shots trusts.
func (s *Service) GetComparativeGrindAdvice(shot Shot, lang string) (*ComparativeGrindAdvice, error) {
	if shot == nil {
		return nil, nil
	}
	if dp, ok := shot["datapoints"]; ok && noExtraction(extractScoreSeries(dp)) {
		// #2248: a shot without extraction gets no grind direction, here as in ShotGrindAdvice.
		return nil, nil
	}
	m := newComparativeMatch(shot)
	if m == nil {
		return nil, nil
	}
	keep := func(c Shot) bool {
		_, ok := m.grindOf(c)
		return ok
	}
	candidates, err := s.repo.comparativeCandidates(shot.machineID(), keep, loadBeanLookup())
	if err != nil {
		return nil, err
	}
	var comparable []comparableSibling
	for _, c := range candidates {
		if sib, ok := m.sibling(c.light, c.score); ok {
			comparable = append(comparable, sib)
		}
	}
	return m.advice(comparable, lang), nil
}

// AnnotationValidationError reports that a merged annotation failed
// ValidateAnnotation. The merged result was never written; handlers.go's
// annotate turns it back into the same 400 shape the pre-merge body check
// produces.
type AnnotationValidationError struct {
	Issues []ValidationIssue
}

func (e *AnnotationValidationError) Error() string {
	return fmt.Sprintf("annotation validation failed: %d issue(s)", len(e.Issues))
}

// serverOwnedAnnotationKeys are annotation keys clients may send but never
// change. They are dropped from a patch before it is merged, so a client
// payload that happens to carry one cannot overwrite the server-written
// value (see orders' CompleteOrder, which owns orderedBy, and grinder_ref.go,
// which derives grinderId from the grinder name, #2328).
var serverOwnedAnnotationKeys = map[string]bool{
	"orderedBy": true, "grinderId": true,
	AnnotationMilkBookedKey: true, AnnotationPortionBookedKey: true,
}

// The annotation stock hook records here what it really took from the stock,
// so undoing a choice gives back exactly that amount.
const (
	AnnotationMilkBookedKey    = "milkBookedMl"
	AnnotationPortionBookedKey = "frozenPortionBooked"
)

// annotationStockHook books the library side effects of a PatchAnnotation
// (milk stock, frozen-portion counts, #1411). It is installed by cmd/server
// because this package cannot import internal/library. It only runs for
// PatchAnnotation and UpdateAnnotationWithStock (a completed order): never for
// UpdateAnnotation or SaveAnnotation (restore and sync). It may add server-owned keys to next, which
// are then saved too.
var annotationStockHook atomic.Pointer[func(prev, next map[string]any) error]

// SetAnnotationStockHook installs the process-wide annotation stock hook.
// Passing nil removes it, restoring the no-bookkeeping behaviour tests and
// tools rely on.
func SetAnnotationStockHook(fn func(prev, next map[string]any) error) {
	if fn == nil {
		annotationStockHook.Store(nil)
		return
	}
	annotationStockHook.Store(&fn)
}

// stockHook returns the installed annotation stock hook, nil without one.
func stockHook() func(prev, next map[string]any) error {
	if h := annotationStockHook.Load(); h != nil {
		return *h
	}
	return nil
}

// PatchAnnotation merges patch into the shot's stored annotation (#1273):
// every remaining top-level key of patch whose value is neither JSON null nor
// "" is set on the stored annotation, a key present as JSON null or "" is
// deleted, and keys absent from patch are kept. Server-owned keys are ignored.
// Only the keys the patch actually sets are validated, so an older stored
// value the current rules no longer accept (an over-long notes, an
// out-of-range rating) cannot block an unrelated edit. The tasteTag value is
// checked here rather than in ValidateAnnotation, so a restore never drops an
// annotation over a tag this version does not know. The patched keys are
// validated before the write; an invalid patch returns
// *AnnotationValidationError and leaves the stored annotation untouched.
// Returns the saved annotation. The installed annotation stock hook (see
// SetAnnotationStockHook) runs once the merge is saved, in the same locked
// save.
//
// An analysis is checked and dated the same way, see applyAnalysis.
//
// The shot's bean age is derived from the library on every patch (#2025), so
// every client of this merge stores the same definition. When no age resolves,
// the merged value stays, except that a stored age goes with its bean when the
// patch names another one (#2481, see namesOtherBean). The grinderId follows
// the merged grinder name the same way (#2328, see applyGrinderID).
func (s *Service) PatchAnnotation(shotID int64, patch map[string]any) (map[string]any, error) {
	ageOf := s.loadBeanAge(shotID)
	grinders, haveGrinders := loadGrinders()
	return s.repo.updateAnnotation(shotID, func(ann map[string]any) error {
		prevGrinder, prevGrinderID := annotationStr(ann, "grinder"), AnnotationGrinderID(ann)
		prevBean := map[string]any{"beanId": ann["beanId"], "coffee": ann["coffee"]}
		coffeeChanged := patchChangesCoffeeOnly(patch, ann)
		if coffeeChanged {
			delete(ann, "beanId")
		}
		prevAnalysis, _ := AnalysisOf(ann)
		applied := make(map[string]any, len(patch))
		for k, v := range patch {
			if serverOwnedAnnotationKeys[k] {
				continue
			}
			if v == nil || v == "" {
				delete(ann, k)
				continue
			}
			ann[k] = v
			applied[k] = v
		}
		issues := ValidateAnnotation(applied)
		issues = append(issues, checkTasteTag(applied)...)
		issues = append(issues, applyAnalysis(ann, applied, prevAnalysis, time.Now())...)
		if len(issues) > 0 {
			return &AnnotationValidationError{Issues: issues}
		}
		ageResolved := false
		if ageOf != nil {
			if days, ok := ageOf(ann); ok {
				ann["beanAgeDays"] = float64(days)
				ageResolved = true
			}
		}
		_, sendsAge := patch["beanAgeDays"]
		staleAge := coffeeChanged || (!sendsAge && namesOtherBean(prevBean, ann))
		if patchClearsBean(patch, ann) || (staleAge && !ageResolved) {
			delete(ann, "beanAgeDays")
		}
		if haveGrinders {
			applyGrinderID(ann, prevGrinder, prevGrinderID, grinders)
		}
		return nil
	}, stockHook())
}

// patchChangesCoffeeOnly reports whether the patch changes the coffee name
// (clears it, or sets a different name than the stored one) without a
// beanId key. The name and beanId name one bean, so the stored link no
// longer fits and goes (#2468 clear, #2471 rename); the stored bean age then
// follows the new name or goes too. The same name, an explicit beanId (the
// browser always sends one, null included) or a non-string coffee leave the
// link alone. beanMix is never touched here.
func patchChangesCoffeeOnly(patch, ann map[string]any) bool {
	coffee, ok := patch["coffee"]
	if !ok {
		return false
	}
	if _, sendsBeanID := patch["beanId"]; sendsBeanID {
		return false
	}
	name := ""
	if coffee != nil {
		s, isStr := coffee.(string)
		if !isStr {
			return false
		}
		name = s
	}
	return name == "" || name != annotationStr(ann, "coffee")
}

// namesOtherBean reports whether next names another bean than prev (#2481).
// Two beanIds decide alone, so a renamed bean stays the same bean. With only
// one beanId or none the coffee names decide, ignoring case and spaces: a bean
// that left the library, or an old name-only annotation that gets its beanId,
// is no change. A mix counts by its main bean, the top-level one.
func namesOtherBean(prev, next map[string]any) bool {
	prevID, hadID := toFloat(prev["beanId"])
	nextID, hasID := toFloat(next["beanId"])
	if hadID && hasID {
		return prevID != nextID
	}
	return !strings.EqualFold(strings.TrimSpace(annotationStr(prev, "coffee")), strings.TrimSpace(annotationStr(next, "coffee")))
}

// patchClearsBean reports whether the patch touched the bean and the merged
// annotation names none any more (no coffee, beanId or beanMix). The stored
// age then describes no bean and goes (#2452); a bean that is still named but
// left the library keeps its stored age (#1788). A patch that leaves the bean
// keys alone never drops an age.
func patchClearsBean(patch, ann map[string]any) bool {
	touched := false
	for _, k := range []string{"coffee", "beanId", "beanMix"} {
		if _, ok := patch[k]; ok {
			touched = true
		}
		if v, ok := ann[k]; ok && v != nil && v != "" {
			return false
		}
	}
	return touched
}

// SetImage sets the shot's image extension and returns the updated shot.
func (s *Service) SetImage(id int64, ext string) (Shot, error) {
	return s.repo.SetImage(id, ext)
}

// SetImageCrop records a re-cropped photo (extension + crop rectangle) and
// returns the updated shot.
func (s *Service) SetImageCrop(id int64, ext string, c img.Crop) (Shot, error) {
	return s.repo.SetImageCrop(id, ext, c)
}

// SetCrop records only the crop rectangle of the shot's existing photo and
// returns the updated shot.
func (s *Service) SetCrop(id int64, c img.Crop) (Shot, error) {
	return s.repo.SetCrop(id, c)
}

// ClearImage removes the shot's image and returns the updated shot.
func (s *Service) ClearImage(id int64) (Shot, error) {
	return s.repo.ClearImage(id)
}

// TrashShot moves the shot to trash, or returns ErrShotNotFound when it does
// not exist.
func (s *Service) TrashShot(id int64) error {
	shot, err := s.repo.FindByID(id)
	if err != nil {
		return err
	}
	if shot == nil {
		return ErrShotNotFound
	}
	return s.repo.MoveToTrash(id)
}

// RestoreShot restores the shot from trash — no existence check.
func (s *Service) RestoreShot(id int64) error {
	return s.repo.RestoreFromTrash(id)
}

// PermanentDelete deletes the shot and its annotation permanently, adding its
// id to the blocklist in the same transaction (Repository.DeleteAndBlocklist)
// so a sync racing the delete can never re-import the shot in the window where
// the row is gone but the blocklist entry is not yet written (#1609).
func (s *Service) PermanentDelete(id int64) error {
	return s.repo.DeleteAndBlocklist(id)
}

// PurgeExpiredTrash permanently deletes every shot whose trash entry is older
// than 30 days (#1152), logging `Auto-purged N shot(s) from trash (>30 days)`
// — only when N > 0. Each purged shot's photo and thumbnail are removed from
// imageDir as well (#1525): the repository drops the rows, and without this
// the files would linger until the next restart's orphan sweep.
func (s *Service) PurgeExpiredTrash() error {
	purged, err := s.repo.PurgeExpiredTrash(time.Now())
	if err != nil {
		return err
	}
	for _, p := range purged {
		if p.Ext != "" {
			img.Delete(s.imageDir, p.ID, p.Ext, "shot-")
		}
	}
	if len(purged) > 0 {
		log.Printf("shots: auto-purged %d shot(s) from trash (>30 days)", len(purged))
	}
	return nil
}

// StartTrashPurge runs one purge immediately, then one per interval on a
// background goroutine until ctx is cancelled. A purge failure is logged,
// never fatal.
func StartTrashPurge(ctx context.Context, svc *Service, interval time.Duration) {
	if err := svc.PurgeExpiredTrash(); err != nil {
		log.Printf("shots: trash purge failed: %v", err)
	}
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := svc.PurgeExpiredTrash(); err != nil {
					log.Printf("shots: trash purge failed: %v", err)
				}
			}
		}
	}()
}

// ComputeScoreDetail scores shot against its own library bean's
// brewTempC/brewRatio target when one is installed (see SetBeanSource),
// falling back to the generic fixed bands when no bean resolves or no source
// is set (#457).
func (s *Service) ComputeScoreDetail(shot Shot) ScoreDetail {
	return s.DetailScorer()(shot)
}

// ComputeScore is the score-only counterpart of ComputeScoreDetail.
func (s *Service) ComputeScore(shot Shot) *int {
	return s.Scorer()(shot)
}
