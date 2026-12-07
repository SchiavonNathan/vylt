//go:build windows

package media

import (
	"math"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modOleAut32               = syscall.NewLazyDLL("oleaut32.dll")
	procDispCallFunc          = modOleAut32.NewProc("DispCallFunc")
	modKernel32Media          = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcessMedia      = modKernel32Media.NewProc("OpenProcess")
	procQueryFullProcImgNameW = modKernel32Media.NewProc("QueryFullProcessImageNameW")
	procCloseHandleMedia      = modKernel32Media.NewProc("CloseHandle")
)

const (
	audioSessionStateInactive = 0
	audioSessionStateActive   = 1
	audioSessionStateExpired  = 2

	processQueryLimitedInformation = 0x1000

	ccStdCall = 4
	vtI4      = 3
	vtR4      = 4
	vtUI4     = 19
	vtUI8     = 21
)

var (
	// IID_IAudioSessionManager2: {77AA99A0-1BD6-484F-8BC7-2C654C9A9B6F}
	iidIAudioSessionManager2 = winGUID{
		Data1: 0x77AA99A0, Data2: 0x1BD6, Data3: 0x484F,
		Data4: [8]byte{0x8B, 0xC7, 0x2C, 0x65, 0x4C, 0x9A, 0x9B, 0x6F},
	}
	// IID_IAudioSessionControl2: {BFB7FF88-7239-4FC9-8FA2-07C950BE9C6D}
	iidIAudioSessionControl2 = winGUID{
		Data1: 0xBFB7FF88, Data2: 0x7239, Data3: 0x4FC9,
		Data4: [8]byte{0x8F, 0xA2, 0x07, 0xC9, 0x50, 0xBE, 0x9C, 0x6D},
	}
	// IID_ISimpleAudioVolume: {87CE5498-68D6-44E5-9215-6DA47EF883D8}
	iidISimpleAudioVolume = winGUID{
		Data1: 0x87CE5498, Data2: 0x68D6, Data3: 0x44E5,
		Data4: [8]byte{0x92, 0x15, 0x6D, 0xA4, 0x7E, 0xF8, 0x83, 0xD8},
	}
)

// oleVariant matches the Win32 VARIANT structure (24 bytes on 64-bit Windows).
type oleVariant struct {
	VT        uint16
	Reserved1 uint16
	Reserved2 uint16
	Reserved3 uint16
	Val       uint64
	ValHi     uint64
}

// callSimpleAudioSetMasterVolume invokes ISimpleAudioVolume::SetMasterVolume(float fLevel, LPCGUID EventContext)
// via oleaut32.dll!DispCallFunc so the float32 parameter is marshalled into XMM1 / ABI float registers safely.
func callSimpleAudioSetMasterVolume(simpleVol uintptr, level float32) bool {
	if simpleVol == 0 {
		return false
	}
	if level < 0 {
		level = 0
	}
	if level > 1 {
		level = 1
	}

	ptrVT := uint16(vtUI8)
	if unsafe.Sizeof(uintptr(0)) == 4 {
		ptrVT = vtUI4
	}

	argTypes := [2]uint16{vtR4, ptrVT}
	vLevel := oleVariant{
		VT:  vtR4,
		Val: uint64(math.Float32bits(level)),
	}
	vNullGUID := oleVariant{
		VT:  ptrVT,
		Val: 0,
	}
	argPtrs := [2]*oleVariant{&vLevel, &vNullGUID}
	var result oleVariant

	oVft := uintptr(3) * unsafe.Sizeof(uintptr(0)) // ISimpleAudioVolume::SetMasterVolume
	hr, _, _ := procDispCallFunc.Call(
		simpleVol,
		oVft,
		ccStdCall,
		vtI4,
		2,
		uintptr(unsafe.Pointer(&argTypes[0])),
		uintptr(unsafe.Pointer(&argPtrs[0])),
		uintptr(unsafe.Pointer(&result)),
	)
	if hr != 0 {
		return false
	}
	return int32(result.Val&0xFFFFFFFF) >= 0
}

func processExeBaseByPID(pid uint32) string {
	if pid == 0 {
		return ""
	}
	h, _, _ := procOpenProcessMedia.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer procCloseHandleMedia.Call(h)

	var buf [512]uint16
	size := uint32(len(buf))
	ok, _, _ := procQueryFullProcImgNameW.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if ok == 0 || size == 0 {
		return ""
	}
	full := syscall.UTF16ToString(buf[:size])
	base := filepath.Base(full)
	return strings.TrimSuffix(strings.TrimSuffix(base, ".exe"), ".EXE")
}

// FriendlyProcessName converts a Windows executable stem or COM audio session display name
// into a crisp, readable application name for the Mini Mixer.
func FriendlyProcessName(exeStem, displayName string, isSystem bool) (key string, label string) {
	if isSystem {
		return "system", "System Sounds"
	}

	stem := strings.TrimSpace(exeStem)
	disp := strings.TrimSpace(displayName)
	// Ignore Windows indirect resource strings like "@%SystemRoot%\System32\AudioSrv.Dll,-202"
	if strings.HasPrefix(disp, "@") {
		disp = ""
	}

	low := strings.ToLower(stem)
	if low == "" && disp != "" {
		low = strings.ToLower(disp)
	}
	if low == "" {
		return "", ""
	}

	switch {
	case strings.Contains(low, "spotify"):
		return "spotify", "Spotify"
	case strings.Contains(low, "discord"):
		return "discord", "Discord"
	case low == "chrome" || strings.Contains(low, "google chrome"):
		return "chrome", "Chrome"
	case low == "msedge" || strings.Contains(low, "edge"):
		return "msedge", "Edge"
	case low == "firefox":
		return "firefox", "Firefox"
	case low == "opera":
		return "opera", "Opera"
	case low == "brave":
		return "brave", "Brave"
	case low == "vivaldi":
		return "vivaldi", "Vivaldi"
	case low == "zen":
		return "zen", "Zen"
	case low == "steam" || low == "steamwebhelper":
		return "steam", "Steam"
	case strings.Contains(low, "valorant"):
		return "valorant", "VALORANT"
	case low == "cs2" || low == "csgo":
		return "cs2", "Counter-Strike 2"
	case strings.Contains(low, "league of legends") || low == "leagueclientux" || low == "league of legends":
		return "league", "League of Legends"
	case strings.Contains(low, "fortnite"):
		return "fortnite", "Fortnite"
	case strings.Contains(low, "overwatch"):
		return "overwatch", "Overwatch"
	case strings.Contains(low, "minecraft") || low == "javaw":
		if strings.Contains(low, "minecraft") {
			return "minecraft", "Minecraft"
		}
	case strings.Contains(low, "obs64") || strings.Contains(low, "obs32"):
		return "obs", "OBS Studio"
	case low == "vlc":
		return "vlc", "VLC"
	case strings.Contains(low, "telegram"):
		return "telegram", "Telegram"
	case strings.Contains(low, "whatsapp"):
		return "whatsapp", "WhatsApp"
	case strings.Contains(low, "teams") || low == "ms-teams":
		return "teams", "Teams"
	case low == "zoom":
		return "zoom", "Zoom"
	case strings.Contains(low, "applemusic") || strings.Contains(low, "itunes"):
		return "applemusic", "Apple Music"
	case strings.Contains(low, "tidal"):
		return "tidal", "TIDAL"
	case strings.Contains(low, "deezer"):
		return "deezer", "Deezer"
	case strings.Contains(low, "foobar"):
		return "foobar2000", "foobar2000"
	case strings.Contains(low, "musicbee"):
		return "musicbee", "MusicBee"
	case strings.Contains(low, "wallpaper"):
		return "wallpaperengine", "Wallpaper Engine"
	case low == "amdrsserv" || strings.Contains(low, "radeonsoftware"):
		return "amdsoftware", "AMD Software"
	case strings.Contains(low, "code"):
		if low == "code" {
			return "vscode", "VS Code"
		}
	}

	// Clean fallback using display name if friendly, otherwise formatted exe stem
	name := disp
	if name == "" || len([]rune(name)) > 26 {
		name = stem
	}
	if name == "" {
		return "", ""
	}
	name = strings.ReplaceAll(name, "_", " ")
	name = strings.ReplaceAll(name, "-", " ")
	if len(name) > 0 && name[0] >= 'a' && name[0] <= 'z' {
		name = strings.ToUpper(name[:1]) + name[1:]
	}
	if len([]rune(name)) > 22 {
		r := []rune(name)
		name = strings.TrimSpace(string(r[:21])) + "…"
	}
	return low, name
}

func resolveSessionKeyAndName(ctrl, ctrl2 uintptr) (key, name string, isSystem bool) {
	if ctrl2 != 0 {
		v2 := (*comObject)(unsafe.Pointer(ctrl2)).vtbl
		if hr, _, _ := syscall.SyscallN(v2[15], ctrl2); hr == 0 { // IsSystemSoundsSession == S_OK
			return "system", "System Sounds", true
		}
	}

	var dispName string
	if ctrl != 0 {
		v1 := (*comObject)(unsafe.Pointer(ctrl)).vtbl
		var dnPtr uintptr
		if hr, _, _ := syscall.SyscallN(v1[4], ctrl, uintptr(unsafe.Pointer(&dnPtr))); hr == 0 && dnPtr != 0 { // GetDisplayName
			dispName = readCoTaskString(dnPtr)
		}
	}

	var exeStem string
	if ctrl2 != 0 {
		v2 := (*comObject)(unsafe.Pointer(ctrl2)).vtbl
		var pid uint32
		if hr, _, _ := syscall.SyscallN(v2[14], ctrl2, uintptr(unsafe.Pointer(&pid))); hr == 0 && pid != 0 { // GetProcessId
			exeStem = processExeBaseByPID(pid)
		}
		if exeStem == "" {
			var sidPtr uintptr
			if hr, _, _ := syscall.SyscallN(v2[12], ctrl2, uintptr(unsafe.Pointer(&sidPtr))); hr == 0 && sidPtr != 0 { // GetSessionIdentifier
				sid := readCoTaskString(sidPtr)
				if idx := strings.LastIndexAny(sid, `\/`); idx >= 0 && idx+1 < len(sid) {
					rest := sid[idx+1:]
					if dot := strings.Index(strings.ToLower(rest), ".exe"); dot > 0 {
						exeStem = rest[:dot]
					}
				}
			}
		}
	}

	k, lbl := FriendlyProcessName(exeStem, dispName, false)
	return k, lbl, false
}

// queryAppAudioSessions enumerates per-application audio sessions on defDev using
// IAudioSessionManager2 + IAudioSessionControl2 + ISimpleAudioVolume.
func queryAppAudioSessions(defDev uintptr) []AppAudioSession {
	if defDev == 0 {
		return nil
	}
	dVtbl := (*comObject)(unsafe.Pointer(defDev)).vtbl
	var mgr2 uintptr
	hr, _, _ := syscall.SyscallN(
		dVtbl[3], defDev, // Activate
		uintptr(unsafe.Pointer(&iidIAudioSessionManager2)),
		clsctxAll, 0,
		uintptr(unsafe.Pointer(&mgr2)),
	)
	if hr != 0 || mgr2 == 0 {
		return nil
	}
	defer comRelease(mgr2)

	mVtbl := (*comObject)(unsafe.Pointer(mgr2)).vtbl
	var sessEnum uintptr
	hr, _, _ = syscall.SyscallN(mVtbl[5], mgr2, uintptr(unsafe.Pointer(&sessEnum))) // GetSessionEnumerator
	if hr != 0 || sessEnum == 0 {
		return nil
	}
	defer comRelease(sessEnum)

	eVtbl := (*comObject)(unsafe.Pointer(sessEnum)).vtbl
	var count int32
	if hr, _, _ = syscall.SyscallN(eVtbl[3], sessEnum, uintptr(unsafe.Pointer(&count))); hr != 0 || count <= 0 {
		return nil
	}
	if count > 48 {
		count = 48
	}

	byKey := make(map[string]*AppAudioSession)
	for i := int32(0); i < count; i++ {
		var ctrl uintptr
		if hr, _, _ = syscall.SyscallN(eVtbl[4], sessEnum, uintptr(i), uintptr(unsafe.Pointer(&ctrl))); hr != 0 || ctrl == 0 {
			continue
		}

		cVtbl := (*comObject)(unsafe.Pointer(ctrl)).vtbl
		var state uint32
		if hr, _, _ := syscall.SyscallN(cVtbl[3], ctrl, uintptr(unsafe.Pointer(&state))); hr != 0 || state == audioSessionStateExpired {
			comRelease(ctrl)
			continue
		}

		ctrl2 := comQueryInterface(ctrl, &iidIAudioSessionControl2)
		simpleVol := comQueryInterface(ctrl, &iidISimpleAudioVolume)
		if simpleVol == 0 {
			comRelease(ctrl2)
			comRelease(ctrl)
			continue
		}

		key, name, isSys := resolveSessionKeyAndName(ctrl, ctrl2)
		if key == "" || key == "vylt" {
			comRelease(simpleVol)
			comRelease(ctrl2)
			comRelease(ctrl)
			continue
		}

		vVtbl := (*comObject)(unsafe.Pointer(simpleVol)).vtbl
		var vol float32 = 1.0
		if hr2, _, _ := syscall.SyscallN(vVtbl[4], simpleVol, uintptr(unsafe.Pointer(&vol))); hr2 == 0 { // GetMasterVolume
			if vol < 0 {
				vol = 0
			}
			if vol > 1 {
				vol = 1
			}
		}
		var muted int32
		syscall.SyscallN(vVtbl[6], simpleVol, uintptr(unsafe.Pointer(&muted))) // GetMute

		isActive := state == audioSessionStateActive
		if existing, ok := byKey[key]; ok {
			// Prefer active session's state when an app (e.g. Chrome/Discord) spawns multiple sessions
			if isActive && !existing.Active {
				existing.Active = true
				existing.Volume = vol
				existing.Muted = muted != 0
			} else if isActive == existing.Active && vol > existing.Volume {
				existing.Volume = vol
			}
		} else {
			byKey[key] = &AppAudioSession{
				Key:    key,
				Name:   name,
				Volume: vol,
				Muted:  muted != 0,
				Active: isActive,
				System: isSys,
			}
		}

		comRelease(simpleVol)
		comRelease(ctrl2)
		comRelease(ctrl)
	}

	out := make([]AppAudioSession, 0, len(byKey))
	for _, s := range byKey {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool {
		// System Sounds always last; active apps first; then alphabetical
		if out[i].System != out[j].System {
			return !out[i].System
		}
		if out[i].Active != out[j].Active {
			return out[i].Active
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func mutateAppSessions(appKey string, fn func(simpleVol uintptr) bool) bool {
	if appKey == "" {
		return false
	}
	enum := createMMDeviceEnumerator()
	if enum == 0 {
		return false
	}
	defer comRelease(enum)

	eVtbl := (*comObject)(unsafe.Pointer(enum)).vtbl
	var defDev uintptr
	hr, _, _ := syscall.SyscallN(eVtbl[4], enum, eRender, eMultimedia, uintptr(unsafe.Pointer(&defDev)))
	if hr != 0 || defDev == 0 {
		return false
	}
	defer comRelease(defDev)

	dVtbl := (*comObject)(unsafe.Pointer(defDev)).vtbl
	var mgr2 uintptr
	hr, _, _ = syscall.SyscallN(
		dVtbl[3], defDev,
		uintptr(unsafe.Pointer(&iidIAudioSessionManager2)),
		clsctxAll, 0,
		uintptr(unsafe.Pointer(&mgr2)),
	)
	if hr != 0 || mgr2 == 0 {
		return false
	}
	defer comRelease(mgr2)

	mVtbl := (*comObject)(unsafe.Pointer(mgr2)).vtbl
	var sessEnum uintptr
	hr, _, _ = syscall.SyscallN(mVtbl[5], mgr2, uintptr(unsafe.Pointer(&sessEnum)))
	if hr != 0 || sessEnum == 0 {
		return false
	}
	defer comRelease(sessEnum)

	seVtbl := (*comObject)(unsafe.Pointer(sessEnum)).vtbl
	var count int32
	if hr, _, _ = syscall.SyscallN(seVtbl[3], sessEnum, uintptr(unsafe.Pointer(&count))); hr != 0 || count <= 0 {
		return false
	}
	if count > 48 {
		count = 48
	}

	okAny := false
	for i := int32(0); i < count; i++ {
		var ctrl uintptr
		if hr, _, _ = syscall.SyscallN(seVtbl[4], sessEnum, uintptr(i), uintptr(unsafe.Pointer(&ctrl))); hr != 0 || ctrl == 0 {
			continue
		}
		ctrl2 := comQueryInterface(ctrl, &iidIAudioSessionControl2)
		key, _, _ := resolveSessionKeyAndName(ctrl, ctrl2)
		if key == appKey {
			if simpleVol := comQueryInterface(ctrl, &iidISimpleAudioVolume); simpleVol != 0 {
				if fn(simpleVol) {
					okAny = true
				}
				comRelease(simpleVol)
			}
		}
		comRelease(ctrl2)
		comRelease(ctrl)
	}
	return okAny
}

func setAppSessionVolume(appKey string, level float32) bool {
	if level < 0 {
		level = 0
	}
	if level > 1 {
		level = 1
	}
	return mutateAppSessions(appKey, func(simpleVol uintptr) bool {
		if level > 0 {
			vVtbl := (*comObject)(unsafe.Pointer(simpleVol)).vtbl
			syscall.SyscallN(vVtbl[5], simpleVol, 0, 0) // SetMute(FALSE, NULL)
		}
		return callSimpleAudioSetMasterVolume(simpleVol, level)
	})
}

func toggleAppSessionMute(appKey string) bool {
	// Determine unified next mute state from the first matching session
	nextMute := int32(-1)
	return mutateAppSessions(appKey, func(simpleVol uintptr) bool {
		vVtbl := (*comObject)(unsafe.Pointer(simpleVol)).vtbl
		if nextMute < 0 {
			var cur int32
			if hr, _, _ := syscall.SyscallN(vVtbl[6], simpleVol, uintptr(unsafe.Pointer(&cur))); hr != 0 {
				return false
			}
			if cur != 0 {
				nextMute = 0
			} else {
				nextMute = 1
			}
		}
		hr, _, _ := syscall.SyscallN(vVtbl[5], simpleVol, uintptr(nextMute), 0) // SetMute
		return hr == 0
	})
}
