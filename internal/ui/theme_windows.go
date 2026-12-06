//go:build windows

package ui

import (
	"syscall"
	"unsafe"
)

var (
	modAdvapi32          = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW    = modAdvapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueExW = modAdvapi32.NewProc("RegQueryValueExW")
	procRegCloseKey      = modAdvapi32.NewProc("RegCloseKey")
)

const (
	hkeyCurrentUser = uintptr(0x80000001)
	keyReadReg      = 0x20019
	personalizeKey  = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
)

func readPersonalizeDWORD(valueName string, defaultVal uint32) uint32 {
	subKey, _ := syscall.UTF16PtrFromString(personalizeKey)
	valName, _ := syscall.UTF16PtrFromString(valueName)

	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)), 0, keyReadReg, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return defaultVal
	}
	defer procRegCloseKey.Call(hKey)

	var typ uint32
	var val uint32
	size := uint32(4)
	r, _, _ = procRegQueryValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(valName)),
		0,
		uintptr(unsafe.Pointer(&typ)),
		uintptr(unsafe.Pointer(&val)),
		uintptr(unsafe.Pointer(&size)),
	)
	if r != 0 {
		return defaultVal
	}
	return val
}

// isAppsLightTheme returns true if Windows Apps are set to Light theme.
func isAppsLightTheme() bool {
	return readPersonalizeDWORD("AppsUseLightTheme", 0) != 0
}

// isTaskbarLightTheme returns true if the Windows Taskbar / System UI is set to Light theme.
func isTaskbarLightTheme() bool {
	return readPersonalizeDWORD("SystemUsesLightTheme", 0) != 0
}

type uiPalette struct {
	light    bool
	bg       rgba
	hoverBg  rgba
	hairline rgba
	track    rgba
	fg       rgba
	muted    rgba
	faint    rgba
	accent   rgba
	logo1    rgba
	logo2    rgba
	dwmDark  int32
	dwmBdr   uint32 // COLORREF 0x00BBGGRR
}

func flyoutPalette(light bool) uiPalette {
	if light {
		return uiPalette{
			light:    true,
			bg:       rgb(248, 248, 250),
			hoverBg:  rgb(238, 240, 245),
			hairline: rgb(228, 230, 236),
			track:    rgb(222, 225, 232),
			fg:       rgb(24, 24, 27),
			muted:    rgb(106, 110, 122),
			faint:    rgb(148, 152, 164),
			accent:   rgb(2, 132, 199),
			logo1:    rgb(14, 165, 233),
			logo2:    rgb(2, 132, 199),
			dwmDark:  0,
			dwmBdr:   0x00E4E2DF,
		}
	}
	return uiPalette{
		light:    false,
		bg:       rgb(18, 18, 21),
		hoverBg:  rgb(25, 25, 30),
		hairline: rgb(31, 31, 37),
		track:    rgb(35, 36, 43),
		fg:       rgb(235, 236, 240),
		muted:    rgb(120, 123, 134),
		faint:    rgb(84, 87, 98),
		accent:   rgb(56, 189, 248),
		logo1:    rgb(56, 189, 248),
		logo2:    rgb(6, 182, 212),
		dwmDark:  1,
		dwmBdr:   0x002A2927,
	}
}
