//go:build windows

package battery

import (
	"fmt"
	"time"

	"vylt/internal/hid"
)

// FormatMouseTelemetry formats optional read-only mouse sensor telemetry (DPI and/or polling rate)
// into a compact, unobtrusive label (e.g., "1600 DPI · 1000 Hz" or "800 DPI").
func FormatMouseTelemetry(dpi, pollingHz uint16) string {
	var dpiStr, hzStr string
	if dpi >= 50 && dpi <= 40000 {
		dpiStr = fmt.Sprintf("%d DPI", dpi)
	}
	if pollingHz >= 125 && pollingHz <= 8000 {
		if pollingHz >= 1000 && pollingHz%1000 == 0 {
			hzStr = fmt.Sprintf("%d kHz", pollingHz/1000)
		} else {
			hzStr = fmt.Sprintf("%d Hz", pollingHz)
		}
	}
	switch {
	case dpiStr != "" && hzStr != "":
		return dpiStr + " · " + hzStr
	case dpiStr != "":
		return dpiStr
	case hzStr != "":
		return hzStr
	default:
		return ""
	}
}

// -----------------------------------------------------------------------------
// Logitech HID++ 2.0 read-only telemetry (DPI 0x2201, Report Rate 0x8060 / 0x8061)
// -----------------------------------------------------------------------------

func parseLogitechHIDPPDpi(resp []byte) (uint16, bool) {
	// Feature 0x2201 fn 1 (getSensorDpi): resp[4]=sensorIdx, resp[5..6]=currentDPI (BE)
	if len(resp) < 7 {
		return 0, false
	}
	dpi := (uint16(resp[5]) << 8) | uint16(resp[6])
	if dpi < 50 || dpi > 40000 {
		return 0, false
	}
	return dpi, true
}

func parseLogitechHIDPPRate(featID uint16, resp []byte) (uint16, bool) {
	if len(resp) < 5 {
		return 0, false
	}
	switch featID {
	case 0x8060:
		// Report Rate: resp[4] is polling interval in ms (1=1000Hz, 2=500Hz, 4=250Hz, 8=125Hz)
		ms := int(resp[4])
		if ms <= 0 || ms > 16 || 1000%ms != 0 {
			return 0, false
		}
		return uint16(1000 / ms), true
	case 0x8061:
		// Extended Adjustable Report Rate: resp[4] is rate index
		switch resp[4] {
		case 0:
			return 125, true
		case 1:
			return 250, true
		case 2:
			return 500, true
		case 3:
			return 1000, true
		case 4:
			return 2000, true
		case 5:
			return 4000, true
		case 6:
			return 8000, true
		}
	}
	return 0, false
}

func queryLogitechHIDPPTelemetry(dev *hid.Device, devIdx, swID byte) (dpi, rateHz uint16) {
	if featIdx, _ := hidppFindFeature(dev, devIdx, swID, []uint16{0x2201}); featIdx != 0 {
		if resp, ok := hidppRequest(dev, devIdx, featIdx, 0x10|swID, []byte{0x00}); ok {
			if d, ok2 := parseLogitechHIDPPDpi(resp); ok2 {
				dpi = d
			}
		}
	}
	if featIdx, featID := hidppFindFeature(dev, devIdx, swID, []uint16{0x8061, 0x8060}); featIdx != 0 {
		fn := byte(0x10) // 0x8060 fn 1 = getReportRate
		if featID == 0x8061 {
			fn = 0x20 // 0x8061 fn 2 = getReportRate
		}
		if resp, ok := hidppRequest(dev, devIdx, featIdx, fn|swID, nil); ok {
			if hz, ok2 := parseLogitechHIDPPRate(featID, resp); ok2 {
				rateHz = hz
			}
		}
	}
	return dpi, rateHz
}

// -----------------------------------------------------------------------------
// Razer Wireless 90B read-only telemetry (DPI 0x04/0x85, Poll Rate 0x00/0xC0 or 0x00/0x85)
// -----------------------------------------------------------------------------

func parseRazerDpi(resp []byte) (uint16, bool) {
	// ReportID(1) + Status(1) + TxID(1) + Remaining(2) + Proto(1) + Size(1) + Class(1) + Cmd(1) + arg0(1) + dpiX(2)
	if len(resp) < 12 {
		return 0, false
	}
	dpi := (uint16(resp[10]) << 8) | uint16(resp[11])
	if dpi < 50 || dpi > 40000 {
		return 0, false
	}
	return dpi, true
}

func parseRazerPollRate(extended bool, resp []byte) (uint16, bool) {
	if len(resp) < 10 {
		return 0, false
	}
	b := resp[9]
	if extended {
		switch b {
		case 0x01:
			return 1000, true
		case 0x02:
			return 500, true
		case 0x04:
			return 250, true
		case 0x08:
			return 125, true
		case 0x10:
			return 8000, true
		case 0x20:
			return 4000, true
		case 0x40:
			return 2000, true
		}
		return 0, false
	}
	if b == 0 || b > 16 || 1000%int(b) != 0 {
		return 0, false
	}
	return uint16(1000 / int(b)), true
}

func queryRazerTelemetry(dev *hid.Device) (dpi, rateHz uint16) {
	// GET_DPI_XY: class 0x04, cmd 0x85, size 0x07, arg0 = 0x01 (active stage)
	if resp, ok := razerCommandWithArgs(dev, 0x04, 0x85, 0x07, 0x01); ok {
		if d, ok2 := parseRazerDpi(resp); ok2 {
			dpi = d
		}
	}
	// Try extended polling rate (HyperPolling 8K / Viper V3 Pro / DAV3 Pro) first, then classic GET_POLL_RATE
	if resp, ok := razerCommandWithArgs(dev, 0x00, 0xC0, 0x01); ok {
		if hz, ok2 := parseRazerPollRate(true, resp); ok2 {
			rateHz = hz
		}
	}
	if rateHz == 0 {
		if resp, ok := razerCommandWithArgs(dev, 0x00, 0x85, 0x01); ok {
			if hz, ok2 := parseRazerPollRate(false, resp); ok2 {
				rateHz = hz
			}
		}
	}
	return dpi, rateHz
}

// -----------------------------------------------------------------------------
// Compx 17B read-only telemetry (Flash Read 0x08 0x08)
// -----------------------------------------------------------------------------

func compxChecksum(pkt []byte) byte {
	var sum byte
	for i := 0; i < len(pkt)-1; i++ {
		sum += pkt[i]
	}
	return byte(0x55 - sum)
}

func parseCompxPollingCode(code byte) (uint16, bool) {
	switch code {
	case 0x01:
		return 1000, true
	case 0x02:
		return 500, true
	case 0x04:
		return 250, true
	case 0x08:
		return 125, true
	case 0x10:
		return 2000, true
	case 0x20:
		return 4000, true
	case 0x40:
		return 8000, true
	default:
		return 0, false
	}
}

func compxReadFlash(dev *hid.Device, addr uint16, length byte) ([]byte, bool) {
	if length == 0 || length > 10 {
		return nil, false
	}
	req := make([]byte, 17)
	req[0] = 0x08
	req[1] = 0x08
	req[2] = 0x00
	req[3] = byte(addr >> 8)
	req[4] = byte(addr & 0xFF)
	req[5] = length
	req[16] = compxChecksum(req)

	if _, err := dev.Write(req, 200*time.Millisecond); err != nil {
		return nil, false
	}
	for attempt := 0; attempt < 3; attempt++ {
		resp, err := dev.Read(250 * time.Millisecond)
		if err != nil {
			break
		}
		if len(resp) >= 6+int(length) && resp[0] == 0x08 && resp[1] == 0x08 && resp[3] == byte(addr>>8) && resp[4] == byte(addr&0xFF) {
			return resp[6 : 6+int(length)], true
		}
	}
	return nil, false
}

// queryCompxTelemetry performs read-only flash reads on Compx 17B mice (ATK / VXE / MCHOSE / Zaopin)
// to extract active polling rate and active DPI stage value.
func queryCompxTelemetry(dev *hid.Device) (dpi, rateHz uint16) {
	// Address 0x0000 (8 bytes):
	//   [0]=polling rate code, [1]=checksum(~code), [4]=active DPI stage (0..7)
	hdr, ok := compxReadFlash(dev, 0x0000, 8)
	if !ok || len(hdr) < 6 {
		return 0, 0
	}
	// Verify Compx complementary-byte integrity when present (hdr[0] + hdr[1] == 0x55 or ^hdr[0])
	if hz, ok2 := parseCompxPollingCode(hdr[0]); ok2 {
		rateHz = hz
	}
	stage := int(hdr[4])
	if stage < 0 || stage > 7 {
		return 0, rateHz
	}
	// DPI table starts at 0x000C, 4 bytes per stage: [dpiLo, dpiYLo, dpiHiNibble, checksum]
	// Standard PAW3395 / PAW3950 Compx encoding: step = ((hiNibble&0x0F)<<8 | dpiLo), dpi = (step + 1) * 50
	stageAddr := uint16(0x000C + stage*4)
	slot, ok := compxReadFlash(dev, stageAddr, 4)
	if !ok || len(slot) < 4 {
		return 0, rateHz
	}
	if d, ok2 := parseCompxDpiSlot(slot); ok2 {
		dpi = d
	}
	return dpi, rateHz
}

func parseCompxDpiSlot(slot []byte) (uint16, bool) {
	if len(slot) < 4 {
		return 0, false
	}
	// Compx 17B integrity check: (slot[0] + slot[1] + slot[2] + slot[3]) & 0xFF == 0x55
	if byte(slot[0]+slot[1]+slot[2]+slot[3]) != 0x55 {
		return 0, false
	}
	hi := uint16(slot[2]&0x0F) << 8
	raw := hi | uint16(slot[0])
	dpi := (raw + 1) * 50
	if dpi < 50 || dpi > 40000 {
		return 0, false
	}
	return dpi, true
}
