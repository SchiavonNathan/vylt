package media

import (
	"fmt"
	"image"
	"strings"
	"time"

	"vylt/internal/battery"
)

type PlaybackStatus int32

const (
	StatusClosed   PlaybackStatus = 0
	StatusOpened   PlaybackStatus = 1
	StatusChanging PlaybackStatus = 2
	StatusStopped  PlaybackStatus = 3
	StatusPlaying  PlaybackStatus = 4
	StatusPaused   PlaybackStatus = 5
)

type RepeatMode int32

const (
	RepeatNone  RepeatMode = 0
	RepeatTrack RepeatMode = 1
	RepeatList  RepeatMode = 2
)

type SessionInfo struct {
	ID             string
	AppName        string
	Title          string
	Artist         string
	Album          string
	Status         PlaybackStatus
	Position       time.Duration
	Duration       time.Duration
	LastUpdated    time.Time
	CanPlay        bool
	CanPause       bool
	CanNext        bool
	CanPrev        bool
	CanSeek        bool
	CanShuffle     bool
	CanRepeat      bool
	Shuffle        bool
	Repeat         RepeatMode
	Thumb          *image.NRGBA
	ThumbKey       string
}

// LivePosition interpolates the playback position smoothly while StatusPlaying.
func (s SessionInfo) LivePosition(now time.Time) time.Duration {
	pos := s.Position
	if s.Status == StatusPlaying && !s.LastUpdated.IsZero() && now.After(s.LastUpdated) {
		delta := now.Sub(s.LastUpdated)
		if delta > 0 && delta < 30*time.Second {
			pos += delta
		}
	}
	if pos < 0 {
		pos = 0
	}
	if s.Duration > 0 && pos > s.Duration {
		pos = s.Duration
	}
	return pos
}

// Progress returns 0.0..1.0 playback progress ratio.
func (s SessionInfo) Progress(now time.Time) float32 {
	if s.Duration <= 0 {
		return 0
	}
	p := float64(s.LivePosition(now)) / float64(s.Duration)
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return float32(p)
}

type AudioOutput struct {
	ID        string
	Name      string
	ShortName string
	IsDefault bool
}

type AudioInput struct {
	ID        string
	Name      string
	ShortName string
	IsDefault bool
}

// AppAudioSession represents a grouped per-application Windows Core Audio mixer channel
// (e.g., Spotify, Discord, Chrome, a game, or System Sounds).
type AppAudioSession struct {
	Key    string  // stable grouping key (lowercase exe stem or "system")
	Name   string  // user-facing display name (e.g., "Spotify", "Discord")
	Volume float32 // 0.0..1.0
	Muted  bool
	Active bool // true if at least one underlying session is currently AudioSessionStateActive
	System bool // true for Windows System Sounds
}

type Snapshot struct {
	Active      *SessionInfo
	Sessions    []SessionInfo
	SelectedID  string
	Volume      float32 // 0.0..1.0
	Muted       bool
	OutputID    string
	OutputName  string
	Outputs     []AudioOutput
	MicVolume   float32 // 0.0..1.0
	MicMuted    bool
	InputID     string
	InputName   string
	Inputs      []AudioInput
	AppSessions []AppAudioSession
	UpdatedAt   time.Time
}

// HasMic reports whether an active Windows audio capture (microphone) endpoint is available.
func (sn Snapshot) HasMic() bool {
	return sn.InputID != "" || len(sn.Inputs) > 0
}

// HasMedia reports whether there is an active media session with meaningful track info.
func (sn Snapshot) HasMedia() bool {
	if sn.Active == nil {
		return false
	}
	if sn.Active.Status == StatusClosed {
		return false
	}
	return strings.TrimSpace(sn.Active.Title) != "" || sn.Active.Status == StatusPlaying || sn.Active.Status == StatusPaused
}

// FriendlyAppName converts a Windows SourceAppUserModelId (e.g. "Spotify.exe", "308046B0AF4A39CB")
// into a concise user-facing app label.
func FriendlyAppName(aumid string) string {
	raw := strings.TrimSpace(aumid)
	if raw == "" {
		return "Media"
	}
	low := strings.ToLower(raw)
	switch {
	case strings.Contains(low, "spotify"):
		return "Spotify"
	case strings.Contains(low, "chrome"):
		return "Chrome"
	case strings.Contains(low, "msedge") || strings.Contains(low, "edge"):
		return "Edge"
	case strings.Contains(low, "firefox") || low == "308046b0af4a39cb":
		return "Firefox"
	case strings.Contains(low, "opera"):
		return "Opera"
	case strings.Contains(low, "brave"):
		return "Brave"
	case strings.Contains(low, "vivaldi"):
		return "Vivaldi"
	case strings.Contains(low, "zen"):
		return "Zen"
	case strings.Contains(low, "applemusic") || strings.Contains(low, "itunes"):
		return "Apple Music"
	case strings.Contains(low, "tidal"):
		return "TIDAL"
	case strings.Contains(low, "deezer"):
		return "Deezer"
	case strings.Contains(low, "amazonmusic"):
		return "Amazon Music"
	case strings.Contains(low, "youtubemusic") || strings.Contains(low, "ytmusic") || strings.Contains(low, "cinhimbnkkae"):
		return "YouTube Music"
	case strings.Contains(low, "youtube"):
		return "YouTube"
	case strings.Contains(low, "soundcloud"):
		return "SoundCloud"
	case strings.Contains(low, "vlc"):
		return "VLC"
	case strings.Contains(low, "foobar"):
		return "foobar2000"
	case strings.Contains(low, "musicbee"):
		return "MusicBee"
	case strings.Contains(low, "discord"):
		return "Discord"
	case strings.Contains(low, "zunemusic") || strings.Contains(low, "mediaplayer"):
		return "Media Player"
	}
	// Strip package family suffix or .exe extension
	if idx := strings.IndexByte(raw, '!'); idx > 0 {
		raw = raw[:idx]
	}
	if idx := strings.LastIndexAny(raw, `/\`); idx >= 0 && idx+1 < len(raw) {
		raw = raw[idx+1:]
	}
	raw = strings.TrimSuffix(raw, ".exe")
	raw = strings.TrimSuffix(raw, ".EXE")
	if dot := strings.LastIndexByte(raw, '.'); dot > 0 && dot+1 < len(raw) {
		part := raw[dot+1:]
		if len(part) >= 3 && len(part) <= 18 {
			raw = part
		}
	}
	if len(raw) > 16 {
		raw = raw[:16]
	}
	return raw
}

// ShortOutputName trims verbose Windows Core Audio names like
// "Fones de ouvido (MCHOSE V9 PRO)" -> "MCHOSE V9 PRO" or "Alto-falantes (Realtek)" -> "Alto-falantes".
func ShortOutputName(name string) string {
	s := strings.TrimSpace(name)
	if s == "" {
		return ""
	}
	if i := strings.IndexByte(s, '('); i >= 0 {
		if j := strings.LastIndexByte(s, ')'); j > i+2 {
			inner := strings.TrimSpace(s[i+1 : j])
			outer := strings.TrimSpace(s[:i])
			// Prefer the hardware model inside parentheses if it looks like a real device name
			lowInner := strings.ToLower(inner)
			if !strings.Contains(lowInner, "high definition audio") &&
				!strings.Contains(lowInner, "realtek") &&
				!strings.Contains(lowInner, "usb audio") {
				s = inner
			} else if outer != "" {
				s = outer
			}
		}
	}
	if len([]rune(s)) > 20 {
		r := []rune(s)
		s = strings.TrimSpace(string(r[:19])) + "…"
	}
	return s
}

// FormatDuration formats a playback duration as M:SS or H:MM:SS.
func FormatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d.Seconds())
	h := total / 3600
	m := (total % 3600) / 60
	sec := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%d:%02d", m, sec)
}

// MatchBatteryDevice finds the best matching Vylt wireless audio peripheral for the active Windows audio output.
func MatchBatteryDevice(outputName string, devices []battery.DeviceBattery) (battery.DeviceBattery, bool) {
	normOut := normalizeMatchTokens(outputName)
	if len(normOut) == 0 || len(devices) == 0 {
		return battery.DeviceBattery{}, false
	}

	bestScore := 0
	var best battery.DeviceBattery
	for _, d := range devices {
		if d.EffectiveLevel() < 0 {
			continue
		}
		if d.Type != battery.TypeHeadset && d.Type != battery.TypeEarbuds && d.Type != battery.TypeSpeaker {
			continue
		}
		devTokens := normalizeMatchTokens(d.Name + " " + d.Vendor)
		score := 0
		for _, dt := range devTokens {
			if len(dt) < 2 {
				continue
			}
			for _, ot := range normOut {
				if dt == ot {
					score += len(dt) * 2
				} else if len(dt) >= 4 && (strings.Contains(ot, dt) || strings.Contains(dt, ot)) {
					score += 4
				}
			}
		}
		if score > bestScore {
			bestScore = score
			best = d
		}
	}
	if bestScore >= 4 {
		return best, true
	}
	// Fallback: if output mentions headset/headphone/fone and there is exactly one active audio battery device
	lowOut := strings.ToLower(outputName)
	if strings.Contains(lowOut, "headset") || strings.Contains(lowOut, "headphone") ||
		strings.Contains(lowOut, "fone") || strings.Contains(lowOut, "earphone") ||
		strings.Contains(lowOut, "wireless") || strings.Contains(lowOut, "bluetooth") {
		var audioDevs []battery.DeviceBattery
		for _, d := range devices {
			if d.EffectiveLevel() >= 0 && (d.Type == battery.TypeHeadset || d.Type == battery.TypeEarbuds || d.Type == battery.TypeSpeaker) {
				audioDevs = append(audioDevs, d)
			}
		}
		if len(audioDevs) == 1 {
			return audioDevs[0], true
		}
	}
	return battery.DeviceBattery{}, false
}

func normalizeMatchTokens(s string) []string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	stop := map[string]bool{
		"headset": true, "headphones": true, "headphone": true, "wireless": true,
		"gaming": true, "audio": true, "device": true, "usb": true, "stereo": true,
		"speakers": true, "speaker": true, "fones": true, "ouvido": true, "alto": true,
		"falantes": true, "de": true, "da": true, "do": true, "the": true,
		"microphone": true, "microfone": true, "mic": true, "input": true,
		"entrada": true, "chat": true, "voice": true,
	}
	var out []string
	for _, tok := range strings.Fields(b.String()) {
		if !stop[tok] {
			out = append(out, tok)
		}
	}
	return out
}
