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
	light      bool
	bg         rgba
	cardBg     rgba
	cardHover  rgba
	cardBorder rgba
	iconBg     rgba
	hoverBg    rgba
	dangerBg   rgba
	hairline   rgba
	track      rgba
	fg         rgba
	muted      rgba
	faint      rgba
	accent     rgba
	logo1      rgba
	logo2      rgba
	dwmDark    int32
	dwmBdr     uint32 // COLORREF 0x00BBGGRR
}

func flyoutPalette(light bool) uiPalette {
	if light {
		return uiPalette{
			light:      true,
			bg:         rgb(245, 246, 250),
			cardBg:     rgb(255, 255, 255),
			cardHover:  rgb(248, 250, 253),
			cardBorder: rgb(228, 231, 238),
			iconBg:     rgb(240, 243, 249),
			hoverBg:    rgb(233, 236, 243),
			dangerBg:   rgbaCol(239, 68, 68, 22),
			hairline:   rgb(226, 229, 236),
			track:      rgb(224, 228, 236),
			fg:         rgb(24, 25, 30),
			muted:      rgb(100, 105, 118),
			faint:      rgb(142, 147, 160),
			accent:     rgb(2, 132, 199),
			logo1:      rgb(14, 165, 233),
			logo2:      rgb(2, 132, 199),
			dwmDark:    0,
			dwmBdr:     0x00E4E2DF,
		}
	}
	return uiPalette{
		light:      false,
		bg:         rgb(18, 19, 23),
		cardBg:     rgb(25, 26, 32),
		cardHover:  rgb(32, 34, 42),
		cardBorder: rgb(37, 39, 48),
		iconBg:     rgb(33, 35, 44),
		hoverBg:    rgb(31, 33, 41),
		dangerBg:   rgbaCol(239, 68, 68, 28),
		hairline:   rgb(34, 36, 44),
		track:      rgb(41, 43, 52),
		fg:         rgb(242, 243, 247),
		muted:      rgb(146, 150, 162),
		faint:      rgb(108, 112, 125),
		accent:     rgb(56, 189, 248),
		logo1:      rgb(56, 189, 248),
		logo2:      rgb(6, 182, 212),
		dwmDark:    1,
		dwmBdr:     0x002E2B28,
	}
}
