//go:build windows

package installer

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/appenv"
	"vylt/internal/autostart"
	"vylt/internal/i18n"
	"vylt/internal/updater"
)

var (
	modAdvapi32          = syscall.NewLazyDLL("advapi32.dll")
	modUser32            = syscall.NewLazyDLL("user32.dll")
	procRegCreateKeyExW  = modAdvapi32.NewProc("RegCreateKeyExW")
	procRegSetValueExW   = modAdvapi32.NewProc("RegSetValueExW")
	procRegDeleteKeyW    = modAdvapi32.NewProc("RegDeleteKeyW")
	procRegCloseKey      = modAdvapi32.NewProc("RegCloseKey")
	procMessageBoxW      = modUser32.NewProc("MessageBoxW")
)

const (
	hkeyCurrentUser = uintptr(0x80000001)
	keyWrite        = 0x20006
	regSZ           = 1
	regDWORD        = 4

	uninstallKeyPath = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Vylt`

	mbOK              = 0x00000000
	mbYesNo           = 0x00000004
	mbIconError       = 0x00000010
	mbIconQuestion    = 0x00000020
	mbIconInformation = 0x00000040
	idYes             = 6
)

// InstallDir returns %LocalAppData%\Vylt.
func InstallDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	return filepath.Join(base, "Vylt")
}

// TargetExePath returns %LocalAppData%\Vylt\Vylt.exe.
func TargetExePath() string {
	return filepath.Join(InstallDir(), "Vylt.exe")
}

// StartMenuShortcutPath returns %AppData%\Microsoft\Windows\Start Menu\Programs\Vylt.lnk.
func StartMenuShortcutPath() string {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		appData, _ = os.UserConfigDir()
	}
	return filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "Vylt.lnk")
}

// IsInstalled returns true if %LocalAppData%\Vylt\Vylt.exe exists.
func IsInstalled() bool {
	_, err := os.Stat(TargetExePath())
	return err == nil
}

// IsRunningFromInstallDir returns true if the current executable is running from %LocalAppData%\Vylt.
func IsRunningFromInstallDir() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return strings.EqualFold(filepath.Clean(exe), filepath.Clean(TargetExePath()))
}

// Install copies Vylt.exe into %LocalAppData%\Vylt, creates the Start Menu shortcut,
// registers Vylt in Windows Installed Apps (Add/Remove Programs), and configures autostart.
func Install(quiet bool) error {
	if appenv.IsStoreManaged() {
		return errors.New(i18n.T().InstStoreManagedErr)
	}
	srcExe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to resolve executable: %w", err)
	}
	srcExe = filepath.Clean(srcExe)
	dstDir := InstallDir()
	dstExe := TargetExePath()

	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return fmt.Errorf("failed to create %s: %w", dstDir, err)
	}

	if !strings.EqualFold(srcExe, dstExe) {
		// Stop any existing running instance of Vylt.exe before replacing the binary
		stopOtherVyltProcesses()
		if err := copyFileAtomic(srcExe, dstExe); err != nil {
			return fmt.Errorf("failed to copy Vylt.exe to %s: %w", dstExe, err)
		}
	}

	// Create Start Menu shortcut (.lnk)
	if err := createStartMenuShortcut(dstExe, dstDir, StartMenuShortcutPath()); err != nil {
		return fmt.Errorf("failed to create Start Menu shortcut: %w", err)
	}

	// Register in Windows "Aplicativos Instalados" (HKCU Uninstall)
	var sizeKB uint32 = 2500
	if st, err := os.Stat(dstExe); err == nil {
		sizeKB = uint32((st.Size() + 1023) / 1024)
	}
	if err := writeUninstallRegistry(dstDir, dstExe, sizeKB); err != nil {
		return fmt.Errorf("failed to register uninstall entry: %w", err)
	}

	// Point Windows autostart directly to the installed path
	_ = autostart.SetEnabledForPath(dstExe, true)

	if !quiet {
		tr := i18n.T()
		showMessageBox(
			tr.InstInstalledTitle,
			fmt.Sprintf(tr.InstInstalledBody, dstExe),
			mbOK|mbIconInformation,
		)
	}
	return nil
}

// Uninstall removes the Start Menu shortcut, autostart entry, Uninstall registry key,
// and deletes %LocalAppData%\Vylt cleanly.
func Uninstall(quiet bool) error {
	if appenv.IsStoreManaged() {
		return errors.New(i18n.T().InstStoreManagedErr)
	}
	tr := i18n.T()
	if !quiet {
		ans := showMessageBox(
			tr.InstUninstallTitle,
			tr.InstUninstallConfirm,
			mbYesNo|mbIconQuestion,
		)
		if ans != idYes {
			return nil
		}
	}

	// Disable autostart & remove registry entry
	_ = autostart.SetEnabledForPath(TargetExePath(), false)
	deleteUninstallRegistry()
	_ = os.Remove(StartMenuShortcutPath())

	stopOtherVyltProcesses()

	dstDir := InstallDir()
	if IsRunningFromInstallDir() {
		// Schedule clean self-removal right after this process exits
		scheduleDirRemoval(dstDir)
	} else {
		_ = os.RemoveAll(dstDir)
	}

	if !quiet {
		showMessageBox(
			tr.InstUninstalledTitle,
			tr.InstUninstalledBody,
			mbOK|mbIconInformation,
		)
	}
	return nil
}

func copyFileAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp := dst + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}

	// Retry rename briefly in case a previous process handle is still releasing
	var lastErr error
	for i := 0; i < 6; i++ {
		_ = os.Remove(dst)
		if err := os.Rename(tmp, dst); err == nil {
			return nil
		} else {
			lastErr = err
			time.Sleep(250 * time.Millisecond)
		}
	}
	_ = os.Remove(tmp)
	return lastErr
}

func stopOtherVyltProcesses() {
	myPID := os.Getpid()
	script := fmt.Sprintf(`Get-Process -Name Vylt -ErrorAction SilentlyContinue | Where-Object { $_.Id -ne %d } | Stop-Process -Force -ErrorAction SilentlyContinue`, myPID)
	cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Run()
	time.Sleep(200 * time.Millisecond)
}

func createStartMenuShortcut(targetExe, workDir, lnkPath string) error {
	_ = os.MkdirAll(filepath.Dir(lnkPath), 0o755)
	esc := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
	script := fmt.Sprintf(`$ws = New-Object -ComObject WScript.Shell; $s = $ws.CreateShortcut('%s'); $s.TargetPath = '%s'; $s.WorkingDirectory = '%s'; $s.IconLocation = '%s,0'; $s.Description = '%s'; $s.Save()`,
		esc(lnkPath), esc(targetExe), esc(workDir), esc(targetExe), esc(i18n.T().ShortcutDesc))
	cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func scheduleDirRemoval(dir string) {
	// Spawns a hidden cmd that waits ~2s for our process to exit, then removes %LocalAppData%\Vylt
	cmd := exec.Command("cmd", "/C", fmt.Sprintf(`ping 127.0.0.1 -n 3 >nul & rmdir /S /Q "%s"`, dir))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Start()
}

func writeUninstallRegistry(installDir, exePath string, sizeKB uint32) error {
	subKey, _ := syscall.UTF16PtrFromString(uninstallKeyPath)
	var hKey uintptr
	var disp uint32
	r, _, _ := procRegCreateKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(subKey)),
		0, 0, 0,
		keyWrite,
		0,
		uintptr(unsafe.Pointer(&hKey)),
		uintptr(unsafe.Pointer(&disp)),
	)
	if r != 0 {
		return syscall.Errno(r)
	}
	defer procRegCloseKey.Call(hKey)

	setSZ := func(name, val string) {
		nPtr, _ := syscall.UTF16PtrFromString(name)
		data, _ := syscall.UTF16FromString(val)
		procRegSetValueExW.Call(hKey, uintptr(unsafe.Pointer(nPtr)), 0, regSZ, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
	}
	setDWORD := func(name string, val uint32) {
		nPtr, _ := syscall.UTF16PtrFromString(name)
		procRegSetValueExW.Call(hKey, uintptr(unsafe.Pointer(nPtr)), 0, regDWORD, uintptr(unsafe.Pointer(&val)), 4)
	}

	setSZ("DisplayName", "Vylt")
	setSZ("DisplayVersion", updater.CurrentVersion)
	setSZ("Publisher", "Nathan Schiavon")
	setSZ("DisplayIcon", exePath+",0")
	setSZ("InstallLocation", installDir)
	setSZ("UninstallString", fmt.Sprintf(`"%s" --uninstall`, exePath))
	setSZ("QuietUninstallString", fmt.Sprintf(`"%s" --uninstall --quiet`, exePath))
	setDWORD("NoModify", 1)
	setDWORD("NoRepair", 1)
	setDWORD("EstimatedSize", sizeKB)
	return nil
}

func deleteUninstallRegistry() {
	subKey, _ := syscall.UTF16PtrFromString(uninstallKeyPath)
	procRegDeleteKeyW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)))
}

func ShowError(title, msg string) {
	showMessageBox(title, msg, mbOK|mbIconError)
}

func showMessageBox(title, text string, flags uint32) uintptr {
	tPtr, _ := syscall.UTF16PtrFromString(title)
	mPtr, _ := syscall.UTF16PtrFromString(text)
	ret, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(mPtr)), uintptr(unsafe.Pointer(tPtr)), uintptr(flags))
	return ret
}
