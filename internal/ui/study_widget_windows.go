//go:build windows

package ui

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"vylt/internal/config"
	"vylt/internal/i18n"
	"vylt/internal/study"
)

const (
	timerStudySync         = 50
	timerStudyTooltipDwell = 51

	cmdStudyToggleStart  = 4001
	cmdStudySkipPhase    = 4002
	cmdStudyReset        = 4003
	cmdStudyPresetClass  = 4004
	cmdStudyPresetDeep   = 4005
	cmdStudyPresetSprint = 4006
	cmdStudyCompact      = 4007
	cmdStudyPosAuto      = 4008
	cmdStudyPosLeft      = 4009
	cmdStudyPosRight     = 4010
	cmdStudyResetPos     = 4011
	cmdStudyLockPos      = 4012
	cmdStudyHide         = 4013
	cmdStudyDevMode      = 4014
)

// studyPhaseColor returns the semantic accent color for the Pomodoro phase & running state:
// indigo/violet (#818CF8) in focus, emerald (#34D399) in break, amber (#FBBF24) when paused.
func studyPhaseColor(sn study.Snapshot, light bool) rgba {
	switch sn.Phase {
	case study.PhaseFocus:
		if !sn.Running {
			if light {
				return rgb(217, 119, 6)
			}
			return rgb(251, 191, 36) // #FBBF24
		}
		if light {
			return rgb(99, 102, 241)
		}
		return rgb(129, 140, 248) // #818CF8
	case study.PhaseShortBreak, study.PhaseLongBreak:
		if !sn.Running {
			if light {
				return rgb(217, 119, 6)
			}
			return rgb(251, 191, 36) // #FBBF24
		}
		if light {
			return rgb(16, 185, 129)
		}
		return rgb(52, 211, 153) // #34D399
	default:
		if light {
			return rgb(99, 102, 241)
		}
		return rgb(129, 140, 248)
	}
}

func studyPhaseShortBadge(sn study.Snapshot, tr i18n.Strings) string {
	switch sn.Phase {
	case study.PhaseFocus:
		if !sn.Running {
			return strings.ToUpper(tr.StudyPaused)
		}
		return strings.ToUpper(tr.StudyFocus)
	case study.PhaseShortBreak, study.PhaseLongBreak:
		if !sn.Running {
			return strings.ToUpper(tr.StudyPaused)
		}
		if strings.HasPrefix(strings.ToLower(tr.StudyShortBreak), "pausa") {
			return "PAUSA"
		}
		return "BREAK"
	default:
		return strings.ToUpper(tr.StudyReady)
	}
}

func studyPhaseFullLabel(sn study.Snapshot, tr i18n.Strings) string {
	switch sn.Phase {
	case study.PhaseFocus:
		if !sn.Running {
			return tr.StudyFocus + " · " + tr.StudyPaused
		}
		return tr.StudyFocus
	case study.PhaseShortBreak:
		if !sn.Running {
			return tr.StudyShortBreak + " · " + tr.StudyPaused
		}
		return tr.StudyShortBreak
	case study.PhaseLongBreak:
		if !sn.Running {
			return tr.StudyLongBreak + " · " + tr.StudyPaused
		}
		return tr.StudyLongBreak
	default:
		return tr.StudyReady
	}
}

type studyPeer struct {
	hwnd        uintptr
	scale       float32
	hovered     bool
	tracking    bool
	hiddenFS    bool
	autoCompact bool
	monitorH    uintptr
	taskbarHwnd uintptr
	targetIndex int
	isPrimary   bool
	edge        taskbarEdge
	taskbarDragState
	curX    int32
	curY    int32
	curW    int32
	curH    int32
	lastSig string
}

func (p *studyPeer) windowSlot() taskbarWindowSlot {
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

// StudyWidget renders Vylt's 4th independent taskbar island (Study / Pomodoro timer)
// directly on the Windows 11 taskbar with multi-monitor peers, drag-and-snap, and hover tooltip.
type StudyWidget struct {
	hwnd               uintptr
	hInstance          uintptr
	className          *uint16
	studyMgr           *study.Manager
	cfg                *config.Store
	snap               study.Snapshot
	hasSnap            bool
	onToggleFlyout     func(anchorX, anchorY int32, monH uintptr)
	onToggleStartPause func()
	onPresetSelected   func(presetID string)
	onToggleDevMode    func()

	scale       float32
	hovered     bool
	tracking    bool
	enabled     bool
	hiddenFS    bool
	autoCompact bool
	monitorH    uintptr
	taskbarHwnd uintptr
	targetIndex int
	isPrimary   bool
	edge        taskbarEdge
	lastSig     string

	peers []*studyPeer

	// Drag state
	taskbarDragState
	curX int32
	curY int32
	curW int32
	curH int32

	// Hover tooltip
	tooltip        *StudyTooltip
	hoverDwellArmd bool
	hoverAnchorX   int32
	hoverAnchorY   int32
	hoverMonH      uintptr
	hoverScale     float32
}

func (w *StudyWidget) windowSlot() taskbarWindowSlot {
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

var activeStudyWidget *StudyWidget

func newStudyWidget(hInstance uintptr, studyMgr *study.Manager, cfg *config.Store) (*StudyWidget, error) {
	w := &StudyWidget{
		hInstance: hInstance,
		studyMgr:  studyMgr,
		cfg:       cfg,
		scale:     1.0,
		enabled:   cfg == nil || cfg.Get().StudyWidget,
	}
	if studyMgr != nil {
		w.snap = studyMgr.Snapshot()
		w.hasSnap = true
	}
	activeStudyWidget = w

	className, _ := syscall.UTF16PtrFromString("VyltStudyWidgetWnd")
	w.className = className
	cursor, _, _ := procLoadCursorW.Call(0, idcHand)

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(studyWidgetWndProc),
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

func (w *StudyWidget) createMainWindow() error {
	hwnd, err := createTaskbarOverlayWindow(w.className, "Vylt Study Bar", 142, 34, w.hInstance)
	if err != nil {
		return err
	}
	w.hwnd = hwnd
	w.taskbarHwnd = 0
	w.lastSig = ""
	w.applyStylingTo(hwnd)
	procSetTimer.Call(w.hwnd, timerStudySync, 1000, 0)
	return nil
}

func (w *StudyWidget) ensureWindow() bool {
	if isWinHandleValid(w.hwnd) {
		return true
	}
	w.hwnd = 0
	w.taskbarHwnd = 0
	w.lastSig = ""
	return w.createMainWindow() == nil
}

func (w *StudyWidget) applyStylingTo(hwnd uintptr) {
	applyTaskbarWidgetDWMStyling(hwnd, w.cfg)
}

func (w *StudyWidget) applyStyling() {
	w.applyStylingTo(w.hwnd)
	for _, p := range w.peers {
		w.applyStylingTo(p.hwnd)
	}
}

func (w *StudyWidget) currentSnapshot() study.Snapshot {
	if w.studyMgr != nil {
		return w.studyMgr.Snapshot()
	}
	if w.hasSnap {
		return w.snap
	}
	return study.Snapshot{
		Phase:        study.PhaseIdle,
		RemainingSec: 25 * 60,
		TotalSec:     25 * 60,
		DailyGoal:    4,
	}
}

// SetSnapshot updates the cached snapshot and redraws the taskbar island immediately.
func (w *StudyWidget) SetSnapshot(sn study.Snapshot) {
	if w == nil {
		return
	}
	w.snap = sn
	w.hasSnap = true
	w.sync(false)
}

// RefreshFromConfig reloads visibility/compact/position preferences from Config and resyncs.
func (w *StudyWidget) RefreshFromConfig() {
	if w == nil {
		return
	}
	if w.cfg != nil {
		w.enabled = w.cfg.Get().StudyWidget
	}
	w.lastSig = ""
	for _, p := range w.peers {
		p.lastSig = ""
	}
	if !w.enabled {
		w.HideTooltip()
		if isWinVisible(w.hwnd) {
			procShowWindow.Call(w.hwnd, swHide)
		}
		w.hidePeersFrom(0)
		coordinateTaskbarWidgets("study")
		return
	}
	w.SyncAndShow()
	coordinateTaskbarWidgets("study")
}

func (w *StudyWidget) RefreshTheme() {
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

func (w *StudyWidget) SetEnabled(enabled bool) {
	w.enabled = enabled
	if w.cfg != nil {
		_ = w.cfg.SetStudyWidget(enabled)
	}
	if !enabled {
		w.HideTooltip()
		if isWinVisible(w.hwnd) {
			procShowWindow.Call(w.hwnd, swHide)
		}
		w.hidePeersFrom(0)
		coordinateTaskbarWidgets("study")
		return
	}
	w.lastSig = ""
	w.SyncAndShow()
	coordinateTaskbarWidgets("study")
}

func (w *StudyWidget) ToggleCompact() {
	if w.cfg == nil {
		return
	}
	_ = w.cfg.SetStudyCompact(!w.cfg.Get().StudyCompact)
	w.lastSig = ""
	w.SyncAndShow()
	coordinateTaskbarWidgets("study")
}

func (w *StudyWidget) ResetPosition() {
	if w.cfg == nil {
		return
	}
	_ = w.cfg.SetStudyWidgetX(-1)
	w.lastSig = ""
	w.SyncAndShow()
	coordinateTaskbarWidgets("study")
}

func (w *StudyWidget) SetPositionPreset(preset string) {
	if w.cfg == nil {
		return
	}
	_ = w.cfg.SetStudyPosPreset(preset)
	w.lastSig = ""
	w.SyncAndShow()
	coordinateTaskbarWidgets("study")
}

func (w *StudyWidget) isLocked() bool {
	return w.cfg != nil && w.cfg.Get().TaskbarLocked
}

func (w *StudyWidget) anyDragging() bool {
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

func (w *StudyWidget) HideTooltip() {
	if w == nil {
		return
	}
	if w.hoverDwellArmd {
		w.hoverDwellArmd = false
		if w.hwnd != 0 {
			procKillTimer.Call(w.hwnd, timerStudyTooltipDwell)
		}
	}
	if w.tooltip != nil {
		w.tooltip.Hide()
	}
}

func (w *StudyWidget) ensurePeer(idx int) *studyPeer {
	for len(w.peers) <= idx {
		w.peers = append(w.peers, &studyPeer{scale: 1.0})
	}
	p := w.peers[idx]
	if !isWinHandleValid(p.hwnd) {
		hwnd, _ := createTaskbarOverlayWindow(w.className, "Vylt Study Bar", 142, 34, w.hInstance)
		p.hwnd = hwnd
		p.taskbarHwnd = 0
		p.scale = 1.0
		p.lastSig = ""
		w.applyStylingTo(hwnd)
	}
	return p
}

func (w *StudyWidget) hidePeersFrom(start int) {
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

func (w *StudyWidget) findPeerByHwnd(hwnd uintptr) *studyPeer {
	for _, p := range w.peers {
		if p.hwnd == hwnd {
			return p
		}
	}
	return nil
}

func (w *StudyWidget) AnchorForMonitor(monH uintptr) (int32, int32, uintptr, bool) {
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

func (w *StudyWidget) computeSizeForTarget(sn study.Snapshot, target taskbarTarget, s float32) (int32, int32) {
	cfg := config.Default()
	if w.cfg != nil {
		cfg = w.cfg.Get()
	}
	return w.computeSizeForConfig(sn, cfg, target, s)
}

func (w *StudyWidget) computeSizeForConfig(sn study.Snapshot, cfg config.Config, target taskbarTarget, s float32) (int32, int32) {
	if s <= 0 {
		s = 1.0
	}
	if !target.isVertical() {
		totalWLog := float32(138.0)
		if cfg.StudyCompact {
			totalWLog = 82.0
		} else if sn.DNDActive {
			totalWLog = 148.0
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
	bh := int32(48 * s)
	return bw, bh
}

func computeStudyWidgetXY(target taskbarTarget, width, height int32, scale float32, savedPos int, allowSaved bool) (int32, int32) {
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
			y = bounds.MinX + int32(80*scale)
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
		// Default: sit cleanly near the left side next to the Media Bar
		x = bounds.MinX
	}
	if x < bounds.MinX {
		x = bounds.MinX
	}
	if x > bounds.MaxX {
		x = bounds.MaxX
	}
	return x, y
}

func (w *StudyWidget) SyncAndShow() {
	w.sync(true)
}

func (w *StudyWidget) RefreshUI() {
	w.sync(false)
}

func (w *StudyWidget) HandleTaskbarCreated() {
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

func (w *StudyWidget) EnsureAboveTaskbar() {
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

func studyRenderSignature(sn study.Snapshot, cfg config.Config, light bool, hovered bool, scale float32, vertical bool, draggingVis bool, style string) string {
	return fmt.Sprintf("%s|%v|%v|%v|%.2f|%v|%v|%s|%s",
		sn.DisplayKey(), cfg.StudyCompact, light, hovered, scale, vertical, draggingVis, string(i18n.Current()), style,
	)
}

func (w *StudyWidget) sync(forceRedraw bool) {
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
	if !w.ensureWindow() {
		return
	}

	sn := w.currentSnapshot()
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
	posPreset := cfg.StudyPosPreset

	layoutStudyWindow := func(target taskbarTarget, newScale float32, savedPos int, hasSaved bool) (x, y, width, height int32, effCfg config.Config, autoComp bool) {
		effCfg = cfg
		compactCfg := cfg
		compactCfg.StudyCompact = true
		var anchor config.WidgetAnchor
		var hasAnchor bool
		if w.cfg != nil {
			anchor, hasAnchor = w.cfg.StudyAnchorFor(target.Index)
		}
		x, y, width, height, autoComp = resolveTaskbarSlotLayout(
			"study",
			target,
			newScale,
			!cfg.StudyCompact,
			func() (int32, int32) { return w.computeSizeForConfig(sn, cfg, target, newScale) },
			func() (int32, int32) { return w.computeSizeForConfig(sn, compactCfg, target, newScale) },
			func(sw, sh int32) (int32, int32) { return computeStudyWidgetXY(target, sw, sh, newScale, -1, false) },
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
			t0SavedX, t0HasSaved := cfg.StudyWidgetX, cfg.StudyWidgetX >= 0
			if w.cfg != nil {
				t0SavedX, t0HasSaved = w.cfg.StudyWidgetXFor(t.Index, t.IsPrimary)
			}
			var x, y, width, height int32
			var autoComp bool
			x, y, width, height, mainEffCfg, autoComp = layoutStudyWindow(t, newScale, t0SavedX, t0HasSaved)
			return x, y, width, height, autoComp
		},
		func(wasHiddenFS, geomChanged, wasVisible bool) bool {
			sig := studyRenderSignature(sn, mainEffCfg, light, w.hovered, w.scale, w.edge.isVertical(), w.dragging && w.dragMoved, mainStyle)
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
					pSavedX, pHasSaved = w.cfg.StudyWidgetXFor(t.Index, t.IsPrimary)
				}
				var px, py, pw, ph int32
				var pAutoComp bool
				px, py, pw, ph, peerEffCfg, pAutoComp = layoutStudyWindow(t, newScale, pSavedX, pHasSaved)
				return px, py, pw, ph, pAutoComp
			},
			func(wasHiddenFS, geomChanged, wasVisible bool) bool {
				sig := studyRenderSignature(sn, peerEffCfg, light, p.hovered, p.scale, p.edge.isVertical(), p.dragging && p.dragMoved, peerStyle)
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
		coordinateLowerPriorityWidgets("study")
	}
}

func (w *StudyWidget) updateLayeredSurface(sn study.Snapshot, cfg config.Config, light bool, style string) {
	dragVis := w.dragging && w.dragMoved
	presentLayeredCanvas(w.hwnd, w.curX, w.curY, w.curW, w.curH, func(c *canvas) {
		renderStudyTaskbarToCanvasStyled(c, sn, cfg, light, w.scale, w.hovered, w.edge.isVertical(), dragVis, style)
	})
}

func (w *StudyWidget) updatePeerSurface(p *studyPeer, sn study.Snapshot, cfg config.Config, light bool, style string) {
	if p == nil {
		return
	}
	dragVis := p.dragging && p.dragMoved
	presentLayeredCanvas(p.hwnd, p.curX, p.curY, p.curW, p.curH, func(c *canvas) {
		renderStudyTaskbarToCanvasStyled(c, sn, cfg, light, p.scale, p.hovered, p.edge.isVertical(), dragVis, style)
	})
}

// renderStudyTaskbarToCanvas draws the minimalist Pomodoro taskbar island onto a transparent RGBA canvas.
func renderStudyTaskbarToCanvas(c *canvas, sn study.Snapshot, cfg config.Config, lightTaskbar bool, s float32, hovered bool, vertical bool) {
	renderStudyTaskbarToCanvasDrag(c, sn, cfg, lightTaskbar, s, hovered, vertical, false)
}

func renderStudyTaskbarToCanvasDrag(c *canvas, sn study.Snapshot, cfg config.Config, lightTaskbar bool, s float32, hovered bool, vertical bool, draggingVis bool) {
	style := resolveTaskbarRenderStyle(cfg.TaskbarStyle, false)
	renderStudyTaskbarToCanvasStyled(c, sn, cfg, lightTaskbar, s, hovered, vertical, draggingVis, style)
}

func renderStudyTaskbarToCanvasStyled(c *canvas, sn study.Snapshot, cfg config.Config, lightTaskbar bool, s float32, hovered bool, vertical bool, draggingVis bool, style string) {
	if s <= 0 {
		s = 1.0
	}
	cw := float32(c.w)
	ch := float32(c.h)

	drawTaskbarWidgetBackdrop(c, style, lightTaskbar, hovered, draggingVis, s, nil, vertical)
	defer finishTaskbarWidgetCanvas(c, style, lightTaskbar, hovered, draggingVis, s)

	var fg, trackCol rgba
	if lightTaskbar {
		fg = rgb(22, 24, 29)
		trackCol = rgbaCol(24, 24, 27, 36)
	} else {
		fg = rgb(238, 240, 244)
		trackCol = rgbaCol(255, 255, 255, 42)
	}

	accent := studyPhaseColor(sn, lightTaskbar)
	timeTxt := sn.FormattedTime()
	prog := float32(sn.Progress())
	if sn.Phase == study.PhaseIdle {
		prog = 0
	}
	tbFont := "Segoe UI"

	if vertical {
		ringR := 7.5 * s
		c.DrawCircularProgressRing(cw/2, 14*s, ringR, 2.0*s, prog, trackCol, accent)
		c.FillCircle(cw/2, 14*s, 2.4*s, accent)
		c.DrawTextAlphaOpticalY(tbFont, timeTxt, 2*s, 25*s, cw-4*s, 16*s, 10.6*s, fwSemibold, fg, dtCenter)
		return
	}

	// Left circular progress ring
	ringR := 7.5 * s
	ringCX := 16.5 * s
	ringCY := ch / 2
	c.DrawCircularProgressRing(ringCX, ringCY, ringR, 2.0*s, prog, trackCol, accent)
	if sn.Running {
		c.FillCircle(ringCX, ringCY, 2.5*s, accent)
	} else if sn.Phase != study.PhaseIdle {
		// Mini pause bars inside ring
		barW := 1.6 * s
		barH := 5.6 * s
		c.FillRoundedRect(ringCX-2.4*s, ringCY-barH/2, barW, barH, 0.7*s, accent)
		c.FillRoundedRect(ringCX+0.8*s, ringCY-barH/2, barW, barH, 0.7*s, accent)
	} else {
		c.FillCircle(ringCX, ringCY, 2.0*s, rgbaCol(accent.R, accent.G, accent.B, 175))
	}

	// Tabular timer readout ("25:00")
	timeX := ringCX + ringR + 6.5*s
	timeW := 44.0 * s
	c.DrawTextAlphaOpticalY(tbFont, timeTxt, timeX, 0, timeW, ch, 12.6*s, fwSemibold, fg, dtLeft)

	if cfg.StudyCompact {
		return
	}

	// Right phase badge pill ("FOCO" / "PAUSA" / "PRONTO") + optional mini DND crescent
	tr := i18n.T()
	badgeTxt := studyPhaseShortBadge(sn, tr)
	badgeX := timeX + timeW + 3*s
	badgeH := 17 * s
	badgeY := (ch - badgeH) / 2
	rightPad := 8 * s
	dndW := float32(0)
	if sn.DNDActive {
		dndW = 14 * s
	}
	badgeW := cw - badgeX - rightPad - dndW
	if badgeW < 34*s {
		badgeW = 34 * s
	}
	badgeBg := rgbaCol(accent.R, accent.G, accent.B, 30)
	if lightTaskbar {
		badgeBg = rgbaCol(accent.R, accent.G, accent.B, 28)
	}
	c.FillRoundedRect(badgeX, badgeY, badgeW, badgeH, badgeH/2, badgeBg)
	c.DrawTextAlphaOpticalY(tbFont, badgeTxt, badgeX, badgeY, badgeW, badgeH, 8.2*s, fwBold, accent, dtCenter)

	if sn.DNDActive {
		// Small crescent moon DND indicator
		mx := cw - rightPad - 5*s
		my := ch / 2
		c.DrawStudyDNDIcon(mx-4.5*s, my-4.5*s, 9*s, accent)
	}
}

// DrawStudyDNDIcon draws a clean vector crescent moon icon for Study Do-Not-Disturb mode.
func (c *canvas) DrawStudyDNDIcon(x, y, sz float32, col rgba) {
	cx := x + sz/2
	cy := y + sz/2
	r := sz * 0.40
	stroke := sz * 0.22
	if stroke < 1.4 {
		stroke = 1.4
	}
	c.DrawCircularProgressRing(cx, cy, r, stroke, 0.68, rgbaCol(0, 0, 0, 0), col)
	c.FillCircle(cx+r*0.55, cy-r*0.45, stroke*0.42, col)
}

func (w *StudyWidget) showContextMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	appendTo := func(target uintptr, flags uintptr, id uintptr, text string) {
		if text == "" {
			procAppendMenuW.Call(target, flags, id, 0)
			return
		}
		ptr, _ := syscall.UTF16PtrFromString(text)
		procAppendMenuW.Call(target, flags, id, uintptr(unsafe.Pointer(ptr)))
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
	sn := w.currentSnapshot()
	tr := i18n.T()

	toggleLbl := tr.StudyStart
	if sn.Running {
		toggleLbl = tr.StudyPause
	} else if sn.Phase != study.PhaseIdle {
		toggleLbl = tr.StudyResume
	}

	appendTo(menu, mfString, cmdStudyToggleStart, toggleLbl)
	appendTo(menu, mfString, cmdStudySkipPhase, tr.StudySkip)
	appendTo(menu, mfString, cmdStudyReset, tr.StudyReset)
	appendTo(menu, mfSeparator, 0, "")

	if presetMenu, _, _ := procCreatePopupMenu.Call(); presetMenu != 0 {
		defer procDestroyMenu.Call(presetMenu)
		appendTo(presetMenu, chk(c.StudyPreset == string(study.PresetClassic)), cmdStudyPresetClass, tr.StudyPresetClassic)
		appendTo(presetMenu, chk(c.StudyPreset == string(study.PresetDeep)), cmdStudyPresetDeep, tr.StudyPresetDeep)
		appendTo(presetMenu, chk(c.StudyPreset == string(study.PresetSprint)), cmdStudyPresetSprint, tr.StudyPresetSprint)
		appendTo(menu, mfPopup|mfString, presetMenu, "Presets")
	}

	appendTo(menu, chk(c.StudyCompact), cmdStudyCompact, tr.StudyCompactLabel)
	appendTo(menu, chk(c.DevMode), cmdStudyDevMode, tr.DevModeLabel)
	appendTo(menu, mfSeparator, 0, "")

	if posMenu, _, _ := procCreatePopupMenu.Call(); posMenu != 0 {
		defer procDestroyMenu.Call(posMenu)
		hasCustom := w.cfg != nil && w.cfg.HasCustomStudyPos()
		appendTo(posMenu, chk(c.StudyPosPreset == "" && !hasCustom), cmdStudyPosAuto, tr.MenuPosAuto)
		appendTo(posMenu, chk(c.StudyPosPreset == "left"), cmdStudyPosLeft, tr.MenuPosLeft)
		appendTo(posMenu, chk(c.StudyPosPreset == "right"), cmdStudyPosRight, tr.MenuPosRight)
		appendTo(posMenu, mfSeparator, 0, "")
		appendTo(posMenu, mfString, cmdStudyResetPos, tr.StudyResetPos)
		appendTo(menu, mfPopup|mfString, posMenu, tr.MenuSubPosition)
	}
	appendTo(menu, chk(c.TaskbarLocked), cmdStudyLockPos, tr.MenuLockBarPos)
	appendTo(menu, mfSeparator, 0, "")
	appendTo(menu, mfString, cmdStudyHide, tr.HideFromTaskbar)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRightButton|tpmBottomAlign|tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	procPostMessageW.Call(hwnd, wmNull, 0, 0)

	switch cmd {
	case cmdStudyToggleStart:
		if w.onToggleStartPause != nil {
			w.onToggleStartPause()
		} else if w.studyMgr != nil {
			w.studyMgr.ToggleStartPause()
		}
	case cmdStudySkipPhase:
		if w.studyMgr != nil {
			w.studyMgr.SkipPhase()
		}
	case cmdStudyReset:
		if w.studyMgr != nil {
			w.studyMgr.Reset()
		}
	case cmdStudyPresetClass:
		w.selectPreset(string(study.PresetClassic))
	case cmdStudyPresetDeep:
		w.selectPreset(string(study.PresetDeep))
	case cmdStudyPresetSprint:
		w.selectPreset(string(study.PresetSprint))
	case cmdStudyCompact:
		w.ToggleCompact()
	case cmdStudyDevMode:
		if w.onToggleDevMode != nil {
			w.onToggleDevMode()
		} else if w.cfg != nil {
			_ = w.cfg.SetDevMode(!c.DevMode)
		}
	case cmdStudyPosAuto:
		w.SetPositionPreset("")
	case cmdStudyPosLeft:
		w.SetPositionPreset("left")
	case cmdStudyPosRight:
		w.SetPositionPreset("right")
	case cmdStudyResetPos:
		w.ResetPosition()
	case cmdStudyLockPos:
		if w.cfg != nil {
			_ = w.cfg.SetTaskbarLocked(!c.TaskbarLocked)
		}
	case cmdStudyHide:
		w.SetEnabled(false)
	}
}

func (w *StudyWidget) selectPreset(id string) {
	if w.onPresetSelected != nil {
		w.onPresetSelected(id)
		return
	}
	if spec, ok := study.PresetByID(id); ok {
		if w.cfg != nil {
			_ = w.cfg.SetStudyPreset(string(spec.ID), spec.FocusMin, spec.ShortBreakMin, spec.LongBreakMin, spec.CyclesBeforeLong)
		}
		if w.studyMgr != nil {
			w.studyMgr.SelectPreset(id)
		}
	}
}

func studyWidgetWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	w := activeStudyWidget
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
			peer.lastSig = ""
		} else if hwnd == w.hwnd {
			w.hwnd = 0
			w.taskbarHwnd = 0
			w.dragging = false
			w.dragMoved = false
			w.tracking = false
			w.hovered = false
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
		if wParam == timerStudySync && hwnd == w.hwnd {
			if !w.anyDragging() {
				w.sync(false)
			}
			return 0
		}
		if wParam == timerStudyTooltipDwell && hwnd == w.hwnd {
			procKillTimer.Call(w.hwnd, timerStudyTooltipDwell)
			w.hoverDwellArmd = false
			if w.tooltip != nil && !w.anyDragging() && (w.hovered || peerHoveredStudy(w)) {
				if activeStudyFlyout == nil || !activeStudyFlyout.IsVisible() {
					w.tooltip.Show(w.currentSnapshot(), w.hoverAnchorX, w.hoverAnchorY, w.hoverMonH, w.hoverScale)
				}
			}
			return 0
		}

	case wmMouseMove:
		if peer != nil {
			if peer.dragging {
				w.handlePeerDragMove(peer)
				return 0
			}
			if !peer.tracking {
				peer.tracking = true
				beginTrackMouseLeave(peer.hwnd)
			}
			if !peer.hovered {
				peer.hovered = true
				w.sync(true)
				w.armTooltip(peer.curX, peer.curY, peer.curW, peer.curH, peer.edge, peer.monitorH, peer.scale)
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
		if !w.hovered {
			w.hovered = true
			w.sync(true)
			w.armTooltip(w.curX, w.curY, w.curW, w.curH, w.edge, w.monitorH, w.scale)
		}
		return 0

	case wmMouseLeave:
		if peer != nil {
			peer.tracking = false
			peer.hovered = false
			w.HideTooltip()
			w.sync(true)
			return 0
		}
		w.tracking = false
		w.hovered = false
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
			saveX = w.cfg.SetStudyWidgetXFor
			saveAnchor = w.cfg.SetStudyAnchorFor
		}
		if peer != nil {
			if peer.endDrag("study", peer.targetIndex, peer.isPrimary, peer.taskbarHwnd, peer.curX, peer.curY, peer.curW, peer.curH, peer.edge, peer.scale, saveX, saveAnchor, func() {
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
		if w.endDrag("study", w.targetIndex, w.isPrimary, w.taskbarHwnd, w.curX, w.curY, w.curW, w.curH, w.edge, w.scale, saveX, saveAnchor, func() {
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
		if w.onToggleStartPause != nil {
			w.onToggleStartPause()
		} else if w.studyMgr != nil {
			w.studyMgr.ToggleStartPause()
		}
		return 0

	case wmRButtonUp:
		w.HideTooltip()
		w.showContextMenu(hwnd)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func peerHoveredStudy(w *StudyWidget) bool {
	for _, p := range w.peers {
		if p.hovered {
			return true
		}
	}
	return false
}

func (w *StudyWidget) armTooltip(winX, winY, winW, winH int32, edge taskbarEdge, monH uintptr, scale float32) {
	if w.tooltip == nil {
		return
	}
	if activeStudyFlyout != nil && activeStudyFlyout.IsVisible() {
		w.HideTooltip()
		return
	}
	ax, ay := widgetAnchorPoint(winX, winY, winW, winH, edge)
	w.hoverAnchorX = ax
	w.hoverAnchorY = ay
	w.hoverMonH = monH
	w.hoverScale = scale
	if w.tooltip.IsVisible() {
		w.tooltip.Show(w.currentSnapshot(), ax, ay, monH, scale)
		return
	}
	w.hoverDwellArmd = true
	procSetTimer.Call(w.hwnd, timerStudyTooltipDwell, 280, 0)
}

func (w *StudyWidget) handleMainDragMove() {
	if _, justStarted := w.stepDrag("study", w.hwnd, w.taskbarHwnd, &w.curX, &w.curY, w.curW, w.curH, w.edge, w.scale, w.isLocked()); justStarted {
		effCfg := config.Default()
		if w.cfg != nil {
			effCfg = w.cfg.Get()
		}
		if w.autoCompact {
			effCfg.StudyCompact = true
		}
		w.updateLayeredSurface(w.currentSnapshot(), effCfg, isEffectiveTaskbarLightTheme(w.cfg), effectiveTaskbarRenderStyle(w.cfg, w.taskbarHwnd))
	}
}

func (w *StudyWidget) handlePeerDragMove(p *studyPeer) {
	if _, justStarted := p.stepDrag("study", p.hwnd, p.taskbarHwnd, &p.curX, &p.curY, p.curW, p.curH, p.edge, p.scale, w.isLocked()); justStarted {
		effCfg := config.Default()
		if w.cfg != nil {
			effCfg = w.cfg.Get()
		}
		if p.autoCompact {
			effCfg.StudyCompact = true
		}
		w.updatePeerSurface(p, w.currentSnapshot(), effCfg, isEffectiveTaskbarLightTheme(w.cfg), effectiveTaskbarRenderStyle(w.cfg, p.taskbarHwnd))
	}
}
