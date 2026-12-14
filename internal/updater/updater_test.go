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
	"os/exec"
	"path/filepath"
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

func TestStandaloneUpdateEndToEndSwap(t *testing.T) {
	restore := appenv.SetStoreManagedOverrideForTest(false)
	defer restore()

	newPayload := []byte("VYLT-NEW-STANDALONE-BINARY-v9.9.9")
	sum := sha256.Sum256(newPayload)
	validHex := hex.EncodeToString(sum[:])

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{
				"tag_name": "v9.9.9",
				"html_url": "%s/release",
				"assets": [
					{"name": "Vylt.exe", "browser_download_url": "%s/Vylt.exe"},
					{"name": "Vylt.exe.sha256", "browser_download_url": "%s/Vylt.exe.sha256"}
				]
			}`, srv.URL, srv.URL, srv.URL)
		case "/Vylt.exe":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(newPayload)
		case "/Vylt.exe.sha256":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(validHex + "  Vylt.exe\n"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	// 1. Check for update against standalone endpoint
	rel, hasUpdate, err := CheckLatestFromURL(context.Background(), srv.URL+"/releases/latest", "1.4.0")
	if err != nil {
		t.Fatalf("CheckLatestFromURL failed: %v", err)
	}
	if !hasUpdate || rel == nil || rel.TagName != "v9.9.9" {
		t.Fatalf("expected update v9.9.9, got hasUpdate=%v rel=%+v", hasUpdate, rel)
	}
	if !rel.CanApplyInApp() {
		t.Fatal("expected standalone release to be applicable in-app")
	}

	// 2. Download & SHA-256 verify
	lastPct := 0
	data, err := DownloadVerified(context.Background(), rel.ExeURL, rel.ChecksumURL, func(pct int) {
		lastPct = pct
	})
	if err != nil {
		t.Fatalf("DownloadVerified failed: %v", err)
	}
	if lastPct != 100 || string(data) != string(newPayload) {
		t.Fatalf("unexpected download payload or pct=%d", lastPct)
	}

	// 3. Stage & execute real PowerShell swap script against a temp target exe (without relaunching)
	dir := t.TempDir()
	targetExe := filepath.Join(dir, "Vylt.exe")
	stagedExe := targetExe + ".update"
	if err := os.WriteFile(targetExe, []byte("VYLT-OLD-BINARY-v1.4.0"), 0o755); err != nil {
		t.Fatalf("write old exe: %v", err)
	}
	if err := os.WriteFile(stagedExe, data, 0o755); err != nil {
		t.Fatalf("write staged exe: %v", err)
	}

	script := buildExeSwapScript(0, stagedExe, targetExe, false)
	out, err := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script).CombinedOutput()
	if err != nil {
		t.Fatalf("swap script failed: %v\noutput: %s", err, string(out))
	}

	gotBytes, err := os.ReadFile(targetExe)
	if err != nil {
		t.Fatalf("read swapped target exe: %v", err)
	}
	if string(gotBytes) != string(newPayload) {
		t.Fatalf("expected swapped exe to contain new payload, got %q", string(gotBytes))
	}
	if _, err := os.Stat(stagedExe); !os.IsNotExist(err) {
		t.Fatalf("expected staged update file to be removed")
	}
	if _, err := os.Stat(targetExe + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("expected backup file to be cleaned up")
	}
}

func TestLiveStandaloneGitHubUpdate(t *testing.T) {
	if os.Getenv("VYLT_LIVE_UPDATE_TEST") != "1" {
		t.Skip("set VYLT_LIVE_UPDATE_TEST=1 to run live GitHub release download & SHA-256 verification")
	}
	if appenv.IsStoreManaged() {
		t.Fatal("expected non-Store standalone environment")
	}
	rel, hasUpdate, err := CheckLatestFromURL(context.Background(), LatestReleaseAPI, "1.3.0")
	if err != nil {
		t.Fatalf("live CheckLatestFromURL failed: %v", err)
	}
	if !hasUpdate || rel == nil {
		t.Fatalf("expected live release newer than 1.3.0, got hasUpdate=%v rel=%+v", hasUpdate, rel)
	}
	if !rel.CanApplyInApp() {
		t.Fatalf("expected live release %s to support in-app update (ExeURL=%q MSIURL=%q)", rel.TagName, rel.ExeURL, rel.MSIURL)
	}
	lastPct := 0
	data, err := DownloadVerified(context.Background(), rel.ExeURL, rel.ChecksumURL, func(pct int) {
		lastPct = pct
	})
	if err != nil {
		t.Fatalf("live DownloadVerified failed: %v", err)
	}
	if len(data) < 1024*1024 || lastPct != 100 {
		t.Fatalf("unexpected live download: bytes=%d pct=%d", len(data), lastPct)
	}
	t.Logf("Live standalone update verified: tag=%s bytes=%d sha256=OK", rel.TagName, len(data))
}
