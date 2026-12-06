//go:build windows

package ui

import (
	"fmt"
	"syscall"
	"unsafe"

	"vylt/internal/battery"
	"vylt/internal/config"
)

var (
	procFindWindowW                  = modUser32.NewProc("FindWindowW")
	procFindWindowExW                = modUser32.NewProc("FindWindowExW")
	procGetWindowRect                = modUser32.NewProc("GetWindowRect")
	procSetCapture                   = modUser32.NewProc("SetCapture")
	procReleaseCapture               = modUser32.NewProc("ReleaseCapture")
	procMonitorFromWindow            = modUser32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW              = modUser32.NewProc("GetMonitorInfoW")
	procGetDC                        = modUser32.NewProc("GetDC")
	procReleaseDC                    = modUser32.NewProc("ReleaseDC")
	procUpdateLayeredWindow          = modUser32.NewProc("UpdateLayeredWindow")
	procSHQueryUserNotificationState = modShell32.NewProc("SHQueryUserNotificationState")
	procSHAppBarMessage              = modShell32.NewProc("SHAppBarMessage")
)

const (
	wsExLayered    = 0x00080000
	wsExNoActivate = 0x08000000
	dwmwcpRoundSm  = 3

	ulwAlpha      = 0x00000002
	acSrcOver     = 0x00
	acSrcAlpha    = 0x01

	wmLButtonDown = 0x0201
	wmMButtonUp   = 0x0208

	swpNoSize = 0x0001
	swpNoMove = 0x0002

	timerWidgetSync = 10

	// SHQueryUserNotificationState values
	qunsBusy                 = 2
	qunsRunningD3DFullscreen = 3

	abmGetState             = 0x00000004
	absAutohide             = 0x00000001
	monitorDefaultToNearest = 0x00000002
)

type sizeWin struct {
	CX, CY int32
}

type blendFunction struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

type appBarData struct {
	CbSize           uint32
	Hwnd             uintptr
	UCallbackMessage uint32
	UEdge            uint32
	Rc               rect
	LParam           uintptr
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor rect
	RcWork    rect
	DwFlags   uint32
}

type TaskbarWidget struct {
	hwnd        uintptr
	mgr         *battery.Manager
	cfg         *config.Store
	onToggleFly func()
	onMenu      func()
	scale       float32
	hovered     bool
	tracking    bool
	enabled     bool
	hiddenFS    bool

	// Drag state for sliding horizontally along the taskbar
	dragging     bool
	dragMoved    bool
	dragStartPt  point
	dragStartWin int32
	curX         int32
	curY         int32
	curW         int32
	curH         int32
}

var activeWidget *TaskbarWidget

func newTaskbarWidget(hInstance uintptr, mgr *battery.Manager, cfg *config.Store, onToggleFly, onMenu func()) (*TaskbarWidget, error) {
	w := &TaskbarWidget{
		mgr:         mgr,
		cfg:         cfg,
		onToggleFly: onToggleFly,
		onMenu:      onMenu,
		scale:       1.0,
		enabled:     cfg.Get().TaskbarWidget,
	}
	activeWidget = w

	className, _ := syscall.UTF16PtrFromString("VyltTaskbarWidgetWnd")
	cursor, _, _ := procLoadCursorW.Call(0, idcHand)

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(widgetWndProc),
		HInstance:     hInstance,
		HCursor:       cursor,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title, _ := syscall.UTF16PtrFromString("Vylt Bar")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExNoActivate|wsExLayered,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 120, 32,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW taskbar widget failed: %w", err)
	}
	w.hwnd = hwnd
	w.applyStyling()

	// Sync position / fullscreen state every 600ms
	procSetTimer.Call(w.hwnd, timerWidgetSync, 600, 0)
	if w.enabled {
		w.SyncAndShow()
	}
	return w, nil
}

func (w *TaskbarWidget) applyStyling() {
	dark := int32(1)
	if isTaskbarLightTheme() {
		dark = 0
	}
	procDwmSetWindowAttribute.Call(w.hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)

	round := int32(dwmwcpRoundSm)
	procDwmSetWindowAttribute.Call(w.hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&round)), 4)

	// Blend border invisibly with Windows 11 taskbar (DWMWA_COLOR_NONE = 0xFFFFFFFE)
	noBorder := uint32(0xFFFFFFFE)
	procDwmSetWindowAttribute.Call(w.hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&noBorder)), 4)
}

func (w *TaskbarWidget) RefreshTheme() {
	w.applyStyling()
	if w.enabled {
		w.updateLayeredSurface()
	}
}

func (w *TaskbarWidget) SetEnabled(enabled bool) {
	w.enabled = enabled
	_ = w.cfg.SetTaskbarWidget(enabled)
	if !enabled {
		procShowWindow.Call(w.hwnd, swHide)
		return
	}
	w.SyncAndShow()
}

func (w *TaskbarWidget) ResetPosition() {
	_ = w.cfg.SetTaskbarWidgetX(-1)
	if w.enabled {
		w.SyncAndShow()
	}
}

func (w *TaskbarWidget) updateScale() {
	if procGetDpiForWindow.Find() == nil {
		dpi, _, _ := procGetDpiForWindow.Call(w.hwnd)
		if dpi >= 96 {
			w.scale = float32(dpi) / 96.0
			return
		}
	}
	w.scale = 1.0
}

func isFullscreenActive() bool {
	if procSHQueryUserNotificationState.Find() != nil {
		return false
	}
	var state uint32
	hr, _, _ := procSHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&state)))
	if hr != 0 {
		return false
	}
	return state == qunsBusy || state == qunsRunningD3DFullscreen
}

func isTaskbarAutoHidden(trayHwnd uintptr, trayRc rect, monRc rect) bool {
	var abd appBarData
	abd.CbSize = uint32(unsafe.Sizeof(abd))
	state, _, _ := procSHAppBarMessage.Call(abmGetState, uintptr(unsafe.Pointer(&abd)))
	if state&absAutohide == 0 {
		return false
	}
	// If taskbar is slid off any edge of its monitor, consider it hidden
	const tol = 6
	if trayRc.Top >= monRc.Bottom-tol || trayRc.Bottom <= monRc.Top+tol ||
		trayRc.Left >= monRc.Right-tol || trayRc.Right <= monRc.Left+tol {
		return true
	}
	return false
}

func (w *TaskbarWidget) taskbarDevicesToShow(devices []battery.DeviceBattery) []battery.DeviceBattery {
	var items []battery.DeviceBattery
	for _, d := range devices {
		if w.cfg != nil && !w.cfg.IsShownOnBar(d.ID) {
			continue
		}
		if d.EffectiveLevel() >= 0 {
			items = append(items, d)
			if len(items) >= 4 {
				break
			}
		}
	}
	return items
}

func (w *TaskbarWidget) isCompact() bool {
	return w.cfg != nil && w.cfg.Get().TaskbarCompact
}

func (w *TaskbarWidget) ToggleCompact() {
	if w.cfg == nil {
		return
	}
	_ = w.cfg.SetTaskbarCompact(!w.cfg.Get().TaskbarCompact)
	w.RefreshUI()
}

func (w *TaskbarWidget) computeSize(devices []battery.DeviceBattery) (int32, int32) {
	return w.computeSizeMode(devices, w.isCompact())
}

func (w *TaskbarWidget) computeSizeMode(devices []battery.DeviceBattery, compact bool) (int32, int32) {
	s := w.scale
	items := w.taskbarDevicesToShow(devices)

	height := int32(28 * s)
	padX := float32(8)
	logoW := float32(14)

	var widthLog float32
	if compact {
		widthLog = padX + logoW + 6 + 32 + padX
	} else if len(items) == 0 {
		widthLog = padX + logoW + 6 + 18 + padX
	} else {
		itemW := float32(46)
		gap := float32(10)
		widthLog = padX + logoW + 10 + float32(len(items))*itemW + float32(len(items)-1)*gap + padX
	}
	return int32(widthLog * s), height
}

// SyncAndShow positions the widget cleanly inside the Windows 11 taskbar,
// respecting fullscreen apps, auto-hide taskbar state, and multi-monitor bounds.
func (w *TaskbarWidget) SyncAndShow() {
	if !w.enabled {
		procShowWindow.Call(w.hwnd, swHide)
		return
	}

	if isFullscreenActive() {
		if !w.hiddenFS {
			w.hiddenFS = true
			procShowWindow.Call(w.hwnd, swHide)
		}
		return
	}

	w.updateScale()
	devices, _ := w.mgr.Snapshot()
	width, height := w.computeSize(devices)

	trayCls, _ := syscall.UTF16PtrFromString("Shell_TrayWnd")
	trayHwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(trayCls)), 0)
	if trayHwnd == 0 {
		return
	}

	var trayRc rect
	procGetWindowRect.Call(trayHwnd, uintptr(unsafe.Pointer(&trayRc)))
	trayH := trayRc.Bottom - trayRc.Top
	if trayH <= 0 {
		return
	}

	// Determine the monitor hosting Shell_TrayWnd (supports multi-monitor and auto-hide taskbar)
	monRc := trayRc
	hMon, _, _ := procMonitorFromWindow.Call(trayHwnd, monitorDefaultToNearest)
	if hMon != 0 {
		var mi monitorInfo
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		if ok, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			monRc = mi.RcMonitor
			if isTaskbarAutoHidden(trayHwnd, trayRc, monRc) {
				w.hiddenFS = true
				procShowWindow.Call(w.hwnd, swHide)
				return
			}
		}
	}
	w.hiddenFS = false

	y := trayRc.Top + (trayH-height)/2

	var x int32
	savedX := w.cfg.Get().TaskbarWidgetX
	if savedX >= 0 {
		x = int32(savedX)
	} else {
		notifyCls, _ := syscall.UTF16PtrFromString("TrayNotifyWnd")
		notifyHwnd, _, _ := procFindWindowExW.Call(trayHwnd, 0, uintptr(unsafe.Pointer(notifyCls)), 0)
		margin := int32(8 * w.scale)
		if notifyHwnd != 0 {
			var notifyRc rect
			procGetWindowRect.Call(notifyHwnd, uintptr(unsafe.Pointer(&notifyRc)))
			x = notifyRc.Left - width - margin
		} else {
			x = trayRc.Right - width - int32(180*w.scale)
		}
	}

	// Clamp cleanly inside monitor & taskbar horizontal bounds
	minX := trayRc.Left + 6
	maxX := trayRc.Right - width - 6
	if monRc.Left+6 > minX {
		minX = monRc.Left + 6
	}
	if monRc.Right-width-6 < maxX {
		maxX = monRc.Right - width - 6
	}
	if x < minX {
		x = minX
	}
	if x > maxX {
		x = maxX
	}

	w.curX = x
	w.curY = y
	w.curW = width
	w.curH = height

	procSetWindowPos.Call(
		w.hwnd,
		hwndTopmost,
		uintptr(x), uintptr(y), uintptr(width), uintptr(height),
		swpNoActivate|swpShowWindow,
	)
	w.updateLayeredSurface()
}

func (w *TaskbarWidget) RefreshUI() {
	if !w.enabled {
		return
	}
	w.SyncAndShow()
}

func (w *TaskbarWidget) updateLayeredSurface() {
	if w.hwnd == 0 || w.curW <= 0 || w.curH <= 0 {
		return
	}
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return
	}
	defer procReleaseDC.Call(0, screenDC)

	c := newCanvas(screenDC, int(w.curW), int(w.curH))
	if c == nil {
		return
	}
	defer c.Close()

	devices, _ := w.mgr.Snapshot()
	w.renderToCanvas(c, devices, isTaskbarLightTheme(), w.isCompact())
	c.PremultiplyAlpha()

	ptDst := point{X: w.curX, Y: w.curY}
	sz := sizeWin{CX: w.curW, CY: w.curH}
	ptSrc := point{X: 0, Y: 0}
	bf := blendFunction{
		BlendOp:             acSrcOver,
		BlendFlags:          0,
		SourceConstantAlpha: 255,
		AlphaFormat:         acSrcAlpha,
	}
	procUpdateLayeredWindow.Call(
		w.hwnd,
		screenDC,
		uintptr(unsafe.Pointer(&ptDst)),
		uintptr(unsafe.Pointer(&sz)),
		c.hdc,
		uintptr(unsafe.Pointer(&ptSrc)),
		0,
		uintptr(unsafe.Pointer(&bf)),
		ulwAlpha,
	)
}

func (w *TaskbarWidget) paint() {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc != 0 {
		procEndPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))
	}
	w.updateLayeredSurface()
}

func (w *TaskbarWidget) renderToCanvas(c *canvas, devices []battery.DeviceBattery, lightTaskbar bool, compact bool) {
	s := w.scale
	if s <= 0 {
		s = 1.0
	}
	cw := float32(c.w)
	ch := float32(c.h)

	pal := flyoutPalette(lightTaskbar, false)
	fg := pal.fg
	muted := pal.muted
	accent := pal.accent
	fullGreen := pal.success
	hoverPill := rgbaCol(255, 255, 255, 20)
	hitAlpha := rgbaCol(255, 255, 255, 1) // 1/255 alpha keeps transparent surface clickable
	if lightTaskbar {
		hoverPill = rgbaCol(0, 0, 0, 14)
		hitAlpha = rgbaCol(0, 0, 0, 1)
	}

	c.Clear(rgbaCol(0, 0, 0, 0))
	if w.hovered {
		c.FillRoundedRect(0, 0, cw, ch, 5*s, hoverPill)
	} else {
		c.FillRoundedRect(0, 0, cw, ch, 5*s, hitAlpha)
	}

	padX := 8 * s
	logoSz := 13 * s
	items := w.taskbarDevicesToShow(devices)

	if compact {
		lowest, charging := battery.LowestEffectiveLevel(items)
		lCol := accent
		txtCol := fg
		if lowest < 0 {
			lCol = muted
			txtCol = muted
		} else if charging {
			txtCol = accent
		} else if lowest <= 15 {
			lCol = pal.critical
			txtCol = pal.critical
		} else if lowest <= 30 {
			lCol = pal.caution
		}
		c.DrawVyltLogo(padX, (ch-logoSz)/2, logoSz, lCol, lCol)

		pctTxt := "—"
		if lowest >= 0 {
			pctTxt = fmt.Sprintf("%d%%", lowest)
		}
		c.DrawTextAlpha("Segoe UI", pctTxt, padX+logoSz+6*s, 0, 36*s, ch, 12.2*s, fwSemibold, txtCol, dtLeft)
		return
	}

	c.DrawVyltLogo(padX, (ch-logoSz)/2, logoSz, accent, accent)
	curX := padX + logoSz + 10*s

	if len(items) == 0 {
		c.DrawTextAlpha("Segoe UI", "—", curX, 0, 18*s, ch, 12.2*s, fwMedium, muted, dtCenter)
		return
	}

	itemW := 48 * s
	gap := 8 * s
	iconBox := 15 * s

	for _, dev := range items {
		effLvl := dev.EffectiveLevel()

		iconCol := fg
		if dev.State == battery.StateCharging {
			iconCol = accent
		} else if dev.State == battery.StateFull {
			iconCol = fullGreen
		} else if effLvl <= 15 && dev.State == battery.StateDischarging {
			iconCol = pal.critical
		} else if effLvl <= 30 && dev.State == battery.StateDischarging {
			iconCol = pal.caution
		} else if dev.Level < 0 {
			iconCol = muted
		}
		c.DrawFluentDeviceIcon(dev.Type, curX, (ch-iconBox)/2, iconBox, 13.5*s, iconCol)

		pctTxt := fmt.Sprintf("%d%%", effLvl)
		txtCol := fg
		if effLvl <= 15 && dev.State == battery.StateDischarging {
			txtCol = pal.critical
		} else if dev.Level < 0 {
			txtCol = muted
		}
		c.DrawTextAlpha("Segoe UI", pctTxt, curX+iconBox+3*s, 0, itemW-iconBox-3*s, ch, 12*s, fwMedium, txtCol, dtLeft)
		if dev.State == battery.StateFull {
			if !c.DrawFluentGlyph(glyphCheck, curX+itemW-9*s, (ch-10*s)/2, 10*s, 10*s, 9.5*s, fullGreen) {
				c.DrawCheckIcon(curX+itemW-8*s, (ch-9*s)/2, 9*s, fullGreen)
			}
		} else if dev.State == battery.StateCharging {
			if !c.DrawFluentGlyph(glyphBolt, curX+itemW-9*s, (ch-10*s)/2, 10*s, 10*s, 9.5*s, accent) {
				c.DrawBoltIcon(curX+itemW-8*s, (ch-9*s)/2, 9*s, accent)
			}
		}
		curX += itemW + gap
	}
}

func widgetWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	w := activeWidget
	if w == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}

	switch msg {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		w.paint()
		return 0
	case wmMouseMove:
		if !w.tracking {
			tme := trackMouseEventStruct{
				CbSize:    uint32(unsafe.Sizeof(trackMouseEventStruct{})),
				DwFlags:   tmeLeave,
				HwndTrack: hwnd,
			}
			procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			w.tracking = true
			w.hovered = true
			w.updateLayeredSurface()
		}
		if w.dragging {
			var pt point
			procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
			dx := pt.X - w.dragStartPt.X
			if dx > 5 || dx < -5 {
				w.dragMoved = true
			}
			if w.dragMoved {
				newX := w.dragStartWin + dx
				w.curX = newX
				procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(newX), uintptr(w.curY), 0, 0, swpNoSize|swpNoActivate)
			}
		}
		return 0
	case wmMouseLeave:
		w.tracking = false
		w.hovered = false
		w.updateLayeredSurface()
		return 0
	case wmLButtonDown:
		var pt point
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		w.dragging = true
		w.dragMoved = false
		w.dragStartPt = pt
		w.dragStartWin = w.curX
		procSetCapture.Call(hwnd)
		return 0
	case wmLButtonUp:
		if w.dragging {
			procReleaseCapture.Call()
			w.dragging = false
			if w.dragMoved {
				_ = w.cfg.SetTaskbarWidgetX(int(w.curX))
				return 0
			}
		}
		if w.onToggleFly != nil {
			w.onToggleFly()
		}
		return 0
	case wmMButtonUp:
		// Middle-click quickly switches between All Active and Ultra-Compact mode
		w.ToggleCompact()
		return 0
	case wmRButtonUp:
		if w.onMenu != nil {
			w.onMenu()
		}
		return 0
	case wmTimer:
		if wParam == timerWidgetSync && !w.dragging {
			w.SyncAndShow()
		}
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
