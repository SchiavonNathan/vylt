//go:build windows

package battery

import (
	"encoding/binary"
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	modCfgMgr32                   = syscall.NewLazyDLL("cfgmgr32.dll")
	procCMGetDeviceIDListSizeW    = modCfgMgr32.NewProc("CM_Get_Device_ID_List_SizeW")
	procCMGetDeviceIDListW        = modCfgMgr32.NewProc("CM_Get_Device_ID_ListW")
	procCMLocateDevNodeW          = modCfgMgr32.NewProc("CM_Locate_DevNodeW")
	procCMGetDevNodePropertyW     = modCfgMgr32.NewProc("CM_Get_DevNode_PropertyW")
)

type devPropKey struct {
	FmtID struct {
		Data1 uint32
		Data2 uint16
		Data3 uint16
		Data4 [8]byte
	}
	PID uint32
}

var (
	// DEVPKEY_Bluetooth_Battery: {104EA319-6EE2-4701-BD47-8DDBF425BBE5}, 2
	devpkeyBluetoothBattery = devPropKey{
		FmtID: struct {
			Data1 uint32
			Data2 uint16
			Data3 uint16
			Data4 [8]byte
		}{
			Data1: 0x104EA319,
			Data2: 0x6EE2,
			Data3: 0x4701,
			Data4: [8]byte{0xBD, 0x47, 0x8D, 0xDB, 0xF4, 0x25, 0xBB, 0xE5},
		},
		PID: 2,
	}

	// DEVPKEY_Device_FriendlyName: {A45C254E-DF1C-4EFD-8020-67D146A850E0}, 14
	devpkeyFriendlyName = devPropKey{
		FmtID: struct {
			Data1 uint32
			Data2 uint16
			Data3 uint16
			Data4 [8]byte
		}{
			Data1: 0xA45C254E,
			Data2: 0xDF1C,
			Data3: 0x4EFD,
			Data4: [8]byte{0x80, 0x20, 0x67, 0xD1, 0x46, 0xA8, 0x50, 0xE0},
		},
		PID: 14,
	}

	// DEVPKEY_NAME: {B725F130-47EF-101A-A5F1-02608C9EEBAC}, 10
	devpkeyName = devPropKey{
		FmtID: struct {
			Data1 uint32
			Data2 uint16
			Data3 uint16
			Data4 [8]byte
		}{
			Data1: 0xB725F130,
			Data2: 0x47EF,
			Data3: 0x101A,
			Data4: [8]byte{0xA5, 0xF1, 0x02, 0x60, 0x8C, 0x9E, 0xEB, 0xAC},
		},
		PID: 10,
	}

	// DEVPKEY_Device_ContainerId: {8C7ED206-3F8A-4827-B3AB-AE9E1FAEFC6C}, 2
	devpkeyContainerID = devPropKey{
		FmtID: struct {
			Data1 uint32
			Data2 uint16
			Data3 uint16
			Data4 [8]byte
		}{
			Data1: 0x8C7ED206,
			Data2: 0x3F8A,
			Data3: 0x4827,
			Data4: [8]byte{0xB3, 0xAB, 0xAE, 0x9E, 0x1F, 0xAE, 0xFC, 0x6C},
		},
		PID: 2,
	}
)

const (
	cmGetIDListFilterPresent = 0x00000100
	cmLocateDevNodeNormal    = 0x00000000
)

// scanBluetoothPnP queries native Windows PnP nodes for DEVPKEY_Bluetooth_Battery.
func scanBluetoothPnP() []DeviceBattery {
	if err := modCfgMgr32.Load(); err != nil {
		return nil
	}

	var bufLen uint32
	ret, _, _ := procCMGetDeviceIDListSizeW.Call(
		uintptr(unsafe.Pointer(&bufLen)),
		0,
		cmGetIDListFilterPresent,
	)
	if ret != 0 || bufLen == 0 {
		return nil
	}

	buf := make([]uint16, bufLen)
	ret, _, _ = procCMGetDeviceIDListW.Call(
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(bufLen),
		cmGetIDListFilterPresent,
	)
	if ret != 0 {
		return nil
	}

	// Parse multi-SZ UTF-16 list
	var results []DeviceBattery
	seen := make(map[string]bool)
	now := time.Now()

	start := 0
	for i := 0; i < len(buf); i++ {
		if buf[i] != 0 {
			continue
		}
		if i == start {
			break // double null terminator
		}
		devID := syscall.UTF16ToString(buf[start:i])
		start = i + 1

		upper := strings.ToUpper(devID)
		if !strings.HasPrefix(upper, "BTHENUM\\") && !strings.HasPrefix(upper, "BTHLE\\") && !strings.HasPrefix(upper, "BTHLEDEVICE\\") {
			continue
		}

		var devInst uint32
		devIDPtr, err := syscall.UTF16PtrFromString(devID)
		if err != nil {
			continue
		}
		r, _, _ := procCMLocateDevNodeW.Call(
			uintptr(unsafe.Pointer(&devInst)),
			uintptr(unsafe.Pointer(devIDPtr)),
			cmLocateDevNodeNormal,
		)
		if r != 0 {
			continue
		}

		var propType uint32
		var batt byte
		propSize := uint32(1)
		r, _, _ = procCMGetDevNodePropertyW.Call(
			uintptr(devInst),
			uintptr(unsafe.Pointer(&devpkeyBluetoothBattery)),
			uintptr(unsafe.Pointer(&propType)),
			uintptr(unsafe.Pointer(&batt)),
			uintptr(unsafe.Pointer(&propSize)),
			0,
		)
		if r != 0 || batt > 100 {
			continue
		}

		name := getDevNodeString(devInst, &devpkeyFriendlyName)
		if name == "" {
			name = getDevNodeString(devInst, &devpkeyName)
		}
		if name == "" {
			name = "Dispositivo Bluetooth"
		}
		// Clean up Windows Hands-Free suffix
		name = strings.TrimSpace(strings.TrimSuffix(name, "Hands-Free AG"))
		name = strings.TrimSpace(strings.TrimSuffix(name, "Hands-Free"))
		name = strings.TrimSpace(strings.TrimSuffix(name, "Avrcp Transport"))

		// Use DEVPKEY_Device_ContainerId as stable unique physical device identity
		// so two Bluetooth devices with identical display names do not overwrite each other.
		key := getDevNodeContainerID(devInst)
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
			Vendor:      "Bluetooth",
			Type:        guessDeviceType(name),
			Connection:  "Bluetooth",
			Level:       int(batt),
			LastKnown:   int(batt),
			ConfirmedAt: now,
			State:       StateDischarging,
			Protocol:    "Windows Bluetooth PnP",
			LastUpdated: now,
		})
	}

	return results
}

// getDevNodeContainerID reads DEVPKEY_Device_ContainerId (16-byte GUID) and formats it canonically.
func getDevNodeContainerID(devInst uint32) string {
	var propType uint32
	var raw [16]byte
	size := uint32(len(raw))
	r, _, _ := procCMGetDevNodePropertyW.Call(
		uintptr(devInst),
		uintptr(unsafe.Pointer(&devpkeyContainerID)),
		uintptr(unsafe.Pointer(&propType)),
		uintptr(unsafe.Pointer(&raw[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
	)
	if r != 0 || size != 16 {
		return ""
	}
	// Ignore all-zero null GUID
	allZero := true
	for _, b := range raw {
		if b != 0 {
			allZero = false
			break
		}
	}
	if allZero {
		return ""
	}
	d1 := binary.LittleEndian.Uint32(raw[0:4])
	d2 := binary.LittleEndian.Uint16(raw[4:6])
	d3 := binary.LittleEndian.Uint16(raw[6:8])
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		d1, d2, d3, binary.BigEndian.Uint16(raw[8:10]),
		uint64(raw[10])<<40|uint64(raw[11])<<32|uint64(raw[12])<<24|uint64(raw[13])<<16|uint64(raw[14])<<8|uint64(raw[15]))
}

// DiagnoseBluetooth enumerates present Bluetooth PnP & BLE GATT battery devices for `--diag`.
func DiagnoseBluetooth() []string {
	var lines []string
	for _, d := range scanBluetoothPnP() {
		lines = append(lines, fmt.Sprintf("[BT PnP]  ID=%-42s Level=%3d%% Name=%q", d.ID, d.Level, d.Name))
	}
	for _, d := range scanBLEGattBattery() {
		lines = append(lines, fmt.Sprintf("[BLE GATT] ID=%-42s Level=%3d%% Name=%q", d.ID, d.Level, d.Name))
	}
	return lines
}

func getDevNodeString(devInst uint32, key *devPropKey) string {
	var propType uint32
	var buf [256]uint16
	size := uint32(len(buf) * 2)
	r, _, _ := procCMGetDevNodePropertyW.Call(
		uintptr(devInst),
		uintptr(unsafe.Pointer(key)),
		uintptr(unsafe.Pointer(&propType)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
		0,
	)
	if r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}

func guessDeviceType(name string) DeviceType {
	low := strings.ToLower(name)
	switch {
	case strings.Contains(low, "mouse") || strings.Contains(low, "viper") || strings.Contains(low, "deathadder") || strings.Contains(low, "superlight") || strings.Contains(low, "g pro") || strings.Contains(low, "aerox") || strings.Contains(low, "atk") || strings.Contains(low, "vxe"):
		return TypeMouse
	case strings.Contains(low, "headset") || strings.Contains(low, "headphone") || strings.Contains(low, "buds") || strings.Contains(low, "airpods") || strings.Contains(low, "v9") || strings.Contains(low, "cloud") || strings.Contains(low, "arctis") || strings.Contains(low, "barracuda") || strings.Contains(low, "blackshark") || strings.Contains(low, "hs70") || strings.Contains(low, "hs80") || strings.Contains(low, "audio") || strings.Contains(low, "fone"):
		return TypeHeadset
	case strings.Contains(low, "keyboard") || strings.Contains(low, "teclado") || strings.Contains(low, "keychron") || strings.Contains(low, "aula") || strings.Contains(low, "ajazz") || strings.Contains(low, "rk"):
		return TypeKeyboard
	case strings.Contains(low, "controller") || strings.Contains(low, "gamepad") || strings.Contains(low, "xbox") || strings.Contains(low, "dualsense") || strings.Contains(low, "dualshock") || strings.Contains(low, "8bitdo") || strings.Contains(low, "controle"):
		return TypeGamepad
	default:
		return TypeOther
	}
}
