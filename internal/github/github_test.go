package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientFetchPublicREST(t *testing.T) {
	fixedNow := time.Date(2026, 4, 15, 14, 30, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("User-Agent"); got != userAgent {
			t.Errorf("unexpected User-Agent: got %q want %q", got, userAgent)
		}

		switch r.URL.Path {
		case "/users/alice/events/public":
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("ETag", `"etag-v1"`)
			w.Header().Set("X-RateLimit-Remaining", "55")
			events := []map[string]any{
				{
					"type":       "PushEvent",
					"created_at": fixedNow.Add(-10 * time.Minute).Format(time.RFC3339),
					"repo":       map[string]any{"name": "alice/vylt"},
					"payload": map[string]any{
						"size": 3,
						"commits": []map[string]any{
							{"message": "wip"},
							{"message": "feat: add github monitor\n\ndetails"},
						},
					},
				},
				{
					"type":       "PullRequestEvent",
					"created_at": fixedNow.Add(-2 * time.Hour).Format(time.RFC3339),
					"repo":       map[string]any{"name": "alice/vylt"},
					"payload": map[string]any{
						"action": "opened",
						"number": 42,
						"pull_request": map[string]any{
							"title":  "Add DPAPI token storage",
							"state":  "open",
							"number": 42,
						},
					},
				},
				{
					"type":       "PushEvent",
					"created_at": fixedNow.AddDate(0, 0, -1).Format(time.RFC3339),
					"repo":       map[string]any{"name": "alice/notes"},
					"payload": map[string]any{
						"size": 2,
						"commits": []map[string]any{
							{"message": "docs: update readme"},
						},
					},
				},
				{
					"type":       "PushEvent",
					"created_at": fixedNow.AddDate(0, 0, -2).Format(time.RFC3339),
					"repo":       map[string]any{"name": "alice/notes"},
					"payload": map[string]any{
						"size": 4,
						"commits": []map[string]any{
							{"message": "chore: cleanup"},
						},
					},
				},
				{
					"type":       "PushEvent",
					"created_at": fixedNow.AddDate(0, 0, -10).Format(time.RFC3339),
					"repo":       map[string]any{"name": "alice/old"},
					"payload": map[string]any{
						"size": 5,
					},
				},
			}
			_ = json.NewEncoder(w).Encode(events)

		case "/search/issues":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"total_count": 3}`))

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &Client{
		BaseRESTURL: srv.URL,
		HTTPClient:  srv.Client(),
		Now:         func() time.Time { return fixedNow },
	}

	snap, etag, notModified, err := client.Fetch(context.Background(), "alice", "", "")
	if err != nil {
		t.Fatalf("Fetch returned unexpected error: %v", err)
	}
	if notModified {
		t.Fatalf("expected notModified=false")
	}
	if etag != `"etag-v1"` {
		t.Errorf("etag = %q, want %q", etag, `"etag-v1"`)
	}
	if !snap.Configured || snap.Username != "alice" || snap.HasToken {
		t.Errorf("unexpected metadata: %+v", snap)
	}
	if snap.TodayCommits != 3 {
		t.Errorf("TodayCommits = %d, want 3", snap.TodayCommits)
	}
	if snap.WeekCommits != 9 {
		t.Errorf("WeekCommits = %d, want 9 (3+2+4)", snap.WeekCommits)
	}
	if snap.StreakDays != 3 {
		t.Errorf("StreakDays = %d, want 3", snap.StreakDays)
	}
	if snap.OpenPRs != 3 {
		t.Errorf("OpenPRs = %d, want 3", snap.OpenPRs)
	}
	if snap.LastRepo != "alice/vylt" {
		t.Errorf("LastRepo = %q, want %q", snap.LastRepo, "alice/vylt")
	}
	if snap.LastCommitMsg != "feat: add github monitor" {
		t.Errorf("LastCommitMsg = %q, want %q", snap.LastCommitMsg, "feat: add github monitor")
	}
	if len(snap.Heatmap) != 28 {
		t.Fatalf("len(Heatmap) = %d, want 28", len(snap.Heatmap))
	}
	if snap.Heatmap[0].Date != "2026-03-19" {
		t.Errorf("Heatmap[0].Date = %q, want 2026-03-19", snap.Heatmap[0].Date)
	}
	if snap.Heatmap[27].Date != "2026-04-15" || snap.Heatmap[27].Count != 3 {
		t.Errorf("Heatmap[27] = %+v, want date=2026-04-15 count=3", snap.Heatmap[27])
	}
	if len(snap.Recent) != 3 {
		t.Errorf("len(Recent) = %d, want 3", len(snap.Recent))
	}
}

func TestClientFetchPublicRESTNotModified(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("If-None-Match"); got != `"etag-123"` {
			t.Errorf("If-None-Match = %q, want %q", got, `"etag-123"`)
		}
		w.WriteHeader(http.StatusNotModified)
	}))
	defer srv.Close()

	client := &Client{
		BaseRESTURL: srv.URL,
		HTTPClient:  srv.Client(),
	}

	_, etag, notModified, err := client.Fetch(context.Background(), "alice", "", `"etag-123"`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !notModified {
		t.Fatalf("expected notModified=true")
	}
	if etag != `"etag-123"` {
		t.Errorf("etag = %q, want %q", etag, `"etag-123"`)
	}
}

func TestClientFetchGraphQLWithToken(t *testing.T) {
	fixedNow := time.Date(2026, 4, 15, 16, 0, 0, 0, time.UTC)
	today := time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer secret-token" {
			t.Errorf("Authorization = %q, want %q", got, "Bearer secret-token")
		}
		switch r.URL.Path {
		case "/graphql":
			days := make([]map[string]any, 0, 28)
			for i := 0; i < 28; i++ {
				d := today.AddDate(0, 0, -(27 - i))
				cnt := 0
				lvl := "NONE"
				if i >= 23 { // 5-day streak ending today
					cnt = 2
					lvl = "SECOND_QUARTILE"
				}
				if i == 27 { // today = 6
					cnt = 6
					lvl = "THIRD_QUARTILE"
				}
				days = append(days, map[string]any{
					"date":              d.Format("2006-01-02"),
					"contributionCount": cnt,
					"contributionLevel": lvl,
				})
			}

			resp := map[string]any{
				"data": map[string]any{
					"user": map[string]any{
						"contributionsCollection": map[string]any{
							"contributionCalendar": map[string]any{
								"totalContributions": 512,
								"weeks": []map[string]any{
									{"contributionDays": days},
								},
							},
						},
						"pullRequests": map[string]any{
							"totalCount": 4,
						},
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)

		case "/users/bob/events":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"type":       "PushEvent",
					"created_at": fixedNow.Add(-5 * time.Minute).Format(time.RFC3339),
					"repo":       map[string]any{"name": "bob/private-app"},
					"payload": map[string]any{
						"size": 1,
						"commits": []map[string]any{
							{"message": "fix: graphql query"},
						},
					},
				},
			})

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &Client{
		BaseRESTURL: srv.URL,
		GraphQLURL:  srv.URL + "/graphql",
		HTTPClient:  srv.Client(),
		Now:         func() time.Time { return fixedNow },
	}

	snap, _, notModified, err := client.Fetch(context.Background(), "bob", "secret-token", "")
	if err != nil {
		t.Fatalf("Fetch returned error: %v", err)
	}
	if notModified {
		t.Fatalf("expected notModified=false")
	}
	if !snap.HasToken {
		t.Errorf("expected HasToken=true")
	}
	if snap.TodayCommits != 6 {
		t.Errorf("TodayCommits = %d, want 6", snap.TodayCommits)
	}
	if snap.WeekCommits != 14 {
		t.Errorf("WeekCommits = %d, want 14 (4*2 + 6)", snap.WeekCommits)
	}
	if snap.TotalYearContribs != 512 {
		t.Errorf("TotalYearContribs = %d, want 512", snap.TotalYearContribs)
	}
	if snap.StreakDays != 5 {
		t.Errorf("StreakDays = %d, want 5", snap.StreakDays)
	}
	if snap.OpenPRs != 4 {
		t.Errorf("OpenPRs = %d, want 4", snap.OpenPRs)
	}
	if len(snap.Heatmap) != 28 {
		t.Fatalf("len(Heatmap) = %d, want 28", len(snap.Heatmap))
	}
	if snap.Heatmap[27].Level != 3 {
		t.Errorf("Heatmap[27].Level = %d, want 3", snap.Heatmap[27].Level)
	}
	if snap.LastRepo != "bob/private-app" || snap.LastCommitMsg != "fix: graphql query" {
		t.Errorf("unexpected last commit info: repo=%q msg=%q", snap.LastRepo, snap.LastCommitMsg)
	}
}

func TestClientFetchErrors(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		token    string
		wantErr  error
		wantCode string
	}{
		{
			name:     "404 user not found",
			status:   http.StatusNotFound,
			wantErr:  ErrUserNotFound,
			wantCode: "user_not_found",
		},
		{
			name:     "403 rate limited",
			status:   http.StatusForbidden,
			wantErr:  ErrRateLimited,
			wantCode: "rate_limited",
		},
		{
			name:     "401 invalid token",
			status:   http.StatusUnauthorized,
			token:    "bad-token",
			wantErr:  ErrInvalidToken,
			wantCode: "invalid_token",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()

			client := &Client{
				BaseRESTURL: srv.URL,
				GraphQLURL:  srv.URL + "/graphql",
				HTTPClient:  srv.Client(),
			}

			_, _, _, err := client.Fetch(context.Background(), "ghost", tc.token, "")
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want errors.Is(_, %v)", err, tc.wantErr)
			}
			if code := ErrorCode(err); code != tc.wantCode {
				t.Errorf("ErrorCode = %q, want %q", code, tc.wantCode)
			}
		})
	}
}

func TestDPAPIRoundTrip(t *testing.T) {
	if enc, err := ProtectToken(""); err != nil || enc != "" {
		t.Fatalf("ProtectToken(\"\") = (%q, %v), want (\"\", nil)", enc, err)
	}
	if dec, err := UnprotectToken(""); err != nil || dec != "" {
		t.Fatalf("UnprotectToken(\"\") = (%q, %v), want (\"\", nil)", dec, err)
	}

	secret := "ghp_1234567890abcdefghijklmnopqrstuvwxyz"
	encoded, err := ProtectToken(secret)
	if err != nil {
		t.Fatalf("ProtectToken failed: %v", err)
	}
	if encoded == "" || encoded == secret {
		t.Fatalf("expected non-empty encrypted base64 output, got %q", encoded)
	}

	decoded, err := UnprotectToken(encoded)
	if err != nil {
		t.Fatalf("UnprotectToken failed: %v", err)
	}
	if decoded != secret {
		t.Fatalf("UnprotectToken = %q, want %q", decoded, secret)
	}
}

func TestManagerOnNewCommits(t *testing.T) {
	fixedNow := time.Date(2026, 4, 15, 18, 0, 0, 0, time.UTC)
	var step atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/search/issues") {
			_, _ = w.Write([]byte(`{"total_count": 0}`))
			return
		}
		commits := 2
		switch step.Load() {
		case 1:
			commits = 2
		case 2:
			commits = 5
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("ETag", fmt.Sprintf(`"v-%d"`, step.Load()))
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{
				"type":       "PushEvent",
				"created_at": fixedNow.Add(-5 * time.Minute).Format(time.RFC3339),
				"repo":       map[string]any{"name": "dev/vylt"},
				"payload": map[string]any{
					"size": commits,
					"commits": []map[string]any{
						{"message": "feat: progress"},
					},
				},
			},
		})
	}))
	defer srv.Close()

	client := &Client{
		BaseRESTURL: srv.URL,
		HTTPClient:  srv.Client(),
		Now:         func() time.Time { return fixedNow },
	}
	mgr := NewManagerWithClient(client)

	var calls int
	var gotDelta int
	var gotRepo string
	mgr.SetOnNewCommits(func(delta int, repo string) {
		calls++
		gotDelta = delta
		gotRepo = repo
	})

	mgr.ApplyConfig(true, "dev", "", 5)

	// First fetch: 2 commits -> must NOT fire OnNewCommits.
	step.Store(0)
	snap := mgr.RefreshSync(context.Background())
	if snap.TodayCommits != 2 {
		t.Fatalf("first fetch TodayCommits = %d, want 2", snap.TodayCommits)
	}
	if calls != 0 {
		t.Fatalf("OnNewCommits fired %d times on initial fetch, want 0", calls)
	}

	// Second fetch: still 2 commits -> must NOT fire OnNewCommits.
	step.Store(1)
	mgr.RefreshSync(context.Background())
	if calls != 0 {
		t.Fatalf("OnNewCommits fired %d times on unchanged count, want 0", calls)
	}

	// Third fetch: 5 commits on the same day -> MUST fire with delta=3.
	step.Store(2)
	snap = mgr.RefreshSync(context.Background())
	if snap.TodayCommits != 5 {
		t.Fatalf("third fetch TodayCommits = %d, want 5", snap.TodayCommits)
	}
	if calls != 1 || gotDelta != 3 || gotRepo != "dev/vylt" {
		t.Fatalf("OnNewCommits = (calls=%d, delta=%d, repo=%q), want (1, 3, %q)", calls, gotDelta, gotRepo, "dev/vylt")
	}
}

func TestDemoSnapshotAndFormatOneLine(t *testing.T) {
	demo := DemoSnapshot()
	if !demo.Configured || demo.Username != "student-dev" {
		t.Errorf("unexpected demo metadata: %+v", demo)
	}
	if demo.TodayCommits != 4 || demo.WeekCommits != 19 || demo.StreakDays != 12 || demo.OpenPRs != 2 {
		t.Errorf("unexpected demo counters: %+v", demo)
	}
	if len(demo.Heatmap) != 28 {
		t.Errorf("len(demo.Heatmap) = %d, want 28", len(demo.Heatmap))
	}
	if len(demo.Recent) != 3 {
		t.Errorf("len(demo.Recent) = %d, want 3", len(demo.Recent))
	}
	for i, ev := range demo.Recent {
		if ev.URL == "" {
			t.Errorf("demo.Recent[%d].URL is empty", i)
		}
	}
	if len(demo.OpenPRItems) != 2 {
		t.Errorf("len(demo.OpenPRItems) = %d, want 2", len(demo.OpenPRItems))
	}
	if len(demo.AssignedIssues) != 2 {
		t.Errorf("len(demo.AssignedIssues) = %d, want 2", len(demo.AssignedIssues))
	}
	for i, iss := range demo.AssignedIssues {
		if iss.Kind != "issue" {
			t.Errorf("demo.AssignedIssues[%d].Kind = %q, want %q", i, iss.Kind, "issue")
		}
	}
	if demo.LatestCI == nil || demo.LatestCI.Status != "success" || demo.LatestCI.Repo != "student-dev/vylt-notes" || demo.LatestCI.RunID != 10042 {
		t.Errorf("unexpected demo.LatestCI: %+v", demo.LatestCI)
	}

	cloned := demo.Clone()
	cloned.OpenPRItems[0].Title = "mutated"
	cloned.AssignedIssues[0].Title = "mutated-issue"
	cloned.LatestCI.Status = "failure"
	if demo.OpenPRItems[0].Title == "mutated" {
		t.Errorf("Clone did not deep-copy OpenPRItems")
	}
	if demo.AssignedIssues[0].Title == "mutated-issue" {
		t.Errorf("Clone did not deep-copy AssignedIssues")
	}
	if demo.LatestCI.Status == "failure" {
		t.Errorf("Clone did not deep-copy LatestCI")
	}

	line := FormatOneLine(demo)
	for _, want := range []string{"@student-dev", "today 4", "week 19", "streak 12d", "open PRs 2"} {
		if !strings.Contains(line, want) {
			t.Errorf("FormatOneLine(%q) missing %q", line, want)
		}
	}
}

func TestClientRecentEventURLsAndOpenPRItemsREST(t *testing.T) {
	fixedNow := time.Date(2026, 4, 15, 14, 30, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/alice/events/public":
			w.Header().Set("Content-Type", "application/json")
			events := []map[string]any{
				{
					"type":       "PushEvent",
					"created_at": fixedNow.Add(-5 * time.Minute).Format(time.RFC3339),
					"repo":       map[string]any{"name": "alice/vylt"},
					"payload": map[string]any{
						"size": 1,
						"commits": []map[string]any{
							{"sha": "abc123def", "message": "feat: clickable urls"},
						},
					},
				},
				{
					"type":       "PullRequestEvent",
					"created_at": fixedNow.Add(-1 * time.Hour).Format(time.RFC3339),
					"repo":       map[string]any{"name": "alice/vylt"},
					"payload": map[string]any{
						"action": "opened",
						"number": 42,
						"pull_request": map[string]any{
							"title":    "feat: brown noise",
							"state":    "open",
							"number":   42,
							"html_url": "https://github.com/alice/vylt/pull/42",
						},
					},
				},
				{
					"type":       "IssuesEvent",
					"created_at": fixedNow.Add(-2 * time.Hour).Format(time.RFC3339),
					"repo":       map[string]any{"name": "alice/vylt"},
					"payload": map[string]any{
						"action": "opened",
						"issue": map[string]any{
							"title":    "bug: dpi scaling",
							"html_url": "https://github.com/alice/vylt/issues/10",
						},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(events)

		case "/search/issues":
			if got := r.URL.Query().Get("per_page"); got != "3" {
				t.Errorf("search per_page = %q, want 3", got)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"total_count": 2,
				"items": []map[string]any{
					{
						"title":          "feat: brown noise",
						"number":         42,
						"html_url":       "https://github.com/alice/vylt/pull/42",
						"repository_url": "https://api.github.com/repos/alice/vylt",
					},
					{
						"title":          "fix: dpi scaling",
						"number":         39,
						"html_url":       "https://github.com/alice/notes/pull/39",
						"repository_url": "https://api.github.com/repos/alice/notes",
					},
				},
			})

		case "/repos/alice/vylt/actions/runs":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"workflow_runs": []map[string]any{
					{
						"name":       "CI / Build",
						"status":     "completed",
						"conclusion": "success",
						"html_url":   "https://github.com/alice/vylt/actions/runs/999",
					},
				},
			})

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &Client{
		BaseRESTURL: srv.URL,
		HTTPClient:  srv.Client(),
		Now:         func() time.Time { return fixedNow },
	}

	snap, _, _, err := client.Fetch(context.Background(), "alice", "", "")
	if err != nil {
		t.Fatalf("Fetch error: %v", err)
	}

	if len(snap.Recent) != 3 {
		t.Fatalf("len(Recent) = %d, want 3", len(snap.Recent))
	}
	if snap.Recent[0].URL != "https://github.com/alice/vylt/commit/abc123def" {
		t.Errorf("Recent[0].URL = %q", snap.Recent[0].URL)
	}
	if snap.Recent[1].URL != "https://github.com/alice/vylt/pull/42" {
		t.Errorf("Recent[1].URL = %q", snap.Recent[1].URL)
	}
	if snap.Recent[2].URL != "https://github.com/alice/vylt/issues/10" {
		t.Errorf("Recent[2].URL = %q", snap.Recent[2].URL)
	}

	if len(snap.OpenPRItems) != 2 {
		t.Fatalf("len(OpenPRItems) = %d, want 2", len(snap.OpenPRItems))
	}
	if snap.OpenPRItems[0].Repo != "alice/vylt" || snap.OpenPRItems[0].Number != 42 || snap.OpenPRItems[0].URL != "https://github.com/alice/vylt/pull/42" {
		t.Errorf("OpenPRItems[0] = %+v", snap.OpenPRItems[0])
	}
	if snap.OpenPRItems[1].Repo != "alice/notes" || snap.OpenPRItems[1].Number != 39 {
		t.Errorf("OpenPRItems[1] = %+v", snap.OpenPRItems[1])
	}

	if snap.LatestCI == nil {
		t.Fatalf("expected LatestCI to be populated")
	}
	if snap.LatestCI.Repo != "alice/vylt" || snap.LatestCI.Workflow != "CI / Build" || snap.LatestCI.Status != "success" || snap.LatestCI.URL != "https://github.com/alice/vylt/actions/runs/999" {
		t.Errorf("unexpected LatestCI: %+v", snap.LatestCI)
	}
}

func TestClientRecentEventFallbackURLs(t *testing.T) {
	fixedNow := time.Date(2026, 4, 15, 14, 30, 0, 0, time.UTC)
	events := []ghEvent{
		{
			Type:      "PushEvent",
			CreatedAt: fixedNow,
			Repo:      struct{ Name string `json:"name"` }{Name: "alice/repo"},
			Payload:   json.RawMessage(`{"size":1}`),
		},
		{
			Type:      "PullRequestEvent",
			CreatedAt: fixedNow.Add(-time.Minute),
			Repo:      struct{ Name string `json:"name"` }{Name: "alice/repo"},
			Payload:   json.RawMessage(`{"action":"opened","pull_request":{"title":"No URL PR"}}`),
		},
		{
			Type:      "IssuesEvent",
			CreatedAt: fixedNow.Add(-2 * time.Minute),
			Repo:      struct{ Name string `json:"name"` }{Name: "alice/repo"},
			Payload:   json.RawMessage(`{"action":"opened","issue":{"title":"No URL Issue"}}`),
		},
	}

	var snap Snapshot
	applyEventsSummary(&snap, events)

	if len(snap.Recent) != 3 {
		t.Fatalf("len(Recent) = %d, want 3", len(snap.Recent))
	}
	if snap.Recent[0].URL != "https://github.com/alice/repo" {
		t.Errorf("Push fallback URL = %q", snap.Recent[0].URL)
	}
	if snap.Recent[1].URL != "https://github.com/alice/repo/pulls" {
		t.Errorf("PR fallback URL = %q", snap.Recent[1].URL)
	}
	if snap.Recent[2].URL != "https://github.com/alice/repo/issues" {
		t.Errorf("Issue fallback URL = %q", snap.Recent[2].URL)
	}
}

func TestClientGraphQLOpenPRItemsAndLatestCI(t *testing.T) {
	fixedNow := time.Date(2026, 4, 15, 16, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/graphql":
			resp := map[string]any{
				"data": map[string]any{
					"user": map[string]any{
						"contributionsCollection": map[string]any{
							"contributionCalendar": map[string]any{
								"totalContributions": 100,
								"weeks":              []map[string]any{},
							},
						},
						"pullRequests": map[string]any{
							"totalCount": 2,
							"nodes": []map[string]any{
								{
									"title":  "feat: CI badge",
									"number": 51,
									"url":    "https://github.com/bob/vylt/pull/51",
									"repository": map[string]any{
										"nameWithOwner": "bob/vylt",
									},
								},
								{
									"title":  "chore: deps",
									"number": 12,
									"url":    "https://github.com/bob/tools/pull/12",
									"repository": map[string]any{
										"nameWithOwner": "bob/tools",
									},
								},
							},
						},
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)

		case "/users/bob/events":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"type":       "PushEvent",
					"created_at": fixedNow.Add(-5 * time.Minute).Format(time.RFC3339),
					"repo":       map[string]any{"name": "bob/vylt"},
					"payload": map[string]any{
						"size": 1,
						"head": "deadbeef",
					},
				},
			})

		case "/repos/bob/vylt/actions/runs":
			if got := r.Header.Get("Authorization"); got != "Bearer pat-123" {
				t.Errorf("CI Authorization = %q, want %q", got, "Bearer pat-123")
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"workflow_runs": []map[string]any{
					{
						"name":       "Go Test",
						"status":     "completed",
						"conclusion": "failure",
						"html_url":   "https://github.com/bob/vylt/actions/runs/77",
					},
				},
			})

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &Client{
		BaseRESTURL: srv.URL,
		GraphQLURL:  srv.URL + "/graphql",
		HTTPClient:  srv.Client(),
		Now:         func() time.Time { return fixedNow },
	}

	snap, _, _, err := client.Fetch(context.Background(), "bob", "pat-123", "")
	if err != nil {
		t.Fatalf("Fetch error: %v", err)
	}
	if len(snap.OpenPRItems) != 2 {
		t.Fatalf("len(OpenPRItems) = %d, want 2", len(snap.OpenPRItems))
	}
	if snap.OpenPRItems[0].Title != "feat: CI badge" || snap.OpenPRItems[0].Repo != "bob/vylt" || snap.OpenPRItems[0].Number != 51 {
		t.Errorf("OpenPRItems[0] = %+v", snap.OpenPRItems[0])
	}
	if snap.Recent[0].URL != "https://github.com/bob/vylt/commit/deadbeef" {
		t.Errorf("Recent[0].URL = %q", snap.Recent[0].URL)
	}
	if snap.LatestCI == nil || snap.LatestCI.Status != "failure" || snap.LatestCI.Workflow != "Go Test" {
		t.Errorf("LatestCI = %+v", snap.LatestCI)
	}
}

func TestFetchLatestCIStatuses(t *testing.T) {
	cases := []struct {
		name       string
		httpStatus int
		runStatus  string
		conclusion string
		wantNil    bool
		wantStatus string
	}{
		{
			name:       "success",
			httpStatus: http.StatusOK,
			runStatus:  "completed",
			conclusion: "success",
			wantStatus: "success",
		},
		{
			name:       "failure",
			httpStatus: http.StatusOK,
			runStatus:  "completed",
			conclusion: "failure",
			wantStatus: "failure",
		},
		{
			name:       "timed_out maps to failure",
			httpStatus: http.StatusOK,
			runStatus:  "completed",
			conclusion: "timed_out",
			wantStatus: "failure",
		},
		{
			name:       "cancelled maps to failure",
			httpStatus: http.StatusOK,
			runStatus:  "completed",
			conclusion: "cancelled",
			wantStatus: "failure",
		},
		{
			name:       "in_progress",
			httpStatus: http.StatusOK,
			runStatus:  "in_progress",
			conclusion: "",
			wantStatus: "in_progress",
		},
		{
			name:       "queued maps to in_progress",
			httpStatus: http.StatusOK,
			runStatus:  "queued",
			conclusion: "",
			wantStatus: "in_progress",
		},
		{
			name:       "skipped maps to unknown",
			httpStatus: http.StatusOK,
			runStatus:  "completed",
			conclusion: "skipped",
			wantStatus: "unknown",
		},
		{
			name:       "404 returns nil silently",
			httpStatus: http.StatusNotFound,
			wantNil:    true,
		},
		{
			name:       "403 returns nil silently",
			httpStatus: http.StatusForbidden,
			wantNil:    true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/repos/org/repo/actions/runs" {
					http.NotFound(w, r)
					return
				}
				if tc.httpStatus != http.StatusOK {
					w.WriteHeader(tc.httpStatus)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"workflow_runs": []map[string]any{
						{
							"name":       "Build",
							"status":     tc.runStatus,
							"conclusion": tc.conclusion,
							"html_url":   "https://github.com/org/repo/actions/runs/1",
						},
					},
				})
			}))
			defer srv.Close()

			client := &Client{
				BaseRESTURL: srv.URL,
				HTTPClient:  srv.Client(),
			}
			got := client.fetchLatestCI(context.Background(), "org/repo", "")
			if tc.wantNil {
				if got != nil {
					t.Fatalf("got %+v, want nil", got)
				}
				return
			}
			if got == nil {
				t.Fatalf("got nil, want status %q", tc.wantStatus)
			}
			if got.Status != tc.wantStatus {
				t.Errorf("Status = %q, want %q", got.Status, tc.wantStatus)
			}
			if got.Workflow != "Build" || got.Repo != "org/repo" || got.URL != "https://github.com/org/repo/actions/runs/1" {
				t.Errorf("unexpected CIStatus: %+v", got)
			}
		})
	}
}

func TestClientAssignedIssuesRESTAndGraphQL(t *testing.T) {
	fixedNow := time.Date(2026, 4, 15, 16, 0, 0, 0, time.UTC)

	t.Run("REST", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/users/alice/events/public":
				w.Header().Set("X-RateLimit-Remaining", "50")
				_ = json.NewEncoder(w).Encode([]map[string]any{
					{
						"type":       "PushEvent",
						"created_at": fixedNow.Add(-5 * time.Minute).Format(time.RFC3339),
						"repo":       map[string]any{"name": "alice/vylt"},
						"payload":    map[string]any{"size": 1},
					},
				})

			case "/search/issues":
				q := r.URL.Query().Get("q")
				if strings.Contains(q, "type:issue") {
					_ = json.NewEncoder(w).Encode(map[string]any{
						"total_count": 2,
						"items": []map[string]any{
							{
								"title":          "Add Developer Mode toggle",
								"number":         51,
								"html_url":       "https://github.com/alice/vylt/issues/51",
								"repository_url": "https://api.github.com/repos/alice/vylt",
							},
							{
								"title":          "Support GitHub Actions CI alerts",
								"number":         48,
								"html_url":       "https://github.com/alice/vylt/issues/48",
								"repository_url": "https://api.github.com/repos/alice/vylt",
							},
						},
					})
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"total_count": 1,
					"items": []map[string]any{
						{
							"title":          "feat: brown noise",
							"number":         42,
							"html_url":       "https://github.com/alice/vylt/pull/42",
							"repository_url": "https://api.github.com/repos/alice/vylt",
						},
					},
				})

			case "/repos/alice/vylt/actions/runs":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"workflow_runs": []map[string]any{
						{
							"id":         int64(778899),
							"name":       "CI / Build",
							"status":     "completed",
							"conclusion": "success",
							"html_url":   "https://github.com/alice/vylt/actions/runs/778899",
						},
					},
				})

			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		client := &Client{
			BaseRESTURL: srv.URL,
			HTTPClient:  srv.Client(),
			Now:         func() time.Time { return fixedNow },
		}

		snap, _, _, err := client.Fetch(context.Background(), "alice", "", "")
		if err != nil {
			t.Fatalf("Fetch error: %v", err)
		}
		if len(snap.OpenPRItems) != 1 || snap.OpenPRItems[0].Kind != "pr" || snap.OpenPRItems[0].Number != 42 {
			t.Errorf("unexpected OpenPRItems: %+v", snap.OpenPRItems)
		}
		if len(snap.AssignedIssues) != 2 {
			t.Fatalf("len(AssignedIssues) = %d, want 2", len(snap.AssignedIssues))
		}
		if snap.AssignedIssues[0].Number != 51 || snap.AssignedIssues[0].Kind != "issue" || snap.AssignedIssues[0].Repo != "alice/vylt" {
			t.Errorf("AssignedIssues[0] = %+v", snap.AssignedIssues[0])
		}
		if snap.AssignedIssues[1].Number != 48 || snap.AssignedIssues[1].Kind != "issue" {
			t.Errorf("AssignedIssues[1] = %+v", snap.AssignedIssues[1])
		}
		if snap.LatestCI == nil || snap.LatestCI.RunID != 778899 {
			t.Errorf("LatestCI = %+v, want RunID=778899", snap.LatestCI)
		}
	})

	t.Run("GraphQL", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/graphql":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"data": map[string]any{
						"user": map[string]any{
							"contributionsCollection": map[string]any{
								"contributionCalendar": map[string]any{
									"totalContributions": 42,
									"weeks":              []map[string]any{},
								},
							},
							"pullRequests": map[string]any{
								"totalCount": 1,
								"nodes": []map[string]any{
									{
										"title":      "feat: pr",
										"number":     10,
										"url":        "https://github.com/bob/vylt/pull/10",
										"repository": map[string]any{"nameWithOwner": "bob/vylt"},
									},
								},
							},
							"issues": map[string]any{
								"nodes": []map[string]any{
									{
										"title":      "Fix CI alert",
										"number":     55,
										"url":        "https://github.com/bob/vylt/issues/55",
										"repository": map[string]any{"nameWithOwner": "bob/vylt"},
									},
								},
							},
						},
					},
				})

			case "/users/bob/events":
				_ = json.NewEncoder(w).Encode([]map[string]any{
					{
						"type":       "PushEvent",
						"created_at": fixedNow.Add(-5 * time.Minute).Format(time.RFC3339),
						"repo":       map[string]any{"name": "bob/vylt"},
						"payload":    map[string]any{"size": 1},
					},
				})

			case "/repos/bob/vylt/actions/runs":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"workflow_runs": []map[string]any{
						{
							"id":         int64(990011),
							"name":       "Go Test",
							"status":     "completed",
							"conclusion": "failure",
							"html_url":   "https://github.com/bob/vylt/actions/runs/990011",
						},
					},
				})

			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		client := &Client{
			BaseRESTURL: srv.URL,
			GraphQLURL:  srv.URL + "/graphql",
			HTTPClient:  srv.Client(),
			Now:         func() time.Time { return fixedNow },
		}

		snap, _, _, err := client.Fetch(context.Background(), "bob", "token-xyz", "")
		if err != nil {
			t.Fatalf("Fetch error: %v", err)
		}
		if len(snap.OpenPRItems) != 1 || snap.OpenPRItems[0].Kind != "pr" {
			t.Errorf("unexpected OpenPRItems: %+v", snap.OpenPRItems)
		}
		if len(snap.AssignedIssues) != 1 {
			t.Fatalf("len(AssignedIssues) = %d, want 1", len(snap.AssignedIssues))
		}
		if snap.AssignedIssues[0].Number != 55 || snap.AssignedIssues[0].Kind != "issue" || snap.AssignedIssues[0].Repo != "bob/vylt" {
			t.Errorf("AssignedIssues[0] = %+v", snap.AssignedIssues[0])
		}
		if snap.LatestCI == nil || snap.LatestCI.RunID != 990011 || snap.LatestCI.Status != "failure" {
			t.Errorf("LatestCI = %+v, want RunID=990011 failure", snap.LatestCI)
		}
	})
}

func TestManagerOnCIChange(t *testing.T) {
	fixedNow := time.Date(2026, 4, 15, 18, 0, 0, 0, time.UTC)
	var step atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/users/dev/events/public":
			w.Header().Set("ETag", fmt.Sprintf(`"ci-v-%d"`, step.Load()))
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{
					"type":       "PushEvent",
					"created_at": fixedNow.Add(-5 * time.Minute).Format(time.RFC3339),
					"repo":       map[string]any{"name": "dev/vylt"},
					"payload":    map[string]any{"size": 1},
				},
			})

		case "/search/issues":
			_, _ = w.Write([]byte(`{"total_count": 0, "items": []}`))

		case "/repos/dev/vylt/actions/runs":
			var run map[string]any
			switch step.Load() {
			case 0: // Initial load: already in_progress -> must NOT fire
				run = map[string]any{
					"id":         int64(200),
					"name":       "CI / Build",
					"status":     "in_progress",
					"conclusion": "",
					"html_url":   "https://github.com/dev/vylt/actions/runs/200",
				}
			case 1, 2: // Completed success (1 fires, 2 repeats same run -> must NOT fire)
				run = map[string]any{
					"id":         int64(200),
					"name":       "CI / Build",
					"status":     "completed",
					"conclusion": "success",
					"html_url":   "https://github.com/dev/vylt/actions/runs/200",
				}
			case 3: // New run completed with failure -> MUST fire
				run = map[string]any{
					"id":         int64(201),
					"name":       "CI / Build",
					"status":     "completed",
					"conclusion": "failure",
					"html_url":   "https://github.com/dev/vylt/actions/runs/201",
				}
			case 4: // Initial load already success (after re-config) -> must NOT fire
				run = map[string]any{
					"id":         int64(300),
					"name":       "CI / Build",
					"status":     "completed",
					"conclusion": "success",
					"html_url":   "https://github.com/dev/vylt/actions/runs/300",
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"workflow_runs": []map[string]any{run},
			})

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &Client{
		BaseRESTURL: srv.URL,
		HTTPClient:  srv.Client(),
		Now:         func() time.Time { return fixedNow },
	}
	mgr := NewManagerWithClient(client)

	var got []CIStatus
	mgr.SetOnCIChange(func(ci CIStatus) {
		got = append(got, ci)
	})
	mgr.ApplyConfig(true, "dev", "", 5)

	// Step 0: initial load (in_progress) -> no callback
	step.Store(0)
	mgr.RefreshSync(context.Background())
	if len(got) != 0 {
		t.Fatalf("step 0: OnCIChange fired %d times on initial load, want 0", len(got))
	}

	// Step 1: in_progress -> success -> fires once
	step.Store(1)
	mgr.RefreshSync(context.Background())
	if len(got) != 1 || got[0].RunID != 200 || got[0].Status != "success" {
		t.Fatalf("step 1: got %+v, want 1 event (RunID=200, success)", got)
	}

	// Step 2: same run repeated -> no new callback
	step.Store(2)
	mgr.RefreshSync(context.Background())
	if len(got) != 1 {
		t.Fatalf("step 2: OnCIChange fired on repeated run, got %d total", len(got))
	}

	// Step 3: new run failure -> fires second time
	step.Store(3)
	mgr.RefreshSync(context.Background())
	if len(got) != 2 || got[1].RunID != 201 || got[1].Status != "failure" {
		t.Fatalf("step 3: got %+v, want 2nd event (RunID=201, failure)", got)
	}

	// Step 4: identity reset + initial load already success -> must NOT fire
	mgr.ApplyConfig(false, "dev", "", 5)
	mgr.ApplyConfig(true, "dev", "", 5)
	step.Store(4)
	mgr.RefreshSync(context.Background())
	if len(got) != 2 {
		t.Fatalf("step 4: OnCIChange fired on initial success load after reset, got %d total", len(got))
	}
}
