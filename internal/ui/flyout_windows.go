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

	procDwmSetWindowAttribute = modDwmapi.NewProc("DwmSetWindowAttribute")
	procShellNotifyIconW      = modShell32.NewProc("Shell_NotifyIconW")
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
	dwmwcpRound                 = 2
)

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
	pal := flyoutPalette(isAppsLightTheme())
	dark := pal.dwmDark
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)

	round := int32(dwmwcpRound)
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&round)), 4)

	border := pal.dwmBdr
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&border)), 4)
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
	headerH := float32(46)
	footerH := float32(40)
	padV := float32(12)

	var bodyH float32
	if numDevices == 0 {
		bodyH = 74
	} else {
		bodyH = float32(numDevices) * 58
	}

	totalLogicalH = headerH + padV + bodyH + footerH
	maxLogicalH := float32(440)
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

	width := int32(308 * s)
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
		f.renderToCanvas(c, devices, lastScan, autostart.IsEnabled(), cCfg.LowBatteryAlert, cCfg.LowBatteryPercent, cCfg.TaskbarWidget, isAppsLightTheme())
	}
	c.BlitTo(hdc)
}

func quietMeta(d battery.DeviceBattery, now time.Time) string {
	tr := i18n.T()
	eta := battery.FormatETA(d.EstMinutes)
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
		if eta != "" {
			parts = append(parts, eta)
		}
		if since != "" {
			parts = append(parts, since)
		}
		return strings.Join(parts, " · ")
	case battery.StateSleeping:
		if d.LastKnown >= 0 {
			parts := []string{tr.Standby}
			if eta != "" {
				parts = append(parts, eta)
			}
			if since != "" {
				parts = append(parts, since)
			}
			return strings.Join(parts, " · ")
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
		return tr.NoReading
	}
}

// renderToCanvas implements an ultra-minimalist, distraction-free surface:
// generous margins, zero cards, zero icon boxes, whisper-thin 2px charge lines, quiet footer controls.
func (f *Flyout) renderToCanvas(c *canvas, devices []battery.DeviceBattery, lastScan time.Time, autoOn, alertOn bool, lowPct int, barOn bool, lightTheme bool) {
	s := f.scale
	if s <= 0 {
		s = 1.0
	}
	w := float32(c.w)
	h := float32(c.h)
	f.hitAreas = f.hitAreas[:0]

	pal := flyoutPalette(lightTheme)
	bg := pal.bg
	hoverBg := pal.hoverBg
	hairline := pal.hairline
	trackCol := pal.track
	fg := pal.fg
	muted := pal.muted
	faint := pal.faint
	cyan := pal.accent

	c.Clear(bg)

	padX := 20 * s

	// === HEADER (quiet, 46px) ===
	headerH := 46 * s
	logoSz := 16 * s
	c.DrawVyltLogo(padX-1*s, (headerH-logoSz)/2+1*s, logoSz, pal.logo1, pal.logo2)
	c.DrawTextFace("Segoe UI", "Vylt", padX+logoSz+7*s, 0, 90*s, headerH, 14*s, fwSemibold, fg, dtLeft)

	// Single quiet refresh icon on the right (no box, no border)
	refR := rectF{X: w - padX - 24*s, Y: (headerH - 24*s) / 2, W: 24 * s, H: 24 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "refresh", R: refR})
	refCol := muted
	if f.hoverID == "refresh" {
		refCol = fg
	}
	if f.refreshing {
		refCol = cyan
	}
	rcx := refR.X + refR.W/2
	rcy := refR.Y + refR.H/2
	rr := 5.5 * s
	c.DrawArc(rcx, rcy, rr, -55, 290, 1.45*s, refCol)
	c.DrawLine(rcx+rr*0.58, rcy-rr*0.82, rcx+rr*0.95, rcy-rr*0.22, 1.4*s, refCol)
	c.DrawLine(rcx+rr*0.58, rcy-rr*0.82, rcx+rr*0.14, rcy-rr*0.55, 1.4*s, refCol)

	c.FillRect(padX, headerH-1, w-padX*2, 1, hairline)

	// === DEVICE ROWS (zero cards, pure whitespace & 2px line) ===
	footerH := 40 * s
	listTop := headerH + 6*s
	listBottom := h - footerH

	tr := i18n.T()
	if len(devices) == 0 {
		c.DrawTextFace("Segoe UI", tr.NoDevices, padX, listTop+18*s, w-padX*2, 20*s, 13*s, fwRegular, muted, dtLeft)
	} else {
		rowH := 58 * s
		curY := listTop - f.scrollY
		refNow := lastScan
		if refNow.IsZero() {
			refNow = time.Now()
		}

		for i, dev := range devices {
			if curY+rowH >= listTop-4 && curY <= listBottom+4 {
				rowR := rectF{X: 0, Y: curY, W: w, H: rowH}
				rowID := fmt.Sprintf("row:%d", i)
				f.hitAreas = append(f.hitAreas, hitArea{ID: rowID, R: rowR})

				if (f.dragMoved && f.dragRow == i) || (!f.dragMoved && f.hoverID == rowID) {
					c.FillRect(0, curY, w, rowH, hoverBg)
				}

				effLvl := dev.EffectiveLevel()
				accent := batteryAccent(effLvl, dev.State)

				// Top row: Name (left) + crisp tabular % (right)
				pctW := 54 * s
				nameW := w - padX*2 - pctW - 8*s
				c.DrawTextFace("Segoe UI", dev.Name, padX, curY+11*s, nameW, 19*s, 13.5*s, fwRegular, fg, dtLeft)

				pctStr := "—"
				if effLvl >= 0 {
					pctStr = fmt.Sprintf("%d%%", effLvl)
				}
				pctCol := fg
				if effLvl >= 0 && effLvl <= 20 && dev.State == battery.StateDischarging {
					pctCol = accent
				} else if dev.State == battery.StateCharging {
					pctCol = cyan
				} else if dev.Level < 0 {
					pctCol = muted
				}
				c.DrawTextFace("Cascadia Mono", pctStr, w-padX-pctW, curY+10*s, pctW, 20*s, 14.5*s, fwSemibold, pctCol, dtRight)

				// Quiet meta caption (only if relevant)
				meta := quietMeta(dev, refNow)
				if meta != "" {
					c.DrawTextFace("Segoe UI", meta, padX, curY+30*s, nameW+pctW, 14*s, 11*s, fwRegular, faint, dtLeft)
				}

				// Whisper-thin 2px progress line
				barY := curY + rowH - 10*s
				barW := w - padX*2
				barH := 2.2 * s
				c.FillRoundedRect(padX, barY, barW, barH, barH/2, trackCol)
				if effLvl > 0 {
					fillW := barW * (float32(effLvl) / 100.0)
					if fillW < 3*s {
						fillW = 3 * s
					}
					c.FillRoundedRect(padX, barY, fillW, barH, barH/2, accent)
				}

				// Crisp cyan drop indicator line while dragging to reorder
				if f.dragMoved && f.dragTarget == i && f.dragTarget != f.dragRow {
					indY := curY
					if f.dragTarget > f.dragRow {
						indY = curY + rowH - 2*s
					}
					c.FillRect(padX, indY, w-padX*2, 2*s, cyan)
				}
			}
			curY += rowH
		}
	}

	// === ULTRA-QUIET FOOTER (40px) ===
	footY := h - footerH
	c.FillRect(0, footY, w, footerH, bg)
	c.FillRect(padX, footY, w-padX*2, 1, hairline)

	// Minimal inline text controls with tiny 4px status dot
	barR := rectF{X: padX, Y: footY + 6*s, W: 54 * s, H: footerH - 12*s}
	autoR := rectF{X: barR.X + barR.W + 10*s, Y: footY + 6*s, W: 60 * s, H: footerH - 12*s}
	cfgR := rectF{X: autoR.X + autoR.W + 10*s, Y: footY + 6*s, W: 48 * s, H: footerH - 12*s}
	exitR := rectF{X: w - padX - 34*s, Y: footY + 6*s, W: 34 * s, H: footerH - 12*s}

	f.hitAreas = append(f.hitAreas,
		hitArea{ID: "bar", R: barR},
		hitArea{ID: "autostart", R: autoR},
		hitArea{ID: "config", R: cfgR},
		hitArea{ID: "exit", R: exitR},
	)

	f.drawQuietToggle(c, barR, tr.Bar, barOn, f.hoverID == "bar", cyan, fg, muted, faint)
	f.drawQuietToggle(c, autoR, tr.Startup, autoOn, f.hoverID == "autostart", cyan, fg, muted, faint)

	cfgCol := muted
	if f.hoverID == "config" {
		cfgCol = fg
	}
	c.DrawTextFace("Segoe UI", tr.Config, cfgR.X, cfgR.Y, cfgR.W, cfgR.H, 11.5*s, fwRegular, cfgCol, dtLeft)

	exitCol := faint
	if f.hoverID == "exit" {
		exitCol = rgb(239, 68, 68)
	}
	c.DrawTextFace("Segoe UI", tr.Quit, exitR.X, exitR.Y, exitR.W, exitR.H, 11.5*s, fwRegular, exitCol, dtRight)
}

func (f *Flyout) drawQuietToggle(c *canvas, r rectF, label string, on, hovered bool, accent, fg, muted, faint rgba) {
	s := f.scale
	dotCol := faint
	txtCol := muted
	if on {
		dotCol = accent
		txtCol = fg
	} else if hovered {
		txtCol = fg
	}
	c.FillCircle(r.X+3*s, r.Y+r.H/2, 2.4*s, dotCol)
	c.DrawTextFace("Segoe UI", label, r.X+10*s, r.Y, r.W-10*s, r.H, 11.5*s, fwRegular, txtCol, dtLeft)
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
	case "bar":
		if f.onToggleWidget != nil {
			f.onToggleWidget()
		}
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
	case "autostart":
		_ = autostart.SetEnabled(!autostart.IsEnabled())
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
		rowCmdRename = 2002
		rowCmdHide   = 2003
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

	tr := i18n.T()
	appendItem(barFlag, rowCmdPinBar, tr.ShowOnBar)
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
					listTop := 52 * f.scale
					rowH := 58 * f.scale
					target := int((y - listTop + f.scrollY) / rowH)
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
