//go:build windows

package ui

import (
	"fmt"
	"image"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/battery"
	"vylt/internal/brand"
	"vylt/internal/config"
	"vylt/internal/i18n"
	"vylt/internal/media"
)

const (
	mediaFlyoutWidthLog  float32 = 364
	mediaFlyoutHeightLog float32 = 414
	timerMediaFlyoutTick         = 30
	timerMediaFlyoutAnim         = 31

	mediaPanelClosed  = 0
	mediaPanelOutputs = 1
	mediaPanelMixer   = 2
	mediaPanelInputs  = 3

	mediaOutRowHLog       float32 = 34
	mediaOutHiddenRowHLog float32 = 26
	mediaOutMaxVisRows            = 5
	mediaInMaxVisRows             = 4
	mediaMicVolHeaderHLog float32 = 48
	mediaMixerRowHLog     float32 = 44
	mediaMixerMaxVisRows          = 4

	wmCaptureChanged = 0x0215
)

// MediaFlyout renders Vylt's dedicated Nordic Bento multimedia panel (364px) anchored cleanly
// above the independent taskbar MediaWidget, with session switcher, interactive seekbar,
// transport controls, system volume slider, expandable output dropdown, per-app volume mixer,
// and live Vylt battery badge.
type MediaFlyout struct {
	hwnd           uintptr
	hInstance      uintptr
	mediaMgr       *media.Manager
	battMgr        *battery.Manager
	cfg            *config.Store
	onOpenBattery  func(monH uintptr)
	onOpenSettings func()
	onHide         func()

	scale             float32
	hitAreas          []hitArea
	hoverID           string
	pressedID         string
	tracking          bool
	lastHideTime      time.Time
	anchorX           int32
	anchorY           int32
	anchorMonH        uintptr
	lastWinH          int32
	seekRect          rectF
	seekPreviewActive bool
	seekPreviewFrac   float32
	seekHoverActive   bool
	seekHoverFrac     float32
	seekHoverX        float32
	volRect           rectF
	micVolRect        rectF
	dragTarget     string // "", "seek", "vol", "micvol", "appvol"
	dragAppKey     string
	dragAppRect    rectF
	lastDragVal    float32
	backbuf        *canvas
	eqTick         int
	hoverStartTick int
	vinylSubTick   int
	vinyl          vinylState
	sessionIDs     []string
	outputIDs      []string
	inputIDs       []string
	appKeys        []string
	appVolRects    []rectF

	// Expandable section inside Audio Output card: Outputs Dropdown or Per-App Volume Mixer
	panelMode         int
	showHiddenOutputs bool
	listScrollY       float32
	maxListScroll float32
	listViewport  rectF
	lastMouseX    float32
	lastMouseY    float32

	// Smooth Windows 11 slide + fade open animation (~120ms, cubic ease-out)
	animActive  bool
	animStart   time.Time
	animTargetX int32
	animTargetY int32
	animSlidePx int32
}

var activeMediaFlyout *MediaFlyout

func newMediaFlyout(hInstance uintptr, mediaMgr *media.Manager, battMgr *battery.Manager, cfg *config.Store) (*MediaFlyout, error) {
	f := &MediaFlyout{
		hInstance: hInstance,
		mediaMgr:  mediaMgr,
		battMgr:   battMgr,
		cfg:       cfg,
		scale:     1.0,
	}
	activeMediaFlyout = f

	className, _ := syscall.UTF16PtrFromString("VyltMediaFlyoutWnd")
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(mediaFlyoutWndProc),
		HInstance:     hInstance,
		HCursor:       cursor,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title, _ := syscall.UTF16PtrFromString("Vylt Media")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, uintptr(int32(mediaFlyoutWidthLog)), uintptr(int32(mediaFlyoutHeightLog)),
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW media flyout failed: %w", err)
	}
	f.hwnd = hwnd
	f.applyDWMStyling()
	return f, nil
}

func (f *MediaFlyout) applyDWMStyling() {
	if f == nil || f.hwnd == 0 {
		return
	}
	pal := flyoutPaletteForTheme(effectiveThemePref(f.cfg), isEffectiveAppsLightTheme(f.cfg), false)
	dark := pal.dwmDark
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)

	round := int32(dwmwcpRound)
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&round)), 4)

	bdrCol := uint32(dwmwaColorDefault)
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&bdrCol)), 4)
}

func (f *MediaFlyout) isVinylMode() bool {
	return f != nil && f.cfg != nil && f.cfg.Get().MediaVinylMode
}

func (f *MediaFlyout) syncTickTimer() {
	if f == nil || f.hwnd == 0 {
		return
	}
	vis := f.IsVisible()
	if f.mediaMgr != nil {
		f.mediaMgr.SetMicMeterActive(vis && f.panelMode == mediaPanelInputs)
	}
	if !vis {
		return
	}
	tickMs := uintptr(125)
	if !systemAnimationsEnabled() {
		tickMs = 500
		if f.panelMode == mediaPanelInputs {
			tickMs = 120
		}
	} else if f.isVinylMode() {
		tickMs = 40
	} else if f.panelMode == mediaPanelInputs {
		tickMs = 55
	}
	procSetTimer.Call(f.hwnd, timerMediaFlyoutTick, tickMs, 0)
}

func (f *MediaFlyout) RefreshTheme() {
	if f == nil {
		return
	}
	f.applyDWMStyling()
	if f.IsVisible() {
		f.syncTickTimer()
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *MediaFlyout) IsVisible() bool {
	if f == nil || f.hwnd == 0 {
		return false
	}
	r, _, _ := procIsWindowVisible.Call(f.hwnd)
	return r != 0
}

func (f *MediaFlyout) releaseBackbuf() {
	if f.backbuf != nil {
		f.backbuf.Close()
		f.backbuf = nil
	}
}

func (f *MediaFlyout) Hide() {
	if f == nil {
		return
	}
	f.stopOpenAnimation()
	if !f.IsVisible() {
		f.releaseBackbuf()
		return
	}
	procKillTimer.Call(f.hwnd, timerMediaFlyoutTick)
	if f.mediaMgr != nil {
		f.mediaMgr.SetMicMeterActive(false)
	}
	procShowWindow.Call(f.hwnd, swHide)
	f.lastHideTime = time.Now()
	f.hoverID = ""
	f.pressedID = ""
	f.dragTarget = ""
	f.dragAppKey = ""
	f.lastDragVal = -1
	f.seekPreviewActive = false
	f.seekHoverActive = false
	f.releaseBackbuf()
	if f.onHide != nil {
		f.onHide()
	}
}

func (f *MediaFlyout) startOpenAnimation(targetX, targetY, w, h int32) {
	if activeMediaWidget != nil {
		activeMediaWidget.HideTooltip()
	}
	f.stopOpenAnimation()

	slidePx := int32(14 * f.scale)
	if slidePx < 10 {
		slidePx = 10
	}
	f.animActive = true
	f.animStart = time.Now()
	f.animTargetX = targetX
	f.animTargetY = targetY
	f.animSlidePx = slidePx

	exStyle, _, _ := procGetWindowLongPtrW.Call(f.hwnd, gwlExStyleIdx)
	if exStyle&wsExLayered == 0 {
		procSetWindowLongPtrW.Call(f.hwnd, gwlExStyleIdx, exStyle|wsExLayered)
	}
	procSetLayeredWindowAttributes.Call(f.hwnd, 0, 0, lwaAlpha)
	procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(targetX), uintptr(targetY+slidePx), uintptr(w), uintptr(h), swpNoActivate)

	procShowWindow.Call(f.hwnd, swShow)
	procSetForegroundWindow.Call(f.hwnd)
	procInvalidateRect.Call(f.hwnd, 0, 0)
	procUpdateWindow.Call(f.hwnd)

	procSetTimer.Call(f.hwnd, timerMediaFlyoutAnim, 15, 0)
}

func (f *MediaFlyout) stepOpenAnimation() {
	if !f.animActive {
		procKillTimer.Call(f.hwnd, timerMediaFlyoutAnim)
		return
	}
	elapsed := time.Since(f.animStart)
	p := float64(elapsed) / float64(flyoutAnimDuration)
	if p >= 1.0 {
		f.finishOpenAnimation()
		return
	}
	if p < 0 {
		p = 0
	}
	inv := 1.0 - p
	ease := 1.0 - inv*inv*inv
	alpha := uint8(ease * 255.0)
	if alpha < 12 {
		alpha = 12
	}
	curY := f.animTargetY + int32(float64(f.animSlidePx)*(1.0-ease))
	procSetLayeredWindowAttributes.Call(f.hwnd, 0, uintptr(alpha), lwaAlpha)
	procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(f.animTargetX), uintptr(curY), 0, 0, swpNoSize|swpNoActivate)
}

func (f *MediaFlyout) finishOpenAnimation() {
	f.animActive = false
	procKillTimer.Call(f.hwnd, timerMediaFlyoutAnim)
	procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(f.animTargetX), uintptr(f.animTargetY), 0, 0, swpNoSize|swpNoActivate)
	procSetLayeredWindowAttributes.Call(f.hwnd, 0, 255, lwaAlpha)
	exStyle, _, _ := procGetWindowLongPtrW.Call(f.hwnd, gwlExStyleIdx)
	if exStyle&wsExLayered != 0 {
		procSetWindowLongPtrW.Call(f.hwnd, gwlExStyleIdx, exStyle&^wsExLayered)
	}
	procInvalidateRect.Call(f.hwnd, 0, 0)
}

func (f *MediaFlyout) stopOpenAnimation() {
	if f.animActive {
		f.animActive = false
		procKillTimer.Call(f.hwnd, timerMediaFlyoutAnim)
		exStyle, _, _ := procGetWindowLongPtrW.Call(f.hwnd, gwlExStyleIdx)
		if exStyle&wsExLayered != 0 {
			procSetWindowLongPtrW.Call(f.hwnd, gwlExStyleIdx, exStyle&^wsExLayered)
		}
	}
}

func (f *MediaFlyout) ToggleAt(anchorX, anchorY int32, monH uintptr) {
	if f == nil {
		return
	}
	if f.IsVisible() {
		f.Hide()
		return
	}
	if time.Since(f.lastHideTime) < 220*time.Millisecond {
		return
	}
	f.ShowAt(anchorX, anchorY, monH)
}

func (f *MediaFlyout) computeWindowBounds(sn media.Snapshot) (x, y, w, h int32) {
	s := f.scale
	if s <= 0 {
		s = 1.0
	}
	hLog := f.desiredHeight(sn)
	w = int32(mediaFlyoutWidthLog * s)
	h = int32(hLog * s)
	gap := int32(10 * s)

	var wa rect
	gotWA := false
	if f.anchorMonH != 0 {
		var mi monitorInfo
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		if ok, _, _ := procGetMonitorInfoW.Call(f.anchorMonH, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			wa = mi.RcWork
			gotWA = true
		}
	}
	if !gotWA {
		procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	}

	margin := int32(12 * s)
	edge := inferAnchorEdge(wa, f.anchorX, f.anchorY)
	x, y = computeAnchoredPopupPos(wa, w, h, f.anchorX, f.anchorY, edge, gap, margin)
	return x, y, w, h
}

func (f *MediaFlyout) resizeInPlace(sn media.Snapshot) {
	if f == nil || f.hwnd == 0 || !f.IsVisible() {
		return
	}
	x, y, w, h := f.computeWindowBounds(sn)
	if h == f.lastWinH {
		return
	}
	f.lastWinH = h
	f.stopOpenAnimation()
	procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoActivate)
}

func (f *MediaFlyout) ShowAt(anchorX, anchorY int32, monH uintptr) {
	if f == nil || f.hwnd == 0 {
		return
	}
	f.anchorX = anchorX
	f.anchorY = anchorY
	f.anchorMonH = monH
	f.panelMode = mediaPanelClosed
	f.showHiddenOutputs = false
	f.seekHoverActive = false
	f.listScrollY = 0
	f.maxListScroll = 0
	f.applyDWMStyling()

	// Determine DPI scale from monitor / window
	s := dpiScaleForHwnd(f.hwnd)
	if s <= 0 {
		s = 1.0
	}
	f.scale = s

	var sn media.Snapshot
	if f.mediaMgr != nil {
		sn = f.mediaMgr.Snapshot()
	}
	x, y, w, h := f.computeWindowBounds(sn)
	f.lastWinH = h

	f.startOpenAnimation(x, y, w, h)
	playing := sn.HasMedia() && sn.Active != nil && sn.Active.Status == media.StatusPlaying
	if activeMediaWidget != nil {
		f.vinyl.angleRad = activeMediaWidget.vinyl.angleRad
	}
	if playing {
		f.vinyl.velocity = vinylTargetRadPerSec
		f.vinyl.armPos = 1.0
	} else {
		f.vinyl.velocity = 0
		f.vinyl.armPos = 0.0
	}
	f.vinyl.lastTick = time.Now()
	f.syncTickTimer()
}

func (f *MediaFlyout) RefreshUI() {
	if f != nil && f.IsVisible() {
		if f.panelMode != mediaPanelClosed && f.mediaMgr != nil {
			f.resizeInPlace(f.mediaMgr.Snapshot())
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *MediaFlyout) outputFilterMaps() (favs, hidden map[string]bool) {
	if f == nil || f.cfg == nil {
		return nil, nil
	}
	c := f.cfg.Get()
	return c.MediaFavoriteOutputs, c.MediaHiddenOutputs
}

// sortedVisibleOutputs returns outputs sorted with Default first, then Favorites,
// then visible outputs, and optionally hidden outputs when f.showHiddenOutputs is true.
func (f *MediaFlyout) sortedVisibleOutputs(sn media.Snapshot) (visible []media.AudioOutput, visibleCount int, hiddenCount int) {
	favs, hidden := f.outputFilterMaps()
	out := make([]media.AudioOutput, 0, len(sn.Outputs))
	for _, o := range sn.Outputs {
		isHid := hidden[o.ID] && !o.IsDefault
		if isHid {
			hiddenCount++
			if !f.showHiddenOutputs {
				continue
			}
		} else {
			visibleCount++
		}
		out = append(out, o)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsDefault != out[j].IsDefault {
			return out[i].IsDefault
		}
		hi := hidden[out[i].ID] && !out[i].IsDefault
		hj := hidden[out[j].ID] && !out[j].IsDefault
		if hi != hj {
			return !hi
		}
		fi := favs[out[i].ID]
		fj := favs[out[j].ID]
		if fi != fj {
			return fi
		}
		return strings.ToLower(out[i].ShortName) < strings.ToLower(out[j].ShortName)
	})
	return out, visibleCount, hiddenCount
}

func (f *MediaFlyout) expandedSectionHeightLog(sn media.Snapshot) (listVisH float32, totalContentH float32) {
	switch f.panelMode {
	case mediaPanelOutputs:
		outs, _, hiddenCount := f.sortedVisibleOutputs(sn)
		n := len(outs)
		extraH := float32(0)
		if hiddenCount > 0 {
			extraH = mediaOutHiddenRowHLog
		}
		if n <= 0 {
			return 36 + extraH, 36
		}
		totalContentH = float32(n) * mediaOutRowHLog
		visRows := n
		if visRows > mediaOutMaxVisRows {
			visRows = mediaOutMaxVisRows
		}
		return float32(visRows)*mediaOutRowHLog + extraH, totalContentH
	case mediaPanelInputs:
		n := len(sn.Inputs)
		if n <= 0 {
			return 36, 36
		}
		totalContentH = float32(n) * mediaOutRowHLog
		visRows := n
		if visRows > mediaInMaxVisRows {
			visRows = mediaInMaxVisRows
		}
		return mediaMicVolHeaderHLog + float32(visRows)*mediaOutRowHLog, totalContentH
	case mediaPanelMixer:
		n := len(sn.AppSessions)
		if n <= 0 {
			return 42, 42
		}
		totalContentH = float32(n) * mediaMixerRowHLog
		visRows := n
		if visRows > mediaMixerMaxVisRows {
			visRows = mediaMixerMaxVisRows
		}
		return float32(visRows) * mediaMixerRowHLog, totalContentH
	default:
		return 0, 0
	}
}

func (f *MediaFlyout) desiredHeight(sn media.Snapshot) float32 {
	// Header(46) + BodyPadTop(4) + Hero(186) + Gap(12) + OutputCard(116 + optional expanded drawer) + BodyPadBot(14) + Footer(38)
	outH := float32(116)
	if f.panelMode != mediaPanelClosed {
		visH, _ := f.expandedSectionHeightLog(sn)
		outH += 10 + visH + 8
	}
	return 46 + 4 + 186 + 12 + outH + 14 + 38
}

// renderToCanvas draws Vylt's Nordic Bento Media Flyout (Dark, Light, or active Game Theme).
func (f *MediaFlyout) renderToCanvas(c *canvas, sn media.Snapshot, devices []battery.DeviceBattery, lightTheme bool) {
	s := f.scale
	if s <= 0 {
		s = 1.0
	}
	w := float32(c.w)
	h := float32(c.h)
	f.hitAreas = f.hitAreas[:0]
	f.sessionIDs = f.sessionIDs[:0]
	f.outputIDs = f.outputIDs[:0]
	f.inputIDs = f.inputIDs[:0]
	f.appKeys = f.appKeys[:0]
	f.appVolRects = f.appVolRects[:0]
	f.micVolRect = rectF{}
	f.listViewport = rectF{}
	f.maxListScroll = 0

	pal := flyoutPaletteForTheme(effectiveThemePref(f.cfg), lightTheme, false)
	tr := i18n.T()

	hasActive := sn.HasMedia() && sn.Active != nil
	playing := hasActive && sn.Active.Status == media.StatusPlaying
	now := time.Now()

	heroAccent := pal.accent
	heroOnAccent := pal.onAccent
	hasAlbumGlow := false
	var rawAlbumCol rgba
	if hasActive && sn.Active.Thumb != nil {
		if col, ok := ExtractAlbumAccentCached(sn.Active.ThumbKey, sn.Active.Thumb); ok {
			rawAlbumCol = col
			heroAccent, heroOnAccent = tuneAlbumAccent(col, false)
			hasAlbumGlow = true
		}
	}
	_ = heroOnAccent

	if hasAlbumGlow {
		secGlow := pal.auroraCol1
		c.FillAmbientBackdrop(pal, &heroAccent, &secGlow)
	} else {
		c.FillAmbientBackdrop(pal, nil, nil)
	}

	padX := 14 * s
	cardW := w - padX*2
	headerH := 46 * s
	footerH := 38 * s
	footY := h - footerH

	// === 1. HEADER (46px): Reactive animated Bento-Bot + Multimídia | Session chips + Settings ===
	logoSz := 20 * s
	mediaMascotR := rectF{X: padX - 2*s, Y: (headerH-logoSz)/2 - 3*s, W: logoSz + 6*s, H: logoSz + 6*s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "mascot:media", R: mediaMascotR})
	mediaMood := brand.MoodDefault
	if f.hoverID == "mascot:media" {
		mediaMood = brand.MoodHover
	} else if !sn.HasMedia() || sn.Active == nil {
		mediaMood = brand.MoodSearching
	} else if sn.Active.Status == media.StatusPlaying {
		mediaMood = brand.MoodMedia
	}
	mediaFrame := uint8(0)
	if !systemAnimationsEnabled() {
		if mediaMood == brand.MoodHover {
			mediaFrame = 5 // calm settled smile without hop
		}
	} else if mediaMood == brand.MoodHover {
		elapsed := f.eqTick - f.hoverStartTick
		if elapsed < 0 {
			elapsed = 0
		}
		mediaFrame = brand.HoverAnimFrame(uint32(elapsed))
	} else if n := int(brand.AnimFrameCount(mediaMood)); n > 1 {
		mediaFrame = uint8(f.eqTick % n)
	}
	c.DrawBentoBotFrame(padX+1*s, (headerH-logoSz)/2, logoSz, mediaMood, mediaFrame)
	c.DrawUIText(tr.MediaTitle, padX+logoSz+8*s, 0, 108*s, headerH, 13.5*s, fwBold, pal.fg, dtLeft)

	// Settings gear button (rightmost)
	cfgSz := 28 * s
	cfgR := rectF{X: w - padX - cfgSz, Y: (headerH - cfgSz) / 2, W: cfgSz, H: cfgSz}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "media:settings", R: cfgR})
	cfgBg := pal.subtleBtnBg
	cfgCol := pal.chipFg
	if pal.light {
		cfgBg = pal.cardBg
		cfgCol = pal.muted
	}
	if f.hoverID == "media:settings" {
		cfgBg = pal.hoverBg
		cfgCol = pal.fg
	}
	c.FillRoundedRect(cfgR.X, cfgR.Y, cfgR.W, cfgR.H, pal.btnRadius*s, cfgBg)
	c.StrokeRoundedRect(cfgR.X, cfgR.Y, cfgR.W, cfgR.H, pal.btnRadius*s, pal.borderWidth*s, pal.cardBorder)
	c.DrawGearIcon(cfgR.X+cfgR.W/2, cfgR.Y+cfgR.H/2, 6.0*s, cfgCol)

	// Session switcher pills (up to 2 sessions — Estilo A white active pill + app logo + translucent idle pill)
	chipRight := cfgR.X - 6*s
	maxChips := len(sn.Sessions)
	if maxChips > 2 {
		maxChips = 2
	}
	for i := maxChips - 1; i >= 0; i-- {
		sess := sn.Sessions[i]
		iconKey, lbl := ResolveMediaAppBadge(sess)
		if len([]rune(lbl)) > 10 {
			lbl = string([]rune(lbl)[:9]) + "…"
		}
		icSz := 13.5 * s
		padL := 5.5 * s
		icGap := 4.5 * s
		padR := 8.5 * s
		txtW := c.MeasureUIText(lbl, 10.2*s, fwBold)
		cw := padL + icSz + icGap + txtW + padR
		if cw < 58*s {
			cw = 58 * s
		}
		if cw > 104*s {
			cw = 104 * s
		}
		ch := 23 * s
		cr := rectF{X: chipRight - cw, Y: (headerH - ch) / 2, W: cw, H: ch}
		if cr.X < padX+112*s {
			break
		}
		idx := len(f.sessionIDs)
		f.sessionIDs = append(f.sessionIDs, sess.ID)
		id := fmt.Sprintf("media:sess:%d", idx)
		f.hitAreas = append(f.hitAreas, hitArea{ID: id, R: cr})

		isActive := sn.Active != nil && sn.Active.ID == sess.ID
		icX := cr.X + padL
		icY := cr.Y + (cr.H-icSz)/2
		txtX := icX + icSz + icGap
		txtAvail := cr.X + cr.W - padR - txtX
		if isActive {
			c.FillRoundedRect(cr.X, cr.Y, cr.W, cr.H, ch/2, pal.pillActiveBg)
			c.DrawMediaAppLogo(iconKey, icX, icY, icSz, pal.accent)
			c.DrawUIText(lbl, txtX, cr.Y, txtAvail, cr.H, 10.2*s, fwBold, pal.pillActiveFg, dtLeft)
		} else {
			bg := pal.pillIdleBg
			if f.hoverID == id {
				bg = pal.hoverBg
			}
			c.FillRoundedRect(cr.X, cr.Y, cr.W, cr.H, ch/2, bg)
			c.StrokeRoundedRect(cr.X, cr.Y, cr.W, cr.H, ch/2, 0.9*s, pal.pillIdleBdr)
			c.DrawMediaAppLogo(iconKey, icX, icY, icSz, pal.accent)
			c.DrawUIText(lbl, txtX, cr.Y, txtAvail, cr.H, 10.2*s, fwMedium, pal.pillIdleFg, dtLeft)
		}
		chipRight = cr.X - 5*s
	}

	// === 2. HERO NOW PLAYING CARD (186px) WITH ALBUM-ART ADAPTIVE GLOW ===
	curY := headerH + 4*s
	heroH := 186 * s

	hPad := 15 * s
	covSz := 62 * s
	covX := padX + hPad
	covY := curY + 15*s

	heroSheen := rgbaCol(0, 0, 0, 0)
	c.FillElevatedCard(padX, curY, cardW, heroH, pal.heroRadius*s, pal.heroBg, pal.heroBgBottom, pal.heroBorder, heroSheen, pal.heroBorderWidth*s)
	if hasAlbumGlow {
		_ = rawAlbumCol
		c.FillRoundedRectAmbientGlow(
			padX, curY, cardW, heroH, pal.heroRadius*s,
			covX+covSz*0.55, covY+covSz*0.55, cardW*0.70,
			heroAccent, 0.16,
		)
	}

	vinylMode := f.isVinylMode()
	if vinylMode {
		vcx := covX + covSz/2
		vcy := covY + covSz/2
		if hasAlbumGlow {
			c.FillCircle(vcx, vcy, covSz/2+2.5*s, rgbaCol(heroAccent.R, heroAccent.G, heroAccent.B, 38))
		}
		var heroProg float32
		if hasActive {
			if f.seekPreviewActive && sn.Active.Duration > 0 {
				heroProg = f.seekPreviewFrac
			} else {
				heroProg = sn.Active.Progress(now)
			}
		}
		var thumb *image.NRGBA
		if hasActive {
			thumb = sn.Active.Thumb
		}
		c.DrawCircularProgressRing(vcx, vcy, covSz/2-0.5*s, 2.2*s, heroProg, pal.heroTrack, heroAccent)
		c.DrawVinylAlbumArt(thumb, vcx, vcy, covSz/2-3.2*s, f.vinyl.angleRad, heroAccent, false)
		c.DrawVinylTonearm(vcx, vcy, covSz/2-3.2*s, f.vinyl.armPos, s, heroAccent, false)
	} else if hasActive && sn.Active.Thumb != nil {
		if hasAlbumGlow {
			// Soft colored halo behind album cover
			c.FillRoundedRect(covX-2*s, covY-2*s, covSz+4*s, covSz+4*s, 13*s, rgbaCol(heroAccent.R, heroAccent.G, heroAccent.B, 42))
		}
		c.DrawRoundedNRGBA(sn.Active.Thumb, covX, covY, covSz, covSz, 11*s)
	} else if !hasActive {
		// Empty State: Bento-Bot waiting curiously for audio playback (winks & hops on hover!)
		f.hitAreas = append(f.hitAreas, hitArea{ID: "mascot:mediaempty", R: rectF{X: covX, Y: covY, W: covSz, H: covSz}})
		emptyHovered := f.hoverID == "mascot:mediaempty"
		emptyBg := rgb(13, 18, 28)
		emptyBdr := rgbaCol(129, 140, 248, 86)
		if emptyHovered {
			emptyBdr = rgbaCol(52, 211, 153, 140)
		}
		if pal.light {
			emptyBg = rgb(238, 242, 248)
			emptyBdr = rgbaCol(99, 102, 241, 78)
			if emptyHovered {
				emptyBdr = rgbaCol(16, 185, 129, 130)
			}
		}
		c.FillRoundedRect(covX, covY, covSz, covSz, 11*s, emptyBg)
		c.StrokeRoundedRect(covX, covY, covSz, covSz, 11*s, 1*s, emptyBdr)
		botSz := 42 * s
		emptyMood := brand.MoodSearching
		if emptyHovered {
			emptyMood = brand.MoodHover
		}
		var emptyFrame uint8
		if !systemAnimationsEnabled() {
			if emptyHovered {
				emptyFrame = 5
			}
		} else if emptyHovered {
			elapsed := f.eqTick - f.hoverStartTick
			if elapsed < 0 {
				elapsed = 0
			}
			emptyFrame = brand.HoverAnimFrame(uint32(elapsed))
		} else {
			emptyFrame = uint8(f.eqTick % int(brand.AnimFrameCount(emptyMood)))
		}
		c.DrawBentoBotFrame(covX+(covSz-botSz)/2, covY+(covSz-botSz)/2, botSz, emptyMood, emptyFrame)
	} else {
		c.DrawFallbackAlbumArt(covX, covY, covSz, 11*s, heroAccent)
	}
	if hasActive {
		f.hitAreas = append(f.hitAreas, hitArea{ID: "media:focus", R: rectF{X: covX, Y: covY, W: covSz, H: covSz}})
		if f.hoverID == "media:focus" || f.pressedID == "media:focus" {
			ringAlpha := uint8(170)
			if f.pressedID == "media:focus" {
				ringAlpha = 230
			}
			if vinylMode {
				c.StrokeCircle(covX+covSz/2, covY+covSz/2, covSz/2+1.2*s, 1.6*s, rgbaCol(heroAccent.R, heroAccent.G, heroAccent.B, ringAlpha))
			} else {
				c.StrokeRoundedRect(covX-1*s, covY-1*s, covSz+2*s, covSz+2*s, 12*s, 1.6*s, rgbaCol(heroAccent.R, heroAccent.G, heroAccent.B, ringAlpha))
			}
		}
	}

	// Status pill + Title + Artist/Album
	metaX := covX + covSz + 13*s
	metaW := padX + cardW - hPad - metaX
	if hasActive {
		f.hitAreas = append(f.hitAreas, hitArea{ID: "media:focus", R: rectF{X: metaX, Y: covY + 21*s, W: metaW, H: 40 * s}})
	}

	statusTxt := tr.MediaPaused
	statusCol := pal.heroMuted
	if playing {
		statusTxt = tr.MediaNowPlaying
		statusCol = heroAccent
	}
	pillW := c.MeasureUIText(statusTxt, 9.2*s, fwBold) + 26*s
	if pillW > metaW {
		pillW = metaW
	}
	pillH := 18 * s
	c.FillRoundedRect(metaX, covY+1*s, pillW, pillH, pillH/2, rgbaCol(heroAccent.R, heroAccent.G, heroAccent.B, 34))
	var eqPeak float32
	var hasEqPeak bool
	if playing && f.mediaMgr != nil {
		eqPeak, hasEqPeak = f.mediaMgr.OutputPeak()
	}
	c.DrawMediaEqualizerWithPeak(metaX+7*s, covY+5*s, 9*s, f.eqTick, playing, eqPeak, hasEqPeak, statusCol)
	c.DrawUIText(statusTxt, metaX+19*s, covY+1*s, pillW-24*s, pillH, 9.2*s, fwBold, statusCol, dtLeft)

	title := tr.MediaNoMedia
	sub := tr.MediaNoMediaSub
	if hasActive {
		title = strings.TrimSpace(sn.Active.Title)
		if title == "" {
			title = sn.Active.AppName
		}
		if sn.Active.Artist != "" && sn.Active.Album != "" {
			sub = sn.Active.Artist + " · " + sn.Active.Album
		} else if sn.Active.Artist != "" {
			sub = sn.Active.Artist
		} else {
			sub = sn.Active.AppName
		}
	}
	titleCol := pal.heroFg
	if hasActive && f.hoverID == "media:focus" {
		titleCol = blendRGB(pal.heroFg, heroAccent, 0.25)
	}
	c.DrawUIText(title, metaX, covY+23*s, metaW, 21*s, 15.2*s, fwBold, titleCol, dtLeft)
	c.DrawUIText(sub, metaX, covY+44*s, metaW, 17*s, 11.2*s, fwRegular, pal.heroMuted, dtLeft)

	// Interactive Seekbar / Timeline
	canSeek := hasActive && sn.Active.Duration > 0 && sn.Active.CanSeek
	seekX := padX + hPad
	seekW := cardW - hPad*2
	seekY := curY + 94*s
	f.seekRect = rectF{X: seekX, Y: seekY - 6*s, W: seekW, H: 18 * s}
	if canSeek {
		f.hitAreas = append(f.hitAreas, hitArea{ID: "media:seek", R: f.seekRect})
	}

	trackH := 4 * s
	c.FillRoundedRect(seekX, seekY, seekW, trackH, trackH/2, pal.heroTrack)
	var prog float32
	elapsedStr, durStr := "0:00", "0:00"
	elapsedCol := pal.heroMuted
	if hasActive {
		if f.seekPreviewActive && canSeek {
			prog = f.seekPreviewFrac
			previewPos := time.Duration(float64(sn.Active.Duration) * float64(prog))
			elapsedStr = media.FormatDuration(previewPos)
			elapsedCol = heroAccent
		} else {
			prog = sn.Active.Progress(now)
			elapsedStr = media.FormatDuration(sn.Active.LivePosition(now))
		}
		if sn.Active.Duration > 0 {
			durStr = media.FormatDuration(sn.Active.Duration)
		} else {
			durStr = "LIVE"
		}
	}
	if prog > 0.002 {
		if hasAlbumGlow {
			c.FillRoundedRectGradH(seekX, seekY, seekW*prog, trackH, trackH/2, blendRGB(heroAccent, rgb(255, 255, 255), 0.14), heroAccent)
		} else {
			c.FillRoundedRect(seekX, seekY, seekW*prog, trackH, trackH/2, heroAccent)
		}
	}
	if canSeek {
		knobX := seekX + seekW*prog
		knobR := 4.8 * s
		if f.hoverID == "media:seek" || f.dragTarget == "seek" {
			knobR = 5.8 * s
		}
		c.FillCircle(knobX, seekY+trackH/2, knobR, rgb(255, 255, 255))
		c.StrokeCircle(knobX, seekY+trackH/2, knobR, 1.8*s, heroAccent)

		// Floating hover/drag timestamp preview bubble above the seekbar
		if f.seekPreviewActive || (f.seekHoverActive && f.hoverID == "media:seek") {
			pFrac := f.seekHoverFrac
			if f.seekPreviewActive {
				pFrac = f.seekPreviewFrac
			}
			pX := seekX + seekW*pFrac
			if !f.seekPreviewActive {
				// Subtle ghost marker on track where click will jump
				c.FillRoundedRect(pX-1*s, seekY-1.5*s, 2*s, trackH+3*s, 1*s, rgbaCol(255, 255, 255, 195))
			}
			previewPos := time.Duration(float64(sn.Active.Duration) * float64(pFrac))
			pTxt := media.FormatDuration(previewPos)
			pW := c.MeasureUIText(pTxt, 9.6*s, fwBold) + 12*s
			pH := 17 * s
			bx := pX - pW/2
			if bx < seekX {
				bx = seekX
			}
			if bx+pW > seekX+seekW {
				bx = seekX + seekW - pW
			}
			by := seekY - pH - 6*s
			bubBg := rgbaCol(14, 18, 26, 238)
			bubFg := rgb(248, 250, 252)
			if pal.light {
				bubBg = rgbaCol(255, 255, 255, 245)
				bubFg = rgb(15, 23, 42)
			}
			c.FillRoundedRect(bx, by, pW, pH, 5*s, bubBg)
			c.StrokeRoundedRect(bx, by, pW, pH, 5*s, 1*s, rgbaCol(heroAccent.R, heroAccent.G, heroAccent.B, 170))
			c.DrawUIText(pTxt, bx, by, pW, pH, 9.6*s, fwBold, bubFg, dtCenter)
		}
	}

	c.DrawUIText(elapsedStr, seekX, seekY+8*s, 60*s, 14*s, 10*s, fwMedium, elapsedCol, dtLeft)
	c.DrawUIText(durStr, seekX+seekW-60*s, seekY+8*s, 60*s, 14*s, 10*s, fwMedium, pal.heroMuted, dtRight)

	// Transport Controls Row: Shuffle | Prev | Play/Pause (accent circle) | Next | Repeat
	ctrlY := curY + 132*s
	centerX := padX + cardW/2
	playD := 38 * s
	playR := rectF{X: centerX - playD/2, Y: ctrlY, W: playD, H: playD}
	prevR := rectF{X: playR.X - 18*s - 30*s, Y: ctrlY + 4*s, W: 30 * s, H: 30 * s}
	nextR := rectF{X: playR.X + playR.W + 18*s, Y: ctrlY + 4*s, W: 30 * s, H: 30 * s}
	shufR := rectF{X: prevR.X - 16*s - 28*s, Y: ctrlY + 5*s, W: 28 * s, H: 28 * s}
	repR := rectF{X: nextR.X + nextR.W + 16*s, Y: ctrlY + 5*s, W: 28 * s, H: 28 * s}

	canShuffle := hasActive && sn.Active.CanShuffle
	canPrev := hasActive && sn.Active.CanPrev
	canPlay := hasActive
	canNext := hasActive && sn.Active.CanNext
	canRepeat := hasActive && sn.Active.CanRepeat

	if canShuffle {
		f.hitAreas = append(f.hitAreas, hitArea{ID: "media:shuffle", R: shufR})
	}
	if canPrev {
		f.hitAreas = append(f.hitAreas, hitArea{ID: "media:prev", R: prevR})
	}
	if canPlay {
		f.hitAreas = append(f.hitAreas, hitArea{ID: "media:play", R: playR})
	}
	if canNext {
		f.hitAreas = append(f.hitAreas, hitArea{ID: "media:next", R: nextR})
	}
	if canRepeat {
		f.hitAreas = append(f.hitAreas, hitArea{ID: "media:repeat", R: repR})
	}

	disabledCol := rgbaCol(pal.heroMuted.R, pal.heroMuted.G, pal.heroMuted.B, 72)

	shufCol := disabledCol
	shufIc := 15 * s
	if canShuffle {
		shufCol = pal.heroMuted
		if sn.Active.Shuffle {
			shufCol = heroAccent
		}
		if f.pressedID == "media:shuffle" {
			c.FillCircle(shufR.X+shufR.W/2, shufR.Y+shufR.H/2, shufR.W/2, rgbaCol(255, 255, 255, 38))
			shufIc = 13.5 * s
		} else if f.hoverID == "media:shuffle" {
			c.FillCircle(shufR.X+shufR.W/2, shufR.Y+shufR.H/2, shufR.W/2, rgbaCol(255, 255, 255, 20))
		}
	}
	c.DrawMediaShuffleIcon(shufR.X+(shufR.W-shufIc)/2, shufR.Y+(shufR.H-shufIc)/2, shufIc, shufCol)

	prevCol := disabledCol
	prevIc := 17 * s
	if canPrev {
		prevCol = pal.heroFg
		if f.pressedID == "media:prev" {
			c.FillCircle(prevR.X+prevR.W/2, prevR.Y+prevR.H/2, prevR.W/2, rgbaCol(255, 255, 255, 44))
			prevIc = 15.2 * s
		} else if f.hoverID == "media:prev" {
			c.FillCircle(prevR.X+prevR.W/2, prevR.Y+prevR.H/2, prevR.W/2, rgbaCol(255, 255, 255, 22))
		}
	}
	c.DrawMediaPrevIcon(prevR.X+(prevR.W-prevIc)/2, prevR.Y+(prevR.H-prevIc)/2, prevIc, prevCol)

	playBg := rgb(255, 255, 255)
	playFg := rgb(11, 14, 20)
	playIc := 17 * s
	playRCur := playR.W / 2
	if !canPlay {
		playBg = rgbaCol(255, 255, 255, 80)
		playFg = rgbaCol(11, 14, 20, 140)
	} else if f.pressedID == "media:play" {
		playBg = rgb(218, 224, 232)
		playIc = 15.2 * s
		playRCur = playR.W/2 - 0.8*s
	} else if f.hoverID == "media:play" {
		playBg = rgb(242, 246, 252)
		playRCur = playR.W/2 + 0.6*s
	}
	c.FillCircle(playR.X+playR.W/2, playR.Y+playR.H/2, playRCur, playBg)
	if playing {
		c.DrawMediaPauseIcon(playR.X+(playR.W-playIc)/2, playR.Y+(playR.H-playIc)/2, playIc, playFg)
	} else {
		c.DrawMediaPlayIcon(playR.X+(playR.W-playIc)/2+0.5*s, playR.Y+(playR.H-playIc)/2, playIc, playFg)
	}

	nextCol := disabledCol
	nextIc := 17 * s
	if canNext {
		nextCol = pal.heroFg
		if f.pressedID == "media:next" {
			c.FillCircle(nextR.X+nextR.W/2, nextR.Y+nextR.H/2, nextR.W/2, rgbaCol(255, 255, 255, 44))
			nextIc = 15.2 * s
		} else if f.hoverID == "media:next" {
			c.FillCircle(nextR.X+nextR.W/2, nextR.Y+nextR.H/2, nextR.W/2, rgbaCol(255, 255, 255, 22))
		}
	}
	c.DrawMediaNextIcon(nextR.X+(nextR.W-nextIc)/2, nextR.Y+(nextR.H-nextIc)/2, nextIc, nextCol)

	repCol := disabledCol
	repOne := false
	repIc := 15 * s
	if canRepeat {
		repCol = pal.heroMuted
		if sn.Active.Repeat != media.RepeatNone {
			repCol = heroAccent
			repOne = sn.Active.Repeat == media.RepeatTrack
		}
		if f.pressedID == "media:repeat" {
			c.FillCircle(repR.X+repR.W/2, repR.Y+repR.H/2, repR.W/2, rgbaCol(255, 255, 255, 38))
			repIc = 13.5 * s
		} else if f.hoverID == "media:repeat" {
			c.FillCircle(repR.X+repR.W/2, repR.Y+repR.H/2, repR.W/2, rgbaCol(255, 255, 255, 20))
		}
	}
	c.DrawMediaRepeatIcon(repR.X+(repR.W-repIc)/2, repR.Y+(repR.H-repIc)/2, repIc, repOne, repCol)

	// === 3. AUDIO OUTPUT, VOLUME, FULL OUTPUT DROPDOWN & PER-APP MIXER CARD ===
	curY += heroH + 12*s
	visListHLog, totalListHLog := f.expandedSectionHeightLog(sn)
	outCardH := float32(116) * s
	if f.panelMode != mediaPanelClosed {
		outCardH += (10 + visListHLog + 8) * s
	}
	c.FillElevatedCard(padX, curY, cardW, outCardH, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, pal.cardTopSheen, pal.borderWidth*s)

	cPad := 13 * s
	devIconSz := 32 * s
	devIconX := padX + cPad
	devIconY := curY + 12*s

	// Make the active output header clickable to toggle the full outputs dropdown
	outHdrR := rectF{X: padX + 6*s, Y: curY + 6*s, W: cardW - 12*s, H: 42 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "media:toggle_outputs", R: outHdrR})
	if f.hoverID == "media:toggle_outputs" {
		c.FillRoundedRect(outHdrR.X, outHdrR.Y, outHdrR.W, outHdrR.H, 10*s, pal.hoverBg)
	}

	c.FillRoundedRect(devIconX, devIconY, devIconSz, devIconSz, 9*s, pal.iconBoxBg)

	matchedDev, hasMatchedBatt := media.MatchBatteryDevice(sn.OutputName, devices)
	devType := battery.TypeSpeaker
	if hasMatchedBatt {
		devType = matchedDev.Type
	} else if strings.Contains(strings.ToLower(sn.OutputName), "head") || strings.Contains(strings.ToLower(sn.OutputName), "fone") {
		devType = battery.TypeHeadset
	}
	c.DrawDeviceIcon(devType, devIconX+7*s, devIconY+7*s, 18*s, pal.accent)

	// Right-side Quick Mic Mute toggle + Live Vylt Battery Chip when matched to a tracked audio peripheral!
	batRight := padX + cardW - cPad
	if sn.HasMic() {
		micBtnSz := 26 * s
		micX := batRight - micBtnSz
		micY := devIconY + (devIconSz-micBtnSz)/2
		micBtnR := rectF{X: micX, Y: micY, W: micBtnSz, H: micBtnSz}
		f.hitAreas = append(f.hitAreas, hitArea{ID: "media:micmute", R: micBtnR})
		if sn.MicMuted {
			bgA := uint8(34)
			if f.hoverID == "media:micmute" {
				bgA = 56
			}
			c.FillRoundedRect(micX, micY, micBtnSz, micBtnSz, 8*s, rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, bgA))
			c.StrokeRoundedRect(micX, micY, micBtnSz, micBtnSz, 8*s, 1*s, rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 118))
			c.DrawMediaMicIcon(micX+6*s, micY+6*s, 14*s, true, pal.critical)
		} else {
			bg := pal.subtleBtnBg
			icCol := pal.muted
			if f.hoverID == "media:micmute" {
				bg = pal.hoverBg
				icCol = pal.fg
			}
			c.FillRoundedRect(micX, micY, micBtnSz, micBtnSz, 8*s, bg)
			c.StrokeRoundedRect(micX, micY, micBtnSz, micBtnSz, 8*s, 0.9*s, pal.cardBorder)
			c.DrawMediaMicIcon(micX+6*s, micY+6*s, 14*s, false, icCol)
		}
		batRight = micX - 6*s
	}
	if hasMatchedBatt {
		batTxt := fmt.Sprintf("%d%%", matchedDev.EffectiveLevel())
		bCol := pal.accent
		if matchedDev.State == battery.StateFull {
			bCol = pal.success
		} else if matchedDev.EffectiveLevel() <= 15 && matchedDev.State == battery.StateDischarging {
			bCol = pal.critical
		}
		bw := c.MeasureUIText(batTxt, 11*s, fwBold) + 18*s
		if matchedDev.State == battery.StateCharging || matchedDev.State == battery.StateFull {
			bw += 10 * s
		}
		bh := 22 * s
		bx := batRight - bw
		by := devIconY + (devIconSz-bh)/2
		batChipR := rectF{X: bx, Y: by, W: bw, H: bh}
		f.hitAreas = append(f.hitAreas, hitArea{ID: "media:batteries", R: batChipR})
		chipAlpha := uint8(34)
		if f.hoverID == "media:batteries" {
			chipAlpha = 54
		}
		c.FillRoundedRect(bx, by, bw, bh, bh/2, rgbaCol(bCol.R, bCol.G, bCol.B, chipAlpha))
		if f.hoverID == "media:batteries" {
			c.StrokeRoundedRect(bx, by, bw, bh, bh/2, 1*s, rgbaCol(bCol.R, bCol.G, bCol.B, 110))
		}
		if matchedDev.State == battery.StateCharging {
			c.DrawUIText(batTxt, bx+8*s, by, bw-22*s, bh, 11*s, fwBold, bCol, dtLeft)
			c.DrawBoltIcon(bx+bw-15*s, by+6*s, 10*s, bCol)
		} else if matchedDev.State == battery.StateFull {
			c.DrawUIText(batTxt, bx+8*s, by, bw-22*s, bh, 11*s, fwBold, bCol, dtLeft)
			c.DrawCheckIcon(bx+bw-15*s, by+6*s, 10*s, bCol)
		} else {
			c.DrawUIText(batTxt, bx, by, bw, bh, 11*s, fwBold, bCol, dtCenter)
		}
		batRight = bx - 8*s
	}

	outTitle := media.ShortOutputName(sn.OutputName)
	if outTitle == "" {
		outTitle = "Windows Audio"
	}
	outSub := tr.MediaActiveOutput
	if hasMatchedBatt && strings.TrimSpace(matchedDev.Connection) != "" {
		outSub = tr.MediaActiveOutput + " · " + matchedDev.Connection
	}
	outTxtX := devIconX + devIconSz + 10*s
	outTxtW := batRight - outTxtX
	c.DrawUIText(outTitle, outTxtX, devIconY+1*s, outTxtW, 17*s, 12.5*s, fwSemibold, pal.fg, dtLeft)
	c.DrawUIText(outSub, outTxtX, devIconY+17*s, outTxtW, 14*s, 10.2*s, fwRegular, pal.muted, dtLeft)

	// Volume Slider Row
	volRowY := curY + 52*s
	muteR := rectF{X: padX + cPad - 3*s, Y: volRowY - 2*s, W: 22 * s, H: 22 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "media:mute", R: muteR})
	if f.hoverID == "media:mute" {
		c.FillRoundedRect(muteR.X, muteR.Y, muteR.W, muteR.H, 6*s, pal.hoverBg)
	}
	volIcCol := pal.muted
	if sn.Muted {
		volIcCol = pal.critical
	}
	c.DrawMediaVolumeIcon(muteR.X+3.5*s, muteR.Y+3.5*s, 15*s, sn.Muted, volIcCol)

	pctW := 34 * s
	pctX := padX + cardW - cPad - pctW
	volVal := sn.Volume
	if sn.Muted {
		volVal = 0
	}
	pctTxt := fmt.Sprintf("%d%%", int(volVal*100+0.5))
	c.DrawUIText(pctTxt, pctX, volRowY, pctW, 18*s, 11.2*s, fwSemibold, pal.fg, dtRight)

	vsX := muteR.X + muteR.W + 7*s
	vsW := pctX - vsX - 8*s
	vsY := volRowY + 6.5*s
	f.volRect = rectF{X: vsX, Y: volRowY - 2*s, W: vsW, H: 22 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "media:vol", R: f.volRect})

	vtH := 5 * s
	c.FillRoundedRect(vsX, vsY, vsW, vtH, vtH/2, pal.track)
	if volVal > 0.005 {
		c.FillRoundedRect(vsX, vsY, vsW*volVal, vtH, vtH/2, pal.accent)
	}
	vKnobR := 5.2 * s
	if f.hoverID == "media:vol" || f.dragTarget == "vol" {
		vKnobR = 6.2 * s
	}
	c.FillCircle(vsX+vsW*volVal, vsY+vtH/2, vKnobR, rgb(255, 255, 255))
	c.StrokeCircle(vsX+vsW*volVal, vsY+vtH/2, vKnobR, 1.8*s, pal.accent)

	// Triple Action Pills Row: [ Outputs (N) v ] | [ Mic (N) v ] | [ Mixer (N) v ]
	btnY := curY + 80*s
	btnH := 26 * s
	btnGap := 6 * s
	availBtnW := cardW - cPad*2
	eachBtnW := (availBtnW - btnGap*2) / 3

	outBtnR := rectF{X: padX + cPad, Y: btnY, W: eachBtnW, H: btnH}
	inBtnR := rectF{X: outBtnR.X + eachBtnW + btnGap, Y: btnY, W: eachBtnW, H: btnH}
	mixBtnR := rectF{X: inBtnR.X + eachBtnW + btnGap, Y: btnY, W: availBtnW - eachBtnW*2 - btnGap*2, H: btnH}
	f.hitAreas = append(f.hitAreas,
		hitArea{ID: "media:toggle_outputs", R: outBtnR},
		hitArea{ID: "media:toggle_inputs", R: inBtnR},
		hitArea{ID: "media:toggle_mixer", R: mixBtnR},
	)

	// Outputs Dropdown Toggle Pill (Estilo A crisp white active pill)
	outOpen := f.panelMode == mediaPanelOutputs
	sortedOuts, visOutCount, hiddenOutCount := f.sortedVisibleOutputs(sn)
	outBadgeCount := len(sn.Outputs)
	if hiddenOutCount > 0 {
		outBadgeCount = visOutCount
	}
	outLbl := fmt.Sprintf(tr.MediaOutputsBtnFmt, outBadgeCount)
	outFg := pal.fg
	if outOpen {
		c.FillRoundedRect(outBtnR.X, outBtnR.Y, outBtnR.W, outBtnR.H, btnH/2, pal.pillActiveBg)
		outFg = pal.pillActiveFg
	} else {
		bg := pal.subtleBtnBg
		if f.hoverID == "media:toggle_outputs" {
			bg = pal.hoverBg
		}
		c.FillRoundedRect(outBtnR.X, outBtnR.Y, outBtnR.W, outBtnR.H, btnH/2, bg)
		c.StrokeRoundedRect(outBtnR.X, outBtnR.Y, outBtnR.W, outBtnR.H, btnH/2, 0.9*s, pal.cardBorder)
		outFg = pal.chipFg
	}
	c.DrawDeviceIcon(devType, outBtnR.X+7*s, outBtnR.Y+7*s, 12*s, outFg)
	c.DrawUIText(outLbl, outBtnR.X+22*s, outBtnR.Y, outBtnR.W-35*s, outBtnR.H, 10.0*s, fwBold, outFg, dtLeft)
	c.DrawMediaChevron(outBtnR.X+outBtnR.W-10*s, outBtnR.Y+outBtnR.H/2, 8*s, outOpen, outFg)

	// Microphone Inputs Dropdown Toggle Pill
	inOpen := f.panelMode == mediaPanelInputs
	inLbl := fmt.Sprintf(tr.MediaInputsBtnFmt, len(sn.Inputs))
	inFg := pal.fg
	inIcCol := pal.fg
	if inOpen {
		c.FillRoundedRect(inBtnR.X, inBtnR.Y, inBtnR.W, inBtnR.H, btnH/2, pal.pillActiveBg)
		inFg = pal.pillActiveFg
		inIcCol = pal.pillActiveFg
		if sn.MicMuted {
			inIcCol = pal.critical
		}
	} else {
		bg := pal.subtleBtnBg
		bdr := pal.cardBorder
		if sn.MicMuted {
			bg = rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 22)
			bdr = rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 96)
		}
		if f.hoverID == "media:toggle_inputs" {
			bg = pal.hoverBg
		}
		c.FillRoundedRect(inBtnR.X, inBtnR.Y, inBtnR.W, inBtnR.H, btnH/2, bg)
		c.StrokeRoundedRect(inBtnR.X, inBtnR.Y, inBtnR.W, inBtnR.H, btnH/2, 0.9*s, bdr)
		inFg = pal.chipFg
		inIcCol = pal.chipFg
		if sn.MicMuted {
			inFg = pal.critical
			inIcCol = pal.critical
		}
	}
	c.DrawMediaMicIcon(inBtnR.X+7*s, inBtnR.Y+6.5*s, 12.5*s, sn.MicMuted, inIcCol)
	c.DrawUIText(inLbl, inBtnR.X+22*s, inBtnR.Y, inBtnR.W-35*s, inBtnR.H, 10.0*s, fwBold, inFg, dtLeft)
	c.DrawMediaChevron(inBtnR.X+inBtnR.W-10*s, inBtnR.Y+inBtnR.H/2, 8*s, inOpen, inFg)

	// Per-App Mini Mixer Toggle Pill (Estilo A crisp white active pill)
	mixOpen := f.panelMode == mediaPanelMixer
	mixLbl := fmt.Sprintf(tr.MediaMixerBtnFmt, len(sn.AppSessions))
	mixFg := pal.fg
	if mixOpen {
		c.FillRoundedRect(mixBtnR.X, mixBtnR.Y, mixBtnR.W, mixBtnR.H, btnH/2, pal.pillActiveBg)
		mixFg = pal.pillActiveFg
	} else {
		bg := pal.subtleBtnBg
		if f.hoverID == "media:toggle_mixer" {
			bg = pal.hoverBg
		}
		c.FillRoundedRect(mixBtnR.X, mixBtnR.Y, mixBtnR.W, mixBtnR.H, btnH/2, bg)
		c.StrokeRoundedRect(mixBtnR.X, mixBtnR.Y, mixBtnR.W, mixBtnR.H, btnH/2, 0.9*s, pal.cardBorder)
		mixFg = pal.chipFg
	}
	c.DrawMediaSlidersIcon(mixBtnR.X+7*s, mixBtnR.Y+6.5*s, 13*s, mixFg)
	c.DrawUIText(mixLbl, mixBtnR.X+23*s, mixBtnR.Y, mixBtnR.W-36*s, mixBtnR.H, 10.0*s, fwBold, mixFg, dtLeft)
	c.DrawMediaChevron(mixBtnR.X+mixBtnR.W-10*s, mixBtnR.Y+mixBtnR.H/2, 8*s, mixOpen, mixFg)

	// Expandable Section: Audio Outputs, Microphone Inputs + Gain, OR Per-App Volume Mixer
	if f.panelMode != mediaPanelClosed {
		sepY := btnY + btnH + 9*s
		c.FillRect(padX+cPad, sepY, cardW-cPad*2, 1, pal.hairline)

		listTop := sepY + 5*s
		listH := visListHLog * s
		visScrollHLog := visListHLog
		if f.panelMode == mediaPanelInputs && len(sn.Inputs) > 0 {
			visScrollHLog = visListHLog - mediaMicVolHeaderHLog
			if visScrollHLog < 0 {
				visScrollHLog = 0
			}
		} else if f.panelMode == mediaPanelOutputs && hiddenOutCount > 0 {
			visScrollHLog = visListHLog - mediaOutHiddenRowHLog
			if visScrollHLog < 0 {
				visScrollHLog = 0
			}
		}
		f.listViewport = rectF{X: padX + 6*s, Y: listTop, W: cardW - 12*s, H: listH}

		maxSc := (totalListHLog - visScrollHLog) * s
		if maxSc < 0 {
			maxSc = 0
		}
		f.maxListScroll = maxSc
		if f.listScrollY > maxSc {
			f.listScrollY = maxSc
		}
		if f.listScrollY < 0 {
			f.listScrollY = 0
		}

		sbReserve := float32(0)
		if maxSc > 1 {
			sbReserve = 7 * s
		}
		rowX := padX + cPad - 2*s
		rowW := cardW - cPad*2 + 4*s - sbReserve

		switch f.panelMode {
		case mediaPanelInputs:
			if len(sn.Inputs) == 0 {
				c.DrawUIText(tr.MediaInputsEmpty, rowX, listTop, rowW, listH, 10.8*s, fwRegular, pal.muted, dtCenter)
			} else {
				// Top row inside Mic drawer: Mic Mute toggle + draggable Mic Gain slider + %
				micHdrH := mediaMicVolHeaderHLog * s
				micMuteR := rectF{X: padX + cPad - 2*s, Y: listTop + 4*s, W: 22 * s, H: 22 * s}
				f.hitAreas = append(f.hitAreas, hitArea{ID: "media:micmute", R: micMuteR})
				if f.hoverID == "media:micmute" {
					c.FillRoundedRect(micMuteR.X, micMuteR.Y, micMuteR.W, micMuteR.H, 6*s, pal.hoverBg)
				}
				mIcCol := pal.accent
				if sn.MicMuted {
					mIcCol = pal.critical
				}
				c.DrawMediaMicIcon(micMuteR.X+4*s, micMuteR.Y+4*s, 14*s, sn.MicMuted, mIcCol)

				mPctW := 34 * s
				mPctX := padX + cardW - cPad - mPctW
				micVal := sn.MicVolume
				if sn.MicMuted {
					micVal = 0
				}
				mPctCol := pal.fg
				if sn.MicMuted {
					mPctCol = pal.critical
				}
				c.DrawUIText(fmt.Sprintf("%d%%", int(micVal*100+0.5)), mPctX, listTop+6*s, mPctW, 18*s, 10.8*s, fwSemibold, mPctCol, dtRight)

				msX := micMuteR.X + micMuteR.W + 7*s
				msW := mPctX - msX - 8*s
				msY := listTop + 12.5*s
				f.micVolRect = rectF{X: msX, Y: listTop + 4*s, W: msW, H: 22 * s}
				f.hitAreas = append(f.hitAreas, hitArea{ID: "media:micvol", R: f.micVolRect})

				mtH := 4.5 * s
				c.FillRoundedRect(msX, msY, msW, mtH, mtH/2, pal.track)
				if micVal > 0.005 {
					c.FillRoundedRect(msX, msY, msW*micVal, mtH, mtH/2, pal.accent)
				}
				mkR := 4.8 * s
				if f.hoverID == "media:micvol" || f.dragTarget == "micvol" {
					mkR = 5.8 * s
				}
				c.FillCircle(msX+msW*micVal, msY+mtH/2, mkR, rgb(255, 255, 255))
				c.StrokeCircle(msX+msW*micVal, msY+mtH/2, mkR, 1.6*s, pal.accent)

				// Live Voice Level Meter right below the Mic Gain slider
				var micPeak float32
				if f.mediaMgr != nil {
					micPeak, _ = f.mediaMgr.MicPeak()
				}
				meterY := listTop + 29*s
				meterH := 5 * s
				c.DrawVoiceLevelMeter(msX, meterY, msW, meterH, micPeak, sn.MicMuted, pal.track, pal.success, pal.caution, pal.critical)

				// Divider between Mic Gain/Meter and Input Devices list
				inListTop := listTop + micHdrH
				c.FillRect(padX+cPad, inListTop-3*s, cardW-cPad*2, 1, pal.hairline)
				f.listViewport = rectF{X: padX + 6*s, Y: inListTop, W: cardW - 12*s, H: visScrollHLog * s}

				rowH := mediaOutRowHLog * s
				startIdx := int(f.listScrollY/rowH + 0.5)
				if startIdx < 0 {
					startIdx = 0
				}
				endIdx := startIdx + mediaInMaxVisRows
				if endIdx > len(sn.Inputs) {
					endIdx = len(sn.Inputs)
				}
				for i := startIdx; i < endIdx; i++ {
					inp := sn.Inputs[i]
					ry := inListTop + float32(i-startIdx)*rowH
					idx := len(f.inputIDs)
					f.inputIDs = append(f.inputIDs, inp.ID)
					id := fmt.Sprintf("media:in:%d", idx)
					rr := rectF{X: rowX, Y: ry + 1*s, W: rowW, H: rowH - 2*s}
					f.hitAreas = append(f.hitAreas, hitArea{ID: id, R: rr})

					if inp.IsDefault {
						fillC, bdrC := settingsAccentTint(pal)
						c.FillRoundedRect(rr.X, rr.Y, rr.W, rr.H, 8*s, fillC)
						c.StrokeRoundedRect(rr.X, rr.Y, rr.W, rr.H, 8*s, 1*s, bdrC)
					} else if f.hoverID == id {
						c.FillRoundedRect(rr.X, rr.Y, rr.W, rr.H, 8*s, pal.hoverBg)
					}

					mDev, hasBatt := media.MatchBatteryDevice(inp.Name, devices)
					icCol := pal.muted
					txtCol := pal.fg
					txtWeight := int32(fwMedium)
					if inp.IsDefault {
						icCol = pal.accent
						txtCol = pal.accent
						txtWeight = fwSemibold
						if sn.MicMuted {
							icCol = pal.critical
						}
					}
					c.DrawMediaMicIcon(rr.X+8*s, rr.Y+(rr.H-14*s)/2, 14*s, inp.IsDefault && sn.MicMuted, icCol)

					rightEdge := rr.X + rr.W - 8*s
					if inp.IsDefault {
						c.DrawCheckIcon(rightEdge-10*s, rr.Y+(rr.H-10*s)/2, 10*s, pal.accent)
						rightEdge -= 16 * s
					}
					if hasBatt {
						bTxt := fmt.Sprintf("%d%%", mDev.EffectiveLevel())
						bw := c.MeasureUIText(bTxt, 9.5*s, fwBold) + 12*s
						bh := 17 * s
						bx := rightEdge - bw
						by := rr.Y + (rr.H-bh)/2
						bCol := pal.accent
						if mDev.State == battery.StateFull {
							bCol = pal.success
						} else if mDev.EffectiveLevel() <= 15 && mDev.State == battery.StateDischarging {
							bCol = pal.critical
						}
						c.FillRoundedRect(bx, by, bw, bh, bh/2, rgbaCol(bCol.R, bCol.G, bCol.B, 30))
						c.DrawUIText(bTxt, bx, by, bw, bh, 9.5*s, fwBold, bCol, dtCenter)
						rightEdge = bx - 6*s
					}

					dispName := strings.TrimSpace(inp.Name)
					if dispName == "" {
						dispName = inp.ShortName
					}
					lblX := rr.X + 28*s
					c.DrawUIText(dispName, lblX, rr.Y, rightEdge-lblX, rr.H, 10.8*s, txtWeight, txtCol, dtLeft)
				}
			}

		case mediaPanelOutputs:
			favs, hidden := f.outputFilterMaps()
			rowH := mediaOutRowHLog * s
			startIdx := int(f.listScrollY/rowH + 0.5)
			if startIdx < 0 {
				startIdx = 0
			}
			endIdx := startIdx + mediaOutMaxVisRows
			if endIdx > len(sortedOuts) {
				endIdx = len(sortedOuts)
			}
			for i := startIdx; i < endIdx; i++ {
				out := sortedOuts[i]
				ry := listTop + float32(i-startIdx)*rowH
				idx := len(f.outputIDs)
				f.outputIDs = append(f.outputIDs, out.ID)
				id := fmt.Sprintf("media:out:%d", idx)
				favID := fmt.Sprintf("media:outfav:%d", idx)
				hideID := fmt.Sprintf("media:outhide:%d", idx)
				rr := rectF{X: rowX, Y: ry + 1*s, W: rowW, H: rowH - 2*s}
				f.hitAreas = append(f.hitAreas, hitArea{ID: id, R: rr})

				isFav := favs[out.ID]
				isHidden := hidden[out.ID] && !out.IsDefault
				rowHovered := f.hoverID == id || f.hoverID == favID || f.hoverID == hideID

				if out.IsDefault {
					fillC, bdrC := settingsAccentTint(pal)
					c.FillRoundedRect(rr.X, rr.Y, rr.W, rr.H, 8*s, fillC)
					c.StrokeRoundedRect(rr.X, rr.Y, rr.W, rr.H, 8*s, 1*s, bdrC)
				} else if rowHovered {
					c.FillRoundedRect(rr.X, rr.Y, rr.W, rr.H, 8*s, pal.hoverBg)
				}

				mDev, hasBatt := media.MatchBatteryDevice(out.Name, devices)
				oType := battery.TypeSpeaker
				if hasBatt {
					oType = mDev.Type
				} else if strings.Contains(strings.ToLower(out.Name), "head") || strings.Contains(strings.ToLower(out.Name), "fone") {
					oType = battery.TypeHeadset
				}
				icCol := pal.muted
				txtCol := pal.fg
				txtWeight := int32(fwMedium)
				if out.IsDefault {
					icCol = pal.accent
					txtCol = pal.accent
					txtWeight = fwSemibold
				} else if isHidden {
					icCol = rgbaCol(pal.muted.R, pal.muted.G, pal.muted.B, 120)
					txtCol = rgbaCol(pal.muted.R, pal.muted.G, pal.muted.B, 170)
				}
				c.DrawDeviceIcon(oType, rr.X+8*s, rr.Y+(rr.H-14*s)/2, 14*s, icCol)

				rightEdge := rr.X + rr.W - 6*s
				if out.IsDefault {
					c.DrawCheckIcon(rightEdge-12*s, rr.Y+(rr.H-10*s)/2, 10*s, pal.accent)
					rightEdge -= 16 * s
				}

				// Quick Hide/Unhide eye button (on hover for non-default outputs, or always when hidden)
				if f.cfg != nil && !out.IsDefault && (rowHovered || isHidden) {
					btnSz := 20 * s
					hx := rightEdge - btnSz
					hy := rr.Y + (rr.H-btnSz)/2
					hideR := rectF{X: hx, Y: hy, W: btnSz, H: btnSz}
					f.hitAreas = append(f.hitAreas, hitArea{ID: hideID, R: hideR})
					if f.hoverID == hideID {
						c.FillRoundedRect(hx, hy, btnSz, btnSz, 5*s, pal.subtleBtnBg)
					}
					eyeCol := pal.muted
					if f.hoverID == hideID {
						eyeCol = pal.fg
					}
					c.DrawEyeIcon(hx+btnSz/2, hy+btnSz/2, 12*s, !isHidden, eyeCol)
					rightEdge = hx - 2*s
				}

				// Quick Favorite star button (always visible if favorited, or on hover when not hidden)
				if f.cfg != nil && !isHidden && (isFav || rowHovered) {
					btnSz := 20 * s
					fx := rightEdge - btnSz
					fy := rr.Y + (rr.H-btnSz)/2
					favR := rectF{X: fx, Y: fy, W: btnSz, H: btnSz}
					f.hitAreas = append(f.hitAreas, hitArea{ID: favID, R: favR})
					if f.hoverID == favID {
						c.FillRoundedRect(fx, fy, btnSz, btnSz, 5*s, pal.subtleBtnBg)
					}
					starCol := pal.muted
					if isFav {
						starCol = pal.caution
					} else if f.hoverID == favID {
						starCol = pal.fg
					}
					c.DrawStarIcon(fx+btnSz/2, fy+btnSz/2, 5.4*s, isFav, starCol)
					rightEdge = fx - 4*s
				}

				if hasBatt {
					bTxt := fmt.Sprintf("%d%%", mDev.EffectiveLevel())
					bw := c.MeasureUIText(bTxt, 9.5*s, fwBold) + 12*s
					bh := 17 * s
					bx := rightEdge - bw
					by := rr.Y + (rr.H-bh)/2
					bCol := pal.accent
					if mDev.State == battery.StateFull {
						bCol = pal.success
					} else if mDev.EffectiveLevel() <= 15 && mDev.State == battery.StateDischarging {
						bCol = pal.critical
					}
					c.FillRoundedRect(bx, by, bw, bh, bh/2, rgbaCol(bCol.R, bCol.G, bCol.B, 30))
					c.DrawUIText(bTxt, bx, by, bw, bh, 9.5*s, fwBold, bCol, dtCenter)
					rightEdge = bx - 6*s
				}

				dispName := strings.TrimSpace(out.Name)
				if dispName == "" {
					dispName = out.ShortName
				}
				lblX := rr.X + 28*s
				if rightEdge > lblX+12*s {
					c.DrawUIText(dispName, lblX, rr.Y, rightEdge-lblX, rr.H, 10.8*s, txtWeight, txtCol, dtLeft)
				}
			}

			// Optional footer row inside Outputs drawer to reveal/re-hide hidden outputs
			if hiddenOutCount > 0 {
				togY := listTop + visScrollHLog*s + 2*s
				togH := (mediaOutHiddenRowHLog - 4) * s
				togR := rectF{X: rowX, Y: togY, W: rowW, H: togH}
				f.hitAreas = append(f.hitAreas, hitArea{ID: "media:out_toggle_hidden", R: togR})
				if f.hoverID == "media:out_toggle_hidden" {
					c.FillRoundedRect(togR.X, togR.Y, togR.W, togR.H, 6*s, pal.hoverBg)
				}
				togLbl := fmt.Sprintf(tr.MediaShowHiddenOutFmt, hiddenOutCount)
				if f.showHiddenOutputs {
					togLbl = tr.MediaHideHiddenOut
				}
				c.DrawUIText(togLbl, togR.X, togR.Y, togR.W, togR.H, 9.8*s, fwMedium, pal.muted, dtCenter)
			}

		case mediaPanelMixer:
			if len(sn.AppSessions) == 0 {
				c.DrawUIText(tr.MediaMixerEmpty, rowX, listTop, rowW, listH, 10.8*s, fwRegular, pal.muted, dtCenter)
			} else {
				rowH := mediaMixerRowHLog * s
				startIdx := int(f.listScrollY/rowH + 0.5)
				if startIdx < 0 {
					startIdx = 0
				}
				endIdx := startIdx + mediaMixerMaxVisRows
				if endIdx > len(sn.AppSessions) {
					endIdx = len(sn.AppSessions)
				}
				for i := startIdx; i < endIdx; i++ {
					app := sn.AppSessions[i]
					ry := listTop + float32(i-startIdx)*rowH
					appIdx := len(f.appKeys)
					f.appKeys = append(f.appKeys, app.Key)

					appName := app.Name
					if app.System {
						appName = tr.MediaSystemSounds
					}

					// Top line: active indicator dot + App Name + live %
					nameX := rowX + 6*s
					if app.Active {
						c.FillCircle(nameX+3*s, ry+10*s, 2.6*s, pal.accent)
						nameX += 10 * s
					}
					aVol := app.Volume
					if app.Muted {
						aVol = 0
					}
					aPctW := 32 * s
					aPctX := rowX + rowW - 4*s - aPctW
					c.DrawUIText(appName, nameX, ry+2*s, aPctX-nameX-6*s, 16*s, 11*s, fwSemibold, pal.fg, dtLeft)
					aPctCol := pal.muted
					if app.Muted {
						aPctCol = pal.critical
					}
					c.DrawUIText(fmt.Sprintf("%d%%", int(aVol*100+0.5)), aPctX, ry+2*s, aPctW, 16*s, 10.2*s, fwSemibold, aPctCol, dtRight)

					// Bottom line: clickable mute button + draggable per-app slider
					aMuteR := rectF{X: rowX + 2*s, Y: ry + 20*s, W: 20 * s, H: 20 * s}
					muteID := fmt.Sprintf("media:appmute:%d", appIdx)
					f.hitAreas = append(f.hitAreas, hitArea{ID: muteID, R: aMuteR})
					if f.hoverID == muteID {
						c.FillRoundedRect(aMuteR.X, aMuteR.Y, aMuteR.W, aMuteR.H, 5*s, pal.hoverBg)
					}
					aIcCol := pal.muted
					if app.Muted {
						aIcCol = pal.critical
					}
					c.DrawMediaVolumeIcon(aMuteR.X+3*s, aMuteR.Y+3*s, 14*s, app.Muted, aIcCol)

					asX := aMuteR.X + aMuteR.W + 6*s
					asW := rowX + rowW - 6*s - asX
					asY := ry + 28*s
					sliderHitR := rectF{X: asX, Y: ry + 20*s, W: asW, H: 20 * s}
					f.appVolRects = append(f.appVolRects, sliderHitR)
					volID := fmt.Sprintf("media:appvol:%d", appIdx)
					f.hitAreas = append(f.hitAreas, hitArea{ID: volID, R: sliderHitR})

					atH := 4 * s
					c.FillRoundedRect(asX, asY, asW, atH, atH/2, pal.track)
					if aVol > 0.005 {
						barC := pal.accent
						if !app.Active {
							barC = blendRGB(pal.accent, pal.muted, 0.35)
						}
						c.FillRoundedRect(asX, asY, asW*aVol, atH, atH/2, barC)
					}
					akR := 4.4 * s
					if f.hoverID == volID || (f.dragTarget == "appvol" && f.dragAppKey == app.Key) {
						akR = 5.4 * s
					}
					c.FillCircle(asX+asW*aVol, asY+atH/2, akR, rgb(255, 255, 255))
					c.StrokeCircle(asX+asW*aVol, asY+atH/2, akR, 1.5*s, pal.accent)
				}
			}
		}

		// Mini scrollbar thumb on the right edge when list overflows
		if maxSc > 1 && totalListHLog > 0 {
			sbTop := f.listViewport.Y
			sbH := f.listViewport.H
			sbX := padX + cardW - cPad + 2*s
			sbW := 3 * s
			thumbH := max32(18*s, sbH*(visScrollHLog/totalListHLog))
			thumbY := sbTop + (sbH-thumbH)*(f.listScrollY/maxSc)
			c.FillRoundedRect(sbX, thumbY, sbW, thumbH, sbW/2, rgbaCol(pal.muted.R, pal.muted.G, pal.muted.B, 115))
		}
	}

	// === 4. FOOTER (38px) ===
	c.FillRect(0, footY, w, footerH, pal.footerBg)
	c.FillRect(0, footY, w, 1, pal.hairline)

	sessLbl := tr.MediaNoMedia
	if hasActive {
		sessLbl = fmt.Sprintf(tr.MediaSessionFmt, sn.Active.AppName)
	}
	c.DrawUIText(sessLbl, padX+2*s, footY, cardW-108*s, footerH, 10.5*s, fwRegular, pal.muted, dtLeft)

	battBtnR := rectF{X: w - padX - 96*s, Y: footY + 6*s, W: 98 * s, H: 26 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "media:batteries", R: battBtnR})
	if f.hoverID == "media:batteries" {
		c.FillRoundedRect(battBtnR.X, battBtnR.Y, battBtnR.W, battBtnR.H, 6*s, pal.hoverBg)
	}
	c.DrawUIText(tr.MediaOpenBatteries, battBtnR.X, battBtnR.Y, battBtnR.W-4*s, battBtnR.H, 10.8*s, fwSemibold, pal.accent, dtRight)
}

func (f *MediaFlyout) hitTest(x, y float32) string {
	for i := len(f.hitAreas) - 1; i >= 0; i-- {
		if f.hitAreas[i].contains(x, y) {
			return f.hitAreas[i].ID
		}
	}
	return ""
}

func (f *MediaFlyout) previewSeekAt(mx float32) bool {
	if f.mediaMgr == nil || f.seekRect.W <= 1 {
		return false
	}
	sn := f.mediaMgr.Snapshot()
	if sn.Active == nil || sn.Active.Duration <= 0 {
		return false
	}
	f.seekPreviewActive = true
	f.seekPreviewFrac = clamp01((mx - f.seekRect.X) / f.seekRect.W)
	return true
}

func (f *MediaFlyout) applySeekAt(mx float32) {
	if f.mediaMgr == nil || f.seekRect.W <= 1 {
		return
	}
	sn := f.mediaMgr.Snapshot()
	if sn.Active == nil || sn.Active.Duration <= 0 {
		return
	}
	frac := clamp01((mx - f.seekRect.X) / f.seekRect.W)
	target := time.Duration(float64(sn.Active.Duration) * float64(frac))
	f.mediaMgr.Seek(target)
}

func (f *MediaFlyout) applyVolAt(mx float32, dragging bool) bool {
	if f.mediaMgr == nil || f.volRect.W <= 1 {
		return false
	}
	frac := clamp01((mx - f.volRect.X) / f.volRect.W)
	if dragging && f.lastDragVal >= 0 {
		diff := frac - f.lastDragVal
		if diff < 0 {
			diff = -diff
		}
		if diff < 0.002 {
			return false
		}
	}
	f.lastDragVal = frac
	f.mediaMgr.SetVolume(frac)
	return true
}

func (f *MediaFlyout) applyMicVolAt(mx float32, dragging bool) bool {
	if f.mediaMgr == nil || f.micVolRect.W <= 1 {
		return false
	}
	frac := clamp01((mx - f.micVolRect.X) / f.micVolRect.W)
	if dragging && f.lastDragVal >= 0 {
		diff := frac - f.lastDragVal
		if diff < 0 {
			diff = -diff
		}
		if diff < 0.002 {
			return false
		}
	}
	f.lastDragVal = frac
	f.mediaMgr.SetMicVolume(frac)
	return true
}

func (f *MediaFlyout) applyAppVolAt(key string, sliderR rectF, mx float32, dragging bool) bool {
	if f.mediaMgr == nil || key == "" || sliderR.W <= 1 {
		return false
	}
	frac := clamp01((mx - sliderR.X) / sliderR.W)
	if dragging && f.lastDragVal >= 0 {
		diff := frac - f.lastDragVal
		if diff < 0 {
			diff = -diff
		}
		if diff < 0.002 {
			return false
		}
	}
	f.lastDragVal = frac
	f.mediaMgr.SetAppVolume(key, frac)
	return true
}

func (f *MediaFlyout) togglePanelMode(mode int) {
	if f.panelMode == mode {
		f.panelMode = mediaPanelClosed
	} else {
		f.panelMode = mode
	}
	f.listScrollY = 0
	f.syncTickTimer()
	if f.mediaMgr != nil {
		f.resizeInPlace(f.mediaMgr.Snapshot())
	}
}

func (f *MediaFlyout) handleClick(id string, mx float32) {
	if strings.HasPrefix(id, "media:sess:") {
		var idx int
		if _, err := fmt.Sscanf(id, "media:sess:%d", &idx); err == nil && idx >= 0 && idx < len(f.sessionIDs) {
			if f.mediaMgr != nil {
				f.mediaMgr.SelectSession(f.sessionIDs[idx])
			}
		}
		return
	}
	if strings.HasPrefix(id, "media:outfav:") {
		var idx int
		if _, err := fmt.Sscanf(id, "media:outfav:%d", &idx); err == nil && idx >= 0 && idx < len(f.outputIDs) {
			if f.cfg != nil {
				_, _ = f.cfg.ToggleMediaFavoriteOutput(f.outputIDs[idx])
			}
		}
		return
	}
	if strings.HasPrefix(id, "media:outhide:") {
		var idx int
		if _, err := fmt.Sscanf(id, "media:outhide:%d", &idx); err == nil && idx >= 0 && idx < len(f.outputIDs) {
			if f.cfg != nil {
				_, _ = f.cfg.ToggleMediaHiddenOutput(f.outputIDs[idx])
				if f.mediaMgr != nil {
					f.resizeInPlace(f.mediaMgr.Snapshot())
				}
			}
		}
		return
	}
	if id == "media:out_toggle_hidden" {
		f.showHiddenOutputs = !f.showHiddenOutputs
		f.listScrollY = 0
		if f.mediaMgr != nil {
			f.resizeInPlace(f.mediaMgr.Snapshot())
		}
		return
	}
	if strings.HasPrefix(id, "media:out:") {
		var idx int
		if _, err := fmt.Sscanf(id, "media:out:%d", &idx); err == nil && idx >= 0 && idx < len(f.outputIDs) {
			if f.mediaMgr != nil {
				f.mediaMgr.SetOutput(f.outputIDs[idx])
			}
		}
		return
	}
	if strings.HasPrefix(id, "media:in:") {
		var idx int
		if _, err := fmt.Sscanf(id, "media:in:%d", &idx); err == nil && idx >= 0 && idx < len(f.inputIDs) {
			if f.mediaMgr != nil {
				f.mediaMgr.SetInput(f.inputIDs[idx])
			}
		}
		return
	}
	if strings.HasPrefix(id, "media:appmute:") {
		var idx int
		if _, err := fmt.Sscanf(id, "media:appmute:%d", &idx); err == nil && idx >= 0 && idx < len(f.appKeys) {
			if f.mediaMgr != nil {
				f.mediaMgr.ToggleAppMute(f.appKeys[idx])
			}
		}
		return
	}
	if strings.HasPrefix(id, "media:appvol:") {
		var idx int
		if _, err := fmt.Sscanf(id, "media:appvol:%d", &idx); err == nil && idx >= 0 && idx < len(f.appKeys) && idx < len(f.appVolRects) {
			f.applyAppVolAt(f.appKeys[idx], f.appVolRects[idx], mx, false)
		}
		return
	}

	switch id {
	case "media:focus":
		f.Hide()
		if f.mediaMgr != nil {
			f.mediaMgr.FocusActivePlayer()
		}
	case "media:toggle_outputs":
		f.togglePanelMode(mediaPanelOutputs)
	case "media:toggle_inputs":
		f.togglePanelMode(mediaPanelInputs)
	case "media:toggle_mixer":
		f.togglePanelMode(mediaPanelMixer)
	case "media:play":
		if f.mediaMgr != nil {
			f.mediaMgr.TogglePlayPause()
		}
	case "media:prev":
		if f.mediaMgr != nil {
			f.mediaMgr.Prev()
		}
	case "media:next":
		if f.mediaMgr != nil {
			f.mediaMgr.Next()
		}
	case "media:shuffle":
		if f.mediaMgr != nil {
			f.mediaMgr.ToggleShuffle()
		}
	case "media:repeat":
		if f.mediaMgr != nil {
			f.mediaMgr.CycleRepeat()
		}
	case "media:mute":
		if f.mediaMgr != nil {
			f.mediaMgr.ToggleMute()
		}
	case "media:micmute":
		if f.mediaMgr != nil {
			f.mediaMgr.ToggleMicMute()
		}
	case "media:seek":
		f.applySeekAt(mx)
	case "media:vol":
		f.applyVolAt(mx, false)
	case "media:micvol":
		f.applyMicVolAt(mx, false)
	case "media:settings":
		f.Hide()
		if f.onOpenSettings != nil {
			f.onOpenSettings()
		}
	case "media:batteries":
		mon := f.anchorMonH
		f.Hide()
		if f.onOpenBattery != nil {
			f.onOpenBattery(mon)
		}
	}
}

func (f *MediaFlyout) handleKeyDown(vk uintptr) {
	ctrl, _, shift, _ := currentModifierFlags()
	f.handleKeyDownWithMods(vk, ctrl, shift)
}

func (f *MediaFlyout) handleKeyDownWithMods(vk uintptr, ctrl, shift bool) {
	switch vk {
	case vkEscape:
		f.Hide()
	case vkSpace:
		if f.mediaMgr != nil {
			f.mediaMgr.TogglePlayPause()
		}
	case vkLeft:
		if f.mediaMgr == nil {
			return
		}
		sn := f.mediaMgr.Snapshot()
		if sn.Active == nil {
			return
		}
		if ctrl {
			if sn.Active.CanPrev {
				f.mediaMgr.Prev()
			}
			return
		}
		if sn.Active.CanSeek && sn.Active.Duration > 0 {
			pos := sn.Active.LivePosition(time.Now()) - 5*time.Second
			if pos < 0 {
				pos = 0
			}
			f.mediaMgr.Seek(pos)
		}
	case vkRight:
		if f.mediaMgr == nil {
			return
		}
		sn := f.mediaMgr.Snapshot()
		if sn.Active == nil {
			return
		}
		if ctrl {
			if sn.Active.CanNext {
				f.mediaMgr.Next()
			}
			return
		}
		if sn.Active.CanSeek && sn.Active.Duration > 0 {
			pos := sn.Active.LivePosition(time.Now()) + 5*time.Second
			if pos > sn.Active.Duration {
				pos = sn.Active.Duration
			}
			f.mediaMgr.Seek(pos)
		}
	case vkUp:
		if f.mediaMgr != nil {
			sn := f.mediaMgr.Snapshot()
			f.mediaMgr.SetVolume(sn.Volume + 0.05)
		}
	case vkDown:
		if f.mediaMgr != nil {
			sn := f.mediaMgr.Snapshot()
			f.mediaMgr.SetVolume(sn.Volume - 0.05)
		}
	case 'M':
		if f.mediaMgr == nil {
			return
		}
		if shift {
			f.mediaMgr.ToggleMicMute()
		} else {
			f.mediaMgr.ToggleMute()
		}
	case 'S':
		if f.mediaMgr != nil {
			sn := f.mediaMgr.Snapshot()
			if sn.Active != nil && sn.Active.CanShuffle {
				f.mediaMgr.ToggleShuffle()
			}
		}
	case 'R':
		if f.mediaMgr != nil {
			sn := f.mediaMgr.Snapshot()
			if sn.Active != nil && sn.Active.CanRepeat {
				f.mediaMgr.CycleRepeat()
			}
		}
	}
	if f.hwnd != 0 && f.IsVisible() {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func mediaFlyoutWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	f := activeMediaFlyout
	if f == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}

	switch msg {
	case wmEraseBkgnd:
		return 1
	case wmActivate:
		if uint32(wParam&0xFFFF) == waInactive {
			f.Hide()
		}
		return 0
	case wmKeyDown:
		f.handleKeyDown(wParam)
		return 0
	case wmMouseMove:
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
		f.lastMouseX = mx
		f.lastMouseY = my
		if !f.tracking {
			tme := trackMouseEventStruct{
				CbSize:    uint32(unsafe.Sizeof(trackMouseEventStruct{})),
				DwFlags:   tmeLeave,
				HwndTrack: hwnd,
			}
			procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			f.tracking = true
		}
		if f.dragTarget == "vol" {
			if f.applyVolAt(mx, true) {
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
		if f.dragTarget == "micvol" {
			if f.applyMicVolAt(mx, true) {
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
		if f.dragTarget == "seek" {
			if f.previewSeekAt(mx) {
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
		if f.dragTarget == "appvol" {
			if f.applyAppVolAt(f.dragAppKey, f.dragAppRect, mx, true) {
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
		hit := f.hitTest(mx, my)
		wantSeekHover := hit == "media:seek" && f.seekRect.W > 1
		seekChanged := false
		if wantSeekHover {
			frac := clamp01((mx - f.seekRect.X) / f.seekRect.W)
			if !f.seekHoverActive || f.seekHoverFrac != frac {
				f.seekHoverActive = true
				f.seekHoverFrac = frac
				f.seekHoverX = mx
				seekChanged = true
			}
		} else if f.seekHoverActive {
			f.seekHoverActive = false
			seekChanged = true
		}
		if hit != f.hoverID || seekChanged {
			f.hoverID = hit
			if strings.HasPrefix(hit, "mascot:") {
				f.hoverStartTick = f.eqTick // begin the single greeting hop cleanly from frame 0
			}
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmSetCursor:
		if f.hoverID != "" {
			c, _, _ := procLoadCursorW.Call(0, idcHand)
			procSetCursor.Call(c)
			return 1
		}
		c, _, _ := procLoadCursorW.Call(0, idcArrow)
		procSetCursor.Call(c)
		return 1
	case wmMouseLeave:
		f.tracking = false
		if f.hoverID != "" || f.pressedID != "" || f.seekHoverActive {
			f.hoverID = ""
			f.pressedID = ""
			f.seekHoverActive = false
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmLButtonDown:
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
		hit := f.hitTest(mx, my)
		if hit == "media:vol" {
			f.dragTarget = "vol"
			f.lastDragVal = -1
			procSetCapture.Call(hwnd)
			f.applyVolAt(mx, false)
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
		if hit == "media:micvol" {
			f.dragTarget = "micvol"
			f.lastDragVal = -1
			procSetCapture.Call(hwnd)
			f.applyMicVolAt(mx, false)
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
		if hit == "media:seek" {
			f.dragTarget = "seek"
			f.lastDragVal = -1
			procSetCapture.Call(hwnd)
			f.previewSeekAt(mx)
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
		if strings.HasPrefix(hit, "media:appvol:") {
			var idx int
			if _, err := fmt.Sscanf(hit, "media:appvol:%d", &idx); err == nil && idx >= 0 && idx < len(f.appKeys) && idx < len(f.appVolRects) {
				f.dragTarget = "appvol"
				f.dragAppKey = f.appKeys[idx]
				f.dragAppRect = f.appVolRects[idx]
				f.lastDragVal = -1
				procSetCapture.Call(hwnd)
				f.applyAppVolAt(f.dragAppKey, f.dragAppRect, mx, false)
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
		}
		switch hit {
		case "media:prev", "media:play", "media:next", "media:shuffle", "media:repeat", "media:focus":
			f.pressedID = hit
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmCaptureChanged:
		if f.dragTarget != "" || f.pressedID != "" || f.seekPreviewActive {
			f.dragTarget = ""
			f.dragAppKey = ""
			f.pressedID = ""
			f.lastDragVal = -1
			f.seekPreviewActive = false
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmLButtonUp:
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
		wasPressed := f.pressedID != ""
		f.pressedID = ""
		if f.dragTarget != "" {
			if f.dragTarget == "vol" {
				f.applyVolAt(mx, false)
			} else if f.dragTarget == "micvol" {
				f.applyMicVolAt(mx, false)
			} else if f.dragTarget == "seek" {
				f.applySeekAt(mx)
				f.seekPreviewActive = false
			} else if f.dragTarget == "appvol" {
				f.applyAppVolAt(f.dragAppKey, f.dragAppRect, mx, false)
			}
			procReleaseCapture.Call()
			f.dragTarget = ""
			f.dragAppKey = ""
			f.lastDragVal = -1
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
		hit := f.hitTest(mx, my)
		if hit != "" {
			f.handleClick(hit, mx)
			procInvalidateRect.Call(hwnd, 0, 0)
		} else if wasPressed {
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmMouseWheel:
		delta := int16((wParam >> 16) & 0xFFFF)
		// Scroll expanded Outputs/Mixer list when pointer is over the list and it overflows
		if f.panelMode != mediaPanelClosed && f.maxListScroll > 0 && (hitArea{R: f.listViewport}).contains(f.lastMouseX, f.lastMouseY) {
			step := mediaOutRowHLog * f.scale
			if f.panelMode == mediaPanelMixer {
				step = mediaMixerRowHLog * f.scale
			}
			if delta < 0 {
				f.listScrollY += step
			} else {
				f.listScrollY -= step
			}
			if f.listScrollY < 0 {
				f.listScrollY = 0
			}
			if f.listScrollY > f.maxListScroll {
				f.listScrollY = f.maxListScroll
			}
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
		if f.mediaMgr != nil {
			sn := f.mediaMgr.Snapshot()
			step := float32(0.05)
			if delta < 0 {
				step = -step
			}
			f.mediaMgr.SetVolume(sn.Volume + step)
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmTimer:
		switch wParam {
		case timerMediaFlyoutAnim:
			f.stepOpenAnimation()
		case timerMediaFlyoutTick:
			if f.IsVisible() {
				if f.isVinylMode() {
					f.vinylSubTick++
					if f.vinylSubTick%3 == 0 {
						f.eqTick++
					}
					playing := false
					if f.mediaMgr != nil {
						sn := f.mediaMgr.Snapshot()
						playing = sn.HasMedia() && sn.Active != nil && sn.Active.Status == media.StatusPlaying
					}
					f.vinyl.step(playing, time.Now())
				} else {
					f.eqTick++
				}
				procInvalidateRect.Call(hwnd, 0, 0)
			}
		}
		return 0
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var rc rect
			procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			w := int(rc.Right - rc.Left)
			h := int(rc.Bottom - rc.Top)
			if w > 0 && h > 0 {
				if f.backbuf == nil || f.backbuf.w != w || f.backbuf.h != h {
					f.releaseBackbuf()
					f.backbuf = newCanvas(hdc, w, h)
				}
				if f.backbuf != nil {
					var sn media.Snapshot
					if f.mediaMgr != nil {
						sn = f.mediaMgr.Snapshot()
					}
					var devs []battery.DeviceBattery
					if f.battMgr != nil {
						devs, _ = f.battMgr.Snapshot()
					}
					f.renderToCanvas(f.backbuf, sn, devs, isEffectiveAppsLightTheme(f.cfg))
					f.backbuf.BlitTo(hdc)
				}
			}
			procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
