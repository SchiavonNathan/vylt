package study

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPresetsAndSelectPreset(t *testing.T) {
	all := Presets()
	if len(all) != 3 {
		t.Fatalf("expected 3 built-in presets, got %d", len(all))
	}

	m := NewManager("")
	m.SelectPreset(string(PresetDeep))
	sn := m.Snapshot()
	if sn.Preset != string(PresetDeep) || sn.FocusMin != 50 || sn.ShortBreakMin != 10 || sn.LongBreakMin != 20 || sn.CyclesTotal != 3 {
		t.Fatalf("unexpected deep preset snapshot: %+v", sn)
	}
	if sn.RemainingSec != 50*60 || sn.TotalSec != 50*60 {
		t.Fatalf("expected idle timer updated to 50m, got %d/%d", sn.RemainingSec, sn.TotalSec)
	}

	m.SelectPreset(string(PresetSprint))
	sn = m.Snapshot()
	if sn.Preset != string(PresetSprint) || sn.FocusMin != 15 || sn.ShortBreakMin != 3 || sn.LongBreakMin != 10 || sn.CyclesTotal != 4 {
		t.Fatalf("unexpected sprint preset snapshot: %+v", sn)
	}
	if sn.RemainingSec != 15*60 {
		t.Fatalf("expected idle timer updated to 15m, got %d", sn.RemainingSec)
	}

	// Unknown preset should be ignored cleanly.
	m.SelectPreset("nonexistent")
	if m.Snapshot().Preset != string(PresetSprint) {
		t.Fatalf("unknown preset should not overwrite current preset")
	}
}

func TestTimerControlsStartPauseResetSkipExtend(t *testing.T) {
	m := NewManager("")
	m.playChimeFn = func(bool) {}

	// Idle -> Start via ToggleStartPause
	m.ToggleStartPause()
	sn := m.Snapshot()
	if sn.Phase != PhaseFocus || !sn.Running || sn.RemainingSec != 25*60 {
		t.Fatalf("expected running focus 25:00, got %+v", sn)
	}
	if !m.IsDNDActive() || !sn.DNDActive {
		t.Fatalf("expected DND active during running focus")
	}

	// Pause
	m.ToggleStartPause()
	sn = m.Snapshot()
	if sn.Running || sn.Phase != PhaseFocus {
		t.Fatalf("expected paused focus, got %+v", sn)
	}
	if m.IsDNDActive() || sn.DNDActive {
		t.Fatalf("expected DND inactive while paused")
	}

	// Resume
	m.ToggleStartPause()
	if !m.Snapshot().Running {
		t.Fatalf("expected resumed focus")
	}

	// ExtendFocus while in focus adds minutes to RemainingSec & TotalSec
	m.ExtendFocus(5)
	sn = m.Snapshot()
	if sn.RemainingSec != 30*60 || sn.TotalSec != 30*60 {
		t.Fatalf("expected 30m after +5m extend, got %d/%d", sn.RemainingSec, sn.TotalSec)
	}

	// SkipPhase from focus goes to short break without counting a session
	m.SkipPhase()
	sn = m.Snapshot()
	if sn.Phase != PhaseShortBreak || sn.Running || sn.TodaySessions != 0 {
		t.Fatalf("expected paused short break with 0 sessions, got %+v", sn)
	}

	// ExtendFocus from break starts focus immediately with that duration
	m.ExtendFocus(10)
	sn = m.Snapshot()
	if sn.Phase != PhaseFocus || !sn.Running || sn.RemainingSec != 10*60 || sn.TotalSec != 10*60 {
		t.Fatalf("expected running 10m focus from break extend, got %+v", sn)
	}

	// Reset returns to Idle with FocusMin*60
	m.Reset()
	sn = m.Snapshot()
	if sn.Phase != PhaseIdle || sn.Running || sn.RemainingSec != 25*60 || sn.TotalSec != 25*60 {
		t.Fatalf("expected idle 25:00 after Reset, got %+v", sn)
	}
}

func TestCycleCompletionTaskIncrementAndLongBreak(t *testing.T) {
	dir := t.TempDir()
	baseNow := time.Date(2026, 5, 10, 14, 0, 0, 0, time.Local)

	m := NewManager(dir)
	m.nowFn = func() time.Time { return baseNow }

	var chimeCalls []bool
	m.playChimeFn = func(isBreak bool) {
		chimeCalls = append(chimeCalls, isBreak)
	}

	var events []PhaseCompleteEvent
	m.SetOnPhaseComplete(func(e PhaseCompleteEvent) {
		events = append(events, e)
	})

	m.ApplySettings(Settings{
		Preset:        string(PresetCustom),
		FocusMin:      1,
		ShortBreakMin: 1,
		LongBreakMin:  2,
		Cycles:        2,
		DailyGoal:     2,
		AutoStartNext: true,
		SoundEnabled:  true,
		DNDEnabled:    true,
	})

	task := m.AddTask("Matemática · Funções", "Matemática", 2)
	if task.ID == "" {
		t.Fatalf("expected valid task ID")
	}

	// Start focus #1, shorten remaining to 1s for instant completion via tick()
	m.StartFocus()
	m.mu.Lock()
	m.remainingSec = 1
	m.mu.Unlock()
	m.tick()

	sn := m.Snapshot()
	if sn.Phase != PhaseShortBreak || !sn.Running {
		t.Fatalf("expected auto-started short break after focus #1, got phase=%s running=%v", sn.Phase, sn.Running)
	}
	if sn.TodaySessions != 1 || sn.TodayFocusMin != 1 {
		t.Fatalf("expected 1 session / 1 min today, got %d / %d", sn.TodaySessions, sn.TodayFocusMin)
	}
	if sn.Tasks[0].PomodorosDone != 1 {
		t.Fatalf("expected active task pomodoros_done=1, got %d", sn.Tasks[0].PomodorosDone)
	}
	if len(events) != 1 || events[0].CompletedPhase != PhaseFocus || events[0].NextPhase != PhaseShortBreak || events[0].GoalJustReached {
		t.Fatalf("unexpected event #1: %+v", events)
	}

	// Finish short break #1 -> focus #2 (cycleIndex becomes 2)
	m.mu.Lock()
	m.remainingSec = 1
	m.mu.Unlock()
	m.tick()

	sn = m.Snapshot()
	if sn.Phase != PhaseFocus || sn.CycleIndex != 2 || !sn.Running {
		t.Fatalf("expected focus cycle 2 running, got phase=%s cycle=%d running=%v", sn.Phase, sn.CycleIndex, sn.Running)
	}

	// Finish focus #2 -> long break + DailyGoal (2) just reached!
	m.mu.Lock()
	m.remainingSec = 1
	m.mu.Unlock()
	m.tick()

	sn = m.Snapshot()
	if sn.Phase != PhaseLongBreak || !sn.Running {
		t.Fatalf("expected long break after cycle 2, got phase=%s running=%v", sn.Phase, sn.Running)
	}
	if sn.TodaySessions != 2 || sn.TodayFocusMin != 2 {
		t.Fatalf("expected 2 sessions / 2 min, got %d / %d", sn.TodaySessions, sn.TodayFocusMin)
	}
	if sn.Tasks[0].PomodorosDone != 2 {
		t.Fatalf("expected active task pomodoros_done=2, got %d", sn.Tasks[0].PomodorosDone)
	}
	lastEvt := events[len(events)-1]
	if !lastEvt.GoalJustReached || lastEvt.NextPhase != PhaseLongBreak || lastEvt.ActiveTaskTitle != "Matemática · Funções" {
		t.Fatalf("unexpected goal-reached event: %+v", lastEvt)
	}

	// Finish long break -> back to focus cycle 1
	m.mu.Lock()
	m.remainingSec = 1
	m.mu.Unlock()
	m.tick()

	sn = m.Snapshot()
	if sn.Phase != PhaseFocus || sn.CycleIndex != 1 {
		t.Fatalf("expected cycle reset to 1 after long break, got phase=%s cycle=%d", sn.Phase, sn.CycleIndex)
	}

	// Verify chimes: focus->break (true), break->focus (false), focus->longbreak (true), longbreak->focus (false)
	if len(chimeCalls) != 4 || !chimeCalls[0] || chimeCalls[1] || !chimeCalls[2] || chimeCalls[3] {
		t.Fatalf("unexpected chime sequence: %v", chimeCalls)
	}
}

func TestStreakCalculationAndLast7Days(t *testing.T) {
	now := time.Date(2026, 5, 10, 9, 0, 0, 0, time.Local)
	d := func(offsetDays int) string {
		return now.AddDate(0, 0, offsetDays).Format(dateLayout)
	}

	// Case 1: Active today + 2 previous days = 3-day streak
	h := map[string]DayRecord{
		d(0):  {Date: d(0), Sessions: 2, FocusMinutes: 50},
		d(-1): {Date: d(-1), Sessions: 3, FocusMinutes: 75},
		d(-2): {Date: d(-2), Sessions: 1, FocusMinutes: 25},
		d(-4): {Date: d(-4), Sessions: 4, FocusMinutes: 100},
	}
	if got := ComputeStreakDays(h, now); got != 3 {
		t.Fatalf("expected streak 3 (including today), got %d", got)
	}

	// Case 2: 0 today, but yesterday + day before = 2-day morning streak preserved
	delete(h, d(0))
	if got := ComputeStreakDays(h, now); got != 2 {
		t.Fatalf("expected streak 2 (ending yesterday), got %d", got)
	}

	// Case 3: Neither today nor yesterday = broken streak (0)
	delete(h, d(-1))
	if got := ComputeStreakDays(h, now); got != 0 {
		t.Fatalf("expected broken streak 0, got %d", got)
	}

	// Last 7 days must always have exactly 7 entries ordered oldest -> today
	days := BuildLast7Days(h, now)
	if len(days) != 7 {
		t.Fatalf("expected 7 days, got %d", len(days))
	}
	if days[0].Date != d(-6) || days[6].Date != d(0) {
		t.Fatalf("unexpected Last7Days bounds: first=%s last=%s", days[0].Date, days[6].Date)
	}
	if days[4].Date != d(-2) || days[4].Sessions != 1 || days[4].FocusMinutes != 25 {
		t.Fatalf("expected d(-2) populated at index 4, got %+v", days[4])
	}
}

func TestAtomicPersistenceAndTasks(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 5, 10, 16, 0, 0, 0, time.Local)

	m1 := NewManager(dir)
	m1.nowFn = func() time.Time { return now }
	m1.playChimeFn = func(bool) {}

	t1 := m1.AddQuickPresetTask(0)
	t2 := m1.AddTask("Redação · Revisão", "Redação", 1)
	if t1.ID == "" || t2.ID == "" {
		t.Fatalf("expected tasks to be created")
	}

	m1.SetActiveTask(t2.ID)
	m1.StartFocus()
	m1.mu.Lock()
	m1.remainingSec = 1
	m1.mu.Unlock()
	m1.tick()

	// Verify study.json exists and no temp files are left behind
	if _, err := os.Stat(filepath.Join(dir, studyStateFileName)); err != nil {
		t.Fatalf("expected study.json to exist: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("leftover temp file found: %s", e.Name())
		}
	}

	// Reload into a fresh Manager and verify everything persisted
	m2 := NewManager(dir)
	m2.nowFn = func() time.Time { return now }
	sn := m2.Snapshot()
	if len(sn.Tasks) != 2 {
		t.Fatalf("expected 2 persisted tasks, got %d", len(sn.Tasks))
	}
	if sn.ActiveTaskID != t2.ID || sn.ActiveTaskTitle != "Redação · Revisão" {
		t.Fatalf("expected active task %s restored, got %s (%s)", t2.ID, sn.ActiveTaskID, sn.ActiveTaskTitle)
	}
	if sn.TodaySessions != 1 || sn.TodayFocusMin != 25 {
		t.Fatalf("expected 1 session / 25 min restored, got %d / %d", sn.TodaySessions, sn.TodayFocusMin)
	}

	// Toggle done, clear completed, delete remaining
	m2.ToggleTaskDone(t2.ID)
	if m2.Snapshot().ActiveTaskID != t1.ID {
		t.Fatalf("expected active task to move to next undone task %s, got %s", t1.ID, m2.Snapshot().ActiveTaskID)
	}
	m2.ClearCompletedTasks()
	if len(m2.Snapshot().Tasks) != 1 {
		t.Fatalf("expected 1 task after ClearCompletedTasks, got %d", len(m2.Snapshot().Tasks))
	}
	m2.DeleteTask(t1.ID)
	if len(m2.Snapshot().Tasks) != 0 {
		t.Fatalf("expected 0 tasks after DeleteTask, got %d", len(m2.Snapshot().Tasks))
	}
}

func TestDemoSnapshotAndHelpers(t *testing.T) {
	ds := DemoSnapshot()
	if ds.Phase != PhaseFocus || !ds.Running || ds.FormattedTime() != "18:42" {
		t.Fatalf("unexpected DemoSnapshot timer: phase=%s running=%v time=%s", ds.Phase, ds.Running, ds.FormattedTime())
	}
	if ds.TodaySessions != 3 || ds.DailyGoal != 4 || ds.TodayFocusMin != 85 || ds.StreakDays != 5 {
		t.Fatalf("unexpected DemoSnapshot stats: %+v", ds)
	}
	if len(ds.Last7Days) != 7 {
		t.Fatalf("expected 7 days in DemoSnapshot, got %d", len(ds.Last7Days))
	}
	if len(ds.Last28Days) != 28 {
		t.Fatalf("expected 28 days in DemoSnapshot, got %d", len(ds.Last28Days))
	}
	for i := 0; i < 7; i++ {
		if ds.Last28Days[21+i] != ds.Last7Days[i] {
			t.Fatalf("expected DemoSnapshot Last28Days[%d] to match Last7Days[%d]: got %+v vs %+v", 21+i, i, ds.Last28Days[21+i], ds.Last7Days[i])
		}
	}
	if len(ds.Tasks) != 3 {
		t.Fatalf("expected 3 tasks in DemoSnapshot, got %d", len(ds.Tasks))
	}
	if p := ds.Progress(); p <= 0.2 || p >= 0.3 {
		t.Fatalf("expected progress around 0.252, got %.4f", p)
	}
	if line := FormatOneLine(ds); !strings.Contains(line, "18:42") || !strings.Contains(line, "5d streak") {
		t.Fatalf("unexpected FormatOneLine output: %q", line)
	}
	if ds.DisplayKey() == "" {
		t.Fatalf("expected non-empty DisplayKey")
	}

	m := NewManager("")
	m.SetDemoMode(true)
	if !m.IsDNDActive() {
		t.Fatalf("expected DND active in demo mode")
	}
	if m.Snapshot().FormattedTime() != "18:42" {
		t.Fatalf("expected demo snapshot when demo mode enabled")
	}
}

func TestConcurrentAccessAndLifecycle(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)
	m.playChimeFn = func(bool) {}

	var changes atomic.Int64
	m.SetOnChange(func() {
		changes.Add(1)
	})

	// Start/Stop idempotency
	m.Start()
	m.Start()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_ = m.Snapshot()
				_ = m.IsDNDActive()
				if j%5 == 0 {
					m.ToggleStartPause()
				}
				if j%7 == 0 {
					m.SetDND(j%2 == 0)
					m.SetSound(j%2 == 1)
					m.SetAutoStart(j%3 == 0)
				}
				if j == 10 && id%2 == 0 {
					m.AddTask("Revisão", "Geral", 1)
				}
			}
		}(i)
	}
	wg.Wait()

	m.Stop()
	m.Stop()

	if changes.Load() == 0 {
		t.Fatalf("expected onChange to fire during concurrent operations")
	}
}

func TestAddTaskWithLinkDeduplicationAndPersistence(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 5, 10, 15, 0, 0, 0, time.Local)

	m := NewManager(dir)
	m.nowFn = func() time.Time { return now }

	// Add a regular task first so it becomes active.
	regular := m.AddTask("Revisar docs", "Geral", 1)
	if m.Snapshot().ActiveTaskID != regular.ID {
		t.Fatalf("expected regular task active, got %s", m.Snapshot().ActiveTaskID)
	}

	// Add a linked task. Because regular is already active, active remains regular.
	url := "https://github.com/octo/vylt/pull/42"
	linked := m.AddTaskWithLink("Fix focus timer", "octo/vylt", 2, "#42", url)
	if linked.ID == "" || linked.ExternalRef != "#42" || linked.ExternalURL != url {
		t.Fatalf("unexpected linked task: %+v", linked)
	}
	if len(m.Snapshot().Tasks) != 2 {
		t.Fatalf("expected 2 tasks, got %d", len(m.Snapshot().Tasks))
	}

	// Calling AddTaskWithLink again with the same ExternalURL must deduplicate and select it active.
	dup := m.AddTaskWithLink("Fix focus timer (duplicate)", "octo/vylt", 3, "#42", url)
	if dup.ID != linked.ID {
		t.Fatalf("expected deduplicated task ID %s, got %s", linked.ID, dup.ID)
	}
	sn := m.Snapshot()
	if len(sn.Tasks) != 2 {
		t.Fatalf("expected still 2 tasks after dedup, got %d", len(sn.Tasks))
	}
	if sn.ActiveTaskID != linked.ID {
		t.Fatalf("expected deduplicated linked task to become active, got %s", sn.ActiveTaskID)
	}

	// Reload from study.json and verify ExternalRef/ExternalURL persisted.
	m2 := NewManager(dir)
	m2.nowFn = func() time.Time { return now }
	sn2 := m2.Snapshot()
	if len(sn2.Tasks) != 2 {
		t.Fatalf("expected 2 persisted tasks, got %d", len(sn2.Tasks))
	}
	if sn2.Tasks[1].ExternalRef != "#42" || sn2.Tasks[1].ExternalURL != url {
		t.Fatalf("expected ExternalRef/ExternalURL persisted, got %+v", sn2.Tasks[1])
	}
	if sn2.ActiveTaskID != linked.ID {
		t.Fatalf("expected active task %s persisted, got %s", linked.ID, sn2.ActiveTaskID)
	}

	// Once the linked task is marked done, adding the same URL again should create a new task.
	m2.ToggleTaskDone(linked.ID)
	reopened := m2.AddTaskWithLink("Fix focus timer follow-up", "octo/vylt", 1, "#42", url)
	if reopened.ID == linked.ID || reopened.ID == "" {
		t.Fatalf("expected new task after previous linked task was done, got %+v", reopened)
	}
	if len(m2.Snapshot().Tasks) != 3 {
		t.Fatalf("expected 3 tasks after reopening linked URL, got %d", len(m2.Snapshot().Tasks))
	}
}

func TestRecordFocusSessionCommitsAndPhaseCompleteEvent(t *testing.T) {
	m := NewManager("")
	m.playChimeFn = func(bool) {}

	var events []PhaseCompleteEvent
	m.SetOnPhaseComplete(func(e PhaseCompleteEvent) {
		events = append(events, e)
	})

	m.ApplySettings(Settings{
		Preset:        string(PresetCustom),
		FocusMin:      1,
		ShortBreakMin: 1,
		LongBreakMin:  2,
		Cycles:        2,
		DailyGoal:     4,
		AutoStartNext: true,
		SoundEnabled:  false,
	})

	// Ignored while idle
	m.RecordFocusSessionCommits(3, "octo/vylt")

	// Start focus via ToggleStartPause from idle
	m.ToggleStartPause()
	// Ignored when delta <= 0
	m.RecordFocusSessionCommits(0, "octo/vylt")
	m.RecordFocusSessionCommits(-2, "octo/vylt")

	// Record commits during active focus
	m.RecordFocusSessionCommits(2, "octo/vylt")
	// Pause -> commits during pause must be ignored
	m.ToggleStartPause()
	m.RecordFocusSessionCommits(5, "octo/other")
	// Resume and add 1 more commit
	m.ToggleStartPause()
	m.RecordFocusSessionCommits(1, "octo/vylt")

	// Complete focus block
	m.mu.Lock()
	m.remainingSec = 1
	m.mu.Unlock()
	m.tick()

	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].CompletedPhase != PhaseFocus || events[0].SessionCommits != 3 || events[0].SessionRepo != "octo/vylt" {
		t.Fatalf("expected SessionCommits=3 SessionRepo=octo/vylt, got %+v", events[0])
	}

	// Commits recorded during break must be ignored
	m.RecordFocusSessionCommits(4, "octo/vylt")

	// Finish short break -> auto-starts next focus
	m.mu.Lock()
	m.remainingSec = 1
	m.mu.Unlock()
	m.tick()

	// Complete second focus without new commits -> must be 0 and ""
	m.mu.Lock()
	m.remainingSec = 1
	m.mu.Unlock()
	m.tick()

	last := events[len(events)-1]
	if last.CompletedPhase != PhaseFocus || last.SessionCommits != 0 || last.SessionRepo != "" {
		t.Fatalf("expected cleared session commits on next focus, got %+v", last)
	}

	// Verify Reset and StartFocus clear accumulated commits
	m.StartFocus()
	m.RecordFocusSessionCommits(2, "octo/vylt")
	m.Reset()
	m.ToggleStartPause()
	m.mu.Lock()
	m.remainingSec = 1
	m.mu.Unlock()
	m.tick()

	last = events[len(events)-1]
	if last.SessionCommits != 0 || last.SessionRepo != "" {
		t.Fatalf("expected Reset to clear session commits, got %+v", last)
	}
}

func TestBuildLast28DaysAndSnapshot(t *testing.T) {
	now := time.Date(2026, 5, 10, 12, 0, 0, 0, time.Local)
	d := func(offsetDays int) string {
		return now.AddDate(0, 0, offsetDays).Format(dateLayout)
	}

	h := map[string]DayRecord{
		d(-27): {Date: d(-27), Sessions: 1, FocusMinutes: 25},
		d(-10): {Date: d(-10), Sessions: 3, FocusMinutes: 75},
		d(0):   {Date: d(0), Sessions: 2, FocusMinutes: 50},
	}

	days := BuildLast28Days(h, now)
	if len(days) != 28 {
		t.Fatalf("expected exactly 28 days, got %d", len(days))
	}
	if days[0].Date != d(-27) || days[27].Date != d(0) {
		t.Fatalf("unexpected Last28Days bounds: first=%s last=%s", days[0].Date, days[27].Date)
	}
	if days[0].Sessions != 1 || days[0].FocusMinutes != 25 {
		t.Fatalf("expected d(-27) populated at index 0, got %+v", days[0])
	}
	if days[17].Date != d(-10) || days[17].Sessions != 3 || days[17].FocusMinutes != 75 {
		t.Fatalf("expected d(-10) populated at index 17, got %+v", days[17])
	}
	if days[27].Sessions != 2 || days[27].FocusMinutes != 50 {
		t.Fatalf("expected today populated at index 27, got %+v", days[27])
	}
	if days[1].Sessions != 0 || days[1].FocusMinutes != 0 || days[1].Date != d(-26) {
		t.Fatalf("expected missing day zero-filled at index 1, got %+v", days[1])
	}

	m := NewManager("")
	m.nowFn = func() time.Time { return now }
	sn := m.Snapshot()
	if len(sn.Last28Days) != 28 {
		t.Fatalf("expected Snapshot.Last28Days length 28, got %d", len(sn.Last28Days))
	}
	if sn.Last28Days[0].Date != d(-27) || sn.Last28Days[27].Date != d(0) {
		t.Fatalf("unexpected Snapshot.Last28Days bounds: first=%s last=%s", sn.Last28Days[0].Date, sn.Last28Days[27].Date)
	}
}
