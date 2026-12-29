package battery

import (
	"strings"
	"time"
)

const (
	// Downward debounce during continuous polling absorbs brief voltage-sag dips
	// (e.g., 40% -> 30% -> 40% on 10%-step headsets) without delaying real drops.
	downDebounceMinCount = 3
	downDebounceMinDur   = 25 * time.Second
	downSlowPollMinCount = 2
	downSlowPollMinDur   = 45 * time.Second
	downImmediateGap     = 2 * time.Minute
	downImmediateDrop    = 15
	downEmergencyLevel   = 5

	// Active, powered-on peripherals actively communicating over wireless/USB cannot
	// literally be at 0% battery; floor confirmed active readings at 1%.
	minActiveBatteryLevel = 1

	// Upward hysteresis during StateDischarging clamps coarse-step voltage recovery
	// (+5% / +10%) while still letting genuine offline/wall-charger recharges through.
	upLargeJumpDelta    = 15
	upLargeJumpMinCount = 2
	upLargeJumpGap      = 2 * time.Minute
	upLongOfflineGap    = 30 * time.Minute
	upLongOfflineDelta  = 10
	upLongOfflineCount  = 3
	upLongOfflineHold   = 2 * time.Minute
	upSustainedHold     = 20 * time.Minute
	upSustainedMinCount = 3

	// Charging voltage-jump compensation absorbs immediate ADC IR-drop spikes when
	// plugging a charger into voltage-based mice/headsets (e.g., 20% -> 55% in seconds).
	chargeJumpBaseMargin       = 10               // allow up to +10% immediate step without triggering
	chargeJumpRatePerMin       = 1.5              // plausible offline charge gain tolerance (%/min)
	chargeRampWindow           = 2 * time.Minute  // initial CC charger polarization ramp window
	chargeDisplayMaxRatePerMin = 2.5              // max display climb rate while compensating (%/min)
	chargeFullFallbackHold     = 20 * time.Minute // safety valve if hardware stays StateFull continuously
	chargePeggedRawThreshold   = 95               // raw >= 95% on plug-in means ADC pegged near full
)

type stabilizerEntry struct {
	displayed      int
	lastLiveAt     time.Time
	lastState      ChargeState
	lastLiveState  ChargeState
	pendingDir     int // -1 = downward, 1 = moderate upward, 2 = large upward
	pendingLevel   int
	pendingCount   int
	pendingSince   time.Time
	pendingLongGap bool

	// Charging voltage-jump compensation state
	chargeActive    bool
	chargeStartedAt time.Time
	chargeBase      int
	chargeRawStart  int
	chargeFullSince time.Time
}

// LevelStabilizer smooths noisy voltage-based battery percentage readings during active
// discharge, guards against bogus 0% readings on active devices, and compensates for
// sudden ADC voltage spikes when a charger is connected.
type LevelStabilizer struct {
	entries map[string]*stabilizerEntry
}

func NewLevelStabilizer() *LevelStabilizer {
	return &LevelStabilizer{
		entries: make(map[string]*stabilizerEntry),
	}
}

// HasLiveEntry reports whether the stabilizer already tracks a live reading for id.
func (s *LevelStabilizer) HasLiveEntry(id string) bool {
	if s == nil || id == "" {
		return false
	}
	e, ok := s.entries[id]
	return ok && e.displayed >= 0
}

// LastLiveAt returns the last live reading timestamp for id (zero if unknown).
func (s *LevelStabilizer) LastLiveAt(id string) time.Time {
	if s == nil || id == "" {
		return time.Time{}
	}
	if e, ok := s.entries[id]; ok {
		return e.lastLiveAt
	}
	return time.Time{}
}

// SeedDischargingBaseline seeds a pre-charge discharging baseline for id when it has
// no live entry yet (for example, after restart or when a mouse swaps from a 2.4 GHz
// dongle PID to a wired USB cable PID right as charging begins).
func (s *LevelStabilizer) SeedDischargingBaseline(id string, level int, at time.Time) {
	if s == nil || id == "" || level <= 0 || level > 100 || at.IsZero() {
		return
	}
	if s.entries == nil {
		s.entries = make(map[string]*stabilizerEntry)
	}
	if e, ok := s.entries[id]; ok && e.displayed >= 0 {
		return
	}
	s.entries[id] = &stabilizerEntry{
		displayed:     level,
		lastLiveAt:    at,
		lastState:     StateDischarging,
		lastLiveState: StateDischarging,
	}
}

// MarkPeerCharged informs id's entry that a linked/same-VID peer just finished charging
// at timestamp at, so id's next discharging reading accepts the new resting OCV promptly.
func (s *LevelStabilizer) MarkPeerCharged(id string, level int, at time.Time) {
	if s == nil || id == "" || at.IsZero() {
		return
	}
	e, ok := s.entries[id]
	if !ok || !at.After(e.lastLiveAt) {
		return
	}
	if level > 0 && level <= 100 {
		e.displayed = level
	}
	e.lastLiveAt = at
	e.lastState = StateCharging
	e.lastLiveState = StateCharging
	e.clearPending()
	e.clearCharging()
}

// RecentPeerEntry finds the freshest inactive peer entry matching prefix (excluding excludeID)
// whose last live state was either charging/full (wantCharging=true) or discharging (wantCharging=false).
// If allowPeer is non-nil, only peer IDs for which allowPeer(id) returns true are considered.
func (s *LevelStabilizer) RecentPeerEntry(prefix, excludeID string, liveNow map[string]bool, wantCharging bool, now time.Time, maxAge time.Duration, allowPeer func(string) bool) (int, time.Time, bool) {
	if s == nil || prefix == "" {
		return -1, time.Time{}, false
	}
	bestLvl := -1
	var bestAt time.Time
	for id, e := range s.entries {
		if id == excludeID || !strings.HasPrefix(id, prefix) || liveNow[id] {
			continue
		}
		if allowPeer != nil && !allowPeer(id) {
			continue
		}
		if e == nil || e.displayed <= 0 || e.lastLiveAt.IsZero() {
			continue
		}
		age := now.Sub(e.lastLiveAt)
		if age < 0 || age > maxAge {
			continue
		}
		isChg := e.lastLiveState == StateCharging || e.lastLiveState == StateFull
		if wantCharging != isChg {
			continue
		}
		if bestAt.IsZero() || e.lastLiveAt.After(bestAt) {
			bestLvl = e.displayed
			bestAt = e.lastLiveAt
		}
	}
	if bestLvl <= 0 {
		return -1, time.Time{}, false
	}
	return bestLvl, bestAt, true
}

// Stabilize filters a raw battery reading for a canonical device ID and returns the
// stabilized percentage to display and record.
func (s *LevelStabilizer) Stabilize(id string, raw int, state ChargeState, now time.Time) int {
	if s == nil || id == "" {
		return raw
	}
	if s.entries == nil {
		s.entries = make(map[string]*stabilizerEntry)
	}
	e, ok := s.entries[id]
	if !ok {
		e = &stabilizerEntry{displayed: -1}
		s.entries[id] = e
	}

	// Non-live reading (sleeping / offline / unknown): preserve lastLiveAt and lastLiveState
	// so wall-clock offline duration and pre-sleep charge state are measured accurately.
	if raw < 0 || raw > 100 {
		e.clearPending()
		e.lastState = state
		return raw
	}

	// Charging or Full: compensate for sudden ADC voltage jumps when plugging in a charger.
	if state == StateCharging || state == StateFull {
		return s.stabilizeCharging(e, raw, state, now)
	}

	// Transitioning from charging/full back to discharging: charger voltage IR-drop is gone,
	// so accept a valid (>0) resting OCV reading promptly instead of clamping it.
	wasCharging := e.lastLiveState == StateCharging || e.lastLiveState == StateFull
	e.clearCharging()
	if wasCharging && state == StateDischarging && raw > 0 {
		e.displayed = raw
		e.lastLiveAt = now
		e.lastState = state
		e.lastLiveState = state
		e.clearPending()
		return raw
	}

	// First live reading in this session, or non-discharging state: accept immediately,
	// flooring 0% to 1% for active responding devices.
	if e.displayed < 0 || state != StateDischarging {
		val := raw
		if val == 0 {
			if state == StateSleeping || state == StateOffline {
				// Never overwrite a valid cached reading with 0% when sleeping/offline.
				e.clearPending()
				e.lastState = state
				return -1
			}
			val = minActiveBatteryLevel
		}
		e.displayed = val
		e.lastLiveAt = now
		e.lastState = state
		e.lastLiveState = state
		e.clearPending()
		return val
	}

	gap := now.Sub(e.lastLiveAt)
	if gap < 0 {
		gap = 0
	}
	e.lastLiveAt = now
	e.lastState = state
	e.lastLiveState = state

	// Steady reading: clear any pending transition.
	if raw == e.displayed || (raw == 0 && e.displayed == minActiveBatteryLevel) {
		e.clearPending()
		return e.displayed
	}

	// Downward reading during discharge: debounce brief voltage sags under load.
	if raw < e.displayed {
		target := raw
		if target < minActiveBatteryLevel {
			target = minActiveBatteryLevel
		}
		drop := e.displayed - raw

		// Real non-zero drops accept immediately on large gap, large drop, or emergency <=5%.
		// Suspicious raw == 0 readings ALWAYS require sustained confirmation so a single
		// uninitialized/waking packet cannot slam a working device down to 1%/0%.
		if raw > 0 && (gap >= downImmediateGap || drop > downImmediateDrop || raw <= downEmergencyLevel) {
			e.displayed = target
			e.clearPending()
			return e.displayed
		}

		if e.pendingDir != -1 {
			e.pendingDir = -1
			e.pendingLevel = target
			e.pendingCount = 1
			e.pendingSince = now
			e.pendingLongGap = false
		} else {
			e.pendingCount++
			e.pendingLevel = target
		}

		elapsed := now.Sub(e.pendingSince)
		confirmed := (e.pendingCount >= downDebounceMinCount && elapsed >= downDebounceMinDur) ||
			(e.pendingCount >= downSlowPollMinCount && elapsed >= downSlowPollMinDur)
		if confirmed {
			e.displayed = target
			e.clearPending()
		}
		return e.displayed
	}

	// Upward reading while still reporting StateDischarging.
	rise := raw - e.displayed

	// Large unmistakable recharge jump (e.g., +15% or more from wall charger / unlinked cable).
	if rise >= upLargeJumpDelta {
		if gap >= upLargeJumpGap {
			e.displayed = raw
			e.clearPending()
			return e.displayed
		}
		if e.pendingDir != 2 {
			e.pendingDir = 2
			e.pendingLevel = raw
			e.pendingCount = 1
			e.pendingSince = now
			e.pendingLongGap = false
		} else {
			e.pendingCount++
			e.pendingLevel = raw
		}
		if e.pendingCount >= upLargeJumpMinCount {
			e.displayed = raw
			e.clearPending()
		}
		return e.displayed
	}

	// Moderate upward bounce (+1%..+14%): clamp voltage recovery during discharge unless
	// either (a) device was offline >=30m and holds >=+10% steadily for 2m, or
	// (b) reading stays uninterruptedly above displayed for >=20m.
	if e.pendingDir != 1 {
		e.pendingDir = 1
		e.pendingLevel = raw
		e.pendingCount = 1
		e.pendingSince = now
		e.pendingLongGap = gap >= upLongOfflineGap && rise >= upLongOfflineDelta
	} else {
		e.pendingCount++
		e.pendingLevel = raw
		if rise < upLongOfflineDelta {
			e.pendingLongGap = false
		}
	}

	elapsed := now.Sub(e.pendingSince)
	if (e.pendingLongGap && e.pendingCount >= upLongOfflineCount && elapsed >= upLongOfflineHold) ||
		(e.pendingCount >= upSustainedMinCount && elapsed >= upSustainedHold) {
		e.displayed = raw
		e.clearPending()
	}
	return e.displayed
}

func (s *LevelStabilizer) stabilizeCharging(e *stabilizerEntry, raw int, state ChargeState, now time.Time) int {
	e.clearPending()

	// Guard against 0% reported while charging (common sentinel for unknown % on cable).
	if raw == 0 {
		if e.displayed > 0 {
			e.lastLiveAt = now
			e.lastState = state
			e.lastLiveState = state
			return e.displayed
		}
		raw = minActiveBatteryLevel
	}

	gap := time.Duration(0)
	if !e.lastLiveAt.IsZero() {
		gap = now.Sub(e.lastLiveAt)
		if gap < 0 {
			gap = 0
		}
	}

	// Detect an implausible instant jump when transitioning from discharging into charging
	// (caused by charger current pushing Li-Po terminal voltage up by ~200-350 mV).
	enteringCharge := !e.chargeActive && e.displayed > 0 && e.displayed < 95 &&
		e.lastLiveState != StateCharging && e.lastLiveState != StateFull
	if enteringCharge {
		rise := raw - e.displayed
		maxPlausible := chargeJumpBaseMargin + int(gap.Minutes()*chargeJumpRatePerMin)
		if rise > maxPlausible {
			e.chargeActive = true
			e.chargeStartedAt = now
			e.chargeBase = e.displayed
			e.chargeRawStart = raw
			e.chargeFullSince = time.Time{}
		}
	}

	e.lastLiveAt = now
	e.lastState = state
	e.lastLiveState = state

	if !e.chargeActive {
		// No voltage-jump compensation active: trust hardware promptly while staying
		// monotonic against brief downward flickers during continuous charging.
		if state == StateCharging && e.displayed > 0 && raw < e.displayed && e.displayed-raw <= 10 && gap < 5*time.Minute {
			return e.displayed
		}
		e.displayed = raw
		return e.displayed
	}

	elapsed := now.Sub(e.chargeStartedAt)
	if elapsed < 0 {
		elapsed = 0
	}

	// During the first ~2 minutes after plug-in, CC charger current and cell polarization
	// finish ramping up (e.g. 55% -> 60% in 45s). Track that peak as the compensated baseline.
	if elapsed <= chargeRampWindow && raw > e.chargeRawStart {
		e.chargeRawStart = raw
	}

	if state == StateFull {
		if e.chargeFullSince.IsZero() {
			e.chargeFullSince = now
		}
	} else {
		e.chargeFullSince = time.Time{}
	}

	maxByTime := e.chargeBase + int(elapsed.Minutes()*chargeDisplayMaxRatePerMin)
	if maxByTime > 100 {
		maxByTime = 100
	}

	fullConfirmedByHold := state == StateFull && !e.chargeFullSince.IsZero() && now.Sub(e.chargeFullSince) >= chargeFullFallbackHold

	var mapped int
	if e.chargeRawStart >= chargePeggedRawThreshold {
		// Hardware ADC pegged near/at 100% immediately on plug-in; hold at pre-charge
		// baseline until charging has plausibly completed and StateFull is confirmed.
		if state == StateFull && (maxByTime >= 100 || fullConfirmedByHold) {
			mapped = 100
		} else {
			mapped = e.chargeBase
		}
	} else if raw <= e.chargeRawStart {
		mapped = e.chargeBase
	} else if raw >= 100 {
		mapped = 100
	} else {
		mapped = e.chargeBase + ((raw - e.chargeRawStart) * (100 - e.chargeBase)) / (100 - e.chargeRawStart)
	}

	candidate := mapped
	if candidate > maxByTime && !fullConfirmedByHold {
		candidate = maxByTime
	}
	if state == StateCharging && candidate >= 100 {
		candidate = 99
	}

	if candidate > e.displayed {
		e.displayed = candidate
	}
	if e.displayed >= 100 && state == StateFull {
		e.displayed = 100
		e.chargeActive = false
	}
	return e.displayed
}

func (e *stabilizerEntry) clearPending() {
	e.pendingDir = 0
	e.pendingLevel = -1
	e.pendingCount = 0
	e.pendingSince = time.Time{}
	e.pendingLongGap = false
}

func (e *stabilizerEntry) clearCharging() {
	e.chargeActive = false
	e.chargeStartedAt = time.Time{}
	e.chargeBase = 0
	e.chargeRawStart = 0
	e.chargeFullSince = time.Time{}
}
