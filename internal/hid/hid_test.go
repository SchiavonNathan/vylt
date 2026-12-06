//go:build windows

package hid

import (
	"testing"
	"unsafe"
)

func TestHidpValueCapsStructSize(t *testing.T) {
	if got := unsafe.Sizeof(hidpValueCaps{}); got != 72 {
		t.Fatalf("expected sizeof(hidpValueCaps)==72, got %d", got)
	}
}
