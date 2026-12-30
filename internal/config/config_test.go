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
