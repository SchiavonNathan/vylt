//go:build windows

package ui

import (
	"strings"
	"syscall"
	"unsafe"

	"vylt/internal/i18n"
)

var (
	procDestroyWindow     = modUser32.NewProc("DestroyWindow")
	procGetWindowTextW    = modUser32.NewProc("GetWindowTextW")
	procSetFocus          = modUser32.NewProc("SetFocus")
	procSendMessageW      = modUser32.NewProc("SendMessageW")
	procEnableWindow      = modUser32.NewProc("EnableWindow")
	procGetSystemMetrics  = modUser32.NewProc("GetSystemMetrics")
	procCreateSolidBrush  = modGdi32.NewProc("CreateSolidBrush")
)

const (
	wsChild       = 0x40000000
	wsVisible     = 0x10000000
	wsBorder      = 0x00800000
	wsTabstop     = 0x00010000
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	esAutoHScroll = 0x0080
	bsDefPushBtn  = 0x0001
	bsPushBtn     = 0x0000

	wmSetFont  = 0x0030
	wmCommand  = 0x0111
	wmClose    = 0x0010
	emSetSel   = 0x00B1

	smCxScreen = 0
	smCyScreen = 1

	idRenameEdit   = 201
	idRenameOK     = 1
	idRenameCancel = 2
)

type renameDialogState struct {
	hwnd     uintptr
	editHwnd uintptr
	done     bool
	accepted bool
	result   string
}

var activeRenameDlg *renameDialogState

// showRenameDialog opens a clean, lightweight native Windows input dialog to rename a device.
func showRenameDialog(hInstance uintptr, currentName string) (string, bool) {
	st := &renameDialogState{}
	activeRenameDlg = st
	defer func() { activeRenameDlg = nil }()

	cls, _ := syscall.UTF16PtrFromString("VyltRenameDlg")
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	bgBrush, _, _ := procCreateSolidBrush.Call(0x00F6F6F6)
	defer procDeleteObject.Call(bgBrush)

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(renameDlgWndProc),
		HInstance:     hInstance,
		HCursor:       cursor,
		HbrBackground: bgBrush,
		LpszClassName: cls,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	scrW, _, _ := procGetSystemMetrics.Call(smCxScreen)
	scrH, _, _ := procGetSystemMetrics.Call(smCyScreen)
	dlgW := int32(340)
	dlgH := int32(148)
	x := (int32(scrW) - dlgW) / 2
	y := (int32(scrH) - dlgH) / 2

	tr := i18n.T()
	title, _ := syscall.UTF16PtrFromString(tr.RenameTitle)
	hwnd, _, _ := procCreateWindowExW.Call(
		wsExTopmost,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(title)),
		wsCaption|wsSysMenu|wsVisible,
		uintptr(x), uintptr(y), uintptr(dlgW), uintptr(dlgH),
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return "", false
	}
	st.hwnd = hwnd

	face, _ := syscall.UTF16PtrFromString("Segoe UI")
	hFont, _, _ := procCreateFontW.Call(uintptr(^uintptr(14)+1), 0, 0, 0, fwRegular, 0, 0, 0, 0, 0, 0, cleartypeQuality, 0, uintptr(unsafe.Pointer(face)))
	defer procDeleteObject.Call(hFont)

	editCls, _ := syscall.UTF16PtrFromString("EDIT")
	initTxt, _ := syscall.UTF16PtrFromString(currentName)
	editHwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(editCls)),
		uintptr(unsafe.Pointer(initTxt)),
		wsChild|wsVisible|wsBorder|wsTabstop|esAutoHScroll,
		16, 18, 292, 28,
		hwnd, idRenameEdit, hInstance, 0,
	)
	st.editHwnd = editHwnd
	procSendMessageW.Call(editHwnd, wmSetFont, hFont, 1)
	procSendMessageW.Call(editHwnd, emSetSel, 0, ^uintptr(0))

	btnCls, _ := syscall.UTF16PtrFromString("BUTTON")
	okTxt, _ := syscall.UTF16PtrFromString(tr.Save)
	okHwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(btnCls)),
		uintptr(unsafe.Pointer(okTxt)),
		wsChild|wsVisible|wsTabstop|bsDefPushBtn,
		136, 64, 82, 28,
		hwnd, idRenameOK, hInstance, 0,
	)
	procSendMessageW.Call(okHwnd, wmSetFont, hFont, 1)

	cancelTxt, _ := syscall.UTF16PtrFromString(tr.Cancel)
	cancelHwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(btnCls)),
		uintptr(unsafe.Pointer(cancelTxt)),
		wsChild|wsVisible|wsTabstop|bsPushBtn,
		226, 64, 82, 28,
		hwnd, idRenameCancel, hInstance, 0,
	)
	procSendMessageW.Call(cancelHwnd, wmSetFont, hFont, 1)

	procSetForegroundWindow.Call(hwnd)
	procSetFocus.Call(editHwnd)

	var m msgStruct
	for !st.done {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		// Handle Enter / Escape keys inside modal loop
		if m.Message == 0x0100 { // WM_KEYDOWN
			if m.WParam == 0x0D { // VK_RETURN
				procSendMessageW.Call(hwnd, wmCommand, idRenameOK, 0)
				continue
			}
			if m.WParam == 0x1B { // VK_ESCAPE
				procSendMessageW.Call(hwnd, wmCommand, idRenameCancel, 0)
				continue
			}
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}

	return st.result, st.accepted
}

func renameDlgWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	st := activeRenameDlg
	if st == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}
	switch msg {
	case wmCommand:
		id := wParam & 0xFFFF
		if id == idRenameOK {
			var buf [128]uint16
			procGetWindowTextW.Call(st.editHwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			st.result = strings.TrimSpace(syscall.UTF16ToString(buf[:]))
			st.accepted = true
			st.done = true
			procDestroyWindow.Call(hwnd)
			return 0
		}
		if id == idRenameCancel {
			st.done = true
			procDestroyWindow.Call(hwnd)
			return 0
		}
	case wmClose:
		st.done = true
		procDestroyWindow.Call(hwnd)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
