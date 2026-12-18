//go:build windows

package hwmon

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

const (
	fileShareRead  = 0x00000001
	fileShareWrite = 0x00000002
	openExisting   = 3

	ioctlStorageQueryProperty = 0x002D1400

	storageDeviceProperty             = 0
	storageAdapterTemperatureProperty = 51
	storageDeviceTemperatureProperty  = 52
	propertyStandardQuery             = 0
)

type storagePropertyQuery struct {
	PropertyID           uint32
	QueryType            uint32
	AdditionalParameters [1]byte
	_                    [3]byte
}

// storageDeviceDescriptor matches the fixed header of STORAGE_DEVICE_DESCRIPTOR.
type storageDeviceDescriptor struct {
	Version               uint32
	Size                  uint32
	DeviceType            byte
	DeviceTypeModifier    byte
	RemovableMedia        byte
	CommandQueueing       byte
	VendorIDOffset        uint32
	ProductIDOffset       uint32
	ProductRevisionOffset uint32
	SerialNumberOffset    uint32
	BusType               uint32
	RawPropertiesLength   uint32
}

// storageTemperatureDataDescriptor matches STORAGE_TEMPERATURE_DATA_DESCRIPTOR.
type storageTemperatureDataDescriptor struct {
	Version             uint32
	Size                uint32
	CriticalTemperature int16
	WarningTemperature  int16
	InfoCount           uint16
	Reserved0           [2]byte
	Reserved1           [2]uint32
	// Followed by InfoCount * storageTemperatureInfo (16 bytes each)
}

type storageTemperatureInfo struct {
	Index                   uint16
	Temperature             int16
	OverThreshold           int16
	UnderThreshold          int16
	OverThresholdChangable  byte
	UnderThresholdChangable byte
	EventGenerated          byte
	Reserved0               byte
	Reserved1               uint32
}

func storageBusTypeName(bus uint32) string {
	switch bus {
	case 1:
		return "SCSI"
	case 3:
		return "ATA"
	case 7:
		return "USB"
	case 8:
		return "RAID"
	case 10:
		return "SAS"
	case 11:
		return "SATA"
	case 12:
		return "SD"
	case 17:
		return "NVMe"
	default:
		return "SSD"
	}
}

func extractCString(buf []byte, off uint32) string {
	if off == 0 || int(off) >= len(buf) {
		return ""
	}
	sub := buf[off:]
	if idx := bytes.IndexByte(sub, 0); idx >= 0 {
		sub = sub[:idx]
	}
	return strings.TrimSpace(string(sub))
}

func queryDriveIdentity(h uintptr, idx int) (name, bus string, removable bool, ok bool) {
	q := storagePropertyQuery{
		PropertyID: storageDeviceProperty,
		QueryType:  propertyStandardQuery,
	}
	buf := make([]byte, 1024)
	var bytesReturned uint32
	ret, _, _ := procDeviceIoControl.Call(
		h,
		ioctlStorageQueryProperty,
		uintptr(unsafe.Pointer(&q)),
		unsafe.Sizeof(q),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		uintptr(unsafe.Pointer(&bytesReturned)),
		0,
	)
	if ret == 0 || bytesReturned < uint32(unsafe.Sizeof(storageDeviceDescriptor{})) {
		return fmt.Sprintf("Drive %d", idx), "SSD", false, false
	}
	desc := (*storageDeviceDescriptor)(unsafe.Pointer(&buf[0]))
	vendor := extractCString(buf[:bytesReturned], desc.VendorIDOffset)
	product := extractCString(buf[:bytesReturned], desc.ProductIDOffset)
	switch {
	case vendor != "" && product != "" && !strings.HasPrefix(strings.ToLower(product), strings.ToLower(vendor)):
		name = vendor + " " + product
	case product != "":
		name = product
	case vendor != "":
		name = vendor
	default:
		name = fmt.Sprintf("Drive %d", idx)
	}
	name = strings.Join(strings.Fields(name), " ")
	bus = storageBusTypeName(desc.BusType)
	removable = desc.RemovableMedia != 0 || desc.BusType == 7 // USB
	return name, bus, removable, true
}

func queryDriveTemperature(h uintptr, propID uint32) (tempC float64, warnC, critC int, ok bool) {
	q := storagePropertyQuery{
		PropertyID: propID,
		QueryType:  propertyStandardQuery,
	}
	buf := make([]byte, 512)
	var bytesReturned uint32
	ret, _, _ := procDeviceIoControl.Call(
		h,
		ioctlStorageQueryProperty,
		uintptr(unsafe.Pointer(&q)),
		unsafe.Sizeof(q),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		uintptr(unsafe.Pointer(&bytesReturned)),
		0,
	)
	hdrSize := int(unsafe.Sizeof(storageTemperatureDataDescriptor{}))
	infoSize := int(unsafe.Sizeof(storageTemperatureInfo{}))
	if ret == 0 || int(bytesReturned) < hdrSize+infoSize {
		return 0, 0, 0, false
	}
	hdr := (*storageTemperatureDataDescriptor)(unsafe.Pointer(&buf[0]))
	count := int(hdr.InfoCount)
	if count <= 0 {
		return 0, 0, 0, false
	}
	maxCount := (int(bytesReturned) - hdrSize) / infoSize
	if count > maxCount {
		count = maxCount
	}

	// Pick the primary (index 0) or highest valid sensor reading in [5°C, 115°C]
	best := -999
	for i := 0; i < count; i++ {
		off := hdrSize + i*infoSize
		t := int(int16(binary.LittleEndian.Uint16(buf[off+2 : off+4])))
		if t >= 5 && t <= 115 {
			if i == 0 || best < 0 {
				best = t
				break
			}
		}
	}
	if best < 5 {
		for i := 0; i < count; i++ {
			off := hdrSize + i*infoSize
			t := int(int16(binary.LittleEndian.Uint16(buf[off+2 : off+4])))
			if t >= 5 && t <= 115 && t > best {
				best = t
			}
		}
	}
	if best < 5 {
		return 0, 0, 0, false
	}
	if hdr.WarningTemperature > 20 && hdr.WarningTemperature < 120 {
		warnC = int(hdr.WarningTemperature)
	}
	if hdr.CriticalTemperature > 20 && hdr.CriticalTemperature < 130 {
		critC = int(hdr.CriticalTemperature)
	}
	return float64(best), warnC, critC, true
}

// sampleStorageDrives reads physical drive names and temperatures using pure user-mode
// IOCTL_STORAGE_QUERY_PROPERTY (dwDesiredAccess = 0, no Administrator required).
func sampleStorageDrives() (drives []StorageDrive, primaryTemp float64, primaryName string, hasPrimary bool) {
	consecutiveMisses := 0
	for idx := 0; idx < 16; idx++ {
		path, _ := syscall.UTF16PtrFromString(fmt.Sprintf(`\\.\PhysicalDrive%d`, idx))
		// dwDesiredAccess = 0 allows metadata & temperature IOCTLs without Admin rights!
		h, _, _ := procCreateFileW.Call(
			uintptr(unsafe.Pointer(path)),
			0,
			fileShareRead|fileShareWrite,
			0,
			openExisting,
			0,
			0,
		)
		if h == 0 || h == ^uintptr(0) {
			consecutiveMisses++
			if consecutiveMisses >= 4 && idx >= 4 {
				break
			}
			continue
		}
		consecutiveMisses = 0

		name, bus, removable, _ := queryDriveIdentity(h, idx)
		tempC, warnC, critC, ok := queryDriveTemperature(h, storageDeviceTemperatureProperty)
		if !ok {
			tempC, warnC, critC, ok = queryDriveTemperature(h, storageAdapterTemperatureProperty)
		}
		procCloseHandle.Call(h)

		d := StorageDrive{
			Index:     idx,
			Name:      name,
			BusType:   bus,
			Removable: removable,
			TempC:     tempC,
			HasTemp:   ok,
			WarnTempC: warnC,
			CritTempC: critC,
		}
		drives = append(drives, d)
	}

	// Select hottest non-removable drive (preferring NVMe/SATA); fallback to any drive with temp
	for _, pass := range []bool{false, true} {
		for _, d := range drives {
			if !d.HasTemp {
				continue
			}
			if !pass && d.Removable {
				continue
			}
			if !hasPrimary || d.TempC > primaryTemp {
				primaryTemp = d.TempC
				primaryName = d.Name
				hasPrimary = true
			}
		}
		if hasPrimary {
			break
		}
	}
	return drives, primaryTemp, primaryName, hasPrimary
}
