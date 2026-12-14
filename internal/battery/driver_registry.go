package battery

import (
	"fmt"
	"sort"

	"vylt/internal/hid"
)

// DriverPass separates primary active protocol drivers from fallback/idle dongle detectors.
type DriverPass int

const (
	PassPrimary  DriverPass = 1
	PassFallback DriverPass = 2
)

// HIDDriver defines a standardized, pluggable HID battery driver.
type HIDDriver interface {
	// Name returns a unique, human-readable driver identifier (e.g. "logitech-hidpp").
	Name() string
	// Priority controls execution order within the same pass (lower runs first).
	Priority() int
	// Pass indicates whether this driver runs in the primary or fallback pass.
	Pass() DriverPass
	// VendorIDs returns the USB Vendor IDs targeted by this driver.
	// Returning nil or an empty slice registers the driver as a wildcard matcher
	// (evaluated for any VID, e.g. usage-page based protocols like Compx 0xFF02).
	VendorIDs() []uint16
	// Match reports whether ep should be queried by this driver.
	Match(ep hid.DeviceInfo) bool
	// Query interrogates ep and returns discovered devices, optional additional
	// "VID:PID" keys to mark as claimed, and whether the endpoint was claimed.
	Query(ep hid.DeviceInfo) (devices []DeviceBattery, extraClaimed []string, ok bool)
}

// FuncDriver is a declarative HIDDriver implementation backed by closures,
// making it straightforward to register new protocols cleanly.
type FuncDriver struct {
	DriverName     string
	DriverPriority int
	DriverPass     DriverPass
	VIDs           []uint16
	MatchFn        func(ep hid.DeviceInfo) bool
	QueryFn        func(ep hid.DeviceInfo) (devices []DeviceBattery, extraClaimed []string, ok bool)
}

func (f FuncDriver) Name() string        { return f.DriverName }
func (f FuncDriver) Priority() int       { return f.DriverPriority }
func (f FuncDriver) Pass() DriverPass    { return f.DriverPass }
func (f FuncDriver) VendorIDs() []uint16 { return f.VIDs }

func (f FuncDriver) Match(ep hid.DeviceInfo) bool {
	if f.MatchFn == nil {
		return true
	}
	return f.MatchFn(ep)
}

func (f FuncDriver) Query(ep hid.DeviceInfo) ([]DeviceBattery, []string, bool) {
	if f.QueryFn == nil {
		return nil, nil, false
	}
	return f.QueryFn(ep)
}

type registeredDriver struct {
	driver HIDDriver
	order  int
}

// DriverRegistry indexes HIDDriver implementations by VID and priority for
// deterministic, extensible endpoint dispatch.
type DriverRegistry struct {
	all       []registeredDriver
	byVID     map[uint16][]registeredDriver
	wildcards []registeredDriver
}

// NewDriverRegistry creates an empty HID driver registry.
func NewDriverRegistry() *DriverRegistry {
	return &DriverRegistry{
		byVID: make(map[uint16][]registeredDriver),
	}
}

// Register adds a driver to the registry, indexing it by VendorIDs (or as a wildcard).
func (r *DriverRegistry) Register(d HIDDriver) {
	if r == nil || d == nil {
		return
	}
	entry := registeredDriver{driver: d, order: len(r.all)}
	r.all = append(r.all, entry)

	vids := d.VendorIDs()
	if len(vids) == 0 {
		r.wildcards = append(r.wildcards, entry)
		return
	}
	seen := make(map[uint16]bool, len(vids))
	for _, vid := range vids {
		if seen[vid] {
			continue
		}
		seen[vid] = true
		r.byVID[vid] = append(r.byVID[vid], entry)
	}
}

// Drivers returns all registered drivers sorted by (Pass, Priority, registration order).
func (r *DriverRegistry) Drivers() []HIDDriver {
	if r == nil {
		return nil
	}
	cp := make([]registeredDriver, len(r.all))
	copy(cp, r.all)
	sortRegistered(cp)
	out := make([]HIDDriver, len(cp))
	for i, e := range cp {
		out[i] = e.driver
	}
	return out
}

// MatchingDrivers returns all registered drivers for the given pass that match ep,
// ordered deterministically by (Priority, registration order).
func (r *DriverRegistry) MatchingDrivers(ep hid.DeviceInfo, pass DriverPass) []HIDDriver {
	if r == nil {
		return nil
	}
	var candidates []registeredDriver
	for _, e := range r.byVID[ep.VendorID] {
		if e.driver.Pass() == pass && e.driver.Match(ep) {
			candidates = append(candidates, e)
		}
	}
	for _, e := range r.wildcards {
		if e.driver.Pass() == pass && e.driver.Match(ep) {
			candidates = append(candidates, e)
		}
	}
	sortRegistered(candidates)
	out := make([]HIDDriver, len(candidates))
	for i, e := range candidates {
		out[i] = e.driver
	}
	return out
}

// Scan dispatches endpoints through PassPrimary followed by PassFallback,
// deduplicating claimed VID:PID pairs and merging devices with matching IDs.
func (r *DriverRegistry) Scan(endpoints []hid.DeviceInfo) ([]DeviceBattery, map[string]bool) {
	var results []DeviceBattery
	handled := make(map[string]bool)
	if r == nil || len(endpoints) == 0 {
		return results, handled
	}

	runPass := func(pass DriverPass) {
		for _, ep := range endpoints {
			vidPid := fmt.Sprintf("%04X:%04X", ep.VendorID, ep.ProductID)
			if handled[vidPid] {
				continue
			}
			for _, drv := range r.MatchingDrivers(ep, pass) {
				devs, extraClaimed, ok := drv.Query(ep)
				if !ok {
					continue
				}
				handled[vidPid] = true
				for _, extra := range extraClaimed {
					if extra != "" {
						handled[extra] = true
					}
				}
				for _, dev := range devs {
					results = upsertDeviceByID(results, dev)
				}
				break
			}
		}
	}

	runPass(PassPrimary)
	runPass(PassFallback)
	return results, handled
}

func upsertDeviceByID(results []DeviceBattery, dev DeviceBattery) []DeviceBattery {
	if dev.ID != "" {
		for i := range results {
			if results[i].ID == dev.ID {
				results[i] = dev
				return results
			}
		}
	}
	return append(results, dev)
}

func sortRegistered(items []registeredDriver) {
	sort.Slice(items, func(i, j int) bool {
		pi, pj := items[i].driver.Pass(), items[j].driver.Pass()
		if pi != pj {
			return pi < pj
		}
		priI, priJ := items[i].driver.Priority(), items[j].driver.Priority()
		if priI != priJ {
			return priI < priJ
		}
		return items[i].order < items[j].order
	})
}
