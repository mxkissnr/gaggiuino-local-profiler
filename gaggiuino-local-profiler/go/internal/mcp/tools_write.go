package mcp

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/grindscale"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/library"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/maintenance"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// The write tools are a separate, opt-in slice: they only exist when both the
// MCP master switch and the stored allowWrite toggle are on (mcp_settings,
// #1288). Each merges or appends into existing state rather than replacing it,
// is persisted immediately, and reports bad input or unknown ids as tool
// execution errors. No deletes, no trash, no machine control, no settings.
const (
	maxAnnotateNotes    = 2000
	maxGrinderNameLen   = 200
	maxGrindSettingLen  = 50
	maxMaintenanceNotes = 500
	// maxDoseG is the dose ceiling in grams: the app's dose field and a
	// bean-mix part's grams share it (#1991).
	maxDoseG = 100.0
)

// writeAnnotations describes a write tool: never read-only, never open-world,
// and explicitly non-destructive. idempotent distinguishes tools that converge
// on the same state (annotate_shot, set_known_grind) from
// mark_maintenance_done, which appends a maintenance-log entry every call.
func writeAnnotations(title string, idempotent bool) *mcpsdk.ToolAnnotations {
	destructive := false
	openWorld := false
	return &mcpsdk.ToolAnnotations{
		Title:           title,
		ReadOnlyHint:    false,
		IdempotentHint:  idempotent,
		DestructiveHint: &destructive,
		OpenWorldHint:   &openWorld,
	}
}

// ── annotate_shot ─────────────────────────────────────────────────────────

type annotateShotInput struct {
	ID           int64   `json:"id" jsonschema:"the id of the shot to annotate; use list_shots to find ids"`
	Rating       *int    `json:"rating,omitempty" jsonschema:"the user's 1-5 star rating; omit to leave the stored rating unchanged"`
	Notes        *string `json:"notes,omitempty" jsonschema:"free-text notes, up to 2000 characters; omit to leave them unchanged, pass an empty string to clear"`
	GrindSetting *string `json:"grind_setting,omitempty" jsonschema:"free-text grinder setting (dial/click position), up to 50 characters; omit to leave it unchanged"`
	TasteTag     *string `json:"taste_tag,omitempty" jsonschema:"how the shot tasted: sour, bitter, balanced or thin; feeds the grind advice and never the score; omit to leave it unchanged, pass an empty string to clear"`
	// Analysis and its source are stored apart from the user's notes.
	Analysis       *string `json:"analysis,omitempty" jsonschema:"your own analysis of the shot, up to 4000 characters. Shown as plain text with line breaks kept: start with a one-sentence conclusion (the shot page previews the first line), then short sections, each a plain heading on its own line, separated by a blank line, with '- ' at the start of a line for lists. No other Markdown: no #, **, tables, links or code, they would show as typed. Stored apart from the user's notes, replaces an earlier analysis; omit to leave it unchanged, pass an empty string to delete it"`
	AnalysisSource *string `json:"analysis_source,omitempty" jsonschema:"who wrote the analysis: your model name and version only, for example Claude Opus 5.5 or GPT-5, without the app, a date or other words; the same every time; up to 100 characters; required when analysis is set"`
	// Bean and dose link the shot to the library (#1991).
	BeanID *int64   `json:"bean_id,omitempty" jsonschema:"the library bean the shot was brewed with; use list_beans to find ids. Links the shot to that bean, so its stock, bean age and per-bean statistics follow; omit to leave the bean unchanged"`
	DoseG  *float64 `json:"dose_g,omitempty" jsonschema:"ground coffee dosed in, grams: more than 0, at most 100; omit to leave the dose unchanged"`
}

type annotateShotOutput struct {
	ID           int64         `json:"id" jsonschema:"the annotated shot's id"`
	Rating       *int          `json:"rating,omitempty" jsonschema:"the shot's 1-5 star rating after the change"`
	Notes        *string       `json:"notes,omitempty" jsonschema:"the shot's notes after the change"`
	GrindSetting *string       `json:"grind_setting,omitempty" jsonschema:"the shot's grinder setting after the change"`
	TasteTag     *string       `json:"taste_tag,omitempty" jsonschema:"the shot's taste tag after the change"`
	Analysis     *shotAnalysis `json:"analysis,omitempty" jsonschema:"the shot's saved analysis after the change"`
	// The library link and the dose (#1991).
	BeanID *int64   `json:"bean_id,omitempty" jsonschema:"the shot's library bean id after the change"`
	Bean   *string  `json:"bean,omitempty" jsonschema:"the shot's bean (coffee) name after the change"`
	DoseG  *float64 `json:"dose_g,omitempty" jsonschema:"the shot's dose in grams after the change"`
}

type shotAnalysis struct {
	Text    string `json:"text" jsonschema:"the analysis text"`
	Source  string `json:"source" jsonschema:"who wrote it, as that assistant named itself"`
	SavedAt string `json:"saved_at" jsonschema:"when it was saved, RFC 3339 UTC"`
}

// ── set_known_grind ───────────────────────────────────────────────────────

type setKnownGrindInput struct {
	BeanID       int64  `json:"bean_id" jsonschema:"the bean whose known grind setting to record; use list_beans to find ids"`
	Grinder      string `json:"grinder" jsonschema:"the grinder the setting applies to, matched case-insensitively"`
	GrindSetting string `json:"grind_setting" jsonschema:"the remembered winning grind setting (dial/click position)"`
}

type setKnownGrindOutput struct {
	BeanID             int64               `json:"bean_id" jsonschema:"the updated bean's id"`
	BeanName           string              `json:"bean_name" jsonschema:"the updated bean's name"`
	KnownGrindSettings []knownGrindSetting `json:"known_grind_settings" jsonschema:"the bean's known grind settings after the change, newest first"`
}

// ── mark_maintenance_done ─────────────────────────────────────────────────

type markMaintenanceDoneInput struct {
	Task      string `json:"task" jsonschema:"the maintenance task to mark done"`
	MachineID int64  `json:"machine_id,omitempty" jsonschema:"the machine the task belongs to; omit or 0 for the default machine"`
	Notes     string `json:"notes,omitempty" jsonschema:"optional free-text note stored with the maintenance-log entry, up to 500 characters"`
}

type markMaintenanceDoneOutput struct {
	Task       string `json:"task" jsonschema:"the canonical task key that was marked done"`
	MachineID  int64  `json:"machine_id" jsonschema:"the machine the task was marked done for"`
	Status     string `json:"status" jsonschema:"recomputed due state after the change: due, soon, ok or never"`
	ShotsSince int    `json:"shots_since" jsonschema:"shots pulled since the task was last marked done"`
	DaysSince  *int64 `json:"days_since,omitempty" jsonschema:"days since the task was last marked done"`
}

func registerWriteTools(srv *mcpsdk.Server, deps Deps) {
	mcpsdk.AddTool(srv, &mcpsdk.Tool{
		Name:         "annotate_shot",
		Title:        "Annotate shot",
		Description:  "Change one shot's annotation: its 1-5 star rating, free-text notes, free-text grinder setting (dial/click position), taste tag, the library bean it was brewed with (bean_id from list_beans), its dose in grams and your own analysis of it. Put your analysis in analysis, never in notes: notes hold the user's own words. Setting the bean links the shot to that library bean the same way the app does, so the bean's stock, the shot's bean age and the per-bean statistics follow; an unknown bean_id is rejected. A mixed shot (several beans) keeps its beans and dose: change those in the app. Only the fields you pass change; every other stored field (grinder, order info, ...) is preserved. The change is persisted immediately. Provide at least one field.",
		Annotations:  writeAnnotations("Annotate shot", true),
		InputSchema:  annotateShotSchema(),
		OutputSchema: mustSchema[annotateShotOutput](),
	}, func(_ context.Context, _ *mcpsdk.CallToolRequest, in annotateShotInput) (*mcpsdk.CallToolResult, annotateShotOutput, error) {
		out, err := annotateShot(deps, in)
		return nil, out, err
	})

	mcpsdk.AddTool(srv, &mcpsdk.Tool{
		Name:         "set_known_grind",
		Title:        "Set known grind",
		Description:  "Remember a bean's winning grind setting for a grinder: inserts a new (grinder, setting) entry or overwrites the existing one for that grinder, kept newest first and capped at 10. Grinder names are matched case-insensitively. The change is persisted immediately.",
		Annotations:  writeAnnotations("Set known grind", true),
		InputSchema:  setKnownGrindSchema(),
		OutputSchema: mustSchema[setKnownGrindOutput](),
	}, func(_ context.Context, _ *mcpsdk.CallToolRequest, in setKnownGrindInput) (*mcpsdk.CallToolResult, setKnownGrindOutput, error) {
		out, err := setKnownGrind(deps, in)
		return nil, out, err
	})

	mcpsdk.AddTool(srv, &mcpsdk.Tool{
		Name:         "mark_maintenance_done",
		Title:        "Mark maintenance done",
		Description:  "Mark a maintenance task as done now: stamps the task's last-done time and appends a maintenance-log entry, both persisted immediately. The response is the task's recomputed state (status, shots and days since). Task is one of the static tasks listed in the schema; the optional note is stored with the log entry.",
		Annotations:  writeAnnotations("Mark maintenance done", false),
		InputSchema:  markMaintenanceDoneSchema(),
		OutputSchema: mustSchema[markMaintenanceDoneOutput](),
	}, func(_ context.Context, _ *mcpsdk.CallToolRequest, in markMaintenanceDoneInput) (*mcpsdk.CallToolResult, markMaintenanceDoneOutput, error) {
		out, err := markMaintenanceDone(deps, in)
		return nil, out, err
	})
}

func annotateShotSchema() *jsonschema.Schema {
	s := mustSchema[annotateShotInput]()
	if p := schemaProp(s, "rating"); p != nil {
		p.Minimum = jsonschema.Ptr(1.0)
		p.Maximum = jsonschema.Ptr(5.0)
	}
	if p := schemaProp(s, "notes"); p != nil {
		p.MaxLength = jsonschema.Ptr(maxAnnotateNotes)
	}
	if p := schemaProp(s, "grind_setting"); p != nil {
		p.MaxLength = jsonschema.Ptr(maxGrindSettingLen)
	}
	if p := schemaProp(s, "taste_tag"); p != nil {
		p.Enum = stringEnum(append(shots.TasteTags(), ""))
	}
	if p := schemaProp(s, "analysis"); p != nil {
		p.MaxLength = jsonschema.Ptr(shots.MaxAnalysisText)
	}
	if p := schemaProp(s, "analysis_source"); p != nil {
		p.MaxLength = jsonschema.Ptr(shots.MaxAnalysisSource)
	}
	if p := schemaProp(s, "bean_id"); p != nil {
		p.Minimum = jsonschema.Ptr(1.0)
	}
	if p := schemaProp(s, "dose_g"); p != nil {
		p.ExclusiveMinimum = jsonschema.Ptr(0.0)
		p.Maximum = jsonschema.Ptr(maxDoseG)
	}
	return s
}

func setKnownGrindSchema() *jsonschema.Schema {
	s := mustSchema[setKnownGrindInput]()
	if p := schemaProp(s, "grinder"); p != nil {
		p.MinLength = jsonschema.Ptr(1)
		p.MaxLength = jsonschema.Ptr(maxGrinderNameLen)
	}
	if p := schemaProp(s, "grind_setting"); p != nil {
		p.MinLength = jsonschema.Ptr(1)
		p.MaxLength = jsonschema.Ptr(maxGrindSettingLen)
	}
	return s
}

func markMaintenanceDoneSchema() *jsonschema.Schema {
	s := mustSchema[markMaintenanceDoneInput]()
	if p := schemaProp(s, "task"); p != nil {
		p.Enum = stringEnum(maintenance.StaticTaskKeys())
	}
	if p := schemaProp(s, "notes"); p != nil {
		p.MaxLength = jsonschema.Ptr(maxMaintenanceNotes)
	}
	if p := schemaProp(s, "machine_id"); p != nil {
		p.Minimum = jsonschema.Ptr(0.0)
	}
	return s
}

func stringEnum(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

// publishDataChanged reports a successful change to the host's hook, if any. A
// nil hook (every test that does not set one) is a no-op.
func publishDataChanged(deps Deps, kind, id string) {
	if deps.OnDataChanged != nil {
		deps.OnDataChanged(kind, id)
	}
}

// fitGrindSetting applies a grinder's scale to a setting an MCP client wants to
// save (#1961): canonical form when it fits, an error naming the valid range
// when not. Without a scale the setting is returned as given. The grinder is
// looked up by grinderID when it is > 0 (a stored shot, #2328), else by name.
func fitGrindSetting(deps Deps, grinderID int64, grinder, setting string) (string, error) {
	if deps.Library == nil {
		return setting, nil
	}
	lib, err := deps.Library.GetLibrary()
	if err != nil {
		log.Printf("mcp: reading the grinder scale: %v", err)
		return setting, nil
	}
	scale := grindscale.ForGrinder(lib.Grinders, grinderID, grinder)
	if scale == nil {
		return setting, nil
	}
	normalized, err := scale.Normalize(setting)
	if err != nil {
		return "", fmt.Errorf("grind_setting %q does not fit grinder %q: it %w", setting, grinder, err)
	}
	return normalized, nil
}

// analysisPatch is the annotation value for in's analysis: nil (delete) for an
// empty text, else the text with its source.
func analysisPatch(in annotateShotInput) (any, error) {
	source := ""
	if in.AnalysisSource != nil {
		source = strings.TrimSpace(*in.AnalysisSource)
	}
	switch {
	case in.Analysis == nil && in.AnalysisSource != nil:
		return nil, fmt.Errorf("analysis_source was given without analysis; pass both")
	case in.Analysis == nil || *in.Analysis == "":
		return nil, nil
	case strings.TrimSpace(*in.Analysis) == "":
		return nil, fmt.Errorf("analysis is blank: pass the text, or an empty string to delete the saved analysis")
	case source == "":
		return nil, fmt.Errorf("analysis_source is required with analysis: pass your model name and version, for example Claude Opus 5.5")
	}
	return map[string]any{"text": *in.Analysis, "source": source}, nil
}

func annotateShot(deps Deps, in annotateShotInput) (annotateShotOutput, error) {
	if deps.Shots == nil {
		return annotateShotOutput{}, fmt.Errorf("shot history is not available")
	}
	if in.Rating == nil && in.Notes == nil && in.GrindSetting == nil && in.TasteTag == nil && in.Analysis == nil && in.AnalysisSource == nil && in.BeanID == nil && in.DoseG == nil {
		return annotateShotOutput{}, fmt.Errorf("nothing to change: provide at least one of rating, notes, grind_setting, taste_tag, analysis, bean_id or dose_g")
	}
	if in.BeanID != nil && *in.BeanID <= 0 {
		return annotateShotOutput{}, fmt.Errorf("bean_id %d is not a library bean id; use list_beans to find ids", *in.BeanID)
	}
	if in.DoseG != nil && !(*in.DoseG > 0 && *in.DoseG <= maxDoseG) {
		return annotateShotOutput{}, fmt.Errorf("dose_g %g is out of range: use more than 0 and at most %g grams", *in.DoseG, maxDoseG)
	}
	analysis, err := analysisPatch(in)
	if err != nil {
		return annotateShotOutput{}, err
	}
	// Check existence first so an unknown id reports the same actionable error
	// the read tools do, instead of relying on the annotations FK failure.
	shot, err := deps.Shots.GetByID(in.ID)
	if err != nil {
		log.Printf("mcp: annotate_shot %d: %v", in.ID, err)
		return annotateShotOutput{}, fmt.Errorf("could not read shot %d; try again", in.ID)
	}
	if shot == nil {
		return annotateShotOutput{}, fmt.Errorf("shot %d not found; use list_shots to find ids", in.ID)
	}
	if (in.BeanID != nil || in.DoseG != nil) && shots.IsBeanMix(annotationMap(shot)) {
		return annotateShotOutput{}, fmt.Errorf("shot %d is a mixed shot (several beans); change its beans and dose in the app", in.ID)
	}
	// Same PatchAnnotation merge as the HTTP endpoint (#1273, #1411): unknown
	// keys survive and stock bookkeeping runs in the same save.
	patch := map[string]any{}
	if in.Rating != nil {
		patch["rating"] = float64(*in.Rating)
	}
	if in.Notes != nil {
		patch["notes"] = *in.Notes
	}
	if in.GrindSetting != nil {
		stored, _ := shot["annotation"].(map[string]any)
		setting, err := fitGrindSetting(deps, shots.AnnotationGrinderID(stored), annotationString(shot, "grinder"), *in.GrindSetting)
		if err != nil {
			return annotateShotOutput{}, err
		}
		patch["grindSetting"] = setting
	}
	if in.TasteTag != nil {
		patch["tasteTag"] = *in.TasteTag
	}
	if in.Analysis != nil {
		patch["analysis"] = analysis
	}
	if in.BeanID != nil {
		name, err := libraryBeanName(deps, *in.BeanID)
		if err != nil {
			return annotateShotOutput{}, err
		}
		// beanId plus the bean's name, exactly what the app's bean picker
		// saves (#1991): stock, bean age and per-bean statistics key on them.
		patch["beanId"] = float64(*in.BeanID)
		patch["coffee"] = name
		if prev := annotationFloat(shot, "beanId"); prev == nil || *prev != float64(*in.BeanID) {
			// The frozen portion, bean age and roast date described the old
			// bean. Clearing them books the portion back to its bag, and
			// PatchAnnotation derives the new bean's age from the library.
			patch["frozenPortionId"] = nil
			patch["beanAgeDays"] = nil
			patch["roastDate"] = nil
		}
	}
	if in.DoseG != nil {
		patch["dose"] = *in.DoseG
	}
	ann, err := deps.Shots.PatchAnnotation(in.ID, patch)
	if err != nil {
		var verr *shots.AnnotationValidationError
		if errors.As(err, &verr) {
			return annotateShotOutput{}, fmt.Errorf("invalid annotation: %s", formatValidationIssues(verr.Issues))
		}
		log.Printf("mcp: annotate_shot %d: saving: %v", in.ID, err)
		return annotateShotOutput{}, fmt.Errorf("could not save the annotation for shot %d; try again", in.ID)
	}
	if ann == nil {
		ann = map[string]any{}
	}
	out := annotateShotOutput{ID: in.ID}
	if rating, ok := annotationRating(ann); ok {
		out.Rating = &rating
	}
	if notes, ok := ann["notes"].(string); ok {
		out.Notes = &notes
	}
	if setting, ok := ann["grindSetting"].(string); ok {
		out.GrindSetting = &setting
	}
	if tag, ok := ann["tasteTag"].(string); ok {
		out.TasteTag = &tag
	}
	if a, ok := shots.AnalysisOf(ann); ok {
		out.Analysis = &shotAnalysis{Text: a.Text, Source: a.Source, SavedAt: a.SavedAt}
	}
	if id, ok := ann["beanId"].(float64); ok {
		beanID := int64(id)
		out.BeanID = &beanID
	}
	if coffee, ok := ann["coffee"].(string); ok {
		out.Bean = &coffee
	}
	if dose, ok := ann["dose"].(float64); ok {
		out.DoseG = &dose
	}
	// The annotation itself changes the shot; its dose also drives the library's
	// derived bag stock, so both kinds changed (#1539 slice 2).
	publishDataChanged(deps, "shot", strconv.FormatInt(in.ID, 10))
	publishDataChanged(deps, "library", "")
	if in.BeanID != nil || in.DoseG != nil {
		// A new bean or dose can take a bag below its low-stock threshold:
		// the same push the app's annotate sends.
		shots.RunAnnotationSavedHook(in.ID)
	}
	return out, nil
}

// libraryBeanName returns the name of the library bean with the given id
// (#1991). annotate_shot links a shot only to a bean the library holds: an
// unknown id is an error and is never stored.
func libraryBeanName(deps Deps, beanID int64) (string, error) {
	if deps.Library == nil {
		return "", fmt.Errorf("the coffee library is not available")
	}
	lib, err := deps.Library.GetLibrary()
	if err != nil {
		log.Printf("mcp: annotate_shot: reading the library: %v", err)
		return "", fmt.Errorf("could not read the coffee library; try again")
	}
	for _, bean := range lib.Beans {
		if entityID(bean) != beanID {
			continue
		}
		name := entityStr(bean, "name")
		if strings.TrimSpace(name) == "" {
			return "", fmt.Errorf("bean %d has no name; name it in the app first", beanID)
		}
		return name, nil
	}
	return "", fmt.Errorf("bean %d not found; use list_beans to find ids", beanID)
}

func setKnownGrind(deps Deps, in setKnownGrindInput) (setKnownGrindOutput, error) {
	if deps.Library == nil {
		return setKnownGrindOutput{}, fmt.Errorf("the coffee library is not available")
	}
	grinder := strings.TrimSpace(in.Grinder)
	grindSetting := strings.TrimSpace(in.GrindSetting)
	if grinder == "" {
		return setKnownGrindOutput{}, fmt.Errorf("grinder is required")
	}
	if grindSetting == "" {
		return setKnownGrindOutput{}, fmt.Errorf("grind_setting is required")
	}
	grindSetting, err := fitGrindSetting(deps, 0, grinder, grindSetting)
	if err != nil {
		return setKnownGrindOutput{}, err
	}
	var bean library.Entity
	err = deps.Library.Update(func(lib *library.Library) error {
		var found bool
		bean, found = library.UpsertKnownGrindSetting(lib, in.BeanID, grinder, grindSetting)
		if !found {
			return library.ErrSkipSave
		}
		return nil
	})
	if errors.Is(err, library.ErrSkipSave) {
		return setKnownGrindOutput{}, fmt.Errorf("bean %d not found; use list_beans to find ids", in.BeanID)
	}
	if err != nil {
		log.Printf("mcp: set_known_grind: updating library: %v", err)
		return setKnownGrindOutput{}, fmt.Errorf("could not update the coffee library; try again")
	}
	publishDataChanged(deps, "library", "")
	return setKnownGrindOutput{
		BeanID:             in.BeanID,
		BeanName:           entityStr(bean, "name"),
		KnownGrindSettings: knownGrinds(bean),
	}, nil
}

func markMaintenanceDone(deps Deps, in markMaintenanceDoneInput) (markMaintenanceDoneOutput, error) {
	if deps.Maintenance == nil || deps.ShotsRepo == nil || deps.Library == nil || deps.Registry == nil {
		return markMaintenanceDoneOutput{}, fmt.Errorf("maintenance data is not available")
	}
	machineID := in.MachineID
	if machineID == 0 {
		if err := deps.Registry.EnsureDefaultMachine(); err != nil {
			log.Printf("mcp: mark_maintenance_done: ensuring default machine: %v", err)
			return markMaintenanceDoneOutput{}, fmt.Errorf("could not resolve the default machine; try again")
		}
		id, err := defaultMachineID(deps.Registry)
		if err != nil {
			log.Printf("mcp: mark_maintenance_done: resolving default machine: %v", err)
			return markMaintenanceDoneOutput{}, fmt.Errorf("could not resolve the default machine; try again")
		}
		machineID = id
	} else {
		m, err := deps.Registry.GetMachine(machineID)
		if err != nil {
			log.Printf("mcp: mark_maintenance_done: machine %d: %v", machineID, err)
			return markMaintenanceDoneOutput{}, fmt.Errorf("could not read machines; try again")
		}
		if m == nil {
			return markMaintenanceDoneOutput{}, fmt.Errorf("machine %d not found; use get_machine_status to list machine ids", machineID)
		}
	}
	stats, err := maintenance.MarkTaskDone(deps.Maintenance, deps.ShotsRepo, deps.Library, deps.Registry, in.Task, in.Notes, machineID)
	if err != nil {
		if errors.Is(err, maintenance.ErrUnknownTask) {
			return markMaintenanceDoneOutput{}, fmt.Errorf("unknown maintenance task %q; use one of %s", in.Task, strings.Join(maintenance.StaticTaskKeys(), ", "))
		}
		log.Printf("mcp: mark_maintenance_done: task %q on machine %d: %v", in.Task, machineID, err)
		return markMaintenanceDoneOutput{}, fmt.Errorf("could not mark the maintenance task done; try again")
	}
	stat := stats[in.Task]
	out := markMaintenanceDoneOutput{
		Task:      in.Task,
		MachineID: machineID,
		Status:    statString(stat, "status"),
	}
	if v, ok := statInt(stat, "shotsSince"); ok {
		out.ShotsSince = boundedInt(v)
	}
	if v, ok := statInt(stat, "daysSince"); ok {
		out.DaysSince = &v
	}
	publishDataChanged(deps, "maintenance", "")
	return out, nil
}

func formatValidationIssues(issues []shots.ValidationIssue) string {
	parts := make([]string, 0, len(issues))
	for _, issue := range issues {
		parts = append(parts, issue.Path+": "+issue.Message)
	}
	return strings.Join(parts, "; ")
}

// annotationRating reads a stored annotation value as a 1-5 rating through the
// same ratingValue parser the read tools use (#1622 slice 12).
func annotationRating(ann map[string]any) (int, bool) {
	return ratingValue(ann["rating"])
}
