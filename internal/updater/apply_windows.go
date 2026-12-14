//go:build windows

package updater

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"vylt/internal/appenv"
)

// CanApplyInApp returns true if the release contains a downloadable binary or MSI asset
// and Vylt is not running inside a Microsoft Store / MSIX package.
func (r *ReleaseInfo) CanApplyInApp() bool {
	if appenv.IsStoreManaged() {
		return false
	}
	return r != nil && (r.ExeURL != "" || r.MSIURL != "")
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
	if rel.ExeURL != "" {
		data, err := DownloadVerified(ctx, rel.ExeURL, rel.ChecksumURL, onProgress)
		if err != nil {
			return err
		}
		staged := curExe + ".update"
		if err := os.WriteFile(staged, data, 0o755); err != nil {
			// Fallback to temp directory if exe dir is read-only
			staged = filepath.Join(os.TempDir(), "Vylt.exe.update")
			if err2 := os.WriteFile(staged, data, 0o755); err2 != nil {
				return fmt.Errorf("%w: stage update binary: %v", ErrWriteFailed, err2)
			}
		}
		return spawnExeSwapHelper(pid, staged, curExe)
	}

	if rel.MSIURL != "" {
		data, err := DownloadVerified(ctx, rel.MSIURL, rel.MSIChecksumURL, onProgress)
		if err != nil {
			return err
		}
		msiPath := filepath.Join(os.TempDir(), "Vylt-Setup-update.msi")
		if err := os.WriteFile(msiPath, data, 0o644); err != nil {
			return fmt.Errorf("%w: stage update msi: %v", ErrWriteFailed, err)
		}
		return spawnMSIHelper(pid, msiPath, curExe)
	}

	return errors.New("no downloadable update asset found")
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func buildExeSwapScript(pid int, stagedExe, targetExe string, relaunch bool) string {
	bakExe := targetExe + ".bak"
	waitBlock := ""
	if pid > 0 {
		waitBlock = fmt.Sprintf(
			`$pidToWait = %d; `+
				`for ($i = 0; $i -lt 40; $i++) { if (-not (Get-Process -Id $pidToWait -ErrorAction SilentlyContinue)) { break }; Start-Sleep -Milliseconds 250 }; `,
			pid,
		)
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
			`Move-Item -LiteralPath $src -Destination $dst -Force; `+
			`Remove-Item -LiteralPath $bak -Force -ErrorAction SilentlyContinue; `+
			`$swapped = $true; `+
			`} catch { `+
			`if (-not (Test-Path -LiteralPath $dst) -and (Test-Path -LiteralPath $bak)) { Move-Item -LiteralPath $bak -Destination $dst -Force -ErrorAction SilentlyContinue }; `+
			`Start-Sleep -Milliseconds 300; `+
			`} }%s`,
		waitBlock, psQuote(stagedExe), psQuote(targetExe), psQuote(bakExe), relaunchBlock,
	)
}

func spawnExeSwapHelper(pid int, stagedExe, targetExe string) error {
	script := buildExeSwapScript(pid, stagedExe, targetExe, true)
	cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func spawnMSIHelper(pid int, msiPath, relaunchExe string) error {
	script := fmt.Sprintf(
		`$pidToWait = %d; `+
			`for ($i = 0; $i -lt 40; $i++) { if (-not (Get-Process -Id $pidToWait -ErrorAction SilentlyContinue)) { break }; Start-Sleep -Milliseconds 250 }; `+
			`$msi = %s; $exe = %s; `+
			`Start-Process -FilePath 'msiexec.exe' -ArgumentList @('/i', $msi, '/qn', '/norestart') -Wait -WindowStyle Hidden; `+
			`Remove-Item -LiteralPath $msi -Force -ErrorAction SilentlyContinue; `+
			`if (Test-Path -LiteralPath $exe) { Start-Process -FilePath $exe }`,
		pid, psQuote(msiPath), psQuote(relaunchExe),
	)
	cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}
