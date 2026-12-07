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
