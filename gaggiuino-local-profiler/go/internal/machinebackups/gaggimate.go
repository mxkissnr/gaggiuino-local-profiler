package machinebackups

import (
	"encoding/json"
	"fmt"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
)

// This file holds what differs for a GaggiMate (#2600). GLP builds its backup
// document itself, so the shape is known and the download never holds a secret.

// formatColumn reads the document's format without loading the document.
const formatColumn = `CASE WHEN json_valid(data) THEN COALESCE(json_extract(data, '$.format'), '') ELSE '' END`

// Supported reports whether machines of this type have settings backups.
func Supported(machineType string) bool {
	return machineType == "gaggiuino" || machineType == "gaggimate"
}

// machineTypeOf names the machine type a document format belongs to.
func machineTypeOf(format any) string {
	if format == machines.GaggiMateBackupFormat {
		return "gaggimate"
	}
	return "gaggiuino"
}

// minFirmware names the oldest firmware with settings backups.
func minFirmware(machineType string) string {
	if machineType == "gaggimate" {
		return "GaggiMate v1.9.0 or later"
	}
	return "Gaggiuino main-8aaf6f0 or later"
}

func isGaggiMate(doc map[string]any) bool {
	return doc["format"] == machines.GaggiMateBackupFormat
}

// checkGaggiMate accepts exactly the shape GLP builds, so an uploaded file
// cannot carry anything else into the database.
func checkGaggiMate(doc map[string]any) error {
	if version, ok := doc["version"].(json.Number); !ok || version != "1" {
		return fmt.Errorf("%w: unknown version", ErrInvalidDocument)
	}
	for key, value := range doc {
		ok := true
		switch key {
		case "format", "version":
		case "firmware", "settings":
			_, ok = value.(map[string]any)
		case "profiles":
			_, ok = value.([]any)
		default:
			ok = false
		}
		if !ok {
			return fmt.Errorf("%w: unexpected structure", ErrInvalidDocument)
		}
	}
	if doc["settings"] == nil || doc["profiles"] == nil {
		return fmt.Errorf("%w: unexpected structure", ErrInvalidDocument)
	}
	return nil
}
