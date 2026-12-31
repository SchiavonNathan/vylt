//go:build windows

package media

import (
	"image"
	"image/color"
	"math"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	optimisticHoldWindow = 400 * time.Millisecond
	mediaDropGraceWindow = 2200 * time.Millisecond
	skipTransitionWindow = 3200 * time.Millisecond
	fastPollInterval     = 150 * time.Millisecond
	thumbRetryWindow     = 1200 * time.Millisecond
)

type cmdKind int

const (
	cmdPoll cmdKind = iota
	cmdPlayPause
	cmdNext
	cmdPrev
	cmdSeek
	cmdToggleShuffle
	cmdCycleRepeat
	cmdSetVolume
	cmdToggleMute
	cmdSetOutput
	cmdSetMicVolume
	cmdToggleMicMute
	cmdSetInput
	cmdSelectSession
	cmdSetAppVolume
	cmdToggleAppMute
)

type mediaCmd struct {
	kind      cmdKind
	sessionID string
	pos       time.Duration
	vol       float32
	outputID  string
	inputID   string
	appKey    string
}

// Manager polls Windows GSMTC sessions and Core Audio state on a dedicated MTA COM thread
// and delivers lightweight snapshots to the UI.
type Manager struct {
	mu         sync.RWMutex
	snap       Snapshot
	selectedID string
	demoMode   bool
	onChange   func(Snapshot)

	// Coalesced latest-value volume slots so high-frequency slider drags
	// update the UI optimistically at 0ms latency and apply only the newest
	// level to Windows Core Audio without queueing or stalling.
	pendingVol       float32
	hasPendingVol    bool
	pendingUnmute    bool
	lastVolSetAt     time.Time
	pendingMicVol    float32
	hasPendingMicVol bool
	pendingMicUnmute bool
	lastMicVolSetAt  time.Time
	pendingAppVol    map[string]float32
	lastAppVolSetAt  map[string]time.Time

	// Transient media transition hold: prevents the taskbar widget and flyout
	// from vanishing or flashing "No media" when apps (especially browsers like
	// Chrome/YouTube or Spotify) briefly drop or blank their GSMTC session while
	// skipping tracks or auto-advancing.
	mediaMissingSince time.Time
	lastSkipAt        time.Time
	lastSkipSessionID string
	lastSkipTrackKey  string
	fastPollUntil     time.Time

	volWakeCh   chan struct{}
	meterWakeCh chan struct{}
	cmdCh       chan mediaCmd
	stopCh      chan struct{}
	once        sync.Once

	// Real-time Core Audio peak meter values (0.0..1.0), updated at ~13 Hz only while needed.
	peakOutBits atomic.Uint32
	peakOutOK   atomic.Bool
	peakMicBits atomic.Uint32
	peakMicOK   atomic.Bool
	micMeterOn  atomic.Bool
}

func NewManager() *Manager {
	return &Manager{
		pendingAppVol:   make(map[string]float32),
		lastAppVolSetAt: make(map[string]time.Time),
		volWakeCh:       make(chan struct{}, 1),
		meterWakeCh:     make(chan struct{}, 1),
		cmdCh:           make(chan mediaCmd, 16),
		stopCh:          make(chan struct{}),
	}
}

// OutputPeak returns the latest real-time audio output peak (0.0..1.0) from Core Audio IAudioMeterInformation.
func (m *Manager) OutputPeak() (float32, bool) {
	if m == nil {
		return 0, false
	}
	if m.isDemo() {
		sn := m.Snapshot()
		if sn.Active != nil && sn.Active.Status == StatusPlaying && !sn.Muted {
			t := float64(time.Now().UnixMilli()) / 240.0
			v := float32(0.38 + 0.30*math.Sin(t) + 0.16*math.Sin(t*2.3+0.7))
			if v < 0.05 {
				v = 0.05
			}
			if v > 1 {
				v = 1
			}
			return v, true
		}
		return 0, false
	}
	if !m.peakOutOK.Load() {
		return 0, false
	}
	return math.Float32frombits(m.peakOutBits.Load()), true
}

// MicPeak returns the latest real-time microphone capture peak (0.0..1.0) from Core Audio IAudioMeterInformation.
func (m *Manager) MicPeak() (float32, bool) {
	if m == nil {
		return 0, false
	}
	if m.isDemo() {
		sn := m.Snapshot()
		if sn.MicMuted {
			return 0, true
		}
		t := float64(time.Now().UnixMilli()) / 190.0
		v := float32(0.24 + 0.22*math.Sin(t) + 0.14*math.Sin(t*2.7+1.1))
		if v < 0.02 {
			v = 0.02
		}
		if v > 1 {
			v = 1
		}
		return v, true
	}
	if !m.peakMicOK.Load() {
		return 0, false
	}
	return math.Float32frombits(m.peakMicBits.Load()), true
}

// SetMicMeterActive enables or disables high-frequency microphone peak polling (used when the Mic drawer is open).
func (m *Manager) SetMicMeterActive(active bool) {
	if m == nil {
		return
	}
	prev := m.micMeterOn.Swap(active)
	if prev != active {
		if !active {
			m.peakMicBits.Store(0)
			m.peakMicOK.Store(false)
		}
		select {
		case m.meterWakeCh <- struct{}{}:
		default:
		}
	}
}

func (m *Manager) SetDemoMode(enabled bool) {
	m.mu.Lock()
	m.demoMode = enabled
	if enabled {
		m.snap = buildDemoSnapshot(m.selectedID)
	}
	cb := m.onChange
	sn := cloneSnapshot(m.snap)
	m.mu.Unlock()
	if enabled && cb != nil {
		cb(sn)
	}
}

func (m *Manager) SetOnChange(fn func(Snapshot)) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

func cloneSnapshot(sn Snapshot) Snapshot {
	if sn.Active != nil {
		cp := *sn.Active
		sn.Active = &cp
	}
	if len(sn.Sessions) > 0 {
		cp := make([]SessionInfo, len(sn.Sessions))
		copy(cp, sn.Sessions)
		sn.Sessions = cp
	}
	if len(sn.Outputs) > 0 {
		cp := make([]AudioOutput, len(sn.Outputs))
		copy(cp, sn.Outputs)
		sn.Outputs = cp
	}
	if len(sn.Inputs) > 0 {
		cp := make([]AudioInput, len(sn.Inputs))
		copy(cp, sn.Inputs)
		sn.Inputs = cp
	}
	if len(sn.AppSessions) > 0 {
		cp := make([]AppAudioSession, len(sn.AppSessions))
		copy(cp, sn.AppSessions)
		sn.AppSessions = cp
	}
	return sn
}

func (m *Manager) Snapshot() Snapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return cloneSnapshot(m.snap)
}

func (m *Manager) Start() {
	go m.runLoop()
}

func (m *Manager) Stop() {
	m.once.Do(func() {
		close(m.stopCh)
	})
}

func (m *Manager) post(c mediaCmd) {
	select {
	case m.cmdCh <- c:
	default:
	}
}

func (m *Manager) TogglePlayPause() {
	if m.isDemo() {
		m.mu.Lock()
		if m.snap.Active != nil {
			nextActive := *m.snap.Active
			if nextActive.Status == StatusPlaying {
				nextActive.Position = nextActive.LivePosition(time.Now())
				nextActive.Status = StatusPaused
			} else {
				nextActive.Status = StatusPlaying
				nextActive.LastUpdated = time.Now()
			}
			m.snap.Active = &nextActive
			m.syncDemoActiveLocked()
		}
		cb, out := m.onChange, cloneSnapshot(m.snap)
		m.mu.Unlock()
		if cb != nil {
			cb(out)
		}
		return
	}
	m.mu.Lock()
	id := m.selectedID
	if m.snap.Active != nil {
		id = m.snap.Active.ID
	}
	m.clearSkipLocked()
	m.mu.Unlock()
	m.post(mediaCmd{kind: cmdPlayPause, sessionID: id})
}

func (m *Manager) Next() {
	if m.isDemo() {
		return
	}
	now := time.Now()
	m.mu.Lock()
	id := m.selectedID
	if m.snap.Active != nil {
		id = m.snap.Active.ID
	}
	m.noteSkipLocked(id, now)
	m.mu.Unlock()
	m.post(mediaCmd{kind: cmdNext, sessionID: id})
}

func (m *Manager) Prev() {
	if m.isDemo() {
		return
	}
	now := time.Now()
	m.mu.Lock()
	id := m.selectedID
	if m.snap.Active != nil {
		id = m.snap.Active.ID
	}
	m.noteSkipLocked(id, now)
	m.mu.Unlock()
	m.post(mediaCmd{kind: cmdPrev, sessionID: id})
}

func (m *Manager) Seek(pos time.Duration) {
	sn := m.Snapshot()
	if m.isDemo() {
		m.mu.Lock()
		if m.snap.Active != nil {
			nextActive := *m.snap.Active
			nextActive.Position = pos
			nextActive.LastUpdated = time.Now()
			m.snap.Active = &nextActive
			m.syncDemoActiveLocked()
		}
		cb, out := m.onChange, cloneSnapshot(m.snap)
		m.mu.Unlock()
		if cb != nil {
			cb(out)
		}
		return
	}
	id := sn.SelectedID
	if sn.Active != nil {
		id = sn.Active.ID
	}
	m.post(mediaCmd{kind: cmdSeek, sessionID: id, pos: pos})
}

func (m *Manager) ToggleShuffle() {
	sn := m.Snapshot()
	if m.isDemo() {
		m.mu.Lock()
		if m.snap.Active != nil {
			nextActive := *m.snap.Active
			nextActive.Shuffle = !nextActive.Shuffle
			m.snap.Active = &nextActive
			m.syncDemoActiveLocked()
		}
		cb, out := m.onChange, cloneSnapshot(m.snap)
		m.mu.Unlock()
		if cb != nil {
			cb(out)
		}
		return
	}
	id := sn.SelectedID
	if sn.Active != nil {
		id = sn.Active.ID
	}
	m.post(mediaCmd{kind: cmdToggleShuffle, sessionID: id})
}

func (m *Manager) CycleRepeat() {
	sn := m.Snapshot()
	if m.isDemo() {
		m.mu.Lock()
		if m.snap.Active != nil {
			nextActive := *m.snap.Active
			nextActive.Repeat = (nextActive.Repeat + 1) % 3
			m.snap.Active = &nextActive
			m.syncDemoActiveLocked()
		}
		cb, out := m.onChange, cloneSnapshot(m.snap)
		m.mu.Unlock()
		if cb != nil {
			cb(out)
		}
		return
	}
	id := sn.SelectedID
	if sn.Active != nil {
		id = sn.Active.ID
	}
	m.post(mediaCmd{kind: cmdCycleRepeat, sessionID: id})
}

func (m *Manager) signalVolumeWorker() {
	select {
	case m.volWakeCh <- struct{}{}:
	default:
	}
}

func (m *Manager) SetVolume(v float32) {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	m.mu.Lock()
	m.snap.Volume = v
	if v > 0 && m.snap.Muted {
		m.snap.Muted = false
		m.pendingUnmute = true
	}
	demo := m.demoMode
	if !demo {
		m.pendingVol = v
		m.hasPendingVol = true
		m.lastVolSetAt = time.Now()
	}
	cb, out := m.onChange, cloneSnapshot(m.snap)
	m.mu.Unlock()
	if demo {
		if cb != nil {
			cb(out)
		}
		return
	}
	m.signalVolumeWorker()
}

func (m *Manager) ToggleMute() {
	m.mu.Lock()
	m.snap.Muted = !m.snap.Muted
	m.pendingUnmute = false
	demo := m.demoMode
	if !demo {
		m.lastVolSetAt = time.Now()
	}
	cb, out := m.onChange, cloneSnapshot(m.snap)
	m.mu.Unlock()
	if demo {
		if cb != nil {
			cb(out)
		}
		return
	}
	m.post(mediaCmd{kind: cmdToggleMute})
}

func (m *Manager) SetOutput(outputID string) {
	if outputID == "" {
		return
	}
	m.mu.Lock()
	if len(m.snap.Outputs) > 0 {
		nextOutputs := make([]AudioOutput, len(m.snap.Outputs))
		copy(nextOutputs, m.snap.Outputs)
		for i := range nextOutputs {
			isDef := nextOutputs[i].ID == outputID
			nextOutputs[i].IsDefault = isDef
			if isDef {
				m.snap.OutputID = nextOutputs[i].ID
				m.snap.OutputName = nextOutputs[i].Name
			}
		}
		m.snap.Outputs = nextOutputs
	}
	demo := m.demoMode
	cb, out := m.onChange, cloneSnapshot(m.snap)
	m.mu.Unlock()
	if demo {
		if cb != nil {
			cb(out)
		}
		return
	}
	if cb != nil {
		cb(out)
	}
	m.post(mediaCmd{kind: cmdSetOutput, outputID: outputID})
}

// CycleOutput switches the Windows default audio output to the next active output in deterministic order.
func (m *Manager) CycleOutput() (AudioOutput, bool) {
	return m.CycleOutputFiltered(nil, nil)
}

// CycleOutputFiltered switches the Windows default audio output respecting user-favorited and hidden outputs:
//   - If at least 2 active outputs are favorited, cycles exclusively among favorited outputs.
//   - If 1 active output is favorited and it is not currently default, switches directly to it.
//   - Otherwise, excludes hidden outputs and cycles among the remaining visible outputs.
func (m *Manager) CycleOutputFiltered(favorites, hidden map[string]bool) (AudioOutput, bool) {
	sn := m.Snapshot()
	if len(sn.Outputs) == 0 {
		return AudioOutput{}, false
	}

	var favPool []AudioOutput
	var visPool []AudioOutput
	for _, o := range sn.Outputs {
		if favorites[o.ID] {
			favPool = append(favPool, o)
		}
		if !hidden[o.ID] {
			visPool = append(visPool, o)
		}
	}

	var pool []AudioOutput
	switch {
	case len(favPool) >= 2:
		pool = favPool
	case len(favPool) == 1 && favPool[0].ID != sn.OutputID && !favPool[0].IsDefault:
		m.SetOutput(favPool[0].ID)
		return favPool[0], true
	case len(visPool) >= 2:
		pool = visPool
	case len(visPool) == 1 && visPool[0].ID != sn.OutputID && !visPool[0].IsDefault:
		m.SetOutput(visPool[0].ID)
		return visPool[0], true
	default:
		pool = sn.Outputs
	}

	if len(pool) < 2 {
		if len(pool) == 1 {
			return pool[0], false
		}
		return AudioOutput{}, false
	}
	ordered := make([]AudioOutput, len(pool))
	copy(ordered, pool)
	sort.Slice(ordered, func(i, j int) bool {
		li := strings.ToLower(ordered[i].ShortName)
		lj := strings.ToLower(ordered[j].ShortName)
		if li != lj {
			return li < lj
		}
		return ordered[i].ID < ordered[j].ID
	})
	curIdx := -1
	for i, o := range ordered {
		if o.ID == sn.OutputID || o.IsDefault {
			curIdx = i
			break
		}
	}
	next := ordered[(curIdx+1)%len(ordered)]
	m.SetOutput(next.ID)
	return next, true
}

func (m *Manager) SetMicVolume(v float32) {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	m.mu.Lock()
	m.snap.MicVolume = v
	if v > 0 && m.snap.MicMuted {
		m.snap.MicMuted = false
		m.pendingMicUnmute = true
	}
	demo := m.demoMode
	if !demo {
		m.pendingMicVol = v
		m.hasPendingMicVol = true
		m.lastMicVolSetAt = time.Now()
	}
	cb, out := m.onChange, cloneSnapshot(m.snap)
	m.mu.Unlock()
	if demo {
		if cb != nil {
			cb(out)
		}
		return
	}
	m.signalVolumeWorker()
}

// ToggleMicMute toggles the default microphone capture mute state and returns the new state and active input name.
func (m *Manager) ToggleMicMute() (muted bool, inputName string) {
	m.mu.Lock()
	m.snap.MicMuted = !m.snap.MicMuted
	m.pendingMicUnmute = false
	muted = m.snap.MicMuted
	inputName = m.snap.InputName
	demo := m.demoMode
	if !demo {
		m.lastMicVolSetAt = time.Now()
	}
	cb, out := m.onChange, cloneSnapshot(m.snap)
	m.mu.Unlock()
	if cb != nil {
		cb(out)
	}
	if demo {
		return muted, inputName
	}
	m.post(mediaCmd{kind: cmdToggleMicMute})
	return muted, inputName
}

func (m *Manager) SetInput(inputID string) {
	if inputID == "" {
		return
	}
	m.mu.Lock()
	if len(m.snap.Inputs) > 0 {
		nextInputs := make([]AudioInput, len(m.snap.Inputs))
		copy(nextInputs, m.snap.Inputs)
		for i := range nextInputs {
			isDef := nextInputs[i].ID == inputID
			nextInputs[i].IsDefault = isDef
			if isDef {
				m.snap.InputID = nextInputs[i].ID
				m.snap.InputName = nextInputs[i].Name
			}
		}
		m.snap.Inputs = nextInputs
	}
	demo := m.demoMode
	cb, out := m.onChange, cloneSnapshot(m.snap)
	m.mu.Unlock()
	if cb != nil {
		cb(out)
	}
	if demo {
		return
	}
	m.post(mediaCmd{kind: cmdSetInput, inputID: inputID})
}

// CycleInput switches the Windows default microphone input to the next active input in deterministic order.
func (m *Manager) CycleInput() (AudioInput, bool) {
	sn := m.Snapshot()
	if len(sn.Inputs) < 2 {
		if len(sn.Inputs) == 1 {
			return sn.Inputs[0], false
		}
		return AudioInput{}, false
	}
	ordered := make([]AudioInput, len(sn.Inputs))
	copy(ordered, sn.Inputs)
	sort.Slice(ordered, func(i, j int) bool {
		li := strings.ToLower(ordered[i].ShortName)
		lj := strings.ToLower(ordered[j].ShortName)
		if li != lj {
			return li < lj
		}
		return ordered[i].ID < ordered[j].ID
	})
	curIdx := -1
	for i, in := range ordered {
		if in.ID == sn.InputID || in.IsDefault {
			curIdx = i
			break
		}
	}
	next := ordered[(curIdx+1)%len(ordered)]
	m.SetInput(next.ID)
	return next, true
}

func (m *Manager) SetAppVolume(appKey string, v float32) {
	if appKey == "" {
		return
	}
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	// Optimistically update local snapshot (copy-on-write slice) so slider dragging feels instantaneous
	m.mu.Lock()
	if len(m.snap.AppSessions) > 0 {
		nextApps := make([]AppAudioSession, len(m.snap.AppSessions))
		copy(nextApps, m.snap.AppSessions)
		for i := range nextApps {
			if nextApps[i].Key == appKey {
				nextApps[i].Volume = v
				if v > 0 {
					nextApps[i].Muted = false
				}
			}
		}
		m.snap.AppSessions = nextApps
	}
	demo := m.demoMode
	if !demo {
		if m.pendingAppVol == nil {
			m.pendingAppVol = make(map[string]float32)
		}
		if m.lastAppVolSetAt == nil {
			m.lastAppVolSetAt = make(map[string]time.Time)
		}
		m.pendingAppVol[appKey] = v
		m.lastAppVolSetAt[appKey] = time.Now()
	}
	cb, out := m.onChange, cloneSnapshot(m.snap)
	m.mu.Unlock()
	if demo {
		if cb != nil {
			cb(out)
		}
		return
	}
	m.signalVolumeWorker()
}

func (m *Manager) ToggleAppMute(appKey string) {
	if appKey == "" {
		return
	}
	m.mu.Lock()
	if len(m.snap.AppSessions) > 0 {
		nextApps := make([]AppAudioSession, len(m.snap.AppSessions))
		copy(nextApps, m.snap.AppSessions)
		for i := range nextApps {
			if nextApps[i].Key == appKey {
				nextApps[i].Muted = !nextApps[i].Muted
			}
		}
		m.snap.AppSessions = nextApps
	}
	demo := m.demoMode
	if !demo {
		if m.lastAppVolSetAt == nil {
			m.lastAppVolSetAt = make(map[string]time.Time)
		}
		m.lastAppVolSetAt[appKey] = time.Now()
	}
	cb, out := m.onChange, cloneSnapshot(m.snap)
	m.mu.Unlock()
	if demo {
		if cb != nil {
			cb(out)
		}
		return
	}
	m.post(mediaCmd{kind: cmdToggleAppMute, appKey: appKey})
}

func (m *Manager) SelectSession(sessionID string) {
	m.mu.Lock()
	m.selectedID = sessionID
	m.clearSkipLocked()
	m.mediaMissingSince = time.Time{}
	m.fastPollUntil = time.Time{}
	if m.demoMode {
		m.snap = buildDemoSnapshot(sessionID)
		cb, out := m.onChange, cloneSnapshot(m.snap)
		m.mu.Unlock()
		if cb != nil {
			cb(out)
		}
		return
	}
	m.mu.Unlock()
	m.post(mediaCmd{kind: cmdSelectSession, sessionID: sessionID})
}

// FocusActivePlayer brings the active media player's window to the foreground.
func (m *Manager) FocusActivePlayer() bool {
	if m == nil || m.isDemo() {
		return false
	}
	sn := m.Snapshot()
	if sn.Active == nil {
		return false
	}
	return FocusPlayerWindow(sn.Active.ID, sn.Active.AppName, sn.Active.Title)
}

func (m *Manager) isDemo() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.demoMode
}

func (m *Manager) syncDemoActiveLocked() {
	if m.snap.Active == nil || len(m.snap.Sessions) == 0 {
		return
	}
	nextSessions := make([]SessionInfo, len(m.snap.Sessions))
	copy(nextSessions, m.snap.Sessions)
	for i := range nextSessions {
		if nextSessions[i].ID == m.snap.Active.ID {
			nextSessions[i] = *m.snap.Active
		}
	}
	m.snap.Sessions = nextSessions
}

func (m *Manager) runLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Initialize WinRT + COM multithreaded apartment on this dedicated worker thread
	roHR, _, _ := procRoInitialize.Call(roInitMultithreaded)
	if roHR == 0 || roHR == 1 {
		defer procRoUninitialize.Call()
	} else {
		procCoInitializeEx.Call(0, 0) // COINIT_MULTITHREADED
	}

	client := newGSMTCClient()
	defer client.Close()

	epCache := &audioEndpointCache{dataFlow: eRender}
	defer epCache.close()

	micCache := &audioEndpointCache{dataFlow: eCapture}
	defer micCache.close()

	flushPendingVolumes := func() {
		for {
			m.mu.Lock()
			hasMaster := m.hasPendingVol
			masterVol := m.pendingVol
			masterUnmute := m.pendingUnmute
			m.hasPendingVol = false
			m.pendingUnmute = false

			hasMic := m.hasPendingMicVol
			micVol := m.pendingMicVol
			micUnmute := m.pendingMicUnmute
			m.hasPendingMicVol = false
			m.pendingMicUnmute = false

			var appUpdates map[string]float32
			if len(m.pendingAppVol) > 0 {
				appUpdates = m.pendingAppVol
				m.pendingAppVol = make(map[string]float32)
			}
			m.mu.Unlock()

			if !hasMaster && !hasMic && len(appUpdates) == 0 {
				return
			}
			if hasMaster {
				epCache.setVolume(masterVol, masterUnmute)
			}
			if hasMic {
				micCache.setVolume(micVol, micUnmute)
			}
			for k, v := range appUpdates {
				setAppSessionVolume(k, v)
			}
		}
	}

	pollOnce := func() {
		if m.isDemo() {
			return
		}
		m.mu.RLock()
		selID := m.selectedID
		m.mu.RUnlock()

		active, sessions := client.listSessions(selID)
		aud := queryAudioState()
		epCache.syncEndpointID(aud.outputID)
		micCache.syncEndpointID(aud.inputID)

		next := Snapshot{
			Active:      active,
			Sessions:    sessions,
			SelectedID:  selID,
			Volume:      aud.volume,
			Muted:       aud.muted,
			OutputID:    aud.outputID,
			OutputName:  aud.outputName,
			Outputs:     aud.outputs,
			MicVolume:   aud.micVolume,
			MicMuted:    aud.micMuted,
			InputID:     aud.inputID,
			InputName:   aud.inputName,
			Inputs:      aud.inputs,
			AppSessions: aud.appSessions,
			UpdatedAt:   time.Now(),
		}

		now := time.Now()
		m.mu.Lock()
		// Preserve in-flight or very recent optimistic volume edits so a slow background poll
		// never snaps a slider thumb backwards while the user is dragging.
		if m.hasPendingVol || (!m.lastVolSetAt.IsZero() && now.Sub(m.lastVolSetAt) < optimisticHoldWindow) {
			next.Volume = m.snap.Volume
			next.Muted = m.snap.Muted
		}
		if m.hasPendingMicVol || (!m.lastMicVolSetAt.IsZero() && now.Sub(m.lastMicVolSetAt) < optimisticHoldWindow) {
			next.MicVolume = m.snap.MicVolume
			next.MicMuted = m.snap.MicMuted
		}
		if len(next.AppSessions) > 0 && (len(m.pendingAppVol) > 0 || len(m.lastAppVolSetAt) > 0) {
			prevByKey := make(map[string]AppAudioSession, len(m.snap.AppSessions))
			for _, ps := range m.snap.AppSessions {
				prevByKey[ps.Key] = ps
			}
			for i := range next.AppSessions {
				k := next.AppSessions[i].Key
				_, isPending := m.pendingAppVol[k]
				lastAt := m.lastAppVolSetAt[k]
				if isPending || (!lastAt.IsZero() && now.Sub(lastAt) < optimisticHoldWindow) {
					if prev, ok := prevByKey[k]; ok {
						next.AppSessions[i].Volume = prev.Volume
						next.AppSessions[i].Muted = prev.Muted
					}
				}
			}
		}
		m.stabilizeMediaLocked(&next, now)
		changed := snapshotChanged(m.snap, next)
		m.snap = next
		cb := m.onChange
		var out Snapshot
		if changed && cb != nil {
			out = cloneSnapshot(next)
		}
		m.mu.Unlock()

		if changed && cb != nil {
			cb(out)
		}
	}

	var fastTimer *time.Timer
	var fastC <-chan time.Time
	stopFastTimer := func() {
		if fastTimer != nil {
			if !fastTimer.Stop() {
				select {
				case <-fastTimer.C:
				default:
				}
			}
		}
		fastC = nil
	}
	armFastPoll := func() {
		m.mu.RLock()
		until := m.fastPollUntil
		m.mu.RUnlock()
		if until.IsZero() || !time.Now().Before(until) {
			stopFastTimer()
			return
		}
		if fastTimer == nil {
			fastTimer = time.NewTimer(fastPollInterval)
		} else {
			if !fastTimer.Stop() {
				select {
				case <-fastTimer.C:
				default:
				}
			}
			fastTimer.Reset(fastPollInterval)
		}
		fastC = fastTimer.C
	}
	defer stopFastTimer()

	var meterTicker *time.Ticker
	var meterC <-chan time.Time
	stopMeterTicker := func() {
		if meterTicker != nil {
			meterTicker.Stop()
			meterTicker = nil
		}
		meterC = nil
	}
	syncMeterTicker := func() {
		if m.isDemo() {
			stopMeterTicker()
			return
		}
		m.mu.RLock()
		playing := m.snap.Active != nil && m.snap.Active.Status == StatusPlaying && !m.snap.Muted
		m.mu.RUnlock()
		wantMic := m.micMeterOn.Load()
		if playing || wantMic {
			if meterTicker == nil {
				meterTicker = time.NewTicker(75 * time.Millisecond)
				meterC = meterTicker.C
			}
		} else {
			stopMeterTicker()
			m.peakOutBits.Store(0)
			m.peakOutOK.Store(false)
			m.peakMicBits.Store(0)
			m.peakMicOK.Store(false)
		}
	}
	sampleMeters := func() {
		if m.isDemo() {
			return
		}
		m.mu.RLock()
		playing := m.snap.Active != nil && m.snap.Active.Status == StatusPlaying && !m.snap.Muted
		micMuted := m.snap.MicMuted
		m.mu.RUnlock()

		if playing {
			if p, ok := epCache.readPeak(); ok {
				m.peakOutBits.Store(math.Float32bits(p))
				m.peakOutOK.Store(true)
			} else {
				m.peakOutBits.Store(0)
				m.peakOutOK.Store(false)
			}
		} else {
			m.peakOutBits.Store(0)
			m.peakOutOK.Store(false)
		}

		if m.micMeterOn.Load() {
			if micMuted {
				m.peakMicBits.Store(0)
				m.peakMicOK.Store(true)
			} else if p, ok := micCache.readPeak(); ok {
				m.peakMicBits.Store(math.Float32bits(p))
				m.peakMicOK.Store(true)
			} else {
				m.peakMicBits.Store(0)
				m.peakMicOK.Store(false)
			}
		}
	}
	defer stopMeterTicker()

	pollOnce()
	armFastPoll()
	syncMeterTicker()

	ticker := time.NewTicker(1000 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-m.stopCh:
			return
		case <-m.volWakeCh:
			flushPendingVolumes()
		case <-m.meterWakeCh:
			syncMeterTicker()
			if meterC != nil {
				sampleMeters()
			}
		case <-meterC:
			sampleMeters()
		case <-fastC:
			fastC = nil
			flushPendingVolumes()
			pollOnce()
			armFastPoll()
			syncMeterTicker()
		case <-ticker.C:
			flushPendingVolumes()
			pollOnce()
			armFastPoll()
			syncMeterTicker()
		case cmd := <-m.cmdCh:
			flushPendingVolumes()
			switch cmd.kind {
			case cmdPlayPause:
				client.togglePlayPause(cmd.sessionID)
			case cmdNext:
				client.skipNext(cmd.sessionID)
			case cmdPrev:
				client.skipPrev(cmd.sessionID)
			case cmdSeek:
				client.seekTo(cmd.sessionID, cmd.pos)
			case cmdToggleShuffle:
				sn := m.Snapshot()
				cur := false
				if sn.Active != nil {
					cur = sn.Active.Shuffle
				}
				client.setShuffle(cmd.sessionID, !cur)
			case cmdCycleRepeat:
				sn := m.Snapshot()
				nextMode := RepeatList
				if sn.Active != nil {
					nextMode = (sn.Active.Repeat + 1) % 3
				}
				client.setRepeat(cmd.sessionID, nextMode)
			case cmdSetVolume:
				epCache.setVolume(cmd.vol, cmd.vol > 0)
			case cmdToggleMute:
				toggleSystemMute()
			case cmdSetOutput:
				setDefaultAudioEndpoint(cmd.outputID)
				epCache.invalidateEndpoint()
			case cmdSetMicVolume:
				micCache.setVolume(cmd.vol, cmd.vol > 0)
			case cmdToggleMicMute:
				toggleMicMute()
			case cmdSetInput:
				setDefaultAudioEndpoint(cmd.inputID)
				micCache.invalidateEndpoint()
			case cmdSetAppVolume:
				setAppSessionVolume(cmd.appKey, cmd.vol)
			case cmdToggleAppMute:
				toggleAppSessionMute(cmd.appKey)
			case cmdSelectSession:
				// handled by pollOnce via m.selectedID
			}
			time.Sleep(80 * time.Millisecond)
			flushPendingVolumes()
			pollOnce()
			armFastPoll()
			syncMeterTicker()
		}
	}
}

func trackIdentityKey(s *SessionInfo) string {
	if s == nil {
		return ""
	}
	return s.ID + "|" + strings.TrimSpace(s.Title) + "|" + strings.TrimSpace(s.Artist)
}

func sessionPresent(sessions []SessionInfo, id string) bool {
	if id == "" {
		return false
	}
	for i := range sessions {
		if sessions[i].ID == id {
			return true
		}
	}
	return false
}

func (m *Manager) noteSkipLocked(id string, now time.Time) {
	m.lastSkipAt = now
	m.lastSkipSessionID = id
	if m.snap.Active != nil && (id == "" || m.snap.Active.ID == id) {
		m.lastSkipTrackKey = trackIdentityKey(m.snap.Active)
	} else {
		m.lastSkipTrackKey = ""
	}
	until := now.Add(2500 * time.Millisecond)
	if m.fastPollUntil.Before(until) {
		m.fastPollUntil = until
	}
}

func (m *Manager) clearSkipLocked() {
	m.lastSkipAt = time.Time{}
	m.lastSkipSessionID = ""
	m.lastSkipTrackKey = ""
}

// stabilizeMediaLocked smooths over brief GSMTC dropouts, blank metadata, and
// StatusChanging frames that apps (especially browsers like Chrome/YouTube or
// Spotify) emit for 100ms-1500ms while switching tracks.
func (m *Manager) stabilizeMediaLocked(next *Snapshot, now time.Time) {
	prev := m.snap
	inSkip := !m.lastSkipAt.IsZero() && now.Sub(m.lastSkipAt) < skipTransitionWindow
	if !inSkip && !m.lastSkipAt.IsZero() {
		m.clearSkipLocked()
	}

	if !prev.HasMedia() || prev.Active == nil {
		m.mediaMissingSince = time.Time{}
		if next.HasMedia() && next.Active != nil && next.Active.Thumb == nil {
			until := now.Add(thumbRetryWindow)
			if m.fastPollUntil.Before(until) {
				m.fastPollUntil = until
			}
		}
		return
	}

	prevHadTitle := strings.TrimSpace(prev.Active.Title) != ""
	isGap := false

	switch {
	case !next.HasMedia() || next.Active == nil:
		isGap = true
	case next.Active.Status == StatusChanging || next.Active.Status == StatusOpened || next.Active.Status == StatusStopped:
		if strings.TrimSpace(next.Active.Title) == "" {
			isGap = true
		} else if inSkip && (m.lastSkipSessionID == "" || next.Active.ID == m.lastSkipSessionID) &&
			trackIdentityKey(next.Active) == m.lastSkipTrackKey {
			isGap = true
		}
	case next.Active.ID == prev.Active.ID && prevHadTitle && strings.TrimSpace(next.Active.Title) == "":
		isGap = true
	case inSkip && m.lastSkipSessionID != "" && next.Active.ID != m.lastSkipSessionID &&
		next.SelectedID != next.Active.ID && next.Active.Status != StatusPlaying:
		isGap = true
	case prev.Active.Status == StatusPlaying && next.Active.ID != prev.Active.ID &&
		next.SelectedID != next.Active.ID && next.Active.Status != StatusPlaying &&
		!sessionPresent(next.Sessions, prev.Active.ID):
		isGap = true
	}

	if isGap {
		if m.mediaMissingSince.IsZero() {
			m.mediaMissingSince = now
		}
		withinDropGrace := now.Sub(m.mediaMissingSince) < mediaDropGraceWindow
		withinSkipGrace := inSkip && now.Sub(m.lastSkipAt) < skipTransitionWindow
		if withinDropGrace || withinSkipGrace {
			held := *prev.Active
			next.Active = &held
			if len(next.Sessions) == 0 || !sessionPresent(next.Sessions, prev.Active.ID) {
				if len(prev.Sessions) > 0 {
					cp := make([]SessionInfo, len(prev.Sessions))
					copy(cp, prev.Sessions)
					next.Sessions = cp
				} else {
					next.Sessions = []SessionInfo{held}
				}
			}
			deadline := m.mediaMissingSince.Add(mediaDropGraceWindow)
			if withinSkipGrace {
				skipDeadline := m.lastSkipAt.Add(skipTransitionWindow)
				if skipDeadline.After(deadline) {
					deadline = skipDeadline
				}
			}
			if m.fastPollUntil.Before(deadline) {
				m.fastPollUntil = deadline
			}
			return
		}
		m.mediaMissingSince = time.Time{}
		m.clearSkipLocked()
		return
	}

	m.mediaMissingSince = time.Time{}

	if next.Active.Status == StatusChanging && prev.Active.Status == StatusPlaying && next.Active.ID == prev.Active.ID {
		next.Active.Status = StatusPlaying
	}

	curKey := trackIdentityKey(next.Active)
	prevKey := trackIdentityKey(prev.Active)

	if inSkip {
		if curKey != "" && curKey != m.lastSkipTrackKey && (m.lastSkipSessionID == "" || next.Active.ID == m.lastSkipSessionID) {
			m.clearSkipLocked()
			if next.Active.Thumb == nil {
				m.fastPollUntil = now.Add(thumbRetryWindow)
			} else {
				m.fastPollUntil = time.Time{}
			}
		}
	} else if curKey != "" && curKey != prevKey && next.Active.Thumb == nil {
		until := now.Add(thumbRetryWindow)
		if m.fastPollUntil.Before(until) {
			m.fastPollUntil = until
		}
	}
}

func snapshotChanged(a, b Snapshot) bool {
	if (a.Active == nil) != (b.Active == nil) {
		return true
	}
	if a.Active != nil && b.Active != nil {
		if a.Active.ID != b.Active.ID ||
			a.Active.Title != b.Active.Title ||
			a.Active.Artist != b.Active.Artist ||
			a.Active.Album != b.Active.Album ||
			a.Active.Status != b.Active.Status ||
			a.Active.Shuffle != b.Active.Shuffle ||
			a.Active.Repeat != b.Active.Repeat ||
			a.Active.Duration != b.Active.Duration ||
			a.Active.ThumbKey != b.Active.ThumbKey ||
			(a.Active.Thumb == nil) != (b.Active.Thumb == nil) {
			return true
		}
		// Refresh on playback progress ticks while playing
		if b.Active.Status == StatusPlaying {
			return true
		}
		if a.Active.Position != b.Active.Position {
			return true
		}
	}
	if len(a.Sessions) != len(b.Sessions) || len(a.Outputs) != len(b.Outputs) || len(a.Inputs) != len(b.Inputs) || len(a.AppSessions) != len(b.AppSessions) {
		return true
	}
	if a.Muted != b.Muted || a.OutputID != b.OutputID || math.Abs(float64(a.Volume-b.Volume)) > 0.005 {
		return true
	}
	if a.MicMuted != b.MicMuted || a.InputID != b.InputID || math.Abs(float64(a.MicVolume-b.MicVolume)) > 0.005 {
		return true
	}
	for i := range a.AppSessions {
		as, bs := a.AppSessions[i], b.AppSessions[i]
		if as.Key != bs.Key || as.Muted != bs.Muted || as.Active != bs.Active || math.Abs(float64(as.Volume-bs.Volume)) > 0.005 {
			return true
		}
	}
	return false
}

var (
	demoThumbOnce sync.Once
	demoThumbImg  *image.NRGBA
)

func buildDemoThumb() *image.NRGBA {
	demoThumbOnce.Do(func() {
		const sz = 96
		img := image.NewNRGBA(image.Rect(0, 0, sz, sz))
		for y := 0; y < sz; y++ {
			fy := float64(y) / float64(sz)
			for x := 0; x < sz; x++ {
				fx := float64(x) / float64(sz)
				// Synthwave purple -> magenta -> cyan gradient
				t := 0.55*fx + 0.45*fy
				r := uint8(36*(1-t) + 122*t)
				g := uint8(20*(1-t) + 38*(1-math.Abs(t-0.5)*2) + 163*t*0.7)
				b := uint8(98*(1-t) + 224*t)
				// Sun disc
				dx := float64(x) - 48
				dy := float64(y) - 38
				if dx*dx+dy*dy <= 21*21 && y < 60 {
					st := (float64(y) - 17) / 42.0
					if st < 0 {
						st = 0
					}
					if st > 1 {
						st = 1
					}
					r = uint8(252*(1-st) + 242*st)
					g = uint8(184*(1-st) + 64*st)
					b = uint8(64*(1-st) + 132*st)
				}
				// Dark horizon + neon cyan line
				if y >= 60 {
					r = uint8(float64(r)*0.22 + 10)
					g = uint8(float64(g)*0.22 + 14)
					b = uint8(float64(b)*0.28 + 28)
				}
				if y == 60 || y == 61 {
					r, g, b = 56, 189, 248
				}
				img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
			}
		}
		demoThumbImg = img
	})
	return demoThumbImg
}

func buildDemoSnapshot(selectedID string) Snapshot {
	now := time.Now()
	th := buildDemoThumb()
	s1 := SessionInfo{
		ID:          "Spotify.exe",
		AppName:     "Spotify",
		Title:       "Midnight City",
		Artist:      "M83",
		Album:       "Hurry Up, We're Dreaming",
		Status:      StatusPlaying,
		Position:    102 * time.Second,
		Duration:    243 * time.Second,
		LastUpdated: now,
		CanPlay:     true,
		CanPause:    true,
		CanNext:     true,
		CanPrev:     true,
		CanSeek:     true,
		CanShuffle:  true,
		CanRepeat:   true,
		Thumb:       th,
		ThumbKey:    "demo:m83",
	}
	s2 := SessionInfo{
		ID:          "chrome.exe",
		AppName:     "Chrome",
		Title:       "Lofi Hip Hop Radio",
		Artist:      "Lofi Girl",
		Album:       "YouTube",
		Status:      StatusPaused,
		Position:    45 * time.Minute,
		Duration:    0,
		LastUpdated: now,
		CanPlay:     true,
		CanPause:    true,
		CanNext:     true,
		CanPrev:     true,
		Thumb:       th,
		ThumbKey:    "demo:lofi",
	}
	active := s1
	if selectedID == s2.ID {
		active = s2
	}
	return Snapshot{
		Active:     &active,
		Sessions:   []SessionInfo{s1, s2},
		SelectedID: active.ID,
		Volume:     0.74,
		Muted:      false,
		OutputID:   "demo-v9",
		OutputName: "Headset (MCHOSE V9 PRO)",
		Outputs: []AudioOutput{
			{ID: "demo-v9", Name: "Headset (MCHOSE V9 PRO)", ShortName: "MCHOSE V9 PRO", IsDefault: true},
			{ID: "demo-edifier", Name: "Speakers (Edifier R1280DB)", ShortName: "Edifier R1280DB", IsDefault: false},
			{ID: "demo-mon", Name: "Monitor (LG UltraGear HDMI)", ShortName: "LG UltraGear HDMI", IsDefault: false},
			{ID: "demo-realtek", Name: "Realtek Digital Output", ShortName: "Realtek Digital Output", IsDefault: false},
			{ID: "demo-vb", Name: "CABLE Input (VB-Audio Virtual Cable)", ShortName: "VB-Audio Virtual Cable", IsDefault: false},
		},
		MicVolume: 0.82,
		MicMuted:  false,
		InputID:   "demo-mic-v9",
		InputName: "Microphone (MCHOSE V9 PRO)",
		Inputs: []AudioInput{
			{ID: "demo-mic-v9", Name: "Microphone (MCHOSE V9 PRO)", ShortName: "MCHOSE V9 PRO", IsDefault: true},
			{ID: "demo-mic-quad", Name: "Microphone (HyperX QuadCast S)", ShortName: "HyperX QuadCast S", IsDefault: false},
			{ID: "demo-mic-cam", Name: "Microphone (Logitech Brio)", ShortName: "Logitech Brio", IsDefault: false},
		},
		AppSessions: []AppAudioSession{
			{Key: "spotify", Name: "Spotify", Volume: 0.85, Muted: false, Active: true},
			{Key: "discord", Name: "Discord", Volume: 0.65, Muted: false, Active: true},
			{Key: "chrome", Name: "Chrome", Volume: 0.50, Muted: false, Active: true},
			{Key: "valorant", Name: "VALORANT", Volume: 0.72, Muted: false, Active: false},
			{Key: "system", Name: "System Sounds", Volume: 0.40, Muted: false, Active: false, System: true},
		},
		UpdatedAt: now,
	}
}
