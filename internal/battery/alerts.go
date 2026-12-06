package battery

// AlertTier classifies the severity of a low-battery notification.
type AlertTier int

const (
	TierNone      AlertTier = iota
	TierLow                 // Configured threshold (e.g., 20%)
	TierCritical            // <= 10%
	TierEmergency           // <= 5%
)

const (
	criticalPercent  = 10
	emergencyPercent = 5
	hysteresisMargin = 10
)

// AlertLatch tracks which low-battery tiers have already fired during the current discharge cycle.
type AlertLatch struct {
	Low       bool
	Critical  bool
	Emergency bool
}

// EvaluateLowAlert evaluates tiered low-battery alerts with hysteresis.
// Threshold < 0 disables alerts for the device.
// Transient missing/sleeping readings do not clear the latch, preventing alert spam.
func EvaluateLowAlert(dev DeviceBattery, threshold int, latch *AlertLatch) AlertTier {
	if latch == nil {
		return TierNone
	}
	if threshold < 0 {
		*latch = AlertLatch{}
		return TierNone
	}
	if dev.State == StateCharging || dev.State == StateFull {
		*latch = AlertLatch{}
		return TierNone
	}
	if dev.State != StateDischarging || dev.Level < 0 || dev.Level > 100 {
		return TierNone
	}
	if dev.Level > threshold+hysteresisMargin {
		*latch = AlertLatch{}
		return TierNone
	}

	if dev.Level <= emergencyPercent && !latch.Emergency {
		latch.Emergency = true
		latch.Critical = true
		latch.Low = true
		return TierEmergency
	}
	if threshold > criticalPercent && dev.Level <= criticalPercent && !latch.Critical {
		latch.Critical = true
		latch.Low = true
		return TierCritical
	}
	if dev.Level <= threshold && !latch.Low {
		latch.Low = true
		return TierLow
	}
	return TierNone
}
