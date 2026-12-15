//go:build windows

package ui

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/config"
	"vylt/internal/i18n"
	"vylt/internal/media"
)

const (
	timerMediaSync         = 20
	timerMediaAnim         = 21
	timerMediaTooltipDwell = 22

	cmdMediaOpenPanel = 2001
	cmdMediaCompact   = 2002
	cmdMediaAutoHide  = 2003
	cmdMediaResetPos  = 2004
	cmdMediaHide      = 2005
	cmdMediaSettings  = 2006
	cmdMediaLockPos   = 2007
)

type mediaPeer struct {
	hwnd         uintptr
	scale        float32
	hovered      bool
	hoverBtn     string
	pressedBtn   string
	tracking     bool
	monitorH     uintptr
	taskbarHwnd  uintptr
	targetIndex  int
	isPrimary    bool
	edge         taskbarEdge
	dragging     bool
	dragMoved    bool
	dragStartPt  point
	dragStartWin int32
	curX         int32
	curY         int32
	curW         int32
	curH         int32
}

// MediaWidget renders Vylt's independent Concept A ("Borderless Now Playing") multimedia island
// on the Windows 11 taskbar, completely detached from the battery bar and freely draggable.
type MediaWidget struct {
	hwnd           uintptr
	hInstance      uintptr
	className      *uint16
	mediaMgr       *media.Manager
	cfg            *config.Store
	onToggleFlyout func(anchorX, anchorY int32, monH uintptr)
	onOpenSettings func()

	scale       float32
	hovered     bool
	hoverBtn    string // "", "prev", "play", "next", "body"
	pressedBtn  string // "", "prev", "play", "next"
	tracking    bool
	enabled     bool
	hiddenFS    bool
	monitorH    uintptr
	taskbarHwnd uintptr
	targetIndex int
	isPrimary   bool
	edge        taskbarEdge

	peers []*mediaPeer

	// Drag state for sliding freely anywhere along the taskbar
	dragging     bool
	dragMoved    bool
	dragStartPt  point
	dragStartWin int32
	curX         int32
	curY         int32
	curW         int32
	curH         int32

	// Animated equalizer + smooth marquee tick while playing/overflowing
	animTick        int
	animSubTick     int
	animRunning     bool
	animIntervalMs  uintptr
	marqueeTitle    string
	marqueeStart    time.Time
	marqueeOverflow bool

	// Hover tooltip callback
	tooltip        *MediaTooltip
	hoverDwellArmd bool
	hoverAnchorX   int32
	hoverAnchorY   int32
	hoverMonH      uintptr
	hoverScale     float32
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
	title, _ := syscall.UTF16PtrFromString("Vylt Media Bar")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExNoActivate|wsExLayered,
		uintptr(unsafe.Pointer(w.className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 220, 34,
		0, 0, w.hInstance, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW media widget failed: %w", err)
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
	noBorder := uint32(0xFFFFFFFE)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&noBorder)), 4)
	applyTaskbarOverlayDWM(hwnd)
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
		return
	}
	w.SyncAndShow()
}

func (w *MediaWidget) ToggleCompact() {
	if w.cfg == nil {
		return
	}
	_ = w.cfg.SetMediaCompact(!w.cfg.Get().MediaCompact)
	w.SyncAndShow()
}

func (w *MediaWidget) ResetPosition() {
	if w.cfg == nil {
		return
	}
	_ = w.cfg.SetMediaWidgetX(-1)
	w.SyncAndShow()
}

func (w *MediaWidget) isCompact() bool {
	return w.cfg != nil && w.cfg.Get().MediaCompact
}

func (w *MediaWidget) shouldShow(sn media.Snapshot) bool {
	if !w.enabled {
		return false
	}
	if w.cfg != nil && w.cfg.Get().MediaAutoHide && !sn.HasMedia() {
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

func (w *MediaWidget) syncAnimTimer(playing bool) {
	if w.hwnd == 0 {
		return
	}
	wantMarquee := w.marqueeOverflow && (playing || w.anyHovered())
	want := w.enabled && !w.hiddenFS && (playing || wantMarquee)
	desiredMs := uintptr(180)
	if wantMarquee {
		desiredMs = 45
	}
	if want {
		if !w.animRunning || w.animIntervalMs != desiredMs {
			procSetTimer.Call(w.hwnd, timerMediaAnim, desiredMs, 0)
			w.animRunning = true
			w.animIntervalMs = desiredMs
		}
	} else if w.animRunning {
		procKillTimer.Call(w.hwnd, timerMediaAnim)
		w.animRunning = false
		w.animIntervalMs = 0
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
		title, _ := syscall.UTF16PtrFromString("Vylt Media Bar")
		hwnd, _, _ := procCreateWindowExW.Call(
			wsExTopmost|wsExToolWin|wsExNoActivate|wsExLayered,
			uintptr(unsafe.Pointer(w.className)),
			uintptr(unsafe.Pointer(title)),
			wsPopup,
			0, 0, 220, 34,
			0, 0, w.hInstance, 0,
		)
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
	if w == nil || !w.enabled || w.hiddenFS || w.dragging {
		return
	}
	ensureOverlayAboveTaskbar(w.hwnd, w.taskbarHwnd)
	for _, p := range w.peers {
		ensureOverlayAboveTaskbar(p.hwnd, p.taskbarHwnd)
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
			w.syncAnimTimer(false)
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
		savedX = c.MediaWidgetX
	}
	targets := selectTaskbars(allBars, pref)
	if len(targets) == 0 {
		if isWinVisible(w.hwnd) {
			procShowWindow.Call(w.hwnd, swHide)
		}
		w.hidePeersFrom(0)
		return
	}

	wasHiddenFS := w.hiddenFS
	w.hiddenFS = false
	idle := !sn.HasMedia()
	playing := sn.Active != nil && sn.Active.Status == media.StatusPlaying

	t0 := targets[0]
	t0Edge := t0.edge()
	w.targetIndex = t0.Index
	w.isPrimary = t0.IsPrimary
	if isTaskbarAutoHidden(t0.Hwnd, t0.TrayRc, t0.MonRc) {
		if isWinVisible(w.hwnd) {
			procShowWindow.Call(w.hwnd, swHide)
		}
		w.taskbarHwnd = t0.Hwnd
		w.edge = t0Edge
	} else {
		newScale := dpiScaleForHwnd(t0.Hwnd)
		width, height := w.computeSizeForState(w.isCompact(), idle, t0, newScale)
		t0SavedX, t0HasSaved := savedX, savedX >= 0
		if w.cfg != nil {
			t0SavedX, t0HasSaved = w.cfg.MediaWidgetXFor(t0.Index, t0.IsPrimary)
		}
		x, y := computeMediaWidgetXY(t0, width, height, newScale, t0SavedX, t0HasSaved)
		if t0Edge.isVertical() {
			bounds := probeTaskbarSafeBounds(t0, height, newScale)
			sib := siblingAxisSpanForTaskbar(true, t0.Hwnd, true)
			y = resolveNonOverlappingX(y, height, bounds.MinX, bounds.MaxX, sib, int32(10*newScale))
		} else {
			bounds := probeTaskbarSafeBounds(t0, width, newScale)
			sib := siblingAxisSpanForTaskbar(true, t0.Hwnd, false)
			x = resolveNonOverlappingX(x, width, bounds.MinX, bounds.MaxX, sib, int32(10*newScale))
		}
		geomChanged := x != w.curX || y != w.curY || width != w.curW || height != w.curH || newScale != w.scale || t0Edge != w.edge
		wasVisible := isWinVisible(w.hwnd)

		w.scale = newScale
		w.curX = x
		w.curY = y
		w.curW = width
		w.curH = height
		w.monitorH = t0.MonitorH
		w.taskbarHwnd = t0.Hwnd
		w.edge = t0Edge

		ownerChanged := ensureTaskbarOwner(w.hwnd, t0.Hwnd)
		if forceRedraw || wasHiddenFS || geomChanged || !wasVisible {
			w.updateLayeredSurface(sn)
		}
		syncOverlayWindowPos(w.hwnd, t0.Hwnd, x, y, width, height, geomChanged, ownerChanged, wasVisible)
	}

	for i := 1; i < len(targets); i++ {
		ti := targets[i]
		tiEdge := ti.edge()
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
			p.edge = tiEdge
			continue
		}
		newScale := dpiScaleForHwnd(ti.Hwnd)
		pw, ph := w.computeSizeForState(w.isCompact(), idle, ti, newScale)
		pSavedX, pHasSaved := -1, false
		if w.cfg != nil {
			pSavedX, pHasSaved = w.cfg.MediaWidgetXFor(ti.Index, ti.IsPrimary)
		}
		px, py := computeMediaWidgetXY(ti, pw, ph, newScale, pSavedX, pHasSaved)
		if tiEdge.isVertical() {
			pBounds := probeTaskbarSafeBounds(ti, ph, newScale)
			pSib := siblingAxisSpanForTaskbar(true, ti.Hwnd, true)
			py = resolveNonOverlappingX(py, ph, pBounds.MinX, pBounds.MaxX, pSib, int32(10*newScale))
		} else {
			pBounds := probeTaskbarSafeBounds(ti, pw, newScale)
			pSib := siblingAxisSpanForTaskbar(true, ti.Hwnd, false)
			px = resolveNonOverlappingX(px, pw, pBounds.MinX, pBounds.MaxX, pSib, int32(10*newScale))
		}
		geomChanged := px != p.curX || py != p.curY || pw != p.curW || ph != p.curH || newScale != p.scale || tiEdge != p.edge
		wasVisible := isWinVisible(p.hwnd)

		p.scale = newScale
		p.curX = px
		p.curY = py
		p.curW = pw
		p.curH = ph
		p.monitorH = ti.MonitorH
		p.taskbarHwnd = ti.Hwnd
		p.edge = tiEdge

		ownerChanged := ensureTaskbarOwner(p.hwnd, ti.Hwnd)
		if forceRedraw || wasHiddenFS || geomChanged || !wasVisible {
			w.updatePeerSurface(p, sn)
		}
		syncOverlayWindowPos(p.hwnd, ti.Hwnd, px, py, pw, ph, geomChanged, ownerChanged, wasVisible)
	}
	w.hidePeersFrom(len(targets) - 1)
	w.syncAnimTimer(playing)
}

func (w *MediaWidget) RefreshUI() {
	w.SyncAndShow()
}

func (w *MediaWidget) updateLayeredSurface(sn media.Snapshot) {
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

	w.renderToCanvasOriented(c, sn, isEffectiveTaskbarLightTheme(w.cfg), w.isCompact(), w.scale, w.hovered, w.hoverBtn, w.pressedBtn, w.edge.isVertical())
	c.PremultiplyAlpha()

	ptDst := point{X: w.curX, Y: w.curY}
	sz := sizeWin{CX: w.curW, CY: w.curH}
	ptSrc := point{X: 0, Y: 0}
	bf := blendFunction{
		BlendOp:             acSrcOver,
		SourceConstantAlpha: 255,
		AlphaFormat:         acSrcAlpha,
	}
	procUpdateLayeredWindow.Call(
		w.hwnd, screenDC,
		uintptr(unsafe.Pointer(&ptDst)),
		uintptr(unsafe.Pointer(&sz)),
		c.hdc,
		uintptr(unsafe.Pointer(&ptSrc)),
		0,
		uintptr(unsafe.Pointer(&bf)),
		ulwAlpha,
	)
}

func (w *MediaWidget) updatePeerSurface(p *mediaPeer, sn media.Snapshot) {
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

	w.renderToCanvasOriented(c, sn, isEffectiveTaskbarLightTheme(w.cfg), w.isCompact(), p.scale, p.hovered, p.hoverBtn, p.pressedBtn, p.edge.isVertical())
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

func (w *MediaWidget) hitTestBtnOriented(mx, my, cw, ch, s float32, compact, vertical bool) string {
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

	hitAlpha := rgbaCol(255, 255, 255, 1)
	if lightTaskbar {
		hitAlpha = rgbaCol(0, 0, 0, 1)
	}
	c.Clear(rgbaCol(0, 0, 0, 0))
	c.FillRect(0, 0, cw, ch, hitAlpha)

	// Hover state: subtle translucent glass pill + crisp 1px hairline border + subtle album-art adaptive glow
	if hovered {
		bgHover := rgbaCol(255, 255, 255, 20)
		bdrHover := rgbaCol(255, 255, 255, 34)
		if lightTaskbar {
			bgHover = rgbaCol(255, 255, 255, 165)
			bdrHover = rgbaCol(148, 163, 184, 130)
		}
		c.FillRoundedRect(0.5, 0.5, cw-1, ch-1, 8*s, bgHover)
		if hasAlbumAccent {
			glowX := 22 * s
			glowY := ch * 0.5
			glowR := cw * 0.65
			if vertical {
				glowX = cw * 0.5
				glowY = 22 * s
				glowR = ch * 0.65
			}
			peakA := float32(0.20)
			if lightTaskbar {
				peakA = 0.13
			}
			c.FillRoundedRectAmbientGlow(0.5, 0.5, cw-1, ch-1, 8*s, glowX, glowY, glowR, accent, peakA)
			bdrHover = rgbaCol(
				blendRGB(bdrHover, accent, 0.38).R,
				blendRGB(bdrHover, accent, 0.38).G,
				blendRGB(bdrHover, accent, 0.38).B,
				bdrHover.A,
			)
		}
		c.StrokeRoundedRect(0.5, 0.5, cw-1, ch-1, 8*s, 1*s, bdrHover)
	}

	// Compact idle pill when no media is active (saves taskbar space when Auto-Hide is off)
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

		outLbl := media.ShortOutputName(sn.OutputName)
		if outLbl == "" {
			outLbl = i18n.T().MediaTitle
		}
		textW := cw - curX - 8*s
		if textW > 18*s {
			c.DrawTextAlpha(tbFont, pctTxt, curX, 3.5*s, textW, 14*s, 11.2*s, fwSemibold, fg, dtLeft)
			c.DrawTextAlpha(tbFont, outLbl, curX, 17*s, textW, 12.5*s, 9.2*s, fwRegular, muted, dtLeft)
		}
		return
	}

	var progress float32
	if hasActive {
		progress = sn.Active.Progress(time.Now())
	}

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
		if hasActive && sn.Active.Thumb != nil {
			c.DrawRoundedNRGBA(sn.Active.Thumb, covX, covY, covSz, covSz, 6*s)
		} else {
			c.DrawFallbackAlbumArt(covX, covY, covSz, 6*s, accent)
		}
		if hasActive && playing {
			// Subtle live equalizer badge tucked cleanly in bottom-right corner of album art
			eqSz := 9 * s
			eqBgX := covX + covSz - eqSz - 2*s
			eqBgY := covY + covSz - eqSz - 2*s
			c.FillRoundedRect(eqBgX-1.5*s, eqBgY-1.5*s, eqSz+3*s, eqSz+3*s, 3*s, rgbaCol(12, 14, 18, 195))
			c.DrawMediaEqualizer(eqBgX, eqBgY, eqSz, w.animTick, playing, accent)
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

		// Bottom 2px progress hairline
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
			if hasActive && progress > 0.005 {
				fillAlpha := uint8(205)
				if hovered {
					fillAlpha = 255
				}
				c.FillRoundedRect(barPad, barY, barW*progress, barH, barH/2, rgbaCol(accent.R, accent.G, accent.B, fillAlpha))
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
		// Ultra-Compact mode (State 3): 22x22 cover + equalizer + title + play/pause
		covSz := 22 * s
		covY := (ch - 3*s - covSz) / 2
		if hasActive && sn.Active.Thumb != nil {
			c.DrawRoundedNRGBA(sn.Active.Thumb, curX, covY, covSz, covSz, 5.5*s)
		} else {
			c.DrawFallbackAlbumArt(curX, covY, covSz, 5.5*s, accent)
		}
		curX += covSz + 6*s

		eqSz := 10 * s
		c.DrawMediaEqualizer(curX, (ch-3*s-eqSz)/2, eqSz, w.animTick, playing, accent)
		curX += eqSz + 5*s

		titleW := playR.X - curX - 4*s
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
			c.DrawTextAlphaMarquee(tbFont, title, curX, 0, titleW, ch-3*s, 11.5*s, fwSemibold, fg, off, 10*s)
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
		// Standard Borderless Now Playing (State 1 & 2): 26x26 cover + Title/EQ + Artist·App + inline ⏮ ⏸ ⏭
		covSz := 26 * s
		covY := (ch - 3*s - covSz) / 2
		if hasActive && sn.Active.Thumb != nil {
			c.DrawRoundedNRGBA(sn.Active.Thumb, curX, covY, covSz, covSz, 6*s)
		} else {
			c.DrawFallbackAlbumArt(curX, covY, covSz, 6*s, accent)
		}
		curX += covSz + 8*s

		textW := prevR.X - curX - 4*s
		if textW > 24*s {
			eqSz := 9.5 * s
			eqGap := 6 * s
			titleMaxW := textW - eqSz - eqGap
			if titleMaxW < 20*s {
				titleMaxW = textW
			}
			// Title row + smooth edge-faded marquee + inline live equalizer
			titleTop := 2.5 * s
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
			if eqX+eqSz <= prevR.X-3*s && hasActive {
				c.DrawMediaEqualizer(eqX, titleTop+2.5*s, eqSz, w.animTick, playing, accent)
			}
			// Subtitle (Artist · App)
			c.DrawTextAlpha(tbFont, sub, curX, 16.5*s, textW, 13.5*s, 9.8*s, fwRegular, muted, dtLeft)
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

	// Bottom 2px progress hairline
	barPad := 6 * s
	barW := cw - barPad*2
	barH := 2 * s
	barY := ch - barH - 0.8*s
	trackCol := rgbaCol(255, 255, 255, 34)
	if lightTaskbar {
		trackCol = rgbaCol(24, 24, 27, 30)
	}
	c.FillRoundedRect(barPad, barY, barW, barH, barH/2, trackCol)
	if hasActive && progress > 0.005 {
		fillAlpha := uint8(205)
		if hovered {
			fillAlpha = 255
		}
		c.FillRoundedRect(barPad, barY, barW*progress, barH, barH/2, rgbaCol(accent.R, accent.G, accent.B, fillAlpha))
	}
}

func (w *MediaWidget) showContextMenu() {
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

	tr := i18n.T()
	c := w.cfg.Get()
	compactFlag := uintptr(mfString | mfUnchecked)
	if c.MediaCompact {
		compactFlag = mfString | mfChecked
	}
	autoHideFlag := uintptr(mfString | mfUnchecked)
	if c.MediaAutoHide {
		autoHideFlag = mfString | mfChecked
	}
	lockFlag := uintptr(mfString | mfUnchecked)
	if c.TaskbarLocked {
		lockFlag = mfString | mfChecked
	}

	appendItem(mfString, cmdMediaOpenPanel, tr.MediaTitle)
	appendItem(mfSeparator, 0, "")
	appendItem(compactFlag, cmdMediaCompact, tr.MenuMediaCompact)
	appendItem(autoHideFlag, cmdMediaAutoHide, tr.MediaAutoHideLabel)
	appendItem(lockFlag, cmdMediaLockPos, tr.MenuLockBarPos)
	appendItem(mfString, cmdMediaResetPos, tr.MenuResetMediaPos)
	appendItem(mfSeparator, 0, "")
	appendItem(mfString, cmdMediaSettings, tr.MenuSettings)
	appendItem(mfString, cmdMediaHide, tr.HideDevice)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(w.hwnd)

	cmd, _, _ := procTrackPopupMenu.Call(
		menu,
		tpmRightButton|tpmBottomAlign|tpmReturnCmd,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		w.hwnd,
		0,
	)
	procPostMessageW.Call(w.hwnd, wmNull, 0, 0)

	switch cmd {
	case cmdMediaOpenPanel:
		if w.onToggleFlyout != nil {
			ax, ay := widgetAnchorPoint(w.curX, w.curY, w.curW, w.curH, w.edge)
			w.onToggleFlyout(ax, ay, w.monitorH)
		}
	case cmdMediaCompact:
		w.ToggleCompact()
	case cmdMediaAutoHide:
		_ = w.cfg.SetMediaAutoHide(!c.MediaAutoHide)
		w.SyncAndShow()
	case cmdMediaLockPos:
		_ = w.cfg.SetTaskbarLocked(!c.TaskbarLocked)
	case cmdMediaResetPos:
		w.ResetPosition()
	case cmdMediaSettings:
		if w.onOpenSettings != nil {
			w.onOpenSettings()
		}
	case cmdMediaHide:
		w.SetEnabled(false)
	}
}

func (w *MediaWidget) handleClick(mx, my float32, cw, ch int32, winX, winY int32, edge taskbarEdge, monH uintptr, s float32) {
	hasMedia := w.mediaMgr != nil && w.mediaMgr.Snapshot().HasMedia()
	if !hasMedia {
		if w.onToggleFlyout != nil {
			ax, ay := widgetAnchorPoint(winX, winY, cw, ch, edge)
			w.onToggleFlyout(ax, ay, monH)
		}
		return
	}
	btn := w.hitTestBtnOriented(mx, my, float32(cw), float32(ch), s, w.isCompact(), edge.isVertical())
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
		case wmMouseMove:
			mx := float32(int16(lParam & 0xFFFF))
			my := float32(int16((lParam >> 16) & 0xFFFF))
			if !peer.tracking {
				tme := trackMouseEventStruct{
					CbSize:    uint32(unsafe.Sizeof(trackMouseEventStruct{})),
					DwFlags:   tmeLeave,
					HwndTrack: hwnd,
				}
				procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
				peer.tracking = true
			}
			if peer.dragging {
				var pt point
				procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
				if peer.edge.isVertical() {
					dy := pt.Y - peer.dragStartPt.Y
					if dy > 5 || dy < -5 {
						peer.dragMoved = true
					}
					if peer.dragMoved {
						if peer.pressedBtn != "" {
							peer.pressedBtn = ""
							if w.mediaMgr != nil {
								w.updatePeerSurface(peer, w.mediaMgr.Snapshot())
							}
						}
						newY := peer.dragStartWin + dy
						if tb, ok := findTaskbarForHwnd(peer.taskbarHwnd); ok {
							bounds := probeTaskbarSafeBounds(tb, peer.curH, peer.scale)
							sib := siblingAxisSpanForTaskbar(true, tb.Hwnd, true)
							newY = snapTaskbarDragX(newY, peer.curH, bounds, sib, peer.scale)
						}
						peer.curY = newY
						procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(peer.curX), uintptr(newY), 0, 0, swpNoSize|swpNoActivate)
					}
				} else {
					dx := pt.X - peer.dragStartPt.X
					if dx > 5 || dx < -5 {
						peer.dragMoved = true
					}
					if peer.dragMoved {
						if peer.pressedBtn != "" {
							peer.pressedBtn = ""
							if w.mediaMgr != nil {
								w.updatePeerSurface(peer, w.mediaMgr.Snapshot())
							}
						}
						newX := peer.dragStartWin + dx
						if tb, ok := findTaskbarForHwnd(peer.taskbarHwnd); ok {
							bounds := probeTaskbarSafeBounds(tb, peer.curW, peer.scale)
							sib := siblingAxisSpanForTaskbar(true, tb.Hwnd, false)
							newX = snapTaskbarDragX(newX, peer.curW, bounds, sib, peer.scale)
						}
						peer.curX = newX
						procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(newX), uintptr(peer.curY), 0, 0, swpNoSize|swpNoActivate)
					}
				}
			} else {
				btn := w.hitTestBtnOriented(mx, my, float32(peer.curW), float32(peer.curH), peer.scale, w.isCompact(), peer.edge.isVertical())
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
					btn := w.hitTestBtnOriented(mx, my, float32(peer.curW), float32(peer.curH), peer.scale, w.isCompact(), peer.edge.isVertical())
					if btn == "prev" || btn == "play" || btn == "next" {
						peer.pressedBtn = btn
						w.updatePeerSurface(peer, sn)
					}
				}
			}
			if !w.isLocked() {
				var pt point
				procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
				peer.dragging = true
				peer.dragMoved = false
				peer.dragStartPt = pt
				if peer.edge.isVertical() {
					peer.dragStartWin = peer.curY
				} else {
					peer.dragStartWin = peer.curX
				}
				procSetCapture.Call(hwnd)
			}
			return 0
		case wmCaptureChanged:
			peer.dragging = false
			if peer.pressedBtn != "" {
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
			if peer.dragging {
				procReleaseCapture.Call()
				peer.dragging = false
				if peer.dragMoved {
					if w.cfg != nil {
						pos := int(peer.curX)
						if peer.edge.isVertical() {
							pos = int(peer.curY)
						}
						_ = w.cfg.SetMediaWidgetXFor(peer.targetIndex, peer.isPrimary, pos)
					}
					return 0
				}
			}
			if wasPressed && w.mediaMgr != nil {
				w.updatePeerSurface(peer, w.mediaMgr.Snapshot())
			}
			mx := float32(int16(lParam & 0xFFFF))
			my := float32(int16((lParam >> 16) & 0xFFFF))
			w.handleClick(mx, my, peer.curW, peer.curH, peer.curX, peer.curY, peer.edge, peer.monitorH, peer.scale)
			return 0
		case wmMButtonUp:
			w.ToggleCompact()
			return 0
		case wmRButtonUp:
			w.HideTooltip()
			w.showContextMenu()
			return 0
		case wmMouseWheel:
			delta := int16((wParam >> 16) & 0xFFFF)
			if w.mediaMgr != nil {
				sn := w.mediaMgr.Snapshot()
				step := float32(0.05)
				if delta < 0 {
					step = -step
				}
				w.mediaMgr.SetVolume(sn.Volume + step)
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
	case wmMouseMove:
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
		if !w.tracking {
			tme := trackMouseEventStruct{
				CbSize:    uint32(unsafe.Sizeof(trackMouseEventStruct{})),
				DwFlags:   tmeLeave,
				HwndTrack: hwnd,
			}
			procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			w.tracking = true
		}
		if w.dragging {
			var pt point
			procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
			if w.edge.isVertical() {
				dy := pt.Y - w.dragStartPt.Y
				if dy > 5 || dy < -5 {
					w.dragMoved = true
				}
				if w.dragMoved {
					if w.pressedBtn != "" {
						w.pressedBtn = ""
						if w.mediaMgr != nil {
							w.updateLayeredSurface(w.mediaMgr.Snapshot())
						}
					}
					newY := w.dragStartWin + dy
					if tb, ok := findTaskbarForHwnd(w.taskbarHwnd); ok {
						bounds := probeTaskbarSafeBounds(tb, w.curH, w.scale)
						sib := siblingAxisSpanForTaskbar(true, tb.Hwnd, true)
						newY = snapTaskbarDragX(newY, w.curH, bounds, sib, w.scale)
					}
					w.curY = newY
					procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(w.curX), uintptr(newY), 0, 0, swpNoSize|swpNoActivate)
				}
			} else {
				dx := pt.X - w.dragStartPt.X
				if dx > 5 || dx < -5 {
					w.dragMoved = true
				}
				if w.dragMoved {
					if w.pressedBtn != "" {
						w.pressedBtn = ""
						if w.mediaMgr != nil {
							w.updateLayeredSurface(w.mediaMgr.Snapshot())
						}
					}
					newX := w.dragStartWin + dx
					if tb, ok := findTaskbarForHwnd(w.taskbarHwnd); ok {
						bounds := probeTaskbarSafeBounds(tb, w.curW, w.scale)
						sib := siblingAxisSpanForTaskbar(true, tb.Hwnd, false)
						newX = snapTaskbarDragX(newX, w.curW, bounds, sib, w.scale)
					}
					w.curX = newX
					procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(newX), uintptr(w.curY), 0, 0, swpNoSize|swpNoActivate)
				}
			}
		} else {
			btn := w.hitTestBtnOriented(mx, my, float32(w.curW), float32(w.curH), w.scale, w.isCompact(), w.edge.isVertical())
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
				btn := w.hitTestBtnOriented(mx, my, float32(w.curW), float32(w.curH), w.scale, w.isCompact(), w.edge.isVertical())
				if btn == "prev" || btn == "play" || btn == "next" {
					w.pressedBtn = btn
					w.updateLayeredSurface(sn)
				}
			}
		}
		if !w.isLocked() {
			var pt point
			procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
			w.dragging = true
			w.dragMoved = false
			w.dragStartPt = pt
			if w.edge.isVertical() {
				w.dragStartWin = w.curY
			} else {
				w.dragStartWin = w.curX
			}
			procSetCapture.Call(hwnd)
		}
		return 0
	case wmCaptureChanged:
		w.dragging = false
		if w.pressedBtn != "" {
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
		if w.dragging {
			procReleaseCapture.Call()
			w.dragging = false
			if w.dragMoved {
				if w.cfg != nil {
					pos := int(w.curX)
					if w.edge.isVertical() {
						pos = int(w.curY)
					}
					_ = w.cfg.SetMediaWidgetXFor(w.targetIndex, w.isPrimary, pos)
				}
				return 0
			}
		}
		if wasPressed && w.mediaMgr != nil {
			w.updateLayeredSurface(w.mediaMgr.Snapshot())
		}
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
		w.handleClick(mx, my, w.curW, w.curH, w.curX, w.curY, w.edge, w.monitorH, w.scale)
		return 0
	case wmMButtonUp:
		w.HideTooltip()
		w.ToggleCompact()
		return 0
	case wmRButtonUp:
		w.HideTooltip()
		w.showContextMenu()
		return 0
	case wmMouseWheel:
		delta := int16((wParam >> 16) & 0xFFFF)
		if w.mediaMgr != nil {
			sn := w.mediaMgr.Snapshot()
			step := float32(0.05)
			if delta < 0 {
				step = -step
			}
			w.mediaMgr.SetVolume(sn.Volume + step)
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
				w.updateLayeredSurface(sn)
				for _, p := range w.peers {
					w.updatePeerSurface(p, sn)
				}
				playing := sn.Active != nil && sn.Active.Status == media.StatusPlaying
				w.syncAnimTimer(playing)
			}
		case timerMediaTooltipDwell:
			w.fireHoverTooltip()
		}
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
