package backup

import (
	"sort"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/achievements"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machinebackups"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/uiprefs"
)

// This file handles the "gather the small stuff" half of backup export:
// every backup section EXCEPT shots, annotations and images. Shots stream one
// page at a time (shots.Repository.ForEachShotForBackup), annotations
// accumulate during that stream, and images travel as real zip entries / a
// streamed base64 map — all in stream.go's writeBundleJSON, which composes
// the bundle JSON object incrementally so peak memory is O(one shot + one
// image), independent of dataset size (#959).

// glpVersion is stamped into the backup bundle metadata. config.yaml's
// `version:` is canonical; this const must match it and is bumped alongside
// it at release time (CLAUDE.md's Versioning section). Enforced by
// test/version-sync.test.ts and scripts/release-check.mts.
const glpVersion = "3.12.0"

// gatherSmallSections collects every bundle section that is small
// regardless of shot/image count: coffee_library, blocklist, ingest_shots,
// trash (via the lightweight TrashMap, not FindTrashed), maintenance,
// maintenance_log,
// orders, machines, machine_backups (the machine settings backups, #1878),
// kv (including their per-machine machine_backup_settings, #1878, and the
// per-profile target time windows, #1504), and —
// when a passphrase is supplied and there is
// something to protect — the encrypted secrets block. shots/annotations/
// images are added by writeBundleJSON. The returned map's values are
// marshalled straight into the bundle JSON, so this stays the single
// source of truth for those sections' shapes.
func (d Dependencies) gatherSmallSections(passphrase string, includeMqttLogin bool) (map[string]any, error) {
	lib, err := d.LibRepo.GetLibrary()
	if err != nil {
		return nil, err
	}
	blocklist, err := d.ShotsRepo.GetBlocklist()
	if err != nil {
		return nil, err
	}
	ingestIDs, err := d.ShotsRepo.IngestIDs()
	if err != nil {
		return nil, err
	}
	trashObj, err := d.ShotsRepo.TrashMap()
	if err != nil {
		return nil, err
	}

	safeMqtt, err := getMqttSettings(d.DB)
	if err != nil {
		return nil, err
	}
	delete(safeMqtt, "username")
	delete(safeMqtt, "password")

	maintRaw, err := d.MaintenanceRepo.GetAllMaintenanceRaw()
	if err != nil {
		return nil, err
	}
	maintLogRaw, err := d.MaintenanceRepo.GetAllMaintenanceLogRaw()
	if err != nil {
		return nil, err
	}
	allOrders, err := d.OrdersRepo.FindAll()
	if err != nil {
		return nil, err
	}
	allMachines, err := d.Registry.ListMachines()
	if err != nil {
		return nil, err
	}
	machineBackups, err := machinebackups.ExportBundle(d.DB)
	if err != nil {
		return nil, err
	}
	machineBackupSettings, err := machinebackups.ExportSettings(d.DB)
	if err != nil {
		return nil, err
	}
	menu, err := d.OrdersRepo.GetMenu()
	if err != nil {
		return nil, err
	}
	ordersSettings, err := d.OrdersRepo.GetSettings()
	if err != nil {
		return nil, err
	}
	notifyMapping, err := d.OrdersRepo.GetNotifyMapping()
	if err != nil {
		return nil, err
	}
	importSettings, err := getImportSettings(d.DB)
	if err != nil {
		return nil, err
	}
	shotDefaults, err := d.ShotsRepo.GetShotDefaults()
	if err != nil {
		return nil, err
	}
	profileTimeTargets, err := d.ShotsRepo.GetProfileTimeTargets()
	if err != nil {
		return nil, err
	}
	uiPrefs, err := uiprefs.NewRepository(d.DB).Get()
	if err != nil {
		return nil, err
	}
	allAchievements, err := d.AchievementsRepo.GetAll()
	if err != nil {
		return nil, err
	}

	out := map[string]any{
		"coffee_library":  lib,
		"blocklist":       blocklist,
		"ingest_shots":    ingestIDs,
		"trash":           trashObj,
		"maintenance":     maintRaw,
		"maintenance_log": maintLogRaw,
		"orders":          allOrders,
		"machines":        allMachines,
		"machine_backups": machineBackups,
		"achievements":    achievementsForBundle(allAchievements),
		"kv": map[string]any{
			"menu": menu, "orders_settings": ordersSettings, "notify_mapping": notifyMapping,
			"import_settings": importSettings, "mqtt_settings": safeMqtt,
			"shot_defaults": shotDefaults, "ui_prefs": uiPrefs,
			"machine_backup_settings": machineBackupSettings,
			"profile_time_targets":    profileTimeTargets,
		},
	}

	if passphrase != "" {
		rawMqtt, err := getMqttSettings(d.DB)
		if err != nil {
			return nil, err
		}
		secretPayload := map[string]any{}
		if d.Token != "" {
			secretPayload["apiToken"] = d.Token
		}
		username, _ := rawMqtt["username"].(string)
		password, _ := rawMqtt["password"].(string)
		if includeMqttLogin && (username != "" || password != "") {
			secretPayload["mqtt"] = map[string]any{"username": username, "password": password}
		}
		if len(secretPayload) > 0 {
			enc, err := EncryptSecrets(secretPayload, passphrase)
			if err != nil {
				return nil, err
			}
			out["secrets"] = enc
		}
	}

	return out, nil
}

// bundleCreatedNow is time.Now, overridable in tests.
var bundleCreatedNow = time.Now

func bundleCreated() string {
	return bundleCreatedNow().UTC().Format(time.RFC3339Nano)
}

// achievementsForBundle renders achievements.Repository.GetAll's map as the
// bundle's `achievements` array, sorted by id so the output is stable. A nil
// UnlockedAt/Progress stays JSON null rather than becoming 0.
func achievementsForBundle(rows map[string]achievements.Row) []map[string]any {
	ids := make([]string, 0, len(rows))
	for id := range rows {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		r := rows[id]
		entry := map[string]any{"id": r.ID, "unlockedAt": nil, "progress": nil}
		if r.UnlockedAt != nil {
			entry["unlockedAt"] = *r.UnlockedAt
		}
		if r.Progress != nil {
			entry["progress"] = *r.Progress
		}
		out = append(out, entry)
	}
	return out
}
