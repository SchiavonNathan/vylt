package battery

import (
	"strings"
	"testing"
	"time"

	"vylt/internal/i18n"
)

func TestDischargeETAAndPersistence(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")
	sf := &StateFile{Devices: make(map[string]*PersistedDevice)}
	t0 := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

	// Record charging first -> sets LastChargedAt
	sr := sf.recordSample("mouse1", 100, StateCharging, t0.Add(-72*time.Hour))
	if sr.LastChargedAt.IsZero() {
		t.Fatal("expected LastChargedAt to be set when charging")
	}

	// 80% -> 76% over 1 hour = 4%/hour => 76% remaining = 19h = 1140 min
	sr = sf.recordSample("mouse1", 80, StateDischarging, t0)
	if sr.LastKnown != 80 || sr.EstMinutes != -1 || !sr.Dirty {
		t.Fatalf("initial sample unexpected: %+v", sr)
	}
	sr = sf.recordSample("mouse1", 76, StateDischarging, t0.Add(time.Hour))
	if sr.LastKnown != 76 || sr.EstMinutes < 1100 || sr.EstMinutes > 1180 || !sr.Dirty {
		t.Fatalf("expected ~1140 min ETA, got %+v", sr)
	}
	if got := FormatETA(sr.EstMinutes); got != "~19h" {
		t.Fatalf("expected ~19h, got %q", got)
	}
	if got := FormatSinceCharge(sr.LastChargedAt, t0.Add(time.Hour)); got != "Carga há 3d" {
		t.Fatalf("expected 'Carga há 3d', got %q", got)
	}

	// Device goes to sleep (level=-1): should preserve lastKnown=76 and ETA
	sr = sf.recordSample("mouse1", -1, StateSleeping, t0.Add(70*time.Minute))
	if sr.LastKnown != 76 || sr.EstMinutes <= 0 {
		t.Fatalf("expected preserved cache while sleeping, got %+v", sr)
	}
}

func TestLowestEffectiveLevel(t *testing.T) {
	devices := []DeviceBattery{
		{Name: "Mouse", Level: 35, LastKnown: 35, State: StateDischarging},
		{Name: "Headset", Level: -1, LastKnown: 80, State: StateSleeping},
		{Name: "Keyboard", Level: -1, LastKnown: -1, State: StateUnknown},
	}
	lvl, chg := LowestEffectiveLevel(devices)
	if lvl != 35 || chg {
		t.Fatalf("expected (35, false), got (%d, %v)", lvl, chg)
	}

	devices[0].State = StateCharging
	lvl, chg = LowestEffectiveLevel(devices)
	if lvl != 35 || !chg {
		t.Fatalf("expected (35, true), got (%d, %v)", lvl, chg)
	}
}

func TestTooltipSummaryTruncatesCleanly(t *testing.T) {
	devices := []DeviceBattery{
		{Name: "ATK / Compx Wireless Mouse (8K)", Level: 35, LastKnown: 35, State: StateDischarging},
		{Name: "MCHOSE V9 PRO", Level: 85, LastKnown: 85, State: StateCharging},
	}
	tip := TooltipSummary(devices)
	if !strings.Contains(tip, "35%") || !strings.Contains(tip, "85% ⚡") {
		t.Fatalf("unexpected tooltip: %q", tip)
	}
	if len([]rune(tip)) > 127 {
		t.Fatalf("tooltip exceeds Windows 127-char limit: %d", len([]rune(tip)))
	}
}

func TestVoltageToLiIonPercent(t *testing.T) {
	if got := voltageToLiIonPercent(3300); got != 0 {
		t.Fatalf("expected 0, got %d", got)
	}
	if got := voltageToLiIonPercent(4200); got != 100 {
		t.Fatalf("expected 100, got %d", got)
	}
	if got := voltageToLiIonPercent(3750); got != 50 {
		t.Fatalf("expected 50, got %d", got)
	}
}
