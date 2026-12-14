package battery

import (
	"fmt"
	"time"

	"vylt/internal/i18n"
)

type DeviceType string

const (
	TypeMouse    DeviceType = "mouse"
	TypeHeadset  DeviceType = "headset"
	TypeEarbuds  DeviceType = "earbuds"
	TypeKeyboard DeviceType = "keyboard"
	TypeGamepad  DeviceType = "gamepad"
	TypeSpeaker  DeviceType = "speaker"
	TypeStylus   DeviceType = "stylus"
	TypeLaptop   DeviceType = "laptop"
	TypeOther    DeviceType = "other"
)

// AllDeviceTypes returns the ordered list of selectable device icon categories.
func AllDeviceTypes() []DeviceType {
	return []DeviceType{
		TypeMouse,
		TypeHeadset,
		TypeEarbuds,
		TypeKeyboard,
		TypeGamepad,
		TypeSpeaker,
		TypeStylus,
		TypeLaptop,
		TypeOther,
	}
}

// ParseDeviceType validates a stored icon override string, returning "" if unknown.
func ParseDeviceType(s string) DeviceType {
	switch DeviceType(s) {
	case TypeMouse, TypeHeadset, TypeEarbuds, TypeKeyboard, TypeGamepad, TypeSpeaker, TypeStylus, TypeLaptop, TypeOther:
		return DeviceType(s)
	default:
		return ""
	}
}

type ChargeState string

const (
	StateDischarging ChargeState = "discharging"
	StateCharging    ChargeState = "charging"
	StateFull        ChargeState = "full"
	StateSleeping    ChargeState = "sleeping"
	StateOffline     ChargeState = "offline"
	StateUnknown     ChargeState = "unknown"
)

// SubBattery represents an individual battery cell (e.g., Left earbud, Right earbud, Charging case).
type SubBattery struct {
	Label    string `json:"label"`
	Level    int    `json:"level"` // 0..100, or -1 if unknown
	Charging bool   `json:"charging,omitempty"`
}

// DeviceBattery represents the live (or cached) battery status of a wireless peripheral.
type DeviceBattery struct {
	ID            string       `json:"id"`
	Name          string       `json:"name"`
	Vendor        string       `json:"vendor"`
	Type          DeviceType   `json:"type"`
	Connection    string       `json:"connection"`            // e.g., "2.4 GHz", "Bluetooth", "XInput"
	Level          int          `json:"level"`                 // 0..100, or -1 if unknown
	LastKnown      int          `json:"last_known"`            // cached 0..100 when sleeping/offline, -1 if never seen
	EstMinutes     int          `json:"est_minutes,omitempty"` // estimated remaining runtime in minutes, <=0 if unavailable
	DrainPctPerHr  float64      `json:"drain_pct_per_hr,omitempty"`
	DischargeTrace []Sample     `json:"discharge_trace,omitempty"`
	LinkedIDs      []string     `json:"linked_ids,omitempty"`
	LastChargedAt  time.Time    `json:"last_charged_at,omitempty"`
	ConfirmedAt   time.Time    `json:"confirmed_at,omitempty"` // last confirmed live reading timestamp
	SubBatteries  []SubBattery `json:"sub_batteries,omitempty"`
	State         ChargeState  `json:"state"`
	VoltageMV     uint16       `json:"voltage_mv,omitempty"`
	DPI           uint16       `json:"dpi,omitempty"`
	PollingRateHz uint16       `json:"polling_rate_hz,omitempty"`
	VID           uint16       `json:"vid,omitempty"`
	PID           uint16       `json:"pid,omitempty"`
	Protocol      string       `json:"protocol"`
	Note          string       `json:"note,omitempty"`
	LastUpdated   time.Time    `json:"last_updated"`
}

// EffectiveLevel returns the live level if available, or the last cached level.
func (d DeviceBattery) EffectiveLevel() int {
	if d.Level >= 0 {
		return d.Level
	}
	return d.LastKnown
}

// StatusLabel returns a concise localized status label for the UI and CLI.
func (d DeviceBattery) StatusLabel() string {
	tr := i18n.T()
	switch d.State {
	case StateCharging:
		return tr.Charging
	case StateFull:
		return tr.Full
	case StateDischarging:
		if d.VoltageMV > 0 {
			return fmt.Sprintf("%s • %.2f V", tr.InUse, float64(d.VoltageMV)/1000.0)
		}
		return tr.InUse
	case StateSleeping:
		if d.LastKnown >= 0 {
			return tr.StatusSleepingCached
		}
		return tr.InStandby
	case StateOffline:
		if d.LastKnown >= 0 {
			return tr.StatusOfflineCached
		}
		return tr.StatusOffOrStandby
	default:
		if d.Note != "" {
			return d.Note
		}
		return tr.StatusDongleDetected
	}
}
