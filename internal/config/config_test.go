package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestStoreGetDeepCloneIsolation(t *testing.T) {
	store := LoadFromDir(t.TempDir())

	if err := store.SetHidden("dev1", true); err != nil {
		t.Fatalf("SetHidden: %v", err)
	}
	if err := store.SetCustomName("dev1", "My Mouse"); err != nil {
		t.Fatalf("SetCustomName: %v", err)
	}
	if err := store.SetDeviceOrder([]string{"dev1", "dev2"}); err != nil {
		t.Fatalf("SetDeviceOrder: %v", err)
	}
	if err := store.SetTaskbarAnchorFor(1, WidgetAnchor{Side: "right", OffsetLog: 120}); err != nil {
		t.Fatalf("SetTaskbarAnchorFor: %v", err)
	}

	snap := store.Get()
	snap.HiddenIDs["dev1"] = false
	snap.HiddenIDs["injected"] = true
	snap.CustomNames["dev1"] = "TAMPERED"
	snap.DeviceOrder[0] = "TAMPERED"
	snap.TaskbarAnchors[1] = WidgetAnchor{Side: "left", OffsetLog: 999}

	fresh := store.Get()
	if !fresh.HiddenIDs["dev1"] || fresh.HiddenIDs["injected"] {
		t.Fatalf("HiddenIDs leaked mutation: %+v", fresh.HiddenIDs)
	}
	if fresh.CustomNames["dev1"] != "My Mouse" {
		t.Fatalf("CustomNames leaked mutation: %+v", fresh.CustomNames)
	}
	if len(fresh.DeviceOrder) != 2 || fresh.DeviceOrder[0] != "dev1" {
		t.Fatalf("DeviceOrder leaked mutation: %+v", fresh.DeviceOrder)
	}
	if a, ok := store.TaskbarAnchorFor(1); !ok || a.Side != "right" || a.OffsetLog != 120 {
		t.Fatalf("TaskbarAnchors leaked mutation: %+v ok=%v", a, ok)
	}
}

func TestStoreConcurrentGetAndMutate(t *testing.T) {
	dir := t.TempDir()
	store := LoadFromDir(dir)

	var wg sync.WaitGroup
	// Concurrent readers iterating every map & slice from Get()
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 60; i++ {
				c := store.Get()
				for k, v := range c.HiddenIDs {
					_, _ = k, v
				}
				for k, v := range c.CustomNames {
					_, _ = k, v
				}
				for k, v := range c.AlertOverrides {
					_, _ = k, v
				}
				for k, v := range c.TaskbarAnchors {
					_, _ = k, v
				}
				for _, id := range c.DeviceOrder {
					_ = id
				}
			}
		}()
	}

	// Concurrent writers mutating maps & saving atomically
	for w := 0; w < 3; w++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				id := fmt.Sprintf("dev-%d-%d", worker, i)
				_ = store.SetHidden(id, i%2 == 0)
				_ = store.SetCustomName(id, "Name "+id)
				_ = store.SetAlertOverride(id, 15+(i%10))
				_ = store.SetTaskbarAnchorFor(worker+1, WidgetAnchor{Side: "right", OffsetLog: i * 4})
				_ = store.SetDeviceOrder([]string{id, "other"})
			}
		}(w)
	}

	wg.Wait()

	// Verify config.json on disk is valid JSON and no stray temp files remain
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatalf("read saved config.json: %v", err)
	}
	var parsed Config
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("config.json corrupted after concurrent saves: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "config.json" {
		t.Fatalf("expected only config.json in dir, got %d entries", len(entries))
	}
}

func TestStoreWidgetLayoutHelpersAndDeviceLinks(t *testing.T) {
	store := LoadFromDir(t.TempDir())

	// Battery / Media / Hardware layout symmetry
	if store.HasCustomTaskbarPos() || store.HasCustomMediaPos() || store.HasCustomHardwarePos() {
		t.Fatal("expected no custom positions by default")
	}

	_ = store.SetTaskbarAnchorFor(2, WidgetAnchor{Side: "left", OffsetLog: 40})
	if a, ok := store.TaskbarAnchorFor(2); !ok || a.Side != "left" || a.OffsetLog != 40 {
		t.Fatalf("unexpected taskbar anchor: %+v ok=%v", a, ok)
	}
	if !store.HasCustomTaskbarPos() {
		t.Fatal("expected HasCustomTaskbarPos true")
	}
	_ = store.SetTaskbarPosPreset("right")
	if store.Get().TaskbarPosPreset != "right" {
		t.Fatalf("expected preset right, got %q", store.Get().TaskbarPosPreset)
	}
	if _, ok := store.TaskbarAnchorFor(2); ok {
		t.Fatal("expected preset to clear anchors")
	}
	_ = store.SetTaskbarWidgetX(-1)
	if store.HasCustomTaskbarPos() {
		t.Fatal("expected reset (-1) to clear custom taskbar pos")
	}

	_ = store.SetMediaWidgetXFor(2, false, 320)
	if x, ok := store.MediaWidgetXFor(2, false); !ok || x != 320 {
		t.Fatalf("unexpected media peer X: %d ok=%v", x, ok)
	}
	_ = store.SetHardwareAnchorFor(0, WidgetAnchor{Side: "right", OffsetLog: 88})
	if a, ok := store.HardwareAnchorFor(1); !ok || a.OffsetLog != 88 {
		t.Fatalf("expected targetIdx<=0 normalized to 1, got %+v ok=%v", a, ok)
	}

	// DeviceLinks: flattening chains and preventing cycles
	_ = store.LinkDevice("bt-a", "dongle-1")
	_ = store.LinkDevice("usb-a", "bt-a")
	if got := store.ResolveCanonicalID("usb-a"); got != "dongle-1" {
		t.Fatalf("expected flattened canonical ID dongle-1, got %q", got)
	}
	// Attempting reverse cycle must be ignored
	_ = store.LinkDevice("dongle-1", "bt-a")
	if got := store.ResolveCanonicalID("dongle-1"); got != "dongle-1" {
		t.Fatalf("expected cycle prevention, got %q", got)
	}
	_ = store.UnlinkDevice("dongle-1")
	if got := store.ResolveCanonicalID("bt-a"); got != "bt-a" {
		t.Fatalf("expected unlinked bt-a, got %q", got)
	}
}

func TestLoadFromDirNonExistentVsReadError(t *testing.T) {
	// Fresh dir: config.json does not exist -> firstRun=true and file is created
	freshDir := t.TempDir()
	freshStore := LoadFromDir(freshDir)
	if !freshStore.IsFirstRun() {
		t.Fatal("expected IsFirstRun=true when config.json does not exist")
	}
	if _, err := os.Stat(filepath.Join(freshDir, "config.json")); err != nil {
		t.Fatalf("expected config.json to be created on first run: %v", err)
	}

	// Non-NotExist read error (e.g. config.json path is a directory) must NOT mark firstRun or overwrite it
	errDir := t.TempDir()
	cfgPath := filepath.Join(errDir, "config.json")
	if err := os.Mkdir(cfgPath, 0o755); err != nil {
		t.Fatalf("mkdir config.json: %v", err)
	}
	sentinel := filepath.Join(cfgPath, "keep.txt")
	if err := os.WriteFile(sentinel, []byte("keep"), 0o644); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}

	errStore := LoadFromDir(errDir)
	if errStore.IsFirstRun() {
		t.Fatal("expected IsFirstRun=false on non-ErrNotExist read error")
	}
	if !errStore.Get().OnboardingDone {
		t.Fatal("expected OnboardingDone to remain default true on non-ErrNotExist read error")
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("expected existing path not to be overwritten: %v", err)
	}
}

func TestStoreStudyConfigAndLayout(t *testing.T) {
	dir := t.TempDir()
	store := LoadFromDir(dir)

	// Verify defaults
	cfg := store.Get()
	if !cfg.StudyWidget || cfg.StudyCompact || cfg.StudyPreset != "classic" ||
		cfg.StudyFocusMin != 25 || cfg.StudyShortBreakMin != 5 || cfg.StudyLongBreakMin != 15 ||
		cfg.StudyCycles != 4 || cfg.StudyDailyGoal != 4 || cfg.StudyAutoStart ||
		!cfg.StudySound || !cfg.StudyDND || cfg.StudyMuteMic || cfg.StudyWidgetX != -1 {
		t.Fatalf("unexpected Study defaults: %+v", cfg)
	}
	if store.HasCustomStudyPos() {
		t.Fatal("expected HasCustomStudyPos false by default")
	}

	// Mutators & clamping
	_ = store.SetStudyWidget(false)
	_ = store.SetStudyCompact(true)
	_ = store.SetStudyPreset("deep", 200, 0, 99, 1)
	_ = store.SetStudyDailyGoal(99)
	_ = store.SetStudyAutoStart(true)
	_ = store.SetStudySound(false)
	_ = store.SetStudyDND(false)
	_ = store.SetStudyMuteMic(true)
	_ = store.SetHotkeyPomodoro("Ctrl+Alt+P")
	_ = store.SetHotkeyOpenStudy("Ctrl+Alt+S")
	_ = store.SetHotkeyStudyDND("Ctrl+Alt+D")

	got := store.Get()
	if got.StudyWidget || !got.StudyCompact || got.StudyPreset != "deep" ||
		got.StudyFocusMin != 120 || got.StudyShortBreakMin != 1 || got.StudyLongBreakMin != 60 ||
		got.StudyCycles != 2 || got.StudyDailyGoal != 16 || !got.StudyAutoStart ||
		got.StudySound || got.StudyDND || !got.StudyMuteMic {
		t.Fatalf("unexpected clamped/updated Study config: %+v", got)
	}
	if store.HotkeyFor("pomodoro") != "Ctrl+Alt+P" ||
		store.HotkeyFor("open_study") != "Ctrl+Alt+S" ||
		store.HotkeyFor("study_dnd") != "Ctrl+Alt+D" {
		t.Fatalf("unexpected study hotkeys: %q %q %q",
			store.HotkeyFor("pomodoro"), store.HotkeyFor("open_study"), store.HotkeyFor("study_dnd"))
	}

	// Layout helpers + deep-clone isolation
	if store.StudyPeerX(2) != -1 {
		t.Fatalf("expected unset StudyPeerX=-1, got %d", store.StudyPeerX(2))
	}
	_ = store.SetStudyPeerX(2, 420)
	if store.StudyPeerX(2) != 420 {
		t.Fatalf("expected StudyPeerX(2)=420, got %d", store.StudyPeerX(2))
	}
	_ = store.SetStudyAnchor(2, WidgetAnchor{Side: "left", OffsetLog: 64})
	if a, ok := store.StudyAnchor(2); !ok || a.Side != "left" || a.OffsetLog != 64 {
		t.Fatalf("unexpected StudyAnchor(2): %+v ok=%v", a, ok)
	}
	if !store.HasCustomStudyPos() {
		t.Fatal("expected HasCustomStudyPos true")
	}

	// Verify deep clone isolation for StudyPeerX and StudyAnchors
	snap := store.Get()
	snap.StudyPeerX[2] = 9999
	snap.StudyAnchors[2] = WidgetAnchor{Side: "right", OffsetLog: 999}
	if store.StudyPeerX(2) != 420 {
		t.Fatalf("StudyPeerX leaked mutation: %d", store.StudyPeerX(2))
	}
	if a, ok := store.StudyAnchor(2); !ok || a.Side != "left" || a.OffsetLog != 64 {
		t.Fatalf("StudyAnchors leaked mutation: %+v ok=%v", a, ok)
	}

	_ = store.SetStudyPosPreset("right")
	if store.Get().StudyPosPreset != "right" {
		t.Fatalf("expected StudyPosPreset right, got %q", store.Get().StudyPosPreset)
	}
	_ = store.ResetStudyWidgetPos()
	if store.HasCustomStudyPos() {
		t.Fatal("expected ResetStudyWidgetPos to clear custom position")
	}

	// Reload from disk and verify persistence & sanitization
	reloaded := LoadFromDir(dir)
	if reloaded.IsFirstRun() {
		t.Fatal("expected reloaded store not to be firstRun")
	}
	rc := reloaded.Get()
	if rc.StudyPreset != "deep" || rc.StudyFocusMin != 120 || rc.StudyDailyGoal != 16 || rc.HotkeyPomodoro != "Ctrl+Alt+P" {
		t.Fatalf("unexpected reloaded Study config: %+v", rc)
	}
}

func TestTaskbarStyleConfigPersistence(t *testing.T) {
	dir := t.TempDir()
	store := LoadFromDir(dir)

	if got := store.Get().TaskbarStyle; got != "auto" {
		t.Fatalf("default TaskbarStyle = %q, want auto", got)
	}

	for _, tc := range []struct {
		in   string
		want string
	}{
		{"transparent", "transparent"},
		{"glass", "glass"},
		{"auto", "auto"},
		{"bogus", "auto"},
		{"", "auto"},
	} {
		if err := store.SetTaskbarStyle(tc.in); err != nil {
			t.Fatalf("SetTaskbarStyle(%q) failed: %v", tc.in, err)
		}
		if got := store.Get().TaskbarStyle; got != tc.want {
			t.Fatalf("SetTaskbarStyle(%q) -> %q, want %q", tc.in, got, tc.want)
		}
	}

	_ = store.SetTaskbarStyle("glass")
	reloaded := LoadFromDir(dir)
	if got := reloaded.Get().TaskbarStyle; got != "glass" {
		t.Fatalf("reloaded TaskbarStyle = %q, want glass", got)
	}
}

func TestStoreGitHubConfig(t *testing.T) {
	dir := t.TempDir()
	store := LoadFromDir(dir)

	// Verify defaults (GitHub is strictly opt-in)
	cfg := store.Get()
	if cfg.GitHubEnabled || cfg.GitHubUsername != "" || cfg.GitHubTokenEnc != "" ||
		cfg.GitHubPollMin != 10 || !cfg.GitHubShowInBar {
		t.Fatalf("unexpected GitHub defaults: %+v", cfg)
	}

	// GitHub mutators & clamping
	if err := store.SetGitHubEnabled(true); err != nil {
		t.Fatalf("SetGitHubEnabled: %v", err)
	}
	if err := store.SetGitHubUsername("  octocat  "); err != nil {
		t.Fatalf("SetGitHubUsername: %v", err)
	}
	if err := store.SetGitHubTokenEnc("DPAPI_BASE64_TOKEN=="); err != nil {
		t.Fatalf("SetGitHubTokenEnc: %v", err)
	}
	if err := store.SetGitHubPollMin(1); err != nil {
		t.Fatalf("SetGitHubPollMin(1): %v", err)
	}
	if got := store.Get().GitHubPollMin; got != 5 {
		t.Fatalf("GitHubPollMin lower clamp = %d, want 5", got)
	}
	if err := store.SetGitHubPollMin(999); err != nil {
		t.Fatalf("SetGitHubPollMin(999): %v", err)
	}
	if got := store.Get().GitHubPollMin; got != 60 {
		t.Fatalf("GitHubPollMin upper clamp = %d, want 60", got)
	}
	if err := store.SetGitHubPollMin(15); err != nil {
		t.Fatalf("SetGitHubPollMin(15): %v", err)
	}
	if err := store.SetGitHubShowInBar(false); err != nil {
		t.Fatalf("SetGitHubShowInBar: %v", err)
	}

	// Reload from disk and verify persistence
	reloaded := LoadFromDir(dir)
	rc := reloaded.Get()
	if !rc.GitHubEnabled || rc.GitHubUsername != "octocat" ||
		rc.GitHubTokenEnc != "DPAPI_BASE64_TOKEN==" ||
		rc.GitHubPollMin != 15 || rc.GitHubShowInBar {
		t.Fatalf("unexpected reloaded GitHub config: %+v", rc)
	}

	// Verify LoadFromDir sanitizes invalid values from disk
	badDir := t.TempDir()
	badJSON := `{"github_poll_min":2,"github_username":"  dev  "}`
	if err := os.WriteFile(filepath.Join(badDir, "config.json"), []byte(badJSON), 0o644); err != nil {
		t.Fatalf("write bad config.json: %v", err)
	}
	sanitized := LoadFromDir(badDir).Get()
	if sanitized.GitHubPollMin != 5 || sanitized.GitHubUsername != "dev" {
		t.Fatalf("expected sanitized values, got poll=%d user=%q",
			sanitized.GitHubPollMin, sanitized.GitHubUsername)
	}
}

func TestStoreStudyAmbientAndFocusMedia(t *testing.T) {
	dir := t.TempDir()
	store := LoadFromDir(dir)

	// Verify defaults
	cfg := store.Get()
	if cfg.StudyAmbientMode != "off" || cfg.StudyAmbientVolume != 35 ||
		cfg.StudyAutoMedia || cfg.StudyFocusDucking {
		t.Fatalf("unexpected ambient/focus-media defaults: %+v", cfg)
	}

	// Valid modes & clamping
	if err := store.SetStudyAmbient("brown", 150); err != nil {
		t.Fatalf("SetStudyAmbient(brown, 150): %v", err)
	}
	got := store.Get()
	if got.StudyAmbientMode != "brown" || got.StudyAmbientVolume != 100 {
		t.Fatalf("expected brown/100, got %q/%d", got.StudyAmbientMode, got.StudyAmbientVolume)
	}

	if err := store.SetStudyAmbient("rain", -20); err != nil {
		t.Fatalf("SetStudyAmbient(rain, -20): %v", err)
	}
	got = store.Get()
	if got.StudyAmbientMode != "rain" || got.StudyAmbientVolume != 0 {
		t.Fatalf("expected rain/0, got %q/%d", got.StudyAmbientMode, got.StudyAmbientVolume)
	}

	if err := store.SetStudyAmbient("invalid-mode", 60); err != nil {
		t.Fatalf("SetStudyAmbient(invalid-mode, 60): %v", err)
	}
	got = store.Get()
	if got.StudyAmbientMode != "off" || got.StudyAmbientVolume != 60 {
		t.Fatalf("expected off/60, got %q/%d", got.StudyAmbientMode, got.StudyAmbientVolume)
	}

	if err := store.SetStudyAmbient("pink", 45); err != nil {
		t.Fatalf("SetStudyAmbient(pink, 45): %v", err)
	}
	if err := store.SetStudyAutoMedia(true); err != nil {
		t.Fatalf("SetStudyAutoMedia: %v", err)
	}
	if err := store.SetStudyFocusDucking(true); err != nil {
		t.Fatalf("SetStudyFocusDucking: %v", err)
	}

	// Reload from disk and verify persistence
	reloaded := LoadFromDir(dir).Get()
	if reloaded.StudyAmbientMode != "pink" || reloaded.StudyAmbientVolume != 45 ||
		!reloaded.StudyAutoMedia || !reloaded.StudyFocusDucking {
		t.Fatalf("unexpected reloaded ambient/focus-media config: %+v", reloaded)
	}

	// Sanitization on LoadFromDir
	badDir := t.TempDir()
	badJSON := `{"study_ambient_mode":"ocean","study_ambient_volume":999}`
	if err := os.WriteFile(filepath.Join(badDir, "config.json"), []byte(badJSON), 0o644); err != nil {
		t.Fatalf("write bad config.json: %v", err)
	}
	sanitized := LoadFromDir(badDir).Get()
	if sanitized.StudyAmbientMode != "off" || sanitized.StudyAmbientVolume != 100 {
		t.Fatalf("expected sanitized off/100, got %q/%d", sanitized.StudyAmbientMode, sanitized.StudyAmbientVolume)
	}
}

func TestStoreTaskbarProfilesAndCycleHotkey(t *testing.T) {
	dir := t.TempDir()
	store := LoadFromDir(dir)

	// Default profile & hotkey
	if got := store.Get().TaskbarProfile; got != "full" {
		t.Fatalf("default TaskbarProfile = %q, want full", got)
	}
	if got := store.HotkeyFor("cycle_profile"); got != "" {
		t.Fatalf("default cycle_profile hotkey = %q, want empty", got)
	}

	// SetHotkeyCycleProfile + HotkeyFor/SetHotkeyFor integration
	if err := store.SetHotkeyCycleProfile("Ctrl+Alt+F"); err != nil {
		t.Fatalf("SetHotkeyCycleProfile: %v", err)
	}
	if got := store.HotkeyFor("cycle_profile"); got != "Ctrl+Alt+F" {
		t.Fatalf("HotkeyFor(cycle_profile) = %q, want Ctrl+Alt+F", got)
	}
	if err := store.SetHotkeyFor("cycle_profile", "Ctrl+Shift+P"); err != nil {
		t.Fatalf("SetHotkeyFor(cycle_profile): %v", err)
	}
	if got := store.Get().HotkeyCycleProfile; got != "Ctrl+Shift+P" {
		t.Fatalf("HotkeyCycleProfile = %q, want Ctrl+Shift+P", got)
	}

	// ApplyTaskbarProfile("study")
	if err := store.ApplyTaskbarProfile("study"); err != nil {
		t.Fatalf("ApplyTaskbarProfile(study): %v", err)
	}
	c := store.Get()
	if c.TaskbarProfile != "study" || c.TaskbarWidget || !c.MediaWidget || c.HardwareWidget || !c.StudyWidget {
		t.Fatalf("unexpected study profile state: %+v", c)
	}

	// ApplyTaskbarProfile("game")
	if err := store.ApplyTaskbarProfile("game"); err != nil {
		t.Fatalf("ApplyTaskbarProfile(game): %v", err)
	}
	c = store.Get()
	if c.TaskbarProfile != "game" || !c.TaskbarWidget || c.MediaWidget || !c.HardwareWidget || c.StudyWidget {
		t.Fatalf("unexpected game profile state: %+v", c)
	}

	// ApplyTaskbarProfile("full")
	if err := store.ApplyTaskbarProfile("full"); err != nil {
		t.Fatalf("ApplyTaskbarProfile(full): %v", err)
	}
	c = store.Get()
	if c.TaskbarProfile != "full" || !c.TaskbarWidget || !c.MediaWidget || !c.HardwareWidget || !c.StudyWidget {
		t.Fatalf("unexpected full profile state: %+v", c)
	}

	// CycleTaskbarProfile: full -> study -> game -> full
	p1, err := store.CycleTaskbarProfile()
	if err != nil || p1 != "study" {
		t.Fatalf("Cycle 1 = %q err=%v, want study", p1, err)
	}
	p2, err := store.CycleTaskbarProfile()
	if err != nil || p2 != "game" {
		t.Fatalf("Cycle 2 = %q err=%v, want game", p2, err)
	}
	p3, err := store.CycleTaskbarProfile()
	if err != nil || p3 != "full" {
		t.Fatalf("Cycle 3 = %q err=%v, want full", p3, err)
	}

	// Cycle from "custom" -> "study"
	if err := store.ApplyTaskbarProfile("custom"); err != nil {
		t.Fatalf("ApplyTaskbarProfile(custom): %v", err)
	}
	p4, err := store.CycleTaskbarProfile()
	if err != nil || p4 != "study" {
		t.Fatalf("Cycle from custom = %q err=%v, want study", p4, err)
	}

	// Reload from disk and verify persistence
	reloaded := LoadFromDir(dir).Get()
	if reloaded.TaskbarProfile != "study" || reloaded.HotkeyCycleProfile != "Ctrl+Shift+P" {
		t.Fatalf("unexpected reloaded profile/hotkey: profile=%q hotkey=%q",
			reloaded.TaskbarProfile, reloaded.HotkeyCycleProfile)
	}

	// Sanitization on LoadFromDir
	badDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(badDir, "config.json"), []byte(`{"taskbar_profile":"unknown"}`), 0o644); err != nil {
		t.Fatalf("write bad config.json: %v", err)
	}
	if got := LoadFromDir(badDir).Get().TaskbarProfile; got != "full" {
		t.Fatalf("expected sanitized TaskbarProfile=full, got %q", got)
	}
}

func TestStoreDevModeGitHubLayoutAndDevProfile(t *testing.T) {
	dir := t.TempDir()
	store := LoadFromDir(dir)

	// Defaults: DevMode off, GitHubWidget on, GitHubCompact off, no custom position
	cfg := store.Get()
	if cfg.DevMode || !cfg.GitHubWidget || cfg.GitHubCompact || cfg.GitHubWidgetX != -1 || cfg.GitHubPosPreset != "" {
		t.Fatalf("unexpected DevMode/GitHub widget defaults: %+v", cfg)
	}
	if store.HasCustomGitHubPos() {
		t.Fatal("expected HasCustomGitHubPos false by default")
	}

	// Enable DevMode and keep GitHub credentials intact when toggling off
	_ = store.SetGitHubEnabled(true)
	_ = store.SetGitHubUsername("octocat")
	_ = store.SetGitHubTokenEnc("ENC_TOKEN")
	if err := store.SetDevMode(true); err != nil {
		t.Fatalf("SetDevMode(true): %v", err)
	}
	if !store.Get().DevMode {
		t.Fatal("expected DevMode true")
	}
	if err := store.SetDevMode(false); err != nil {
		t.Fatalf("SetDevMode(false): %v", err)
	}
	afterOff := store.Get()
	if afterOff.DevMode || !afterOff.GitHubEnabled || afterOff.GitHubUsername != "octocat" || afterOff.GitHubTokenEnc != "ENC_TOKEN" {
		t.Fatalf("SetDevMode(false) must preserve GitHub settings: %+v", afterOff)
	}

	// GitHubWidget & GitHubCompact mutators
	if err := store.SetGitHubWidget(false); err != nil {
		t.Fatalf("SetGitHubWidget(false): %v", err)
	}
	if err := store.SetGitHubCompact(true); err != nil {
		t.Fatalf("SetGitHubCompact(true): %v", err)
	}
	if c := store.Get(); c.GitHubWidget || !c.GitHubCompact {
		t.Fatalf("unexpected GitHub widget flags: %+v", c)
	}

	// Layout helpers + deep-clone isolation
	if store.GitHubPeerX(2) != -1 {
		t.Fatalf("expected unset GitHubPeerX=-1, got %d", store.GitHubPeerX(2))
	}
	_ = store.SetGitHubPeerX(2, 512)
	if store.GitHubPeerX(2) != 512 {
		t.Fatalf("expected GitHubPeerX(2)=512, got %d", store.GitHubPeerX(2))
	}
	_ = store.SetGitHubWidgetXFor(3, false, 640)
	if x, ok := store.GitHubWidgetXFor(3, false); !ok || x != 640 {
		t.Fatalf("unexpected GitHubWidgetXFor(3, false): %d ok=%v", x, ok)
	}
	_ = store.SetGitHubWidgetXFor(1, true, 128)
	if x, ok := store.GitHubWidgetXFor(1, true); !ok || x != 128 {
		t.Fatalf("unexpected GitHubWidgetXFor(1, true): %d ok=%v", x, ok)
	}
	_ = store.SetGitHubAnchor(2, WidgetAnchor{Side: "right", OffsetLog: 96})
	if a, ok := store.GitHubAnchor(2); !ok || a.Side != "right" || a.OffsetLog != 96 {
		t.Fatalf("unexpected GitHubAnchor(2): %+v ok=%v", a, ok)
	}
	_ = store.SetGitHubAnchorFor(0, WidgetAnchor{Side: "left", OffsetLog: 32})
	if a, ok := store.GitHubAnchorFor(1); !ok || a.Side != "left" || a.OffsetLog != 32 {
		t.Fatalf("expected targetIdx<=0 normalized to 1, got %+v ok=%v", a, ok)
	}
	if !store.HasCustomGitHubPos() {
		t.Fatal("expected HasCustomGitHubPos true")
	}

	// Verify deep-clone isolation for GitHubPeerX and GitHubAnchors
	snap := store.Get()
	snap.GitHubPeerX[2] = 9999
	snap.GitHubAnchors[2] = WidgetAnchor{Side: "left", OffsetLog: 999}
	if store.GitHubPeerX(2) != 512 {
		t.Fatalf("GitHubPeerX leaked mutation: %d", store.GitHubPeerX(2))
	}
	if a, ok := store.GitHubAnchor(2); !ok || a.Side != "right" || a.OffsetLog != 96 {
		t.Fatalf("GitHubAnchors leaked mutation: %+v ok=%v", a, ok)
	}

	_ = store.SetGitHubPosPreset("left")
	if store.Get().GitHubPosPreset != "left" {
		t.Fatalf("expected GitHubPosPreset left, got %q", store.Get().GitHubPosPreset)
	}
	_ = store.SetGitHubWidgetX(200)
	if x, ok := store.GitHubWidgetXFor(1, true); !ok || x != 200 {
		t.Fatalf("expected SetGitHubWidgetX(200), got %d ok=%v", x, ok)
	}
	_ = store.ResetGitHubWidgetPos()
	if store.HasCustomGitHubPos() {
		t.Fatal("expected ResetGitHubWidgetPos to clear custom position")
	}

	// ApplyTaskbarProfile("full") with DevMode=false -> GitHubWidget=false
	_ = store.SetDevMode(false)
	_ = store.ApplyTaskbarProfile("full")
	if c := store.Get(); c.TaskbarProfile != "full" || c.GitHubWidget {
		t.Fatalf("expected full profile with DevMode=false to set GitHubWidget=false, got %+v", c)
	}

	// ApplyTaskbarProfile("dev") enables DevMode and GitHubWidget
	if err := store.ApplyTaskbarProfile("dev"); err != nil {
		t.Fatalf("ApplyTaskbarProfile(dev): %v", err)
	}
	c := store.Get()
	if c.TaskbarProfile != "dev" || !c.DevMode || c.TaskbarWidget || !c.MediaWidget ||
		c.HardwareWidget || !c.StudyWidget || !c.GitHubWidget {
		t.Fatalf("unexpected dev profile state: %+v", c)
	}

	// ApplyTaskbarProfile("full") with DevMode=true -> GitHubWidget=true
	_ = store.ApplyTaskbarProfile("full")
	if c := store.Get(); c.TaskbarProfile != "full" || !c.GitHubWidget {
		t.Fatalf("expected full profile with DevMode=true to set GitHubWidget=true, got %+v", c)
	}

	// CycleTaskbarProfile with DevMode=true: full -> study -> dev -> game -> full
	for _, want := range []string{"study", "dev", "game", "full"} {
		got, err := store.CycleTaskbarProfile()
		if err != nil || got != want {
			t.Fatalf("DevMode=true CycleTaskbarProfile() = %q err=%v, want %q", got, err, want)
		}
	}

	// CycleTaskbarProfile with DevMode=false: full -> study -> game -> full
	_ = store.SetDevMode(false)
	_ = store.ApplyTaskbarProfile("full")
	for _, want := range []string{"study", "game", "full"} {
		got, err := store.CycleTaskbarProfile()
		if err != nil || got != want {
			t.Fatalf("DevMode=false CycleTaskbarProfile() = %q err=%v, want %q", got, err, want)
		}
	}

	// Reload from disk and verify persistence of DevMode, GitHubCompact & "dev" profile
	_ = store.ApplyTaskbarProfile("dev")
	reloaded := LoadFromDir(dir).Get()
	if !reloaded.DevMode || !reloaded.GitHubWidget || !reloaded.GitHubCompact || reloaded.TaskbarProfile != "dev" {
		t.Fatalf("unexpected reloaded DevMode/dev profile config: %+v", reloaded)
	}
}
