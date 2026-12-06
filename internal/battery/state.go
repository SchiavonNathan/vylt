package battery

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"vylt/internal/i18n"
)

type Sample struct {
	Time  time.Time `json:"t"`
	Level int       `json:"l"`
}

type PersistedDevice struct {
	LastKnown      int       `json:"last_known"`
	LastSeenAt     time.Time `json:"last_seen_at"`
	LastActiveAt   time.Time `json:"last_active_at,omitempty"`
	LastChargedAt  time.Time `json:"last_charged_at,omitempty"`
	DrainPctPerHr  float64   `json:"drain_pct_per_hr,omitempty"` // EWMA %/hour discharge rate
	DischargeTrace []Sample  `json:"trace,omitempty"`
}

type StateFile struct {
	Devices map[string]*PersistedDevice `json:"devices"`
}

func loadStateFile(dir string) *StateFile {
	sf := &StateFile{Devices: make(map[string]*PersistedDevice)}
	p := filepath.Join(dir, "state.json")
	data, err := os.ReadFile(p)
	if err != nil {
		return sf
	}
	var loaded StateFile
	if json.Unmarshal(data, &loaded) == nil && loaded.Devices != nil {
		sf.Devices = loaded.Devices
	}
	return sf
}

func saveStateFile(dir string, sf *StateFile) {
	if dir == "" || sf == nil {
		return
	}
	data, err := json.MarshalIndent(sf, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, "state.json"), data, 0o644)
}

type sampleResult struct {
	LastKnown      int
	EstMinutes     int
	DrainPctPerHr  float64
	DischargeTrace []Sample
	LastChargedAt  time.Time
	LastActiveAt   time.Time
	Dirty          bool
}

func cloneSamples(in []Sample) []Sample {
	if len(in) == 0 {
		return nil
	}
	cp := make([]Sample, len(in))
	copy(cp, in)
	return cp
}

// recordSample updates persistent battery cache, last charge timestamp, active timestamp, and EWMA discharge ETA.
func (sf *StateFile) recordSample(id string, level int, state ChargeState, now time.Time) sampleResult {
	rec, ok := sf.Devices[id]
	if !ok {
		rec = &PersistedDevice{LastKnown: -1}
		sf.Devices[id] = rec
	}

	if level < 0 {
		return sampleResult{
			LastKnown:      rec.LastKnown,
			EstMinutes:     estimateRemainingMinutes(rec.LastKnown, rec.DrainPctPerHr),
			DrainPctPerHr:  rec.DrainPctPerHr,
			DischargeTrace: cloneSamples(rec.DischargeTrace),
			LastChargedAt:  rec.LastChargedAt,
			LastActiveAt:   rec.LastActiveAt,
			Dirty:          false,
		}
	}

	dirty := false
	prevKnown := rec.LastKnown
	if rec.LastKnown != level {
		dirty = true
	}
	rec.LastKnown = level
	rec.LastSeenAt = now
	// Track live activity (avoid saving disk every 15s unless active timestamp drifted > 2 min)
	if rec.LastActiveAt.IsZero() || now.Sub(rec.LastActiveAt) >= 2*time.Minute {
		rec.LastActiveAt = now
		dirty = true
	}

	// Detect charging or significant offline recharge jump (+8% or higher)
	if state == StateCharging || state == StateFull {
		if rec.LastChargedAt.IsZero() || now.Sub(rec.LastChargedAt) >= 5*time.Minute {
			rec.LastChargedAt = now
			dirty = true
		}
		if len(rec.DischargeTrace) > 0 {
			rec.DischargeTrace = nil
			dirty = true
		}
		return sampleResult{
			LastKnown:      rec.LastKnown,
			EstMinutes:     -1,
			DrainPctPerHr:  rec.DrainPctPerHr,
			DischargeTrace: nil,
			LastChargedAt:  rec.LastChargedAt,
			LastActiveAt:   rec.LastActiveAt,
			Dirty:          dirty,
		}
	}

	if prevKnown >= 0 && level >= prevKnown+8 {
		// Device came back with significantly more charge than before -> was recharged offline
		rec.LastChargedAt = now
		dirty = true
	}

	if state != StateDischarging {
		return sampleResult{
			LastKnown:      rec.LastKnown,
			EstMinutes:     estimateRemainingMinutes(level, rec.DrainPctPerHr),
			DrainPctPerHr:  rec.DrainPctPerHr,
			DischargeTrace: cloneSamples(rec.DischargeTrace),
			LastChargedAt:  rec.LastChargedAt,
			LastActiveAt:   rec.LastActiveAt,
			Dirty:          dirty,
		}
	}

	// Append sample when percentage drops (or restart trace if level jumped upward)
	if len(rec.DischargeTrace) == 0 {
		rec.DischargeTrace = []Sample{{Time: now, Level: level}}
		dirty = true
	} else {
		last := rec.DischargeTrace[len(rec.DischargeTrace)-1]
		if level > last.Level+2 {
			rec.DischargeTrace = []Sample{{Time: now, Level: level}}
			dirty = true
		} else if level < last.Level {
			rec.DischargeTrace = append(rec.DischargeTrace, Sample{Time: now, Level: level})
			if len(rec.DischargeTrace) > 24 {
				rec.DischargeTrace = rec.DischargeTrace[len(rec.DischargeTrace)-24:]
			}
			first := rec.DischargeTrace[0]
			drop := float64(first.Level - level)
			hrs := now.Sub(first.Time).Hours()
			if drop >= 2.0 && hrs >= (8.0/60.0) && hrs <= 72.0 {
				instRate := drop / hrs
				if instRate >= 0.2 && instRate <= 50.0 {
					if rec.DrainPctPerHr <= 0 {
						rec.DrainPctPerHr = instRate
					} else {
						rec.DrainPctPerHr = rec.DrainPctPerHr*0.65 + instRate*0.35
					}
				}
			}
			dirty = true
		}
	}

	return sampleResult{
		LastKnown:      rec.LastKnown,
		EstMinutes:     estimateRemainingMinutes(level, rec.DrainPctPerHr),
		DrainPctPerHr:  rec.DrainPctPerHr,
		DischargeTrace: cloneSamples(rec.DischargeTrace),
		LastChargedAt:  rec.LastChargedAt,
		LastActiveAt:   rec.LastActiveAt,
		Dirty:          dirty,
	}
}

func estimateRemainingMinutes(level int, drainPctPerHr float64) int {
	if level <= 0 || drainPctPerHr <= 0.15 {
		return -1
	}
	hours := float64(level) / drainPctPerHr
	if hours > 400 {
		return -1
	}
	return int(math.Round(hours * 60.0))
}

// FormatSinceCharge returns a localized concise label like "carga há 3d" or "charged 3d ago".
func FormatSinceCharge(lastCharged time.Time, now time.Time) string {
	if lastCharged.IsZero() {
		return ""
	}
	d := now.Sub(lastCharged)
	if d < 0 {
		return ""
	}
	tr := i18n.T()
	if d < time.Hour {
		mins := int(d.Minutes())
		if mins < 5 {
			return tr.ChargedNow
		}
		return fmt.Sprintf(tr.ChargedMin, mins)
	}
	if d < 24*time.Hour {
		return fmt.Sprintf(tr.ChargedHr, int(d.Hours()))
	}
	days := int(d.Hours() / 24)
	return fmt.Sprintf(tr.ChargedDay, days)
}
