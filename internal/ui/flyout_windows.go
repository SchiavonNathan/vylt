//go:build windows

package ui

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/autostart"
	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/i18n"
	"vylt/internal/updater"
)

const (
	flyoutWidth         float32 = 364
	flyoutHeaderH       float32 = 48
	flyoutFooterH       float32 = 38
	flyoutListPadTop    float32 = 4
	flyoutListPadBot    float32 = 8
	flyoutHeroH         float32 = 90
	flyoutTileH         float32 = 110
	flyoutTileGap       float32 = 10
	detailLogicalHeight float32 = 508
	flyoutRowH          float32 = 56
	flyoutDetailH       float32 = 108
	flyoutRowGap        float32 = 2
	flyoutRowPitch      float32 = flyoutRowH + flyoutRowGap

	mfPopup = 0x00000010

	vkTab    = 0x09
	vkReturn = 0x0D
	vkEscape = 0x1B
	vkSpace  = 0x20
	vkLeft   = 0x25
	vkUp     = 0x26
	vkRight  = 0x27
	vkDown   = 0x28
	vkF5     = 0x74
)

var (
	modUser32  = syscall.NewLazyDLL("user32.dll")
	modGdi32   = syscall.NewLazyDLL("gdi32.dll")
	modDwmapi  = syscall.NewLazyDLL("dwmapi.dll")
	modShell32 = syscall.NewLazyDLL("shell32.dll")
	modKernel  = syscall.NewLazyDLL("kernel32.dll")

	procRegisterClassExW              = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW               = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW                = modUser32.NewProc("DefWindowProcW")
	procShowWindow                    = modUser32.NewProc("ShowWindow")
	procUpdateWindow                  = modUser32.NewProc("UpdateWindow")
	procSetWindowPos                  = modUser32.NewProc("SetWindowPos")
	procSetForegroundWindow           = modUser32.NewProc("SetForegroundWindow")
	procInvalidateRect                = modUser32.NewProc("InvalidateRect")
	procBeginPaint                    = modUser32.NewProc("BeginPaint")
	procEndPaint                      = modUser32.NewProc("EndPaint")
	procGetClientRect                 = modUser32.NewProc("GetClientRect")
	procSystemParametersInfoW         = modUser32.NewProc("SystemParametersInfoW")
	procLoadCursorW                   = modUser32.NewProc("LoadCursorW")
	procSetCursor                     = modUser32.NewProc("SetCursor")
	procTrackMouseEvent               = modUser32.NewProc("TrackMouseEvent")
	procGetDpiForWindow               = modUser32.NewProc("GetDpiForWindow")
	procSetProcessDpiAwarenessContext = modUser32.NewProc("SetProcessDpiAwarenessContext")
	procIsWindowVisible               = modUser32.NewProc("IsWindowVisible")
	procPostMessageW                  = modUser32.NewProc("PostMessageW")
	procPostQuitMessage               = modUser32.NewProc("PostQuitMessage")
	procDestroyIcon                   = modUser32.NewProc("DestroyIcon")
	procCreatePopupMenu               = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW                   = modUser32.NewProc("AppendMenuW")
	procTrackPopupMenu                = modUser32.NewProc("TrackPopupMenu")
	procDestroyMenu                   = modUser32.NewProc("DestroyMenu")
	procGetCursorPos                  = modUser32.NewProc("GetCursorPos")
	procRegisterWindowMessageW        = modUser32.NewProc("RegisterWindowMessageW")
	procGetMessageW                   = modUser32.NewProc("GetMessageW")
	procTranslateMessage              = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW              = modUser32.NewProc("DispatchMessageW")
	procSetTimer                      = modUser32.NewProc("SetTimer")
	procKillTimer                     = modUser32.NewProc("KillTimer")

	procCreateCompatibleDC = modGdi32.NewProc("CreateCompatibleDC")
	procSelectObject       = modGdi32.NewProc("SelectObject")
	procBitBlt             = modGdi32.NewProc("BitBlt")
	procDeleteObject       = modGdi32.NewProc("DeleteObject")
	procDeleteDC           = modGdi32.NewProc("DeleteDC")

	procDwmSetWindowAttribute       = modDwmapi.NewProc("DwmSetWindowAttribute")
	procDwmExtendFrameIntoClientArea = modDwmapi.NewProc("DwmExtendFrameIntoClientArea")
	procShellNotifyIconW            = modShell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW         = modShell32.NewProc("ShellExecuteW")
	procGetModuleHandleW      = modKernel.NewProc("GetModuleHandleW")
)

const (
	wsPopup       = 0x80000000
	wsExTopmost   = 0x00000008
	wsExToolWin   = 0x00000080
	csHRedraw     = 0x0002
	csVRedraw     = 0x0001
	swHide        = 0
	swShow        = 5
	swpNoActivate = 0x0010
	swpShowWindow = 0x0040
	hwndTopmost   = ^uintptr(0) // -1

	wmNull         = 0x0000
	wmDestroy      = 0x0002
	wmPaint        = 0x000F
	wmClose        = 0x0010
	wmActivate     = 0x0006
	wmEraseBkgnd   = 0x0014
	wmKeyDown      = 0x0100
	wmMouseMove    = 0x0200
	wmLButtonUp    = 0x0202
	wmRButtonUp    = 0x0205
	wmMouseWheel   = 0x020A
	wmMouseLeave   = 0x02A3
	wmSetCursor    = 0x0020
	wmTimer        = 0x0113
	wmDeviceChange = 0x0219
	wmApp          = 0x8000

	waInactive = 0

	spiGetWorkArea = 0x0030
	srcCopy        = 0x00CC0020
	tmeLeave       = 0x00000002

	idcArrow = 32512
	idcHand  = 32649

	dwmwaUseImmersiveDarkMode   = 20
	dwmwaWindowCornerPreference = 33
	dwmwaBorderColor            = 34
	dwmwaSystemBackdropType     = 38
	dwmwcpRound                 = 2
	dwmsbtTransientWindow       = 3 // Windows 11 Flyout Acrylic backdrop
	dwmwaColorDefault           = 0xFFFFFFFF
)

type dwmMargins struct {
	Left, Right, Top, Bottom int32
}

type rect struct {
	Left, Top, Right, Bottom int32
}

type rectF struct {
	X, Y, W, H float32
}

type point struct {
	X, Y int32
}

type paintStruct struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     rect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type trackMouseEventStruct struct {
	CbSize      uint32
	DwFlags     uint32
	HwndTrack   uintptr
	DwHoverTime uint32
}

type hitArea struct {
	ID string
	R  rectF
}

func (h hitArea) contains(x, y float32) bool {
	return x >= h.R.X && x <= h.R.X+h.R.W && y >= h.R.Y && y <= h.R.Y+h.R.H
}

type Flyout struct {
	hwnd            uintptr
	hInstance       uintptr
	mgr             *battery.Manager
	cfg             *config.Store
	onQuit          func()
	onToggleWidget  func()
	onWidgetRefresh func()
	onHide          func()
	onCheckUpdate   func()
	onApplyUpdate   func()
	onThemeChanged  func()
	updateChecking  bool
	updateChecked   bool
	updatePhase     string
	updateProgress  int
	updateRelease   *updater.ReleaseInfo
	scale           float32
	hitAreas        []hitArea
	hoverID         string
	tracking        bool
	suppressHide    bool
	lastHideTime    time.Time
	scrollY         float32
	maxScrollY      float32
	refreshing          bool
	settingsMode        bool
	settingsTab         int
	settingsHiddenView  bool
	settingsHiddenCache []battery.HiddenDeviceInfo
	acrylicEnabled      bool
	expandedID      string
	focusIdx        int
	anchorMonitorH  uintptr

	// Drag-to-reorder 2x2 Bento card state
	dragRow    int
	dragTarget int
	dragStartX float32
	dragStartY float32
	dragMoved  bool
	tileRects  map[int]rectF

	// Windows 11 smooth open animation (slide + fade ~120ms)
	animActive  bool
	animStart   time.Time
	animTargetX int32
	animTargetY int32
	animSlidePx int32

	// Inline Nordic Bento rename state (inside Device Details screen)
	renamingID   string
	renameBuf    []rune
	renameCursor int
	renameBlink  bool
}

var activeFlyout *Flyout

func newFlyout(hInstance uintptr, mgr *battery.Manager, cfg *config.Store, onQuit, onToggleWidget, onWidgetRefresh func()) (*Flyout, error) {
	f := &Flyout{
		hInstance:       hInstance,
		mgr:             mgr,
		cfg:             cfg,
		onQuit:          onQuit,
		onToggleWidget:  onToggleWidget,
		onWidgetRefresh: onWidgetRefresh,
		scale:           1.0,
		focusIdx:        -1,
		dragRow:         -1,
		dragTarget:      -1,
	}
	activeFlyout = f

	className, _ := syscall.UTF16PtrFromString("VyltFlyoutWnd")
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(flyoutWndProc),
		HInstance:     hInstance,
		HCursor:       cursor,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title, _ := syscall.UTF16PtrFromString("Vylt")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 304, 280,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW flyout failed: %w", err)
	}
	f.hwnd = hwnd
	f.applyWin11Styling()
	return f, nil
}

func (f *Flyout) applyWin11Styling() {
	light := isEffectiveAppsLightTheme(f.cfg)
	dark := int32(1)
	if light {
		dark = 0
	}
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)

	round := int32(dwmwcpRound)
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&round)), 4)

	// Let Windows 11 draw its native rounded specular border & shadow over our crisp solid Nordic Bento surface
	defBdr := uint32(dwmwaColorDefault)
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&defBdr)), 4)
	f.acrylicEnabled = false
}

func (f *Flyout) RefreshTheme() {
	f.applyWin11Styling()
	if f.IsVisible() {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *Flyout) updateScale() {
	if procGetDpiForWindow.Find() == nil {
		dpi, _, _ := procGetDpiForWindow.Call(f.hwnd)
		if dpi >= 96 {
			f.scale = float32(dpi) / 96.0
			return
		}
	}
	f.scale = 1.0
}

func (f *Flyout) IsVisible() bool {
	r, _, _ := procIsWindowVisible.Call(f.hwnd)
	return r != 0
}

func (f *Flyout) Toggle() {
	f.ToggleOnMonitor(0)
}

func (f *Flyout) ToggleOnMonitor(hMon uintptr) {
	if f.IsVisible() {
		f.Hide()
		return
	}
	if time.Since(f.lastHideTime) < 220*time.Millisecond {
		return
	}
	f.anchorMonitorH = hMon
	f.Show()
}

func (f *Flyout) Show() {
	f.cancelInlineRename()
	f.settingsMode = false
	f.settingsHiddenView = false
	f.expandedID = ""
	f.scrollY = 0
	f.focusIdx = -1
	f.hoverID = ""
	tx, ty := f.repositionAndResize(false)
	f.startOpenAnimation(tx, ty)
}

func (f *Flyout) ShowSettings() {
	f.cancelInlineRename()
	f.settingsMode = true
	f.settingsTab = settingsTabGeneral
	f.settingsHiddenView = false
	f.scrollY = 0
	f.focusIdx = -1
	f.hoverID = ""
	tx, ty := f.repositionAndResize(false)
	f.startOpenAnimation(tx, ty)
}

func (f *Flyout) Hide() {
	f.stopOpenAnimation()
	f.cancelInlineRename()
	if f.IsVisible() {
		procShowWindow.Call(f.hwnd, swHide)
		f.lastHideTime = time.Now()
		f.hoverID = ""
		f.focusIdx = -1
		if f.onHide != nil {
			f.onHide()
		}
	}
}

func (f *Flyout) SetUpdateState(checking, checked bool, rel *updater.ReleaseInfo) {
	f.updateChecking = checking
	f.updateChecked = checked
	f.updateRelease = rel
	if checking {
		f.updatePhase = "checking"
	} else if f.updatePhase == "checking" {
		f.updatePhase = ""
	}
	if f.IsVisible() && f.settingsMode {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *Flyout) SetUpdateProgress(phase string, pct int) {
	f.updatePhase = phase
	f.updateProgress = pct
	if phase != "checking" {
		f.updateChecking = false
	}
	if f.IsVisible() && f.settingsMode {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *Flyout) RefreshUI() {
	f.refreshing = false
	if f.IsVisible() {
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func flyoutDesiredHeight(numDevices int) (totalLogicalH float32, maxScrollLogical float32) {
	return flyoutDesiredHeightEx(numDevices, false)
}

func flyoutDesiredHeightEx(numDevices int, hasExpanded bool) (totalLogicalH float32, maxScrollLogical float32) {
	if hasExpanded && numDevices > 0 {
		return detailLogicalHeight, 0
	}
	var bodyH float32
	if numDevices == 0 {
		bodyH = 84
	} else {
		bodyH = flyoutHeroH
		rem := numDevices - 1
		if rem > 0 {
			gridRows := (rem + 1) / 2
			bodyH += flyoutTileGap + float32(gridRows)*flyoutTileH + float32(gridRows-1)*flyoutTileGap
		}
	}

	totalLogicalH = flyoutHeaderH + flyoutListPadTop + bodyH + flyoutListPadBot + flyoutFooterH
	maxLogicalH := float32(540)
	if totalLogicalH > maxLogicalH {
		maxScrollLogical = totalLogicalH - maxLogicalH
		totalLogicalH = maxLogicalH
	}
	return totalLogicalH, maxScrollLogical
}

func (f *Flyout) repositionAndResize(activate bool) (int32, int32) {
	f.updateScale()
	s := f.scale
	devices, _ := f.mgr.Snapshot()

	var wa rect
	gotWA := false
	if f.anchorMonitorH != 0 {
		var mi monitorInfo
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		if ok, _, _ := procGetMonitorInfoW.Call(f.anchorMonitorH, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			wa = mi.RcWork
			gotWA = true
		}
	}
	if !gotWA {
		procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	}

	width := int32(flyoutWidth * s)
	var totalLogicalH, maxScrollLog float32
	if f.settingsMode {
		maxAvailLog := float32(wa.Bottom-wa.Top)/s - 28
		if maxAvailLog < 360 {
			maxAvailLog = 360
		}
		desiredH, extraScroll := settingsDesiredHeight(f.settingsTab, f.settingsHiddenView, f.cfg.HiddenCount())
		if desiredH > maxAvailLog {
			totalLogicalH = maxAvailLog
			maxScrollLog = extraScroll + (desiredH - maxAvailLog)
		} else {
			totalLogicalH = desiredH
			maxScrollLog = extraScroll
		}
	} else {
		hasExp := false
		if f.expandedID != "" {
			for _, d := range devices {
				if d.ID == f.expandedID {
					hasExp = true
					break
				}
			}
		}
		totalLogicalH, maxScrollLog = flyoutDesiredHeightEx(len(devices), hasExp)
	}
	f.maxScrollY = maxScrollLog * s
	if f.maxScrollY == 0 {
		f.scrollY = 0
	} else if f.scrollY > f.maxScrollY {
		f.scrollY = f.maxScrollY
	}
	height := int32(totalLogicalH * s)

	margin := int32(12 * s)
	x := wa.Right - width - margin
	y := wa.Bottom - height - margin
	if x < wa.Left+margin {
		x = wa.Left + margin
	}
	if y < wa.Top+margin {
		y = wa.Top + margin
	}

	flags := uintptr(swpShowWindow)
	if !activate {
		flags = swpNoActivate
	}
	procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(width), uintptr(height), flags)
	return x, y
}

func (f *Flyout) paint() {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(f.hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer procEndPaint.Call(f.hwnd, uintptr(unsafe.Pointer(&ps)))

	var rc rect
	procGetClientRect.Call(f.hwnd, uintptr(unsafe.Pointer(&rc)))
	w := int(rc.Right - rc.Left)
	h := int(rc.Bottom - rc.Top)
	if w <= 0 || h <= 0 {
		return
	}

	c := newCanvas(hdc, w, h)
	if c == nil {
		return
	}
	defer c.Close()

	devices, lastScan := f.mgr.Snapshot()
	cCfg := f.cfg.Get()
	light := isEffectiveAppsLightTheme(f.cfg)
	if f.settingsMode {
		f.renderSettingsToCanvas(c, cCfg, autostart.IsEnabled(), f.mgr.HiddenDevices(), light)
	} else {
		f.renderToCanvas(c, devices, lastScan, light)
	}
	if f.acrylicEnabled {
		c.PremultiplyAlpha()
	}
	c.BlitTo(hdc)
}

func quietMeta(d battery.DeviceBattery, now time.Time) string {
	tr := i18n.T()
	if sub := battery.FormatSubBatteries(d.SubBatteries); sub != "" {
		return sub
	}
	since := battery.FormatSinceCharge(d.LastChargedAt, now)
	switch d.State {
	case battery.StateCharging:
		return tr.Charging
	case battery.StateFull:
		return tr.Full
	case battery.StateDischarging:
		if since != "" {
			return since
		}
		return tr.InUse
	case battery.StateSleeping:
		if d.LastKnown >= 0 {
			if since != "" {
				return tr.Standby + " · " + since
			}
			return tr.Standby
		}
		return tr.InStandby
	case battery.StateOffline:
		if d.LastKnown >= 0 {
			if since != "" {
				return tr.Offline + " · " + since
			}
			return tr.Offline
		}
		return tr.PoweredOff
	default:
		if d.Note != "" {
			return d.Note
		}
		return tr.NoReading
	}
}

// pickHeroIndex chooses which device sits in the top Hero card:
// - If the user clicked a device (expandedID), that device is shown in the Hero card with action pills.
// - Otherwise, the lowest-battery active device is highlighted (05A "MENOR BATERIA").
func (f *Flyout) pickHeroIndex(devices []battery.DeviceBattery) (idx int, isExpanded bool) {
	if len(devices) == 0 {
		return -1, false
	}
	if f.expandedID != "" {
		for i, d := range devices {
			if d.ID == f.expandedID {
				return i, true
			}
		}
	}
	bestIdx := 0
	bestLvl := 101
	for i, d := range devices {
		lvl := d.EffectiveLevel()
		if lvl >= 0 && lvl < bestLvl {
			bestLvl = lvl
			bestIdx = i
		}
	}
	return bestIdx, false
}

func bentoTileBadge(d battery.DeviceBattery, pal uiPalette, tr i18n.Strings) (string, rgba) {
	if len(d.SubBatteries) > 0 {
		return "TWS", pal.success
	}
	switch d.State {
	case battery.StateCharging:
		return tr.Charging, pal.accent
	case battery.StateFull:
		if i18n.Current() == i18n.LangPT {
			return "Cheio", pal.success
		}
		return "Full", pal.success
	case battery.StateSleeping:
		return tr.Standby, pal.muted
	case battery.StateOffline:
		return tr.Offline, pal.muted
	default:
		if d.EffectiveLevel() >= 0 && d.EffectiveLevel() <= 15 {
			return tr.InUse, pal.critical
		}
		if d.Level < 0 && d.LastKnown < 0 {
			return tr.NoReading, pal.muted
		}
		return tr.InUse, pal.muted
	}
}

func bentoTileSub(d battery.DeviceBattery, now time.Time, tr i18n.Strings) string {
	_ = now
	switch d.State {
	case battery.StateCharging:
		if d.Connection != "" {
			return tr.Charging + " · " + d.Connection
		}
		return tr.Charging
	case battery.StateFull:
		return tr.Full
	case battery.StateSleeping:
		return tr.Standby
	case battery.StateOffline:
		return tr.Offline
	default:
		if d.Connection != "" {
			return d.Connection
		}
		if d.Protocol != "" {
			return d.Protocol
		}
		return tr.InUse
	}
}

// renderToCanvas draws the Nordic Bento 05A layout:
// warm ceramic light (or charcoal dark) shell, full-width dark contrast Hero card with sparkline
// and thick pill bar, 2x2 modular elevated Bento tiles with zero emojis, and crisp top icon buttons.
func (f *Flyout) renderToCanvas(c *canvas, devices []battery.DeviceBattery, lastScan time.Time, lightTheme bool) {
	s := f.scale
	if s <= 0 {
		s = 1.0
	}
	w := float32(c.w)
	h := float32(c.h)
	f.hitAreas = f.hitAreas[:0]
	if f.tileRects == nil {
		f.tileRects = make(map[int]rectF)
	} else {
		for k := range f.tileRects {
			delete(f.tileRects, k)
		}
	}

	pal := flyoutPalette(lightTheme, f.acrylicEnabled)
	tr := i18n.T()
	c.Clear(pal.bg)

	padX := 14 * s
	contentW := w - padX*2
	headerH := flyoutHeaderH * s
	footerH := flyoutFooterH * s
	listTop := headerH + flyoutListPadTop*s
	listBottom := h - footerH

	refNow := lastScan
	if refNow.IsZero() {
		refNow = time.Now()
	}

	// If a specific device is selected, render its dedicated full Device Details screen
	if f.expandedID != "" {
		for i, dev := range devices {
			if dev.ID == f.expandedID {
				f.renderDeviceDetailScreen(c, i, dev, lastScan, lightTheme)
				return
			}
		}
	}

	// === BODY: ULTRA-CLEAN HERO CARD + 2x2 MODULAR BENTO TILES ===
	if len(devices) == 0 {
		emptyR := rectF{X: padX, Y: listTop + 4*s, W: contentW, H: 76 * s}
		c.FillRoundedRect(emptyR.X, emptyR.Y, emptyR.W, emptyR.H, 16*s, pal.cardBg)
		c.StrokeRoundedRect(emptyR.X, emptyR.Y, emptyR.W, emptyR.H, 16*s, 1*s, pal.cardBorder)
		c.DrawUIText(tr.NoDevices, emptyR.X, emptyR.Y, emptyR.W, emptyR.H, 12.5*s, fwRegular, pal.muted, dtCenter)
	} else {
		heroIdx, _ := f.pickHeroIndex(devices)
		heroDev := devices[heroIdx]
		heroH := flyoutHeroH * s
		curY := listTop - f.scrollY

		// 1) Full-width Clean Hero Card (no ETA, no voltage, no last-charge clutter)
		heroR := rectF{X: padX, Y: curY, W: contentW, H: heroH}
		f.tileRects[heroIdx] = heroR
		if curY+heroH >= headerH && curY <= listBottom {
			f.renderHeroCard(c, heroIdx, heroDev, heroR, refNow, pal, tr)
		}
		curY += heroH + flyoutTileGap*s

		// 2) Remaining devices in 2x2 modular Bento grid
		var gridIdxs []int
		for i := range devices {
			if i != heroIdx {
				gridIdxs = append(gridIdxs, i)
			}
		}

		gap := flyoutTileGap * s
		tileH := flyoutTileH * s
		for pos := 0; pos < len(gridIdxs); pos += 2 {
			isSingleRow := pos+1 >= len(gridIdxs)
			if isSingleRow {
				// Odd trailing tile spans full width for a balanced Bento grid with no empty hole
				tileR := rectF{X: padX, Y: curY, W: contentW, H: tileH}
				f.tileRects[gridIdxs[pos]] = tileR
				if curY+tileH >= headerH && curY <= listBottom {
					f.renderBentoTile(c, gridIdxs[pos], devices[gridIdxs[pos]], tileR, refNow, pal, tr)
				}
			} else {
				colW := (contentW - gap) / 2
				leftR := rectF{X: padX, Y: curY, W: colW, H: tileH}
				rightR := rectF{X: padX + colW + gap, Y: curY, W: colW, H: tileH}
				f.tileRects[gridIdxs[pos]] = leftR
				f.tileRects[gridIdxs[pos+1]] = rightR
				if curY+tileH >= headerH && curY <= listBottom {
					f.renderBentoTile(c, gridIdxs[pos], devices[gridIdxs[pos]], leftR, refNow, pal, tr)
					f.renderBentoTile(c, gridIdxs[pos+1], devices[gridIdxs[pos+1]], rightR, refNow, pal, tr)
				}
			}
			curY += tileH + gap
		}
	}

	// === HEADER (48px): Vylt Logo + Title + Active Chip | Refresh & Settings Squircle Buttons ===
	c.ClearRect(0, 0, w, headerH, pal.bg)
	logoSz := 18 * s
	logoCol := pal.fg
	c.DrawVyltLogo(padX+2*s, (headerH-logoSz)/2, logoSz, logoCol, logoCol)
	c.DrawUIText("Vylt", padX+logoSz+9*s, 0, 42*s, headerH, 14.5*s, fwBold, pal.fg, dtLeft)

	if len(devices) > 0 {
		cntTxt := fmt.Sprintf(tr.ActiveCountFmt, len(devices))
		c.DrawUIText(cntTxt, padX+logoSz+48*s, 1*s, 96*s, headerH, 11*s, fwMedium, pal.muted, dtLeft)
	}

	btnSz := 28 * s
	btnY := (headerH - btnSz) / 2
	cfgR := rectF{X: w - padX - btnSz, Y: btnY, W: btnSz, H: btnSz}
	refR := rectF{X: cfgR.X - 6*s - btnSz, Y: btnY, W: btnSz, H: btnSz}
	f.hitAreas = append(f.hitAreas,
		hitArea{ID: "refresh", R: refR},
		hitArea{ID: "config", R: cfgR},
	)

	// Refresh squircle button
	refBg := pal.cardBg
	refCol := pal.muted
	if f.hoverID == "refresh" {
		refBg = pal.hoverBg
		refCol = pal.fg
	}
	if f.refreshing {
		refCol = pal.accent
	}
	c.FillRoundedRect(refR.X, refR.Y, refR.W, refR.H, 8*s, refBg)
	c.StrokeRoundedRect(refR.X, refR.Y, refR.W, refR.H, 8*s, 1*s, pal.cardBorder)
	if !c.DrawFluentGlyph(glyphRefresh, refR.X, refR.Y, refR.W, refR.H, 12.5*s, refCol) {
		rcx := refR.X + refR.W/2
		rcy := refR.Y + refR.H/2
		rr := 5 * s
		c.DrawArc(rcx, rcy, rr, -55, 290, 1.4*s, refCol)
	}

	// Settings squircle button
	cfgBg := pal.cardBg
	cfgCol := pal.muted
	if f.hoverID == "config" {
		cfgBg = pal.hoverBg
		cfgCol = pal.fg
	}
	c.FillRoundedRect(cfgR.X, cfgR.Y, cfgR.W, cfgR.H, 8*s, cfgBg)
	c.StrokeRoundedRect(cfgR.X, cfgR.Y, cfgR.W, cfgR.H, 8*s, 1*s, pal.cardBorder)
	if !c.DrawFluentGlyph(glyphSettings, cfgR.X, cfgR.Y, cfgR.W, cfgR.H, 12.5*s, cfgCol) {
		c.DrawGearIcon(cfgR.X+cfgR.W/2, cfgR.Y+cfgR.H/2, 5*s, cfgCol)
	}

	// === MINIMAL ARCHITECTURAL FOOTER (38px) ===
	footY := h - footerH
	c.ClearRect(0, footY, w, footerH, pal.bg)

	exitR := rectF{X: w - padX - 44*s, Y: footY + 5*s, W: 44 * s, H: 28 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "exit", R: exitR})

	c.DrawUIText(tr.FooterHint, padX+2*s, footY, w-padX*2-52*s, footerH, 10.5*s, fwRegular, pal.muted, dtLeft)

	exitCol := pal.muted
	if f.hoverID == "exit" {
		c.FillRoundedRect(exitR.X, exitR.Y, exitR.W, exitR.H, 6*s, pal.dangerBg)
		exitCol = pal.critical
	}
	c.DrawUIText(tr.Quit, exitR.X, exitR.Y, exitR.W-4*s, exitR.H, 11*s, fwSemibold, exitCol, dtRight)
}

func (f *Flyout) renderHeroCard(c *canvas, idx int, dev battery.DeviceBattery, r rectF, now time.Time, pal uiPalette, tr i18n.Strings) {
	s := f.scale
	rowID := fmt.Sprintf("row:%d", idx)
	f.hitAreas = append(f.hitAreas, hitArea{ID: rowID, R: r})

	c.FillRoundedRect(r.X, r.Y, r.W, r.H, 16*s, pal.heroBg)
	bdrCol := pal.heroBorder
	bdrW := 1.1 * s
	if f.dragMoved && f.dragTarget == idx && f.dragRow != idx {
		bdrCol = pal.accent
		bdrW = 2.0 * s
	} else if f.focusIdx == idx {
		bdrCol = pal.spark
	}
	c.StrokeRoundedRect(r.X, r.Y, r.W, r.H, 16*s, bdrW, bdrCol)

	inX := r.X + 14*s
	inW := r.W - 28*s

	effLvl := dev.EffectiveLevel()
	sparkW := 86 * s
	sparkH := 38 * s
	sparkX := r.X + r.W - 14*s - sparkW
	sparkY := r.Y + 17*s
	leftW := sparkX - inX - 8*s

	// Top kicker row: tiny monochrome device icon + MENOR BATERIA + subtle monochrome brand seal
	kickerY := r.Y + 11*s
	c.DrawFluentDeviceIcon(dev.Type, inX-1*s, kickerY, 14*s, 11*s, pal.spark)
	kickerW := c.MeasureUIText(tr.LowestBattery, 9.5*s, fwBold)
	c.DrawUIText(tr.LowestBattery, inX+17*s, kickerY-1*s, kickerW+4*s, 15*s, 9.5*s, fwBold, pal.heroMuted, dtLeft)
	if brand := f.resolveDeviceBrand(dev); brand.ID != battery.BrandUnknown {
		sealX := inX + 17*s + kickerW + 7*s
		sealH := 16 * s
		avail := (inX + leftW) - sealX
		showText := c.MeasureBrandSeal(brand, sealH, s, true) <= avail
		if showText || avail >= sealH {
			c.DrawBrandSeal(brand, sealX, kickerY-1.5*s, sealH, s, showText, pal.heroPillBg, pal.heroBorder, pal.heroPillFg)
		}
	}

	// Main title: "Device Name · 20%" matching the Figma 05A/05C mockup, keeping "%"" always visible
	titleSize := 14.5 * s
	if effLvl >= 0 {
		pctSuffix := fmt.Sprintf(" · %d%%", effLvl)
		fullTitle := dev.Name + pctSuffix
		if c.MeasureUIText(fullTitle, titleSize, fwBold) <= leftW {
			c.DrawUIText(fullTitle, inX, r.Y+28*s, leftW, 22*s, titleSize, fwBold, pal.heroFg, dtLeft)
		} else {
			pctW := c.MeasureUIText(pctSuffix, titleSize, fwBold) + 2*s
			nameW := leftW - pctW
			if nameW < 40*s {
				nameW = 40 * s
			}
			c.DrawUIText(dev.Name, inX, r.Y+28*s, nameW, 22*s, titleSize, fwBold, pal.heroFg, dtLeft)
			c.DrawUIText(pctSuffix, inX+nameW, r.Y+28*s, pctW, 22*s, titleSize, fwBold, pal.heroFg, dtLeft)
		}
	} else {
		c.DrawUIText(dev.Name, inX, r.Y+28*s, leftW, 22*s, titleSize, fwBold, pal.heroFg, dtLeft)
	}

	// Clean minimal subtitle: connection / status only (zero ETA "~Xh", zero voltage, zero "Carga há Xd")
	subTxt := bentoTileSub(dev, now, tr)
	c.DrawUIText(subTxt, inX, r.Y+49*s, leftW, 16*s, 10.5*s, fwRegular, pal.heroMuted, dtLeft)

	// Right-side discharge sparkline curve with gradient fill + glowing dot (05A/05C mockup)
	sparkCol := pal.spark
	if dev.State == battery.StateCharging {
		sparkCol = pal.accent
	} else if effLvl >= 0 && effLvl <= 15 {
		sparkCol = pal.critical
	}
	c.DrawHeroSparkline(dev.DischargeTrace, effLvl, dev.State == battery.StateCharging, sparkX, sparkY, sparkW, sparkH, 2.2*s, sparkCol)

	// Thick 5.5px rounded pill progress bar
	barY := r.Y + 71*s
	barH := 5.5 * s
	barCol := pal.spark
	switch {
	case dev.State == battery.StateFull:
		barCol = pal.success
	case dev.State == battery.StateCharging:
		barCol = pal.accent
	case dev.Level < 0 || dev.State == battery.StateSleeping || dev.State == battery.StateOffline:
		barCol = pal.sleepBar
	case effLvl <= 15:
		barCol = pal.critical
	case effLvl <= 35:
		barCol = pal.caution
	}
	c.FillRoundedRect(inX, barY, inW, barH, barH/2, pal.heroTrack)
	if effLvl > 0 {
		fillW := inW * (float32(effLvl) / 100.0)
		if fillW < barH {
			fillW = barH
		}
		c.FillRoundedRect(inX, barY, fillW, barH, barH/2, barCol)
	}
}

// renderDeviceDetailScreen renders a dedicated, spacious Nordic Bento screen for a single selected device:
// full status hero, discharge sparkline curve, 2x2 telemetry cards, and a 3x2 grid of quick action buttons.
func (f *Flyout) renderDeviceDetailScreen(c *canvas, idx int, dev battery.DeviceBattery, lastScan time.Time, lightTheme bool) {
	s := f.scale
	if s <= 0 {
		s = 1.0
	}
	w := float32(c.w)
	h := float32(c.h)
	f.hitAreas = f.hitAreas[:0]
	if f.tileRects == nil {
		f.tileRects = make(map[int]rectF)
	} else {
		for k := range f.tileRects {
			delete(f.tileRects, k)
		}
	}

	pal := flyoutPalette(lightTheme, f.acrylicEnabled)
	tr := i18n.T()
	c.Clear(pal.bg)

	refNow := lastScan
	if refNow.IsZero() {
		refNow = time.Now()
	}

	padX := 14 * s
	contentW := w - padX*2
	headerH := flyoutHeaderH * s
	footerH := flyoutFooterH * s

	// === HEADER (48px): <- Voltar | Connection pill ===
	backR := rectF{X: padX - 4*s, Y: (headerH - 28*s) / 2, W: 112 * s, H: 28 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "det:back", R: backR})
	backCol := pal.muted
	if f.hoverID == "det:back" {
		c.FillRoundedRect(backR.X, backR.Y, backR.W, backR.H, 7*s, pal.hoverBg)
		backCol = pal.fg
	}
	if !c.DrawFluentGlyph(glyphBack, padX, backR.Y, 16*s, backR.H, 12.5*s, backCol) {
		ax := padX + 5*s
		ay := headerH / 2
		c.DrawLine(ax+4*s, ay-4*s, ax, ay, 1.4*s, backCol)
		c.DrawLine(ax, ay, ax+4*s, ay+4*s, 1.4*s, backCol)
	}
	c.DrawUIText(tr.Back, padX+22*s, 0, 96*s, headerH, 13.5*s, fwSemibold, pal.fg, dtLeft)

	rightEdge := w - padX
	if dev.Connection != "" {
		pillW := 74 * s
		pillH := 21 * s
		pillX := rightEdge - pillW
		pillY := (headerH - pillH) / 2
		c.FillRoundedRect(pillX, pillY, pillW, pillH, pillH/2, pal.chipBg)
		c.DrawUIText(dev.Connection, pillX+4*s, pillY, pillW-8*s, pillH, 10*s, fwSemibold, pal.muted, dtCenter)
		rightEdge = pillX - 6*s
	}
	brand := f.resolveDeviceBrand(dev)
	sealH := 21 * s
	sealY := (headerH - sealH) / 2
	if brand.ID != battery.BrandUnknown {
		sealW := c.MeasureBrandSeal(brand, sealH, s, true)
		if sealW <= rightEdge-(padX+104*s) {
			sealR := rectF{X: rightEdge - sealW, Y: sealY, W: sealW, H: sealH}
			f.hitAreas = append(f.hitAreas, hitArea{ID: "det:brand", R: sealR})
			sBg := pal.chipBg
			sBdr := pal.cardBorder
			if f.hoverID == "det:brand" {
				sBg = pal.hoverBg
				sBdr = pal.accent
			}
			c.DrawBrandSeal(brand, sealR.X, sealR.Y, sealH, s, true, sBg, sBdr, pal.chipFg)
		}
	} else {
		lbl := "+ " + tr.DetailBrand
		sealW := c.MeasureUIText(lbl, 9.8*s, fwSemibold) + 14*s
		if sealW <= rightEdge-(padX+104*s) {
			sealR := rectF{X: rightEdge - sealW, Y: sealY, W: sealW, H: sealH}
			f.hitAreas = append(f.hitAreas, hitArea{ID: "det:brand", R: sealR})
			sBg := pal.chipBg
			sBdr := pal.cardBorder
			sFg := pal.muted
			if f.hoverID == "det:brand" {
				sBg = pal.hoverBg
				sBdr = pal.accent
				sFg = pal.fg
			}
			c.FillRoundedRect(sealR.X, sealR.Y, sealR.W, sealR.H, 6*s, sBg)
			c.StrokeRoundedRect(sealR.X, sealR.Y, sealR.W, sealR.H, 6*s, 0.9*s, sBdr)
			c.DrawUIText(lbl, sealR.X, sealR.Y, sealR.W, sealR.H, 9.8*s, fwSemibold, sFg, dtCenter)
		}
	}

	curY := headerH + 4*s

	// === 1) HERO SUMMARY CARD (94px) ===
	heroH := 92 * s
	heroR := rectF{X: padX, Y: curY, W: contentW, H: heroH}
	c.FillRoundedRect(heroR.X, heroR.Y, heroR.W, heroR.H, 16*s, pal.heroBg)
	c.StrokeRoundedRect(heroR.X, heroR.Y, heroR.W, heroR.H, 16*s, 1*s, pal.heroBorder)

	hInX := heroR.X + 14*s
	hInW := heroR.W - 28*s
	effLvl := dev.EffectiveLevel()

	icSz := 38 * s
	c.FillRoundedRect(hInX, heroR.Y+14*s, icSz, icSz, 11*s, rgbaCol(255, 255, 255, 22))
	c.DrawFluentDeviceIcon(dev.Type, hInX+5*s, heroR.Y+19*s, icSz-10*s, 18*s, pal.heroFg)

	nameX := hInX + icSz + 11*s
	if f.renamingID == dev.ID {
		// Native Nordic Bento inline rename input + Save/Cancel icon pills inside the Hero card
		btnSz := 24 * s
		cancelR := rectF{X: hInX + hInW - btnSz, Y: heroR.Y + 14*s, W: btnSz, H: btnSz}
		saveR := rectF{X: cancelR.X - 5*s - btnSz, Y: heroR.Y + 14*s, W: btnSz, H: btnSz}
		inBoxR := rectF{X: nameX, Y: heroR.Y + 13*s, W: saveR.X - nameX - 6*s, H: 26 * s}
		f.hitAreas = append(f.hitAreas,
			hitArea{ID: "ren:save", R: saveR},
			hitArea{ID: "ren:cancel", R: cancelR},
		)

		c.FillRoundedRect(inBoxR.X, inBoxR.Y, inBoxR.W, inBoxR.H, 7*s, rgbaCol(0, 0, 0, 72))
		c.StrokeRoundedRect(inBoxR.X, inBoxR.Y, inBoxR.W, inBoxR.H, 7*s, 1.3*s, pal.accent)

		editStr := string(f.renameBuf)
		txtPad := 7 * s
		txtMaxW := inBoxR.W - txtPad*2
		c.DrawUIText(editStr, inBoxR.X+txtPad, inBoxR.Y, txtMaxW, inBoxR.H, 12.5*s, fwSemibold, pal.heroFg, dtLeft)
		if f.renameBlink {
			curPos := f.renameCursor
			if curPos > len(f.renameBuf) {
				curPos = len(f.renameBuf)
			}
			prefixW := c.MeasureUIText(string(f.renameBuf[:curPos]), 12.5*s, fwSemibold)
			caretX := inBoxR.X + txtPad + prefixW + 1*s
			if caretX > inBoxR.X+inBoxR.W-txtPad {
				caretX = inBoxR.X + inBoxR.W - txtPad
			}
			c.FillRect(caretX, inBoxR.Y+5*s, 1.4*s, inBoxR.H-10*s, pal.accent)
		}

		// Save pill (accent check)
		saveBg := pal.accent
		if f.hoverID == "ren:save" {
			saveBg = blendRGB(pal.accent, rgb(255, 255, 255), 0.16)
		}
		c.FillRoundedRect(saveR.X, saveR.Y, saveR.W, saveR.H, 7*s, saveBg)
		c.DrawCheckIcon(saveR.X+6*s, saveR.Y+6*s, 12*s, pal.onAccent)

		// Cancel pill (subtle X)
		canBg := pal.heroPillBg
		if f.hoverID == "ren:cancel" {
			canBg = pal.dangerBg
		}
		c.FillRoundedRect(cancelR.X, cancelR.Y, cancelR.W, cancelR.H, 7*s, canBg)
		cx := cancelR.X + cancelR.W/2
		cy := cancelR.Y + cancelR.H/2
		cr := 3.6 * s
		c.DrawLine(cx-cr, cy-cr, cx+cr, cy+cr, 1.4*s, pal.heroFg)
		c.DrawLine(cx+cr, cy-cr, cx-cr, cy+cr, 1.4*s, pal.heroFg)

		badgeTxt, badgeCol := bentoTileBadge(dev, pal, tr)
		c.DrawUIText(badgeTxt, nameX, heroR.Y+41*s, hInW-icSz-14*s, 15*s, 10.5*s, fwSemibold, badgeCol, dtLeft)
	} else {
		pctStr := "—"
		if effLvl >= 0 {
			pctStr = fmt.Sprintf("%d%%", effLvl)
		}
		pctW := 66 * s
		c.DrawUIText(pctStr, hInX+hInW-pctW, heroR.Y+14*s, pctW, 28*s, 22*s, fwBold, pal.heroFg, dtRight)

		nameW := (hInX + hInW - pctW - 6*s) - nameX
		c.DrawUIText(dev.Name, nameX, heroR.Y+14*s, nameW, 20*s, 14*s, fwBold, pal.heroFg, dtLeft)

		badgeTxt, badgeCol := bentoTileBadge(dev, pal, tr)
		c.DrawUIText(badgeTxt, nameX, heroR.Y+34*s, nameW, 16*s, 11*s, fwSemibold, badgeCol, dtLeft)
	}

	if len(dev.SubBatteries) > 0 {
		chipY := heroR.Y + heroH - 25*s
		chipH := 17 * s
		maxC := len(dev.SubBatteries)
		if maxC > 3 {
			maxC = 3
		}
		cg := 6 * s
		cw := (hInW - cg*float32(maxC-1)) / float32(maxC)
		cx := hInX
		for ci := 0; ci < maxC; ci++ {
			sb := dev.SubBatteries[ci]
			lbl := fmt.Sprintf("%s %d%%", sb.Label, sb.Level)
			cBg := rgbaCol(255, 255, 255, 24)
			cFg := pal.heroFg
			if sb.Charging {
				cBg = rgbaCol(pal.accent.R, pal.accent.G, pal.accent.B, 52)
				cFg = pal.accent
			}
			c.FillRoundedRect(cx, chipY, cw, chipH, 6*s, cBg)
			c.DrawUIText(lbl, cx, chipY, cw, chipH, 9.8*s, fwSemibold, cFg, dtCenter)
			cx += cw + cg
		}
	} else {
		barY := heroR.Y + heroH - 16*s
		barH := 6 * s
		barCol := pal.spark
		switch {
		case dev.State == battery.StateFull:
			barCol = pal.success
		case dev.State == battery.StateCharging:
			barCol = pal.accent
		case dev.Level < 0 || dev.State == battery.StateSleeping || dev.State == battery.StateOffline:
			barCol = pal.sleepBar
		case effLvl <= 15:
			barCol = pal.critical
		case effLvl <= 35:
			barCol = pal.caution
		}
		c.FillRoundedRect(hInX, barY, hInW, barH, barH/2, pal.heroTrack)
		if effLvl > 0 {
			fillW := hInW * (float32(effLvl) / 100.0)
			if fillW < barH {
				fillW = barH
			}
			c.FillRoundedRect(hInX, barY, fillW, barH, barH/2, barCol)
		}
	}
	curY += heroH + 10*s

	// === 2) DISCHARGE SPARKLINE CARD WITH TIME AXIS (92px) ===
	curveH := 92 * s
	curveR := rectF{X: padX, Y: curY, W: contentW, H: curveH}
	c.FillRoundedRect(curveR.X, curveR.Y, curveR.W, curveR.H, 14*s, pal.cardBg)
	c.StrokeRoundedRect(curveR.X, curveR.Y, curveR.W, curveR.H, 14*s, 1*s, pal.cardBorder)

	cInX := curveR.X + 12*s
	cInW := curveR.W - 24*s
	c.DrawUIText(tr.DetailCurveTitle, cInX, curveR.Y+8*s, cInW-132*s, 15*s, 10.5*s, fwSemibold, pal.muted, dtLeft)
	if len(dev.DischargeTrace) >= 2 {
		firstS := dev.DischargeTrace[0]
		lastS := dev.DischargeTrace[len(dev.DischargeTrace)-1]
		spanDur := lastS.Time.Sub(firstS.Time)
		spanTxt := fmt.Sprintf("%d%% -> %d%%", firstS.Level, lastS.Level)
		if durStr := formatTraceDuration(spanDur); durStr != "" {
			spanTxt += " · " + durStr
		}
		c.DrawUIText(spanTxt, cInX+cInW-148*s, curveR.Y+8*s, 148*s, 15*s, 10*s, fwSemibold, pal.fg, dtRight)
		c.DrawSparkline(cInX, curveR.Y+27*s, cInW, 40*s, dev.DischargeTrace, pal.spark, pal.hairline, 2.0*s)

		// Time axis labels (start, midpoint, end) directly below sparkline
		axisY := curveR.Y + 71*s
		axisH := 14 * s
		multiDay := spanDur >= 24*time.Hour
		fmtTick := func(t time.Time) string {
			lt := t.Local()
			if multiDay {
				return lt.Format("02/01 15:04")
			}
			return lt.Format("15:04")
		}
		c.DrawUIText(fmtTick(firstS.Time), cInX, axisY, 76*s, axisH, 9.5*s, fwMedium, pal.faint, dtLeft)
		if spanDur >= 10*time.Minute {
			midT := firstS.Time.Add(spanDur / 2)
			c.DrawUIText(fmtTick(midT), cInX+(cInW-76*s)/2, axisY, 76*s, axisH, 9.5*s, fwMedium, pal.faint, dtCenter)
		}
		c.DrawUIText(fmtTick(lastS.Time), cInX+cInW-76*s, axisY, 76*s, axisH, 9.5*s, fwMedium, pal.faint, dtRight)
	} else {
		c.DrawUIText(tr.DetailCollecting, cInX, curveR.Y+34*s, cInW, 42*s, 11*s, fwRegular, pal.faint, dtCenter)
	}
	curY += curveH + 10*s

	// === 3) 2x2 TELEMETRY BENTO CARDS ===
	tGap := 8 * s
	tColW := (contentW - tGap) / 2
	tCardH := 52 * s

	drawStatCard := func(x, y float32, label, value string) {
		c.FillRoundedRect(x, y, tColW, tCardH, 12*s, pal.cardBg)
		c.StrokeRoundedRect(x, y, tColW, tCardH, 12*s, 1*s, pal.cardBorder)
		c.DrawUIText(label, x+11*s, y+8*s, tColW-22*s, 14*s, 9.8*s, fwSemibold, pal.muted, dtLeft)
		if value == "" {
			value = "—"
		}
		c.DrawUIText(value, x+11*s, y+25*s, tColW-22*s, 19*s, 12.2*s, fwBold, pal.fg, dtLeft)
	}

	var drainParts []string
	if dev.DrainPctPerHr > 0.15 {
		drainParts = append(drainParts, fmt.Sprintf(tr.DetailDrainFmt, dev.DrainPctPerHr))
	}
	if eta := battery.FormatETA(dev.EstMinutes); eta != "" {
		drainParts = append(drainParts, eta)
	}
	drainVal := strings.Join(drainParts, " · ")
	if drainVal == "" && dev.State == battery.StateDischarging && dev.EffectiveLevel() >= 0 {
		drainVal = tr.DetailCalibrating
	}
	drawStatCard(padX, curY, tr.DetailConsumptionLbl, drainVal)

	sinceTxt := battery.FormatSinceCharge(dev.LastChargedAt, refNow)
	drawStatCard(padX+tColW+tGap, curY, tr.DetailLastChargeLbl, sinceTxt)
	curY += tCardH + tGap

	var voltParts []string
	if dev.VoltageMV > 0 {
		voltParts = append(voltParts, fmt.Sprintf("%.2f V", float64(dev.VoltageMV)/1000.0))
	}
	if age := formatConfirmedAge(dev.ConfirmedAt, refNow, tr); age != "" {
		voltParts = append(voltParts, age)
	}
	drawStatCard(padX, curY, tr.DetailTelemetryLbl, strings.Join(voltParts, " · "))

	protoTxt := dev.Protocol
	if len(dev.LinkedIDs) > 0 {
		if protoTxt != "" {
			protoTxt += " · " + tr.LinkedBadge
		} else {
			protoTxt = tr.LinkedBadge
		}
	}
	drawStatCard(padX+tColW+tGap, curY, tr.DetailProtocolLbl, protoTxt)
	curY += tCardH + 12*s

	// === 4) 3x2 QUICK ACTIONS BENTO GRID ===
	c.DrawUIText(tr.DetailActionsTitle, padX+2*s, curY, contentW, 15*s, 10.5*s, fwSemibold, pal.muted, dtLeft)
	curY += 18 * s

	type actBtn struct {
		id     string
		label  string
		active bool
		danger bool
	}
	barOn := f.cfg == nil || f.cfg.IsShownOnBar(dev.ID)
	alertLbl := tr.DetailAlert
	alertActive := false
	if f.cfg != nil {
		if f.cfg.IsAlertMuted(dev.ID) {
			alertLbl = tr.AlertMuted
			alertActive = true
		} else if ov, ok := f.cfg.Get().AlertOverrides[dev.ID]; ok && ov > 0 {
			alertLbl = fmt.Sprintf("%s %d%%", tr.DetailAlert, ov)
			alertActive = true
		}
	}
	linkLbl := tr.DetailLink
	linkActive := len(dev.LinkedIDs) > 0
	if linkActive {
		linkLbl = tr.DetailUnlink
	}

	btns := []actBtn{
		{id: fmt.Sprintf("act:bar:%d", idx), label: tr.DetailBar, active: barOn},
		{id: fmt.Sprintf("act:alert:%d", idx), label: alertLbl, active: alertActive},
		{id: fmt.Sprintf("act:icon:%d", idx), label: tr.DetailIcon},
		{id: fmt.Sprintf("act:rename:%d", idx), label: tr.DetailRename},
		{id: fmt.Sprintf("act:link:%d", idx), label: linkLbl, active: linkActive},
		{id: fmt.Sprintf("act:hide:%d", idx), label: tr.DetailHide, danger: true},
	}

	aGap := 7 * s
	aColW := (contentW - aGap*2) / 3
	aBtnH := 32 * s
	for i, b := range btns {
		col := i % 3
		row := i / 3
		bx := padX + float32(col)*(aColW+aGap)
		by := curY + float32(row)*(aBtnH+aGap)
		br := rectF{X: bx, Y: by, W: aColW, H: aBtnH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: b.id, R: br})

		bg := pal.cardBg
		bdr := pal.cardBorder
		fg := pal.fg
		if b.active {
			bg = rgbaCol(pal.accent.R, pal.accent.G, pal.accent.B, 28)
			bdr = rgbaCol(pal.accent.R, pal.accent.G, pal.accent.B, 100)
			fg = pal.accent
		}
		if f.hoverID == b.id {
			if b.danger {
				bg = pal.dangerBg
				bdr = pal.critical
				fg = pal.critical
			} else {
				bg = pal.hoverBg
			}
		}
		c.FillRoundedRect(br.X, br.Y, br.W, br.H, 10*s, bg)
		c.StrokeRoundedRect(br.X, br.Y, br.W, br.H, 10*s, 1*s, bdr)
		c.DrawUIText(b.label, br.X+3*s, br.Y, br.W-6*s, br.H, 11*s, fwSemibold, fg, dtCenter)
	}

	// === FOOTER (38px): Sair ===
	footY := h - footerH
	c.ClearRect(0, footY, w, footerH, pal.bg)
	exitR := rectF{X: w - padX - 44*s, Y: footY + 5*s, W: 44 * s, H: 28 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "exit", R: exitR})
	exitCol := pal.muted
	if f.hoverID == "exit" {
		c.FillRoundedRect(exitR.X, exitR.Y, exitR.W, exitR.H, 6*s, pal.dangerBg)
		exitCol = pal.critical
	}
	c.DrawUIText(tr.Quit, exitR.X, exitR.Y, exitR.W-4*s, exitR.H, 11*s, fwSemibold, exitCol, dtRight)
}

func (f *Flyout) renderBentoTile(c *canvas, idx int, dev battery.DeviceBattery, r rectF, now time.Time, pal uiPalette, tr i18n.Strings) {
	s := f.scale
	rowID := fmt.Sprintf("row:%d", idx)
	f.hitAreas = append(f.hitAreas, hitArea{ID: rowID, R: r})

	isHovered := f.hoverID == rowID
	isFocused := f.focusIdx == idx

	c.FillRoundedRect(r.X, r.Y, r.W, r.H, 15*s, pal.cardBg)
	if isHovered {
		c.FillRoundedRect(r.X, r.Y, r.W, r.H, 15*s, pal.hoverBg)
	}
	bdrCol := pal.cardBorder
	bdrW := 1.0 * s
	if f.dragMoved && f.dragTarget == idx && f.dragRow != idx {
		bdrCol = pal.accent
		bdrW = 2.0 * s
	} else if isFocused {
		bdrCol = pal.accent
		bdrW = 1.4 * s
	}
	c.StrokeRoundedRect(r.X, r.Y, r.W, r.H, 15*s, bdrW, bdrCol)

	inX := r.X + 12*s
	inW := r.W - 24*s
	effLvl := dev.EffectiveLevel()
	isSleep := dev.Level < 0 || dev.State == battery.StateSleeping || dev.State == battery.StateOffline

	// 1) Top row: squircle icon box (32x32) + monochrome brand seal + top-right large percentage & status
	boxSz := 32 * s
	boxY := r.Y + 11*s
	c.FillRoundedRect(inX, boxY, boxSz, boxSz, 10*s, pal.iconBoxBg)
	iconCol := pal.fg
	if isSleep {
		iconCol = pal.muted
	}
	c.DrawFluentDeviceIcon(dev.Type, inX+4*s, boxY+4*s, boxSz-8*s, 15*s, iconCol)

	pctStr := "—"
	if effLvl >= 0 {
		pctStr = fmt.Sprintf("%d%%", effLvl)
	}
	pctCol := pal.fg
	if isSleep {
		pctCol = pal.muted
	} else if effLvl >= 0 && effLvl <= 15 && dev.State == battery.StateDischarging {
		pctCol = pal.critical
	}
	badgeTxt, badgeCol := bentoTileBadge(dev, pal, tr)

	// Measure right-hand percentage + status width so brand seal never squeezes status labels
	pctNeedW := c.MeasureUIText(pctStr, 17*s, fwBold)
	badgeNeedW := c.MeasureUIText(badgeTxt, 9.8*s, fwSemibold)
	rightNeedW := max32(pctNeedW, badgeNeedW) + 4*s

	sealEndX := inX + boxSz
	if brand := f.resolveDeviceBrand(dev); brand.ID != battery.BrandUnknown {
		sealH := 20 * s
		sealX := inX + boxSz + 4.5*s
		sealY := boxY + (boxSz-sealH)/2
		sealFg := pal.chipFg
		if isSleep {
			sealFg = pal.muted
		}
		showLabel := r.W > 240*s
		availSealW := (inX + inW - rightNeedW) - sealX - 2*s
		wantW := c.MeasureBrandSeal(brand, sealH, s, showLabel)
		if wantW <= availSealW {
			sw := c.DrawBrandSeal(brand, sealX, sealY, sealH, s, showLabel, pal.chipBg, pal.cardBorder, sealFg)
			sealEndX = sealX + sw
		} else if availSealW >= 18*s {
			// Fit compactly inside remaining horizontal clearance without truncating status text
			c.FillRoundedRect(sealX, sealY, availSealW, sealH, 6*s, pal.chipBg)
			c.StrokeRoundedRect(sealX, sealY, availSealW, sealH, 6*s, 0.9*s, pal.cardBorder)
			c.DrawBrandIcon(brand.ID, sealX+3*s, sealY+3.5*s, availSealW-6*s, sealH-7*s, sealFg)
			sealEndX = sealX + availSealW
		}
	}

	rightX := sealEndX + 3*s
	rightW := (inX + inW) - rightX
	c.DrawUIText(pctStr, rightX, r.Y+9*s, rightW, 21*s, 17*s, fwBold, pctCol, dtRight)
	c.DrawUIText(badgeTxt, rightX, r.Y+29*s, rightW, 14*s, 9.8*s, fwSemibold, badgeCol, dtRight)

	// 2) Middle: Device name + concise subtitle
	c.DrawUIText(dev.Name, inX, r.Y+51*s, inW, 18*s, 12.2*s, fwSemibold, pal.fg, dtLeft)
	sub := bentoTileSub(dev, now, tr)
	c.DrawUIText(sub, inX, r.Y+68*s, inW, 15*s, 10*s, fwRegular, pal.muted, dtLeft)

	// 3) Bottom: either clean TWS sub-battery chips (zero emojis) OR thick 5.5px rounded pill bar
	if len(dev.SubBatteries) > 0 {
		chipY := r.Y + r.H - 23*s
		chipH := 16 * s
		maxChips := len(dev.SubBatteries)
		if maxChips > 3 {
			maxChips = 3
		}
		gap := 4 * s
		chipW := (inW - gap*float32(maxChips-1)) / float32(maxChips)
		cx := inX
		for ci := 0; ci < maxChips; ci++ {
			sb := dev.SubBatteries[ci]
			lbl := sb.Label
			if len([]rune(lbl)) > 2 {
				lbl = string([]rune(lbl)[:1])
			}
			valTxt := fmt.Sprintf("%s %d", lbl, sb.Level)
			cBg := pal.chipBg
			cFg := pal.chipFg
			if sb.Charging {
				cBg = rgbaCol(pal.accent.R, pal.accent.G, pal.accent.B, 34)
				cFg = pal.accent
			}
			c.FillRoundedRect(cx, chipY, chipW, chipH, 5*s, cBg)
			c.DrawUIText(valTxt, cx, chipY, chipW, chipH, 9*s, fwSemibold, cFg, dtCenter)
			cx += chipW + gap
		}
	} else {
		barH := 5.5 * s
		barY := r.Y + r.H - 15*s
		barCol := pal.neutralBar
		switch {
		case dev.State == battery.StateFull:
			barCol = pal.success
		case dev.State == battery.StateCharging:
			barCol = pal.accent
		case isSleep:
			barCol = pal.sleepBar
		case effLvl <= 15:
			barCol = pal.critical
		case effLvl <= 30:
			barCol = pal.caution
		}
		c.FillRoundedRect(inX, barY, inW, barH, barH/2, pal.track)
		if effLvl > 0 {
			fillW := inW * (float32(effLvl) / 100.0)
			if fillW < barH {
				fillW = barH
			}
			c.FillRoundedRect(inX, barY, fillW, barH, barH/2, barCol)
		}
	}
}

func formatTraceDuration(d time.Duration) string {
	if d < time.Minute {
		return ""
	}
	totalMin := int(d.Minutes())
	if totalMin < 60 {
		return fmt.Sprintf("%dm", totalMin)
	}
	hrs := totalMin / 60
	mins := totalMin % 60
	if hrs >= 24 {
		days := hrs / 24
		remH := hrs % 24
		if remH > 0 {
			return fmt.Sprintf("%dd %dh", days, remH)
		}
		return fmt.Sprintf("%dd", days)
	}
	if mins > 0 && hrs < 10 {
		return fmt.Sprintf("%dh %dm", hrs, mins)
	}
	return fmt.Sprintf("%dh", hrs)
}

func formatConfirmedAge(confirmedAt, now time.Time, tr i18n.Strings) string {
	if confirmedAt.IsZero() {
		return ""
	}
	d := now.Sub(confirmedAt)
	if d < 0 {
		d = 0
	}
	if d < 10*time.Second {
		return tr.DetailUpdatedNow
	}
	if d < time.Minute {
		return fmt.Sprintf(tr.DetailUpdatedSec, int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf(tr.DetailUpdatedMin, int(d.Minutes()))
	}
	return fmt.Sprintf(tr.DetailUpdatedHr, int(d.Hours()))
}

func deviceTypeLabel(t battery.DeviceType) string {
	tr := i18n.T()
	switch t {
	case battery.TypeMouse:
		return tr.TypeMouse
	case battery.TypeHeadset:
		return tr.TypeHeadset
	case battery.TypeEarbuds:
		return tr.TypeEarbuds
	case battery.TypeKeyboard:
		return tr.TypeKeyboard
	case battery.TypeGamepad:
		return tr.TypeGamepad
	case battery.TypeSpeaker:
		return tr.TypeSpeaker
	case battery.TypeStylus:
		return tr.TypeStylus
	case battery.TypeLaptop:
		return tr.TypeLaptop
	default:
		return tr.TypeOther
	}
}

func (f *Flyout) hitTest(x, y float32) string {
	for i := len(f.hitAreas) - 1; i >= 0; i-- {
		if f.hitAreas[i].contains(x, y) {
			return f.hitAreas[i].ID
		}
	}
	return ""
}

func (f *Flyout) handleClick(id string) {
	if strings.HasPrefix(id, "cfg:") {
		f.handleSettingsClick(id)
		return
	}
	if strings.HasPrefix(id, "act:") {
		f.handleDetailAction(id)
		return
	}
	switch id {
	case "det:back":
		f.cancelInlineRename()
		f.expandedID = ""
		f.scrollY = 0
		f.hoverID = ""
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
	case "det:brand":
		devices, _ := f.mgr.Snapshot()
		for _, dev := range devices {
			if dev.ID == f.expandedID {
				f.showBrandPickerMenu(dev)
				break
			}
		}
	case "ren:save":
		f.commitInlineRename()
	case "ren:cancel":
		f.cancelInlineRename()
	case "refresh":
		f.refreshing = true
		procInvalidateRect.Call(f.hwnd, 0, 0)
		f.mgr.TriggerRefresh()
	case "config":
		f.settingsMode = true
		f.settingsHiddenView = false
		f.scrollY = 0
		f.hoverID = ""
		f.focusIdx = -1
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
	case "exit":
		f.Hide()
		if f.onQuit != nil {
			f.onQuit()
		}
	default:
		if strings.HasPrefix(id, "row:") {
			var idx int
			if _, err := fmt.Sscanf(id, "row:%d", &idx); err == nil {
				f.toggleExpandRow(idx)
			}
		}
	}
}

func (f *Flyout) toggleExpandRow(idx int) {
	devices, _ := f.mgr.Snapshot()
	if idx < 0 || idx >= len(devices) {
		return
	}
	devID := devices[idx].ID
	if f.expandedID == devID {
		f.expandedID = ""
	} else {
		f.expandedID = devID
	}
	f.repositionAndResize(false)
	procInvalidateRect.Call(f.hwnd, 0, 0)
}

func (f *Flyout) handleDetailAction(id string) {
	parts := strings.Split(id, ":")
	if len(parts) != 3 {
		return
	}
	action := parts[1]
	var idx int
	if _, err := fmt.Sscanf(parts[2], "%d", &idx); err != nil {
		return
	}
	devices, _ := f.mgr.Snapshot()
	if idx < 0 || idx >= len(devices) {
		return
	}
	dev := devices[idx]
	switch action {
	case "bar":
		_ = f.cfg.SetShownOnBar(dev.ID, !f.cfg.IsShownOnBar(dev.ID))
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
	case "alert":
		f.showAlertThresholdMenu(dev)
	case "icon":
		f.showIconPickerMenu(dev)
	case "rename":
		f.startInlineRename(dev)
	case "link":
		if len(dev.LinkedIDs) > 0 {
			_ = f.cfg.UnlinkDevice(dev.ID)
			f.mgr.TriggerRefresh()
		} else {
			f.showLinkDeviceMenu(dev, devices)
		}
	case "hide":
		if f.expandedID == dev.ID {
			f.expandedID = ""
		}
		_ = f.cfg.SetHidden(dev.ID, true)
		f.mgr.TriggerRefresh()
	}
}

func openConfigFile(path string) {
	verb, _ := syscall.UTF16PtrFromString("open")
	file, _ := syscall.UTF16PtrFromString(path)
	procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), 0, 0, swShow)
}

func (f *Flyout) showAlertThresholdMenu(dev battery.DeviceBattery) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	tr := i18n.T()
	ov, hasOv := f.cfg.Get().AlertOverrides[dev.ID]
	appendMenuItem := func(checked bool, id uintptr, text string) {
		flags := uintptr(mfString | mfUnchecked)
		if checked {
			flags = mfString | mfChecked
		}
		ptr, _ := syscall.UTF16PtrFromString(text)
		procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(ptr)))
	}

	appendMenuItem(!hasOv, 3000, fmt.Sprintf("%s (%d%%)", tr.AlertDefault, f.cfg.Get().LowBatteryPercent))
	for _, pct := range []int{10, 15, 20, 30} {
		appendMenuItem(hasOv && ov == pct, uintptr(3000+pct), fmt.Sprintf("%d%%", pct))
	}
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	appendMenuItem(hasOv && ov < 0, 3099, tr.MuteAlerts)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	f.suppressHide = true
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRightButton|tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, f.hwnd, 0)
	procPostMessageW.Call(f.hwnd, wmNull, 0, 0)
	f.suppressHide = false

	switch cmd {
	case 3000:
		_ = f.cfg.SetAlertOverride(dev.ID, 0)
	case 3010, 3015, 3020, 3030:
		_ = f.cfg.SetAlertOverride(dev.ID, int(cmd-3000))
	case 3099:
		_ = f.cfg.SetAlertOverride(dev.ID, -1)
	}
	procInvalidateRect.Call(f.hwnd, 0, 0)
}

func (f *Flyout) showIconPickerMenu(dev battery.DeviceBattery) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	tr := i18n.T()
	curOv := f.cfg.CustomIcon(dev.ID)
	appendMenuItem := func(checked bool, id uintptr, text string) {
		flags := uintptr(mfString | mfUnchecked)
		if checked {
			flags = mfString | mfChecked
		}
		ptr, _ := syscall.UTF16PtrFromString(text)
		procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(ptr)))
	}

	appendMenuItem(curOv == "", 4000, tr.IconAuto)
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	types := battery.AllDeviceTypes()
	for i, dt := range types {
		appendMenuItem(curOv == string(dt), uintptr(4001+i), deviceTypeLabel(dt))
	}

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	f.suppressHide = true
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRightButton|tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, f.hwnd, 0)
	procPostMessageW.Call(f.hwnd, wmNull, 0, 0)
	f.suppressHide = false

	if cmd == 4000 {
		_ = f.cfg.SetCustomIcon(dev.ID, "")
		f.mgr.TriggerRefresh()
	} else if cmd >= 4001 && int(cmd-4001) < len(types) {
		_ = f.cfg.SetCustomIcon(dev.ID, string(types[cmd-4001]))
		f.mgr.TriggerRefresh()
	}
}

func (f *Flyout) showLinkDeviceMenu(dev battery.DeviceBattery, devices []battery.DeviceBattery) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	var targets []battery.DeviceBattery
	for _, other := range devices {
		if other.ID == dev.ID {
			continue
		}
		targets = append(targets, other)
		label := fmt.Sprintf("%s (%s)", other.Name, other.Connection)
		ptr, _ := syscall.UTF16PtrFromString(label)
		procAppendMenuW.Call(menu, mfString, uintptr(5000+len(targets)-1), uintptr(unsafe.Pointer(ptr)))
	}
	if len(targets) == 0 {
		return
	}

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	f.suppressHide = true
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRightButton|tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, f.hwnd, 0)
	procPostMessageW.Call(f.hwnd, wmNull, 0, 0)
	f.suppressHide = false

	if cmd >= 5000 && int(cmd-5000) < len(targets) {
		target := targets[cmd-5000]
		_ = f.cfg.LinkDevice(target.ID, dev.ID)
		f.mgr.TriggerRefresh()
	}
}

func (f *Flyout) showDeviceRowMenu(idx int) {
	devices, _ := f.mgr.Snapshot()
	if idx < 0 || idx >= len(devices) {
		return
	}
	dev := devices[idx]

	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	const (
		rowCmdPinBar   = 2001
		rowCmdRename   = 2003
		rowCmdHide     = 2004
		rowCmdUnlink   = 2005
		rowCmdAlertDef = 3000
		rowCmdAlertMut = 3099
		rowCmdIconAuto  = 4000
		rowCmdIconBase  = 4001
		rowCmdLinkBase  = 5000
		rowCmdBrandAuto = 6000
		rowCmdBrandNone = 6001
		rowCmdBrandBase = 6010
	)

	appendTo := func(m uintptr, flags, id uintptr, text string) {
		if text == "" {
			procAppendMenuW.Call(m, flags, id, 0)
			return
		}
		ptr, _ := syscall.UTF16PtrFromString(text)
		procAppendMenuW.Call(m, flags, id, uintptr(unsafe.Pointer(ptr)))
	}

	tr := i18n.T()
	barFlag := uintptr(mfString | mfUnchecked)
	if f.cfg.IsShownOnBar(dev.ID) {
		barFlag = mfString | mfChecked
	}
	appendTo(menu, barFlag, rowCmdPinBar, tr.ShowOnBar)

	// Submenu: Per-device alert threshold
	alertSub, _, _ := procCreatePopupMenu.Call()
	if alertSub != 0 {
		ov, hasOv := f.cfg.Get().AlertOverrides[dev.ID]
		flagFor := func(chk bool) uintptr {
			if chk {
				return mfString | mfChecked
			}
			return mfString | mfUnchecked
		}
		appendTo(alertSub, flagFor(!hasOv), rowCmdAlertDef, fmt.Sprintf("%s (%d%%)", tr.AlertDefault, f.cfg.Get().LowBatteryPercent))
		for _, pct := range []int{10, 15, 20, 30} {
			appendTo(alertSub, flagFor(hasOv && ov == pct), uintptr(rowCmdAlertDef+pct), fmt.Sprintf("%d%%", pct))
		}
		appendTo(alertSub, mfSeparator, 0, "")
		appendTo(alertSub, flagFor(hasOv && ov < 0), rowCmdAlertMut, tr.MuteAlerts)
		appendTo(menu, mfPopup, alertSub, tr.AlertMenu)
	}

	// Submenu: Custom icon category
	types := battery.AllDeviceTypes()
	iconSub, _, _ := procCreatePopupMenu.Call()
	if iconSub != 0 {
		curOv := f.cfg.CustomIcon(dev.ID)
		flagFor := func(chk bool) uintptr {
			if chk {
				return mfString | mfChecked
			}
			return mfString | mfUnchecked
		}
		appendTo(iconSub, flagFor(curOv == ""), rowCmdIconAuto, tr.IconAuto)
		appendTo(iconSub, mfSeparator, 0, "")
		for i, dt := range types {
			appendTo(iconSub, flagFor(curOv == string(dt)), uintptr(rowCmdIconBase+i), deviceTypeLabel(dt))
		}
		appendTo(menu, mfPopup, iconSub, tr.ChangeIcon)
	}

	// Submenu: Manual brand logo override (35 official brands)
	brands := sortedBrandsList()
	brandSub, _, _ := procCreatePopupMenu.Call()
	if brandSub != 0 {
		curBrandOv := strings.ToLower(strings.TrimSpace(f.cfg.CustomBrand(dev.ID)))
		flagFor := func(chk bool) uintptr {
			if chk {
				return mfString | mfChecked
			}
			return mfString | mfUnchecked
		}
		appendTo(brandSub, flagFor(curBrandOv == ""), rowCmdBrandAuto, tr.BrandAuto)
		appendTo(brandSub, flagFor(curBrandOv == "none"), rowCmdBrandNone, tr.BrandNone)
		appendTo(brandSub, mfSeparator, 0, "")
		for i, b := range brands {
			appendTo(brandSub, flagFor(curBrandOv == string(b.ID)), uintptr(rowCmdBrandBase+i), b.Label)
		}
		appendTo(menu, mfPopup, brandSub, tr.ChangeBrand)
	}

	// Dual-mode linking submenu (or Unlink if already linked)
	var linkTargets []battery.DeviceBattery
	if len(dev.LinkedIDs) > 0 {
		appendTo(menu, mfString, rowCmdUnlink, tr.UnlinkDevices)
	} else if len(devices) > 1 {
		linkSub, _, _ := procCreatePopupMenu.Call()
		if linkSub != 0 {
			for _, other := range devices {
				if other.ID == dev.ID {
					continue
				}
				linkTargets = append(linkTargets, other)
				appendTo(linkSub, mfString, uintptr(rowCmdLinkBase+len(linkTargets)-1), fmt.Sprintf("%s (%s)", other.Name, other.Connection))
			}
			if len(linkTargets) > 0 {
				appendTo(menu, mfPopup, linkSub, tr.LinkWith)
			}
		}
	}

	appendTo(menu, mfString, rowCmdRename, tr.RenameDots)
	appendTo(menu, mfSeparator, 0, "")
	appendTo(menu, mfString, rowCmdHide, tr.HideDevice)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))

	f.suppressHide = true
	cmd, _, _ := procTrackPopupMenu.Call(
		menu,
		tpmRightButton|tpmReturnCmd,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		f.hwnd,
		0,
	)
	procPostMessageW.Call(f.hwnd, wmNull, 0, 0)

	switch {
	case cmd == rowCmdPinBar:
		_ = f.cfg.SetShownOnBar(dev.ID, !f.cfg.IsShownOnBar(dev.ID))
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
	case cmd == rowCmdAlertDef:
		_ = f.cfg.SetAlertOverride(dev.ID, 0)
	case cmd == rowCmdAlertDef+10 || cmd == rowCmdAlertDef+15 || cmd == rowCmdAlertDef+20 || cmd == rowCmdAlertDef+30:
		_ = f.cfg.SetAlertOverride(dev.ID, int(cmd-rowCmdAlertDef))
	case cmd == rowCmdAlertMut:
		_ = f.cfg.SetAlertOverride(dev.ID, -1)
	case cmd == rowCmdIconAuto:
		_ = f.cfg.SetCustomIcon(dev.ID, "")
		f.mgr.TriggerRefresh()
	case cmd >= rowCmdIconBase && int(cmd-rowCmdIconBase) < len(types):
		_ = f.cfg.SetCustomIcon(dev.ID, string(types[cmd-rowCmdIconBase]))
		f.mgr.TriggerRefresh()
	case cmd == rowCmdUnlink:
		_ = f.cfg.UnlinkDevice(dev.ID)
		f.mgr.TriggerRefresh()
	case cmd >= rowCmdLinkBase && int(cmd-rowCmdLinkBase) < len(linkTargets):
		_ = f.cfg.LinkDevice(linkTargets[cmd-rowCmdLinkBase].ID, dev.ID)
		f.mgr.TriggerRefresh()
	case cmd == rowCmdBrandAuto:
		_ = f.cfg.SetCustomBrand(dev.ID, "")
	case cmd == rowCmdBrandNone:
		_ = f.cfg.SetCustomBrand(dev.ID, "none")
	case cmd >= rowCmdBrandBase && int(cmd-rowCmdBrandBase) < len(brands):
		_ = f.cfg.SetCustomBrand(dev.ID, string(brands[cmd-rowCmdBrandBase].ID))
	case cmd == rowCmdRename:
		f.expandedID = dev.ID
		f.settingsMode = false
		f.repositionAndResize(false)
		f.startInlineRename(dev)
		procSetForegroundWindow.Call(f.hwnd)
	case cmd == rowCmdHide:
		if f.expandedID == dev.ID {
			f.expandedID = ""
		}
		_ = f.cfg.SetHidden(dev.ID, true)
		f.mgr.TriggerRefresh()
	}
	f.suppressHide = false
	procInvalidateRect.Call(f.hwnd, 0, 0)
}

func flyoutWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	f := activeFlyout
	if f == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}

	switch msg {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		f.paint()
		return 0
	case wmActivate:
		if (wParam&0xFFFF) == waInactive && !f.suppressHide {
			f.Hide()
		}
		return 0
	case wmTimer:
		switch wParam {
		case timerFlyoutAnim:
			f.stepOpenAnimation()
			return 0
		case timerCaret:
			if f.renamingID != "" {
				f.renameBlink = !f.renameBlink
				procInvalidateRect.Call(hwnd, 0, 0)
			} else {
				procKillTimer.Call(hwnd, timerCaret)
			}
			return 0
		}
		return 0
	case wmChar:
		if f.handleRenameChar(rune(wParam)) {
			return 0
		}
	case wmKeyDown:
		if f.handleRenameKeyDown(wParam) {
			return 0
		}
		switch wParam {
		case vkEscape:
			if f.expandedID != "" {
				f.expandedID = ""
				f.repositionAndResize(false)
				procInvalidateRect.Call(hwnd, 0, 0)
			} else if f.settingsMode && f.settingsHiddenView {
				f.settingsHiddenView = false
				f.scrollY = 0
				f.hoverID = ""
				f.repositionAndResize(false)
				procInvalidateRect.Call(hwnd, 0, 0)
			} else if f.settingsMode {
				f.settingsMode = false
				f.settingsHiddenView = false
				f.scrollY = 0
				f.hoverID = ""
				f.repositionAndResize(false)
				procInvalidateRect.Call(hwnd, 0, 0)
			} else {
				f.Hide()
			}
			return 0
		case vkF5:
			f.refreshing = true
			procInvalidateRect.Call(hwnd, 0, 0)
			f.mgr.TriggerRefresh()
			return 0
		case vkTab:
			f.settingsMode = !f.settingsMode
			f.settingsHiddenView = false
			f.scrollY = 0
			f.focusIdx = -1
			f.hoverID = ""
			f.repositionAndResize(false)
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		case vkRight:
			if f.settingsMode && !f.settingsHiddenView {
				f.settingsTab = (f.settingsTab + 1) % 3
				f.scrollY = 0
				f.hoverID = ""
				f.repositionAndResize(false)
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
			if !f.settingsMode {
				devices, _ := f.mgr.Snapshot()
				if len(devices) > 0 {
					f.focusIdx++
					if f.focusIdx >= len(devices) {
						f.focusIdx = 0
					}
					f.ensureRowVisible(f.focusIdx, devices)
					procInvalidateRect.Call(hwnd, 0, 0)
				}
			}
			return 0
		case vkLeft:
			if f.settingsMode && !f.settingsHiddenView {
				f.settingsTab = (f.settingsTab + 2) % 3
				f.scrollY = 0
				f.hoverID = ""
				f.repositionAndResize(false)
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
			if !f.settingsMode {
				devices, _ := f.mgr.Snapshot()
				if len(devices) > 0 {
					if f.focusIdx <= 0 {
						f.focusIdx = len(devices) - 1
					} else {
						f.focusIdx--
					}
					f.ensureRowVisible(f.focusIdx, devices)
					procInvalidateRect.Call(hwnd, 0, 0)
				}
			}
			return 0
		case vkDown:
			if !f.settingsMode {
				devices, _ := f.mgr.Snapshot()
				if len(devices) > 0 {
					f.focusIdx++
					if f.focusIdx >= len(devices) {
						f.focusIdx = 0
					}
					f.ensureRowVisible(f.focusIdx, devices)
					procInvalidateRect.Call(hwnd, 0, 0)
				}
			} else if f.maxScrollY > 0 {
				f.scrollY += 36 * f.scale
				if f.scrollY > f.maxScrollY {
					f.scrollY = f.maxScrollY
				}
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		case vkUp:
			if !f.settingsMode {
				devices, _ := f.mgr.Snapshot()
				if len(devices) > 0 {
					if f.focusIdx <= 0 {
						f.focusIdx = len(devices) - 1
					} else {
						f.focusIdx--
					}
					f.ensureRowVisible(f.focusIdx, devices)
					procInvalidateRect.Call(hwnd, 0, 0)
				}
			} else if f.maxScrollY > 0 {
				f.scrollY -= 36 * f.scale
				if f.scrollY < 0 {
					f.scrollY = 0
				}
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		case vkReturn, vkSpace:
			if !f.settingsMode && f.focusIdx >= 0 {
				f.toggleExpandRow(f.focusIdx)
			}
			return 0
		}
	case wmMouseMove:
		if !f.tracking {
			tme := trackMouseEventStruct{
				CbSize:    uint32(unsafe.Sizeof(trackMouseEventStruct{})),
				DwFlags:   tmeLeave,
				HwndTrack: hwnd,
			}
			procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			f.tracking = true
		}
		x := float32(int16(lParam & 0xFFFF))
		y := float32(int16((lParam >> 16) & 0xFFFF))

		if f.dragRow >= 0 {
			dx := x - f.dragStartX
			dy := y - f.dragStartY
			thresh := 7 * f.scale
			if dx*dx+dy*dy > thresh*thresh {
				if !f.dragMoved && f.expandedID != "" {
					f.expandedID = ""
					f.repositionAndResize(false)
				}
				f.dragMoved = true
			}
			if f.dragMoved {
				target := f.findDragTarget2D(x, y)
				if target != f.dragTarget {
					f.dragTarget = target
					procInvalidateRect.Call(hwnd, 0, 0)
				}
			}
			return 0
		}

		id := f.hitTest(x, y)
		if id != f.hoverID {
			f.hoverID = id
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmMouseLeave:
		f.tracking = false
		if f.hoverID != "" {
			f.hoverID = ""
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmSetCursor:
		if f.hoverID != "" {
			cur, _, _ := procLoadCursorW.Call(0, idcHand)
			procSetCursor.Call(cur)
			return 1
		}
	case wmLButtonDown:
		x := float32(int16(lParam & 0xFFFF))
		y := float32(int16((lParam >> 16) & 0xFFFF))
		id := f.hitTest(x, y)
		if strings.HasPrefix(id, "row:") {
			var idx int
			if _, err := fmt.Sscanf(id, "row:%d", &idx); err == nil {
				f.dragRow = idx
				f.dragTarget = idx
				f.dragStartX = x
				f.dragStartY = y
				f.dragMoved = false
				procSetCapture.Call(hwnd)
			}
		}
		return 0
	case wmLButtonUp:
		if f.dragRow >= 0 {
			procReleaseCapture.Call()
			from := f.dragRow
			to := f.dragTarget
			moved := f.dragMoved
			f.dragRow = -1
			f.dragTarget = -1
			f.dragMoved = false
			if moved {
				if from != to {
					f.mgr.Reorder(from, to)
					if f.onWidgetRefresh != nil {
						f.onWidgetRefresh()
					}
				}
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
		}
		x := float32(int16(lParam & 0xFFFF))
		y := float32(int16((lParam >> 16) & 0xFFFF))
		id := f.hitTest(x, y)
		if id != "" {
			f.handleClick(id)
		}
		return 0
	case wmRButtonUp:
		x := float32(int16(lParam & 0xFFFF))
		y := float32(int16((lParam >> 16) & 0xFFFF))
		id := f.hitTest(x, y)
		if strings.HasPrefix(id, "row:") {
			var idx int
			if _, err := fmt.Sscanf(id, "row:%d", &idx); err == nil {
				f.showDeviceRowMenu(idx)
			}
		}
		return 0
	case wmMouseWheel:
		if f.maxScrollY > 0 {
			delta := int16((wParam >> 16) & 0xFFFF)
			f.scrollY -= float32(delta) * 0.35 * f.scale
			if f.scrollY < 0 {
				f.scrollY = 0
			}
			if f.scrollY > f.maxScrollY {
				f.scrollY = f.maxScrollY
			}
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func (f *Flyout) ensureRowVisible(idx int, devices []battery.DeviceBattery) {
	if f.maxScrollY <= 0 || idx < 0 || idx >= len(devices) {
		return
	}
	s := f.scale
	listTop := (flyoutHeaderH + flyoutListPadTop) * s

	var cardTop, cardH float32
	if r, ok := f.tileRects[idx]; ok {
		cardTop = r.Y + f.scrollY - listTop
		cardH = r.H
	} else {
		heroIdx, _ := f.pickHeroIndex(devices)
		if idx == heroIdx {
			cardTop = 0
			cardH = flyoutHeroH * s
		} else {
			pos := 0
			for i := range devices {
				if i == heroIdx {
					continue
				}
				if i == idx {
					break
				}
				pos++
			}
			rowIdx := pos / 2
			cardTop = (flyoutHeroH + flyoutTileGap + float32(rowIdx)*(flyoutTileH+flyoutTileGap)) * s
			cardH = flyoutTileH * s
		}
	}

	if cardTop < f.scrollY {
		f.scrollY = cardTop
	} else {
		var rc rect
		procGetClientRect.Call(f.hwnd, uintptr(unsafe.Pointer(&rc)))
		visH := float32(rc.Bottom-rc.Top) - (flyoutHeaderH+flyoutFooterH+flyoutListPadTop+flyoutListPadBot)*s
		if cardTop+cardH > f.scrollY+visH {
			f.scrollY = cardTop + cardH - visH
		}
	}
	if f.scrollY < 0 {
		f.scrollY = 0
	}
	if f.scrollY > f.maxScrollY {
		f.scrollY = f.maxScrollY
	}
}
