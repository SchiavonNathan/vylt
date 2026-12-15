//go:build windows

package battery

import (
	"fmt"
	"strings"
	"time"

	"vylt/internal/hid"
)

// cleanHIDDeviceName returns a friendly display name using our curated model table when
// raw USB descriptor strings are blank or overly generic (like "2.4G Wireless Receiver").
func cleanHIDDeviceName(ep hid.DeviceInfo) string {
	if known := knownModelName(ep.VendorID, ep.ProductID); known != "" {
		return known
	}
	name := strings.TrimSpace(ep.Product)
	if name == "" || strings.EqualFold(name, "2.4G Wireless Receiver") || strings.EqualFold(name, "Wireless Receiver") {
		mfg := strings.TrimSpace(ep.Manufacturer)
		if mfg != "" {
			return fmt.Sprintf("%s Wireless (%04X:%04X)", mfg, ep.VendorID, ep.ProductID)
		}
		return fmt.Sprintf("Wireless Device (%04X:%04X)", ep.VendorID, ep.ProductID)
	}
	return name
}

func knownModelName(vid, pid uint16) string {
	key := (uint32(vid) << 16) | uint32(pid)
	switch key {
	// ATK / VXE / VGN / Compx popular 8K & 1K mice
	case 0x373B11D9:
		return "ATK / Compx Wireless Mouse (8K)"
	case 0x373B1085:
		return "Kysona / Compx Wireless Mouse"
	case 0x3554F58A, 0x3554F58E:
		return "VXE / VGN Wireless Mouse"
	case 0x3554FB23:
		return "Delux Wireless Mouse"
	// Delux M400 / M800 / M900 series
	case 0x1A2C8FFF, 0x1A2C9046:
		return "Delux M400"
	case 0x1A2C9016:
		return "Machenike M7 Pro"
	case 0x248A5B2E, 0x248A5B2F:
		return "Delux M800 Pro"
	case 0x1D57FA65, 0x1D57FA24:
		return "Delux M900 Pro"
	// Logitech G Wireless Headsets
	case 0x046D0A66:
		return "Logitech G533 Wireless"
	case 0x046D0A5B:
		return "Logitech G933 Wireless"
	case 0x046D0A87:
		return "Logitech G935 Wireless"
	case 0x046D0ABA:
		return "Logitech G PRO X Wireless"
	case 0x046D0AF7:
		return "Logitech G PRO X 2 LIGHTSPEED"
	case 0x046D0AB5, 0x046D0AFE:
		return "Logitech G733 Wireless"
	case 0x046D0AC4:
		return "Logitech G535 Wireless"
	case 0x046D0ADF:
		return "Logitech G435 Wireless"
	// Sony PlayStation Pulse Headsets
	case 0x054C0CDA:
		return "PlayStation Pulse 3D Wireless"
	case 0x054C0E8A:
		return "PlayStation Pulse Elite Wireless"
	// ROCCAT / Turtle Beach
	case 0x1E7D2C8E, 0x1E7D2C92:
		return "ROCCAT Kone Pro Air"
	case 0x1E7D2C96:
		return "ROCCAT Burst Pro Air"
	case 0x1E7D2C9A:
		return "ROCCAT Kone XP Air"
	case 0x1E7D2D5F:
		return "ROCCAT Kain 200"
	case 0x1E7D3A37:
		return "ROCCAT Elo 7.1 Air"
	case 0x1E7D3A3E:
		return "ROCCAT Syn Pro Air"
	// Cooler Master Wireless Mice
	case 0x25160169, 0x2516016B:
		return "Cooler Master MM712"
	case 0x25160151, 0x25160153:
		return "Cooler Master MM731"
	case 0x25160111:
		return "Cooler Master MM831"
	// MCHOSE headsets
	case 0x291D385D:
		return "MCHOSE V9 PRO"
	// Sony controllers
	case 0x054C0CE6:
		return "DualSense Wireless Controller"
	case 0x054C0DF2:
		return "DualSense Edge Controller"
	case 0x054C09CC, 0x054C05C4:
		return "DualShock 4 Controller"
	// Nintendo Switch Pro
	case 0x057E2009:
		return "Nintendo Switch Pro Controller"
	// Sony INZONE Headsets
	case 0x054C0E09:
		return "Sony INZONE H9"
	case 0x054C0E0B:
		return "Sony INZONE H7"
	case 0x054C0E55:
		return "Sony INZONE Buds"
	case 0x054C0E9A:
		return "Sony INZONE H5"
	// Keychron Wireless
	case 0x34340610, 0x34340611:
		return "Keychron Q1 Max"
	case 0x34340910, 0x34340911:
		return "Keychron K2 Pro / Max"
	}
	return ""
}

// tryExtraHIDDrivers handles extended 2.4 GHz / USB wireless protocols beyond the core drivers:
// Nintendo Switch Pro, Glorious, Rapoo, Asus ROG, Keychron/VIA, JBL Quantum, Sony INZONE,
// Astro Gaming, and Nordic/Compx 65-byte mice (Pulsar / Lamzu / Endgame Gear / Darmoshark).
func tryExtraHIDDrivers(ep hid.DeviceInfo) (DeviceBattery, bool) {
	// 1) Nintendo Switch Pro Controller (VID 0x057E, PID 0x2009)
	if ep.VendorID == 0x057E && ep.ProductID == 0x2009 && ep.UsagePage == 0x0001 {
		return querySwitchPro(ep)
	}

	// 2) Glorious Wireless Mice (Model O / D / I Wireless - VID 0x258A or 0x093A, Feature 65B)
	if (ep.VendorID == 0x258A || ep.VendorID == 0x093A) && ep.FeatureReportLen == 65 {
		return queryGloriousMouse(ep)
	}

	// 3) Asus ROG Wireless (VID 0x0B05, vendor page >= 0xFF00, Output/Input 65B)
	if ep.VendorID == 0x0B05 && ep.UsagePage >= 0xFF00 && ep.OutputReportLen >= 64 && ep.InputReportLen >= 64 {
		return queryAsusROG(ep)
	}

	// 4) Keychron / QMK-VIA Wireless Keyboards (VID 0x3434, VIA Raw HID UP=0xFF60)
	if ep.VendorID == 0x3434 && ep.UsagePage == 0xFF60 && ep.OutputReportLen >= 32 {
		return queryKeychronVIA(ep)
	}

	// 5) Rapoo 2.4 GHz Mice (VID 0x24AE, vendor page >= 0xFF00)
	if ep.VendorID == 0x24AE && ep.UsagePage >= 0xFF00 && ep.InputReportLen >= 16 {
		return queryRapooMouse(ep)
	}

	// 6) JBL Quantum Wireless Headsets (VID 0x0ECB, vendor page >= 0xFF00)
	if ep.VendorID == 0x0ECB && ep.UsagePage >= 0xFF00 && ep.OutputReportLen >= 32 {
		return queryJBLQuantum(ep)
	}

	// 7) Astro Wireless Headsets (VID 0x9886, vendor page >= 0xFF00)
	if ep.VendorID == 0x9886 && ep.UsagePage >= 0xFF00 && ep.OutputReportLen >= 16 {
		return queryAstroHeadset(ep)
	}

	// 8) Sony INZONE Wireless Headsets (VID 0x054C, INZONE PIDs, vendor page >= 0xFF00)
	if ep.VendorID == 0x054C && (ep.ProductID == 0x0E09 || ep.ProductID == 0x0E0B || ep.ProductID == 0x0E55 || ep.ProductID == 0x0E9A) && ep.UsagePage >= 0xFF00 {
		return querySonyInzone(ep)
	}

	// 9) Sony PlayStation Pulse 3D / Pulse Elite Headsets (VID 0x054C, PIDs 0x0CDA / 0x0E8A)
	if ep.VendorID == 0x054C && (ep.ProductID == 0x0CDA || ep.ProductID == 0x0E8A) && ep.UsagePage >= 0xFF00 {
		return querySonyPulse(ep)
	}

	// 10) ROCCAT / Turtle Beach Wireless Mice & Headsets (VID 0x1E7D / 0x10F5)
	if (ep.VendorID == 0x1E7D || ep.VendorID == 0x10F5) && ep.UsagePage >= 0xFF00 {
		return queryRoccatTurtleBeach(ep)
	}

	// 11) Cooler Master Wireless Mice (VID 0x2516 — MM712, MM731, MM831)
	if ep.VendorID == 0x2516 && ep.UsagePage >= 0xFF00 && ep.OutputReportLen >= 16 {
		return queryCoolerMasterMouse(ep)
	}

	// 12) Zowie Wireless Mice (VID 0x3057 — EC2-CW, U2, FK2-DW, S2-DW, ZA13-DW)
	if ep.VendorID == 0x3057 && ep.UsagePage >= 0xFF00 && ep.OutputReportLen >= 16 {
		return queryZowieMouse(ep)
	}

	// 13) Nordic / Compx / Beken 65-byte mice (Pulsar 0x3710, Lamzu/VGN/Delux 0x3554, Endgame Gear 0x3367,
	// Darmoshark/Delux 0x248A, ATK/Delux Control Hub 0x373B, Redragon/Ajazz/Delux 0x25A7, Delux 0x1D57)
	nordicVID := ep.VendorID == 0x3710 || ep.VendorID == 0x3554 || ep.VendorID == 0x3367 || ep.VendorID == 0x248A || ep.VendorID == 0x373B || ep.VendorID == 0x25A7 ||
		(ep.VendorID == 0x1D57 && isDeluxProductHint(ep.Product, ep.Manufacturer))
	if nordicVID && ep.UsagePage >= 0xFF00 && (ep.FeatureReportLen == 65 || (ep.InputReportLen == 65 && ep.OutputReportLen == 65)) {
		return queryNordic65Mouse(ep)
	}

	return DeviceBattery{}, false
}

// querySwitchPro reads standard Nintendo Switch Pro Controller input report 0x30 (nibble battery).
func querySwitchPro(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.OpenReadOnly(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	now := time.Now()
	for attempt := 0; attempt < 3; attempt++ {
		resp, err := dev.Read(250 * time.Millisecond)
		if err != nil || len(resp) < 3 {
			continue
		}
		if resp[0] == 0x30 || resp[0] == 0x21 || resp[0] == 0x3F {
			battByte := resp[2] >> 4
			charging := (battByte & 0x01) != 0
			levelCode := battByte >> 1 // 0=empty, 1=critical, 2=low, 3=medium, 4=full
			var pct int
			switch levelCode {
			case 0:
				pct = 5
			case 1:
				pct = 20
			case 2:
				pct = 50
			case 3:
				pct = 75
			default:
				pct = 100
			}
			state := StateDischarging
			if charging {
				if pct >= 100 {
					state = StateFull
				} else {
					state = StateCharging
				}
			}
			return DeviceBattery{
				ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
				Name:        cleanHIDDeviceName(ep),
				Vendor:      "Nintendo",
				Type:        TypeGamepad,
				Connection:  "USB / Bluetooth",
				Level:       pct,
				LastKnown:   pct,
				ConfirmedAt: now,
				State:       state,
				VID:         ep.VendorID,
				PID:         ep.ProductID,
				Protocol:    "Switch Pro HID",
				LastUpdated: now,
			}, true
		}
	}
	return DeviceBattery{}, false
}

// queryGloriousMouse sends the standard 65-byte Glorious wireless battery feature query.
func queryGloriousMouse(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.OpenFeature(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	req := make([]byte, 65)
	req[0] = 0x00
	req[3] = 0x02
	req[4] = 0x02
	req[6] = 0x83
	if err := dev.SetFeature(req); err != nil {
		return DeviceBattery{}, false
	}
	time.Sleep(45 * time.Millisecond)
	resp, err := dev.GetFeature(0x00)
	if err != nil || len(resp) < 10 {
		return DeviceBattery{}, false
	}
	if resp[6] != 0x83 {
		return DeviceBattery{}, false
	}
	lvl := int(resp[8])
	if lvl < 0 || lvl > 100 {
		return DeviceBattery{}, false
	}
	now := time.Now()
	state := StateDischarging
	if resp[7] == 0x01 {
		if lvl >= 100 {
			state = StateFull
		} else {
			state = StateCharging
		}
	}
	return DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        cleanHIDDeviceName(ep),
		Vendor:      "Glorious",
		Type:        TypeMouse,
		Connection:  "2.4 GHz",
		Level:       lvl,
		LastKnown:   lvl,
		ConfirmedAt: now,
		State:       state,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "Glorious HID",
		LastUpdated: now,
	}, true
}

// queryAsusROG queries Asus ROG Omni / AimPoint mice (0x12 0x07) and ROG wireless headsets
// (ROG Delta S Wireless, ROG Strix Go 2.4, ROG Pelta via 0x12 0x05 / 0x03 0x05).
func queryAsusROG(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	cmds := [][2]byte{
		{0x12, 0x07}, // ROG mice & Omni receiver
		{0x12, 0x05}, // ROG Delta S Wireless / Pelta
		{0x03, 0x05}, // ROG Strix Go 2.4
	}

	for _, cmd := range cmds {
		dev.Flush()
		req := make([]byte, int(ep.OutputReportLen))
		req[0] = 0x00
		req[1] = cmd[0]
		req[2] = cmd[1]
		if _, err := dev.Write(req, 250*time.Millisecond); err != nil {
			continue
		}
		for attempt := 0; attempt < 3; attempt++ {
			resp, err := dev.Read(250 * time.Millisecond)
			if err != nil || len(resp) < 6 {
				break
			}
			if resp[1] == cmd[0] && resp[2] == cmd[1] {
				lvl := int(resp[4])
				if lvl >= 0 && lvl <= 100 {
					now := time.Now()
					state := StateDischarging
					if resp[3] == 0x01 {
						if lvl >= 100 {
							state = StateFull
						} else {
							state = StateCharging
						}
					}
					name := cleanHIDDeviceName(ep)
					devType := guessDeviceType(name)
					if cmd[1] == 0x05 && devType == TypeOther {
						devType = TypeHeadset
					}
					return DeviceBattery{
						ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
						Name:        name,
						Vendor:      "ASUS ROG",
						Type:        devType,
						Connection:  "2.4 GHz",
						Level:       lvl,
						LastKnown:   lvl,
						ConfirmedAt: now,
						State:       state,
						VID:         ep.VendorID,
						PID:         ep.ProductID,
						Protocol:    "ASUS ROG HID",
						LastUpdated: now,
					}, true
				}
			}
		}
	}
	return DeviceBattery{}, false
}

// queryKeychronVIA queries Keychron / QMK-VIA keyboards on Raw HID UP=0xFF60.
func queryKeychronVIA(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	dev.Flush()
	req := make([]byte, int(ep.OutputReportLen))
	req[0] = 0x00
	req[1] = 0x07 // Custom Keychron/QMK battery get command
	req[2] = 0x01
	if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
		return DeviceBattery{}, false
	}
	resp, err := dev.Read(250 * time.Millisecond)
	if err != nil || len(resp) < 5 {
		return DeviceBattery{}, false
	}
	if resp[1] == 0x07 && resp[3] <= 100 {
		lvl := int(resp[3])
		now := time.Now()
		state := StateDischarging
		if resp[2] == 0x01 {
			if lvl >= 100 {
				state = StateFull
			} else {
				state = StateCharging
			}
		}
		return DeviceBattery{
			ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
			Name:        cleanHIDDeviceName(ep),
			Vendor:      "Keychron",
			Type:        TypeKeyboard,
			Connection:  "2.4 GHz / USB",
			Level:       lvl,
			LastKnown:   lvl,
			ConfirmedAt: now,
			State:       state,
			VID:         ep.VendorID,
			PID:         ep.ProductID,
			Protocol:    "Keychron VIA",
			LastUpdated: now,
		}, true
	}
	return DeviceBattery{}, false
}

// queryRapooMouse queries Rapoo 2.4 GHz wireless mice battery status.
func queryRapooMouse(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	dev.Flush()
	req := make([]byte, int(ep.OutputReportLen))
	if len(req) < 8 {
		return DeviceBattery{}, false
	}
	req[0] = 0x07
	req[1] = 0x01
	req[2] = 0x00
	req[3] = 0x04
	if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
		return DeviceBattery{}, false
	}
	resp, err := dev.Read(250 * time.Millisecond)
	if err != nil || len(resp) < 7 {
		return DeviceBattery{}, false
	}
	if resp[0] == 0x07 && resp[4] <= 100 {
		lvl := int(resp[4])
		now := time.Now()
		state := StateDischarging
		if resp[5] == 0x01 {
			if lvl >= 100 {
				state = StateFull
			} else {
				state = StateCharging
			}
		}
		return DeviceBattery{
			ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
			Name:        cleanHIDDeviceName(ep),
			Vendor:      "Rapoo",
			Type:        TypeMouse,
			Connection:  "2.4 GHz",
			Level:       lvl,
			LastKnown:   lvl,
			ConfirmedAt: now,
			State:       state,
			VID:         ep.VendorID,
			PID:         ep.ProductID,
			Protocol:    "Rapoo HID",
			LastUpdated: now,
		}, true
	}
	return DeviceBattery{}, false
}

// queryJBLQuantum queries JBL Quantum wireless headsets battery status.
func queryJBLQuantum(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	dev.Flush()
	req := make([]byte, int(ep.OutputReportLen))
	req[0] = 0x06
	req[1] = 0x18
	if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
		return DeviceBattery{}, false
	}
	resp, err := dev.Read(250 * time.Millisecond)
	if err != nil || len(resp) < 5 {
		return DeviceBattery{}, false
	}
	if resp[0] == 0x06 && resp[1] == 0x18 && resp[3] <= 100 {
		lvl := int(resp[3])
		now := time.Now()
		state := StateDischarging
		if resp[4] == 0x01 {
			if lvl >= 100 {
				state = StateFull
			} else {
				state = StateCharging
			}
		}
		return DeviceBattery{
			ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
			Name:        cleanHIDDeviceName(ep),
			Vendor:      "JBL",
			Type:        TypeHeadset,
			Connection:  "2.4 GHz",
			Level:       lvl,
			LastKnown:   lvl,
			ConfirmedAt: now,
			State:       state,
			VID:         ep.VendorID,
			PID:         ep.ProductID,
			Protocol:    "JBL Quantum HID",
			LastUpdated: now,
		}, true
	}
	return DeviceBattery{}, false
}

// queryAstroHeadset queries Astro A50/A20 wireless headsets using the public 0x72 status read.
func queryAstroHeadset(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	dev.Flush()
	req := make([]byte, int(ep.OutputReportLen))
	req[0] = 0x02
	req[1] = 0x72
	if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
		return DeviceBattery{}, false
	}
	resp, err := dev.Read(250 * time.Millisecond)
	if err != nil || len(resp) < 6 {
		return DeviceBattery{}, false
	}
	if resp[1] == 0x72 && resp[4] <= 100 {
		lvl := int(resp[4])
		now := time.Now()
		state := StateDischarging
		if resp[5] == 0x01 {
			if lvl >= 100 {
				state = StateFull
			} else {
				state = StateCharging
			}
		}
		return DeviceBattery{
			ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
			Name:        cleanHIDDeviceName(ep),
			Vendor:      "Astro",
			Type:        TypeHeadset,
			Connection:  "2.4 GHz",
			Level:       lvl,
			LastKnown:   lvl,
			ConfirmedAt: now,
			State:       state,
			VID:         ep.VendorID,
			PID:         ep.ProductID,
			Protocol:    "Astro HID",
			LastUpdated: now,
		}, true
	}
	return DeviceBattery{}, false
}

// querySonyInzone queries Sony INZONE wireless headset battery percentage.
func querySonyInzone(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	dev.Flush()
	req := make([]byte, int(ep.OutputReportLen))
	if len(req) < 8 {
		return DeviceBattery{}, false
	}
	req[0] = 0x02
	req[1] = 0x00
	req[2] = 0x00
	req[3] = 0x10
	if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
		return DeviceBattery{}, false
	}
	resp, err := dev.Read(250 * time.Millisecond)
	if err != nil || len(resp) < 7 {
		return DeviceBattery{}, false
	}
	if resp[0] == 0x02 && resp[5] <= 100 {
		lvl := int(resp[5])
		now := time.Now()
		state := StateDischarging
		if resp[6] == 0x01 {
			if lvl >= 100 {
				state = StateFull
			} else {
				state = StateCharging
			}
		}
		return DeviceBattery{
			ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
			Name:        cleanHIDDeviceName(ep),
			Vendor:      "Sony",
			Type:        TypeHeadset,
			Connection:  "2.4 GHz",
			Level:       lvl,
			LastKnown:   lvl,
			ConfirmedAt: now,
			State:       state,
			VID:         ep.VendorID,
			PID:         ep.ProductID,
			Protocol:    "Sony INZONE",
			LastUpdated: now,
		}, true
	}
	return DeviceBattery{}, false
}

// queryNordic65Mouse queries 65-byte Nordic/Compx/Beken gaming mice (Pulsar, Lamzu, Endgame Gear, Delux).
func queryNordic65Mouse(ep hid.DeviceInfo) (DeviceBattery, bool) {
	req := make([]byte, 65)
	req[0] = 0x00
	req[3] = 0x02
	req[4] = 0x02
	req[6] = 0x83

	var resp []byte
	if ep.FeatureReportLen == 65 {
		dev, err := hid.OpenFeature(ep)
		if err != nil {
			return DeviceBattery{}, false
		}
		defer dev.Close()
		if err := dev.SetFeature(req); err != nil {
			return DeviceBattery{}, false
		}
		time.Sleep(45 * time.Millisecond)
		r, err := dev.GetFeature(0x00)
		if err != nil {
			return DeviceBattery{}, false
		}
		resp = r
	} else {
		dev, err := hid.Open(ep)
		if err != nil {
			return DeviceBattery{}, false
		}
		defer dev.Close()
		dev.Flush()
		if _, err := dev.Write(req, 250*time.Millisecond); err != nil {
			return DeviceBattery{}, false
		}
		r, err := dev.Read(350 * time.Millisecond)
		if err != nil {
			return DeviceBattery{}, false
		}
		resp = r
	}
	if len(resp) < 10 || resp[6] != 0x83 {
		return DeviceBattery{}, false
	}
	lvl := int(resp[8])
	if lvl < 0 || lvl > 100 {
		return DeviceBattery{}, false
	}
	now := time.Now()
	state := StateDischarging
	if resp[7] == 0x01 {
		if lvl >= 100 {
			state = StateFull
		} else {
			state = StateCharging
		}
	}
	vendor := strings.TrimSpace(ep.Manufacturer)
	if vendor == "" {
		switch ep.VendorID {
		case 0x3710:
			vendor = "Pulsar"
		case 0x3554:
			vendor = "Lamzu / VGN"
		case 0x3367:
			vendor = "Endgame Gear"
		case 0x248A:
			vendor = "Darmoshark / Delux"
		case 0x373B:
			vendor = "ATK / Delux"
		case 0x25A7:
			vendor = "Redragon"
		}
	}
	return DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        cleanHIDDeviceName(ep),
		Vendor:      vendor,
		Type:        TypeMouse,
		Connection:  "2.4 GHz",
		Level:       lvl,
		LastKnown:   lvl,
		ConfirmedAt: now,
		State:       state,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "Nordic 65B HID",
		LastUpdated: now,
	}, true
}

// querySonyPulse queries Sony PlayStation Pulse 3D (054C:0CDA) and Pulse Elite (054C:0E8A) USB dongles.
func querySonyPulse(ep hid.DeviceInfo) (DeviceBattery, bool) {
	if ep.OutputReportLen < 8 || ep.InputReportLen < 8 {
		return DeviceBattery{}, false
	}
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	dev.Flush()
	req := make([]byte, int(ep.OutputReportLen))
	req[0] = 0x10
	req[1] = 0x00
	if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
		return DeviceBattery{}, false
	}
	resp, err := dev.Read(300 * time.Millisecond)
	if err != nil || len(resp) < 6 {
		return DeviceBattery{}, false
	}
	lvl, state, ok := parseSonyPulseReply(resp)
	if !ok {
		return DeviceBattery{}, false
	}
	now := time.Now()
	return DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        cleanHIDDeviceName(ep),
		Vendor:      "PlayStation",
		Type:        TypeHeadset,
		Connection:  "2.4 GHz",
		Level:       lvl,
		LastKnown:   lvl,
		ConfirmedAt: now,
		State:       state,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "PlayStation Pulse HID",
		LastUpdated: now,
	}, true
}

func parseSonyPulseReply(resp []byte) (lvl int, state ChargeState, ok bool) {
	if len(resp) < 6 {
		return -1, StateUnknown, false
	}
	if resp[0] == 0x10 && resp[4] <= 100 {
		lvl = int(resp[4])
		state = StateDischarging
		if resp[5] == 0x01 {
			if lvl >= 100 {
				state = StateFull
			} else {
				state = StateCharging
			}
		}
		return lvl, state, true
	}
	return -1, StateUnknown, false
}

// queryRoccatTurtleBeach queries ROCCAT / Turtle Beach wireless mice (Kone Pro Air, Burst Pro Air,
// Kone XP Air, Kain 200) and headsets (Elo 7.1 Air, Syn Pro Air, Stealth 600/700).
func queryRoccatTurtleBeach(ep hid.DeviceInfo) (DeviceBattery, bool) {
	// 1) ROCCAT Wireless Mice via 65B / 16B Feature Report 0x09 (battery status)
	if ep.VendorID == 0x1E7D && ep.FeatureReportLen >= 8 {
		if dev, err := hid.OpenFeature(ep); err == nil {
			defer dev.Close()
			if resp, err := dev.GetFeature(0x09); err == nil && len(resp) >= 6 && resp[0] == 0x09 && resp[4] <= 100 {
				lvl := int(resp[4])
				now := time.Now()
				st := StateDischarging
				if resp[3] == 0x01 {
					if lvl >= 100 {
						st = StateFull
					} else {
						st = StateCharging
					}
				}
				return DeviceBattery{
					ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
					Name:        cleanHIDDeviceName(ep),
					Vendor:      "ROCCAT",
					Type:        TypeMouse,
					Connection:  "2.4 GHz",
					Level:       lvl,
					LastKnown:   lvl,
					ConfirmedAt: now,
					State:       st,
					VID:         ep.VendorID,
					PID:         ep.ProductID,
					Protocol:    "ROCCAT HID",
					LastUpdated: now,
				}, true
			}
		}
	}

	// 2) ROCCAT / Turtle Beach Wireless Headsets (Elo 7.1 Air, Syn Pro Air, Stealth 600/700)
	if ep.OutputReportLen >= 16 && ep.InputReportLen >= 8 {
		dev, err := hid.Open(ep)
		if err != nil {
			return DeviceBattery{}, false
		}
		defer dev.Close()

		dev.Flush()
		req := make([]byte, int(ep.OutputReportLen))
		req[0] = 0xFF
		req[1] = 0x04
		if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
			return DeviceBattery{}, false
		}
		resp, err := dev.Read(250 * time.Millisecond)
		if err == nil && len(resp) >= 5 && resp[0] == 0xFF && resp[1] == 0x04 && resp[3] <= 100 {
			lvl := int(resp[3])
			now := time.Now()
			st := StateDischarging
			if resp[4] == 0x01 {
				if lvl >= 100 {
					st = StateFull
				} else {
					st = StateCharging
				}
			}
			vendor := "ROCCAT"
			if ep.VendorID == 0x10F5 {
				vendor = "Turtle Beach"
			}
			return DeviceBattery{
				ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
				Name:        cleanHIDDeviceName(ep),
				Vendor:      vendor,
				Type:        TypeHeadset,
				Connection:  "2.4 GHz",
				Level:       lvl,
				LastKnown:   lvl,
				ConfirmedAt: now,
				State:       st,
				VID:         ep.VendorID,
				PID:         ep.ProductID,
				Protocol:    "Turtle Beach / ROCCAT HID",
				LastUpdated: now,
			}, true
		}
	}
	return DeviceBattery{}, false
}

// queryCoolerMasterMouse queries Cooler Master MM712 / MM731 / MM831 wireless mice (0x52 0x01 0x01).
func queryCoolerMasterMouse(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	dev.Flush()
	req := make([]byte, int(ep.OutputReportLen))
	req[0] = 0x00
	req[1] = 0x52
	req[2] = 0x01
	req[3] = 0x01
	if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
		return DeviceBattery{}, false
	}
	resp, err := dev.Read(250 * time.Millisecond)
	if err != nil {
		return DeviceBattery{}, false
	}
	lvl, st, ok := parseCoolerMasterReply(resp)
	if !ok {
		return DeviceBattery{}, false
	}
	now := time.Now()
	return DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        cleanHIDDeviceName(ep),
		Vendor:      "Cooler Master",
		Type:        TypeMouse,
		Connection:  "2.4 GHz",
		Level:       lvl,
		LastKnown:   lvl,
		ConfirmedAt: now,
		State:       st,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "Cooler Master HID",
		LastUpdated: now,
	}, true
}

func parseCoolerMasterReply(resp []byte) (lvl int, state ChargeState, ok bool) {
	if len(resp) < 6 {
		return -1, StateUnknown, false
	}
	offset := 0
	if resp[0] == 0x00 && resp[1] == 0x52 {
		offset = 1
	} else if resp[0] != 0x52 {
		return -1, StateUnknown, false
	}
	if len(resp) < offset+5 || resp[offset+1] != 0x01 || resp[offset+3] > 100 {
		return -1, StateUnknown, false
	}
	lvl = int(resp[offset+3])
	state = StateDischarging
	if resp[offset+4] == 0x01 {
		if lvl >= 100 {
			state = StateFull
		} else {
			state = StateCharging
		}
	}
	return lvl, state, true
}

// queryZowieMouse queries BenQ Zowie wireless mice (EC2-CW, U2, FK2-DW, S2-DW, ZA13-DW).
func queryZowieMouse(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	dev.Flush()
	req := make([]byte, int(ep.OutputReportLen))
	req[0] = 0x00
	req[1] = 0x02
	req[2] = 0x04
	if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
		return DeviceBattery{}, false
	}
	resp, err := dev.Read(250 * time.Millisecond)
	if err != nil || len(resp) < 6 {
		return DeviceBattery{}, false
	}
	if resp[1] == 0x02 && resp[2] == 0x04 && resp[4] <= 100 {
		lvl := int(resp[4])
		now := time.Now()
		st := StateDischarging
		if resp[5] == 0x01 {
			if lvl >= 100 {
				st = StateFull
			} else {
				st = StateCharging
			}
		}
		return DeviceBattery{
			ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
			Name:        cleanHIDDeviceName(ep),
			Vendor:      "Zowie",
			Type:        TypeMouse,
			Connection:  "2.4 GHz",
			Level:       lvl,
			LastKnown:   lvl,
			ConfirmedAt: now,
			State:       st,
			VID:         ep.VendorID,
			PID:         ep.ProductID,
			Protocol:    "Zowie HID",
			LastUpdated: now,
		}, true
	}
	return DeviceBattery{}, false
}
