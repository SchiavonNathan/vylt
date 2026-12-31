package brand

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"testing"
)

func TestRenderBentoBotMoodsDistinctAndValid(t *testing.T) {
	moods := []Mood{MoodDefault, MoodCharging, MoodLow, MoodSearching, MoodMedia, MoodHover, MoodPeekRight, MoodCelebrate, MoodFocus}
	rendered := make([][]byte, len(moods))

	for i, m := range moods {
		img := RenderBentoBot(32, m)
		if img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
			t.Fatalf("mood %d: unexpected bounds %v", m, img.Bounds())
		}
		nonZero := 0
		for off := 3; off < len(img.Pix); off += 4 {
			if img.Pix[off] > 0 {
				nonZero++
			}
		}
		if nonZero < 200 {
			t.Fatalf("mood %d: expected opaque mascot pixels, got only %d", m, nonZero)
		}
		// Corner pixel should stay transparent
		if img.NRGBAAt(0, 0).A != 0 {
			t.Fatalf("mood %d: expected transparent corner, got alpha=%d", m, img.NRGBAAt(0, 0).A)
		}
		rendered[i] = append([]byte(nil), img.Pix...)
	}

	for i := 0; i < len(rendered); i++ {
		for j := i + 1; j < len(rendered); j++ {
			if bytes.Equal(rendered[i], rendered[j]) {
				t.Fatalf("expected moods %d and %d to render visually distinct sprites", moods[i], moods[j])
			}
		}
	}
}

func TestRenderBentoBotAllMoodLoopsAnimate(t *testing.T) {
	checks := []struct {
		name   string
		mood   Mood
		frames []uint8
	}{
		{"Default (breath + blink)", MoodDefault, []uint8{0, 6, 17}},
		{"Charging (fill + bolt + blink)", MoodCharging, []uint8{0, 3, 9}},
		{"Low (alert pulse + sleepy nap)", MoodLow, []uint8{0, 4, 10}},
		{"Searching (right -> left -> blink)", MoodSearching, []uint8{0, 8, 12}},
		{"Media (12-frame equalizer)", MoodMedia, []uint8{0, 3, 7}},
		{"Hover (1 hop + wink -> resting smile)", MoodHover, []uint8{0, 1, 6}},
		{"Celebrate (plug-in electric hop)", MoodCelebrate, []uint8{0, 1, 4}},
		{"Focus (zen glasses + soft pulse + blink)", MoodFocus, []uint8{0, 4, 12}},
	}
	if HoverAnimFrame(0) != 0 || HoverAnimFrame(1) != 1 || HoverAnimFrame(5) != 5 || HoverAnimFrame(10) != 5 {
		t.Fatalf("unexpected HoverAnimFrame sequence: 0->%d 1->%d 5->%d 10->%d",
			HoverAnimFrame(0), HoverAnimFrame(1), HoverAnimFrame(5), HoverAnimFrame(10))
	}
	for _, tc := range checks {
		if AnimFrameCount(tc.mood) < 8 {
			t.Fatalf("%s: expected >=8 animation frames, got %d", tc.name, AnimFrameCount(tc.mood))
		}
		imgs := make([][]byte, len(tc.frames))
		for i, fr := range tc.frames {
			imgs[i] = RenderBentoBotFrame(32, tc.mood, fr).Pix
		}
		for i := 0; i < len(imgs); i++ {
			for j := i + 1; j < len(imgs); j++ {
				if bytes.Equal(imgs[i], imgs[j]) {
					t.Fatalf("%s: expected frames %d and %d to be visually distinct", tc.name, tc.frames[i], tc.frames[j])
				}
			}
		}
	}
}

func TestRenderBentoBotFocusMood(t *testing.T) {
	defImg := RenderBentoBot(32, MoodDefault)
	focus0 := RenderBentoBot(32, MoodFocus)
	if focus0.Bounds().Dx() != 32 || focus0.Bounds().Dy() != 32 {
		t.Fatalf("MoodFocus: unexpected bounds %v", focus0.Bounds())
	}
	if bytes.Equal(defImg.Pix, focus0.Pix) {
		t.Fatal("MoodFocus frame 0 must render pixels distinct from MoodDefault")
	}

	n := AnimFrameCount(MoodFocus)
	if n < 8 {
		t.Fatalf("MoodFocus: expected >=8 animation frames, got %d", n)
	}
	for fr := uint8(0); fr < n; fr++ {
		img := RenderBentoBotFrame(32, MoodFocus, fr)
		if img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
			t.Fatalf("MoodFocus frame %d: unexpected bounds %v", fr, img.Bounds())
		}
	}
}

func TestRenderBentoBotTierDistinctAndSafe(t *testing.T) {
	// tier=0 must match RenderBentoBotFrame bit-for-bit (zero regression on golden sprites)
	base := RenderBentoBotFrame(48, MoodFocus, 0)
	t0 := RenderBentoBotTier(MoodFocus, 48, 0, 0)
	if !bytes.Equal(base.Pix, t0.Pix) {
		t.Fatal("RenderBentoBotTier(..., tier=0) must match RenderBentoBotFrame bit-for-bit")
	}

	t1 := RenderBentoBotTier(MoodFocus, 48, 0, 1)
	t2 := RenderBentoBotTier(MoodFocus, 48, 0, 2)

	for tier, img := range []*image.NRGBA{t0, t1, t2} {
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("tier %d: unexpected bounds %v", tier, img.Bounds())
		}
		if img.NRGBAAt(0, 0).A != 0 {
			t.Fatalf("tier %d: expected transparent corner, got alpha=%d", tier, img.NRGBAAt(0, 0).A)
		}
	}

	if bytes.Equal(t0.Pix, t1.Pix) {
		t.Fatal("tier 1 (Rank B-A aura) must render pixels distinct from tier 0")
	}
	if bytes.Equal(t0.Pix, t2.Pix) {
		t.Fatal("tier 2 (Rank S halo/crown) must render pixels distinct from tier 0")
	}
	if bytes.Equal(t1.Pix, t2.Pix) {
		t.Fatal("tier 1 and tier 2 must render distinct pixels")
	}

	// Edge cases: negative frame, negative/high tier, zero/negative size must not panic
	_ = RenderBentoBotTier(MoodDefault, 0, -1, -1)
	_ = RenderBentoBotTier(MoodDefault, -8, 99, 5)
	_ = RenderBentoBotTier(MoodCelebrate, 20, 3, 2)
}

func TestRenderBentoBotRectAspect(t *testing.T) {
	img := RenderBentoBotRect(310, 150, 0.66, MoodDefault)
	if img.Bounds().Dx() != 310 || img.Bounds().Dy() != 150 {
		t.Fatalf("unexpected rect bounds %v", img.Bounds())
	}
	// Center pixel (inside OLED visor) must be opaque
	if img.NRGBAAt(155, 85).A < 200 {
		t.Fatalf("expected opaque center pixel on wide tile, got alpha=%d", img.NRGBAAt(155, 85).A)
	}
}

func TestExportAnimationSheetPreview(t *testing.T) {
	outPath := os.Getenv("BENTO_SHEET_OUT")
	if outPath == "" {
		return
	}
	rows := []struct {
		mood   Mood
		frames []uint8
	}{
		{MoodDefault, []uint8{0, 6, 16, 17}},
		{MoodCharging, []uint8{0, 2, 6, 9}},
		{MoodLow, []uint8{0, 4, 10, 13}},
		{MoodSearching, []uint8{0, 5, 8, 12}},
		{MoodMedia, []uint8{0, 2, 5, 8}},
		{MoodHover, []uint8{0, 1, 3, 6}},
		{MoodCelebrate, []uint8{0, 1, 4, 5}},
		{MoodFocus, []uint8{0, 4, 8, 12}},
	}
	const cell, pad = 96, 16
	w := pad + len(rows[0].frames)*(cell+pad)
	h := pad + len(rows)*(cell+pad)
	sheet := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(sheet, sheet.Bounds(), &image.Uniform{color.NRGBA{11, 14, 20, 255}}, image.Point{}, draw.Src)
	for r, row := range rows {
		for c, fr := range row.frames {
			sp := RenderBentoBotFrame(cell, row.mood, fr)
			dx := pad + c*(cell+pad)
			dy := pad + r*(cell+pad)
			draw.Draw(sheet, image.Rect(dx, dy, dx+cell, dy+cell), sp, image.Point{}, draw.Over)
		}
	}
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, sheet); err != nil {
		t.Fatal(err)
	}
}
