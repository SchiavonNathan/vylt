//go:build windows

package ui

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

var procDestroyWindowTest = modUser32.NewProc("DestroyWindow")

func testDummyWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	if msg == wmMouseActivate {
		return maNoActivate
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func TestTaskbarOwnerKeepsOverlayAboveRaisedTaskbar(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hInst, _, _ := procGetModuleHandleW.Call(0)
	cls, _ := syscall.UTF16PtrFromString("VyltZOrderTestWnd")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   syscall.NewCallback(testDummyWndProc),
		HInstance:     hInst,
		LpszClassName: cls,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	offXY := int32(-2000)
	titleT, _ := syscall.UTF16PtrFromString("FakeTaskbar")
	taskbarHwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExNoActivate,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(titleT)),
		wsPopup,
		uintptr(offXY), uintptr(offXY), 200, 40,
		0, 0, hInst, 0,
	)
	if taskbarHwnd == 0 {
		t.Fatalf("CreateWindowExW taskbar failed: %v", err)
	}
	defer procDestroyWindowTest.Call(taskbarHwnd)

	titleW, _ := syscall.UTF16PtrFromString("FakeWidget")
	widgetHwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExNoActivate|wsExLayered,
		uintptr(unsafe.Pointer(cls)),
		uintptr(unsafe.Pointer(titleW)),
		wsPopup,
		uintptr(offXY), uintptr(offXY), 120, 32,
		0, 0, hInst, 0,
	)
	if widgetHwnd == 0 {
		t.Fatalf("CreateWindowExW widget failed: %v", err)
	}
	defer procDestroyWindowTest.Call(widgetHwnd)

	procSetWindowPos.Call(taskbarHwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpShowWindow)
	procSetWindowPos.Call(widgetHwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpShowWindow)

	if !isWindowAbove(widgetHwnd, taskbarHwnd) {
		t.Fatalf("expected widget to start above taskbar")
	}

	// 1. Reproduce the bug when UNOWNED: raising taskbar buries the unowned widget behind it.
	procSetWindowPos.Call(taskbarHwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	if isWindowAbove(widgetHwnd, taskbarHwnd) {
		t.Fatalf("expected unowned widget to drop behind raised taskbar (bug reproduction)")
	}

	// 2. Apply our fix: bind owner + restore Z-order.
	if !ensureTaskbarOwner(widgetHwnd, taskbarHwnd) {
		t.Fatalf("expected ensureTaskbarOwner to report owner change")
	}
	if got := getWindowOwner(widgetHwnd); got != taskbarHwnd {
		t.Fatalf("expected owner=0x%X, got 0x%X", taskbarHwnd, got)
	}
	syncOverlayWindowPos(widgetHwnd, taskbarHwnd, -2000, -2000, 120, 32, false, true, true)
	if !isWindowAbove(widgetHwnd, taskbarHwnd) {
		t.Fatalf("expected widget to be above taskbar after syncOverlayWindowPos")
	}

	// 3. Simulate clicking the taskbar repeatedly: Win32 must atomically keep owned widget above taskbar!
	for i := 0; i < 3; i++ {
		procSetWindowPos.Call(taskbarHwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
		if !isWindowAbove(widgetHwnd, taskbarHwnd) {
			t.Fatalf("iteration %d: owned widget slipped behind taskbar when taskbar was raised", i)
		}
	}

	// 4. Verify detachTaskbarOwner clears owner cleanly.
	detachTaskbarOwner(widgetHwnd)
	if got := getWindowOwner(widgetHwnd); got != 0 {
		t.Fatalf("expected detached owner=0, got 0x%X", got)
	}

	// 5. Verify ensureOverlayAboveTaskbar heals a buried widget immediately.
	procSetWindowPos.Call(taskbarHwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	if isWindowAbove(widgetHwnd, taskbarHwnd) {
		t.Fatalf("expected detached widget to slip behind raised taskbar")
	}
	ensureOverlayAboveTaskbar(widgetHwnd, taskbarHwnd)
	if !isWindowAbove(widgetHwnd, taskbarHwnd) {
		t.Fatalf("expected ensureOverlayAboveTaskbar to restore widget above taskbar")
	}
	// Cleanly detach before defer destroys taskbarHwnd first
	detachTaskbarOwner(widgetHwnd)
}

func TestWinEventCallbackCompiles(t *testing.T) {
	cb := syscall.NewCallback(winEventForegroundProc)
	if cb == 0 {
		t.Fatalf("expected non-zero WinEvent callback pointer")
	}
}
