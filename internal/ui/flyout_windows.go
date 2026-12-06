//go:build windows

package ui

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/autostart"
	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/i18n"
	"vylt/internal/updater"
)

const (
	flyoutWidth      float32 = 332
	flyoutHeaderH    float32 = 42
	flyoutFooterH    float32 = 44
	flyoutListPadTop float32 = 6
	flyoutListPadBot float32 = 6
	flyoutRowH       float32 = 56
	flyoutRowGap     float32 = 2
	flyoutRowPitch   float32 = flyoutRowH + flyoutRowGap
)

var (
	modUser32  = syscall.NewLazyDLL("user32.dll")
	modGdi32   = syscall.NewLazyDLL("gdi32.dll")
	modDwmapi  = syscall.NewLazyDLL("dwmapi.dll")
	modShell32 = syscall.NewLazyDLL("shell32.dll")
	modKernel  = syscall.NewLazyDLL("kernel32.dll")

	procRegisterClassExW              = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW               = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW                = modUser32.NewProc("DefWindowProcW")
	procShowWindow                    = modUser32.NewProc("ShowWindow")
	procUpdateWindow                  = modUser32.NewProc("UpdateWindow")
	procSetWindowPos                  = modUser32.NewProc("SetWindowPos")
	procSetForegroundWindow           = modUser32.NewProc("SetForegroundWindow")
	procInvalidateRect                = modUser32.NewProc("InvalidateRect")
	procBeginPaint                    = modUser32.NewProc("BeginPaint")
	procEndPaint                      = modUser32.NewProc("EndPaint")
	procGetClientRect                 = modUser32.NewProc("GetClientRect")
	procSystemParametersInfoW         = modUser32.NewProc("SystemParametersInfoW")
	procLoadCursorW                   = modUser32.NewProc("LoadCursorW")
	procSetCursor                     = modUser32.NewProc("SetCursor")
	procTrackMouseEvent               = modUser32.NewProc("TrackMouseEvent")
	procGetDpiForWindow               = modUser32.NewProc("GetDpiForWindow")
	procSetProcessDpiAwarenessContext = modUser32.NewProc("SetProcessDpiAwarenessContext")
	procIsWindowVisible               = modUser32.NewProc("IsWindowVisible")
	procPostMessageW                  = modUser32.NewProc("PostMessageW")
	procPostQuitMessage               = modUser32.NewProc("PostQuitMessage")
	procDestroyIcon                   = modUser32.NewProc("DestroyIcon")
	procCreatePopupMenu               = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW                   = modUser32.NewProc("AppendMenuW")
	procTrackPopupMenu                = modUser32.NewProc("TrackPopupMenu")
	procDestroyMenu                   = modUser32.NewProc("DestroyMenu")
	procGetCursorPos                  = modUser32.NewProc("GetCursorPos")
	procRegisterWindowMessageW        = modUser32.NewProc("RegisterWindowMessageW")
	procGetMessageW                   = modUser32.NewProc("GetMessageW")
	procTranslateMessage              = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW              = modUser32.NewProc("DispatchMessageW")
	procSetTimer                      = modUser32.NewProc("SetTimer")
	procKillTimer                     = modUser32.NewProc("KillTimer")

	procCreateCompatibleDC = modGdi32.NewProc("CreateCompatibleDC")
	procSelectObject       = modGdi32.NewProc("SelectObject")
	procBitBlt             = modGdi32.NewProc("BitBlt")
	procDeleteObject       = modGdi32.NewProc("DeleteObject")
	procDeleteDC           = modGdi32.NewProc("DeleteDC")

	procDwmSetWindowAttribute       = modDwmapi.NewProc("DwmSetWindowAttribute")
	procDwmExtendFrameIntoClientArea = modDwmapi.NewProc("DwmExtendFrameIntoClientArea")
	procShellNotifyIconW            = modShell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW         = modShell32.NewProc("ShellExecuteW")
	procGetModuleHandleW      = modKernel.NewProc("GetModuleHandleW")
)

const (
	wsPopup       = 0x80000000
	wsExTopmost   = 0x00000008
	wsExToolWin   = 0x00000080
	csHRedraw     = 0x0002
	csVRedraw     = 0x0001
	swHide        = 0
	swShow        = 5
	swpNoActivate = 0x0010
	swpShowWindow = 0x0040
	hwndTopmost   = ^uintptr(0) // -1

	wmNull         = 0x0000
	wmDestroy      = 0x0002
	wmPaint        = 0x000F
	wmActivate     = 0x0006
	wmEraseBkgnd   = 0x0014
	wmKeyDown      = 0x0100
	wmMouseMove    = 0x0200
	wmLButtonUp    = 0x0202
	wmRButtonUp    = 0x0205
	wmMouseWheel   = 0x020A
	wmMouseLeave   = 0x02A3
	wmSetCursor    = 0x0020
	wmTimer        = 0x0113
	wmDeviceChange = 0x0219
	wmApp          = 0x8000

	waInactive = 0

	spiGetWorkArea = 0x0030
	srcCopy        = 0x00CC0020
	tmeLeave       = 0x00000002

	idcArrow = 32512
	idcHand  = 32649

	dwmwaUseImmersiveDarkMode   = 20
	dwmwaWindowCornerPreference = 33
	dwmwaBorderColor            = 34
	dwmwaSystemBackdropType     = 38
	dwmwcpRound                 = 2
	dwmsbtTransientWindow       = 3 // Windows 11 Flyout Acrylic backdrop
	dwmwaColorDefault           = 0xFFFFFFFF
)

type dwmMargins struct {
	Left, Right, Top, Bottom int32
}

type rect struct {
	Left, Top, Right, Bottom int32
}

type rectF struct {
	X, Y, W, H float32
}

type point struct {
	X, Y int32
}

type paintStruct struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     rect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type trackMouseEventStruct struct {
	CbSize      uint32
	DwFlags     uint32
	HwndTrack   uintptr
	DwHoverTime uint32
}

type hitArea struct {
	ID string
	R  rectF
}

func (h hitArea) contains(x, y float32) bool {
	return x >= h.R.X && x <= h.R.X+h.R.W && y >= h.R.Y && y <= h.R.Y+h.R.H
}

type Flyout struct {
	hwnd            uintptr
	hInstance       uintptr
	mgr             *battery.Manager
	cfg             *config.Store
	onQuit          func()
	onToggleWidget  func()
	onWidgetRefresh func()
	onHide          func()
	onCheckUpdate   func()
	updateChecking  bool
	updateChecked   bool
	updateRelease   *updater.ReleaseInfo
	scale           float32
	hitAreas        []hitArea
	hoverID         string
	tracking        bool
	suppressHide    bool
	lastHideTime    time.Time
	scrollY         float32
	maxScrollY      float32
	refreshing      bool
	settingsMode    bool
	acrylicEnabled  bool

	// Drag-to-reorder row state
	dragRow    int
	dragTarget int
	dragStartY float32
	dragMoved  bool
}

var activeFlyout *Flyout

func newFlyout(hInstance uintptr, mgr *battery.Manager, cfg *config.Store, onQuit, onToggleWidget, onWidgetRefresh func()) (*Flyout, error) {
	f := &Flyout{
		hInstance:       hInstance,
		mgr:             mgr,
		cfg:             cfg,
		onQuit:          onQuit,
		onToggleWidget:  onToggleWidget,
		onWidgetRefresh: onWidgetRefresh,
		scale:           1.0,
		dragRow:         -1,
		dragTarget:      -1,
	}
	activeFlyout = f

	className, _ := syscall.UTF16PtrFromString("VyltFlyoutWnd")
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(flyoutWndProc),
		HInstance:     hInstance,
		HCursor:       cursor,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title, _ := syscall.UTF16PtrFromString("Vylt")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 304, 280,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW flyout failed: %w", err)
	}
	f.hwnd = hwnd
	f.applyWin11Styling()
	return f, nil
}

func (f *Flyout) applyWin11Styling() {
	light := isAppsLightTheme()
	dark := int32(1)
	if light {
		dark = 0
	}
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)

	round := int32(dwmwcpRound)
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&round)), 4)

	// Let Windows 11 draw its native semi-transparent Fluent specular border
	defBdr := uint32(dwmwaColorDefault)
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&defBdr)), 4)

	// Enable real Windows 11 Transient Acrylic backdrop (22H2+ / build 22621+)
	backdrop := int32(dwmsbtTransientWindow)
	hr, _, _ := procDwmSetWindowAttribute.Call(f.hwnd, dwmwaSystemBackdropType, uintptr(unsafe.Pointer(&backdrop)), 4)
	if hr == 0 && procDwmExtendFrameIntoClientArea.Find() == nil {
		margins := dwmMargins{Left: -1, Right: -1, Top: -1, Bottom: -1}
		hr2, _, _ := procDwmExtendFrameIntoClientArea.Call(f.hwnd, uintptr(unsafe.Pointer(&margins)))
		f.acrylicEnabled = (hr2 == 0)
	} else {
		f.acrylicEnabled = false
	}
}

func (f *Flyout) RefreshTheme() {
	f.applyWin11Styling()
	if f.IsVisible() {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *Flyout) updateScale() {
	if procGetDpiForWindow.Find() == nil {
		dpi, _, _ := procGetDpiForWindow.Call(f.hwnd)
		if dpi >= 96 {
			f.scale = float32(dpi) / 96.0
			return
		}
	}
	f.scale = 1.0
}

func (f *Flyout) IsVisible() bool {
	r, _, _ := procIsWindowVisible.Call(f.hwnd)
	return r != 0
}

func (f *Flyout) Toggle() {
	if f.IsVisible() {
		f.Hide()
		return
	}
	if time.Since(f.lastHideTime) < 220*time.Millisecond {
		return
	}
	f.Show()
}

func (f *Flyout) Show() {
	f.settingsMode = false
	f.scrollY = 0
	f.repositionAndResize(true)
	procShowWindow.Call(f.hwnd, swShow)
	procSetForegroundWindow.Call(f.hwnd)
	procInvalidateRect.Call(f.hwnd, 0, 0)
	procUpdateWindow.Call(f.hwnd)
}

func (f *Flyout) ShowSettings() {
	f.settingsMode = true
	f.scrollY = 0
	f.repositionAndResize(true)
	procShowWindow.Call(f.hwnd, swShow)
	procSetForegroundWindow.Call(f.hwnd)
	procInvalidateRect.Call(f.hwnd, 0, 0)
	procUpdateWindow.Call(f.hwnd)
}

func (f *Flyout) Hide() {
	if f.IsVisible() {
		procShowWindow.Call(f.hwnd, swHide)
		f.lastHideTime = time.Now()
		f.hoverID = ""
		if f.onHide != nil {
			f.onHide()
		}
	}
}

func (f *Flyout) SetUpdateState(checking, checked bool, rel *updater.ReleaseInfo) {
	f.updateChecking = checking
	f.updateChecked = checked
	f.updateRelease = rel
	if f.IsVisible() && f.settingsMode {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *Flyout) RefreshUI() {
	f.refreshing = false
	if f.IsVisible() {
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func flyoutDesiredHeight(numDevices int) (totalLogicalH float32, maxScrollLogical float32) {
	var bodyH float32
	if numDevices == 0 {
		bodyH = 64
	} else {
		bodyH = float32(numDevices)*flyoutRowH + float32(numDevices-1)*flyoutRowGap
	}

	totalLogicalH = flyoutHeaderH + flyoutListPadTop + bodyH + flyoutListPadBot + flyoutFooterH
	maxLogicalH := float32(448)
	if totalLogicalH > maxLogicalH {
		maxScrollLogical = totalLogicalH - maxLogicalH
		totalLogicalH = maxLogicalH
	}
	return totalLogicalH, maxScrollLogical
}

func (f *Flyout) repositionAndResize(activate bool) {
	f.updateScale()
	s := f.scale
	devices, _ := f.mgr.Snapshot()

	width := int32(flyoutWidth * s)
	var totalLogicalH, maxScrollLog float32
	if f.settingsMode {
		totalLogicalH = settingsLogicalHeight
		maxScrollLog = 0
	} else {
		totalLogicalH, maxScrollLog = flyoutDesiredHeight(len(devices))
	}
	f.maxScrollY = maxScrollLog * s
	if f.maxScrollY == 0 {
		f.scrollY = 0
	}
	height := int32(totalLogicalH * s)

	var wa rect
	procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	margin := int32(12 * s)
	x := wa.Right - width - margin
	y := wa.Bottom - height - margin
	if x < wa.Left+margin {
		x = wa.Left + margin
	}
	if y < wa.Top+margin {
		y = wa.Top + margin
	}

	flags := uintptr(swpShowWindow)
	if !activate {
		flags = swpNoActivate
	}
	procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(width), uintptr(height), flags)
}

func (f *Flyout) paint() {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(f.hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer procEndPaint.Call(f.hwnd, uintptr(unsafe.Pointer(&ps)))

	var rc rect
	procGetClientRect.Call(f.hwnd, uintptr(unsafe.Pointer(&rc)))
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

	devices, lastScan := f.mgr.Snapshot()
	cCfg := f.cfg.Get()
	if f.settingsMode {
		f.renderSettingsToCanvas(c, cCfg, autostart.IsEnabled(), f.cfg.HiddenCount(), isAppsLightTheme())
	} else {
		f.renderToCanvas(c, devices, lastScan, isAppsLightTheme())
	}
	if f.acrylicEnabled {
		c.PremultiplyAlpha()
	}
	c.BlitTo(hdc)
}

func quietMeta(d battery.DeviceBattery, now time.Time) string {
	tr := i18n.T()
	if sub := battery.FormatSubBatteries(d.SubBatteries); sub != "" {
		return sub
	}
	since := battery.FormatSinceCharge(d.LastChargedAt, now)
	switch d.State {
	case battery.StateCharging:
		return tr.Charging
	case battery.StateFull:
		return tr.Full
	case battery.StateDischarging:
		var parts []string
		if d.VoltageMV > 0 {
			parts = append(parts, fmt.Sprintf("%.2f V", float64(d.VoltageMV)/1000.0))
		}
		if since != "" {
			parts = append(parts, since)
		}
		if len(parts) == 0 {
			return tr.InUse
		}
		return strings.Join(parts, " · ")
	case battery.StateSleeping:
		if d.LastKnown >= 0 {
			if since != "" {
				return tr.Standby + " · " + since
			}
			return tr.Standby
		}
		return tr.InStandby
	case battery.StateOffline:
		if d.LastKnown >= 0 {
			if since != "" {
				return tr.Offline + " · " + since
			}
			return tr.Offline
		}
		return tr.PoweredOff
	default:
		if d.Note != "" {
			return d.Note
		}
		return tr.NoReading
	}
}

// renderToCanvas draws an authentic Windows 11 Fluent flyout:
// real Acrylic backdrop (with pure neutral fallback), borderless clean rows with floating
// Segoe Fluent Icons, user's Windows Accent Color, restrained semantic bars, and a Quick Settings footer.
func (f *Flyout) renderToCanvas(c *canvas, devices []battery.DeviceBattery, lastScan time.Time, lightTheme bool) {
	s := f.scale
	if s <= 0 {
		s = 1.0
	}
	w := float32(c.w)
	h := float32(c.h)
	f.hitAreas = f.hitAreas[:0]

	pal := flyoutPalette(lightTheme, f.acrylicEnabled)
	tr := i18n.T()
	c.Clear(pal.bg)

	padX := 16 * s
	headerH := flyoutHeaderH * s
	footerH := flyoutFooterH * s
	listTop := headerH + flyoutListPadTop*s
	listBottom := h - footerH

	// === DEVICE LIST (clean borderless Fluent rows, floating Segoe Fluent Icons, no icon boxes) ===
	if len(devices) == 0 {
		c.DrawTextAlpha("Segoe UI", tr.NoDevices, padX, listTop, w-padX*2, 64*s, 12.5*s, fwRegular, pal.muted, dtCenter)
	} else {
		rowX := 8 * s
		rowW := w - 16*s
		rowH := flyoutRowH * s
		pitch := flyoutRowPitch * s
		curY := listTop - f.scrollY
		refNow := lastScan
		if refNow.IsZero() {
			refNow = time.Now()
		}

		for i, dev := range devices {
			if curY+rowH >= headerH && curY <= listBottom {
				rowR := rectF{X: rowX, Y: curY, W: rowW, H: rowH}
				rowID := fmt.Sprintf("row:%d", i)
				f.hitAreas = append(f.hitAreas, hitArea{ID: rowID, R: rowR})

				isDragging := f.dragMoved && f.dragRow == i
				isHovered := !f.dragMoved && f.hoverID == rowID

				if isDragging || isHovered {
					c.FillRoundedRect(rowR.X, rowR.Y, rowR.W, rowR.H, 6*s, pal.hoverBg)
				}
				if isDragging {
					c.StrokeRoundedRect(rowR.X, rowR.Y, rowR.W, rowR.H, 6*s, 1.0*s, pal.accent)
				}

				effLvl := dev.EffectiveLevel()

				// Floating native Segoe Fluent Icon on the left (zero box around icon)
				iconCol := pal.fg
				if dev.Level < 0 || dev.State == battery.StateSleeping || dev.State == battery.StateOffline {
					iconCol = pal.muted
				}
				c.DrawFluentDeviceIcon(dev.Type, padX, curY+11*s, 26*s, 18.5*s, iconCol)

				// Top-right crisp percentage (neutral by default; color only for critical/charging/full glyph)
				pctStr := "—"
				if effLvl >= 0 {
					pctStr = fmt.Sprintf("%d%%", effLvl)
				}
				pctCol := pal.fg
				if effLvl >= 0 && effLvl <= 15 && dev.State == battery.StateDischarging {
					pctCol = pal.critical
				} else if dev.Level < 0 || dev.State == battery.StateSleeping || dev.State == battery.StateOffline {
					pctCol = pal.muted
				}

				pctW := 38 * s
				pctRight := w - padX
				c.DrawTextAlpha("Segoe UI", pctStr, pctRight-pctW, curY+7*s, pctW, 19*s, 13.5*s, fwSemibold, pctCol, dtRight)

				extraRight := float32(0)
				if effLvl >= 0 && (dev.State == battery.StateCharging || dev.State == battery.StateFull) {
					approxTxtW := 28 * s
					if len(pctStr) >= 4 {
						approxTxtW = 36 * s
					} else if len(pctStr) <= 2 {
						approxTxtW = 20 * s
					}
					gSz := 11 * s
					gx := pctRight - approxTxtW - gSz - 3*s
					gy := curY + 10.5*s
					if dev.State == battery.StateCharging {
						if !c.DrawFluentGlyph(glyphBolt, gx, gy, gSz, gSz, gSz, pal.accent) {
							c.DrawBoltIcon(gx, gy+1*s, gSz-1*s, pal.accent)
						}
					} else {
						if !c.DrawFluentGlyph(glyphCheck, gx, gy, gSz, gSz, gSz, pal.success) {
							c.DrawCheckIcon(gx, gy+1*s, gSz-1*s, pal.success)
						}
					}
					extraRight = gSz + 5*s
				}

				// Text column: Device name + quiet capitalized status + restrained text-aligned micro-bar
				textX := padX + 34*s
				nameW := (pctRight - pctW - extraRight - 6*s) - textX
				if nameW < 40*s {
					nameW = 40 * s
				}
				c.DrawTextAlpha("Segoe UI", dev.Name, textX, curY+7.5*s, nameW, 19*s, 13*s, fwMedium, pal.fg, dtLeft)

				meta := quietMeta(dev, refNow)
				if meta != "" {
					c.DrawTextAlpha("Segoe UI", meta, textX, curY+25.5*s, pctRight-textX, 15*s, 11*s, fwRegular, pal.muted, dtLeft)
				}

				// Restrained 2.5px battery bar aligned to the text column (calm neutral when healthy)
				barX := textX
				barW := pctRight - textX
				barH := 2.5 * s
				barY := curY + rowH - 9.5*s
				barCol := pal.neutralBar
				switch {
				case dev.State == battery.StateFull:
					barCol = pal.success
				case dev.State == battery.StateCharging:
					barCol = pal.accent
				case dev.Level < 0 || dev.State == battery.StateSleeping || dev.State == battery.StateOffline:
					barCol = pal.sleepBar
				case effLvl <= 15:
					barCol = pal.critical
				case effLvl <= 30:
					barCol = pal.caution
				}
				c.FillRoundedRect(barX, barY, barW, barH, barH/2, pal.track)
				if effLvl > 0 {
					fillW := barW * (float32(effLvl) / 100.0)
					if fillW < barH {
						fillW = barH
					}
					c.FillRoundedRect(barX, barY, fillW, barH, barH/2, barCol)
				}

				// Drop target indicator while reordering
				if f.dragMoved && f.dragTarget == i && f.dragTarget != f.dragRow {
					indY := curY - 1*s
					if f.dragTarget > f.dragRow {
						indY = curY + rowH - 1*s
					}
					c.FillRoundedRect(rowX+4*s, indY, rowW-8*s, 2*s, 1*s, pal.accent)
				}
			}
			curY += pitch
		}
	}

	// === COMPACT NATIVE HEADER (42px) ===
	c.ClearRect(0, 0, w, headerH, pal.bg)
	logoSz := 13.5 * s
	c.DrawVyltLogo(padX, (headerH-logoSz)/2+0.5*s, logoSz, pal.accent, pal.accent)
	c.DrawTextAlpha("Segoe UI", "Vylt", padX+logoSz+7*s, 0, 90*s, headerH, 13*s, fwSemibold, pal.fg, dtLeft)

	// Native Segoe Fluent Refresh icon button on right
	refR := rectF{X: w - padX - 24*s, Y: (headerH - 28*s) / 2, W: 28 * s, H: 28 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "refresh", R: refR})
	if f.hoverID == "refresh" {
		c.FillRoundedRect(refR.X, refR.Y, refR.W, refR.H, 5*s, pal.hoverBg)
	}
	refCol := pal.muted
	if f.hoverID == "refresh" {
		refCol = pal.fg
	}
	if f.refreshing {
		refCol = pal.accent
	}
	if !c.DrawFluentGlyph(glyphRefresh, refR.X, refR.Y, refR.W, refR.H, 13*s, refCol) {
		rcx := refR.X + refR.W/2
		rcy := refR.Y + refR.H/2
		rr := 5.2 * s
		c.DrawArc(rcx, rcy, rr, -55, 290, 1.4*s, refCol)
		c.DrawLine(rcx+rr*0.58, rcy-rr*0.82, rcx+rr*0.95, rcy-rr*0.22, 1.35*s, refCol)
		c.DrawLine(rcx+rr*0.58, rcy-rr*0.82, rcx+rr*0.14, rcy-rr*0.55, 1.35*s, refCol)
	}

	// Full-bleed Windows 11 hairline divider
	c.FillRect(0, headerH-1, w, 1, pal.hairline)

	// === WINDOWS 11 QUICK SETTINGS FOOTER (44px, full-bleed recessed surface) ===
	footY := h - footerH
	c.ClearRect(0, footY, w, footerH, pal.bg)
	c.FillRect(0, footY, w, footerH, pal.footerBg)
	c.FillRect(0, footY, w, 1, pal.hairline)

	cfgR := rectF{X: padX - 6*s, Y: footY + 7*s, W: 118 * s, H: 30 * s}
	exitR := rectF{X: w - padX - 42*s, Y: footY + 7*s, W: 48 * s, H: 30 * s}

	f.hitAreas = append(f.hitAreas,
		hitArea{ID: "config", R: cfgR},
		hitArea{ID: "exit", R: exitR},
	)

	cfgCol := pal.muted
	if f.hoverID == "config" {
		c.FillRoundedRect(cfgR.X, cfgR.Y, cfgR.W, cfgR.H, 5*s, pal.hoverBg)
		cfgCol = pal.fg
	}
	if !c.DrawFluentGlyph(glyphSettings, padX-1*s, cfgR.Y, 16*s, cfgR.H, 13.5*s, cfgCol) {
		c.DrawGearIcon(padX+6*s, cfgR.Y+cfgR.H/2, 5.2*s, cfgCol)
	}
	c.DrawTextAlpha("Segoe UI", tr.Config, padX+20*s, cfgR.Y, cfgR.W-26*s, cfgR.H, 12*s, fwRegular, cfgCol, dtLeft)

	exitCol := pal.muted
	if f.hoverID == "exit" {
		c.FillRoundedRect(exitR.X, exitR.Y, exitR.W, exitR.H, 5*s, pal.dangerBg)
		exitCol = pal.critical
	}
	c.DrawTextAlpha("Segoe UI", tr.Quit, exitR.X, exitR.Y, exitR.W-6*s, exitR.H, 12*s, fwRegular, exitCol, dtRight)
}

func (f *Flyout) hitTest(x, y float32) string {
	for i := len(f.hitAreas) - 1; i >= 0; i-- {
		if f.hitAreas[i].contains(x, y) {
			return f.hitAreas[i].ID
		}
	}
	return ""
}

func (f *Flyout) handleClick(id string) {
	if strings.HasPrefix(id, "cfg:") {
		f.handleSettingsClick(id)
		return
	}
	switch id {
	case "refresh":
		f.refreshing = true
		procInvalidateRect.Call(f.hwnd, 0, 0)
		f.mgr.TriggerRefresh()
	case "config":
		f.settingsMode = true
		f.scrollY = 0
		f.hoverID = ""
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
	case "exit":
		f.Hide()
		if f.onQuit != nil {
			f.onQuit()
		}
	default:
		if strings.HasPrefix(id, "row:") {
			f.refreshing = true
			procInvalidateRect.Call(f.hwnd, 0, 0)
			f.mgr.TriggerRefresh()
		}
	}
}

func openConfigFile(path string) {
	verb, _ := syscall.UTF16PtrFromString("open")
	file, _ := syscall.UTF16PtrFromString(path)
	procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), 0, 0, swShow)
}

func (f *Flyout) showDeviceRowMenu(idx int) {
	devices, _ := f.mgr.Snapshot()
	if idx < 0 || idx >= len(devices) {
		return
	}
	dev := devices[idx]

	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	const (
		rowCmdPinBar = 2001
		rowCmdMute   = 2002
		rowCmdRename = 2003
		rowCmdHide   = 2004
	)

	appendItem := func(flags, id uintptr, text string) {
		if text == "" {
			procAppendMenuW.Call(menu, flags, id, 0)
			return
		}
		ptr, _ := syscall.UTF16PtrFromString(text)
		procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(ptr)))
	}

	barFlag := uintptr(mfString | mfUnchecked)
	if f.cfg.IsShownOnBar(dev.ID) {
		barFlag = mfString | mfChecked
	}
	muteFlag := uintptr(mfString | mfUnchecked)
	if f.cfg.IsAlertMuted(dev.ID) {
		muteFlag = mfString | mfChecked
	}

	tr := i18n.T()
	appendItem(barFlag, rowCmdPinBar, tr.ShowOnBar)
	appendItem(muteFlag, rowCmdMute, tr.MuteAlerts)
	appendItem(mfString, rowCmdRename, tr.RenameDots)
	appendItem(mfSeparator, 0, "")
	appendItem(mfString, rowCmdHide, tr.HideDevice)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))

	f.suppressHide = true
	cmd, _, _ := procTrackPopupMenu.Call(
		menu,
		tpmRightButton|tpmReturnCmd,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		f.hwnd,
		0,
	)
	procPostMessageW.Call(f.hwnd, wmNull, 0, 0)

	switch cmd {
	case rowCmdPinBar:
		_ = f.cfg.SetShownOnBar(dev.ID, !f.cfg.IsShownOnBar(dev.ID))
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
	case rowCmdMute:
		if f.cfg.IsAlertMuted(dev.ID) {
			_ = f.cfg.SetAlertOverride(dev.ID, 0)
		} else {
			_ = f.cfg.SetAlertOverride(dev.ID, -1)
		}
	case rowCmdRename:
		newName, ok := showRenameDialog(f.hInstance, dev.Name)
		if ok {
			_ = f.cfg.SetCustomName(dev.ID, newName)
			f.mgr.TriggerRefresh()
		}
		procSetForegroundWindow.Call(f.hwnd)
	case rowCmdHide:
		_ = f.cfg.SetHidden(dev.ID, true)
		f.mgr.TriggerRefresh()
	}
	f.suppressHide = false
}

func flyoutWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	f := activeFlyout
	if f == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}

	switch msg {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		f.paint()
		return 0
	case wmActivate:
		if (wParam&0xFFFF) == waInactive && !f.suppressHide {
			f.Hide()
		}
		return 0
	case wmKeyDown:
		if wParam == 0x1B { // VK_ESCAPE
			if f.settingsMode {
				f.settingsMode = false
				f.repositionAndResize(false)
				procInvalidateRect.Call(hwnd, 0, 0)
			} else {
				f.Hide()
			}
			return 0
		}
	case wmMouseMove:
		if !f.tracking {
			tme := trackMouseEventStruct{
				CbSize:    uint32(unsafe.Sizeof(trackMouseEventStruct{})),
				DwFlags:   tmeLeave,
				HwndTrack: hwnd,
			}
			procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			f.tracking = true
		}
		x := float32(int16(lParam & 0xFFFF))
		y := float32(int16((lParam >> 16) & 0xFFFF))

		if f.dragRow >= 0 {
			dy := y - f.dragStartY
			if dy > 7*f.scale || dy < -7*f.scale {
				f.dragMoved = true
			}
			if f.dragMoved {
				devices, _ := f.mgr.Snapshot()
				if len(devices) > 0 {
					listTop := (flyoutHeaderH + flyoutListPadTop) * f.scale
					pitch := flyoutRowPitch * f.scale
					target := int((y - listTop + f.scrollY) / pitch)
					if target < 0 {
						target = 0
					}
					if target >= len(devices) {
						target = len(devices) - 1
					}
					if target != f.dragTarget {
						f.dragTarget = target
						procInvalidateRect.Call(hwnd, 0, 0)
					}
				}
			}
			return 0
		}

		id := f.hitTest(x, y)
		if id != f.hoverID {
			f.hoverID = id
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
	case wmSetCursor:
		if f.hoverID != "" {
			cur, _, _ := procLoadCursorW.Call(0, idcHand)
			procSetCursor.Call(cur)
			return 1
		}
	case wmLButtonDown:
		x := float32(int16(lParam & 0xFFFF))
		y := float32(int16((lParam >> 16) & 0xFFFF))
		id := f.hitTest(x, y)
		if strings.HasPrefix(id, "row:") {
			var idx int
			if _, err := fmt.Sscanf(id, "row:%d", &idx); err == nil {
				f.dragRow = idx
				f.dragTarget = idx
				f.dragStartY = y
				f.dragMoved = false
				procSetCapture.Call(hwnd)
			}
		}
		return 0
	case wmLButtonUp:
		if f.dragRow >= 0 {
			procReleaseCapture.Call()
			from := f.dragRow
			to := f.dragTarget
			moved := f.dragMoved
			f.dragRow = -1
			f.dragTarget = -1
			f.dragMoved = false
			if moved {
				if from != to {
					f.mgr.Reorder(from, to)
				}
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
		}
		x := float32(int16(lParam & 0xFFFF))
		y := float32(int16((lParam >> 16) & 0xFFFF))
		id := f.hitTest(x, y)
		if id != "" {
			f.handleClick(id)
		}
		return 0
	case wmRButtonUp:
		x := float32(int16(lParam & 0xFFFF))
		y := float32(int16((lParam >> 16) & 0xFFFF))
		id := f.hitTest(x, y)
		if strings.HasPrefix(id, "row:") {
			var idx int
			if _, err := fmt.Sscanf(id, "row:%d", &idx); err == nil {
				f.showDeviceRowMenu(idx)
			}
		}
		return 0
	case wmMouseWheel:
		if f.maxScrollY > 0 {
			delta := int16((wParam >> 16) & 0xFFFF)
			f.scrollY -= float32(delta) * 0.35 * f.scale
			if f.scrollY < 0 {
				f.scrollY = 0
			}
			if f.scrollY > f.maxScrollY {
				f.scrollY = f.maxScrollY
			}
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
