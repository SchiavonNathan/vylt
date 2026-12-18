//go:build windows

package hwmon

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

// pdhGPUMetricsReader reads system-wide GPU Utilization (%) and Dedicated VRAM usage
// from Windows' native PDH counters (`\GPU Engine(*)\Utilization Percentage` and
// `\GPU Adapter Memory(*)\Dedicated Usage`) — the exact same counters displayed in
// Windows Task Manager — matched to the active GPU's AdapterLuid.
type pdhGPUMetricsReader struct {
	query       uintptr
	vramCounter uintptr
	utilCounter uintptr
	luidMatch   string
	hasPrimed   bool
}

func newPDHGPUMetricsReader(adapterLuid luid) *pdhGPUMetricsReader {
	if procPdhOpenQueryW.Find() != nil || procPdhAddEnglishCounterW.Find() != nil {
		return nil
	}
	var q uintptr
	if st, _, _ := procPdhOpenQueryW.Call(0, 0, uintptr(unsafe.Pointer(&q))); st != 0 || q == 0 {
		return nil
	}

	var vramC uintptr
	vramPath, _ := syscall.UTF16PtrFromString(`\GPU Adapter Memory(*)\Dedicated Usage`)
	_, _, _ = procPdhAddEnglishCounterW.Call(q, uintptr(unsafe.Pointer(vramPath)), 0, uintptr(unsafe.Pointer(&vramC)))

	var utilC uintptr
	utilPath, _ := syscall.UTF16PtrFromString(`\GPU Engine(*)\Utilization Percentage`)
	_, _, _ = procPdhAddEnglishCounterW.Call(q, uintptr(unsafe.Pointer(utilPath)), 0, uintptr(unsafe.Pointer(&utilC)))

	if vramC == 0 && utilC == 0 {
		procPdhCloseQuery.Call(q)
		return nil
	}

	// Windows instance format: "pid_1234_luid_0x00000000_0x00012345_phys_0_eng_0_engtype_3D"
	match := fmt.Sprintf("luid_0x%08x_0x%08x", uint32(adapterLuid.HighPart), adapterLuid.LowPart)
	r := &pdhGPUMetricsReader{
		query:       q,
		vramCounter: vramC,
		utilCounter: utilC,
		luidMatch:   strings.ToLower(match),
	}
	// Prime baseline sample so the first rate-based GPU Engine Utilization query succeeds
	if st, _, _ := procPdhCollectQueryData.Call(q); st == 0 {
		r.hasPrimed = true
	}
	return r
}

func (p *pdhGPUMetricsReader) close() {
	if p != nil && p.query != 0 {
		procPdhCloseQuery.Call(p.query)
		p.query = 0
	}
}

func (p *pdhGPUMetricsReader) sample() (gpuPct float64, hasUtil bool, vramUsed uint64, hasVRAM bool) {
	if p == nil || p.query == 0 {
		return 0, false, 0, false
	}
	if st, _, _ := procPdhCollectQueryData.Call(p.query); st != 0 {
		return 0, false, 0, false
	}
	if p.vramCounter != 0 {
		vramUsed, hasVRAM = p.readVRAM()
	}
	if p.utilCounter != 0 {
		if !p.hasPrimed {
			p.hasPrimed = true
		} else {
			gpuPct, hasUtil = p.readGPUUtil()
		}
	}
	return gpuPct, hasUtil, vramUsed, hasVRAM
}

func (p *pdhGPUMetricsReader) readVRAM() (uint64, bool) {
	var bufSize uint32
	var itemCount uint32
	st, _, _ := procPdhGetFmtCounterArray.Call(p.vramCounter, pdhFmtDouble, uintptr(unsafe.Pointer(&bufSize)), uintptr(unsafe.Pointer(&itemCount)), 0)
	if uint32(st) != pdhMoreData || bufSize == 0 || bufSize > 256*1024 {
		return 0, false
	}
	buf := make([]byte, bufSize)
	st, _, _ = procPdhGetFmtCounterArray.Call(p.vramCounter, pdhFmtDouble, uintptr(unsafe.Pointer(&bufSize)), uintptr(unsafe.Pointer(&itemCount)), uintptr(unsafe.Pointer(&buf[0])))
	if st != 0 || itemCount == 0 {
		return 0, false
	}

	itemSize := unsafe.Sizeof(pdhFmtCounterItemDouble{})
	var matchedSum uint64
	var matchedAny bool
	var maxAny uint64
	var anyOK bool

	for i := uint32(0); i < itemCount; i++ {
		if uintptr(i+1)*itemSize > uintptr(len(buf)) {
			break
		}
		item := (*pdhFmtCounterItemDouble)(unsafe.Pointer(&buf[uintptr(i)*itemSize]))
		if item.CStatus != 0 || item.DoubleV < 0 {
			continue
		}
		val := uint64(item.DoubleV)
		anyOK = true
		if val > maxAny {
			maxAny = val
		}
		if item.SzName != nil {
			inst := strings.ToLower(utf16PtrToString(item.SzName, 256))
			if strings.Contains(inst, p.luidMatch) {
				matchedSum += val
				matchedAny = true
			}
		}
	}
	if matchedAny {
		return matchedSum, true
	}
	if anyOK {
		return maxAny, true
	}
	return 0, false
}

// readGPUUtil aggregates `\GPU Engine(*)\Utilization Percentage` using the exact Windows Task Manager
// algorithm: sum utilization across all processes for each hardware engine on the target GPU LUID,
// then return the maximum utilization among all engines (3D, Copy, Compute, VideoDecode, etc.).
func (p *pdhGPUMetricsReader) readGPUUtil() (float64, bool) {
	var bufSize uint32
	var itemCount uint32
	st, _, _ := procPdhGetFmtCounterArray.Call(p.utilCounter, pdhFmtDouble, uintptr(unsafe.Pointer(&bufSize)), uintptr(unsafe.Pointer(&itemCount)), 0)
	if uint32(st) != pdhMoreData || bufSize == 0 || bufSize > 4*1024*1024 {
		return 0, false
	}
	buf := make([]byte, bufSize)
	st, _, _ = procPdhGetFmtCounterArray.Call(p.utilCounter, pdhFmtDouble, uintptr(unsafe.Pointer(&bufSize)), uintptr(unsafe.Pointer(&itemCount)), uintptr(unsafe.Pointer(&buf[0])))
	if st != 0 || itemCount == 0 {
		return 0, false
	}

	itemSize := unsafe.Sizeof(pdhFmtCounterItemDouble{})
	engineTotals := make(map[string]float64, 16)
	matchedAny := false

	for i := uint32(0); i < itemCount; i++ {
		if uintptr(i+1)*itemSize > uintptr(len(buf)) {
			break
		}
		item := (*pdhFmtCounterItemDouble)(unsafe.Pointer(&buf[uintptr(i)*itemSize]))
		if item.CStatus != 0 || item.DoubleV < 0 || item.SzName == nil {
			continue
		}
		inst := strings.ToLower(utf16PtrToString(item.SzName, 256))
		idx := strings.Index(inst, p.luidMatch)
		if idx < 0 {
			continue
		}
		matchedAny = true
		// Key by everything after luid ("_phys_0_eng_0_engtype_3d") so processes sharing an engine sum together
		engKey := inst[idx+len(p.luidMatch):]
		engineTotals[engKey] += item.DoubleV
	}

	if !matchedAny {
		return 0, false
	}
	maxPct := 0.0
	for _, total := range engineTotals {
		if total > maxPct {
			maxPct = total
		}
	}
	if maxPct < 0 {
		maxPct = 0
	}
	if maxPct > 100 {
		maxPct = 100
	}
	return maxPct, true
}

func utf16PtrToString(p *uint16, maxLen int) string {
	if p == nil {
		return ""
	}
	s := unsafe.Slice(p, maxLen)
	for i, c := range s {
		if c == 0 {
			return syscall.UTF16ToString(s[:i])
		}
	}
	return syscall.UTF16ToString(s)
}
