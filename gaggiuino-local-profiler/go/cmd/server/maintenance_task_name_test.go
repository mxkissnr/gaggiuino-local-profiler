package main

import (
	"testing"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/maintenance"
)

func TestMaintenanceTaskName(t *testing.T) {
	for _, c := range []struct {
		lang string
		task maintenance.DueTask
		want string
	}{
		{"de", maintenance.DueTask{Key: "descaling", MachineName: "Classic"}, "Entkalken (Classic)"},
		{"en", maintenance.DueTask{Key: "waterfilter"}, "Water Filter"},
		{"de", maintenance.DueTask{Key: "grinder_7", GrinderName: "Niche"}, "Mühle Niche"},
		{"en", maintenance.DueTask{Key: "custom_clean", Label: "Clean tray"}, "Clean tray"},
		{"en", maintenance.DueTask{Key: "custom_clean"}, "custom_clean"},
	} {
		if got := maintenanceTaskName(c.lang, c.task); got != c.want {
			t.Errorf("%s %s = %q; want %q", c.lang, c.task.Key, got, c.want)
		}
	}
	for _, key := range maintenance.StaticTaskKeys() {
		if got := maintenanceTaskName("en", maintenance.DueTask{Key: key}); got == key {
			t.Errorf("task %s has no notification text", key)
		}
	}
}
