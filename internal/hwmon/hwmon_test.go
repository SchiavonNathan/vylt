package hwmon

import (
	"testing"
	"time"
)

func TestThermalClassification(t *testing.T) {
	if ClassifyCPUGPUTemp(50) != ThermalNormal {
		t.Fatalf("expected normal at 50C")
	}
	if ClassifyCPUGPUTemp(80) != ThermalWarm {
		t.Fatalf("expected warm at 80C")
	}
	if ClassifyCPUGPUTemp(90) != ThermalHot {
		t.Fatalf("expected hot at 90C")
	}
	if ClassifySSDTemp(55) != ThermalNormal {
		t.Fatalf("expected SSD normal at 55C")
	}
	if ClassifySSDTemp(65) != ThermalWarm {
		t.Fatalf("expected SSD warm at 65C")
	}
	if ClassifySSDTemp(75) != ThermalHot {
		t.Fatalf("expected SSD hot at 75C")
	}
}

func TestDisplayKeyStability(t *testing.T) {
	a := Snapshot{
		CPUPct:     12.2,
		HasCPUTemp: true, CPUTempC: 44.3,
		RAMPct:     55.4,
		HasGPU:     true, GPUPct: 3.1,
		HasGPUTemp: true, GPUTempC: 30.2,
		HasVRAM:    true, VRAMPct: 8.4,
		HasSSDTemp: true, SSDTempC: 50.1,
	}
	b := a
	b.CPUPct = 12.4
	b.CPUTempC = 44.1
	if a.DisplayKey() != b.DisplayKey() {
		t.Fatalf("expected equal display keys for sub-integer changes: %q vs %q", a.DisplayKey(), b.DisplayKey())
	}
	b.CPUPct = 13.1
	if a.DisplayKey() == b.DisplayKey() {
		t.Fatalf("expected different display key when integer value changes")
	}
}

func TestDemoSnapshot(t *testing.T) {
	d := DemoSnapshot()
	if !d.HasAnyData() {
		t.Fatal("demo snapshot should report HasAnyData")
	}
	if len(d.History) != HistoryCapacity {
		t.Fatalf("expected %d history samples, got %d", HistoryCapacity, len(d.History))
	}
	if !d.HasCPUTemp || !d.HasGPU || !d.HasGPUTemp || !d.HasVRAM || !d.HasSSDTemp {
		t.Fatalf("demo snapshot missing sensors: %+v", d)
	}
}

func TestLiveHardwareProbe(t *testing.T) {
	mgr := NewManager()
	sn := mgr.SampleOnce()
	// Sample a second time after a short delay to confirm live deltas
	time.Sleep(250 * time.Millisecond)
	sn = mgr.SampleOnce()
	t.Logf("LIVE HW: %s", FormatOneLine(sn))
	t.Logf("CPU: name=%q vendor=%q cores=%d pct=%.1f%% clock=%dMHz temp=%.1fC(has=%v src=%q)",
		sn.CPUName, sn.CPUVendor, sn.CPUCores, sn.CPUPct, sn.CPUClockMHz, sn.CPUTempC, sn.HasCPUTemp, sn.CPUTempSource)
	t.Logf("RAM: pct=%.1f%% used=%.2fGB total=%.2fGB", sn.RAMPct, sn.RAMUsedGB, sn.RAMTotalGB)
	t.Logf("GPU: name=%q src=%q hasGPU=%v pct=%.1f%% hasTemp=%v temp=%.1fC power=%.1fW clk=%dMHz fan=%dRPM",
		sn.GPUName, sn.GPUSource, sn.HasGPU, sn.GPUPct, sn.HasGPUTemp, sn.GPUTempC, sn.GPUPowerW, sn.GPUClockMHz, sn.GPUFanRPM)
	t.Logf("VRAM: has=%v pct=%.1f%% used=%.2fGB total=%.2fGB", sn.HasVRAM, sn.VRAMPct, sn.VRAMUsedGB, sn.VRAMTotalGB)
	for _, d := range sn.Drives {
		t.Logf("DRIVE[%d]: name=%q bus=%s rem=%v hasTemp=%v temp=%.1fC warn=%d crit=%d",
			d.Index, d.Name, d.BusType, d.Removable, d.HasTemp, d.TempC, d.WarnTempC, d.CritTempC)
	}
	t.Logf("PawnIO state: %v", ProbePawnIOState(sn.CPUVendor))

	if sn.RAMTotalGB <= 0 {
		t.Fatalf("expected positive RAMTotalGB, got %.2f", sn.RAMTotalGB)
	}
	if sn.CPUCores <= 0 {
		t.Fatalf("expected positive CPUCores, got %d", sn.CPUCores)
	}
	if mgr.gpu != nil {
		mgr.gpu.close()
	}
	if mgr.cpuTemp != nil {
		mgr.cpuTemp.close()
	}
}
