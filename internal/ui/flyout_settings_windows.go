//go:build windows

package ui

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"

	"vylt/internal/autostart"
	"vylt/internal/config"
	"vylt/internal/i18n"
	"vylt/internal/installer"
)

const settingsLogicalHeight = 708

var (
	pollSteps    = []int{5, 10, 15, 30, 60}
	offlineSteps = []int{0, 5, 15, 30, 60}
)

func nextThemePref(cur string) string {
	switch strings.ToLower(strings.TrimSpace(cur)) {
	case "dark":
		return "light"
	case "light":
		return "auto"
	default:
		return "dark"
	}
}

func themeDisplay(pref string) string {
	tr := i18n.T()
	switch strings.ToLower(strings.TrimSpace(pref)) {
	case "dark":
		return tr.ThemeDark
	case "light":
		return tr.ThemeLight
	default:
		return tr.ThemeAuto
	}
}

func nextMonitorPref(cur string, count int) string {
	cur = strings.ToLower(strings.TrimSpace(cur))
	if count <= 1 {
		if cur == "all" {
			return "primary"
		}
		return "all"
	}
	// Cycle: primary -> all -> monitor:2 -> ... -> monitor:N -> primary
	if cur == "" || cur == "primary" {
		return "all"
	}
	if cur == "all" {
		return "monitor:2"
	}
	var idx int
	if _, err := fmt.Sscanf(cur, "monitor:%d", &idx); err == nil {
		if idx < count {
			return fmt.Sprintf("monitor:%d", idx+1)
		}
	}
	return "primary"
}

func monitorDisplay(pref string) string {
	tr := i18n.T()
	p := strings.ToLower(strings.TrimSpace(pref))
	switch p {
	case "", "primary":
		return tr.MonitorPrimary
	case "all":
		return tr.MonitorAll
	default:
		var idx int
		if _, err := fmt.Sscanf(p, "monitor:%d", &idx); err == nil && idx >= 1 {
			return fmt.Sprintf(tr.MonitorNumFmt, idx)
		}
		return tr.MonitorPrimary
	}
}

func nextInSteps(cur int, steps []int, delta int) int {
	idx := 0
	bestDist := 1 << 30
	for i, v := range steps {
		d := v - cur
		if d < 0 {
			d = -d
		}
		if d < bestDist {
			bestDist = d
			idx = i
		}
	}
	idx += delta
	if idx < 0 {
		idx = 0
	}
	if idx >= len(steps) {
		idx = len(steps) - 1
	}
	return steps[idx]
}

func nextLanguagePref(cur string) string {
	switch strings.ToLower(strings.TrimSpace(cur)) {
	case "pt", "pt-br":
		return "en"
	case "en", "en-us":
		return "auto"
	default:
		return "pt"
	}
}

// renderSettingsToCanvas draws Vylt's native Windows 11 WinUI 3–style Settings view:
// real Acrylic surface, grouped section titles, authentic Windows 11 switches, and Quick Settings footer.
func (f *Flyout) renderSettingsToCanvas(c *canvas, cfg config.Config, autoOn bool, hiddenCount int, lightTheme bool) {
	s := f.scale
	if s <= 0 {
		s = 1.0
	}
	w := float32(c.w)
	h := float32(c.h)
	f.hitAreas = f.hitAreas[:0]

	pal := flyoutPalette(lightTheme, f.acrylicEnabled)
	tr := i18n.T()
	c.Clear(pal.bg)

	padX := 16 * s

	// === GROUPED SETTINGS ROWS (scrollable when viewport is constrained) ===
	headerH := flyoutHeaderH * s
	footerH := flyoutFooterH * s
	footY := h - footerH
	rowH := 29 * s
	secH := 21 * s
	curY := headerH + 6*s - f.scrollY

	inViewport := func(y, rh float32) bool {
		return y+rh >= headerH && y <= footY
	}

	drawSectionHeader := func(title string) {
		if inViewport(curY, secH) {
			c.DrawUIText(title, padX, curY+2*s, w-padX*2, secH-2*s, 11*s, fwSemibold, pal.muted, dtLeft)
		}
		curY += secH
	}

	drawToggleRow := func(id, label string, on bool) {
		if inViewport(curY, rowH) {
			r := rectF{X: 8 * s, Y: curY, W: w - 16*s, H: rowH}
			f.hitAreas = append(f.hitAreas, hitArea{ID: id, R: r})
			if f.hoverID == id {
				c.FillRoundedRect(r.X, r.Y+1*s, r.W, r.H-2*s, 5*s, pal.hoverBg)
			}
			c.DrawUIText(label, padX, curY, w-padX*2-46*s, rowH, 12.2*s, fwRegular, pal.fg, dtLeft)
			f.drawWin11Switch(c, w-padX-34*s, curY+(rowH-18*s)/2, 34*s, 18*s, on, f.hoverID == id, pal)
		}
		curY += rowH
	}

	drawStepperRow := func(decID, incID, label, valTxt string, dimmed bool) {
		if inViewport(curY, rowH) {
			labelCol := pal.fg
			valCol := pal.fg
			if dimmed {
				labelCol = pal.muted
				valCol = pal.muted
			}
			c.DrawUIText(label, padX, curY, w-padX*2-96*s, rowH, 12.2*s, fwRegular, labelCol, dtLeft)

			btnW := 22 * s
			valW := 42 * s
			incR := rectF{X: w - padX - btnW, Y: curY + (rowH-22*s)/2, W: btnW, H: 22 * s}
			valX := incR.X - valW
			decR := rectF{X: valX - btnW, Y: incR.Y, W: btnW, H: 22 * s}

			f.hitAreas = append(f.hitAreas,
				hitArea{ID: decID, R: decR},
				hitArea{ID: incID, R: incR},
			)

			decBg := pal.subtleBtnBg
			if f.hoverID == decID {
				decBg = pal.hoverBg
			}
			incBg := pal.subtleBtnBg
			if f.hoverID == incID {
				incBg = pal.hoverBg
			}

			c.FillRoundedRect(decR.X, decR.Y, decR.W, decR.H, 4*s, decBg)
			c.DrawUIText("−", decR.X, decR.Y-0.5*s, decR.W, decR.H, 12.5*s, fwSemibold, pal.fg, dtCenter)

			c.DrawUIText(valTxt, valX, curY, valW, rowH, 12*s, fwSemibold, valCol, dtCenter)

			c.FillRoundedRect(incR.X, incR.Y, incR.W, incR.H, 4*s, incBg)
			c.DrawUIText("+", incR.X, incR.Y-0.5*s, incR.W, incR.H, 12.5*s, fwSemibold, pal.fg, dtCenter)
		}
		curY += rowH
	}

	drawActionRow := func(id, label, actionTxt string, enabled bool) {
		if inViewport(curY, rowH) {
			if enabled {
				r := rectF{X: 8 * s, Y: curY, W: w - 16*s, H: rowH}
				f.hitAreas = append(f.hitAreas, hitArea{ID: id, R: r})
				if f.hoverID == id {
					c.FillRoundedRect(r.X, r.Y+1*s, r.W, r.H-2*s, 5*s, pal.hoverBg)
				}
			}
			c.DrawUIText(label, padX, curY, w-padX*2-104*s, rowH, 12.2*s, fwRegular, pal.fg, dtLeft)
			actCol := pal.faint
			if enabled {
				actCol = pal.accent
			}
			c.DrawUIText(actionTxt, w-padX-104*s, curY, 104*s, rowH, 12*s, fwSemibold, actCol, dtRight)
		}
		curY += rowH
	}

	// Group 1: Taskbar
	drawSectionHeader(tr.SecTaskbar)
	drawToggleRow("cfg:bar", tr.TaskbarBar, cfg.TaskbarWidget)
	drawToggleRow("cfg:compact", tr.UltraCompactMode, cfg.TaskbarCompact)
	drawActionRow("cfg:monitor", tr.TaskbarMonitor, monitorDisplay(cfg.TaskbarMonitor), cfg.TaskbarWidget)
	drawActionRow("cfg:resetbar", tr.BarPosition, tr.Reset, cfg.TaskbarWidgetX >= 0)

	curY += 4 * s
	if inViewport(curY, 1) {
		c.FillRect(padX, curY, w-padX*2, 1, pal.hairline)
	}
	curY += 5 * s

	// Group 2: Notifications
	drawSectionHeader(tr.SecNotifications)
	drawToggleRow("cfg:lowalert", tr.LowBattAlert, cfg.LowBatteryAlert)
	drawStepperRow("cfg:lowdec", "cfg:lowinc", tr.AlertThreshold, fmt.Sprintf("%d%%", cfg.LowBatteryPercent), !cfg.LowBatteryAlert)
	drawToggleRow("cfg:fullalert", tr.FullChargeAlert, cfg.FullChargeAlert)
	drawToggleRow("cfg:gamemode", tr.GameModeSilence, cfg.GameModeSilence)

	curY += 4 * s
	if inViewport(curY, 1) {
		c.FillRect(padX, curY, w-padX*2, 1, pal.hairline)
	}
	curY += 5 * s

	// Group 3: System
	drawSectionHeader(tr.SecSystem)
	drawStepperRow("cfg:polldec", "cfg:pollinc", tr.PollInterval, fmt.Sprintf("%ds", cfg.PollIntervalSec), false)
	offTxt := "Off"
	if cfg.AutoHideOfflineMin > 0 {
		offTxt = fmt.Sprintf("%dm", cfg.AutoHideOfflineMin)
	}
	drawStepperRow("cfg:offdec", "cfg:offinc", tr.HideOfflineAfter, offTxt, cfg.AutoHideOfflineMin == 0)
	drawToggleRow("cfg:sysbatt", tr.LaptopBattery, cfg.ShowSystemBattery)
	drawToggleRow("cfg:autostart", tr.StartWithWindows, autoOn)
	drawToggleRow("cfg:autoupd", tr.AutoUpdates, cfg.AutoCheckUpdates)

	updTxt := tr.CheckUpdates
	updEnabled := true
	switch f.updatePhase {
	case "checking":
		updTxt = tr.CheckingUpdates
		updEnabled = false
	case "downloading":
		updTxt = fmt.Sprintf(tr.UpdateDownloadFmt, f.updateProgress)
		updEnabled = false
	case "installing":
		updTxt = tr.UpdateInstalling
		updEnabled = false
	case "error":
		updTxt = tr.UpdateFailed
		updEnabled = true
	default:
		if f.updateChecking {
			updTxt = tr.CheckingUpdates
			updEnabled = false
		} else if f.updateRelease != nil {
			updTxt = fmt.Sprintf(tr.UpdateAvailFmt, f.updateRelease.TagName)
		} else if f.updateChecked {
			updTxt = tr.UpToDate
		}
	}
	drawActionRow("cfg:checkupd", tr.Updates, updTxt, updEnabled)
	drawActionRow("cfg:theme", tr.ThemeLabel, themeDisplay(cfg.Theme), true)
	drawActionRow("cfg:lang", tr.Language, i18n.LangDisplay(cfg.Language), true)

	hiddenTxt := tr.None
	if hiddenCount > 0 {
		hiddenTxt = fmt.Sprintf(tr.RestoreCount, hiddenCount)
	}
	drawActionRow("cfg:unhide", tr.HiddenDevices, hiddenTxt, hiddenCount > 0)

	installTxt := tr.InstallOnPC
	installID := "cfg:install"
	if installer.IsInstalled() {
		if installer.IsRunningFromInstallDir() {
			installTxt = tr.Uninstall
			installID = "cfg:uninstall"
		} else {
			installTxt = tr.Update
		}
	}
	drawActionRow(installID, tr.Installation, installTxt, true)

	// === COMPACT HEADER (42px, painted last to cleanly clip scrolled rows) ===
	c.ClearRect(0, 0, w, headerH, pal.bg)
	backR := rectF{X: padX - 6*s, Y: (headerH - 28*s) / 2, W: 164 * s, H: 28 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "cfg:back", R: backR})

	arrowCol := pal.muted
	if f.hoverID == "cfg:back" {
		c.FillRoundedRect(backR.X, backR.Y, backR.W, backR.H, 5*s, pal.hoverBg)
		arrowCol = pal.fg
	}
	if !c.DrawFluentGlyph(glyphBack, padX-2*s, backR.Y, 16*s, backR.H, 12.5*s, arrowCol) {
		ax := padX + 3*s
		ay := headerH / 2
		c.DrawLine(ax+4*s, ay-4*s, ax, ay, 1.4*s, arrowCol)
		c.DrawLine(ax, ay, ax+4*s, ay+4*s, 1.4*s, arrowCol)
	}
	c.DrawUIText(tr.SettingsTitle, padX+20*s, 0, 160*s, headerH, 13*s, fwSemibold, pal.fg, dtLeft)
	c.FillRect(0, headerH-1, w, 1, pal.hairline)

	// === QUICK SETTINGS FOOTER (44px): Open JSON | Back ===
	c.ClearRect(0, footY, w, footerH, pal.bg)
	c.FillRect(0, footY, w, footerH, pal.footerBg)
	c.FillRect(0, footY, w, 1, pal.hairline)

	jsonR := rectF{X: padX - 6*s, Y: footY + 7*s, W: 92 * s, H: 30 * s}
	doneR := rectF{X: w - padX - 54*s, Y: footY + 7*s, W: 60 * s, H: 30 * s}
	f.hitAreas = append(f.hitAreas,
		hitArea{ID: "cfg:json", R: jsonR},
		hitArea{ID: "cfg:back", R: doneR},
	)

	jsonCol := pal.muted
	if f.hoverID == "cfg:json" {
		c.FillRoundedRect(jsonR.X, jsonR.Y, jsonR.W, jsonR.H, 5*s, pal.hoverBg)
		jsonCol = pal.fg
	}
	c.DrawUIText(tr.OpenJSON, padX, jsonR.Y, jsonR.W-12*s, jsonR.H, 12*s, fwRegular, jsonCol, dtLeft)

	doneCol := pal.muted
	if f.hoverID == "cfg:back" {
		c.FillRoundedRect(doneR.X, doneR.Y, doneR.W, doneR.H, 5*s, pal.hoverBg)
		doneCol = pal.fg
	}
	c.DrawUIText(tr.Back, doneR.X, doneR.Y, doneR.W-6*s, doneR.H, 12*s, fwSemibold, doneCol, dtRight)
}

// drawWin11Switch renders an authentic Windows 11 ToggleSwitch:
// OFF = transparent pill with crisp 1px border + muted knob; ON = Windows Accent fill + high-contrast knob.
func (f *Flyout) drawWin11Switch(c *canvas, x, y, w, h float32, on, hovered bool, pal uiPalette) {
	s := f.scale
	knobR := (h - 7.5*s) / 2
	if hovered {
		knobR += 0.6 * s
	}
	if on {
		c.FillRoundedRect(x, y, w, h, h/2, pal.accent)
		c.FillCircle(x+w-knobR-3.8*s, y+h/2, knobR, pal.onAccent)
	} else {
		if hovered {
			c.FillRoundedRect(x, y, w, h, h/2, pal.subtleBtnBg)
		}
		c.StrokeRoundedRect(x, y, w, h, h/2, 1.1*s, pal.switchBorder)
		knobCol := pal.muted
		if hovered {
			knobCol = pal.fg
		}
		c.FillCircle(x+knobR+3.8*s, y+h/2, knobR, knobCol)
	}
}

func (f *Flyout) handleSettingsClick(id string) bool {
	c := f.cfg.Get()
	switch id {
	case "cfg:back":
		f.settingsMode = false
		f.scrollY = 0
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:bar":
		if f.onToggleWidget != nil {
			f.onToggleWidget()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:compact":
		_ = f.cfg.SetTaskbarCompact(!c.TaskbarCompact)
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:monitor":
		monCount := len(enumerateTaskbars())
		next := nextMonitorPref(c.TaskbarMonitor, monCount)
		_ = f.cfg.SetTaskbarMonitor(next)
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:resetbar":
		_ = f.cfg.SetTaskbarWidgetX(-1)
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:lowalert":
		_ = f.cfg.SetLowBatteryAlert(!c.LowBatteryAlert)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:lowdec":
		_ = f.cfg.SetLowBatteryPercent(c.LowBatteryPercent - 5)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:lowinc":
		_ = f.cfg.SetLowBatteryPercent(c.LowBatteryPercent + 5)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:fullalert":
		_ = f.cfg.SetFullChargeAlert(!c.FullChargeAlert)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:gamemode":
		_ = f.cfg.SetGameModeSilence(!c.GameModeSilence)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:polldec":
		_ = f.cfg.SetPollIntervalSec(nextInSteps(c.PollIntervalSec, pollSteps, -1))
		f.mgr.TriggerRefresh()
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:pollinc":
		_ = f.cfg.SetPollIntervalSec(nextInSteps(c.PollIntervalSec, pollSteps, +1))
		f.mgr.TriggerRefresh()
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:offdec":
		_ = f.cfg.SetAutoHideOfflineMin(nextInSteps(c.AutoHideOfflineMin, offlineSteps, -1))
		f.mgr.TriggerRefresh()
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:offinc":
		_ = f.cfg.SetAutoHideOfflineMin(nextInSteps(c.AutoHideOfflineMin, offlineSteps, +1))
		f.mgr.TriggerRefresh()
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:sysbatt":
		_ = f.cfg.SetShowSystemBattery(!c.ShowSystemBattery)
		f.mgr.TriggerRefresh()
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:autostart":
		_ = autostart.SetEnabled(!autostart.IsEnabled())
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:autoupd":
		_ = f.cfg.SetAutoCheckUpdates(!c.AutoCheckUpdates)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:checkupd":
		if f.updateRelease != nil {
			if f.updateRelease.CanApplyInApp() && f.onApplyUpdate != nil {
				f.onApplyUpdate()
				return true
			}
			if f.updateRelease.HTMLURL != "" {
				openConfigFile(f.updateRelease.HTMLURL)
				return true
			}
		}
		if f.onCheckUpdate != nil {
			f.onCheckUpdate()
		}
		return true
	case "cfg:theme":
		next := nextThemePref(c.Theme)
		_ = f.cfg.SetTheme(next)
		f.RefreshTheme()
		if f.onThemeChanged != nil {
			f.onThemeChanged()
		}
		return true
	case "cfg:lang":
		next := nextLanguagePref(c.Language)
		_ = f.cfg.SetLanguage(next)
		i18n.Apply(next)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:unhide":
		_ = f.cfg.UnhideAll()
		f.mgr.TriggerRefresh()
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:install":
		f.suppressHide = true
		err := installer.Install(false)
		f.suppressHide = false
		if err != nil {
			installer.ShowError(i18n.T().InstErrInstallTitle, err.Error())
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:uninstall":
		f.Hide()
		cmd := exec.Command(installer.TargetExePath(), "--uninstall")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = cmd.Start()
		if f.onQuit != nil {
			f.onQuit()
		}
		return true
	case "cfg:json":
		openConfigFile(f.cfg.Path())
		return true
	}
	return false
}
