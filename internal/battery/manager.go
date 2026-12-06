//go:build windows

package battery

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"vylt/internal/config"
	"vylt/internal/hid"
	"vylt/internal/i18n"
)

type Manager struct {
	mu               sync.RWMutex
	cfg              *config.Store
	stateFile        *StateFile
	devices          []DeviceBattery
	alertedLow       map[string]bool
	alertedFull      map[string]bool
	wasCharging      map[string]bool
	firstSeenOffline map[string]time.Time
	lastScan         time.Time
	onUpdate         func([]DeviceBattery)
	onLowAlert       func(DeviceBattery)
	onFullAlert      func(DeviceBattery)
	stopCh           chan struct{}
	refreshCh        chan struct{}
}

func NewManager(cfg *config.Store) *Manager {
	return &Manager{
		cfg:              cfg,
		stateFile:        loadStateFile(cfg.Dir()),
		alertedLow:       make(map[string]bool),
		alertedFull:      make(map[string]bool),
		wasCharging:      make(map[string]bool),
		firstSeenOffline: make(map[string]time.Time),
		stopCh:           make(chan struct{}),
		refreshCh:        make(chan struct{}, 1),
	}
}

func (m *Manager) SetCallbacks(onUpdate func([]DeviceBattery), onLowAlert, onFullAlert func(DeviceBattery)) {
	m.mu.Lock()
	m.onUpdate = onUpdate
	m.onLowAlert = onLowAlert
	m.onFullAlert = onFullAlert
	m.mu.Unlock()
}

// smartInterval scales poll cadence down automatically when the PC is idle to save CPU and avoid waking mice.
func (m *Manager) smartInterval() time.Duration {
	base := time.Duration(m.cfg.Get().PollIntervalSec) * time.Second
	if base < 5*time.Second {
		base = 15 * time.Second
	}
	idle := UserIdleDuration()
	switch {
	case idle >= 10*time.Minute:
		if base < 180*time.Second {
			return 180 * time.Second
		}
	case idle >= 2*time.Minute:
		if base < 60*time.Second {
			return 60 * time.Second
		}
	}
	return base
}

func (m *Manager) Start() {
	go func() {
		m.Refresh()
		for {
			timer := time.NewTimer(m.smartInterval())
			select {
			case <-m.stopCh:
				timer.Stop()
				return
			case <-m.refreshCh:
				timer.Stop()
				m.Refresh()
			case <-timer.C:
				m.Refresh()
			}
		}
	}()
}

func (m *Manager) TriggerRefresh() {
	select {
	case m.refreshCh <- struct{}{}:
	default:
	}
}

func (m *Manager) Stop() {
	select {
	case <-m.stopCh:
	default:
		close(m.stopCh)
	}
}

func (m *Manager) Snapshot() ([]DeviceBattery, time.Time) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	cp := make([]DeviceBattery, len(m.devices))
	copy(cp, m.devices)
	return cp, m.lastScan
}

// Reorder moves a device from fromIdx to toIdx, persists the custom order, and updates UI immediately.
func (m *Manager) Reorder(fromIdx, toIdx int) {
	m.mu.Lock()
	if fromIdx < 0 || fromIdx >= len(m.devices) || toIdx < 0 || toIdx >= len(m.devices) || fromIdx == toIdx {
		m.mu.Unlock()
		return
	}
	item := m.devices[fromIdx]
	without := append(append([]DeviceBattery(nil), m.devices[:fromIdx]...), m.devices[fromIdx+1:]...)
	reordered := make([]DeviceBattery, 0, len(m.devices))
	reordered = append(reordered, without[:toIdx]...)
	reordered = append(reordered, item)
	reordered = append(reordered, without[toIdx:]...)
	m.devices = reordered

	order := make([]string, len(reordered))
	for i, d := range reordered {
		order[i] = d.ID
	}
	onUpdate := m.onUpdate
	cp := make([]DeviceBattery, len(reordered))
	copy(cp, reordered)
	m.mu.Unlock()

	_ = m.cfg.SetDeviceOrder(order)
	if onUpdate != nil {
		onUpdate(cp)
	}
}

// Refresh scans all connected wireless devices and updates persistent state + alerts.
func (m *Manager) Refresh() []DeviceBattery {
	c := m.cfg.Get()
	endpoints, _ := hid.Enumerate()

	var found []DeviceBattery
	found = append(found, scanHIDDrivers(endpoints)...)
	found = append(found, scanXInput()...)

	// Merge Bluetooth PnP + BLE GATT (deduplicated by ID)
	seenBT := make(map[string]bool)
	for _, bt := range scanBluetoothPnP() {
		seenBT[bt.ID] = true
		found = append(found, bt)
	}
	for _, ble := range scanBLEGattBattery() {
		if !seenBT[ble.ID] {
			seenBT[ble.ID] = true
			found = append(found, ble)
		}
	}

	if c.ShowSystemBattery {
		found = append(found, scanSystemBattery()...)
	}

	// If an XInput gamepad is active, hide idle 8BitDo dongle placeholder to avoid duplicates
	hasActiveXInput := false
	for _, d := range found {
		if d.Protocol == "XInput" {
			hasActiveXInput = true
			break
		}
	}

	now := time.Now()
	var filtered []DeviceBattery
	var lowAlerts []DeviceBattery
	var fullAlerts []DeviceBattery
	stateDirty := false

	m.mu.Lock()
	for _, d := range found {
		if c.HiddenIDs[d.ID] {
			continue
		}
		if hasActiveXInput && d.Protocol == "8BitDo 2.4G" && d.Level < 0 {
			continue
		}
		if custom, ok := c.CustomNames[d.ID]; ok && strings.TrimSpace(custom) != "" {
			d.Name = strings.TrimSpace(custom)
		}

		// Persist last known battery across reboots, last charged time & compute EWMA discharge ETA
		sr := m.stateFile.recordSample(d.ID, d.Level, d.State, now)
		if sr.Dirty {
			stateDirty = true
		}
		if sr.LastKnown >= 0 {
			d.LastKnown = sr.LastKnown
		}
		if d.EstMinutes <= 0 && sr.EstMinutes > 0 {
			d.EstMinutes = sr.EstMinutes
		}
		if !sr.LastChargedAt.IsZero() {
			d.LastChargedAt = sr.LastChargedAt
		}

		// Auto-hide offline/sleeping devices after configured inactivity minutes
		if d.Level >= 0 {
			delete(m.firstSeenOffline, d.ID)
		} else if c.AutoHideOfflineMin > 0 && (d.State == StateOffline || d.State == StateSleeping) {
			limit := time.Duration(c.AutoHideOfflineMin) * time.Minute
			refTime := sr.LastActiveAt
			if refTime.IsZero() {
				first, ok := m.firstSeenOffline[d.ID]
				if !ok {
					m.firstSeenOffline[d.ID] = now
					refTime = now
				} else {
					refTime = first
				}
			}
			if now.Sub(refTime) >= limit {
				continue
			}
		}

		// Low battery alert edge trigger
		if c.LowBatteryAlert && d.Level >= 0 && d.State == StateDischarging {
			if d.Level <= c.LowBatteryPercent && !m.alertedLow[d.ID] {
				m.alertedLow[d.ID] = true
				lowAlerts = append(lowAlerts, d)
			} else if d.Level >= c.LowBatteryPercent+10 {
				m.alertedLow[d.ID] = false
			}
		} else if d.State == StateCharging || d.State == StateFull {
			m.alertedLow[d.ID] = false
		}

		// 100% Full charge alert edge trigger (only fires when transitioning from charging -> full/100%)
		if d.State == StateCharging && d.Level < 100 {
			m.wasCharging[d.ID] = true
			m.alertedFull[d.ID] = false
		} else if c.FullChargeAlert && (d.State == StateFull || (d.State == StateCharging && d.Level >= 100)) {
			if m.wasCharging[d.ID] && !m.alertedFull[d.ID] {
				m.alertedFull[d.ID] = true
				m.wasCharging[d.ID] = false
				fullAlerts = append(fullAlerts, d)
			}
		} else if d.State == StateDischarging && d.Level >= 0 && d.Level <= 95 {
			m.alertedFull[d.ID] = false
			m.wasCharging[d.ID] = false
		}

		filtered = append(filtered, d)
	}

	if stateDirty {
		saveStateFile(m.cfg.Dir(), m.stateFile)
	}

	// Build custom order lookup if user reordered devices
	orderIdx := make(map[string]int, len(c.DeviceOrder))
	for i, id := range c.DeviceOrder {
		orderIdx[id] = i
	}

	// Sort: honor explicit user DeviceOrder first; otherwise active live readings -> cached -> offline
	sort.Slice(filtered, func(i, j int) bool {
		oi, hasI := orderIdx[filtered[i].ID]
		oj, hasJ := orderIdx[filtered[j].ID]
		if hasI && hasJ {
			return oi < oj
		}
		if hasI != hasJ {
			return hasI
		}
		ri := sortRank(filtered[i])
		rj := sortRank(filtered[j])
		if ri != rj {
			return ri < rj
		}
		return strings.ToLower(filtered[i].Name) < strings.ToLower(filtered[j].Name)
	})

	m.devices = filtered
	m.lastScan = now
	onUpdate := m.onUpdate
	onLowAlert := m.onLowAlert
	onFullAlert := m.onFullAlert
	cp := make([]DeviceBattery, len(filtered))
	copy(cp, filtered)
	m.mu.Unlock()

	if onUpdate != nil {
		onUpdate(cp)
	}
	if onLowAlert != nil {
		for _, a := range lowAlerts {
			onLowAlert(a)
		}
	}
	if onFullAlert != nil {
		for _, a := range fullAlerts {
			onFullAlert(a)
		}
	}
	return cp
}

func sortRank(d DeviceBattery) int {
	if d.Level >= 0 {
		return 0
	}
	if d.LastKnown >= 0 {
		return 1
	}
	if d.State == StateSleeping || d.State == StateOffline {
		return 2
	}
	return 3
}

// FormatETA formats estimated remaining minutes cleanly (e.g., "~14h", "~45m").
func FormatETA(minutes int) string {
	if minutes <= 0 {
		return ""
	}
	if minutes < 60 {
		return fmt.Sprintf("~%dm", minutes)
	}
	hrs := float64(minutes) / 60.0
	if hrs < 10 {
		return fmt.Sprintf("~%.1fh", hrs)
	}
	return fmt.Sprintf("~%.0fh", hrs)
}

// LowestEffectiveLevel returns the lowest known battery percentage across devices, or -1 if none.
func LowestEffectiveLevel(devices []DeviceBattery) (int, bool) {
	lowest := 101
	anyCharging := false
	for _, d := range devices {
		lvl := d.EffectiveLevel()
		if lvl >= 0 {
			if lvl < lowest {
				lowest = lvl
			}
			if d.State == StateCharging {
				anyCharging = true
			}
		}
	}
	if lowest > 100 {
		return -1, false
	}
	return lowest, anyCharging
}

// TooltipSummary formats a concise Windows tray hover tooltip (max 127 chars).
func TooltipSummary(devices []DeviceBattery) string {
	tr := i18n.T()
	if len(devices) == 0 {
		return tr.TrayNoDevice
	}
	var lines []string
	for _, d := range devices {
		lvl := d.EffectiveLevel()
		shortName := d.Name
		if len(shortName) > 22 {
			shortName = shortName[:21] + "…"
		}
		if lvl >= 0 {
			suffix := ""
			if d.State == StateCharging {
				suffix = " ⚡"
			} else if d.Level < 0 {
				suffix = " (" + tr.Standby + ")"
			}
			lines = append(lines, fmt.Sprintf("%s: %d%%%s", shortName, lvl, suffix))
		} else {
			lines = append(lines, fmt.Sprintf("%s: —", shortName))
		}
	}
	out := strings.Join(lines, "\n")
	if len([]rune(out)) > 125 {
		r := []rune(out)
		out = string(r[:124]) + "…"
	}
	return out
}
