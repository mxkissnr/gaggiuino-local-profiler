package machines

import "context"

// This file (#901, Go web-UI full Edit-UI pass) extracts PUT
// /api/machines/:id's validate -> SSRF-check -> Registry.UpdateMachine
// sequence (handlers_registry.go's updateMachine) into a single function so
// the validation and SSRF-guard logic lives outside the HTTP layer — the
// update-side counterpart to CreateMachineChecked (create.go), same rationale.
//
// Unlike CreateMachineChecked, a not-found id is a plain (nil, nil, false)
// return rather than a *ValidationError — 404 and 400 are different
// response classes for callers (internal/machines/handlers_registry.go's
// updateMachine keeps its own up-front existence check for the same
// 404-before-400 ordering reason its doc comment already explains; this
// function's own existence check, inside Registry.UpdateMachine, is enough
// for a caller that has no such ordering requirement).
func UpdateMachineChecked(ctx context.Context, registry *Registry, id int64, in MachineInput, onHostChanged func(oldHost string)) (*Machine, bool, error) {
	existing, err := registry.GetMachine(id)
	if err != nil {
		return nil, false, err
	}
	if existing == nil {
		return nil, false, nil
	}
	if in.Type == nil {
		in.Type = &existing.Type
	}
	if *in.Type == TypeOther {
		in.Host = new(string)
	}
	// #2602: a pulled machine's shot numbers are its own counter, an "other"
	// machine's are given out by GLP. Mixing both would skip or overwrite shots.
	if (*in.Type == TypeOther) != (existing.Type == TypeOther) {
		has, err := registry.hasShots(id)
		if err != nil {
			return nil, false, err
		}
		if has {
			return nil, false, &ValidationError{Message: "a machine with shots cannot change to or from type \"other\"; add a new machine instead", Code: "type_has_shots"}
		}
	}
	if err := requireNameAndHost(in); err != nil {
		return nil, false, err
	}
	if err := in.validate(false); err != nil {
		return nil, false, &ValidationError{Message: "invalid machine: " + err.Error()}
	}
	if in.Host != nil && *in.Host != "" {
		hostname, err := hostnameOf(*in.Host)
		if err != nil {
			return nil, false, &ValidationError{Message: err.Error()}
		}
		if err := assertMachineHost(ctx, hostname); err != nil {
			if isSSRFBlocked(err) {
				return nil, false, &ValidationError{Message: "host not allowed"}
			}
			return nil, false, &ValidationError{Message: err.Error()}
		}
	}
	machine, err := registry.UpdateMachine(id, in, onHostChanged)
	if err != nil {
		return nil, false, err
	}
	if machine == nil {
		return nil, false, nil
	}
	return machine, true, nil
}
