//go:build windows

package updater

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"vylt/internal/appenv"
)

var (
	modShell32        = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW = modShell32.NewProc("ShellExecuteW")
)

// CanApplyInApp returns true if the release contains a downloadable binary or MSI asset
// paired with a SHA-256 checksum asset and Vylt is not running inside a Microsoft Store / MSIX package.
func (r *ReleaseInfo) CanApplyInApp() bool {
	if appenv.IsStoreManaged() {
		return false
	}
	if r == nil {
		return false
	}
	hasVerifiedExe := r.ExeURL != "" && r.ChecksumURL != ""
	hasVerifiedMSI := r.MSIURL != "" && r.MSIChecksumURL != ""
	return hasVerifiedExe || hasVerifiedMSI
}

func writeTempStagedFile(name string, data []byte, perm os.FileMode) (tmpDir, dst string, err error) {
	dir, err := os.MkdirTemp("", "vylt-update-*")
	if err != nil {
		return "", "", err
	}
	dst = filepath.Join(dir, name)
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", "", err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.RemoveAll(dir)
		return "", "", err
	}
	if err := f.Close(); err != nil {
		_ = os.RemoveAll(dir)
		return "", "", err
	}
	return dir, dst, nil
}

// StageAndLaunchUpdate downloads and verifies the release asset, then spawns a detached hidden
// helper to replace the running executable (or run the MSI silently) and relaunch Vylt once
// the current process exits.
func StageAndLaunchUpdate(ctx context.Context, rel *ReleaseInfo, onProgress func(pct int)) error {
	if appenv.IsStoreManaged() {
		return ErrStoreManaged
	}
	if rel == nil {
		return errors.New("nil release")
	}

	curExe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve executable: %w", err)
	}
	curExe = filepath.Clean(curExe)
	pid := os.Getpid()

	// Prefer direct Vylt.exe binary swap (works for both installed and portable copies)
	if rel.ExeURL != "" && rel.ChecksumURL != "" {
		data, err := DownloadVerified(ctx, rel.ExeURL, rel.ChecksumURL, onProgress)
		if err != nil {
			return err
		}
		staged := curExe + ".update"
		cleanupDir := ""
		elevate := false
		if err := os.WriteFile(staged, data, 0o755); err != nil {
			// Target directory is likely read-only (e.g., Program Files): stage into an isolated
			// temp folder and request UAC elevation for the swap helper.
			cleanupDir, staged, err = writeTempStagedFile("Vylt.exe.update", data, 0o700)
			if err != nil {
				return fmt.Errorf("%w: stage update binary: %v", ErrWriteFailed, err)
			}
			elevate = true
		}
		if err := spawnExeSwapHelper(pid, staged, curExe, cleanupDir, elevate); err != nil {
			if cleanupDir != "" {
				_ = os.RemoveAll(cleanupDir)
			} else {
				_ = os.Remove(staged)
			}
			return err
		}
		return nil
	}

	if rel.MSIURL != "" && rel.MSIChecksumURL != "" {
		data, err := DownloadVerified(ctx, rel.MSIURL, rel.MSIChecksumURL, onProgress)
		if err != nil {
			return err
		}
		cleanupDir, msiPath, err := writeTempStagedFile("Vylt-Setup-update.msi", data, 0o600)
		if err != nil {
			return fmt.Errorf("%w: stage update msi: %v", ErrWriteFailed, err)
		}
		if err := spawnMSIHelper(pid, msiPath, cleanupDir, curExe); err != nil {
			_ = os.RemoveAll(cleanupDir)
			return err
		}
		return nil
	}

	if rel.ExeURL != "" || rel.MSIURL != "" {
		return fmt.Errorf("%w: release missing sha256 checksum asset", ErrChecksumMismatch)
	}

	return errors.New("no downloadable update asset found")
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func encodePSCommand(script string) string {
	u16 := utf16.Encode([]rune(script))
	buf := make([]byte, len(u16)*2)
	for i, v := range u16 {
		binary.LittleEndian.PutUint16(buf[i*2:], v)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

func buildExeSwapScript(pid int, stagedExe, targetExe string, relaunch bool, cleanupDir string) string {
	bakExe := targetExe + ".bak"
	waitBlock := ""
	if pid > 0 {
		waitBlock = fmt.Sprintf(
			`$pidToWait = %d; `+
				`for ($i = 0; $i -lt 40; $i++) { if (-not (Get-Process -Id $pidToWait -ErrorAction SilentlyContinue)) { break }; Start-Sleep -Milliseconds 250 }; `,
			pid,
		)
	}
	cleanupBlock := ""
	if strings.TrimSpace(cleanupDir) != "" {
		cleanupBlock = fmt.Sprintf(`; Remove-Item -LiteralPath %s -Recurse -Force -ErrorAction SilentlyContinue`, psQuote(cleanupDir))
	}
	relaunchBlock := ""
	if relaunch {
		relaunchBlock = `; if (Test-Path -LiteralPath $dst) { Start-Process -FilePath $dst }`
	}
	return fmt.Sprintf(
		`%s$src = %s; $dst = %s; $bak = %s; $swapped = $false; `+
			`for ($attempt = 0; $attempt -lt 6 -and -not $swapped; $attempt++) { `+
			`try { `+
			`if (Test-Path -LiteralPath $bak) { Remove-Item -LiteralPath $bak -Force -ErrorAction SilentlyContinue }; `+
			`if (Test-Path -LiteralPath $dst) { Move-Item -LiteralPath $dst -Destination $bak -Force }; `+
			`Copy-Item -LiteralPath $src -Destination $dst -Force; `+
			`Remove-Item -LiteralPath $src -Force; `+
			`Remove-Item -LiteralPath $bak -Force -ErrorAction SilentlyContinue; `+
			`$swapped = $true; `+
			`} catch { `+
			`if (-not (Test-Path -LiteralPath $dst) -and (Test-Path -LiteralPath $bak)) { Move-Item -LiteralPath $bak -Destination $dst -Force -ErrorAction SilentlyContinue }; `+
			`Start-Sleep -Milliseconds 300; `+
			`} }%s%s`,
		waitBlock, psQuote(stagedExe), psQuote(targetExe), psQuote(bakExe), cleanupBlock, relaunchBlock,
	)
}

func spawnExeSwapHelper(pid int, stagedExe, targetExe, cleanupDir string, elevate bool) error {
	script := buildExeSwapScript(pid, stagedExe, targetExe, true, cleanupDir)
	if elevate {
		verb, _ := syscall.UTF16PtrFromString("runas")
		file, _ := syscall.UTF16PtrFromString("powershell.exe")
		params, _ := syscall.UTF16PtrFromString("-NoProfile -WindowStyle Hidden -EncodedCommand " + encodePSCommand(script))
		ret, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(params)), 0, 0)
		if ret <= 32 {
			return fmt.Errorf("%w: elevated swap helper failed (code %d)", ErrWriteFailed, ret)
		}
		return nil
	}
	cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-EncodedCommand", encodePSCommand(script))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func buildMSIHelperScript(pid int, msiPath, cleanupDir, relaunchExe string) string {
	cleanupBlock := `Remove-Item -LiteralPath $msi -Force -ErrorAction SilentlyContinue; `
	if strings.TrimSpace(cleanupDir) != "" {
		cleanupBlock = fmt.Sprintf(`Remove-Item -LiteralPath %s -Recurse -Force -ErrorAction SilentlyContinue; `, psQuote(cleanupDir))
	}
	return fmt.Sprintf(
		`$pidToWait = %d; `+
			`for ($i = 0; $i -lt 40; $i++) { if (-not (Get-Process -Id $pidToWait -ErrorAction SilentlyContinue)) { break }; Start-Sleep -Milliseconds 250 }; `+
			`$msi = %s; $exe = %s; `+
			`Start-Process -FilePath 'msiexec.exe' -ArgumentList @('/i', $msi, '/qn', '/norestart') -Wait -WindowStyle Hidden; `+
			`%s`+
			`if (Test-Path -LiteralPath $exe) { Start-Process -FilePath $exe }`,
		pid, psQuote(msiPath), psQuote(relaunchExe), cleanupBlock,
	)
}

func spawnMSIHelper(pid int, msiPath, cleanupDir, relaunchExe string) error {
	script := buildMSIHelperScript(pid, msiPath, cleanupDir, relaunchExe)
	cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-EncodedCommand", encodePSCommand(script))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}
