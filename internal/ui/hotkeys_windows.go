//go:build windows

package ui

import (
	"fmt"
	"strings"
	"sync"

	"vylt/internal/config"
)

var (
	procRegisterHotKey   = modUser32.NewProc("RegisterHotKey")
	procUnregisterHotKey = modUser32.NewProc("UnregisterHotKey")
)

const (
	wmHotkey     = 0x0312
	wmSysKeyDown = 0x0104

	modAlt      uint32 = 0x0001
	modControl  uint32 = 0x0002
	modShift    uint32 = 0x0004
	modWin      uint32 = 0x0008
	modNoRepeat uint32 = 0x4000

	vkControl  = 0x11
	vkMenu     = 0x12 // Alt
	vkLWin     = 0x5B
	vkRWin     = 0x5C
	vkLShift   = 0xA0
	vkRShift   = 0xA1
	vkLControl = 0xA2
	vkRControl = 0xA3
	vkLMenu    = 0xA4
	vkRMenu    = 0xA5
)

const (
	hotkeySlotMicMute     = "mic_mute"
	hotkeySlotCycleOutput = "cycle_output"
	hotkeySlotCycleInput  = "cycle_input"
	hotkeySlotOpenMedia   = "open_media"
	hotkeySlotPomodoro     = "pomodoro"
	hotkeySlotOpenStudy    = "open_study"
	hotkeySlotStudyDND     = "study_dnd"
	hotkeySlotCycleProfile = "cycle_profile"
)

type hotkeySlotDef struct {
	ID   int
	Slot string
}

var hotkeySlotDefs = []hotkeySlotDef{
	{ID: 1, Slot: hotkeySlotMicMute},
	{ID: 2, Slot: hotkeySlotCycleOutput},
	{ID: 3, Slot: hotkeySlotCycleInput},
	{ID: 4, Slot: hotkeySlotOpenMedia},
	{ID: 5, Slot: hotkeySlotPomodoro},
	{ID: 6, Slot: hotkeySlotOpenStudy},
	{ID: 7, Slot: hotkeySlotStudyDND},
	{ID: 8, Slot: hotkeySlotCycleProfile},
}

type hotkeyKeyEntry struct {
	name             string
	vk               uint32
	allowNoModifiers bool
}

var hotkeySpecialKeys = []hotkeyKeyEntry{
	{"F1", 0x70, false}, {"F2", 0x71, false}, {"F3", 0x72, false}, {"F4", 0x73, false},
	{"F5", 0x74, false}, {"F6", 0x75, false}, {"F7", 0x76, false}, {"F8", 0x77, false},
	{"F9", 0x78, false}, {"F10", 0x79, false}, {"F11", 0x7A, false}, {"F12", 0x7B, false},
	{"F13", 0x7C, true}, {"F14", 0x7D, true}, {"F15", 0x7E, true}, {"F16", 0x7F, true},
	{"F17", 0x80, true}, {"F18", 0x81, true}, {"F19", 0x82, true}, {"F20", 0x83, true},
	{"F21", 0x84, true}, {"F22", 0x85, true}, {"F23", 0x86, true}, {"F24", 0x87, true},
	{"Pause", 0x13, true},
	{"ScrollLock", 0x91, true},
	{"PrintScreen", 0x2C, true},
	{"Insert", 0x2D, false},
	{"Delete", 0x2E, false},
	{"Home", 0x24, false},
	{"End", 0x23, false},
	{"PageUp", 0x21, false},
	{"PageDown", 0x22, false},
	{"Space", 0x20, false},
	{"Tab", 0x09, false},
	{"Up", 0x26, false},
	{"Down", 0x28, false},
	{"Left", 0x25, false},
	{"Right", 0x27, false},
	{"Num0", 0x60, false}, {"Num1", 0x61, false}, {"Num2", 0x62, false},
	{"Num3", 0x63, false}, {"Num4", 0x64, false}, {"Num5", 0x65, false},
	{"Num6", 0x66, false}, {"Num7", 0x67, false}, {"Num8", 0x68, false},
	{"Num9", 0x69, false},
	{"Num*", 0x6A, false}, {"Num+", 0x6B, false}, {"Num-", 0x6D, false},
	{"Num.", 0x6E, false}, {"Num/", 0x6F, false},
	{"VolumeMute", 0xAD, true},
	{"MediaNext", 0xB0, true},
	{"MediaPrev", 0xB1, true},
	{"MediaStop", 0xB2, true},
	{"MediaPlay", 0xB3, true},
	{"-", 0xBD, false},
	{"=", 0xBB, false},
	{"[", 0xDB, false},
	{"]", 0xDD, false},
	{"\\", 0xDC, false},
	{";", 0xBA, false},
	{"'", 0xDE, false},
	{",", 0xBC, false},
	{".", 0xBE, false},
	{"/", 0xBF, false},
	{"`", 0xC0, false},
}

func isModifierVK(vk uint32) bool {
	switch vk {
	case vkShift, vkControl, vkMenu, vkLWin, vkRWin,
		vkLShift, vkRShift, vkLControl, vkRControl, vkLMenu, vkRMenu:
		return true
	}
	return false
}

func vkToKeyName(vk uint32) (name string, allowNoMod bool, ok bool) {
	if vk >= 'A' && vk <= 'Z' {
		return string(rune(vk)), false, true
	}
	if vk >= '0' && vk <= '9' {
		return string(rune(vk)), false, true
	}
	for _, k := range hotkeySpecialKeys {
		if k.vk == vk {
			return k.name, k.allowNoModifiers, true
		}
	}
	return "", false, false
}

func keyNameToVK(tok string) (vk uint32, allowNoMod bool, ok bool) {
	u := strings.ToUpper(strings.TrimSpace(tok))
	if len(u) == 1 {
		ch := u[0]
		if (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') {
			return uint32(ch), false, true
		}
	}
	for _, k := range hotkeySpecialKeys {
		if strings.EqualFold(k.name, tok) {
			return k.vk, k.allowNoModifiers, true
		}
	}
	switch u {
	case "PGUP":
		return 0x21, false, true
	case "PGDN":
		return 0x22, false, true
	case "INS":
		return 0x2D, false, true
	case "DEL":
		return 0x2E, false, true
	case "PRTSC", "PRINTSCR":
		return 0x2C, true, true
	}
	return 0, false, false
}

// FormatHotkey converts Win32 modifier flags and a virtual key code into canonical
// human-readable form (e.g., "Ctrl+Alt+M").
func FormatHotkey(mods, vk uint32) string {
	keyName, _, ok := vkToKeyName(vk)
	if !ok {
		return ""
	}
	var parts []string
	if mods&modControl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&modAlt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&modShift != 0 {
		parts = append(parts, "Shift")
	}
	if mods&modWin != 0 {
		parts = append(parts, "Win")
	}
	parts = append(parts, keyName)
	return strings.Join(parts, "+")
}

// HotkeyFromVK builds a canonical hotkey string from a live WM_KEYDOWN/WM_SYSKEYDOWN press.
func HotkeyFromVK(vk uint32, ctrl, alt, shift, win bool) (string, bool) {
	if isModifierVK(vk) || vk == vkEscape || vk == vkReturn || vk == vkBack {
		return "", false
	}
	_, allowNoMod, ok := vkToKeyName(vk)
	if !ok {
		return "", false
	}
	var mods uint32
	if ctrl {
		mods |= modControl
	}
	if alt {
		mods |= modAlt
	}
	if shift {
		mods |= modShift
	}
	if win {
		mods |= modWin
	}
	if mods == 0 && !allowNoMod {
		return "", false
	}
	return FormatHotkey(mods, vk), true
}

// ParseHotkey parses a stored shortcut string (e.g., "Ctrl+Alt+M") into Win32 RegisterHotKey
// modifiers, virtual key code, and canonical string form.
func ParseHotkey(raw string) (mods uint32, vk uint32, canonical string, ok bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, 0, "", false
	}
	// Preserve trailing "+" when binding "Num+"
	tokens := splitHotkeyTokens(s)
	if len(tokens) == 0 {
		return 0, 0, "", false
	}
	var keyVK uint32
	var allowNoMod bool
	hasKey := false
	for _, tok := range tokens {
		switch strings.ToLower(tok) {
		case "ctrl", "control":
			mods |= modControl
		case "alt":
			mods |= modAlt
		case "shift":
			mods |= modShift
		case "win", "super", "meta":
			mods |= modWin
		default:
			if hasKey {
				return 0, 0, "", false
			}
			v, noMod, found := keyNameToVK(tok)
			if !found {
				return 0, 0, "", false
			}
			keyVK = v
			allowNoMod = noMod
			hasKey = true
		}
	}
	if !hasKey {
		return 0, 0, "", false
	}
	if mods == 0 && !allowNoMod {
		return 0, 0, "", false
	}
	return mods, keyVK, FormatHotkey(mods, keyVK), true
}

func splitHotkeyTokens(s string) []string {
	var out []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '+' {
			part := strings.TrimSpace(cur.String())
			if strings.EqualFold(part, "Num") {
				cur.WriteByte('+')
				continue
			}
			if part != "" {
				out = append(out, part)
			}
			cur.Reset()
			continue
		}
		cur.WriteByte(s[i])
	}
	if tail := strings.TrimSpace(cur.String()); tail != "" {
		out = append(out, tail)
	}
	return out
}

// HotkeySlotStatus reports the live Win32 registration state of a configured shortcut slot.
type HotkeySlotStatus struct {
	Combo      string
	Registered bool
	Conflict   bool
}

// HotkeyManager registers and manages global Win32 hotkeys on Vylt's message-only owner HWND.
type HotkeyManager struct {
	mu       sync.RWMutex
	hwnd     uintptr
	statuses map[string]HotkeySlotStatus
	regIDs   map[int]bool
	paused   bool
}

func newHotkeyManager() *HotkeyManager {
	return &HotkeyManager{
		statuses: make(map[string]HotkeySlotStatus),
		regIDs:   make(map[int]bool),
	}
}

func (hm *HotkeyManager) UnregisterAll(hwnd uintptr) {
	if hm == nil {
		return
	}
	hm.mu.Lock()
	target := hwnd
	if target == 0 {
		target = hm.hwnd
	}
	for id := range hm.regIDs {
		if target != 0 && procUnregisterHotKey.Find() == nil {
			procUnregisterHotKey.Call(target, uintptr(id))
		}
	}
	hm.regIDs = make(map[int]bool)
	hm.mu.Unlock()
}

// SetPaused temporarily suspends registered hotkeys (e.g., while recording a new shortcut in Settings)
// and re-syncs them when resumed.
func (hm *HotkeyManager) SetPaused(paused bool, cfg config.Config) {
	if hm == nil {
		return
	}
	hm.mu.Lock()
	hwnd := hm.hwnd
	hm.paused = paused
	hm.mu.Unlock()
	if paused {
		hm.UnregisterAll(hwnd)
	} else {
		hm.Sync(hwnd, cfg)
	}
}

func (hm *HotkeyManager) Sync(hwnd uintptr, cfg config.Config) {
	if hm == nil {
		return
	}
	hm.UnregisterAll(hwnd)

	hm.mu.Lock()
	if hwnd != 0 {
		hm.hwnd = hwnd
	}
	target := hm.hwnd
	paused := hm.paused
	nextStatuses := make(map[string]HotkeySlotStatus, len(hotkeySlotDefs))

	slotValues := map[string]string{
		hotkeySlotMicMute:      cfg.HotkeyMicMute,
		hotkeySlotCycleOutput:  cfg.HotkeyCycleOutput,
		hotkeySlotCycleInput:   cfg.HotkeyCycleInput,
		hotkeySlotOpenMedia:    cfg.HotkeyOpenMedia,
		hotkeySlotPomodoro:     cfg.HotkeyPomodoro,
		hotkeySlotOpenStudy:    cfg.HotkeyOpenStudy,
		hotkeySlotStudyDND:     cfg.HotkeyStudyDND,
		hotkeySlotCycleProfile: cfg.HotkeyCycleProfile,
	}

	seenCombos := make(map[string]bool)
	for _, def := range hotkeySlotDefs {
		raw := strings.TrimSpace(slotValues[def.Slot])
		if raw == "" {
			nextStatuses[def.Slot] = HotkeySlotStatus{}
			continue
		}
		mods, vk, canon, ok := ParseHotkey(raw)
		if !ok {
			nextStatuses[def.Slot] = HotkeySlotStatus{Combo: raw, Conflict: true}
			continue
		}
		if seenCombos[canon] {
			nextStatuses[def.Slot] = HotkeySlotStatus{Combo: canon, Conflict: true}
			continue
		}
		seenCombos[canon] = true
		if paused || target == 0 || procRegisterHotKey.Find() != nil {
			nextStatuses[def.Slot] = HotkeySlotStatus{Combo: canon, Registered: false}
			continue
		}
		ret, _, _ := procRegisterHotKey.Call(target, uintptr(def.ID), uintptr(mods|modNoRepeat), uintptr(vk))
		if ret != 0 {
			hm.regIDs[def.ID] = true
			nextStatuses[def.Slot] = HotkeySlotStatus{Combo: canon, Registered: true}
		} else {
			nextStatuses[def.Slot] = HotkeySlotStatus{Combo: canon, Conflict: true}
		}
	}
	hm.statuses = nextStatuses
	hm.mu.Unlock()
}

func (hm *HotkeyManager) Status(slot string) HotkeySlotStatus {
	if hm == nil {
		return HotkeySlotStatus{}
	}
	hm.mu.RLock()
	defer hm.mu.RUnlock()
	return hm.statuses[slot]
}

func hotkeySlotForID(id uintptr) string {
	for _, def := range hotkeySlotDefs {
		if uintptr(def.ID) == id {
			return def.Slot
		}
	}
	return ""
}

func isKeyDownNow(vk uintptr) bool {
	if procGetKeyState.Find() != nil {
		return false
	}
	v, _, _ := procGetKeyState.Call(vk)
	return (uint16(v) & 0x8000) != 0
}

func currentModifierFlags() (ctrl, alt, shift, win bool) {
	ctrl = isKeyDownNow(vkControl) || isKeyDownNow(vkLControl) || isKeyDownNow(vkRControl)
	alt = isKeyDownNow(vkMenu) || isKeyDownNow(vkLMenu) || isKeyDownNow(vkRMenu)
	shift = isKeyDownNow(vkShift) || isKeyDownNow(vkLShift) || isKeyDownNow(vkRShift)
	win = isKeyDownNow(vkLWin) || isKeyDownNow(vkRWin)
	return
}

func hotkeySlotLabel(slot string) string {
	return fmt.Sprintf("cfg:hk:%s", slot)
}
