package library

import (
	"errors"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// This file extracts the field-patch logic each PUT /api/library/<kind>/:id
// REST handler (handlers_beans.go et al.) used to inline directly into its
// own http.HandlerFunc, into package-level functions the REST handlers now
// call as thin wrappers — the same "service layer, not the REST handler
// itself" reuse convention CreateBean et al. (create.go) already established
// for POST, applied to PUT.
//
// Every UpdateX returns (updated entity, found, error): found is false when
// id doesn't match any entity of that kind (including id==0, the noMatch
// case callers pass through unchanged — see parseIDParam's own doc comment
// on why 0 never collides with a real id). No UpdateX function returns a
// Library: no caller ever read one.

// UpdateBean applies a partial update to bean id, mirroring
// PUT /api/library/bean/:id's own field-by-field patch semantics: omitted
// fields keep their current value. A present field the bean would lose is
// rejected before anything is written (#2277).
func UpdateBean(repo *Repository, id int64, body Entity, doseRows []shots.AnnotatedDose) (Entity, bool, error) {
	if err := beanFieldError(body); err != nil {
		return nil, false, err
	}
	var bean Entity
	needsGeocode := false
	err := repo.Update(func(lib *Library) error {
		idx := findEntityIndex(lib.Beans, id)
		if idx == -1 {
			return ErrSkipSave
		}
		bean = lib.Beans[idx]

		// Resolve the bag this update writes roastDate/stock_g/batchNumber into
		// BEFORE applying this update's own field changes: currentBag reads
		// bean["name"]/bean["stock_g"], both of which the patch below can
		// change, and the bag must be the one the user was actually drawing
		// from when they made the edit — not the array-last (newest, usually
		// still-queued) bag the old code wrote into.
		target := currentBag(bean, doseRows, lib.Beans)

		if v, present := trimMaxOrUndefined(body, "name", 200); present {
			if v != "" {
				bean["name"] = v
			}
		}
		if v, present := trimMaxOrUndefined(body, "roaster", 200); present {
			bean["roaster"] = v
		}
		if v, present := trimMaxOrUndefined(body, "roastDate", 10); present {
			bean["roastDate"] = v
		}
		if v, present := trimMaxOrUndefined(body, "notes", 1000); present {
			bean["notes"] = v
		}
		oldOrigin, _ := bean["origin"].(string)
		if _, present := body["origins"]; present {
			origins := sanitizeOrigins(body["origins"])
			bean["origins"] = origins
			origin := ""
			if len(origins) > 0 {
				if m, ok := origins[0].(Entity); ok {
					origin, _ = m["code"].(string)
				}
			}
			bean["origin"] = origin
		} else if _, present := body["origin"]; present {
			code := sanitizeOrigin(body["origin"])
			if code != "" {
				bean["origins"] = []any{Entity{"code": code}}
			} else {
				bean["origins"] = []any{}
			}
			bean["origin"] = code
		}
		if v, present := body["variety"]; present {
			bean["variety"] = trimMax(v, 200)
		}
		if _, present := body["species"]; present {
			bean["species"] = sanitizeSpecies(body["species"])
		}
		if _, present := body["category"]; present {
			bean["category"] = sanitizeCategory(body["category"])
		}
		if _, present := body["process"]; present {
			bean["process"] = trimMax(body["process"], 200)
		}
		if _, present := body["flavors"]; present {
			bean["flavors"] = sanitizeFlavors(body["flavors"])
		}
		if _, present := body["pinnedProfiles"]; present {
			// #1963: the client sends the whole list; an empty list clears it.
			bean["pinnedProfiles"] = sanitizePinnedProfiles(body["pinnedProfiles"])
		}
		if _, present := body["roastType"]; present {
			bean["roastType"] = sanitizeRoastType(body["roastType"])
		}
		// #1977: the optional per-bean "best for use" window is both-or-none —
		// sending either bound (or a clear with both empty) rewrites the pair, so
		// one bound can never linger from an earlier edit.
		_, fromPresent := body["bestFromDays"]
		_, untilPresent := body["bestUntilDays"]
		if fromPresent || untilPresent {
			bean["bestFromDays"], bean["bestUntilDays"] = sanitizeBestForUse(body["bestFromDays"], body["bestUntilDays"])
		}
		if _, present := body["roastLevel"]; present {
			bean["roastLevel"] = sanitizeRoastLevel(body["roastLevel"])
		}
		if _, present := body["altitude_m"]; present {
			bean["altitude_m"] = sanitizeAltitude(body["altitude_m"])
		}
		if _, present := body["importer"]; present {
			bean["importer"] = trimMax(body["importer"], 200)
		}
		if _, present := body["harvest"]; present {
			bean["harvest"] = trimMax(body["harvest"], 50)
		}
		if _, present := body["price_eur"]; present {
			bean["price_eur"] = sanitizePrice(body["price_eur"])
		}
		if _, present := body["producer"]; present {
			bean["producer"] = trimMax(body["producer"], 200)
		}
		if _, present := body["certification"]; present {
			bean["certification"] = trimMax(body["certification"], 200)
		}
		if _, present := body["brewTempC"]; present {
			bean["brewTempC"] = sanitizeBrewTemp(body["brewTempC"])
		}
		if _, present := body["brewRatio"]; present {
			bean["brewRatio"] = trimMax(body["brewRatio"], 20)
		}
		if _, present := body["brewTimeS"]; present {
			bean["brewTimeS"] = sanitizeBrewTime(body["brewTimeS"])
		}
		if _, present := body["brewNotes"]; present {
			bean["brewNotes"] = trimMax(body["brewNotes"], 300)
		}
		// A region change clears the stale `location` AND triggers a fire-and-forget
		// re-geocode (maybeGeocode below, after the save) when the new region is
		// non-empty.
		if _, present := body["region"]; present {
			newRegion := trimMax(body["region"], 200)
			oldRegion, _ := bean["region"].(string)
			bean["region"] = newRegion
			if newRegion != oldRegion {
				bean["location"] = nil
			}
		}
		// The country is part of the lookup. A bean without a location is looked
		// up again on every save, because an earlier lookup may have failed; a
		// known miss comes from the cache.
		if origin, _ := bean["origin"].(string); origin != oldOrigin {
			bean["location"] = nil
		}
		needsGeocode = bean["location"] == nil
		if _, present := body["stock_g"]; present {
			bean["stock_g"] = floatOrNilFalsy(body["stock_g"])
		}
		if _, present := body["decaf"]; present {
			bean["decaf"] = boolOf(body["decaf"])
		}
		if _, present := body["enabled"]; present {
			bean["enabled"] = sanitizeEnabled(body["enabled"])
		}
		// #1958: the newest bag the "bean is empty" offer was resolved for. It
		// only moves forward, so a stale device cannot offer a bean again.
		if v, present := body["emptyOfferBagId"]; present {
			if id, ok := jsParseIntLoose(v); ok && id >= 0 {
				current, hasCurrent := jsParseIntLoose(bean["emptyOfferBagId"])
				if !hasCurrent || id > current {
					bean["emptyOfferBagId"] = id
				}
			}
		}

		_, roastDatePresent := body["roastDate"]
		_, stockPresent := body["stock_g"]
		_, batchPresent := body["batchNumber"]
		if target != nil && (roastDatePresent || stockPresent || batchPresent) {
			if roastDatePresent {
				target["roastDate"] = trimMax(body["roastDate"], 10)
			}
			if stockPresent {
				target["stock_g"] = floatOrNilFalsy(body["stock_g"])
			}
			if batchPresent {
				target["batchNumber"] = trimMax(body["batchNumber"], 50)
			}
		}

		lib.Beans[idx] = bean
		return nil
	})
	if errors.Is(err, ErrSkipSave) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if needsGeocode {
		region, _ := bean["region"].(string)
		origin, _ := bean["origin"].(string)
		maybeGeocode(id, region, origin)
	}
	return bean, true, nil
}

// setDefaultGrinder makes grinders[idx] the library's one default, or clears
// its flag. Only the default carries the key, so a library without a default
// stores exactly what it always stored.
func setDefaultGrinder(grinders []Entity, idx int, isDefault bool) {
	if !isDefault {
		delete(grinders[idx], "isDefault")
		return
	}
	for _, g := range grinders {
		delete(g, "isDefault")
	}
	grinders[idx]["isDefault"] = true
}

// UpdateGrinder applies a partial update to grinder id, mirroring
// PUT /api/library/grinder/:id.
func UpdateGrinder(repo *Repository, id int64, body Entity) (Entity, bool, error) {
	scale, scalePresent, err := grinderScaleInput(body)
	if err != nil {
		return nil, false, err
	}
	if !validPastDate(body["purchaseDate"]) {
		return nil, false, &ValidationError{Message: "invalid purchaseDate"}
	}
	var grinder Entity
	err = repo.Update(func(lib *Library) error {
		idx := findEntityIndex(lib.Grinders, id)
		if idx == -1 {
			return ErrSkipSave
		}
		grinder = lib.Grinders[idx]
		if v, present := trimMaxOrUndefined(body, "name", 200); present {
			if v != "" {
				grinder["name"] = v
				// #2379: the beans' remembered settings follow the rename.
				renameKnownGrindGrinder(lib.Beans, id, v)
			}
		}
		if v, present := trimMaxOrUndefined(body, "notes", 1000); present {
			grinder["notes"] = v
		}
		if v, present := trimMaxOrUndefined(body, "burrType", 200); present {
			grinder["burrType"] = v
		}
		if v, present := trimMaxOrUndefined(body, "purchaseDate", 10); present {
			grinder["purchaseDate"] = v
		}
		if v, present := trimMaxOrUndefined(body, "burrsResetAt", 10); present {
			grinder["burrsResetAt"] = v
		}
		if v, present := body["isDefault"]; present {
			isDefault, _ := v.(bool)
			setDefaultGrinder(lib.Grinders, idx, isDefault)
		}
		if scalePresent {
			if scale == nil {
				delete(grinder, "scale")
			} else {
				grinder["scale"] = scale.Map()
			}
		}
		lib.Grinders[idx] = grinder
		return nil
	})
	if errors.Is(err, ErrSkipSave) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return grinder, true, nil
}

// UpdateBasket applies a partial update to basket id (PUT
// /api/library/basket/:id), including its wallType/shape enum validation
// (an invalid value returns a *ValidationError).
func UpdateBasket(repo *Repository, id int64, body Entity) (Entity, bool, error) {
	var basket Entity
	err := repo.Update(func(lib *Library) error {
		idx := findEntityIndex(lib.Baskets, id)
		if idx == -1 {
			return ErrSkipSave
		}
		// The enum check has always run after the not-found test, so an unknown
		// id still reports not-found rather than a 400.
		wallType, wallTypePresent, wallTypeOK := enumStringField(body, "wallType", basketWallTypes)
		if !wallTypeOK {
			return &ValidationError{Message: "invalid wallType"}
		}
		shape, shapePresent, shapeOK := enumStringField(body, "shape", basketShapes)
		if !shapeOK {
			return &ValidationError{Message: "invalid shape"}
		}
		basket = lib.Baskets[idx]
		if v, present := trimMaxOrUndefined(body, "name", 200); present {
			if v != "" {
				basket["name"] = v
			}
		}
		if v, present := trimMaxOrUndefined(body, "doseCapacity", 50); present {
			basket["doseCapacity"] = v
		}
		if wallTypePresent {
			basket["wallType"] = wallType
		}
		if shapePresent {
			basket["shape"] = shape
		}
		if v, present := trimMaxOrUndefined(body, "holeCount", 50); present {
			basket["holeCount"] = v
		}
		if v, present := trimMaxOrUndefined(body, "notes", 1000); present {
			basket["notes"] = v
		}
		basket["updatedAt"] = newID()
		lib.Baskets[idx] = basket
		return nil
	})
	if errors.Is(err, ErrSkipSave) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return basket, true, nil
}

// UpdatePuckScreen applies a partial update to puck screen id, mirroring
// PUT /api/library/puckscreen/:id.
func UpdatePuckScreen(repo *Repository, id int64, body Entity) (Entity, bool, error) {
	var puckScreen Entity
	err := repo.Update(func(lib *Library) error {
		idx := findEntityIndex(lib.PuckScreens, id)
		if idx == -1 {
			return ErrSkipSave
		}
		// The enum check has always run after the not-found test, so an unknown
		// id still reports not-found rather than a 400.
		thickness, thicknessPresent, thicknessOK := enumStringField(body, "thickness", puckScreenThicknesses)
		if !thicknessOK {
			return &ValidationError{Message: "invalid thickness"}
		}
		puckScreen = lib.PuckScreens[idx]
		if v, present := trimMaxOrUndefined(body, "name", 200); present {
			if v != "" {
				puckScreen["name"] = v
			}
		}
		if thicknessPresent {
			puckScreen["thickness"] = thickness
		}
		if v, present := trimMaxOrUndefined(body, "material", 200); present {
			puckScreen["material"] = v
		}
		if v, present := trimMaxOrUndefined(body, "notes", 1000); present {
			puckScreen["notes"] = v
		}
		puckScreen["updatedAt"] = newID()
		lib.PuckScreens[idx] = puckScreen
		return nil
	})
	if errors.Is(err, ErrSkipSave) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return puckScreen, true, nil
}

// UpdateMilk applies a partial update to milk id, mirroring
// PUT /api/library/milk/:id.
func UpdateMilk(repo *Repository, id int64, body Entity) (Entity, bool, error) {
	if err := amountError(body, milkAmounts); err != nil {
		return nil, false, err
	}
	var milk Entity
	err := repo.Update(func(lib *Library) error {
		idx := findEntityIndex(lib.Milks, id)
		if idx == -1 {
			return ErrSkipSave
		}
		milk = lib.Milks[idx]
		if v, present := body["name"]; present {
			if s := trimMax(v, 100); s != "" {
				milk["name"] = s
			}
		}
		if v, present := body["emoji"]; present {
			milk["emoji"] = sanitizeMilkEmoji(v)
		}
		if _, present := body["stockMl"]; present {
			milk["stockMl"] = floatOrZero(body["stockMl"])
		}
		milk["updatedAt"] = newID()
		lib.Milks[idx] = milk
		return nil
	})
	if errors.Is(err, ErrSkipSave) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return milk, true, nil
}

// UpdateRecipe applies a partial update to recipe id, mirroring
// PUT /api/library/recipe/:id.
func UpdateRecipe(repo *Repository, id int64, body Entity) (Entity, bool, error) {
	if err := amountError(body, recipeAmounts); err != nil {
		return nil, false, err
	}
	var recipe Entity
	err := repo.Update(func(lib *Library) error {
		idx := findEntityIndex(lib.Recipes, id)
		if idx == -1 {
			return ErrSkipSave
		}
		recipe = lib.Recipes[idx]
		if v, present := trimMaxOrUndefined(body, "name", 200); present {
			if v != "" {
				recipe["name"] = v
			}
		}
		if _, present := body["brewMethod"]; present {
			recipe["brewMethod"] = brewMethodOrOther(body["brewMethod"])
		}
		if v, present := trimMaxOrUndefined(body, "drinkType", 50); present {
			recipe["drinkType"] = v
		}
		if _, present := body["targetDose_g"]; present {
			recipe["targetDose_g"] = floatOrNilFalsy(body["targetDose_g"])
		}
		if _, present := body["targetYield_g"]; present {
			recipe["targetYield_g"] = floatOrNilFalsy(body["targetYield_g"])
		}
		if _, present := body["targetTime_s"]; present {
			recipe["targetTime_s"] = floatOrNilFalsy(body["targetTime_s"])
		}
		if _, present := body["waterTemp_c"]; present {
			recipe["waterTemp_c"] = floatOrNilFalsy(body["waterTemp_c"])
		}
		if _, present := body["water_g"]; present {
			recipe["water_g"] = floatOrNilFalsy(body["water_g"])
		}
		if _, present := body["ice_g"]; present {
			recipe["ice_g"] = floatOrNilFalsy(body["ice_g"])
		}
		if v, present := trimMaxOrUndefined(body, "grindSize", 200); present {
			recipe["grindSize"] = v
		}
		if _, present := body["sourceUrl"]; present {
			recipe["sourceUrl"] = safeURL(body["sourceUrl"])
		}
		if _, present := body["steps"]; present {
			recipe["steps"] = parseSteps(body["steps"])
		}
		if v, present := trimMaxOrUndefined(body, "notes", 1000); present {
			recipe["notes"] = v
		}
		if v, present := trimMaxOrUndefined(body, "profileName", 200); present {
			recipe["profileName"] = v
		}
		if v, present := trimMaxOrUndefined(body, "beanName", 200); present {
			recipe["beanName"] = v
		}
		lib.Recipes[idx] = recipe
		return nil
	})
	if errors.Is(err, ErrSkipSave) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return recipe, true, nil
}
