package battery

import "time"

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

	// Upward hysteresis during StateDischarging clamps coarse-step voltage recovery
	// (+5% / +10%) while still letting genuine offline/wall-charger recharges through.
	upLargeJumpDelta     = 15
	upLargeJumpMinCount  = 2
	upLargeJumpGap       = 2 * time.Minute
	upLongOfflineGap     = 30 * time.Minute
	upLongOfflineDelta   = 10
	upLongOfflineCount   = 3
	upLongOfflineHold    = 2 * time.Minute
	upSustainedHold      = 20 * time.Minute
	upSustainedMinCount  = 3
)

type stabilizerEntry struct {
	displayed        int
	lastLiveAt       time.Time
	lastState        ChargeState
	pendingDir       int // -1 = downward, 1 = moderate upward, 2 = large upward
	pendingLevel     int
	pendingCount     int
	pendingSince     time.Time
	pendingLongGap   bool
}

// LevelStabilizer smooths noisy voltage-based battery percentage readings during active
// discharge while passing charging, full, and genuine offline recharge changes promptly.
type LevelStabilizer struct {
	entries map[string]*stabilizerEntry
}

func NewLevelStabilizer() *LevelStabilizer {
	return &LevelStabilizer{
		entries: make(map[string]*stabilizerEntry),
	}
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

	// Non-live reading (sleeping / offline / unknown): preserve lastLiveAt so wall-clock
	// offline duration is measured accurately when the device wakes up.
	if raw < 0 || raw > 100 {
		e.clearPending()
		e.lastState = state
		return raw
	}

	// Always trust hardware immediately when charging or full.
	if state == StateCharging || state == StateFull {
		e.displayed = raw
		e.lastLiveAt = now
		e.lastState = state
		e.clearPending()
		return raw
	}

	// First live reading in this session, or non-discharging state: accept immediately.
	if e.displayed < 0 || state != StateDischarging {
		e.displayed = raw
		e.lastLiveAt = now
		e.lastState = state
		e.clearPending()
		return raw
	}

	gap := now.Sub(e.lastLiveAt)
	if gap < 0 {
		gap = 0
	}
	e.lastLiveAt = now
	e.lastState = state

	// Steady reading: clear any pending transition.
	if raw == e.displayed {
		e.clearPending()
		return e.displayed
	}

	// Downward reading during discharge: debounce brief voltage sags under load.
	if raw < e.displayed {
		drop := e.displayed - raw
		if gap >= downImmediateGap || drop > downImmediateDrop || raw <= downEmergencyLevel {
			e.displayed = raw
			e.clearPending()
			return e.displayed
		}

		if e.pendingDir != -1 {
			e.pendingDir = -1
			e.pendingLevel = raw
			e.pendingCount = 1
			e.pendingSince = now
			e.pendingLongGap = false
		} else {
			e.pendingCount++
			e.pendingLevel = raw
		}

		elapsed := now.Sub(e.pendingSince)
		confirmed := (e.pendingCount >= downDebounceMinCount && elapsed >= downDebounceMinDur) ||
			(e.pendingCount >= downSlowPollMinCount && elapsed >= downSlowPollMinDur)
		if confirmed {
			e.displayed = raw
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

func (e *stabilizerEntry) clearPending() {
	e.pendingDir = 0
	e.pendingLevel = -1
	e.pendingCount = 0
	e.pendingSince = time.Time{}
	e.pendingLongGap = false
}
