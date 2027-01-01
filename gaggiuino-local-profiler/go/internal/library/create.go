package library

import (
	"strings"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/grindscale"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// This file extracts the read-validate-save entity-creation logic each
// create handler (handlers_beans.go's createBean et al.) already had
// inlined into its own http.ResponseWriter-bound handler, into plain
// functions taking a decoded body and returning the created entity and an
// error — the same "same service method, not new logic" discipline
// ToggleBeanActive/MarkTaskDone already established for this package's
// other web/REST-shared actions. Each REST handler below is now a thin
// wrapper: decode + rate-limit + call + map a *ValidationError to its
// existing 400 response. Keeping the validation and Library-save logic in
// these functions keeps it out of the HTTP layer. No Create* function
// returns a Library: no caller ever read one (#901 code review finding #3).

// ValidationError carries the 400 message a Create* function's caller
// should surface. Aliased to httputil.ValidationError (#901 code review
// finding #5) rather than redeclared — internal/machines' own create.go
// used to define an identical type independently; both now share one.
type ValidationError = httputil.ValidationError

// beanFields applies the user-editable bean field sanitizers shared by the
// create and restore paths (#1603), so a freshly created bean and a restored
// one can never drift: CreateBean builds its entity from these (plus id,
// stock_g, decaf, bags and the source/importedAt/sourceUrl keys) and
// SanitizeBeanFields re-runs them over a restored bean. Restore applies its
// own `name` fallback on top, so this returns the plain trimMax value.
func beanFields(body Entity) Entity {
	origins := sanitizeOrigins(body["origins"])
	if len(origins) == 0 {
		if code := sanitizeOrigin(body["origin"]); code != "" {
			origins = []any{Entity{"code": code}}
		}
	}
	origin := ""
	if len(origins) > 0 {
		if m, ok := origins[0].(Entity); ok {
			origin, _ = m["code"].(string)
		}
	}
	bestFrom, bestUntil := sanitizeBestForUse(body["bestFromDays"], body["bestUntilDays"])
	return Entity{
		"name":          trimMax(body["name"], 200),
		"roaster":       trimMax(body["roaster"], 200),
		"roastDate":     trimMax(body["roastDate"], 10),
		"notes":         trimMax(body["notes"], 1000),
		"origin":        origin,
		"origins":       origins,
		"variety":       trimMax(body["variety"], 200),
		"species":       sanitizeSpecies(body["species"]),
		"category":      sanitizeCategory(body["category"]),
		"process":       trimMax(body["process"], 200),
		"flavors":       sanitizeFlavors(body["flavors"]),
		"roastType":     sanitizeRoastType(body["roastType"]),
		"roastLevel":    sanitizeRoastLevel(body["roastLevel"]),
		"bestFromDays":  bestFrom,
		"bestUntilDays": bestUntil,
		"region":        trimMax(body["region"], 200),
		"altitude_m":    sanitizeAltitude(body["altitude_m"]),
		"importer":      trimMax(body["importer"], 200),
		"harvest":       trimMax(body["harvest"], 50),
		"price_eur":     sanitizePrice(body["price_eur"]),
		"producer":      trimMax(body["producer"], 200),
		"certification": trimMax(body["certification"], 200),
		"brewTempC":     sanitizeBrewTemp(body["brewTempC"]),
		"brewRatio":     trimMax(body["brewRatio"], 20),
		"brewTimeS":     sanitizeBrewTime(body["brewTimeS"]),
		"brewNotes":     trimMax(body["brewNotes"], 300),
		"enabled":       sanitizeEnabled(body["enabled"]),
	}
}

// beanNumberRules are the bean fields whose sanitizer drops an out-of-range
// value. The bean API rejects such a value with the rule's code instead
// (#2277), so the form can mark the field; backup restore keeps the lenient
// sanitizers (SanitizeBeanFields). The ranges live in the sanitizers
// (sanitize.go); the form's number inputs carry the same min/max for their
// message, so a range change edits both.
var beanNumberRules = []struct {
	key, code string
	valid     func(v any) bool
}{
	{"altitude_m", "altitude_range", func(v any) bool { return sanitizeAltitude(v) != nil }},
	{"price_eur", "price_range", func(v any) bool { return sanitizePrice(v) != nil }},
	{"brewTempC", "brew_temp_range", func(v any) bool { return sanitizeBrewTemp(v) != nil }},
	{"brewTimeS", "brew_time_range", func(v any) bool { return sanitizeBrewTime(v) != nil }},
	{"roastDate", "roast_date_invalid", validPastDate},
	{"stock_g", "stock_range", func(v any) bool { n, ok := jsParseFloat(v); return !ok || (n >= 0 && n <= maxBagStockG) }},
	{"brewRatio", "brew_ratio_format", func(v any) bool { s, _ := v.(string); return shots.IsBrewRatio(s) }},
}

// validPastDate reports whether v is blank or a YYYY-MM-DD date that is not in
// the future (one day of slack for browsers ahead of the server's time zone).
func validPastDate(v any) bool {
	text := trimMax(v, 10)
	if text == "" {
		return true
	}
	day, err := time.Parse("2006-01-02", text)
	return err == nil && !day.After(time.Now().AddDate(0, 0, 1))
}

// amountRule is a library number with the range its form field shows.
type amountRule struct {
	key string
	max float64
}

var (
	recipeAmounts = []amountRule{
		{"targetDose_g", 100}, {"targetYield_g", 2000}, {"targetTime_s", 3600},
		{"waterTemp_c", 100}, {"water_g", 5000}, {"ice_g", 5000},
	}
	milkAmounts = []amountRule{{"stockMl", maxMilkStockMl}}
)

const maxMilkStockMl = 20000

// amountError refuses a value outside 0 and the rule's maximum.
func amountError(body Entity, rules []amountRule) error {
	for _, rule := range rules {
		if f, ok := jsParseFloat(body[rule.key]); ok && (f < 0 || f > rule.max) {
			return &ValidationError{Message: "invalid " + rule.key}
		}
	}
	return nil
}

// beanFieldError returns a *ValidationError for the first bean field in body
// the bean would silently lose (#2277). Only keys present in body count, and
// an empty value (null or a blank string) clears the field, so it is valid.
func beanFieldError(body Entity) error {
	for _, rule := range beanNumberRules {
		v, present := body[rule.key]
		if !present || blankField(v) {
			continue
		}
		if !rule.valid(v) {
			return &ValidationError{Message: "invalid " + rule.key, Code: rule.code}
		}
	}
	return nil
}

// blankField reports whether a form value means "no value": null or a string
// that is empty after trimming.
func blankField(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) == ""
}

// CreateBean builds POST /api/library/bean's entity-construction body
// (handlers_beans.go's createBean), minus that handler's own
// rate-limit/JSON-decode steps. imageDir is only used for the
// fire-and-forget SetBeanImage download when body["imageUrl"] is set (see
// that function's own doc comment) — a plain "name + roaster" form
// submission never sets it, so that goroutine simply never launches for
// such a caller.
func CreateBean(repo *Repository, imageDir string, body Entity) (Entity, error) {
	// `!name || typeof name !== 'string' || !name.trim()` — trimMax already
	// collapses "not a string" and "blank after trim" to "", so a single
	// check on the trimmed result covers every branch.
	if trimMax(body["name"], 200) == "" {
		return nil, &ValidationError{Message: "name required"}
	}
	if err := beanFieldError(body); err != nil {
		return nil, err
	}

	stockG := floatOrNilFalsy(body["stock_g"])
	roastDate := trimMax(body["roastDate"], 10)
	batchNumber := trimMax(body["batchNumber"], 50)

	id := newID()
	bean := beanFields(body)
	bean["id"] = id
	bean["stock_g"] = stockG
	bean["decaf"] = boolOf(body["decaf"])
	if stockG != nil || roastDate != "" || batchNumber != "" {
		bean["bags"] = []any{Entity{
			"id": reserveID(id + 1), "roastDate": roastDate, "stock_g": stockG,
			"openedAt": newID(), "batchNumber": batchNumber, "sortOrder": int64(0),
		}}
	} else {
		bean["bags"] = []any{}
	}
	if source, _ := body["source"].(string); source != "" {
		bean["source"] = trimMax(body["source"], 200)
	}
	if importedAt, _ := body["importedAt"].(string); importedAt != "" {
		bean["importedAt"] = trimMax(body["importedAt"], 10)
	}
	if sourceURL, _ := body["sourceUrl"].(string); sourceURL != "" {
		bean["sourceUrl"] = safeURL(body["sourceUrl"])
	}

	if err := repo.Update(func(lib *Library) error {
		lib.Beans = append(lib.Beans, bean)
		return nil
	}); err != nil {
		return nil, err
	}

	// Fire-and-forget image download — see service.go's SetBeanImage doc
	// comment.
	if imageURL, _ := body["imageUrl"].(string); imageURL != "" {
		httputil.SafeGo("library: bean image fetch", func() { SetBeanImage(repo, imageDir, id, imageURL) })
	}

	// Fire-and-forget region -> map-coordinates geocode — a no-op unless
	// cmd/server wired GeocodeHook and region is non-empty.
	origin, _ := bean["origin"].(string)
	maybeGeocode(id, trimMax(body["region"], 200), origin)

	return bean, nil
}

// grinderScaleInput reads the optional scale of a grinder body (#1961). present
// is false when the body has no scale key; a JSON null is present with a nil
// scale, which an update takes as "remove the scale".
func grinderScaleInput(body Entity) (scale *grindscale.Scale, present bool, err error) {
	raw, present := body["scale"]
	if !present || raw == nil {
		return nil, present, nil
	}
	scale = grindscale.Parse(raw)
	if scale == nil {
		return nil, true, &ValidationError{Message: "invalid grind scale"}
	}
	return scale, true, nil
}

// CreateGrinder builds POST /api/library/grinder's entity-construction
// body (handlers_grinders.go's createGrinder).
func CreateGrinder(repo *Repository, body Entity) (Entity, error) {
	if trimMax(body["name"], 200) == "" {
		return nil, &ValidationError{Message: "name required"}
	}
	scale, _, err := grinderScaleInput(body)
	if err != nil {
		return nil, err
	}
	if !validPastDate(body["purchaseDate"]) {
		return nil, &ValidationError{Message: "invalid purchaseDate"}
	}
	purchaseDate := trimMax(body["purchaseDate"], 10)
	burrsResetAt := trimMax(body["burrsResetAt"], 10)
	if burrsResetAt == "" {
		burrsResetAt = purchaseDate
	}
	grinder := Entity{
		"id": newID(), "name": trimMax(body["name"], 200), "notes": trimMax(body["notes"], 1000),
		"burrType": trimMax(body["burrType"], 200), "purchaseDate": purchaseDate,
		"burrsResetAt": burrsResetAt,
	}
	if scale != nil {
		grinder["scale"] = scale.Map()
	}
	if err := repo.Update(func(lib *Library) error {
		lib.Grinders = append(lib.Grinders, grinder)
		if isDefault, _ := body["isDefault"].(bool); isDefault {
			setDefaultGrinder(lib.Grinders, len(lib.Grinders)-1, true)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return grinder, nil
}

// CreateBasket builds POST /api/library/basket's entity-construction body
// (handlers_baskets.go's createBasket), including its wallType/shape enum
// validation.
func CreateBasket(repo *Repository, body Entity) (Entity, error) {
	if trimMax(body["name"], 200) == "" {
		return nil, &ValidationError{Message: "name required"}
	}
	wallType, _, wallTypeOK := enumStringField(body, "wallType", basketWallTypes)
	if !wallTypeOK {
		return nil, &ValidationError{Message: "invalid wallType"}
	}
	shape, _, shapeOK := enumStringField(body, "shape", basketShapes)
	if !shapeOK {
		return nil, &ValidationError{Message: "invalid shape"}
	}
	basket := Entity{
		"id": newID(), "name": trimMax(body["name"], 200), "doseCapacity": trimMax(body["doseCapacity"], 50),
		"wallType": wallType, "shape": shape,
		"holeCount": trimMax(body["holeCount"], 50), "notes": trimMax(body["notes"], 1000),
		"updatedAt": newID(),
	}
	if err := repo.Update(func(lib *Library) error {
		lib.Baskets = append(lib.Baskets, basket)
		return nil
	}); err != nil {
		return nil, err
	}
	return basket, nil
}

// CreatePuckScreen builds POST /api/library/puckscreen's entity-construction
// body (handlers_puckscreens.go's createPuckScreen), including its
// thickness enum validation.
func CreatePuckScreen(repo *Repository, body Entity) (Entity, error) {
	if trimMax(body["name"], 200) == "" {
		return nil, &ValidationError{Message: "name required"}
	}
	thickness, _, thicknessOK := enumStringField(body, "thickness", puckScreenThicknesses)
	if !thicknessOK {
		return nil, &ValidationError{Message: "invalid thickness"}
	}
	puckScreen := Entity{
		"id": newID(), "name": trimMax(body["name"], 200), "thickness": thickness,
		"material": trimMax(body["material"], 200), "notes": trimMax(body["notes"], 1000),
		"updatedAt": newID(),
	}
	if err := repo.Update(func(lib *Library) error {
		lib.PuckScreens = append(lib.PuckScreens, puckScreen)
		return nil
	}); err != nil {
		return nil, err
	}
	return puckScreen, nil
}

// CreateMilk builds POST /api/library/milk's entity-construction body
// (handlers_milks.go's createMilk).
func CreateMilk(repo *Repository, body Entity) (Entity, error) {
	if trimMax(body["name"], 100) == "" {
		return nil, &ValidationError{Message: "name required"}
	}
	// `emoji?.trim() || '🥛'` with the shared milk-emoji rule (#1603): at
	// most 8 runes and no markup metacharacters, so a multi-code-point
	// flag/ZWJ emoji survives instead of being cut at a fixed width.
	if err := amountError(body, milkAmounts); err != nil {
		return nil, err
	}
	emoji := sanitizeMilkEmoji(body["emoji"])
	milk := Entity{
		"id": newID(), "name": trimMax(body["name"], 100),
		"emoji": emoji, "stockMl": floatOrZero(body["stockMl"]), "updatedAt": newID(),
	}
	if err := repo.Update(func(lib *Library) error {
		lib.Milks = append(lib.Milks, milk)
		return nil
	}); err != nil {
		return nil, err
	}
	return milk, nil
}

// CreateRecipe builds POST /api/library/recipe's entity-construction body
// (handlers_recipes.go's createRecipe).
func CreateRecipe(repo *Repository, body Entity) (Entity, error) {
	if trimMax(body["name"], 200) == "" {
		return nil, &ValidationError{Message: "name required"}
	}
	if err := amountError(body, recipeAmounts); err != nil {
		return nil, err
	}
	recipe := Entity{
		"id": newID(), "name": trimMax(body["name"], 200),
		"brewMethod": brewMethodOrOther(body["brewMethod"]), "drinkType": trimMax(body["drinkType"], 50),
		"targetDose_g": floatOrNilFalsy(body["targetDose_g"]), "targetYield_g": floatOrNilFalsy(body["targetYield_g"]),
		"targetTime_s": floatOrNilFalsy(body["targetTime_s"]),
		"waterTemp_c":  floatOrNilFalsy(body["waterTemp_c"]), "water_g": floatOrNilFalsy(body["water_g"]),
		"ice_g":     floatOrNilFalsy(body["ice_g"]),
		"grindSize": trimMax(body["grindSize"], 200),
		"sourceUrl": safeURL(body["sourceUrl"]),
		"steps":     parseSteps(body["steps"]),
		"notes":     trimMax(body["notes"], 1000), "profileName": trimMax(body["profileName"], 200),
		"beanName": trimMax(body["beanName"], 200),
	}
	if err := repo.Update(func(lib *Library) error {
		lib.Recipes = append(lib.Recipes, recipe)
		return nil
	}); err != nil {
		return nil, err
	}
	return recipe, nil
}

// sanitizeMilkEmoji validates raw as a short emoji, mirroring
// internal/orders' sanitizeEmoji (trim, at most 8 runes, no markup
// metacharacters) but falling back to the milk-carton default. Reused by
// CreateMilk, UpdateMilk and SanitizeMilkFields so all three agree (#1603).
func sanitizeMilkEmoji(raw any) string {
	s, _ := raw.(string)
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || len([]rune(trimmed)) > 8 || strings.ContainsAny(trimmed, "<>&\"'") {
		return "🥛"
	}
	return trimmed
}
