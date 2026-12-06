//go:build windows

package ui

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"vylt/internal/autostart"
	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/i18n"
)

const (
	wmTrayCallback  = wmApp + 1
	wmAppRefreshUI  = wmApp + 2
	wmAppLowAlert   = wmApp + 3
	wmAppFullAlert  = wmApp + 4
	wmSettingChange = 0x001A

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

	mfString    = 0x00000000
	mfSeparator = 0x00000800
	mfChecked   = 0x00000008
	mfUnchecked = 0x00000000

	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020
	tpmReturnCmd   = 0x0100

	cmdOpen           = 1001
	cmdRefresh        = 1002
	cmdTaskbarWidget  = 1003
	cmdTaskbarCompact = 1004
	cmdResetWidgetPos = 1005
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

type App struct {
	hwnd             uintptr
	flyout           *Flyout
	widget           *TaskbarWidget
	mgr              *battery.Manager
	cfg              *config.Store
	currentIcon      uintptr
	trayAdded        bool
	taskbarCreatedId uint32
	pendingLowAlert  *battery.DeviceBattery
	pendingFullAlert *battery.DeviceBattery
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
	})
	if err != nil {
		return err
	}
	app.flyout = flyout

	widget, err := newTaskbarWidget(hInstance, mgr, cfg, app.flyout.Toggle, app.showContextMenu)
	if err == nil {
		app.widget = widget
	}

	app.addTrayIcon()
	defer app.removeTrayIcon()

	mgr.SetCallbacks(
		func(_ []battery.DeviceBattery) {
			procPostMessageW.Call(app.hwnd, wmAppRefreshUI, 0, 0)
		},
		func(d battery.DeviceBattery) {
			cp := d
			app.pendingLowAlert = &cp
			procPostMessageW.Call(app.hwnd, wmAppLowAlert, 0, 0)
		},
		func(d battery.DeviceBattery) {
			cp := d
			app.pendingFullAlert = &cp
			procPostMessageW.Call(app.hwnd, wmAppFullAlert, 0, 0)
		},
	)
	mgr.Start()
	defer mgr.Stop()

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

func (a *App) Quit() {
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
}

func (a *App) showLowBatteryNotification(dev battery.DeviceBattery) {
	if !a.trayAdded {
		return
	}
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.Hwnd = a.hwnd
	nid.UID = 1
	nid.UFlags = nifInfo | nifGUID
	nid.DwInfoFlags = niifWarning
	nid.GuidItem = vyltTrayGUID
	tr := i18n.T()
	copyUTF16(nid.SzInfoTitle[:], tr.NotifLowTitle)
	copyUTF16(nid.SzInfo[:], fmt.Sprintf(tr.NotifLowBody, dev.Name, dev.Level))
	ret, _, _ := procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	if ret == 0 {
		nid.UFlags = nifInfo
		procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	}
}

func (a *App) showFullChargeNotification(dev battery.DeviceBattery) {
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
	tr := i18n.T()
	copyUTF16(nid.SzInfoTitle[:], tr.NotifFullTitle)
	copyUTF16(nid.SzInfo[:], fmt.Sprintf(tr.NotifFullBody, dev.Name))
	ret, _, _ := procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	if ret == 0 {
		nid.UFlags = nifInfo
		procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	}
}

func (a *App) showContextMenu() {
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
	appendItem(mfString, cmdResetWidgetPos, tr.MenuResetBarPos)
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
		a.flyout.Show()
	case cmdRefresh:
		a.mgr.TriggerRefresh()
	case cmdTaskbarWidget:
		a.toggleTaskbarWidget()
	case cmdTaskbarCompact:
		if a.widget != nil {
			a.widget.ToggleCompact()
		}
	case cmdResetWidgetPos:
		if a.widget != nil {
			a.widget.ResetPosition()
		}
	case cmdWinTaskbarCfg:
		openConfigFile("ms-settings:taskbar")
	case cmdAutostart:
		_ = autostart.SetEnabled(!autostart.IsEnabled())
		a.flyout.RefreshUI()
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
		a.flyout.ShowSettings()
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
		return 0
	}

	switch msg {
	case wmTrayCallback:
		switch uint32(lParam & 0xFFFF) {
		case wmLButtonUp:
			a.flyout.Toggle()
		case wmRButtonUp:
			a.flyout.Hide()
			a.showContextMenu()
		}
		return 0
	case wmAppRefreshUI:
		a.updateTrayFromSnapshot()
		return 0
	case wmAppLowAlert:
		if a.pendingLowAlert != nil {
			a.showLowBatteryNotification(*a.pendingLowAlert)
			a.pendingLowAlert = nil
		}
		return 0
	case wmAppFullAlert:
		if a.pendingFullAlert != nil {
			a.showFullChargeNotification(*a.pendingFullAlert)
			a.pendingFullAlert = nil
		}
		return 0
	case wmSettingChange:
		// Windows Light/Dark theme switch broadcast
		if a.flyout != nil {
			a.flyout.RefreshTheme()
		}
		if a.widget != nil {
			a.widget.RefreshTheme()
		}
		return 0
	case wmDeviceChange:
		if wParam == dbtDevnodesChanged {
			procSetTimer.Call(hwnd, timerDeviceChangeDebounce, 1500, 0)
		}
		return 0
	case wmTimer:
		switch wParam {
		case timerDeviceChangeDebounce:
			procKillTimer.Call(hwnd, timerDeviceChangeDebounce)
			a.mgr.TriggerRefresh()
		case timerTrayRetry:
			a.addTrayIcon()
			if a.trayAdded {
				a.updateTrayFromSnapshot()
			}
		}
		return 0
	case wmDestroy:
		a.removeTrayIcon()
		procPostQuitMessage.Call(0)
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
