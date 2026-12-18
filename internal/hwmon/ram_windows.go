//go:build windows

package hwmon

import "unsafe"

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func sampleRAM() (pct, usedGB, totalGB float64) {
	var ms memoryStatusEx
	ms.Length = uint32(unsafe.Sizeof(ms))
	ret, _, _ := procGlobalMemoryStatus.Call(uintptr(unsafe.Pointer(&ms)))
	if ret == 0 || ms.TotalPhys == 0 {
		return 0, 0, 0
	}
	const gb = 1024.0 * 1024.0 * 1024.0
	totalGB = float64(ms.TotalPhys) / gb
	var used uint64
	if ms.TotalPhys > ms.AvailPhys {
		used = ms.TotalPhys - ms.AvailPhys
	}
	usedGB = float64(used) / gb
	pct = (float64(used) / float64(ms.TotalPhys)) * 100.0
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return pct, usedGB, totalGB
}
