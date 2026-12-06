//go:build windows

package ui

import (
	"math"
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
	dwmKey          = `Software\Microsoft\Windows\DWM`
)

func readRegistryDWORD(subKeyPath, valueName string, defaultVal uint32) uint32 {
	subKey, _ := syscall.UTF16PtrFromString(subKeyPath)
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
	return readRegistryDWORD(personalizeKey, "AppsUseLightTheme", 0) != 0
}

// isTaskbarLightTheme returns true if the Windows Taskbar / System UI is set to Light theme.
func isTaskbarLightTheme() bool {
	return readRegistryDWORD(personalizeKey, "SystemUsesLightTheme", 0) != 0
}

// readWindowsAccentColor reads the user's real Windows Accent Color from HKCU\Software\Microsoft\Windows\DWM\AccentColor.
// Windows stores AccentColor as ABGR (0xAABBGGRR). Falls back to Windows 11 default blue (#0078D4).
func readWindowsAccentColor() rgba {
	raw := readRegistryDWORD(dwmKey, "AccentColor", 0xFFD47800)
	r := uint8(raw & 0xFF)
	g := uint8((raw >> 8) & 0xFF)
	b := uint8((raw >> 16) & 0xFF)
	if r == 0 && g == 0 && b == 0 {
		return rgb(0, 120, 212)
	}
	return rgb(r, g, b)
}

func blendRGB(a, b rgba, t float64) rgba {
	return rgb(
		uint8(math.Round(float64(a.R)*(1-t)+float64(b.R)*t)),
		uint8(math.Round(float64(a.G)*(1-t)+float64(b.G)*t)),
		uint8(math.Round(float64(a.B)*(1-t)+float64(b.B)*t)),
	)
}

func relativeLuminance(c rgba) float64 {
	lin := func(u uint8) float64 {
		v := float64(u) / 255.0
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// tuneAccentForTheme produces a WinUI 3–style legible accent variant for Dark or Light surfaces
// and picks an accessible foreground color (dark or white) for knobs/text placed on top of the accent.
func tuneAccentForTheme(base rgba, light bool) (accent rgba, onAccent rgba) {
	lum := relativeLuminance(base)
	if light {
		// On light surfaces, darken very bright accents so they stay crisp & accessible
		accent = base
		if lum > 0.35 {
			accent = blendRGB(base, rgb(0, 0, 0), 0.28)
		}
	} else {
		// On dark surfaces, lift dark accents (WinUI 3 SystemAccentColorLight2 style)
		accent = base
		if lum < 0.35 {
			accent = blendRGB(base, rgb(255, 255, 255), 0.38)
		}
	}
	if relativeLuminance(accent) > 0.42 {
		onAccent = rgb(16, 16, 16)
	} else {
		onAccent = rgb(255, 255, 255)
	}
	return accent, onAccent
}

type uiPalette struct {
	light        bool
	acrylic      bool
	bg           rgba
	footerBg     rgba
	hoverBg      rgba
	subtleBtnBg  rgba
	dangerBg     rgba
	hairline     rgba
	track        rgba
	neutralBar   rgba
	sleepBar     rgba
	fg           rgba
	muted        rgba
	faint        rgba
	accent       rgba
	onAccent     rgba
	success      rgba
	caution      rgba
	critical     rgba
	switchBorder rgba
	dwmDark      int32
}

// flyoutPalette builds an authentic Windows 11 Fluent palette:
// pure neutral grays (no blue-slate AI cast), user's real Windows Accent Color,
// WinUI 3 semantic status colors, and translucent layers when Acrylic is active.
func flyoutPalette(light bool, acrylic bool) uiPalette {
	winAccent := readWindowsAccentColor()
	accent, onAccent := tuneAccentForTheme(winAccent, light)

	if light {
		bg := rgb(243, 243, 243)
		footerBg := rgb(235, 235, 235)
		hoverBg := rgbaCol(0, 0, 0, 11)
		subtleBtnBg := rgbaCol(0, 0, 0, 8)
		hairline := rgbaCol(0, 0, 0, 18)
		track := rgbaCol(0, 0, 0, 22)
		if acrylic {
			bg = rgbaCol(243, 243, 243, 24) // subtle light veil over live Windows 11 Acrylic
			footerBg = rgbaCol(0, 0, 0, 12)
		}
		return uiPalette{
			light:        true,
			acrylic:      acrylic,
			bg:           bg,
			footerBg:     footerBg,
			hoverBg:      hoverBg,
			subtleBtnBg:  subtleBtnBg,
			dangerBg:     rgbaCol(196, 43, 28, 22),
			hairline:     hairline,
			track:        track,
			neutralBar:   rgbaCol(0, 0, 0, 148),
			sleepBar:     rgbaCol(0, 0, 0, 62),
			fg:           rgb(24, 24, 24),
			muted:        rgb(96, 96, 96),
			faint:        rgb(132, 132, 132),
			accent:       accent,
			onAccent:     onAccent,
			success:      rgb(15, 123, 15),   // WinUI 3 SystemFillColorSuccess
			caution:      rgb(157, 93, 0),    // WinUI 3 SystemFillColorCaution
			critical:     rgb(196, 43, 28),   // WinUI 3 SystemFillColorCritical
			switchBorder: rgbaCol(0, 0, 0, 140),
			dwmDark:      0,
		}
	}

	bg := rgb(32, 32, 32)
	footerBg := rgb(24, 24, 24)
	hoverBg := rgbaCol(255, 255, 255, 15)
	subtleBtnBg := rgbaCol(255, 255, 255, 11)
	hairline := rgbaCol(255, 255, 255, 18)
	track := rgbaCol(255, 255, 255, 24)
	if acrylic {
		bg = rgbaCol(0, 0, 0, 0) // pure live Windows 11 dark Acrylic backdrop
		footerBg = rgbaCol(0, 0, 0, 62)
	}
	return uiPalette{
		light:        false,
		acrylic:      acrylic,
		bg:           bg,
		footerBg:     footerBg,
		hoverBg:      hoverBg,
		subtleBtnBg:  subtleBtnBg,
		dangerBg:     rgbaCol(242, 108, 108, 30),
		hairline:     hairline,
		track:        track,
		neutralBar:   rgbaCol(255, 255, 255, 186),
		sleepBar:     rgbaCol(255, 255, 255, 72),
		fg:           rgb(245, 245, 245),
		muted:        rgb(166, 166, 166),
		faint:        rgb(122, 122, 122),
		accent:       accent,
		onAccent:     onAccent,
		success:      rgb(108, 203, 95),  // WinUI 3 SystemFillColorSuccess (dark)
		caution:      rgb(245, 194, 66),  // Refined warm amber (dark)
		critical:     rgb(242, 108, 108), // Refined coral critical (dark)
		switchBorder: rgbaCol(255, 255, 255, 145),
		dwmDark:      1,
	}
}
