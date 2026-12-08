//go:build windows

package ui

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"vylt/internal/battery"
)

func makeTestThumb(w, h int, fill color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, fill)
		}
	}
	return img
}

func TestExtractAlbumAccentAndCache(t *testing.T) {
	// Vibrant crimson/magenta cover with dark border should still pick the vibrant hue
	img := makeTestThumb(64, 64, color.NRGBA{18, 18, 22, 255})
	for y := 12; y < 52; y++ {
		for x := 12; x < 52; x++ {
			img.SetNRGBA(x, y, color.NRGBA{235, 58, 128, 255})
		}
	}

	col, ok := ExtractAlbumAccentCached("test-magenta-cover", img)
	if !ok {
		t.Fatal("expected vibrant accent extraction to succeed")
	}
	if col.R < 180 || col.G > 110 || col.B < 90 {
		t.Fatalf("expected magenta-ish color, got rgb(%d,%d,%d)", col.R, col.G, col.B)
	}

	// Second call hits cache
	col2, ok2 := ExtractAlbumAccentCached("test-magenta-cover", img)
	if !ok2 || col2 != col {
		t.Fatalf("expected cached result %v, got %v (ok=%v)", col, col2, ok2)
	}

	// Verify contrast tuning on dark & light surfaces
	darkAcc, darkOn := tuneAlbumAccent(rgb(40, 20, 120), false)
	if relativeLuminance(darkAcc) < 0.08 {
		t.Fatalf("expected lifted dark-surface accent, got rgb(%d,%d,%d)", darkAcc.R, darkAcc.G, darkAcc.B)
	}
	if darkOn.A != 255 {
		t.Fatalf("expected opaque onAccent color")
	}

	lightAcc, _ := tuneAlbumAccent(rgb(250, 240, 120), true)
	if relativeLuminance(lightAcc) > 0.65 {
		t.Fatalf("expected darkened light-surface accent, got rgb(%d,%d,%d)", lightAcc.R, lightAcc.G, lightAcc.B)
	}
}

func TestComputeMarqueeOffset(t *testing.T) {
	// No overflow -> always 0
	if got := computeMarqueeOffset(3.0, 0, 24); got != 0 {
		t.Fatalf("expected 0 when no overflow, got %v", got)
	}

	// During initial pause (0..1.8s) -> stays at 0
	if got := computeMarqueeOffset(1.0, 60, 24); got != 0 {
		t.Fatalf("expected 0 during initial pause, got %v", got)
	}

	// Mid-scroll (~1.8 + 1.25 = 3.05s for half of 60px @ 24px/s)
	mid := computeMarqueeOffset(3.05, 60, 24)
	if mid < 25 || mid > 35 {
		t.Fatalf("expected ~30px mid-scroll, got %v", mid)
	}

	// During end pause (1.8 + 2.5 = 4.3s..5.9s) -> clamped at full overflow
	end := computeMarqueeOffset(5.0, 60, 24)
	if end != 60 {
		t.Fatalf("expected 60px during end pause, got %v", end)
	}
}

func TestDrawTextAlphaMarqueeAndShimmer(t *testing.T) {
	c := newCanvas(0, 320, 80)
	if c == nil {
		t.Fatal("newCanvas failed")
	}
	defer c.Close()

	// Exercise marquee rendering on overflowing text
	fullW := c.DrawTextAlphaMarquee("Segoe UI", "Bohemian Rhapsody (Remastered 2011) - Queen Official Live Recording", 8, 8, 90, 20, 12, fwSemibold, rgb(248, 250, 252), 18.5, 10)
	if fullW <= 90 {
		t.Fatalf("expected long title to overflow 90px box, measured %v", fullW)
	}

	// Exercise charging shimmer across Nordic Dark and Light palettes
	for _, th := range []string{"dark", "light"} {
		pal := flyoutPaletteForTheme(th, th == "light", false)
		c.DrawThemedBatteryBarEx(10, 44, 180, 7, 68, pal.accent, pal.track, pal, false, false, true, false, 1.0, 0.32)
	}
}

func TestPlugInCelebrationDetection(t *testing.T) {
	w := &TaskbarWidget{scale: 2.0, animTick: 12}

	// 1) Initial snapshot seeds states without triggering celebration
	initial := []battery.DeviceBattery{
		{ID: "mouse-1", Name: "ATK A9", Type: battery.TypeMouse, Level: 42, State: battery.StateDischarging},
		{ID: "headset-1", Name: "MCHOSE V9", Type: battery.TypeHeadset, Level: 80, State: battery.StateCharging},
	}
	if w.detectPlugInTransition(initial) {
		t.Fatal("initial seed should not trigger plug-in celebration")
	}
	if p := w.celebrateProgress(time.Now()); p >= 0 {
		t.Fatalf("expected inactive celebration after seed, got %v", p)
	}

	// 2) Transition from discharging -> charging triggers celebration
	plugged := []battery.DeviceBattery{
		{ID: "mouse-1", Name: "ATK A9", Type: battery.TypeMouse, Level: 43, State: battery.StateCharging},
		{ID: "headset-1", Name: "MCHOSE V9", Type: battery.TypeHeadset, Level: 81, State: battery.StateCharging},
	}
	if !w.detectPlugInTransition(plugged) {
		t.Fatal("expected discharging -> charging transition to trigger celebration")
	}
	if p := w.celebrateProgress(time.Now()); p < 0 || p > 1 {
		t.Fatalf("expected active celebration progress in [0,1], got %v", p)
	}
	if w.celebrateDevID != "mouse-1" {
		t.Fatalf("expected celebrateDevID=mouse-1, got %q", w.celebrateDevID)
	}

	// 3) Staying charging does not re-trigger
	if w.detectPlugInTransition(plugged) {
		t.Fatal("continuing to charge should not re-trigger celebration")
	}

	// 4) Render taskbar widget during active charging pulse
	bw, bh := w.computeSizeMode(plugged, false)
	c := newCanvas(0, int(bw), int(bh))
	if c == nil {
		t.Fatal("newCanvas failed")
	}
	defer c.Close()
	w.renderToCanvas(c, plugged, false, false)
}

func TestTaskbarAntiCollisionAndSmartSnap(t *testing.T) {
	// 1920px taskbar with System Tray starting at x=1720
	bounds := taskbarSafeBounds{
		MinX:       6,
		MaxX:       1720 - 8 - 252, // 1460
		TrayLeft:   1720,
		CenterSpan: horizSpan{Left: 780, Right: 1140},
		Centered:   true,
	}
	// Battery bar sitting on the right at [1220, 1460)
	battSpan := horizSpan{Left: 1220, Right: 1460}

	// Overlapping candidate x=1200 (252px wide) must be pushed cleanly left of battery bar with 10px gap
	resolved := resolveNonOverlappingX(1200, 252, bounds.MinX, bounds.MaxX, battSpan, 10)
	if resolved+252+10 > battSpan.Left {
		t.Fatalf("expected non-overlapping X <= %d, got %d", battSpan.Left-252-10, resolved)
	}

	// Non-overlapping candidate on left (x=14) stays untouched
	if got := resolveNonOverlappingX(14, 252, bounds.MinX, bounds.MaxX, battSpan, 10); got != 14 {
		t.Fatalf("expected untouched X=14, got %d", got)
	}

	// Magnetic snap near left edge (x=14 within 12px of MinX=6) -> snaps cleanly to 6
	if got := snapTaskbarDragX(14, 252, bounds, battSpan, 1.0); got != bounds.MinX {
		t.Fatalf("expected magnetic snap to MinX=%d, got %d", bounds.MinX, got)
	}

	// Magnetic snap near sibling left edge (1220 - 10 - 252 = 958; dragging to 950 snaps to 958)
	wantSibLeft := battSpan.Left - 10 - 252
	if got := snapTaskbarDragX(wantSibLeft-7, 252, bounds, battSpan, 1.0); got != wantSibLeft {
		t.Fatalf("expected magnetic snap beside sibling at %d, got %d", wantSibLeft, got)
	}

	// Dragging past right edge clamps cleanly before System Tray AND avoids overlapping sibling
	gotRight := snapTaskbarDragX(1850, 252, bounds, battSpan, 1.0)
	if gotRight > bounds.MaxX {
		t.Fatalf("expected clamped <= %d, got %d", bounds.MaxX, gotRight)
	}
	if gotRight+252+10 > battSpan.Left && gotRight < battSpan.Right+10 {
		t.Fatalf("dragged widget overlapped sibling span [%d,%d) at x=%d", battSpan.Left, battSpan.Right, gotRight)
	}
}

func TestComputeFlyoutPositionAnchoring(t *testing.T) {
	wa := rect{Left: 0, Top: 0, Right: 1920, Bottom: 1032}
	const w, h int32 = 364, 448

	// 1) Anchored near left side of taskbar (e.g. widget next to media widget): clamps cleanly to left margin
	xLeft, yLeft := computeFlyoutPosition(wa, w, h, 1.0, true, 90, 1036)
	if xLeft != 12 {
		t.Fatalf("expected left-anchored flyout x=12, got %d", xLeft)
	}
	if yLeft != wa.Bottom-12-h {
		t.Fatalf("expected bottom-clamped y=%d, got %d", wa.Bottom-12-h, yLeft)
	}

	// 2) Anchored at middle-left of taskbar: centered directly above widget anchorX
	xMid, yMid := computeFlyoutPosition(wa, w, h, 1.0, true, 420, 1036)
	if wantX := int32(420 - w/2); xMid != wantX {
		t.Fatalf("expected centered x=%d, got %d", wantX, xMid)
	}
	if yMid != wa.Bottom-12-h {
		t.Fatalf("expected y=%d, got %d", wa.Bottom-12-h, yMid)
	}

	// 3) Anchored near right edge: clamps cleanly to right margin
	xRight, _ := computeFlyoutPosition(wa, w, h, 1.0, true, 1860, 1036)
	if wantX := wa.Right - 12 - w; xRight != wantX {
		t.Fatalf("expected right-clamped x=%d, got %d", wantX, xRight)
	}

	// 4) Unanchored (e.g. opened from system tray icon): opens in bottom-right corner
	xTray, yTray := computeFlyoutPosition(wa, w, h, 1.0, false, 90, 1036)
	if wantX := wa.Right - w - 12; xTray != wantX {
		t.Fatalf("expected tray-anchored x=%d, got %d", wantX, xTray)
	}
	if wantY := wa.Bottom - h - 12; yTray != wantY {
		t.Fatalf("expected tray-anchored y=%d, got %d", wantY, yTray)
	}

	// 5) TaskbarWidget.AnchorForMonitor returns center X and top Y for matching monitor
	tw := &TaskbarWidget{
		hwnd:     1,
		enabled:  true,
		monitorH: 100,
		curX:     40,
		curY:     1036,
		curW:     120,
		peers: []*widgetPeer{
			{hwnd: 2, monitorH: 200, curX: 2020, curY: 1036, curW: 100},
		},
	}
	if ax, ay, mon, ok := tw.AnchorForMonitor(100); !ok || ax != 100 || ay != 1036 || mon != 100 {
		t.Fatalf("unexpected primary anchor: (%d,%d,%d,%v)", ax, ay, mon, ok)
	}
	if ax, ay, mon, ok := tw.AnchorForMonitor(200); !ok || ax != 2070 || ay != 1036 || mon != 200 {
		t.Fatalf("unexpected peer anchor: (%d,%d,%d,%v)", ax, ay, mon, ok)
	}
}

func TestTaskbarChargingBadgeNoOverlap(t *testing.T) {
	devs := []battery.DeviceBattery{
		{ID: "pad-100-chg", Name: "DualSense", Type: battery.TypeGamepad, Level: 100, LastKnown: 100, State: battery.StateCharging},
		{ID: "mouse-100-full", Name: "ATK A9", Type: battery.TypeMouse, Level: 100, LastKnown: 100, State: battery.StateFull},
		{ID: "headset-82-chg", Name: "MCHOSE V9", Type: battery.TypeHeadset, Level: 82, LastKnown: 82, State: battery.StateCharging},
		{ID: "kb-7-dis", Name: "Keychron", Type: battery.TypeKeyboard, Level: 7, LastKnown: 7, State: battery.StateDischarging},
	}

	tw := &TaskbarWidget{}
	for _, s := range []float32{1.0, 1.25, 1.5, 2.0} {
		w, h := tw.computeSizeForScale(devs, false, s)
		c := newCanvas(0, int(w), int(h))
		if c == nil {
			t.Fatalf("newCanvas failed at scale %.2f", s)
		}
		tw.renderToCanvasEx(c, devs, false, false, s, false)

		curX := (6 + 20 + 10) * s
		for _, dev := range devs {
			itemW := taskbarItemWidthLog(dev) * s
			pctTxt := "100%"
			if dev.Level == 82 {
				pctTxt = "82%"
			} else if dev.Level == 7 {
				pctTxt = "7%"
			}
			txtX := curX + (taskbarIconBoxLog+taskbarIconGapLog)*s
			txtW := c.MeasureUIText(pctTxt, 12.2*s, fwSemibold)
			hasBadge := dev.State == battery.StateCharging || dev.State == battery.StateFull
			if hasBadge {
				badgeX := txtX + txtW + taskbarBadgeGapLog*s
				if badgeX < txtX+txtW+2*s {
					t.Fatalf("scale=%.2f dev=%s: badgeX=%.1f overlaps text end=%.1f", s, dev.ID, badgeX, txtX+txtW)
				}
				if badgeX+taskbarBadgeWLog*s > curX+itemW+0.5 {
					t.Fatalf("scale=%.2f dev=%s: badge right=%.1f exceeds slot right=%.1f (txtW=%.1f itemW=%.1f)",
						s, dev.ID, badgeX+taskbarBadgeWLog*s, curX+itemW, txtW, itemW)
				}
			}
			if curX+itemW > float32(w) {
				t.Fatalf("scale=%.2f dev=%s: slot right=%.1f exceeds canvas width=%d", s, dev.ID, curX+itemW, w)
			}
			curX += itemW + taskbarItemGapLog*s
		}
		if s == 1.5 {
			if previewDir := os.Getenv("PREVIEW_DIR"); previewDir != "" {
				bg := newCanvas(0, int(w)+24, int(h)+16)
				if bg != nil {
					bg.Clear(rgb(28, 28, 30))
					for py := 0; py < int(h); py++ {
						for px := 0; px < int(w); px++ {
							off := (py*int(w) + px) * 4
							a := c.pixels[off+3]
							if a > 0 {
								bg.blendPixel(px+12, py+8, rgba{R: c.pixels[off+2], G: c.pixels[off+1], B: c.pixels[off], A: 255}, float32(a)/255.0)
							}
						}
					}
					savePNG(t, filepath.Join(previewDir, "taskbar_100_charging_fix.png"), bg)
					bg.Close()
				}
			}
		}
		c.Close()
	}
}
