package battery

import (
	"testing"
	"time"
)

func TestLevelStabilizerAbsorbsBriefSagAndUpwardBounce(t *testing.T) {
	s := NewLevelStabilizer()
	t0 := time.Date(2026, 12, 7, 11, 0, 0, 0, time.UTC)

	// Initial reading at 40%
	if got := s.Stabilize("mchose", 40, StateDischarging, t0); got != 40 {
		t.Fatalf("initial reading: got %d, want 40", got)
	}

	// Brief 1-poll and 2-poll voltage sag to 30% then back to 40%: must NOT flicker
	if got := s.Stabilize("mchose", 30, StateDischarging, t0.Add(15*time.Second)); got != 40 {
		t.Fatalf("1st sag poll should hold 40, got %d", got)
	}
	if got := s.Stabilize("mchose", 30, StateDischarging, t0.Add(30*time.Second)); got != 40 {
		t.Fatalf("2nd sag poll (15s elapsed) should hold 40, got %d", got)
	}
	if got := s.Stabilize("mchose", 40, StateDischarging, t0.Add(45*time.Second)); got != 40 {
		t.Fatalf("recovery back to 40 should stay 40, got %d", got)
	}

	// Real drop to 30% sustained across 3 consecutive polls (>=25s): confirmed
	if got := s.Stabilize("mchose", 30, StateDischarging, t0.Add(60*time.Second)); got != 40 {
		t.Fatalf("poll 1 of real drop should hold 40, got %d", got)
	}
	if got := s.Stabilize("mchose", 30, StateDischarging, t0.Add(75*time.Second)); got != 40 {
		t.Fatalf("poll 2 of real drop should hold 40, got %d", got)
	}
	if got := s.Stabilize("mchose", 30, StateDischarging, t0.Add(90*time.Second)); got != 30 {
		t.Fatalf("poll 3 of real drop (30s sustained) should confirm 30, got %d", got)
	}

	// Upward coarse bounce back to 40% for 11 minutes while discharging: must stay clamped at 30%
	for min := 2; min <= 12; min++ {
		if got := s.Stabilize("mchose", 40, StateDischarging, t0.Add(time.Duration(min)*time.Minute)); got != 30 {
			t.Fatalf("minute %d upward 40%% bounce while discharging must stay clamped at 30, got %d", min, got)
		}
	}
	// Dip back to 30% resets upward timer
	if got := s.Stabilize("mchose", 30, StateDischarging, t0.Add(13*time.Minute)); got != 30 {
		t.Fatalf("back to 30 should stay 30, got %d", got)
	}
	// Another 10-minute bounce to 40% must still stay clamped at 30%
	for min := 14; min <= 23; min++ {
		if got := s.Stabilize("mchose", 40, StateDischarging, t0.Add(time.Duration(min)*time.Minute)); got != 30 {
			t.Fatalf("minute %d second upward bounce must stay clamped at 30, got %d", min, got)
		}
	}
}

func TestLevelStabilizerPassesChargingAndGenuineRecharges(t *testing.T) {
	s := NewLevelStabilizer()
	t0 := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

	// Start at 20%
	s.Stabilize("headset", 20, StateDischarging, t0)

	// Genuine wall-charger jump +20% (20 -> 40) while polling continuously: confirms on 2nd poll
	if got := s.Stabilize("headset", 40, StateDischarging, t0.Add(15*time.Second)); got != 20 {
		t.Fatalf("first poll of +20%% continuous jump should wait for 2nd confirmation, got %d", got)
	}
	if got := s.Stabilize("headset", 40, StateDischarging, t0.Add(30*time.Second)); got != 40 {
		t.Fatalf("second poll of +20%% jump should confirm 40, got %d", got)
	}

	// Plugging into charger immediately shows higher percentage without delay
	s.Stabilize("headset", 30, StateDischarging, t0.Add(10*time.Minute)) // gap >= 2m accepts 30 immediately
	if got := s.Stabilize("headset", 35, StateCharging, t0.Add(10*time.Minute+15*time.Second)); got != 35 {
		t.Fatalf("charging state must pass through immediately, got %d", got)
	}

	// Returning after >=2m offline with +20% jump (35 -> 55) accepts immediately
	if got := s.Stabilize("headset", -1, StateOffline, t0.Add(11*time.Minute)); got != -1 {
		t.Fatalf("offline should pass -1, got %d", got)
	}
	if got := s.Stabilize("headset", 55, StateDischarging, t0.Add(20*time.Minute)); got != 55 {
		t.Fatalf("offline recharge +20%% after gap should accept immediately, got %d", got)
	}
}

func TestLevelStabilizerWakeRecoveryVsSustainedTopUp(t *testing.T) {
	s := NewLevelStabilizer()
	t0 := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)

	// Mouse at 25%, sleeps for 45 min, wakes up with +5% open-circuit voltage recovery (30%) for 1 min then drops back
	s.Stabilize("mouse", 25, StateDischarging, t0)
	s.Stabilize("mouse", -1, StateSleeping, t0.Add(5*time.Minute))
	if got := s.Stabilize("mouse", 30, StateDischarging, t0.Add(45*time.Minute)); got != 25 {
		t.Fatalf("+5%% wake voltage recovery should stay clamped at 25, got %d", got)
	}
	if got := s.Stabilize("mouse", 30, StateDischarging, t0.Add(45*time.Minute+15*time.Second)); got != 25 {
		t.Fatalf("+5%% wake voltage recovery should stay clamped at 25, got %d", got)
	}

	// Headset at 30%, turned off for 45 min on wall charger (+10% to 40%), holds 40% steadily for 2+ min -> accepted
	s.Stabilize("hs", 30, StateDischarging, t0)
	s.Stabilize("hs", -1, StateOffline, t0.Add(2*time.Minute))
	if got := s.Stabilize("hs", 40, StateDischarging, t0.Add(45*time.Minute)); got != 30 {
		t.Fatalf("first poll after 45m gap should wait 2m hold, got %d", got)
	}
	if got := s.Stabilize("hs", 40, StateDischarging, t0.Add(46*time.Minute)); got != 30 {
		t.Fatalf("1m hold should still wait, got %d", got)
	}
	if got := s.Stabilize("hs", 40, StateDischarging, t0.Add(47*time.Minute)); got != 40 {
		t.Fatalf("2m sustained +10%% after 45m offline gap should accept 40, got %d", got)
	}

	// Uninterrupted 20-minute sustained +10% while continuously connected eventually catches up
	s.Stabilize("hs2", 30, StateDischarging, t0)
	for m := 1; m <= 19; m++ {
		if got := s.Stabilize("hs2", 40, StateDischarging, t0.Add(time.Duration(m)*time.Minute)); got != 30 {
			t.Fatalf("minute %d (<20m) should still clamp at 30, got %d", m, got)
		}
	}
	if got := s.Stabilize("hs2", 40, StateDischarging, t0.Add(21*time.Minute)); got != 40 {
		t.Fatalf("20m uninterrupted higher reading should catch up to 40, got %d", got)
	}
}

func TestLevelStabilizerEmergencyLowAcceptedImmediately(t *testing.T) {
	s := NewLevelStabilizer()
	t0 := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	s.Stabilize("hs", 10, StateDischarging, t0)
	if got := s.Stabilize("hs", 5, StateDischarging, t0.Add(15*time.Second)); got != 5 {
		t.Fatalf("emergency <=5%% battery must pass through immediately, got %d", got)
	}
}

func TestOfflineRechargeResetsEvenAfterHighPeak(t *testing.T) {
	sf := &StateFile{Devices: make(map[string]*PersistedDevice)}
	t0 := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

	// Device started near full (80%), discharged to 25%, then recharged offline to 65% (+40% above 25%)
	sf.recordSample("mouse", 80, StateDischarging, t0)
	sf.recordSample("mouse", 25, StateDischarging, t0.Add(10*time.Hour))
	sr := sf.recordSample("mouse", 65, StateDischarging, t0.Add(12*time.Hour))
	if len(sr.DischargeTrace) != 1 || sr.DischargeTrace[0].Level != 65 {
		t.Fatalf("expected offline recharge 25%%->65%% to reset trace even after 80%% peak, got %+v", sr.DischargeTrace)
	}
	if sr.LastChargedAt.IsZero() {
		t.Fatalf("expected LastChargedAt to be set on offline recharge")
	}

	// Headset jumped 20% -> 40% (+20%) should also reset trace
	sf.recordSample("hs", 20, StateDischarging, t0)
	sr2 := sf.recordSample("hs", 40, StateDischarging, t0.Add(2*time.Hour))
	if len(sr2.DischargeTrace) != 1 || sr2.DischargeTrace[0].Level != 40 {
		t.Fatalf("expected 20%%->40%% jump to reset trace, got %+v", sr2.DischargeTrace)
	}
}

func TestSanitizeDischargeTraceTrimsLegacyRechargeAndSpikes(t *testing.T) {
	t0 := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	legacy := []Sample{
		{Time: t0, Level: 20},
		{Time: t0.Add(10 * time.Minute), Level: 20},
		{Time: t0.Add(40 * time.Minute), Level: 40},                     // missed +20% recharge
		{Time: t0.Add(41 * time.Minute), Level: 30},                     // <2m spike
		{Time: t0.Add(41*time.Minute + 30*time.Second), Level: 40},      // back to 40
		{Time: t0.Add(42 * time.Minute), Level: 40},                     // redundant <5m duplicate
		{Time: t0.Add(50 * time.Minute), Level: 40},                     // real 10m sample
		{Time: t0.Add(60 * time.Minute), Level: 30},                     // real drop
		{Time: t0.Add(70 * time.Minute), Level: 30},                     // steady 30
	}

	got := sanitizeDischargeTrace(legacy)
	if len(got) != 4 {
		t.Fatalf("expected 4 cleaned samples, got %d: %+v", len(got), got)
	}
	wantLevels := []int{40, 40, 30, 30}
	for i, w := range wantLevels {
		if got[i].Level != w {
			t.Fatalf("sample[%d] = %d, want %d (full: %+v)", i, got[i].Level, w, got)
		}
	}
}
