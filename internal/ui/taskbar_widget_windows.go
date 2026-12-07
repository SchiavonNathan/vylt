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

	timerWidgetSync   = 10
	timerTooltipDwell = 11
	timerWidgetAnim   = 12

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

type taskbarTarget struct {
	Index     int
	Hwnd      uintptr
	IsPrimary bool
	MonitorH  uintptr
	TrayRc    rect
	MonRc     rect
}

// enumerateTaskbars discovers the primary Windows taskbar (Shell_TrayWnd)
// followed by all secondary monitor taskbars (Shell_SecondaryTrayWnd).
func enumerateTaskbars() []taskbarTarget {
	var out []taskbarTarget
	addHwnd := func(hwnd uintptr, isPrimary bool) {
		if hwnd == 0 {
			return
		}
		var trayRc rect
		procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&trayRc)))
		if trayRc.Bottom-trayRc.Top <= 0 || trayRc.Right-trayRc.Left <= 0 {
			return
		}
		monRc := trayRc
		hMon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
		if hMon != 0 {
			var mi monitorInfo
			mi.CbSize = uint32(unsafe.Sizeof(mi))
			if ok, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
				monRc = mi.RcMonitor
			}
		}
		out = append(out, taskbarTarget{
			Index:     len(out) + 1,
			Hwnd:      hwnd,
			IsPrimary: isPrimary,
			MonitorH:  hMon,
			TrayRc:    trayRc,
			MonRc:     monRc,
		})
	}

	trayCls, _ := syscall.UTF16PtrFromString("Shell_TrayWnd")
	primary, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(trayCls)), 0)
	addHwnd(primary, true)

	secCls, _ := syscall.UTF16PtrFromString("Shell_SecondaryTrayWnd")
	var prev uintptr
	for i := 0; i < 16; i++ {
		sec, _, _ := procFindWindowExW.Call(0, prev, uintptr(unsafe.Pointer(secCls)), 0)
		if sec == 0 {
			break
		}
		addHwnd(sec, false)
		prev = sec
	}
	return out
}

func selectTaskbars(all []taskbarTarget, pref string) []taskbarTarget {
	if len(all) == 0 {
		return nil
	}
	switch pref {
	case "all":
		return all
	case "", "primary":
		return all[:1]
	default:
		var idx int
		if _, err := fmt.Sscanf(pref, "monitor:%d", &idx); err == nil && idx >= 1 && idx <= len(all) {
			return []taskbarTarget{all[idx-1]}
		}
		return all[:1]
	}
}

type widgetPeer struct {
	hwnd         uintptr
	scale        float32
	hovered      bool
	tracking     bool
	monitorH     uintptr
	taskbarHwnd  uintptr
	targetIndex  int
	isPrimary    bool
	dragging     bool
	dragMoved    bool
	dragStartPt  point
	dragStartWin int32
	curX         int32
	curY         int32
	curW         int32
	curH         int32
}

type TaskbarWidget struct {
	hwnd              uintptr
	hInstance         uintptr
	className         *uint16
	mgr               *battery.Manager
	cfg               *config.Store
	onToggleFly       func()
	onToggleFlyOnMon  func(uintptr)
	onOpenDeviceOnMon func(uintptr, string)
	onToggleFlyAt     func(anchorX, anchorY int32, monH uintptr)
	onOpenDeviceAt    func(anchorX, anchorY int32, monH uintptr, devID string)
	onMenu            func()
	onMenuAt          func(anchorX, anchorY int32, monH uintptr)
	scale             float32
	hovered           bool
	tracking          bool
	enabled           bool
	hiddenFS          bool
	monitorH          uintptr
	taskbarHwnd       uintptr
	targetIndex       int
	isPrimary         bool

	// Additional layered windows for secondary monitors when TaskbarMonitor == "all"
	peers []*widgetPeer

	// Per-item floating Nordic Bento hover tooltip
	tooltip        *TaskbarTooltip
	hoverDevID     string
	hoverAnchorX   int32
	hoverAnchorY   int32
	hoverMonH      uintptr
	hoverScale     float32
	hoverDwellArmd bool

	// Drag state for sliding horizontally along the taskbar
	dragging      bool
	dragMoved     bool
	dragStartPt   point
	dragStartWin  int32
	curX          int32
	curY          int32
	curW          int32
	curH          int32
	themeOverride string // optional override for headless theme preview tests
	animTick      int
	animRunning   bool
	animOverride  bool // optional override for headless animation preview tests

	// Plug-in celebration state: detects discharging/sleeping -> charging transitions
	lastDevStates  map[string]battery.ChargeState
	celebrateStart time.Time
	celebrateDur   time.Duration
	celebrateDevID string
}

var activeWidget *TaskbarWidget

// AnchorForMonitor returns the horizontal center and top Y of the taskbar widget on monH
// (or the primary widget when monH == 0 or not found), if enabled and visible.
func (w *TaskbarWidget) AnchorForMonitor(monH uintptr) (int32, int32, uintptr, bool) {
	if w == nil || !w.enabled || w.hiddenFS {
		return 0, 0, 0, false
	}
	if monH != 0 {
		if w.hwnd != 0 && w.monitorH == monH && w.curW > 0 {
			return w.curX + w.curW/2, w.curY, w.monitorH, true
		}
		for _, p := range w.peers {
			if p.hwnd != 0 && p.monitorH == monH && p.curW > 0 {
				return p.curX + p.curW/2, p.curY, p.monitorH, true
			}
		}
	}
	if w.hwnd != 0 && w.curW > 0 {
		return w.curX + w.curW/2, w.curY, w.monitorH, true
	}
	return 0, 0, 0, false
}

func newTaskbarWidget(hInstance uintptr, mgr *battery.Manager, cfg *config.Store, onToggleFly func(), onMenu func()) (*TaskbarWidget, error) {
	w := &TaskbarWidget{
		hInstance:   hInstance,
		mgr:         mgr,
		cfg:         cfg,
		onToggleFly: onToggleFly,
		onMenu:      onMenu,
		scale:       1.0,
		enabled:     cfg.Get().TaskbarWidget,
	}
	activeWidget = w

	className, _ := syscall.UTF16PtrFromString("VyltTaskbarWidgetWnd")
	w.className = className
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

	if err := w.createMainWindow(); err != nil {
		return nil, err
	}
	if tip, err := newTaskbarTooltip(hInstance, cfg); err == nil {
		w.tooltip = tip
	}

	if w.enabled {
		w.SyncAndShow()
	}
	return w, nil
}

func (w *TaskbarWidget) createMainWindow() error {
	title, _ := syscall.UTF16PtrFromString("Vylt Bar")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExNoActivate|wsExLayered,
		uintptr(unsafe.Pointer(w.className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 120, 32,
		0, 0, w.hInstance, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW taskbar widget failed: %w", err)
	}
	w.hwnd = hwnd
	w.taskbarHwnd = 0
	w.animRunning = false
	w.applyStylingTo(hwnd)
	// Sync position / fullscreen state every 600ms
	procSetTimer.Call(w.hwnd, timerWidgetSync, 600, 0)
	return nil
}

func (w *TaskbarWidget) ensureWindow() bool {
	if isWinHandleValid(w.hwnd) {
		return true
	}
	w.hwnd = 0
	w.taskbarHwnd = 0
	w.animRunning = false
	return w.createMainWindow() == nil
}

func (w *TaskbarWidget) applyStylingTo(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	dark := int32(1)
	if isEffectiveTaskbarLightTheme(w.cfg) {
		dark = 0
	}
	procDwmSetWindowAttribute.Call(hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)

	round := int32(dwmwcpRoundSm)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&round)), 4)

	// Blend border invisibly with Windows 11 taskbar (DWMWA_COLOR_NONE = 0xFFFFFFFE)
	noBorder := uint32(0xFFFFFFFE)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&noBorder)), 4)
	applyTaskbarOverlayDWM(hwnd)
}

func (w *TaskbarWidget) applyStyling() {
	w.applyStylingTo(w.hwnd)
	for _, p := range w.peers {
		w.applyStylingTo(p.hwnd)
	}
}

func (w *TaskbarWidget) RefreshTheme() {
	w.applyStyling()
	if w.tooltip != nil {
		w.tooltip.RefreshTheme()
	}
	if w.enabled {
		w.SyncAndShow()
	} else {
		w.syncAnimTimer()
	}
}

func (w *TaskbarWidget) isStageActive(compact bool) bool {
	if compact {
		return false
	}
	if w.animOverride {
		return isGameThemeID(w.themeOverride)
	}
	if w.cfg == nil {
		return false
	}
	c := w.cfg.Get()
	return c.TaskbarTheme && c.TaskbarAnim && isGameThemeID(c.Theme)
}

const defaultPlugInCelebrationDur = 3200 * time.Millisecond

// TriggerPlugInCelebration starts a ~3.2s themed celebration burst on the taskbar widget.
func (w *TaskbarWidget) TriggerPlugInCelebration(devID string) {
	w.celebrateStart = time.Now()
	w.celebrateDur = defaultPlugInCelebrationDur
	w.celebrateDevID = devID
}

// celebrateProgress returns [0.0..1.0] while a plug-in celebration is active, or -1 otherwise.
func (w *TaskbarWidget) celebrateProgress(now time.Time) float32 {
	if w.celebrateStart.IsZero() {
		return -1
	}
	dur := w.celebrateDur
	if dur <= 0 {
		dur = defaultPlugInCelebrationDur
	}
	elapsed := now.Sub(w.celebrateStart)
	if elapsed < 0 || elapsed >= dur {
		return -1
	}
	return float32(elapsed) / float32(dur)
}

// detectPlugInTransition compares device states against the previous snapshot and triggers
// a celebration burst whenever any peripheral transitions from non-charging into StateCharging.
func (w *TaskbarWidget) detectPlugInTransition(devices []battery.DeviceBattery) bool {
	if w.lastDevStates == nil {
		w.lastDevStates = make(map[string]battery.ChargeState, len(devices))
		for _, d := range devices {
			w.lastDevStates[d.ID] = d.State
		}
		return false
	}
	triggered := false
	for _, d := range devices {
		prev, seen := w.lastDevStates[d.ID]
		if seen && prev != battery.StateCharging && prev != battery.StateFull && d.State == battery.StateCharging {
			w.TriggerPlugInCelebration(d.ID)
			triggered = true
		}
		w.lastDevStates[d.ID] = d.State
	}
	return triggered
}

func (w *TaskbarWidget) syncAnimTimer() {
	if w.hwnd == 0 {
		return
	}
	celebrating := w.celebrateProgress(time.Now()) >= 0
	want := w.enabled && !w.hiddenFS && (w.isStageActive(w.isCompact()) || celebrating)
	if want && !w.animRunning {
		procSetTimer.Call(w.hwnd, timerWidgetAnim, 90, 0)
		w.animRunning = true
	} else if !want && w.animRunning {
		procKillTimer.Call(w.hwnd, timerWidgetAnim)
		w.animRunning = false
	}
}

// HideTooltip immediately dismisses any visible hover tooltip and cancels pending dwell timers.
func (w *TaskbarWidget) HideTooltip() {
	if w == nil {
		return
	}
	w.hoverDevID = ""
	if w.hoverDwellArmd {
		w.hoverDwellArmd = false
		if w.hwnd != 0 {
			procKillTimer.Call(w.hwnd, timerTooltipDwell)
		}
	}
	if w.tooltip != nil {
		w.tooltip.Hide()
	}
}

// hitTestDeviceItem returns the hovered device and its slot center X in client pixels.
func (w *TaskbarWidget) hitTestDeviceItem(clickX float32, s float32) (battery.DeviceBattery, float32, bool) {
	if w.isCompact() || w.mgr == nil {
		return battery.DeviceBattery{}, 0, false
	}
	if s <= 0 {
		s = 1.0
	}
	devices, _ := w.mgr.Snapshot()
	items := w.taskbarDevicesToShow(devices)
	if len(items) == 0 {
		return battery.DeviceBattery{}, 0, false
	}
	padX := 6 * s
	logoSz := 20 * s
	curX := padX + logoSz + 10*s
	if clickX < curX-4*s {
		return battery.DeviceBattery{}, 0, false
	}
	itemW := 58 * s
	gap := 8 * s
	for _, dev := range items {
		if clickX >= curX-4*s && clickX <= curX+itemW+4*s {
			return dev, curX + itemW/2, true
		}
		curX += itemW + gap
	}
	return battery.DeviceBattery{}, 0, false
}

func (w *TaskbarWidget) updateHoverTooltip(clientX float32, winX, winY int32, monH uintptr, s float32) {
	if w.tooltip == nil || w.dragging || (activeFlyout != nil && activeFlyout.IsVisible()) {
		w.HideTooltip()
		return
	}
	dev, centerRelX, ok := w.hitTestDeviceItem(clientX, s)
	if !ok {
		w.HideTooltip()
		return
	}
	anchorX := winX + int32(centerRelX)
	anchorY := winY
	if dev.ID == w.hoverDevID {
		return
	}
	w.hoverDevID = dev.ID
	w.hoverAnchorX = anchorX
	w.hoverAnchorY = anchorY
	w.hoverMonH = monH
	w.hoverScale = s

	if w.tooltip.IsVisible() {
		// Already showing a tooltip: switch immediately to the newly hovered device
		w.tooltip.ShowForDevice(dev, anchorX, anchorY, monH, s)
		return
	}
	w.hoverDwellArmd = true
	procSetTimer.Call(w.hwnd, timerTooltipDwell, 320, 0)
}

func (w *TaskbarWidget) fireHoverTooltip() {
	w.hoverDwellArmd = false
	procKillTimer.Call(w.hwnd, timerTooltipDwell)
	if w.tooltip == nil || w.hoverDevID == "" || w.dragging || (activeFlyout != nil && activeFlyout.IsVisible()) {
		return
	}
	devices, _ := w.mgr.Snapshot()
	for _, dev := range devices {
		if dev.ID == w.hoverDevID {
			w.tooltip.ShowForDevice(dev, w.hoverAnchorX, w.hoverAnchorY, w.hoverMonH, w.hoverScale)
			return
		}
	}
}

func (w *TaskbarWidget) SetEnabled(enabled bool) {
	w.enabled = enabled
	_ = w.cfg.SetTaskbarWidget(enabled)
	if !enabled {
		w.HideTooltip()
		w.syncAnimTimer()
		procShowWindow.Call(w.hwnd, swHide)
		w.hidePeersFrom(0)
		return
	}
	w.SyncAndShow()
}

func (w *TaskbarWidget) ensurePeer(idx int) *widgetPeer {
	for len(w.peers) <= idx {
		w.peers = append(w.peers, &widgetPeer{scale: 1.0})
	}
	p := w.peers[idx]
	if !isWinHandleValid(p.hwnd) {
		title, _ := syscall.UTF16PtrFromString("Vylt Bar")
		hwnd, _, _ := procCreateWindowExW.Call(
			wsExTopmost|wsExToolWin|wsExNoActivate|wsExLayered,
			uintptr(unsafe.Pointer(w.className)),
			uintptr(unsafe.Pointer(title)),
			wsPopup,
			0, 0, 120, 32,
			0, 0, w.hInstance, 0,
		)
		p.hwnd = hwnd
		p.taskbarHwnd = 0
		p.scale = 1.0
		w.applyStylingTo(hwnd)
	}
	return p
}

func (w *TaskbarWidget) hidePeersFrom(start int) {
	for i := start; i < len(w.peers); i++ {
		if isWinHandleValid(w.peers[i].hwnd) {
			detachTaskbarOwner(w.peers[i].hwnd)
			if isWinVisible(w.peers[i].hwnd) {
				procShowWindow.Call(w.peers[i].hwnd, swHide)
			}
		}
		w.peers[i].taskbarHwnd = 0
	}
}

func (w *TaskbarWidget) findPeerByHwnd(hwnd uintptr) *widgetPeer {
	for _, p := range w.peers {
		if p.hwnd == hwnd {
			return p
		}
	}
	return nil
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

// hitTestDeviceAt maps a client-space X click inside the taskbar widget to the clicked device ID,
// or "" if the click landed on the Vylt logo or in ultra-compact mode (which opens the Home view).
func (w *TaskbarWidget) hitTestDeviceAt(clickX float32, s float32) string {
	if w.isCompact() || w.mgr == nil {
		return ""
	}
	if s <= 0 {
		s = 1.0
	}
	devices, _ := w.mgr.Snapshot()
	items := w.taskbarDevicesToShow(devices)
	if len(items) == 0 {
		return ""
	}
	padX := 6 * s
	logoSz := 20 * s
	curX := padX + logoSz + 10*s
	if clickX < curX-4*s {
		return ""
	}
	itemW := 58 * s
	gap := 8 * s
	for _, dev := range items {
		if clickX >= curX-4*s && clickX <= curX+itemW+4*s {
			return dev.ID
		}
		curX += itemW + gap
	}
	return ""
}

func (w *TaskbarWidget) isCompact() bool {
	return w.cfg != nil && w.cfg.Get().TaskbarCompact
}

func (w *TaskbarWidget) isLocked() bool {
	return w.cfg != nil && w.cfg.Get().TaskbarLocked
}

func (w *TaskbarWidget) anyDragging() bool {
	if w == nil {
		return false
	}
	if w.dragging {
		return true
	}
	for _, p := range w.peers {
		if p.dragging {
			return true
		}
	}
	return false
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

func (w *TaskbarWidget) computeSizeForScale(devices []battery.DeviceBattery, compact bool, s float32) (int32, int32) {
	if s <= 0 {
		s = 1.0
	}
	items := w.taskbarDevicesToShow(devices)

	stageOn := w.isStageActive(compact)
	height := int32(30 * s)
	if stageOn {
		height = int32(34 * s)
	}
	padX := float32(6)
	logoW := float32(20)

	var widthLog float32
	if compact {
		widthLog = padX + logoW + 6 + 34 + padX
	} else if len(items) == 0 {
		widthLog = padX + logoW + 6 + 18 + padX
	} else {
		itemW := float32(58)
		gap := float32(8)
		widthLog = padX + logoW + 10 + float32(len(items))*itemW + float32(len(items)-1)*gap + padX
	}
	if stageOn {
		widthLog += taskbarStageGap + taskbarStageWLog
	}
	return int32(widthLog * s), height
}

func (w *TaskbarWidget) computeSizeMode(devices []battery.DeviceBattery, compact bool) (int32, int32) {
	return w.computeSizeForScale(devices, compact, w.scale)
}

func dpiScaleForHwnd(hwnd uintptr) float32 {
	if hwnd != 0 && procGetDpiForWindow.Find() == nil {
		dpi, _, _ := procGetDpiForWindow.Call(hwnd)
		if dpi >= 96 {
			return float32(dpi) / 96.0
		}
	}
	return 1.0
}

func computeWidgetXY(target taskbarTarget, width, height int32, scale float32, savedX int, allowSaved bool) (int32, int32) {
	trayH := target.TrayRc.Bottom - target.TrayRc.Top
	y := target.TrayRc.Top + (trayH-height)/2

	var x int32
	if allowSaved && savedX >= 0 {
		x = int32(savedX)
	} else if target.IsPrimary {
		notifyCls, _ := syscall.UTF16PtrFromString("TrayNotifyWnd")
		notifyHwnd, _, _ := procFindWindowExW.Call(target.Hwnd, 0, uintptr(unsafe.Pointer(notifyCls)), 0)
		margin := int32(8 * scale)
		if notifyHwnd != 0 {
			var notifyRc rect
			procGetWindowRect.Call(notifyHwnd, uintptr(unsafe.Pointer(&notifyRc)))
			x = notifyRc.Left - width - margin
		} else {
			x = target.TrayRc.Right - width - int32(180*scale)
		}
	} else {
		// On secondary taskbars, place cleanly near the right edge before the secondary clock/tray
		x = target.TrayRc.Right - width - int32(108*scale)
	}

	minX := target.TrayRc.Left + 6
	maxX := target.TrayRc.Right - width - 6
	if target.MonRc.Left+6 > minX {
		minX = target.MonRc.Left + 6
	}
	if target.MonRc.Right-width-6 < maxX {
		maxX = target.MonRc.Right - width - 6
	}
	if x < minX {
		x = minX
	}
	if x > maxX {
		x = maxX
	}
	return x, y
}

// SyncAndShow positions and redraws the widget cleanly inside the Windows 11 taskbar(s),
// respecting fullscreen apps, auto-hide taskbar state, and multi-monitor settings.
func (w *TaskbarWidget) SyncAndShow() {
	w.sync(true)
}

// HandleTaskbarCreated recovers the taskbar widget after an Explorer restart.
func (w *TaskbarWidget) HandleTaskbarCreated() {
	if w == nil {
		return
	}
	w.taskbarHwnd = 0
	for _, p := range w.peers {
		p.taskbarHwnd = 0
	}
	if w.enabled {
		w.sync(true)
	}
}

// EnsureAboveTaskbar immediately verifies and repairs Z-order relative to the taskbar
// without redrawing or moving the window unless needed.
func (w *TaskbarWidget) EnsureAboveTaskbar() {
	if w == nil || !w.enabled || w.hiddenFS || w.anyDragging() {
		return
	}
	ensureOverlayAboveTaskbar(w.hwnd, w.taskbarHwnd)
	for _, p := range w.peers {
		ensureOverlayAboveTaskbar(p.hwnd, p.taskbarHwnd)
	}
}

func (w *TaskbarWidget) sync(forceRedraw bool) {
	if w == nil {
		return
	}
	if !w.enabled {
		w.syncAnimTimer()
		if isWinVisible(w.hwnd) {
			procShowWindow.Call(w.hwnd, swHide)
		}
		w.hidePeersFrom(0)
		return
	}

	if !w.ensureWindow() {
		return
	}

	if isFullscreenActive() {
		if !w.hiddenFS {
			w.hiddenFS = true
			w.HideTooltip()
			w.syncAnimTimer()
			if isWinVisible(w.hwnd) {
				procShowWindow.Call(w.hwnd, swHide)
			}
			w.hidePeersFrom(0)
		}
		return
	}

	allBars := enumerateTaskbars()
	pref := "primary"
	savedX := -1
	if w.cfg != nil {
		c := w.cfg.Get()
		pref = c.TaskbarMonitor
		savedX = c.TaskbarWidgetX
	}
	targets := selectTaskbars(allBars, pref)
	if len(targets) == 0 {
		if isWinVisible(w.hwnd) {
			procShowWindow.Call(w.hwnd, swHide)
		}
		w.hidePeersFrom(0)
		return
	}

	devices, _ := w.mgr.Snapshot()
	if w.detectPlugInTransition(devices) {
		forceRedraw = true
	}
	wasHiddenFS := w.hiddenFS
	w.hiddenFS = false

	// Slot 0 uses the primary widget window (w.hwnd)
	t0 := targets[0]
	w.targetIndex = t0.Index
	w.isPrimary = t0.IsPrimary
	if isTaskbarAutoHidden(t0.Hwnd, t0.TrayRc, t0.MonRc) {
		if isWinVisible(w.hwnd) {
			procShowWindow.Call(w.hwnd, swHide)
		}
		w.taskbarHwnd = t0.Hwnd
	} else {
		newScale := dpiScaleForHwnd(t0.Hwnd)
		width, height := w.computeSizeForScale(devices, w.isCompact(), newScale)
		t0SavedX, t0HasSaved := savedX, savedX >= 0
		if w.cfg != nil {
			t0SavedX, t0HasSaved = w.cfg.TaskbarWidgetXFor(t0.Index, t0.IsPrimary)
		}
		x, y := computeWidgetXY(t0, width, height, newScale, t0SavedX, t0HasSaved)
		bounds := probeTaskbarSafeBounds(t0, width, newScale)
		sib := siblingSpanForTaskbar(false, t0.Hwnd)
		x = resolveNonOverlappingX(x, width, bounds.MinX, bounds.MaxX, sib, int32(10*newScale))
		geomChanged := x != w.curX || y != w.curY || width != w.curW || height != w.curH || newScale != w.scale
		wasVisible := isWinVisible(w.hwnd)

		w.scale = newScale
		w.curX = x
		w.curY = y
		w.curW = width
		w.curH = height
		w.monitorH = t0.MonitorH
		w.taskbarHwnd = t0.Hwnd

		ownerChanged := ensureTaskbarOwner(w.hwnd, t0.Hwnd)
		if forceRedraw || wasHiddenFS || geomChanged || !wasVisible {
			w.updateLayeredSurface()
		}
		syncOverlayWindowPos(w.hwnd, t0.Hwnd, x, y, width, height, geomChanged, ownerChanged, wasVisible)
	}

	// Additional targets (when TaskbarMonitor == "all") use synchronized peer layered windows
	for i := 1; i < len(targets); i++ {
		ti := targets[i]
		p := w.ensurePeer(i - 1)
		if p.hwnd == 0 {
			continue
		}
		p.targetIndex = ti.Index
		p.isPrimary = ti.IsPrimary
		if isTaskbarAutoHidden(ti.Hwnd, ti.TrayRc, ti.MonRc) {
			if isWinVisible(p.hwnd) {
				procShowWindow.Call(p.hwnd, swHide)
			}
			p.taskbarHwnd = ti.Hwnd
			continue
		}
		newScale := dpiScaleForHwnd(ti.Hwnd)
		pw, ph := w.computeSizeForScale(devices, w.isCompact(), newScale)
		pSavedX, pHasSaved := -1, false
		if w.cfg != nil {
			pSavedX, pHasSaved = w.cfg.TaskbarWidgetXFor(ti.Index, ti.IsPrimary)
		}
		px, py := computeWidgetXY(ti, pw, ph, newScale, pSavedX, pHasSaved)
		pBounds := probeTaskbarSafeBounds(ti, pw, newScale)
		pSib := siblingSpanForTaskbar(false, ti.Hwnd)
		px = resolveNonOverlappingX(px, pw, pBounds.MinX, pBounds.MaxX, pSib, int32(10*newScale))
		geomChanged := px != p.curX || py != p.curY || pw != p.curW || ph != p.curH || newScale != p.scale
		wasVisible := isWinVisible(p.hwnd)

		p.scale = newScale
		p.curX = px
		p.curY = py
		p.curW = pw
		p.curH = ph
		p.monitorH = ti.MonitorH
		p.taskbarHwnd = ti.Hwnd

		ownerChanged := ensureTaskbarOwner(p.hwnd, ti.Hwnd)
		if forceRedraw || wasHiddenFS || geomChanged || !wasVisible {
			w.updatePeerSurface(p, devices)
		}
		syncOverlayWindowPos(p.hwnd, ti.Hwnd, px, py, pw, ph, geomChanged, ownerChanged, wasVisible)
	}
	w.hidePeersFrom(len(targets) - 1)
	w.syncAnimTimer()
}

func (w *TaskbarWidget) updatePeerSurfaces() {
	devices, _ := w.mgr.Snapshot()
	for _, p := range w.peers {
		if p.hwnd != 0 && p.curW > 0 && p.curH > 0 {
			w.updatePeerSurface(p, devices)
		}
	}
}

func (w *TaskbarWidget) updatePeerSurface(p *widgetPeer, devices []battery.DeviceBattery) {
	if p == nil || p.hwnd == 0 || p.curW <= 0 || p.curH <= 0 {
		return
	}
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return
	}
	defer procReleaseDC.Call(0, screenDC)

	c := newCanvas(screenDC, int(p.curW), int(p.curH))
	if c == nil {
		return
	}
	defer c.Close()

	w.renderToCanvasEx(c, devices, isEffectiveTaskbarLightTheme(w.cfg), w.isCompact(), p.scale, p.hovered)
	c.PremultiplyAlpha()

	ptDst := point{X: p.curX, Y: p.curY}
	sz := sizeWin{CX: p.curW, CY: p.curH}
	ptSrc := point{X: 0, Y: 0}
	bf := blendFunction{
		BlendOp:             acSrcOver,
		SourceConstantAlpha: 255,
		AlphaFormat:         acSrcAlpha,
	}
	procUpdateLayeredWindow.Call(
		p.hwnd, screenDC,
		uintptr(unsafe.Pointer(&ptDst)),
		uintptr(unsafe.Pointer(&sz)),
		c.hdc,
		uintptr(unsafe.Pointer(&ptSrc)),
		0,
		uintptr(unsafe.Pointer(&bf)),
		ulwAlpha,
	)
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
	w.renderToCanvasEx(c, devices, isEffectiveTaskbarLightTheme(w.cfg), w.isCompact(), w.scale, w.hovered)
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
	w.renderToCanvasEx(c, devices, lightTaskbar, compact, w.scale, w.hovered)
}

func (w *TaskbarWidget) resolvedPalette(lightTaskbar bool) uiPalette {
	pref := w.themeOverride
	if pref == "" && w.cfg != nil {
		c := w.cfg.Get()
		if isGameThemeID(c.Theme) && c.TaskbarTheme {
			pref = c.Theme
		}
	}
	if pref != "" && isGameThemeID(pref) {
		return flyoutPaletteForTheme(pref, lightTaskbar, false)
	}
	return flyoutPalette(lightTaskbar, false)
}

func (w *TaskbarWidget) renderToCanvasEx(c *canvas, devices []battery.DeviceBattery, lightTaskbar bool, compact bool, s float32, hovered bool) {
	if s <= 0 {
		s = 1.0
	}
	cw := float32(c.w)
	ch := float32(c.h)

	pal := w.resolvedPalette(lightTaskbar)
	basePal := flyoutPalette(lightTaskbar, false)

	// Borderless Windows 11 integration: always keep text legible over the REAL OS taskbar surface
	fg := basePal.fg
	muted := basePal.muted
	accent := pal.accent
	fullGreen := pal.success
	hitAlpha := rgbaCol(255, 255, 255, 1) // 1/255 alpha keeps transparent surface clickable with ZERO visible box
	if lightTaskbar {
		hitAlpha = rgbaCol(0, 0, 0, 1)
	}

	c.Clear(rgbaCol(0, 0, 0, 0))
	c.FillRect(0, 0, cw, ch, hitAlpha)

	padX := 6 * s
	logoSz := 20 * s
	logoCol := rgb(255, 255, 255)
	if lightTaskbar {
		logoCol = rgb(24, 24, 24)
	}
	if pal.thematic {
		logoCol = pal.logoColor
	}
	tbFont := "Segoe UI"
	items := w.taskbarDevicesToShow(devices)

	if compact {
		lowest, charging := battery.LowestEffectiveLevel(items)
		txtCol := fg
		if lowest < 0 {
			txtCol = muted
		} else if charging {
			txtCol = accent
		} else if lowest <= 15 {
			txtCol = pal.critical
		}
		c.DrawVyltLogo(padX, (ch-logoSz)/2, logoSz, logoCol, logoCol)

		pctTxt := "—"
		if lowest >= 0 {
			pctTxt = fmt.Sprintf("%d%%", lowest)
		}
		c.DrawTextAlpha(tbFont, pctTxt, padX+logoSz+6*s, -0.8*s, 36*s, ch, 12.2*s, fwSemibold, txtCol, dtLeft)
		return
	}

	c.DrawVyltLogo(padX, (ch-logoSz)/2, logoSz, logoCol, logoCol)
	curX := padX + logoSz + 10*s

	if len(items) == 0 {
		c.DrawTextAlpha(tbFont, "—", curX, -0.8*s, 18*s, ch, 12.5*s, fwSemibold, muted, dtCenter)
		return
	}

	itemW := 58 * s
	gap := 8 * s
	iconBox := 15 * s
	iconY := (ch-iconBox)/2 + 0.1*s
	txtY := -0.8 * s

	var anyCharging, anyCritical bool
	allFull := len(items) > 0
	allStandby := len(items) > 0

	for _, dev := range items {
		effLvl := dev.EffectiveLevel()
		if dev.State == battery.StateCharging {
			anyCharging = true
		}
		if dev.State != battery.StateFull {
			allFull = false
		}
		if dev.State != battery.StateSleeping && dev.State != battery.StateOffline {
			allStandby = false
		}
		if dev.State == battery.StateDischarging && effLvl >= 0 && effLvl <= 15 {
			anyCritical = true
		}

		iconCol := fg
		if dev.State == battery.StateCharging {
			iconCol = accent
		} else if dev.State == battery.StateFull {
			iconCol = fullGreen
		} else if effLvl <= 15 && dev.State == battery.StateDischarging {
			iconCol = pal.critical
		} else if effLvl <= 35 && dev.State == battery.StateDischarging {
			if pal.thematic {
				iconCol = pal.critical
			} else {
				iconCol = pal.caution
			}
		} else if dev.Level < 0 {
			iconCol = muted
		}
		c.DrawFluentDeviceIcon(dev.Type, curX, iconY, iconBox, 13.5*s, iconCol)

		pctTxt := fmt.Sprintf("%d%%", effLvl)
		txtCol := fg
		if effLvl <= 15 && dev.State == battery.StateDischarging {
			txtCol = pal.critical
		} else if pal.thematic && effLvl <= 35 && dev.State == battery.StateDischarging {
			txtCol = pal.critical
		} else if dev.Level < 0 {
			txtCol = muted
		}
		c.DrawTextAlpha(tbFont, pctTxt, curX+iconBox+4*s, txtY, itemW-iconBox-4*s, ch, 12.2*s, fwSemibold, txtCol, dtLeft)
		if dev.State == battery.StateFull {
			if !c.DrawFluentGlyph(glyphCheck, curX+itemW-9*s, (ch-10*s)/2+0.3*s, 10*s, 10*s, 9.5*s, fullGreen) {
				c.DrawCheckIcon(curX+itemW-8*s, (ch-9*s)/2+0.3*s, 9*s, fullGreen)
			}
		} else if dev.State == battery.StateCharging {
			if celP := w.celebrateProgress(time.Now()); celP >= 0 && (w.celebrateDevID == "" || w.celebrateDevID == dev.ID) {
				env := celebrationEnvelope(celP)
				pulse := float32(1.0 + 0.35*float64(w.animTick%3))
				c.FillCircle(curX+itemW-4*s, ch/2, (5.5+pulse)*s, rgbaCol(accent.R, accent.G, accent.B, scaleAlpha(90, env)))
			}
			if !c.DrawFluentGlyph(glyphBolt, curX+itemW-9*s, (ch-10*s)/2+0.3*s, 10*s, 10*s, 9.5*s, accent) {
				c.DrawBoltIcon(curX+itemW-8*s, (ch-9*s)/2+0.3*s, 9*s, accent)
			}
		}
		curX += itemW + gap
	}

	// Render 100% borderless live animation directly over the transparent Windows 11 taskbar
	if pal.thematic && w.isStageActive(compact) {
		divCol := rgbaCol(255, 255, 255, 36)
		if lightTaskbar {
			divCol = rgbaCol(0, 0, 0, 36)
		}
		divX := curX - gap + 3*s
		c.FillRect(divX, 7*s, 1*s, ch-14*s, divCol)
		stageX := curX - gap + taskbarStageGap*s
		stageW := cw - stageX - padX
		if stageW > 12*s {
			celP := w.celebrateProgress(time.Now())
			c.DrawThemeTaskbarStageEx(pal, stageX, 2*s, stageW, ch-4*s, s, w.animTick, anyCharging, anyCritical, allFull, allStandby, celP)
		}
	}
}

func widgetWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	w := activeWidget
	if w == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}

	peer := w.findPeerByHwnd(hwnd)
	if peer != nil {
		switch msg {
		case wmMouseActivate:
			return maNoActivate
		case wmDestroy:
			peer.hwnd = 0
			peer.taskbarHwnd = 0
			peer.dragging = false
			peer.tracking = false
			peer.hovered = false
			return 0
		case wmEraseBkgnd:
			return 1
		case wmPaint:
			var ps paintStruct
			hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			if hdc != 0 {
				procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			}
			devices, _ := w.mgr.Snapshot()
			w.updatePeerSurface(peer, devices)
			return 0
		case wmMouseMove:
			if !peer.tracking {
				tme := trackMouseEventStruct{
					CbSize:    uint32(unsafe.Sizeof(trackMouseEventStruct{})),
					DwFlags:   tmeLeave,
					HwndTrack: hwnd,
				}
				procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
				peer.tracking = true
				peer.hovered = true
				devices, _ := w.mgr.Snapshot()
				w.updatePeerSurface(peer, devices)
			}
			if peer.dragging {
				var pt point
				procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
				dx := pt.X - peer.dragStartPt.X
				if dx > 5 || dx < -5 {
					peer.dragMoved = true
				}
				if peer.dragMoved {
					newX := peer.dragStartWin + dx
					if tb, ok := findTaskbarForHwnd(peer.taskbarHwnd); ok {
						bounds := probeTaskbarSafeBounds(tb, peer.curW, peer.scale)
						sib := siblingSpanForTaskbar(false, tb.Hwnd)
						newX = snapTaskbarDragX(newX, peer.curW, bounds, sib, peer.scale)
					}
					peer.curX = newX
					procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(newX), uintptr(peer.curY), 0, 0, swpNoSize|swpNoActivate)
				}
			} else {
				mx := float32(int16(lParam & 0xFFFF))
				w.updateHoverTooltip(mx, peer.curX, peer.curY, peer.monitorH, peer.scale)
			}
			return 0
		case wmMouseLeave:
			peer.tracking = false
			peer.hovered = false
			w.HideTooltip()
			devices, _ := w.mgr.Snapshot()
			w.updatePeerSurface(peer, devices)
			return 0
		case wmLButtonDown:
			w.HideTooltip()
			if !w.isLocked() {
				var pt point
				procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
				peer.dragging = true
				peer.dragMoved = false
				peer.dragStartPt = pt
				peer.dragStartWin = peer.curX
				procSetCapture.Call(hwnd)
			}
			return 0
		case wmLButtonUp:
			w.HideTooltip()
			if peer.dragging {
				procReleaseCapture.Call()
				peer.dragging = false
				if peer.dragMoved {
					if w.cfg != nil {
						_ = w.cfg.SetTaskbarWidgetXFor(peer.targetIndex, peer.isPrimary, int(peer.curX))
					}
					return 0
				}
			}
			clickX := float32(int16(lParam & 0xFFFF))
			anchorX := peer.curX + peer.curW/2
			anchorY := peer.curY
			if devID := w.hitTestDeviceAt(clickX, peer.scale); devID != "" {
				if w.onOpenDeviceAt != nil {
					w.onOpenDeviceAt(anchorX, anchorY, peer.monitorH, devID)
				} else if w.onOpenDeviceOnMon != nil {
					w.onOpenDeviceOnMon(peer.monitorH, devID)
				}
			} else if w.onToggleFlyAt != nil {
				w.onToggleFlyAt(anchorX, anchorY, peer.monitorH)
			} else if w.onToggleFlyOnMon != nil {
				w.onToggleFlyOnMon(peer.monitorH)
			} else if w.onToggleFly != nil {
				w.onToggleFly()
			}
			return 0
		case wmMButtonUp:
			w.ToggleCompact()
			return 0
		case wmRButtonUp:
			if w.onMenuAt != nil {
				w.onMenuAt(peer.curX+peer.curW/2, peer.curY, peer.monitorH)
			} else if w.onMenu != nil {
				w.onMenu()
			}
			return 0
		}
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}

	switch msg {
	case wmMouseActivate:
		return maNoActivate
	case wmDestroy:
		if hwnd == w.hwnd {
			w.hwnd = 0
			w.taskbarHwnd = 0
			w.animRunning = false
			w.dragging = false
			w.tracking = false
			w.hovered = false
		}
		return 0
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
				if tb, ok := findTaskbarForHwnd(w.taskbarHwnd); ok {
					bounds := probeTaskbarSafeBounds(tb, w.curW, w.scale)
					sib := siblingSpanForTaskbar(false, tb.Hwnd)
					newX = snapTaskbarDragX(newX, w.curW, bounds, sib, w.scale)
				}
				w.curX = newX
				procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(newX), uintptr(w.curY), 0, 0, swpNoSize|swpNoActivate)
			}
		} else {
			mx := float32(int16(lParam & 0xFFFF))
			w.updateHoverTooltip(mx, w.curX, w.curY, w.monitorH, w.scale)
		}
		return 0
	case wmMouseLeave:
		w.tracking = false
		w.hovered = false
		w.HideTooltip()
		w.updateLayeredSurface()
		return 0
	case wmLButtonDown:
		w.HideTooltip()
		if !w.isLocked() {
			var pt point
			procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
			w.dragging = true
			w.dragMoved = false
			w.dragStartPt = pt
			w.dragStartWin = w.curX
			procSetCapture.Call(hwnd)
		}
		return 0
	case wmLButtonUp:
		w.HideTooltip()
		if w.dragging {
			procReleaseCapture.Call()
			w.dragging = false
			if w.dragMoved {
				_ = w.cfg.SetTaskbarWidgetXFor(w.targetIndex, w.isPrimary, int(w.curX))
				return 0
			}
		}
		clickX := float32(int16(lParam & 0xFFFF))
		anchorX := w.curX + w.curW/2
		anchorY := w.curY
		if devID := w.hitTestDeviceAt(clickX, w.scale); devID != "" {
			if w.onOpenDeviceAt != nil {
				w.onOpenDeviceAt(anchorX, anchorY, w.monitorH, devID)
			} else if w.onOpenDeviceOnMon != nil {
				w.onOpenDeviceOnMon(w.monitorH, devID)
			}
		} else if w.onToggleFlyAt != nil {
			w.onToggleFlyAt(anchorX, anchorY, w.monitorH)
		} else if w.onToggleFlyOnMon != nil {
			w.onToggleFlyOnMon(w.monitorH)
		} else if w.onToggleFly != nil {
			w.onToggleFly()
		}
		return 0
	case wmMButtonUp:
		// Middle-click quickly switches between All Active and Ultra-Compact mode
		w.ToggleCompact()
		return 0
	case wmRButtonUp:
		if w.onMenuAt != nil {
			w.onMenuAt(w.curX+w.curW/2, w.curY, w.monitorH)
		} else if w.onMenu != nil {
			w.onMenu()
		}
		return 0
	case wmTimer:
		if wParam == timerWidgetSync && !w.anyDragging() {
			w.sync(false)
		} else if wParam == timerTooltipDwell {
			w.fireHoverTooltip()
		} else if wParam == timerWidgetAnim && !w.anyDragging() {
			w.animTick++
			w.updateLayeredSurface()
			w.updatePeerSurfaces()
			if !w.isStageActive(w.isCompact()) && w.celebrateProgress(time.Now()) < 0 {
				w.syncAnimTimer()
			}
		}
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
