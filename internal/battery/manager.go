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

type LowAlertEvent struct {
	Device DeviceBattery
	Tier   AlertTier
}

// HiddenDeviceInfo describes a user-hidden peripheral so Settings can restore devices individually.
type HiddenDeviceInfo struct {
	ID         string
	Name       string
	Type       DeviceType
	Connection string
}

type Manager struct {
	mu               sync.RWMutex
	cfg              *config.Store
	stateFile        *StateFile
	statusPath       string
	demoMode         bool
	devices          []DeviceBattery
	alertLatches     map[string]*AlertLatch
	snoozedUntil     map[string]time.Time
	alertedFull      map[string]bool
	wasCharging      map[string]bool
	firstSeenOffline map[string]time.Time
	stabilizer       *LevelStabilizer
	refreshPolicy    RefreshPolicy
	hidListener      *HIDEventListener
	bleWatcher       *BLEAdvertWatcher
	lastScan         time.Time
	onUpdate         func([]DeviceBattery)
	onLowAlert       func(DeviceBattery, AlertTier)
	onFullAlert      func(DeviceBattery)
	saveMu           sync.Mutex
	started          bool
	stopCh           chan struct{}
	refreshCh        chan struct{}
}

func NewManager(cfg *config.Store) *Manager {
	return &Manager{
		cfg:              cfg,
		stateFile:        loadStateFile(cfg.Dir()),
		statusPath:       StatusSnapshotPath(),
		alertLatches:     make(map[string]*AlertLatch),
		snoozedUntil:     make(map[string]time.Time),
		alertedFull:      make(map[string]bool),
		wasCharging:      make(map[string]bool),
		firstSeenOffline: make(map[string]time.Time),
		stabilizer:       NewLevelStabilizer(),
		refreshCh:        make(chan struct{}, 1),
	}
}

// SetDemoMode switches the manager to serve sample devices (for `--demo` UI testing & screenshots).
func (m *Manager) SetDemoMode(enabled bool) {
	m.mu.Lock()
	m.demoMode = enabled
	m.mu.Unlock()
}

// IsDemoMode reports whether demo mode is currently active.
func (m *Manager) IsDemoMode() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.demoMode
}

func (m *Manager) SetCallbacks(onUpdate func([]DeviceBattery), onLowAlert func(DeviceBattery, AlertTier), onFullAlert func(DeviceBattery)) {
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
	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return
	}
	m.started = true
	stopCh := make(chan struct{})
	m.stopCh = stopCh
	demo := m.demoMode
	m.refreshPolicy.StartBurst(RefreshStartup, nil)
	var hidL *HIDEventListener
	var bleW *BLEAdvertWatcher
	if !demo {
		hidL = NewHIDEventListener(func() {
			m.TriggerRefresh()
		})
		m.hidListener = hidL

		bleW = NewBLEAdvertWatcher(func() {
			m.TriggerRefresh()
		})
		m.bleWatcher = bleW
	}
	m.mu.Unlock()

	if hidL != nil {
		hidL.Start()
	}
	if bleW != nil {
		bleW.Start()
	}

	go func() {
		devs := m.Refresh()
		for {
			m.mu.Lock()
			burstDelay := m.refreshPolicy.NextDelay(devs)
			m.mu.Unlock()

			wait := m.smartInterval()
			if burstDelay > 0 && burstDelay < wait {
				wait = burstDelay
			}

			timer := time.NewTimer(wait)
			select {
			case <-stopCh:
				timer.Stop()
				return
			case <-m.refreshCh:
				timer.Stop()
				devs = m.Refresh()
			case <-timer.C:
				devs = m.Refresh()
			}
		}
	}()
}

// TriggerBurst initiates a short staggered re-poll burst (e.g. after resume or USB/BT arrival).
func (m *Manager) TriggerBurst(mode RefreshMode) {
	m.mu.Lock()
	cp := make([]DeviceBattery, len(m.devices))
	copy(cp, m.devices)
	m.refreshPolicy.StartBurst(mode, cp)
	hidL := m.hidListener
	m.mu.Unlock()
	if hidL != nil && mode == RefreshArrival {
		hidL.NotifyDevicesChanged()
	}
	m.TriggerRefresh()
}

func (m *Manager) TriggerRefresh() {
	select {
	case m.refreshCh <- struct{}{}:
	default:
	}
}

func (m *Manager) Stop() {
	m.mu.Lock()
	if !m.started {
		m.mu.Unlock()
		return
	}
	m.started = false
	ch := m.stopCh
	m.stopCh = nil
	hidL := m.hidListener
	m.hidListener = nil
	bleW := m.bleWatcher
	m.bleWatcher = nil
	m.mu.Unlock()

	if ch != nil {
		close(ch)
	}
	if hidL != nil {
		hidL.Stop()
	}
	if bleW != nil {
		bleW.Stop()
	}
	RemoveStatusSnapshot(m.statusPath)
}

// SnoozeDevice suppresses low-battery notifications for a device for the given duration.
func (m *Manager) SnoozeDevice(id string, d time.Duration) {
	if id == "" || d <= 0 {
		return
	}
	cid := id
	if m.cfg != nil {
		cid = m.cfg.ResolveCanonicalID(id)
	}
	m.mu.Lock()
	m.snoozedUntil[cid] = time.Now().Add(d)
	m.mu.Unlock()
}

// IsDeviceSnoozed returns true if low-battery notifications for id are currently snoozed.
func (m *Manager) IsDeviceSnoozed(id string) bool {
	cid := id
	if m.cfg != nil {
		cid = m.cfg.ResolveCanonicalID(id)
	}
	m.mu.RLock()
	until, ok := m.snoozedUntil[cid]
	m.mu.RUnlock()
	return ok && time.Now().Before(until)
}

func (m *Manager) Snapshot() ([]DeviceBattery, time.Time) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	cp := make([]DeviceBattery, len(m.devices))
	copy(cp, m.devices)
	return cp, m.lastScan
}

// HiddenDevices returns every user-hidden device ID resolved with its custom or last-known
// name, icon category, and transport so the Settings UI can unhide items one by one.
func (m *Manager) HiddenDevices() []HiddenDeviceInfo {
	if m == nil || m.cfg == nil {
		return nil
	}
	c := m.cfg.Get()
	if len(c.HiddenIDs) == 0 {
		return nil
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]HiddenDeviceInfo, 0, len(c.HiddenIDs))
	for id, hidden := range c.HiddenIDs {
		if !hidden {
			continue
		}
		info := HiddenDeviceInfo{
			ID:   id,
			Name: id,
			Type: TypeOther,
		}
		if m.stateFile != nil {
			if rec, ok := m.stateFile.Devices[id]; ok && rec != nil {
				if strings.TrimSpace(rec.Name) != "" {
					info.Name = strings.TrimSpace(rec.Name)
				}
				if rec.Type != "" {
					info.Type = rec.Type
				}
				info.Connection = rec.Connection
			}
		}
		if custom, ok := c.CustomNames[id]; ok && strings.TrimSpace(custom) != "" {
			info.Name = strings.TrimSpace(custom)
		}
		if iconOv := ParseDeviceType(m.cfg.CustomIcon(id)); iconOv != "" {
			info.Type = iconOv
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		ni := strings.ToLower(out[i].Name)
		nj := strings.ToLower(out[j].Name)
		if ni != nj {
			return ni < nj
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// BuildDiagnosticsReport builds a plain-text HID + Bluetooth + Snapshot diagnostics dump
// suitable for saving to diagnostics.txt from the Settings footer.
func (m *Manager) BuildDiagnosticsReport(version string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Vylt Diagnostics (%s) — %s\n\n", version, time.Now().Format(time.RFC3339))

	devs, _ := m.Snapshot()
	fmt.Fprintf(&sb, "Active devices (%d):\n", len(devs))
	for _, d := range devs {
		fmt.Fprintf(&sb, "  - %-32s | id=%s | type=%s | conn=%s | level=%d%% (last=%d%%) | state=%s | proto=%s\n",
			d.Name, d.ID, d.Type, d.Connection, d.Level, d.LastKnown, d.StatusLabel(), d.Protocol)
	}

	hidden := m.HiddenDevices()
	if len(hidden) > 0 {
		fmt.Fprintf(&sb, "\nHidden devices (%d):\n", len(hidden))
		for _, h := range hidden {
			fmt.Fprintf(&sb, "  - %-32s | id=%s | type=%s | conn=%s\n", h.Name, h.ID, h.Type, h.Connection)
		}
	}

	endpoints, failed, err := hid.EnumerateWithDiagnostics()
	if err != nil {
		fmt.Fprintf(&sb, "\nHID enumeration error: %v\n", err)
	} else {
		fmt.Fprintf(&sb, "\nHID endpoints (%d accessible, %d open failures):\n", len(endpoints), len(failed))
		for _, d := range endpoints {
			fmt.Fprintf(&sb, "  VID=%04X PID=%04X UP=0x%04X U=0x%04X In=%-4d Out=%-4d Feat=%-4d Mfg=[%s] Prod=[%s]\n",
				d.VendorID, d.ProductID, d.UsagePage, d.Usage,
				d.InputReportLen, d.OutputReportLen, d.FeatureReportLen,
				d.Manufacturer, d.Product)
		}
		if len(failed) > 0 {
			fmt.Fprintf(&sb, "\nHID open failures (%d):\n", len(failed))
			for _, p := range failed {
				fmt.Fprintf(&sb, "  - %s\n", p)
			}
		}
	}

	btLines := DiagnoseBluetooth()
	fmt.Fprintf(&sb, "\nBluetooth PnP / BLE GATT (%d):\n", len(btLines))
	for _, line := range btLines {
		fmt.Fprintf(&sb, "  %s\n", line)
	}
	return sb.String()
}

// BuildCompactDiagnosticsSummary builds a concise, deduplicated hardware summary suitable
// for pre-filling a GitHub "Device Support" issue body without exceeding browser URL limits.
func (m *Manager) BuildCompactDiagnosticsSummary(version string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Vylt: v%s\n", version)

	devs, _ := m.Snapshot()
	fmt.Fprintf(&sb, "Detected devices (%d):", len(devs))
	if len(devs) == 0 {
		sb.WriteString(" none\n")
	} else {
		sb.WriteString("\n")
		for _, d := range devs {
			fmt.Fprintf(&sb, "- %s (%s, %s, %d%%)\n", d.Name, d.Type, d.Connection, d.EffectiveLevel())
		}
	}

	endpoints, _, err := hid.EnumerateWithDiagnostics()
	if err == nil && len(endpoints) > 0 {
		type hidKey struct {
			vid uint16
			pid uint16
		}
		seen := make(map[hidKey]bool)
		var unique []string
		for _, d := range endpoints {
			k := hidKey{vid: d.VendorID, pid: d.ProductID}
			if seen[k] {
				continue
			}
			seen[k] = true
			label := strings.TrimSpace(strings.TrimSpace(d.Manufacturer) + " " + strings.TrimSpace(d.Product))
			if label == "" {
				label = "Unknown HID"
			}
			unique = append(unique, fmt.Sprintf("- VID=%04X PID=%04X (%s)", d.VendorID, d.ProductID, label))
			if len(unique) >= 18 {
				break
			}
		}
		if len(unique) > 0 {
			fmt.Fprintf(&sb, "\nUnique HID devices (%d):\n%s\n", len(unique), strings.Join(unique, "\n"))
		}
	}

	btLines := DiagnoseBluetooth()
	if len(btLines) > 0 {
		maxBT := len(btLines)
		if maxBT > 10 {
			maxBT = 10
		}
		fmt.Fprintf(&sb, "\nBluetooth (%d):\n", len(btLines))
		for i := 0; i < maxBT; i++ {
			fmt.Fprintf(&sb, "- %s\n", strings.TrimSpace(btLines[i]))
		}
	}
	return strings.TrimSpace(sb.String())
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

// Refresh scans all connected wireless devices and updates persistent state, status.json, and alerts.
func (m *Manager) Refresh() []DeviceBattery {
	c := m.cfg.Get()
	now := time.Now()

	m.mu.RLock()
	demo := m.demoMode
	m.mu.RUnlock()

	var found []DeviceBattery
	if demo {
		found = DemoDevices(now)
	} else {
		endpoints, _ := hid.Enumerate()

		hidDevs, claimedVidPids := scanHIDDriversWithClaimed(endpoints)
		found = append(found, hidDevs...)
		found = append(found, scanHIDGenericBattery(endpoints, claimedVidPids)...)
		found = append(found, scanXInput()...)

		// Track names reported by non-BT drivers so a dual-mode peripheral doesn't duplicate
		nonBTNames := make(map[string]bool)
		nonBTNorm := make(map[string]bool)
		for _, d := range found {
			nonBTNames[strings.ToLower(strings.TrimSpace(d.Name))] = true
			if norm := NormalizeDualModeName(d.Name); norm != "" {
				nonBTNorm[norm] = true
			}
		}

		// Merge Bluetooth PnP + BLE GATT (deduplicated by ContainerId / stable ID / normalized dual-mode name)
		seenBT := make(map[string]bool)
		for _, bt := range scanBluetoothPnP() {
			low := strings.ToLower(strings.TrimSpace(bt.Name))
			norm := NormalizeDualModeName(bt.Name)
			// Only auto-deduplicate by name if not explicitly linked (explicit links are merged below)
			if m.cfg.ResolveCanonicalID(bt.ID) == bt.ID && (nonBTNames[low] || (norm != "" && nonBTNorm[norm])) {
				continue
			}
			seenBT[bt.ID] = true
			found = append(found, bt)
		}
		for _, ble := range scanBLEGattBattery() {
			low := strings.ToLower(strings.TrimSpace(ble.Name))
			norm := NormalizeDualModeName(ble.Name)
			if seenBT[ble.ID] || (m.cfg.ResolveCanonicalID(ble.ID) == ble.ID && (nonBTNames[low] || (norm != "" && nonBTNorm[norm]))) {
				continue
			}
			seenBT[ble.ID] = true
			found = append(found, ble)
		}

		// Merge passive BLE advertisements (Google Fast Pair / Apple AirPods TWS L/R/Case)
		for _, adv := range scanBLEAdvertDevices(now) {
			if !seenBT[adv.ID] {
				seenBT[adv.ID] = true
				found = append(found, adv)
			}
		}

		if c.ShowSystemBattery {
			found = append(found, scanSystemBattery()...)
		}
	}

	// Merge explicitly linked dual-mode devices (2.4 GHz + BT / USB cable) into canonical entries
	found = MergeDualModeDevices(found, m.cfg)

	// If an XInput gamepad is active, hide idle 8BitDo dongle placeholder to avoid duplicates
	hasActiveXInput := false
	for _, d := range found {
		if d.Protocol == "XInput" {
			hasActiveXInput = true
			break
		}
	}

	var filtered []DeviceBattery
	var lowAlerts []LowAlertEvent
	var fullAlerts []DeviceBattery
	stateDirty := false

	liveNow := make(map[string]bool, len(found))
	for _, fd := range found {
		if fd.Level >= 0 {
			liveNow[fd.ID] = true
		}
	}

	m.mu.Lock()
	for _, d := range found {
		if m.stateFile.recordMeta(d.ID, d.Name, d.Type, d.Connection) {
			stateDirty = true
		}
		if c.HiddenIDs[d.ID] {
			continue
		}
		if hasActiveXInput && d.Protocol == "8BitDo 2.4G" && d.Level < 0 {
			continue
		}
		if custom, ok := c.CustomNames[d.ID]; ok && strings.TrimSpace(custom) != "" {
			d.Name = strings.TrimSpace(custom)
		}
		if iconOv := ParseDeviceType(m.cfg.CustomIcon(d.ID)); iconOv != "" {
			d.Type = iconOv
		}

		// Stabilize noisy voltage-based readings (e.g., coarse 10%-step headsets),
		// guard against bogus 0% active readings, and compensate for charging ADC jumps
		// before persisting history, evaluating alerts, or pushing updates to the UI.
		if !demo && m.stabilizer != nil {
			m.syncStabilizerHandoverLocked(d, liveNow, now)
			d.Level = m.stabilizer.Stabilize(d.ID, d.Level, d.State, now)
			if d.State == StateFull && d.Level >= 0 && d.Level < 100 {
				d.State = StateCharging
			}
			if d.Level >= 0 {
				d.LastKnown = d.Level
			}
		}

		// Persist last known battery across reboots & last charged time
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
		if d.DrainPctPerHr <= 0 && sr.DrainPctPerHr > 0 {
			d.DrainPctPerHr = sr.DrainPctPerHr
		}
		if len(d.DischargeTrace) == 0 && len(sr.DischargeTrace) > 0 {
			d.DischargeTrace = sr.DischargeTrace
		}
		if !sr.LastChargedAt.IsZero() {
			d.LastChargedAt = sr.LastChargedAt
		}
		if d.Level >= 0 {
			d.ConfirmedAt = now
		} else if !sr.LastActiveAt.IsZero() {
			d.ConfirmedAt = sr.LastActiveAt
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

		// Tiered low battery alerts (configured threshold -> 10% critical -> 5% emergency) with per-device override & snooze
		if d.State == StateCharging || d.State == StateFull {
			delete(m.snoozedUntil, d.ID)
		}
		threshold := m.cfg.EffectiveAlertThreshold(d.ID)
		if until, snoozed := m.snoozedUntil[d.ID]; snoozed {
			if now.Before(until) {
				threshold = -1
			} else {
				delete(m.snoozedUntil, d.ID)
			}
		}
		latch, ok := m.alertLatches[d.ID]
		if !ok {
			latch = &AlertLatch{}
			m.alertLatches[d.ID] = latch
		}
		if tier := EvaluateLowAlert(d, threshold, latch); tier != TierNone {
			lowAlerts = append(lowAlerts, LowAlertEvent{Device: d, Tier: tier})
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

	var stateData []byte
	if stateDirty && !demo {
		stateData, _ = marshalStateFile(m.stateFile)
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

	if len(stateData) > 0 {
		m.saveMu.Lock()
		_ = writeStateFileAtomic(m.cfg.Dir(), stateData)
		m.saveMu.Unlock()
	}

	// Write atomic status.json for external status bars/scripts
	snap := BuildStatusSnapshot(cp, "snapshot", c.LowBatteryPercent, c.PollIntervalSec, now)
	_ = WriteStatusSnapshotAtomic(m.statusPath, snap)

	if onUpdate != nil {
		onUpdate(cp)
	}
	if onLowAlert != nil {
		for _, ev := range lowAlerts {
			onLowAlert(ev.Device, ev.Tier)
		}
	}
	if onFullAlert != nil {
		for _, a := range fullAlerts {
			onFullAlert(a)
		}
	}
	return cp
}

const (
	preChargeSelfMaxAge = 30 * time.Minute
	preChargePeerMaxAge = 10 * time.Minute
)

// syncStabilizerHandoverLocked seeds pre-charge and post-charge context across restarts
// and across unlinked dongle<->cable PID swaps of the same vendor and device type
// (e.g., unplugging an 8K 2.4 GHz dongle and plugging the USB cable straight into the mouse).
// Caller must hold m.mu.
func (m *Manager) syncStabilizerHandoverLocked(d DeviceBattery, liveNow map[string]bool, now time.Time) {
	if m == nil || m.stabilizer == nil || d.ID == "" || d.Level < 0 {
		return
	}

	peerTypeMatches := func(peerID string) bool {
		if d.Type == "" || d.Type == TypeOther || m.stateFile == nil {
			return true
		}
		rec, ok := m.stateFile.Devices[peerID]
		if !ok || rec == nil || rec.Type == "" || rec.Type == TypeOther {
			return true
		}
		return rec.Type == d.Type
	}

	vidPrefix := ""
	if d.VID != 0 {
		p := fmt.Sprintf("hid:%04X:", d.VID)
		if strings.HasPrefix(d.ID, p) {
			vidPrefix = p
		}
	}

	// 1) Entering charging without an in-memory discharging baseline: seed from persisted
	// discharge state of the same device or a recently-active inactive same-VID peer.
	if (d.State == StateCharging || d.State == StateFull) && !m.stabilizer.HasLiveEntry(d.ID) {
		if m.stateFile != nil {
			if rec, ok := m.stateFile.Devices[d.ID]; ok && rec != nil && rec.LastKnown > 0 && len(rec.DischargeTrace) > 0 && !rec.LastSeenAt.IsZero() {
				if age := now.Sub(rec.LastSeenAt); age >= 0 && age <= preChargeSelfMaxAge {
					m.stabilizer.SeedDischargingBaseline(d.ID, rec.LastKnown, rec.LastSeenAt)
					return
				}
			}
		}
		if vidPrefix != "" {
			bestLvl, bestAt, ok := m.stabilizer.RecentPeerEntry(vidPrefix, d.ID, liveNow, false, now, preChargePeerMaxAge, peerTypeMatches)
			if m.stateFile != nil {
				for peerID, rec := range m.stateFile.Devices {
					if peerID == d.ID || !strings.HasPrefix(peerID, vidPrefix) || liveNow[peerID] {
						continue
					}
					if rec == nil || rec.LastKnown <= 0 || len(rec.DischargeTrace) == 0 || rec.LastSeenAt.IsZero() {
						continue
					}
					if !peerTypeMatches(peerID) {
						continue
					}
					age := now.Sub(rec.LastSeenAt)
					if age < 0 || age > preChargePeerMaxAge {
						continue
					}
					if !ok || rec.LastSeenAt.After(bestAt) {
						bestLvl = rec.LastKnown
						bestAt = rec.LastSeenAt
						ok = true
					}
				}
			}
			if ok && bestLvl > 0 {
				m.stabilizer.SeedDischargingBaseline(d.ID, bestLvl, bestAt)
			}
		}
		return
	}

	// 2) Returning to discharging on a dongle after charging on a same-VID wired peer:
	// notify stabilizer so the true post-charge resting OCV is accepted immediately.
	if d.State == StateDischarging && d.Level > 0 && vidPrefix != "" && m.stabilizer.HasLiveEntry(d.ID) {
		if peerLvl, peerAt, ok := m.stabilizer.RecentPeerEntry(vidPrefix, d.ID, liveNow, true, now, preChargePeerMaxAge, peerTypeMatches); ok {
			m.stabilizer.MarkPeerCharged(d.ID, peerLvl, peerAt)
		}
	}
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
		if r := []rune(shortName); len(r) > 22 {
			shortName = string(r[:21]) + "…"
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
