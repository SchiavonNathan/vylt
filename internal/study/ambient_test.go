package study

import (
	"math"
	"sync/atomic"
	"testing"
)

func TestNormalizeAmbientMode(t *testing.T) {
	cases := map[string]string{
		"":         AmbientOff,
		"off":      AmbientOff,
		"OFF":      AmbientOff,
		"unknown":  AmbientOff,
		"brown":    AmbientBrown,
		"  Brown ": AmbientBrown,
		"pink":     AmbientPink,
		"PINK":     AmbientPink,
		"rain":     AmbientRain,
		"  Rain\t": AmbientRain,
	}
	for in, want := range cases {
		if got := NormalizeAmbientMode(in); got != want {
			t.Errorf("NormalizeAmbientMode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFillAmbientSamplesModesAndSilence(t *testing.T) {
	const n = 4410 * 2 // 400ms at 22050 Hz

	// Silence for "off" and vol == 0, even when dst starts non-zero.
	dst := make([]int16, n)
	for i := range dst {
		dst[i] = 1234
	}
	FillAmbientSamples(AmbientOff, 0.8, &ambientGenState{}, dst)
	for i, v := range dst {
		if v != 0 {
			t.Fatalf("expected silence for AmbientOff at sample %d, got %d", i, v)
		}
	}

	for i := range dst {
		dst[i] = -5678
	}
	FillAmbientSamples(AmbientBrown, 0, &ambientGenState{}, dst)
	for i, v := range dst {
		if v != 0 {
			t.Fatalf("expected silence for vol=0 at sample %d, got %d", i, v)
		}
	}

	modes := []string{AmbientBrown, AmbientPink, AmbientRain}
	buffers := make(map[string][]int16, len(modes))

	for _, mode := range modes {
		buf := make([]int16, n)
		st := &ambientGenState{}
		FillAmbientSamples(mode, 0.75, st, buf)
		buffers[mode] = buf

		var sumSq float64
		var clipped int
		for _, s := range buf {
			f := float64(s) / 32767.0
			sumSq += f * f
			if s >= 32767 || s <= -32767 {
				clipped++
			}
		}
		rms := math.Sqrt(sumSq / float64(len(buf)))
		if rms < 0.02 {
			t.Fatalf("mode %q has unexpectedly low RMS energy: %.5f", mode, rms)
		}
		clipRatio := float64(clipped) / float64(len(buf))
		if clipRatio > 0.005 {
			t.Fatalf("mode %q has excessive clipping: %.4f (%d/%d)", mode, clipRatio, clipped, len(buf))
		}
	}

	// Ensure each mode produces distinct waveforms even from identical initial state.
	pairs := [][2]string{
		{AmbientBrown, AmbientPink},
		{AmbientBrown, AmbientRain},
		{AmbientPink, AmbientRain},
	}
	for _, pair := range pairs {
		a := buffers[pair[0]]
		b := buffers[pair[1]]
		diffs := 0
		for i := range a {
			if a[i] != b[i] {
				diffs++
			}
		}
		if diffs < n/2 {
			t.Fatalf("modes %q and %q are too similar (%d/%d samples differ)", pair[0], pair[1], diffs, n)
		}
	}
}

func TestAmbientPlayerLogicalStateInTests(t *testing.T) {
	p := NewAmbientPlayer()
	if p.Mode() != AmbientOff || p.Volume() != 35 || p.IsPlaying() {
		t.Fatalf("unexpected initial player state: mode=%q vol=%d playing=%v", p.Mode(), p.Volume(), p.IsPlaying())
	}

	p.Configure("brown", 60)
	if p.Mode() != AmbientBrown || p.Volume() != 60 || !p.IsPlaying() {
		t.Fatalf("expected playing brown@60, got mode=%q vol=%d playing=%v", p.Mode(), p.Volume(), p.IsPlaying())
	}

	// Volume clamping
	p.Configure("rain", 150)
	if p.Mode() != AmbientRain || p.Volume() != 100 || !p.IsPlaying() {
		t.Fatalf("expected playing rain@100, got mode=%q vol=%d playing=%v", p.Mode(), p.Volume(), p.IsPlaying())
	}

	// Zero volume stops playback
	p.Configure("pink", 0)
	if p.Mode() != AmbientPink || p.Volume() != 0 || p.IsPlaying() {
		t.Fatalf("expected stopped on vol=0, got mode=%q vol=%d playing=%v", p.Mode(), p.Volume(), p.IsPlaying())
	}

	// AmbientOff stops playback
	p.Configure("pink", 45)
	if !p.IsPlaying() {
		t.Fatalf("expected playing pink@45")
	}
	p.Configure("off", 45)
	if p.Mode() != AmbientOff || p.IsPlaying() {
		t.Fatalf("expected stopped on off, got mode=%q playing=%v", p.Mode(), p.IsPlaying())
	}

	// Stop is idempotent
	p.Stop()
	p.Stop()
	if p.IsPlaying() {
		t.Fatalf("expected stopped after Stop()")
	}
}

func TestRenameTaskPersistenceAndValidation(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	var changes atomic.Int32
	m.SetOnChange(func() { changes.Add(1) })

	task := m.AddTask("Física · Cinemática", "Física", 2)
	if task.ID == "" {
		t.Fatalf("expected valid task ID")
	}
	before := changes.Load()

	// Empty or whitespace-only title must be rejected.
	if m.RenameTask(task.ID, "   \t ") {
		t.Fatalf("expected empty rename to return false")
	}
	if m.RenameTask("nonexistent-id", "Novo Título") {
		t.Fatalf("expected unknown task ID rename to return false")
	}
	if changes.Load() != before {
		t.Fatalf("rejected renames must not fire onChange")
	}

	// Valid rename trims whitespace, fires onChange, and persists to study.json.
	if !m.RenameTask(task.ID, "  Física · Dinâmica e Leis de Newton  ") {
		t.Fatalf("expected valid rename to succeed")
	}
	if changes.Load() != before+1 {
		t.Fatalf("expected onChange to fire once on rename")
	}

	sn := m.Snapshot()
	if sn.ActiveTaskTitle != "Física · Dinâmica e Leis de Newton" {
		t.Fatalf("expected active task title updated, got %q", sn.ActiveTaskTitle)
	}

	// Reload from disk to verify atomic persistence in study.json.
	m2 := NewManager(dir)
	sn2 := m2.Snapshot()
	if len(sn2.Tasks) != 1 || sn2.Tasks[0].Title != "Física · Dinâmica e Leis de Newton" {
		t.Fatalf("expected renamed task persisted in study.json, got %+v", sn2.Tasks)
	}
}

func TestSetCustomDurationsAndAmbientSettings(t *testing.T) {
	m := NewManager("")

	var changes atomic.Int32
	m.SetOnChange(func() { changes.Add(1) })

	// Clamping in PhaseIdle updates RemainingSec/TotalSec and sets PresetCustom.
	m.SetCustomDurations(2, 99)
	sn := m.Snapshot()
	if sn.Preset != string(PresetCustom) || sn.FocusMin != 5 || sn.ShortBreakMin != 60 {
		t.Fatalf("expected clamped custom 5/60, got preset=%q focus=%d short=%d", sn.Preset, sn.FocusMin, sn.ShortBreakMin)
	}
	if sn.RemainingSec != 5*60 || sn.TotalSec != 5*60 {
		t.Fatalf("expected idle timer updated to 5m, got %d/%d", sn.RemainingSec, sn.TotalSec)
	}

	m.SetCustomDurations(200, 0)
	sn = m.Snapshot()
	if sn.FocusMin != 120 || sn.ShortBreakMin != 1 || sn.RemainingSec != 120*60 {
		t.Fatalf("expected clamped custom 120/1, got focus=%d short=%d rem=%d", sn.FocusMin, sn.ShortBreakMin, sn.RemainingSec)
	}

	// Paused at the start of PhaseFocus -> updates RemainingSec/TotalSec.
	m.SetCustomDurations(40, 8)
	m.StartFocus()
	m.ToggleStartPause() // paused at 40:00 (remaining == total)
	m.SetCustomDurations(35, 7)
	sn = m.Snapshot()
	if sn.RemainingSec != 35*60 || sn.TotalSec != 35*60 {
		t.Fatalf("expected paused-at-start focus timer updated to 35m, got %d/%d", sn.RemainingSec, sn.TotalSec)
	}

	// Mid-session paused focus -> preserves RemainingSec/TotalSec.
	m.mu.Lock()
	m.remainingSec = 1000
	m.mu.Unlock()
	m.SetCustomDurations(45, 9)
	sn = m.Snapshot()
	if sn.FocusMin != 45 || sn.ShortBreakMin != 9 {
		t.Fatalf("expected settings updated to 45/9, got %d/%d", sn.FocusMin, sn.ShortBreakMin)
	}
	if sn.RemainingSec != 1000 {
		t.Fatalf("expected mid-session remainingSec preserved (1000), got %d", sn.RemainingSec)
	}

	// Paused at the start of PhaseShortBreak -> updates RemainingSec/TotalSec.
	m.SkipPhase() // transitions to paused PhaseShortBreak at 9m
	m.SetCustomDurations(30, 6)
	sn = m.Snapshot()
	if sn.Phase != PhaseShortBreak || sn.RemainingSec != 6*60 || sn.TotalSec != 6*60 {
		t.Fatalf("expected paused-at-start short break updated to 6m, got phase=%s %d/%d", sn.Phase, sn.RemainingSec, sn.TotalSec)
	}

	// Ambient, AutoMedia, and FocusDucking setters + Snapshot exposure.
	m.SetAmbient("rain", 140)
	m.SetAutoMedia(true)
	m.SetFocusDucking(true)
	sn = m.Snapshot()
	if sn.AmbientMode != AmbientRain || sn.AmbientVolume != 100 || !sn.AutoMedia || !sn.FocusDucking {
		t.Fatalf("unexpected ambient/media/ducking snapshot: mode=%q vol=%d autoMedia=%v ducking=%v",
			sn.AmbientMode, sn.AmbientVolume, sn.AutoMedia, sn.FocusDucking)
	}

	if changes.Load() == 0 {
		t.Fatalf("expected onChange to fire")
	}
}
