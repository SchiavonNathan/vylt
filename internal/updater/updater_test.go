package updater

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	if CompareSemver("1.0.0", "v1.0.1") != -1 {
		t.Fatal("expected 1.0.0 < v1.0.1")
	}
	if CompareSemver("v1.2.0", "1.2.0") != 0 {
		t.Fatal("expected v1.2.0 == 1.2.0")
	}
	if CompareSemver("1.10.0", "1.2.9") != 1 {
		t.Fatal("expected 1.10.0 > 1.2.9")
	}
}

func TestVerifySHA256(t *testing.T) {
	payload := []byte("vylt-release-binary")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	if err := VerifySHA256(payload, hexSum+"  Vylt.exe\r\n"); err != nil {
		t.Fatalf("expected valid checksum, got %v", err)
	}
	if err := VerifySHA256(payload, "0000000000000000000000000000000000000000000000000000000000000000  Vylt.exe"); err == nil {
		t.Fatal("expected checksum mismatch error")
	}
}
