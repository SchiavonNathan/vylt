//go:build windows

package battery

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vylt/internal/hid"
)

func TestDriverRegistryDispatchPriorityDedupAndExtraClaim(t *testing.T) {
	reg := NewDriverRegistry()

	var calls []string

	// Wildcard low-priority driver (priority 50)
	reg.Register(FuncDriver{
		DriverName:     "wildcard-low",
		DriverPriority: 50,
		DriverPass:     PassPrimary,
		MatchFn:        func(hid.DeviceInfo) bool { return true },
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			calls = append(calls, "wildcard-low")
			return []DeviceBattery{{ID: "wild", Name: "Wildcard", Level: 10, State: StateDischarging}}, nil, true
		},
	})

	// VID-specific higher-priority driver (priority 10) that returns ok=false on first PID and claims on second
	reg.Register(FuncDriver{
		DriverName:     "vendor-high",
		DriverPriority: 10,
		DriverPass:     PassPrimary,
		VIDs:           []uint16{0x248A},
		MatchFn:        func(ep hid.DeviceInfo) bool { return ep.VendorID == 0x248A },
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			calls = append(calls, "vendor-high")
			if ep.ProductID == 0x5B2F {
				return []DeviceBattery{{ID: "delux-m800", Name: "Delux M800 (Rx)", Level: 70, State: StateDischarging}}, nil, true
			}
			if ep.ProductID == 0x5B2E {
				// Cable claims receiver VID:PID and replaces device with same ID
				return []DeviceBattery{{ID: "delux-m800", Name: "Delux M800 (Cable)", Level: 100, State: StateFull}}, []string{"248A:5B2F"}, true
			}
			return nil, nil, false
		},
	})

	// Fallback pass driver (runs only if PassPrimary didn't claim VID:PID)
	reg.Register(FuncDriver{
		DriverName:     "fallback-dongle",
		DriverPriority: 10,
		DriverPass:     PassFallback,
		VIDs:           []uint16{0x2DC8},
		MatchFn:        func(ep hid.DeviceInfo) bool { return ep.VendorID == 0x2DC8 },
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			calls = append(calls, "fallback-dongle")
			return []DeviceBattery{{ID: "hid:2DC8:3010", Name: "8BitDo", Level: -1, State: StateOffline}}, nil, true
		},
	})

	endpoints := []hid.DeviceInfo{
		{VendorID: 0x248A, ProductID: 0x5B2F}, // matched by vendor-high
		{VendorID: 0x248A, ProductID: 0x5B2F}, // duplicate VID:PID -> skipped
		{VendorID: 0x248A, ProductID: 0x5B2E}, // cable -> replaces delux-m800
		{VendorID: 0x2DC8, ProductID: 0x3010}, // claimed by wildcard-low in primary
	}

	devs, claimed := reg.Scan(endpoints)
	if len(devs) != 2 {
		t.Fatalf("expected 2 merged devices, got %d: %+v", len(devs), devs)
	}
	if devs[0].ID != "delux-m800" || devs[0].Name != "Delux M800 (Cable)" || devs[0].Level != 100 {
		t.Fatalf("expected cable device to replace receiver device, got %+v", devs[0])
	}
	if !claimed["248A:5B2F"] || !claimed["248A:5B2E"] || !claimed["2DC8:3010"] {
		t.Fatalf("unexpected claimed map: %+v", claimed)
	}
	// fallback-dongle should NOT have run because wildcard-low claimed 2DC8:3010 in PassPrimary
	for _, c := range calls {
		if c == "fallback-dongle" {
			t.Fatalf("fallback-dongle should not run for already claimed VID:PID; calls=%v", calls)
		}
	}
}

func TestDriverRegistryFallbackRunsWhenUnclaimed(t *testing.T) {
	reg := NewDriverRegistry()
	reg.Register(FuncDriver{
		DriverName:     "fallback-only",
		DriverPriority: 10,
		DriverPass:     PassFallback,
		VIDs:           []uint16{0x2DC8},
		MatchFn:        func(ep hid.DeviceInfo) bool { return ep.VendorID == 0x2DC8 },
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			return []DeviceBattery{{ID: "hid:2DC8:3010", Name: "8BitDo Idle", Level: -1, State: StateOffline}}, nil, true
		},
	})

	devs, claimed := reg.Scan([]hid.DeviceInfo{{VendorID: 0x2DC8, ProductID: 0x3010}})
	if len(devs) != 1 || devs[0].Name != "8BitDo Idle" || !claimed["2DC8:3010"] {
		t.Fatalf("expected fallback driver to claim endpoint, got devs=%+v claimed=%+v", devs, claimed)
	}
}

func TestDefaultDriverRegistryRouting(t *testing.T) {
	reg := DefaultDriverRegistry()
	all := reg.Drivers()
	if len(all) < 12 {
		t.Fatalf("expected at least 12 registered drivers, got %d", len(all))
	}

	seen := make(map[string]bool)
	for _, d := range all {
		if d.Name() == "" {
			t.Fatal("registered driver has empty name")
		}
		if seen[d.Name()] {
			t.Fatalf("duplicate registered driver name: %q", d.Name())
		}
		seen[d.Name()] = true
	}

	cases := []struct {
		name       string
		ep         hid.DeviceInfo
		pass       DriverPass
		wantDriver string
	}{
		{
			name:       "compx_17b",
			ep:         hid.DeviceInfo{VendorID: 0x373B, ProductID: 0x11D9, UsagePage: 0xFF02, InputReportLen: 17, OutputReportLen: 17},
			pass:       PassPrimary,
			wantDriver: "compx-17b",
		},
		{
			name:       "mchose_headset",
			ep:         hid.DeviceInfo{VendorID: 0x291D, ProductID: 0x385D, UsagePage: 0xFF90},
			pass:       PassPrimary,
			wantDriver: "mchose-headset",
		},
		{
			name:       "logitech_hidpp",
			ep:         hid.DeviceInfo{VendorID: 0x046D, ProductID: 0xC547, UsagePage: 0xFF00, OutputReportLen: 20},
			pass:       PassPrimary,
			wantDriver: "logitech-hidpp",
		},
		{
			name:       "razer_91b",
			ep:         hid.DeviceInfo{VendorID: 0x1532, ProductID: 0x00B7, FeatureReportLen: 91},
			pass:       PassPrimary,
			wantDriver: "razer-wireless",
		},
		{
			name:       "hyperx_cloud_flight",
			ep:         hid.DeviceInfo{VendorID: 0x0951, ProductID: 0x16C4, UsagePage: 0xFF00, InputReportLen: 20, OutputReportLen: 20},
			pass:       PassPrimary,
			wantDriver: "hyperx-wireless",
		},
		{
			name:       "steelseries_aerox",
			ep:         hid.DeviceInfo{VendorID: 0x1038, ProductID: 0x183A, UsagePage: 0xFF00},
			pass:       PassPrimary,
			wantDriver: "steelseries-wireless",
		},
		{
			name:       "corsair_slipstream",
			ep:         hid.DeviceInfo{VendorID: 0x1B1C, ProductID: 0x1B94, UsagePage: 0xFF42},
			pass:       PassPrimary,
			wantDriver: "corsair-wireless",
		},
		{
			name:       "sony_dualsense",
			ep:         hid.DeviceInfo{VendorID: 0x054C, ProductID: 0x0CE6, UsagePage: 0x0001, Usage: 0x0005},
			pass:       PassPrimary,
			wantDriver: "sony-controller",
		},
		{
			name:       "sonix_20b",
			ep:         hid.DeviceInfo{VendorID: 0x05AC, ProductID: 0x024F, Manufacturer: "SONiX", UsagePage: 0xFF02, OutputReportLen: 20},
			pass:       PassPrimary,
			wantDriver: "sonix-20b-keyboard",
		},
		{
			name:       "delux_m800",
			ep:         hid.DeviceInfo{VendorID: 0x248A, ProductID: 0x5B2F, UsagePage: 0xFF00, FeatureReportLen: 33},
			pass:       PassPrimary,
			wantDriver: "delux-m800",
		},
		{
			name:       "delux_m400_shinetek",
			ep:         hid.DeviceInfo{VendorID: 0x1A2C, ProductID: 0x8FFF, UsagePage: 0xFF02, Usage: 0x0002, InputReportLen: 65, OutputReportLen: 65, Manufacturer: "Shinetek Technology", Product: "USB Composite Device"},
			pass:       PassPrimary,
			wantDriver: "delux-m400-shinetek",
		},
		{
			name:       "xenta_m900",
			ep:         hid.DeviceInfo{VendorID: 0x1D57, ProductID: 0xFA65, UsagePage: 0x000A, InputReportLen: 5},
			pass:       PassPrimary,
			wantDriver: "xenta-1d57",
		},
		{
			name:       "8bitdo_fallback",
			ep:         hid.DeviceInfo{VendorID: 0x2DC8, ProductID: 0x3010, UsagePage: 0xFF00},
			pass:       PassFallback,
			wantDriver: "8bitdo-fallback",
		},
		{
			name:       "sonix_ff13_fallback",
			ep:         hid.DeviceInfo{VendorID: 0x05AC, ProductID: 0x024F, Manufacturer: "SONiX", UsagePage: 0xFF13},
			pass:       PassFallback,
			wantDriver: "sonix-ff13-fallback",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			matches := reg.MatchingDrivers(tc.ep, tc.pass)
			if len(matches) == 0 {
				t.Fatalf("no matching driver for %s", tc.name)
			}
			if matches[0].Name() != tc.wantDriver {
				t.Fatalf("expected top driver %q, got %q", tc.wantDriver, matches[0].Name())
			}
		})
	}
}

type hidPacketFixture struct {
	Name            string `json:"name"`
	Protocol        string `json:"protocol"`
	Variant         string `json:"variant,omitempty"`
	Hex             string `json:"hex"`
	ExpectOK        bool   `json:"expect_ok"`
	ExpectLevel     *int   `json:"expect_level,omitempty"`
	ExpectMinLevel  *int   `json:"expect_min_level,omitempty"`
	ExpectMaxLevel  *int   `json:"expect_max_level,omitempty"`
	ExpectState     string `json:"expect_state,omitempty"`
	ExpectVoltageMV uint16 `json:"expect_voltage_mv,omitempty"`
}

func decodeHexFixture(t *testing.T, s string) []byte {
	t.Helper()
	clean := strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), "\t", "")
	b, err := hex.DecodeString(clean)
	if err != nil {
		t.Fatalf("invalid hex fixture %q: %v", s, err)
	}
	return b
}

func TestRecordedHIDPacketFixtures(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "hid_fixtures.json"))
	if err != nil {
		t.Fatalf("failed to read testdata/hid_fixtures.json: %v", err)
	}
	var fixtures []hidPacketFixture
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatalf("failed to parse testdata/hid_fixtures.json: %v", err)
	}
	if len(fixtures) == 0 {
		t.Fatal("expected at least one recorded HID fixture")
	}

	for _, fx := range fixtures {
		t.Run(fx.Name, func(t *testing.T) {
			payload := decodeHexFixture(t, fx.Hex)

			var (
				gotOK    bool
				gotLevel int
				gotState ChargeState
				gotMV    uint16
			)

			switch fx.Protocol {
			case "logitech_adc_1f20":
				gotLevel, gotState, gotMV, gotOK = parseLogitechADC1F20(payload)
			case "steelseries_mouse":
				gotLevel, gotState, gotOK = parseSteelSeriesMouseReply(payload)
			case "steelseries_headset":
				var kind steelSeriesKind
				switch fx.Variant {
				case "arctis17":
					kind = ssKindHeadsetArctis17
				case "arctis9":
					kind = ssKindHeadsetArctis9
				case "arctis_pro":
					kind = ssKindHeadsetArctisPro
				case "nova":
					kind = ssKindHeadsetNova
				default:
					t.Fatalf("unknown steelseries_headset variant %q", fx.Variant)
				}
				gotLevel, gotState, gotOK = parseSteelSeriesHeadsetReply(kind, payload)
			case "corsair_bragi_battery":
				gotLevel, gotOK = parseCorsairBragiBattery(payload)
			case "corsair_bragi_charge":
				lvl := 60
				if fx.ExpectState == string(StateFull) {
					lvl = 100
				}
				gotState, gotOK = parseCorsairBragiChargeState(payload, lvl)
			case "razer_headset":
				gotLevel, gotState, gotOK = parseRazerHeadsetBatteryReply(payload)
			case "sony_pulse":
				gotLevel, gotState, gotOK = parseSonyPulseReply(payload)
			case "coolermaster_mouse":
				gotLevel, gotState, gotOK = parseCoolerMasterReply(payload)
			case "delux_m800_info":
				r, ok := parseDeluxM800Info(payload)
				gotOK = ok
				gotLevel = r.Level
				if r.Full {
					gotState = StateFull
				} else if r.Charging {
					gotState = StateCharging
				} else if r.Linked {
					gotState = StateDischarging
				} else {
					gotState = StateOffline
				}
			case "xenta_frame":
				f, ok := parseXentaFrame(payload)
				gotOK = ok
				gotLevel = f.Level
			case "hyperx_cloud_flight":
				r, ok := parseCloudFlightReport(payload)
				gotOK = ok
				gotLevel = r.Level
				gotState = r.State
				gotMV = r.VoltageMV
			case "hyperx_mouse":
				r, ok := parseHyperXMouseReply(payload)
				gotOK = ok
				gotLevel = r.Level
				gotState = r.State
			case "compx_17b":
				gotLevel, gotState, gotMV, _, gotOK = parseCompxBatteryReply(payload)
			case "mchose_headset":
				gotLevel, gotState, gotOK = parseMCHOSEHeadsetReply(payload)
			default:
				t.Fatalf("unsupported fixture protocol %q", fx.Protocol)
			}

			if gotOK != fx.ExpectOK {
				t.Fatalf("ok=%v, want %v (level=%d state=%s mv=%d)", gotOK, fx.ExpectOK, gotLevel, gotState, gotMV)
			}
			if !fx.ExpectOK {
				return
			}
			if fx.ExpectLevel != nil && gotLevel != *fx.ExpectLevel {
				t.Errorf("level=%d, want %d", gotLevel, *fx.ExpectLevel)
			}
			if fx.ExpectMinLevel != nil && gotLevel < *fx.ExpectMinLevel {
				t.Errorf("level=%d, want >= %d", gotLevel, *fx.ExpectMinLevel)
			}
			if fx.ExpectMaxLevel != nil && gotLevel > *fx.ExpectMaxLevel {
				t.Errorf("level=%d, want <= %d", gotLevel, *fx.ExpectMaxLevel)
			}
			if fx.ExpectState != "" && string(gotState) != fx.ExpectState {
				t.Errorf("state=%q, want %q", gotState, fx.ExpectState)
			}
			if fx.ExpectVoltageMV != 0 && gotMV != fx.ExpectVoltageMV {
				t.Errorf("voltage_mv=%d, want %d", gotMV, fx.ExpectVoltageMV)
			}
		})
	}
}

func TestCompxWiredEndpointDetection(t *testing.T) {
	if isCompxWiredEndpoint(hid.DeviceInfo{Product: "Wireless mouse 8k dongle-L"}, true) {
		t.Fatal("8K dongle must remain 2.4 GHz even if mouse reports charging")
	}
	if !isCompxWiredEndpoint(hid.DeviceInfo{Product: "ATK A9 Air"}, true) {
		t.Fatal("direct mouse endpoint reporting charging must be detected as USB")
	}
	if isCompxWiredEndpoint(hid.DeviceInfo{Product: "ATK A9 Air"}, false) {
		t.Fatal("non-charging generic product name should default to 2.4 GHz")
	}
	if !isCompxWiredEndpoint(hid.DeviceInfo{Product: "ATK F1 Wired Mode"}, false) {
		t.Fatal("explicit wired product name must be detected as USB")
	}
}
