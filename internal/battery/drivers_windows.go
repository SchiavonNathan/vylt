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
	return DefaultDriverRegistry().Scan(endpoints)
}

// isCompxWiredEndpoint detects whether a Compx 17B endpoint is a mouse connected
// directly over USB cable (e.g., "ATK A9 Air") rather than a 2.4 GHz wireless dongle.
func isCompxWiredEndpoint(ep hid.DeviceInfo, charging bool) bool {
	prodLow := strings.ToLower(strings.TrimSpace(ep.Product))
	if prodLow == "" {
		return false
	}
	if strings.Contains(prodLow, "dongle") || strings.Contains(prodLow, "receiver") || strings.Contains(prodLow, "2.4g") {
		return false
	}
	if strings.Contains(prodLow, "wired") || strings.Contains(prodLow, "cable") || strings.Contains(prodLow, "usb") {
		return true
	}
	return charging
}

// parseCompxBatteryReply decodes a 17-byte Compx battery response (0x08 0x04).
// Unpopulated dongle replies (level == 0 and voltage < 2500 mV) are rejected so
// waking/unlinked mice never flash a bogus 0% reading.
func parseCompxBatteryReply(resp []byte) (lvl int, state ChargeState, mv uint16, charging bool, ok bool) {
	if len(resp) < 10 || resp[0] != 0x08 || resp[1] != 0x04 {
		return -1, StateUnknown, 0, false, false
	}
	raw := int(resp[6])
	if raw < 0 || raw > 100 {
		return -1, StateUnknown, 0, false, false
	}
	charging = resp[7] == 1
	mv = (uint16(resp[8]) << 8) | uint16(resp[9])

	if raw == 0 && mv < 2500 {
		return -1, StateSleeping, 0, false, false
	}

	lvl = raw
	if charging {
		if lvl == 0 {
			lvl = -1
			state = StateCharging
		} else if lvl >= 100 {
			state = StateFull
		} else {
			state = StateCharging
		}
	} else {
		state = StateDischarging
	}
	return lvl, state, mv, charging, true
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
	if known := knownModelName(ep.VendorID, ep.ProductID); known != "" {
		name = known
	} else if name == "" || strings.Contains(strings.ToLower(name), "dongle") || strings.EqualFold(name, "2.4G Wireless Receiver") {
		name = fmt.Sprintf("Compx Wireless Mouse (%04X:%04X)", ep.VendorID, ep.ProductID)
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
			if lvl, state, mv, charging, ok := parseCompxBatteryReply(resp); ok {
				res.Level = lvl
				if lvl >= 0 {
					res.LastKnown = lvl
				}
				res.VoltageMV = mv
				res.State = state
				if isCompxWiredEndpoint(ep, charging) {
					res.Connection = "USB"
				}
				res.DPI, res.PollingRateHz = queryCompxTelemetry(dev)
				return res, true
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

// parseMCHOSEHeadsetReply decodes an MCHOSE BLK profile reply (`0x55 0x65 <level> <state>`).
// Standby (0x1A) and offline (0x00) replies return Level=-1 so cached battery is preserved
// instead of being overwritten with a bogus 0%.
func parseMCHOSEHeadsetReply(resp []byte) (lvl int, state ChargeState, ok bool) {
	if len(resp) < 4 || resp[0] != 0x55 || resp[1] != 0x65 {
		return -1, StateUnknown, false
	}
	raw := int(resp[2])
	st := resp[3]
	switch st {
	case 0:
		return -1, StateOffline, true
	case 26: // 0x1A standby
		return -1, StateSleeping, true
	case 4:
		if raw > 0 && raw <= 100 {
			return raw, StateFull, true
		}
		return 100, StateFull, true
	case 3:
		if raw >= 100 && raw <= 100 {
			return 100, StateFull, true
		}
		if raw > 0 && raw < 100 {
			return raw, StateCharging, true
		}
		return -1, StateCharging, true
	case 2:
		if raw >= 0 && raw <= 100 {
			return raw, StateDischarging, true
		}
		return -1, StateDischarging, true
	default:
		if raw > 0 && raw <= 100 {
			return raw, StateDischarging, true
		}
		return -1, StateOffline, true
	}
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
		if lvl, state, ok := parseMCHOSEHeadsetReply(resp); ok {
			res.Level = lvl
			if lvl >= 0 {
				res.LastKnown = lvl
			}
			res.State = state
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
		// Look up Unified Battery (0x1004), Battery Status (0x1000), Battery Voltage (0x1001),
		// or Audio ADC Measurement (0x1F20 — used by G733 / G535 / G Pro X / G Pro X 2 / G935 / G533).
		featIdx, featID := hidppFindFeature(dev, devIdx, swID, []uint16{0x1004, 0x1000, 0x1001, 0x1F20})
		if featIdx == 0 {
			continue
		}

		// Query battery (function 1 for 0x1004, function 0 for 0x1000, 0x1001, and 0x1F20)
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
		case 0x1F20: // Audio ADC Battery Voltage (Logitech G Headsets)
			if pLvl, pState, pMV, ok2 := parseLogitechADC1F20(resp); ok2 {
				lvl = pLvl
				state = pState
				mv = pMV
			}
		}

		if lvl < 0 {
			continue
		}

		name := hidppReadDeviceName(dev, devIdx, swID)
		if name == "" {
			if known := knownModelName(ep.VendorID, ep.ProductID); known != "" {
				name = known
			}
		}
		if name == "" {
			name = strings.TrimSpace(ep.Product)
		}
		if name == "" {
			name = "Logitech Wireless"
		}
		if devIdx != 0xFF && strings.Contains(strings.ToLower(name), "receiver") {
			name = fmt.Sprintf("%s #%d", name, devIdx)
		}

		devType := guessDeviceType(name)
		if featID == 0x1F20 && devType == TypeOther {
			devType = TypeHeadset
		}

		var dpi, rateHz uint16
		if devType == TypeMouse {
			dpi, rateHz = queryLogitechHIDPPTelemetry(dev, devIdx, swID)
		}

		found = append(found, DeviceBattery{
			ID:            fmt.Sprintf("hidpp:%04X:%04X:%02X", ep.VendorID, ep.ProductID, devIdx),
			Name:          name,
			Vendor:        "Logitech",
			Type:          devType,
			Connection:    "2.4 GHz (HID++)",
			Level:         lvl,
			LastKnown:     lvl,
			ConfirmedAt:   now,
			State:         state,
			VoltageMV:     mv,
			DPI:           dpi,
			PollingRateHz: rateHz,
			VID:           ep.VendorID,
			PID:           ep.ProductID,
			Protocol:      fmt.Sprintf("HID++ 2.0 (0x%04X)", featID),
			LastUpdated:   now,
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
	// Razer 2.4 GHz receivers return rawLevel == 0 when the peripheral is asleep/powered off.
	lastKnown := lvl
	if rawLevel == 0 {
		lvl = -1
		lastKnown = -1
		if state == StateDischarging {
			state = StateSleeping
		}
	}

	name := strings.TrimSpace(ep.Product)
	if name == "" {
		name = fmt.Sprintf("Razer Wireless (%04X)", ep.ProductID)
	}

	devType := guessDeviceType(name)
	var dpi, rateHz uint16
	if devType == TypeMouse && lvl >= 0 {
		dpi, rateHz = queryRazerTelemetry(dev)
	}

	return DeviceBattery{
		ID:            fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:          name,
		Vendor:        "Razer",
		Type:          devType,
		Connection:    "2.4 GHz",
		Level:         lvl,
		LastKnown:     lastKnown,
		State:         state,
		DPI:           dpi,
		PollingRateHz: rateHz,
		VID:           ep.VendorID,
		PID:           ep.ProductID,
		Protocol:      "Razer HID",
		LastUpdated:   time.Now(),
	}, true
}

func razerCommand(dev *hid.Device, cmdClass, cmdID, dataSize byte) ([]byte, bool) {
	return razerCommandWithArgs(dev, cmdClass, cmdID, dataSize)
}

func razerCommandWithArgs(dev *hid.Device, cmdClass, cmdID, dataSize byte, args ...byte) ([]byte, bool) {
	// 91 bytes = 1 byte Report ID (0x00) + 90 byte Razer report.
	// Try transaction ID 0x1F (classic wireless) then 0x3F (HyperPolling 8K / Viper V3 Pro / DeathAdder V3 Pro / modern headsets).
	for _, txID := range []byte{0x1F, 0x3F} {
		pkt := make([]byte, 91)
		pkt[0] = 0x00
		pkt[1] = 0x00 // status
		pkt[2] = txID
		pkt[6] = dataSize
		pkt[7] = cmdClass
		pkt[8] = cmdID
		for i, a := range args {
			if 9+i < 89 {
				pkt[9+i] = a
			}
		}

		var crc byte
		for i := 3; i < 89; i++ {
			crc ^= pkt[i]
		}
		pkt[89] = crc

		if err := dev.SetFeature(pkt); err != nil {
			continue
		}
		time.Sleep(35 * time.Millisecond)
		resp, err := dev.GetFeature(0x00)
		if err == nil && len(resp) >= 12 && resp[1] == 0x02 { // 0x02 = success
			return resp, true
		}
	}
	return nil, false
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
		charging := resp[6] == 0x10
		if lvl > 0 && lvl <= 100 {
			res.Level = lvl
			res.LastKnown = lvl
			if charging {
				if lvl >= 100 {
					res.State = StateFull
				} else {
					res.State = StateCharging
				}
			} else {
				res.State = StateDischarging
			}
		} else if lvl == 0 && charging {
			res.State = StateCharging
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
