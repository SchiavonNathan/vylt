//go:build windows

package media

import (
	"math"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modOle32             = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx   = modOle32.NewProc("CoInitializeEx")
	procCoCreateInstance = modOle32.NewProc("CoCreateInstance")
	procCoTaskMemFree    = modOle32.NewProc("CoTaskMemFree")
	procPropVariantClear = modOle32.NewProc("PropVariantClear")
)

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type propertyKey struct {
	FmtID winGUID
	PID   uint32
}

type propVariant struct {
	VT         uint16
	Reserved1  uint16
	Reserved2  uint16
	Reserved3  uint16
	Val        uintptr
	ValHi      uintptr
}

const (
	clsctxAll        = 0x17
	eRender          = 0
	eConsole         = 0
	eMultimedia      = 1
	eCommunications  = 2
	deviceStateActive = 0x00000001
	stgmRead         = 0
	vtLPWSTR         = 31
)

var (
	// CLSID_MMDeviceEnumerator: {BCDE0395-E52F-467C-8E3D-C4579291692E}
	clsidMMDeviceEnumerator = winGUID{
		Data1: 0xBCDE0395, Data2: 0xE52F, Data3: 0x467C,
		Data4: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E},
	}
	// IID_IMMDeviceEnumerator: {A95664D2-9614-4F35-A746-DE8DB63617E6}
	iidIMMDeviceEnumerator = winGUID{
		Data1: 0xA95664D2, Data2: 0x9614, Data3: 0x4F35,
		Data4: [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6},
	}
	// IID_IAudioEndpointVolume: {5CDF2C82-841E-4546-9722-0CF74078229A}
	iidIAudioEndpointVolume = winGUID{
		Data1: 0x5CDF2C82, Data2: 0x841E, Data3: 0x4546,
		Data4: [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A},
	}
	// PKEY_Device_FriendlyName: {A45C254E-DF1C-4EFD-8020-67D146A850E0}, 14
	pkeyDeviceFriendlyName = propertyKey{
		FmtID: winGUID{
			Data1: 0xA45C254E, Data2: 0xDF1C, Data3: 0x4EFD,
			Data4: [8]byte{0x80, 0x20, 0x67, 0xD1, 0x46, 0xA8, 0x50, 0xE0},
		},
		PID: 14,
	}
	// CLSID_PolicyConfigClient: {870AF99C-171D-4F9E-AF0D-E63DF40C2BC9}
	clsidPolicyConfigClient = winGUID{
		Data1: 0x870AF99C, Data2: 0x171D, Data3: 0x4F9E,
		Data4: [8]byte{0xAF, 0x0D, 0xE6, 0x3D, 0xF4, 0x0C, 0x2B, 0xC9},
	}
	// IID_IPolicyConfig: {F8679F50-850A-41CF-9C72-430F290290C8}
	iidIPolicyConfig = winGUID{
		Data1: 0xF8679F50, Data2: 0x850A, Data3: 0x41CF,
		Data4: [8]byte{0x9C, 0x72, 0x43, 0x0F, 0x29, 0x02, 0x90, 0xC8},
	}
)

type comObject struct {
	vtbl *[32]uintptr
}

func comRelease(obj uintptr) {
	if obj == 0 {
		return
	}
	vtbl := (*comObject)(unsafe.Pointer(obj)).vtbl
	syscall.SyscallN(vtbl[2], obj)
}

func comQueryInterface(obj uintptr, iid *winGUID) uintptr {
	if obj == 0 {
		return 0
	}
	var out uintptr
	vtbl := (*comObject)(unsafe.Pointer(obj)).vtbl
	hr, _, _ := syscall.SyscallN(vtbl[0], obj, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if hr != 0 {
		return 0
	}
	return out
}

func readCoTaskString(ptr uintptr) string {
	if ptr == 0 {
		return ""
	}
	defer procCoTaskMemFree.Call(ptr)
	// Cap scan to 1024 UTF-16 code units
	slice := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), 1024)
	return syscall.UTF16ToString(slice)
}

func readDeviceIDAndName(dev uintptr) (string, string) {
	if dev == 0 {
		return "", ""
	}
	vtbl := (*comObject)(unsafe.Pointer(dev)).vtbl
	var idPtr uintptr
	hr, _, _ := syscall.SyscallN(vtbl[5], dev, uintptr(unsafe.Pointer(&idPtr))) // GetId
	var id string
	if hr == 0 && idPtr != 0 {
		id = readCoTaskString(idPtr)
	}

	var store uintptr
	hr, _, _ = syscall.SyscallN(vtbl[4], dev, stgmRead, uintptr(unsafe.Pointer(&store))) // OpenPropertyStore
	if hr != 0 || store == 0 {
		return id, ""
	}
	defer comRelease(store)

	var pv propVariant
	sVtbl := (*comObject)(unsafe.Pointer(store)).vtbl
	hr, _, _ = syscall.SyscallN(sVtbl[5], store, uintptr(unsafe.Pointer(&pkeyDeviceFriendlyName)), uintptr(unsafe.Pointer(&pv))) // GetValue
	if hr != 0 {
		return id, ""
	}
	defer procPropVariantClear.Call(uintptr(unsafe.Pointer(&pv)))
	if pv.VT == vtLPWSTR && pv.Val != 0 {
		slice := unsafe.Slice((*uint16)(unsafe.Pointer(pv.Val)), 1024)
		return id, syscall.UTF16ToString(slice)
	}
	return id, ""
}

type audioState struct {
	volume      float32
	muted       bool
	outputID    string
	outputName  string
	outputs     []AudioOutput
	appSessions []AppAudioSession
}

func createMMDeviceEnumerator() uintptr {
	var enum uintptr
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)),
		0,
		clsctxAll,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&enum)),
	)
	if hr != 0 {
		return 0
	}
	return enum
}

func queryAudioState() audioState {
	var st audioState
	enum := createMMDeviceEnumerator()
	if enum == 0 {
		return st
	}
	defer comRelease(enum)

	eVtbl := (*comObject)(unsafe.Pointer(enum)).vtbl

	// Default audio output endpoint
	var defDev uintptr
	hr, _, _ := syscall.SyscallN(eVtbl[4], enum, eRender, eMultimedia, uintptr(unsafe.Pointer(&defDev))) // GetDefaultAudioEndpoint
	if hr == 0 && defDev != 0 {
		st.outputID, st.outputName = readDeviceIDAndName(defDev)

		var epVol uintptr
		dVtbl := (*comObject)(unsafe.Pointer(defDev)).vtbl
		hr, _, _ = syscall.SyscallN(
			dVtbl[3], defDev, // Activate
			uintptr(unsafe.Pointer(&iidIAudioEndpointVolume)),
			clsctxAll, 0,
			uintptr(unsafe.Pointer(&epVol)),
		)
		if hr == 0 && epVol != 0 {
			vVtbl := (*comObject)(unsafe.Pointer(epVol)).vtbl
			var vol float32
			if hr2, _, _ := syscall.SyscallN(vVtbl[9], epVol, uintptr(unsafe.Pointer(&vol))); hr2 == 0 { // GetMasterVolumeLevelScalar
				if vol < 0 {
					vol = 0
				}
				if vol > 1 {
					vol = 1
				}
				st.volume = vol
			}
			var muted int32
			if hr2, _, _ := syscall.SyscallN(vVtbl[15], epVol, uintptr(unsafe.Pointer(&muted))); hr2 == 0 { // GetMute
				st.muted = muted != 0
			}
			comRelease(epVol)
		}
		st.appSessions = queryAppAudioSessions(defDev)
		comRelease(defDev)
	}

	// Enumerate all active render endpoints for the output switcher dropdown
	var coll uintptr
	hr, _, _ = syscall.SyscallN(eVtbl[3], enum, eRender, deviceStateActive, uintptr(unsafe.Pointer(&coll))) // EnumAudioEndpoints
	if hr == 0 && coll != 0 {
		cVtbl := (*comObject)(unsafe.Pointer(coll)).vtbl
		var count uint32
		if hr2, _, _ := syscall.SyscallN(cVtbl[3], coll, uintptr(unsafe.Pointer(&count))); hr2 == 0 { // GetCount
			if count > 24 {
				count = 24
			}
			for i := uint32(0); i < count; i++ {
				var dev uintptr
				if hr3, _, _ := syscall.SyscallN(cVtbl[4], coll, uintptr(i), uintptr(unsafe.Pointer(&dev))); hr3 == 0 && dev != 0 { // Item
					id, name := readDeviceIDAndName(dev)
					comRelease(dev)
					if id != "" && name != "" {
						st.outputs = append(st.outputs, AudioOutput{
							ID:        id,
							Name:      name,
							ShortName: ShortOutputName(name),
							IsDefault: id == st.outputID,
						})
					}
				}
			}
		}
		comRelease(coll)
	}

	// Keep active default output pinned at top, followed by alphabetical order
	sort.Slice(st.outputs, func(i, j int) bool {
		if st.outputs[i].IsDefault != st.outputs[j].IsDefault {
			return st.outputs[i].IsDefault
		}
		return strings.ToLower(st.outputs[i].ShortName) < strings.ToLower(st.outputs[j].ShortName)
	})

	return st
}

// callEndpointSetMasterVolumeScalar invokes IAudioEndpointVolume::SetMasterVolumeLevelScalar(float fLevel, LPCGUID pguidEventContext)
// via oleaut32.dll!DispCallFunc so the float32 parameter is marshalled into XMM1 / ABI float registers safely.
func callEndpointSetMasterVolumeScalar(epVol uintptr, level float32) bool {
	if epVol == 0 {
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

	oVft := uintptr(7) * unsafe.Sizeof(uintptr(0)) // IAudioEndpointVolume::SetMasterVolumeLevelScalar
	hr, _, _ := procDispCallFunc.Call(
		epVol,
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

func setEndpointVolumeSteps(epVol uintptr, level float32) bool {
	if epVol == 0 {
		return false
	}
	vVtbl := (*comObject)(unsafe.Pointer(epVol)).vtbl
	var curStep, stepCount uint32
	hr, _, _ := syscall.SyscallN(vVtbl[16], epVol, uintptr(unsafe.Pointer(&curStep)), uintptr(unsafe.Pointer(&stepCount)))
	if hr != 0 || stepCount <= 1 {
		return false
	}
	targetStep := uint32(math.Round(float64(level) * float64(stepCount-1)))
	if targetStep >= stepCount {
		targetStep = stepCount - 1
	}
	for curStep < targetStep {
		hr, _, _ = syscall.SyscallN(vVtbl[17], epVol, 0) // VolumeStepUp
		if hr != 0 {
			break
		}
		curStep++
	}
	for curStep > targetStep {
		hr, _, _ = syscall.SyscallN(vVtbl[18], epVol, 0) // VolumeStepDown
		if hr != 0 {
			break
		}
		curStep--
	}
	return true
}

func applyEndpointVolume(epVol uintptr, level float32, unmute bool) bool {
	if epVol == 0 {
		return false
	}
	if level < 0 {
		level = 0
	}
	if level > 1 {
		level = 1
	}
	if unmute && level > 0 {
		vVtbl := (*comObject)(unsafe.Pointer(epVol)).vtbl
		syscall.SyscallN(vVtbl[14], epVol, 0, 0) // SetMute(FALSE, NULL)
	}
	if callEndpointSetMasterVolumeScalar(epVol, level) {
		return true
	}
	return setEndpointVolumeSteps(epVol, level)
}

// audioEndpointCache caches the default audio endpoint's IAudioEndpointVolume on the
// Manager's dedicated MTA COM thread so slider drags apply in a single ~0.1ms COM call
// instead of recreating COM enumerators and stepping volume up to 50 times per drag tick.
type audioEndpointCache struct {
	enum     uintptr
	epVol    uintptr
	outputID string
}

func (c *audioEndpointCache) invalidateEndpoint() {
	if c.epVol != 0 {
		comRelease(c.epVol)
		c.epVol = 0
	}
	c.outputID = ""
}

func (c *audioEndpointCache) close() {
	c.invalidateEndpoint()
	if c.enum != 0 {
		comRelease(c.enum)
		c.enum = 0
	}
}

func (c *audioEndpointCache) syncOutputID(outputID string) {
	if c.outputID != "" && outputID != "" && c.outputID != outputID {
		c.invalidateEndpoint()
	}
}

func (c *audioEndpointCache) ensureEndpoint() uintptr {
	if c.epVol != 0 {
		return c.epVol
	}
	if c.enum == 0 {
		c.enum = createMMDeviceEnumerator()
		if c.enum == 0 {
			return 0
		}
	}
	eVtbl := (*comObject)(unsafe.Pointer(c.enum)).vtbl
	var defDev uintptr
	hr, _, _ := syscall.SyscallN(eVtbl[4], c.enum, eRender, eMultimedia, uintptr(unsafe.Pointer(&defDev)))
	if hr != 0 || defDev == 0 {
		return 0
	}
	defer comRelease(defDev)

	id, _ := readDeviceIDAndName(defDev)
	var epVol uintptr
	dVtbl := (*comObject)(unsafe.Pointer(defDev)).vtbl
	hr, _, _ = syscall.SyscallN(dVtbl[3], defDev, uintptr(unsafe.Pointer(&iidIAudioEndpointVolume)), clsctxAll, 0, uintptr(unsafe.Pointer(&epVol)))
	if hr != 0 || epVol == 0 {
		return 0
	}
	c.epVol = epVol
	c.outputID = id
	return c.epVol
}

func (c *audioEndpointCache) setVolume(level float32, unmute bool) bool {
	if ep := c.ensureEndpoint(); ep != 0 {
		if applyEndpointVolume(ep, level, unmute) {
			return true
		}
		// Endpoint may have been invalidated (e.g. device unplugged/switched): re-acquire once.
		c.invalidateEndpoint()
	}
	if ep := c.ensureEndpoint(); ep != 0 {
		return applyEndpointVolume(ep, level, unmute)
	}
	return false
}

func setSystemVolume(level float32) bool {
	if level < 0 {
		level = 0
	}
	if level > 1 {
		level = 1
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

	var epVol uintptr
	dVtbl := (*comObject)(unsafe.Pointer(defDev)).vtbl
	hr, _, _ = syscall.SyscallN(dVtbl[3], defDev, uintptr(unsafe.Pointer(&iidIAudioEndpointVolume)), clsctxAll, 0, uintptr(unsafe.Pointer(&epVol)))
	if hr != 0 || epVol == 0 {
		return false
	}
	defer comRelease(epVol)

	return applyEndpointVolume(epVol, level, level > 0)
}

func toggleSystemMute() bool {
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

	var epVol uintptr
	dVtbl := (*comObject)(unsafe.Pointer(defDev)).vtbl
	hr, _, _ = syscall.SyscallN(dVtbl[3], defDev, uintptr(unsafe.Pointer(&iidIAudioEndpointVolume)), clsctxAll, 0, uintptr(unsafe.Pointer(&epVol)))
	if hr != 0 || epVol == 0 {
		return false
	}
	defer comRelease(epVol)

	vVtbl := (*comObject)(unsafe.Pointer(epVol)).vtbl
	var muted int32
	if hr, _, _ = syscall.SyscallN(vVtbl[15], epVol, uintptr(unsafe.Pointer(&muted))); hr != 0 {
		return false
	}
	next := uintptr(1)
	if muted != 0 {
		next = 0
	}
	hr, _, _ = syscall.SyscallN(vVtbl[14], epVol, next, 0) // SetMute
	return hr == 0
}

func setDefaultAudioOutput(deviceID string) bool {
	if deviceID == "" {
		return false
	}
	var policy uintptr
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidPolicyConfigClient)),
		0,
		clsctxAll,
		uintptr(unsafe.Pointer(&iidIPolicyConfig)),
		uintptr(unsafe.Pointer(&policy)),
	)
	if hr != 0 || policy == 0 {
		return false
	}
	defer comRelease(policy)

	u16, err := syscall.UTF16PtrFromString(deviceID)
	if err != nil {
		return false
	}
	pVtbl := (*comObject)(unsafe.Pointer(policy)).vtbl
	ok := false
	for _, role := range []uintptr{eConsole, eMultimedia, eCommunications} {
		hr, _, _ = syscall.SyscallN(pVtbl[13], policy, uintptr(unsafe.Pointer(u16)), role) // SetDefaultEndpoint
		if hr == 0 {
			ok = true
		}
	}
	return ok
}
