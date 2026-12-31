//go:build windows

package ui

import (
	"math"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/config"
)

const (
	// Effective resolved rendering styles for taskbar overlay widgets.
	taskbarStyleStandard    = "standard"    // Stock opaque/native taskbar: borderless, no idle fill
	taskbarStyleTransparent = "transparent" // Transparent taskbar: borderless + Porter-Duff contrast drop-shadow/halo
	taskbarStyleGlass       = "glass"       // Floating frosted/smoked glass pill island

	// Win32 GetWindowCompositionAttribute constants
	wcaAccentPolicy                 = 19
	accentEnableGradient            = 1
	accentEnableTransparentGradient = 2
	accentEnableBlurBehind          = 3
	accentEnableAcrylicBlurBehind   = 4

	// Win32 GetWindowRgnBox return values
	rgnSimple  = 2
	rgnComplex = 3

	// Win32 DWMWA_NCRENDERING_POLICY
	dwmwaNCRenderingPolicy = 2
	dwmncrpDisabled        = 1

	hkeyLocalMachine    = uintptr(0x80000002)
	windhawkStylerKey   = `SOFTWARE\Windhawk\Engine\Mods\taskbar-styler`
	transparentProbeTTL = 1500 * time.Millisecond
)

var (
	procGetWindowCompositionAttribute = modUser32.NewProc("GetWindowCompositionAttribute")
	procGetWindowRgnBox               = modUser32.NewProc("GetWindowRgnBox")
)

type accentPolicy struct {
	AccentState   uint32
	AccentFlags   uint32
	GradientColor uint32 // ABGR
	AnimationId   uint32
}

type windowCompositionAttribData struct {
	Attribute  uint32
	Data       uintptr
	SizeOfData uintptr
}

type transparentProbeEntry struct {
	transparent bool
	reason      string
	checkedAt   time.Time
}

var (
	transparentProbeMu       sync.Mutex
	transparentProbeCache    = map[uintptr]transparentProbeEntry{}
	transparentProbeOverride func(trayHwnd uintptr) (bool, string)
)

// invalidateTransparentTaskbarCache clears cached transparent-taskbar probes
// (called on WM_SETTINGCHANGE, WM_DWMCOLORIZATIONCOLORCHANGED, display changes, or Explorer restart).
func invalidateTransparentTaskbarCache() {
	transparentProbeMu.Lock()
	transparentProbeCache = map[uintptr]transparentProbeEntry{}
	transparentProbeMu.Unlock()
}

func readRegistryDWORDKey(root uintptr, subKeyPath, valueName string) (uint32, bool) {
	subKey, _ := syscall.UTF16PtrFromString(subKeyPath)
	valName, _ := syscall.UTF16PtrFromString(valueName)

	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(root, uintptr(unsafe.Pointer(subKey)), 0, keyReadReg, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 {
		return 0, false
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
		return 0, false
	}
	return val, true
}

func isAccentPolicyTransparent(state, gradientColor uint32) (bool, string) {
	alpha := uint8((gradientColor >> 24) & 0xFF)
	switch state {
	case accentEnableTransparentGradient:
		return true, "wca:transparent_gradient"
	case accentEnableBlurBehind:
		return true, "wca:blur_behind"
	case accentEnableAcrylicBlurBehind:
		// TranslucentTB Acrylic / StartAllBack translucent acrylic uses low alpha (<215) or 0
		if gradientColor == 0 || alpha < 215 {
			return true, "wca:acrylic_clear"
		}
	case accentEnableGradient:
		if alpha < 215 {
			return true, "wca:gradient_alpha"
		}
	}
	return false, ""
}

func isRegionClippedTaskbar(rgnType uintptr, rgnRc, trayRc rect) bool {
	if rgnType == rgnComplex {
		return true
	}
	if rgnType != rgnSimple {
		return false
	}
	trayW := trayRc.Right - trayRc.Left
	trayH := trayRc.Bottom - trayRc.Top
	rgnW := rgnRc.Right - rgnRc.Left
	rgnH := rgnRc.Bottom - rgnRc.Top
	if trayW <= 0 || trayH <= 0 || rgnW <= 0 || rgnH <= 0 {
		return false
	}
	// RoundedTB / floating dock regions inset the visible taskbar rect by at least 2px
	return rgnW < trayW-2 || rgnH < trayH-2 || rgnRc.Left > 2 || rgnRc.Top > 2
}

func findNamedWindowClass(className string) bool {
	ptr, err := syscall.UTF16PtrFromString(className)
	if err != nil {
		return false
	}
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(ptr)), 0)
	return hwnd != 0
}

func isWindhawkTaskbarStylerActive() bool {
	if disabled, ok := readRegistryDWORDKey(hkeyLocalMachine, windhawkStylerKey, "Disabled"); ok {
		return disabled == 0
	}
	if disabled, ok := readRegistryDWORDKey(hkeyCurrentUser, windhawkStylerKey, "Disabled"); ok {
		return disabled == 0
	}
	return false
}

// detectTransparentTaskbar probes whether trayHwnd is currently styled by a transparent or floating
// taskbar tool (TranslucentTB, RoundedTB, TaskbarX, Windhawk Taskbar Styler, StartAllBack, ExplorerPatcher).
// Results are cached briefly per taskbar HWND so redraws incur near-zero Win32 overhead.
func detectTransparentTaskbar(trayHwnd uintptr) (bool, string) {
	if transparentProbeOverride != nil {
		return transparentProbeOverride(trayHwnd)
	}

	now := time.Now()
	transparentProbeMu.Lock()
	if ent, ok := transparentProbeCache[trayHwnd]; ok && now.Sub(ent.checkedAt) < transparentProbeTTL {
		transparentProbeMu.Unlock()
		return ent.transparent, ent.reason
	}
	transparentProbeMu.Unlock()

	transparent, reason := probeTransparentTaskbarLive(trayHwnd)

	transparentProbeMu.Lock()
	if len(transparentProbeCache) > 16 {
		transparentProbeCache = map[uintptr]transparentProbeEntry{}
	}
	transparentProbeCache[trayHwnd] = transparentProbeEntry{
		transparent: transparent,
		reason:      reason,
		checkedAt:   now,
	}
	transparentProbeMu.Unlock()
	return transparent, reason
}

func probeTransparentTaskbarLive(trayHwnd uintptr) (bool, string) {
	// 1) Query live DWM composition accent policy on the taskbar HWND (TranslucentTB, StartAllBack, ExplorerPatcher)
	if trayHwnd != 0 && procGetWindowCompositionAttribute.Find() == nil {
		var policy accentPolicy
		data := windowCompositionAttribData{
			Attribute:  wcaAccentPolicy,
			Data:       uintptr(unsafe.Pointer(&policy)),
			SizeOfData: unsafe.Sizeof(policy),
		}
		if r, _, _ := procGetWindowCompositionAttribute.Call(trayHwnd, uintptr(unsafe.Pointer(&data))); r != 0 {
			if ok, why := isAccentPolicyTransparent(policy.AccentState, policy.GradientColor); ok {
				return true, why
			}
		}
	}

	// 2) Check if RoundedTB / floating dock clipped Shell_TrayWnd via SetWindowRgn
	if trayHwnd != 0 && procGetWindowRgnBox.Find() == nil {
		var rgnRc rect
		rgnType, _, _ := procGetWindowRgnBox.Call(trayHwnd, uintptr(unsafe.Pointer(&rgnRc)))
		if rgnType == rgnSimple || rgnType == rgnComplex {
			var trayRc rect
			procGetWindowRect.Call(trayHwnd, uintptr(unsafe.Pointer(&trayRc)))
			if isRegionClippedTaskbar(rgnType, rgnRc, trayRc) {
				return true, "rgn:clipped"
			}
		}
	}

	// 3) Known transparent taskbar utility windows (zero-cost FindWindowW probes)
	for _, cls := range []string{
		"TranslucentTB",
		"TranslucentTB_TaskbarAttributeWorker",
		"RoundedTB",
		"TaskbarX",
	} {
		if findNamedWindowClass(cls) {
			return true, "win:" + cls
		}
	}

	// 4) Windhawk Windows 11 Taskbar Styler mod enabled in registry
	if isWindhawkTaskbarStylerActive() {
		return true, "reg:windhawk_taskbar_styler"
	}

	return false, ""
}

// resolveTaskbarRenderStyle resolves a user preference ("auto", "transparent", "glass")
// against live transparent taskbar detection into one of:
// taskbarStyleStandard, taskbarStyleTransparent, or taskbarStyleGlass.
func resolveTaskbarRenderStyle(pref string, detectedTransparent bool) string {
	switch config.NormalizeTaskbarStyle(pref) {
	case "transparent":
		return taskbarStyleTransparent
	case "glass":
		return taskbarStyleGlass
	default: // "auto"
		if detectedTransparent {
			return taskbarStyleTransparent
		}
		return taskbarStyleStandard
	}
}

// effectiveTaskbarRenderStyle resolves the active render style for a taskbar widget slot.
func effectiveTaskbarRenderStyle(cfg *config.Store, trayHwnd uintptr) string {
	pref := "auto"
	if cfg != nil {
		pref = cfg.Get().TaskbarStyle
	}
	norm := config.NormalizeTaskbarStyle(pref)
	if norm == "transparent" {
		return taskbarStyleTransparent
	}
	if norm == "glass" {
		return taskbarStyleGlass
	}
	detected, _ := detectTransparentTaskbar(trayHwnd)
	return resolveTaskbarRenderStyle(norm, detected)
}

// drawTaskbarWidgetBackdrop clears the layered widget surface with an invisible 1/255 hit-test floor
// (eliminating white alpha haze on dark/OLED transparent taskbars) and paints the appropriate
// surface shell: drag frame while dragging, floating Glass Pill in glass mode, or hover glass pill.
func drawTaskbarWidgetBackdrop(
	c *canvas,
	style string,
	lightTaskbar bool,
	hovered bool,
	draggingVis bool,
	s float32,
	accentGlow *rgba,
	vertical bool,
) {
	if c == nil {
		return
	}
	if s <= 0 {
		s = 1.0
	}
	cw := float32(c.w)
	ch := float32(c.h)

	// 1/255 black alpha keeps full-surface hit-testing active with zero milky haze over dark/transparent taskbars.
	c.Clear(rgbaCol(0, 0, 0, 1))

	if draggingVis {
		drawTaskbarDragFrame(c, lightTaskbar, s)
		return
	}

	rad := 8 * s
	if style == taskbarStyleGlass {
		rad = 9 * s
		bg := rgbaCol(16, 19, 27, 178)
		bdr := rgbaCol(255, 255, 255, 38)
		topSheen := rgbaCol(255, 255, 255, 20)
		if hovered {
			bg = rgbaCol(22, 26, 36, 204)
			bdr = rgbaCol(255, 255, 255, 62)
			topSheen = rgbaCol(255, 255, 255, 30)
		}
		if lightTaskbar {
			bg = rgbaCol(246, 248, 252, 202)
			bdr = rgbaCol(15, 23, 42, 34)
			topSheen = rgbaCol(255, 255, 255, 110)
			if hovered {
				bg = rgbaCol(250, 252, 255, 226)
				bdr = rgbaCol(15, 23, 42, 56)
				topSheen = rgbaCol(255, 255, 255, 145)
			}
		}
		c.FillRoundedRect(0.5, 0.5, cw-1, ch-1, rad, bg)
		if accentGlow != nil {
			glowX, glowY, glowR := 22*s, ch*0.5, cw*0.65
			if vertical {
				glowX, glowY, glowR = cw*0.5, 22*s, ch*0.65
			}
			peakA := float32(0.14)
			if hovered {
				peakA = 0.22
			}
			if lightTaskbar {
				peakA *= 0.65
			}
			c.FillRoundedRectAmbientGlow(0.5, 0.5, cw-1, ch-1, rad, glowX, glowY, glowR, *accentGlow, peakA)
			bdr = rgbaCol(
				blendRGB(bdr, *accentGlow, 0.34).R,
				blendRGB(bdr, *accentGlow, 0.34).G,
				blendRGB(bdr, *accentGlow, 0.34).B,
				bdr.A,
			)
		}
		if cw > rad*2+4 {
			c.FillRect(rad, 1.0, cw-rad*2, 1.0, topSheen)
		}
		c.StrokeRoundedRect(0.5, 0.5, cw-1, ch-1, rad, 1*s, bdr)
		return
	}

	if !hovered {
		return
	}

	// Hover glass pill: slightly higher contrast on transparent taskbars so hover feedback stays unmistakable over wallpapers.
	bgHover := rgbaCol(255, 255, 255, 20)
	bdrHover := rgbaCol(255, 255, 255, 34)
	if style == taskbarStyleTransparent {
		bgHover = rgbaCol(18, 22, 30, 138)
		bdrHover = rgbaCol(255, 255, 255, 48)
	}
	if lightTaskbar {
		bgHover = rgbaCol(255, 255, 255, 165)
		bdrHover = rgbaCol(148, 163, 184, 130)
		if style == taskbarStyleTransparent {
			bgHover = rgbaCol(248, 250, 252, 198)
			bdrHover = rgbaCol(15, 23, 42, 46)
		}
	}
	c.FillRoundedRect(0.5, 0.5, cw-1, ch-1, rad, bgHover)
	if accentGlow != nil {
		glowX, glowY, glowR := 22*s, ch*0.5, cw*0.65
		if vertical {
			glowX, glowY, glowR = cw*0.5, 22*s, ch*0.65
		}
		peakA := float32(0.20)
		if lightTaskbar {
			peakA = 0.13
		}
		c.FillRoundedRectAmbientGlow(0.5, 0.5, cw-1, ch-1, rad, glowX, glowY, glowR, *accentGlow, peakA)
		bdrHover = rgbaCol(
			blendRGB(bdrHover, *accentGlow, 0.38).R,
			blendRGB(bdrHover, *accentGlow, 0.38).G,
			blendRGB(bdrHover, *accentGlow, 0.38).B,
			bdrHover.A,
		)
	}
	c.StrokeRoundedRect(0.5, 0.5, cw-1, ch-1, rad, 1*s, bdrHover)
}

// applyTaskbarContrastShadow composites a tight, Porter-Duff destination-over soft drop shadow
// (dark taskbar: dark shadow/halo; light taskbar: subtle white frosted halo) strictly underneath
// drawn foreground ink (alpha > 1). Over matching wallpapers the shadow blends invisibly; over
// bright/contrasting wallpapers or maximized windows behind a transparent taskbar it keeps every
// icon, digit, and label razor-sharp without drawing any rectangular box.
func applyTaskbarContrastShadow(c *canvas, lightTaskbar bool, s float32) {
	if c == nil || c.w <= 2 || c.h <= 2 || len(c.pixels) < c.w*c.h*4 {
		return
	}
	if s <= 0 {
		s = 1.0
	}
	w, h := c.w, c.h
	n := w * h

	// 1) Extract foreground alpha mask (excluding the 1/255 hit-test floor so empty bounds cast zero shadow)
	srcA := make([]float32, n)
	hasInk := false
	for i := 0; i < n; i++ {
		a := c.pixels[i*4+3]
		if a > 1 {
			srcA[i] = float32(a) / 255.0
			hasInk = true
		}
	}
	if !hasInk {
		return
	}

	// 2) Separable Gaussian-like blur scaled gently to DPI
	tmp := make([]float32, n)
	blur := make([]float32, n)
	wide := s > 1.25

	if wide {
		for y := 0; y < h; y++ {
			row := y * w
			for x := 0; x < w; x++ {
				var acc float32
				acc += srcA[row+x] * 0.36
				if x > 0 {
					acc += srcA[row+x-1] * 0.24
				}
				if x+1 < w {
					acc += srcA[row+x+1] * 0.24
				}
				if x > 1 {
					acc += srcA[row+x-2] * 0.08
				}
				if x+2 < w {
					acc += srcA[row+x+2] * 0.08
				}
				tmp[row+x] = acc
			}
		}
		for y := 0; y < h; y++ {
			row := y * w
			for x := 0; x < w; x++ {
				var acc float32
				acc += tmp[row+x] * 0.36
				if y > 0 {
					acc += tmp[(y-1)*w+x] * 0.24
				}
				if y+1 < h {
					acc += tmp[(y+1)*w+x] * 0.24
				}
				if y > 1 {
					acc += tmp[(y-2)*w+x] * 0.08
				}
				if y+2 < h {
					acc += tmp[(y+2)*w+x] * 0.08
				}
				blur[row+x] = acc
			}
		}
	} else {
		for y := 0; y < h; y++ {
			row := y * w
			for x := 0; x < w; x++ {
				acc := srcA[row+x] * 0.50
				if x > 0 {
					acc += srcA[row+x-1] * 0.25
				}
				if x+1 < w {
					acc += srcA[row+x+1] * 0.25
				}
				tmp[row+x] = acc
			}
		}
		for y := 0; y < h; y++ {
			row := y * w
			for x := 0; x < w; x++ {
				acc := tmp[row+x] * 0.50
				if y > 0 {
					acc += tmp[(y-1)*w+x] * 0.25
				}
				if y+1 < h {
					acc += tmp[(y+1)*w+x] * 0.25
				}
				blur[row+x] = acc
			}
		}
	}

	// 3) Composite shadow UNDER existing foreground (Porter-Duff dst-over in straight BGRA)
	var shadowRGB float32 = 0.0
	dropY := int(math.Round(float64(0.8 * s)))
	if dropY < 1 {
		dropY = 1
	}
	if lightTaskbar {
		shadowRGB = 255.0
	}

	for y := 0; y < h; y++ {
		row := y * w
		for x := 0; x < w; x++ {
			idx := row + x
			var sa float32
			if lightTaskbar {
				sa = blur[idx] * 0.72
			} else {
				sa = blur[idx] * 0.50
				if y >= dropY {
					sa += blur[(y-dropY)*w+x] * 0.42
				}
			}
			if sa <= 0.004 {
				continue
			}
			if sa > 0.72 {
				sa = 0.72
			}

			off := idx * 4
			fa := srcA[idx]
			if fa >= 0.999 {
				// Fully opaque foreground pixel hides any shadow underneath
				continue
			}
			invF := 1.0 - fa
			wS := sa * invF
			outA := fa + wS
			if outA <= 0.004 {
				continue
			}
			if fa <= 0.001 {
				shByte := uint8(shadowRGB)
				c.pixels[off] = shByte
				c.pixels[off+1] = shByte
				c.pixels[off+2] = shByte
			} else {
				invOut := 1.0 / outA
				c.pixels[off] = uint8((float32(c.pixels[off])*fa+shadowRGB*wS)*invOut + 0.5)
				c.pixels[off+1] = uint8((float32(c.pixels[off+1])*fa+shadowRGB*wS)*invOut + 0.5)
				c.pixels[off+2] = uint8((float32(c.pixels[off+2])*fa+shadowRGB*wS)*invOut + 0.5)
			}
			if outA > 1.0 {
				outA = 1.0
			}
			aByte := uint8(outA*255.0 + 0.5)
			if aByte < 1 {
				aByte = 1
			}
			c.pixels[off+3] = aByte
		}
	}
}

// finishTaskbarWidgetCanvas applies transparent-taskbar contrast shadow when in borderless
// transparent idle mode (skipped when hovered, dragging, glass pill, or stock opaque taskbar).
func finishTaskbarWidgetCanvas(c *canvas, style string, lightTaskbar, hovered, draggingVis bool, s float32) {
	if style == taskbarStyleTransparent && !hovered && !draggingVis {
		applyTaskbarContrastShadow(c, lightTaskbar, s)
	}
}
