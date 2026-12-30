//go:build windows

package ui

import (
	"fmt"
	"syscall"
	"unsafe"

	"vylt/internal/battery"
	"vylt/internal/config"
)

const (
	wsExTransparent  = 0x00000020
	swShowNoActivate = 4
	timerHotkeyOSD   = 71
	hotkeyOSDHoldMs  = 1550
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
)

// HotkeyOSD displays a lightweight, click-through, non-activating floating pill near the bottom
// of the primary monitor whenever a global Vylt hotkey toggles mic mute or switches audio devices.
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
	if isWinVisible(o.hwnd) {
		procShowWindow.Call(o.hwnd, swHide)
	}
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
	if s <= 0 {
		s = 1.0
	}
	o.scale = s

	var wa rect
	procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	if wa.Right <= wa.Left {
		wa = rect{Left: 0, Top: 0, Right: 1920, Bottom: 1040}
	}

	w, h := o.measureSize(s)
	x := wa.Left + (wa.Right-wa.Left-w)/2
	y := wa.Bottom - h - int32(28*s)

	presentLayeredCanvas(o.hwnd, x, y, w, h, func(c *canvas) {
		o.render(c, isEffectiveAppsLightTheme(o.cfg))
	})
	procShowWindow.Call(o.hwnd, swShowNoActivate)
	procSetWindowPos.Call(o.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoActivate|swpShowWindow)
	procSetTimer.Call(o.hwnd, timerHotkeyOSD, hotkeyOSDHoldMs, 0)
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
	bg := rgbaCol(pal.bg.R, pal.bg.G, pal.bg.B, 242)
	bdr := pal.cardBorder
	icAccent := pal.accent
	switch o.kind {
	case osdIconMicMuted:
		icAccent = pal.critical
		bdr = rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 115)
	case osdIconMicActive:
		icAccent = pal.success
		bdr = rgbaCol(pal.success.R, pal.success.G, pal.success.B, 95)
	case osdIconPomodoro:
		icAccent = rgb(129, 140, 248)
		if lightTheme {
			icAccent = rgb(99, 102, 241)
		}
		bdr = rgbaCol(icAccent.R, icAccent.G, icAccent.B, 110)
	case osdIconBreak:
		icAccent = rgb(52, 211, 153)
		if lightTheme {
			icAccent = rgb(16, 185, 129)
		}
		bdr = rgbaCol(icAccent.R, icAccent.G, icAccent.B, 110)
	case osdIconStudyDND:
		icAccent = rgb(167, 139, 250)
		if lightTheme {
			icAccent = rgb(124, 58, 237)
		}
		bdr = rgbaCol(icAccent.R, icAccent.G, icAccent.B, 110)
	}

	c.FillRoundedRect(1, 1, w-2, h-2, r, bg)
	c.StrokeRoundedRect(1, 1, w-2, h-2, r, 1.1*s, bdr)

	// Left icon badge
	icBox := 30 * s
	icX := 12 * s
	icY := (h - icBox) / 2
	c.FillCircle(icX+icBox/2, icY+icBox/2, icBox/2, rgbaCol(icAccent.R, icAccent.G, icAccent.B, 34))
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
	default:
		dt := o.devType
		if dt == "" {
			dt = battery.TypeSpeaker
		}
		c.DrawDeviceIcon(dt, icX+(icBox-icSz)/2, icY+(icBox-icSz)/2, icSz, icAccent)
	}

	// Optional right battery badge
	rightLimit := w - 16*s
	if o.badgeTxt != "" {
		bw := c.MeasureUIText(o.badgeTxt, 10.5*s, fwBold) + 16*s
		bh := 22 * s
		bx := rightLimit - bw
		by := (h - bh) / 2
		c.FillRoundedRect(bx, by, bw, bh, bh/2, rgbaCol(pal.accent.R, pal.accent.G, pal.accent.B, 32))
		c.DrawUIText(o.badgeTxt, bx, by, bw, bh, 10.5*s, fwBold, pal.accent, dtCenter)
		rightLimit = bx - 8*s
	}

	txtX := icX + icBox + 10*s
	txtW := rightLimit - txtX
	if o.subtitle != "" {
		c.DrawUIText(o.title, txtX, 9*s, txtW, 18*s, 12.2*s, fwSemibold, pal.fg, dtLeft)
		c.DrawUIText(o.subtitle, txtX, 27*s, txtW, 15*s, 10.0*s, fwRegular, pal.muted, dtLeft)
	} else {
		c.DrawUIText(o.title, txtX, 0, txtW, h, 12.2*s, fwSemibold, pal.fg, dtLeft)
	}
}

func hotkeyOSDWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	o := activeHotkeyOSD
	if o != nil && msg == wmTimer && wParam == timerHotkeyOSD {
		o.Hide()
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
