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
	"vylt/internal/config"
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

		curX := (taskbarPadXLog + taskbarLogoSzLog + taskbarSepPreLog + 1 + taskbarSepPostLog) * s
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

func TestDetectTaskbarEdgeAndVerticalLayout(t *testing.T) {
	mon := rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}

	cases := []struct {
		name string
		tray rect
		want taskbarEdge
	}{
		{"bottom", rect{Left: 0, Top: 1032, Right: 1920, Bottom: 1080}, taskbarEdgeBottom},
		{"top", rect{Left: 0, Top: 0, Right: 1920, Bottom: 48}, taskbarEdgeTop},
		{"left", rect{Left: 0, Top: 0, Right: 62, Bottom: 1080}, taskbarEdgeLeft},
		{"right", rect{Left: 1858, Top: 0, Right: 1920, Bottom: 1080}, taskbarEdgeRight},
	}
	for _, tc := range cases {
		got := detectTaskbarEdge(tc.tray, mon)
		if got != tc.want {
			t.Fatalf("%s: detectTaskbarEdge = %v, want %v", tc.name, got, tc.want)
		}
	}

	devs := []battery.DeviceBattery{
		{ID: "m1", Name: "ATK A9", Type: battery.TypeMouse, Level: 84, LastKnown: 84, State: battery.StateDischarging},
		{ID: "h1", Name: "MCHOSE V9", Type: battery.TypeHeadset, Level: 100, LastKnown: 100, State: battery.StateCharging},
		{ID: "k1", Name: "Aula F75", Type: battery.TypeKeyboard, Level: 45, LastKnown: 45, State: battery.StateDischarging},
	}

	leftBar := taskbarTarget{
		Index:     1,
		IsPrimary: true,
		TrayRc:    rect{Left: 0, Top: 0, Right: 62, Bottom: 1080},
		MonRc:     mon,
	}
	rightBar := taskbarTarget{
		Index:     1,
		IsPrimary: true,
		TrayRc:    rect{Left: 1858, Top: 0, Right: 1920, Bottom: 1080},
		MonRc:     mon,
	}

	tw := &TaskbarWidget{scale: 1.0}
	for _, tb := range []taskbarTarget{leftBar, rightBar} {
		bw, bh := tw.computeSizeForTarget(devs, false, tb, 1.0)
		trayW := tb.TrayRc.Right - tb.TrayRc.Left
		if bw <= 0 || bw > trayW {
			t.Fatalf("vertical battery bar width %d out of taskbar width %d", bw, trayW)
		}
		if bh < 80 {
			t.Fatalf("expected stacked vertical battery bar height >= 80, got %d", bh)
		}
		x, y := computeWidgetXY(tb, bw, bh, 1.0, -1, false)
		if x < tb.TrayRc.Left || x+bw > tb.TrayRc.Right {
			t.Fatalf("vertical battery bar x=[%d,%d] overflows taskbar [%d,%d]", x, x+bw, tb.TrayRc.Left, tb.TrayRc.Right)
		}
		if y < tb.TrayRc.Top || y+bh > tb.TrayRc.Bottom {
			t.Fatalf("vertical battery bar y=[%d,%d] overflows taskbar [%d,%d]", y, y+bh, tb.TrayRc.Top, tb.TrayRc.Bottom)
		}

		// Headless render in both normal and compact vertical modes
		c := newCanvas(0, int(bw), int(bh))
		if c == nil {
			t.Fatal("newCanvas failed for vertical battery widget")
		}
		tw.renderToCanvasOriented(c, devs, false, false, 1.0, true, true)
		c.Close()

		cbw, cbh := tw.computeSizeForTarget(devs, true, tb, 1.0)
		cc := newCanvas(0, int(cbw), int(cbh))
		if cc == nil {
			t.Fatal("newCanvas failed for compact vertical battery widget")
		}
		tw.renderToCanvasOriented(cc, devs, true, true, 1.0, false, true)
		cc.Close()
	}

	// Vertical MediaWidget sizing, placement, button hit-testing, and rendering
	mw := &MediaWidget{scale: 1.0}
	for _, tb := range []taskbarTarget{leftBar, rightBar} {
		w, h := mw.computeSizeForTarget(false, tb, 1.0)
		trayW := tb.TrayRc.Right - tb.TrayRc.Left
		if w <= 0 || w > trayW {
			t.Fatalf("vertical media bar width %d out of taskbar width %d", w, trayW)
		}
		x, y := computeMediaWidgetXY(tb, w, h, 1.0, -1, false)
		if x < tb.TrayRc.Left || x+w > tb.TrayRc.Right {
			t.Fatalf("vertical media bar x=[%d,%d] overflows taskbar [%d,%d]", x, x+w, tb.TrayRc.Left, tb.TrayRc.Right)
		}
		if y < tb.TrayRc.Top || y+h > tb.TrayRc.Bottom {
			t.Fatalf("vertical media bar y=[%d,%d] overflows taskbar [%d,%d]", y, y+h, tb.TrayRc.Top, tb.TrayRc.Bottom)
		}

		prevR, playR, nextR := mw.buttonRectsOriented(float32(w), float32(h), 1.0, false, true)
		if got := mw.hitTestBtnOriented(playR.X+playR.W/2, playR.Y+playR.H/2, float32(w), float32(h), 1.0, false, true); got != "play" {
			t.Fatalf("vertical media play hit-test = %q, want play", got)
		}
		if got := mw.hitTestBtnOriented(prevR.X+prevR.W/2, prevR.Y+prevR.H/2, float32(w), float32(h), 1.0, false, true); got != "prev" {
			t.Fatalf("vertical media prev hit-test = %q, want prev", got)
		}
		if got := mw.hitTestBtnOriented(nextR.X+nextR.W/2, nextR.Y+nextR.H/2, float32(w), float32(h), 1.0, false, true); got != "next" {
			t.Fatalf("vertical media next hit-test = %q, want next", got)
		}
	}

	// Edge-aware flyout positioning for Left, Right, and Top taskbars
	waLeft := rect{Left: 62, Top: 0, Right: 1920, Bottom: 1080}
	fxL, fyL := computeFlyoutPosition(waLeft, 364, 448, 1.0, true, 59, 600)
	if fxL < waLeft.Left+12 {
		t.Fatalf("left taskbar flyout x=%d overlapped left taskbar (wa.Left=%d)", fxL, waLeft.Left)
	}
	if fyL < waLeft.Top+12 || fyL+448 > waLeft.Bottom-12 {
		t.Fatalf("left taskbar flyout y=%d out of vertical bounds", fyL)
	}

	waRight := rect{Left: 0, Top: 0, Right: 1858, Bottom: 1080}
	fxR, _ := computeFlyoutPosition(waRight, 364, 448, 1.0, true, 1861, 600)
	if fxR+364 > waRight.Right-12 {
		t.Fatalf("right taskbar flyout right=%d overlapped right taskbar (wa.Right=%d)", fxR+364, waRight.Right)
	}

	waTop := rect{Left: 0, Top: 48, Right: 1920, Bottom: 1080}
	_, fyT := computeFlyoutPosition(waTop, 364, 448, 1.0, true, 1500, 44)
	if fyT < waTop.Top+10 {
		t.Fatalf("top taskbar flyout y=%d overlapped top taskbar (wa.Top=%d)", fyT, waTop.Top)
	}
}

func TestTaskbarBrandBadgeLayoutAndRender(t *testing.T) {
	cfg := &config.Store{}
	_ = cfg.SetTaskbarBrandBadge(true)
	_ = cfg.SetCustomBrand("unknown-1", "none")

	devs := []battery.DeviceBattery{
		{ID: "mouse-1", Name: "Logitech G Pro X Superlight", Type: battery.TypeMouse, Level: 80, LastKnown: 80, State: battery.StateDischarging},
		{ID: "headset-1", Name: "HyperX Cloud III Wireless", Type: battery.TypeHeadset, Level: 100, LastKnown: 100, State: battery.StateFull},
		{ID: "kb-1", Name: "Razer BlackWidow", Type: battery.TypeKeyboard, Level: 64, LastKnown: 64, State: battery.StateCharging},
		{ID: "unknown-1", Name: "Generic Mouse", Type: battery.TypeMouse, Level: 55, LastKnown: 55, State: battery.StateDischarging},
	}

	twOff := &TaskbarWidget{}
	twOn := &TaskbarWidget{cfg: cfg}

	// Known brands add positive extra width; "none"/unknown adds zero
	if twOn.itemBrandExtraW(devs[0]) <= 0 {
		t.Fatalf("expected positive brand extra width for Logitech, got %v", twOn.itemBrandExtraW(devs[0]))
	}
	if twOn.itemBrandExtraW(devs[1]) <= 0 {
		t.Fatalf("expected positive brand extra width for HyperX wordmark, got %v", twOn.itemBrandExtraW(devs[1]))
	}
	if twOn.itemBrandExtraW(devs[3]) != 0 {
		t.Fatalf("expected 0 brand extra width when brand is none, got %v", twOn.itemBrandExtraW(devs[3]))
	}

	wOff, _ := twOff.computeSizeForScale(devs, false, 1.0)
	wOn, _ := twOn.computeSizeForScale(devs, false, 1.0)
	if wOn <= wOff {
		t.Fatalf("expected taskbar width with brand badges (%d) > without (%d)", wOn, wOff)
	}

	for _, s := range []float32{1.0, 1.25, 1.5, 2.0} {
		w, h := twOn.computeSizeForScale(devs, false, s)
		for _, light := range []bool{false, true} {
			c := newCanvas(0, int(w), int(h))
			if c == nil {
				t.Fatalf("newCanvas failed at scale %.2f", s)
			}
			twOn.renderToCanvasEx(c, devs, light, false, s, false)

			// Verify no slot overflows canvas width
			curX := (taskbarPadXLog + taskbarLogoSzLog + taskbarSepPreLog + 1 + taskbarSepPostLog) * s
			for _, dev := range devs {
				itemW := twOn.itemWidthLog(dev) * s
				if curX+itemW > float32(w)+1 {
					t.Fatalf("scale=%.2f dev=%s: slot right=%.1f exceeds canvas width=%d", s, dev.ID, curX+itemW, w)
				}
				curX += itemW + taskbarItemGapLog*s
			}

			if s == 1.5 {
				if previewDir := os.Getenv("PREVIEW_DIR"); previewDir != "" {
					bg := newCanvas(0, int(w)+24, int(h)+16)
					if bg != nil {
						if light {
							bg.Clear(rgb(238, 240, 244))
						} else {
							bg.Clear(rgb(28, 28, 30))
						}
						for py := 0; py < int(h); py++ {
							for px := 0; px < int(w); px++ {
								off := (py*int(w) + px) * 4
								a := c.pixels[off+3]
								if a > 0 {
									bg.blendPixel(px+12, py+8, rgba{R: c.pixels[off+2], G: c.pixels[off+1], B: c.pixels[off], A: 255}, float32(a)/255.0)
								}
							}
						}
						fname := "taskbar_brand_badge_dark.png"
						if light {
							fname = "taskbar_brand_badge_light.png"
						}
						savePNG(t, filepath.Join(previewDir, fname), bg)
						bg.Close()
					}
				}
			}
			c.Close()
		}
	}

	// Vertical taskbar render with brand badges enabled
	leftBar := taskbarTarget{
		Index:     1,
		IsPrimary: true,
		TrayRc:    rect{Left: 0, Top: 0, Right: 62, Bottom: 1080},
		MonRc:     rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080},
	}
	vw, vh := twOn.computeSizeForTarget(devs, false, leftBar, 1.0)
	vc := newCanvas(0, int(vw), int(vh))
	if vc == nil {
		t.Fatal("newCanvas failed for vertical brand badge test")
	}
	twOn.renderToCanvasOriented(vc, devs, false, false, 1.0, false, true)
	vc.Close()
}

func TestTaskbarHideVyltLogoLayoutAndRender(t *testing.T) {
	cfgShown := &config.Store{}
	cfgHidden := &config.Store{}
	_ = cfgHidden.SetTaskbarHideLogo(true)

	devs := []battery.DeviceBattery{
		{ID: "mouse-1", Name: "Logitech G Pro X Superlight", Type: battery.TypeMouse, Level: 80, LastKnown: 80, State: battery.StateDischarging},
		{ID: "headset-1", Name: "HyperX Cloud III Wireless", Type: battery.TypeHeadset, Level: 100, LastKnown: 100, State: battery.StateFull},
	}

	twShown := &TaskbarWidget{cfg: cfgShown}
	twHidden := &TaskbarWidget{cfg: cfgHidden}

	// Horizontal normal mode: hiding the logo shrinks width by logo + separator
	wShown, hShown := twShown.computeSizeForScale(devs, false, 1.0)
	wHidden, hHidden := twHidden.computeSizeForScale(devs, false, 1.0)
	if wHidden >= wShown {
		t.Fatalf("expected horizontal width without Vylt logo (%d) < with logo (%d)", wHidden, wShown)
	}
	if hHidden != hShown {
		t.Fatalf("expected same height (%d vs %d)", hHidden, hShown)
	}

	// Horizontal compact mode & empty mode shrink when logo is hidden
	wcShown, _ := twShown.computeSizeForScale(devs, true, 1.0)
	wcHidden, _ := twHidden.computeSizeForScale(devs, true, 1.0)
	if wcHidden >= wcShown {
		t.Fatalf("expected compact width without Vylt logo (%d) < with logo (%d)", wcHidden, wcShown)
	}
	weShown, _ := twShown.computeSizeForScale(nil, false, 1.0)
	weHidden, _ := twHidden.computeSizeForScale(nil, false, 1.0)
	if weHidden >= weShown {
		t.Fatalf("expected empty width without Vylt logo (%d) < with logo (%d)", weHidden, weShown)
	}

	// Render horizontal (normal, compact, empty) in dark & light themes
	for _, compact := range []bool{false, true} {
		for _, light := range []bool{false, true} {
			w, h := twHidden.computeSizeForScale(devs, compact, 1.5)
			c := newCanvas(0, int(w), int(h))
			if c == nil {
				t.Fatalf("newCanvas failed (compact=%v light=%v)", compact, light)
			}
			twHidden.renderToCanvasEx(c, devs, light, compact, 1.5, false)
			c.Close()
		}
	}
	ec := newCanvas(0, int(weHidden), int(hHidden))
	if ec == nil {
		t.Fatal("newCanvas failed for empty hidden-logo widget")
	}
	twHidden.renderToCanvasEx(ec, nil, false, false, 1.0, false)
	ec.Close()

	// Vertical mode: hiding the logo shrinks height
	leftBar := taskbarTarget{
		Index:     1,
		IsPrimary: true,
		TrayRc:    rect{Left: 0, Top: 0, Right: 62, Bottom: 1080},
		MonRc:     rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080},
	}
	_, vhShown := twShown.computeSizeForTarget(devs, false, leftBar, 1.0)
	vwHidden, vhHidden := twHidden.computeSizeForTarget(devs, false, leftBar, 1.0)
	if vhHidden >= vhShown {
		t.Fatalf("expected vertical height without Vylt logo (%d) < with logo (%d)", vhHidden, vhShown)
	}
	vc := newCanvas(0, int(vwHidden), int(vhHidden))
	if vc == nil {
		t.Fatal("newCanvas failed for vertical hidden-logo widget")
	}
	twHidden.renderToCanvasOriented(vc, devs, false, false, 1.0, false, true)
	vc.Close()
}
