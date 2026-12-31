package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseRESTURL = "https://api.github.com"
	defaultGraphQLURL  = "https://api.github.com/graphql"
	userAgent          = "Vylt/1.9.0"
	maxRecentEvents    = 3
	maxOpenPRItems     = 3
)

// Error codes returned by Client.Fetch.
var (
	ErrUserNotFound = errors.New("user_not_found")
	ErrRateLimited  = errors.New("rate_limited")
	ErrInvalidToken = errors.New("invalid_token")
	ErrNetwork      = errors.New("network_error")
)

// ErrorCode maps an error returned by Client.Fetch to a short machine-readable code.
func ErrorCode(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrUserNotFound):
		return ErrUserNotFound.Error()
	case errors.Is(err, ErrRateLimited):
		return ErrRateLimited.Error()
	case errors.Is(err, ErrInvalidToken):
		return ErrInvalidToken.Error()
	case errors.Is(err, ErrNetwork):
		return ErrNetwork.Error()
	default:
		return err.Error()
	}
}

// Client fetches GitHub activity via GraphQL (with token) or public REST (without token).
type Client struct {
	BaseRESTURL string
	GraphQLURL  string
	HTTPClient  *http.Client
	Now         func() time.Time
}

// NewClient returns a Client configured with default GitHub API endpoints and a 10s timeout.
func NewClient() *Client {
	return &Client{
		BaseRESTURL: defaultBaseRESTURL,
		GraphQLURL:  defaultGraphQLURL,
		HTTPClient:  &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *Client) restURL() string {
	if strings.TrimSpace(c.BaseRESTURL) == "" {
		return defaultBaseRESTURL
	}
	return strings.TrimRight(c.BaseRESTURL, "/")
}

func (c *Client) graphqlURL() string {
	if strings.TrimSpace(c.GraphQLURL) == "" {
		return defaultGraphQLURL
	}
	return c.GraphQLURL
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Fetch retrieves a Snapshot for username.
// When token != "", it uses GitHub GraphQL for full contribution calendar + open PRs,
// complemented by recent events. When token == "", it uses public REST with ETag caching.
func (c *Client) Fetch(ctx context.Context, username, token, prevETag string) (Snapshot, string, bool, error) {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	token = strings.TrimSpace(token)
	if username == "" {
		return Snapshot{}, prevETag, false, fmt.Errorf("%w: empty username", ErrUserNotFound)
	}
	if ctx == nil {
		ctx = context.Background()
	}

	if token != "" {
		snap, err := c.fetchGraphQL(ctx, username, token)
		return snap, "", false, err
	}
	return c.fetchPublicREST(ctx, username, prevETag)
}

const graphQLContributionsQuery = `query($login: String!, $from: DateTime!, $to: DateTime!) {
  user(login: $login) {
    contributionsCollection(from: $from, to: $to) {
      contributionCalendar {
        totalContributions
        weeks {
          contributionDays {
            date
            contributionCount
            contributionLevel
          }
        }
      }
    }
    pullRequests(first: 3, states: OPEN, orderBy: {field: UPDATED_AT, direction: DESC}) {
      totalCount
      nodes {
        title
        number
        url
        repository {
          nameWithOwner
        }
      }
    }
    issues(first: 3, states: OPEN, filterBy: {assignee: $login}, orderBy: {field: UPDATED_AT, direction: DESC}) {
      nodes {
        title
        number
        url
        repository {
          nameWithOwner
        }
      }
    }
  }
}`

type graphQLRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables"`
}

type graphQLResponse struct {
	Data struct {
		User *struct {
			ContributionsCollection struct {
				ContributionCalendar struct {
					TotalContributions int `json:"totalContributions"`
					Weeks              []struct {
						ContributionDays []struct {
							Date              string `json:"date"`
							ContributionCount int    `json:"contributionCount"`
							ContributionLevel string `json:"contributionLevel"`
						} `json:"contributionDays"`
					} `json:"weeks"`
				} `json:"contributionCalendar"`
			} `json:"contributionsCollection"`
			PullRequests struct {
				TotalCount int `json:"totalCount"`
				Nodes      []struct {
					Title      string `json:"title"`
					Number     int    `json:"number"`
					URL        string `json:"url"`
					Repository struct {
						NameWithOwner string `json:"nameWithOwner"`
					} `json:"repository"`
				} `json:"nodes"`
			} `json:"pullRequests"`
			Issues struct {
				Nodes []struct {
					Title      string `json:"title"`
					Number     int    `json:"number"`
					URL        string `json:"url"`
					Repository struct {
						NameWithOwner string `json:"nameWithOwner"`
					} `json:"repository"`
				} `json:"nodes"`
			} `json:"issues"`
		} `json:"user"`
	} `json:"data"`
	Errors []struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"errors"`
}

func (c *Client) fetchGraphQL(ctx context.Context, username, token string) (Snapshot, error) {
	now := c.now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	from := today.AddDate(0, 0, -364).UTC().Format(time.RFC3339)
	to := now.UTC().Format(time.RFC3339)

	bodyBytes, err := json.Marshal(graphQLRequest{
		Query: graphQLContributionsQuery,
		Variables: map[string]any{
			"login": username,
			"from":  from,
			"to":    to,
		},
	})
	if err != nil {
		return Snapshot{}, fmt.Errorf("marshal graphql request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.graphqlURL(), bytes.NewReader(bodyBytes))
	if err != nil {
		return Snapshot{}, fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return Snapshot{}, fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	defer resp.Body.Close()

	if err := mapHTTPStatusError(resp.StatusCode); err != nil {
		return Snapshot{}, err
	}

	var gqlResp graphQLResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&gqlResp); err != nil {
		return Snapshot{}, fmt.Errorf("decode graphql response: %w", err)
	}

	for _, e := range gqlResp.Errors {
		msgLower := strings.ToLower(e.Message)
		if strings.EqualFold(e.Type, "NOT_FOUND") || strings.Contains(msgLower, "could not resolve to a user") {
			return Snapshot{}, fmt.Errorf("%w: %s", ErrUserNotFound, e.Message)
		}
		if strings.Contains(msgLower, "rate limit") {
			return Snapshot{}, fmt.Errorf("%w: %s", ErrRateLimited, e.Message)
		}
	}
	if gqlResp.Data.User == nil {
		if len(gqlResp.Errors) > 0 {
			return Snapshot{}, fmt.Errorf("graphql error: %s", gqlResp.Errors[0].Message)
		}
		return Snapshot{}, fmt.Errorf("%w: user %q", ErrUserNotFound, username)
	}

	cal := gqlResp.Data.User.ContributionsCollection.ContributionCalendar
	dayCounts := make(map[string]int, 370)
	dayLevels := make(map[string]int, 370)
	for _, w := range cal.Weeks {
		for _, d := range w.ContributionDays {
			dayCounts[d.Date] = d.ContributionCount
			if d.ContributionLevel != "" {
				dayLevels[d.Date] = parseGraphQLLevel(d.ContributionLevel, d.ContributionCount)
			} else {
				dayLevels[d.Date] = countToLevel(d.ContributionCount)
			}
		}
	}

	heatmap := buildHeatmap(today, dayCounts, dayLevels)
	todayKey := today.Format("2006-01-02")
	todayCommits := dayCounts[todayKey]
	weekCommits := sumLastNDays(today, dayCounts, 7)
	streakDays := calcStreak(today, dayCounts)

	var openPRItems []OpenPRItem
	for _, node := range gqlResp.Data.User.PullRequests.Nodes {
		if len(openPRItems) >= maxOpenPRItems {
			break
		}
		openPRItems = append(openPRItems, OpenPRItem{
			Title:  firstLine(node.Title),
			Repo:   strings.TrimSpace(node.Repository.NameWithOwner),
			Number: node.Number,
			URL:    strings.TrimSpace(node.URL),
			Kind:   "pr",
		})
	}

	var assignedIssues []OpenPRItem
	for _, node := range gqlResp.Data.User.Issues.Nodes {
		if len(assignedIssues) >= maxOpenPRItems {
			break
		}
		assignedIssues = append(assignedIssues, OpenPRItem{
			Title:  firstLine(node.Title),
			Repo:   strings.TrimSpace(node.Repository.NameWithOwner),
			Number: node.Number,
			URL:    strings.TrimSpace(node.URL),
			Kind:   "issue",
		})
	}

	snap := Snapshot{
		Configured:        true,
		Username:          username,
		HasToken:          true,
		TodayCommits:      todayCommits,
		WeekCommits:       weekCommits,
		TotalYearContribs: cal.TotalContributions,
		StreakDays:        streakDays,
		OpenPRs:           gqlResp.Data.User.PullRequests.TotalCount,
		OpenPRItems:       openPRItems,
		AssignedIssues:    assignedIssues,
		Heatmap:           heatmap,
		UpdatedAt:         now,
	}

	// Best-effort complement: fetch recent events to populate LastRepo / LastCommitMsg / Recent.
	if events, err := c.fetchRecentEventsBestEffort(ctx, username, token); err == nil && len(events) > 0 {
		applyEventsSummary(&snap, events)
	}
	if snap.LastRepo != "" {
		snap.LatestCI = c.fetchLatestCI(ctx, snap.LastRepo, token)
	}

	return snap, nil
}

func (c *Client) fetchRecentEventsBestEffort(ctx context.Context, username, token string) ([]ghEvent, error) {
	endpoint := fmt.Sprintf("%s/users/%s/events?per_page=30", c.restURL(), url.PathEscape(username))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	var events []ghEvent
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&events); err != nil {
		return nil, err
	}
	return events, nil
}

type ghEvent struct {
	Type      string          `json:"type"`
	CreatedAt time.Time       `json:"created_at"`
	Repo      struct {
		Name string `json:"name"`
	} `json:"repo"`
	Payload json.RawMessage `json:"payload"`
}

type ghPushPayload struct {
	Size    int    `json:"size"`
	Head    string `json:"head"`
	Commits []struct {
		SHA     string `json:"sha"`
		Message string `json:"message"`
	} `json:"commits"`
}

type ghPRPayload struct {
	Action      string `json:"action"`
	Number      int    `json:"number"`
	PullRequest struct {
		Title   string `json:"title"`
		State   string `json:"state"`
		Number  int    `json:"number"`
		HTMLURL string `json:"html_url"`
	} `json:"pull_request"`
}

type ghIssuePayload struct {
	Action string `json:"action"`
	Issue  struct {
		Title   string `json:"title"`
		HTMLURL string `json:"html_url"`
	} `json:"issue"`
}

func (c *Client) fetchPublicREST(ctx context.Context, username, prevETag string) (Snapshot, string, bool, error) {
	now := c.now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	endpoint := fmt.Sprintf("%s/users/%s/events/public?per_page=100", c.restURL(), url.PathEscape(username))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Snapshot{}, prevETag, false, fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)
	if prevETag != "" {
		req.Header.Set("If-None-Match", prevETag)
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return Snapshot{}, prevETag, false, fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		return Snapshot{}, prevETag, true, nil
	}
	if err := mapHTTPStatusError(resp.StatusCode); err != nil {
		return Snapshot{}, prevETag, false, err
	}

	newETag := resp.Header.Get("ETag")
	if newETag == "" {
		newETag = prevETag
	}

	var events []ghEvent
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&events); err != nil {
		return Snapshot{}, newETag, false, fmt.Errorf("decode events: %w", err)
	}

	dayCounts := make(map[string]int, heatmapDays)
	prStates := make(map[string]string) // key: repo#number -> latest known state

	for _, ev := range events {
		dayKey := ev.CreatedAt.In(now.Location()).Format("2006-01-02")
		switch ev.Type {
		case "PushEvent":
			var p ghPushPayload
			_ = json.Unmarshal(ev.Payload, &p)
			n := p.Size
			if n <= 0 {
				n = len(p.Commits)
			}
			if n <= 0 {
				n = 1
			}
			dayCounts[dayKey] += n
		case "PullRequestEvent":
			var p ghPRPayload
			if err := json.Unmarshal(ev.Payload, &p); err == nil {
				num := p.Number
				if num == 0 {
					num = p.PullRequest.Number
				}
				key := fmt.Sprintf("%s#%d", ev.Repo.Name, num)
				// Events arrive newest-first; record only the most recent state per PR.
				if _, exists := prStates[key]; !exists {
					switch strings.ToLower(p.Action) {
					case "opened", "reopened":
						prStates[key] = "open"
					case "closed":
						prStates[key] = "closed"
					default:
						if strings.EqualFold(p.PullRequest.State, "open") {
							prStates[key] = "open"
						} else if strings.EqualFold(p.PullRequest.State, "closed") {
							prStates[key] = "closed"
						}
					}
				}
			}
		}
	}

	estimatedOpenPRs := 0
	for _, st := range prStates {
		if st == "open" {
			estimatedOpenPRs++
		}
	}

	openPRs := estimatedOpenPRs
	var openPRItems []OpenPRItem
	var assignedIssues []OpenPRItem
	canExtraCalls := allowSearchPRs(resp.Header.Get("X-RateLimit-Remaining"))
	if canExtraCalls {
		if count, items, ok := c.fetchOpenPRs(ctx, username); ok {
			openPRs = count
			openPRItems = items
		}
		if issues, ok := c.fetchAssignedIssues(ctx, username, ""); ok {
			assignedIssues = issues
		}
	}

	heatmap := buildHeatmap(today, dayCounts, nil)
	todayKey := today.Format("2006-01-02")
	todayCommits := dayCounts[todayKey]
	weekCommits := sumLastNDays(today, dayCounts, 7)
	streakDays := calcStreak(today, dayCounts)

	snap := Snapshot{
		Configured:     true,
		Username:       username,
		HasToken:       false,
		TodayCommits:   todayCommits,
		WeekCommits:    weekCommits,
		StreakDays:     streakDays,
		OpenPRs:        openPRs,
		OpenPRItems:    openPRItems,
		AssignedIssues: assignedIssues,
		Heatmap:        heatmap,
		UpdatedAt:      now,
	}
	applyEventsSummary(&snap, events)
	if canExtraCalls && snap.LastRepo != "" {
		snap.LatestCI = c.fetchLatestCI(ctx, snap.LastRepo, "")
	}

	return snap, newETag, false, nil
}

func allowSearchPRs(remainingHeader string) bool {
	if strings.TrimSpace(remainingHeader) == "" {
		return true
	}
	rem, err := strconv.Atoi(strings.TrimSpace(remainingHeader))
	if err != nil {
		return true
	}
	return rem > 5
}

func (c *Client) fetchOpenPRs(ctx context.Context, username string) (int, []OpenPRItem, bool) {
	q := url.QueryEscape(fmt.Sprintf("author:%s type:pr state:open", username))
	endpoint := fmt.Sprintf("%s/search/issues?q=%s&per_page=%d", c.restURL(), q, maxOpenPRItems)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, nil, false
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return 0, nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, nil, false
	}

	var out struct {
		TotalCount int `json:"total_count"`
		Items      []struct {
			Title         string `json:"title"`
			Number        int    `json:"number"`
			HTMLURL       string `json:"html_url"`
			RepositoryURL string `json:"repository_url"`
		} `json:"items"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return 0, nil, false
	}

	var items []OpenPRItem
	for _, it := range out.Items {
		if len(items) >= maxOpenPRItems {
			break
		}
		items = append(items, OpenPRItem{
			Title:  firstLine(it.Title),
			Repo:   repoFromAPIURL(it.RepositoryURL),
			Number: it.Number,
			URL:    strings.TrimSpace(it.HTMLURL),
			Kind:   "pr",
		})
	}
	return out.TotalCount, items, true
}

func (c *Client) fetchAssignedIssues(ctx context.Context, username, token string) ([]OpenPRItem, bool) {
	q := url.QueryEscape(fmt.Sprintf("assignee:%s type:issue state:open", username))
	endpoint := fmt.Sprintf("%s/search/issues?q=%s&per_page=%d", c.restURL(), q, maxOpenPRItems)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, false
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}

	var out struct {
		Items []struct {
			Title         string `json:"title"`
			Number        int    `json:"number"`
			HTMLURL       string `json:"html_url"`
			RepositoryURL string `json:"repository_url"`
		} `json:"items"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return nil, false
	}

	var items []OpenPRItem
	for _, it := range out.Items {
		if len(items) >= maxOpenPRItems {
			break
		}
		items = append(items, OpenPRItem{
			Title:  firstLine(it.Title),
			Repo:   repoFromAPIURL(it.RepositoryURL),
			Number: it.Number,
			URL:    strings.TrimSpace(it.HTMLURL),
			Kind:   "issue",
		})
	}
	return items, true
}

func (c *Client) fetchLatestCI(ctx context.Context, repo, token string) *CIStatus {
	repo = strings.TrimSpace(repo)
	parts := strings.SplitN(repo, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil
	}

	endpoint := fmt.Sprintf("%s/repos/%s/%s/actions/runs?per_page=1",
		c.restURL(), url.PathEscape(parts[0]), url.PathEscape(parts[1]))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}

	var out struct {
		WorkflowRuns []struct {
			ID         int64  `json:"id"`
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
			HTMLURL    string `json:"html_url"`
		} `json:"workflow_runs"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return nil
	}
	if len(out.WorkflowRuns) == 0 {
		return nil
	}

	run := out.WorkflowRuns[0]
	status := mapWorkflowStatus(run.Status, run.Conclusion)
	return &CIStatus{
		RunID:    run.ID,
		Repo:     repo,
		Workflow: strings.TrimSpace(run.Name),
		Status:   status,
		URL:      strings.TrimSpace(run.HTMLURL),
	}
}

func mapWorkflowStatus(status, conclusion string) string {
	if !strings.EqualFold(strings.TrimSpace(status), "completed") {
		return "in_progress"
	}
	switch strings.ToLower(strings.TrimSpace(conclusion)) {
	case "success":
		return "success"
	case "failure", "timed_out", "cancelled":
		return "failure"
	default:
		return "unknown"
	}
}

func repoFromAPIURL(repoURL string) string {
	repoURL = strings.TrimSpace(repoURL)
	if idx := strings.Index(repoURL, "/repos/"); idx >= 0 {
		return strings.Trim(repoURL[idx+len("/repos/"):], "/")
	}
	return ""
}

func applyEventsSummary(snap *Snapshot, events []ghEvent) {
	var recent []RecentEvent
	foundLastPush := false

	for _, ev := range events {
		switch ev.Type {
		case "PushEvent":
			var p ghPushPayload
			_ = json.Unmarshal(ev.Payload, &p)
			n := p.Size
			if n <= 0 {
				n = len(p.Commits)
			}
			if n <= 0 {
				n = 1
			}
			msg := ""
			sha := ""
			if len(p.Commits) > 0 {
				lastCommit := p.Commits[len(p.Commits)-1]
				msg = firstLine(lastCommit.Message)
				sha = strings.TrimSpace(lastCommit.SHA)
			}
			if sha == "" {
				sha = strings.TrimSpace(p.Head)
			}
			if msg == "" {
				if n == 1 {
					msg = "Pushed 1 commit"
				} else {
					msg = fmt.Sprintf("Pushed %d commits", n)
				}
			}
			evURL := ""
			if ev.Repo.Name != "" {
				if sha != "" {
					evURL = fmt.Sprintf("https://github.com/%s/commit/%s", ev.Repo.Name, sha)
				} else {
					evURL = fmt.Sprintf("https://github.com/%s", ev.Repo.Name)
				}
			}
			if !foundLastPush {
				snap.LastRepo = ev.Repo.Name
				snap.LastCommitMsg = msg
				snap.LastEventAt = ev.CreatedAt
				foundLastPush = true
			}
			if len(recent) < maxRecentEvents {
				recent = append(recent, RecentEvent{
					Repo:    ev.Repo.Name,
					Message: msg,
					Kind:    "push",
					Commits: n,
					At:      ev.CreatedAt,
					URL:     evURL,
				})
			}

		case "PullRequestEvent":
			var p ghPRPayload
			_ = json.Unmarshal(ev.Payload, &p)
			msg := firstLine(p.PullRequest.Title)
			if msg == "" {
				msg = strings.TrimSpace(p.Action + " pull request")
			}
			evURL := strings.TrimSpace(p.PullRequest.HTMLURL)
			if evURL == "" && ev.Repo.Name != "" {
				evURL = fmt.Sprintf("https://github.com/%s/pulls", ev.Repo.Name)
			}
			if len(recent) < maxRecentEvents {
				recent = append(recent, RecentEvent{
					Repo:    ev.Repo.Name,
					Message: msg,
					Kind:    "pr",
					At:      ev.CreatedAt,
					URL:     evURL,
				})
			}

		case "IssuesEvent":
			var p ghIssuePayload
			_ = json.Unmarshal(ev.Payload, &p)
			msg := firstLine(p.Issue.Title)
			if msg == "" {
				msg = strings.TrimSpace(p.Action + " issue")
			}
			evURL := strings.TrimSpace(p.Issue.HTMLURL)
			if evURL == "" && ev.Repo.Name != "" {
				evURL = fmt.Sprintf("https://github.com/%s/issues", ev.Repo.Name)
			}
			if len(recent) < maxRecentEvents {
				recent = append(recent, RecentEvent{
					Repo:    ev.Repo.Name,
					Message: msg,
					Kind:    "issue",
					At:      ev.CreatedAt,
					URL:     evURL,
				})
			}
		}

		if foundLastPush && len(recent) >= maxRecentEvents {
			break
		}
	}

	if !foundLastPush && len(recent) > 0 {
		snap.LastRepo = recent[0].Repo
		snap.LastCommitMsg = recent[0].Message
		snap.LastEventAt = recent[0].At
	}
	snap.Recent = recent
}

func buildHeatmap(today time.Time, counts map[string]int, levels map[string]int) []ContributionDay {
	days := make([]ContributionDay, heatmapDays)
	for i := 0; i < heatmapDays; i++ {
		d := today.AddDate(0, 0, -(heatmapDays - 1 - i))
		key := d.Format("2006-01-02")
		c := counts[key]
		lvl := countToLevel(c)
		if levels != nil {
			if mapped, ok := levels[key]; ok {
				lvl = mapped
			}
		}
		days[i] = ContributionDay{
			Date:  key,
			Count: c,
			Level: lvl,
		}
	}
	return days
}

func sumLastNDays(today time.Time, counts map[string]int, n int) int {
	total := 0
	for i := 0; i < n; i++ {
		key := today.AddDate(0, 0, -i).Format("2006-01-02")
		total += counts[key]
	}
	return total
}

func calcStreak(today time.Time, counts map[string]int) int {
	startOffset := 0
	if counts[today.Format("2006-01-02")] == 0 {
		startOffset = 1
	}
	streak := 0
	for i := startOffset; i < 366; i++ {
		key := today.AddDate(0, 0, -i).Format("2006-01-02")
		if counts[key] > 0 {
			streak++
		} else {
			break
		}
	}
	return streak
}

func parseGraphQLLevel(level string, count int) int {
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case "NONE":
		return 0
	case "FIRST_QUARTILE":
		return 1
	case "SECOND_QUARTILE":
		return 2
	case "THIRD_QUARTILE":
		return 3
	case "FOURTH_QUARTILE":
		return 4
	default:
		return countToLevel(count)
	}
}

func mapHTTPStatusError(status int) error {
	switch status {
	case http.StatusOK:
		return nil
	case http.StatusNotFound:
		return fmt.Errorf("%w: HTTP 404", ErrUserNotFound)
	case http.StatusUnauthorized:
		return fmt.Errorf("%w: HTTP 401", ErrInvalidToken)
	case http.StatusForbidden, http.StatusTooManyRequests:
		return fmt.Errorf("%w: HTTP %d", ErrRateLimited, status)
	default:
		if status >= 500 {
			return fmt.Errorf("%w: HTTP %d", ErrNetwork, status)
		}
		return fmt.Errorf("unexpected HTTP status %d", status)
	}
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if idx := strings.IndexAny(s, "\r\n"); idx >= 0 {
		return strings.TrimSpace(s[:idx])
	}
	return s
}
