//go:build windows

package ui

import (
	"image"
	"math"
	"sync"
)

type cachedAlbumAccent struct {
	col rgba
	ok  bool
}

var (
	albumAccentMu    sync.RWMutex
	albumAccentCache = map[string]cachedAlbumAccent{}
)

// ExtractAlbumAccentCached returns a cached dominant/vibrant color extracted from thumb.
// When key is non-empty, results are cached per track thumbnail so repeated repaints cost ~0ns.
func ExtractAlbumAccentCached(key string, thumb *image.NRGBA) (rgba, bool) {
	if thumb == nil {
		return rgba{}, false
	}
	if key != "" {
		albumAccentMu.RLock()
		entry, found := albumAccentCache[key]
		albumAccentMu.RUnlock()
		if found {
			return entry.col, entry.ok
		}
	}

	col, ok := ExtractAlbumAccent(thumb)
	if key != "" {
		albumAccentMu.Lock()
		if len(albumAccentCache) >= 48 {
			albumAccentCache = map[string]cachedAlbumAccent{}
		}
		albumAccentCache[key] = cachedAlbumAccent{col: col, ok: ok}
		albumAccentMu.Unlock()
	}
	return col, ok
}

// ExtractAlbumAccent samples thumb on a fast grid and selects the most visually vibrant
// representative hue bucket, avoiding muddy grays, pure black, or washed-out whites.
func ExtractAlbumAccent(thumb *image.NRGBA) (rgba, bool) {
	if thumb == nil {
		return rgba{}, false
	}
	b := thumb.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return rgba{}, false
	}

	stepX := w / 20
	if stepX < 1 {
		stepX = 1
	}
	stepY := h / 20
	if stepY < 1 {
		stepY = 1
	}

	type bucket struct {
		weight float64
		rSum   float64
		gSum   float64
		bSum   float64
	}
	var buckets [12]bucket
	var fallback bucket

	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			p := thumb.NRGBAAt(x, y)
			if p.A < 180 {
				continue
			}
			rf := float64(p.R) / 255.0
			gf := float64(p.G) / 255.0
			bf := float64(p.B) / 255.0

			maxC := math.Max(rf, math.Max(gf, bf))
			minC := math.Min(rf, math.Min(gf, bf))
			chroma := maxC - minC
			light := (maxC + minC) * 0.5

			// Keep a gentle fallback average for monochrome/grayscale covers
			if light > 0.14 && light < 0.88 {
				fbW := 0.25 + chroma
				fallback.weight += fbW
				fallback.rSum += rf * fbW
				fallback.gSum += gf * fbW
				fallback.bSum += bf * fbW
			}

			if chroma < 0.12 || light < 0.08 || light > 0.92 {
				continue
			}

			sat := chroma / (1.0 - math.Abs(2.0*light-1.0) + 1e-6)
			if sat < 0.18 {
				continue
			}

			// Compute hue in [0, 360)
			var hue float64
			switch maxC {
			case rf:
				hue = math.Mod((gf-bf)/chroma, 6.0)
			case gf:
				hue = (bf-rf)/chroma + 2.0
			default:
				hue = (rf-gf)/chroma + 4.0
			}
			hue *= 60.0
			if hue < 0 {
				hue += 360.0
			}
			bi := int(hue/30.0) % 12
			if bi < 0 {
				bi += 12
			}

			// Strongly favor vivid, high-chroma accent pixels over large muted backgrounds
			lightScore := 1.0 - math.Min(0.85, math.Abs(light-0.52)*1.55)
			wScore := sat * sat * chroma * chroma * (0.25 + 0.75*lightScore)
			buckets[bi].weight += wScore
			buckets[bi].rSum += rf * wScore
			buckets[bi].gSum += gf * wScore
			buckets[bi].bSum += bf * wScore
		}
	}

	bestIdx := -1
	bestW := 0.0
	for i := range buckets {
		if buckets[i].weight > bestW {
			bestW = buckets[i].weight
			bestIdx = i
		}
	}
	if bestIdx >= 0 && bestW > 0.05 {
		bk := buckets[bestIdx]
		return rgb(
			uint8(math.Round(clampFloat(bk.rSum/bk.weight, 0, 1)*255)),
			uint8(math.Round(clampFloat(bk.gSum/bk.weight, 0, 1)*255)),
			uint8(math.Round(clampFloat(bk.bSum/bk.weight, 0, 1)*255)),
		), true
	}
	if fallback.weight > 0.1 {
		return rgb(
			uint8(math.Round(clampFloat(fallback.rSum/fallback.weight, 0, 1)*255)),
			uint8(math.Round(clampFloat(fallback.gSum/fallback.weight, 0, 1)*255)),
			uint8(math.Round(clampFloat(fallback.bSum/fallback.weight, 0, 1)*255)),
		), true
	}
	return rgba{}, false
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// tuneAlbumAccent boosts legibility & vibrancy of an extracted album color for either
// a dark surface (Hero Card / dark taskbar) or light surface (light taskbar).
func tuneAlbumAccent(raw rgba, lightSurface bool) (accent rgba, onAccent rgba) {
	rf := float64(raw.R) / 255.0
	gf := float64(raw.G) / 255.0
	bf := float64(raw.B) / 255.0

	maxC := math.Max(rf, math.Max(gf, bf))
	minC := math.Min(rf, math.Min(gf, bf))
	chroma := maxC - minC
	light := (maxC + minC) * 0.5

	// Lift saturation on muted covers so the adaptive glow feels rich and lively, never dusty
	if chroma > 0.03 && chroma < 0.78 {
		mean := (rf + gf + bf) / 3.0
		boost := 1.42
		rf = clampFloat(mean+(rf-mean)*boost, 0, 1)
		gf = clampFloat(mean+(gf-mean)*boost, 0, 1)
		bf = clampFloat(mean+(bf-mean)*boost, 0, 1)
	}
	tuned := rgb(
		uint8(math.Round(rf*255)),
		uint8(math.Round(gf*255)),
		uint8(math.Round(bf*255)),
	)

	lum := relativeLuminance(tuned)
	if lightSurface {
		if lum > 0.30 {
			tuned = blendRGB(tuned, rgb(0, 0, 0), 0.34)
		}
	} else {
		if lum < 0.22 {
			tuned = blendRGB(tuned, rgb(255, 255, 255), 0.28)
		} else if light < 0.40 {
			tuned = blendRGB(tuned, rgb(255, 255, 255), 0.14)
		}
	}

	if relativeLuminance(tuned) > 0.44 {
		onAccent = rgb(16, 18, 24)
	} else {
		onAccent = rgb(255, 255, 255)
	}
	return tuned, onAccent
}

// FillRoundedRectAmbientGlow renders a subtle radial ambient light bloom centered at (glowX, glowY)
// inside an SDF-antialiased rounded rectangle (x, y, w, h, r) — ideal for Album-Art Adaptive Glow.
func (c *canvas) FillRoundedRectAmbientGlow(x, y, w, h, r, glowX, glowY, glowRadius float32, glowCol rgba, peakAlpha float32) {
	if w <= 0 || h <= 0 || glowRadius <= 1 || peakAlpha <= 0.002 {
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
	invR := 1.0 / glowRadius
	glowR2 := glowRadius * glowRadius
	innerX := bx - r
	innerY := by - r

	for py := minY; py < maxY; py++ {
		fy := float32(py) + 0.5 - cy
		afy := fy
		if afy < 0 {
			afy = -afy
		}
		qy := afy - innerY
		dy := float32(py) + 0.5 - glowY
		dy2 := dy * dy
		if dy2 >= glowR2 {
			continue
		}
		for px := minX; px < maxX; px++ {
			dx := float32(px) + 0.5 - glowX
			dist2 := dx*dx + dy2
			if dist2 >= glowR2 {
				continue
			}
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
			cov := clamp01(0.5 - d)
			if cov <= 0.004 {
				continue
			}
			distNorm := float32(math.Sqrt(float64(dist2))) * invR
			falloff := 1.0 - distNorm
			// Smooth cubic radial falloff for creamy, banding-free Apple Music-like glow
			alpha := peakAlpha * falloff * falloff * (1.2 - 0.2*falloff)
			if alpha > 0.003 {
				c.blendPixel(px, py, glowCol, cov*alpha)
			}
		}
	}
}

// DrawRoundedNRGBA draws img scaled into (x, y, w, h) with SDF-antialiased rounded corners of radius r.
func (c *canvas) DrawRoundedNRGBA(img *image.NRGBA, x, y, w, h, r float32) {
	if img == nil || w <= 1 || h <= 1 {
		return
	}
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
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

	scaleX := float32(sw) / w
	scaleY := float32(sh) / h

	for py := minY; py < maxY; py++ {
		fy := float32(py) + 0.5 - cy
		sy := (float32(py) + 0.5 - y) * scaleY
		iy := int(sy)
		if iy < 0 {
			iy = 0
		}
		if iy >= sh {
			iy = sh - 1
		}
		iy2 := iy + 1
		if iy2 >= sh {
			iy2 = sh - 1
		}
		ty := sy - float32(iy)
		if ty < 0 {
			ty = 0
		}
		if ty > 1 {
			ty = 1
		}

		for px := minX; px < maxX; px++ {
			fx := float32(px) + 0.5 - cx
			d := sdfRoundedBox(fx, fy, bx, by, r)
			cov := clamp01(0.5 - d)
			if cov <= 0.004 {
				continue
			}

			sx := (float32(px) + 0.5 - x) * scaleX
			ix := int(sx)
			if ix < 0 {
				ix = 0
			}
			if ix >= sw {
				ix = sw - 1
			}
			ix2 := ix + 1
			if ix2 >= sw {
				ix2 = sw - 1
			}
			tx := sx - float32(ix)
			if tx < 0 {
				tx = 0
			}
			if tx > 1 {
				tx = 1
			}

			p00 := img.NRGBAAt(b.Min.X+ix, b.Min.Y+iy)
			p10 := img.NRGBAAt(b.Min.X+ix2, b.Min.Y+iy)
			p01 := img.NRGBAAt(b.Min.X+ix, b.Min.Y+iy2)
			p11 := img.NRGBAAt(b.Min.X+ix2, b.Min.Y+iy2)

			lerp := func(a, b, c0, d0 uint8) uint8 {
				top := float32(a)*(1-tx) + float32(b)*tx
				bot := float32(c0)*(1-tx) + float32(d0)*tx
				return uint8(top*(1-ty) + bot*ty + 0.5)
			}
			col := rgba{
				R: lerp(p00.R, p10.R, p01.R, p11.R),
				G: lerp(p00.G, p10.G, p01.G, p11.G),
				B: lerp(p00.B, p10.B, p01.B, p11.B),
				A: lerp(p00.A, p10.A, p01.A, p11.A),
			}
			c.blendPixel(px, py, col, cov)
		}
	}
}

// DrawFallbackAlbumArt renders a stylized rounded music-note tile when no thumbnail is available.
func (c *canvas) DrawFallbackAlbumArt(x, y, sz, r float32, accent rgba) {
	c.FillRoundedRect(x, y, sz, sz, r, rgb(30, 35, 48))
	c.StrokeRoundedRect(x+0.5, y+0.5, sz-1, sz-1, r, 1, rgbaCol(accent.R, accent.G, accent.B, 90))
	// Crisp beamed music note
	u := sz / 24.0
	c.FillCircle(x+9.2*u, y+16.8*u, 2.5*u, accent)
	c.FillCircle(x+16.4*u, y+15.2*u, 2.5*u, accent)
	c.DrawLine(x+11.2*u, y+16.2*u, x+11.2*u, y+7.6*u, 1.8*u, accent)
	c.DrawLine(x+18.4*u, y+14.6*u, x+18.4*u, y+6.2*u, 1.8*u, accent)
	c.DrawLine(x+11.0*u, y+7.6*u, x+18.6*u, y+6.2*u, 2.2*u, accent)
}

// DrawMediaEqualizer draws a crisp 3-bar audio equalizer.
func (c *canvas) DrawMediaEqualizer(x, y, sz float32, tick int, playing bool, col rgba) {
	barW := sz * 0.21
	gap := sz * 0.14
	totalW := barW*3 + gap*2
	sx := x + (sz-totalW)/2
	baseY := y + sz

	phases := [3]float64{0.0, 1.9, 3.6}
	for i := 0; i < 3; i++ {
		var hFrac float32
		if playing {
			wave := 0.5 + 0.5*math.Sin(float64(tick)*0.55+phases[i])
			hFrac = 0.28 + float32(wave)*0.68
		} else {
			hFrac = []float32{0.34, 0.56, 0.40}[i]
		}
		bh := sz * hFrac
		if bh < barW {
			bh = barW
		}
		bx := sx + float32(i)*(barW+gap)
		c.FillRoundedRect(bx, baseY-bh, barW, bh, barW/2, col)
	}
}

func (c *canvas) fillTriangle(x1, y1, x2, y2, x3, y3 float32, col rgba) {
	minX := int(math.Floor(float64(min32(x1, min32(x2, x3)) - 1)))
	maxX := int(math.Ceil(float64(max32(x1, max32(x2, x3)) + 1)))
	minY := int(math.Floor(float64(min32(y1, min32(y2, y3)) - 1)))
	maxY := int(math.Ceil(float64(max32(y1, max32(y2, y3)) + 1)))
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

	edgeDist := func(px, py, ax, ay, bx, by float32) float32 {
		dx, dy := bx-ax, by-ay
		l := float32(math.Hypot(float64(dx), float64(dy)))
		if l < 1e-4 {
			return 0
		}
		return ((px-ax)*dy - (py-ay)*dx) / l
	}
	// Ensure consistent winding
	area := (x2-x1)*(y3-y1) - (y2-y1)*(x3-x1)
	if area < 0 {
		x2, x3 = x3, x2
		y2, y3 = y3, y2
	}

	for py := minY; py < maxY; py++ {
		fy := float32(py) + 0.5
		for px := minX; px < maxX; px++ {
			fx := float32(px) + 0.5
			d1 := edgeDist(fx, fy, x1, y1, x2, y2)
			d2 := edgeDist(fx, fy, x2, y2, x3, y3)
			d3 := edgeDist(fx, fy, x3, y3, x1, y1)
			d := max32(d1, max32(d2, d3))
			cov := clamp01(0.5 - d)
			if cov > 0.004 {
				c.blendPixel(px, py, col, cov)
			}
		}
	}
}

func (c *canvas) DrawMediaPlayIcon(x, y, sz float32, col rgba) {
	u := sz / 16.0
	c.fillTriangle(
		x+4.2*u, y+2.6*u,
		x+13.4*u, y+8.0*u,
		x+4.2*u, y+13.4*u,
		col,
	)
}

func (c *canvas) DrawMediaPauseIcon(x, y, sz float32, col rgba) {
	u := sz / 16.0
	c.FillRoundedRect(x+3.5*u, y+2.8*u, 3.2*u, 10.4*u, 1.1*u, col)
	c.FillRoundedRect(x+9.3*u, y+2.8*u, 3.2*u, 10.4*u, 1.1*u, col)
}

func (c *canvas) DrawMediaPrevIcon(x, y, sz float32, col rgba) {
	u := sz / 16.0
	c.FillRoundedRect(x+2.6*u, y+3.2*u, 1.9*u, 9.6*u, 0.9*u, col)
	c.fillTriangle(
		x+13.2*u, y+3.3*u,
		x+5.4*u, y+8.0*u,
		x+13.2*u, y+12.7*u,
		col,
	)
}

func (c *canvas) DrawMediaNextIcon(x, y, sz float32, col rgba) {
	u := sz / 16.0
	c.fillTriangle(
		x+2.8*u, y+3.3*u,
		x+10.6*u, y+8.0*u,
		x+2.8*u, y+12.7*u,
		col,
	)
	c.FillRoundedRect(x+11.5*u, y+3.2*u, 1.9*u, 9.6*u, 0.9*u, col)
}

func (c *canvas) DrawMediaShuffleIcon(x, y, sz float32, col rgba) {
	u := sz / 16.0
	sw := 1.45 * u
	c.DrawLine(x+2.2*u, y+11.8*u, x+6.2*u, y+11.8*u, sw, col)
	c.DrawLine(x+6.2*u, y+11.8*u, x+10.0*u, y+4.4*u, sw, col)
	c.DrawLine(x+10.0*u, y+4.4*u, x+13.5*u, y+4.4*u, sw, col)

	c.DrawLine(x+2.2*u, y+4.4*u, x+6.2*u, y+4.4*u, sw, col)
	c.DrawLine(x+6.2*u, y+4.4*u, x+10.0*u, y+11.8*u, sw, col)
	c.DrawLine(x+10.0*u, y+11.8*u, x+13.5*u, y+11.8*u, sw, col)

	// Arrow tips
	c.DrawLine(x+11.6*u, y+2.7*u, x+13.6*u, y+4.4*u, sw, col)
	c.DrawLine(x+11.6*u, y+6.1*u, x+13.6*u, y+4.4*u, sw, col)
	c.DrawLine(x+11.6*u, y+10.1*u, x+13.6*u, y+11.8*u, sw, col)
	c.DrawLine(x+11.6*u, y+13.5*u, x+13.6*u, y+11.8*u, sw, col)
}

func (c *canvas) DrawMediaRepeatIcon(x, y, sz float32, repeatOne bool, col rgba) {
	u := sz / 16.0
	sw := 1.45 * u
	// Top horizontal + right turn
	c.DrawLine(x+3.5*u, y+4.6*u, x+12.8*u, y+4.6*u, sw, col)
	c.DrawLine(x+3.5*u, y+4.6*u, x+3.5*u, y+7.4*u, sw, col)
	c.DrawLine(x+11.0*u, y+2.9*u, x+13.0*u, y+4.6*u, sw, col)
	c.DrawLine(x+11.0*u, y+6.3*u, x+13.0*u, y+4.6*u, sw, col)
	// Bottom horizontal + left turn
	c.DrawLine(x+3.2*u, y+11.4*u, x+12.5*u, y+11.4*u, sw, col)
	c.DrawLine(x+12.5*u, y+8.6*u, x+12.5*u, y+11.4*u, sw, col)
	c.DrawLine(x+5.0*u, y+9.7*u, x+3.0*u, y+11.4*u, sw, col)
	c.DrawLine(x+5.0*u, y+13.1*u, x+3.0*u, y+11.4*u, sw, col)
	if repeatOne {
		c.FillCircle(x+8.0*u, y+8.0*u, 1.5*u, col)
	}
}

func (c *canvas) DrawMediaVolumeIcon(x, y, sz float32, muted bool, col rgba) {
	u := sz / 16.0
	c.FillRoundedRect(x+2.0*u, y+5.8*u, 3.0*u, 4.4*u, 0.8*u, col)
	c.fillTriangle(
		x+4.2*u, y+5.8*u,
		x+8.4*u, y+2.8*u,
		x+8.4*u, y+13.2*u,
		col,
	)
	c.fillTriangle(
		x+4.2*u, y+10.2*u,
		x+4.2*u, y+5.8*u,
		x+8.4*u, y+13.2*u,
		col,
	)
	if muted {
		c.DrawLine(x+10.5*u, y+5.8*u, x+14.2*u, y+10.2*u, 1.5*u, col)
		c.DrawLine(x+14.2*u, y+5.8*u, x+10.5*u, y+10.2*u, 1.5*u, col)
	} else {
		c.DrawLine(x+10.8*u, y+6.2*u, x+11.5*u, y+8.0*u, 1.4*u, col)
		c.DrawLine(x+11.5*u, y+8.0*u, x+10.8*u, y+9.8*u, 1.4*u, col)
		c.DrawLine(x+13.0*u, y+4.5*u, x+14.1*u, y+8.0*u, 1.4*u, col)
		c.DrawLine(x+14.1*u, y+8.0*u, x+13.0*u, y+11.5*u, 1.4*u, col)
	}
}

func (c *canvas) DrawDragGrip(x, y, sz float32, col rgba) {
	r := sz * 0.095
	if r < 1.0 {
		r = 1.0
	}
	colX0 := x + sz*0.30
	colX1 := x + sz*0.70
	for i := 0; i < 3; i++ {
		cy := y + sz*(0.22+float32(i)*0.28)
		c.FillCircle(colX0, cy, r, col)
		c.FillCircle(colX1, cy, r, col)
	}
}

func (c *canvas) StrokeCircle(cx, cy, r, strokeW float32, col rgba) {
	c.StrokeRoundedRect(cx-r, cy-r, r*2, r*2, r, strokeW, col)
}

// DrawMediaChevron draws a crisp antialiased V-chevron pointing down (up=false) or up (up=true).
func (c *canvas) DrawMediaChevron(cx, cy, sz float32, up bool, col rgba) {
	hw := sz * 0.34
	hh := sz * 0.19
	sw := max32(1.2, sz*0.14)
	if up {
		c.DrawLine(cx-hw, cy+hh, cx, cy-hh, sw, col)
		c.DrawLine(cx, cy-hh, cx+hw, cy+hh, sw, col)
	} else {
		c.DrawLine(cx-hw, cy-hh, cx, cy+hh, sw, col)
		c.DrawLine(cx, cy+hh, cx+hw, cy-hh, sw, col)
	}
}

// DrawMediaSlidersIcon draws a sleek 3-bar audio mixer icon inside (x, y, sz, sz).
func (c *canvas) DrawMediaSlidersIcon(x, y, sz float32, col rgba) {
	u := sz / 16.0
	sw := max32(1.1, 1.35*u)
	ys := [3]float32{4.2, 8.0, 11.8}
	ks := [3]float32{6.0, 10.6, 5.2}
	for i := 0; i < 3; i++ {
		ly := y + ys[i]*u
		c.DrawLine(x+2.2*u, ly, x+13.8*u, ly, sw, col)
		c.FillCircle(x+ks[i]*u, ly, 1.85*u, col)
	}
}
