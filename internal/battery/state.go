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
	Name            string     `json:"name,omitempty"`
	Type            DeviceType `json:"type,omitempty"`
	Connection      string     `json:"connection,omitempty"`
	LastKnown       int        `json:"last_known"`
	LastSeenAt      time.Time  `json:"last_seen_at"`
	LastActiveAt    time.Time  `json:"last_active_at,omitempty"`
	LastChargedAt   time.Time  `json:"last_charged_at,omitempty"`
	CycleFromCharge bool       `json:"cycle_from_charge,omitempty"`
	DrainPctPerHr   float64    `json:"drain_pct_per_hr,omitempty"` // EWMA %/hour discharge rate
	DischargeTrace  []Sample   `json:"trace,omitempty"`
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
		for _, rec := range loaded.Devices {
			if rec != nil && len(rec.DischargeTrace) > 1 {
				rec.DischargeTrace = sanitizeDischargeTrace(rec.DischargeTrace)
			}
		}
		sf.Devices = loaded.Devices
	}
	return sf
}

// sanitizeDischargeTrace cleans legacy persisted traces on load by trimming samples prior
// to an undetected offline recharge jump and collapsing brief oscillation spikes/duplicates.
func sanitizeDischargeTrace(in []Sample) []Sample {
	if len(in) <= 1 {
		return in
	}
	resetIdx := 0
	minSoFar := in[0].Level
	for i := 1; i < len(in); i++ {
		lvl := in[i].Level
		if lvl >= in[i-1].Level+15 || lvl >= minSoFar+20 {
			resetIdx = i
			minSoFar = lvl
		} else if lvl < minSoFar {
			minSoFar = lvl
		}
	}
	trimmed := in[resetIdx:]
	if len(trimmed) <= 1 {
		return cloneSamples(trimmed)
	}

	out := make([]Sample, 0, len(trimmed))
	for _, sm := range trimmed {
		n := len(out)
		if n >= 2 && out[n-2].Level == sm.Level && sm.Time.Sub(out[n-1].Time) < 2*time.Minute {
			out = out[:n-1]
			n = len(out)
		}
		if n >= 1 && out[n-1].Level == sm.Level && sm.Time.Sub(out[n-1].Time) < 5*time.Minute {
			continue
		}
		out = append(out, sm)
	}
	return out
}

func marshalStateFile(sf *StateFile) ([]byte, error) {
	if sf == nil {
		return nil, nil
	}
	return json.MarshalIndent(sf, "", "  ")
}

func writeStateFileAtomic(dir string, data []byte) error {
	if dir == "" || len(data) == 0 {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "state.json.tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	dst := filepath.Join(dir, "state.json")
	var renameErr error
	for i := 0; i < 4; i++ {
		renameErr = os.Rename(tmp, dst)
		if renameErr == nil {
			return nil
		}
		time.Sleep(15 * time.Millisecond)
	}
	_ = os.Remove(tmp)
	return renameErr
}

func saveStateFile(dir string, sf *StateFile) {
	if dir == "" || sf == nil {
		return
	}
	data, err := marshalStateFile(sf)
	if err != nil {
		return
	}
	_ = writeStateFileAtomic(dir, data)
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

// recordMeta persists a device's last seen name, type, and connection so hidden or offline
// devices can still be displayed cleanly in the Hidden Devices management screen.
func (sf *StateFile) recordMeta(id, name string, typ DeviceType, conn string) bool {
	if sf == nil || id == "" {
		return false
	}
	rec, ok := sf.Devices[id]
	if !ok {
		rec = &PersistedDevice{LastKnown: -1}
		sf.Devices[id] = rec
	}
	dirty := false
	if name != "" && rec.Name != name {
		rec.Name = name
		dirty = true
	}
	if typ != "" && rec.Type != typ {
		rec.Type = typ
		dirty = true
	}
	if conn != "" && rec.Connection != conn {
		rec.Connection = conn
		dirty = true
	}
	return dirty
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

	// Detect genuine charging or full charge reported by hardware
	if state == StateCharging || state == StateFull {
		if rec.LastChargedAt.IsZero() || now.Sub(rec.LastChargedAt) >= 5*time.Minute {
			rec.LastChargedAt = now
			dirty = true
		}
		if !rec.CycleFromCharge {
			rec.CycleFromCharge = true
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

	// Minimum level seen in current discharge trace (or previous reading) to distinguish real
	// offline recharges (+15% single jump or +20% above cycle low) from coarse 5-10% voltage
	// bounces (e.g., 30% -> 20% -> 30%).
	prevMinLevel := prevKnown
	for _, sm := range rec.DischargeTrace {
		if prevMinLevel < 0 || sm.Level < prevMinLevel {
			prevMinLevel = sm.Level
		}
	}

	rechargedOffline := (prevKnown >= 0 && level >= prevKnown+15) ||
		(prevMinLevel >= 0 && level >= prevMinLevel+20)
	if rechargedOffline {
		rec.LastChargedAt = now
		rec.CycleFromCharge = true
		rec.DischargeTrace = []Sample{{Time: now, Level: level}}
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

	// Record discharge curve samples:
	// - Always capture level changes (collapsing brief <2m back-and-forth spikes)
	// - Also capture periodic samples every 10 minutes so steady coarse-step devices still show a timeline
	if len(rec.DischargeTrace) == 0 {
		rec.DischargeTrace = []Sample{{Time: now, Level: level}}
		dirty = true
	} else if !rechargedOffline {
		last := rec.DischargeTrace[len(rec.DischargeTrace)-1]
		shouldAppend := false
		if level != last.Level {
			// Collapse rapid back-and-forth oscillation spikes (< 2 min) instead of leaving
			// duplicate consecutive samples that evict hours of real discharge history.
			if len(rec.DischargeTrace) >= 2 && now.Sub(last.Time) < 2*time.Minute && rec.DischargeTrace[len(rec.DischargeTrace)-2].Level == level {
				rec.DischargeTrace = rec.DischargeTrace[:len(rec.DischargeTrace)-1]
				dirty = true
			} else {
				shouldAppend = true
			}
		} else if now.Sub(last.Time) >= 10*time.Minute {
			shouldAppend = true
		}

		if shouldAppend {
			rec.DischargeTrace = append(rec.DischargeTrace, Sample{Time: now, Level: level})
			if len(rec.DischargeTrace) > 48 {
				rec.DischargeTrace = rec.DischargeTrace[len(rec.DischargeTrace)-48:]
			}
			dirty = true
		}

		// Only update DrainPctPerHr when reaching a new cycle low (never spam EWMA every 15s at flat level).
		// To avoid fencepost errors on partial cycles or coarse 10%-step devices:
		// - If cycle started from an observed charge (CycleFromCharge): require >=15% drop and >=2h elapsed.
		// - If tracking began mid-cycle: measure from the FIRST confirmed downward boundary crossing
		//   to a subsequent lower boundary crossing (>=10% drop after anchor and >=2h between crossings).
		if prevMinLevel >= 0 && level < prevMinLevel {
			first := rec.DischargeTrace[0]
			var anchor Sample
			hasAnchor := false
			minDrop := 15.0

			if rec.CycleFromCharge {
				anchor = first
				hasAnchor = true
				minDrop = 15.0
			} else {
				// Find first sample strictly below initial level (confirmed boundary crossing)
				for _, sm := range rec.DischargeTrace[1:] {
					if sm.Level < first.Level {
						anchor = sm
						hasAnchor = true
						minDrop = 10.0
						break
					}
				}
			}

			if hasAnchor && level < anchor.Level {
				drop := float64(anchor.Level - level)
				hrs := now.Sub(anchor.Time).Hours()
				if drop >= minDrop && hrs >= 2.0 && hrs <= 72.0 {
					instRate := drop / hrs
					if instRate >= 0.15 && instRate <= 25.0 {
						if rec.DrainPctPerHr <= 0 {
							rec.DrainPctPerHr = instRate
						} else {
							rec.DrainPctPerHr = rec.DrainPctPerHr*0.65 + instRate*0.35
						}
						dirty = true
					}
				}
			}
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
