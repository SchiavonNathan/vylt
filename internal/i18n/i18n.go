package i18n

import (
	"fmt"
	"strings"
	"sync"
)

type Lang string

const (
	LangPT Lang = "pt"
	LangEN Lang = "en"
)

type Strings struct {
	// Flyout main
	NoDevices   string
	Charging    string
	Full        string
	Standby     string
	InStandby   string
	Offline     string
	PoweredOff  string
	NoReading   string
	Bar         string
	Startup     string
	Config      string
	Quit        string
	ChargedNow  string
	ChargedMin  string // fmt %d
	ChargedHr   string // fmt %d
	ChargedDay  string // fmt %d
	InUse       string
	LastReading string

	// Device row menu
	ShowOnBar  string
	RenameDots string
	HideDevice string

	// Rename dialog
	RenameTitle string
	Save        string
	Cancel      string

	// Settings view
	SettingsTitle    string
	TaskbarBar       string
	UltraCompactMode string
	BarPosition      string
	Reset            string
	LowBattAlert     string
	AlertThreshold   string
	FullChargeAlert  string
	PollInterval     string
	HideOfflineAfter string
	LaptopBattery    string
	StartWithWindows string
	HiddenDevices    string
	None             string
	RestoreCount     string // fmt %d
	Installation     string
	InstallOnPC      string
	Update           string
	Uninstall        string
	Language         string
	LangAuto         string
	OpenJSON         string
	Back             string

	// Tray menu & tooltips & balloons
	TrayLoading      string
	TrayNoDevice     string
	MenuOpenPanel    string
	MenuRefreshNow   string
	MenuShowBar      string
	MenuCompactBar   string
	MenuResetBarPos  string
	MenuWinTrayCfg   string
	MenuLowAlertFmt  string // fmt %d
	MenuFullAlert    string
	MenuAutoHideFmt  string // fmt %d
	MenuAutoHideDef  string
	MenuSettings     string
	NotifLowTitle    string
	NotifLowBody     string // fmt %s, %d
	NotifFullTitle   string
	NotifFullBody    string // fmt %s

	// Installer dialogs
	InstInstalledTitle   string
	InstInstalledBody    string // fmt %s
	InstUninstallTitle   string
	InstUninstallConfirm string
	InstUninstalledTitle string
	InstUninstalledBody  string
	InstErrInstallTitle  string
	InstErrUninstTitle   string
	ShortcutDesc         string
}

var ptStrings = Strings{
	NoDevices:   "Nenhum dispositivo detectado",
	Charging:    "carregando",
	Full:        "completa",
	Standby:     "espera",
	InStandby:   "em espera",
	Offline:     "desconectado",
	PoweredOff:  "desligado",
	NoReading:   "sem leitura",
	Bar:         "Barra",
	Startup:     "Iniciar",
	Config:      "Config",
	Quit:        "Sair",
	ChargedNow:  "carga agora",
	ChargedMin:  "carga há %dm",
	ChargedHr:   "carga há %dh",
	ChargedDay:  "carga há %dd",
	InUse:       "Em uso",
	LastReading: "última leitura",

	ShowOnBar:  "Mostrar na Barra",
	RenameDots: "Renomear…",
	HideDevice: "Ocultar dispositivo",

	RenameTitle: "Vylt — Renomear",
	Save:        "Salvar",
	Cancel:      "Cancelar",

	SettingsTitle:    "Configurações",
	TaskbarBar:       "Barra na taskbar",
	UltraCompactMode: "Modo ultra-compacto",
	BarPosition:      "Posição da barra",
	Reset:            "Redefinir",
	LowBattAlert:     "Alerta de bateria baixa",
	AlertThreshold:   "Limite do alerta",
	FullChargeAlert:  "Avisar carga completa (100%)",
	PollInterval:     "Intervalo de leitura",
	HideOfflineAfter: "Ocultar offline após",
	LaptopBattery:    "Bateria do notebook",
	StartWithWindows: "Iniciar com o Windows",
	HiddenDevices:    "Dispositivos ocultos",
	None:             "Nenhum",
	RestoreCount:     "Restaurar (%d)",
	Installation:     "Instalação",
	InstallOnPC:      "Instalar no PC",
	Update:           "Atualizar",
	Uninstall:        "Desinstalar",
	Language:         "Idioma",
	LangAuto:         "Auto",
	OpenJSON:         "Abrir JSON",
	Back:             "Voltar",

	TrayLoading:     "Vylt — Carregando...",
	TrayNoDevice:    "Vylt — Nenhum dispositivo",
	MenuOpenPanel:   "Abrir Painel",
	MenuRefreshNow:  "Atualizar Agora",
	MenuShowBar:     "Mostrar Barra na Taskbar",
	MenuCompactBar:  "Barra Ultra-compacta (só menor %)",
	MenuResetBarPos: "Redefinir Posição da Barra",
	MenuWinTrayCfg:  "Config. da Bandeja do Windows...",
	MenuLowAlertFmt: "Alertar bateria baixa (<%d%%)",
	MenuFullAlert:   "Avisar carga completa (100%)",
	MenuAutoHideFmt: "Ocultar offline após %d min",
	MenuAutoHideDef: "Ocultar offline após 15 min",
	MenuSettings:    "Configurações…",
	NotifLowTitle:   "Vylt — Bateria Baixa",
	NotifLowBody:    "%s está com %d%% de bateria.",
	NotifFullTitle:  "Vylt — Carga Completa",
	NotifFullBody:   "%s atingiu 100%%. Pode desconectar o cabo.",

	InstInstalledTitle:   "Vylt — Instalado",
	InstInstalledBody:    "Vylt foi instalado com sucesso!\n\nLocal: %s\n• Atalho criado no Menu Iniciar\n• Registrado em Aplicativos Instalados\n• Inicialização automática com o Windows ativada",
	InstUninstallTitle:   "Desinstalar Vylt",
	InstUninstallConfirm: "Deseja desinstalar o Vylt?\n\nIsso removerá o executável em AppData, o atalho do Menu Iniciar e a inicialização automática com o Windows.",
	InstUninstalledTitle: "Vylt — Desinstalado",
	InstUninstalledBody:  "Vylt foi removido com sucesso do sistema.",
	InstErrInstallTitle:  "Vylt — Erro na instalação",
	InstErrUninstTitle:   "Vylt — Erro ao desinstalar",
	ShortcutDesc:         "Vylt - Monitor de Bateria Sem Fio",
}

var enStrings = Strings{
	NoDevices:   "No wireless devices detected",
	Charging:    "charging",
	Full:        "full",
	Standby:     "standby",
	InStandby:   "standby",
	Offline:     "disconnected",
	PoweredOff:  "powered off",
	NoReading:   "no telemetry",
	Bar:         "Bar",
	Startup:     "Startup",
	Config:      "Settings",
	Quit:        "Quit",
	ChargedNow:  "charged now",
	ChargedMin:  "charged %dm ago",
	ChargedHr:   "charged %dh ago",
	ChargedDay:  "charged %dd ago",
	InUse:       "Active",
	LastReading: "last reading",

	ShowOnBar:  "Show on Taskbar",
	RenameDots: "Rename…",
	HideDevice: "Hide device",

	RenameTitle: "Vylt — Rename",
	Save:        "Save",
	Cancel:      "Cancel",

	SettingsTitle:    "Settings",
	TaskbarBar:       "Taskbar bar",
	UltraCompactMode: "Ultra-compact mode",
	BarPosition:      "Bar position",
	Reset:            "Reset",
	LowBattAlert:     "Low battery alert",
	AlertThreshold:   "Alert threshold",
	FullChargeAlert:  "Full charge alert (100%)",
	PollInterval:     "Poll interval",
	HideOfflineAfter: "Hide offline after",
	LaptopBattery:    "Laptop battery",
	StartWithWindows: "Start with Windows",
	HiddenDevices:    "Hidden devices",
	None:             "None",
	RestoreCount:     "Restore (%d)",
	Installation:     "Installation",
	InstallOnPC:      "Install on PC",
	Update:           "Update",
	Uninstall:        "Uninstall",
	Language:         "Language",
	LangAuto:         "Auto",
	OpenJSON:         "Open JSON",
	Back:             "Back",

	TrayLoading:     "Vylt — Loading...",
	TrayNoDevice:    "Vylt — No devices",
	MenuOpenPanel:   "Open Panel",
	MenuRefreshNow:  "Refresh Now",
	MenuShowBar:     "Show Taskbar Bar",
	MenuCompactBar:  "Ultra-compact Bar (lowest %)",
	MenuResetBarPos: "Reset Bar Position",
	MenuWinTrayCfg:  "Windows Taskbar Settings...",
	MenuLowAlertFmt: "Low battery alert (<%d%%)",
	MenuFullAlert:   "Full charge alert (100%)",
	MenuAutoHideFmt: "Hide offline after %d min",
	MenuAutoHideDef: "Hide offline after 15 min",
	MenuSettings:    "Settings…",
	NotifLowTitle:   "Vylt — Low Battery",
	NotifLowBody:    "%s is at %d%% battery.",
	NotifFullTitle:  "Vylt — Charge Complete",
	NotifFullBody:   "%s reached 100%%. You can unplug the cable.",

	InstInstalledTitle:   "Vylt — Installed",
	InstInstalledBody:    "Vylt has been installed successfully!\n\nLocation: %s\n• Start Menu shortcut created\n• Registered in Windows Installed Apps\n• Start with Windows enabled",
	InstUninstallTitle:   "Uninstall Vylt",
	InstUninstallConfirm: "Do you want to uninstall Vylt?\n\nThis will remove the executable in AppData, the Start Menu shortcut, and auto-start with Windows.",
	InstUninstalledTitle: "Vylt — Uninstalled",
	InstUninstalledBody:  "Vylt has been successfully removed from your system.",
	InstErrInstallTitle:  "Vylt — Install Error",
	InstErrUninstTitle:   "Vylt — Uninstall Error",
	ShortcutDesc:         "Vylt - Wireless Battery Monitor",
}

var (
	mu      sync.RWMutex
	curLang = detectSystemLang()
)

// Apply sets the active language from a config preference ("auto", "pt", "en").
func Apply(pref string) Lang {
	mu.Lock()
	defer mu.Unlock()
	switch strings.ToLower(strings.TrimSpace(pref)) {
	case "pt", "pt-br", "pt_br":
		curLang = LangPT
	case "en", "en-us", "en_us":
		curLang = LangEN
	default:
		curLang = detectSystemLang()
	}
	return curLang
}

// Current returns the active resolved language (LangPT or LangEN).
func Current() Lang {
	mu.RLock()
	defer mu.RUnlock()
	return curLang
}

// T returns the active localized string bundle.
func T() Strings {
	if Current() == LangPT {
		return ptStrings
	}
	return enStrings
}

// LangDisplay returns a compact label for the Settings language cycler ("Auto (PT)", "PT-BR", "EN").
func LangDisplay(pref string) string {
	switch strings.ToLower(strings.TrimSpace(pref)) {
	case "pt", "pt-br":
		return "PT-BR"
	case "en", "en-us":
		return "EN"
	default:
		if detectSystemLang() == LangPT {
			return fmt.Sprintf("%s (PT)", T().LangAuto)
		}
		return fmt.Sprintf("%s (EN)", T().LangAuto)
	}
}
