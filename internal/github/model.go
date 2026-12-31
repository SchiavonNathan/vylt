package github

import (
	"fmt"
	"strings"
	"time"
)

const heatmapDays = 28

// ContributionDay represents a single day in the 28-day contribution heatmap.
type ContributionDay struct {
	Date  string `json:"date"`  // "2006-01-02"
	Count int    `json:"count"` // number of commits/contributions
	Level int    `json:"level"` // 0..4 intensity
}

// RecentEvent represents a summarized GitHub activity entry.
type RecentEvent struct {
	Repo    string    `json:"repo"`
	Message string    `json:"message"`
	Kind    string    `json:"kind"` // "push", "pr", "issue"
	Commits int       `json:"commits"`
	At      time.Time `json:"at"`
	URL     string    `json:"url,omitempty"`
}

// OpenPRItem represents an open pull request or assigned issue for the user.
type OpenPRItem struct {
	Title  string `json:"title"`
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	URL    string `json:"url"`
	Kind   string `json:"kind,omitempty"` // "pr" or "issue"
}

// CIStatus represents the latest GitHub Actions workflow run status for a repository.
type CIStatus struct {
	RunID    int64  `json:"run_id,omitempty"`
	Repo     string `json:"repo"`
	Workflow string `json:"workflow"`
	Status   string `json:"status"` // "success", "failure", "in_progress", "unknown"
	URL      string `json:"url"`
}

// Snapshot holds the latest GitHub activity state for the configured user.
type Snapshot struct {
	Configured        bool              `json:"configured"`
	Username          string            `json:"username"`
	HasToken          bool              `json:"has_token"`
	Loading           bool              `json:"loading"`
	Error             string            `json:"error,omitempty"`
	TodayCommits      int               `json:"today_commits"`
	WeekCommits       int               `json:"week_commits"`
	TotalYearContribs int               `json:"total_year_contribs"`
	StreakDays        int               `json:"streak_days"`
	OpenPRs           int               `json:"open_prs"`
	LastRepo          string            `json:"last_repo,omitempty"`
	LastCommitMsg     string            `json:"last_commit_msg,omitempty"`
	LastEventAt       time.Time         `json:"last_event_at,omitempty"`
	Heatmap           []ContributionDay `json:"heatmap,omitempty"`
	Recent            []RecentEvent     `json:"recent,omitempty"`
	OpenPRItems       []OpenPRItem      `json:"open_pr_items,omitempty"`
	AssignedIssues    []OpenPRItem      `json:"assigned_issues,omitempty"`
	LatestCI          *CIStatus         `json:"latest_ci,omitempty"`
	UpdatedAt         time.Time         `json:"updated_at,omitempty"`
}

// Clone returns a deep copy of the snapshot so callers cannot mutate internal slices.
func (s Snapshot) Clone() Snapshot {
	cp := s
	if s.Heatmap != nil {
		cp.Heatmap = make([]ContributionDay, len(s.Heatmap))
		copy(cp.Heatmap, s.Heatmap)
	}
	if s.Recent != nil {
		cp.Recent = make([]RecentEvent, len(s.Recent))
		copy(cp.Recent, s.Recent)
	}
	if s.OpenPRItems != nil {
		cp.OpenPRItems = make([]OpenPRItem, len(s.OpenPRItems))
		copy(cp.OpenPRItems, s.OpenPRItems)
	}
	if s.AssignedIssues != nil {
		cp.AssignedIssues = make([]OpenPRItem, len(s.AssignedIssues))
		copy(cp.AssignedIssues, s.AssignedIssues)
	}
	if s.LatestCI != nil {
		ci := *s.LatestCI
		cp.LatestCI = &ci
	}
	return cp
}

// DemoSnapshot returns a realistic demo snapshot for preview/screenshot mode.
func DemoSnapshot() Snapshot {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	// 28 days oldest -> today:
	// - Last 7 days sum = 19 (2+3+1+4+2+3+4), today = 4.
	// - Last 12 days are all > 0, day -12 (index 15) is 0 => 12d streak.
	counts := [heatmapDays]int{
		1, 0, 3, 2, 0, 4, 2,
		0, 1, 5, 3, 0, 2, 1,
		4, 0, 1, 2, 3, 1, 2,
		2, 3, 1, 4, 2, 3, 4,
	}

	heatmap := make([]ContributionDay, heatmapDays)
	for i := 0; i < heatmapDays; i++ {
		day := today.AddDate(0, 0, -(heatmapDays - 1 - i))
		c := counts[i]
		heatmap[i] = ContributionDay{
			Date:  day.Format("2006-01-02"),
			Count: c,
			Level: countToLevel(c),
		}
	}

	recent := []RecentEvent{
		{
			Repo:    "student-dev/vylt-notes",
			Message: "feat: add spaced repetition deck sync",
			Kind:    "push",
			Commits: 2,
			At:      now.Add(-18 * time.Minute),
			URL:     "https://github.com/student-dev/vylt-notes/commit/a1b2c3d",
		},
		{
			Repo:    "student-dev/algorithms-lab",
			Message: "Implement Dijkstra priority queue benchmark",
			Kind:    "pr",
			Commits: 0,
			At:      now.Add(-3 * time.Hour),
			URL:     "https://github.com/student-dev/algorithms-lab/pull/17",
		},
		{
			Repo:    "student-dev/dotfiles",
			Message: "fix: Windows Terminal font ligatures config",
			Kind:    "push",
			Commits: 2,
			At:      now.Add(-5 * time.Hour),
			URL:     "https://github.com/student-dev/dotfiles/commit/e4f5a6b",
		},
	}

	openPRItems := []OpenPRItem{
		{
			Title:  "feat: Pomodoro ambient brown noise",
			Repo:   "student-dev/vylt-notes",
			Number: 42,
			URL:    "https://github.com/student-dev/vylt-notes/pull/42",
			Kind:   "pr",
		},
		{
			Title:  "fix: multi-monitor DPI scaling",
			Repo:   "student-dev/vylt",
			Number: 39,
			URL:    "https://github.com/student-dev/vylt/pull/39",
			Kind:   "pr",
		},
	}

	assignedIssues := []OpenPRItem{
		{
			Title:  "Add Developer Mode toggle",
			Repo:   "student-dev/vylt",
			Number: 51,
			URL:    "https://github.com/student-dev/vylt/issues/51",
			Kind:   "issue",
		},
		{
			Title:  "Support GitHub Actions CI alerts",
			Repo:   "student-dev/vylt",
			Number: 48,
			URL:    "https://github.com/student-dev/vylt/issues/48",
			Kind:   "issue",
		},
	}

	latestCI := &CIStatus{
		RunID:    10042,
		Repo:     "student-dev/vylt-notes",
		Workflow: "CI / Build",
		Status:   "success",
		URL:      "https://github.com/student-dev/vylt-notes/actions",
	}

	return Snapshot{
		Configured:        true,
		Username:          "student-dev",
		HasToken:          true,
		Loading:           false,
		TodayCommits:      4,
		WeekCommits:       19,
		TotalYearContribs: 342,
		StreakDays:        12,
		OpenPRs:           2,
		LastRepo:          recent[0].Repo,
		LastCommitMsg:     recent[0].Message,
		LastEventAt:       recent[0].At,
		Heatmap:           heatmap,
		Recent:            recent,
		OpenPRItems:       openPRItems,
		AssignedIssues:    assignedIssues,
		LatestCI:          latestCI,
		UpdatedAt:         now,
	}
}

// FormatOneLine renders a compact single-line summary suitable for CLI output or tooltips.
func FormatOneLine(s Snapshot) string {
	if !s.Configured {
		return "GitHub: not configured"
	}
	user := strings.TrimPrefix(strings.TrimSpace(s.Username), "@")
	if user == "" {
		user = "unknown"
	}
	if s.Loading && s.UpdatedAt.IsZero() {
		return fmt.Sprintf("GitHub @%s: loading...", user)
	}
	if s.Error != "" && s.UpdatedAt.IsZero() {
		return fmt.Sprintf("GitHub @%s: error (%s)", user, s.Error)
	}

	parts := []string{
		fmt.Sprintf("GitHub @%s", user),
		fmt.Sprintf("today %d", s.TodayCommits),
		fmt.Sprintf("week %d", s.WeekCommits),
		fmt.Sprintf("streak %dd", s.StreakDays),
		fmt.Sprintf("open PRs %d", s.OpenPRs),
	}
	if s.LastRepo != "" {
		parts = append(parts, fmt.Sprintf("last %s", s.LastRepo))
	}
	line := strings.Join(parts, " | ")
	if s.Error != "" {
		line += fmt.Sprintf(" [warn: %s]", s.Error)
	}
	return line
}

func countToLevel(count int) int {
	switch {
	case count <= 0:
		return 0
	case count <= 2:
		return 1
	case count <= 4:
		return 2
	case count <= 7:
		return 3
	default:
		return 4
	}
}
