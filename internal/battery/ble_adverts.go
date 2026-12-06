package battery

import (
	"fmt"
	"sync"
	"time"

	"vylt/internal/i18n"
)

// BLEAdvertDevice stores battery telemetry decoded from passive BLE advertisements
// (Google Fast Pair 0xFE2C and Apple Continuity 0x004C) for TWS earbuds (Left / Right / Case).
type BLEAdvertDevice struct {
	ID           string
	Name         string
	Vendor       string
	Protocol     string
	Left         int // 0..100 or -1
	Right        int // 0..100 or -1
	Case         int // 0..100 or -1
	LeftChg      bool
	RightChg     bool
	CaseChg      bool
	LastHeardAt  time.Time
}

var bleAdvertCache = struct {
	mu      sync.RWMutex
	devices map[string]BLEAdvertDevice
}{
	devices: make(map[string]BLEAdvertDevice),
}

// ParseFastPairBatteryData decodes the public Google Fast Pair Battery Notification extension
// payload (Service Data UUID 0xFE2C, after service UUID).
// Spec: Account Key Filter / Battery TLV type 0x33 (show UI) or 0x34 (hide UI), 3 bytes:
// [Left, Right, Case] where bit 7 = charging flag and bits 0..6 = percentage (0..100, 127=unknown).
func ParseFastPairBatteryData(serviceData []byte) (left, right, casePct int, leftChg, rightChg, caseChg bool, ok bool) {
	left, right, casePct = -1, -1, -1
	if len(serviceData) < 5 {
		return
	}
	// Walk Fast Pair Account Key / Battery TLV fields (skip version/flags header byte 0)
	// Flags byte 0 bits 4..7 = version (0). Subsequent fields: high nibble = length, low nibble = type.
	// Battery field: length=3, type=3 (0x33) or type=4 (0x34).
	for i := 1; i+3 < len(serviceData); {
		hdr := serviceData[i]
		fLen := int((hdr >> 4) & 0x0F)
		fType := hdr & 0x0F
		i++
		if fLen == 0 || i+fLen > len(serviceData) {
			break
		}
		if (fType == 0x03 || fType == 0x04) && fLen == 3 {
			decodeByte := func(b byte) (int, bool) {
				chg := (b & 0x80) != 0
				val := int(b & 0x7F)
				if val > 100 {
					return -1, false
				}
				return val, chg
			}
			left, leftChg = decodeByte(serviceData[i])
			right, rightChg = decodeByte(serviceData[i+1])
			casePct, caseChg = decodeByte(serviceData[i+2])
			if left >= 0 || right >= 0 || casePct >= 0 {
				return left, right, casePct, leftChg, rightChg, caseChg, true
			}
		}
		i += fLen
	}
	return -1, -1, -1, false, false, false, false
}

// ParseAppleContinuityBattery decodes Apple Continuity Proximity Pairing BLE manufacturer data
// (Company ID 0x004C, message type 0x07, length >= 16) for AirPods & Beats earbuds.
func ParseAppleContinuityBattery(mfgData []byte) (modelName string, left, right, casePct int, leftChg, rightChg, caseChg bool, ok bool) {
	left, right, casePct = -1, -1, -1
	if len(mfgData) < 16 || mfgData[0] != 0x07 || mfgData[1] < 0x13 {
		return
	}
	modelID := uint16(mfgData[3])<<8 | uint16(mfgData[4])
	modelName = appleModelName(modelID)
	if modelName == "" {
		modelName = "AirPods"
	}

	statusByte := mfgData[5]
	flipped := (statusByte & 0x20) == 0

	decodeNibble := func(n byte) int {
		if n > 10 {
			return -1
		}
		return int(n) * 10
	}

	// Byte 6: upper nibble = bud B, lower nibble = bud A
	// Byte 7: upper nibble = charging flags (bit 0=A, bit 1=B, bit 2=Case), lower nibble = Case level
	nA := mfgData[6] & 0x0F
	nB := (mfgData[6] >> 4) & 0x0F
	nCase := mfgData[7] & 0x0F
	chgFlags := (mfgData[7] >> 4) & 0x0F

	lvlA := decodeNibble(nA)
	lvlB := decodeNibble(nB)
	chgA := (chgFlags & 0x01) != 0
	chgB := (chgFlags & 0x02) != 0
	casePct = decodeNibble(nCase)
	caseChg = (chgFlags & 0x04) != 0

	if flipped {
		left, leftChg = lvlB, chgB
		right, rightChg = lvlA, chgA
	} else {
		left, leftChg = lvlA, chgA
		right, rightChg = lvlB, chgB
	}

	if left < 0 && right < 0 && casePct < 0 {
		return "", -1, -1, -1, false, false, false, false
	}
	return modelName, left, right, casePct, leftChg, rightChg, caseChg, true
}

func appleModelName(id uint16) string {
	switch id {
	case 0x0220:
		return "AirPods (1st Gen)"
	case 0x0F20:
		return "AirPods (2nd Gen)"
	case 0x1320:
		return "AirPods (3rd Gen)"
	case 0x1920:
		return "AirPods (4th Gen)"
	case 0x1B20:
		return "AirPods (4th Gen ANC)"
	case 0x0E20:
		return "AirPods Pro"
	case 0x1420:
		return "AirPods Pro (2nd Gen)"
	case 0x2420:
		return "AirPods Pro (2nd Gen USB-C)"
	case 0x0A20:
		return "AirPods Max"
	case 0x1F20:
		return "AirPods Max (USB-C)"
	case 0x0B20:
		return "Powerbeats Pro"
	case 0x1120:
		return "Beats Studio Buds"
	case 0x1220:
		return "Beats Fit Pro"
	default:
		return ""
	}
}

// RecordBLEAdvert ingests a decoded passive BLE advertisement into the thread-safe cache.
func RecordBLEAdvert(dev BLEAdvertDevice) {
	if dev.ID == "" {
		return
	}
	if dev.LastHeardAt.IsZero() {
		dev.LastHeardAt = time.Now()
	}
	bleAdvertCache.mu.Lock()
	bleAdvertCache.devices[dev.ID] = dev
	bleAdvertCache.mu.Unlock()
}

// scanBLEAdvertDevices returns recently heard passive BLE TWS devices (within the last 5 minutes).
func scanBLEAdvertDevices(now time.Time) []DeviceBattery {
	bleAdvertCache.mu.RLock()
	defer bleAdvertCache.mu.RUnlock()

	tr := i18n.T()
	var out []DeviceBattery
	for _, adv := range bleAdvertCache.devices {
		if now.Sub(adv.LastHeardAt) > 5*time.Minute {
			continue
		}
		var subs []SubBattery
		minLvl := 101
		anyChg := false
		if adv.Left >= 0 {
			subs = append(subs, SubBattery{Label: tr.SubLeft, Level: adv.Left, Charging: adv.LeftChg})
			if adv.Left < minLvl {
				minLvl = adv.Left
			}
			if adv.LeftChg {
				anyChg = true
			}
		}
		if adv.Right >= 0 {
			subs = append(subs, SubBattery{Label: tr.SubRight, Level: adv.Right, Charging: adv.RightChg})
			if adv.Right < minLvl {
				minLvl = adv.Right
			}
			if adv.RightChg {
				anyChg = true
			}
		}
		if adv.Case >= 0 {
			subs = append(subs, SubBattery{Label: tr.SubCase, Level: adv.Case, Charging: adv.CaseChg})
			if minLvl > 100 {
				minLvl = adv.Case
			}
		}
		if minLvl > 100 {
			continue
		}
		state := StateDischarging
		if anyChg {
			if minLvl >= 100 {
				state = StateFull
			} else {
				state = StateCharging
			}
		}
		name := adv.Name
		if name == "" {
			name = "TWS Earbuds"
		}
		out = append(out, DeviceBattery{
			ID:           "bleadv:" + adv.ID,
			Name:         name,
			Vendor:       adv.Vendor,
			Type:         TypeEarbuds,
			Connection:   "Bluetooth LE",
			Protocol:     adv.Protocol,
			Level:        minLvl,
			LastKnown:    minLvl,
			ConfirmedAt:  adv.LastHeardAt,
			SubBatteries: subs,
			State:        state,
			LastUpdated:  now,
		})
	}
	return out
}

// FormatSubBatteries formats sub-battery cells cleanly for the flyout subtitle (e.g. "E 75% · D 80% · Estojo 95%").
func FormatSubBatteries(subs []SubBattery) string {
	if len(subs) == 0 {
		return ""
	}
	var out string
	for i, sb := range subs {
		if sb.Level < 0 {
			continue
		}
		if out != "" {
			out += " · "
		}
		part := fmt.Sprintf("%s %d%%", sb.Label, sb.Level)
		if sb.Charging {
			part += " ⚡"
		}
		out += part
		_ = i
	}
	return out
}
