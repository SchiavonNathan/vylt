//go:build windows

package hwmon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"vylt/internal/appenv"
)

func TestPawnIOStoreManagedBlocksExternalDownloads(t *testing.T) {
	restore := appenv.SetStoreManagedOverrideForTest(true)
	defer restore()

	if err := DownloadPawnIOModules(context.Background()); !errors.Is(err, ErrStoreManaged) {
		t.Fatalf("expected ErrStoreManaged from DownloadPawnIOModules, got %v", err)
	}
	if err := SetupPawnIO(context.Background(), "AMD"); !errors.Is(err, ErrStoreManaged) {
		t.Fatalf("expected ErrStoreManaged from SetupPawnIO, got %v", err)
	}
}

func TestValidateGitHubURL(t *testing.T) {
	allowedDownloads := []string{
		"https://github.com/namazso/PawnIO.Setup/releases/download/v2.0.0/PawnIO_setup.exe",
		"https://objects.githubusercontent.com/github-production-release-asset/12345",
		"https://release-assets.githubusercontent.com/github-production-release-asset/12345",
		"https://github-releases.githubusercontent.com/12345",
	}
	for _, u := range allowedDownloads {
		if err := validateGitHubURL(u, false); err != nil {
			t.Fatalf("expected %q to be allowed, got %v", u, err)
		}
	}

	if err := validateGitHubURL(pawnIOSetupReleaseAPI, true); err != nil {
		t.Fatalf("expected API URL to be allowed when allowAPI=true, got %v", err)
	}
	if err := validateGitHubURL(pawnIOSetupReleaseAPI, false); !errors.Is(err, ErrUntrustedURL) {
		t.Fatalf("expected API URL to be rejected when allowAPI=false, got %v", err)
	}

	rejected := []string{
		"",
		"http://github.com/namazso/PawnIO.Setup/releases/download/v2.0.0/PawnIO_setup.exe",
		"https://evil.com/PawnIO_setup.exe",
		"https://github.com.evil.com/PawnIO_setup.exe",
		"https://user:pass@github.com/namazso/PawnIO.Setup/releases/download/v2.0.0/PawnIO_setup.exe",
		"file:///C:/Windows/System32/cmd.exe",
	}
	for _, u := range rejected {
		if err := validateGitHubURL(u, true); !errors.Is(err, ErrUntrustedURL) {
			t.Fatalf("expected %q to be rejected with ErrUntrustedURL, got %v", u, err)
		}
	}
}

func TestStageAndVerifyAuthenticodeSignature(t *testing.T) {
	// 1. Non-PE payload must fail immediately before creating temp artifacts.
	if _, _, err := stageVerifiedPawnIOInstaller([]byte("not-a-pe")); !errors.Is(err, ErrUntrustedBinary) {
		t.Fatalf("expected ErrUntrustedBinary for non-PE data, got %v", err)
	}

	// 2. Unsigned PE-like payload must fail WinVerifyTrust and clean up its temp dir.
	unsignedPE := append([]byte{'M', 'Z'}, make([]byte, 256)...)
	if tmpDir, _, err := stageVerifiedPawnIOInstaller(unsignedPE); !errors.Is(err, ErrUntrustedBinary) {
		if tmpDir != "" {
			_ = os.RemoveAll(tmpDir)
		}
		t.Fatalf("expected ErrUntrustedBinary for unsigned PE, got %v", err)
	}

	// 3. Direct WinVerifyTrust check on an unsigned temp file.
	unsignedPath := filepath.Join(t.TempDir(), "unsigned.exe")
	if err := os.WriteFile(unsignedPath, unsignedPE, 0o600); err != nil {
		t.Fatalf("write unsigned file: %v", err)
	}
	if err := verifyAuthenticodeSignature(unsignedPath); !errors.Is(err, ErrUntrustedBinary) {
		t.Fatalf("expected ErrUntrustedBinary for unsigned file, got %v", err)
	}

	// 4. Positive check: verify WinVerifyTrust succeeds on a real embedded-signed Windows binary.
	sysRoot := os.Getenv("SystemRoot")
	if sysRoot == "" {
		sysRoot = `C:\Windows`
	}
	candidates := []string{
		filepath.Join(sysRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe"),
		filepath.Join(sysRoot, "System32", "msiexec.exe"),
		filepath.Join(sysRoot, "explorer.exe"),
		filepath.Join(sysRoot, "System32", "cmd.exe"),
	}
	verified := false
	for _, p := range candidates {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if err := verifyAuthenticodeSignature(p); err == nil {
			t.Logf("WinVerifyTrust verified embedded signature on %s", p)
			verified = true
			break
		}
	}
	if !verified {
		t.Fatalf("expected WinVerifyTrust to accept at least one standard signed Windows binary among %v", candidates)
	}
}

func TestShellExecuteAndWait(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) == 8 && unsafe.Sizeof(shellExecuteInfoW{}) != 112 {
		t.Fatalf("expected 64-bit SHELLEXECUTEINFOW size 112, got %d", unsafe.Sizeof(shellExecuteInfoW{}))
	}

	code, err := runShellExecuteAndWait(context.Background(), "", "cmd.exe", "/c exit 0", 0)
	if err != nil || code != 0 {
		t.Fatalf("expected exit 0, got code=%d err=%v", code, err)
	}

	code, err = runShellExecuteAndWait(context.Background(), "", "cmd.exe", "/c exit 7", 0)
	if err != nil || code != 7 {
		t.Fatalf("expected exit 7, got code=%d err=%v", code, err)
	}

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := runShellExecuteAndWait(canceled, "", "cmd.exe", "/c exit 0", 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
