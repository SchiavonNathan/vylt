//go:build windows

package ui

import (
	"fmt"
	"syscall"
	"unsafe"

	"vylt/internal/config"
	"vylt/internal/hwmon"
	"vylt/internal/i18n"
)

const (
	hwTipWidthLog  float32 = 276
	hwTipHeightLog float32 = 126
	timerHwTipTick         = 36
)

// HardwareTooltip is a lightweight floating Nordic Bento sparkline preview shown above the
// taskbar HardwareWidget when hovering over CPU, RAM, GPU, VRAM, or SSD.
type HardwareTooltip struct {
	hwnd    uintptr
	cfg     *config.Store
	hwMgr   *hwmon.Manager
	scale   float32
	snap    hwmon.Snapshot
	metric  string // "cpu", "ram", "gpu", "vram", "ssd", or ""
	visible bool
}

var activeHwTooltip *HardwareTooltip

func newHardwareTooltip(hInstance uintptr, cfg *config.Store, hwMgr *hwmon.Manager) (*HardwareTooltip, error) {
	t := &HardwareTooltip{
		cfg:   cfg,
		hwMgr: hwMgr,
		scale: 1.0,
	}
	activeHwTooltip = t

	className, _ := syscall.UTF16PtrFromString("VyltHwTipWnd")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(hwTooltipWndProc),
		HInstance:     hInstance,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title, _ := syscall.UTF16PtrFromString("Vylt Hardware Tip")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExNoActivate,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 276, 126,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW hardware tooltip failed: %w", err)
	}
	t.hwnd = hwnd
	t.applyStyling()
	return t, nil
}

func (t *HardwareTooltip) applyStyling() {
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

func (t *HardwareTooltip) RefreshTheme() {
	if t == nil {
		return
	}
	t.applyStyling()
	if t.visible {
		procInvalidateRect.Call(t.hwnd, 0, 0)
	}
}

func (t *HardwareTooltip) IsVisible() bool {
	return t != nil && t.visible
}

func (t *HardwareTooltip) Hide() {
	if t == nil || !t.visible {
		return
	}
	t.visible = false
	if t.hwnd != 0 {
		procKillTimer.Call(t.hwnd, timerHwTipTick)
		procShowWindow.Call(t.hwnd, swHide)
	}
}

func (t *HardwareTooltip) Show(sn hwmon.Snapshot, metric string, anchorCenterX, anchorTopY int32, monH uintptr, scale float32) {
	if t == nil || t.hwnd == 0 || !sn.HasAnyData() {
		return
	}
	if scale <= 0 {
		scale = 1.0
	}
	t.scale = scale
	t.snap = sn
	if metric == "" {
		metric = "cpu"
	}
	t.metric = metric
	t.applyStyling()

	w := int32(hwTipWidthLog * scale)
	h := int32(hwTipHeightLog * scale)
	wa := workAreaForMonitor(monH)
	edge := inferAnchorEdge(wa, anchorCenterX, anchorTopY)
	x, y := computeAnchoredPopupPos(wa, w, h, anchorCenterX, anchorTopY, edge, int32(10*scale), int32(8*scale))

	procSetWindowPos.Call(t.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoActivate|swpShowWindow)
	t.visible = true
	procSetTimer.Call(t.hwnd, timerHwTipTick, 1000, 0)
	procInvalidateRect.Call(t.hwnd, 0, 0)
	procUpdateWindow.Call(t.hwnd)
}

func (t *HardwareTooltip) render(hdc uintptr, w, h int) {
	c := newCanvas(hdc, w, h)
	if c == nil {
		return
	}
	defer c.Close()

	s := t.scale
	if s <= 0 {
		s = 1.0
	}
	cw := float32(w)
	ch := float32(h)
	light := isEffectiveAppsLightTheme(t.cfg)
	pal := flyoutPaletteForTheme(effectiveThemePref(t.cfg), light, false)
	tr := i18n.T()

	c.FillAmbientBackdrop(pal, nil, nil)
	c.StrokeRoundedRect(0.5, 0.5, cw-1, ch-1, 10*s, 1*s, pal.cardBorder)

	sn := t.snap
	padX := 12 * s
	padY := 10 * s

	var title, subtitle, bigVal, tempBadge string
	var tempCol rgba
	var series []float64
	minV, maxV := 0.0, 100.0
	lineCol := pal.accent

	switch t.metric {
	case "ram":
		title = "RAM"
		subtitle = fmt.Sprintf("%.1f / %.1f GB", sn.RAMUsedGB, sn.RAMTotalGB)
		bigVal = fmt.Sprintf("%d%%", hwmon.RoundPct(sn.RAMPct))
		lineCol = hwUsageBarColor(sn.RAMPct, pal)
		for _, pt := range sn.History {
			series = append(series, pt.RAMPct)
		}
	case "gpu":
		title = "GPU"
		if sn.GPUName != "" {
			subtitle = sn.GPUName
		}
		if sn.GPUPowerW > 0 {
			if subtitle != "" {
				subtitle = fmt.Sprintf("%.0f W · %s", sn.GPUPowerW, subtitle)
			} else {
				subtitle = fmt.Sprintf("%.0f W", sn.GPUPowerW)
			}
		}
		if sn.HasGPU {
			bigVal = fmt.Sprintf("%d%%", hwmon.RoundPct(sn.GPUPct))
			lineCol = hwUsageBarColor(sn.GPUPct, pal)
		}
		if sn.HasGPUTemp {
			tempBadge = fmt.Sprintf("%d°C", hwmon.RoundTemp(sn.GPUTempC))
			tempCol = hwThermalColor(hwmon.ClassifyCPUGPUTemp(sn.GPUTempC), pal.fg, light)
		}
		for _, pt := range sn.History {
			series = append(series, pt.GPUPct)
		}
	case "vram":
		title = "VRAM"
		subtitle = fmt.Sprintf("%.1f / %.1f GB", sn.VRAMUsedGB, sn.VRAMTotalGB)
		bigVal = fmt.Sprintf("%d%%", hwmon.RoundPct(sn.VRAMPct))
		lineCol = hwUsageBarColor(sn.VRAMPct, pal)
		for _, pt := range sn.History {
			series = append(series, pt.VRAMPct)
		}
	case "ssd":
		title = "SSD"
		subtitle = sn.SSDName
		if subtitle == "" {
			subtitle = tr.HwStorageTitle
		}
		if sn.HasSSDTemp {
			bigVal = fmt.Sprintf("%d°C", hwmon.RoundTemp(sn.SSDTempC))
			lvl := hwmon.ClassifySSDTemp(sn.SSDTempC)
			lineCol = hwThermalColor(lvl, pal.accent, light)
			tempCol = hwThermalColor(lvl, pal.fg, light)
		}
		minV, maxV = 20.0, 85.0
		for _, pt := range sn.History {
			if pt.SSDTempC > 0 {
				series = append(series, pt.SSDTempC)
			}
		}
	default: // "cpu"
		title = "CPU"
		if sn.CPUClockMHz > 0 {
			subtitle = fmt.Sprintf("%d MHz · %s", sn.CPUClockMHz, sn.CPUName)
		} else {
			subtitle = sn.CPUName
		}
		bigVal = fmt.Sprintf("%d%%", hwmon.RoundPct(sn.CPUPct))
		lineCol = hwUsageBarColor(sn.CPUPct, pal)
		if sn.HasCPUTemp {
			tempBadge = fmt.Sprintf("%d°C", hwmon.RoundTemp(sn.CPUTempC))
			tempCol = hwThermalColor(hwmon.ClassifyCPUGPUTemp(sn.CPUTempC), pal.fg, light)
		}
		for _, pt := range sn.History {
			series = append(series, pt.CPUPct)
		}
	}

	// Icon box (matching Battery & Media tooltips)
	icBox := 28 * s
	c.FillRoundedRect(padX, padY, icBox, icBox, 8*s, pal.iconBoxBg)
	icPad := 6 * s
	icSz := icBox - icPad*2
	switch t.metric {
	case "ram":
		c.DrawRAMIcon(padX+icPad, padY+icPad, icSz, pal.fg)
	case "gpu", "vram":
		c.DrawGPUIcon(padX+icPad, padY+icPad, icSz, pal.fg)
	case "ssd":
		c.DrawSSDIcon(padX+icPad, padY+icPad, icSz, pal.fg)
	default:
		c.DrawCPUIcon(padX+icPad, padY+icPad, icSz, pal.fg)
	}

	// Right-aligned live value + optional temp badge
	rightW := 96 * s
	textX := padX + icBox + 8*s
	textW := cw - textX - rightW - padX
	if textW < 40*s {
		textW = 40 * s
	}

	c.DrawUIText(title, textX, padY-1*s, textW, 15*s, 11.5*s, fwBold, pal.fg, dtLeft)
	c.DrawUIText(subtitle, textX, padY+14*s, cw-textX-padX, 13*s, 9.4*s, fwRegular, pal.muted, dtLeft)

	valX := cw - padX - rightW
	if tempBadge != "" {
		// Show both % and °C cleanly
		c.DrawUIText(bigVal, valX, padY-1*s, 44*s, 16*s, 12.2*s, fwBold, pal.fg, dtRight)
		c.DrawUIText(tempBadge, valX+48*s, padY-1*s, 48*s, 16*s, 12.2*s, fwBold, tempCol, dtRight)
	} else {
		valCol := pal.fg
		if t.metric == "ssd" && tempCol.A > 0 {
			valCol = tempCol
		}
		c.DrawUIText(bigVal, valX, padY-1*s, rightW, 16*s, 12.5*s, fwBold, valCol, dtRight)
	}

	// Unified Apple-style vertical bar chart inside translucent container
	graphY := padY + icBox + 10*s
	graphH := ch - graphY - 10*s
	graphW := cw - padX*2
	c.FillRoundedRect(padX, graphY, graphW, graphH, 10*s, pal.cardBg)
	c.StrokeRoundedRect(padX, graphY, graphW, graphH, 10*s, 1*s, pal.cardBorder)

	slotCol := rgbaCol(pal.fg.R, pal.fg.G, pal.fg.B, 13)
	gridCol := rgbaCol(pal.fg.R, pal.fg.G, pal.fg.B, 14)
	c.DrawMetricBars(padX+9*s, graphY+8*s, graphW-18*s, graphH-23*s, resampleFloatBars(series, 22), minV, maxV, lineCol, slotCol, gridCol, true, s)

	// Bottom axis caption
	spanSec := len(series) * 2
	if t.cfg != nil && t.cfg.Get().HardwarePollSec > 0 {
		spanSec = len(series) * t.cfg.Get().HardwarePollSec
	}
	spanTxt := tr.SparklineLive
	if spanSec >= 60 {
		spanTxt = fmt.Sprintf(tr.HwHistorySpanFmt, fmt.Sprintf("%dm", spanSec/60))
	} else if spanSec > 4 {
		spanTxt = fmt.Sprintf(tr.HwHistorySpanFmt, fmt.Sprintf("%ds", spanSec))
	}
	c.DrawUIText(spanTxt, padX+8*s, graphY+graphH-14*s, graphW/2, 12*s, 8.6*s, fwMedium, pal.faint, dtLeft)
	maxLbl := "100%"
	if t.metric == "ssd" {
		maxLbl = "85°C"
	}
	c.DrawUIText(maxLbl, padX+graphW/2, graphY+graphH-14*s, graphW/2-8*s, 12*s, 8.6*s, fwMedium, pal.faint, dtRight)

	c.BlitTo(hdc)
}

func hwTooltipWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	t := activeHwTooltip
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
		if wParam == timerHwTipTick && t != nil && t.visible {
			if t.hwMgr != nil {
				t.snap = t.hwMgr.Snapshot()
			}
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}
