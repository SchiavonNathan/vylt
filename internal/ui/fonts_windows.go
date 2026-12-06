//go:build windows

package ui

import (
	_ "embed"
	"sync"
	"unsafe"
)

//go:embed fonts/PlusJakartaSans-Regular.ttf
var fontPJSRegular []byte

//go:embed fonts/PlusJakartaSans-Medium.ttf
var fontPJSMedium []byte

//go:embed fonts/PlusJakartaSans-SemiBold.ttf
var fontPJSSemiBold []byte

//go:embed fonts/PlusJakartaSans-Bold.ttf
var fontPJSBold []byte

var (
	procAddFontMemResourceEx = modGdi32.NewProc("AddFontMemResourceEx")

	embeddedFontOnce   sync.Once
	embeddedFontLoaded bool
	embeddedFontHandles []uintptr
)

func ensureEmbeddedFontsLoaded() {
	embeddedFontOnce.Do(func() {
		if procAddFontMemResourceEx.Find() != nil {
			return
		}
		blobs := [][]byte{fontPJSRegular, fontPJSMedium, fontPJSSemiBold, fontPJSBold}
		okCount := 0
		for _, blob := range blobs {
			if len(blob) == 0 {
				continue
			}
			var numFonts uint32
			h, _, _ := procAddFontMemResourceEx.Call(
				uintptr(unsafe.Pointer(&blob[0])),
				uintptr(len(blob)),
				0,
				uintptr(unsafe.Pointer(&numFonts)),
			)
			if h != 0 && numFonts > 0 {
				embeddedFontHandles = append(embeddedFontHandles, h)
				okCount++
			}
		}
		embeddedFontLoaded = (okCount >= 2)
	})
}

// resolveUIFont returns the exact GDI family name and weight for our embedded Plus Jakarta Sans
// static weights (falling back cleanly to Segoe UI if memory font registration fails).
func resolveUIFont(weight int32) (string, int32) {
	ensureEmbeddedFontsLoaded()
	if !embeddedFontLoaded {
		return "Segoe UI", weight
	}
	switch {
	case weight >= fwBold:
		return "Plus Jakarta Sans", fwBold
	case weight >= fwSemibold:
		return "Plus Jakarta Sans SemiBold", fwRegular
	case weight >= fwMedium:
		return "Plus Jakarta Sans Medium", fwRegular
	default:
		return "Plus Jakarta Sans", fwRegular
	}
}
