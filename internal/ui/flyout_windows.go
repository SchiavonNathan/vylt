//go:build windows

package ui

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/autostart"
	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/i18n"
	"vylt/internal/updater"
)

const (
	flyoutWidth      float32 = 336
	flyoutHeaderH    float32 = 48
	flyoutFooterH    float32 = 44
	flyoutListPadTop float32 = 10
	flyoutListPadBot float32 = 10
	flyoutCardH      float32 = 64
	flyoutCardGap    float32 = 8
	flyoutRowPitch   float32 = flyoutCardH + flyoutCardGap
)

var (
	modUser32  = syscall.NewLazyDLL("user32.dll")
	modGdi32   = syscall.NewLazyDLL("gdi32.dll")
	modDwmapi  = syscall.NewLazyDLL("dwmapi.dll")
	modShell32 = syscall.NewLazyDLL("shell32.dll")
	modKernel  = syscall.NewLazyDLL("kernel32.dll")

	procRegisterClassExW              = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW               = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW                = modUser32.NewProc("DefWindowProcW")
	procShowWindow                    = modUser32.NewProc("ShowWindow")
	procUpdateWindow                  = modUser32.NewProc("UpdateWindow")
	procSetWindowPos                  = modUser32.NewProc("SetWindowPos")
	procSetForegroundWindow           = modUser32.NewProc("SetForegroundWindow")
	procInvalidateRect                = modUser32.NewProc("InvalidateRect")
	procBeginPaint                    = modUser32.NewProc("BeginPaint")
	procEndPaint                      = modUser32.NewProc("EndPaint")
	procGetClientRect                 = modUser32.NewProc("GetClientRect")
	procSystemParametersInfoW         = modUser32.NewProc("SystemParametersInfoW")
	procLoadCursorW                   = modUser32.NewProc("LoadCursorW")
	procSetCursor                     = modUser32.NewProc("SetCursor")
	procTrackMouseEvent               = modUser32.NewProc("TrackMouseEvent")
	procGetDpiForWindow               = modUser32.NewProc("GetDpiForWindow")
	procSetProcessDpiAwarenessContext = modUser32.NewProc("SetProcessDpiAwarenessContext")
	procIsWindowVisible               = modUser32.NewProc("IsWindowVisible")
	procPostMessageW                  = modUser32.NewProc("PostMessageW")
	procPostQuitMessage               = modUser32.NewProc("PostQuitMessage")
	procDestroyIcon                   = modUser32.NewProc("DestroyIcon")
	procCreatePopupMenu               = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW                   = modUser32.NewProc("AppendMenuW")
	procTrackPopupMenu                = modUser32.NewProc("TrackPopupMenu")
	procDestroyMenu                   = modUser32.NewProc("DestroyMenu")
	procGetCursorPos                  = modUser32.NewProc("GetCursorPos")
	procRegisterWindowMessageW        = modUser32.NewProc("RegisterWindowMessageW")
	procGetMessageW                   = modUser32.NewProc("GetMessageW")
	procTranslateMessage              = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW              = modUser32.NewProc("DispatchMessageW")
	procSetTimer                      = modUser32.NewProc("SetTimer")
	procKillTimer                     = modUser32.NewProc("KillTimer")

	procCreateCompatibleDC = modGdi32.NewProc("CreateCompatibleDC")
	procSelectObject       = modGdi32.NewProc("SelectObject")
	procBitBlt             = modGdi32.NewProc("BitBlt")
	procDeleteObject       = modGdi32.NewProc("DeleteObject")
	procDeleteDC           = modGdi32.NewProc("DeleteDC")

	procDwmSetWindowAttribute = modDwmapi.NewProc("DwmSetWindowAttribute")
	procShellNotifyIconW      = modShell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW         = modShell32.NewProc("ShellExecuteW")
	procGetModuleHandleW      = modKernel.NewProc("GetModuleHandleW")
)

const (
	wsPopup       = 0x80000000
	wsExTopmost   = 0x00000008
	wsExToolWin   = 0x00000080
	csHRedraw     = 0x0002
	csVRedraw     = 0x0001
	swHide        = 0
	swShow        = 5
	swpNoActivate = 0x0010
	swpShowWindow = 0x0040
	hwndTopmost   = ^uintptr(0) // -1

	wmNull         = 0x0000
	wmDestroy      = 0x0002
	wmPaint        = 0x000F
	wmActivate     = 0x0006
	wmEraseBkgnd   = 0x0014
	wmKeyDown      = 0x0100
	wmMouseMove    = 0x0200
	wmLButtonUp    = 0x0202
	wmRButtonUp    = 0x0205
	wmMouseWheel   = 0x020A
	wmMouseLeave   = 0x02A3
	wmSetCursor    = 0x0020
	wmTimer        = 0x0113
	wmDeviceChange = 0x0219
	wmApp          = 0x8000

	waInactive = 0

	spiGetWorkArea = 0x0030
	srcCopy        = 0x00CC0020
	tmeLeave       = 0x00000002

	idcArrow = 32512
	idcHand  = 32649

	dwmwaUseImmersiveDarkMode   = 20
	dwmwaWindowCornerPreference = 33
	dwmwaBorderColor            = 34
	dwmwcpRound                 = 2
)

type rect struct {
	Left, Top, Right, Bottom int32
}

type rectF struct {
	X, Y, W, H float32
}

type point struct {
	X, Y int32
}

type paintStruct struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     rect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type trackMouseEventStruct struct {
	CbSize      uint32
	DwFlags     uint32
	HwndTrack   uintptr
	DwHoverTime uint32
}

type hitArea struct {
	ID string
	R  rectF
}

func (h hitArea) contains(x, y float32) bool {
	return x >= h.R.X && x <= h.R.X+h.R.W && y >= h.R.Y && y <= h.R.Y+h.R.H
}

type Flyout struct {
	hwnd            uintptr
	hInstance       uintptr
	mgr             *battery.Manager
	cfg             *config.Store
	onQuit          func()
	onToggleWidget  func()
	onWidgetRefresh func()
	onHide          func()
	onCheckUpdate   func()
	updateChecking  bool
	updateChecked   bool
	updateRelease   *updater.ReleaseInfo
	scale           float32
	hitAreas        []hitArea
	hoverID         string
	tracking        bool
	suppressHide    bool
	lastHideTime    time.Time
	scrollY         float32
	maxScrollY      float32
	refreshing      bool
	settingsMode    bool

	// Drag-to-reorder row state
	dragRow    int
	dragTarget int
	dragStartY float32
	dragMoved  bool
}

var activeFlyout *Flyout

func newFlyout(hInstance uintptr, mgr *battery.Manager, cfg *config.Store, onQuit, onToggleWidget, onWidgetRefresh func()) (*Flyout, error) {
	f := &Flyout{
		hInstance:       hInstance,
		mgr:             mgr,
		cfg:             cfg,
		onQuit:          onQuit,
		onToggleWidget:  onToggleWidget,
		onWidgetRefresh: onWidgetRefresh,
		scale:           1.0,
		dragRow:         -1,
		dragTarget:      -1,
	}
	activeFlyout = f

	className, _ := syscall.UTF16PtrFromString("VyltFlyoutWnd")
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)

	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(flyoutWndProc),
		HInstance:     hInstance,
		HCursor:       cursor,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title, _ := syscall.UTF16PtrFromString("Vylt")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 304, 280,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW flyout failed: %w", err)
	}
	f.hwnd = hwnd
	f.applyWin11Styling()
	return f, nil
}

func (f *Flyout) applyWin11Styling() {
	pal := flyoutPalette(isAppsLightTheme())
	dark := pal.dwmDark
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)

	round := int32(dwmwcpRound)
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&round)), 4)

	border := pal.dwmBdr
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&border)), 4)
}

func (f *Flyout) RefreshTheme() {
	f.applyWin11Styling()
	if f.IsVisible() {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *Flyout) updateScale() {
	if procGetDpiForWindow.Find() == nil {
		dpi, _, _ := procGetDpiForWindow.Call(f.hwnd)
		if dpi >= 96 {
			f.scale = float32(dpi) / 96.0
			return
		}
	}
	f.scale = 1.0
}

func (f *Flyout) IsVisible() bool {
	r, _, _ := procIsWindowVisible.Call(f.hwnd)
	return r != 0
}

func (f *Flyout) Toggle() {
	if f.IsVisible() {
		f.Hide()
		return
	}
	if time.Since(f.lastHideTime) < 220*time.Millisecond {
		return
	}
	f.Show()
}

func (f *Flyout) Show() {
	f.settingsMode = false
	f.scrollY = 0
	f.repositionAndResize(true)
	procShowWindow.Call(f.hwnd, swShow)
	procSetForegroundWindow.Call(f.hwnd)
	procInvalidateRect.Call(f.hwnd, 0, 0)
	procUpdateWindow.Call(f.hwnd)
}

func (f *Flyout) ShowSettings() {
	f.settingsMode = true
	f.scrollY = 0
	f.repositionAndResize(true)
	procShowWindow.Call(f.hwnd, swShow)
	procSetForegroundWindow.Call(f.hwnd)
	procInvalidateRect.Call(f.hwnd, 0, 0)
	procUpdateWindow.Call(f.hwnd)
}

func (f *Flyout) Hide() {
	if f.IsVisible() {
		procShowWindow.Call(f.hwnd, swHide)
		f.lastHideTime = time.Now()
		f.hoverID = ""
		if f.onHide != nil {
			f.onHide()
		}
	}
}

func (f *Flyout) SetUpdateState(checking, checked bool, rel *updater.ReleaseInfo) {
	f.updateChecking = checking
	f.updateChecked = checked
	f.updateRelease = rel
	if f.IsVisible() && f.settingsMode {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *Flyout) RefreshUI() {
	f.refreshing = false
	if f.IsVisible() {
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func flyoutDesiredHeight(numDevices int) (totalLogicalH float32, maxScrollLogical float32) {
	var bodyH float32
	if numDevices == 0 {
		bodyH = 72
	} else {
		bodyH = float32(numDevices)*flyoutCardH + float32(numDevices-1)*flyoutCardGap
	}

	totalLogicalH = flyoutHeaderH + flyoutListPadTop + bodyH + flyoutListPadBot + flyoutFooterH
	maxLogicalH := float32(460)
	if totalLogicalH > maxLogicalH {
		maxScrollLogical = totalLogicalH - maxLogicalH
		totalLogicalH = maxLogicalH
	}
	return totalLogicalH, maxScrollLogical
}

func (f *Flyout) repositionAndResize(activate bool) {
	f.updateScale()
	s := f.scale
	devices, _ := f.mgr.Snapshot()

	width := int32(flyoutWidth * s)
	var totalLogicalH, maxScrollLog float32
	if f.settingsMode {
		totalLogicalH = settingsLogicalHeight
		maxScrollLog = 0
	} else {
		totalLogicalH, maxScrollLog = flyoutDesiredHeight(len(devices))
	}
	f.maxScrollY = maxScrollLog * s
	if f.maxScrollY == 0 {
		f.scrollY = 0
	}
	height := int32(totalLogicalH * s)

	var wa rect
	procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	margin := int32(12 * s)
	x := wa.Right - width - margin
	y := wa.Bottom - height - margin
	if x < wa.Left+margin {
		x = wa.Left + margin
	}
	if y < wa.Top+margin {
		y = wa.Top + margin
	}

	flags := uintptr(swpShowWindow)
	if !activate {
		flags = swpNoActivate
	}
	procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(width), uintptr(height), flags)
}

func (f *Flyout) paint() {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(f.hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer procEndPaint.Call(f.hwnd, uintptr(unsafe.Pointer(&ps)))

	var rc rect
	procGetClientRect.Call(f.hwnd, uintptr(unsafe.Pointer(&rc)))
	w := int(rc.Right - rc.Left)
	h := int(rc.Bottom - rc.Top)
	if w <= 0 || h <= 0 {
		return
	}

	c := newCanvas(hdc, w, h)
	if c == nil {
		return
	}
	defer c.Close()

	devices, lastScan := f.mgr.Snapshot()
	cCfg := f.cfg.Get()
	if f.settingsMode {
		f.renderSettingsToCanvas(c, cCfg, autostart.IsEnabled(), f.cfg.HiddenCount(), isAppsLightTheme())
	} else {
		f.renderToCanvas(c, devices, lastScan, isAppsLightTheme())
	}
	c.BlitTo(hdc)
}

func quietMeta(d battery.DeviceBattery, now time.Time) string {
	tr := i18n.T()
	if sub := battery.FormatSubBatteries(d.SubBatteries); sub != "" {
		return sub
	}
	since := battery.FormatSinceCharge(d.LastChargedAt, now)
	switch d.State {
	case battery.StateCharging:
		return tr.Charging
	case battery.StateFull:
		return tr.Full
	case battery.StateDischarging:
		var parts []string
		if d.VoltageMV > 0 {
			parts = append(parts, fmt.Sprintf("%.2f V", float64(d.VoltageMV)/1000.0))
		}
		if since != "" {
			parts = append(parts, since)
		}
		if len(parts) == 0 {
			return tr.InUse
		}
		return strings.Join(parts, " · ")
	case battery.StateSleeping:
		if d.LastKnown >= 0 {
			if since != "" {
				return tr.Standby + " · " + since
			}
			return tr.Standby
		}
		return tr.InStandby
	case battery.StateOffline:
		if d.LastKnown >= 0 {
			if since != "" {
				return tr.Offline + " · " + since
			}
			return tr.Offline
		}
		return tr.PoweredOff
	default:
		if d.Note != "" {
			return d.Note
		}
		return tr.NoReading
	}
}

// renderToCanvas draws the polished Windows 11 flyout: crisp device cards, vector icons,
// refined typography, and a clean footer with only Settings and Quit.
func (f *Flyout) renderToCanvas(c *canvas, devices []battery.DeviceBattery, lastScan time.Time, lightTheme bool) {
	s := f.scale
	if s <= 0 {
		s = 1.0
	}
	w := float32(c.w)
	h := float32(c.h)
	f.hitAreas = f.hitAreas[:0]

	pal := flyoutPalette(lightTheme)
	tr := i18n.T()
	c.Clear(pal.bg)

	padX := 16 * s
	headerH := flyoutHeaderH * s
	footerH := flyoutFooterH * s
	listTop := headerH + flyoutListPadTop*s
	listBottom := h - footerH

	// === DEVICE CARDS (drawn first so header/footer cleanly clip scrolled content) ===
	if len(devices) == 0 {
		emptyR := rectF{X: padX, Y: listTop, W: w - padX*2, H: 72 * s}
		c.FillRoundedRect(emptyR.X, emptyR.Y, emptyR.W, emptyR.H, 10*s, pal.cardBg)
		c.StrokeRoundedRect(emptyR.X, emptyR.Y, emptyR.W, emptyR.H, 10*s, 1.0*s, pal.cardBorder)
		c.DrawTextFace("Segoe UI", tr.NoDevices, emptyR.X+12*s, emptyR.Y, emptyR.W-24*s, emptyR.H, 12.8*s, fwRegular, pal.muted, dtCenter)
	} else {
		cardX := padX
		cardW := w - padX*2
		cardH := flyoutCardH * s
		pitch := flyoutRowPitch * s
		curY := listTop - f.scrollY
		refNow := lastScan
		if refNow.IsZero() {
			refNow = time.Now()
		}

		for i, dev := range devices {
			if curY+cardH >= headerH && curY <= listBottom {
				rowR := rectF{X: cardX, Y: curY, W: cardW, H: cardH}
				rowID := fmt.Sprintf("row:%d", i)
				f.hitAreas = append(f.hitAreas, hitArea{ID: rowID, R: rowR})

				isDragging := f.dragMoved && f.dragRow == i
				isHovered := !f.dragMoved && f.hoverID == rowID

				cardFill := pal.cardBg
				cardBdr := pal.cardBorder
				if isDragging || isHovered {
					cardFill = pal.cardHover
				}
				if isDragging {
					cardBdr = pal.accent
				}
				c.FillRoundedRect(cardX, curY, cardW, cardH, 10*s, cardFill)
				c.StrokeRoundedRect(cardX, curY, cardW, cardH, 10*s, 1.0*s, cardBdr)

				effLvl := dev.EffectiveLevel()
				accent := batteryAccent(effLvl, dev.State)

				// Left vector device icon in a soft rounded well
				iconBox := 32 * s
				iconBoxX := cardX + 12*s
				iconBoxY := curY + 10.5*s
				c.FillRoundedRect(iconBoxX, iconBoxY, iconBox, iconBox, 8*s, pal.iconBg)

				iconCol := pal.fg
				fullGreen := rgb(34, 197, 94)
				if pal.light {
					fullGreen = rgb(22, 163, 74)
				}
				if dev.State == battery.StateCharging {
					iconCol = pal.accent
				} else if dev.State == battery.StateFull {
					iconCol = fullGreen
				} else if dev.Level < 0 || dev.State == battery.StateSleeping || dev.State == battery.StateOffline {
					iconCol = pal.muted
				}
				iconSz := 18 * s
				c.DrawDeviceIcon(dev.Type, iconBoxX+(iconBox-iconSz)/2, iconBoxY+(iconBox-iconSz)/2, iconSz, iconCol)

				// Top-right crisp percentage (and charging bolt / full checkmark)
				pctStr := "—"
				if effLvl >= 0 {
					pctStr = fmt.Sprintf("%d%%", effLvl)
				}
				pctCol := pal.fg
				if effLvl >= 0 && effLvl <= 20 && dev.State == battery.StateDischarging {
					pctCol = accent
				} else if dev.State == battery.StateCharging {
					pctCol = pal.accent
				} else if dev.State == battery.StateFull {
					pctCol = fullGreen
				} else if dev.Level < 0 {
					pctCol = pal.muted
				}

				pctW := 40 * s
				pctRight := cardX + cardW - 12*s
				c.DrawTextFace("Segoe UI", pctStr, pctRight-pctW, curY+8.5*s, pctW, 20*s, 14.5*s, fwSemibold, pctCol, dtRight)

				extraRight := float32(0)
				if effLvl >= 0 && (dev.State == battery.StateCharging || dev.State == battery.StateFull) {
					approxTxtW := 30 * s
					if len(pctStr) >= 4 {
						approxTxtW = 38 * s
					} else if len(pctStr) <= 2 {
						approxTxtW = 22 * s
					}
					if dev.State == battery.StateCharging {
						boltSz := 11 * s
						c.DrawBoltIcon(pctRight-approxTxtW-boltSz-1*s, curY+13*s, boltSz, pal.accent)
						extraRight = boltSz + 4*s
					} else {
						chkSz := 11.5 * s
						c.DrawCheckIcon(pctRight-approxTxtW-chkSz-2*s, curY+13*s, chkSz, fullGreen)
						extraRight = chkSz + 5*s
					}
				}

				// Middle: Device name + concise capitalized status caption
				textX := iconBoxX + iconBox + 11*s
				nameW := (pctRight - pctW - extraRight - 4*s) - textX
				if nameW < 40*s {
					nameW = 40 * s
				}
				c.DrawTextFace("Segoe UI", dev.Name, textX, curY+9*s, nameW, 19*s, 13.2*s, fwMedium, pal.fg, dtLeft)

				meta := quietMeta(dev, refNow)
				if meta != "" {
					metaCol := pal.muted
					if dev.State == battery.StateCharging {
						metaCol = pal.accent
					} else if dev.State == battery.StateFull {
						metaCol = fullGreen
					}
					c.DrawTextFace("Segoe UI", meta, textX, curY+28*s, pctRight-textX, 15*s, 11.2*s, fwRegular, metaCol, dtLeft)
				}

				// Smooth rounded progress bar along card bottom
				barX := cardX + 12*s
				barW := cardW - 24*s
				barH := 3.5 * s
				barY := curY + cardH - 10.5*s
				barAccent := accent
				if dev.State == battery.StateFull {
					barAccent = fullGreen
				}
				c.FillRoundedRect(barX, barY, barW, barH, barH/2, pal.track)
				if effLvl > 0 {
					fillW := barW * (float32(effLvl) / 100.0)
					if fillW < barH {
						fillW = barH
					}
					c.FillRoundedRect(barX, barY, fillW, barH, barH/2, barAccent)
				}

				// Crisp cyan drop indicator line while dragging to reorder
				if f.dragMoved && f.dragTarget == i && f.dragTarget != f.dragRow {
					indY := curY - flyoutCardGap*s/2 - 1*s
					if f.dragTarget > f.dragRow {
						indY = curY + cardH + flyoutCardGap*s/2 - 1*s
					}
					c.FillRoundedRect(cardX, indY, cardW, 2.2*s, 1.1*s, pal.accent)
				}
			}
			curY += pitch
		}
	}

	// === HEADER (48px) ===
	c.FillRect(0, 0, w, headerH, pal.bg)
	logoSz := 17 * s
	c.DrawVyltLogo(padX, (headerH-logoSz)/2+0.5*s, logoSz, pal.logo1, pal.logo2)
	c.DrawTextFace("Segoe UI", "Vylt", padX+logoSz+8*s, 0, 100*s, headerH, 14.5*s, fwSemibold, pal.fg, dtLeft)

	// Refresh icon button on header right with soft hover pill
	refR := rectF{X: w - padX - 22*s, Y: (headerH - 28*s) / 2, W: 28 * s, H: 28 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "refresh", R: refR})
	if f.hoverID == "refresh" {
		c.FillRoundedRect(refR.X, refR.Y, refR.W, refR.H, 6*s, pal.hoverBg)
	}
	refCol := pal.muted
	if f.hoverID == "refresh" {
		refCol = pal.fg
	}
	if f.refreshing {
		refCol = pal.accent
	}
	rcx := refR.X + refR.W/2
	rcy := refR.Y + refR.H/2
	rr := 5.5 * s
	c.DrawArc(rcx, rcy, rr, -55, 290, 1.5*s, refCol)
	c.DrawLine(rcx+rr*0.58, rcy-rr*0.82, rcx+rr*0.95, rcy-rr*0.22, 1.45*s, refCol)
	c.DrawLine(rcx+rr*0.58, rcy-rr*0.82, rcx+rr*0.14, rcy-rr*0.55, 1.45*s, refCol)

	c.FillRect(padX, headerH-1, w-padX*2, 1, pal.hairline)

	// === CLEAN FOOTER (44px): Settings (left) | Quit (right) ===
	footY := h - footerH
	c.FillRect(0, footY, w, footerH, pal.bg)
	c.FillRect(padX, footY, w-padX*2, 1, pal.hairline)

	cfgR := rectF{X: padX - 6*s, Y: footY + 7*s, W: 120 * s, H: 30 * s}
	exitR := rectF{X: w - padX - 42*s, Y: footY + 7*s, W: 48 * s, H: 30 * s}

	f.hitAreas = append(f.hitAreas,
		hitArea{ID: "config", R: cfgR},
		hitArea{ID: "exit", R: exitR},
	)

	cfgCol := pal.muted
	cfgWeight := int32(fwRegular)
	if f.hoverID == "config" {
		c.FillRoundedRect(cfgR.X, cfgR.Y, cfgR.W, cfgR.H, 6*s, pal.hoverBg)
		cfgCol = pal.fg
		cfgWeight = fwMedium
	}
	c.DrawGearIcon(padX+5.5*s, cfgR.Y+cfgR.H/2, 5.2*s, cfgCol)
	c.DrawTextFace("Segoe UI", tr.Config, padX+17*s, cfgR.Y, cfgR.W-23*s, cfgR.H, 12*s, cfgWeight, cfgCol, dtLeft)

	exitCol := pal.muted
	exitWeight := int32(fwRegular)
	if f.hoverID == "exit" {
		c.FillRoundedRect(exitR.X, exitR.Y, exitR.W, exitR.H, 6*s, pal.dangerBg)
		exitCol = rgb(239, 68, 68)
		exitWeight = fwMedium
	}
	c.DrawTextFace("Segoe UI", tr.Quit, exitR.X, exitR.Y, exitR.W-6*s, exitR.H, 12*s, exitWeight, exitCol, dtRight)
}

func (f *Flyout) hitTest(x, y float32) string {
	for i := len(f.hitAreas) - 1; i >= 0; i-- {
		if f.hitAreas[i].contains(x, y) {
			return f.hitAreas[i].ID
		}
	}
	return ""
}

func (f *Flyout) handleClick(id string) {
	if strings.HasPrefix(id, "cfg:") {
		f.handleSettingsClick(id)
		return
	}
	switch id {
	case "refresh":
		f.refreshing = true
		procInvalidateRect.Call(f.hwnd, 0, 0)
		f.mgr.TriggerRefresh()
	case "config":
		f.settingsMode = true
		f.scrollY = 0
		f.hoverID = ""
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
	case "exit":
		f.Hide()
		if f.onQuit != nil {
			f.onQuit()
		}
	default:
		if strings.HasPrefix(id, "row:") {
			f.refreshing = true
			procInvalidateRect.Call(f.hwnd, 0, 0)
			f.mgr.TriggerRefresh()
		}
	}
}

func openConfigFile(path string) {
	verb, _ := syscall.UTF16PtrFromString("open")
	file, _ := syscall.UTF16PtrFromString(path)
	procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), 0, 0, swShow)
}

func (f *Flyout) showDeviceRowMenu(idx int) {
	devices, _ := f.mgr.Snapshot()
	if idx < 0 || idx >= len(devices) {
		return
	}
	dev := devices[idx]

	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	const (
		rowCmdPinBar = 2001
		rowCmdMute   = 2002
		rowCmdRename = 2003
		rowCmdHide   = 2004
	)

	appendItem := func(flags, id uintptr, text string) {
		if text == "" {
			procAppendMenuW.Call(menu, flags, id, 0)
			return
		}
		ptr, _ := syscall.UTF16PtrFromString(text)
		procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(ptr)))
	}

	barFlag := uintptr(mfString | mfUnchecked)
	if f.cfg.IsShownOnBar(dev.ID) {
		barFlag = mfString | mfChecked
	}
	muteFlag := uintptr(mfString | mfUnchecked)
	if f.cfg.IsAlertMuted(dev.ID) {
		muteFlag = mfString | mfChecked
	}

	tr := i18n.T()
	appendItem(barFlag, rowCmdPinBar, tr.ShowOnBar)
	appendItem(muteFlag, rowCmdMute, tr.MuteAlerts)
	appendItem(mfString, rowCmdRename, tr.RenameDots)
	appendItem(mfSeparator, 0, "")
	appendItem(mfString, rowCmdHide, tr.HideDevice)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))

	f.suppressHide = true
	cmd, _, _ := procTrackPopupMenu.Call(
		menu,
		tpmRightButton|tpmReturnCmd,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		f.hwnd,
		0,
	)
	procPostMessageW.Call(f.hwnd, wmNull, 0, 0)

	switch cmd {
	case rowCmdPinBar:
		_ = f.cfg.SetShownOnBar(dev.ID, !f.cfg.IsShownOnBar(dev.ID))
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
	case rowCmdMute:
		if f.cfg.IsAlertMuted(dev.ID) {
			_ = f.cfg.SetAlertOverride(dev.ID, 0)
		} else {
			_ = f.cfg.SetAlertOverride(dev.ID, -1)
		}
	case rowCmdRename:
		newName, ok := showRenameDialog(f.hInstance, dev.Name)
		if ok {
			_ = f.cfg.SetCustomName(dev.ID, newName)
			f.mgr.TriggerRefresh()
		}
		procSetForegroundWindow.Call(f.hwnd)
	case rowCmdHide:
		_ = f.cfg.SetHidden(dev.ID, true)
		f.mgr.TriggerRefresh()
	}
	f.suppressHide = false
}

func flyoutWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	f := activeFlyout
	if f == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	}

	switch msg {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		f.paint()
		return 0
	case wmActivate:
		if (wParam&0xFFFF) == waInactive && !f.suppressHide {
			f.Hide()
		}
		return 0
	case wmKeyDown:
		if wParam == 0x1B { // VK_ESCAPE
			if f.settingsMode {
				f.settingsMode = false
				f.repositionAndResize(false)
				procInvalidateRect.Call(hwnd, 0, 0)
			} else {
				f.Hide()
			}
			return 0
		}
	case wmMouseMove:
		if !f.tracking {
			tme := trackMouseEventStruct{
				CbSize:    uint32(unsafe.Sizeof(trackMouseEventStruct{})),
				DwFlags:   tmeLeave,
				HwndTrack: hwnd,
			}
			procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			f.tracking = true
		}
		x := float32(int16(lParam & 0xFFFF))
		y := float32(int16((lParam >> 16) & 0xFFFF))

		if f.dragRow >= 0 {
			dy := y - f.dragStartY
			if dy > 7*f.scale || dy < -7*f.scale {
				f.dragMoved = true
			}
			if f.dragMoved {
				devices, _ := f.mgr.Snapshot()
				if len(devices) > 0 {
					listTop := (flyoutHeaderH + flyoutListPadTop) * f.scale
					pitch := flyoutRowPitch * f.scale
					target := int((y - listTop + f.scrollY) / pitch)
					if target < 0 {
						target = 0
					}
					if target >= len(devices) {
						target = len(devices) - 1
					}
					if target != f.dragTarget {
						f.dragTarget = target
						procInvalidateRect.Call(hwnd, 0, 0)
					}
				}
			}
			return 0
		}

		id := f.hitTest(x, y)
		if id != f.hoverID {
			f.hoverID = id
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmMouseLeave:
		f.tracking = false
		if f.hoverID != "" {
			f.hoverID = ""
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case wmSetCursor:
		if f.hoverID != "" {
			cur, _, _ := procLoadCursorW.Call(0, idcHand)
			procSetCursor.Call(cur)
			return 1
		}
	case wmLButtonDown:
		x := float32(int16(lParam & 0xFFFF))
		y := float32(int16((lParam >> 16) & 0xFFFF))
		id := f.hitTest(x, y)
		if strings.HasPrefix(id, "row:") {
			var idx int
			if _, err := fmt.Sscanf(id, "row:%d", &idx); err == nil {
				f.dragRow = idx
				f.dragTarget = idx
				f.dragStartY = y
				f.dragMoved = false
				procSetCapture.Call(hwnd)
			}
		}
		return 0
	case wmLButtonUp:
		if f.dragRow >= 0 {
			procReleaseCapture.Call()
			from := f.dragRow
			to := f.dragTarget
			moved := f.dragMoved
			f.dragRow = -1
			f.dragTarget = -1
			f.dragMoved = false
			if moved {
				if from != to {
					f.mgr.Reorder(from, to)
				}
				procInvalidateRect.Call(hwnd, 0, 0)
				return 0
			}
		}
		x := float32(int16(lParam & 0xFFFF))
		y := float32(int16((lParam >> 16) & 0xFFFF))
		id := f.hitTest(x, y)
		if id != "" {
			f.handleClick(id)
		}
		return 0
	case wmRButtonUp:
		x := float32(int16(lParam & 0xFFFF))
		y := float32(int16((lParam >> 16) & 0xFFFF))
		id := f.hitTest(x, y)
		if strings.HasPrefix(id, "row:") {
			var idx int
			if _, err := fmt.Sscanf(id, "row:%d", &idx); err == nil {
				f.showDeviceRowMenu(idx)
			}
		}
		return 0
	case wmMouseWheel:
		if f.maxScrollY > 0 {
			delta := int16((wParam >> 16) & 0xFFFF)
			f.scrollY -= float32(delta) * 0.35 * f.scale
			if f.scrollY < 0 {
				f.scrollY = 0
			}
			if f.scrollY > f.maxScrollY {
				f.scrollY = f.maxScrollY
			}
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}
