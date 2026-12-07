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

// normalizeThemeID maps legacy and canonical theme IDs to the active catalog.
func normalizeThemeID(pref string) string {
	p := strings.ToLower(strings.TrimSpace(pref))
	return config.NormalizeThemeID(p)
}

// isGameThemeID returns true if pref names one of the thematic visual themes.
func isGameThemeID(pref string) bool {
	switch normalizeThemeID(pref) {
	case "arcade", "pixelquest", "neonmaze", "hyperdash", "voltspark", "bonfire", "starblade", "voxelcraft":
		return true
	default:
		return false
	}
}

// resolveLightTheme resolves a user theme preference ("auto", "dark", "light", or thematic ID) against the OS theme.
func resolveLightTheme(pref string, sysLight bool) bool {
	p := normalizeThemeID(pref)
	switch p {
	case "light":
		return true
	case "dark", "arcade", "pixelquest", "neonmaze", "hyperdash", "voltspark", "bonfire", "starblade", "voxelcraft":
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
		c := cfg.Get()
		// Borderless taskbar always respects the actual Windows taskbar light/dark surface
		// when a game theme is active so text contrast stays legible over Mica/Acrylic!
		if isGameThemeID(c.Theme) {
			return isTaskbarLightTheme()
		}
		return resolveLightTheme(c.Theme, isTaskbarLightTheme())
	}
	return isTaskbarLightTheme()
}

func effectiveThemePref(cfg *config.Store) string {
	if cfg == nil {
		return "auto"
	}
	p := normalizeThemeID(cfg.Get().Theme)
	if p == "" {
		return "auto"
	}
	return p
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

type barRenderStyle int

const (
	barPill barRenderStyle = iota
	barArcade     // Retro Arcade beveled HP + 6-bar Drive Gauge
	barMario      // Pixel Quest 8-bit coin/brick block bar
	barPacman     // Neon Maze energy pellet dotted bar
	barSonic      // Hyper Dash neon speed-dash segmented bar
	barPokemon    // Volt Spark classic framed HP bar
	barBonfire    // Bonfire Zen sleek ember bar
	barLightsaber // Star Blade plasma blade bar
	barMinecraft  // Voxel Craft 10-cell pixel XP bar
)

type themeCatalogEntry struct {
	ID       string
	Name     string
	Sub      string
	Bg       rgba
	ActiveBd rgba
	C1       rgba
	C2       rgba
	C3       rgba
}

// gameThemeCatalog lists all original borderless taskbar + flyout themes for Settings -> Visual.
var gameThemeCatalog = []themeCatalogEntry{
	{
		ID:       "arcade",
		Name:     "Retro Arcade",
		Sub:      "Duelo 16-bit · Onda de Energia",
		Bg:       rgb(12, 14, 27),
		ActiveBd: rgb(255, 214, 0),
		C1:       rgb(255, 214, 0),
		C2:       rgb(0, 229, 255),
		C3:       rgb(255, 42, 68),
	},
	{
		ID:       "pixelquest",
		Name:     "Pixel Quest",
		Sub:      "Bloco ? · Moeda & Cano",
		Bg:       rgb(16, 21, 40),
		ActiveBd: rgb(239, 68, 68),
		C1:       rgb(239, 68, 68),
		C2:       rgb(250, 204, 21),
		C3:       rgb(34, 197, 94),
	},
	{
		ID:       "neonmaze",
		Name:     "Neon Maze",
		Sub:      "Labirinto · Orbes & Fantasmas",
		Bg:       rgb(9, 11, 26),
		ActiveBd: rgb(250, 204, 21),
		C1:       rgb(250, 204, 21),
		C2:       rgb(56, 189, 248),
		C3:       rgb(239, 68, 68),
	},
	{
		ID:       "hyperdash",
		Name:     "Hyper Dash",
		Sub:      "Turbo Neon & Anéis",
		Bg:       rgb(11, 19, 40),
		ActiveBd: rgb(56, 189, 248),
		C1:       rgb(37, 99, 235),
		C2:       rgb(56, 189, 248),
		C3:       rgb(250, 204, 21),
	},
	{
		ID:       "voltspark",
		Name:     "Volt Spark",
		Sub:      "Raio Elétrico · Barra HP",
		Bg:       rgb(18, 20, 30),
		ActiveBd: rgb(250, 204, 21),
		C1:       rgb(250, 204, 21),
		C2:       rgb(239, 68, 68),
		C3:       rgb(74, 222, 128),
	},
	{
		ID:       "bonfire",
		Name:     "Bonfire Zen",
		Sub:      "Fogueira · Brasas & Vagalumes",
		Bg:       rgb(17, 16, 20),
		ActiveBd: rgb(234, 88, 12),
		C1:       rgb(234, 88, 12),
		C2:       rgb(251, 191, 36),
		C3:       rgb(56, 189, 248),
	},
	{
		ID:       "starblade",
		Name:     "Star Blade",
		Sub:      "Naves · Lâmina de Plasma",
		Bg:       rgb(8, 9, 13),
		ActiveBd: rgb(255, 232, 31),
		C1:       rgb(255, 232, 31),
		C2:       rgb(41, 182, 255),
		C3:       rgb(255, 32, 56),
	},
	{
		ID:       "voxelcraft",
		Name:     "Voxel Craft",
		Sub:      "Tocha, Orbes XP & Blocos",
		Bg:       rgb(19, 22, 20),
		ActiveBd: rgb(74, 222, 128),
		C1:       rgb(74, 222, 128),
		C2:       rgb(250, 204, 21),
		C3:       rgb(34, 197, 94),
	},
}

type uiPalette struct {
	id           string
	light        bool
	acrylic      bool
	thematic     bool
	bg           rgba
	windowBorder rgba
	cardBg       rgba
	cardBorder   rgba
	iconBoxBg    rgba
	chipBg       rgba
	chipFg       rgba
	heroBg       rgba
	heroGradEnd  rgba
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

	// Thematic styling & HUD customization
	barStyle        barRenderStyle
	driveFullBar    bool
	monoText        bool
	cardRadius      float32
	heroRadius      float32
	btnRadius       float32
	chipRadius      float32
	borderWidth     float32
	heroBorderWidth float32
	logoColor       rgba
	btnIconColor    rgba
	brandTitle      string
	headerBadgeBg   rgba
	headerBadgeFg   rgba
	headerBadgeFmt  string // e.g. "P1 · %d GEAR", "W1-%d", "LV.%d"
	kickerText      string
	kickerBg        rgba
	kickerFg        rgba
	barBorder       rgba
	barGradFrom     rgba
	barGradTo       rgba
	badgeCharging   string
	badgeFull       string
	badgeActive     string
	badgeStandby    string
	badgeTWS        string
}

func defaultNordicGeometry(p *uiPalette) {
	p.cardRadius = 15
	p.heroRadius = 16
	p.btnRadius = 8
	p.chipRadius = 5
	p.borderWidth = 1.0
	p.heroBorderWidth = 1.1
	p.logoColor = p.fg
	p.btnIconColor = p.muted
	p.brandTitle = "Vylt"
	p.barStyle = barPill
}

// flyoutPalette builds the Nordic Bento palette (Warm Ceramic Light & Charcoal Dark).
func flyoutPalette(light bool, acrylic bool) uiPalette {
	if light {
		accent := rgb(2, 132, 199)
		p := uiPalette{
			id:           "light",
			light:        true,
			bg:           rgb(245, 244, 240),
			cardBg:       rgb(255, 255, 255),
			cardBorder:   rgb(231, 229, 223),
			iconBoxBg:    rgb(243, 242, 238),
			chipBg:       rgb(244, 244, 245),
			chipFg:       rgb(63, 63, 70),
			heroBg:       rgb(24, 24, 27),
			heroBorder:   rgb(39, 39, 42),
			heroFg:       rgb(255, 255, 255),
			heroMuted:    rgb(161, 161, 170),
			heroTrack:    rgbaCol(255, 255, 255, 34),
			heroPillBg:   rgbaCol(255, 255, 255, 28),
			heroPillFg:   rgb(228, 228, 231),
			spark:        rgb(52, 211, 153),
			footerBg:     rgb(240, 238, 233),
			hoverBg:      rgbaCol(24, 24, 27, 11),
			subtleBtnBg:  rgb(236, 234, 228),
			dangerBg:     rgbaCol(220, 38, 38, 20),
			hairline:     rgb(229, 227, 220),
			track:        rgb(236, 234, 228),
			neutralBar:   rgb(24, 24, 27),
			sleepBar:     rgb(161, 161, 170),
			fg:           rgb(24, 24, 27),
			muted:        rgb(113, 113, 122),
			faint:        rgb(148, 148, 156),
			accent:       accent,
			onAccent:     rgb(255, 255, 255),
			success:      rgb(16, 185, 129),
			caution:      rgb(217, 119, 6),
			critical:     rgb(220, 38, 38),
			switchBorder: rgbaCol(24, 24, 27, 125),
			dwmDark:      0,
		}
		defaultNordicGeometry(&p)
		return p
	}

	accent := rgb(56, 189, 248)
	p := uiPalette{
		id:           "dark",
		bg:           rgb(19, 20, 22),
		cardBg:       rgb(27, 29, 33),
		cardBorder:   rgb(40, 43, 50),
		iconBoxBg:    rgb(36, 39, 45),
		chipBg:       rgb(37, 40, 48),
		chipFg:       rgb(203, 213, 225),
		heroBg:       rgb(33, 36, 43),
		heroBorder:   rgbaCol(255, 255, 255, 24),
		heroFg:       rgb(248, 250, 252),
		heroMuted:    rgb(148, 163, 184),
		heroTrack:    rgbaCol(255, 255, 255, 32),
		heroPillBg:   rgbaCol(255, 255, 255, 22),
		heroPillFg:   rgb(226, 232, 240),
		spark:        rgb(52, 211, 153),
		footerBg:     rgb(16, 17, 20),
		hoverBg:      rgbaCol(255, 255, 255, 14),
		subtleBtnBg:  rgb(34, 37, 43),
		dangerBg:     rgbaCol(248, 113, 113, 28),
		hairline:     rgbaCol(255, 255, 255, 20),
		track:        rgb(42, 45, 53),
		neutralBar:   rgb(228, 228, 231),
		sleepBar:     rgb(100, 116, 139),
		fg:           rgb(244, 244, 245),
		muted:        rgb(142, 147, 158),
		faint:        rgb(100, 116, 139),
		accent:       accent,
		onAccent:     rgb(15, 23, 42),
		success:      rgb(52, 211, 153),
		caution:      rgb(245, 158, 11),
		critical:     rgb(248, 113, 113),
		switchBorder: rgbaCol(255, 255, 255, 130),
		dwmDark:      1,
	}
	defaultNordicGeometry(&p)
	return p
}

// flyoutPaletteForTheme returns the resolved uiPalette for any standard or thematic ID.
func flyoutPaletteForTheme(themePref string, lightFallback bool, acrylic bool) uiPalette {
	switch normalizeThemeID(themePref) {
	case "arcade":
		return paletteArcade()
	case "pixelquest":
		return palettePixelQuest()
	case "neonmaze":
		return paletteNeonMaze()
	case "hyperdash":
		return paletteHyperDash()
	case "voltspark":
		return paletteVoltSpark()
	case "bonfire":
		return paletteBonfire()
	case "starblade":
		return paletteStarBlade()
	case "voxelcraft":
		return paletteVoxelCraft()
	case "light":
		return flyoutPalette(true, acrylic)
	case "dark":
		return flyoutPalette(false, acrylic)
	default:
		return flyoutPalette(lightFallback, acrylic)
	}
}

func paletteArcade() uiPalette {
	return uiPalette{
		id:              "arcade",
		thematic:        true,
		bg:              rgb(12, 14, 27),
		windowBorder:    rgbaCol(255, 214, 0, 145),
		cardBg:          rgb(20, 24, 44),
		cardBorder:      rgb(45, 53, 89),
		iconBoxBg:       rgb(30, 36, 64),
		chipBg:          rgb(29, 34, 61),
		chipFg:          rgb(255, 229, 127),
		heroBg:          rgb(42, 16, 34),
		heroGradEnd:     rgb(20, 23, 46),
		heroBorder:      rgb(255, 214, 0),
		heroFg:          rgb(255, 255, 255),
		heroMuted:       rgb(252, 165, 165),
		heroTrack:       rgb(38, 11, 23),
		heroPillBg:      rgbaCol(255, 214, 0, 34),
		heroPillFg:      rgb(255, 229, 127),
		spark:           rgb(255, 42, 68),
		footerBg:        rgb(9, 11, 22),
		hoverBg:         rgbaCol(255, 214, 0, 22),
		subtleBtnBg:     rgb(22, 26, 48),
		dangerBg:        rgbaCol(255, 42, 68, 36),
		hairline:        rgbaCol(255, 214, 0, 32),
		track:           rgb(11, 13, 24),
		neutralBar:      rgb(255, 214, 0),
		sleepBar:        rgb(100, 116, 139),
		fg:              rgb(248, 250, 252),
		muted:           rgb(139, 149, 184),
		faint:           rgb(108, 118, 156),
		accent:          rgb(0, 229, 255),
		onAccent:        rgb(12, 14, 27),
		success:         rgb(0, 230, 118),
		caution:         rgb(255, 214, 0),
		critical:        rgb(255, 42, 68),
		switchBorder:    rgbaCol(255, 214, 0, 130),
		dwmDark:         1,
		barStyle:        barArcade,
		driveFullBar:    true,
		cardRadius:      7,
		heroRadius:      8,
		btnRadius:       5,
		chipRadius:      3,
		borderWidth:     1.2,
		heroBorderWidth: 1.6,
		logoColor:       rgb(255, 214, 0),
		btnIconColor:    rgb(255, 214, 0),
		brandTitle:      "VYLT",
		headerBadgeBg:   rgb(255, 214, 0),
		headerBadgeFg:   rgb(12, 14, 27),
		headerBadgeFmt:  "P1 · %d GEAR",
		kickerText:      "DANGER · LOW HP",
		kickerBg:        rgb(255, 42, 68),
		kickerFg:        rgb(255, 255, 255),
		barBorder:       rgb(255, 243, 176),
		barGradFrom:     rgb(255, 42, 68),
		barGradTo:       rgb(255, 214, 0),
		badgeCharging:   "SUPER +",
		badgeFull:       "PERFECT!",
		badgeActive:     "READY",
		badgeStandby:    "STANDBY",
		badgeTWS:        "READY",
	}
}

func palettePixelQuest() uiPalette {
	return uiPalette{
		id:              "pixelquest",
		thematic:        true,
		bg:              rgb(16, 21, 40),
		windowBorder:    rgbaCol(239, 68, 68, 165),
		cardBg:          rgb(23, 30, 56),
		cardBorder:      rgb(54, 68, 114),
		iconBoxBg:       rgb(32, 42, 76),
		chipBg:          rgb(30, 39, 70),
		chipFg:          rgb(254, 240, 138),
		heroBg:          rgb(46, 20, 28),
		heroGradEnd:     rgb(24, 30, 58),
		heroBorder:      rgb(250, 204, 21),
		heroFg:          rgb(255, 255, 255),
		heroMuted:       rgb(253, 186, 116),
		heroTrack:       rgb(24, 16, 28),
		heroPillBg:      rgbaCol(250, 204, 21, 32),
		heroPillFg:      rgb(254, 240, 138),
		spark:           rgb(250, 204, 21),
		footerBg:        rgb(12, 16, 32),
		hoverBg:         rgbaCol(250, 204, 21, 20),
		subtleBtnBg:     rgb(26, 34, 62),
		dangerBg:        rgbaCol(239, 68, 68, 36),
		hairline:        rgbaCol(250, 204, 21, 36),
		track:           rgb(15, 20, 38),
		neutralBar:      rgb(250, 204, 21),
		sleepBar:        rgb(100, 116, 139),
		fg:              rgb(248, 250, 252),
		muted:           rgb(148, 163, 198),
		faint:           rgb(108, 122, 158),
		accent:          rgb(250, 204, 21), // Star/Coin Gold
		onAccent:        rgb(20, 16, 10),
		success:         rgb(34, 197, 94), // 1-UP Pipe Green
		caution:         rgb(245, 158, 11),
		critical:        rgb(239, 68, 68), // Mario Red
		switchBorder:    rgbaCol(250, 204, 21, 135),
		dwmDark:         1,
		barStyle:        barMario,
		cardRadius:      4,
		heroRadius:      4,
		btnRadius:       3,
		chipRadius:      2,
		borderWidth:     1.5,
		heroBorderWidth: 1.8,
		logoColor:       rgb(239, 68, 68),
		btnIconColor:    rgb(250, 204, 21),
		brandTitle:      "VYLT",
		headerBadgeBg:   rgb(239, 68, 68),
		headerBadgeFg:   rgb(255, 255, 255),
		headerBadgeFmt:  "WORLD 1-%d",
		kickerText:      "LOW LIFE!",
		kickerBg:        rgb(239, 68, 68),
		kickerFg:        rgb(255, 255, 255),
		barBorder:       rgb(120, 53, 15),
		badgeCharging:   "STAR +",
		badgeFull:       "1-UP!",
		badgeActive:     "PLAY",
		badgeStandby:    "PAUSE",
		badgeTWS:        "COINS",
	}
}

func paletteNeonMaze() uiPalette {
	return uiPalette{
		id:              "neonmaze",
		thematic:        true,
		bg:              rgb(9, 11, 26),
		windowBorder:    rgbaCol(37, 99, 235, 190),
		cardBg:          rgb(14, 18, 40),
		cardBorder:      rgb(37, 99, 235),
		iconBoxBg:       rgb(20, 26, 56),
		chipBg:          rgb(20, 26, 56),
		chipFg:          rgb(254, 240, 138),
		heroBg:          rgb(16, 22, 52),
		heroBorder:      rgb(250, 204, 21),
		heroFg:          rgb(255, 255, 255),
		heroMuted:       rgb(147, 197, 253),
		heroTrack:       rgb(10, 14, 34),
		heroPillBg:      rgbaCol(250, 204, 21, 30),
		heroPillFg:      rgb(254, 240, 138),
		spark:           rgb(250, 204, 21),
		footerBg:        rgb(7, 9, 20),
		hoverBg:         rgbaCol(250, 204, 21, 20),
		subtleBtnBg:     rgb(16, 21, 48),
		dangerBg:        rgbaCol(239, 68, 68, 36),
		hairline:        rgbaCol(37, 99, 235, 90),
		track:           rgb(10, 14, 34),
		neutralBar:      rgb(250, 204, 21),
		sleepBar:        rgb(100, 116, 139),
		fg:              rgb(248, 250, 252),
		muted:           rgb(138, 160, 205),
		faint:           rgb(92, 112, 158),
		accent:          rgb(56, 189, 248), // Power Pellet Cyan
		onAccent:        rgb(9, 11, 26),
		success:         rgb(52, 211, 153),
		caution:         rgb(250, 204, 21),
		critical:        rgb(239, 68, 68), // Blinky Red
		switchBorder:    rgbaCol(56, 189, 248, 140),
		dwmDark:         1,
		barStyle:        barPacman,
		monoText:        true,
		cardRadius:      6,
		heroRadius:      8,
		btnRadius:       4,
		chipRadius:      3,
		borderWidth:     1.3,
		heroBorderWidth: 1.6,
		logoColor:       rgb(250, 204, 21),
		btnIconColor:    rgb(250, 204, 21),
		brandTitle:      "VYLT",
		headerBadgeBg:   rgb(250, 204, 21),
		headerBadgeFg:   rgb(9, 11, 26),
		headerBadgeFmt:  "1UP · %d",
		kickerText:      "GHOST ALERT!",
		kickerFg:        rgb(239, 68, 68),
		barBorder:       rgb(37, 99, 235),
		badgeCharging:   "POWER!",
		badgeFull:       "BONUS!",
		badgeActive:     "DASH",
		badgeStandby:    "READY",
		badgeTWS:        "DOTS",
	}
}

func paletteHyperDash() uiPalette {
	return uiPalette{
		id:              "hyperdash",
		thematic:        true,
		bg:              rgb(11, 19, 40),
		windowBorder:    rgbaCol(56, 189, 248, 175),
		cardBg:          rgb(16, 28, 58),
		cardBorder:      rgb(37, 99, 235),
		iconBoxBg:       rgb(23, 40, 82),
		chipBg:          rgb(23, 40, 82),
		chipFg:          rgb(250, 204, 21),
		heroBg:          rgb(18, 36, 78),
		heroGradEnd:     rgb(14, 24, 52),
		heroBorder:      rgb(56, 189, 248),
		heroFg:          rgb(255, 255, 255),
		heroMuted:       rgb(147, 197, 253),
		heroTrack:       rgb(10, 18, 40),
		heroPillBg:      rgbaCol(250, 204, 21, 32),
		heroPillFg:      rgb(254, 240, 138),
		spark:           rgb(56, 189, 248),
		footerBg:        rgb(8, 14, 30),
		hoverBg:         rgbaCol(56, 189, 248, 22),
		subtleBtnBg:     rgb(18, 32, 66),
		dangerBg:        rgbaCol(244, 63, 94, 36),
		hairline:        rgbaCol(56, 189, 248, 40),
		track:           rgb(10, 18, 38),
		neutralBar:      rgb(250, 204, 21), // Golden Rings
		sleepBar:        rgb(100, 116, 139),
		fg:              rgb(248, 250, 252),
		muted:           rgb(138, 168, 214),
		faint:           rgb(96, 126, 172),
		accent:          rgb(56, 189, 248), // Spin Dash Cyan
		onAccent:        rgb(11, 19, 40),
		success:         rgb(250, 204, 21), // Super Sonic Gold
		caution:         rgb(250, 204, 21),
		critical:        rgb(244, 63, 94),
		switchBorder:    rgbaCol(56, 189, 248, 140),
		dwmDark:         1,
		barStyle:        barSonic,
		cardRadius:      10,
		heroRadius:      12,
		btnRadius:       6,
		chipRadius:      4,
		borderWidth:     1.2,
		heroBorderWidth: 1.5,
		logoColor:       rgb(56, 189, 248),
		btnIconColor:    rgb(56, 189, 248),
		brandTitle:      "VYLT",
		headerBadgeBg:   rgb(37, 99, 235),
		headerBadgeFg:   rgb(255, 255, 255),
		headerBadgeFmt:  "ZONE %d",
		kickerText:      "LOW RINGS!",
		kickerBg:        rgb(244, 63, 94),
		kickerFg:        rgb(255, 255, 255),
		barBorder:       rgb(56, 189, 248),
		badgeCharging:   "BOOST!",
		badgeFull:       "HYPER!",
		badgeActive:     "RINGS",
		badgeStandby:    "WAIT",
		badgeTWS:        "RINGS",
	}
}

func paletteVoltSpark() uiPalette {
	return uiPalette{
		id:              "voltspark",
		thematic:        true,
		bg:              rgb(18, 20, 30),
		windowBorder:    rgbaCol(250, 204, 21, 165),
		cardBg:          rgb(26, 29, 44),
		cardBorder:      rgb(56, 62, 88),
		iconBoxBg:       rgb(36, 40, 58),
		chipBg:          rgb(36, 40, 58),
		chipFg:          rgb(254, 240, 138),
		heroBg:          rgb(40, 24, 30),
		heroGradEnd:     rgb(28, 30, 46),
		heroBorder:      rgb(250, 204, 21),
		heroFg:          rgb(255, 255, 255),
		heroMuted:       rgb(253, 224, 71),
		heroTrack:       rgb(20, 22, 32),
		heroPillBg:      rgbaCol(250, 204, 21, 30),
		heroPillFg:      rgb(254, 240, 138),
		spark:           rgb(250, 204, 21),
		footerBg:        rgb(14, 16, 24),
		hoverBg:         rgbaCol(250, 204, 21, 20),
		subtleBtnBg:     rgb(30, 34, 50),
		dangerBg:        rgbaCol(239, 68, 68, 34),
		hairline:        rgbaCol(250, 204, 21, 32),
		track:           rgb(16, 18, 28),
		neutralBar:      rgb(74, 222, 128), // Classic Pokémon HP Green
		sleepBar:        rgb(100, 116, 139),
		fg:              rgb(248, 250, 252),
		muted:           rgb(152, 158, 184),
		faint:           rgb(108, 114, 140),
		accent:          rgb(250, 204, 21), // Pikachu Thunderbolt Yellow
		onAccent:        rgb(18, 20, 30),
		success:         rgb(74, 222, 128),
		caution:         rgb(250, 204, 21),
		critical:        rgb(239, 68, 68),
		switchBorder:    rgbaCol(250, 204, 21, 135),
		dwmDark:         1,
		barStyle:        barPokemon,
		cardRadius:      10,
		heroRadius:      12,
		btnRadius:       6,
		chipRadius:      5,
		borderWidth:     1.2,
		heroBorderWidth: 1.5,
		logoColor:       rgb(250, 204, 21),
		btnIconColor:    rgb(250, 204, 21),
		brandTitle:      "VYLT",
		headerBadgeBg:   rgb(239, 68, 68),
		headerBadgeFg:   rgb(255, 255, 255),
		headerBadgeFmt:  "LVL %d",
		kickerText:      "LOW HP · BEEP!",
		kickerFg:        rgb(239, 68, 68),
		barBorder:       rgb(203, 213, 225),
		badgeCharging:   "VOLT +",
		badgeFull:       "MAX HP",
		badgeActive:     "READY",
		badgeStandby:    "ZZZ",
		badgeTWS:        "TEAM",
	}
}

func paletteBonfire() uiPalette {
	return uiPalette{
		id:              "bonfire",
		thematic:        true,
		bg:              rgb(17, 16, 20),
		windowBorder:    rgbaCol(234, 88, 12, 145),
		cardBg:          rgb(25, 23, 29),
		cardBorder:      rgb(56, 48, 54),
		iconBoxBg:       rgb(35, 31, 38),
		chipBg:          rgb(35, 31, 38),
		chipFg:          rgb(253, 186, 116),
		heroBg:          rgb(34, 24, 24),
		heroGradEnd:     rgb(24, 22, 28),
		heroBorder:      rgb(234, 88, 12),
		heroFg:          rgb(250, 245, 238),
		heroMuted:       rgb(214, 180, 152),
		heroTrack:       rgb(22, 19, 24),
		heroPillBg:      rgbaCol(251, 191, 36, 26),
		heroPillFg:      rgb(253, 224, 71),
		spark:           rgb(251, 146, 60),
		footerBg:        rgb(13, 12, 16),
		hoverBg:         rgbaCol(251, 146, 60, 18),
		subtleBtnBg:     rgb(30, 27, 34),
		dangerBg:        rgbaCol(220, 38, 38, 32),
		hairline:        rgbaCol(251, 191, 36, 30),
		track:           rgb(24, 21, 27),
		neutralBar:      rgb(251, 146, 60), // Warm Bonfire Ember
		sleepBar:        rgb(113, 108, 120),
		fg:              rgb(248, 244, 238),
		muted:           rgb(156, 146, 148),
		faint:           rgb(114, 104, 108),
		accent:          rgb(56, 189, 248), // Soul / Lumafly Cyan
		onAccent:        rgb(17, 16, 20),
		success:         rgb(251, 191, 36), // Bonfire Lit Gold
		caution:         rgb(249, 115, 22),
		critical:        rgb(220, 38, 38),
		switchBorder:    rgbaCol(251, 146, 60, 130),
		dwmDark:         1,
		barStyle:        barBonfire,
		cardRadius:      10,
		heroRadius:      12,
		btnRadius:       7,
		chipRadius:      4,
		borderWidth:     1.0,
		heroBorderWidth: 1.2,
		logoColor:       rgb(251, 146, 60),
		btnIconColor:    rgb(214, 180, 152),
		brandTitle:      "Vylt",
		headerBadgeBg:   rgbaCol(234, 88, 12, 42),
		headerBadgeFg:   rgb(253, 186, 116),
		headerBadgeFmt:  "LIT · %d",
		kickerText:      "LOW EMBER",
		kickerFg:        rgb(251, 146, 60),
		barBorder:       rgb(120, 82, 54),
		badgeCharging:   "SOUL +",
		badgeFull:       "KINDLED",
		badgeActive:     "EMBER",
		badgeStandby:    "REST",
		badgeTWS:        "SOULS",
	}
}

func paletteStarBlade() uiPalette {
	// Star Blade — Deep Space Sci-Fi HUD (Space Obsidian + Star Gold + Plasma Blue + Crimson Alert)
	return uiPalette{
		id:              "starblade",
		thematic:        true,
		bg:              rgb(8, 9, 13),
		windowBorder:    rgbaCol(255, 232, 31, 165),
		cardBg:          rgb(17, 19, 26),
		cardBorder:      rgb(39, 44, 56),
		iconBoxBg:       rgb(25, 29, 40),
		chipBg:          rgb(26, 30, 41),
		chipFg:          rgb(255, 232, 31),
		heroBg:          rgb(38, 14, 21),
		heroGradEnd:     rgb(18, 19, 26),
		heroBorder:      rgb(255, 32, 56),
		heroFg:          rgb(248, 250, 252),
		heroMuted:       rgb(252, 165, 165),
		heroTrack:       rgb(12, 14, 20),
		heroPillBg:      rgbaCol(255, 32, 56, 38),
		heroPillFg:      rgb(254, 205, 211),
		spark:           rgb(255, 32, 56),
		footerBg:        rgb(6, 7, 10),
		hoverBg:         rgbaCol(255, 232, 31, 18),
		subtleBtnBg:     rgb(22, 25, 35),
		dangerBg:        rgbaCol(255, 32, 56, 36),
		hairline:        rgbaCol(255, 232, 31, 32),
		track:           rgb(12, 14, 20),
		neutralBar:      rgb(41, 182, 255), // Plasma Blue
		sleepBar:        rgb(71, 85, 105),
		fg:              rgb(248, 250, 252),
		muted:           rgb(148, 163, 184),
		faint:           rgb(100, 116, 139),
		accent:          rgb(255, 232, 31), // Star Gold
		onAccent:        rgb(8, 9, 13),
		success:         rgb(34, 255, 136), // Emerald Blade
		caution:         rgb(255, 232, 31),
		critical:        rgb(255, 32, 56), // Crimson Alert
		switchBorder:    rgbaCol(255, 232, 31, 145),
		dwmDark:         1,
		barStyle:        barLightsaber,
		monoText:        true,
		cardRadius:      5,
		heroRadius:      6,
		btnRadius:       4,
		chipRadius:      3,
		borderWidth:     1.2,
		heroBorderWidth: 1.5,
		logoColor:       rgb(255, 232, 31),
		btnIconColor:    rgb(255, 232, 31),
		brandTitle:      "VYLT",
		headerBadgeBg:   rgbaCol(255, 232, 31, 36),
		headerBadgeFg:   rgb(255, 232, 31),
		headerBadgeFmt:  "PILOT · %d",
		kickerText:      "RED ALERT · LOW",
		kickerFg:        rgb(255, 32, 56),
		barBorder:       rgb(54, 62, 78),
		badgeCharging:   "HYPER +",
		badgeFull:       "NOVA 100",
		badgeActive:     "PLASMA",
		badgeStandby:    "STASIS",
		badgeTWS:        "TWIN",
	}
}

func paletteVoxelCraft() uiPalette {
	return uiPalette{
		id:              "voxelcraft",
		thematic:        true,
		bg:              rgb(19, 22, 20),
		windowBorder:    rgb(74, 222, 128),
		cardBg:          rgb(27, 32, 29),
		cardBorder:      rgb(58, 72, 62),
		iconBoxBg:       rgb(36, 44, 39),
		chipBg:          rgb(34, 42, 37),
		chipFg:          rgb(134, 239, 172),
		heroBg:          rgb(34, 38, 30),
		heroBorder:      rgb(74, 222, 128),
		heroFg:          rgb(248, 250, 252),
		heroMuted:       rgb(163, 198, 172),
		heroTrack:       rgb(14, 18, 15),
		heroPillBg:      rgb(36, 48, 38),
		heroPillFg:      rgb(134, 239, 172),
		spark:           rgb(74, 222, 128),
		footerBg:        rgb(14, 17, 15),
		hoverBg:         rgbaCol(74, 222, 128, 22),
		subtleBtnBg:     rgb(30, 36, 32),
		dangerBg:        rgbaCol(239, 68, 68, 36),
		hairline:        rgb(52, 66, 56),
		track:           rgb(14, 18, 15),
		neutralBar:      rgb(74, 222, 128), // XP Lime
		sleepBar:        rgb(104, 118, 108),
		fg:              rgb(244, 248, 245),
		muted:           rgb(142, 164, 148),
		faint:           rgb(100, 118, 105),
		accent:          rgb(250, 204, 21), // Torch Gold
		onAccent:        rgb(19, 22, 20),
		success:         rgb(74, 222, 128), // XP Full
		caution:         rgb(250, 204, 21),
		critical:        rgb(239, 68, 68), // Redstone Alert
		switchBorder:    rgb(92, 114, 98),
		dwmDark:         1,
		barStyle:        barMinecraft,
		monoText:        true,
		cardRadius:      0,
		heroRadius:      0,
		btnRadius:       0,
		chipRadius:      0,
		borderWidth:     1.8,
		heroBorderWidth: 2.0,
		logoColor:       rgb(74, 222, 128),
		btnIconColor:    rgb(134, 239, 172),
		brandTitle:      "VYLT",
		headerBadgeBg:   rgb(34, 52, 38),
		headerBadgeFg:   rgb(74, 222, 128),
		headerBadgeFmt:  "XP LV.%d",
		kickerText:      "LOW PWR · ALERT",
		kickerFg:        rgb(239, 68, 68),
		barBorder:       rgb(66, 84, 70),
		badgeCharging:   "XP +",
		badgeFull:       "MAX XP",
		badgeActive:     "CRAFT",
		badgeStandby:    "SLEEP",
		badgeTWS:        "INV",
	}
}
