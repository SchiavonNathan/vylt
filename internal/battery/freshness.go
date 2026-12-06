package battery

import "time"

// FreshnessState classifies the age of the last confirmed live battery reading.
type FreshnessState string

const (
	FreshnessUnknown FreshnessState = "unknown"
	FreshnessFresh   FreshnessState = "fresh"
	FreshnessDelayed FreshnessState = "delayed"
	FreshnessStale   FreshnessState = "stale"
)

const (
	minDelayedAge = 3 * time.Minute
	minStaleAge   = 10 * time.Minute
)

// ClassifyFreshness scales freshness thresholds with the configured poll interval
// so longer user-selected poll intervals never appear falsely stale.
func ClassifyFreshness(confirmedAt, now time.Time, pollInterval time.Duration) FreshnessState {
	if confirmedAt.IsZero() || now.Before(confirmedAt) {
		return FreshnessUnknown
	}
	age := now.Sub(confirmedAt)
	delayedAfter := 2 * pollInterval
	if delayedAfter < minDelayedAge {
		delayedAfter = minDelayedAge
	}
	staleAfter := 3 * pollInterval
	if staleAfter < minStaleAge {
		staleAfter = minStaleAge
	}
	if age >= staleAfter {
		return FreshnessStale
	}
	if age >= delayedAfter {
		return FreshnessDelayed
	}
	return FreshnessFresh
}
