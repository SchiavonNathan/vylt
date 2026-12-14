//go:build windows

package battery

import (
	"testing"

	"vylt/internal/hid"
)

func TestDeluxM400AndSeriesDetection(t *testing.T) {
	// Delux M400 via model tag or USB product string
	if name, vendor := deluxM800ModelName("Delux M400 Wireless", [4]byte{}); name != "Delux M400" || vendor != "Delux" {
		t.Fatalf("unexpected M400 model name: %q / %q", name, vendor)
	}
	if name, vendor := deluxM800ModelName("USB Gaming Mouse", [4]byte{'M', '4', '0', '0'}); name != "Delux M400" || vendor != "Delux" {
		t.Fatalf("unexpected M400 tag name: %q / %q", name, vendor)
	}
	if name, vendor := xentaModelInfo(xentaRxPID, 0x30, true, "Delux M400 2.4G"); name != "Delux M400" || vendor != "Delux" {
		t.Fatalf("unexpected Xenta M400 name: %q / %q", name, vendor)
	}
	// Unlisted Delux M400 PID on Xenta 1D57 platform is accepted by product name
	m400Ep := hid.DeviceInfo{VendorID: 0x1D57, ProductID: 0xFA99, UsagePage: 0x000A, InputReportLen: 5, Product: "Delux M400"}
	if !isXentaCandidateEndpoint(m400Ep) {
		t.Fatal("expected Delux M400 on 1D57 0x000A to match Xenta candidate filter")
	}
	// Ajazz & Redragon on Xenta
	if name, vendor := xentaModelInfo(xentaRxPID, 0x30, true, "Ajazz AJ159 Pro"); name != "Ajazz AJ159 Pro" || vendor != "Ajazz" {
		t.Fatalf("unexpected Ajazz Xenta info: %q / %q", name, vendor)
	}
	if name, vendor := xentaModelInfo(xentaRxPID, 0x30, true, "Redragon M916 King Pro"); name != "Redragon M916 King Pro" || vendor != "Redragon" {
		t.Fatalf("unexpected Redragon Xenta info: %q / %q", name, vendor)
	}
}

func TestLogitechADC1F20Parser(t *testing.T) {
	// 3900 mV (0x0F3C), discharging (0x01)
	lvl, st, mv, ok := parseLogitechADC1F20([]byte{0x11, 0xFF, 0x08, 0x0A, 0x0F, 0x3C, 0x01})
	if !ok || mv != 3900 || st != StateDischarging || lvl < 60 || lvl > 70 {
		t.Fatalf("unexpected 1F20 discharging parse: ok=%v lvl=%d st=%s mv=%d", ok, lvl, st, mv)
	}
	// Charging (0x03)
	_, st, _, ok = parseLogitechADC1F20([]byte{0x11, 0xFF, 0x08, 0x0A, 0x0F, 0xA0, 0x03})
	if !ok || st != StateCharging {
		t.Fatalf("expected charging, got ok=%v st=%s", ok, st)
	}
	// Full (0x07)
	lvl, st, _, ok = parseLogitechADC1F20([]byte{0x11, 0xFF, 0x08, 0x0A, 0x10, 0x68, 0x07})
	if !ok || st != StateFull || lvl != 100 {
		t.Fatalf("expected full 100%%, got ok=%v lvl=%d st=%s", ok, lvl, st)
	}
	// Out-of-range voltage rejected
	if _, _, _, ok := parseLogitechADC1F20([]byte{0x11, 0xFF, 0x08, 0x0A, 0x00, 0x10, 0x01}); ok {
		t.Fatal("expected bogus voltage to be rejected")
	}
}

func TestSteelSeriesParsers(t *testing.T) {
	// Aerox 3 Wireless: 14 * 5 = 70%, discharging
	lvl, st, ok := parseSteelSeriesMouseReply([]byte{0x92, 14, 0x00})
	if !ok || lvl != 70 || st != StateDischarging {
		t.Fatalf("unexpected Aerox discharging parse: ok=%v lvl=%d st=%s", ok, lvl, st)
	}
	// Aerox 5 Wireless: charging bit (0x80) | 16 (80%)
	lvl, st, ok = parseSteelSeriesMouseReply([]byte{0x00, 0x92, 0x80 | 16, 0x00})
	if !ok || lvl != 80 || st != StateCharging {
		t.Fatalf("unexpected Aerox charging parse: ok=%v lvl=%d st=%s", ok, lvl, st)
	}
	// Rival 650 Wireless: 85%
	lvl, st, ok = parseSteelSeriesMouseReply([]byte{0xAA, 0x01, 85})
	if !ok || lvl != 85 || st != StateDischarging {
		t.Fatalf("unexpected Rival 650 parse: ok=%v lvl=%d st=%s", ok, lvl, st)
	}
	// Arctis 1 / 7 (0x06 0x18)
	lvl, st, ok = parseSteelSeriesHeadsetReply(ssKindHeadsetArctis17, []byte{0x06, 0x18, 65, 0x00})
	if !ok || lvl != 65 || st != StateDischarging {
		t.Fatalf("unexpected Arctis 1/7 parse: ok=%v lvl=%d st=%s", ok, lvl, st)
	}
	// Arctis 9 (0x00 0x20, raw 0x7F -> ~50%, charging=1)
	lvl, st, ok = parseSteelSeriesHeadsetReply(ssKindHeadsetArctis9, []byte{0x00, 0x20, 0x00, 0x7F, 0x01})
	if !ok || lvl != 50 || st != StateCharging {
		t.Fatalf("unexpected Arctis 9 parse: ok=%v lvl=%d st=%s", ok, lvl, st)
	}
	// Arctis Pro Wireless (3 bars -> 75%)
	lvl, st, ok = parseSteelSeriesHeadsetReply(ssKindHeadsetArctisPro, []byte{3, 0, 0, 0})
	if !ok || lvl != 75 || st != StateDischarging {
		t.Fatalf("unexpected Arctis Pro parse: ok=%v lvl=%d st=%s", ok, lvl, st)
	}
	// Arctis Nova 7 (3 bars + discharging status 3 -> 75%)
	lvl, st, ok = parseSteelSeriesHeadsetReply(ssKindHeadsetNova, []byte{0x06, 0xB0, 3, 3})
	if !ok || lvl != 75 || st != StateDischarging {
		t.Fatalf("unexpected Nova bar parse: ok=%v lvl=%d st=%s", ok, lvl, st)
	}
	// Arctis Nova direct % (82%, charging=1)
	lvl, st, ok = parseSteelSeriesHeadsetReply(ssKindHeadsetNova, []byte{0x06, 0xB0, 82, 1})
	if !ok || lvl != 82 || st != StateCharging {
		t.Fatalf("unexpected Nova pct parse: ok=%v lvl=%d st=%s", ok, lvl, st)
	}
}

func TestCorsairBragiParsers(t *testing.T) {
	// 840 permille (0x0348 little-endian) -> 84%
	lvl, ok := parseCorsairBragiBattery([]byte{0x00, 0x09, 0x02, 0x00, 0x48, 0x03})
	if !ok || lvl != 84 {
		t.Fatalf("expected 84%%, got ok=%v lvl=%d", ok, lvl)
	}
	// Without leading 0x00 report ID: 1000 permille -> 100%
	lvl, ok = parseCorsairBragiBattery([]byte{0x08, 0x02, 0x00, 0xE8, 0x03, 0x00})
	if !ok || lvl != 100 {
		t.Fatalf("expected 100%%, got ok=%v lvl=%d", ok, lvl)
	}
	// Charge state: charging (1), full (3), discharging (2)
	if st, ok := parseCorsairBragiChargeState([]byte{0x00, 0x09, 0x02, 0x00, 0x01}, 60); !ok || st != StateCharging {
		t.Fatalf("expected charging, got ok=%v st=%s", ok, st)
	}
	if st, ok := parseCorsairBragiChargeState([]byte{0x09, 0x02, 0x00, 0x03, 0x00}, 100); !ok || st != StateFull {
		t.Fatalf("expected full, got ok=%v st=%s", ok, st)
	}
	// Invalid permille > 1000 rejected
	if _, ok := parseCorsairBragiBattery([]byte{0x00, 0x09, 0x02, 0x00, 0xFF, 0x0F}); ok {
		t.Fatal("expected permille > 1000 to be rejected")
	}
}

func TestRazerHyperXSonyCoolerMasterParsers(t *testing.T) {
	// Razer Headset Format B (Nari / Barracuda X)
	if lvl, st, ok := parseRazerHeadsetBatteryReply([]byte{0x05, 0x00, 0x00, 0x00, 72, 0x01}); !ok || lvl != 72 || st != StateCharging {
		t.Fatalf("unexpected Razer headset parse: ok=%v lvl=%d st=%s", ok, lvl, st)
	}
	// HyperX Pulsefire Haste 2 Wireless
	if m, ok := lookupHyperXModel(0x03F0, 0x0995); !ok || m.proto != hyperxProtoMouse || m.typ != TypeMouse {
		t.Fatalf("expected HyperX mouse model for 03F0:0995, got ok=%v %+v", ok, m)
	}
	if rd, ok := parseHyperXMouseReply([]byte{0x00, 0x51, 0x00, 0x00, 64, 0x00}); !ok || rd.Level != 64 || rd.State != StateDischarging {
		t.Fatalf("unexpected HyperX mouse reply parse: ok=%v %+v", ok, rd)
	}
	// HyperX Cloud Stinger 2 Wireless
	if m, ok := lookupHyperXModel(0x03F0, 0x0A97); !ok || m.proto != hyperxProtoCloud3 {
		t.Fatalf("expected Cloud Stinger 2 Wireless, got ok=%v %+v", ok, m)
	}
	// Sony PlayStation Pulse 3D
	if lvl, st, ok := parseSonyPulseReply([]byte{0x10, 0x00, 0x00, 0x00, 90, 0x00}); !ok || lvl != 90 || st != StateDischarging {
		t.Fatalf("unexpected Sony Pulse parse: ok=%v lvl=%d st=%s", ok, lvl, st)
	}
	// Cooler Master MM712
	if lvl, st, ok := parseCoolerMasterReply([]byte{0x00, 0x52, 0x01, 0x00, 55, 0x01}); !ok || lvl != 55 || st != StateCharging {
		t.Fatalf("unexpected Cooler Master parse: ok=%v lvl=%d st=%s", ok, lvl, st)
	}
}

func TestExpandedBrandDetection(t *testing.T) {
	cases := []struct {
		name string
		want BrandID
	}{
		{"HyperX Pulsefire Haste 2 Wireless", BrandHyperX},
		{"Logitech G733 Wireless", BrandLogitech},
		{"Corsair HS80 RGB Wireless", BrandCorsair},
		{"Razer Barracuda X", BrandRazer},
		{"PlayStation Pulse 3D Wireless", BrandPlayStation},
		{"Ajazz AJ159 Pro", BrandAjazz},
		{"Redragon M916 King Pro", BrandRedragon},
		{"SteelSeries Rival 650 Wireless", BrandSteelSeries},
	}
	for _, tc := range cases {
		got := DetectBrand(DeviceBattery{Name: tc.name})
		if got.ID != tc.want {
			t.Fatalf("DetectBrand(%q) = %q, want %q", tc.name, got.ID, tc.want)
		}
	}
}
