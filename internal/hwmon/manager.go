//go:build windows

package hwmon

import (
	"sync"
	"time"
)

// Manager polls Windows hardware telemetry in a single lightweight background goroutine
// with smart power-saving pause (e.g. when the monitor powers off or widget is disabled).
type Manager struct {
	mu          sync.RWMutex
	snap        Snapshot
	history     []HistorySample
	demoMode    bool
	paused      bool
	interval    time.Duration
	onChange    func(Snapshot)
	reinitPawn  bool

	samplerMu sync.Mutex
	cpu       *cpuSampler
	gpu       *gpuSampler
	cpuTemp   *cpuTempReader

	lifecycleMu sync.Mutex
	wg          sync.WaitGroup
	stopCh      chan struct{}
	wakeCh      chan struct{}
	started     bool
}

func NewManager() *Manager {
	return &Manager{
		interval: 2 * time.Second,
		history:  make([]HistorySample, 0, HistoryCapacity),
		wakeCh:   make(chan struct{}, 1),
	}
}

func (m *Manager) SetDemoMode(enabled bool) {
	m.mu.Lock()
	m.demoMode = enabled
	if enabled {
		m.snap = DemoSnapshot()
		m.history = append(m.history[:0], m.snap.History...)
	}
	m.mu.Unlock()
}

func (m *Manager) IsDemoMode() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.demoMode
}

func (m *Manager) SetOnChange(fn func(Snapshot)) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

func (m *Manager) SetInterval(d time.Duration) {
	if d < time.Second {
		d = time.Second
	}
	if d > 10*time.Second {
		d = 10 * time.Second
	}
	m.mu.Lock()
	m.interval = d
	m.mu.Unlock()
	m.signalWake()
}

// SetPaused suspends or resumes background sensor polling (e.g. display off or widget disabled).
func (m *Manager) SetPaused(paused bool) {
	m.mu.Lock()
	changed := m.paused != paused
	m.paused = paused
	m.mu.Unlock()
	if changed && !paused {
		m.signalWake()
	}
}

// ReinitPawnIO schedules re-probing PawnIO on the next poll (e.g. right after installation).
func (m *Manager) ReinitPawnIO() {
	m.mu.Lock()
	m.reinitPawn = true
	m.mu.Unlock()
	m.signalWake()
}

func (m *Manager) signalWake() {
	select {
	case m.wakeCh <- struct{}{}:
	default:
	}
}

// Snapshot returns a safe copy of the latest hardware metrics & history.
func (m *Manager) Snapshot() Snapshot {
	if m == nil {
		return Snapshot{}
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	cp := m.snap
	if len(m.snap.Drives) > 0 {
		cp.Drives = make([]StorageDrive, len(m.snap.Drives))
		copy(cp.Drives, m.snap.Drives)
	}
	if len(m.snap.History) > 0 {
		cp.History = make([]HistorySample, len(m.snap.History))
		copy(cp.History, m.snap.History)
	}
	return cp
}

// SampleOnce performs an immediate synchronous hardware reading (used by CLI `--hw` and first tick).
func (m *Manager) SampleOnce() Snapshot {
	m.mu.RLock()
	demo := m.demoMode
	firstSample := m.snap.UpdatedAt.IsZero()
	m.mu.RUnlock()
	if demo {
		s := DemoSnapshot()
		m.mu.Lock()
		m.snap = s
		m.mu.Unlock()
		return s
	}

	m.samplerMu.Lock()
	m.ensureSamplersLocked()
	m.samplerMu.Unlock()
	// If this is the very first one-shot sample, wait a tiny moment so GetSystemTimes & D3DKMT deltas are non-zero
	if firstSample {
		time.Sleep(180 * time.Millisecond)
	}
	return m.pollOnce()
}

func (m *Manager) ensureSamplersLocked() {
	if m.cpu == nil {
		m.cpu = newCPUSampler()
	}
	if m.gpu == nil {
		m.gpu = newGPUSampler()
	}
	if m.cpuTemp == nil {
		m.cpuTemp = newCPUTempReader(m.cpu.vendor, m.cpu.name)
	}
}

func (m *Manager) Start() {
	m.lifecycleMu.Lock()
	defer m.lifecycleMu.Unlock()

	if m.started {
		return
	}
	m.started = true
	stopCh := make(chan struct{})
	m.stopCh = stopCh
	m.wg.Add(1)

	go m.loop(stopCh)
}

func (m *Manager) Stop() {
	m.lifecycleMu.Lock()
	defer m.lifecycleMu.Unlock()

	if !m.started {
		return
	}
	m.started = false
	ch := m.stopCh
	m.stopCh = nil
	close(ch)
	m.wg.Wait()
}

func (m *Manager) loop(stopCh chan struct{}) {
	defer m.wg.Done()

	m.samplerMu.Lock()
	m.ensureSamplersLocked()
	m.samplerMu.Unlock()
	defer func() {
		m.samplerMu.Lock()
		if m.gpu != nil {
			m.gpu.close()
			m.gpu = nil
		}
		if m.cpuTemp != nil {
			m.cpuTemp.close()
			m.cpuTemp = nil
		}
		m.samplerMu.Unlock()
	}()

	// Short warm-up so CPU & GPU deltas have a clean baseline on first display
	select {
	case <-time.After(350 * time.Millisecond):
	case <-stopCh:
		return
	}

	var tickCount int
	var cachedDrives []StorageDrive
	var cachedSSDTemp float64
	var cachedSSDName string
	var cachedHasSSD bool

	runSample := func(refreshStorage bool) {
		m.mu.RLock()
		demo := m.demoMode
		paused := m.paused
		reinit := m.reinitPawn
		cb := m.onChange
		m.mu.RUnlock()

		if paused {
			return
		}
		if reinit {
			m.mu.Lock()
			m.reinitPawn = false
			m.mu.Unlock()
			m.samplerMu.Lock()
			if m.cpuTemp != nil {
				m.cpuTemp.ReinitPawnIO()
			}
			m.samplerMu.Unlock()
		}

		var sn Snapshot
		if demo {
			sn = DemoSnapshot()
			m.mu.Lock()
			m.snap = sn
			m.mu.Unlock()
		} else {
			// Storage temps change slowly; sample every 3rd tick (~6s) to minimize disk IOCTLs
			if refreshStorage || tickCount%3 == 0 {
				cachedDrives, cachedSSDTemp, cachedSSDName, cachedHasSSD = sampleStorageDrives()
			}
			tickCount++
			sn = m.pollWithStorage(cachedDrives, cachedSSDTemp, cachedSSDName, cachedHasSSD)
		}
		if cb != nil {
			cb(sn)
		}
	}

	runSample(true)

	for {
		m.mu.RLock()
		iv := m.interval
		m.mu.RUnlock()
		if iv < time.Second {
			iv = 2 * time.Second
		}
		timer := time.NewTimer(iv)
		select {
		case <-stopCh:
			timer.Stop()
			return
		case <-m.wakeCh:
			timer.Stop()
			runSample(true)
		case <-timer.C:
			runSample(false)
		}
	}
}

func (m *Manager) pollOnce() Snapshot {
	drives, ssdT, ssdN, hasSSD := sampleStorageDrives()
	return m.pollWithStorage(drives, ssdT, ssdN, hasSSD)
}

func (m *Manager) pollWithStorage(drives []StorageDrive, ssdTemp float64, ssdName string, hasSSD bool) Snapshot {
	now := time.Now()
	m.samplerMu.Lock()
	m.ensureSamplersLocked()
	cpuPct := m.cpu.sampleUsage()
	cpuClock := m.cpu.currentClockMHz()
	cpuName := m.cpu.name
	cpuVendor := m.cpu.vendor
	cpuCores := m.cpu.cores
	cpuTempC, cpuTempSrc, hasCPUTemp := m.cpuTemp.sample()
	gpuR := m.gpu.sample()
	m.samplerMu.Unlock()

	ramPct, ramUsed, ramTotal := sampleRAM()
	if !hasCPUTemp && gpuR.HasCPUTemp {
		cpuTempC = gpuR.CPUTempC
		cpuTempSrc = "ADL2"
		hasCPUTemp = true
	}

	sample := HistorySample{
		Timestamp: now,
		CPUPct:    cpuPct,
		CPUTempC:  cpuTempC,
		RAMPct:    ramPct,
		GPUPct:    gpuR.GPUPct,
		GPUTempC:  gpuR.TempC,
		VRAMPct:   gpuR.VRAMPct,
		SSDTempC:  ssdTemp,
	}

	m.mu.Lock()
	if len(m.history) >= HistoryCapacity {
		copy(m.history, m.history[1:])
		m.history[len(m.history)-1] = sample
	} else {
		m.history = append(m.history, sample)
	}
	histCopy := make([]HistorySample, len(m.history))
	copy(histCopy, m.history)

	sn := Snapshot{
		UpdatedAt:     now,
		CPUName:       cpuName,
		CPUVendor:     cpuVendor,
		CPUCores:      cpuCores,
		CPUPct:        cpuPct,
		CPUTempC:      cpuTempC,
		HasCPUTemp:    hasCPUTemp,
		CPUTempSource: cpuTempSrc,
		CPUClockMHz:   cpuClock,

		RAMPct:     ramPct,
		RAMUsedGB:  ramUsed,
		RAMTotalGB: ramTotal,

		GPUName:     gpuR.Name,
		GPUPct:      gpuR.GPUPct,
		HasGPU:      gpuR.HasGPU,
		GPUTempC:    gpuR.TempC,
		HasGPUTemp:  gpuR.HasTemp,
		GPUPowerW:   gpuR.PowerW,
		GPUClockMHz: gpuR.ClockMHz,
		GPUFanRPM:   gpuR.FanRPM,
		GPUSource:   gpuR.Source,

		VRAMPct:     gpuR.VRAMPct,
		VRAMUsedGB:  gpuR.VRAMUsedGB,
		VRAMTotalGB: gpuR.VRAMTotalGB,
		HasVRAM:     gpuR.HasVRAM,

		SSDTempC:   ssdTemp,
		HasSSDTemp: hasSSD,
		SSDName:    ssdName,
		Drives:     drives,
		History:    histCopy,
	}
	m.snap = sn
	m.mu.Unlock()
	return sn
}
