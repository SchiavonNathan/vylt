//go:build windows

package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// spriteClip holds one or more RGBA animation frames decoded from a
// horizontal PNG sprite strip or user-supplied animated GIF/PNG.
type spriteClip struct {
	frames   []*image.NRGBA
	w, h     int
	pixelArt bool
}

func (sc *spriteClip) frameAt(tick int) *image.NRGBA {
	if sc == nil || len(sc.frames) == 0 {
		return nil
	}
	n := len(sc.frames)
	idx := tick % n
	if idx < 0 {
		idx += n
	}
	return sc.frames[idx]
}

var (
	customSpriteMu    sync.Mutex
	customSpriteCache = map[string]*customThemeSpriteCache{}
)

type customThemeSpriteCache struct {
	lastCheck time.Time
	clips     map[string]*spriteClip // state ("idle", "charging", "critical", "full") -> clip
}

// CustomSpritesRootDir returns %APPDATA%\Vylt\sprites where users can drop custom
// GIFs or PNG sprite sheets per theme (e.g. sprites\starblade\idle.gif, charging.gif).
func CustomSpritesRootDir() string {
	appData, err := os.UserConfigDir()
	if err != nil || appData == "" {
		appData = "."
	}
	return filepath.Join(appData, "Vylt", "sprites")
}

// EnsureCustomSpritesDir ensures the user sprites directory exists and writes a quick guide.
func EnsureCustomSpritesDir() string {
	root := CustomSpritesRootDir()
	_ = os.MkdirAll(root, 0o755)
	for _, sub := range []string{"starblade"} {
		_ = os.MkdirAll(filepath.Join(root, sub), 0o755)
	}
	readmePath := filepath.Join(root, "README.txt")
	if _, err := os.Stat(readmePath); err != nil {
		guide := "Vylt — Custom Sprites & Animated GIFs\r\n" +
			"=====================================\r\n\r\n" +
			"Drop your own animated GIFs or transparent PNGs inside any theme folder:\r\n" +
			"  arcade\\       (Retro Arcade)\r\n" +
			"  pixelquest\\   (Pixel Quest)\r\n" +
			"  neonmaze\\     (Neon Maze)\r\n" +
			"  hyperdash\\    (Hyper Dash)\r\n" +
			"  voltspark\\    (Volt Spark)\r\n" +
			"  bonfire\\      (Bonfire Zen)\r\n" +
			"  starblade\\    (Star Blade)\r\n" +
			"  voxelcraft\\   (Voxel Craft)\r\n\r\n" +
			"Supported filenames (auto-loaded without restarting Vylt):\r\n" +
			"  idle.gif      or idle.png      (normal state)\r\n" +
			"  charging.gif  or charging.png  (when any peripheral is charging)\r\n" +
			"  full.gif      or full.png      (when all peripherals are at 100%)\r\n" +
			"  critical.gif  or critical.png  (when any peripheral is <= 15%)\r\n\r\n" +
			"Horizontal PNG sprite sheets are also supported by adding the frame count:\r\n" +
			"  e.g. idle_6f.png, charging_4f.png\r\n"
		_ = os.WriteFile(readmePath, []byte(guide), 0o644)
	}
	return root
}

func toNRGBA(src image.Image) *image.NRGBA {
	if n, ok := src.(*image.NRGBA); ok {
		return n
	}
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

func decodePNGStrip(raw []byte, frameCount int, pixelArt bool) *spriteClip {
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	full := toNRGBA(img)
	fb := full.Bounds()
	fw, fh := fb.Dx(), fb.Dy()
	if fw <= 0 || fh <= 0 {
		return nil
	}
	if frameCount <= 1 || frameCount > fw {
		return &spriteClip{frames: []*image.NRGBA{full}, w: fw, h: fh, pixelArt: pixelArt}
	}
	cellW := fw / frameCount
	if cellW <= 0 {
		return &spriteClip{frames: []*image.NRGBA{full}, w: fw, h: fh, pixelArt: pixelArt}
	}
	frames := make([]*image.NRGBA, 0, frameCount)
	for i := 0; i < frameCount; i++ {
		cell := image.NewNRGBA(image.Rect(0, 0, cellW, fh))
		srcPt := image.Pt(fb.Min.X+i*cellW, fb.Min.Y)
		draw.Draw(cell, cell.Bounds(), full, srcPt, draw.Src)
		frames = append(frames, cell)
	}
	return &spriteClip{frames: frames, w: cellW, h: fh, pixelArt: pixelArt}
}

// decodeGIFClip decodes an animated GIF into independent composited NRGBA frames
// respecting GIF disposal modes so transparent anime sprites render cleanly without trails.
func decodeGIFClip(raw []byte) *spriteClip {
	g, err := gif.DecodeAll(bytes.NewReader(raw))
	if err != nil || len(g.Image) == 0 {
		return nil
	}
	w, h := g.Config.Width, g.Config.Height
	if w <= 0 || h <= 0 {
		b := g.Image[0].Bounds()
		w, h = b.Dx(), b.Dy()
	}
	if w <= 0 || h <= 0 {
		return nil
	}

	canvasImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	frames := make([]*image.NRGBA, 0, len(g.Image))

	for i, src := range g.Image {
		var backup *image.NRGBA
		disp := byte(gif.DisposalNone)
		if i < len(g.Disposal) {
			disp = g.Disposal[i]
		}
		if disp == gif.DisposalPrevious {
			backup = image.NewNRGBA(canvasImg.Bounds())
			copy(backup.Pix, canvasImg.Pix)
		}

		draw.Draw(canvasImg, src.Bounds(), src, src.Bounds().Min, draw.Over)

		snap := image.NewNRGBA(canvasImg.Bounds())
		copy(snap.Pix, canvasImg.Pix)
		frames = append(frames, snap)

		switch disp {
		case gif.DisposalBackground:
			draw.Draw(canvasImg, src.Bounds(), image.NewUniform(color.NRGBA{0, 0, 0, 0}), image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			if backup != nil {
				copy(canvasImg.Pix, backup.Pix)
			}
		}
	}

	pixelArt := w <= 96 && h <= 96
	return &spriteClip{frames: frames, w: w, h: h, pixelArt: pixelArt}
}

// loadUserCustomSprite checks %APPDATA%\Vylt\sprites\<themeID>\ for user-supplied GIFs or PNGs.
// States checked in priority order: requested state (e.g. "charging"), then "idle".
func loadUserCustomSprite(themeID, state string) *spriteClip {
	customSpriteMu.Lock()
	defer customSpriteMu.Unlock()

	now := time.Now()
	entry, ok := customSpriteCache[themeID]
	if !ok || now.Sub(entry.lastCheck) > 3*time.Second {
		entry = &customThemeSpriteCache{
			lastCheck: now,
			clips:     map[string]*spriteClip{},
		}
		dir := filepath.Join(CustomSpritesRootDir(), themeID)
		if files, err := os.ReadDir(dir); err == nil {
			for _, f := range files {
				if f.IsDir() {
					continue
				}
				lower := strings.ToLower(f.Name())
				ext := filepath.Ext(lower)
				if ext != ".gif" && ext != ".png" {
					continue
				}
				base := strings.TrimSuffix(lower, ext)
				st, frames := parseCustomSpriteFilename(base)
				if st == "" {
					continue
				}
				// Prefer GIF over PNG if both exist for the same state
				if existing := entry.clips[st]; existing != nil && ext == ".png" {
					continue
				}
				raw, err := os.ReadFile(filepath.Join(dir, f.Name()))
				if err != nil || len(raw) == 0 {
					continue
				}
				var clip *spriteClip
				if ext == ".gif" {
					clip = decodeGIFClip(raw)
				} else {
					clip = decodePNGStrip(raw, frames, true)
				}
				if clip != nil {
					entry.clips[st] = clip
				}
			}
		}
		customSpriteCache[themeID] = entry
	}

	if c := entry.clips[state]; c != nil {
		return c
	}
	if state != "idle" {
		return entry.clips["idle"]
	}
	return nil
}

// parseCustomSpriteFilename parses names like "idle", "charging_6f", "critical_4f", "full".
func parseCustomSpriteFilename(base string) (state string, frames int) {
	frames = 1
	parts := strings.Split(base, "_")
	if len(parts) == 0 {
		return "", 1
	}
	switch parts[0] {
	case "idle", "charging", "critical", "full":
		state = parts[0]
	default:
		return "", 1
	}
	if len(parts) >= 2 && strings.HasSuffix(parts[1], "f") {
		if n, err := strconv.Atoi(strings.TrimSuffix(parts[1], "f")); err == nil && n > 1 && n <= 64 {
			frames = n
		}
	}
	return state, frames
}

// DrawSpriteFrame renders an *image.NRGBA sprite onto the canvas at (x, y, drawW, drawH)
// with crisp nearest-neighbor when upscaling pixel art, or premultiplied area-box downsampling
// when scaling down so both retro sprites and crisp anime art look razor-sharp on the taskbar.
func (c *canvas) DrawSpriteFrame(img *image.NRGBA, x, y, drawW, drawH float32, flipX bool, opacity float32, pixelArt bool) {
	if img == nil || drawW <= 1 || drawH <= 1 || opacity <= 0.01 {
		return
	}
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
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
	if minX >= maxX || minY >= maxY {
		return
	}

	scaleX := float32(sw) / drawW
	scaleY := float32(sh) / drawH
	useNearest := pixelArt && scaleX <= 1.05 && scaleY <= 1.05

	for py := minY; py < maxY; py++ {
		if useNearest {
			sy := int((float32(py) + 0.5 - y) * scaleY)
			if sy < 0 {
				sy = 0
			} else if sy >= sh {
				sy = sh - 1
			}
			for px := minX; px < maxX; px++ {
				sx := int((float32(px) + 0.5 - x) * scaleX)
				if flipX {
					sx = sw - 1 - sx
				}
				if sx < 0 {
					sx = 0
				} else if sx >= sw {
					sx = sw - 1
				}
				off := img.PixOffset(b.Min.X+sx, b.Min.Y+sy)
				a := img.Pix[off+3]
				if a == 0 {
					continue
				}
				col := rgba{R: img.Pix[off], G: img.Pix[off+1], B: img.Pix[off+2], A: a}
				c.blendPixel(px, py, col, opacity)
			}
			continue
		}

		// Premultiplied area-box downsampling / smooth resampling
		fy0 := (float32(py) - y) * scaleY
		fy1 := (float32(py+1) - y) * scaleY
		if fy0 < 0 {
			fy0 = 0
		}
		if fy1 > float32(sh) {
			fy1 = float32(sh)
		}
		if fy1 <= fy0 {
			continue
		}
		iy0 := int(math.Floor(float64(fy0)))
		iy1 := int(math.Ceil(float64(fy1)))
		if iy1 > sh {
			iy1 = sh
		}

		for px := minX; px < maxX; px++ {
			fx0 := (float32(px) - x) * scaleX
			fx1 := (float32(px+1) - x) * scaleX
			if flipX {
				fx0, fx1 = float32(sw)-fx1, float32(sw)-fx0
			}
			if fx0 < 0 {
				fx0 = 0
			}
			if fx1 > float32(sw) {
				fx1 = float32(sw)
			}
			if fx1 <= fx0 {
				continue
			}
			ix0 := int(math.Floor(float64(fx0)))
			ix1 := int(math.Ceil(float64(fx1)))
			if ix1 > sw {
				ix1 = sw
			}

			var sumR, sumG, sumB, sumA, sumW float32
			for sy := iy0; sy < iy1; sy++ {
				wy := min32(float32(sy+1), fy1) - max32(float32(sy), fy0)
				if wy <= 0 {
					continue
				}
				for sx := ix0; sx < ix1; sx++ {
					wx := min32(float32(sx+1), fx1) - max32(float32(sx), fx0)
					if wx <= 0 {
						continue
					}
					w := wx * wy
					off := img.PixOffset(b.Min.X+sx, b.Min.Y+sy)
					pa := float32(img.Pix[off+3]) / 255.0
					sumR += float32(img.Pix[off]) * pa * w
					sumG += float32(img.Pix[off+1]) * pa * w
					sumB += float32(img.Pix[off+2]) * pa * w
					sumA += pa * w
					sumW += w
				}
			}
			if sumW <= 0 || sumA <= 0.004 {
				continue
			}
			outA := sumA / sumW
			if outA > 1 {
				outA = 1
			}
			invA := 1.0 / sumA
			col := rgba{
				R: uint8(min32(255, sumR*invA+0.5)),
				G: uint8(min32(255, sumG*invA+0.5)),
				B: uint8(min32(255, sumB*invA+0.5)),
				A: uint8(min32(255, outA*255.0+0.5)),
			}
			c.blendPixel(px, py, col, opacity)
		}
	}
}

// DrawSpriteFit fits a spriteClip frame inside (x, y, maxW, maxH) preserving aspect ratio.
// If alignBottom is true, feet rest on y+maxH; otherwise it is vertically centered.
func (c *canvas) DrawSpriteFit(sc *spriteClip, x, y, maxW, maxH float32, tick int, flipX bool, alignBottom bool, opacity float32) (drawX, drawY, drawW, drawH float32) {
	frame := sc.frameAt(tick)
	if frame == nil || maxW <= 1 || maxH <= 1 {
		return x, y, 0, 0
	}
	aspect := float32(sc.w) / float32(sc.h)
	drawH = maxH
	drawW = drawH * aspect
	if drawW > maxW {
		drawW = maxW
		drawH = drawW / aspect
	}
	drawX = x + (maxW-drawW)/2
	if alignBottom {
		drawY = y + maxH - drawH
	} else {
		drawY = y + (maxH-drawH)/2
	}
	c.DrawSpriteFrame(frame, drawX, drawY, drawW, drawH, flipX, opacity, sc.pixelArt)
	return drawX, drawY, drawW, drawH
}
