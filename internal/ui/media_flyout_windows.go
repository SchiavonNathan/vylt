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
	mediaFlyoutWidthLog  float32 = 364
	mediaFlyoutHeightLog float32 = 414
	timerMediaFlyoutTick         = 30
	timerMediaFlyoutAnim         = 31

	mediaPanelClosed  = 0
	mediaPanelOutputs = 1
	mediaPanelMixer   = 2

	mediaOutRowHLog       float32 = 34
	mediaOutMaxVisRows            = 5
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

	scale          float32
	hitAreas       []hitArea
	hoverID        string
	tracking       bool
	lastHideTime   time.Time
	anchorX        int32
	anchorY        int32
	anchorMonH     uintptr
	lastWinH       int32
	seekRect       rectF
	volRect        rectF
	dragTarget     string // "", "seek", "vol", "appvol"
	dragAppKey     string
	dragAppRect    rectF
	lastDragVal    float32
	backbuf        *canvas
	eqTick         int
	sessionIDs     []string
	outputIDs      []string
	appKeys        []string
	appVolRects    []rectF

	// Expandable section inside Audio Output card: Outputs Dropdown or Per-App Volume Mixer
	panelMode     int
	listScrollY   float32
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
	if pal.thematic && pal.windowBorder.A > 0 {
		bdrCol = uint32(pal.windowBorder.R) | uint32(pal.windowBorder.G)<<8 | uint32(pal.windowBorder.B)<<16
	}
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&bdrCol)), 4)
}

func (f *MediaFlyout) RefreshTheme() {
	if f == nil {
		return
	}
	f.applyDWMStyling()
	if f.IsVisible() {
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
	procShowWindow.Call(f.hwnd, swHide)
	f.lastHideTime = time.Now()
	f.hoverID = ""
	f.dragTarget = ""
	f.dragAppKey = ""
	f.lastDragVal = -1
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

	x = f.anchorX - w/2
	y = f.anchorY - h - gap
	margin := int32(12 * s)
	if x < wa.Left+margin {
		x = wa.Left + margin
	}
	if x+w > wa.Right-margin {
		x = wa.Right - margin - w
	}
	if y < wa.Top+margin {
		y = wa.Top + margin
	}
	if y+h > wa.Bottom-margin {
		y = wa.Bottom - margin - h
	}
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
	procSetTimer.Call(f.hwnd, timerMediaFlyoutTick, 250, 0)
}

func (f *MediaFlyout) RefreshUI() {
	if f != nil && f.IsVisible() {
		if f.panelMode != mediaPanelClosed && f.mediaMgr != nil {
			f.resizeInPlace(f.mediaMgr.Snapshot())
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *MediaFlyout) expandedSectionHeightLog(sn media.Snapshot) (listVisH float32, totalContentH float32) {
	switch f.panelMode {
	case mediaPanelOutputs:
		n := len(sn.Outputs)
		if n <= 0 {
			return 36, 36
		}
		totalContentH = float32(n) * mediaOutRowHLog
		visRows := n
		if visRows > mediaOutMaxVisRows {
			visRows = mediaOutMaxVisRows
		}
		return float32(visRows) * mediaOutRowHLog, totalContentH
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
	f.appKeys = f.appKeys[:0]
	f.appVolRects = f.appVolRects[:0]
	f.listViewport = rectF{}
	f.maxListScroll = 0

	pal := flyoutPaletteForTheme(effectiveThemePref(f.cfg), lightTheme, false)
	tr := i18n.T()
	c.Clear(pal.bg)

	padX := 14 * s
	cardW := w - padX*2
	headerH := 46 * s
	footerH := 38 * s
	footY := h - footerH

	// === 1. HEADER (46px): Vylt Logo + Multimídia | Session chips + Settings ===
	logoSz := 16 * s
	c.DrawVyltLogo(padX+2*s, (headerH-logoSz)/2, logoSz, pal.logoColor, pal.logoColor)
	c.DrawUIText(tr.MediaTitle, padX+logoSz+8*s, 0, 108*s, headerH, 13.5*s, fwBold, pal.fg, dtLeft)

	// Settings gear button (rightmost)
	cfgSz := 26 * s
	cfgR := rectF{X: w - padX - cfgSz, Y: (headerH - cfgSz) / 2, W: cfgSz, H: cfgSz}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "media:settings", R: cfgR})
	if f.hoverID == "media:settings" {
		c.FillRoundedRect(cfgR.X, cfgR.Y, cfgR.W, cfgR.H, 7*s, pal.hoverBg)
	}
	c.DrawGearIcon(cfgR.X+cfgR.W/2, cfgR.Y+cfgR.H/2, 6.2*s, pal.btnIconColor)

	// Session switcher pills (up to 2 sessions shown cleanly in header)
	chipRight := cfgR.X - 6*s
	maxChips := len(sn.Sessions)
	if maxChips > 2 {
		maxChips = 2
	}
	for i := maxChips - 1; i >= 0; i-- {
		sess := sn.Sessions[i]
		lbl := sess.AppName
		if len([]rune(lbl)) > 10 {
			lbl = string([]rune(lbl)[:9]) + "…"
		}
		cw := c.MeasureUIText(lbl, 10.2*s, fwSemibold) + 16*s
		if cw < 48*s {
			cw = 48 * s
		}
		if cw > 86*s {
			cw = 86 * s
		}
		ch := 22 * s
		cr := rectF{X: chipRight - cw, Y: (headerH - ch) / 2, W: cw, H: ch}
		if cr.X < padX+118*s {
			break
		}
		idx := len(f.sessionIDs)
		f.sessionIDs = append(f.sessionIDs, sess.ID)
		id := fmt.Sprintf("media:sess:%d", idx)
		f.hitAreas = append(f.hitAreas, hitArea{ID: id, R: cr})

		isActive := sn.Active != nil && sn.Active.ID == sess.ID
		if isActive {
			fillC, bdrC := settingsAccentTint(pal)
			c.FillRoundedRect(cr.X, cr.Y, cr.W, cr.H, ch/2, fillC)
			c.StrokeRoundedRect(cr.X, cr.Y, cr.W, cr.H, ch/2, 1*s, bdrC)
			c.DrawUIText(lbl, cr.X, cr.Y, cr.W, cr.H, 10.2*s, fwSemibold, pal.accent, dtCenter)
		} else {
			bg := pal.chipBg
			if f.hoverID == id {
				bg = pal.hoverBg
			}
			c.FillRoundedRect(cr.X, cr.Y, cr.W, cr.H, ch/2, bg)
			c.DrawUIText(lbl, cr.X, cr.Y, cr.W, cr.H, 10.2*s, fwMedium, pal.muted, dtCenter)
		}
		chipRight = cr.X - 5*s
	}

	// === 2. HERO NOW PLAYING CARD (186px) WITH ALBUM-ART ADAPTIVE GLOW ===
	curY := headerH + 4*s
	heroH := 186 * s
	hasActive := sn.HasMedia() && sn.Active != nil
	playing := hasActive && sn.Active.Status == media.StatusPlaying
	now := time.Now()

	hPad := 15 * s
	covSz := 62 * s
	covX := padX + hPad
	covY := curY + 15*s

	heroAccent := pal.accent
	heroOnAccent := pal.onAccent
	hasAlbumGlow := false
	var rawAlbumCol rgba
	if !pal.thematic && hasActive && sn.Active.Thumb != nil {
		if col, ok := ExtractAlbumAccentCached(sn.Active.ThumbKey, sn.Active.Thumb); ok {
			rawAlbumCol = col
			heroAccent, heroOnAccent = tuneAlbumAccent(col, false)
			hasAlbumGlow = true
		}
	}

	if hasAlbumGlow {
		// Subtle horizontal base tint + creamy radial ambient glow emanating from the album cover
		heroLeft := blendRGB(pal.heroBg, rawAlbumCol, 0.16)
		c.FillRoundedRectGradH(padX, curY, cardW, heroH, pal.heroRadius*s, heroLeft, pal.heroBg)
		c.FillRoundedRectAmbientGlow(
			padX, curY, cardW, heroH, pal.heroRadius*s,
			covX+covSz*0.55, covY+covSz*0.55, cardW*0.76,
			heroAccent, 0.24,
		)
		heroBdr := rgbaCol(heroAccent.R, heroAccent.G, heroAccent.B, 78)
		if pal.light {
			heroBdr = blendRGB(pal.heroBorder, heroAccent, 0.25)
		}
		c.StrokeRoundedRect(padX, curY, cardW, heroH, pal.heroRadius*s, pal.heroBorderWidth*s, heroBdr)
	} else {
		c.FillRoundedRect(padX, curY, cardW, heroH, pal.heroRadius*s, pal.heroBg)
		c.StrokeRoundedRect(padX, curY, cardW, heroH, pal.heroRadius*s, pal.heroBorderWidth*s, pal.heroBorder)
	}

	if hasActive && sn.Active.Thumb != nil {
		if hasAlbumGlow {
			// Soft colored halo behind album cover
			c.FillRoundedRect(covX-2*s, covY-2*s, covSz+4*s, covSz+4*s, 13*s, rgbaCol(heroAccent.R, heroAccent.G, heroAccent.B, 42))
		}
		c.DrawRoundedNRGBA(sn.Active.Thumb, covX, covY, covSz, covSz, 11*s)
	} else {
		c.DrawFallbackAlbumArt(covX, covY, covSz, 11*s, heroAccent)
	}

	// Status pill + Title + Artist/Album
	metaX := covX + covSz + 13*s
	metaW := padX + cardW - hPad - metaX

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
	c.DrawMediaEqualizer(metaX+7*s, covY+5*s, 9*s, f.eqTick, playing, statusCol)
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
	c.DrawUIText(title, metaX, covY+23*s, metaW, 21*s, 15.2*s, fwBold, pal.heroFg, dtLeft)
	c.DrawUIText(sub, metaX, covY+44*s, metaW, 17*s, 11.2*s, fwRegular, pal.heroMuted, dtLeft)

	// Interactive Seekbar / Timeline
	seekX := padX + hPad
	seekW := cardW - hPad*2
	seekY := curY + 94*s
	f.seekRect = rectF{X: seekX, Y: seekY - 6*s, W: seekW, H: 18 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "media:seek", R: f.seekRect})

	trackH := 4 * s
	c.FillRoundedRect(seekX, seekY, seekW, trackH, trackH/2, pal.heroTrack)
	var prog float32
	elapsedStr, durStr := "0:00", "0:00"
	if hasActive {
		prog = sn.Active.Progress(now)
		elapsedStr = media.FormatDuration(sn.Active.LivePosition(now))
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
	knobX := seekX + seekW*prog
	knobR := 4.8 * s
	if f.hoverID == "media:seek" || f.dragTarget == "seek" {
		knobR = 5.8 * s
	}
	c.FillCircle(knobX, seekY+trackH/2, knobR, rgb(255, 255, 255))
	c.StrokeCircle(knobX, seekY+trackH/2, knobR, 1.8*s, heroAccent)

	c.DrawUIText(elapsedStr, seekX, seekY+8*s, 60*s, 14*s, 10*s, fwMedium, pal.heroMuted, dtLeft)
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

	f.hitAreas = append(f.hitAreas,
		hitArea{ID: "media:shuffle", R: shufR},
		hitArea{ID: "media:prev", R: prevR},
		hitArea{ID: "media:play", R: playR},
		hitArea{ID: "media:next", R: nextR},
		hitArea{ID: "media:repeat", R: repR},
	)

	shufCol := pal.heroMuted
	if hasActive && sn.Active.Shuffle {
		shufCol = heroAccent
	}
	if f.hoverID == "media:shuffle" {
		c.FillCircle(shufR.X+shufR.W/2, shufR.Y+shufR.H/2, shufR.W/2, rgbaCol(255, 255, 255, 20))
	}
	c.DrawMediaShuffleIcon(shufR.X+6.5*s, shufR.Y+6.5*s, 15*s, shufCol)

	if f.hoverID == "media:prev" {
		c.FillCircle(prevR.X+prevR.W/2, prevR.Y+prevR.H/2, prevR.W/2, rgbaCol(255, 255, 255, 22))
	}
	c.DrawMediaPrevIcon(prevR.X+6.5*s, prevR.Y+6.5*s, 17*s, pal.heroFg)

	playBg := heroAccent
	if f.hoverID == "media:play" {
		playBg = blendRGB(heroAccent, rgb(255, 255, 255), 0.16)
	}
	c.FillCircle(playR.X+playR.W/2, playR.Y+playR.H/2, playR.W/2, playBg)
	if playing {
		c.DrawMediaPauseIcon(playR.X+10.5*s, playR.Y+10.5*s, 17*s, heroOnAccent)
	} else {
		c.DrawMediaPlayIcon(playR.X+11*s, playR.Y+10.5*s, 17*s, heroOnAccent)
	}

	if f.hoverID == "media:next" {
		c.FillCircle(nextR.X+nextR.W/2, nextR.Y+nextR.H/2, nextR.W/2, rgbaCol(255, 255, 255, 22))
	}
	c.DrawMediaNextIcon(nextR.X+6.5*s, nextR.Y+6.5*s, 17*s, pal.heroFg)

	repCol := pal.heroMuted
	repOne := false
	if hasActive && sn.Active.Repeat != media.RepeatNone {
		repCol = heroAccent
		repOne = sn.Active.Repeat == media.RepeatTrack
	}
	if f.hoverID == "media:repeat" {
		c.FillCircle(repR.X+repR.W/2, repR.Y+repR.H/2, repR.W/2, rgbaCol(255, 255, 255, 20))
	}
	c.DrawMediaRepeatIcon(repR.X+6.5*s, repR.Y+6.5*s, 15*s, repOne, repCol)

	// === 3. AUDIO OUTPUT, VOLUME, FULL OUTPUT DROPDOWN & PER-APP MIXER CARD ===
	curY += heroH + 12*s
	visListHLog, totalListHLog := f.expandedSectionHeightLog(sn)
	outCardH := float32(116) * s
	if f.panelMode != mediaPanelClosed {
		outCardH += (10 + visListHLog + 8) * s
	}
	c.FillRoundedRect(padX, curY, cardW, outCardH, pal.cardRadius*s, pal.cardBg)
	c.StrokeRoundedRect(padX, curY, cardW, outCardH, pal.cardRadius*s, pal.borderWidth*s, pal.cardBorder)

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

	// Right-side Live Vylt Battery Chip when matched to a tracked audio peripheral!
	batRight := padX + cardW - cPad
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
		c.FillRoundedRect(bx, by, bw, bh, bh/2, rgbaCol(bCol.R, bCol.G, bCol.B, 34))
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

	// Dual Action Pills Row: [ Outputs Dropdown (N) v ] | [ App Mixer (N) v ]
	btnY := curY + 80*s
	btnH := 26 * s
	btnGap := 8 * s
	availBtnW := cardW - cPad*2
	eachBtnW := (availBtnW - btnGap) / 2

	outBtnR := rectF{X: padX + cPad, Y: btnY, W: eachBtnW, H: btnH}
	mixBtnR := rectF{X: outBtnR.X + eachBtnW + btnGap, Y: btnY, W: eachBtnW, H: btnH}
	f.hitAreas = append(f.hitAreas,
		hitArea{ID: "media:toggle_outputs", R: outBtnR},
		hitArea{ID: "media:toggle_mixer", R: mixBtnR},
	)

	// Outputs Dropdown Toggle Pill
	outOpen := f.panelMode == mediaPanelOutputs
	outLbl := fmt.Sprintf(tr.MediaOutputsBtnFmt, len(sn.Outputs))
	outFg := pal.fg
	if outOpen {
		fillC, bdrC := settingsAccentTint(pal)
		c.FillRoundedRect(outBtnR.X, outBtnR.Y, outBtnR.W, outBtnR.H, 8*s, fillC)
		c.StrokeRoundedRect(outBtnR.X, outBtnR.Y, outBtnR.W, outBtnR.H, 8*s, 1*s, bdrC)
		outFg = pal.accent
	} else {
		bg := pal.chipBg
		if f.hoverID == "media:toggle_outputs" {
			bg = pal.hoverBg
		}
		c.FillRoundedRect(outBtnR.X, outBtnR.Y, outBtnR.W, outBtnR.H, 8*s, bg)
		outFg = pal.chipFg
	}
	c.DrawDeviceIcon(devType, outBtnR.X+9*s, outBtnR.Y+6.5*s, 13*s, outFg)
	c.DrawUIText(outLbl, outBtnR.X+26*s, outBtnR.Y, outBtnR.W-46*s, outBtnR.H, 10.6*s, fwSemibold, outFg, dtLeft)
	c.DrawMediaChevron(outBtnR.X+outBtnR.W-13*s, outBtnR.Y+outBtnR.H/2, 9*s, outOpen, outFg)

	// Per-App Mini Mixer Toggle Pill
	mixOpen := f.panelMode == mediaPanelMixer
	mixLbl := fmt.Sprintf(tr.MediaMixerBtnFmt, len(sn.AppSessions))
	mixFg := pal.fg
	if mixOpen {
		fillC, bdrC := settingsAccentTint(pal)
		c.FillRoundedRect(mixBtnR.X, mixBtnR.Y, mixBtnR.W, mixBtnR.H, 8*s, fillC)
		c.StrokeRoundedRect(mixBtnR.X, mixBtnR.Y, mixBtnR.W, mixBtnR.H, 8*s, 1*s, bdrC)
		mixFg = pal.accent
	} else {
		bg := pal.chipBg
		if f.hoverID == "media:toggle_mixer" {
			bg = pal.hoverBg
		}
		c.FillRoundedRect(mixBtnR.X, mixBtnR.Y, mixBtnR.W, mixBtnR.H, 8*s, bg)
		mixFg = pal.chipFg
	}
	c.DrawMediaSlidersIcon(mixBtnR.X+9*s, mixBtnR.Y+6*s, 14*s, mixFg)
	c.DrawUIText(mixLbl, mixBtnR.X+27*s, mixBtnR.Y, mixBtnR.W-47*s, mixBtnR.H, 10.6*s, fwSemibold, mixFg, dtLeft)
	c.DrawMediaChevron(mixBtnR.X+mixBtnR.W-13*s, mixBtnR.Y+mixBtnR.H/2, 9*s, mixOpen, mixFg)

	// Expandable Section: ALL Audio Outputs Dropdown OR Per-App Volume Mixer
	if f.panelMode != mediaPanelClosed {
		sepY := btnY + btnH + 9*s
		c.FillRect(padX+cPad, sepY, cardW-cPad*2, 1, pal.hairline)

		listTop := sepY + 5*s
		listH := visListHLog * s
		f.listViewport = rectF{X: padX + 6*s, Y: listTop, W: cardW - 12*s, H: listH}

		maxSc := (totalListHLog - visListHLog) * s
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
		case mediaPanelOutputs:
			rowH := mediaOutRowHLog * s
			startIdx := int(f.listScrollY/rowH + 0.5)
			if startIdx < 0 {
				startIdx = 0
			}
			endIdx := startIdx + mediaOutMaxVisRows
			if endIdx > len(sn.Outputs) {
				endIdx = len(sn.Outputs)
			}
			for i := startIdx; i < endIdx; i++ {
				out := sn.Outputs[i]
				ry := listTop + float32(i-startIdx)*rowH
				idx := len(f.outputIDs)
				f.outputIDs = append(f.outputIDs, out.ID)
				id := fmt.Sprintf("media:out:%d", idx)
				rr := rectF{X: rowX, Y: ry + 1*s, W: rowW, H: rowH - 2*s}
				f.hitAreas = append(f.hitAreas, hitArea{ID: id, R: rr})

				if out.IsDefault {
					fillC, bdrC := settingsAccentTint(pal)
					c.FillRoundedRect(rr.X, rr.Y, rr.W, rr.H, 8*s, fillC)
					c.StrokeRoundedRect(rr.X, rr.Y, rr.W, rr.H, 8*s, 1*s, bdrC)
				} else if f.hoverID == id {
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
				}
				c.DrawDeviceIcon(oType, rr.X+8*s, rr.Y+(rr.H-14*s)/2, 14*s, icCol)

				rightEdge := rr.X + rr.W - 8*s
				if out.IsDefault {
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

				dispName := strings.TrimSpace(out.Name)
				if dispName == "" {
					dispName = out.ShortName
				}
				lblX := rr.X + 28*s
				c.DrawUIText(dispName, lblX, rr.Y, rightEdge-lblX, rr.H, 10.8*s, txtWeight, txtCol, dtLeft)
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
			sbX := padX + cardW - cPad + 2*s
			sbW := 3 * s
			thumbH := max32(18*s, listH*(visListHLog/totalListHLog))
			thumbY := listTop + (listH-thumbH)*(f.listScrollY/maxSc)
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
	if strings.HasPrefix(id, "media:out:") {
		var idx int
		if _, err := fmt.Sscanf(id, "media:out:%d", &idx); err == nil && idx >= 0 && idx < len(f.outputIDs) {
			if f.mediaMgr != nil {
				f.mediaMgr.SetOutput(f.outputIDs[idx])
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
	case "media:toggle_outputs":
		f.togglePanelMode(mediaPanelOutputs)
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
	case "media:seek":
		f.applySeekAt(mx)
	case "media:vol":
		f.applyVolAt(mx, false)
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
		switch wParam {
		case vkEscape:
			f.Hide()
		case vkSpace:
			if f.mediaMgr != nil {
				f.mediaMgr.TogglePlayPause()
			}
		}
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
		if f.dragTarget == "seek" {
			f.applySeekAt(mx)
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
		if f.dragTarget == "appvol" {
			if f.applyAppVolAt(f.dragAppKey, f.dragAppRect, mx, true) {
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
		hit := f.hitTest(mx, my)
		if hit != f.hoverID {
			f.hoverID = hit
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
		if f.hoverID != "" {
			f.hoverID = ""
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
		if hit == "media:seek" {
			f.dragTarget = "seek"
			f.lastDragVal = -1
			procSetCapture.Call(hwnd)
			f.applySeekAt(mx)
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
		return 0
	case wmCaptureChanged:
		if f.dragTarget != "" {
			f.dragTarget = ""
			f.dragAppKey = ""
			f.lastDragVal = -1
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmLButtonUp:
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
		if f.dragTarget != "" {
			if f.dragTarget == "vol" {
				f.applyVolAt(mx, false)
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
				f.eqTick++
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
