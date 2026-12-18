//go:build windows

package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"
	"unsafe"

	"vylt/internal/battery"
	"vylt/internal/brand"
	"vylt/internal/config"
	"vylt/internal/i18n"
	"vylt/internal/updater"
)

func TestFlyoutQuietMetaNoETAAndCapitalized(t *testing.T) {
	nowRef := time.Date(2026, 12, 5, 12, 55, 10, 0, time.Local)
	cases := []battery.DeviceBattery{
		{State: battery.StateCharging, Level: 82, LastKnown: 82, EstMinutes: 90},
		{State: battery.StateFull, Level: 100, LastKnown: 100},
		{State: battery.StateDischarging, Level: 40, LastKnown: 40, EstMinutes: 150, LastChargedAt: nowRef.Add(-2 * time.Minute)},
		{State: battery.StateDischarging, Level: 35, LastKnown: 35, EstMinutes: 840, VoltageMV: 3854, LastChargedAt: nowRef.Add(-74 * time.Hour)},
		{State: battery.StateDischarging, Level: 60, LastKnown: 60, EstMinutes: 300},
		{State: battery.StateSleeping, Level: -1, LastKnown: 65, EstMinutes: 200, LastChargedAt: nowRef.Add(-3 * time.Hour)},
		{State: battery.StateSleeping, Level: -1, LastKnown: -1},
		{State: battery.StateOffline, Level: -1, LastKnown: 50, LastChargedAt: nowRef.Add(-48 * time.Hour)},
		{State: battery.StateOffline, Level: -1, LastKnown: -1},
		{State: battery.StateUnknown, Level: -1, LastKnown: -1},
	}

	for _, lang := range []string{"pt", "en"} {
		i18n.Apply(lang)
		for _, dev := range cases {
			meta := quietMeta(dev, nowRef)
			if strings.Contains(meta, "~") {
				t.Fatalf("[%s] unexpected remaining-time ETA in meta %q for %+v", lang, meta, dev)
			}
			for _, seg := range strings.Split(meta, " · ") {
				runes := []rune(seg)
				if len(runes) == 0 {
					continue
				}
				if unicode.IsLetter(runes[0]) && !unicode.IsUpper(runes[0]) {
					t.Fatalf("[%s] meta segment %q does not start with uppercase (full=%q)", lang, seg, meta)
				}
			}
		}
	}
	i18n.Apply("auto")
}

func TestFlyoutFooterExcludesBarAndAutostart(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	sample := []battery.DeviceBattery{
		{ID: "m1", Name: "Mouse", Type: battery.TypeMouse, Level: 50, LastKnown: 50, State: battery.StateDischarging},
	}
	hLog, _ := flyoutDesiredHeight(len(sample))
	f := &Flyout{scale: 1.0, dragRow: -1, dragTarget: -1}
	c := newCanvas(0, int(flyoutWidth), int(hLog))
	if c == nil {
		t.Fatal("newCanvas failed")
	}
	defer c.Close()

	f.renderToCanvas(c, sample, time.Now(), false)
	seen := make(map[string]bool)
	for _, ha := range f.hitAreas {
		seen[ha.ID] = true
	}
	if seen["bar"] || seen["autostart"] {
		t.Fatalf("main flyout should not expose bar or autostart toggles, got hitAreas=%v", seen)
	}
	if !seen["config"] || !seen["exit"] || !seen["refresh"] {
		t.Fatalf("main flyout missing expected controls, got hitAreas=%v", seen)
	}
}

func TestTrayIconAndFlyoutRender(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) == 8 && unsafe.Sizeof(notifyIconDataW{}) != 976 {
		t.Fatalf("expected sizeof(notifyIconDataW)==976 on amd64, got %d", unsafe.Sizeof(notifyIconDataW{}))
	}

	// Verify native HICON creation succeeds and produces non-empty pixels
	hIcon := createTrayBatteryIcon(78, false)
	if hIcon == 0 {
		t.Fatalf("createTrayBatteryIcon returned 0")
	}
	procDestroyIcon.Call(hIcon)

	// Render preview PNGs when PREVIEW_DIR is provided
	previewDir := os.Getenv("PREVIEW_DIR")
	if previewDir == "" {
		return
	}
	_ = os.MkdirAll(previewDir, 0o755)

	// 1) Tray icon preview (32x32)
	iconCanvas := newCanvas(0, 32, 32)
	if iconCanvas == nil {
		t.Fatal("newCanvas failed for icon")
	}
	defer iconCanvas.Close()
	renderTrayBatteryCanvas(iconCanvas, 78, false)
	savePNG(t, filepath.Join(previewDir, "tray_icon.png"), iconCanvas)

	// 2) Full Windows 11 Flyout preview
	nowRef := time.Date(2026, 12, 5, 12, 55, 10, 0, time.Local)
	sample := []battery.DeviceBattery{
		{
			ID:            "hid:373B:11D9",
			Name:          "ATK / Compx Wireless Mouse (8K)",
			Type:          battery.TypeMouse,
			Connection:    "2.4 GHz",
			Protocol:      "Compx 17B",
			Level:         35,
			LastKnown:     35,
			EstMinutes:    840, // ~14h
			LastChargedAt: nowRef.Add(-74 * time.Hour), // carga há 3d
			State:         battery.StateDischarging,
			VoltageMV:     3854,
		},
		{
			ID:         "hid:291D:385D",
			Name:       "MCHOSE V9 PRO",
			Type:       battery.TypeHeadset,
			Connection: "2.4 GHz",
			Protocol:   "MCHOSE BLK",
			Level:      82,
			LastKnown:  82,
			State:      battery.StateCharging,
		},
		{
			ID:         "hid:2DC8:3109",
			Name:       "8BitDo Wireless Controller",
			Type:       battery.TypeGamepad,
			Connection: "2.4 GHz",
			Protocol:   "8BitDo 2.4G",
			Level:      -1,
			LastKnown:  65,
			State:      battery.StateSleeping,
		},
		{
			ID:         "hid:05AC:024F",
			Name:       "Teclado SONiX Wireless",
			Type:       battery.TypeKeyboard,
			Connection: "USB / 2.4 GHz",
			Protocol:   "SONiX FF13",
			Level:      -1,
			LastKnown:  -1,
			State:      battery.StateUnknown,
			Note:       "Use Bluetooth para %",
		},
	}

	hLog, _ := flyoutDesiredHeight(len(sample))
	f := &Flyout{scale: 1.5, dragRow: -1, dragTarget: -1}
	flyCanvas := newCanvas(0, int(flyoutWidth*f.scale), int(hLog*f.scale))
	if flyCanvas == nil {
		t.Fatal("newCanvas failed for flyout")
	}
	defer flyCanvas.Close()

	i18n.Apply("pt")
	f.renderToCanvas(flyCanvas, sample, nowRef, false)
	savePNG(t, filepath.Join(previewDir, "flyout_dark.png"), flyCanvas)

	f.renderToCanvas(flyCanvas, sample, nowRef, true)
	savePNG(t, filepath.Join(previewDir, "flyout_light.png"), flyCanvas)

	// 2-device compact flyout preview matching user's setup
	twoDev := []battery.DeviceBattery{
		sample[0],
		{
			ID:            "hid:291D:385D",
			Name:          "MCHOSE V9 PRO",
			Type:          battery.TypeHeadset,
			Connection:    "2.4 GHz",
			Protocol:      "MCHOSE BLK",
			Level:         40,
			LastKnown:     40,
			EstMinutes:    150,
			LastChargedAt: nowRef.Add(-2 * time.Minute),
			State:         battery.StateDischarging,
		},
	}
	hTwo, _ := flyoutDesiredHeight(len(twoDev))
	twoCanvas := newCanvas(0, int(flyoutWidth*f.scale), int(hTwo*f.scale))
	if twoCanvas != nil {
		defer twoCanvas.Close()
		f.renderToCanvas(twoCanvas, twoDev, nowRef, false)
		savePNG(t, filepath.Join(previewDir, "flyout_2dev_dark.png"), twoCanvas)
	}

	// 2b) Full DemoDevices preview (shows TWS sub-batteries, Full Charge checkmark, Charging bolt)
	demoDevs := battery.DemoDevices(nowRef)
	hDemo, _ := flyoutDesiredHeight(len(demoDevs))
	demoCanvas := newCanvas(0, int(flyoutWidth*f.scale), int(hDemo*f.scale))
	if demoCanvas != nil {
		defer demoCanvas.Close()
		f.renderToCanvas(demoCanvas, demoDevs, nowRef, false)
		savePNG(t, filepath.Join(previewDir, "flyout_demo_dark.png"), demoCanvas)
	}

	// 3) Compact Windows 11 Taskbar Widget previews (all-active & ultra-compact)
	tw := &TaskbarWidget{scale: 1.5}
	ww, wh := tw.computeSizeMode(sample, false)
	barCanvas := newCanvas(0, int(ww), int(wh))
	if barCanvas == nil {
		t.Fatal("newCanvas failed for taskbar widget")
	}
	defer barCanvas.Close()
	tw.renderToCanvas(barCanvas, sample, false, false)
	savePNG(t, filepath.Join(previewDir, "taskbar_full.png"), barCanvas)

	cw, ch := tw.computeSizeMode(sample, true)
	compactCanvas := newCanvas(0, int(cw), int(ch))
	if compactCanvas == nil {
		t.Fatal("newCanvas failed for compact widget")
	}
	defer compactCanvas.Close()
	tw.renderToCanvas(compactCanvas, sample, false, true)
	savePNG(t, filepath.Join(previewDir, "taskbar_compact.png"), compactCanvas)

	// 4) In-panel Nordic Bento Settings previews (Geral, Alertas, Sistema, Dispositivos ocultos, Light, EN)
	sampleCfg := config.Default()
	sampleCfg.TaskbarWidgetX = 1200
	sampleCfg.Theme = "dark"
	sampleHidden := []battery.HiddenDeviceInfo{
		{ID: "bt:buds2", Name: "Galaxy Buds2 Pro", Type: battery.TypeEarbuds, Connection: "Bluetooth"},
		{ID: "bt:xbox", Name: "Xbox Wireless Controller", Type: battery.TypeGamepad, Connection: "Bluetooth"},
		{ID: "hid:k3", Name: "Keychron K3 Pro", Type: battery.TypeKeyboard, Connection: "2.4 GHz"},
	}

	renderSettingsPreview := func(name string, tab int, hiddenView, light bool, cfg config.Config, rel *updater.ReleaseInfo) {
		f.settingsTab = tab
		f.settingsHiddenView = hiddenView
		f.updateRelease = rel
		shLog, _ := settingsDesiredHeight(tab, hiddenView, len(sampleHidden))
		sc := newCanvas(0, int(flyoutWidth*f.scale), int(shLog*f.scale))
		if sc == nil {
			t.Fatalf("newCanvas failed for %s", name)
		}
		defer sc.Close()
		f.renderSettingsToCanvas(sc, cfg, true, sampleHidden, light)
		savePNG(t, filepath.Join(previewDir, name), sc)
	}

	i18n.Apply("pt")
	renderSettingsPreview("settings_geral_dark.png", settingsTabGeneral, false, false, sampleCfg, nil)
	renderSettingsPreview("settings_visual_dark.png", settingsTabVisual, false, false, sampleCfg, nil)
	renderSettingsPreview("settings_alertas_dark.png", settingsTabAlerts, false, false, sampleCfg, nil)
	renderSettingsPreview("settings_sistema_dark.png", settingsTabSystem, false, false, sampleCfg, &updater.ReleaseInfo{TagName: "v1.4.0"})
	renderSettingsPreview("settings_hidden_dark.png", settingsTabSystem, true, false, sampleCfg, nil)
	lightCfg := sampleCfg
	lightCfg.Theme = "light"
	renderSettingsPreview("settings_geral_light.png", settingsTabGeneral, false, true, lightCfg, nil)
	renderSettingsPreview("settings_visual_light.png", settingsTabVisual, false, true, lightCfg, nil)

	i18n.Apply("en")
	sampleCfg.Language = "en"
	renderSettingsPreview("settings_en.png", settingsTabGeneral, false, false, sampleCfg, nil)

	f.renderToCanvas(flyCanvas, sample, nowRef, false)
	savePNG(t, filepath.Join(previewDir, "flyout_en.png"), flyCanvas)

	i18n.Apply("auto")
}

func TestSettingsTabsAndPerDeviceUnhideHitAreas(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	cfg := config.Default()
	cfg.TaskbarWidgetX = 1200
	hidden := []battery.HiddenDeviceInfo{
		{ID: "bt:buds2", Name: "Galaxy Buds2 Pro", Type: battery.TypeEarbuds, Connection: "Bluetooth"},
		{ID: "bt:xbox", Name: "Xbox Wireless Controller", Type: battery.TypeGamepad, Connection: "Bluetooth"},
	}

	f := &Flyout{scale: 1.0, settingsMode: true, settingsTab: settingsTabGeneral}
	hLog, _ := settingsDesiredHeight(settingsTabGeneral, false, len(hidden))
	c := newCanvas(0, int(flyoutWidth), int(hLog))
	if c == nil {
		t.Fatal("newCanvas failed")
	}
	defer c.Close()

	f.renderSettingsToCanvas(c, cfg, true, hidden, false)
	seen := make(map[string]bool)
	for _, ha := range f.hitAreas {
		seen[ha.ID] = true
	}
	for _, want := range []string{"cfg:tab:0", "cfg:tab:1", "cfg:tab:2", "cfg:tab:3", "cfg:bar", "cfg:mediabar", "cfg:mediaautohide", "cfg:lang:auto", "cfg:lang:pt", "cfg:lang:en", "cfg:mon:primary", "cfg:mon:all", "cfg:back"} {
		if !seen[want] {
			t.Fatalf("General tab missing expected hitArea %q", want)
		}
	}
	if seen["cfg:json"] || seen["cfg:diag"] {
		t.Fatalf("Settings footer should not expose removed JSON/Diagnostics buttons")
	}
	if seen["cfg:theme:auto"] || seen["cfg:compact"] || seen["cfg:mediacompact"] {
		t.Fatalf("General tab should not duplicate visual personalization controls")
	}

	// System tab exposes openhidden trigger
	f.settingsTab = settingsTabSystem
	hSys, _ := settingsDesiredHeight(settingsTabSystem, false, len(hidden))
	cSys := newCanvas(0, int(flyoutWidth), int(hSys))
	defer cSys.Close()
	f.renderSettingsToCanvas(cSys, cfg, true, hidden, false)
	seenSys := make(map[string]bool)
	for _, ha := range f.hitAreas {
		seenSys[ha.ID] = true
	}
	if !seenSys["cfg:openhidden"] {
		t.Fatalf("System tab missing cfg:openhidden trigger")
	}

	// Hidden devices sub-view exposes per-device unhide buttons + restore all
	f.settingsHiddenView = true
	hHid, _ := settingsDesiredHeight(settingsTabSystem, true, len(hidden))
	cHid := newCanvas(0, int(flyoutWidth), int(hHid))
	defer cHid.Close()
	f.renderSettingsToCanvas(cHid, cfg, true, hidden, false)
	seenHid := make(map[string]bool)
	for _, ha := range f.hitAreas {
		seenHid[ha.ID] = true
	}
	for _, want := range []string{"cfg:unhideone:0", "cfg:unhideone:1", "cfg:unhideall", "cfg:hiddenback"} {
		if !seenHid[want] {
			t.Fatalf("Hidden devices sub-view missing expected hitArea %q", want)
		}
	}
}

func TestAllEmbeddedBrandLogosRenderCleanly(t *testing.T) {
	brands := battery.AllBrands()
	if len(brands) != 35 {
		t.Fatalf("expected 35 embedded brands, got %d", len(brands))
	}
	for _, b := range brands {
		m := loadBrandMask(b.ID)
		if m == nil || m.w <= 0 || m.h <= 0 {
			t.Fatalf("missing or invalid embedded brand mask for %q", b.ID)
		}
		nonZero := 0
		for _, a := range m.alpha {
			if a > 128 {
				nonZero++
			}
		}
		if nonZero < 20 {
			t.Fatalf("brand mask %q has too few opaque pixels (%d)", b.ID, nonZero)
		}
	}

	previewDir := os.Getenv("PREVIEW_DIR")
	if previewDir == "" {
		return
	}
	_ = os.MkdirAll(previewDir, 0o755)

	// Render a clean 7-column dark catalog sheet of all 35 official logos rendered by Vylt itself
	s := float32(1.5)
	cols := 7
	rows := (len(brands) + cols - 1) / cols
	pad := 18 * s
	gap := 10 * s
	tileW := 124 * s
	tileH := 82 * s
	hdrH := 42 * s
	w := int(pad*2 + float32(cols)*tileW + float32(cols-1)*gap)
	h := int(pad*2 + hdrH + float32(rows)*tileH + float32(rows-1)*gap)

	c := newCanvas(0, w, h)
	if c == nil {
		t.Fatal("newCanvas failed for brand catalog")
	}
	defer c.Close()

	pal := flyoutPalette(false, false)
	c.Clear(pal.bg)
	c.DrawUIText("Vylt — Catálogo Oficial de Logos Monocromáticas (35 marcas)", pad, pad, float32(w)-pad*2, 24*s, 14*s, fwBold, pal.fg, dtLeft)
	c.DrawUIText("Renderizadas nativamente pelo motor gráfico do Vylt (64px alpha-mask + area-box downsampling)", pad, pad+22*s, float32(w)-pad*2, 16*s, 10*s, fwRegular, pal.muted, dtLeft)

	for i, b := range brands {
		row := i / cols
		col := i % cols
		tx := pad + float32(col)*(tileW+gap)
		ty := pad + hdrH + float32(row)*(tileH+gap)
		c.FillRoundedRect(tx, ty, tileW, tileH, 12*s, pal.cardBg)
		c.StrokeRoundedRect(tx, ty, tileW, tileH, 12*s, 1*s, pal.cardBorder)
		c.DrawBrandIcon(b.ID, tx+14*s, ty+11*s, tileW-28*s, 34*s, pal.fg)
		c.DrawUIText(b.Label, tx+6*s, ty+53*s, tileW-12*s, 18*s, 10*s, fwSemibold, pal.muted, dtCenter)
	}

	savePNG(t, filepath.Join(previewDir, "brands_catalog_dark.png"), c)
}

func TestGameThemesRenderAndSettingsTab(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	nowRef := time.Date(2026, 12, 6, 23, 20, 0, 0, time.Local)
	devs := battery.DemoDevices(nowRef)

	// Only "auto", "dark", and "light" themes exist; legacy game theme IDs normalize to "auto"
	if resolveLightTheme("light", false) != true {
		t.Fatal("expected light theme to resolve light")
	}
	if resolveLightTheme("dark", true) != false {
		t.Fatal("expected dark theme to resolve dark")
	}
	if resolveLightTheme("auto", true) != true || resolveLightTheme("auto", false) != false {
		t.Fatal("expected auto theme to follow OS light/dark state")
	}
	for _, legacy := range []string{"arcade", "streetfighter", "pixelquest", "mario", "voxelcraft"} {
		if got := normalizeThemeID(legacy); got != "auto" {
			t.Fatalf("expected legacy theme %q to normalize to auto, got %q", legacy, got)
		}
		if pal := flyoutPaletteForTheme(legacy, false, false); pal.id != "dark" {
			t.Fatalf("expected legacy %q with dark fallback to resolve dark palette, got %q", legacy, pal.id)
		}
		if pal := flyoutPaletteForTheme(legacy, true, false); pal.id != "light" {
			t.Fatalf("expected legacy %q with light fallback to resolve light palette, got %q", legacy, pal.id)
		}
	}

	// Verify Visual settings tab exposes ONLY Auto/Dark/Light and widget compact toggles
	cfg := config.Default()
	cfg.Theme = "dark"
	hSet, maxScroll := settingsDesiredHeight(settingsTabVisual, false, 0)
	f := &Flyout{scale: 1.0, settingsMode: true, settingsTab: settingsTabVisual, maxScrollY: maxScroll}
	cSet := newCanvas(0, int(flyoutWidth), int(hSet))
	if cSet == nil {
		t.Fatal("newCanvas failed for settings visual tab")
	}
	defer cSet.Close()

	seen := make(map[string]bool)
	f.scrollY = 0
	f.renderSettingsToCanvas(cSet, cfg, true, nil, false)
	for _, ha := range f.hitAreas {
		seen[ha.ID] = true
	}
	for _, want := range []string{
		"cfg:tab:0", "cfg:tab:1", "cfg:tab:2", "cfg:tab:3",
		"cfg:theme:auto", "cfg:theme:dark", "cfg:theme:light",
		"cfg:compact", "cfg:mediacompact",
	} {
		if !seen[want] {
			t.Fatalf("Visual settings tab missing expected hitArea %q", want)
		}
	}
	for _, unwanted := range []string{
		"cfg:theme:arcade", "cfg:theme:pixelquest", "cfg:bartheme", "cfg:baranim", "cfg:opensprites",
	} {
		if seen[unwanted] {
			t.Fatalf("Visual settings tab should not expose removed hitArea %q", unwanted)
		}
	}

	s := float32(1.5)
	hLog, _ := flyoutDesiredHeight(len(devs))
	for _, mode := range []string{"dark", "light"} {
		ft := &Flyout{scale: s, dragRow: -1, dragTarget: -1, focusIdx: -1, themeOverride: mode}
		fc := newCanvas(0, int(flyoutWidth*s), int(hLog*s))
		if fc == nil {
			t.Fatalf("newCanvas failed for theme %s", mode)
		}
		ft.renderToCanvas(fc, devs, nowRef, mode == "light")
		fc.Close()

		tw := &TaskbarWidget{scale: s}
		ww, wh := tw.computeSizeMode(devs, false)
		tc := newCanvas(0, int(ww), int(wh))
		if tc == nil {
			t.Fatalf("newCanvas failed for taskbar theme %s", mode)
		}
		tw.renderToCanvas(tc, devs, mode == "light", false)
		tc.Close()
	}
}

func TestInlineRenameBrandPickerAnd2DDrag(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	nowRef := time.Date(2026, 12, 6, 12, 0, 0, 0, time.Local)
	devs := battery.DemoDevices(nowRef)

	// Verify ResolveBrand manual overrides (force brand & hide brand)
	if b := battery.ResolveBrand(devs[0], "wooting"); b.ID != battery.BrandWooting {
		t.Fatalf("expected manual brand override wooting, got %+v", b)
	}
	if b := battery.ResolveBrand(devs[0], "none"); b.ID != battery.BrandUnknown {
		t.Fatalf("expected manual brand override none -> unknown, got %+v", b)
	}

	// Verify 2D drag hit-test maps exact & gap coordinates to nearest tile
	f := &Flyout{
		scale:      1.5,
		dragRow:    0,
		dragTarget: 0,
		expandedID: devs[0].ID,
		tileRects: map[int]rectF{
			0: {X: 14, Y: 52, W: 336, H: 90},
			1: {X: 14, Y: 152, W: 163, H: 110},
			2: {X: 187, Y: 152, W: 163, H: 110},
		},
	}
	if got := f.findDragTarget2D(250, 200); got != 2 {
		t.Fatalf("expected 2D drag target 2 (right tile), got %d", got)
	}
	if got := f.findDragTarget2D(80, 200); got != 1 {
		t.Fatalf("expected 2D drag target 1 (left tile), got %d", got)
	}

	// Verify inline rename UI exposes ren:save, ren:cancel, and det:brand
	f.renamingID = devs[0].ID
	f.renameBuf = []rune("ATK A9 Pro")
	f.renameCursor = len(f.renameBuf)
	f.renameBlink = true

	hLog, _ := flyoutDesiredHeightEx(len(devs), true)
	c := newCanvas(0, int(flyoutWidth*f.scale), int(hLog*f.scale))
	if c == nil {
		t.Fatal("newCanvas failed")
	}
	defer c.Close()

	f.renderToCanvas(c, devs, nowRef, false)
	seen := make(map[string]bool)
	for _, ha := range f.hitAreas {
		seen[ha.ID] = true
	}
	for _, want := range []string{"ren:save", "ren:cancel", "det:brand", "det:back"} {
		if !seen[want] {
			t.Fatalf("inline rename detail screen missing hitArea %q", want)
		}
	}

	if previewDir := os.Getenv("PREVIEW_DIR"); previewDir != "" {
		_ = os.MkdirAll(previewDir, 0o755)
		savePNG(t, filepath.Join(previewDir, "flyout_rename_dark.png"), c)
	}
}

func TestTaskbarTooltipRender(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	dev := battery.DeviceBattery{
		ID:         "hid:291D:385D",
		Name:       "MCHOSE V9 PRO",
		Type:       battery.TypeHeadset,
		Connection: "2.4 GHz",
		Protocol:   "MCHOSE BLK",
		Level:      20,
		LastKnown:  20,
		State:      battery.StateDischarging,
	}
	tip := &TaskbarTooltip{scale: 1.5}
	w := int(tip.measureWidth(dev, 1.5))
	h := int(tooltipHeightLog * 1.5)
	if w < int(tooltipMinWLog*1.5) || w > int(tooltipMaxWLog*1.5) {
		t.Fatalf("unexpected tooltip width %d", w)
	}
	c := newCanvas(0, w, h)
	if c == nil {
		t.Fatal("newCanvas failed for tooltip")
	}
	defer c.Close()

	tip.renderToCanvas(c, dev, false)
	if previewDir := os.Getenv("PREVIEW_DIR"); previewDir != "" {
		_ = os.MkdirAll(previewDir, 0o755)
		savePNG(t, filepath.Join(previewDir, "taskbar_tooltip_dark.png"), c)
		tip.renderToCanvas(c, dev, true)
		savePNG(t, filepath.Join(previewDir, "taskbar_tooltip_light.png"), c)
	}
}

func TestExpandedDetailDrawerAndSparklineHitAreas(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	nowRef := time.Date(2026, 12, 6, 12, 0, 0, 0, time.Local)
	devs := battery.DemoDevices(nowRef)
	hLog, _ := flyoutDesiredHeightEx(len(devs), true)
	f := &Flyout{
		scale:      1.5,
		dragRow:    -1,
		dragTarget: -1,
		focusIdx:   0,
		expandedID: devs[0].ID,
	}
	c := newCanvas(0, int(flyoutWidth*f.scale), int(hLog*f.scale))
	if c == nil {
		t.Fatal("newCanvas failed")
	}
	defer c.Close()

	f.renderToCanvas(c, devs, nowRef, false)
	seen := make(map[string]bool)
	for _, ha := range f.hitAreas {
		seen[ha.ID] = true
	}
	for _, want := range []string{"act:bar:0", "act:alert:0", "act:icon:0", "act:rename:0", "act:link:0", "act:hide:0"} {
		if !seen[want] {
			t.Fatalf("expanded detail drawer missing action pill %q (hitAreas=%v)", want, seen)
		}
	}

	if previewDir := os.Getenv("PREVIEW_DIR"); previewDir != "" {
		_ = os.MkdirAll(previewDir, 0o755)
		savePNG(t, filepath.Join(previewDir, "flyout_expanded_dark.png"), c)
		f.renderToCanvas(c, devs, nowRef, true)
		savePNG(t, filepath.Join(previewDir, "flyout_expanded_light.png"), c)
	}
}

func TestThemeMultiMonitorAndToastHelpers(t *testing.T) {
	if !resolveLightTheme("light", false) {
		t.Fatal("expected forced light theme")
	}
	if resolveLightTheme("dark", true) {
		t.Fatal("expected forced dark theme")
	}
	if resolveLightTheme("auto", true) != true || resolveLightTheme("auto", false) != false {
		t.Fatal("expected auto theme to follow system")
	}

	bars := []taskbarTarget{{Index: 1, IsPrimary: true}, {Index: 2, IsPrimary: false}}
	if got := selectTaskbars(bars, "primary"); len(got) != 1 || got[0].Index != 1 {
		t.Fatalf("expected primary taskbar, got %+v", got)
	}
	if got := selectTaskbars(bars, "all"); len(got) != 2 {
		t.Fatalf("expected all 2 taskbars, got %d", len(got))
	}
	if got := selectTaskbars(bars, "monitor:2"); len(got) != 1 || got[0].Index != 2 {
		t.Fatalf("expected monitor 2, got %+v", got)
	}

	act, id := parseToastArguments("snooze:hid:373B:11D9")
	if act != "snooze" || id != "hid:373B:11D9" {
		t.Fatalf("unexpected toast args parse: act=%q id=%q", act, id)
	}
	xml := buildToastXML("Vylt & Test", "Mouse <15%>", "open", []toastButton{{Label: "Adiar 1h", Arguments: "snooze:m1"}})
	if !strings.Contains(xml, "Vylt &amp; Test") || !strings.Contains(xml, "Mouse &lt;15%&gt;") || !strings.Contains(xml, `arguments="snooze:m1"`) {
		t.Fatalf("unexpected toast XML: %s", xml)
	}
	xmlWithIcon := buildToastXMLWithIcon("Bateria baixa", "Mouse 15%", "open", "file:///C:/Vylt/vylt-toast-low.png", nil)
	if !strings.Contains(xmlWithIcon, `<image placement="appLogoOverride" src="file:///C:/Vylt/vylt-toast-low.png"/>`) {
		t.Fatalf("expected appLogoOverride image in toast XML: %s", xmlWithIcon)
	}
	if toastMoodFromTag("low_mouse1") == toastMoodFromTag("full_mouse1") {
		t.Fatalf("expected low and full toast tags to map to distinct Bento-Bot moods")
	}

	// Verify SPI_GETCLIENTAREAANIMATION reduced-motion behavior freezes animated frames
	off := false
	sysAnimOverride = &off
	defer func() { sysAnimOverride = nil }()
	f := &Flyout{mascotTick: 17}
	if fr := f.mascotAnimFrame(brand.MoodDefault); fr != 0 {
		t.Fatalf("expected reduced-motion MoodDefault frame=0, got %d", fr)
	}
	if fr := f.mascotAnimFrame(brand.MoodHover); fr != 5 {
		t.Fatalf("expected reduced-motion MoodHover settled frame=5, got %d", fr)
	}
	on := true
	sysAnimOverride = &on
	if fr := f.mascotAnimFrame(brand.MoodDefault); fr != 17 {
		t.Fatalf("expected normal-motion MoodDefault frame=17, got %d", fr)
	}
}

func savePNG(t *testing.T, path string, c *canvas) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, c.ToImage()); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
}
