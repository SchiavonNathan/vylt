//go:build windows

package ui

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
	"unsafe"

	"vylt/internal/brand"
	"vylt/internal/config"
	"vylt/internal/github"
	"vylt/internal/i18n"
	"vylt/internal/study"
)

const (
	studyFlyoutWidthLog   float32 = 364
	studyMaxVisibleTasks          = 6
	studyTabFocus                 = 0
	studyTabTasks                 = 1
	studyTabOptions               = 2

	timerStudyFlyoutTick  = 55
	timerStudyFlyoutAnim  = 56
	timerStudyFlyoutBlink = 57

	csDblClks       = 0x0008
	wmLButtonDblClk = 0x0203
)

// StudyFlyout renders Vylt's dedicated Nordic Bento Study / Pomodoro panel (364px),
// organized into 3 clean segmented tabs (Focus / Tasks / Options) anchored above the
// taskbar StudyWidget. When Developer Mode (cfg.DevMode) is enabled and GitHub is
// configured, it also surfaces a thin Dev context strip and an inline "From GitHub"
// PR/Issue task picker.
type StudyFlyout struct {
	hwnd             uintptr
	hInstance        uintptr
	studyMgr         *study.Manager
	cfg              *config.Store
	ghSnap           github.Snapshot
	onConfigSync     func()
	onToggleStart    func()
	onToggleDND      func()
	onToggleDevMode  func()
	onOpenSettings   func()
	onOpenGitHub     func()
	onHide           func()
	onCustomDuration func(focusMin, breakMin int)
	onAmbientChange  func(mode string, vol int)

	// Active segmented tab (0=Focus, 1=Tasks, 2=Options)
	activeTab int

	// Inline custom task input / rename, GitHub picker & scroll state
	taskEditing   bool
	taskRenameID  string
	taskDraft     string
	taskEstPomos  int
	taskSelectAll bool
	taskScroll    int
	ghPickerOpen  bool

	// Procedural ambient volume slider drag state
	ambVolTrackR   rectF
	ambVolDragging bool

	// Shared blinking caret state for inline inputs
	caretVisible bool
	blinkTimerOn bool

	scale        float32
	hitAreas     []hitArea
	hoverID      string
	pressedID    string
	focusIdx     int
	tracking     bool
	lastHideTime time.Time
	anchorX      int32
	anchorY      int32
	anchorMonH   uintptr
	lastWinH     int32
	backbuf      *canvas

	// Smooth Windows 11 slide + fade open animation (~120ms)
	animActive  bool
	animStart   time.Time
	animTargetX int32
	animTargetY int32
	animSlidePx int32
}

var activeStudyFlyout *StudyFlyout

func newStudyFlyout(hInstance uintptr, studyMgr *study.Manager, cfg *config.Store) (*StudyFlyout, error) {
	f := &StudyFlyout{
		hInstance:    hInstance,
		studyMgr:     studyMgr,
		cfg:          cfg,
		scale:        1.0,
		focusIdx:     -1,
		taskEstPomos: 2,
	}
	activeStudyFlyout = f

	className, _ := syscall.UTF16PtrFromString("VyltStudyFlyoutWnd")
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw | csDblClks,
		LpfnWndProc:   syscall.NewCallback(studyFlyoutWndProc),
		HInstance:     hInstance,
		HCursor:       cursor,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title, _ := syscall.UTF16PtrFromString("Vylt Study")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 364, 490,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW study flyout failed: %w", err)
	}
	f.hwnd = hwnd
	f.applyStyling()
	return f, nil
}

func openStudyExternalURL(rawURL string) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	target, _ := syscall.UTF16PtrFromString(rawURL)
	procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, swShow)
}

func openURLInBrowser(rawURL string) {
	openStudyExternalURL(rawURL)
}

func (f *StudyFlyout) applyStyling() {
	if f == nil || f.hwnd == 0 {
		return
	}
	pal := flyoutPaletteForTheme(effectiveThemePref(f.cfg), isEffectiveAppsLightTheme(f.cfg), false)
	dark := pal.dwmDark
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)
	round := int32(dwmwcpRound)
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&round)), 4)
	defBdr := uint32(dwmwaColorDefault)
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&defBdr)), 4)
}

func (f *StudyFlyout) RefreshTheme() {
	if f == nil {
		return
	}
	f.applyStyling()
	if f.IsVisible() {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *StudyFlyout) IsVisible() bool {
	return f != nil && f.hwnd != 0 && isWinVisible(f.hwnd)
}

func (f *StudyFlyout) RefreshUI() {
	if f == nil || !f.IsVisible() {
		return
	}
	f.syncWindowHeight()
	procInvalidateRect.Call(f.hwnd, 0, 0)
}

// SetGitHubSnapshot updates the cached GitHub activity snapshot used by DevMode bridges.
func (f *StudyFlyout) SetGitHubSnapshot(sn github.Snapshot) {
	if f == nil {
		return
	}
	f.ghSnap = sn.Clone()
	if !f.ghSnap.Configured {
		f.ghPickerOpen = false
	}
	if f.IsVisible() {
		f.syncWindowHeight()
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *StudyFlyout) isDevContextActive() bool {
	return f != nil && f.cfg != nil && f.cfg.Get().DevMode && f.ghSnap.Configured
}

func (f *StudyFlyout) githubImportCandidates() []github.OpenPRItem {
	if f == nil {
		return nil
	}
	const maxItems = 4
	out := make([]github.OpenPRItem, 0, maxItems)
	for _, pr := range f.ghSnap.OpenPRItems {
		if len(out) >= maxItems {
			break
		}
		out = append(out, pr)
	}
	for _, iss := range f.ghSnap.AssignedIssues {
		if len(out) >= maxItems {
			break
		}
		out = append(out, iss)
	}
	return out
}

func (f *StudyFlyout) isTextInputActive() bool {
	return f != nil && f.taskEditing
}

func (f *StudyFlyout) syncCaretBlinkTimer() {
	if f == nil {
		return
	}
	want := f.isTextInputActive()
	if want {
		f.caretVisible = true
		if f.hwnd != 0 && !f.blinkTimerOn {
			procSetTimer.Call(f.hwnd, timerStudyFlyoutBlink, 530, 0)
			f.blinkTimerOn = true
		}
		return
	}
	f.caretVisible = false
	if f.hwnd != 0 && f.blinkTimerOn {
		procKillTimer.Call(f.hwnd, timerStudyFlyoutBlink)
		f.blinkTimerOn = false
	}
}

func (f *StudyFlyout) releaseBackbuf() {
	if f.backbuf != nil {
		f.backbuf.Close()
		f.backbuf = nil
	}
}

func (f *StudyFlyout) Hide() {
	if f == nil || f.hwnd == 0 {
		return
	}
	if !f.IsVisible() {
		f.releaseBackbuf()
		return
	}
	f.animActive = false
	f.focusIdx = -1
	f.taskEditing = false
	f.taskRenameID = ""
	f.ghPickerOpen = false
	f.ambVolDragging = false
	f.blinkTimerOn = false
	f.caretVisible = false
	procKillTimer.Call(f.hwnd, timerStudyFlyoutAnim)
	procKillTimer.Call(f.hwnd, timerStudyFlyoutTick)
	procKillTimer.Call(f.hwnd, timerStudyFlyoutBlink)
	procShowWindow.Call(f.hwnd, swHide)
	f.lastHideTime = time.Now()
	f.releaseBackbuf()
	if f.onHide != nil {
		f.onHide()
	}
}

func (f *StudyFlyout) ToggleAt(anchorX, anchorY int32, monH uintptr) {
	if f == nil || f.hwnd == 0 {
		return
	}
	if f.IsVisible() {
		f.Hide()
		return
	}
	if time.Since(f.lastHideTime) < 220*time.Millisecond {
		return
	}
	if activeStudyWidget != nil {
		activeStudyWidget.HideTooltip()
	}
	f.ShowAt(anchorX, anchorY, monH)
}

func (f *StudyFlyout) desiredLogicalHeight(sn study.Snapshot) float32 {
	// header(48) + gap(6) + tabs(34) + gap(8) = 96
	topH := float32(96)
	if f.isDevContextActive() {
		// Thin Dev context strip (24) + gap(8)
		topH += 32
	}

	switch f.activeTab {
	case studyTabTasks:
		editExtra := float32(0)
		if f.taskEditing {
			editExtra = 42
		}
		pickerExtra := float32(0)
		if f.isDevContextActive() && f.ghPickerOpen {
			cands := f.githubImportCandidates()
			pRows := len(cands)
			if pRows == 0 {
				pRows = 1
			}
			pickerExtra = float32(pRows*28 + 10)
		}
		var listH float32
		if len(sn.Tasks) == 0 && !f.taskEditing {
			listH = 68
		} else {
			rows := len(sn.Tasks)
			if rows > studyMaxVisibleTasks {
				rows = studyMaxVisibleTasks
			}
			listH = float32(rows * 36)
		}
		// TasksCard(header 42 + editExtra + pickerExtra + listH + bottom 10) + botPad(14)
		return topH + 42 + editExtra + pickerExtra + listH + 10 + 14

	case studyTabOptions:
		ambH := float32(78)
		if study.NormalizeAmbientMode(sn.AmbientMode) != study.AmbientOff {
			ambH = 108
		}
		// AmbientCard(78/108) + gap(10) + CustomDurCard(110) + gap(10) + BehaviorCard(218) + botPad(14)
		return topH + ambH + 10 + 110 + 10 + 218 + 14

	default: // studyTabFocus
		// HeroCard(212) + gap(12) + Progress7dCard(118) + botPad(14)
		return topH + 212 + 12 + 118 + 14
	}
}

func (f *StudyFlyout) syncWindowHeight() {
	if f == nil || f.hwnd == 0 || f.studyMgr == nil {
		return
	}
	sn := f.studyMgr.Snapshot()
	wantH := int32(f.desiredLogicalHeight(sn) * f.scale)
	if wantH == f.lastWinH {
		return
	}
	w := int32(studyFlyoutWidthLog * f.scale)
	wa := workAreaForMonitor(f.anchorMonH)
	edge := inferAnchorEdge(wa, f.anchorX, f.anchorY)
	x, y := computeAnchoredPopupPos(wa, w, wantH, f.anchorX, f.anchorY, edge, int32(10*f.scale), int32(8*f.scale))
	f.lastWinH = wantH
	f.animTargetX = x
	f.animTargetY = y
	procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(wantH), swpNoActivate)
}

func (f *StudyFlyout) ShowAt(anchorX, anchorY int32, monH uintptr) {
	if f == nil || f.hwnd == 0 {
		return
	}
	f.anchorX = anchorX
	f.anchorY = anchorY
	f.anchorMonH = monH
	f.focusIdx = -1

	s := dpiScaleForHwnd(f.hwnd)
	if s <= 0 {
		s = 1.0
	}
	f.scale = s
	f.applyStyling()

	var sn study.Snapshot
	if f.studyMgr != nil {
		sn = f.studyMgr.Snapshot()
	}
	w := int32(studyFlyoutWidthLog * s)
	h := int32(f.desiredLogicalHeight(sn) * s)
	f.lastWinH = h

	wa := workAreaForMonitor(monH)
	edge := inferAnchorEdge(wa, anchorX, anchorY)
	x, y := computeAnchoredPopupPos(wa, w, h, anchorX, anchorY, edge, int32(10*s), int32(8*s))

	slide := int32(10 * s)
	startY := y + slide
	if edge == taskbarEdgeTop {
		startY = y - slide
	}
	f.animActive = true
	f.animStart = time.Now()
	f.animTargetX = x
	f.animTargetY = y
	f.animSlidePx = startY - y

	procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(x), uintptr(startY), uintptr(w), uintptr(h), swpShowWindow)
	procSetForegroundWindow.Call(f.hwnd)
	procSetTimer.Call(f.hwnd, timerStudyFlyoutAnim, 16, 0)
	procSetTimer.Call(f.hwnd, timerStudyFlyoutTick, 1000, 0)
	f.syncCaretBlinkTimer()
	procInvalidateRect.Call(f.hwnd, 0, 0)
	procUpdateWindow.Call(f.hwnd)
}

func (f *StudyFlyout) renderToCanvas(c *canvas, sn study.Snapshot, light bool) {
	s := f.scale
	if s <= 0 {
		s = 1.0
	}
	cw := float32(c.w)
	f.hitAreas = f.hitAreas[:0]

	pal := flyoutPaletteForTheme(effectiveThemePref(f.cfg), light, false)
	tr := i18n.T()
	accent := studyPhaseColor(sn, light)

	c.FillAmbientBackdrop(pal, nil, nil)
	padX := 16 * s
	cardW := cw - padX*2

	// ── Header (48px) ──
	headerH := 48 * s
	botSz := 26 * s
	botY := (headerH - botSz) / 2
	mood := brand.MoodFocus
	if sn.Phase == study.PhaseShortBreak || sn.Phase == study.PhaseLongBreak || (sn.DailyGoal > 0 && sn.TodaySessions >= sn.DailyGoal) {
		mood = brand.MoodCelebrate
	}
	c.DrawBentoBot(padX, botY, botSz, mood)

	// Right: Clickable Study Mode (DND) pill
	dndTxt := tr.StudyDNDLabel
	dndW := c.MeasureUIText(dndTxt, 9.4*s, fwSemibold) + 22*s
	if dndW < 82*s {
		dndW = 82 * s
	}
	if dndW > 116*s {
		dndW = 116 * s
	}
	dndH := 24 * s
	dndR := rectF{X: cw - padX - dndW, Y: (headerH - dndH) / 2, W: dndW, H: dndH}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "study:dnd", R: dndR})

	dndBg := pal.subtleBtnBg
	dndBdr := pal.cardBorder
	dndFg := pal.muted
	if sn.DNDEnabled {
		dndBg = rgbaCol(accent.R, accent.G, accent.B, 32)
		dndBdr = rgbaCol(accent.R, accent.G, accent.B, 110)
		dndFg = accent
	}
	if f.hoverID == "study:dnd" {
		dndBg = pal.hoverBg
		if sn.DNDEnabled {
			dndBg = rgbaCol(accent.R, accent.G, accent.B, 46)
		}
	}
	c.FillRoundedRect(dndR.X, dndR.Y, dndR.W, dndR.H, dndR.H/2, dndBg)
	c.StrokeRoundedRect(dndR.X, dndR.Y, dndR.W, dndR.H, dndR.H/2, 1*s, dndBdr)
	dotCol := pal.faint
	if sn.DNDActive {
		dotCol = accent
	} else if sn.DNDEnabled {
		dotCol = rgbaCol(accent.R, accent.G, accent.B, 160)
	}
	c.FillCircle(dndR.X+9*s, dndR.Y+dndR.H/2, 3*s, dotCol)
	c.DrawUIText(dndTxt, dndR.X+15*s, dndR.Y, dndR.W-20*s, dndR.H, 9.2*s, fwSemibold, dndFg, dtCenter)

	// Title + clean Streak subtitle
	titleX := padX + botSz + 8*s
	titleMaxW := dndR.X - titleX - 6*s
	c.DrawUIText(tr.StudyTitle, titleX, 6*s, titleMaxW, 18*s, 13.0*s, fwBold, pal.fg, dtLeft)
	streakTxt := fmt.Sprintf(tr.StudyStreakFmt, sn.StreakDays)
	streakCol := pal.muted
	if sn.StreakDays > 0 {
		streakCol = accent
	}
	c.DrawUIText(streakTxt, titleX, 25*s, titleMaxW, 15*s, 9.4*s, fwSemibold, streakCol, dtLeft)

	curY := headerH + 6*s

	// ── Segmented 3-Tab Bar: Foco | Tarefas (N) | Ajustes ──
	tabH := 34 * s
	segTrackBg, segActiveBg := settingsSegColors(pal)
	c.FillRoundedRect(padX, curY, cardW, tabH, tabH/2, segTrackBg)
	c.StrokeRoundedRect(padX, curY, cardW, tabH, tabH/2, 1*s, pal.cardBorder)

	openTasks := 0
	for _, t := range sn.Tasks {
		if !t.Done {
			openTasks++
		}
	}
	tasksTabLbl := tr.StudyTabTasks
	if openTasks > 0 {
		tasksTabLbl = fmt.Sprintf("%s (%d)", tr.StudyTabTasks, openTasks)
	}
	tabDefs := []struct {
		id    string
		idx   int
		label string
	}{
		{"study:tab:focus", studyTabFocus, tr.StudyTabFocus},
		{"study:tab:tasks", studyTabTasks, tasksTabLbl},
		{"study:tab:options", studyTabOptions, tr.StudyTabOptions},
	}
	tPad := 3.5 * s
	tGap := 4 * s
	tW := (cardW - tPad*2 - tGap*2) / 3
	tInnerH := tabH - tPad*2
	for i, td := range tabDefs {
		trR := rectF{X: padX + tPad + float32(i)*(tW+tGap), Y: curY + tPad, W: tW, H: tInnerH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: td.id, R: trR})
		txtCol := pal.muted
		var weight int32 = fwMedium
		if f.activeTab == td.idx {
			c.FillRoundedRect(trR.X, trR.Y, trR.W, trR.H, tInnerH/2, segActiveBg)
			txtCol = pal.pillActiveFg
			weight = fwBold
		} else if f.hoverID == td.id {
			c.FillRoundedRect(trR.X, trR.Y, trR.W, trR.H, tInnerH/2, pal.hoverBg)
			txtCol = pal.fg
		}
		c.DrawUIText(td.label, trR.X+2*s, trR.Y, trR.W-4*s, trR.H, 10.6*s, weight, txtCol, dtCenter)
	}
	curY += tabH + 8*s

	// ── Optional DevMode Context Strip (only when DevMode && GitHub Configured) ──
	devActive := f.isDevContextActive()
	if devActive {
		stripH := 24 * s
		stripR := rectF{X: padX, Y: curY, W: cardW, H: stripH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: "study:open_github", R: stripR})

		stripBg := pal.cardBg
		if f.hoverID == "study:open_github" {
			stripBg = pal.hoverBg
		}
		c.FillRoundedRect(stripR.X, stripR.Y, stripR.W, stripR.H, 7.5*s, stripBg)
		c.StrokeRoundedRect(stripR.X, stripR.Y, stripR.W, stripR.H, 7.5*s, 1*s, pal.cardBorder)

		ghGreen := rgb(52, 211, 153)
		if light {
			ghGreen = rgb(16, 185, 129)
		}
		c.DrawGitBranchIcon(stripR.X+8*s, stripR.Y+(stripH-12*s)/2, 12*s, ghGreen)

		repoLbl := strings.TrimSpace(f.ghSnap.LastRepo)
		if idx := strings.IndexByte(repoLbl, '/'); idx >= 0 && idx+1 < len(repoLbl) {
			repoLbl = repoLbl[idx+1:]
		}
		if repoLbl == "" {
			repoLbl = "@" + sanitizeGitHubUsername(f.ghSnap.Username)
		}
		ciGlyph := "·"
		if f.ghSnap.LatestCI != nil {
			switch strings.ToLower(strings.TrimSpace(f.ghSnap.LatestCI.Status)) {
			case "success":
				ciGlyph = "CI ✓"
			case "failure":
				ciGlyph = "CI ✗"
			case "in_progress":
				ciGlyph = "CI ●"
			}
		}
		ctxTxt := fmt.Sprintf("%s · %s · %s", repoLbl, ciGlyph, fmt.Sprintf(tr.GitHubTodayFmt, f.ghSnap.TodayCommits))
		if ciGlyph == "·" {
			ctxTxt = fmt.Sprintf("%s · %s", repoLbl, fmt.Sprintf(tr.GitHubTodayFmt, f.ghSnap.TodayCommits))
		}
		c.DrawUIText(ctxTxt, stripR.X+24*s, stripR.Y, stripR.W-42*s, stripH, 8.8*s, fwSemibold, pal.fg, dtLeft)
		c.DrawUIText("↗", stripR.X+stripR.W-18*s, stripR.Y, 12*s, stripH, 9.2*s, fwBold, pal.muted, dtRight)
		curY += stripH + 8*s
	}

	f.ambVolTrackR = rectF{}

	switch f.activeTab {
	case studyTabTasks:
		f.renderTasksTab(c, sn, pal, tr, accent, devActive, padX, cardW, curY, s, light)
	case studyTabOptions:
		f.renderOptionsTab(c, sn, pal, tr, accent, padX, cardW, curY, s)
	default:
		f.renderFocusTab(c, sn, pal, tr, accent, padX, cardW, curY, s)
	}

	// Keyboard focus ring
	if f.focusIdx >= 0 && f.focusIdx < len(f.hitAreas) && !f.isTextInputActive() {
		fr := f.hitAreas[f.focusIdx].R
		c.StrokeRoundedRect(fr.X-1*s, fr.Y-1*s, fr.W+2*s, fr.H+2*s, 8*s, 1.5*s, accent)
	}
}

func (f *StudyFlyout) renderFocusTab(c *canvas, sn study.Snapshot, pal uiPalette, tr i18n.Strings, accent rgba, padX, cardW, curY, s float32) {
	// ── Card 1: Clean, Spacious Pomodoro Hero Card (212px) ──
	heroH := 212 * s
	c.FillElevatedCard(padX, curY, cardW, heroH, pal.heroRadius*s, pal.heroBg, pal.heroBgBottom, pal.heroBorder, rgbaCol(0, 0, 0, 0), pal.heroBorderWidth*s)

	// Left larger circular progress ring (92px) with crisp large timer inside
	ringSz := 92 * s
	ringCX := padX + 16*s + ringSz/2
	ringCY := curY + 14*s + ringSz/2
	prog := float32(sn.Progress())
	if sn.Phase == study.PhaseIdle {
		prog = 0
	}
	c.DrawCircularProgressRing(ringCX, ringCY, ringSz/2-2.5*s, 4.5*s, prog, pal.heroTrack, accent)
	c.DrawUIText(sn.FormattedTime(), ringCX-ringSz/2+5*s, ringCY-13*s, ringSz-10*s, 26*s, 19.5*s, fwBold, pal.heroFg, dtCenter)

	// Right of ring: Phase label + Cycle pill + Active task
	infoX := padX + 122*s
	infoW := cardW - 138*s
	phaseLbl := studyPhaseFullLabel(sn, tr)
	c.DrawUIText(phaseLbl, infoX, curY+18*s, infoW-44*s, 20*s, 13.2*s, fwBold, pal.heroFg, dtLeft)

	cycTotal := sn.CyclesTotal
	if cycTotal <= 0 {
		cycTotal = 4
	}
	cycIdx := sn.CycleIndex
	if cycIdx <= 0 {
		cycIdx = 1
	}
	cycTxt := fmt.Sprintf("%d/%d", cycIdx, cycTotal)
	cycW := 38 * s
	cycH := 20 * s
	cycX := padX + cardW - 14*s - cycW
	cycY := curY + 18*s
	c.FillRoundedRect(cycX, cycY, cycW, cycH, cycH/2, rgbaCol(accent.R, accent.G, accent.B, 34))
	c.DrawUIText(cycTxt, cycX, cycY, cycW, cycH, 9.6*s, fwBold, accent, dtCenter)

	taskSub := tr.StudyNoTasks
	taskCol := pal.heroMuted
	if sn.ActiveTaskTitle != "" {
		taskSub = sn.ActiveTaskTitle
		taskCol = pal.heroFg
	}
	c.DrawUITextWrap(taskSub, infoX, curY+44*s, infoW, 38*s, 10.6*s, fwMedium, taskCol, dtLeft)

	if sn.DNDActive {
		c.DrawUIText(tr.StudyDNDDesc, infoX, curY+86*s, infoW, 15*s, 8.8*s, fwMedium, accent, dtLeft)
	}

	// Row of 4 comfortable tactile control buttons (height 34px)
	btnY := curY + 122*s
	btnH := 34 * s
	btnGap := 7 * s
	innerX := padX + 14*s
	innerW := cardW - 28*s
	toggleW := innerW * 0.38
	smallW := (innerW - toggleW - btnGap*3) / 3

	toggleLbl := tr.StudyStart
	if sn.Running {
		toggleLbl = tr.StudyPause
	} else if sn.Phase != study.PhaseIdle {
		toggleLbl = tr.StudyResume
	}

	type heroBtn struct {
		id      string
		label   string
		x, w    float32
		primary bool
	}
	btns := []heroBtn{
		{id: "study:toggle", label: toggleLbl, x: innerX, w: toggleW, primary: true},
		{id: "study:reset", label: tr.StudyReset, x: innerX + toggleW + btnGap, w: smallW},
		{id: "study:skip", label: tr.StudySkip, x: innerX + toggleW + btnGap*2 + smallW, w: smallW},
		{id: "study:extend5", label: "+5m", x: innerX + toggleW + btnGap*3 + smallW*2, w: smallW},
	}
	for _, b := range btns {
		br := rectF{X: b.x, Y: btnY, W: b.w, H: btnH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: b.id, R: br})
		if b.primary {
			bg := accent
			if f.hoverID == b.id {
				bg = blendRGB(accent, rgb(255, 255, 255), 0.14)
			}
			c.FillRoundedRect(br.X, br.Y, br.W, br.H, 9*s, bg)
			c.DrawUIText(b.label, br.X, br.Y, br.W, br.H, 11.2*s, fwBold, rgb(15, 18, 28), dtCenter)
		} else {
			bg := rgbaCol(255, 255, 255, 16)
			if f.hoverID == b.id {
				bg = rgbaCol(255, 255, 255, 28)
			}
			c.FillRoundedRect(br.X, br.Y, br.W, br.H, 9*s, bg)
			c.StrokeRoundedRect(br.X, br.Y, br.W, br.H, 9*s, 1*s, rgbaCol(255, 255, 255, 24))
			c.DrawUIText(b.label, br.X, br.Y, br.W, br.H, 10.2*s, fwSemibold, pal.heroFg, dtCenter)
		}
	}

	// Row of 3 well-spaced Presets (25/5 | 50/10 | 15/3, height 28px)
	preY := curY + 168*s
	preH := 28 * s
	preGap := 7 * s
	preW := (innerW - preGap*2) / 3
	presetDefs := []struct {
		id    string
		key   string
		label string
	}{
		{"study:preset:classic", string(study.PresetClassic), tr.StudyPresetClassic},
		{"study:preset:deep", string(study.PresetDeep), tr.StudyPresetDeep},
		{"study:preset:sprint", string(study.PresetSprint), tr.StudyPresetSprint},
	}
	for i, pd := range presetDefs {
		pr := rectF{X: innerX + float32(i)*(preW+preGap), Y: preY, W: preW, H: preH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: pd.id, R: pr})
		active := sn.Preset == pd.key
		bg := rgbaCol(255, 255, 255, 10)
		bdr := rgbaCol(255, 255, 255, 18)
		fg := pal.heroMuted
		if active {
			bg = rgbaCol(accent.R, accent.G, accent.B, 34)
			bdr = rgbaCol(accent.R, accent.G, accent.B, 118)
			fg = pal.heroFg
		} else if f.hoverID == pd.id {
			bg = rgbaCol(255, 255, 255, 22)
			fg = pal.heroFg
		}
		c.FillRoundedRect(pr.X, pr.Y, pr.W, pr.H, 8*s, bg)
		c.StrokeRoundedRect(pr.X, pr.Y, pr.W, pr.H, 8*s, 1*s, bdr)
		c.DrawUIText(pd.label, pr.X+2*s, pr.Y, pr.W-4*s, pr.H, 9.6*s, fwSemibold, fg, dtCenter)
	}

	curY += heroH + 12*s

	// ── Card 2: Daily Goal Progress & Last 7 Days Bar Chart (118px) ──
	progH := 118 * s
	c.FillElevatedCard(padX, curY, cardW, progH, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, pal.cardTopSheen, pal.borderWidth*s)

	c.DrawUIText(tr.StudyTodayGoal, padX+14*s, curY+12*s, cardW*0.44, 16*s, 10.8*s, fwSemibold, pal.fg, dtLeft)
	sessTxt := fmt.Sprintf(tr.StudySessionsFmt, sn.TodaySessions, sn.DailyGoal, sn.TodayFocusMin)
	c.DrawUIText(sessTxt, padX+cardW*0.44, curY+12*s, cardW*0.56-14*s, 16*s, 10.0*s, fwSemibold, accent, dtRight)

	barX := padX + 14*s
	barY := curY + 34*s
	barW := cardW - 28*s
	barH := 7 * s
	c.FillRoundedRect(barX, barY, barW, barH, barH/2, pal.track)
	goalRatio := float32(0)
	if sn.DailyGoal > 0 {
		goalRatio = float32(sn.TodaySessions) / float32(sn.DailyGoal)
		if goalRatio > 1 {
			goalRatio = 1
		}
	}
	if goalRatio > 0 {
		fillW := barW * goalRatio
		if fillW < barH {
			fillW = barH
		}
		barCol := accent
		if sn.DailyGoal > 0 && sn.TodaySessions >= sn.DailyGoal {
			barCol = pal.success
		}
		c.FillRoundedRect(barX, barY, fillW, barH, barH/2, barCol)
	}

	c.DrawUIText(tr.StudyLast7Days, barX, curY+48*s, barW, 14*s, 9.2*s, fwMedium, pal.muted, dtLeft)

	bars := make([]float64, 7)
	maxMin := 50.0
	for i := 0; i < 7 && i < len(sn.Last7Days); i++ {
		v := float64(sn.Last7Days[i].FocusMinutes)
		bars[i] = v
		if v > maxMin {
			maxMin = v
		}
	}
	slotCol := rgbaCol(pal.fg.R, pal.fg.G, pal.fg.B, 14)
	gridCol := rgbaCol(pal.fg.R, pal.fg.G, pal.fg.B, 14)
	c.DrawMetricBars(barX, curY+66*s, barW, 44*s, bars, 0, maxMin, accent, slotCol, gridCol, true, s)
}

func (f *StudyFlyout) renderTasksTab(c *canvas, sn study.Snapshot, pal uiPalette, tr i18n.Strings, accent rgba, devActive bool, padX, cardW, curY, s float32, light bool) {
	maxScroll := len(sn.Tasks) - studyMaxVisibleTasks
	if maxScroll < 0 {
		maxScroll = 0
	}
	if f.taskScroll < 0 {
		f.taskScroll = 0
	}
	if f.taskScroll > maxScroll {
		f.taskScroll = maxScroll
	}
	visTasks := sn.Tasks
	if len(visTasks) > studyMaxVisibleTasks {
		visTasks = visTasks[f.taskScroll : f.taskScroll+studyMaxVisibleTasks]
	}

	editExtra := float32(0)
	if f.taskEditing {
		editExtra = 42 * s
	}
	var ghCands []github.OpenPRItem
	pickerExtra := float32(0)
	if devActive && f.ghPickerOpen {
		ghCands = f.githubImportCandidates()
		pRows := len(ghCands)
		if pRows == 0 {
			pRows = 1
		}
		pickerExtra = float32(pRows*28+10) * s
	}
	var listH float32
	if len(visTasks) == 0 && !f.taskEditing {
		listH = 68 * s
	} else {
		listH = float32(len(visTasks)*36) * s
	}
	tasksCardH := 42*s + editExtra + pickerExtra + listH + 10*s
	c.FillElevatedCard(padX, curY, cardW, tasksCardH, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, pal.cardTopSheen, pal.borderWidth*s)

	// "+" New task button
	addSz := 24 * s
	addR := rectF{X: padX + cardW - 12*s - addSz, Y: curY + 9*s, W: addSz, H: addSz}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "study:task:new", R: addR})
	addBg := rgbaCol(accent.R, accent.G, accent.B, 28)
	if (f.taskEditing && f.taskRenameID == "") || f.hoverID == "study:task:new" {
		addBg = rgbaCol(accent.R, accent.G, accent.B, 46)
	}
	c.FillRoundedRect(addR.X, addR.Y, addR.W, addR.H, 7*s, addBg)
	c.DrawUIText("+", addR.X, addR.Y-0.5*s, addR.W, addR.H, 14.0*s, fwBold, accent, dtCenter)

	// "Limpar feitas" button
	clrW := c.MeasureUIText(tr.StudyClearDone, 8.8*s, fwMedium) + 12*s
	if clrW < 64*s {
		clrW = 64 * s
	}
	clrR := rectF{X: addR.X - clrW - 6*s, Y: curY + 10*s, W: clrW, H: 22 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "study:task:cleardone", R: clrR})
	if f.hoverID == "study:task:cleardone" {
		c.FillRoundedRect(clrR.X, clrR.Y, clrR.W, clrR.H, 6*s, pal.hoverBg)
	}
	c.DrawUIText(tr.StudyClearDone, clrR.X, clrR.Y, clrR.W, clrR.H, 8.8*s, fwMedium, pal.muted, dtCenter)

	hdrRightX := clrR.X - 4*s

	// Optional "Do GitHub" picker button (ONLY when DevMode && GitHub configured)
	if devActive {
		ghBtnW := c.MeasureUIText(tr.StudyFromGitHubBtn, 8.6*s, fwSemibold) + 12*s
		if ghBtnW < 60*s {
			ghBtnW = 60 * s
		}
		ghBtnR := rectF{X: hdrRightX - ghBtnW, Y: curY + 10*s, W: ghBtnW, H: 22 * s}
		f.hitAreas = append(f.hitAreas, hitArea{ID: "study:task:ghpicker", R: ghBtnR})
		ghBtnBg := pal.subtleBtnBg
		ghBtnFg := pal.muted
		if f.ghPickerOpen {
			ghBtnBg = rgbaCol(accent.R, accent.G, accent.B, 30)
			ghBtnFg = accent
		} else if f.hoverID == "study:task:ghpicker" {
			ghBtnBg = pal.hoverBg
			ghBtnFg = pal.fg
		}
		c.FillRoundedRect(ghBtnR.X, ghBtnR.Y, ghBtnR.W, ghBtnR.H, 6*s, ghBtnBg)
		c.DrawUIText(tr.StudyFromGitHubBtn, ghBtnR.X, ghBtnR.Y, ghBtnR.W, ghBtnR.H, 8.6*s, fwSemibold, ghBtnFg, dtCenter)
		hdrRightX = ghBtnR.X - 4*s
	}

	// Scroll arrows when more than 6 tasks exist
	if len(sn.Tasks) > studyMaxVisibleTasks {
		arrSz := 20 * s
		downR := rectF{X: hdrRightX - arrSz, Y: curY + 11*s, W: arrSz, H: arrSz}
		upR := rectF{X: downR.X - arrSz - 2*s, Y: curY + 11*s, W: arrSz, H: arrSz}
		f.hitAreas = append(f.hitAreas,
			hitArea{ID: "study:task:up", R: upR},
			hitArea{ID: "study:task:down", R: downR},
		)
		upCol := pal.muted
		if f.taskScroll <= 0 {
			upCol = pal.faint
		} else if f.hoverID == "study:task:up" {
			c.FillRoundedRect(upR.X, upR.Y, upR.W, upR.H, 5*s, pal.hoverBg)
			upCol = pal.fg
		}
		downCol := pal.muted
		if f.taskScroll >= maxScroll {
			downCol = pal.faint
		} else if f.hoverID == "study:task:down" {
			c.FillRoundedRect(downR.X, downR.Y, downR.W, downR.H, 5*s, pal.hoverBg)
			downCol = pal.fg
		}
		c.DrawUIText("▲", upR.X, upR.Y, upR.W, upR.H, 8.0*s, fwBold, upCol, dtCenter)
		c.DrawUIText("▼", downR.X, downR.Y, downR.W, downR.H, 8.0*s, fwBold, downCol, dtCenter)
		hdrRightX = upR.X - 4*s
	}

	// Tasks header title
	c.DrawUIText(tr.StudyTasksTitle, padX+14*s, curY+11*s, hdrRightX-(padX+14*s), 20*s, 11.2*s, fwSemibold, pal.fg, dtLeft)
	c.FillRect(padX+12*s, curY+39*s, cardW-24*s, 1, pal.hairline)

	rowY := curY + 44*s

	// Inline new-task / rename input row when taskEditing == true
	if f.taskEditing {
		inH := 32 * s
		cancelSz := 24 * s
		cancelR := rectF{X: padX + cardW - 12*s - cancelSz, Y: rowY + (inH-cancelSz)/2, W: cancelSz, H: cancelSz}
		submitLbl := tr.StudyTaskAddBtn
		if f.taskRenameID != "" {
			submitLbl = tr.Save
		}
		submitW := c.MeasureUIText(submitLbl, 9.0*s, fwBold) + 14*s
		if submitW < 54*s {
			submitW = 54 * s
		}
		submitR := rectF{X: cancelR.X - submitW - 5*s, Y: rowY + 2*s, W: submitW, H: inH - 4*s}
		est := f.taskEstPomos
		if est < 1 || est > 4 {
			est = 2
		}
		estW := 30 * s
		estR := rectF{X: submitR.X - estW - 5*s, Y: rowY + 2*s, W: estW, H: inH - 4*s}
		inputR := rectF{X: padX + 12*s, Y: rowY, W: estR.X - (padX + 12*s) - 5*s, H: inH}

		f.hitAreas = append(f.hitAreas,
			hitArea{ID: "study:task:input", R: inputR},
			hitArea{ID: "study:task:est", R: estR},
			hitArea{ID: "study:task:submit", R: submitR},
			hitArea{ID: "study:task:cancel", R: cancelR},
		)

		inBg := rgbaCol(0, 0, 0, 42)
		if light {
			inBg = rgb(255, 255, 255)
		}
		c.FillRoundedRect(inputR.X, inputR.Y, inputR.W, inputR.H, 8*s, inBg)
		c.StrokeRoundedRect(inputR.X, inputR.Y, inputR.W, inputR.H, 8*s, 1.3*s, accent)

		dispTxt := f.taskDraft
		txtCol := pal.fg
		if dispTxt == "" {
			if f.caretVisible {
				dispTxt = "|"
				txtCol = accent
			} else {
				dispTxt = tr.StudyTaskPlaceholder
				txtCol = pal.faint
			}
		} else if f.caretVisible {
			dispTxt += "|"
		}
		c.DrawUIText(dispTxt, inputR.X+9*s, inputR.Y, inputR.W-16*s, inputR.H, 9.8*s, fwMedium, txtCol, dtLeft)

		estBg := rgbaCol(accent.R, accent.G, accent.B, 26)
		if f.hoverID == "study:task:est" {
			estBg = rgbaCol(accent.R, accent.G, accent.B, 44)
		}
		c.FillRoundedRect(estR.X, estR.Y, estR.W, estR.H, 7*s, estBg)
		c.StrokeRoundedRect(estR.X, estR.Y, estR.W, estR.H, 7*s, 1*s, rgbaCol(accent.R, accent.G, accent.B, 96))
		c.DrawUIText(fmt.Sprintf("%dp", est), estR.X, estR.Y, estR.W, estR.H, 9.2*s, fwBold, accent, dtCenter)

		subBg := accent
		if f.hoverID == "study:task:submit" {
			subBg = blendRGB(accent, rgb(255, 255, 255), 0.14)
		}
		c.FillRoundedRect(submitR.X, submitR.Y, submitR.W, submitR.H, 7*s, subBg)
		c.DrawUIText(submitLbl, submitR.X, submitR.Y, submitR.W, submitR.H, 9.0*s, fwBold, rgb(15, 18, 28), dtCenter)

		canCol := pal.muted
		if f.hoverID == "study:task:cancel" {
			c.FillRoundedRect(cancelR.X, cancelR.Y, cancelR.W, cancelR.H, 6*s, pal.hoverBg)
			canCol = pal.critical
		}
		c.DrawUIText("×", cancelR.X, cancelR.Y-0.5*s, cancelR.W, cancelR.H, 12.5*s, fwBold, canCol, dtCenter)

		rowY += 40 * s
	}

	// Inline GitHub PR/Issue import picker when ghPickerOpen && devActive
	if devActive && f.ghPickerOpen {
		pRows := len(ghCands)
		if pRows == 0 {
			pRows = 1
		}
		boxH := float32(pRows*28+6) * s
		boxR := rectF{X: padX + 10*s, Y: rowY, W: cardW - 20*s, H: boxH}
		c.FillRoundedRect(boxR.X, boxR.Y, boxR.W, boxR.H, 8*s, pal.subtleBtnBg)
		c.StrokeRoundedRect(boxR.X, boxR.Y, boxR.W, boxR.H, 8*s, 1*s, pal.cardBorder)
		if len(ghCands) == 0 {
			c.DrawUIText(tr.StudyNoGitHubItems, boxR.X+10*s, boxR.Y+3*s, boxR.W-20*s, 24*s, 9.4*s, fwRegular, pal.muted, dtLeft)
		} else {
			py := boxR.Y + 3*s
			for i, item := range ghCands {
				impID := fmt.Sprintf("study:task:ghimport:%d", i)
				impR := rectF{X: boxR.X + 4*s, Y: py, W: boxR.W - 8*s, H: 24 * s}
				f.hitAreas = append(f.hitAreas, hitArea{ID: impID, R: impR})
				if f.hoverID == impID {
					c.FillRoundedRect(impR.X, impR.Y, impR.W, impR.H, 6*s, pal.hoverBg)
				}
				line := fmt.Sprintf("#%d · %s", item.Number, item.Title)
				c.DrawUIText(line, impR.X+8*s, impR.Y, impR.W-14*s, impR.H, 9.2*s, fwMedium, pal.fg, dtLeft)
				py += 28 * s
			}
		}
		rowY += pickerExtra
	}

	if len(visTasks) == 0 && !f.taskEditing {
		emptyR := rectF{X: padX + 12*s, Y: rowY + 6*s, W: cardW - 24*s, H: 52 * s}
		f.hitAreas = append(f.hitAreas, hitArea{ID: "study:task:new", R: emptyR})
		emptyBg := pal.subtleBtnBg
		if f.hoverID == "study:task:new" {
			emptyBg = pal.hoverBg
		}
		c.FillRoundedRect(emptyR.X, emptyR.Y, emptyR.W, emptyR.H, 9*s, emptyBg)
		c.StrokeRoundedRect(emptyR.X, emptyR.Y, emptyR.W, emptyR.H, 9*s, 1*s, pal.cardBorder)
		c.DrawUIText(tr.StudyNoTasks, emptyR.X+12*s, emptyR.Y, emptyR.W-24*s, emptyR.H, 10.4*s, fwMedium, pal.muted, dtCenter)
		return
	}

	for _, task := range visTasks {
		rh := 34 * s
		isActive := task.ID == sn.ActiveTaskID && !task.Done

		chkSz := 18 * s
		chkR := rectF{X: padX + 14*s, Y: rowY + (rh-chkSz)/2, W: chkSz, H: chkSz}
		doneID := "study:task:done:" + task.ID
		f.hitAreas = append(f.hitAreas, hitArea{ID: doneID, R: chkR})

		delSz := 20 * s
		delR := rectF{X: padX + cardW - 12*s - delSz, Y: rowY + (rh-delSz)/2, W: delSz, H: delSz}
		delID := "study:task:del:" + task.ID
		f.hitAreas = append(f.hitAreas, hitArea{ID: delID, R: delR})

		est := task.PomodorosEst
		if est < 1 {
			est = 1
		}
		pomoTxt := fmt.Sprintf("%d/%d", task.PomodorosDone, est)
		pomoW := 34 * s
		pomoH := 18 * s
		pomoX := delR.X - pomoW - 5*s
		pomoY := rowY + (rh-pomoH)/2

		titleRightX := pomoX
		var extPillR rectF
		hasExtLink := strings.TrimSpace(task.ExternalRef) != "" && strings.TrimSpace(task.ExternalURL) != ""
		if hasExtLink {
			extW := c.MeasureUIText(task.ExternalRef, 8.6*s, fwBold) + 12*s
			if extW < 30*s {
				extW = 30 * s
			}
			if extW > 56*s {
				extW = 56 * s
			}
			extPillR = rectF{X: pomoX - extW - 5*s, Y: pomoY, W: extW, H: pomoH}
			titleRightX = extPillR.X
		}

		actR := rectF{X: chkR.X + chkR.W + 6*s, Y: rowY, W: titleRightX - (chkR.X + chkR.W + 8*s), H: rh}
		actID := "study:task:active:" + task.ID
		f.hitAreas = append(f.hitAreas, hitArea{ID: actID, R: actR})

		if isActive {
			c.FillRoundedRect(padX+8*s, rowY, cardW-16*s, rh, 8*s, rgbaCol(accent.R, accent.G, accent.B, 22))
		} else if f.hoverID == actID {
			c.FillRoundedRect(padX+8*s, rowY, cardW-16*s, rh, 8*s, pal.hoverBg)
		}

		if task.Done {
			c.FillRoundedRect(chkR.X, chkR.Y, chkR.W, chkR.H, 5*s, pal.success)
			c.DrawUIText("✓", chkR.X, chkR.Y-0.5*s, chkR.W, chkR.H, 11.0*s, fwBold, rgb(15, 18, 28), dtCenter)
		} else {
			bdr := pal.cardBorder
			if f.hoverID == doneID {
				bdr = accent
			}
			c.StrokeRoundedRect(chkR.X, chkR.Y, chkR.W, chkR.H, 5*s, 1.4*s, bdr)
		}

		if hasExtLink {
			urlID := "study:task:url:" + task.ID
			f.hitAreas = append(f.hitAreas, hitArea{ID: urlID, R: extPillR})
			extBg := rgbaCol(accent.R, accent.G, accent.B, 24)
			if f.hoverID == urlID {
				extBg = rgbaCol(accent.R, accent.G, accent.B, 46)
			}
			c.FillRoundedRect(extPillR.X, extPillR.Y, extPillR.W, extPillR.H, extPillR.H/2, extBg)
			c.DrawUIText(task.ExternalRef, extPillR.X, extPillR.Y, extPillR.W, extPillR.H, 8.6*s, fwBold, accent, dtCenter)
		}

		pomoBg := pal.chipBg
		pomoFg := pal.chipFg
		if isActive {
			pomoBg = rgbaCol(accent.R, accent.G, accent.B, 30)
			pomoFg = accent
		}
		c.FillRoundedRect(pomoX, pomoY, pomoW, pomoH, pomoH/2, pomoBg)
		c.DrawUIText(pomoTxt, pomoX, pomoY, pomoW, pomoH, 9.0*s, fwSemibold, pomoFg, dtCenter)

		titleCol := pal.fg
		if task.Done {
			titleCol = pal.faint
		}
		c.DrawUIText(task.Title, actR.X+2*s, rowY, titleRightX-actR.X-6*s, rh, 10.6*s, fwMedium, titleCol, dtLeft)

		delCol := pal.faint
		if f.hoverID == delID {
			c.FillRoundedRect(delR.X, delR.Y, delR.W, delR.H, 5*s, pal.hoverBg)
			delCol = pal.critical
		}
		c.DrawUIText("×", delR.X, delR.Y-0.5*s, delR.W, delR.H, 12.0*s, fwBold, delCol, dtCenter)

		rowY += 36 * s
	}
}

func (f *StudyFlyout) drawSwitch(c *canvas, x, y, w, h float32, on, hovered bool, accent rgba, pal uiPalette) {
	s := f.scale
	if s <= 0 {
		s = 1.0
	}
	knobR := (h - 7.5*s) / 2
	if hovered {
		knobR += 0.5 * s
	}
	if on {
		c.FillRoundedRect(x, y, w, h, h/2, accent)
		c.FillCircle(x+w-knobR-3.8*s, y+h/2, knobR, rgb(15, 18, 28))
	} else {
		if hovered {
			c.FillRoundedRect(x, y, w, h, h/2, pal.subtleBtnBg)
		}
		c.StrokeRoundedRect(x, y, w, h, h/2, 1.15*s, pal.switchBorder)
		knobCol := pal.muted
		if hovered {
			knobCol = pal.fg
		}
		c.FillCircle(x+knobR+3.8*s, y+h/2, knobR, knobCol)
	}
}

func (f *StudyFlyout) renderOptionsTab(c *canvas, sn study.Snapshot, pal uiPalette, tr i18n.Strings, accent rgba, padX, cardW, curY, s float32) {
	innerX := padX + 14*s
	innerW := cardW - 28*s

	// ── Card 1: Ambient Sound (78px or 108px with volume slider) ──
	ambMode := study.NormalizeAmbientMode(sn.AmbientMode)
	ambCardH := 78 * s
	if ambMode != study.AmbientOff {
		ambCardH = 108 * s
	}
	c.FillElevatedCard(padX, curY, cardW, ambCardH, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, pal.cardTopSheen, pal.borderWidth*s)
	c.DrawUIText(tr.StudyAmbientLabel, innerX, curY+11*s, innerW, 18*s, 10.6*s, fwSemibold, pal.muted, dtLeft)

	ambPills := []struct {
		id    string
		mode  string
		label string
	}{
		{"study:amb:off", study.AmbientOff, tr.StudyAmbientOff},
		{"study:amb:brown", study.AmbientBrown, tr.StudyAmbientBrown},
		{"study:amb:pink", study.AmbientPink, tr.StudyAmbientPink},
		{"study:amb:rain", study.AmbientRain, tr.StudyAmbientRain},
	}
	ambY := curY + 36*s
	ambH := 28 * s
	ambGap := 6 * s
	ambPillW := (innerW - ambGap*3) / 4
	for i, ap := range ambPills {
		ar := rectF{X: innerX + float32(i)*(ambPillW+ambGap), Y: ambY, W: ambPillW, H: ambH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: ap.id, R: ar})
		active := ambMode == ap.mode
		bg := pal.subtleBtnBg
		bdr := pal.cardBorder
		fg := pal.muted
		if active {
			bg = rgbaCol(accent.R, accent.G, accent.B, 34)
			bdr = rgbaCol(accent.R, accent.G, accent.B, 118)
			fg = accent
		} else if f.hoverID == ap.id {
			bg = pal.hoverBg
			fg = pal.fg
		}
		c.FillRoundedRect(ar.X, ar.Y, ar.W, ar.H, 8*s, bg)
		c.StrokeRoundedRect(ar.X, ar.Y, ar.W, ar.H, 8*s, 1*s, bdr)
		c.DrawUIText(ap.label, ar.X+2*s, ar.Y, ar.W-4*s, ar.H, 9.4*s, fwSemibold, fg, dtCenter)
	}

	if ambMode != study.AmbientOff {
		volY := curY + 72*s
		volH := 24 * s
		pctW := 36 * s
		trackX := innerX + 2*s
		trackW := innerW - pctW - 10*s
		trackH := 6 * s
		trackY := volY + (volH-trackH)/2
		f.ambVolTrackR = rectF{X: trackX, Y: trackY, W: trackW, H: trackH}
		volHitR := rectF{X: trackX, Y: volY, W: trackW, H: volH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: "study:amb:vol", R: volHitR})

		volPct := sn.AmbientVolume
		if volPct < 0 {
			volPct = 0
		} else if volPct > 100 {
			volPct = 100
		}
		c.FillRoundedRect(trackX, trackY, trackW, trackH, trackH/2, pal.track)
		fillW := trackW * float32(volPct) / 100.0
		if fillW > 0 {
			if fillW < trackH {
				fillW = trackH
			}
			c.FillRoundedRect(trackX, trackY, fillW, trackH, trackH/2, accent)
		}
		knobX := trackX + trackW*float32(volPct)/100.0
		knobR := 6.0 * s
		if f.hoverID == "study:amb:vol" || f.ambVolDragging {
			knobR = 7.0 * s
		}
		c.FillCircle(knobX, volY+volH/2, knobR, pal.fg)
		c.FillCircle(knobX, volY+volH/2, knobR-1.8*s, accent)
		c.DrawUIText(fmt.Sprintf("%d%%", volPct), innerX+innerW-pctW, volY, pctW, volH, 9.4*s, fwSemibold, pal.fg, dtRight)
	}

	curY += ambCardH + 10*s

	// ── Card 2: Custom Durations (110px) ──
	durCardH := 110 * s
	c.FillElevatedCard(padX, curY, cardW, durCardH, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, pal.cardTopSheen, pal.borderWidth*s)
	c.DrawUIText(tr.StudyCustomDurationsTitle, innerX, curY+10*s, innerW, 18*s, 10.6*s, fwSemibold, pal.muted, dtLeft)

	segTrackBg, _ := settingsSegColors(pal)
	drawStepperRow := func(y float32, label string, valMin int, decID, incID string) {
		rh := 36 * s
		boxW := 96 * s
		boxH := 26 * s
		boxX := innerX + innerW - boxW
		boxY := y + (rh-boxH)/2

		c.DrawUIText(label, innerX, y, boxX-innerX-10*s, rh, 11.0*s, fwMedium, pal.fg, dtLeft)

		c.FillRoundedRect(boxX, boxY, boxW, boxH, 8*s, segTrackBg)
		c.StrokeRoundedRect(boxX, boxY, boxW, boxH, 8*s, 1*s, pal.cardBorder)

		btnSz := 22 * s
		decR := rectF{X: boxX + 2*s, Y: boxY + 2*s, W: btnSz, H: btnSz}
		incR := rectF{X: boxX + boxW - 2*s - btnSz, Y: boxY + 2*s, W: btnSz, H: btnSz}
		valX := decR.X + decR.W
		valW := incR.X - valX

		f.hitAreas = append(f.hitAreas,
			hitArea{ID: decID, R: decR},
			hitArea{ID: incID, R: incR},
		)

		decBg := pal.subtleBtnBg
		if f.hoverID == decID {
			decBg = pal.hoverBg
		}
		c.FillRoundedRect(decR.X, decR.Y, decR.W, decR.H, 6*s, decBg)
		c.DrawUIText("−", decR.X, decR.Y-0.5*s, decR.W, decR.H, 12.0*s, fwSemibold, pal.fg, dtCenter)

		valCol := pal.fg
		if sn.Preset == string(study.PresetCustom) {
			valCol = accent
		}
		c.DrawUIText(fmt.Sprintf("%dm", valMin), valX, boxY, valW, boxH, 10.6*s, fwBold, valCol, dtCenter)

		incBg := pal.subtleBtnBg
		if f.hoverID == incID {
			incBg = pal.hoverBg
		}
		c.FillRoundedRect(incR.X, incR.Y, incR.W, incR.H, 6*s, incBg)
		c.DrawUIText("+", incR.X, incR.Y-0.5*s, incR.W, incR.H, 12.0*s, fwSemibold, pal.fg, dtCenter)
	}

	focusMin := sn.FocusMin
	if focusMin <= 0 {
		focusMin = 25
	}
	breakMin := sn.ShortBreakMin
	if breakMin <= 0 {
		breakMin = 5
	}
	drawStepperRow(curY+32*s, tr.StudyCustomFocusLbl, focusMin, "study:dur:focus-", "study:dur:focus+")
	c.FillRect(innerX, curY+68*s, innerW, 1, pal.hairline)
	drawStepperRow(curY+68*s, tr.StudyCustomBreakLbl, breakMin, "study:dur:break-", "study:dur:break+")

	curY += durCardH + 10*s

	// ── Card 3: Behavior + Developer Mode (218px) ──
	behCardH := 218 * s
	c.FillElevatedCard(padX, curY, cardW, behCardH, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, pal.cardTopSheen, pal.borderWidth*s)
	c.DrawUIText(tr.StudyBehaviorTitle, innerX, curY+10*s, innerW, 18*s, 10.6*s, fwSemibold, pal.muted, dtLeft)

	devOn := f.cfg != nil && f.cfg.Get().DevMode
	type behRow struct {
		id    string
		label string
		on    bool
	}
	rows := []behRow{
		{"study:sound", tr.StudySoundLabel, sn.SoundEnabled},
		{"study:autostart", tr.StudyAutoStartLabel, sn.AutoStartNext},
		{"study:automedia", tr.StudyAutoMediaLabel, sn.AutoMedia},
		{"study:ducking", tr.StudyFocusDuckLabel, sn.FocusDucking},
		{"study:devmode", tr.DevModeLabel, devOn},
	}
	ry := curY + 32*s
	rowH := 36 * s
	swW := 34 * s
	swH := 18 * s
	for i, r := range rows {
		if i > 0 {
			c.FillRect(innerX, ry, innerW, 1, pal.hairline)
		}
		hitR := rectF{X: padX + 4*s, Y: ry + 2*s, W: cardW - 8*s, H: rowH - 4*s}
		f.hitAreas = append(f.hitAreas, hitArea{ID: r.id, R: hitR})
		if f.hoverID == r.id {
			c.FillRoundedRect(hitR.X, hitR.Y, hitR.W, hitR.H, 8*s, pal.hoverBg)
		}
		c.DrawUIText(r.label, innerX, ry, innerW-swW-10*s, rowH, 10.8*s, fwMedium, pal.fg, dtLeft)
		f.drawSwitch(c, innerX+innerW-swW, ry+(rowH-swH)/2, swW, swH, r.on, f.hoverID == r.id, accent, pal)
		ry += rowH
	}
}

func (f *StudyFlyout) submitTaskDraft() bool {
	if f == nil || !f.taskEditing {
		return false
	}
	title := strings.TrimSpace(f.taskDraft)
	if title != "" && f.studyMgr != nil {
		if f.taskRenameID != "" {
			f.studyMgr.RenameTask(f.taskRenameID, title)
		} else {
			est := f.taskEstPomos
			if est < 1 || est > 4 {
				est = 2
			}
			f.studyMgr.AddTask(title, "", est)
		}
	}
	f.taskDraft = ""
	f.taskRenameID = ""
	f.taskEditing = false
	f.taskSelectAll = false
	f.syncCaretBlinkTimer()
	if f.hwnd != 0 {
		f.syncWindowHeight()
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
	return true
}

func (f *StudyFlyout) startTaskRename(taskID string) bool {
	if f == nil || f.studyMgr == nil || taskID == "" {
		return false
	}
	sn := f.studyMgr.Snapshot()
	for _, t := range sn.Tasks {
		if t.ID == taskID {
			f.activeTab = studyTabTasks
			f.taskEditing = true
			f.taskRenameID = taskID
			f.taskDraft = t.Title
			f.taskSelectAll = true
			f.ghPickerOpen = false
			f.syncCaretBlinkTimer()
			if f.hwnd != 0 {
				f.syncWindowHeight()
				procInvalidateRect.Call(f.hwnd, 0, 0)
			}
			return true
		}
	}
	return false
}

func (f *StudyFlyout) applyAmbient(mode string, vol int) {
	mode = study.NormalizeAmbientMode(mode)
	if vol < 0 {
		vol = 0
	} else if vol > 100 {
		vol = 100
	}
	if f.onAmbientChange != nil {
		f.onAmbientChange(mode, vol)
	} else {
		if f.cfg != nil {
			_ = f.cfg.SetStudyAmbient(mode, vol)
		}
		if f.studyMgr != nil {
			f.studyMgr.SetAmbient(mode, vol)
		}
	}
	if f.onConfigSync != nil {
		f.onConfigSync()
	}
	if f.hwnd != 0 {
		f.syncWindowHeight()
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *StudyFlyout) updateAmbientVolumeFromX(mx float32) {
	if f == nil || f.ambVolTrackR.W <= 0 || f.studyMgr == nil {
		return
	}
	sn := f.studyMgr.Snapshot()
	mode := study.NormalizeAmbientMode(sn.AmbientMode)
	if mode == study.AmbientOff {
		return
	}
	ratio := (mx - f.ambVolTrackR.X) / f.ambVolTrackR.W
	if ratio < 0 {
		ratio = 0
	} else if ratio > 1 {
		ratio = 1
	}
	vol := int(ratio*100 + 0.5)
	if vol != sn.AmbientVolume {
		f.applyAmbient(mode, vol)
	}
}

func (f *StudyFlyout) handleTextChar(ch rune) bool {
	if f == nil || !f.taskEditing {
		return false
	}
	return f.handleTaskInputChar(ch)
}

func (f *StudyFlyout) handleTaskInputChar(ch rune) bool {
	switch ch {
	case 0x08, 0x0D, 0x1B: // Backspace, Enter, Esc handled in wmKeyDown
		return true
	case 0x01: // Ctrl+A
		f.taskSelectAll = true
		return true
	case 0x7F: // Ctrl+Backspace
		f.taskDraft = ""
		f.taskSelectAll = false
		f.caretVisible = true
		if f.hwnd != 0 {
			procInvalidateRect.Call(f.hwnd, 0, 0)
		}
		return true
	case 0x16: // Ctrl+V paste
		clip := readClipboardText()
		if clip != "" {
			if f.taskSelectAll {
				f.taskDraft = ""
				f.taskSelectAll = false
			}
			f.appendTaskRunes(clip)
		}
		return true
	}
	if ch < 0x20 {
		return true
	}
	if f.taskSelectAll {
		f.taskDraft = ""
		f.taskSelectAll = false
	}
	f.appendTaskRunes(string(ch))
	return true
}

func (f *StudyFlyout) appendTaskRunes(s string) {
	const maxRunes = 60
	cur := []rune(f.taskDraft)
	for _, r := range s {
		if r == '\r' || r == '\n' || r == '\t' {
			r = ' '
		}
		if r < 0x20 || r == 0x7F {
			continue
		}
		if len(cur) >= maxRunes {
			break
		}
		cur = append(cur, r)
	}
	f.taskDraft = string(cur)
	f.caretVisible = true
	if f.hwnd != 0 {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *StudyFlyout) handleTextKeyDown(vk uintptr) bool {
	if f == nil {
		return false
	}

	if f.taskEditing {
		switch vk {
		case vkEscape:
			f.taskEditing = false
			f.taskRenameID = ""
			f.taskDraft = ""
			f.taskSelectAll = false
			f.syncCaretBlinkTimer()
			if f.hwnd != 0 {
				f.syncWindowHeight()
				procInvalidateRect.Call(f.hwnd, 0, 0)
			}
			return true
		case vkReturn:
			f.submitTaskDraft()
			return true
		case vkBack:
			if f.taskSelectAll || isKeyDownNow(vkControl) {
				f.taskDraft = ""
				f.taskSelectAll = false
			} else if len(f.taskDraft) > 0 {
				_, sz := utf8.DecodeLastRuneInString(f.taskDraft)
				f.taskDraft = f.taskDraft[:len(f.taskDraft)-sz]
			}
			f.caretVisible = true
			if f.hwnd != 0 {
				procInvalidateRect.Call(f.hwnd, 0, 0)
			}
			return true
		}
		return false
	}

	if f.ghPickerOpen && vk == vkEscape {
		f.ghPickerOpen = false
		if f.hwnd != 0 {
			f.syncWindowHeight()
			procInvalidateRect.Call(f.hwnd, 0, 0)
		}
		return true
	}

	return false
}

func (f *StudyFlyout) handleClick(id string) bool {
	if f == nil || id == "" {
		return false
	}
	switch {
	case id == "study:tab:focus":
		f.activeTab = studyTabFocus
		f.focusIdx = -1
		f.taskEditing = false
		f.taskRenameID = ""
		f.ghPickerOpen = false
		f.syncCaretBlinkTimer()
	case id == "study:tab:tasks":
		f.activeTab = studyTabTasks
		f.focusIdx = -1
	case id == "study:tab:options":
		f.activeTab = studyTabOptions
		f.focusIdx = -1
		f.taskEditing = false
		f.taskRenameID = ""
		f.ghPickerOpen = false
		f.syncCaretBlinkTimer()
	case id == "study:devmode":
		if f.onToggleDevMode != nil {
			f.onToggleDevMode()
		} else if f.cfg != nil {
			_ = f.cfg.SetDevMode(!f.cfg.Get().DevMode)
		}
	case id == "study:open_github":
		if f.onOpenGitHub != nil {
			f.onOpenGitHub()
		}
		return true
	case id == "study:task:ghpicker":
		if !f.isDevContextActive() {
			return false
		}
		f.ghPickerOpen = !f.ghPickerOpen
		if f.ghPickerOpen {
			f.taskEditing = false
			f.taskRenameID = ""
			f.syncCaretBlinkTimer()
		}
	case strings.HasPrefix(id, "study:task:ghimport:"):
		var idx int
		if _, err := fmt.Sscanf(id, "study:task:ghimport:%d", &idx); err == nil {
			cands := f.githubImportCandidates()
			if idx >= 0 && idx < len(cands) && f.studyMgr != nil {
				item := cands[idx]
				ref := ""
				if item.Number > 0 {
					ref = fmt.Sprintf("#%d", item.Number)
				}
				f.studyMgr.AddTaskWithLink(item.Title, item.Repo, 2, ref, item.URL)
				f.ghPickerOpen = false
			}
		}
	case strings.HasPrefix(id, "study:task:url:"):
		taskID := strings.TrimPrefix(id, "study:task:url:")
		if f.studyMgr != nil {
			for _, t := range f.studyMgr.Snapshot().Tasks {
				if t.ID == taskID && strings.TrimSpace(t.ExternalURL) != "" {
					openURLInBrowser(t.ExternalURL)
					break
				}
			}
		}
		return true
	case id == "study:toggle":
		if f.onToggleStart != nil {
			f.onToggleStart()
		} else if f.studyMgr != nil {
			f.studyMgr.ToggleStartPause()
		}
	case id == "study:reset":
		if f.studyMgr != nil {
			f.studyMgr.Reset()
		}
	case id == "study:skip":
		if f.studyMgr != nil {
			f.studyMgr.SkipPhase()
		}
	case id == "study:extend5":
		if f.studyMgr != nil {
			f.studyMgr.ExtendFocus(5)
		}
	case strings.HasPrefix(id, "study:preset:"):
		presetID := strings.TrimPrefix(id, "study:preset:")
		if spec, ok := study.PresetByID(presetID); ok {
			if f.cfg != nil {
				_ = f.cfg.SetStudyPreset(string(spec.ID), spec.FocusMin, spec.ShortBreakMin, spec.LongBreakMin, spec.CyclesBeforeLong)
			}
			if f.studyMgr != nil {
				f.studyMgr.SelectPreset(presetID)
			}
			if f.onConfigSync != nil {
				f.onConfigSync()
			}
		}
	case id == "study:dnd":
		if f.onToggleDND != nil {
			f.onToggleDND()
		} else if f.studyMgr != nil {
			next := !f.studyMgr.Snapshot().DNDEnabled
			if f.cfg != nil {
				_ = f.cfg.SetStudyDND(next)
			}
			f.studyMgr.SetDND(next)
			if f.onConfigSync != nil {
				f.onConfigSync()
			}
		}
	case id == "study:sound":
		if f.studyMgr != nil {
			next := !f.studyMgr.Snapshot().SoundEnabled
			if f.cfg != nil {
				_ = f.cfg.SetStudySound(next)
			}
			f.studyMgr.SetSound(next)
			if f.onConfigSync != nil {
				f.onConfigSync()
			}
		}
	case id == "study:autostart":
		if f.studyMgr != nil {
			next := !f.studyMgr.Snapshot().AutoStartNext
			if f.cfg != nil {
				_ = f.cfg.SetStudyAutoStart(next)
			}
			f.studyMgr.SetAutoStart(next)
			if f.onConfigSync != nil {
				f.onConfigSync()
			}
		}
	case id == "study:automedia":
		if f.studyMgr != nil {
			next := !f.studyMgr.Snapshot().AutoMedia
			if f.cfg != nil {
				_ = f.cfg.SetStudyAutoMedia(next)
			}
			f.studyMgr.SetAutoMedia(next)
			if f.onConfigSync != nil {
				f.onConfigSync()
			}
		}
	case id == "study:ducking":
		if f.studyMgr != nil {
			next := !f.studyMgr.Snapshot().FocusDucking
			if f.cfg != nil {
				_ = f.cfg.SetStudyFocusDucking(next)
			}
			f.studyMgr.SetFocusDucking(next)
			if f.onConfigSync != nil {
				f.onConfigSync()
			}
		}
	case id == "study:dur:focus-" || id == "study:dur:focus+" || id == "study:dur:break-" || id == "study:dur:break+":
		if f.studyMgr != nil {
			sn := f.studyMgr.Snapshot()
			focusMin := sn.FocusMin
			if focusMin <= 0 {
				focusMin = 25
			}
			breakMin := sn.ShortBreakMin
			if breakMin <= 0 {
				breakMin = 5
			}
			switch id {
			case "study:dur:focus-":
				focusMin -= 5
			case "study:dur:focus+":
				focusMin += 5
			case "study:dur:break-":
				breakMin--
			case "study:dur:break+":
				breakMin++
			}
			if focusMin < 5 {
				focusMin = 5
			} else if focusMin > 120 {
				focusMin = 120
			}
			if breakMin < 1 {
				breakMin = 1
			} else if breakMin > 60 {
				breakMin = 60
			}
			if f.onCustomDuration != nil {
				f.onCustomDuration(focusMin, breakMin)
			} else {
				if f.cfg != nil {
					cur := f.cfg.Get()
					_ = f.cfg.SetStudyPreset(string(study.PresetCustom), focusMin, breakMin, cur.StudyLongBreakMin, cur.StudyCycles)
				}
				f.studyMgr.SetCustomDurations(focusMin, breakMin)
			}
			if f.onConfigSync != nil {
				f.onConfigSync()
			}
		}
	case id == "study:amb:off" || id == "study:amb:brown" || id == "study:amb:pink" || id == "study:amb:rain":
		mode := strings.TrimPrefix(id, "study:amb:")
		vol := 35
		if f.studyMgr != nil {
			vol = f.studyMgr.Snapshot().AmbientVolume
		}
		if mode != study.AmbientOff && vol <= 0 {
			vol = 35
		}
		f.applyAmbient(mode, vol)
		return true
	case id == "study:amb:vol":
		return true
	case id == "study:task:up":
		if f.taskScroll > 0 {
			f.taskScroll--
		}
	case id == "study:task:down":
		if f.studyMgr != nil {
			maxS := len(f.studyMgr.Snapshot().Tasks) - studyMaxVisibleTasks
			if maxS < 0 {
				maxS = 0
			}
			if f.taskScroll < maxS {
				f.taskScroll++
			}
		}
	case id == "study:task:new":
		f.activeTab = studyTabTasks
		f.taskEditing = true
		f.taskRenameID = ""
		f.taskDraft = ""
		f.ghPickerOpen = false
		f.taskSelectAll = false
		if f.taskEstPomos < 1 || f.taskEstPomos > 4 {
			f.taskEstPomos = 2
		}
		f.syncCaretBlinkTimer()
	case id == "study:task:input":
		f.taskEditing = true
		f.taskSelectAll = false
		f.syncCaretBlinkTimer()
	case id == "study:task:est":
		if f.taskEstPomos < 1 || f.taskEstPomos >= 4 {
			f.taskEstPomos = 1
		} else {
			f.taskEstPomos++
		}
	case id == "study:task:submit":
		f.submitTaskDraft()
		return true
	case id == "study:task:cancel":
		f.taskEditing = false
		f.taskRenameID = ""
		f.taskDraft = ""
		f.taskSelectAll = false
		f.syncCaretBlinkTimer()
	case id == "study:task:cleardone":
		if f.studyMgr != nil {
			f.studyMgr.ClearCompletedTasks()
		}
	case strings.HasPrefix(id, "study:task:done:"):
		taskID := strings.TrimPrefix(id, "study:task:done:")
		if f.studyMgr != nil {
			f.studyMgr.ToggleTaskDone(taskID)
		}
	case strings.HasPrefix(id, "study:task:active:"):
		taskID := strings.TrimPrefix(id, "study:task:active:")
		if f.studyMgr != nil {
			f.studyMgr.SetActiveTask(taskID)
		}
	case strings.HasPrefix(id, "study:task:del:"):
		taskID := strings.TrimPrefix(id, "study:task:del:")
		if f.studyMgr != nil {
			f.studyMgr.DeleteTask(taskID)
		}
	default:
		return false
	}

	if f.hwnd != 0 {
		f.syncWindowHeight()
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
	return true
}

func (f *StudyFlyout) paint(hdc uintptr, w, h int) {
	if f.backbuf == nil || f.backbuf.w != w || f.backbuf.h != h {
		if f.backbuf != nil {
			f.backbuf.Close()
		}
		f.backbuf = newCanvas(hdc, w, h)
	}
	if f.backbuf == nil {
		return
	}
	var sn study.Snapshot
	if f.studyMgr != nil {
		sn = f.studyMgr.Snapshot()
	}
	f.renderToCanvas(f.backbuf, sn, isEffectiveAppsLightTheme(f.cfg))
	f.backbuf.BlitTo(hdc)
}

func studyFlyoutWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	f := activeStudyFlyout
	if f == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return ret
	}

	switch msg {
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		var rc rect
		procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		if rc.Right > 0 && rc.Bottom > 0 {
			f.paint(hdc, int(rc.Right), int(rc.Bottom))
		}
		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0

	case wmDestroy:
		f.releaseBackbuf()
		return 0

	case wmEraseBkgnd:
		return 1

	case wmActivate:
		if (wParam & 0xFFFF) == waInactive {
			f.Hide()
		}
		return 0

	case wmChar:
		if f.handleTextChar(rune(wParam)) {
			return 0
		}

	case wmKeyDown:
		if f.handleTextKeyDown(wParam) {
			return 0
		}
		switch wParam {
		case vkEscape:
			f.Hide()
			return 0
		case vkTab:
			if len(f.hitAreas) > 0 {
				if isKeyDownNow(vkShift) {
					f.focusIdx--
					if f.focusIdx < 0 {
						f.focusIdx = len(f.hitAreas) - 1
					}
				} else {
					f.focusIdx = (f.focusIdx + 1) % len(f.hitAreas)
				}
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		case vkReturn, vkSpace:
			if f.focusIdx >= 0 && f.focusIdx < len(f.hitAreas) {
				f.handleClick(f.hitAreas[f.focusIdx].ID)
			} else if wParam == vkSpace && !f.taskEditing {
				f.handleClick("study:toggle")
			}
			return 0
		}

	case wmTimer:
		if wParam == timerStudyFlyoutAnim && f.animActive {
			elapsed := float64(time.Since(f.animStart).Milliseconds())
			const dur = 120.0
			t := elapsed / dur
			if t >= 1.0 {
				t = 1.0
				f.animActive = false
				procKillTimer.Call(f.hwnd, timerStudyFlyoutAnim)
			}
			ease := 1.0 - (1.0-t)*(1.0-t)*(1.0-t)
			curY := f.animTargetY + int32(float64(f.animSlidePx)*(1.0-ease))
			procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(f.animTargetX), uintptr(curY), 0, 0, swpNoSize|swpNoActivate)
			return 0
		}
		if wParam == timerStudyFlyoutTick && f.IsVisible() {
			f.syncWindowHeight()
			procInvalidateRect.Call(f.hwnd, 0, 0)
			return 0
		}
		if wParam == timerStudyFlyoutBlink && f.IsVisible() {
			f.caretVisible = !f.caretVisible
			procInvalidateRect.Call(f.hwnd, 0, 0)
			return 0
		}

	case wmMouseMove:
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
		if f.ambVolDragging {
			f.updateAmbientVolumeFromX(mx)
			return 0
		}
		if !f.tracking {
			f.tracking = true
			tme := trackMouseEventStruct{CbSize: uint32(unsafe.Sizeof(trackMouseEventStruct{})), DwFlags: tmeLeave, HwndTrack: hwnd}
			procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		}
		hit := ""
		for _, ha := range f.hitAreas {
			if ha.contains(mx, my) {
				hit = ha.ID
				break
			}
		}
		if hit != f.hoverID {
			f.hoverID = hit
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0

	case wmMouseLeave:
		f.tracking = false
		if f.hoverID != "" {
			f.hoverID = ""
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0

	case wmCaptureChanged:
		f.ambVolDragging = false
		return 0

	case wmMouseWheel:
		if f.activeTab == studyTabTasks && f.studyMgr != nil {
			tasks := f.studyMgr.Snapshot().Tasks
			maxS := len(tasks) - studyMaxVisibleTasks
			if maxS > 0 {
				delta := int16((wParam >> 16) & 0xFFFF)
				if delta > 0 && f.taskScroll > 0 {
					f.taskScroll--
					procInvalidateRect.Call(hwnd, 0, 0)
				} else if delta < 0 && f.taskScroll < maxS {
					f.taskScroll++
					procInvalidateRect.Call(hwnd, 0, 0)
				}
			}
		}
		return 0

	case wmLButtonDown:
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
		for _, ha := range f.hitAreas {
			if ha.ID == "study:amb:vol" && ha.contains(mx, my) {
				f.ambVolDragging = true
				procSetCapture.Call(hwnd)
				f.updateAmbientVolumeFromX(mx)
				return 0
			}
		}
		return 0

	case wmLButtonDblClk:
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
		for _, ha := range f.hitAreas {
			if strings.HasPrefix(ha.ID, "study:task:active:") && ha.contains(mx, my) {
				f.startTaskRename(strings.TrimPrefix(ha.ID, "study:task:active:"))
				return 0
			}
		}
		return 0

	case wmLButtonUp:
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
		if f.ambVolDragging {
			f.ambVolDragging = false
			procReleaseCapture.Call()
			f.updateAmbientVolumeFromX(mx)
			return 0
		}
		for _, ha := range f.hitAreas {
			if ha.contains(mx, my) {
				f.handleClick(ha.ID)
				return 0
			}
		}
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}
