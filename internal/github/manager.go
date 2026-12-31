package github

import (
	"context"
	"strings"
	"sync"
	"time"
)

const (
	defaultPollMinutes = 5
	minPollMinutes     = 1
)

// Manager coordinates periodic GitHub polling, snapshot caching, demo mode,
// and callbacks for UI updates and new commit detection.
type Manager struct {
	mu     sync.RWMutex
	client *Client

	enabled  bool
	username string
	token    string
	pollMin  int
	demoMode bool

	snapshot         Snapshot
	etag             string
	initialized      bool
	lastCommitDay    string
	lastTodayCommits int
	lastCIRunID      int64
	lastCIStatus     string

	onChange     func()
	onNewCommits func(delta int, repo string)
	onCIChange   func(CIStatus)

	started   bool
	stopCh    chan struct{}
	refreshCh chan struct{}
	configCh  chan struct{}
	wg        sync.WaitGroup
}

// NewManager creates a Manager backed by the default GitHub API client.
func NewManager() *Manager {
	return NewManagerWithClient(NewClient())
}

// NewManagerWithClient creates a Manager using a custom Client (useful for tests).
func NewManagerWithClient(client *Client) *Manager {
	if client == nil {
		client = NewClient()
	}
	return &Manager{
		client:    client,
		pollMin:   defaultPollMinutes,
		refreshCh: make(chan struct{}, 1),
		configCh:  make(chan struct{}, 1),
	}
}

// Start launches the background polling loop. It is idempotent.
func (m *Manager) Start() {
	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return
	}
	m.started = true
	m.stopCh = make(chan struct{})
	stopCh := m.stopCh
	m.wg.Add(1)
	m.mu.Unlock()

	go m.loop(stopCh)
}

// Stop terminates the background polling loop and waits for it to exit. It is idempotent.
func (m *Manager) Stop() {
	m.mu.Lock()
	if !m.started {
		m.mu.Unlock()
		return
	}
	m.started = false
	close(m.stopCh)
	m.mu.Unlock()

	m.wg.Wait()
}

// ApplyConfig updates the GitHub polling configuration and triggers a refresh if configured.
func (m *Manager) ApplyConfig(enabled bool, username, token string, pollMin int) {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	token = strings.TrimSpace(token)
	if pollMin < minPollMinutes {
		pollMin = defaultPollMinutes
	}

	m.mu.Lock()
	identityChanged := m.username != username || m.token != token
	wasConfigured := m.enabled && m.username != ""
	isConfigured := enabled && username != ""

	m.enabled = enabled
	m.username = username
	m.token = token
	m.pollMin = pollMin

	if identityChanged || !isConfigured {
		m.etag = ""
		m.initialized = false
		m.lastCommitDay = ""
		m.lastTodayCommits = 0
		m.lastCIRunID = 0
		m.lastCIStatus = ""
	}

	if !isConfigured {
		m.snapshot = Snapshot{
			Configured: false,
			Username:   username,
			HasToken:   token != "",
		}
	} else if identityChanged || !wasConfigured {
		m.snapshot = Snapshot{
			Configured: true,
			Username:   username,
			HasToken:   token != "",
			Loading:    true,
		}
	}
	onChange := m.onChange
	m.mu.Unlock()

	if onChange != nil {
		onChange()
	}

	select {
	case m.configCh <- struct{}{}:
	default:
	}

	if isConfigured {
		m.RefreshNow()
	}
}

// RefreshNow schedules an immediate asynchronous refresh if configured.
func (m *Manager) RefreshNow() {
	m.mu.RLock()
	configured := m.enabled && m.username != ""
	m.mu.RUnlock()
	if !configured {
		return
	}

	select {
	case m.refreshCh <- struct{}{}:
	default:
	}
}

// RefreshSync performs a synchronous fetch and returns the resulting Snapshot.
func (m *Manager) RefreshSync(ctx context.Context) Snapshot {
	m.mu.Lock()
	if m.demoMode {
		m.mu.Unlock()
		return DemoSnapshot()
	}
	enabled := m.enabled
	username := m.username
	token := m.token
	prevETag := m.etag
	if !enabled || username == "" {
		m.snapshot = Snapshot{
			Configured: false,
			Username:   username,
			HasToken:   token != "",
		}
		snap := m.snapshot.Clone()
		m.mu.Unlock()
		return snap
	}
	m.snapshot.Configured = true
	m.snapshot.Username = username
	m.snapshot.HasToken = token != ""
	m.snapshot.Loading = true
	m.mu.Unlock()

	fetched, newETag, notModified, err := m.client.Fetch(ctx, username, token, prevETag)

	var (
		onChange     func()
		onNewCommits func(int, string)
		onCIChange   func(CIStatus)
		commitDelta  int
		commitRepo   string
		ciNotify     CIStatus
		fireCI       bool
		result       Snapshot
	)

	m.mu.Lock()
	// Verify config did not change while the request was in flight.
	if m.username != username || m.token != token || !m.enabled {
		result = m.snapshot.Clone()
		m.mu.Unlock()
		return result
	}

	if err != nil {
		m.snapshot.Configured = true
		m.snapshot.Username = username
		m.snapshot.HasToken = token != ""
		m.snapshot.Loading = false
		m.snapshot.Error = ErrorCode(err)
	} else if notModified {
		m.etag = newETag
		m.snapshot.Loading = false
		m.snapshot.Error = ""
		m.snapshot.UpdatedAt = m.client.now()
	} else {
		m.etag = newETag
		fetched.Loading = false
		fetched.Error = ""
		m.snapshot = fetched

		today := m.client.now().Format("2006-01-02")
		if !m.initialized {
			m.initialized = true
			m.lastCommitDay = today
			m.lastTodayCommits = fetched.TodayCommits
			if fetched.LatestCI != nil {
				m.lastCIRunID = fetched.LatestCI.RunID
				m.lastCIStatus = fetched.LatestCI.Status
			}
		} else {
			if m.lastCommitDay == today {
				if fetched.TodayCommits > m.lastTodayCommits {
					commitDelta = fetched.TodayCommits - m.lastTodayCommits
					commitRepo = fetched.LastRepo
					m.lastTodayCommits = fetched.TodayCommits
				} else if fetched.TodayCommits < m.lastTodayCommits {
					m.lastTodayCommits = fetched.TodayCommits
				}
			} else {
				m.lastCommitDay = today
				m.lastTodayCommits = fetched.TodayCommits
			}

			if fetched.LatestCI != nil {
				ci := *fetched.LatestCI
				isTerminal := ci.Status == "success" || ci.Status == "failure"
				changed := ci.RunID != m.lastCIRunID || ci.Status != m.lastCIStatus
				if isTerminal && changed {
					ciNotify = ci
					fireCI = true
				}
				m.lastCIRunID = ci.RunID
				m.lastCIStatus = ci.Status
			}
		}
	}

	onChange = m.onChange
	if commitDelta > 0 {
		onNewCommits = m.onNewCommits
	}
	if fireCI {
		onCIChange = m.onCIChange
	}
	result = m.snapshot.Clone()
	m.mu.Unlock()

	if onNewCommits != nil {
		onNewCommits(commitDelta, commitRepo)
	}
	if onCIChange != nil {
		onCIChange(ciNotify)
	}
	if onChange != nil {
		onChange()
	}
	return result
}

// Snapshot returns the current cached Snapshot (or DemoSnapshot when demo mode is active).
func (m *Manager) Snapshot() Snapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.demoMode {
		return DemoSnapshot()
	}
	return m.snapshot.Clone()
}

// SetDemoMode toggles demo mode and notifies listeners.
func (m *Manager) SetDemoMode(enabled bool) {
	m.mu.Lock()
	changed := m.demoMode != enabled
	m.demoMode = enabled
	onChange := m.onChange
	m.mu.Unlock()

	if changed && onChange != nil {
		onChange()
	}
}

// SetOnChange registers a callback invoked whenever the snapshot or mode changes.
func (m *Manager) SetOnChange(fn func()) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

// SetOnNewCommits registers a callback invoked when TodayCommits increases on the same day
// after the initial load has completed.
func (m *Manager) SetOnNewCommits(fn func(delta int, repo string)) {
	m.mu.Lock()
	m.onNewCommits = fn
	m.mu.Unlock()
}

// SetOnCIChange registers a callback invoked when a GitHub Actions workflow run
// completes with "success" or "failure" after the initial load has completed.
func (m *Manager) SetOnCIChange(fn func(CIStatus)) {
	m.mu.Lock()
	m.onCIChange = fn
	m.mu.Unlock()
}

func (m *Manager) pollInterval() time.Duration {
	m.mu.RLock()
	mins := m.pollMin
	m.mu.RUnlock()
	if mins < minPollMinutes {
		mins = defaultPollMinutes
	}
	return time.Duration(mins) * time.Minute
}

func (m *Manager) loop(stopCh <-chan struct{}) {
	defer m.wg.Done()

	ticker := time.NewTicker(m.pollInterval())
	defer ticker.Stop()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		<-stopCh
		cancel()
	}()

	// Initial refresh if already configured before Start().
	m.mu.RLock()
	initialConfigured := m.enabled && m.username != ""
	m.mu.RUnlock()
	if initialConfigured {
		m.RefreshSync(ctx)
	}

	for {
		select {
		case <-stopCh:
			return
		case <-m.configCh:
			ticker.Reset(m.pollInterval())
		case <-m.refreshCh:
			m.RefreshSync(ctx)
		case <-ticker.C:
			m.mu.RLock()
			configured := m.enabled && m.username != "" && !m.demoMode
			m.mu.RUnlock()
			if configured {
				m.RefreshSync(ctx)
			}
		}
	}
}
