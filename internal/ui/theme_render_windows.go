//go:build windows

package ui

import (
	"math"
)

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
