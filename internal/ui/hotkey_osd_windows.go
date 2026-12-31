//go:build windows

package ui

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/battery"
	"vylt/internal/config"
)

const (
	wsExTransparent    = 0x00000020
	swShowNoActivate   = 4
	timerHotkeyOSD     = 71
	timerHotkeyOSDAnim = 72
	hotkeyOSDHoldMs    = 1750
	hotkeyOSDAnimMs    = 16
	hotkeyOSDEnterDur  = 180 * time.Millisecond
	hotkeyOSDExitDur   = 150 * time.Millisecond
)

type osdIconKind uint8

const (
	osdIconMicActive osdIconKind = iota
	osdIconMicMuted
	osdIconOutput
	osdIconInput
	osdIconPomodoro
	osdIconBreak
	osdIconStudyDND
	osdIconGitHub
)

type osdAnimPhase uint8

const (
	osdPhaseHidden osdAnimPhase = iota
	osdPhaseEntering
	osdPhaseHolding
	osdPhaseExiting
)

// HotkeyOSD displays a lightweight, click-through, non-activating floating pill that emerges
// smoothly above the matching taskbar widget whenever a hotkey or quick action fires.
type HotkeyOSD struct {
	hwnd      uintptr
	hInstance uintptr
	cfg       *config.Store

	kind     osdIconKind
	devType  battery.DeviceType
	title    string
	subtitle string
	badgeTxt string
	scale    float32

	targetX int32
	targetY int32
	curW    int32
	curH    int32

	animPhase osdAnimPhase
	animStart time.Time
}

var activeHotkeyOSD *HotkeyOSD

func newHotkeyOSD(hInstance uintptr, cfg *config.Store) (*HotkeyOSD, error) {
	o := &HotkeyOSD{
		hInstance: hInstance,
		cfg:       cfg,
		scale:     1.0,
	}
	activeHotkeyOSD = o

	className, _ := syscall.UTF16PtrFromString("VyltHotkeyOSDWnd")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(hotkeyOSDWndProc),
		HInstance:     hInstance,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title, _ := syscall.UTF16PtrFromString("Vylt OSD")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExNoActivate|wsExLayered|wsExTransparent,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 220, 48,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW hotkey OSD failed: %w", err)
	}
	o.hwnd = hwnd
	return o, nil
}

func (o *HotkeyOSD) Hide() {
	if o == nil || o.hwnd == 0 {
		return
	}
	procKillTimer.Call(o.hwnd, timerHotkeyOSD)
	procKillTimer.Call(o.hwnd, timerHotkeyOSDAnim)
	o.animPhase = osdPhaseHidden
	if isWinVisible(o.hwnd) {
		procShowWindow.Call(o.hwnd, swHide)
	}
}

func (o *HotkeyOSD) resolveWidgetAnchor() (rect, uintptr, bool) {
	if activeApp == nil {
		return rect{}, 0, false
	}
	tryHwnd := func(hwnd uintptr) (rect, uintptr, bool) {
		if hwnd == 0 || !isWinVisible(hwnd) {
			return rect{}, 0, false
		}
		var r rect
		if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok != 0 && r.Right > r.Left && r.Bottom > r.Top {
			return r, hwnd, true
		}
		return rect{}, 0, false
	}

	var candidates []uintptr
	switch o.kind {
	case osdIconPomodoro, osdIconBreak, osdIconStudyDND:
		if activeApp.studyWidget != nil {
			candidates = append(candidates, activeApp.studyWidget.hwnd)
		}
	case osdIconGitHub:
		if activeApp.ghWidget != nil {
			candidates = append(candidates, activeApp.ghWidget.hwnd)
		}
		if activeApp.studyWidget != nil {
			candidates = append(candidates, activeApp.studyWidget.hwnd)
		}
	case osdIconMicActive, osdIconMicMuted, osdIconOutput, osdIconInput:
		if activeApp.mediaWidget != nil {
			candidates = append(candidates, activeApp.mediaWidget.hwnd)
		}
	}
	if activeApp.widget != nil {
		candidates = append(candidates, activeApp.widget.hwnd)
	}
	if activeApp.studyWidget != nil {
		candidates = append(candidates, activeApp.studyWidget.hwnd)
	}
	if activeApp.mediaWidget != nil {
		candidates = append(candidates, activeApp.mediaWidget.hwnd)
	}
	if activeApp.hwWidget != nil {
		candidates = append(candidates, activeApp.hwWidget.hwnd)
	}

	for _, h := range candidates {
		if r, ah, ok := tryHwnd(h); ok {
			return r, ah, true
		}
	}
	return rect{}, 0, false
}

func (o *HotkeyOSD) computeTargetPos(w, h int32, s float32) (int32, int32) {
	var wa rect
	procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	if wa.Right <= wa.Left {
		wa = rect{Left: 0, Top: 0, Right: 1920, Bottom: 1040}
	}

	pad := int32(10 * s)
	gap := int32(10 * s)
	if anchor, anchorHwnd, ok := o.resolveWidgetAnchor(); ok {
		if monH, _, _ := procMonitorFromWindow.Call(anchorHwnd, 2); monH != 0 {
			if mwa := workAreaForMonitor(monH); mwa.Right > mwa.Left {
				wa = mwa
			}
		}
		x := (anchor.Left + anchor.Right - w) / 2
		if x < wa.Left+pad {
			x = wa.Left + pad
		}
		if x+w > wa.Right-pad {
			x = wa.Right - w - pad
		}
		y := anchor.Top - h - gap
		if y > wa.Bottom-h-gap {
			y = wa.Bottom - h - gap
		}
		if y < wa.Top+pad {
			y = wa.Top + pad
		}
		return x, y
	}

	x := wa.Left + (wa.Right-wa.Left-w)/2
	y := wa.Bottom - h - int32(18*s)
	return x, y
}

func (o *HotkeyOSD) Show(kind osdIconKind, devType battery.DeviceType, title, subtitle, badgeTxt string) {
	if o == nil || o.hwnd == 0 {
		return
	}
	o.kind = kind
	o.devType = devType
	o.title = title
	o.subtitle = subtitle
	o.badgeTxt = badgeTxt

	s := dpiScaleForHwnd(o.hwnd)
	if _, anchorHwnd, ok := o.resolveWidgetAnchor(); ok {
		if ms := dpiScaleForHwnd(anchorHwnd); ms > 0 {
			s = ms
		}
	}
	if s <= 0 {
		s = 1.0
	}
	o.scale = s

	w, h := o.measureSize(s)
	o.curW = w
	o.curH = h
	o.targetX, o.targetY = o.computeTargetPos(w, h, s)

	o.animPhase = osdPhaseEntering
	o.animStart = time.Now()

	startY := o.targetY + int32(14*s)
	o.presentAt(o.targetX, startY, 24)
	procShowWindow.Call(o.hwnd, swShowNoActivate)
	procSetWindowPos.Call(o.hwnd, hwndTopmost, uintptr(o.targetX), uintptr(startY), uintptr(w), uintptr(h), swpNoActivate|swpShowWindow)

	procKillTimer.Call(o.hwnd, timerHotkeyOSD)
	procSetTimer.Call(o.hwnd, timerHotkeyOSDAnim, hotkeyOSDAnimMs, 0)
}

func (o *HotkeyOSD) presentAt(x, y int32, alpha uint8) {
	presentLayeredCanvasAlpha(o.hwnd, x, y, o.curW, o.curH, alpha, func(c *canvas) {
		o.render(c, isEffectiveAppsLightTheme(o.cfg))
	})
}

func (o *HotkeyOSD) stepAnim() {
	if o == nil || o.hwnd == 0 {
		return
	}
	now := time.Now()
	s := o.scale
	if s <= 0 {
		s = 1.0
	}

	switch o.animPhase {
	case osdPhaseEntering:
		p := float64(now.Sub(o.animStart)) / float64(hotkeyOSDEnterDur)
		if p >= 1.0 {
			o.animPhase = osdPhaseHolding
			procKillTimer.Call(o.hwnd, timerHotkeyOSDAnim)
			o.presentAt(o.targetX, o.targetY, 255)
			procSetWindowPos.Call(o.hwnd, hwndTopmost, uintptr(o.targetX), uintptr(o.targetY), uintptr(o.curW), uintptr(o.curH), swpNoActivate|swpShowWindow)
			procSetTimer.Call(o.hwnd, timerHotkeyOSD, hotkeyOSDHoldMs, 0)
			return
		}
		// Smooth cubic ease-out: rises out of the widget
		inv := 1.0 - p
		ease := 1.0 - inv*inv*inv
		y := o.targetY + int32((1.0-ease)*14.0*float64(s))
		alpha := uint8(ease * 255.0)
		if alpha < 16 {
			alpha = 16
		}
		o.presentAt(o.targetX, y, alpha)

	case osdPhaseExiting:
		p := float64(now.Sub(o.animStart)) / float64(hotkeyOSDExitDur)
		if p >= 1.0 {
			o.Hide()
			return
		}
		// Smooth quadratic ease-in: slides gently back toward the widget
		ease := p * p
		y := o.targetY + int32(ease*12.0*float64(s))
		alpha := uint8((1.0 - ease) * 255.0)
		o.presentAt(o.targetX, y, alpha)

	default:
		procKillTimer.Call(o.hwnd, timerHotkeyOSDAnim)
	}
}

func (o *HotkeyOSD) measureSize(s float32) (int32, int32) {
	tmp := newCanvas(0, 4, 4)
	titleW := float32(len([]rune(o.title))) * 7.2 * s
	subW := float32(len([]rune(o.subtitle))) * 6.0 * s
	badgeW := float32(0)
	if tmp != nil {
		titleW = tmp.MeasureUIText(o.title, 12.2*s, fwSemibold)
		if o.subtitle != "" {
			subW = tmp.MeasureUIText(o.subtitle, 10.0*s, fwRegular)
		}
		if o.badgeTxt != "" {
			badgeW = tmp.MeasureUIText(o.badgeTxt, 10.5*s, fwBold) + 22*s
		}
		tmp.Close()
	}
	txtW := titleW
	if subW > txtW {
		txtW = subW
	}
	if txtW < 96*s {
		txtW = 96 * s
	}
	if txtW > 220*s {
		txtW = 220 * s
	}
	totalW := 14*s + 30*s + 10*s + txtW + 16*s
	if badgeW > 0 {
		totalW += badgeW + 8*s
	}
	h := float32(46) * s
	if o.subtitle != "" {
		h = 52 * s
	}
	return int32(totalW + 2), int32(h + 2)
}

func (o *HotkeyOSD) render(c *canvas, lightTheme bool) {
	s := o.scale
	if s <= 0 {
		s = 1.0
	}
	w := float32(c.w)
	h := float32(c.h)
	pal := flyoutPaletteForTheme(effectiveThemePref(o.cfg), lightTheme, false)

	r := h / 2
	bg := rgbaCol(pal.bg.R, pal.bg.G, pal.bg.B, 244)
	bdr := pal.cardBorder
	icAccent := pal.accent
	switch o.kind {
	case osdIconMicMuted:
		icAccent = pal.critical
		bdr = rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 130)
	case osdIconMicActive:
		icAccent = pal.success
		bdr = rgbaCol(pal.success.R, pal.success.G, pal.success.B, 115)
	case osdIconPomodoro:
		icAccent = rgb(129, 140, 248)
		if lightTheme {
			icAccent = rgb(99, 102, 241)
		}
		bdr = rgbaCol(icAccent.R, icAccent.G, icAccent.B, 125)
	case osdIconBreak:
		icAccent = rgb(52, 211, 153)
		if lightTheme {
			icAccent = rgb(16, 185, 129)
		}
		bdr = rgbaCol(icAccent.R, icAccent.G, icAccent.B, 125)
	case osdIconStudyDND:
		icAccent = rgb(167, 139, 250)
		if lightTheme {
			icAccent = rgb(124, 58, 237)
		}
		bdr = rgbaCol(icAccent.R, icAccent.G, icAccent.B, 125)
	case osdIconGitHub:
		icAccent = rgb(52, 211, 153)
		if lightTheme {
			icAccent = rgb(16, 185, 129)
		}
		bdr = rgbaCol(icAccent.R, icAccent.G, icAccent.B, 125)
	}

	c.FillRoundedRect(1, 1, w-2, h-2, r, bg)
	c.StrokeRoundedRect(1, 1, w-2, h-2, r, 1.1*s, bdr)

	// Left icon badge
	icBox := 30 * s
	icX := 12 * s
	icY := (h - icBox) / 2
	c.FillCircle(icX+icBox/2, icY+icBox/2, icBox/2, rgbaCol(icAccent.R, icAccent.G, icAccent.B, 36))
	icSz := 16 * s
	switch o.kind {
	case osdIconMicMuted:
		c.DrawMediaMicIcon(icX+(icBox-icSz)/2, icY+(icBox-icSz)/2, icSz, true, icAccent)
	case osdIconMicActive, osdIconInput:
		c.DrawMediaMicIcon(icX+(icBox-icSz)/2, icY+(icBox-icSz)/2, icSz, false, icAccent)
	case osdIconPomodoro:
		cx := icX + icBox/2
		cy := icY + icBox/2
		c.DrawCircularProgressRing(cx, cy, icSz*0.42, 1.9*s, 0.72, rgbaCol(icAccent.R, icAccent.G, icAccent.B, 65), icAccent)
		c.DrawLine(cx, cy, cx, cy-icSz*0.24, 1.5*s, icAccent)
		c.DrawLine(cx, cy, cx+icSz*0.18, cy+icSz*0.10, 1.5*s, icAccent)
	case osdIconBreak:
		cx := icX + icBox/2
		cy := icY + icBox/2
		c.DrawCircularProgressRing(cx, cy, icSz*0.42, 1.9*s, 1.0, rgbaCol(icAccent.R, icAccent.G, icAccent.B, 60), icAccent)
		c.DrawLine(cx-icSz*0.18, cy+icSz*0.02, cx-icSz*0.04, cy+icSz*0.16, 1.6*s, icAccent)
		c.DrawLine(cx-icSz*0.04, cy+icSz*0.16, cx+icSz*0.20, cy-icSz*0.14, 1.6*s, icAccent)
	case osdIconStudyDND:
		cx := icX + icBox/2
		cy := icY + icBox/2
		mr := icSz * 0.40
		c.FillCircle(cx, cy, mr, icAccent)
		badgeTint := blendRGB(bg, icAccent, 0.14)
		c.FillCircle(cx+mr*0.42, cy-mr*0.24, mr*0.76, badgeTint)
	case osdIconGitHub:
		c.DrawGitBranchIcon(icX+(icBox-icSz)/2, icY+(icBox-icSz)/2, icSz, icAccent)
	default:
		dt := o.devType
		if dt == "" {
			dt = battery.TypeSpeaker
		}
		c.DrawDeviceIcon(dt, icX+(icBox-icSz)/2, icY+(icBox-icSz)/2, icSz, icAccent)
	}

	// Optional right badge (uses DrawTextAlphaOpticalY so premultiplied alpha stays crisp on WS_EX_LAYERED!)
	rightLimit := w - 16*s
	if o.badgeTxt != "" {
		bw := c.MeasureUIText(o.badgeTxt, 10.5*s, fwBold) + 18*s
		bh := 22 * s
		bx := rightLimit - bw
		by := (h - bh) / 2
		c.FillRoundedRect(bx, by, bw, bh, bh/2, rgbaCol(icAccent.R, icAccent.G, icAccent.B, 34))
		bFont, bW := resolveUIFont(fwBold)
		c.DrawTextAlphaOpticalY(bFont, o.badgeTxt, bx, by, bw, bh, 10.5*s, bW, icAccent, dtCenter)
		rightLimit = bx - 8*s
	}

	txtX := icX + icBox + 10*s
	txtW := rightLimit - txtX
	tFont, tW := resolveUIFont(fwSemibold)
	if o.subtitle != "" {
		sFont, sW := resolveUIFont(fwRegular)
		c.DrawTextAlphaOpticalY(tFont, o.title, txtX, 8*s, txtW, 19*s, 12.2*s, tW, pal.fg, dtLeft)
		c.DrawTextAlphaOpticalY(sFont, o.subtitle, txtX, 27*s, txtW, 16*s, 10.0*s, sW, pal.muted, dtLeft)
	} else {
		c.DrawTextAlphaOpticalY(tFont, o.title, txtX, 0, txtW, h, 12.2*s, tW, pal.fg, dtLeft)
	}
}

func hotkeyOSDWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	o := activeHotkeyOSD
	if o != nil && msg == wmTimer {
		switch wParam {
		case timerHotkeyOSD:
			procKillTimer.Call(hwnd, timerHotkeyOSD)
			o.animPhase = osdPhaseExiting
			o.animStart = time.Now()
			procSetTimer.Call(hwnd, timerHotkeyOSDAnim, hotkeyOSDAnimMs, 0)
			return 0
		case timerHotkeyOSDAnim:
			o.stepAnim()
			return 0
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
