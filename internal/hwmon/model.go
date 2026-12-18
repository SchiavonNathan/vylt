package hwmon

import (
	"fmt"
	"math"
	"time"
)

// ThermalLevel classifies a hardware temperature into normal, warm, or hot
// using TraySense-inspired thermal thresholds (CPU/GPU: 80/90°C, SSD: 65/75°C).
type ThermalLevel int

const (
	ThermalNormal ThermalLevel = iota
	ThermalWarm
	ThermalHot
)

const (
	CPUGPUWarnTempC = 80.0
	CPUGPUHotTempC  = 90.0
	SSDWarnTempC    = 65.0
	SSDHotTempC     = 75.0

	HistoryCapacity = 60
)

func ClassifyCPUGPUTemp(tempC float64) ThermalLevel {
	if tempC >= CPUGPUHotTempC {
		return ThermalHot
	}
	if tempC >= CPUGPUWarnTempC {
		return ThermalWarm
	}
	return ThermalNormal
}

func ClassifySSDTemp(tempC float64) ThermalLevel {
	if tempC >= SSDHotTempC {
		return ThermalHot
	}
	if tempC >= SSDWarnTempC {
		return ThermalWarm
	}
	return ThermalNormal
}

// StorageDrive represents a physical storage device and its live thermal sensor.
type StorageDrive struct {
	Index      int     `json:"index"`
	Name       string  `json:"name"`
	BusType    string  `json:"bus_type"`
	Removable  bool    `json:"removable,omitempty"`
	TempC      float64 `json:"temp_c"`
	HasTemp    bool    `json:"has_temp"`
	WarnTempC  int     `json:"warn_temp_c,omitempty"`
	CritTempC  int     `json:"crit_temp_c,omitempty"`
}

// HistorySample stores one timestamped point for sparklines and hover graphs.
type HistorySample struct {
	Timestamp time.Time `json:"timestamp"`
	CPUPct    float64   `json:"cpu_pct"`
	CPUTempC  float64   `json:"cpu_temp_c,omitempty"`
	RAMPct    float64   `json:"ram_pct"`
	GPUPct    float64   `json:"gpu_pct"`
	GPUTempC  float64   `json:"gpu_temp_c,omitempty"`
	VRAMPct   float64   `json:"vram_pct"`
	SSDTempC  float64   `json:"ssd_temp_c,omitempty"`
}

// Snapshot is an immutable point-in-time reading of system hardware telemetry.
type Snapshot struct {
	UpdatedAt time.Time `json:"updated_at"`

	// CPU
	CPUName       string  `json:"cpu_name"`
	CPUVendor     string  `json:"cpu_vendor,omitempty"`
	CPUCores      int     `json:"cpu_cores"`
	CPUPct        float64 `json:"cpu_pct"`
	CPUTempC      float64 `json:"cpu_temp_c"`
	HasCPUTemp    bool    `json:"has_cpu_temp"`
	CPUTempSource string  `json:"cpu_temp_source,omitempty"`
	CPUClockMHz   int     `json:"cpu_clock_mhz,omitempty"`

	// RAM
	RAMPct     float64 `json:"ram_pct"`
	RAMUsedGB  float64 `json:"ram_used_gb"`
	RAMTotalGB float64 `json:"ram_total_gb"`

	// GPU & VRAM
	GPUName     string  `json:"gpu_name,omitempty"`
	GPUPct      float64 `json:"gpu_pct"`
	HasGPU      bool    `json:"has_gpu"`
	GPUTempC    float64 `json:"gpu_temp_c"`
	HasGPUTemp  bool    `json:"has_gpu_temp"`
	GPUPowerW   float64 `json:"gpu_power_w,omitempty"`
	GPUClockMHz int     `json:"gpu_clock_mhz,omitempty"`
	GPUFanRPM   int     `json:"gpu_fan_rpm,omitempty"`
	GPUSource   string  `json:"gpu_source,omitempty"`

	VRAMPct     float64 `json:"vram_pct"`
	VRAMUsedGB  float64 `json:"vram_used_gb"`
	VRAMTotalGB float64 `json:"vram_total_gb"`
	HasVRAM     bool    `json:"has_vram"`

	// Storage / SSD
	SSDTempC   float64        `json:"ssd_temp_c"`
	HasSSDTemp bool           `json:"has_ssd_temp"`
	SSDName    string         `json:"ssd_name,omitempty"`
	Drives     []StorageDrive `json:"drives,omitempty"`

	// Recent history for tooltips and flyout graphs
	History []HistorySample `json:"history,omitempty"`
}

// HasAnyData reports whether at least CPU or RAM has been sampled.
func (s Snapshot) HasAnyData() bool {
	return !s.UpdatedAt.IsZero() && (s.RAMTotalGB > 0 || s.CPUCores > 0)
}

// RoundPct clamps and rounds a percentage to [0, 100].
func RoundPct(v float64) int {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return int(math.Round(v))
}

// RoundTemp rounds a Celsius temperature to the nearest integer.
func RoundTemp(v float64) int {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return int(math.Round(v))
}

// DisplayKey returns a compact string representing the exact rounded values
// rendered on the taskbar widget, allowing the widget to skip redundant redraws
// when nothing visually changed.
func (s Snapshot) DisplayKey() string {
	cpuT := -1
	if s.HasCPUTemp {
		cpuT = RoundTemp(s.CPUTempC)
	}
	gpuP := -1
	if s.HasGPU {
		gpuP = RoundPct(s.GPUPct)
	}
	gpuT := -1
	if s.HasGPUTemp {
		gpuT = RoundTemp(s.GPUTempC)
	}
	vramP := -1
	if s.HasVRAM {
		vramP = RoundPct(s.VRAMPct)
	}
	ssdT := -1
	if s.HasSSDTemp {
		ssdT = RoundTemp(s.SSDTempC)
	}
	return fmt.Sprintf("%d|%d|%d|%d|%d|%d|%d",
		RoundPct(s.CPUPct), cpuT,
		RoundPct(s.RAMPct),
		gpuP, gpuT,
		vramP, ssdT,
	)
}

// FormatOneLine returns a clean single-line CLI summary of hardware telemetry.
func FormatOneLine(s Snapshot) string {
	if !s.HasAnyData() {
		return "HW: —"
	}
	out := fmt.Sprintf("CPU %d%%", RoundPct(s.CPUPct))
	if s.HasCPUTemp {
		out += fmt.Sprintf(" %d°C", RoundTemp(s.CPUTempC))
	}
	out += fmt.Sprintf(" | RAM %d%% (%.1f/%.0f GB)", RoundPct(s.RAMPct), s.RAMUsedGB, s.RAMTotalGB)
	if s.HasGPU || s.HasGPUTemp {
		out += " | GPU"
		if s.HasGPU {
			out += fmt.Sprintf(" %d%%", RoundPct(s.GPUPct))
		}
		if s.HasGPUTemp {
			out += fmt.Sprintf(" %d°C", RoundTemp(s.GPUTempC))
		}
	}
	if s.HasVRAM {
		out += fmt.Sprintf(" | VRAM %d%% (%.1f/%.1f GB)", RoundPct(s.VRAMPct), s.VRAMUsedGB, s.VRAMTotalGB)
	}
	if s.HasSSDTemp {
		out += fmt.Sprintf(" | SSD %d°C", RoundTemp(s.SSDTempC))
	}
	return out
}

// PawnIOState describes the installation/readiness state of the optional PawnIO driver.
type PawnIOState int

const (
	PawnIONotInstalled PawnIOState = iota
	PawnIONeedsModules
	PawnIONeedsAdmin
	PawnIOReady
)
