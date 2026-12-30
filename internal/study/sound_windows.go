//go:build windows

package study

import (
	"sync/atomic"
	"syscall"
	"testing"
	"unsafe"
)

const (
	sndSync      = 0x00000000
	sndAsync     = 0x00000001
	sndNoDefault = 0x00000002
	sndAlias     = 0x00010000
)

var (
	winmmDLL         = syscall.NewLazyDLL("winmm.dll")
	procPlaySoundW   = winmmDLL.NewProc("PlaySoundW")
	soundMutedDirect atomic.Bool
)

// SetSoundMutedForTests suppresses Windows chime playback when true.
func SetSoundMutedForTests(muted bool) {
	soundMutedDirect.Store(muted)
}

// PlayChime plays a gentle Windows system sound when a focus or break phase completes.
// Fails silently if audio is unavailable and never plays during `go test`.
func PlayChime(isBreak bool) {
	if testing.Testing() || soundMutedDirect.Load() {
		return
	}
	if err := procPlaySoundW.Find(); err != nil {
		return
	}
	alias := "SystemAsterisk"
	if isBreak {
		alias = "SystemNotification"
	}
	ptr, err := syscall.UTF16PtrFromString(alias)
	if err != nil {
		return
	}
	flags := uintptr(sndAlias | sndAsync | sndNoDefault)
	_, _, _ = procPlaySoundW.Call(uintptr(unsafe.Pointer(ptr)), 0, flags)
}
