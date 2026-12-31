package study

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

// Manager is a thread-safe Pomodoro, task, and study-streak engine.
type Manager struct {
	mu      sync.RWMutex
	saveMu  sync.Mutex
	dataDir string

	nowFn       func() time.Time
	playChimeFn func(isBreak bool)

	settings     Settings
	phase        Phase
	running      bool
	remainingSec int
	totalSec     int
	cycleIndex   int

	tasks        []Task
	activeTaskID string
	history      map[string]DayRecord
	updatedAt    time.Time
	taskSeq      uint64

	focusSessionCommits int
	focusSessionRepo    string

	demoMode        bool
	onChange        func()
	onPhaseComplete func(PhaseCompleteEvent)

	stopCh  chan struct{}
	wg      sync.WaitGroup
	started bool
}

// NewManager creates a study Manager backed by <dataDir>/study.json (when dataDir != "").
func NewManager(dataDir string) *Manager {
	def := DefaultSettings()
	st := loadState(dataDir)

	m := &Manager{
		dataDir:      dataDir,
		nowFn:        time.Now,
		playChimeFn:  PlayChime,
		settings:     def,
		phase:        PhaseIdle,
		running:      false,
		remainingSec: def.FocusMin * 60,
		totalSec:     def.FocusMin * 60,
		cycleIndex:   1,
		tasks:        st.Tasks,
		activeTaskID: st.ActiveTaskID,
		history:      st.History,
		updatedAt:    time.Now(),
	}
	if m.history == nil {
		m.history = make(map[string]DayRecord)
	}
	if m.activeTaskID != "" && m.findTaskIndexLocked(m.activeTaskID) < 0 {
		m.activeTaskID = ""
	}
	return m
}

// Start launches the 1-second timer goroutine. Safe to call multiple times.
func (m *Manager) Start() {
	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return
	}
	m.started = true
	stopCh := make(chan struct{})
	m.stopCh = stopCh
	m.wg.Add(1)
	m.mu.Unlock()

	go m.loop(stopCh)
}

// Stop halts the background ticker goroutine and waits for it to exit.
// Safe to call multiple times.
func (m *Manager) Stop() {
	m.mu.Lock()
	if !m.started {
		m.mu.Unlock()
		return
	}
	m.started = false
	ch := m.stopCh
	m.stopCh = nil
	m.mu.Unlock()

	close(ch)
	m.wg.Wait()
}

func (m *Manager) loop(stopCh <-chan struct{}) {
	defer m.wg.Done()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			m.tick()
		}
	}
}

func (m *Manager) now() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

// SetOnChange registers a callback invoked whenever state changes.
func (m *Manager) SetOnChange(fn func()) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

// SetOnPhaseComplete registers a callback invoked when a focus or break phase finishes.
func (m *Manager) SetOnPhaseComplete(fn func(PhaseCompleteEvent)) {
	m.mu.Lock()
	m.onPhaseComplete = fn
	m.mu.Unlock()
}

// SetDemoMode toggles demo mode, returning realistic student preview data from Snapshot().
func (m *Manager) SetDemoMode(enabled bool) {
	m.mu.Lock()
	m.demoMode = enabled
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// IsDemoMode reports whether demo mode is currently enabled.
func (m *Manager) IsDemoMode() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.demoMode
}

// ApplySettings updates timer durations, goals, and behavior flags.
func (m *Manager) ApplySettings(s Settings) {
	norm := normalizeSettings(s)
	m.mu.Lock()
	m.settings = norm
	if m.cycleIndex < 1 {
		m.cycleIndex = 1
	} else if m.cycleIndex > m.settings.Cycles {
		m.cycleIndex = m.settings.Cycles
	}
	if m.phase == PhaseIdle {
		m.totalSec = m.settings.FocusMin * 60
		m.remainingSec = m.totalSec
	}
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ToggleStartPause starts focus if idle, pauses if running, or resumes if paused.
func (m *Manager) ToggleStartPause() {
	m.mu.Lock()
	if m.phase == PhaseIdle {
		m.phase = PhaseFocus
		m.totalSec = m.settings.FocusMin * 60
		m.remainingSec = m.totalSec
		m.running = true
		m.focusSessionCommits = 0
		m.focusSessionRepo = ""
	} else if m.running {
		m.running = false
	} else {
		if m.remainingSec <= 0 {
			m.remainingSec = m.totalSec
		}
		m.running = true
	}
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// StartFocus starts a fresh focus block immediately.
func (m *Manager) StartFocus() {
	m.mu.Lock()
	m.phase = PhaseFocus
	m.totalSec = m.settings.FocusMin * 60
	m.remainingSec = m.totalSec
	m.running = true
	m.focusSessionCommits = 0
	m.focusSessionRepo = ""
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// StartShortBreak starts a fresh short break immediately.
func (m *Manager) StartShortBreak() {
	m.mu.Lock()
	m.phase = PhaseShortBreak
	m.totalSec = m.settings.ShortBreakMin * 60
	m.remainingSec = m.totalSec
	m.running = true
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// StartLongBreak starts a fresh long break immediately.
func (m *Manager) StartLongBreak() {
	m.mu.Lock()
	m.phase = PhaseLongBreak
	m.totalSec = m.settings.LongBreakMin * 60
	m.remainingSec = m.totalSec
	m.running = true
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// Reset stops the timer and returns to PhaseIdle with FocusMin*60 ready.
func (m *Manager) Reset() {
	m.mu.Lock()
	m.phase = PhaseIdle
	m.running = false
	m.totalSec = m.settings.FocusMin * 60
	m.remainingSec = m.totalSec
	m.focusSessionCommits = 0
	m.focusSessionRepo = ""
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// SkipPhase advances to the next phase without recording an incomplete session.
func (m *Manager) SkipPhase() {
	m.mu.Lock()
	switch m.phase {
	case PhaseIdle:
		m.phase = PhaseFocus
		m.totalSec = m.settings.FocusMin * 60
	case PhaseFocus:
		if m.cycleIndex >= m.settings.Cycles {
			m.phase = PhaseLongBreak
			m.totalSec = m.settings.LongBreakMin * 60
		} else {
			m.phase = PhaseShortBreak
			m.totalSec = m.settings.ShortBreakMin * 60
		}
	case PhaseShortBreak:
		m.cycleIndex++
		if m.cycleIndex > m.settings.Cycles {
			m.cycleIndex = 1
		}
		m.phase = PhaseFocus
		m.totalSec = m.settings.FocusMin * 60
	case PhaseLongBreak:
		m.cycleIndex = 1
		m.phase = PhaseFocus
		m.totalSec = m.settings.FocusMin * 60
	}
	m.remainingSec = m.totalSec
	m.running = false
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ExtendFocus adds minutes to the current focus block, or starts a focus block
// of that length if currently idle or on a break.
func (m *Manager) ExtendFocus(minutes int) {
	if minutes <= 0 {
		return
	}
	addSec := minutes * 60
	m.mu.Lock()
	if m.phase == PhaseFocus {
		m.remainingSec += addSec
		m.totalSec += addSec
	} else {
		m.phase = PhaseFocus
		m.totalSec = addSec
		m.remainingSec = addSec
		m.running = true
		m.focusSessionCommits = 0
		m.focusSessionRepo = ""
	}
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// SelectPreset applies a built-in preset ("classic", "deep", "sprint").
// If currently idle, RemainingSec and TotalSec are updated immediately.
func (m *Manager) SelectPreset(presetID string) {
	spec, ok := PresetByID(presetID)
	if !ok {
		return
	}
	m.mu.Lock()
	m.settings.Preset = string(spec.ID)
	m.settings.FocusMin = spec.FocusMin
	m.settings.ShortBreakMin = spec.ShortBreakMin
	m.settings.LongBreakMin = spec.LongBreakMin
	m.settings.Cycles = spec.CyclesBeforeLong
	if m.cycleIndex > m.settings.Cycles {
		m.cycleIndex = 1
	}
	if m.phase == PhaseIdle {
		m.totalSec = m.settings.FocusMin * 60
		m.remainingSec = m.totalSec
	}
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// SetDND enables or disables Focus Do-Not-Disturb mode.
func (m *Manager) SetDND(enabled bool) {
	m.mu.Lock()
	m.settings.DNDEnabled = enabled
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// SetSound enables or disables completion chimes.
func (m *Manager) SetSound(enabled bool) {
	m.mu.Lock()
	m.settings.SoundEnabled = enabled
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// SetAutoStart enables or disables automatic transition to the next phase.
func (m *Manager) SetAutoStart(enabled bool) {
	m.mu.Lock()
	m.settings.AutoStartNext = enabled
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// SetCustomDurations applies custom focus (5..120 min) and short break (1..60 min) durations,
// switches the active preset to PresetCustom, and updates RemainingSec/TotalSec when idle
// or paused at the beginning of a phase.
func (m *Manager) SetCustomDurations(focusMin, shortBreakMin int) {
	if focusMin < 5 {
		focusMin = 5
	} else if focusMin > 120 {
		focusMin = 120
	}
	if shortBreakMin < 1 {
		shortBreakMin = 1
	} else if shortBreakMin > 60 {
		shortBreakMin = 60
	}

	m.mu.Lock()
	m.settings.Preset = string(PresetCustom)
	m.settings.FocusMin = focusMin
	m.settings.ShortBreakMin = shortBreakMin
	if m.phase == PhaseIdle {
		m.totalSec = focusMin * 60
		m.remainingSec = m.totalSec
	} else if !m.running && m.remainingSec == m.totalSec {
		switch m.phase {
		case PhaseFocus:
			m.totalSec = focusMin * 60
			m.remainingSec = m.totalSec
		case PhaseShortBreak:
			m.totalSec = shortBreakMin * 60
			m.remainingSec = m.totalSec
		}
	}
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// SetAmbient configures the procedural ambient sound mode and volume (0..100).
func (m *Manager) SetAmbient(mode string, volumePct int) {
	mode = NormalizeAmbientMode(mode)
	if volumePct < 0 {
		volumePct = 0
	} else if volumePct > 100 {
		volumePct = 100
	}

	m.mu.Lock()
	m.settings.AmbientMode = mode
	m.settings.AmbientVolume = volumePct
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// SetAutoMedia enables or disables automatic media control with focus transitions.
func (m *Manager) SetAutoMedia(enabled bool) {
	m.mu.Lock()
	m.settings.AutoMedia = enabled
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// SetFocusDucking enables or disables lowering background audio during focus sessions.
func (m *Manager) SetFocusDucking(enabled bool) {
	m.mu.Lock()
	m.settings.FocusDucking = enabled
	m.updatedAt = m.now()
	cb := m.onChange
	m.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// RecordFocusSessionCommits accumulates commits recorded during an active focus session.
func (m *Manager) RecordFocusSessionCommits(delta int, repo string) {
	if m == nil || delta <= 0 {
		return
	}
	repo = strings.TrimSpace(repo)
	m.mu.Lock()
	if m.phase == PhaseFocus && m.running {
		m.focusSessionCommits += delta
		if repo != "" {
			m.focusSessionRepo = repo
		}
	}
	m.mu.Unlock()
}

// AddTask appends a new study task, activates it if no task is active, and persists state.
func (m *Manager) AddTask(title, subject string, estPomodoros int) Task {
	return m.AddTaskWithLink(title, subject, estPomodoros, "", "")
}

// AddTaskWithLink appends a new study task optionally linked to an external reference/URL.
// If externalURL is non-empty and an undone task with the same ExternalURL already exists,
// that task is selected as active and returned without creating a duplicate.
func (m *Manager) AddTaskWithLink(title, subject string, estPomodoros int, externalRef, externalURL string) Task {
	title = strings.TrimSpace(title)
	subject = strings.TrimSpace(subject)
	externalRef = strings.TrimSpace(externalRef)
	externalURL = strings.TrimSpace(externalURL)
	if title == "" {
		return Task{}
	}
	if estPomodoros < 1 {
		estPomodoros = 1
	}

	m.mu.Lock()
	now := m.now()
	if externalURL != "" {
		for _, existing := range m.tasks {
			if !existing.Done && existing.ExternalURL == externalURL {
				m.activeTaskID = existing.ID
				m.updatedAt = now
				st := m.cloneStateLocked()
				cb := m.onChange
				m.mu.Unlock()

				m.persistState(st)
				if cb != nil {
					cb()
				}
				return existing
			}
		}
	}

	m.taskSeq++
	task := Task{
		ID:            fmt.Sprintf("task-%d-%d", now.UnixNano(), m.taskSeq),
		Title:         title,
		Subject:       subject,
		ExternalRef:   externalRef,
		ExternalURL:   externalURL,
		Done:          false,
		PomodorosDone: 0,
		PomodorosEst:  estPomodoros,
		CreatedAt:     now,
	}
	m.tasks = append(m.tasks, task)
	if m.activeTaskID == "" {
		m.activeTaskID = task.ID
	}
	m.updatedAt = now
	st := m.cloneStateLocked()
	cb := m.onChange
	m.mu.Unlock()

	m.persistState(st)
	if cb != nil {
		cb()
	}
	return task
}

// AddQuickPresetTask adds one of the built-in student starter tasks by index.
func (m *Manager) AddQuickPresetTask(index int) Task {
	if index < 0 || index >= len(quickTaskPresets) {
		return Task{}
	}
	p := quickTaskPresets[index]
	return m.AddTask(p.Title, p.Subject, p.PomodorosEst)
}

// ToggleTaskDone flips the Done state of a task and persists state.
func (m *Manager) ToggleTaskDone(id string) {
	m.mu.Lock()
	idx := m.findTaskIndexLocked(id)
	if idx < 0 {
		m.mu.Unlock()
		return
	}
	m.tasks[idx].Done = !m.tasks[idx].Done
	if m.tasks[idx].Done && m.activeTaskID == id {
		m.activeTaskID = m.firstUndoneTaskIDLocked()
	}
	m.updatedAt = m.now()
	st := m.cloneStateLocked()
	cb := m.onChange
	m.mu.Unlock()

	m.persistState(st)
	if cb != nil {
		cb()
	}
}

// SetActiveTask selects the task that receives completed Pomodoros (or clears it when id == "").
func (m *Manager) SetActiveTask(id string) {
	m.mu.Lock()
	if id == "" {
		m.activeTaskID = ""
	} else if m.findTaskIndexLocked(id) >= 0 {
		m.activeTaskID = id
	} else {
		m.mu.Unlock()
		return
	}
	m.updatedAt = m.now()
	st := m.cloneStateLocked()
	cb := m.onChange
	m.mu.Unlock()

	m.persistState(st)
	if cb != nil {
		cb()
	}
}

// RenameTask updates a task's title after trimming whitespace and persists state atomically.
// Returns false if newTitle is empty or the task ID is not found.
func (m *Manager) RenameTask(id, newTitle string) bool {
	newTitle = strings.TrimSpace(newTitle)
	if newTitle == "" {
		return false
	}

	m.mu.Lock()
	idx := m.findTaskIndexLocked(id)
	if idx < 0 {
		m.mu.Unlock()
		return false
	}
	m.tasks[idx].Title = newTitle
	m.updatedAt = m.now()
	st := m.cloneStateLocked()
	cb := m.onChange
	m.mu.Unlock()

	m.persistState(st)
	if cb != nil {
		cb()
	}
	return true
}

// DeleteTask removes a task by ID and persists state.
func (m *Manager) DeleteTask(id string) {
	m.mu.Lock()
	idx := m.findTaskIndexLocked(id)
	if idx < 0 {
		m.mu.Unlock()
		return
	}
	m.tasks = append(m.tasks[:idx], m.tasks[idx+1:]...)
	if m.activeTaskID == id {
		m.activeTaskID = ""
	}
	m.updatedAt = m.now()
	st := m.cloneStateLocked()
	cb := m.onChange
	m.mu.Unlock()

	m.persistState(st)
	if cb != nil {
		cb()
	}
}

// ClearCompletedTasks removes all tasks marked Done and persists state.
func (m *Manager) ClearCompletedTasks() {
	m.mu.Lock()
	kept := m.tasks[:0]
	changed := false
	for _, t := range m.tasks {
		if t.Done {
			changed = true
			if t.ID == m.activeTaskID {
				m.activeTaskID = ""
			}
			continue
		}
		kept = append(kept, t)
	}
	if !changed {
		m.mu.Unlock()
		return
	}
	m.tasks = kept
	m.updatedAt = m.now()
	st := m.cloneStateLocked()
	cb := m.onChange
	m.mu.Unlock()

	m.persistState(st)
	if cb != nil {
		cb()
	}
}

// IsDNDActive reports true when Do-Not-Disturb is enabled and a focus session is actively running.
func (m *Manager) IsDNDActive() bool {
	if m == nil {
		return false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.demoMode {
		return true
	}
	return m.settings.DNDEnabled && m.phase == PhaseFocus && m.running
}

// Snapshot returns an immutable copy of the current study state.
func (m *Manager) Snapshot() Snapshot {
	if m == nil {
		return Snapshot{}
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.demoMode {
		return DemoSnapshot()
	}

	now := m.now()
	todayKey := now.Format(dateLayout)
	todayRec := m.history[todayKey]

	var tasksCopy []Task
	activeTitle := ""
	if len(m.tasks) > 0 {
		tasksCopy = make([]Task, len(m.tasks))
		copy(tasksCopy, m.tasks)
		for _, t := range tasksCopy {
			if t.ID == m.activeTaskID {
				activeTitle = t.Title
				break
			}
		}
	}

	return Snapshot{
		Phase:           m.phase,
		Running:         m.running,
		RemainingSec:    m.remainingSec,
		TotalSec:        m.totalSec,
		CycleIndex:      m.cycleIndex,
		CyclesTotal:     m.settings.Cycles,
		Preset:          m.settings.Preset,
		FocusMin:        m.settings.FocusMin,
		ShortBreakMin:   m.settings.ShortBreakMin,
		LongBreakMin:    m.settings.LongBreakMin,
		TodaySessions:   todayRec.Sessions,
		TodayFocusMin:   todayRec.FocusMinutes,
		DailyGoal:       m.settings.DailyGoal,
		StreakDays:      ComputeStreakDays(m.history, now),
		Last7Days:       BuildLast7Days(m.history, now),
		Last28Days:      BuildLast28Days(m.history, now),
		Tasks:           tasksCopy,
		ActiveTaskID:    m.activeTaskID,
		ActiveTaskTitle: activeTitle,
		DNDActive:       m.settings.DNDEnabled && m.phase == PhaseFocus && m.running,
		DNDEnabled:      m.settings.DNDEnabled,
		SoundEnabled:    m.settings.SoundEnabled,
		AutoStartNext:   m.settings.AutoStartNext,
		MuteMicOnFocus:  m.settings.MuteMicOnFocus,
		AmbientMode:     m.settings.AmbientMode,
		AmbientVolume:   m.settings.AmbientVolume,
		AutoMedia:       m.settings.AutoMedia,
		FocusDucking:    m.settings.FocusDucking,
		UpdatedAt:       m.updatedAt,
	}
}

func (m *Manager) tick() {
	m.mu.Lock()
	if m.demoMode || !m.running || m.phase == PhaseIdle {
		m.mu.Unlock()
		return
	}

	now := m.now()
	m.remainingSec--
	m.updatedAt = now

	if m.remainingSec > 0 {
		cb := m.onChange
		m.mu.Unlock()
		if cb != nil {
			cb()
		}
		return
	}

	completedPhase := m.phase
	todayKey := now.Format(dateLayout)
	goalJustReached := false
	needSave := false
	var stToSave persistedState
	sessionCommits := 0
	sessionRepo := ""

	activeTitle := m.activeTaskTitleLocked()

	if completedPhase == PhaseFocus {
		sessionCommits = m.focusSessionCommits
		sessionRepo = m.focusSessionRepo
		m.focusSessionCommits = 0
		m.focusSessionRepo = ""

		focusMin := int(math.Round(float64(m.totalSec) / 60.0))
		if focusMin < 1 {
			focusMin = 1
		}
		rec := m.history[todayKey]
		prevSessions := rec.Sessions
		rec.Date = todayKey
		rec.Sessions++
		rec.FocusMinutes += focusMin
		m.history[todayKey] = rec
		pruneHistory(m.history, now)

		if m.settings.DailyGoal > 0 && prevSessions < m.settings.DailyGoal && rec.Sessions >= m.settings.DailyGoal {
			goalJustReached = true
		}

		if idx := m.findTaskIndexLocked(m.activeTaskID); idx >= 0 {
			if !m.tasks[idx].Done {
				m.tasks[idx].PomodorosDone++
			}
		}

		if m.cycleIndex >= m.settings.Cycles {
			m.phase = PhaseLongBreak
			m.totalSec = m.settings.LongBreakMin * 60
		} else {
			m.phase = PhaseShortBreak
			m.totalSec = m.settings.ShortBreakMin * 60
		}
		m.remainingSec = m.totalSec
		m.running = m.settings.AutoStartNext
		stToSave = m.cloneStateLocked()
		needSave = true
	} else {
		if completedPhase == PhaseLongBreak {
			m.cycleIndex = 1
		} else {
			m.cycleIndex++
			if m.cycleIndex > m.settings.Cycles {
				m.cycleIndex = 1
			}
		}
		m.phase = PhaseFocus
		m.totalSec = m.settings.FocusMin * 60
		m.remainingSec = m.totalSec
		m.running = m.settings.AutoStartNext
	}

	evt := PhaseCompleteEvent{
		CompletedPhase:         completedPhase,
		NextPhase:              m.phase,
		CompletedSessionsToday: m.history[todayKey].Sessions,
		DailyGoal:              m.settings.DailyGoal,
		ActiveTaskTitle:        activeTitle,
		GoalJustReached:        goalJustReached,
		SessionCommits:         sessionCommits,
		SessionRepo:            sessionRepo,
	}

	soundEnabled := m.settings.SoundEnabled
	playFn := m.playChimeFn
	onComplete := m.onPhaseComplete
	onChange := m.onChange
	m.mu.Unlock()

	if needSave {
		m.persistState(stToSave)
	}
	if soundEnabled && playFn != nil {
		playFn(completedPhase == PhaseFocus)
	}
	if onComplete != nil {
		onComplete(evt)
	}
	if onChange != nil {
		onChange()
	}
}

func (m *Manager) persistState(st persistedState) {
	if m.dataDir == "" {
		return
	}
	m.saveMu.Lock()
	defer m.saveMu.Unlock()
	_ = saveStateAtomic(m.dataDir, st)
}

func (m *Manager) cloneStateLocked() persistedState {
	var tasksCopy []Task
	if len(m.tasks) > 0 {
		tasksCopy = make([]Task, len(m.tasks))
		copy(tasksCopy, m.tasks)
	}
	histCopy := make(map[string]DayRecord, len(m.history))
	for k, v := range m.history {
		histCopy[k] = v
	}
	return persistedState{
		Tasks:        tasksCopy,
		ActiveTaskID: m.activeTaskID,
		History:      histCopy,
	}
}

func (m *Manager) findTaskIndexLocked(id string) int {
	if id == "" {
		return -1
	}
	for i, t := range m.tasks {
		if t.ID == id {
			return i
		}
	}
	return -1
}

func (m *Manager) firstUndoneTaskIDLocked() string {
	for _, t := range m.tasks {
		if !t.Done {
			return t.ID
		}
	}
	return ""
}

func (m *Manager) activeTaskTitleLocked() string {
	if idx := m.findTaskIndexLocked(m.activeTaskID); idx >= 0 {
		return m.tasks[idx].Title
	}
	return ""
}
