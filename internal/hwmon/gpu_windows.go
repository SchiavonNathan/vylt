//go:build windows

package hwmon

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/wincom"
)

type gpuReading struct {
	Name        string
	HasGPU      bool
	GPUPct      float64
	HasTemp     bool
	TempC       float64
	HasVRAM     bool
	VRAMPct     float64
	VRAMUsedGB  float64
	VRAMTotalGB float64
	PowerW      float64
	ClockMHz    int
	FanRPM      int
	HasCPUTemp  bool
	CPUTempC    float64
	Source      string
}

type gpuSampler struct {
	nvml   *nvmlReader
	adl    *adlReader
	d3dkmt *d3dkmtReader
}

func newGPUSampler() *gpuSampler {
	s := &gpuSampler{}
	s.d3dkmt = newD3DKMTReader()
	s.nvml = newNVMLReader()
	// Only initialize AMD ADL if NVIDIA NVML isn't the primary discrete GPU (or if AMD adapter present)
	if s.nvml == nil || (s.d3dkmt != nil && s.d3dkmt.vendorID == 0x1002) {
		s.adl = newADLReader()
	}
	return s
}

func (s *gpuSampler) close() {
	if s == nil {
		return
	}
	if s.nvml != nil {
		s.nvml.close()
	}
	if s.adl != nil {
		s.adl.close()
	}
	if s.d3dkmt != nil {
		s.d3dkmt.close()
	}
}

func (s *gpuSampler) sample() gpuReading {
	var out gpuReading

	// 1. Universal Windows DXGI + D3DKMT baseline (works on Intel, AMD, NVIDIA without admin)
	if s.d3dkmt != nil {
		out = s.d3dkmt.sample()
	}

	// 2. Enrich / override with NVIDIA NVML if available (gives rock-solid temp, power, clock, VRAM)
	// Prefer Windows PDH GPU Engine utilization when available so GPU % matches Task Manager cleanly.
	if s.nvml != nil {
		nv := s.nvml.sample()
		if nv.HasGPU || nv.HasTemp || nv.HasVRAM {
			if nv.Name != "" {
				out.Name = nv.Name
			}
			if !out.HasGPU && nv.HasGPU {
				out.HasGPU = true
				out.GPUPct = nv.GPUPct
			}
			if nv.HasTemp {
				out.HasTemp = true
				out.TempC = nv.TempC
			}
			if nv.HasVRAM {
				out.HasVRAM = true
				out.VRAMPct = nv.VRAMPct
				out.VRAMUsedGB = nv.VRAMUsedGB
				out.VRAMTotalGB = nv.VRAMTotalGB
			}
			if nv.PowerW > 0 {
				out.PowerW = nv.PowerW
			}
			if nv.ClockMHz > 0 {
				out.ClockMHz = nv.ClockMHz
			}
			out.Source = "NVML"
			return out
		}
	}

	// 3. Enrich with AMD ADL2 if available (gives exact edge temp, power, clock, fan).
	// Do NOT overwrite smooth Windows PDH GPU Engine % with instantaneous 1ms ADL2 GFX activity spikes!
	if s.adl != nil {
		am := s.adl.sample()
		if am.HasTemp {
			out.HasTemp = true
			out.TempC = am.TempC
		}
		if !out.HasGPU && am.HasGPU {
			out.HasGPU = true
			out.GPUPct = am.GPUPct
		}
		if am.PowerW > 0 {
			out.PowerW = am.PowerW
		}
		if am.ClockMHz > 0 {
			out.ClockMHz = am.ClockMHz
		}
		if am.FanRPM > 0 {
			out.FanRPM = am.FanRPM
		}
		if am.HasCPUTemp {
			out.HasCPUTemp = true
			out.CPUTempC = am.CPUTempC
		}
		if out.Name == "" && am.Name != "" {
			out.Name = am.Name
		}
		if am.HasTemp || am.HasGPU {
			if out.Source != "" {
				out.Source = "ADL2+" + out.Source
			} else {
				out.Source = "ADL2"
			}
		}
	}

	return out
}

// ============================================================================
// Backend 1: NVIDIA NVML (nvml.dll — user-mode, ships with NVIDIA driver)
// ============================================================================

type nvmlUtilization struct {
	GPU    uint32
	Memory uint32
}

type nvmlMemory struct {
	Total uint64
	Free  uint64
	Used  uint64
}

type nvmlReader struct {
	dll          *syscall.DLL
	shutdown     *syscall.Proc
	getUtil      *syscall.Proc
	getMem       *syscall.Proc
	getTemp      *syscall.Proc
	getPower     *syscall.Proc
	getClock     *syscall.Proc
	deviceHandle uintptr
	name         string
}

func newNVMLReader() *nvmlReader {
	candidates := []string{"nvml.dll"}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		candidates = append(candidates, filepath.Join(pf, "NVIDIA Corporation", "NVSMI", "nvml.dll"))
	}
	if sr := os.Getenv("SystemRoot"); sr != "" {
		candidates = append(candidates, filepath.Join(sr, "System32", "nvml.dll"))
	}

	var dll *syscall.DLL
	for _, path := range candidates {
		if d, err := syscall.LoadDLL(path); err == nil {
			dll = d
			break
		}
	}
	if dll == nil {
		return nil
	}

	initProc, err := dll.FindProc("nvmlInit_v2")
	if err != nil {
		initProc, err = dll.FindProc("nvmlInit")
		if err != nil {
			_ = dll.Release()
			return nil
		}
	}
	if r, _, _ := initProc.Call(); r != 0 {
		_ = dll.Release()
		return nil
	}

	shutdownProc, _ := dll.FindProc("nvmlShutdown")
	getCount, err1 := dll.FindProc("nvmlDeviceGetCount_v2")
	getHandle, err2 := dll.FindProc("nvmlDeviceGetHandleByIndex_v2")
	if err1 != nil || err2 != nil {
		if shutdownProc != nil {
			shutdownProc.Call()
		}
		_ = dll.Release()
		return nil
	}

	var count uint32
	if r, _, _ := getCount.Call(uintptr(unsafe.Pointer(&count))); r != 0 || count == 0 {
		if shutdownProc != nil {
			shutdownProc.Call()
		}
		_ = dll.Release()
		return nil
	}

	var dev uintptr
	if r, _, _ := getHandle.Call(0, uintptr(unsafe.Pointer(&dev))); r != 0 || dev == 0 {
		if shutdownProc != nil {
			shutdownProc.Call()
		}
		_ = dll.Release()
		return nil
	}

	name := "NVIDIA GPU"
	if getName, err := dll.FindProc("nvmlDeviceGetName"); err == nil {
		buf := make([]byte, 128)
		if r, _, _ := getName.Call(dev, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); r == 0 {
			for i, b := range buf {
				if b == 0 {
					if i > 0 {
						name = strings.TrimSpace(string(buf[:i]))
					}
					break
				}
			}
		}
	}

	r := &nvmlReader{
		dll:          dll,
		shutdown:     shutdownProc,
		deviceHandle: dev,
		name:         name,
	}
	r.getUtil, _ = dll.FindProc("nvmlDeviceGetUtilizationRates")
	r.getMem, _ = dll.FindProc("nvmlDeviceGetMemoryInfo")
	r.getTemp, _ = dll.FindProc("nvmlDeviceGetTemperature")
	r.getPower, _ = dll.FindProc("nvmlDeviceGetPowerUsage")
	r.getClock, _ = dll.FindProc("nvmlDeviceGetClockInfo")
	return r
}

func (r *nvmlReader) close() {
	if r == nil {
		return
	}
	if r.shutdown != nil {
		r.shutdown.Call()
	}
	if r.dll != nil {
		_ = r.dll.Release()
	}
}

func (r *nvmlReader) sample() gpuReading {
	if r == nil || r.deviceHandle == 0 {
		return gpuReading{Source: "NVML"}
	}
	out := gpuReading{Name: r.name, Source: "NVML"}
	if r.getUtil != nil {
		var u nvmlUtilization
		if ret, _, _ := r.getUtil.Call(r.deviceHandle, uintptr(unsafe.Pointer(&u))); ret == 0 {
			out.HasGPU = true
			out.GPUPct = float64(u.GPU)
		}
	}
	if r.getMem != nil {
		var m nvmlMemory
		if ret, _, _ := r.getMem.Call(r.deviceHandle, uintptr(unsafe.Pointer(&m))); ret == 0 && m.Total > 0 {
			const gb = 1024.0 * 1024.0 * 1024.0
			out.HasVRAM = true
			out.VRAMTotalGB = float64(m.Total) / gb
			out.VRAMUsedGB = float64(m.Used) / gb
			out.VRAMPct = (float64(m.Used) / float64(m.Total)) * 100.0
		}
	}
	if r.getTemp != nil {
		var temp uint32
		// 0 = NVML_TEMPERATURE_GPU
		if ret, _, _ := r.getTemp.Call(r.deviceHandle, 0, uintptr(unsafe.Pointer(&temp))); ret == 0 && temp > 0 && temp < 130 {
			out.HasTemp = true
			out.TempC = float64(temp)
		}
	}
	if r.getPower != nil {
		var mw uint32
		if ret, _, _ := r.getPower.Call(r.deviceHandle, uintptr(unsafe.Pointer(&mw))); ret == 0 && mw > 0 {
			out.PowerW = float64(mw) / 1000.0
		}
	}
	if r.getClock != nil {
		var mhz uint32
		// 0 = NVML_CLOCK_GRAPHICS
		if ret, _, _ := r.getClock.Call(r.deviceHandle, 0, uintptr(unsafe.Pointer(&mhz))); ret == 0 && mhz > 0 {
			out.ClockMHz = int(mhz)
		}
	}
	return out
}

// ============================================================================
// Backend 2: AMD ADL2 (atiadlxx.dll — user-mode, ships with AMD Adrenalin)
// ============================================================================

const (
	adlMaxPath   = 256
	adlOK        = 0
	adlMaxSensor = 256

	// ADL_PMLOG_SENSORS official enum values (adl_defines.h)
	adlPMLogClkGfxClk    = 1
	adlPMLogTempEdge     = 8
	adlPMLogFanRPM       = 14
	adlPMLogGfxActivity  = 19
	adlPMLogAsicPower    = 23
	adlPMLogTempHotspot  = 27
	adlPMLogTempCPU      = 32
	adlPMLogBoardPower   = 73
)

type adlAdapterInfo struct {
	Size          int32
	AdapterIndex  int32
	UDID          [adlMaxPath]byte
	BusNumber     int32
	DeviceNumber  int32
	FunctionNum   int32
	VendorID      int32
	AdapterName   [adlMaxPath]byte
	DisplayName   [adlMaxPath]byte
	Present       int32
	Exist         int32
	DriverPath    [adlMaxPath]byte
	DriverPathExt [adlMaxPath]byte
	PNPString     [adlMaxPath]byte
	OSDisplayIdx  int32
}

type adlSingleSensorData struct {
	Supported int32
	Value     int32
}

type adlPMLogDataOutput struct {
	Size    int32
	Sensors [adlMaxSensor]adlSingleSensorData
}

type adlTemperature struct {
	Size        int32
	Temperature int32 // millidegrees Celsius
}

type adlPMActivity struct {
	Size                     int32
	EngineClock              int32
	MemoryClock              int32
	Vddc                     int32
	ActivityPercent          int32
	CurrentPerformanceLevel  int32
	CurrentBusSpeed          int32
	CurrentBusLanes          int32
	MaximumBusLanes          int32
	Reserved                 int32
}

var (
	adlMallocCallbackInit sync.Once
	adlMallocCallbackPtr  uintptr
)

func getADLMallocCallback() uintptr {
	adlMallocCallbackInit.Do(func() {
		adlMallocCallbackPtr = syscall.NewCallback(func(size uintptr) uintptr {
			heap, _, _ := procGetProcessHeap.Call()
			if heap == 0 || size == 0 {
				return 0
			}
			ptr, _, _ := procHeapAlloc.Call(heap, 0x00000008 /* HEAP_ZERO_MEMORY */, size)
			return ptr
		})
	})
	return adlMallocCallbackPtr
}

type adlReader struct {
	dll          *syscall.DLL
	ctx          uintptr
	adapterIndex int32
	name         string

	destroy      *syscall.Proc
	queryPMLog   *syscall.Proc
	odnTempGet   *syscall.Proc
	od5TempGet   *syscall.Proc
	od5ActGet    *syscall.Proc
}

func newADLReader() *adlReader {
	dll, err := syscall.LoadDLL("atiadlxx.dll")
	if err != nil {
		return nil
	}
	createProc, err1 := dll.FindProc("ADL2_Main_Control_Create")
	destroyProc, err2 := dll.FindProc("ADL2_Main_Control_Destroy")
	numProc, err3 := dll.FindProc("ADL2_Adapter_NumberOfAdapters_Get")
	infoProc, err4 := dll.FindProc("ADL2_Adapter_AdapterInfo_Get")
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		_ = dll.Release()
		return nil
	}

	var ctx uintptr
	if r, _, _ := createProc.Call(getADLMallocCallback(), 1, uintptr(unsafe.Pointer(&ctx))); int32(r) != adlOK || ctx == 0 {
		_ = dll.Release()
		return nil
	}

	var numAdapters int32
	if r, _, _ := numProc.Call(ctx, uintptr(unsafe.Pointer(&numAdapters))); int32(r) != adlOK || numAdapters <= 0 {
		destroyProc.Call(ctx)
		_ = dll.Release()
		return nil
	}

	infos := make([]adlAdapterInfo, numAdapters)
	bufSize := uintptr(numAdapters) * unsafe.Sizeof(adlAdapterInfo{})
	if r, _, _ := infoProc.Call(ctx, uintptr(unsafe.Pointer(&infos[0])), bufSize); int32(r) != adlOK {
		destroyProc.Call(ctx)
		_ = dll.Release()
		return nil
	}

	// Pick first active AMD adapter (VendorID == 1002 or 0x1002)
	chosenIdx := int32(-1)
	chosenName := ""
	for _, inf := range infos {
		if inf.VendorID == 1002 || inf.VendorID == 0x1002 {
			nm := cstrBytes(inf.AdapterName[:])
			if chosenIdx < 0 || (inf.Present != 0 && inf.Exist != 0) {
				chosenIdx = inf.AdapterIndex
				chosenName = nm
				if inf.Present != 0 && inf.Exist != 0 {
					break
				}
			}
		}
	}
	if chosenIdx < 0 {
		destroyProc.Call(ctx)
		_ = dll.Release()
		return nil
	}

	r := &adlReader{
		dll:          dll,
		ctx:          ctx,
		adapterIndex: chosenIdx,
		name:         chosenName,
		destroy:      destroyProc,
	}
	r.queryPMLog, _ = dll.FindProc("ADL2_New_QueryPMLogData_Get")
	r.odnTempGet, _ = dll.FindProc("ADL2_OverdriveN_Temperature_Get")
	r.od5TempGet, _ = dll.FindProc("ADL2_Overdrive5_Temperature_Get")
	r.od5ActGet, _ = dll.FindProc("ADL2_Overdrive5_CurrentActivity_Get")
	return r
}

func (r *adlReader) close() {
	if r == nil {
		return
	}
	if r.destroy != nil && r.ctx != 0 {
		r.destroy.Call(r.ctx)
		r.ctx = 0
	}
	if r.dll != nil {
		_ = r.dll.Release()
	}
}

func (r *adlReader) sample() gpuReading {
	if r == nil || r.ctx == 0 {
		return gpuReading{Source: "ADL2"}
	}
	out := gpuReading{Name: r.name, Source: "ADL2"}

	// Modern AMD GPUs (RX 5000 / 6000 / 7000 / 9000): ADL2_New_QueryPMLogData_Get
	if r.queryPMLog != nil {
		var pm adlPMLogDataOutput
		pm.Size = int32(unsafe.Sizeof(pm))
		if ret, _, _ := r.queryPMLog.Call(r.ctx, uintptr(r.adapterIndex), uintptr(unsafe.Pointer(&pm))); int32(ret) == adlOK {
			if s := pm.Sensors[adlPMLogTempEdge]; s.Supported != 0 && s.Value > 0 && s.Value < 130 {
				out.HasTemp = true
				out.TempC = float64(s.Value)
			} else if s := pm.Sensors[adlPMLogTempHotspot]; s.Supported != 0 && s.Value > 0 && s.Value < 135 {
				out.HasTemp = true
				out.TempC = float64(s.Value)
			}
			if s := pm.Sensors[adlPMLogGfxActivity]; s.Supported != 0 && s.Value >= 0 && s.Value <= 100 {
				out.HasGPU = true
				out.GPUPct = float64(s.Value)
			}
			if s := pm.Sensors[adlPMLogClkGfxClk]; s.Supported != 0 && s.Value > 0 {
				out.ClockMHz = int(s.Value)
			}
			if s := pm.Sensors[adlPMLogBoardPower]; s.Supported != 0 && s.Value > 0 {
				out.PowerW = float64(s.Value)
			} else if s := pm.Sensors[adlPMLogAsicPower]; s.Supported != 0 && s.Value > 0 {
				out.PowerW = float64(s.Value)
			}
			if s := pm.Sensors[adlPMLogFanRPM]; s.Supported != 0 && s.Value > 0 {
				out.FanRPM = int(s.Value)
			}
			if s := pm.Sensors[adlPMLogTempCPU]; s.Supported != 0 && s.Value > 5 && s.Value < 125 {
				out.HasCPUTemp = true
				out.CPUTempC = float64(s.Value)
			}
		}
	}

	// Fallback: OverdriveN temperature (milli-Celsius)
	if !out.HasTemp && r.odnTempGet != nil {
		var milliC int32
		// 1 = EDGE
		if ret, _, _ := r.odnTempGet.Call(r.ctx, uintptr(r.adapterIndex), 1, uintptr(unsafe.Pointer(&milliC))); int32(ret) == adlOK && milliC > 1000 && milliC < 130000 {
			out.HasTemp = true
			out.TempC = float64(milliC) / 1000.0
		}
	}

	// Fallback: Overdrive5 temperature & activity (older Radeon cards)
	if !out.HasTemp && r.od5TempGet != nil {
		var t adlTemperature
		t.Size = int32(unsafe.Sizeof(t))
		if ret, _, _ := r.od5TempGet.Call(r.ctx, uintptr(r.adapterIndex), 0, uintptr(unsafe.Pointer(&t))); int32(ret) == adlOK && t.Temperature > 1000 && t.Temperature < 130000 {
			out.HasTemp = true
			out.TempC = float64(t.Temperature) / 1000.0
		}
	}
	if !out.HasGPU && r.od5ActGet != nil {
		var act adlPMActivity
		act.Size = int32(unsafe.Sizeof(act))
		if ret, _, _ := r.od5ActGet.Call(r.ctx, uintptr(r.adapterIndex), uintptr(unsafe.Pointer(&act))); int32(ret) == adlOK {
			if act.ActivityPercent >= 0 && act.ActivityPercent <= 100 {
				out.HasGPU = true
				out.GPUPct = float64(act.ActivityPercent)
			}
		}
	}

	return out
}

func cstrBytes(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return strings.TrimSpace(string(b[:i]))
		}
	}
	return strings.TrimSpace(string(b))
}

// ============================================================================
// Backend 3: Universal Windows DXGI (VRAM + Adapter Info) + D3DKMT (GPU % + Temp)
// Pure user-mode, works across Intel, AMD, and NVIDIA GPUs!
// ============================================================================

var (
	modDXGI                = syscall.NewLazyDLL("dxgi.dll")
	procCreateDXGIFactory1 = modDXGI.NewProc("CreateDXGIFactory1")

	modGdi32                    = syscall.NewLazyDLL("gdi32.dll")
	procD3DKMTOpenAdapterLuid   = modGdi32.NewProc("D3DKMTOpenAdapterFromLuid")
	procD3DKMTCloseAdapter      = modGdi32.NewProc("D3DKMTCloseAdapter")
	procD3DKMTQueryAdapterInfo  = modGdi32.NewProc("D3DKMTQueryAdapterInfo")
	procD3DKMTQueryStatistics   = modGdi32.NewProc("D3DKMTQueryStatistics")
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	// {770aae78-f26f-4dba-a829-253c83d1b387}
	iidIDXGIFactory1 = guid{0x770aae78, 0xf26f, 0x4dba, [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	// {645967a4-1392-4310-a798-8053ce3e93fd}
	iidIDXGIAdapter3 = guid{0x645967a4, 0x1392, 0x4310, [8]byte{0xa7, 0x98, 0x80, 0x53, 0xce, 0x3e, 0x93, 0xfd}}
)

type luid struct {
	LowPart  uint32
	HighPart int32
}

type dxgiAdapterDesc1 struct {
	Description           [128]uint16
	VendorId              uint32
	DeviceId              uint32
	SubSysId              uint32
	Revision              uint32
	DedicatedVideoMemory  uintptr
	DedicatedSystemMemory uintptr
	SharedSystemMemory    uintptr
	AdapterLuid           luid
	Flags                 uint32
	_                     uint32
}

type dxgiVideoMemoryInfo struct {
	Budget                  uint64
	CurrentUsage            uint64
	AvailableForReservation uint64
	CurrentReservation      uint64
}

type d3dkmtOpenAdapterFromLuid struct {
	AdapterLuid luid
	HAdapter    uint32
}

type d3dkmtCloseAdapter struct {
	HAdapter uint32
}

type d3dkmtQueryAdapterInfo struct {
	HAdapter              uint32
	Type                  uint32
	PPrivateDriverData    uintptr
	PrivateDriverDataSize uint32
	_                     uint32
}

// D3DKMT_ADAPTER_PERFDATA (KMTQAITYPE_ADAPTERPERFDATA = 62)
type d3dkmtAdapterPerfData struct {
	PhysicalAdapterIndex uint32
	_                    uint32
	MemoryFrequency      uint64
	MaxMemoryFrequency   uint64
	MaxMemoryFrequencyOC uint64
	MemoryBandwidth      uint64
	PCIEBandwidth        uint64
	FanRPM               uint32
	Power                uint32
	Temperature          uint32 // deci-Celsius (value / 10.0)
	PowerStateOverride   uint8
	_                    [3]byte
}

// D3DKMT_QUERYSTATISTICS (x64 layout)
const (
	d3dkmtQueryStatsAdapter = 0
	d3dkmtQueryStatsSegment = 2
	d3dkmtQueryStatsNode    = 5
	kmtqaiTypeAdapterPerf   = 62
)

type d3dkmtQueryStatistics struct {
	Type        uint32
	AdapterLuid luid
	_           uint32
	HProcess    uintptr
	QueryResult [776]byte
	QueryParam  [24]byte // NodeId or SegmentId uint32 at offset 0
}

func comCall(obj uintptr, methodIdx int, args ...uintptr) uintptr {
	return wincom.Call(obj, methodIdx, args...)
}

func comRelease(obj uintptr) {
	wincom.Release(obj)
}

type d3dkmtReader struct {
	adapter3   uintptr // IDXGIAdapter3 COM pointer
	hAdapter   uint32  // D3DKMT handle
	luid       luid
	vendorID   uint32
	name       string
	vramTotal  uint64
	nbSegments uint32
	nodeCount  uint32
	pdhMetrics *pdhGPUMetricsReader

	hasPrevNodes bool
	prevSampleAt time.Time
	prevNodeRun  []int64
}

func newD3DKMTReader() *d3dkmtReader {
	if procCreateDXGIFactory1.Find() != nil {
		return nil
	}
	var factory uintptr
	hr, _, _ := procCreateDXGIFactory1.Call(uintptr(unsafe.Pointer(&iidIDXGIFactory1)), uintptr(unsafe.Pointer(&factory)))
	if hr != 0 || factory == 0 {
		return nil
	}
	defer comRelease(factory)

	var bestAdapter uintptr
	var bestDesc dxgiAdapterDesc1
	var bestScore uint64

	for i := uint32(0); i < 16; i++ {
		var adapter uintptr
		hr := comCall(factory, 12, uintptr(i), uintptr(unsafe.Pointer(&adapter)))
		if hr != 0 || adapter == 0 {
			break
		}
		var desc dxgiAdapterDesc1
		if comCall(adapter, 10, uintptr(unsafe.Pointer(&desc))) != 0 {
			comRelease(adapter)
			continue
		}
		// Skip software adapters (Microsoft Basic Render Driver / WARP: Flag 2)
		if desc.Flags&2 != 0 {
			comRelease(adapter)
			continue
		}
		// Prefer discrete GPUs (NVIDIA 0x10DE / AMD 0x1002 / Intel Arc with large dedicated VRAM)
		score := uint64(desc.DedicatedVideoMemory) + 1
		if desc.VendorId == 0x10DE || desc.VendorId == 0x1002 {
			score += 1 << 40
		}
		if score > bestScore {
			if bestAdapter != 0 {
				comRelease(bestAdapter)
			}
			bestAdapter = adapter
			bestDesc = desc
			bestScore = score
		} else {
			comRelease(adapter)
		}
	}

	if bestAdapter == 0 {
		return nil
	}

	var adapter3 uintptr
	_ = comCall(bestAdapter, 0, uintptr(unsafe.Pointer(&iidIDXGIAdapter3)), uintptr(unsafe.Pointer(&adapter3)))
	comRelease(bestAdapter)

	r := &d3dkmtReader{
		adapter3:   adapter3,
		luid:       bestDesc.AdapterLuid,
		vendorID:   bestDesc.VendorId,
		name:       strings.TrimSpace(syscall.UTF16ToString(bestDesc.Description[:])),
		vramTotal:  uint64(bestDesc.DedicatedVideoMemory),
		pdhMetrics: newPDHGPUMetricsReader(bestDesc.AdapterLuid),
	}

	if procD3DKMTOpenAdapterLuid.Find() == nil {
		oa := d3dkmtOpenAdapterFromLuid{AdapterLuid: r.luid}
		if st, _, _ := procD3DKMTOpenAdapterLuid.Call(uintptr(unsafe.Pointer(&oa))); st == 0 {
			r.hAdapter = oa.HAdapter
		}
	}

	// Discover GPU engine node count via D3DKMTQueryStatistics(ADAPTER)
	if procD3DKMTQueryStatistics.Find() == nil {
		var qs d3dkmtQueryStatistics
		qs.Type = d3dkmtQueryStatsAdapter
		qs.AdapterLuid = r.luid
		if st, _, _ := procD3DKMTQueryStatistics.Call(uintptr(unsafe.Pointer(&qs))); st == 0 {
			// QueryResult.AdapterInformation: NbSegments (uint32 @ 0), NodeCount (uint32 @ 4)
			ns := *(*uint32)(unsafe.Pointer(&qs.QueryResult[0]))
			if ns > 0 && ns <= 64 {
				r.nbSegments = ns
			}
			nc := *(*uint32)(unsafe.Pointer(&qs.QueryResult[4]))
			if nc > 0 && nc <= 64 {
				r.nodeCount = nc
				r.prevNodeRun = make([]int64, nc)
			}
		}
	}

	// Prime GPU node running time baseline
	r.sampleGPUUtil()
	return r
}

func (r *d3dkmtReader) close() {
	if r == nil {
		return
	}
	if r.hAdapter != 0 && procD3DKMTCloseAdapter.Find() == nil {
		ca := d3dkmtCloseAdapter{HAdapter: r.hAdapter}
		procD3DKMTCloseAdapter.Call(uintptr(unsafe.Pointer(&ca)))
		r.hAdapter = 0
	}
	if r.adapter3 != 0 {
		comRelease(r.adapter3)
		r.adapter3 = 0
	}
	if r.pdhMetrics != nil {
		r.pdhMetrics.close()
		r.pdhMetrics = nil
	}
}

func (r *d3dkmtReader) sampleGPUUtil() (float64, bool) {
	if r == nil || r.nodeCount == 0 || procD3DKMTQueryStatistics.Find() != nil {
		return 0, false
	}
	now := time.Now()
	cur := make([]int64, r.nodeCount)
	okAny := false
	for i := uint32(0); i < r.nodeCount; i++ {
		var qs d3dkmtQueryStatistics
		qs.Type = d3dkmtQueryStatsNode
		qs.AdapterLuid = r.luid
		*(*uint32)(unsafe.Pointer(&qs.QueryParam[0])) = i
		if st, _, _ := procD3DKMTQueryStatistics.Call(uintptr(unsafe.Pointer(&qs))); st == 0 {
			// GlobalInformation.RunningTime is int64 (100ns ticks) at offset 0 of QueryResult
			cur[i] = *(*int64)(unsafe.Pointer(&qs.QueryResult[0]))
			okAny = true
		}
	}
	if !okAny {
		return 0, false
	}
	if !r.hasPrevNodes {
		copy(r.prevNodeRun, cur)
		r.prevSampleAt = now
		r.hasPrevNodes = true
		return 0, true
	}

	elapsed100ns := float64(now.Sub(r.prevSampleAt).Nanoseconds()) / 100.0
	r.prevSampleAt = now
	if elapsed100ns <= 0 {
		copy(r.prevNodeRun, cur)
		return 0, true
	}

	// Task Manager reports the maximum utilization across active GPU engine nodes
	maxPct := 0.0
	for i := uint32(0); i < r.nodeCount; i++ {
		delta := cur[i] - r.prevNodeRun[i]
		r.prevNodeRun[i] = cur[i]
		if delta > 0 {
			pct := (float64(delta) / elapsed100ns) * 100.0
			if pct > maxPct {
				maxPct = pct
			}
		}
	}
	if maxPct > 100 {
		maxPct = 100
	}
	return maxPct, true
}

func (r *d3dkmtReader) sampleDedicatedVRAM() (usedBytes, totalBytes uint64, ok bool) {
	if r == nil || r.nbSegments == 0 || procD3DKMTQueryStatistics.Find() != nil {
		return 0, 0, false
	}
	var sumUsed uint64
	var sumLimit uint64
	found := false
	for i := uint32(0); i < r.nbSegments; i++ {
		var qs d3dkmtQueryStatistics
		qs.Type = d3dkmtQueryStatsSegment
		qs.AdapterLuid = r.luid
		*(*uint32)(unsafe.Pointer(&qs.QueryParam[0])) = i
		if st, _, _ := procD3DKMTQueryStatistics.Call(uintptr(unsafe.Pointer(&qs))); st != 0 {
			continue
		}
	// D3DKMT_QUERYSTATISTICS_SEGMENT_INFORMATION (Win10/11 x64):
	//  0: CommitLimit (uint64)
	//  8: BytesCommitted (uint64)
	// 16: BytesResident (uint64)
	// 24: Memory (TotalBytesEvicted uint64, AllocsCommitted uint32, AllocsResident uint32 = 16 bytes)
	// 40: Aperture (uint32: 0 = Dedicated VRAM, 1 = Shared RAM)
	commitLimit := *(*uint64)(unsafe.Pointer(&qs.QueryResult[0]))
	bytesCommitted := *(*uint64)(unsafe.Pointer(&qs.QueryResult[8]))
	aperture := *(*uint32)(unsafe.Pointer(&qs.QueryResult[40]))
		if aperture == 0 && commitLimit > 0 {
			sumUsed += bytesCommitted
			sumLimit += commitLimit
			found = true
		}
	}
	if !found {
		return 0, 0, false
	}
	total := r.vramTotal
	if total == 0 {
		total = sumLimit
	}
	return sumUsed, total, total > 0
}

func (r *d3dkmtReader) sample() gpuReading {
	if r == nil {
		return gpuReading{Source: "D3DKMT"}
	}
	out := gpuReading{Name: r.name, Source: "D3DKMT"}

	// 1. System-wide GPU Utilization (%) & Dedicated VRAM via Windows PDH
	// (exact same counters & per-engine max aggregation as Windows Task Manager!)
	if r.pdhMetrics != nil {
		gpuPct, hasUtil, used, hasVRAM := r.pdhMetrics.sample()
		if hasUtil {
			out.HasGPU = true
			out.GPUPct = gpuPct
		}
		if hasVRAM && r.vramTotal > 0 {
			const gb = 1024.0 * 1024.0 * 1024.0
			out.HasVRAM = true
			out.VRAMTotalGB = float64(r.vramTotal) / gb
			out.VRAMUsedGB = float64(used) / gb
			pct := (float64(used) / float64(r.vramTotal)) * 100.0
			if pct < 0 {
				pct = 0
			}
			if pct > 100 {
				pct = 100
			}
			out.VRAMPct = pct
		}
	}
	// Fallback: D3DKMTQueryStatistics(SEGMENT)
	if !out.HasVRAM {
		if used, total, ok := r.sampleDedicatedVRAM(); ok {
			const gb = 1024.0 * 1024.0 * 1024.0
			out.HasVRAM = true
			out.VRAMTotalGB = float64(total) / gb
			out.VRAMUsedGB = float64(used) / gb
			pct := (float64(used) / float64(total)) * 100.0
			if pct < 0 {
				pct = 0
			}
			if pct > 100 {
				pct = 100
			}
			out.VRAMPct = pct
		} else if r.adapter3 != 0 {
			// Final fallback: DXGI adapter info
			var vmi dxgiVideoMemoryInfo
			if hr := comCall(r.adapter3, 14, 0, 0, uintptr(unsafe.Pointer(&vmi))); hr == 0 {
				total := r.vramTotal
				if total == 0 {
					total = vmi.Budget
				}
				if total > 0 {
					const gb = 1024.0 * 1024.0 * 1024.0
					out.HasVRAM = true
					out.VRAMTotalGB = float64(total) / gb
					out.VRAMUsedGB = float64(vmi.CurrentUsage) / gb
					pct := (float64(vmi.CurrentUsage) / float64(total)) * 100.0
					if pct < 0 {
						pct = 0
					}
					if pct > 100 {
						pct = 100
					}
					out.VRAMPct = pct
				}
			}
		}
	}

	// 2. Fallback live GPU % via D3DKMTQueryStatistics if PDH GPU Engine is unavailable
	if !out.HasGPU {
		if pct, ok := r.sampleGPUUtil(); ok {
			out.HasGPU = true
			out.GPUPct = pct
		}
	}

	// 3. Live GPU Temperature & Fan via KMTQAITYPE_ADAPTERPERFDATA (WDDM 2.4+, pure user-mode)
	if r.hAdapter != 0 && procD3DKMTQueryAdapterInfo.Find() == nil {
		var perf d3dkmtAdapterPerfData
		qai := d3dkmtQueryAdapterInfo{
			HAdapter:              r.hAdapter,
			Type:                  kmtqaiTypeAdapterPerf,
			PPrivateDriverData:    uintptr(unsafe.Pointer(&perf)),
			PrivateDriverDataSize: uint32(unsafe.Sizeof(perf)),
		}
		st, _, _ := procD3DKMTQueryAdapterInfo.Call(uintptr(unsafe.Pointer(&qai)))
		runtime.KeepAlive(&perf)
		if st == 0 {
			// Temperature is reported in deci-Celsius (e.g. 420 = 42.0°C)
			if perf.Temperature >= 50 && perf.Temperature <= 1300 {
				out.HasTemp = true
				out.TempC = float64(perf.Temperature) / 10.0
			}
			if perf.FanRPM > 0 && perf.FanRPM < 12000 {
				out.FanRPM = int(perf.FanRPM)
			}
		}
	}

	return out
}
