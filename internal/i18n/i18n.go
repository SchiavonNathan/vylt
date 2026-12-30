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
	InUse                string
	LastReading          string
	StatusSleepingCached string
	StatusOfflineCached  string
	StatusOffOrStandby   string
	StatusDongleDetected string
	ActiveCountFmt    string // fmt %d
	ActiveOfTotalFmt  string // fmt %d, %d
	LowestBattery     string
	SparklineSpanFmt  string // fmt %s
	SparklineLive     string
	DetailsKicker     string
	FooterHint        string
	ReportDeviceShort string
	QuitConfirmBtn    string
	QuitConfirmHint   string

	// Empty state & diagnostics
	EmptyTipWake     string
	EmptyTipConn     string
	EmptyTipSoftware string
	EmptyHiddenFmt   string // fmt %d
	EmptyViewHidden  string
	EmptyRefreshBtn  string
	EmptyDiagBtn      string
	DiagSavedNotice   string
	DiagFailedNotice  string
	ReportDeviceTitle string
	ReportDeviceLink  string
	ReportDeviceBtn    string
	ReportDeviceOpen   string
	DiagMarkdownTitle  string
	DiagMarkdownBtn    string
	DiagMarkdownCopied string
	DiagMarkdownSaved  string

	// First-run quick tips
	OnboardTitle      string
	OnboardDismiss    string
	OnboardTipDragBar string
	OnboardTipMiddle  string
	OnboardTipReorder string
	OnboardTipTray    string

	// Inline undo / action banners & link guard
	LinkMenuHint     string
	LinkNoCompatible string
	BannerUndo       string
	BannerLinkedFmt  string // fmt %s
	BannerUnlinked   string
	BannerHiddenFmt  string // fmt %s

	// Lock taskbar position & autostart blocked feedback
	LockBarPos             string
	SubLockBarPos          string
	MenuLockBarPos         string
	AutostartBlockedUser   string
	AutostartBlockedPolicy string
	AutostartErrGeneric    string
	AutostartOpenWin       string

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
	ChangeBrand      string
	BrandAuto        string
	BrandNone        string
	DetailBrand      string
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
	DetailCalibrating    string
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
	SettingsTitle       string
	TabGeneral          string
	TabVisual           string
	TabMedia            string
	TabThemes           string
	TabAlerts           string
	TabSystem           string
	SecTaskbar          string
	SecWidgetsVisual    string
	SecLanguage         string
	SecAppearance       string
	SecBaseMode         string
	SecNotifications  string
	SecBattAlerts     string
	SecFocusGames     string
	SecSystem         string
	SecMonitoring     string
	SecDevicesUpd     string
	SecDevices        string
	StoreManagedSub   string
	StoreBadge        string
	TaskbarBar        string
	UltraCompactMode  string
	SubCompactMode    string
	TaskbarVyltLogo   string
	SubVyltLogo       string
	TaskbarBrandBadge string
	SubBrandBadge     string
	TaskbarMonitor    string
	MonitorPrimary    string
	MonitorAll        string
	MonitorNumFmt     string // fmt %d
	BarPosition       string
	Reset             string
	LowBattAlert      string
	SubLowBattAlert   string
	AlertThreshold    string
	FullChargeAlert   string
	SubFullCharge     string
	GameModeSilence   string
	SubGameMode       string
	GameModeNote      string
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
	UpdateReadyFmt    string // fmt %s
	UpdateClickCheck  string
	UpdateDownloadFmt   string // fmt %d
	UpdateInstalling    string
	UpdateFailed        string
	UpdateCheckFailed   string
	UpdateRetry         string
	UpdateErrNetwork    string
	UpdateErrRateLimit  string
	UpdateErrChecksum   string
	UpdateErrPermission string
	UpdateErrServer     string
	PollInterval      string
	HideOfflineAfter  string
	LaptopBattery     string
	StartWithWindows  string
	HiddenDevices     string
	HiddenCountFmt    string // fmt %d
	HiddenCountOne    string
	HiddenItemsFmt    string // fmt %d
	HiddenItemsOne    string
	HiddenByYou       string
	RestoreAll        string
	ShowDevice        string
	HiddenStatus      string
	HiddenEmpty       string
	HiddenNote        string
	HiddenBreadcrumb  string
	None              string
	RestoreCount      string // fmt %d
	Installation      string
	InstallOnPC       string
	Update            string
	Uninstall         string
	Language          string
	LangAuto          string
	Back              string

	// Toast action buttons
	ToastSnooze1h string
	ToastMute     string

	// Tray menu & tooltips & balloons
	TrayLoading      string
	TrayNoDevice     string
	MenuOpenPanel    string
	MenuRefreshNow   string
	MenuShowBar       string
	MenuCompactBar    string
	MenuVyltLogo      string
	MenuBrandBadge    string
	MenuResetBarPos   string
	MenuShowMediaBar string
	MenuMediaCompact    string
	MenuMediaVinyl      string
	MenuMediaAudioBatt  string
	MenuResetMediaPos   string
	MenuWinTrayCfg      string
	MenuLowAlertFmt     string // fmt %d
	MenuSubBattery      string
	MenuSubMedia        string
	MenuSubHardware     string
	MenuSubAlerts       string
	MenuSubPosition     string
	MenuPosAuto         string
	MenuPosLeft         string
	MenuPosRight        string

	// Multimedia widget & flyout
	SecMedia            string
	MediaTitle          string
	MediaNowPlaying     string
	MediaPaused         string
	MediaNoMedia        string
	MediaNoMediaSub     string
	MediaActiveOutput   string
	MediaSessionFmt     string // fmt %s
	MediaOpenBatteries  string
	MediaOutputsBtnFmt   string // fmt %d
	MediaInputsBtnFmt    string // fmt %d
	MediaMixerBtnFmt     string // fmt %d
	MediaInputsEmpty     string
	MediaMicGainLabel    string
	MediaMicMuted        string
	MediaMicActive       string
	MediaMicMuteMenu     string
	MediaMicUnmuteMenu   string
	MediaMixerEmpty      string
	MediaSystemSounds    string
	MediaWidgetLabel     string
	SubMediaWidget       string
	MediaCompactLabel    string
	SubMediaCompact      string
	MediaVinylLabel      string
	SubMediaVinyl        string
	MediaAudioBattLabel  string
	SubMediaAudioBatt    string
	MediaMicBadgeLabel   string
	SubMediaMicBadge     string
	MediaAutoHideLabel   string
	SubMediaAutoHide     string
	MediaPosition        string

	// Global Hotkeys (Settings & OSD)
	SecHotkeys           string
	HotkeyMicMuteLabel   string
	SubHotkeyMicMute     string
	HotkeyCycleOutLabel  string
	SubHotkeyCycleOut    string
	HotkeyCycleInLabel   string
	SubHotkeyCycleIn     string
	HotkeyOpenMediaLabel string
	SubHotkeyOpenMedia   string
	HotkeyUnset          string
	HotkeyPressKeys      string
	HotkeyConflict       string
	HotkeyHint           string
	HotkeyClearTip       string
	OSDOutputSwitched    string
	OSDInputSwitched     string

	// Hardware monitor widget, tooltip, flyout & settings
	SecHardware          string
	HwTitle              string
	HwLiveKicker         string
	HwWidgetLabel        string
	SubHwWidget          string
	HwCompactLabel       string
	SubHwCompact         string
	HwTempsLabel         string
	SubHwTemps           string
	HwPollLabel          string
	HwPosition           string
	HwCPUTempDriver      string
	HwPawnReady          string
	HwPawnNeedsAdmin     string
	HwPawnNeedsModules   string
	HwPawnNotInstalled   string
	HwPawnInstallBtn     string
	HwPawnInstalling     string
	HwPawnInstalledOk    string
	HwPawnInstallErr     string
	HwCPUTempHint        string
	HwCPUTempSourceFmt   string // fmt %s
	HwStorageTitle       string
	HwNoStorageTemp      string
	HwOpenBatteries      string
	HwHistorySpanFmt     string // fmt %s
	HwThermalNormal      string
	HwThermalWarm        string
	HwThermalHot         string
	MenuShowHwBar        string
	MenuHwCompact        string
	MenuHwShowTemps      string
	MenuHwShowCPU        string
	MenuHwShowRAM        string
	MenuHwShowGPU        string
	MenuHwShowVRAM       string
	MenuHwShowSSD        string
	MenuResetHwPos       string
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
	InstStoreManagedErr  string
	ShortcutDesc         string

	// UI missing/shared labels
	HideFromTaskbar string
	InstallBtn      string
	DisabledShort   string
	FullShort       string
	FleetAvgFmt     string // fmt %d
	TrendLabel      string
	TrendStable     string

	// Study / Pomodoro module
	StudyTitle               string
	StudyFocus               string
	StudyShortBreak          string
	StudyLongBreak           string
	StudyReady               string
	StudyPaused              string
	StudyStart               string
	StudyPause               string
	StudyResume              string
	StudyReset               string
	StudySkip                string
	StudyExtend5             string
	StudyPresetClassic       string
	StudyPresetDeep          string
	StudyPresetSprint        string
	StudyDNDLabel            string
	StudyDNDDesc             string
	StudySoundLabel          string
	StudyAutoStartLabel      string
	StudyMuteMicLabel        string
	StudyTasksTitle          string
	StudyAddQuickTask        string
	StudyClearDone           string
	StudyNoTasks             string
	StudyTodayGoal           string
	StudyLast7Days           string
	StudyStreakFmt           string // fmt %d
	StudySessionsFmt         string // fmt %d, %d, %d
	StudyWidgetLabel         string
	StudyCompactLabel        string
	StudyResetPos            string
	StudyToastFocusDoneTitle string
	StudyToastFocusDoneBody  string
	StudyToastBreakDoneTitle string
	StudyToastBreakDoneBody  string
	StudyToastStartBreak     string
	StudyToastStartFocus     string
	StudyToastPlus5          string
	HotkeyPomodoroLabel      string
	HotkeyOpenStudyLabel     string
	HotkeyStudyDNDLabel      string
	TrayStudySubmenu         string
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
	InUse:                "Em uso",
	LastReading:          "Última leitura",
	StatusSleepingCached: "Em espera (última leitura)",
	StatusOfflineCached:  "Desconectado (última leitura)",
	StatusOffOrStandby:   "Desligado / Em espera",
	StatusDongleDetected: "Dongle detectado",
	ActiveCountFmt:    "%d ativos",
	ActiveOfTotalFmt:  "%d/%d ativos",
	LowestBattery:     "Menor bateria",
	SparklineSpanFmt:  "Últimas %s",
	SparklineLive:     "Ao vivo",
	DetailsKicker:     "DETALHES",
	FooterHint:        "Clique em um card para ações",
	ReportDeviceShort: "Falta um dispositivo? GitHub ↗",
	QuitConfirmBtn:    "Encerrar Vylt?",
	QuitConfirmHint:   "Fecha o app e os widgets da barra",

	EmptyTipWake:     "Mova o mouse ou ligue o periférico para despertar",
	EmptyTipConn:     "Confira o dongle 2.4 GHz ou o Bluetooth do Windows",
	EmptyTipSoftware: "Softwares de fabricante podem travar a leitura HID",
	EmptyHiddenFmt:   "%d dispositivo(s) oculto(s)",
	EmptyViewHidden:  "Ver ocultos",
	EmptyRefreshBtn:  "Atualizar",
	EmptyDiagBtn:      "Diagnóstico",
	DiagSavedNotice:   "Diagnóstico salvo e aberto",
	DiagFailedNotice:  "Falha ao salvar diagnóstico",
	ReportDeviceTitle: "Não encontrou seu dispositivo?",
	ReportDeviceLink:  "Não encontrou seu dispositivo? Abrir issue no GitHub ↗",
	ReportDeviceBtn:    "GitHub ↗",
	ReportDeviceOpen:   "Issue aberta no GitHub (diagnóstico salvo)",
	DiagMarkdownTitle:  "Diagnóstico Markdown (GitHub)",
	DiagMarkdownBtn:    "Gerar .md",
	DiagMarkdownCopied: "Markdown sanitizado copiado e salvo",
	DiagMarkdownSaved:  "Markdown sanitizado salvo e aberto",

	OnboardTitle:      "Dicas rápidas",
	OnboardDismiss:    "Entendi",
	OnboardTipDragBar: "Arraste os widgets na barra para posicionar",
	OnboardTipMiddle:  "Clique do meio na barra alterna modo compacto",
	OnboardTipReorder: "Arraste os cards aqui para mudar a ordem",
	OnboardTipTray:    "Ícone oculto? Procure no menu ^ da bandeja",

	LinkMenuHint:     "Mescla neste card (2.4 GHz + Bluetooth):",
	LinkNoCompatible: "Nenhum par compatível (mesmo tipo)",
	BannerUndo:       "Desfazer",
	BannerLinkedFmt:  "Vinculado com %s",
	BannerUnlinked:   "Vínculo dual-mode removido",
	BannerHiddenFmt:  "%s ocultado",

	LockBarPos:             "Travar posição",
	SubLockBarPos:          "Evita arrastar widgets sem querer",
	MenuLockBarPos:         "Travar Posição dos Widgets",
	AutostartBlockedUser:   "Bloqueado no Windows · ative em Inicialização",
	AutostartBlockedPolicy: "Bloqueado por política do sistema",
	AutostartErrGeneric:    "Não foi possível alterar inicialização",
	AutostartOpenWin:       "Abrir",

	ShowOnBar:        "Mostrar na barra",
	MuteAlerts:       "Silenciar alertas",
	RenameDots:       "Renomear…",
	HideDevice:       "Ocultar dispositivo",
	AlertMenu:        "Limite de alerta",
	AlertDefault:     "Padrão",
	AlertMuted:       "Silenciado",
	ChangeIcon:       "Alterar ícone",
	IconAuto:         "Automático",
	ChangeBrand:      "Alterar marca",
	BrandAuto:        "Automático",
	BrandNone:        "Sem marca",
	DetailBrand:      "Marca",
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
	DetailCalibrating:    "Calibrando…",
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

	SettingsTitle:       "Configurações",
	TabGeneral:          "Geral",
	TabVisual:           "Visual",
	TabMedia:            "Mídia",
	TabThemes:           "Temas",
	TabAlerts:           "Alertas",
	TabSystem:           "Sistema",
	SecTaskbar:          "Barra de tarefas",
	SecWidgetsVisual:    "Estilo dos widgets",
	SecLanguage:         "Idioma",
	SecAppearance:       "Aparência e idioma",
	SecBaseMode:         "Tema",
	SecNotifications:  "Notificações",
	SecBattAlerts:     "Notificações de bateria",
	SecFocusGames:     "Foco e jogos",
	SecSystem:         "Sistema",
	SecMonitoring:     "Monitoramento",
	SecDevicesUpd:     "Dispositivos e atualizações",
	SecDevices:        "Dispositivos",
	StoreManagedSub:   "Atualizações gerenciadas pela Microsoft Store",
	StoreBadge:        "Store",
	TaskbarBar:        "Widget na barra",
	UltraCompactMode:  "Modo compacto",
	SubCompactMode:    "Apenas ícone e porcentagem",
	TaskbarVyltLogo:   "Logo do Vylt na barra",
	SubVyltLogo:       "Exibe o emblema do Vylt no widget",
	TaskbarBrandBadge: "Logo da marca na barra",
	SubBrandBadge:     "Exibe a marca no canto do ícone",
	TaskbarMonitor:    "Monitor",
	MonitorPrimary:    "Principal",
	MonitorAll:        "Todos",
	MonitorNumFmt:     "Monitor %d",
	BarPosition:       "Posição na barra",
	Reset:             "Redefinir",
	LowBattAlert:      "Alerta de bateria baixa",
	SubLowBattAlert:   "Notificação nativa com adiar 1h",
	AlertThreshold:    "Limite de aviso",
	FullChargeAlert:   "Aviso de carga completa",
	SubFullCharge:     "Notificar ao atingir 100%",
	GameModeSilence:   "Modo Jogo",
	SubGameMode:       "Adia alertas em tela cheia",
	GameModeNote:      "Alertas silenciados no Modo Jogo são entregues ao sair do aplicativo em tela cheia.",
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
	UpdateReadyFmt:    "%s disponível para instalar",
	UpdateClickCheck:  "Clique para verificar atualizações",
	UpdateDownloadFmt:   "Baixando %d%%…",
	UpdateInstalling:    "Instalando…",
	UpdateFailed:        "Falhou · tentar",
	UpdateCheckFailed:   "Falha ao verificar",
	UpdateRetry:         "Tentar",
	UpdateErrNetwork:    "Falha de conexão",
	UpdateErrRateLimit:  "Limite da API · aguarde",
	UpdateErrChecksum:   "Verificação SHA-256 falhou",
	UpdateErrPermission: "Sem permissão p/ gravar",
	UpdateErrServer:     "Erro no servidor GitHub",
	PollInterval:      "Intervalo de leitura",
	HideOfflineAfter:  "Ocultar offline após",
	LaptopBattery:     "Bateria do notebook",
	StartWithWindows:  "Iniciar com o Windows",
	HiddenDevices:     "Dispositivos ocultos",
	HiddenCountFmt:    "%d ocultos",
	HiddenCountOne:    "1 oculto",
	HiddenItemsFmt:    "%d itens",
	HiddenItemsOne:    "1 item",
	HiddenByYou:       "Ocultados por você",
	RestoreAll:        "Restaurar todos",
	ShowDevice:        "Exibir",
	HiddenStatus:      "Oculto",
	HiddenEmpty:       "Nenhum dispositivo oculto.",
	HiddenNote:        "Ao exibir um dispositivo, ele volta imediatamente para a tela inicial.",
	HiddenBreadcrumb:  "Sistema › Ocultos",
	None:              "Nenhum",
	RestoreCount:      "Restaurar (%d)",
	Installation:      "Instalação",
	InstallOnPC:       "Instalar no PC",
	Update:            "Atualizar",
	Uninstall:         "Desinstalar",
	Language:          "Idioma",
	LangAuto:          "Auto",
	Back:              "Voltar",

	ToastSnooze1h: "Adiar 1h",
	ToastMute:     "Silenciar",

	TrayLoading:     "Vylt — Carregando...",
	TrayNoDevice:    "Vylt — Nenhum dispositivo",
	MenuOpenPanel:   "Abrir Painel",
	MenuRefreshNow:  "Atualizar Agora",
	MenuShowBar:      "Mostrar Barra na Taskbar",
	MenuCompactBar:   "Barra Ultra-compacta (só menor %)",
	MenuVyltLogo:     "Logo do Vylt na Barra",
	MenuBrandBadge:   "Logo da Marca no Ícone da Barra",
	MenuResetBarPos:  "Redefinir Posição da Barra",
	MenuShowMediaBar: "Mostrar Multimídia na Taskbar",
	MenuMediaCompact:   "Multimídia Ultra-compacta",
	MenuMediaVinyl:     "Modo Vinil Girando",
	MenuMediaAudioBatt: "Bateria do Fone na Barra de Mídia",
	MenuResetMediaPos:  "Redefinir Posição da Multimídia",
	MenuWinTrayCfg:     "Config. da Bandeja do Windows...",
	MenuSubBattery:     "Bateria na Barra",
	MenuSubMedia:       "Multimídia na Barra",
	MenuSubHardware:    "Hardware na Barra",
	MenuSubAlerts:      "Alertas e Inativos",
	MenuSubPosition:    "Posição na Barra",
	MenuPosAuto:        "Automática",
	MenuPosLeft:        "Esquerda",
	MenuPosRight:       "Direita",

	SecMedia:           "Multimídia na barra",
	MediaTitle:         "Multimídia",
	MediaNowPlaying:    "TOCANDO AGORA",
	MediaPaused:        "PAUSADO",
	MediaNoMedia:       "Nenhuma mídia ativa",
	MediaNoMediaSub:    "Toque algo no Spotify, navegador ou player",
	MediaActiveOutput:  "Saída padrão",
	MediaSessionFmt:    "Sessão ativa: %s",
	MediaOpenBatteries: "Ver Baterias →",
	MediaOutputsBtnFmt:  "Saídas (%d)",
	MediaInputsBtnFmt:   "Mic (%d)",
	MediaMixerBtnFmt:    "Mixer (%d)",
	MediaInputsEmpty:    "Nenhum microfone ativo encontrado",
	MediaMicGainLabel:   "Ganho do microfone",
	MediaMicMuted:       "Microfone mutado",
	MediaMicActive:      "Microfone ativo",
	MediaMicMuteMenu:    "Mutar microfone",
	MediaMicUnmuteMenu:  "Desmutar microfone",
	MediaMixerEmpty:     "Nenhum app com áudio ativo",
	MediaSystemSounds:   "Sons do sistema",
	MediaWidgetLabel:    "Widget de multimídia",
	SubMediaWidget:      "Ilha independente na barra de tarefas",
	MediaCompactLabel:   "Multimídia compacta",
	SubMediaCompact:     "Capa mini, título e play/pause",
	MediaVinylLabel:     "Modo Vinil girando",
	SubMediaVinyl:       "Disco giratório, anel de progresso e agulha",
	MediaAudioBattLabel: "Bateria do fone na mídia",
	SubMediaAudioBatt:   "Mostra a carga do fone ativo na barra de mídia",
	MediaMicBadgeLabel:  "Indicador de mic mutado",
	SubMediaMicBadge:    "Mostra selo vermelho na barra quando o mic está mudo",
	MediaAutoHideLabel:  "Ocultar sem mídia",
	SubMediaAutoHide:    "Esconde o widget quando nada toca",
	MediaPosition:       "Posição da multimídia",

	SecHotkeys:           "Atalhos globais",
	HotkeyMicMuteLabel:   "Mutar microfone",
	SubHotkeyMicMute:     "Alterna mudo global do microfone padrão",
	HotkeyCycleOutLabel:  "Alternar saída de áudio",
	SubHotkeyCycleOut:    "Troca entre headset, caixas de som e monitores",
	HotkeyCycleInLabel:   "Alternar microfone",
	SubHotkeyCycleIn:     "Troca o microfone de entrada padrão",
	HotkeyOpenMediaLabel: "Abrir painel de mídia",
	SubHotkeyOpenMedia:   "Abre ou fecha o painel de mídia e áudio",
	HotkeyUnset:          "Definir",
	HotkeyPressKeys:      "Pressione...",
	HotkeyConflict:       "Em uso por outro app — tente outra combinação",
	HotkeyHint:           "Clique para gravar (ex.: Ctrl+Alt+M). Backspace limpa, Esc cancela.",
	HotkeyClearTip:       "Limpar",
	OSDOutputSwitched:    "Saída de áudio",
	OSDInputSwitched:     "Microfone ativo",

	SecHardware:        "Monitor de hardware na barra",
	HwTitle:            "Hardware",
	HwLiveKicker:       "AO VIVO · TELEMETRIA",
	HwWidgetLabel:      "Widget de hardware",
	SubHwWidget:        "CPU, RAM, GPU, VRAM e temperaturas na barra",
	HwCompactLabel:     "Hardware compacto",
	SubHwCompact:       "Exibe apenas CPU, RAM e GPU na barra",
	HwTempsLabel:       "Exibir temperaturas",
	SubHwTemps:         "Mostra °C ao lado de CPU, GPU e SSD",
	HwPollLabel:        "Intervalo do hardware",
	HwPosition:         "Posição do hardware",
	HwCPUTempDriver:    "Temp. da CPU (PawnIO)",
	HwPawnReady:        "PawnIO ativo · leitura direta",
	HwPawnNeedsAdmin:   "PawnIO instalado · rode como Admin ou use HWiNFO",
	HwPawnNeedsModules: "PawnIO detectado · faltam módulos CPU",
	HwPawnNotInstalled: "Opcional para CPU desktop (Ryzen/Intel)",
	HwPawnInstallBtn:   "Instalar",
	HwPawnInstalling:   "Baixando…",
	HwPawnInstalledOk:  "Instalador iniciado · módulos prontos",
	HwPawnInstallErr:   "Falha ao baixar PawnIO",
	HwCPUTempHint:      "Use HWiNFO64 ou instale o PawnIO em Config. para temp. da CPU",
	HwCPUTempSourceFmt: "Fonte: %s",
	HwStorageTitle:     "Armazenamento / SSD",
	HwNoStorageTemp:    "Sem sensor SMART/NVMe",
	HwOpenBatteries:    "Ver Baterias →",
	HwHistorySpanFmt:   "Últimos %s",
	HwThermalNormal:    "Normal",
	HwThermalWarm:      "Quente",
	HwThermalHot:       "Crítico",
	MenuShowHwBar:      "Mostrar Hardware na Taskbar",
	MenuHwCompact:      "Hardware Compacto",
	MenuHwShowTemps:    "Mostrar Temperaturas (°C)",
	MenuHwShowCPU:      "Exibir CPU",
	MenuHwShowRAM:      "Exibir RAM",
	MenuHwShowGPU:      "Exibir GPU",
	MenuHwShowVRAM:     "Exibir VRAM",
	MenuHwShowSSD:      "Exibir SSD",
	MenuResetHwPos:     "Redefinir Posição do Hardware",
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
	InstStoreManagedErr:  "Esta versão do Vylt é gerenciada pela Microsoft Store. Use Configurações do Windows → Aplicativos para gerenciar ou desinstalar.",
	ShortcutDesc:         "Vylt - Monitor de Bateria Sem Fio",

	HideFromTaskbar: "Ocultar da barra",
	InstallBtn:      "Instalar",
	DisabledShort:   "Desativado",
	FullShort:       "Cheio",
	FleetAvgFmt:     "Média %d%%",
	TrendLabel:      "Variação",
	TrendStable:     "Estável",

	StudyTitle:               "Estudos · Pomodoro",
	StudyFocus:               "Foco",
	StudyShortBreak:          "Pausa curta",
	StudyLongBreak:           "Pausa longa",
	StudyReady:               "Pronto",
	StudyPaused:              "Pausado",
	StudyStart:               "Iniciar",
	StudyPause:               "Pausar",
	StudyResume:              "Retomar",
	StudyReset:               "Resetar",
	StudySkip:                "Pular",
	StudyExtend5:             "Mais 5 min",
	StudyPresetClassic:       "Clássico 25/5",
	StudyPresetDeep:          "Profundo 50/10",
	StudyPresetSprint:        "Sprint 15/3",
	StudyDNDLabel:            "Modo Estudo",
	StudyDNDDesc:             "Silenciar alertas durante foco",
	StudySoundLabel:          "Som ao concluir",
	StudyAutoStartLabel:      "Auto-iniciar fase",
	StudyMuteMicLabel:        "Mutar mic no foco",
	StudyTasksTitle:          "Metas de estudo",
	StudyAddQuickTask:        "Adicionar matéria",
	StudyClearDone:           "Limpar feitas",
	StudyNoTasks:             "Clique em + para adicionar uma matéria",
	StudyTodayGoal:           "Meta de hoje",
	StudyLast7Days:           "Últimos 7 dias",
	StudyStreakFmt:           "Ofensiva: %dd",
	StudySessionsFmt:         "%d/%d ciclos · %d min",
	StudyWidgetLabel:         "Barra de Estudos (Pomodoro)",
	StudyCompactLabel:        "Modo compacto",
	StudyResetPos:            "Redefinir posição de Estudos",
	StudyToastFocusDoneTitle: "Bloco de foco concluído!",
	StudyToastFocusDoneBody:  "Ótimo trabalho! Hora de fazer uma pausa.",
	StudyToastBreakDoneTitle: "Pausa finalizada!",
	StudyToastBreakDoneBody:  "Pronto para o próximo bloco de foco?",
	StudyToastStartBreak:     "Iniciar pausa",
	StudyToastStartFocus:     "Iniciar foco",
	StudyToastPlus5:          "Estender 5 min",
	HotkeyPomodoroLabel:      "Iniciar / Pausar Pomodoro",
	HotkeyOpenStudyLabel:     "Abrir / Fechar Estudos",
	HotkeyStudyDNDLabel:      "Alternar Modo Estudo",
	TrayStudySubmenu:         "Estudos / Pomodoro",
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
	InUse:                "Active",
	LastReading:          "Last reading",
	StatusSleepingCached: "Standby (last reading)",
	StatusOfflineCached:  "Disconnected (last reading)",
	StatusOffOrStandby:   "Powered off / Standby",
	StatusDongleDetected: "Dongle detected",
	ActiveCountFmt:    "%d active",
	ActiveOfTotalFmt:  "%d/%d active",
	LowestBattery:     "Lowest battery",
	SparklineSpanFmt:  "Last %s",
	SparklineLive:     "Live",
	DetailsKicker:     "DETAILS",
	FooterHint:        "Click a card for actions",
	ReportDeviceShort: "Missing a device? GitHub ↗",
	QuitConfirmBtn:    "Quit Vylt?",
	QuitConfirmHint:   "Closes app & taskbar widgets",

	EmptyTipWake:     "Move your mouse or wake the device from standby",
	EmptyTipConn:     "Check your 2.4 GHz dongle or Windows Bluetooth",
	EmptyTipSoftware: "Vendor apps can occasionally lock the HID channel",
	EmptyHiddenFmt:   "%d hidden device(s)",
	EmptyViewHidden:  "View hidden",
	EmptyRefreshBtn:  "Refresh",
	EmptyDiagBtn:      "Diagnostics",
	DiagSavedNotice:   "Diagnostics saved and opened",
	DiagFailedNotice:  "Failed to save diagnostics",
	ReportDeviceTitle: "Device not found?",
	ReportDeviceLink:  "Device not found? Open GitHub issue ↗",
	ReportDeviceBtn:    "GitHub ↗",
	ReportDeviceOpen:   "GitHub issue opened (diagnostics saved)",
	DiagMarkdownTitle:  "GitHub Issue Report (Markdown)",
	DiagMarkdownBtn:    "Export .md",
	DiagMarkdownCopied: "Sanitized Markdown copied & saved",
	DiagMarkdownSaved:  "Sanitized Markdown saved & opened",

	OnboardTitle:      "Quick tips",
	OnboardDismiss:    "Got it",
	OnboardTipDragBar: "Drag taskbar widgets horizontally to reposition",
	OnboardTipMiddle:  "Middle-click the bar to toggle compact mode",
	OnboardTipReorder: "Drag device cards here to reorder",
	OnboardTipTray:    "Icon hidden? Check the ^ system tray menu",

	LinkMenuHint:     "Merge into this card (2.4 GHz + Bluetooth):",
	LinkNoCompatible: "No compatible pair (same device type)",
	BannerUndo:       "Undo",
	BannerLinkedFmt:  "Linked with %s",
	BannerUnlinked:   "Dual-mode link removed",
	BannerHiddenFmt:  "%s hidden",

	LockBarPos:             "Lock position",
	SubLockBarPos:          "Prevent accidental widget dragging",
	MenuLockBarPos:         "Lock Widget Positions",
	AutostartBlockedUser:   "Blocked by Windows · enable in Startup Apps",
	AutostartBlockedPolicy: "Blocked by system policy",
	AutostartErrGeneric:    "Could not change startup setting",
	AutostartOpenWin:       "Open",

	ShowOnBar:        "Show on taskbar",
	MuteAlerts:       "Mute alerts",
	RenameDots:       "Rename…",
	HideDevice:       "Hide device",
	AlertMenu:        "Alert threshold",
	AlertDefault:     "Default",
	AlertMuted:       "Muted",
	ChangeIcon:       "Change icon",
	IconAuto:         "Automatic",
	ChangeBrand:      "Change brand",
	BrandAuto:        "Automatic",
	BrandNone:        "No brand",
	DetailBrand:      "Brand",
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
	DetailCalibrating:    "Calibrating…",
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

	SettingsTitle:       "Settings",
	TabGeneral:          "General",
	TabVisual:           "Visual",
	TabMedia:            "Media",
	TabThemes:           "Themes",
	TabAlerts:           "Alerts",
	TabSystem:           "System",
	SecTaskbar:          "Taskbar",
	SecWidgetsVisual:    "Widget appearance",
	SecLanguage:         "Language",
	SecAppearance:       "Appearance & language",
	SecBaseMode:         "Theme",
	SecNotifications:  "Notifications",
	SecBattAlerts:     "Battery notifications",
	SecFocusGames:     "Focus & gaming",
	SecSystem:         "System",
	SecMonitoring:     "Monitoring",
	SecDevicesUpd:     "Devices & updates",
	SecDevices:        "Devices",
	StoreManagedSub:   "Updates managed by Microsoft Store",
	StoreBadge:        "Store",
	TaskbarBar:        "Taskbar widget",
	UltraCompactMode:  "Compact mode",
	SubCompactMode:    "Icon and percentage only",
	TaskbarVyltLogo:   "Vylt logo on taskbar",
	SubVyltLogo:       "Show the Vylt emblem on the widget",
	TaskbarBrandBadge: "Brand logo on taskbar",
	SubBrandBadge:     "Show brand badge on icon corner",
	TaskbarMonitor:    "Monitor",
	MonitorPrimary:    "Primary",
	MonitorAll:        "All",
	MonitorNumFmt:     "Monitor %d",
	BarPosition:       "Bar position",
	Reset:             "Reset",
	LowBattAlert:      "Low battery alert",
	SubLowBattAlert:   "Native toast with 1h snooze",
	AlertThreshold:    "Alert threshold",
	FullChargeAlert:   "Full charge alert",
	SubFullCharge:     "Notify when reaching 100%",
	GameModeSilence:   "Game Mode",
	SubGameMode:       "Defers alerts in fullscreen",
	GameModeNote:      "Alerts silenced in Game Mode are delivered once you exit the fullscreen app.",
	ThemeLabel:        "Theme",
	ThemeAuto:         "Auto",
	ThemeDark:         "Dark",
	ThemeLight:        "Light",
	AutoUpdates:       "Check for updates",
	Updates:           "Updates",
	CheckUpdates:      "Check",
	CheckingUpdates:   "Checking…",
	UpToDate:          "Up to date",
	UpdateAvailFmt:    "Install %s",
	UpdateReadyFmt:    "%s available to install",
	UpdateClickCheck:  "Click to check for updates",
	UpdateDownloadFmt:   "Downloading %d%%…",
	UpdateInstalling:    "Installing…",
	UpdateFailed:        "Failed · retry",
	UpdateCheckFailed:   "Check failed",
	UpdateRetry:         "Retry",
	UpdateErrNetwork:    "Connection failed",
	UpdateErrRateLimit:  "Rate limit · try later",
	UpdateErrChecksum:   "SHA-256 check failed",
	UpdateErrPermission: "Write permission denied",
	UpdateErrServer:     "GitHub server error",
	PollInterval:      "Poll interval",
	HideOfflineAfter:  "Hide offline after",
	LaptopBattery:     "Laptop battery",
	StartWithWindows:  "Start with Windows",
	HiddenDevices:     "Hidden devices",
	HiddenCountFmt:    "%d hidden",
	HiddenCountOne:    "1 hidden",
	HiddenItemsFmt:    "%d items",
	HiddenItemsOne:    "1 item",
	HiddenByYou:       "Hidden by you",
	RestoreAll:        "Restore all",
	ShowDevice:        "Show",
	HiddenStatus:      "Hidden",
	HiddenEmpty:       "No hidden devices.",
	HiddenNote:        "Showing a device restores it immediately to the home screen.",
	HiddenBreadcrumb:  "System › Hidden",
	None:              "None",
	RestoreCount:      "Restore (%d)",
	Installation:      "Installation",
	InstallOnPC:       "Install on PC",
	Update:            "Update",
	Uninstall:         "Uninstall",
	Language:          "Language",
	LangAuto:          "Auto",
	Back:              "Back",

	ToastSnooze1h: "Snooze 1h",
	ToastMute:     "Mute",

	TrayLoading:     "Vylt — Loading...",
	TrayNoDevice:    "Vylt — No devices",
	MenuOpenPanel:   "Open Panel",
	MenuRefreshNow:  "Refresh Now",
	MenuShowBar:      "Show Taskbar Bar",
	MenuCompactBar:   "Ultra-compact Bar (lowest %)",
	MenuVyltLogo:     "Vylt Logo on Taskbar",
	MenuBrandBadge:   "Brand Logo on Taskbar Icon",
	MenuResetBarPos:  "Reset Bar Position",
	MenuShowMediaBar: "Show Media on Taskbar",
	MenuMediaCompact:   "Ultra-compact Media",
	MenuMediaVinyl:     "Vinyl Spin Mode",
	MenuMediaAudioBatt: "Headset Battery on Media Bar",
	MenuResetMediaPos:  "Reset Media Position",
	MenuWinTrayCfg:     "Windows Taskbar Settings...",
	MenuSubBattery:     "Battery Bar",
	MenuSubMedia:       "Media Bar",
	MenuSubHardware:    "Hardware Bar",
	MenuSubAlerts:      "Alerts & Offline",
	MenuSubPosition:    "Bar Position",
	MenuPosAuto:        "Auto",
	MenuPosLeft:        "Left",
	MenuPosRight:       "Right",

	SecMedia:           "Taskbar multimedia",
	MediaTitle:         "Multimedia",
	MediaNowPlaying:    "NOW PLAYING",
	MediaPaused:        "PAUSED",
	MediaNoMedia:       "No active media",
	MediaNoMediaSub:    "Play something in Spotify, browser or player",
	MediaActiveOutput:  "Default output",
	MediaSessionFmt:    "Active session: %s",
	MediaOpenBatteries: "Batteries →",
	MediaOutputsBtnFmt:  "Outputs (%d)",
	MediaInputsBtnFmt:   "Mic (%d)",
	MediaMixerBtnFmt:    "Mixer (%d)",
	MediaInputsEmpty:    "No active microphones found",
	MediaMicGainLabel:   "Microphone level",
	MediaMicMuted:       "Microphone muted",
	MediaMicActive:      "Microphone live",
	MediaMicMuteMenu:    "Mute microphone",
	MediaMicUnmuteMenu:  "Unmute microphone",
	MediaMixerEmpty:     "No active audio apps",
	MediaSystemSounds:   "System Sounds",
	MediaWidgetLabel:    "Multimedia widget",
	SubMediaWidget:      "Independent island on taskbar",
	MediaCompactLabel:   "Compact media",
	SubMediaCompact:     "Mini cover, title and play/pause",
	MediaVinylLabel:     "Vinyl Spin mode",
	SubMediaVinyl:       "Spinning record, progress ring and tonearm",
	MediaAudioBattLabel: "Headset battery on media",
	SubMediaAudioBatt:   "Show active audio peripheral charge on media bar",
	MediaMicBadgeLabel:  "Muted mic badge",
	SubMediaMicBadge:    "Show red badge on taskbar when mic is muted",
	MediaAutoHideLabel:  "Auto-hide when idle",
	SubMediaAutoHide:    "Hide widget when nothing is playing",
	MediaPosition:       "Media position",

	SecHotkeys:           "Global hotkeys",
	HotkeyMicMuteLabel:   "Toggle mic mute",
	SubHotkeyMicMute:     "Mute or unmute the default microphone globally",
	HotkeyCycleOutLabel:  "Cycle audio output",
	SubHotkeyCycleOut:    "Switch between headset, speakers and monitors",
	HotkeyCycleInLabel:   "Cycle microphone",
	SubHotkeyCycleIn:     "Switch the default capture microphone",
	HotkeyOpenMediaLabel: "Open media panel",
	SubHotkeyOpenMedia:   "Toggle the multimedia and audio flyout",
	HotkeyUnset:          "Set",
	HotkeyPressKeys:      "Press keys...",
	HotkeyConflict:       "Already used by another app — try another combo",
	HotkeyHint:           "Click to record (e.g. Ctrl+Alt+M). Backspace clears, Esc cancels.",
	HotkeyClearTip:       "Clear",
	OSDOutputSwitched:    "Audio output",
	OSDInputSwitched:     "Active microphone",

	SecHardware:        "Taskbar hardware monitor",
	HwTitle:            "Hardware",
	HwLiveKicker:       "LIVE · TELEMETRY",
	HwWidgetLabel:      "Hardware widget",
	SubHwWidget:        "CPU, RAM, GPU, VRAM & temps on taskbar",
	HwCompactLabel:     "Compact hardware",
	SubHwCompact:       "Show CPU, RAM and GPU only on taskbar",
	HwTempsLabel:       "Show temperatures",
	SubHwTemps:         "Display °C next to CPU, GPU and SSD",
	HwPollLabel:        "Hardware refresh",
	HwPosition:         "Hardware position",
	HwCPUTempDriver:    "CPU temp driver (PawnIO)",
	HwPawnReady:        "PawnIO active · direct sensor read",
	HwPawnNeedsAdmin:   "PawnIO installed · run as Admin or use HWiNFO",
	HwPawnNeedsModules: "PawnIO found · CPU modules missing",
	HwPawnNotInstalled: "Optional for desktop CPU temp (Ryzen/Intel)",
	HwPawnInstallBtn:   "Install",
	HwPawnInstalling:   "Downloading…",
	HwPawnInstalledOk:  "Installer launched · modules ready",
	HwPawnInstallErr:   "Failed to download PawnIO",
	HwCPUTempHint:      "Run HWiNFO64 or install PawnIO in Settings for CPU temp",
	HwCPUTempSourceFmt: "Source: %s",
	HwStorageTitle:     "Storage / SSD",
	HwNoStorageTemp:    "No SMART/NVMe sensor",
	HwOpenBatteries:    "Batteries →",
	HwHistorySpanFmt:   "Last %s",
	HwThermalNormal:    "Normal",
	HwThermalWarm:      "Warm",
	HwThermalHot:       "Hot",
	MenuShowHwBar:      "Show Hardware on Taskbar",
	MenuHwCompact:      "Compact Hardware",
	MenuHwShowTemps:    "Show Temperatures (°C)",
	MenuHwShowCPU:      "Show CPU",
	MenuHwShowRAM:      "Show RAM",
	MenuHwShowGPU:      "Show GPU",
	MenuHwShowVRAM:     "Show VRAM",
	MenuHwShowSSD:      "Show SSD",
	MenuResetHwPos:     "Reset Hardware Position",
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
	InstStoreManagedErr:  "This copy of Vylt is managed by Microsoft Store. Use Windows Settings → Apps to manage or uninstall it.",
	ShortcutDesc:         "Vylt - Wireless Battery Monitor",

	HideFromTaskbar: "Hide from taskbar",
	InstallBtn:      "Install",
	DisabledShort:   "Off",
	FullShort:       "Full",
	FleetAvgFmt:     "Avg %d%%",
	TrendLabel:      "Trend",
	TrendStable:     "Stable",

	StudyTitle:               "Study · Pomodoro",
	StudyFocus:               "Focus",
	StudyShortBreak:          "Short break",
	StudyLongBreak:           "Long break",
	StudyReady:               "Ready",
	StudyPaused:              "Paused",
	StudyStart:               "Start",
	StudyPause:               "Pause",
	StudyResume:              "Resume",
	StudyReset:               "Reset",
	StudySkip:                "Skip",
	StudyExtend5:             "Plus 5 min",
	StudyPresetClassic:       "Classic 25/5",
	StudyPresetDeep:          "Deep 50/10",
	StudyPresetSprint:        "Sprint 15/3",
	StudyDNDLabel:            "Study Mode",
	StudyDNDDesc:             "Silence alerts during focus",
	StudySoundLabel:          "Completion chime",
	StudyAutoStartLabel:      "Auto-start next",
	StudyMuteMicLabel:        "Mute mic on focus",
	StudyTasksTitle:          "Study tasks",
	StudyAddQuickTask:        "Add subject",
	StudyClearDone:           "Clear done",
	StudyNoTasks:             "Click + to add a study subject",
	StudyTodayGoal:           "Today's goal",
	StudyLast7Days:           "Last 7 days",
	StudyStreakFmt:           "Streak: %dd",
	StudySessionsFmt:         "%d/%d cycles · %d min",
	StudyWidgetLabel:         "Study Bar (Pomodoro)",
	StudyCompactLabel:        "Compact mode",
	StudyResetPos:            "Reset Study position",
	StudyToastFocusDoneTitle: "Focus block complete!",
	StudyToastFocusDoneBody:  "Great work! Time for a break.",
	StudyToastBreakDoneTitle: "Break finished!",
	StudyToastBreakDoneBody:  "Ready for your next focus block?",
	StudyToastStartBreak:     "Start break",
	StudyToastStartFocus:     "Start focus",
	StudyToastPlus5:          "Extend 5 min",
	HotkeyPomodoroLabel:      "Start / Pause Pomodoro",
	HotkeyOpenStudyLabel:     "Open / Close Study",
	HotkeyStudyDNDLabel:      "Toggle Study Mode",
	TrayStudySubmenu:         "Study / Pomodoro",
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
	case "pt", "pt-br", "pt_br":
		return "PT-BR"
	case "en", "en-us", "en_us":
		return "EN"
	default:
		if detectSystemLang() == LangPT {
			return fmt.Sprintf("%s (PT)", T().LangAuto)
		}
		return fmt.Sprintf("%s (EN)", T().LangAuto)
	}
}
