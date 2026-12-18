//go:build windows

package ui

import (
	"math"
	"sync"

	"vylt/internal/battery"
)

type ambientBackdropKey struct {
	w, h   int
	bg     rgba
	c1, c2 rgba
	a1, a2 uint16
}

type ambientBackdropEntry struct {
	key    ambientBackdropKey
	pixels []byte
}

var (
	ambientBackdropMu    sync.Mutex
	ambientBackdropCache []ambientBackdropEntry
)

func getOrBuildAmbientBackdrop(w, h int, bg, c1, c2 rgba, a1, a2 float32) []byte {
	if w <= 0 || h <= 0 {
		return nil
	}
	key := ambientBackdropKey{
		w:  w,
		h:  h,
		bg: bg,
		c1: c1,
		c2: c2,
		a1: uint16(clamp01(a1)*1000 + 0.5),
		a2: uint16(clamp01(a2)*1000 + 0.5),
	}

	ambientBackdropMu.Lock()
	for i := range ambientBackdropCache {
		if ambientBackdropCache[i].key == key {
			pix := ambientBackdropCache[i].pixels
			ambientBackdropMu.Unlock()
			return pix
		}
	}
	ambientBackdropMu.Unlock()

	pix := make([]byte, w*h*4)
	for i := 0; i < w*h; i++ {
		off := i * 4
		pix[off] = bg.B
		pix[off+1] = bg.G
		pix[off+2] = bg.R
		pix[off+3] = 255
	}

	// Upper atmospheric dual-lobe radial aurora extending gently behind translucent cards.
	glowH := float32(w) * 1.05
	if glowH > float32(h) {
		glowH = float32(h)
	}
	if glowH < 80 {
		glowH = float32(h)
	}
	maxY := int(math.Ceil(float64(glowH)))
	if maxY > h {
		maxY = h
	}

	cx1 := float32(w) * 0.42
	cy1 := -glowH * 0.08
	rx1 := float32(w) * 0.76
	ry1 := glowH * 0.88
	invRx1 := 1.0 / rx1
	invRy1 := 1.0 / ry1

	cx2 := float32(w) * 0.80
	cy2 := glowH * 0.24
	rx2 := float32(w) * 0.64
	ry2 := glowH * 0.68
	invRx2 := 1.0 / rx2
	invRy2 := 1.0 / ry2

	bgR, bgG, bgB := float32(bg.R), float32(bg.G), float32(bg.B)
	c1R, c1G, c1B := float32(c1.R), float32(c1.G), float32(c1.B)
	c2R, c2G, c2B := float32(c2.R), float32(c2.G), float32(c2.B)

	for py := 0; py < maxY; py++ {
		fy := float32(py) + 0.5
		dy1 := (fy - cy1) * invRy1
		dy1sq := dy1 * dy1
		dy2 := (fy - cy2) * invRy2
		dy2sq := dy2 * dy2
		rowOff := py * w
		for px := 0; px < w; px++ {
			fx := float32(px) + 0.5
			r, g, b := bgR, bgG, bgB

			dx1 := (fx - cx1) * invRx1
			d1sq := dx1*dx1 + dy1sq
			if d1sq < 1.0 && a1 > 0.002 {
				t := 1.0 - float32(math.Sqrt(float64(d1sq)))
				al := a1 * t * t * (3.0 - 2.0*t)
				inv := 1.0 - al
				r = r*inv + c1R*al
				g = g*inv + c1G*al
				b = b*inv + c1B*al
			}

			dx2 := (fx - cx2) * invRx2
			d2sq := dx2*dx2 + dy2sq
			if d2sq < 1.0 && a2 > 0.002 {
				t := 1.0 - float32(math.Sqrt(float64(d2sq)))
				al := a2 * t * t * (3.0 - 2.0*t)
				inv := 1.0 - al
				r = r*inv + c2R*al
				g = g*inv + c2G*al
				b = b*inv + c2B*al
			}

			off := (rowOff + px) * 4
			pix[off] = uint8(b + 0.5)
			pix[off+1] = uint8(g + 0.5)
			pix[off+2] = uint8(r + 0.5)
			pix[off+3] = 255
		}
	}

	ambientBackdropMu.Lock()
	if len(ambientBackdropCache) >= 8 {
		ambientBackdropCache = ambientBackdropCache[1:]
	}
	ambientBackdropCache = append(ambientBackdropCache, ambientBackdropEntry{key: key, pixels: pix})
	ambientBackdropMu.Unlock()
	return pix
}

// FillAmbientBackdrop fills the full canvas with the Ambient Dark/Light obsidian base
// and cached upper atmospheric aurora glow.
func (c *canvas) FillAmbientBackdrop(pal uiPalette, override1, override2 *rgba) {
	if c == nil || c.w <= 0 || c.h <= 0 {
		return
	}
	c1, c2 := pal.auroraCol1, pal.auroraCol2
	if override1 != nil {
		c1 = *override1
	}
	if override2 != nil {
		c2 = *override2
	}
	src := getOrBuildAmbientBackdrop(c.w, c.h, pal.bg, c1, c2, pal.auroraAlpha1, pal.auroraAlpha2)
	if len(src) == len(c.pixels) {
		copy(c.pixels, src)
	} else {
		c.Clear(pal.bg)
	}
}

// RestoreAmbientBackdropBand restores rows [y0, y1) from the cached aurora backdrop so sticky
// headers cleanly clip scrolled body cards without erasing the upper atmospheric glow.
func (c *canvas) RestoreAmbientBackdropBand(y0, y1 float32, pal uiPalette, override1, override2 *rgba) {
	if c == nil || c.w <= 0 || c.h <= 0 {
		return
	}
	iy0 := int(math.Floor(float64(y0)))
	iy1 := int(math.Ceil(float64(y1)))
	if iy0 < 0 {
		iy0 = 0
	}
	if iy1 > c.h {
		iy1 = c.h
	}
	if iy0 >= iy1 {
		return
	}
	c1, c2 := pal.auroraCol1, pal.auroraCol2
	if override1 != nil {
		c1 = *override1
	}
	if override2 != nil {
		c2 = *override2
	}
	src := getOrBuildAmbientBackdrop(c.w, c.h, pal.bg, c1, c2, pal.auroraAlpha1, pal.auroraAlpha2)
	if len(src) != len(c.pixels) {
		c.ClearRect(0, y0, float32(c.w), y1-y0, pal.bg)
		return
	}
	start := iy0 * c.w * 4
	end := iy1 * c.w * 4
	copy(c.pixels[start:end], src[start:end])
}

// FillRoundedRectGradV draws an SDF-antialiased rounded rectangle with a smooth vertical linear gradient.
func (c *canvas) FillRoundedRectGradV(x, y, w, h, r float32, topCol, botCol rgba) {
	if w <= 0 || h <= 0 {
		return
	}
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	cx := x + w/2
	cy := y + h/2
	bx := w / 2
	by := h / 2

	minX := int(math.Floor(float64(x - 1)))
	maxX := int(math.Ceil(float64(x + w + 1)))
	minY := int(math.Floor(float64(y - 1)))
	maxY := int(math.Ceil(float64(y + h + 1)))
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX > c.w {
		maxX = c.w
	}
	if maxY > c.h {
		maxY = c.h
	}

	innerX := bx - r
	innerY := by - r
	opaque := topCol.A == 255 && botCol.A == 255
	invH := 1.0 / h
	dr := float32(botCol.R) - float32(topCol.R)
	dg := float32(botCol.G) - float32(topCol.G)
	db := float32(botCol.B) - float32(topCol.B)
	da := float32(botCol.A) - float32(topCol.A)

	for py := minY; py < maxY; py++ {
		fy := float32(py) + 0.5 - cy
		afy := fy
		if afy < 0 {
			afy = -afy
		}
		qy := afy - innerY
		t := clamp01((float32(py) + 0.5 - y) * invH)
		col := rgba{
			R: uint8(float32(topCol.R) + dr*t + 0.5),
			G: uint8(float32(topCol.G) + dg*t + 0.5),
			B: uint8(float32(topCol.B) + db*t + 0.5),
			A: uint8(float32(topCol.A) + da*t + 0.5),
		}
		rowOff := py * c.w
		for px := minX; px < maxX; px++ {
			fx := float32(px) + 0.5 - cx
			afx := fx
			if afx < 0 {
				afx = -afx
			}
			qx := afx - innerX
			var d float32
			if qx <= 0 && qy <= 0 {
				if qx > qy {
					d = qx - r
				} else {
					d = qy - r
				}
			} else if qx <= 0 {
				d = qy - r
			} else if qy <= 0 {
				d = qx - r
			} else {
				d = float32(math.Sqrt(float64(qx*qx+qy*qy))) - r
			}
			if d >= 0.5 {
				continue
			}
			if d <= -0.5 && opaque {
				off := (rowOff + px) * 4
				c.pixels[off] = col.B
				c.pixels[off+1] = col.G
				c.pixels[off+2] = col.R
				c.pixels[off+3] = 255
			} else {
				cov := clamp01(0.5 - d)
				c.blendPixel(px, py, col, cov)
			}
		}
	}
}

// FillElevatedCard renders a crisp matte card surface with an optional subtle perimeter hairline.
func (c *canvas) FillElevatedCard(x, y, w, h, r float32, topCol, botCol, borderCol, sheenCol rgba, borderW float32) {
	if topCol == botCol {
		c.FillRoundedRect(x, y, w, h, r, topCol)
	} else {
		c.FillRoundedRectGradV(x, y, w, h, r, topCol, botCol)
	}
	if sheenCol.A > 0 && w > r*2+4 {
		c.FillRect(x+r*0.75, y+1, w-r*1.5, 1, sheenCol)
	}
	if borderW > 0 && borderCol.A > 0 {
		c.StrokeRoundedRect(x, y, w, h, r, borderW, borderCol)
	}
}

// resampleBatteryBars maps real battery discharge samples honestly into `count` uniform time bins (0..100).
// Empty slots (before data exists) are encoded as -1 so we never fabricate fake discharge curves.
func resampleBatteryBars(samples []battery.Sample, curLvl int, count int) []float64 {
	if count <= 0 {
		return nil
	}
	out := make([]float64, count)
	for i := range out {
		out[i] = -1
	}
	if len(samples) < 2 {
		if curLvl >= 0 {
			out[count-1] = float64(curLvl)
		}
		return out
	}

	t0 := samples[0].Time
	tEnd := samples[len(samples)-1].Time
	span := tEnd.Sub(t0).Seconds()
	if span <= 1 {
		// Multiple samples with nearly identical timestamps: spread directly by index
		for i := 0; i < count; i++ {
			idx := int(math.Round(float64(i) * float64(len(samples)-1) / float64(count-1)))
			if idx < 0 {
				idx = 0
			}
			if idx >= len(samples) {
				idx = len(samples) - 1
			}
			out[i] = float64(samples[idx].Level)
		}
		return out
	}

	// Sample actual observed level at each bin's timestamp via step/linear interpolation over real points
	j := 0
	for i := 0; i < count; i++ {
		frac := float64(i) / float64(count-1)
		targetSec := frac * span
		for j < len(samples)-2 && samples[j+1].Time.Sub(t0).Seconds() < targetSec {
			j++
		}
		tA := samples[j].Time.Sub(t0).Seconds()
		tB := samples[j+1].Time.Sub(t0).Seconds()
		if tB <= tA {
			out[i] = float64(samples[j+1].Level)
		} else {
			u := (targetSec - tA) / (tB - tA)
			if u < 0 {
				u = 0
			}
			if u > 1 {
				u = 1
			}
			out[i] = float64(samples[j].Level)*(1-u) + float64(samples[j+1].Level)*u
		}
	}
	return out
}

// resampleFloatBars maps a real-time hardware history series into `count` right-aligned bins.
// Leading bins without history yet remain -1 (rendered as empty column tracks).
func resampleFloatBars(values []float64, count int) []float64 {
	if count <= 0 {
		return nil
	}
	out := make([]float64, count)
	for i := range out {
		out[i] = -1
	}
	n := len(values)
	if n == 0 {
		return out
	}
	if n <= count {
		offset := count - n
		for i, v := range values {
			out[offset+i] = v
		}
		return out
	}
	for i := 0; i < count; i++ {
		start := i * n / count
		end := (i + 1) * n / count
		if end <= start {
			end = start + 1
		}
		if end > n {
			end = n
		}
		sum := 0.0
		for k := start; k < end; k++ {
			sum += values[k]
		}
		out[i] = sum / float64(end-start)
	}
	return out
}

// DrawMetricBars renders Vylt's unified Apple-style vertical bar chart used across both Battery
// and Hardware panels for 100% consistent visual language: clean rounded vertical columns inside
// subtle full-height matte tracks, optional 50%/baseline hairlines, and progressive recency emphasis.
func (c *canvas) DrawMetricBars(
	x, y, w, h float32,
	values []float64,
	minV, maxV float64,
	barCol, slotCol, gridCol rgba,
	showGrid bool,
	s float32,
) {
	n := len(values)
	if n <= 0 || w <= 8 || h <= 6 {
		return
	}
	if maxV <= minV {
		maxV = minV + 100
	}

	if showGrid && gridCol.A > 0 {
		c.FillRect(x, y+h*0.5, w, 1, rgbaCol(gridCol.R, gridCol.G, gridCol.B, gridCol.A*2/3))
		c.FillRect(x, y+h-1, w, 1, gridCol)
	}

	gap := 2.6 * s
	if n >= 22 {
		gap = 2.2 * s
	}
	barW := (w - gap*float32(n-1)) / float32(n)
	if barW < 2.2*s {
		gap = 1.6 * s
		barW = (w - gap*float32(n-1)) / float32(n)
	}
	if barW < 1.5 {
		barW = 1.5
	}
	rad := barW * 0.45
	if rad > 2.8*s {
		rad = 2.8 * s
	}

	// Find rightmost populated bar so the newest real reading always gets full vivid accent
	lastPop := -1
	for i := n - 1; i >= 0; i-- {
		if values[i] >= 0 && !math.IsNaN(values[i]) && !math.IsInf(values[i], 0) {
			lastPop = i
			break
		}
	}

	for i := 0; i < n; i++ {
		bx := x + float32(i)*(barW+gap)
		if slotCol.A > 0 {
			c.FillRoundedRect(bx, y, barW, h, rad, slotCol)
		}
		v := values[i]
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		frac := (v - minV) / (maxV - minV)
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		barH := h * float32(frac)
		minBarH := barW
		if minBarH < 2.5*s {
			minBarH = 2.5 * s
		}
		if v > 0 && barH < minBarH {
			barH = minBarH
		}
		if barH <= 0.5 {
			continue
		}
		by := y + h - barH

		// Subtle temporal alpha ramp: older bars calmer (0.64 -> 0.84), live/latest bar full 1.0
		alphaMul := float32(1.0)
		if lastPop > 0 && i < lastPop {
			recency := float32(i) / float32(lastPop)
			alphaMul = 0.62 + 0.24*recency
		}
		col := rgbaCol(barCol.R, barCol.G, barCol.B, uint8(float32(barCol.A)*alphaMul+0.5))
		c.FillRoundedRect(bx, by, barW, barH, rad, col)
	}
}

// FillBottomScrollFade paints a smooth vertical fade from transparent to baseCol
// so scrollable panels (like Settings) soften clipped rows instead of hard-chopping text.
func (c *canvas) FillBottomScrollFade(x, y, w, h float32, baseCol rgba) {
	if w <= 0 || h <= 1 {
		return
	}
	minX := int(math.Floor(float64(x)))
	maxX := int(math.Ceil(float64(x + w)))
	minY := int(math.Floor(float64(y)))
	maxY := int(math.Ceil(float64(y + h)))
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX > c.w {
		maxX = c.w
	}
	if maxY > c.h {
		maxY = c.h
	}
	invH := 1.0 / h
	for py := minY; py < maxY; py++ {
		t := clamp01((float32(py) + 0.5 - y) * invH)
		al := t * t * 0.94
		if al <= 0.004 {
			continue
		}
		for px := minX; px < maxX; px++ {
			c.blendPixel(px, py, baseCol, al)
		}
	}
}

// FillRoundedRectGradH draws an SDF-antialiased rounded rectangle with a horizontal linear gradient from c1 to c2.
func (c *canvas) FillRoundedRectGradH(x, y, w, h, r float32, c1, c2 rgba) {
	if w <= 0 || h <= 0 {
		return
	}
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	cx := x + w/2
	cy := y + h/2
	bx := w / 2
	by := h / 2

	minX := int(math.Floor(float64(x - 1)))
	maxX := int(math.Ceil(float64(x + w + 1)))
	minY := int(math.Floor(float64(y - 1)))
	maxY := int(math.Ceil(float64(y + h + 1)))
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX > c.w {
		maxX = c.w
	}
	if maxY > c.h {
		maxY = c.h
	}

	innerX := bx - r
	innerY := by - r
	opaque := c1.A == 255 && c2.A == 255
	invW := 1.0 / w
	dr := float32(c2.R) - float32(c1.R)
	dg := float32(c2.G) - float32(c1.G)
	db := float32(c2.B) - float32(c1.B)
	da := float32(c2.A) - float32(c1.A)

	for py := minY; py < maxY; py++ {
		fy := float32(py) + 0.5 - cy
		afy := fy
		if afy < 0 {
			afy = -afy
		}
		qy := afy - innerY
		rowOff := py * c.w
		for px := minX; px < maxX; px++ {
			fx := float32(px) + 0.5 - cx
			afx := fx
			if afx < 0 {
				afx = -afx
			}
			qx := afx - innerX
			var d float32
			if qx <= 0 && qy <= 0 {
				if qx > qy {
					d = qx - r
				} else {
					d = qy - r
				}
			} else if qx <= 0 {
				d = qy - r
			} else if qy <= 0 {
				d = qx - r
			} else {
				d = float32(math.Sqrt(float64(qx*qx+qy*qy))) - r
			}
			if d >= 0.5 {
				continue
			}
			t := clamp01((float32(px) + 0.5 - x) * invW)
			col := rgba{
				R: uint8(float32(c1.R) + dr*t + 0.5),
				G: uint8(float32(c1.G) + dg*t + 0.5),
				B: uint8(float32(c1.B) + db*t + 0.5),
				A: uint8(float32(c1.A) + da*t + 0.5),
			}
			if d <= -0.5 && opaque {
				off := (rowOff + px) * 4
				c.pixels[off] = col.B
				c.pixels[off+1] = col.G
				c.pixels[off+2] = col.R
				c.pixels[off+3] = 255
			} else {
				cov := clamp01(0.5 - d)
				c.blendPixel(px, py, col, cov)
			}
		}
	}
}

// FillCardAmbientGlow paints a subtle radial ambient glow clipped inside a rounded card,
// giving Hero cards a soft status-tinted depth without hurting contrast.
func (c *canvas) FillCardAmbientGlow(x, y, w, h, r float32, gx, gy, radius float32, col rgba, maxAlpha float32) {
	if w <= 2 || h <= 2 || radius <= 1 || maxAlpha <= 0.004 {
		return
	}
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	cx := x + w/2
	cy := y + h/2
	bx := w / 2
	by := h / 2

	minX := int(math.Floor(float64(max32(x, gx-radius))))
	maxX := int(math.Ceil(float64(min32(x+w, gx+radius))))
	minY := int(math.Floor(float64(max32(y, gy-radius))))
	maxY := int(math.Ceil(float64(min32(y+h, gy+radius))))
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX > c.w {
		maxX = c.w
	}
	if maxY > c.h {
		maxY = c.h
	}
	if minX >= maxX || minY >= maxY {
		return
	}

	invR := 1.0 / radius
	for py := minY; py < maxY; py++ {
		fy := float32(py) + 0.5 - cy
		dy := float32(py) + 0.5 - gy
		dy2 := dy * dy
		for px := minX; px < maxX; px++ {
			dx := float32(px) + 0.5 - gx
			dist := float32(math.Sqrt(float64(dx*dx+dy2))) * invR
			if dist >= 1.0 {
				continue
			}
			fx := float32(px) + 0.5 - cx
			d := sdfRoundedBox(fx, fy, bx, by, r)
			cov := clamp01(0.5 - d)
			if cov <= 0.004 {
				continue
			}
			falloff := 1.0 - dist
			alpha := maxAlpha * falloff * falloff
			if alpha > 0.004 {
				c.blendPixel(px, py, col, cov*alpha)
			}
		}
	}
}

// DrawThemeText renders UI text using Vylt's Plus Jakarta Sans / Segoe UI font stack.
func (c *canvas) DrawThemeText(pal uiPalette, text string, x, y, w, h, sizePx float32, weight int32, col rgba, align uint32) {
	c.DrawUIText(text, x, y, w, h, sizePx, weight, col, align)
}

// FillRoundedRectShimmer overlays a smooth angled specular light sweep clipped inside
// the SDF-antialiased rounded rectangle (x, y, w, h, r). phase is in [0, 1).
func (c *canvas) FillRoundedRectShimmer(x, y, w, h, r, phase, peakAlpha float32) {
	if w <= 2 || h <= 1 || phase < 0 || peakAlpha <= 0.005 {
		return
	}
	// Sweep across during [0..0.72], rest gently during (0.72..1.0)
	const activeFrac = float32(0.72)
	p := float32(math.Mod(float64(phase), 1.0))
	if p < 0 {
		p += 1.0
	}
	if p >= activeFrac {
		return
	}
	t := p / activeFrac
	// Smooth ease-in-out travel
	t = t * t * (3.0 - 2.0*t)

	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	bandHalf := max32(w*0.24, h*2.2)
	if bandHalf > w*0.55 {
		bandHalf = w * 0.55
	}
	if bandHalf < 4 {
		bandHalf = 4
	}
	beamX := (x - bandHalf) + (w+bandHalf*2)*t

	cx := x + w/2
	cy := y + h/2
	bx := w / 2
	by := h / 2

	minX := int(math.Floor(float64(max32(x-1, beamX-bandHalf-h))))
	maxX := int(math.Ceil(float64(min32(x+w+1, beamX+bandHalf+h))))
	minY := int(math.Floor(float64(y - 1)))
	maxY := int(math.Ceil(float64(y + h + 1)))
	if minX < 0 {
		minX = 0
	}
	if minY < 0 {
		minY = 0
	}
	if maxX > c.w {
		maxX = c.w
	}
	if maxY > c.h {
		maxY = c.h
	}
	if minX >= maxX || minY >= maxY {
		return
	}

	white := rgb(255, 255, 255)
	invBand := 1.0 / bandHalf
	for py := minY; py < maxY; py++ {
		fy := float32(py) + 0.5 - cy
		// Gentle diagonal slant for a sleek specular sheen
		slant := fy * 0.55
		for px := minX; px < maxX; px++ {
			dist := float32(math.Abs(float64((float32(px)+0.5)-beamX-slant))) * invBand
			if dist >= 1.0 {
				continue
			}
			fx := float32(px) + 0.5 - cx
			d := sdfRoundedBox(fx, fy, bx, by, r)
			cov := clamp01(0.5 - d)
			if cov <= 0.004 {
				continue
			}
			// Raised-cosine bell for creamy, banding-free shimmer highlight
			bell := float32(math.Cos(float64(dist) * math.Pi * 0.5))
			alpha := peakAlpha * bell * bell
			if alpha > 0.004 {
				c.blendPixel(px, py, white, cov*alpha)
			}
		}
	}
}

// DrawThemedBatteryBar renders Vylt's Nordic Bento smooth pill battery bar.
func (c *canvas) DrawThemedBatteryBar(
	x, y, w, h float32,
	pct int,
	fillCol, trackCol rgba,
	pal uiPalette,
	isHero, isFull, isCharging, isSleep bool,
	s float32,
) {
	c.DrawThemedBatteryBarEx(x, y, w, h, pct, fillCol, trackCol, pal, isHero, isFull, isCharging, isSleep, s, -1)
}

// DrawThemedBatteryBarEx renders a smooth pill battery bar with optional animated charging shimmer (shimmerPhase in [0, 1), or <0 to disable).
func (c *canvas) DrawThemedBatteryBarEx(
	x, y, w, h float32,
	pct int,
	fillCol, trackCol rgba,
	pal uiPalette,
	isHero, isFull, isCharging, isSleep bool,
	s float32,
	shimmerPhase float32,
) {
	if w <= 0 || h <= 0 {
		return
	}
	clamped := pct
	if clamped < 0 {
		clamped = 0
	}
	if clamped > 100 {
		clamped = 100
	}

	c.FillRoundedRect(x, y, w, h, h/2, trackCol)
	if clamped > 0 {
		fillW := w * (float32(clamped) / 100.0)
		if fillW < h {
			fillW = h
		}
		c.FillRoundedRect(x, y, fillW, h, h/2, fillCol)
		if isCharging && shimmerPhase >= 0 {
			c.FillRoundedRectShimmer(x, y, fillW, h, h/2, shimmerPhase, 0.54)
		}
	}
}
