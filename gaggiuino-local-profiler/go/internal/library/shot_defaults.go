package library

// ResolveShotDefaults brings the shot defaults in step with the library: a
// linked bean gets its current name, and a linked bean, basket or puck screen
// that is not in the library any more is dropped, so a new shot is never
// prefilled with it. A bean saved by name only stays as typed (#1960).
func ResolveShotDefaults(lib Library, defaults map[string]any) {
	if id, ok := idOf(defaults, "beanId"); ok {
		if bean := findBean(lib.Beans, beanQuery{id: id, hasID: true}); bean != nil {
			defaults["coffee"] = bean["name"]
		} else {
			defaults["beanId"], defaults["coffee"] = nil, nil
		}
	}
	for key, list := range map[string][]Entity{"basketId": lib.Baskets, "puckScreenId": lib.PuckScreens} {
		if id, ok := idOf(defaults, key); ok && !hasID(list, id) {
			defaults[key] = nil
		}
	}
}

func hasID(list []Entity, id int64) bool {
	for _, e := range list {
		if v, ok := idOf(e, "id"); ok && v == id {
			return true
		}
	}
	return false
}
