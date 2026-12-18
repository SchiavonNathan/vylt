//go:build windows

package hwmon

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/appenv"
)

const (
	pawnIOSetupReleaseAPI   = "https://api.github.com/repos/namazso/PawnIO.Setup/releases/latest"
	pawnIOModulesReleaseAPI = "https://api.github.com/repos/namazso/PawnIO.Modules/releases/latest"
)

var (
	// ErrStoreManaged is returned when external PawnIO downloads are blocked in Microsoft Store builds.
	ErrStoreManaged = errors.New("external PawnIO downloads are disabled in Microsoft Store builds")
	// ErrUntrustedURL is returned when a release or download URL fails HTTPS/host allowlist validation.
	ErrUntrustedURL = errors.New("untrusted PawnIO download URL")
	// ErrUntrustedBinary is returned when a downloaded installer fails Windows Authenticode verification.
	ErrUntrustedBinary = errors.New("PawnIO installer failed Authenticode signature verification")
	// ErrInstallCancelled is returned when the user cancels UAC or the PawnIO installer wizard.
	ErrInstallCancelled = errors.New("PawnIO installation was cancelled or did not complete")
)

var (
	modShell32          = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteExW = modShell32.NewProc("ShellExecuteExW")
	modWintrust         = syscall.NewLazyDLL("wintrust.dll")
	procWinVerifyTrust  = modWintrust.NewProc("WinVerifyTrust")
	procGetExitCodeProc = modKernel32.NewProc("GetExitCodeProcess")
)

const (
	seeMaskNoCloseProcess = 0x00000040
	swShowNormal          = 1
	waitObject0           = 0x00000000
	waitTimeout           = 0x00000102
)

type shellExecuteInfoW struct {
	cbSize         uint32
	fMask          uint32
	hwnd           uintptr
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       uintptr
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      uintptr
	dwHotKey       uint32
	hIconOrMonitor uintptr
	hProcess       uintptr
}

const (
	wtdUINone               = 2
	wtdRevokeWholeChain     = 1
	wtdChoiceFile           = 1
	wtdStateActionVerify    = 1
	wtdStateActionClose     = 2
	wtdRevocationCheckChain = 0x00000040
	invalidHandleValue      = ^uintptr(0)
)

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// WINTRUST_ACTION_GENERIC_VERIFY_V2 {00AAC56B-CD44-11d0-8CC2-00C04FC295EE}
var winTrustActionGenericVerifyV2 = winGUID{
	Data1: 0x00AAC56B,
	Data2: 0xCD44,
	Data3: 0x11D0,
	Data4: [8]byte{0x8C, 0xC2, 0x00, 0xC0, 0x4F, 0xC2, 0x95, 0xEE},
}

type winTrustFileInfo struct {
	cbStruct       uint32
	pcwszFilePath  *uint16
	hFile          uintptr
	pgKnownSubject *winGUID
}

type winTrustData struct {
	cbStruct            uint32
	pPolicyCallbackData uintptr
	pSIPClientData      uintptr
	dwUIChoice          uint32
	fdwRevocationChecks uint32
	dwUnionChoice       uint32
	pFile               *winTrustFileInfo
	dwStateAction       uint32
	hWVTStateData       uintptr
	pwszURLReference    uintptr
	dwProvFlags         uint32
	dwUIContext         uint32
	pSignatureSettings  uintptr
}

// validateGitHubURL enforces HTTPS and an explicit allowlist of official GitHub release hosts.
func validateGitHubURL(rawURL string, allowAPI bool) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUntrustedURL, err)
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return fmt.Errorf("%w: non-https scheme %q", ErrUntrustedURL, u.Scheme)
	}
	if u.User != nil {
		return fmt.Errorf("%w: userinfo not allowed", ErrUntrustedURL)
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "github.com",
		"objects.githubusercontent.com",
		"release-assets.githubusercontent.com",
		"github-releases.githubusercontent.com":
		return nil
	case "api.github.com":
		if allowAPI {
			return nil
		}
	}
	return fmt.Errorf("%w: disallowed host %q", ErrUntrustedURL, host)
}

func newGitHubHTTPClient(timeout time.Duration, allowAPI bool) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("%w: too many redirects", ErrUntrustedURL)
			}
			return validateGitHubURL(req.URL.String(), allowAPI)
		},
	}
}

// verifyAuthenticodeSignature validates a Windows PE executable's embedded Authenticode signature
// against the system trust store using WinVerifyTrust (WINTRUST_ACTION_GENERIC_VERIFY_V2).
func verifyAuthenticodeSignature(filePath string) error {
	pathPtr, err := syscall.UTF16PtrFromString(filePath)
	if err != nil {
		return fmt.Errorf("%w: invalid path: %v", ErrUntrustedBinary, err)
	}
	if err := procWinVerifyTrust.Find(); err != nil {
		return fmt.Errorf("%w: wintrust unavailable: %v", ErrUntrustedBinary, err)
	}

	action := winTrustActionGenericVerifyV2
	fileInfo := winTrustFileInfo{
		cbStruct:      uint32(unsafe.Sizeof(winTrustFileInfo{})),
		pcwszFilePath: pathPtr,
	}
	data := winTrustData{
		cbStruct:            uint32(unsafe.Sizeof(winTrustData{})),
		dwUIChoice:          wtdUINone,
		fdwRevocationChecks: wtdRevokeWholeChain,
		dwUnionChoice:       wtdChoiceFile,
		pFile:               &fileInfo,
		dwStateAction:       wtdStateActionVerify,
		dwProvFlags:         wtdRevocationCheckChain,
	}

	status, _, _ := procWinVerifyTrust.Call(
		invalidHandleValue,
		uintptr(unsafe.Pointer(&action)),
		uintptr(unsafe.Pointer(&data)),
	)

	// Always close the WinVerifyTrust state handle to release allocated trust data.
	data.dwStateAction = wtdStateActionClose
	procWinVerifyTrust.Call(
		invalidHandleValue,
		uintptr(unsafe.Pointer(&action)),
		uintptr(unsafe.Pointer(&data)),
	)

	runtime.KeepAlive(pathPtr)
	runtime.KeepAlive(&fileInfo)
	runtime.KeepAlive(&action)

	if uint32(status) != 0 {
		return fmt.Errorf("%w: WinVerifyTrust status 0x%08X", ErrUntrustedBinary, uint32(status))
	}
	return nil
}

func writeFileAtomic(dst string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(dst)
	tmp, err := os.CreateTemp(dir, filepath.Base(dst)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// ProbePawnIOState checks whether the PawnIO kernel driver and official CPU modules are installed and usable.
func ProbePawnIOState(cpuVendor string) PawnIOState {
	modFile := "IntelMSR.bin"
	if strings.EqualFold(cpuVendor, "AMD") {
		modFile = "AMDFamily17.bin"
	}

	h, st := openPawnIODevice()
	if h != 0 {
		procNtClose.Call(h)
		if _, hasMod := findPawnIOModule(modFile); !hasMod {
			return PawnIONeedsModules
		}
		return PawnIOReady
	}
	// STATUS_ACCESS_DENIED (0xC0000022) means driver IS installed & running, just requires elevation
	if st == 0xC0000022 {
		if _, hasMod := findPawnIOModule(modFile); !hasMod {
			return PawnIONeedsModules
		}
		return PawnIONeedsAdmin
	}

	// Check if PawnIO files exist in Program Files even if driver service isn't started yet
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		if _, err := os.Stat(filepath.Join(pf, "PawnIO", "PawnIO.sys")); err == nil {
			if _, hasMod := findPawnIOModule(modFile); !hasMod {
				return PawnIONeedsModules
			}
			return PawnIONeedsAdmin
		}
	}

	return PawnIONotInstalled
}

type ghRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func fetchGitHubRelease(ctx context.Context, apiURL string) (*ghRelease, error) {
	if err := validateGitHubURL(apiURL, true); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Vylt-HardwareMonitor")
	req.Header.Set("Accept", "application/vnd.github+json")
	client := newGitHubHTTPClient(20*time.Second, true)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github status %d", resp.StatusCode)
	}
	var rel ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512*1024)).Decode(&rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

func downloadBytes(ctx context.Context, rawURL string, maxBytes int64) ([]byte, error) {
	if err := validateGitHubURL(rawURL, false); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Vylt-HardwareMonitor")
	client := newGitHubHTTPClient(60*time.Second, false)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("download exceeds maximum size limit (%d bytes)", maxBytes)
	}
	return data, nil
}

// DownloadPawnIOModules downloads the official signed AMDFamily17.bin and IntelMSR.bin modules
// from namazso/PawnIO.Modules into %LocalAppData%\Vylt\pawnio\.
func DownloadPawnIOModules(ctx context.Context) error {
	if appenv.IsStoreManaged() {
		return ErrStoreManaged
	}
	rel, err := fetchGitHubRelease(ctx, pawnIOModulesReleaseAPI)
	if err != nil {
		return fmt.Errorf("fetch modules release: %w", err)
	}
	zipURL := ""
	for _, a := range rel.Assets {
		if strings.HasSuffix(strings.ToLower(a.Name), ".zip") {
			zipURL = a.BrowserDownloadURL
			break
		}
	}
	if zipURL == "" {
		return fmt.Errorf("no module zip asset found in %s", rel.TagName)
	}
	data, err := downloadBytes(ctx, zipURL, 16*1024*1024)
	if err != nil {
		return fmt.Errorf("download modules zip: %w", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("open modules zip: %w", err)
	}
	destDir := pawnIOModulesDir()
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	extracted := 0
	for _, f := range zr.File {
		base := filepath.Base(f.Name)
		if base != "AMDFamily17.bin" && base != "IntelMSR.bin" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		content, err := io.ReadAll(io.LimitReader(rc, 512*1024))
		_ = rc.Close()
		if err != nil || len(content) == 0 {
			continue
		}
		if err := writeFileAtomic(filepath.Join(destDir, base), content, 0o644); err == nil {
			extracted++
		}
	}
	if extracted == 0 {
		return fmt.Errorf("cpu modules not found in release zip")
	}
	return nil
}

func stageVerifiedPawnIOInstaller(exeData []byte) (tmpDir, exePath string, err error) {
	if len(exeData) < 2 || exeData[0] != 'M' || exeData[1] != 'Z' {
		return "", "", fmt.Errorf("%w: invalid PE executable header", ErrUntrustedBinary)
	}
	tmpDir, err = os.MkdirTemp("", "vylt-pawnio-*")
	if err != nil {
		return "", "", fmt.Errorf("create temp dir: %w", err)
	}
	exePath = filepath.Join(tmpDir, "PawnIO_setup.exe")
	f, err := os.OpenFile(exePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", "", fmt.Errorf("create installer file: %w", err)
	}
	if _, err := f.Write(exeData); err != nil {
		_ = f.Close()
		_ = os.RemoveAll(tmpDir)
		return "", "", fmt.Errorf("write installer file: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", "", fmt.Errorf("close installer file: %w", err)
	}
	if err := verifyAuthenticodeSignature(exePath); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", "", err
	}
	return tmpDir, exePath, nil
}

func runShellExecuteAndWait(ctx context.Context, verb, file, params string, show int32) (uint32, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	var verbPtr *uint16
	if verb != "" {
		var err error
		verbPtr, err = syscall.UTF16PtrFromString(verb)
		if err != nil {
			return 0, err
		}
	}
	filePtr, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		return 0, err
	}
	var paramsPtr *uint16
	if params != "" {
		paramsPtr, err = syscall.UTF16PtrFromString(params)
		if err != nil {
			return 0, err
		}
	}

	sei := shellExecuteInfoW{
		cbSize:       uint32(unsafe.Sizeof(shellExecuteInfoW{})),
		fMask:        seeMaskNoCloseProcess,
		lpVerb:       verbPtr,
		lpFile:       filePtr,
		lpParameters: paramsPtr,
		nShow:        show,
	}
	ok, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	runtime.KeepAlive(verbPtr)
	runtime.KeepAlive(filePtr)
	runtime.KeepAlive(paramsPtr)
	if ok == 0 {
		if errno, isErrno := callErr.(syscall.Errno); isErrno && errno == 1223 { // ERROR_CANCELLED
			return 0, fmt.Errorf("%w: UAC prompt declined", ErrInstallCancelled)
		}
		return 0, fmt.Errorf("ShellExecuteExW failed: %w", callErr)
	}
	if sei.hProcess == 0 {
		return 0, nil
	}
	defer procCloseHandle.Call(sei.hProcess)

	for {
		w, _, _ := procWaitForSingleObject.Call(sei.hProcess, 250)
		if w == waitObject0 {
			break
		}
		if w == waitTimeout {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			continue
		}
		return 0, fmt.Errorf("WaitForSingleObject failed (status 0x%X)", w)
	}

	var exitCode uint32
	procGetExitCodeProc.Call(sei.hProcess, uintptr(unsafe.Pointer(&exitCode)))
	return exitCode, nil
}

// SetupPawnIO downloads the official signed PawnIO modules (AMDFamily17.bin & IntelMSR.bin)
// and, if the PawnIO driver is not yet installed, downloads PawnIO_setup.exe from namazso/PawnIO.Setup,
// verifies its Windows Authenticode signature, launches it with UAC elevation ("runas"),
// waits for the installer process to finish, cleans up the staging directory, and verifies the result.
func SetupPawnIO(ctx context.Context, cpuVendor string) error {
	if appenv.IsStoreManaged() {
		return ErrStoreManaged
	}
	// Always ensure signed CPU modules are present locally
	if err := DownloadPawnIOModules(ctx); err != nil {
		return err
	}
	// If driver is already installed, we're done!
	state := ProbePawnIOState(cpuVendor)
	if state == PawnIOReady || state == PawnIONeedsAdmin {
		return nil
	}

	rel, err := fetchGitHubRelease(ctx, pawnIOSetupReleaseAPI)
	if err != nil {
		return fmt.Errorf("fetch PawnIO installer release: %w", err)
	}
	exeURL := ""
	for _, a := range rel.Assets {
		if strings.EqualFold(a.Name, "PawnIO_setup.exe") {
			exeURL = a.BrowserDownloadURL
			break
		}
	}
	if exeURL == "" {
		return fmt.Errorf("PawnIO_setup.exe not found in release %s", rel.TagName)
	}
	exeData, err := downloadBytes(ctx, exeURL, 32*1024*1024)
	if err != nil {
		return fmt.Errorf("download PawnIO_setup.exe: %w", err)
	}
	tmpDir, tmpPath, err := stageVerifiedPawnIOInstaller(exeData)
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	exitCode, err := runShellExecuteAndWait(ctx, "runas", tmpPath, "", swShowNormal)
	if err != nil {
		return err
	}
	if exitCode != 0 {
		return fmt.Errorf("%w: installer exited with code %d", ErrInstallCancelled, exitCode)
	}
	if ProbePawnIOState(cpuVendor) == PawnIONotInstalled {
		return fmt.Errorf("%w: driver not detected after installer exited", ErrInstallCancelled)
	}
	return nil
}
