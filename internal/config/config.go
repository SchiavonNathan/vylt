package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type Config struct {
	Language           string            `json:"language"` // "auto", "pt", "en"
	PollIntervalSec    int               `json:"poll_interval_sec"`
	LowBatteryAlert    bool              `json:"low_battery_alert"`
	LowBatteryPercent  int               `json:"low_battery_percent"`
	FullChargeAlert    bool              `json:"full_charge_alert"`
	AutoCheckUpdates   bool              `json:"auto_check_updates"`
	ShowSystemBattery  bool              `json:"show_system_battery"`
	TaskbarWidget      bool              `json:"taskbar_widget"`
	TaskbarCompact     bool              `json:"taskbar_compact"`
	TaskbarWidgetX     int               `json:"taskbar_widget_x"`      // -1 = auto (left of tray)
	AutoHideOfflineMin int               `json:"auto_hide_offline_min"` // 0 = disabled, >0 = hide offline/sleeping after N min
	DeviceOrder        []string          `json:"device_order,omitempty"`
	CustomNames        map[string]string `json:"custom_names"`
	HiddenIDs          map[string]bool   `json:"hidden_ids"`
	BarExcludedIDs     map[string]bool   `json:"bar_excluded_ids"`
	AlertOverrides     map[string]int    `json:"alert_overrides,omitempty"` // -1 = disabled for device, >0 = custom %
}

type Store struct {
	mu   sync.RWMutex
	dir  string
	path string
	cfg  Config
}

func Default() Config {
	return Config{
		Language:           "auto",
		PollIntervalSec:    15,
		LowBatteryAlert:    true,
		LowBatteryPercent:  20,
		FullChargeAlert:    true,
		AutoCheckUpdates:   true,
		ShowSystemBattery:  true,
		TaskbarWidget:      true,
		TaskbarCompact:     false,
		TaskbarWidgetX:     -1,
		AutoHideOfflineMin: 15,
		CustomNames:        map[string]string{},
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
			if loaded.CustomNames == nil {
				loaded.CustomNames = map[string]string{}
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
		_ = s.Save()
	}

	return s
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
	s.mu.Unlock()
	return s.Save()
}

func (s *Store) SetTaskbarCompact(compact bool) error {
	s.mu.Lock()
	s.cfg.TaskbarCompact = compact
	s.mu.Unlock()
	return s.Save()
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

func (s *Store) Save() error {
	s.mu.RLock()
	data, err := json.MarshalIndent(s.cfg, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o644)
}
