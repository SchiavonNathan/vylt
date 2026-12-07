package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"vylt/internal/appenv"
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

func TestStoreManagedBlocksExternalUpdates(t *testing.T) {
	restore := appenv.SetStoreManagedOverrideForTest(true)
	defer restore()

	rel := &ReleaseInfo{
		TagName: "v9.9.9",
		ExeURL:  "https://example.com/Vylt.exe",
	}
	if rel.CanApplyInApp() {
		t.Fatal("expected CanApplyInApp to be false when Store-managed")
	}
	if _, _, err := CheckLatest(context.Background()); !errors.Is(err, ErrStoreManaged) {
		t.Fatalf("expected ErrStoreManaged from CheckLatest, got %v", err)
	}
	if err := StageAndLaunchUpdate(context.Background(), rel, nil); !errors.Is(err, ErrStoreManaged) {
		t.Fatalf("expected ErrStoreManaged from StageAndLaunchUpdate, got %v", err)
	}
}

func TestClassifyUpdateErrors(t *testing.T) {
	restore := appenv.SetStoreManagedOverrideForTest(false)
	defer restore()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rate403":
			w.WriteHeader(http.StatusForbidden)
		case "/rate429":
			w.WriteHeader(http.StatusTooManyRequests)
		case "/err500":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	if _, _, err := CheckLatestFromURL(context.Background(), srv.URL+"/rate403", "1.4.0"); ClassifyError(err) != ErrKindRateLimit {
		t.Fatalf("expected ErrKindRateLimit for 403, got %v (%v)", ClassifyError(err), err)
	}
	if _, _, err := CheckLatestFromURL(context.Background(), srv.URL+"/rate429", "1.4.0"); ClassifyError(err) != ErrKindRateLimit {
		t.Fatalf("expected ErrKindRateLimit for 429, got %v (%v)", ClassifyError(err), err)
	}
	if _, _, err := CheckLatestFromURL(context.Background(), srv.URL+"/err500", "1.4.0"); ClassifyError(err) != ErrKindServer {
		t.Fatalf("expected ErrKindServer for 500, got %v (%v)", ClassifyError(err), err)
	}
	if _, _, err := CheckLatestFromURL(context.Background(), "http://127.0.0.1:1/unreachable", "1.4.0"); ClassifyError(err) != ErrKindNetwork {
		t.Fatalf("expected ErrKindNetwork for unreachable host, got %v (%v)", ClassifyError(err), err)
	}
	if got := ClassifyError(context.DeadlineExceeded); got != ErrKindNetwork {
		t.Fatalf("expected ErrKindNetwork for DeadlineExceeded, got %v", got)
	}
	if got := ClassifyError(VerifySHA256([]byte("abc"), "invalid")); got != ErrKindChecksum {
		t.Fatalf("expected ErrKindChecksum for invalid checksum, got %v", got)
	}
	if got := ClassifyError(fmt.Errorf("%w: disk", ErrWriteFailed)); got != ErrKindPermission {
		t.Fatalf("expected ErrKindPermission for ErrWriteFailed, got %v", got)
	}
	if got := ClassifyError(os.ErrPermission); got != ErrKindPermission {
		t.Fatalf("expected ErrKindPermission for os.ErrPermission, got %v", got)
	}
	if got := ClassifyError(errors.New("other")); got != ErrKindUnknown {
		t.Fatalf("expected ErrKindUnknown for generic error, got %v", got)
	}
}
