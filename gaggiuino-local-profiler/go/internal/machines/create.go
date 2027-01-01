package machines

import (
	"context"
	"strings"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
)

// This file (#901, Go web-UI Create/Edit follow-up) extracts POST
// /api/machines' validate -> SSRF-check -> Registry.CreateMachine sequence
// (handlers_registry.go's createMachine) into a single function so
// the validation and SSRF-guard logic lives outside the HTTP layer — the
// same discipline internal/library.CreateBean et al.
// (internal/library/create.go) apply for that domain's own Create* functions.

// ValidationError carries the 400 message CreateMachineChecked's caller
// should surface. Aliased to httputil.ValidationError (#901 code review
// finding #5) rather than redeclared — internal/library's own create.go
// used to define an identical type independently; both now share one.
type ValidationError = httputil.ValidationError

// CreateMachineChecked ports POST /api/machines' full request-body ->
// machine sequence (handlers_registry.go's createMachine): MachineInput
// field validation, then — only when a non-empty host was given — the
// #336 SSRF guard (assertMachineHost) on that host, then
// Registry.CreateMachine. Every rejection short of a DB/internal error
// comes back as a *ValidationError, mirroring createMachine's own
// "always a 400" mapping for both validate() and the SSRF guard.
func CreateMachineChecked(ctx context.Context, registry *Registry, in MachineInput) (*Machine, error) {
	if in.Type != nil && *in.Type == TypeOther {
		in.Host = new(string)
	}
	if err := requireNameAndHost(in); err != nil {
		return nil, err
	}
	if err := in.validate(true); err != nil {
		return nil, &ValidationError{Message: "invalid machine: " + err.Error()}
	}
	if in.Host != nil && *in.Host != "" {
		hostname, err := hostnameOf(*in.Host)
		if err != nil {
			return nil, &ValidationError{Message: err.Error()}
		}
		if err := assertMachineHost(ctx, hostname); err != nil {
			if isSSRFBlocked(err) {
				return nil, &ValidationError{Message: "host not allowed"}
			}
			return nil, &ValidationError{Message: err.Error()}
		}
	}
	return registry.CreateMachine(in)
}

// requireNameAndHost is the API-only rule behind the machine form's field
// errors (#2279): a name or host that a POST/PUT sends must not be blank. It
// is not part of MachineInput.validate because restore (restorableMachines)
// and the seeded default machine (#718) keep an unconfigured machine with an
// empty host valid in the registry. A PUT that leaves a field out keeps the
// stored value.
func requireNameAndHost(in MachineInput) error {
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return &ValidationError{Message: "name is required", Code: "name_required"}
	}
	if in.Host != nil && strings.TrimSpace(*in.Host) == "" && (in.Type == nil || *in.Type != TypeOther) {
		return &ValidationError{Message: "host is required", Code: "host_required"}
	}
	return nil
}
