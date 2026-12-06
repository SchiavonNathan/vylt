//go:build windows

package ui

import (
	"bytes"
	"embed"
	"image/png"
	"math"
	"sync"

	"vylt/internal/battery"
)

//go:embed brands/*.png
var embeddedBrandsFS embed.FS

type brandMask struct {
	w, h  int
	alpha []uint8
}

var (
	brandMaskOnce  sync.Once
	brandMaskCache map[battery.BrandID]*brandMask
)

func loadBrandMask(id battery.BrandID) *brandMask {
	brandMaskOnce.Do(func() {
		brandMaskCache = make(map[battery.BrandID]*brandMask)
		for _, b := range battery.AllBrands() {
			raw, err := embeddedBrandsFS.ReadFile("brands/" + string(b.ID) + ".png")
			if err != nil {
				continue
			}
			img, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				continue
			}
			bounds := img.Bounds()
			w, h := bounds.Dx(), bounds.Dy()
			alpha := make([]uint8, w*h)
			for py := 0; py < h; py++ {
				for px := 0; px < w; px++ {
					_, _, _, a := img.At(bounds.Min.X+px, bounds.Min.Y+py).RGBA()
					alpha[py*w+px] = uint8(a >> 8)
				}
			}
			brandMaskCache[b.ID] = &brandMask{w: w, h: h, alpha: alpha}
		}
	})
	return brandMaskCache[id]
}

// DrawBrandMask renders an embedded monochrome brand alpha-mask into (x, y, drawW, drawH)
// tinted to col using true area-box downsampling so official logos stay razor-sharp at any DPI.
func (c *canvas) DrawBrandMask(m *brandMask, x, y, drawW, drawH float32, col rgba) {
	if m == nil || m.w <= 0 || m.h <= 0 || drawW <= 1 || drawH <= 1 {
		return
	}
	minX := int(math.Floor(float64(x)))
	maxX := int(math.Ceil(float64(x + drawW)))
	minY := int(math.Floor(float64(y)))
	maxY := int(math.Ceil(float64(y + drawH)))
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

	scaleX := float32(m.w) / drawW
	scaleY := float32(m.h) / drawH

	for py := minY; py < maxY; py++ {
		sy0 := (float32(py) - y) * scaleY
		sy1 := (float32(py+1) - y) * scaleY
		if sy1 <= 0 || sy0 >= float32(m.h) {
			continue
		}
		if sy0 < 0 {
			sy0 = 0
		}
		if sy1 > float32(m.h) {
			sy1 = float32(m.h)
		}
		iy0 := int(math.Floor(float64(sy0)))
		iy1 := int(math.Ceil(float64(sy1))) - 1
		if iy1 >= m.h {
			iy1 = m.h - 1
		}

		for px := minX; px < maxX; px++ {
			sx0 := (float32(px) - x) * scaleX
			sx1 := (float32(px+1) - x) * scaleX
			if sx1 <= 0 || sx0 >= float32(m.w) {
				continue
			}
			if sx0 < 0 {
				sx0 = 0
			}
			if sx1 > float32(m.w) {
				sx1 = float32(m.w)
			}
			ix0 := int(math.Floor(float64(sx0)))
			ix1 := int(math.Ceil(float64(sx1))) - 1
			if ix1 >= m.w {
				ix1 = m.w - 1
			}

			var sum, area float32
			for iy := iy0; iy <= iy1; iy++ {
				wy := min32(sy1, float32(iy+1)) - max32(sy0, float32(iy))
				if wy <= 0 {
					continue
				}
				rowOff := iy * m.w
				for ix := ix0; ix <= ix1; ix++ {
					wx := min32(sx1, float32(ix+1)) - max32(sx0, float32(ix))
					if wx <= 0 {
						continue
					}
					w := wx * wy
					sum += (float32(m.alpha[rowOff+ix]) / 255.0) * w
					area += w
				}
			}
			if area > 0 {
				cov := sum / area
				if cov > 0.008 {
					c.blendPixel(px, py, col, cov)
				}
			}
		}
	}
}

// brandLogoBox computes the aspect-preserving draw width and height of brand inside a slot of maxH and maxW.
func brandLogoBox(id battery.BrandID, maxW, maxH float32) (drawW, drawH float32) {
	m := loadBrandMask(id)
	if m == nil || m.w <= 0 || m.h <= 0 {
		return 0, 0
	}
	aspect := float32(m.w) / float32(m.h)
	drawH = maxH
	drawW = drawH * aspect
	if drawW > maxW {
		drawW = maxW
		drawH = drawW / aspect
	}
	return drawW, drawH
}

// DrawBrandIcon draws the official embedded monochrome logo centered inside (x, y, maxW, maxH).
func (c *canvas) DrawBrandIcon(brand battery.BrandID, x, y, maxW, maxH float32, col rgba) {
	m := loadBrandMask(brand)
	if m == nil {
		return
	}
	dw, dh := brandLogoBox(brand, maxW, maxH)
	if dw <= 0 || dh <= 0 {
		return
	}
	c.DrawBrandMask(m, x+(maxW-dw)/2, y+(maxH-dh)/2, dw, dh, col)
}

// MeasureBrandSeal returns the rendered width of a monochrome Nordic Bento brand seal pill of height h.
func (c *canvas) MeasureBrandSeal(brand battery.BrandInfo, h, s float32, showText bool) float32 {
	if brand.ID == battery.BrandUnknown || loadBrandMask(brand.ID) == nil {
		return 0
	}
	// Wordmark logos (8BitDo, Sony, Samsung, JBL, HyperX, Lamzu, Glorious, Rapoo, Astro)
	// already spell the brand name cleanly inside their official logo — never duplicate text beside them.
	if brand.IsWordmark {
		maxW := 30 * s
		if showText {
			maxW = 54 * s
		}
		dw, _ := brandLogoBox(brand.ID, maxW, h*0.56)
		padX := 4.5 * s
		if showText {
			padX = 6 * s
		}
		w := dw + padX*2
		if w < h {
			w = h
		}
		return w
	}

	if !showText || brand.Label == "" {
		dw, _ := brandLogoBox(brand.ID, h*1.15, h*0.64)
		w := dw + 7*s
		if w < h {
			w = h
		}
		return w
	}

	dw, _ := brandLogoBox(brand.ID, h*1.05, h*0.62)
	txtW := c.MeasureUIText(brand.Label, 8.8*s, fwBold)
	return 5.5*s + dw + 4*s + txtW + 6.5*s
}

// DrawBrandSeal draws a compact Nordic Bento monochrome brand seal (official logo or emblem + label)
// adapted to the active theme palette and returns the rendered width.
func (c *canvas) DrawBrandSeal(brand battery.BrandInfo, x, y, h, s float32, showText bool, bg, border, fg rgba) float32 {
	m := loadBrandMask(brand.ID)
	if brand.ID == battery.BrandUnknown || m == nil {
		return 0
	}
	w := c.MeasureBrandSeal(brand, h, s, showText)
	r := 6 * s
	if r > h/2 {
		r = h / 2
	}
	if bg.A > 0 {
		c.FillRoundedRect(x, y, w, h, r, bg)
	}
	if border.A > 0 {
		c.StrokeRoundedRect(x, y, w, h, r, 0.9*s, border)
	}

	if brand.IsWordmark || !showText || brand.Label == "" {
		maxW := w - 8*s
		maxH := h * 0.62
		if brand.IsWordmark {
			maxH = h * 0.58
		}
		dw, dh := brandLogoBox(brand.ID, maxW, maxH)
		c.DrawBrandMask(m, x+(w-dw)/2, y+(h-dh)/2, dw, dh, fg)
		return w
	}

	dw, dh := brandLogoBox(brand.ID, h*1.05, h*0.62)
	iconX := x + 5.5*s
	iconY := y + (h-dh)/2
	c.DrawBrandMask(m, iconX, iconY, dw, dh, fg)
	txtX := iconX + dw + 4*s
	txtW := w - (txtX - x) - 5*s
	c.DrawUIText(brand.Label, txtX, y, txtW, h, 8.8*s, fwBold, fg, dtLeft)
	return w
}
