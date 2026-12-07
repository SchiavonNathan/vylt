package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
)

type pt struct{ x, y float64 }

// Exact V3 ("V-Spark Pure") polygon normalized to 0..128 viewBox
var v3Poly = []pt{
	{24, 20},
	{46, 20},
	{62, 67},
	{88, 20},
	{109, 20},
	{68, 78},
	{82, 78},
	{51, 110},
	{57, 82},
	{43, 82},
}

func pointInPoly(px, py float64, poly []pt) bool {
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

// renderV3Rect renders the V3 mark centered inside a w x h transparent canvas,
// occupying logoFrac (0..1) of min(w, h) with 4x4 supersampling.
func renderV3Rect(w, h int, logoFrac float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	const ss = 4

	minDim := float64(w)
	if float64(h) < minDim {
		minDim = float64(h)
	}
	logoSz := minDim * logoFrac
	if logoSz < 1 {
		logoSz = 1
	}
	offX := (float64(w) - logoSz) * 0.5
	offY := (float64(h) - logoSz) * 0.5
	inv := 128.0 / logoSz

	// Cyan gradient: #38BDF8 (56,189,248) -> #06B6D4 (6,182,212)
	r1, g1, b1 := 56.0, 189.0, 248.0
	r2, g2, b2 := 6.0, 182.0, 212.0

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			hits := 0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					fx := (float64(x) + (float64(sx)+0.5)/float64(ss) - offX) * inv
					fy := (float64(y) + (float64(sy)+0.5)/float64(ss) - offY) * inv
					if fx >= 0 && fx <= 128 && fy >= 0 && fy <= 128 && pointInPoly(fx, fy, v3Poly) {
						hits++
					}
				}
			}
			if hits == 0 {
				continue
			}
			a := uint8((hits * 255) / (ss * ss))
			gx := (float64(x) + 0.5 - offX) / logoSz
			gy := (float64(y) + 0.5 - offY) / logoSz
			t := ((gx - 0.1) + (gy - 0.1)) / 1.6
			if t < 0 {
				t = 0
			}
			if t > 1 {
				t = 1
			}
			r := uint8(r1 + (r2-r1)*t + 0.5)
			g := uint8(g1 + (g2-g1)*t + 0.5)
			b := uint8(b1 + (b2-b1)*t + 0.5)
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func renderV3(size int) *image.NRGBA {
	return renderV3Rect(size, size, 1.0)
}

func writePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func writeICO(path string, sizes []int) error {
	pngBlobs := make([][]byte, len(sizes))
	for i, sz := range sizes {
		var buf bytes.Buffer
		if err := png.Encode(&buf, renderV3(sz)); err != nil {
			return err
		}
		pngBlobs[i] = buf.Bytes()
	}

	var out bytes.Buffer
	// ICONDIR header (6 bytes)
	binary.Write(&out, binary.LittleEndian, uint16(0))          // reserved
	binary.Write(&out, binary.LittleEndian, uint16(1))          // type: ICO
	binary.Write(&out, binary.LittleEndian, uint16(len(sizes))) // count

	offset := uint32(6 + 16*len(sizes))
	for i, sz := range sizes {
		w := byte(sz)
		h := byte(sz)
		if sz >= 256 {
			w = 0
			h = 0
		}
		out.WriteByte(w)
		out.WriteByte(h)
		out.WriteByte(0) // palette
		out.WriteByte(0) // reserved
		binary.Write(&out, binary.LittleEndian, uint16(1))                // planes
		binary.Write(&out, binary.LittleEndian, uint16(32))               // bpp
		binary.Write(&out, binary.LittleEndian, uint32(len(pngBlobs[i]))) // bytes
		binary.Write(&out, binary.LittleEndian, offset)                   // offset
		offset += uint32(len(pngBlobs[i]))
	}
	for _, blob := range pngBlobs {
		out.Write(blob)
	}
	return os.WriteFile(path, out.Bytes(), 0o644)
}

type msixAssetSpec struct {
	name     string
	w, h     int
	logoFrac float64
}

func generateMSIXAssets(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	specs := []msixAssetSpec{
		// StoreLogo (50x50 base + scales)
		{"StoreLogo.png", 50, 50, 0.84},
		{"StoreLogo.scale-100.png", 50, 50, 0.84},
		{"StoreLogo.scale-125.png", 63, 63, 0.84},
		{"StoreLogo.scale-150.png", 75, 75, 0.84},
		{"StoreLogo.scale-200.png", 100, 100, 0.84},
		{"StoreLogo.scale-400.png", 200, 200, 0.84},

		// Square44x44Logo (App List / Taskbar) + scales + targetsize + unplated
		{"Square44x44Logo.png", 44, 44, 0.88},
		{"Square44x44Logo.scale-100.png", 44, 44, 0.88},
		{"Square44x44Logo.scale-125.png", 55, 55, 0.88},
		{"Square44x44Logo.scale-150.png", 66, 66, 0.88},
		{"Square44x44Logo.scale-200.png", 88, 88, 0.88},
		{"Square44x44Logo.scale-400.png", 176, 176, 0.88},
		{"Square44x44Logo.targetsize-16.png", 16, 16, 0.96},
		{"Square44x44Logo.targetsize-24.png", 24, 24, 0.94},
		{"Square44x44Logo.targetsize-32.png", 32, 32, 0.92},
		{"Square44x44Logo.targetsize-48.png", 48, 48, 0.90},
		{"Square44x44Logo.targetsize-256.png", 256, 256, 0.88},
		{"Square44x44Logo.targetsize-16_altform-unplated.png", 16, 16, 0.96},
		{"Square44x44Logo.targetsize-24_altform-unplated.png", 24, 24, 0.94},
		{"Square44x44Logo.targetsize-32_altform-unplated.png", 32, 32, 0.92},
		{"Square44x44Logo.targetsize-48_altform-unplated.png", 48, 48, 0.90},
		{"Square44x44Logo.targetsize-256_altform-unplated.png", 256, 256, 0.88},

		// Square150x150Logo (Medium Tile)
		{"Square150x150Logo.png", 150, 150, 0.62},
		{"Square150x150Logo.scale-100.png", 150, 150, 0.62},
		{"Square150x150Logo.scale-125.png", 188, 188, 0.62},
		{"Square150x150Logo.scale-150.png", 225, 225, 0.62},
		{"Square150x150Logo.scale-200.png", 300, 300, 0.62},
		{"Square150x150Logo.scale-400.png", 600, 600, 0.62},

		// Wide310x150Logo (Wide Tile)
		{"Wide310x150Logo.png", 310, 150, 0.64},
		{"Wide310x150Logo.scale-100.png", 310, 150, 0.64},
		{"Wide310x150Logo.scale-125.png", 388, 188, 0.64},
		{"Wide310x150Logo.scale-150.png", 465, 225, 0.64},
		{"Wide310x150Logo.scale-200.png", 620, 300, 0.64},
		{"Wide310x150Logo.scale-400.png", 1240, 600, 0.64},

		// SmallTile (Square71x71)
		{"SmallTile.png", 71, 71, 0.68},
		{"SmallTile.scale-100.png", 71, 71, 0.68},
		{"SmallTile.scale-200.png", 142, 142, 0.68},

		// LargeTile (Square310x310)
		{"LargeTile.png", 310, 310, 0.56},
		{"LargeTile.scale-100.png", 310, 310, 0.56},
		{"LargeTile.scale-200.png", 620, 620, 0.56},

		// SplashScreen (620x300)
		{"SplashScreen.png", 620, 300, 0.54},
		{"SplashScreen.scale-100.png", 620, 300, 0.54},
		{"SplashScreen.scale-200.png", 1240, 600, 0.54},
	}

	for _, sp := range specs {
		if err := writePNG(filepath.Join(dir, sp.name), renderV3Rect(sp.w, sp.h, sp.logoFrac)); err != nil {
			return fmt.Errorf("write %s: %w", sp.name, err)
		}
	}
	return nil
}

func main() {
	if err := os.MkdirAll("assets", 0o755); err != nil {
		panic(err)
	}
	sizes := []int{16, 24, 32, 48, 64, 128, 256}
	if err := writeICO("assets/vylt.ico", sizes); err != nil {
		panic(err)
	}

	if err := writePNG("assets/vylt-512.png", renderV3(512)); err != nil {
		panic(err)
	}

	msixDir := filepath.Join("packaging", "msix", "Assets")
	if err := generateMSIXAssets(msixDir); err != nil {
		panic(err)
	}
	fmt.Println("Generated assets/vylt.ico, assets/vylt-512.png, and MSIX Store assets in packaging/msix/Assets/")
}
