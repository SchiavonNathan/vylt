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
	InUse          string
	LastReading    string
	ActiveCountFmt string // fmt %d
	LowestBattery  string
	DetailsKicker  string
	FooterHint     string

	// Device row menu & detail drawer
	ShowOnBar        string
	MuteAlerts       string
	RenameDots       string
	HideDevice       string
	AlertMenu        string
	AlertDefault     string
	AlertMuted       string
	ChangeIcon       string
	IconAuto         string
	LinkWith         string
	UnlinkDevices    string
	LinkedBadge      string
	DetailBar        string
	DetailAlert      string
	DetailIcon       string
	DetailRename     string
	DetailLink       string
	DetailUnlink     string
	DetailHide       string
	DetailCollecting string
	DetailUpdatedNow string
	DetailUpdatedSec string // fmt %d
	DetailUpdatedMin string // fmt %d
	DetailUpdatedHr      string // fmt %d
	DetailDrainFmt       string // fmt %.1f
	DetailCurveTitle     string
	DetailConsumptionLbl string
	DetailLastChargeLbl  string
	DetailTelemetryLbl   string
	DetailProtocolLbl    string
	DetailActionsTitle   string

	// Device type labels
	TypeMouse    string
	TypeHeadset  string
	TypeEarbuds  string
	TypeKeyboard string
	TypeGamepad  string
	TypeSpeaker  string
	TypeStylus   string
	TypeLaptop   string
	TypeOther    string

	// Rename dialog
	RenameTitle string
	Save        string
	Cancel      string

	// Settings view
	SettingsTitle     string
	SecTaskbar        string
	SecNotifications  string
	SecSystem         string
	TaskbarBar        string
	UltraCompactMode  string
	TaskbarMonitor    string
	MonitorPrimary    string
	MonitorAll        string
	MonitorNumFmt     string // fmt %d
	BarPosition       string
	Reset             string
	LowBattAlert      string
	AlertThreshold    string
	FullChargeAlert   string
	GameModeSilence   string
	ThemeLabel        string
	ThemeAuto         string
	ThemeDark         string
	ThemeLight        string
	AutoUpdates       string
	Updates           string
	CheckUpdates      string
	CheckingUpdates   string
	UpToDate          string
	UpdateAvailFmt    string // fmt %s
	UpdateDownloadFmt string // fmt %d
	UpdateInstalling  string
	UpdateFailed      string
	PollInterval      string
	HideOfflineAfter  string
	LaptopBattery     string
	StartWithWindows  string
	HiddenDevices     string
	None              string
	RestoreCount      string // fmt %d
	Installation      string
	InstallOnPC       string
	Update            string
	Uninstall         string
	Language          string
	LangAuto          string
	OpenJSON          string
	Back              string

	// Toast action buttons
	ToastSnooze1h string
	ToastMute     string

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
	NotifCritTitle   string
	NotifCritBody    string // fmt %s, %d
	NotifEmergTitle  string
	NotifEmergBody   string // fmt %s, %d
	NotifFullTitle   string
	NotifFullBody    string // fmt %s
	DelayedReading   string
	SubLeft          string
	SubRight         string
	SubCase          string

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
	Charging:    "Carregando",
	Full:        "Carga completa",
	Standby:     "Em espera",
	InStandby:   "Em espera",
	Offline:     "Desconectado",
	PoweredOff:  "Desligado",
	NoReading:   "Sem leitura",
	Bar:         "Barra",
	Startup:     "Iniciar",
	Config:      "Configurações",
	Quit:        "Sair",
	ChargedNow:  "Carga agora",
	ChargedMin:  "Carga há %dm",
	ChargedHr:   "Carga há %dh",
	ChargedDay:  "Carga há %dd",
	InUse:          "Em uso",
	LastReading:    "Última leitura",
	ActiveCountFmt: "%d ativos",
	LowestBattery:  "MENOR BATERIA",
	DetailsKicker:  "DETALHES",
	FooterHint:     "Clique num card p/ ações",

	ShowOnBar:        "Mostrar na Barra",
	MuteAlerts:       "Silenciar alertas",
	RenameDots:       "Renomear…",
	HideDevice:       "Ocultar dispositivo",
	AlertMenu:        "Limite de alerta",
	AlertDefault:     "Padrão",
	AlertMuted:       "Silenciado",
	ChangeIcon:       "Alterar ícone",
	IconAuto:         "Automático",
	LinkWith:         "Vincular com…",
	UnlinkDevices:    "Desvincular dual-mode",
	LinkedBadge:      "Dual-mode",
	DetailBar:        "Barra",
	DetailAlert:      "Alerta",
	DetailIcon:       "Ícone",
	DetailRename:     "Nome",
	DetailLink:       "Vincular",
	DetailUnlink:     "Desvinc.",
	DetailHide:       "Ocultar",
	DetailCollecting: "Coletando curva de descarga…",
	DetailUpdatedNow: "Agora",
	DetailUpdatedSec: "Há %ds",
	DetailUpdatedMin: "Há %dm",
	DetailUpdatedHr:      "Há %dh",
	DetailDrainFmt:       "%.1f%%/h",
	DetailCurveTitle:     "Curva de descarga",
	DetailConsumptionLbl: "Consumo",
	DetailLastChargeLbl:  "Última carga",
	DetailTelemetryLbl:   "Voltagem / Leitura",
	DetailProtocolLbl:    "Protocolo",
	DetailActionsTitle:   "Ações rápidas",

	TypeMouse:    "Mouse",
	TypeHeadset:  "Headset",
	TypeEarbuds:  "Fones TWS",
	TypeKeyboard: "Teclado",
	TypeGamepad:  "Controle",
	TypeSpeaker:  "Caixa de som",
	TypeStylus:   "Caneta",
	TypeLaptop:   "Notebook",
	TypeOther:    "Outro",

	RenameTitle: "Vylt — Renomear",
	Save:        "Salvar",
	Cancel:      "Cancelar",

	SettingsTitle:     "Configurações",
	SecTaskbar:        "Barra de tarefas",
	SecNotifications:  "Notificações",
	SecSystem:         "Sistema",
	TaskbarBar:        "Barra na taskbar",
	UltraCompactMode:  "Modo ultra-compacto",
	TaskbarMonitor:    "Monitor da barra",
	MonitorPrimary:    "Principal",
	MonitorAll:        "Todos",
	MonitorNumFmt:     "Monitor %d",
	BarPosition:       "Posição da barra",
	Reset:             "Redefinir",
	LowBattAlert:      "Alerta de bateria baixa",
	AlertThreshold:    "Limite do alerta",
	FullChargeAlert:   "Avisar carga completa (100%)",
	GameModeSilence:   "Modo Jogo (silenciar em tela cheia)",
	ThemeLabel:        "Tema",
	ThemeAuto:         "Auto",
	ThemeDark:         "Escuro",
	ThemeLight:        "Claro",
	AutoUpdates:       "Verificar atualizações",
	Updates:           "Atualizações",
	CheckUpdates:      "Verificar",
	CheckingUpdates:   "Verificando…",
	UpToDate:          "Atualizado",
	UpdateAvailFmt:    "Instalar %s",
	UpdateDownloadFmt: "Baixando %d%%…",
	UpdateInstalling:  "Instalando…",
	UpdateFailed:      "Falhou · tentar",
	PollInterval:      "Intervalo de leitura",
	HideOfflineAfter:  "Ocultar offline após",
	LaptopBattery:     "Bateria do notebook",
	StartWithWindows:  "Iniciar com o Windows",
	HiddenDevices:     "Dispositivos ocultos",
	None:              "Nenhum",
	RestoreCount:      "Restaurar (%d)",
	Installation:      "Instalação",
	InstallOnPC:       "Instalar no PC",
	Update:            "Atualizar",
	Uninstall:         "Desinstalar",
	Language:          "Idioma",
	LangAuto:          "Auto",
	OpenJSON:          "Abrir JSON",
	Back:              "Voltar",

	ToastSnooze1h: "Adiar 1h",
	ToastMute:     "Silenciar",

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
	NotifCritTitle:  "Vylt — Bateria Crítica",
	NotifCritBody:   "%s está com apenas %d%%. Conecte o carregador.",
	NotifEmergTitle: "Vylt — Bateria Quase Esgotada",
	NotifEmergBody:  "%s está em %d%% e pode desligar a qualquer momento.",
	NotifFullTitle:  "Vylt — Carga Completa",
	NotifFullBody:   "%s atingiu 100%%. Pode desconectar o cabo.",
	DelayedReading:  "Leitura atrasada",
	SubLeft:         "E",
	SubRight:        "D",
	SubCase:         "Estojo",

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
	Charging:    "Charging",
	Full:        "Full charge",
	Standby:     "Standby",
	InStandby:   "Standby",
	Offline:     "Disconnected",
	PoweredOff:  "Powered off",
	NoReading:   "No telemetry",
	Bar:         "Bar",
	Startup:     "Startup",
	Config:      "Settings",
	Quit:        "Quit",
	ChargedNow:  "Charged now",
	ChargedMin:  "Charged %dm ago",
	ChargedHr:   "Charged %dh ago",
	ChargedDay:  "Charged %dd ago",
	InUse:          "Active",
	LastReading:    "Last reading",
	ActiveCountFmt: "%d active",
	LowestBattery:  "LOWEST BATTERY",
	DetailsKicker:  "DETAILS",
	FooterHint:     "Click a card for actions",

	ShowOnBar:        "Show on Taskbar",
	MuteAlerts:       "Mute alerts",
	RenameDots:       "Rename…",
	HideDevice:       "Hide device",
	AlertMenu:        "Alert threshold",
	AlertDefault:     "Default",
	AlertMuted:       "Muted",
	ChangeIcon:       "Change icon",
	IconAuto:         "Automatic",
	LinkWith:         "Link with…",
	UnlinkDevices:    "Unlink dual-mode",
	LinkedBadge:      "Dual-mode",
	DetailBar:        "Bar",
	DetailAlert:      "Alert",
	DetailIcon:       "Icon",
	DetailRename:     "Rename",
	DetailLink:       "Link",
	DetailUnlink:     "Unlink",
	DetailHide:       "Hide",
	DetailCollecting: "Collecting discharge curve…",
	DetailUpdatedNow: "Just now",
	DetailUpdatedSec: "%ds ago",
	DetailUpdatedMin: "%dm ago",
	DetailUpdatedHr:      "%dh ago",
	DetailDrainFmt:       "%.1f%%/h",
	DetailCurveTitle:     "Discharge curve",
	DetailConsumptionLbl: "Drain",
	DetailLastChargeLbl:  "Last charge",
	DetailTelemetryLbl:   "Voltage / Read",
	DetailProtocolLbl:    "Protocol",
	DetailActionsTitle:   "Quick actions",

	TypeMouse:    "Mouse",
	TypeHeadset:  "Headset",
	TypeEarbuds:  "TWS Earbuds",
	TypeKeyboard: "Keyboard",
	TypeGamepad:  "Controller",
	TypeSpeaker:  "Speaker",
	TypeStylus:   "Stylus",
	TypeLaptop:   "Laptop",
	TypeOther:    "Other",

	RenameTitle: "Vylt — Rename",
	Save:        "Save",
	Cancel:      "Cancel",

	SettingsTitle:     "Settings",
	SecTaskbar:        "Taskbar",
	SecNotifications:  "Notifications",
	SecSystem:         "System",
	TaskbarBar:        "Taskbar bar",
	UltraCompactMode:  "Ultra-compact mode",
	TaskbarMonitor:    "Taskbar monitor",
	MonitorPrimary:    "Primary",
	MonitorAll:        "All",
	MonitorNumFmt:     "Monitor %d",
	BarPosition:       "Bar position",
	Reset:             "Reset",
	LowBattAlert:      "Low battery alert",
	AlertThreshold:    "Alert threshold",
	FullChargeAlert:   "Full charge alert (100%)",
	GameModeSilence:   "Game Mode (silence in fullscreen)",
	ThemeLabel:        "Theme",
	ThemeAuto:         "Auto",
	ThemeDark:         "Dark",
	ThemeLight:        "Light",
	AutoUpdates:       "Check for updates",
	Updates:           "Updates",
	CheckUpdates:      "Check now",
	CheckingUpdates:   "Checking…",
	UpToDate:          "Up to date",
	UpdateAvailFmt:    "Install %s",
	UpdateDownloadFmt: "Downloading %d%%…",
	UpdateInstalling:  "Installing…",
	UpdateFailed:      "Failed · retry",
	PollInterval:      "Poll interval",
	HideOfflineAfter:  "Hide offline after",
	LaptopBattery:     "Laptop battery",
	StartWithWindows:  "Start with Windows",
	HiddenDevices:     "Hidden devices",
	None:              "None",
	RestoreCount:      "Restore (%d)",
	Installation:      "Installation",
	InstallOnPC:       "Install on PC",
	Update:            "Update",
	Uninstall:         "Uninstall",
	Language:          "Language",
	LangAuto:          "Auto",
	OpenJSON:          "Open JSON",
	Back:              "Back",

	ToastSnooze1h: "Snooze 1h",
	ToastMute:     "Mute",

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
	NotifCritTitle:  "Vylt — Critical Battery",
	NotifCritBody:   "%s is down to %d%%. Plug in the charger.",
	NotifEmergTitle: "Vylt — Battery Nearly Empty",
	NotifEmergBody:  "%s is at %d%% and may power off soon.",
	NotifFullTitle:  "Vylt — Charge Complete",
	NotifFullBody:   "%s reached 100%%. You can unplug the cable.",
	DelayedReading:  "Delayed reading",
	SubLeft:         "L",
	SubRight:        "R",
	SubCase:         "Case",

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
