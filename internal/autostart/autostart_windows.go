//go:build windows

package autostart

import (
	"errors"
	"os"
	"syscall"
	"unsafe"

	"vylt/internal/appenv"
)

// Status represents the effective Windows startup state for Vylt.
type Status int

const (
	StatusDisabled Status = iota
	StatusEnabled
	StatusDisabledByUser
	StatusDisabledByPolicy
)

var (
	// ErrDisabledByUser is returned when Windows Startup Apps / Task Manager has disabled Vylt.
	ErrDisabledByUser = errors.New("startup disabled by user in Windows settings")
	// ErrDisabledByPolicy is returned when Windows Group Policy blocks Vylt from starting automatically.
	ErrDisabledByPolicy = errors.New("startup disabled by system policy")
)

var (
	modAdvapi32          = syscall.NewLazyDLL("advapi32.dll")
	procRegCreateKeyExW  = modAdvapi32.NewProc("RegCreateKeyExW")
	procRegOpenKeyExW    = modAdvapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueExW = modAdvapi32.NewProc("RegQueryValueExW")
	procRegSetValueExW   = modAdvapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW  = modAdvapi32.NewProc("RegDeleteValueW")
	procRegCloseKey      = modAdvapi32.NewProc("RegCloseKey")
)

const (
	hkeyCurrentUser         = uintptr(0x80000001)
	keyRead                 = 0x20019
	keySetValue             = 0x0002
	regSZ                   = 1
	runKeyPath              = `Software\Microsoft\Windows\CurrentVersion\Run`
	startupApprovedRunPath  = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	valueName               = "Vylt"
	legacyValueName         = "WirelessBatteryTray"
)

// OpenWindowsStartupSettings launches the Windows Startup Apps settings page.
func OpenWindowsStartupSettings() {
	openWindowsStartupSettings()
}

// isStartupApprovedDisabled checks if the user disabled Vylt's Run entry via Task Manager / Windows Settings.
func isStartupApprovedDisabled() bool {
	subKey, _ := syscall.UTF16PtrFromString(startupApprovedRunPath)
	valName, _ := syscall.UTF16PtrFromString(valueName)

	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)), 0, keyRead, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return false
	}
	defer procRegCloseKey.Call(hKey)

	var typ uint32
	var buf [16]byte
	size := uint32(len(buf))
	r, _, _ = procRegQueryValueExW.Call(hKey, uintptr(unsafe.Pointer(valName)), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r != 0 || size == 0 {
		return false
	}
	// Windows StartupApproved binary blob: first byte 0x02 or 0x06 means enabled; 0x03/0x01/etc. means disabled by user.
	return buf[0] != 0x02 && buf[0] != 0x06
}

// CurrentStatus returns Vylt's effective startup status, including Windows user/policy blocks.
func CurrentStatus() Status {
	if appenv.IsStoreManaged() {
		return startupTaskStatus()
	}
	subKey, _ := syscall.UTF16PtrFromString(runKeyPath)
	valName, _ := syscall.UTF16PtrFromString(valueName)

	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)), 0, keyRead, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return StatusDisabled
	}
	defer procRegCloseKey.Call(hKey)

	var typ uint32
	var size uint32
	r, _, _ = procRegQueryValueExW.Call(hKey, uintptr(unsafe.Pointer(valName)), 0, uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&size)))
	if r != 0 || size == 0 {
		return StatusDisabled
	}
	if isStartupApprovedDisabled() {
		return StatusDisabledByUser
	}
	return StatusEnabled
}

func IsEnabled() bool {
	return CurrentStatus() == StatusEnabled
}

func SetEnabled(enable bool) error {
	if appenv.IsStoreManaged() {
		return setStartupTaskEnabled(enable)
	}
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	if err := SetEnabledForPath(exePath, enable); err != nil {
		return err
	}
	if enable && isStartupApprovedDisabled() {
		openWindowsStartupSettings()
		return ErrDisabledByUser
	}
	return nil
}

func SetEnabledForPath(exePath string, enable bool) error {
	subKey, _ := syscall.UTF16PtrFromString(runKeyPath)
	valName, _ := syscall.UTF16PtrFromString(valueName)

	var hKey uintptr
	var r uintptr
	if enable {
		r, _, _ = procRegCreateKeyExW.Call(
			hkeyCurrentUser,
			uintptr(unsafe.Pointer(subKey)),
			0,
			0,
			0,
			keySetValue,
			0,
			uintptr(unsafe.Pointer(&hKey)),
			0,
		)
	} else {
		r, _, _ = procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)), 0, keySetValue, uintptr(unsafe.Pointer(&hKey)))
		if r == 2 { // ERROR_FILE_NOT_FOUND
			return nil
		}
	}
	if r != 0 {
		return syscall.Errno(r)
	}
	defer procRegCloseKey.Call(hKey)

	// Clean up legacy entry name if present
	legacyPtr, _ := syscall.UTF16PtrFromString(legacyValueName)
	procRegDeleteValueW.Call(hKey, uintptr(unsafe.Pointer(legacyPtr)))

	if !enable {
		procRegDeleteValueW.Call(hKey, uintptr(unsafe.Pointer(valName)))
		return nil
	}

	cmd := `"` + exePath + `"`
	data, err := syscall.UTF16FromString(cmd)
	if err != nil {
		return err
	}
	r, _, _ = procRegSetValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(valName)),
		0,
		regSZ,
		uintptr(unsafe.Pointer(&data[0])),
		uintptr(len(data)*2),
	)
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}
