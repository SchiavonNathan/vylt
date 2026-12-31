//go:build windows

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/github"
	"vylt/internal/hid"
	"vylt/internal/hwmon"
	"vylt/internal/i18n"
	"vylt/internal/installer"
	"vylt/internal/study"
	"vylt/internal/ui"
	"vylt/internal/updater"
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
	hwMode := flag.Bool("hw", false, "Imprime telemetria de hardware (CPU, RAM, GPU, VRAM, SSD) e encerra")
	studyMode := flag.Bool("study", false, "Imprime status do Pomodoro / Estudos e encerra")
	githubMode := flag.Bool("github", false, "Imprime resumo de atividade no GitHub (commits/heatmap) e encerra")
	githubUser := flag.String("github-user", "", "Configura o @usuario do GitHub em config.json e encerra")
	githubToken := flag.String("github-token", "", "Configura e criptografa (DPAPI) o PAT do GitHub em config.json e encerra")
	jsonMode := flag.Bool("json", false, "Imprime o status dos dispositivos em JSON e encerra")
	textMode := flag.Bool("text", false, "Imprime resumo em uma linha (para barras externas) e encerra")
	demoMode := flag.Bool("demo", false, "Executa com dispositivos de exemplo (testes e screenshots)")
	quitMode := flag.Bool("quit", false, "Encerra uma instância em execução do Vylt")
	diagMode := flag.Bool("diag", false, "Lista endpoints HID USB, falhas de abertura e dispositivos Bluetooth")
	diagMDMode := flag.Bool("diag-md", false, "Imprime relatório de diagnóstico sanitizado em Markdown (para GitHub Issues)")
	installMode := flag.Bool("install", false, "Instala o Vylt em %LocalAppData%\\Vylt com atalho no Menu Iniciar")
	uninstallMode := flag.Bool("uninstall", false, "Remove o Vylt, atalho do Menu Iniciar e registro do sistema")
	quietMode := flag.Bool("quiet", false, "Executa --install/--uninstall sem exibir janelas de confirmação")
	flag.Parse()

	if *quitMode {
		ui.SendQuitToRunningInstance()
		return
	}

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

	if *diagMDMode {
		mgr := battery.NewManager(cfg)
		if *demoMode {
			mgr.SetDemoMode(true)
		}
		mgr.Refresh()
		fmt.Print(mgr.BuildGitHubIssueMarkdown(updater.CurrentVersion, string(i18n.Current())))
		return
	}

	if *diagMode {
		devs, failed, err := hid.EnumerateWithDiagnostics()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Erro ao enumerar HID: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Total de endpoints HID acessíveis: %d (falhas de abertura: %d)\n\n", len(devs), len(failed))
		for _, d := range devs {
			fmt.Printf("VID=%04X PID=%04X UP=0x%04X U=0x%04X In=%-4d Out=%-4d Feat=%-4d Mfg=[%s] Prod=[%s]\n",
				d.VendorID, d.ProductID, d.UsagePage, d.Usage,
				d.InputReportLen, d.OutputReportLen, d.FeatureReportLen,
				d.Manufacturer, d.Product)
		}
		if len(failed) > 0 {
			fmt.Printf("\nInterfaces HID que falharam na inspeção (%d):\n", len(failed))
			for _, p := range failed {
				fmt.Printf("  - %s\n", p)
			}
		}
		btLines := battery.DiagnoseBluetooth()
		fmt.Printf("\nDispositivos Bluetooth PnP / BLE GATT (%d):\n", len(btLines))
		for _, line := range btLines {
			fmt.Printf("  %s\n", line)
		}
		return
	}

	if *hwMode {
		hm := hwmon.NewManager()
		if *demoMode {
			hm.SetDemoMode(true)
		}
		sn := hm.SampleOnce()
		if *jsonMode {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(sn)
			return
		}
		fmt.Println(hwmon.FormatOneLine(sn))
		return
	}

	if *githubUser != "" || *githubToken != "" {
		if *githubUser != "" {
			user := strings.TrimPrefix(strings.TrimSpace(*githubUser), "@")
			if err := cfg.SetGitHubUsername(user); err != nil {
				fmt.Fprintf(os.Stderr, "Erro ao salvar usuario do GitHub: %v\n", err)
				os.Exit(1)
			}
		}
		if *githubToken != "" {
			enc, err := github.ProtectToken(strings.TrimSpace(*githubToken))
			if err != nil {
				fmt.Fprintf(os.Stderr, "Erro ao criptografar token do GitHub: %v\n", err)
				os.Exit(1)
			}
			if err := cfg.SetGitHubTokenEnc(enc); err != nil {
				fmt.Fprintf(os.Stderr, "Erro ao salvar token do GitHub: %v\n", err)
				os.Exit(1)
			}
		}
		if err := cfg.SetGitHubEnabled(true); err != nil {
			fmt.Fprintf(os.Stderr, "Erro ao ativar GitHub: %v\n", err)
			os.Exit(1)
		}
		c := cfg.Get()
		fmt.Printf("GitHub configurado: @%s (token=%v)\n", c.GitHubUsername, c.GitHubTokenEnc != "")
		return
	}

	if *githubMode {
		gm := github.NewManager()
		if *demoMode {
			gm.SetDemoMode(true)
			sn := gm.Snapshot()
			if *jsonMode {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				_ = enc.Encode(sn)
				return
			}
			fmt.Println(github.FormatOneLine(sn))
			return
		}
		c := cfg.Get()
		token, _ := github.UnprotectToken(c.GitHubTokenEnc)
		gm.ApplyConfig(c.GitHubEnabled, c.GitHubUsername, token, c.GitHubPollMin)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		sn := gm.RefreshSync(ctx)
		cancel()
		if *jsonMode {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(sn)
			return
		}
		fmt.Println(github.FormatOneLine(sn))
		return
	}

	if *studyMode {
		sm := study.NewManager(cfg.Dir())
		c := cfg.Get()
		sm.ApplySettings(study.Settings{
			Preset:         c.StudyPreset,
			FocusMin:       c.StudyFocusMin,
			ShortBreakMin:  c.StudyShortBreakMin,
			LongBreakMin:   c.StudyLongBreakMin,
			Cycles:         c.StudyCycles,
			DailyGoal:      c.StudyDailyGoal,
			AutoStartNext:  c.StudyAutoStart,
			SoundEnabled:   c.StudySound,
			DNDEnabled:     c.StudyDND,
			MuteMicOnFocus: c.StudyMuteMic,
		})
		if *demoMode {
			sm.SetDemoMode(true)
		}
		sn := sm.Snapshot()
		if *jsonMode {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(sn)
			return
		}
		fmt.Println(study.FormatOneLine(sn))
		return
	}

	if *jsonMode || *textMode || *scanMode {
		mgr := battery.NewManager(cfg)
		if *demoMode {
			mgr.SetDemoMode(true)
		}
		devices := mgr.Refresh()
		if *jsonMode {
			c := cfg.Get()
			snap := battery.BuildStatusSnapshot(devices, "cli", c.LowBatteryPercent, c.PollIntervalSec, time.Now())
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(snap)
			return
		}
		if *textMode {
			fmt.Println(battery.FormatOneLineText(devices))
			return
		}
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

	if !*demoMode {
		mutex, ok := acquireSingleInstance()
		if !ok {
			ui.SendShowToRunningInstance()
			return
		}
		if mutex != 0 {
			defer syscall.CloseHandle(mutex)
		}
	}

	mgr := battery.NewManager(cfg)
	if *demoMode {
		mgr.SetDemoMode(true)
	}
	if err := ui.Run(mgr, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Erro ao iniciar interface: %v\n", err)
		os.Exit(1)
	}
}
