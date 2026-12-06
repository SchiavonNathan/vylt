//go:build windows

package battery

import (
	"fmt"
	"strings"
	"time"

	"vylt/internal/hid"
)

// scanHIDDrivers inspects enumerated HID endpoints and runs matching 2.4GHz wireless drivers.
func scanHIDDrivers(endpoints []hid.DeviceInfo) []DeviceBattery {
	devs, _ := scanHIDDriversWithClaimed(endpoints)
	return devs
}

// scanHIDDriversWithClaimed returns detected HID devices along with the VID:PID set already claimed
// by vendor drivers (so generic HID fallback only inspects unclaimed peripherals).
func scanHIDDriversWithClaimed(endpoints []hid.DeviceInfo) ([]DeviceBattery, map[string]bool) {
	var results []DeviceBattery
	handled := make(map[string]bool) // VID:PID dedup for composite devices

	for _, ep := range endpoints {
		vidPid := fmt.Sprintf("%04X:%04X", ep.VendorID, ep.ProductID)

		// 1) Compx / ATK / VXE / MCHOSE / Zaopin / Attack Shark 17-byte protocol (UP=0xFF02)
		if ep.UsagePage == 0xFF02 && ep.InputReportLen == 17 && ep.OutputReportLen == 17 && !handled[vidPid] {
			if dev, ok := queryCompxMouse(ep); ok {
				handled[vidPid] = true
				results = append(results, dev)
				continue
			}
		}

		// 2) MCHOSE Wireless Headsets (291D:385D V9 PRO, S9 PRO, G9 PRO, etc. - BLK profile UP=0xFF90)
		if ep.VendorID == 0x291D && ep.UsagePage == 0xFF90 && !handled[vidPid] {
			handled[vidPid] = true
			results = append(results, queryMCHOSEHeadset(ep))
			continue
		}

		// 3) Logitech HID++ 2.0 (Unifying / Lightspeed / Bolt - VID 0x046D, UP=0xFF00)
		if ep.VendorID == 0x046D && ep.UsagePage == 0xFF00 && (ep.OutputReportLen == 20 || ep.OutputReportLen == 7) && !handled[vidPid] {
			devs := queryLogitechHIDPP(ep)
			if len(devs) > 0 {
				handled[vidPid] = true
				results = append(results, devs...)
				continue
			}
		}

		// 4) Razer Wireless 2.4 GHz (VID 0x1532, FeatureReportLen == 91)
		if ep.VendorID == 0x1532 && ep.FeatureReportLen == 91 && !handled[vidPid] {
			if dev, ok := queryRazerWireless(ep); ok {
				handled[vidPid] = true
				results = append(results, dev)
				continue
			}
		}

		// 5) HyperX Wireless Headsets (VID 0x0951 or 0x03F0, vendor page >= 0xFF00)
		if (ep.VendorID == 0x0951 || ep.VendorID == 0x03F0) && ep.UsagePage >= 0xFF00 && !handled[vidPid] {
			if dev, ok := queryHyperXHeadset(ep); ok {
				handled[vidPid] = true
				results = append(results, dev)
				continue
			}
		}

		// 6) SteelSeries Wireless (VID 0x1038, vendor page >= 0xFF00)
		if ep.VendorID == 0x1038 && ep.UsagePage >= 0xFF00 && !handled[vidPid] {
			if dev, ok := querySteelSeries(ep); ok {
				handled[vidPid] = true
				results = append(results, dev)
				continue
			}
		}

		// 7) Corsair Wireless (VID 0x1B1C, vendor page >= 0xFF00)
		if ep.VendorID == 0x1B1C && ep.UsagePage >= 0xFF00 && !handled[vidPid] {
			if dev, ok := queryCorsair(ep); ok {
				handled[vidPid] = true
				results = append(results, dev)
				continue
			}
		}

		// 8) Sony DualSense / DualSense Edge / DualShock 4 (VID 0x054C, Gamepad UP=0x0001 U=0x0005)
		if ep.VendorID == 0x054C && ep.UsagePage == 0x0001 && ep.Usage == 0x0005 && !handled[vidPid] {
			if dev, ok := querySonyController(ep); ok {
				handled[vidPid] = true
				results = append(results, dev)
				continue
			}
		}

		// 9) SONiX / Aula / Ajazz / Epomaker Wireless Keyboard (05AC:024F Mfg=SONiX or UP=0xFF02 20-byte)
		if ep.VendorID == 0x05AC && ep.ProductID == 0x024F && strings.EqualFold(strings.TrimSpace(ep.Manufacturer), "SONiX") && !handled[vidPid] {
			if ep.UsagePage == 0xFF02 && ep.OutputReportLen == 20 {
				handled[vidPid] = true
				results = append(results, querySonix20ByteKeyboard(ep))
				continue
			}
		}

		// 10) Extended 2.4GHz / USB wireless drivers (Switch Pro, Glorious, ASUS ROG, Keychron, Rapoo, JBL Quantum, Astro, Sony INZONE, Nordic 65B)
		if !handled[vidPid] {
			if dev, ok := tryExtraHIDDrivers(ep); ok {
				handled[vidPid] = true
				results = append(results, dev)
				continue
			}
		}
	}

	// Second pass: detect plugged-in 2.4GHz dongles whose peripherals are currently IDLE/sleeping or use closed protocols
	for _, ep := range endpoints {
		vidPid := fmt.Sprintf("%04X:%04X", ep.VendorID, ep.ProductID)
		if handled[vidPid] {
			continue
		}

		// 8BitDo 2.4GHz receiver/dock (VID 0x2DC8)
		if ep.VendorID == 0x2DC8 && ep.UsagePage >= 0xFF00 {
			handled[vidPid] = true
			name := "8BitDo Wireless Controller"
			if ep.Product != "" && !strings.EqualFold(ep.Product, "IDLE") {
				name = ep.Product
			}
			lvl := -1
			state := StateOffline
			note := "Dock/dongle em espera (IDLE)"
			if !strings.EqualFold(ep.Product, "IDLE") && ep.Product != "" {
				state = StateUnknown
				note = "Conectado via 2.4 GHz"
				if pct, ok := hid.ReadGenericBatteryStrength(ep); ok {
					lvl = pct
					state = StateDischarging
					note = ""
				}
			}
			results = append(results, DeviceBattery{
				ID:          "hid:" + vidPid,
				Name:        name,
				Vendor:      "8BitDo",
				Type:        TypeGamepad,
				Connection:  "2.4 GHz",
				Level:       lvl,
				LastKnown:   lvl,
				State:       state,
				VID:         ep.VendorID,
				PID:         ep.ProductID,
				Protocol:    "8BitDo 2.4G",
				Note:        note,
				LastUpdated: time.Now(),
			})
			continue
		}

		// SONiX 05AC:024F wireless/tri-mode keyboard with UP=0xFF13 (when not matched by 20-byte dongle)
		if ep.VendorID == 0x05AC && ep.ProductID == 0x024F && ep.UsagePage == 0xFF13 && strings.EqualFold(strings.TrimSpace(ep.Manufacturer), "SONiX") {
			handled[vidPid] = true
			name := ep.Product
			if name == "" || strings.EqualFold(name, "Gaming Keyboard") {
				name = "Teclado SONiX Wireless"
			}
			results = append(results, DeviceBattery{
				ID:          "hid:" + vidPid,
				Name:        name,
				Vendor:      "SONiX",
				Type:        TypeKeyboard,
				Connection:  "USB / 2.4 GHz",
				Level:       -1,
				LastKnown:   -1,
				State:       StateUnknown,
				VID:         ep.VendorID,
				PID:         ep.ProductID,
				Protocol:    "SONiX FF13",
				Note:        "Protocolo sem leitura direta em USB (use Bluetooth p/ %)",
				LastUpdated: time.Now(),
			})
			continue
		}
	}

	return results, handled
}

// queryCompxMouse queries Compx/Nordic 17-byte HID mice (ATK, VXE, MCHOSE, Zaopin, Incott, etc.).
func queryCompxMouse(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	dev.Flush()
	now := time.Now()

	name := strings.TrimSpace(ep.Product)
	if name == "" || strings.Contains(strings.ToLower(name), "dongle") {
		if ep.VendorID == 0x373B && ep.ProductID == 0x11D9 {
			name = "ATK / Compx Wireless Mouse (8K)"
		} else if name == "" {
			name = fmt.Sprintf("Compx Wireless Mouse (%04X:%04X)", ep.VendorID, ep.ProductID)
		}
	}

	res := DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        name,
		Vendor:      ep.Manufacturer,
		Type:        TypeMouse,
		Connection:  "2.4 GHz",
		Level:       -1,
		LastKnown:   -1,
		State:       StateSleeping,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "Compx 17B",
		LastUpdated: now,
	}

	// Step 1: Online/awake query (0x08 0x03 ... 0x4A)
	onlineReq := make([]byte, 17)
	onlineReq[0] = 0x08
	onlineReq[1] = 0x03
	onlineReq[16] = 0x4A
	if _, err := dev.Write(onlineReq, 250*time.Millisecond); err != nil {
		return res, false
	}

	awake := true
	if r, err := dev.Read(250 * time.Millisecond); err == nil && len(r) >= 7 && r[0] == 0x08 && r[1] == 0x03 {
		// r[5]==0x01 dongle paired, r[6]==0x01 awake, r[6]==0x00 sleeping
		if r[6] == 0x00 {
			awake = false
		}
	}

	// Smart sleep respect: if dongle already reports the mouse is asleep, skip battery poll to avoid waking it up
	if !awake {
		res.State = StateSleeping
		return res, true
	}

	time.Sleep(40 * time.Millisecond)

	// Step 2: Battery query (0x08 0x04 ... 0x49)
	battReq := make([]byte, 17)
	battReq[0] = 0x08
	battReq[1] = 0x04
	battReq[16] = 0x49
	for retry := 0; retry < 2; retry++ {
		if _, err := dev.Write(battReq, 250*time.Millisecond); err != nil {
			break
		}
		for attempt := 0; attempt < 3; attempt++ {
			resp, err := dev.Read(300 * time.Millisecond)
			if err != nil {
				break
			}
			if len(resp) >= 10 && resp[0] == 0x08 && resp[1] == 0x04 {
				lvl := int(resp[6])
				if lvl >= 0 && lvl <= 100 {
					res.Level = lvl
					res.LastKnown = lvl
					res.VoltageMV = (uint16(resp[8]) << 8) | uint16(resp[9])
					if resp[7] == 1 {
						if lvl >= 100 {
							res.State = StateFull
						} else {
							res.State = StateCharging
						}
					} else {
						res.State = StateDischarging
					}
					return res, true
				}
			}
		}
		time.Sleep(40 * time.Millisecond)
	}

	if !awake {
		res.State = StateSleeping
	} else {
		res.State = StateOffline
	}
	return res, true
}

// queryMCHOSEHeadset queries MCHOSE V9 PRO / S9 PRO / G9 PRO headsets via BLK profile (0x55 0x65 0x01).
func queryMCHOSEHeadset(ep hid.DeviceInfo) DeviceBattery {
	now := time.Now()
	name := strings.TrimSpace(ep.Product)
	if name == "" {
		name = "MCHOSE Headset"
	}

	res := DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        name,
		Vendor:      "MCHOSE",
		Type:        TypeHeadset,
		Connection:  "2.4 GHz",
		Level:       -1,
		LastKnown:   -1,
		State:       StateOffline,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "MCHOSE BLK",
		LastUpdated: now,
	}

	dev, err := hid.Open(ep)
	if err != nil {
		return res
	}
	defer dev.Close()

	dev.Flush()
	req := make([]byte, int(ep.OutputReportLen))
	if len(req) < 3 {
		req = make([]byte, 64)
	}
	req[0] = 0x55
	req[1] = 0x65
	req[2] = 0x01

	if _, err := dev.Write(req, 250*time.Millisecond); err != nil {
		return res
	}

	for attempt := 0; attempt < 3; attempt++ {
		resp, err := dev.Read(350 * time.Millisecond)
		if err != nil {
			break
		}
		if len(resp) >= 4 && resp[0] == 0x55 && resp[1] == 0x65 {
			lvl := int(resp[2])
			st := resp[3]
			if lvl >= 0 && lvl <= 100 {
				res.Level = lvl
				res.LastKnown = lvl
			}
			switch st {
			case 2:
				res.State = StateDischarging
			case 3:
				res.State = StateCharging
			case 4:
				res.State = StateFull
				if res.Level < 0 {
					res.Level = 100
				}
			case 26: // 0x1A standby
				res.State = StateSleeping
			default:
				if res.Level >= 0 {
					res.State = StateDischarging
				}
			}
			break
		}
	}

	return res
}

// queryLogitechHIDPP queries Logitech Unifying / Lightspeed / Bolt receivers via HID++ 2.0.
func queryLogitechHIDPP(ep hid.DeviceInfo) []DeviceBattery {
	dev, err := hid.Open(ep)
	if err != nil {
		return nil
	}
	defer dev.Close()

	var found []DeviceBattery
	now := time.Now()
	swID := byte(0x0A)

	// Device indices: 0xFF (direct Lightspeed/wired) and 1..6 (Unifying/Bolt paired slots)
	indices := []byte{0xFF, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06}
	for _, devIdx := range indices {
		// Look up Unified Battery (0x1004), Battery Status (0x1000), or Battery Voltage (0x1001)
		featIdx, featID := hidppFindFeature(dev, devIdx, swID, []uint16{0x1004, 0x1000, 0x1001})
		if featIdx == 0 {
			continue
		}

		// Query battery (function 1 for 0x1004, function 0 for 0x1000 and 0x1001)
		fn := byte(0x00)
		if featID == 0x1004 {
			fn = 0x10 // function 1 << 4
		}
		resp, ok := hidppRequest(dev, devIdx, featIdx, fn|swID, nil)
		if !ok || len(resp) < 7 {
			continue
		}

		lvl := -1
		state := StateDischarging
		var mv uint16

		switch featID {
		case 0x1004: // Unified Battery: resp[4]=soc(0-100), resp[5]=level_flags, resp[6]=charging_status
			if resp[4] <= 100 {
				lvl = int(resp[4])
			}
			switch resp[6] {
			case 1, 2:
				state = StateCharging
			case 3:
				state = StateFull
			}
		case 0x1000: // Battery Status: resp[4]=discharge_pct, resp[6]=status
			if resp[4] <= 100 {
				lvl = int(resp[4])
			}
			switch resp[6] {
			case 1, 2:
				state = StateCharging
			case 3:
				state = StateFull
			}
		case 0x1001: // Battery Voltage: resp[4..5]=mV big-endian
			mv = (uint16(resp[4]) << 8) | uint16(resp[5])
			lvl = voltageToLiIonPercent(mv)
			if resp[6]&0x80 != 0 {
				state = StateCharging
			}
		}

		if lvl < 0 {
			continue
		}

		name := strings.TrimSpace(ep.Product)
		if name == "" {
			name = "Logitech Wireless"
		}
		if devIdx != 0xFF {
			name = fmt.Sprintf("%s #%d", name, devIdx)
		}

		found = append(found, DeviceBattery{
			ID:          fmt.Sprintf("hidpp:%04X:%04X:%02X", ep.VendorID, ep.ProductID, devIdx),
			Name:        name,
			Vendor:      "Logitech",
			Type:        guessDeviceType(name),
			Connection:  "2.4 GHz (HID++)",
			Level:       lvl,
			LastKnown:   lvl,
			State:       state,
			VoltageMV:   mv,
			VID:         ep.VendorID,
			PID:         ep.ProductID,
			Protocol:    fmt.Sprintf("HID++ 2.0 (0x%04X)", featID),
			LastUpdated: now,
		})
	}

	return found
}

func hidppFindFeature(dev *hid.Device, devIdx, swID byte, candidates []uint16) (byte, uint16) {
	for _, featID := range candidates {
		params := []byte{byte(featID >> 8), byte(featID & 0xFF), 0x00}
		resp, ok := hidppRequest(dev, devIdx, 0x00, 0x00|swID, params)
		if ok && len(resp) >= 5 && resp[4] != 0 {
			return resp[4], featID
		}
	}
	return 0, 0
}

func hidppRequest(dev *hid.Device, devIdx, featIdx, funcSw byte, params []byte) ([]byte, bool) {
	reportLen := int(dev.Info.OutputReportLen)
	reportID := byte(0x11)
	if reportLen == 7 {
		reportID = 0x10
	} else {
		reportLen = 20
	}
	pkt := make([]byte, reportLen)
	pkt[0] = reportID
	pkt[1] = devIdx
	pkt[2] = featIdx
	pkt[3] = funcSw
	copy(pkt[4:], params)

	dev.Flush()
	if _, err := dev.Write(pkt, 200*time.Millisecond); err != nil {
		return nil, false
	}

	for i := 0; i < 4; i++ {
		resp, err := dev.Read(200 * time.Millisecond)
		if err != nil {
			return nil, false
		}
		if len(resp) < 7 {
			continue
		}
		if resp[1] != devIdx {
			continue
		}
		if resp[2] == 0x8F || resp[2] == 0xFF { // HID++ error
			return nil, false
		}
		if resp[2] == featIdx && (resp[3]&0x0F) == (funcSw&0x0F) {
			return resp, true
		}
	}
	return nil, false
}

// queryRazerWireless queries Razer 2.4GHz dongles using the 90-byte feature report protocol.
func queryRazerWireless(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.OpenFeature(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	// Command 0x07 0x80: Get Battery Level (0..255 -> 0..100%)
	battResp, ok := razerCommand(dev, 0x07, 0x80, 0x02)
	if !ok {
		return DeviceBattery{}, false
	}
	rawLevel := int(battResp[10]) // ReportID(1) + Header(8) + arg0(1) + arg1(level)
	lvl := (rawLevel * 100) / 255
	if lvl > 100 {
		lvl = 100
	}

	state := StateDischarging
	if chgResp, ok := razerCommand(dev, 0x07, 0x84, 0x02); ok {
		if chgResp[10] == 1 {
			if lvl >= 100 {
				state = StateFull
			} else {
				state = StateCharging
			}
		}
	}

	name := strings.TrimSpace(ep.Product)
	if name == "" {
		name = fmt.Sprintf("Razer Wireless (%04X)", ep.ProductID)
	}

	return DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        name,
		Vendor:      "Razer",
		Type:        guessDeviceType(name),
		Connection:  "2.4 GHz",
		Level:       lvl,
		LastKnown:   lvl,
		State:       state,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "Razer HID",
		LastUpdated: time.Now(),
	}, true
}

func razerCommand(dev *hid.Device, cmdClass, cmdID, dataSize byte) ([]byte, bool) {
	// 91 bytes = 1 byte Report ID (0x00) + 90 byte Razer report
	pkt := make([]byte, 91)
	pkt[0] = 0x00
	pkt[1] = 0x00 // status
	pkt[2] = 0x1F // transaction ID (0x1F or 0x3F)
	pkt[6] = dataSize
	pkt[7] = cmdClass
	pkt[8] = cmdID

	var crc byte
	for i := 3; i < 89; i++ {
		crc ^= pkt[i]
	}
	pkt[89] = crc

	if err := dev.SetFeature(pkt); err != nil {
		return nil, false
	}
	time.Sleep(35 * time.Millisecond)
	resp, err := dev.GetFeature(0x00)
	if err != nil || len(resp) < 12 || resp[1] != 0x02 { // 0x02 = success
		return nil, false
	}
	return resp, true
}

// queryHyperXHeadset supports common HyperX wireless headsets (Cloud II / Alpha / Flight / III).
func queryHyperXHeadset(ep hid.DeviceInfo) (DeviceBattery, bool) {
	if ep.OutputReportLen < 20 || ep.InputReportLen < 20 {
		return DeviceBattery{}, false
	}
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	dev.Flush()
	// Cloud II Wireless / Alpha Wireless query: 0x06 0xFF 0xBB 0x02
	req := make([]byte, int(ep.OutputReportLen))
	req[0] = 0x06
	req[1] = 0xFF
	req[2] = 0xBB
	req[3] = 0x02
	if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
		return DeviceBattery{}, false
	}
	resp, err := dev.Read(250 * time.Millisecond)
	if err != nil || len(resp) < 8 || resp[0] != 0x06 {
		return DeviceBattery{}, false
	}
	lvl := int(resp[7])
	if lvl < 0 || lvl > 100 {
		return DeviceBattery{}, false
	}

	name := strings.TrimSpace(ep.Product)
	if name == "" {
		name = "HyperX Wireless Headset"
	}
	return DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        name,
		Vendor:      "HyperX",
		Type:        TypeHeadset,
		Connection:  "2.4 GHz",
		Level:       lvl,
		LastKnown:   lvl,
		State:       StateDischarging,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "HyperX HID",
		LastUpdated: time.Now(),
	}, true
}

// querySteelSeries supports common SteelSeries wireless headsets (Arctis / Nova) via 0x06 0xB0.
func querySteelSeries(ep hid.DeviceInfo) (DeviceBattery, bool) {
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
	req[0] = 0x06
	req[1] = 0xB0
	if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
		return DeviceBattery{}, false
	}
	resp, err := dev.Read(250 * time.Millisecond)
	if err != nil || len(resp) < 5 || resp[0] != 0x06 || resp[1] != 0xB0 {
		return DeviceBattery{}, false
	}
	lvl := int(resp[2])
	if lvl > 100 {
		return DeviceBattery{}, false
	}
	state := StateDischarging
	if resp[3] == 1 {
		state = StateCharging
	}

	name := strings.TrimSpace(ep.Product)
	if name == "" {
		name = "SteelSeries Wireless"
	}
	return DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        name,
		Vendor:      "SteelSeries",
		Type:        guessDeviceType(name),
		Connection:  "2.4 GHz",
		Level:       lvl,
		LastKnown:   lvl,
		State:       state,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "SteelSeries HID",
		LastUpdated: time.Now(),
	}, true
}

// queryCorsair supports common Corsair wireless headsets (HS70 / Void) via 0xC9 0x64.
func queryCorsair(ep hid.DeviceInfo) (DeviceBattery, bool) {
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
		state = StateCharging
	}

	name := strings.TrimSpace(ep.Product)
	if name == "" {
		name = "Corsair Wireless"
	}
	return DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        name,
		Vendor:      "Corsair",
		Type:        guessDeviceType(name),
		Connection:  "2.4 GHz",
		Level:       lvl,
		LastKnown:   lvl,
		State:       state,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "Corsair HID",
		LastUpdated: time.Now(),
	}, true
}

// querySonix20ByteKeyboard handles Aula/Ajazz/SONiX 20-byte 0x13 0x4A 2.4GHz keyboard dongles.
func querySonix20ByteKeyboard(ep hid.DeviceInfo) DeviceBattery {
	now := time.Now()
	name := strings.TrimSpace(ep.Product)
	if name == "" || strings.EqualFold(name, "Gaming Keyboard") {
		name = "Teclado Wireless 2.4 GHz"
	}
	res := DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        name,
		Vendor:      "SONiX",
		Type:        TypeKeyboard,
		Connection:  "2.4 GHz",
		Level:       -1,
		LastKnown:   -1,
		State:       StateSleeping,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "SONiX 20B",
		LastUpdated: now,
	}

	dev, err := hid.Open(ep)
	if err != nil {
		return res
	}
	defer dev.Close()

	dev.Flush()
	req := make([]byte, 20)
	req[0] = 0x13
	req[1] = 0x4A
	req[19] = byte((0x13 + 0x4A) & 0xFF)
	if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
		return res
	}
	resp, err := dev.Read(300 * time.Millisecond)
	if err == nil && len(resp) >= 7 && resp[0] == 0x13 && (resp[1]&0x7F) == 0x4A {
		lvl := int(resp[5])
		if lvl >= 0 && lvl <= 100 {
			res.Level = lvl
			res.LastKnown = lvl
			if resp[6] == 0x10 {
				if lvl >= 100 {
					res.State = StateFull
				} else {
					res.State = StateCharging
				}
			} else {
				res.State = StateDischarging
			}
		}
	}
	return res
}

func voltageToLiIonPercent(mv uint16) int {
	if mv <= 3300 {
		return 0
	}
	if mv >= 4200 {
		return 100
	}
	return int((uint32(mv-3300) * 100) / 900)
}

// querySonyController reads Sony DualSense (0CE6/0DF2) and DualShock 4 (05C4/09CC/0BA0) HID battery reports.
func querySonyController(ep hid.DeviceInfo) (DeviceBattery, bool) {
	var name string
	isDualSense := false
	switch ep.ProductID {
	case 0x0CE6:
		name = "DualSense Controller"
		isDualSense = true
	case 0x0DF2:
		name = "DualSense Edge"
		isDualSense = true
	case 0x05C4, 0x09CC, 0x0BA0:
		name = "DualShock 4"
	default:
		return DeviceBattery{}, false
	}

	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	// Read a fresh input report (USB 64B or Bluetooth 78B)
	resp, err := dev.Read(250 * time.Millisecond)
	if err != nil || len(resp) < 35 {
		return DeviceBattery{}, false
	}

	var lvl int
	state := StateDischarging
	conn := "USB"

	if isDualSense {
		// DualSense: USB Report ID 0x01 (byte 53 = batt), BT Report ID 0x31 (byte 54 = batt)
		var b byte
		if resp[0] == 0x01 && len(resp) > 53 {
			b = resp[53]
			conn = "USB"
		} else if resp[0] == 0x31 && len(resp) > 54 {
			b = resp[54]
			conn = "Bluetooth"
		} else {
			return DeviceBattery{}, false
		}
		rawLvl := int(b & 0x0F)
		chgNib := (b >> 4) & 0x0F
		lvl = rawLvl*10 + 5
		if lvl > 100 {
			lvl = 100
		}
		switch chgNib {
		case 0x01:
			state = StateCharging
		case 0x02:
			state = StateFull
			lvl = 100
		}
	} else {
		// DualShock 4: USB Report ID 0x01 (byte 30), BT Report ID 0x11 (byte 32)
		var b byte
		if resp[0] == 0x01 && len(resp) > 30 {
			b = resp[30]
			conn = "USB"
		} else if resp[0] == 0x11 && len(resp) > 32 {
			b = resp[32]
			conn = "Bluetooth"
		} else {
			return DeviceBattery{}, false
		}
		cable := (b & 0x10) != 0
		rawLvl := int(b & 0x0F)
		if cable {
			if rawLvl >= 10 {
				state = StateFull
				lvl = 100
			} else {
				state = StateCharging
				lvl = rawLvl * 10
			}
		} else {
			lvl = rawLvl*10 + 5
			if lvl > 100 {
				lvl = 100
			}
		}
	}

	return DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        name,
		Vendor:      "Sony",
		Type:        TypeGamepad,
		Connection:  conn,
		Level:       lvl,
		LastKnown:   lvl,
		State:       state,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "Sony HID",
		LastUpdated: time.Now(),
	}, true
}
