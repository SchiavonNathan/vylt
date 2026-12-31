//go:build windows

package ui

import (
	"fmt"
	"syscall"
	"unsafe"

	"vylt/internal/config"
)

var (
	procGetForegroundWindow      = modUser32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId = modUser32.NewProc("GetWindowThreadProcessId")
	procGetCurrentProcessId      = modKernel.NewProc("GetCurrentProcessId")
)

const (
	idcSizeWE = 32644
	idcSizeNS = 32645
)

// createTaskbarOverlayWindow creates a standard borderless, non-activating, per-pixel layered
// popup window used by Vylt's Battery, Media, and Hardware taskbar widgets.
func createTaskbarOverlayWindow(className *uint16, title string, w, h int32, hInstance uintptr) (uintptr, error) {
	tPtr, _ := syscall.UTF16PtrFromString(title)
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExNoActivate|wsExLayered,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(tPtr)),
		wsPopup,
		0, 0, uintptr(w), uintptr(h),
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return 0, fmt.Errorf("CreateWindowExW %s failed: %w", title, err)
	}
	return hwnd, nil
}

// applyTaskbarWidgetDWMStyling configures Windows 11 DWM attributes for a taskbar overlay window
// (immersive dark/light hint, disabled DWM non-client frame/rounding so transparent taskbars never
// display a phantom rectangular DWM drop shadow, invisible border, peek/transition exemptions).
func applyTaskbarWidgetDWMStyling(hwnd uintptr, cfg *config.Store) {
	if hwnd == 0 {
		return
	}
	dark := int32(1)
	if isEffectiveTaskbarLightTheme(cfg) {
		dark = 0
	}
	procDwmSetWindowAttribute.Call(hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)

	// Suppress DWM non-client rendering & corner rounding on WS_EX_LAYERED widgets:
	// Vylt draws its own SDF-antialiased rounded pills; DWMWCP_ROUNDSMALL causes DWM to render
	// a visible rectangular drop-shadow box around transparent taskbar widgets (TranslucentTB/Windhawk).
	ncDisabled := int32(dwmncrpDisabled)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaNCRenderingPolicy, uintptr(unsafe.Pointer(&ncDisabled)), 4)

	noRound := int32(dwmwcpDoNotRound)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&noRound)), 4)

	// Blend border invisibly with Windows 11 taskbar (DWMWA_COLOR_NONE = 0xFFFFFFFE)
	noBorder := uint32(0xFFFFFFFE)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&noBorder)), 4)
	applyTaskbarOverlayDWM(hwnd)
}

// presentLayeredCanvas allocates an offscreen 32-bit RGBA canvas, invokes drawFn to paint it,
// premultiplies alpha, and pushes it cleanly to a layered taskbar widget via UpdateLayeredWindow.
func presentLayeredCanvas(hwnd uintptr, x, y, w, h int32, drawFn func(c *canvas)) {
	presentLayeredCanvasAlpha(hwnd, x, y, w, h, 255, drawFn)
}

// presentLayeredCanvasAlpha is like presentLayeredCanvas with an additional constant alpha (0..255).
func presentLayeredCanvasAlpha(hwnd uintptr, x, y, w, h int32, constAlpha uint8, drawFn func(c *canvas)) {
	if hwnd == 0 || w <= 0 || h <= 0 || drawFn == nil {
		return
	}
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return
	}
	defer procReleaseDC.Call(0, screenDC)

	c := newCanvas(screenDC, int(w), int(h))
	if c == nil {
		return
	}
	defer c.Close()

	drawFn(c)
	c.PremultiplyAlpha()

	ptDst := point{X: x, Y: y}
	sz := sizeWin{CX: w, CY: h}
	ptSrc := point{X: 0, Y: 0}
	bf := blendFunction{
		BlendOp:             acSrcOver,
		BlendFlags:          0,
		SourceConstantAlpha: constAlpha,
		AlphaFormat:         acSrcAlpha,
	}
	procUpdateLayeredWindow.Call(
		hwnd,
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

// beginTrackMouseLeave arms Win32 WM_MOUSELEAVE tracking on hwnd.
func beginTrackMouseLeave(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	tme := trackMouseEventStruct{
		CbSize:    uint32(unsafe.Sizeof(trackMouseEventStruct{})),
		DwFlags:   tmeLeave,
		HwndTrack: hwnd,
	}
	procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
}

// setTaskbarWidgetCursor sets the active Win32 cursor for a taskbar widget:
// directional drag arrows while actively sliding, hand cursor otherwise.
func setTaskbarWidgetCursor(dragging, dragMoved, vertical bool) {
	var id uintptr = idcHand
	if dragging && dragMoved {
		if vertical {
			id = idcSizeNS
		} else {
			id = idcSizeWE
		}
	}
	cur, _, _ := procLoadCursorW.Call(0, id)
	if cur != 0 {
		procSetCursor.Call(cur)
	}
}

// drawTaskbarDragFrame draws an elevated translucent pill with a crisp accent outline
// while the user is actively dragging a taskbar widget, making its footprint unmistakable.
func drawTaskbarDragFrame(c *canvas, lightTaskbar bool, s float32) {
	if c == nil {
		return
	}
	if s <= 0 {
		s = 1.0
	}
	cw := float32(c.w)
	ch := float32(c.h)
	bg := rgbaCol(56, 189, 248, 34)
	bdr := rgbaCol(56, 189, 248, 175)
	if lightTaskbar {
		bg = rgbaCol(2, 132, 199, 26)
		bdr = rgbaCol(2, 132, 199, 170)
	}
	c.FillRoundedRect(0.5, 0.5, cw-1, ch-1, 8*s, bg)
	c.StrokeRoundedRect(0.5, 0.5, cw-1, ch-1, 8*s, 1.35*s, bdr)
}

func isDesktopOrShellWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return true
	}
	var buf [64]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return false
	}
	cls := syscall.UTF16ToString(buf[:n])
	switch cls {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "Windows.UI.Core.CoreWindow":
		return true
	}
	return false
}

// isRectFullscreenOnMonitor reports whether winRc covers all four edges of monRc.
func isRectFullscreenOnMonitor(winRc, monRc rect) bool {
	if monRc.Right <= monRc.Left || monRc.Bottom <= monRc.Top {
		return false
	}
	return winRc.Left <= monRc.Left+1 &&
		winRc.Top <= monRc.Top+1 &&
		winRc.Right >= monRc.Right-1 &&
		winRc.Bottom >= monRc.Bottom-1
}

// isMonitorFullscreen reports whether the specific monitor (monH, monRc) is currently covered
// by a fullscreen application (games, borderless fullscreen, fullscreen video). Unlike the global
// SHQueryUserNotificationState check, this only hides widgets on the monitor that is actually
// fullscreen so secondary monitors remain visible in multi-monitor setups.
func isMonitorFullscreen(monH uintptr, monRc rect, isPrimary bool) bool {
	fg, _, _ := procGetForegroundWindow.Call()
	if fg == 0 {
		// Rare exclusive D3D edge case with no foreground HWND: fall back to global state on primary only
		return isPrimary && isFullscreenActive()
	}
	if !isWinVisible(fg) || isDesktopOrShellWindow(fg) {
		return false
	}
	var fgPID uint32
	procGetWindowThreadProcessId.Call(fg, uintptr(unsafe.Pointer(&fgPID)))
	ownPID, _, _ := procGetCurrentProcessId.Call()
	if fgPID != 0 && uint32(ownPID) == fgPID {
		return false
	}

	fgMon, _, _ := procMonitorFromWindow.Call(fg, monitorDefaultToNearest)
	if monH != 0 && fgMon != 0 && fgMon != monH {
		return false
	}

	var fgRc rect
	procGetWindowRect.Call(fg, uintptr(unsafe.Pointer(&fgRc)))
	if isRectFullscreenOnMonitor(fgRc, monRc) {
		return true
	}
	return false
}

// taskbarDragState holds shared mouse-drag state embedded in Battery, Media, and Hardware
// taskbar widgets and their multi-monitor peer windows.
type taskbarDragState struct {
	dragging     bool
	dragMoved    bool
	dragStartPt  point
	dragStartWin int32
}

// beginDrag starts a mouse-captured drag along the taskbar's primary axis when unlocked.
func (d *taskbarDragState) beginDrag(hwnd uintptr, curX, curY int32, edge taskbarEdge, locked bool) {
	if locked || hwnd == 0 {
		return
	}
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	d.dragging = true
	d.dragMoved = false
	d.dragStartPt = pt
	if edge.isVertical() {
		d.dragStartWin = curY
	} else {
		d.dragStartWin = curX
	}
	procSetCapture.Call(hwnd)
}

// cancelDrag clears drag state on WM_CAPTURECHANGED and reports whether the widget had moved.
func (d *taskbarDragState) cancelDrag() bool {
	if !d.dragging {
		return false
	}
	wasMoved := d.dragMoved
	d.dragging = false
	d.dragMoved = false
	return wasMoved
}

// stepDrag updates a dragged widget's position along the taskbar axis with live obstacle/sibling
// snapping. Returns (moved, justStarted) so the caller can trigger a one-time drag-frame redraw.
func (d *taskbarDragState) stepDrag(widgetKey string, hwnd, taskbarHwnd uintptr, curX, curY *int32, curW, curH int32, edge taskbarEdge, scale float32, locked bool) (moved, justStarted bool) {
	if locked || !d.dragging {
		return false, false
	}
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	vert := edge.isVertical()
	delta := pt.X - d.dragStartPt.X
	if vert {
		delta = pt.Y - d.dragStartPt.Y
	}
	if !d.dragMoved {
		absD := delta
		if absD < 0 {
			absD = -absD
		}
		if absD < 5 {
			return false, false
		}
		d.dragMoved = true
		justStarted = true
		setTaskbarWidgetCursor(true, true, vert)
	}
	extent := curW
	if vert {
		extent = curH
	}
	newPos := d.dragStartWin + delta
	if tb, ok := findTaskbarForHwnd(taskbarHwnd); ok {
		bounds := probeTaskbarSafeBoundsEx(tb, extent, scale, true)
		sibs := siblingSpansForTaskbar(widgetKey, tb.Hwnd, vert)
		newPos = snapTaskbarDragMulti(newPos, extent, bounds, sibs, scale)
	}
	if vert {
		*curY = newPos
	} else {
		*curX = newPos
	}
	procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(*curX), uintptr(*curY), 0, 0, swpNoSize|swpNoActivate)
	return true, justStarted
}

// endDrag finishes an active drag, releases mouse capture, persists the new taskbar coordinate
// and DPI-resilient anchor, and coordinates sibling widgets. Returns true if a drag occurred.
func (d *taskbarDragState) endDrag(
	widgetKey string,
	targetIndex int,
	isPrimary bool,
	taskbarHwnd uintptr,
	curX, curY, curW, curH int32,
	edge taskbarEdge,
	scale float32,
	saveX func(int, bool, int) error,
	saveAnchor func(int, config.WidgetAnchor) error,
	onDragged func(),
) bool {
	if !d.dragging {
		return false
	}
	wasDrag := d.dragMoved
	d.dragging = false
	d.dragMoved = false
	procReleaseCapture.Call()
	if !wasDrag {
		return false
	}
	vert := edge.isVertical()
	setTaskbarWidgetCursor(false, false, vert)
	if onDragged != nil {
		onDragged()
	}
	pos, ext := curX, curW
	if vert {
		pos, ext = curY, curH
	}
	if saveX != nil {
		_ = saveX(targetIndex, isPrimary, int(pos))
	}
	if saveAnchor != nil {
		if tb, ok := findTaskbarForHwnd(taskbarHwnd); ok {
			bounds := probeTaskbarSafeBoundsEx(tb, ext, scale, true)
			_ = saveAnchor(targetIndex, encodeWidgetAnchor(pos, bounds, scale))
		}
	}
	coordinateTaskbarWidgets(widgetKey)
	return true
}

// resolveTaskbarSlotLayout computes deterministic, collision-free taskbar coordinates for a widget
// window against Windows icons and strictly higher-priority sibling widgets, compacting in place
// inside the widget's preferred taskbar zone before ever crossing Windows taskbar icons.
func resolveTaskbarSlotLayout(
	widgetKey string,
	target taskbarTarget,
	newScale float32,
	canAutoCompact bool,
	sizeFull func() (int32, int32),
	sizeCompact func() (int32, int32),
	defaultXY func(w, h int32) (int32, int32),
	posPreset string,
	savedPos int,
	hasSaved bool,
	anchor config.WidgetAnchor,
	hasAnchor bool,
) (x, y, width, height int32, autoComp bool) {
	vert := target.isVertical()
	sibs := higherPrioritySiblingSpansForTaskbar(widgetKey, target.Hwnd, vert)

	fw, fh := sizeFull()
	fullExt := fw
	if vert {
		fullExt = fh
	}
	boundsFull := probeTaskbarSafeBounds(target, fullExt, newScale)
	defXFull, defYFull := defaultXY(fw, fh)

	var cw, ch, compExt int32
	var boundsComp taskbarSafeBounds
	var defXComp, defYComp int32
	allowComp := canAutoCompact && sizeCompact != nil
	if allowComp {
		cw, ch = sizeCompact()
		compExt = cw
		if vert {
			compExt = ch
		}
		boundsComp = probeTaskbarSafeBounds(target, compExt, newScale)
		defXComp, defYComp = defaultXY(cw, ch)
	}

	var defPosFull, defPosComp int32
	if vert {
		defPosFull, defPosComp = defYFull, defYComp
	} else {
		defPosFull, defPosComp = defXFull, defXComp
	}

	pos, _, autoComp := resolveTaskbarAxisPlacement(
		fullExt,
		compExt,
		allowComp,
		boundsFull,
		boundsComp,
		defPosFull,
		defPosComp,
		posPreset,
		savedPos,
		hasSaved,
		anchor,
		hasAnchor,
		sibs,
		newScale,
	)

	if autoComp {
		width, height = cw, ch
		if vert {
			x, y = defXComp, pos
		} else {
			x, y = pos, defYComp
		}
	} else {
		width, height = fw, fh
		if vert {
			x, y = defXFull, pos
		} else {
			x, y = pos, defYFull
		}
	}
	return x, y, width, height, autoComp
}

// taskbarWindowSlot pointers let syncTaskbarWindowSlot update either a main widget or a peer window identically.
type taskbarWindowSlot struct {
	hwnd        uintptr
	monitorH    *uintptr
	taskbarHwnd *uintptr
	targetIndex *int
	isPrimary   *bool
	edge        *taskbarEdge
	scale       *float32
	curX        *int32
	curY        *int32
	curW        *int32
	curH        *int32
	autoCompact *bool
	hiddenFS    *bool
}

// syncTaskbarWindowSlot synchronizes one layered taskbar overlay window (main or peer) against
// target, handling fullscreen/auto-hide suppression, DPI scaling, layout, owner binding,
// conditional surface redraw, and Z-order positioning. Returns true when window geometry or
// visibility changed so callers can cascade layout to lower-priority sibling widgets immediately.
func syncTaskbarWindowSlot(
	slot taskbarWindowSlot,
	target taskbarTarget,
	forceRedraw bool,
	onHideFS func(),
	layoutFn func(target taskbarTarget, newScale float32) (x, y, width, height int32, autoComp bool),
	shouldRedraw func(wasHiddenFS, geomChanged, wasVisible bool) bool,
	renderFn func(),
) bool {
	if slot.hwnd == 0 {
		return false
	}
	tEdge := target.edge()
	*slot.targetIndex = target.Index
	*slot.isPrimary = target.IsPrimary
	tFS := isMonitorFullscreen(target.MonitorH, target.MonRc, target.IsPrimary)
	if tFS || isTaskbarAutoHidden(target.Hwnd, target.TrayRc, target.MonRc) {
		if tFS && !*slot.hiddenFS && onHideFS != nil {
			onHideFS()
		}
		*slot.hiddenFS = tFS
		wasVisible := isWinVisible(slot.hwnd)
		if wasVisible {
			procShowWindow.Call(slot.hwnd, swHide)
		}
		*slot.taskbarHwnd = target.Hwnd
		*slot.edge = tEdge
		return wasVisible
	}

	wasHiddenFS := *slot.hiddenFS
	*slot.hiddenFS = false
	newScale := dpiScaleForHwnd(target.Hwnd)
	x, y, width, height, autoComp := layoutFn(target, newScale)
	geomChanged := x != *slot.curX || y != *slot.curY || width != *slot.curW || height != *slot.curH ||
		newScale != *slot.scale || tEdge != *slot.edge || autoComp != *slot.autoCompact
	wasVisible := isWinVisible(slot.hwnd)

	*slot.scale = newScale
	*slot.curX = x
	*slot.curY = y
	*slot.curW = width
	*slot.curH = height
	*slot.autoCompact = autoComp
	*slot.monitorH = target.MonitorH
	*slot.taskbarHwnd = target.Hwnd
	*slot.edge = tEdge

	ownerChanged := ensureTaskbarOwner(slot.hwnd, target.Hwnd)
	needRedraw := forceRedraw || wasHiddenFS || geomChanged || !wasVisible
	if shouldRedraw != nil {
		needRedraw = shouldRedraw(wasHiddenFS, geomChanged, wasVisible)
	}
	if needRedraw && renderFn != nil {
		renderFn()
	}
	syncOverlayWindowPos(slot.hwnd, target.Hwnd, x, y, width, height, geomChanged, ownerChanged, wasVisible)
	return geomChanged || wasHiddenFS || !wasVisible
}
