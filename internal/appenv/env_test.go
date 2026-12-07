package appenv

import "testing"

func TestStoreManagedOverride(t *testing.T) {
	restoreTrue := SetStoreManagedOverrideForTest(true)
	if !IsStoreManaged() {
		t.Fatal("expected IsStoreManaged() == true under override")
	}
	restoreTrue()

	restoreFalse := SetStoreManagedOverrideForTest(false)
	if IsStoreManaged() {
		t.Fatal("expected IsStoreManaged() == false under override")
	}
	restoreFalse()
}
