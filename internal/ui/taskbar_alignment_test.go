//go:build windows

package ui

import (
	"math"
	"testing"

	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/hwmon"
)

func canvasInkYBounds(c *canvas) (minY, maxY int, ok bool) {
	minY = c.h
	maxY = -1
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			a := c.pixels[(y*c.w+x)*4+3]
			if a > 25 { // ignore 1/255 transparent hit surface
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
				ok = true
			}
		}
	}
	return minY, maxY, ok
}

// TestTaskbarWidgetsOpticalVerticalAlignment verifies that Battery peripheral icons,
// Battery percentages, Hardware icons (CPU/RAM/GPU/SSD), Hardware percentages, and VRAM labels
// all share the same horizontal optical centerline across 100%, 125%, 150%, and 200% DPI scales.
func TestTaskbarWidgetsOpticalVerticalAlignment(t *testing.T) {
	scales := []float32{1.0, 1.25, 1.5, 2.0}
	devTypes := []struct {
		name string
		typ  battery.DeviceType
	}{
		{"mouse", battery.TypeMouse},
		{"headset", battery.TypeHeadset},
		{"keyboard", battery.TypeKeyboard},
		{"gamepad", battery.TypeGamepad},
		{"earbuds", battery.TypeEarbuds},
		{"speaker", battery.TypeSpeaker},
		{"stylus", battery.TypeStylus},
		{"laptop", battery.TypeLaptop},
	}

	for _, s := range scales {
		ch := int(34 * s)
		chF := float32(ch)
		targetCenter := float64(ch-1) / 2.0
		const maxErrPx = 1.0 // within 1px of true center at all DPI scales

		checkMid := func(label string, c *canvas) float64 {
			t.Helper()
			y0, y1, ok := canvasInkYBounds(c)
			if !ok {
				t.Fatalf("scale=%.2f %s: rendered blank", s, label)
			}
			mid := float64(y0+y1) / 2.0
			if math.Abs(mid-targetCenter) > maxErrPx {
				t.Errorf("scale=%.2f %s: vertical center=%.2f (y=[%d..%d]), want %.2f (±%.1fpx)",
					s, label, mid, y0, y1, targetCenter, maxErrPx)
			}
			return mid
		}

		// 1. All peripheral device icons (optical center must match shared taskbar centerline)
		iconBox := taskbarIconBoxLog * s
		iconY := (chF - iconBox) / 2
		for _, dt := range devTypes {
			c := newCanvas(0, int(40*s), ch)
			if c == nil {
				t.Fatalf("newCanvas failed")
			}
			c.DrawFluentDeviceIcon(dt.typ, 4*s, iconY, iconBox, 13.5*s, rgb(255, 255, 255))
			checkMid("device_"+dt.name, c)
			c.Close()
		}

		// 2. Battery percentage text & Hardware percentage text must share the exact same Y bounds
		cBattTxt := newCanvas(0, int(60*s), ch)
		cBattTxt.DrawTextAlphaOpticalY("Segoe UI", "60%", 4*s, 0, 50*s, chF, 12.2*s, fwSemibold, rgb(255, 255, 255), dtLeft)
		bY0, bY1, bOK := canvasInkYBounds(cBattTxt)
		battMid := checkMid("battery_pct", cBattTxt)
		cBattTxt.Close()

		cHwTxt := newCanvas(0, int(60*s), ch)
		cHwTxt.DrawTextAlphaOpticalY("Segoe UI", "35%", 4*s, 0, 50*s, chF, 12.2*s, fwSemibold, rgb(255, 255, 255), dtLeft)
		hY0, hY1, hOK := canvasInkYBounds(cHwTxt)
		hwMid := checkMid("hw_pct", cHwTxt)
		cHwTxt.Close()

		if !bOK || !hOK || bY0 != hY0 || bY1 != hY1 {
			t.Errorf("scale=%.2f text mismatch: battery '60%%' y=[%d..%d] vs hw '35%%' y=[%d..%d]", s, bY0, bY1, hY0, hY1)
		}
		if math.Abs(battMid-hwMid) > 0.01 {
			t.Errorf("scale=%.2f text center drift: battery=%.2f vs hw=%.2f", s, battMid, hwMid)
		}

		// 3. Hardware VRAM label
		cVram := newCanvas(0, int(60*s), ch)
		cVram.DrawTextAlphaOpticalY("Segoe UI", "VRAM", 4*s, 0, 50*s, chF, 10.5*s, fwSemibold, rgb(255, 255, 255), dtLeft)
		checkMid("hw_vram_label", cVram)
		cVram.Close()

		// 4. All Hardware vector icons (CPU, RAM, GPU, SSD)
		icSz := 14 * s
		icY := (chF - icSz) / 2
		for _, hw := range []struct {
			name string
			fn   func(*canvas)
		}{
			{"cpu", func(c *canvas) { c.DrawCPUIcon(4*s, icY, icSz, rgb(255, 255, 255)) }},
			{"ram", func(c *canvas) { c.DrawRAMIcon(4*s, icY, icSz, rgb(255, 255, 255)) }},
			{"gpu", func(c *canvas) { c.DrawGPUIcon(4*s, icY, icSz, rgb(255, 255, 255)) }},
			{"ssd", func(c *canvas) { c.DrawSSDIcon(4*s, icY, icSz, rgb(255, 255, 255)) }},
		} {
			c := newCanvas(0, int(40*s), ch)
			hw.fn(c)
			checkMid("hw_icon_"+hw.name, c)
			c.Close()
		}

		// 5. Battery and Hardware widgets produce identical horizontal heights on the same taskbar
		target := taskbarTarget{
			Index:     1,
			IsPrimary: true,
			TrayRc:    rect{Left: 0, Top: 0, Right: 1920, Bottom: int32(48 * s)},
			MonRc:     rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080},
		}
		tw := &TaskbarWidget{scale: s}
		hwW := &HardwareWidget{scale: s}
		_, battH := tw.computeSizeForTarget(nil, false, target, s)
		_, hwH := hwW.computeSizeForConfig(hwmon.DemoSnapshot(), config.Default(), target, s)
		if battH != hwH {
			t.Errorf("scale=%.2f horizontal widget height mismatch: battery=%d vs hardware=%d", s, battH, hwH)
		}

		// 6. Verify 3-digit Hardware readouts ("100%", "100°") fit comfortably inside measured slot width
		cMeas := newCanvas(0, int(120*s), ch)
		for _, sample := range []string{"100%", "88%", "100°", "88°"} {
			gotW := cMeas.MeasureUIText(sample, 12.2*s, fwSemibold)
			allocW := measureHwTextWidthLog(sample) * s
			if gotW > allocW {
				t.Errorf("scale=%.2f hw text %q measured %.1fpx exceeds allocated %.1fpx", s, sample, gotW, allocW)
			}
		}
		cMeas.Close()
	}
}
