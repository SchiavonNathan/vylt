//go:build windows

package ui

import (
	"fmt"
	"syscall"
	"unsafe"

	"vylt/internal/config"
	"vylt/internal/i18n"
	"vylt/internal/study"
)

const (
	studyTipWidthLog  float32 = 256
	studyTipHeightLog float32 = 104
	timerStudyTipTick         = 52
)

// StudyTooltip is a lightweight floating Nordic Bento preview shown above the
// taskbar StudyWidget when hovering, displaying phase, remaining time, active task,
// daily progress, and study streak.
type StudyTooltip struct {
	hwnd     uintptr
	cfg      *config.Store
	studyMgr *study.Manager
	scale    float32
	snap     study.Snapshot
	visible  bool
}

func (t *StudyTooltip) desiredLogicalHeight(_ study.Snapshot) float32 {
	return studyTipHeightLog
}

var activeStudyTooltip *StudyTooltip

func newStudyTooltip(hInstance uintptr, cfg *config.Store, studyMgr *study.Manager) (*StudyTooltip, error) {
	t := &StudyTooltip{
		cfg:      cfg,
		studyMgr: studyMgr,
		scale:    1.0,
	}
	activeStudyTooltip = t

	className, _ := syscall.UTF16PtrFromString("VyltStudyTipWnd")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(studyTooltipWndProc),
		HInstance:     hInstance,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title, _ := syscall.UTF16PtrFromString("Vylt Study Tip")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExNoActivate,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 256, 104,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW study tooltip failed: %w", err)
	}
	t.hwnd = hwnd
	t.applyStyling()
	return t, nil
}

func (t *StudyTooltip) applyStyling() {
	if t == nil || t.hwnd == 0 {
		return
	}
	pal := flyoutPaletteForTheme(effectiveThemePref(t.cfg), isEffectiveAppsLightTheme(t.cfg), false)
	dark := pal.dwmDark
	procDwmSetWindowAttribute.Call(t.hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)
	round := int32(dwmwcpRoundSm)
	procDwmSetWindowAttribute.Call(t.hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&round)), 4)
	defBdr := uint32(dwmwaColorDefault)
	procDwmSetWindowAttribute.Call(t.hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&defBdr)), 4)
}

func (t *StudyTooltip) RefreshTheme() {
	if t == nil {
		return
	}
	t.applyStyling()
	if t.visible {
		procInvalidateRect.Call(t.hwnd, 0, 0)
	}
}

func (t *StudyTooltip) IsVisible() bool {
	return t != nil && t.visible
}

func (t *StudyTooltip) Hide() {
	if t == nil || !t.visible {
		return
	}
	t.visible = false
	if t.hwnd != 0 {
		procKillTimer.Call(t.hwnd, timerStudyTipTick)
		procShowWindow.Call(t.hwnd, swHide)
	}
}

func (t *StudyTooltip) Show(sn study.Snapshot, anchorCenterX, anchorTopY int32, monH uintptr, scale float32) {
	if t == nil || t.hwnd == 0 {
		return
	}
	if scale <= 0 {
		scale = 1.0
	}
	t.scale = scale
	t.snap = sn
	t.applyStyling()

	w := int32(studyTipWidthLog * scale)
	h := int32(t.desiredLogicalHeight(sn) * scale)
	wa := workAreaForMonitor(monH)
	edge := inferAnchorEdge(wa, anchorCenterX, anchorTopY)
	x, y := computeAnchoredPopupPos(wa, w, h, anchorCenterX, anchorTopY, edge, int32(10*scale), int32(8*scale))

	procSetWindowPos.Call(t.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoActivate|swpShowWindow)
	t.visible = true
	procSetTimer.Call(t.hwnd, timerStudyTipTick, 1000, 0)
	procInvalidateRect.Call(t.hwnd, 0, 0)
	procUpdateWindow.Call(t.hwnd)
}

func (t *StudyTooltip) render(hdc uintptr, w, h int) {
	c := newCanvas(hdc, w, h)
	if c == nil {
		return
	}
	defer c.Close()

	t.renderToCanvas(c, t.snap, isEffectiveAppsLightTheme(t.cfg))
	c.BlitTo(hdc)
}

func (t *StudyTooltip) renderToCanvas(c *canvas, sn study.Snapshot, light bool) {
	s := t.scale
	if s <= 0 {
		s = 1.0
	}
	cw := float32(c.w)
	ch := float32(c.h)
	pal := flyoutPaletteForTheme(effectiveThemePref(t.cfg), light, false)
	tr := i18n.T()

	c.FillAmbientBackdrop(pal, nil, nil)
	c.StrokeRoundedRect(0.5, 0.5, cw-1, ch-1, 10*s, 1*s, pal.cardBorder)

	accent := studyPhaseColor(sn, light)
	padX := 12 * s
	padY := 11 * s

	// Left progress ring badge
	ringBox := 32 * s
	c.FillRoundedRect(padX, padY, ringBox, ringBox, 9*s, pal.iconBoxBg)
	prog := float32(sn.Progress())
	if sn.Phase == study.PhaseIdle {
		prog = 0
	}
	c.DrawCircularProgressRing(padX+ringBox/2, padY+ringBox/2, 10*s, 2.2*s, prog, pal.track, accent)
	c.FillCircle(padX+ringBox/2, padY+ringBox/2, 2.8*s, accent)

	// Top row: Phase label + Big remaining timer
	textX := padX + ringBox + 10*s
	timeW := 58 * s
	phaseLbl := studyPhaseFullLabel(sn, tr)
	c.DrawUIText(phaseLbl, textX, padY-1*s, cw-textX-timeW-padX-4*s, 16*s, 11.4*s, fwBold, pal.fg, dtLeft)
	c.DrawUIText(sn.FormattedTime(), cw-padX-timeW, padY-1*s, timeW, 18*s, 13.5*s, fwBold, accent, dtRight)

	// Active task or DND status
	subTxt := tr.StudyTitle
	if sn.ActiveTaskTitle != "" {
		subTxt = sn.ActiveTaskTitle
	} else if sn.DNDActive {
		subTxt = tr.StudyDNDLabel + " · " + tr.StudyDNDDesc
	}
	c.DrawUIText(subTxt, textX, padY+16*s, cw-textX-padX, 14*s, 9.6*s, fwRegular, pal.muted, dtLeft)

	// Bottom summary card: Today's cycles + Streak pill
	barY := padY + ringBox + 10*s
	barH := ch - barY - 10*s
	if barH < 28*s {
		barH = 28 * s
	}
	c.FillRoundedRect(padX, barY, cw-padX*2, barH, 9*s, pal.cardBg)
	c.StrokeRoundedRect(padX, barY, cw-padX*2, barH, 9*s, 1*s, pal.cardBorder)

	sessionsTxt := fmt.Sprintf(tr.StudySessionsFmt, sn.TodaySessions, sn.DailyGoal, sn.TodayFocusMin)
	streakTxt := fmt.Sprintf(tr.StudyStreakFmt, sn.StreakDays)
	streakW := c.MeasureUIText(streakTxt, 9.2*s, fwSemibold) + 14*s
	if streakW < 58*s {
		streakW = 58 * s
	}
	c.DrawUIText(sessionsTxt, padX+9*s, barY, cw-padX*2-streakW-18*s, barH, 9.6*s, fwMedium, pal.fg, dtLeft)

	pillH := 18 * s
	pillX := cw - padX - 8*s - streakW
	pillY := barY + (barH-pillH)/2
	c.FillRoundedRect(pillX, pillY, streakW, pillH, pillH/2, rgbaCol(accent.R, accent.G, accent.B, 28))
	c.DrawUIText(streakTxt, pillX, pillY, streakW, pillH, 9.2*s, fwSemibold, accent, dtCenter)
}

func studyTooltipWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	t := activeStudyTooltip
	switch msg {
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if t != nil {
			var rc rect
			procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			if rc.Right > 0 && rc.Bottom > 0 {
				t.render(hdc, int(rc.Right), int(rc.Bottom))
			}
		}
		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0

	case wmEraseBkgnd:
		return 1

	case wmTimer:
		if wParam == timerStudyTipTick && t != nil && t.visible {
			if t.studyMgr != nil {
				t.snap = t.studyMgr.Snapshot()
			}
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}
