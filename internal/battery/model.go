package battery

import (
	"fmt"
	"time"
)

type DeviceType string

const (
	TypeMouse    DeviceType = "mouse"
	TypeHeadset  DeviceType = "headset"
	TypeKeyboard DeviceType = "keyboard"
	TypeGamepad  DeviceType = "gamepad"
	TypeOther    DeviceType = "other"
)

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
	Level         int          `json:"level"`                 // 0..100, or -1 if unknown
	LastKnown     int          `json:"last_known"`            // cached 0..100 when sleeping/offline, -1 if never seen
	EstMinutes    int          `json:"est_minutes,omitempty"` // estimated remaining runtime in minutes, <=0 if unavailable
	LastChargedAt time.Time    `json:"last_charged_at,omitempty"`
	ConfirmedAt   time.Time    `json:"confirmed_at,omitempty"` // last confirmed live reading timestamp
	SubBatteries  []SubBattery `json:"sub_batteries,omitempty"`
	State         ChargeState  `json:"state"`
	VoltageMV     uint16       `json:"voltage_mv,omitempty"`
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

// StatusLabel returns a concise Portuguese status label for the UI.
func (d DeviceBattery) StatusLabel() string {
	switch d.State {
	case StateCharging:
		return "Carregando"
	case StateFull:
		return "Carga completa"
	case StateDischarging:
		if d.VoltageMV > 0 {
			return fmt.Sprintf("Em uso • %.2f V", float64(d.VoltageMV)/1000.0)
		}
		return "Em uso"
	case StateSleeping:
		if d.LastKnown >= 0 {
			return "Em espera (última leitura)"
		}
		return "Em espera"
	case StateOffline:
		if d.LastKnown >= 0 {
			return "Desconectado (última leitura)"
		}
		return "Desligado / Em espera"
	default:
		if d.Note != "" {
			return d.Note
		}
		return "Dongle detectado"
	}
}
