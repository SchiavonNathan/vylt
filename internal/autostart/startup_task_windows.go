//go:build windows

package autostart

import (
	"errors"
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/wincom"
)

const StartupTaskID = "VyltStartupTask"

var (
	modCombaseAS              = syscall.NewLazyDLL("combase.dll")
	modShell32AS              = syscall.NewLazyDLL("shell32.dll")
	procASRoInitialize        = modCombaseAS.NewProc("RoInitialize")
	procASRoGetActivationFact = modCombaseAS.NewProc("RoGetActivationFactory")
	procASShellExecuteW       = modShell32AS.NewProc("ShellExecuteW")
)

const (
	asRoInitMultithreaded = 1

	startupStateDisabled         = 0
	startupStateDisabledByUser   = 1
	startupStateEnabled          = 2
	startupStateDisabledByPolicy = 3
	startupStateEnabledByPolicy  = 4
)

var (
	// {EE5B60BD-A148-41A7-B26E-E8B88A1E62F8}
	iidIStartupTaskStatics = wincom.GUID{
		Data1: 0xEE5B60BD, Data2: 0xA148, Data3: 0x41A7,
		Data4: [8]byte{0xB2, 0x6E, 0xE8, 0xB8, 0x8A, 0x1E, 0x62, 0xF8},
	}
)

// getStartupTask retrieves the MSIX-declared StartupTask COM object for StartupTaskID.
func getStartupTask() (*wincom.Object, error) {
	if err := modCombaseAS.Load(); err != nil {
		return nil, err
	}
	if procASRoGetActivationFact.Find() != nil {
		return nil, errors.New("WinRT activation unavailable")
	}
	procASRoInitialize.Call(asRoInitMultithreaded)

	clsHS, err := wincom.CreateHString("Windows.ApplicationModel.StartupTask")
	if err != nil {
		return nil, err
	}
	defer wincom.DeleteHString(clsHS)

	var statics *wincom.Object
	hr, _, _ := procASRoGetActivationFact.Call(
		clsHS,
		uintptr(unsafe.Pointer(&iidIStartupTaskStatics)),
		uintptr(unsafe.Pointer(&statics)),
	)
	if hr != 0 || statics == nil {
		return nil, fmt.Errorf("RoGetActivationFactory StartupTask hr=0x%X", hr)
	}
	defer statics.Release()

	idHS, err := wincom.CreateHString(StartupTaskID)
	if err != nil {
		return nil, err
	}
	defer wincom.DeleteHString(idHS)

	var asyncOp *wincom.Object
	// IStartupTaskStatics::GetAsync (slot 7)
	hr = statics.Call(7, idHS, uintptr(unsafe.Pointer(&asyncOp)))
	if hr != 0 || asyncOp == nil {
		return nil, fmt.Errorf("StartupTask.GetAsync hr=0x%X", hr)
	}
	defer asyncOp.Release()

	if err := wincom.WaitAsync(asyncOp.Addr(), 3*time.Second); err != nil {
		return nil, err
	}

	var task *wincom.Object
	// IAsyncOperation<StartupTask>::GetResults (slot 8)
	hr = asyncOp.Call(8, uintptr(unsafe.Pointer(&task)))
	if hr != 0 || task == nil {
		return nil, fmt.Errorf("StartupTask.GetResults hr=0x%X", hr)
	}
	return task, nil
}

func startupTaskStatus() Status {
	task, err := getStartupTask()
	if err != nil {
		return StatusDisabled
	}
	defer task.Release()

	var state uint32
	// IStartupTask::get_State (slot 8)
	if hr := task.Call(8, uintptr(unsafe.Pointer(&state))); hr != 0 {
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
	defer task.Release()

	if !enable {
		// IStartupTask::Disable (slot 7)
		if hr := task.Call(7); hr != 0 {
			return fmt.Errorf("StartupTask.Disable hr=0x%X", hr)
		}
		return nil
	}

	// Check current state first — if disabled by user/policy in Windows Settings, surface a clear error.
	var curState uint32
	if hr := task.Call(8, uintptr(unsafe.Pointer(&curState))); hr == 0 {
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
	var asyncOp *wincom.Object
	if hr := task.Call(6, uintptr(unsafe.Pointer(&asyncOp))); hr != 0 || asyncOp == nil {
		return fmt.Errorf("StartupTask.RequestEnableAsync hr=0x%X", hr)
	}
	defer asyncOp.Release()

	if err := wincom.WaitAsync(asyncOp.Addr(), 3*time.Second); err != nil {
		return err
	}

	var newState uint32
	if hr := asyncOp.Call(8, uintptr(unsafe.Pointer(&newState))); hr != 0 {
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
