//go:build windows

package autostart

import (
	"errors"
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

const StartupTaskID = "VyltStartupTask"

var (
	modCombaseAS              = syscall.NewLazyDLL("combase.dll")
	modShell32AS              = syscall.NewLazyDLL("shell32.dll")
	procASRoInitialize        = modCombaseAS.NewProc("RoInitialize")
	procASRoGetActivationFact = modCombaseAS.NewProc("RoGetActivationFactory")
	procASWindowsCreateString = modCombaseAS.NewProc("WindowsCreateString")
	procASWindowsDeleteString = modCombaseAS.NewProc("WindowsDeleteString")
	procASShellExecuteW       = modShell32AS.NewProc("ShellExecuteW")
)

const (
	asRoInitMultithreaded = 1

	startupStateDisabled         = 0
	startupStateDisabledByUser   = 1
	startupStateEnabled          = 2
	startupStateDisabledByPolicy = 3
	startupStateEnabledByPolicy  = 4

	asyncStatusStarted   = 0
	asyncStatusCompleted = 1
)

type asGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	// {EE5B60BD-A148-41A7-B26E-E8B88A1E62F8}
	iidIStartupTaskStatics = asGUID{
		Data1: 0xEE5B60BD, Data2: 0xA148, Data3: 0x41A7,
		Data4: [8]byte{0xB2, 0x6E, 0xE8, 0xB8, 0x8A, 0x1E, 0x62, 0xF8},
	}
	// {00000036-0000-0000-C000-000000000046}
	iidIAsyncInfo = asGUID{
		Data1: 0x00000036, Data2: 0x0000, Data3: 0x0000,
		Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
)

type asComObject struct {
	vtbl *[16]uintptr
}

func asComQI(obj uintptr, iid *asGUID) uintptr {
	if obj == 0 {
		return 0
	}
	var out uintptr
	vtbl := (*asComObject)(unsafe.Pointer(obj)).vtbl
	hr, _, _ := syscall.SyscallN(vtbl[0], obj, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if hr != 0 {
		return 0
	}
	return out
}

func asComRelease(obj uintptr) {
	if obj == 0 {
		return
	}
	vtbl := (*asComObject)(unsafe.Pointer(obj)).vtbl
	syscall.SyscallN(vtbl[2], obj)
}

func asCreateHString(s string) (uintptr, error) {
	u16, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var hs uintptr
	n := uint32(0)
	if len(u16) > 0 {
		n = uint32(len(u16) - 1)
	}
	hr, _, _ := procASWindowsCreateString.Call(uintptr(unsafe.Pointer(&u16[0])), uintptr(n), uintptr(unsafe.Pointer(&hs)))
	if hr != 0 {
		return 0, fmt.Errorf("WindowsCreateString hr=0x%X", hr)
	}
	return hs, nil
}

func asDeleteHString(hs uintptr) {
	if hs != 0 {
		procASWindowsDeleteString.Call(hs)
	}
}

// waitAsyncOp polls IAsyncInfo::get_Status briefly until the WinRT async operation finishes.
func waitAsyncOp(op uintptr, timeout time.Duration) error {
	info := asComQI(op, &iidIAsyncInfo)
	if info == 0 {
		return errors.New("IAsyncInfo query failed")
	}
	defer asComRelease(info)

	infoVtbl := (*asComObject)(unsafe.Pointer(info)).vtbl
	deadline := time.Now().Add(timeout)
	for {
		var status uint32
		hr, _, _ := syscall.SyscallN(infoVtbl[7], info, uintptr(unsafe.Pointer(&status))) // get_Status
		if hr != 0 {
			return fmt.Errorf("IAsyncInfo.get_Status hr=0x%X", hr)
		}
		if status == asyncStatusCompleted {
			return nil
		}
		if status != asyncStatusStarted {
			return fmt.Errorf("async operation ended with status=%d", status)
		}
		if time.Now().After(deadline) {
			return errors.New("async operation timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// getStartupTask retrieves the MSIX-declared StartupTask COM object for StartupTaskID.
func getStartupTask() (uintptr, error) {
	if err := modCombaseAS.Load(); err != nil {
		return 0, err
	}
	if procASRoGetActivationFact.Find() != nil {
		return 0, errors.New("WinRT activation unavailable")
	}
	procASRoInitialize.Call(asRoInitMultithreaded)

	clsHS, err := asCreateHString("Windows.ApplicationModel.StartupTask")
	if err != nil {
		return 0, err
	}
	defer asDeleteHString(clsHS)

	var statics uintptr
	hr, _, _ := procASRoGetActivationFact.Call(
		clsHS,
		uintptr(unsafe.Pointer(&iidIStartupTaskStatics)),
		uintptr(unsafe.Pointer(&statics)),
	)
	if hr != 0 || statics == 0 {
		return 0, fmt.Errorf("RoGetActivationFactory StartupTask hr=0x%X", hr)
	}
	defer asComRelease(statics)

	idHS, err := asCreateHString(StartupTaskID)
	if err != nil {
		return 0, err
	}
	defer asDeleteHString(idHS)

	stVtbl := (*asComObject)(unsafe.Pointer(statics)).vtbl
	var asyncOp uintptr
	// IStartupTaskStatics::GetAsync (slot 7)
	hr, _, _ = syscall.SyscallN(stVtbl[7], statics, idHS, uintptr(unsafe.Pointer(&asyncOp)))
	if hr != 0 || asyncOp == 0 {
		return 0, fmt.Errorf("StartupTask.GetAsync hr=0x%X", hr)
	}
	defer asComRelease(asyncOp)

	if err := waitAsyncOp(asyncOp, 3*time.Second); err != nil {
		return 0, err
	}

	opVtbl := (*asComObject)(unsafe.Pointer(asyncOp)).vtbl
	var task uintptr
	// IAsyncOperation<StartupTask>::GetResults (slot 8)
	hr, _, _ = syscall.SyscallN(opVtbl[8], asyncOp, uintptr(unsafe.Pointer(&task)))
	if hr != 0 || task == 0 {
		return 0, fmt.Errorf("StartupTask.GetResults hr=0x%X", hr)
	}
	return task, nil
}

func startupTaskStatus() Status {
	task, err := getStartupTask()
	if err != nil {
		return StatusDisabled
	}
	defer asComRelease(task)

	vtbl := (*asComObject)(unsafe.Pointer(task)).vtbl
	var state uint32
	// IStartupTask::get_State (slot 8)
	hr, _, _ := syscall.SyscallN(vtbl[8], task, uintptr(unsafe.Pointer(&state)))
	if hr != 0 {
		return StatusDisabled
	}
	switch state {
	case startupStateEnabled, startupStateEnabledByPolicy:
		return StatusEnabled
	case startupStateDisabledByUser:
		return StatusDisabledByUser
	case startupStateDisabledByPolicy:
		return StatusDisabledByPolicy
	default:
		return StatusDisabled
	}
}

func isStartupTaskEnabled() bool {
	return startupTaskStatus() == StatusEnabled
}

func setStartupTaskEnabled(enable bool) error {
	task, err := getStartupTask()
	if err != nil {
		return err
	}
	defer asComRelease(task)

	vtbl := (*asComObject)(unsafe.Pointer(task)).vtbl
	if !enable {
		// IStartupTask::Disable (slot 7)
		hr, _, _ := syscall.SyscallN(vtbl[7], task)
		if hr != 0 {
			return fmt.Errorf("StartupTask.Disable hr=0x%X", hr)
		}
		return nil
	}

	// Check current state first — if disabled by user/policy in Windows Settings, surface a clear error.
	var curState uint32
	if hr, _, _ := syscall.SyscallN(vtbl[8], task, uintptr(unsafe.Pointer(&curState))); hr == 0 {
		if curState == startupStateDisabledByUser {
			openWindowsStartupSettings()
			return ErrDisabledByUser
		}
		if curState == startupStateDisabledByPolicy {
			return ErrDisabledByPolicy
		}
		if curState == startupStateEnabled || curState == startupStateEnabledByPolicy {
			return nil
		}
	}

	// IStartupTask::RequestEnableAsync (slot 6)
	var asyncOp uintptr
	hr, _, _ := syscall.SyscallN(vtbl[6], task, uintptr(unsafe.Pointer(&asyncOp)))
	if hr != 0 || asyncOp == 0 {
		return fmt.Errorf("StartupTask.RequestEnableAsync hr=0x%X", hr)
	}
	defer asComRelease(asyncOp)

	if err := waitAsyncOp(asyncOp, 3*time.Second); err != nil {
		return err
	}

	opVtbl := (*asComObject)(unsafe.Pointer(asyncOp)).vtbl
	var newState uint32
	hr, _, _ = syscall.SyscallN(opVtbl[8], asyncOp, uintptr(unsafe.Pointer(&newState)))
	if hr != 0 {
		return fmt.Errorf("RequestEnableAsync.GetResults hr=0x%X", hr)
	}
	if newState == startupStateDisabledByUser {
		openWindowsStartupSettings()
		return ErrDisabledByUser
	}
	if newState == startupStateDisabledByPolicy {
		return ErrDisabledByPolicy
	}
	return nil
}

func openWindowsStartupSettings() {
	verb, _ := syscall.UTF16PtrFromString("open")
	uri, _ := syscall.UTF16PtrFromString("ms-settings:startupapps")
	procASShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(uri)), 0, 0, 1)
}
