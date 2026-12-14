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
	// Delux M800 / M900 series
	case 0x248A5B2E, 0x248A5B2F:
		return "Delux M800 Pro"
	case 0x1D57FA65, 0x1D57FA24:
		return "Delux M900 Pro"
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

	// 9) Nordic / Compx 65-byte mice (Pulsar 0x3710, Lamzu 0x3554, Endgame Gear 0x3367, Darmoshark 0x248A)
	if (ep.VendorID == 0x3710 || ep.VendorID == 0x3554 || ep.VendorID == 0x3367) && ep.UsagePage >= 0xFF00 && ep.FeatureReportLen == 65 {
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

// queryAsusROG queries Asus ROG Omni / AimPoint wireless peripherals (0x12 0x07 battery command).
func queryAsusROG(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	dev.Flush()
	req := make([]byte, int(ep.OutputReportLen))
	req[0] = 0x00
	req[1] = 0x12
	req[2] = 0x07
	if _, err := dev.Write(req, 250*time.Millisecond); err != nil {
		return DeviceBattery{}, false
	}
	for attempt := 0; attempt < 3; attempt++ {
		resp, err := dev.Read(250 * time.Millisecond)
		if err != nil || len(resp) < 6 {
			break
		}
		if resp[1] == 0x12 && resp[2] == 0x07 {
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
				return DeviceBattery{
					ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
					Name:        cleanHIDDeviceName(ep),
					Vendor:      "ASUS ROG",
					Type:        guessDeviceType(cleanHIDDeviceName(ep)),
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

// queryNordic65Mouse queries 65-byte Nordic-based gaming mice (Pulsar, Lamzu, Endgame Gear).
func queryNordic65Mouse(ep hid.DeviceInfo) (DeviceBattery, bool) {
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
	if err != nil || len(resp) < 10 || resp[6] != 0x83 {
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
