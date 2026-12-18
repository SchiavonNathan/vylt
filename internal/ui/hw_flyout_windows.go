//go:build windows

package ui

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/config"
	"vylt/internal/hwmon"
	"vylt/internal/i18n"
)

const (
	hwFlyoutWidthLog      float32 = 364
	timerHwFlyoutTick             = 45
	timerHwFlyoutAnim             = 46
)

// HardwareFlyout renders Vylt's dedicated Nordic Bento hardware telemetry panel (364px),
// anchored cleanly above the taskbar HardwareWidget, displaying CPU, RAM, GPU, VRAM,
// live sparklines, and physical storage drive temperatures.
type HardwareFlyout struct {
	hwnd           uintptr
	hInstance      uintptr
	hwMgr          *hwmon.Manager
	cfg            *config.Store
	onOpenBattery  func(monH uintptr)
	onOpenSettings func()
	onHide         func()

	scale        float32
	hitAreas     []hitArea
	hoverID      string
	pressedID    string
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

var activeHwFlyout *HardwareFlyout

func newHardwareFlyout(hInstance uintptr, hwMgr *hwmon.Manager, cfg *config.Store) (*HardwareFlyout, error) {
	f := &HardwareFlyout{
		hInstance: hInstance,
		hwMgr:     hwMgr,
		cfg:       cfg,
		scale:     1.0,
	}
	activeHwFlyout = f

	className, _ := syscall.UTF16PtrFromString("VyltHwFlyoutWnd")
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(hwFlyoutWndProc),
		HInstance:     hInstance,
		HCursor:       cursor,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title, _ := syscall.UTF16PtrFromString("Vylt Hardware")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 364, 430,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW hardware flyout failed: %w", err)
	}
	f.hwnd = hwnd
	f.applyStyling()
	return f, nil
}

func (f *HardwareFlyout) applyStyling() {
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

func (f *HardwareFlyout) RefreshTheme() {
	if f == nil {
		return
	}
	f.applyStyling()
	if f.IsVisible() {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *HardwareFlyout) IsVisible() bool {
	return f != nil && f.hwnd != 0 && isWinVisible(f.hwnd)
}

func (f *HardwareFlyout) RefreshUI() {
	if f == nil || !f.IsVisible() {
		return
	}
	f.syncWindowHeight()
	procInvalidateRect.Call(f.hwnd, 0, 0)
}

func (f *HardwareFlyout) releaseBackbuf() {
	if f.backbuf != nil {
		f.backbuf.Close()
		f.backbuf = nil
	}
}

func (f *HardwareFlyout) Hide() {
	if f == nil || f.hwnd == 0 {
		return
	}
	if !f.IsVisible() {
		f.releaseBackbuf()
		return
	}
	f.animActive = false
	procKillTimer.Call(f.hwnd, timerHwFlyoutAnim)
	procKillTimer.Call(f.hwnd, timerHwFlyoutTick)
	procShowWindow.Call(f.hwnd, swHide)
	f.lastHideTime = time.Now()
	f.releaseBackbuf()
	if f.onHide != nil {
		f.onHide()
	}
}

func (f *HardwareFlyout) ToggleAt(anchorX, anchorY int32, monH uintptr) {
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
	if activeHwWidget != nil {
		activeHwWidget.HideTooltip()
	}
	f.ShowAt(anchorX, anchorY, monH)
}

func (f *HardwareFlyout) desiredLogicalHeight(sn hwmon.Snapshot) float32 {
	// Header(44) + BentoRow(CPU+RAM=118) + gap(10) + GPUCard(124) + gap(10) + StorageCard + tip + Footer(42) + pads
	h := float32(44 + 10 + 118 + 10 + 124 + 10)
	driveRows := 0
	for _, d := range sn.Drives {
		if d.HasTemp {
			driveRows++
		}
	}
	if driveRows == 0 {
		driveRows = 1
	}
	if driveRows > 3 {
		driveRows = 3
	}
	h += 28 + float32(driveRows)*28 + 8 // storage card
	if !sn.HasCPUTemp {
		h += 10 + 36 // subtle CPU temp hint banner
	}
	h += 12 + 42 // bottom pad + footer
	return h
}

func (f *HardwareFlyout) syncWindowHeight() {
	if f == nil || f.hwnd == 0 || f.hwMgr == nil {
		return
	}
	sn := f.hwMgr.Snapshot()
	wantH := int32(f.desiredLogicalHeight(sn) * f.scale)
	if wantH == f.lastWinH {
		return
	}
	w := int32(hwFlyoutWidthLog * f.scale)
	wa := workAreaForMonitor(f.anchorMonH)
	edge := inferAnchorEdge(wa, f.anchorX, f.anchorY)
	x, y := computeAnchoredPopupPos(wa, w, wantH, f.anchorX, f.anchorY, edge, int32(10*f.scale), int32(8*f.scale))
	f.lastWinH = wantH
	f.animTargetX = x
	f.animTargetY = y
	procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(wantH), swpNoActivate)
}

func (f *HardwareFlyout) ShowAt(anchorX, anchorY int32, monH uintptr) {
	if f == nil || f.hwnd == 0 {
		return
	}
	f.anchorX = anchorX
	f.anchorY = anchorY
	f.anchorMonH = monH

	s := dpiScaleForHwnd(f.hwnd)
	if s <= 0 {
		s = 1.0
	}
	f.scale = s
	f.applyStyling()

	var sn hwmon.Snapshot
	if f.hwMgr != nil {
		sn = f.hwMgr.Snapshot()
	}
	w := int32(hwFlyoutWidthLog * s)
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
	procSetTimer.Call(f.hwnd, timerHwFlyoutAnim, 16, 0)
	procSetTimer.Call(f.hwnd, timerHwFlyoutTick, 1000, 0)
	procInvalidateRect.Call(f.hwnd, 0, 0)
	procUpdateWindow.Call(f.hwnd)
}

func (f *HardwareFlyout) renderToCanvas(c *canvas, sn hwmon.Snapshot, light bool) {
	s := f.scale
	if s <= 0 {
		s = 1.0
	}
	cw := float32(c.w)
	ch := float32(c.h)
	f.hitAreas = f.hitAreas[:0]

	pal := flyoutPaletteForTheme(effectiveThemePref(f.cfg), light, false)
	tr := i18n.T()

	c.FillAmbientBackdrop(pal, nil, nil)
	padX := 16 * s
	cardW := cw - padX*2
	gridCol := rgbaCol(pal.fg.R, pal.fg.G, pal.fg.B, 14)

	// ── Header (44px) ──
	headerH := 44 * s
	c.DrawUIText(tr.HwTitle, padX, 0, cardW-80*s, headerH, 14.5*s, fwBold, pal.fg, dtLeft)

	// Settings gear button (top-right, matching Baterias & Multimídia)
	gearSz := 28 * s
	gearR := rectF{X: cw - padX - gearSz, Y: 8 * s, W: gearSz, H: gearSz}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "settings", R: gearR})
	gearBg := pal.subtleBtnBg
	gearCol := pal.chipFg
	if pal.light {
		gearBg = pal.cardBg
		gearCol = pal.muted
	}
	if f.hoverID == "settings" {
		gearBg = pal.hoverBg
		gearCol = pal.fg
	}
	c.FillRoundedRect(gearR.X, gearR.Y, gearR.W, gearR.H, pal.btnRadius*s, gearBg)
	c.StrokeRoundedRect(gearR.X, gearR.Y, gearR.W, gearR.H, pal.btnRadius*s, pal.borderWidth*s, pal.cardBorder)
	c.DrawGearIcon(gearR.X+gearR.W/2, gearR.Y+gearR.H/2, 6.0*s, gearCol)

	curY := headerH + 6*s

	// ── Row 1: CPU + RAM 2-Column Ambient Bento Cards ──
	gap := 10 * s
	halfW := (cardW - gap) / 2
	row1H := 118 * s

	// CPU Card
	cpuX := padX
	c.FillElevatedCard(cpuX, curY, halfW, row1H, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, rgbaCol(0, 0, 0, 0), pal.borderWidth*s)
	c.FillRoundedRect(cpuX+10*s, curY+10*s, 24*s, 24*s, 7*s, pal.iconBoxBg)
	c.DrawCPUIcon(cpuX+14.5*s, curY+14.5*s, 15*s, pal.fg)
	c.DrawUIText("CPU", cpuX+40*s, curY+10*s, halfW-90*s, 14*s, 10.5*s, fwSemibold, pal.muted, dtLeft)
	if sn.HasCPUTemp {
		tCol := hwThermalColor(hwmon.ClassifyCPUGPUTemp(sn.CPUTempC), pal.fg, light)
		tpW := 38 * s
		tpH := 17 * s
		tpX := cpuX + halfW - 9*s - tpW
		tpY := curY + 9*s
		c.FillRoundedRect(tpX, tpY, tpW, tpH, tpH/2, rgbaCol(tCol.R, tCol.G, tCol.B, 24))
		c.DrawUIText(fmt.Sprintf("%d°C", hwmon.RoundTemp(sn.CPUTempC)), tpX, tpY, tpW, tpH, 9.8*s, fwBold, tCol, dtCenter)
	}
	c.DrawUIText(fmt.Sprintf("%d%%", hwmon.RoundPct(sn.CPUPct)), cpuX+40*s, curY+23*s, halfW-50*s, 20*s, 16.5*s, fwBold, pal.fg, dtLeft)

	cpuSub := sn.CPUName
	if sn.CPUClockMHz > 0 {
		cpuSub = fmt.Sprintf("%d MHz · %dT", sn.CPUClockMHz, sn.CPUCores)
	}
	c.DrawUIText(cpuSub, cpuX+10*s, curY+46*s, halfW-20*s, 13*s, 8.8*s, fwRegular, pal.muted, dtLeft)

	cpuSeries := make([]float64, 0, len(sn.History))
	for _, pt := range sn.History {
		cpuSeries = append(cpuSeries, pt.CPUPct)
	}
	hwSlotCol := rgbaCol(pal.fg.R, pal.fg.G, pal.fg.B, 13)
	c.DrawMetricBars(cpuX+10*s, curY+64*s, halfW-20*s, 42*s, resampleFloatBars(cpuSeries, 16), 0, 100, hwUsageBarColor(sn.CPUPct, pal), hwSlotCol, gridCol, true, s)

	// RAM Card
	ramX := padX + halfW + gap
	c.FillElevatedCard(ramX, curY, halfW, row1H, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, rgbaCol(0, 0, 0, 0), pal.borderWidth*s)
	c.FillRoundedRect(ramX+10*s, curY+10*s, 24*s, 24*s, 7*s, pal.iconBoxBg)
	c.DrawRAMIcon(ramX+14.5*s, curY+14.5*s, 15*s, pal.fg)
	c.DrawUIText("RAM", ramX+40*s, curY+10*s, halfW-50*s, 14*s, 10.5*s, fwSemibold, pal.muted, dtLeft)
	c.DrawUIText(fmt.Sprintf("%d%%", hwmon.RoundPct(sn.RAMPct)), ramX+40*s, curY+23*s, halfW-50*s, 20*s, 16.5*s, fwBold, pal.fg, dtLeft)
	c.DrawUIText(fmt.Sprintf("%.1f / %.0f GB", sn.RAMUsedGB, sn.RAMTotalGB), ramX+10*s, curY+46*s, halfW-20*s, 13*s, 8.8*s, fwRegular, pal.muted, dtLeft)

	ramSeries := make([]float64, 0, len(sn.History))
	for _, pt := range sn.History {
		ramSeries = append(ramSeries, pt.RAMPct)
	}
	c.DrawMetricBars(ramX+10*s, curY+64*s, halfW-20*s, 42*s, resampleFloatBars(ramSeries, 16), 0, 100, hwUsageBarColor(sn.RAMPct, pal), hwSlotCol, gridCol, true, s)

	curY += row1H + 10*s

	// ── Row 2: GPU & VRAM Full-Width Matte Hero Card ──
	gpuH := 124 * s
	c.FillElevatedCard(padX, curY, cardW, gpuH, pal.heroRadius*s, pal.heroBg, pal.heroBgBottom, pal.heroBorder, rgbaCol(0, 0, 0, 0), pal.heroBorderWidth*s)

	c.FillRoundedRect(padX+12*s, curY+11*s, 26*s, 26*s, 8*s, rgbaCol(255, 255, 255, 18))
	c.DrawGPUIcon(padX+17*s, curY+16*s, 16*s, pal.heroFg)

	gpuName := sn.GPUName
	if gpuName == "" {
		gpuName = "GPU"
	}
	c.DrawUIText(gpuName, padX+46*s, curY+10*s, cardW-120*s, 15*s, 11.2*s, fwBold, pal.heroFg, dtLeft)

	// Sub-chips (Power / Clock / Fan)
	gpuMeta := ""
	if sn.GPUPowerW > 0 {
		gpuMeta = fmt.Sprintf("%.0f W", sn.GPUPowerW)
	}
	if sn.GPUClockMHz > 0 {
		if gpuMeta != "" {
			gpuMeta += " · "
		}
		gpuMeta += fmt.Sprintf("%d MHz", sn.GPUClockMHz)
	}
	if sn.GPUFanRPM > 0 {
		if gpuMeta != "" {
			gpuMeta += " · "
		}
		gpuMeta += fmt.Sprintf("%d RPM", sn.GPUFanRPM)
	}
	if gpuMeta == "" {
		gpuMeta = "GPU & VRAM"
	}
	c.DrawUIText(gpuMeta, padX+46*s, curY+26*s, cardW-120*s, 13*s, 8.8*s, fwRegular, pal.heroMuted, dtLeft)

	// Right-side GPU Temp pill (same semantic thermal pill language as CPU & SSDs)
	if sn.HasGPUTemp {
		tCol := hwThermalColor(hwmon.ClassifyCPUGPUTemp(sn.GPUTempC), pal.heroFg, false)
		pillW := 46 * s
		pillH := 20 * s
		pillX := padX + cardW - pillW - 12*s
		pillY := curY + 12*s
		c.FillRoundedRect(pillX, pillY, pillW, pillH, pillH/2, rgbaCol(tCol.R, tCol.G, tCol.B, 28))
		c.DrawUIText(fmt.Sprintf("%d°C", hwmon.RoundTemp(sn.GPUTempC)), pillX, pillY, pillW, pillH, 10.4*s, fwBold, tCol, dtCenter)
	}

	// GPU & VRAM dual bars on left + GPU sparkline on right
	barX := padX + 12*s
	barAreaW := cardW*0.52 - 12*s
	barY1 := curY + 50*s

	// GPU usage bar
	gpuPctStr := "—"
	if sn.HasGPU {
		gpuPctStr = fmt.Sprintf("%d%%", hwmon.RoundPct(sn.GPUPct))
	}
	c.DrawUIText("GPU", barX, barY1, 40*s, 13*s, 9.2*s, fwSemibold, pal.heroMuted, dtLeft)
	c.DrawUIText(gpuPctStr, barX+40*s, barY1, barAreaW-40*s, 13*s, 9.6*s, fwBold, pal.heroFg, dtRight)
	c.FillRoundedRect(barX, barY1+15*s, barAreaW, 5*s, 2.5*s, pal.heroTrack)
	if sn.HasGPU && sn.GPUPct > 0 {
		fw := barAreaW * float32(sn.GPUPct/100.0)
		if fw < 4*s {
			fw = 4 * s
		}
		c.FillRoundedRect(barX, barY1+15*s, fw, 5*s, 2.5*s, hwUsageBarColor(sn.GPUPct, pal))
	}

	// VRAM usage bar
	barY2 := curY + 84*s
	vramLabel := "VRAM"
	vramVal := "—"
	if sn.HasVRAM {
		vramVal = fmt.Sprintf("%.1f/%.0f GB (%d%%)", sn.VRAMUsedGB, sn.VRAMTotalGB, hwmon.RoundPct(sn.VRAMPct))
	}
	c.DrawUIText(vramLabel, barX, barY2, 42*s, 13*s, 9.2*s, fwSemibold, pal.heroMuted, dtLeft)
	c.DrawUIText(vramVal, barX+42*s, barY2, barAreaW-42*s, 13*s, 9.2*s, fwBold, pal.heroFg, dtRight)
	c.FillRoundedRect(barX, barY2+15*s, barAreaW, 5*s, 2.5*s, pal.heroTrack)
	if sn.HasVRAM && sn.VRAMPct > 0 {
		fw := barAreaW * float32(sn.VRAMPct/100.0)
		if fw < 4*s {
			fw = 4 * s
		}
		c.FillRoundedRect(barX, barY2+15*s, fw, 5*s, 2.5*s, hwUsageBarColor(sn.VRAMPct, pal))
	}

	// GPU unified Apple-style vertical bar chart on right half of GPU card
	spX := barX + barAreaW + 12*s
	spW := (padX + cardW - 12*s) - spX
	gpuSeries := make([]float64, 0, len(sn.History))
	for _, pt := range sn.History {
		gpuSeries = append(gpuSeries, pt.GPUPct)
	}
	gpuSlotCol := rgbaCol(255, 255, 255, 14)
	gpuGridCol := rgbaCol(255, 255, 255, 16)
	c.DrawMetricBars(spX, curY+52*s, spW, 56*s, resampleFloatBars(gpuSeries, 18), 0, 100, hwUsageBarColor(sn.GPUPct, pal), gpuSlotCol, gpuGridCol, true, s)

	curY += gpuH + 10*s

	// ── Row 3: Storage / SSD Temperatures Card ──
	var tempDrives []hwmon.StorageDrive
	for _, d := range sn.Drives {
		if d.HasTemp {
			tempDrives = append(tempDrives, d)
		}
	}
	if len(tempDrives) > 3 {
		tempDrives = tempDrives[:3]
	}
	rows := len(tempDrives)
	if rows == 0 {
		rows = 1
	}
	storH := (28 + float32(rows)*28 + 8) * s
	c.FillElevatedCard(padX, curY, cardW, storH, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, pal.cardTopSheen, pal.borderWidth*s)

	c.DrawSSDIcon(padX+12*s, curY+9*s, 14*s, pal.muted)
	c.DrawUIText(tr.HwStorageTitle, padX+31*s, curY+8*s, cardW-44*s, 15*s, 10.0*s, fwSemibold, pal.muted, dtLeft)

	dY := curY + 28*s
	if len(tempDrives) == 0 {
		c.DrawUIText(tr.HwNoStorageTemp, padX+12*s, dY+4*s, cardW-24*s, 18*s, 10.0*s, fwRegular, pal.faint, dtLeft)
	} else {
		for _, d := range tempDrives {
			// Bus badge (NVMe / SATA)
			chipW := 38 * s
			c.FillRoundedRect(padX+12*s, dY+4*s, chipW, 17*s, 8.5*s, pal.chipBg)
			c.DrawUIText(d.BusType, padX+12*s, dY+4.5*s, chipW, 16*s, 8.2*s, fwSemibold, pal.chipFg, dtCenter)

			// Drive model
			c.DrawUIText(d.Name, padX+56*s, dY+4*s, cardW-116*s, 18*s, 10.2*s, fwMedium, pal.fg, dtLeft)

			// Temp pill badge
			tCol := hwThermalColor(hwmon.ClassifySSDTemp(d.TempC), pal.fg, light)
			tpW := 42 * s
			tpH := 18 * s
			tpX := padX + cardW - 12*s - tpW
			tpY := dY + 4*s
			c.FillRoundedRect(tpX, tpY, tpW, tpH, tpH/2, rgbaCol(tCol.R, tCol.G, tCol.B, 26))
			c.DrawUIText(fmt.Sprintf("%d°C", hwmon.RoundTemp(d.TempC)), tpX, tpY, tpW, tpH, 9.8*s, fwBold, tCol, dtCenter)
			dY += 28 * s
		}
	}

	curY += storH

	// Optional subtle CPU temp tip banner if CPU temp isn't active yet
	if !sn.HasCPUTemp {
		curY += 10 * s
		tipH := 36 * s
		tipR := rectF{X: padX, Y: curY, W: cardW, H: tipH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: "settings", R: tipR})
		fillTint, strokeTint := settingsAccentTint(pal)
		c.FillRoundedRect(tipR.X, tipR.Y, tipR.W, tipR.H, 10*s, fillTint)
		c.StrokeRoundedRect(tipR.X, tipR.Y, tipR.W, tipR.H, 10*s, 1*s, strokeTint)
		c.DrawUITextWrap(tr.HwCPUTempHint, tipR.X+10*s, tipR.Y+5*s, tipR.W-20*s, tipR.H-10*s, 9.0*s, fwMedium, pal.fg, dtLeft)
	}

	// ── Footer (42px) ──
	footerH := 42 * s
	footY := ch - footerH
	c.FillRect(0, footY, cw, footerH, pal.footerBg)
	c.DrawLine(0, footY, cw, footY, 1*s, pal.hairline)

	// Quick jump to Batteries flyout (Settings is already in the top-right gear icon)
	battBtnW := 124 * s
	battR := rectF{X: padX, Y: footY + 7*s, W: battBtnW, H: 28 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "batteries", R: battR})
	if f.hoverID == "batteries" {
		c.FillRoundedRect(battR.X, battR.Y, battR.W, battR.H, pal.btnRadius*s, pal.hoverBg)
	}
	c.DrawUIText(tr.HwOpenBatteries, battR.X+6*s, battR.Y+6*s, battR.W-12*s, 16*s, 10.2*s, fwSemibold, pal.accent, dtLeft)
}

func (f *HardwareFlyout) paint(hdc uintptr, w, h int) {
	if f.backbuf == nil || f.backbuf.w != w || f.backbuf.h != h {
		if f.backbuf != nil {
			f.backbuf.Close()
		}
		f.backbuf = newCanvas(hdc, w, h)
	}
	if f.backbuf == nil {
		return
	}
	var sn hwmon.Snapshot
	if f.hwMgr != nil {
		sn = f.hwMgr.Snapshot()
	}
	f.renderToCanvas(f.backbuf, sn, isEffectiveAppsLightTheme(f.cfg))
	f.backbuf.BlitTo(hdc)
}

func hwFlyoutWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	f := activeHwFlyout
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
		if wParam == vkEscape {
			f.Hide()
			return 0
		}

	case wmTimer:
		if wParam == timerHwFlyoutAnim && f.animActive {
			elapsed := float64(time.Since(f.animStart).Milliseconds())
			const dur = 120.0
			t := elapsed / dur
			if t >= 1.0 {
				t = 1.0
				f.animActive = false
				procKillTimer.Call(f.hwnd, timerHwFlyoutAnim)
			}
			ease := 1.0 - (1.0-t)*(1.0-t)*(1.0-t)
			curY := f.animTargetY + int32(float64(f.animSlidePx)*(1.0-ease))
			procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(f.animTargetX), uintptr(curY), 0, 0, swpNoSize|swpNoActivate)
			return 0
		}
		if wParam == timerHwFlyoutTick && f.IsVisible() {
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
			if mx >= ha.R.X && mx <= ha.R.X+ha.R.W && my >= ha.R.Y && my <= ha.R.Y+ha.R.H {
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
			if mx >= ha.R.X && mx <= ha.R.X+ha.R.W && my >= ha.R.Y && my <= ha.R.Y+ha.R.H {
				switch ha.ID {
				case "batteries":
					mon := f.anchorMonH
					f.Hide()
					if f.onOpenBattery != nil {
						f.onOpenBattery(mon)
					}
				case "settings":
					f.Hide()
					if f.onOpenSettings != nil {
						f.onOpenSettings()
					}
				}
				return 0
			}
		}
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}
