//go:build windows

package ui

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"vylt/internal/config"
	"vylt/internal/github"
	"vylt/internal/i18n"
)

const (
	timerGitHubSync         = 60
	timerGitHubTooltipDwell = 61
	timerGitHubPulse        = 62

	cmdGHOpenPanel = 4101
	cmdGHRefresh   = 4102
	cmdGHCompact   = 4103
	cmdGHPosAuto   = 4104
	cmdGHPosLeft   = 4105
	cmdGHPosRight  = 4106
	cmdGHResetPos  = 4107
	cmdGHLockPos   = 4108
	cmdGHHide      = 4109
)

// githubCIStatusColor returns the semantic color for a GitHub Actions CI status:
// emerald for success, coral for failure, amber for in_progress, and muted gray otherwise.
func githubCIStatusColor(ci *github.CIStatus, light bool) rgba {
	if ci == nil {
		if light {
			return rgbaCol(100, 116, 139, 160)
		}
		return rgbaCol(148, 163, 184, 150)
	}
	switch strings.ToLower(strings.TrimSpace(ci.Status)) {
	case "success":
		if light {
			return rgb(16, 185, 129)
		}
		return rgb(52, 211, 153)
	case "failure":
		if light {
			return rgb(225, 29, 72)
		}
		return rgb(244, 63, 94)
	case "in_progress":
		if light {
			return rgb(217, 119, 6)
		}
		return rgb(251, 191, 36)
	default:
		if light {
			return rgbaCol(100, 116, 139, 160)
		}
		return rgbaCol(148, 163, 184, 150)
	}
}

func githubCIStatusLabel(ci *github.CIStatus, tr i18n.Strings) string {
	if ci == nil {
		return "—"
	}
	switch strings.ToLower(strings.TrimSpace(ci.Status)) {
	case "success":
		return tr.GitHubCIPassed
	case "failure":
		return tr.GitHubCIFailed
	case "in_progress":
		return tr.GitHubCIRunning
	default:
		if strings.TrimSpace(ci.Status) != "" {
			return ci.Status
		}
		return "—"
	}
}

// DrawGitBranchIcon draws a crisp, minimalist vector Git branch icon (nodes + stem + branch).
func (c *canvas) DrawGitBranchIcon(x, y, sz float32, col rgba) {
	if sz <= 0 {
		return
	}
	stroke := sz * 0.13
	if stroke < 1.3 {
		stroke = 1.3
	}
	nodeR := sz * 0.15
	if nodeR < 1.7 {
		nodeR = 1.7
	}
	leftX := x + sz*0.26
	rightX := x + sz*0.76
	topY := y + sz*0.22
	botY := y + sz*0.78
	midY := y + sz*0.52

	// Main vertical stem
	c.DrawLine(leftX, topY+nodeR*0.6, leftX, botY-nodeR*0.6, stroke, col)
	// Branch from upper-right node merging into stem
	c.DrawLine(rightX, topY+nodeR*0.6, rightX, midY, stroke, col)
	c.DrawLine(rightX, midY, leftX, botY-nodeR*0.4, stroke, col)

	// Three branch nodes
	c.FillCircle(leftX, topY, nodeR, col)
	c.FillCircle(leftX, botY, nodeR, col)
	c.FillCircle(rightX, topY, nodeR, col)
}

type githubPeer struct {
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

func (p *githubPeer) windowSlot() taskbarWindowSlot {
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

// GitHubWidget renders Vylt's 5th independent taskbar island (GitHub commits, CI status & open PRs),
// visible only when Developer Mode (cfg.DevMode) and cfg.GitHubWidget are both enabled.
type GitHubWidget struct {
	hwnd            uintptr
	hInstance       uintptr
	className       *uint16
	ghMgr           *github.Manager
	cfg             *config.Store
	snap            github.Snapshot
	hasSnap         bool
	onToggleFlyout  func(anchorX, anchorY int32, monH uintptr)
	onMiddleRefresh func()

	scale       float32
	hovered     bool
	tracking    bool
	enabled     bool
	hiddenFS    bool
	autoCompact bool
	pulseOn     bool
	pulseTimer  bool
	monitorH    uintptr
	taskbarHwnd uintptr
	targetIndex int
	isPrimary   bool
	edge        taskbarEdge
	lastSig     string

	peers []*githubPeer

	// Drag state
	taskbarDragState
	curX int32
	curY int32
	curW int32
	curH int32

	// Hover tooltip
	tooltip        *GitHubTooltip
	hoverDwellArmd bool
	hoverAnchorX   int32
	hoverAnchorY   int32
	hoverMonH      uintptr
	hoverScale     float32
}

func (w *GitHubWidget) windowSlot() taskbarWindowSlot {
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

var activeGitHubWidget *GitHubWidget

func githubWidgetEnabledForConfig(cfg config.Config) bool {
	return cfg.DevMode && cfg.GitHubWidget
}

func newGitHubWidget(hInstance uintptr, ghMgr *github.Manager, cfg *config.Store) (*GitHubWidget, error) {
	enabled := false
	if cfg != nil {
		enabled = githubWidgetEnabledForConfig(cfg.Get())
	}
	w := &GitHubWidget{
		hInstance: hInstance,
		ghMgr:     ghMgr,
		cfg:       cfg,
		scale:     1.0,
		enabled:   enabled,
	}
	if ghMgr != nil {
		w.snap = ghMgr.Snapshot()
		w.hasSnap = true
	}
	activeGitHubWidget = w

	className, _ := syscall.UTF16PtrFromString("VyltGitHubWidgetWnd")
	w.className = className
	cursor, _, _ := procLoadCursorW.Call(0, idcHand)

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(githubWidgetWndProc),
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

func (w *GitHubWidget) createMainWindow() error {
	hwnd, err := createTaskbarOverlayWindow(w.className, "Vylt GitHub Bar", 112, 34, w.hInstance)
	if err != nil {
		return err
	}
	w.hwnd = hwnd
	w.taskbarHwnd = 0
	w.lastSig = ""
	w.applyStylingTo(hwnd)
	procSetTimer.Call(w.hwnd, timerGitHubSync, 1500, 0)
	return nil
}

func (w *GitHubWidget) ensureWindow() bool {
	if isWinHandleValid(w.hwnd) {
		return true
	}
	w.hwnd = 0
	w.taskbarHwnd = 0
	w.lastSig = ""
	return w.createMainWindow() == nil
}

func (w *GitHubWidget) applyStylingTo(hwnd uintptr) {
	applyTaskbarWidgetDWMStyling(hwnd, w.cfg)
}

func (w *GitHubWidget) applyStyling() {
	w.applyStylingTo(w.hwnd)
	for _, p := range w.peers {
		w.applyStylingTo(p.hwnd)
	}
}

func (w *GitHubWidget) currentSnapshot() github.Snapshot {
	if w.ghMgr != nil {
		return w.ghMgr.Snapshot()
	}
	if w.hasSnap {
		return w.snap
	}
	return github.Snapshot{}
}

// SetSnapshot updates the cached GitHub snapshot, forwards it to the hover tooltip,
// and redraws the taskbar island immediately.
func (w *GitHubWidget) SetSnapshot(sn github.Snapshot) {
	if w == nil {
		return
	}
	w.snap = sn.Clone()
	w.hasSnap = true
	if w.tooltip != nil {
		w.tooltip.SetSnapshot(sn)
	}
	w.syncPulseTimer(sn)
	w.sync(false)
}

func (w *GitHubWidget) syncPulseTimer(sn github.Snapshot) {
	if w == nil || w.hwnd == 0 {
		return
	}
	wantPulse := w.enabled && sn.Configured && sn.LatestCI != nil &&
		strings.EqualFold(strings.TrimSpace(sn.LatestCI.Status), "in_progress")
	if wantPulse && !w.pulseTimer {
		w.pulseTimer = true
		procSetTimer.Call(w.hwnd, timerGitHubPulse, 700, 0)
	} else if !wantPulse && w.pulseTimer {
		w.pulseTimer = false
		w.pulseOn = false
		procKillTimer.Call(w.hwnd, timerGitHubPulse)
	}
}

// RefreshFromConfig reloads DevMode/GitHubWidget/compact/position preferences from Config and resyncs.
func (w *GitHubWidget) RefreshFromConfig() {
	if w == nil {
		return
	}
	if w.cfg != nil {
		w.enabled = githubWidgetEnabledForConfig(w.cfg.Get())
	}
	w.lastSig = ""
	for _, p := range w.peers {
		p.lastSig = ""
	}
	if !w.enabled {
		w.syncPulseTimer(github.Snapshot{})
		w.HideTooltip()
		if isWinVisible(w.hwnd) {
			procShowWindow.Call(w.hwnd, swHide)
		}
		w.hidePeersFrom(0)
		coordinateTaskbarWidgets("github")
		return
	}
	w.syncPulseTimer(w.currentSnapshot())
	w.SyncAndShow()
	coordinateTaskbarWidgets("github")
}

func (w *GitHubWidget) RefreshTheme() {
	if w == nil {
		return
	}
	w.applyStyling()
	w.lastSig = ""
	for _, p := range w.peers {
		p.lastSig = ""
	}
	if w.tooltip != nil {
		w.tooltip.RefreshTheme()
	}
	if w.enabled {
		w.SyncAndShow()
	}
}

func (w *GitHubWidget) SetEnabled(enabled bool) {
	if w == nil {
		return
	}
	if w.cfg != nil {
		_ = w.cfg.SetGitHubWidget(enabled)
		w.enabled = githubWidgetEnabledForConfig(w.cfg.Get())
	} else {
		w.enabled = enabled
	}
	if !w.enabled {
		w.syncPulseTimer(github.Snapshot{})
		w.HideTooltip()
		if isWinVisible(w.hwnd) {
			procShowWindow.Call(w.hwnd, swHide)
		}
		w.hidePeersFrom(0)
		coordinateTaskbarWidgets("github")
		return
	}
	w.lastSig = ""
	w.syncPulseTimer(w.currentSnapshot())
	w.SyncAndShow()
	coordinateTaskbarWidgets("github")
}

func (w *GitHubWidget) ToggleCompact() {
	if w == nil || w.cfg == nil {
		return
	}
	_ = w.cfg.SetGitHubCompact(!w.cfg.Get().GitHubCompact)
	w.lastSig = ""
	w.SyncAndShow()
	coordinateTaskbarWidgets("github")
}

func (w *GitHubWidget) ResetPosition() {
	if w == nil || w.cfg == nil {
		return
	}
	_ = w.cfg.SetGitHubWidgetX(-1)
	w.lastSig = ""
	w.SyncAndShow()
	coordinateTaskbarWidgets("github")
}

func (w *GitHubWidget) SetPositionPreset(preset string) {
	if w == nil || w.cfg == nil {
		return
	}
	_ = w.cfg.SetGitHubPosPreset(preset)
	w.lastSig = ""
	w.SyncAndShow()
	coordinateTaskbarWidgets("github")
}

func (w *GitHubWidget) isLocked() bool {
	return w.cfg != nil && w.cfg.Get().TaskbarLocked
}

func (w *GitHubWidget) anyDragging() bool {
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

func (w *GitHubWidget) HideTooltip() {
	if w == nil {
		return
	}
	if w.hoverDwellArmd {
		w.hoverDwellArmd = false
		if w.hwnd != 0 {
			procKillTimer.Call(w.hwnd, timerGitHubTooltipDwell)
		}
	}
	if w.tooltip != nil {
		w.tooltip.Hide()
	}
}

func (w *GitHubWidget) ensurePeer(idx int) *githubPeer {
	for len(w.peers) <= idx {
		w.peers = append(w.peers, &githubPeer{scale: 1.0})
	}
	p := w.peers[idx]
	if !isWinHandleValid(p.hwnd) {
		hwnd, _ := createTaskbarOverlayWindow(w.className, "Vylt GitHub Bar", 112, 34, w.hInstance)
		p.hwnd = hwnd
		p.taskbarHwnd = 0
		p.scale = 1.0
		p.lastSig = ""
		w.applyStylingTo(hwnd)
	}
	return p
}

func (w *GitHubWidget) hidePeersFrom(start int) {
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

func (w *GitHubWidget) findPeerByHwnd(hwnd uintptr) *githubPeer {
	for _, p := range w.peers {
		if p.hwnd == hwnd {
			return p
		}
	}
	return nil
}

func (w *GitHubWidget) AnchorForMonitor(monH uintptr) (int32, int32, uintptr, bool) {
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

func (w *GitHubWidget) computeSizeForConfig(sn github.Snapshot, cfg config.Config, target taskbarTarget, s float32) (int32, int32) {
	if s <= 0 {
		s = 1.0
	}
	if !target.isVertical() {
		totalWLog := float32(94.0)
		if cfg.GitHubCompact {
			totalWLog = 64.0
		} else if !sn.Configured {
			totalWLog = 86.0
		} else if sn.OpenPRs > 0 {
			totalWLog = 122.0
		} else {
			totalWLog = 74.0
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

func computeGitHubWidgetXY(target taskbarTarget, width, height int32, scale float32, savedPos int, allowSaved bool) (int32, int32) {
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
			y = bounds.MinX + int32(132*scale)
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
		// Default: sit near the left side alongside Study/Media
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

func (w *GitHubWidget) SyncAndShow() {
	w.sync(true)
}

func (w *GitHubWidget) RefreshUI() {
	w.sync(false)
}

func (w *GitHubWidget) HandleTaskbarCreated() {
	if w == nil {
		return
	}
	w.taskbarHwnd = 0
	w.lastSig = ""
	for _, p := range w.peers {
		p.taskbarHwnd = 0
		p.lastSig = ""
	}
	if w.enabled {
		w.sync(true)
	}
}

func (w *GitHubWidget) EnsureAboveTaskbar() {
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

func githubRenderSignature(sn github.Snapshot, cfg config.Config, light bool, hovered bool, scale float32, vertical bool, draggingVis bool, pulseOn bool, style string) string {
	ciStatus := ""
	if sn.LatestCI != nil {
		ciStatus = sn.LatestCI.Status
	}
	return fmt.Sprintf("%t|%d|%d|%s|%t|%t|%t|%t|%.2f|%t|%t|%t|%s|%s",
		sn.Configured, sn.TodayCommits, sn.OpenPRs, ciStatus, sn.Loading,
		cfg.GitHubCompact, light, hovered, scale, vertical, draggingVis, pulseOn, string(i18n.Current()), style,
	)
}

func (w *GitHubWidget) sync(forceRedraw bool) {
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
	w.syncPulseTimer(sn)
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
	posPreset := cfg.GitHubPosPreset

	layoutGHWindow := func(target taskbarTarget, newScale float32, savedPos int, hasSaved bool) (x, y, width, height int32, effCfg config.Config, autoComp bool) {
		effCfg = cfg
		compactCfg := cfg
		compactCfg.GitHubCompact = true
		var anchor config.WidgetAnchor
		var hasAnchor bool
		if w.cfg != nil {
			anchor, hasAnchor = w.cfg.GitHubAnchorFor(target.Index)
		}
		x, y, width, height, autoComp = resolveTaskbarSlotLayout(
			"github",
			target,
			newScale,
			!cfg.GitHubCompact,
			func() (int32, int32) { return w.computeSizeForConfig(sn, cfg, target, newScale) },
			func() (int32, int32) { return w.computeSizeForConfig(sn, compactCfg, target, newScale) },
			func(sw, sh int32) (int32, int32) { return computeGitHubWidgetXY(target, sw, sh, newScale, -1, false) },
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
	syncTaskbarWindowSlot(
		w.windowSlot(),
		targets[0],
		forceRedraw,
		w.HideTooltip,
		func(t taskbarTarget, newScale float32) (int32, int32, int32, int32, bool) {
			t0SavedX, t0HasSaved := cfg.GitHubWidgetX, cfg.GitHubWidgetX >= 0
			if w.cfg != nil {
				t0SavedX, t0HasSaved = w.cfg.GitHubWidgetXFor(t.Index, t.IsPrimary)
			}
			var x, y, width, height int32
			var autoComp bool
			x, y, width, height, mainEffCfg, autoComp = layoutGHWindow(t, newScale, t0SavedX, t0HasSaved)
			return x, y, width, height, autoComp
		},
		func(wasHiddenFS, geomChanged, wasVisible bool) bool {
			sig := githubRenderSignature(sn, mainEffCfg, light, w.hovered, w.scale, w.edge.isVertical(), w.dragging && w.dragMoved, w.pulseOn, mainStyle)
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
		syncTaskbarWindowSlot(
			p.windowSlot(),
			targets[i],
			forceRedraw,
			nil,
			func(t taskbarTarget, newScale float32) (int32, int32, int32, int32, bool) {
				pSavedX, pHasSaved := -1, false
				if w.cfg != nil {
					pSavedX, pHasSaved = w.cfg.GitHubWidgetXFor(t.Index, t.IsPrimary)
				}
				var px, py, pw, ph int32
				var pAutoComp bool
				px, py, pw, ph, peerEffCfg, pAutoComp = layoutGHWindow(t, newScale, pSavedX, pHasSaved)
				return px, py, pw, ph, pAutoComp
			},
			func(wasHiddenFS, geomChanged, wasVisible bool) bool {
				sig := githubRenderSignature(sn, peerEffCfg, light, p.hovered, p.scale, p.edge.isVertical(), p.dragging && p.dragMoved, w.pulseOn, peerStyle)
				if forceRedraw || wasHiddenFS || geomChanged || !wasVisible || sig != p.lastSig {
					p.lastSig = sig
					return true
				}
				return false
			},
			func() { w.updatePeerSurface(p, sn, peerEffCfg, light, peerStyle) },
		)
	}
	w.hidePeersFrom(len(targets) - 1)
}

func (w *GitHubWidget) updateLayeredSurface(sn github.Snapshot, cfg config.Config, light bool, style string) {
	dragVis := w.dragging && w.dragMoved
	presentLayeredCanvas(w.hwnd, w.curX, w.curY, w.curW, w.curH, func(c *canvas) {
		renderGitHubTaskbarToCanvasStyled(c, sn, cfg, light, w.scale, w.hovered, w.edge.isVertical(), dragVis, w.pulseOn, style)
	})
}

func (w *GitHubWidget) updatePeerSurface(p *githubPeer, sn github.Snapshot, cfg config.Config, light bool, style string) {
	if p == nil {
		return
	}
	dragVis := p.dragging && p.dragMoved
	presentLayeredCanvas(p.hwnd, p.curX, p.curY, p.curW, p.curH, func(c *canvas) {
		renderGitHubTaskbarToCanvasStyled(c, sn, cfg, light, p.scale, p.hovered, p.edge.isVertical(), dragVis, w.pulseOn, style)
	})
}

// renderGitHubTaskbarToCanvas draws the minimalist GitHub taskbar island onto a transparent RGBA canvas.
func renderGitHubTaskbarToCanvas(c *canvas, sn github.Snapshot, cfg config.Config, lightTaskbar bool, s float32, hovered bool, vertical bool) {
	style := resolveTaskbarRenderStyle(cfg.TaskbarStyle, false)
	renderGitHubTaskbarToCanvasStyled(c, sn, cfg, lightTaskbar, s, hovered, vertical, false, false, style)
}

func renderGitHubTaskbarToCanvasStyled(c *canvas, sn github.Snapshot, cfg config.Config, lightTaskbar bool, s float32, hovered bool, vertical bool, draggingVis bool, pulseOn bool, style string) {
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
		muted = rgb(88, 96, 112)
	} else {
		fg = rgb(238, 240, 244)
		muted = rgb(160, 170, 188)
	}

	ciCol := githubCIStatusColor(sn.LatestCI, lightTaskbar)
	isRunningCI := sn.Configured && sn.LatestCI != nil && strings.EqualFold(strings.TrimSpace(sn.LatestCI.Status), "in_progress")
	if isRunningCI && pulseOn {
		ciCol = rgbaCol(ciCol.R, ciCol.G, ciCol.B, 145)
	}

	tbFont := "Segoe UI"
	iconCol := fg
	if !sn.Configured {
		iconCol = muted
	}

	if vertical {
		iconSz := 14 * s
		c.DrawGitBranchIcon((cw-iconSz)/2, 6*s, iconSz, iconCol)
		c.FillCircle(cw/2+iconSz*0.42, 8*s, 2.8*s, ciCol)
		lbl := "GH"
		if sn.Configured {
			lbl = fmt.Sprintf("%dc", sn.TodayCommits)
		}
		c.DrawTextAlphaOpticalY(tbFont, lbl, 2*s, 24*s, cw-4*s, 16*s, 10.2*s, fwSemibold, fg, dtCenter)
		return
	}

	// Left vector Git branch icon + CI status dot
	iconSz := 14.5 * s
	iconX := 10.5 * s
	iconY := (ch - iconSz) / 2
	c.DrawGitBranchIcon(iconX, iconY, iconSz, iconCol)

	dotX := iconX + iconSz + 5.5*s
	dotY := ch / 2
	dotR := 3.1 * s
	if isRunningCI && !pulseOn {
		c.FillCircle(dotX, dotY, dotR+1.6*s, rgbaCol(ciCol.R, ciCol.G, ciCol.B, 56))
	}
	c.FillCircle(dotX, dotY, dotR, ciCol)

	textX := dotX + dotR + 6.0*s
	rightPad := 8.0 * s

	if cfg.GitHubCompact {
		lbl := "GH"
		if sn.Configured {
			lbl = fmt.Sprintf("%dc", sn.TodayCommits)
		}
		c.DrawTextAlphaOpticalY(tbFont, lbl, textX, 0, cw-textX-rightPad, ch, 11.4*s, fwSemibold, fg, dtLeft)
		return
	}

	if !sn.Configured {
		c.DrawTextAlphaOpticalY(tbFont, "GitHub", textX, 0, cw-textX-rightPad, ch, 11.0*s, fwSemibold, fg, dtLeft)
		return
	}

	// Normal configured mode: Today's commits ("4") + optional PR pill ("2 PR")
	commitTxt := fmt.Sprintf("%d", sn.TodayCommits)
	if sn.OpenPRs <= 0 {
		c.DrawTextAlphaOpticalY(tbFont, commitTxt, textX, 0, cw-textX-rightPad, ch, 12.2*s, fwSemibold, fg, dtLeft)
		return
	}

	commitW := c.MeasureUIText(commitTxt, 12.2*s, fwSemibold) + 4*s
	if commitW < 14*s {
		commitW = 14 * s
	}
	c.DrawTextAlphaOpticalY(tbFont, commitTxt, textX, 0, commitW, ch, 12.2*s, fwSemibold, fg, dtLeft)

	prTxt := fmt.Sprintf("%d PR", sn.OpenPRs)
	prX := textX + commitW + 5*s
	prH := 17 * s
	prY := (ch - prH) / 2
	prW := cw - prX - rightPad
	if prW < 34*s {
		prW = 34 * s
	}
	prAccent := rgb(129, 140, 248)
	if lightTaskbar {
		prAccent = rgb(99, 102, 241)
	}
	c.FillRoundedRect(prX, prY, prW, prH, prH/2, rgbaCol(prAccent.R, prAccent.G, prAccent.B, 30))
	c.DrawTextAlphaOpticalY(tbFont, prTxt, prX, prY, prW, prH, 8.4*s, fwBold, prAccent, dtCenter)
}

func (w *GitHubWidget) showContextMenu(hwnd uintptr) {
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
	tr := i18n.T()

	appendTo(menu, mfString, cmdGHOpenPanel, tr.MenuOpenPanel)
	appendTo(menu, mfString, cmdGHRefresh, tr.GitHubRefreshNow)
	appendTo(menu, mfSeparator, 0, "")
	appendTo(menu, chk(c.GitHubCompact), cmdGHCompact, tr.UltraCompactMode)
	appendTo(menu, mfSeparator, 0, "")

	if posMenu, _, _ := procCreatePopupMenu.Call(); posMenu != 0 {
		defer procDestroyMenu.Call(posMenu)
		hasCustom := w.cfg != nil && w.cfg.HasCustomGitHubPos()
		appendTo(posMenu, chk(c.GitHubPosPreset == "" && !hasCustom), cmdGHPosAuto, tr.MenuPosAuto)
		appendTo(posMenu, chk(c.GitHubPosPreset == "left"), cmdGHPosLeft, tr.MenuPosLeft)
		appendTo(posMenu, chk(c.GitHubPosPreset == "right"), cmdGHPosRight, tr.MenuPosRight)
		appendTo(posMenu, mfSeparator, 0, "")
		appendTo(posMenu, mfString, cmdGHResetPos, tr.GitHubResetPos)
		appendTo(menu, mfPopup|mfString, posMenu, tr.MenuSubPosition)
	}
	appendTo(menu, chk(c.TaskbarLocked), cmdGHLockPos, tr.MenuLockBarPos)
	appendTo(menu, mfSeparator, 0, "")
	appendTo(menu, mfString, cmdGHHide, tr.HideFromTaskbar)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRightButton|tpmBottomAlign|tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	procPostMessageW.Call(hwnd, wmNull, 0, 0)

	switch cmd {
	case cmdGHOpenPanel:
		if w.onToggleFlyout != nil {
			peer := w.findPeerByHwnd(hwnd)
			if peer != nil {
				ax, ay := widgetAnchorPoint(peer.curX, peer.curY, peer.curW, peer.curH, peer.edge)
				w.onToggleFlyout(ax, ay, peer.monitorH)
			} else {
				ax, ay := widgetAnchorPoint(w.curX, w.curY, w.curW, w.curH, w.edge)
				w.onToggleFlyout(ax, ay, w.monitorH)
			}
		}
	case cmdGHRefresh:
		if w.onMiddleRefresh != nil {
			w.onMiddleRefresh()
		} else if w.ghMgr != nil {
			w.ghMgr.RefreshNow()
		}
	case cmdGHCompact:
		w.ToggleCompact()
	case cmdGHPosAuto:
		w.SetPositionPreset("")
	case cmdGHPosLeft:
		w.SetPositionPreset("left")
	case cmdGHPosRight:
		w.SetPositionPreset("right")
	case cmdGHResetPos:
		w.ResetPosition()
	case cmdGHLockPos:
		if w.cfg != nil {
			_ = w.cfg.SetTaskbarLocked(!c.TaskbarLocked)
		}
	case cmdGHHide:
		w.SetEnabled(false)
	}
}

func githubWidgetWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	w := activeGitHubWidget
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
			w.pulseTimer = false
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
		if wParam == timerGitHubSync && hwnd == w.hwnd {
			if !w.anyDragging() {
				w.sync(false)
			}
			return 0
		}
		if wParam == timerGitHubPulse && hwnd == w.hwnd {
			if w.enabled && !w.anyDragging() {
				w.pulseOn = !w.pulseOn
				w.sync(false)
			}
			return 0
		}
		if wParam == timerGitHubTooltipDwell && hwnd == w.hwnd {
			procKillTimer.Call(w.hwnd, timerGitHubTooltipDwell)
			w.hoverDwellArmd = false
			if w.tooltip != nil && !w.anyDragging() && (w.hovered || peerHoveredGitHub(w)) {
				if activeGitHubFlyout == nil || !activeGitHubFlyout.IsVisible() {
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
			saveX = w.cfg.SetGitHubWidgetXFor
			saveAnchor = w.cfg.SetGitHubAnchorFor
		}
		if peer != nil {
			if peer.endDrag("github", peer.targetIndex, peer.isPrimary, peer.taskbarHwnd, peer.curX, peer.curY, peer.curW, peer.curH, peer.edge, peer.scale, saveX, saveAnchor, func() {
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
		if w.endDrag("github", w.targetIndex, w.isPrimary, w.taskbarHwnd, w.curX, w.curY, w.curW, w.curH, w.edge, w.scale, saveX, saveAnchor, func() {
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
		if w.onMiddleRefresh != nil {
			w.onMiddleRefresh()
		} else if w.ghMgr != nil {
			w.ghMgr.RefreshNow()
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

func peerHoveredGitHub(w *GitHubWidget) bool {
	for _, p := range w.peers {
		if p.hovered {
			return true
		}
	}
	return false
}

func (w *GitHubWidget) armTooltip(winX, winY, winW, winH int32, edge taskbarEdge, monH uintptr, scale float32) {
	if w.tooltip == nil {
		return
	}
	if activeGitHubFlyout != nil && activeGitHubFlyout.IsVisible() {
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
	procSetTimer.Call(w.hwnd, timerGitHubTooltipDwell, 280, 0)
}

func (w *GitHubWidget) handleMainDragMove() {
	if _, justStarted := w.stepDrag("github", w.hwnd, w.taskbarHwnd, &w.curX, &w.curY, w.curW, w.curH, w.edge, w.scale, w.isLocked()); justStarted {
		effCfg := config.Default()
		if w.cfg != nil {
			effCfg = w.cfg.Get()
		}
		if w.autoCompact {
			effCfg.GitHubCompact = true
		}
		w.updateLayeredSurface(w.currentSnapshot(), effCfg, isEffectiveTaskbarLightTheme(w.cfg), effectiveTaskbarRenderStyle(w.cfg, w.taskbarHwnd))
	}
}

func (w *GitHubWidget) handlePeerDragMove(p *githubPeer) {
	if _, justStarted := p.stepDrag("github", p.hwnd, p.taskbarHwnd, &p.curX, &p.curY, p.curW, p.curH, p.edge, p.scale, w.isLocked()); justStarted {
		effCfg := config.Default()
		if w.cfg != nil {
			effCfg = w.cfg.Get()
		}
		if p.autoCompact {
			effCfg.GitHubCompact = true
		}
		w.updatePeerSurface(p, w.currentSnapshot(), effCfg, isEffectiveTaskbarLightTheme(w.cfg), effectiveTaskbarRenderStyle(w.cfg, p.taskbarHwnd))
	}
}
