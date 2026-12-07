package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type Config struct {
	Language           string            `json:"language"` // "auto", "pt", "en"
	Theme              string            `json:"theme"`         // "auto", "dark", "light", or thematic ID ("arcade", "pixelquest", "neonmaze", "hyperdash", "voltspark", "bonfire", "starblade", "voxelcraft")
	TaskbarTheme       bool              `json:"taskbar_theme"` // apply thematic styling to the taskbar widget
	TaskbarAnim        bool              `json:"taskbar_anim"`  // animate theme stage on the taskbar widget
	PollIntervalSec    int               `json:"poll_interval_sec"`
	LowBatteryAlert    bool              `json:"low_battery_alert"`
	LowBatteryPercent  int               `json:"low_battery_percent"`
	FullChargeAlert    bool              `json:"full_charge_alert"`
	GameModeSilence    bool              `json:"game_mode_silence"` // silence/defer alerts in fullscreen apps/games
	AutoCheckUpdates   bool              `json:"auto_check_updates"`
	ShowSystemBattery  bool              `json:"show_system_battery"`
	TaskbarWidget      bool              `json:"taskbar_widget"`
	TaskbarCompact     bool              `json:"taskbar_compact"`
	TaskbarMonitor     string            `json:"taskbar_monitor"` // "primary", "all", or "monitor:<idx>"
	TaskbarWidgetX     int               `json:"taskbar_widget_x"` // -1 = auto (left of tray)
	TaskbarPeerX       map[int]int       `json:"taskbar_peer_x,omitempty"` // monitor index (2+) -> custom X
	TaskbarLocked      bool              `json:"taskbar_locked"`           // prevent accidental taskbar widget dragging
	MediaWidget        bool              `json:"media_widget"`
	MediaCompact       bool              `json:"media_compact"`
	MediaAutoHide      bool              `json:"media_auto_hide"`
	MediaWidgetX       int               `json:"media_widget_x"` // -1 = auto (left side of taskbar)
	MediaPeerX         map[int]int       `json:"media_peer_x,omitempty"` // monitor index (2+) -> custom X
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
	dir      string
	path     string
	cfg      Config
	firstRun bool
}

func Default() Config {
	return Config{
		Language:           "auto",
		Theme:              "auto",
		TaskbarTheme:       true,
		TaskbarAnim:        true,
		PollIntervalSec:    15,
		LowBatteryAlert:    true,
		LowBatteryPercent:  20,
		FullChargeAlert:    true,
		GameModeSilence:    true,
		AutoCheckUpdates:   true,
		ShowSystemBattery:  true,
		TaskbarWidget:      true,
		TaskbarCompact:     false,
		TaskbarMonitor:     "primary",
		TaskbarWidgetX:     -1,
		TaskbarPeerX:       map[int]int{},
		TaskbarLocked:      false,
		MediaWidget:        true,
		MediaCompact:       false,
		MediaAutoHide:      true,
		MediaWidgetX:       -1,
		MediaPeerX:         map[int]int{},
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
	dir := filepath.Join(appData, "Vylt")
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
			if loaded.TaskbarMonitor == "" {
				loaded.TaskbarMonitor = "primary"
			}
			if loaded.TaskbarPeerX == nil {
				loaded.TaskbarPeerX = map[int]int{}
			}
			if loaded.MediaPeerX == nil {
				loaded.MediaPeerX = map[int]int{}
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
	} else {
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

func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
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

func (s *Store) SetTaskbarWidgetX(x int) error {
	s.mu.Lock()
	s.cfg.TaskbarWidgetX = x
	if x < 0 {
		s.cfg.TaskbarPeerX = map[int]int{}
	}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) TaskbarWidgetXFor(targetIdx int, isPrimary bool) (int, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if isPrimary || targetIdx <= 1 {
		return s.cfg.TaskbarWidgetX, s.cfg.TaskbarWidgetX >= 0
	}
	x, ok := s.cfg.TaskbarPeerX[targetIdx]
	return x, ok
}

func (s *Store) SetTaskbarWidgetXFor(targetIdx int, isPrimary bool, x int) error {
	s.mu.Lock()
	if isPrimary || targetIdx <= 1 {
		s.cfg.TaskbarWidgetX = x
	} else {
		if s.cfg.TaskbarPeerX == nil {
			s.cfg.TaskbarPeerX = map[int]int{}
		}
		s.cfg.TaskbarPeerX[targetIdx] = x
	}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) HasCustomTaskbarPos() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.TaskbarWidgetX >= 0 || len(s.cfg.TaskbarPeerX) > 0
}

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

func (s *Store) SetMediaWidgetX(x int) error {
	s.mu.Lock()
	s.cfg.MediaWidgetX = x
	if x < 0 {
		s.cfg.MediaPeerX = map[int]int{}
	}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) MediaWidgetXFor(targetIdx int, isPrimary bool) (int, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if isPrimary || targetIdx <= 1 {
		return s.cfg.MediaWidgetX, s.cfg.MediaWidgetX >= 0
	}
	x, ok := s.cfg.MediaPeerX[targetIdx]
	return x, ok
}

func (s *Store) SetMediaWidgetXFor(targetIdx int, isPrimary bool, x int) error {
	s.mu.Lock()
	if isPrimary || targetIdx <= 1 {
		s.cfg.MediaWidgetX = x
	} else {
		if s.cfg.MediaPeerX == nil {
			s.cfg.MediaPeerX = map[int]int{}
		}
		s.cfg.MediaPeerX[targetIdx] = x
	}
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) HasCustomMediaPos() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.MediaWidgetX >= 0 || len(s.cfg.MediaPeerX) > 0
}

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

// NormalizeThemeID maps standard, thematic, and legacy theme IDs to canonical IDs.
func NormalizeThemeID(theme string) string {
	switch theme {
	case "streetfighter", "arcade":
		return "arcade"
	case "mario", "pixelquest":
		return "pixelquest"
	case "pacman", "neonmaze":
		return "neonmaze"
	case "sonic", "hyperdash":
		return "hyperdash"
	case "pokemon", "voltspark":
		return "voltspark"
	case "bonfire":
		return "bonfire"
	case "lightsaber", "starblade":
		return "starblade"
	case "minecraft", "voxelcraft":
		return "voxelcraft"
	case "dark", "light", "auto":
		return theme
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

func (s *Store) SetTaskbarTheme(enabled bool) error {
	s.mu.Lock()
	s.cfg.TaskbarTheme = enabled
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetTaskbarAnim(enabled bool) error {
	s.mu.Lock()
	s.cfg.TaskbarAnim = enabled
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

func (s *Store) Save() error {
	s.mu.RLock()
	data, err := json.MarshalIndent(s.cfg, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o644)
}
