//go:build windows

package ui

import (
	"syscall"
	"unsafe"
)

var (
	procIsWindow        = modUser32.NewProc("IsWindow")
	procGetWindow       = modUser32.NewProc("GetWindow")
	procSetWindowLongW  = modUser32.NewProc("SetWindowLongW")
	procSetWinEventHook = modUser32.NewProc("SetWinEventHook")
	procUnhookWinEvent  = modUser32.NewProc("UnhookWinEvent")
	procGetClassNameW   = modUser32.NewProc("GetClassNameW")
)

const (
	gwHwndNext     = 2
	gwHwndPrev     = 3
	gwOwner        = 4
	gwlpHwndParent = ^uintptr(7) // -8

	swpNoZOrder = 0x0004

	wmMouseActivate = 0x0021
	maNoActivate    = 3

	dwmwaTransitionsForceDisabled = 3
	dwmwaExcludedFromPeek         = 12

	eventSystemForeground  = 0x0003
	winEventOutOfContext   = 0x0000
	winEventSkipOwnProcess = 0x0002
)

func isWinHandleValid(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := procIsWindow.Call(hwnd)
	return r != 0
}

func isWinVisible(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := procIsWindowVisible.Call(hwnd)
	return r != 0
}

func getWindowOwner(hwnd uintptr) uintptr {
	if hwnd == 0 {
		return 0
	}
	owner, _, _ := procGetWindow.Call(hwnd, gwOwner)
	return owner
}

func setWindowOwner(hwnd, owner uintptr) {
	if hwnd == 0 {
		return
	}
	if procSetWindowLongPtrW.Find() == nil {
		procSetWindowLongPtrW.Call(hwnd, gwlpHwndParent, owner)
	} else {
		procSetWindowLongW.Call(hwnd, gwlpHwndParent, owner)
	}
}

// ensureTaskbarOwner binds a top-level popup widget's Win32 owner (GWLP_HWNDPARENT)
// to its target taskbar HWND (Shell_TrayWnd / Shell_SecondaryTrayWnd).
// Win32 atomically keeps owned windows above their owner in Z-order whenever
// the taskbar is clicked or raised, eliminating vanish/flicker frames.
func ensureTaskbarOwner(hwnd, trayHwnd uintptr) bool {
	if !isWinHandleValid(hwnd) || !isWinHandleValid(trayHwnd) {
		return false
	}
	if getWindowOwner(hwnd) == trayHwnd {
		return false
	}
	setWindowOwner(hwnd, trayHwnd)
	return true
}

func detachTaskbarOwner(hwnd uintptr) {
	if !isWinHandleValid(hwnd) {
		return
	}
	if getWindowOwner(hwnd) != 0 {
		setWindowOwner(hwnd, 0)
	}
}

// isWindowAbove reports whether hwnd sits strictly above refHwnd in the Win32 Z-order
// by walking upward (GW_HWNDPREV) from refHwnd.
func isWindowAbove(hwnd, refHwnd uintptr) bool {
	if hwnd == 0 || refHwnd == 0 || hwnd == refHwnd {
		return false
	}
	cur := refHwnd
	for i := 0; i < 512; i++ {
		prev, _, _ := procGetWindow.Call(cur, gwHwndPrev)
		if prev == 0 {
			return false
		}
		if prev == hwnd {
			return true
		}
		cur = prev
	}
	return false
}

func isTaskbarWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	var buf [64]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return false
	}
	cls := syscall.UTF16ToString(buf[:n])
	return cls == "Shell_TrayWnd" || cls == "Shell_SecondaryTrayWnd"
}

// applyTaskbarOverlayDWM exempts taskbar overlays from Aero Peek and DWM show/hide
// fade transitions so they stay crisp and never ghost-flicker.
func applyTaskbarOverlayDWM(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	yes := int32(1)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaExcludedFromPeek, uintptr(unsafe.Pointer(&yes)), 4)
	procDwmSetWindowAttribute.Call(hwnd, dwmwaTransitionsForceDisabled, uintptr(unsafe.Pointer(&yes)), 4)
}

// syncOverlayWindowPos applies the minimal SetWindowPos call needed for a layered taskbar
// widget. When the window is already visible, at the exact geometry, with the same owner,
// and already above trayHwnd, this is a zero-cost no-op (avoiding DWM Z-order churn).
func syncOverlayWindowPos(hwnd, trayHwnd uintptr, x, y, w, h int32, geomChanged, ownerChanged, wasVisible bool) {
	if !isWinHandleValid(hwnd) {
		return
	}
	if !wasVisible {
		procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoActivate|swpShowWindow)
		return
	}
	if geomChanged {
		procSetWindowPos.Call(hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoActivate)
		return
	}
	if ownerChanged || !isWindowAbove(hwnd, trayHwnd) {
		procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	}
}

// ensureOverlayAboveTaskbar immediately restores a visible widget above its taskbar if
// a shell focus transition ever slipped the taskbar in front of it.
func ensureOverlayAboveTaskbar(hwnd, trayHwnd uintptr) {
	if !isWinHandleValid(hwnd) || !isWinVisible(hwnd) || !isWinHandleValid(trayHwnd) {
		return
	}
	ownerChanged := ensureTaskbarOwner(hwnd, trayHwnd)
	if ownerChanged || !isWindowAbove(hwnd, trayHwnd) {
		procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	}
}
