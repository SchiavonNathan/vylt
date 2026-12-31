//go:build windows

package ui

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/i18n"
	"vylt/internal/media"
)

const (
	timerMediaSync         = 20
	timerMediaAnim         = 21
	timerMediaTooltipDwell = 22
	timerMediaVolOSD       = 23

	cmdMediaOpenPanel = 2001
	cmdMediaCompact   = 2002
	cmdMediaAutoHide  = 2003
	cmdMediaResetPos  = 2004
	cmdMediaHide      = 2005
	cmdMediaSettings  = 2006
	cmdMediaLockPos   = 2007
	cmdMediaVinyl     = 2008
	cmdMediaAudioBatt = 2009
	cmdMediaPosAuto   = 2010
	cmdMediaPosLeft   = 2011
	cmdMediaPosRight  = 2012
	cmdMediaMicMute   = 2013
	cmdMediaMicBadge  = 2014
)

type mediaPeer struct {
	hwnd        uintptr
	scale       float32
	hovered     bool
	hoverBtn    string
	pressedBtn  string
	tracking    bool
	hiddenFS    bool
	autoCompact bool
	monitorH    uintptr
	taskbarHwnd uintptr
	targetIndex int
	isPrimary   bool
	edge        taskbarEdge
	taskbarDragState
	curX      int32
	curY      int32
	curW      int32
	curH      int32
	micBadgeR rectF
	lastStyle string
}

func (p *mediaPeer) windowSlot() taskbarWindowSlot {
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

// MediaWidget renders Vylt's independent Concept A ("Borderless Now Playing") multimedia island
// on the Windows 11 taskbar, completely detached from the battery bar and freely draggable.
type MediaWidget struct {
	hwnd           uintptr
	hInstance      uintptr
	className      *uint16
	mediaMgr       *media.Manager
	battMgr        *battery.Manager
	testDevices    []battery.DeviceBattery // optional headless test override
	cfg            *config.Store
	onToggleFlyout func(anchorX, anchorY int32, monH uintptr)
	onOpenSettings func()

	scale       float32
	hovered     bool
	hoverBtn    string // "", "prev", "play", "next", "mic_mute", "body"
	pressedBtn  string // "", "prev", "play", "next"
	micBadgeR   rectF
	tracking    bool
	enabled     bool
	hiddenFS    bool
	autoCompact bool
	monitorH    uintptr
	taskbarHwnd uintptr
	targetIndex int
	isPrimary   bool
	edge        taskbarEdge

	peers []*mediaPeer

	// Drag state for sliding freely anywhere along the taskbar
	taskbarDragState
	curX int32
	curY int32
	curW      int32
	curH      int32
	lastStyle string

	// Animated equalizer + smooth marquee + vinyl spin physics
	animTick        int
	animSubTick     int
	animRunning     bool
	animIntervalMs  uintptr
	marqueeTitle    string
	marqueeStart    time.Time
	marqueeOverflow bool
	vinyl           vinylState

	// Hover tooltip callback
	tooltip        *MediaTooltip
	hoverDwellArmd bool
	hoverAnchorX   int32
	hoverAnchorY   int32
	hoverMonH      uintptr
	hoverScale     float32

	// Inline volume OSD when scrolling the mouse wheel over the widget
	volOSDUntil time.Time
	volOSDLevel float32
	volOSDMuted bool
}

func (w *MediaWidget) windowSlot() taskbarWindowSlot {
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

var activeMediaWidget *MediaWidget

func newMediaWidget(hInstance uintptr, mediaMgr *media.Manager, cfg *config.Store) (*MediaWidget, error) {
	w := &MediaWidget{
		hInstance: hInstance,
		mediaMgr:  mediaMgr,
		cfg:       cfg,
		scale:     1.0,
		enabled:   cfg == nil || cfg.Get().MediaWidget,
	}
	activeMediaWidget = w

	className, _ := syscall.UTF16PtrFromString("VyltMediaWidgetWnd")
	w.className = className
	cursor, _, _ := procLoadCursorW.Call(0, idcHand)

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(mediaWidgetWndProc),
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

func (w *MediaWidget) createMainWindow() error {
	hwnd, err := createTaskbarOverlayWindow(w.className, "Vylt Media Bar", 220, 34, w.hInstance)
	if err != nil {
		return err
	}
	w.hwnd = hwnd
	w.taskbarHwnd = 0
	w.animRunning = false
	w.applyStylingTo(hwnd)
	procSetTimer.Call(w.hwnd, timerMediaSync, 600, 0)
	return nil
}

func (w *MediaWidget) ensureWindow() bool {
	if isWinHandleValid(w.hwnd) {
		return true
	}
	w.hwnd = 0
	w.taskbarHwnd = 0
	w.animRunning = false
	return w.createMainWindow() == nil
}

func (w *MediaWidget) applyStylingTo(hwnd uintptr) {
	applyTaskbarWidgetDWMStyling(hwnd, w.cfg)
}

func (w *MediaWidget) applyStyling() {
	w.applyStylingTo(w.hwnd)
	for _, p := range w.peers {
		w.applyStylingTo(p.hwnd)
	}
}

func (w *MediaWidget) RefreshTheme() {
	w.applyStyling()
	if w.tooltip != nil {
		w.tooltip.RefreshTheme()
	}
	w.SyncAndShow()
}

func (w *MediaWidget) SetEnabled(enabled bool) {
	w.enabled = enabled
	if w.cfg != nil {
		_ = w.cfg.SetMediaWidget(enabled)
	}
	if !enabled {
		w.HideTooltip()
		w.syncAnimTimer(false)
		procShowWindow.Call(w.hwnd, swHide)
		w.hidePeersFrom(0)
		coordinateTaskbarWidgets("media")
		return
	}
	w.SyncAndShow()
	coordinateTaskbarWidgets("media")
}

func (w *MediaWidget) ToggleCompact() {
	if w.cfg == nil {
		return
	}
	_ = w.cfg.SetMediaCompact(!w.cfg.Get().MediaCompact)
	w.SyncAndShow()
	coordinateTaskbarWidgets("media")
}

func (w *MediaWidget) ResetPosition() {
	if w.cfg == nil {
		return
	}
	_ = w.cfg.SetMediaWidgetX(-1)
	w.SyncAndShow()
	coordinateTaskbarWidgets("media")
}

func (w *MediaWidget) SetPositionPreset(preset string) {
	if w.cfg == nil {
		return
	}
	_ = w.cfg.SetMediaPosPreset(preset)
	w.SyncAndShow()
	coordinateTaskbarWidgets("media")
}

func (w *MediaWidget) SetBatteryManager(battMgr *battery.Manager) {
	if w == nil {
		return
	}
	w.battMgr = battMgr
}

func (w *MediaWidget) isCompact() bool {
	return w.cfg != nil && w.cfg.Get().MediaCompact
}

func (w *MediaWidget) isVinylMode() bool {
	return w.cfg != nil && w.cfg.Get().MediaVinylMode
}

func (w *MediaWidget) isAudioBatteryEnabled() bool {
	return w.cfg == nil || w.cfg.Get().MediaAudioBattery
}

func (w *MediaWidget) isMicBadgeEnabled() bool {
	return w.cfg == nil || w.cfg.Get().MediaShowMicBadge
}

func (w *MediaWidget) matchedAudioBattery(sn media.Snapshot) (battery.DeviceBattery, bool) {
	if !w.isAudioBatteryEnabled() || strings.TrimSpace(sn.OutputName) == "" {
		return battery.DeviceBattery{}, false
	}
	var devs []battery.DeviceBattery
	if len(w.testDevices) > 0 {
		devs = w.testDevices
	} else if w.battMgr != nil {
		devs, _ = w.battMgr.Snapshot()
	}
	if len(devs) == 0 {
		return battery.DeviceBattery{}, false
	}
	return media.MatchBatteryDevice(sn.OutputName, devs)
}

func (w *MediaWidget) shouldShow(sn media.Snapshot) bool {
	if !w.enabled {
		return false
	}
	if w.cfg != nil && w.cfg.Get().MediaAutoHide && !sn.HasMedia() {
		if sn.HasMic() && sn.MicMuted && w.isMicBadgeEnabled() {
			return true
		}
		return false
	}
	return true
}

func (w *MediaWidget) anyHovered() bool {
	if w == nil {
		return false
	}
	if w.hovered {
		return true
	}
	for _, p := range w.peers {
		if p.hovered {
			return true
		}
	}
	return false
}

func (w *MediaWidget) anySlotVisible() bool {
	if w == nil {
		return false
	}
	if !w.hiddenFS {
		return true
	}
	for _, p := range w.peers {
		if p.hwnd != 0 && p.taskbarHwnd != 0 && !p.hiddenFS {
			return true
		}
	}
	return false
}

func (w *MediaWidget) syncAnimTimer(playing bool) {
	if w.hwnd == 0 {
		return
	}
	wantMarquee := w.marqueeOverflow && (playing || w.anyHovered())
	wantVinyl := w.isVinylMode() && w.vinyl.needsAnim(playing)
	want := w.enabled && w.anySlotVisible() && (playing || wantMarquee || wantVinyl)
	desiredMs := uintptr(180)
	if wantMarquee || wantVinyl {
		desiredMs = 45
	} else if playing && systemAnimationsEnabled() && w.mediaMgr != nil {
		if _, ok := w.mediaMgr.OutputPeak(); ok {
			desiredMs = 80
		}
	}
	if want {
		if !w.animRunning || w.animIntervalMs != desiredMs {
			procSetTimer.Call(w.hwnd, timerMediaAnim, desiredMs, 0)
			w.animRunning = true
			w.animIntervalMs = desiredMs
		}
	} else {
		if w.animRunning {
			procKillTimer.Call(w.hwnd, timerMediaAnim)
			w.animRunning = false
			w.animIntervalMs = 0
		}
		w.vinyl.resetClock()
	}
}

func (w *MediaWidget) isVolumeOSDActive(now time.Time) bool {
	return w != nil && !w.volOSDUntil.IsZero() && now.Before(w.volOSDUntil)
}

func (w *MediaWidget) triggerVolumeOSD(level float32, muted bool) {
	if w == nil {
		return
	}
	w.volOSDLevel = clamp01(level)
	w.volOSDMuted = muted || w.volOSDLevel <= 0.001
	w.volOSDUntil = time.Now().Add(1300 * time.Millisecond)
	if w.hwnd != 0 {
		procSetTimer.Call(w.hwnd, timerMediaVolOSD, 1350, 0)
	}
}

func (w *MediaWidget) HideTooltip() {
	if w == nil {
		return
	}
	if w.hoverDwellArmd {
		w.hoverDwellArmd = false
		if w.hwnd != 0 {
			procKillTimer.Call(w.hwnd, timerMediaTooltipDwell)
		}
	}
	if w.tooltip != nil {
		w.tooltip.Hide()
	}
}

func (w *MediaWidget) ensurePeer(idx int) *mediaPeer {
	for len(w.peers) <= idx {
		w.peers = append(w.peers, &mediaPeer{scale: 1.0})
	}
	p := w.peers[idx]
	if !isWinHandleValid(p.hwnd) {
		hwnd, _ := createTaskbarOverlayWindow(w.className, "Vylt Media Bar", 220, 34, w.hInstance)
		p.hwnd = hwnd
		p.taskbarHwnd = 0
		p.scale = 1.0
		w.applyStylingTo(hwnd)
	}
	return p
}

func (w *MediaWidget) hidePeersFrom(start int) {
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

func (w *MediaWidget) isLocked() bool {
	return w.cfg != nil && w.cfg.Get().TaskbarLocked
}

func (w *MediaWidget) anyDragging() bool {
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

func (w *MediaWidget) findPeerByHwnd(hwnd uintptr) *mediaPeer {
	for _, p := range w.peers {
		if p.hwnd == hwnd {
			return p
		}
	}
	return nil
}

func (w *MediaWidget) computeSizeForScale(compact bool, s float32) (int32, int32) {
	if s <= 0 {
		s = 1.0
	}
	h := int32(36 * s)
	if compact {
		return int32(168 * s), int32(34 * s)
	}
	return int32(252 * s), h
}

func (w *MediaWidget) computeSizeForTarget(compact bool, target taskbarTarget, s float32) (int32, int32) {
	return w.computeSizeForState(compact, false, target, s)
}

func (w *MediaWidget) computeSizeForState(compact bool, idle bool, target taskbarTarget, s float32) (int32, int32) {
	if s <= 0 {
		s = 1.0
	}
	if !target.isVertical() {
		var bw, bh int32
		if idle {
			bw, bh = int32(124*s), int32(34*s)
		} else {
			bw, bh = w.computeSizeForScale(compact, s)
		}
		trayH := target.TrayRc.Bottom - target.TrayRc.Top
		if trayH > 0 {
			maxH := trayH - int32(4*s)
			minH := int32(28 * s)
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
	minW := int32(44 * s)
	maxW := int32(72 * s)
	if bw < minW {
		bw = minW
	}
	if bw > maxW {
		bw = maxW
	}
	if trayW > 0 && bw > trayW-2 {
		bw = trayW - 2
	}
	if idle {
		return bw, int32(54 * s)
	}
	if compact {
		return bw, int32(74 * s)
	}
	return bw, int32(102 * s)
}

// computeMediaWidgetXY anchors Concept A independently on the taskbar (left side on horizontal
// taskbars, above the battery/tray region on vertical taskbars), or at the user's freely dragged position.
func computeMediaWidgetXY(target taskbarTarget, width, height int32, scale float32, savedPos int, allowSaved bool) (int32, int32) {
	if scale <= 0 {
		scale = 1.0
	}
	if target.isVertical() {
		trayW := target.TrayRc.Right - target.TrayRc.Left
		x := target.TrayRc.Left + (trayW-width)/2

		var y int32
		if allowSaved && savedPos >= 0 {
			y = int32(savedPos)
		} else {
			// Place cleanly in the lower-middle zone above the System Tray and battery bar,
			// avoiding the Start button and pinned apps at the top of a vertical taskbar.
			y = target.TrayRc.Bottom - height - int32(260*scale)
			if target.Hwnd != 0 && target.IsPrimary {
				notifyCls, _ := syscall.UTF16PtrFromString("TrayNotifyWnd")
				notifyHwnd, _, _ := procFindWindowExW.Call(target.Hwnd, 0, uintptr(unsafe.Pointer(notifyCls)), 0)
				if notifyHwnd != 0 {
					var notifyRc rect
					procGetWindowRect.Call(notifyHwnd, uintptr(unsafe.Pointer(&notifyRc)))
					if notifyRc.Top > target.TrayRc.Top && notifyRc.Top < target.TrayRc.Bottom {
						y = notifyRc.Top - height - int32(160*scale)
					}
				}
			}
		}

		minY := target.TrayRc.Top + int32(6*scale)
		maxY := target.TrayRc.Bottom - height - int32(6*scale)
		if target.MonRc.Top+int32(6*scale) > minY {
			minY = target.MonRc.Top + int32(6*scale)
		}
		if target.MonRc.Bottom-height-int32(6*scale) < maxY {
			maxY = target.MonRc.Bottom - height - int32(6*scale)
		}
		if maxY < minY {
			maxY = minY
		}
		if y < minY {
			y = minY
		}
		if y > maxY {
			y = maxY
		}
		return x, y
	}

	trayH := target.TrayRc.Bottom - target.TrayRc.Top
	y := target.TrayRc.Top + (trayH-height)/2

	var x int32
	if allowSaved && savedPos >= 0 {
		x = int32(savedPos)
	} else {
		// Left side of taskbar — completely detached from the right-side Vylt battery bar
		x = target.TrayRc.Left + int32(14*scale)
	}

	minX := target.TrayRc.Left + 6
	maxX := target.TrayRc.Right - width - 6
	if target.MonRc.Left+6 > minX {
		minX = target.MonRc.Left + 6
	}
	if target.MonRc.Right-width-6 < maxX {
		maxX = target.MonRc.Right - width - 6
	}
	if maxX < minX {
		maxX = minX
	}
	if x < minX {
		x = minX
	}
	if x > maxX {
		x = maxX
	}
	return x, y
}

func (w *MediaWidget) SyncAndShow() {
	w.sync(true)
}

// HandleTaskbarCreated recovers the media widget after an Explorer restart.
func (w *MediaWidget) HandleTaskbarCreated() {
	if w == nil {
		return
	}
	w.taskbarHwnd = 0
	for _, p := range w.peers {
		p.taskbarHwnd = 0
	}
	w.sync(true)
}

// EnsureAboveTaskbar immediately verifies and repairs Z-order relative to the taskbar
// without redrawing or moving the window unless needed.
func (w *MediaWidget) EnsureAboveTaskbar() {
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

func (w *MediaWidget) sync(forceRedraw bool) {
	if w == nil {
		return
	}
	var sn media.Snapshot
	if w.mediaMgr != nil {
		sn = w.mediaMgr.Snapshot()
	}
	if !w.shouldShow(sn) {
		w.HideTooltip()
		w.syncAnimTimer(false)
		wasVis := isWinVisible(w.hwnd)
		if wasVis {
			procShowWindow.Call(w.hwnd, swHide)
		}
		for _, p := range w.peers {
			if isWinHandleValid(p.hwnd) && isWinVisible(p.hwnd) {
				wasVis = true
			}
		}
		w.hidePeersFrom(0)
		if wasVis {
			coordinateLowerPriorityWidgets("media")
		}
		return
	}

	if !w.ensureWindow() {
		return
	}

	allBars := enumerateTaskbars()
	pref := "primary"
	savedX := -1
	posPreset := ""
	if w.cfg != nil {
		c := w.cfg.Get()
		pref = c.TaskbarMonitor
		savedX = c.MediaWidgetX
		posPreset = c.MediaPosPreset
	}
	targets := selectTaskbars(allBars, pref)
	if len(targets) == 0 {
		if isWinVisible(w.hwnd) {
			procShowWindow.Call(w.hwnd, swHide)
		}
		w.hidePeersFrom(0)
		return
	}

	idle := !sn.HasMedia()
	playing := sn.Active != nil && sn.Active.Status == media.StatusPlaying
	userCompact := w.isCompact()

	layoutMediaWindow := func(target taskbarTarget, newScale float32, savedPos int, hasSaved bool) (x, y, width, height int32, autoComp bool) {
		var anchor config.WidgetAnchor
		var hasAnchor bool
		if w.cfg != nil {
			anchor, hasAnchor = w.cfg.MediaAnchorFor(target.Index)
		}
		return resolveTaskbarSlotLayout(
			"media",
			target,
			newScale,
			!userCompact && !idle,
			func() (int32, int32) { return w.computeSizeForState(userCompact, idle, target, newScale) },
			func() (int32, int32) { return w.computeSizeForState(true, idle, target, newScale) },
			func(mw, mh int32) (int32, int32) { return computeMediaWidgetXY(target, mw, mh, newScale, -1, false) },
			posPreset,
			savedPos,
			hasSaved,
			anchor,
			hasAnchor,
		)
	}

	mainStyle := effectiveTaskbarRenderStyle(w.cfg, targets[0].Hwnd)
	anyGeomChanged := syncTaskbarWindowSlot(
		w.windowSlot(),
		targets[0],
		forceRedraw,
		w.HideTooltip,
		func(t taskbarTarget, newScale float32) (int32, int32, int32, int32, bool) {
			t0SavedX, t0HasSaved := savedX, savedX >= 0
			if w.cfg != nil {
				t0SavedX, t0HasSaved = w.cfg.MediaWidgetXFor(t.Index, t.IsPrimary)
			}
			return layoutMediaWindow(t, newScale, t0SavedX, t0HasSaved)
		},
		func(wasHiddenFS, geomChanged, wasVisible bool) bool {
			if forceRedraw || wasHiddenFS || geomChanged || !wasVisible || mainStyle != w.lastStyle {
				w.lastStyle = mainStyle
				return true
			}
			return false
		},
		func() { w.updateLayeredSurface(sn) },
	)

	for i := 1; i < len(targets); i++ {
		p := w.ensurePeer(i - 1)
		if p.hwnd == 0 {
			continue
		}
		peerStyle := effectiveTaskbarRenderStyle(w.cfg, targets[i].Hwnd)
		if syncTaskbarWindowSlot(
			p.windowSlot(),
			targets[i],
			forceRedraw,
			nil,
			func(t taskbarTarget, newScale float32) (int32, int32, int32, int32, bool) {
				pSavedX, pHasSaved := -1, false
				if w.cfg != nil {
					pSavedX, pHasSaved = w.cfg.MediaWidgetXFor(t.Index, t.IsPrimary)
				}
				return layoutMediaWindow(t, newScale, pSavedX, pHasSaved)
			},
			func(wasHiddenFS, geomChanged, wasVisible bool) bool {
				if forceRedraw || wasHiddenFS || geomChanged || !wasVisible || peerStyle != p.lastStyle {
					p.lastStyle = peerStyle
					return true
				}
				return false
			},
			func() { w.updatePeerSurface(p, sn) },
		) {
			anyGeomChanged = true
		}
	}
	w.hidePeersFrom(len(targets) - 1)
	w.syncAnimTimer(playing)
	if anyGeomChanged {
		coordinateLowerPriorityWidgets("media")
	}
}

func (w *MediaWidget) RefreshUI() {
	w.SyncAndShow()
}

func (w *MediaWidget) updateLayeredSurface(sn media.Snapshot) {
	light := isEffectiveTaskbarLightTheme(w.cfg)
	compact := w.isCompact() || w.autoCompact
	dragVis := w.dragging && w.dragMoved
	style := effectiveTaskbarRenderStyle(w.cfg, w.taskbarHwnd)
	w.lastStyle = style
	presentLayeredCanvas(w.hwnd, w.curX, w.curY, w.curW, w.curH, func(c *canvas) {
		w.renderToCanvasStyled(c, sn, light, compact, w.scale, w.hovered, w.hoverBtn, w.pressedBtn, w.edge.isVertical(), dragVis, style)
	})
}

func (w *MediaWidget) updatePeerSurface(p *mediaPeer, sn media.Snapshot) {
	if p == nil {
		return
	}
	light := isEffectiveTaskbarLightTheme(w.cfg)
	compact := w.isCompact() || p.autoCompact
	dragVis := p.dragging && p.dragMoved
	style := effectiveTaskbarRenderStyle(w.cfg, p.taskbarHwnd)
	p.lastStyle = style
	savedMicR := w.micBadgeR
	presentLayeredCanvas(p.hwnd, p.curX, p.curY, p.curW, p.curH, func(c *canvas) {
		w.renderToCanvasStyled(c, sn, light, compact, p.scale, p.hovered, p.hoverBtn, p.pressedBtn, p.edge.isVertical(), dragVis, style)
	})
	p.micBadgeR = w.micBadgeR
	w.micBadgeR = savedMicR
}

func (w *MediaWidget) buttonRects(cw, ch, s float32, compact bool) (prevR, playR, nextR rectF) {
	return w.buttonRectsOriented(cw, ch, s, compact, false)
}

func (w *MediaWidget) buttonRectsOriented(cw, ch, s float32, compact, vertical bool) (prevR, playR, nextR rectF) {
	if vertical {
		if compact {
			btnSz := 22 * s
			playR = rectF{X: (cw - btnSz) / 2, Y: 7*s + 28*s + 6*s, W: btnSz, H: btnSz}
			return rectF{}, playR, rectF{}
		}
		playSz := 24 * s
		playR = rectF{X: (cw - playSz) / 2, Y: 7*s + 30*s + 5*s, W: playSz, H: playSz}
		navSz := 19 * s
		navGap := 4 * s
		if navSz*2+navGap > cw-4*s {
			navSz = (cw - 6*s) / 2
			navGap = 2 * s
		}
		navY := playR.Y + playR.H + 3*s
		navStartX := (cw - (navSz*2 + navGap)) / 2
		prevR = rectF{X: navStartX, Y: navY, W: navSz, H: navSz}
		nextR = rectF{X: navStartX + navSz + navGap, Y: navY, W: navSz, H: navSz}
		return prevR, playR, nextR
	}
	if compact {
		btnSz := 22 * s
		playR = rectF{X: cw - 6*s - btnSz, Y: (ch - 2*s - btnSz) / 2, W: btnSz, H: btnSz}
		return rectF{}, playR, rectF{}
	}
	btnSz := 22 * s
	gap := 2 * s
	rightPad := 6 * s
	by := (ch - 3*s - btnSz) / 2
	nextR = rectF{X: cw - rightPad - btnSz, Y: by, W: btnSz, H: btnSz}
	playR = rectF{X: nextR.X - gap - btnSz, Y: by, W: btnSz, H: btnSz}
	prevR = rectF{X: playR.X - gap - btnSz, Y: by, W: btnSz, H: btnSz}
	return prevR, playR, nextR
}

func (w *MediaWidget) hitTestBtn(mx, my, cw, ch, s float32, compact bool) string {
	return w.hitTestBtnOriented(mx, my, cw, ch, s, compact, false)
}

func (w *MediaWidget) hitTestBtnOriented(mx, my, cw, ch, s float32, compact, vertical bool, micBadgeR ...rectF) string {
	if len(micBadgeR) > 0 {
		mr := micBadgeR[0]
		if mr.W > 0 && mr.H > 0 && (hitArea{R: mr}).contains(mx, my) {
			return "mic_mute"
		}
	}
	prevR, playR, nextR := w.buttonRectsOriented(cw, ch, s, compact, vertical)
	if !compact && prevR.W > 0 && (hitArea{R: prevR}).contains(mx, my) {
		return "prev"
	}
	if playR.W > 0 && (hitArea{R: playR}).contains(mx, my) {
		return "play"
	}
	if !compact && nextR.W > 0 && (hitArea{R: nextR}).contains(mx, my) {
		return "next"
	}
	return "body"
}

// renderToCanvasEx renders Concept A ("Borderless Now Playing") directly onto a transparent
// layered canvas over the Windows 11 taskbar in Default, Hover, and Ultra-Compact states.
func (w *MediaWidget) renderToCanvasEx(c *canvas, sn media.Snapshot, lightTaskbar bool, compact bool, s float32, hovered bool, hoverBtn string) {
	w.renderToCanvasOriented(c, sn, lightTaskbar, compact, s, hovered, hoverBtn, "", false)
}

func (w *MediaWidget) renderToCanvasOriented(c *canvas, sn media.Snapshot, lightTaskbar bool, compact bool, s float32, hovered bool, hoverBtn, pressedBtn string, vertical bool) {
	w.renderToCanvasOrientedDrag(c, sn, lightTaskbar, compact, s, hovered, hoverBtn, pressedBtn, vertical, false)
}

func (w *MediaWidget) renderToCanvasOrientedDrag(c *canvas, sn media.Snapshot, lightTaskbar bool, compact bool, s float32, hovered bool, hoverBtn, pressedBtn string, vertical bool, draggingVis bool) {
	style := effectiveTaskbarRenderStyle(w.cfg, w.taskbarHwnd)
	w.renderToCanvasStyled(c, sn, lightTaskbar, compact, s, hovered, hoverBtn, pressedBtn, vertical, draggingVis, style)
}

func (w *MediaWidget) renderToCanvasStyled(c *canvas, sn media.Snapshot, lightTaskbar bool, compact bool, s float32, hovered bool, hoverBtn, pressedBtn string, vertical bool, draggingVis bool, style string) {
	if s <= 0 {
		s = 1.0
	}
	cw := float32(c.w)
	ch := float32(c.h)

	pal := flyoutPaletteForTheme(effectiveThemePref(w.cfg), lightTaskbar, false)
	fg := pal.fg
	muted := pal.muted
	accent := pal.accent

	hasActive := sn.HasMedia() && sn.Active != nil
	playing := hasActive && sn.Active.Status == media.StatusPlaying
	hasAlbumAccent := false
	if hasActive && sn.Active.Thumb != nil {
		if rawCol, ok := ExtractAlbumAccentCached(sn.Active.ThumbKey, sn.Active.Thumb); ok {
			accent, _ = tuneAlbumAccent(rawCol, lightTaskbar)
			hasAlbumAccent = true
		}
	}

	var glowPtr *rgba
	if hasAlbumAccent {
		glowPtr = &accent
	}
	drawTaskbarWidgetBackdrop(c, style, lightTaskbar, hovered, draggingVis, s, glowPtr, vertical)
	defer finishTaskbarWidgetCanvas(c, style, lightTaskbar, hovered, draggingVis, s)

	// Compact idle pill when no media is active (saves taskbar space when Auto-Hide is off,
	// or wakes automatically when microphone is muted so the user never misses muted state)
	w.micBadgeR = rectF{}
	showMicMuted := sn.HasMic() && sn.MicMuted && w.isMicBadgeEnabled()
	if !hasActive {
		w.marqueeOverflow = false
		tbFont := "Segoe UI"
		volVal := sn.Volume
		if sn.Muted {
			volVal = 0
		}
		pctTxt := fmt.Sprintf("%d%%", int(volVal*100+0.5))
		icCol := accent
		if sn.Muted {
			icCol = pal.critical
		}
		if vertical {
			icSz := 16 * s
			if showMicMuted {
				c.DrawMediaMicIcon((cw-icSz)/2, 7*s, icSz, true, pal.critical)
				w.micBadgeR = rectF{X: 2 * s, Y: 2 * s, W: cw - 4*s, H: 24 * s}
				c.DrawTextAlpha(tbFont, pctTxt, 2*s, 29*s, cw-4*s, 15*s, 10.2*s, fwSemibold, fg, dtCenter)
				return
			}
			c.DrawMediaVolumeIcon((cw-icSz)/2, 9*s, icSz, sn.Muted, icCol)
			c.DrawTextAlpha(tbFont, pctTxt, 2*s, 29*s, cw-4*s, 15*s, 10.2*s, fwSemibold, fg, dtCenter)
			return
		}
		curX := 8 * s
		icBox := 22 * s
		icY := (ch - icBox) / 2
		c.FillRoundedRect(curX, icY, icBox, icBox, 6*s, rgbaCol(icCol.R, icCol.G, icCol.B, 34))
		c.DrawMediaVolumeIcon(curX+4*s, icY+4*s, 14*s, sn.Muted, icCol)
		curX += icBox + 7*s

		rightLim := cw - 8*s
		if showMicMuted {
			mbW := 22 * s
			mbH := 20 * s
			mbX := cw - 6*s - mbW
			mbY := (ch - mbH) / 2
			w.micBadgeR = rectF{X: mbX, Y: mbY, W: mbW, H: mbH}
			c.FillRoundedRect(mbX, mbY, mbW, mbH, 6*s, rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 42))
			c.StrokeRoundedRect(mbX, mbY, mbW, mbH, 6*s, 0.9*s, rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 145))
			c.DrawMediaMicIcon(mbX+4.5*s, mbY+3.5*s, 13*s, true, pal.critical)
			rightLim = mbX - 5*s
		}

		outLbl := media.ShortOutputName(sn.OutputName)
		if outLbl == "" {
			outLbl = i18n.T().MediaTitle
		}
		if showMicMuted && rightLim-curX < 62*s {
			outLbl = i18n.T().MediaMicMuted
		} else if matchedDev, ok := w.matchedAudioBattery(sn); ok {
			outLbl = fmt.Sprintf("%s · %d%%", outLbl, matchedDev.EffectiveLevel())
		}
		textW := rightLim - curX
		if textW > 18*s {
			c.DrawTextAlpha(tbFont, pctTxt, curX, 3.5*s, textW, 14*s, 11.2*s, fwSemibold, fg, dtLeft)
			subCol := muted
			if showMicMuted && outLbl == i18n.T().MediaMicMuted {
				subCol = pal.critical
			}
			c.DrawTextAlpha(tbFont, outLbl, curX, 17*s, textW, 12.5*s, 9.2*s, fwRegular, subCol, dtLeft)
		}
		return
	}

	var progress float32
	if hasActive {
		progress = sn.Active.Progress(time.Now())
	}
	var eqPeak float32
	var hasEqPeak bool
	if playing && w.mediaMgr != nil {
		eqPeak, hasEqPeak = w.mediaMgr.OutputPeak()
	}
	showVolOSD := hasActive && w.isVolumeOSDActive(time.Now())
	vinylMode := w.isVinylMode()
	ringTrackCol := rgbaCol(255, 255, 255, 38)
	if lightTaskbar {
		ringTrackCol = rgbaCol(24, 24, 27, 34)
	}
	ringFillAlpha := uint8(220)
	if hovered {
		ringFillAlpha = 255
	}
	ringFillCol := rgbaCol(accent.R, accent.G, accent.B, ringFillAlpha)

	if vertical {
		w.marqueeOverflow = false
		prevR, playR, nextR := w.buttonRectsOriented(cw, ch, s, compact, true)
		covSz := 30 * s
		if compact {
			covSz = 28 * s
		}
		if covSz > cw-10*s {
			covSz = cw - 10*s
		}
		covX := (cw - covSz) / 2
		covY := 7 * s
		if vinylMode {
			vcx := covX + covSz/2
			vcy := covY + covSz/2
			c.DrawCircularProgressRing(vcx, vcy, covSz/2-0.6*s, 1.8*s, progress, ringTrackCol, ringFillCol)
			c.DrawVinylAlbumArt(sn.Active.Thumb, vcx, vcy, covSz/2-2.6*s, w.vinyl.angleRad, accent, lightTaskbar)
		} else if hasActive && sn.Active.Thumb != nil {
			c.DrawRoundedNRGBA(sn.Active.Thumb, covX, covY, covSz, covSz, 6*s)
		} else {
			c.DrawFallbackAlbumArt(covX, covY, covSz, 6*s, accent)
		}
		if showMicMuted {
			// Muted microphone badge tucked cleanly in top-right corner of vertical cover
			mbD := 15 * s
			mbX := covX + covSz - mbD + 2*s
			mbY := covY - 2*s
			w.micBadgeR = rectF{X: mbX - 2*s, Y: mbY - 2*s, W: mbD + 4*s, H: mbD + 4*s}
			c.FillCircle(mbX+mbD/2, mbY+mbD/2, mbD/2, pal.critical)
			c.DrawMediaMicIcon(mbX+2.5*s, mbY+2.5*s, mbD-5*s, true, rgb(255, 255, 255))
		} else if !vinylMode && hasActive && playing {
			// Subtle live equalizer badge tucked cleanly in bottom-right corner of album art
			eqSz := 9 * s
			eqBgX := covX + covSz - eqSz - 2*s
			eqBgY := covY + covSz - eqSz - 2*s
			c.FillRoundedRect(eqBgX-1.5*s, eqBgY-1.5*s, eqSz+3*s, eqSz+3*s, 3*s, rgbaCol(12, 14, 18, 195))
			c.DrawMediaEqualizerWithPeak(eqBgX, eqBgY, eqSz, w.animTick, playing, eqPeak, hasEqPeak, accent)
		}

		ctrlAlpha := uint8(195)
		if hovered {
			ctrlAlpha = 255
		}
		ctrlCol := rgbaCol(fg.R, fg.G, fg.B, ctrlAlpha)
		playIc := 12 * s

		if pressedBtn == "play" {
			c.FillCircle(playR.X+playR.W/2, playR.Y+playR.H/2, playR.W/2, rgbaCol(accent.R, accent.G, accent.B, 96))
			playIc *= 0.88
		} else if hoverBtn == "play" {
			c.FillCircle(playR.X+playR.W/2, playR.Y+playR.H/2, playR.W/2, rgbaCol(accent.R, accent.G, accent.B, 56))
		} else if hovered {
			c.FillCircle(playR.X+playR.W/2, playR.Y+playR.H/2, playR.W/2, rgbaCol(accent.R, accent.G, accent.B, 34))
		}
		if playing {
			c.DrawMediaPauseIcon(playR.X+(playR.W-playIc)/2, playR.Y+(playR.H-playIc)/2, playIc, fg)
		} else {
			c.DrawMediaPlayIcon(playR.X+(playR.W-playIc)/2, playR.Y+(playR.H-playIc)/2, playIc, fg)
		}

		if !compact {
			prevIc := 10.5 * s
			if pressedBtn == "prev" {
				c.FillCircle(prevR.X+prevR.W/2, prevR.Y+prevR.H/2, prevR.W/2, rgbaCol(accent.R, accent.G, accent.B, 64))
				prevIc *= 0.88
			} else if hoverBtn == "prev" {
				c.FillCircle(prevR.X+prevR.W/2, prevR.Y+prevR.H/2, prevR.W/2, pal.hoverBg)
			}
			c.DrawMediaPrevIcon(prevR.X+(prevR.W-prevIc)/2, prevR.Y+(prevR.H-prevIc)/2, prevIc, ctrlCol)

			nextIc := 10.5 * s
			if pressedBtn == "next" {
				c.FillCircle(nextR.X+nextR.W/2, nextR.Y+nextR.H/2, nextR.W/2, rgbaCol(accent.R, accent.G, accent.B, 64))
				nextIc *= 0.88
			} else if hoverBtn == "next" {
				c.FillCircle(nextR.X+nextR.W/2, nextR.Y+nextR.H/2, nextR.W/2, pal.hoverBg)
			}
			c.DrawMediaNextIcon(nextR.X+(nextR.W-nextIc)/2, nextR.Y+(nextR.H-nextIc)/2, nextIc, ctrlCol)
		}

		// Bottom 2px progress hairline (or live volume bar during inline Volume OSD)
		if showVolOSD {
			osdH := 20 * s
			osdY := ch - osdH - 7*s
			osdBg := rgbaCol(14, 17, 24, 232)
			osdBdr := rgbaCol(accent.R, accent.G, accent.B, 150)
			if lightTaskbar {
				osdBg = rgbaCol(250, 252, 255, 242)
			}
			c.FillRoundedRect(3*s, osdY, cw-6*s, osdH, 6*s, osdBg)
			c.StrokeRoundedRect(3*s, osdY, cw-6*s, osdH, 6*s, 0.9*s, osdBdr)
			vTxt := fmt.Sprintf("%d%%", int(w.volOSDLevel*100+0.5))
			vCol := accent
			if w.volOSDMuted {
				vCol = pal.critical
			}
			c.DrawTextAlpha("Segoe UI", vTxt, 4*s, osdY, cw-8*s, osdH, 10.2*s, fwBold, vCol, dtCenter)
		}
		if !vinylMode || showVolOSD {
			barPad := 6 * s
			barW := cw - barPad*2
			barH := 2 * s
			barY := ch - barH - 2.5*s
			trackCol := rgbaCol(255, 255, 255, 34)
			if lightTaskbar {
				trackCol = rgbaCol(24, 24, 27, 30)
			}
			if barW > 8*s {
				c.FillRoundedRect(barPad, barY, barW, barH, barH/2, trackCol)
				barFrac := progress
				barCol := accent
				if showVolOSD {
					barFrac = w.volOSDLevel
					if w.volOSDMuted {
						barCol = pal.critical
					}
				}
				if (hasActive || showVolOSD) && barFrac > 0.005 {
					fillAlpha := uint8(205)
					if hovered || showVolOSD {
						fillAlpha = 255
					}
					c.FillRoundedRect(barPad, barY, barW*barFrac, barH, barH/2, rgbaCol(barCol.R, barCol.G, barCol.B, fillAlpha))
				}
			}
		}
		return
	}

	curX := 6 * s
	if hovered && !compact {
		c.DrawDragGrip(curX-1*s, (ch-3*s-12*s)/2, 10*s, rgbaCol(muted.R, muted.G, muted.B, 180))
		curX += 11 * s
	}

	tr := i18n.T()

	title := tr.MediaNoMedia
	sub := tr.MediaTitle
	if hasActive {
		title = strings.TrimSpace(sn.Active.Title)
		if title == "" {
			title = sn.Active.AppName
		}
		if sn.Active.Artist != "" && sn.Active.AppName != "" {
			sub = sn.Active.Artist + " · " + sn.Active.AppName
		} else if sn.Active.Artist != "" {
			sub = sn.Active.Artist
		} else {
			sub = sn.Active.AppName
		}
	}

	if title != w.marqueeTitle {
		w.marqueeTitle = title
		w.marqueeStart = time.Now()
	}
	if w.marqueeStart.IsZero() {
		w.marqueeStart = time.Now()
	}
	marqueeElapsed := time.Since(w.marqueeStart).Seconds()
	titleOverflow := false

	prevR, playR, nextR := w.buttonRects(cw, ch, s, compact)
	tbFont := "Segoe UI"

	if compact {
		// Ultra-Compact mode (State 3): cover (or spinning vinyl + progress ring) + equalizer + title + play/pause
		if vinylMode {
			covSz := 24 * s
			covY := (ch - covSz) / 2
			vcx := curX + covSz/2
			vcy := covY + covSz/2
			c.DrawCircularProgressRing(vcx, vcy, covSz/2-0.7*s, 1.8*s, progress, ringTrackCol, ringFillCol)
			c.DrawVinylAlbumArt(sn.Active.Thumb, vcx, vcy, covSz/2-2.6*s, w.vinyl.angleRad, accent, lightTaskbar)
			curX += covSz + 6*s
		} else {
			covSz := 22 * s
			covY := (ch - 3*s - covSz) / 2
			if hasActive && sn.Active.Thumb != nil {
				c.DrawRoundedNRGBA(sn.Active.Thumb, curX, covY, covSz, covSz, 5.5*s)
			} else {
				c.DrawFallbackAlbumArt(curX, covY, covSz, 5.5*s, accent)
			}
			curX += covSz + 6*s
		}

		eqSz := 10 * s
		eqTopY := (ch - 3*s - eqSz) / 2
		if vinylMode {
			eqTopY = (ch - eqSz) / 2
		}
		c.DrawMediaEqualizerWithPeak(curX, eqTopY, eqSz, w.animTick, playing, eqPeak, hasEqPeak, accent)
		curX += eqSz + 5*s

		titleRightLimit := playR.X - 4*s
		if showVolOSD {
			osdW := titleRightLimit - curX
			if osdW > 28*s {
				osdH := 20 * s
				osdY := (ch - 3*s - osdH) / 2
				vCol := accent
				if w.volOSDMuted {
					vCol = pal.critical
				}
				c.DrawMediaVolumeIcon(curX, osdY+3.5*s, 13*s, w.volOSDMuted, vCol)
				pctTxt := fmt.Sprintf("%d%%", int(w.volOSDLevel*100+0.5))
				c.DrawTextAlpha(tbFont, pctTxt, curX+16*s, osdY, osdW-16*s, osdH, 11.4*s, fwBold, fg, dtLeft)
			}
		} else {
			if showMicMuted {
				mbW := 20 * s
				mbH := 18 * s
				mbX := playR.X - 4*s - mbW
				mbY := (ch - 3*s - mbH) / 2
				if vinylMode {
					mbY = (ch - mbH) / 2
				}
				w.micBadgeR = rectF{X: mbX, Y: mbY, W: mbW, H: mbH}
				c.FillRoundedRect(mbX, mbY, mbW, mbH, mbH/2, rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 42))
				c.StrokeRoundedRect(mbX, mbY, mbW, mbH, mbH/2, 0.8*s, rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 145))
				c.DrawMediaMicIcon(mbX+4*s, mbY+3*s, 12*s, true, pal.critical)
				titleRightLimit = mbX - 4*s
			}

			titleW := titleRightLimit - curX
			if titleW > 20*s {
				fontFam, gdiW := resolveUIFont(fwSemibold)
				fullW := c.measureTextFace(fontFam, title, 11.5*s, gdiW)
				var off float32
				if fullW > titleW+1.0 {
					titleOverflow = true
					if playing || hovered {
						off = computeMarqueeOffset(marqueeElapsed, fullW-titleW, 24*s)
					}
				}
				titleH := ch - 3*s
				if vinylMode {
					titleH = ch
				}
				c.DrawTextAlphaMarquee(tbFont, title, curX, 0, titleW, titleH, 11.5*s, fwSemibold, fg, off, 10*s)
			}
		}

		// Play/Pause button
		icSz := 12 * s
		if pressedBtn == "play" {
			c.FillCircle(playR.X+playR.W/2, playR.Y+playR.H/2, playR.W/2, rgbaCol(accent.R, accent.G, accent.B, 96))
			icSz *= 0.88
		} else if hoverBtn == "play" {
			c.FillCircle(playR.X+playR.W/2, playR.Y+playR.H/2, playR.W/2, rgbaCol(accent.R, accent.G, accent.B, 52))
		}
		if playing {
			c.DrawMediaPauseIcon(playR.X+(playR.W-icSz)/2, playR.Y+(playR.H-icSz)/2, icSz, fg)
		} else {
			c.DrawMediaPlayIcon(playR.X+(playR.W-icSz)/2, playR.Y+(playR.H-icSz)/2, icSz, fg)
		}
	} else {
		// Standard Borderless Now Playing (State 1 & 2): cover (or spinning vinyl + ring) + Title/EQ + Artist·App + optional headset battery pill + inline ⏮ ⏸ ⏭
		if vinylMode {
			covSz := 28 * s
			covY := (ch - covSz) / 2
			vcx := curX + covSz/2
			vcy := covY + covSz/2
			c.DrawCircularProgressRing(vcx, vcy, covSz/2-0.8*s, 1.9*s, progress, ringTrackCol, ringFillCol)
			c.DrawVinylAlbumArt(sn.Active.Thumb, vcx, vcy, covSz/2-2.8*s, w.vinyl.angleRad, accent, lightTaskbar)
			curX += covSz + 7*s
		} else {
			covSz := 26 * s
			covY := (ch - 3*s - covSz) / 2
			if hasActive && sn.Active.Thumb != nil {
				c.DrawRoundedNRGBA(sn.Active.Thumb, curX, covY, covSz, covSz, 6*s)
			} else {
				c.DrawFallbackAlbumArt(curX, covY, covSz, 6*s, accent)
			}
			curX += covSz + 8*s
		}

		// Optional Muted Mic badge + Vylt Audio Headset Battery pill tucked cleanly before transport controls
		textRightLimit := prevR.X - 4*s
		if showMicMuted {
			mbW := 22 * s
			mbH := 18 * s
			mbX := textRightLimit - mbW
			mbY := (ch - 3*s - mbH) / 2
			if vinylMode {
				mbY = (ch - mbH) / 2
			}
			if mbX-curX >= 48*s {
				w.micBadgeR = rectF{X: mbX, Y: mbY, W: mbW, H: mbH}
				c.FillRoundedRect(mbX, mbY, mbW, mbH, mbH/2, rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 42))
				c.StrokeRoundedRect(mbX, mbY, mbW, mbH, mbH/2, 0.85*s, rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 150))
				c.DrawMediaMicIcon(mbX+5*s, mbY+3*s, 12*s, true, pal.critical)
				textRightLimit = mbX - 5*s
			}
		}
		if matchedDev, ok := w.matchedAudioBattery(sn); ok {
			batTxt := fmt.Sprintf("%d%%", matchedDev.EffectiveLevel())
			bCol := pal.accent
			if matchedDev.State == battery.StateFull {
				bCol = pal.success
			} else if matchedDev.EffectiveLevel() <= 15 && matchedDev.State == battery.StateDischarging {
				bCol = pal.critical
			} else if hasAlbumAccent {
				bCol = accent
			}
			fontFam, gdiW := resolveUIFont(fwSemibold)
			txtW := c.measureTextFace(fontFam, batTxt, 9.5*s, gdiW)
			icW := 10 * s
			pillW := 5*s + icW + 3*s + txtW + 5*s
			if matchedDev.State == battery.StateCharging {
				pillW += 7 * s
			}
			if textRightLimit-pillW-2*s-curX >= 52*s {
				pillH := 18 * s
				pillX := textRightLimit - pillW
				pillY := (ch - 3*s - pillH) / 2
				if vinylMode {
					pillY = (ch - pillH) / 2
				}
				pillAlpha := uint8(34)
				if lightTaskbar {
					pillAlpha = 28
				}
				c.FillRoundedRect(pillX, pillY, pillW, pillH, pillH/2, rgbaCol(bCol.R, bCol.G, bCol.B, pillAlpha))
				c.StrokeRoundedRect(pillX, pillY, pillW, pillH, pillH/2, 0.8*s, rgbaCol(bCol.R, bCol.G, bCol.B, 78))
				c.DrawDeviceIcon(matchedDev.Type, pillX+5*s, pillY+(pillH-icW)/2, icW, bCol)
				c.DrawTextAlpha(tbFont, batTxt, pillX+5*s+icW+3*s, pillY+1.5*s, txtW+2*s, pillH-2*s, 9.5*s, fwSemibold, bCol, dtLeft)
				if matchedDev.State == battery.StateCharging {
					c.DrawBoltIcon(pillX+pillW-10.5*s, pillY+(pillH-8*s)/2, 8*s, bCol)
				}
				textRightLimit = pillX - 5*s
			}
		}

		textW := textRightLimit - curX
		if showVolOSD && textW > 30*s {
			vCol := accent
			if w.volOSDMuted {
				vCol = pal.critical
			}
			topY := 4 * s
			c.DrawMediaVolumeIcon(curX, topY, 13*s, w.volOSDMuted, vCol)
			pctTxt := fmt.Sprintf("%d%%", int(w.volOSDLevel*100+0.5))
			c.DrawTextAlpha(tbFont, pctTxt, curX+16*s, topY-0.5*s, textW-16*s, 14*s, 11.2*s, fwBold, fg, dtLeft)

			barY := topY + 17*s
			barH := 4 * s
			trackCol := rgbaCol(255, 255, 255, 38)
			if lightTaskbar {
				trackCol = rgbaCol(24, 24, 27, 34)
			}
			c.FillRoundedRect(curX, barY, textW, barH, barH/2, trackCol)
			if w.volOSDLevel > 0.005 {
				c.FillRoundedRect(curX, barY, textW*w.volOSDLevel, barH, barH/2, vCol)
			}
		} else if textW > 24*s {
			eqSz := 9.5 * s
			eqGap := 6 * s
			titleMaxW := textW - eqSz - eqGap
			if titleMaxW < 20*s {
				titleMaxW = textW
			}
			// Title row + smooth edge-faded marquee + inline live equalizer
			titleTop := 2.5 * s
			if vinylMode {
				titleTop = 3.5 * s
			}
			fontFam, gdiW := resolveUIFont(fwSemibold)
			measured := c.measureTextFace(fontFam, title, 11.4*s, gdiW)
			var off float32
			if measured > titleMaxW+1.0 {
				titleOverflow = true
				if playing || hovered {
					off = computeMarqueeOffset(marqueeElapsed, measured-titleMaxW, 24*s)
				}
			}
			c.DrawTextAlphaMarquee(tbFont, title, curX, titleTop, titleMaxW, 15*s, 11.4*s, fwSemibold, fg, off, 10*s)
			eqX := curX + min32(measured, titleMaxW) + eqGap
			if eqX+eqSz <= textRightLimit && hasActive {
				c.DrawMediaEqualizerWithPeak(eqX, titleTop+2.5*s, eqSz, w.animTick, playing, eqPeak, hasEqPeak, accent)
			}
			// Subtitle (Artist · App)
			subTop := 16.5 * s
			if vinylMode {
				subTop = 17.5 * s
			}
			c.DrawTextAlpha(tbFont, sub, curX, subTop, textW, 13.5*s, 9.8*s, fwRegular, muted, dtLeft)
		}

		// Inline Prev / Play-Pause / Next controls
		ctrlAlpha := uint8(190)
		if hovered {
			ctrlAlpha = 255
		}
		ctrlCol := rgbaCol(fg.R, fg.G, fg.B, ctrlAlpha)
		icSz := 12 * s

		prevIc := icSz
		if pressedBtn == "prev" {
			c.FillCircle(prevR.X+prevR.W/2, prevR.Y+prevR.H/2, prevR.W/2, rgbaCol(accent.R, accent.G, accent.B, 64))
			prevIc *= 0.88
		} else if hoverBtn == "prev" {
			c.FillCircle(prevR.X+prevR.W/2, prevR.Y+prevR.H/2, prevR.W/2, pal.hoverBg)
		}
		c.DrawMediaPrevIcon(prevR.X+(prevR.W-prevIc)/2, prevR.Y+(prevR.H-prevIc)/2, prevIc, ctrlCol)

		playIc := icSz
		if pressedBtn == "play" {
			c.FillCircle(playR.X+playR.W/2, playR.Y+playR.H/2, playR.W/2, rgbaCol(accent.R, accent.G, accent.B, 96))
			playIc *= 0.88
		} else if hoverBtn == "play" {
			c.FillCircle(playR.X+playR.W/2, playR.Y+playR.H/2, playR.W/2, rgbaCol(accent.R, accent.G, accent.B, 56))
		} else if hovered {
			c.FillCircle(playR.X+playR.W/2, playR.Y+playR.H/2, playR.W/2, rgbaCol(accent.R, accent.G, accent.B, 34))
		}
		if playing {
			c.DrawMediaPauseIcon(playR.X+(playR.W-playIc)/2, playR.Y+(playR.H-playIc)/2, playIc, fg)
		} else {
			c.DrawMediaPlayIcon(playR.X+(playR.W-playIc)/2, playR.Y+(playR.H-playIc)/2, playIc, fg)
		}

		nextIc := icSz
		if pressedBtn == "next" {
			c.FillCircle(nextR.X+nextR.W/2, nextR.Y+nextR.H/2, nextR.W/2, rgbaCol(accent.R, accent.G, accent.B, 64))
			nextIc *= 0.88
		} else if hoverBtn == "next" {
			c.FillCircle(nextR.X+nextR.W/2, nextR.Y+nextR.H/2, nextR.W/2, pal.hoverBg)
		}
		c.DrawMediaNextIcon(nextR.X+(nextR.W-nextIc)/2, nextR.Y+(nextR.H-nextIc)/2, nextIc, ctrlCol)
	}

	w.marqueeOverflow = titleOverflow

	// Bottom 2px progress hairline (or live volume hairline during inline Volume OSD)
	if !vinylMode || showVolOSD {
		barPad := 6 * s
		barW := cw - barPad*2
		barH := 2 * s
		barY := ch - barH - 0.8*s
		trackCol := rgbaCol(255, 255, 255, 34)
		if lightTaskbar {
			trackCol = rgbaCol(24, 24, 27, 30)
		}
		c.FillRoundedRect(barPad, barY, barW, barH, barH/2, trackCol)
		barFrac := progress
		barCol := accent
		if showVolOSD {
			barFrac = w.volOSDLevel
			if w.volOSDMuted {
				barCol = pal.critical
			}
		}
		if (hasActive || showVolOSD) && barFrac > 0.005 {
			fillAlpha := uint8(205)
			if hovered || showVolOSD {
				fillAlpha = 255
			}
			c.FillRoundedRect(barPad, barY, barW*barFrac, barH, barH/2, rgbaCol(barCol.R, barCol.G, barCol.B, fillAlpha))
		}
	}
}

func (w *MediaWidget) showContextMenu(hwnd uintptr) {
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

	tr := i18n.T()
	c := w.cfg.Get()

	appendItem(mfString, cmdMediaOpenPanel, tr.MediaTitle)
	if w.mediaMgr != nil {
		sn := w.mediaMgr.Snapshot()
		if sn.HasMic() {
			micLbl := tr.MediaMicMuteMenu
			if sn.MicMuted {
				micLbl = tr.MediaMicUnmuteMenu
			}
			appendItem(chk(sn.MicMuted), cmdMediaMicMute, micLbl)
		}
	}
	appendItem(mfSeparator, 0, "")
	appendItem(chk(c.MediaCompact), cmdMediaCompact, tr.MenuMediaCompact)
	appendItem(chk(c.MediaVinylMode), cmdMediaVinyl, tr.MenuMediaVinyl)
	appendItem(chk(c.MediaAudioBattery), cmdMediaAudioBatt, tr.MenuMediaAudioBatt)
	appendItem(chk(c.MediaShowMicBadge), cmdMediaMicBadge, tr.MediaMicBadgeLabel)
	appendItem(chk(c.MediaAutoHide), cmdMediaAutoHide, tr.MediaAutoHideLabel)
	appendItem(mfSeparator, 0, "")
	posMenu, _, _ := procCreatePopupMenu.Call()
	if posMenu != 0 {
		defer procDestroyMenu.Call(posMenu)
		appendSub := func(id uintptr, label string, checked bool) {
			p, _ := syscall.UTF16PtrFromString(label)
			procAppendMenuW.Call(posMenu, chk(checked), id, uintptr(unsafe.Pointer(p)))
		}
		appendSub(cmdMediaPosAuto, tr.MenuPosAuto, c.MediaPosPreset == "" && !w.cfg.HasCustomMediaPos())
		appendSub(cmdMediaPosLeft, tr.MenuPosLeft, c.MediaPosPreset == "left")
		appendSub(cmdMediaPosRight, tr.MenuPosRight, c.MediaPosPreset == "right")
		pLbl, _ := syscall.UTF16PtrFromString(tr.MenuSubPosition)
		procAppendMenuW.Call(menu, mfPopup|mfString, posMenu, uintptr(unsafe.Pointer(pLbl)))
	}
	appendItem(chk(c.TaskbarLocked), cmdMediaLockPos, tr.MenuLockBarPos)
	appendItem(mfString, cmdMediaResetPos, tr.MenuResetMediaPos)
	appendItem(mfSeparator, 0, "")
	appendItem(mfString, cmdMediaSettings, tr.MenuSettings)
	appendItem(mfString, cmdMediaHide, tr.HideFromTaskbar)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(hwnd)

	cmd, _, _ := procTrackPopupMenu.Call(
		menu,
		tpmRightButton|tpmBottomAlign|tpmReturnCmd,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		hwnd,
		0,
	)
	procPostMessageW.Call(hwnd, wmNull, 0, 0)

	peer := w.findPeerByHwnd(hwnd)
	anchorX, anchorY, monH := w.curX, w.curY, w.monitorH
	anchorW, anchorH, anchorEdge := w.curW, w.curH, w.edge
	if peer != nil {
		anchorX, anchorY, monH = peer.curX, peer.curY, peer.monitorH
		anchorW, anchorH, anchorEdge = peer.curW, peer.curH, peer.edge
	}

	switch cmd {
	case cmdMediaOpenPanel:
		if w.onToggleFlyout != nil {
			ax, ay := widgetAnchorPoint(anchorX, anchorY, anchorW, anchorH, anchorEdge)
			w.onToggleFlyout(ax, ay, monH)
		}
	case cmdMediaMicMute:
		if w.mediaMgr != nil {
			w.mediaMgr.ToggleMicMute()
		}
	case cmdMediaMicBadge:
		_ = w.cfg.SetMediaShowMicBadge(!c.MediaShowMicBadge)
		w.SyncAndShow()
	case cmdMediaCompact:
		w.ToggleCompact()
	case cmdMediaVinyl:
		_ = w.cfg.SetMediaVinylMode(!c.MediaVinylMode)
		w.SyncAndShow()
		if activeMediaFlyout != nil {
			activeMediaFlyout.RefreshTheme()
		}
	case cmdMediaAudioBatt:
		_ = w.cfg.SetMediaAudioBattery(!c.MediaAudioBattery)
		w.SyncAndShow()
	case cmdMediaAutoHide:
		_ = w.cfg.SetMediaAutoHide(!c.MediaAutoHide)
		w.SyncAndShow()
		coordinateTaskbarWidgets("media")
	case cmdMediaPosAuto:
		w.SetPositionPreset("")
	case cmdMediaPosLeft:
		w.SetPositionPreset("left")
	case cmdMediaPosRight:
		w.SetPositionPreset("right")
	case cmdMediaLockPos:
		_ = w.cfg.SetTaskbarLocked(!c.TaskbarLocked)
	case cmdMediaResetPos:
		w.ResetPosition()
	case cmdMediaSettings:
		if peer != nil && activeApp != nil && activeApp.flyout != nil {
			ax, ay := widgetAnchorPoint(anchorX, anchorY, anchorW, anchorH, anchorEdge)
			activeApp.flyout.ShowSettingsAt(ax, ay, monH)
		} else if w.onOpenSettings != nil {
			w.onOpenSettings()
		}
	case cmdMediaHide:
		w.SetEnabled(false)
	}
}

func (w *MediaWidget) handleClick(mx, my float32, cw, ch int32, winX, winY int32, edge taskbarEdge, monH uintptr, s float32, compact bool, micBadgeR rectF) {
	if micBadgeR.W > 0 && micBadgeR.H > 0 && (hitArea{R: micBadgeR}).contains(mx, my) {
		if w.mediaMgr != nil {
			w.mediaMgr.ToggleMicMute()
		}
		return
	}
	hasMedia := w.mediaMgr != nil && w.mediaMgr.Snapshot().HasMedia()
	if !hasMedia {
		if w.onToggleFlyout != nil {
			ax, ay := widgetAnchorPoint(winX, winY, cw, ch, edge)
			w.onToggleFlyout(ax, ay, monH)
		}
		return
	}
	btn := w.hitTestBtnOriented(mx, my, float32(cw), float32(ch), s, compact, edge.isVertical(), micBadgeR)
	switch btn {
	case "prev":
		if w.mediaMgr != nil {
			w.mediaMgr.Prev()
		}
	case "play":
		if w.mediaMgr != nil {
			w.mediaMgr.TogglePlayPause()
		}
	case "next":
		if w.mediaMgr != nil {
			w.mediaMgr.Next()
		}
	default:
		if w.onToggleFlyout != nil {
			ax, ay := widgetAnchorPoint(winX, winY, cw, ch, edge)
			w.onToggleFlyout(ax, ay, monH)
		}
	}
}

func (w *MediaWidget) updateHoverTooltip(hoverBtn string, winX, winY, winW, winH int32, edge taskbarEdge, monH uintptr, s float32) {
	if w.tooltip == nil || w.dragging || (activeMediaFlyout != nil && activeMediaFlyout.IsVisible()) {
		w.HideTooltip()
		return
	}
	if hoverBtn != "body" {
		w.HideTooltip()
		return
	}
	ax, ay := widgetAnchorPoint(winX, winY, winW, winH, edge)
	w.hoverAnchorX = ax
	w.hoverAnchorY = ay
	w.hoverMonH = monH
	w.hoverScale = s
	if w.tooltip.IsVisible() {
		return
	}
	if !w.hoverDwellArmd {
		w.hoverDwellArmd = true
		procSetTimer.Call(w.hwnd, timerMediaTooltipDwell, 360, 0)
	}
}

func (w *MediaWidget) fireHoverTooltip() {
	w.hoverDwellArmd = false
	procKillTimer.Call(w.hwnd, timerMediaTooltipDwell)
	if w.tooltip == nil || w.anyDragging() || !w.anyHovered() || (activeMediaFlyout != nil && activeMediaFlyout.IsVisible()) {
		return
	}
	if w.mediaMgr == nil {
		return
	}
	sn := w.mediaMgr.Snapshot()
	if !sn.HasMedia() {
		return
	}
	w.tooltip.Show(sn, w.hoverAnchorX, w.hoverAnchorY, w.hoverMonH, w.hoverScale)
}

func mediaWidgetWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	w := activeMediaWidget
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
			peer.hoverBtn = ""
			peer.pressedBtn = ""
			return 0
		case wmEraseBkgnd:
			return 1
		case wmPaint:
			var ps paintStruct
			hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			if hdc != 0 {
				procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			}
			if w.mediaMgr != nil {
				w.updatePeerSurface(peer, w.mediaMgr.Snapshot())
			}
			return 0
		case wmSetCursor:
			setTaskbarWidgetCursor(peer.dragging, peer.dragMoved, peer.edge.isVertical())
			return 1
		case wmMouseMove:
			mx := float32(int16(lParam & 0xFFFF))
			my := float32(int16((lParam >> 16) & 0xFFFF))
			if !peer.tracking {
				beginTrackMouseLeave(hwnd)
				peer.tracking = true
			}
			if peer.dragging {
				if moved, justStarted := peer.stepDrag("media", hwnd, peer.taskbarHwnd, &peer.curX, &peer.curY, peer.curW, peer.curH, peer.edge, peer.scale, w.isLocked()); moved && (justStarted || peer.pressedBtn != "") {
					peer.pressedBtn = ""
					if w.mediaMgr != nil {
						w.updatePeerSurface(peer, w.mediaMgr.Snapshot())
					}
				}
			} else {
				btn := w.hitTestBtnOriented(mx, my, float32(peer.curW), float32(peer.curH), peer.scale, w.isCompact() || peer.autoCompact, peer.edge.isVertical(), peer.micBadgeR)
				needRedraw := !peer.hovered || peer.hoverBtn != btn
				peer.hovered = true
				peer.hoverBtn = btn
				if needRedraw && w.mediaMgr != nil {
					sn := w.mediaMgr.Snapshot()
					w.updatePeerSurface(peer, sn)
					playing := sn.Active != nil && sn.Active.Status == media.StatusPlaying
					w.syncAnimTimer(playing)
				}
				w.updateHoverTooltip(btn, peer.curX, peer.curY, peer.curW, peer.curH, peer.edge, peer.monitorH, peer.scale)
			}
			return 0
		case wmMouseLeave:
			peer.tracking = false
			peer.hovered = false
			peer.hoverBtn = ""
			peer.pressedBtn = ""
			w.HideTooltip()
			if w.mediaMgr != nil {
				sn := w.mediaMgr.Snapshot()
				w.updatePeerSurface(peer, sn)
				playing := sn.Active != nil && sn.Active.Status == media.StatusPlaying
				w.syncAnimTimer(playing)
			}
			return 0
		case wmLButtonDown:
			w.HideTooltip()
			mx := float32(int16(lParam & 0xFFFF))
			my := float32(int16((lParam >> 16) & 0xFFFF))
			if w.mediaMgr != nil {
				sn := w.mediaMgr.Snapshot()
				if sn.HasMedia() {
					btn := w.hitTestBtnOriented(mx, my, float32(peer.curW), float32(peer.curH), peer.scale, w.isCompact() || peer.autoCompact, peer.edge.isVertical(), peer.micBadgeR)
					if btn == "prev" || btn == "play" || btn == "next" {
						peer.pressedBtn = btn
						w.updatePeerSurface(peer, sn)
					}
				}
			}
			peer.beginDrag(hwnd, peer.curX, peer.curY, peer.edge, w.isLocked())
			return 0
		case wmCaptureChanged:
			wasMoved := peer.cancelDrag()
			if peer.pressedBtn != "" || wasMoved {
				peer.pressedBtn = ""
				if w.mediaMgr != nil {
					w.updatePeerSurface(peer, w.mediaMgr.Snapshot())
				}
			}
			return 0
		case wmLButtonUp:
			w.HideTooltip()
			wasPressed := peer.pressedBtn != ""
			peer.pressedBtn = ""
			var saveX func(int, bool, int) error
			var saveAnchor func(int, config.WidgetAnchor) error
			if w.cfg != nil {
				saveX = w.cfg.SetMediaWidgetXFor
				saveAnchor = w.cfg.SetMediaAnchorFor
			}
			if peer.endDrag("media", peer.targetIndex, peer.isPrimary, peer.taskbarHwnd, peer.curX, peer.curY, peer.curW, peer.curH, peer.edge, peer.scale, saveX, saveAnchor, func() {
				if w.mediaMgr != nil {
					w.updatePeerSurface(peer, w.mediaMgr.Snapshot())
				}
			}) {
				return 0
			}
			if wasPressed && w.mediaMgr != nil {
				w.updatePeerSurface(peer, w.mediaMgr.Snapshot())
			}
			mx := float32(int16(lParam & 0xFFFF))
			my := float32(int16((lParam >> 16) & 0xFFFF))
			w.handleClick(mx, my, peer.curW, peer.curH, peer.curX, peer.curY, peer.edge, peer.monitorH, peer.scale, w.isCompact() || peer.autoCompact, peer.micBadgeR)
			return 0
		case wmMButtonUp:
			w.ToggleCompact()
			return 0
		case wmRButtonUp:
			w.HideTooltip()
			w.showContextMenu(hwnd)
			return 0
		case wmMouseWheel:
			delta := int16((wParam >> 16) & 0xFFFF)
			if w.mediaMgr != nil {
				sn := w.mediaMgr.Snapshot()
				step := float32(0.05)
				if delta < 0 {
					step = -step
				}
				newVol := clamp01(sn.Volume + step)
				w.mediaMgr.SetVolume(newVol)
				w.triggerVolumeOSD(newVol, newVol <= 0.001)
				w.updatePeerSurface(peer, w.mediaMgr.Snapshot())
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
			w.animIntervalMs = 0
			w.dragging = false
			w.tracking = false
			w.hovered = false
			w.hoverBtn = ""
			w.pressedBtn = ""
		}
		return 0
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		if w.mediaMgr != nil {
			w.updateLayeredSurface(w.mediaMgr.Snapshot())
		}
		return 0
	case wmSetCursor:
		setTaskbarWidgetCursor(w.dragging, w.dragMoved, w.edge.isVertical())
		return 1
	case wmMouseMove:
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
		if !w.tracking {
			beginTrackMouseLeave(hwnd)
			w.tracking = true
		}
		if w.dragging {
			if moved, justStarted := w.stepDrag("media", hwnd, w.taskbarHwnd, &w.curX, &w.curY, w.curW, w.curH, w.edge, w.scale, w.isLocked()); moved && (justStarted || w.pressedBtn != "") {
				w.pressedBtn = ""
				if w.mediaMgr != nil {
					w.updateLayeredSurface(w.mediaMgr.Snapshot())
				}
			}
		} else {
			btn := w.hitTestBtnOriented(mx, my, float32(w.curW), float32(w.curH), w.scale, w.isCompact() || w.autoCompact, w.edge.isVertical(), w.micBadgeR)
			needRedraw := !w.hovered || w.hoverBtn != btn
			w.hovered = true
			w.hoverBtn = btn
			if needRedraw && w.mediaMgr != nil {
				sn := w.mediaMgr.Snapshot()
				w.updateLayeredSurface(sn)
				playing := sn.Active != nil && sn.Active.Status == media.StatusPlaying
				w.syncAnimTimer(playing)
			}
			w.updateHoverTooltip(btn, w.curX, w.curY, w.curW, w.curH, w.edge, w.monitorH, w.scale)
		}
		return 0
	case wmMouseLeave:
		w.tracking = false
		w.hovered = false
		w.hoverBtn = ""
		w.pressedBtn = ""
		w.HideTooltip()
		if w.mediaMgr != nil {
			sn := w.mediaMgr.Snapshot()
			w.updateLayeredSurface(sn)
			playing := sn.Active != nil && sn.Active.Status == media.StatusPlaying
			w.syncAnimTimer(playing)
		}
		return 0
	case wmLButtonDown:
		w.HideTooltip()
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
		if w.mediaMgr != nil {
			sn := w.mediaMgr.Snapshot()
			if sn.HasMedia() {
				btn := w.hitTestBtnOriented(mx, my, float32(w.curW), float32(w.curH), w.scale, w.isCompact() || w.autoCompact, w.edge.isVertical(), w.micBadgeR)
				if btn == "prev" || btn == "play" || btn == "next" {
					w.pressedBtn = btn
					w.updateLayeredSurface(sn)
				}
			}
		}
		w.beginDrag(hwnd, w.curX, w.curY, w.edge, w.isLocked())
		return 0
	case wmCaptureChanged:
		wasMoved := w.cancelDrag()
		if w.pressedBtn != "" || wasMoved {
			w.pressedBtn = ""
			if w.mediaMgr != nil {
				w.updateLayeredSurface(w.mediaMgr.Snapshot())
			}
		}
		return 0
	case wmLButtonUp:
		w.HideTooltip()
		wasPressed := w.pressedBtn != ""
		w.pressedBtn = ""
		var saveX func(int, bool, int) error
		var saveAnchor func(int, config.WidgetAnchor) error
		if w.cfg != nil {
			saveX = w.cfg.SetMediaWidgetXFor
			saveAnchor = w.cfg.SetMediaAnchorFor
		}
		if w.endDrag("media", w.targetIndex, w.isPrimary, w.taskbarHwnd, w.curX, w.curY, w.curW, w.curH, w.edge, w.scale, saveX, saveAnchor, func() {
			if w.mediaMgr != nil {
				w.updateLayeredSurface(w.mediaMgr.Snapshot())
			}
		}) {
			return 0
		}
		if wasPressed && w.mediaMgr != nil {
			w.updateLayeredSurface(w.mediaMgr.Snapshot())
		}
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
		w.handleClick(mx, my, w.curW, w.curH, w.curX, w.curY, w.edge, w.monitorH, w.scale, w.isCompact() || w.autoCompact, w.micBadgeR)
		return 0
	case wmMButtonUp:
		w.HideTooltip()
		w.ToggleCompact()
		return 0
	case wmRButtonUp:
		w.HideTooltip()
		w.showContextMenu(hwnd)
		return 0
	case wmMouseWheel:
		delta := int16((wParam >> 16) & 0xFFFF)
		if w.mediaMgr != nil {
			sn := w.mediaMgr.Snapshot()
			step := float32(0.05)
			if delta < 0 {
				step = -step
			}
			newVol := clamp01(sn.Volume + step)
			w.mediaMgr.SetVolume(newVol)
			w.triggerVolumeOSD(newVol, newVol <= 0.001)
			w.updateLayeredSurface(w.mediaMgr.Snapshot())
		}
		return 0
	case wmTimer:
		switch wParam {
		case timerMediaSync:
			if !w.anyDragging() {
				w.sync(false)
			}
		case timerMediaAnim:
			if !w.anyDragging() && w.mediaMgr != nil {
				if w.animIntervalMs <= 60 {
					w.animSubTick++
					if w.animSubTick%4 == 0 {
						w.animTick++
					}
				} else {
					w.animTick++
				}
				sn := w.mediaMgr.Snapshot()
				playing := sn.Active != nil && sn.Active.Status == media.StatusPlaying
				if w.isVinylMode() {
					w.vinyl.step(playing, time.Now())
				}
				if isWinVisible(w.hwnd) {
					w.updateLayeredSurface(sn)
				}
				for _, p := range w.peers {
					if isWinVisible(p.hwnd) {
						w.updatePeerSurface(p, sn)
					}
				}
				w.syncAnimTimer(playing)
			}
		case timerMediaTooltipDwell:
			w.fireHoverTooltip()
		case timerMediaVolOSD:
			procKillTimer.Call(w.hwnd, timerMediaVolOSD)
			w.volOSDUntil = time.Time{}
			if w.mediaMgr != nil {
				sn := w.mediaMgr.Snapshot()
				if isWinVisible(w.hwnd) {
					w.updateLayeredSurface(sn)
				}
				for _, p := range w.peers {
					if isWinVisible(p.hwnd) {
						w.updatePeerSurface(p, sn)
					}
				}
			}
		}
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
