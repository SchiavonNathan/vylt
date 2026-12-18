//go:build windows

package ui

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/media"
)

const (
	mediaTipWidthLog      float32 = 304
	mediaTipHeightLog     float32 = 60
	timerMediaTooltipTick         = 26
)

// MediaTooltip is a lightweight floating Nordic Bento preview shown above the taskbar media widget on hover.
type MediaTooltip struct {
	hwnd     uintptr
	cfg      *config.Store
	mediaMgr *media.Manager
	battMgr  *battery.Manager
	scale    float32
	snap     media.Snapshot
	visible  bool
}

var activeMediaTooltip *MediaTooltip

func newMediaTooltip(hInstance uintptr, cfg *config.Store, mediaMgr *media.Manager, battMgr *battery.Manager) (*MediaTooltip, error) {
	t := &MediaTooltip{
		cfg:      cfg,
		mediaMgr: mediaMgr,
		battMgr:  battMgr,
		scale:    1.0,
	}
	activeMediaTooltip = t

	className, _ := syscall.UTF16PtrFromString("VyltMediaTipWnd")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(mediaTooltipWndProc),
		HInstance:     hInstance,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title, _ := syscall.UTF16PtrFromString("Vylt Media Tip")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExNoActivate,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 304, 60,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW media tooltip failed: %w", err)
	}
	t.hwnd = hwnd
	t.applyStyling()
	return t, nil
}

func (t *MediaTooltip) applyStyling() {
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

func (t *MediaTooltip) RefreshTheme() {
	if t == nil {
		return
	}
	t.applyStyling()
	if t.visible {
		procInvalidateRect.Call(t.hwnd, 0, 0)
	}
}

func (t *MediaTooltip) IsVisible() bool {
	return t != nil && t.visible
}

func (t *MediaTooltip) Hide() {
	if t == nil || !t.visible {
		return
	}
	t.visible = false
	if t.hwnd != 0 {
		procKillTimer.Call(t.hwnd, timerMediaTooltipTick)
		procShowWindow.Call(t.hwnd, swHide)
	}
}

func (t *MediaTooltip) Show(sn media.Snapshot, anchorCenterX, anchorTopY int32, monH uintptr, scale float32) {
	if t == nil || t.hwnd == 0 || !sn.HasMedia() {
		return
	}
	if scale <= 0 {
		scale = 1.0
	}
	t.scale = scale
	t.snap = sn
	t.applyStyling()

	w := int32(mediaTipWidthLog * scale)
	h := int32(mediaTipHeightLog * scale)
	gap := int32(8 * scale)

	var wa rect
	gotWA := false
	if monH != 0 {
		var mi monitorInfo
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		if ok, _, _ := procGetMonitorInfoW.Call(monH, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			wa = mi.RcWork
			gotWA = true
		}
	}
	if !gotWA {
		procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	}

	margin := int32(8 * scale)
	edge := inferAnchorEdge(wa, anchorCenterX, anchorTopY)
	x, y := computeAnchoredPopupPos(wa, w, h, anchorCenterX, anchorTopY, edge, gap, margin)

	t.visible = true
	procSetWindowPos.Call(t.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoActivate|swpShowWindow)
	procInvalidateRect.Call(t.hwnd, 0, 0)
	procUpdateWindow.Call(t.hwnd)
	procSetTimer.Call(t.hwnd, timerMediaTooltipTick, 350, 0)
}

func (t *MediaTooltip) renderToCanvas(c *canvas, sn media.Snapshot, lightTheme bool) {
	s := t.scale
	if s <= 0 {
		s = 1.0
	}
	w := float32(c.w)
	h := float32(c.h)
	pal := flyoutPaletteForTheme(effectiveThemePref(t.cfg), lightTheme, false)

	accent := pal.accent
	hasAlbum := false
	if sn.Active != nil && sn.Active.Thumb != nil {
		if rawCol, ok := ExtractAlbumAccentCached(sn.Active.ThumbKey, sn.Active.Thumb); ok {
			accent, _ = tuneAlbumAccent(rawCol, pal.light)
			hasAlbum = true
		}
	}
	if hasAlbum {
		c.FillAmbientBackdrop(pal, &accent, nil)
	} else {
		c.FillAmbientBackdrop(pal, nil, nil)
	}
	bdrR := 10 * s
	c.StrokeRoundedRect(0.5, 0.5, w-1, h-1, bdrR, 1*s, pal.cardBorder)

	if sn.Active == nil {
		return
	}
	padX := 11 * s
	covSz := 34 * s
	covY := 9 * s
	vinylMode := t.cfg != nil && t.cfg.Get().MediaVinylMode
	if vinylMode {
		var ang float64
		if activeMediaWidget != nil {
			ang = activeMediaWidget.vinyl.angleRad
		}
		vcx := padX + covSz/2
		vcy := covY + covSz/2
		c.DrawCircularProgressRing(vcx, vcy, covSz/2-0.7*s, 1.8*s, sn.Active.Progress(time.Now()), pal.track, accent)
		c.DrawVinylAlbumArt(sn.Active.Thumb, vcx, vcy, covSz/2-2.6*s, ang, accent, pal.light)
	} else if sn.Active.Thumb != nil {
		c.DrawRoundedNRGBA(sn.Active.Thumb, padX, covY, covSz, covSz, 7*s)
	} else {
		c.DrawFallbackAlbumArt(padX, covY, covSz, 7*s, accent)
	}

	now := time.Now()
	timeStr := media.FormatDuration(sn.Active.LivePosition(now))
	timeW := 42 * s
	timeX := w - padX - timeW
	c.DrawUIText(timeStr, timeX, covY+8*s, timeW, 18*s, 11*s, fwSemibold, accent, dtRight)

	textX := padX + covSz + 9*s
	textW := timeX - textX - 6*s
	title := strings.TrimSpace(sn.Active.Title)
	if title == "" {
		title = sn.Active.AppName
	}

	parts := []string{}
	if sn.Active.Artist != "" {
		parts = append(parts, sn.Active.Artist)
	}
	if sn.Active.AppName != "" {
		parts = append(parts, sn.Active.AppName)
	}
	if sn.OutputName != "" {
		outShort := media.ShortOutputName(sn.OutputName)
		if t.battMgr != nil {
			devs, _ := t.battMgr.Snapshot()
			if dev, ok := media.MatchBatteryDevice(sn.OutputName, devs); ok {
				outShort = fmt.Sprintf("%s (%d%%)", outShort, dev.EffectiveLevel())
			}
		}
		if outShort != "" {
			parts = append(parts, outShort)
		}
	}
	sub := strings.Join(parts, " · ")

	c.DrawUIText(title, textX, covY+1*s, textW, 17*s, 12*s, fwSemibold, pal.fg, dtLeft)
	c.DrawUIText(sub, textX, covY+18*s, textW, 15*s, 10*s, fwRegular, pal.muted, dtLeft)

	// Bottom progress bar
	barY := h - 8.5*s
	barH := 3 * s
	barW := w - padX*2
	c.FillRoundedRect(padX, barY, barW, barH, barH/2, pal.track)
	prog := sn.Active.Progress(now)
	if prog > 0.005 {
		c.FillRoundedRect(padX, barY, barW*prog, barH, barH/2, accent)
	}
}

func mediaTooltipWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	t := activeMediaTooltip
	if t == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}
	switch msg {
	case wmEraseBkgnd:
		return 1
	case wmTimer:
		if wParam == timerMediaTooltipTick {
			if !t.visible {
				procKillTimer.Call(hwnd, timerMediaTooltipTick)
				return 0
			}
			if t.mediaMgr != nil {
				sn := t.mediaMgr.Snapshot()
				if !sn.HasMedia() {
					t.Hide()
					return 0
				}
				t.snap = sn
			}
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var rc rect
			procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			w := int(rc.Right - rc.Left)
			h := int(rc.Bottom - rc.Top)
			if w > 0 && h > 0 {
				c := newCanvas(hdc, w, h)
				if c != nil {
					t.renderToCanvas(c, t.snap, isEffectiveAppsLightTheme(t.cfg))
					c.BlitTo(hdc)
					c.Close()
				}
			}
			procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
