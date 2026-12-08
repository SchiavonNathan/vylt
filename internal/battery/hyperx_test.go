//go:build windows

package battery

import (
	"testing"

	"vylt/internal/hid"
)

func padBytes(head []byte, total int) []byte {
	out := make([]byte, total)
	copy(out, head)
	return out
}

func TestParseCloudFlightReport(t *testing.T) {
	tests := []struct {
		name      string
		frame     []byte
		wantOK    bool
		wantLevel int
		wantState ChargeState
		wantMV    uint16
	}{
		{
			name:      "discharging 55% (3800 mV)",
			frame:     padBytes([]byte{0x21, 0xFF, 0x05, 0x0E, 0xD8}, 20),
			wantOK:    true,
			wantLevel: 55,
			wantState: StateDischarging,
			wantMV:    0x0ED8,
		},
		{
			name:      "discharging low 10% (0x0E 0x20)",
			frame:     padBytes([]byte{0x21, 0xFF, 0x05, 0x0E, 0x20}, 20),
			wantOK:    true,
			wantLevel: 10,
			wantState: StateDischarging,
			wantMV:    0x0E20,
		},
		{
			name:      "discharging 65% boundary (0x0E 0xF0)",
			frame:     padBytes([]byte{0x21, 0xFF, 0x05, 0x0E, 0xF0}, 20),
			wantOK:    true,
			wantLevel: 65,
			wantState: StateDischarging,
			wantMV:    0x0EF0,
		},
		{
			name:      "discharging 70% boundary (0x0F 0x00)",
			frame:     padBytes([]byte{0x21, 0xFF, 0x05, 0x0F, 0x00}, 20),
			wantOK:    true,
			wantLevel: 70,
			wantState: StateDischarging,
			wantMV:    0x0F00,
		},
		{
			name:      "discharging 100% (0x0F 0x82)",
			frame:     padBytes([]byte{0x21, 0xFF, 0x05, 0x0F, 0x82}, 20),
			wantOK:    true,
			wantLevel: 100,
			wantState: StateDischarging,
			wantMV:    0x0F82,
		},
		{
			name:      "critically low 5% (0x0D 0x20 = 3360 mV)",
			frame:     padBytes([]byte{0x21, 0xFF, 0x05, 0x0D, 0x20}, 20),
			wantOK:    true,
			wantLevel: 5,
			wantState: StateDischarging,
			wantMV:    0x0D20,
		},
		{
			name:      "plugged in and full (0x10 0x0B)",
			frame:     padBytes([]byte{0x21, 0xFF, 0x05, 0x10, 0x0B}, 20),
			wantOK:    true,
			wantLevel: 100,
			wantState: StateFull,
			wantMV:    0x100B,
		},
		{
			name:      "plugged in and charging (0x10 0x14)",
			frame:     padBytes([]byte{0x21, 0xFF, 0x05, 0x10, 0x14}, 20),
			wantOK:    true,
			wantLevel: -1,
			wantState: StateCharging,
			wantMV:    0x1014,
		},
		{
			name:      "plugged in and charging high voltage (0x11 0x05)",
			frame:     padBytes([]byte{0x21, 0xFF, 0x05, 0x11, 0x05}, 20),
			wantOK:    true,
			wantLevel: -1,
			wantState: StateCharging,
			wantMV:    0x1105,
		},
		{
			name:      "headset powered off (0x00 0x00 with header)",
			frame:     padBytes([]byte{0x21, 0xFF, 0x05, 0x00, 0x00}, 20),
			wantOK:    true,
			wantLevel: -1,
			wantState: StateOffline,
			wantMV:    0,
		},
		{
			name:      "unsolicited 15-byte battery push",
			frame:     padBytes([]byte{0x00, 0x00, 0x00, 0x0F, 0x46}, 15),
			wantOK:    true,
			wantLevel: 85,
			wantState: StateDischarging,
			wantMV:    0x0F46,
		},
		{
			name:   "unrelated power push rejected",
			frame:  []byte{0x64, 0x01},
			wantOK: false,
		},
		{
			name:   "invalid status byte rejected",
			frame:  padBytes([]byte{0x21, 0xFF, 0x05, 0x99, 0x00}, 20),
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseCloudFlightReport(tc.frame)
			if ok != tc.wantOK {
				t.Fatalf("ok=%v, want %v (got=%+v)", ok, tc.wantOK, got)
			}
			if !ok {
				return
			}
			if got.Level != tc.wantLevel || got.State != tc.wantState || got.VoltageMV != tc.wantMV {
				t.Fatalf("got {Level:%d State:%s VoltageMV:0x%04X}, want {Level:%d State:%s VoltageMV:0x%04X}",
					got.Level, got.State, got.VoltageMV, tc.wantLevel, tc.wantState, tc.wantMV)
			}
		})
	}
}

func TestHyperXModelsAndReplyParsers(t *testing.T) {
	// Cloud Flight (both Kingston revisions + HP rev)
	for _, vp := range [][2]uint16{{0x0951, 0x16C4}, {0x0951, 0x1723}, {0x0951, 0x1749}, {0x03F0, 0x0E90}} {
		m, ok := lookupHyperXModel(vp[0], vp[1])
		if !ok || m.proto != hyperxProtoFlight {
			t.Fatalf("expected hyperxProtoFlight for %04X:%04X, got ok=%v proto=%v", vp[0], vp[1], ok, m.proto)
		}
	}

	// Cloud Flight S
	if m, ok := lookupHyperXModel(0x0951, 0x16EA); !ok || m.proto != hyperxProtoFlightS {
		t.Fatalf("expected hyperxProtoFlightS for 0951:16EA, got ok=%v proto=%v", ok, m.proto)
	}
	if !parseHyperXFlightSReply(padBytes([]byte{0x0B, 0x00, 0xBB, 0x02, 0x00, 0x00, 0x00, 73}, 62), 0x02) {
		t.Fatal("expected valid Flight S battery reply")
	}
	if parseHyperXFlightSReply(padBytes([]byte{0x0B, 0x00, 0xBB, 0x03, 0x01, 0x00, 0x00, 0}, 62), 0x02) {
		t.Fatal("expected charging reply not to match level cmd 0x02")
	}

	// Cloud Flight PS / Cloud II
	if m, ok := lookupHyperXModel(0x03F0, 0x0C8C); !ok || m.proto != hyperxProtoCloud2 {
		t.Fatalf("expected hyperxProtoCloud2 for 03F0:0C8C, got ok=%v proto=%v", ok, m.proto)
	}
	if !parseHyperXCloud2Reply(padBytes([]byte{0x06, 0xFF, 0xBB, 0x02, 0x00, 0x0E, 0xD8, 75}, 20), 0x02) {
		t.Fatal("expected valid Cloud II battery reply")
	}

	// Candidate endpoint check includes Cloud III S (UsagePage 0x01C0) and standard vendor pages
	if !isHyperXCandidateEndpoint(hid.DeviceInfo{VendorID: 0x0951, ProductID: 0x16C4, UsagePage: 0xFF53, Usage: 0x0303}) {
		t.Fatal("expected Cloud Flight FF53 endpoint to match candidate filter")
	}
	if !isHyperXCandidateEndpoint(hid.DeviceInfo{VendorID: 0x03F0, ProductID: 0x06BE, UsagePage: 0x01C0, Usage: 0x0001}) {
		t.Fatal("expected Cloud III S 01C0 endpoint to match candidate filter")
	}
}

func TestCloudFlightPassiveWakeEvents(t *testing.T) {
	ep := hid.DeviceInfo{
		VendorID:       0x0951,
		ProductID:      0x1723,
		UsagePage:      0xFFC0,
		InputReportLen: 2,
	}
	if !isPushCapableReceiver(ep) {
		t.Fatal("expected Cloud Flight 0xFFC0 2-byte endpoint to be push-capable")
	}
	if !isRelevantHIDEvent(ep, []byte{0x64, 0x01}) {
		t.Fatal("expected power-on event (0x64 0x01) to trigger refresh")
	}
	if !isRelevantHIDEvent(ep, []byte{0x64, 0x03}) {
		t.Fatal("expected power-off event (0x64 0x03) to trigger refresh")
	}
	if isRelevantHIDEvent(ep, []byte{0x65, 0x04}) {
		t.Fatal("expected mic mute event (0x65 0x04) not to trigger battery refresh")
	}
}
