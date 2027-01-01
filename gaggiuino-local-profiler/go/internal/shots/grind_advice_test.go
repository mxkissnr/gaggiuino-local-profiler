package shots

import (
	"math"
	"testing"
)

// adviceShot is a shot of duration tenths of a second with a flat extraction
// at the given pressures (bar, one sample per second); tag "" leaves the
// annotation without a taste tag.
func adviceShot(duration float64, tag string, pressures ...float64) Shot {
	if len(pressures) == 0 {
		pressures = []float64{9, 9, 9, 9, 9, 9}
	}
	times := make([]any, len(pressures))
	press := make([]any, len(pressures))
	for i, p := range pressures {
		times[i] = float64(i * 10)
		press[i] = p * 10
	}
	ann := map[string]any{}
	if tag != "" {
		ann["tasteTag"] = tag
	}
	return Shot{
		"id":         int64(1),
		"duration":   duration,
		"annotation": ann,
		"datapoints": map[string]any{"timeInShot": times, "pressure": press},
	}
}

func expectGrindAdvice(t *testing.T, label string, got *GrindAdvice, wantType, wantText string) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: advice = nil, want %s %q", label, wantType, wantText)
	}
	if got.Type != wantType || got.Text != wantText {
		t.Errorf("%s: advice = %s %q, want %s %q", label, got.Type, got.Text, wantType, wantText)
	}
}

const adviceOK30 = "Grind setting is good – 30 s, 9.0 bar\u00a0Ø"

func TestShotGrindAdvice_UntaggedBands(t *testing.T) {
	cases := []struct {
		duration       float64
		wantType, text string
	}{
		{150, "finer", "Shot too short (15 s) — grind finer"},
		{200, "finer", "Shot slightly short (20 s) — grind slightly finer"},
		{300, "ok", adviceOK30},
		{450, "coarser", "Shot slightly long (45 s) — grind slightly coarser"},
		{550, "coarser", "Shot too long (55 s) — grind coarser"},
	}
	for _, c := range cases {
		expectGrindAdvice(t, "untagged", ShotGrindAdvice(adviceShot(c.duration, ""), ScoreTargets{}, "en"), c.wantType, c.text)
		expectGrindAdvice(t, "unknown tag", ShotGrindAdvice(adviceShot(c.duration, "astringent"), ScoreTargets{}, "en"), c.wantType, c.text)
	}
}

func TestShotGrindAdvice_AbortedUnderEightSeconds(t *testing.T) {
	cases := []struct {
		label, tag, lang, wantText string
		duration                   float64
	}{
		{"untagged", "", "en", "Aborted after 7 s — not scored", 70},
		{"sour tag", tasteSour, "en", "Aborted after 7 s — not scored", 70},
		{"de", "", "de", "Nach 7 s abgebrochen – kein Score", 70},
	}
	for _, c := range cases {
		expectGrindAdvice(t, c.label, ShotGrindAdvice(adviceShot(c.duration, c.tag), ScoreTargets{}, c.lang), "none", c.wantText)
	}
	// 8 s is the first scored second: the aborted sentence stops there.
	expectGrindAdvice(t, "8 s", ShotGrindAdvice(adviceShot(80, ""), ScoreTargets{}, "en"), "finer", "Shot too short (8 s) — grind finer")
	if got := ShotGrindAdvice(adviceShot(0, ""), ScoreTargets{}, "en"); got != nil {
		t.Errorf("no duration: advice = %+v, want nil", got)
	}
}

// phaseTimeShot is adviceShot as a GaggiMate shot whose last phase ended on
// exit reason code exit (5 = phase time elapsed, PHASE_EXIT_REASON_TIME).
func phaseTimeShot(duration float64, tag string, exit int) Shot {
	shot := adviceShot(duration, tag)
	shot["datapoints"].(map[string]any)["finalExitReason"] = exit
	return shot
}

func TestShotGrindAdvice_PhaseTimeSkipsDuration(t *testing.T) {
	const phaseText = "Shot ended on phase time (65 s) — the time says nothing about the grind"
	cases := []struct {
		label, tag, lang, wantType, wantText string
		exit                                 int
		duration                             float64
	}{
		{"phase time", "", "en", "none", phaseText, 5, 650},
		{"phase time balanced", tasteBalanced, "en", "none", phaseText, 5, 650},
		{"phase time thin", tasteThin, "en", "none", phaseText, 5, 650},
		{"phase time sour", tasteSour, "en", "finer", "Tasted sour — grind slightly finer", 5, 650},
		{"phase time bitter", tasteBitter, "en", "coarser", "Tasted bitter — grind slightly coarser", 5, 650},
		{"phase time sour de", tasteSour, "de", "finer", "Der Shot schmeckte sauer – etwas feiner mahlen", 5, 650},
		{"weight stop", "", "en", "coarser", "Shot too long (65 s) — grind coarser", 1, 650},
		{"de", "", "de", "none", "Bezug endete nach Phasenzeit (65 s) – die Zeit sagt nichts über den Mahlgrad", 5, 650},
	}
	for _, c := range cases {
		shot := phaseTimeShot(c.duration, c.tag, c.exit)
		expectGrindAdvice(t, c.label, ShotGrindAdvice(shot, ScoreTargets{}, c.lang), c.wantType, c.wantText)
	}
}

func TestShotGrindAdvice_TasteTable(t *testing.T) {
	type want struct{ typ, text string }
	table := []struct {
		duration                     float64
		sour, bitter, balanced, thin want
	}{
		{150, // finer, far off: a needed grind change wins over a disagreeing taste
			want{"finer", "Shot too short (15 s) — grind finer"},
			want{"finer", "Shot too short (15 s) — grind finer"},
			want{"ok", "Tasted balanced at 15 s — keep this grind"},
			want{"finer", "Shot too short (15 s) — grind finer"}},
		{200, // finer, slightly off: bitter contradicts it, balanced holds
			want{"finer", "Shot slightly short (20 s) — grind slightly finer"},
			want{"warning", "20 s and the taste point in opposite directions — keep the grind and check your puck prep"},
			want{"ok", "Tasted balanced at 20 s — keep this grind"},
			want{"finer", "Shot slightly short (20 s) — grind slightly finer"}},
		{300, // ok: the taste alone picks the direction
			want{"finer", "Time is fine, but it tasted sour — grind slightly finer"},
			want{"coarser", "Time is fine, but it tasted bitter — grind slightly coarser"},
			want{"ok", adviceOK30},
			want{"ok", "Time is fine, but it tasted thin — try a lower ratio or more dose before changing the grind"}},
		{450, // coarser, slightly off: sour contradicts it, balanced holds
			want{"warning", "45 s and the taste point in opposite directions — keep the grind and check your puck prep"},
			want{"coarser", "Shot slightly long (45 s) — grind slightly coarser"},
			want{"ok", "Tasted balanced at 45 s — keep this grind"},
			want{"coarser", "Shot slightly long (45 s) — grind slightly coarser"}},
		{550, // coarser, far off: the needed grind change wins again
			want{"coarser", "Shot too long (55 s) — grind coarser"},
			want{"coarser", "Shot too long (55 s) — grind coarser"},
			want{"ok", "Tasted balanced at 55 s — keep this grind"},
			want{"coarser", "Shot too long (55 s) — grind coarser"}},
	}
	for _, row := range table {
		for tag, w := range map[string]want{tasteSour: row.sour, tasteBitter: row.bitter, tasteBalanced: row.balanced, tasteThin: row.thin} {
			expectGrindAdvice(t, tag, ShotGrindAdvice(adviceShot(row.duration, tag), ScoreTargets{}, "en"), w.typ, w.text)
		}
	}
}

func TestShotGrindAdvice_TasteNeverOverridesChanneling(t *testing.T) {
	// 9 -> 6 bar within one second is channeling.
	for _, tag := range tasteTags {
		got := ShotGrindAdvice(adviceShot(300, tag, 9, 9, 9, 9, 9, 6), ScoreTargets{}, "en")
		expectGrindAdvice(t, tag, got, "warning", "Channeling detected — check puck prep (distribution & tamping)")
		if got.Icon != "channeling" {
			t.Errorf("%s: icon = %q, want channeling", tag, got.Icon)
		}
	}
}

func TestShotGrindAdvice_TasteNeverOverridesRatio(t *testing.T) {
	// 60 g out of 18 g in is 1:3.3, well above the window.
	for _, tag := range tasteTags {
		shot := adviceShot(300, tag)
		shot["annotation"].(map[string]any)["dose"] = 18.0
		shot["datapoints"].(map[string]any)["shotWeight"] = []any{0.0, 300.0, 600.0}
		got := ShotGrindAdvice(shot, ScoreTargets{}, "en")
		expectGrindAdvice(t, tag, got, "warning", "Ratio 1:3.3 — above the classic espresso window (1:1.8–2.2)")
		if got.Icon != "ratio" {
			t.Errorf("%s: icon = %q, want ratio", tag, got.Icon)
		}
	}
}

func TestShotGrindAdvice_ProfileWindowMovesEdges(t *testing.T) {
	// A 40-50 s window: edges 33 / 38 / 57 / 65 s.
	win := &TimeTarget{MinS: 40, MaxS: 50}
	expectGrindAdvice(t, "45 s", ShotGrindAdvice(adviceShot(450, ""), ScoreTargets{Time: win}, "en"), "ok", "Grind setting is good – 45 s, 9.0 bar\u00a0Ø")
	expectGrindAdvice(t, "29 s", ShotGrindAdvice(adviceShot(290, ""), ScoreTargets{Time: win}, "en"), "finer", "Shot too short (29 s) — grind finer")
	expectGrindAdvice(t, "58 s", ShotGrindAdvice(adviceShot(580, ""), ScoreTargets{Time: win}, "en"), "coarser", "Shot slightly long (58 s) — grind slightly coarser")
	expectGrindAdvice(t, "64 s", ShotGrindAdvice(adviceShot(640, ""), ScoreTargets{Time: win}, "en"), "coarser", "Shot slightly long (64 s) — grind slightly coarser")
	// An inverted window counts as none.
	expectGrindAdvice(t, "inverted", ShotGrindAdvice(adviceShot(450, ""), ScoreTargets{Time: &TimeTarget{MinS: 50, MaxS: 40}}, "en"), "coarser", "Shot slightly long (45 s) — grind slightly coarser")
}

func TestShotGrindAdvice_NoExtraction(t *testing.T) {
	for _, tag := range append([]string{""}, tasteTags...) {
		got := ShotGrindAdvice(adviceShot(300, tag, 0, 0, 0, 0, 0, 0), ScoreTargets{}, "en")
		expectGrindAdvice(t, "zeros "+tag, got, "none", "No extraction recorded.")
	}
	// A pump that never ran (#2242): pressure but no flow, water or weight.
	shot := adviceShot(300, "")
	shot["datapoints"].(map[string]any)["pumpFlow"] = []any{0.0, 0.0, 0.0}
	expectGrindAdvice(t, "pump never ran", ShotGrindAdvice(shot, ScoreTargets{}, "en"), "none", "No extraction recorded.")
}

// TestShotPressure_OneWindowForVerdictAndProcess is #2413: the verdict and
// the Process row read the same average. A shot with a 2-3 bar pre-infusion
// averages its samples from 5 bar (8.8 bar), not the whole active curve
// (6.0 bar); a shot that never reaches 5 bar averages its samples above
// 1.5 bar in both places.
func TestShotPressure_OneWindowForVerdictAndProcess(t *testing.T) {
	shot := adviceShot(300, "", 2, 2, 3, 3, 9, 9, 9, 9, 8)
	m := ComputeShotMetrics(shot)
	if !m.HasAvgPressure || math.Abs(m.AvgPressureBar-8.8) > 1e-9 {
		t.Fatalf("AvgPressureBar = %v (has %v), want 8.8 (samples from 5 bar)", m.AvgPressureBar, m.HasAvgPressure)
	}
	expectGrindAdvice(t, "pre-infusion", ShotGrindAdvice(shot, ScoreTargets{}, "en"), "ok", "Grind setting is good – 30 s, 8.8 bar\u00a0Ø")

	low := adviceShot(300, "", 1, 3, 3, 3, 3)
	lm := ComputeShotMetrics(low)
	if !lm.HasAvgPressure || math.Abs(lm.AvgPressureBar-3) > 1e-9 {
		t.Fatalf("low AvgPressureBar = %v (has %v), want 3 (samples above 1.5 bar)", lm.AvgPressureBar, lm.HasAvgPressure)
	}
	expectGrindAdvice(t, "below 5 bar", ShotGrindAdvice(low, ScoreTargets{}, "en"), "ok", "Grind setting is good – 30 s, 3.0 bar\u00a0Ø")
}

func TestShotGrindAdvice_Languages(t *testing.T) {
	expectGrindAdvice(t, "de", ShotGrindAdvice(adviceShot(150, ""), ScoreTargets{}, "de"), "finer", "Bezug zu kurz (15 s) – feiner mahlen")
	expectGrindAdvice(t, "de ok", ShotGrindAdvice(adviceShot(300, ""), ScoreTargets{}, "de-DE"), "ok", "Mahlgrad passt – 30 s, 9,0 bar\u00a0Ø")
	expectGrindAdvice(t, "fr", ShotGrindAdvice(adviceShot(550, ""), ScoreTargets{}, "fr"), "coarser", "Shot trop long (55 s) — moudre plus grossier")
	expectGrindAdvice(t, "nl", ShotGrindAdvice(adviceShot(200, ""), ScoreTargets{}, "nl"), "finer", "Shot iets te kort (20 s) — iets fijner malen")
	expectGrindAdvice(t, "pt-BR", ShotGrindAdvice(adviceShot(550, ""), ScoreTargets{}, "pt-BR"), "coarser", "Shot longo demais (55 s) — moa mais grosso")
	expectGrindAdvice(t, "unknown", ShotGrindAdvice(adviceShot(150, ""), ScoreTargets{}, "xx"), "finer", "Shot too short (15 s) — grind finer")
}

// TestShotGrindAdvice_TranslatesEveryLanguage pins that es, fr, it, nl and pt
// carry their own slight-band, ratio and taste texts instead of falling back
// to English.
func TestShotGrindAdvice_TranslatesEveryLanguage(t *testing.T) {
	expectGrindAdvice(t, "es slight", ShotGrindAdvice(adviceShot(200, ""), ScoreTargets{}, "es"), "finer", "Shot ligeramente corto (20 s) — moler ligeramente más fino")
	expectGrindAdvice(t, "fr slight", ShotGrindAdvice(adviceShot(450, ""), ScoreTargets{}, "fr"), "coarser", "Shot légèrement long (45 s) — moudre légèrement plus grossier")
	expectGrindAdvice(t, "it taste", ShotGrindAdvice(adviceShot(300, tasteSour), ScoreTargets{}, "it"), "finer", "Tempo giusto, ma sapeva di acido – macinare leggermente più fine")
	expectGrindAdvice(t, "nl taste", ShotGrindAdvice(adviceShot(300, tasteBitter), ScoreTargets{}, "nl"), "coarser", "Tijd is goed, maar smaakte bitter — iets grover malen")
	expectGrindAdvice(t, "pt taste", ShotGrindAdvice(adviceShot(300, tasteBitter), ScoreTargets{}, "pt"), "coarser", "O tempo está bom, mas ficou amargo — moa um pouco mais grosso")
	expectGrindAdvice(t, "pt slight", ShotGrindAdvice(adviceShot(200, ""), ScoreTargets{}, "pt"), "finer", "Shot um pouco curto (20 s) — moa um pouco mais fino")
	for lang, want := range map[string]string{
		"es": "Ratio 1:3,3 — por encima de la ventana clásica de espresso (1:1,8–2,2)",
		"fr": "Ratio 1:3,3 — au-dessus de la fenêtre espresso classique (1:1,8–2,2)",
		"it": "Ratio 1:3,3 — sopra la finestra classica dell'espresso (1:1,8–2,2)",
		"nl": "Ratio 1:3,3 — boven het klassieke espressovenster (1:1,8–2,2)",
		"pt": "Proporção 1:3,3 — acima da janela clássica do espresso (1:1,8–2,2)",
	} {
		shot := adviceShot(300, "")
		shot["annotation"].(map[string]any)["dose"] = 18.0
		shot["datapoints"].(map[string]any)["shotWeight"] = []any{0.0, 300.0, 600.0}
		expectGrindAdvice(t, lang+" ratio", ShotGrindAdvice(shot, ScoreTargets{}, lang), "warning", want)
	}
}

func TestShotGrindAdvice_RoundsHalvesUp(t *testing.T) {
	// 22.5 s prints as 23 s, like the page's toFixed(0) did.
	expectGrindAdvice(t, "22.5 s", ShotGrindAdvice(adviceShot(225, ""), ScoreTargets{}, "en"), "finer", "Shot slightly short (23 s) — grind slightly finer")
}

// TestShotGrindAdvice_RatioAgainstBeanTarget: a bean with its own brew ratio is
// judged against that ratio, not the classic window.
func TestShotGrindAdvice_RatioAgainstBeanTarget(t *testing.T) {
	shot := adviceShot(300, "")
	shot["annotation"].(map[string]any)["dose"] = 18.0
	shot["datapoints"].(map[string]any)["shotWeight"] = []any{0.0, 300.0, 504.0} // 1:2.8
	for _, c := range []struct{ ratio, typ, text string }{
		{"1:2.8", "ok", "Grind setting is good – 30 s, 9.0 bar\u00a0Ø"},
		{"1:3.5", "warning", "Ratio 1:2.8 — below this bean's target (1:3.5)"},
		{"1:2", "warning", "Ratio 1:2.8 — above this bean's target (1:2.0)"},
		{"", "warning", "Ratio 1:2.8 — above the classic espresso window (1:1.8–2.2)"},
	} {
		expectGrindAdvice(t, "target "+c.ratio, ShotGrindAdvice(shot, ScoreTargets{Bean: &Bean{BrewRatio: c.ratio}}, "en"), c.typ, c.text)
	}
}
