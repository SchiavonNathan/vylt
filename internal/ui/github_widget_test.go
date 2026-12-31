//go:build windows

package ui

import (
	"testing"

	"vylt/internal/config"
	"vylt/internal/github"
	"vylt/internal/i18n"
	"vylt/internal/study"
)

func TestGitHubTaskbarWidgetRenderModesCIAndDPI(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	// Visibility strictly gated by DevMode && GitHubWidget
	cOff := config.Default()
	cOff.DevMode = false
	cOff.GitHubWidget = true
	if githubWidgetEnabledForConfig(cOff) {
		t.Fatal("GitHubWidget must stay hidden when DevMode=false")
	}
	cOn := config.Default()
	cOn.DevMode = true
	cOn.GitHubWidget = true
	if !githubWidgetEnabledForConfig(cOn) {
		t.Fatal("GitHubWidget should be enabled when DevMode=true && GitHubWidget=true")
	}
	cOn.GitHubWidget = false
	if githubWidgetEnabledForConfig(cOn) {
		t.Fatal("GitHubWidget must stay hidden when GitHubWidget=false")
	}

	base := github.DemoSnapshot()
	snFail := base.Clone()
	snFail.LatestCI = &github.CIStatus{Repo: "dev/vylt", Workflow: "CI", Status: "failure", URL: "https://github.com/dev/vylt/actions/runs/2"}
	snRun := base.Clone()
	snRun.LatestCI = &github.CIStatus{Repo: "dev/vylt", Workflow: "CI", Status: "in_progress", URL: "https://github.com/dev/vylt/actions/runs/3"}
	snUnconf := github.Snapshot{Configured: false}

	w := &GitHubWidget{}
	target := taskbarTarget{
		Index:     1,
		IsPrimary: true,
		TrayRc:    rect{Left: 0, Top: 1032, Right: 1920, Bottom: 1080},
		MonRc:     rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080},
	}

	snaps := []struct {
		name string
		sn   github.Snapshot
	}{
		{"success", base},
		{"failure", snFail},
		{"in_progress", snRun},
		{"unconfigured", snUnconf},
	}

	for _, sc := range snaps {
		for _, compact := range []bool{false, true} {
			cfg := config.Default()
			cfg.DevMode = true
			cfg.GitHubCompact = compact
			for _, scale := range []float32{1.0, 1.5} {
				bw, bh := w.computeSizeForConfig(sc.sn, cfg, target, scale)
				if bw <= 40 || bh <= 18 {
					t.Fatalf("unexpected github bar size %s compact=%v scale=%.2f: %dx%d", sc.name, compact, scale, bw, bh)
				}
				for _, light := range []bool{false, true} {
					c := newCanvas(0, int(bw), int(bh))
					if c == nil {
						t.Fatal("newCanvas failed")
					}
					renderGitHubTaskbarToCanvas(c, sc.sn, cfg, light, scale, true, false)
					c.PremultiplyAlpha()
					bg := rgb(20, 22, 26)
					if light {
						bg = rgb(238, 240, 244)
					}
					assertImageNotBlank(t, "github_bar_"+sc.name, compositeOverSolid(c, bg))
					c.Close()
				}
			}
		}
	}

	// Tooltip render (Dark & Light, configured & unconfigured)
	tip := &GitHubTooltip{scale: 1.5}
	for _, sn := range []github.Snapshot{base, snFail, snUnconf} {
		for _, light := range []bool{false, true} {
			tc := newCanvas(0, int(ghTipWidthLog*1.5), int(ghTipHeightLog*1.5))
			if tc == nil {
				t.Fatal("newCanvas github tooltip failed")
			}
			tip.renderToCanvas(tc, sn, light)
			assertImageNotBlank(t, "github_tooltip", tc.ToImage())
			tc.Close()
		}
	}
}

func TestGitHubUsernameSanitizationAndValidation(t *testing.T) {
	validCases := []struct {
		raw  string
		want string
	}{
		{"octocat", "octocat"},
		{"@octocat", "octocat"},
		{"  @SchiavonNathan  ", "SchiavonNathan"},
		{"https://github.com/SchiavonNathan", "SchiavonNathan"},
		{"https://github.com/SchiavonNathan/vylt", "SchiavonNathan"},
		{"http://www.github.com/dev-user-42?tab=repositories", "dev-user-42"},
		{"github.com/a-b-c", "a-b-c"},
	}
	for _, tc := range validCases {
		got := sanitizeGitHubUsername(tc.raw)
		if got != tc.want {
			t.Errorf("sanitizeGitHubUsername(%q) = %q, want %q", tc.raw, got, tc.want)
		}
		if !isValidGitHubUsername(got) {
			t.Errorf("isValidGitHubUsername(%q) = false, want true", got)
		}
	}

	invalidCases := []string{
		"",
		"Opção 1: usar modo público",
		"Opção",
		"-leading",
		"trailing-",
		"double--hyphen",
		"has space",
		"user_underscore",
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", // 40 chars
	}
	for _, raw := range invalidCases {
		san := sanitizeGitHubUsername(raw)
		if isValidGitHubUsername(san) {
			t.Errorf("expected invalid GitHub username for %q (sanitized=%q)", raw, san)
		}
	}
}

func TestGitHubFlyoutFormConnectedViewsAndUnifiedHeatmap(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	dir := t.TempDir()
	cfgStore := config.LoadFromDir(dir)
	ghDemo := github.DemoSnapshot()
	stDemo := study.DemoSnapshot()
	ghWithErr := ghDemo.Clone()
	ghWithErr.Error = github.ErrRateLimited.Error()
	ghFail := ghDemo.Clone()
	ghFail.LatestCI = &github.CIStatus{
		RunID:    99,
		Repo:     "student-dev/vylt",
		Workflow: "Release Build",
		Status:   "failure",
		URL:      "https://github.com/student-dev/vylt/actions/runs/99",
	}

	// 1. Render inline form, edit existing, connected (success/failure/error) across Dark/Light & 100%/150% DPI
	cases := []struct {
		name        string
		gh          github.Snapshot
		ghEditing   bool
		ghField     int
		ghUserDraft string
		ghFormErr   string
		wantHits    []string
	}{
		{
			name:        "form_focused",
			gh:          github.Snapshot{Configured: false},
			ghField:     ghFieldUser,
			ghUserDraft: "octocat",
			ghFormErr:   i18n.T().GitHubInvalidUser,
			wantHits: []string{
				"gh:field:user", "gh:clear:user",
				"gh:field:token", "gh:createtoken",
				"gh:save", "gh:import",
			},
		},
		{
			name:      "edit_existing",
			gh:        ghDemo,
			ghEditing: true,
			ghField:   ghFieldToken,
			wantHits: []string{
				"gh:field:user", "gh:field:token",
				"gh:save", "gh:cancel", "gh:import",
			},
		},
		{
			name: "connected_success",
			gh:   ghDemo,
			wantHits: []string{
				"gh:openprofile", "gh:edit", "gh:refresh", "gh:disconnect",
				"gh:ci", "gh:hm:commits", "gh:hm:focus", "gh:hm:all",
				"gh:day:0", "gh:day:27",
				"gh:pr:0", "gh:pr:1",
				"gh:recent:0", "gh:recent:1", "gh:recent:2",
			},
		},
		{
			name: "connected_failure",
			gh:   ghFail,
			wantHits: []string{
				"gh:openprofile", "gh:ci", "gh:hm:commits", "gh:hm:focus", "gh:hm:all",
			},
		},
		{
			name: "connected_error_banner",
			gh:   ghWithErr,
			wantHits: []string{
				"gh:openprofile", "gh:edit", "gh:refresh", "gh:disconnect",
			},
		},
	}

	for _, tc := range cases {
		for _, scale := range []float32{1.0, 1.5} {
			for _, light := range []bool{false, true} {
				gf := &GitHubFlyout{
					cfg:           cfgStore,
					ghSnap:        tc.gh,
					studySnap:     stDemo,
					ghEditing:     tc.ghEditing,
					ghActiveField: tc.ghField,
					ghUserDraft:   tc.ghUserDraft,
					ghFormError:   tc.ghFormErr,
					caretVisible:  tc.ghField != ghFieldNone,
					scale:         scale,
				}
				wPx := int(githubFlyoutWidthLog * scale)
				hPx := int(gf.desiredLogicalHeight() * scale)
				c := newCanvas(0, wPx, hPx)
				if c == nil {
					t.Fatalf("newCanvas failed for %s scale=%.2f light=%v", tc.name, scale, light)
				}
				gf.renderToCanvas(c, light)
				assertHitAreasInBounds(t, "github_flyout_"+tc.name, gf.hitAreas, float32(wPx), float32(hPx), false)
				assertImageNotBlank(t, "github_flyout_"+tc.name, c.ToImage())
				c.Close()

				seen := map[string]bool{}
				for _, ha := range gf.hitAreas {
					seen[ha.ID] = true
				}
				for _, want := range tc.wantHits {
					if !seen[want] {
						t.Errorf("%s scale=%.2f light=%v: missing hitArea %q", tc.name, scale, light, want)
					}
				}
			}
		}
	}

	// 2. Interactive inline form flow: paste rejection ("Opção 1: ..."), URL extraction, Tab, Enter -> onSaveGH
	var savedUser, savedTok string
	gf := &GitHubFlyout{
		cfg:   cfgStore,
		scale: 1.0,
		onSaveGH: func(u, tok string) {
			savedUser = u
			savedTok = tok
		},
	}
	gf.handleClick("gh:field:user")
	if gf.ghActiveField != ghFieldUser {
		t.Fatalf("expected ghFieldUser, got %d", gf.ghActiveField)
	}
	gf.pasteIntoActiveField("Opção 1: modo escuro")
	if gf.ghUserDraft != "" {
		t.Fatalf("expected empty ghUserDraft on invalid paste, got %q", gf.ghUserDraft)
	}
	if gf.ghFormError != i18n.T().GitHubInvalidUser {
		t.Fatalf("expected GitHubInvalidUser error, got %q", gf.ghFormError)
	}
	gf.pasteIntoActiveField("https://github.com/SchiavonNathan")
	if gf.ghUserDraft != "SchiavonNathan" || gf.ghFormError != "" {
		t.Fatalf("expected extracted username SchiavonNathan and cleared error, got user=%q err=%q", gf.ghUserDraft, gf.ghFormError)
	}
	if !gf.handleTextKeyDown(vkTab) || gf.ghActiveField != ghFieldToken {
		t.Fatalf("expected Tab to switch to ghFieldToken, got %d", gf.ghActiveField)
	}
	for _, ch := range "ghp_test123456" {
		gf.handleTextChar(ch)
	}
	if !gf.handleTextKeyDown(vkReturn) {
		t.Fatal("expected Enter to submit GitHub form")
	}
	if savedUser != "SchiavonNathan" || savedTok != "ghp_test123456" {
		t.Fatalf("unexpected saved GitHub creds: user=%q tok=%q", savedUser, savedTok)
	}

	// 3. Unified 28-day Heatmap mode toggling (Commits | Focus | All) with day hover
	gfConn := &GitHubFlyout{
		cfg:       cfgStore,
		ghSnap:    ghDemo,
		studySnap: stDemo,
		hoverID:   "gh:day:27",
		scale:     1.5,
	}
	for _, tc := range []struct {
		clickID  string
		wantMode int
	}{
		{"gh:hm:commits", ghHeatmapCommits},
		{"gh:hm:focus", ghHeatmapFocus},
		{"gh:hm:all", ghHeatmapAll},
	} {
		if !gfConn.handleClick(tc.clickID) {
			t.Fatalf("click %q not handled", tc.clickID)
		}
		if gfConn.ghHeatmapMode != tc.wantMode {
			t.Fatalf("after %q: got mode %d, want %d", tc.clickID, gfConn.ghHeatmapMode, tc.wantMode)
		}
		for _, light := range []bool{false, true} {
			wPx := int(githubFlyoutWidthLog * gfConn.scale)
			hPx := int(gfConn.desiredLogicalHeight() * gfConn.scale)
			c := newCanvas(0, wPx, hPx)
			if c == nil {
				t.Fatal("newCanvas heatmap failed")
			}
			gfConn.renderToCanvas(c, light)
			assertHitAreasInBounds(t, "github_heatmap_"+tc.clickID, gfConn.hitAreas, float32(wPx), float32(hPx), false)
			assertImageNotBlank(t, "github_heatmap_"+tc.clickID, c.ToImage())
			c.Close()
		}
	}

	if got := formatShortDate("2026-12-30"); got != "30 dez" {
		t.Fatalf("formatShortDate PT = %q, want '30 dez'", got)
	}
}
