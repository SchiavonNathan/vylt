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
	"strings"
	"testing"

	"vylt/internal/appenv"
)

func enableLoopbackForTest(t *testing.T) {
	t.Helper()
	prev := allowLoopbackForTest
	allowLoopbackForTest = true
	t.Cleanup(func() {
		allowLoopbackForTest = prev
	})
}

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
	enableLoopbackForTest(t)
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

func TestDownloadVerifiedRequiresChecksumFailClosed(t *testing.T) {
	enableLoopbackForTest(t)
	restore := appenv.SetStoreManagedOverrideForTest(false)
	defer restore()

	assetHits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assetHits++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("should-never-be-downloaded-without-checksum"))
	}))
	defer srv.Close()

	_, err := DownloadVerified(context.Background(), srv.URL+"/Vylt.exe", "", nil)
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch when checksumURL is empty, got %v", err)
	}
	if ClassifyError(err) != ErrKindChecksum {
		t.Fatalf("expected ErrKindChecksum, got %v", ClassifyError(err))
	}
	if assetHits != 0 {
		t.Fatalf("expected fail-closed before downloading asset, got %d requests", assetHits)
	}

	relNoExeChecksum := &ReleaseInfo{
		TagName: "v9.9.9",
		ExeURL:  srv.URL + "/Vylt.exe",
	}
	if relNoExeChecksum.CanApplyInApp() {
		t.Fatal("expected CanApplyInApp to be false when ExeURL has no ChecksumURL")
	}
	if err := StageAndLaunchUpdate(context.Background(), relNoExeChecksum, nil); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch from StageAndLaunchUpdate without checksum, got %v", err)
	}

	relNoMSIChecksum := &ReleaseInfo{
		TagName: "v9.9.9",
		MSIURL:  srv.URL + "/Vylt-Setup.msi",
	}
	if relNoMSIChecksum.CanApplyInApp() {
		t.Fatal("expected CanApplyInApp to be false when MSIURL has no MSIChecksumURL")
	}
	if err := StageAndLaunchUpdate(context.Background(), relNoMSIChecksum, nil); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch from StageAndLaunchUpdate for MSI without checksum, got %v", err)
	}

	relFallbackVerifiedMSI := &ReleaseInfo{
		TagName:        "v9.9.9",
		ExeURL:         srv.URL + "/Vylt.exe",
		MSIURL:         srv.URL + "/Vylt-Setup.msi",
		MSIChecksumURL: srv.URL + "/Vylt-Setup.msi.sha256",
	}
	if !relFallbackVerifiedMSI.CanApplyInApp() {
		t.Fatal("expected CanApplyInApp to be true when MSI asset has matching MSIChecksumURL")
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
	enableLoopbackForTest(t)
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
	enableLoopbackForTest(t)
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

	// 3. Stage inside isolated temp dir & execute real PowerShell swap script against a temp target exe
	dir := t.TempDir()
	targetExe := filepath.Join(dir, "Vylt.exe")
	if err := os.WriteFile(targetExe, []byte("VYLT-OLD-BINARY-v1.4.0"), 0o755); err != nil {
		t.Fatalf("write old exe: %v", err)
	}
	cleanupDir, stagedExe, err := writeTempStagedFile("Vylt.exe.update", data, 0o700)
	if err != nil {
		t.Fatalf("writeTempStagedFile: %v", err)
	}

	script := buildExeSwapScript(0, stagedExe, targetExe, false, cleanupDir)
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
	if _, err := os.Stat(cleanupDir); !os.IsNotExist(err) {
		t.Fatalf("expected temp staging directory %s to be cleaned up", cleanupDir)
	}
	if _, err := os.Stat(targetExe + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("expected backup file to be cleaned up")
	}
}

func TestValidateUpdateURLAllowlistAndRedirects(t *testing.T) {
	// Production default (allowLoopbackForTest == false) must reject loopback and non-GitHub hosts.
	allowedDownloads := []string{
		"https://github.com/SchiavonNathan/vylt/releases/download/v1.6.4/Vylt.exe",
		"https://objects.githubusercontent.com/github-production-release-asset/12345",
		"https://release-assets.githubusercontent.com/github-production-release-asset/12345",
		"https://github-releases.githubusercontent.com/12345",
	}
	for _, u := range allowedDownloads {
		if err := ValidateUpdateURL(u, false); err != nil {
			t.Fatalf("expected %q allowed, got %v", u, err)
		}
	}
	if err := ValidateUpdateURL(LatestReleaseAPI, true); err != nil {
		t.Fatalf("expected LatestReleaseAPI allowed when allowAPI=true, got %v", err)
	}
	if err := ValidateUpdateURL(LatestReleaseAPI, false); !errors.Is(err, ErrUntrustedURL) {
		t.Fatalf("expected LatestReleaseAPI rejected when allowAPI=false, got %v", err)
	}

	rejected := []string{
		"",
		"http://github.com/SchiavonNathan/vylt/releases/download/v1.6.4/Vylt.exe",
		"http://127.0.0.1:8080/Vylt.exe",
		"https://evil.example/Vylt.exe",
		"https://github.com.evil.example/Vylt.exe",
		"https://user:pass@github.com/SchiavonNathan/vylt/releases/download/v1.6.4/Vylt.exe",
		"file:///C:/Windows/System32/cmd.exe",
	}
	for _, u := range rejected {
		if err := ValidateUpdateURL(u, true); !errors.Is(err, ErrUntrustedURL) {
			t.Fatalf("expected %q rejected with ErrUntrustedURL, got %v", u, err)
		}
	}

	// Verify CheckRedirect blocks redirect to untrusted external host even when test loopback is enabled.
	enableLoopbackForTest(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.example/Vylt.exe", http.StatusFound)
	}))
	defer srv.Close()

	_, err := DownloadVerified(context.Background(), srv.URL+"/Vylt.exe", srv.URL+"/Vylt.exe.sha256", nil)
	if !errors.Is(err, ErrUntrustedURL) {
		t.Fatalf("expected redirect to evil.example blocked with ErrUntrustedURL, got %v", err)
	}

	// Verify MSI helper script cleans up its parent temp directory.
	msiScript := buildMSIHelperScript(1234, `C:\Temp\vylt-update-1\Vylt-Setup-update.msi`, `C:\Temp\vylt-update-1`, `C:\App\Vylt.exe`)
	if !strings.Contains(msiScript, `Remove-Item -LiteralPath 'C:\Temp\vylt-update-1' -Recurse -Force`) {
		t.Fatalf("expected MSI helper script to clean up temp directory, got:\n%s", msiScript)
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
