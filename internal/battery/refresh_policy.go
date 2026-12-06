package battery

import "time"

// RefreshMode describes why a short burst of follow-up polls was triggered.
type RefreshMode int

const (
	RefreshIdle RefreshMode = iota
	RefreshStartup
	RefreshResume
	RefreshArrival
)

var (
	startupBurstDelays = []time.Duration{3 * time.Second, 7 * time.Second, 15 * time.Second}
	followUpDelays     = []time.Duration{3 * time.Second, 5 * time.Second, 10 * time.Second, 15 * time.Second}
)

// RefreshPolicy coordinates short, staggered re-polls after startup, system resume,
// or hardware arrival so wireless receivers have time to re-establish links.
type RefreshPolicy struct {
	mode        RefreshMode
	step        int
	awakeBefore map[string]bool
	readyBefore map[string]bool
}

// StartBurst begins a new follow-up burst using the current device snapshot as baseline.
func (p *RefreshPolicy) StartBurst(mode RefreshMode, current []DeviceBattery) {
	p.mode = mode
	p.step = 0
	p.awakeBefore = make(map[string]bool)
	p.readyBefore = make(map[string]bool)
	for _, d := range current {
		if d.Level >= 0 {
			p.readyBefore[d.ID] = true
		}
		if d.State == StateDischarging || d.State == StateCharging || d.State == StateFull {
			p.awakeBefore[d.ID] = true
		}
	}
}

// NextDelay evaluates the latest scan results and returns the delay until the next
// burst poll, or 0 if normal polling cadence should resume.
func (p *RefreshPolicy) NextDelay(results []DeviceBattery) time.Duration {
	if p.mode == RefreshIdle {
		return 0
	}

	var schedule []time.Duration
	switch p.mode {
	case RefreshStartup:
		schedule = startupBurstDelays
	case RefreshResume, RefreshArrival:
		schedule = followUpDelays
	default:
		p.mode = RefreshIdle
		return 0
	}

	if p.step >= len(schedule) {
		p.mode = RefreshIdle
		return 0
	}

	// Early exit when all expected devices have settled (startup always runs full schedule
	// because dongles may enumerate after the first poll).
	if p.mode == RefreshResume && p.resumeSettled(results) {
		p.mode = RefreshIdle
		return 0
	}
	if p.mode == RefreshArrival && p.arrivalSettled(results) {
		p.mode = RefreshIdle
		return 0
	}

	delay := schedule[p.step]
	p.step++
	return delay
}

func hasPendingDevice(results []DeviceBattery) bool {
	for _, d := range results {
		if d.Level < 0 && d.State == StateUnknown {
			return true
		}
	}
	return false
}

func (p *RefreshPolicy) resumeSettled(results []DeviceBattery) bool {
	if hasPendingDevice(results) {
		return false
	}
	seen := make(map[string]bool, len(results))
	for _, d := range results {
		if d.Level >= 0 || d.State == StateSleeping {
			seen[d.ID] = true
		}
	}
	for id := range p.awakeBefore {
		if !seen[id] {
			return false
		}
	}
	return len(p.awakeBefore) > 0
}

func (p *RefreshPolicy) arrivalSettled(results []DeviceBattery) bool {
	if hasPendingDevice(results) {
		return false
	}
	for _, d := range results {
		if d.Level >= 0 && !p.readyBefore[d.ID] {
			return true
		}
	}
	return false
}
