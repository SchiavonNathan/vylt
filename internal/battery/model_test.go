package battery

import (
	"testing"

	"vylt/internal/i18n"
)

func TestDeviceBatteryStatusLabelLocalized(t *testing.T) {
	prev := i18n.Current()
	defer i18n.Apply(string(prev))

	cases := []struct {
		name   string
		dev    DeviceBattery
		wantPT string
		wantEN string
	}{
		{
			name:   "charging",
			dev:    DeviceBattery{State: StateCharging},
			wantPT: "Carregando",
			wantEN: "Charging",
		},
		{
			name:   "full",
			dev:    DeviceBattery{State: StateFull},
			wantPT: "Carga completa",
			wantEN: "Full charge",
		},
		{
			name:   "discharging_plain",
			dev:    DeviceBattery{State: StateDischarging},
			wantPT: "Em uso",
			wantEN: "Active",
		},
		{
			name:   "discharging_voltage",
			dev:    DeviceBattery{State: StateDischarging, VoltageMV: 4120},
			wantPT: "Em uso • 4.12 V",
			wantEN: "Active • 4.12 V",
		},
		{
			name:   "sleeping_no_cache",
			dev:    DeviceBattery{State: StateSleeping, LastKnown: -1},
			wantPT: "Em espera",
			wantEN: "Standby",
		},
		{
			name:   "sleeping_cached",
			dev:    DeviceBattery{State: StateSleeping, LastKnown: 64},
			wantPT: "Em espera (última leitura)",
			wantEN: "Standby (last reading)",
		},
		{
			name:   "offline_no_cache",
			dev:    DeviceBattery{State: StateOffline, LastKnown: -1},
			wantPT: "Desligado / Em espera",
			wantEN: "Powered off / Standby",
		},
		{
			name:   "offline_cached",
			dev:    DeviceBattery{State: StateOffline, LastKnown: 38},
			wantPT: "Desconectado (última leitura)",
			wantEN: "Disconnected (last reading)",
		},
		{
			name:   "unknown_with_note",
			dev:    DeviceBattery{State: StateUnknown, Note: "Custom note"},
			wantPT: "Custom note",
			wantEN: "Custom note",
		},
		{
			name:   "unknown_default",
			dev:    DeviceBattery{State: StateUnknown},
			wantPT: "Dongle detectado",
			wantEN: "Dongle detected",
		},
	}

	i18n.Apply("pt")
	for _, tc := range cases {
		if got := tc.dev.StatusLabel(); got != tc.wantPT {
			t.Errorf("[pt] %s: got %q, want %q", tc.name, got, tc.wantPT)
		}
	}

	i18n.Apply("en")
	for _, tc := range cases {
		if got := tc.dev.StatusLabel(); got != tc.wantEN {
			t.Errorf("[en] %s: got %q, want %q", tc.name, got, tc.wantEN)
		}
	}
}
