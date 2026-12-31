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
	timerHwSync         = 40
	timerHwTooltipDwell = 41

	cmdHwOpenPanel = 3001
	cmdHwCompact   = 3002
	cmdHwTemps     = 3003
	cmdHwCPU       = 3004
	cmdHwRAM       = 3005
	cmdHwGPU       = 3006
	cmdHwVRAM      = 3007
	cmdHwSSD       = 3008
	cmdHwLockPos   = 3009
	cmdHwResetPos  = 3010
	cmdHwSettings  = 3011
	cmdHwHide      = 3012
	cmdHwPosAuto   = 3013
	cmdHwPosLeft   = 3014
	cmdHwPosRight  = 3015
)

type hwMetricSlot struct {
	id         string // "cpu", "ram", "gpu", "vram", "ssd"
	rect       rectF
	pctText    string
	tempText   string
	tempLevel  hwmon.ThermalLevel
	hasTemp    bool
	vramLabel  bool
}

type hwPeer struct {
	hwnd         uintptr
	scale        float32
	hovered      bool
	hoverMetric  string
	tracking     bool
	hiddenFS     bool
	autoCompact  bool
	monitorH     uintptr
	taskbarHwnd  uintptr
	targetIndex int
	isPrimary   bool
	edge        taskbarEdge
	taskbarDragState
	curX    int32
	curY    int32
	curW    int32
	curH    int32
	slots   []hwMetricSlot
	lastSig string
}

func (p *hwPeer) windowSlot() taskbarWindowSlot {
	return taskbarWindowSlot{
		hwnd:        p.hwnd,
		monitorH:    &p.monitorH,
		taskbarHwnd: &p.taskbarHwnd,
		targetIndex: &p.targetIndex,
		isPrimary:   &p.isPrimary,
		edge:        &p.edge,
		scale:       &p.scale,
		curX:        &p.curX,
		curY:        &p.curY,
		curW:        &p.curW,
		curH:        &p.curH,
		autoCompact: &p.autoCompact,
		hiddenFS:    &p.hiddenFS,
	}
}

// HardwareWidget renders Vylt's independent TraySense-inspired system telemetry pill
// (CPU, RAM, GPU, VRAM, SSD temps) directly on the Windows 11 taskbar.
type HardwareWidget struct {
	hwnd           uintptr
	hInstance      uintptr
	className      *uint16
	hwMgr          *hwmon.Manager
	cfg            *config.Store
	onToggleFlyout func(anchorX, anchorY int32, monH uintptr)
	onOpenSettings func()

	scale       float32
	hovered     bool
	hoverMetric string
	tracking    bool
	enabled     bool
	hiddenFS    bool
	autoCompact bool
	monitorH    uintptr
	taskbarHwnd uintptr
	targetIndex int
	isPrimary   bool
	edge        taskbarEdge
	slots       []hwMetricSlot
	lastSig     string

	peers []*hwPeer

	// Drag state
	taskbarDragState
	curX int32
	curY int32
	curW int32
	curH int32

	// Hover tooltip
	tooltip        *HardwareTooltip
	hoverDwellArmd bool
	hoverAnchorX   int32
	hoverAnchorY   int32
	hoverMonH      uintptr
	hoverScale     float32
	hoverTipMetric string
}

func (w *HardwareWidget) windowSlot() taskbarWindowSlot {
	return taskbarWindowSlot{
		hwnd:        w.hwnd,
		monitorH:    &w.monitorH,
		taskbarHwnd: &w.taskbarHwnd,
		targetIndex: &w.targetIndex,
		isPrimary:   &w.isPrimary,
		edge:        &w.edge,
		scale:       &w.scale,
		curX:        &w.curX,
		curY:        &w.curY,
		curW:        &w.curW,
		curH:        &w.curH,
		autoCompact: &w.autoCompact,
		hiddenFS:    &w.hiddenFS,
	}
}

var activeHwWidget *HardwareWidget

func newHardwareWidget(hInstance uintptr, hwMgr *hwmon.Manager, cfg *config.Store) (*HardwareWidget, error) {
	w := &HardwareWidget{
		hInstance: hInstance,
		hwMgr:     hwMgr,
		cfg:       cfg,
		scale:     1.0,
		enabled:   cfg == nil || cfg.Get().HardwareWidget,
	}
	activeHwWidget = w

	className, _ := syscall.UTF16PtrFromString("VyltHardwareWidgetWnd")
	w.className = className
	cursor, _, _ := procLoadCursorW.Call(0, idcHand)

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(hwWidgetWndProc),
		HInstance:     hInstance,
		HCursor:       cursor,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	if err := w.createMainWindow(); err != nil {
		return nil, err
	}
	if w.enabled {
		w.SyncAndShow()
	}
	return w, nil
}

func (w *HardwareWidget) createMainWindow() error {
	hwnd, err := createTaskbarOverlayWindow(w.className, "Vylt Hardware Bar", 260, 34, w.hInstance)
	if err != nil {
		return err
	}
	w.hwnd = hwnd
	w.taskbarHwnd = 0
	w.lastSig = ""
	w.applyStylingTo(hwnd)
	procSetTimer.Call(w.hwnd, timerHwSync, 1000, 0)
	return nil
}

func (w *HardwareWidget) ensureWindow() bool {
	if isWinHandleValid(w.hwnd) {
		return true
	}
	w.hwnd = 0
	w.taskbarHwnd = 0
	w.lastSig = ""
	return w.createMainWindow() == nil
}

func (w *HardwareWidget) applyStylingTo(hwnd uintptr) {
	applyTaskbarWidgetDWMStyling(hwnd, w.cfg)
}

func (w *HardwareWidget) applyStyling() {
	w.applyStylingTo(w.hwnd)
	for _, p := range w.peers {
		w.applyStylingTo(p.hwnd)
	}
}

func (w *HardwareWidget) RefreshTheme() {
	w.applyStyling()
	w.lastSig = ""
	for _, p := range w.peers {
		p.lastSig = ""
	}
	if w.tooltip != nil {
		w.tooltip.RefreshTheme()
	}
	w.SyncAndShow()
}

func (w *HardwareWidget) SetEnabled(enabled bool) {
	w.enabled = enabled
	if w.cfg != nil {
		_ = w.cfg.SetHardwareWidget(enabled)
	}
	if !enabled {
		w.HideTooltip()
		procShowWindow.Call(w.hwnd, swHide)
		w.hidePeersFrom(0)
		coordinateTaskbarWidgets("hardware")
		return
	}
	w.lastSig = ""
	w.SyncAndShow()
	coordinateTaskbarWidgets("hardware")
}

func (w *HardwareWidget) ToggleCompact() {
	if w.cfg == nil {
		return
	}
	_ = w.cfg.SetHardwareCompact(!w.cfg.Get().HardwareCompact)
	w.lastSig = ""
	w.SyncAndShow()
	coordinateTaskbarWidgets("hardware")
}

func (w *HardwareWidget) ResetPosition() {
	if w.cfg == nil {
		return
	}
	_ = w.cfg.SetHardwareWidgetX(-1)
	w.lastSig = ""
	w.SyncAndShow()
	coordinateTaskbarWidgets("hardware")
}

func (w *HardwareWidget) SetPositionPreset(preset string) {
	if w.cfg == nil {
		return
	}
	_ = w.cfg.SetHardwarePosPreset(preset)
	w.lastSig = ""
	w.SyncAndShow()
	coordinateTaskbarWidgets("hardware")
}

func (w *HardwareWidget) isLocked() bool {
	return w.cfg != nil && w.cfg.Get().TaskbarLocked
}

func (w *HardwareWidget) anyDragging() bool {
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

func (w *HardwareWidget) HideTooltip() {
	if w == nil {
		return
	}
	if w.hoverDwellArmd {
		w.hoverDwellArmd = false
		if w.hwnd != 0 {
			procKillTimer.Call(w.hwnd, timerHwTooltipDwell)
		}
	}
	if w.tooltip != nil {
		w.tooltip.Hide()
	}
}

func (w *HardwareWidget) ensurePeer(idx int) *hwPeer {
	for len(w.peers) <= idx {
		w.peers = append(w.peers, &hwPeer{scale: 1.0})
	}
	p := w.peers[idx]
	if !isWinHandleValid(p.hwnd) {
		hwnd, _ := createTaskbarOverlayWindow(w.className, "Vylt Hardware Bar", 260, 34, w.hInstance)
		p.hwnd = hwnd
		p.taskbarHwnd = 0
		p.scale = 1.0
		p.lastSig = ""
		w.applyStylingTo(hwnd)
	}
	return p
}

func (w *HardwareWidget) hidePeersFrom(start int) {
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

func (w *HardwareWidget) findPeerByHwnd(hwnd uintptr) *hwPeer {
	for _, p := range w.peers {
		if p.hwnd == hwnd {
			return p
		}
	}
	return nil
}

func (w *HardwareWidget) AnchorForMonitor(monH uintptr) (int32, int32, uintptr, bool) {
	if w == nil || !w.enabled {
		return 0, 0, 0, false
	}
	if !w.hiddenFS && (monH == 0 || w.monitorH == monH) && isWinVisible(w.hwnd) && w.curW > 0 {
		ax, ay := widgetAnchorPoint(w.curX, w.curY, w.curW, w.curH, w.edge)
		return ax, ay, w.monitorH, true
	}
	for _, p := range w.peers {
		if !p.hiddenFS && (monH == 0 || p.monitorH == monH) && isWinVisible(p.hwnd) && p.curW > 0 {
			ax, ay := widgetAnchorPoint(p.curX, p.curY, p.curW, p.curH, p.edge)
			return ax, ay, p.monitorH, true
		}
	}
	return 0, 0, 0, false
}

// buildHwSlots builds the active ordered list of taskbar metric items based on live sensors & user config.
func buildHwSlots(sn hwmon.Snapshot, cfg config.Config) []hwMetricSlot {
	compact := cfg.HardwareCompact
	showTemps := cfg.HardwareShowTemps && !compact

	var slots []hwMetricSlot

	if cfg.HardwareShowCPU {
		sl := hwMetricSlot{
			id:      "cpu",
			pctText: fmt.Sprintf("%d%%", hwmon.RoundPct(sn.CPUPct)),
		}
		if showTemps && sn.HasCPUTemp {
			sl.hasTemp = true
			sl.tempText = fmt.Sprintf("%d°", hwmon.RoundTemp(sn.CPUTempC))
			sl.tempLevel = hwmon.ClassifyCPUGPUTemp(sn.CPUTempC)
		}
		slots = append(slots, sl)
	}

	if cfg.HardwareShowRAM {
		slots = append(slots, hwMetricSlot{
			id:      "ram",
			pctText: fmt.Sprintf("%d%%", hwmon.RoundPct(sn.RAMPct)),
		})
	}

	if cfg.HardwareShowGPU && (sn.HasGPU || sn.HasGPUTemp) {
		sl := hwMetricSlot{id: "gpu"}
		if sn.HasGPU {
			sl.pctText = fmt.Sprintf("%d%%", hwmon.RoundPct(sn.GPUPct))
		}
		if showTemps && sn.HasGPUTemp {
			sl.hasTemp = true
			sl.tempText = fmt.Sprintf("%d°", hwmon.RoundTemp(sn.GPUTempC))
			sl.tempLevel = hwmon.ClassifyCPUGPUTemp(sn.GPUTempC)
		}
		slots = append(slots, sl)
	}

	if !compact && cfg.HardwareShowVRAM && sn.HasVRAM {
		slots = append(slots, hwMetricSlot{
			id:        "vram",
			pctText:   fmt.Sprintf("%d%%", hwmon.RoundPct(sn.VRAMPct)),
			vramLabel: true,
		})
	}

	if !compact && cfg.HardwareShowSSD && showTemps && sn.HasSSDTemp {
		slots = append(slots, hwMetricSlot{
			id:        "ssd",
			hasTemp:   true,
			tempText:  fmt.Sprintf("%d°", hwmon.RoundTemp(sn.SSDTempC)),
			tempLevel: hwmon.ClassifySSDTemp(sn.SSDTempC),
		})
	}

	// Ensure at least CPU + RAM appear if user unchecked everything
	if len(slots) == 0 {
		slots = append(slots,
			hwMetricSlot{id: "cpu", pctText: fmt.Sprintf("%d%%", hwmon.RoundPct(sn.CPUPct))},
			hwMetricSlot{id: "ram", pctText: fmt.Sprintf("%d%%", hwmon.RoundPct(sn.RAMPct))},
		)
	}
	return slots
}

// measureHwTextWidthLog returns a generous tabular logical width for short numeric
// taskbar readouts ("9%", "55%", "100%", "45°", "100°"). Reserves at least 2-digit width
// so fluctuating 1-digit/2-digit numbers (e.g. 8% <-> 21%) NEVER cause horizontal jitter.
func measureHwTextWidthLog(txt string) float32 {
	if txt == "" {
		return 0
	}
	runes := []rune(txt)
	last := runes[len(runes)-1]
	digits := len(runes) - 1
	if digits < 2 {
		digits = 2 // Tabular minimum: 2 digits keeps widget width rock-steady
	}
	var suffixW float32
	switch last {
	case '%':
		suffixW = 11.2
	case '°':
		suffixW = 5.8
	default:
		digits = len(runes)
	}
	return 3.0 + float32(digits)*7.6 + suffixW
}

// measureHwSlotWidthLog returns the logical (96 DPI) width of one metric group on a horizontal taskbar.
func measureHwSlotWidthLog(sl hwMetricSlot) float32 {
	// Outer breathing pad inside each slot
	w := float32(8.0)
	if sl.vramLabel {
		w += 36.0 // "VRAM" label + gap
	} else {
		w += 18.0 // 14px icon + 4px gap
	}
	if sl.pctText != "" {
		w += measureHwTextWidthLog(sl.pctText)
	}
	if sl.hasTemp && sl.tempText != "" {
		if sl.pctText != "" {
			w += 3.5 // gap between % and °
		}
		w += measureHwTextWidthLog(sl.tempText)
	}
	return w
}

func (w *HardwareWidget) computeSizeForTarget(sn hwmon.Snapshot, target taskbarTarget, s float32) (int32, int32) {
	cfg := config.Default()
	if w.cfg != nil {
		cfg = w.cfg.Get()
	}
	return w.computeSizeForConfig(sn, cfg, target, s)
}

func (w *HardwareWidget) computeSizeForConfig(sn hwmon.Snapshot, cfg config.Config, target taskbarTarget, s float32) (int32, int32) {
	if s <= 0 {
		s = 1.0
	}
	slots := buildHwSlots(sn, cfg)

	if !target.isVertical() {
		totalWLog := float32(12.0) // left + right outer padding
		for i, sl := range slots {
			totalWLog += measureHwSlotWidthLog(sl)
			if i < len(slots)-1 {
				totalWLog += 6.0
			}
		}
		bw := int32(totalWLog * s)
		bh := int32(34 * s)
		trayH := target.TrayRc.Bottom - target.TrayRc.Top
		if trayH > 0 {
			maxH := trayH - int32(4*s)
			minH := int32(26 * s)
			if maxH < minH {
				maxH = trayH
			}
			if bh > maxH && maxH > 0 {
				bh = maxH
			}
		}
		return bw, bh
	}

	// Vertical taskbar: stack each metric cleanly
	trayW := target.TrayRc.Right - target.TrayRc.Left
	bw := trayW - int32(6*s)
	if bw < int32(44*s) {
		bw = int32(44 * s)
	}
	if bw > int32(72*s) {
		bw = int32(72 * s)
	}
	if trayW > 0 && bw > trayW-2 {
		bw = trayW - 2
	}
	bh := int32(float32(10+len(slots)*30) * s)
	return bw, bh
}

func computeHwWidgetXY(target taskbarTarget, width, height int32, scale float32, savedPos int, allowSaved bool) (int32, int32) {
	if scale <= 0 {
		scale = 1.0
	}
	bounds := probeTaskbarSafeBounds(target, width, scale)
	if target.isVertical() {
		bounds = probeTaskbarSafeBounds(target, height, scale)
		trayW := target.TrayRc.Right - target.TrayRc.Left
		x := target.TrayRc.Left + (trayW-width)/2
		var y int32
		if allowSaved && savedPos >= 0 {
			y = int32(savedPos)
		} else {
			y = bounds.MaxX - int32(120*scale)
		}
		if y < bounds.MinX {
			y = bounds.MinX
		}
		if y > bounds.MaxX {
			y = bounds.MaxX
		}
		return x, y
	}

	trayH := target.TrayRc.Bottom - target.TrayRc.Top
	y := target.TrayRc.Top + (trayH-height)/2

	var x int32
	if allowSaved && savedPos >= 0 {
		x = int32(savedPos)
	} else {
		// Default: sit cleanly near the right side next to the Battery Bar / System Tray (like TraySense!)
		x = bounds.MaxX
	}
	if x < bounds.MinX {
		x = bounds.MinX
	}
	if x > bounds.MaxX {
		x = bounds.MaxX
	}
	return x, y
}

func (w *HardwareWidget) SyncAndShow() {
	w.sync(true)
}

func (w *HardwareWidget) RefreshUI() {
	w.sync(false)
}

func (w *HardwareWidget) HandleTaskbarCreated() {
	if w == nil {
		return
	}
	w.taskbarHwnd = 0
	w.lastSig = ""
	for _, p := range w.peers {
		p.taskbarHwnd = 0
		p.lastSig = ""
	}
	w.sync(true)
}

func (w *HardwareWidget) EnsureAboveTaskbar() {
	if w == nil || !w.enabled || w.anyDragging() {
		return
	}
	if !w.hiddenFS && isWinVisible(w.hwnd) {
		ensureOverlayAboveTaskbar(w.hwnd, w.taskbarHwnd)
	}
	for _, p := range w.peers {
		if !p.hiddenFS && isWinVisible(p.hwnd) {
			ensureOverlayAboveTaskbar(p.hwnd, p.taskbarHwnd)
		}
	}
}

func hwRenderSignature(sn hwmon.Snapshot, cfg config.Config, light bool, hovered bool, hoverMetric string, scale float32, vertical bool, draggingVis bool, style string) string {
	return fmt.Sprintf("%s|%v|%v|%v|%v|%v|%v|%v|%v|%v|%s|%.2f|%v|%v|%s",
		sn.DisplayKey(),
		cfg.HardwareCompact, cfg.HardwareShowTemps,
		cfg.HardwareShowCPU, cfg.HardwareShowRAM, cfg.HardwareShowGPU, cfg.HardwareShowVRAM, cfg.HardwareShowSSD,
		light, hovered, hoverMetric, scale, vertical, draggingVis, style,
	)
}

func (w *HardwareWidget) sync(forceRedraw bool) {
	if w == nil {
		return
	}
	if !w.enabled {
		w.HideTooltip()
		if isWinVisible(w.hwnd) {
			procShowWindow.Call(w.hwnd, swHide)
		}
		w.hidePeersFrom(0)
		return
	}

	var sn hwmon.Snapshot
	if w.hwMgr != nil {
		sn = w.hwMgr.Snapshot()
	}
	if !sn.HasAnyData() {
		return
	}
	if !w.ensureWindow() {
		return
	}

	allBars := enumerateTaskbars()
	cfg := config.Default()
	if w.cfg != nil {
		cfg = w.cfg.Get()
	}
	targets := selectTaskbars(allBars, cfg.TaskbarMonitor)
	if len(targets) == 0 {
		if isWinVisible(w.hwnd) {
			procShowWindow.Call(w.hwnd, swHide)
		}
		w.hidePeersFrom(0)
		return
	}

	light := isEffectiveTaskbarLightTheme(w.cfg)
	posPreset := cfg.HardwarePosPreset

	layoutHwWindow := func(target taskbarTarget, newScale float32, savedPos int, hasSaved bool) (x, y, width, height int32, effCfg config.Config, autoComp bool) {
		effCfg = cfg
		compactCfg := cfg
		compactCfg.HardwareCompact = true
		var anchor config.WidgetAnchor
		var hasAnchor bool
		if w.cfg != nil {
			anchor, hasAnchor = w.cfg.HardwareAnchorFor(target.Index)
		}
		x, y, width, height, autoComp = resolveTaskbarSlotLayout(
			"hardware",
			target,
			newScale,
			!cfg.HardwareCompact,
			func() (int32, int32) { return w.computeSizeForConfig(sn, cfg, target, newScale) },
			func() (int32, int32) { return w.computeSizeForConfig(sn, compactCfg, target, newScale) },
			func(hw, hh int32) (int32, int32) { return computeHwWidgetXY(target, hw, hh, newScale, -1, false) },
			posPreset,
			savedPos,
			hasSaved,
			anchor,
			hasAnchor,
		)
		if autoComp {
			effCfg = compactCfg
		}
		return x, y, width, height, effCfg, autoComp
	}

	var mainEffCfg config.Config
	mainStyle := effectiveTaskbarRenderStyle(w.cfg, targets[0].Hwnd)
	anyGeomChanged := syncTaskbarWindowSlot(
		w.windowSlot(),
		targets[0],
		forceRedraw,
		w.HideTooltip,
		func(t taskbarTarget, newScale float32) (int32, int32, int32, int32, bool) {
			t0SavedX, t0HasSaved := cfg.HardwareWidgetX, cfg.HardwareWidgetX >= 0
			if w.cfg != nil {
				t0SavedX, t0HasSaved = w.cfg.HardwareWidgetXFor(t.Index, t.IsPrimary)
			}
			var x, y, width, height int32
			var autoComp bool
			x, y, width, height, mainEffCfg, autoComp = layoutHwWindow(t, newScale, t0SavedX, t0HasSaved)
			return x, y, width, height, autoComp
		},
		func(wasHiddenFS, geomChanged, wasVisible bool) bool {
			sig := hwRenderSignature(sn, mainEffCfg, light, w.hovered, w.hoverMetric, w.scale, w.edge.isVertical(), w.dragging && w.dragMoved, mainStyle)
			if forceRedraw || wasHiddenFS || geomChanged || !wasVisible || sig != w.lastSig {
				w.lastSig = sig
				return true
			}
			return false
		},
		func() { w.updateLayeredSurface(sn, mainEffCfg, light, mainStyle) },
	)

	for i := 1; i < len(targets); i++ {
		p := w.ensurePeer(i - 1)
		if p.hwnd == 0 {
			continue
		}
		var peerEffCfg config.Config
		peerStyle := effectiveTaskbarRenderStyle(w.cfg, targets[i].Hwnd)
		if syncTaskbarWindowSlot(
			p.windowSlot(),
			targets[i],
			forceRedraw,
			nil,
			func(t taskbarTarget, newScale float32) (int32, int32, int32, int32, bool) {
				pSavedX, pHasSaved := -1, false
				if w.cfg != nil {
					pSavedX, pHasSaved = w.cfg.HardwareWidgetXFor(t.Index, t.IsPrimary)
				}
				var px, py, pw, ph int32
				var pAutoComp bool
				px, py, pw, ph, peerEffCfg, pAutoComp = layoutHwWindow(t, newScale, pSavedX, pHasSaved)
				return px, py, pw, ph, pAutoComp
			},
			func(wasHiddenFS, geomChanged, wasVisible bool) bool {
				sig := hwRenderSignature(sn, peerEffCfg, light, p.hovered, p.hoverMetric, p.scale, p.edge.isVertical(), p.dragging && p.dragMoved, peerStyle)
				if forceRedraw || wasHiddenFS || geomChanged || !wasVisible || sig != p.lastSig {
					p.lastSig = sig
					return true
				}
				return false
			},
			func() { w.updatePeerSurface(p, sn, peerEffCfg, light, peerStyle) },
		) {
			anyGeomChanged = true
		}
	}
	w.hidePeersFrom(len(targets) - 1)
	if anyGeomChanged {
		coordinateLowerPriorityWidgets("hardware")
	}
}

func (w *HardwareWidget) updateLayeredSurface(sn hwmon.Snapshot, cfg config.Config, light bool, style string) {
	dragVis := w.dragging && w.dragMoved
	presentLayeredCanvas(w.hwnd, w.curX, w.curY, w.curW, w.curH, func(c *canvas) {
		w.slots = renderHardwareTaskbarToCanvasStyled(c, sn, cfg, light, w.scale, w.hovered, w.hoverMetric, w.edge.isVertical(), dragVis, style)
	})
}

func (w *HardwareWidget) updatePeerSurface(p *hwPeer, sn hwmon.Snapshot, cfg config.Config, light bool, style string) {
	if p == nil {
		return
	}
	dragVis := p.dragging && p.dragMoved
	presentLayeredCanvas(p.hwnd, p.curX, p.curY, p.curW, p.curH, func(c *canvas) {
		p.slots = renderHardwareTaskbarToCanvasStyled(c, sn, cfg, light, p.scale, p.hovered, p.hoverMetric, p.edge.isVertical(), dragVis, style)
	})
}

// renderHardwareTaskbarToCanvas draws the TraySense-inspired minimalist hardware telemetry bar
// onto a transparent layered RGBA canvas (matching Vylt's Windows 11 taskbar widgets).
func renderHardwareTaskbarToCanvas(c *canvas, sn hwmon.Snapshot, cfg config.Config, lightTaskbar bool, s float32, hovered bool, hoverMetric string, vertical bool) []hwMetricSlot {
	return renderHardwareTaskbarToCanvasDrag(c, sn, cfg, lightTaskbar, s, hovered, hoverMetric, vertical, false)
}

func renderHardwareTaskbarToCanvasDrag(c *canvas, sn hwmon.Snapshot, cfg config.Config, lightTaskbar bool, s float32, hovered bool, hoverMetric string, vertical bool, draggingVis bool) []hwMetricSlot {
	style := resolveTaskbarRenderStyle(cfg.TaskbarStyle, false)
	return renderHardwareTaskbarToCanvasStyled(c, sn, cfg, lightTaskbar, s, hovered, hoverMetric, vertical, draggingVis, style)
}

func renderHardwareTaskbarToCanvasStyled(c *canvas, sn hwmon.Snapshot, cfg config.Config, lightTaskbar bool, s float32, hovered bool, hoverMetric string, vertical bool, draggingVis bool, style string) []hwMetricSlot {
	if s <= 0 {
		s = 1.0
	}
	cw := float32(c.w)
	ch := float32(c.h)

	drawTaskbarWidgetBackdrop(c, style, lightTaskbar, hovered, draggingVis, s, nil, vertical)
	defer finishTaskbarWidgetCanvas(c, style, lightTaskbar, hovered, draggingVis, s)

	var fg, muted rgba
	if lightTaskbar {
		fg = rgb(22, 24, 29)
		muted = rgb(88, 94, 108)
	} else {
		fg = rgb(238, 240, 244)
		muted = rgb(162, 168, 180)
	}
	_ = hoverMetric

	slots := buildHwSlots(sn, cfg)
	tbFont := "Segoe UI"

	if vertical {
		rowH := float32(28) * s
		curY := 5 * s
		for i := range slots {
			sl := &slots[i]
			sl.rect = rectF{X: 2 * s, Y: curY, W: cw - 4*s, H: rowH}
			valTxt := sl.pctText
			valCol := fg
			if valTxt == "" && sl.hasTemp {
				valTxt = sl.tempText
				valCol = hwThermalColor(sl.tempLevel, fg, lightTaskbar)
			}
			lbl := "CPU"
			switch sl.id {
			case "ram":
				lbl = "RAM"
			case "gpu":
				lbl = "GPU"
			case "vram":
				lbl = "VRM"
			case "ssd":
				lbl = "SSD"
			}
			c.DrawTextAlphaOpticalY(tbFont, lbl, sl.rect.X, curY+1*s, sl.rect.W, 11*s, 8.2*s, fwSemibold, muted, dtCenter)
			c.DrawTextAlphaOpticalY(tbFont, valTxt, sl.rect.X, curY+12*s, sl.rect.W, 14*s, 10.6*s, fwSemibold, valCol, dtCenter)
			curY += rowH + 2*s
		}
		return slots
	}

	curX := 6 * s
	icSz := 14 * s
	valFontSz := 12.2 * s
	lblFontSz := 10.5 * s

	for i := range slots {
		sl := &slots[i]
		slotW := measureHwSlotWidthLog(*sl) * s
		sl.rect = rectF{X: curX, Y: 3 * s, W: slotW, H: ch - 6*s}

		x := curX + 4*s
		icY := (ch - icSz) / 2
		iconCol := rgbaCol(fg.R, fg.G, fg.B, 215)

		if sl.vramLabel {
			c.DrawTextAlphaOpticalY(tbFont, "VRAM", x, 0, 34*s, ch, lblFontSz, fwSemibold, muted, dtLeft)
			x += 36 * s
		} else {
			switch sl.id {
			case "cpu":
				c.DrawCPUIcon(x, icY, icSz, iconCol)
			case "ram":
				c.DrawRAMIcon(x, icY, icSz, iconCol)
			case "gpu":
				c.DrawGPUIcon(x, icY, icSz, iconCol)
			case "ssd":
				c.DrawSSDIcon(x, icY, icSz, iconCol)
			}
			x += 18 * s
		}

		if sl.pctText != "" {
			pw := measureHwTextWidthLog(sl.pctText) * s
			c.DrawTextAlphaOpticalY(tbFont, sl.pctText, x, 0, pw+2*s, ch, valFontSz, fwSemibold, fg, dtLeft)
			x += pw
			if sl.hasTemp {
				x += 3.5 * s
			}
		}

		if sl.hasTemp && sl.tempText != "" {
			tw := measureHwTextWidthLog(sl.tempText) * s
			tCol := hwThermalColor(sl.tempLevel, fg, lightTaskbar)
			c.DrawTextAlphaOpticalY(tbFont, sl.tempText, x, 0, tw+2*s, ch, valFontSz, fwSemibold, tCol, dtLeft)
		}

		curX += slotW + 6*s
	}

	return slots
}

func hitTestHwMetric(slots []hwMetricSlot, x, y float32) string {
	for _, sl := range slots {
		if x >= sl.rect.X && x <= sl.rect.X+sl.rect.W && y >= sl.rect.Y && y <= sl.rect.Y+sl.rect.H {
			return sl.id
		}
	}
	return ""
}

func (w *HardwareWidget) showContextMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	appendItem := func(flags uintptr, id uintptr, text string) {
		if text == "" {
			procAppendMenuW.Call(menu, flags, id, 0)
			return
		}
		ptr, _ := syscall.UTF16PtrFromString(text)
		procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(ptr)))
	}
	chk := func(on bool) uintptr {
		if on {
			return mfString | mfChecked
		}
		return mfString | mfUnchecked
	}

	c := config.Default()
	if w.cfg != nil {
		c = w.cfg.Get()
	}
	tr := i18n.T()

	appendItem(mfString, cmdHwOpenPanel, tr.HwTitle)
	appendItem(mfSeparator, 0, "")
	appendItem(chk(c.HardwareCompact), cmdHwCompact, tr.MenuHwCompact)
	appendItem(chk(c.HardwareShowTemps), cmdHwTemps, tr.MenuHwShowTemps)
	appendItem(mfSeparator, 0, "")
	appendItem(chk(c.HardwareShowCPU), cmdHwCPU, tr.MenuHwShowCPU)
	appendItem(chk(c.HardwareShowRAM), cmdHwRAM, tr.MenuHwShowRAM)
	appendItem(chk(c.HardwareShowGPU), cmdHwGPU, tr.MenuHwShowGPU)
	appendItem(chk(c.HardwareShowVRAM), cmdHwVRAM, tr.MenuHwShowVRAM)
	appendItem(chk(c.HardwareShowSSD), cmdHwSSD, tr.MenuHwShowSSD)
	appendItem(mfSeparator, 0, "")
	posMenu, _, _ := procCreatePopupMenu.Call()
	if posMenu != 0 {
		defer procDestroyMenu.Call(posMenu)
		appendSub := func(id uintptr, label string, checked bool) {
			p, _ := syscall.UTF16PtrFromString(label)
			procAppendMenuW.Call(posMenu, chk(checked), id, uintptr(unsafe.Pointer(p)))
		}
		appendSub(cmdHwPosAuto, tr.MenuPosAuto, c.HardwarePosPreset == "" && !w.cfg.HasCustomHardwarePos())
		appendSub(cmdHwPosLeft, tr.MenuPosLeft, c.HardwarePosPreset == "left")
		appendSub(cmdHwPosRight, tr.MenuPosRight, c.HardwarePosPreset == "right")
		pLbl, _ := syscall.UTF16PtrFromString(tr.MenuSubPosition)
		procAppendMenuW.Call(menu, mfPopup|mfString, posMenu, uintptr(unsafe.Pointer(pLbl)))
	}
	appendItem(chk(c.TaskbarLocked), cmdHwLockPos, tr.MenuLockBarPos)
	appendItem(mfString, cmdHwResetPos, tr.MenuResetHwPos)
	appendItem(mfString, cmdHwSettings, tr.MenuSettings)
	appendItem(mfSeparator, 0, "")
	appendItem(mfString, cmdHwHide, tr.HideFromTaskbar)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRightButton|tpmBottomAlign|tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	procPostMessageW.Call(hwnd, wmNull, 0, 0)

	if w.cfg == nil {
		return
	}
	peer := w.findPeerByHwnd(hwnd)
	anchorX, anchorY, monH := w.curX, w.curY, w.monitorH
	anchorW, anchorH, anchorEdge := w.curW, w.curH, w.edge
	if peer != nil {
		anchorX, anchorY, monH = peer.curX, peer.curY, peer.monitorH
		anchorW, anchorH, anchorEdge = peer.curW, peer.curH, peer.edge
	}
	switch cmd {
	case cmdHwOpenPanel:
		if w.onToggleFlyout != nil {
			ax, ay := widgetAnchorPoint(anchorX, anchorY, anchorW, anchorH, anchorEdge)
			w.onToggleFlyout(ax, ay, monH)
		}
	case cmdHwCompact:
		w.ToggleCompact()
	case cmdHwTemps:
		_ = w.cfg.SetHardwareShowTemps(!c.HardwareShowTemps)
		w.lastSig = ""
		w.SyncAndShow()
		coordinateTaskbarWidgets("hardware")
	case cmdHwCPU:
		_ = w.cfg.SetHardwareShowCPU(!c.HardwareShowCPU)
		w.lastSig = ""
		w.SyncAndShow()
		coordinateTaskbarWidgets("hardware")
	case cmdHwRAM:
		_ = w.cfg.SetHardwareShowRAM(!c.HardwareShowRAM)
		w.lastSig = ""
		w.SyncAndShow()
		coordinateTaskbarWidgets("hardware")
	case cmdHwGPU:
		_ = w.cfg.SetHardwareShowGPU(!c.HardwareShowGPU)
		w.lastSig = ""
		w.SyncAndShow()
		coordinateTaskbarWidgets("hardware")
	case cmdHwVRAM:
		_ = w.cfg.SetHardwareShowVRAM(!c.HardwareShowVRAM)
		w.lastSig = ""
		w.SyncAndShow()
		coordinateTaskbarWidgets("hardware")
	case cmdHwSSD:
		_ = w.cfg.SetHardwareShowSSD(!c.HardwareShowSSD)
		w.lastSig = ""
		w.SyncAndShow()
		coordinateTaskbarWidgets("hardware")
	case cmdHwPosAuto:
		w.SetPositionPreset("")
	case cmdHwPosLeft:
		w.SetPositionPreset("left")
	case cmdHwPosRight:
		w.SetPositionPreset("right")
	case cmdHwLockPos:
		_ = w.cfg.SetTaskbarLocked(!c.TaskbarLocked)
	case cmdHwResetPos:
		w.ResetPosition()
	case cmdHwSettings:
		if peer != nil && activeApp != nil && activeApp.flyout != nil {
			ax, ay := widgetAnchorPoint(anchorX, anchorY, anchorW, anchorH, anchorEdge)
			activeApp.flyout.ShowSettingsAt(ax, ay, monH)
		} else if w.onOpenSettings != nil {
			w.onOpenSettings()
		}
	case cmdHwHide:
		w.SetEnabled(false)
		if activeApp != nil {
			activeApp.syncHardwarePause()
		}
	}
}

func hwWidgetWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	w := activeHwWidget
	if w == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return ret
	}
	peer := w.findPeerByHwnd(hwnd)

	switch msg {
	case wmMouseActivate:
		return maNoActivate
	case wmSetCursor:
		if peer != nil {
			setTaskbarWidgetCursor(peer.dragging, peer.dragMoved, peer.edge.isVertical())
		} else {
			setTaskbarWidgetCursor(w.dragging, w.dragMoved, w.edge.isVertical())
		}
		return 1
	case wmDestroy:
		if peer != nil {
			peer.hwnd = 0
			peer.taskbarHwnd = 0
			peer.dragging = false
			peer.dragMoved = false
			peer.tracking = false
			peer.hovered = false
			peer.hoverMetric = ""
			peer.lastSig = ""
		} else if hwnd == w.hwnd {
			w.hwnd = 0
			w.taskbarHwnd = 0
			w.dragging = false
			w.dragMoved = false
			w.tracking = false
			w.hovered = false
			w.hoverMetric = ""
			w.lastSig = ""
		}
		return 0
	case wmCaptureChanged:
		if peer != nil {
			if peer.dragging {
				wasMoved := peer.dragMoved
				peer.dragging = false
				peer.dragMoved = false
				if wasMoved {
					peer.lastSig = ""
					w.sync(true)
				}
			}
		} else if w.dragging {
			wasMoved := w.dragMoved
			w.dragging = false
			w.dragMoved = false
			if wasMoved {
				w.lastSig = ""
				w.sync(true)
			}
		}
		return 0
	case wmTimer:
		if wParam == timerHwSync && hwnd == w.hwnd {
			if !w.anyDragging() {
				w.sync(false)
			}
			return 0
		}
		if wParam == timerHwTooltipDwell && hwnd == w.hwnd {
			procKillTimer.Call(w.hwnd, timerHwTooltipDwell)
			w.hoverDwellArmd = false
			if w.tooltip != nil && !w.anyDragging() && (w.hovered || peerHoveredHw(w)) {
				if activeHwFlyout == nil || !activeHwFlyout.IsVisible() {
					if w.hwMgr != nil {
						w.tooltip.Show(w.hwMgr.Snapshot(), w.hoverTipMetric, w.hoverAnchorX, w.hoverAnchorY, w.hoverMonH, w.hoverScale)
					}
				}
			}
			return 0
		}

	case wmMouseMove:
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))

		if peer != nil {
			if peer.dragging {
				w.handlePeerDragMove(peer)
				return 0
			}
			if !peer.tracking {
				peer.tracking = true
				beginTrackMouseLeave(peer.hwnd)
			}
			hit := hitTestHwMetric(peer.slots, mx, my)
			if !peer.hovered || peer.hoverMetric != hit {
				peer.hovered = true
				peer.hoverMetric = hit
				w.sync(true)
				w.armTooltipFor(hit, peer.curX, peer.curY, peer.curW, peer.curH, peer.edge, peer.monitorH, peer.scale, peer.slots)
			}
			return 0
		}

		if w.dragging {
			w.handleMainDragMove()
			return 0
		}
		if !w.tracking {
			w.tracking = true
			beginTrackMouseLeave(w.hwnd)
		}
		hit := hitTestHwMetric(w.slots, mx, my)
		if !w.hovered || w.hoverMetric != hit {
			w.hovered = true
			w.hoverMetric = hit
			w.sync(true)
			w.armTooltipFor(hit, w.curX, w.curY, w.curW, w.curH, w.edge, w.monitorH, w.scale, w.slots)
		}
		return 0

	case wmMouseLeave:
		if peer != nil {
			peer.tracking = false
			peer.hovered = false
			peer.hoverMetric = ""
			w.HideTooltip()
			w.sync(true)
			return 0
		}
		w.tracking = false
		w.hovered = false
		w.hoverMetric = ""
		w.HideTooltip()
		w.sync(true)
		return 0

	case wmLButtonDown:
		w.HideTooltip()
		if peer != nil {
			peer.beginDrag(peer.hwnd, peer.curX, peer.curY, peer.edge, w.isLocked())
			return 0
		}
		w.beginDrag(w.hwnd, w.curX, w.curY, w.edge, w.isLocked())
		return 0

	case wmLButtonUp:
		var saveX func(int, bool, int) error
		var saveAnchor func(int, config.WidgetAnchor) error
		if w.cfg != nil {
			saveX = w.cfg.SetHardwareWidgetXFor
			saveAnchor = w.cfg.SetHardwareAnchorFor
		}
		if peer != nil {
			if peer.endDrag("hardware", peer.targetIndex, peer.isPrimary, peer.taskbarHwnd, peer.curX, peer.curY, peer.curW, peer.curH, peer.edge, peer.scale, saveX, saveAnchor, func() {
				peer.lastSig = ""
				w.sync(true)
			}) {
				return 0
			}
			if w.onToggleFlyout != nil {
				ax, ay := widgetAnchorPoint(peer.curX, peer.curY, peer.curW, peer.curH, peer.edge)
				w.onToggleFlyout(ax, ay, peer.monitorH)
			}
			return 0
		}
		if w.endDrag("hardware", w.targetIndex, w.isPrimary, w.taskbarHwnd, w.curX, w.curY, w.curW, w.curH, w.edge, w.scale, saveX, saveAnchor, func() {
			w.lastSig = ""
			w.sync(true)
		}) {
			return 0
		}
		if w.onToggleFlyout != nil {
			ax, ay := widgetAnchorPoint(w.curX, w.curY, w.curW, w.curH, w.edge)
			w.onToggleFlyout(ax, ay, w.monitorH)
		}
		return 0

	case wmMButtonUp:
		w.HideTooltip()
		w.ToggleCompact()
		return 0

	case wmRButtonUp:
		w.HideTooltip()
		w.showContextMenu(hwnd)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func peerHoveredHw(w *HardwareWidget) bool {
	for _, p := range w.peers {
		if p.hovered {
			return true
		}
	}
	return false
}

func (w *HardwareWidget) armTooltipFor(metric string, winX, winY, winW, winH int32, edge taskbarEdge, monH uintptr, scale float32, slots []hwMetricSlot) {
	if w.tooltip == nil || metric == "" {
		return
	}
	if activeHwFlyout != nil && activeHwFlyout.IsVisible() {
		w.HideTooltip()
		return
	}
	ax, ay := widgetAnchorPoint(winX, winY, winW, winH, edge)
	if !edge.isVertical() {
		for _, sl := range slots {
			if sl.id == metric {
				ax = winX + int32(sl.rect.X+sl.rect.W/2)
				break
			}
		}
	}
	w.hoverAnchorX = ax
	w.hoverAnchorY = ay
	w.hoverMonH = monH
	w.hoverScale = scale
	w.hoverTipMetric = metric

	// If tooltip is already visible, switch metric smoothly right away!
	if w.tooltip.IsVisible() {
		if w.hwMgr != nil {
			w.tooltip.Show(w.hwMgr.Snapshot(), metric, ax, ay, monH, scale)
		}
		return
	}
	w.hoverDwellArmd = true
	procSetTimer.Call(w.hwnd, timerHwTooltipDwell, 280, 0)
}

func (w *HardwareWidget) handleMainDragMove() {
	if _, justStarted := w.stepDrag("hardware", w.hwnd, w.taskbarHwnd, &w.curX, &w.curY, w.curW, w.curH, w.edge, w.scale, w.isLocked()); justStarted && w.hwMgr != nil {
		effCfg := config.Default()
		if w.cfg != nil {
			effCfg = w.cfg.Get()
		}
		if w.autoCompact {
			effCfg.HardwareCompact = true
		}
		w.updateLayeredSurface(w.hwMgr.Snapshot(), effCfg, isEffectiveTaskbarLightTheme(w.cfg), effectiveTaskbarRenderStyle(w.cfg, w.taskbarHwnd))
	}
}

func (w *HardwareWidget) handlePeerDragMove(p *hwPeer) {
	if _, justStarted := p.stepDrag("hardware", p.hwnd, p.taskbarHwnd, &p.curX, &p.curY, p.curW, p.curH, p.edge, p.scale, w.isLocked()); justStarted && w.hwMgr != nil {
		effCfg := config.Default()
		if w.cfg != nil {
			effCfg = w.cfg.Get()
		}
		if p.autoCompact {
			effCfg.HardwareCompact = true
		}
		w.updatePeerSurface(p, w.hwMgr.Snapshot(), effCfg, isEffectiveTaskbarLightTheme(w.cfg), effectiveTaskbarRenderStyle(w.cfg, p.taskbarHwnd))
	}
}
