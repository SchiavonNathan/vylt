//go:build windows

package battery

import (
	"fmt"
	"strings"
	"time"

	"vylt/internal/hid"
)

// scanHIDGenericBattery queries unclaimed HID collections that expose the official USB HID
// Battery Strength usage (UsagePage 0x06 Usage 0x20) or Power/Battery RemainingCapacity (0x84/0x85 Usage 0x66).
// Strictly read-only: only performs HidD_GetFeature / HidD_GetInputReport on declared battery usages.
func scanHIDGenericBattery(endpoints []hid.DeviceInfo, claimed map[string]bool) []DeviceBattery {
	var results []DeviceBattery
	seen := make(map[string]bool)
	now := time.Now()

	for _, ep := range endpoints {
		vidPid := fmt.Sprintf("%04X:%04X", ep.VendorID, ep.ProductID)
		if claimed[vidPid] || seen[vidPid] {
			continue
		}
		// Skip generic Windows system UPS/AC virtual nodes (VID 0x0000)
		if ep.VendorID == 0 {
			continue
		}

		pct, ok := hid.ReadGenericBatteryStrength(ep)
		if !ok {
			continue
		}

		seen[vidPid] = true
		name := cleanHIDDeviceName(ep)
		devType := guessHIDDeviceType(ep, name)
		vendor := strings.TrimSpace(ep.Manufacturer)
		if vendor == "" {
			vendor = "USB HID"
		}

		state := StateDischarging
		if pct >= 100 {
			state = StateFull
		}

		results = append(results, DeviceBattery{
			ID:          "hid:" + vidPid,
			Name:        name,
			Vendor:      vendor,
			Type:        devType,
			Connection:  "2.4 GHz / HID",
			Level:       pct,
			LastKnown:   pct,
			ConfirmedAt: now,
			State:       state,
			VID:         ep.VendorID,
			PID:         ep.ProductID,
			Protocol:    "HID Battery Standard",
			LastUpdated: now,
		})
	}

	return results
}

func guessHIDDeviceType(ep hid.DeviceInfo, name string) DeviceType {
	if ep.UsagePage == 0x0001 {
		switch ep.Usage {
		case 0x0002:
			return TypeMouse
		case 0x0006:
			return TypeKeyboard
		case 0x0004, 0x0005:
			return TypeGamepad
		}
	}
	if ep.UsagePage == 0x000C {
		return TypeHeadset
	}
	return guessDeviceType(name)
}
