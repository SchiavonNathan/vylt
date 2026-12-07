//go:build windows

package ui

import (
	"syscall"
	"unsafe"
)

const (
	wmDisplayChange = 0x007E
	wmDpiChanged    = 0x02E0

	explorerAdvancedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced`
)

// horizSpan represents a horizontal pixel interval [Left, Right) on a taskbar.
type horizSpan struct {
	Left  int32
	Right int32
}

func (s horizSpan) valid() bool {
	return s.Right > s.Left
}

// taskbarSafeBounds describes the usable horizontal region [MinX, MaxX] for placing
// a widget of a given width on a taskbar, excluding the Windows System Tray / clock
// and respecting monitor bounds.
type taskbarSafeBounds struct {
	MinX       int32
	MaxX       int32
	TrayLeft   int32
	CenterSpan horizSpan // estimated/probed center icon band when TaskbarAl == 1
	Centered   bool
}

// isTaskbarCentered reads HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced\TaskbarAl.
// On Windows 11, 1 (default) = centered icons, 0 = left-aligned icons.
func isTaskbarCentered() bool {
	return readRegistryDWORD(explorerAdvancedKey, "TaskbarAl", 1) != 0
}

// probeTaskbarSafeBounds queries the Windows taskbar child windows (TrayNotifyWnd, MSTaskSwWClass)
// to compute safe horizontal placement bounds for a widget of width `width` at DPI `scale`.
func probeTaskbarSafeBounds(target taskbarTarget, width int32, scale float32) taskbarSafeBounds {
	if scale <= 0 {
		scale = 1.0
	}
	edgePad := int32(6 * scale)
	trayGap := int32(8 * scale)

	minX := target.TrayRc.Left + edgePad
	if target.MonRc.Left+edgePad > minX {
		minX = target.MonRc.Left + edgePad
	}

	trayRightLimit := target.TrayRc.Right - edgePad
	if target.MonRc.Right-edgePad < trayRightLimit {
		trayRightLimit = target.MonRc.Right - edgePad
	}

	var trayLeft int32
	if target.Hwnd != 0 {
		if target.IsPrimary {
			notifyCls, _ := syscall.UTF16PtrFromString("TrayNotifyWnd")
			notifyHwnd, _, _ := procFindWindowExW.Call(target.Hwnd, 0, uintptr(unsafe.Pointer(notifyCls)), 0)
			if notifyHwnd != 0 {
				var notifyRc rect
				procGetWindowRect.Call(notifyHwnd, uintptr(unsafe.Pointer(&notifyRc)))
				if notifyRc.Left > target.TrayRc.Left && notifyRc.Left < target.TrayRc.Right {
					trayLeft = notifyRc.Left
				}
			}
		} else {
			// Secondary taskbar clock area on Windows 11 (~100px scaled on right edge)
			clockCls, _ := syscall.UTF16PtrFromString("ClockButton")
			clockHwnd, _, _ := procFindWindowExW.Call(target.Hwnd, 0, uintptr(unsafe.Pointer(clockCls)), 0)
			if clockHwnd != 0 {
				var clockRc rect
				procGetWindowRect.Call(clockHwnd, uintptr(unsafe.Pointer(&clockRc)))
				if clockRc.Left > target.TrayRc.Left && clockRc.Left < target.TrayRc.Right {
					trayLeft = clockRc.Left
				}
			}
		}
	}

	rightEdge := trayRightLimit
	if trayLeft > 0 && trayLeft-trayGap < rightEdge {
		rightEdge = trayLeft - trayGap
	}

	maxX := rightEdge - width
	if maxX < minX {
		maxX = minX
	}

	centered := isTaskbarCentered()
	var centerSpan horizSpan
	if centered {
		// Probe classic MSTaskSwWClass if it has a narrower bounds rect, otherwise use a
		// conservative center-icon safe zone (~22% of wide taskbars, capped cleanly).
		barW := target.TrayRc.Right - target.TrayRc.Left
		if barW > int32(900*scale) {
			halfCenter := int32(180 * scale)
			if barW/6 < halfCenter {
				halfCenter = barW / 6
			}
			mid := (target.TrayRc.Left + target.TrayRc.Right) / 2
			centerSpan = horizSpan{Left: mid - halfCenter, Right: mid + halfCenter}
		}
	}

	return taskbarSafeBounds{
		MinX:       minX,
		MaxX:       maxX,
		TrayLeft:   trayLeft,
		CenterSpan: centerSpan,
		Centered:   centered,
	}
}

// resolveNonOverlappingX adjusts candidate x (for a widget of width `width`) so that it stays
// strictly inside [minX, maxX] and does not collide with `sibling` (maintaining `gap` pixels).
func resolveNonOverlappingX(x, width, minX, maxX int32, sibling horizSpan, gap int32) int32 {
	if maxX < minX {
		maxX = minX
	}
	if x < minX {
		x = minX
	}
	if x > maxX {
		x = maxX
	}
	if !sibling.valid() || width <= 0 {
		return x
	}

	// Check overlap with required breathing gap
	if x+width+gap <= sibling.Left || x >= sibling.Right+gap {
		return x
	}

	candLeft := sibling.Left - gap - width
	candRight := sibling.Right + gap
	leftOK := candLeft >= minX && candLeft <= maxX
	rightOK := candRight >= minX && candRight <= maxX

	switch {
	case leftOK && rightOK:
		dL := x - candLeft
		if dL < 0 {
			dL = -dL
		}
		dR := candRight - x
		if dR < 0 {
			dR = -dR
		}
		if dL <= dR {
			return candLeft
		}
		return candRight
	case leftOK:
		return candLeft
	case rightOK:
		return candRight
	default:
		// Taskbar is very narrow: pick whichever side yields less overlap
		if candLeft < minX {
			overlapLeft := (minX + width) - sibling.Left
			overlapRight := sibling.Right - maxX
			if overlapLeft <= overlapRight {
				return minX
			}
			return maxX
		}
		return x
	}
}

// snapTaskbarDragX applies smooth magnetic snapping and anti-collision while the user drags
// a widget horizontally along the Windows 11 taskbar.
func snapTaskbarDragX(rawX, width int32, bounds taskbarSafeBounds, sibling horizSpan, scale float32) int32 {
	if scale <= 0 {
		scale = 1.0
	}
	gap := int32(10 * scale)
	snapThresh := int32(12 * scale)

	x := rawX
	if x < bounds.MinX {
		x = bounds.MinX
	}
	if x > bounds.MaxX {
		x = bounds.MaxX
	}

	// Collect magnetic snap anchors
	anchors := make([]int32, 0, 6)
	anchors = append(anchors, bounds.MinX, bounds.MaxX)
	if sibling.valid() {
		if aL := sibling.Left - gap - width; aL >= bounds.MinX && aL <= bounds.MaxX {
			anchors = append(anchors, aL)
		}
		if aR := sibling.Right + gap; aR >= bounds.MinX && aR <= bounds.MaxX {
			anchors = append(anchors, aR)
		}
	}
	if bounds.CenterSpan.valid() {
		if cL := bounds.CenterSpan.Left - gap - width; cL >= bounds.MinX && cL <= bounds.MaxX {
			anchors = append(anchors, cL)
		}
		if cR := bounds.CenterSpan.Right + gap; cR >= bounds.MinX && cR <= bounds.MaxX {
			anchors = append(anchors, cR)
		}
	}

	bestDist := snapThresh + 1
	snapped := x
	for _, anchor := range anchors {
		d := x - anchor
		if d < 0 {
			d = -d
		}
		if d <= snapThresh && d < bestDist {
			bestDist = d
			snapped = anchor
		}
	}

	// Hard anti-collision against sibling widget so the two Vylt bars never overlap
	return resolveNonOverlappingX(snapped, width, bounds.MinX, bounds.MaxX, sibling, gap)
}

// siblingSpanForTaskbar returns the horizontal span currently occupied by the other Vylt
// taskbar widget on the same taskbar HWND (primary or secondary monitor).
func siblingSpanForTaskbar(forMedia bool, taskbarHwnd uintptr) horizSpan {
	if taskbarHwnd == 0 {
		return horizSpan{}
	}
	if forMedia {
		w := activeWidget
		if w == nil || !w.enabled || w.hiddenFS {
			return horizSpan{}
		}
		if w.taskbarHwnd == taskbarHwnd && w.curW > 0 && isWinVisible(w.hwnd) {
			return horizSpan{Left: w.curX, Right: w.curX + w.curW}
		}
		for _, p := range w.peers {
			if p.taskbarHwnd == taskbarHwnd && p.curW > 0 && isWinVisible(p.hwnd) {
				return horizSpan{Left: p.curX, Right: p.curX + p.curW}
			}
		}
		return horizSpan{}
	}

	mw := activeMediaWidget
	if mw == nil || !mw.enabled || mw.hiddenFS {
		return horizSpan{}
	}
	if mw.taskbarHwnd == taskbarHwnd && mw.curW > 0 && isWinVisible(mw.hwnd) {
		return horizSpan{Left: mw.curX, Right: mw.curX + mw.curW}
	}
	for _, p := range mw.peers {
		if p.taskbarHwnd == taskbarHwnd && p.curW > 0 && isWinVisible(p.hwnd) {
			return horizSpan{Left: p.curX, Right: p.curX + p.curW}
		}
	}
	return horizSpan{}
}

// findTaskbarForHwnd looks up the taskbarTarget matching a taskbar HWND (falling back to primary).
func findTaskbarForHwnd(taskbarHwnd uintptr) (taskbarTarget, bool) {
	bars := enumerateTaskbars()
	if len(bars) == 0 {
		return taskbarTarget{}, false
	}
	for _, b := range bars {
		if b.Hwnd == taskbarHwnd {
			return b, true
		}
	}
	return bars[0], true
}
