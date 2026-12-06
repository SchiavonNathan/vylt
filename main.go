//go:build windows

package main

import (
	"flag"
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/hid"
	"vylt/internal/i18n"
	"vylt/internal/installer"
	"vylt/internal/ui"
)

var (
	modKernel32      = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW = modKernel32.NewProc("CreateMutexW")
)

const errorAlreadyExists = 183

func acquireSingleInstance() (syscall.Handle, bool) {
	name, _ := syscall.UTF16PtrFromString(`Local\VyltSingleInstance`)
	h, _, err := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return 0, true
	}
	if errno, ok := err.(syscall.Errno); ok && errno == errorAlreadyExists {
		syscall.CloseHandle(syscall.Handle(h))
		return 0, false
	}
	return syscall.Handle(h), true
}

func main() {
	scanMode := flag.Bool("scan", false, "Executa uma leitura única no terminal e encerra")
	diagMode := flag.Bool("diag", false, "Lista todos os endpoints HID USB detectados")
	installMode := flag.Bool("install", false, "Instala o Vylt em %LocalAppData%\\Vylt com atalho no Menu Iniciar")
	uninstallMode := flag.Bool("uninstall", false, "Remove o Vylt, atalho do Menu Iniciar e registro do sistema")
	quietMode := flag.Bool("quiet", false, "Executa --install/--uninstall sem exibir janelas de confirmação")
	flag.Parse()

	cfg := config.Load()
	i18n.Apply(cfg.Get().Language)

	if *installMode {
		if err := installer.Install(*quietMode); err != nil {
			if !*quietMode {
				installer.ShowError(i18n.T().InstErrInstallTitle, err.Error())
			}
			fmt.Fprintf(os.Stderr, "Install error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if *uninstallMode {
		if err := installer.Uninstall(*quietMode); err != nil {
			if !*quietMode {
				installer.ShowError(i18n.T().InstErrUninstTitle, err.Error())
			}
			fmt.Fprintf(os.Stderr, "Uninstall error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if *diagMode {
		devs, err := hid.Enumerate()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Erro ao enumerar HID: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Total de endpoints HID: %d\n\n", len(devs))
		for _, d := range devs {
			fmt.Printf("VID=%04X PID=%04X UP=0x%04X U=0x%04X In=%-4d Out=%-4d Feat=%-4d Mfg=[%s] Prod=[%s]\n",
				d.VendorID, d.ProductID, d.UsagePage, d.Usage,
				d.InputReportLen, d.OutputReportLen, d.FeatureReportLen,
				d.Manufacturer, d.Product)
		}
		return
	}

	if *scanMode {
		mgr := battery.NewManager(cfg)
		devices := mgr.Refresh()
		fmt.Printf("Dispositivos sem fio encontrados (%d):\n", len(devices))
		for _, d := range devices {
			lvl := "—"
			if d.EffectiveLevel() >= 0 {
				lvl = fmt.Sprintf("%d%%", d.EffectiveLevel())
			}
			fmt.Printf("  - %-32s | %-10s | %-15s | %4s | %s [%s]\n",
				d.Name, d.Type, d.Connection, lvl, d.StatusLabel(), d.Protocol)
		}
		return
	}

	mutex, ok := acquireSingleInstance()
	if !ok {
		return
	}
	if mutex != 0 {
		defer syscall.CloseHandle(mutex)
	}

	mgr := battery.NewManager(cfg)
	if err := ui.Run(mgr, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Erro ao iniciar interface: %v\n", err)
		os.Exit(1)
	}
}
