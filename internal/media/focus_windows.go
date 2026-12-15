//go:build windows

package media

import (
	"strings"
	"syscall"
	"unsafe"
)

var (
	modUser32Media          = syscall.NewLazyDLL("user32.dll")
	procEnumWindowsMedia    = modUser32Media.NewProc("EnumWindows")
	procIsWindowVisibleM    = modUser32Media.NewProc("IsWindowVisible")
	procIsIconicM           = modUser32Media.NewProc("IsIconic")
	procGetWindowM          = modUser32Media.NewProc("GetWindow")
	procGetWindowTextWM     = modUser32Media.NewProc("GetWindowTextW")
	procGetWindowTextLenWM  = modUser32Media.NewProc("GetWindowTextLengthW")
	procGetWindowThreadPIDM = modUser32Media.NewProc("GetWindowThreadProcessId")
	procShowWindowM         = modUser32Media.NewProc("ShowWindow")
	procSetForegroundWinM   = modUser32Media.NewProc("SetForegroundWindow")
	procBringWindowToTopM   = modUser32Media.NewProc("BringWindowToTop")
)

const (
	gwOwnerM   = 4
	swRestoreM = 9
	swShowM    = 5
)

// FocusPlayerWindow locates the top-level window belonging to the active media session's
// application and brings it to the foreground.
func FocusPlayerWindow(aumid, appName, trackTitle string) bool {
	targets := candidateExeTargets(aumid, appName)
	lowApp := strings.ToLower(strings.TrimSpace(appName))
	lowTrack := strings.ToLower(strings.TrimSpace(trackTitle))
	if len(targets) == 0 && lowApp == "" && lowTrack == "" {
		return false
	}

	var bestHwnd uintptr
	bestScore := 0

	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		if vis, _, _ := procIsWindowVisibleM.Call(hwnd); vis == 0 {
			return 1
		}
		if owner, _, _ := procGetWindowM.Call(hwnd, gwOwnerM); owner != 0 {
			return 1
		}
		title := getWindowTextM(hwnd)
		if title == "" {
			return 1
		}
		var pid uint32
		procGetWindowThreadPIDM.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid == 0 {
			return 1
		}
		exe := strings.ToLower(strings.TrimSuffix(processExeBaseByPID(pid), ".exe"))
		if exe == "" || exe == "vylt" {
			return 1
		}
		lowTitle := strings.ToLower(title)

		score := 0
		for _, tok := range targets {
			if exe == tok {
				score += 100
				break
			}
			if len(tok) >= 4 && strings.Contains(exe, tok) {
				score += 65
				break
			}
		}

		// UWP / Store apps (Apple Music, Windows Media Player) are hosted by ApplicationFrameHost.
		if score == 0 && exe == "applicationframehost" {
			if lowApp != "" && strings.Contains(lowTitle, lowApp) {
				score += 90
			} else if lowTrack != "" && len(lowTrack) >= 3 && strings.Contains(lowTitle, lowTrack) {
				score += 80
			}
		}

		if score == 0 {
			return 1
		}

		// Strongly prefer the specific window whose title contains the playing track
		// (essential when multiple browser windows are open).
		if lowTrack != "" && len(lowTrack) >= 3 && strings.Contains(lowTitle, lowTrack) {
			score += 50
		}
		if lowApp != "" && strings.Contains(lowTitle, lowApp) {
			score += 15
		}
		// Slightly prefer non-minimized windows when scores are otherwise tied.
		if iconic, _, _ := procIsIconicM.Call(hwnd); iconic == 0 {
			score += 5
		}

		if score > bestScore {
			bestScore = score
			bestHwnd = hwnd
		}
		return 1
	})

	procEnumWindowsMedia.Call(cb, 0)
	if bestHwnd == 0 {
		return false
	}

	if iconic, _, _ := procIsIconicM.Call(bestHwnd); iconic != 0 {
		procShowWindowM.Call(bestHwnd, swRestoreM)
	} else {
		procShowWindowM.Call(bestHwnd, swShowM)
	}
	procBringWindowToTopM.Call(bestHwnd)
	procSetForegroundWinM.Call(bestHwnd)
	return true
}

func getWindowTextM(hwnd uintptr) string {
	n, _, _ := procGetWindowTextLenWM.Call(hwnd)
	if n == 0 || n > 512 {
		return ""
	}
	buf := make([]uint16, n+1)
	got, _, _ := procGetWindowTextWM.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if got == 0 {
		return ""
	}
	return strings.TrimSpace(syscall.UTF16ToString(buf[:got]))
}

func candidateExeTargets(aumid, appName string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		s = strings.TrimSuffix(s, ".exe")
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}

	low := strings.ToLower(strings.TrimSpace(aumid + " " + appName))
	switch {
	case strings.Contains(low, "spotify"):
		add("spotify")
	case strings.Contains(low, "chrome"):
		add("chrome")
	case strings.Contains(low, "msedge") || strings.Contains(low, "edge"):
		add("msedge")
	case strings.Contains(low, "firefox") || strings.Contains(low, "308046b0af4a39cb"):
		add("firefox")
	case strings.Contains(low, "opera"):
		add("opera")
	case strings.Contains(low, "brave"):
		add("brave")
	case strings.Contains(low, "vivaldi"):
		add("vivaldi")
	case strings.Contains(low, "zen"):
		add("zen")
	case strings.Contains(low, "applemusic") || strings.Contains(low, "apple music"):
		add("applemusic")
		add("itunes")
	case strings.Contains(low, "itunes"):
		add("itunes")
	case strings.Contains(low, "tidal"):
		add("tidal")
	case strings.Contains(low, "deezer"):
		add("deezer")
	case strings.Contains(low, "amazonmusic") || strings.Contains(low, "amazon music"):
		add("amazon music")
		add("amazonmusic")
	case strings.Contains(low, "vlc"):
		add("vlc")
	case strings.Contains(low, "foobar"):
		add("foobar2000")
	case strings.Contains(low, "musicbee"):
		add("musicbee")
	case strings.Contains(low, "discord"):
		add("discord")
	case strings.Contains(low, "zunemusic") || strings.Contains(low, "mediaplayer") || strings.Contains(low, "media player"):
		add("microsoft.media.player")
	}

	// Extract raw stem from AUMID (e.g. "Spotify.exe" or "Vendor.App_hash!App")
	raw := strings.TrimSpace(aumid)
	if idx := strings.IndexByte(raw, '!'); idx > 0 {
		raw = raw[:idx]
	}
	if idx := strings.LastIndexAny(raw, `/\`); idx >= 0 && idx+1 < len(raw) {
		raw = raw[idx+1:]
	}
	if !strings.Contains(raw, "_") {
		add(raw)
	}
	if appName != "" {
		add(appName)
		add(strings.ReplaceAll(appName, " ", ""))
	}
	return out
}
