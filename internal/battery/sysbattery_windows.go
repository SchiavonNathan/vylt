//go:build windows

package battery

import (
	"syscall"
	"time"
	"unsafe"
)

var (
	modKernel32            = syscall.NewLazyDLL("kernel32.dll")
	modUser32              = syscall.NewLazyDLL("user32.dll")
	procGetSystemPowerStat = modKernel32.NewProc("GetSystemPowerStatus")
	procGetTickCount       = modKernel32.NewProc("GetTickCount")
	procGetLastInputInfo   = modUser32.NewProc("GetLastInputInfo")
)

type systemPowerStatus struct {
	ACLineStatus        byte
	BatteryFlag         byte
	BatteryLifePercent  byte
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

type lastInputInfo struct {
	CbSize uint32
	DwTime uint32
}

// UserIdleDuration returns how long since the user last moved the mouse or pressed a key.
func UserIdleDuration() time.Duration {
	var lii lastInputInfo
	lii.CbSize = uint32(unsafe.Sizeof(lii))
	r, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&lii)))
	if r == 0 {
		return 0
	}
	nowTick, _, _ := procGetTickCount.Call()
	elapsedMs := uint32(nowTick) - lii.DwTime
	return time.Duration(elapsedMs) * time.Millisecond
}

// scanSystemBattery reads internal laptop battery via GetSystemPowerStatus.
// Returns nil on desktops with no battery (BatteryFlag == 128).
func scanSystemBattery() []DeviceBattery {
	var sps systemPowerStatus
	r, _, _ := procGetSystemPowerStat.Call(uintptr(unsafe.Pointer(&sps)))
	if r == 0 {
		return nil
	}
	// 128 = No system battery; 255 = Unknown status
	if sps.BatteryFlag&128 != 0 || sps.BatteryFlag == 255 || sps.BatteryLifePercent > 100 {
		return nil
	}

	lvl := int(sps.BatteryLifePercent)
	state := StateDischarging
	if sps.ACLineStatus == 1 {
		if lvl >= 100 || (sps.BatteryFlag&8 == 0 && lvl >= 98) {
			state = StateFull
		} else {
			state = StateCharging
		}
	}

	estMin := -1
	if state == StateDischarging && sps.BatteryLifeTime != 0xFFFFFFFF && sps.BatteryLifeTime > 60 {
		estMin = int(sps.BatteryLifeTime / 60)
	}

	return []DeviceBattery{
		{
			ID:          "sys:battery",
			Name:        "Notebook",
			Vendor:      "Sistema",
			Type:        TypeLaptop,
			Connection:  "Interna",
			Level:       lvl,
			LastKnown:   lvl,
			EstMinutes:  estMin,
			State:       state,
			Protocol:    "ACPI",
			LastUpdated: time.Now(),
		},
	}
}
