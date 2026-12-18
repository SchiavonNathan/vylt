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
