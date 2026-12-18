//go:build windows

package ui

import (
	"testing"

	"vylt/internal/config"
	"vylt/internal/hwmon"
)

func TestUIATaskbarOccupiedSpansLiveProbe(t *testing.T) {
	bars := enumerateTaskbars()
	if len(bars) == 0 {
		t.Skip("no Windows taskbar detected in this session")
	}
	t0 := bars[0]
	scale := dpiScaleForHwnd(t0.Hwnd)
	bounds := probeTaskbarSafeBoundsEx(t0, int32(200*scale), scale, true)
	t.Logf("Live taskbar rc=%+v scale=%.2f trayLeft=%d centered=%v liveUIA=%v occupied=%+v",
		t0.TrayRc, scale, bounds.TrayLeft, bounds.Centered, bounds.LiveUIA, bounds.OccupiedSpans)
}

func TestFilterAndMergeTaskbarElementRects(t *testing.T) {
	trayRc := rect{Left: 0, Top: 1032, Right: 1920, Bottom: 1080}
	rects := []rect{
		// Full-bar container pane (must be ignored)
		{Left: 0, Top: 1032, Right: 1920, Bottom: 1080},
		// Widgets button on far left
		{Left: 12, Top: 1036, Right: 144, Bottom: 1076},
		// Centered Start + 5 app icons
		{Left: 806, Top: 1036, Right: 846, Bottom: 1076},
		{Left: 852, Top: 1036, Right: 892, Bottom: 1076},
		{Left: 898, Top: 1036, Right: 938, Bottom: 1076},
		{Left: 944, Top: 1036, Right: 984, Bottom: 1076},
		{Left: 990, Top: 1036, Right: 1030, Bottom: 1076},
		{Left: 1036, Top: 1036, Right: 1076, Bottom: 1076},
		// System tray clock (beyond trayLeft=1630, must be excluded from OccupiedSpans)
		{Left: 1830, Top: 1036, Right: 1912, Bottom: 1076},
	}

	spans := filterTaskbarElementRects(rects, trayRc, 1630, false, 1.0)
	if len(spans) != 2 {
		t.Fatalf("expected 2 merged spans (Widgets + Center Icons), got %d: %+v", len(spans), spans)
	}
	if spans[0] != (horizSpan{Left: 12, Right: 144}) {
		t.Fatalf("unexpected widgets span: %+v", spans[0])
	}
	if spans[1] != (horizSpan{Left: 806, Right: 1076}) {
		t.Fatalf("unexpected center icons span: %+v", spans[1])
	}
}

func TestHardExclusionPreventsPlacingOverTaskbarIcons(t *testing.T) {
	// Realistic 1920x1080 Windows 11 centered taskbar with icons at [806, 1115) and tray at 1630
	bounds := taskbarSafeBounds{
		MinX:          6,
		MaxX:          1622 - 220,
		TrayLeft:      1630,
		OccupiedSpans: []horizSpan{{Left: 806, Right: 1115}},
		LiveUIA:       true,
		Centered:      true,
	}

	// Attempt to drag a 220px widget into EVERY pixel across the taskbar:
	// it must NEVER overlap [806, 1115) (with 10px breathing gap).
	for rawX := int32(0); rawX <= 1600; rawX += 11 {
		pos := snapTaskbarDragMulti(rawX, 220, bounds, nil, 1.0)
		if !(pos+220+10 <= 806 || pos >= 1115+10) {
			t.Fatalf("rawX=%d landed at %d (span [%d,%d)) overlapping icons [806,1115)", rawX, pos, pos, pos+220)
		}
	}

	// Simulate opening new apps so icons expand right into [740, 1210):
	// a widget previously parked at x=1130 must automatically slide right to >= 1220!
	bounds.OccupiedSpans = []horizSpan{{Left: 740, Right: 1210}}
	adjusted := resolveNonOverlappingMulti(1130, 220, bounds.MinX, bounds.MaxX, bounds.allObstacles(nil), 10)
	if adjusted < 1210+10 {
		t.Fatalf("expected widget at 1130 to slide past expanded icons [740,1210), got %d", adjusted)
	}
}

func TestCrowdedFallbackMinimizesTotalOverlap(t *testing.T) {
	// Tight taskbar: icons occupy [300, 700), sibling occupies [710, 900), usable [6, 950)
	// Widget width = 260 cannot fit cleanly without overlapping something,
	// so it must pick [6, 266) (zero overlap with icons AND sibling!) or minimize icon overlap.
	obstacles := []horizSpan{
		{Left: 300, Right: 700}, // Windows icons (highest weight)
		{Left: 710, Right: 900}, // Vylt sibling
	}
	pos := resolveNonOverlappingMulti(500, 260, 6, 950-260, obstacles, 10)
	if pos+260+10 > 300 {
		t.Fatalf("expected widget to move to free left slot away from icons, got %d", pos)
	}

	// Even tighter: icons occupy [200, 700), sibling occupies [710, 900), widget width = 220 ->
	// no zero-overlap slot exists, must still avoid overlapping icons [200,700) as much as possible.
	posTight := resolveNonOverlappingMulti(400, 220, 6, 950-220, obstacles, 10)
	iconOverlap := func(p int32) int32 {
		lo := max(p, int32(200))
		hi := min(p+220, int32(700))
		if hi > lo {
			return hi - lo
		}
		return 0
	}
	if iconOverlap(posTight) >= 100 {
		t.Fatalf("expected crowded fallback to avoid Windows icons, got pos=%d (icon overlap=%d)", posTight, iconOverlap(posTight))
	}
}

func TestRelativeAnchorResilienceAcrossDPIAndResolution(t *testing.T) {
	// User drops widget 24px left of System Tray on 1080p @ 100% DPI
	b1080 := taskbarSafeBounds{MinX: 6, MaxX: 1622 - 200}
	anchor := encodeWidgetAnchor(b1080.MaxX-24, b1080, 1.0)
	if anchor.Side != "right" || anchor.OffsetLog != 24 {
		t.Fatalf("expected right anchor offset=24, got %+v", anchor)
	}

	// Switch to 2560x1440 @ 150% DPI: widget stays 36px (24 * 1.5) left of System Tray!
	b1440 := taskbarSafeBounds{MinX: 9, MaxX: 2150 - 300}
	resolved := resolveAnchoredPos("", anchor, true, 1398, true, b1440.MaxX, b1440, 1.5)
	want := b1440.MaxX - 36
	if resolved != want {
		t.Fatalf("expected DPI-scaled right-anchored pos %d, got %d", want, resolved)
	}

	// Presets override saved anchors cleanly
	if got := resolveAnchoredPos("left", anchor, true, 1398, true, b1440.MaxX, b1440, 1.5); got != b1440.MinX {
		t.Fatalf("expected preset 'left' -> %d, got %d", b1440.MinX, got)
	}
	if got := resolveAnchoredPos("right", anchor, true, 100, true, b1440.MinX, b1440, 1.5); got != b1440.MaxX {
		t.Fatalf("expected preset 'right' -> %d, got %d", b1440.MaxX, got)
	}
}

func TestAutoCompactWhenTaskbarSpaceIsTight(t *testing.T) {
	// Wide center icon group leaves only ~140px free on left and right
	boundsFull := taskbarSafeBounds{
		MinX:          6,
		MaxX:          1200 - 260,
		OccupiedSpans: []horizSpan{{Left: 160, Right: 1050}},
	}
	if hasCleanTaskbarSlot(260, boundsFull, nil, 10) {
		t.Fatal("expected 260px full widget NOT to have a clean slot")
	}

	boundsCompact := taskbarSafeBounds{
		MinX:          6,
		MaxX:          1200 - 110,
		OccupiedSpans: []horizSpan{{Left: 160, Right: 1050}},
	}
	if !hasCleanTaskbarSlot(110, boundsCompact, nil, 10) {
		t.Fatal("expected 110px compact widget to fit cleanly without overlapping icons")
	}
}

func TestHardwareTabularWidthNoJitter(t *testing.T) {
	target := taskbarTarget{
		Index:     1,
		IsPrimary: true,
		TrayRc:    rect{Left: 0, Top: 1032, Right: 1920, Bottom: 1080},
		MonRc:     rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080},
	}
	cfg := config.Default()
	w := &HardwareWidget{}

	snLow := hwmon.Snapshot{
		CPUPct: 4, HasCPUTemp: true, CPUTempC: 42,
		RAMPct: 9,
		HasGPU: true, GPUPct: 2, HasGPUTemp: true, GPUTempC: 39,
		HasVRAM: true, VRAMPct: 8,
		HasSSDTemp: true, SSDTempC: 34,
	}
	snMid := hwmon.Snapshot{
		CPUPct: 67, HasCPUTemp: true, CPUTempC: 71,
		RAMPct: 58,
		HasGPU: true, GPUPct: 84, HasGPUTemp: true, GPUTempC: 69,
		HasVRAM: true, VRAMPct: 72,
		HasSSDTemp: true, SSDTempC: 48,
	}

	w1, h1 := w.computeSizeForConfig(snLow, cfg, target, 1.0)
	w2, h2 := w.computeSizeForConfig(snMid, cfg, target, 1.0)
	if w1 != w2 || h1 != h2 {
		t.Fatalf("expected rock-steady tabular hardware widget size across 1-digit and 2-digit values: low=%dx%d mid=%dx%d", w1, h1, w2, h2)
	}
}

func TestPerMonitorFullscreenRectDetection(t *testing.T) {
	mon1 := rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	// Normal maximized window stops above taskbar (Bottom = 1032) -> NOT fullscreen
	maximized := rect{Left: -8, Top: -8, Right: 1928, Bottom: 1032}
	if isRectFullscreenOnMonitor(maximized, mon1) {
		t.Fatal("normal maximized window should not be treated as fullscreen")
	}
	// Borderless fullscreen game / YouTube fullscreen covers entire monitor -> fullscreen
	borderless := rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
	if !isRectFullscreenOnMonitor(borderless, mon1) {
		t.Fatal("borderless fullscreen window should be detected as fullscreen")
	}
}

func TestHardwareFlyoutHideReleasesBackbuf(t *testing.T) {
	c := newCanvas(0, 100, 100)
	if c == nil {
		t.Fatal("newCanvas failed")
	}
	f := &HardwareFlyout{hwnd: 1, backbuf: c}
	f.Hide()
	if f.backbuf != nil {
		t.Fatal("expected HardwareFlyout.Hide() to release backbuf")
	}
}
