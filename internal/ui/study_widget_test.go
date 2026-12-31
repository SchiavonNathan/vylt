//go:build windows

package ui

import (
	"testing"

	"vylt/internal/brand"
	"vylt/internal/config"
	"vylt/internal/github"
	"vylt/internal/i18n"
	"vylt/internal/study"
)

func TestStudyTaskbarWidgetRenderModesAndDPI(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	sn := study.DemoSnapshot()
	w := &StudyWidget{}
	target := taskbarTarget{
		Index:     1,
		IsPrimary: true,
		TrayRc:    rect{Left: 0, Top: 1032, Right: 1920, Bottom: 1080},
		MonRc:     rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080},
	}

	for _, compact := range []bool{false, true} {
		cfg := config.Default()
		cfg.StudyCompact = compact
		for _, scale := range []float32{1.0, 1.5} {
			bw, bh := w.computeSizeForConfig(sn, cfg, target, scale)
			if bw <= 40 || bh <= 18 {
				t.Fatalf("unexpected study bar size compact=%v scale=%.2f: %dx%d", compact, scale, bw, bh)
			}
			for _, light := range []bool{false, true} {
				c := newCanvas(0, int(bw), int(bh))
				if c == nil {
					t.Fatal("newCanvas failed")
				}
				renderStudyTaskbarToCanvas(c, sn, cfg, light, scale, true, false)
				c.PremultiplyAlpha()
				bg := rgb(20, 22, 26)
				if light {
					bg = rgb(238, 240, 244)
				}
				assertImageNotBlank(t, "study_bar", compositeOverSolid(c, bg))
				c.Close()
			}
		}
	}

	// Tooltip render (Dark & Light)
	tip := &StudyTooltip{scale: 1.5}
	for _, light := range []bool{false, true} {
		tc := newCanvas(0, int(studyTipWidthLog*1.5), int(studyTipHeightLog*1.5))
		if tc == nil {
			t.Fatal("newCanvas tooltip failed")
		}
		tip.renderToCanvas(tc, sn, light)
		assertImageNotBlank(t, "study_tooltip", tc.ToImage())
		tc.Close()
	}
}

func TestStudyFlyoutRenderHitAreasAndInteractions(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	dir := t.TempDir()
	cfgStore := config.LoadFromDir(dir)
	sm := study.NewManager(dir)

	// 1. Render Dark & Light across all 3 tabs (Focus, Tasks, Options) with DemoSnapshot and verify all hitAreas stay in bounds
	demo := study.DemoSnapshot()
	tabSpecs := []struct {
		name  string
		tabID string
		want  []string
		forb  []string
	}{
		{
			name:  "focus",
			tabID: "study:tab:focus",
			want: []string{
				"study:dnd",
				"study:tab:focus", "study:tab:tasks", "study:tab:options",
				"study:toggle", "study:reset", "study:skip", "study:extend5",
				"study:preset:classic", "study:preset:deep", "study:preset:sprint",
			},
			forb: []string{
				"study:tab:rpg", "study:tab:github", "study:open_github", "study:task:ghpicker",
				"study:task:new", "study:sound", "study:devmode", "study:amb:off",
			},
		},
		{
			name:  "tasks",
			tabID: "study:tab:tasks",
			want: []string{
				"study:dnd",
				"study:tab:focus", "study:tab:tasks", "study:tab:options",
				"study:task:new", "study:task:cleardone",
			},
			forb: []string{
				"study:tab:rpg", "study:tab:github", "study:open_github", "study:task:ghpicker",
				"study:toggle", "study:devmode",
			},
		},
		{
			name:  "options",
			tabID: "study:tab:options",
			want: []string{
				"study:dnd",
				"study:tab:focus", "study:tab:tasks", "study:tab:options",
				"study:amb:off", "study:amb:brown", "study:amb:pink", "study:amb:rain",
				"study:dur:focus-", "study:dur:focus+", "study:dur:break-", "study:dur:break+",
				"study:sound", "study:autostart", "study:automedia", "study:ducking", "study:devmode",
			},
			forb: []string{
				"study:tab:rpg", "study:tab:github", "study:open_github", "study:task:ghpicker",
				"study:toggle", "study:task:new",
			},
		},
	}

	for _, ts := range tabSpecs {
		for _, light := range []bool{false, true} {
			sf := &StudyFlyout{cfg: cfgStore, studyMgr: sm, scale: 1.5, taskEstPomos: 2}
			if !sf.handleClick(ts.tabID) {
				t.Fatalf("tab click %q not handled", ts.tabID)
			}
			wPx := int(studyFlyoutWidthLog * sf.scale)
			hPx := int(sf.desiredLogicalHeight(demo) * sf.scale)
			c := newCanvas(0, wPx, hPx)
			if c == nil {
				t.Fatalf("newCanvas study flyout (%s) failed", ts.name)
			}
			sf.renderToCanvas(c, demo, light)
			assertHitAreasInBounds(t, "study_flyout_"+ts.name, sf.hitAreas, float32(wPx), float32(hPx), false)
			assertImageNotBlank(t, "study_flyout_"+ts.name, c.ToImage())
			c.Close()

			seen := map[string]bool{}
			for _, ha := range sf.hitAreas {
				seen[ha.ID] = true
			}
			for _, want := range ts.want {
				if !seen[want] {
					t.Errorf("tab=%s light=%v: missing expected StudyFlyout hitArea %q", ts.name, light, want)
				}
			}
			for _, forbidden := range ts.forb {
				if seen[forbidden] {
					t.Errorf("tab=%s light=%v: unexpected hitArea %q when DevMode=false", ts.name, light, forbidden)
				}
			}
		}
	}

	// 2. Simulated clicks on live study.Manager
	devToggled := false
	sf := &StudyFlyout{
		cfg:          cfgStore,
		studyMgr:     sm,
		scale:        1.0,
		taskEstPomos: 2,
		onToggleDevMode: func() {
			devToggled = true
			_ = cfgStore.SetDevMode(!cfgStore.Get().DevMode)
		},
	}

	// study:tab:options + study:devmode -> toggles DevMode via callback
	if !sf.handleClick("study:tab:options") || sf.activeTab != studyTabOptions {
		t.Fatal("study:tab:options click not handled")
	}
	if !sf.handleClick("study:devmode") || !devToggled || !cfgStore.Get().DevMode {
		t.Fatal("study:devmode should invoke onToggleDevMode and enable DevMode")
	}
	// Restore DevMode=false before continuing
	_ = sf.handleClick("study:devmode")
	_ = sf.handleClick("study:tab:focus")

	// study:toggle -> starts focus
	if !sf.handleClick("study:toggle") {
		t.Fatal("study:toggle click not handled")
	}
	if sn := sm.Snapshot(); sn.Phase != study.PhaseFocus || !sn.Running {
		t.Fatalf("expected running focus after study:toggle, got phase=%s running=%v", sn.Phase, sn.Running)
	}

	// study:preset:deep -> 50/10
	if !sf.handleClick("study:preset:deep") {
		t.Fatal("study:preset:deep click not handled")
	}
	if sn := sm.Snapshot(); sn.Preset != string(study.PresetDeep) || sn.FocusMin != 50 {
		t.Fatalf("expected deep preset (50m), got preset=%s focusMin=%d", sn.Preset, sn.FocusMin)
	}
	if cfgStore.Get().StudyPreset != string(study.PresetDeep) {
		t.Fatalf("expected config StudyPreset=deep, got %q", cfgStore.Get().StudyPreset)
	}

	// study:task:new -> inline custom task input with PT-BR accents + estimate cycle + Enter
	if !sf.handleClick("study:task:new") || !sf.taskEditing {
		t.Fatal("study:task:new should activate inline task editing")
	}
	// Render inline task input in Dark & Light to ensure hitAreas stay in bounds
	for _, light := range []bool{false, true} {
		sf.scale = 1.5
		sf.caretVisible = true
		sn := sm.Snapshot()
		wPx := int(studyFlyoutWidthLog * sf.scale)
		hPx := int(sf.desiredLogicalHeight(sn) * sf.scale)
		c := newCanvas(0, wPx, hPx)
		if c == nil {
			t.Fatal("newCanvas study flyout task edit failed")
		}
		sf.renderToCanvas(c, sn, light)
		assertHitAreasInBounds(t, "study_flyout_task_edit", sf.hitAreas, float32(wPx), float32(hPx), false)
		c.Close()
	}
	sf.scale = 1.0

	// Cycle estimate 2 -> 3
	if !sf.handleClick("study:task:est") || sf.taskEstPomos != 3 {
		t.Fatalf("expected taskEstPomos=3 after study:task:est, got %d", sf.taskEstPomos)
	}
	// Type custom task with accent
	for _, ch := range "Revisar Física" {
		if !sf.handleTextChar(ch) {
			t.Fatalf("handleTextChar(%q) returned false", ch)
		}
	}
	if sf.taskDraft != "Revisar Física" {
		t.Fatalf("unexpected taskDraft: %q", sf.taskDraft)
	}
	// Press Enter to submit
	if !sf.handleTextKeyDown(vkReturn) {
		t.Fatal("Enter key should submit custom task")
	}
	if sf.taskEditing {
		t.Fatal("taskEditing should close after Enter")
	}
	if sn := sm.Snapshot(); len(sn.Tasks) != 1 || sn.Tasks[0].Title != "Revisar Física" || sn.Tasks[0].PomodorosEst != 3 {
		t.Fatalf("unexpected tasks after inline creation: %+v", sn.Tasks)
	}

	// study:dnd -> flips DNDEnabled
	prevDND := sm.Snapshot().DNDEnabled
	if !sf.handleClick("study:dnd") {
		t.Fatal("study:dnd click not handled")
	}
	if sn := sm.Snapshot(); sn.DNDEnabled == prevDND {
		t.Fatalf("expected DNDEnabled to flip from %v", prevDND)
	}
}

func TestStudyHotkeysOSDAndToastMood(t *testing.T) {
	// Verify all 3 study hotkey slots exist in hotkeySlotDefs
	wantSlots := map[string]bool{
		hotkeySlotPomodoro:  false,
		hotkeySlotOpenStudy: false,
		hotkeySlotStudyDND:  false,
	}
	for _, def := range hotkeySlotDefs {
		if _, ok := wantSlots[def.Slot]; ok {
			wantSlots[def.Slot] = true
		}
	}
	for slot, found := range wantSlots {
		if !found {
			t.Fatalf("hotkeySlotDefs missing slot %q", slot)
		}
	}

	if got := toastMoodFromTag("study_focus_done"); got != brand.MoodFocus {
		t.Fatalf("expected brand.MoodFocus for study_ tag, got %v", got)
	}

	// Render HotkeyOSD for the 3 new study icon kinds
	dir := t.TempDir()
	cfgStore := config.LoadFromDir(dir)
	osd := &HotkeyOSD{cfg: cfgStore, scale: 1.5}
	for _, kind := range []osdIconKind{osdIconPomodoro, osdIconBreak, osdIconStudyDND} {
		osd.kind = kind
		osd.title = "Foco"
		osd.subtitle = "Matemática · Exercícios"
		osd.badgeTxt = "25:00"
		ow, oh := osd.measureSize(osd.scale)
		oc := newCanvas(0, int(ow), int(oh))
		if oc == nil {
			t.Fatalf("newCanvas OSD failed for kind %d", kind)
		}
		osd.render(oc, false)
		assertImageNotBlank(t, "study_osd", oc.ToImage())
		oc.Close()
	}
}

func TestStudyFlyoutDevModeContextAndGitHubPicker(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	dir := t.TempDir()
	cfgStore := config.LoadFromDir(dir)
	sm := study.NewManager(dir)
	ghDemo := github.DemoSnapshot()

	// 1. When DevMode=false, NO GitHub element appears in StudyFlyout even if ghSnap is populated.
	_ = cfgStore.SetDevMode(false)
	sfOff := &StudyFlyout{cfg: cfgStore, studyMgr: sm, ghSnap: ghDemo, scale: 1.5, taskEstPomos: 2}
	snOff := sm.Snapshot()
	wPx := int(studyFlyoutWidthLog * sfOff.scale)
	hPx := int(sfOff.desiredLogicalHeight(snOff) * sfOff.scale)
	cOff := newCanvas(0, wPx, hPx)
	if cOff == nil {
		t.Fatal("newCanvas failed")
	}
	sfOff.renderToCanvas(cOff, snOff, false)
	assertHitAreasInBounds(t, "study_flyout_dev_off", sfOff.hitAreas, float32(wPx), float32(hPx), false)
	cOff.Close()
	for _, ha := range sfOff.hitAreas {
		if ha.ID == "study:open_github" || ha.ID == "study:task:ghpicker" || ha.ID == "study:tab:github" {
			t.Fatalf("unexpected GitHub hitArea %q when DevMode=false", ha.ID)
		}
	}

	// 2. When DevMode=true && GitHub configured: Dev context strip + "Do GitHub" picker (on Tasks tab) + #42 URL badge
	_ = cfgStore.SetDevMode(true)
	openedGH := false
	sf := &StudyFlyout{
		cfg:          cfgStore,
		studyMgr:     sm,
		ghSnap:       ghDemo,
		scale:        1.5,
		taskEstPomos: 2,
		activeTab:    studyTabTasks,
		onOpenGitHub: func() { openedGH = true },
	}

	for _, light := range []bool{false, true} {
		sn := sm.Snapshot()
		wPx := int(studyFlyoutWidthLog * sf.scale)
		hPx := int(sf.desiredLogicalHeight(sn) * sf.scale)
		c := newCanvas(0, wPx, hPx)
		if c == nil {
			t.Fatal("newCanvas failed")
		}
		sf.renderToCanvas(c, sn, light)
		assertHitAreasInBounds(t, "study_flyout_dev_on", sf.hitAreas, float32(wPx), float32(hPx), false)
		assertImageNotBlank(t, "study_flyout_dev_on", c.ToImage())
		c.Close()

		seen := map[string]bool{}
		for _, ha := range sf.hitAreas {
			seen[ha.ID] = true
		}
		for _, want := range []string{"study:open_github", "study:task:ghpicker"} {
			if !seen[want] {
				t.Errorf("light=%v: missing DevMode hitArea %q", light, want)
			}
		}
	}

	// Clicking Dev context strip opens GitHubFlyout
	if !sf.handleClick("study:open_github") || !openedGH {
		t.Fatal("clicking study:open_github should invoke onOpenGitHub")
	}

	// Clicking "Do GitHub" toggles inline picker with combined PRs + AssignedIssues
	if !sf.handleClick("study:task:ghpicker") || !sf.ghPickerOpen {
		t.Fatal("clicking study:task:ghpicker should open inline GitHub picker")
	}
	snPick := sm.Snapshot()
	wPick := int(studyFlyoutWidthLog * sf.scale)
	hPick := int(sf.desiredLogicalHeight(snPick) * sf.scale)
	cPick := newCanvas(0, wPick, hPick)
	if cPick == nil {
		t.Fatal("newCanvas picker failed")
	}
	sf.renderToCanvas(cPick, snPick, false)
	assertHitAreasInBounds(t, "study_flyout_gh_picker", sf.hitAreas, float32(wPick), float32(hPick), false)
	cPick.Close()

	seenPick := map[string]bool{}
	for _, ha := range sf.hitAreas {
		seenPick[ha.ID] = true
	}
	for _, want := range []string{"study:task:ghimport:0", "study:task:ghimport:1", "study:task:ghimport:2", "study:task:ghimport:3"} {
		if !seenPick[want] {
			t.Errorf("missing picker hitArea %q", want)
		}
	}

	// Import item 0 (PR #42) -> creates linked task & closes picker
	if !sf.handleClick("study:task:ghimport:0") {
		t.Fatal("study:task:ghimport:0 click not handled")
	}
	if sf.ghPickerOpen {
		t.Fatal("picker should close after importing item")
	}
	snAfter := sm.Snapshot()
	if len(snAfter.Tasks) != 1 {
		t.Fatalf("expected 1 imported task, got %d", len(snAfter.Tasks))
	}
	imported := snAfter.Tasks[0]
	if imported.ExternalRef != "#42" || imported.ExternalURL != ghDemo.OpenPRItems[0].URL {
		t.Fatalf("unexpected imported task link: ref=%q url=%q", imported.ExternalRef, imported.ExternalURL)
	}

	// Render again and verify clickable "#42" pill hitArea ("study:task:url:<id>")
	wAfter := int(studyFlyoutWidthLog * sf.scale)
	hAfter := int(sf.desiredLogicalHeight(snAfter) * sf.scale)
	cAfter := newCanvas(0, wAfter, hAfter)
	if cAfter == nil {
		t.Fatal("newCanvas after import failed")
	}
	sf.renderToCanvas(cAfter, snAfter, false)
	assertHitAreasInBounds(t, "study_flyout_linked_task", sf.hitAreas, float32(wAfter), float32(hAfter), false)
	cAfter.Close()

	wantURLHit := "study:task:url:" + imported.ID
	foundURLHit := false
	for _, ha := range sf.hitAreas {
		if ha.ID == wantURLHit {
			foundURLHit = true
			break
		}
	}
	if !foundURLHit {
		t.Fatalf("missing clickable external ref hitArea %q", wantURLHit)
	}
}

func TestStudyFlyoutAmbientSteppersRenameAndScroll(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	dir := t.TempDir()
	cfgStore := config.LoadFromDir(dir)
	sm := study.NewManager(dir)

	// Add 8 tasks to exercise task list scroll (>6 tasks on Tasks tab)
	t1 := sm.AddTask("Cálculo I", "", 2)
	sm.AddTask("Física II", "", 2)
	sm.AddTask("Algoritmos", "", 3)
	sm.AddTask("Redação", "", 1)
	sm.AddTask("Inglês", "", 2)
	sm.AddTask("Revisão", "", 1)
	sm.AddTask("Química", "", 2)
	sm.AddTask("História", "", 1)

	var gotAmbMode string
	var gotAmbVol int
	var gotFocusMin, gotBreakMin int
	sf := &StudyFlyout{
		cfg:      cfgStore,
		studyMgr: sm,
		scale:    1.0,
		onAmbientChange: func(mode string, vol int) {
			gotAmbMode = mode
			gotAmbVol = vol
			sm.SetAmbient(mode, vol)
		},
		onCustomDuration: func(focusMin, breakMin int) {
			gotFocusMin = focusMin
			gotBreakMin = breakMin
			sm.SetCustomDurations(focusMin, breakMin)
		},
	}

	// Select brown ambient sound -> enables volume slider
	if !sf.handleClick("study:amb:brown") {
		t.Fatal("study:amb:brown not handled")
	}
	if gotAmbMode != study.AmbientBrown || gotAmbVol != 35 {
		t.Fatalf("unexpected ambient change: mode=%q vol=%d", gotAmbMode, gotAmbVol)
	}

	// Custom focus (+5m) and break (+1m) steppers
	if !sf.handleClick("study:dur:focus+") {
		t.Fatal("study:dur:focus+ not handled")
	}
	if gotFocusMin != 30 || sm.Snapshot().FocusMin != 30 {
		t.Fatalf("expected focusMin=30, got cb=%d snap=%d", gotFocusMin, sm.Snapshot().FocusMin)
	}
	if !sf.handleClick("study:dur:break+") {
		t.Fatal("study:dur:break+ not handled")
	}
	if gotBreakMin != 6 || sm.Snapshot().ShortBreakMin != 6 {
		t.Fatalf("expected breakMin=6, got cb=%d snap=%d", gotBreakMin, sm.Snapshot().ShortBreakMin)
	}

	// Focus <-> Media toggles
	if !sf.handleClick("study:automedia") || !sm.Snapshot().AutoMedia {
		t.Fatal("study:automedia should toggle AutoMedia to true")
	}
	if !sf.handleClick("study:ducking") || !sm.Snapshot().FocusDucking {
		t.Fatal("study:ducking should toggle FocusDucking to true")
	}

	// Scroll down & up
	if !sf.handleClick("study:task:down") || sf.taskScroll != 1 {
		t.Fatalf("expected taskScroll=1 after study:task:down, got %d", sf.taskScroll)
	}
	if !sf.handleClick("study:task:up") || sf.taskScroll != 0 {
		t.Fatalf("expected taskScroll=0 after study:task:up, got %d", sf.taskScroll)
	}

	// Render Options tab & Tasks tab across Dark/Light & multi-DPI with ambient active + >6 tasks
	sn := sm.Snapshot()
	for _, scale := range []float32{1.0, 1.25, 1.5, 2.0} {
		for _, light := range []bool{false, true} {
			sf.scale = scale

			// Options tab: ambient + volume slider + steppers + toggles + DevMode
			sf.activeTab = studyTabOptions
			wPx := int(studyFlyoutWidthLog * scale)
			hPx := int(sf.desiredLogicalHeight(sn) * scale)
			c := newCanvas(0, wPx, hPx)
			if c == nil {
				t.Fatalf("newCanvas failed scale=%.2f light=%v", scale, light)
			}
			sf.renderToCanvas(c, sn, light)
			assertHitAreasInBounds(t, "study_flyout_options", sf.hitAreas, float32(wPx), float32(hPx), false)
			assertImageNotBlank(t, "study_flyout_options", c.ToImage())
			c.Close()

			seenOpt := map[string]bool{}
			for _, ha := range sf.hitAreas {
				seenOpt[ha.ID] = true
			}
			for _, want := range []string{
				"study:dur:focus-", "study:dur:focus+",
				"study:dur:break-", "study:dur:break+",
				"study:sound", "study:autostart", "study:automedia", "study:ducking", "study:devmode",
				"study:amb:off", "study:amb:brown", "study:amb:pink", "study:amb:rain",
				"study:amb:vol",
			} {
				if !seenOpt[want] {
					t.Errorf("options scale=%.2f light=%v: missing hitArea %q", scale, light, want)
				}
			}

			// Tasks tab: >6 tasks -> scroll arrows up/down
			sf.activeTab = studyTabTasks
			hTasks := int(sf.desiredLogicalHeight(sn) * scale)
			cT := newCanvas(0, wPx, hTasks)
			if cT == nil {
				t.Fatalf("newCanvas tasks failed scale=%.2f light=%v", scale, light)
			}
			sf.renderToCanvas(cT, sn, light)
			assertHitAreasInBounds(t, "study_flyout_tasks_scroll", sf.hitAreas, float32(wPx), float32(hTasks), false)
			assertImageNotBlank(t, "study_flyout_tasks_scroll", cT.ToImage())
			cT.Close()

			seenTasks := map[string]bool{}
			for _, ha := range sf.hitAreas {
				seenTasks[ha.ID] = true
			}
			for _, want := range []string{"study:task:up", "study:task:down", "study:task:new", "study:task:cleardone"} {
				if !seenTasks[want] {
					t.Errorf("tasks scale=%.2f light=%v: missing hitArea %q", scale, light, want)
				}
			}
		}
	}

	// Double-click inline task rename -> Enter calls RenameTask instead of AddTask
	if !sf.startTaskRename(t1.ID) {
		t.Fatal("startTaskRename failed")
	}
	if !sf.taskEditing || sf.taskRenameID != t1.ID || sf.taskDraft != "Cálculo I" {
		t.Fatalf("unexpected rename state: editing=%v id=%q draft=%q", sf.taskEditing, sf.taskRenameID, sf.taskDraft)
	}
	sf.taskDraft = "Cálculo II"
	if !sf.handleTextKeyDown(vkReturn) {
		t.Fatal("Enter should submit rename")
	}
	if sf.taskEditing || sf.taskRenameID != "" {
		t.Fatalf("expected rename state cleared, got editing=%v id=%q", sf.taskEditing, sf.taskRenameID)
	}
	afterTasks := sm.Snapshot().Tasks
	if len(afterTasks) != 8 {
		t.Fatalf("rename should not add a new task, got %d tasks", len(afterTasks))
	}
	if afterTasks[0].Title != "Cálculo II" {
		t.Fatalf("expected renamed task 'Cálculo II', got %q", afterTasks[0].Title)
	}
}

func TestDistractingAppAndCycleProfileHotkeySlot(t *testing.T) {
	for _, tc := range []struct {
		key, name string
		want      bool
	}{
		{"discord.exe", "Discord", true},
		{"chrome.exe", "Google Chrome", true},
		{"msedge.exe", "Microsoft Edge", true},
		{"firefox.exe", "Mozilla Firefox", true},
		{"opera.exe", "Opera GX", true},
		{"brave.exe", "Brave Browser", true},
		{"whatsapp.exe", "WhatsApp", true},
		{"telegram.exe", "Telegram Desktop", true},
		{"ms-teams.exe", "Microsoft Teams", true},
		{"slack.exe", "Slack", true},
		{"spotify.exe", "Spotify", false},
		{"vlc.exe", "VLC Media Player", false},
	} {
		if got := isDistractingApp(tc.key, tc.name); got != tc.want {
			t.Errorf("isDistractingApp(%q, %q) = %v, want %v", tc.key, tc.name, got, tc.want)
		}
	}

	foundProfileSlot := false
	for _, def := range hotkeySlotDefs {
		if def.Slot == hotkeySlotCycleProfile && def.ID == 8 {
			foundProfileSlot = true
			break
		}
	}
	if !foundProfileSlot {
		t.Fatalf("hotkeySlotDefs missing ID=8 Slot=%q", hotkeySlotCycleProfile)
	}
}
