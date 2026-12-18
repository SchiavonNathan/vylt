package hwmon

import (
	"math"
	"time"
)

// DemoSnapshot produces a rich, deterministic hardware telemetry snapshot + 60-sample history
// for `--demo`, UI verification, and golden visual tests.
func DemoSnapshot() Snapshot {
	now := time.Now().Truncate(time.Second)
	hist := make([]HistorySample, 0, HistoryCapacity)
	for i := HistoryCapacity - 1; i >= 0; i-- {
		t := float64(HistoryCapacity-1-i) / 8.0
		cpu := 14.0 + 9.0*math.Sin(t*0.7) + 4.0*math.Cos(t*1.6)
		cpuT := 47.0 + 3.5*math.Sin(t*0.5)
		ram := 54.0 + 1.8*math.Sin(t*0.3)
		gpu := 22.0 + 14.0*math.Sin(t*0.55+0.8) + 5.0*math.Cos(t*1.3)
		gpuT := 49.0 + 4.0*math.Sin(t*0.4+0.6)
		vram := 24.0 + 2.5*math.Sin(t*0.25)
		ssdT := 44.0 + 1.2*math.Sin(t*0.2)
		if cpu < 2 {
			cpu = 2
		}
		if gpu < 1 {
			gpu = 1
		}
		hist = append(hist, HistorySample{
			Timestamp: now.Add(-time.Duration(i*2) * time.Second),
			CPUPct:    cpu,
			CPUTempC:  cpuT,
			RAMPct:    ram,
			GPUPct:    gpu,
			GPUTempC:  gpuT,
			VRAMPct:   vram,
			SSDTempC:  ssdT,
		})
	}
	last := hist[len(hist)-1]
	return Snapshot{
		UpdatedAt:     now,
		CPUName:       "AMD Ryzen 7 7800X3D",
		CPUVendor:     "AMD",
		CPUCores:      16,
		CPUPct:        last.CPUPct,
		CPUTempC:      last.CPUTempC,
		HasCPUTemp:    true,
		CPUTempSource: "Demo",
		CPUClockMHz:   4650,

		RAMPct:     last.RAMPct,
		RAMUsedGB:  17.4,
		RAMTotalGB: 32.0,

		GPUName:     "AMD Radeon RX 7800 XT",
		GPUPct:      last.GPUPct,
		HasGPU:      true,
		GPUTempC:    last.GPUTempC,
		HasGPUTemp:  true,
		GPUPowerW:   42,
		GPUClockMHz: 1840,
		GPUFanRPM:   1120,
		GPUSource:   "Demo",

		VRAMPct:     last.VRAMPct,
		VRAMUsedGB:  3.9,
		VRAMTotalGB: 16.0,
		HasVRAM:     true,

		SSDTempC:   last.SSDTempC,
		HasSSDTemp: true,
		SSDName:    "WD Black SN850X 2TB",
		Drives: []StorageDrive{
			{Index: 0, Name: "WD Black SN850X 2TB", BusType: "NVMe", TempC: 44, HasTemp: true, WarnTempC: 70, CritTempC: 85},
			{Index: 1, Name: "Samsung 980 PRO 1TB", BusType: "NVMe", TempC: 39, HasTemp: true, WarnTempC: 70, CritTempC: 84},
		},
		History: hist,
	}
}
