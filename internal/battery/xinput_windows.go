//go:build windows

package battery

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

var (
	modXInput                = syscall.NewLazyDLL("xinput1_4.dll")
	procXInputGetState       = modXInput.NewProc("XInputGetState")
	procXInputGetBatteryInfo = modXInput.NewProc("XInputGetBatteryInformation")
)

const (
	batteryDevtypeGamepad = 0x00
	batteryTypeDisconnected = 0x00
	batteryTypeWired        = 0x01
	batteryTypeAlkaline     = 0x02
	batteryTypeNiMH         = 0x03

	batteryLevelEmpty  = 0x00
	batteryLevelLow    = 0x01
	batteryLevelMedium = 0x02
	batteryLevelFull   = 0x03
)

type xinputBatteryInfo struct {
	BatteryType  byte
	BatteryLevel byte
}

type xinputState struct {
	PacketNumber uint32
	Gamepad      [12]byte
}

func scanXInput() []DeviceBattery {
	if err := modXInput.Load(); err != nil {
		return nil
	}

	var result []DeviceBattery
	now := time.Now()

	for slot := uint32(0); slot < 4; slot++ {
		var st xinputState
		ret, _, _ := procXInputGetState.Call(uintptr(slot), uintptr(unsafe.Pointer(&st)))
		if ret != 0 { // ERROR_SUCCESS == 0
			continue
		}

		var binfo xinputBatteryInfo
		ret, _, _ = procXInputGetBatteryInfo.Call(
			uintptr(slot),
			uintptr(batteryDevtypeGamepad),
			uintptr(unsafe.Pointer(&binfo)),
		)
		if ret != 0 || binfo.BatteryType == batteryTypeDisconnected {
			continue
		}

		dev := DeviceBattery{
			ID:          fmt.Sprintf("xinput:%d", slot),
			Name:        fmt.Sprintf("Controle Wireless #%d", slot+1),
			Vendor:      "XInput",
			Type:        TypeGamepad,
			Connection:  "2.4 GHz / XInput",
			Level:       -1,
			LastKnown:   -1,
			Protocol:    "XInput",
			LastUpdated: now,
		}

		if binfo.BatteryType == batteryTypeWired {
			dev.State = StateCharging
			dev.Level = 100
			dev.Connection = "USB / XInput"
		} else {
			dev.State = StateDischarging
			switch binfo.BatteryLevel {
			case batteryLevelEmpty:
				dev.Level = 10
			case batteryLevelLow:
				dev.Level = 30
			case batteryLevelMedium:
				dev.Level = 65
			case batteryLevelFull:
				dev.Level = 100
				dev.State = StateFull
			}
		}

		result = append(result, dev)
	}

	return result
}
