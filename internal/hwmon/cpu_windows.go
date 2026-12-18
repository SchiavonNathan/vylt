//go:build windows

package hwmon

import (
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modKernel32             = syscall.NewLazyDLL("kernel32.dll")
	procGetSystemTimes      = modKernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatus  = modKernel32.NewProc("GlobalMemoryStatusEx")
	procCreateFileW         = modKernel32.NewProc("CreateFileW")
	procDeviceIoControl     = modKernel32.NewProc("DeviceIoControl")
	procCloseHandle         = modKernel32.NewProc("CloseHandle")
	procOpenFileMappingW    = modKernel32.NewProc("OpenFileMappingW")
	procMapViewOfFile       = modKernel32.NewProc("MapViewOfFile")
	procUnmapViewOfFile     = modKernel32.NewProc("UnmapViewOfFile")
	procOpenMutexW          = modKernel32.NewProc("OpenMutexW")
	procWaitForSingleObject = modKernel32.NewProc("WaitForSingleObject")
	procReleaseMutex        = modKernel32.NewProc("ReleaseMutex")
	procGetProcessHeap      = modKernel32.NewProc("GetProcessHeap")
	procHeapAlloc           = modKernel32.NewProc("HeapAlloc")

	modAdvapi32          = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW    = modAdvapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueExW = modAdvapi32.NewProc("RegQueryValueExW")
	procRegCloseKey      = modAdvapi32.NewProc("RegCloseKey")

	modPowrprof                = syscall.NewLazyDLL("powrprof.dll")
	procCallNtPowerInformation = modPowrprof.NewProc("CallNtPowerInformation")
)

const (
	hkeyLocalMachine = uintptr(0x80000002)
	keyReadReg       = 0x20019

	processorPowerInfoLevel = 11 // ProcessorInformation
)

type fileTime struct {
	LowDateTime  uint32
	HighDateTime uint32
}

func (f fileTime) uint64() uint64 {
	return (uint64(f.HighDateTime) << 32) | uint64(f.LowDateTime)
}

type processorPowerInformation struct {
	Number            uint32
	MaxMhz            uint32
	CurrentMhz        uint32
	MhzLimit          uint32
	MaxIdleState      uint32
	CurrentIdleState  uint32
}

type cpuSampler struct {
	name       string
	vendor     string
	cores      int
	baseMHz    int
	hasPrev    bool
	prevIdle   uint64
	prevKernel uint64
	prevUser   uint64
}

func newCPUSampler() *cpuSampler {
	name, vendor, mhz := readCPUIdentity()
	s := &cpuSampler{
		name:    name,
		vendor:  vendor,
		cores:   runtime.NumCPU(),
		baseMHz: mhz,
	}
	// Prime baseline so the first UI tick already produces an accurate delta
	s.sampleUsage()
	return s
}

func (s *cpuSampler) sampleUsage() float64 {
	var idle, kernel, user fileTime
	ret, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if ret == 0 {
		return 0
	}
	curIdle := idle.uint64()
	curKernel := kernel.uint64()
	curUser := user.uint64()

	if !s.hasPrev {
		s.prevIdle = curIdle
		s.prevKernel = curKernel
		s.prevUser = curUser
		s.hasPrev = true
		return 0
	}

	dIdle := curIdle - s.prevIdle
	dKernel := curKernel - s.prevKernel
	dUser := curUser - s.prevUser

	s.prevIdle = curIdle
	s.prevKernel = curKernel
	s.prevUser = curUser

	total := dKernel + dUser
	if total == 0 {
		return 0
	}
	var busy uint64
	if total > dIdle {
		busy = total - dIdle
	}
	pct := (float64(busy) / float64(total)) * 100.0
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return pct
}

func (s *cpuSampler) currentClockMHz() int {
	n := s.cores
	if n <= 0 {
		n = 1
	}
	buf := make([]processorPowerInformation, n)
	bufSize := uintptr(len(buf)) * unsafe.Sizeof(processorPowerInformation{})
	status, _, _ := procCallNtPowerInformation.Call(
		processorPowerInfoLevel,
		0, 0,
		uintptr(unsafe.Pointer(&buf[0])),
		bufSize,
	)
	if status != 0 {
		return s.baseMHz
	}
	var sum uint64
	var count uint64
	for _, p := range buf {
		if p.CurrentMhz > 0 {
			sum += uint64(p.CurrentMhz)
			count++
		}
	}
	if count == 0 {
		return s.baseMHz
	}
	return int(sum / count)
}

func readCPUIdentity() (name, vendor string, mhz int) {
	subKey, _ := syscall.UTF16PtrFromString(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`)
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyLocalMachine, uintptr(unsafe.Pointer(subKey)), 0, keyReadReg, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return "CPU", "", 0
	}
	defer procRegCloseKey.Call(hKey)

	name = cleanCPUName(readRegString(hKey, "ProcessorNameString"))
	if name == "" {
		name = "CPU"
	}
	rawVendor := readRegString(hKey, "VendorIdentifier")
	low := strings.ToLower(rawVendor + " " + name)
	switch {
	case strings.Contains(low, "amd") || strings.Contains(low, "ryzen") || strings.Contains(low, "athlon"):
		vendor = "AMD"
	case strings.Contains(low, "intel") || strings.Contains(low, "genuineintel"):
		vendor = "Intel"
	default:
		vendor = strings.TrimSpace(rawVendor)
	}
	mhz = int(readRegDWORD(hKey, "~MHz"))
	return name, vendor, mhz
}

func cleanCPUName(raw string) string {
	s := strings.TrimSpace(raw)
	for _, junk := range []string{"(R)", "(TM)", "(tm)", "CPU ", " Processor", " 6-Core", " 8-Core", " 12-Core", " 16-Core", " 4-Core", " 10-Core", " 14-Core", " 24-Core"} {
		s = strings.ReplaceAll(s, junk, "")
	}
	// Collapse multiple spaces
	fields := strings.Fields(s)
	return strings.Join(fields, " ")
}

func readRegString(hKey uintptr, valName string) string {
	vp, _ := syscall.UTF16PtrFromString(valName)
	var typ uint32
	var size uint32
	r, _, _ := procRegQueryValueExW.Call(hKey, uintptr(unsafe.Pointer(vp)), 0, uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&size)))
	if r != 0 || size < 2 || size > 4096 {
		return ""
	}
	buf := make([]uint16, size/2+1)
	r, _, _ = procRegQueryValueExW.Call(hKey, uintptr(unsafe.Pointer(vp)), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func readRegDWORD(hKey uintptr, valName string) uint32 {
	vp, _ := syscall.UTF16PtrFromString(valName)
	var typ uint32
	var val uint32
	size := uint32(4)
	r, _, _ := procRegQueryValueExW.Call(hKey, uintptr(unsafe.Pointer(vp)), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&val)), uintptr(unsafe.Pointer(&size)))
	if r != 0 {
		return 0
	}
	return val
}
