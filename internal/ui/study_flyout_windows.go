//go:build windows

package ui

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/brand"
	"vylt/internal/config"
	"vylt/internal/i18n"
	"vylt/internal/study"
)

const (
	studyFlyoutWidthLog      float32 = 364
	timerStudyFlyoutTick             = 55
	timerStudyFlyoutAnim             = 56
)

// StudyFlyout renders Vylt's dedicated Nordic Bento Study / Pomodoro panel (364px),
// anchored cleanly above the taskbar StudyWidget, displaying the live Pomodoro ring,
// quick controls, presets, study tasks, daily goal progress, and 7-day bar chart.
type StudyFlyout struct {
	hwnd           uintptr
	hInstance      uintptr
	studyMgr       *study.Manager
	cfg            *config.Store
	onConfigSync   func()
	onToggleStart  func()
	onToggleDND    func()
	onOpenSettings func()
	onHide         func()

	scale         float32
	hitAreas      []hitArea
	hoverID       string
	pressedID     string
	focusIdx      int
	tracking      bool
	lastHideTime  time.Time
	anchorX       int32
	anchorY       int32
	anchorMonH    uintptr
	lastWinH      int32
	quickTaskIdx  int
	backbuf       *canvas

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
		hInstance: hInstance,
		studyMgr:  studyMgr,
		cfg:       cfg,
		scale:     1.0,
		focusIdx:  -1,
	}
	activeStudyFlyout = f

	className, _ := syscall.UTF16PtrFromString("VyltStudyFlyoutWnd")
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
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
	procKillTimer.Call(f.hwnd, timerStudyFlyoutAnim)
	procKillTimer.Call(f.hwnd, timerStudyFlyoutTick)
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
	rows := len(sn.Tasks)
	if rows == 0 {
		rows = 1
	}
	if rows > 4 {
		rows = 4
	}
	// Header(48) + gap(6) + TimerHero(206) + gap(10) + TasksCard(36 + rows*28) + gap(10) + Progress7dCard(108) + botPad(12)
	return float32(48 + 6 + 206 + 10 + 36 + rows*28 + 10 + 108 + 12)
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

	// Title + Streak badge
	titleX := padX + botSz + 8*s
	titleMaxW := dndR.X - titleX - 6*s
	c.DrawUIText(tr.StudyTitle, titleX, 7*s, titleMaxW, 18*s, 13.0*s, fwBold, pal.fg, dtLeft)
	streakTxt := fmt.Sprintf(tr.StudyStreakFmt, sn.StreakDays)
	streakCol := pal.muted
	if sn.StreakDays > 0 {
		streakCol = accent
	}
	c.DrawUIText(streakTxt, titleX, 25*s, titleMaxW, 15*s, 9.4*s, fwSemibold, streakCol, dtLeft)

	curY := headerH + 6*s

	// ── Card 1: Pomodoro Timer Hero Card (206px) ──
	heroH := 206 * s
	c.FillElevatedCard(padX, curY, cardW, heroH, pal.heroRadius*s, pal.heroBg, pal.heroBgBottom, pal.heroBorder, rgbaCol(0, 0, 0, 0), pal.heroBorderWidth*s)

	// Left circular progress ring (84px) with big timer inside
	ringSz := 84 * s
	ringCX := padX + 14*s + ringSz/2
	ringCY := curY + 12*s + ringSz/2
	prog := float32(sn.Progress())
	if sn.Phase == study.PhaseIdle {
		prog = 0
	}
	c.DrawCircularProgressRing(ringCX, ringCY, ringSz/2-2*s, 4.2*s, prog, pal.heroTrack, accent)
	c.DrawUIText(sn.FormattedTime(), ringCX-ringSz/2+6*s, ringCY-12*s, ringSz-12*s, 24*s, 17.5*s, fwBold, pal.heroFg, dtCenter)

	// Right of ring: Phase label + Cycle pill + Active task
	infoX := padX + 110*s
	infoW := cardW - 122*s
	phaseLbl := studyPhaseFullLabel(sn, tr)
	c.DrawUIText(phaseLbl, infoX, curY+16*s, infoW-48*s, 18*s, 12.6*s, fwBold, pal.heroFg, dtLeft)

	// Cycle pill ("3/4")
	cycTotal := sn.CyclesTotal
	if cycTotal <= 0 {
		cycTotal = 4
	}
	cycIdx := sn.CycleIndex
	if cycIdx <= 0 {
		cycIdx = 1
	}
	cycTxt := fmt.Sprintf("%d/%d", cycIdx, cycTotal)
	cycW := 36 * s
	cycH := 18 * s
	cycX := padX + cardW - 12*s - cycW
	cycY := curY + 16*s
	c.FillRoundedRect(cycX, cycY, cycW, cycH, cycH/2, rgbaCol(accent.R, accent.G, accent.B, 32))
	c.DrawUIText(cycTxt, cycX, cycY, cycW, cycH, 9.4*s, fwBold, accent, dtCenter)

	// Active task subtitle
	taskSub := tr.StudyNoTasks
	taskCol := pal.heroMuted
	if sn.ActiveTaskTitle != "" {
		taskSub = sn.ActiveTaskTitle
		taskCol = pal.heroFg
	}
	c.DrawUITextWrap(taskSub, infoX, curY+39*s, infoW, 34*s, 10.2*s, fwMedium, taskCol, dtLeft)

	// DND live indicator below task when active
	if sn.DNDActive {
		c.DrawUIText(tr.StudyDNDDesc, infoX, curY+76*s, infoW, 14*s, 8.8*s, fwMedium, accent, dtLeft)
	}

	// Row of 4 tactile control buttons: Iniciar/Pausar, Resetar, Pular, +5m
	btnY := curY + 106*s
	btnH := 28 * s
	btnGap := 6 * s
	innerX := padX + 12*s
	innerW := cardW - 24*s
	toggleW := innerW * 0.37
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
			c.FillRoundedRect(br.X, br.Y, br.W, br.H, 8*s, bg)
			c.DrawUIText(b.label, br.X, br.Y, br.W, br.H, 10.6*s, fwBold, rgb(15, 18, 28), dtCenter)
		} else {
			bg := rgbaCol(255, 255, 255, 16)
			if f.hoverID == b.id {
				bg = rgbaCol(255, 255, 255, 28)
			}
			c.FillRoundedRect(br.X, br.Y, br.W, br.H, 8*s, bg)
			c.StrokeRoundedRect(br.X, br.Y, br.W, br.H, 8*s, 1*s, rgbaCol(255, 255, 255, 24))
			c.DrawUIText(b.label, br.X, br.Y, br.W, br.H, 9.8*s, fwSemibold, pal.heroFg, dtCenter)
		}
	}

	// Presets row (25/5 | 50/10 | 15/3)
	preY := curY + 142*s
	preH := 24 * s
	preGap := 6 * s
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
		c.FillRoundedRect(pr.X, pr.Y, pr.W, pr.H, 7*s, bg)
		c.StrokeRoundedRect(pr.X, pr.Y, pr.W, pr.H, 7*s, 1*s, bdr)
		c.DrawUIText(pd.label, pr.X+2*s, pr.Y, pr.W-4*s, pr.H, 9.2*s, fwSemibold, fg, dtCenter)
	}

	// Compact toggles row: Sound + Auto-start
	togY := curY + 173*s
	togH := 22 * s
	togW := (innerW - preGap) / 2
	toggles := []struct {
		id    string
		label string
		on    bool
		x     float32
	}{
		{"study:sound", tr.StudySoundLabel, sn.SoundEnabled, innerX},
		{"study:autostart", tr.StudyAutoStartLabel, sn.AutoStartNext, innerX + togW + preGap},
	}
	for _, tg := range toggles {
		trR := rectF{X: tg.x, Y: togY, W: togW, H: togH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: tg.id, R: trR})
		bg := rgbaCol(255, 255, 255, 8)
		if f.hoverID == tg.id {
			bg = rgbaCol(255, 255, 255, 20)
		}
		c.FillRoundedRect(trR.X, trR.Y, trR.W, trR.H, 6*s, bg)
		dotC := rgbaCol(255, 255, 255, 64)
		txtC := pal.heroMuted
		if tg.on {
			dotC = accent
			txtC = pal.heroFg
		}
		c.FillCircle(trR.X+9*s, trR.Y+trR.H/2, 3.0*s, dotC)
		c.DrawUIText(tg.label, trR.X+17*s, trR.Y, trR.W-21*s, trR.H, 9.0*s, fwMedium, txtC, dtLeft)
	}

	curY += heroH + 10*s

	// ── Card 2: Study Tasks / Goals Card ──
	visTasks := sn.Tasks
	if len(visTasks) > 4 {
		visTasks = visTasks[:4]
	}
	taskRows := len(visTasks)
	if taskRows == 0 {
		taskRows = 1
	}
	tasksCardH := (36 + float32(taskRows)*28) * s
	c.FillElevatedCard(padX, curY, cardW, tasksCardH, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, pal.cardTopSheen, pal.borderWidth*s)

	// Tasks header
	c.DrawUIText(tr.StudyTasksTitle, padX+12*s, curY+8*s, cardW-140*s, 18*s, 10.6*s, fwSemibold, pal.muted, dtLeft)

	// "+" Quick add task button
	addSz := 22 * s
	addR := rectF{X: padX + cardW - 10*s - addSz, Y: curY + 6*s, W: addSz, H: addSz}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "study:task:addquick", R: addR})
	addBg := rgbaCol(accent.R, accent.G, accent.B, 28)
	if f.hoverID == "study:task:addquick" {
		addBg = rgbaCol(accent.R, accent.G, accent.B, 46)
	}
	c.FillRoundedRect(addR.X, addR.Y, addR.W, addR.H, 6*s, addBg)
	c.DrawUIText("+", addR.X, addR.Y-0.5*s, addR.W, addR.H, 13.0*s, fwBold, accent, dtCenter)

	// "Limpar concluídas" button
	clrW := c.MeasureUIText(tr.StudyClearDone, 8.8*s, fwMedium) + 12*s
	if clrW < 64*s {
		clrW = 64 * s
	}
	clrR := rectF{X: addR.X - clrW - 6*s, Y: curY + 7*s, W: clrW, H: 20 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "study:task:cleardone", R: clrR})
	if f.hoverID == "study:task:cleardone" {
		c.FillRoundedRect(clrR.X, clrR.Y, clrR.W, clrR.H, 6*s, pal.hoverBg)
	}
	c.DrawUIText(tr.StudyClearDone, clrR.X, clrR.Y, clrR.W, clrR.H, 8.8*s, fwMedium, pal.muted, dtCenter)

	rowY := curY + 30*s
	if len(visTasks) == 0 {
		c.DrawUIText(tr.StudyNoTasks, padX+12*s, rowY+4*s, cardW-24*s, 20*s, 9.8*s, fwRegular, pal.faint, dtLeft)
	} else {
		for _, task := range visTasks {
			rh := 26 * s
			isActive := task.ID == sn.ActiveTaskID && !task.Done

			// Checkbox hit area
			chkSz := 16 * s
			chkR := rectF{X: padX + 12*s, Y: rowY + (rh-chkSz)/2, W: chkSz, H: chkSz}
			doneID := "study:task:done:" + task.ID
			f.hitAreas = append(f.hitAreas, hitArea{ID: doneID, R: chkR})

			// Delete "×" hit area
			delSz := 18 * s
			delR := rectF{X: padX + cardW - 10*s - delSz, Y: rowY + (rh-delSz)/2, W: delSz, H: delSz}
			delID := "study:task:del:" + task.ID
			f.hitAreas = append(f.hitAreas, hitArea{ID: delID, R: delR})

			// Row middle hit area to set active task
			actR := rectF{X: chkR.X + chkR.W + 4*s, Y: rowY, W: delR.X - (chkR.X + chkR.W + 8*s), H: rh}
			actID := "study:task:active:" + task.ID
			f.hitAreas = append(f.hitAreas, hitArea{ID: actID, R: actR})

			if isActive {
				c.FillRoundedRect(padX+6*s, rowY, cardW-12*s, rh, 7*s, rgbaCol(accent.R, accent.G, accent.B, 20))
			} else if f.hoverID == actID {
				c.FillRoundedRect(padX+6*s, rowY, cardW-12*s, rh, 7*s, pal.hoverBg)
			}

			// Draw checkbox
			if task.Done {
				c.FillRoundedRect(chkR.X, chkR.Y, chkR.W, chkR.H, 4.5*s, pal.success)
				c.DrawUIText("✓", chkR.X, chkR.Y-0.5*s, chkR.W, chkR.H, 10.0*s, fwBold, rgb(15, 18, 28), dtCenter)
			} else {
				bdr := pal.cardBorder
				if f.hoverID == doneID {
					bdr = accent
				}
				c.StrokeRoundedRect(chkR.X, chkR.Y, chkR.W, chkR.H, 4.5*s, 1.3*s, bdr)
			}

			// Pomodoro count badge ("2/3")
			est := task.PomodorosEst
			if est < 1 {
				est = 1
			}
			pomoTxt := fmt.Sprintf("%d/%d", task.PomodorosDone, est)
			pomoW := 32 * s
			pomoH := 16 * s
			pomoX := delR.X - pomoW - 4*s
			pomoY := rowY + (rh-pomoH)/2
			pomoBg := pal.chipBg
			pomoFg := pal.chipFg
			if isActive {
				pomoBg = rgbaCol(accent.R, accent.G, accent.B, 30)
				pomoFg = accent
			}
			c.FillRoundedRect(pomoX, pomoY, pomoW, pomoH, pomoH/2, pomoBg)
			c.DrawUIText(pomoTxt, pomoX, pomoY, pomoW, pomoH, 8.6*s, fwSemibold, pomoFg, dtCenter)

			// Task title
			titleCol := pal.fg
			if task.Done {
				titleCol = pal.faint
			}
			c.DrawUIText(task.Title, actR.X+2*s, rowY, pomoX-actR.X-6*s, rh, 10.0*s, fwMedium, titleCol, dtLeft)

			// Delete button
			delCol := pal.faint
			if f.hoverID == delID {
				c.FillRoundedRect(delR.X, delR.Y, delR.W, delR.H, 5*s, pal.hoverBg)
				delCol = pal.critical
			}
			c.DrawUIText("×", delR.X, delR.Y-0.5*s, delR.W, delR.H, 11.5*s, fwBold, delCol, dtCenter)

			rowY += 28 * s
		}
	}

	curY += tasksCardH + 10*s

	// ── Card 3: Daily Goal Progress & Last 7 Days Bar Chart (108px) ──
	progH := 108 * s
	c.FillElevatedCard(padX, curY, cardW, progH, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, pal.cardTopSheen, pal.borderWidth*s)

	c.DrawUIText(tr.StudyTodayGoal, padX+12*s, curY+10*s, cardW*0.44, 15*s, 10.4*s, fwSemibold, pal.fg, dtLeft)
	sessTxt := fmt.Sprintf(tr.StudySessionsFmt, sn.TodaySessions, sn.DailyGoal, sn.TodayFocusMin)
	c.DrawUIText(sessTxt, padX+cardW*0.44, curY+10*s, cardW*0.56-12*s, 15*s, 9.6*s, fwSemibold, accent, dtRight)

	// Horizontal daily goal bar
	barX := padX + 12*s
	barY := curY + 30*s
	barW := cardW - 24*s
	barH := 6 * s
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

	c.DrawUIText(tr.StudyLast7Days, barX, curY+42*s, barW, 13*s, 8.8*s, fwMedium, pal.muted, dtLeft)

	// 7-day bar chart via DrawMetricBars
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
	c.DrawMetricBars(barX, curY+58*s, barW, 40*s, bars, 0, maxMin, accent, slotCol, gridCol, true, s)

	// Keyboard focus ring
	if f.focusIdx >= 0 && f.focusIdx < len(f.hitAreas) {
		fr := f.hitAreas[f.focusIdx].R
		c.StrokeRoundedRect(fr.X-1*s, fr.Y-1*s, fr.W+2*s, fr.H+2*s, 8*s, 1.5*s, accent)
	}
}

func (f *StudyFlyout) handleClick(id string) bool {
	if f == nil || id == "" {
		return false
	}
	switch {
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
	case id == "study:task:addquick":
		if f.studyMgr != nil {
			presets := study.QuickPresetTasks()
			if len(presets) > 0 {
				idx := f.quickTaskIdx % len(presets)
				f.quickTaskIdx++
				f.studyMgr.AddQuickPresetTask(idx)
			}
		}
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

	case wmKeyDown:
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
			} else if wParam == vkSpace {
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

	case wmMouseMove:
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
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

	case wmLButtonUp:
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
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
