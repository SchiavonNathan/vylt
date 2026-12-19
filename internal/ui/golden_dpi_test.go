//go:build windows

package ui

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/hwmon"
	"vylt/internal/i18n"
	"vylt/internal/media"
)

var updateGolden = flag.Bool("update-golden", false, "regenerate golden PNG snapshots under internal/ui/testdata/golden")

func shouldUpdateGolden() bool {
	return *updateGolden || os.Getenv("VYLT_UPDATE_GOLDEN") == "1"
}

func makeDemoMediaSnapshot(now time.Time) media.Snapshot {
	thumb := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			thumb.SetNRGBA(x, y, color.NRGBA{
				R: uint8(36 + x*2),
				G: uint8(64 + y*2),
				B: uint8(168 - x),
				A: 255,
			})
		}
	}
	sess := media.SessionInfo{
		ID:          "Spotify.exe",
		AppName:     "Spotify",
		Title:       "Midnight City",
		Artist:      "M83",
		Album:       "Hurry Up, We're Dreaming",
		Status:      media.StatusPlaying,
		Position:    94 * time.Second,
		Duration:    243 * time.Second,
		LastUpdated: now,
		CanPlay:     true,
		CanPause:    true,
		CanNext:     true,
		CanPrev:     true,
		CanSeek:     true,
		Thumb:       thumb,
		ThumbKey:    "golden-demo-cover",
	}
	return media.Snapshot{
		Active:     &sess,
		Sessions:   []media.SessionInfo{sess},
		SelectedID: sess.ID,
		Volume:     0.68,
		OutputID:   "out-1",
		OutputName: "Headset (MCHOSE V9 PRO)",
		Outputs: []media.AudioOutput{
			{ID: "out-1", Name: "Headset (MCHOSE V9 PRO)", ShortName: "MCHOSE V9 PRO", IsDefault: true},
			{ID: "out-2", Name: "Speakers (Realtek Audio)", ShortName: "Speakers", IsDefault: false},
		},
		MicVolume: 0.80,
		MicMuted:  false,
		InputID:   "in-1",
		InputName: "Microphone (MCHOSE V9 PRO)",
		Inputs: []media.AudioInput{
			{ID: "in-1", Name: "Microphone (MCHOSE V9 PRO)", ShortName: "MCHOSE V9 PRO", IsDefault: true},
			{ID: "in-2", Name: "Microphone (HyperX QuadCast S)", ShortName: "HyperX QuadCast S", IsDefault: false},
		},
		AppSessions: []media.AppAudioSession{
			{Key: "spotify", Name: "Spotify", Volume: 0.80, Active: true},
			{Key: "discord", Name: "Discord", Volume: 0.65, Active: true},
		},
		UpdatedAt: now,
	}
}

func compositeOverSolid(c *canvas, bg rgba) *image.NRGBA {
	w, h := c.w, c.h
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			off := (y*w + x) * 4
			b := c.pixels[off+0]
			g := c.pixels[off+1]
			r := c.pixels[off+2]
			a := c.pixels[off+3]
			inv := uint16(255 - a)
			// Source canvas pixels are premultiplied BGRA
			outR := uint16(r) + (uint16(bg.R)*inv+127)/255
			outG := uint16(g) + (uint16(bg.G)*inv+127)/255
			outB := uint16(b) + (uint16(bg.B)*inv+127)/255
			if outR > 255 {
				outR = 255
			}
			if outG > 255 {
				outG = 255
			}
			if outB > 255 {
				outB = 255
			}
			out.SetNRGBA(x, y, color.NRGBA{R: uint8(outR), G: uint8(outG), B: uint8(outB), A: 255})
		}
	}
	return out
}

func assertHitAreasInBounds(t *testing.T, label string, areas []hitArea, pxW, pxH float32, scrollable bool) {
	t.Helper()
	if len(areas) == 0 {
		t.Errorf("%s: expected non-empty hitAreas", label)
		return
	}
	for _, ha := range areas {
		if ha.R.W <= 0 || ha.R.H <= 0 {
			t.Errorf("%s: hitArea %q has non-positive size (%.1fx%.1f)", label, ha.ID, ha.R.W, ha.R.H)
		}
		if ha.R.X < -1.0 || ha.R.X+ha.R.W > pxW+1.5 {
			t.Errorf("%s: hitArea %q (x=%.1f w=%.1f) overflows width %.1f",
				label, ha.ID, ha.R.X, ha.R.W, pxW)
		}
		if !scrollable && (ha.R.Y < -1.0 || ha.R.Y+ha.R.H > pxH+1.5) {
			t.Errorf("%s: hitArea %q (y=%.1f h=%.1f) overflows height %.1f",
				label, ha.ID, ha.R.Y, ha.R.H, pxH)
		}
	}
}

func assertImageNotBlank(t *testing.T, label string, img image.Image) {
	t.Helper()
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		t.Fatalf("%s: empty image bounds %v", label, b)
	}
	first := color.NRGBAModel.Convert(img.At(b.Min.X, b.Min.Y)).(color.NRGBA)
	for y := b.Min.Y; y < b.Max.Y; y += 3 {
		for x := b.Min.X; x < b.Max.X; x += 3 {
			px := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if px != first {
				return
			}
		}
	}
	t.Fatalf("%s: rendered image is completely uniform/blank (%+v)", label, first)
}

func compareOrUpdateGolden(t *testing.T, goldenPath string, got *image.NRGBA) {
	t.Helper()

	if shouldUpdateGolden() {
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatalf("mkdir golden dir: %v", err)
		}
		f, err := os.Create(goldenPath)
		if err != nil {
			t.Fatalf("create golden %s: %v", goldenPath, err)
		}
		if err := png.Encode(f, got); err != nil {
			_ = f.Close()
			t.Fatalf("encode golden %s: %v", goldenPath, err)
		}
		if err := f.Close(); err != nil {
			t.Fatalf("close golden %s: %v", goldenPath, err)
		}
		return
	}

	f, err := os.Open(goldenPath)
	if err != nil {
		t.Fatalf("missing golden file %s (run with -update-golden or VYLT_UPDATE_GOLDEN=1 to create): %v", goldenPath, err)
	}
	defer f.Close()

	wantImg, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode golden %s: %v", goldenPath, err)
	}

	wb := wantImg.Bounds()
	gb := got.Bounds()
	if wb.Dx() != gb.Dx() || wb.Dy() != gb.Dy() {
		t.Fatalf("golden %s dimension mismatch: got %dx%d, want %dx%d",
			filepath.Base(goldenPath), gb.Dx(), gb.Dy(), wb.Dx(), wb.Dy())
	}

	channelTol := 2
	maxDiffRatio := 0.0015 // 0.15% pixels allowed locally for minor font hinting variance
	if os.Getenv("CI") != "" {
		// Windows Server runners may use different ClearType / font smoothing defaults than desktop Windows 11.
		channelTol = 12
		maxDiffRatio = 0.05
	}
	total := wb.Dx() * wb.Dy()
	diffCount := 0
	var diffImg *image.NRGBA

	absDiff := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}

	for y := 0; y < wb.Dy(); y++ {
		for x := 0; x < wb.Dx(); x++ {
			wpx := color.NRGBAModel.Convert(wantImg.At(wb.Min.X+x, wb.Min.Y+y)).(color.NRGBA)
			gpx := got.NRGBAAt(gb.Min.X+x, gb.Min.Y+y)
			if absDiff(wpx.R, gpx.R) > channelTol ||
				absDiff(wpx.G, gpx.G) > channelTol ||
				absDiff(wpx.B, gpx.B) > channelTol ||
				absDiff(wpx.A, gpx.A) > channelTol {
				diffCount++
				if diffImg == nil {
					diffImg = image.NewNRGBA(image.Rect(0, 0, wb.Dx(), wb.Dy()))
				}
				diffImg.SetNRGBA(x, y, color.NRGBA{R: 255, G: 40, B: 120, A: 255})
			}
		}
	}

	ratio := float64(diffCount) / float64(total)
	if ratio > maxDiffRatio {
		diffDir := os.Getenv("VYLT_GOLDEN_DIFF_DIR")
		if diffDir == "" {
			diffDir = t.TempDir()
		}
		_ = os.MkdirAll(diffDir, 0o755)
		base := filepath.Base(goldenPath)
		if df, err := os.Create(filepath.Join(diffDir, "diff_"+base)); err == nil {
			_ = png.Encode(df, diffImg)
			_ = df.Close()
		}
		if af, err := os.Create(filepath.Join(diffDir, "actual_"+base)); err == nil {
			_ = png.Encode(af, got)
			_ = af.Close()
		}
		t.Errorf("golden mismatch for %s: %d/%d pixels differ (%.3f%% > %.3f%%); diff saved in %s",
			base, diffCount, total, ratio*100, maxDiffRatio*100, diffDir)
	}
}

func TestVisualGoldenMultiDPI(t *testing.T) {
	prevLang := i18n.Current()
	i18n.Apply("en")
	defer i18n.Apply(string(prevLang))

	nowRef := time.Date(2026, 12, 14, 15, 30, 0, 0, time.UTC)
	devs := battery.DemoDevices(nowRef)
	sn := makeDemoMediaSnapshot(nowRef)
	cfg := &config.Store{}

	scales := []struct {
		pct   int
		scale float32
	}{
		{100, 1.0},
		{125, 1.25},
		{150, 1.5},
		{200, 2.0},
	}
	themes := []struct {
		name  string
		light bool
		bg    rgba
	}{
		{"dark", false, rgb(24, 26, 30)},
		{"light", true, rgb(236, 240, 246)},
	}

	goldenDir := filepath.Join("testdata", "golden")
	exportDir := os.Getenv("VYLT_EXPORT_SCREENSHOTS")

	exportPNG := func(name string, img *image.NRGBA) {
		if exportDir == "" {
			return
		}
		_ = os.MkdirAll(exportDir, 0o755)
		if f, err := os.Create(filepath.Join(exportDir, name)); err == nil {
			_ = png.Encode(f, img)
			_ = f.Close()
		}
	}

	for _, th := range themes {
		var prevFlyW, prevBarW, prevMediaW int

		for _, sc := range scales {
			// 1) Battery Flyout (Home --demo)
			t.Run(fmt.Sprintf("flyout_home_%s_%dpct", th.name, sc.pct), func(t *testing.T) {
				f := &Flyout{
					scale:         sc.scale,
					dragRow:       -1,
					dragTarget:    -1,
					focusIdx:      -1,
					themeOverride: th.name,
				}
				hLog, maxScroll := flyoutDesiredHeight(len(devs))
				wPx := int(flyoutWidth * sc.scale)
				hPx := int(hLog * sc.scale)
				c := newCanvas(0, wPx, hPx)
				if c == nil {
					t.Fatalf("newCanvas failed (%dx%d)", wPx, hPx)
				}
				defer c.Close()

				f.renderToCanvas(c, devs, nowRef, th.light)
				assertHitAreasInBounds(t, "flyout_home", f.hitAreas, float32(wPx), float32(hPx), maxScroll > 0)
				img := c.ToImage()
				assertImageNotBlank(t, "flyout_home", img)

				if prevFlyW > 0 && wPx <= prevFlyW {
					t.Errorf("expected monotonic width scaling: %d <= %d", wPx, prevFlyW)
				}
				prevFlyW = wPx

				compareOrUpdateGolden(t, filepath.Join(goldenDir, fmt.Sprintf("flyout_home_%s_%dpct.png", th.name, sc.pct)), img)
				if sc.pct == 200 {
					exportPNG(fmt.Sprintf("flyout-%s.png", th.name), img)
				}
			})

			// 2) Battery Flyout (Settings view)
			t.Run(fmt.Sprintf("flyout_settings_%s_%dpct", th.name, sc.pct), func(t *testing.T) {
				f := &Flyout{
					cfg:           cfg,
					scale:         sc.scale,
					dragRow:       -1,
					dragTarget:    -1,
					focusIdx:      -1,
					settingsMode:  true,
					settingsTab:   settingsTabGeneral,
					themeOverride: th.name,
				}
				hLog, maxScroll := settingsDesiredHeight(settingsTabGeneral, false, 0)
				wPx := int(flyoutWidth * sc.scale)
				hPx := int(hLog * sc.scale)
				c := newCanvas(0, wPx, hPx)
				if c == nil {
					t.Fatalf("newCanvas failed (%dx%d)", wPx, hPx)
				}
				defer c.Close()

				f.renderSettingsToCanvas(c, config.Default(), true, nil, th.light)
				assertHitAreasInBounds(t, "flyout_settings", f.hitAreas, float32(wPx), float32(hPx), maxScroll > 0)
				img := c.ToImage()
				assertImageNotBlank(t, "flyout_settings", img)

				compareOrUpdateGolden(t, filepath.Join(goldenDir, fmt.Sprintf("flyout_settings_%s_%dpct.png", th.name, sc.pct)), img)
				if sc.pct == 200 && !th.light {
					exportPNG("settings.png", img)
				}
			})

			// 3) Taskbar Battery Widget (--demo)
			t.Run(fmt.Sprintf("taskbar_battery_%s_%dpct", th.name, sc.pct), func(t *testing.T) {
				tw := &TaskbarWidget{cfg: cfg, scale: sc.scale}
				wPx32, hPx32 := tw.computeSizeForScale(devs, false, sc.scale)
				wPx, hPx := int(wPx32), int(hPx32)
				c := newCanvas(0, wPx, hPx)
				if c == nil {
					t.Fatalf("newCanvas failed (%dx%d)", wPx, hPx)
				}
				defer c.Close()

				tw.renderToCanvasEx(c, devs, th.light, false, sc.scale, false)
				c.PremultiplyAlpha()
				img := compositeOverSolid(c, th.bg)
				assertImageNotBlank(t, "taskbar_battery", img)

				if prevBarW > 0 && wPx <= prevBarW {
					t.Errorf("expected monotonic taskbar width scaling: %d <= %d", wPx, prevBarW)
				}
				prevBarW = wPx

				compareOrUpdateGolden(t, filepath.Join(goldenDir, fmt.Sprintf("taskbar_battery_%s_%dpct.png", th.name, sc.pct)), img)
				if sc.pct == 200 && !th.light {
					exportPNG("taskbar-battery.png", img)
				}
			})

			// 4) Taskbar Media Widget (--demo)
			t.Run(fmt.Sprintf("taskbar_media_%s_%dpct", th.name, sc.pct), func(t *testing.T) {
				mw := &MediaWidget{scale: sc.scale}
				wPx32, hPx32 := mw.computeSizeForScale(false, sc.scale)
				wPx, hPx := int(wPx32), int(hPx32)
				c := newCanvas(0, wPx, hPx)
				if c == nil {
					t.Fatalf("newCanvas failed (%dx%d)", wPx, hPx)
				}
				defer c.Close()

				mw.renderToCanvasEx(c, sn, th.light, false, sc.scale, false, "")
				c.PremultiplyAlpha()
				img := compositeOverSolid(c, th.bg)
				assertImageNotBlank(t, "taskbar_media", img)

				if prevMediaW > 0 && wPx <= prevMediaW {
					t.Errorf("expected monotonic media width scaling: %d <= %d", wPx, prevMediaW)
				}
				prevMediaW = wPx

				compareOrUpdateGolden(t, filepath.Join(goldenDir, fmt.Sprintf("taskbar_media_%s_%dpct.png", th.name, sc.pct)), img)
				if sc.pct == 200 && !th.light {
					exportPNG("taskbar-media.png", img)
				}
			})

			// 5) Media Flyout + Audio Mixer (--demo)
			t.Run(fmt.Sprintf("media_flyout_%s_%dpct", th.name, sc.pct), func(t *testing.T) {
				mf := &MediaFlyout{scale: sc.scale, panelMode: mediaPanelMixer, eqTick: 3}
				hLog := mf.desiredHeight(sn)
				wPx := int(mediaFlyoutWidthLog * sc.scale)
				hPx := int(hLog * sc.scale)
				c := newCanvas(0, wPx, hPx)
				if c == nil {
					t.Fatalf("newCanvas failed (%dx%d)", wPx, hPx)
				}
				defer c.Close()

				mf.renderToCanvas(c, sn, devs, th.light)
				img := c.ToImage()
				assertImageNotBlank(t, "media_flyout", img)

				compareOrUpdateGolden(t, filepath.Join(goldenDir, fmt.Sprintf("media_flyout_%s_%dpct.png", th.name, sc.pct)), img)
				if sc.pct == 200 && !th.light {
					exportPNG("media-flyout.png", img)
				}
			})

			// 6) Device Details Flyout (Apple-style bar chart + unified matte telemetry strip)
			t.Run(fmt.Sprintf("flyout_detail_%s_%dpct", th.name, sc.pct), func(t *testing.T) {
				f := &Flyout{scale: sc.scale, cfg: cfg, themeOverride: th.name, expandedID: devs[0].ID}
				wPx := int(flyoutWidth * sc.scale)
				hPx := int(detailLogicalHeight * sc.scale)
				c := newCanvas(0, wPx, hPx)
				if c == nil {
					t.Fatalf("newCanvas failed (%dx%d)", wPx, hPx)
				}
				defer c.Close()

				f.renderToCanvas(c, devs, nowRef, th.light)
				img := c.ToImage()
				assertImageNotBlank(t, "flyout_detail", img)
				assertHitAreasInBounds(t, fmt.Sprintf("flyout_detail_%s_%d", th.name, sc.pct), f.hitAreas, float32(wPx), float32(hPx), false)

				compareOrUpdateGolden(t, filepath.Join(goldenDir, fmt.Sprintf("flyout_detail_%s_%dpct.png", th.name, sc.pct)), img)
			})

			// 7) Hardware Monitor Flyout (Apple-style bar charts across CPU/RAM/GPU)
			t.Run(fmt.Sprintf("hw_flyout_%s_%dpct", th.name, sc.pct), func(t *testing.T) {
				hwSn := hwmon.DemoSnapshot()
				hf := &HardwareFlyout{scale: sc.scale}
				hLog := hf.desiredLogicalHeight(hwSn)
				wPx := int(hwFlyoutWidthLog * sc.scale)
				hPx := int(hLog * sc.scale)
				c := newCanvas(0, wPx, hPx)
				if c == nil {
					t.Fatalf("newCanvas failed (%dx%d)", wPx, hPx)
				}
				defer c.Close()

				hf.renderToCanvas(c, hwSn, th.light)
				img := c.ToImage()
				assertImageNotBlank(t, "hw_flyout", img)
				assertHitAreasInBounds(t, fmt.Sprintf("hw_flyout_%s_%d", th.name, sc.pct), hf.hitAreas, float32(wPx), float32(hPx), false)

				compareOrUpdateGolden(t, filepath.Join(goldenDir, fmt.Sprintf("hw_flyout_%s_%dpct.png", th.name, sc.pct)), img)
			})
		}
	}
}
