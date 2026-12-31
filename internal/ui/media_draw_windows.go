//go:build windows

package ui

import (
	"image"
	"math"
	"strings"
	"sync"
	"time"

	"vylt/internal/media"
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
	c.DrawMediaEqualizerWithPeak(x, y, sz, tick, playing, 0, false, col)
}

// DrawMediaEqualizerWithPeak draws a crisp 3-bar audio equalizer. When hasPeak is true and
// playing is true, bar heights respond dynamically to the real-time Core Audio peak level (0..1)
// with subtle per-bar phase variation; otherwise it falls back to a smooth synthetic wave.
func (c *canvas) DrawMediaEqualizerWithPeak(x, y, sz float32, tick int, playing bool, peak float32, hasPeak bool, col rgba) {
	barW := sz * 0.21
	gap := sz * 0.14
	totalW := barW*3 + gap*2
	sx := x + (sz-totalW)/2
	baseY := y + sz

	phases := [3]float64{0.0, 1.9, 3.6}
	peakWeights := [3]float32{0.82, 1.0, 0.76}
	for i := 0; i < 3; i++ {
		var hFrac float32
		if playing && hasPeak {
			// Perceptual curve (sqrt) makes normal listening volumes dance clearly without pegging at 100%
			p := float32(math.Sqrt(float64(clamp01(peak))))
			mod := float32(0.74 + 0.26*math.Sin(float64(tick)*0.85+phases[i]))
			hFrac = 0.18 + p*peakWeights[i]*mod*0.82
			if hFrac > 1.0 {
				hFrac = 1.0
			}
		} else if playing {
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

// vinylState tracks smooth turntable angular physics (spin-up & coast-down) and tonearm travel.
type vinylState struct {
	angleRad float64
	velocity float64 // rad/s
	armPos   float32 // 0.0 = parked, 1.0 = engaged on groove
	lastTick time.Time
}

const vinylTargetRadPerSec = 1.15 // ~11 RPM — smooth, hypnotic spin

func (v *vinylState) step(playing bool, now time.Time) bool {
	if v.lastTick.IsZero() {
		v.lastTick = now
		if playing {
			v.velocity = vinylTargetRadPerSec
			v.armPos = 1.0
		}
		return playing
	}
	dt := now.Sub(v.lastTick).Seconds()
	v.lastTick = now
	if dt < 0 {
		dt = 0
	}
	if dt > 0.25 {
		dt = 0.25
	}

	if playing {
		alpha := math.Min(1.0, dt*6.5)
		v.velocity += (vinylTargetRadPerSec - v.velocity) * alpha
		armAlpha := float32(math.Min(1.0, dt*9.0))
		v.armPos += (1.0 - v.armPos) * armAlpha
		if v.armPos > 0.995 {
			v.armPos = 1.0
		}
	} else {
		v.velocity *= math.Exp(-dt * 4.8)
		if v.velocity < 0.015 {
			v.velocity = 0
		}
		armAlpha := float32(math.Min(1.0, dt*8.5))
		v.armPos += (0.0 - v.armPos) * armAlpha
		if v.armPos < 0.005 {
			v.armPos = 0
		}
	}

	if v.velocity > 0 {
		v.angleRad = math.Mod(v.angleRad+v.velocity*dt, 2*math.Pi)
	}
	return v.needsAnim(playing)
}

func (v *vinylState) needsAnim(playing bool) bool {
	if playing {
		return true
	}
	return v.velocity > 0.015 || v.armPos > 0.005
}

func (v *vinylState) resetClock() {
	v.lastTick = time.Time{}
}

// DrawVinylAlbumArt renders a spinning circular vinyl record with subtle concentric micro-grooves,
// anisotropic specular sheen, rotated album art center label, and crisp center spindle hole.
func (c *canvas) DrawVinylAlbumArt(thumb *image.NRGBA, cx, cy, outerR float32, angleRad float64, accent rgba, lightSurface bool) {
	if outerR <= 2 {
		return
	}
	minX := int(math.Floor(float64(cx - outerR - 1.5)))
	maxX := int(math.Ceil(float64(cx + outerR + 1.5)))
	minY := int(math.Floor(float64(cy - outerR - 1.5)))
	maxY := int(math.Ceil(float64(cy + outerR + 1.5)))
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

	// Larger relative label radius for small taskbar icons so album art stays recognizable
	labelRatio := float32(0.68)
	if outerR < 16 {
		labelRatio = 0.74
	}
	labelR := outerR * labelRatio
	holeR := outerR * 0.145
	if holeR < 1.8 {
		holeR = 1.8
	}
	rimR := holeR + max32(1.0, outerR*0.045)

	cosA := float32(math.Cos(-angleRad))
	sinA := float32(math.Sin(-angleRad))

	var b image.Rectangle
	var sw, sh int
	hasThumb := thumb != nil && thumb.Bounds().Dx() > 0 && thumb.Bounds().Dy() > 0
	if hasThumb {
		b = thumb.Bounds()
		sw, sh = b.Dx(), b.Dy()
	}

	vinylBase := rgb(18, 20, 25)
	if lightSurface {
		vinylBase = rgb(24, 27, 34)
	}
	holeCol := rgb(10, 12, 16)
	if lightSurface {
		holeCol = rgb(228, 232, 238)
	}
	spindleRing := rgbaCol(255, 255, 255, 95)

	for py := minY; py < maxY; py++ {
		dy := float32(py) + 0.5 - cy
		dy2 := dy * dy
		for px := minX; px < maxX; px++ {
			dx := float32(px) + 0.5 - cx
			dist := float32(math.Sqrt(float64(dx*dx + dy2)))
			outerCov := clamp01(outerR - dist + 0.5)
			if outerCov <= 0.004 {
				continue
			}

			var col rgba
			if dist <= holeR {
				col = holeCol
			} else if dist <= rimR {
				// Crisp inner spindle collar
				col = blendRGB(vinylBase, rgb(220, 226, 236), 0.35)
				col.A = 255
			} else if dist <= labelR {
				// Center label (rotated album art or stylized accent gradient)
				if hasThumb {
					// Rotate (dx, dy) by -angleRad and map [-labelR, +labelR] to [0, sw/sh]
					rx := dx*cosA - dy*sinA
					ry := dx*sinA + dy*cosA
					u := (rx/(labelR*2) + 0.5) * float32(sw-1)
					v := (ry/(labelR*2) + 0.5) * float32(sh-1)
					ix := int(math.Floor(float64(u)))
					iy := int(math.Floor(float64(v)))
					tx := u - float32(ix)
					ty := v - float32(iy)
					if ix < 0 {
						ix = 0
						tx = 0
					} else if ix >= sw-1 {
						ix = sw - 2
						if ix < 0 {
							ix = 0
						}
						tx = 1
					}
					if iy < 0 {
						iy = 0
						ty = 0
					} else if iy >= sh-1 {
						iy = sh - 2
						if iy < 0 {
							iy = 0
						}
						ty = 1
					}
					ix2 := ix + 1
					if ix2 >= sw {
						ix2 = sw - 1
					}
					iy2 := iy + 1
					if iy2 >= sh {
						iy2 = sh - 1
					}
					p00 := thumb.NRGBAAt(b.Min.X+ix, b.Min.Y+iy)
					p10 := thumb.NRGBAAt(b.Min.X+ix2, b.Min.Y+iy)
					p01 := thumb.NRGBAAt(b.Min.X+ix, b.Min.Y+iy2)
					p11 := thumb.NRGBAAt(b.Min.X+ix2, b.Min.Y+iy2)
					lerp := func(a0, b0, c0, d0 uint8) uint8 {
						top := float32(a0)*(1-tx) + float32(b0)*tx
						bot := float32(c0)*(1-tx) + float32(d0)*tx
						return uint8(top*(1-ty) + bot*ty + 0.5)
					}
					col = rgba{
						R: lerp(p00.R, p10.R, p01.R, p11.R),
						G: lerp(p00.G, p10.G, p01.G, p11.G),
						B: lerp(p00.B, p10.B, p01.B, p11.B),
						A: 255,
					}
				} else {
					// Stylized rotating vinyl label when no thumbnail is present
					ang := math.Atan2(float64(dy), float64(dx)) - angleRad
					t := 0.35 + 0.35*math.Cos(ang)
					col = blendRGB(rgb(28, 33, 46), accent, t)
					col.A = 255
				}
				// Soft seam blend at the edge of the center label
				if labelR-dist < 1.0 {
					t := clamp01(labelR - dist)
					col = blendRGB(vinylBase, col, float64(t))
					col.A = 255
				}
			} else {
				// Dark vinyl groove zone with subtle concentric ripples + diagonal sheen
				grooveFreq := float64(outerR) * 0.42
				if grooveFreq < 6 {
					grooveFreq = 6
				}
				groove := 0.5 + 0.5*math.Sin(float64(dist-labelR)*1.75)
				// Anisotropic vinyl sheen along two opposing diagonal bands
				ang := math.Atan2(float64(dy), float64(dx))
				sheen := math.Pow(math.Max(0, math.Cos(2.0*(ang+0.68))), 4.0)
				lift := 0.05*groove + 0.22*sheen
				if outerR-dist < 1.3 {
					lift += 0.14 // subtle outer bevel highlight
				}
				col = blendRGB(vinylBase, rgb(240, 245, 255), lift)
				col.A = 255
			}

			c.blendPixel(px, py, col, outerCov)
		}
	}

	// Crisp spindle highlight & outer micro-stroke
	c.StrokeCircle(cx, cy, holeR+0.3, max32(0.8, outerR*0.03), spindleRing)
}

// DrawCircularProgressRing renders a clean clockwise circular progress ring starting at 12 o'clock.
func (c *canvas) DrawCircularProgressRing(cx, cy, r, strokeW, progress float32, trackCol, fillCol rgba) {
	if r <= 1 || strokeW <= 0.3 {
		return
	}
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}

	halfSW := strokeW * 0.5
	pad := r + halfSW + 1.5
	minX := int(math.Floor(float64(cx - pad)))
	maxX := int(math.Ceil(float64(cx + pad)))
	minY := int(math.Floor(float64(cy - pad)))
	maxY := int(math.Ceil(float64(cy + pad)))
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

	sweep := float64(progress) * 2.0 * math.Pi

	for py := minY; py < maxY; py++ {
		dy := float32(py) + 0.5 - cy
		dy2 := dy * dy
		for px := minX; px < maxX; px++ {
			dx := float32(px) + 0.5 - cx
			dist := float32(math.Sqrt(float64(dx*dx + dy2)))
			ringCov := clamp01(halfSW - float32(math.Abs(float64(dist-r))) + 0.5)
			if ringCov <= 0.004 {
				continue
			}

			// Base track ring
			if trackCol.A > 0 {
				c.blendPixel(px, py, trackCol, ringCov)
			}

			// Active clockwise progress arc from 12 o'clock (-pi/2)
			if progress > 0.004 && fillCol.A > 0 {
				ang := math.Atan2(float64(dy), float64(dx)) + math.Pi/2.0
				if ang < 0 {
					ang += 2.0 * math.Pi
				}
				if progress >= 0.996 {
					c.blendPixel(px, py, fillCol, ringCov)
				} else if ang <= sweep {
					c.blendPixel(px, py, fillCol, ringCov)
				}
			}
		}
	}

	// Rounded caps for the progress arc
	if progress > 0.004 && progress < 0.996 && fillCol.A > 0 {
		startX := cx
		startY := cy - r
		endAng := sweep - math.Pi/2.0
		endX := cx + r*float32(math.Cos(endAng))
		endY := cy + r*float32(math.Sin(endAng))
		c.FillCircle(startX, startY, halfSW, fillCol)
		c.FillCircle(endX, endY, halfSW, fillCol)
	}
}

// DrawVinylTonearm renders a minimalist metallic turntable tonearm that smoothly swings onto
// the vinyl record (engage=1.0) when playing and parks neatly off the disc (engage=0.0) when paused.
func (c *canvas) DrawVinylTonearm(cx, cy, discR, engage, s float32, accent rgba, lightSurface bool) {
	if discR < 16 {
		return
	}
	if engage < 0 {
		engage = 0
	}
	if engage > 1 {
		engage = 1
	}

	// Pivot tucked neatly in the top-right corner outside the disc
	pivotX := cx + discR*0.98
	pivotY := cy - discR*0.86

	// Swing angle: parked (~14 deg off vertical right) -> engaged (~34 deg inward onto record groove)
	parkedAng := 1.44  // radians (~82 deg from +X, pointing almost straight down beside disc)
	engagedAng := 1.88 // radians (~108 deg from +X, angled onto outer vinyl groove)
	ang := parkedAng + (engagedAng-parkedAng)*float64(engage)

	armLen := discR * 1.18
	elbowLen := armLen * 0.78
	elbowX := pivotX + elbowLen*float32(math.Cos(ang))
	elbowY := pivotY + elbowLen*float32(math.Sin(ang))

	// Slight inward bend for the headshell
	headAng := ang + 0.34
	headLen := armLen * 0.28
	tipX := elbowX + headLen*float32(math.Cos(headAng))
	tipY := elbowY + headLen*float32(math.Sin(headAng))

	// Soft drop shadow under tonearm
	shCol := rgbaCol(0, 0, 0, 75)
	c.DrawLine(pivotX, pivotY+1.2*s, elbowX, elbowY+1.2*s, 2.0*s, shCol)
	c.DrawLine(elbowX, elbowY+1.2*s, tipX, tipY+1.2*s, 2.2*s, shCol)

	armCol := rgb(208, 214, 224)
	pivotBg := rgb(34, 38, 46)
	pivotRing := rgb(148, 158, 174)
	if lightSurface {
		armCol = rgb(72, 80, 94)
		pivotBg = rgb(226, 232, 240)
		pivotRing = rgb(100, 110, 126)
	}

	// Arm tube + angled headshell
	c.DrawLine(pivotX, pivotY, elbowX, elbowY, 1.75*s, armCol)
	c.DrawLine(elbowX, elbowY, tipX, tipY, 2.6*s, armCol)

	// Tiny accent stylus indicator dot on headshell when engaged
	if engage > 0.55 {
		dotAlpha := uint8(clamp01((engage-0.55)/0.45) * 235)
		c.FillCircle(tipX, tipY, 1.45*s, rgbaCol(accent.R, accent.G, accent.B, dotAlpha))
	}

	// Pivot gimbal base
	pR := 4.4 * s
	c.FillCircle(pivotX, pivotY, pR, pivotBg)
	c.StrokeCircle(pivotX, pivotY, pR, 1.1*s, pivotRing)
	c.FillCircle(pivotX, pivotY, 1.6*s, armCol)
}

// DrawMediaMicIcon renders a crisp vector microphone glyph with an optional diagonal mute slash.
func (c *canvas) DrawMediaMicIcon(x, y, sz float32, muted bool, col rgba) {
	if sz <= 2 {
		return
	}
	u := sz / 16.0
	sw := max32(1.35*u, 1.15)
	cx := x + sz*0.5

	// Capsule (pill shape)
	capW := 5.2 * u
	capH := 8.2 * u
	capX := cx - capW*0.5
	capY := y + 1.4*u
	c.FillRoundedRect(capX, capY, capW, capH, capW*0.5, col)

	// U-shaped cradle around bottom half of capsule
	cradleR := 4.4 * u
	cradleCY := y + 6.8*u
	const segs = 10
	prevX := cx - cradleR
	prevY := cradleCY
	for i := 1; i <= segs; i++ {
		ang := math.Pi * float64(i) / float64(segs) // 0..pi across bottom semicircle
		nx := cx - cradleR*float32(math.Cos(ang))
		ny := cradleCY + cradleR*float32(math.Sin(ang))
		c.DrawLine(prevX, prevY, nx, ny, sw, col)
		prevX, prevY = nx, ny
	}

	// Stem & base
	stemTop := cradleCY + cradleR
	stemBot := y + 14.2*u
	c.DrawLine(cx, stemTop, cx, stemBot, sw, col)
	c.DrawLine(cx-3.1*u, stemBot, cx+3.1*u, stemBot, sw, col)

	// Diagonal mute slash when muted
	if muted {
		c.DrawLine(x+2.0*u, y+2.0*u, x+14.0*u, y+14.0*u, max32(1.85*u, 1.5), col)
	}
}

// DrawStarIcon draws a crisp 5-point star centered at (cx, cy) with outer radius r.
func (c *canvas) DrawStarIcon(cx, cy, r float32, filled bool, col rgba) {
	if r <= 1.5 {
		return
	}
	innerR := r * 0.44
	var pts [10][2]float32
	for i := 0; i < 10; i++ {
		ang := -math.Pi/2 + float64(i)*math.Pi/5.0
		rad := r
		if i%2 == 1 {
			rad = innerR
		}
		pts[i][0] = cx + rad*float32(math.Cos(ang))
		pts[i][1] = cy + rad*float32(math.Sin(ang))
	}
	if filled {
		for i := 0; i < 10; i++ {
			next := (i + 1) % 10
			c.fillTriangle(cx, cy, pts[i][0], pts[i][1], pts[next][0], pts[next][1], col)
		}
		return
	}
	sw := max32(1.05, r*0.20)
	for i := 0; i < 10; i++ {
		next := (i + 1) % 10
		c.DrawLine(pts[i][0], pts[i][1], pts[next][0], pts[next][1], sw, col)
	}
}

// DrawEyeIcon draws a crisp eye (visible) or eye-with-slash (hidden) icon centered at (cx, cy).
func (c *canvas) DrawEyeIcon(cx, cy, sz float32, slashed bool, col rgba) {
	if sz <= 2 {
		return
	}
	hw := sz * 0.46
	hh := sz * 0.28
	sw := max32(1.1, sz*0.105)

	// Upper and lower eyelid arcs
	const segs = 8
	prevUX, prevUY := cx-hw, cy
	prevLX, prevLY := cx-hw, cy
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		nx := cx - hw + float32(t)*hw*2
		arc := float32(math.Sin(t * math.Pi))
		uy := cy - hh*arc
		ly := cy + hh*arc
		c.DrawLine(prevUX, prevUY, nx, uy, sw, col)
		c.DrawLine(prevLX, prevLY, nx, ly, sw, col)
		prevUX, prevUY = nx, uy
		prevLX, prevLY = nx, ly
	}
	// Pupil
	c.FillCircle(cx, cy, sz*0.14, col)

	if slashed {
		c.DrawLine(cx-hw*0.85, cy-hh*1.15, cx+hw*0.85, cy+hh*1.15, max32(1.3, sz*0.12), col)
	}
}

// ResolveMediaAppBadge determines the best brand icon key and compact pill label for a media session.
// For browser sessions playing YouTube / YouTube Music / Spotify / SoundCloud, it surfaces the service logo.
func ResolveMediaAppBadge(sess media.SessionInfo) (iconKey string, label string) {
	idLow := strings.ToLower(sess.ID)
	appLow := strings.ToLower(sess.AppName)
	albumLow := strings.ToLower(sess.Album)
	titleLow := strings.ToLower(sess.Title)

	// 1. Direct app match by AUMID / friendly app name
	switch {
	case strings.Contains(idLow, "spotify") || appLow == "spotify":
		return "spotify", "Spotify"
	case strings.Contains(idLow, "youtubemusic") || strings.Contains(idLow, "ytmusic") || strings.Contains(idLow, "cinhimbnkkae") || appLow == "youtube music":
		return "ytmusic", "YT Music"
	case strings.Contains(idLow, "youtube") || appLow == "youtube":
		return "youtube", "YouTube"
	case strings.Contains(idLow, "applemusic") || strings.Contains(idLow, "itunes") || appLow == "apple music":
		return "applemusic", "Apple Music"
	case strings.Contains(idLow, "tidal") || appLow == "tidal":
		return "tidal", "TIDAL"
	case strings.Contains(idLow, "deezer") || appLow == "deezer":
		return "deezer", "Deezer"
	case strings.Contains(idLow, "soundcloud") || appLow == "soundcloud":
		return "soundcloud", "SoundCloud"
	case strings.Contains(idLow, "amazonmusic") || appLow == "amazon music":
		return "amazonmusic", "Amazon"
	case strings.Contains(idLow, "vlc") || appLow == "vlc":
		return "vlc", "VLC"
	case strings.Contains(idLow, "discord") || appLow == "discord":
		return "discord", "Discord"
	}

	// 2. Browser session playing a recognizable streaming service (e.g. YouTube Music / YouTube in Chrome)
	isBrowser := strings.Contains(idLow, "chrome") || strings.Contains(idLow, "edge") ||
		strings.Contains(idLow, "firefox") || strings.Contains(idLow, "308046b0af4a39cb") ||
		strings.Contains(idLow, "opera") || strings.Contains(idLow, "brave") ||
		strings.Contains(idLow, "vivaldi") || strings.Contains(idLow, "zen")
	if isBrowser {
		switch {
		case strings.Contains(albumLow, "youtube music") || strings.Contains(titleLow, "youtube music"):
			return "ytmusic", "YT Music"
		case albumLow == "youtube" || strings.Contains(albumLow, "youtube") || strings.HasSuffix(titleLow, " - youtube"):
			return "youtube", "YouTube"
		case strings.Contains(albumLow, "spotify") || strings.Contains(titleLow, "spotify"):
			return "spotify", "Spotify"
		case strings.Contains(albumLow, "soundcloud") || strings.Contains(titleLow, "soundcloud"):
			return "soundcloud", "SoundCloud"
		}
		switch {
		case strings.Contains(idLow, "chrome") || appLow == "chrome":
			return "chrome", "Chrome"
		case strings.Contains(idLow, "edge") || appLow == "edge":
			return "edge", "Edge"
		case strings.Contains(idLow, "firefox") || idLow == "308046b0af4a39cb" || appLow == "firefox":
			return "firefox", "Firefox"
		case strings.Contains(idLow, "opera") || appLow == "opera":
			return "opera", "Opera"
		case strings.Contains(idLow, "brave") || appLow == "brave":
			return "brave", "Brave"
		}
	}

	lbl := strings.TrimSpace(sess.AppName)
	if lbl == "" {
		lbl = "Media"
	}
	return "generic", lbl
}

// DrawMediaAppLogo renders a crisp, SDF-antialiased vector brand logo for common media apps
// and browsers inside (x, y, sz, sz).
func (c *canvas) DrawMediaAppLogo(iconKey string, x, y, sz float32, fallbackCol rgba) {
	if sz <= 2 {
		return
	}
	cx := x + sz*0.5
	cy := y + sz*0.5
	r := sz * 0.48
	u := sz / 16.0

	drawArc := func(acx, acy, ar, a0, a1, sw float32, col rgba) {
		const segs = 10
		px := acx + ar*float32(math.Cos(float64(a0)))
		py := acy + ar*float32(math.Sin(float64(a0)))
		for i := 1; i <= segs; i++ {
			t := float32(i) / float32(segs)
			a := a0 + (a1-a0)*t
			nx := acx + ar*float32(math.Cos(float64(a)))
			ny := acy + ar*float32(math.Sin(float64(a)))
			c.DrawLine(px, py, nx, ny, sw, col)
			px, py = nx, ny
		}
	}

	switch iconKey {
	case "spotify":
		// Spotify vibrant green circle + 3 curved soundwaves
		c.FillCircle(cx, cy, r, rgb(29, 185, 84))
		waveCol := rgb(14, 18, 22)
		drawArc(cx-0.4*u, cy+6.2*u, 9.6*u, -1.96, -1.06, max32(1.25*u, 1.0), waveCol)
		drawArc(cx-0.3*u, cy+5.8*u, 7.1*u, -1.96, -1.08, max32(1.10*u, 0.9), waveCol)
		drawArc(cx-0.2*u, cy+5.4*u, 4.8*u, -1.94, -1.10, max32(0.95*u, 0.8), waveCol)

	case "ytmusic":
		// YouTube Music red disc + crisp white inner ring + white play triangle
		c.FillCircle(cx, cy, r, rgb(255, 0, 51))
		c.StrokeCircle(cx, cy, r*0.64, max32(1.0*u, 0.85), rgb(255, 255, 255))
		c.fillTriangle(
			cx-1.6*u, cy-2.4*u,
			cx+2.8*u, cy,
			cx-1.6*u, cy+2.4*u,
			rgb(255, 255, 255),
		)

	case "youtube":
		// YouTube red rounded rectangle + white play triangle
		rw := sz * 0.94
		rh := sz * 0.68
		rx := cx - rw/2
		ry := cy - rh/2
		c.FillRoundedRect(rx, ry, rw, rh, 3.2*u, rgb(255, 0, 51))
		c.fillTriangle(
			cx-1.7*u, cy-2.5*u,
			cx+2.7*u, cy,
			cx-1.7*u, cy+2.5*u,
			rgb(255, 255, 255),
		)

	case "chrome":
		// Chrome 3-sector wheel (Red top, Yellow right, Green bottom-left) + white ring + blue core
		minX := int(math.Floor(float64(cx - r - 1)))
		maxX := int(math.Ceil(float64(cx + r + 1)))
		minY := int(math.Floor(float64(cy - r - 1)))
		maxY := int(math.Ceil(float64(cy + r + 1)))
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
		cRed := rgb(234, 67, 53)
		cYel := rgb(251, 188, 5)
		cGrn := rgb(52, 168, 83)
		for py := minY; py < maxY; py++ {
			dy := float32(py) + 0.5 - cy
			for px := minX; px < maxX; px++ {
				dx := float32(px) + 0.5 - cx
				dist := float32(math.Hypot(float64(dx), float64(dy)))
				cov := clamp01(r - dist + 0.5)
				if cov <= 0.004 {
					continue
				}
				ang := math.Atan2(float64(dy), float64(dx)) // -pi..pi
				var col rgba
				switch {
				case ang >= -2.62 && ang < -0.52:
					col = cRed
				case ang >= -0.52 && ang < 1.57:
					col = cYel
				default:
					col = cGrn
				}
				c.blendPixel(px, py, col, cov)
			}
		}
		c.FillCircle(cx, cy, r*0.50, rgb(255, 255, 255))
		c.FillCircle(cx, cy, r*0.38, rgb(66, 133, 244))

	case "edge":
		// Edge teal-to-blue swirl
		c.FillCircle(cx, cy, r, rgb(0, 120, 215))
		drawArc(cx, cy, r*0.62, -2.5, 0.4, max32(2.4*u, 1.8), rgb(56, 224, 180))
		c.FillCircle(cx-0.6*u, cy+1.0*u, r*0.34, rgb(14, 165, 233))

	case "firefox":
		// Firefox purple globe + fiery orange crescent
		c.FillCircle(cx, cy, r*0.82, rgb(117, 66, 229))
		drawArc(cx, cy, r*0.76, -0.7, 3.6, max32(2.4*u, 1.8), rgb(255, 113, 57))
		drawArc(cx+0.6*u, cy-0.8*u, r*0.58, -1.3, 0.2, max32(1.7*u, 1.3), rgb(255, 204, 51))

	case "opera":
		// Opera red O ring
		c.FillCircle(cx, cy, r, rgb(255, 27, 45))
		c.FillRoundedRect(cx-r*0.36, cy-r*0.58, r*0.72, r*1.16, r*0.36, rgb(255, 255, 255))

	case "brave":
		// Brave orange rounded crest + white geometric mark
		c.FillRoundedRect(x+1.2*u, y+1.0*u, sz-2.4*u, sz-2.0*u, 4.0*u, rgb(251, 84, 43))
		c.fillTriangle(cx, cy-3.8*u, cx+3.4*u, cy+0.4*u, cx, cy+4.2*u, rgb(255, 255, 255))
		c.fillTriangle(cx, cy-3.8*u, cx-3.4*u, cy+0.4*u, cx, cy+4.2*u, rgb(255, 255, 255))

	case "applemusic":
		// Apple Music pink-red rounded tile + white double note
		c.FillRoundedRect(x+0.8*u, y+0.8*u, sz-1.6*u, sz-1.6*u, 3.6*u, rgb(250, 36, 60))
		wCol := rgb(255, 255, 255)
		c.FillCircle(x+5.8*u, y+11.2*u, 1.5*u, wCol)
		c.FillCircle(x+10.4*u, y+10.2*u, 1.5*u, wCol)
		c.DrawLine(x+7.0*u, y+10.8*u, x+7.0*u, y+5.0*u, max32(1.25*u, 1.0), wCol)
		c.DrawLine(x+11.6*u, y+9.8*u, x+11.6*u, y+4.0*u, max32(1.25*u, 1.0), wCol)
		c.DrawLine(x+6.8*u, y+5.0*u, x+11.8*u, y+4.0*u, max32(1.6*u, 1.2), wCol)

	case "deezer":
		// Deezer purple tile + bright equalizer bars
		c.FillRoundedRect(x+0.8*u, y+0.8*u, sz-1.6*u, sz-1.6*u, 3.6*u, rgb(162, 56, 255))
		wCol := rgb(255, 255, 255)
		c.FillRoundedRect(x+3.6*u, y+8.6*u, 1.9*u, 3.8*u, 0.9*u, wCol)
		c.FillRoundedRect(x+6.8*u, y+5.2*u, 1.9*u, 7.2*u, 0.9*u, wCol)
		c.FillRoundedRect(x+10.0*u, y+6.8*u, 1.9*u, 5.6*u, 0.9*u, wCol)

	case "tidal":
		// TIDAL black disc + 4 white diamonds
		c.FillCircle(cx, cy, r, rgb(15, 17, 22))
		dR := 1.65 * u
		drawDiamond := func(dx, dy float32) {
			c.fillTriangle(dx, dy-dR, dx+dR, dy, dx, dy+dR, rgb(255, 255, 255))
			c.fillTriangle(dx, dy-dR, dx-dR, dy, dx, dy+dR, rgb(255, 255, 255))
		}
		drawDiamond(cx-3.1*u, cy-1.2*u)
		drawDiamond(cx, cy-1.2*u)
		drawDiamond(cx+3.1*u, cy-1.2*u)
		drawDiamond(cx, cy+2.0*u)

	case "soundcloud":
		// SoundCloud orange disc + white wave bars
		c.FillCircle(cx, cy, r, rgb(255, 85, 0))
		wCol := rgb(255, 255, 255)
		c.FillRoundedRect(x+3.8*u, y+7.6*u, 1.3*u, 3.6*u, 0.6*u, wCol)
		c.FillRoundedRect(x+5.8*u, y+6.2*u, 1.3*u, 5.0*u, 0.6*u, wCol)
		c.FillRoundedRect(x+7.8*u, y+5.2*u, 4.4*u, 6.0*u, 2.2*u, wCol)

	case "vlc":
		// VLC orange traffic cone + white stripe
		c.fillTriangle(cx, y+1.6*u, cx+5.6*u, y+13.6*u, cx-5.6*u, y+13.6*u, rgb(255, 136, 0))
		c.FillRoundedRect(cx-3.4*u, y+7.4*u, 6.8*u, 2.1*u, 0.6*u, rgb(255, 255, 255))
		c.FillRoundedRect(cx-6.2*u, y+12.4*u, 12.4*u, 2.0*u, 0.9*u, rgb(230, 112, 0))

	case "discord":
		// Discord blurple badge + white Clyde eyes
		c.FillRoundedRect(x+0.8*u, y+1.4*u, sz-1.6*u, sz-2.8*u, 4.0*u, rgb(88, 101, 242))
		c.FillCircle(cx-2.4*u, cy+0.3*u, 1.5*u, rgb(255, 255, 255))
		c.FillCircle(cx+2.4*u, cy+0.3*u, 1.5*u, rgb(255, 255, 255))

	case "amazonmusic":
		// Amazon Music cyan disc + white smile arc
		c.FillCircle(cx, cy, r, rgb(0, 168, 225))
		drawArc(cx, cy-1.8*u, 5.2*u, 0.45, 2.68, max32(1.5*u, 1.15), rgb(255, 255, 255))

	default:
		// Generic accent disc + crisp white music note
		c.FillCircle(cx, cy, r, fallbackCol)
		wCol := rgb(255, 255, 255)
		c.FillCircle(cx-1.4*u, cy+2.0*u, 1.6*u, wCol)
		c.DrawLine(cx-0.1*u, cy+1.6*u, cx-0.1*u, cy-3.6*u, max32(1.3*u, 1.0), wCol)
		c.DrawLine(cx-0.2*u, cy-3.6*u, cx+3.2*u, cy-2.4*u, max32(1.4*u, 1.0), wCol)
	}
}

// DrawVoiceLevelMeter renders a sleek segmented live audio level meter inside (x, y, w, h).
func (c *canvas) DrawVoiceLevelMeter(x, y, w, h float32, peak float32, muted bool, trackCol, lowCol, midCol, highCol rgba) {
	if w <= 8 || h <= 1.5 {
		return
	}
	const segs = 16
	gap := max32(1.5, h*0.45)
	segW := (w - gap*float32(segs-1)) / float32(segs)
	if segW < 2 {
		// Fallback to continuous bar on very narrow widths
		c.FillRoundedRect(x, y, w, h, h/2, trackCol)
		if !muted && peak > 0.01 {
			p := float32(math.Sqrt(float64(clamp01(peak))))
			c.FillRoundedRect(x, y, w*p, h, h/2, lowCol)
		}
		return
	}
	// Perceptual boost so normal speech illuminates the meter clearly
	level := float32(0)
	if !muted && peak > 0.005 {
		level = float32(math.Sqrt(float64(clamp01(peak))))
	}
	lit := int(math.Round(float64(level * float32(segs))))
	r := h / 2
	for i := 0; i < segs; i++ {
		sx := x + float32(i)*(segW+gap)
		col := trackCol
		if i < lit {
			frac := float32(i+1) / float32(segs)
			switch {
			case frac > 0.82:
				col = highCol
			case frac > 0.60:
				col = midCol
			default:
				col = lowCol
			}
		}
		c.FillRoundedRect(sx, y, segW, h, r, col)
	}
}
