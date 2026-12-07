//go:build windows

package appenv

import (
	"sync"
	"syscall"
	"unsafe"
)

var (
	modKernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procGetCurrentPackageFullName = modKernel32.NewProc("GetCurrentPackageFullName")

	pkgIdentityOnce sync.Once
	pkgIdentityVal  bool
)

const (
	errSuccess            = 0
	errInsufficientBuffer = 122
	appModelErrNoPackage  = 15700
)

// hasPackageIdentity checks if the current process runs inside an MSIX / Store AppX package
// using kernel32!GetCurrentPackageFullName.
func hasPackageIdentity() bool {
	pkgIdentityOnce.Do(func() {
		if procGetCurrentPackageFullName.Find() != nil {
			pkgIdentityVal = false
			return
		}
		var length uint32
		r, _, _ := procGetCurrentPackageFullName.Call(uintptr(unsafe.Pointer(&length)), 0)
		switch r {
		case errInsufficientBuffer, errSuccess:
			pkgIdentityVal = length > 0 || r == errSuccess
		case appModelErrNoPackage:
			pkgIdentityVal = false
		default:
			pkgIdentityVal = false
		}
	})
	return pkgIdentityVal
}
