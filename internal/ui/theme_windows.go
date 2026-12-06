//go:build windows

package ui

import (
	"math"
	"strings"
	"syscall"
	"unsafe"

	"vylt/internal/config"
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

// resolveLightTheme resolves a user theme preference ("auto", "dark", "light") against the OS theme.
func resolveLightTheme(pref string, sysLight bool) bool {
	switch strings.ToLower(strings.TrimSpace(pref)) {
	case "light":
		return true
	case "dark":
		return false
	default:
		return sysLight
	}
}

func isEffectiveAppsLightTheme(cfg *config.Store) bool {
	pref := "auto"
	if cfg != nil {
		pref = cfg.Get().Theme
	}
	return resolveLightTheme(pref, isAppsLightTheme())
}

func isEffectiveTaskbarLightTheme(cfg *config.Store) bool {
	pref := "auto"
	if cfg != nil {
		pref = cfg.Get().Theme
	}
	return resolveLightTheme(pref, isTaskbarLightTheme())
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
	cardBg       rgba
	cardBorder   rgba
	iconBoxBg    rgba
	chipBg       rgba
	chipFg       rgba
	heroBg       rgba
	heroBorder   rgba
	heroFg       rgba
	heroMuted    rgba
	heroTrack    rgba
	heroPillBg   rgba
	heroPillFg   rgba
	spark        rgba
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

// flyoutPalette builds the Nordic Bento palette (Warm Ceramic Light & Charcoal Dark)
// with crisp surface elevation, high-contrast ink typography, and restrained semantic accents.
func flyoutPalette(light bool, acrylic bool) uiPalette {
	if light {
		accent := rgb(2, 132, 199) // Nordic sky blue (#0284C7)
		return uiPalette{
			light:        true,
			acrylic:      false,
			bg:           rgb(245, 244, 240), // #F5F4F0 warm ceramic
			cardBg:       rgb(255, 255, 255), // #FFFFFF crisp tile
			cardBorder:   rgb(231, 229, 223), // #E7E5DF
			iconBoxBg:    rgb(243, 242, 238), // #F3F2EE
			chipBg:       rgb(244, 244, 245), // #F4F4F5
			chipFg:       rgb(63, 63, 70),    // #3F3F46
			heroBg:       rgb(24, 24, 27),    // #18181B contrast hero
			heroBorder:   rgb(39, 39, 42),    // #27272A
			heroFg:       rgb(255, 255, 255),
			heroMuted:    rgb(161, 161, 170), // #A1A1AA
			heroTrack:    rgbaCol(255, 255, 255, 34),
			heroPillBg:   rgbaCol(255, 255, 255, 28),
			heroPillFg:   rgb(228, 228, 231),
			spark:        rgb(52, 211, 153),  // #34D399 emerald
			footerBg:     rgb(240, 238, 233),
			hoverBg:      rgbaCol(24, 24, 27, 11),
			subtleBtnBg:  rgb(236, 234, 228),
			dangerBg:     rgbaCol(220, 38, 38, 20),
			hairline:     rgb(229, 227, 220),
			track:        rgb(236, 234, 228), // #ECEAE4
			neutralBar:   rgb(24, 24, 27),
			sleepBar:     rgb(161, 161, 170),
			fg:           rgb(24, 24, 27),    // #18181B
			muted:        rgb(113, 113, 122), // #71717A
			faint:        rgb(148, 148, 156),
			accent:       accent,
			onAccent:     rgb(255, 255, 255),
			success:      rgb(16, 185, 129),  // #10B981
			caution:      rgb(217, 119, 6),   // #D97706
			critical:     rgb(220, 38, 38),   // #DC2626
			switchBorder: rgbaCol(24, 24, 27, 125),
			dwmDark:      0,
		}
	}

	accent := rgb(56, 189, 248) // #38BDF8
	return uiPalette{
		light:        false,
		acrylic:      false,
		bg:           rgb(19, 20, 22),    // #131416 warm charcoal
		cardBg:       rgb(27, 29, 33),    // #1B1D21 elevated tile
		cardBorder:   rgb(40, 43, 50),    // #282B32
		iconBoxBg:    rgb(36, 39, 45),    // #24272D
		chipBg:       rgb(37, 40, 48),    // #252830
		chipFg:       rgb(203, 213, 225), // #CBD5E1
		heroBg:       rgb(33, 36, 43),    // #21242B
		heroBorder:   rgbaCol(255, 255, 255, 24),
		heroFg:       rgb(248, 250, 252),
		heroMuted:    rgb(148, 163, 184), // #94A3B8
		heroTrack:    rgbaCol(255, 255, 255, 32),
		heroPillBg:   rgbaCol(255, 255, 255, 22),
		heroPillFg:   rgb(226, 232, 240),
		spark:        rgb(52, 211, 153),  // #34D399
		footerBg:     rgb(16, 17, 20),
		hoverBg:      rgbaCol(255, 255, 255, 14),
		subtleBtnBg:  rgb(34, 37, 43),
		dangerBg:     rgbaCol(248, 113, 113, 28),
		hairline:     rgbaCol(255, 255, 255, 20),
		track:        rgb(42, 45, 53),    // #2A2D35
		neutralBar:   rgb(228, 228, 231),
		sleepBar:     rgb(100, 116, 139),
		fg:           rgb(244, 244, 245), // #F4F4F5
		muted:        rgb(142, 147, 158), // #8E939E
		faint:        rgb(100, 116, 139),
		accent:       accent,
		onAccent:     rgb(15, 23, 42),
		success:      rgb(52, 211, 153),  // #34D399
		caution:      rgb(245, 158, 11),  // #F59E0B
		critical:     rgb(248, 113, 113), // #F87171
		switchBorder: rgbaCol(255, 255, 255, 130),
		dwmDark:      1,
	}
}
