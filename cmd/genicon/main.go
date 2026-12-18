package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"

	"vylt/internal/brand"
)

func renderBentoRect(w, h int, logoFrac float64) *image.NRGBA {
	return brand.RenderBentoBotRect(w, h, logoFrac, brand.MoodDefault)
}

func renderBento(size int) *image.NRGBA {
	return brand.RenderBentoBot(size, brand.MoodDefault)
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
		if err := png.Encode(&buf, renderBento(sz)); err != nil {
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
		{"StoreLogo.png", 50, 50, 0.86},
		{"StoreLogo.scale-100.png", 50, 50, 0.86},
		{"StoreLogo.scale-125.png", 63, 63, 0.86},
		{"StoreLogo.scale-150.png", 75, 75, 0.86},
		{"StoreLogo.scale-200.png", 100, 100, 0.86},
		{"StoreLogo.scale-400.png", 200, 200, 0.86},

		// Square44x44Logo (App List / Taskbar) + scales + targetsize + unplated
		{"Square44x44Logo.png", 44, 44, 0.90},
		{"Square44x44Logo.scale-100.png", 44, 44, 0.90},
		{"Square44x44Logo.scale-125.png", 55, 55, 0.90},
		{"Square44x44Logo.scale-150.png", 66, 66, 0.90},
		{"Square44x44Logo.scale-200.png", 88, 88, 0.90},
		{"Square44x44Logo.scale-400.png", 176, 176, 0.90},
		{"Square44x44Logo.targetsize-16.png", 16, 16, 0.98},
		{"Square44x44Logo.targetsize-24.png", 24, 24, 0.96},
		{"Square44x44Logo.targetsize-32.png", 32, 32, 0.94},
		{"Square44x44Logo.targetsize-48.png", 48, 48, 0.92},
		{"Square44x44Logo.targetsize-256.png", 256, 256, 0.90},
		{"Square44x44Logo.targetsize-16_altform-unplated.png", 16, 16, 0.98},
		{"Square44x44Logo.targetsize-24_altform-unplated.png", 24, 24, 0.96},
		{"Square44x44Logo.targetsize-32_altform-unplated.png", 32, 32, 0.94},
		{"Square44x44Logo.targetsize-48_altform-unplated.png", 48, 48, 0.92},
		{"Square44x44Logo.targetsize-256_altform-unplated.png", 256, 256, 0.90},

		// Square150x150Logo (Medium Tile)
		{"Square150x150Logo.png", 150, 150, 0.64},
		{"Square150x150Logo.scale-100.png", 150, 150, 0.64},
		{"Square150x150Logo.scale-125.png", 188, 188, 0.64},
		{"Square150x150Logo.scale-150.png", 225, 225, 0.64},
		{"Square150x150Logo.scale-200.png", 300, 300, 0.64},
		{"Square150x150Logo.scale-400.png", 600, 600, 0.64},

		// Wide310x150Logo (Wide Tile)
		{"Wide310x150Logo.png", 310, 150, 0.66},
		{"Wide310x150Logo.scale-100.png", 310, 150, 0.66},
		{"Wide310x150Logo.scale-125.png", 388, 188, 0.66},
		{"Wide310x150Logo.scale-150.png", 465, 225, 0.66},
		{"Wide310x150Logo.scale-200.png", 620, 300, 0.66},
		{"Wide310x150Logo.scale-400.png", 1240, 600, 0.66},

		// SmallTile (Square71x71)
		{"SmallTile.png", 71, 71, 0.70},
		{"SmallTile.scale-100.png", 71, 71, 0.70},
		{"SmallTile.scale-200.png", 142, 142, 0.70},

		// LargeTile (Square310x310)
		{"LargeTile.png", 310, 310, 0.58},
		{"LargeTile.scale-100.png", 310, 310, 0.58},
		{"LargeTile.scale-200.png", 620, 620, 0.58},

		// SplashScreen (620x300)
		{"SplashScreen.png", 620, 300, 0.56},
		{"SplashScreen.scale-100.png", 620, 300, 0.56},
		{"SplashScreen.scale-200.png", 1240, 600, 0.56},
	}

	for _, sp := range specs {
		if err := writePNG(filepath.Join(dir, sp.name), renderBentoRect(sp.w, sp.h, sp.logoFrac)); err != nil {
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

	if err := writePNG("assets/vylt-512.png", renderBento(512)); err != nil {
		panic(err)
	}

	msixDir := filepath.Join("packaging", "msix", "Assets")
	if err := generateMSIXAssets(msixDir); err != nil {
		panic(err)
	}
	fmt.Println("Generated Bento-Bot assets/vylt.ico, assets/vylt-512.png, and MSIX Store assets in packaging/msix/Assets/")
}
