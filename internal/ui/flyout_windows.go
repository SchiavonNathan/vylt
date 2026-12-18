//go:build windows

package ui

import (
	"fmt"
	"math"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/autostart"
	"vylt/internal/battery"
	"vylt/internal/brand"
	"vylt/internal/config"
	"vylt/internal/hwmon"
	"vylt/internal/i18n"
	"vylt/internal/updater"
)

const (
	flyoutWidth         float32 = 364
	flyoutHeaderH       float32 = 48
	flyoutFooterH       float32 = 38
	flyoutListPadTop    float32 = 4
	flyoutListPadBot    float32 = 8
	flyoutHeroH         float32 = 116
	flyoutTileH         float32 = 116
	flyoutTileGap       float32 = 10
	detailLogicalHeight float32 = 524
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
	dwmwcpDoNotRound            = 1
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
	onMediaRefresh  func()
	onHwRefresh     func()
	onInstallPawnIO func()
	onHide          func()
	onCheckUpdate   func()
	onApplyUpdate   func()
	onThemeChanged  func()
	hwMgr           *hwmon.Manager
	pawnInstalling  bool
	pawnNotice      string
	updateChecking  bool
	updateChecked   bool
	updatePhase     string
	updateProgress  int
	updateErrKind   updater.ErrorKind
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
	focusHitID      string
	anchorMonitorH  uintptr
	anchorX         int32
	anchorY         int32
	hasAnchor       bool

	// 2-step quit confirmation & inline feedback/undo banner
	confirmQuitUntil  time.Time
	bannerText        string
	bannerActionLabel string
	bannerActionID    string
	bannerIsWarning   bool
	bannerUntil       time.Time
	autostartErr      error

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
	renamingID    string
	renameBuf     []rune
	renameCursor  int
	renameBlink   bool
	themeOverride string // optional override for headless theme preview tests

	// Global hotkey inline recorder state (inside Settings -> System)
	recordingHotkeySlot string
	hotkeys             *HotkeyManager
	onHotkeysChanged    func()

	// Charging bar shimmer & 8 FPS mascot animation (active only while Flyout is visible)
	shimmerStart      time.Time
	shimmerRunning    bool
	mascotAnimRunning bool
	mascotTick        uint32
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

func (f *Flyout) resolvedPalette(lightTheme bool) uiPalette {
	pref := f.themeOverride
	if pref == "" && f.cfg != nil {
		pref = f.cfg.Get().Theme
	}
	if pref == "" || pref == "auto" {
		return flyoutPalette(lightTheme, f.acrylicEnabled)
	}
	return flyoutPaletteForTheme(pref, lightTheme, f.acrylicEnabled)
}

func (f *Flyout) applyWin11Styling() {
	light := isEffectiveAppsLightTheme(f.cfg)
	pal := f.resolvedPalette(light)
	dark := int32(1)
	if pal.light {
		dark = 0
	}
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)

	corner := int32(dwmwcpRound)
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&corner)), 4)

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
	f.hasAnchor = false
	f.anchorMonitorH = hMon
	f.showInternal()
}

// ToggleAt toggles the flyout anchored horizontally centered above (anchorX, anchorY) on hMon,
// matching MediaFlyout's taskbar anchoring behavior.
func (f *Flyout) ToggleAt(anchorX, anchorY int32, hMon uintptr) {
	if f.IsVisible() {
		f.Hide()
		return
	}
	if time.Since(f.lastHideTime) < 220*time.Millisecond {
		return
	}
	f.anchorX = anchorX
	f.anchorY = anchorY
	f.hasAnchor = true
	f.anchorMonitorH = hMon
	f.showInternal()
}

func (f *Flyout) Show() {
	f.hasAnchor = false
	f.anchorMonitorH = 0
	f.showInternal()
}

// ShowAt opens the flyout anchored above (anchorX, anchorY) on hMon.
func (f *Flyout) ShowAt(anchorX, anchorY int32, hMon uintptr) {
	f.anchorX = anchorX
	f.anchorY = anchorY
	f.hasAnchor = true
	f.anchorMonitorH = hMon
	f.showInternal()
}

func (f *Flyout) showInternal() {
	f.cancelInlineRename()
	f.cancelHotkeyRecording()
	f.clearConfirmQuit()
	f.settingsMode = false
	f.settingsHiddenView = false
	f.expandedID = ""
	f.scrollY = 0
	f.focusIdx = -1
	f.focusHitID = ""
	f.hoverID = ""
	tx, ty := f.repositionAndResize(false)
	f.startOpenAnimation(tx, ty)
	f.syncMascotAnimTimer()
}

func (f *Flyout) ShowSettings() {
	f.hasAnchor = false
	f.anchorMonitorH = 0
	f.showSettingsTab(settingsTabGeneral)
}

// ShowSettingsAt opens the Settings screen anchored above (anchorX, anchorY) on hMon.
func (f *Flyout) ShowSettingsAt(anchorX, anchorY int32, hMon uintptr) {
	f.anchorX = anchorX
	f.anchorY = anchorY
	f.hasAnchor = true
	f.anchorMonitorH = hMon
	f.showSettingsTab(settingsTabGeneral)
}

func (f *Flyout) ShowVisualSettings() {
	f.hasAnchor = false
	f.anchorMonitorH = 0
	f.showSettingsTab(settingsTabVisual)
}

func (f *Flyout) ShowMediaSettings() {
	f.hasAnchor = false
	f.anchorMonitorH = 0
	f.showSettingsTab(settingsTabGeneral)
}

func (f *Flyout) showSettingsTab(tab int) {
	f.cancelInlineRename()
	f.clearConfirmQuit()
	f.settingsMode = true
	f.settingsTab = tab
	f.settingsHiddenView = false
	f.scrollY = 0
	f.focusIdx = -1
	f.focusHitID = ""
	f.hoverID = ""
	tx, ty := f.repositionAndResize(false)
	f.startOpenAnimation(tx, ty)
	f.syncMascotAnimTimer()
}

func (f *Flyout) Hide() {
	f.stopOpenAnimation()
	f.stopShimmerTimer()
	f.stopMascotAnimTimer()
	f.cancelInlineRename()
	f.cancelHotkeyRecording()
	f.clearConfirmQuit()
	if f.IsVisible() {
		procShowWindow.Call(f.hwnd, swHide)
		f.lastHideTime = time.Now()
		f.hoverID = ""
		f.focusIdx = -1
		f.focusHitID = ""
		if f.onHide != nil {
			f.onHide()
		}
	}
}

func (f *Flyout) shimmerPhase() float32 {
	if f.shimmerStart.IsZero() {
		return -1
	}
	return float32(math.Mod(time.Since(f.shimmerStart).Seconds()/2.1, 1.0))
}

func (f *Flyout) syncShimmerTimer(devices []battery.DeviceBattery) {
	if f == nil || f.hwnd == 0 {
		return
	}
	anyCharging := false
	if !f.settingsMode && f.IsVisible() {
		for _, d := range devices {
			if d.State == battery.StateCharging {
				anyCharging = true
				break
			}
		}
	}
	if anyCharging && !f.shimmerRunning {
		if f.shimmerStart.IsZero() {
			f.shimmerStart = time.Now()
		}
		procSetTimer.Call(f.hwnd, timerShimmer, 45, 0)
		f.shimmerRunning = true
	} else if !anyCharging && f.shimmerRunning {
		f.stopShimmerTimer()
	}
}

func (f *Flyout) stopShimmerTimer() {
	if f != nil && f.shimmerRunning {
		if f.hwnd != 0 {
			procKillTimer.Call(f.hwnd, timerShimmer)
		}
		f.shimmerRunning = false
	}
}

func (f *Flyout) wantsMascotAnim() bool {
	if f == nil || !f.IsVisible() || !systemAnimationsEnabled() {
		return false
	}
	if !f.settingsMode {
		return true
	}
	// In Settings, animate only when Bento-Bot is actively celebrating/hovered or on the System/About tab.
	return !f.settingsHiddenView && (f.settingsTab == settingsTabSystem || f.updateRelease != nil || strings.HasPrefix(f.hoverID, "mascot:"))
}

func (f *Flyout) syncMascotAnimTimer() {
	if f == nil || f.hwnd == 0 {
		return
	}
	want := f.wantsMascotAnim()
	if want && !f.mascotAnimRunning {
		f.mascotAnimRunning = true
		procSetTimer.Call(f.hwnd, timerMascotAnim, 125, 0) // ~8 FPS smooth mascot animation
	} else if !want && f.mascotAnimRunning {
		f.stopMascotAnimTimer()
	}
}

func (f *Flyout) stopMascotAnimTimer() {
	if f != nil && f.mascotAnimRunning {
		if f.hwnd != 0 {
			procKillTimer.Call(f.hwnd, timerMascotAnim)
		}
		f.mascotAnimRunning = false
	}
	if f != nil {
		f.mascotTick = 0
	}
}

func (f *Flyout) mascotAnimFrame(mood brand.Mood) uint8 {
	if !systemAnimationsEnabled() {
		// Respect Windows "Animation effects" off: keep reactive mood, freeze on calm pose.
		if mood == brand.MoodHover {
			return 5 // calm settled smile (no hop)
		}
		return 0
	}
	if mood == brand.MoodHover {
		return brand.HoverAnimFrame(f.mascotTick)
	}
	n := uint32(brand.AnimFrameCount(mood))
	if n <= 1 {
		return 0
	}
	return uint8(f.mascotTick % n)
}

func (f *Flyout) SetUpdateState(checking, checked bool, rel *updater.ReleaseInfo, errKind updater.ErrorKind) {
	f.updateChecking = checking
	f.updateChecked = checked
	f.updateRelease = rel
	if f.updatePhase != "downloading" && f.updatePhase != "installing" {
		if checking {
			f.updatePhase = "checking"
			f.updateErrKind = updater.ErrKindNone
		} else if errKind != updater.ErrKindNone {
			f.updatePhase = "error"
			f.updateErrKind = errKind
		} else {
			f.updateErrKind = updater.ErrKindNone
			if f.updatePhase == "checking" || f.updatePhase == "error" {
				f.updatePhase = ""
			}
		}
	}
	if f.hwnd != 0 && f.IsVisible() && f.settingsMode {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *Flyout) SetUpdateProgress(phase string, pct int, errKind updater.ErrorKind) {
	f.updatePhase = phase
	f.updateProgress = pct
	f.updateErrKind = errKind
	if phase != "checking" {
		f.updateChecking = false
	}
	if f.hwnd != 0 && f.IsVisible() && f.settingsMode {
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

const (
	flyoutTipsCardH      float32 = 116
	flyoutEmptyCardH     float32 = 240
	flyoutEmptyHiddenAdd float32 = 38
	flyoutReportLinkH    float32 = 28
)

func (f *Flyout) showOnboardingTips() bool {
	return f != nil && f.cfg != nil && !f.cfg.Get().OnboardingDone
}

func flyoutDesiredHeight(numDevices int) (totalLogicalH float32, maxScrollLogical float32) {
	return flyoutDesiredHeightWithExtras(numDevices, false, false, 0)
}

func flyoutDesiredHeightEx(numDevices int, hasExpanded bool) (totalLogicalH float32, maxScrollLogical float32) {
	return flyoutDesiredHeightWithExtras(numDevices, hasExpanded, false, 0)
}

func flyoutDesiredHeightWithExtras(numDevices int, hasExpanded, showTips bool, hiddenCount int) (totalLogicalH float32, maxScrollLogical float32) {
	if hasExpanded && numDevices > 0 {
		return detailLogicalHeight, 0
	}
	var bodyH float32
	if showTips {
		bodyH += flyoutTipsCardH + flyoutTileGap
	}
	if numDevices == 0 {
		bodyH += flyoutEmptyCardH
		if hiddenCount > 0 {
			bodyH += flyoutEmptyHiddenAdd
		}
	} else {
		bodyH += flyoutHeroH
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
	var devices []battery.DeviceBattery
	if f.mgr != nil {
		devices, _ = f.mgr.Snapshot()
	}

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
		hiddenCnt := 0
		if f.cfg != nil {
			hiddenCnt = f.cfg.HiddenCount()
		}
		totalLogicalH, maxScrollLog = flyoutDesiredHeightWithExtras(len(devices), hasExp, f.showOnboardingTips(), hiddenCnt)
	}
	f.maxScrollY = maxScrollLog * s
	if f.maxScrollY == 0 {
		f.scrollY = 0
	} else if f.scrollY > f.maxScrollY {
		f.scrollY = f.maxScrollY
	}
	height := int32(totalLogicalH * s)

	x, y := computeFlyoutPosition(wa, width, height, s, f.hasAnchor, f.anchorX, f.anchorY)

	flags := uintptr(swpShowWindow)
	if !activate {
		flags = swpNoActivate
	}
	if f.hwnd != 0 {
		procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(width), uintptr(height), flags)
	}
	return x, y
}

// computeFlyoutPosition computes the top-left (x, y) of a flyout within monitor work area wa.
// When hasAnchor is true, it detects which monitor edge the anchor belongs to (bottom, top, left,
// or right) and opens the flyout cleanly into the work area, clamped inside wa with margin.
// Otherwise it anchors to the bottom-right corner near the system tray.
func computeFlyoutPosition(wa rect, width, height int32, scale float32, hasAnchor bool, anchorX, anchorY int32) (x, y int32) {
	if scale <= 0 {
		scale = 1.0
	}
	margin := int32(12 * scale)
	gap := int32(10 * scale)

	if hasAnchor {
		edge := inferAnchorEdge(wa, anchorX, anchorY)
		return computeAnchoredPopupPos(wa, width, height, anchorX, anchorY, edge, gap, margin)
	}

	x = wa.Right - width - margin
	y = wa.Bottom - height - margin
	if x < wa.Left+margin {
		x = wa.Left + margin
	}
	if y < wa.Top+margin {
		y = wa.Top + margin
	}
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
		f.stopShimmerTimer()
		f.syncMascotAnimTimer()
		f.renderSettingsToCanvas(c, cCfg, autostart.IsEnabled(), f.mgr.HiddenDevices(), light)
	} else {
		f.syncShimmerTimer(devices)
		f.syncMascotAnimTimer()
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
	switch d.State {
	case battery.StateCharging:
		if d.Connection != "" {
			return d.Connection
		}
		if d.Protocol != "" {
			return d.Protocol
		}
		return ""
	case battery.StateFull:
		if d.Connection != "" {
			return d.Connection
		}
		return tr.Full
	case battery.StateSleeping, battery.StateOffline:
		// Status ("Em espera" / "Desconectado") is already shown in the top-right badge;
		// show connection or last-charged context instead of duplicating the status word.
		if since := battery.FormatSinceCharge(d.LastChargedAt, now); since != "" {
			return since
		}
		if d.Connection != "" {
			return d.Connection
		}
		if d.Protocol != "" {
			return d.Protocol
		}
		if d.LastKnown >= 0 {
			return tr.LastReading
		}
		return ""
	default:
		if d.Connection != "" {
			return d.Connection
		}
		if d.Protocol != "" {
			return d.Protocol
		}
		return ""
	}
}

// semanticBatteryColor returns a unified semantic color for battery bars and status accents
// across the Hero card, Bento tiles, and Details screen:
//   - Charging: accent (cyan/blue)
//   - Offline/Sleeping/Unknown: sleepBar (muted slate)
//   - Critical (<=15%): critical (red)
//   - Caution (<=35%): caution (amber)
//   - Healthy (>35%, including Full / 100%): success (emerald green)
func semanticBatteryColor(dev battery.DeviceBattery, pal uiPalette) rgba {
	effLvl := dev.EffectiveLevel()
	isSleep := dev.Level < 0 || dev.State == battery.StateSleeping || dev.State == battery.StateOffline
	switch {
	case dev.State == battery.StateCharging:
		return pal.accent
	case isSleep:
		return pal.sleepBar
	case effLvl >= 0 && effLvl <= 15:
		return pal.critical
	case effLvl >= 0 && effLvl <= 35:
		return pal.caution
	default:
		return pal.success
	}
}

func countActiveDevices(devices []battery.DeviceBattery) int {
	n := 0
	for _, d := range devices {
		if d.State != battery.StateOffline && d.State != battery.StateSleeping && d.Level >= 0 {
			n++
		}
	}
	return n
}

func heroSparklineContextLabel(samples []battery.Sample, tr i18n.Strings) string {
	if len(samples) >= 2 {
		span := samples[len(samples)-1].Time.Sub(samples[0].Time)
		if durStr := formatTraceDuration(span); durStr != "" {
			return fmt.Sprintf(tr.SparklineSpanFmt, durStr)
		}
	}
	return tr.SparklineLive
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

	pal := f.resolvedPalette(lightTheme)
	tr := i18n.T()
	c.FillAmbientBackdrop(pal, nil, nil)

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

	// === BODY: OPTIONAL FIRST-RUN TIPS + EMPTY STATE OR HERO CARD + 2x2 MODULAR BENTO TILES ===
	curY := listTop - f.scrollY

	if f.showOnboardingTips() {
		tipsH := flyoutTipsCardH * s
		tipsR := rectF{X: padX, Y: curY, W: contentW, H: tipsH}
		if curY+tipsH >= headerH && curY <= listBottom {
			accFill, accBdr := settingsAccentTint(pal)
			c.FillRoundedRect(tipsR.X, tipsR.Y, tipsR.W, tipsR.H, 14*s, pal.cardBg)
			c.StrokeRoundedRect(tipsR.X, tipsR.Y, tipsR.W, tipsR.H, 14*s, 1.1*s, accBdr)

			// Title + Dismiss pill
			disW := 60 * s
			disH := 22 * s
			disR := rectF{X: tipsR.X + tipsR.W - 10*s - disW, Y: tipsR.Y + 9*s, W: disW, H: disH}
			f.hitAreas = append(f.hitAreas, hitArea{ID: "tip:dismiss", R: disR})
			disBg := accFill
			if f.hoverID == "tip:dismiss" || f.focusHitID == "tip:dismiss" {
				disBg = rgbaCol(pal.accent.R, pal.accent.G, pal.accent.B, 56)
			}
			c.FillRoundedRect(disR.X, disR.Y, disR.W, disR.H, 6*s, disBg)
			c.StrokeRoundedRect(disR.X, disR.Y, disR.W, disR.H, 6*s, 0.9*s, accBdr)
			c.DrawUIText(tr.OnboardDismiss, disR.X, disR.Y, disR.W, disR.H, 10.2*s, fwSemibold, pal.accent, dtCenter)
			tipsMascotR := rectF{X: tipsR.X + 8*s, Y: tipsR.Y + 6*s, W: 24 * s, H: 24 * s}
			f.hitAreas = append(f.hitAreas, hitArea{ID: "mascot:tips", R: tipsMascotR})
			tipsMood := brand.MoodDefault
			if f.hoverID == "mascot:tips" {
				tipsMood = brand.MoodHover
			}
			c.DrawBentoBotFrame(tipsR.X+11*s, tipsR.Y+9*s, 18*s, tipsMood, f.mascotAnimFrame(tipsMood))
			c.DrawUIText(tr.OnboardTitle, tipsR.X+34*s, tipsR.Y+10*s, disR.X-(tipsR.X+34*s)-6*s, 18*s, 11.5*s, fwBold, pal.fg, dtLeft)

			tips := []string{
				tr.OnboardTipDragBar,
				tr.OnboardTipMiddle,
				tr.OnboardTipReorder,
				tr.OnboardTipTray,
			}
			ty := tipsR.Y + 34*s
			for _, tip := range tips {
				c.FillCircle(tipsR.X+16*s, ty+8.5*s, 2.1*s, pal.accent)
				c.DrawUIText(tip, tipsR.X+24*s, ty, tipsR.W-34*s, 17*s, 10*s, fwRegular, pal.muted, dtLeft)
				ty += 18.5 * s
			}
		}
		curY += tipsH + flyoutTileGap*s
	}

	if len(devices) == 0 {
		hiddenCnt := 0
		if f.cfg != nil {
			hiddenCnt = f.cfg.HiddenCount()
		}
		emptyH := flyoutEmptyCardH * s
		if hiddenCnt > 0 {
			emptyH += flyoutEmptyHiddenAdd * s
		}
		emptyR := rectF{X: padX, Y: curY, W: contentW, H: emptyH}
		if curY+emptyH >= headerH && curY <= listBottom {
			c.FillRoundedRect(emptyR.X, emptyR.Y, emptyR.W, emptyR.H, 16*s, pal.cardBg)
			c.StrokeRoundedRect(emptyR.X, emptyR.Y, emptyR.W, emptyR.H, 16*s, 1*s, pal.cardBorder)

			inX := emptyR.X + 14*s
			inW := emptyR.W - 28*s
			ey := emptyR.Y + 14*s

			// Header: animated searching Bento-Bot (playful wink on hover) + title
			emptyMascotR := rectF{X: inX - 2*s, Y: ey - 4*s, W: 28 * s, H: 28 * s}
			f.hitAreas = append(f.hitAreas, hitArea{ID: "mascot:empty", R: emptyMascotR})
			emptyMood := brand.MoodSearching
			if f.hoverID == "mascot:empty" {
				emptyMood = brand.MoodHover
			}
			c.DrawBentoBotFrame(inX, ey-2*s, 24*s, emptyMood, f.mascotAnimFrame(emptyMood))
			c.DrawUIText(tr.NoDevices, inX+30*s, ey, inW-30*s, 20*s, 12.6*s, fwSemibold, pal.fg, dtLeft)
			ey += 28 * s
			c.FillRect(inX, ey, inW, 1, pal.hairline)
			ey += 10 * s

			// Actionable troubleshooting checklist
			checks := []string{
				tr.EmptyTipWake,
				tr.EmptyTipConn,
				tr.EmptyTipSoftware,
			}
			for _, line := range checks {
				c.FillCircle(inX+4*s, ey+9*s, 2.2*s, pal.accent)
				c.DrawUITextWrap(line, inX+13*s, ey, inW-13*s, 28*s, 10.3*s, fwRegular, pal.muted, dtLeft)
				ey += 28 * s
			}

			// Highlighted shortcut if user has hidden devices
			if hiddenCnt > 0 {
				ey += 4 * s
				hidBarH := 30 * s
				hidR := rectF{X: inX, Y: ey, W: inW, H: hidBarH}
				accFill, accBdr := settingsAccentTint(pal)
				c.FillRoundedRect(hidR.X, hidR.Y, hidR.W, hidR.H, 9*s, accFill)
				c.StrokeRoundedRect(hidR.X, hidR.Y, hidR.W, hidR.H, 9*s, 0.9*s, accBdr)

				btnW := 76 * s
				btnH := 22 * s
				btnR := rectF{X: hidR.X + hidR.W - 5*s - btnW, Y: hidR.Y + (hidBarH-btnH)/2, W: btnW, H: btnH}
				f.hitAreas = append(f.hitAreas, hitArea{ID: "empty:hidden", R: btnR})
				btnBg := pal.cardBg
				if f.hoverID == "empty:hidden" || f.focusHitID == "empty:hidden" {
					btnBg = pal.hoverBg
				}
				c.FillRoundedRect(btnR.X, btnR.Y, btnR.W, btnR.H, 6*s, btnBg)
				c.StrokeRoundedRect(btnR.X, btnR.Y, btnR.W, btnR.H, 6*s, 0.9*s, accBdr)
				c.DrawUIText(tr.EmptyViewHidden, btnR.X, btnR.Y, btnR.W, btnR.H, 10*s, fwSemibold, pal.accent, dtCenter)
				c.DrawUIText(fmt.Sprintf(tr.EmptyHiddenFmt, hiddenCnt), hidR.X+9*s, hidR.Y, btnR.X-(hidR.X+9*s)-6*s, hidBarH, 10.5*s, fwSemibold, pal.fg, dtLeft)
				ey += hidBarH + 8*s
			} else {
				ey += 8 * s
			}

			// Bottom action pills: Refresh (primary) + Diagnostics (secondary) + GitHub Missing Device link
			gap := 8 * s
			halfW := (inW - gap) / 2
			btnH := 30 * s
			reportH := 26 * s
			reportBtnR := rectF{X: inX, Y: emptyR.Y + emptyR.H - 12*s - reportH, W: inW, H: reportH}
			refBtnR := rectF{X: inX, Y: reportBtnR.Y - 8*s - btnH, W: halfW, H: btnH}
			diagBtnR := rectF{X: inX + halfW + gap, Y: refBtnR.Y, W: halfW, H: btnH}
			f.hitAreas = append(f.hitAreas,
				hitArea{ID: "refresh", R: refBtnR},
				hitArea{ID: "empty:diag", R: diagBtnR},
				hitArea{ID: "empty:reportdevice", R: reportBtnR},
			)

			refBg := pal.accent
			if f.hoverID == "refresh" || f.focusHitID == "refresh" {
				refBg = blendRGB(pal.accent, rgb(255, 255, 255), 0.14)
			}
			c.FillRoundedRect(refBtnR.X, refBtnR.Y, refBtnR.W, refBtnR.H, 8*s, refBg)
			c.DrawUIText(tr.EmptyRefreshBtn, refBtnR.X, refBtnR.Y, refBtnR.W, refBtnR.H, 11*s, fwSemibold, pal.onAccent, dtCenter)

			diagBg := pal.subtleBtnBg
			if f.hoverID == "empty:diag" || f.focusHitID == "empty:diag" {
				diagBg = pal.hoverBg
			}
			c.FillRoundedRect(diagBtnR.X, diagBtnR.Y, diagBtnR.W, diagBtnR.H, 8*s, diagBg)
			c.StrokeRoundedRect(diagBtnR.X, diagBtnR.Y, diagBtnR.W, diagBtnR.H, 8*s, 1*s, pal.cardBorder)
			c.DrawUIText(tr.EmptyDiagBtn, diagBtnR.X, diagBtnR.Y, diagBtnR.W, diagBtnR.H, 11*s, fwMedium, pal.fg, dtCenter)

			repCol := pal.accent
			if f.hoverID == "empty:reportdevice" || f.focusHitID == "empty:reportdevice" {
				accFill, _ := settingsAccentTint(pal)
				c.FillRoundedRect(reportBtnR.X, reportBtnR.Y, reportBtnR.W, reportBtnR.H, 7*s, accFill)
			}
			c.DrawUIText(tr.ReportDeviceLink, reportBtnR.X, reportBtnR.Y, reportBtnR.W, reportBtnR.H, 10.2*s, fwSemibold, repCol, dtCenter)
		}
	} else {
		heroIdx, _ := f.pickHeroIndex(devices)
		heroDev := devices[heroIdx]
		heroH := flyoutHeroH * s

		// 1) Full-width Ambient Dark Hero Card with white pill kicker, big %, sparkline & fleet overview footer
		heroR := rectF{X: padX, Y: curY, W: contentW, H: heroH}
		f.tileRects[heroIdx] = heroR
		if curY+heroH >= headerH && curY <= listBottom {
			fleetSummary := buildFleetSummaryLine(devices, tr)
			f.renderHeroCard(c, heroIdx, heroDev, heroR, refNow, fleetSummary, pal, tr)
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

	// === HEADER (48px): Reactive Bento-Bot + Title + Active Status Pill | Refresh & Settings Buttons ===
	c.RestoreAmbientBackdropBand(0, headerH, pal, nil, nil)
	logoSz := 22 * s
	titleX := padX + logoSz + 8*s
	headerMascotR := rectF{X: padX - 2*s, Y: (headerH-logoSz)/2 - 3*s, W: logoSz + 6*s, H: logoSz + 6*s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "mascot:header", R: headerMascotR})
	headerMood := bentoMoodForDevices(devices)
	if f.hoverID == "mascot:header" {
		headerMood = brand.MoodHover
	}
	c.DrawBentoBotFrame(padX+1*s, (headerH-logoSz)/2, logoSz, headerMood, f.mascotAnimFrame(headerMood))

	brandTitle := pal.brandTitle
	if brandTitle == "" {
		brandTitle = "Vylt"
	}
	brandW := c.MeasureUIText(brandTitle, 15*s, fwBold) + 4*s
	if brandW < 38*s {
		brandW = 38 * s
	}
	c.DrawThemeText(pal, brandTitle, titleX, 0, brandW, headerH, 15*s, fwBold, pal.fg, dtLeft)

	if len(devices) > 0 {
		activeCnt := countActiveDevices(devices)
		var cntTxt string
		if activeCnt == len(devices) {
			cntTxt = fmt.Sprintf(tr.ActiveCountFmt, activeCnt)
		} else {
			cntTxt = fmt.Sprintf(tr.ActiveOfTotalFmt, activeCnt, len(devices))
		}
		dotCol := pal.success
		if activeCnt == 0 {
			dotCol = pal.faint
		}
		chipX := titleX + brandW + 4*s
		chipH := 20 * s
		chipY := (headerH - chipH) / 2
		cntW := c.MeasureUIText(cntTxt, 10.5*s, fwSemibold)
		chipW := cntW + 22*s
		if chipW > 112*s {
			chipW = 112 * s
		}
		c.FillRoundedRect(chipX, chipY, chipW, chipH, chipH/2, pal.chipBg)
		c.StrokeRoundedRect(chipX, chipY, chipW, chipH, chipH/2, 0.9*s, pal.cardBorder)
		c.FillCircle(chipX+8.5*s, headerH/2, 2.8*s, dotCol)
		c.DrawUIText(cntTxt, chipX+15*s, chipY, chipW-20*s, chipH, 10.5*s, fwSemibold, pal.chipFg, dtLeft)
	}

	btnSz := 28 * s
	btnY := (headerH - btnSz) / 2
	cfgR := rectF{X: w - padX - btnSz, Y: btnY, W: btnSz, H: btnSz}
	refR := rectF{X: cfgR.X - 6*s - btnSz, Y: btnY, W: btnSz, H: btnSz}
	f.hitAreas = append(f.hitAreas,
		hitArea{ID: "refresh", R: refR},
		hitArea{ID: "config", R: cfgR},
	)

	btnR := pal.btnRadius * s
	btnBdr := pal.cardBorder

	// Refresh button
	refBg := pal.subtleBtnBg
	refCol := pal.chipFg
	if pal.light {
		refBg = pal.cardBg
		refCol = pal.muted
	}
	if f.hoverID == "refresh" {
		refBg = pal.hoverBg
		refCol = pal.fg
	}
	if f.refreshing {
		refCol = pal.accent
	}
	c.FillRoundedRect(refR.X, refR.Y, refR.W, refR.H, btnR, refBg)
	c.StrokeRoundedRect(refR.X, refR.Y, refR.W, refR.H, btnR, pal.borderWidth*s, btnBdr)
	if !c.DrawFluentGlyph(glyphRefresh, refR.X, refR.Y, refR.W, refR.H, 12.5*s, refCol) {
		rcx := refR.X + refR.W/2
		rcy := refR.Y + refR.H/2
		rr := 5 * s
		c.DrawArc(rcx, rcy, rr, -55, 290, 1.4*s, refCol)
	}

	// Settings button
	cfgBg := pal.subtleBtnBg
	cfgCol := pal.chipFg
	if pal.light {
		cfgBg = pal.cardBg
		cfgCol = pal.muted
	}
	if f.hoverID == "config" {
		cfgBg = pal.hoverBg
		cfgCol = pal.fg
	}
	c.FillRoundedRect(cfgR.X, cfgR.Y, cfgR.W, cfgR.H, btnR, cfgBg)
	c.StrokeRoundedRect(cfgR.X, cfgR.Y, cfgR.W, cfgR.H, btnR, pal.borderWidth*s, btnBdr)
	if !c.DrawFluentGlyph(glyphSettings, cfgR.X, cfgR.Y, cfgR.W, cfgR.H, 12.5*s, cfgCol) {
		c.DrawGearIcon(cfgR.X+cfgR.W/2, cfgR.Y+cfgR.H/2, 5*s, cfgCol)
	}

	// === MINIMAL ARCHITECTURAL FOOTER (38px) WITH 2-STEP QUIT CONFIRMATION ===
	footY := h - footerH
	f.renderInlineBanner(c, pal, s, w, footY)
	c.ClearRect(0, footY, w, footerH, pal.bg)

	confirmingQuit := f.isConfirmQuitActive()
	if confirmingQuit {
		exitW := c.MeasureUIText(tr.QuitConfirmBtn, 10.8*s, fwSemibold) + 18*s
		if exitW < 92*s {
			exitW = 92 * s
		}
		exitR := rectF{X: w - padX - exitW, Y: footY + 6*s, W: exitW, H: 26 * s}
		f.hitAreas = append(f.hitAreas, hitArea{ID: "exit", R: exitR})
		c.DrawThemeText(pal, tr.QuitConfirmHint, padX+2*s, footY, exitR.X-(padX+2*s)-6*s, footerH, 10.2*s, fwMedium, pal.caution, dtLeft)
		c.FillRoundedRect(exitR.X, exitR.Y, exitR.W, exitR.H, 7*s, pal.dangerBg)
		c.StrokeRoundedRect(exitR.X, exitR.Y, exitR.W, exitR.H, 7*s, 1.1*s, pal.critical)
		c.DrawThemeText(pal, tr.QuitConfirmBtn, exitR.X, exitR.Y, exitR.W, exitR.H, 10.8*s, fwSemibold, pal.critical, dtCenter)
	} else {
		exitTxtW := c.MeasureUIText(tr.Quit, 11*s, fwSemibold)
		exitW := exitTxtW + 32*s
		if exitW < 62*s {
			exitW = 62 * s
		}
		exitH := 26 * s
		exitR := rectF{X: w - padX - exitW, Y: footY + (footerH-exitH)/2, W: exitW, H: exitH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: "exit", R: exitR})

		// Subtle missing-device GitHub link in the footer (keeps main body clean & clutter-free)
		if len(devices) > 0 {
			repTxt := tr.ReportDeviceShort
			repTxtW := c.MeasureUIText(repTxt, 10.2*s, fwMedium)
			maxRepW := exitR.X - (padX - 4*s) - 8*s
			repW := repTxtW + 12*s
			if repW > maxRepW {
				repW = maxRepW
			}
			repR := rectF{X: padX - 4*s, Y: footY + (footerH-exitH)/2, W: repW, H: exitH}
			f.hitAreas = append(f.hitAreas, hitArea{ID: "home:reportdevice", R: repR})
			repCol := pal.muted
			if f.hoverID == "home:reportdevice" || f.focusHitID == "home:reportdevice" {
				c.FillRoundedRect(repR.X, repR.Y, repR.W, repR.H, 7*s, pal.hoverBg)
				repCol = pal.accent
			}
			c.DrawThemeText(pal, repTxt, repR.X+6*s, repR.Y, repR.W-12*s, repR.H, 10.2*s, fwMedium, repCol, dtLeft)
		} else {
			c.DrawThemeText(pal, tr.FooterHint, padX+2*s, footY, exitR.X-(padX+2*s)-8*s, footerH, 10.2*s, fwRegular, pal.muted, dtLeft)
		}

		exitCol := pal.muted
		if f.hoverID == "exit" || f.focusHitID == "exit" {
			c.FillRoundedRect(exitR.X, exitR.Y, exitR.W, exitR.H, 7*s, pal.dangerBg)
			c.StrokeRoundedRect(exitR.X, exitR.Y, exitR.W, exitR.H, 7*s, 1*s, rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 115))
			exitCol = pal.critical
		}
		iconSz := 11.5 * s
		innerTotalW := iconSz + 5*s + exitTxtW
		startX := exitR.X + (exitR.W-innerTotalW)/2
		if !c.DrawFluentGlyph(glyphPower, startX, exitR.Y, iconSz, exitR.H, 11*s, exitCol) {
			c.DrawArc(startX+iconSz/2, exitR.Y+exitR.H/2, 4*s, -55, 290, 1.3*s, exitCol)
		}
		c.DrawThemeText(pal, tr.Quit, startX+iconSz+5*s, exitR.Y, exitTxtW+4*s, exitR.H, 11*s, fwSemibold, exitCol, dtLeft)
	}

	f.drawFocusedHitRing(c, pal, s)
}

func buildFleetSummaryLine(devices []battery.DeviceBattery, tr i18n.Strings) string {
	if len(devices) <= 1 {
		return ""
	}
	sum, cnt, charging, full := 0, 0, 0, 0
	for _, d := range devices {
		lvl := d.EffectiveLevel()
		if lvl >= 0 {
			sum += lvl
			cnt++
		}
		if d.State == battery.StateCharging {
			charging++
		} else if d.State == battery.StateFull {
			full++
		}
	}
	if cnt == 0 {
		return ""
	}
	avg := (sum + cnt/2) / cnt
	isPT := strings.HasPrefix(strings.ToLower(tr.Charging), "carreg")
	parts := []string{}
	if isPT {
		parts = append(parts, fmt.Sprintf("Média %d%%", avg))
		if charging > 0 {
			parts = append(parts, fmt.Sprintf("%d carregando", charging))
		}
		if full > 0 {
			if full == 1 {
				parts = append(parts, "1 cheio")
			} else {
				parts = append(parts, fmt.Sprintf("%d cheios", full))
			}
		}
	} else {
		parts = append(parts, fmt.Sprintf("Avg %d%%", avg))
		if charging > 0 {
			parts = append(parts, fmt.Sprintf("%d charging", charging))
		}
		if full > 0 {
			parts = append(parts, fmt.Sprintf("%d full", full))
		}
	}
	return strings.Join(parts, " · ")
}

func formatObservedBatteryTrend(samples []battery.Sample, tr i18n.Strings) string {
	if len(samples) < 2 {
		return "—"
	}
	delta := samples[len(samples)-1].Level - samples[0].Level
	if delta == 0 {
		if strings.HasPrefix(strings.ToLower(tr.Charging), "carreg") {
			return "Estável"
		}
		return "Stable"
	}
	if delta > 0 {
		return fmt.Sprintf("+%d%%", delta)
	}
	return fmt.Sprintf("%d%%", delta)
}

func (f *Flyout) renderHeroCard(c *canvas, idx int, dev battery.DeviceBattery, r rectF, now time.Time, fleetSummary string, pal uiPalette, tr i18n.Strings) {
	s := f.scale
	rowID := fmt.Sprintf("row:%d", idx)
	f.hitAreas = append(f.hitAreas, hitArea{ID: rowID, R: r})

	isHovered := f.hoverID == rowID
	effLvl := dev.EffectiveLevel()
	isFull := dev.State == battery.StateFull
	isCharging := dev.State == battery.StateCharging
	isSleep := dev.Level < 0 || dev.State == battery.StateSleeping || dev.State == battery.StateOffline
	barCol := semanticBatteryColor(dev, pal)

	heroRad := pal.heroRadius * s
	bdrCol := pal.heroBorder
	bdrW := pal.heroBorderWidth * s
	if f.dragMoved && f.dragTarget == idx && f.dragRow != idx {
		bdrCol = pal.accent
		bdrW = 2.0 * s
	} else if f.focusIdx == idx {
		bdrCol = barCol
		bdrW = 1.4 * s
	} else if isHovered {
		bdrCol = rgbaCol(255, 255, 255, 38)
	}

	c.FillElevatedCard(r.X, r.Y, r.W, r.H, heroRad, pal.heroBg, pal.heroBgBottom, bdrCol, rgbaCol(0, 0, 0, 0), bdrW)

	if isHovered {
		c.FillRoundedRect(r.X, r.Y, r.W, r.H, heroRad, rgbaCol(255, 255, 255, 8))
	}

	inX := r.X + 14*s
	inW := r.W - 28*s

	// 1) Top row: calm typography kicker ("Menor bateria · 2.4 GHz") + discreet brand seal on right
	kickerY := r.Y + 11*s
	c.DrawFluentDeviceIcon(dev.Type, inX, kickerY, 13*s, 11*s, barCol)
	kickerTxt := tr.LowestBattery
	if conn := strings.TrimSpace(dev.Connection); conn != "" {
		kickerTxt += " · " + conn
	}

	rightReserved := float32(0)
	if b := f.resolveDeviceBrand(dev); b.ID != battery.BrandUnknown {
		sealH := 16 * s
		sw := c.MeasureBrandSeal(b, sealH, s, true)
		if sw > 0 && sw < 96*s {
			c.DrawBrandSeal(b, inX+inW-sw, kickerY-1*s, sealH, s, true, pal.heroPillBg, pal.heroBorder, pal.heroPillFg)
			rightReserved = sw + 8*s
		}
	}
	c.DrawThemeText(pal, kickerTxt, inX+17*s, kickerY-1*s, inW-17*s-rightReserved, 16*s, 10*s, fwSemibold, pal.heroMuted, dtLeft)

	// 2) Middle left: Big bold tabular percentage + full device name cleanly underneath
	pctStr := "—"
	if effLvl >= 0 {
		pctStr = fmt.Sprintf("%d%%", effLvl)
	}
	pctCol := pal.heroFg
	if isSleep {
		pctCol = pal.heroMuted
	} else if effLvl >= 0 && effLvl <= 15 && dev.State == battery.StateDischarging {
		pctCol = pal.critical
	}

	chartW := 86 * s
	chartX := r.X + r.W - 14*s - chartW
	leftW := chartX - inX - 10*s

	c.DrawThemeText(pal, pctStr, inX, r.Y+29*s, leftW, 27*s, 24*s, fwBold, pctCol, dtLeft)
	c.DrawUIText(dev.Name, inX, r.Y+56*s, leftW, 18*s, 12*s, fwSemibold, pal.heroFg, dtLeft)

	// 3) Middle right: Unified Apple-style vertical bar chart (12 bars, 0..100% honest scale)
	chartH := 28 * s
	chartY := r.Y + 31*s
	bars := resampleBatteryBars(dev.DischargeTrace, effLvl, 12)
	slotCol := rgbaCol(255, 255, 255, 14)
	c.DrawMetricBars(chartX, chartY, chartW, chartH, bars, 0, 100, barCol, slotCol, rgbaCol(0, 0, 0, 0), false, s)

	spanLbl := heroSparklineContextLabel(dev.DischargeTrace, tr)
	c.DrawThemeText(pal, spanLbl, chartX-6*s, r.Y+60*s, chartW+6*s, 13*s, 8.6*s, fwMedium, pal.heroMuted, dtRight)

	// 4) Unified semantic pill progress bar
	barY := r.Y + 78*s
	barH := 5.0 * s
	c.DrawThemedBatteryBarEx(inX, barY, inW, barH, effLvl, barCol, pal.heroTrack, pal, true, isFull, isCharging, isSleep, s, f.shimmerPhase())

	// 5) Subtle footer summary divider inside Hero card
	divY := r.Y + 90*s
	c.FillRect(inX, divY, inW, 1, rgbaCol(255, 255, 255, 14))
	footTxt := fleetSummary
	if footTxt == "" {
		footTxt = bentoTileSub(dev, now, tr)
	}
	chevCol := pal.heroMuted
	if isHovered {
		chevCol = pal.heroFg
	}
	c.DrawThemeText(pal, footTxt, inX, divY+4*s, inW-16*s, 16*s, 9.6*s, fwMedium, pal.heroMuted, dtLeft)
	c.DrawFluentGlyph(glyphChevronR, inX+inW-11*s, divY+5.5*s, 11*s, 13*s, 8.5*s, chevCol)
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

	pal := f.resolvedPalette(lightTheme)
	tr := i18n.T()
	c.FillAmbientBackdrop(pal, nil, nil)

	refNow := lastScan
	if refNow.IsZero() {
		refNow = time.Now()
	}

	padX := 14 * s
	contentW := w - padX*2
	headerH := flyoutHeaderH * s
	footerH := flyoutFooterH * s

	// === HEADER (48px): <- Voltar | Connection pill ===
	backTxtW := c.MeasureUIText(tr.Back, 13.5*s, fwSemibold)
	backW := 26*s + backTxtW + 10*s
	if backW < 76*s {
		backW = 76 * s
	}
	backR := rectF{X: padX - 4*s, Y: (headerH - 28*s) / 2, W: backW, H: 28 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "det:back", R: backR})
	backCol := pal.muted
	if f.hoverID == "det:back" || f.focusHitID == "det:back" {
		c.FillRoundedRect(backR.X, backR.Y, backR.W, backR.H, 7*s, pal.hoverBg)
		backCol = pal.fg
	}
	if !c.DrawFluentGlyph(glyphBack, padX, backR.Y, 16*s, backR.H, 12.5*s, backCol) {
		ax := padX + 5*s
		ay := headerH / 2
		c.DrawLine(ax+4*s, ay-4*s, ax, ay, 1.4*s, backCol)
		c.DrawLine(ax, ay, ax+4*s, ay+4*s, 1.4*s, backCol)
	}
	c.DrawUIText(tr.Back, padX+22*s, 0, backTxtW+6*s, headerH, 13.5*s, fwSemibold, pal.fg, dtLeft)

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

	// === 1) HERO SUMMARY CARD (82px) ===
	heroH := 82 * s
	heroR := rectF{X: padX, Y: curY, W: contentW, H: heroH}
	detBarCol := semanticBatteryColor(dev, pal)
	c.FillElevatedCard(heroR.X, heroR.Y, heroR.W, heroR.H, pal.heroRadius*s, pal.heroBg, pal.heroBgBottom, pal.heroBorder, rgbaCol(0, 0, 0, 0), 1*s)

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
		pctW := c.MeasureUIText(pctStr, 22*s, fwBold) + 8*s
		if pctW < 42*s {
			pctW = 42 * s
		}
		c.DrawUIText(pctStr, hInX+hInW-pctW, heroR.Y+14*s, pctW, 28*s, 22*s, fwBold, pal.heroFg, dtRight)

		nameW := (hInX + hInW - pctW - 6*s) - nameX
		detNameSz := 14 * s
		if c.MeasureUIText(dev.Name, detNameSz, fwBold) > nameW {
			detNameSz = 12.6 * s
		}
		if c.MeasureUIText(dev.Name, detNameSz, fwBold) > nameW {
			detNameSz = 11.6 * s
		}
		c.DrawUIText(dev.Name, nameX, heroR.Y+14*s, nameW, 20*s, detNameSz, fwBold, pal.heroFg, dtLeft)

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
		isFull := dev.State == battery.StateFull
		isCharging := dev.State == battery.StateCharging
		isSleep := dev.Level < 0 || dev.State == battery.StateSleeping || dev.State == battery.StateOffline
		c.DrawThemedBatteryBarEx(hInX, barY, hInW, barH, effLvl, detBarCol, pal.heroTrack, pal, true, isFull, isCharging, isSleep, s, f.shimmerPhase())
	}
	curY += heroH + 10*s

	// === 2) UNIFIED APPLE-STYLE BAR CHART CARD (96px) ===
	curveH := 96 * s
	curveR := rectF{X: padX, Y: curY, W: contentW, H: curveH}
	c.FillElevatedCard(curveR.X, curveR.Y, curveR.W, curveR.H, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, rgbaCol(0, 0, 0, 0), 1*s)

	cInX := curveR.X + 12*s
	cInW := curveR.W - 24*s
	c.DrawUIText(tr.DetailCurveTitle, cInX, curveR.Y+9*s, cInW-132*s, 15*s, 10.5*s, fwSemibold, pal.muted, dtLeft)
	if len(dev.DischargeTrace) >= 2 {
		firstS := dev.DischargeTrace[0]
		lastS := dev.DischargeTrace[len(dev.DischargeTrace)-1]
		spanDur := lastS.Time.Sub(firstS.Time)
		spanTxt := fmt.Sprintf("%d%% → %d%%", firstS.Level, lastS.Level)
		if durStr := formatTraceDuration(spanDur); durStr != "" {
			spanTxt += " · " + durStr
		}
		c.DrawUIText(spanTxt, cInX+cInW-148*s, curveR.Y+9*s, 148*s, 15*s, 10*s, fwSemibold, pal.fg, dtRight)

		bars := resampleBatteryBars(dev.DischargeTrace, effLvl, 24)
		slotCol := rgbaCol(pal.fg.R, pal.fg.G, pal.fg.B, 13)
		gridCol := rgbaCol(pal.fg.R, pal.fg.G, pal.fg.B, 14)
		c.DrawMetricBars(cInX, curveR.Y+29*s, cInW, 42*s, bars, 0, 100, detBarCol, slotCol, gridCol, true, s)

		// Time axis labels (start, midpoint, end) directly below bar chart
		axisY := curveR.Y + 75*s
		axisH := 14 * s
		multiDay := spanDur >= 24*time.Hour
		fmtTick := func(t time.Time) string {
			lt := t.Local()
			if multiDay {
				return lt.Format("02/01 15:04")
			}
			return lt.Format("15:04")
		}
		c.DrawUIText(fmtTick(firstS.Time), cInX, axisY, 76*s, axisH, 9.2*s, fwMedium, pal.faint, dtLeft)
		if spanDur >= 10*time.Minute {
			midT := firstS.Time.Add(spanDur / 2)
			c.DrawUIText(fmtTick(midT), cInX+(cInW-76*s)/2, axisY, 76*s, axisH, 9.2*s, fwMedium, pal.faint, dtCenter)
		}
		c.DrawUIText(fmtTick(lastS.Time), cInX+cInW-76*s, axisY, 76*s, axisH, 9.2*s, fwMedium, pal.faint, dtRight)
	} else {
		bars := resampleBatteryBars(dev.DischargeTrace, effLvl, 24)
		slotCol := rgbaCol(pal.fg.R, pal.fg.G, pal.fg.B, 12)
		gridCol := rgbaCol(pal.fg.R, pal.fg.G, pal.fg.B, 14)
		c.DrawMetricBars(cInX, curveR.Y+29*s, cInW, 42*s, bars, 0, 100, detBarCol, slotCol, gridCol, true, s)
		c.DrawUIText(tr.DetailCollecting, cInX, curveR.Y+75*s, cInW, 14*s, 9.5*s, fwRegular, pal.faint, dtCenter)
	}
	curY += curveH + 10*s

	// === 3) UNIFIED MATTE TELEMETRY STRIP (single clean card with hairline dividers, zero guessed ETAs) ===
	tCardH := 52 * s
	tColW := contentW / 3
	c.FillElevatedCard(padX, curY, contentW, tCardH, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, rgbaCol(0, 0, 0, 0), 1*s)

	drawStatCell := func(colIdx int, label, value string) {
		cx := padX + float32(colIdx)*tColW
		if colIdx > 0 {
			c.FillRect(cx, curY+11*s, 1, tCardH-22*s, pal.hairline)
		}
		c.DrawUIText(label, cx+11*s, curY+9*s, tColW-18*s, 14*s, 9.4*s, fwSemibold, pal.muted, dtLeft)
		if value == "" {
			value = "—"
		}
		c.DrawUIText(value, cx+11*s, curY+26*s, tColW-18*s, 18*s, 11.4*s, fwBold, pal.fg, dtLeft)
	}

	trendLbl := "Trend"
	if strings.HasPrefix(strings.ToLower(tr.Charging), "carreg") {
		trendLbl = "Variação"
	}
	drawStatCell(0, trendLbl, formatObservedBatteryTrend(dev.DischargeTrace, tr))

	sinceTxt := battery.FormatSinceCharge(dev.LastChargedAt, refNow)
	if strings.HasPrefix(sinceTxt, "Carga ") {
		sinceTxt = strings.TrimPrefix(sinceTxt, "Carga ")
		if len(sinceTxt) > 0 {
			r := []rune(sinceTxt)
			r[0] = []rune(strings.ToUpper(string(r[0])))[0]
			sinceTxt = string(r)
		}
	} else if strings.HasPrefix(sinceTxt, "Charged ") {
		sinceTxt = strings.TrimPrefix(sinceTxt, "Charged ")
		if len(sinceTxt) > 0 {
			r := []rune(sinceTxt)
			r[0] = []rune(strings.ToUpper(string(r[0])))[0]
			sinceTxt = string(r)
		}
	}
	drawStatCell(1, tr.DetailLastChargeLbl, sinceTxt)

	protoTxt := dev.Protocol
	if protoTxt == "" {
		protoTxt = dev.Connection
	}
	if len(dev.LinkedIDs) > 0 {
		if protoTxt != "" {
			protoTxt += " · " + tr.LinkedBadge
		} else {
			protoTxt = tr.LinkedBadge
		}
	}
	drawStatCell(2, tr.DetailProtocolLbl, protoTxt)
	curY += tCardH + 12*s

	// === 4) GROUPED WINDOWS 11 / iOS SETTINGS ACTION CARD + ISOLATED HIDE ACTION ===
	c.DrawUIText(tr.DetailActionsTitle, padX+2*s, curY, contentW, 15*s, 10.5*s, fwSemibold, pal.muted, dtLeft)
	curY += 18 * s

	barOn := f.cfg == nil || f.cfg.IsShownOnBar(dev.ID)
	alertMuted := false
	alertVal := tr.AlertDefault
	if f.cfg != nil {
		if f.cfg.IsAlertMuted(dev.ID) {
			alertMuted = true
			alertVal = tr.AlertMuted
		} else if ov, ok := f.cfg.Get().AlertOverrides[dev.ID]; ok && ov > 0 {
			alertVal = fmt.Sprintf("%d%%", ov)
		} else {
			alertVal = fmt.Sprintf("%s (%d%%)", tr.AlertDefault, f.cfg.Get().LowBatteryPercent)
		}
	}
	linkActive := len(dev.LinkedIDs) > 0
	linkLbl := tr.DetailLink
	if linkActive {
		linkLbl = tr.DetailUnlink
	}

	grpRowH := 34 * s
	grpH := grpRowH * 3
	grpRad := 12 * s
	grpR := rectF{X: padX, Y: curY, W: contentW, H: grpH}
	c.FillRoundedRect(grpR.X, grpR.Y, grpR.W, grpR.H, grpRad, pal.cardBg)

	rowBarID := fmt.Sprintf("act:bar:%d", idx)
	rowAlertID := fmt.Sprintf("act:alert:%d", idx)
	segIconID := fmt.Sprintf("act:icon:%d", idx)
	segRenameID := fmt.Sprintf("act:rename:%d", idx)
	segLinkID := fmt.Sprintf("act:link:%d", idx)
	hideID := fmt.Sprintf("act:hide:%d", idx)

	// Row 1: Show on Taskbar + real Win11 Toggle Switch
	r1 := rectF{X: grpR.X, Y: grpR.Y, W: grpR.W, H: grpRowH}
	f.hitAreas = append(f.hitAreas, hitArea{ID: rowBarID, R: r1})
	if f.hoverID == rowBarID || f.focusHitID == rowBarID {
		c.FillRoundedRect(r1.X+2*s, r1.Y+2*s, r1.W-4*s, r1.H-3*s, 9*s, pal.hoverBg)
	}
	r1IconCol := pal.muted
	if barOn {
		r1IconCol = pal.accent
	}
	c.DrawFluentGlyph(glyphPin, r1.X+11*s, r1.Y, 16*s, r1.H, 12.5*s, r1IconCol)
	swW := 34 * s
	swH := 18 * s
	swX := r1.X + r1.W - 12*s - swW
	c.DrawUIText(tr.ShowOnBar, r1.X+33*s, r1.Y, swX-(r1.X+33*s)-8*s, r1.H, 11.2*s, fwSemibold, pal.fg, dtLeft)
	f.drawWin11Switch(c, swX, r1.Y+(r1.H-swH)/2, swW, swH, barOn, f.hoverID == rowBarID, pal)

	// Hairline between Row 1 and Row 2
	c.FillRect(grpR.X+12*s, grpR.Y+grpRowH, grpR.W-24*s, 1, pal.hairline)

	// Row 2: Battery alert threshold + current value + chevron
	r2 := rectF{X: grpR.X, Y: grpR.Y + grpRowH, W: grpR.W, H: grpRowH}
	f.hitAreas = append(f.hitAreas, hitArea{ID: rowAlertID, R: r2})
	if f.hoverID == rowAlertID || f.focusHitID == rowAlertID {
		c.FillRoundedRect(r2.X+2*s, r2.Y+1.5*s, r2.W-4*s, r2.H-3*s, 8*s, pal.hoverBg)
	}
	bellGlyph := glyphBell
	bellCol := pal.muted
	valCol := pal.muted
	if alertMuted {
		bellGlyph = glyphBellOff
		bellCol = pal.caution
		valCol = pal.caution
	} else if f.cfg != nil {
		if ov, ok := f.cfg.Get().AlertOverrides[dev.ID]; ok && ov > 0 {
			bellCol = pal.accent
			valCol = pal.accent
		}
	}
	c.DrawFluentGlyph(bellGlyph, r2.X+11*s, r2.Y, 16*s, r2.H, 12.5*s, bellCol)
	chevX := r2.X + r2.W - 23*s
	c.DrawFluentGlyph(glyphChevronR, chevX, r2.Y+0.5*s, 12*s, r2.H, 9.0*s, pal.faint)
	valW := c.MeasureUIText(alertVal, 10.5*s, fwSemibold) + 4*s
	if valW > 116*s {
		valW = 116 * s
	}
	valX := chevX - valW - 4*s
	c.DrawUIText(alertVal, valX, r2.Y, valW, r2.H, 10.5*s, fwSemibold, valCol, dtRight)
	c.DrawUIText(tr.AlertMenu, r2.X+33*s, r2.Y, valX-(r2.X+33*s)-6*s, r2.H, 11.2*s, fwSemibold, pal.fg, dtLeft)

	// Hairline between Row 2 and Row 3
	c.FillRect(grpR.X+12*s, grpR.Y+grpRowH*2, grpR.W-24*s, 1, pal.hairline)

	// Row 3: 3 segmented customization actions (Icon · Rename · Link) inside the grouped card footer
	type segAction struct {
		id     string
		label  string
		glyph  string
		active bool
		isDev  bool
	}
	segs := []segAction{
		{id: segIconID, label: tr.DetailIcon, isDev: true},
		{id: segRenameID, label: tr.DetailRename, glyph: glyphEdit},
		{id: segLinkID, label: linkLbl, glyph: glyphLink, active: linkActive},
	}
	segW := grpR.W / 3
	r3Y := grpR.Y + grpRowH*2
	for si, sg := range segs {
		sr := rectF{X: grpR.X + float32(si)*segW, Y: r3Y, W: segW, H: grpRowH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: sg.id, R: sr})
		if si > 0 {
			c.FillRect(sr.X, r3Y+7*s, 1, grpRowH-14*s, pal.hairline)
		}
		if f.hoverID == sg.id || f.focusHitID == sg.id {
			c.FillRoundedRect(sr.X+3*s, sr.Y+2.5*s, sr.W-6*s, sr.H-5*s, 8*s, pal.hoverBg)
		}
		fg := pal.fg
		icCol := pal.muted
		if sg.active {
			fg = pal.accent
			icCol = pal.accent
		}
		lblW := c.MeasureUIText(sg.label, 10.8*s, fwSemibold)
		icW := 13 * s
		totW := icW + 5*s + lblW
		if totW > sr.W-10*s {
			totW = sr.W - 10*s
		}
		sx := sr.X + (sr.W-totW)/2
		if sg.isDev {
			c.DrawFluentDeviceIcon(dev.Type, sx, sr.Y+(sr.H-14*s)/2, 14*s, 11.5*s, icCol)
		} else {
			c.DrawFluentGlyph(sg.glyph, sx, sr.Y, icW, sr.H, 11.5*s, icCol)
		}
		c.DrawUIText(sg.label, sx+icW+5*s, sr.Y, sr.X+sr.W-(sx+icW+5*s)-4*s, sr.H, 10.8*s, fwSemibold, fg, dtLeft)
	}

	c.StrokeRoundedRect(grpR.X, grpR.Y, grpR.W, grpR.H, grpRad, 1*s, pal.cardBorder)

	curY += grpH + 8*s

	// Isolated destructive action below the grouped card (prevents accidental clicks, keeps clean clearance above footer)
	hideH := 30 * s
	hideR := rectF{X: padX, Y: curY, W: contentW, H: hideH}
	f.hitAreas = append(f.hitAreas, hitArea{ID: hideID, R: hideR})
	hideBg := pal.cardBg
	hideBdr := pal.cardBorder
	hideIconCol := rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 195)
	hideFg := pal.muted
	if f.hoverID == hideID || f.focusHitID == hideID {
		hideBg = pal.dangerBg
		hideBdr = rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 145)
		hideIconCol = pal.critical
		hideFg = pal.critical
	}
	c.FillRoundedRect(hideR.X, hideR.Y, hideR.W, hideR.H, 10*s, hideBg)
	c.StrokeRoundedRect(hideR.X, hideR.Y, hideR.W, hideR.H, 10*s, 1*s, hideBdr)
	hideTxtW := c.MeasureUIText(tr.HideDevice, 10.8*s, fwSemibold)
	hideTotW := 13*s + 6*s + hideTxtW
	hideStartX := hideR.X + (hideR.W-hideTotW)/2
	c.DrawFluentGlyph(glyphHide, hideStartX, hideR.Y, 13*s, hideR.H, 11.5*s, hideIconCol)
	c.DrawUIText(tr.HideDevice, hideStartX+19*s, hideR.Y, hideTxtW+4*s, hideR.H, 10.8*s, fwSemibold, hideFg, dtLeft)

	// === FOOTER (38px): Voltar (never quit the whole app from Device Details) ===
	footY := h - footerH
	f.renderInlineBanner(c, pal, s, w, footY)
	c.ClearRect(0, footY, w, footerH, pal.bg)
	backFootW := c.MeasureUIText(tr.Back, 11*s, fwSemibold) + 20*s
	if backFootW < 56*s {
		backFootW = 56 * s
	}
	backFootH := 26 * s
	backFootR := rectF{X: w - padX - backFootW, Y: footY + (footerH-backFootH)/2, W: backFootW, H: backFootH}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "det:back:foot", R: backFootR})
	backFootCol := pal.muted
	if f.hoverID == "det:back:foot" || f.focusHitID == "det:back:foot" {
		c.FillRoundedRect(backFootR.X, backFootR.Y, backFootR.W, backFootR.H, 7*s, pal.hoverBg)
		backFootCol = pal.fg
	}
	c.DrawUIText(tr.Back, backFootR.X, backFootR.Y, backFootR.W, backFootR.H, 11*s, fwSemibold, backFootCol, dtCenter)
	f.drawFocusedHitRing(c, pal, s)
}

func (f *Flyout) renderBentoTile(c *canvas, idx int, dev battery.DeviceBattery, r rectF, now time.Time, pal uiPalette, tr i18n.Strings) {
	s := f.scale
	rowID := fmt.Sprintf("row:%d", idx)
	f.hitAreas = append(f.hitAreas, hitArea{ID: rowID, R: r})

	isHovered := f.hoverID == rowID
	isFocused := f.focusIdx == idx
	effLvl := dev.EffectiveLevel()
	isSleep := dev.Level < 0 || dev.State == battery.StateSleeping || dev.State == battery.StateOffline
	isCharging := dev.State == battery.StateCharging
	isFull := dev.State == battery.StateFull

	// Unified semantic battery color (green >35%, amber <=35%, red <=15%, accent charging, slate offline)
	stateCol := semanticBatteryColor(dev, pal)

	tileRad := pal.cardRadius * s
	cardFillTop := pal.cardBg
	cardFillBot := pal.cardBgBottom
	sheenCol := pal.cardTopSheen
	if isSleep {
		// Visually separate offline/standby cards from active devices while preserving translucency
		cardFillTop = dimOverlayColor(pal.cardBg, pal.bg, 0.45)
		cardFillBot = dimOverlayColor(pal.cardBgBottom, pal.bg, 0.45)
		sheenCol = rgbaCol(0, 0, 0, 0)
	}

	bdrCol := pal.cardBorder
	if isSleep {
		bdrCol = dimOverlayColor(pal.cardBorder, pal.bg, 0.38)
	}
	bdrW := pal.borderWidth * s
	if f.dragMoved && f.dragTarget == idx && f.dragRow != idx {
		bdrCol = pal.accent
		bdrW = 2.0 * s
	} else if isFocused {
		bdrCol = pal.accent
		bdrW = 1.4 * s
	} else if isHovered {
		if pal.light {
			bdrCol = rgbaCol(15, 23, 42, 46)
		} else {
			bdrCol = rgbaCol(255, 255, 255, 44)
		}
	}
	c.FillElevatedCard(r.X, r.Y, r.W, r.H, tileRad, cardFillTop, cardFillBot, bdrCol, sheenCol, bdrW)
	if isHovered {
		c.FillRoundedRect(r.X, r.Y, r.W, r.H, tileRad, pal.hoverBg)
	}

	inX := r.X + 12*s
	inW := r.W - 24*s

	// 1) Top row: single calm monochrome device icon box + discreet subtle brand glyph (no noisy white circle)
	// + spacious right-aligned percentage & status badge
	boxSz := 30 * s
	boxY := r.Y + 11*s
	boxRad := 9 * s
	boxBg := pal.iconBoxBg
	iconCol := pal.fg
	if isSleep {
		boxBg = dimOverlayColor(pal.iconBoxBg, pal.bg, 0.42)
		iconCol = pal.faint
	}
	c.FillRoundedRect(inX, boxY, boxSz, boxSz, boxRad, boxBg)
	c.DrawFluentDeviceIcon(dev.Type, inX+4*s, boxY+4*s, boxSz-8*s, 14*s, iconCol)

	iconClusterEndX := inX + boxSz
	if b := f.resolveDeviceBrand(dev); b.ID != battery.BrandUnknown {
		// Subtle monochrome brand micro-mark tucked calmly next to the icon box (zero white blob clutter)
		bSz := 18 * s
		bx := inX + boxSz + 5*s
		by := boxY + (boxSz-bSz)/2
		bFg := pal.muted
		if isSleep {
			bFg = pal.faint
		}
		c.DrawBrandIcon(b.ID, bx+1*s, by+1*s, bSz-2*s, bSz-2*s, bFg)
		iconClusterEndX = bx + bSz
	}

	pctStr := "—"
	if effLvl >= 0 {
		pctStr = fmt.Sprintf("%d%%", effLvl)
	}
	pctCol := pal.fg
	if isSleep {
		pctCol = pal.faint
	} else if effLvl >= 0 && effLvl <= 15 && dev.State == battery.StateDischarging {
		pctCol = pal.critical
	}
	badgeTxt, badgeCol := bentoTileBadge(dev, pal, tr)
	if isSleep {
		badgeCol = pal.faint
	}

	rightX := iconClusterEndX + 5*s
	rightW := (inX + inW) - rightX
	c.DrawThemeText(pal, pctStr, rightX, r.Y+9*s, rightW, 21*s, 17*s, fwBold, pctCol, dtRight)
	c.DrawThemeText(pal, badgeTxt, rightX, r.Y+29*s, rightW, 14*s, 9.5*s, fwBold, badgeCol, dtRight)

	// 2) Middle: Device name (wraps cleanly up to 2 lines to avoid awkward mid-word truncation) + non-duplicate subtitle
	titleCol := pal.fg
	subCol := pal.muted
	if isSleep {
		titleCol = blendRGB(pal.fg, pal.muted, 0.48)
		subCol = pal.faint
	}

	nameSize := 11.8 * s
	nameY := r.Y + 50*s
	sub := bentoTileSub(dev, now, tr)
	hasTWS := len(dev.SubBatteries) > 0
	fitSingle := c.MeasureUIText(dev.Name, nameSize, fwSemibold) <= inW
	if !fitSingle && c.MeasureUIText(dev.Name, 10.8*s, fwSemibold) <= inW {
		nameSize = 10.8 * s
		fitSingle = true
	}
	if fitSingle || hasTWS {
		if !fitSingle {
			nameSize = 10.8 * s
		}
		c.DrawUIText(dev.Name, inX, nameY, inW, 18*s, nameSize, fwSemibold, titleCol, dtLeft)
		subAvailW := inW
		if isHovered {
			subAvailW -= 12 * s
			c.DrawFluentGlyph(glyphChevronR, inX+inW-10*s, r.Y+70*s, 10*s, 14*s, 8.5*s, pal.muted)
		}
		if sub != "" {
			c.DrawThemeText(pal, sub, inX, r.Y+69*s, subAvailW, 15*s, 10*s, fwRegular, subCol, dtLeft)
		}
	} else {
		// Tight 2-line layout with clean end-ellipsis — never vertically slices line 2
		lines := c.DrawUIText2Lines(dev.Name, inX, r.Y+46*s, inW, 13.8*s, 11.0*s, fwSemibold, titleCol)
		subY := r.Y + 78*s
		if lines <= 1 {
			subY = r.Y + 69*s
		}
		subAvailW := inW
		if isHovered {
			subAvailW -= 12 * s
			c.DrawFluentGlyph(glyphChevronR, inX+inW-10*s, subY+1*s, 10*s, 13*s, 8.5*s, pal.muted)
		}
		if sub != "" {
			c.DrawThemeText(pal, sub, inX, subY, subAvailW, 14*s, 9.6*s, fwRegular, subCol, dtLeft)
		}
	}

	// 3) Bottom: either clean TWS sub-battery chips OR unified semantic battery progress bar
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
			c.FillRoundedRect(cx, chipY, chipW, chipH, pal.chipRadius*s, cBg)
			c.DrawThemeText(pal, valTxt, cx, chipY, chipW, chipH, 9*s, fwSemibold, cFg, dtCenter)
			cx += chipW + gap
		}
	} else {
		barH := 5.5 * s
		barY := r.Y + r.H - 14.5*s
		trackCol := pal.track
		if isSleep {
			trackCol = dimOverlayColor(pal.track, pal.bg, 0.40)
		}
		c.DrawThemedBatteryBarEx(inX, barY, inW, barH, effLvl, stateCol, trackCol, pal, false, isFull, isCharging, isSleep, s, f.shimmerPhase())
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
	if id != "exit" {
		f.clearConfirmQuit()
	}
	if strings.HasPrefix(id, "banner:") {
		f.handleBannerAction(id)
		return
	}
	if strings.HasPrefix(id, "cfg:") {
		f.handleSettingsClick(id)
		return
	}
	if strings.HasPrefix(id, "act:") {
		f.handleDetailAction(id)
		return
	}
	switch id {
	case "tip:dismiss":
		if f.cfg != nil {
			_ = f.cfg.SetOnboardingDone(true)
		}
		f.hoverID = ""
		f.focusHitID = ""
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
	case "empty:hidden":
		f.settingsMode = true
		f.settingsTab = settingsTabSystem
		f.settingsHiddenView = true
		f.scrollY = 0
		f.hoverID = ""
		f.focusIdx = -1
		f.focusHitID = ""
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
	case "empty:diag":
		f.exportDiagnostics()
	case "empty:reportdevice", "home:reportdevice":
		f.reportMissingDevice()
	case "det:back", "det:back:foot":
		f.cancelInlineRename()
		f.expandedID = ""
		f.scrollY = 0
		f.hoverID = ""
		f.focusHitID = ""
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
		f.focusHitID = ""
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
	case "exit":
		if !f.isConfirmQuitActive() {
			f.armConfirmQuit()
			return
		}
		f.clearConfirmQuit()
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
			f.showBanner(i18n.T().BannerUnlinked, "", "", false, 4*time.Second)
			f.mgr.TriggerRefresh()
		} else {
			f.showLinkDeviceMenu(dev, devices)
		}
	case "hide":
		if f.expandedID == dev.ID {
			f.expandedID = ""
			f.focusHitID = ""
		}
		_ = f.cfg.SetHidden(dev.ID, true)
		tr := i18n.T()
		f.showBanner(fmt.Sprintf(tr.BannerHiddenFmt, dev.Name), tr.BannerUndo, "banner:undo:hide:"+dev.ID, false, 6*time.Second)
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

	tr := i18n.T()
	hintPtr, _ := syscall.UTF16PtrFromString(tr.LinkMenuHint)
	procAppendMenuW.Call(menu, mfString|mfGrayed, 0, uintptr(unsafe.Pointer(hintPtr)))
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)

	targets := compatibleLinkTargets(dev, devices)
	if len(targets) == 0 {
		nonePtr, _ := syscall.UTF16PtrFromString(tr.LinkNoCompatible)
		procAppendMenuW.Call(menu, mfString|mfGrayed, 0, uintptr(unsafe.Pointer(nonePtr)))
	} else {
		for i, other := range targets {
			label := fmt.Sprintf("%s (%s)", other.Name, other.Connection)
			ptr, _ := syscall.UTF16PtrFromString(label)
			procAppendMenuW.Call(menu, mfString, uintptr(5000+i), uintptr(unsafe.Pointer(ptr)))
		}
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
		f.showBanner(fmt.Sprintf(tr.BannerLinkedFmt, target.Name), tr.BannerUndo, "banner:undo:link:"+dev.ID, false, 6*time.Second)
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

	// Dual-mode linking submenu (or Unlink if already linked), filtered to compatible device pairs
	var linkTargets []battery.DeviceBattery
	if len(dev.LinkedIDs) > 0 {
		appendTo(menu, mfString, rowCmdUnlink, tr.UnlinkDevices)
	} else if dev.Type != battery.TypeLaptop && len(devices) > 1 {
		linkSub, _, _ := procCreatePopupMenu.Call()
		if linkSub != 0 {
			appendTo(linkSub, mfString|mfGrayed, 0, tr.LinkMenuHint)
			appendTo(linkSub, mfSeparator, 0, "")
			linkTargets = compatibleLinkTargets(dev, devices)
			if len(linkTargets) == 0 {
				appendTo(linkSub, mfString|mfGrayed, 0, tr.LinkNoCompatible)
			} else {
				for i, other := range linkTargets {
					appendTo(linkSub, mfString, uintptr(rowCmdLinkBase+i), fmt.Sprintf("%s (%s)", other.Name, other.Connection))
				}
			}
			appendTo(menu, mfPopup, linkSub, tr.LinkWith)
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
		f.showBanner(tr.BannerUnlinked, "", "", false, 4*time.Second)
		f.mgr.TriggerRefresh()
	case cmd >= rowCmdLinkBase && int(cmd-rowCmdLinkBase) < len(linkTargets):
		target := linkTargets[cmd-rowCmdLinkBase]
		_ = f.cfg.LinkDevice(target.ID, dev.ID)
		f.showBanner(fmt.Sprintf(tr.BannerLinkedFmt, target.Name), tr.BannerUndo, "banner:undo:link:"+dev.ID, false, 6*time.Second)
		f.mgr.TriggerRefresh()
	case cmd == rowCmdBrandAuto:
		_ = f.cfg.SetCustomBrand(dev.ID, "")
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
	case cmd == rowCmdBrandNone:
		_ = f.cfg.SetCustomBrand(dev.ID, "none")
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
	case cmd >= rowCmdBrandBase && int(cmd-rowCmdBrandBase) < len(brands):
		_ = f.cfg.SetCustomBrand(dev.ID, string(brands[cmd-rowCmdBrandBase].ID))
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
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
		f.showBanner(fmt.Sprintf(tr.BannerHiddenFmt, dev.Name), tr.BannerUndo, "banner:undo:hide:"+dev.ID, false, 6*time.Second)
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
		case timerShimmer:
			if f.IsVisible() && !f.settingsMode && !f.animActive {
				procInvalidateRect.Call(hwnd, 0, 0)
			} else if !f.IsVisible() || f.settingsMode {
				f.stopShimmerTimer()
			}
			return 0
		case timerConfirmQuit:
			f.clearConfirmQuit()
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		case timerBanner:
			f.clearBanner()
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		case timerMascotAnim:
			if !f.wantsMascotAnim() {
				f.stopMascotAnimTimer()
				return 0
			}
			f.mascotTick++
			if !f.animActive {
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
		return 0
	case wmChar:
		if f.recordingHotkeySlot != "" {
			return 0
		}
		if f.handleRenameChar(rune(wParam)) {
			return 0
		}
	case wmSysKeyDown:
		if f.handleHotkeyRecordKey(uint32(wParam), true) {
			return 0
		}
	case wmKeyDown:
		if f.handleHotkeyRecordKey(uint32(wParam), false) {
			return 0
		}
		if f.handleRenameKeyDown(wParam) {
			return 0
		}
		switch wParam {
		case vkEscape:
			if f.isConfirmQuitActive() {
				f.clearConfirmQuit()
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
			f.focusHitID = ""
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
			delta := 1
			if isShiftKeyDown() {
				delta = -1
			}
			f.moveKeyboardFocus(delta)
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		case vkRight:
			if f.settingsMode && !f.settingsHiddenView {
				if f.focusHitID == "" || strings.HasPrefix(f.focusHitID, "cfg:tab:") {
					f.settingsTab = (f.settingsTab + 1) % 4
					f.scrollY = 0
					f.hoverID = ""
					if f.focusHitID != "" {
						f.focusHitID = fmt.Sprintf("cfg:tab:%d", f.settingsTab)
					}
					f.repositionAndResize(false)
					procInvalidateRect.Call(hwnd, 0, 0)
					return 0
				}
				f.moveKeyboardFocus(1)
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
			if f.settingsMode && f.settingsHiddenView {
				f.moveKeyboardFocus(1)
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
			if f.expandedID != "" {
				f.moveKeyboardFocus(1)
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
			devices, _ := f.mgr.Snapshot()
			if len(devices) > 0 {
				f.focusHitID = ""
				f.focusIdx++
				if f.focusIdx >= len(devices) {
					f.focusIdx = 0
				}
				f.ensureRowVisible(f.focusIdx, devices)
				procInvalidateRect.Call(hwnd, 0, 0)
			} else {
				f.moveKeyboardFocus(1)
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		case vkLeft:
			if f.settingsMode && !f.settingsHiddenView {
				if f.focusHitID == "" || strings.HasPrefix(f.focusHitID, "cfg:tab:") {
					f.settingsTab = (f.settingsTab + 3) % 4
					f.scrollY = 0
					f.hoverID = ""
					if f.focusHitID != "" {
						f.focusHitID = fmt.Sprintf("cfg:tab:%d", f.settingsTab)
					}
					f.repositionAndResize(false)
					procInvalidateRect.Call(hwnd, 0, 0)
					return 0
				}
				f.moveKeyboardFocus(-1)
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
			if f.settingsMode && f.settingsHiddenView {
				f.moveKeyboardFocus(-1)
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
			if f.expandedID != "" {
				f.moveKeyboardFocus(-1)
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
			devices, _ := f.mgr.Snapshot()
			if len(devices) > 0 {
				f.focusHitID = ""
				if f.focusIdx <= 0 {
					f.focusIdx = len(devices) - 1
				} else {
					f.focusIdx--
				}
				f.ensureRowVisible(f.focusIdx, devices)
				procInvalidateRect.Call(hwnd, 0, 0)
			} else {
				f.moveKeyboardFocus(-1)
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		case vkDown:
			if f.settingsMode || f.expandedID != "" {
				if !f.moveKeyboardFocus(1) && f.settingsMode && f.maxScrollY > 0 {
					f.scrollY += 36 * f.scale
					if f.scrollY > f.maxScrollY {
						f.scrollY = f.maxScrollY
					}
				}
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
			devices, _ := f.mgr.Snapshot()
			if len(devices) > 0 {
				f.focusHitID = ""
				f.focusIdx++
				if f.focusIdx >= len(devices) {
					f.focusIdx = 0
				}
				f.ensureRowVisible(f.focusIdx, devices)
				procInvalidateRect.Call(hwnd, 0, 0)
			} else {
				f.moveKeyboardFocus(1)
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		case vkUp:
			if f.settingsMode || f.expandedID != "" {
				if !f.moveKeyboardFocus(-1) && f.settingsMode && f.maxScrollY > 0 {
					f.scrollY -= 36 * f.scale
					if f.scrollY < 0 {
						f.scrollY = 0
					}
				}
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
			devices, _ := f.mgr.Snapshot()
			if len(devices) > 0 {
				f.focusHitID = ""
				if f.focusIdx <= 0 {
					f.focusIdx = len(devices) - 1
				} else {
					f.focusIdx--
				}
				f.ensureRowVisible(f.focusIdx, devices)
				procInvalidateRect.Call(hwnd, 0, 0)
			} else {
				f.moveKeyboardFocus(-1)
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		case vkReturn, vkSpace:
			if f.focusHitID != "" {
				f.handleClick(f.focusHitID)
				return 0
			}
			if !f.settingsMode && f.expandedID == "" && f.focusIdx >= 0 {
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
			if strings.HasPrefix(id, "mascot:") {
				f.mascotTick = 0 // start hover bounce cleanly from frame 0
			}
			f.syncMascotAnimTimer()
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
		if strings.HasPrefix(id, "mascot:") {
			// Clicking Bento-Bot replays the friendly greeting hop!
			f.mascotTick = 0
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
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
		f.focusHitID = ""
		if id != "" {
			f.handleClick(id)
		} else if f.isConfirmQuitActive() {
			f.clearConfirmQuit()
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmRButtonUp:
		x := float32(int16(lParam & 0xFFFF))
		y := float32(int16((lParam >> 16) & 0xFFFF))
		id := f.hitTest(x, y)
		if strings.HasPrefix(id, "mascot:") {
			// Clicking Bento-Bot replays the friendly greeting hop!
			f.mascotTick = 0
			procInvalidateRect.Call(hwnd, 0, 0)
			return 0
		}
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

// focusableHitIDs returns unique interactive hitArea IDs sorted top-to-bottom, left-to-right
// so Tab/Shift+Tab and arrow keys move predictably across Home, Details, and Settings.
func (f *Flyout) focusableHitIDs() []string {
	if len(f.hitAreas) == 0 {
		return nil
	}
	type item struct {
		id string
		y  float32
		x  float32
	}
	seen := make(map[string]bool, len(f.hitAreas))
	items := make([]item, 0, len(f.hitAreas))
	for _, ha := range f.hitAreas {
		if ha.ID == "" || strings.HasPrefix(ha.ID, "mascot:") || seen[ha.ID] {
			continue
		}
		seen[ha.ID] = true
		items = append(items, item{id: ha.ID, y: ha.R.Y, x: ha.R.X})
	}
	// Stable visual order: group elements within 12px vertically into the same row, then sort left-to-right
	tol := 12 * f.scale
	if tol < 8 {
		tol = 8
	}
	for i := 1; i < len(items); i++ {
		for j := i; j > 0; j-- {
			a, b := items[j-1], items[j]
			dy := a.y - b.y
			swap := false
			if dy > tol {
				swap = true
			} else if dy >= -tol && a.x > b.x {
				swap = true
			}
			if !swap {
				break
			}
			items[j-1], items[j] = items[j], items[j-1]
		}
	}
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.id
	}
	return out
}

// moveKeyboardFocus advances keyboard focus across interactive controls in the current view.
func (f *Flyout) moveKeyboardFocus(delta int) bool {
	ids := f.focusableHitIDs()
	if len(ids) == 0 {
		return false
	}
	curIdx := -1
	for i, id := range ids {
		if id == f.focusHitID {
			curIdx = i
			break
		}
	}
	var nextIdx int
	if curIdx < 0 {
		if delta >= 0 {
			nextIdx = 0
		} else {
			nextIdx = len(ids) - 1
		}
	} else {
		nextIdx = (curIdx + delta) % len(ids)
		if nextIdx < 0 {
			nextIdx += len(ids)
		}
	}
	f.focusHitID = ids[nextIdx]
	f.focusIdx = -1

	// If navigating in a scrollable Settings tab and we wrapped or hit viewport edges, nudge scroll
	if f.settingsMode && f.maxScrollY > 0 {
		for _, ha := range f.hitAreas {
			if ha.ID == f.focusHitID {
				contentTop := (settingsHeaderH + settingsTabsWrapH) * f.scale
				if f.settingsHiddenView {
					contentTop = settingsHeaderH * f.scale
				}
				if ha.R.Y <= contentTop+8*f.scale && f.scrollY > 0 && delta < 0 {
					f.scrollY -= 44 * f.scale
					if f.scrollY < 0 {
						f.scrollY = 0
					}
				} else if ha.R.H < 18*f.scale && f.scrollY < f.maxScrollY && delta > 0 {
					f.scrollY += 44 * f.scale
					if f.scrollY > f.maxScrollY {
						f.scrollY = f.maxScrollY
					}
				}
				break
			}
		}
	}
	return true
}
