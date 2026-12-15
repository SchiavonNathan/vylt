//go:build windows

package battery

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"vylt/internal/hid"
)

var (
	defaultRegistryOnce sync.Once
	defaultRegistry     *DriverRegistry
)

// DefaultDriverRegistry returns the singleton registry populated with all built-in
// Windows HID wireless peripheral drivers in deterministic priority order.
func DefaultDriverRegistry() *DriverRegistry {
	defaultRegistryOnce.Do(func() {
		defaultRegistry = buildDefaultDriverRegistry()
	})
	return defaultRegistry
}

func buildDefaultDriverRegistry() *DriverRegistry {
	r := NewDriverRegistry()

	// 1) Compx / ATK / VXE / MCHOSE / Zaopin / Attack Shark 17-byte protocol (UP=0xFF02)
	r.Register(FuncDriver{
		DriverName:     "compx-17b",
		DriverPriority: 10,
		DriverPass:     PassPrimary,
		MatchFn: func(ep hid.DeviceInfo) bool {
			return ep.UsagePage == 0xFF02 && ep.InputReportLen == 17 && ep.OutputReportLen == 17
		},
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			if dev, ok := queryCompxMouse(ep); ok {
				return []DeviceBattery{dev}, nil, true
			}
			return nil, nil, false
		},
	})

	// 2) MCHOSE Wireless Headsets (291D:385D V9 PRO, S9 PRO, G9 PRO, etc. - BLK profile UP=0xFF90)
	r.Register(FuncDriver{
		DriverName:     "mchose-headset",
		DriverPriority: 20,
		DriverPass:     PassPrimary,
		VIDs:           []uint16{0x291D},
		MatchFn: func(ep hid.DeviceInfo) bool {
			return ep.VendorID == 0x291D && ep.UsagePage == 0xFF90
		},
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			return []DeviceBattery{queryMCHOSEHeadset(ep)}, nil, true
		},
	})

	// 3) Logitech HID++ 2.0 (Unifying / Lightspeed / Bolt - VID 0x046D, UP=0xFF00)
	r.Register(FuncDriver{
		DriverName:     "logitech-hidpp",
		DriverPriority: 30,
		DriverPass:     PassPrimary,
		VIDs:           []uint16{0x046D},
		MatchFn: func(ep hid.DeviceInfo) bool {
			return ep.VendorID == 0x046D && ep.UsagePage == 0xFF00 && (ep.OutputReportLen == 20 || ep.OutputReportLen == 7)
		},
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			devs := queryLogitechHIDPP(ep)
			if len(devs) > 0 {
				return devs, nil, true
			}
			return nil, nil, false
		},
	})

	// 4) Razer Wireless 2.4 GHz (VID 0x1532, 91B Feature Report mice/headsets + 64B headset HID)
	r.Register(FuncDriver{
		DriverName:     "razer-wireless",
		DriverPriority: 40,
		DriverPass:     PassPrimary,
		VIDs:           []uint16{0x1532},
		MatchFn: func(ep hid.DeviceInfo) bool {
			return ep.VendorID == 0x1532 && (ep.FeatureReportLen == 91 || ep.UsagePage >= 0xFF00)
		},
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			if ep.FeatureReportLen == 91 {
				if dev, ok := queryRazerWireless(ep); ok {
					return []DeviceBattery{dev}, nil, true
				}
			}
			if ep.UsagePage >= 0xFF00 {
				if dev, ok := queryRazerHeadsetHID(ep); ok {
					return []DeviceBattery{dev}, nil, true
				}
			}
			return nil, nil, false
		},
	})

	// 5) HyperX Wireless Headsets & Mice (Kingston 0x0951 & HP 0x03F0)
	r.Register(FuncDriver{
		DriverName:     "hyperx-wireless",
		DriverPriority: 50,
		DriverPass:     PassPrimary,
		VIDs:           []uint16{0x0951, 0x03F0},
		MatchFn:        isHyperXCandidateEndpoint,
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			if dev, ok := queryHyperXHeadset(ep); ok {
				return []DeviceBattery{dev}, nil, true
			}
			return nil, nil, false
		},
	})

	// 6) SteelSeries Wireless (VID 0x1038, Mice Aerox/Prime/Rival & Headsets Arctis/Nova)
	r.Register(FuncDriver{
		DriverName:     "steelseries-wireless",
		DriverPriority: 60,
		DriverPass:     PassPrimary,
		VIDs:           []uint16{0x1038},
		MatchFn: func(ep hid.DeviceInfo) bool {
			return ep.VendorID == 0x1038 && ep.UsagePage >= 0xFF00
		},
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			if dev, ok := querySteelSeriesExpanded(ep); ok {
				return []DeviceBattery{dev}, nil, true
			}
			return nil, nil, false
		},
	})

	// 7) Corsair Wireless (VID 0x1B1C, Slipstream/Bragi Mice & Headsets + Legacy Void/HS70)
	r.Register(FuncDriver{
		DriverName:     "corsair-wireless",
		DriverPriority: 70,
		DriverPass:     PassPrimary,
		VIDs:           []uint16{0x1B1C},
		MatchFn: func(ep hid.DeviceInfo) bool {
			return ep.VendorID == 0x1B1C && ep.UsagePage >= 0xFF00
		},
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			if dev, ok := queryCorsairExpanded(ep); ok {
				return []DeviceBattery{dev}, nil, true
			}
			return nil, nil, false
		},
	})

	// 8) Sony DualSense / DualSense Edge / DualShock 4 (VID 0x054C, Gamepad UP=0x0001 U=0x0005)
	r.Register(FuncDriver{
		DriverName:     "sony-controller",
		DriverPriority: 80,
		DriverPass:     PassPrimary,
		VIDs:           []uint16{0x054C},
		MatchFn: func(ep hid.DeviceInfo) bool {
			return ep.VendorID == 0x054C && ep.UsagePage == 0x0001 && ep.Usage == 0x0005
		},
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			if dev, ok := querySonyController(ep); ok {
				return []DeviceBattery{dev}, nil, true
			}
			return nil, nil, false
		},
	})

	// 9) SONiX / Aula / Ajazz / Epomaker Wireless Keyboard (05AC:024F Mfg=SONiX, UP=0xFF02 20-byte)
	r.Register(FuncDriver{
		DriverName:     "sonix-20b-keyboard",
		DriverPriority: 90,
		DriverPass:     PassPrimary,
		VIDs:           []uint16{0x05AC},
		MatchFn: func(ep hid.DeviceInfo) bool {
			return ep.VendorID == 0x05AC && ep.ProductID == 0x024F &&
				strings.EqualFold(strings.TrimSpace(ep.Manufacturer), "SONiX") &&
				ep.UsagePage == 0xFF02 && ep.OutputReportLen == 20
		},
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			return []DeviceBattery{querySonix20ByteKeyboard(ep)}, nil, true
		},
	})

	// 10) Delux M800 / M800 Pro (248A:5B2E cable & 248A:5B2F receiver, Feature 0x0C INFO)
	r.Register(FuncDriver{
		DriverName:     "delux-m800",
		DriverPriority: 100,
		DriverPass:     PassPrimary,
		VIDs:           []uint16{deluxTelinkVID},
		MatchFn:        isDeluxM800Endpoint,
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			dev, ok := queryDeluxM800(ep)
			if !ok {
				return nil, nil, false
			}
			var extra []string
			if ep.ProductID == deluxM800CablePID {
				// Cable takes precedence over receiver for the same mouse
				extra = []string{fmt.Sprintf("%04X:%04X", deluxTelinkVID, deluxM800RxPID)}
			}
			return []DeviceBattery{dev}, extra, true
		},
	})

	// 10b) Delux M400 / Machenike M7 Pro (Shinetek/Semico 1A2C:8FFF 2.4G, 1A2C:9046/9016 USB, UP=0xFF02 65B)
	r.Register(FuncDriver{
		DriverName:     "delux-m400-shinetek",
		DriverPriority: 105,
		DriverPass:     PassPrimary,
		VIDs:           []uint16{deluxShinetekVID},
		MatchFn:        isDeluxShinetekEndpoint,
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			dev, ok := queryDeluxShinetek(ep)
			if !ok {
				return nil, nil, false
			}
			var extra []string
			if ep.ProductID == deluxM400CablePID || ep.ProductID == machenikeM7CablePID {
				// Cable takes precedence over 2.4 GHz receiver for the same mouse
				extra = []string{fmt.Sprintf("%04X:%04X", deluxShinetekVID, deluxM400RxPID)}
			}
			return []DeviceBattery{dev}, extra, true
		},
	})

	// 11) Delux M900 Pro / M-series & Xenta 1D57 passive Input Report 0x03 mice
	r.Register(FuncDriver{
		DriverName:     "xenta-1d57",
		DriverPriority: 110,
		DriverPass:     PassPrimary,
		MatchFn:        isXentaCandidateEndpoint,
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			if dev, ok := queryXentaMouse(ep); ok {
				return []DeviceBattery{dev}, nil, true
			}
			return nil, nil, false
		},
	})

	// 12) Extended 2.4GHz / USB wireless drivers (Switch Pro, Glorious, ASUS ROG, Keychron, Rapoo,
	// JBL Quantum, Astro, Sony INZONE/Pulse, ROCCAT/Turtle Beach, Cooler Master, Zowie, Nordic 65B)
	r.Register(FuncDriver{
		DriverName:     "extra-hid-protocols",
		DriverPriority: 120,
		DriverPass:     PassPrimary,
		MatchFn:        func(hid.DeviceInfo) bool { return true },
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			if dev, ok := tryExtraHIDDrivers(ep); ok {
				return []DeviceBattery{dev}, nil, true
			}
			return nil, nil, false
		},
	})

	// Fallback Pass 1) 8BitDo 2.4GHz receiver/dock (VID 0x2DC8)
	r.Register(FuncDriver{
		DriverName:     "8bitdo-fallback",
		DriverPriority: 10,
		DriverPass:     PassFallback,
		VIDs:           []uint16{0x2DC8},
		MatchFn: func(ep hid.DeviceInfo) bool {
			return ep.VendorID == 0x2DC8 && ep.UsagePage >= 0xFF00
		},
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			vidPid := fmt.Sprintf("%04X:%04X", ep.VendorID, ep.ProductID)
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
			return []DeviceBattery{{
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
			}}, nil, true
		},
	})

	// Fallback Pass 2) SONiX 05AC:024F wireless/tri-mode keyboard with UP=0xFF13
	r.Register(FuncDriver{
		DriverName:     "sonix-ff13-fallback",
		DriverPriority: 20,
		DriverPass:     PassFallback,
		VIDs:           []uint16{0x05AC},
		MatchFn: func(ep hid.DeviceInfo) bool {
			return ep.VendorID == 0x05AC && ep.ProductID == 0x024F &&
				ep.UsagePage == 0xFF13 && strings.EqualFold(strings.TrimSpace(ep.Manufacturer), "SONiX")
		},
		QueryFn: func(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
			vidPid := fmt.Sprintf("%04X:%04X", ep.VendorID, ep.ProductID)
			name := ep.Product
			if name == "" || strings.EqualFold(name, "Gaming Keyboard") {
				name = "Teclado SONiX Wireless"
			}
			return []DeviceBattery{{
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
			}}, nil, true
		},
	})

	return r
}
