//go:build windows

package media

import (
	"runtime"
	"testing"
	"time"

	"vylt/internal/battery"
)

func TestFriendlyAppName(t *testing.T) {
	cases := map[string]string{
		"Spotify.exe":                      "Spotify",
		"SpotifyAB.SpotifyMusic_zpdnek!App": "Spotify",
		"chrome.exe":                       "Chrome",
		"msedge.exe":                       "Edge",
		"308046B0AF4A39CB":                 "Firefox",
		"Microsoft.ZuneMusic_8wekyb3d8bbwe!Microsoft.ZuneMusic": "Media Player",
	}
	for in, want := range cases {
		if got := FriendlyAppName(in); got != want {
			t.Errorf("FriendlyAppName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	if got := FormatDuration(102 * time.Second); got != "1:42" {
		t.Fatalf("got %q, want 1:42", got)
	}
	if got := FormatDuration(3665 * time.Second); got != "1:01:05" {
		t.Fatalf("got %q, want 1:01:05", got)
	}
}

func TestMatchBatteryDevice(t *testing.T) {
	devs := []battery.DeviceBattery{
		{ID: "m1", Name: "ATK Dragonfly A9", Type: battery.TypeMouse, Level: 84},
		{ID: "h1", Name: "MCHOSE V9 PRO", Vendor: "MCHOSE", Type: battery.TypeHeadset, Level: 62},
	}
	got, ok := MatchBatteryDevice("Fones de ouvido (MCHOSE V9 PRO)", devs)
	if !ok || got.ID != "h1" {
		t.Fatalf("expected MCHOSE V9 PRO match, got ok=%v dev=%+v", ok, got)
	}
}

func TestDemoAndLiveSmoke(t *testing.T) {
	mgr := NewManager()
	mgr.SetDemoMode(true)
	sn := mgr.Snapshot()
	if !sn.HasMedia() || sn.Active == nil || sn.Active.Title != "Midnight City" {
		t.Fatalf("unexpected demo snapshot: %+v", sn)
	}
	if sn.Active.Thumb == nil || sn.Active.Thumb.Bounds().Dx() != 96 {
		t.Fatalf("expected 96x96 demo album cover")
	}

	// Smoke-test live Windows GSMTC + Core Audio (must not crash even if no media is playing)
	live := NewManager()
	live.Start()
	time.Sleep(300 * time.Millisecond)
	ls := live.Snapshot()
	live.Stop()
	t.Logf("Live audio output=%q vol=%.0f%% muted=%v outputs=%d sessions=%d appSessions=%d",
		ls.OutputName, ls.Volume*100, ls.Muted, len(ls.Outputs), len(ls.Sessions), len(ls.AppSessions))
	for _, a := range ls.AppSessions {
		t.Logf("  app session: key=%q name=%q vol=%.0f%% muted=%v active=%v sys=%v", a.Key, a.Name, a.Volume*100, a.Muted, a.Active, a.System)
	}
	if len(ls.Outputs) > 0 && !ls.Outputs[0].IsDefault {
		t.Errorf("expected default output sorted first, got %+v", ls.Outputs[0])
	}
}

func TestAppMixerDemoAndNames(t *testing.T) {
	if k, lbl := FriendlyProcessName("Spotify", "", false); k != "spotify" || lbl != "Spotify" {
		t.Fatalf("unexpected spotify mapping: %q %q", k, lbl)
	}
	if k, lbl := FriendlyProcessName("Discord", "", false); k != "discord" || lbl != "Discord" {
		t.Fatalf("unexpected discord mapping: %q %q", k, lbl)
	}
	if k, lbl := FriendlyProcessName("", "", true); k != "system" || lbl != "System Sounds" {
		t.Fatalf("unexpected system sounds mapping: %q %q", k, lbl)
	}

	mgr := NewManager()
	mgr.SetDemoMode(true)
	mgr.SetAppVolume("discord", 0.35)
	mgr.ToggleAppMute("chrome")
	sn := mgr.Snapshot()
	foundDiscord, foundChrome := false, false
	for _, a := range sn.AppSessions {
		if a.Key == "discord" {
			foundDiscord = true
			if a.Volume < 0.34 || a.Volume > 0.36 {
				t.Fatalf("expected discord volume ~0.35, got %v", a.Volume)
			}
		}
		if a.Key == "chrome" {
			foundChrome = true
			if !a.Muted {
				t.Fatalf("expected chrome to be muted")
			}
		}
	}
	if !foundDiscord || !foundChrome {
		t.Fatalf("expected discord and chrome in demo app sessions: %+v", sn.AppSessions)
	}
}

func TestSetVolumeOptimisticAndCoalesced(t *testing.T) {
	mgr := NewManager()
	mgr.mu.Lock()
	mgr.snap.Volume = 1.0
	mgr.snap.Muted = true
	mgr.mu.Unlock()

	// Simulate rapid 200-step drag without starting the background worker:
	// Snapshot() must immediately reflect each optimistic value, unmute on >0,
	// and coalesce down to the newest target without blocking or dropping the final value.
	for i := 0; i <= 200; i++ {
		v := float32(i) / 200.0
		mgr.SetVolume(v)
	}

	sn := mgr.Snapshot()
	if sn.Volume != 1.0 {
		t.Fatalf("expected optimistic volume 1.0, got %v", sn.Volume)
	}
	if sn.Muted {
		t.Fatalf("expected optimistic unmute when volume > 0")
	}

	mgr.SetVolume(0.42)
	sn = mgr.Snapshot()
	if sn.Volume < 0.419 || sn.Volume > 0.421 {
		t.Fatalf("expected optimistic volume ~0.42, got %v", sn.Volume)
	}

	mgr.mu.RLock()
	hasPending := mgr.hasPendingVol
	pendingVol := mgr.pendingVol
	mgr.mu.RUnlock()
	if !hasPending || pendingVol < 0.419 || pendingVol > 0.421 {
		t.Fatalf("expected coalesced pending volume ~0.42, got hasPending=%v vol=%v", hasPending, pendingVol)
	}
}

func TestLiveScalarEndpointNoOpTiming(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	procCoInitializeEx.Call(0, 0) // COINIT_MULTITHREADED

	// Verify cached IAudioEndpointVolume::SetMasterVolumeLevelScalar works on live Windows
	// by re-applying the user's EXACT current volume (zero audible change).
	st := queryAudioState()
	if st.outputID == "" {
		t.Skip("no active audio render endpoint")
	}
	cache := &audioEndpointCache{}
	defer cache.close()

	start := time.Now()
	const iters = 20
	for i := 0; i < iters; i++ {
		if !cache.setVolume(st.volume, false) {
			t.Fatalf("cached setVolume failed on iter %d", i)
		}
	}
	elapsed := time.Since(start)
	t.Logf("%d cached SetMasterVolumeLevelScalar calls took %v (avg %v/call)", iters, elapsed, elapsed/iters)
}

func TestStabilizeMediaSkipTransientDrop(t *testing.T) {
	mgr := NewManager()
	t0 := time.Now()
	thA := buildDemoThumb()
	trackA := SessionInfo{
		ID:       "chrome.exe",
		AppName:  "Chrome",
		Title:    "JAPONÊS",
		Artist:   "Brandão85 e Matuê",
		Status:   StatusPlaying,
		Duration: 180 * time.Second,
		Thumb:    thA,
		ThumbKey: "chrome|japones",
	}
	mgr.mu.Lock()
	mgr.snap = Snapshot{
		Active:   &trackA,
		Sessions: []SessionInfo{trackA},
	}
	mgr.noteSkipLocked(trackA.ID, t0)

	// 1. 100ms after skip: Chrome drops GSMTC session completely (nil)
	dropSnap := Snapshot{}
	mgr.stabilizeMediaLocked(&dropSnap, t0.Add(100*time.Millisecond))
	if !dropSnap.HasMedia() || dropSnap.Active == nil || dropSnap.Active.Title != "JAPONÊS" {
		t.Fatalf("expected previous track held during skip drop, got %+v", dropSnap.Active)
	}
	mgr.snap = dropSnap

	// 2. 600ms after skip: Chrome reports StatusChanging with empty title
	blank := SessionInfo{ID: "chrome.exe", AppName: "Chrome", Title: "", Status: StatusChanging}
	blankSnap := Snapshot{Active: &blank, Sessions: []SessionInfo{blank}}
	mgr.stabilizeMediaLocked(&blankSnap, t0.Add(600*time.Millisecond))
	if !blankSnap.HasMedia() || blankSnap.Active == nil || blankSnap.Active.Title != "JAPONÊS" {
		t.Fatalf("expected previous track held during blank StatusChanging, got %+v", blankSnap.Active)
	}
	mgr.snap = blankSnap

	// 3. 1100ms after skip: Track B arrives with StatusChanging (pre-play)
	trackB := SessionInfo{
		ID:       "chrome.exe",
		AppName:  "Chrome",
		Title:    "Conexões de Máfia",
		Artist:   "Matuê",
		Status:   StatusChanging,
		Duration: 210 * time.Second,
		Thumb:    thA,
		ThumbKey: "chrome|conexoes",
	}
	bSnap := Snapshot{Active: &trackB, Sessions: []SessionInfo{trackB}}
	mgr.stabilizeMediaLocked(&bSnap, t0.Add(1100*time.Millisecond))
	if bSnap.Active == nil || bSnap.Active.Title != "Conexões de Máfia" {
		t.Fatalf("expected Track B immediately, got %+v", bSnap.Active)
	}
	if bSnap.Active.Status != StatusPlaying {
		t.Fatalf("expected StatusChanging promoted to StatusPlaying to avoid icon flicker, got %v", bSnap.Active.Status)
	}
	if !mgr.lastSkipAt.IsZero() {
		t.Fatalf("expected skip state cleared once Track B arrived")
	}
	mgr.mu.Unlock()
}

func TestStabilizeMediaSkipNoBounceToPausedApp(t *testing.T) {
	mgr := NewManager()
	t0 := time.Now()
	chromeTrack := SessionInfo{
		ID:      "chrome.exe",
		AppName: "Chrome",
		Title:   "JAPONÊS",
		Artist:  "Brandão85",
		Status:  StatusPlaying,
	}
	spotifyPaused := SessionInfo{
		ID:      "Spotify.exe",
		AppName: "Spotify",
		Title:   "Midnight City",
		Artist:  "M83",
		Status:  StatusPaused,
	}
	mgr.mu.Lock()
	mgr.snap = Snapshot{
		Active:   &chromeTrack,
		Sessions: []SessionInfo{chromeTrack, spotifyPaused},
	}
	mgr.noteSkipLocked(chromeTrack.ID, t0)

	// Chrome temporarily disappears during skip, so listSessions falls back to paused Spotify
	fallback := Snapshot{
		Active:   &spotifyPaused,
		Sessions: []SessionInfo{spotifyPaused},
	}
	mgr.stabilizeMediaLocked(&fallback, t0.Add(250*time.Millisecond))
	if fallback.Active == nil || fallback.Active.ID != "chrome.exe" || fallback.Active.Title != "JAPONÊS" {
		t.Fatalf("expected Chrome held instead of bouncing to paused Spotify, got %+v", fallback.Active)
	}
	mgr.mu.Unlock()
}

func TestStabilizeMediaAutoHideAfterGraceExpires(t *testing.T) {
	mgr := NewManager()
	t0 := time.Now()
	track := SessionInfo{
		ID:      "chrome.exe",
		AppName: "Chrome",
		Title:   "JAPONÊS",
		Status:  StatusPlaying,
	}
	mgr.mu.Lock()
	mgr.snap = Snapshot{
		Active:   &track,
		Sessions: []SessionInfo{track},
	}

	// Unsolicited drop (e.g. user closed Chrome): held briefly during grace window
	drop1 := Snapshot{}
	mgr.stabilizeMediaLocked(&drop1, t0)
	if !drop1.HasMedia() {
		t.Fatalf("expected brief hold right when media disappears")
	}
	mgr.snap = drop1

	// Still absent after grace window expires -> cleanly releases Active to nil
	drop2 := Snapshot{}
	mgr.stabilizeMediaLocked(&drop2, t0.Add(mediaDropGraceWindow+100*time.Millisecond))
	if drop2.HasMedia() || drop2.Active != nil {
		t.Fatalf("expected media cleared after grace window expiry, got %+v", drop2.Active)
	}
	mgr.mu.Unlock()
}

func TestSnapshotDeepCloneIsolation(t *testing.T) {
	mgr := NewManager()
	mgr.SetDemoMode(true)

	s1 := mgr.Snapshot()
	if s1.Active == nil || len(s1.Sessions) == 0 || len(s1.Outputs) < 2 || len(s1.AppSessions) == 0 {
		t.Fatalf("expected populated demo snapshot, got %+v", s1)
	}
	origTitle := s1.Active.Title
	origStatus := s1.Active.Status
	origOut0Default := s1.Outputs[0].IsDefault
	origAppVol := s1.AppSessions[0].Volume

	// Mutating returned snapshot must not affect Manager's internal state.
	s1.Active.Title = "TAMPERED"
	s1.Sessions[0].Title = "TAMPERED"
	s1.Outputs[0].IsDefault = !origOut0Default
	s1.AppSessions[0].Volume = 0.01

	s2 := mgr.Snapshot()
	if s2.Active.Title != origTitle || s2.Sessions[0].Title != origTitle {
		t.Fatalf("snapshot mutation leaked into Active/Sessions: %q / %q", s2.Active.Title, s2.Sessions[0].Title)
	}
	if s2.Outputs[0].IsDefault != origOut0Default {
		t.Fatalf("snapshot mutation leaked into Outputs")
	}
	if s2.AppSessions[0].Volume != origAppVol {
		t.Fatalf("snapshot mutation leaked into AppSessions")
	}

	// Mutating Manager via demo actions must not mutate previously returned s2.
	mgr.TogglePlayPause()
	mgr.SetOutput(s2.Outputs[1].ID)
	mgr.SetAppVolume(s2.AppSessions[0].Key, 0.12)
	if s2.Active.Status != origStatus {
		t.Fatalf("TogglePlayPause mutated previously captured snapshot Active pointer")
	}
	if s2.Outputs[0].IsDefault != origOut0Default {
		t.Fatalf("SetOutput mutated previously captured snapshot Outputs slice")
	}
	if s2.AppSessions[0].Volume != origAppVol {
		t.Fatalf("SetAppVolume mutated previously captured snapshot AppSessions slice")
	}
}

func TestMicControlAndCycleOutputInput(t *testing.T) {
	mgr := NewManager()
	mgr.SetDemoMode(true)

	sn := mgr.Snapshot()
	if !sn.HasMic() || len(sn.Inputs) < 2 {
		t.Fatalf("expected demo microphone inputs, got %+v", sn.Inputs)
	}
	if sn.MicMuted {
		t.Fatalf("expected demo mic initially unmuted")
	}

	// Toggle mic mute
	muted, name := mgr.ToggleMicMute()
	if !muted || name == "" {
		t.Fatalf("expected muted=true and non-empty name, got muted=%v name=%q", muted, name)
	}
	if !mgr.Snapshot().MicMuted {
		t.Fatalf("expected snapshot MicMuted=true")
	}

	// Setting mic volume > 0 unmutes optimistically
	mgr.SetMicVolume(0.55)
	sn = mgr.Snapshot()
	if sn.MicMuted {
		t.Fatalf("expected SetMicVolume(>0) to unmute mic")
	}
	if sn.MicVolume < 0.54 || sn.MicVolume > 0.56 {
		t.Fatalf("expected MicVolume ~0.55, got %v", sn.MicVolume)
	}

	// Switch input explicitly
	origIn0 := sn.Inputs[0].IsDefault
	mgr.SetInput("demo-mic-quad")
	sn2 := mgr.Snapshot()
	if sn2.InputID != "demo-mic-quad" {
		t.Fatalf("expected InputID demo-mic-quad, got %q", sn2.InputID)
	}
	if sn.Inputs[0].IsDefault != origIn0 {
		t.Fatalf("SetInput mutated previously cloned snapshot")
	}

	// Deterministic CycleInput cycles through all 3 inputs and wraps back around
	seenIn := map[string]bool{sn2.InputID: true}
	for i := 0; i < len(sn2.Inputs); i++ {
		next, ok := mgr.CycleInput()
		if !ok {
			t.Fatalf("CycleInput failed on step %d", i)
		}
		seenIn[next.ID] = true
	}
	if len(seenIn) != len(sn2.Inputs) {
		t.Fatalf("expected CycleInput to visit all %d inputs, visited %v", len(sn2.Inputs), seenIn)
	}

	// Deterministic CycleOutput cycles through all 5 outputs
	startOut := mgr.Snapshot().OutputID
	seenOut := map[string]bool{startOut: true}
	for i := 0; i < len(sn2.Outputs); i++ {
		next, ok := mgr.CycleOutput()
		if !ok {
			t.Fatalf("CycleOutput failed on step %d", i)
		}
		seenOut[next.ID] = true
	}
	if len(seenOut) != len(sn2.Outputs) {
		t.Fatalf("expected CycleOutput to visit all %d outputs, visited %v", len(sn2.Outputs), seenOut)
	}
	if mgr.Snapshot().OutputID != startOut {
		t.Fatalf("expected CycleOutput full lap to return to %q, got %q", startOut, mgr.Snapshot().OutputID)
	}
}

func TestMatchBatteryDeviceMicrophoneName(t *testing.T) {
	devs := []battery.DeviceBattery{
		{ID: "h1", Name: "MCHOSE V9 PRO", Vendor: "MCHOSE", Type: battery.TypeHeadset, Level: 75},
	}
	got, ok := MatchBatteryDevice("Microfone (MCHOSE V9 PRO)", devs)
	if !ok || got.ID != "h1" {
		t.Fatalf("expected MCHOSE V9 PRO match for microphone, got ok=%v dev=%+v", ok, got)
	}
}

func TestCycleOutputFilteredAndDemoPeaks(t *testing.T) {
	mgr := NewManager()
	mgr.SetDemoMode(true)

	// 1. Two favorites: CycleOutputFiltered cycles exclusively between them
	favs := map[string]bool{"demo-v9": true, "demo-edifier": true}
	next, ok := mgr.CycleOutputFiltered(favs, nil)
	if !ok || next.ID != "demo-edifier" {
		t.Fatalf("expected cycle to demo-edifier, got ok=%v id=%q", ok, next.ID)
	}
	next, ok = mgr.CycleOutputFiltered(favs, nil)
	if !ok || next.ID != "demo-v9" {
		t.Fatalf("expected cycle back to demo-v9, got ok=%v id=%q", ok, next.ID)
	}

	// 2. Hidden outputs are skipped when no favorites are set
	hidden := map[string]bool{"demo-mon": true, "demo-realtek": true, "demo-vb": true}
	seen := map[string]bool{}
	for i := 0; i < 4; i++ {
		out, ok := mgr.CycleOutputFiltered(nil, hidden)
		if !ok {
			t.Fatalf("expected CycleOutputFiltered with hidden outputs to succeed on step %d", i)
		}
		if hidden[out.ID] {
			t.Fatalf("CycleOutputFiltered selected hidden output %q", out.ID)
		}
		seen[out.ID] = true
	}
	if !seen["demo-v9"] || !seen["demo-edifier"] || len(seen) != 2 {
		t.Fatalf("expected only visible outputs to be cycled, got %v", seen)
	}

	// 3. Demo mode peak meters return valid normalized levels
	if p, ok := mgr.OutputPeak(); !ok || p <= 0 || p > 1 {
		t.Fatalf("expected live demo OutputPeak in (0,1], got ok=%v p=%v", ok, p)
	}
	if p, ok := mgr.MicPeak(); !ok || p <= 0 || p > 1 {
		t.Fatalf("expected live demo MicPeak in (0,1], got ok=%v p=%v", ok, p)
	}
	mgr.ToggleMicMute()
	if p, ok := mgr.MicPeak(); !ok || p != 0 {
		t.Fatalf("expected muted demo MicPeak=0, got ok=%v p=%v", ok, p)
	}
}
