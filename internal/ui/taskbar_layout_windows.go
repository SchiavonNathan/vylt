//go:build windows

package ui

import (
	"math"
	"syscall"
	"unsafe"

	"vylt/internal/config"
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
// a widget of a given primary-axis extent, excluding the Windows System Tray / clock,
// real Windows taskbar icon groups (Start, Search, Widgets, app buttons), and monitor bounds.
type taskbarSafeBounds struct {
	MinX          int32
	MaxX          int32
	UsableRight   int32 // Usable end coordinate along the primary axis (rightEdge for horiz, bottomEdge for vert)
	TrayLeft      int32 // TrayNotifyWnd / ClockButton start along the primary axis (Left for horiz, Top for vert)
	CenterSpan    horizSpan
	OccupiedSpans []horizSpan // Hard exclusion spans (Windows taskbar icons, Start, Search, Widgets)
	LiveUIA       bool        // True when OccupiedSpans came from live UI Automation probing
	Centered      bool
	Vertical      bool
	Edge          taskbarEdge
}

// usableEnd returns the exclusive end coordinate along the taskbar's primary axis.
func (b taskbarSafeBounds) usableEnd(extent int32) int32 {
	if b.UsableRight > b.MinX {
		return b.UsableRight
	}
	return b.MaxX + extent
}

// allObstacles combines Windows taskbar occupied spans (higher priority) with sibling Vylt widget spans.
func (b taskbarSafeBounds) allObstacles(siblings []horizSpan) []horizSpan {
	if len(b.OccupiedSpans) == 0 {
		return siblings
	}
	if len(siblings) == 0 {
		return b.OccupiedSpans
	}
	out := make([]horizSpan, 0, len(b.OccupiedSpans)+len(siblings))
	out = append(out, b.OccupiedSpans...)
	out = append(out, siblings...)
	return out
}

// isTaskbarCentered reads HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced\TaskbarAl.
// On Windows 11, 1 (default) = centered icons, 0 = left-aligned icons.
func isTaskbarCentered() bool {
	return readRegistryDWORD(explorerAdvancedKey, "TaskbarAl", 1) != 0
}

// probeTaskbarSafeBounds queries the Windows taskbar child windows (TrayNotifyWnd, ClockButton)
// and live UI Automation icon bounds to compute safe placement bounds along the taskbar's primary axis
// for a widget of primary-axis extent `extent` (width when horizontal, height when vertical) at DPI `scale`.
func probeTaskbarSafeBounds(target taskbarTarget, extent int32, scale float32) taskbarSafeBounds {
	return probeTaskbarSafeBoundsEx(target, extent, scale, false)
}

func probeTaskbarSafeBoundsEx(target taskbarTarget, extent int32, scale float32, fastTTL bool) taskbarSafeBounds {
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

		occ, live := probeTaskbarOccupiedSpans(target, trayTop, scale, fastTTL)

		return taskbarSafeBounds{
			MinX:          minY,
			MaxX:          maxY,
			UsableRight:   bottomEdge,
			TrayLeft:      trayTop,
			OccupiedSpans: occ,
			LiveUIA:       live,
			Vertical:      true,
			Edge:          edge,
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

	occ, live := probeTaskbarOccupiedSpans(target, trayLeft, scale, fastTTL)
	if !live || len(occ) == 0 {
		// Fallback when UIA is unavailable or hasn't populated yet: still protect the centered icon zone
		if centered && centerSpan.valid() {
			occ = []horizSpan{centerSpan}
		}
	}

	return taskbarSafeBounds{
		MinX:          minX,
		MaxX:          maxX,
		UsableRight:   rightEdge,
		TrayLeft:      trayLeft,
		CenterSpan:    centerSpan,
		OccupiedSpans: occ,
		LiveUIA:       live,
		Centered:      centered,
		Vertical:      false,
		Edge:          edge,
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

// resolveNonOverlappingMulti adjusts candidate x so it stays in [minX, maxX]
// without overlapping any obstacle span in `obstacles` (maintaining `gap` pixels).
// When the taskbar is too crowded for a zero-overlap slot, it evaluates all candidates
// and picks the placement with the smallest total overlap across all obstacles.
func resolveNonOverlappingMulti(x, width, minX, maxX int32, obstacles []horizSpan, gap int32) int32 {
	if maxX < minX {
		maxX = minX
	}
	if x < minX {
		x = minX
	}
	if x > maxX {
		x = maxX
	}
	if len(obstacles) == 0 || width <= 0 {
		return x
	}
	overlapWith := func(pos int32, s horizSpan) int32 {
		if !s.valid() {
			return 0
		}
		a := pos
		b := pos + width
		sL := s.Left - gap
		sR := s.Right + gap
		lo := a
		if sL > lo {
			lo = sL
		}
		hi := b
		if sR < hi {
			hi = sR
		}
		if hi > lo {
			return hi - lo
		}
		return 0
	}
	overlapsAny := func(pos int32) bool {
		for _, s := range obstacles {
			if overlapWith(pos, s) > 0 {
				return true
			}
		}
		return false
	}
	if !overlapsAny(x) {
		return x
	}

	// Generate candidate positions immediately left/right of every obstacle plus bounds
	cands := make([]int32, 0, len(obstacles)*2+2)
	for _, s := range obstacles {
		if !s.valid() {
			continue
		}
		cands = append(cands, s.Left-gap-width, s.Right+gap)
	}
	cands = append(cands, minX, maxX)

	bestPos := x
	bestDist := int32(1 << 30)
	found := false
	for _, c := range cands {
		if c < minX || c > maxX {
			continue
		}
		if overlapsAny(c) {
			continue
		}
		d := c - x
		if d < 0 {
			d = -d
		}
		if d < bestDist {
			bestDist = d
			bestPos = c
			found = true
		}
	}
	if found {
		return bestPos
	}

	// Crowded taskbar fallback: evaluate all clamped candidates and minimize total overlap
	// (weighting earlier spans—Windows icons—more heavily so Vylt prefers staying off OS icons).
	bestPenalty := int64(1 << 60)
	bestFallbackDist := int32(1 << 30)
	bestFallback := x
	evalCand := func(c int32) {
		if c < minX {
			c = minX
		}
		if c > maxX {
			c = maxX
		}
		var pen int64
		for i, s := range obstacles {
			ov := int64(overlapWith(c, s))
			if ov > 0 {
				weight := int64(1)
				if i == 0 {
					weight = 3
				}
				pen += ov * weight
			}
		}
		d := c - x
		if d < 0 {
			d = -d
		}
		if pen < bestPenalty || (pen == bestPenalty && d < bestFallbackDist) {
			bestPenalty = pen
			bestFallbackDist = d
			bestFallback = c
		}
	}
	evalCand(x)
	for _, c := range cands {
		evalCand(c)
	}
	return bestFallback
}

// hasCleanSlotInRange reports whether a widget of primary-axis extent `width` has at least one
// collision-free placement inside [minX, maxX] avoiding all obstacle spans in `obstacles`.
func hasCleanSlotInRange(width, minX, maxX int32, obstacles []horizSpan, gap int32) bool {
	if width <= 0 || maxX < minX {
		return false
	}
	if len(obstacles) == 0 {
		return true
	}
	overlapsAny := func(pos int32) bool {
		if pos < minX || pos > maxX {
			return true
		}
		for _, s := range obstacles {
			if !s.valid() {
				continue
			}
			if !(pos+width+gap <= s.Left || pos >= s.Right+gap) {
				return true
			}
		}
		return false
	}
	if !overlapsAny(minX) || !overlapsAny(maxX) {
		return true
	}
	for _, s := range obstacles {
		if !s.valid() {
			continue
		}
		if !overlapsAny(s.Left - gap - width) {
			return true
		}
		if !overlapsAny(s.Right + gap) {
			return true
		}
	}
	return false
}

// hasCleanTaskbarSlot reports whether a widget of primary-axis extent `width` has at least one
// collision-free placement inside [bounds.MinX, bounds.MaxX] avoiding Windows icons and sibling widgets.
func hasCleanTaskbarSlot(width int32, bounds taskbarSafeBounds, siblings []horizSpan, gap int32) bool {
	return hasCleanSlotInRange(width, bounds.MinX, bounds.MaxX, bounds.allObstacles(siblings), gap)
}

// computeOSFreeZones subtracts Windows taskbar occupied spans (with `gap` clearance on each side)
// from [minX, usableRight) and returns the resulting disjoint usable zones along the primary axis.
func computeOSFreeZones(minX, usableRight int32, occupied []horizSpan, gap int32) []horizSpan {
	if usableRight <= minX {
		return nil
	}
	if len(occupied) == 0 {
		return []horizSpan{{Left: minX, Right: usableRight}}
	}
	merged := mergeTaskbarSpans(occupied, 0)
	if len(merged) == 0 {
		return []horizSpan{{Left: minX, Right: usableRight}}
	}
	zones := make([]horizSpan, 0, len(merged)+1)
	cur := minX
	for _, s := range merged {
		segRight := s.Left - gap
		if segRight > usableRight {
			segRight = usableRight
		}
		if segRight > cur {
			zones = append(zones, horizSpan{Left: cur, Right: segRight})
		}
		nextCur := s.Right + gap
		if nextCur > cur {
			cur = nextCur
		}
		if cur >= usableRight {
			break
		}
	}
	if cur < usableRight {
		zones = append(zones, horizSpan{Left: cur, Right: usableRight})
	}
	return zones
}

// selectPreferredOSZone chooses the OS free zone closest to refPoint, skipping narrow slivers
// smaller than minExtent whenever at least one zone can fit minExtent.
func selectPreferredOSZone(zones []horizSpan, refPoint, minExtent int32) (horizSpan, bool) {
	if len(zones) == 0 {
		return horizSpan{}, false
	}
	distToZone := func(z horizSpan) int32 {
		if refPoint < z.Left {
			return z.Left - refPoint
		}
		if refPoint > z.Right {
			return refPoint - z.Right
		}
		return 0
	}
	bestIdx := -1
	bestDist := int32(1 << 30)
	for i, z := range zones {
		if minExtent > 0 && z.Right-z.Left < minExtent {
			continue
		}
		d := distToZone(z)
		if d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}
	if bestIdx >= 0 {
		return zones[bestIdx], true
	}
	for i, z := range zones {
		d := distToZone(z)
		if d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}
	if bestIdx >= 0 {
		return zones[bestIdx], true
	}
	return horizSpan{}, false
}

// resolveZoneReferencePoint computes the anchor reference point along the primary axis used to
// determine which Windows taskbar free zone (e.g. left vs right of centered icons) a widget belongs to.
func resolveZoneReferencePoint(preset string, anchor config.WidgetAnchor, hasAnchor bool, savedPos int, hasSaved bool, defaultPos, extent int32, bounds taskbarSafeBounds, scale float32) int32 {
	if scale <= 0 {
		scale = 1.0
	}
	usableEnd := bounds.usableEnd(extent)
	switch preset {
	case "left":
		return bounds.MinX
	case "right":
		return usableEnd
	}
	if hasAnchor {
		off := int32(math.Round(float64(anchor.OffsetLog) * float64(scale)))
		if anchor.Side == "right" {
			return usableEnd - off
		}
		return bounds.MinX + off
	}
	if hasSaved && savedPos >= 0 {
		return int32(savedPos) + extent/2
	}
	return defaultPos + extent/2
}

// resolveTaskbarAxisPlacement computes a deterministic primary-axis coordinate, extent, and
// autoCompact flag for a widget against Windows icons and strictly higher-priority sibling spans.
// It prefers keeping the widget in its own OS taskbar zone (auto-compacting in place when tight)
// rather than flinging it across centered Windows taskbar icons to the opposite side.
func resolveTaskbarAxisPlacement(
	fullExt int32,
	compactExt int32,
	canAutoCompact bool,
	boundsFull taskbarSafeBounds,
	boundsCompact taskbarSafeBounds,
	defaultPosFull int32,
	defaultPosCompact int32,
	posPreset string,
	savedPos int,
	hasSaved bool,
	anchor config.WidgetAnchor,
	hasAnchor bool,
	higherSibs []horizSpan,
	scale float32,
) (pos, extent int32, autoComp bool) {
	if scale <= 0 {
		scale = 1.0
	}
	gap := int32(10 * scale)
	usableEnd := boundsFull.usableEnd(fullExt)
	osZones := computeOSFreeZones(boundsFull.MinX, usableEnd, boundsFull.OccupiedSpans, gap)

	minExt := fullExt
	if canAutoCompact && compactExt > 0 && compactExt < minExt {
		minExt = compactExt
	}
	refPt := resolveZoneReferencePoint(posPreset, anchor, hasAnchor, savedPos, hasSaved, defaultPosFull, fullExt, boundsFull, scale)
	prefZone, hasPrefZone := selectPreferredOSZone(osZones, refPt, minExt)

	// Step 1: Full size inside preferred OS zone (keeps widget on its own side of Windows icons)
	if hasPrefZone && hasCleanSlotInRange(fullExt, prefZone.Left, prefZone.Right-fullExt, higherSibs, gap) {
		zMax := prefZone.Right - fullExt
		desired := resolveAnchoredPos(posPreset, anchor, hasAnchor, savedPos, hasSaved, defaultPosFull, boundsFull, scale)
		pos = resolveNonOverlappingMulti(desired, fullExt, prefZone.Left, zMax, higherSibs, gap)
		return pos, fullExt, false
	}

	// Step 2: Auto-compact in place inside preferred OS zone before ever crossing Windows icons
	if hasPrefZone && canAutoCompact && compactExt > 0 && hasCleanSlotInRange(compactExt, prefZone.Left, prefZone.Right-compactExt, higherSibs, gap) {
		zMax := prefZone.Right - compactExt
		desired := resolveAnchoredPos(posPreset, anchor, hasAnchor, savedPos, hasSaved, defaultPosCompact, boundsCompact, scale)
		pos = resolveNonOverlappingMulti(desired, compactExt, prefZone.Left, zMax, higherSibs, gap)
		return pos, compactExt, true
	}

	// Step 3: Preferred zone cannot hold even compact mode; fall back across full taskbar
	fullObs := boundsFull.allObstacles(higherSibs)
	if hasCleanTaskbarSlot(fullExt, boundsFull, higherSibs, gap) {
		desired := resolveAnchoredPos(posPreset, anchor, hasAnchor, savedPos, hasSaved, defaultPosFull, boundsFull, scale)
		pos = resolveNonOverlappingMulti(desired, fullExt, boundsFull.MinX, boundsFull.MaxX, fullObs, gap)
		return pos, fullExt, false
	}
	if canAutoCompact && compactExt > 0 && hasCleanTaskbarSlot(compactExt, boundsCompact, higherSibs, gap) {
		compObs := boundsCompact.allObstacles(higherSibs)
		desired := resolveAnchoredPos(posPreset, anchor, hasAnchor, savedPos, hasSaved, defaultPosCompact, boundsCompact, scale)
		pos = resolveNonOverlappingMulti(desired, compactExt, boundsCompact.MinX, boundsCompact.MaxX, compObs, gap)
		return pos, compactExt, true
	}

	// Step 4: Extremely crowded taskbar fallback — prefer compact to minimize overlap
	if canAutoCompact && compactExt > 0 && compactExt < fullExt && len(fullObs) > 0 {
		compObs := boundsCompact.allObstacles(higherSibs)
		desired := resolveAnchoredPos(posPreset, anchor, hasAnchor, savedPos, hasSaved, defaultPosCompact, boundsCompact, scale)
		pos = resolveNonOverlappingMulti(desired, compactExt, boundsCompact.MinX, boundsCompact.MaxX, compObs, gap)
		return pos, compactExt, true
	}
	desired := resolveAnchoredPos(posPreset, anchor, hasAnchor, savedPos, hasSaved, defaultPosFull, boundsFull, scale)
	pos = resolveNonOverlappingMulti(desired, fullExt, boundsFull.MinX, boundsFull.MaxX, fullObs, gap)
	return pos, fullExt, false
}

// snapTaskbarDragMulti applies smooth magnetic snapping and HARD anti-collision against BOTH
// Windows taskbar icon groups (bounds.OccupiedSpans) AND all sibling Vylt widgets.
// Widgets can never be dragged or dropped on top of Windows taskbar icons.
func snapTaskbarDragMulti(rawX, width int32, bounds taskbarSafeBounds, siblings []horizSpan, scale float32) int32 {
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

	obstacles := bounds.allObstacles(siblings)
	anchors := make([]int32, 0, 4+len(obstacles)*2)
	anchors = append(anchors, bounds.MinX, bounds.MaxX)
	for _, obs := range obstacles {
		if !obs.valid() {
			continue
		}
		if aL := obs.Left - gap - width; aL >= bounds.MinX && aL <= bounds.MaxX {
			anchors = append(anchors, aL)
		}
		if aR := obs.Right + gap; aR >= bounds.MinX && aR <= bounds.MaxX {
			anchors = append(anchors, aR)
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
	return resolveNonOverlappingMulti(snapped, width, bounds.MinX, bounds.MaxX, obstacles, gap)
}

// encodeWidgetAnchor converts a settled pixel coordinate into a DPI/resolution-resilient
// WidgetAnchor relative to the nearer usable taskbar edge ("left" or "right").
func encodeWidgetAnchor(pos int32, bounds taskbarSafeBounds, scale float32) config.WidgetAnchor {
	if scale <= 0 {
		scale = 1.0
	}
	distLeft := pos - bounds.MinX
	if distLeft < 0 {
		distLeft = 0
	}
	distRight := bounds.MaxX - pos
	if distRight < 0 {
		distRight = 0
	}
	if distRight <= distLeft {
		return config.WidgetAnchor{
			Side:      "right",
			OffsetLog: int(math.Round(float64(distRight) / float64(scale))),
		}
	}
	return config.WidgetAnchor{
		Side:      "left",
		OffsetLog: int(math.Round(float64(distLeft) / float64(scale))),
	}
}

// resolveAnchoredPos computes the desired widget primary-axis position from preset, relative anchor,
// legacy saved pixel position, or default auto position, clamped cleanly inside [bounds.MinX, bounds.MaxX].
func resolveAnchoredPos(preset string, anchor config.WidgetAnchor, hasAnchor bool, savedPos int, hasSaved bool, defaultPos int32, bounds taskbarSafeBounds, scale float32) int32 {
	if scale <= 0 {
		scale = 1.0
	}
	var pos int32
	switch preset {
	case "left":
		pos = bounds.MinX
	case "right":
		pos = bounds.MaxX
	default:
		if hasAnchor {
			off := int32(math.Round(float64(anchor.OffsetLog) * float64(scale)))
			if anchor.Side == "right" {
				pos = bounds.MaxX - off
			} else {
				pos = bounds.MinX + off
			}
		} else if hasSaved && savedPos >= 0 {
			pos = int32(savedPos)
		} else {
			pos = defaultPos
		}
	}
	if pos < bounds.MinX {
		pos = bounds.MinX
	}
	if pos > bounds.MaxX {
		pos = bounds.MaxX
	}
	return pos
}

// widgetLayoutPriority defines the strict acyclic layout priority order across taskbar widgets
// (Battery -> Hardware -> Media -> Study -> GitHub). Each widget only treats Windows icons and
// strictly higher-priority siblings as obstacles during automatic layout, preventing widgets from
// swapping order or ping-ponging across the taskbar when a higher-priority widget resizes.
func widgetLayoutPriority(key string) int {
	switch key {
	case "battery":
		return 0
	case "hardware":
		return 1
	case "media":
		return 2
	case "study":
		return 3
	case "github":
		return 4
	default:
		return 100
	}
}

var coordinatingWidgets bool

// coordinateTaskbarWidgets runs a deterministic layout pass across all active taskbar widgets
// (Battery -> Hardware -> Media -> Study -> GitHub) whenever a widget moves, resizes, toggles, or changes preset.
func coordinateTaskbarWidgets(exclude string) {
	if coordinatingWidgets {
		return
	}
	coordinatingWidgets = true
	defer func() { coordinatingWidgets = false }()

	if exclude != "battery" && activeWidget != nil && activeWidget.enabled && !activeWidget.anyDragging() {
		activeWidget.sync(false)
	}
	if exclude != "hardware" && activeHwWidget != nil && activeHwWidget.enabled && !activeHwWidget.anyDragging() {
		activeHwWidget.sync(false)
	}
	if exclude != "media" && activeMediaWidget != nil && activeMediaWidget.enabled && !activeMediaWidget.anyDragging() {
		activeMediaWidget.sync(false)
	}
	if exclude != "study" && activeStudyWidget != nil && activeStudyWidget.enabled && !activeStudyWidget.anyDragging() {
		activeStudyWidget.sync(false)
	}
	if exclude != "github" && activeGitHubWidget != nil && activeGitHubWidget.enabled && !activeGitHubWidget.anyDragging() {
		activeGitHubWidget.sync(false)
	}
}

// coordinateLowerPriorityWidgets updates only active taskbar widgets strictly lower in layout
// priority than sourceKey so resize/visibility changes cascade immediately in a single DAG pass.
func coordinateLowerPriorityWidgets(sourceKey string) {
	if coordinatingWidgets {
		return
	}
	srcRank := widgetLayoutPriority(sourceKey)
	if srcRank >= widgetLayoutPriority("github") {
		return
	}
	coordinatingWidgets = true
	defer func() { coordinatingWidgets = false }()

	if srcRank < widgetLayoutPriority("battery") && activeWidget != nil && activeWidget.enabled && !activeWidget.anyDragging() {
		activeWidget.sync(false)
	}
	if srcRank < widgetLayoutPriority("hardware") && activeHwWidget != nil && activeHwWidget.enabled && !activeHwWidget.anyDragging() {
		activeHwWidget.sync(false)
	}
	if srcRank < widgetLayoutPriority("media") && activeMediaWidget != nil && activeMediaWidget.enabled && !activeMediaWidget.anyDragging() {
		activeMediaWidget.sync(false)
	}
	if srcRank < widgetLayoutPriority("study") && activeStudyWidget != nil && activeStudyWidget.enabled && !activeStudyWidget.anyDragging() {
		activeStudyWidget.sync(false)
	}
	if srcRank < widgetLayoutPriority("github") && activeGitHubWidget != nil && activeGitHubWidget.enabled && !activeGitHubWidget.anyDragging() {
		activeGitHubWidget.sync(false)
	}
}

// siblingSpansForTaskbar returns the primary-axis spans of all OTHER active Vylt taskbar widgets
// on the given taskbar HWND. Used during interactive dragging for magnetic snap and anti-collision.
func siblingSpansForTaskbar(exclude string, taskbarHwnd uintptr, vertical bool) []horizSpan {
	return collectSiblingSpansForTaskbar(exclude, taskbarHwnd, vertical, false)
}

// higherPrioritySiblingSpansForTaskbar returns the primary-axis spans of active Vylt taskbar widgets
// with strictly higher layout priority than `forWidget` on the given taskbar HWND.
func higherPrioritySiblingSpansForTaskbar(forWidget string, taskbarHwnd uintptr, vertical bool) []horizSpan {
	return collectSiblingSpansForTaskbar(forWidget, taskbarHwnd, vertical, true)
}

func collectSiblingSpansForTaskbar(widgetKey string, taskbarHwnd uintptr, vertical bool, onlyHigherPriority bool) []horizSpan {
	if taskbarHwnd == 0 {
		return nil
	}
	myRank := widgetLayoutPriority(widgetKey)
	include := func(otherKey string) bool {
		if otherKey == widgetKey {
			return false
		}
		if onlyHigherPriority {
			return widgetLayoutPriority(otherKey) < myRank
		}
		return true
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
	var out []horizSpan
	if include("battery") {
		if w := activeWidget; w != nil && w.enabled {
			if !w.hiddenFS && w.taskbarHwnd == taskbarHwnd && isWinVisible(w.hwnd) {
				if sp := spanOf(w.curX, w.curY, w.curW, w.curH); sp.valid() {
					out = append(out, sp)
				}
			}
			for _, p := range w.peers {
				if !p.hiddenFS && p.taskbarHwnd == taskbarHwnd && isWinVisible(p.hwnd) {
					if sp := spanOf(p.curX, p.curY, p.curW, p.curH); sp.valid() {
						out = append(out, sp)
					}
				}
			}
		}
	}
	if include("media") {
		if mw := activeMediaWidget; mw != nil && mw.enabled {
			if !mw.hiddenFS && mw.taskbarHwnd == taskbarHwnd && isWinVisible(mw.hwnd) {
				if sp := spanOf(mw.curX, mw.curY, mw.curW, mw.curH); sp.valid() {
					out = append(out, sp)
				}
			}
			for _, p := range mw.peers {
				if !p.hiddenFS && p.taskbarHwnd == taskbarHwnd && isWinVisible(p.hwnd) {
					if sp := spanOf(p.curX, p.curY, p.curW, p.curH); sp.valid() {
						out = append(out, sp)
					}
				}
			}
		}
	}
	if include("hardware") {
		if hw := activeHwWidget; hw != nil && hw.enabled {
			if !hw.hiddenFS && hw.taskbarHwnd == taskbarHwnd && isWinVisible(hw.hwnd) {
				if sp := spanOf(hw.curX, hw.curY, hw.curW, hw.curH); sp.valid() {
					out = append(out, sp)
				}
			}
			for _, p := range hw.peers {
				if !p.hiddenFS && p.taskbarHwnd == taskbarHwnd && isWinVisible(p.hwnd) {
					if sp := spanOf(p.curX, p.curY, p.curW, p.curH); sp.valid() {
						out = append(out, sp)
					}
				}
			}
		}
	}
	if include("study") {
		if sw := activeStudyWidget; sw != nil && sw.enabled {
			if !sw.hiddenFS && sw.taskbarHwnd == taskbarHwnd && isWinVisible(sw.hwnd) {
				if sp := spanOf(sw.curX, sw.curY, sw.curW, sw.curH); sp.valid() {
					out = append(out, sp)
				}
			}
			for _, p := range sw.peers {
				if !p.hiddenFS && p.taskbarHwnd == taskbarHwnd && isWinVisible(p.hwnd) {
					if sp := spanOf(p.curX, p.curY, p.curW, p.curH); sp.valid() {
						out = append(out, sp)
					}
				}
			}
		}
	}
	if include("github") {
		if gw := activeGitHubWidget; gw != nil && gw.enabled {
			if !gw.hiddenFS && gw.taskbarHwnd == taskbarHwnd && isWinVisible(gw.hwnd) {
				if sp := spanOf(gw.curX, gw.curY, gw.curW, gw.curH); sp.valid() {
					out = append(out, sp)
				}
			}
			for _, p := range gw.peers {
				if !p.hiddenFS && p.taskbarHwnd == taskbarHwnd && isWinVisible(p.hwnd) {
					if sp := spanOf(p.curX, p.curY, p.curW, p.curH); sp.valid() {
						out = append(out, sp)
					}
				}
			}
		}
	}
	return out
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
		if w == nil || !w.enabled {
			return horizSpan{}
		}
		if !w.hiddenFS && w.taskbarHwnd == taskbarHwnd && isWinVisible(w.hwnd) {
			return spanOf(w.curX, w.curY, w.curW, w.curH)
		}
		for _, p := range w.peers {
			if !p.hiddenFS && p.taskbarHwnd == taskbarHwnd && isWinVisible(p.hwnd) {
				return spanOf(p.curX, p.curY, p.curW, p.curH)
			}
		}
		return horizSpan{}
	}

	mw := activeMediaWidget
	if mw != nil && mw.enabled {
		if !mw.hiddenFS && mw.taskbarHwnd == taskbarHwnd && isWinVisible(mw.hwnd) {
			return spanOf(mw.curX, mw.curY, mw.curW, mw.curH)
		}
		for _, p := range mw.peers {
			if !p.hiddenFS && p.taskbarHwnd == taskbarHwnd && isWinVisible(p.hwnd) {
				return spanOf(p.curX, p.curY, p.curW, p.curH)
			}
		}
	}
	if sw := activeStudyWidget; sw != nil && sw.enabled {
		if !sw.hiddenFS && sw.taskbarHwnd == taskbarHwnd && isWinVisible(sw.hwnd) {
			return spanOf(sw.curX, sw.curY, sw.curW, sw.curH)
		}
		for _, p := range sw.peers {
			if !p.hiddenFS && p.taskbarHwnd == taskbarHwnd && isWinVisible(p.hwnd) {
				return spanOf(p.curX, p.curY, p.curW, p.curH)
			}
		}
	}
	if gw := activeGitHubWidget; gw != nil && gw.enabled {
		if !gw.hiddenFS && gw.taskbarHwnd == taskbarHwnd && isWinVisible(gw.hwnd) {
			return spanOf(gw.curX, gw.curY, gw.curW, gw.curH)
		}
		for _, p := range gw.peers {
			if !p.hiddenFS && p.taskbarHwnd == taskbarHwnd && isWinVisible(p.hwnd) {
				return spanOf(p.curX, p.curY, p.curW, p.curH)
			}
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
