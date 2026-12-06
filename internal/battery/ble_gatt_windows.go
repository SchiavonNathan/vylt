//go:build windows

package battery

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	modSetupAPI = syscall.NewLazyDLL("setupapi.dll")
	modBthAPIs  = syscall.NewLazyDLL("bluetoothapis.dll")

	procSetupDiGetClassDevsW             = modSetupAPI.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnumDeviceInterfaces      = modSetupAPI.NewProc("SetupDiEnumDeviceInterfaces")
	procSetupDiGetDeviceInterfaceDetailW = modSetupAPI.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procSetupDiDestroyDeviceInfoList     = modSetupAPI.NewProc("SetupDiDestroyDeviceInfoList")

	procBthGattGetCharacteristics     = modBthAPIs.NewProc("BluetoothGATTGetCharacteristics")
	procBthGattGetCharacteristicValue = modBthAPIs.NewProc("BluetoothGATTGetCharacteristicValue")

	procCMGetParent = modCfgMgr32.NewProc("CM_Get_Parent")
)

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// Standard Bluetooth LE GATT Battery Service GUID: {0000180F-0000-1000-8000-00805F9B34FB}
var guidBLEBatteryService = winGUID{
	Data1: 0x0000180F,
	Data2: 0x0000,
	Data3: 0x1000,
	Data4: [8]byte{0x80, 0x00, 0x00, 0x80, 0x5F, 0x9B, 0x34, 0xFB},
}

type spDevIfData struct {
	cbSize             uint32
	interfaceClassGuid winGUID
	flags              uint32
	reserved           uintptr
}

type spDevInfoData struct {
	cbSize    uint32
	classGuid winGUID
	devInst   uint32
	reserved  uintptr
}

type bthLEUUID struct {
	IsShortUuid uint32 // BOOLEAN padded to 4 bytes before union in C struct
	Value       winGUID
}

type bthLEGattCharacteristic struct {
	ServiceHandle             uint16
	CharacteristicUuid        bthLEUUID
	AttributeHandle           uint16
	CharacteristicValueHandle uint16
	IsBroadcastable           byte
	IsReadable                byte
	IsWritable                byte
	IsWritableWithoutResponse byte
	IsSignedWritable          byte
	IsNotifiable              byte
	IsIndicatable             byte
	HasExtendedProperties     byte
}

const (
	bleDigcfPresent         = 0x00000002
	bleDigcfDeviceInterface = 0x00000010
	bleGattFlagCache        = 0x00000008 // BLUETOOTH_GATT_FLAG_FORCE_READ_FROM_CACHE
)

// scanBLEGattBattery queries present Bluetooth LE Battery Service (0x180F) GATT interfaces for characteristic 0x2A19.
func scanBLEGattBattery() []DeviceBattery {
	if err := modBthAPIs.Load(); err != nil {
		return nil
	}
	if procBthGattGetCharacteristics.Find() != nil || procBthGattGetCharacteristicValue.Find() != nil {
		return nil
	}

	devInfo, _, _ := procSetupDiGetClassDevsW.Call(
		uintptr(unsafe.Pointer(&guidBLEBatteryService)),
		0, 0,
		bleDigcfPresent|bleDigcfDeviceInterface,
	)
	if devInfo == 0 || devInfo == ^uintptr(0) {
		return nil
	}
	defer procSetupDiDestroyDeviceInfoList.Call(devInfo)

	var results []DeviceBattery
	seen := make(map[string]bool)
	now := time.Now()

	var ifData spDevIfData
	ifData.cbSize = uint32(unsafe.Sizeof(ifData))

	for idx := uint32(0); ; idx++ {
		r, _, _ := procSetupDiEnumDeviceInterfaces.Call(
			devInfo, 0,
			uintptr(unsafe.Pointer(&guidBLEBatteryService)),
			uintptr(idx),
			uintptr(unsafe.Pointer(&ifData)),
		)
		if r == 0 {
			break
		}

		var reqSize uint32
		procSetupDiGetDeviceInterfaceDetailW.Call(devInfo, uintptr(unsafe.Pointer(&ifData)), 0, 0, uintptr(unsafe.Pointer(&reqSize)), 0)
		if reqSize == 0 {
			continue
		}

		buf := make([]byte, reqSize)
		cbSize := uint32(6)
		if unsafe.Sizeof(uintptr(0)) == 8 {
			cbSize = 8
		}
		*(*uint32)(unsafe.Pointer(&buf[0])) = cbSize

		var devData spDevInfoData
		devData.cbSize = uint32(unsafe.Sizeof(devData))

		r, _, _ = procSetupDiGetDeviceInterfaceDetailW.Call(
			devInfo,
			uintptr(unsafe.Pointer(&ifData)),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(reqSize),
			0,
			uintptr(unsafe.Pointer(&devData)),
		)
		if r == 0 {
			continue
		}

		pathUTF16 := (*[4096]uint16)(unsafe.Pointer(&buf[4]))
		path := syscall.UTF16ToString(pathUTF16[:])

		lvl, ok := readBLEBatteryChar(path)
		if !ok {
			continue
		}

		name := resolveBLEDeviceName(devData.devInst)
		if name == "" {
			name = fmt.Sprintf("Dispositivo BLE #%d", idx+1)
		}
		key := resolveBLEContainerID(devData.devInst)
		if key == "" {
			key = strings.ToLower(name)
		}
		if seen[key] {
			continue
		}
		seen[key] = true

		results = append(results, DeviceBattery{
			ID:          "bt:" + key,
			Name:        name,
			Vendor:      "Bluetooth LE",
			Type:        guessDeviceType(name),
			Connection:  "Bluetooth LE",
			Level:       lvl,
			LastKnown:   lvl,
			ConfirmedAt: now,
			State:       StateDischarging,
			Protocol:    "BLE GATT 0x180F",
			LastUpdated: now,
		})
	}

	return results
}

func readBLEBatteryChar(path string) (int, bool) {
	pPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return -1, false
	}
	h, err := syscall.CreateFile(
		pPtr,
		syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil,
		syscall.OPEN_EXISTING,
		0, 0,
	)
	if err != nil || h == syscall.InvalidHandle {
		return -1, false
	}
	defer syscall.CloseHandle(h)

	var charCount uint16
	procBthGattGetCharacteristics.Call(uintptr(h), 0, 0, 0, uintptr(unsafe.Pointer(&charCount)), 0)
	if charCount == 0 || charCount > 64 {
		return -1, false
	}

	chars := make([]bthLEGattCharacteristic, charCount)
	var actual uint16
	hr, _, _ := procBthGattGetCharacteristics.Call(
		uintptr(h), 0,
		uintptr(charCount),
		uintptr(unsafe.Pointer(&chars[0])),
		uintptr(unsafe.Pointer(&actual)),
		0,
	)
	if hr != 0 || actual == 0 {
		return -1, false
	}

	for i := uint16(0); i < actual; i++ {
		ch := &chars[i]
		// Battery Level Characteristic UUID = 0x2A19
		isBatteryLevel := (ch.CharacteristicUuid.IsShortUuid != 0 && ch.CharacteristicUuid.Value.Data1 == 0x2A19) ||
			(ch.CharacteristicUuid.IsShortUuid == 0 && ch.CharacteristicUuid.Value.Data1 == 0x00002A19)
		if !isBatteryLevel {
			continue
		}

		// Read cached first to avoid waking/stalling BLE peripheral, fallback to direct read
		for _, flags := range []uintptr{bleGattFlagCache, 0} {
			var valSize uint16
			procBthGattGetCharacteristicValue.Call(uintptr(h), uintptr(unsafe.Pointer(ch)), 0, 0, uintptr(unsafe.Pointer(&valSize)), flags)
			if valSize < 5 || valSize > 64 {
				continue
			}
			valBuf := make([]byte, valSize)
			var outSize uint16
			hr2, _, _ := procBthGattGetCharacteristicValue.Call(
				uintptr(h),
				uintptr(unsafe.Pointer(ch)),
				uintptr(valSize),
				uintptr(unsafe.Pointer(&valBuf[0])),
				uintptr(unsafe.Pointer(&outSize)),
				flags,
			)
			// BTH_LE_GATT_CHARACTERISTIC_VALUE: uint32 DataSize (4 bytes) + Data[0]
			if hr2 == 0 && len(valBuf) >= 5 {
				dataLen := *(*uint32)(unsafe.Pointer(&valBuf[0]))
				if dataLen >= 1 && valBuf[4] <= 100 {
					return int(valBuf[4]), true
				}
			}
		}
	}

	return -1, false
}

func resolveBLEDeviceName(devInst uint32) string {
	// Walk up parent devnode to get the Bluetooth LE device's friendly name (not "Battery Service")
	cur := devInst
	for depth := 0; depth < 3; depth++ {
		var parent uint32
		r, _, _ := procCMGetParent.Call(uintptr(unsafe.Pointer(&parent)), uintptr(cur), 0)
		if r != 0 || parent == 0 {
			break
		}
		name := getDevNodeString(parent, &devpkeyFriendlyName)
		if name == "" {
			name = getDevNodeString(parent, &devpkeyName)
		}
		low := strings.ToLower(name)
		if name != "" && !strings.Contains(low, "battery") && !strings.Contains(low, "gatt") && !strings.Contains(low, "service") {
			return strings.TrimSpace(name)
		}
		cur = parent
	}
	return ""
}

func resolveBLEContainerID(devInst uint32) string {
	if id := getDevNodeContainerID(devInst); id != "" {
		return id
	}
	cur := devInst
	for depth := 0; depth < 3; depth++ {
		var parent uint32
		r, _, _ := procCMGetParent.Call(uintptr(unsafe.Pointer(&parent)), uintptr(cur), 0)
		if r != 0 || parent == 0 {
			break
		}
		if id := getDevNodeContainerID(parent); id != "" {
			return id
		}
		cur = parent
	}
	return ""
}
