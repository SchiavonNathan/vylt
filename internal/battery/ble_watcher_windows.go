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

type comObject struct {
	vtbl *[32]uintptr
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

func comRelease(obj uintptr) {
	if obj == 0 {
		return
	}
	vtbl := (*comObject)(unsafe.Pointer(obj)).vtbl
	syscall.SyscallN(vtbl[2], obj)
}

func createHString(s string) (uintptr, error) {
	u16, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var hs uintptr
	// Length excludes terminating NUL
	n := uint32(0)
	if len(u16) > 0 {
		n = uint32(len(u16) - 1)
	}
	hr, _, _ := procWindowsCreateString.Call(
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(n),
		uintptr(unsafe.Pointer(&hs)),
	)
	if hr != 0 {
		return 0, fmt.Errorf("WindowsCreateString hr=0x%X", hr)
	}
	return hs, nil
}

func deleteHString(hs uintptr) {
	if hs != 0 {
		procWindowsDeleteString.Call(hs)
	}
}

func readHString(hs uintptr) string {
	if hs == 0 {
		return ""
	}
	var length uint32
	ptr, _, _ := procWindowsGetStringRawBuf.Call(hs, uintptr(unsafe.Pointer(&length)))
	if ptr == 0 || length == 0 {
		return ""
	}
	slice := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), length)
	return syscall.UTF16ToString(slice)
}

func readIBufferBytes(ibuf uintptr) []byte {
	if ibuf == 0 {
		return nil
	}
	vtbl := (*comObject)(unsafe.Pointer(ibuf)).vtbl
	var length uint32
	hr, _, _ := syscall.SyscallN(vtbl[7], ibuf, uintptr(unsafe.Pointer(&length))) // IBuffer::get_Length
	if hr != 0 || length == 0 || length > 4096 {
		return nil
	}
	byteAccess := comQueryInterface(ibuf, &iidIBufferByteAccess)
	if byteAccess == 0 {
		return nil
	}
	defer comRelease(byteAccess)

	baVtbl := (*comObject)(unsafe.Pointer(byteAccess)).vtbl
	var rawPtr uintptr
	hr, _, _ = syscall.SyscallN(baVtbl[3], byteAccess, uintptr(unsafe.Pointer(&rawPtr))) // IBufferByteAccess::Buffer
	if hr != 0 || rawPtr == 0 {
		return nil
	}
	src := unsafe.Slice((*byte)(unsafe.Pointer(rawPtr)), length)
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
	g := (*winGUID)(unsafe.Pointer(riid))
	if guidEqual(g, &iidIUnknown) || guidEqual(g, &iidIAgileObject) || guidEqual(g, &iidBLEReceivedHandler) {
		*(*uintptr)(unsafe.Pointer(ppv)) = this
		bleHandlerAddRef(this)
		return hrSOk
	}
	*(*uintptr)(unsafe.Pointer(ppv)) = 0
	return hrENoInterface
}

func bleHandlerAddRef(this uintptr) uintptr {
	obj := (*bleHandlerCOM)(unsafe.Pointer(this))
	return uintptr(atomic.AddInt32(&obj.refs, 1))
}

func bleHandlerRelease(this uintptr) uintptr {
	obj := (*bleHandlerCOM)(unsafe.Pointer(this))
	return uintptr(atomic.AddInt32(&obj.refs, -1))
}

func bleHandlerInvoke(this, sender, args uintptr) uintptr {
	if args == 0 {
		return hrSOk
	}
	defer func() {
		_ = recover()
	}()

	argsVtbl := (*comObject)(unsafe.Pointer(args)).vtbl
	var addr uint64
	hr, _, _ := syscall.SyscallN(argsVtbl[7], args, uintptr(unsafe.Pointer(&addr))) // get_BluetoothAddress
	if hr != 0 {
		return hrSOk
	}
	var adv uintptr
	hr, _, _ = syscall.SyscallN(argsVtbl[10], args, uintptr(unsafe.Pointer(&adv))) // get_Advertisement
	if hr != 0 || adv == 0 {
		return hrSOk
	}
	defer comRelease(adv)

	advVtbl := (*comObject)(unsafe.Pointer(adv)).vtbl

	var hsName uintptr
	syscall.SyscallN(advVtbl[8], adv, uintptr(unsafe.Pointer(&hsName))) // get_LocalName
	localName := readHString(hsName)
	deleteHString(hsName)

	macID := fmt.Sprintf("%012X", addr)
	now := time.Now()
	updated := false

	// 1) Inspect ManufacturerData (Apple Continuity 0x004C for AirPods / Beats)
	var mfgList uintptr
	if hr, _, _ := syscall.SyscallN(advVtbl[11], adv, uintptr(unsafe.Pointer(&mfgList))); hr == 0 && mfgList != 0 {
		mfgVtbl := (*comObject)(unsafe.Pointer(mfgList)).vtbl
		var count uint32
		if hr2, _, _ := syscall.SyscallN(mfgVtbl[7], mfgList, uintptr(unsafe.Pointer(&count))); hr2 == 0 {
			for i := uint32(0); i < count && i < 16; i++ {
				var item uintptr
				if hr3, _, _ := syscall.SyscallN(mfgVtbl[6], mfgList, uintptr(i), uintptr(unsafe.Pointer(&item))); hr3 != 0 || item == 0 {
					continue
				}
				itemVtbl := (*comObject)(unsafe.Pointer(item)).vtbl
				var companyID uint16
				if hr4, _, _ := syscall.SyscallN(itemVtbl[6], item, uintptr(unsafe.Pointer(&companyID))); hr4 == 0 && companyID == bleCompanyApple {
					var ibuf uintptr
					if hr5, _, _ := syscall.SyscallN(itemVtbl[8], item, uintptr(unsafe.Pointer(&ibuf))); hr5 == 0 && ibuf != 0 {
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
	if hr, _, _ := syscall.SyscallN(advVtbl[12], adv, uintptr(unsafe.Pointer(&secList))); hr == 0 && secList != 0 {
		secVtbl := (*comObject)(unsafe.Pointer(secList)).vtbl
		var count uint32
		if hr2, _, _ := syscall.SyscallN(secVtbl[7], secList, uintptr(unsafe.Pointer(&count))); hr2 == 0 {
			for i := uint32(0); i < count && i < 16; i++ {
				var item uintptr
				if hr3, _, _ := syscall.SyscallN(secVtbl[6], secList, uintptr(i), uintptr(unsafe.Pointer(&item))); hr3 != 0 || item == 0 {
					continue
				}
				itemVtbl := (*comObject)(unsafe.Pointer(item)).vtbl
				var dataType byte
				if hr4, _, _ := syscall.SyscallN(itemVtbl[6], item, uintptr(unsafe.Pointer(&dataType))); hr4 == 0 && dataType == bleADTypeServiceData {
					var ibuf uintptr
					if hr5, _, _ := syscall.SyscallN(itemVtbl[8], item, uintptr(unsafe.Pointer(&ibuf))); hr5 == 0 && ibuf != 0 {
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

	vtbl := (*comObject)(unsafe.Pointer(watcher)).vtbl

	// Put passive scanning mode (0) so we never send active scan requests
	syscall.SyscallN(vtbl[12], watcher, bleScanPassive)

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
	hr, _, _ = syscall.SyscallN(vtbl[19], watcher, handlerPtr, uintptr(unsafe.Pointer(&token))) // add_Received
	if hr != 0 {
		return
	}
	defer syscall.SyscallN(vtbl[20], watcher, uintptr(token)) // remove_Received

	hr, _, _ = syscall.SyscallN(vtbl[17], watcher) // Start
	if hr != 0 {
		return
	}
	defer syscall.SyscallN(vtbl[18], watcher) // Stop

	<-w.stopCh
}
