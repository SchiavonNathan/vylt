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

// normalizeThemeID maps user theme preferences to "auto", "dark", or "light".
func normalizeThemeID(pref string) string {
	p := strings.ToLower(strings.TrimSpace(pref))
	return config.NormalizeThemeID(p)
}

// resolveLightTheme resolves a user theme preference ("auto", "dark", "light") against the OS theme.
func resolveLightTheme(pref string, sysLight bool) bool {
	switch normalizeThemeID(pref) {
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
	if cfg != nil {
		return resolveLightTheme(cfg.Get().Theme, isTaskbarLightTheme())
	}
	return isTaskbarLightTheme()
}

func effectiveThemePref(cfg *config.Store) string {
	if cfg == nil {
		return "auto"
	}
	return normalizeThemeID(cfg.Get().Theme)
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

// dimOverlayColor dims a color for standby/inactive surfaces while preserving translucency
// for alpha-blended tokens (e.g. hairline borders and translucent tracks).
func dimOverlayColor(c, bg rgba, t float64) rgba {
	if c.A < 255 {
		a := uint8(math.Round(float64(c.A) * (1 - t)))
		return rgbaCol(c.R, c.G, c.B, a)
	}
	return blendRGB(c, bg, t)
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

func tuneAccentForTheme(base rgba, light bool) (accent rgba, onAccent rgba) {
	lum := relativeLuminance(base)
	if light {
		accent = base
		if lum > 0.35 {
			accent = blendRGB(base, rgb(0, 0, 0), 0.28)
		}
	} else {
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
	id           string
	light        bool
	acrylic      bool
	bg           rgba
	cardBg       rgba
	cardBgBottom rgba
	cardBorder   rgba
	cardTopSheen rgba
	iconBoxBg    rgba
	chipBg       rgba
	chipFg       rgba
	heroBg       rgba
	heroBgBottom rgba
	heroBorder   rgba
	heroFg       rgba
	heroMuted    rgba
	heroTrack    rgba
	heroPillBg   rgba
	heroPillFg   rgba
	pillActiveBg rgba
	pillActiveFg rgba
	pillIdleBg   rgba
	pillIdleBdr  rgba
	pillIdleFg   rgba
	auroraCol1   rgba
	auroraCol2   rgba
	auroraAlpha1 float32
	auroraAlpha2 float32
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

	cardRadius      float32
	heroRadius      float32
	btnRadius       float32
	chipRadius      float32
	borderWidth     float32
	heroBorderWidth float32
	logoColor       rgba
	btnIconColor    rgba
	brandTitle      string
}

func defaultNordicGeometry(p *uiPalette) {
	p.cardRadius = 14
	p.heroRadius = 16
	p.btnRadius = 9
	p.chipRadius = 5
	p.borderWidth = 1.0
	p.heroBorderWidth = 1.0
	p.logoColor = p.fg
	p.btnIconColor = p.muted
	p.brandTitle = "Vylt"
}

// flyoutPalette builds the Translucent Ambient Dark & Alabaster Light palettes.
func flyoutPalette(light bool, acrylic bool) uiPalette {
	if light {
		accent := rgb(2, 132, 199)
		p := uiPalette{
			id:           "light",
			light:        true,
			acrylic:      acrylic,
			bg:           rgb(243, 245, 248),
			cardBg:       rgbaCol(255, 255, 255, 148),
			cardBgBottom: rgbaCol(255, 255, 255, 148),
			cardBorder:   rgbaCol(15, 23, 42, 18),
			cardTopSheen: rgbaCol(0, 0, 0, 0),
			iconBoxBg:    rgbaCol(15, 23, 42, 10),
			chipBg:       rgbaCol(15, 23, 42, 11),
			chipFg:       rgb(51, 65, 85),
			heroBg:       rgbaCol(18, 23, 32, 198),
			heroBgBottom: rgbaCol(18, 23, 32, 198),
			heroBorder:   rgbaCol(255, 255, 255, 24),
			heroFg:       rgb(248, 250, 252),
			heroMuted:    rgb(152, 162, 179),
			heroTrack:    rgbaCol(255, 255, 255, 28),
			heroPillBg:   rgbaCol(255, 255, 255, 16),
			heroPillFg:   rgb(226, 232, 240),
			pillActiveBg: rgb(15, 23, 42),
			pillActiveFg: rgb(255, 255, 255),
			pillIdleBg:   rgbaCol(15, 23, 42, 10),
			pillIdleBdr:  rgbaCol(15, 23, 42, 14),
			pillIdleFg:   rgb(71, 85, 105),
			auroraCol1:   rgb(56, 189, 248),
			auroraCol2:   rgb(52, 211, 153),
			auroraAlpha1: 0.16,
			auroraAlpha2: 0.11,
			spark:        rgb(52, 211, 153),
			footerBg:     rgb(242, 244, 247),
			hoverBg:      rgbaCol(15, 23, 42, 10),
			subtleBtnBg:  rgbaCol(15, 23, 42, 12),
			dangerBg:     rgbaCol(220, 38, 38, 18),
			hairline:     rgbaCol(15, 23, 42, 14),
			track:        rgbaCol(15, 23, 42, 22),
			neutralBar:   rgb(24, 28, 35),
			sleepBar:     rgb(148, 163, 184),
			fg:           rgb(15, 23, 42),
			muted:        rgb(100, 116, 139),
			faint:        rgb(148, 163, 184),
			accent:       accent,
			onAccent:     rgb(255, 255, 255),
			success:      rgb(16, 185, 129),
			caution:      rgb(217, 119, 6),
			critical:     rgb(220, 38, 38),
			switchBorder: rgbaCol(15, 23, 42, 110),
			dwmDark:      0,
		}
		defaultNordicGeometry(&p)
		return p
	}

	accent := rgb(56, 189, 248)
	p := uiPalette{
		id:           "dark",
		acrylic:      acrylic,
		bg:           rgb(10, 12, 16),
		cardBg:       rgbaCol(255, 255, 255, 8),
		cardBgBottom: rgbaCol(255, 255, 255, 8),
		cardBorder:   rgbaCol(255, 255, 255, 22),
		cardTopSheen: rgbaCol(0, 0, 0, 0),
		iconBoxBg:    rgbaCol(255, 255, 255, 11),
		chipBg:       rgbaCol(255, 255, 255, 12),
		chipFg:       rgb(212, 220, 232),
		heroBg:       rgbaCol(255, 255, 255, 14),
		heroBgBottom: rgbaCol(255, 255, 255, 14),
		heroBorder:   rgbaCol(255, 255, 255, 28),
		heroFg:       rgb(245, 247, 250),
		heroMuted:    rgb(154, 165, 182),
		heroTrack:    rgbaCol(255, 255, 255, 22),
		heroPillBg:   rgbaCol(255, 255, 255, 14),
		heroPillFg:   rgb(218, 226, 236),
		pillActiveBg: rgb(255, 255, 255),
		pillActiveFg: rgb(11, 14, 20),
		pillIdleBg:   rgbaCol(255, 255, 255, 11),
		pillIdleBdr:  rgbaCol(255, 255, 255, 20),
		pillIdleFg:   rgb(206, 215, 228),
		auroraCol1:   rgb(29, 82, 214),
		auroraCol2:   rgb(15, 148, 114),
		auroraAlpha1: 0.28,
		auroraAlpha2: 0.18,
		spark:        rgb(52, 211, 153),
		footerBg:     rgb(10, 12, 16),
		hoverBg:      rgbaCol(255, 255, 255, 14),
		subtleBtnBg:  rgbaCol(255, 255, 255, 13),
		dangerBg:     rgbaCol(248, 113, 113, 24),
		hairline:     rgbaCol(255, 255, 255, 15),
		track:        rgbaCol(255, 255, 255, 20),
		neutralBar:   rgb(228, 232, 238),
		sleepBar:     rgb(100, 116, 139),
		fg:           rgb(243, 245, 248),
		muted:        rgb(142, 151, 166),
		faint:        rgb(98, 108, 124),
		accent:       accent,
		onAccent:     rgb(11, 14, 20),
		success:      rgb(52, 211, 153),
		caution:      rgb(245, 158, 11),
		critical:     rgb(248, 113, 113),
		switchBorder: rgbaCol(255, 255, 255, 110),
		dwmDark:      1,
	}
	defaultNordicGeometry(&p)
	return p
}

// flyoutPaletteForTheme resolves "auto", "dark", or "light" into the Nordic Bento palette.
func flyoutPaletteForTheme(themePref string, lightFallback bool, acrylic bool) uiPalette {
	return flyoutPalette(resolveLightTheme(themePref, lightFallback), acrylic)
}
