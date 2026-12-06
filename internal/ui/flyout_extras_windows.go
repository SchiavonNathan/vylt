//go:build windows

package ui

import (
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/battery"
	"vylt/internal/i18n"
)

var (
	procGetWindowLongPtrW          = modUser32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW          = modUser32.NewProc("SetWindowLongPtrW")
	procSetLayeredWindowAttributes = modUser32.NewProc("SetLayeredWindowAttributes")
	procOpenClipboard              = modUser32.NewProc("OpenClipboard")
	procCloseClipboard             = modUser32.NewProc("CloseClipboard")
	procGetClipboardData           = modUser32.NewProc("GetClipboardData")
	procGlobalLock                 = modKernel.NewProc("GlobalLock")
	procGlobalUnlock               = modKernel.NewProc("GlobalUnlock")
)

const (
	gwlExStyleIdx = ^uintptr(19) // -20 = GWL_EXSTYLE
	lwaAlpha      = 0x00000002
	cfUnicodeText = 13

	wmChar   = 0x0102
	vkBack   = 0x08
	vkEnd    = 0x23
	vkHome   = 0x24
	vkDelete = 0x2E

	timerFlyoutAnim = 20
	timerCaret      = 21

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
	if deviceID == "" {
		f.ToggleOnMonitor(hMon)
		return
	}
	if f.IsVisible() {
		if !f.settingsMode && f.expandedID == deviceID {
			f.Hide()
			return
		}
		f.cancelInlineRename()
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
		procInvalidateRect.Call(f.hwnd, 0, 0)
	case cmd == brandCmdNone:
		_ = f.cfg.SetCustomBrand(dev.ID, "none")
		procInvalidateRect.Call(f.hwnd, 0, 0)
	case cmd >= brandCmdBase && int(cmd-brandCmdBase) < len(brands):
		_ = f.cfg.SetCustomBrand(dev.ID, string(brands[cmd-brandCmdBase].ID))
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}
