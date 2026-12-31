package study

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const (
	dateLayout           = "2006-01-02"
	studyStateFileName   = "study.json"
	historyRetentionDays = 90
)

type persistedState struct {
	Tasks        []Task               `json:"tasks"`
	ActiveTaskID string               `json:"active_task_id,omitempty"`
	History      map[string]DayRecord `json:"history"`
}

func newEmptyState() persistedState {
	return persistedState{
		Tasks:   nil,
		History: make(map[string]DayRecord),
	}
}

func loadState(dir string) persistedState {
	st := newEmptyState()
	if dir == "" {
		return st
	}
	data, err := os.ReadFile(filepath.Join(dir, studyStateFileName))
	if err != nil {
		return st
	}
	var loaded persistedState
	if err := json.Unmarshal(data, &loaded); err != nil {
		return st
	}
	if loaded.History == nil {
		loaded.History = make(map[string]DayRecord)
	}
	for k, v := range loaded.History {
		if v.Date == "" {
			v.Date = k
			loaded.History[k] = v
		}
	}
	return loaded
}

// saveStateAtomic writes study.json via CreateTemp -> Sync -> Close -> Rename
// so partial writes or crashes never corrupt persisted student progress.
func saveStateAtomic(dir string, st persistedState) error {
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, "study-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	target := filepath.Join(dir, studyStateFileName)
	if err := os.Rename(tmpPath, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// pruneHistory removes records older than historyRetentionDays relative to now.
func pruneHistory(history map[string]DayRecord, now time.Time) {
	if len(history) == 0 {
		return
	}
	cutoff := localDateOnly(now).AddDate(0, 0, -(historyRetentionDays - 1))
	for dateStr := range history {
		d, err := time.ParseInLocation(dateLayout, dateStr, now.Location())
		if err != nil || d.Before(cutoff) {
			delete(history, dateStr)
		}
	}
}

// ComputeStreakDays counts consecutive days with Sessions > 0 ending today,
// or ending yesterday if today has no completed sessions yet (preserving the
// morning streak before the student finishes their first block of the day).
func ComputeStreakDays(history map[string]DayRecord, now time.Time) int {
	if len(history) == 0 {
		return 0
	}
	cursor := localDateOnly(now)
	todayRec := history[cursor.Format(dateLayout)]
	if todayRec.Sessions <= 0 {
		cursor = cursor.AddDate(0, 0, -1)
		if history[cursor.Format(dateLayout)].Sessions <= 0 {
			return 0
		}
	}

	streak := 0
	for {
		rec, ok := history[cursor.Format(dateLayout)]
		if !ok || rec.Sessions <= 0 {
			break
		}
		streak++
		cursor = cursor.AddDate(0, 0, -1)
	}
	return streak
}

// BuildLast7Days returns exactly 7 DayRecords ordered from now-6d through today.
func BuildLast7Days(history map[string]DayRecord, now time.Time) []DayRecord {
	return buildLastNDays(history, now, 7)
}

// BuildLast28Days returns exactly 28 DayRecords ordered from now-27d through today.
func BuildLast28Days(history map[string]DayRecord, now time.Time) []DayRecord {
	return buildLastNDays(history, now, 28)
}

func buildLastNDays(history map[string]DayRecord, now time.Time, days int) []DayRecord {
	if days <= 0 {
		return nil
	}
	base := localDateOnly(now)
	out := make([]DayRecord, days)
	for i := 0; i < days; i++ {
		day := base.AddDate(0, 0, -((days - 1) - i))
		key := day.Format(dateLayout)
		rec := history[key]
		rec.Date = key
		out[i] = rec
	}
	return out
}

func localDateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}
