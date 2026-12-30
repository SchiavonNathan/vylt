//go:build windows

package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"vylt/internal/appenv"
	"vylt/internal/brand"
	"vylt/internal/wincom"
)

var (
	modCombaseUI               = syscall.NewLazyDLL("combase.dll")
	procUIRoInitialize         = modCombaseUI.NewProc("RoInitialize")
	procUIRoActivateInstance   = modCombaseUI.NewProc("RoActivateInstance")
	procUIRoGetActivationFact  = modCombaseUI.NewProc("RoGetActivationFactory")
	procUIWindowsCreateString  = modCombaseUI.NewProc("WindowsCreateString")
	procUIWindowsDeleteString  = modCombaseUI.NewProc("WindowsDeleteString")
	procUIWindowsGetStringRaw  = modCombaseUI.NewProc("WindowsGetStringRawBuffer")

	procRegCreateKeyExWUI = modAdvapi32.NewProc("RegCreateKeyExW")
	procRegSetValueExWUI  = modAdvapi32.NewProc("RegSetValueExW")
)

const (
	vyltAppUserModelID = "Vylt.BatteryMonitor"

	qunsPresentationMode = 4
	qunsQuietTime        = 6

	uiRoInitMultithreaded = 1
	uiHrSOk               = 0x00000000
	uiHrENoInterface      = 0x80004002
	regKeyWriteUI         = 0x20006
	regSZUI               = 1
)

type uiWinGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	uiIIDIUnknown = uiWinGUID{
		Data1: 0x00000000, Data2: 0x0000, Data3: 0x0000,
		Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
	uiIIDIAgileObject = uiWinGUID{
		Data1: 0x94EA2B94, Data2: 0xE9CC, Data3: 0x49E0,
		Data4: [8]byte{0xC0, 0xFF, 0xEE, 0x64, 0xCA, 0x8F, 0x5B, 0x90},
	}
	uiIIDIXmlDocumentIO = uiWinGUID{
		Data1: 0x6CD0E74E, Data2: 0xEE65, Data3: 0x4489,
		Data4: [8]byte{0x9E, 0xBF, 0xCA, 0x43, 0xE8, 0x7B, 0xA6, 0x37},
	}
	uiIIDIToastNotificationManagerStatics = uiWinGUID{
		Data1: 0x50AC103F, Data2: 0xD235, Data3: 0x4598,
		Data4: [8]byte{0xBB, 0xEF, 0x98, 0xFE, 0x4D, 0x1A, 0x3A, 0xD4},
	}
	uiIIDIToastNotificationFactory = uiWinGUID{
		Data1: 0x04124B20, Data2: 0x82C6, Data3: 0x4229,
		Data4: [8]byte{0xB1, 0x09, 0xFD, 0x9E, 0xD4, 0x66, 0x2B, 0x53},
	}
	uiIIDIToastNotification2 = uiWinGUID{
		Data1: 0x9DFB9FD1, Data2: 0x143A, Data3: 0x490E,
		Data4: [8]byte{0x90, 0xBF, 0xB9, 0xFB, 0xA7, 0x13, 0x2D, 0xE7},
	}
	uiIIDToastActivatedHandler = uiWinGUID{
		Data1: 0xAB54DE2D, Data2: 0x97D9, Data3: 0x5528,
		Data4: [8]byte{0xB6, 0xAD, 0x10, 0x5A, 0xFE, 0x15, 0x65, 0x30},
	}
	uiIIDIToastActivatedEventArgs = uiWinGUID{
		Data1: 0xE3BF92F3, Data2: 0xC197, Data3: 0x436F,
		Data4: [8]byte{0x82, 0x65, 0x06, 0x25, 0x82, 0x4F, 0x8D, 0xAC},
	}
)

func uiComQI(obj uintptr, iid *uiWinGUID) uintptr {
	return wincom.QueryInterface(obj, unsafe.Pointer(iid))
}

func uiComRelease(obj uintptr) {
	wincom.Release(obj)
}

func uiCreateHString(s string) (uintptr, error) {
	return wincom.CreateHString(s)
}

func uiDeleteHString(hs uintptr) {
	wincom.DeleteHString(hs)
}

func uiReadHString(hs uintptr) string {
	return wincom.HStringToString(hs)
}

type toastHandlerVtbl struct {
	queryInterface uintptr
	addRef         uintptr
	release        uintptr
	invoke         uintptr
}

type toastHandlerCOM struct {
	vtbl *toastHandlerVtbl
	refs int32
}

var (
	toastInitOnce    sync.Once
	toastActionMu    sync.RWMutex
	toastActionCB    func(action, deviceID string)
	toastRefsMu      sync.Mutex
	toastRetained    []uintptr
	toastHandlerOnce sync.Once
	toastStaticVtbl  toastHandlerVtbl
	toastStaticObj   toastHandlerCOM
)

func initToastHandler() uintptr {
	toastHandlerOnce.Do(func() {
		toastStaticVtbl = toastHandlerVtbl{
			queryInterface: syscall.NewCallback(toastHandlerQI),
			addRef:         syscall.NewCallback(toastHandlerAddRef),
			release:        syscall.NewCallback(toastHandlerRelease),
			invoke:         syscall.NewCallback(toastHandlerInvoke),
		}
		toastStaticObj = toastHandlerCOM{vtbl: &toastStaticVtbl, refs: 1}
	})
	return uintptr(unsafe.Pointer(&toastStaticObj))
}

func uiGuidEq(a, b *uiWinGUID) bool {
	return a.Data1 == b.Data1 && a.Data2 == b.Data2 && a.Data3 == b.Data3 && a.Data4 == b.Data4
}

func toastHandlerQI(this, riid, ppv uintptr) uintptr {
	if ppv == 0 || riid == 0 {
		return uiHrENoInterface
	}
	g := (*uiWinGUID)(wincom.Ptr(riid))
	if uiGuidEq(g, &uiIIDIUnknown) || uiGuidEq(g, &uiIIDIAgileObject) || uiGuidEq(g, &uiIIDToastActivatedHandler) {
		*(*uintptr)(wincom.Ptr(ppv)) = this
		toastHandlerAddRef(this)
		return uiHrSOk
	}
	*(*uintptr)(wincom.Ptr(ppv)) = 0
	return uiHrENoInterface
}

func toastHandlerAddRef(this uintptr) uintptr {
	obj := (*toastHandlerCOM)(wincom.Ptr(this))
	return uintptr(atomic.AddInt32(&obj.refs, 1))
}

func toastHandlerRelease(this uintptr) uintptr {
	obj := (*toastHandlerCOM)(wincom.Ptr(this))
	return uintptr(atomic.AddInt32(&obj.refs, -1))
}

func toastHandlerInvoke(this, sender, argsObj uintptr) uintptr {
	defer func() { _ = recover() }()
	if argsObj == 0 {
		return uiHrSOk
	}
	args := uiComQI(argsObj, &uiIIDIToastActivatedEventArgs)
	if args == 0 {
		return uiHrSOk
	}
	defer uiComRelease(args)

	var hsArgs uintptr
	if hr := wincom.Call(args, 6, uintptr(unsafe.Pointer(&hsArgs))); hr == 0 && hsArgs != 0 {
		raw := uiReadHString(hsArgs)
		uiDeleteHString(hsArgs)
		action, devID := parseToastArguments(raw)
		toastActionMu.RLock()
		cb := toastActionCB
		toastActionMu.RUnlock()
		if cb != nil {
			go cb(action, devID)
		}
	}
	return uiHrSOk
}

// parseToastArguments parses toast action strings like "snooze:hid:373B:11D9", "mute:bt:abc", or "open".
func parseToastArguments(raw string) (action, deviceID string) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "open" {
		return "open", ""
	}
	if idx := strings.IndexByte(raw, ':'); idx > 0 {
		return raw[:idx], raw[idx+1:]
	}
	return raw, ""
}

// SetToastActionHandler registers the callback invoked when the user clicks a Windows 11 Toast or its action buttons.
func SetToastActionHandler(cb func(action, deviceID string)) {
	toastActionMu.Lock()
	toastActionCB = cb
	toastActionMu.Unlock()
}

// isNotificationSuppressedByGameMode returns true when the user is in a fullscreen game, presentation, or Windows Quiet Time.
func isNotificationSuppressedByGameMode() bool {
	if procSHQueryUserNotificationState.Find() != nil {
		return false
	}
	var state uint32
	hr, _, _ := procSHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&state)))
	if hr != 0 {
		return false
	}
	return state == qunsBusy || state == qunsRunningD3DFullscreen || state == qunsPresentationMode || state == qunsQuietTime
}

type toastButton struct {
	Label     string
	Arguments string
}

func xmlEscape(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(s)
}

// buildToastXML builds a Windows 11 ToastGeneric XML payload with optional interactive action buttons.
func buildToastXML(title, body, launchArgs string, buttons []toastButton) string {
	return buildToastXMLWithIcon(title, body, launchArgs, "", buttons)
}

// buildToastXMLWithIcon builds a Windows 11 ToastGeneric XML payload with an optional per-toast appLogoOverride icon.
func buildToastXMLWithIcon(title, body, launchArgs, appLogoURI string, buttons []toastButton) string {
	var b strings.Builder
	b.WriteString(`<toast activationType="foreground" launch="`)
	b.WriteString(xmlEscape(launchArgs))
	b.WriteString(`"><visual><binding template="ToastGeneric">`)
	if appLogoURI != "" {
		b.WriteString(`<image placement="appLogoOverride" src="`)
		b.WriteString(xmlEscape(appLogoURI))
		b.WriteString(`"/>`)
	}
	b.WriteString(`<text>`)
	b.WriteString(xmlEscape(title))
	b.WriteString(`</text><text>`)
	b.WriteString(xmlEscape(body))
	b.WriteString(`</text></binding></visual>`)
	if len(buttons) > 0 {
		b.WriteString(`<actions>`)
		for _, btn := range buttons {
			b.WriteString(`<action content="`)
			b.WriteString(xmlEscape(btn.Label))
			b.WriteString(`" arguments="`)
			b.WriteString(xmlEscape(btn.Arguments))
			b.WriteString(`" activationType="foreground"/>`)
		}
		b.WriteString(`</actions>`)
	}
	b.WriteString(`</toast>`)
	return b.String()
}

var (
	toastMoodIconMu    sync.Mutex
	toastMoodIconCache = make(map[brand.Mood]string)
)

// toastMoodFromTag selects the Bento-Bot expression that matches the notification event.
func toastMoodFromTag(tag string) brand.Mood {
	if strings.HasPrefix(tag, "low_") {
		return brand.MoodLow
	}
	if strings.HasPrefix(tag, "full_") {
		return brand.MoodCelebrate
	}
	if strings.HasPrefix(tag, "study_") {
		return brand.MoodFocus
	}
	return brand.MoodDefault
}

// ensureToastMoodIcon writes a crisp 96x96 mood-specific Bento-Bot PNG under %LocalAppData%\Vylt
// and returns its file:/// URI for ToastGeneric appLogoOverride.
func ensureToastMoodIcon(mood brand.Mood) string {
	toastMoodIconMu.Lock()
	if cached, ok := toastMoodIconCache[mood]; ok {
		toastMoodIconMu.Unlock()
		return cached
	}
	toastMoodIconMu.Unlock()

	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return ""
	}
	dir := filepath.Join(base, "Vylt")
	_ = os.MkdirAll(dir, 0o755)
	filename := "vylt-toast-happy.png"
	switch mood {
	case brand.MoodLow:
		filename = "vylt-toast-low.png"
	case brand.MoodCharging:
		filename = "vylt-toast-charging.png"
	case brand.MoodCelebrate:
		filename = "vylt-toast-celebrate.png"
	case brand.MoodFocus:
		filename = "vylt-toast-focus.png"
	}
	p := filepath.Join(dir, filename)
	if f, err := os.Create(p); err == nil {
		_ = png.Encode(f, brand.RenderBentoBot(96, mood))
		_ = f.Close()
		uri := "file:///" + filepath.ToSlash(p)
		toastMoodIconMu.Lock()
		toastMoodIconCache[mood] = uri
		toastMoodIconMu.Unlock()
		return uri
	}
	return ""
}

func ensureToastAUMIDRegistered() {
	toastInitOnce.Do(func() {
		// Write crisp 64x64 Vylt PNG icon for Action Center / Toast header
		iconPath := ""
		if base := os.Getenv("LOCALAPPDATA"); base != "" {
			dir := filepath.Join(base, "Vylt")
			_ = os.MkdirAll(dir, 0o755)
			p := filepath.Join(dir, "vylt-toast.png")
			if c := newCanvas(0, 64, 64); c != nil {
				c.Clear(rgbaCol(0, 0, 0, 0))
				c.DrawVyltLogo(4, 4, 56, rgb(56, 189, 248), rgb(6, 182, 212))
				if f, err := os.Create(p); err == nil {
					_ = png.Encode(f, c.ToImage())
					_ = f.Close()
					iconPath = p
				}
				c.Close()
			}
		}

		subKey, _ := syscall.UTF16PtrFromString(`Software\Classes\AppUserModelId\` + vyltAppUserModelID)
		var hKey uintptr
		var disp uint32
		r, _, _ := procRegCreateKeyExWUI.Call(
			hkeyCurrentUser,
			uintptr(unsafe.Pointer(subKey)),
			0, 0, 0,
			regKeyWriteUI,
			0,
			uintptr(unsafe.Pointer(&hKey)),
			uintptr(unsafe.Pointer(&disp)),
		)
		if r != 0 {
			return
		}
		defer procRegCloseKey.Call(hKey)

		setSZ := func(name, val string) {
			if val == "" {
				return
			}
			nPtr, _ := syscall.UTF16PtrFromString(name)
			data, _ := syscall.UTF16FromString(val)
			procRegSetValueExWUI.Call(hKey, uintptr(unsafe.Pointer(nPtr)), 0, regSZUI, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
		}
		setSZ("DisplayName", "Vylt")
		setSZ("IconUri", iconPath)
	})
}

func retainToastObject(toast uintptr) {
	toastRefsMu.Lock()
	defer toastRefsMu.Unlock()
	toastRetained = append(toastRetained, toast)
	// Keep up to 8 recent toasts alive for Action Center button clicks
	for len(toastRetained) > 8 {
		old := toastRetained[0]
		toastRetained = toastRetained[1:]
		uiComRelease(old)
	}
}

func releaseAllRetainedToasts() {
	toastRefsMu.Lock()
	defer toastRefsMu.Unlock()
	for _, t := range toastRetained {
		uiComRelease(t)
	}
	toastRetained = nil
}

// showNativeWin11Toast displays a native Windows 11 WinRT Toast notification with interactive buttons.
// Returns true if successfully handed to Windows Notification Center, false to trigger tray balloon fallback.
func showNativeWin11Toast(tag, title, body string, buttons []toastButton) bool {
	if err := modCombaseUI.Load(); err != nil {
		return false
	}
	if procUIRoActivateInstance.Find() != nil || procUIRoGetActivationFact.Find() != nil {
		return false
	}

	storeManaged := appenv.IsStoreManaged()
	if !storeManaged {
		ensureToastAUMIDRegistered()
	}
	// Ensure WinRT is initialized on this thread (S_OK or S_FALSE or RPC_E_CHANGED_MODE are all usable)
	procUIRoInitialize.Call(uiRoInitMultithreaded)

	// 1) Create XmlDocument & load toast XML
	xmlCls, err := uiCreateHString("Windows.Data.Xml.Dom.XmlDocument")
	if err != nil {
		return false
	}
	defer uiDeleteHString(xmlCls)

	var xmlDoc uintptr
	if hr, _, _ := procUIRoActivateInstance.Call(xmlCls, uintptr(unsafe.Pointer(&xmlDoc))); hr != 0 || xmlDoc == 0 {
		return false
	}
	defer uiComRelease(xmlDoc)

	xmlIO := uiComQI(xmlDoc, &uiIIDIXmlDocumentIO)
	if xmlIO == 0 {
		return false
	}
	defer uiComRelease(xmlIO)

	appLogoURI := ensureToastMoodIcon(toastMoodFromTag(tag))
	xmlPayload := buildToastXMLWithIcon(title, body, "open", appLogoURI, buttons)
	xmlHS, err := uiCreateHString(xmlPayload)
	if err != nil {
		return false
	}
	defer uiDeleteHString(xmlHS)

	if hr := wincom.Call(xmlIO, 6, xmlHS); hr != 0 {
		return false
	}

	// 2) Create ToastNotification via IToastNotificationFactory
	toastCls, err := uiCreateHString("Windows.UI.Notifications.ToastNotification")
	if err != nil {
		return false
	}
	defer uiDeleteHString(toastCls)

	var toastFactory uintptr
	if hr, _, _ := procUIRoGetActivationFact.Call(
		toastCls,
		uintptr(unsafe.Pointer(&uiIIDIToastNotificationFactory)),
		uintptr(unsafe.Pointer(&toastFactory)),
	); hr != 0 || toastFactory == 0 {
		return false
	}
	defer uiComRelease(toastFactory)

	var toast uintptr
	if hr := wincom.Call(toastFactory, 6, xmlDoc, uintptr(unsafe.Pointer(&toast))); hr != 0 || toast == 0 {
		return false
	}

	// Set Tag/Group so repeat alerts for the same device cleanly replace the old toast
	if tag != "" {
		if t2 := uiComQI(toast, &uiIIDIToastNotification2); t2 != 0 {
			safeTag := sanitizeToastTag(tag)
			if tagHS, err := uiCreateHString(safeTag); err == nil {
				wincom.Call(t2, 6, tagHS) // put_Tag
				uiDeleteHString(tagHS)
			}
			if grpHS, err := uiCreateHString("vylt"); err == nil {
				wincom.Call(t2, 8, grpHS) // put_Group
				uiDeleteHString(grpHS)
			}
			uiComRelease(t2)
		}
	}

	// Attach Activated handler for interactive buttons ("Adiar 1h", "Silenciar")
	handlerPtr := initToastHandler()
	var token int64
	wincom.Call(toast, 11, handlerPtr, uintptr(unsafe.Pointer(&token))) // add_Activated

	// 3) Obtain ToastNotifier via IToastNotificationManagerStatics::CreateToastNotifierWithId
	mgrCls, err := uiCreateHString("Windows.UI.Notifications.ToastNotificationManager")
	if err != nil {
		uiComRelease(toast)
		return false
	}
	defer uiDeleteHString(mgrCls)

	var mgrStatics uintptr
	if hr, _, _ := procUIRoGetActivationFact.Call(
		mgrCls,
		uintptr(unsafe.Pointer(&uiIIDIToastNotificationManagerStatics)),
		uintptr(unsafe.Pointer(&mgrStatics)),
	); hr != 0 || mgrStatics == 0 {
		uiComRelease(toast)
		return false
	}
	defer uiComRelease(mgrStatics)

	var notifier uintptr
	if storeManaged {
		// MSIX / Store package: use CreateToastNotifier() (slot 6) to bind to the official package AUMID.
		if hr := wincom.Call(mgrStatics, 6, uintptr(unsafe.Pointer(&notifier))); hr != 0 || notifier == 0 {
			uiComRelease(toast)
			return false
		}
	} else {
		appIDHS, err := uiCreateHString(vyltAppUserModelID)
		if err != nil {
			uiComRelease(toast)
			return false
		}
		defer uiDeleteHString(appIDHS)

		// Unpackaged Win32: use CreateToastNotifierWithId(appID) (slot 7).
		if hr := wincom.Call(mgrStatics, 7, appIDHS, uintptr(unsafe.Pointer(&notifier))); hr != 0 || notifier == 0 {
			uiComRelease(toast)
			return false
		}
	}
	defer uiComRelease(notifier)

	// 4) Show the toast!
	if hr := wincom.Call(notifier, 6, toast); hr != 0 {
		uiComRelease(toast)
		return false
	}

	retainToastObject(toast)
	return true
}

func sanitizeToastTag(raw string) string {
	// Windows Toast Tag max length is 64 chars
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
		if b.Len() >= 56 {
			break
		}
	}
	if b.Len() == 0 {
		return "vylt"
	}
	return b.String()
}
