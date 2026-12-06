package battery

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vylt/internal/config"
)

func TestTieredLowBatteryAlertsWithHysteresis(t *testing.T) {
	var latch AlertLatch

	// 25% -> no alert
	if got := EvaluateLowAlert(DeviceBattery{Level: 25, State: StateDischarging}, 20, &latch); got != TierNone {
		t.Fatalf("expected TierNone at 25%%, got %v", got)
	}
	// 19% -> TierLow once
	if got := EvaluateLowAlert(DeviceBattery{Level: 19, State: StateDischarging}, 20, &latch); got != TierLow {
		t.Fatalf("expected TierLow at 19%%, got %v", got)
	}
	if got := EvaluateLowAlert(DeviceBattery{Level: 18, State: StateDischarging}, 20, &latch); got != TierNone {
		t.Fatalf("expected no duplicate TierLow at 18%%, got %v", got)
	}
	// Transient sleeping must NOT clear latch
	if got := EvaluateLowAlert(DeviceBattery{Level: -1, State: StateSleeping}, 20, &latch); got != TierNone {
		t.Fatalf("expected TierNone while sleeping, got %v", got)
	}
	if got := EvaluateLowAlert(DeviceBattery{Level: 18, State: StateDischarging}, 20, &latch); got != TierNone {
		t.Fatalf("expected latch preserved after sleep, got %v", got)
	}
	// 10% -> TierCritical
	if got := EvaluateLowAlert(DeviceBattery{Level: 10, State: StateDischarging}, 20, &latch); got != TierCritical {
		t.Fatalf("expected TierCritical at 10%%, got %v", got)
	}
	// 5% -> TierEmergency
	if got := EvaluateLowAlert(DeviceBattery{Level: 5, State: StateDischarging}, 20, &latch); got != TierEmergency {
		t.Fatalf("expected TierEmergency at 5%%, got %v", got)
	}
	// Charging clears latch
	if got := EvaluateLowAlert(DeviceBattery{Level: 12, State: StateCharging}, 20, &latch); got != TierNone {
		t.Fatalf("expected TierNone while charging, got %v", got)
	}
	// After charging, dropping to 18% fires TierLow again
	if got := EvaluateLowAlert(DeviceBattery{Level: 18, State: StateDischarging}, 20, &latch); got != TierLow {
		t.Fatalf("expected re-armed TierLow, got %v", got)
	}
	// Muted device (-1) never alerts
	if got := EvaluateLowAlert(DeviceBattery{Level: 4, State: StateDischarging}, -1, &latch); got != TierNone {
		t.Fatalf("expected TierNone when muted, got %v", got)
	}
}

func TestRefreshPolicyStartupResumeArrival(t *testing.T) {
	var p RefreshPolicy
	p.StartBurst(RefreshStartup, nil)
	if d := p.NextDelay(nil); d != 3*time.Second {
		t.Fatalf("expected 3s first startup delay, got %v", d)
	}
	if d := p.NextDelay(nil); d != 7*time.Second {
		t.Fatalf("expected 7s second startup delay, got %v", d)
	}
	if d := p.NextDelay(nil); d != 15*time.Second {
		t.Fatalf("expected 15s third startup delay, got %v", d)
	}
	if d := p.NextDelay(nil); d != 0 {
		t.Fatalf("expected 0 after startup burst completes, got %v", d)
	}

	// Resume burst stops early once previously awake device responds
	before := []DeviceBattery{{ID: "m1", Level: 50, State: StateDischarging}}
	p.StartBurst(RefreshResume, before)
	if d := p.NextDelay(nil); d != 3*time.Second {
		t.Fatalf("expected 3s while m1 still missing, got %v", d)
	}
	if d := p.NextDelay(before); d != 0 {
		t.Fatalf("expected 0 once m1 returned, got %v", d)
	}
}

func TestFreshnessClassification(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	if got := ClassifyFreshness(now.Add(-1*time.Minute), now, 15*time.Second); got != FreshnessFresh {
		t.Fatalf("expected fresh, got %v", got)
	}
	if got := ClassifyFreshness(now.Add(-4*time.Minute), now, 15*time.Second); got != FreshnessDelayed {
		t.Fatalf("expected delayed, got %v", got)
	}
	if got := ClassifyFreshness(now.Add(-12*time.Minute), now, 15*time.Second); got != FreshnessStale {
		t.Fatalf("expected stale, got %v", got)
	}
}

func TestStatusSnapshotAtomicAndText(t *testing.T) {
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	devs := DemoDevices(now)
	snap := BuildStatusSnapshot(devs, "cli", 20, 15, now)

	tmpPath := filepath.Join(t.TempDir(), "status.json")
	if err := WriteStatusSnapshotAtomic(tmpPath, snap); err != nil {
		t.Fatalf("WriteStatusSnapshotAtomic failed: %v", err)
	}
	raw, err := os.ReadFile(tmpPath)
	if err != nil {
		t.Fatalf("read status.json failed: %v", err)
	}
	var decoded StatusSnapshot
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("invalid status.json: %v", err)
	}
	if len(decoded.Devices) != len(devs) {
		t.Fatalf("expected %d devices in json, got %d", len(devs), len(decoded.Devices))
	}

	line := FormatOneLineText(devs)
	if !strings.Contains(line, "35%") || !strings.Contains(line, "82%⚡") || !strings.Contains(line, "100%✓") {
		t.Fatalf("unexpected one-line text: %q", line)
	}

	RemoveStatusSnapshot(tmpPath)
	if _, err := os.Stat(tmpPath); !os.IsNotExist(err) {
		t.Fatalf("expected status.json to be removed")
	}
}

func TestFastPairAndAppleContinuityDecoders(t *testing.T) {
	// Google Fast Pair 0xFE2C payload: version=0x00, header=0x33 (len=3, type=3 battery), L=75%, R=80% chg, Case=95%
	fp := []byte{0x00, 0x33, 75, 0x80 | 80, 95}
	l, r, c, lChg, rChg, cChg, ok := ParseFastPairBatteryData(fp)
	if !ok || l != 75 || r != 80 || c != 95 || lChg || !rChg || cChg {
		t.Fatalf("unexpected Fast Pair parse: ok=%v L=%d(%v) R=%d(%v) C=%d(%v)", ok, l, lChg, r, rChg, c, cChg)
	}

	// Apple Continuity 0x07 payload for AirPods Pro 2nd Gen (0x1420), flipped=false (bit 5=1)
	// Byte 6: A(left)=8 (80%), B(right)=9 (90%); Byte 7: case=10 (100%), chgFlags=0x04 (case charging)
	ap := make([]byte, 27)
	ap[0] = 0x07
	ap[1] = 0x19
	ap[3] = 0x14
	ap[4] = 0x20
	ap[5] = 0x20 // bit 5 set -> unflipped
	ap[6] = (9 << 4) | 8
	ap[7] = (0x04 << 4) | 10
	model, al, ar, ac, alC, arC, acC, ok2 := ParseAppleContinuityBattery(ap)
	if !ok2 || model != "AirPods Pro (2nd Gen)" || al != 80 || ar != 90 || ac != 100 || alC || arC || !acC {
		t.Fatalf("unexpected Apple parse: ok=%v model=%q L=%d(%v) R=%d(%v) C=%d(%v)", ok2, model, al, alC, ar, arC, ac, acC)
	}
}

func TestDualModeNormalizationAndMerging(t *testing.T) {
	if a, b := NormalizeDualModeName("ATK F1 Ultimate 2.4G"), NormalizeDualModeName("ATK F1 Ultimate BT 5.3"); a != b {
		t.Fatalf("expected matching normalized dual-mode names, got %q vs %q", a, b)
	}

	tmpCfg := config.Load()
	_ = tmpCfg.UnlinkDevice("hid:mouse")
	_ = tmpCfg.LinkDevice("bt:mouse", "hid:mouse")
	defer func() { _ = tmpCfg.UnlinkDevice("hid:mouse") }()

	raw := []DeviceBattery{
		{ID: "hid:mouse", Name: "ATK F1 Ultimate", Type: TypeMouse, Connection: "2.4 GHz", Level: -1, LastKnown: 55, State: StateSleeping},
		{ID: "bt:mouse", Name: "ATK F1 BT", Type: TypeMouse, Connection: "Bluetooth", Level: 60, LastKnown: 60, State: StateCharging},
	}
	merged := MergeDualModeDevices(raw, tmpCfg)
	if len(merged) != 1 {
		t.Fatalf("expected 1 merged device, got %d", len(merged))
	}
	got := merged[0]
	if got.ID != "hid:mouse" || got.Name != "ATK F1 Ultimate" || got.Level != 60 || got.State != StateCharging {
		t.Fatalf("unexpected merged device: %+v", got)
	}
	if len(got.LinkedIDs) != 1 || got.LinkedIDs[0] != "bt:mouse" {
		t.Fatalf("expected LinkedIDs=[bt:mouse], got %v", got.LinkedIDs)
	}
}

func TestBLEAdvertWatcherLifecycle(t *testing.T) {
	w := NewBLEAdvertWatcher(func() {})
	w.Start()
	time.Sleep(150 * time.Millisecond)
	w.Stop()
}
