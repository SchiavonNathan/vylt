//go:build windows

package hwmon

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"vylt/internal/wincom"
)

// cpuTempReader aggregates multi-tier CPU temperature providers in priority order:
//  1. HWiNFO64 Shared Memory (Global\HWiNFO_SENS_SM2) — zero admin, instant if HWiNFO is running
//  2. PawnIO kernel driver (optional, official signed modules AMDFamily17.bin / IntelMSR.bin)
//  3. Windows PDH ACPI Thermal Zone (\Thermal Zone Information(*)\Temperature) — zero admin on laptops/supported mobos
type cpuTempReader struct {
	cpuVendor string
	cpuName   string
	pawn      *pawnIOClient
	pdh       *acpiPDHReader
	pawnTried bool
}

func newCPUTempReader(vendor, cpuName string) *cpuTempReader {
	return &cpuTempReader{
		cpuVendor: vendor,
		cpuName:   cpuName,
		pdh:       newACPIPDHReader(),
	}
}

func (r *cpuTempReader) close() {
	if r == nil {
		return
	}
	if r.pawn != nil {
		r.pawn.close()
		r.pawn = nil
	}
	if r.pdh != nil {
		r.pdh.close()
		r.pdh = nil
	}
}

// ReinitPawnIO forces re-probing PawnIO (called after the user installs PawnIO in Settings).
func (r *cpuTempReader) ReinitPawnIO() {
	if r == nil {
		return
	}
	if r.pawn != nil {
		r.pawn.close()
		r.pawn = nil
	}
	r.pawnTried = false
}

func (r *cpuTempReader) sample() (tempC float64, source string, ok bool) {
	if r == nil {
		return 0, "", false
	}

	// Tier 1: HWiNFO64 Shared Memory (instant, zero admin, highest accuracy if user runs HWiNFO)
	if t, ok := sampleHWiNFOCPUTemp(); ok {
		return t, "HWiNFO", true
	}

	// Tier 2: PawnIO driver (if installed & accessible with official signed CPU module)
	if r.pawn == nil && !r.pawnTried {
		r.pawnTried = true
		r.pawn = openPawnIOForCPU(r.cpuVendor, r.cpuName)
	}
	if r.pawn != nil {
		if t, ok := r.pawn.readCPUTemp(); ok {
			return t, "PawnIO", true
		}
	}

	// Tier 3: Windows ACPI Thermal Zone via PDH (works user-mode on many laptops/boards)
	if r.pdh != nil {
		if t, ok := r.pdh.sample(); ok {
			return t, "ACPI", true
		}
	}

	return 0, "", false
}

// ============================================================================
// Tier 1: HWiNFO64 Shared Memory (Global\HWiNFO_SENS_SM2)
// ============================================================================

const (
	fileMapRead       = 0x0004
	synchronizeAccess = 0x00100000
	hwinfoSigSiWH     = 0x53695748 // 'SiWH'
	hwinfoTypeTemp    = 1
)

func sampleHWiNFOCPUTemp() (float64, bool) {
	mapName, _ := syscall.UTF16PtrFromString(`Global\HWiNFO_SENS_SM2`)
	hMap, _, _ := procOpenFileMappingW.Call(fileMapRead, 0, uintptr(unsafe.Pointer(mapName)))
	if hMap == 0 {
		return 0, false
	}
	defer procCloseHandle.Call(hMap)

	// Optionally acquire HWiNFO mutex briefly to avoid torn reads
	var hMutex uintptr
	mutexName, _ := syscall.UTF16PtrFromString(`Global\HWiNFO_SM2_MUTEX`)
	hMutex, _, _ = procOpenMutexW.Call(synchronizeAccess, 0, uintptr(unsafe.Pointer(mutexName)))
	if hMutex != 0 {
		defer procCloseHandle.Call(hMutex)
		const (
			waitObject0   = 0x00000000
			waitAbandoned = 0x00000080
		)
		if w, _, _ := procWaitForSingleObject.Call(hMutex, 15); w == waitObject0 || w == waitAbandoned {
			defer procReleaseMutex.Call(hMutex)
		}
	}

	// Map initial header (44 bytes)
	hdrPtr, _, _ := procMapViewOfFile.Call(hMap, fileMapRead, 0, 0, 44)
	if hdrPtr == 0 {
		return 0, false
	}
	hdr := wincom.SliceBytes(hdrPtr, 44)
	sig := binary.LittleEndian.Uint32(hdr[0:4])
	numSensors := binary.LittleEndian.Uint32(hdr[20:24])
	sensorOff := binary.LittleEndian.Uint32(hdr[24:28])
	sensorSize := binary.LittleEndian.Uint32(hdr[28:32])
	numReadings := binary.LittleEndian.Uint32(hdr[32:36])
	readingOff := binary.LittleEndian.Uint32(hdr[36:40])
	readingSize := binary.LittleEndian.Uint32(hdr[40:44])
	procUnmapViewOfFile.Call(hdrPtr)

	if sig != hwinfoSigSiWH || numReadings == 0 || readingSize < 312 || numReadings > 4096 || numSensors > 256 {
		return 0, false
	}

	totalSize := uint64(readingOff) + uint64(numReadings)*uint64(readingSize)
	if sEnd := uint64(sensorOff) + uint64(numSensors)*uint64(sensorSize); sEnd > totalSize {
		totalSize = sEnd
	}
	if totalSize > 16*1024*1024 {
		return 0, false
	}

	viewPtr, _, _ := procMapViewOfFile.Call(hMap, fileMapRead, 0, 0, uintptr(totalSize))
	if viewPtr == 0 {
		return 0, false
	}
	defer procUnmapViewOfFile.Call(viewPtr)

	buf := wincom.SliceBytes(viewPtr, int(totalSize))

	// Map sensor indices to sensor names so we only match CPU sensors
	sensorNames := make([]string, numSensors)
	for i := uint32(0); i < numSensors; i++ {
		off := uint64(sensorOff) + uint64(i)*uint64(sensorSize)
		if off+8+128 <= totalSize {
			sensorNames[i] = strings.ToLower(cstrBytes(buf[off+8 : off+8+128]))
		}
	}

	bestPriority := 0
	bestTemp := 0.0

	for i := uint32(0); i < numReadings; i++ {
		off := uint64(readingOff) + uint64(i)*uint64(readingSize)
		if off+312 > totalSize {
			break
		}
		rType := binary.LittleEndian.Uint32(buf[off : off+4])
		if rType != hwinfoTypeTemp {
			continue
		}
		sIdx := binary.LittleEndian.Uint32(buf[off+4 : off+8])
		sName := ""
		if int(sIdx) < len(sensorNames) {
			sName = sensorNames[sIdx]
		}
		if !strings.Contains(sName, "cpu") && !strings.Contains(sName, "ryzen") && !strings.Contains(sName, "intel") && !strings.Contains(sName, "amd") {
			continue
		}
		label := strings.ToLower(cstrBytes(buf[off+12 : off+12+128]))
		val := math.Float64frombits(binary.LittleEndian.Uint64(buf[off+284 : off+292]))
		if math.IsNaN(val) || val < 5 || val > 125 {
			continue
		}

		prio := 0
		switch {
		case strings.Contains(label, "tctl/tdie"):
			prio = 100
		case strings.Contains(label, "cpu package"):
			prio = 95
		case strings.Contains(label, "tdie"):
			prio = 90
		case strings.Contains(label, "core max") || strings.Contains(label, "core temperatures"):
			prio = 80
		case strings.Contains(label, "cpu (tctl") || label == "cpu":
			prio = 75
		case strings.Contains(label, "package") || strings.Contains(label, "ccd1"):
			prio = 70
		}
		if prio > bestPriority {
			bestPriority = prio
			bestTemp = val
		}
	}

	if bestPriority > 0 {
		return bestTemp, true
	}
	return 0, false
}

// ============================================================================
// Tier 2: PawnIO Kernel Driver (AMDFamily17.bin / IntelMSR.bin)
// ============================================================================

const (
	ioctlPawnIOLoadBinary = 0xA1B22084 // CTL_CODE(41394, 0x821, METHOD_BUFFERED, FILE_ANY_ACCESS)
	ioctlPawnIOExecuteFn  = 0xA1B22104 // CTL_CODE(41394, 0x841, METHOD_BUFFERED, FILE_ANY_ACCESS)
	pawnIOFnNameLen       = 32

	amdSmnThmTconCurTmp   = 0x00059800
	intelMSRTempTarget    = 0x000001A2
	intelMSRPkgThermStat  = 0x000001B1
	intelMSRCoreThermStat = 0x0000019C
)

var (
	modNtdll              = syscall.NewLazyDLL("ntdll.dll")
	procNtOpenFile        = modNtdll.NewProc("NtOpenFile")
	procNtClose           = modNtdll.NewProc("NtClose")
)

type unicodeString struct {
	Length        uint16
	MaximumLength uint16
	_             uint32
	Buffer        *uint16
}

type objectAttributes struct {
	Length                   uint32
	_                        uint32
	RootDirectory            uintptr
	ObjectName               *unicodeString
	Attributes               uint32
	_                        uint32
	SecurityDescriptor       uintptr
	SecurityQualityOfService uintptr
}

type ioStatusBlock struct {
	Status      uintptr
	Information uintptr
}

type pawnIOClient struct {
	handle    uintptr
	isAMD     bool
	tctlOff   float64
	intelTjMx uint64
}

func pawnIOModulesDir() string {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		local = "."
	}
	return filepath.Join(local, "Vylt", "pawnio")
}

func findPawnIOModule(filename string) ([]byte, bool) {
	candidates := []string{
		filepath.Join(pawnIOModulesDir(), filename),
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		candidates = append(candidates,
			filepath.Join(pf, "PawnIO", "modules", filename),
			filepath.Join(pf, "PawnIO", filename),
		)
	}
	for _, p := range candidates {
		if data, err := os.ReadFile(p); err == nil && len(data) > 64 {
			return data, true
		}
	}
	return nil, false
}

// openPawnIODevice tries to open \Device\PawnIO via NtOpenFile.
// Returns (handle, ntStatus).
func openPawnIODevice() (uintptr, uint32) {
	if procNtOpenFile.Find() != nil {
		return 0, 0xC0000001
	}
	devUTF16, _ := syscall.UTF16FromString(`\Device\PawnIO`)
	byteLen := uint16((len(devUTF16) - 1) * 2)
	us := unicodeString{
		Length:        byteLen,
		MaximumLength: byteLen + 2,
		Buffer:        &devUTF16[0],
	}
	oa := objectAttributes{
		Length:     uint32(unsafe.Sizeof(objectAttributes{})),
		ObjectName: &us,
	}
	var h uintptr
	var iosb ioStatusBlock
	const genericRW = 0xC0000000
	const shareAll = 0x00000007
	st, _, _ := procNtOpenFile.Call(
		uintptr(unsafe.Pointer(&h)),
		genericRW,
		uintptr(unsafe.Pointer(&oa)),
		uintptr(unsafe.Pointer(&iosb)),
		shareAll,
		0,
	)
	runtime.KeepAlive(devUTF16)
	runtime.KeepAlive(&us)
	return h, uint32(st)
}

func amdRyzenTctlOffset(cpuName string) float64 {
	low := strings.ToLower(cpuName)
	switch {
	case strings.Contains(low, "1600x") || strings.Contains(low, "1700x") || strings.Contains(low, "1800x"):
		return -20.0
	case strings.Contains(low, "2700x"):
		return -10.0
	case strings.Contains(low, "1900x") || strings.Contains(low, "1920x") || strings.Contains(low, "1950x") ||
		strings.Contains(low, "2920x") || strings.Contains(low, "2950x") || strings.Contains(low, "2970wx") || strings.Contains(low, "2990wx"):
		return -27.0
	default:
		return 0.0
	}
}

func openPawnIOForCPU(vendor, cpuName string) *pawnIOClient {
	isAMD := strings.EqualFold(vendor, "AMD")
	isIntel := strings.EqualFold(vendor, "Intel")
	if !isAMD && !isIntel {
		return nil
	}

	modFile := "IntelMSR.bin"
	if isAMD {
		modFile = "AMDFamily17.bin"
	}
	blob, ok := findPawnIOModule(modFile)
	if !ok {
		return nil
	}

	h, st := openPawnIODevice()
	if st != 0 || h == 0 {
		return nil
	}

	var returned uint32
	ret, _, _ := procDeviceIoControl.Call(
		h,
		ioctlPawnIOLoadBinary,
		uintptr(unsafe.Pointer(&blob[0])),
		uintptr(len(blob)),
		0, 0,
		uintptr(unsafe.Pointer(&returned)),
		0,
	)
	if ret == 0 {
		procNtClose.Call(h)
		return nil
	}

	c := &pawnIOClient{
		handle:  h,
		isAMD:   isAMD,
		tctlOff: amdRyzenTctlOffset(cpuName),
	}

	// For Intel, cache TjMax once from MSR_IA32_TEMPERATURE_TARGET
	if !isAMD {
		if val, ok := c.exec("ioctl_read_msr", intelMSRTempTarget); ok {
			tj := (val >> 16) & 0xFF
			if tj >= 60 && tj <= 125 {
				c.intelTjMx = tj
			}
		}
		if c.intelTjMx == 0 {
			c.intelTjMx = 100
		}
	}

	return c
}

func (c *pawnIOClient) close() {
	if c != nil && c.handle != 0 {
		procNtClose.Call(c.handle)
		c.handle = 0
	}
}

func (c *pawnIOClient) exec(fnName string, arg0 uint64) (uint64, bool) {
	if c == nil || c.handle == 0 {
		return 0, false
	}
	var inBuf [pawnIOFnNameLen + 8]byte
	copy(inBuf[:pawnIOFnNameLen-1], fnName)
	binary.LittleEndian.PutUint64(inBuf[pawnIOFnNameLen:], arg0)

	var outVal uint64
	var returned uint32
	ret, _, _ := procDeviceIoControl.Call(
		c.handle,
		ioctlPawnIOExecuteFn,
		uintptr(unsafe.Pointer(&inBuf[0])),
		uintptr(len(inBuf)),
		uintptr(unsafe.Pointer(&outVal)),
		8,
		uintptr(unsafe.Pointer(&returned)),
		0,
	)
	if ret == 0 || returned < 8 {
		return 0, false
	}
	return outVal, true
}

func (c *pawnIOClient) readCPUTemp() (float64, bool) {
	if c == nil || c.handle == 0 {
		return 0, false
	}
	if c.isAMD {
		raw, ok := c.exec("ioctl_read_smn", amdSmnThmTconCurTmp)
		if !ok {
			return 0, false
		}
		raw32 := uint32(raw)
		tempC := float64((raw32>>21)&0x7FF) * 0.125
		if (raw32 & (1 << 19)) != 0 {
			tempC -= 49.0
		}
		tempC += c.tctlOff
		if tempC < 5 || tempC > 125 {
			return 0, false
		}
		return tempC, true
	}

	// Intel: try Package thermal status (0x1B1), fallback to Core thermal status (0x19C)
	if val, ok := c.exec("ioctl_read_msr", intelMSRPkgThermStat); ok {
		delta := (val >> 16) & 0x7F
		tempC := float64(int64(c.intelTjMx) - int64(delta))
		if tempC >= 5 && tempC <= 125 {
			return tempC, true
		}
	}
	if val, ok := c.exec("ioctl_read_msr", intelMSRCoreThermStat); ok {
		if (val & (1 << 31)) != 0 {
			delta := (val >> 16) & 0x7F
			tempC := float64(int64(c.intelTjMx) - int64(delta))
			if tempC >= 5 && tempC <= 125 {
				return tempC, true
			}
		}
	}
	return 0, false
}

// ============================================================================
// Tier 3: Windows ACPI Thermal Zone via PDH (pure user-mode, laptops/boards)
// ============================================================================

var (
	modPdh                    = syscall.NewLazyDLL("pdh.dll")
	procPdhOpenQueryW         = modPdh.NewProc("PdhOpenQueryW")
	procPdhCloseQuery         = modPdh.NewProc("PdhCloseQuery")
	procPdhAddEnglishCounterW = modPdh.NewProc("PdhAddEnglishCounterW")
	procPdhCollectQueryData   = modPdh.NewProc("PdhCollectQueryData")
	procPdhGetFmtCounterArray = modPdh.NewProc("PdhGetFormattedCounterArrayW")
)

const (
	pdhFmtDouble   = 0x00000200
	pdhMoreData    = 0x800007D2
)

type pdhFmtCounterItemDouble struct {
	SzName   *uint16
	CStatus  uint32
	_        uint32
	DoubleV  float64
}

type acpiPDHReader struct {
	query   uintptr
	counter uintptr
}

func newACPIPDHReader() *acpiPDHReader {
	if procPdhOpenQueryW.Find() != nil || procPdhAddEnglishCounterW.Find() != nil {
		return nil
	}
	var q uintptr
	if st, _, _ := procPdhOpenQueryW.Call(0, 0, uintptr(unsafe.Pointer(&q))); st != 0 || q == 0 {
		return nil
	}
	path, _ := syscall.UTF16PtrFromString(`\Thermal Zone Information(*)\Temperature`)
	var c uintptr
	if st, _, _ := procPdhAddEnglishCounterW.Call(q, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&c))); st != 0 || c == 0 {
		procPdhCloseQuery.Call(q)
		return nil
	}
	return &acpiPDHReader{query: q, counter: c}
}

func (a *acpiPDHReader) close() {
	if a != nil && a.query != 0 {
		procPdhCloseQuery.Call(a.query)
		a.query = 0
	}
}

func (a *acpiPDHReader) sample() (float64, bool) {
	if a == nil || a.query == 0 {
		return 0, false
	}
	if st, _, _ := procPdhCollectQueryData.Call(a.query); st != 0 {
		return 0, false
	}
	var bufSize uint32
	var itemCount uint32
	st, _, _ := procPdhGetFmtCounterArray.Call(a.counter, pdhFmtDouble, uintptr(unsafe.Pointer(&bufSize)), uintptr(unsafe.Pointer(&itemCount)), 0)
	if uint32(st) != pdhMoreData || bufSize == 0 || bufSize > 65536 {
		return 0, false
	}
	buf := make([]byte, bufSize)
	st, _, _ = procPdhGetFmtCounterArray.Call(a.counter, pdhFmtDouble, uintptr(unsafe.Pointer(&bufSize)), uintptr(unsafe.Pointer(&itemCount)), uintptr(unsafe.Pointer(&buf[0])))
	if st != 0 || itemCount == 0 {
		return 0, false
	}

	itemSize := unsafe.Sizeof(pdhFmtCounterItemDouble{})
	bestC := -1.0
	for i := uint32(0); i < itemCount; i++ {
		if uintptr(i+1)*itemSize > uintptr(len(buf)) {
			break
		}
		item := (*pdhFmtCounterItemDouble)(unsafe.Pointer(&buf[uintptr(i)*itemSize]))
		if item.CStatus != 0 {
			continue
		}
		// PDH Thermal Zone Temperature is in Kelvin!
		c := item.DoubleV - 273.15
		// Filter out classic dummy ACPI values (27.85°C = 301K, 0K, >120°C)
		if c < 10 || c > 120 {
			continue
		}
		if math.Abs(c-27.85) < 0.06 {
			continue
		}
		if c > bestC {
			bestC = c
		}
	}
	if bestC > 0 {
		return bestC, true
	}
	return 0, false
}
