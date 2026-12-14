//go:build windows

package battery

import (
	"sync"
	"time"

	"vylt/internal/hid"
)

// HIDEventListener holds passive, read-only handles to push-capable wireless receivers
// (such as Logitech HID++ 2.0 and Compx 17B dongles) so Vylt detects waking/connecting
// peripherals behind already-plugged dongles without waiting for the next poll cycle.
// It never writes to any HID device.
type HIDEventListener struct {
	onEvent  func()
	stopCh   chan struct{}
	rescanCh chan struct{}
	once     sync.Once
}

func NewHIDEventListener(onEvent func()) *HIDEventListener {
	return &HIDEventListener{
		onEvent:  onEvent,
		stopCh:   make(chan struct{}),
		rescanCh: make(chan struct{}, 1),
	}
}

func (l *HIDEventListener) Start() {
	go l.run()
}

func (l *HIDEventListener) NotifyDevicesChanged() {
	select {
	case l.rescanCh <- struct{}{}:
	default:
	}
}

func (l *HIDEventListener) Stop() {
	l.once.Do(func() {
		close(l.stopCh)
	})
}

func isCloudFlightPID(vid, pid uint16) bool {
	return (vid == 0x0951 && (pid == 0x16C4 || pid == 0x1723 || pid == 0x1749)) ||
		(vid == 0x03F0 && pid == 0x0E90)
}

func isPushCapableReceiver(ep hid.DeviceInfo) bool {
	// Logitech HID++ 2.0 receiver notifications (VID 0x046D, UP=0xFF00)
	if ep.VendorID == 0x046D && ep.UsagePage == 0xFF00 && (ep.InputReportLen == 7 || ep.InputReportLen == 20) {
		return true
	}
	// Compx 17-byte 2.4 GHz receivers (UP=0xFF02)
	if ep.UsagePage == 0xFF02 && ep.InputReportLen == 17 && ep.OutputReportLen == 17 {
		return true
	}
	// HyperX Cloud Flight Wireless power-on/power-off notification collection (UP=0xFFC0, 2-byte reports)
	if isCloudFlightPID(ep.VendorID, ep.ProductID) && ep.UsagePage == 0xFFC0 && ep.InputReportLen == 2 {
		return true
	}
	// Delux M900 Pro / Xenta 1D57 passive Input Report 0x03 receivers (UP=0x000A, 5-byte reports)
	if isXentaCandidateEndpoint(ep) {
		return true
	}
	return false
}

// isRelevantHIDEvent filters raw input reports to wake / link / battery notifications.
func isRelevantHIDEvent(ep hid.DeviceInfo, report []byte) bool {
	// HyperX Cloud Flight 2-byte power state push: 0x64 0x01 (on) / 0x64 0x03 (off)
	if isCloudFlightPID(ep.VendorID, ep.ProductID) && ep.UsagePage == 0xFFC0 && len(report) >= 2 {
		return report[0] == 0x64 && (report[1] == 0x01 || report[1] == 0x03)
	}
	if len(report) < 4 {
		return false
	}
	// Logitech HID++ short (0x10) or long (0x11) notifications
	if ep.VendorID == 0x046D && (report[0] == 0x10 || report[0] == 0x11) {
		// Receiver wireless device connection notification (subID 0x41) or battery/power event
		if report[2] == 0x41 || report[2] == 0x04 || report[2] == 0x07 || report[2] == 0x0D {
			return true
		}
		return false
	}
	// Compx 17-byte unsolicited wake / battery status packet
	if ep.UsagePage == 0xFF02 && report[0] == 0x08 && (report[1] == 0x03 || report[1] == 0x04) {
		return true
	}
	// Delux M900 Pro / Xenta 1D57 passive battery frame (03 <model> 40|41 <state> <level>)
	if isXentaCandidateEndpoint(ep) {
		_, ok := parseXentaFrame(report)
		return ok
	}
	return false
}

func (l *HIDEventListener) run() {
	var (
		mu       sync.Mutex
		lastFire time.Time
	)
	fireDebounced := func() {
		mu.Lock()
		now := time.Now()
		if now.Sub(lastFire) < 1200*time.Millisecond {
			mu.Unlock()
			return
		}
		lastFire = now
		mu.Unlock()
		if l.onEvent != nil {
			l.onEvent()
		}
	}

	for {
		genStop := make(chan struct{})
		var wg sync.WaitGroup

		endpoints, _ := hid.Enumerate()
		seenPaths := make(map[string]bool)
		for _, ep := range endpoints {
			if !isPushCapableReceiver(ep) || seenPaths[ep.Path] {
				continue
			}
			dev, err := hid.OpenReadOnly(ep)
			if err != nil {
				continue
			}
			seenPaths[ep.Path] = true
			wg.Add(1)
			go func(info hid.DeviceInfo, d *hid.Device) {
				defer wg.Done()
				defer d.Close()
				isXenta := isXentaCandidateEndpoint(info)
				var (
					hasLastXenta bool
					lastXenta    xentaFrame
					lastXentaAt  time.Time
				)
				for {
					select {
					case <-genStop:
						return
					default:
					}
					rep, err := d.Read(450 * time.Millisecond)
					if err != nil {
						if err == hid.ErrTimeout {
							continue
						}
						return // Handle closed or device unplugged
					}
					if isXenta {
						f, ok := parseXentaFrame(rep)
						if !ok {
							continue
						}
						now := time.Now()
						changed := !hasLastXenta || now.Sub(lastXentaAt) > 8*time.Second || f.State != lastXenta.State || f.Level != lastXenta.Level
						hasLastXenta = true
						lastXenta = f
						lastXentaAt = now
						if changed {
							fireDebounced()
						}
						continue
					}
					if isRelevantHIDEvent(info, rep) {
						fireDebounced()
					}
				}
			}(ep, dev)
		}

		select {
		case <-l.stopCh:
			close(genStop)
			wg.Wait()
			return
		case <-l.rescanCh:
			close(genStop)
			wg.Wait()
			// Brief settle delay before reopening newly arrived interfaces
			select {
			case <-l.stopCh:
				return
			case <-time.After(600 * time.Millisecond):
			}
		}
	}
}
