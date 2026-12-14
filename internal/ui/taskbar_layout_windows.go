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

// taskbarEdge identifies which monitor edge a Windows taskbar is docked to.
type taskbarEdge int

const (
	taskbarEdgeBottom taskbarEdge = iota
	taskbarEdgeTop
	taskbarEdgeLeft
	taskbarEdgeRight
)

func (e taskbarEdge) isVertical() bool {
	return e == taskbarEdgeLeft || e == taskbarEdgeRight
}

// detectTaskbarEdge infers the docked edge of a taskbar from its window rect and monitor rect.
func detectTaskbarEdge(trayRc, monRc rect) taskbarEdge {
	trayW := trayRc.Right - trayRc.Left
	trayH := trayRc.Bottom - trayRc.Top
	if trayH > trayW {
		distLeft := trayRc.Left - monRc.Left
		if distLeft < 0 {
			distLeft = -distLeft
		}
		distRight := monRc.Right - trayRc.Right
		if distRight < 0 {
			distRight = -distRight
		}
		if distLeft <= distRight {
			return taskbarEdgeLeft
		}
		return taskbarEdgeRight
	}
	distTop := trayRc.Top - monRc.Top
	if distTop < 0 {
		distTop = -distTop
	}
	distBottom := monRc.Bottom - trayRc.Bottom
	if distBottom < 0 {
		distBottom = -distBottom
	}
	if distTop < distBottom {
		return taskbarEdgeTop
	}
	return taskbarEdgeBottom
}

// edge returns the detected docked edge for this taskbarTarget.
func (t taskbarTarget) edge() taskbarEdge {
	return detectTaskbarEdge(t.TrayRc, t.MonRc)
}

// isVertical reports whether this taskbar is docked along the left or right monitor edge.
func (t taskbarTarget) isVertical() bool {
	return t.edge().isVertical()
}

// horizSpan represents a 1D pixel interval [Left, Right) along a taskbar's primary axis
// (X for horizontal taskbars, Y for vertical taskbars).
type horizSpan struct {
	Left  int32
	Right int32
}

func (s horizSpan) valid() bool {
	return s.Right > s.Left
}

// taskbarSafeBounds describes the usable region [MinX, MaxX] along a taskbar's primary axis
// (horizontal X for top/bottom taskbars, vertical Y for left/right taskbars) for placing
// a widget of a given primary-axis extent, excluding the Windows System Tray / clock
// and respecting monitor bounds.
type taskbarSafeBounds struct {
	MinX       int32
	MaxX       int32
	TrayLeft   int32 // TrayNotifyWnd / ClockButton start along the primary axis (Left for horiz, Top for vert)
	CenterSpan horizSpan
	Centered   bool
	Vertical   bool
	Edge       taskbarEdge
}

// isTaskbarCentered reads HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced\TaskbarAl.
// On Windows 11, 1 (default) = centered icons, 0 = left-aligned icons.
func isTaskbarCentered() bool {
	return readRegistryDWORD(explorerAdvancedKey, "TaskbarAl", 1) != 0
}

// probeTaskbarSafeBounds queries the Windows taskbar child windows (TrayNotifyWnd, ClockButton)
// to compute safe placement bounds along the taskbar's primary axis (X for horizontal, Y for vertical)
// for a widget of primary-axis extent `extent` (width when horizontal, height when vertical) at DPI `scale`.
func probeTaskbarSafeBounds(target taskbarTarget, extent int32, scale float32) taskbarSafeBounds {
	if scale <= 0 {
		scale = 1.0
	}
	edge := target.edge()
	edgePad := int32(6 * scale)
	trayGap := int32(8 * scale)

	if edge.isVertical() {
		minY := target.TrayRc.Top + edgePad
		if target.MonRc.Top+edgePad > minY {
			minY = target.MonRc.Top + edgePad
		}
		trayBottomLimit := target.TrayRc.Bottom - edgePad
		if target.MonRc.Bottom-edgePad < trayBottomLimit {
			trayBottomLimit = target.MonRc.Bottom - edgePad
		}

		var trayTop int32
		if target.Hwnd != 0 {
			if target.IsPrimary {
				notifyCls, _ := syscall.UTF16PtrFromString("TrayNotifyWnd")
				notifyHwnd, _, _ := procFindWindowExW.Call(target.Hwnd, 0, uintptr(unsafe.Pointer(notifyCls)), 0)
				if notifyHwnd != 0 {
					var notifyRc rect
					procGetWindowRect.Call(notifyHwnd, uintptr(unsafe.Pointer(&notifyRc)))
					if notifyRc.Top > target.TrayRc.Top && notifyRc.Top < target.TrayRc.Bottom {
						trayTop = notifyRc.Top
					}
				}
			} else {
				clockCls, _ := syscall.UTF16PtrFromString("ClockButton")
				clockHwnd, _, _ := procFindWindowExW.Call(target.Hwnd, 0, uintptr(unsafe.Pointer(clockCls)), 0)
				if clockHwnd != 0 {
					var clockRc rect
					procGetWindowRect.Call(clockHwnd, uintptr(unsafe.Pointer(&clockRc)))
					if clockRc.Top > target.TrayRc.Top && clockRc.Top < target.TrayRc.Bottom {
						trayTop = clockRc.Top
					}
				}
			}
		}

		bottomEdge := trayBottomLimit
		if trayTop > 0 && trayTop-trayGap < bottomEdge {
			bottomEdge = trayTop - trayGap
		}

		maxY := bottomEdge - extent
		if maxY < minY {
			maxY = minY
		}

		return taskbarSafeBounds{
			MinX:     minY,
			MaxX:     maxY,
			TrayLeft: trayTop,
			Vertical: true,
			Edge:     edge,
		}
	}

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

	maxX := rightEdge - extent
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
		Vertical:   false,
		Edge:       edge,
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

// siblingSpanForTaskbar returns the primary-axis span currently occupied by the other Vylt
// taskbar widget on the same taskbar HWND (horizontal [X, X+W) or vertical [Y, Y+H)).
func siblingSpanForTaskbar(forMedia bool, taskbarHwnd uintptr) horizSpan {
	return siblingAxisSpanForTaskbar(forMedia, taskbarHwnd, false)
}

// siblingAxisSpanForTaskbar returns the primary-axis span occupied by the sibling Vylt widget
// on the same taskbar HWND: [curY, curY+curH) when vertical is true, or [curX, curX+curW) otherwise.
func siblingAxisSpanForTaskbar(forMedia bool, taskbarHwnd uintptr, vertical bool) horizSpan {
	if taskbarHwnd == 0 {
		return horizSpan{}
	}
	spanOf := func(x, y, w, h int32) horizSpan {
		if vertical {
			if h <= 0 {
				return horizSpan{}
			}
			return horizSpan{Left: y, Right: y + h}
		}
		if w <= 0 {
			return horizSpan{}
		}
		return horizSpan{Left: x, Right: x + w}
	}
	if forMedia {
		w := activeWidget
		if w == nil || !w.enabled || w.hiddenFS {
			return horizSpan{}
		}
		if w.taskbarHwnd == taskbarHwnd && isWinVisible(w.hwnd) {
			return spanOf(w.curX, w.curY, w.curW, w.curH)
		}
		for _, p := range w.peers {
			if p.taskbarHwnd == taskbarHwnd && isWinVisible(p.hwnd) {
				return spanOf(p.curX, p.curY, p.curW, p.curH)
			}
		}
		return horizSpan{}
	}

	mw := activeMediaWidget
	if mw == nil || !mw.enabled || mw.hiddenFS {
		return horizSpan{}
	}
	if mw.taskbarHwnd == taskbarHwnd && isWinVisible(mw.hwnd) {
		return spanOf(mw.curX, mw.curY, mw.curW, mw.curH)
	}
	for _, p := range mw.peers {
		if p.taskbarHwnd == taskbarHwnd && isWinVisible(p.hwnd) {
			return spanOf(p.curX, p.curY, p.curW, p.curH)
		}
	}
	return horizSpan{}
}

// widgetAnchorPoint computes the edge-facing anchor point on a taskbar widget window
// from which flyouts and tooltips should open into the desktop work area.
func widgetAnchorPoint(winX, winY, winW, winH int32, edge taskbarEdge) (int32, int32) {
	switch edge {
	case taskbarEdgeTop:
		return winX + winW/2, winY + winH
	case taskbarEdgeLeft:
		return winX + winW, winY + winH/2
	case taskbarEdgeRight:
		return winX, winY + winH/2
	default: // taskbarEdgeBottom
		return winX + winW/2, winY
	}
}

// inferAnchorEdge infers which monitor edge an anchor point belongs to relative to the work area wa.
func inferAnchorEdge(wa rect, anchorX, anchorY int32) taskbarEdge {
	if anchorX <= wa.Left+4 {
		return taskbarEdgeLeft
	}
	if anchorX >= wa.Right-4 {
		return taskbarEdgeRight
	}
	if anchorY <= wa.Top+4 {
		return taskbarEdgeTop
	}
	return taskbarEdgeBottom
}

// computeAnchoredPopupPos computes a cleanly clamped top-left (x, y) inside work area wa
// for a popup (flyout or tooltip) of size (w, h) anchored to (anchorX, anchorY) on `edge`.
func computeAnchoredPopupPos(wa rect, w, h, anchorX, anchorY int32, edge taskbarEdge, gap, margin int32) (x, y int32) {
	switch edge {
	case taskbarEdgeTop:
		x = anchorX - w/2
		y = anchorY + gap
	case taskbarEdgeLeft:
		x = anchorX + gap
		y = anchorY - h/2
	case taskbarEdgeRight:
		x = anchorX - w - gap
		y = anchorY - h/2
	default: // taskbarEdgeBottom
		x = anchorX - w/2
		y = anchorY - h - gap
	}
	if x+w > wa.Right-margin {
		x = wa.Right - margin - w
	}
	if x < wa.Left+margin {
		x = wa.Left + margin
	}
	if y+h > wa.Bottom-margin {
		y = wa.Bottom - margin - h
	}
	if y < wa.Top+margin {
		y = wa.Top + margin
	}
	return x, y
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
