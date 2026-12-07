package appenv

import "sync/atomic"

// storeOverride allows tests to deterministically simulate Store/MSIX mode or unpackaged mode.
// 0 = auto (detect runtime / build tag), 1 = force false, 2 = force true.
var storeOverride atomic.Int32

// IsStoreManaged reports whether Vylt is running as a Microsoft Store / MSIX packaged app
// (detected at runtime via Windows Package Identity or forced via `-tags store`).
// When true, external self-updating and internal install/uninstall flows must be disabled.
func IsStoreManaged() bool {
	switch storeOverride.Load() {
	case 1:
		return false
	case 2:
		return true
	}
	if forceStoreBuild {
		return true
	}
	return hasPackageIdentity()
}

// SetStoreManagedOverrideForTest overrides IsStoreManaged in unit tests and returns a cleanup function.
func SetStoreManagedOverrideForTest(enabled bool) func() {
	prev := storeOverride.Load()
	if enabled {
		storeOverride.Store(2)
	} else {
		storeOverride.Store(1)
	}
	return func() {
		storeOverride.Store(prev)
	}
}
