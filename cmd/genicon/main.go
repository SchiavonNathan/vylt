package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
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

func renderV3(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	const ss = 4 // 4x4 supersampling for crisp edges at every resolution
	inv := 128.0 / float64(size)

	// Cyan gradient: #38BDF8 (56,189,248) -> #06B6D4 (6,182,212)
	r1, g1, b1 := 56.0, 189.0, 248.0
	r2, g2, b2 := 6.0, 182.0, 212.0

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			hits := 0
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					fx := (float64(x) + (float64(sx)+0.5)/float64(ss)) * inv
					fy := (float64(y) + (float64(sy)+0.5)/float64(ss)) * inv
					if pointInPoly(fx, fy, v3Poly) {
						hits++
					}
				}
			}
			if hits == 0 {
				continue
			}
			a := uint8((hits * 255) / (ss * ss))
			// Diagonal gradient matching SVG (10%,10%) -> (90%,90%)
			gx := (float64(x) + 0.5) / float64(size)
			gy := (float64(y) + 0.5) / float64(size)
			t := ((gx-0.1)+(gy-0.1)) / 1.6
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
	binary.Write(&out, binary.LittleEndian, uint16(0))            // reserved
	binary.Write(&out, binary.LittleEndian, uint16(1))            // type: ICO
	binary.Write(&out, binary.LittleEndian, uint16(len(sizes)))   // count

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
		binary.Write(&out, binary.LittleEndian, uint16(1))                 // planes
		binary.Write(&out, binary.LittleEndian, uint16(32))                // bpp
		binary.Write(&out, binary.LittleEndian, uint32(len(pngBlobs[i])))  // bytes
		binary.Write(&out, binary.LittleEndian, offset)                    // offset
		offset += uint32(len(pngBlobs[i]))
	}
	for _, blob := range pngBlobs {
		out.Write(blob)
	}
	return os.WriteFile(path, out.Bytes(), 0o644)
}

func main() {
	if err := os.MkdirAll("assets", 0o755); err != nil {
		panic(err)
	}
	sizes := []int{16, 24, 32, 48, 64, 128, 256}
	if err := writeICO("assets/vylt.ico", sizes); err != nil {
		panic(err)
	}

	f, err := os.Create("assets/vylt-512.png")
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, renderV3(512)); err != nil {
		panic(err)
	}
	fmt.Println("Generated assets/vylt.ico and assets/vylt-512.png")
}
