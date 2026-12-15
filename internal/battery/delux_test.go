//go:build windows

package battery

import (
	"testing"

	"vylt/internal/hid"
)

func TestParseDeluxM800Info(t *testing.T) {
	// Real capture on 248A:5B2F (Delux M800): 40% (0x28), discharging.
	m800Rx := []byte{
		0x0C, 0x01, 0x20, 0x00, 0x02, 0x01, 0x10, 0x00,
		0x4D, 0x38, 0x30, 0x30, 0x29, 0x01, 0x00, 0x25,
		0x25, 0xFF, 0x28, 0x00, 0xFF, 0x00, 0x00, 0x00,
		0x07, 0x04, 0x20, 0x38, 0xFF, 0xC7, 0x67, 0x09, 0x6D,
	}
	got, ok := parseDeluxM800Info(m800Rx)
	if !ok || !got.Linked || got.Level != 40 || got.Charging || got.Full || string(got.Model[:]) != "M800" {
		t.Fatalf("unexpected M800 rx parse: ok=%v got=%+v", ok, got)
	}
	if name, vendor := deluxM800ModelName("USB Gaming Mouse", got.Model); name != "Delux M800" || vendor != "Delux" {
		t.Fatalf("unexpected M800 model name: %q / %q", name, vendor)
	}

	// Real capture from M800Control (M802 / M800 Pro on USB cable): state 1 (charging)
	// reports bogus 100% (0x64) due to charger voltage, so Level must be -1 while Charging==true.
	m802Cable := []byte{
		0x0C, 0x01, 0x20, 0x00, 0x01, 0x01, 0x10, 0x00,
		0x4D, 0x38, 0x30, 0x32, 0x25, 0x01, 0x00, 0x70,
		0x15, 0xFF, 0x64, 0x01, 0xFF, 0x01, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0xFF, 0x53, 0x15, 0x87, 0x06,
	}
	got, ok = parseDeluxM800Info(m802Cable)
	if !ok || !got.Linked || got.Level != -1 || !got.Charging || got.Full || string(got.Model[:]) != "M802" {
		t.Fatalf("unexpected M802 cable parse: ok=%v got=%+v", ok, got)
	}
	if name, vendor := deluxM800ModelName("USB Gaming Mouse", got.Model); name != "Delux M800 Pro" || vendor != "Delux" {
		t.Fatalf("unexpected M802 model name: %q / %q", name, vendor)
	}

	// Ninjutso Sora shares 248A:5B2F platform
	if name, vendor := deluxM800ModelName("Ninjutso Sora Receiver", [4]byte{'M', '8', '0', '0'}); name != "Ninjutso Sora" || vendor != "Ninjutso" {
		t.Fatalf("unexpected Sora model name: %q / %q", name, vendor)
	}

	// Full charge (state == 2) -> 100% + Full
	fullPkt := make([]byte, 33)
	fullPkt[0], fullPkt[1], fullPkt[2], fullPkt[6] = 0x0C, 0x01, 0x20, 0x10
	copy(fullPkt[8:12], "M802")
	fullPkt[18], fullPkt[19] = 99, 2
	got, ok = parseDeluxM800Info(fullPkt)
	if !ok || !got.Linked || got.Level != 100 || !got.Charging || !got.Full {
		t.Fatalf("unexpected full parse: ok=%v got=%+v", ok, got)
	}

	// Sleeping / unlinked receiver
	sleepPkt := make([]byte, 33)
	sleepPkt[0], sleepPkt[1], sleepPkt[2] = 0x0C, 0x01, 0x20
	got, ok = parseDeluxM800Info(sleepPkt)
	if !ok || got.Linked || got.Level != -1 {
		t.Fatalf("expected unlinked reading, got ok=%v %+v", ok, got)
	}

	// Invalid packets rejected
	badPct := make([]byte, 33)
	badPct[0], badPct[2], badPct[18] = 0x0C, 0x20, 101
	if _, ok := parseDeluxM800Info(badPct); ok {
		t.Fatal("expected level > 100 to be rejected")
	}
	badState := make([]byte, 33)
	badState[0], badState[2], badState[19] = 0x0C, 0x20, 3
	if _, ok := parseDeluxM800Info(badState); ok {
		t.Fatal("expected state > 2 to be rejected")
	}
	if _, ok := parseDeluxM800Info([]byte{0x0C, 0x01, 0x21}); ok {
		t.Fatal("expected short/wrong cmd packet to be rejected")
	}
}

func TestParseXentaAndDeluxM900Frames(t *testing.T) {
	// Delux M900 Pro real captures (omarchy-delux-m900)
	f, ok := parseXentaFrame([]byte{0x03, 0x3D, 0x40, 0x03, 0x46})
	if !ok || f.Model != 0x3D || f.State != xentaStateCharging || f.Level != 70 {
		t.Fatalf("unexpected M900 Pro charging frame: ok=%v %+v", ok, f)
	}
	f, ok = parseXentaFrame([]byte{0x03, 0x3D, 0x40, 0x01, 0x4D})
	if !ok || f.Model != 0x3D || f.State != xentaStateBattery || f.Level != 77 {
		t.Fatalf("unexpected M900 Pro discharging frame: ok=%v %+v", ok, f)
	}
	// Event 0x41 (M900 Pro model 0x50, Inphic 0x73, Attack Shark V6)
	f, ok = parseXentaFrame([]byte{0x03, 0x50, 0x41, 0x01, 0x3C})
	if !ok || f.Model != 0x50 || f.Level != 60 {
		t.Fatalf("unexpected M900 Pro event 0x41 frame: ok=%v %+v", ok, f)
	}
	// Full charge state 0x02
	f, ok = parseXentaFrame([]byte{0x03, 0x3D, 0x40, 0x02, 0x64})
	if !ok || f.State != xentaStateFull || f.Level != 100 {
		t.Fatalf("unexpected M900 Pro full frame: ok=%v %+v", ok, f)
	}

	// ARDOR GAMING Fury V2 quarter tiers
	f, ok = parseXentaFrame([]byte{0x03, 0x00, 0x40, 0x73, 0x08})
	if !ok || f.Level != 75 || f.State != xentaStateBattery {
		t.Fatalf("unexpected Fury V2 75%% frame: ok=%v %+v", ok, f)
	}
	if _, ok := parseXentaFrame([]byte{0x03, 0x00, 0x40, 0x53, 0x0A}); ok {
		t.Fatal("expected invalid Fury V2 tier to be rejected")
	}

	// Reject link-blink false zero, command ACKs, out-of-range percentage, short frames
	rejects := [][]byte{
		{0x03, 0xE5, 0x01, 0x00, 0x00}, // link blink
		{0x03, 0x3D, 0x50, 0x00, 0x06}, // command ACK
		{0x03, 0x3D, 0x10, 0x04, 0x00}, // DPI stage change
		{0x03, 0xE5, 0x40, 0x01, 0xC8}, // > 100%
		{0x03, 0xE5, 0x40},             // too short
		{0x02, 0xE5, 0x40, 0x01, 0x32}, // wrong report ID
	}
	for _, raw := range rejects {
		if got, ok := parseXentaFrame(raw); ok {
			t.Fatalf("expected frame % X to be rejected, got %+v", raw, got)
		}
	}
}

func TestPickXentaFrameAndScaling(t *testing.T) {
	// Lone 100% reconnect frame is ignored
	if _, ok := pickXentaFrame([]xentaFrame{{Model: 0x3D, Level: 100, State: xentaStateBattery}}); ok {
		t.Fatal("expected lone 100% reconnect frame to be ignored")
	}
	// Confirmed pair wins over initial bogus 100%
	got, ok := pickXentaFrame([]xentaFrame{
		{Model: 0x3D, Level: 100, State: xentaStateBattery},
		{Model: 0x3D, Level: 62, State: xentaStateBattery},
		{Model: 0x3D, Level: 62, State: xentaStateBattery},
	})
	if !ok || got.Level != 62 {
		t.Fatalf("expected confirmed 62%%, got ok=%v %+v", ok, got)
	}

	// Tens scaling for Attack Shark X6/R1 (0x10) and DELL MS420DS on FA60
	if pct := xentaScalePercent(xentaRxPID, 0x10, "", 9); pct != 90 {
		t.Fatalf("expected 90%% for X6/R1, got %d", pct)
	}
	if pct := xentaScalePercent(xentaRxPID, 0x00, "MS420DS", 10); pct != 100 {
		t.Fatalf("expected 100%% for MS420DS, got %d", pct)
	}
	if pct := xentaScalePercent(xentaRx8KPID, 0x3D, "", 77); pct != 77 {
		t.Fatalf("expected 77%% for M900 Pro, got %d", pct)
	}
}

func TestDeluxEndpointsAndModelNames(t *testing.T) {
	m800Ep := hid.DeviceInfo{VendorID: 0x248A, ProductID: 0x5B2F, UsagePage: 0xFF00, Usage: 0x0001, FeatureReportLen: 33}
	if !isDeluxM800Endpoint(m800Ep) {
		t.Fatal("expected 248A:5B2F FF00/0001 33B to match Delux M800 endpoint")
	}
	m900Ep := hid.DeviceInfo{VendorID: 0x1D57, ProductID: 0xFA65, UsagePage: 0x000A, InputReportLen: 5}
	if !isXentaCandidateEndpoint(m900Ep) {
		t.Fatal("expected 1D57:FA65 000A 5B to match Xenta/Delux M900 endpoint")
	}
	if !isPushCapableReceiver(m900Ep) {
		t.Fatal("expected 1D57:FA65 to be push-capable")
	}
	if !isRelevantHIDEvent(m900Ep, []byte{0x03, 0x3D, 0x40, 0x01, 0x4D}) {
		t.Fatal("expected valid M900 Pro power frame to be relevant")
	}
	if isRelevantHIDEvent(m900Ep, []byte{0x03, 0x3D, 0x50, 0x00, 0x06}) {
		t.Fatal("expected command ACK not to be relevant")
	}

	// Model names
	if name, vendor := xentaModelInfo(xentaRx8KPID, 0x3D, true, ""); name != "Delux M900 Pro" || vendor != "Delux" {
		t.Fatalf("unexpected FA65 0x3D model info: %q / %q", name, vendor)
	}
	if name, vendor := xentaModelInfo(xentaRxPID, 0x3D, true, ""); name != "Delux M900 Pro" || vendor != "Delux" {
		t.Fatalf("unexpected FA60 0x3D model info: %q / %q", name, vendor)
	}
	if name, vendor := xentaModelInfo(xentaRxPID, 0xE5, true, ""); name != "Attack Shark V3 Pro" || vendor != "Attack Shark" {
		t.Fatalf("unexpected FA60 0xE5 model info: %q / %q", name, vendor)
	}
	if name := knownModelName(0x3554, 0xFB23); name != "Delux Wireless Mouse" {
		t.Fatalf("expected knownModelName for 3554:FB23, got %q", name)
	}

	// Delux M400 revisions: unlisted Telink 248A PID, Xenta 1D57 UP=0x000B, Beken 25A7, dock 2027
	m400Telink := hid.DeviceInfo{VendorID: 0x248A, ProductID: 0x5B99, UsagePage: 0xFF00, Usage: 0x0001, FeatureReportLen: 33, Product: "Delux M400 Wireless"}
	if !isDeluxM800Endpoint(m400Telink) {
		t.Fatal("expected Delux M400 on unlisted 248A PID to match Delux M800/Telink endpoint")
	}
	m400Up0B := hid.DeviceInfo{VendorID: 0x1D57, ProductID: 0xFA99, UsagePage: 0x000B, InputReportLen: 5, Product: "Delux M400 2.4G"}
	if !isXentaCandidateEndpoint(m400Up0B) || !isXentaReceiverEndpoint(m400Up0B) {
		t.Fatal("expected Delux M400 on 1D57 UP=0x000B to match Xenta candidate and receiver")
	}
	m400Beken := hid.DeviceInfo{VendorID: 0x25A7, ProductID: 0xFA60, UsagePage: 0x000A, InputReportLen: 5, Product: "Delux M400"}
	if !isXentaCandidateEndpoint(m400Beken) || !isXentaReceiverEndpoint(m400Beken) {
		t.Fatal("expected Delux M400 on 25A7 UP=0x000A to match Xenta candidate and receiver")
	}
	m400Wired := hid.DeviceInfo{VendorID: 0x1D57, ProductID: 0xFA99, UsagePage: 0x000A, InputReportLen: 5, Product: "Delux M400 Wired"}
	if isXentaReceiverEndpoint(m400Wired) {
		t.Fatal("expected explicitly wired Delux M400 not to be treated as wireless receiver")
	}
	if !isXentaMousePID(0x2027) {
		t.Fatal("expected 0x2027 dock/wired PID to be recognized as Xenta mouse PID")
	}
}

func TestDeluxM400ShinetekProtocol(t *testing.T) {
	// Exact endpoint from real Delux M400 diagnostic (1A2C:8FFF Shinetek Technology)
	m400Rx := hid.DeviceInfo{
		VendorID:        0x1A2C,
		ProductID:       0x8FFF,
		UsagePage:       0xFF02,
		Usage:           0x0002,
		InputReportLen:  65,
		OutputReportLen: 65,
		Manufacturer:    "Shinetek Technology",
		Product:         "USB Composite Device",
	}
	if !isDeluxShinetekEndpoint(m400Rx) {
		t.Fatal("expected 1A2C:8FFF FF02/0002 65B to match Delux M400 Shinetek endpoint")
	}
	m400Cable := hid.DeviceInfo{
		VendorID:        0x1A2C,
		ProductID:       0x9046,
		UsagePage:       0xFF02,
		Usage:           0x0002,
		InputReportLen:  65,
		OutputReportLen: 65,
	}
	if !isDeluxShinetekEndpoint(m400Cable) {
		t.Fatal("expected 1A2C:9046 FF02/0002 65B to match Delux M400 USB endpoint")
	}
	// Wrong usage page on same VID:PID must not match
	if isDeluxShinetekEndpoint(hid.DeviceInfo{VendorID: 0x1A2C, ProductID: 0x8FFF, UsagePage: 0xFF01, Usage: 0xFF01, InputReportLen: 4}) {
		t.Fatal("expected FF01/FF01 4B endpoint not to match")
	}

	// Verify query packet layouts
	qRx := buildDeluxShinetekQuery(deluxM400RxPID)
	if len(qRx) != 65 || qRx[0] != 0x00 || qRx[1] != 0xBB || qRx[2] != 0xAA || qRx[3] != 0x99 || qRx[4] != 0x88 || qRx[5] != 0x09 || qRx[6] != 0xFD {
		t.Fatalf("unexpected 2.4G query bytes: %X", qRx[:8])
	}
	qCable := buildDeluxShinetekQuery(deluxM400CablePID)
	if len(qCable) != 65 || qCable[0] != 0x00 || qCable[1] != 0x08 || qCable[2] != 0xFD {
		t.Fatalf("unexpected USB query bytes: %X", qCable[:4])
	}

	// 2.4G connected & discharging (78%), with leading HID Report ID 0x00
	resp24G := make([]byte, 65)
	copy(resp24G[1:], []byte{0xAA, 0x55, 0xCC, 0x33, 0x00, 78, 0x01})
	got, ok := parseDeluxShinetekReply(resp24G)
	if !ok || !got.Linked || got.Level != 78 || got.Charging || got.Full {
		t.Fatalf("unexpected 2.4G parse: ok=%v got=%+v", ok, got)
	}

	// USB charging (55%), without leading 0x00
	respChg := []byte{0xAA, 0x55, 0xCC, 0x33, 0x00, 55, 0x03, 0x00}
	got, ok = parseDeluxShinetekReply(respChg)
	if !ok || !got.Linked || got.Level != 55 || !got.Charging || got.Full {
		t.Fatalf("unexpected charging parse: ok=%v got=%+v", ok, got)
	}

	// USB full charge (100%)
	respFull := []byte{0x00, 0xAA, 0x55, 0xCC, 0x33, 0x00, 100, 0x03}
	got, ok = parseDeluxShinetekReply(respFull)
	if !ok || !got.Linked || got.Level != 100 || !got.Charging || !got.Full {
		t.Fatalf("unexpected full parse: ok=%v got=%+v", ok, got)
	}

	// Sleeping / unlinked (status == 0x00)
	respSleep := []byte{0x00, 0xAA, 0x55, 0xCC, 0x33, 0x00, 0x00, 0x00}
	got, ok = parseDeluxShinetekReply(respSleep)
	if !ok || got.Linked || got.Level != -1 {
		t.Fatalf("unexpected sleeping parse: ok=%v got=%+v", ok, got)
	}

	// Invalid header or out-of-range level rejected
	if _, ok := parseDeluxShinetekReply([]byte{0x00, 0xAA, 0x55, 0xCC, 0x33, 0x00, 101, 0x01}); ok {
		t.Fatal("expected level > 100 to be rejected")
	}
	if _, ok := parseDeluxShinetekReply([]byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x00, 50, 0x01}); ok {
		t.Fatal("expected bad magic header to be rejected")
	}

	// Model naming & ID unification
	name, vendor, devID := deluxShinetekModelInfo(m400Rx)
	if name != "Delux M400" || vendor != "Delux" || devID != "hid:1A2C:M400" {
		t.Fatalf("unexpected M400 rx model info: %q / %q / %q", name, vendor, devID)
	}
	name, vendor, devID = deluxShinetekModelInfo(m400Cable)
	if name != "Delux M400" || vendor != "Delux" || devID != "hid:1A2C:M400" {
		t.Fatalf("unexpected M400 cable model info: %q / %q / %q", name, vendor, devID)
	}
	if known := knownModelName(0x1A2C, 0x8FFF); known != "Delux M400" {
		t.Fatalf("expected knownModelName(1A2C:8FFF) = Delux M400, got %q", known)
	}
}
