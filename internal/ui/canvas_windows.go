//go:build windows

package ui

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/battery"
	"vylt/internal/brand"
)

var (
	procCreateDIBSection      = modGdi32.NewProc("CreateDIBSection")
	procCreateBitmap          = modGdi32.NewProc("CreateBitmap")
	procCreateFontW           = modGdi32.NewProc("CreateFontW")
	procSetBkMode             = modGdi32.NewProc("SetBkMode")
	procSetTextColor          = modGdi32.NewProc("SetTextColor")
	procGetTextExtentPoint32W = modGdi32.NewProc("GetTextExtentPoint32W")
	procDrawTextW             = modUser32.NewProc("DrawTextW")
	procCreateIconIndirect    = modUser32.NewProc("CreateIconIndirect")
)

const (
	biRGB                     = 0
	spiGetClientAreaAnimation = 0x1042
	dibRGBColors      = 0
	transparentBkMode   = 1
	antialiasedQuality  = 4
	cleartypeQuality    = 5
	fwRegular         = 400
	fwMedium          = 500
	fwSemibold        = 600
	fwBold            = 700

	dtLeft         = 0x00000000
	dtCenter       = 0x00000001
	dtRight        = 0x00000002
	dtVCenter      = 0x00000004
	dtWordBreak    = 0x00000010
	dtSingleLine   = 0x00000020
	dtNoPrefix     = 0x00000800
	dtEndEllipsis  = 0x00008000
)

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type bitmapInfo struct {
	BmiHeader bitmapInfoHeader
	BmiColors [1]uint32
}

type iconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

// rgba represents an sRGB color.
type rgba struct {
	R, G, B, A uint8
}

func rgb(r, g, b uint8) rgba {
	return rgba{R: r, G: g, B: b, A: 255}
}

func rgbaCol(r, g, b, a uint8) rgba {
	return rgba{R: r, G: g, B: b, A: a}
}

// canvas wraps a top-down 32-bit BGRA Win32 DIBSection so we can combine
// pixel-perfect SDF antialiased vector drawing in Go with native Windows ClearType DrawTextW.
type canvas struct {
	w, h   int
	hdc    uintptr
	hbmp   uintptr
	oldBmp uintptr
	pixels []byte // BGRA top-down, stride = w*4
}

func newCanvas(refDC uintptr, w, h int) *canvas {
	hdc, _, _ := procCreateCompatibleDC.Call(refDC)
	var bmi bitmapInfo
	bmi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bmi.BmiHeader))
	bmi.BmiHeader.BiWidth = int32(w)
	bmi.BmiHeader.BiHeight = -int32(h) // top-down DIB
	bmi.BmiHeader.BiPlanes = 1
	bmi.BmiHeader.BiBitCount = 32
	bmi.BmiHeader.BiCompression = biRGB

	var bits unsafe.Pointer
	hbmp, _, _ := procCreateDIBSection.Call(
		hdc,
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0, 0,
	)
	if hbmp == 0 || bits == nil {
		procDeleteDC.Call(hdc)
		return nil
	}
	oldBmp, _, _ := procSelectObject.Call(hdc, hbmp)
	pix := unsafe.Slice((*byte)(bits), w*h*4)
	return &canvas{
		w:      w,
		h:      h,
		hdc:    hdc,
		hbmp:   hbmp,
		oldBmp: oldBmp,
		pixels: pix,
	}
}

func (c *canvas) Close() {
	if c == nil {
		return
	}
	procSelectObject.Call(c.hdc, c.oldBmp)
	procDeleteObject.Call(c.hbmp)
	procDeleteDC.Call(c.hdc)
}

func (c *canvas) BlitTo(dstDC uintptr) {
	procBitBlt.Call(dstDC, 0, 0, uintptr(c.w), uintptr(c.h), c.hdc, 0, 0, srcCopy)
}

func (c *canvas) ToImage() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, c.w, c.h))
	for i := 0; i < c.w*c.h; i++ {
		off := i * 4
		b := c.pixels[off]
		g := c.pixels[off+1]
		r := c.pixels[off+2]
		a := c.pixels[off+3]
		// Ensure opaque alpha when rendered for window background
		if a == 0 {
			a = 255
		}
		img.SetNRGBA(i%c.w, i/c.w, color.NRGBA{R: r, G: g, B: b, A: a})
	}
	return img
}

func (c *canvas) Clear(col rgba) {
	for i := 0; i < len(c.pixels); i += 4 {
		c.pixels[i] = col.B
		c.pixels[i+1] = col.G
		c.pixels[i+2] = col.R
		c.pixels[i+3] = col.A
	}
}

// ClearRect overwrites a rectangular region with col (no blending), used to clip scrolled content on Acrylic surfaces.
func (c *canvas) ClearRect(x, y, w, h float32, col rgba) {
	x0 := int(math.Round(float64(x)))
	y0 := int(math.Round(float64(y)))
	x1 := int(math.Round(float64(x + w)))
	y1 := int(math.Round(float64(y + h)))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > c.w {
		x1 = c.w
	}
	if y1 > c.h {
		y1 = c.h
	}
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			off := (py*c.w + px) * 4
			c.pixels[off] = col.B
			c.pixels[off+1] = col.G
			c.pixels[off+2] = col.R
			c.pixels[off+3] = col.A
		}
	}
}

func (c *canvas) blendPixel(x, y int, col rgba, cov float32) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h || cov <= 0 {
		return
	}
	srcA := (float32(col.A) / 255.0) * cov
	if srcA <= 0 {
		return
	}
	if srcA > 1 {
		srcA = 1
	}
	off := (y*c.w + x) * 4
	dstA := float32(c.pixels[off+3]) / 255.0
	inv := 1.0 - srcA
	outA := srcA + dstA*inv
	if outA <= 0 {
		return
	}
	// True Porter-Duff straight-alpha "source over": avoids dark fringes / double-premultiplication
	// when UpdateLayeredWindow subsequently calls PremultiplyAlpha().
	dstW := dstA * inv
	c.pixels[off] = uint8((float32(col.B)*srcA+float32(c.pixels[off])*dstW)/outA + 0.5)
	c.pixels[off+1] = uint8((float32(col.G)*srcA+float32(c.pixels[off+1])*dstW)/outA + 0.5)
	c.pixels[off+2] = uint8((float32(col.R)*srcA+float32(c.pixels[off+2])*dstW)/outA + 0.5)
	if outA > 1 {
		outA = 1
	}
	c.pixels[off+3] = uint8(outA*255.0 + 0.5)
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// sdfRoundedBox returns signed distance from point (px, py) to a rounded box centered at origin with half-extents (bx, by) and radius r.
func sdfRoundedBox(px, py, bx, by, r float32) float32 {
	if px < 0 {
		px = -px
	}
	if py < 0 {
		py = -py
	}
	qx := px - (bx - r)
	qy := py - (by - r)
	if qx <= 0 && qy <= 0 {
		if qx > qy {
			return qx - r
		}
		return qy - r
	}
	mx := qx
	if mx < 0 {
		mx = 0
	}
	my := qy
	if my < 0 {
		my = 0
	}
	var outDist float32
	if mx == 0 {
		outDist = my
	} else if my == 0 {
		outDist = mx
	} else {
		outDist = float32(math.Sqrt(float64(mx*mx + my*my)))
	}
	return outDist - r
}

func (c *canvas) FillRoundedRect(x, y, w, h, r float32, col rgba) {
	if w <= 0 || h <= 0 || col.A == 0 {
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
	innerX := bx - r
	innerY := by - r
	opaque := col.A == 255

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
			if d <= -0.5 {
				if opaque {
					off := (rowOff + px) * 4
					c.pixels[off] = col.B
					c.pixels[off+1] = col.G
					c.pixels[off+2] = col.R
					c.pixels[off+3] = 255
				} else {
					c.blendPixel(px, py, col, 1.0)
				}
			} else if d < 0.5 {
				c.blendPixel(px, py, col, 0.5-d)
			}
		}
	}
}

func (c *canvas) StrokeRoundedRect(x, y, w, h, r, strokeW float32, col rgba) {
	if w <= 0 || h <= 0 || strokeW <= 0 || col.A == 0 {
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
	innerX := bx - r
	innerY := by - r
	halfS := strokeW / 2
	maxAbsD := halfS + 0.5

	pad := strokeW + 2
	minX := int(math.Floor(float64(x - pad)))
	maxX := int(math.Ceil(float64(x + w + pad)))
	minY := int(math.Floor(float64(y - pad)))
	maxY := int(math.Ceil(float64(y + h + pad)))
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

	for py := minY; py < maxY; py++ {
		fy := float32(py) + 0.5 - cy
		afy := fy
		if afy < 0 {
			afy = -afy
		}
		qy := afy - innerY
		// Fast-skip check: rows completely inside the vertical interior span only need
		// pixels near the left and right edges.
		yDeepInside := afy < by-maxAbsD && qy <= 0
		for px := minX; px < maxX; px++ {
			fx := float32(px) + 0.5 - cx
			afx := fx
			if afx < 0 {
				afx = -afx
			}
			qx := afx - innerX
			if yDeepInside && afx < bx-maxAbsD && qx <= 0 {
				continue
			}
			var sd float32
			if qx <= 0 && qy <= 0 {
				if qx > qy {
					sd = qx - r
				} else {
					sd = qy - r
				}
			} else if qx <= 0 {
				sd = qy - r
			} else if qy <= 0 {
				sd = qx - r
			} else {
				sd = float32(math.Sqrt(float64(qx*qx+qy*qy))) - r
			}
			if sd < 0 {
				sd = -sd
			}
			d := sd - halfS
			if d < 0.5 {
				cov := 0.5 - d
				if cov > 1 {
					cov = 1
				}
				c.blendPixel(px, py, col, cov)
			}
		}
	}
}

func (c *canvas) FillCircle(cx, cy, r float32, col rgba) {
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
	outerR := r + 0.5
	outerR2 := outerR * outerR
	for py := minY; py < maxY; py++ {
		dy := float32(py) + 0.5 - cy
		dy2 := dy * dy
		for px := minX; px < maxX; px++ {
			dx := float32(px) + 0.5 - cx
			d2 := dx*dx + dy2
			if d2 >= outerR2 {
				continue
			}
			d := float32(math.Sqrt(float64(d2))) - r
			cov := clamp01(0.5 - d)
			if cov > 0 {
				c.blendPixel(px, py, col, cov)
			}
		}
	}
}

func (c *canvas) DrawLine(x1, y1, x2, y2, width float32, col rgba) {
	halfW := width / 2
	pad := halfW + 2
	minX := int(math.Floor(float64(min32(x1, x2) - pad)))
	maxX := int(math.Ceil(float64(max32(x1, x2) + pad)))
	minY := int(math.Floor(float64(min32(y1, y2) - pad)))
	maxY := int(math.Ceil(float64(max32(y1, y2) + pad)))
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

	vx := x2 - x1
	vy := y2 - y1
	l2 := vx*vx + vy*vy
	for py := minY; py < maxY; py++ {
		fy := float32(py) + 0.5
		for px := minX; px < maxX; px++ {
			fx := float32(px) + 0.5
			var t float32
			if l2 > 0 {
				t = clamp01(((fx-x1)*vx + (fy-y1)*vy) / l2)
			}
			dx := fx - (x1 + t*vx)
			dy := fy - (y1 + t*vy)
			d := float32(math.Hypot(float64(dx), float64(dy))) - halfW
			cov := clamp01(0.5 - d)
			if cov > 0 {
				c.blendPixel(px, py, col, cov)
			}
		}
	}
}

// DrawSparkline renders an antialiased battery discharge sparkline inside (x, y, w, h).
func (c *canvas) DrawSparkline(x, y, w, h float32, samples []battery.Sample, lineCol, gridCol rgba, strokeW float32) {
	if len(samples) < 2 || w <= 4 || h <= 4 {
		return
	}
	// Subtle horizontal reference grid (top/mid/bottom)
	c.FillRect(x, y+h-1, w, 1, gridCol)
	c.FillRect(x, y+h/2, w, 1, rgbaCol(gridCol.R, gridCol.G, gridCol.B, gridCol.A/2))

	minV := samples[0].Level
	maxV := samples[0].Level
	for _, sm := range samples[1:] {
		if sm.Level < minV {
			minV = sm.Level
		}
		if sm.Level > maxV {
			maxV = sm.Level
		}
	}
	// Ensure at least a 10% vertical span so flat-ish traces look proportionate
	if maxV-minV < 10 {
		pad := (10 - (maxV - minV)) / 2
		minV -= pad
		maxV += pad + (10-(maxV-minV))%2
		if minV < 0 {
			minV = 0
		}
		if maxV > 100 {
			maxV = 100
		}
	}
	spanV := float32(maxV - minV)
	if spanV <= 0 {
		spanV = 1
	}

	t0 := samples[0].Time
	tSpan := samples[len(samples)-1].Time.Sub(t0).Seconds()
	useTime := tSpan > 1

	padY := float32(3)
	innerH := h - padY*2
	if innerH < 2 {
		innerH = h
	}

	px := make([]float32, len(samples))
	py := make([]float32, len(samples))
	for i, sm := range samples {
		var tx float32
		if useTime {
			tx = float32(sm.Time.Sub(t0).Seconds() / tSpan)
		} else {
			tx = float32(i) / float32(len(samples)-1)
		}
		if tx < 0 {
			tx = 0
		}
		if tx > 1 {
			tx = 1
		}
		ty := float32(sm.Level-minV) / spanV
		px[i] = x + tx*w
		py[i] = y + padY + (1.0-ty)*innerH
	}

	c.fillSparklineArea(px, py, y+h, lineCol, 0.20)
	for i := 0; i < len(samples)-1; i++ {
		c.DrawLine(px[i], py[i], px[i+1], py[i+1], strokeW, lineCol)
	}
	// Crisp end-point indicator dot
	c.FillCircle(px[len(samples)-1], py[len(samples)-1], strokeW*1.45, lineCol)
}

// fillSparklineArea paints a smooth vertical gradient fill under a polyline (px, py) down to yBottom.
func (c *canvas) fillSparklineArea(px, py []float32, yBottom float32, col rgba, maxAlpha float32) {
	if len(px) < 2 {
		return
	}
	minX := int(math.Floor(float64(px[0])))
	maxX := int(math.Ceil(float64(px[len(px)-1])))
	if minX < 0 {
		minX = 0
	}
	if maxX > c.w-1 {
		maxX = c.w - 1
	}
	botY := int(math.Ceil(float64(yBottom)))
	if botY > c.h {
		botY = c.h
	}
	seg := 0
	for xi := minX; xi <= maxX; xi++ {
		fx := float32(xi) + 0.5
		for seg < len(px)-2 && fx > px[seg+1] {
			seg++
		}
		x0, x1 := px[seg], px[seg+1]
		y0, y1 := py[seg], py[seg+1]
		var yc float32
		if x1 > x0 {
			t := clamp01((fx - x0) / (x1 - x0))
			yc = y0 + t*(y1-y0)
		} else {
			yc = y1
		}
		startY := int(math.Floor(float64(yc)))
		if startY < 0 {
			startY = 0
		}
		span := yBottom - yc
		if span < 1 {
			span = 1
		}
		for yi := startY; yi < botY; yi++ {
			fy := float32(yi) + 0.5
			if fy < yc {
				continue
			}
			v := clamp01(1.0 - (fy-yc)/span)
			cov := maxAlpha * v * v
			if cov > 0.004 {
				c.blendPixel(xi, yi, col, cov)
			}
		}
	}
}

// DrawHeroSparkline renders the compact Nordic Bento discharge curve with translucent vertical
// gradient fill and glowing endpoint dot on the right side of the Hero Card.
func (c *canvas) DrawHeroSparkline(samples []battery.Sample, effLvl int, charging bool, x, y, w, h, strokeW float32, lineCol rgba) {
	if effLvl < 0 || w <= 8 || h <= 6 {
		return
	}
	padR := strokeW * 1.9
	plotW := w - padR
	padT := float32(4)
	padB := float32(5)
	innerH := h - padT - padB
	if innerH < 4 {
		innerH = h
	}

	var px, py []float32
	if len(samples) >= 2 {
		minV := samples[0].Level
		maxV := samples[0].Level
		for _, sm := range samples[1:] {
			if sm.Level < minV {
				minV = sm.Level
			}
			if sm.Level > maxV {
				maxV = sm.Level
			}
		}
		if maxV-minV < 12 {
			pad := (12 - (maxV - minV)) / 2
			minV -= pad
			maxV += pad + (12-(maxV-minV))%2
			if minV < 0 {
				minV = 0
			}
			if maxV > 100 {
				maxV = 100
			}
		}
		spanV := float32(maxV - minV)
		if spanV <= 0 {
			spanV = 1
		}
		t0 := samples[0].Time
		tSpan := samples[len(samples)-1].Time.Sub(t0).Seconds()
		useTime := tSpan > 1

		px = make([]float32, len(samples))
		py = make([]float32, len(samples))
		for i, sm := range samples {
			var tx float32
			if useTime {
				tx = clamp01(float32(sm.Time.Sub(t0).Seconds() / tSpan))
			} else {
				tx = float32(i) / float32(len(samples)-1)
			}
			ty := clamp01(float32(sm.Level-minV) / spanV)
			px[i] = x + tx*plotW
			py[i] = y + padT + (1.0-ty)*innerH
		}
	} else {
		// Smooth visual curve when only a single reading exists so far (matches 05A/05C mockup)
		const steps = 10
		px = make([]float32, steps)
		py = make([]float32, steps)
		lvlNorm := clamp01(float32(effLvl) / 100.0)
		var startY, endY float32
		if charging {
			startY = y + padT + innerH*(0.78-0.20*lvlNorm)
			endY = y + padT + innerH*(0.20+0.25*(1.0-lvlNorm))
		} else {
			startY = y + padT + innerH*0.16
			endY = y + padT + innerH*(0.42+0.44*(1.0-lvlNorm))
		}
		for i := 0; i < steps; i++ {
			t := float32(i) / float32(steps-1)
			// Gentle convex discharge ease (matches Figma bezier arc)
			ease := t * t * (0.45 + 0.55*t)
			ease = 0.45*t + 0.55*ease
			px[i] = x + t*plotW
			py[i] = startY + ease*(endY-startY)
		}
	}

	c.fillSparklineArea(px, py, y+h, lineCol, 0.28)
	for i := 0; i < len(px)-1; i++ {
		c.DrawLine(px[i], py[i], px[i+1], py[i+1], strokeW, lineCol)
	}
	ex, ey := px[len(px)-1], py[len(py)-1]
	// Soft outer halo + crisp bright dot
	c.FillCircle(ex, ey, strokeW*2.2, rgbaCol(lineCol.R, lineCol.G, lineCol.B, 52))
	c.FillCircle(ex, ey, strokeW*1.55, lineCol)
}

// MeasureUIText returns the horizontal advance width in pixels of text in Plus Jakarta Sans.
func (c *canvas) MeasureUIText(text string, sizePx float32, weight int32) float32 {
	if text == "" {
		return 0
	}
	family, gdiWeight := resolveUIFont(weight)
	face, _ := syscall.UTF16PtrFromString(family)
	height := -int32(math.Round(float64(sizePx)))
	hFont, _, _ := procCreateFontW.Call(
		uintptr(height), 0, 0, 0,
		uintptr(gdiWeight),
		0, 0, 0,
		0, 0, 0,
		cleartypeQuality,
		0,
		uintptr(unsafe.Pointer(face)),
	)
	if hFont == 0 {
		return 0
	}
	defer procDeleteObject.Call(hFont)

	oldFont, _, _ := procSelectObject.Call(c.hdc, hFont)
	defer procSelectObject.Call(c.hdc, oldFont)

	u16, _ := syscall.UTF16FromString(text)
	var sz struct{ cx, cy int32 }
	procGetTextExtentPoint32W.Call(c.hdc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&sz)))
	return float32(sz.cx)
}

// DrawArc draws a smooth circular arc centered at (cx, cy) with radius r. Angles in degrees (0 = right, clockwise).
func (c *canvas) DrawArc(cx, cy, r, startDeg, sweepDeg, width float32, col rgba) {
	steps := int(math.Ceil(math.Abs(float64(sweepDeg)) / 8.0))
	if steps < 4 {
		steps = 4
	}
	for i := 0; i < steps; i++ {
		a0 := float64(startDeg+sweepDeg*float32(i)/float32(steps)) * math.Pi / 180.0
		a1 := float64(startDeg+sweepDeg*float32(i+1)/float32(steps)) * math.Pi / 180.0
		x0 := cx + r*float32(math.Cos(a0))
		y0 := cy + r*float32(math.Sin(a0))
		x1 := cx + r*float32(math.Cos(a1))
		y1 := cy + r*float32(math.Sin(a1))
		c.DrawLine(x0, y0, x1, y1, width, col)
	}
}

// DrawUIText renders razor-sharp native ClearType subpixel text in our embedded Plus Jakarta Sans
// directly onto opaque canvas surfaces (Flyout, Device Details, Settings).
func (c *canvas) DrawUIText(text string, x, y, w, h float32, sizePx float32, weight int32, col rgba, align uint32) {
	if text == "" || w <= 0 || h <= 0 {
		return
	}
	family, gdiWeight := resolveUIFont(weight)
	c.DrawTextFace(family, text, x, y, w, h, sizePx, gdiWeight, col, align)
}

// DrawText renders native Windows ClearType text in the default UI face (Plus Jakarta Sans).
func (c *canvas) DrawText(text string, x, y, w, h float32, sizePx float32, weight int32, col rgba, align uint32) {
	c.DrawUIText(text, x, y, w, h, sizePx, weight, col, align)
}

// DrawTextFace renders native Windows ClearType text with an explicit font family.
func (c *canvas) DrawTextFace(fontName, text string, x, y, w, h float32, sizePx float32, weight int32, col rgba, align uint32) {
	if text == "" {
		return
	}
	face, _ := syscall.UTF16PtrFromString(fontName)
	height := -int32(math.Round(float64(sizePx)))
	hFont, _, _ := procCreateFontW.Call(
		uintptr(height), 0, 0, 0,
		uintptr(weight),
		0, 0, 0,
		0, 0, 0,
		cleartypeQuality,
		0,
		uintptr(unsafe.Pointer(face)),
	)
	if hFont == 0 {
		return
	}
	defer procDeleteObject.Call(hFont)

	oldFont, _, _ := procSelectObject.Call(c.hdc, hFont)
	defer procSelectObject.Call(c.hdc, oldFont)

	procSetBkMode.Call(c.hdc, transparentBkMode)
	colorRef := uint32(col.R) | uint32(col.G)<<8 | uint32(col.B)<<16
	procSetTextColor.Call(c.hdc, uintptr(colorRef))

	rc := rect{
		Left:   int32(math.Round(float64(x))),
		Top:    int32(math.Round(float64(y))),
		Right:  int32(math.Round(float64(x + w))),
		Bottom: int32(math.Round(float64(y + h))),
	}
	u16, _ := syscall.UTF16FromString(text)
	flags := align | dtVCenter | dtSingleLine | dtNoPrefix | dtEndEllipsis
	procDrawTextW.Call(
		c.hdc,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)-1),
		uintptr(unsafe.Pointer(&rc)),
		uintptr(flags),
	)
}

// DrawUITextWrap renders multi-line word-wrapped native ClearType text in Plus Jakarta Sans.
func (c *canvas) DrawUITextWrap(text string, x, y, w, h float32, sizePx float32, weight int32, col rgba, align uint32) {
	if text == "" || w <= 0 || h <= 0 {
		return
	}
	family, gdiWeight := resolveUIFont(weight)
	face, _ := syscall.UTF16PtrFromString(family)
	height := -int32(math.Round(float64(sizePx)))
	hFont, _, _ := procCreateFontW.Call(
		uintptr(height), 0, 0, 0,
		uintptr(gdiWeight),
		0, 0, 0,
		0, 0, 0,
		cleartypeQuality,
		0,
		uintptr(unsafe.Pointer(face)),
	)
	if hFont == 0 {
		return
	}
	defer procDeleteObject.Call(hFont)

	oldFont, _, _ := procSelectObject.Call(c.hdc, hFont)
	defer procSelectObject.Call(c.hdc, oldFont)

	procSetBkMode.Call(c.hdc, transparentBkMode)
	colorRef := uint32(col.R) | uint32(col.G)<<8 | uint32(col.B)<<16
	procSetTextColor.Call(c.hdc, uintptr(colorRef))

	rc := rect{
		Left:   int32(math.Round(float64(x))),
		Top:    int32(math.Round(float64(y))),
		Right:  int32(math.Round(float64(x + w))),
		Bottom: int32(math.Round(float64(y + h))),
	}
	u16, _ := syscall.UTF16FromString(text)
	flags := align | dtWordBreak | dtNoPrefix
	procDrawTextW.Call(
		c.hdc,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)-1),
		uintptr(unsafe.Pointer(&rc)),
		uintptr(flags),
	)
}

// DrawUIText2Lines renders up to 2 tightly spaced ClearType lines with clean word-wrapping
// and end-ellipsis on line 2, preventing GDI DT_WORDBREAK from vertically slicing descenders/lines.
func (c *canvas) DrawUIText2Lines(text string, x, y, w, lineStep, sizePx float32, weight int32, col rgba) int {
	text = strings.TrimSpace(text)
	if text == "" || w <= 0 {
		return 0
	}
	lineH := sizePx*1.38 + 2
	if c.MeasureUIText(text, sizePx, weight) <= w {
		c.DrawUIText(text, x, y, w, lineH, sizePx, weight, col, dtLeft)
		return 1
	}

	words := strings.Fields(text)
	if len(words) <= 1 {
		c.DrawUIText(text, x, y, w, lineH, sizePx, weight, col, dtLeft)
		return 1
	}

	line1 := words[0]
	splitIdx := 1
	for splitIdx < len(words) {
		cand := line1 + " " + words[splitIdx]
		if c.MeasureUIText(cand, sizePx, weight) > w {
			break
		}
		line1 = cand
		splitIdx++
	}
	line2 := strings.Join(words[splitIdx:], " ")
	c.DrawUIText(line1, x, y, w, lineH, sizePx, weight, col, dtLeft)
	if line2 != "" {
		c.DrawUIText(line2, x, y+lineStep, w, lineH, sizePx, weight, col, dtLeft)
		return 2
	}
	return 1
}

// DrawFluentGlyph renders a native Windows 11 Segoe Fluent Icons glyph (with Segoe MDL2 fallback)
// using alpha-accurate antialiasing so it composites cleanly over live Windows 11 Acrylic.
var (
	fluentFontOnce sync.Once
	fluentFontName string
)

func detectFluentIconFont() string {
	fluentFontOnce.Do(func() {
		winDir := os.Getenv("SystemRoot")
		if winDir == "" {
			winDir = `C:\Windows`
		}
		if _, err := os.Stat(filepath.Join(winDir, "Fonts", "SegoeIcons.ttf")); err == nil {
			fluentFontName = "Segoe Fluent Icons"
			return
		}
		if _, err := os.Stat(filepath.Join(winDir, "Fonts", "segmdl2.ttf")); err == nil {
			fluentFontName = "Segoe MDL2 Assets"
			return
		}
	})
	return fluentFontName
}

const (
	glyphMouse    = "\uE962"
	glyphHeadset  = "\uE95B"
	glyphEarbuds  = "\uE7F6"
	glyphKeyboard = "\uE765"
	glyphGamepad  = "\uE7FC"
	glyphSpeaker  = "\uE7F5"
	glyphStylus   = "\uEE56"
	glyphLaptop   = "\uE7F8"
	glyphBattery  = "\uE83F"
	glyphSettings = "\uE713"
	glyphRefresh  = "\uE72C"
	glyphBack     = "\uE72B"
	glyphBolt     = "\uE945"
	glyphCheck    = "\uE73E"
	glyphPower    = "\uE7E8"
	glyphChevronD = "\uE70D"
	glyphChevronU = "\uE70E"
	glyphChevronR = "\uE76C"
	glyphPin      = "\uE718"
	glyphBell     = "\uEA8F"
	glyphBellOff  = "\uED5A"
	glyphEdit     = "\uE70F"
	glyphLink     = "\uE71B"
	glyphHide     = "\uED1A"
)

// DrawFluentGlyph renders a native Windows 11 Segoe Fluent Icons glyph (with Segoe MDL2 fallback)
// optically centered inside (x, y, w, h) by its actual rendered ink bounding box, eliminating
// Segoe Fluent Icons font-cell vertical drift across device icons and DPI scales.
func (c *canvas) DrawFluentGlyph(glyph string, x, y, w, h, sizePx float32, col rgba) bool {
	fontName := detectFluentIconFont()
	if fontName == "" || glyph == "" || w <= 0 || h <= 0 || sizePx <= 0 {
		return false
	}
	pad := int(math.Ceil(float64(sizePx*0.5))) + 4
	sw := int(math.Ceil(float64(max32(w, sizePx)))) + pad*2
	sh := int(math.Ceil(float64(max32(h, sizePx)))) + pad*2
	if sw <= 0 || sh <= 0 {
		return false
	}
	scratch := newCanvas(c.hdc, sw, sh)
	if scratch == nil {
		return false
	}
	defer scratch.Close()
	scratch.Clear(rgb(0, 0, 0))

	face, _ := syscall.UTF16PtrFromString(fontName)
	height := -int32(math.Round(float64(sizePx)))
	hFont, _, _ := procCreateFontW.Call(
		uintptr(height), 0, 0, 0,
		uintptr(fwRegular),
		0, 0, 0,
		0, 0, 0,
		cleartypeQuality,
		0,
		uintptr(unsafe.Pointer(face)),
	)
	if hFont == 0 {
		return false
	}
	defer procDeleteObject.Call(hFont)

	oldFont, _, _ := procSelectObject.Call(scratch.hdc, hFont)
	defer procSelectObject.Call(scratch.hdc, oldFont)

	procSetBkMode.Call(scratch.hdc, transparentBkMode)
	procSetTextColor.Call(scratch.hdc, 0x00FFFFFF)

	rc := rect{Left: 0, Top: 0, Right: int32(sw), Bottom: int32(sh)}
	u16, _ := syscall.UTF16FromString(glyph)
	flags := uint32(dtCenter | dtVCenter | dtSingleLine | dtNoPrefix)
	procDrawTextW.Call(
		scratch.hdc,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)-1),
		uintptr(unsafe.Pointer(&rc)),
		uintptr(flags),
	)

	minX, maxX := sw, -1
	minY, maxY := sh, -1
	fMinX, fMaxX := sw, -1
	fMinY, fMaxY := sh, -1
	for sy := 0; sy < sh; sy++ {
		rowOff := sy * sw
		for sx := 0; sx < sw; sx++ {
			off := (rowOff + sx) * 4
			sum := uint32(scratch.pixels[off]) + uint32(scratch.pixels[off+1]) + uint32(scratch.pixels[off+2])
			if sum > 0 {
				if sx < fMinX {
					fMinX = sx
				}
				if sx > fMaxX {
					fMaxX = sx
				}
				if sy < fMinY {
					fMinY = sy
				}
				if sy > fMaxY {
					fMaxY = sy
				}
				if sum >= 48 {
					if sx < minX {
						minX = sx
					}
					if sx > maxX {
						maxX = sx
					}
					if sy < minY {
						minY = sy
					}
					if sy > maxY {
						maxY = sy
					}
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		if fMaxX < fMinX || fMaxY < fMinY {
			return true
		}
		minX, maxX, minY, maxY = fMinX, fMaxX, fMinY, fMaxY
	}

	inkCX := float64(minX+maxX) / 2.0
	inkCY := float64(minY+maxY) / 2.0
	dstCX := float64(x) + float64(w)/2.0 - 0.5
	dstCY := float64(y) + float64(h)/2.0 - 0.5
	shiftX := int(math.Round(dstCX - inkCX))
	shiftY := int(math.Round(dstCY - inkCY))

	for sy := fMinY; sy <= fMaxY; sy++ {
		dy := sy + shiftY
		if dy < 0 || dy >= c.h {
			continue
		}
		rowOff := sy * sw
		for sx := fMinX; sx <= fMaxX; sx++ {
			dx := sx + shiftX
			if dx < 0 || dx >= c.w {
				continue
			}
			off := (rowOff + sx) * 4
			sum := uint32(scratch.pixels[off]) + uint32(scratch.pixels[off+1]) + uint32(scratch.pixels[off+2])
			if sum > 0 {
				cov := float32(sum) / float32(3*255)
				c.blendPixel(dx, dy, col, cov)
			}
		}
	}
	return true
}

func (c *canvas) DrawFluentDeviceIcon(devType battery.DeviceType, x, y, boxSize, glyphSize float32, col rgba) {
	var g string
	switch devType {
	case battery.TypeMouse:
		g = glyphMouse
	case battery.TypeHeadset:
		g = glyphHeadset
	case battery.TypeEarbuds:
		// Draw crisp custom dual-bud vector icon for TWS earbuds so it's visually distinct from over-ear headsets
		c.DrawDeviceIcon(battery.TypeEarbuds, x+(boxSize-glyphSize)/2, y+(boxSize-glyphSize)/2, glyphSize, col)
		return
	case battery.TypeKeyboard:
		g = glyphKeyboard
	case battery.TypeGamepad:
		g = glyphGamepad
	case battery.TypeSpeaker:
		g = glyphSpeaker
	case battery.TypeStylus:
		g = glyphStylus
	case battery.TypeLaptop:
		g = glyphLaptop
	default:
		g = glyphBattery
	}
	if c.DrawFluentGlyph(g, x, y, boxSize, boxSize, glyphSize, col) {
		return
	}
	// Fallback to SDF vector icon on systems without Segoe Fluent Icons / MDL2
	c.DrawDeviceIcon(devType, x+(boxSize-glyphSize)/2, y+(boxSize-glyphSize)/2, glyphSize, col)
}

// DrawTextAlpha renders 2x supersampled antialiased text with proper alpha coverage onto a transparent
// canvas (required for WS_EX_LAYERED taskbar widgets where GDI DrawTextW zeroes alpha bytes).
func (c *canvas) DrawTextAlpha(fontName, text string, x, y, w, h float32, sizePx float32, weight int32, col rgba, align uint32) {
	if fontName == "" || fontName == "Segoe UI" || fontName == "Plus Jakarta Sans" {
		fontName, weight = resolveUIFont(weight)
	}
	c.drawTextAlphaInternal(fontName, text, x, y, w, h, sizePx, weight, col, align, true)
}

type opticalCapKey struct {
	fontName string
	heightPx int32
	weight   int32
}

var (
	opticalCapMu    sync.Mutex
	opticalCapCache = map[opticalCapKey]float64{}
)

// measureFontCapMidY returns the vertical midpoint (in pixels from top=0) of uppercase/digit
// cap-height ink ("80") for the given GDI font, cached across draws so numeric taskbar readouts
// share an identical, DPI-exact optical vertical center across all widgets.
func measureFontCapMidY(refDC uintptr, fontName string, heightPx, weight int32) (float64, bool) {
	key := opticalCapKey{fontName: fontName, heightPx: heightPx, weight: weight}
	opticalCapMu.Lock()
	if v, ok := opticalCapCache[key]; ok {
		opticalCapMu.Unlock()
		return v, true
	}
	opticalCapMu.Unlock()

	absH := heightPx
	if absH < 0 {
		absH = -absH
	}
	if absH < 4 {
		absH = 4
	}
	sw := int(absH)*3 + 8
	sh := int(absH)*3 + 8
	scratch := newCanvas(refDC, sw, sh)
	if scratch == nil {
		return 0, false
	}
	defer scratch.Close()
	scratch.Clear(rgb(0, 0, 0))

	face, _ := syscall.UTF16PtrFromString(fontName)
	hFont, _, _ := procCreateFontW.Call(
		uintptr(heightPx), 0, 0, 0,
		uintptr(weight),
		0, 0, 0,
		0, 0, 0,
		cleartypeQuality,
		0,
		uintptr(unsafe.Pointer(face)),
	)
	if hFont == 0 {
		return 0, false
	}
	defer procDeleteObject.Call(hFont)

	oldFont, _, _ := procSelectObject.Call(scratch.hdc, hFont)
	defer procSelectObject.Call(scratch.hdc, oldFont)

	procSetBkMode.Call(scratch.hdc, transparentBkMode)
	procSetTextColor.Call(scratch.hdc, 0x00FFFFFF)

	rc := rect{Left: 0, Top: 0, Right: int32(sw), Bottom: int32(sh)}
	u16, _ := syscall.UTF16FromString("80")
	flags := uint32(dtLeft | dtSingleLine | dtNoPrefix)
	procDrawTextW.Call(
		scratch.hdc,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)-1),
		uintptr(unsafe.Pointer(&rc)),
		uintptr(flags),
	)

	minY, maxY := sh, -1
	fMinY, fMaxY := sh, -1
	for sy := 0; sy < sh; sy++ {
		rowOff := sy * sw
		for sx := 0; sx < sw; sx++ {
			off := (rowOff + sx) * 4
			sum := uint32(scratch.pixels[off]) + uint32(scratch.pixels[off+1]) + uint32(scratch.pixels[off+2])
			if sum > 0 {
				if sy < fMinY {
					fMinY = sy
				}
				if sy > fMaxY {
					fMaxY = sy
				}
				if sum >= 48 {
					if sy < minY {
						minY = sy
					}
					if sy > maxY {
						maxY = sy
					}
				}
			}
		}
	}
	if maxY < minY {
		if fMaxY < fMinY {
			return 0, false
		}
		minY, maxY = fMinY, fMaxY
	}
	mid := float64(minY+maxY) / 2.0

	opticalCapMu.Lock()
	opticalCapCache[key] = mid
	opticalCapMu.Unlock()
	return mid, true
}

// DrawTextAlphaOpticalY renders antialiased single-line text onto a transparent layered canvas,
// aligning the font's cap-height midpoint (digits / uppercase) precisely to the vertical center
// of (y, y+h). Ideal for inline taskbar telemetry readouts ("60%", "35%", "48°", "VRAM") so
// Battery and Hardware widgets share a pixel-identical horizontal optical axis at every DPI.
func (c *canvas) DrawTextAlphaOpticalY(fontName, text string, x, y, w, h float32, sizePx float32, weight int32, col rgba, align uint32) {
	if text == "" || w <= 0 || h <= 0 || sizePx <= 0 {
		return
	}
	if fontName == "" || fontName == "Segoe UI" || fontName == "Plus Jakarta Sans" {
		fontName, weight = resolveUIFont(weight)
	}
	height := -int32(math.Round(float64(sizePx)))
	capMid, ok := measureFontCapMidY(c.hdc, fontName, height, weight)
	if !ok {
		c.drawTextAlphaInternal(fontName, text, x, y, w, h, sizePx, weight, col, align, true)
		return
	}

	iw := int(math.Ceil(float64(w))) + 2
	ih := int(math.Ceil(float64(max32(h, sizePx*2.4)))) + 4
	if iw <= 0 || ih <= 0 {
		return
	}
	scratch := newCanvas(c.hdc, iw, ih)
	if scratch == nil {
		return
	}
	defer scratch.Close()
	scratch.Clear(rgb(0, 0, 0))

	face, _ := syscall.UTF16PtrFromString(fontName)
	hFont, _, _ := procCreateFontW.Call(
		uintptr(height), 0, 0, 0,
		uintptr(weight),
		0, 0, 0,
		0, 0, 0,
		cleartypeQuality,
		0,
		uintptr(unsafe.Pointer(face)),
	)
	if hFont == 0 {
		return
	}
	defer procDeleteObject.Call(hFont)

	oldFont, _, _ := procSelectObject.Call(scratch.hdc, hFont)
	defer procSelectObject.Call(scratch.hdc, oldFont)

	procSetBkMode.Call(scratch.hdc, transparentBkMode)
	procSetTextColor.Call(scratch.hdc, 0x00FFFFFF)

	rc := rect{
		Left:   0,
		Top:    0,
		Right:  int32(math.Round(float64(w))),
		Bottom: int32(ih),
	}
	u16, _ := syscall.UTF16FromString(text)
	flags := align | dtSingleLine | dtNoPrefix | dtEndEllipsis
	procDrawTextW.Call(
		scratch.hdc,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)-1),
		uintptr(unsafe.Pointer(&rc)),
		uintptr(flags),
	)

	ix := int(math.Round(float64(x)))
	dstCY := float64(y) + float64(h)/2.0 - 0.5
	iy := int(math.Round(dstCY - capMid))

	for sy := 0; sy < ih; sy++ {
		dy := iy + sy
		if dy < 0 || dy >= c.h {
			continue
		}
		rowOff := sy * iw
		for sx := 0; sx < iw; sx++ {
			dx := ix + sx
			if dx < 0 || dx >= c.w {
				continue
			}
			off := (rowOff + sx) * 4
			sum := uint32(scratch.pixels[off]) + uint32(scratch.pixels[off+1]) + uint32(scratch.pixels[off+2])
			if sum > 0 {
				cov := float32(sum) / float32(3*255)
				c.blendPixel(dx, dy, col, cov)
			}
		}
	}
}

func (c *canvas) drawTextAlphaInternal(fontName, text string, x, y, w, h float32, sizePx float32, weight int32, col rgba, align uint32, ellipsis bool) {
	if text == "" || w <= 0 || h <= 0 {
		return
	}
	ix := int(math.Floor(float64(x)))
	iy := int(math.Floor(float64(y)))
	iw := int(math.Ceil(float64(w))) + 2
	ih := int(math.Ceil(float64(h))) + 2
	if iw <= 0 || ih <= 0 {
		return
	}
	scratch := newCanvas(c.hdc, iw, ih)
	if scratch == nil {
		return
	}
	defer scratch.Close()
	scratch.Clear(rgb(0, 0, 0))

	face, _ := syscall.UTF16PtrFromString(fontName)
	height := -int32(math.Round(float64(sizePx)))
	hFont, _, _ := procCreateFontW.Call(
		uintptr(height), 0, 0, 0,
		uintptr(weight),
		0, 0, 0,
		0, 0, 0,
		cleartypeQuality,
		0,
		uintptr(unsafe.Pointer(face)),
	)
	if hFont == 0 {
		return
	}
	defer procDeleteObject.Call(hFont)

	oldFont, _, _ := procSelectObject.Call(scratch.hdc, hFont)
	defer procSelectObject.Call(scratch.hdc, oldFont)

	procSetBkMode.Call(scratch.hdc, transparentBkMode)
	procSetTextColor.Call(scratch.hdc, 0x00FFFFFF)

	rc := rect{
		Left:   0,
		Top:    0,
		Right:  int32(math.Round(float64(w))),
		Bottom: int32(math.Round(float64(h))),
	}
	u16, _ := syscall.UTF16FromString(text)
	flags := align | dtVCenter | dtSingleLine | dtNoPrefix
	if ellipsis {
		flags |= dtEndEllipsis
	}
	procDrawTextW.Call(
		scratch.hdc,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)-1),
		uintptr(unsafe.Pointer(&rc)),
		uintptr(flags),
	)

	// Extract crisp hinted coverage by averaging ClearType RGB subpixels (3x horizontal supersampling built in)
	for sy := 0; sy < ih; sy++ {
		dy := iy + sy
		if dy < 0 || dy >= c.h {
			continue
		}
		for sx := 0; sx < iw; sx++ {
			dx := ix + sx
			if dx < 0 || dx >= c.w {
				continue
			}
			off := (sy*iw + sx) * 4
			sum := uint32(scratch.pixels[off]) + uint32(scratch.pixels[off+1]) + uint32(scratch.pixels[off+2])
			if sum > 0 {
				cov := float32(sum) / float32(3*255)
				c.blendPixel(dx, dy, col, cov)
			}
		}
	}
}

// computeMarqueeOffset computes the smooth horizontal scroll offset (in pixels) for overflowing text:
// pause at start -> steady scroll -> pause at end -> smooth cubic glide back to start.
func computeMarqueeOffset(elapsedSec float64, overflowPx, speedPxPerSec float32) float32 {
	if overflowPx <= 0.5 || speedPxPerSec <= 0 || elapsedSec <= 0 {
		return 0
	}
	const (
		pauseStart = 1.8
		pauseEnd   = 1.6
	)
	scrollDur := float64(overflowPx) / float64(speedPxPerSec)
	returnDur := scrollDur * 0.45
	if returnDur < 0.45 {
		returnDur = 0.45
	}
	if returnDur > 1.25 {
		returnDur = 1.25
	}
	cycle := pauseStart + scrollDur + pauseEnd + returnDur
	t := math.Mod(elapsedSec, cycle)
	if t < 0 {
		t += cycle
	}
	if t <= pauseStart {
		return 0
	}
	t -= pauseStart
	if t <= scrollDur {
		return overflowPx * float32(t/scrollDur)
	}
	t -= scrollDur
	if t <= pauseEnd {
		return overflowPx
	}
	t -= pauseEnd
	u := t / returnDur
	if u > 1 {
		u = 1
	}
	ease := u * u * (3.0 - 2.0*u)
	return overflowPx * float32(1.0-ease)
}

// DrawTextAlphaMarquee renders antialiased text onto a transparent layered canvas.
// When text fits inside w it draws normally; when overflowing it scrolls smoothly by offsetPx
// with subpixel horizontal interpolation and soft alpha edge fades instead of truncating with "…".
func (c *canvas) DrawTextAlphaMarquee(fontName, text string, x, y, w, h, sizePx float32, weight int32, col rgba, offsetPx, fadeW float32) float32 {
	if text == "" || w <= 0 || h <= 0 {
		return 0
	}
	if fontName == "" || fontName == "Segoe UI" || fontName == "Plus Jakarta Sans" {
		fontName, weight = resolveUIFont(weight)
	}
	fullW := c.measureTextFace(fontName, text, sizePx, weight)
	if fullW <= w+0.5 {
		c.drawTextAlphaInternal(fontName, text, x, y, w, h, sizePx, weight, col, dtLeft, false)
		return fullW
	}

	maxScroll := fullW - w
	if offsetPx < 0 {
		offsetPx = 0
	}
	if offsetPx > maxScroll {
		offsetPx = maxScroll
	}

	sw := int(math.Ceil(float64(fullW))) + 4
	sh := int(math.Ceil(float64(h))) + 2
	if sw <= 0 || sh <= 0 {
		return fullW
	}
	scratch := newCanvas(c.hdc, sw, sh)
	if scratch == nil {
		c.drawTextAlphaInternal(fontName, text, x, y, w, h, sizePx, weight, col, dtLeft, true)
		return fullW
	}
	defer scratch.Close()
	scratch.Clear(rgb(0, 0, 0))

	face, _ := syscall.UTF16PtrFromString(fontName)
	height := -int32(math.Round(float64(sizePx)))
	hFont, _, _ := procCreateFontW.Call(
		uintptr(height), 0, 0, 0,
		uintptr(weight),
		0, 0, 0,
		0, 0, 0,
		cleartypeQuality,
		0,
		uintptr(unsafe.Pointer(face)),
	)
	if hFont == 0 {
		return fullW
	}
	defer procDeleteObject.Call(hFont)

	oldFont, _, _ := procSelectObject.Call(scratch.hdc, hFont)
	defer procSelectObject.Call(scratch.hdc, oldFont)

	procSetBkMode.Call(scratch.hdc, transparentBkMode)
	procSetTextColor.Call(scratch.hdc, 0x00FFFFFF)

	rc := rect{
		Left:   0,
		Top:    0,
		Right:  int32(sw),
		Bottom: int32(math.Round(float64(h))),
	}
	u16, _ := syscall.UTF16FromString(text)
	flags := uint32(dtLeft | dtVCenter | dtSingleLine | dtNoPrefix)
	procDrawTextW.Call(
		scratch.hdc,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)-1),
		uintptr(unsafe.Pointer(&rc)),
		uintptr(flags),
	)

	ix := int(math.Floor(float64(x)))
	iy := int(math.Floor(float64(y)))
	viewW := int(math.Ceil(float64(w)))
	if fadeW > w*0.24 {
		fadeW = w * 0.24
	}
	leftFade := float32(0)
	if offsetPx > 0.25 && fadeW > 1 {
		leftFade = min32(fadeW, offsetPx*1.6)
	}
	rightRem := maxScroll - offsetPx
	rightFade := float32(0)
	if rightRem > 0.25 && fadeW > 1 {
		rightFade = min32(fadeW, rightRem*1.6)
	}

	const inv3x255 = 1.0 / float32(3*255)
	for sy := 0; sy < sh; sy++ {
		dy := iy + sy
		if dy < 0 || dy >= c.h {
			continue
		}
		rowOff := sy * sw
		for vx := 0; vx < viewW; vx++ {
			dx := ix + vx
			if dx < 0 || dx >= c.w {
				continue
			}
			// Edge fade mask
			mask := float32(1.0)
			if leftFade > 0.5 && float32(vx) < leftFade {
				mask *= clamp01((float32(vx) + 0.5) / leftFade)
			}
			if rightFade > 0.5 && float32(viewW-1-vx) < rightFade {
				mask *= clamp01((float32(viewW-1-vx) + 0.5) / rightFade)
			}
			if mask <= 0.004 {
				continue
			}

			srcF := float32(vx) + offsetPx
			sx0 := int(math.Floor(float64(srcF)))
			frac := srcF - float32(sx0)
			sx1 := sx0 + 1

			var cov0, cov1 float32
			if sx0 >= 0 && sx0 < sw {
				o := (rowOff + sx0) * 4
				s0 := uint32(scratch.pixels[o]) + uint32(scratch.pixels[o+1]) + uint32(scratch.pixels[o+2])
				if s0 > 0 {
					cov0 = float32(s0) * inv3x255
				}
			}
			if sx1 >= 0 && sx1 < sw {
				o := (rowOff + sx1) * 4
				s1 := uint32(scratch.pixels[o]) + uint32(scratch.pixels[o+1]) + uint32(scratch.pixels[o+2])
				if s1 > 0 {
					cov1 = float32(s1) * inv3x255
				}
			}
			cov := (cov0*(1.0-frac) + cov1*frac) * mask
			if cov > 0.004 {
				c.blendPixel(dx, dy, col, cov)
			}
		}
	}
	return fullW
}

func (c *canvas) measureTextFace(fontName, text string, sizePx float32, weight int32) float32 {
	if text == "" {
		return 0
	}
	face, _ := syscall.UTF16PtrFromString(fontName)
	height := -int32(math.Round(float64(sizePx)))
	hFont, _, _ := procCreateFontW.Call(
		uintptr(height), 0, 0, 0,
		uintptr(weight),
		0, 0, 0,
		0, 0, 0,
		cleartypeQuality,
		0,
		uintptr(unsafe.Pointer(face)),
	)
	if hFont == 0 {
		return 0
	}
	defer procDeleteObject.Call(hFont)

	oldFont, _, _ := procSelectObject.Call(c.hdc, hFont)
	defer procSelectObject.Call(c.hdc, oldFont)

	u16, _ := syscall.UTF16FromString(text)
	var sz struct{ cx, cy int32 }
	procGetTextExtentPoint32W.Call(c.hdc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&sz)))
	return float32(sz.cx)
}

// PremultiplyAlpha converts straight BGRA pixels to premultiplied BGRA for UpdateLayeredWindow.
func (c *canvas) PremultiplyAlpha() {
	for i := 0; i < len(c.pixels); i += 4 {
		a := uint16(c.pixels[i+3])
		if a == 255 {
			continue
		}
		if a == 0 {
			c.pixels[i] = 0
			c.pixels[i+1] = 0
			c.pixels[i+2] = 0
			continue
		}
		c.pixels[i] = byte((uint16(c.pixels[i]) * a) / 255)
		c.pixels[i+1] = byte((uint16(c.pixels[i+1]) * a) / 255)
		c.pixels[i+2] = byte((uint16(c.pixels[i+2]) * a) / 255)
	}
}

// FillRect draws a sharp axis-aligned rectangle (ideal for hairline dividers and industrial blocks).
func (c *canvas) FillRect(x, y, w, h float32, col rgba) {
	if w <= 0 || h <= 0 || col.A == 0 {
		return
	}
	x0 := int(math.Round(float64(x)))
	y0 := int(math.Round(float64(y)))
	x1 := int(math.Round(float64(x + w)))
	y1 := int(math.Round(float64(y + h)))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > c.w {
		x1 = c.w
	}
	if y1 > c.h {
		y1 = c.h
	}
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			c.blendPixel(px, py, col, 1.0)
		}
	}
}

// DrawSegmentedMeter renders an industrial segmented LED bar (Braun / Teenage Engineering style).
func (c *canvas) DrawSegmentedMeter(x, y, w, h float32, segments int, pct int, activeCol, dimCol rgba, gap float32) {
	if segments <= 0 || w <= 0 || h <= 0 {
		return
	}
	segW := (w - float32(segments-1)*gap) / float32(segments)
	if segW < 1.5 {
		segW = 1.5
	}
	lit := 0
	if pct > 0 {
		lit = int(math.Round(float64(pct) * float64(segments) / 100.0))
		if lit == 0 {
			lit = 1
		}
		if lit > segments {
			lit = segments
		}
	}
	r := float32(1.0)
	if h < 4 {
		r = 0.5
	}
	for i := 0; i < segments; i++ {
		sx := x + float32(i)*(segW+gap)
		col := dimCol
		if i < lit {
			col = activeCol
		}
		c.FillRoundedRect(sx, y, segW, h, r, col)
	}
}

// DrawHardwareSwitch draws a recessed matte mechanical toggle switch (replaces bubbly AI pill badges).
func (c *canvas) DrawHardwareSwitch(x, y, w, h float32, on bool, activeCol rgba) {
	c.FillRoundedRect(x, y, w, h, 2, rgb(12, 12, 15))
	c.StrokeRoundedRect(x, y, w, h, 2, 1, rgb(44, 45, 52))
	pad := float32(2.2)
	thumbW := (w - pad*2) * 0.46
	thumbH := h - pad*2
	if on {
		c.FillRoundedRect(x+w-pad-thumbW, y+pad, thumbW, thumbH, 1.2, activeCol)
	} else {
		c.FillRoundedRect(x+pad, y+pad, thumbW, thumbH, 1.2, rgb(78, 80, 90))
	}
}

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// batteryAccent implements strict industrial color economy:
// Vylt Cyan for live healthy/charging telemetry, restrained Signal Amber for medium-low, Signal Red only for critical.
func batteryAccent(level int, state battery.ChargeState) rgba {
	if state == battery.StateCharging {
		return rgb(56, 189, 248) // Vylt live cyan
	}
	if level < 0 {
		return rgb(92, 95, 106) // Muted graphite
	}
	if state == battery.StateSleeping || state == battery.StateOffline {
		return rgb(118, 122, 134) // Standby steel
	}
	if level <= 20 {
		return rgb(239, 68, 68) // Signal red (critical only)
	}
	if level <= 40 {
		return rgb(234, 179, 8) // Industrial amber (warning)
	}
	return rgb(56, 189, 248) // Vylt signature cyan
}

// drawDeviceVectorIcon draws crisp SDF vector icons for each device type.
func (c *canvas) DrawDeviceIcon(devType battery.DeviceType, x, y, s float32, col rgba) {
	sw := s * 0.088
	if sw < 1.35 {
		sw = 1.35
	}
	switch devType {
	case battery.TypeMouse:
		mw := s * 0.56
		mh := s * 0.80
		mx := x + (s-mw)/2
		my := y + (s-mh)/2
		c.StrokeRoundedRect(mx, my, mw, mh, mw*0.48, sw, col)
		c.DrawLine(x+s*0.5, my+mh*0.22, x+s*0.5, my+mh*0.42, sw*1.1, col)
	case battery.TypeHeadset:
		c.DrawArc(x+s*0.5, y+s*0.48, s*0.33, 180, 180, sw*1.05, col)
		c.FillRoundedRect(x+s*0.11, y+s*0.46, s*0.21, s*0.36, s*0.07, col)
		c.FillRoundedRect(x+s*0.68, y+s*0.46, s*0.21, s*0.36, s*0.07, col)
	case battery.TypeEarbuds:
		// Left & right TWS earbuds (compact rounded heads + angled stems)
		r := s * 0.165
		c.FillCircle(x+s*0.27, y+s*0.34, r, col)
		c.DrawLine(x+s*0.33, y+s*0.44, x+s*0.35, y+s*0.80, sw*1.25, col)
		c.FillCircle(x+s*0.73, y+s*0.34, r, col)
		c.DrawLine(x+s*0.67, y+s*0.44, x+s*0.65, y+s*0.80, sw*1.25, col)
	case battery.TypeSpeaker:
		bw := s * 0.54
		bh := s * 0.80
		bx := x + (s-bw)/2
		by := y + (s-bh)/2
		c.StrokeRoundedRect(bx, by, bw, bh, s*0.10, sw, col)
		c.FillCircle(x+s*0.5, by+bh*0.28, s*0.07, col)
		c.DrawArc(x+s*0.5, by+bh*0.64, s*0.14, 0, 360, sw, col)
	case battery.TypeStylus:
		c.DrawLine(x+s*0.22, y+s*0.78, x+s*0.76, y+s*0.24, sw*1.6, col)
		c.DrawLine(x+s*0.16, y+s*0.84, x+s*0.24, y+s*0.76, sw*0.9, col)
	case battery.TypeLaptop:
		lw := s * 0.72
		lh := s * 0.46
		lx := x + (s-lw)/2
		ly := y + s*0.20
		c.StrokeRoundedRect(lx, ly, lw, lh, s*0.06, sw, col)
		c.DrawLine(x+s*0.08, ly+lh+s*0.11, x+s*0.92, ly+lh+s*0.11, sw*1.15, col)
	case battery.TypeKeyboard:
		kw := s * 0.84
		kh := s * 0.54
		kx := x + (s-kw)/2
		ky := y + (s-kh)/2
		c.StrokeRoundedRect(kx, ky, kw, kh, s*0.10, sw, col)
		dot := s * 0.095
		for colIdx := 0; colIdx < 4; colIdx++ {
			c.FillRoundedRect(kx+s*0.12+float32(colIdx)*s*0.17, ky+s*0.14, dot, dot, 1.5, col)
		}
		c.FillRoundedRect(kx+s*0.18, ky+s*0.34, s*0.48, dot, 1.5, col)
	case battery.TypeGamepad:
		gw := s * 0.84
		gh := s * 0.54
		gx := x + (s-gw)/2
		gy := y + (s-gh)/2
		c.StrokeRoundedRect(gx, gy, gw, gh, gh*0.45, sw, col)
		c.DrawLine(gx+gw*0.22, gy+gh*0.50, gx+gw*0.36, gy+gh*0.50, sw, col)
		c.DrawLine(gx+gw*0.29, gy+gh*0.34, gx+gw*0.29, gy+gh*0.66, sw, col)
		c.FillCircle(gx+gw*0.69, gy+gh*0.40, s*0.06, col)
		c.FillCircle(gx+gw*0.77, gy+gh*0.58, s*0.06, col)
	default:
		c.StrokeRoundedRect(x+s*0.14, y+s*0.28, s*0.62, s*0.44, s*0.08, sw, col)
		c.FillRoundedRect(x+s*0.78, y+s*0.40, s*0.09, s*0.20, 1.5, col)
	}
}

// DrawGearIcon renders a crisp, minimalist vector settings gear centered at (cx, cy).
func (c *canvas) DrawGearIcon(cx, cy, r float32, col rgba) {
	sw := r * 0.27
	if sw < 1.25 {
		sw = 1.25
	}
	ringR := r * 0.56
	c.DrawArc(cx, cy, ringR, 0, 360, sw, col)
	inner := ringR + sw*0.30
	outer := r * 1.02
	toothW := sw * 1.05
	for i := 0; i < 6; i++ {
		ang := float64(i) * (math.Pi / 3.0)
		cosA := float32(math.Cos(ang))
		sinA := float32(math.Sin(ang))
		c.DrawLine(cx+cosA*inner, cy+sinA*inner, cx+cosA*outer, cy+sinA*outer, toothW, col)
	}
}

var boltIconPoly = []polyPt{
	{72, 8},
	{28, 70},
	{60, 70},
	{46, 120},
	{100, 56},
	{67, 56},
}

// DrawBoltIcon renders a crisp 4x4 supersampled lightning bolt icon for charging status.
func (c *canvas) DrawBoltIcon(x, y, size float32, col rgba) {
	if size <= 0 {
		return
	}
	const ss = 4
	minX := int(math.Floor(float64(x)))
	maxX := int(math.Ceil(float64(x + size)))
	minY := int(math.Floor(float64(y)))
	maxY := int(math.Ceil(float64(y + size)))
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
	inv := float32(128.0) / size
	for py := minY; py < maxY; py++ {
		for px := minX; px < maxX; px++ {
			hits := 0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					fx := (float32(px) + (float32(sx)+0.5)/float32(ss) - x) * inv
					fy := (float32(py) + (float32(sy)+0.5)/float32(ss) - y) * inv
					if ptInPoly(fx, fy, boltIconPoly) {
						hits++
					}
				}
			}
			if hits > 0 {
				c.blendPixel(px, py, col, float32(hits)/float32(ss*ss))
			}
		}
	}
}

// DrawCheckIcon renders a crisp minimalist checkmark icon (for full charge 100%).
func (c *canvas) DrawCheckIcon(x, y, size float32, col rgba) {
	sw := size * 0.16
	if sw < 1.3 {
		sw = 1.3
	}
	c.DrawLine(x+size*0.18, y+size*0.54, x+size*0.42, y+size*0.78, sw, col)
	c.DrawLine(x+size*0.42, y+size*0.78, x+size*0.84, y+size*0.26, sw, col)
}

// createTrayBatteryIcon renders a crisp 32x32 RGBA battery icon and converts it into a native Windows HICON.
func createTrayBatteryIcon(level int, charging bool) uintptr {
	const size = 32
	c := newCanvas(0, size, size)
	if c == nil {
		return 0
	}
	defer c.Close()

	renderTrayBatteryCanvas(c, level, charging)

	// Convert our 32-bit BGRA DIBSection to an HICON via CreateIconIndirect
	// Create a 1bpp blank mask bitmap (alpha channel in hbmColor controls transparency on modern Windows)
	maskBits := make([]byte, (size/8)*size)
	hMask, _, _ := procCreateBitmap.Call(size, size, 1, 1, uintptr(unsafe.Pointer(&maskBits[0])))
	if hMask == 0 {
		return 0
	}
	defer procDeleteObject.Call(hMask)

	// Premultiply RGB by alpha for clean Windows taskbar icon compositing
	for i := 0; i < len(c.pixels); i += 4 {
		a := uint16(c.pixels[i+3])
		c.pixels[i] = byte((uint16(c.pixels[i]) * a) / 255)
		c.pixels[i+1] = byte((uint16(c.pixels[i+1]) * a) / 255)
		c.pixels[i+2] = byte((uint16(c.pixels[i+2]) * a) / 255)
	}

	ii := iconInfo{
		FIcon:    1,
		HbmMask:  hMask,
		HbmColor: c.hbmp,
	}
	hIcon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	return hIcon
}

type polyPt struct{ x, y float32 }

func ptInPoly(px, py float32, poly []polyPt) bool {
	inside := false
	j := len(poly) - 1
	for i := 0; i < len(poly); i++ {
		xi, yi := poly[i].x, poly[i].y
		xj, yj := poly[j].x, poly[j].y
		if ((yi > py) != (yj > py)) && (px < (xj-xi)*(py-yi)/(yj-yi)+xi) {
			inside = !inside
		}
		j = i
	}
	return inside
}

var (
	sysAnimMu       sync.Mutex
	sysAnimCached   = true
	sysAnimChecked  time.Time
	sysAnimOverride *bool // optional test hook to deterministically test reduced-motion behavior
)

// systemAnimationsEnabled reports whether Windows "Animation effects" (SPI_GETCLIENTAREAANIMATION)
// is enabled. Results are cached briefly to avoid syscall overhead on every frame.
func systemAnimationsEnabled() bool {
	sysAnimMu.Lock()
	defer sysAnimMu.Unlock()
	if sysAnimOverride != nil {
		return *sysAnimOverride
	}
	now := time.Now()
	if !sysAnimChecked.IsZero() && now.Sub(sysAnimChecked) < 2*time.Second {
		return sysAnimCached
	}
	var enabled int32 = 1
	if procSystemParametersInfoW.Find() == nil {
		ret, _, _ := procSystemParametersInfoW.Call(spiGetClientAreaAnimation, 0, uintptr(unsafe.Pointer(&enabled)), 0)
		if ret != 0 {
			sysAnimCached = enabled != 0
		} else {
			sysAnimCached = true
		}
	}
	sysAnimChecked = now
	return sysAnimCached
}

type bentoCacheKey struct {
	size  int
	mood  brand.Mood
	frame uint8
	tier  int
}

var (
	bentoCacheMu sync.Mutex
	bentoCache   = make(map[bentoCacheKey]*image.NRGBA)
)

func getCachedBentoBotTier(size int, mood brand.Mood, frame uint8, tier int) *image.NRGBA {
	if size < 8 {
		size = 8
	}
	if tier < 0 {
		tier = 0
	}
	key := bentoCacheKey{size: size, mood: mood, frame: frame, tier: tier}
	bentoCacheMu.Lock()
	img, ok := bentoCache[key]
	bentoCacheMu.Unlock()
	if ok {
		return img
	}
	var rendered *image.NRGBA
	if tier == 0 {
		rendered = brand.RenderBentoBotFrame(size, mood, frame)
	} else {
		rendered = brand.RenderBentoBotTier(mood, size, int(frame), tier)
	}
	bentoCacheMu.Lock()
	if existing, exists := bentoCache[key]; exists {
		bentoCacheMu.Unlock()
		return existing
	}
	bentoCache[key] = rendered
	bentoCacheMu.Unlock()
	return rendered
}

func getCachedBentoBot(size int, mood brand.Mood, frame uint8) *image.NRGBA {
	return getCachedBentoBotTier(size, mood, frame, 0)
}

// bentoMoodForDevices chooses the reactive Bento-Bot expression from live peripheral telemetry.
func bentoMoodForDevices(devices []battery.DeviceBattery) brand.Mood {
	if len(devices) == 0 {
		return brand.MoodSearching
	}
	lowest, lowestCharging := battery.LowestEffectiveLevel(devices)
	if lowest < 0 {
		return brand.MoodSearching
	}
	if lowest <= 20 && !lowestCharging {
		return brand.MoodLow
	}
	if lowestCharging {
		return brand.MoodCharging
	}
	for _, d := range devices {
		if d.State == battery.StateCharging {
			return brand.MoodCharging
		}
	}
	return brand.MoodDefault
}

// DrawBentoBotTier renders a cached animated frame of Bento-Bot with optional RPG rank tier accents.
func (c *canvas) DrawBentoBotTier(x, y, size float32, mood brand.Mood, frame uint8, tier int) {
	if size <= 0 {
		return
	}
	sz := int(math.Round(float64(size)))
	if sz < 8 {
		sz = 8
	}
	sprite := getCachedBentoBotTier(sz, mood, frame, tier)
	dstX := int(math.Round(float64(x)))
	dstY := int(math.Round(float64(y)))
	for sy := 0; sy < sz; sy++ {
		py := dstY + sy
		if py < 0 || py >= c.h {
			continue
		}
		for sx := 0; sx < sz; sx++ {
			px := dstX + sx
			if px < 0 || px >= c.w {
				continue
			}
			off := sy*sprite.Stride + sx*4
			a := sprite.Pix[off+3]
			if a == 0 {
				continue
			}
			col := rgba{
				R: sprite.Pix[off+0],
				G: sprite.Pix[off+1],
				B: sprite.Pix[off+2],
				A: 255,
			}
			c.blendPixel(px, py, col, float32(a)/255.0)
		}
	}
}

// DrawBentoBotFrame renders a cached animated frame of the official Bento-Bot mascot.
func (c *canvas) DrawBentoBotFrame(x, y, size float32, mood brand.Mood, frame uint8) {
	c.DrawBentoBotTier(x, y, size, mood, frame, 0)
}

// DrawBentoBot renders the canonical (frame 0) Bento-Bot mascot for the given mood.
func (c *canvas) DrawBentoBot(x, y, size float32, mood brand.Mood) {
	c.DrawBentoBotFrame(x, y, size, mood, 0)
}

// DrawVyltLogo renders the official Bento-Bot brand mark (classic default mood).
func (c *canvas) DrawVyltLogo(x, y, size float32, c1, c2 rgba) {
	_, _ = c1, c2
	c.DrawBentoBot(x, y, size, brand.MoodDefault)
}

func renderTrayBatteryCanvas(c *canvas, level int, charging bool) {
	c.Clear(rgbaCol(0, 0, 0, 0))

	mood := brand.MoodDefault
	switch {
	case level < 0:
		mood = brand.MoodSearching
	case charging:
		mood = brand.MoodCharging
	case level <= 20:
		mood = brand.MoodLow
	}
	c.DrawBentoBot(0, 0, 32, mood)
}
