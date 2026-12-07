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

// DrawMonoText renders crisp monospace text (Consolas on Windows) for arcade/pixel badges & HUD counters.
func (c *canvas) DrawMonoText(text string, x, y, w, h, sizePx float32, weight int32, col rgba, align uint32) {
	c.DrawTextAlpha("Consolas", text, x, y, w, h, sizePx, weight, col, align)
}

// DrawThemeText uses monospace Consolas when pal.monoText is enabled, otherwise Vylt's Plus Jakarta Sans.
func (c *canvas) DrawThemeText(pal uiPalette, text string, x, y, w, h, sizePx float32, weight int32, col rgba, align uint32) {
	if pal.monoText {
		c.DrawMonoText(text, x, y, w, h, sizePx*0.95, weight, col, align)
		return
	}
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

// DrawThemedBatteryBar renders a battery progress bar styled according to each of the 8 themes' HUD identity.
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

// DrawThemedBatteryBarEx renders a themed battery bar with optional animated charging shimmer (shimmerPhase in [0, 1), or <0 to disable).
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

	switch pal.barStyle {
	case barArcade:
		// Street Fighter 6 6-cell Drive Gauge on 100% Full
		if isFull && pal.driveFullBar && !isHero {
			const cells = 6
			gap := 2.6 * s
			cellW := (w - gap*float32(cells-1)) / float32(cells)
			bh := max32(h, 7.5*s)
			by := y - (bh-h)/2
			for i := 0; i < cells; i++ {
				cx := x + float32(i)*(cellW+gap)
				c.FillRoundedRect(cx, by, cellW, bh, 1.5*s, pal.success)
				c.StrokeRoundedRect(cx, by, cellW, bh, 1.5*s, 0.9*s, rgbaCol(255, 255, 255, 145))
			}
			return
		}
		// Classic Street Fighter beveled HP / SUPER bar with top arcade gloss
		bh := max32(h, 8.0*s)
		if isHero {
			bh = max32(h, 9.5*s)
		}
		by := y - (bh-h)/2
		bdr := pal.barBorder
		if isCharging {
			bdr = rgb(125, 211, 252)
		} else if isSleep {
			bdr = rgb(71, 85, 105)
		}
		c.FillRoundedRect(x, by, w, bh, 2*s, trackCol)
		c.StrokeRoundedRect(x, by, w, bh, 2*s, 1.3*s, bdr)

		inset := 1.8 * s
		innerW := w - inset*2
		innerH := bh - inset*2
		if clamped > 0 && innerW > 0 && innerH > 0 {
			fillW := innerW * (float32(clamped) / 100.0)
			if fillW < 4*s {
				fillW = 4 * s
			}
			c1, c2 := fillCol, fillCol
			if isCharging {
				c1 = rgb(2, 132, 199)
				c2 = pal.accent
			} else if !isSleep && (isHero || clamped <= 45) {
				c1 = pal.barGradFrom
				c2 = pal.barGradTo
			} else if !isSleep {
				c1 = rgb(245, 158, 11)
				c2 = rgb(255, 214, 0)
			}
			c.FillRoundedRectGradH(x+inset, by+inset, fillW, innerH, 1*s, c1, c2)
			glossH := max32(1.5*s, innerH*0.34)
			c.FillRect(x+inset, by+inset, fillW, glossH, rgbaCol(255, 255, 255, 85))
			if isCharging && shimmerPhase >= 0 {
				c.FillRoundedRectShimmer(x+inset, by+inset, fillW, innerH, 1*s, shimmerPhase, 0.56)
			}
		}

	case barMario:
		// Super Mario 8-bit Coin / Brick block bar (8 chunky beveled blocks with shine)
		blocks := 8
		if isHero {
			blocks = 12
		}
		gap := 2.4 * s
		bh := max32(h, 8.2*s)
		by := y - (bh-h)/2
		bw := (w - gap*float32(blocks-1)) / float32(blocks)
		lit := 0
		if clamped > 0 {
			lit = int(math.Round(float64(clamped) / 100.0 * float64(blocks)))
			if lit < 1 {
				lit = 1
			}
		}
		for i := 0; i < blocks; i++ {
			bx := x + float32(i)*(bw+gap)
			if i < lit {
				c.FillRoundedRect(bx, by, bw, bh, 1.5*s, fillCol)
				c.FillRect(bx+1.2*s, by+1.2*s, bw-2.4*s, 1.8*s, rgbaCol(255, 255, 255, 115))
				if isCharging && shimmerPhase >= 0 && lit > 0 {
					// Synchronized travelling sheen across lit blocks
					blockNorm := (float32(i) + 0.5) / float32(lit)
					p := float32(math.Mod(float64(shimmerPhase), 1.0))
					if p < 0.72 {
						wavePos := (p / 0.72) * 1.3 - 0.15
						d := float32(math.Abs(float64(blockNorm - wavePos)))
						if d < 0.24 {
							bell := float32(math.Cos(float64(d/0.24) * math.Pi * 0.5))
							c.FillRoundedRect(bx, by, bw, bh, 1.5*s, rgbaCol(255, 255, 255, uint8(145*bell*bell)))
						}
					}
				}
				c.StrokeRoundedRect(bx, by, bw, bh, 1.5*s, 0.9*s, pal.barBorder)
			} else {
				c.FillRoundedRect(bx, by, bw, bh, 1.5*s, trackCol)
				c.StrokeRoundedRect(bx, by, bw, bh, 1.5*s, 0.8*s, rgbaCol(54, 68, 114, 160))
			}
		}

	case barPacman:
		// Pac-Man arcade maze pellet energy track (glowing dots + leading Power Pellet!)
		dots := 10
		if isHero {
			dots = 16
		}
		bh := max32(h, 7.0*s)
		by := y - (bh-h)/2
		c.FillRoundedRect(x, by+bh*0.25, w, bh*0.5, bh*0.25, trackCol)
		lit := 0
		if clamped > 0 {
			lit = int(math.Round(float64(clamped) / 100.0 * float64(dots)))
			if lit < 1 {
				lit = 1
			}
		}
		step := (w - 8*s) / float32(dots-1)
		cy := by + bh/2
		for i := 0; i < dots; i++ {
			cx := x + 4*s + float32(i)*step
			if i < lit {
				r := 2.2 * s
				col := fillCol
				if isCharging && shimmerPhase >= 0 && lit > 0 {
					dotNorm := (float32(i) + 0.5) / float32(lit)
					p := float32(math.Mod(float64(shimmerPhase), 1.0))
					if p < 0.72 {
						wavePos := (p / 0.72) * 1.25 - 0.12
						d := float32(math.Abs(float64(dotNorm - wavePos)))
						if d < 0.20 {
							bell := float32(math.Cos(float64(d/0.20) * math.Pi * 0.5))
							c.FillCircle(cx, cy, r+1.7*s*bell, rgbaCol(255, 255, 255, uint8(135*bell*bell)))
						}
					}
				}
				if i == lit-1 && !isSleep {
					// Leading Power Pellet glow
					r = 3.2 * s
					c.FillCircle(cx, cy, r+1.6*s, rgbaCol(col.R, col.G, col.B, 75))
					col = rgb(255, 255, 255)
				}
				c.FillCircle(cx, cy, r, col)
			} else {
				c.FillCircle(cx, cy, 1.5*s, rgbaCol(37, 99, 235, 125))
			}
		}

	case barSonic:
		// Sonic Spin-Dash neon speed gradient bar with high-speed sheen
		bh := max32(h, 6.5*s)
		by := y - (bh-h)/2
		c.FillRoundedRect(x, by, w, bh, bh/2, trackCol)
		if clamped > 0 {
			fillW := max32(bh, w*(float32(clamped)/100.0))
			c1, c2 := rgb(37, 99, 235), fillCol
			if isFull {
				c1, c2 = rgb(245, 158, 11), rgb(254, 240, 138) // Super Sonic gold
			} else if isHero && clamped <= 40 && !isCharging {
				c1, c2 = rgb(244, 63, 94), rgb(250, 204, 21)
			} else if isSleep {
				c1, c2 = pal.sleepBar, pal.sleepBar
			}
			c.FillRoundedRectGradH(x, by, fillW, bh, bh/2, c1, c2)
			if isCharging && shimmerPhase >= 0 {
				c.FillRoundedRectShimmer(x, by, fillW, bh, bh/2, shimmerPhase, 0.58)
			}
			// Bright leading speed-tip glint
			c.FillCircle(x+fillW-bh/2, by+bh/2, bh*0.36, rgbaCol(255, 255, 255, 200))
		}

	case barPokemon:
		// Classic Pokémon framed HP bar (green >50%, yellow 21..50%, red <=20%)
		bh := max32(h, 7.6*s)
		if isHero {
			bh = max32(h, 8.6*s)
		}
		by := y - (bh-h)/2
		c.FillRoundedRect(x, by, w, bh, bh/2, trackCol)
		c.StrokeRoundedRect(x, by, w, bh, bh/2, 1.1*s, rgbaCol(pal.barBorder.R, pal.barBorder.G, pal.barBorder.B, 175))
		inset := 1.6 * s
		innerW := w - inset*2
		innerH := bh - inset*2
		if clamped > 0 && innerW > 0 && innerH > 0 {
			hpCol := fillCol
			if !isCharging && !isSleep && !isFull {
				if clamped <= 20 {
					hpCol = pal.critical
				} else if clamped <= 50 {
					hpCol = pal.caution
				} else {
					hpCol = pal.success
				}
			}
			fillW := max32(innerH, innerW*(float32(clamped)/100.0))
			c.FillRoundedRect(x+inset, by+inset, fillW, innerH, innerH/2, hpCol)
			c.FillRect(x+inset+innerH*0.3, by+inset+0.6*s, max32(0, fillW-innerH*0.6), max32(1*s, innerH*0.28), rgbaCol(255, 255, 255, 95))
			if isCharging && shimmerPhase >= 0 {
				c.FillRoundedRectShimmer(x+inset, by+inset, fillW, innerH, innerH/2, shimmerPhase, 0.55)
			}
		}

	case barBonfire:
		// Soulsborne / Hollow Knight sleek thin gilded ember bar
		bh := max32(h*0.85, 4.8*s)
		by := y + (h-bh)/2
		c.FillRoundedRect(x, by, w, bh, 1.5*s, trackCol)
		c.StrokeRoundedRect(x, by, w, bh, 1.5*s, 0.85*s, pal.barBorder)
		if clamped > 0 {
			fillW := max32(3*s, (w-2*s)*(float32(clamped)/100.0))
			c1 := fillCol
			c2 := blendRGB(fillCol, rgb(254, 240, 138), 0.45)
			if isCharging {
				c1 = rgb(2, 132, 199)
				c2 = rgb(125, 211, 252)
			} else if isSleep {
				c2 = fillCol
			}
			innerH := max32(2*s, bh-2*s)
			c.FillRoundedRectGradH(x+1*s, by+1*s, fillW, innerH, 1*s, c1, c2)
			if isCharging && shimmerPhase >= 0 {
				c.FillRoundedRectShimmer(x+1*s, by+1*s, fillW, innerH, 1*s, shimmerPhase, 0.58)
			}
		}

	case barLightsaber:
		// Star Wars v2 Imperial Kyber Lightsaber bar: detailed metallic hilt + Crawl Gold activator + plasma blade!
		bh := max32(h, 6.6*s)
		by := y - (bh-h)/2
		hiltW := 13.5 * s
		// Metallic hilt body + dark grip ridges + gold/red activator + chrome emitter shroud
		c.FillRoundedRect(x, by-0.8*s, hiltW, bh+1.6*s, 1.5*s, rgb(42, 48, 60))
		c.StrokeRoundedRect(x, by-0.8*s, hiltW, bh+1.6*s, 1.5*s, 0.75*s, rgbaCol(148, 163, 184, 165))
		for i := 0; i < 3; i++ {
			c.FillRect(x+(1.8+float32(i)*2.4)*s, by-0.2*s, 1.2*s, bh+0.4*s, rgb(15, 19, 26))
		}
		actCol := rgb(255, 232, 31)
		if clamped <= 20 && !isCharging && !isSleep {
			actCol = rgb(255, 32, 56)
		}
		c.FillRect(x+hiltW-4.5*s, by+bh*0.22, 1.8*s, bh*0.56, actCol)
		c.FillRect(x+hiltW-2.2*s, by-1.0*s, 2.2*s, bh+2.0*s, rgb(203, 213, 225))

		bladeX := x + hiltW + 1.2*s
		bladeMaxW := w - hiltW - 1.2*s
		c.FillRoundedRect(bladeX, by+0.8*s, bladeMaxW, bh-1.6*s, (bh-1.6*s)/2, trackCol)
		if clamped > 0 && bladeMaxW > 4*s {
			bladeW := max32(bh, bladeMaxW*(float32(clamped)/100.0))
			// Outer colored plasma halo
			c.FillRoundedRect(bladeX, by-1.2*s, bladeW, bh+2.4*s, (bh+2.4*s)/2, rgbaCol(fillCol.R, fillCol.G, fillCol.B, 92))
			// Vivid saber color body
			c.FillRoundedRect(bladeX, by, bladeW, bh, bh/2, fillCol)
			// Pure white hot plasma core
			if !isSleep {
				coreH := max32(1.8*s, bh*0.38)
				c.FillRoundedRect(bladeX+1*s, by+(bh-coreH)/2, max32(2*s, bladeW-2.5*s), coreH, coreH/2, rgb(255, 255, 255))
			}
			if isCharging && shimmerPhase >= 0 {
				c.FillRoundedRectShimmer(bladeX, by-1.2*s, bladeW, bh+2.4*s, (bh+2.4*s)/2, shimmerPhase, 0.62)
			}
		}

	case barMinecraft:
		// Classic Minecraft 10-cell pixel XP bar (0px corners, crisp pixel shine)
		const cells = 10
		gap := 1.8 * s
		bh := max32(h, 7.8*s)
		by := y - (bh-h)/2
		c.FillRect(x, by, w, bh, trackCol)
		c.StrokeRoundedRect(x, by, w, bh, 0, 1.4*s, pal.barBorder)
		inset := 1.6 * s
		innerW := w - inset*2
		innerH := bh - inset*2
		cellW := (innerW - gap*float32(cells-1)) / float32(cells)
		lit := 0
		if clamped > 0 {
			lit = int(math.Round(float64(clamped) / 100.0 * float64(cells)))
			if lit < 1 {
				lit = 1
			}
		}
		for i := 0; i < cells; i++ {
			cx := x + inset + float32(i)*(cellW+gap)
			if i < lit {
				c.FillRect(cx, by+inset, cellW, innerH, fillCol)
				shine := blendRGB(fillCol, rgb(255, 255, 255), 0.45)
				c.FillRect(cx, by+inset, cellW, max32(1.4*s, innerH*0.28), shine)
				if isCharging && shimmerPhase >= 0 && lit > 0 {
					cellNorm := (float32(i) + 0.5) / float32(lit)
					p := float32(math.Mod(float64(shimmerPhase), 1.0))
					if p < 0.72 {
						wavePos := (p / 0.72) * 1.28 - 0.14
						d := float32(math.Abs(float64(cellNorm - wavePos)))
						if d < 0.22 {
							bell := float32(math.Cos(float64(d/0.22) * math.Pi * 0.5))
							c.FillRect(cx, by+inset, cellW, innerH, rgbaCol(255, 255, 255, uint8(145*bell*bell)))
						}
					}
				}
			} else {
				c.FillRect(cx, by+inset, cellW, innerH, rgbaCol(fillCol.R, fillCol.G, fillCol.B, 24))
			}
		}

	default:
		// Standard Nordic Bento smooth pill progress bar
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
}
