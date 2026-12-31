package config

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// WidgetAnchor stores a DPI- and resolution-resilient taskbar position anchored
// relative to either the start ("left") or end ("right") of the usable taskbar span.
type WidgetAnchor struct {
	Side      string `json:"side,omitempty"`       // "left" or "right"
	OffsetLog int    `json:"offset_log,omitempty"` // logical px (at 96 DPI) from the anchored edge
}

type Config struct {
	Language           string                `json:"language"` // "auto", "pt", "en"
	Theme              string                `json:"theme"`    // "auto", "dark", or "light"
	TaskbarStyle       string                `json:"taskbar_style,omitempty"` // "auto", "transparent", or "glass"
	PollIntervalSec    int                   `json:"poll_interval_sec"`
	LowBatteryAlert    bool                  `json:"low_battery_alert"`
	LowBatteryPercent  int                   `json:"low_battery_percent"`
	FullChargeAlert    bool                  `json:"full_charge_alert"`
	GameModeSilence    bool                  `json:"game_mode_silence"` // silence/defer alerts in fullscreen apps/games
	AutoCheckUpdates   bool                  `json:"auto_check_updates"`
	ShowSystemBattery  bool                  `json:"show_system_battery"`
	TaskbarWidget      bool                  `json:"taskbar_widget"`
	TaskbarCompact     bool                  `json:"taskbar_compact"`
	TaskbarHideLogo    bool                  `json:"taskbar_hide_logo"`   // hide Vylt emblem on taskbar battery widget
	TaskbarBrandBadge  bool                  `json:"taskbar_brand_badge"` // show mini brand logo badge on taskbar peripheral icon
	TaskbarMonitor     string                `json:"taskbar_monitor"`     // "primary", "all", or "monitor:<idx>"
	TaskbarWidgetX     int                   `json:"taskbar_widget_x"`    // -1 = auto (left of tray)
	TaskbarPeerX       map[int]int           `json:"taskbar_peer_x,omitempty"`
	TaskbarPosPreset   string                `json:"taskbar_pos_preset,omitempty"` // "", "auto", "left", "right"
	TaskbarAnchors     map[int]WidgetAnchor  `json:"taskbar_anchors,omitempty"`
	TaskbarLocked      bool                  `json:"taskbar_locked"` // prevent accidental taskbar widget dragging
	TaskbarProfile     string                `json:"taskbar_profile,omitempty"` // "full", "study", "dev", "game", "custom"
	MediaWidget        bool                  `json:"media_widget"`
	MediaCompact       bool                  `json:"media_compact"`
	MediaAutoHide      bool                  `json:"media_auto_hide"`
	MediaVinylMode     bool                  `json:"media_vinyl_mode"`     // spinning vinyl record cover, progress ring & tonearm
	MediaAudioBattery  bool                  `json:"media_audio_battery"`  // show active wireless headset/audio battery pill on media bar
	MediaShowMicBadge  bool                  `json:"media_show_mic_badge"` // show muted-microphone badge on taskbar media bar
	MediaWidgetX         int                   `json:"media_widget_x"`       // -1 = auto (left side of taskbar)
	MediaPeerX           map[int]int           `json:"media_peer_x,omitempty"`
	MediaPosPreset       string                `json:"media_pos_preset,omitempty"`
	MediaAnchors         map[int]WidgetAnchor  `json:"media_anchors,omitempty"`
	MediaFavoriteOutputs map[string]bool       `json:"media_favorite_outputs,omitempty"`
	MediaHiddenOutputs   map[string]bool       `json:"media_hidden_outputs,omitempty"`
	HotkeyMicMute      string                `json:"hotkey_mic_mute,omitempty"`
	HotkeyCycleOutput  string                `json:"hotkey_cycle_output,omitempty"`
	HotkeyCycleInput   string                `json:"hotkey_cycle_input,omitempty"`
	HotkeyOpenMedia    string                `json:"hotkey_open_media,omitempty"`
	HotkeyPomodoro     string                `json:"hotkey_pomodoro,omitempty"`
	HotkeyOpenStudy    string                `json:"hotkey_open_study,omitempty"`
	HotkeyStudyDND     string                `json:"hotkey_study_dnd,omitempty"`
	HotkeyCycleProfile string                `json:"hotkey_cycle_profile,omitempty"`
	StudyWidget        bool                  `json:"study_widget"`
	StudyCompact       bool                  `json:"study_compact"`
	StudyPreset        string                `json:"study_preset"`
	StudyFocusMin      int                   `json:"study_focus_min"`
	StudyShortBreakMin int                   `json:"study_short_break_min"`
	StudyLongBreakMin  int                   `json:"study_long_break_min"`
	StudyCycles        int                   `json:"study_cycles"`
	StudyDailyGoal     int                   `json:"study_daily_goal"`
	StudyAutoStart     bool                  `json:"study_auto_start"`
	StudySound         bool                  `json:"study_sound"`
	StudyDND           bool                  `json:"study_dnd"`
	StudyMuteMic       bool                  `json:"study_mute_mic"`
	StudyAmbientMode   string                `json:"study_ambient_mode,omitempty"` // "off", "brown", "pink", "rain"
	StudyAmbientVolume int                   `json:"study_ambient_volume"`         // 0..100
	StudyAutoMedia     bool                  `json:"study_auto_media"`
	StudyFocusDucking  bool                  `json:"study_focus_ducking"`
	DevMode            bool                  `json:"dev_mode"`
	GitHubEnabled      bool                  `json:"github_enabled"`
	GitHubUsername     string                `json:"github_username,omitempty"`
	GitHubTokenEnc     string                `json:"github_token_enc,omitempty"`
	GitHubPollMin      int                   `json:"github_poll_min"`
	GitHubShowInBar    bool                  `json:"github_show_in_bar"`
	GitHubWidget       bool                  `json:"github_widget"`
	GitHubCompact      bool                  `json:"github_compact"`
	GitHubWidgetX      int                   `json:"github_widget_x"` // -1 = auto
	GitHubPeerX        map[int]int           `json:"github_peer_x,omitempty"`
	GitHubPosPreset    string                `json:"github_pos_preset,omitempty"`
	GitHubAnchors      map[int]WidgetAnchor  `json:"github_anchors,omitempty"`
	StudyWidgetX       int                   `json:"study_widget_x"` // -1 = auto
	StudyPeerX         map[int]int           `json:"study_peer_x,omitempty"`
	StudyPosPreset     string                `json:"study_pos_preset,omitempty"`
	StudyAnchors       map[int]WidgetAnchor  `json:"study_anchors,omitempty"`
	HardwareWidget     bool                  `json:"hardware_widget"`
	HardwareCompact    bool                  `json:"hardware_compact"`
	HardwareShowCPU    bool                  `json:"hardware_show_cpu"`
	HardwareShowRAM    bool                  `json:"hardware_show_ram"`
	HardwareShowGPU    bool                  `json:"hardware_show_gpu"`
	HardwareShowVRAM   bool                  `json:"hardware_show_vram"`
	HardwareShowSSD    bool                  `json:"hardware_show_ssd"`
	HardwareShowTemps  bool                  `json:"hardware_show_temps"`
	HardwarePollSec    int                   `json:"hardware_poll_sec"`
	HardwareWidgetX    int                   `json:"hardware_widget_x"` // -1 = auto
	HardwarePeerX      map[int]int           `json:"hardware_peer_x,omitempty"`
	HardwarePosPreset  string                `json:"hardware_pos_preset,omitempty"`
	HardwareAnchors    map[int]WidgetAnchor  `json:"hardware_anchors,omitempty"`
	OnboardingDone     bool              `json:"onboarding_done"`        // true once first-run gesture tips are dismissed
	AutoHideOfflineMin int               `json:"auto_hide_offline_min"` // 0 = disabled, >0 = hide offline/sleeping after N min
	DeviceOrder        []string          `json:"device_order,omitempty"`
	CustomNames        map[string]string `json:"custom_names"`
	CustomIcons        map[string]string `json:"custom_icons,omitempty"`  // device ID -> DeviceType override
	CustomBrands       map[string]string `json:"custom_brands,omitempty"` // device ID -> BrandID override ("none" = hide)
	DeviceLinks        map[string]string `json:"device_links,omitempty"`  // alias ID -> canonical primary ID
	HiddenIDs          map[string]bool   `json:"hidden_ids"`
	BarExcludedIDs     map[string]bool   `json:"bar_excluded_ids"`
	AlertOverrides     map[string]int    `json:"alert_overrides,omitempty"` // -1 = disabled for device, >0 = custom %
}

type Store struct {
	mu       sync.RWMutex
	saveMu   sync.Mutex
	dir      string
	path     string
	cfg      Config
	firstRun bool
}

func Default() Config {
	return Config{
		Language:           "auto",
		Theme:              "auto",
		TaskbarStyle:       "auto",
		PollIntervalSec:    15,
		LowBatteryAlert:    true,
		LowBatteryPercent:  20,
		FullChargeAlert:    true,
		GameModeSilence:    true,
		AutoCheckUpdates:   true,
		ShowSystemBattery:  true,
		TaskbarWidget:      true,
		TaskbarCompact:     false,
		TaskbarHideLogo:    false,
		TaskbarBrandBadge:  false,
		TaskbarMonitor:     "primary",
		TaskbarWidgetX:     -1,
		TaskbarPeerX:       map[int]int{},
		TaskbarAnchors:     map[int]WidgetAnchor{},
		TaskbarLocked:      false,
		TaskbarProfile:     "full",
		MediaWidget:        true,
		MediaCompact:       false,
		MediaAutoHide:      true,
		MediaVinylMode:     false,
		MediaAudioBattery:  true,
		MediaShowMicBadge:  true,
		MediaWidgetX:         -1,
		MediaPeerX:           map[int]int{},
		MediaAnchors:         map[int]WidgetAnchor{},
		MediaFavoriteOutputs: map[string]bool{},
		MediaHiddenOutputs:   map[string]bool{},
		StudyWidget:        true,
		StudyCompact:       false,
		StudyPreset:        "classic",
		StudyFocusMin:      25,
		StudyShortBreakMin: 5,
		StudyLongBreakMin:  15,
		StudyCycles:        4,
		StudyDailyGoal:     4,
		StudyAutoStart:     false,
		StudySound:         true,
		StudyDND:           true,
		StudyMuteMic:       false,
		StudyAmbientMode:   "off",
		StudyAmbientVolume: 35,
		StudyAutoMedia:     false,
		StudyFocusDucking:  false,
		DevMode:            false,
		GitHubEnabled:      false,
		GitHubPollMin:      10,
		GitHubShowInBar:    true,
		GitHubWidget:       true,
		GitHubCompact:      false,
		GitHubWidgetX:      -1,
		GitHubPeerX:        map[int]int{},
		GitHubAnchors:      map[int]WidgetAnchor{},
		StudyWidgetX:       -1,
		StudyPeerX:         map[int]int{},
		StudyAnchors:       map[int]WidgetAnchor{},
		HardwareWidget:     true,
		HardwareCompact:    false,
		HardwareShowCPU:    true,
		HardwareShowRAM:    true,
		HardwareShowGPU:    true,
		HardwareShowVRAM:   true,
		HardwareShowSSD:    true,
		HardwareShowTemps:  true,
		HardwarePollSec:    2,
		HardwareWidgetX:    -1,
		HardwarePeerX:      map[int]int{},
		HardwareAnchors:    map[int]WidgetAnchor{},
		OnboardingDone:     true,
		AutoHideOfflineMin: 15,
		CustomNames:        map[string]string{},
		CustomIcons:        map[string]string{},
		CustomBrands:       map[string]string{},
		DeviceLinks:        map[string]string{},
		HiddenIDs:          map[string]bool{},
		BarExcludedIDs:     map[string]bool{},
		AlertOverrides:     map[string]int{},
	}
}

func Load() *Store {
	appData, err := os.UserConfigDir()
	if err != nil || appData == "" {
		appData = "."
	}
	return LoadFromDir(filepath.Join(appData, "Vylt"))
}

// LoadFromDir initializes a Store backed by config.json inside dir.
func LoadFromDir(dir string) *Store {
	_ = os.MkdirAll(dir, 0o755)
	p := filepath.Join(dir, "config.json")

	s := &Store{
		dir:  dir,
		path: p,
		cfg:  Default(),
	}

	if data, err := os.ReadFile(p); err == nil {
		loaded := Default()
		if json.Unmarshal(data, &loaded) == nil {
			if loaded.PollIntervalSec < 5 {
				loaded.PollIntervalSec = 15
			}
			if loaded.LowBatteryPercent <= 0 || loaded.LowBatteryPercent > 50 {
				loaded.LowBatteryPercent = 20
			}
			loaded.Theme = NormalizeThemeID(loaded.Theme)
			loaded.TaskbarStyle = NormalizeTaskbarStyle(loaded.TaskbarStyle)
			loaded.TaskbarProfile = NormalizeTaskbarProfile(loaded.TaskbarProfile)
			if loaded.TaskbarMonitor == "" {
				loaded.TaskbarMonitor = "primary"
			}
			if loaded.TaskbarPeerX == nil {
				loaded.TaskbarPeerX = map[int]int{}
			}
			if loaded.MediaPeerX == nil {
				loaded.MediaPeerX = map[int]int{}
			}
			if loaded.HardwarePeerX == nil {
				loaded.HardwarePeerX = map[int]int{}
			}
			if loaded.TaskbarAnchors == nil {
				loaded.TaskbarAnchors = map[int]WidgetAnchor{}
			}
			if loaded.MediaAnchors == nil {
				loaded.MediaAnchors = map[int]WidgetAnchor{}
			}
			if loaded.MediaFavoriteOutputs == nil {
				loaded.MediaFavoriteOutputs = map[string]bool{}
			}
			if loaded.MediaHiddenOutputs == nil {
				loaded.MediaHiddenOutputs = map[string]bool{}
			}
			if loaded.HardwareAnchors == nil {
				loaded.HardwareAnchors = map[int]WidgetAnchor{}
			}
			if loaded.StudyPeerX == nil {
				loaded.StudyPeerX = map[int]int{}
			}
			if loaded.StudyAnchors == nil {
				loaded.StudyAnchors = map[int]WidgetAnchor{}
			}
			if loaded.GitHubPeerX == nil {
				loaded.GitHubPeerX = map[int]int{}
			}
			if loaded.GitHubAnchors == nil {
				loaded.GitHubAnchors = map[int]WidgetAnchor{}
			}
			if loaded.StudyPreset == "" {
				loaded.StudyPreset = "classic"
			}
			loaded.StudyFocusMin = clampInt(loaded.StudyFocusMin, 5, 120)
			loaded.StudyShortBreakMin = clampInt(loaded.StudyShortBreakMin, 1, 60)
			loaded.StudyLongBreakMin = clampInt(loaded.StudyLongBreakMin, 5, 60)
			loaded.StudyCycles = clampInt(loaded.StudyCycles, 2, 8)
			loaded.StudyDailyGoal = clampInt(loaded.StudyDailyGoal, 1, 16)
			loaded.StudyAmbientMode = NormalizeStudyAmbientMode(loaded.StudyAmbientMode)
			loaded.StudyAmbientVolume = clampInt(loaded.StudyAmbientVolume, 0, 100)
			loaded.GitHubUsername = strings.TrimSpace(loaded.GitHubUsername)
			loaded.GitHubPollMin = clampInt(loaded.GitHubPollMin, 5, 60)
			if loaded.HardwarePollSec < 1 || loaded.HardwarePollSec > 10 {
				loaded.HardwarePollSec = 2
			}
			if loaded.CustomNames == nil {
				loaded.CustomNames = map[string]string{}
			}
			if loaded.CustomIcons == nil {
				loaded.CustomIcons = map[string]string{}
			}
			if loaded.CustomBrands == nil {
				loaded.CustomBrands = map[string]string{}
			}
			if loaded.DeviceLinks == nil {
				loaded.DeviceLinks = map[string]string{}
			}
			if loaded.HiddenIDs == nil {
				loaded.HiddenIDs = map[string]bool{}
			}
			if loaded.BarExcludedIDs == nil {
				loaded.BarExcludedIDs = map[string]bool{}
			}
			if loaded.AlertOverrides == nil {
				loaded.AlertOverrides = map[string]int{}
			}
			s.cfg = loaded
		}
	} else if errors.Is(err, os.ErrNotExist) {
		s.firstRun = true
		s.cfg.OnboardingDone = false
		_ = s.Save()
	}

	return s
}

// IsFirstRun reports whether config.json was freshly created on this launch.
func (s *Store) IsFirstRun() bool {
	if s == nil {
		return false
	}
	return s.firstRun
}

func (s *Store) Dir() string {
	return s.dir
}

func (s *Store) Path() string {
	return s.path
}

func cloneIntMap(m map[int]int) map[int]int {
	if len(m) == 0 {
		return map[int]int{}
	}
	return maps.Clone(m)
}

func cloneAnchorMap(m map[int]WidgetAnchor) map[int]WidgetAnchor {
	if len(m) == 0 {
		return map[int]WidgetAnchor{}
	}
	return maps.Clone(m)
}

func cloneStringMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return map[string]string{}
	}
	return maps.Clone(m)
}

func cloneBoolMap(m map[string]bool) map[string]bool {
	if len(m) == 0 {
		return map[string]bool{}
	}
	return maps.Clone(m)
}

func cloneStringIntMap(m map[string]int) map[string]int {
	if len(m) == 0 {
		return map[string]int{}
	}
	return maps.Clone(m)
}

func cloneConfig(c Config) Config {
	c.TaskbarPeerX = cloneIntMap(c.TaskbarPeerX)
	c.TaskbarAnchors = cloneAnchorMap(c.TaskbarAnchors)
	c.MediaPeerX = cloneIntMap(c.MediaPeerX)
	c.MediaAnchors = cloneAnchorMap(c.MediaAnchors)
	c.MediaFavoriteOutputs = cloneBoolMap(c.MediaFavoriteOutputs)
	c.MediaHiddenOutputs = cloneBoolMap(c.MediaHiddenOutputs)
	c.HardwarePeerX = cloneIntMap(c.HardwarePeerX)
	c.HardwareAnchors = cloneAnchorMap(c.HardwareAnchors)
	c.StudyPeerX = cloneIntMap(c.StudyPeerX)
	c.StudyAnchors = cloneAnchorMap(c.StudyAnchors)
	c.GitHubPeerX = cloneIntMap(c.GitHubPeerX)
	c.GitHubAnchors = cloneAnchorMap(c.GitHubAnchors)
	c.DeviceOrder = slices.Clone(c.DeviceOrder)
	c.CustomNames = cloneStringMap(c.CustomNames)
	c.CustomIcons = cloneStringMap(c.CustomIcons)
	c.CustomBrands = cloneStringMap(c.CustomBrands)
	c.DeviceLinks = cloneStringMap(c.DeviceLinks)
	c.HiddenIDs = cloneBoolMap(c.HiddenIDs)
	c.BarExcludedIDs = cloneBoolMap(c.BarExcludedIDs)
	c.AlertOverrides = cloneStringIntMap(c.AlertOverrides)
	return c
}

// Get returns a concurrency-safe deep copy of the current Config.
func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneConfig(s.cfg)
}

func (s *Store) SetLanguage(lang string) error {
	s.mu.Lock()
	s.cfg.Language = lang
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetPollIntervalSec(sec int) error {
	if sec < 5 {
		sec = 5
	}
	if sec > 120 {
		sec = 120
	}
	s.mu.Lock()
	s.cfg.PollIntervalSec = sec
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetLowBatteryPercent(pct int) error {
	if pct < 5 {
		pct = 5
	}
	if pct > 50 {
		pct = 50
	}
	s.mu.Lock()
	s.cfg.LowBatteryPercent = pct
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetShowSystemBattery(show bool) error {
	s.mu.Lock()
	s.cfg.ShowSystemBattery = show
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetLowBatteryAlert(enabled bool) error {
	s.mu.Lock()
	s.cfg.LowBatteryAlert = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetFullChargeAlert(enabled bool) error {
	s.mu.Lock()
	s.cfg.FullChargeAlert = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetTaskbarWidget(enabled bool) error {
	s.mu.Lock()
	s.cfg.TaskbarWidget = enabled
	s.mu.Unlock()
	return s.Save()
}

type widgetKind uint8

const (
	widgetBattery widgetKind = iota
	widgetMedia
	widgetHardware
	widgetStudy
	widgetGitHub
)

type widgetLayoutRefs struct {
	x       *int
	peerX   *map[int]int
	anchors *map[int]WidgetAnchor
	preset  *string
}

func (s *Store) widgetLayoutLocked(k widgetKind) widgetLayoutRefs {
	switch k {
	case widgetMedia:
		return widgetLayoutRefs{
			x:       &s.cfg.MediaWidgetX,
			peerX:   &s.cfg.MediaPeerX,
			anchors: &s.cfg.MediaAnchors,
			preset:  &s.cfg.MediaPosPreset,
		}
	case widgetHardware:
		return widgetLayoutRefs{
			x:       &s.cfg.HardwareWidgetX,
			peerX:   &s.cfg.HardwarePeerX,
			anchors: &s.cfg.HardwareAnchors,
			preset:  &s.cfg.HardwarePosPreset,
		}
	case widgetStudy:
		return widgetLayoutRefs{
			x:       &s.cfg.StudyWidgetX,
			peerX:   &s.cfg.StudyPeerX,
			anchors: &s.cfg.StudyAnchors,
			preset:  &s.cfg.StudyPosPreset,
		}
	case widgetGitHub:
		return widgetLayoutRefs{
			x:       &s.cfg.GitHubWidgetX,
			peerX:   &s.cfg.GitHubPeerX,
			anchors: &s.cfg.GitHubAnchors,
			preset:  &s.cfg.GitHubPosPreset,
		}
	default:
		return widgetLayoutRefs{
			x:       &s.cfg.TaskbarWidgetX,
			peerX:   &s.cfg.TaskbarPeerX,
			anchors: &s.cfg.TaskbarAnchors,
			preset:  &s.cfg.TaskbarPosPreset,
		}
	}
}

func (s *Store) setWidgetX(k widgetKind, x int) error {
	s.mu.Lock()
	r := s.widgetLayoutLocked(k)
	*r.x = x
	if x < 0 {
		*r.peerX = map[int]int{}
		*r.anchors = map[int]WidgetAnchor{}
		*r.preset = ""
	}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) widgetAnchorFor(k widgetKind, targetIdx int) (WidgetAnchor, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if targetIdx <= 0 {
		targetIdx = 1
	}
	r := s.widgetLayoutLocked(k)
	a, ok := (*r.anchors)[targetIdx]
	return a, ok && (a.Side == "left" || a.Side == "right")
}

func (s *Store) setWidgetAnchorFor(k widgetKind, targetIdx int, a WidgetAnchor) error {
	if targetIdx <= 0 {
		targetIdx = 1
	}
	s.mu.Lock()
	r := s.widgetLayoutLocked(k)
	if *r.anchors == nil {
		*r.anchors = map[int]WidgetAnchor{}
	}
	(*r.anchors)[targetIdx] = a
	*r.preset = ""
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) setWidgetPosPreset(k widgetKind, preset string) error {
	preset = normalizePosPreset(preset)
	s.mu.Lock()
	r := s.widgetLayoutLocked(k)
	*r.preset = preset
	*r.x = -1
	*r.peerX = map[int]int{}
	*r.anchors = map[int]WidgetAnchor{}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) widgetXFor(k widgetKind, targetIdx int, isPrimary bool) (int, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r := s.widgetLayoutLocked(k)
	if isPrimary || targetIdx <= 1 {
		return *r.x, *r.x >= 0
	}
	x, ok := (*r.peerX)[targetIdx]
	return x, ok
}

func (s *Store) setWidgetXFor(k widgetKind, targetIdx int, isPrimary bool, x int) error {
	s.mu.Lock()
	r := s.widgetLayoutLocked(k)
	if isPrimary || targetIdx <= 1 {
		*r.x = x
	} else {
		if *r.peerX == nil {
			*r.peerX = map[int]int{}
		}
		(*r.peerX)[targetIdx] = x
	}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) hasCustomWidgetPos(k widgetKind) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r := s.widgetLayoutLocked(k)
	return *r.x >= 0 || len(*r.peerX) > 0 || len(*r.anchors) > 0 || *r.preset != ""
}

func normalizePosPreset(p string) string {
	switch p {
	case "left", "right":
		return p
	default:
		return ""
	}
}

func (s *Store) SetTaskbarWidgetX(x int) error { return s.setWidgetX(widgetBattery, x) }
func (s *Store) TaskbarAnchorFor(targetIdx int) (WidgetAnchor, bool) {
	return s.widgetAnchorFor(widgetBattery, targetIdx)
}
func (s *Store) SetTaskbarAnchorFor(targetIdx int, a WidgetAnchor) error {
	return s.setWidgetAnchorFor(widgetBattery, targetIdx, a)
}
func (s *Store) SetTaskbarPosPreset(preset string) error {
	return s.setWidgetPosPreset(widgetBattery, preset)
}
func (s *Store) TaskbarWidgetXFor(targetIdx int, isPrimary bool) (int, bool) {
	return s.widgetXFor(widgetBattery, targetIdx, isPrimary)
}
func (s *Store) SetTaskbarWidgetXFor(targetIdx int, isPrimary bool, x int) error {
	return s.setWidgetXFor(widgetBattery, targetIdx, isPrimary, x)
}
func (s *Store) HasCustomTaskbarPos() bool { return s.hasCustomWidgetPos(widgetBattery) }

func (s *Store) SetTaskbarLocked(locked bool) error {
	s.mu.Lock()
	s.cfg.TaskbarLocked = locked
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetOnboardingDone(done bool) error {
	s.mu.Lock()
	s.cfg.OnboardingDone = done
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetTaskbarCompact(compact bool) error {
	s.mu.Lock()
	s.cfg.TaskbarCompact = compact
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetTaskbarHideLogo(hide bool) error {
	s.mu.Lock()
	s.cfg.TaskbarHideLogo = hide
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetTaskbarBrandBadge(enabled bool) error {
	s.mu.Lock()
	s.cfg.TaskbarBrandBadge = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetMediaWidget(enabled bool) error {
	s.mu.Lock()
	s.cfg.MediaWidget = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetMediaCompact(compact bool) error {
	s.mu.Lock()
	s.cfg.MediaCompact = compact
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetMediaAutoHide(enabled bool) error {
	s.mu.Lock()
	s.cfg.MediaAutoHide = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetMediaVinylMode(enabled bool) error {
	s.mu.Lock()
	s.cfg.MediaVinylMode = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetMediaAudioBattery(enabled bool) error {
	s.mu.Lock()
	s.cfg.MediaAudioBattery = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetMediaShowMicBadge(enabled bool) error {
	s.mu.Lock()
	s.cfg.MediaShowMicBadge = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHotkeyMicMute(combo string) error {
	s.mu.Lock()
	s.cfg.HotkeyMicMute = combo
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHotkeyCycleOutput(combo string) error {
	s.mu.Lock()
	s.cfg.HotkeyCycleOutput = combo
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHotkeyCycleInput(combo string) error {
	s.mu.Lock()
	s.cfg.HotkeyCycleInput = combo
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHotkeyOpenMedia(combo string) error {
	s.mu.Lock()
	s.cfg.HotkeyOpenMedia = combo
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHotkeyPomodoro(combo string) error {
	s.mu.Lock()
	s.cfg.HotkeyPomodoro = combo
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHotkeyOpenStudy(combo string) error {
	s.mu.Lock()
	s.cfg.HotkeyOpenStudy = combo
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHotkeyStudyDND(combo string) error {
	s.mu.Lock()
	s.cfg.HotkeyStudyDND = combo
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHotkeyCycleProfile(combo string) error {
	s.mu.Lock()
	s.cfg.HotkeyCycleProfile = combo
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) HotkeyFor(slot string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	switch slot {
	case "mic_mute":
		return s.cfg.HotkeyMicMute
	case "cycle_output":
		return s.cfg.HotkeyCycleOutput
	case "cycle_input":
		return s.cfg.HotkeyCycleInput
	case "open_media":
		return s.cfg.HotkeyOpenMedia
	case "pomodoro":
		return s.cfg.HotkeyPomodoro
	case "open_study":
		return s.cfg.HotkeyOpenStudy
	case "study_dnd":
		return s.cfg.HotkeyStudyDND
	case "cycle_profile":
		return s.cfg.HotkeyCycleProfile
	default:
		return ""
	}
}

func (s *Store) SetHotkeyFor(slot, combo string) error {
	switch slot {
	case "mic_mute":
		return s.SetHotkeyMicMute(combo)
	case "cycle_output":
		return s.SetHotkeyCycleOutput(combo)
	case "cycle_input":
		return s.SetHotkeyCycleInput(combo)
	case "open_media":
		return s.SetHotkeyOpenMedia(combo)
	case "pomodoro":
		return s.SetHotkeyPomodoro(combo)
	case "open_study":
		return s.SetHotkeyOpenStudy(combo)
	case "study_dnd":
		return s.SetHotkeyStudyDND(combo)
	case "cycle_profile":
		return s.SetHotkeyCycleProfile(combo)
	default:
		return nil
	}
}

func (s *Store) SetMediaWidgetX(x int) error { return s.setWidgetX(widgetMedia, x) }
func (s *Store) MediaAnchorFor(targetIdx int) (WidgetAnchor, bool) {
	return s.widgetAnchorFor(widgetMedia, targetIdx)
}
func (s *Store) SetMediaAnchorFor(targetIdx int, a WidgetAnchor) error {
	return s.setWidgetAnchorFor(widgetMedia, targetIdx, a)
}
func (s *Store) SetMediaPosPreset(preset string) error {
	return s.setWidgetPosPreset(widgetMedia, preset)
}
func (s *Store) MediaWidgetXFor(targetIdx int, isPrimary bool) (int, bool) {
	return s.widgetXFor(widgetMedia, targetIdx, isPrimary)
}
func (s *Store) SetMediaWidgetXFor(targetIdx int, isPrimary bool, x int) error {
	return s.setWidgetXFor(widgetMedia, targetIdx, isPrimary, x)
}
func (s *Store) HasCustomMediaPos() bool { return s.hasCustomWidgetPos(widgetMedia) }

func (s *Store) SetHardwareWidget(enabled bool) error {
	s.mu.Lock()
	s.cfg.HardwareWidget = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHardwareCompact(compact bool) error {
	s.mu.Lock()
	s.cfg.HardwareCompact = compact
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHardwareShowCPU(show bool) error {
	s.mu.Lock()
	s.cfg.HardwareShowCPU = show
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHardwareShowRAM(show bool) error {
	s.mu.Lock()
	s.cfg.HardwareShowRAM = show
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHardwareShowGPU(show bool) error {
	s.mu.Lock()
	s.cfg.HardwareShowGPU = show
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHardwareShowVRAM(show bool) error {
	s.mu.Lock()
	s.cfg.HardwareShowVRAM = show
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHardwareShowSSD(show bool) error {
	s.mu.Lock()
	s.cfg.HardwareShowSSD = show
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHardwareShowTemps(show bool) error {
	s.mu.Lock()
	s.cfg.HardwareShowTemps = show
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHardwarePollSec(sec int) error {
	if sec < 1 {
		sec = 1
	}
	if sec > 10 {
		sec = 10
	}
	s.mu.Lock()
	s.cfg.HardwarePollSec = sec
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHardwareWidgetX(x int) error { return s.setWidgetX(widgetHardware, x) }
func (s *Store) HardwareAnchorFor(targetIdx int) (WidgetAnchor, bool) {
	return s.widgetAnchorFor(widgetHardware, targetIdx)
}
func (s *Store) SetHardwareAnchorFor(targetIdx int, a WidgetAnchor) error {
	return s.setWidgetAnchorFor(widgetHardware, targetIdx, a)
}
func (s *Store) SetHardwarePosPreset(preset string) error {
	return s.setWidgetPosPreset(widgetHardware, preset)
}
func (s *Store) HardwareWidgetXFor(targetIdx int, isPrimary bool) (int, bool) {
	return s.widgetXFor(widgetHardware, targetIdx, isPrimary)
}
func (s *Store) SetHardwareWidgetXFor(targetIdx int, isPrimary bool, x int) error {
	return s.setWidgetXFor(widgetHardware, targetIdx, isPrimary, x)
}
func (s *Store) HasCustomHardwarePos() bool { return s.hasCustomWidgetPos(widgetHardware) }

func clampInt(v, minV, maxV int) int {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func (s *Store) SetStudyWidget(enabled bool) error {
	s.mu.Lock()
	s.cfg.StudyWidget = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetStudyCompact(compact bool) error {
	s.mu.Lock()
	s.cfg.StudyCompact = compact
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetStudyPreset(preset string, focusMin, shortMin, longMin, cycles int) error {
	if preset == "" {
		preset = "classic"
	}
	s.mu.Lock()
	s.cfg.StudyPreset = preset
	s.cfg.StudyFocusMin = clampInt(focusMin, 5, 120)
	s.cfg.StudyShortBreakMin = clampInt(shortMin, 1, 60)
	s.cfg.StudyLongBreakMin = clampInt(longMin, 5, 60)
	s.cfg.StudyCycles = clampInt(cycles, 2, 8)
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetStudyDailyGoal(goal int) error {
	s.mu.Lock()
	s.cfg.StudyDailyGoal = clampInt(goal, 1, 16)
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetStudyAutoStart(enabled bool) error {
	s.mu.Lock()
	s.cfg.StudyAutoStart = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetStudySound(enabled bool) error {
	s.mu.Lock()
	s.cfg.StudySound = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetStudyDND(enabled bool) error {
	s.mu.Lock()
	s.cfg.StudyDND = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetStudyMuteMic(enabled bool) error {
	s.mu.Lock()
	s.cfg.StudyMuteMic = enabled
	s.mu.Unlock()
	return s.Save()
}

// NormalizeStudyAmbientMode maps ambient sound modes to "off", "brown", "pink", or "rain".
func NormalizeStudyAmbientMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "off", "brown", "pink", "rain":
		return strings.ToLower(strings.TrimSpace(mode))
	default:
		return "off"
	}
}

func (s *Store) SetStudyAmbient(mode string, volume int) error {
	mode = NormalizeStudyAmbientMode(mode)
	volume = clampInt(volume, 0, 100)
	s.mu.Lock()
	s.cfg.StudyAmbientMode = mode
	s.cfg.StudyAmbientVolume = volume
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetStudyAutoMedia(enabled bool) error {
	s.mu.Lock()
	s.cfg.StudyAutoMedia = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetStudyFocusDucking(enabled bool) error {
	s.mu.Lock()
	s.cfg.StudyFocusDucking = enabled
	s.mu.Unlock()
	return s.Save()
}

// NormalizeTaskbarProfile maps taskbar profile names to "full", "study", "dev", "game", or "custom".
func NormalizeTaskbarProfile(profile string) string {
	switch strings.ToLower(strings.TrimSpace(profile)) {
	case "full", "study", "dev", "game", "custom":
		return strings.ToLower(strings.TrimSpace(profile))
	default:
		return "full"
	}
}

func (s *Store) applyTaskbarProfileLocked(profile string) string {
	p := NormalizeTaskbarProfile(profile)
	switch p {
	case "study":
		s.cfg.TaskbarWidget = false
		s.cfg.MediaWidget = true
		s.cfg.HardwareWidget = false
		s.cfg.StudyWidget = true
		s.cfg.GitHubWidget = false
		s.cfg.TaskbarProfile = "study"
	case "dev":
		s.cfg.DevMode = true
		s.cfg.TaskbarWidget = false
		s.cfg.MediaWidget = true
		s.cfg.HardwareWidget = false
		s.cfg.StudyWidget = true
		s.cfg.GitHubWidget = true
		s.cfg.TaskbarProfile = "dev"
	case "game":
		s.cfg.TaskbarWidget = true
		s.cfg.MediaWidget = false
		s.cfg.HardwareWidget = true
		s.cfg.StudyWidget = false
		s.cfg.GitHubWidget = false
		s.cfg.TaskbarProfile = "game"
	case "custom":
		s.cfg.TaskbarProfile = "custom"
	default:
		s.cfg.TaskbarWidget = true
		s.cfg.MediaWidget = true
		s.cfg.HardwareWidget = true
		s.cfg.StudyWidget = true
		s.cfg.GitHubWidget = s.cfg.DevMode
		s.cfg.TaskbarProfile = "full"
	}
	return s.cfg.TaskbarProfile
}

// ApplyTaskbarProfile applies a named taskbar widget layout profile ("full", "study", "dev", "game", or "custom").
func (s *Store) ApplyTaskbarProfile(profile string) error {
	s.mu.Lock()
	s.applyTaskbarProfileLocked(profile)
	s.mu.Unlock()
	return s.Save()
}

// CycleTaskbarProfile cycles through "full" -> "study" -> ("dev" when DevMode) -> "game" -> "full"
// (and transitions from "custom" to "study"), applying and persisting the new profile.
func (s *Store) CycleTaskbarProfile() (string, error) {
	s.mu.Lock()
	var next string
	switch NormalizeTaskbarProfile(s.cfg.TaskbarProfile) {
	case "full":
		next = "study"
	case "study":
		if s.cfg.DevMode {
			next = "dev"
		} else {
			next = "game"
		}
	case "dev":
		next = "game"
	case "game":
		next = "full"
	default:
		next = "study"
	}
	applied := s.applyTaskbarProfileLocked(next)
	s.mu.Unlock()
	return applied, s.Save()
}

func (s *Store) SetDevMode(enabled bool) error {
	s.mu.Lock()
	s.cfg.DevMode = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetGitHubEnabled(enabled bool) error {
	s.mu.Lock()
	s.cfg.GitHubEnabled = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetGitHubUsername(username string) error {
	s.mu.Lock()
	s.cfg.GitHubUsername = strings.TrimSpace(username)
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetGitHubTokenEnc(tokenEnc string) error {
	s.mu.Lock()
	s.cfg.GitHubTokenEnc = tokenEnc
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetGitHubPollMin(mins int) error {
	s.mu.Lock()
	s.cfg.GitHubPollMin = clampInt(mins, 5, 60)
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetGitHubShowInBar(show bool) error {
	s.mu.Lock()
	s.cfg.GitHubShowInBar = show
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetGitHubWidget(enabled bool) error {
	s.mu.Lock()
	s.cfg.GitHubWidget = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetGitHubCompact(compact bool) error {
	s.mu.Lock()
	s.cfg.GitHubCompact = compact
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetGitHubWidgetX(x int) error { return s.setWidgetX(widgetGitHub, x) }

func (s *Store) GitHubPeerX(targetIdx int) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if x, ok := s.cfg.GitHubPeerX[targetIdx]; ok {
		return x
	}
	return -1
}

func (s *Store) SetGitHubPeerX(targetIdx, x int) error {
	s.mu.Lock()
	if s.cfg.GitHubPeerX == nil {
		s.cfg.GitHubPeerX = map[int]int{}
	}
	if x < 0 {
		delete(s.cfg.GitHubPeerX, targetIdx)
	} else {
		s.cfg.GitHubPeerX[targetIdx] = x
	}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) GitHubAnchor(targetIdx int) (WidgetAnchor, bool) {
	return s.widgetAnchorFor(widgetGitHub, targetIdx)
}

func (s *Store) SetGitHubAnchor(targetIdx int, a WidgetAnchor) error {
	return s.setWidgetAnchorFor(widgetGitHub, targetIdx, a)
}

func (s *Store) GitHubAnchorFor(targetIdx int) (WidgetAnchor, bool) {
	return s.widgetAnchorFor(widgetGitHub, targetIdx)
}

func (s *Store) SetGitHubAnchorFor(targetIdx int, a WidgetAnchor) error {
	return s.setWidgetAnchorFor(widgetGitHub, targetIdx, a)
}

func (s *Store) GitHubWidgetXFor(targetIdx int, isPrimary bool) (int, bool) {
	return s.widgetXFor(widgetGitHub, targetIdx, isPrimary)
}

func (s *Store) SetGitHubWidgetXFor(targetIdx int, isPrimary bool, x int) error {
	return s.setWidgetXFor(widgetGitHub, targetIdx, isPrimary, x)
}

func (s *Store) SetGitHubPosPreset(preset string) error {
	return s.setWidgetPosPreset(widgetGitHub, preset)
}

func (s *Store) ResetGitHubWidgetPos() error { return s.setWidgetX(widgetGitHub, -1) }
func (s *Store) HasCustomGitHubPos() bool    { return s.hasCustomWidgetPos(widgetGitHub) }

func (s *Store) SetStudyWidgetX(x int) error { return s.setWidgetX(widgetStudy, x) }

func (s *Store) StudyPeerX(targetIdx int) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if x, ok := s.cfg.StudyPeerX[targetIdx]; ok {
		return x
	}
	return -1
}

func (s *Store) SetStudyPeerX(targetIdx, x int) error {
	s.mu.Lock()
	if s.cfg.StudyPeerX == nil {
		s.cfg.StudyPeerX = map[int]int{}
	}
	if x < 0 {
		delete(s.cfg.StudyPeerX, targetIdx)
	} else {
		s.cfg.StudyPeerX[targetIdx] = x
	}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) StudyAnchor(targetIdx int) (WidgetAnchor, bool) {
	return s.widgetAnchorFor(widgetStudy, targetIdx)
}

func (s *Store) SetStudyAnchor(targetIdx int, a WidgetAnchor) error {
	return s.setWidgetAnchorFor(widgetStudy, targetIdx, a)
}

func (s *Store) StudyAnchorFor(targetIdx int) (WidgetAnchor, bool) {
	return s.widgetAnchorFor(widgetStudy, targetIdx)
}

func (s *Store) SetStudyAnchorFor(targetIdx int, a WidgetAnchor) error {
	return s.setWidgetAnchorFor(widgetStudy, targetIdx, a)
}

func (s *Store) SetStudyPosPreset(preset string) error {
	return s.setWidgetPosPreset(widgetStudy, preset)
}

func (s *Store) StudyWidgetXFor(targetIdx int, isPrimary bool) (int, bool) {
	return s.widgetXFor(widgetStudy, targetIdx, isPrimary)
}

func (s *Store) SetStudyWidgetXFor(targetIdx int, isPrimary bool, x int) error {
	return s.setWidgetXFor(widgetStudy, targetIdx, isPrimary, x)
}

func (s *Store) ResetStudyWidgetPos() error { return s.setWidgetX(widgetStudy, -1) }
func (s *Store) HasCustomStudyPos() bool    { return s.hasCustomWidgetPos(widgetStudy) }

func (s *Store) SetAutoHideOfflineMin(mins int) error {
	s.mu.Lock()
	s.cfg.AutoHideOfflineMin = mins
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetDeviceOrder(order []string) error {
	s.mu.Lock()
	cp := make([]string, len(order))
	copy(cp, order)
	s.cfg.DeviceOrder = cp
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetCustomName(id, name string) error {
	s.mu.Lock()
	if name == "" {
		delete(s.cfg.CustomNames, id)
	} else {
		s.cfg.CustomNames[id] = name
	}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetHidden(id string, hidden bool) error {
	s.mu.Lock()
	if hidden {
		s.cfg.HiddenIDs[id] = true
	} else {
		delete(s.cfg.HiddenIDs, id)
	}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) UnhideAll() error {
	s.mu.Lock()
	s.cfg.HiddenIDs = map[string]bool{}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) HiddenCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.cfg.HiddenIDs)
}

func (s *Store) IsShownOnBar(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return !s.cfg.BarExcludedIDs[id]
}

func (s *Store) SetShownOnBar(id string, shown bool) error {
	s.mu.Lock()
	if shown {
		delete(s.cfg.BarExcludedIDs, id)
	} else {
		s.cfg.BarExcludedIDs[id] = true
	}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetAutoCheckUpdates(enabled bool) error {
	s.mu.Lock()
	s.cfg.AutoCheckUpdates = enabled
	s.mu.Unlock()
	return s.Save()
}

// EffectiveAlertThreshold returns the active low-battery alert threshold for a device,
// or -1 if alerts are disabled globally or muted for this device.
func (s *Store) EffectiveAlertThreshold(id string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if ov, ok := s.cfg.AlertOverrides[id]; ok {
		return ov
	}
	if !s.cfg.LowBatteryAlert {
		return -1
	}
	return s.cfg.LowBatteryPercent
}

func (s *Store) IsAlertMuted(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ov, ok := s.cfg.AlertOverrides[id]
	return ok && ov < 0
}

// SetAlertOverride sets a per-device threshold (-1 = muted, >0 = custom %, 0 = clear override).
func (s *Store) SetAlertOverride(id string, threshold int) error {
	s.mu.Lock()
	if s.cfg.AlertOverrides == nil {
		s.cfg.AlertOverrides = map[string]int{}
	}
	if threshold == 0 {
		delete(s.cfg.AlertOverrides, id)
	} else {
		s.cfg.AlertOverrides[id] = threshold
	}
	s.mu.Unlock()
	return s.Save()
}

// NormalizeThemeID maps theme preferences to "auto", "dark", or "light".
func NormalizeThemeID(theme string) string {
	switch theme {
	case "dark", "light", "auto":
		return theme
	default:
		return "auto"
	}
}

// NormalizeTaskbarStyle maps transparent taskbar surface preferences to "auto", "transparent", or "glass".
func NormalizeTaskbarStyle(style string) string {
	switch style {
	case "transparent", "glass", "auto":
		return style
	default:
		return "auto"
	}
}

func (s *Store) SetTheme(theme string) error {
	theme = NormalizeThemeID(theme)
	s.mu.Lock()
	s.cfg.Theme = theme
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetTaskbarStyle(style string) error {
	style = NormalizeTaskbarStyle(style)
	s.mu.Lock()
	s.cfg.TaskbarStyle = style
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetTaskbarMonitor(mon string) error {
	if mon == "" {
		mon = "primary"
	}
	s.mu.Lock()
	s.cfg.TaskbarMonitor = mon
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetGameModeSilence(enabled bool) error {
	s.mu.Lock()
	s.cfg.GameModeSilence = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) CustomBrand(id string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.CustomBrands[id]
}

func (s *Store) SetCustomBrand(id, brand string) error {
	s.mu.Lock()
	if s.cfg.CustomBrands == nil {
		s.cfg.CustomBrands = map[string]string{}
	}
	if brand == "" {
		delete(s.cfg.CustomBrands, id)
	} else {
		s.cfg.CustomBrands[id] = brand
	}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) CustomIcon(id string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.CustomIcons[id]
}

func (s *Store) SetCustomIcon(id, iconType string) error {
	s.mu.Lock()
	if s.cfg.CustomIcons == nil {
		s.cfg.CustomIcons = map[string]string{}
	}
	if iconType == "" {
		delete(s.cfg.CustomIcons, id)
	} else {
		s.cfg.CustomIcons[id] = iconType
	}
	s.mu.Unlock()
	return s.Save()
}

// ResolveCanonicalID follows DeviceLinks to map a secondary transport ID (e.g., Bluetooth)
// to its linked primary physical device ID (e.g., 2.4 GHz dongle).
func (s *Store) ResolveCanonicalID(id string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cur := id
	for i := 0; i < 8; i++ {
		next, ok := s.cfg.DeviceLinks[cur]
		if !ok || next == "" || next == cur {
			break
		}
		cur = next
	}
	return cur
}

// LinkDevice binds aliasID to primaryID so both transports merge into one physical device.
func (s *Store) LinkDevice(aliasID, primaryID string) error {
	if aliasID == "" || primaryID == "" || aliasID == primaryID {
		return nil
	}
	s.mu.Lock()
	if s.cfg.DeviceLinks == nil {
		s.cfg.DeviceLinks = map[string]string{}
	}
	// Resolve primaryID to root so we don't create chains or cycles
	root := primaryID
	for i := 0; i < 8; i++ {
		next, ok := s.cfg.DeviceLinks[root]
		if !ok || next == "" || next == root {
			break
		}
		root = next
	}
	if root == aliasID {
		s.mu.Unlock()
		return nil
	}
	s.cfg.DeviceLinks[aliasID] = root
	// Re-point any existing aliases that pointed to aliasID directly to root
	for k, v := range s.cfg.DeviceLinks {
		if v == aliasID {
			s.cfg.DeviceLinks[k] = root
		}
	}
	s.mu.Unlock()
	return s.Save()
}

// UnlinkDevice removes all dual-mode links associated with canonicalID.
func (s *Store) UnlinkDevice(canonicalID string) error {
	s.mu.Lock()
	for k, v := range s.cfg.DeviceLinks {
		if k == canonicalID || v == canonicalID {
			delete(s.cfg.DeviceLinks, k)
		}
	}
	s.mu.Unlock()
	return s.Save()
}

// LinkedAliases returns all secondary IDs currently linked to canonicalID.
func (s *Store) LinkedAliases(canonicalID string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []string
	for k, v := range s.cfg.DeviceLinks {
		if v == canonicalID {
			out = append(out, k)
		}
	}
	return out
}

// ToggleMediaFavoriteOutput toggles whether an audio output ID is pinned/favorited
// (favorited outputs appear first and are prioritized by CycleOutput).
func (s *Store) ToggleMediaFavoriteOutput(id string) (bool, error) {
	if s == nil || id == "" {
		return false, nil
	}
	s.mu.Lock()
	if s.cfg.MediaFavoriteOutputs == nil {
		s.cfg.MediaFavoriteOutputs = map[string]bool{}
	}
	next := !s.cfg.MediaFavoriteOutputs[id]
	if next {
		s.cfg.MediaFavoriteOutputs[id] = true
		if s.cfg.MediaHiddenOutputs != nil {
			delete(s.cfg.MediaHiddenOutputs, id)
		}
	} else {
		delete(s.cfg.MediaFavoriteOutputs, id)
	}
	s.mu.Unlock()
	return next, s.Save()
}

// ToggleMediaHiddenOutput toggles whether an audio output ID is hidden from the outputs list and CycleOutput.
func (s *Store) ToggleMediaHiddenOutput(id string) (bool, error) {
	if s == nil || id == "" {
		return false, nil
	}
	s.mu.Lock()
	if s.cfg.MediaHiddenOutputs == nil {
		s.cfg.MediaHiddenOutputs = map[string]bool{}
	}
	next := !s.cfg.MediaHiddenOutputs[id]
	if next {
		s.cfg.MediaHiddenOutputs[id] = true
		if s.cfg.MediaFavoriteOutputs != nil {
			delete(s.cfg.MediaFavoriteOutputs, id)
		}
	} else {
		delete(s.cfg.MediaHiddenOutputs, id)
	}
	s.mu.Unlock()
	return next, s.Save()
}

// RestoreAllHiddenOutputs unhides every previously hidden audio output.
func (s *Store) RestoreAllHiddenOutputs() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	s.cfg.MediaHiddenOutputs = map[string]bool{}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) Save() error {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	s.mu.RLock()
	data, err := json.MarshalIndent(s.cfg, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	return writeFileAtomic(s.path, data, 0o644)
}

func writeFileAtomic(dst string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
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
	if err := tmp.Sync(); err != nil {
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
