package battery

import (
	"strings"
	"testing"
	"time"

	"vylt/internal/config"
	"vylt/internal/i18n"
)

func TestDischargeETAAndPersistence(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")
	sf := &StateFile{Devices: make(map[string]*PersistedDevice)}
	t0 := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

	// Record charging first -> sets LastChargedAt and CycleFromCharge
	sr := sf.recordSample("mouse1", 100, StateCharging, t0.Add(-72*time.Hour))
	if sr.LastChargedAt.IsZero() {
		t.Fatal("expected LastChargedAt to be set when charging")
	}

	// Start discharging at 100% -> 10% drop after 1h is still too short (<2h & <15%) to guess drain rate
	sr = sf.recordSample("mouse1", 100, StateDischarging, t0)
	if sr.LastKnown != 100 || sr.EstMinutes != -1 || !sr.Dirty {
		t.Fatalf("initial sample unexpected: %+v", sr)
	}
	sr = sf.recordSample("mouse1", 90, StateDischarging, t0.Add(time.Hour))
	if sr.DrainPctPerHr != 0 || sr.EstMinutes != -1 {
		t.Fatalf("must not compute drain rate before >=2h and >=15%% drop, got %+v", sr)
	}

	// 100% -> 80% over 4 hours = 5%/hour => 80% remaining = 16h = 960 min
	sr = sf.recordSample("mouse1", 80, StateDischarging, t0.Add(4*time.Hour))
	if sr.LastKnown != 80 || sr.EstMinutes < 940 || sr.EstMinutes > 980 || !sr.Dirty {
		t.Fatalf("expected ~960 min ETA, got %+v", sr)
	}
	if got := FormatETA(sr.EstMinutes); got != "~16h" {
		t.Fatalf("expected ~16h, got %q", got)
	}
	if got := FormatSinceCharge(sr.LastChargedAt, t0.Add(4*time.Hour)); got != "Carga há 3d" {
		t.Fatalf("expected 'Carga há 3d', got %q", got)
	}

	// Device goes to sleep (level=-1): should preserve lastKnown=80 and ETA
	sr = sf.recordSample("mouse1", -1, StateSleeping, t0.Add(4*time.Hour+10*time.Minute))
	if sr.LastKnown != 80 || sr.EstMinutes <= 0 {
		t.Fatalf("expected preserved cache while sleeping, got %+v", sr)
	}
}

func TestMidCycleCoarseStepDoesNotGuessBogusDrainRate(t *testing.T) {
	sf := &StateFile{Devices: make(map[string]*PersistedDevice)}
	t0 := time.Date(2026, 12, 6, 13, 45, 0, 0, time.UTC)

	// Started mid-cycle (never saw device charge): 30% -> 20% after 25 min
	sf.recordSample("headset_mid", 30, StateDischarging, t0)
	sr := sf.recordSample("headset_mid", 20, StateDischarging, t0.Add(25*time.Minute))
	if sr.DrainPctPerHr != 0 || sr.EstMinutes != -1 {
		t.Fatalf("single mid-cycle 30->20 drop must NOT produce bogus drain rate, got rate=%.2f eta=%d", sr.DrainPctPerHr, sr.EstMinutes)
	}
	if !sr.LastChargedAt.IsZero() {
		t.Fatalf("mid-cycle device without observed charge must have empty LastChargedAt, got %v", sr.LastChargedAt)
	}

	// Even staying at 20% for 1h must not invent a drain rate
	sr = sf.recordSample("headset_mid", 20, StateDischarging, t0.Add(85*time.Minute))
	if sr.DrainPctPerHr != 0 {
		t.Fatalf("flat reading after single drop must not invent drain rate, got %.2f", sr.DrainPctPerHr)
	}

	// Second real boundary crossing: 20% (entered at t0+25m) -> 10% at t0+3h25m (3h elapsed between real crossings = 3.33%/h)
	sr = sf.recordSample("headset_mid", 10, StateDischarging, t0.Add(3*time.Hour+25*time.Minute))
	if sr.DrainPctPerHr < 3.2 || sr.DrainPctPerHr > 3.5 {
		t.Fatalf("expected accurate ~3.33%%/h after second boundary crossing, got %.2f", sr.DrainPctPerHr)
	}
}

func TestDischargeTraceSurvivesCoarseStepBounce(t *testing.T) {
	sf := &StateFile{Devices: make(map[string]*PersistedDevice)}
	t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	// Headset charged yesterday, now discharging with coarse 10% steps: 30% -> 20% -> 30%
	sf.recordSample("headset1", 100, StateFull, t0.Add(-24*time.Hour))
	origCharged := sf.Devices["headset1"].LastChargedAt

	sf.recordSample("headset1", 30, StateDischarging, t0)
	sf.recordSample("headset1", 20, StateDischarging, t0.Add(20*time.Minute))
	sr := sf.recordSample("headset1", 30, StateDischarging, t0.Add(25*time.Minute))

	if len(sr.DischargeTrace) != 3 {
		t.Fatalf("expected 3 preserved trace samples after 30->20->30 bounce, got %d (%+v)", len(sr.DischargeTrace), sr.DischargeTrace)
	}
	if !sr.LastChargedAt.Equal(origCharged) {
		t.Fatalf("coarse bounce 20%%->30%% must NOT overwrite LastChargedAt (got %v, want %v)", sr.LastChargedAt, origCharged)
	}

	// Steady reading after 10 minutes should append a timeline point
	sr2 := sf.recordSample("headset1", 30, StateDischarging, t0.Add(36*time.Minute))
	if len(sr2.DischargeTrace) != 4 {
		t.Fatalf("expected periodic 10m sample to be recorded, got %d", len(sr2.DischargeTrace))
	}

	// True offline recharge (+30% above 30% peak -> 60%) should reset trace and update LastChargedAt
	sr3 := sf.recordSample("headset1", 60, StateDischarging, t0.Add(90*time.Minute))
	if len(sr3.DischargeTrace) != 1 || sr3.DischargeTrace[0].Level != 60 {
		t.Fatalf("expected trace reset on genuine offline recharge, got %+v", sr3.DischargeTrace)
	}
	if sr3.LastChargedAt.Equal(origCharged) {
		t.Fatalf("expected LastChargedAt to update on genuine offline recharge")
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

func TestHiddenDevicesIndividualRestore(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	store := config.Load()
	mgr := NewManager(store)

	mgr.stateFile.recordMeta("bt:buds2", "Galaxy Buds2 Pro", TypeEarbuds, "Bluetooth")
	mgr.stateFile.recordMeta("bt:xbox", "Xbox Controller", TypeGamepad, "Bluetooth")

	_ = store.SetCustomName("bt:xbox", "Controle Sala")
	_ = store.SetHidden("bt:buds2", true)
	_ = store.SetHidden("bt:xbox", true)

	hidden := mgr.HiddenDevices()
	if len(hidden) != 2 {
		t.Fatalf("expected 2 hidden devices, got %d", len(hidden))
	}
	if hidden[0].Name != "Controle Sala" || hidden[0].Type != TypeGamepad {
		t.Fatalf("expected sorted custom-named Xbox first, got %+v", hidden[0])
	}
	if hidden[1].Name != "Galaxy Buds2 Pro" || hidden[1].Connection != "Bluetooth" {
		t.Fatalf("expected Galaxy Buds2 Pro second, got %+v", hidden[1])
	}

	// Unhide only one device
	_ = store.SetHidden("bt:buds2", false)
	hiddenAfter := mgr.HiddenDevices()
	if len(hiddenAfter) != 1 || hiddenAfter[0].ID != "bt:xbox" {
		t.Fatalf("expected only bt:xbox to remain hidden, got %+v", hiddenAfter)
	}
}

func TestDetectBrand(t *testing.T) {
	cases := []struct {
		dev  DeviceBattery
		want BrandID
	}{
		{DeviceBattery{ID: "hid:373B:11D9", Name: "ATK A9 Air Ultimate"}, BrandATK},
		{DeviceBattery{ID: "hid:291D:385D", Name: "MCHOSE V9 PRO", Protocol: "MCHOSE BLK"}, BrandMCHOSE},
		{DeviceBattery{ID: "hid:2DC8:3109", Name: "8BitDo Wireless Controller"}, Brand8BitDo},
		{DeviceBattery{ID: "hid:05AC:024F", Name: "Teclado SONiX Wireless", Protocol: "SONiX FF13"}, BrandUnknown},
		{DeviceBattery{Name: "Pixel Buds Pro"}, BrandGoogle},
		{DeviceBattery{Name: "Keychron Q1 Max"}, BrandKeychron},
		{DeviceBattery{VID: 0x046D, Name: "Custom Mouse"}, BrandLogitech},
		{DeviceBattery{Name: "Unknown Gadget"}, BrandUnknown},
	}
	for _, tc := range cases {
		if got := DetectBrand(tc.dev); got.ID != tc.want {
			t.Errorf("DetectBrand(%+v) = %q, want %q", tc.dev, got.ID, tc.want)
		}
	}
}
