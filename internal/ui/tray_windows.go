//go:build windows

package ui

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/appenv"
	"vylt/internal/autostart"
	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/github"
	"vylt/internal/hwmon"
	"vylt/internal/i18n"
	"vylt/internal/media"
	"vylt/internal/study"
	"vylt/internal/updater"
	"vylt/internal/wincom"
)

var (
	procRegisterPowerSettingNotification   = modUser32.NewProc("RegisterPowerSettingNotification")
	procUnregisterPowerSettingNotification = modUser32.NewProc("UnregisterPowerSettingNotification")

	// GUID_CONSOLE_DISPLAY_STATE {6FE69556-704A-47A0-8F24-C28D936FDA47}
	guidConsoleDisplayState = [16]byte{
		0x56, 0x95, 0xE6, 0x6F,
		0x4A, 0x70,
		0xA0, 0x47,
		0x8F, 0x24, 0xC2, 0x8D, 0x93, 0x6F, 0xDA, 0x47,
	}
)

type powerBroadcastSetting struct {
	PowerSetting [16]byte
	DataLength   uint32
	Data         [4]byte
}

const (
	wmTrayCallback      = wmApp + 1
	wmAppRefreshUI      = wmApp + 2
	wmAppLowAlert       = wmApp + 3
	wmAppFullAlert      = wmApp + 4
	wmAppUpdateStatus   = wmApp + 5
	wmAppUpdateProgress = wmApp + 6
	wmAppToastAction    = wmApp + 7
	wmAppRefreshMedia   = wmApp + 8
	wmAppShowFlyout     = wmApp + 9
	wmAppRefreshHw      = wmApp + 10
	wmAppPawnIOStatus   = wmApp + 11
	wmAppRefreshStudy   = wmApp + 12
	wmAppStudyComplete  = wmApp + 13
	wmAppRefreshGitHub  = wmApp + 14
	wmAppGitHubCI       = wmApp + 15
	wmSettingChange     = 0x001A
	wmPowerBroadcast    = 0x0218
	wmDwmColorChanged   = 0x0320

	pbtApmResumeSuspend    = 0x0007
	pbtApmResumeAutomatic  = 0x0012
	pbtPowerSettingChange  = 0x8013

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010
	nifGUID    = 0x00000020

	niifInfo    = 0x00000001
	niifWarning = 0x00000002
	niifError   = 0x00000003

	mfString    = 0x00000000
	mfSeparator = 0x00000800
	mfChecked   = 0x00000008
	mfUnchecked = 0x00000000

	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020
	tpmReturnCmd   = 0x0100

	cmdOpen           = 1001
	cmdRefresh        = 1002
	cmdTaskbarWidget     = 1003
	cmdTaskbarCompact    = 1004
	cmdTaskbarVyltLogo   = 1019
	cmdTaskbarBrandBadge = 1018
	cmdResetWidgetPos    = 1005
	cmdMediaWidget    = 1014
	cmdMediaCompactT  = 1015
	cmdResetMediaPosT = 1016
	cmdHwWidgetT      = 1020
	cmdHwCompactT     = 1021
	cmdResetHwPosT    = 1022
	cmdBattPosAuto    = 1023
	cmdBattPosLeft    = 1024
	cmdBattPosRight   = 1025
	cmdMediaPosAutoT  = 1026
	cmdMediaPosLeftT  = 1027
	cmdMediaPosRightT = 1028
	cmdMediaVinylT    = 1029
	cmdMediaAudioBatT = 1030
	cmdHwPosAutoT     = 1031
	cmdHwPosLeftT     = 1032
	cmdHwPosRightT    = 1033
	cmdHwTempsT       = 1034
	cmdStudyOpenT     = 1040
	cmdStudyToggleT   = 1041
	cmdStudyWidgetT   = 1042
	cmdStudyCompactT  = 1043
	cmdStudyPosAutoT  = 1044
	cmdStudyPosLeftT  = 1045
	cmdStudyPosRightT = 1046
	cmdResetStudyPosT = 1047
	cmdProfileFull    = 1048
	cmdProfileStudy   = 1049
	cmdProfileGame    = 1050
	cmdDevMode        = 1051
	cmdProfileDev     = 1052
	cmdGHOpenT        = 1053
	cmdGHRefreshT     = 1054
	cmdGHWidgetT      = 1055
	cmdGHCompactT     = 1056
	cmdGHPosAutoT     = 1057
	cmdGHPosLeftT     = 1058
	cmdGHPosRightT    = 1059
	cmdResetGHPosT    = 1060
	cmdLockBarPos     = 1017
	cmdWinTaskbarCfg  = 1006
	cmdAutostart      = 1007
	cmdAlerts         = 1008
	cmdFullAlert      = 1009
	cmdAutoHideOff    = 1010
	cmdUnhideAll      = 1011
	cmdConfig         = 1012
	cmdExit           = 1013

	timerDeviceChangeDebounce = 1
	timerTrayRetry            = 2
	timerMemoryTrim           = 3
	timerUpdateCheck          = 4
	timerDeferredAlerts       = 5
	timerZOrderSettle         = 6
	timerFirstRunShow         = 7
	dbtDevnodesChanged        = 0x0007
)

// Stable GUID so Windows 11 remembers if the user promotes Vylt out of the ^ overflow box.
var vyltTrayGUID = [16]byte{
	0x91, 0x4E, 0x7A, 0xC3, 0x2F, 0x8B, 0x4D, 0x16,
	0xA5, 0x09, 0x3C, 0x7E, 0x1B, 0x62, 0x84, 0xF0,
}

type notifyIconDataW struct {
	CbSize           uint32
	Hwnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

type msgStruct struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type toastActionMsg struct {
	action   string
	deviceID string
}

type App struct {
	hwnd             uintptr
	flyout           *Flyout
	widget           *TaskbarWidget
	mediaMgr         *media.Manager
	mediaWidget      *MediaWidget
	mediaFlyout      *MediaFlyout
	hwMgr            *hwmon.Manager
	hwWidget         *HardwareWidget
	hwFlyout         *HardwareFlyout
	studyMgr         *study.Manager
	ambientPlayer    *study.AmbientPlayer
	ghMgr            *github.Manager
	ghWidget         *GitHubWidget
	ghFlyout         *GitHubFlyout
	studyWidget      *StudyWidget
	studyFlyout      *StudyFlyout
	hotkeys          *HotkeyManager
	osd              *HotkeyOSD
	mgr              *battery.Manager
	cfg              *config.Store
	currentIcon      uintptr
	trayAdded        bool
	taskbarCreatedId uint32
	fgEventHook      uintptr
	powerNotifyReg   uintptr
	displayOff       bool
	pawnDoneNotice   string

	alertMu         sync.Mutex
	lowAlertQueue   []battery.LowAlertEvent
	fullAlertQueue  []battery.DeviceBattery
	deferredLow     []battery.LowAlertEvent
	deferredFull      []battery.DeviceBattery
	toastActionQ      []toastActionMsg
	studyCompleteQ    []study.PhaseCompleteEvent
	ciAlertQueue      []github.CIStatus
	deferredCI        []github.CIStatus
	ghNoticeQueue     []string
	ghImportErr       string
	ghImportFinished  bool
	studyAutoMutedMic bool
	lastStudyFocusRun bool
	lastFocusRunning  bool
	duckedApps        map[string]float32
	updPhase          string
	updPct           int
	updShouldQuit    bool
	updErrKind       updater.ErrorKind
	updateChecking   bool
	updateCheckErr   updater.ErrorKind
	pendingUpdateRel *updater.ReleaseInfo
	updateChecked    bool
}

var activeApp *App

// Run starts the Windows message loop, tray icon, and floating Windows 11 flyout.
func Run(mgr *battery.Manager, cfg *config.Store) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Enable crisp Per-Monitor V2 DPI awareness
	if procSetProcessDpiAwarenessContext.Find() == nil {
		procSetProcessDpiAwarenessContext.Call(^uintptr(3))
	}

	hInstance, _, _ := procGetModuleHandleW.Call(0)

	app := &App{
		mgr: mgr,
		cfg: cfg,
	}
	activeApp = app

	taskbarMsgName, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	msgID, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(taskbarMsgName)))
	app.taskbarCreatedId = uint32(msgID)

	className, _ := syscall.UTF16PtrFromString("VyltTrayOwner")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(trayWndProc),
		HInstance:     hInstance,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(className)),
		0,
		0, 0, 0, 0,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW tray owner failed: %w", err)
	}
	app.hwnd = hwnd

	flyout, err := newFlyout(hInstance, mgr, cfg, app.Quit, app.toggleTaskbarWidget, func() {
		if app.widget != nil {
			app.widget.RefreshUI()
		}
		if app.mediaWidget != nil {
			app.mediaWidget.RefreshUI()
		}
		if app.hwWidget != nil {
			app.hwWidget.SyncAndShow()
		}
		if app.studyWidget != nil {
			app.studyWidget.SyncAndShow()
		}
		if app.ghWidget != nil {
			app.ghWidget.SyncAndShow()
		}
		coordinateTaskbarWidgets("")
	})
	if err != nil {
		return err
	}
	flyout.onHide = app.scheduleMemoryTrim
	flyout.onCheckUpdate = func() { app.triggerUpdateCheck(true) }
	flyout.onApplyUpdate = app.triggerApplyUpdate
	flyout.onThemeChanged = func() {
		if app.widget != nil {
			app.widget.RefreshTheme()
		}
		if app.mediaWidget != nil {
			app.mediaWidget.RefreshTheme()
		}
		if app.mediaFlyout != nil {
			app.mediaFlyout.RefreshTheme()
		}
		if app.hwWidget != nil {
			app.hwWidget.RefreshTheme()
		}
		if app.hwFlyout != nil {
			app.hwFlyout.RefreshTheme()
		}
		if app.studyWidget != nil {
			app.studyWidget.RefreshTheme()
		}
		if app.studyFlyout != nil {
			app.studyFlyout.RefreshTheme()
		}
		if app.ghWidget != nil {
			app.ghWidget.RefreshTheme()
		}
		if app.ghFlyout != nil {
			app.ghFlyout.RefreshTheme()
		}
	}
	flyout.onLangChanged = func() {
		app.updateTrayFromSnapshot()
		if app.hwWidget != nil {
			app.hwWidget.lastSig = ""
			app.hwWidget.SyncAndShow()
		}
		if app.hwFlyout != nil {
			app.hwFlyout.RefreshUI()
		}
		if app.studyWidget != nil {
			app.studyWidget.lastSig = ""
			app.studyWidget.SyncAndShow()
		}
		if app.studyFlyout != nil {
			app.studyFlyout.RefreshUI()
		}
		if app.ghWidget != nil {
			app.ghWidget.lastSig = ""
			app.ghWidget.SyncAndShow()
		}
		if app.ghFlyout != nil {
			app.ghFlyout.RefreshUI()
		}
	}
	flyout.onMediaRefresh = func() {
		if app.mediaWidget != nil {
			app.mediaWidget.SetEnabled(cfg.Get().MediaWidget)
		}
		if app.mediaFlyout != nil {
			app.mediaFlyout.RefreshUI()
		}
		coordinateTaskbarWidgets("")
	}
	flyout.onHwRefresh = func() {
		c := cfg.Get()
		if app.hwMgr != nil {
			app.hwMgr.SetInterval(time.Duration(c.HardwarePollSec) * time.Second)
		}
		if app.hwWidget != nil {
			app.hwWidget.SetEnabled(c.HardwareWidget)
			app.hwWidget.lastSig = ""
			app.hwWidget.SyncAndShow()
		}
		if app.hwFlyout != nil {
			app.hwFlyout.RefreshUI()
		}
		app.syncHardwarePause()
		coordinateTaskbarWidgets("")
	}
	flyout.onStudyRefresh = func() {
		app.syncStudySettingsFromConfig()
		app.syncGitHubConfig()
		if app.studyWidget != nil {
			app.studyWidget.RefreshFromConfig()
		}
		if app.studyFlyout != nil {
			app.studyFlyout.RefreshUI()
		}
		if app.ghWidget != nil {
			app.ghWidget.RefreshFromConfig()
		}
		if app.ghFlyout != nil {
			if cfg != nil && !cfg.Get().DevMode {
				app.ghFlyout.Hide()
			} else {
				app.ghFlyout.RefreshUI()
			}
		}
		if !app.isStudyDNDActive() {
			app.flushDeferredAlerts()
		}
		coordinateTaskbarWidgets("")
	}
	flyout.onInstallPawnIO = app.triggerPawnIOInstall
	app.hotkeys = newHotkeyManager()
	flyout.hotkeys = app.hotkeys
	flyout.onHotkeysChanged = func() {
		if app.hotkeys != nil && app.hwnd != 0 {
			app.hotkeys.Sync(app.hwnd, cfg.Get())
		}
	}
	if osd, err := newHotkeyOSD(hInstance, cfg); err == nil {
		app.osd = osd
	}
	app.flyout = flyout

	widget, err := newTaskbarWidget(hInstance, mgr, cfg, app.flyout.Toggle, app.showContextMenu)
	if err == nil {
		widget.onToggleFlyOnMon = app.flyout.ToggleOnMonitor
		widget.onOpenDeviceOnMon = app.flyout.ShowDeviceOnMonitor
		widget.onToggleFlyAt = func(anchorX, anchorY int32, monH uintptr) {
			if app.mediaFlyout != nil {
				app.mediaFlyout.Hide()
			}
			if app.hwFlyout != nil {
				app.hwFlyout.Hide()
			}
			if app.studyFlyout != nil {
				app.studyFlyout.Hide()
			}
			if app.ghFlyout != nil {
				app.ghFlyout.Hide()
			}
			app.flyout.ToggleAt(anchorX, anchorY, monH)
		}
		widget.onOpenDeviceAt = func(anchorX, anchorY int32, monH uintptr, devID string) {
			if app.mediaFlyout != nil {
				app.mediaFlyout.Hide()
			}
			if app.hwFlyout != nil {
				app.hwFlyout.Hide()
			}
			if app.studyFlyout != nil {
				app.studyFlyout.Hide()
			}
			if app.ghFlyout != nil {
				app.ghFlyout.Hide()
			}
			app.flyout.ShowDeviceAt(anchorX, anchorY, monH, devID)
		}
		widget.onMenuAt = func(anchorX, anchorY int32, monH uintptr) {
			app.showContextMenuWithAnchor(true, anchorX, anchorY, monH)
		}
		app.widget = widget
	}

	mediaMgr := media.NewManager()
	if mgr != nil && mgr.IsDemoMode() {
		mediaMgr.SetDemoMode(true)
	}
	app.mediaMgr = mediaMgr

	if mf, err := newMediaFlyout(hInstance, mediaMgr, mgr, cfg); err == nil {
		mf.onHide = app.scheduleMemoryTrim
		mf.onOpenSettings = func() {
			if mf.anchorMonH != 0 || mf.anchorX != 0 || mf.anchorY != 0 {
				app.flyout.ShowSettingsAt(mf.anchorX, mf.anchorY, mf.anchorMonH)
				return
			}
			app.flyout.ShowMediaSettings()
		}
		mf.onOpenBattery = func(monH uintptr) {
			if app.widget != nil {
				if ax, ay, mon, ok := app.widget.AnchorForMonitor(monH); ok {
					app.flyout.ToggleAt(ax, ay, mon)
					return
				}
			}
			if monH != 0 {
				app.flyout.ToggleOnMonitor(monH)
			} else {
				app.flyout.Show()
			}
		}
		app.mediaFlyout = mf
	}

	if mw, err := newMediaWidget(hInstance, mediaMgr, cfg); err == nil {
		mw.SetBatteryManager(mgr)
		if tip, err := newMediaTooltip(hInstance, cfg, mediaMgr, mgr); err == nil {
			mw.tooltip = tip
		}
		mw.onToggleFlyout = func(anchorX, anchorY int32, monH uintptr) {
			if app.flyout != nil {
				app.flyout.Hide()
			}
			if app.hwFlyout != nil {
				app.hwFlyout.Hide()
			}
			if app.studyFlyout != nil {
				app.studyFlyout.Hide()
			}
			if app.ghFlyout != nil {
				app.ghFlyout.Hide()
			}
			if app.mediaFlyout != nil {
				app.mediaFlyout.ToggleAt(anchorX, anchorY, monH)
			}
		}
		mw.onOpenSettings = func() {
			if mw.curW > 0 {
				app.flyout.ShowSettingsAt(mw.curX+mw.curW/2, mw.curY, mw.monitorH)
				return
			}
			app.flyout.ShowMediaSettings()
		}
		app.mediaWidget = mw
	}

	mediaMgr.SetOnChange(func(_ media.Snapshot) {
		if app.hwnd != 0 {
			procPostMessageW.Call(app.hwnd, wmAppRefreshMedia, 0, 0)
		}
	})
	mediaMgr.Start()
	defer mediaMgr.Stop()

	// Hardware telemetry manager, independent taskbar widget, hover sparkline tooltip & flyout
	hwMgr := hwmon.NewManager()
	if mgr != nil && mgr.IsDemoMode() {
		hwMgr.SetDemoMode(true)
	}
	if sec := cfg.Get().HardwarePollSec; sec > 0 {
		hwMgr.SetInterval(time.Duration(sec) * time.Second)
	}
	app.hwMgr = hwMgr
	app.flyout.hwMgr = hwMgr

	if hf, err := newHardwareFlyout(hInstance, hwMgr, cfg); err == nil {
		hf.onHide = func() {
			app.syncHardwarePause()
			app.scheduleMemoryTrim()
		}
		hf.onOpenSettings = func() {
			if hf.anchorMonH != 0 || hf.anchorX != 0 || hf.anchorY != 0 {
				app.flyout.ShowSettingsAt(hf.anchorX, hf.anchorY, hf.anchorMonH)
				return
			}
			app.flyout.ShowSettings()
		}
		hf.onOpenBattery = func(monH uintptr) {
			if app.widget != nil {
				if ax, ay, mon, ok := app.widget.AnchorForMonitor(monH); ok {
					app.flyout.ToggleAt(ax, ay, mon)
					return
				}
			}
			if monH != 0 {
				app.flyout.ToggleOnMonitor(monH)
			} else {
				app.flyout.Show()
			}
		}
		app.hwFlyout = hf
	}

	if hw, err := newHardwareWidget(hInstance, hwMgr, cfg); err == nil {
		if tip, err := newHardwareTooltip(hInstance, cfg, hwMgr); err == nil {
			hw.tooltip = tip
		}
		hw.onToggleFlyout = func(anchorX, anchorY int32, monH uintptr) {
			if app.flyout != nil {
				app.flyout.Hide()
			}
			if app.mediaFlyout != nil {
				app.mediaFlyout.Hide()
			}
			if app.studyFlyout != nil {
				app.studyFlyout.Hide()
			}
			if app.ghFlyout != nil {
				app.ghFlyout.Hide()
			}
			if app.hwFlyout != nil {
				app.hwFlyout.ToggleAt(anchorX, anchorY, monH)
				app.syncHardwarePause()
			}
		}
		hw.onOpenSettings = func() {
			if hw.curW > 0 {
				app.flyout.ShowSettingsAt(hw.curX+hw.curW/2, hw.curY, hw.monitorH)
				return
			}
			app.flyout.ShowSettings()
		}
		app.hwWidget = hw
	}

	hwMgr.SetOnChange(func(_ hwmon.Snapshot) {
		if app.hwnd != 0 {
			procPostMessageW.Call(app.hwnd, wmAppRefreshHw, 0, 0)
		}
	})
	app.syncHardwarePause()
	hwMgr.Start()
	defer hwMgr.Stop()

	// Study / Pomodoro manager, 4th independent taskbar island, hover tooltip & flyout
	studyDir := ""
	if cfg != nil {
		studyDir = cfg.Dir()
	}
	studyMgr := study.NewManager(studyDir)
	app.studyMgr = studyMgr
	app.ambientPlayer = study.NewAmbientPlayer()
	app.syncStudySettingsFromConfig()
	if mgr != nil && mgr.IsDemoMode() {
		studyMgr.SetDemoMode(true)
	}
	defer app.ambientPlayer.Stop()
	defer app.restoreDuckedApps()

	ghMgr := github.NewManager()
	app.ghMgr = ghMgr
	app.syncGitHubConfig()
	if mgr != nil && mgr.IsDemoMode() {
		ghMgr.SetDemoMode(true)
	}

	if sf, err := newStudyFlyout(hInstance, studyMgr, cfg); err == nil {
		sf.onHide = app.scheduleMemoryTrim
		sf.onToggleStart = app.toggleStudyStartPauseWithOSD
		sf.onToggleDND = app.toggleStudyDNDWithOSD
		sf.onConfigSync = func() {
			if app.studyWidget != nil {
				app.studyWidget.RefreshUI()
			}
			if app.flyout != nil {
				app.flyout.RefreshUI()
			}
		}
		sf.onOpenSettings = func() {
			if sf.anchorMonH != 0 || sf.anchorX != 0 || sf.anchorY != 0 {
				app.flyout.ShowSettingsAt(sf.anchorX, sf.anchorY, sf.anchorMonH)
				return
			}
			app.flyout.ShowSettings()
		}
		sf.onOpenGitHub = app.openGitHubFlyout
		sf.onToggleDevMode = app.toggleDevMode
		sf.onCustomDuration = func(focusMin, breakMin int) {
			if cfg != nil {
				cur := cfg.Get()
				_ = cfg.SetStudyPreset(string(study.PresetCustom), focusMin, breakMin, cur.StudyLongBreakMin, cur.StudyCycles)
			}
			if app.studyMgr != nil {
				app.studyMgr.SetCustomDurations(focusMin, breakMin)
			}
			if app.studyWidget != nil {
				app.studyWidget.RefreshUI()
			}
		}
		sf.onAmbientChange = func(mode string, vol int) {
			if cfg != nil {
				_ = cfg.SetStudyAmbient(mode, vol)
			}
			if app.studyMgr != nil {
				app.studyMgr.SetAmbient(mode, vol)
			}
			if app.ambientPlayer != nil {
				app.ambientPlayer.Configure(mode, vol)
			}
		}
		sf.SetGitHubSnapshot(ghMgr.Snapshot())
		app.studyFlyout = sf
	}

	if sw, err := newStudyWidget(hInstance, studyMgr, cfg); err == nil {
		if tip, err := newStudyTooltip(hInstance, cfg, studyMgr); err == nil {
			sw.tooltip = tip
		}
		sw.onToggleFlyout = func(anchorX, anchorY int32, monH uintptr) {
			if app.flyout != nil {
				app.flyout.Hide()
			}
			if app.mediaFlyout != nil {
				app.mediaFlyout.Hide()
			}
			if app.hwFlyout != nil {
				app.hwFlyout.Hide()
			}
			if app.ghFlyout != nil {
				app.ghFlyout.Hide()
			}
			if app.studyFlyout != nil {
				app.studyFlyout.ToggleAt(anchorX, anchorY, monH)
			}
		}
		sw.onToggleStartPause = app.toggleStudyStartPauseWithOSD
		sw.onToggleDevMode = app.toggleDevMode
		app.studyWidget = sw
	}

	// GitHub 5th independent taskbar island, hover tooltip & dedicated flyout (DevMode)
	if gf, err := newGitHubFlyout(hInstance, ghMgr, cfg); err == nil {
		gf.onHide = app.scheduleMemoryTrim
		gf.onImportGH = app.importGitHubFromCLIAsync
		gf.onSaveGH = app.saveGitHubConfig
		gf.onRefreshGH = app.refreshGitHubWithOSD
		gf.onDisconnectGH = app.disconnectGitHub
		gf.SetSnapshot(ghMgr.Snapshot())
		gf.SetStudySnapshot(studyMgr.Snapshot())
		app.ghFlyout = gf
	}

	if gw, err := newGitHubWidget(hInstance, ghMgr, cfg); err == nil {
		if tip, err := newGitHubTooltip(hInstance, cfg, ghMgr); err == nil {
			gw.tooltip = tip
		}
		gw.onToggleFlyout = func(anchorX, anchorY int32, monH uintptr) {
			if app.flyout != nil {
				app.flyout.Hide()
			}
			if app.mediaFlyout != nil {
				app.mediaFlyout.Hide()
			}
			if app.hwFlyout != nil {
				app.hwFlyout.Hide()
			}
			if app.studyFlyout != nil {
				app.studyFlyout.Hide()
			}
			if app.ghFlyout != nil {
				app.ghFlyout.ToggleAt(anchorX, anchorY, monH)
			}
		}
		gw.onMiddleRefresh = app.refreshGitHubWithOSD
		gw.SetSnapshot(ghMgr.Snapshot())
		app.ghWidget = gw
	}
	coordinateTaskbarWidgets("")

	studyMgr.SetOnChange(func() {
		if app.hwnd != 0 {
			procPostMessageW.Call(app.hwnd, wmAppRefreshStudy, 0, 0)
		}
	})
	studyMgr.SetOnPhaseComplete(func(ev study.PhaseCompleteEvent) {
		app.alertMu.Lock()
		app.studyCompleteQ = append(app.studyCompleteQ, ev)
		app.alertMu.Unlock()
		if app.hwnd != 0 {
			procPostMessageW.Call(app.hwnd, wmAppStudyComplete, 0, 0)
		}
	})
	ghMgr.SetOnChange(func() {
		if app.hwnd != 0 {
			procPostMessageW.Call(app.hwnd, wmAppRefreshGitHub, 0, 0)
		}
	})
	ghMgr.SetOnNewCommits(func(delta int, repo string) {
		if app.studyMgr != nil {
			app.studyMgr.RecordFocusSessionCommits(delta, repo)
		}
	})
	ghMgr.SetOnCIChange(func(ci github.CIStatus) {
		app.alertMu.Lock()
		app.ciAlertQueue = append(app.ciAlertQueue, ci)
		app.alertMu.Unlock()
		if app.hwnd != 0 {
			procPostMessageW.Call(app.hwnd, wmAppGitHubCI, 0, 0)
		}
	})
	studyMgr.Start()
	defer studyMgr.Stop()
	ghMgr.Start()
	defer ghMgr.Stop()

	// Register display power notifications so hardware polling pauses automatically when screen turns off
	if procRegisterPowerSettingNotification.Find() == nil {
		reg, _, _ := procRegisterPowerSettingNotification.Call(
			app.hwnd,
			uintptr(unsafe.Pointer(&guidConsoleDisplayState[0])),
			0, // DEVICE_NOTIFY_WINDOW_HANDLE
		)
		app.powerNotifyReg = reg
	}
	defer func() {
		if app.powerNotifyReg != 0 && procUnregisterPowerSettingNotification.Find() == nil {
			procUnregisterPowerSettingNotification.Call(app.powerNotifyReg)
			app.powerNotifyReg = 0
		}
	}()

	SetToastActionHandler(func(action, deviceID string) {
		app.alertMu.Lock()
		app.toastActionQ = append(app.toastActionQ, toastActionMsg{action: action, deviceID: deviceID})
		app.alertMu.Unlock()
		if app.hwnd != 0 {
			procPostMessageW.Call(app.hwnd, wmAppToastAction, 0, 0)
		}
	})

	app.addTrayIcon()
	defer app.removeTrayIcon()

	if app.hotkeys != nil {
		app.hotkeys.Sync(app.hwnd, cfg.Get())
		defer app.hotkeys.UnregisterAll(app.hwnd)
	}

	mgr.SetCallbacks(
		func(_ []battery.DeviceBattery) {
			procPostMessageW.Call(app.hwnd, wmAppRefreshUI, 0, 0)
		},
		func(d battery.DeviceBattery, tier battery.AlertTier) {
			app.alertMu.Lock()
			app.lowAlertQueue = append(app.lowAlertQueue, battery.LowAlertEvent{Device: d, Tier: tier})
			app.alertMu.Unlock()
			procPostMessageW.Call(app.hwnd, wmAppLowAlert, 0, 0)
		},
		func(d battery.DeviceBattery) {
			app.alertMu.Lock()
			app.fullAlertQueue = append(app.fullAlertQueue, d)
			app.alertMu.Unlock()
			procPostMessageW.Call(app.hwnd, wmAppFullAlert, 0, 0)
		},
	)
	mgr.Start()
	defer mgr.Stop()

	// Hook foreground switches so taskbar clicks / fullscreen changes sync Z-order immediately
	if procSetWinEventHook.Find() == nil {
		hook, _, _ := procSetWinEventHook.Call(
			eventSystemForeground,
			eventSystemForeground,
			0,
			syscall.NewCallback(winEventForegroundProc),
			0,
			0,
			winEventOutOfContext|winEventSkipOwnProcess,
		)
		app.fgEventHook = hook
	}
	defer app.unhookForegroundEvents()

	// Schedule initial idle memory trim (5s) and background GitHub release check (30s, standalone only)
	procSetTimer.Call(app.hwnd, timerMemoryTrim, 5000, 0)
	if !appenv.IsStoreManaged() && cfg.Get().AutoCheckUpdates {
		procSetTimer.Call(app.hwnd, timerUpdateCheck, 30000, 0)
	}
	if cfg != nil && cfg.IsFirstRun() {
		procSetTimer.Call(app.hwnd, timerFirstRunShow, 600, 0)
	}

	var m msgStruct
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	return nil
}

func (a *App) unhookForegroundEvents() {
	if a.fgEventHook != 0 {
		procUnhookWinEvent.Call(a.fgEventHook)
		a.fgEventHook = 0
	}
}

func (a *App) handleForegroundChanged(fgHwnd uintptr) {
	if a == nil {
		return
	}
	// Per-monitor fullscreen check & live taskbar icon check on foreground switches
	if a.widget != nil && a.widget.enabled && !a.widget.anyDragging() {
		a.widget.sync(false)
		a.widget.EnsureAboveTaskbar()
	}
	if a.mediaWidget != nil && a.mediaWidget.enabled && !a.mediaWidget.anyDragging() {
		a.mediaWidget.sync(false)
		a.mediaWidget.EnsureAboveTaskbar()
	}
	if a.hwWidget != nil && a.hwWidget.enabled && !a.hwWidget.anyDragging() {
		a.hwWidget.sync(false)
		a.hwWidget.EnsureAboveTaskbar()
	}
	if a.studyWidget != nil && a.studyWidget.enabled && !a.studyWidget.anyDragging() {
		a.studyWidget.sync(false)
		a.studyWidget.EnsureAboveTaskbar()
	}
	if a.ghWidget != nil && a.ghWidget.enabled && !a.ghWidget.anyDragging() {
		a.ghWidget.sync(false)
		a.ghWidget.EnsureAboveTaskbar()
	}
	if isTaskbarWindow(fgHwnd) && a.hwnd != 0 {
		procSetTimer.Call(a.hwnd, timerZOrderSettle, 60, 0)
	}
}

func winEventForegroundProc(_, event, hwnd, _, _, _, _ uintptr) uintptr {
	if uint32(event) == eventSystemForeground && activeApp != nil {
		activeApp.handleForegroundChanged(hwnd)
	}
	return 0
}

func (a *App) Quit() {
	a.restoreDuckedApps()
	if a.ambientPlayer != nil {
		a.ambientPlayer.Stop()
	}
	if a.hotkeys != nil {
		a.hotkeys.UnregisterAll(a.hwnd)
	}
	if a.osd != nil {
		a.osd.Hide()
	}
	a.unhookForegroundEvents()
	releaseAllRetainedToasts()
	a.removeTrayIcon()
	procPostQuitMessage.Call(0)
}

func (a *App) handleGlobalHotkey(id uintptr) {
	if a == nil {
		return
	}
	slot := hotkeySlotForID(id)
	tr := i18n.T()
	switch slot {
	case hotkeySlotMicMute:
		if a.mediaMgr == nil {
			return
		}
		muted, inName := a.mediaMgr.ToggleMicMute()
		if a.mediaWidget != nil {
			a.mediaWidget.RefreshUI()
		}
		if a.mediaFlyout != nil {
			a.mediaFlyout.RefreshUI()
		}
		if a.osd != nil {
			sub := media.ShortOutputName(inName)
			if muted {
				a.osd.Show(osdIconMicMuted, "", tr.MediaMicMuted, sub, "")
			} else {
				a.osd.Show(osdIconMicActive, "", tr.MediaMicActive, sub, "")
			}
		}
	case hotkeySlotCycleOutput:
		if a.mediaMgr == nil {
			return
		}
		var favs, hidden map[string]bool
		if a.cfg != nil {
			c := a.cfg.Get()
			favs = c.MediaFavoriteOutputs
			hidden = c.MediaHiddenOutputs
		}
		next, ok := a.mediaMgr.CycleOutputFiltered(favs, hidden)
		if !ok {
			return
		}
		if a.mediaWidget != nil {
			a.mediaWidget.RefreshUI()
		}
		if a.mediaFlyout != nil {
			a.mediaFlyout.RefreshUI()
		}
		if a.osd != nil {
			devType := battery.TypeSpeaker
			badge := ""
			if a.mgr != nil {
				devs, _ := a.mgr.Snapshot()
				if matched, ok := media.MatchBatteryDevice(next.Name, devs); ok {
					devType = matched.Type
					if lvl := matched.EffectiveLevel(); lvl >= 0 {
						badge = fmt.Sprintf("%d%%", lvl)
					}
				} else if strings.Contains(strings.ToLower(next.Name), "head") || strings.Contains(strings.ToLower(next.Name), "fone") {
					devType = battery.TypeHeadset
				}
			}
			title := next.ShortName
			if title == "" {
				title = next.Name
			}
			a.osd.Show(osdIconOutput, devType, title, tr.OSDOutputSwitched, badge)
		}
	case hotkeySlotCycleInput:
		if a.mediaMgr == nil {
			return
		}
		next, ok := a.mediaMgr.CycleInput()
		if !ok {
			return
		}
		if a.mediaWidget != nil {
			a.mediaWidget.RefreshUI()
		}
		if a.mediaFlyout != nil {
			a.mediaFlyout.RefreshUI()
		}
		if a.osd != nil {
			badge := ""
			if a.mgr != nil {
				devs, _ := a.mgr.Snapshot()
				if matched, ok := media.MatchBatteryDevice(next.Name, devs); ok {
					if lvl := matched.EffectiveLevel(); lvl >= 0 {
						badge = fmt.Sprintf("%d%%", lvl)
					}
				}
			}
			title := next.ShortName
			if title == "" {
				title = next.Name
			}
			a.osd.Show(osdIconInput, "", title, tr.OSDInputSwitched, badge)
		}
	case hotkeySlotOpenMedia:
		if a.mediaFlyout == nil {
			return
		}
		if a.flyout != nil {
			a.flyout.Hide()
		}
		if a.hwFlyout != nil {
			a.hwFlyout.Hide()
		}
		if a.studyFlyout != nil {
			a.studyFlyout.Hide()
		}
		if a.ghFlyout != nil {
			a.ghFlyout.Hide()
		}
		if a.mediaWidget != nil && a.mediaWidget.curW > 0 {
			ax, ay := widgetAnchorPoint(a.mediaWidget.curX, a.mediaWidget.curY, a.mediaWidget.curW, a.mediaWidget.curH, a.mediaWidget.edge)
			a.mediaFlyout.ToggleAt(ax, ay, a.mediaWidget.monitorH)
			return
		}
		var wa rect
		procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
		a.mediaFlyout.ToggleAt(wa.Left+200, wa.Bottom, 0)
	case hotkeySlotPomodoro:
		a.toggleStudyStartPauseWithOSD()
	case hotkeySlotOpenStudy:
		a.toggleStudyFlyout()
	case hotkeySlotStudyDND:
		a.toggleStudyDNDWithOSD()
	case hotkeySlotCycleProfile:
		if a.cfg != nil {
			if prof, err := a.cfg.CycleTaskbarProfile(); err == nil {
				a.syncWidgetsForProfile(prof, true)
			}
		}
	}
}

func (a *App) syncStudySettingsFromConfig() {
	if a == nil || a.studyMgr == nil || a.cfg == nil {
		return
	}
	c := a.cfg.Get()
	a.studyMgr.ApplySettings(study.Settings{
		Preset:         c.StudyPreset,
		FocusMin:       c.StudyFocusMin,
		ShortBreakMin:  c.StudyShortBreakMin,
		LongBreakMin:   c.StudyLongBreakMin,
		Cycles:         c.StudyCycles,
		DailyGoal:      c.StudyDailyGoal,
		AutoStartNext:  c.StudyAutoStart,
		SoundEnabled:   c.StudySound,
		DNDEnabled:     c.StudyDND,
		MuteMicOnFocus: c.StudyMuteMic,
		AmbientMode:    c.StudyAmbientMode,
		AmbientVolume:  c.StudyAmbientVolume,
		AutoMedia:      c.StudyAutoMedia,
		FocusDucking:   c.StudyFocusDucking,
	})
	if a.ambientPlayer != nil {
		a.ambientPlayer.Configure(c.StudyAmbientMode, c.StudyAmbientVolume)
	}
}

func (a *App) syncGitHubConfig() {
	if a == nil || a.ghMgr == nil || a.cfg == nil {
		return
	}
	c := a.cfg.Get()
	token, _ := github.UnprotectToken(c.GitHubTokenEnc)
	a.ghMgr.ApplyConfig(c.DevMode && c.GitHubEnabled, c.GitHubUsername, token, c.GitHubPollMin)
}

func (a *App) refreshGitHubWithOSD() {
	if a == nil {
		return
	}
	if a.ghMgr != nil {
		a.ghMgr.RefreshNow()
	}
	if a.osd != nil {
		tr := i18n.T()
		a.osd.Show(osdIconGitHub, "", tr.GitHubTitle, tr.GitHubRefreshingOSD, "")
	}
}

func (a *App) openGitHubFlyout() {
	if a == nil || a.ghFlyout == nil {
		return
	}
	if a.flyout != nil {
		a.flyout.Hide()
	}
	if a.mediaFlyout != nil {
		a.mediaFlyout.Hide()
	}
	if a.hwFlyout != nil {
		a.hwFlyout.Hide()
	}
	if a.studyFlyout != nil {
		a.studyFlyout.Hide()
	}
	if a.ghWidget != nil && a.ghWidget.enabled && a.ghWidget.curW > 0 {
		ax, ay := widgetAnchorPoint(a.ghWidget.curX, a.ghWidget.curY, a.ghWidget.curW, a.ghWidget.curH, a.ghWidget.edge)
		a.ghFlyout.ToggleAt(ax, ay, a.ghWidget.monitorH)
		return
	}
	if a.studyWidget != nil && a.studyWidget.curW > 0 {
		ax, ay := widgetAnchorPoint(a.studyWidget.curX, a.studyWidget.curY, a.studyWidget.curW, a.studyWidget.curH, a.studyWidget.edge)
		a.ghFlyout.ToggleAt(ax, ay, a.studyWidget.monitorH)
		return
	}
	var wa rect
	procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	a.ghFlyout.ToggleAt(wa.Left+260, wa.Bottom, 0)
}

func (a *App) toggleDevMode() {
	if a == nil || a.cfg == nil {
		return
	}
	next := !a.cfg.Get().DevMode
	_ = a.cfg.SetDevMode(next)
	a.syncGitHubConfig()
	if a.ghWidget != nil {
		a.ghWidget.RefreshFromConfig()
	}
	if !next && a.ghFlyout != nil {
		a.ghFlyout.Hide()
	}
	if a.studyFlyout != nil {
		a.studyFlyout.RefreshUI()
	}
	if a.flyout != nil {
		a.flyout.RefreshUI()
	}
	coordinateTaskbarWidgets("")
	if a.osd != nil {
		tr := i18n.T()
		statusTxt := "Disabled"
		if i18n.Current() == i18n.LangPT {
			if next {
				statusTxt = "Ativado"
			} else {
				statusTxt = "Desativado"
			}
		} else if next {
			statusTxt = "Enabled"
		}
		a.osd.Show(osdIconGitHub, "", tr.DevModeLabel, statusTxt, "")
	}
}

func (a *App) importGitHubFromCLIAsync() {
	if a == nil || a.cfg == nil || a.ghMgr == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		token, user, err := github.ImportTokenFromGHCLI(ctx)
		if err != nil {
			a.alertMu.Lock()
			a.ghImportErr = i18n.T().GitHubGHCLINotFound
			a.ghImportFinished = true
			a.alertMu.Unlock()
			if a.hwnd != 0 {
				procPostMessageW.Call(a.hwnd, wmAppRefreshGitHub, 0, 0)
			}
			return
		}
		enc, encErr := github.ProtectToken(token)
		if encErr != nil {
			enc = ""
		}
		_ = a.cfg.SetGitHubUsername(user)
		_ = a.cfg.SetGitHubTokenEnc(enc)
		_ = a.cfg.SetGitHubEnabled(true)
		a.syncGitHubConfig()
		a.ghMgr.RefreshNow()

		a.alertMu.Lock()
		a.ghImportErr = ""
		a.ghImportFinished = true
		a.ghNoticeQueue = append(a.ghNoticeQueue, "@"+user)
		a.alertMu.Unlock()
		if a.hwnd != 0 {
			procPostMessageW.Call(a.hwnd, wmAppRefreshGitHub, 0, 0)
		}
	}()
}

func (a *App) saveGitHubConfig(username, token string) {
	if a == nil || a.cfg == nil || a.ghMgr == nil {
		return
	}
	user := sanitizeGitHubUsername(username)
	if !isValidGitHubUsername(user) {
		if a.ghFlyout != nil {
			a.ghFlyout.SetFormError(i18n.T().GitHubInvalidUser)
		}
		return
	}
	_ = a.cfg.SetGitHubUsername(user)
	tok := strings.TrimSpace(token)
	if tok != "" {
		if enc, err := github.ProtectToken(tok); err == nil {
			_ = a.cfg.SetGitHubTokenEnc(enc)
		}
	}
	_ = a.cfg.SetGitHubEnabled(true)
	a.syncGitHubConfig()
	a.ghMgr.RefreshNow()
	sn := a.ghMgr.Snapshot()
	if a.ghFlyout != nil {
		a.ghFlyout.SetSnapshot(sn)
	}
	if a.ghWidget != nil {
		a.ghWidget.SetSnapshot(sn)
	}
	if a.studyFlyout != nil {
		a.studyFlyout.SetGitHubSnapshot(sn)
	}
	if a.flyout != nil {
		a.flyout.RefreshUI()
	}
	if a.osd != nil {
		a.osd.Show(osdIconGitHub, "", i18n.T().GitHubTitle, "@"+user, "")
	}
}

func (a *App) disconnectGitHub() {
	if a == nil || a.cfg == nil || a.ghMgr == nil {
		return
	}
	_ = a.cfg.SetGitHubEnabled(false)
	_ = a.cfg.SetGitHubUsername("")
	_ = a.cfg.SetGitHubTokenEnc("")
	a.syncGitHubConfig()
	sn := a.ghMgr.Snapshot()
	if a.ghFlyout != nil {
		a.ghFlyout.SetSnapshot(sn)
	}
	if a.ghWidget != nil {
		a.ghWidget.SetSnapshot(sn)
	}
	if a.studyFlyout != nil {
		a.studyFlyout.SetGitHubSnapshot(sn)
	}
	if a.flyout != nil {
		a.flyout.RefreshUI()
	}
}

func (a *App) isStudyDNDActive() bool {
	return a != nil && a.studyMgr != nil && a.studyMgr.IsDNDActive()
}

var distractingAppKeywords = []string{
	"discord",
	"chrome",
	"msedge",
	"firefox",
	"opera",
	"brave",
	"whatsapp",
	"telegram",
	"teams",
	"slack",
}

// isDistractingApp reports whether an audio session key or display name matches
// a known distracting browser or chat application for Focus Ducking.
func isDistractingApp(key, name string) bool {
	lk := strings.ToLower(strings.TrimSpace(key))
	ln := strings.ToLower(strings.TrimSpace(name))
	for _, kw := range distractingAppKeywords {
		if strings.Contains(lk, kw) || strings.Contains(ln, kw) {
			return true
		}
	}
	return false
}

func (a *App) restoreDuckedApps() {
	if a == nil || len(a.duckedApps) == 0 {
		return
	}
	if a.mediaMgr != nil {
		for key, origVol := range a.duckedApps {
			a.mediaMgr.SetAppVolume(key, origVol)
		}
	}
	a.duckedApps = nil
}

func (a *App) syncFocusMediaState() {
	if a == nil || a.studyMgr == nil {
		return
	}
	sn := a.studyMgr.Snapshot()
	focusRunning := sn.Phase == study.PhaseFocus && sn.Running
	var cfg config.Config
	if a.cfg != nil {
		cfg = a.cfg.Get()
	}

	if focusRunning && !a.lastFocusRunning {
		if cfg.StudyAutoMedia && a.mediaMgr != nil {
			ms := a.mediaMgr.Snapshot()
			if ms.Active != nil && ms.Active.Status == media.StatusPaused {
				a.mediaMgr.TogglePlayPause()
			}
		}
		if cfg.StudyFocusDucking && a.mediaMgr != nil {
			ms := a.mediaMgr.Snapshot()
			for _, sess := range ms.AppSessions {
				if isDistractingApp(sess.Key, sess.Name) && sess.Volume > 0.20 {
					if a.duckedApps == nil {
						a.duckedApps = make(map[string]float32)
					}
					if _, already := a.duckedApps[sess.Key]; !already {
						a.duckedApps[sess.Key] = sess.Volume
					}
					a.mediaMgr.SetAppVolume(sess.Key, 0.20)
				}
			}
		}
	} else if !focusRunning && a.lastFocusRunning {
		a.restoreDuckedApps()
		if cfg.StudyAutoMedia && a.mediaMgr != nil {
			ms := a.mediaMgr.Snapshot()
			if ms.Active != nil && ms.Active.Status == media.StatusPlaying {
				a.mediaMgr.TogglePlayPause()
			}
		}
	}
	a.lastFocusRunning = focusRunning
}

func profileDisplayLabel(profile string, tr i18n.Strings) string {
	switch config.NormalizeTaskbarProfile(profile) {
	case "study":
		return tr.ProfileStudy
	case "dev":
		return tr.ProfileDev
	case "game":
		return tr.ProfileGame
	default:
		return tr.ProfileFull
	}
}

func (a *App) syncWidgetsForProfile(profile string, showOSD bool) {
	if a == nil || a.cfg == nil {
		return
	}
	c := a.cfg.Get()
	if a.widget != nil {
		a.widget.SetEnabled(c.TaskbarWidget)
	}
	if a.mediaWidget != nil {
		a.mediaWidget.SetEnabled(c.MediaWidget)
	}
	if a.hwWidget != nil {
		a.hwWidget.SetEnabled(c.HardwareWidget)
	}
	if a.studyWidget != nil {
		a.studyWidget.SetEnabled(c.StudyWidget)
	}
	a.syncGitHubConfig()
	if a.ghWidget != nil {
		a.ghWidget.RefreshFromConfig()
	}
	a.syncHardwarePause()
	coordinateTaskbarWidgets("")
	if a.flyout != nil {
		a.flyout.RefreshUI()
	}
	if showOSD && a.osd != nil {
		tr := i18n.T()
		a.osd.Show(osdIconPomodoro, "", tr.ProfileOSDTitle, profileDisplayLabel(profile, tr), "")
	}
}

func (a *App) applyTaskbarProfile(profile string, showOSD bool) {
	if a == nil || a.cfg == nil {
		return
	}
	_ = a.cfg.ApplyTaskbarProfile(profile)
	a.syncWidgetsForProfile(profile, showOSD)
}

func (a *App) syncStudyFocusSideEffects(sn study.Snapshot) {
	if a == nil {
		return
	}
	focusRunning := sn.Phase == study.PhaseFocus && sn.Running
	if focusRunning && !a.lastStudyFocusRun {
		if a.cfg != nil && a.cfg.Get().StudyMuteMic && a.mediaMgr != nil {
			if !a.mediaMgr.Snapshot().MicMuted {
				a.mediaMgr.ToggleMicMute()
				a.studyAutoMutedMic = true
				if a.mediaWidget != nil {
					a.mediaWidget.RefreshUI()
				}
				if a.mediaFlyout != nil {
					a.mediaFlyout.RefreshUI()
				}
			}
		}
	} else if !focusRunning && a.lastStudyFocusRun {
		if a.studyAutoMutedMic && a.mediaMgr != nil {
			if a.mediaMgr.Snapshot().MicMuted {
				a.mediaMgr.ToggleMicMute()
				if a.mediaWidget != nil {
					a.mediaWidget.RefreshUI()
				}
				if a.mediaFlyout != nil {
					a.mediaFlyout.RefreshUI()
				}
			}
			a.studyAutoMutedMic = false
		}
		if !a.isStudyDNDActive() {
			a.flushDeferredAlerts()
		}
	}
	a.lastStudyFocusRun = focusRunning
}

func (a *App) toggleStudyFlyout() {
	if a == nil || a.studyFlyout == nil {
		return
	}
	if a.flyout != nil {
		a.flyout.Hide()
	}
	if a.mediaFlyout != nil {
		a.mediaFlyout.Hide()
	}
	if a.hwFlyout != nil {
		a.hwFlyout.Hide()
	}
	if a.ghFlyout != nil {
		a.ghFlyout.Hide()
	}
	if a.studyWidget != nil && a.studyWidget.curW > 0 {
		ax, ay := widgetAnchorPoint(a.studyWidget.curX, a.studyWidget.curY, a.studyWidget.curW, a.studyWidget.curH, a.studyWidget.edge)
		a.studyFlyout.ToggleAt(ax, ay, a.studyWidget.monitorH)
		return
	}
	var wa rect
	procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	a.studyFlyout.ToggleAt(wa.Left+260, wa.Bottom, 0)
}

func (a *App) toggleStudyStartPauseWithOSD() {
	if a == nil || a.studyMgr == nil {
		return
	}
	a.studyMgr.ToggleStartPause()
	sn := a.studyMgr.Snapshot()
	a.syncStudyFocusSideEffects(sn)
	a.syncFocusMediaState()
	if a.studyWidget != nil {
		a.studyWidget.SetSnapshot(sn)
	}
	if a.studyFlyout != nil {
		a.studyFlyout.RefreshUI()
	}
	if a.osd != nil {
		tr := i18n.T()
		kind := osdIconPomodoro
		if sn.Phase == study.PhaseShortBreak || sn.Phase == study.PhaseLongBreak {
			kind = osdIconBreak
		}
		a.osd.Show(kind, "", studyPhaseFullLabel(sn, tr), sn.ActiveTaskTitle, sn.FormattedTime())
	}
}

func (a *App) toggleStudyDNDWithOSD() {
	if a == nil || a.studyMgr == nil {
		return
	}
	next := !a.studyMgr.Snapshot().DNDEnabled
	if a.cfg != nil {
		_ = a.cfg.SetStudyDND(next)
	}
	a.studyMgr.SetDND(next)
	sn := a.studyMgr.Snapshot()
	if !a.isStudyDNDActive() {
		a.flushDeferredAlerts()
	}
	if a.studyWidget != nil {
		a.studyWidget.SetSnapshot(sn)
	}
	if a.studyFlyout != nil {
		a.studyFlyout.RefreshUI()
	}
	if a.flyout != nil {
		a.flyout.RefreshUI()
	}
	if a.osd != nil {
		tr := i18n.T()
		sub := tr.DisabledShort
		if next {
			sub = tr.StudyDNDDesc
		}
		a.osd.Show(osdIconStudyDND, "", tr.StudyDNDLabel, sub, "")
	}
}

func (a *App) showStudyCompleteToast(ev study.PhaseCompleteEvent) {
	tr := i18n.T()
	if ev.CompletedPhase == study.PhaseFocus {
		title := tr.StudyToastFocusDoneTitle
		body := tr.StudyToastFocusDoneBody
		if ev.SessionCommits > 0 {
			focusMin := 25
			if a.studyMgr != nil {
				if fm := a.studyMgr.Snapshot().FocusMin; fm > 0 {
					focusMin = fm
				}
			} else if a.cfg != nil {
				if fm := a.cfg.Get().StudyFocusMin; fm > 0 {
					focusMin = fm
				}
			}
			repo := strings.TrimSpace(ev.SessionRepo)
			if idx := strings.IndexByte(repo, '/'); idx >= 0 && idx+1 < len(repo) {
				repo = repo[idx+1:]
			}
			if repo == "" {
				repo = tr.GitHubTitle
			}
			body = fmt.Sprintf(tr.StudyFocusWithCommitsFmt, focusMin, ev.SessionCommits, repo)
		} else if ev.ActiveTaskTitle != "" {
			body = ev.ActiveTaskTitle + " — " + body
		}
		buttons := []toastButton{
			{Label: tr.StudyToastStartBreak, Arguments: "study_break:start"},
			{Label: tr.StudyToastPlus5, Arguments: "study_extend:5"},
		}
		showNativeWin11Toast("study_focus_done", title, body, buttons)
		if !a.isStudyDNDActive() {
			a.flushDeferredAlerts()
		}
		return
	}
	title := tr.StudyToastBreakDoneTitle
	body := tr.StudyToastBreakDoneBody
	buttons := []toastButton{
		{Label: tr.StudyToastStartFocus, Arguments: "study_focus:start"},
	}
	showNativeWin11Toast("study_break_done", title, body, buttons)
}

func (a *App) handleGitHubCIAlert(ci github.CIStatus) {
	if a == nil {
		return
	}
	status := strings.ToLower(strings.TrimSpace(ci.Status))
	switch status {
	case "failure":
		// CI failures always notify immediately, even during Study DND!
		a.deliverGitHubCIAlert(ci, false)
	case "success":
		if (a.cfg != nil && a.cfg.Get().GameModeSilence && isNotificationSuppressedByGameMode()) || a.isStudyDNDActive() {
			a.alertMu.Lock()
			a.deferredCI = append(a.deferredCI, ci)
			a.alertMu.Unlock()
			if a.hwnd != 0 {
				procSetTimer.Call(a.hwnd, timerDeferredAlerts, 5000, 0)
			}
			return
		}
		a.deliverGitHubCIAlert(ci, true)
	}
}

func (a *App) deliverGitHubCIAlert(ci github.CIStatus, passed bool) {
	tr := i18n.T()
	title := tr.GitHubCIToastFailTitle
	tagPrefix := "ghci_fail_"
	if passed {
		title = tr.GitHubCIToastPassTitle
		tagPrefix = "ghci_pass_"
	}
	body := strings.TrimSpace(ci.Repo)
	if wf := strings.TrimSpace(ci.Workflow); wf != "" {
		if body != "" {
			body += " · " + wf
		} else {
			body = wf
		}
	}
	if a.osd != nil {
		a.osd.Show(osdIconGitHub, "", title, body, "")
	}
	var buttons []toastButton
	if strings.HasPrefix(strings.TrimSpace(ci.URL), "https://github.com/") {
		buttons = []toastButton{
			{Label: tr.GitHubCIToastOpenLogs, Arguments: "gh_open_url:" + strings.TrimSpace(ci.URL)},
		}
	}
	tag := fmt.Sprintf("%s%d", tagPrefix, ci.RunID)
	showNativeWin11Toast(tag, title, body, buttons)
}

func (a *App) toggleTaskbarWidget() {
	if a.widget == nil {
		return
	}
	a.widget.SetEnabled(!a.cfg.Get().TaskbarWidget)
	if a.flyout != nil {
		a.flyout.RefreshUI()
	}
}

func (a *App) addTrayIcon() {
	icon := createTrayBatteryIcon(-1, false)
	a.setCurrentIcon(icon)

	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.Hwnd = a.hwnd
	nid.UID = 1
	nid.UFlags = nifMessage | nifIcon | nifTip | nifGUID
	nid.UCallbackMessage = wmTrayCallback
	nid.HIcon = a.currentIcon
	nid.GuidItem = vyltTrayGUID
	copyUTF16(nid.SzTip[:], i18n.T().TrayLoading)
	ret, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	if ret == 0 {
		// Fallback without NIF_GUID if Windows rejects GUID binding (e.g. moved exe)
		nid.UFlags = nifMessage | nifIcon | nifTip
		ret, _, _ = procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	}
	if ret != 0 {
		a.trayAdded = true
		procKillTimer.Call(a.hwnd, timerTrayRetry)
	} else {
		// Retry in 1s (e.g., if Explorer taskbar is still starting up after login)
		a.trayAdded = false
		procSetTimer.Call(a.hwnd, timerTrayRetry, 1000, 0)
	}
}

func (a *App) removeTrayIcon() {
	if a.trayAdded {
		var nid notifyIconDataW
		nid.CbSize = uint32(unsafe.Sizeof(nid))
		nid.Hwnd = a.hwnd
		nid.UID = 1
		nid.UFlags = nifGUID
		nid.GuidItem = vyltTrayGUID
		procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
		nid.UFlags = 0
		procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
		a.trayAdded = false
	}
	if a.currentIcon != 0 {
		procDestroyIcon.Call(a.currentIcon)
		a.currentIcon = 0
	}
}

func (a *App) setCurrentIcon(newIcon uintptr) {
	if a.currentIcon != 0 && a.currentIcon != newIcon {
		procDestroyIcon.Call(a.currentIcon)
	}
	a.currentIcon = newIcon
}

func (a *App) updateTrayFromSnapshot() {
	if !a.trayAdded {
		a.addTrayIcon()
	}
	devices, _ := a.mgr.Snapshot()
	lowest, charging := battery.LowestEffectiveLevel(devices)
	newIcon := createTrayBatteryIcon(lowest, charging)
	a.setCurrentIcon(newIcon)

	if a.trayAdded {
		var nid notifyIconDataW
		nid.CbSize = uint32(unsafe.Sizeof(nid))
		nid.Hwnd = a.hwnd
		nid.UID = 1
		nid.UFlags = nifIcon | nifTip | nifGUID
		nid.HIcon = a.currentIcon
		nid.GuidItem = vyltTrayGUID
		copyUTF16(nid.SzTip[:], battery.TooltipSummary(devices))
		ret, _, _ := procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
		if ret == 0 {
			nid.UFlags = nifIcon | nifTip
			procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
		}
	}

	if a.flyout != nil {
		a.flyout.RefreshUI()
	}
	if a.widget != nil {
		a.widget.RefreshUI()
	}
	if a.mediaFlyout != nil {
		a.mediaFlyout.RefreshUI()
	}
	if a.mediaWidget != nil {
		a.mediaWidget.RefreshUI()
	}
}

func (a *App) scheduleMemoryTrim() {
	if a.hwnd != 0 {
		procSetTimer.Call(a.hwnd, timerMemoryTrim, 2500, 0)
	}
}

func (a *App) syncHardwarePause() {
	if a == nil || a.hwMgr == nil {
		return
	}
	widgetOn := a.cfg != nil && a.cfg.Get().HardwareWidget
	flyoutOn := a.hwFlyout != nil && a.hwFlyout.IsVisible()
	shouldPause := a.displayOff || (!widgetOn && !flyoutOn)
	a.hwMgr.SetPaused(shouldPause)
}

func (a *App) triggerPawnIOInstall() {
	if a == nil || appenv.IsStoreManaged() || a.flyout == nil || a.flyout.pawnInstalling {
		return
	}
	a.flyout.pawnInstalling = true
	a.flyout.pawnNotice = ""
	a.flyout.RefreshUI()

	vendor := ""
	if a.hwMgr != nil {
		vendor = a.hwMgr.Snapshot().CPUVendor
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		err := hwmon.SetupPawnIO(ctx, vendor)
		tr := i18n.T()
		notice := tr.HwPawnInstalledOk
		if err != nil {
			notice = tr.HwPawnInstallErr
		} else if a.hwMgr != nil {
			a.hwMgr.ReinitPawnIO()
		}
		a.alertMu.Lock()
		a.pawnDoneNotice = notice
		a.alertMu.Unlock()
		if a.hwnd != 0 {
			procPostMessageW.Call(a.hwnd, wmAppPawnIOStatus, 0, 0)
		}
	}()
}

func (a *App) triggerUpdateCheck(manual bool) {
	if appenv.IsStoreManaged() {
		return
	}
	a.alertMu.Lock()
	if a.updateChecking || a.updPhase == "downloading" || a.updPhase == "installing" {
		a.alertMu.Unlock()
		return
	}
	a.updateChecking = true
	if manual {
		a.updateCheckErr = updater.ErrKindNone
		a.updErrKind = updater.ErrKindNone
	}
	checked := a.updateChecked
	rel := a.pendingUpdateRel
	a.alertMu.Unlock()

	if manual && a.flyout != nil {
		a.flyout.SetUpdateState(true, checked, rel, updater.ErrKindNone)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		latest, hasNew, err := updater.CheckLatest(ctx)

		a.alertMu.Lock()
		a.updateChecking = false
		if err == nil {
			a.updateChecked = true
			a.updateCheckErr = updater.ErrKindNone
			if hasNew {
				a.pendingUpdateRel = latest
			} else {
				a.pendingUpdateRel = nil
			}
		} else if manual {
			a.updateCheckErr = updater.ClassifyError(err)
		}
		a.alertMu.Unlock()

		if a.hwnd != 0 {
			procPostMessageW.Call(a.hwnd, wmAppUpdateStatus, 0, 0)
		}
	}()
}

func (a *App) triggerApplyUpdate() {
	if appenv.IsStoreManaged() {
		return
	}
	a.alertMu.Lock()
	if a.updPhase == "downloading" || a.updPhase == "installing" {
		a.alertMu.Unlock()
		return
	}
	rel := a.pendingUpdateRel
	a.alertMu.Unlock()
	if rel == nil || !rel.CanApplyInApp() {
		return
	}
	a.postUpdateProgress("downloading", 0, false, updater.ErrKindNone)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		err := updater.StageAndLaunchUpdate(ctx, rel, func(pct int) {
			a.postUpdateProgress("downloading", pct, false, updater.ErrKindNone)
		})
		if err != nil {
			a.postUpdateProgress("error", 0, false, updater.ClassifyError(err))
			return
		}
		a.postUpdateProgress("installing", 100, true, updater.ErrKindNone)
	}()
}

func (a *App) postUpdateProgress(phase string, pct int, quit bool, errKind updater.ErrorKind) {
	a.alertMu.Lock()
	a.updPhase = phase
	a.updPct = pct
	a.updShouldQuit = quit
	a.updErrKind = errKind
	a.alertMu.Unlock()
	if a.hwnd != 0 {
		procPostMessageW.Call(a.hwnd, wmAppUpdateProgress, 0, 0)
	}
}

// SendQuitToRunningInstance signals an existing Vylt instance to close cleanly (for `--quit`).
func SendQuitToRunningInstance() bool {
	cls, _ := syscall.UTF16PtrFromString("VyltTrayOwner")
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(cls)), 0)
	if hwnd == 0 {
		return false
	}
	procPostMessageW.Call(hwnd, wmClose, 0, 0)
	return true
}

// SendShowToRunningInstance asks an existing Vylt instance to open its Flyout panel
// (e.g., when re-launched from Start Menu or Microsoft Store while already running).
func SendShowToRunningInstance() bool {
	cls, _ := syscall.UTF16PtrFromString("VyltTrayOwner")
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(cls)), 0)
	if hwnd == 0 {
		return false
	}
	procPostMessageW.Call(hwnd, wmAppShowFlyout, 0, 0)
	return true
}

func (a *App) showLowBatteryNotification(ev battery.LowAlertEvent) {
	if (a.cfg.Get().GameModeSilence && isNotificationSuppressedByGameMode()) || a.isStudyDNDActive() {
		a.deferLowAlert(ev)
		return
	}
	a.deliverLowBatteryNotification(ev)
}

func (a *App) deferLowAlert(ev battery.LowAlertEvent) {
	a.alertMu.Lock()
	replaced := false
	for i := range a.deferredLow {
		if a.deferredLow[i].Device.ID == ev.Device.ID {
			a.deferredLow[i] = ev
			replaced = true
			break
		}
	}
	if !replaced {
		a.deferredLow = append(a.deferredLow, ev)
	}
	a.alertMu.Unlock()
	procSetTimer.Call(a.hwnd, timerDeferredAlerts, 5000, 0)
}

func (a *App) deferFullAlert(dev battery.DeviceBattery) {
	a.alertMu.Lock()
	replaced := false
	for i := range a.deferredFull {
		if a.deferredFull[i].ID == dev.ID {
			a.deferredFull[i] = dev
			replaced = true
			break
		}
	}
	if !replaced {
		a.deferredFull = append(a.deferredFull, dev)
	}
	a.alertMu.Unlock()
	procSetTimer.Call(a.hwnd, timerDeferredAlerts, 5000, 0)
}

func (a *App) flushDeferredAlerts() {
	if (a.cfg.Get().GameModeSilence && isNotificationSuppressedByGameMode()) || a.isStudyDNDActive() {
		return
	}
	a.alertMu.Lock()
	lows := a.deferredLow
	fulls := a.deferredFull
	cis := a.deferredCI
	a.deferredLow = nil
	a.deferredFull = nil
	a.deferredCI = nil
	a.alertMu.Unlock()

	procKillTimer.Call(a.hwnd, timerDeferredAlerts)

	// Re-check live snapshot so we don't show stale low-battery alerts if the device was already plugged in
	devices, _ := a.mgr.Snapshot()
	byID := make(map[string]battery.DeviceBattery, len(devices))
	for _, d := range devices {
		byID[d.ID] = d
	}

	for _, ev := range lows {
		if live, ok := byID[ev.Device.ID]; ok {
			if live.State == battery.StateCharging || live.State == battery.StateFull {
				continue
			}
			if live.Level >= 0 {
				ev.Device = live
			}
		}
		if a.cfg.IsAlertMuted(ev.Device.ID) || a.mgr.IsDeviceSnoozed(ev.Device.ID) {
			continue
		}
		a.deliverLowBatteryNotification(ev)
	}
	for _, dev := range fulls {
		a.deliverFullChargeNotification(dev)
	}
	for _, ci := range cis {
		a.deliverGitHubCIAlert(ci, true)
	}
}

func (a *App) deliverLowBatteryNotification(ev battery.LowAlertEvent) {
	tr := i18n.T()
	title := tr.NotifLowTitle
	body := fmt.Sprintf(tr.NotifLowBody, ev.Device.Name, ev.Device.Level)
	infoFlags := uint32(niifWarning)
	switch ev.Tier {
	case battery.TierCritical:
		title = tr.NotifCritTitle
		body = fmt.Sprintf(tr.NotifCritBody, ev.Device.Name, ev.Device.Level)
	case battery.TierEmergency:
		infoFlags = niifError
		title = tr.NotifEmergTitle
		body = fmt.Sprintf(tr.NotifEmergBody, ev.Device.Name, ev.Device.Level)
	}

	buttons := []toastButton{
		{Label: tr.ToastSnooze1h, Arguments: "snooze:" + ev.Device.ID},
		{Label: tr.ToastMute, Arguments: "mute:" + ev.Device.ID},
	}
	if showNativeWin11Toast("low_"+ev.Device.ID, title, body, buttons) {
		return
	}

	// Fallback to classic tray balloon if WinRT Toast is unavailable
	if !a.trayAdded {
		return
	}
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.Hwnd = a.hwnd
	nid.UID = 1
	nid.UFlags = nifInfo | nifGUID
	nid.DwInfoFlags = infoFlags
	nid.GuidItem = vyltTrayGUID
	copyUTF16(nid.SzInfoTitle[:], title)
	copyUTF16(nid.SzInfo[:], body)
	ret, _, _ := procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	if ret == 0 {
		nid.UFlags = nifInfo
		procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	}
}

func (a *App) showFullChargeNotification(dev battery.DeviceBattery) {
	if (a.cfg.Get().GameModeSilence && isNotificationSuppressedByGameMode()) || a.isStudyDNDActive() {
		a.deferFullAlert(dev)
		return
	}
	a.deliverFullChargeNotification(dev)
}

func (a *App) deliverFullChargeNotification(dev battery.DeviceBattery) {
	tr := i18n.T()
	title := tr.NotifFullTitle
	body := fmt.Sprintf(tr.NotifFullBody, dev.Name)
	if showNativeWin11Toast("full_"+dev.ID, title, body, nil) {
		return
	}

	if !a.trayAdded {
		return
	}
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.Hwnd = a.hwnd
	nid.UID = 1
	nid.UFlags = nifInfo | nifGUID
	nid.DwInfoFlags = niifInfo
	nid.GuidItem = vyltTrayGUID
	copyUTF16(nid.SzInfoTitle[:], title)
	copyUTF16(nid.SzInfo[:], body)
	ret, _, _ := procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	if ret == 0 {
		nid.UFlags = nifInfo
		procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	}
}

func (a *App) handleToastActions() {
	a.alertMu.Lock()
	acts := a.toastActionQ
	a.toastActionQ = nil
	a.alertMu.Unlock()

	for _, act := range acts {
		switch act.action {
		case "snooze":
			if act.deviceID != "" {
				a.mgr.SnoozeDevice(act.deviceID, time.Hour)
			}
		case "mute":
			if act.deviceID != "" {
				_ = a.cfg.SetAlertOverride(act.deviceID, -1)
				if a.flyout != nil {
					a.flyout.RefreshUI()
				}
			}
		case "open":
			if a.flyout != nil {
				a.flyout.Show()
			}
		case "study_break":
			if a.studyMgr != nil {
				if a.studyMgr.Snapshot().Phase == study.PhaseLongBreak {
					a.studyMgr.StartLongBreak()
				} else {
					a.studyMgr.StartShortBreak()
				}
			}
		case "study_extend":
			if a.studyMgr != nil {
				a.studyMgr.ExtendFocus(5)
			}
		case "study_focus":
			if a.studyMgr != nil {
				a.studyMgr.StartFocus()
			}
		case "gh_open_url":
			if strings.HasPrefix(act.deviceID, "https://github.com/") {
				openURLInBrowser(act.deviceID)
			}
		}
	}
}

func (a *App) showContextMenu() {
	a.showContextMenuWithAnchor(false, 0, 0, 0)
}

func (a *App) showContextMenuWithAnchor(hasAnchor bool, anchorX, anchorY int32, monH uintptr) {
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

	c := a.cfg.Get()
	tr := i18n.T()
	autoHideLabel := tr.MenuAutoHideDef
	if c.AutoHideOfflineMin > 0 {
		autoHideLabel = fmt.Sprintf(tr.MenuAutoHideFmt, c.AutoHideOfflineMin)
	}

	appendTo(menu, mfString, cmdOpen, tr.MenuOpenPanel)
	appendTo(menu, mfString, cmdRefresh, tr.MenuRefreshNow)
	appendTo(menu, mfSeparator, 0, "")

	// Submenu: Battery Bar
	if battSub, _, _ := procCreatePopupMenu.Call(); battSub != 0 {
		defer procDestroyMenu.Call(battSub)
		appendTo(battSub, chk(c.TaskbarWidget), cmdTaskbarWidget, tr.MenuShowBar)
		appendTo(battSub, chk(c.TaskbarCompact), cmdTaskbarCompact, tr.MenuCompactBar)
		appendTo(battSub, chk(!c.TaskbarHideLogo), cmdTaskbarVyltLogo, tr.MenuVyltLogo)
		appendTo(battSub, chk(c.TaskbarBrandBadge), cmdTaskbarBrandBadge, tr.MenuBrandBadge)
		appendTo(battSub, mfSeparator, 0, "")
		if posSub, _, _ := procCreatePopupMenu.Call(); posSub != 0 {
			defer procDestroyMenu.Call(posSub)
			appendTo(posSub, chk(c.TaskbarPosPreset == "" && !a.cfg.HasCustomTaskbarPos()), cmdBattPosAuto, tr.MenuPosAuto)
			appendTo(posSub, chk(c.TaskbarPosPreset == "left"), cmdBattPosLeft, tr.MenuPosLeft)
			appendTo(posSub, chk(c.TaskbarPosPreset == "right"), cmdBattPosRight, tr.MenuPosRight)
			appendTo(battSub, mfPopup|mfString, posSub, tr.MenuSubPosition)
		}
		appendTo(battSub, mfString, cmdResetWidgetPos, tr.MenuResetBarPos)
		appendTo(menu, mfPopup|mfString, battSub, tr.MenuSubBattery)
	}

	// Submenu: Media Bar
	if mediaSub, _, _ := procCreatePopupMenu.Call(); mediaSub != 0 {
		defer procDestroyMenu.Call(mediaSub)
		appendTo(mediaSub, chk(c.MediaWidget), cmdMediaWidget, tr.MenuShowMediaBar)
		appendTo(mediaSub, chk(c.MediaCompact), cmdMediaCompactT, tr.MenuMediaCompact)
		appendTo(mediaSub, chk(c.MediaVinylMode), cmdMediaVinylT, tr.MenuMediaVinyl)
		appendTo(mediaSub, chk(c.MediaAudioBattery), cmdMediaAudioBatT, tr.MenuMediaAudioBatt)
		appendTo(mediaSub, mfSeparator, 0, "")
		if posSub, _, _ := procCreatePopupMenu.Call(); posSub != 0 {
			defer procDestroyMenu.Call(posSub)
			appendTo(posSub, chk(c.MediaPosPreset == "" && !a.cfg.HasCustomMediaPos()), cmdMediaPosAutoT, tr.MenuPosAuto)
			appendTo(posSub, chk(c.MediaPosPreset == "left"), cmdMediaPosLeftT, tr.MenuPosLeft)
			appendTo(posSub, chk(c.MediaPosPreset == "right"), cmdMediaPosRightT, tr.MenuPosRight)
			appendTo(mediaSub, mfPopup|mfString, posSub, tr.MenuSubPosition)
		}
		appendTo(mediaSub, mfString, cmdResetMediaPosT, tr.MenuResetMediaPos)
		appendTo(menu, mfPopup|mfString, mediaSub, tr.MenuSubMedia)
	}

	// Submenu: Hardware Bar
	if hwSub, _, _ := procCreatePopupMenu.Call(); hwSub != 0 {
		defer procDestroyMenu.Call(hwSub)
		appendTo(hwSub, chk(c.HardwareWidget), cmdHwWidgetT, tr.MenuShowHwBar)
		appendTo(hwSub, chk(c.HardwareCompact), cmdHwCompactT, tr.MenuHwCompact)
		appendTo(hwSub, chk(c.HardwareShowTemps), cmdHwTempsT, tr.MenuHwShowTemps)
		appendTo(hwSub, mfSeparator, 0, "")
		if posSub, _, _ := procCreatePopupMenu.Call(); posSub != 0 {
			defer procDestroyMenu.Call(posSub)
			appendTo(posSub, chk(c.HardwarePosPreset == "" && !a.cfg.HasCustomHardwarePos()), cmdHwPosAutoT, tr.MenuPosAuto)
			appendTo(posSub, chk(c.HardwarePosPreset == "left"), cmdHwPosLeftT, tr.MenuPosLeft)
			appendTo(posSub, chk(c.HardwarePosPreset == "right"), cmdHwPosRightT, tr.MenuPosRight)
			appendTo(hwSub, mfPopup|mfString, posSub, tr.MenuSubPosition)
		}
		appendTo(hwSub, mfString, cmdResetHwPosT, tr.MenuResetHwPos)
		appendTo(menu, mfPopup|mfString, hwSub, tr.MenuSubHardware)
	}

	// Submenu: Study / Pomodoro Bar
	if studySub, _, _ := procCreatePopupMenu.Call(); studySub != 0 {
		defer procDestroyMenu.Call(studySub)
		appendTo(studySub, mfString, cmdStudyOpenT, tr.MenuOpenPanel)
		studyToggleLbl := tr.StudyStart
		if a.studyMgr != nil {
			sn := a.studyMgr.Snapshot()
			if sn.Running {
				studyToggleLbl = tr.StudyPause
			} else if sn.Phase != study.PhaseIdle {
				studyToggleLbl = tr.StudyResume
			}
		}
		appendTo(studySub, mfString, cmdStudyToggleT, studyToggleLbl)
		appendTo(studySub, mfSeparator, 0, "")
		appendTo(studySub, chk(c.StudyWidget), cmdStudyWidgetT, tr.StudyWidgetLabel)
		appendTo(studySub, chk(c.StudyCompact), cmdStudyCompactT, tr.StudyCompactLabel)
		appendTo(studySub, mfSeparator, 0, "")
		if posSub, _, _ := procCreatePopupMenu.Call(); posSub != 0 {
			defer procDestroyMenu.Call(posSub)
			appendTo(posSub, chk(c.StudyPosPreset == "" && !a.cfg.HasCustomStudyPos()), cmdStudyPosAutoT, tr.MenuPosAuto)
			appendTo(posSub, chk(c.StudyPosPreset == "left"), cmdStudyPosLeftT, tr.MenuPosLeft)
			appendTo(posSub, chk(c.StudyPosPreset == "right"), cmdStudyPosRightT, tr.MenuPosRight)
			appendTo(studySub, mfPopup|mfString, posSub, tr.MenuSubPosition)
		}
		appendTo(studySub, mfString, cmdResetStudyPosT, tr.StudyResetPos)
		appendTo(menu, mfPopup|mfString, studySub, tr.TrayStudySubmenu)
	}

	// Submenu: GitHub Bar (only visible when Developer Mode is active)
	if c.DevMode {
		if ghSub, _, _ := procCreatePopupMenu.Call(); ghSub != 0 {
			defer procDestroyMenu.Call(ghSub)
			appendTo(ghSub, mfString, cmdGHOpenT, tr.MenuOpenPanel)
			appendTo(ghSub, mfString, cmdGHRefreshT, tr.GitHubRefreshNow)
			appendTo(ghSub, mfSeparator, 0, "")
			appendTo(ghSub, chk(c.GitHubWidget), cmdGHWidgetT, tr.GitHubWidgetLabel)
			appendTo(ghSub, chk(c.GitHubCompact), cmdGHCompactT, tr.UltraCompactMode)
			appendTo(ghSub, mfSeparator, 0, "")
			if posSub, _, _ := procCreatePopupMenu.Call(); posSub != 0 {
				defer procDestroyMenu.Call(posSub)
				appendTo(posSub, chk(c.GitHubPosPreset == "" && !a.cfg.HasCustomGitHubPos()), cmdGHPosAutoT, tr.MenuPosAuto)
				appendTo(posSub, chk(c.GitHubPosPreset == "left"), cmdGHPosLeftT, tr.MenuPosLeft)
				appendTo(posSub, chk(c.GitHubPosPreset == "right"), cmdGHPosRightT, tr.MenuPosRight)
				appendTo(ghSub, mfPopup|mfString, posSub, tr.MenuSubPosition)
			}
			appendTo(ghSub, mfString, cmdResetGHPosT, tr.GitHubResetPos)
			appendTo(menu, mfPopup|mfString, ghSub, tr.TrayGitHubSubmenu)
		}
	}

	// Submenu: Taskbar Profiles
	if profSub, _, _ := procCreatePopupMenu.Call(); profSub != 0 {
		defer procDestroyMenu.Call(profSub)
		curProf := config.NormalizeTaskbarProfile(c.TaskbarProfile)
		appendTo(profSub, chk(curProf == "full"), cmdProfileFull, tr.ProfileFull)
		appendTo(profSub, chk(curProf == "study"), cmdProfileStudy, tr.ProfileStudy)
		if c.DevMode {
			appendTo(profSub, chk(curProf == "dev"), cmdProfileDev, tr.ProfileDev)
		}
		appendTo(profSub, chk(curProf == "game"), cmdProfileGame, tr.ProfileGame)
		appendTo(menu, mfPopup|mfString, profSub, tr.ProfileSubmenu)
	}

	appendTo(menu, chk(c.DevMode), cmdDevMode, tr.DevModeLabel)

	appendTo(menu, chk(c.TaskbarLocked), cmdLockBarPos, tr.MenuLockBarPos)
	appendTo(menu, mfString, cmdWinTaskbarCfg, tr.MenuWinTrayCfg)
	appendTo(menu, mfSeparator, 0, "")
	appendTo(menu, chk(autostart.IsEnabled()), cmdAutostart, tr.StartWithWindows)

	// Submenu: Alerts & Offline
	if alertSub, _, _ := procCreatePopupMenu.Call(); alertSub != 0 {
		defer procDestroyMenu.Call(alertSub)
		appendTo(alertSub, chk(c.LowBatteryAlert), cmdAlerts, fmt.Sprintf(tr.MenuLowAlertFmt, c.LowBatteryPercent))
		appendTo(alertSub, chk(c.FullChargeAlert), cmdFullAlert, tr.MenuFullAlert)
		appendTo(alertSub, mfSeparator, 0, "")
		appendTo(alertSub, chk(c.AutoHideOfflineMin > 0), cmdAutoHideOff, autoHideLabel)
		appendTo(menu, mfPopup|mfString, alertSub, tr.MenuSubAlerts)
	}

	if hidden := a.cfg.HiddenCount(); hidden > 0 {
		appendTo(menu, mfString, cmdUnhideAll, fmt.Sprintf(tr.RestoreCount, hidden))
	}
	appendTo(menu, mfString, cmdConfig, tr.MenuSettings)
	appendTo(menu, mfSeparator, 0, "")
	appendTo(menu, mfString, cmdExit, tr.Quit)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(a.hwnd)

	cmd, _, _ := procTrackPopupMenu.Call(
		menu,
		tpmRightButton|tpmBottomAlign|tpmReturnCmd,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		a.hwnd,
		0,
	)
	procPostMessageW.Call(a.hwnd, wmNull, 0, 0)

	switch cmd {
	case cmdOpen:
		if hasAnchor {
			a.flyout.ShowAt(anchorX, anchorY, monH)
		} else {
			a.flyout.Show()
		}
	case cmdRefresh:
		a.mgr.TriggerRefresh()
	case cmdTaskbarWidget:
		a.toggleTaskbarWidget()
	case cmdTaskbarCompact:
		if a.widget != nil {
			a.widget.ToggleCompact()
			coordinateTaskbarWidgets("battery")
		}
	case cmdTaskbarVyltLogo:
		_ = a.cfg.SetTaskbarHideLogo(!a.cfg.Get().TaskbarHideLogo)
		if a.widget != nil {
			a.widget.RefreshUI()
			coordinateTaskbarWidgets("battery")
		}
		a.flyout.RefreshUI()
	case cmdTaskbarBrandBadge:
		_ = a.cfg.SetTaskbarBrandBadge(!a.cfg.Get().TaskbarBrandBadge)
		if a.widget != nil {
			a.widget.RefreshUI()
			coordinateTaskbarWidgets("battery")
		}
		a.flyout.RefreshUI()
	case cmdBattPosAuto:
		if a.widget != nil {
			a.widget.SetPositionPreset("")
		}
		a.flyout.RefreshUI()
	case cmdBattPosLeft:
		if a.widget != nil {
			a.widget.SetPositionPreset("left")
		}
		a.flyout.RefreshUI()
	case cmdBattPosRight:
		if a.widget != nil {
			a.widget.SetPositionPreset("right")
		}
		a.flyout.RefreshUI()
	case cmdResetWidgetPos:
		if a.widget != nil {
			a.widget.ResetPosition()
		}
		a.flyout.RefreshUI()
	case cmdMediaWidget:
		if a.mediaWidget != nil {
			a.mediaWidget.SetEnabled(!a.cfg.Get().MediaWidget)
		}
		a.flyout.RefreshUI()
	case cmdMediaCompactT:
		if a.mediaWidget != nil {
			a.mediaWidget.ToggleCompact()
		}
		a.flyout.RefreshUI()
	case cmdMediaVinylT:
		_ = a.cfg.SetMediaVinylMode(!a.cfg.Get().MediaVinylMode)
		if a.mediaWidget != nil {
			a.mediaWidget.SyncAndShow()
		}
		if a.mediaFlyout != nil {
			a.mediaFlyout.RefreshTheme()
		}
		a.flyout.RefreshUI()
	case cmdMediaAudioBatT:
		_ = a.cfg.SetMediaAudioBattery(!a.cfg.Get().MediaAudioBattery)
		if a.mediaWidget != nil {
			a.mediaWidget.SyncAndShow()
		}
		a.flyout.RefreshUI()
	case cmdMediaPosAutoT:
		if a.mediaWidget != nil {
			a.mediaWidget.SetPositionPreset("")
		}
		a.flyout.RefreshUI()
	case cmdMediaPosLeftT:
		if a.mediaWidget != nil {
			a.mediaWidget.SetPositionPreset("left")
		}
		a.flyout.RefreshUI()
	case cmdMediaPosRightT:
		if a.mediaWidget != nil {
			a.mediaWidget.SetPositionPreset("right")
		}
		a.flyout.RefreshUI()
	case cmdResetMediaPosT:
		if a.mediaWidget != nil {
			a.mediaWidget.ResetPosition()
		}
		a.flyout.RefreshUI()
	case cmdHwWidgetT:
		if a.hwWidget != nil {
			a.hwWidget.SetEnabled(!a.cfg.Get().HardwareWidget)
		}
		a.syncHardwarePause()
		a.flyout.RefreshUI()
	case cmdHwCompactT:
		if a.hwWidget != nil {
			a.hwWidget.ToggleCompact()
		}
		a.flyout.RefreshUI()
	case cmdHwTempsT:
		_ = a.cfg.SetHardwareShowTemps(!a.cfg.Get().HardwareShowTemps)
		if a.hwWidget != nil {
			a.hwWidget.lastSig = ""
			a.hwWidget.SyncAndShow()
			coordinateTaskbarWidgets("hardware")
		}
		a.flyout.RefreshUI()
	case cmdHwPosAutoT:
		if a.hwWidget != nil {
			a.hwWidget.SetPositionPreset("")
		}
		a.flyout.RefreshUI()
	case cmdHwPosLeftT:
		if a.hwWidget != nil {
			a.hwWidget.SetPositionPreset("left")
		}
		a.flyout.RefreshUI()
	case cmdHwPosRightT:
		if a.hwWidget != nil {
			a.hwWidget.SetPositionPreset("right")
		}
		a.flyout.RefreshUI()
	case cmdResetHwPosT:
		if a.hwWidget != nil {
			a.hwWidget.ResetPosition()
		}
		a.flyout.RefreshUI()
	case cmdStudyOpenT:
		a.toggleStudyFlyout()
	case cmdStudyToggleT:
		a.toggleStudyStartPauseWithOSD()
	case cmdStudyWidgetT:
		if a.studyWidget != nil {
			a.studyWidget.SetEnabled(!a.cfg.Get().StudyWidget)
		}
		a.flyout.RefreshUI()
	case cmdStudyCompactT:
		if a.studyWidget != nil {
			a.studyWidget.ToggleCompact()
		}
		a.flyout.RefreshUI()
	case cmdStudyPosAutoT:
		if a.studyWidget != nil {
			a.studyWidget.SetPositionPreset("")
		}
		a.flyout.RefreshUI()
	case cmdStudyPosLeftT:
		if a.studyWidget != nil {
			a.studyWidget.SetPositionPreset("left")
		}
		a.flyout.RefreshUI()
	case cmdStudyPosRightT:
		if a.studyWidget != nil {
			a.studyWidget.SetPositionPreset("right")
		}
		a.flyout.RefreshUI()
	case cmdResetStudyPosT:
		if a.studyWidget != nil {
			a.studyWidget.ResetPosition()
		}
		a.flyout.RefreshUI()
	case cmdProfileFull:
		a.applyTaskbarProfile("full", true)
	case cmdProfileStudy:
		a.applyTaskbarProfile("study", true)
	case cmdProfileDev:
		a.applyTaskbarProfile("dev", true)
	case cmdProfileGame:
		a.applyTaskbarProfile("game", true)
	case cmdDevMode:
		a.toggleDevMode()
	case cmdGHOpenT:
		a.openGitHubFlyout()
	case cmdGHRefreshT:
		a.refreshGitHubWithOSD()
	case cmdGHWidgetT:
		if a.ghWidget != nil {
			a.ghWidget.SetEnabled(!a.cfg.Get().GitHubWidget)
		}
		a.flyout.RefreshUI()
	case cmdGHCompactT:
		if a.ghWidget != nil {
			a.ghWidget.ToggleCompact()
		}
		a.flyout.RefreshUI()
	case cmdGHPosAutoT:
		if a.ghWidget != nil {
			a.ghWidget.SetPositionPreset("")
		}
		a.flyout.RefreshUI()
	case cmdGHPosLeftT:
		if a.ghWidget != nil {
			a.ghWidget.SetPositionPreset("left")
		}
		a.flyout.RefreshUI()
	case cmdGHPosRightT:
		if a.ghWidget != nil {
			a.ghWidget.SetPositionPreset("right")
		}
		a.flyout.RefreshUI()
	case cmdResetGHPosT:
		if a.ghWidget != nil {
			a.ghWidget.ResetPosition()
		}
		a.flyout.RefreshUI()
	case cmdLockBarPos:
		_ = a.cfg.SetTaskbarLocked(!a.cfg.Get().TaskbarLocked)
		a.flyout.RefreshUI()
	case cmdWinTaskbarCfg:
		openConfigFile("ms-settings:taskbar")
	case cmdAutostart:
		if err := autostart.SetEnabled(!autostart.IsEnabled()); err != nil && a.flyout != nil {
			a.flyout.ShowAutostartFeedback(err)
		} else if a.flyout != nil {
			a.flyout.RefreshUI()
		}
	case cmdAlerts:
		_ = a.cfg.SetLowBatteryAlert(!a.cfg.Get().LowBatteryAlert)
		a.flyout.RefreshUI()
	case cmdFullAlert:
		_ = a.cfg.SetFullChargeAlert(!a.cfg.Get().FullChargeAlert)
	case cmdAutoHideOff:
		if a.cfg.Get().AutoHideOfflineMin > 0 {
			_ = a.cfg.SetAutoHideOfflineMin(0)
		} else {
			_ = a.cfg.SetAutoHideOfflineMin(15)
		}
		a.mgr.TriggerRefresh()
	case cmdUnhideAll:
		_ = a.cfg.UnhideAll()
		a.mgr.TriggerRefresh()
	case cmdConfig:
		if hasAnchor {
			a.flyout.ShowSettingsAt(anchorX, anchorY, monH)
		} else {
			a.flyout.ShowSettings()
		}
	case cmdExit:
		a.Quit()
	}
}

func copyUTF16(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	a := activeApp
	if a == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}

	if a.taskbarCreatedId != 0 && msg == a.taskbarCreatedId {
		invalidateTaskbarProbeCache()
		invalidateTransparentTaskbarCache()
		a.trayAdded = false
		a.addTrayIcon()
		a.updateTrayFromSnapshot()
		if a.widget != nil {
			a.widget.HandleTaskbarCreated()
		}
		if a.mediaWidget != nil {
			a.mediaWidget.HandleTaskbarCreated()
		}
		if a.hwWidget != nil {
			a.hwWidget.HandleTaskbarCreated()
		}
		if a.studyWidget != nil {
			a.studyWidget.HandleTaskbarCreated()
		}
		if a.ghWidget != nil {
			a.ghWidget.HandleTaskbarCreated()
		}
		return 0
	}

	switch msg {
	case wmTrayCallback:
		switch uint32(lParam & 0xFFFF) {
		case wmLButtonUp:
			if a.mediaFlyout != nil {
				a.mediaFlyout.Hide()
			}
			if a.hwFlyout != nil {
				a.hwFlyout.Hide()
			}
			if a.studyFlyout != nil {
				a.studyFlyout.Hide()
			}
			if a.ghFlyout != nil {
				a.ghFlyout.Hide()
			}
			a.flyout.Toggle()
		case wmRButtonUp:
			a.flyout.Hide()
			a.showContextMenu()
		}
		return 0
	case wmAppRefreshUI:
		a.updateTrayFromSnapshot()
		return 0
	case wmAppRefreshMedia:
		if a.mediaWidget != nil {
			a.mediaWidget.RefreshUI()
		}
		if a.mediaFlyout != nil {
			a.mediaFlyout.RefreshUI()
		}
		return 0
	case wmAppRefreshHw:
		if a.hwWidget != nil {
			a.hwWidget.RefreshUI()
		}
		if a.hwFlyout != nil {
			a.hwFlyout.RefreshUI()
		}
		return 0
	case wmAppRefreshStudy:
		if a.studyMgr != nil {
			sn := a.studyMgr.Snapshot()
			a.syncStudyFocusSideEffects(sn)
			a.syncFocusMediaState()
			if a.studyWidget != nil {
				a.studyWidget.SetSnapshot(sn)
			}
			if a.ghFlyout != nil {
				a.ghFlyout.SetStudySnapshot(sn)
			}
		}
		if a.studyFlyout != nil {
			a.studyFlyout.RefreshUI()
		}
		return 0
	case wmAppStudyComplete:
		a.alertMu.Lock()
		evs := a.studyCompleteQ
		a.studyCompleteQ = nil
		a.alertMu.Unlock()
		for _, ev := range evs {
			a.showStudyCompleteToast(ev)
		}
		if a.studyMgr != nil {
			sn := a.studyMgr.Snapshot()
			a.syncStudyFocusSideEffects(sn)
			a.syncFocusMediaState()
			if a.studyWidget != nil {
				a.studyWidget.SetSnapshot(sn)
			}
			if a.ghFlyout != nil {
				a.ghFlyout.SetStudySnapshot(sn)
			}
		}
		if a.studyFlyout != nil {
			a.studyFlyout.RefreshUI()
		}
		return 0
	case wmAppRefreshGitHub:
		a.alertMu.Lock()
		notices := a.ghNoticeQueue
		a.ghNoticeQueue = nil
		importErr := a.ghImportErr
		importDone := a.ghImportFinished
		a.ghImportErr = ""
		a.ghImportFinished = false
		a.alertMu.Unlock()
		if a.ghMgr != nil {
			ghSn := a.ghMgr.Snapshot()
			if a.ghFlyout != nil {
				if importDone {
					a.ghFlyout.SetImportResult(importErr)
				}
				a.ghFlyout.SetSnapshot(ghSn)
			}
			if a.ghWidget != nil {
				a.ghWidget.SetSnapshot(ghSn)
			}
			if a.studyFlyout != nil {
				a.studyFlyout.SetGitHubSnapshot(ghSn)
			}
		} else if importDone && a.ghFlyout != nil {
			a.ghFlyout.SetImportResult(importErr)
		}
		if a.osd != nil && len(notices) > 0 {
			a.osd.Show(osdIconGitHub, "", i18n.T().GitHubTitle, notices[len(notices)-1], "")
		}
		return 0
	case wmAppGitHubCI:
		a.alertMu.Lock()
		cis := a.ciAlertQueue
		a.ciAlertQueue = nil
		a.alertMu.Unlock()
		for _, ci := range cis {
			a.handleGitHubCIAlert(ci)
		}
		return 0
	case wmAppPawnIOStatus:
		a.alertMu.Lock()
		notice := a.pawnDoneNotice
		a.alertMu.Unlock()
		if a.flyout != nil {
			a.flyout.pawnInstalling = false
			a.flyout.pawnNotice = notice
			a.flyout.RefreshUI()
		}
		return 0
	case wmAppLowAlert:
		a.alertMu.Lock()
		q := a.lowAlertQueue
		a.lowAlertQueue = nil
		a.alertMu.Unlock()
		for _, ev := range q {
			a.showLowBatteryNotification(ev)
		}
		return 0
	case wmAppFullAlert:
		a.alertMu.Lock()
		q := a.fullAlertQueue
		a.fullAlertQueue = nil
		a.alertMu.Unlock()
		for _, dev := range q {
			a.showFullChargeNotification(dev)
		}
		return 0
	case wmAppUpdateStatus:
		a.alertMu.Lock()
		checked := a.updateChecked
		rel := a.pendingUpdateRel
		errKind := a.updateCheckErr
		a.alertMu.Unlock()
		if a.flyout != nil {
			a.flyout.SetUpdateState(false, checked, rel, errKind)
		}
		return 0
	case wmAppUpdateProgress:
		a.alertMu.Lock()
		phase := a.updPhase
		pct := a.updPct
		quit := a.updShouldQuit
		errKind := a.updErrKind
		a.alertMu.Unlock()
		if a.flyout != nil {
			a.flyout.SetUpdateProgress(phase, pct, errKind)
		}
		if quit {
			a.Quit()
		}
		return 0
	case wmAppToastAction:
		a.handleToastActions()
		return 0
	case wmAppShowFlyout:
		if a.flyout != nil {
			a.flyout.Show()
		}
		return 0
	case wmHotkey:
		a.handleGlobalHotkey(wParam)
		return 0
	case wmDisplayChange, wmDpiChanged:
		// Resolution, DPI scale, or monitor topology changed: clear cached icon rects, dismiss popups, and resync taskbar widgets cleanly
		invalidateTaskbarProbeCache()
		invalidateTransparentTaskbarCache()
		if a.flyout != nil {
			a.flyout.Hide()
		}
		if a.mediaFlyout != nil {
			a.mediaFlyout.Hide()
		}
		if a.hwFlyout != nil {
			a.hwFlyout.Hide()
		}
		if a.studyFlyout != nil {
			a.studyFlyout.Hide()
		}
		if a.ghFlyout != nil {
			a.ghFlyout.Hide()
		}
		if a.widget != nil {
			a.widget.SyncAndShow()
		}
		if a.hwWidget != nil {
			a.hwWidget.SyncAndShow()
		}
		if a.mediaWidget != nil {
			a.mediaWidget.SyncAndShow()
		}
		if a.studyWidget != nil {
			a.studyWidget.SyncAndShow()
		}
		if a.ghWidget != nil {
			a.ghWidget.SyncAndShow()
		}
		return 0
	case wmSettingChange, wmDwmColorChanged:
		// Windows Light/Dark theme, Accent Color, or taskbar transparency change broadcast
		invalidateTransparentTaskbarCache()
		if a.flyout != nil {
			a.flyout.RefreshTheme()
		}
		if a.widget != nil {
			a.widget.RefreshTheme()
		}
		if a.mediaWidget != nil {
			a.mediaWidget.RefreshTheme()
		}
		if a.mediaFlyout != nil {
			a.mediaFlyout.RefreshTheme()
		}
		if a.hwWidget != nil {
			a.hwWidget.RefreshTheme()
		}
		if a.hwFlyout != nil {
			a.hwFlyout.RefreshTheme()
		}
		if a.studyWidget != nil {
			a.studyWidget.RefreshTheme()
		}
		if a.studyFlyout != nil {
			a.studyFlyout.RefreshTheme()
		}
		if a.ghWidget != nil {
			a.ghWidget.RefreshTheme()
		}
		if a.ghFlyout != nil {
			a.ghFlyout.RefreshTheme()
		}
		return 0
	case wmPowerBroadcast:
		// Pause hardware polling when display turns off, resume immediately on wake
		if wParam == pbtPowerSettingChange && lParam != 0 {
			pbs := (*powerBroadcastSetting)(wincom.Ptr(lParam))
			if pbs.PowerSetting == guidConsoleDisplayState && pbs.DataLength >= 1 {
				a.displayOff = pbs.Data[0] == 0
				a.syncHardwarePause()
			}
		}
		// Trigger burst re-poll after Windows wakes from sleep / hibernation
		if wParam == pbtApmResumeAutomatic || wParam == pbtApmResumeSuspend {
			a.displayOff = false
			a.syncHardwarePause()
			a.mgr.TriggerBurst(battery.RefreshResume)
		}
		return 1
	case wmDeviceChange:
		if wParam == dbtDevnodesChanged {
			procSetTimer.Call(hwnd, timerDeviceChangeDebounce, 1500, 0)
		}
		return 0
	case wmTimer:
		switch wParam {
		case timerDeviceChangeDebounce:
			procKillTimer.Call(hwnd, timerDeviceChangeDebounce)
			a.mgr.TriggerBurst(battery.RefreshArrival)
		case timerTrayRetry:
			a.addTrayIcon()
			if a.trayAdded {
				a.updateTrayFromSnapshot()
			}
		case timerMemoryTrim:
			procKillTimer.Call(hwnd, timerMemoryTrim)
			trimWorkingSet()
		case timerUpdateCheck:
			if appenv.IsStoreManaged() {
				procKillTimer.Call(hwnd, timerUpdateCheck)
				return 0
			}
			// Re-arm for 24 hours; only run check if AutoCheckUpdates is enabled
			procSetTimer.Call(hwnd, timerUpdateCheck, 24*60*60*1000, 0)
			if a.cfg.Get().AutoCheckUpdates {
				a.triggerUpdateCheck(false)
			}
		case timerDeferredAlerts:
			a.flushDeferredAlerts()
		case timerZOrderSettle:
			procKillTimer.Call(hwnd, timerZOrderSettle)
			if a.widget != nil {
				a.widget.EnsureAboveTaskbar()
			}
			if a.mediaWidget != nil {
				a.mediaWidget.EnsureAboveTaskbar()
			}
			if a.hwWidget != nil {
				a.hwWidget.EnsureAboveTaskbar()
			}
			if a.studyWidget != nil {
				a.studyWidget.EnsureAboveTaskbar()
			}
			if a.ghWidget != nil {
				a.ghWidget.EnsureAboveTaskbar()
			}
		case timerFirstRunShow:
			procKillTimer.Call(hwnd, timerFirstRunShow)
			if a.flyout != nil {
				a.flyout.Show()
			}
		}
		return 0
	case wmClose:
		a.Quit()
		return 0
	case wmDestroy:
		a.restoreDuckedApps()
		if a.ambientPlayer != nil {
			a.ambientPlayer.Stop()
		}
		if a.hotkeys != nil {
			a.hotkeys.UnregisterAll(hwnd)
		}
		if a.osd != nil {
			a.osd.Hide()
		}
		a.unhookForegroundEvents()
		releaseAllRetainedToasts()
		a.removeTrayIcon()
		procPostQuitMessage.Call(0)
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
