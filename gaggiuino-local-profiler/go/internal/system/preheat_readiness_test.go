package system

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"
)

// readinessRow is one sample of the recorded machine (#2513).
type readinessRow struct {
	upTime, state, elapsed, remaining int
	temp, target                      float64
}

// readReadinessRecording reads testdata/coldstart-12fe499.csv; the file's
// header comment says how it was recorded and thinned.
func readReadinessRecording(t *testing.T) []readinessRow {
	t.Helper()
	f, err := os.Open("testdata/coldstart-12fe499.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comment = '#'
	records, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	num := func(s string) float64 {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	var rows []readinessRow
	for _, rec := range records[1:] {
		rows = append(rows, readinessRow{
			upTime: int(num(rec[0])), state: int(num(rec[1])), elapsed: int(num(rec[2])), remaining: int(num(rec[3])),
			temp: num(rec[4]), target: num(rec[5]),
		})
	}
	return rows
}

// pollReadinessRow runs one live poll that answers with the recorded sample.
func pollReadinessRow(t *testing.T, p *Poller, fake *fakeAdapter, row readinessRow) {
	t.Helper()
	raw := fmt.Sprintf(`[{"upTime":"%d","readinessState":%d,"warmupElapsedSeconds":%d,"warmupRemainingSeconds":%d}]`,
		row.upTime, row.state, row.elapsed, row.remaining)
	fake.setStatus(okStatus(t, raw, row.temp, row.target, 0, 0, false, "Espresso", 1), nil)
	p.pollViaGaggiuinoStatus(context.Background())
}

// TestReadinessRecording_DisplayedStates (#2513) replays the recording through
// the live poll and lists what the Live tab shows, one entry per change. The
// single samples of 0 in the recording add no entry.
func TestReadinessRecording_DisplayedStates(t *testing.T) {
	fake := &fakeAdapter{}
	p := newPreheatHistoryPoller(t, fake)

	var got []string
	for _, row := range readReadinessRecording(t) {
		pollReadinessRow(t, p, fake, row)
		shown := p.LiveData().MachineSystemState
		if shown == "" {
			shown = "warming up"
			if p.PreheatStatus().Ready {
				shown = "ready"
			}
		}
		if len(got) == 0 || got[len(got)-1] != shown {
			got = append(got, shown)
		}
	}

	want := []string{
		"ready",
		"reheating", "ready", "reheating", "ready", // the machine reheats in two steps after the flush
		"cooling",             // state 3 with the boiler at 152 °C after steaming
		"warming up", "ready", // the cold start, ready when the countdown reads 0
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("displayed states = %q\nwant %q", got, want)
	}
}

// TestReadinessRecording_ReheatIsNoWarmUp (#2513): the recorded flush and
// steam phases change nothing but the displayed state. The preheat status
// stays ready, the push goes out once, and the preheat run and the ready-by
// plan stay as they were.
func TestReadinessRecording_ReheatIsNoWarmUp(t *testing.T) {
	fake := &fakeAdapter{}
	p := newPreheatHistoryPoller(t, fake)
	useTempPreheatStateFile(t)
	pushes := 0
	p.SetPreheatReadyNotifier(func(context.Context) bool { pushes++; return true })
	t.Cleanup(func() { p.SetPreheatReadyNotifier(nil) })
	onAt := time.Now().UnixMilli() - 60*60_000
	p.runtime.SetMachineOn(true)
	p.runtime.SetSwitchOnAt(&onAt)
	p.openPreheatRun(1, onAt)
	target := time.Now().UnixMilli() + 60*60_000
	p.SetReadyByTarget(p.defaultTarget(), &target)
	planned := *p.PreheatStatus().PlannedSwitchOnAt

	var readyAt int64
	reheats := 0
	for i, row := range readReadinessRecording(t) {
		if row.remaining > 0 {
			break // the cold start of the next day
		}
		pollReadinessRow(t, p, fake, row)
		p.maybePreheatReadyNotify(context.Background())
		if p.LiveData().MachineSystemState != "" {
			reheats++
		}

		st := p.PreheatStatus()
		if !st.Ready || st.Remaining != 0 || st.Pct != 1 {
			t.Fatalf("sample %d (state %d): ready %v, remaining %d, pct %v; want true, 0, 1", i, row.state, st.Ready, st.Remaining, st.Pct)
		}
		if st.PlannedSwitchOnAt == nil || *st.PlannedSwitchOnAt != planned {
			t.Fatalf("sample %d: PlannedSwitchOnAt = %v, want %d", i, st.PlannedSwitchOnAt, planned)
		}
		runs := p.PreheatHistory()
		if len(runs) != 1 || runs[0].SwitchOnAt != onAt || runs[0].SwitchOffAt != nil || runs[0].MachineReadyAt == nil {
			t.Fatalf("sample %d: preheat history = %+v, want the one open run", i, runs)
		}
		if i == 0 {
			readyAt = *runs[0].MachineReadyAt
		} else if *runs[0].MachineReadyAt != readyAt {
			t.Fatalf("sample %d: MachineReadyAt moved from %d to %d", i, readyAt, *runs[0].MachineReadyAt)
		}
	}
	if pushes != 1 {
		t.Fatalf("ready pushes = %d, want 1", pushes)
	}
	if reheats != 3 {
		t.Fatalf("samples shown as reheating or cooling = %d, want 3", reheats)
	}
}

// TestWarmSystemState (#2513) covers the cases the recording does not hold,
// with synthetic samples.
func TestWarmSystemState(t *testing.T) {
	sample := func(state, remaining int, temp float64) *MachineStatus {
		return &MachineStatus{ReadinessState: &state, WarmupRemainingSeconds: &remaining, Temperature: temp, TargetTemperature: 93}
	}
	reheating := sample(2, 0, 88)
	reheating.SystemState = "reheating"
	noCountdown := sample(2, 0, 88)
	noCountdown.WarmupRemainingSeconds = nil
	noTarget := sample(3, 0, 152)
	noTarget.TargetTemperature = 0
	zero := sample(0, 0, 89)
	zero.SystemState = "reheating"

	cases := []struct {
		name     string
		ms, prev *MachineStatus
		want     string
	}{
		{"reheating", sample(2, 0, 88), nil, "reheating"},
		{"0 while reheating", sample(0, 0, 89), reheating, "reheating"},
		{"0 twice while reheating", sample(0, 0, 90), zero, "reheating"},
		{"0 while ready", sample(0, 0, 93), sample(3, 0, 93), ""},
		{"0 right after steaming", sample(0, 0, 158), sample(5, 0, 158), "cooling"},
		{"0 after a flush", sample(0, 0, 95), sample(6, 0, 93), ""},
		{"0 on the first poll", sample(0, 0, 93), nil, ""},
		{"0 after another power-on", sample(0, 898, 88), reheating, ""},
		{"2 during the warm-up", sample(2, 300, 88), nil, ""},
		{"normal overshoot", sample(3, 0, 103), nil, ""},
		{"far above target", sample(3, 0, 103.1), nil, "cooling"},
		{"no target", noTarget, nil, ""},
		{"unknown value", sample(4, 0, 152), reheating, ""},
		{"steaming", sample(5, 0, 152), nil, ""},
		{"flushing", sample(6, 0, 93), nil, ""},
		{"no countdown reported", noCountdown, nil, ""},
		{"older firmware or GaggiMate", &MachineStatus{Temperature: 152, TargetTemperature: 93}, reheating, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := warmSystemState(tc.ms, tc.prev); got != tc.want {
				t.Fatalf("warmSystemState() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestPollViaGaggiuinoStatus_KeepsGaggiMateSystemState (#2513): a GaggiMate
// status, which has no readinessState, keeps its own system state.
func TestPollViaGaggiuinoStatus_KeepsGaggiMateSystemState(t *testing.T) {
	fake := &fakeAdapter{}
	p := newPreheatHistoryPoller(t, fake)
	fake.setStatus(okStatus(t, `{"m":1,"sys":{"s":"waiting","c":0}}`, 152, 93, 0, 0, false, "Espresso", 1), nil)
	p.pollViaGaggiuinoStatus(context.Background())
	if got := p.LiveData().MachineSystemState; got != "waiting" {
		t.Fatalf("MachineSystemState = %q, want waiting", got)
	}
}
