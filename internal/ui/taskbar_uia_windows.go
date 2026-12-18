//go:build windows

package ui

import (
	"runtime"
	"sort"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/wincom"
)

// Pure-Go Win32 UI Automation (COM IUIAutomation) taskbar icon detector.
// Measures the real bounding rectangles of Windows 10/11 taskbar buttons
// (Widgets, Start, Search, Task View, pinned & running app icons) on a dedicated
// MTA background worker with a fast lock-free cache so WndProc never blocks.

var (
	modOle32UI             = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeExUI   = modOle32UI.NewProc("CoInitializeEx")
	procCoCreateInstanceUI = modOle32UI.NewProc("CoCreateInstance")
)

type uiaGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	// CLSID_CUIAutomation {FF48DBA4-60EF-4201-AA87-54103EEF594E}
	clsidCUIAutomation = uiaGUID{
		Data1: 0xFF48DBA4, Data2: 0x60EF, Data3: 0x4201,
		Data4: [8]byte{0xAA, 0x87, 0x54, 0x10, 0x3E, 0xEF, 0x59, 0x4E},
	}
	// IID_IUIAutomation {30CBE57D-D9D0-452A-AB13-7AC5AC4825EE}
	iidIUIAutomation = uiaGUID{
		Data1: 0x30CBE57D, Data2: 0xD9D0, Data3: 0x452A,
		Data4: [8]byte{0xAB, 0x13, 0x7A, 0xC5, 0xAC, 0x48, 0x25, 0xEE},
	}
)

const (
	coinitMultithreadedUI = 0x0
	clsctxInprocServerUI  = 0x1

	uiaTreeScopeDescendants = 4
	uiaAutomationModeNone   = 0

	uiaPropBoundingRectangle = 30001
	uiaPropControlType       = 30003
	uiaPropIsOffscreen       = 30022

	uiaCtrlButton      = 50000
	uiaCtrlCheckBox    = 50002
	uiaCtrlEdit        = 50004
	uiaCtrlMenuItem    = 50011
	uiaCtrlTabItem     = 50019
	uiaCtrlSplitButton = 50031
)

func uiaRelease(obj uintptr) {
	wincom.Release(obj)
}

func isInteractiveTaskbarControlType(ct int32) bool {
	switch ct {
	case uiaCtrlButton, uiaCtrlCheckBox, uiaCtrlEdit, uiaCtrlMenuItem, uiaCtrlTabItem, uiaCtrlSplitButton:
		return true
	default:
		return false
	}
}

// mergeTaskbarSpans sorts and merges overlapping or adjacent 1D spans separated by <= mergeGap pixels.
func mergeTaskbarSpans(raw []horizSpan, mergeGap int32) []horizSpan {
	if len(raw) == 0 {
		return nil
	}
	valid := make([]horizSpan, 0, len(raw))
	for _, s := range raw {
		if s.valid() {
			valid = append(valid, s)
		}
	}
	if len(valid) == 0 {
		return nil
	}
	sort.Slice(valid, func(i, j int) bool {
		if valid[i].Left != valid[j].Left {
			return valid[i].Left < valid[j].Left
		}
		return valid[i].Right < valid[j].Right
	})

	out := make([]horizSpan, 0, len(valid))
	cur := valid[0]
	for _, s := range valid[1:] {
		if s.Left <= cur.Right+mergeGap {
			if s.Right > cur.Right {
				cur.Right = s.Right
			}
		} else {
			out = append(out, cur)
			cur = s
		}
	}
	out = append(out, cur)
	return out
}

// filterTaskbarElementRects converts raw child control bounding rects into merged primary-axis
// occupied spans, excluding full-bar containers and elements beyond trayLimit.
func filterTaskbarElementRects(rects []rect, trayRc rect, trayLimit int32, vertical bool, scale float32) []horizSpan {
	if scale <= 0 {
		scale = 1.0
	}
	barLen := trayRc.Right - trayRc.Left
	if vertical {
		barLen = trayRc.Bottom - trayRc.Top
	}
	if barLen <= 0 {
		return nil
	}
	maxElemExtent := int32(float32(barLen) * 0.72)
	minElemExtent := int32(6 * scale)
	mergeGap := int32(28 * scale)

	raw := make([]horizSpan, 0, len(rects))
	for _, rc := range rects {
		// Must intersect the taskbar rect in both axes
		if rc.Right <= trayRc.Left || rc.Left >= trayRc.Right || rc.Bottom <= trayRc.Top || rc.Top >= trayRc.Bottom {
			continue
		}
		var a, b int32
		if vertical {
			a, b = rc.Top, rc.Bottom
			if a < trayRc.Top {
				a = trayRc.Top
			}
			if b > trayRc.Bottom {
				b = trayRc.Bottom
			}
		} else {
			a, b = rc.Left, rc.Right
			if a < trayRc.Left {
				a = trayRc.Left
			}
			if b > trayRc.Right {
				b = trayRc.Right
			}
		}
		ext := b - a
		if ext < minElemExtent || ext > maxElemExtent {
			continue
		}
		// Skip elements inside the system tray / clock zone (already bounded by bounds.MaxX)
		if trayLimit > 0 && a >= trayLimit-2 {
			continue
		}
		if trayLimit > 0 && b > trayLimit {
			b = trayLimit
			if b-a < minElemExtent {
				continue
			}
		}
		raw = append(raw, horizSpan{Left: a, Right: b})
	}
	return mergeTaskbarSpans(raw, mergeGap)
}

type taskbarProbeReq struct {
	hwnd      uintptr
	trayRc    rect
	trayLimit int32
	vertical  bool
	scale     float32
	done      chan struct{}
}

type taskbarProbeEntry struct {
	spans     []horizSpan
	updatedAt time.Time
	probed    bool
}

type taskbarUIAProber struct {
	mu      sync.RWMutex
	cache   map[uintptr]taskbarProbeEntry
	pending map[uintptr]bool
	reqCh   chan taskbarProbeReq
	once    sync.Once
}

var globalTaskbarProber = &taskbarUIAProber{
	cache:   make(map[uintptr]taskbarProbeEntry),
	pending: make(map[uintptr]bool),
	reqCh:   make(chan taskbarProbeReq, 16),
}

// taskbarOccupiedSpansOverride allows unit tests to inject synthetic Windows icon blocks cleanly.
var taskbarOccupiedSpansOverride func(target taskbarTarget) ([]horizSpan, bool)

func (p *taskbarUIAProber) ensureStarted() {
	p.once.Do(func() {
		go p.workerLoop()
	})
}

func (p *taskbarUIAProber) workerLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	procCoInitializeExUI.Call(0, coinitMultithreadedUI)

	var uia, cond, cacheReq uintptr
	initUIA := func() bool {
		if uia != 0 && cond != 0 && cacheReq != 0 {
			return true
		}
		if cacheReq != 0 {
			uiaRelease(cacheReq)
			cacheReq = 0
		}
		if cond != 0 {
			uiaRelease(cond)
			cond = 0
		}
		if uia != 0 {
			uiaRelease(uia)
			uia = 0
		}

		hr, _, _ := procCoCreateInstanceUI.Call(
			uintptr(unsafe.Pointer(&clsidCUIAutomation)),
			0,
			clsctxInprocServerUI,
			uintptr(unsafe.Pointer(&iidIUIAutomation)),
			uintptr(unsafe.Pointer(&uia)),
		)
		if hr != 0 || uia == 0 {
			uia = 0
			return false
		}

		// IUIAutomation::get_ControlViewCondition (vtable[18])
		hr = wincom.Call(uia, 18, uintptr(unsafe.Pointer(&cond)))
		if hr != 0 || cond == 0 {
			uiaRelease(uia)
			uia = 0
			return false
		}

		// IUIAutomation::CreateCacheRequest (vtable[20])
		hr = wincom.Call(uia, 20, uintptr(unsafe.Pointer(&cacheReq)))
		if hr != 0 || cacheReq == 0 {
			uiaRelease(cond)
			uiaRelease(uia)
			cond, uia = 0, 0
			return false
		}

		// AddProperty (vtable[3]) for BoundingRectangle, ControlType, IsOffscreen
		wincom.Call(cacheReq, 3, uiaPropBoundingRectangle)
		wincom.Call(cacheReq, 3, uiaPropControlType)
		wincom.Call(cacheReq, 3, uiaPropIsOffscreen)
		// put_AutomationElementMode(None) (vtable[11]) — lightweight cached snapshots only
		wincom.Call(cacheReq, 11, uiaAutomationModeNone)
		return true
	}

	for req := range p.reqCh {
		var spans []horizSpan
		ok := false
		if req.hwnd != 0 && initUIA() {
			rects, queryOK := queryTaskbarControlRects(uia, cond, cacheReq, req.hwnd)
			if queryOK {
				spans = filterTaskbarElementRects(rects, req.trayRc, req.trayLimit, req.vertical, req.scale)
				ok = true
			}
		}

		p.mu.Lock()
		if ok || !p.cache[req.hwnd].probed {
			p.cache[req.hwnd] = taskbarProbeEntry{
				spans:     spans,
				updatedAt: time.Now(),
				probed:    ok,
			}
		} else {
			// Keep previous valid spans on transient failure, bump timestamp to avoid hot loop
			ent := p.cache[req.hwnd]
			ent.updatedAt = time.Now()
			p.cache[req.hwnd] = ent
		}
		delete(p.pending, req.hwnd)
		p.mu.Unlock()

		if req.done != nil {
			close(req.done)
		}
	}
}

func queryTaskbarControlRects(uia, cond, cacheReq, taskbarHwnd uintptr) ([]rect, bool) {
	if uia == 0 || cond == 0 || cacheReq == 0 || taskbarHwnd == 0 {
		return nil, false
	}

	// IUIAutomation::ElementFromHandle (vtable[6])
	var root uintptr
	hr := wincom.Call(uia, 6, taskbarHwnd, uintptr(unsafe.Pointer(&root)))
	if hr != 0 || root == 0 {
		return nil, false
	}
	defer uiaRelease(root)

	// IUIAutomationElement::FindAllBuildCache (vtable[8])
	var arr uintptr
	hr = wincom.Call(root, 8, uiaTreeScopeDescendants, cond, cacheReq, uintptr(unsafe.Pointer(&arr)))
	if hr != 0 || arr == 0 {
		return nil, false
	}
	defer uiaRelease(arr)

	// IUIAutomationElementArray::get_Length (vtable[3])
	var count int32
	hr = wincom.Call(arr, 3, uintptr(unsafe.Pointer(&count)))
	if hr != 0 || count <= 0 {
		return nil, hr == 0
	}
	if count > 256 {
		count = 256
	}

	out := make([]rect, 0, count)
	for i := int32(0); i < count; i++ {
		var el uintptr
		// IUIAutomationElementArray::GetElement (vtable[4])
		hr = wincom.Call(arr, 4, uintptr(i), uintptr(unsafe.Pointer(&el)))
		if hr != 0 || el == 0 {
			continue
		}

		// get_CachedControlType (vtable[53])
		var ctrlType int32
		hr = wincom.Call(el, 53, uintptr(unsafe.Pointer(&ctrlType)))
		if hr != 0 || !isInteractiveTaskbarControlType(ctrlType) {
			uiaRelease(el)
			continue
		}

		// get_CachedIsOffscreen (vtable[70])
		var isOff int32
		hr = wincom.Call(el, 70, uintptr(unsafe.Pointer(&isOff)))
		if hr == 0 && isOff != 0 {
			uiaRelease(el)
			continue
		}

		// get_CachedBoundingRectangle (vtable[75])
		var rc rect
		hr = wincom.Call(el, 75, uintptr(unsafe.Pointer(&rc)))
		uiaRelease(el)
		if hr != 0 || rc.Right <= rc.Left || rc.Bottom <= rc.Top {
			continue
		}
		out = append(out, rc)
	}
	return out, true
}

// probeTaskbarOccupiedSpans returns the merged primary-axis spans currently occupied by real
// Windows taskbar UI elements (Start, Search, Widgets, pinned & open app icons) on target.
// Returns (spans, true) when live UIA data is available, or (nil, false) if unavailable.
func probeTaskbarOccupiedSpans(target taskbarTarget, trayLimit int32, scale float32, fastTTL bool) ([]horizSpan, bool) {
	if taskbarOccupiedSpansOverride != nil {
		return taskbarOccupiedSpansOverride(target)
	}
	if target.Hwnd == 0 {
		return nil, false
	}

	ttl := 750 * time.Millisecond
	if fastTTL {
		ttl = 250 * time.Millisecond
	}

	p := globalTaskbarProber
	p.ensureStarted()

	p.mu.RLock()
	ent, exists := p.cache[target.Hwnd]
	p.mu.RUnlock()

	if exists && time.Since(ent.updatedAt) < ttl {
		if !ent.probed {
			return nil, false
		}
		cp := make([]horizSpan, len(ent.spans))
		copy(cp, ent.spans)
		return cp, true
	}

	// Schedule background refresh (deduplicated per taskbar HWND)
	var waitCh chan struct{}
	p.mu.Lock()
	if !p.pending[target.Hwnd] {
		p.pending[target.Hwnd] = true
		if !exists {
			waitCh = make(chan struct{})
		}
		req := taskbarProbeReq{
			hwnd:      target.Hwnd,
			trayRc:    target.TrayRc,
			trayLimit: trayLimit,
			vertical:  target.isVertical(),
			scale:     scale,
			done:      waitCh,
		}
		select {
		case p.reqCh <- req:
		default:
			delete(p.pending, target.Hwnd)
			waitCh = nil
		}
	}
	p.mu.Unlock()

	// On the very first probe for a taskbar HWND, wait briefly so initial placement uses live bounds
	if waitCh != nil {
		select {
		case <-waitCh:
		case <-time.After(140 * time.Millisecond):
		}
		p.mu.RLock()
		ent, exists = p.cache[target.Hwnd]
		p.mu.RUnlock()
	}

	if !exists || !ent.probed {
		return nil, false
	}
	cp := make([]horizSpan, len(ent.spans))
	copy(cp, ent.spans)
	return cp, true
}

// invalidateTaskbarProbeCache clears cached UIA icon bounds (e.g. after Explorer restart or display change).
func invalidateTaskbarProbeCache() {
	p := globalTaskbarProber
	p.mu.Lock()
	p.cache = make(map[uintptr]taskbarProbeEntry)
	p.mu.Unlock()
}
