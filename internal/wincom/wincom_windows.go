//go:build windows

package wincom

import (
	"errors"
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

const (
	ePointer             = 0x80004003
	asyncStatusStarted   = 0
	asyncStatusCompleted = 1
)

var (
	modCombase               = syscall.NewLazyDLL("combase.dll")
	procWindowsCreateString  = modCombase.NewProc("WindowsCreateString")
	procWindowsDeleteString  = modCombase.NewProc("WindowsDeleteString")
	procWindowsGetStringRawB = modCombase.NewProc("WindowsGetStringRawBuffer")
)

// GUID represents a Windows COM / WinRT 128-bit interface or class identifier.
type GUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// IIDIAsyncInfo is the WinRT IAsyncInfo interface GUID {00000036-0000-0000-C000-000000000046}.
var IIDIAsyncInfo = GUID{
	Data1: 0x00000036,
	Data2: 0x0000,
	Data3: 0x0000,
	Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46},
}

// Object represents a native COM / WinRT interface pointer whose first field points to its vtable.
type Object struct {
	vtbl *[128]uintptr
}

// Ptr converts an OS-owned, non-Go native memory address (such as a COM interface pointer,
// MapViewOfFile view, GlobalLock buffer, or Win32 LPARAM) into unsafe.Pointer.
// Callers must never pass Go heap addresses via uintptr.
func Ptr(addr uintptr) unsafe.Pointer {
	if addr == 0 {
		return nil
	}
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

// AsObject interprets a native COM interface address as *Object.
func AsObject(addr uintptr) *Object {
	return (*Object)(Ptr(addr))
}

// Addr returns the raw native address of o (0 if nil).
func (o *Object) Addr() uintptr {
	return uintptr(unsafe.Pointer(o))
}

// Call invokes method index slot on o's vtable with (o, args...).
func (o *Object) Call(slot int, args ...uintptr) uintptr {
	if o == nil || o.vtbl == nil || slot < 0 || slot >= len(o.vtbl) {
		return ePointer
	}
	fn := o.vtbl[slot]
	if fn == 0 {
		return ePointer
	}
	if len(args) == 0 {
		r, _, _ := syscall.SyscallN(fn, uintptr(unsafe.Pointer(o)))
		return r
	}
	var stack [10]uintptr
	var all []uintptr
	if len(args)+1 <= len(stack) {
		all = stack[:len(args)+1]
	} else {
		all = make([]uintptr, len(args)+1)
	}
	all[0] = uintptr(unsafe.Pointer(o))
	copy(all[1:], args)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

// AddRef increments the COM reference count (IUnknown::AddRef, slot 1).
func (o *Object) AddRef() uintptr {
	return o.Call(1)
}

// Release decrements the COM reference count (IUnknown::Release, slot 2).
func (o *Object) Release() {
	if o != nil {
		o.Call(2)
	}
}

// QueryInterface queries o for iid (IUnknown::QueryInterface, slot 0).
func (o *Object) QueryInterface(iid unsafe.Pointer) *Object {
	if o == nil || iid == nil {
		return nil
	}
	var out *Object
	if hr := o.Call(0, uintptr(iid), uintptr(unsafe.Pointer(&out))); hr != 0 {
		return nil
	}
	return out
}

// Call invokes vtable method slot on a native COM pointer stored as uintptr.
func Call(obj uintptr, slot int, args ...uintptr) uintptr {
	return AsObject(obj).Call(slot, args...)
}

// Release calls IUnknown::Release on a native COM pointer stored as uintptr.
func Release(obj uintptr) {
	AsObject(obj).Release()
}

// QueryInterface queries a native COM pointer for iid and returns the resulting COM address.
func QueryInterface(obj uintptr, iid unsafe.Pointer) uintptr {
	return AsObject(obj).QueryInterface(iid).Addr()
}

// SliceBytes returns a byte slice backed by a native non-Go address (e.g., MapViewOfFile or IBufferByteAccess).
func SliceBytes(addr uintptr, n int) []byte {
	if addr == 0 || n <= 0 {
		return nil
	}
	return unsafe.Slice((*byte)(Ptr(addr)), n)
}

// SliceUint16 returns a uint16 slice backed by a native non-Go address (e.g., GlobalLock).
func SliceUint16(addr uintptr, n int) []uint16 {
	if addr == 0 || n <= 0 {
		return nil
	}
	return unsafe.Slice((*uint16)(Ptr(addr)), n)
}

// ReadUTF16 reads a NUL-terminated UTF-16 string from a native Win32/COM address up to maxChars.
func ReadUTF16(addr uintptr, maxChars int) string {
	if addr == 0 || maxChars <= 0 {
		return ""
	}
	raw := unsafe.Slice((*uint16)(Ptr(addr)), maxChars)
	n := 0
	for n < len(raw) && raw[n] != 0 {
		n++
	}
	return syscall.UTF16ToString(raw[:n])
}

// CreateHString allocates a WinRT HSTRING from a Go string.
func CreateHString(s string) (uintptr, error) {
	u16, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var hs uintptr
	n := uint32(0)
	if len(u16) > 0 {
		n = uint32(len(u16) - 1)
	}
	hr, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(&u16[0])), uintptr(n), uintptr(unsafe.Pointer(&hs)))
	if hr != 0 {
		return 0, fmt.Errorf("WindowsCreateString hr=0x%X", hr)
	}
	return hs, nil
}

// DeleteHString releases a WinRT HSTRING previously created by CreateHString or returned by WinRT.
func DeleteHString(hs uintptr) {
	if hs != 0 {
		procWindowsDeleteString.Call(hs)
	}
}

// HStringToString reads a WinRT HSTRING into a Go string without deleting hs.
func HStringToString(hs uintptr) string {
	if hs == 0 {
		return ""
	}
	var length uint32
	bufPtr, _, _ := procWindowsGetStringRawB.Call(hs, uintptr(unsafe.Pointer(&length)))
	if bufPtr == 0 || length == 0 {
		return ""
	}
	return syscall.UTF16ToString(SliceUint16(bufPtr, int(length)))
}

// WaitAsync polls IAsyncInfo::get_Status until a WinRT async operation completes or times out.
func WaitAsync(op uintptr, timeout time.Duration) error {
	info := AsObject(op).QueryInterface(unsafe.Pointer(&IIDIAsyncInfo))
	if info == nil {
		return errors.New("IAsyncInfo query failed")
	}
	defer info.Release()

	deadline := time.Now().Add(timeout)
	for {
		var status uint32
		if hr := info.Call(7, uintptr(unsafe.Pointer(&status))); hr != 0 {
			return fmt.Errorf("IAsyncInfo.get_Status hr=0x%X", hr)
		}
		if status == asyncStatusCompleted {
			return nil
		}
		if status != asyncStatusStarted {
			return fmt.Errorf("async operation ended with status=%d", status)
		}
		if time.Now().After(deadline) {
			return errors.New("async operation timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
