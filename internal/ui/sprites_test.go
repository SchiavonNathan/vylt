//go:build windows

package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vylt/internal/appenv"
	"vylt/internal/config"
	"vylt/internal/i18n"
	"vylt/internal/installer"
	"vylt/internal/updater"
)

func TestCustomSpriteDecodersAndFilenameParsing(t *testing.T) {
	// Test PNG horizontal strip decoder (synthetic 6-frame strip)
	stripImg := image.NewNRGBA(image.Rect(0, 0, 96, 16))
	for f := 0; f < 6; f++ {
		stripImg.SetNRGBA(f*16+4, 4, color.NRGBA{R: uint8(40 * (f + 1)), G: 180, B: 248, A: 255})
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, stripImg); err != nil {
		t.Fatalf("png.Encode failed: %v", err)
	}
	sc := decodePNGStrip(pngBuf.Bytes(), 6, true)
	if sc == nil || len(sc.frames) != 6 || sc.w != 16 || sc.h != 16 {
		t.Fatalf("expected 6 frames of 16x16, got %+v", sc)
	}

	// Test animated GIF decoder with DisposalBackground
	pal := color.Palette{color.RGBA{0, 0, 0, 0}, color.RGBA{56, 189, 248, 255}, color.RGBA{250, 204, 21, 255}}
	f0 := image.NewPaletted(image.Rect(0, 0, 16, 16), pal)
	f1 := image.NewPaletted(image.Rect(0, 0, 16, 16), pal)
	f0.SetColorIndex(4, 4, 1)
	f1.SetColorIndex(10, 10, 2)
	var buf bytes.Buffer
	err := gif.EncodeAll(&buf, &gif.GIF{
		Image:    []*image.Paletted{f0, f1},
		Delay:    []int{10, 10},
		Disposal: []byte{gif.DisposalBackground, gif.DisposalBackground},
		Config:   image.Config{Width: 16, Height: 16, ColorModel: pal},
	})
	if err != nil {
		t.Fatalf("gif.EncodeAll failed: %v", err)
	}
	gClip := decodeGIFClip(buf.Bytes())
	if gClip == nil || len(gClip.frames) != 2 {
		t.Fatalf("expected 2 decoded GIF frames, got %v", gClip)
	}
	if gClip.frames[1].NRGBAAt(4, 4).A != 0 {
		t.Fatalf("expected DisposalBackground to clear frame 0 pixel in frame 1")
	}
	if gClip.frames[1].NRGBAAt(10, 10).A == 0 {
		t.Fatalf("expected frame 1 pixel to be opaque")
	}

	// Test custom filename parsing
	if st, n := parseCustomSpriteFilename("charging_6f"); st != "charging" || n != 6 {
		t.Fatalf("parseCustomSpriteFilename(charging_6f) = (%q, %d)", st, n)
	}
	if st, n := parseCustomSpriteFilename("idle"); st != "idle" || n != 1 {
		t.Fatalf("parseCustomSpriteFilename(idle) = (%q, %d)", st, n)
	}
}

func TestStorePolicyThemesIPCleanAndLegacyMigration(t *testing.T) {
	forbidden := []string{
		"street fighter", "ryu", "ken", "hadouken", "shoryuken",
		"super mario", "mario",
		"pac-man", "blinky",
		"sonic", "spin dash",
		"pokémon", "pokemon", "pikachu",
		"dark souls", "hollow knight",
		"star wars", "x-wing", "tie", "vader", "jedi", "kyber", "carbonite",
		"hunter", "gon", "killua", "godspeed", "zetsu", "nen",
		"yu-gi-oh", "exodia", "kuriboh", "mago negro", "dragão branco", "shadow realm",
		"dragon ball", "goku", "ssj", "kamehameha", "senzu", "dbz",
		"minecraft", "creeper",
	}

	checkClean := func(ctx, val string) {
		low := strings.ToLower(val)
		for _, term := range forbidden {
			if strings.Contains(low, term) {
				t.Errorf("%s contains third-party IP term %q: %q", ctx, term, val)
			}
		}
	}

	for _, entry := range gameThemeCatalog {
		checkClean("catalog.ID", entry.ID)
		checkClean("catalog.Name", entry.Name)
		checkClean("catalog.Sub", entry.Sub)
		pal := flyoutPaletteForTheme(entry.ID, false, false)
		checkClean(entry.ID+".brandTitle", pal.brandTitle)
		checkClean(entry.ID+".headerBadgeFmt", pal.headerBadgeFmt)
		checkClean(entry.ID+".kickerText", pal.kickerText)
		checkClean(entry.ID+".badgeCharging", pal.badgeCharging)
		checkClean(entry.ID+".badgeFull", pal.badgeFull)
		checkClean(entry.ID+".badgeActive", pal.badgeActive)
		checkClean(entry.ID+".badgeStandby", pal.badgeStandby)
		checkClean(entry.ID+".badgeTWS", pal.badgeTWS)
	}

	for _, lang := range []string{"pt", "en"} {
		i18n.Apply(lang)
		tr := i18n.T()
		checkClean(lang+".SubTaskbarAnim", tr.SubTaskbarAnim)
		checkClean(lang+".SecGameThemes", tr.SecGameThemes)
	}

	// Verify legacy saved theme IDs migrate cleanly without breaking existing user configs
	legacyMap := map[string]string{
		"streetfighter": "arcade",
		"mario":         "pixelquest",
		"pacman":        "neonmaze",
		"sonic":         "hyperdash",
		"pokemon":       "voltspark",
		"bonfire":       "bonfire",
		"lightsaber":    "starblade",
		"minecraft":     "voxelcraft",
	}
	for oldID, wantID := range legacyMap {
		if got := config.NormalizeThemeID(oldID); got != wantID {
			t.Fatalf("NormalizeThemeID(%q) = %q, want %q", oldID, got, wantID)
		}
		if pal := flyoutPaletteForTheme(oldID, false, false); pal.id != wantID {
			t.Fatalf("flyoutPaletteForTheme(%q).id = %q, want %q", oldID, pal.id, wantID)
		}
	}
	// Removed themes fall back cleanly to "auto"
	for _, removedID := range []string{"auraflow", "mysticduel", "solarki", "hxh", "yugioh", "dbz"} {
		if got := config.NormalizeThemeID(removedID); got != "auto" {
			t.Fatalf("NormalizeThemeID(%q) = %q, want auto", removedID, got)
		}
		if isGameThemeID(removedID) {
			t.Fatalf("expected removed theme %q not to be recognized as game theme", removedID)
		}
	}
}

func TestStoreManagedSettingsHidesUpdaterAndInstaller(t *testing.T) {
	// 1) Store/MSIX mode: updater and install/uninstall controls must be hidden
	restore := appenv.SetStoreManagedOverrideForTest(true)
	defer restore()

	if err := installer.Install(true); err == nil {
		t.Fatal("expected installer.Install to be blocked in Store mode")
	}
	if err := installer.Uninstall(true); err == nil {
		t.Fatal("expected installer.Uninstall to be blocked in Store mode")
	}

	cfg := config.Default()
	hSet, maxScroll := settingsDesiredHeight(settingsTabSystem, false, 0)
	f := &Flyout{scale: 1.0, settingsMode: true, settingsTab: settingsTabSystem, maxScrollY: maxScroll}
	cSet := newCanvas(0, int(flyoutWidth), int(hSet))
	if cSet == nil {
		t.Fatal("newCanvas failed for settings system tab in Store mode")
	}
	defer cSet.Close()

	f.renderSettingsToCanvas(cSet, cfg, true, nil, false)
	for _, ha := range f.hitAreas {
		switch ha.ID {
		case "cfg:autoupd", "cfg:checkupd", "cfg:install", "cfg:uninstall":
			t.Fatalf("Store mode must not expose hitArea %q", ha.ID)
		}
	}

	// 2) Standalone mode: updater and install/uninstall controls remain exposed
	restoreStandalone := appenv.SetStoreManagedOverrideForTest(false)
	defer restoreStandalone()

	hStd, maxScrollStd := settingsDesiredHeight(settingsTabSystem, false, 0)
	fStd := &Flyout{scale: 1.0, settingsMode: true, settingsTab: settingsTabSystem, maxScrollY: maxScrollStd}
	cStd := newCanvas(0, int(flyoutWidth), int(hStd))
	if cStd == nil {
		t.Fatal("newCanvas failed for settings system tab in standalone mode")
	}
	defer cStd.Close()

	seen := map[string]bool{}
	for _, sy := range []float32{0, maxScrollStd} {
		fStd.scrollY = sy
		fStd.renderSettingsToCanvas(cStd, cfg, true, nil, false)
		for _, ha := range fStd.hitAreas {
			seen[ha.ID] = true
		}
	}
	if !seen["cfg:autoupd"] || !seen["cfg:checkupd"] {
		t.Fatalf("standalone mode missing expected updater hitAreas: %v", seen)
	}
	if !seen["cfg:install"] && !seen["cfg:uninstall"] {
		t.Fatalf("standalone mode missing expected install/uninstall hitArea: %v", seen)
	}
}

func TestStandaloneUpdateErrorStateFeedback(t *testing.T) {
	restore := appenv.SetStoreManagedOverrideForTest(false)
	defer restore()

	prevLang := i18n.Current()
	defer i18n.Apply(string(prevLang))

	f := &Flyout{scale: 1.0, settingsMode: true, settingsTab: settingsTabSystem}

	// Failed manual check must enter error phase with classified ErrorKind and allow retry.
	f.SetUpdateState(true, false, nil, updater.ErrKindNone)
	if f.updatePhase != "checking" || f.updateErrKind != updater.ErrKindNone {
		t.Fatalf("unexpected checking state: phase=%q kind=%q", f.updatePhase, f.updateErrKind)
	}
	f.SetUpdateState(false, false, nil, updater.ErrKindNetwork)
	if f.updatePhase != "error" || f.updateErrKind != updater.ErrKindNetwork {
		t.Fatalf("expected error phase with ErrKindNetwork, got phase=%q kind=%q", f.updatePhase, f.updateErrKind)
	}

	i18n.Apply("pt")
	if got := formatUpdateError(updater.ErrKindNetwork, true); got != i18n.T().UpdateErrNetwork {
		t.Fatalf("unexpected PT network error label: %q", got)
	}
	if got := formatUpdateError(updater.ErrKindUnknown, true); got != i18n.T().UpdateCheckFailed {
		t.Fatalf("unexpected PT fallback check error label: %q", got)
	}
	i18n.Apply("en")
	if got := formatUpdateError(updater.ErrKindChecksum, false); got != i18n.T().UpdateErrChecksum {
		t.Fatalf("unexpected EN checksum error label: %q", got)
	}

	// Render the Settings System tab in error state and ensure retry button hitArea is active.
	cfg := config.Default()
	hStd, maxScrollStd := settingsDesiredHeight(settingsTabSystem, false, 0)
	f.maxScrollY = maxScrollStd
	f.scrollY = maxScrollStd
	cStd := newCanvas(0, int(flyoutWidth), int(hStd))
	if cStd == nil {
		t.Fatal("newCanvas failed")
	}
	defer cStd.Close()

	f.renderSettingsToCanvas(cStd, cfg, true, nil, false)
	hasRetryHit := false
	for _, ha := range f.hitAreas {
		if ha.ID == "cfg:checkupd" {
			hasRetryHit = true
			break
		}
	}
	if !hasRetryHit {
		t.Fatal("expected cfg:checkupd retry button hitArea to be active on update error")
	}

	// Subsequent successful check clears error phase cleanly.
	f.SetUpdateState(false, true, nil, updater.ErrKindNone)
	if f.updatePhase != "" || f.updateErrKind != updater.ErrKindNone || !f.updateChecked {
		t.Fatalf("expected error state to clear on success, got phase=%q kind=%q checked=%v", f.updatePhase, f.updateErrKind, f.updateChecked)
	}
}

func TestRenderProceduralThemesVisualPreview(t *testing.T) {
	// Render procedural theme across Idle, Charging, Full 100%, Critical <=15%
	themes := []string{"starblade"}
	states := []struct {
		label    string
		charging bool
		critical bool
		full     bool
	}{
		{"IDLE", false, false, false},
		{"CHARGE", true, false, false},
		{"FULL", false, false, true},
		{"CRIT", false, true, false},
	}

	const cellW = 240
	const cellH = 112
	outW := len(states) * cellW
	outH := len(themes) * cellH

	c := newCanvas(0, outW, outH)
	if c == nil {
		t.Fatal("newCanvas failed")
	}
	defer c.Close()

	c.FillRect(0, 0, float32(outW), float32(outH), rgb(18, 20, 26))

	for row, id := range themes {
		pal := flyoutPaletteForTheme(id, false, false)
		for col, st := range states {
			ox := float32(col * cellW)
			oy := float32(row * cellH)
			c.FillRoundedRect(ox+6, oy+6, float32(cellW-12), float32(cellH-12), 10, pal.bg)
			c.StrokeRoundedRect(ox+6, oy+6, float32(cellW-12), float32(cellH-12), 10, 1.5, pal.windowBorder)
			c.DrawMonoText(id+" · "+st.label, ox+14, oy+10, float32(cellW-28), 18, 12, fwBold, pal.accent, dtLeft)

			pct := 78
			barCol := pal.neutralBar
			if st.charging {
				pct = 62
				barCol = pal.accent
			} else if st.full {
				pct = 100
				barCol = pal.success
			} else if st.critical {
				pct = 14
				barCol = pal.critical
			}
			c.DrawThemedBatteryBarEx(ox+14, oy+32, float32(cellW-28), 8, pct, barCol, pal.track, pal, st.critical, st.full, st.charging, false, 1.2, 0.35)

			c.FillRoundedRect(ox+12, oy+48, float32(cellW-24), 52, 8, rgb(22, 24, 30))
			c.DrawThemeTaskbarStageEx(pal, ox+16, oy+52, float32(cellW-32), 44, 1.25, 18, st.charging, st.critical, st.full, false, -1)
		}
	}

	if outPath := os.Getenv("VYLT_DUMP_PREVIEW"); outPath != "" {
		img := image.NewNRGBA(image.Rect(0, 0, outW, outH))
		for y := 0; y < outH; y++ {
			for x := 0; x < outW; x++ {
				off := (y*outW + x) * 4
				b := c.pixels[off]
				g := c.pixels[off+1]
				r := c.pixels[off+2]
				a := c.pixels[off+3]
				if a > 0 && a < 255 {
					r = uint8(min32(255, float32(r)*255/float32(a)))
					g = uint8(min32(255, float32(g)*255/float32(a)))
					b = uint8(min32(255, float32(b)*255/float32(a)))
				}
				img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
			}
		}
		_ = os.MkdirAll(filepath.Dir(outPath), 0o755)
		f, err := os.Create(outPath)
		if err != nil {
			t.Fatalf("create preview failed: %v", err)
		}
		_ = png.Encode(f, img)
		_ = f.Close()
	}
}
