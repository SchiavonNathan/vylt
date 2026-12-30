package battery

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// StatusSnapshot is the machine-readable schema exported by `--json` and `status.json`
// for external status bars (YASB, Rainmeter, GlazeWM/Komorebi) and scripts.
type StatusSnapshot struct {
	Version      string         `json:"version"`
	Source       string         `json:"source"`
	UpdatedAt    string         `json:"updated_at"`
	LowThreshold int            `json:"low_threshold"`
	Devices      []StatusDevice `json:"devices"`
}

type StatusDevice struct {
	ID            string       `json:"id"`
	Name          string       `json:"name"`
	Vendor        string       `json:"vendor,omitempty"`
	Type          DeviceType   `json:"type"`
	Connection    string       `json:"connection"`
	Protocol      string       `json:"protocol"`
	Level         int          `json:"level"`
	LastKnown     int          `json:"last_known"`
	State         ChargeState  `json:"state"`
	Charging      bool         `json:"charging"`
	VoltageMV     uint16       `json:"voltage_mv,omitempty"`
	DPI           uint16       `json:"dpi,omitempty"`
	PollingRateHz uint16       `json:"polling_rate_hz,omitempty"`
	SubBatteries  []SubBattery `json:"sub_batteries,omitempty"`
	Freshness     string       `json:"freshness"`
	LastChargedAt string       `json:"last_charged_at,omitempty"`
}

// BuildStatusSnapshot creates a stable JSON payload from the current device slice.
func BuildStatusSnapshot(devices []DeviceBattery, source string, lowThreshold int, pollSec int, now time.Time) StatusSnapshot {
	pollDur := time.Duration(pollSec) * time.Second
	if pollDur < 5*time.Second {
		pollDur = 15 * time.Second
	}
	out := StatusSnapshot{
		Version:      "1",
		Source:       source,
		UpdatedAt:    now.UTC().Format(time.RFC3339),
		LowThreshold: lowThreshold,
		Devices:      make([]StatusDevice, 0, len(devices)),
	}
	for _, d := range devices {
		sd := StatusDevice{
			ID:           d.ID,
			Name:         d.Name,
			Vendor:       d.Vendor,
			Type:         d.Type,
			Connection:   d.Connection,
			Protocol:     d.Protocol,
			Level:        d.Level,
			LastKnown:    d.LastKnown,
			State:        d.State,
			Charging:      d.State == StateCharging,
			VoltageMV:     d.VoltageMV,
			DPI:           d.DPI,
			PollingRateHz: d.PollingRateHz,
			SubBatteries:  d.SubBatteries,
			Freshness:    string(ClassifyFreshness(d.ConfirmedAt, now, pollDur)),
		}
		if !d.LastChargedAt.IsZero() {
			sd.LastChargedAt = d.LastChargedAt.UTC().Format(time.RFC3339)
		}
		out.Devices = append(out.Devices, sd)
	}
	return out
}

// StatusSnapshotPath returns %LocalAppData%\Vylt\status.json (or temp dir fallback).
func StatusSnapshotPath() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "Vylt", "status.json")
}

// WriteStatusSnapshotAtomic writes status.json atomically (temp file + rename).
func WriteStatusSnapshotAtomic(path string, snap StatusSnapshot) error {
	if path == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "status.json.tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	var renameErr error
	for i := 0; i < 5; i++ {
		renameErr = os.Rename(tmp, path)
		if renameErr == nil {
			return nil
		}
		time.Sleep(15 * time.Millisecond)
	}
	_ = os.Remove(tmp)
	return renameErr
}

// RemoveStatusSnapshot deletes status.json cleanly when Vylt exits.
func RemoveStatusSnapshot(path string) {
	if path != "" {
		_ = os.Remove(path)
		_ = os.Remove(path + ".tmp")
	}
}

// FormatOneLineText formats a compact single-line summary for `--text` (external status bars).
func FormatOneLineText(devices []DeviceBattery) string {
	var parts []string
	for _, d := range devices {
		lvl := d.EffectiveLevel()
		if lvl < 0 {
			continue
		}
		icon := "🔋"
		switch d.Type {
		case TypeMouse:
			icon = "🖱"
		case TypeHeadset, TypeEarbuds:
			icon = "🎧"
		case TypeKeyboard:
			icon = "⌨"
		case TypeGamepad:
			icon = "🎮"
		case TypeSpeaker:
			icon = "🔊"
		case TypeStylus:
			icon = "✏"
		case TypeLaptop:
			icon = "💻"
		}
		suffix := ""
		if d.State == StateCharging {
			suffix = "⚡"
		} else if d.State == StateFull {
			suffix = "✓"
		}
		parts = append(parts, fmt.Sprintf("%s %d%%%s", icon, lvl, suffix))
	}
	return strings.Join(parts, "  ")
}
