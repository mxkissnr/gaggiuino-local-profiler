package machinebackups

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
)

// mateDoc is the document as the adapter builds it, credentials included.
func mateDoc(steam, shots string) string {
	return `{"format":"gaggimate-settings","version":1,"firmware":{"display":"v1.9.0","controller":"v1.9.0"},` +
		`"settings":{"targetSteamTemp":` + steam + `,"shotsSinceBackflush":` + shots + `,"homekit":false,` +
		`"wifiSsid":"SECRET-ssid","wifiPassword":"SECRET-wifi","apPassword":"SECRET-ap","haUser":"SECRET-user","haPassword":"SECRET-ha",` +
		`"homeAssistant":true,"haIP":"SECRET-broker","haPort":1883,"haTopic":"SECRET-topic","smartGrindIp":"SECRET-plug"},` +
		`"profiles":[{"id":"a1","label":"Lever","type":"pro","temperature":93,"favorite":true,"phases":[{"name":"Brew","phase":"brew","valve":1,"duration":28,"pump":100}]}]}`
}

// fakeMate is a GaggiMate client: it knows itself whether it is busy.
type fakeMate struct {
	*fakeRestorer
	reason  string
	busy    bool
	busyErr error
}

func (f *fakeMate) RestoreBusy(context.Context, *machines.Machine) (string, bool, error) {
	return f.reason, f.busy, f.busyErr
}

func TestGaggiMate_BackupLifecycleWithoutSecrets(t *testing.T) {
	e, h := newHandlerEnv(t, gaggimateMachine(1))
	e.clients[1] = &fakeClient{docs: []string{mateDoc("145", "3")}}

	rec := do(h, http.MethodPost, "/api/machine/backups", `{"machineId":1}`, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("back up now: %d %s", rec.Code, rec.Body)
	}
	created := decodeEntry(t, rec.Body.Bytes())
	if created.MachineType != "gaggimate" || created.FirmwareCore != "v1.9.0" || created.ProfileCount != 1 {
		t.Errorf("entry = %+v", created)
	}
	list := do(h, http.MethodGet, "/api/machine/backups?machineId=1", "", "")
	if entries := decodeEntries(t, list.Body.Bytes()); len(entries) != 1 || entries[0] != created {
		t.Errorf("list = %+v, want the created entry", entries)
	}

	calls := e.clients[1].backupCalls
	file := download(h, created.ID)
	if file.Code != http.StatusOK || file.Header().Get(secretsHeader) != secretsNever || e.clients[1].backupCalls != calls {
		t.Errorf("download: %d, %s %q, machine asked %d times", file.Code, secretsHeader, file.Header().Get(secretsHeader), e.clients[1].backupCalls-calls)
	}
	if cd := file.Header().Get("Content-Disposition"); !strings.Contains(cd, `"gaggimate-backup-m1-`) {
		t.Errorf("Content-Disposition = %q", cd)
	}

	up := do(h, http.MethodPost, "/api/machine/backups/upload", `{"machineId":1,"document":`+mateDoc("150", "9")+`}`, "")
	if up.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", up.Code, up.Body)
	}
	for label, b := range map[string][]byte{"create": rec.Body.Bytes(), "download": file.Body.Bytes(), "log": e.logs.Bytes()} {
		if strings.Contains(string(b), "SECRET-") {
			t.Errorf("%s holds a secret: %s", label, b)
		}
	}
	for _, row := range e.rows() {
		if strings.Contains(row.data, "SECRET-") || !strings.Contains(row.data, "shotsSinceBackflush") {
			t.Errorf("stored document = %s", row.data)
		}
	}
	assertDBFilesHaveNoSecret(t, e)
}

func TestGaggiMate_UnknownCredentialStopsTheBackup(t *testing.T) {
	e, h := newHandlerEnv(t, gaggimateMachine(1))
	e.clients[1] = &fakeClient{docs: []string{strings.Replace(mateDoc("145", "3"), `"homekit":false`, `"cloudToken":"SECRET-new"`, 1)}}
	rec := do(h, http.MethodPost, "/api/machine/backups", `{"machineId":1}`, "")
	if rec.Code != http.StatusBadGateway || errorCode(t, rec.Body.Bytes()) != codeInvalidBackup || len(e.rows()) != 0 {
		t.Errorf("got %d %s with %d rows, want 502 invalid_backup and none", rec.Code, rec.Body, len(e.rows()))
	}
	if logs := e.logs.String(); strings.Contains(logs, "SECRET-") || !strings.Contains(logs, "cloudToken") {
		t.Errorf("log = %q, want the field's name without its value", logs)
	}
}

func TestGaggiMate_ScheduledBackupIgnoresTheShotCounters(t *testing.T) {
	e := newTestEnv(t, gaggimateMachine(1))
	e.clients[1] = &fakeClient{docs: []string{mateDoc("145", "3"), mateDoc("145", "7"), mateDoc("150", "7")}}
	for day, want := range []int{1, 1, 2} {
		e.tick()
		if got := len(e.rows()); got != want {
			t.Fatalf("day %d: %d backups, want %d", day+1, got, want)
		}
		e.advance(24 * time.Hour)
	}
}

func TestGaggiMate_PreUpdateBackup(t *testing.T) {
	e := newTestEnv(t, gaggimateMachine(1))
	e.clients[1] = &fakeClient{docs: []string{mateDoc("145", "3")}}
	m := gaggimateMachine(1)
	if err := preUpdateFor(e).Backup(context.Background(), &m, false); err != nil {
		t.Fatal(err)
	}
	if rows := e.rows(); len(rows) != 1 || rows[0].kind != KindPreUpdate {
		t.Errorf("rows = %+v, want one pre_update backup", rows)
	}
}

func TestGaggiMate_FileOfTheOtherTypeIsRefused(t *testing.T) {
	e, h := newHandlerEnv(t, gaggiuinoMachine(1), gaggimateMachine(2))
	for _, body := range []string{
		`{"machineId":1,"document":` + mateDoc("145", "3") + `}`,
		`{"machineId":2,"document":` + fixtureDoc + `}`,
		`{"machineId":2,"document":` + strings.Replace(mateDoc("145", "3"), `"version":1`, `"version":1,"extra":"x"`, 1) + `}`,
	} {
		rec := do(h, http.MethodPost, "/api/machine/backups/upload", body, "")
		if rec.Code != http.StatusBadRequest || errorCode(t, rec.Body.Bytes()) != codeInvalidBackup {
			t.Errorf("got %d %s, want 400 invalid_backup", rec.Code, rec.Body)
		}
	}
	if len(e.rows()) != 0 {
		t.Error("a refused file was stored")
	}
}

func TestGaggiMate_Restore(t *testing.T) {
	setup := func(t *testing.T) (*restoreEnv, *fakeMate, int64) {
		re := newRestoreEnv(t, gaggimateMachine(1), gaggiuinoMachine(2))
		re.control = true
		mate := &fakeMate{fakeRestorer: idleRestorer(mateDoc("120", "5"))}
		re.clients[1], re.clients[2] = mate, idleRestorer(fixtureDoc)
		p, err := prepare([]byte(mateDoc("145", "3")))
		if err != nil {
			t.Fatal(err)
		}
		entry, err := re.repo.insert(1, KindManual, "", p, re.clock)
		if err != nil {
			t.Fatal(err)
		}
		return re, mate, entry.ID
	}
	refused := func(t *testing.T, re *restoreEnv, mate *fakeMate, id, target int64, status int, code, reason string) {
		t.Helper()
		rec := re.post(id, target, "")
		gotCode, gotReason, _ := restoreError(t, rec.Body.Bytes())
		if rec.Code != status || gotCode != code || gotReason != reason {
			t.Errorf("got %d %s, want %d %s %q", rec.Code, rec.Body, status, code, reason)
		}
		if len(mate.posted) != 0 || len(re.rows()) != 1 {
			t.Errorf("a refused restore sent %d documents and left %d backups", len(mate.posted), len(re.rows()))
		}
	}

	t.Run("stores the current state, then writes the backup", func(t *testing.T) {
		re, mate, id := setup(t)
		if rec := re.post(id, 1, ""); rec.Code != http.StatusOK {
			t.Fatalf("restore: %d %s", rec.Code, rec.Body)
		}
		rows := re.rows()
		if len(rows) != 2 || !strings.Contains(rows[1].data, `"targetSteamTemp":120`) || strings.Contains(rows[1].data, "SECRET-") {
			t.Errorf("rows = %+v, want the state before the restore", rows)
		}
		var posted struct{ Settings map[string]any }
		if len(mate.posted) != 1 || json.Unmarshal(mate.posted[0], &posted) != nil || posted.Settings["targetSteamTemp"] != 145.0 {
			t.Fatalf("posted = %s", mate.posted)
		}
		if strings.Contains(string(mate.posted[0]), "SECRET-") {
			t.Error("the restore carries credentials")
		}
	})
	t.Run("busy", func(t *testing.T) {
		re, mate, id := setup(t)
		mate.busy, mate.reason = true, reasonBrew
		refused(t, re, mate, id, 1, http.StatusConflict, codeMachineBusy, reasonBrew)
		mate.reason = ""
		refused(t, re, mate, id, 1, http.StatusConflict, codeMachineBusy, "")
	})
	t.Run("unreadable state", func(t *testing.T) {
		re, mate, id := setup(t)
		mate.busyErr = errTestOffline
		refused(t, re, mate, id, 1, http.StatusBadGateway, codeMachineUnreachable, "")
	})
	t.Run("machine control off", func(t *testing.T) {
		re, mate, id := setup(t)
		re.control = false
		refused(t, re, mate, id, 1, http.StatusForbidden, codeControlDisabled, "")
	})
	t.Run("never onto the other machine type", func(t *testing.T) {
		re, mate, id := setup(t)
		if _, err := re.db.Exec(`UPDATE machine_backups SET machine_id = 77 WHERE id = ?`, id); err != nil {
			t.Fatal(err)
		}
		refused(t, re, mate, id, 2, http.StatusConflict, codeInvalidBackup, "")
		if posted := re.clients[2].(*fakeRestorer).posted; len(posted) != 0 {
			t.Error("the Gaggiuino got a GaggiMate backup")
		}
	})
	t.Run("incomplete", func(t *testing.T) {
		re, mate, id := setup(t)
		mate.restoreErr = machines.ErrRestoreIncomplete
		rec := re.post(id, 1, "")
		if code, _, _ := restoreError(t, rec.Body.Bytes()); rec.Code != http.StatusBadGateway || code != codeRestoreIncomplete {
			t.Errorf("got %d %s", rec.Code, rec.Body)
		}
	})
}
