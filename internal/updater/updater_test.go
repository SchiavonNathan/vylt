package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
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

func TestDownloadVerifiedSuccessAndMismatch(t *testing.T) {
	payload := []byte("mock-vylt-executable-binary-data-1234567890")
	sum := sha256.Sum256(payload)
	validHex := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Vylt.exe":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload)
		case "/Vylt.exe.sha256":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(validHex + "  Vylt.exe\n"))
		case "/bad.sha256":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff  Vylt.exe\n"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	lastPct := 0
	got, err := DownloadVerified(context.Background(), srv.URL+"/Vylt.exe", srv.URL+"/Vylt.exe.sha256", func(pct int) {
		lastPct = pct
	})
	if err != nil {
		t.Fatalf("expected verified download to succeed, got %v", err)
	}
	if string(got) != string(payload) || lastPct != 100 {
		t.Fatalf("unexpected download result: len=%d pct=%d", len(got), lastPct)
	}

	if _, err := DownloadVerified(context.Background(), srv.URL+"/Vylt.exe", srv.URL+"/bad.sha256", nil); err == nil {
		t.Fatal("expected sha256 mismatch error for tampered checksum")
	}
}
