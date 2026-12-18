//go:build windows

package ui

import (
	"math"
	"unsafe"

	"vylt/internal/hwmon"
)

func workAreaForMonitor(monH uintptr) rect {
	var wa rect
	if monH != 0 {
		var mi monitorInfo
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		if ok, _, _ := procGetMonitorInfoW.Call(monH, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			return mi.RcWork
		}
	}
	procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	return wa
}

// hwThermalColor maps a ThermalLevel to a crisp foreground color for dark or light surfaces.
func hwThermalColor(level hwmon.ThermalLevel, normalCol rgba, light bool) rgba {
	switch level {
	case hwmon.ThermalHot:
		if light {
			return rgb(220, 38, 38)
		}
		return rgb(248, 113, 113)
	case hwmon.ThermalWarm:
		if light {
			return rgb(217, 119, 6)
		}
		return rgb(251, 146, 60)
	default:
		return normalCol
	}
}

// hwUsageBarColor returns accent/caution/critical based on percentage load.
func hwUsageBarColor(pct float64, pal uiPalette) rgba {
	switch {
	case pct >= 90:
		return pal.critical
	case pct >= 75:
		return pal.caution
	default:
		return pal.accent
	}
}

// DrawCPUIcon draws a crisp monochrome processor die icon with outer pins.
func (c *canvas) DrawCPUIcon(x, y, size float32, col rgba) {
	if size <= 2 {
		return
	}
	u := size / 16.0
	sw := 1.25 * u
	if sw < 1.0 {
		sw = 1.0
	}
	// Outer chip square
	c.StrokeRoundedRect(x+3.2*u, y+3.2*u, 9.6*u, 9.6*u, 1.8*u, sw, col)
	// Inner silicon die
	c.FillRoundedRect(x+6.0*u, y+6.0*u, 4.0*u, 4.0*u, 0.8*u, col)

	pinW := 1.15 * u
	if pinW < 1.0 {
		pinW = 1.0
	}
	offsets := [3]float32{5.2, 8.0, 10.8}
	for _, off := range offsets {
		// Top & bottom pins
		c.DrawLine(x+off*u, y+1.0*u, x+off*u, y+3.0*u, pinW, col)
		c.DrawLine(x+off*u, y+13.0*u, x+off*u, y+15.0*u, pinW, col)
		// Left & right pins
		c.DrawLine(x+1.0*u, y+off*u, x+3.0*u, y+off*u, pinW, col)
		c.DrawLine(x+13.0*u, y+off*u, x+15.0*u, y+off*u, pinW, col)
	}
}

// DrawRAMIcon draws a sleek monochrome memory DIMM stick with IC modules and contact pins.
func (c *canvas) DrawRAMIcon(x, y, size float32, col rgba) {
	if size <= 2 {
		return
	}
	u := size / 16.0
	sw := 1.25 * u
	if sw < 1.0 {
		sw = 1.0
	}
	// Module body (vertically centered in [3.0..13.0] -> mid 8.0*u)
	c.StrokeRoundedRect(x+1.2*u, y+3.0*u, 13.6*u, 7.6*u, 1.6*u, sw, col)
	// Three DRAM chips inside
	c.FillRoundedRect(x+3.1*u, y+4.9*u, 2.4*u, 3.6*u, 0.5*u, col)
	c.FillRoundedRect(x+6.8*u, y+4.9*u, 2.4*u, 3.6*u, 0.5*u, col)
	c.FillRoundedRect(x+10.5*u, y+4.9*u, 2.4*u, 3.6*u, 0.5*u, col)
	// Bottom contact pins (with center key gap)
	pinW := 1.15 * u
	if pinW < 1.0 {
		pinW = 1.0
	}
	for _, px := range []float32{3.4, 5.6, 10.4, 12.6} {
		c.DrawLine(x+px*u, y+10.8*u, x+px*u, y+13.0*u, pinW, col)
	}
}

// DrawGPUIcon draws a crisp monochrome graphics card silhouette with fan ring and PCIe bracket.
func (c *canvas) DrawGPUIcon(x, y, size float32, col rgba) {
	if size <= 2 {
		return
	}
	u := size / 16.0
	sw := 1.25 * u
	if sw < 1.0 {
		sw = 1.0
	}
	// PCIe I/O bracket on left (vertically centered in [2.5..13.5] -> mid 8.0*u)
	c.DrawLine(x+1.6*u, y+2.5*u, x+1.6*u, y+13.5*u, sw, col)
	c.DrawLine(x+0.8*u, y+2.5*u, x+2.2*u, y+2.5*u, sw, col)
	// Shroud body
	c.StrokeRoundedRect(x+2.6*u, y+3.7*u, 12.2*u, 8.2*u, 1.6*u, sw, col)
	// Fan shroud ring & center hub
	fcx := x + 7.2*u
	fcy := y + 7.8*u
	c.DrawArc(fcx, fcy, 2.5*u, 0, 360, sw*0.9, col)
	c.FillCircle(fcx, fcy, 1.0*u, col)
	// Secondary exhaust vents on right side of card
	c.DrawLine(x+11.4*u, y+5.9*u, x+13.1*u, y+5.9*u, sw*0.85, col)
	c.DrawLine(x+11.4*u, y+7.8*u, x+13.1*u, y+7.8*u, sw*0.85, col)
	c.DrawLine(x+11.4*u, y+9.7*u, x+13.1*u, y+9.7*u, sw*0.85, col)
	// PCIe gold finger edge below shroud
	c.DrawLine(x+4.8*u, y+12.9*u, x+11.0*u, y+12.9*u, sw, col)
}

// DrawSSDIcon draws a sleek horizontal NVMe/SSD drive capsule with status LED dot (matching TraySense look).
func (c *canvas) DrawSSDIcon(x, y, size float32, col rgba) {
	if size <= 2 {
		return
	}
	u := size / 16.0
	sw := 1.3 * u
	if sw < 1.0 {
		sw = 1.0
	}
	// Slim rounded drive enclosure
	c.StrokeRoundedRect(x+1.2*u, y+4.8*u, 13.6*u, 6.4*u, 2.4*u, sw, col)
	// Activity LED / controller dot on left
	c.FillCircle(x+4.4*u, y+8.0*u, 1.15*u, col)
	// Subtle heatspreader slot line on right
	c.DrawLine(x+7.4*u, y+8.0*u, x+12.4*u, y+8.0*u, sw*0.85, col)
}

// DrawHwSparkline renders a smooth gradient-filled real-time metric sparkline with subtle grid lines.
func (c *canvas) DrawHwSparkline(x, y, w, h float32, values []float64, minV, maxV float64, lineCol, gridCol rgba, strokeW float32) {
	if w <= 8 || h <= 6 {
		return
	}
	// Subtle horizontal reference gridlines (50% and baseline)
	if gridCol.A > 0 {
		c.DrawLine(x, y+h*0.5, x+w, y+h*0.5, 1.0, gridCol)
		c.DrawLine(x, y+h-0.5, x+w, y+h-0.5, 1.0, gridCol)
	}
	n := len(values)
	if n == 0 {
		return
	}
	if maxV <= minV {
		maxV = minV + 100
	}

	padTop := float32(2.0)
	padBot := float32(2.0)
	usableH := h - padTop - padBot
	if usableH < 4 {
		usableH = h
	}

	toY := func(v float64) float32 {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			v = minV
		}
		frac := (v - minV) / (maxV - minV)
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		return y + padTop + usableH*(1.0-float32(frac))
	}

	if n == 1 {
		py := toY(values[0])
		c.DrawLine(x, py, x+w, py, strokeW, lineCol)
		c.FillCircle(x+w-strokeW, py, strokeW*1.6, lineCol)
		return
	}

	px := make([]float32, n)
	py := make([]float32, n)
	stepX := w / float32(n-1)
	for i, v := range values {
		px[i] = x + float32(i)*stepX
		py[i] = toY(v)
	}

	// Gradient area fill below curve
	c.fillSparklineArea(px, py, y+h, lineCol, 0.24)

	// Crisp polyline stroke
	for i := 0; i < n-1; i++ {
		c.DrawLine(px[i], py[i], px[i+1], py[i+1], strokeW, lineCol)
	}

	// Subtle live endpoint dot
	lastX := px[n-1]
	lastY := py[n-1]
	c.FillCircle(lastX, lastY, strokeW*2.2, rgbaCol(lineCol.R, lineCol.G, lineCol.B, 70))
	c.FillCircle(lastX, lastY, strokeW*1.25, lineCol)
}
