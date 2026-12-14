//go:build windows

package ui

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/autostart"
	"vylt/internal/battery"
	"vylt/internal/i18n"
	"vylt/internal/updater"
)

var (
	procGetWindowLongPtrW          = modUser32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW          = modUser32.NewProc("SetWindowLongPtrW")
	procSetLayeredWindowAttributes = modUser32.NewProc("SetLayeredWindowAttributes")
	procOpenClipboard              = modUser32.NewProc("OpenClipboard")
	procCloseClipboard             = modUser32.NewProc("CloseClipboard")
	procEmptyClipboard             = modUser32.NewProc("EmptyClipboard")
	procSetClipboardData           = modUser32.NewProc("SetClipboardData")
	procGetClipboardData           = modUser32.NewProc("GetClipboardData")
	procGetKeyState                = modUser32.NewProc("GetKeyState")
	procGlobalAlloc                = modKernel.NewProc("GlobalAlloc")
	procGlobalFree                 = modKernel.NewProc("GlobalFree")
	procGlobalLock                 = modKernel.NewProc("GlobalLock")
	procGlobalUnlock               = modKernel.NewProc("GlobalUnlock")
)

const (
	gwlExStyleIdx = ^uintptr(19) // -20 = GWL_EXSTYLE
	lwaAlpha      = 0x00000002
	cfUnicodeText = 13

	mfGrayed = 0x00000001

	wmChar   = 0x0102
	vkBack   = 0x08
	vkShift  = 0x10
	vkEnd    = 0x23
	vkHome   = 0x24
	vkDelete = 0x2E

	timerFlyoutAnim  = 20
	timerCaret       = 21
	timerShimmer     = 22
	timerConfirmQuit = 23
	timerBanner      = 24

	flyoutAnimDuration = 120 * time.Millisecond
)

// resolveDeviceBrand resolves a device's monochrome brand emblem honoring any manual CustomBrands override.
func (f *Flyout) resolveDeviceBrand(dev battery.DeviceBattery) battery.BrandInfo {
	ov := ""
	if f.cfg != nil {
		ov = f.cfg.CustomBrand(dev.ID)
	}
	return battery.ResolveBrand(dev, ov)
}

// startOpenAnimation performs a subtle Windows 11-style vertical slide + fade (~120ms, ease-out cubic)
// and strips WS_EX_LAYERED on completion so ClearType subpixel rendering stays crisp at rest.
func (f *Flyout) startOpenAnimation(targetX, targetY int32) {
	if activeWidget != nil {
		activeWidget.HideTooltip()
	}
	f.stopOpenAnimation()

	slidePx := int32(14 * f.scale)
	if slidePx < 10 {
		slidePx = 10
	}
	f.animActive = true
	f.animStart = time.Now()
	f.animTargetX = targetX
	f.animTargetY = targetY
	f.animSlidePx = slidePx

	exStyle, _, _ := procGetWindowLongPtrW.Call(f.hwnd, gwlExStyleIdx)
	if exStyle&wsExLayered == 0 {
		procSetWindowLongPtrW.Call(f.hwnd, gwlExStyleIdx, exStyle|wsExLayered)
	}
	procSetLayeredWindowAttributes.Call(f.hwnd, 0, 0, lwaAlpha)
	procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(targetX), uintptr(targetY+slidePx), 0, 0, swpNoSize|swpNoActivate)

	procShowWindow.Call(f.hwnd, swShow)
	procSetForegroundWindow.Call(f.hwnd)
	procInvalidateRect.Call(f.hwnd, 0, 0)
	procUpdateWindow.Call(f.hwnd)

	procSetTimer.Call(f.hwnd, timerFlyoutAnim, 15, 0)
}

func (f *Flyout) stepOpenAnimation() {
	if !f.animActive {
		procKillTimer.Call(f.hwnd, timerFlyoutAnim)
		return
	}
	elapsed := time.Since(f.animStart)
	p := float64(elapsed) / float64(flyoutAnimDuration)
	if p >= 1.0 {
		f.finishOpenAnimation()
		return
	}
	if p < 0 {
		p = 0
	}
	inv := 1.0 - p
	ease := 1.0 - inv*inv*inv
	alpha := uint8(ease * 255.0)
	if alpha < 12 {
		alpha = 12
	}
	curY := f.animTargetY + int32(float64(f.animSlidePx)*(1.0-ease))
	procSetLayeredWindowAttributes.Call(f.hwnd, 0, uintptr(alpha), lwaAlpha)
	procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(f.animTargetX), uintptr(curY), 0, 0, swpNoSize|swpNoActivate)
}

func (f *Flyout) finishOpenAnimation() {
	f.animActive = false
	procKillTimer.Call(f.hwnd, timerFlyoutAnim)
	procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(f.animTargetX), uintptr(f.animTargetY), 0, 0, swpNoSize|swpNoActivate)
	procSetLayeredWindowAttributes.Call(f.hwnd, 0, 255, lwaAlpha)
	exStyle, _, _ := procGetWindowLongPtrW.Call(f.hwnd, gwlExStyleIdx)
	if exStyle&wsExLayered != 0 {
		procSetWindowLongPtrW.Call(f.hwnd, gwlExStyleIdx, exStyle&^wsExLayered)
	}
	procInvalidateRect.Call(f.hwnd, 0, 0)
}

func (f *Flyout) stopOpenAnimation() {
	if f.animActive {
		f.animActive = false
		procKillTimer.Call(f.hwnd, timerFlyoutAnim)
		exStyle, _, _ := procGetWindowLongPtrW.Call(f.hwnd, gwlExStyleIdx)
		if exStyle&wsExLayered != 0 {
			procSetWindowLongPtrW.Call(f.hwnd, gwlExStyleIdx, exStyle&^wsExLayered)
		}
	}
}

// ShowDeviceOnMonitor opens the flyout straight to a specific device's Details screen
// (or closes the flyout if already open on that same device).
func (f *Flyout) ShowDeviceOnMonitor(hMon uintptr, deviceID string) {
	f.showDevice(false, 0, 0, hMon, deviceID)
}

// ShowDeviceAt opens the flyout straight to a specific device's Details screen,
// anchored directly above (anchorX, anchorY) on hMon.
func (f *Flyout) ShowDeviceAt(anchorX, anchorY int32, hMon uintptr, deviceID string) {
	f.showDevice(true, anchorX, anchorY, hMon, deviceID)
}

func (f *Flyout) showDevice(hasAnchor bool, anchorX, anchorY int32, hMon uintptr, deviceID string) {
	if deviceID == "" {
		if hasAnchor {
			f.ToggleAt(anchorX, anchorY, hMon)
		} else {
			f.ToggleOnMonitor(hMon)
		}
		return
	}
	if f.IsVisible() {
		if !f.settingsMode && f.expandedID == deviceID {
			f.Hide()
			return
		}
		f.cancelInlineRename()
		f.hasAnchor = hasAnchor
		f.anchorX = anchorX
		f.anchorY = anchorY
		f.anchorMonitorH = hMon
		f.settingsMode = false
		f.settingsHiddenView = false
		f.expandedID = deviceID
		f.scrollY = 0
		f.hoverID = ""
		f.repositionAndResize(true)
		procSetForegroundWindow.Call(f.hwnd)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return
	}
	if time.Since(f.lastHideTime) < 220*time.Millisecond {
		return
	}
	f.cancelInlineRename()
	f.hasAnchor = hasAnchor
	f.anchorX = anchorX
	f.anchorY = anchorY
	f.anchorMonitorH = hMon
	f.settingsMode = false
	f.settingsHiddenView = false
	f.expandedID = deviceID
	f.scrollY = 0
	f.focusIdx = -1
	f.hoverID = ""
	tx, ty := f.repositionAndResize(false)
	f.startOpenAnimation(tx, ty)
}

// findDragTarget2D maps cursor (x, y) to the matching or nearest card index in the 2x2 Bento grid.
func (f *Flyout) findDragTarget2D(x, y float32) int {
	if len(f.tileRects) == 0 {
		return f.dragTarget
	}
	// Exact hit first
	for idx, r := range f.tileRects {
		if x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H {
			return idx
		}
	}
	// Nearest tile center fallback when dragging over grid gaps
	bestIdx := f.dragTarget
	bestDist := float32(1e18)
	for idx, r := range f.tileRects {
		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		dx := x - cx
		dy := y - cy
		d2 := dx*dx + dy*dy
		if d2 < bestDist {
			bestDist = d2
			bestIdx = idx
		}
	}
	return bestIdx
}

// === INLINE NORDIC BENTO RENAME EDITOR ===

func (f *Flyout) startInlineRename(dev battery.DeviceBattery) {
	f.renamingID = dev.ID
	f.renameBuf = []rune(dev.Name)
	f.renameCursor = len(f.renameBuf)
	f.renameBlink = true
	if f.hwnd != 0 {
		procSetTimer.Call(f.hwnd, timerCaret, 530, 0)
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *Flyout) cancelInlineRename() {
	if f.renamingID == "" {
		return
	}
	f.renamingID = ""
	f.renameBuf = nil
	f.renameCursor = 0
	if f.hwnd != 0 {
		procKillTimer.Call(f.hwnd, timerCaret)
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *Flyout) commitInlineRename() {
	if f.renamingID == "" {
		return
	}
	id := f.renamingID
	newName := strings.TrimSpace(string(f.renameBuf))
	f.renamingID = ""
	f.renameBuf = nil
	f.renameCursor = 0
	if f.hwnd != 0 {
		procKillTimer.Call(f.hwnd, timerCaret)
	}
	if f.cfg != nil {
		_ = f.cfg.SetCustomName(id, newName)
	}
	if f.mgr != nil {
		f.mgr.TriggerRefresh()
	}
	if f.hwnd != 0 {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *Flyout) handleRenameKeyDown(vk uintptr) bool {
	if f.renamingID == "" {
		return false
	}
	f.renameBlink = true
	switch vk {
	case vkReturn:
		f.commitInlineRename()
		return true
	case vkEscape:
		f.cancelInlineRename()
		return true
	case vkLeft:
		if f.renameCursor > 0 {
			f.renameCursor--
			procInvalidateRect.Call(f.hwnd, 0, 0)
		}
		return true
	case vkRight:
		if f.renameCursor < len(f.renameBuf) {
			f.renameCursor++
			procInvalidateRect.Call(f.hwnd, 0, 0)
		}
		return true
	case vkHome:
		f.renameCursor = 0
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case vkEnd:
		f.renameCursor = len(f.renameBuf)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case vkDelete:
		if f.renameCursor < len(f.renameBuf) {
			f.renameBuf = append(f.renameBuf[:f.renameCursor], f.renameBuf[f.renameCursor+1:]...)
			procInvalidateRect.Call(f.hwnd, 0, 0)
		}
		return true
	case vkBack:
		if f.renameCursor > 0 {
			f.renameBuf = append(f.renameBuf[:f.renameCursor-1], f.renameBuf[f.renameCursor:]...)
			f.renameCursor--
			procInvalidateRect.Call(f.hwnd, 0, 0)
		}
		return true
	}
	return true // consume other navigation keys while renaming
}

func (f *Flyout) handleRenameChar(ch rune) bool {
	if f.renamingID == "" {
		return false
	}
	switch ch {
	case 0x08, 0x0D, 0x1B: // Backspace, Enter, Esc handled in WM_KEYDOWN
		return true
	case 0x16: // Ctrl+V paste
		if clip := readClipboardText(); clip != "" {
			f.insertRenameRunes([]rune(clip))
		}
		return true
	case 0x01: // Ctrl+A select all -> clear on next type or move to end
		f.renameCursor = len(f.renameBuf)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case 0x7F: // Ctrl+Backspace clear all
		f.renameBuf = nil
		f.renameCursor = 0
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	}
	if ch < 0x20 {
		return true
	}
	f.insertRenameRunes([]rune{ch})
	return true
}

func (f *Flyout) insertRenameRunes(ins []rune) {
	const maxLen = 48
	filtered := make([]rune, 0, len(ins))
	for _, r := range ins {
		if r >= 0x20 && r != 0x7F {
			filtered = append(filtered, r)
		}
	}
	if len(filtered) == 0 {
		return
	}
	avail := maxLen - len(f.renameBuf)
	if avail <= 0 {
		return
	}
	if len(filtered) > avail {
		filtered = filtered[:avail]
	}
	tail := append([]rune(nil), f.renameBuf[f.renameCursor:]...)
	f.renameBuf = append(f.renameBuf[:f.renameCursor], filtered...)
	f.renameBuf = append(f.renameBuf, tail...)
	f.renameCursor += len(filtered)
	f.renameBlink = true
	procInvalidateRect.Call(f.hwnd, 0, 0)
}

func readClipboardText() string {
	ok, _, _ := procOpenClipboard.Call(0)
	if ok == 0 {
		return ""
	}
	defer procCloseClipboard.Call()
	hMem, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if hMem == 0 {
		return ""
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return ""
	}
	defer procGlobalUnlock.Call(hMem)

	var u16 []uint16
	for i := uintptr(0); i < 128; i++ {
		v := *(*uint16)(unsafe.Pointer(ptr + i*2))
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	return strings.TrimSpace(syscall.UTF16ToString(u16))
}

// === MANUAL BRAND PICKER MENU (35 OFFICIAL BRANDS) ===

func sortedBrandsList() []battery.BrandInfo {
	all := battery.AllBrands()
	sort.Slice(all, func(i, j int) bool {
		return strings.ToLower(all[i].Label) < strings.ToLower(all[j].Label)
	})
	return all
}

func (f *Flyout) showBrandPickerMenu(dev battery.DeviceBattery) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	tr := i18n.T()
	curOv := ""
	if f.cfg != nil {
		curOv = strings.ToLower(strings.TrimSpace(f.cfg.CustomBrand(dev.ID)))
	}
	appendItem := func(checked bool, id uintptr, text string) {
		flags := uintptr(mfString | mfUnchecked)
		if checked {
			flags = mfString | mfChecked
		}
		ptr, _ := syscall.UTF16PtrFromString(text)
		procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(ptr)))
	}

	const (
		brandCmdAuto = 6000
		brandCmdNone = 6001
		brandCmdBase = 6010
	)
	brands := sortedBrandsList()
	appendItem(curOv == "", brandCmdAuto, tr.BrandAuto)
	appendItem(curOv == "none", brandCmdNone, tr.BrandNone)
	procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	for i, b := range brands {
		appendItem(curOv == string(b.ID), uintptr(brandCmdBase+i), b.Label)
	}

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	f.suppressHide = true
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRightButton|tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, f.hwnd, 0)
	procPostMessageW.Call(f.hwnd, wmNull, 0, 0)
	f.suppressHide = false

	switch {
	case cmd == brandCmdAuto:
		_ = f.cfg.SetCustomBrand(dev.ID, "")
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
	case cmd == brandCmdNone:
		_ = f.cfg.SetCustomBrand(dev.ID, "none")
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
	case cmd >= brandCmdBase && int(cmd-brandCmdBase) < len(brands):
		_ = f.cfg.SetCustomBrand(dev.ID, string(brands[cmd-brandCmdBase].ID))
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

// === DUAL-MODE LINK COMPATIBILITY GUARD ===

// isDualModeLinkCompatible reports whether two devices can safely be linked as dual-mode transports
// of the same physical peripheral (prevents linking laptop battery or mismatched categories).
func isDualModeLinkCompatible(primary, candidate battery.DeviceBattery) bool {
	if primary.ID == "" || candidate.ID == "" || primary.ID == candidate.ID {
		return false
	}
	if primary.Type == battery.TypeLaptop || candidate.Type == battery.TypeLaptop {
		return false
	}
	if primary.Type != "" && primary.Type != battery.TypeOther &&
		candidate.Type != "" && candidate.Type != battery.TypeOther &&
		primary.Type != candidate.Type {
		return false
	}
	return true
}

func compatibleLinkTargets(dev battery.DeviceBattery, devices []battery.DeviceBattery) []battery.DeviceBattery {
	var out []battery.DeviceBattery
	for _, other := range devices {
		if isDualModeLinkCompatible(dev, other) {
			out = append(out, other)
		}
	}
	// Prefer candidates on a different transport (e.g. Bluetooth paired with 2.4 GHz)
	devConn := strings.ToLower(strings.TrimSpace(dev.Connection))
	sort.SliceStable(out, func(i, j int) bool {
		diffI := strings.ToLower(strings.TrimSpace(out[i].Connection)) != devConn
		diffJ := strings.ToLower(strings.TrimSpace(out[j].Connection)) != devConn
		return diffI && !diffJ
	})
	return out
}

// === INLINE FEEDBACK / UNDO BANNER & DIAGNOSTICS ===

func (f *Flyout) isConfirmQuitActive() bool {
	return !f.confirmQuitUntil.IsZero() && time.Now().Before(f.confirmQuitUntil)
}

func (f *Flyout) armConfirmQuit() {
	f.confirmQuitUntil = time.Now().Add(4 * time.Second)
	if f.hwnd != 0 {
		procSetTimer.Call(f.hwnd, timerConfirmQuit, 4100, 0)
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *Flyout) clearConfirmQuit() {
	if f.confirmQuitUntil.IsZero() {
		return
	}
	f.confirmQuitUntil = time.Time{}
	if f.hwnd != 0 {
		procKillTimer.Call(f.hwnd, timerConfirmQuit)
	}
}

func (f *Flyout) hasActiveBanner() bool {
	return f.bannerText != "" && !f.bannerUntil.IsZero() && time.Now().Before(f.bannerUntil)
}

func (f *Flyout) showBanner(text, actionLabel, actionID string, isWarning bool, dur time.Duration) {
	if dur <= 0 {
		dur = 5 * time.Second
	}
	f.bannerText = text
	f.bannerActionLabel = actionLabel
	f.bannerActionID = actionID
	f.bannerIsWarning = isWarning
	f.bannerUntil = time.Now().Add(dur)
	if f.hwnd != 0 {
		procSetTimer.Call(f.hwnd, timerBanner, uintptr(dur.Milliseconds()+100), 0)
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *Flyout) clearBanner() {
	f.bannerText = ""
	f.bannerActionLabel = ""
	f.bannerActionID = ""
	f.bannerIsWarning = false
	f.bannerUntil = time.Time{}
	if f.hwnd != 0 {
		procKillTimer.Call(f.hwnd, timerBanner)
	}
}

func (f *Flyout) handleBannerAction(id string) bool {
	switch {
	case strings.HasPrefix(id, "banner:undo:link:"):
		primaryID := strings.TrimPrefix(id, "banner:undo:link:")
		if f.cfg != nil && primaryID != "" {
			_ = f.cfg.UnlinkDevice(primaryID)
		}
		f.clearBanner()
		if f.mgr != nil {
			f.mgr.TriggerRefresh()
		}
		if f.hwnd != 0 {
			procInvalidateRect.Call(f.hwnd, 0, 0)
		}
		return true
	case strings.HasPrefix(id, "banner:undo:hide:"):
		devID := strings.TrimPrefix(id, "banner:undo:hide:")
		if f.cfg != nil && devID != "" {
			_ = f.cfg.SetHidden(devID, false)
		}
		f.clearBanner()
		if f.mgr != nil {
			f.mgr.TriggerRefresh()
		}
		if f.hwnd != 0 {
			procInvalidateRect.Call(f.hwnd, 0, 0)
		}
		return true
	case id == "banner:openstartup":
		f.clearBanner()
		autostart.OpenWindowsStartupSettings()
		if f.hwnd != 0 {
			procInvalidateRect.Call(f.hwnd, 0, 0)
		}
		return true
	}
	return false
}

func (f *Flyout) renderInlineBanner(c *canvas, pal uiPalette, s, w, footY float32) {
	if !f.hasActiveBanner() {
		return
	}
	padX := 14 * s
	bh := 34 * s
	by := footY - bh - 6*s
	bw := w - padX*2
	r := rectF{X: padX, Y: by, W: bw, H: bh}

	bdrCol := pal.accent
	if f.bannerIsWarning {
		bdrCol = pal.caution
	}
	c.FillRoundedRect(r.X, r.Y, r.W, r.H, 10*s, pal.cardBg)
	c.StrokeRoundedRect(r.X, r.Y, r.W, r.H, 10*s, 1.2*s, bdrCol)

	textMaxW := bw - 20*s
	if f.bannerActionID != "" && f.bannerActionLabel != "" {
		btnW := c.MeasureUIText(f.bannerActionLabel, 10.5*s, fwSemibold) + 18*s
		if btnW < 58*s {
			btnW = 58 * s
		}
		btnH := 22 * s
		btnR := rectF{X: r.X + r.W - 7*s - btnW, Y: r.Y + (bh-btnH)/2, W: btnW, H: btnH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: f.bannerActionID, R: btnR})

		bg := rgbaCol(bdrCol.R, bdrCol.G, bdrCol.B, 34)
		if f.hoverID == f.bannerActionID || f.focusHitID == f.bannerActionID {
			bg = rgbaCol(bdrCol.R, bdrCol.G, bdrCol.B, 56)
		}
		c.FillRoundedRect(btnR.X, btnR.Y, btnR.W, btnR.H, 6*s, bg)
		c.StrokeRoundedRect(btnR.X, btnR.Y, btnR.W, btnR.H, 6*s, 0.9*s, bdrCol)
		c.DrawUIText(f.bannerActionLabel, btnR.X, btnR.Y, btnR.W, btnR.H, 10.5*s, fwSemibold, bdrCol, dtCenter)
		textMaxW = btnR.X - (r.X + 10*s) - 6*s
	}

	txtCol := pal.fg
	if f.bannerIsWarning {
		txtCol = pal.caution
	}
	c.DrawUIText(f.bannerText, r.X+10*s, r.Y, textMaxW, bh, 10.8*s, fwMedium, txtCol, dtLeft)
}

func (f *Flyout) drawFocusedHitRing(c *canvas, pal uiPalette, s float32) {
	if f.focusHitID == "" {
		return
	}
	for i := len(f.hitAreas) - 1; i >= 0; i-- {
		if f.hitAreas[i].ID == f.focusHitID {
			r := f.hitAreas[i].R
			c.StrokeRoundedRect(r.X-1*s, r.Y-1*s, r.W+2*s, r.H+2*s, 8*s, 1.6*s, pal.accent)
			return
		}
	}
}

func copyTextToClipboard(hwnd uintptr, text string) bool {
	u16, err := syscall.UTF16FromString(text)
	if err != nil || len(u16) == 0 {
		return false
	}
	const gmemMoveable = 0x0002
	byteLen := uintptr(len(u16) * 2)
	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return false
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return false
	}
	dst := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(u16))
	copy(dst, u16)
	procGlobalUnlock.Call(hMem)

	ok, _, _ := procOpenClipboard.Call(hwnd)
	if ok == 0 {
		procGlobalFree.Call(hMem)
		return false
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	res, _, _ := procSetClipboardData.Call(cfUnicodeText, hMem)
	if res == 0 {
		procGlobalFree.Call(hMem)
		return false
	}
	return true
}

func (f *Flyout) exportGitHubIssueMarkdown() {
	tr := i18n.T()
	if f.mgr == nil {
		f.showBanner(tr.DiagFailedNotice, "", "", true, 4*time.Second)
		return
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	dir := filepath.Join(base, "Vylt")
	_ = os.MkdirAll(dir, 0o755)
	outPath := filepath.Join(dir, "vylt-issue-diagnostics.md")
	md := f.mgr.BuildGitHubIssueMarkdown(updater.CurrentVersion, string(i18n.Current()))
	if err := os.WriteFile(outPath, []byte(md), 0o644); err != nil {
		f.showBanner(tr.DiagFailedNotice, "", "", true, 4*time.Second)
		return
	}
	copied := copyTextToClipboard(f.hwnd, md)
	openConfigFile(outPath)
	if copied {
		f.showBanner(tr.DiagMarkdownCopied, "", "", false, 4*time.Second)
	} else {
		f.showBanner(tr.DiagMarkdownSaved, "", "", false, 4*time.Second)
	}
}

func (f *Flyout) exportDiagnostics() {
	tr := i18n.T()
	if f.mgr == nil {
		f.showBanner(tr.DiagFailedNotice, "", "", true, 4*time.Second)
		return
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserConfigDir()
	}
	dir := filepath.Join(base, "Vylt")
	_ = os.MkdirAll(dir, 0o755)
	outPath := filepath.Join(dir, "vylt-diagnostics.txt")
	report := f.mgr.BuildDiagnosticsReport(updater.CurrentVersion)
	if err := os.WriteFile(outPath, []byte(report), 0o644); err != nil {
		f.showBanner(tr.DiagFailedNotice, "", "", true, 4*time.Second)
		return
	}
	openConfigFile(outPath)
	f.showBanner(tr.DiagSavedNotice, "", "", false, 4*time.Second)
}

const githubNewIssueBaseURL = "https://github.com/SchiavonNathan/vylt/issues/new"

// BuildMissingDeviceIssueURL creates a pre-filled GitHub issue URL for requesting support
// for an undetected wireless peripheral, embedding a compact diagnostics summary cleanly
// within safe browser URL length limits.
func BuildMissingDeviceIssueURL(version string, lang i18n.Lang, diagSummary string) string {
	const maxDiagChars = 1800
	summary := strings.TrimSpace(diagSummary)
	if len(summary) > maxDiagChars {
		summary = summary[:maxDiagChars] + "\n... (truncated — attach full vylt-diagnostics.txt)"
	}

	var title, body string
	if lang == i18n.LangPT {
		title = "[Suporte de Dispositivo] Meu dispositivo não foi encontrado"
		body = fmt.Sprintf(
			"### Informações do dispositivo\n"+
				"- **Marca e modelo:** (ex: Logitech G Pro X Superlight 2, Razer Barracuda X)\n"+
				"- **Tipo:** (Mouse / Teclado / Headset / Controle)\n"+
				"- **Conexão:** (Dongle 2.4 GHz / Bluetooth / Cabo USB)\n"+
				"- **Software oficial instalado:** (ex: G HUB, Synapse, iCUE, nenhum)\n"+
				"- **Versão do Vylt:** v%s\n\n"+
				"### Diagnóstico automático\n"+
				"```text\n%s\n```\n\n"+
				"> *Dica: o arquivo completo `vylt-diagnostics.txt` também foi salvo em `%%LOCALAPPDATA%%\\Vylt\\vylt-diagnostics.txt` caso queira anexá-lo aqui.*",
			version, summary,
		)
	} else {
		title = "[Device Support] Device not detected"
		body = fmt.Sprintf(
			"### Device Information\n"+
				"- **Brand & model:** (e.g. Logitech G Pro X Superlight 2, Razer Barracuda X)\n"+
				"- **Device type:** (Mouse / Keyboard / Headset / Controller)\n"+
				"- **Connection:** (2.4 GHz Dongle / Bluetooth / USB Cable)\n"+
				"- **Official software installed:** (e.g. G HUB, Synapse, iCUE, none)\n"+
				"- **Vylt version:** v%s\n\n"+
				"### Automatic Diagnostics\n"+
				"```text\n%s\n```\n\n"+
				"> *Tip: the full `vylt-diagnostics.txt` dump was also saved to `%%LOCALAPPDATA%%\\Vylt\\vylt-diagnostics.txt` in case you'd like to attach it.*",
			version, summary,
		)
	}

	q := url.Values{}
	q.Set("labels", "device-support")
	q.Set("title", title)
	q.Set("body", body)
	return githubNewIssueBaseURL + "?" + q.Encode()
}

// reportMissingDevice saves the full diagnostics report locally and opens a pre-filled
// GitHub "Device Support" issue in the user's default browser.
func (f *Flyout) reportMissingDevice() {
	tr := i18n.T()
	var compactDiag string
	if f.mgr != nil {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			base, _ = os.UserConfigDir()
		}
		dir := filepath.Join(base, "Vylt")
		_ = os.MkdirAll(dir, 0o755)
		outPath := filepath.Join(dir, "vylt-diagnostics.txt")
		fullReport := f.mgr.BuildDiagnosticsReport(updater.CurrentVersion)
		_ = os.WriteFile(outPath, []byte(fullReport), 0o644)
		compactDiag = battery.SanitizeDiagnosticText(f.mgr.BuildCompactDiagnosticsSummary(updater.CurrentVersion))
	}
	issueURL := BuildMissingDeviceIssueURL(updater.CurrentVersion, i18n.Current(), compactDiag)
	openConfigFile(issueURL)
	f.showBanner(tr.ReportDeviceOpen, "", "", false, 5*time.Second)
}

func formatAutostartStatusMessage(status autostart.Status, err error) (msg string, canOpenWin bool) {
	tr := i18n.T()
	if errors.Is(err, autostart.ErrDisabledByUser) || status == autostart.StatusDisabledByUser {
		return tr.AutostartBlockedUser, true
	}
	if errors.Is(err, autostart.ErrDisabledByPolicy) || status == autostart.StatusDisabledByPolicy {
		return tr.AutostartBlockedPolicy, false
	}
	if err != nil {
		return tr.AutostartErrGeneric, false
	}
	return "", false
}

// ShowAutostartFeedback opens Settings → System and shows an inline warning banner when Windows blocks autostart.
func (f *Flyout) ShowAutostartFeedback(err error) {
	if f == nil {
		return
	}
	f.autostartErr = err
	msg, canOpen := formatAutostartStatusMessage(autostart.CurrentStatus(), err)
	if msg != "" {
		actLbl, actID := "", ""
		if canOpen {
			actLbl = i18n.T().AutostartOpenWin
			actID = "banner:openstartup"
		}
		f.showBanner(msg, actLbl, actID, true, 6*time.Second)
	}
	f.hasAnchor = false
	f.anchorMonitorH = 0
	f.showSettingsTab(settingsTabSystem)
}

func isShiftKeyDown() bool {
	if procGetKeyState.Find() != nil {
		return false
	}
	v, _, _ := procGetKeyState.Call(vkShift)
	return (int16(v) & -0x8000) != 0
}
