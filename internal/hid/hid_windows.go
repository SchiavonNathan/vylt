//go:build windows

package hid

import (
	"errors"
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

var (
	modHid      = syscall.NewLazyDLL("hid.dll")
	modSetupAPI = syscall.NewLazyDLL("setupapi.dll")
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procHidDGetHidGuid            = modHid.NewProc("HidD_GetHidGuid")
	procHidDGetAttributes         = modHid.NewProc("HidD_GetAttributes")
	procHidDGetManufacturerString = modHid.NewProc("HidD_GetManufacturerString")
	procHidDGetProductString      = modHid.NewProc("HidD_GetProductString")
	procHidDGetPreparsedData      = modHid.NewProc("HidD_GetPreparsedData")
	procHidDFreePreparsedData     = modHid.NewProc("HidD_FreePreparsedData")
	procHidPGetCaps               = modHid.NewProc("HidP_GetCaps")
	procHidPGetValueCaps          = modHid.NewProc("HidP_GetValueCaps")
	procHidPGetUsageValue         = modHid.NewProc("HidP_GetUsageValue")
	procHidDSetFeature            = modHid.NewProc("HidD_SetFeature")
	procHidDGetFeature            = modHid.NewProc("HidD_GetFeature")
	procHidDSetOutputReport       = modHid.NewProc("HidD_SetOutputReport")
	procHidDGetInputReport        = modHid.NewProc("HidD_GetInputReport")
	procHidDFlushQueue            = modHid.NewProc("HidD_FlushQueue")

	procSetupDiGetClassDevsW             = modSetupAPI.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnumDeviceInterfaces      = modSetupAPI.NewProc("SetupDiEnumDeviceInterfaces")
	procSetupDiGetDeviceInterfaceDetailW = modSetupAPI.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procSetupDiDestroyDeviceInfoList     = modSetupAPI.NewProc("SetupDiDestroyDeviceInfoList")

	procCreateEventW        = modKernel32.NewProc("CreateEventW")
	procGetOverlappedResult = modKernel32.NewProc("GetOverlappedResult")
	procCancelIoEx          = modKernel32.NewProc("CancelIoEx")
)

const (
	digcfPresent         = 0x00000002
	digcfDeviceInterface = 0x00000010

	fileShareRead  = 0x00000001
	fileShareWrite = 0x00000002
	openExisting   = 3

	fileFlagOverlapped = 0x40000000
	genericRead        = 0x80000000
	genericWrite       = 0x40000000

	waitObject0 = 0x00000000
	waitTimeout = 0x00000102
)

var ErrTimeout = errors.New("hid read timeout")

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type spDeviceInterfaceData struct {
	cbSize             uint32
	interfaceClassGuid guid
	flags              uint32
	reserved           uintptr
}

type hiddAttributes struct {
	size          uint32
	vendorID      uint16
	productID     uint16
	versionNumber uint16
}

type hidpCaps struct {
	usage                     uint16
	usagePage                 uint16
	inputReportByteLength     uint16
	outputReportByteLength    uint16
	featureReportByteLength   uint16
	reserved                  [17]uint16
	numberLinkCollectionNodes uint16
	numberInputButtonCaps     uint16
	numberInputValueCaps      uint16
	numberInputDataIndices    uint16
	numberOutputButtonCaps    uint16
	numberOutputValueCaps     uint16
	numberOutputDataIndices   uint16
	numberFeatureButtonCaps   uint16
	numberFeatureValueCaps    uint16
	numberFeatureDataIndices  uint16
}

// DeviceInfo describes an enumerated HID interface on Windows.
type DeviceInfo struct {
	Path            string
	VendorID        uint16
	ProductID       uint16
	VersionNumber   uint16
	UsagePage       uint16
	Usage           uint16
	InputReportLen  uint16
	OutputReportLen uint16
	FeatureReportLen uint16
	Manufacturer    string
	Product         string
}

// Enumerate lists all currently present HID device interfaces.
func Enumerate() ([]DeviceInfo, error) {
	devs, _, err := EnumerateWithDiagnostics()
	return devs, err
}

// EnumerateWithDiagnostics returns both accessible HID interfaces and paths that failed metadata inspection.
func EnumerateWithDiagnostics() ([]DeviceInfo, []string, error) {
	var hidGuid guid
	procHidDGetHidGuid.Call(uintptr(unsafe.Pointer(&hidGuid)))

	devInfo, _, err := procSetupDiGetClassDevsW.Call(
		uintptr(unsafe.Pointer(&hidGuid)),
		0,
		0,
		digcfPresent|digcfDeviceInterface,
	)
	if devInfo == 0 || devInfo == ^uintptr(0) {
		return nil, nil, fmt.Errorf("SetupDiGetClassDevsW failed: %w", err)
	}
	defer procSetupDiDestroyDeviceInfoList.Call(devInfo)

	var devices []DeviceInfo
	var failed []string
	var ifData spDeviceInterfaceData
	ifData.cbSize = uint32(unsafe.Sizeof(ifData))

	for idx := uint32(0); ; idx++ {
		r, _, _ := procSetupDiEnumDeviceInterfaces.Call(
			devInfo,
			0,
			uintptr(unsafe.Pointer(&hidGuid)),
			uintptr(idx),
			uintptr(unsafe.Pointer(&ifData)),
		)
		if r == 0 {
			break
		}

		var reqSize uint32
		procSetupDiGetDeviceInterfaceDetailW.Call(
			devInfo,
			uintptr(unsafe.Pointer(&ifData)),
			0,
			0,
			uintptr(unsafe.Pointer(&reqSize)),
			0,
		)
		if reqSize <= 4 {
			continue
		}

		buf := make([]byte, reqSize)
		// On 64-bit Windows SP_DEVICE_INTERFACE_DETAIL_DATA_W.cbSize is 8, on 32-bit it is 6.
		cbSize := uint32(6)
		if unsafe.Sizeof(uintptr(0)) == 8 {
			cbSize = 8
		}
		*(*uint32)(unsafe.Pointer(&buf[0])) = cbSize

		r, _, _ = procSetupDiGetDeviceInterfaceDetailW.Call(
			devInfo,
			uintptr(unsafe.Pointer(&ifData)),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(reqSize),
			0,
			0,
		)
		if r == 0 {
			continue
		}

		pathUTF16 := unsafe.Slice((*uint16)(unsafe.Pointer(&buf[4])), (reqSize-4)/2)
		path := syscall.UTF16ToString(pathUTF16)

		info, ok := inspectPath(path)
		if ok {
			devices = append(devices, info)
		} else {
			failed = append(failed, path)
		}
	}

	return devices, failed, nil
}

func inspectPath(path string) (DeviceInfo, bool) {
	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return DeviceInfo{}, false
	}

	// Open with 0 access (metadata query only) so even exclusive keyboard/mouse nodes succeed.
	h, err := syscall.CreateFile(
		pathPtr,
		0,
		fileShareRead|fileShareWrite,
		nil,
		openExisting,
		0,
		0,
	)
	if err != nil || h == syscall.InvalidHandle {
		return DeviceInfo{}, false
	}
	defer syscall.CloseHandle(h)

	var attr hiddAttributes
	attr.size = uint32(unsafe.Sizeof(attr))
	r, _, _ := procHidDGetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attr)))
	if r == 0 {
		return DeviceInfo{}, false
	}

	info := DeviceInfo{
		Path:          path,
		VendorID:      attr.vendorID,
		ProductID:     attr.productID,
		VersionNumber: attr.versionNumber,
		Manufacturer:  getHIDString(procHidDGetManufacturerString, h),
		Product:       getHIDString(procHidDGetProductString, h),
	}

	var ppd uintptr
	r, _, _ = procHidDGetPreparsedData.Call(uintptr(h), uintptr(unsafe.Pointer(&ppd)))
	if r != 0 && ppd != 0 {
		var caps hidpCaps
		if ret, _, _ := procHidPGetCaps.Call(ppd, uintptr(unsafe.Pointer(&caps))); ret == 0x00110000 { // HIDP_STATUS_SUCCESS
			info.UsagePage = caps.usagePage
			info.Usage = caps.usage
			info.InputReportLen = caps.inputReportByteLength
			info.OutputReportLen = caps.outputReportByteLength
			info.FeatureReportLen = caps.featureReportByteLength
		}
		procHidDFreePreparsedData.Call(ppd)
	}

	return info, true
}

func getHIDString(proc *syscall.LazyProc, h syscall.Handle) string {
	var buf [256]uint16
	r, _, _ := proc.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*2))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}

// Device is an open HID device handle supporting overlapped reads/writes and feature reports.
type Device struct {
	handle syscall.Handle
	Info   DeviceInfo
}

// Open opens a HID device path for shared overlapped read/write I/O.
func Open(info DeviceInfo) (*Device, error) {
	pathPtr, err := syscall.UTF16PtrFromString(info.Path)
	if err != nil {
		return nil, err
	}

	h, err := syscall.CreateFile(
		pathPtr,
		genericRead|genericWrite,
		fileShareRead|fileShareWrite,
		nil,
		openExisting,
		fileFlagOverlapped,
		0,
	)
	if err != nil || h == syscall.InvalidHandle {
		// Fallback to read-only if write is rejected by driver
		h, err = syscall.CreateFile(
			pathPtr,
			genericRead,
			fileShareRead|fileShareWrite,
			nil,
			openExisting,
			fileFlagOverlapped,
			0,
		)
		if err != nil || h == syscall.InvalidHandle {
			return nil, fmt.Errorf("CreateFile(%s): %w", info.Path, err)
		}
	}

	return &Device{handle: h, Info: info}, nil
}

// OpenReadOnly opens a HID interface for passive shared overlapped reads (never writes to the device).
func OpenReadOnly(info DeviceInfo) (*Device, error) {
	pathPtr, err := syscall.UTF16PtrFromString(info.Path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(
		pathPtr,
		genericRead,
		fileShareRead|fileShareWrite,
		nil,
		openExisting,
		fileFlagOverlapped,
		0,
	)
	if err != nil || h == syscall.InvalidHandle {
		return nil, fmt.Errorf("CreateFile(ro %s): %w", info.Path, err)
	}
	return &Device{handle: h, Info: info}, nil
}

// hidpValueCaps mirrors Windows HIDP_VALUE_CAPS (72 bytes on x86/x64).
type hidpValueCaps struct {
	UsagePage         uint16
	ReportID          byte
	IsAlias           byte
	BitField          uint16
	LinkCollection    uint16
	LinkUsage         uint16
	LinkUsagePage     uint16
	IsRange           byte
	IsStringRange     byte
	IsDesignatorRange byte
	IsAbsolute        byte
	HasNull           byte
	Reserved          byte
	BitSize           uint16
	ReportCount       uint16
	Reserved2         [5]uint16
	UnitsExp          uint32
	Units             uint32
	LogicalMin        int32
	LogicalMax        int32
	PhysicalMin       int32
	PhysicalMax       int32
	UsageMin          uint16
	UsageMax          uint16
	StringMin         uint16
	StringMax         uint16
	DesignatorMin     uint16
	DesignatorMax     uint16
	DataIndexMin      uint16
	DataIndexMax      uint16
}

const (
	hidpInputReport   = 0
	hidpFeatureReport = 2
	hidpStatusSuccess = 0x00110000
)

// ReadGenericBatteryStrength inspects the HID report descriptor for standard USB HID
// Battery Strength (UsagePage 0x06 Generic Device Controls, Usage 0x20 Battery Strength,
// or UsagePage 0x84 Power Device / 0x85 Battery System, Usage 0x66 RemainingCapacity).
// Only performs read-only Feature/Input report queries.
func ReadGenericBatteryStrength(info DeviceInfo) (int, bool) {
	if procHidPGetValueCaps.Find() != nil || procHidPGetUsageValue.Find() != nil {
		return -1, false
	}
	dev, err := OpenFeature(info)
	if err != nil {
		return -1, false
	}
	defer dev.Close()

	var ppd uintptr
	r, _, _ := procHidDGetPreparsedData.Call(uintptr(dev.handle), uintptr(unsafe.Pointer(&ppd)))
	if r == 0 || ppd == 0 {
		return -1, false
	}
	defer procHidDFreePreparsedData.Call(ppd)

	var caps hidpCaps
	if ret, _, _ := procHidPGetCaps.Call(ppd, uintptr(unsafe.Pointer(&caps))); ret != hidpStatusSuccess {
		return -1, false
	}

	tryReportType := func(reportType uintptr, count uint16, reportLen uint16) (int, bool) {
		if count == 0 || reportLen == 0 {
			return -1, false
		}
		vc := make([]hidpValueCaps, count)
		vcLen := count
		ret, _, _ := procHidPGetValueCaps.Call(
			reportType,
			uintptr(unsafe.Pointer(&vc[0])),
			uintptr(unsafe.Pointer(&vcLen)),
			ppd,
		)
		if ret != hidpStatusSuccess {
			return -1, false
		}
		for i := uint16(0); i < vcLen; i++ {
			c := vc[i]
			usage := c.UsageMin
			isBatt := (c.UsagePage == 0x06 && usage == 0x20) ||
				(c.UsagePage == 0x85 && usage == 0x66) ||
				(c.UsagePage == 0x84 && usage == 0x66)
			if !isBatt {
				continue
			}

			buf := make([]byte, reportLen)
			buf[0] = c.ReportID
			var ok uintptr
			if reportType == hidpFeatureReport {
				ok, _, _ = procHidDGetFeature.Call(uintptr(dev.handle), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			} else {
				ok, _, _ = procHidDGetInputReport.Call(uintptr(dev.handle), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			}
			if ok == 0 {
				continue
			}
			var val uint32
			st, _, _ := procHidPGetUsageValue.Call(
				reportType,
				uintptr(c.UsagePage),
				uintptr(c.LinkCollection),
				uintptr(usage),
				uintptr(unsafe.Pointer(&val)),
				ppd,
				uintptr(unsafe.Pointer(&buf[0])),
				uintptr(len(buf)),
			)
			if st != hidpStatusSuccess {
				continue
			}
			minV := c.LogicalMin
			maxV := c.LogicalMax
			if maxV <= minV {
				minV, maxV = 0, 100
			}
			raw := int32(val)
			if raw < minV || raw > maxV {
				continue
			}
			pct := int(((int64(raw-minV) * 100) + int64(maxV-minV)/2) / int64(maxV-minV))
			if pct >= 0 && pct <= 100 {
				return pct, true
			}
		}
		return -1, false
	}

	if pct, ok := tryReportType(hidpFeatureReport, caps.numberFeatureValueCaps, caps.featureReportByteLength); ok {
		return pct, true
	}
	if pct, ok := tryReportType(hidpInputReport, caps.numberInputValueCaps, caps.inputReportByteLength); ok {
		return pct, true
	}
	return -1, false
}

// OpenFeature opens a HID device with zero read/write access for HidD_GetFeature/SetFeature only.
func OpenFeature(info DeviceInfo) (*Device, error) {
	pathPtr, err := syscall.UTF16PtrFromString(info.Path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(
		pathPtr,
		0,
		fileShareRead|fileShareWrite,
		nil,
		openExisting,
		0,
		0,
	)
	if err != nil || h == syscall.InvalidHandle {
		return nil, fmt.Errorf("CreateFile(feature %s): %w", info.Path, err)
	}
	return &Device{handle: h, Info: info}, nil
}

func (d *Device) Close() error {
	if d == nil || d.handle == 0 || d.handle == syscall.InvalidHandle {
		return nil
	}
	err := syscall.CloseHandle(d.handle)
	d.handle = syscall.InvalidHandle
	return err
}

func (d *Device) Flush() {
	procHidDFlushQueue.Call(uintptr(d.handle))
}

// Write sends an output report via overlapped WriteFile with a timeout.
func (d *Device) Write(data []byte, timeout time.Duration) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	// Pad to OutputReportLen if known and larger
	buf := data
	if int(d.Info.OutputReportLen) > len(buf) {
		padded := make([]byte, d.Info.OutputReportLen)
		copy(padded, data)
		buf = padded
	}

	ev, _, err := procCreateEventW.Call(0, 1, 0, 0)
	if ev == 0 {
		return 0, fmt.Errorf("CreateEventW: %w", err)
	}
	defer syscall.CloseHandle(syscall.Handle(ev))

	var ov syscall.Overlapped
	ov.HEvent = syscall.Handle(ev)

	var written uint32
	err = syscall.WriteFile(d.handle, buf, &written, &ov)
	if err == nil {
		return int(written), nil
	}
	if err != syscall.ERROR_IO_PENDING {
		return 0, err
	}

	ms := uint32(timeout.Milliseconds())
	if ms == 0 {
		ms = 500
	}
	wait, _ := syscall.WaitForSingleObject(syscall.Handle(ev), ms)
	if wait != waitObject0 {
		procCancelIoEx.Call(uintptr(d.handle), uintptr(unsafe.Pointer(&ov)))
		var transferred uint32
		procGetOverlappedResult.Call(
			uintptr(d.handle),
			uintptr(unsafe.Pointer(&ov)),
			uintptr(unsafe.Pointer(&transferred)),
			1,
		)
		return 0, ErrTimeout
	}

	r, _, gerr := procGetOverlappedResult.Call(
		uintptr(d.handle),
		uintptr(unsafe.Pointer(&ov)),
		uintptr(unsafe.Pointer(&written)),
		0,
	)
	if r == 0 {
		return 0, gerr
	}
	return int(written), nil
}

// Read reads an input report via overlapped ReadFile with timeout.
func (d *Device) Read(timeout time.Duration) ([]byte, error) {
	length := int(d.Info.InputReportLen)
	if length <= 0 {
		length = 65
	}
	buf := make([]byte, length)

	ev, _, err := procCreateEventW.Call(0, 1, 0, 0)
	if ev == 0 {
		return nil, fmt.Errorf("CreateEventW: %w", err)
	}
	defer syscall.CloseHandle(syscall.Handle(ev))

	var ov syscall.Overlapped
	ov.HEvent = syscall.Handle(ev)

	var readBytes uint32
	err = syscall.ReadFile(d.handle, buf, &readBytes, &ov)
	if err == nil {
		return buf[:readBytes], nil
	}
	if err != syscall.ERROR_IO_PENDING {
		return nil, err
	}

	ms := uint32(timeout.Milliseconds())
	if ms == 0 {
		ms = 300
	}
	wait, _ := syscall.WaitForSingleObject(syscall.Handle(ev), ms)
	if wait != waitObject0 {
		procCancelIoEx.Call(uintptr(d.handle), uintptr(unsafe.Pointer(&ov)))
		var transferred uint32
		procGetOverlappedResult.Call(
			uintptr(d.handle),
			uintptr(unsafe.Pointer(&ov)),
			uintptr(unsafe.Pointer(&transferred)),
			1,
		)
		return nil, ErrTimeout
	}

	r, _, gerr := procGetOverlappedResult.Call(
		uintptr(d.handle),
		uintptr(unsafe.Pointer(&ov)),
		uintptr(unsafe.Pointer(&readBytes)),
		0,
	)
	if r == 0 {
		return nil, gerr
	}
	return buf[:readBytes], nil
}

// SetFeature sends a HID Feature Report via HidD_SetFeature.
func (d *Device) SetFeature(data []byte) error {
	buf := data
	if int(d.Info.FeatureReportLen) > len(buf) {
		padded := make([]byte, d.Info.FeatureReportLen)
		copy(padded, data)
		buf = padded
	}
	if len(buf) == 0 {
		return nil
	}
	r, _, err := procHidDSetFeature.Call(
		uintptr(d.handle),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
	)
	if r == 0 {
		return err
	}
	return nil
}

// GetFeature reads a HID Feature Report via HidD_GetFeature.
func (d *Device) GetFeature(reportID byte) ([]byte, error) {
	length := int(d.Info.FeatureReportLen)
	if length <= 0 {
		length = 65
	}
	buf := make([]byte, length)
	buf[0] = reportID
	r, _, err := procHidDGetFeature.Call(
		uintptr(d.handle),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
	)
	if r == 0 {
		return nil, err
	}
	return buf, nil
}

// GetInputReport reads a HID Input Report via HidD_GetInputReport (control transfer).
func (d *Device) GetInputReport(reportID byte) ([]byte, error) {
	length := int(d.Info.InputReportLen)
	if length <= 0 {
		length = 65
	}
	buf := make([]byte, length)
	buf[0] = reportID
	r, _, err := procHidDGetInputReport.Call(
		uintptr(d.handle),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
	)
	if r == 0 {
		return nil, err
	}
	return buf, nil
}

// SetOutputReport sends a HID Output Report via HidD_SetOutputReport (control transfer).
func (d *Device) SetOutputReport(data []byte) error {
	buf := data
	if int(d.Info.OutputReportLen) > len(buf) {
		padded := make([]byte, d.Info.OutputReportLen)
		copy(padded, data)
		buf = padded
	}
	if len(buf) == 0 {
		return nil
	}
	r, _, err := procHidDSetOutputReport.Call(
		uintptr(d.handle),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
	)
	if r == 0 {
		return err
	}
	return nil
}
