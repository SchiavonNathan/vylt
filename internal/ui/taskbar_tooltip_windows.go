//go:build windows

package ui

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/i18n"
)

const (
	tooltipHeightLog float32 = 50
	tooltipMinWLog   float32 = 176
	tooltipMaxWLog   float32 = 276
)

// TaskbarTooltip is a lightweight, non-activating Nordic Bento floating tooltip displayed
// directly above an individual device slot when hovering over the taskbar widget.
type TaskbarTooltip struct {
	hwnd    uintptr
	cfg     *config.Store
	scale   float32
	dev     battery.DeviceBattery
	visible bool
}

var activeTooltip *TaskbarTooltip

func newTaskbarTooltip(hInstance uintptr, cfg *config.Store) (*TaskbarTooltip, error) {
	t := &TaskbarTooltip{
		cfg:   cfg,
		scale: 1.0,
	}
	activeTooltip = t

	className, _ := syscall.UTF16PtrFromString("VyltTaskbarTipWnd")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(tooltipWndProc),
		HInstance:     hInstance,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title, _ := syscall.UTF16PtrFromString("Vylt Tip")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExNoActivate,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 200, 50,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW tooltip failed: %w", err)
	}
	t.hwnd = hwnd
	t.applyStyling()
	return t, nil
}

func (t *TaskbarTooltip) applyStyling() {
	if t == nil || t.hwnd == 0 {
		return
	}
	dark := int32(1)
	if isEffectiveAppsLightTheme(t.cfg) {
		dark = 0
	}
	procDwmSetWindowAttribute.Call(t.hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)
	round := int32(dwmwcpRoundSm)
	procDwmSetWindowAttribute.Call(t.hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&round)), 4)
	defBdr := uint32(dwmwaColorDefault)
	procDwmSetWindowAttribute.Call(t.hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&defBdr)), 4)
}

func (t *TaskbarTooltip) RefreshTheme() {
	if t == nil {
		return
	}
	t.applyStyling()
	if t.visible {
		procInvalidateRect.Call(t.hwnd, 0, 0)
	}
}

func (t *TaskbarTooltip) IsVisible() bool {
	return t != nil && t.visible
}

func (t *TaskbarTooltip) Hide() {
	if t == nil || !t.visible {
		return
	}
	t.visible = false
	if t.hwnd != 0 {
		procShowWindow.Call(t.hwnd, swHide)
	}
}

func tooltipStatusLine(dev battery.DeviceBattery, tr i18n.Strings) string {
	status := tr.InUse
	switch dev.State {
	case battery.StateCharging:
		status = tr.Charging
	case battery.StateFull:
		status = tr.Full
	case battery.StateSleeping:
		status = tr.Standby
	case battery.StateOffline:
		status = tr.Offline
	case battery.StateUnknown:
		status = tr.NoReading
	}
	conn := strings.TrimSpace(dev.Connection)
	if conn != "" {
		return status + " · " + conn
	}
	return status
}

func (t *TaskbarTooltip) resolveBrand(dev battery.DeviceBattery) battery.BrandInfo {
	ov := ""
	if t.cfg != nil {
		ov = t.cfg.CustomBrand(dev.ID)
	}
	return battery.ResolveBrand(dev, ov)
}

func (t *TaskbarTooltip) measureWidth(dev battery.DeviceBattery, s float32) float32 {
	tr := i18n.T()
	// Measure actual text using a tiny scratch DC
	tmp := newCanvas(0, 4, 4)
	var nameW, subW, pctW float32
	pctStr := "—"
	if lvl := dev.EffectiveLevel(); lvl >= 0 {
		pctStr = fmt.Sprintf("%d%%", lvl)
	}
	sub := tooltipStatusLine(dev, tr)
	if tmp != nil {
		nameW = tmp.MeasureUIText(dev.Name, 11.8*s, fwSemibold)
		subW = tmp.MeasureUIText(sub, 10.2*s, fwRegular)
		pctW = tmp.MeasureUIText(pctStr, 15*s, fwBold)
		tmp.Close()
	} else {
		nameW = float32(len([]rune(dev.Name))) * 7 * s
		subW = float32(len([]rune(sub))) * 5.8 * s
		pctW = 36 * s
	}

	brandExtra := float32(0)
	if br := t.resolveBrand(dev); br.ID != battery.BrandUnknown {
		dw, _ := brandLogoBox(br.ID, 24*s, 11*s)
		if dw > 0 {
			brandExtra = dw + 6*s
		}
	}
	midW := max32(nameW+brandExtra, subW)
	// leftPad(10) + iconBox(30) + gap(9) + midW + gap(12) + pctW + rightPad(12)
	total := (10+30+9+12+12)*s + midW + pctW
	minW := tooltipMinWLog * s
	maxW := tooltipMaxWLog * s
	if total < minW {
		total = minW
	}
	if total > maxW {
		total = maxW
	}
	return total
}

// ShowForDevice positions and shows the floating Nordic Bento tooltip centered above (anchorCenterX, anchorTopY).
func (t *TaskbarTooltip) ShowForDevice(dev battery.DeviceBattery, anchorCenterX, anchorTopY int32, monH uintptr, scale float32) {
	if t == nil || t.hwnd == 0 {
		return
	}
	if scale <= 0 {
		scale = 1.0
	}
	t.scale = scale
	t.dev = dev
	t.applyStyling()

	w := int32(t.measureWidth(dev, scale))
	h := int32(tooltipHeightLog * scale)
	gap := int32(8 * scale)

	x := anchorCenterX - w/2
	y := anchorTopY - h - gap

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
	if x < wa.Left+margin {
		x = wa.Left + margin
	}
	if x+w > wa.Right-margin {
		x = wa.Right - margin - w
	}
	if y < wa.Top+margin {
		y = wa.Top + margin
	}

	t.visible = true
	procSetWindowPos.Call(t.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoActivate|swpShowWindow)
	procInvalidateRect.Call(t.hwnd, 0, 0)
	procUpdateWindow.Call(t.hwnd)
}

func (t *TaskbarTooltip) renderToCanvas(c *canvas, dev battery.DeviceBattery, lightTheme bool) {
	s := t.scale
	if s <= 0 {
		s = 1.0
	}
	w := float32(c.w)
	h := float32(c.h)
	pal := flyoutPalette(lightTheme, false)
	if t.cfg != nil && isGameThemeID(t.cfg.Get().Theme) {
		pal = flyoutPaletteForTheme(t.cfg.Get().Theme, lightTheme, false)
	}
	tr := i18n.T()

	c.Clear(pal.cardBg)

	// Crisp inner border matching active theme geometry
	bdrR := min32(8, pal.cardRadius) * s
	bdrCol := pal.cardBorder
	if pal.thematic && pal.windowBorder.A > 0 {
		bdrCol = pal.windowBorder
	}
	c.StrokeRoundedRect(0.5, 0.5, w-1, h-1, bdrR, pal.borderWidth*s, bdrCol)

	padL := 10 * s
	padR := 12 * s
	iconSz := 30 * s
	iconY := (h - iconSz) / 2
	c.FillRoundedRect(padL, iconY, iconSz, iconSz, bdrR, pal.iconBoxBg)

	effLvl := dev.EffectiveLevel()
	iconCol := pal.fg
	pctCol := pal.fg
	switch {
	case dev.State == battery.StateCharging:
		iconCol = pal.accent
		pctCol = pal.accent
	case dev.State == battery.StateFull:
		iconCol = pal.success
		pctCol = pal.success
	case effLvl >= 0 && effLvl <= 15 && dev.State == battery.StateDischarging:
		iconCol = pal.critical
		pctCol = pal.critical
	case effLvl >= 0 && effLvl <= 30 && dev.State == battery.StateDischarging:
		iconCol = pal.caution
	case dev.Level < 0:
		iconCol = pal.muted
		pctCol = pal.muted
	}
	c.DrawFluentDeviceIcon(dev.Type, padL+4*s, iconY+4*s, iconSz-8*s, 14*s, iconCol)

	pctStr := "—"
	if effLvl >= 0 {
		pctStr = fmt.Sprintf("%d%%", effLvl)
	}
	pctW := c.MeasureUIText(pctStr, 15*s, fwBold) + 4*s
	pctX := w - padR - pctW
	c.DrawUIText(pctStr, pctX, 0, pctW, h, 15*s, fwBold, pctCol, dtRight)

	midX := padL + iconSz + 9*s
	midW := pctX - midX - 8*s
	if midW < 40*s {
		midW = 40 * s
	}

	// Row 1: Device name + subtle official monochrome brand logo right beside it
	nameY := h/2 - 15.5*s
	br := t.resolveBrand(dev)
	nameMaxW := midW
	if br.ID != battery.BrandUnknown {
		dw, dh := brandLogoBox(br.ID, 24*s, 11*s)
		if dw > 0 {
			measuredName := c.MeasureUIText(dev.Name, 11.8*s, fwSemibold)
			nameDrawW := measuredName
			if nameDrawW > midW-dw-6*s {
				nameDrawW = midW - dw - 6*s
			}
			if nameDrawW >= 36*s {
				nameMaxW = nameDrawW + 2*s
				c.DrawBrandIcon(br.ID, midX+nameDrawW+5*s, nameY+(17*s-dh)/2, dw, dh, pal.muted)
			}
		}
	}
	c.DrawUIText(dev.Name, midX, nameY, nameMaxW, 17*s, 11.8*s, fwSemibold, pal.fg, dtLeft)

	// Row 2: Status · Connection
	sub := tooltipStatusLine(dev, tr)
	c.DrawUIText(sub, midX, h/2+1.5*s, midW, 15*s, 10.2*s, fwRegular, pal.muted, dtLeft)
}

func (t *TaskbarTooltip) paint() {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(t.hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer procEndPaint.Call(t.hwnd, uintptr(unsafe.Pointer(&ps)))

	var rc rect
	procGetClientRect.Call(t.hwnd, uintptr(unsafe.Pointer(&rc)))
	w := int(rc.Right - rc.Left)
	h := int(rc.Bottom - rc.Top)
	if w <= 0 || h <= 0 {
		return
	}
	c := newCanvas(hdc, w, h)
	if c == nil {
		return
	}
	defer c.Close()

	t.renderToCanvas(c, t.dev, isEffectiveAppsLightTheme(t.cfg))
	c.BlitTo(hdc)
}

func tooltipWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	t := activeTooltip
	if t == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}
	switch msg {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		t.paint()
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
