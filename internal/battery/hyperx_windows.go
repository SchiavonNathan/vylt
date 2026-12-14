//go:build windows

package battery

import (
	"fmt"
	"strings"
	"time"

	"vylt/internal/hid"
)

type hyperxProto int

const (
	hyperxProtoAuto hyperxProto = iota
	hyperxProtoFlight           // 20B report 0x21 0xFF 0x05 (Cloud Flight 0951:16C4/1723/1749, 03F0:0E90)
	hyperxProtoFlightS          // 62B report 0x06 ... 0xBB 0x02/0x03 -> 0x0B reply (Cloud Flight S / Kingston Cloud II)
	hyperxProtoCloud2           // 20B report 0x06 0xFF 0xBB 0x02/0x03 (HP Cloud II Wireless / Cloud Flight PS)
	hyperxProtoAlpha            // 31B report 0x21 0xBB 0x03/0x0B/0x0C (Cloud Alpha Wireless)
	hyperxProtoCloud3           // 64B report 0x66 0x82/0x89/0x8A (Cloud III / Cloud II Core Wireless)
	hyperxProtoCloud3S          // 64B report 0x0C 0x02 0x03 0x01 0x00 0x06 on UP=0x01C0 (Cloud III S / Stinger 3)
	hyperxProtoMouse            // 64B report 0x51 (Pulsefire Haste / Haste 2 / Dart Wireless)
)

type hyperxModelInfo struct {
	name  string
	proto hyperxProto
	typ   DeviceType // defaults to TypeHeadset when empty
}

var hyperxKnownModels = map[uint32]hyperxModelInfo{
	// HyperX Cloud Flight Wireless (Kingston & HP revisions)
	0x0951<<16 | 0x16C4: {name: "HyperX Cloud Flight", proto: hyperxProtoFlight},
	0x0951<<16 | 0x1723: {name: "HyperX Cloud Flight", proto: hyperxProtoFlight},
	0x0951<<16 | 0x1749: {name: "HyperX Cloud Flight", proto: hyperxProtoFlight},
	0x03F0<<16 | 0x0E90: {name: "HyperX Cloud Flight", proto: hyperxProtoFlight},

	// HyperX Cloud Flight S & Kingston Cloud II Wireless (62-byte 0x06 -> 0x0B protocol)
	0x0951<<16 | 0x16EA: {name: "HyperX Cloud Flight S", proto: hyperxProtoFlightS},
	0x0951<<16 | 0x16EB: {name: "HyperX Cloud Flight S", proto: hyperxProtoFlightS},
	0x0951<<16 | 0x1718: {name: "HyperX Cloud II Wireless", proto: hyperxProtoFlightS},

	// HyperX Cloud Flight for PlayStation & HP Cloud II Wireless (20-byte 0x06 0xFF 0xBB protocol)
	0x03F0<<16 | 0x0C8C: {name: "HyperX Cloud Flight", proto: hyperxProtoCloud2},
	0x03F0<<16 | 0x0696: {name: "HyperX Cloud II Wireless", proto: hyperxProtoCloud2},
	0x03F0<<16 | 0x018B: {name: "HyperX Cloud II Wireless", proto: hyperxProtoCloud2},

	// HyperX Cloud Alpha Wireless (31-byte 0x21 0xBB protocol)
	0x03F0<<16 | 0x098D: {name: "HyperX Cloud Alpha Wireless", proto: hyperxProtoAlpha},

	// HyperX Cloud III Wireless & Cloud II Core Wireless (0x66 protocol)
	0x03F0<<16 | 0x0FCC: {name: "HyperX Cloud III Wireless", proto: hyperxProtoCloud3},
	0x03F0<<16 | 0x05B7: {name: "HyperX Cloud III Wireless", proto: hyperxProtoCloud3},
	0x03F0<<16 | 0x06B7: {name: "HyperX Cloud III Wireless", proto: hyperxProtoCloud3},
	0x03F0<<16 | 0x069F: {name: "HyperX Cloud II Core Wireless", proto: hyperxProtoCloud3},

	// HyperX Cloud III S Wireless & Cloud Stinger 3 Wireless (UP=0x01C0, 0x0C 0x02 0x03 protocol)
	0x03F0<<16 | 0x06BE: {name: "HyperX Cloud III S Wireless", proto: hyperxProtoCloud3S},
	0x03F0<<16 | 0x02CC: {name: "HyperX Cloud III S Wireless", proto: hyperxProtoCloud3S},
	0x03F0<<16 | 0x03C6: {name: "HyperX Cloud Stinger 3 Wireless", proto: hyperxProtoCloud3S},

	// HyperX Cloud Core & Cloud Stinger Core / Stinger 2 Wireless
	0x03F0<<16 | 0x0596: {name: "HyperX Cloud Core Wireless", proto: hyperxProtoCloud2},
	0x0951<<16 | 0x1732: {name: "HyperX Cloud Stinger Core Wireless", proto: hyperxProtoCloud2},
	0x03F0<<16 | 0x0695: {name: "HyperX Cloud Stinger Core Wireless", proto: hyperxProtoCloud2},
	0x03F0<<16 | 0x0A97: {name: "HyperX Cloud Stinger 2 Wireless", proto: hyperxProtoCloud3},

	// HyperX Wireless Mice (Pulsefire Haste / Haste 2 / Dart)
	0x03F0<<16 | 0x0F8F: {name: "HyperX Pulsefire Haste Wireless", proto: hyperxProtoMouse, typ: TypeMouse},
	0x03F0<<16 | 0x0D8F: {name: "HyperX Pulsefire Haste Wireless", proto: hyperxProtoMouse, typ: TypeMouse},
	0x03F0<<16 | 0x0995: {name: "HyperX Pulsefire Haste 2 Wireless", proto: hyperxProtoMouse, typ: TypeMouse},
	0x03F0<<16 | 0x0895: {name: "HyperX Pulsefire Haste 2 Wireless", proto: hyperxProtoMouse, typ: TypeMouse},
	0x0951<<16 | 0x16E1: {name: "HyperX Pulsefire Dart", proto: hyperxProtoMouse, typ: TypeMouse},
	0x0951<<16 | 0x16E2: {name: "HyperX Pulsefire Dart", proto: hyperxProtoMouse, typ: TypeMouse},
}

func isHyperXCandidateEndpoint(ep hid.DeviceInfo) bool {
	if ep.VendorID != 0x0951 && ep.VendorID != 0x03F0 {
		return false
	}
	if ep.UsagePage >= 0xFF00 {
		return true
	}
	// Cloud III S / Stinger 3 expose their vendor control collection on UsagePage 0x01C0
	if ep.VendorID == 0x03F0 && ep.UsagePage == 0x01C0 && ep.Usage == 0x0001 {
		return true
	}
	return false
}

func lookupHyperXModel(vid, pid uint16) (hyperxModelInfo, bool) {
	info, ok := hyperxKnownModels[uint32(vid)<<16|uint32(pid)]
	return info, ok
}

func hyperxDisplayName(ep hid.DeviceInfo, fallback string) string {
	name := strings.TrimSpace(ep.Product)
	if name != "" {
		return name
	}
	if fallback != "" {
		return fallback
	}
	return "HyperX Wireless Headset"
}

func writeHIDWithFallback(dev *hid.Device, req []byte, timeout time.Duration) error {
	if _, err := dev.Write(req, timeout); err == nil {
		return nil
	}
	return dev.SetOutputReport(req)
}

func readHIDUntil(dev *hid.Device, timeout time.Duration, match func([]byte) bool) ([]byte, bool) {
	deadline := time.Now().Add(timeout)
	for {
		rem := time.Until(deadline)
		if rem <= 0 {
			return nil, false
		}
		if rem > 250*time.Millisecond {
			rem = 250 * time.Millisecond
		}
		resp, err := dev.Read(rem)
		if err != nil {
			if err == hid.ErrTimeout {
				continue
			}
			return nil, false
		}
		if match(resp) {
			return resp, true
		}
	}
}

// hyperxReading holds a decoded HyperX wireless headset battery reading.
type hyperxReading struct {
	Level     int
	State     ChargeState
	VoltageMV uint16
	Protocol  string
}

// parseCloudFlightReport decodes a 15- or 20-byte status report from the HyperX Cloud Flight
// Wireless dongle (0951:16C4, 0951:1723, 0951:1749, 03F0:0E90).
//
// Format:
//   - Request:  21 FF 05 00 ... (20 bytes)
//   - Response: 21 FF 05 ST VV ... (or unsolicited 15/20B frame with ST at [3], VV at [4])
//     - ST=0x00, VV=0x00 (with 21 FF 05 header): headset powered off
//     - ST=0x0E / 0x0F (or 0x0D >= 3200mV): discharging on battery (ST<<8|VV = voltage in mV)
//     - ST=0x10, VV<20: plugged in and fully charged (100%)
//     - ST=0x10, VV>=20 or ST=0x11: plugged in and charging (hardware omits exact %)
func parseCloudFlightReport(resp []byte) (hyperxReading, bool) {
	if len(resp) < 5 {
		return hyperxReading{}, false
	}
	hasHeader := resp[0] == 0x21 && resp[1] == 0xFF && resp[2] == 0x05
	if !hasHeader && len(resp) != 15 && len(resp) != 20 {
		return hyperxReading{}, false
	}

	st := resp[3]
	val := resp[4]

	if hasHeader && st == 0x00 && val == 0x00 {
		return hyperxReading{
			Level:    -1,
			State:    StateOffline,
			Protocol: "HyperX Cloud Flight",
		}, true
	}

	mv := uint16(st)<<8 | uint16(val)
	switch st {
	case 0x10:
		if val < 20 {
			return hyperxReading{
				Level:     100,
				State:     StateFull,
				VoltageMV: mv,
				Protocol:  "HyperX Cloud Flight",
			}, true
		}
		return hyperxReading{
			Level:     -1,
			State:     StateCharging,
			VoltageMV: mv,
			Protocol:  "HyperX Cloud Flight",
		}, true
	case 0x11:
		return hyperxReading{
			Level:     -1,
			State:     StateCharging,
			VoltageMV: mv,
			Protocol:  "HyperX Cloud Flight",
		}, true
	case 0x0F:
		return hyperxReading{
			Level:     cloudFlightLevelFromRaw(st, val),
			State:     StateDischarging,
			VoltageMV: mv,
			Protocol:  "HyperX Cloud Flight",
		}, true
	case 0x0E:
		return hyperxReading{
			Level:     cloudFlightLevelFromRaw(st, val),
			State:     StateDischarging,
			VoltageMV: mv,
			Protocol:  "HyperX Cloud Flight",
		}, true
	case 0x0D:
		if hasHeader && mv >= 3200 {
			return hyperxReading{
				Level:     5,
				State:     StateDischarging,
				VoltageMV: mv,
				Protocol:  "HyperX Cloud Flight",
			}, true
		}
		return hyperxReading{}, false
	default:
		return hyperxReading{}, false
	}
}

func cloudFlightLevelFromRaw(st, val byte) int {
	switch st {
	case 0x0F:
		switch {
		case val >= 130:
			return 100
		case val >= 120:
			return 95
		case val >= 100:
			return 90
		case val >= 70:
			return 85
		case val >= 50:
			return 80
		case val >= 20:
			return 75
		default:
			return 70
		}
	case 0x0E:
		switch {
		case val >= 240:
			return 65
		case val >= 220:
			return 60
		case val >= 208:
			return 55
		case val >= 200:
			return 50
		case val >= 190:
			return 45
		case val >= 180:
			return 40
		case val >= 170:
			return 35
		case val >= 160:
			return 30
		case val >= 149:
			return 25
		case val >= 120:
			return 20
		case val >= 90:
			return 15
		default:
			return 10
		}
	default:
		return 5
	}
}

func queryHyperXCloudFlight(ep hid.DeviceInfo, known bool) (hyperxReading, bool) {
	if ep.OutputReportLen != 20 || ep.InputReportLen < 15 {
		return hyperxReading{}, false
	}
	isStatusUsage := ep.Usage == 0x0303

	dev, err := hid.Open(ep)
	if err != nil {
		return hyperxReading{}, false
	}
	defer dev.Close()

	dev.Flush()
	req := make([]byte, 20)
	req[0] = 0x21
	req[1] = 0xFF
	req[2] = 0x05
	if err := writeHIDWithFallback(dev, req, 200*time.Millisecond); err != nil {
		return hyperxReading{}, false
	}

	var parsed hyperxReading
	if _, ok := readHIDUntil(dev, 900*time.Millisecond, func(resp []byte) bool {
		r, valid := parseCloudFlightReport(resp)
		if valid {
			parsed = r
			return true
		}
		return false
	}); ok {
		return parsed, true
	}

	// Known Cloud Flight dongle with no reply within timeout: headset is switched off or out of range.
	if known && (isStatusUsage || ep.InputReportLen == 20) {
		return hyperxReading{
			Level:    -1,
			State:    StateOffline,
			Protocol: "HyperX Cloud Flight",
		}, true
	}
	return hyperxReading{}, false
}

// parseHyperXFlightSReply decodes an input report from Cloud Flight S (0951:16EA/16EB)
// or Kingston Cloud II Wireless (0951:1718).
func parseHyperXFlightSReply(resp []byte, cmd byte) bool {
	return len(resp) >= 8 && resp[0] == 0x0B && resp[2] == 0xBB && resp[3] == cmd
}

func queryHyperXFlightS(ep hid.DeviceInfo, known bool) (hyperxReading, bool) {
	if ep.OutputReportLen != 62 || ep.InputReportLen < 8 {
		return hyperxReading{}, false
	}
	// Cloud Flight S exposes multiple 62-byte collections; only FF13:0001 handles battery queries.
	if (ep.ProductID == 0x16EA || ep.ProductID == 0x16EB) && (ep.UsagePage != 0xFF13 || ep.Usage != 0x0001) {
		return hyperxReading{}, false
	}

	dev, err := hid.Open(ep)
	if err != nil {
		return hyperxReading{}, false
	}
	defer dev.Close()

	ask := func(cmd byte) ([]byte, bool) {
		_, _ = dev.GetInputReport(0x06)
		dev.Flush()
		req := make([]byte, 62)
		copy(req[:16], []byte{0x06, 0x00, 0x02, 0x00, 0x9A, 0x00, 0x00, 0x68, 0x4A, 0x8E, 0x0A, 0x00, 0x00, 0x00, 0xBB, cmd})
		if err := writeHIDWithFallback(dev, req, 200*time.Millisecond); err != nil {
			return nil, false
		}
		return readHIDUntil(dev, 800*time.Millisecond, func(r []byte) bool {
			return parseHyperXFlightSReply(r, cmd)
		})
	}

	lvlResp, ok := ask(0x02)
	if !ok {
		if known {
			return hyperxReading{Level: -1, State: StateOffline, Protocol: "HyperX Flight S"}, true
		}
		return hyperxReading{}, false
	}
	lvl := int(lvlResp[7])
	if lvl < 0 || lvl > 100 {
		return hyperxReading{}, false
	}

	state := StateDischarging
	if chgResp, ok := ask(0x03); ok && chgResp[4] == 1 {
		if lvl >= 100 {
			state = StateFull
		} else {
			state = StateCharging
		}
	}
	return hyperxReading{
		Level:    lvl,
		State:    state,
		Protocol: "HyperX Flight S",
	}, true
}

// parseHyperXCloud2Reply decodes a 20-byte response for HP Cloud II Wireless (03F0:0696/018B)
// and Cloud Flight for PlayStation (03F0:0C8C).
func parseHyperXCloud2Reply(resp []byte, cmd byte) bool {
	return len(resp) >= 8 && resp[0] == 0x06 && resp[2] == 0xBB && resp[3] == cmd
}

func queryHyperXCloud2(ep hid.DeviceInfo, known bool) (hyperxReading, bool) {
	if ep.OutputReportLen < 20 || ep.InputReportLen < 8 {
		return hyperxReading{}, false
	}
	dev, err := hid.Open(ep)
	if err != nil {
		return hyperxReading{}, false
	}
	defer dev.Close()

	ask := func(cmd byte) ([]byte, bool) {
		dev.Flush()
		req := make([]byte, int(ep.OutputReportLen))
		req[0] = 0x06
		req[1] = 0xFF
		req[2] = 0xBB
		req[3] = cmd
		if err := writeHIDWithFallback(dev, req, 200*time.Millisecond); err != nil {
			return nil, false
		}
		return readHIDUntil(dev, 450*time.Millisecond, func(r []byte) bool {
			return parseHyperXCloud2Reply(r, cmd)
		})
	}

	lvlResp, ok := ask(0x02)
	if !ok {
		if known && ep.Usage == 0x0303 {
			return hyperxReading{Level: -1, State: StateOffline, Protocol: "HyperX HID"}, true
		}
		return hyperxReading{}, false
	}
	lvl := int(lvlResp[7])
	if lvl < 0 || lvl > 100 {
		return hyperxReading{}, false
	}
	mv := uint16(lvlResp[5])<<8 | uint16(lvlResp[6])
	if mv < 2500 || mv > 5000 {
		mv = 0
	}

	state := StateDischarging
	if chgResp, ok := ask(0x03); ok && chgResp[4] == 1 {
		if lvl >= 100 {
			state = StateFull
		} else {
			state = StateCharging
		}
	}
	return hyperxReading{
		Level:     lvl,
		State:     state,
		VoltageMV: mv,
		Protocol:  "HyperX HID",
	}, true
}

func queryHyperXAlpha(ep hid.DeviceInfo, known bool) (hyperxReading, bool) {
	if ep.OutputReportLen != 31 || ep.InputReportLen < 4 {
		return hyperxReading{}, false
	}
	dev, err := hid.Open(ep)
	if err != nil {
		return hyperxReading{}, false
	}
	defer dev.Close()

	ask := func(cmd byte) (byte, bool) {
		dev.Flush()
		req := make([]byte, 31)
		req[0] = 0x21
		req[1] = 0xBB
		req[2] = cmd
		if err := writeHIDWithFallback(dev, req, 200*time.Millisecond); err != nil {
			return 0, false
		}
		resp, ok := readHIDUntil(dev, 500*time.Millisecond, func(r []byte) bool {
			return len(r) >= 4 && r[0] == 0x21 && r[2] == cmd
		})
		if !ok {
			return 0, false
		}
		return resp[3], true
	}

	if link, ok := ask(0x03); ok && link == 0x01 {
		return hyperxReading{Level: -1, State: StateOffline, Protocol: "HyperX Alpha"}, true
	}
	lvlByte, ok := ask(0x0B)
	if !ok || lvlByte > 100 {
		if known {
			return hyperxReading{Level: -1, State: StateOffline, Protocol: "HyperX Alpha"}, true
		}
		return hyperxReading{}, false
	}
	state := StateDischarging
	if chg, ok := ask(0x0C); ok && chg == 0x01 {
		if lvlByte >= 100 {
			state = StateFull
		} else {
			state = StateCharging
		}
	}
	return hyperxReading{
		Level:    int(lvlByte),
		State:    state,
		Protocol: "HyperX Alpha",
	}, true
}

func queryHyperXCloud3(ep hid.DeviceInfo, known bool) (hyperxReading, bool) {
	if ep.OutputReportLen < 16 || ep.InputReportLen < 5 {
		return hyperxReading{}, false
	}
	dev, err := hid.Open(ep)
	if err != nil {
		return hyperxReading{}, false
	}
	defer dev.Close()

	ask := func(cmd byte) ([]byte, bool) {
		dev.Flush()
		req := make([]byte, int(ep.OutputReportLen))
		req[0] = 0x66
		req[1] = cmd
		if err := writeHIDWithFallback(dev, req, 200*time.Millisecond); err != nil {
			return nil, false
		}
		return readHIDUntil(dev, 500*time.Millisecond, func(r []byte) bool {
			return len(r) >= 5 && r[0] == 0x66 && r[1] == cmd
		})
	}

	if connResp, ok := ask(0x82); ok && connResp[2] == 0 {
		return hyperxReading{Level: -1, State: StateOffline, Protocol: "HyperX Cloud III"}, true
	}
	battResp, ok := ask(0x89)
	if !ok {
		if known {
			return hyperxReading{Level: -1, State: StateOffline, Protocol: "HyperX Cloud III"}, true
		}
		return hyperxReading{}, false
	}
	lvl := int(battResp[4])
	if lvl < 0 || lvl > 100 {
		return hyperxReading{}, false
	}
	mv := uint16(battResp[2])<<8 | uint16(battResp[3])
	if mv < 2500 || mv > 5000 {
		mv = 0
	}
	state := StateDischarging
	if chgResp, ok := ask(0x8A); ok && chgResp[2] == 1 {
		if lvl >= 100 {
			state = StateFull
		} else {
			state = StateCharging
		}
	}
	return hyperxReading{
		Level:     lvl,
		State:     state,
		VoltageMV: mv,
		Protocol:  "HyperX Cloud III",
	}, true
}

func queryHyperXCloud3S(ep hid.DeviceInfo, known bool) (hyperxReading, bool) {
	if ep.UsagePage != 0x01C0 || ep.Usage != 0x0001 || ep.OutputReportLen < 64 || ep.InputReportLen < 7 {
		return hyperxReading{}, false
	}
	dev, err := hid.Open(ep)
	if err != nil {
		return hyperxReading{}, false
	}
	defer dev.Close()

	dev.Flush()
	req := make([]byte, int(ep.OutputReportLen))
	copy(req[:6], []byte{0x0C, 0x02, 0x03, 0x01, 0x00, 0x06})
	if err := writeHIDWithFallback(dev, req, 200*time.Millisecond); err != nil {
		return hyperxReading{}, false
	}

	charging := false
	var reading hyperxReading
	var gotBattery bool
	_, _ = readHIDUntil(dev, 900*time.Millisecond, func(r []byte) bool {
		if len(r) >= 6 && r[0] == 0x0D && r[1] == 0x02 && r[2] == 0x03 && r[3] == 0x00 && r[5] <= 1 {
			if r[4] == 0x0A {
				charging = r[5] == 1
			} else if r[4] == 0x0C && r[5] == 0 {
				reading = hyperxReading{Level: -1, State: StateOffline, Protocol: "HyperX Cloud III S"}
				gotBattery = true
				return true
			}
			return false
		}
		if len(r) >= 7 && r[0] == 0x0C && r[1] == 0x02 && r[2] == 0x03 && r[3] == 0x01 && r[4] == 0x00 && r[5] == 0x06 {
			if r[6] > 100 {
				reading = hyperxReading{Level: -1, State: StateOffline, Protocol: "HyperX Cloud III S"}
				gotBattery = true
				return true
			}
			var mv uint16
			if len(r) >= 9 {
				mv = uint16(r[7])<<8 | uint16(r[8])
				if mv < 2500 || mv > 5000 {
					mv = 0
				}
			}
			st := StateDischarging
			if charging {
				if r[6] >= 100 {
					st = StateFull
				} else {
					st = StateCharging
				}
			}
			reading = hyperxReading{
				Level:     int(r[6]),
				State:     st,
				VoltageMV: mv,
				Protocol:  "HyperX Cloud III S",
			}
			gotBattery = true
			return true
		}
		return false
	})
	if gotBattery {
		return reading, true
	}
	if known {
		return hyperxReading{Level: -1, State: StateOffline, Protocol: "HyperX Cloud III S"}, true
	}
	return hyperxReading{}, false
}

// parseHyperXMouseReply decodes a battery report from HyperX Pulsefire Haste / Haste 2 / Dart.
func parseHyperXMouseReply(resp []byte) (hyperxReading, bool) {
	if len(resp) < 6 {
		return hyperxReading{}, false
	}
	offset := 0
	if resp[0] == 0x00 && resp[1] == 0x51 {
		offset = 1
	} else if resp[0] != 0x51 {
		return hyperxReading{}, false
	}
	if len(resp) < offset+5 {
		return hyperxReading{}, false
	}
	lvl := int(resp[offset+3])
	if lvl < 0 || lvl > 100 {
		return hyperxReading{}, false
	}
	st := StateDischarging
	if resp[offset+4] == 0x01 {
		if lvl >= 100 {
			st = StateFull
		} else {
			st = StateCharging
		}
	}
	return hyperxReading{
		Level:    lvl,
		State:    st,
		Protocol: "HyperX Mouse HID",
	}, true
}

func queryHyperXMouse(ep hid.DeviceInfo, known bool) (hyperxReading, bool) {
	if ep.OutputReportLen < 16 || ep.InputReportLen < 8 {
		return hyperxReading{}, false
	}
	dev, err := hid.Open(ep)
	if err != nil {
		return hyperxReading{}, false
	}
	defer dev.Close()

	dev.Flush()
	req := make([]byte, int(ep.OutputReportLen))
	req[0] = 0x00
	req[1] = 0x51
	if err := writeHIDWithFallback(dev, req, 200*time.Millisecond); err != nil {
		return hyperxReading{}, false
	}
	var parsed hyperxReading
	if _, ok := readHIDUntil(dev, 500*time.Millisecond, func(r []byte) bool {
		if rd, valid := parseHyperXMouseReply(r); valid {
			parsed = rd
			return true
		}
		return false
	}); ok {
		return parsed, true
	}
	if known {
		return hyperxReading{Level: -1, State: StateSleeping, Protocol: "HyperX Mouse HID"}, true
	}
	return hyperxReading{}, false
}

// queryHyperXHeadset supports HyperX wireless headsets (Cloud Flight / Flight S / Cloud II / Alpha /
// Cloud III / III S / Core / Stinger) and HyperX wireless mice (Pulsefire Haste / Haste 2 / Dart).
func queryHyperXHeadset(ep hid.DeviceInfo) (DeviceBattery, bool) {
	model, _ := lookupHyperXModel(ep.VendorID, ep.ProductID)

	var (
		reading hyperxReading
		ok      bool
	)

	switch model.proto {
	case hyperxProtoFlight:
		reading, ok = queryHyperXCloudFlight(ep, true)
	case hyperxProtoFlightS:
		reading, ok = queryHyperXFlightS(ep, true)
	case hyperxProtoCloud2:
		reading, ok = queryHyperXCloud2(ep, true)
	case hyperxProtoAlpha:
		reading, ok = queryHyperXAlpha(ep, true)
	case hyperxProtoCloud3:
		reading, ok = queryHyperXCloud3(ep, true)
	case hyperxProtoCloud3S:
		reading, ok = queryHyperXCloud3S(ep, true)
	case hyperxProtoMouse:
		reading, ok = queryHyperXMouse(ep, true)
	default:
		// Auto-detect unlisted HyperX wireless revisions: try Cloud II, then Cloud Flight, then Flight S
		if reading, ok = queryHyperXCloud2(ep, false); !ok {
			if reading, ok = queryHyperXCloudFlight(ep, false); !ok {
				reading, ok = queryHyperXFlightS(ep, false)
			}
		}
	}

	if !ok {
		return DeviceBattery{}, false
	}

	devType := model.typ
	if devType == "" {
		devType = TypeHeadset
	}

	lastKnown := -1
	if reading.Level >= 0 {
		lastKnown = reading.Level
	}
	return DeviceBattery{
		ID:          fmt.Sprintf("hid:%04X:%04X", ep.VendorID, ep.ProductID),
		Name:        hyperxDisplayName(ep, model.name),
		Vendor:      "HyperX",
		Type:        devType,
		Connection:  "2.4 GHz",
		Level:       reading.Level,
		LastKnown:   lastKnown,
		State:       reading.State,
		VoltageMV:   reading.VoltageMV,
		VID:         ep.VendorID,
		PID:         ep.ProductID,
		Protocol:    reading.Protocol,
		LastUpdated: time.Now(),
	}, true
}
