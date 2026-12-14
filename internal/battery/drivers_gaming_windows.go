//go:build windows

package battery

import (
	"fmt"
	"strings"
	"time"

	"vylt/internal/hid"
)

// -----------------------------------------------------------------------------
// Logitech HID++ 2.0 enhancements: Device Name (0x0005) & Audio ADC Battery (0x1F20)
// -----------------------------------------------------------------------------

// hidppReadDeviceName queries HID++ 2.0 Feature 0x0005 (Device Name & Type) so receivers
// like Unifying / Bolt / Lightspeed display the real peripheral name (e.g. "PRO X SUPERLIGHT 2",
// "G733 Gaming Headset") instead of generic "USB Receiver #1".
func hidppReadDeviceName(dev *hid.Device, devIdx, swID byte) string {
	featIdx, _ := hidppFindFeature(dev, devIdx, swID, []uint16{0x0005})
	if featIdx == 0 {
		return ""
	}
	lenResp, ok := hidppRequest(dev, devIdx, featIdx, 0x00|swID, nil)
	if !ok || len(lenResp) < 5 {
		return ""
	}
	nameLen := int(lenResp[4])
	if nameLen <= 0 || nameLen > 64 {
		return ""
	}

	var buf []byte
	for offset := 0; offset < nameLen; offset += 16 {
		chunkResp, ok := hidppRequest(dev, devIdx, featIdx, 0x10|swID, []byte{byte(offset)})
		if !ok || len(chunkResp) < 5 {
			break
		}
		chunk := chunkResp[4:]
		rem := nameLen - len(buf)
		if len(chunk) > rem {
			chunk = chunk[:rem]
		}
		buf = append(buf, chunk...)
	}
	return strings.TrimRight(strings.TrimSpace(string(buf)), "\x00 ")
}

// parseLogitechADC1F20 decodes a HID++ 2.0 Feature 0x1F20 (ADC Measurement) battery reply
// used by Logitech G wireless headsets (G733, G535, G Pro X Wireless / Pro X 2, G935, G533).
func parseLogitechADC1F20(resp []byte) (lvl int, state ChargeState, mv uint16, ok bool) {
	if len(resp) < 7 {
		return -1, StateUnknown, 0, false
	}
	mv = (uint16(resp[4]) << 8) | uint16(resp[5])
	if mv < 2500 || mv > 5000 {
		return -1, StateUnknown, 0, false
	}
	lvl = voltageToLiIonPercent(mv)
	state = StateDischarging
	switch resp[6] {
	case 0x03:
		state = StateCharging
	case 0x07:
		state = StateFull
		lvl = 100
	}
	return lvl, state, mv, true
}

// -----------------------------------------------------------------------------
// SteelSeries Wireless (VID 0x1038): Mice (Aerox / Prime / Rival) & Headsets (Arctis / Nova)
// -----------------------------------------------------------------------------

type steelSeriesKind int

const (
	ssKindAuto steelSeriesKind = iota
	ssKindMouseAerox           // Aerox 3 / 5 / 9, Prime / Prime Mini (0x92 command)
	ssKindMouseRival650        // Rival 650 Wireless (0xAA 0x01 command)
	ssKindHeadsetArctis17      // Arctis 1 / Arctis 7 (2019) (0x06 0x18)
	ssKindHeadsetArctis9       // Arctis 9 (0x00 0x20)
	ssKindHeadsetArctisPro     // Arctis Pro Wireless (0x40 0xAA)
	ssKindHeadsetNova          // Arctis 7+ / Nova 5 / Nova 7 / Nova Pro (0x00 0xB0 / 0x06 0xB0)
)

type steelSeriesModel struct {
	name string
	kind steelSeriesKind
}

var steelSeriesKnownPIDs = map[uint16]steelSeriesModel{
	// Mice
	0x1838: {name: "SteelSeries Aerox 3 Wireless", kind: ssKindMouseAerox},
	0x183A: {name: "SteelSeries Aerox 3 Wireless", kind: ssKindMouseAerox},
	0x1852: {name: "SteelSeries Aerox 5 Wireless", kind: ssKindMouseAerox},
	0x1854: {name: "SteelSeries Aerox 5 Wireless", kind: ssKindMouseAerox},
	0x1858: {name: "SteelSeries Aerox 9 Wireless", kind: ssKindMouseAerox},
	0x185A: {name: "SteelSeries Aerox 9 Wireless", kind: ssKindMouseAerox},
	0x1840: {name: "SteelSeries Prime Wireless", kind: ssKindMouseAerox},
	0x1842: {name: "SteelSeries Prime Wireless", kind: ssKindMouseAerox},
	0x184C: {name: "SteelSeries Prime Mini Wireless", kind: ssKindMouseAerox},
	0x184E: {name: "SteelSeries Prime Mini Wireless", kind: ssKindMouseAerox},
	0x1830: {name: "SteelSeries Rival 3 Wireless", kind: ssKindMouseAerox},
	0x172B: {name: "SteelSeries Rival 650 Wireless", kind: ssKindMouseRival650},
	0x172E: {name: "SteelSeries Rival 650 Wireless", kind: ssKindMouseRival650},

	// Headsets: Arctis 1 / 7 / 9 / Pro
	0x12B3: {name: "SteelSeries Arctis 1 Wireless", kind: ssKindHeadsetArctis17},
	0x12B6: {name: "SteelSeries Arctis 1 Wireless Xbox", kind: ssKindHeadsetArctis17},
	0x1260: {name: "SteelSeries Arctis 7", kind: ssKindHeadsetArctis17},
	0x12AD: {name: "SteelSeries Arctis 7 (2019)", kind: ssKindHeadsetArctis17},
	0x12C2: {name: "SteelSeries Arctis 9", kind: ssKindHeadsetArctis9},
	0x1290: {name: "SteelSeries Arctis Pro Wireless", kind: ssKindHeadsetArctisPro},

	// Headsets: Arctis 7+ & Arctis Nova
	0x220E: {name: "SteelSeries Arctis 7+", kind: ssKindHeadsetNova},
	0x2212: {name: "SteelSeries Arctis 7P+", kind: ssKindHeadsetNova},
	0x2216: {name: "SteelSeries Arctis 7X+", kind: ssKindHeadsetNova},
	0x2202: {name: "SteelSeries Arctis Nova 7", kind: ssKindHeadsetNova},
	0x2206: {name: "SteelSeries Arctis Nova 7X", kind: ssKindHeadsetNova},
	0x220A: {name: "SteelSeries Arctis Nova 7P", kind: ssKindHeadsetNova},
	0x2232: {name: "SteelSeries Arctis Nova 5", kind: ssKindHeadsetNova},
	0x2236: {name: "SteelSeries Arctis Nova 5X", kind: ssKindHeadsetNova},
	0x223A: {name: "SteelSeries Arctis Nova 5P", kind: ssKindHeadsetNova},
	0x12CB: {name: "SteelSeries Arctis Nova Pro Wireless", kind: ssKindHeadsetNova},
	0x12E0: {name: "SteelSeries Arctis Nova Pro Wireless", kind: ssKindHeadsetNova},
}

func parseSteelSeriesMouseReply(resp []byte) (lvl int, state ChargeState, ok bool) {
	if len(resp) < 3 {
		return -1, StateUnknown, false
	}
	// Aerox / Prime: [0x92, raw] or [0x00, 0x92, raw]
	var raw byte
	switch {
	case resp[0] == 0x92:
		raw = resp[1]
	case resp[1] == 0x92:
		raw = resp[2]
	case resp[0] == 0xAA && resp[1] == 0x01:
		// Rival 650 Wireless
		raw = resp[2]
	default:
		return -1, StateUnknown, false
	}
	charging := (raw & 0x80) != 0
	val := int(raw & 0x7F)
	// Aerox 3/5/9 report 1..20 (steps of 5%) or 0..100 directly
	if val == 0 {
		return -1, StateUnknown, false
	}
	if val <= 20 && resp[0] != 0xAA {
		lvl = val * 5
	} else if val <= 100 {
		lvl = val
	} else {
		return -1, StateUnknown, false
	}
	state = StateDischarging
	if charging {
		if lvl >= 100 {
			state = StateFull
		} else {
			state = StateCharging
		}
	}
	return lvl, state, true
}

func parseSteelSeriesHeadsetReply(kind steelSeriesKind, resp []byte) (lvl int, state ChargeState, ok bool) {
	if len(resp) < 4 {
		return -1, StateUnknown, false
	}
	switch kind {
	case ssKindHeadsetArctis17:
		if resp[0] == 0x06 && resp[1] == 0x18 && resp[2] <= 100 {
			return int(resp[2]), StateDischarging, true
		}
	case ssKindHeadsetArctis9:
		if len(resp) >= 5 && (resp[0] == 0x00 || resp[0] == 0x20) {
			raw := int(resp[3])
			if raw >= 0x64 && raw <= 0x9A {
				lvl = ((raw - 0x64) * 100) / (0x9A - 0x64)
			} else if raw <= 100 {
				lvl = raw
			} else {
				return -1, StateUnknown, false
			}
			state = StateDischarging
			if resp[4] == 1 {
				if lvl >= 100 {
					state = StateFull
				} else {
					state = StateCharging
				}
			}
			return lvl, state, true
		}
	case ssKindHeadsetArctisPro:
		if resp[0] <= 4 {
			return int(resp[0]) * 25, StateDischarging, true
		}
	case ssKindHeadsetNova:
		if (resp[0] == 0x06 || resp[0] == 0x00) && resp[1] == 0xB0 {
			raw := int(resp[2])
			chg := resp[3]
			// Some Nova models place level in byte 2 (0..4 bars or 0..100%) and charge in byte 3
			if raw <= 4 && len(resp) >= 4 && chg <= 3 {
				// Nova 7 / 7+ 0..4 scale (when firmware sends bar count rather than %)
				// Only scale if raw is 1..4 and byte 3 is a valid charge status (0=offline, 1=charging, 3=discharging)
				if chg == 0 && raw == 0 {
					return -1, StateOffline, true
				}
				if chg == 1 || chg == 3 {
					lvl = raw * 25
					state = StateDischarging
					if chg == 1 {
						if lvl >= 100 {
							state = StateFull
						} else {
							state = StateCharging
						}
					}
					return lvl, state, true
				}
			}
			if raw <= 100 {
				state = StateDischarging
				if chg == 1 {
					if raw >= 100 {
						state = StateFull
					} else {
						state = StateCharging
					}
				}
				return raw, state, true
			}
		}
	}
	return -1, StateUnknown, false
}

func querySteelSeriesExpanded(ep hid.DeviceInfo) (DeviceBattery, bool) {
	if ep.OutputReportLen < 8 || ep.InputReportLen < 8 {
		return DeviceBattery{}, false
	}
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	model, known := steelSeriesKnownPIDs[ep.ProductID]
	name := strings.TrimSpace(ep.Product)
	if known && model.name != "" {
		name = model.name
	}
	if name == "" {
		name = "SteelSeries Wireless"
	}

	tryCmd := func(cmd []byte) ([]byte, bool) {
		dev.Flush()
		req := make([]byte, int(ep.OutputReportLen))
		copy(req, cmd)
		if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
			return nil, false
		}
		resp, err := dev.Read(250 * time.Millisecond)
		if err != nil || len(resp) < 3 {
			return nil, false
		}
		return resp, true
	}

	makeDev := func(devType DeviceType, lvl int, state ChargeState, proto string) DeviceBattery {
		now := time.Now()
		lastKnown := -1
		if lvl >= 0 {
			lastKnown = lvl
		}
		return DeviceBattery{
			ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
			Name:        name,
			Vendor:      "SteelSeries",
			Type:        devType,
			Connection:  "2.4 GHz",
			Level:       lvl,
			LastKnown:   lastKnown,
			ConfirmedAt: now,
			State:       state,
			VID:         ep.VendorID,
			PID:         ep.ProductID,
			Protocol:    proto,
			LastUpdated: now,
		}
	}

	// 1) SteelSeries Mice (Aerox / Prime / Rival)
	if model.kind == ssKindMouseAerox || model.kind == ssKindMouseRival650 || (!known && guessDeviceType(name) == TypeMouse) {
		cmds := [][]byte{{0x00, 0x92}, {0x92}}
		if model.kind == ssKindMouseRival650 {
			cmds = [][]byte{{0xAA, 0x01}}
		}
		for _, c := range cmds {
			if resp, ok := tryCmd(c); ok {
				if lvl, st, valid := parseSteelSeriesMouseReply(resp); valid {
					return makeDev(TypeMouse, lvl, st, "SteelSeries Mouse HID"), true
				}
			}
		}
		if known {
			return DeviceBattery{}, false
		}
	}

	// 2) SteelSeries Headsets (Arctis 1/7/9/Pro & Nova)
	tryHeadset := func(kind steelSeriesKind, cmds ...[]byte) (DeviceBattery, bool) {
		for _, c := range cmds {
			if resp, ok := tryCmd(c); ok {
				if lvl, st, valid := parseSteelSeriesHeadsetReply(kind, resp); valid {
					return makeDev(TypeHeadset, lvl, st, "SteelSeries HID"), true
				}
			}
		}
		return DeviceBattery{}, false
	}

	switch model.kind {
	case ssKindHeadsetArctis17:
		return tryHeadset(ssKindHeadsetArctis17, []byte{0x06, 0x18})
	case ssKindHeadsetArctis9:
		return tryHeadset(ssKindHeadsetArctis9, []byte{0x00, 0x20})
	case ssKindHeadsetArctisPro:
		return tryHeadset(ssKindHeadsetArctisPro, []byte{0x40, 0xAA})
	case ssKindHeadsetNova:
		return tryHeadset(ssKindHeadsetNova, []byte{0x00, 0xB0}, []byte{0x06, 0xB0})
	default:
		// Auto-probe Nova/7+ first, then legacy Arctis 1/7
		if d, ok := tryHeadset(ssKindHeadsetNova, []byte{0x06, 0xB0}, []byte{0x00, 0xB0}); ok {
			return d, true
		}
		if d, ok := tryHeadset(ssKindHeadsetArctis17, []byte{0x06, 0x18}); ok {
			return d, true
		}
	}

	return DeviceBattery{}, false
}

// -----------------------------------------------------------------------------
// Corsair Wireless (VID 0x1B1C): Slipstream / Bragi (Mice + Headsets) & Legacy Void/HS70
// -----------------------------------------------------------------------------

// parseCorsairBragiBattery decodes a Corsair Bragi / Slipstream property-get (0x02) reply
// for property 0x0F (Battery Level in permille 0..1000).
func parseCorsairBragiBattery(resp []byte) (lvl int, ok bool) {
	if len(resp) < 6 {
		return -1, false
	}
	// Reply may omit report ID 0x00 or include it depending on HID descriptor
	offset := 0
	if resp[0] == 0x00 && (resp[1] == 0x08 || resp[1] == 0x09) {
		offset = 1
	}
	if len(resp) < offset+5 {
		return -1, false
	}
	if (resp[offset] != 0x08 && resp[offset] != 0x09) || resp[offset+1] != 0x02 || resp[offset+2] != 0x00 {
		return -1, false
	}
	permille := int(uint16(resp[offset+3]) | (uint16(resp[offset+4]) << 8))
	if permille < 0 || permille > 1000 {
		return -1, false
	}
	return permille / 10, true
}

func parseCorsairBragiChargeState(resp []byte, lvl int) (ChargeState, bool) {
	if len(resp) < 5 {
		return StateDischarging, false
	}
	offset := 0
	if resp[0] == 0x00 && (resp[1] == 0x08 || resp[1] == 0x09) {
		offset = 1
	}
	if len(resp) < offset+4 {
		return StateDischarging, false
	}
	if (resp[offset] != 0x08 && resp[offset] != 0x09) || resp[offset+1] != 0x02 || resp[offset+2] != 0x00 {
		return StateDischarging, false
	}
	switch resp[offset+3] {
	case 0x01:
		if lvl >= 100 {
			return StateFull, true
		}
		return StateCharging, true
	case 0x03:
		return StateFull, true
	default:
		return StateDischarging, true
	}
}

func queryCorsairExpanded(ep hid.DeviceInfo) (DeviceBattery, bool) {
	if ep.OutputReportLen < 16 || ep.InputReportLen < 16 {
		return DeviceBattery{}, false
	}
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	name := strings.TrimSpace(ep.Product)
	if name == "" {
		name = "Corsair Wireless"
	}

	// 1) Try Corsair Bragi / Slipstream protocol (HS80, Virtuoso, HS55/65, Void v2, Dark Core, Harpoon, Katar, Ironclaw, Sabre, M75)
	if ep.OutputReportLen >= 64 {
		for _, target := range []byte{0x09, 0x08} { // 0x09 = Slipstream wireless slot 1, 0x08 = direct USB
			dev.Flush()
			req := make([]byte, int(ep.OutputReportLen))
			req[0] = 0x00
			req[1] = target
			req[2] = 0x02 // GET_PROPERTY
			req[3] = 0x0F // BATTERY_LEVEL (0..1000)
			if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
				continue
			}
			resp, err := dev.Read(250 * time.Millisecond)
			if err != nil {
				continue
			}
			if lvl, ok := parseCorsairBragiBattery(resp); ok {
				state := StateDischarging
				// Query property 0x10 (BATTERY_STATUS)
				req[3] = 0x10
				if _, err := dev.Write(req, 200*time.Millisecond); err == nil {
					if stResp, err := dev.Read(250 * time.Millisecond); err == nil {
						if st, ok2 := parseCorsairBragiChargeState(stResp, lvl); ok2 {
							state = st
						}
					}
				}
				now := time.Now()
				return DeviceBattery{
					ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
					Name:        name,
					Vendor:      "Corsair",
					Type:        guessDeviceType(name),
					Connection:  "2.4 GHz (Slipstream)",
					Level:       lvl,
					LastKnown:   lvl,
					ConfirmedAt: now,
					State:       state,
					VID:         ep.VendorID,
					PID:         ep.ProductID,
					Protocol:    "Corsair Bragi",
					LastUpdated: now,
				}, true
			}
		}
	}

	// 2) Legacy Corsair wireless headsets (HS70 / Void Pro / Void Elite) via 0xC9 0x64
	dev.Flush()
	req := make([]byte, int(ep.OutputReportLen))
	req[0] = 0xC9
	req[1] = 0x64
	if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
		return DeviceBattery{}, false
	}
	resp, err := dev.Read(250 * time.Millisecond)
	if err != nil || len(resp) < 5 || resp[0] != 0x64 {
		return DeviceBattery{}, false
	}
	lvl := int(resp[2] & 0x7F)
	if lvl > 100 {
		return DeviceBattery{}, false
	}
	state := StateDischarging
	if resp[2]&0x80 != 0 {
		if lvl >= 100 {
			state = StateFull
		} else {
			state = StateCharging
		}
	}
	now := time.Now()
	return DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        name,
		Vendor:      "Corsair",
		Type:        guessDeviceType(name),
		Connection:  "2.4 GHz",
		Level:       lvl,
		LastKnown:   lvl,
		ConfirmedAt: now,
		State:       state,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "Corsair HID",
		LastUpdated: now,
	}, true
}

// -----------------------------------------------------------------------------
// Razer Wireless Headsets (non-91B report variants: Barracuda X / BlackShark V2 Pro 2023 / Nari)
// -----------------------------------------------------------------------------

var razerHeadsetPIDs = map[uint16]string{
	0x051A: "Razer Nari Essential",
	0x051B: "Razer Nari",
	0x051C: "Razer Nari Ultimate",
	0x0528: "Razer BlackShark V2 Pro",
	0x0555: "Razer BlackShark V2 Pro (2023)",
	0x0532: "Razer Barracuda X",
	0x054A: "Razer Barracuda X (2022)",
	0x0543: "Razer Barracuda",
	0x0545: "Razer Barracuda Pro",
	0x053A: "Razer Kraken V3 Pro",
}

// parseRazerHeadsetBatteryReply decodes the 64B vendor HID reply used by Razer headsets
// that don't expose the 91-byte mouse feature report.
func parseRazerHeadsetBatteryReply(resp []byte) (lvl int, state ChargeState, ok bool) {
	// Format A (Barracuda / BlackShark V2 Pro 2023): [0x05|0x00, ..., 0x07, 0x80, ..., level(0..255 or 0..100)]
	if len(resp) >= 11 && resp[7] == 0x07 && resp[8] == 0x80 {
		raw := int(resp[10])
		if raw <= 100 {
			return raw, StateDischarging, true
		}
		pct := (raw * 100) / 255
		if pct > 100 {
			pct = 100
		}
		return pct, StateDischarging, true
	}
	// Format B (Nari / Barracuda X): [0x05, 0x00, 0x00, 0x00, level(0..100), charging(0|1)]
	if len(resp) >= 6 && resp[0] == 0x05 && resp[4] <= 100 && resp[5] <= 1 {
		st := StateDischarging
		if resp[5] == 1 {
			if resp[4] >= 100 {
				st = StateFull
			} else {
				st = StateCharging
			}
		}
		return int(resp[4]), st, true
	}
	return -1, StateUnknown, false
}

func queryRazerHeadsetHID(ep hid.DeviceInfo) (DeviceBattery, bool) {
	knownName, isKnown := razerHeadsetPIDs[ep.ProductID]
	if !isKnown && ep.UsagePage < 0xFF00 {
		return DeviceBattery{}, false
	}
	if ep.OutputReportLen < 16 || ep.InputReportLen < 16 {
		return DeviceBattery{}, false
	}
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	dev.Flush()
	req := make([]byte, int(ep.OutputReportLen))
	req[0] = 0x05
	req[1] = 0x02
	if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
		return DeviceBattery{}, false
	}
	resp, err := dev.Read(250 * time.Millisecond)
	if err != nil {
		return DeviceBattery{}, false
	}
	lvl, state, ok := parseRazerHeadsetBatteryReply(resp)
	if !ok {
		return DeviceBattery{}, false
	}

	name := strings.TrimSpace(ep.Product)
	if name == "" && knownName != "" {
		name = knownName
	}
	if name == "" {
		name = fmt.Sprintf("Razer Headset (%04X)", ep.ProductID)
	}
	now := time.Now()
	return DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        name,
		Vendor:      "Razer",
		Type:        TypeHeadset,
		Connection:  "2.4 GHz",
		Level:       lvl,
		LastKnown:   lvl,
		ConfirmedAt: now,
		State:       state,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "Razer Headset HID",
		LastUpdated: now,
	}, true
}
