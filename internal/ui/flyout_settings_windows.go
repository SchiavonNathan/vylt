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

const settingsLogicalHeight = 596

var (
	pollSteps    = []int{5, 10, 15, 30, 60}
	offlineSteps = []int{0, 5, 15, 30, 60}
)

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

// renderSettingsToCanvas draws Vylt's native, distraction-free in-panel Settings screen.
func (f *Flyout) renderSettingsToCanvas(c *canvas, cfg config.Config, autoOn bool, hiddenCount int, lightTheme bool) {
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

	// === HEADER (48px): < Settings ===
	headerH := flyoutHeaderH * s
	backR := rectF{X: padX - 6*s, Y: 9 * s, W: 164 * s, H: 30 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "cfg:back", R: backR})

	arrowCol := pal.muted
	if f.hoverID == "cfg:back" {
		c.FillRoundedRect(backR.X, backR.Y, backR.W, backR.H, 6*s, pal.hoverBg)
		arrowCol = pal.fg
	}
	ax := padX + 4*s
	ay := headerH / 2
	c.DrawLine(ax+4*s, ay-4.5*s, ax, ay, 1.5*s, arrowCol)
	c.DrawLine(ax, ay, ax+4*s, ay+4.5*s, 1.5*s, arrowCol)

	c.DrawTextFace("Segoe UI", tr.SettingsTitle, padX+16*s, 0, 160*s, headerH, 14.5*s, fwSemibold, pal.fg, dtLeft)
	c.FillRect(padX, headerH-1, w-padX*2, 1, pal.hairline)

	// === SETTINGS ROWS ===
	rowH := 32 * s
	curY := headerH + 6*s

	drawToggleRow := func(id, label string, on bool) {
		r := rectF{X: 8 * s, Y: curY, W: w - 16*s, H: rowH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: id, R: r})
		if f.hoverID == id {
			c.FillRoundedRect(r.X, r.Y+1*s, r.W, r.H-2*s, 6*s, pal.hoverBg)
		}
		c.DrawTextFace("Segoe UI", label, padX, curY, w-padX*2-42*s, rowH, 12.8*s, fwRegular, pal.fg, dtLeft)
		f.drawMinimalSwitch(c, w-padX-30*s, curY+(rowH-16*s)/2, 30*s, 16*s, on, pal)
		curY += rowH
	}

	drawStepperRow := func(decID, incID, label, valTxt string, dimmed bool) {
		labelCol := pal.fg
		valCol := pal.fg
		if dimmed {
			labelCol = pal.muted
			valCol = pal.muted
		}
		c.DrawTextFace("Segoe UI", label, padX, curY, w-padX*2-96*s, rowH, 12.8*s, fwRegular, labelCol, dtLeft)

		btnW := 22 * s
		valW := 44 * s
		incR := rectF{X: w - padX - btnW, Y: curY + (rowH-22*s)/2, W: btnW, H: 22 * s}
		valX := incR.X - valW
		decR := rectF{X: valX - btnW, Y: incR.Y, W: btnW, H: 22 * s}

		f.hitAreas = append(f.hitAreas,
			hitArea{ID: decID, R: decR},
			hitArea{ID: incID, R: incR},
		)

		decBg := pal.cardBg
		if f.hoverID == decID {
			decBg = pal.hoverBg
		}
		incBg := pal.cardBg
		if f.hoverID == incID {
			incBg = pal.hoverBg
		}

		c.FillRoundedRect(decR.X, decR.Y, decR.W, decR.H, 5*s, decBg)
		c.StrokeRoundedRect(decR.X, decR.Y, decR.W, decR.H, 5*s, 1*s, pal.cardBorder)
		c.DrawTextFace("Segoe UI", "−", decR.X, decR.Y-0.5*s, decR.W, decR.H, 13*s, fwSemibold, pal.fg, dtCenter)

		c.DrawTextFace("Segoe UI", valTxt, valX, curY, valW, rowH, 12.2*s, fwSemibold, valCol, dtCenter)

		c.FillRoundedRect(incR.X, incR.Y, incR.W, incR.H, 5*s, incBg)
		c.StrokeRoundedRect(incR.X, incR.Y, incR.W, incR.H, 5*s, 1*s, pal.cardBorder)
		c.DrawTextFace("Segoe UI", "+", incR.X, incR.Y-0.5*s, incR.W, incR.H, 13*s, fwSemibold, pal.fg, dtCenter)

		curY += rowH
	}

	drawActionRow := func(id, label, actionTxt string, enabled bool) {
		if enabled {
			r := rectF{X: 8 * s, Y: curY, W: w - 16*s, H: rowH}
			f.hitAreas = append(f.hitAreas, hitArea{ID: id, R: r})
			if f.hoverID == id {
				c.FillRoundedRect(r.X, r.Y+1*s, r.W, r.H-2*s, 6*s, pal.hoverBg)
			}
		}
		c.DrawTextFace("Segoe UI", label, padX, curY, w-padX*2-96*s, rowH, 12.8*s, fwRegular, pal.fg, dtLeft)
		actCol := pal.faint
		if enabled {
			actCol = pal.accent
		}
		c.DrawTextFace("Segoe UI", actionTxt, w-padX-96*s, curY, 96*s, rowH, 12*s, fwSemibold, actCol, dtRight)
		curY += rowH
	}

	// Group 1: Taskbar & Display
	drawToggleRow("cfg:bar", tr.TaskbarBar, cfg.TaskbarWidget)
	drawToggleRow("cfg:compact", tr.UltraCompactMode, cfg.TaskbarCompact)
	drawActionRow("cfg:resetbar", tr.BarPosition, tr.Reset, cfg.TaskbarWidgetX >= 0)

	c.FillRect(padX, curY+2*s, w-padX*2, 1, pal.hairline)
	curY += 6 * s

	// Group 2: Notifications
	drawToggleRow("cfg:lowalert", tr.LowBattAlert, cfg.LowBatteryAlert)
	drawStepperRow("cfg:lowdec", "cfg:lowinc", tr.AlertThreshold, fmt.Sprintf("%d%%", cfg.LowBatteryPercent), !cfg.LowBatteryAlert)
	drawToggleRow("cfg:fullalert", tr.FullChargeAlert, cfg.FullChargeAlert)

	c.FillRect(padX, curY+2*s, w-padX*2, 1, pal.hairline)
	curY += 6 * s

	// Group 3: Polling, Language & System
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
	if f.updateChecking {
		updTxt = tr.CheckingUpdates
	} else if f.updateRelease != nil {
		updTxt = fmt.Sprintf(tr.UpdateAvailFmt, f.updateRelease.TagName)
	} else if f.updateChecked {
		updTxt = tr.UpToDate
	}
	drawActionRow("cfg:checkupd", tr.Updates, updTxt, !f.updateChecking)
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

	// === FOOTER (44px): Open JSON | Back ===
	footerH := flyoutFooterH * s
	footY := h - footerH
	c.FillRect(0, footY, w, footerH, pal.bg)
	c.FillRect(padX, footY, w-padX*2, 1, pal.hairline)

	jsonR := rectF{X: padX - 6*s, Y: footY + 7*s, W: 92 * s, H: 30 * s}
	doneR := rectF{X: w - padX - 54*s, Y: footY + 7*s, W: 60 * s, H: 30 * s}
	f.hitAreas = append(f.hitAreas,
		hitArea{ID: "cfg:json", R: jsonR},
		hitArea{ID: "cfg:back", R: doneR},
	)

	jsonCol := pal.muted
	if f.hoverID == "cfg:json" {
		c.FillRoundedRect(jsonR.X, jsonR.Y, jsonR.W, jsonR.H, 6*s, pal.hoverBg)
		jsonCol = pal.fg
	}
	c.DrawTextFace("Segoe UI", tr.OpenJSON, padX, jsonR.Y, jsonR.W-12*s, jsonR.H, 12*s, fwRegular, jsonCol, dtLeft)

	doneCol := pal.muted
	if f.hoverID == "cfg:back" {
		c.FillRoundedRect(doneR.X, doneR.Y, doneR.W, doneR.H, 6*s, pal.hoverBg)
		doneCol = pal.fg
	}
	c.DrawTextFace("Segoe UI", tr.Back, doneR.X, doneR.Y, doneR.W-6*s, doneR.H, 12*s, fwSemibold, doneCol, dtRight)
}

func (f *Flyout) drawMinimalSwitch(c *canvas, x, y, w, h float32, on bool, pal uiPalette) {
	s := f.scale
	track := pal.track
	knob := pal.muted
	if on {
		track = pal.accent
		knob = rgb(255, 255, 255)
	}
	c.FillRoundedRect(x, y, w, h, h/2, track)
	r := (h - 4*s) / 2
	if on {
		c.FillCircle(x+w-r-2*s, y+h/2, r, knob)
	} else {
		c.FillCircle(x+r+2*s, y+h/2, r, knob)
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
		if f.updateRelease != nil && f.updateRelease.HTMLURL != "" {
			openConfigFile(f.updateRelease.HTMLURL)
			return true
		}
		if f.onCheckUpdate != nil {
			f.onCheckUpdate()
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
