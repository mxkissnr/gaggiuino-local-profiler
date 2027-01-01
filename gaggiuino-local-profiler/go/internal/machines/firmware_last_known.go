package machines

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/httputil"
)

// LastKnownFirmware is the firmware a machine reported the last time it was
// read (#2700), shown while the machine is off.
type LastKnownFirmware struct {
	Installed         string  `json:"installed"`
	InstalledFrontend *string `json:"installedFrontend"`
	// Partial marks two different hashes: the last update did not finish (#2229).
	Partial bool  `json:"partial"`
	ReadAt  int64 `json:"readAt"` // unix ms
}

// saveLastKnownFirmware stores what the machine just reported. The host and
// type go with it, so a row never describes another machine after an edit or
// a restore.
func (r *Registry) saveLastKnownFirmware(m *Machine, installed string, frontend *string) error {
	_, err := r.db.Exec(`INSERT OR REPLACE INTO machine_firmware
		(machine_id, type, host, installed, installed_frontend, read_at) VALUES (?, ?, ?, ?, ?, ?)`,
		m.ID, m.Type, m.Host, installed, frontend, time.Now().UnixMilli())
	if err != nil {
		return fmt.Errorf("machines: storing firmware of #%d: %w", m.ID, err)
	}
	return nil
}

// lastKnownFirmware returns nil when nothing was ever read from this machine
// at its current type and host.
func (r *Registry) lastKnownFirmware(m *Machine) (*LastKnownFirmware, error) {
	var out LastKnownFirmware
	err := r.db.QueryRow(`SELECT installed, installed_frontend, read_at FROM machine_firmware
		WHERE machine_id = ? AND type = ? AND host = ?`, m.ID, m.Type, m.Host).
		Scan(&out.Installed, &out.InstalledFrontend, &out.ReadAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("machines: reading stored firmware of #%d: %w", m.ID, err)
	}
	out.Partial = out.InstalledFrontend != nil && *out.InstalledFrontend != out.Installed
	return &out, nil
}

// withLastKnownFirmware stores the version in a firmware answer, or adds the
// stored one as lastKnown when the machine gave none. installed stays null
// then: clients read it as "the machine answered".
func (h *Handlers) withLastKnownFirmware(m *Machine, info map[string]any) map[string]any {
	info["lastKnown"] = nil
	if installed, _ := info["installed"].(string); installed != "" {
		var frontend *string
		if front, _ := info["installedFrontend"].(string); front != "" {
			frontend = &front
		}
		if err := h.registry.saveLastKnownFirmware(m, installed, frontend); err != nil {
			slog.Warn("firmware version not stored", "err", err)
		}
		return info
	}
	last, err := h.registry.lastKnownFirmware(m)
	if err != nil {
		slog.Warn("stored firmware version not read", "err", err)
	} else if last != nil {
		info["lastKnown"] = last
	}
	return info
}

// RememberFirmware reads and stores the firmware of a machine that is on and
// reports whether that worked. The poller calls it once per reachable stretch,
// so the version is known even if nobody opened the settings meanwhile.
func (h *Handlers) RememberFirmware(ctx context.Context, m *Machine) bool {
	adapter, err := h.GetAdapter(m)
	if err != nil {
		return false
	}
	info := map[string]any{}
	if mate, ok := adapter.(*GaggiMateAdapter); ok {
		info = mate.FirmwareInfo(ctx, m, false)
	} else {
		var raw json.RawMessage
		httputil.SafeCall("machines: firmware version for later", func() {
			raw, _ = adapter.GetSettings(ctx, m, "versions")
		})
		core, front := installedVersions(raw)
		info["installed"], info["installedFrontend"] = nullOr(core), nullOr(front)
	}
	if installed, _ := info["installed"].(string); installed == "" {
		return false
	}
	h.withLastKnownFirmware(m, info)
	return true
}
