package battery

import "time"

// DemoDevices returns a realistic set of sample peripherals for `--demo` mode and UI testing.
func DemoDevices(now time.Time) []DeviceBattery {
	if now.IsZero() {
		now = time.Now()
	}
	return []DeviceBattery{
		{
			ID:            "demo:mouse",
			Name:          "ATK / Compx Wireless Mouse (8K)",
			Vendor:        "ATK",
			Type:          TypeMouse,
			Connection:    "2.4 GHz",
			Protocol:      "Compx 17B",
			Level:         35,
			LastKnown:     35,
			EstMinutes:    840,
			DrainPctPerHr: 2.5,
			DischargeTrace: []Sample{
				{Time: now.Add(-12 * time.Hour), Level: 68},
				{Time: now.Add(-10 * time.Hour), Level: 63},
				{Time: now.Add(-8 * time.Hour), Level: 57},
				{Time: now.Add(-6 * time.Hour), Level: 51},
				{Time: now.Add(-4 * time.Hour), Level: 46},
				{Time: now.Add(-2 * time.Hour), Level: 40},
				{Time: now, Level: 35},
			},
			VoltageMV:     3854,
			DPI:           1600,
			PollingRateHz: 1000,
			State:         StateDischarging,
			LastChargedAt: now.Add(-74 * time.Hour),
			ConfirmedAt:   now,
			LastUpdated:   now,
		},
		{
			ID:          "demo:headset",
			Name:        "MCHOSE V9 PRO",
			Vendor:      "MCHOSE",
			Type:        TypeHeadset,
			Connection:  "2.4 GHz",
			Protocol:    "MCHOSE BLK",
			Level:       82,
			LastKnown:   82,
			State:       StateCharging,
			ConfirmedAt: now,
			LastUpdated: now,
		},
		{
			ID:          "demo:tws",
			Name:        "Pixel Buds Pro",
			Vendor:      "Google",
			Type:        TypeEarbuds,
			Connection:  "Bluetooth LE",
			Protocol:    "BLE Fast Pair",
			Level:       75,
			LastKnown:   75,
			State:       StateDischarging,
			ConfirmedAt: now,
			LastUpdated: now,
			SubBatteries: []SubBattery{
				{Label: "E", Level: 75},
				{Label: "D", Level: 80},
				{Label: "Case", Level: 95, Charging: true},
			},
		},
		{
			ID:            "demo:keyboard",
			Name:          "Keychron Q1 Max",
			Vendor:        "Keychron",
			Type:          TypeKeyboard,
			Connection:    "2.4 GHz",
			Protocol:      "QMK / VIA",
			Level:         100,
			LastKnown:     100,
			State:         StateFull,
			LastChargedAt: now.Add(-1 * time.Minute),
			ConfirmedAt:   now,
			LastUpdated:   now,
		},
		{
			ID:            "demo:gamepad",
			Name:          "8BitDo Ultimate 2.4G",
			Vendor:        "8BitDo",
			Type:          TypeGamepad,
			Connection:    "2.4 GHz",
			Protocol:      "8BitDo 2.4G",
			Level:         -1,
			LastKnown:     65,
			State:         StateSleeping,
			LastChargedAt: now.Add(-28 * time.Hour),
			ConfirmedAt:   now.Add(-20 * time.Minute),
			LastUpdated:   now,
		},
	}
}
