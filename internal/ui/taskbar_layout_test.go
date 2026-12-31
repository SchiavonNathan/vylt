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

func makeTestBounds(minX, usableRight, extent int32, occupied []horizSpan) taskbarSafeBounds {
	maxX := usableRight - extent
	if maxX < minX {
		maxX = minX
	}
	return taskbarSafeBounds{
		MinX:          minX,
		MaxX:          maxX,
		UsableRight:   usableRight,
		OccupiedSpans: occupied,
		LiveUIA:       true,
		Centered:      true,
	}
}

func TestComputeOSFreeZonesAndPreferredZoneSelection(t *testing.T) {
	// Widgets button [12,144), tiny sliver [154,170) before another OS control [180,220), center icons [784,1137)
	occ := []horizSpan{
		{Left: 12, Right: 144},
		{Left: 180, Right: 220},
		{Left: 784, Right: 1137},
	}
	zones := computeOSFreeZones(6, 1654, occ, 10)
	if len(zones) != 3 {
		t.Fatalf("expected 3 free zones, got %d: %+v", len(zones), zones)
	}
	if zones[0] != (horizSpan{Left: 154, Right: 170}) ||
		zones[1] != (horizSpan{Left: 230, Right: 774}) ||
		zones[2] != (horizSpan{Left: 1147, Right: 1654}) {
		t.Fatalf("unexpected free zones: %+v", zones)
	}

	// Left-side widget with minExtent=168 must skip the 16px sliver [154,170) and pick [230,774)
	zLeft, ok := selectPreferredOSZone(zones, 140, 168)
	if !ok || zLeft != (horizSpan{Left: 230, Right: 774}) {
		t.Fatalf("expected left preferred zone [230,774), got %+v (ok=%v)", zLeft, ok)
	}
	// Right-side widget picks [1147,1654)
	zRight, ok := selectPreferredOSZone(zones, 1500, 192)
	if !ok || zRight != (horizSpan{Left: 1147, Right: 1654}) {
		t.Fatalf("expected right preferred zone [1147,1654), got %+v (ok=%v)", zRight, ok)
	}
}

func TestPeripheralCountChangesNeverSwapOrFlingWidgets(t *testing.T) {
	// Realistic 1920x1080 Windows 11 centered taskbar:
	// Widgets button [12, 144), centered icons [784, 1137), tray at 1662 (usableRight = 1654).
	// Left zone = [154, 774) (620px), Right zone = [1147, 1654) (507px).
	const (
		minX        int32 = 6
		usableRight int32 = 1654
		gap         int32 = 10
	)
	occ := []horizSpan{
		{Left: 12, Right: 144},
		{Left: 784, Right: 1137},
	}

	type widgetSpec struct {
		key      string
		fullW    int32
		compactW int32
		defRight bool
	}
	type placed struct {
		span     horizSpan
		autoComp bool
	}

	layoutAll := func(battW int32, order []string, prev map[string]placed) map[string]placed {
		specs := map[string]widgetSpec{
			"battery":  {key: "battery", fullW: battW, compactW: 80, defRight: true},
			"hardware": {key: "hardware", fullW: 383, compactW: 192, defRight: true},
			"media":    {key: "media", fullW: 252, compactW: 168, defRight: false},
			"study":    {key: "study", fullW: 138, compactW: 82, defRight: false},
			"github":   {key: "github", fullW: 94, compactW: 64, defRight: false},
		}
		state := make(map[string]placed, len(specs))
		for k, v := range prev {
			state[k] = v
		}
		for _, k := range order {
			sp := specs[k]
			myRank := widgetLayoutPriority(k)
			var higher []horizSpan
			for okKey, pl := range state {
				if okKey != k && widgetLayoutPriority(okKey) < myRank && pl.span.valid() {
					higher = append(higher, pl.span)
				}
			}
			bFull := makeTestBounds(minX, usableRight, sp.fullW, occ)
			bComp := makeTestBounds(minX, usableRight, sp.compactW, occ)
			defFull := bFull.MinX
			defComp := bComp.MinX
			if sp.defRight {
				defFull = bFull.MaxX
				defComp = bComp.MaxX
			}
			pos, ext, autoComp := resolveTaskbarAxisPlacement(
				sp.fullW, sp.compactW, true,
				bFull, bComp,
				defFull, defComp,
				"", -1, false,
				config.WidgetAnchor{}, false,
				higher, 1.0,
			)
			state[k] = placed{span: horizSpan{Left: pos, Right: pos + ext}, autoComp: autoComp}
		}
		return state
	}

	priorityOrder := []string{"battery", "hardware", "media", "study", "github"}
	reverseOrder := []string{"github", "study", "media", "hardware", "battery"}
	pingPongOrder := []string{"battery", "hardware", "battery", "hardware", "media", "study", "github"}

	// Simulate peripherals connecting and disconnecting: 0 -> 1 -> 2 -> 3 -> 4 -> 2 -> 1 -> 3 -> 0 -> 4
	battWidths := []int32{60, 98, 156, 214, 272, 156, 98, 214, 60, 272}
	state := make(map[string]placed)

	for step, bw := range battWidths {
		state = layoutAll(bw, priorityOrder, state)

		batt := state["battery"]
		hw := state["hardware"]
		med := state["media"]
		stu := state["study"]
		gh := state["github"]

		// 1. Battery MUST stay right-most in right zone, hugging right edge
		if batt.span.Right != usableRight || batt.span.Left < 1147 {
			t.Fatalf("step %d (battW=%d): battery left right-edge slot: %+v", step, bw, batt.span)
		}
		// 2. Hardware MUST stay in right zone to the LEFT of Battery (never flung to left side, never swapped!)
		if hw.span.Left < 1147 || hw.span.Right+gap > batt.span.Left {
			t.Fatalf("step %d (battW=%d): hardware %+v swapped or flung out of right zone (battery=%+v)", step, bw, hw.span, batt.span)
		}
		// 3. Hardware should be full for 0..1 peripherals (bw<=98) and auto-compact in place for 2..4 peripherals (bw>=156)
		wantHwComp := bw >= 156
		if hw.autoComp != wantHwComp {
			t.Fatalf("step %d (battW=%d): hardware autoComp=%v, want %v (hw=%+v)", step, bw, hw.autoComp, wantHwComp, hw.span)
		}
		// 4. Left-side widgets MUST stay in left zone in strict order Media < Study < GitHub
		if med.span.Left < 154 || med.span.Right+gap > stu.span.Left || stu.span.Right+gap > gh.span.Left || gh.span.Right > 774 {
			t.Fatalf("step %d (battW=%d): left widgets disrupted: media=%+v study=%+v github=%+v", step, bw, med.span, stu.span, gh.span)
		}

		// 5. Idempotency under arbitrary / reversed timer orders (ZERO oscillation!)
		for _, ord := range [][]string{reverseOrder, pingPongOrder, priorityOrder} {
			next := layoutAll(bw, ord, state)
			for _, k := range priorityOrder {
				if next[k] != state[k] {
					t.Fatalf("step %d (battW=%d): oscillation detected for %s under order %v: %+v -> %+v",
						step, bw, k, ord, state[k], next[k])
				}
			}
		}
	}
}

func TestCustomAnchoredOrderPreservedAcrossPeripheralResize(t *testing.T) {
	// User explicitly placed Hardware hugging System Tray (OffsetLog=0) and Battery to its left (OffsetLog=393)
	const (
		minX        int32 = 6
		usableRight int32 = 1654
		gap         int32 = 10
	)
	occ := []horizSpan{{Left: 784, Right: 1137}}
	battAnchor := config.WidgetAnchor{Side: "right", OffsetLog: 393}
	hwAnchor := config.WidgetAnchor{Side: "right", OffsetLog: 0}

	for _, battW := range []int32{98, 156, 214, 98} {
		bBattFull := makeTestBounds(minX, usableRight, battW, occ)
		bBattComp := makeTestBounds(minX, usableRight, 80, occ)
		bPos, bExt, _ := resolveTaskbarAxisPlacement(
			battW, 80, true,
			bBattFull, bBattComp,
			bBattFull.MaxX, bBattComp.MaxX,
			"", -1, false,
			battAnchor, true,
			nil, 1.0,
		)
		battSpan := horizSpan{Left: bPos, Right: bPos + bExt}

		bHwFull := makeTestBounds(minX, usableRight, 383, occ)
		bHwComp := makeTestBounds(minX, usableRight, 192, occ)
		hPos, hExt, _ := resolveTaskbarAxisPlacement(
			383, 192, true,
			bHwFull, bHwComp,
			bHwFull.MaxX, bHwComp.MaxX,
			"", -1, false,
			hwAnchor, true,
			[]horizSpan{battSpan}, 1.0,
		)
		hwSpan := horizSpan{Left: hPos, Right: hPos + hExt}

		// Both must stay in the right zone [1147, 1654) and keep order Battery < Hardware without overlapping!
		if battSpan.Left < 1147 || hwSpan.Left < 1147 {
			t.Fatalf("battW=%d: widget left right zone: batt=%+v hw=%+v", battW, battSpan, hwSpan)
		}
		if battSpan.Right+gap > hwSpan.Left {
			t.Fatalf("battW=%d: order broken or overlap: batt=%+v hw=%+v", battW, battSpan, hwSpan)
		}
	}
}

func TestFallbackAcrossIconsOnlyWhenPreferredZoneCannotFitCompact(t *testing.T) {
	// Very crowded right zone: centered icons extend to 1450 -> right zone [1460, 1654) = 194px.
	// Battery (156px) occupies [1498, 1654), leaving only 28px in right zone — even compact Hardware (192px) cannot fit.
	// Hardware should then cleanly fall back to the left zone [6, 774) without overlapping icons or Battery.
	const (
		minX        int32 = 6
		usableRight int32 = 1654
		gap         int32 = 10
	)
	occ := []horizSpan{{Left: 784, Right: 1450}}
	battSpan := horizSpan{Left: 1498, Right: 1654}

	bHwFull := makeTestBounds(minX, usableRight, 383, occ)
	bHwComp := makeTestBounds(minX, usableRight, 192, occ)
	hPos, hExt, autoComp := resolveTaskbarAxisPlacement(
		383, 192, true,
		bHwFull, bHwComp,
		bHwFull.MaxX, bHwComp.MaxX,
		"", -1, false,
		config.WidgetAnchor{}, false,
		[]horizSpan{battSpan}, 1.0,
	)
	if autoComp {
		t.Fatalf("expected full Hardware (383px) to fit in left fallback zone, got autoComp=true (pos=%d ext=%d)", hPos, hExt)
	}
	if hPos+hExt+gap > 784 {
		t.Fatalf("expected fallback Hardware to sit cleanly left of icons [784,1450), got [%d,%d)", hPos, hPos+hExt)
	}
}
