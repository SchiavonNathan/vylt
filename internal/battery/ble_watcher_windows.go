//go:build windows

package battery

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/wincom"
)

var (
	modCombase                  = syscall.NewLazyDLL("combase.dll")
	procRoInitialize            = modCombase.NewProc("RoInitialize")
	procRoUninitialize          = modCombase.NewProc("RoUninitialize")
	procRoActivateInstance      = modCombase.NewProc("RoActivateInstance")
	procWindowsCreateString     = modCombase.NewProc("WindowsCreateString")
	procWindowsDeleteString     = modCombase.NewProc("WindowsDeleteString")
	procWindowsGetStringRawBuf  = modCombase.NewProc("WindowsGetStringRawBuffer")
)

const (
	roInitMultithreaded = 1
	bleScanPassive      = 0

	// Bluetooth SIG Company IDs & AD Data Types
	bleCompanyApple       uint16 = 0x004C
	bleADTypeServiceData  byte   = 0x16
	bleUUIDFastPairLo     byte   = 0x2C
	bleUUIDFastPairHi     byte   = 0xFE

	hrSOk          = 0x00000000
	hrENoInterface = 0x80004002
)

var (
	iidIUnknown = winGUID{
		Data1: 0x00000000, Data2: 0x0000, Data3: 0x0000,
		Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
	}
	iidIAgileObject = winGUID{
		Data1: 0x94EA2B94, Data2: 0xE9CC, Data3: 0x49E0,
		Data4: [8]byte{0xC0, 0xFF, 0xEE, 0x64, 0xCA, 0x8F, 0x5B, 0x90},
	}
	iidBLEWatcher = winGUID{
		Data1: 0xA6AC336F, Data2: 0xF3D3, Data3: 0x4297,
		Data4: [8]byte{0x8D, 0x6C, 0xC8, 0x1E, 0xA6, 0x62, 0x3F, 0x40},
	}
	iidBLEReceivedHandler = winGUID{
		Data1: 0x90EB4ECA, Data2: 0xD465, Data3: 0x5EA0,
		Data4: [8]byte{0xA6, 0x1C, 0x03, 0x3C, 0x8C, 0x5E, 0xCE, 0xF2},
	}
	iidIBufferByteAccess = winGUID{
		Data1: 0x905A0FEF, Data2: 0xBC53, Data3: 0x11DF,
		Data4: [8]byte{0x8C, 0x49, 0x00, 0x1E, 0x4F, 0xC6, 0x86, 0xDA},
	}
)

func comQueryInterface(obj uintptr, iid *winGUID) uintptr {
	return wincom.QueryInterface(obj, unsafe.Pointer(iid))
}

func comRelease(obj uintptr) {
	wincom.Release(obj)
}

func createHString(s string) (uintptr, error) {
	return wincom.CreateHString(s)
}

func deleteHString(hs uintptr) {
	wincom.DeleteHString(hs)
}

func readHString(hs uintptr) string {
	return wincom.HStringToString(hs)
}

func readIBufferBytes(ibuf uintptr) []byte {
	if ibuf == 0 {
		return nil
	}
	var length uint32
	if hr := wincom.Call(ibuf, 7, uintptr(unsafe.Pointer(&length))); hr != 0 || length == 0 || length > 4096 { // IBuffer::get_Length
		return nil
	}
	byteAccess := comQueryInterface(ibuf, &iidIBufferByteAccess)
	if byteAccess == 0 {
		return nil
	}
	defer comRelease(byteAccess)

	var rawPtr uintptr
	if hr := wincom.Call(byteAccess, 3, uintptr(unsafe.Pointer(&rawPtr))); hr != 0 || rawPtr == 0 { // IBufferByteAccess::Buffer
		return nil
	}
	src := wincom.SliceBytes(rawPtr, int(length))
	cp := make([]byte, length)
	copy(cp, src)
	return cp
}

// Package-pinned COM handler singleton for WinRT BLE advertisement callbacks.
type bleHandlerVtbl struct {
	queryInterface uintptr
	addRef         uintptr
	release        uintptr
	invoke         uintptr
}

type bleHandlerCOM struct {
	vtbl *bleHandlerVtbl
	refs int32
}

var (
	bleCallbackMu     sync.RWMutex
	bleActiveCallback func()
	bleLastNotify     time.Time

	bleVtblOnce   sync.Once
	bleStaticVtbl bleHandlerVtbl
	bleStaticObj  bleHandlerCOM
)

func initBLEHandlerSingleton() uintptr {
	bleVtblOnce.Do(func() {
		bleStaticVtbl = bleHandlerVtbl{
			queryInterface: syscall.NewCallback(bleHandlerQI),
			addRef:         syscall.NewCallback(bleHandlerAddRef),
			release:        syscall.NewCallback(bleHandlerRelease),
			invoke:         syscall.NewCallback(bleHandlerInvoke),
		}
		bleStaticObj = bleHandlerCOM{
			vtbl: &bleStaticVtbl,
			refs: 1,
		}
	})
	return uintptr(unsafe.Pointer(&bleStaticObj))
}

func guidEqual(a, b *winGUID) bool {
	return a.Data1 == b.Data1 && a.Data2 == b.Data2 && a.Data3 == b.Data3 && a.Data4 == b.Data4
}

func bleHandlerQI(this, riid, ppv uintptr) uintptr {
	if ppv == 0 || riid == 0 {
		return hrENoInterface
	}
	g := (*winGUID)(wincom.Ptr(riid))
	if guidEqual(g, &iidIUnknown) || guidEqual(g, &iidIAgileObject) || guidEqual(g, &iidBLEReceivedHandler) {
		*(*uintptr)(wincom.Ptr(ppv)) = this
		bleHandlerAddRef(this)
		return hrSOk
	}
	*(*uintptr)(wincom.Ptr(ppv)) = 0
	return hrENoInterface
}

func bleHandlerAddRef(this uintptr) uintptr {
	obj := (*bleHandlerCOM)(wincom.Ptr(this))
	return uintptr(atomic.AddInt32(&obj.refs, 1))
}

func bleHandlerRelease(this uintptr) uintptr {
	obj := (*bleHandlerCOM)(wincom.Ptr(this))
	return uintptr(atomic.AddInt32(&obj.refs, -1))
}

func bleHandlerInvoke(this, sender, args uintptr) uintptr {
	if args == 0 {
		return hrSOk
	}
	defer func() {
		_ = recover()
	}()

	var addr uint64
	if hr := wincom.Call(args, 7, uintptr(unsafe.Pointer(&addr))); hr != 0 { // get_BluetoothAddress
		return hrSOk
	}
	var adv uintptr
	if hr := wincom.Call(args, 10, uintptr(unsafe.Pointer(&adv))); hr != 0 || adv == 0 { // get_Advertisement
		return hrSOk
	}
	defer comRelease(adv)

	var hsName uintptr
	wincom.Call(adv, 8, uintptr(unsafe.Pointer(&hsName))) // get_LocalName
	localName := readHString(hsName)
	deleteHString(hsName)

	macID := fmt.Sprintf("%012X", addr)
	now := time.Now()
	updated := false

	// 1) Inspect ManufacturerData (Apple Continuity 0x004C for AirPods / Beats)
	var mfgList uintptr
	if hr := wincom.Call(adv, 11, uintptr(unsafe.Pointer(&mfgList))); hr == 0 && mfgList != 0 {
		var count uint32
		if hr2 := wincom.Call(mfgList, 7, uintptr(unsafe.Pointer(&count))); hr2 == 0 {
			for i := uint32(0); i < count && i < 16; i++ {
				var item uintptr
				if hr3 := wincom.Call(mfgList, 6, uintptr(i), uintptr(unsafe.Pointer(&item))); hr3 != 0 || item == 0 {
					continue
				}
				var companyID uint16
				if hr4 := wincom.Call(item, 6, uintptr(unsafe.Pointer(&companyID))); hr4 == 0 && companyID == bleCompanyApple {
					var ibuf uintptr
					if hr5 := wincom.Call(item, 8, uintptr(unsafe.Pointer(&ibuf))); hr5 == 0 && ibuf != 0 {
						raw := readIBufferBytes(ibuf)
						comRelease(ibuf)
						if model, l, r, c, lc, rc, cc, ok := ParseAppleContinuityBattery(raw); ok {
							name := model
							if localName != "" {
								name = localName
							}
							RecordBLEAdvert(BLEAdvertDevice{
								ID:          "apple:" + macID,
								Name:        name,
								Vendor:      "Apple",
								Protocol:    "Apple Continuity",
								Left:        l,
								Right:       r,
								Case:        c,
								LeftChg:     lc,
								RightChg:    rc,
								CaseChg:     cc,
								LastHeardAt: now,
							})
							updated = true
						}
					}
				}
				comRelease(item)
			}
		}
		comRelease(mfgList)
	}

	// 2) Inspect DataSections (Google Fast Pair Service Data 0x16 / UUID 0xFE2C)
	var secList uintptr
	if hr := wincom.Call(adv, 12, uintptr(unsafe.Pointer(&secList))); hr == 0 && secList != 0 {
		var count uint32
		if hr2 := wincom.Call(secList, 7, uintptr(unsafe.Pointer(&count))); hr2 == 0 {
			for i := uint32(0); i < count && i < 16; i++ {
				var item uintptr
				if hr3 := wincom.Call(secList, 6, uintptr(i), uintptr(unsafe.Pointer(&item))); hr3 != 0 || item == 0 {
					continue
				}
				var dataType byte
				if hr4 := wincom.Call(item, 6, uintptr(unsafe.Pointer(&dataType))); hr4 == 0 && dataType == bleADTypeServiceData {
					var ibuf uintptr
					if hr5 := wincom.Call(item, 8, uintptr(unsafe.Pointer(&ibuf))); hr5 == 0 && ibuf != 0 {
						raw := readIBufferBytes(ibuf)
						comRelease(ibuf)
						if len(raw) >= 7 && raw[0] == bleUUIDFastPairLo && raw[1] == bleUUIDFastPairHi {
							if l, r, c, lc, rc, cc, ok := ParseFastPairBatteryData(raw[2:]); ok {
								name := localName
								if name == "" {
									name = "Fast Pair TWS"
								}
								RecordBLEAdvert(BLEAdvertDevice{
									ID:          "fastpair:" + macID,
									Name:        name,
									Vendor:      "Google Fast Pair",
									Protocol:    "BLE Fast Pair",
									Left:        l,
									Right:       r,
									Case:        c,
									LeftChg:     lc,
									RightChg:    rc,
									CaseChg:     cc,
									LastHeardAt: now,
								})
								updated = true
							}
						}
					}
				}
				comRelease(item)
			}
		}
		comRelease(secList)
	}

	if updated {
		bleCallbackMu.Lock()
		cb := bleActiveCallback
		shouldNotify := cb != nil && now.Sub(bleLastNotify) >= 3*time.Second
		if shouldNotify {
			bleLastNotify = now
		}
		bleCallbackMu.Unlock()
		if shouldNotify {
			go cb()
		}
	}

	return hrSOk
}

// BLEAdvertWatcher runs a passive Windows Runtime BluetoothLEAdvertisementWatcher
// to capture Apple Continuity (AirPods/Beats) and Google Fast Pair TWS battery telemetry
// without active pairing or polling overhead.
type BLEAdvertWatcher struct {
	onUpdate func()
	stopCh   chan struct{}
	doneCh   chan struct{}
	once     sync.Once
}

func NewBLEAdvertWatcher(onUpdate func()) *BLEAdvertWatcher {
	return &BLEAdvertWatcher{
		onUpdate: onUpdate,
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
	}
}

func (w *BLEAdvertWatcher) Start() {
	if w == nil {
		return
	}
	go w.run()
}

func (w *BLEAdvertWatcher) Stop() {
	if w == nil {
		return
	}
	w.once.Do(func() {
		close(w.stopCh)
	})
	select {
	case <-w.doneCh:
	case <-time.After(1500 * time.Millisecond):
	}
}

func (w *BLEAdvertWatcher) run() {
	defer close(w.doneCh)
	if err := modCombase.Load(); err != nil {
		return
	}
	if procRoInitialize.Find() != nil || procRoActivateInstance.Find() != nil {
		return
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hrInit, _, _ := procRoInitialize.Call(roInitMultithreaded)
	if hrInit == 0 || hrInit == 1 {
		defer procRoUninitialize.Call()
	}

	clsHS, err := createHString("Windows.Devices.Bluetooth.Advertisement.BluetoothLEAdvertisementWatcher")
	if err != nil {
		return
	}
	defer deleteHString(clsHS)

	var insp uintptr
	hr, _, _ := procRoActivateInstance.Call(clsHS, uintptr(unsafe.Pointer(&insp)))
	if hr != 0 || insp == 0 {
		return
	}
	defer comRelease(insp)

	watcher := comQueryInterface(insp, &iidBLEWatcher)
	if watcher == 0 {
		return
	}
	defer comRelease(watcher)

	// Put passive scanning mode (0) so we never send active scan requests
	wincom.Call(watcher, 12, bleScanPassive)

	bleCallbackMu.Lock()
	bleActiveCallback = w.onUpdate
	bleCallbackMu.Unlock()
	defer func() {
		bleCallbackMu.Lock()
		bleActiveCallback = nil
		bleCallbackMu.Unlock()
	}()

	handlerPtr := initBLEHandlerSingleton()
	var token int64
	hr = wincom.Call(watcher, 19, handlerPtr, uintptr(unsafe.Pointer(&token))) // add_Received
	if hr != 0 {
		return
	}
	defer wincom.Call(watcher, 20, uintptr(token)) // remove_Received

	hr = wincom.Call(watcher, 17) // Start
	if hr != 0 {
		return
	}
	defer wincom.Call(watcher, 18) // Stop

	<-w.stopCh
}
