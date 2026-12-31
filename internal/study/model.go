package study

import (
	"fmt"
	"math"
	"time"
)

// Phase represents the current timer phase of the study Pomodoro engine.
type Phase string

const (
	PhaseIdle       Phase = "idle"
	PhaseFocus      Phase = "focus"
	PhaseShortBreak Phase = "short_break"
	PhaseLongBreak  Phase = "long_break"
)

// PresetID identifies a built-in or custom Pomodoro cadence.
type PresetID string

const (
	PresetClassic PresetID = "classic"
	PresetDeep    PresetID = "deep"
	PresetSprint  PresetID = "sprint"
	PresetCustom  PresetID = "custom"
)

// PresetSpec defines the timing parameters for a Pomodoro preset.
type PresetSpec struct {
	ID               PresetID `json:"id"`
	FocusMin         int      `json:"focus_min"`
	ShortBreakMin    int      `json:"short_break_min"`
	LongBreakMin     int      `json:"long_break_min"`
	CyclesBeforeLong int      `json:"cycles_before_long"`
}

var builtinPresets = []PresetSpec{
	{
		ID:               PresetClassic,
		FocusMin:         25,
		ShortBreakMin:    5,
		LongBreakMin:     15,
		CyclesBeforeLong: 4,
	},
	{
		ID:               PresetDeep,
		FocusMin:         50,
		ShortBreakMin:    10,
		LongBreakMin:     20,
		CyclesBeforeLong: 3,
	},
	{
		ID:               PresetSprint,
		FocusMin:         15,
		ShortBreakMin:    3,
		LongBreakMin:     10,
		CyclesBeforeLong: 4,
	},
}

// Presets returns a copy of all built-in Pomodoro presets.
func Presets() []PresetSpec {
	out := make([]PresetSpec, len(builtinPresets))
	copy(out, builtinPresets)
	return out
}

// PresetByID looks up a built-in preset by its string ID.
func PresetByID(id string) (PresetSpec, bool) {
	for _, p := range builtinPresets {
		if string(p.ID) == id {
			return p, true
		}
	}
	return PresetSpec{}, false
}

// Task represents a single study task tracked alongside Pomodoro sessions.
type Task struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	Subject       string    `json:"subject,omitempty"`
	ExternalRef   string    `json:"external_ref,omitempty"`
	ExternalURL   string    `json:"external_url,omitempty"`
	Done          bool      `json:"done"`
	PomodorosDone int       `json:"pomodoros_done"`
	PomodorosEst  int       `json:"pomodoros_est"`
	CreatedAt     time.Time `json:"created_at"`
}

// QuickTaskPreset defines a 1-click starter study task for students.
type QuickTaskPreset struct {
	Title        string
	Subject      string
	PomodorosEst int
}

var quickTaskPresets = []QuickTaskPreset{
	{Title: "Matemática · Exercícios", Subject: "Matemática", PomodorosEst: 2},
	{Title: "Redação · Rascunho e Revisão", Subject: "Redação", PomodorosEst: 2},
	{Title: "Inglês · Leitura e Vocabulário", Subject: "Inglês", PomodorosEst: 2},
	{Title: "Programação · Prática", Subject: "Programação", PomodorosEst: 3},
	{Title: "Física/Química · Lista", Subject: "Ciências", PomodorosEst: 2},
	{Title: "Revisão · Flashcards", Subject: "Revisão", PomodorosEst: 1},
}

// QuickPresetTasks returns a copy of the built-in quick task presets.
func QuickPresetTasks() []QuickTaskPreset {
	out := make([]QuickTaskPreset, len(quickTaskPresets))
	copy(out, quickTaskPresets)
	return out
}

// DayRecord summarizes completed focus activity for a single local calendar day.
type DayRecord struct {
	Date         string `json:"date"` // "2006-01-02"
	FocusMinutes int    `json:"focus_minutes"`
	Sessions     int    `json:"sessions"`
}

// PhaseCompleteEvent is emitted whenever a focus or break phase reaches 00:00.
type PhaseCompleteEvent struct {
	CompletedPhase         Phase
	NextPhase              Phase
	CompletedSessionsToday int
	DailyGoal              int
	ActiveTaskTitle        string
	GoalJustReached        bool
	SessionCommits         int
	SessionRepo            string
}

// Settings configures the study Manager without coupling to internal/config.
type Settings struct {
	Preset         string `json:"preset"`
	FocusMin       int    `json:"focus_min"`
	ShortBreakMin  int    `json:"short_break_min"`
	LongBreakMin   int    `json:"long_break_min"`
	Cycles         int    `json:"cycles"`
	DailyGoal      int    `json:"daily_goal"`
	AutoStartNext  bool   `json:"auto_start_next"`
	SoundEnabled   bool   `json:"sound_enabled"`
	DNDEnabled     bool   `json:"dnd_enabled"`
	MuteMicOnFocus bool   `json:"mute_mic_on_focus"`
	AmbientMode    string `json:"ambient_mode"`
	AmbientVolume  int    `json:"ambient_volume"`
	AutoMedia      bool   `json:"auto_media"`
	FocusDucking   bool   `json:"focus_ducking"`
}

// DefaultSettings returns balanced defaults suited for students (Classic 25/5/15).
func DefaultSettings() Settings {
	return Settings{
		Preset:         string(PresetClassic),
		FocusMin:       25,
		ShortBreakMin:  5,
		LongBreakMin:   15,
		Cycles:         4,
		DailyGoal:      4,
		AutoStartNext:  false,
		SoundEnabled:   true,
		DNDEnabled:     true,
		MuteMicOnFocus: false,
		AmbientMode:    AmbientOff,
		AmbientVolume:  35,
		AutoMedia:      false,
		FocusDucking:   false,
	}
}

func normalizeSettings(s Settings) Settings {
	def := DefaultSettings()
	if spec, ok := PresetByID(s.Preset); ok {
		if s.FocusMin <= 0 {
			s.FocusMin = spec.FocusMin
		}
		if s.ShortBreakMin <= 0 {
			s.ShortBreakMin = spec.ShortBreakMin
		}
		if s.LongBreakMin <= 0 {
			s.LongBreakMin = spec.LongBreakMin
		}
		if s.Cycles <= 0 {
			s.Cycles = spec.CyclesBeforeLong
		}
	} else if s.Preset != string(PresetCustom) {
		s.Preset = def.Preset
	}

	if s.FocusMin <= 0 {
		s.FocusMin = def.FocusMin
	}
	if s.FocusMin > 180 {
		s.FocusMin = 180
	}
	if s.ShortBreakMin <= 0 {
		s.ShortBreakMin = def.ShortBreakMin
	}
	if s.ShortBreakMin > 60 {
		s.ShortBreakMin = 60
	}
	if s.LongBreakMin <= 0 {
		s.LongBreakMin = def.LongBreakMin
	}
	if s.LongBreakMin > 90 {
		s.LongBreakMin = 90
	}
	if s.Cycles <= 0 {
		s.Cycles = def.Cycles
	}
	if s.Cycles > 12 {
		s.Cycles = 12
	}
	if s.DailyGoal <= 0 {
		s.DailyGoal = def.DailyGoal
	}
	if s.DailyGoal > 24 {
		s.DailyGoal = 24
	}
	s.AmbientMode = NormalizeAmbientMode(s.AmbientMode)
	if s.AmbientVolume < 0 {
		s.AmbientVolume = 0
	} else if s.AmbientVolume > 100 {
		s.AmbientVolume = 100
	}
	return s
}

// Snapshot is an immutable point-in-time view of the study timer, tasks, and statistics.
type Snapshot struct {
	Phase        Phase `json:"phase"`
	Running      bool  `json:"running"`
	RemainingSec int   `json:"remaining_sec"`
	TotalSec     int   `json:"total_sec"`
	CycleIndex   int   `json:"cycle_index"`
	CyclesTotal  int   `json:"cycles_total"`

	Preset        string `json:"preset"`
	FocusMin      int    `json:"focus_min"`
	ShortBreakMin int    `json:"short_break_min"`
	LongBreakMin  int    `json:"long_break_min"`

	TodaySessions int         `json:"today_sessions"`
	TodayFocusMin int         `json:"today_focus_min"`
	DailyGoal     int         `json:"daily_goal"`
	StreakDays    int         `json:"streak_days"`
	Last7Days     []DayRecord `json:"last_7_days"`
	Last28Days    []DayRecord `json:"last_28_days,omitempty"`

	Tasks           []Task `json:"tasks"`
	ActiveTaskID    string `json:"active_task_id,omitempty"`
	ActiveTaskTitle string `json:"active_task_title,omitempty"`

	DNDActive      bool   `json:"dnd_active"`
	DNDEnabled     bool   `json:"dnd_enabled"`
	SoundEnabled   bool   `json:"sound_enabled"`
	AutoStartNext  bool   `json:"auto_start_next"`
	MuteMicOnFocus bool   `json:"mute_mic_on_focus"`
	AmbientMode    string `json:"ambient_mode"`
	AmbientVolume  int    `json:"ambient_volume"`
	AutoMedia      bool   `json:"auto_media"`
	FocusDucking   bool   `json:"focus_ducking"`

	UpdatedAt time.Time `json:"updated_at"`
}

// Progress returns elapsed progress within the current phase in [0, 1].
func (s Snapshot) Progress() float64 {
	if s.TotalSec <= 0 {
		return 0
	}
	elapsed := float64(s.TotalSec-s.RemainingSec) / float64(s.TotalSec)
	if math.IsNaN(elapsed) || math.IsInf(elapsed, 0) || elapsed < 0 {
		return 0
	}
	if elapsed > 1 {
		return 1
	}
	return elapsed
}

// FormattedTime formats RemainingSec as MM:SS (e.g. "25:00").
func (s Snapshot) FormattedTime() string {
	sec := s.RemainingSec
	if sec < 0 {
		sec = 0
	}
	m := sec / 60
	r := sec % 60
	return fmt.Sprintf("%02d:%02d", m, r)
}

// DisplayKey returns a compact string representing the values rendered on the taskbar
// widget so callers can skip redundant redraws when nothing visually changed.
func (s Snapshot) DisplayKey() string {
	return fmt.Sprintf("%s|%t|%d|%d|%d|%d|%d|%d|%d|%t|%s",
		s.Phase,
		s.Running,
		s.RemainingSec,
		s.TotalSec,
		s.CycleIndex,
		s.CyclesTotal,
		s.TodaySessions,
		s.DailyGoal,
		s.StreakDays,
		s.DNDActive,
		s.ActiveTaskID,
	)
}

// FormatOneLine returns a concise single-line summary of the current study state.
func FormatOneLine(s Snapshot) string {
	var label string
	switch s.Phase {
	case PhaseFocus:
		if s.Running {
			label = "Focus"
		} else {
			label = "Focus (Paused)"
		}
	case PhaseShortBreak:
		if s.Running {
			label = "Short Break"
		} else {
			label = "Short Break (Paused)"
		}
	case PhaseLongBreak:
		if s.Running {
			label = "Long Break"
		} else {
			label = "Long Break (Paused)"
		}
	default:
		label = "Idle"
	}

	out := fmt.Sprintf("Study %s %s (%d/%d", label, s.FormattedTime(), s.TodaySessions, s.DailyGoal)
	if s.StreakDays > 0 {
		out += fmt.Sprintf(" · %dd streak", s.StreakDays)
	}
	out += ")"
	if s.ActiveTaskTitle != "" {
		out += " — " + s.ActiveTaskTitle
	}
	return out
}

// DemoSnapshot returns realistic student study data for UI preview and demo mode.
func DemoSnapshot() Snapshot {
	now := time.Now()
	sample28Mins := []int{
		50, 25, 0, 75, 50, 25, 0,
		25, 50, 75, 0, 50, 100, 50,
		0, 25, 50, 75, 25, 50, 0,
		25, 0, 50, 75, 50, 100, 85,
	}
	sample28Sess := []int{
		2, 1, 0, 3, 2, 1, 0,
		1, 2, 3, 0, 2, 4, 2,
		0, 1, 2, 3, 1, 2, 0,
		1, 0, 2, 3, 2, 4, 3,
	}
	last28Records := make([]DayRecord, 28)
	for i := 0; i < 28; i++ {
		d := now.AddDate(0, 0, -(27 - i))
		last28Records[i] = DayRecord{
			Date:         d.Format(dateLayout),
			FocusMinutes: sample28Mins[i],
			Sessions:     sample28Sess[i],
		}
	}
	dayRecords := make([]DayRecord, 7)
	copy(dayRecords, last28Records[21:])

	tasks := []Task{
		{
			ID:            "demo-task-1",
			Title:         "Matemática · Funções",
			Subject:       "Matemática",
			Done:          false,
			PomodorosDone: 2,
			PomodorosEst:  3,
			CreatedAt:     now.Add(-2 * time.Hour),
		},
		{
			ID:            "demo-task-2",
			Title:         "Redação · Revisão",
			Subject:       "Redação",
			Done:          true,
			PomodorosDone: 1,
			PomodorosEst:  1,
			CreatedAt:     now.Add(-90 * time.Minute),
		},
		{
			ID:            "demo-task-3",
			Title:         "Inglês · Leitura",
			Subject:       "Inglês",
			Done:          false,
			PomodorosDone: 0,
			PomodorosEst:  2,
			CreatedAt:     now.Add(-45 * time.Minute),
		},
	}

	return Snapshot{
		Phase:           PhaseFocus,
		Running:         true,
		RemainingSec:    18*60 + 42,
		TotalSec:        25 * 60,
		CycleIndex:      3,
		CyclesTotal:     4,
		Preset:          string(PresetClassic),
		FocusMin:        25,
		ShortBreakMin:   5,
		LongBreakMin:    15,
		TodaySessions:   3,
		TodayFocusMin:   85,
		DailyGoal:       4,
		StreakDays:      5,
		Last7Days:       dayRecords,
		Last28Days:      last28Records,
		Tasks:           tasks,
		ActiveTaskID:    tasks[0].ID,
		ActiveTaskTitle: tasks[0].Title,
		DNDActive:       true,
		DNDEnabled:      true,
		SoundEnabled:    true,
		AutoStartNext:   false,
		MuteMicOnFocus:  false,
		AmbientMode:     AmbientOff,
		AmbientVolume:   35,
		AutoMedia:       false,
		FocusDucking:    false,
		UpdatedAt:       now,
	}
}
