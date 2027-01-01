package system

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/machines"
	"github.com/mxkissnr/gaggiuino-local-profiler/go/internal/shots"
)

// TestLiveAccumAddPower (#2511): the rectangle-rule live-power integral.
func TestLiveAccumAddPower(t *testing.T) {
	a := &liveAccumState{}
	a.addPower(1000, ptrF64(1304))
	if math.Abs(a.powerWh-1304.0/3600) > 1e-6 {
		t.Fatalf("powerWh after first sample = %v, want ≈ %v", a.powerWh, 1304.0/3600)
	}
	a.addPower(4600, ptrF64(1000))
	if want := 1304.0/3600 + 1.0; math.Abs(a.powerWh-want) > 1e-6 {
		t.Fatalf("powerWh after second sample = %v, want ≈ %v", a.powerWh, want)
	}
	a.addPower(5000, nil)
	if !a.powerMissing {
		t.Fatalf("powerMissing = false, want true after a nil sample")
	}
	if a.powerAt != 5000 {
		t.Fatalf("powerAt = %d, want 5000", a.powerAt)
	}
}

// TestFinishBrewEnergy (#2511): a matching meter pair closes a window; a
// missing reading or a counter that went back yields none; a missing power
// sample leaves powerWh nil.
func TestFinishBrewEnergy(t *testing.T) {
	const startAt int64 = 1_797_000_000_000
	const now int64 = startAt + 30_000

	a := &liveAccumState{startTime: startAt, startWh: ptrF64(20461), powerAt: startAt}
	w, ok := finishBrewEnergy(a, now, ptrF64(20466.48), ptrF64(1304))
	if !ok {
		t.Fatalf("finishBrewEnergy = false, want a window")
	}
	if w.startWh != 20461 || w.endWh != 20466.48 || w.endAt != now {
		t.Fatalf("window = %+v, want startWh 20461 endWh 20466.48 endAt %d", w, now)
	}
	if w.powerWh == nil {
		t.Fatalf("powerWh = nil, want non-nil when all power samples are present")
	}

	if _, ok := finishBrewEnergy(&liveAccumState{startTime: startAt, startWh: ptrF64(20461), powerAt: startAt}, now, nil, ptrF64(1304)); ok {
		t.Fatalf("endWh nil: finishBrewEnergy = true, want false")
	}
	if _, ok := finishBrewEnergy(&liveAccumState{startTime: startAt, powerAt: startAt}, now, ptrF64(20466.48), ptrF64(1304)); ok {
		t.Fatalf("startWh nil: finishBrewEnergy = true, want false")
	}
	if _, ok := finishBrewEnergy(&liveAccumState{startTime: startAt, startWh: ptrF64(20461), powerAt: startAt}, now, ptrF64(20400), ptrF64(1304)); ok {
		t.Fatalf("endWh below startWh: finishBrewEnergy = true, want false")
	}

	missing := &liveAccumState{startTime: startAt, startWh: ptrF64(20461), powerAt: startAt, powerMissing: true}
	w, ok = finishBrewEnergy(missing, now, ptrF64(20466.48), ptrF64(1304))
	if !ok {
		t.Fatalf("powerMissing: finishBrewEnergy = false, want a window")
	}
	if w.powerWh != nil {
		t.Fatalf("powerMissing: powerWh = %v, want nil", *w.powerWh)
	}
}

// TestAppendBrewEnergyKeepsLastEight (#2511): the ring holds the last
// brewEnergyKeep windows, oldest first.
func TestAppendBrewEnergyKeepsLastEight(t *testing.T) {
	var ring []brewEnergyWindow
	for i := int64(1); i <= 9; i++ {
		ring = appendBrewEnergy(ring, brewEnergyWindow{startAt: i})
	}
	if len(ring) != 8 {
		t.Fatalf("len(ring) = %d, want 8", len(ring))
	}
	if ring[0].startAt != 2 || ring[7].startAt != 9 {
		t.Fatalf("ring first/last startAt = %d/%d, want 2/9", ring[0].startAt, ring[7].startAt)
	}
}

// TestMatchBrewEnergyPicksNearestStart (#2511): a timestamp in a window's span
// within the slack matches; the nearest start wins; outside the slack matches
// nothing.
func TestMatchBrewEnergyPicksNearestStart(t *testing.T) {
	const aStart int64 = 1_797_000_000_000
	ring := []brewEnergyWindow{
		{startAt: aStart, endAt: aStart + 30_000},
		{startAt: aStart + 40_000, endAt: aStart + 70_000},
	}
	cases := []struct {
		name  string
		tsMs  int64
		want  int64
		found bool
	}{
		{"B start", aStart + 40_000, aStart + 40_000, true},
		{"A start + 5s", aStart + 5_000, aStart, true},
		{"A start - 16s", aStart - 16_000, 0, false},
		{"B end + 15s", aStart + 70_000 + 15_000, aStart + 40_000, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, ok := matchBrewEnergy(ring, tc.tsMs)
			if ok != tc.found {
				t.Fatalf("matchBrewEnergy(%d) ok = %v, want %v", tc.tsMs, ok, tc.found)
			}
			if ok && w.startAt != tc.want {
				t.Fatalf("matchBrewEnergy(%d) startAt = %d, want %d", tc.tsMs, w.startAt, tc.want)
			}
		})
	}
	if _, ok := matchBrewEnergy(nil, aStart); ok {
		t.Fatalf("empty ring: matchBrewEnergy = true, want false")
	}
}

// TestPollRecordsBrewEnergyWindow (#2511): a brew on a machine that reports
// the meter leaves one window in that machine's ring.
func TestPollRecordsBrewEnergyWindow(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)

	ticks := []struct {
		raw     string
		brewing bool
	}{
		{`{"energyWattHours":20460.5,"livePowerWatts":4}`, false},
		{`{"energyWattHours":20461.0,"livePowerWatts":1304}`, true},
		{`{"energyWattHours":20463.2,"livePowerWatts":1304}`, true},
		{`{"energyWattHours":20466.48,"livePowerWatts":60}`, false},
	}
	for _, tick := range ticks {
		fake.setStatus(okStatus(t, tick.raw, 93, 94, 9, 5, tick.brewing, "Test Profile", 1), nil)
		p.pollViaGaggiuinoStatus(context.Background())
	}

	p.state.mu.Lock()
	ring := append([]brewEnergyWindow(nil), p.state.machine(1).brewEnergy...)
	p.state.mu.Unlock()
	if len(ring) != 1 {
		t.Fatalf("len(brewEnergy) = %d, want 1", len(ring))
	}
	w := ring[0]
	if w.startWh != 20461 || w.endWh != 20466.48 {
		t.Fatalf("window startWh/endWh = %v/%v, want 20461/20466.48", w.startWh, w.endWh)
	}
	if w.endAt < w.startAt {
		t.Fatalf("window endAt %d < startAt %d", w.endAt, w.startAt)
	}
	if w.powerWh == nil {
		t.Fatalf("window powerWh = nil, want a power integral")
	}
}

// TestPollWithoutMeterRecordsNoWindow (#2511): a machine that does not report
// the meter leaves the ring empty.
func TestPollWithoutMeterRecordsNoWindow(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)

	ticks := []struct {
		raw     string
		brewing bool
	}{
		{`{}`, false},
		{`{}`, true},
		{`{}`, true},
		{`{}`, false},
	}
	for _, tick := range ticks {
		fake.setStatus(okStatus(t, tick.raw, 93, 94, 9, 5, tick.brewing, "Test Profile", 1), nil)
		p.pollViaGaggiuinoStatus(context.Background())
	}

	p.state.mu.Lock()
	n := len(p.state.machine(1).brewEnergy)
	p.state.mu.Unlock()
	if n != 0 {
		t.Fatalf("len(brewEnergy) = %d, want 0", n)
	}
}

// TestStampShotEnergy (#2511): a shot matching the machine's window gets
// glpEnergy; another machine, an undated timestamp or a far timestamp gets none.
func TestStampShotEnergy(t *testing.T) {
	fake := &fakeAdapter{}
	p, _ := newTestPoller(t, fake)

	now := time.Now().UnixMilli()
	p.state.mu.Lock()
	p.state.machine(1).brewEnergy = []brewEnergyWindow{{
		startAt: now - 5_000,
		endAt:   now + 25_000,
		startWh: 20461,
		endWh:   20466.48,
		powerWh: ptrF64(12.5),
	}}
	p.state.mu.Unlock()

	shot := map[string]any{"timestamp": float64(now / 1000)}
	p.stampShotEnergy(1, shot)
	e, ok := shot["glpEnergy"].(map[string]any)
	if !ok {
		t.Fatalf("glpEnergy missing from %v", shot)
	}
	for _, key := range []string{"startWh", "endWh", "startAt", "endAt", "powerWh"} {
		if _, ok := e[key]; !ok {
			t.Fatalf("glpEnergy lacks %q: %v", key, e)
		}
	}
	if e["startWh"] != 20461.0 || e["endWh"] != 20466.48 {
		t.Fatalf("glpEnergy startWh/endWh = %v/%v, want 20461/20466.48", e["startWh"], e["endWh"])
	}

	otherMachine := map[string]any{"timestamp": float64(now / 1000)}
	p.stampShotEnergy(2, otherMachine)
	if _, ok := otherMachine["glpEnergy"]; ok {
		t.Fatalf("machine 2 shot got glpEnergy: %v", otherMachine)
	}

	undated := map[string]any{"timestamp": int64(120)}
	p.stampShotEnergy(1, undated)
	if _, ok := undated["glpEnergy"]; ok {
		t.Fatalf("undated shot got glpEnergy: %v", undated)
	}

	far := map[string]any{"timestamp": float64(now/1000 - 3600)}
	p.stampShotEnergy(1, far)
	if _, ok := far["glpEnergy"]; ok {
		t.Fatalf("far shot got glpEnergy: %v", far)
	}
}

// TestBackfillShotsStampsEnergy (#2511): the import stamps glpEnergy on a shot
// whose timestamp matches this machine's window, and leaves a shot an hour
// away unstamped.
func TestBackfillShotsStampsEnergy(t *testing.T) {
	p, sqlDB := newTestPoller(t, &fakeAdapter{})
	repo := shots.NewRepository(sqlDB)
	p.SetShotsRepo(repo)

	if err := repo.Upsert(shots.Shot{"id": int64(20_000_002), "timestamp": int64(2000), "datapoints": []any{}, "machineId": int64(2)}); err != nil {
		t.Fatalf("seeding machine-2 shot 2: %v", err)
	}

	const ts int64 = 1_797_000_000
	p.state.mu.Lock()
	p.state.machine(2).brewEnergy = []brewEnergyWindow{{
		startAt: ts * 1000,
		endAt:   ts*1000 + 30_000,
		startWh: 20461,
		endWh:   20466.48,
	}}
	p.state.mu.Unlock()

	_, err := p.backfillShots(context.Background(), 2, 4,
		func(_ context.Context, native int64) (map[string]any, int, error) {
			switch native {
			case 2:
				return map[string]any{"id": native, "timestamp": int64(2000), "datapoints": []any{}}, http.StatusOK, nil
			case 3:
				return map[string]any{"id": native, "timestamp": ts, "datapoints": []any{}}, http.StatusOK, nil
			case 4:
				return map[string]any{"id": native, "timestamp": ts + 3600, "datapoints": []any{}}, http.StatusOK, nil
			}
			t.Fatalf("unexpected native id %d", native)
			return nil, 0, nil
		},
		func(shot map[string]any, native int64) (bool, error) {
			shot["id"] = shots.ToGlobalShotID(2, native)
			shot["machineId"] = int64(2)
			return true, nil
		},
		backfillLogs{prefix: "system: sync", notFoundSuffix: " on machine", invalidReason: "has invalid data"})
	if err != nil {
		t.Fatalf("backfillShots: %v", err)
	}

	s, err := repo.FindByID(20_000_003)
	if err != nil || s == nil {
		t.Fatalf("FindByID(20000003) = %v, %v; want the imported shot", s, err)
	}
	e, ok := s["glpEnergy"].(map[string]any)
	if !ok {
		t.Fatalf("shot 20000003 glpEnergy missing: %v", s)
	}
	startWh, _ := e["startWh"].(float64)
	endWh, _ := e["endWh"].(float64)
	if startWh != 20461 || endWh != 20466.48 {
		t.Fatalf("shot 20000003 glpEnergy startWh/endWh = %v/%v, want 20461/20466.48", e["startWh"], e["endWh"])
	}

	s4, err := repo.FindByID(20_000_004)
	if err != nil || s4 == nil {
		t.Fatalf("FindByID(20000004) = %v, %v; want the imported shot", s4, err)
	}
	if _, ok := s4["glpEnergy"]; ok {
		t.Fatalf("shot 20000004 got glpEnergy: %v", s4)
	}
}

// TestStampShotEnergyMachinePrice (#2511): the machine's own electricity
// price, read with its warm-up setting, is stamped next to the energy; a
// missing or zero price stamps none.
func TestStampShotEnergyMachinePrice(t *testing.T) {
	for _, tc := range []struct {
		settings string
		want     any
	}{
		{`{"warmupMinutes":15,"energyCostPerKwh":0.29}`, 0.29},
		{`{"warmupMinutes":15,"energyCostPerKwh":0}`, nil},
		{`{"warmupMinutes":15}`, nil},
	} {
		fake := &fakeAdapter{getSettingsFn: func(context.Context, *machines.Machine, string) (json.RawMessage, error) {
			return json.RawMessage(tc.settings), nil
		}}
		p, _ := newTestPoller(t, fake)
		useTempPreheatStateFile(t)
		p.maybeFetchWarmupMinutes(context.Background(), &machines.Machine{ID: 1}, fake)
		now := time.Now().UnixMilli()
		p.state.mu.Lock()
		p.state.machine(1).brewEnergy = []brewEnergyWindow{{startAt: now, endAt: now + 30_000, startWh: 100, endWh: 107}}
		p.state.mu.Unlock()
		shot := map[string]any{"timestamp": float64(now / 1000)}
		p.stampShotEnergy(1, shot)
		e, ok := shot["glpEnergy"].(map[string]any)
		if !ok || e["pricePerKwh"] != tc.want {
			t.Errorf("%s: glpEnergy = %v, want pricePerKwh %v", tc.settings, shot["glpEnergy"], tc.want)
		}
	}
}
