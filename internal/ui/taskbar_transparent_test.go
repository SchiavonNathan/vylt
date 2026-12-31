//go:build windows

package ui

import (
	"testing"

	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/hwmon"
	"vylt/internal/media"
	"vylt/internal/study"
)

func TestIsAccentPolicyTransparent(t *testing.T) {
	cases := []struct {
		name  string
		state uint32
		color uint32
		want  bool
	}{
		{"disabled_stock_win11", 0, 0, false},
		{"translucenttb_clear", accentEnableTransparentGradient, 0x00000000, true},
		{"translucenttb_blur", accentEnableBlurBehind, 0x00000000, true},
		{"translucenttb_acrylic_low_alpha", accentEnableAcrylicBlurBehind, 0x60101010, true},
		{"translucenttb_acrylic_zero_color", accentEnableAcrylicBlurBehind, 0x00000000, true},
		{"opaque_acrylic_high_alpha", accentEnableAcrylicBlurBehind, 0xF0181818, false},
		{"gradient_low_alpha", accentEnableGradient, 0x80101010, true},
		{"gradient_opaque", accentEnableGradient, 0xFF181818, false},
	}
	for _, tc := range cases {
		got, _ := isAccentPolicyTransparent(tc.state, tc.color)
		if got != tc.want {
			t.Errorf("%s: isAccentPolicyTransparent(%d, 0x%08X) = %v, want %v", tc.name, tc.state, tc.color, got, tc.want)
		}
	}
}

func TestIsRegionClippedTaskbar(t *testing.T) {
	fullTray := rect{Left: 0, Top: 1032, Right: 1920, Bottom: 1080}

	// No region (ERROR=0) -> stock unclipped taskbar
	if isRegionClippedTaskbar(0, rect{}, fullTray) {
		t.Fatal("ERROR region must not be treated as clipped")
	}
	// Full taskbar rect in simple region -> not clipped
	if isRegionClippedTaskbar(rgnSimple, rect{Left: 0, Top: 0, Right: 1920, Bottom: 48}, fullTray) {
		t.Fatal("full-size SIMPLEREGION must not be treated as clipped")
	}
	// RoundedTB Dynamic Mode splits into multiple disjoint islands (COMPLEXREGION)
	if !isRegionClippedTaskbar(rgnComplex, rect{Left: 400, Top: 2, Right: 1916, Bottom: 46}, fullTray) {
		t.Fatal("COMPLEXREGION (RoundedTB dynamic islands) must be detected as clipped")
	}
	// Floating/dock taskbar inset horizontally and vertically
	if !isRegionClippedTaskbar(rgnSimple, rect{Left: 12, Top: 4, Right: 1908, Bottom: 44}, fullTray) {
		t.Fatal("inset floating dock SIMPLEREGION must be detected as clipped")
	}
}

func TestResolveTaskbarRenderStyle(t *testing.T) {
	cases := []struct {
		pref     string
		detected bool
		want     string
	}{
		{"auto", false, taskbarStyleStandard},
		{"auto", true, taskbarStyleTransparent},
		{"", false, taskbarStyleStandard},
		{"", true, taskbarStyleTransparent},
		{"transparent", false, taskbarStyleTransparent},
		{"transparent", true, taskbarStyleTransparent},
		{"glass", false, taskbarStyleGlass},
		{"glass", true, taskbarStyleGlass},
		{"invalid", true, taskbarStyleTransparent},
	}
	for _, tc := range cases {
		if got := resolveTaskbarRenderStyle(tc.pref, tc.detected); got != tc.want {
			t.Errorf("resolveTaskbarRenderStyle(%q, %v) = %q, want %q", tc.pref, tc.detected, got, tc.want)
		}
	}

	// Verify effectiveTaskbarRenderStyle respects live detection override in Auto mode
	prevOverride := transparentProbeOverride
	defer func() {
		transparentProbeOverride = prevOverride
		invalidateTransparentTaskbarCache()
	}()
	transparentProbeOverride = func(uintptr) (bool, string) { return true, "test:translucenttb" }

	store := config.LoadFromDir(t.TempDir())
	if got := effectiveTaskbarRenderStyle(store, 0x1234); got != taskbarStyleTransparent {
		t.Fatalf("expected auto + detected transparent -> %q, got %q", taskbarStyleTransparent, got)
	}
	_ = store.SetTaskbarStyle("glass")
	if got := effectiveTaskbarRenderStyle(store, 0x1234); got != taskbarStyleGlass {
		t.Fatalf("expected glass override -> %q, got %q", taskbarStyleGlass, got)
	}
}

func TestApplyTaskbarContrastShadow(t *testing.T) {
	// 1) Empty hit-test surface (alpha=1) must cast ZERO shadow (no ghost box or border artifact)
	empty := newCanvas(0, 48, 34)
	if empty == nil {
		t.Fatal("newCanvas failed")
	}
	defer empty.Close()
	empty.Clear(rgbaCol(0, 0, 0, 1))
	applyTaskbarContrastShadow(empty, false, 1.0)
	for i := 0; i < len(empty.pixels); i += 4 {
		if empty.pixels[i+3] != 1 {
			t.Fatalf("empty hit-test pixel %d had alpha=%d, want 1", i/4, empty.pixels[i+3])
		}
	}

	// 2) Dark taskbar: opaque white glyph pixel stays pure white; pixel right below gains dark shadow
	for _, scale := range []float32{1.0, 1.5} {
		darkC := newCanvas(0, 40, 34)
		if darkC == nil {
			t.Fatal("newCanvas failed")
		}
		darkC.Clear(rgbaCol(0, 0, 0, 1))
		darkC.FillRect(16, 12, 8, 8, rgb(255, 255, 255))
		applyTaskbarContrastShadow(darkC, false, scale)

		// Center of opaque white ink must remain completely untouched
		centerOff := (16*darkC.w + 20) * 4
		if darkC.pixels[centerOff+2] != 255 || darkC.pixels[centerOff+1] != 255 || darkC.pixels[centerOff] != 255 || darkC.pixels[centerOff+3] != 255 {
			t.Fatalf("scale=%.1f: opaque foreground pixel was mutated: BGRA=(%d,%d,%d,%d)",
				scale, darkC.pixels[centerOff], darkC.pixels[centerOff+1], darkC.pixels[centerOff+2], darkC.pixels[centerOff+3])
		}

		// Pixel immediately beneath ink must receive a dark contrast shadow (RGB=0, A>20)
		shOff := (20*darkC.w + 20) * 4
		if darkC.pixels[shOff+3] < 20 || darkC.pixels[shOff+2] != 0 {
			t.Fatalf("scale=%.1f: expected dark drop shadow below ink, got BGRA=(%d,%d,%d,%d)",
				scale, darkC.pixels[shOff], darkC.pixels[shOff+1], darkC.pixels[shOff+2], darkC.pixels[shOff+3])
		}

		// Far corner must stay untouched hit-test floor (alpha=1)
		if darkC.pixels[3] != 1 {
			t.Fatalf("scale=%.1f: corner pixel leaked shadow alpha=%d", scale, darkC.pixels[3])
		}
		darkC.Close()
	}

	// 3) Light taskbar: opaque dark ink gets white frosted halo adjacent to it
	lightC := newCanvas(0, 40, 34)
	if lightC == nil {
		t.Fatal("newCanvas failed")
	}
	defer lightC.Close()
	lightC.Clear(rgbaCol(0, 0, 0, 1))
	lightC.FillRect(16, 12, 8, 8, rgb(20, 24, 30))
	applyTaskbarContrastShadow(lightC, true, 1.0)

	haloOff := (20*lightC.w + 20) * 4
	if lightC.pixels[haloOff+3] < 20 || lightC.pixels[haloOff+2] != 255 {
		t.Fatalf("expected white frosted halo around dark ink on light taskbar, got BGRA=(%d,%d,%d,%d)",
			lightC.pixels[haloOff], lightC.pixels[haloOff+1], lightC.pixels[haloOff+2], lightC.pixels[haloOff+3])
	}
}

func TestAllTaskbarWidgetsTransparentAndGlassRendering(t *testing.T) {
	cfgStore := config.LoadFromDir(t.TempDir())
	cfg := cfgStore.Get()

	devs := []battery.DeviceBattery{
		{ID: "m1", Name: "ATK A9", Type: battery.TypeMouse, Level: 84, LastKnown: 84, State: battery.StateDischarging},
		{ID: "h1", Name: "MCHOSE V9", Type: battery.TypeHeadset, Level: 100, LastKnown: 100, State: battery.StateCharging},
	}
	mediaMgr := media.NewManager()
	mediaMgr.SetDemoMode(true)
	mediaSn := mediaMgr.Snapshot()
	hwSn := hwmon.DemoSnapshot()
	studySn := study.DemoSnapshot()

	tw := &TaskbarWidget{cfg: cfgStore, scale: 1.0}
	mw := &MediaWidget{cfg: cfgStore, scale: 1.0}

	for _, style := range []string{taskbarStyleStandard, taskbarStyleTransparent, taskbarStyleGlass} {
		for _, light := range []bool{false, true} {
			// Battery widget
			bw, bh := tw.computeSizeForScale(devs, false, 1.0)
			bc := newCanvas(0, int(bw), int(bh))
			tw.renderToCanvasStyled(bc, devs, light, false, 1.0, false, false, false, false, false, style)
			checkWidgetSurfaceInvariants(t, "battery", style, bc)
			bc.Close()

			// Media widget
			mwW, mwH := mw.computeSizeForScale(false, 1.0)
			mc := newCanvas(0, int(mwW), int(mwH))
			mw.renderToCanvasStyled(mc, mediaSn, light, false, 1.0, false, "", "", false, false, style)
			checkWidgetSurfaceInvariants(t, "media", style, mc)
			mc.Close()

			// Hardware widget
			hc := newCanvas(0, 240, 34)
			renderHardwareTaskbarToCanvasStyled(hc, hwSn, cfg, light, 1.0, false, "", false, false, style)
			checkWidgetSurfaceInvariants(t, "hardware", style, hc)
			hc.Close()

			// Study widget
			sc := newCanvas(0, 148, 34)
			renderStudyTaskbarToCanvasStyled(sc, studySn, cfg, light, 1.0, false, false, false, style)
			checkWidgetSurfaceInvariants(t, "study", style, sc)
			sc.Close()
		}
	}
}

func checkWidgetSurfaceInvariants(t *testing.T, name, style string, c *canvas) {
	t.Helper()
	// Sample a corner pixel (0,0) and an interior background pixel near the left padding (3,3)
	cornerA := c.pixels[3]
	innerOff := (3*c.w + 3) * 4
	innerA := c.pixels[innerOff+3]

	switch style {
	case taskbarStyleGlass:
		// Glass Pill fills the rounded pill interior with translucent glass (>= 140 alpha)
		if innerA < 140 {
			t.Fatalf("%s [glass]: expected frosted pill alpha >= 140 at (3,3), got %d", name, innerA)
		}
	case taskbarStyleStandard, taskbarStyleTransparent:
		// Borderless idle modes must never paint a visible rectangular box at the outer corner (0,0)
		if cornerA > 2 {
			t.Fatalf("%s [%s]: outer corner alpha=%d leaked visible box", name, style, cornerA)
		}
	}
}

func TestVisualSettingsTaskbarStyleControl(t *testing.T) {
	store := config.LoadFromDir(t.TempDir())
	f := &Flyout{
		cfg:          store,
		scale:        1.0,
		settingsMode: true,
		settingsTab:  settingsTabVisual,
	}
	refreshed := false
	f.onThemeChanged = func() { refreshed = true }

	totalH, _ := settingsDesiredHeight(settingsTabVisual, false, 0)
	c := newCanvas(0, int(flyoutWidth), int(totalH))
	if c == nil {
		t.Fatal("newCanvas failed")
	}
	defer c.Close()

	f.renderSettingsToCanvas(c, store.Get(), false, nil, false)

	wantIDs := map[string]bool{
		"cfg:tbstyle:auto":        false,
		"cfg:tbstyle:transparent": false,
		"cfg:tbstyle:glass":       false,
	}
	for _, ha := range f.hitAreas {
		if _, ok := wantIDs[ha.ID]; ok {
			wantIDs[ha.ID] = true
		}
	}
	for id, found := range wantIDs {
		if !found {
			t.Fatalf("expected hit area %q in Visual settings tab", id)
		}
	}

	if !f.handleSettingsClick("cfg:tbstyle:glass") {
		t.Fatal("handleSettingsClick(cfg:tbstyle:glass) returned false")
	}
	if store.Get().TaskbarStyle != "glass" || !refreshed {
		t.Fatalf("expected TaskbarStyle=glass and onThemeChanged fired, got %q refreshed=%v", store.Get().TaskbarStyle, refreshed)
	}

	refreshed = false
	if !f.handleSettingsClick("cfg:tbstyle:transparent") {
		t.Fatal("handleSettingsClick(cfg:tbstyle:transparent) returned false")
	}
	if store.Get().TaskbarStyle != "transparent" || !refreshed {
		t.Fatalf("expected TaskbarStyle=transparent and onThemeChanged fired, got %q refreshed=%v", store.Get().TaskbarStyle, refreshed)
	}
}
