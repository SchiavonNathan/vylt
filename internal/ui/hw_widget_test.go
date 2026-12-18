//go:build windows

package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"vylt/internal/config"
	"vylt/internal/hwmon"
	"vylt/internal/i18n"
)

func TestHardwareTaskbarWidgetAndFlyoutRender(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	sn := hwmon.DemoSnapshot()
	cfg := config.Default()

	// 1. Horizontal taskbar bar (Dark + Light, Normal + Thermal Hot)
	w := &HardwareWidget{}
	target := taskbarTarget{
		Index:     1,
		IsPrimary: true,
		TrayRc:    rect{Left: 0, Top: 1032, Right: 1920, Bottom: 1080},
		MonRc:     rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080},
	}

	bw, bh := w.computeSizeForTarget(sn, target, 1.5)
	if bw <= 150 || bh <= 20 {
		t.Fatalf("unexpected hardware bar size: %dx%d", bw, bh)
	}

	cDark := newCanvas(0, int(bw), int(bh))
	if cDark == nil {
		t.Fatal("newCanvas failed")
	}
	defer cDark.Close()
	slots := renderHardwareTaskbarToCanvas(cDark, sn, cfg, false, 1.5, true, "cpu", false)
	if len(slots) != 5 {
		t.Fatalf("expected 5 hardware metric slots (cpu, ram, gpu, vram, ssd), got %d", len(slots))
	}
	if hit := hitTestHwMetric(slots, slots[2].rect.X+4, slots[2].rect.Y+4); hit != "gpu" {
		t.Fatalf("expected hitTest 'gpu', got %q", hit)
	}
	cDark.PremultiplyAlpha()
	barDarkImg := compositeOverSolid(cDark, rgb(20, 22, 26))
	assertImageNotBlank(t, "hw_bar_dark", barDarkImg)

	cLight := newCanvas(0, int(bw), int(bh))
	defer cLight.Close()
	renderHardwareTaskbarToCanvas(cLight, sn, cfg, true, 1.5, true, "gpu", false)
	cLight.PremultiplyAlpha()
	barLightImg := compositeOverSolid(cLight, rgb(238, 240, 244))
	assertImageNotBlank(t, "hw_bar_light", barLightImg)

	// 2. Compact mode hides VRAM & SSD & temps
	cfgCompact := cfg
	cfgCompact.HardwareCompact = true
	compactSlots := buildHwSlots(sn, cfgCompact)
	if len(compactSlots) != 3 {
		t.Fatalf("expected 3 slots in compact mode (cpu, ram, gpu), got %d", len(compactSlots))
	}
	if compactSlots[0].hasTemp {
		t.Fatalf("compact mode should omit inline temps")
	}

	// 3. Hardware Flyout (Dark & Light)
	f := &HardwareFlyout{scale: 1.5}
	fW := int(hwFlyoutWidthLog * 1.5)
	fH := int(f.desiredLogicalHeight(sn) * 1.5)
	cFlyDark := newCanvas(0, fW, fH)
	defer cFlyDark.Close()
	f.renderToCanvas(cFlyDark, sn, false)
	assertHitAreasInBounds(t, "hw_flyout_dark", f.hitAreas, float32(fW), float32(fH), false)
	assertImageNotBlank(t, "hw_flyout_dark", cFlyDark.ToImage())

	cFlyLight := newCanvas(0, fW, fH)
	defer cFlyLight.Close()
	f.renderToCanvas(cFlyLight, sn, true)
	assertHitAreasInBounds(t, "hw_flyout_light", f.hitAreas, float32(fW), float32(fH), false)
	assertImageNotBlank(t, "hw_flyout_light", cFlyLight.ToImage())

	// 4. Optional preview export when VYLT_HW_PREVIEW_DIR is set
	if outDir := os.Getenv("VYLT_HW_PREVIEW_DIR"); outDir != "" {
		_ = os.MkdirAll(outDir, 0o755)
		if fd, err := os.Create(filepath.Join(outDir, "hw_bar_dark.png")); err == nil {
			_ = png.Encode(fd, barDarkImg)
			_ = fd.Close()
		}
		if fd, err := os.Create(filepath.Join(outDir, "hw_bar_light.png")); err == nil {
			_ = png.Encode(fd, barLightImg)
			_ = fd.Close()
		}
		if fd, err := os.Create(filepath.Join(outDir, "hw_flyout_dark.png")); err == nil {
			_ = png.Encode(fd, cFlyDark.ToImage())
			_ = fd.Close()
		}
		if fd, err := os.Create(filepath.Join(outDir, "hw_flyout_light.png")); err == nil {
			_ = png.Encode(fd, cFlyLight.ToImage())
			_ = fd.Close()
		}
	}
}

func TestHardwareMultiWidgetAntiCollision(t *testing.T) {
	// Battery occupies [1580, 1740), Media occupies [14, 266)
	sibs := []horizSpan{
		{Left: 1580, Right: 1740},
		{Left: 14, Right: 266},
	}
	// Hardware widget (width 300) wants to anchor near right edge (1440):
	// should slide cleanly to 1580 - 10 - 300 = 1270 without overlapping Battery!
	pos := resolveNonOverlappingMulti(1440, 300, 6, 1740-300, sibs, 10)
	if pos+300+10 > 1580 {
		t.Fatalf("hardware widget at %d overlaps battery span [1580,1740)", pos)
	}
	if pos < 266+10 {
		t.Fatalf("hardware widget at %d overlaps media span [14,266)", pos)
	}
}

func TestHardwareSettingsHits(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	cfg := config.Default()
	f := &Flyout{scale: 1.0, settingsMode: true, settingsTab: settingsTabGeneral}
	hLog, maxScroll := settingsDesiredHeight(settingsTabGeneral, false, 0)
	if maxScroll <= 0 {
		t.Fatalf("expected scrollable General tab with Hardware section, got maxScroll=%.1f", maxScroll)
	}
	f.scrollY = maxScroll
	f.maxScrollY = maxScroll
	c := newCanvas(0, int(flyoutWidth), int(hLog))
	defer c.Close()
	f.renderSettingsToCanvas(c, cfg, true, nil, false)
	seen := make(map[string]bool)
	for _, ha := range f.hitAreas {
		seen[ha.ID] = true
	}
	for _, want := range []string{"cfg:hwbar", "cfg:hwtemps", "cfg:hwpolldec", "cfg:hwpollinc"} {
		if !seen[want] {
			t.Fatalf("scrolled General tab missing %q", want)
		}
	}
}
