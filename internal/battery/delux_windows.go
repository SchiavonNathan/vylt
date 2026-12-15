//go:build windows

package battery

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"vylt/internal/hid"
)

const (
	deluxTelinkVID    uint16 = 0x248A
	deluxM800CablePID uint16 = 0x5B2E
	deluxM800RxPID    uint16 = 0x5B2F
	deluxM800ReportID byte   = 0x0C

	deluxShinetekVID    uint16 = 0x1A2C
	deluxM400RxPID      uint16 = 0x8FFF
	deluxM400CablePID   uint16 = 0x9046
	machenikeM7CablePID uint16 = 0x9016

	xentaVID           uint16 = 0x1D57
	xentaRxPID         uint16 = 0xFA60
	xentaRx8KPID       uint16 = 0xFA65
	deluxM900CablePID  uint16 = 0xFA24
	xentaCableFA61PID  uint16 = 0xFA61
	xentaCableNovaPID  uint16 = 0x2015
	deluxDock2027PID   uint16 = 0x2027
	bekenAresonVID     uint16 = 0x25A7

	xentaStateBattery  byte = 0x01
	xentaStateFull     byte = 0x02
	xentaStateCharging byte = 0x03
)

var deluxM800Seq atomic.Uint32

// deluxM800Reading is the parsed result of a Delux M800 / M800 Pro (M802) INFO feature reply.
type deluxM800Reading struct {
	Linked   bool
	Level    int // 0..100, or -1 when unknown/suppressed while charging
	Charging bool
	Full     bool
	Model    [4]byte
}

func isDeluxProductHint(product, manufacturer string) bool {
	lower := strings.ToLower(strings.TrimSpace(product + " " + manufacturer))
	if lower == "" {
		return false
	}
	return strings.Contains(lower, "delux") ||
		strings.Contains(lower, "m400") ||
		strings.Contains(lower, "m500") ||
		strings.Contains(lower, "m600") ||
		strings.Contains(lower, "m700") ||
		strings.Contains(lower, "m800") ||
		strings.Contains(lower, "m900")
}

func isDeluxM800Endpoint(ep hid.DeviceInfo) bool {
	if ep.VendorID != deluxTelinkVID {
		return false
	}
	if ep.UsagePage != 0xFF00 || (ep.Usage != 0x0001 && ep.Usage != 0x0000) || ep.FeatureReportLen < 33 {
		return false
	}
	if ep.ProductID == deluxM800CablePID || ep.ProductID == deluxM800RxPID {
		return true
	}
	return isDeluxProductHint(ep.Product, ep.Manufacturer)
}

// parseDeluxM800Info decodes a 33-byte Feature Report 0x0C INFO (0x20) reply from a
// Delux M800 / M800 Pro (M802) or Ninjutso Sora (248A:5B2E cable / 248A:5B2F receiver).
func parseDeluxM800Info(r []byte) (deluxM800Reading, bool) {
	if len(r) < 20 || r[0] != deluxM800ReportID || r[2] != 0x20 || r[3] != 0x00 || r[18] > 100 || r[19] > 2 {
		return deluxM800Reading{}, false
	}
	linked := (r[6] != 0 && (r[18] > 0 || r[19] != 0)) || r[18] > 0
	charging := linked && r[19] != 0
	full := linked && r[19] == 2

	level := -1
	switch r[19] {
	case 2:
		if linked {
			level = 100
		}
	case 1:
		// While charging, the mouse ADC measures charger voltage and reports a bogus 100% (0x64).
		// Suppress the level until full (state == 2) or discharging (state == 0).
		level = -1
	default:
		if linked && r[18] > 0 {
			level = int(r[18])
		}
	}

	return deluxM800Reading{
		Linked:   linked,
		Level:    level,
		Charging: charging,
		Full:     full,
		Model:    [4]byte{r[8], r[9], r[10], r[11]},
	}, true
}

func deluxM800ModelName(product string, model [4]byte) (name, vendor string) {
	lowerProd := strings.ToLower(strings.TrimSpace(product))
	if strings.Contains(lowerProd, "sora") {
		return "Ninjutso Sora", "Ninjutso"
	}
	if strings.Contains(lowerProd, "m400") {
		return "Delux M400", "Delux"
	}
	if strings.Contains(lowerProd, "m600") {
		return "Delux M600", "Delux"
	}
	if strings.Contains(lowerProd, "m500") {
		return "Delux M500", "Delux"
	}
	if strings.Contains(lowerProd, "m700") {
		return "Delux M700", "Delux"
	}
	tag := strings.TrimRight(string(model[:]), "\x00 ")
	switch strings.ToUpper(tag) {
	case "M400":
		return "Delux M400", "Delux"
	case "M500":
		return "Delux M500", "Delux"
	case "M600":
		return "Delux M600", "Delux"
	case "M700":
		return "Delux M700", "Delux"
	case "M800":
		return "Delux M800", "Delux"
	case "M802":
		return "Delux M800 Pro", "Delux"
	case "M900":
		return "Delux M900 Pro", "Delux"
	default:
		if strings.HasPrefix(strings.ToUpper(tag), "M") && len(tag) >= 4 {
			return "Delux " + tag, "Delux"
		}
		return "Delux M800 Pro", "Delux"
	}
}

// queryDeluxM800 polls a Delux M800 / M800 Pro (248A:5B2E cable or 248A:5B2F receiver)
// using the read-only INFO feature command (0x0C 0x01 0x20 0x00 <seq>).
func queryDeluxM800(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.OpenFeature(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	var (
		reading deluxM800Reading
		gotAny  bool
	)
	for attempt := 0; attempt < 3; attempt++ {
		seq := byte(deluxM800Seq.Add(1))
		req := make([]byte, int(ep.FeatureReportLen))
		if len(req) < 33 {
			req = make([]byte, 33)
		}
		req[0] = deluxM800ReportID
		req[1] = 0x01
		req[2] = 0x20
		req[3] = 0x00
		req[4] = seq

		if err := dev.SetFeature(req); err != nil {
			continue
		}
		time.Sleep(20 * time.Millisecond)
		resp, err := dev.GetFeature(deluxM800ReportID)
		if err != nil {
			continue
		}
		parsed, ok := parseDeluxM800Info(resp)
		if !ok {
			continue
		}
		reading = parsed
		gotAny = true
		if parsed.Linked {
			break
		}
	}

	if !gotAny {
		return DeviceBattery{}, false
	}

	lowerProd := strings.ToLower(strings.TrimSpace(ep.Product))
	isCable := ep.ProductID == deluxM800CablePID || strings.Contains(lowerProd, "wired") || strings.Contains(lowerProd, "cable")
	isReceiver := !isCable
	// If the USB cable endpoint reports unlinked, let the 2.4 GHz receiver answer instead.
	if !isReceiver && !reading.Linked {
		return DeviceBattery{}, false
	}

	now := time.Now()
	name, vendor := deluxM800ModelName(ep.Product, reading.Model)
	conn := "2.4 GHz"
	if !isReceiver {
		conn = "USB"
	}

	state := StateSleeping
	var confirmedAt time.Time
	if reading.Linked {
		confirmedAt = now
		switch {
		case reading.Full:
			state = StateFull
		case reading.Charging:
			state = StateCharging
		default:
			state = StateDischarging
		}
	}

	devID := fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID)
	if ep.ProductID == deluxM800CablePID || ep.ProductID == deluxM800RxPID {
		devID = "hid:248A:M800"
	}

	return DeviceBattery{
		ID:          devID,
		Name:        name,
		Vendor:      vendor,
		Type:        TypeMouse,
		Connection:  conn,
		Level:       reading.Level,
		LastKnown:   reading.Level,
		ConfirmedAt: confirmedAt,
		State:       state,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "Delux M800 HID",
		LastUpdated: now,
	}, true
}

// -----------------------------------------------------------------------------
// Delux M400 / Machenike M7 Pro (Shinetek / Semico 1A2C:8FFF 2.4G, 1A2C:9046 USB)
// 65-byte vendor Interrupt OUT/IN protocol on UsagePage 0xFF02 / Usage 0x0002.
// -----------------------------------------------------------------------------

type deluxShinetekReading struct {
	Linked   bool
	Level    int // 0..100, or -1 when sleeping/unlinked
	Charging bool
	Full     bool
	Status   byte
}

func isDeluxShinetekEndpoint(ep hid.DeviceInfo) bool {
	if ep.VendorID != deluxShinetekVID {
		return false
	}
	if ep.UsagePage != 0xFF02 || ep.Usage != 0x0002 || ep.InputReportLen != 65 || ep.OutputReportLen != 65 {
		return false
	}
	return ep.ProductID == deluxM400RxPID ||
		ep.ProductID == deluxM400CablePID ||
		ep.ProductID == machenikeM7CablePID
}

func buildDeluxShinetekQuery(pid uint16) []byte {
	req := make([]byte, 65)
	req[0] = 0x00 // HID Report ID
	if pid == deluxM400RxPID {
		// 2.4 GHz dongle battery/status poll: BB AA 99 88 09 FD
		req[1] = 0xBB
		req[2] = 0xAA
		req[3] = 0x99
		req[4] = 0x88
		req[5] = 0x09
		req[6] = 0xFD
	} else {
		// Wired USB battery/status poll: 08 FD
		req[1] = 0x08
		req[2] = 0xFD
	}
	return req
}

// parseDeluxShinetekReply decodes a 65-byte (with Report ID 0x00) or 64-byte reply
// from a Shinetek/Semico 1A2C mouse (`AA 55 CC 33 <b4> <level> <status>`).
func parseDeluxShinetekReply(resp []byte) (deluxShinetekReading, bool) {
	offset := 0
	if len(resp) >= 8 && resp[0] == 0x00 && resp[1] == 0xAA {
		offset = 1
	}
	if len(resp) < offset+7 {
		return deluxShinetekReading{}, false
	}
	p := resp[offset:]
	if p[0] != 0xAA || p[1] != 0x55 || p[2] != 0xCC || p[3] != 0x33 {
		return deluxShinetekReading{}, false
	}

	rawLevel := p[5]
	status := p[6]
	if status == 0x00 {
		return deluxShinetekReading{
			Linked: false,
			Level:  -1,
			Status: status,
		}, true
	}
	if rawLevel > 100 {
		return deluxShinetekReading{}, false
	}

	charging := status == 0x03
	full := charging && rawLevel >= 100
	return deluxShinetekReading{
		Linked:   true,
		Level:    int(rawLevel),
		Charging: charging,
		Full:     full,
		Status:   status,
	}, true
}

func deluxShinetekModelInfo(ep hid.DeviceInfo) (name, vendor, devID string) {
	prodTrim := strings.TrimSpace(ep.Product)
	prodLower := strings.ToLower(prodTrim)

	if ep.ProductID == machenikeM7CablePID || strings.Contains(prodLower, "machenike") {
		return "Machenike M7 Pro", "Machenike", "hid:1A2C:M7PRO"
	}
	if ep.ProductID == deluxM400CablePID || strings.Contains(prodLower, "m400") {
		return "Delux M400", "Delux", "hid:1A2C:M400"
	}
	if prodTrim != "" && !strings.EqualFold(prodTrim, "USB Composite Device") && !strings.EqualFold(prodTrim, "2.4G Wireless Receiver") {
		return prodTrim, "Delux", fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID)
	}
	return "Delux M400", "Delux", "hid:1A2C:M400"
}

// queryDeluxShinetek polls a Delux M400 / Machenike M7 Pro (1A2C:8FFF 2.4 GHz or
// 1A2C:9046 / 1A2C:9016 USB) on UsagePage 0xFF02 / Usage 0x0002.
func queryDeluxShinetek(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.Open(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	req := buildDeluxShinetekQuery(ep.ProductID)
	var (
		reading deluxShinetekReading
		gotAny  bool
	)
	for attempt := 0; attempt < 2; attempt++ {
		dev.Flush()
		if _, err := dev.Write(req, 250*time.Millisecond); err != nil {
			continue
		}
		resp, err := dev.Read(350 * time.Millisecond)
		if err != nil {
			continue
		}
		parsed, ok := parseDeluxShinetekReply(resp)
		if !ok {
			continue
		}
		reading = parsed
		gotAny = true
		if parsed.Linked {
			break
		}
	}

	if !gotAny {
		return DeviceBattery{}, false
	}

	isCable := ep.ProductID == deluxM400CablePID || ep.ProductID == machenikeM7CablePID
	if isCable && !reading.Linked {
		return DeviceBattery{}, false
	}

	now := time.Now()
	name, vendor, devID := deluxShinetekModelInfo(ep)
	conn := "2.4 GHz"
	if isCable || reading.Status == 0x03 {
		conn = "USB"
	}

	state := StateSleeping
	var confirmedAt time.Time
	if reading.Linked {
		confirmedAt = now
		switch {
		case reading.Full:
			state = StateFull
		case reading.Charging:
			state = StateCharging
		default:
			state = StateDischarging
		}
	}

	return DeviceBattery{
		ID:          devID,
		Name:        name,
		Vendor:      vendor,
		Type:        TypeMouse,
		Connection:  conn,
		Level:       reading.Level,
		LastKnown:   reading.Level,
		ConfirmedAt: confirmedAt,
		State:       state,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "Delux M400 HID",
		LastUpdated: now,
	}, true
}

// -----------------------------------------------------------------------------
// Delux M900 Pro & LXDDZ / Xenta 1D57 passive Input Report 0x03 family
// (Delux M900 Pro, M900 / M-series 1D57 models, Attack Shark X3/X6/X8/X11/V3/V6/R1,
// Inphic IN10, IO Nova SE, ARDOR GAMING Fury V2, DELL MS420DS)
// -----------------------------------------------------------------------------

type xentaFrame struct {
	Model byte
	Level int
	State byte
}

func isXentaMousePID(pid uint16) bool {
	if pid == xentaRxPID || pid == xentaRx8KPID || pid == deluxM900CablePID || pid == xentaCableFA61PID || pid == xentaCableNovaPID || pid == deluxDock2027PID {
		return true
	}
	// Delux M-series wired PIDs registered in DELUX.exe (1D57:FA71..FA79)
	if pid >= 0xFA71 && pid <= 0xFA79 {
		return true
	}
	return false
}

func isXentaReceiverPID(pid uint16) bool {
	return pid == xentaRxPID || pid == xentaRx8KPID
}

func isXentaReceiverEndpoint(ep hid.DeviceInfo) bool {
	if isXentaReceiverPID(ep.ProductID) {
		return true
	}
	// Known wired/cable PIDs
	if ep.ProductID == deluxM900CablePID || ep.ProductID == xentaCableFA61PID || ep.ProductID == xentaCableNovaPID ||
		(ep.ProductID >= 0xFA71 && ep.ProductID <= 0xFA79) {
		return false
	}
	// Unlisted Delux M400 / M-series wireless receivers matched by product string
	lower := strings.ToLower(strings.TrimSpace(ep.Product))
	if strings.Contains(lower, "wired") || strings.Contains(lower, "cable") {
		return false
	}
	return isDeluxProductHint(ep.Product, ep.Manufacturer)
}

func isXentaCandidateEndpoint(ep hid.DeviceInfo) bool {
	if ep.InputReportLen < 5 {
		return false
	}
	isDeluxHint := isDeluxProductHint(ep.Product, ep.Manufacturer)
	if ep.VendorID == xentaVID {
		if ep.UsagePage == 0x000A {
			return isXentaMousePID(ep.ProductID) || isDeluxHint
		}
		// Some Delux M-series / OpenMouse revisions expose passive reports on UsagePage 0x000B
		if ep.UsagePage == 0x000B && isDeluxHint {
			return true
		}
		return false
	}
	if ep.VendorID == bekenAresonVID && (ep.UsagePage == 0x000A || ep.UsagePage == 0x000B) && isDeluxHint {
		return true
	}
	return false
}

// parseXentaFrame decodes one passive 5-byte Input Report 0x03 frame (`03 <model> <event> <b3> <b4>`).
func parseXentaFrame(r []byte) (xentaFrame, bool) {
	if len(r) < 5 || r[0] != 0x03 {
		return xentaFrame{}, false
	}
	model := r[1]
	event := r[2]

	// ARDOR GAMING Fury V2 sends quarter tiers in the high nibble of byte 3 when model == 0x00 and b3 >= 0x10.
	if model == 0x00 && event == 0x40 && r[3] >= 0x10 {
		var pct int
		switch r[3] >> 4 {
		case 0x1:
			pct = 25
		case 0x3:
			pct = 50
		case 0x7:
			pct = 75
		case 0xF:
			pct = 100
		default:
			return xentaFrame{}, false
		}
		return xentaFrame{Model: model, Level: pct, State: xentaStateBattery}, true
	}

	// Only power events (0x40 and 0x41) carry battery data; reject link-blink (0x01) and ACKs (0x50).
	if event != 0x40 && event != 0x41 {
		return xentaFrame{}, false
	}
	if r[4] > 100 {
		return xentaFrame{}, false
	}
	return xentaFrame{
		Model: model,
		Level: int(r[4]),
		State: r[3],
	}, true
}

// pickXentaFrame chooses the confirmed reading from a burst of passive frames.
// Right after reconnect the receiver may emit a single bogus 100% frame, so two consecutive
// matching frames win; a lone (100%, discharging) frame is ignored.
func pickXentaFrame(frames []xentaFrame) (xentaFrame, bool) {
	for i := 1; i < len(frames); i++ {
		if frames[i].Level == frames[i-1].Level && frames[i].State == frames[i-1].State {
			return frames[i], true
		}
	}
	if len(frames) == 0 {
		return xentaFrame{}, false
	}
	last := frames[len(frames)-1]
	if len(frames) == 1 && last.Level == 100 && last.State == xentaStateBattery {
		return xentaFrame{}, false
	}
	return last, true
}

func xentaScalePercent(pid uint16, model byte, product string, rawLevel int) int {
	isMS420DS := strings.EqualFold(strings.TrimSpace(product), "MS420DS")
	// Attack Shark X6/R1 (model 0x10) and DELL MS420DS on FA60 report 0..10 (tens).
	if pid == xentaRxPID && (model == 0x10 || isMS420DS) && rawLevel <= 10 {
		return rawLevel * 10
	}
	return rawLevel
}

func xentaModelInfo(pid uint16, model byte, hasModel bool, product string) (name, vendor string) {
	prodTrim := strings.TrimSpace(product)
	prodLower := strings.ToLower(prodTrim)
	if pid == xentaRxPID && strings.EqualFold(prodTrim, "MS420DS") {
		return "DELL MS420DS", "Dell"
	}
	if strings.Contains(prodLower, "m400") {
		return "Delux M400", "Delux"
	}
	if strings.Contains(prodLower, "m500") {
		return "Delux M500", "Delux"
	}
	if strings.Contains(prodLower, "m600") {
		return "Delux M600", "Delux"
	}
	if strings.Contains(prodLower, "m700") {
		return "Delux M700", "Delux"
	}
	if strings.Contains(prodLower, "aj139") || strings.Contains(prodLower, "aj159") || strings.Contains(prodLower, "aj179") || strings.Contains(prodLower, "aj199") || strings.Contains(prodLower, "ajazz") {
		return prodTrim, "Ajazz"
	}
	if strings.Contains(prodLower, "redragon") || strings.Contains(prodLower, "m916") || strings.Contains(prodLower, "king pro") {
		return prodTrim, "Redragon"
	}
	if pid == deluxM900CablePID {
		return "Delux M900 Pro", "Delux"
	}
	if pid >= 0xFA71 && pid <= 0xFA79 {
		return "Delux Wireless Mouse", "Delux"
	}
	if pid == xentaCableNovaPID {
		return "IO Nova SE", "IO"
	}

	if hasModel {
		switch {
		// Delux M900 Pro confirmed model bytes (0x3D from DELUX.exe MS_15, 0x30 & 0x50 on FA65/FA60)
		case model == 0x3D || model == 0x30 || model == 0x50:
			return "Delux M900 Pro", "Delux"
		// Inphic IN10 series on KP 8K (FA65)
		case pid == xentaRx8KPID && model == 0x73:
			return "Inphic IN10R MAX", "Inphic"
		case pid == xentaRx8KPID && model == 0x74:
			return "Inphic IN10 MAX", "Inphic"
		// Other Delux M-series model codes from DELUX.exe model table (MS_2..MS_24)
		case pid == xentaRx8KPID && isDeluxXentaModelByte(model):
			return "Delux Wireless Mouse", "Delux"
		// Attack Shark family on Xenta FA60
		case model == 0x55:
			return "Attack Shark X11", "Attack Shark"
		case model == 0x07:
			return "Attack Shark X11 SE", "Attack Shark"
		case model == 0xBE:
			return "Attack Shark X11 Pro", "Attack Shark"
		case model == 0x02:
			return "Attack Shark X8 SE", "Attack Shark"
		case model == 0x06:
			return "Attack Shark X8 Plus", "Attack Shark"
		case model == 0x08:
			return "Attack Shark X8 Pro", "Attack Shark"
		case model == 0x4E:
			return "Attack Shark X3 Max", "Attack Shark"
		case model == 0xE5:
			return "Attack Shark V3 Pro", "Attack Shark"
		case model == 0x24:
			return "Attack Shark V6", "Attack Shark"
		case model == 0x10:
			return "Attack Shark X6 / R1", "Attack Shark"
		case model == 0x47:
			return "IO Nova SE", "IO"
		case model == 0x00:
			return "ARDOR GAMING Fury V2", "ARDOR GAMING"
		case isDeluxXentaModelByte(model):
			return "Delux Wireless Mouse", "Delux"
		}
	}

	if pid == xentaRx8KPID {
		return "Delux M900 Pro", "Delux"
	}
	if strings.Contains(strings.ToLower(prodTrim), "delux") {
		return prodTrim, "Delux"
	}
	return "Attack Shark / Delux Mouse", "Delux"
}

func isDeluxXentaModelByte(model byte) bool {
	switch model {
	case 0x20, 0x21, 0x29, 0x2A, 0x2B, 0x2C, 0x2D, 0x2E,
		0x30, 0x31, 0x32, 0x33, 0x34, 0x35, 0x36, 0x37, 0x38, 0x39, 0x3A, 0x3D, 0x3F,
		0x50, 0x56:
		return true
	}
	return false
}

// queryXentaMouse listens passively to Input Report 0x03 on UsagePage 0x000A for up to ~4.5s.
// The receiver broadcasts a frame every ~2s when the mouse is awake; two identical frames confirm early.
func queryXentaMouse(ep hid.DeviceInfo) (DeviceBattery, bool) {
	dev, err := hid.OpenReadOnly(ep)
	if err != nil {
		return DeviceBattery{}, false
	}
	defer dev.Close()

	dev.Flush()
	deadline := time.Now().Add(4600 * time.Millisecond)
	var frames []xentaFrame

	for time.Now().Before(deadline) {
		rem := time.Until(deadline)
		if rem <= 0 {
			break
		}
		if rem > 600*time.Millisecond {
			rem = 600 * time.Millisecond
		}
		rep, err := dev.Read(rem)
		if err != nil {
			if err == hid.ErrTimeout {
				continue
			}
			break
		}
		f, ok := parseXentaFrame(rep)
		if !ok {
			continue
		}
		if len(frames) > 0 {
			prev := frames[len(frames)-1]
			if prev.Level == f.Level && prev.State == f.State {
				frames = append(frames, f)
				break // Confirmed by two matching frames in a row
			}
		}
		frames = append(frames, f)
	}

	now := time.Now()
	chosen, ok := pickXentaFrame(frames)
	if !ok {
		// On wired PIDs, silence means the endpoint isn't actively streaming; skip.
		if !isXentaReceiverEndpoint(ep) {
			return DeviceBattery{}, false
		}
		name, vendor := xentaModelInfo(ep.ProductID, 0, false, ep.Product)
		return DeviceBattery{
			ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
			Name:        name,
			Vendor:      vendor,
			Type:        TypeMouse,
			Connection:  "2.4 GHz",
			Level:       -1,
			LastKnown:   -1,
			State:       StateSleeping,
			VID:         ep.VendorID,
			PID:         ep.ProductID,
			Protocol:    "Delux / Xenta HID",
			LastUpdated: now,
		}, true
	}

	lvl := xentaScalePercent(ep.ProductID, chosen.Model, ep.Product, chosen.Level)
	state := StateDischarging
	switch chosen.State {
	case xentaStateFull:
		state = StateFull
		lvl = 100
	case xentaStateCharging:
		state = StateCharging
		if lvl <= 0 {
			lvl = -1
		}
	default:
		state = StateDischarging
	}

	name, vendor := xentaModelInfo(ep.ProductID, chosen.Model, true, ep.Product)
	conn := "2.4 GHz"
	if !isXentaReceiverEndpoint(ep) {
		conn = "USB"
	}

	return DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        name,
		Vendor:      vendor,
		Type:        TypeMouse,
		Connection:  conn,
		Level:       lvl,
		LastKnown:   lvl,
		ConfirmedAt: now,
		State:       state,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    "Delux / Xenta HID",
		LastUpdated: now,
	}, true
}
