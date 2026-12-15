//go:build windows

package ui

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/appenv"
	"vylt/internal/autostart"
	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/i18n"
	"vylt/internal/media"
	"vylt/internal/updater"
)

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
	wmSettingChange     = 0x001A
	wmPowerBroadcast    = 0x0218
	wmDwmColorChanged   = 0x0320

	pbtApmResumeSuspend   = 0x0007
	pbtApmResumeAutomatic = 0x0012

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
	mgr              *battery.Manager
	cfg              *config.Store
	currentIcon      uintptr
	trayAdded        bool
	taskbarCreatedId uint32
	fgEventHook      uintptr

	alertMu         sync.Mutex
	lowAlertQueue   []battery.LowAlertEvent
	fullAlertQueue  []battery.DeviceBattery
	deferredLow     []battery.LowAlertEvent
	deferredFull    []battery.DeviceBattery
	toastActionQ     []toastActionMsg
	updPhase         string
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
	}
	flyout.onMediaRefresh = func() {
		if app.mediaWidget != nil {
			app.mediaWidget.SetEnabled(cfg.Get().MediaWidget)
		}
		if app.mediaFlyout != nil {
			app.mediaFlyout.RefreshUI()
		}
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
			app.flyout.ToggleAt(anchorX, anchorY, monH)
		}
		widget.onOpenDeviceAt = func(anchorX, anchorY int32, monH uintptr, devID string) {
			if app.mediaFlyout != nil {
				app.mediaFlyout.Hide()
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
		if tip, err := newMediaTooltip(hInstance, cfg, mediaMgr, mgr); err == nil {
			mw.tooltip = tip
		}
		mw.onToggleFlyout = func(anchorX, anchorY int32, monH uintptr) {
			if app.flyout != nil {
				app.flyout.Hide()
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
	fs := isFullscreenActive()
	if a.widget != nil {
		if fs != a.widget.hiddenFS {
			a.widget.sync(false)
		} else {
			a.widget.EnsureAboveTaskbar()
		}
	}
	if a.mediaWidget != nil {
		if fs != a.mediaWidget.hiddenFS {
			a.mediaWidget.sync(false)
		} else {
			a.mediaWidget.EnsureAboveTaskbar()
		}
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
	a.unhookForegroundEvents()
	releaseAllRetainedToasts()
	a.removeTrayIcon()
	procPostQuitMessage.Call(0)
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
}

func (a *App) scheduleMemoryTrim() {
	if a.hwnd != 0 {
		procSetTimer.Call(a.hwnd, timerMemoryTrim, 2500, 0)
	}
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
	if a.cfg.Get().GameModeSilence && isNotificationSuppressedByGameMode() {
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
	if a.cfg.Get().GameModeSilence && isNotificationSuppressedByGameMode() {
		return
	}
	a.alertMu.Lock()
	lows := a.deferredLow
	fulls := a.deferredFull
	a.deferredLow = nil
	a.deferredFull = nil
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
	if a.cfg.Get().GameModeSilence && isNotificationSuppressedByGameMode() {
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

	appendItem := func(flags uintptr, id uintptr, text string) {
		if text == "" {
			procAppendMenuW.Call(menu, flags, id, 0)
			return
		}
		ptr, _ := syscall.UTF16PtrFromString(text)
		procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(ptr)))
	}

	c := a.cfg.Get()
	widgetFlag := uintptr(mfString | mfUnchecked)
	if c.TaskbarWidget {
		widgetFlag = mfString | mfChecked
	}
	compactFlag := uintptr(mfString | mfUnchecked)
	if c.TaskbarCompact {
		compactFlag = mfString | mfChecked
	}
	autoFlag := uintptr(mfString | mfUnchecked)
	if autostart.IsEnabled() {
		autoFlag = mfString | mfChecked
	}
	alertFlag := uintptr(mfString | mfUnchecked)
	if c.LowBatteryAlert {
		alertFlag = mfString | mfChecked
	}
	fullFlag := uintptr(mfString | mfUnchecked)
	if c.FullChargeAlert {
		fullFlag = mfString | mfChecked
	}
	tr := i18n.T()
	autoHideOffFlag := uintptr(mfString | mfUnchecked)
	autoHideLabel := tr.MenuAutoHideDef
	if c.AutoHideOfflineMin > 0 {
		autoHideOffFlag = mfString | mfChecked
		autoHideLabel = fmt.Sprintf(tr.MenuAutoHideFmt, c.AutoHideOfflineMin)
	}

	appendItem(mfString, cmdOpen, tr.MenuOpenPanel)
	appendItem(mfString, cmdRefresh, tr.MenuRefreshNow)
	appendItem(mfSeparator, 0, "")
	appendItem(widgetFlag, cmdTaskbarWidget, tr.MenuShowBar)
	appendItem(compactFlag, cmdTaskbarCompact, tr.MenuCompactBar)
	vyltLogoFlag := uintptr(mfString | mfUnchecked)
	if !c.TaskbarHideLogo {
		vyltLogoFlag = mfString | mfChecked
	}
	appendItem(vyltLogoFlag, cmdTaskbarVyltLogo, tr.MenuVyltLogo)
	brandBadgeFlag := uintptr(mfString | mfUnchecked)
	if c.TaskbarBrandBadge {
		brandBadgeFlag = mfString | mfChecked
	}
	appendItem(brandBadgeFlag, cmdTaskbarBrandBadge, tr.MenuBrandBadge)
	appendItem(mfString, cmdResetWidgetPos, tr.MenuResetBarPos)
	mediaFlag := uintptr(mfString | mfUnchecked)
	if c.MediaWidget {
		mediaFlag = mfString | mfChecked
	}
	mediaCompactFlag := uintptr(mfString | mfUnchecked)
	if c.MediaCompact {
		mediaCompactFlag = mfString | mfChecked
	}
	appendItem(mfSeparator, 0, "")
	appendItem(mediaFlag, cmdMediaWidget, tr.MenuShowMediaBar)
	appendItem(mediaCompactFlag, cmdMediaCompactT, tr.MenuMediaCompact)
	appendItem(mfString, cmdResetMediaPosT, tr.MenuResetMediaPos)
	lockFlag := uintptr(mfString | mfUnchecked)
	if c.TaskbarLocked {
		lockFlag = mfString | mfChecked
	}
	appendItem(lockFlag, cmdLockBarPos, tr.MenuLockBarPos)
	appendItem(mfString, cmdWinTaskbarCfg, tr.MenuWinTrayCfg)
	appendItem(mfSeparator, 0, "")
	appendItem(autoFlag, cmdAutostart, tr.StartWithWindows)
	appendItem(alertFlag, cmdAlerts, fmt.Sprintf(tr.MenuLowAlertFmt, c.LowBatteryPercent))
	appendItem(fullFlag, cmdFullAlert, tr.MenuFullAlert)
	appendItem(autoHideOffFlag, cmdAutoHideOff, autoHideLabel)
	if hidden := a.cfg.HiddenCount(); hidden > 0 {
		appendItem(mfString, cmdUnhideAll, fmt.Sprintf(tr.RestoreCount, hidden))
	}
	appendItem(mfString, cmdConfig, tr.MenuSettings)
	appendItem(mfSeparator, 0, "")
	appendItem(mfString, cmdExit, tr.Quit)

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
		}
	case cmdTaskbarVyltLogo:
		_ = a.cfg.SetTaskbarHideLogo(!a.cfg.Get().TaskbarHideLogo)
		if a.widget != nil {
			a.widget.RefreshUI()
		}
		a.flyout.RefreshUI()
	case cmdTaskbarBrandBadge:
		_ = a.cfg.SetTaskbarBrandBadge(!a.cfg.Get().TaskbarBrandBadge)
		if a.widget != nil {
			a.widget.RefreshUI()
		}
		a.flyout.RefreshUI()
	case cmdResetWidgetPos:
		if a.widget != nil {
			a.widget.ResetPosition()
		}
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
	case cmdResetMediaPosT:
		if a.mediaWidget != nil {
			a.mediaWidget.ResetPosition()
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
		a.trayAdded = false
		a.addTrayIcon()
		a.updateTrayFromSnapshot()
		if a.widget != nil {
			a.widget.HandleTaskbarCreated()
		}
		if a.mediaWidget != nil {
			a.mediaWidget.HandleTaskbarCreated()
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
	case wmDisplayChange, wmDpiChanged:
		// Resolution, DPI scale, or monitor topology changed: dismiss popups and resync taskbar widgets cleanly
		if a.flyout != nil {
			a.flyout.Hide()
		}
		if a.mediaFlyout != nil {
			a.mediaFlyout.Hide()
		}
		if a.widget != nil {
			a.widget.SyncAndShow()
		}
		if a.mediaWidget != nil {
			a.mediaWidget.SyncAndShow()
		}
		return 0
	case wmSettingChange, wmDwmColorChanged:
		// Windows Light/Dark theme or Accent Color switch broadcast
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
		return 0
	case wmPowerBroadcast:
		// Trigger burst re-poll after Windows wakes from sleep / hibernation
		if wParam == pbtApmResumeAutomatic || wParam == pbtApmResumeSuspend {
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
		a.unhookForegroundEvents()
		releaseAllRetainedToasts()
		a.removeTrayIcon()
		procPostQuitMessage.Call(0)
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
