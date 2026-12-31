//go:build windows

package ui

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"vylt/internal/appenv"
	"vylt/internal/autostart"
	"vylt/internal/battery"
	"vylt/internal/brand"
	"vylt/internal/config"
	"vylt/internal/hwmon"
	"vylt/internal/i18n"
	"vylt/internal/installer"
	"vylt/internal/updater"
)

const (
	settingsTabGeneral = 0
	settingsTabVisual  = 1
	settingsTabAlerts  = 2
	settingsTabSystem  = 3
	// settingsTabThemes is an alias for the unified Visual personalization tab.
	settingsTabThemes = settingsTabVisual

	settingsHeaderH      float32 = 44
	settingsTabsWrapH    float32 = 46
	settingsFooterH      float32 = 42
	settingsRowH         float32 = 40
	settingsSubRowH      float32 = 48
	settingsHiddenRowH   float32 = 54
	settingsSecTitleH    float32 = 22
	settingsSecGap       float32 = 12
	settingsNoteCardH    float32 = 54
	settingsUpdCardH     float32 = 58
	settingsThemeCardH  float32 = 52
	settingsThemeGap    float32 = 7
	settingsMaxLogicalH float32 = 548
)

var (
	pollSteps    = []int{5, 10, 15, 30, 60}
	hwPollSteps  = []int{1, 2, 3, 5}
	offlineSteps = []int{0, 5, 15, 30, 60}
)

func settingsDesiredHeight(tab int, hiddenView bool, hiddenCount int) (totalLogicalH float32, maxScrollLogical float32) {
	return settingsDesiredHeightForConfig(tab, hiddenView, hiddenCount, false)
}

func settingsDesiredHeightForConfig(tab int, hiddenView bool, hiddenCount int, devMode bool) (totalLogicalH float32, maxScrollLogical float32) {
	var bodyH float32
	if hiddenView {
		rows := hiddenCount
		if rows < 1 {
			rows = 1
		}
		// top pad(12) + secHeader(22) + card(54*rows) + gap(12) + note(54) + bot pad(14)
		bodyH = 12 + 22 + float32(rows)*settingsHiddenRowH + 12 + settingsNoteCardH + 14
		total := settingsHeaderH + bodyH + settingsFooterH
		maxH := float32(520)
		if total > maxH {
			return maxH, total - maxH
		}
		return total, 0
	}

	switch tab {
	case settingsTabVisual:
		// Sec1: Theme mode (Auto / Dark / Light) + Sec2: Transparent taskbar surface (Auto / Transparent / Glass + caption) + Sec3: Widget visuals (8 toggles)
		bodyH = (settingsSecTitleH + 34) +
			settingsSecGap + (settingsSecTitleH + 34 + 18) +
			settingsSecGap + (settingsSecTitleH + 8*settingsSubRowH) + 14
	case settingsTabAlerts:
		// Sec1: Battery alerts + Sec2: Focus & gaming + Sec3: Study & Focus (7 rows) + note + bot
		bodyH = (settingsSecTitleH + settingsSubRowH + settingsRowH + settingsSubRowH) +
			settingsSecGap + (settingsSecTitleH + settingsSubRowH) +
			settingsSecGap + (settingsSecTitleH + settingsSubRowH + 6*settingsRowH) +
			settingsSecGap + settingsNoteCardH + 14
	case settingsTabSystem:
		sec2Rows := float32(4)
		if appenv.IsStoreManaged() {
			sec2Rows = 3
		}
		devCardH := settingsSubRowH
		if devMode {
			devCardH += 3 * settingsRowH
		}
		// Sec1: Developer Mode + Sec2: Monitoring + Sec3: Devices/Updates + Sec4: Global Hotkeys (8 rows + hint) + Sec5: Version Card
		bodyH = (settingsSecTitleH + devCardH) +
			settingsSecGap + (settingsSecTitleH + 3*settingsRowH + settingsSubRowH) +
			settingsSecGap + (settingsSecTitleH + sec2Rows*settingsRowH) +
			settingsSecGap + (settingsSecTitleH + float32(len(hotkeySlotDefs))*settingsSubRowH + 22) +
			settingsSecGap + settingsUpdCardH + 14
	default: // settingsTabGeneral
		// Sec1: Battery + Sec2: Media + Sec3: Language + Sec4: Hardware (+ PawnIO standalone) + Sec5: Study
		hwCardH := settingsSubRowH + settingsSubRowH + settingsRowH + settingsRowH
		if !appenv.IsStoreManaged() {
			hwCardH += settingsSubRowH
		}
		bodyH = (settingsSecTitleH + 3*settingsRowH + settingsSubRowH) +
			settingsSecGap + (settingsSecTitleH + settingsSubRowH + settingsSubRowH + settingsRowH) +
			settingsSecGap + (settingsSecTitleH + settingsRowH) +
			settingsSecGap + (settingsSecTitleH + hwCardH) +
			settingsSecGap + (settingsSecTitleH + 3*settingsRowH) + 14
	}

	total := settingsHeaderH + settingsTabsWrapH + bodyH + settingsFooterH
	if total > settingsMaxLogicalH {
		return settingsMaxLogicalH, total - settingsMaxLogicalH
	}
	return total, 0
}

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

func formatUpdateError(kind updater.ErrorKind, isCheck bool) string {
	tr := i18n.T()
	switch kind {
	case updater.ErrKindNetwork:
		return tr.UpdateErrNetwork
	case updater.ErrKindRateLimit:
		return tr.UpdateErrRateLimit
	case updater.ErrKindChecksum:
		return tr.UpdateErrChecksum
	case updater.ErrKindPermission:
		return tr.UpdateErrPermission
	case updater.ErrKindServer:
		return tr.UpdateErrServer
	default:
		if isCheck {
			return tr.UpdateCheckFailed
		}
		return tr.UpdateFailed
	}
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

type segOption struct {
	ID    string
	Label string
}

func settingsSegColors(pal uiPalette) (trackBg, activeBg rgba) {
	if pal.light {
		return rgbaCol(15, 23, 42, 12), pal.pillActiveBg
	}
	return rgbaCol(255, 255, 255, 13), pal.pillActiveBg
}

func settingsAccentTint(pal uiPalette) (fillCol, strokeCol rgba) {
	if pal.light {
		return rgbaCol(2, 132, 199, 28), rgbaCol(2, 132, 199, 84)
	}
	return rgbaCol(56, 189, 248, 32), rgbaCol(56, 189, 248, 86)
}

// renderSettingsToCanvas draws Vylt's tabbed Settings view (Geral / Temas / Alertas / Sistema)
// or the dedicated per-device Hidden Devices management sub-screen.
func (f *Flyout) renderSettingsToCanvas(c *canvas, cfg config.Config, autoOn bool, hidden []battery.HiddenDeviceInfo, lightTheme bool) {
	s := f.scale
	if s <= 0 {
		s = 1.0
	}
	w := float32(c.w)
	h := float32(c.h)
	f.hitAreas = f.hitAreas[:0]
	f.settingsHiddenCache = hidden

	pal := flyoutPaletteForTheme(cfg.Theme, lightTheme, f.acrylicEnabled)
	tr := i18n.T()
	c.FillAmbientBackdrop(pal, nil, nil)

	if f.settingsHiddenView {
		f.renderHiddenDevicesToCanvas(c, hidden, pal, tr, s, w, h)
		return
	}

	padX := 16 * s
	headerH := settingsHeaderH * s
	tabsH := settingsTabsWrapH * s
	footerH := settingsFooterH * s
	footY := h - footerH
	contentTop := headerH + tabsH
	cardW := w - padX*2
	cardPadX := 13 * s
	segTrackBg, segActiveBg := settingsSegColors(pal)

	inViewport := func(y, rh float32) bool {
		return y+rh >= contentTop && y <= footY
	}

	addScrollHit := func(id string, r rectF) {
		y1 := r.Y
		y2 := r.Y + r.H
		if y1 < contentTop {
			y1 = contentTop
		}
		if y2 > footY {
			y2 = footY
		}
		if y2 > y1+1 {
			f.hitAreas = append(f.hitAreas, hitArea{ID: id, R: rectF{X: r.X, Y: y1, W: r.W, H: y2 - y1}})
		}
	}

	drawSectionTitle := func(y float32, title string) float32 {
		th := settingsSecTitleH * s
		if inViewport(y, th) {
			c.DrawUIText(title, padX+2*s, y, cardW-4*s, th-5*s, 10.8*s, fwSemibold, pal.muted, dtLeft)
		}
		return y + th
	}

	drawCardShell := func(y, ch float32) {
		if inViewport(y, ch) {
			c.FillElevatedCard(padX, y, cardW, ch, 15*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, pal.cardTopSheen, 1*s)
		}
	}

	drawCardDivider := func(y float32) {
		if inViewport(y, 1) {
			c.FillRect(padX+cardPadX, y, cardW-cardPadX*2, 1, pal.hairline)
		}
	}

	drawRowLabel := func(y, rh float32, label, sub string, maxW float32, dimmed bool) {
		lblCol := pal.fg
		subCol := pal.muted
		if dimmed {
			lblCol = pal.muted
			subCol = pal.faint
		}
		if sub == "" {
			c.DrawUIText(label, padX+cardPadX, y, maxW, rh, 12*s, fwMedium, lblCol, dtLeft)
		} else {
			c.DrawUIText(label, padX+cardPadX, y+7*s, maxW, 18*s, 12*s, fwMedium, lblCol, dtLeft)
			c.DrawUIText(sub, padX+cardPadX, y+25*s, maxW, 16*s, 10.3*s, fwRegular, subCol, dtLeft)
		}
	}

	drawToggleRow := func(y, rh float32, id, label, sub string, on bool) float32 {
		if inViewport(y, rh) {
			hitR := rectF{X: padX + 3*s, Y: y + 2*s, W: cardW - 6*s, H: rh - 4*s}
			addScrollHit(id, hitR)
			if f.hoverID == id {
				c.FillRoundedRect(hitR.X, hitR.Y, hitR.W, hitR.H, 9*s, pal.hoverBg)
			}
			drawRowLabel(y, rh, label, sub, cardW-cardPadX*2-48*s, false)
			f.drawWin11Switch(c, padX+cardW-cardPadX-34*s, y+(rh-18*s)/2, 34*s, 18*s, on, f.hoverID == id, pal)
		}
		return y + rh
	}

	drawStepperRow := func(y, rh float32, decID, incID, label, sub, valTxt string, decDisabled, incDisabled, rowDimmed bool) float32 {
		if inViewport(y, rh) {
			boxW := 92 * s
			boxH := 26 * s
			boxX := padX + cardW - cardPadX - boxW
			boxY := y + (rh-boxH)/2

			drawRowLabel(y, rh, label, sub, boxX-(padX+cardPadX)-8*s, rowDimmed)

			c.FillRoundedRect(boxX, boxY, boxW, boxH, 8*s, segTrackBg)
			c.StrokeRoundedRect(boxX, boxY, boxW, boxH, 8*s, 1*s, pal.cardBorder)

			btnSz := 22 * s
			decR := rectF{X: boxX + 2*s, Y: boxY + 2*s, W: btnSz, H: btnSz}
			incR := rectF{X: boxX + boxW - 2*s - btnSz, Y: boxY + 2*s, W: btnSz, H: btnSz}
			valX := decR.X + decR.W
			valW := incR.X - valX

			if !rowDimmed && !decDisabled {
				addScrollHit(decID, decR)
			}
			if !rowDimmed && !incDisabled {
				addScrollHit(incID, incR)
			}

			decFg := pal.fg
			if rowDimmed || decDisabled {
				decFg = pal.faint
			} else {
				bg := pal.subtleBtnBg
				if f.hoverID == decID {
					bg = pal.hoverBg
				}
				c.FillRoundedRect(decR.X, decR.Y, decR.W, decR.H, 6*s, bg)
			}
			c.DrawUIText("−", decR.X, decR.Y-0.5*s, decR.W, decR.H, 12.5*s, fwSemibold, decFg, dtCenter)

			valCol := pal.fg
			if rowDimmed {
				valCol = pal.muted
			}
			c.DrawUIText(valTxt, valX, boxY, valW, boxH, 11.5*s, fwSemibold, valCol, dtCenter)

			incFg := pal.fg
			if rowDimmed || incDisabled {
				incFg = pal.faint
			} else {
				bg := pal.subtleBtnBg
				if f.hoverID == incID {
					bg = pal.hoverBg
				}
				c.FillRoundedRect(incR.X, incR.Y, incR.W, incR.H, 6*s, bg)
			}
			c.DrawUIText("+", incR.X, incR.Y-0.5*s, incR.W, incR.H, 12.5*s, fwSemibold, incFg, dtCenter)
		}
		return y + rh
	}

	drawSegmentedRow := func(y, rh float32, label, sub string, opts []segOption, activeIdx int, enabled bool, totalW float32) float32 {
		if inViewport(y, rh) {
			boxH := 26 * s
			boxX := padX + cardW - cardPadX - totalW
			boxY := y + (rh-boxH)/2

			drawRowLabel(y, rh, label, sub, boxX-(padX+cardPadX)-8*s, !enabled)

			c.FillRoundedRect(boxX, boxY, totalW, boxH, boxH/2, segTrackBg)
			c.StrokeRoundedRect(boxX, boxY, totalW, boxH, boxH/2, 1*s, pal.cardBorder)

			pad := 2.5 * s
			gap := 2 * s
			n := float32(len(opts))
			pillW := (totalW - pad*2 - gap*(n-1)) / n
			pillH := boxH - pad*2

			for i, opt := range opts {
				pr := rectF{X: boxX + pad + float32(i)*(pillW+gap), Y: boxY + pad, W: pillW, H: pillH}
				if enabled {
					addScrollHit(opt.ID, pr)
				}
				active := i == activeIdx
				txtCol := pal.muted
				var weight int32 = fwMedium
				if !enabled {
					txtCol = pal.faint
				} else if active {
					c.FillRoundedRect(pr.X, pr.Y, pr.W, pr.H, pillH/2, segActiveBg)
					txtCol = pal.pillActiveFg
					weight = fwBold
				} else if f.hoverID == opt.ID {
					c.FillRoundedRect(pr.X, pr.Y, pr.W, pr.H, pillH/2, pal.hoverBg)
					txtCol = pal.fg
				}
				c.DrawUIText(opt.Label, pr.X, pr.Y, pr.W, pr.H, 10.6*s, weight, txtCol, dtCenter)
			}
		}
		return y + rh
	}

	drawActionPillRow := func(y, rh float32, id, label, sub, btnTxt string, btnW float32, enabled, accentTint, chevron bool) float32 {
		if inViewport(y, rh) {
			btnH := 25 * s
			btnR := rectF{X: padX + cardW - cardPadX - btnW, Y: y + (rh-btnH)/2, W: btnW, H: btnH}

			drawRowLabel(y, rh, label, sub, btnR.X-(padX+cardPadX)-8*s, false)

			if enabled {
				addScrollHit(id, btnR)
			}

			var bgCol, bdrCol, txtCol rgba
			var weight int32 = fwMedium
			if !enabled {
				bgCol = pal.subtleBtnBg
				bdrCol = pal.cardBorder
				txtCol = pal.faint
			} else if accentTint {
				bgCol, bdrCol = settingsAccentTint(pal)
				txtCol = pal.accent
				weight = fwSemibold
				if f.hoverID == id {
					bgCol = rgbaCol(pal.accent.R, pal.accent.G, pal.accent.B, 50)
				}
			} else {
				bgCol = pal.subtleBtnBg
				bdrCol = pal.cardBorder
				txtCol = pal.fg
				if f.hoverID == id {
					bgCol = pal.hoverBg
				}
			}

			c.FillRoundedRect(btnR.X, btnR.Y, btnR.W, btnR.H, 7*s, bgCol)
			c.StrokeRoundedRect(btnR.X, btnR.Y, btnR.W, btnR.H, 7*s, 1*s, bdrCol)

			if chevron && enabled {
				c.DrawUIText(btnTxt, btnR.X+6*s, btnR.Y, btnR.W-20*s, btnR.H, 10.8*s, weight, txtCol, dtCenter)
				cx := btnR.X + btnR.W - 11*s
				cy := btnR.Y + btnR.H/2
				c.DrawLine(cx-2*s, cy-3.2*s, cx+1.5*s, cy, 1.3*s, txtCol)
				c.DrawLine(cx+1.5*s, cy, cx-2*s, cy+3.2*s, 1.3*s, txtCol)
			} else {
				c.DrawUIText(btnTxt, btnR.X, btnR.Y, btnR.W, btnR.H, 10.8*s, weight, txtCol, dtCenter)
			}
		}
		return y + rh
	}

	drawNoteCard := func(y float32, text string) float32 {
		nh := settingsNoteCardH * s
		if inViewport(y, nh) {
			c.FillRoundedRect(padX, y, cardW, nh, 11*s, pal.cardBg)
			c.StrokeRoundedRect(padX, y, cardW, nh, 11*s, 1*s, pal.cardBorder)
			c.DrawUITextWrap(text, padX+12*s, y+10*s, cardW-24*s, nh-14*s, 10.5*s, fwRegular, pal.muted, dtLeft)
		}
		return y + nh
	}

	curY := contentTop - f.scrollY

	switch f.settingsTab {
	case settingsTabVisual:
		curTheme := normalizeThemeID(cfg.Theme)
		if curTheme == "" {
			curTheme = "auto"
		}

		// Section 1: Standard mode (Auto | Escuro | Claro)
		curY = drawSectionTitle(curY, tr.SecBaseMode)
		baseBarH := 34 * s
		if inViewport(curY, baseBarH) {
			c.FillRoundedRect(padX, curY, cardW, baseBarH, baseBarH/2, segTrackBg)
			c.StrokeRoundedRect(padX, curY, cardW, baseBarH, baseBarH/2, 1*s, pal.cardBorder)
			baseOpts := []segOption{
				{ID: "cfg:theme:auto", Label: tr.ThemeAuto},
				{ID: "cfg:theme:dark", Label: tr.ThemeDark},
				{ID: "cfg:theme:light", Label: tr.ThemeLight},
			}
			activeBase := -1
			switch curTheme {
			case "auto":
				activeBase = 0
			case "dark":
				activeBase = 1
			case "light":
				activeBase = 2
			}
			bPad := 3.5 * s
			bGap := 4 * s
			bW := (cardW - bPad*2 - bGap*2) / 3
			bH := baseBarH - bPad*2
			for i, opt := range baseOpts {
				pr := rectF{X: padX + bPad + float32(i)*(bW+bGap), Y: curY + bPad, W: bW, H: bH}
				addScrollHit(opt.ID, pr)
				txtCol := pal.muted
				var weight int32 = fwMedium
				if i == activeBase {
					c.FillRoundedRect(pr.X, pr.Y, pr.W, pr.H, bH/2, segActiveBg)
					txtCol = pal.pillActiveFg
					weight = fwBold
				} else if f.hoverID == opt.ID {
					c.FillRoundedRect(pr.X, pr.Y, pr.W, pr.H, bH/2, pal.hoverBg)
					txtCol = pal.fg
				}
				c.DrawUIText(opt.Label, pr.X, pr.Y, pr.W, pr.H, 11.2*s, weight, txtCol, dtCenter)
			}
		}
		curY += baseBarH + settingsSecGap*s

		// Section 2: Transparent taskbar surface (Auto | Transparent | Glass Pill)
		curY = drawSectionTitle(curY, tr.SecTaskbarStyle)
		tbStyle := config.NormalizeTaskbarStyle(cfg.TaskbarStyle)
		if inViewport(curY, baseBarH) {
			c.FillRoundedRect(padX, curY, cardW, baseBarH, baseBarH/2, segTrackBg)
			c.StrokeRoundedRect(padX, curY, cardW, baseBarH, baseBarH/2, 1*s, pal.cardBorder)
			tbOpts := []segOption{
				{ID: "cfg:tbstyle:auto", Label: tr.TaskbarStyleAuto},
				{ID: "cfg:tbstyle:transparent", Label: tr.TaskbarStyleClear},
				{ID: "cfg:tbstyle:glass", Label: tr.TaskbarStyleGlass},
			}
			activeTB := 0
			switch tbStyle {
			case "transparent":
				activeTB = 1
			case "glass":
				activeTB = 2
			}
			bPad := 3.5 * s
			bGap := 4 * s
			bW := (cardW - bPad*2 - bGap*2) / 3
			bH := baseBarH - bPad*2
			for i, opt := range tbOpts {
				pr := rectF{X: padX + bPad + float32(i)*(bW+bGap), Y: curY + bPad, W: bW, H: bH}
				addScrollHit(opt.ID, pr)
				txtCol := pal.muted
				var weight int32 = fwMedium
				if i == activeTB {
					c.FillRoundedRect(pr.X, pr.Y, pr.W, pr.H, bH/2, segActiveBg)
					txtCol = pal.pillActiveFg
					weight = fwBold
				} else if f.hoverID == opt.ID {
					c.FillRoundedRect(pr.X, pr.Y, pr.W, pr.H, bH/2, pal.hoverBg)
					txtCol = pal.fg
				}
				c.DrawUIText(opt.Label, pr.X, pr.Y, pr.W, pr.H, 10.8*s, weight, txtCol, dtCenter)
			}
		}
		curY += baseBarH
		if inViewport(curY, 18*s) {
			c.DrawUIText(tr.TaskbarStyleHint, padX+4*s, curY+3*s, cardW-8*s, 15*s, 9.8*s, fwRegular, pal.faint, dtLeft)
		}
		curY += 18*s + settingsSecGap*s

		// Section 3: Unified Widget Visual Styling
		curY = drawSectionTitle(curY, tr.SecWidgetsVisual)
		togH := 8 * settingsSubRowH * s
		drawCardShell(curY, togH)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:compact", tr.UltraCompactMode, tr.SubCompactMode, cfg.TaskbarCompact)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:vyltlogo", tr.TaskbarVyltLogo, tr.SubVyltLogo, !cfg.TaskbarHideLogo)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:brandbadge", tr.TaskbarBrandBadge, tr.SubBrandBadge, cfg.TaskbarBrandBadge)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:mediacompact", tr.MediaCompactLabel, tr.SubMediaCompact, cfg.MediaCompact)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:mediavinyl", tr.MediaVinylLabel, tr.SubMediaVinyl, cfg.MediaVinylMode)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:mediaaudiobatt", tr.MediaAudioBattLabel, tr.SubMediaAudioBatt, cfg.MediaAudioBattery)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:mediamicbadge", tr.MediaMicBadgeLabel, tr.SubMediaMicBadge, cfg.MediaShowMicBadge)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:hwcompact", tr.HwCompactLabel, tr.SubHwCompact, cfg.HardwareCompact)

	case settingsTabAlerts:
		// Section 1: Battery notifications
		curY = drawSectionTitle(curY, tr.SecBattAlerts)
		c1H := (settingsSubRowH + settingsRowH + settingsSubRowH) * s
		drawCardShell(curY, c1H)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:lowalert", tr.LowBattAlert, tr.SubLowBattAlert, cfg.LowBatteryAlert)
		drawCardDivider(curY)
		curY = drawStepperRow(curY, settingsRowH*s, "cfg:lowdec", "cfg:lowinc", tr.AlertThreshold, "",
			fmt.Sprintf("%d%%", cfg.LowBatteryPercent),
			cfg.LowBatteryPercent <= 5, cfg.LowBatteryPercent >= 50, !cfg.LowBatteryAlert)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:fullalert", tr.FullChargeAlert, tr.SubFullCharge, cfg.FullChargeAlert)

		curY += settingsSecGap * s

		// Section 2: Focus & gaming
		curY = drawSectionTitle(curY, tr.SecFocusGames)
		c2H := settingsSubRowH * s
		drawCardShell(curY, c2H)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:gamemode", tr.GameModeSilence, tr.SubGameMode, cfg.GameModeSilence)

		curY += settingsSecGap * s

		// Section 3: Study & Focus (Pomodoro)
		curY = drawSectionTitle(curY, tr.StudyTitle)
		c3H := (settingsSubRowH + 6*settingsRowH) * s
		drawCardShell(curY, c3H)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:studydnd", tr.StudyDNDLabel, tr.StudyDNDDesc, cfg.StudyDND)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsRowH*s, "cfg:studysound", tr.StudySoundLabel, "", cfg.StudySound)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsRowH*s, "cfg:studyautostart", tr.StudyAutoStartLabel, "", cfg.StudyAutoStart)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsRowH*s, "cfg:studymutemic", tr.StudyMuteMicLabel, "", cfg.StudyMuteMic)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsRowH*s, "cfg:studyautomedia", tr.StudyAutoMediaLabel, "", cfg.StudyAutoMedia)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsRowH*s, "cfg:studyducking", tr.StudyFocusDuckLabel, "", cfg.StudyFocusDucking)
		drawCardDivider(curY)
		curY = drawStepperRow(curY, settingsRowH*s, "cfg:studygoaldec", "cfg:studygoalinc", tr.StudyTodayGoal, "",
			fmt.Sprintf("%d", cfg.StudyDailyGoal),
			cfg.StudyDailyGoal <= 1, cfg.StudyDailyGoal >= 16, false)

		curY += settingsSecGap * s
		drawNoteCard(curY, tr.GameModeNote)

	case settingsTabSystem:
		// Section 1: Developer Mode & 5th GitHub island (front and center!)
		curY = drawSectionTitle(curY, tr.DevModeLabel)
		devCardH := settingsSubRowH * s
		if cfg.DevMode {
			devCardH += 3 * settingsRowH * s
		}
		drawCardShell(curY, devCardH)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:devmode", tr.DevModeLabel, tr.DevModeDesc, cfg.DevMode)
		if cfg.DevMode {
			drawCardDivider(curY)
			curY = drawToggleRow(curY, settingsRowH*s, "cfg:gh_widget", tr.GitHubWidgetLabel, "", cfg.GitHubWidget)
			drawCardDivider(curY)
			curY = drawToggleRow(curY, settingsRowH*s, "cfg:gh_compact", tr.UltraCompactMode, "", cfg.GitHubCompact)
			drawCardDivider(curY)
			hasCustomGHPos := cfg.GitHubWidgetX >= 0 || len(cfg.GitHubPeerX) > 0 || len(cfg.GitHubAnchors) > 0 || cfg.GitHubPosPreset != ""
			if f.cfg != nil && f.cfg.Path() != "" {
				hasCustomGHPos = f.cfg.HasCustomGitHubPos()
			}
			curY = drawActionPillRow(curY, settingsRowH*s, "cfg:gh_resetpos", tr.GitHubResetPos, "", tr.Reset, 74*s, hasCustomGHPos, false, false)
		}

		curY += settingsSecGap * s

		// Section 2: Monitoring
		curY = drawSectionTitle(curY, tr.SecMonitoring)
		c1H := (3*settingsRowH + settingsSubRowH) * s
		drawCardShell(curY, c1H)
		curY = drawStepperRow(curY, settingsRowH*s, "cfg:polldec", "cfg:pollinc", tr.PollInterval, "",
			fmt.Sprintf("%ds", cfg.PollIntervalSec),
			cfg.PollIntervalSec <= pollSteps[0], cfg.PollIntervalSec >= pollSteps[len(pollSteps)-1], false)
		drawCardDivider(curY)
		offTxt := tr.DisabledShort
		if cfg.AutoHideOfflineMin > 0 {
			offTxt = fmt.Sprintf("%dm", cfg.AutoHideOfflineMin)
		}
		curY = drawStepperRow(curY, settingsRowH*s, "cfg:offdec", "cfg:offinc", tr.HideOfflineAfter, "",
			offTxt,
			cfg.AutoHideOfflineMin <= offlineSteps[0], cfg.AutoHideOfflineMin >= offlineSteps[len(offlineSteps)-1], false)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsRowH*s, "cfg:sysbatt", tr.LaptopBattery, "", cfg.ShowSystemBattery)
		drawCardDivider(curY)

		autoStatus := autostart.CurrentStatus()
		if autoStatus == autostart.StatusEnabled {
			f.autostartErr = nil
		}
		autoSub, autoCanOpen := formatAutostartStatusMessage(autoStatus, f.autostartErr)
		if autoCanOpen && !autoOn {
			curY = drawActionPillRow(curY, settingsSubRowH*s, "cfg:openstartup", tr.StartWithWindows, autoSub, tr.AutostartOpenWin, 64*s, true, true, false)
		} else if autoSub != "" && !autoOn {
			// Policy/generic error: show amber warning subtitle right under the toggle
			rh := settingsSubRowH * s
			if inViewport(curY, rh) {
				hitR := rectF{X: padX + 3*s, Y: curY + 2*s, W: cardW - 6*s, H: rh - 4*s}
				addScrollHit("cfg:autostart", hitR)
				if f.hoverID == "cfg:autostart" {
					c.FillRoundedRect(hitR.X, hitR.Y, hitR.W, hitR.H, 9*s, pal.hoverBg)
				}
				maxW := cardW - cardPadX*2 - 48*s
				c.DrawUIText(tr.StartWithWindows, padX+cardPadX, curY+7*s, maxW, 18*s, 12*s, fwMedium, pal.fg, dtLeft)
				c.DrawUIText(autoSub, padX+cardPadX, curY+25*s, maxW, 16*s, 10.3*s, fwMedium, pal.caution, dtLeft)
				f.drawWin11Switch(c, padX+cardW-cardPadX-34*s, curY+(rh-18*s)/2, 34*s, 18*s, autoOn, f.hoverID == "cfg:autostart", pal)
			}
			curY += rh
		} else {
			curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:autostart", tr.StartWithWindows, "", autoOn)
		}

		curY += settingsSecGap * s

		storeManaged := appenv.IsStoreManaged()

		// Section 2: Devices (& updates when standalone)
		sec2Title := tr.SecDevicesUpd
		sec2Rows := float32(4)
		if storeManaged {
			sec2Title = tr.SecDevices
			sec2Rows = 3
		}
		curY = drawSectionTitle(curY, sec2Title)
		c2H := sec2Rows * settingsRowH * s
		drawCardShell(curY, c2H)
		hidTxt := tr.None
		if len(hidden) == 1 {
			hidTxt = tr.HiddenCountOne
		} else if len(hidden) > 1 {
			hidTxt = fmt.Sprintf(tr.HiddenCountFmt, len(hidden))
		}
		curY = drawActionPillRow(curY, settingsRowH*s, "cfg:openhidden", tr.HiddenDevices, "",
			hidTxt, 86*s, len(hidden) > 0, len(hidden) > 0, len(hidden) > 0)
		drawCardDivider(curY)
		curY = drawActionPillRow(curY, settingsRowH*s, "cfg:reportdevice", tr.ReportDeviceTitle, "",
			tr.ReportDeviceBtn, 74*s, true, true, false)
		drawCardDivider(curY)
		curY = drawActionPillRow(curY, settingsRowH*s, "cfg:exportmd", tr.DiagMarkdownTitle, "",
			tr.DiagMarkdownBtn, 74*s, true, false, false)
		if !storeManaged {
			drawCardDivider(curY)
			curY = drawToggleRow(curY, settingsRowH*s, "cfg:autoupd", tr.AutoUpdates, "", cfg.AutoCheckUpdates)
		}

		curY += settingsSecGap * s

		// Section 3: Global Hotkeys (Win32 RegisterHotKey)
		curY = drawSectionTitle(curY, tr.SecHotkeys)
		hkCardH := float32(len(hotkeySlotDefs)) * settingsSubRowH * s
		drawCardShell(curY, hkCardH)

		drawHotkeyRow := func(y float32, slot, label, sub, value string) float32 {
			rh := settingsSubRowH * s
			if inViewport(y, rh) {
				isRec := f.recordingHotkeySlot == slot
				var st HotkeySlotStatus
				if f.hotkeys != nil {
					st = f.hotkeys.Status(slot)
				}
				recID := "cfg:hk:" + slot
				clrID := "cfg:hkclear:" + slot

				hasVal := strings.TrimSpace(value) != ""
				showClear := hasVal && !isRec
				clrSz := 20 * s
				pillW := 86 * s
				if hasVal && !isRec {
					meas := c.MeasureUIText(value, 10.2*s, fwSemibold) + 18*s
					if meas > pillW {
						pillW = meas
					}
					if pillW > 118*s {
						pillW = 118 * s
					}
				}
				pillH := 24 * s
				rightEdge := padX + cardW - cardPadX
				if showClear {
					clrR := rectF{X: rightEdge - clrSz, Y: y + (rh-clrSz)/2, W: clrSz, H: clrSz}
					addScrollHit(clrID, clrR)
					if f.hoverID == clrID {
						c.FillRoundedRect(clrR.X, clrR.Y, clrR.W, clrR.H, 6*s, pal.hoverBg)
					}
					xCol := pal.faint
					if f.hoverID == clrID {
						xCol = pal.critical
					}
					c.DrawUIText("×", clrR.X, clrR.Y-0.5*s, clrR.W, clrR.H, 12.5*s, fwBold, xCol, dtCenter)
					rightEdge = clrR.X - 4*s
				}

				pillR := rectF{X: rightEdge - pillW, Y: y + (rh-pillH)/2, W: pillW, H: pillH}
				rowHitR := rectF{X: padX + 3*s, Y: y + 2*s, W: rightEdge - (padX + 3*s), H: rh - 4*s}
				addScrollHit(recID, rowHitR)
				if f.hoverID == recID && !isRec {
					c.FillRoundedRect(rowHitR.X, rowHitR.Y, rowHitR.W, rowHitR.H, 9*s, pal.hoverBg)
				}

				maxTxtW := pillR.X - (padX + cardPadX) - 8*s
				c.DrawUIText(label, padX+cardPadX, y+7*s, maxTxtW, 18*s, 12*s, fwMedium, pal.fg, dtLeft)
				subTxt := sub
				subCol := pal.muted
				if st.Conflict && hasVal && !isRec {
					subTxt = tr.HotkeyConflict
					subCol = pal.critical
				}
				c.DrawUIText(subTxt, padX+cardPadX, y+25*s, maxTxtW, 15*s, 10.2*s, fwRegular, subCol, dtLeft)

				pillTxt := tr.HotkeyUnset
				pillFg := pal.muted
				pillBg := pal.subtleBtnBg
				pillBdr := pal.cardBorder
				if isRec {
					pillTxt = tr.HotkeyPressKeys
					pillBg, pillBdr = settingsAccentTint(pal)
					pillFg = pal.accent
				} else if hasVal {
					pillTxt = value
					if st.Conflict {
						pillBg = rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 24)
						pillBdr = rgbaCol(pal.critical.R, pal.critical.G, pal.critical.B, 118)
						pillFg = pal.critical
					} else {
						pillBg, pillBdr = settingsAccentTint(pal)
						pillFg = pal.accent
					}
				} else if f.hoverID == recID {
					pillBg = pal.hoverBg
					pillFg = pal.fg
				}
				c.FillRoundedRect(pillR.X, pillR.Y, pillR.W, pillR.H, 7*s, pillBg)
				c.StrokeRoundedRect(pillR.X, pillR.Y, pillR.W, pillR.H, 7*s, 1*s, pillBdr)
				c.DrawUIText(pillTxt, pillR.X+4*s, pillR.Y, pillR.W-8*s, pillR.H, 10.2*s, fwSemibold, pillFg, dtCenter)
			}
			return y + rh
		}

		curY = drawHotkeyRow(curY, hotkeySlotMicMute, tr.HotkeyMicMuteLabel, tr.SubHotkeyMicMute, cfg.HotkeyMicMute)
		drawCardDivider(curY)
		curY = drawHotkeyRow(curY, hotkeySlotCycleOutput, tr.HotkeyCycleOutLabel, tr.SubHotkeyCycleOut, cfg.HotkeyCycleOutput)
		drawCardDivider(curY)
		curY = drawHotkeyRow(curY, hotkeySlotCycleInput, tr.HotkeyCycleInLabel, tr.SubHotkeyCycleIn, cfg.HotkeyCycleInput)
		drawCardDivider(curY)
		curY = drawHotkeyRow(curY, hotkeySlotOpenMedia, tr.HotkeyOpenMediaLabel, tr.SubHotkeyOpenMedia, cfg.HotkeyOpenMedia)
		drawCardDivider(curY)
		curY = drawHotkeyRow(curY, hotkeySlotPomodoro, tr.HotkeyPomodoroLabel, tr.StudyTitle, cfg.HotkeyPomodoro)
		drawCardDivider(curY)
		curY = drawHotkeyRow(curY, hotkeySlotOpenStudy, tr.HotkeyOpenStudyLabel, tr.StudyTitle, cfg.HotkeyOpenStudy)
		drawCardDivider(curY)
		curY = drawHotkeyRow(curY, hotkeySlotStudyDND, tr.HotkeyStudyDNDLabel, tr.StudyDNDDesc, cfg.HotkeyStudyDND)
		drawCardDivider(curY)
		curY = drawHotkeyRow(curY, hotkeySlotCycleProfile, tr.HotkeyCycleProfileLabel, tr.ProfileSubmenu, cfg.HotkeyCycleProfile)

		if inViewport(curY+4*s, 18*s) {
			c.DrawUIText(tr.HotkeyHint, padX+4*s, curY+5*s, cardW-8*s, 16*s, 9.8*s, fwRegular, pal.faint, dtLeft)
		}
		curY += 22 * s

		curY += settingsSecGap * s

		// Section 4: Version & Update Bento Card
		uh := settingsUpdCardH * s
		if inViewport(curY, uh) {
			if storeManaged {
				// Microsoft Store / MSIX build: updates & install/uninstall are managed exclusively by the Store.
				c.FillRoundedRect(padX, curY, cardW, uh, 14*s, pal.cardBg)
				c.StrokeRoundedRect(padX, curY, cardW, uh, 14*s, 1*s, pal.cardBorder)

				badgeW := 58 * s
				badgeH := 24 * s
				badgeR := rectF{X: padX + cardW - cardPadX - badgeW, Y: curY + (uh-badgeH)/2, W: badgeW, H: badgeH}
				bgCol, bdrCol := settingsAccentTint(pal)
				c.FillRoundedRect(badgeR.X, badgeR.Y, badgeR.W, badgeR.H, 7*s, bgCol)
				c.StrokeRoundedRect(badgeR.X, badgeR.Y, badgeR.W, badgeR.H, 7*s, 1*s, bdrCol)
				c.DrawUIText(tr.StoreBadge, badgeR.X, badgeR.Y, badgeR.W, badgeR.H, 10.5*s, fwSemibold, pal.accent, dtCenter)

				// Bento-Bot in About / Store version card
				botSz := 30 * s
				botX := padX + cardPadX
				botY := curY + (uh-botSz)/2
				addScrollHit("mascot:about", rectF{X: botX - 2*s, Y: botY - 2*s, W: botSz + 4*s, H: botSz + 4*s})
				aboutMood := brand.MoodDefault
				if f.hoverID == "mascot:about" {
					aboutMood = brand.MoodHover
				}
				c.DrawBentoBotFrame(botX, botY, botSz, aboutMood, f.mascotAnimFrame(aboutMood))

				textX := botX + botSz + 10*s
				textMaxW := badgeR.X - textX - 8*s
				verTitle := "Vylt v" + updater.CurrentVersion
				c.DrawUIText(verTitle, textX, curY+11*s, textMaxW, 18*s, 12*s, fwSemibold, pal.fg, dtLeft)
				c.DrawUIText(tr.StoreManagedSub, textX, curY+30*s, textMaxW, 16*s, 10.2*s, fwMedium, pal.muted, dtLeft)
			} else {
				hasUpdate := f.updateRelease != nil
				bdrCol := pal.cardBorder
				if f.updatePhase == "error" {
					bdrCol = rgbaCol(pal.caution.R, pal.caution.G, pal.caution.B, 110)
				} else if hasUpdate {
					_, bdrCol = settingsAccentTint(pal)
				}
				c.FillRoundedRect(padX, curY, cardW, uh, 14*s, pal.cardBg)
				c.StrokeRoundedRect(padX, curY, cardW, uh, 14*s, 1*s, bdrCol)

				// Right side: Update action button + subtle Install/Uninstall link
				updBtnTxt := tr.CheckUpdates
				updSubTxt := tr.UpdateClickCheck
				updSubCol := pal.muted
				updEnabled := true
				updPrimary := false

				switch f.updatePhase {
				case "checking":
					updBtnTxt = tr.CheckingUpdates
					updSubTxt = tr.CheckingUpdates
					updEnabled = false
				case "downloading":
					updBtnTxt = fmt.Sprintf("%d%%", f.updateProgress)
					updSubTxt = fmt.Sprintf(tr.UpdateDownloadFmt, f.updateProgress)
					updSubCol = pal.accent
					updEnabled = false
				case "installing":
					updBtnTxt = tr.UpdateInstalling
					updSubTxt = tr.UpdateInstalling
					updSubCol = pal.accent
					updEnabled = false
				case "error":
					updBtnTxt = tr.UpdateRetry
					updSubTxt = formatUpdateError(f.updateErrKind, f.updateRelease == nil)
					updSubCol = pal.caution
					updEnabled = true
				default:
					if f.updateChecking {
						updBtnTxt = tr.CheckingUpdates
						updSubTxt = tr.CheckingUpdates
						updEnabled = false
					} else if f.updateRelease != nil {
						updBtnTxt = tr.Update
						updSubTxt = fmt.Sprintf(tr.UpdateReadyFmt, f.updateRelease.TagName)
						updSubCol = pal.success
						updPrimary = true
					} else if f.updateChecked {
						updBtnTxt = tr.CheckUpdates
						updSubTxt = tr.UpToDate
						updSubCol = pal.success
					}
				}

				btnW := 74 * s
				btnH := 26 * s
				btnR := rectF{X: padX + cardW - cardPadX - btnW, Y: curY + (uh-btnH)/2, W: btnW, H: btnH}
				if updEnabled {
					addScrollHit("cfg:checkupd", btnR)
				}
				if updPrimary {
					bg := pal.accent
					if f.hoverID == "cfg:checkupd" {
						bg = blendRGB(pal.accent, rgb(255, 255, 255), 0.14)
					}
					c.FillRoundedRect(btnR.X, btnR.Y, btnR.W, btnR.H, 7*s, bg)
					c.DrawUIText(updBtnTxt, btnR.X, btnR.Y, btnR.W, btnR.H, 10.8*s, fwSemibold, pal.onAccent, dtCenter)
				} else {
					bg := pal.subtleBtnBg
					txtC := pal.fg
					if !updEnabled {
						txtC = pal.faint
					} else if f.hoverID == "cfg:checkupd" {
						bg = pal.hoverBg
					}
					c.FillRoundedRect(btnR.X, btnR.Y, btnR.W, btnR.H, 7*s, bg)
					c.StrokeRoundedRect(btnR.X, btnR.Y, btnR.W, btnR.H, 7*s, 1*s, pal.cardBorder)
					c.DrawUIText(updBtnTxt, btnR.X, btnR.Y, btnR.W, btnR.H, 10.5*s, fwMedium, txtC, dtCenter)
				}

				// Subtle Install / Uninstall link left of the update button
				instTxt := tr.InstallBtn
				instID := "cfg:install"
				if installer.IsInstalled() {
					if installer.IsRunningFromInstallDir() {
						instTxt = tr.Uninstall
						instID = "cfg:uninstall"
					} else if !updPrimary {
						instTxt = tr.Update
					}
				}
				instW := 66 * s
				instR := rectF{X: btnR.X - instW - 6*s, Y: btnR.Y, W: instW, H: btnH}
				addScrollHit(instID, instR)
				instCol := pal.faint
				if f.hoverID == instID {
					c.FillRoundedRect(instR.X, instR.Y, instR.W, instR.H, 6*s, pal.hoverBg)
					instCol = pal.fg
				}
				c.DrawUIText(instTxt, instR.X, instR.Y, instR.W, instR.H, 10.3*s, fwMedium, instCol, dtCenter)

				// Left: Reactive Bento-Bot + Version title + update status subtitle
				botSz := 30 * s
				botX := padX + cardPadX - 1*s
				botY := curY + (uh-botSz)/2
				addScrollHit("mascot:about", rectF{X: botX - 2*s, Y: botY - 2*s, W: botSz + 4*s, H: botSz + 4*s})
				aboutMood := brand.MoodDefault
				if f.hoverID == "mascot:about" {
					aboutMood = brand.MoodHover
				} else if f.updatePhase == "checking" || f.updateChecking {
					aboutMood = brand.MoodSearching
				} else if f.updatePhase == "downloading" || f.updatePhase == "installing" {
					aboutMood = brand.MoodCharging
				} else if f.updatePhase == "error" {
					aboutMood = brand.MoodLow
				} else if hasUpdate {
					aboutMood = brand.MoodCelebrate
				}
				c.DrawBentoBotFrame(botX, botY, botSz, aboutMood, f.mascotAnimFrame(aboutMood))

				textX := botX + botSz + 9*s
				textMaxW := instR.X - textX - 4*s
				verTitle := "Vylt v" + updater.CurrentVersion
				c.DrawUIText(verTitle, textX, curY+11*s, textMaxW, 18*s, 12*s, fwSemibold, pal.fg, dtLeft)
				c.DrawUIText(updSubTxt, textX, curY+30*s, textMaxW, 16*s, 10.2*s, fwMedium, updSubCol, dtLeft)
			}
		}

	default: // settingsTabGeneral
		// Section 1: Battery taskbar widget (placement, monitor & drag lock)
		curY = drawSectionTitle(curY, tr.SecTaskbar)
		c1H := (3*settingsRowH + settingsSubRowH) * s
		drawCardShell(curY, c1H)
		curY = drawToggleRow(curY, settingsRowH*s, "cfg:bar", tr.TaskbarBar, "", cfg.TaskbarWidget)
		drawCardDivider(curY)

		// Monitor segmented pill: Principal | Todos (and optional M2..MN if 2+ monitors)
		monPref := strings.ToLower(strings.TrimSpace(cfg.TaskbarMonitor))
		monCount := len(enumerateTaskbars())
		monOpts := []segOption{
			{ID: "cfg:mon:primary", Label: tr.MonitorPrimary},
			{ID: "cfg:mon:all", Label: tr.MonitorAll},
		}
		monActive := 0
		monSegW := 124 * s
		if monPref == "all" {
			monActive = 1
		}
		if monCount > 1 || strings.HasPrefix(monPref, "monitor:") {
			mLabel := "M2"
			if strings.HasPrefix(monPref, "monitor:") {
				var idx int
				if _, err := fmt.Sscanf(monPref, "monitor:%d", &idx); err == nil && idx >= 2 {
					mLabel = fmt.Sprintf("M%d", idx)
				}
				monActive = 2
			}
			monOpts = append(monOpts, segOption{ID: "cfg:mon:next", Label: mLabel})
			monSegW = 160 * s
		}
		curY = drawSegmentedRow(curY, settingsRowH*s, tr.TaskbarMonitor, "", monOpts, monActive, cfg.TaskbarWidget, monSegW)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:lockbar", tr.LockBarPos, tr.SubLockBarPos, cfg.TaskbarLocked)
		drawCardDivider(curY)
		hasCustomBarPos := cfg.TaskbarWidgetX >= 0 || len(cfg.TaskbarPeerX) > 0 || len(cfg.TaskbarAnchors) > 0 || cfg.TaskbarPosPreset != ""
		if f.cfg != nil && f.cfg.Path() != "" {
			hasCustomBarPos = f.cfg.HasCustomTaskbarPos()
		}
		curY = drawActionPillRow(curY, settingsRowH*s, "cfg:resetbar", tr.BarPosition, "", tr.Reset, 74*s, hasCustomBarPos, false, false)

		curY += settingsSecGap * s

		// Section 2: Multimedia taskbar widget
		curY = drawSectionTitle(curY, tr.SecMedia)
		cMedH := (settingsSubRowH + settingsSubRowH + settingsRowH) * s
		drawCardShell(curY, cMedH)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:mediabar", tr.MediaWidgetLabel, tr.SubMediaWidget, cfg.MediaWidget)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:mediaautohide", tr.MediaAutoHideLabel, tr.SubMediaAutoHide, cfg.MediaAutoHide)
		drawCardDivider(curY)
		hasCustomMediaPos := cfg.MediaWidgetX >= 0 || len(cfg.MediaPeerX) > 0 || len(cfg.MediaAnchors) > 0 || cfg.MediaPosPreset != ""
		if f.cfg != nil && f.cfg.Path() != "" {
			hasCustomMediaPos = f.cfg.HasCustomMediaPos()
		}
		curY = drawActionPillRow(curY, settingsRowH*s, "cfg:resetmedia", tr.MediaPosition, "", tr.Reset, 74*s, hasCustomMediaPos, false, false)

		curY += settingsSecGap * s

		// Section 3: Language
		curY = drawSectionTitle(curY, tr.SecLanguage)
		cLangH := settingsRowH * s
		drawCardShell(curY, cLangH)

		langPref := strings.ToLower(strings.TrimSpace(cfg.Language))
		langIdx := 0
		if langPref == "pt" || langPref == "pt-br" {
			langIdx = 1
		} else if langPref == "en" || langPref == "en-us" {
			langIdx = 2
		}
		curY = drawSegmentedRow(curY, settingsRowH*s, tr.Language, "", []segOption{
			{ID: "cfg:lang:auto", Label: tr.LangAuto},
			{ID: "cfg:lang:pt", Label: "PT"},
			{ID: "cfg:lang:en", Label: "EN"},
		}, langIdx, true, 134*s)

		curY += settingsSecGap * s

		// Section 4: Hardware monitor taskbar widget
		curY = drawSectionTitle(curY, tr.SecHardware)
		hwCardH := (settingsSubRowH + settingsSubRowH + settingsRowH + settingsRowH) * s
		if !appenv.IsStoreManaged() {
			hwCardH += settingsSubRowH * s
		}
		drawCardShell(curY, hwCardH)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:hwbar", tr.HwWidgetLabel, tr.SubHwWidget, cfg.HardwareWidget)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsSubRowH*s, "cfg:hwtemps", tr.HwTempsLabel, tr.SubHwTemps, cfg.HardwareShowTemps)
		drawCardDivider(curY)
		curY = drawStepperRow(curY, settingsRowH*s, "cfg:hwpolldec", "cfg:hwpollinc", tr.HwPollLabel, "",
			fmt.Sprintf("%ds", cfg.HardwarePollSec),
			cfg.HardwarePollSec <= hwPollSteps[0], cfg.HardwarePollSec >= hwPollSteps[len(hwPollSteps)-1], !cfg.HardwareWidget)
		drawCardDivider(curY)
		hasCustomHwPos := cfg.HardwareWidgetX >= 0 || len(cfg.HardwarePeerX) > 0 || len(cfg.HardwareAnchors) > 0 || cfg.HardwarePosPreset != ""
		if f.cfg != nil && f.cfg.Path() != "" {
			hasCustomHwPos = f.cfg.HasCustomHardwarePos()
		}
		curY = drawActionPillRow(curY, settingsRowH*s, "cfg:resethw", tr.HwPosition, "", tr.Reset, 74*s, hasCustomHwPos, false, false)

		if !appenv.IsStoreManaged() {
			drawCardDivider(curY)
			vendor := ""
			if f.hwMgr != nil {
				vendor = f.hwMgr.Snapshot().CPUVendor
			}
			pState := hwmon.ProbePawnIOState(vendor)
			subTxt := tr.HwPawnNotInstalled
			btnTxt := tr.HwPawnInstallBtn
			btnEnabled := !f.pawnInstalling
			accentBtn := true
			switch {
			case f.pawnInstalling:
				subTxt = tr.HwPawnInstalling
				btnTxt = tr.HwPawnInstalling
			case f.pawnNotice != "":
				subTxt = f.pawnNotice
			case pState == hwmon.PawnIOReady:
				subTxt = tr.HwPawnReady
				btnTxt = "OK"
				btnEnabled = false
				accentBtn = false
			case pState == hwmon.PawnIONeedsAdmin:
				subTxt = tr.HwPawnNeedsAdmin
				btnTxt = "OK"
				btnEnabled = false
				accentBtn = false
			case pState == hwmon.PawnIONeedsModules:
				subTxt = tr.HwPawnNeedsModules
			}
			curY = drawActionPillRow(curY, settingsSubRowH*s, "cfg:pawnio", tr.HwCPUTempDriver, subTxt, btnTxt, 74*s, btnEnabled, accentBtn, false)
		}

		curY += settingsSecGap * s

		// Section 5: Study / Pomodoro taskbar widget
		curY = drawSectionTitle(curY, tr.StudyWidgetLabel)
		cStudyH := 3 * settingsRowH * s
		drawCardShell(curY, cStudyH)
		curY = drawToggleRow(curY, settingsRowH*s, "cfg:studybar", tr.StudyWidgetLabel, "", cfg.StudyWidget)
		drawCardDivider(curY)
		curY = drawToggleRow(curY, settingsRowH*s, "cfg:studycompact", tr.StudyCompactLabel, "", cfg.StudyCompact)
		drawCardDivider(curY)
		hasCustomStudyPos := cfg.StudyWidgetX >= 0 || len(cfg.StudyPeerX) > 0 || len(cfg.StudyAnchors) > 0 || cfg.StudyPosPreset != ""
		if f.cfg != nil && f.cfg.Path() != "" {
			hasCustomStudyPos = f.cfg.HasCustomStudyPos()
		}
		curY = drawActionPillRow(curY, settingsRowH*s, "cfg:resetstudy", tr.StudyResetPos, "", tr.Reset, 74*s, hasCustomStudyPos, false, false)
	}

	// Soft bottom scroll fade so partially clipped rows never look abruptly chopped
	if (f.maxScrollY > 0 && f.scrollY < f.maxScrollY-1) || curY > footY+2*s {
		c.FillBottomScrollFade(0, footY-30*s, w, 30*s, pal.bg)
	}

	// Subtle vertical scroll thumb when current settings tab overflows the viewport
	if f.maxScrollY > 0 {
		vpH := footY - contentTop
		totalContentH := vpH + f.maxScrollY
		if totalContentH > 0 && vpH > 24*s {
			trackTop := contentTop + 4*s
			trackH := vpH - 8*s
			thumbH := trackH * (vpH / totalContentH)
			if thumbH < 26*s {
				thumbH = 26 * s
			}
			ratio := f.scrollY / f.maxScrollY
			if ratio < 0 {
				ratio = 0
			} else if ratio > 1 {
				ratio = 1
			}
			thumbY := trackTop + ratio*(trackH-thumbH)
			thumbCol := rgbaCol(pal.muted.R, pal.muted.G, pal.muted.B, 110)
			c.FillRoundedRect(w-6*s, thumbY, 3*s, thumbH, 1.5*s, thumbCol)
		}
	}

	// === TOP HEADER + SEGMENTED TABS (restores aurora backdrop seamlessly while clipping scrolled content) ===
	c.RestoreAmbientBackdropBand(0, contentTop, pal, nil, nil)

	// Header (44px): ‹ Configurações | vX.Y.Z
	backR := rectF{X: padX - 6*s, Y: (headerH - 28*s) / 2, W: 168 * s, H: 28 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "cfg:back", R: backR})

	arrowCol := pal.muted
	if f.hoverID == "cfg:back" {
		c.FillRoundedRect(backR.X, backR.Y, backR.W, backR.H, 8*s, pal.hoverBg)
		arrowCol = pal.fg
	}
	ax := padX + 2*s
	ay := headerH / 2
	c.DrawLine(ax+4*s, ay-4.2*s, ax, ay, 1.5*s, arrowCol)
	c.DrawLine(ax, ay, ax+4*s, ay+4.2*s, 1.5*s, arrowCol)
	c.DrawUIText(tr.SettingsTitle, padX+16*s, 0, 170*s, headerH, 13.5*s, fwSemibold, pal.fg, dtLeft)
	verTxt := "v" + updater.CurrentVersion
	verW := c.MeasureUIText(verTxt, 10.8*s, fwMedium) + 2*s
	if verW < 36*s {
		verW = 36 * s
	}
	hdrBotSz := 18 * s
	hdrBotX := w - padX - verW - hdrBotSz - 5*s
	hdrBotY := (headerH - hdrBotSz) / 2
	f.hitAreas = append(f.hitAreas, hitArea{ID: "mascot:settingshdr", R: rectF{X: hdrBotX - 2*s, Y: hdrBotY - 2*s, W: hdrBotSz + 4*s, H: hdrBotSz + 4*s}})
	hdrBotMood := brand.MoodDefault
	if f.hoverID == "mascot:settingshdr" {
		hdrBotMood = brand.MoodHover
	} else if f.updateRelease != nil {
		hdrBotMood = brand.MoodCelebrate
	}
	c.DrawBentoBotFrame(hdrBotX, hdrBotY, hdrBotSz, hdrBotMood, f.mascotAnimFrame(hdrBotMood))
	c.DrawUIText(verTxt, w-padX-verW, 0, verW, headerH, 10.8*s, fwMedium, pal.faint, dtRight)

	// Segmented Pill Tabs Bar: Geral | Visual | Alertas | Sistema (Estilo A white active pill)
	tabBarY := headerH + 2*s
	tabBarH := 32 * s
	c.FillRoundedRect(padX, tabBarY, cardW, tabBarH, tabBarH/2, segTrackBg)
	c.StrokeRoundedRect(padX, tabBarY, cardW, tabBarH, tabBarH/2, 1*s, pal.cardBorder)

	type settingsTabDef struct {
		tabID int
		label string
	}
	tabDefs := []settingsTabDef{
		{settingsTabGeneral, tr.TabGeneral},
		{settingsTabVisual, tr.TabVisual},
		{settingsTabAlerts, tr.TabAlerts},
		{settingsTabSystem, tr.TabSystem},
	}
	tPad := 3 * s
	tGap := 2 * s
	nTabs := float32(len(tabDefs))
	tW := (cardW - tPad*2 - tGap*(nTabs-1)) / nTabs
	tH := tabBarH - tPad*2
	for i, td := range tabDefs {
		id := fmt.Sprintf("cfg:tab:%d", td.tabID)
		trRect := rectF{X: padX + tPad + float32(i)*(tW+tGap), Y: tabBarY + tPad, W: tW, H: tH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: id, R: trRect})

		active := f.settingsTab == td.tabID
		txtCol := pal.muted
		var weight int32 = fwMedium
		if active {
			c.FillRoundedRect(trRect.X, trRect.Y, trRect.W, trRect.H, tH/2, segActiveBg)
			txtCol = pal.pillActiveFg
			weight = fwBold
		} else if f.hoverID == id {
			c.FillRoundedRect(trRect.X, trRect.Y, trRect.W, trRect.H, tH/2, pal.hoverBg)
			txtCol = pal.fg
		}
		c.DrawUIText(td.label, trRect.X, trRect.Y, trRect.W, trRect.H, 11*s, weight, txtCol, dtCenter)
	}

	// === FOOTER (inline banner only — back navigation lives in the top-left header) ===
	f.renderInlineBanner(c, pal, s, w, footY)
	c.ClearRect(0, footY, w, footerH, pal.bg)
	c.FillRect(0, footY, w, footerH, pal.footerBg)
	c.FillRect(0, footY, w, 1, pal.hairline)
	c.DrawUIText("v"+updater.CurrentVersion, padX, footY, cardW, footerH, 10.5*s, fwMedium, pal.faint, dtLeft)
	f.drawFocusedHitRing(c, pal, s)
}

// renderHiddenDevicesToCanvas renders the dedicated per-device Hidden Devices sub-view (06D)
// so users can unhide peripherals one by one or restore all at once.
func (f *Flyout) renderHiddenDevicesToCanvas(c *canvas, hidden []battery.HiddenDeviceInfo, pal uiPalette, tr i18n.Strings, s, w, h float32) {
	padX := 16 * s
	headerH := settingsHeaderH * s
	footerH := settingsFooterH * s
	footY := h - footerH
	cardW := w - padX*2
	cardPadX := 12 * s
	accentFill, accentBdr := settingsAccentTint(pal)

	inViewport := func(y, rh float32) bool {
		return y+rh >= headerH && y <= footY
	}
	addScrollHit := func(id string, r rectF) {
		y1 := r.Y
		y2 := r.Y + r.H
		if y1 < headerH {
			y1 = headerH
		}
		if y2 > footY {
			y2 = footY
		}
		if y2 > y1+1 {
			f.hitAreas = append(f.hitAreas, hitArea{ID: id, R: rectF{X: r.X, Y: y1, W: r.W, H: y2 - y1}})
		}
	}

	curY := headerH + 12*s - f.scrollY

	// Section header: "Ocultados por você" | "Restaurar todos" (when 2+ items)
	secH := 22 * s
	if inViewport(curY, secH) {
		c.DrawUIText(tr.HiddenByYou, padX+2*s, curY, cardW-114*s, secH-4*s, 11*s, fwSemibold, pal.muted, dtLeft)
		if len(hidden) >= 2 {
			allR := rectF{X: padX + cardW - 108*s, Y: curY - 3*s, W: 110 * s, H: secH + 2*s}
			addScrollHit("cfg:unhideall", allR)
			if f.hoverID == "cfg:unhideall" {
				c.FillRoundedRect(allR.X, allR.Y, allR.W, allR.H, 6*s, pal.hoverBg)
			}
			c.DrawUIText(tr.RestoreAll, allR.X, allR.Y, allR.W-2*s, allR.H, 11*s, fwSemibold, pal.accent, dtRight)
		}
	}
	curY += secH

	// Card with hidden devices (or empty state)
	rows := len(hidden)
	if rows < 1 {
		rows = 1
	}
	rowH := settingsHiddenRowH * s
	cardH := float32(rows) * rowH
	if inViewport(curY, cardH) {
		c.FillRoundedRect(padX, curY, cardW, cardH, 14*s, pal.cardBg)
		c.StrokeRoundedRect(padX, curY, cardW, cardH, 14*s, 1*s, pal.cardBorder)
	}

	if len(hidden) == 0 {
		if inViewport(curY, rowH) {
			c.DrawUIText(tr.HiddenEmpty, padX+cardPadX, curY, cardW-cardPadX*2, rowH, 11.8*s, fwRegular, pal.muted, dtCenter)
		}
		curY += rowH
	} else {
		for i, dev := range hidden {
			if inViewport(curY, rowH) {
				// Icon box (32x32)
				iconSz := 32 * s
				iconX := padX + cardPadX
				iconY := curY + (rowH-iconSz)/2
				c.FillRoundedRect(iconX, iconY, iconSz, iconSz, 9*s, pal.iconBoxBg)
				iconCol := pal.chipFg
				c.DrawDeviceIcon(dev.Type, iconX+7*s, iconY+7*s, 18*s, iconCol)

				// Individual "Exibir" pill button
				btnW := 56 * s
				btnH := 25 * s
				btnID := fmt.Sprintf("cfg:unhideone:%d", i)
				btnR := rectF{X: padX + cardW - cardPadX - btnW, Y: curY + (rowH-btnH)/2, W: btnW, H: btnH}
				addScrollHit(btnID, btnR)

				bg := accentFill
				if f.hoverID == btnID {
					bg = rgbaCol(pal.accent.R, pal.accent.G, pal.accent.B, 52)
				}
				c.FillRoundedRect(btnR.X, btnR.Y, btnR.W, btnR.H, 7*s, bg)
				c.StrokeRoundedRect(btnR.X, btnR.Y, btnR.W, btnR.H, 7*s, 1*s, accentBdr)
				c.DrawUIText(tr.ShowDevice, btnR.X, btnR.Y, btnR.W, btnR.H, 11*s, fwSemibold, pal.accent, dtCenter)

				// Name + Connection · Oculto
				textX := iconX + iconSz + 10*s
				textW := btnR.X - textX - 8*s
				meta := tr.HiddenStatus
				if strings.TrimSpace(dev.Connection) != "" {
					meta = dev.Connection + " · " + tr.HiddenStatus
				}
				c.DrawUIText(dev.Name, textX, curY+10*s, textW, 18*s, 12*s, fwSemibold, pal.fg, dtLeft)
				c.DrawUIText(meta, textX, curY+28*s, textW, 16*s, 10.3*s, fwRegular, pal.muted, dtLeft)
			}
			curY += rowH
			if i < len(hidden)-1 && inViewport(curY, 1) {
				c.FillRect(padX+cardPadX, curY, cardW-cardPadX*2, 1, pal.hairline)
			}
		}
	}

	curY += 12 * s
	nh := settingsNoteCardH * s
	if inViewport(curY, nh) {
		c.FillRoundedRect(padX, curY, cardW, nh, 11*s, pal.cardBg)
		c.StrokeRoundedRect(padX, curY, cardW, nh, 11*s, 1*s, pal.cardBorder)
		c.DrawUITextWrap(tr.HiddenNote, padX+12*s, curY+10*s, cardW-24*s, nh-14*s, 10.5*s, fwRegular, pal.muted, dtLeft)
	}

	// === HEADER (44px): ‹ Dispositivos ocultos | N itens ===
	c.RestoreAmbientBackdropBand(0, headerH, pal, nil, nil)
	backR := rectF{X: padX - 6*s, Y: (headerH - 28*s) / 2, W: 210 * s, H: 28 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "cfg:hiddenback", R: backR})

	arrowCol := pal.muted
	if f.hoverID == "cfg:hiddenback" {
		c.FillRoundedRect(backR.X, backR.Y, backR.W, backR.H, 7*s, pal.hoverBg)
		arrowCol = pal.fg
	}
	ax := padX + 2*s
	ay := headerH / 2
	c.DrawLine(ax+4*s, ay-4.2*s, ax, ay, 1.5*s, arrowCol)
	c.DrawLine(ax, ay, ax+4*s, ay+4.2*s, 1.5*s, arrowCol)
	c.DrawUIText(tr.HiddenDevices, padX+16*s, 0, 200*s, headerH, 13.5*s, fwSemibold, pal.fg, dtLeft)

	cntTxt := tr.None
	if len(hidden) == 1 {
		cntTxt = tr.HiddenItemsOne
	} else if len(hidden) > 1 {
		cntTxt = fmt.Sprintf(tr.HiddenItemsFmt, len(hidden))
	}
	c.DrawUIText(cntTxt, w-padX-76*s, 0, 76*s, headerH, 10.8*s, fwMedium, pal.muted, dtRight)
	c.FillRect(0, headerH-1, w, 1, pal.hairline)

	// === FOOTER (42px): Sistema › Ocultos (back navigation lives in the top-left header) ===
	c.ClearRect(0, footY, w, footerH, pal.bg)
	c.FillRect(0, footY, w, footerH, pal.footerBg)
	c.FillRect(0, footY, w, 1, pal.hairline)

	c.DrawUIText(tr.HiddenBreadcrumb, padX, footY, 220*s, footerH, 10.8*s, fwRegular, pal.faint, dtLeft)
	f.drawFocusedHitRing(c, pal, s)
}

// drawWin11Switch renders a crisp Nordic Bento toggle switch.
func (f *Flyout) drawWin11Switch(c *canvas, x, y, w, h float32, on, hovered bool, pal uiPalette) {
	s := f.scale
	knobR := (h - 7.5*s) / 2
	if hovered {
		knobR += 0.5 * s
	}
	if on {
		c.FillRoundedRect(x, y, w, h, h/2, pal.accent)
		c.FillCircle(x+w-knobR-3.8*s, y+h/2, knobR, pal.onAccent)
	} else {
		if hovered {
			c.FillRoundedRect(x, y, w, h, h/2, pal.subtleBtnBg)
		}
		c.StrokeRoundedRect(x, y, w, h, h/2, 1.15*s, pal.switchBorder)
		knobCol := pal.muted
		if hovered {
			knobCol = pal.fg
		}
		c.FillCircle(x+knobR+3.8*s, y+h/2, knobR, knobCol)
	}
}

func (f *Flyout) handleSettingsClick(id string) bool {
	c := f.cfg.Get()

	// Individual device unhide: "cfg:unhideone:<idx>"
	if strings.HasPrefix(id, "cfg:unhideone:") {
		var idx int
		if _, err := fmt.Sscanf(id, "cfg:unhideone:%d", &idx); err == nil && idx >= 0 && idx < len(f.settingsHiddenCache) {
			dev := f.settingsHiddenCache[idx]
			_ = f.cfg.SetHidden(dev.ID, false)
			if f.mgr != nil {
				f.mgr.TriggerRefresh()
			}
			f.hoverID = ""
			f.repositionAndResize(false)
			procInvalidateRect.Call(f.hwnd, 0, 0)
			return true
		}
		return false
	}

	// Global hotkey inline recorder: "cfg:hk:<slot>" & clear: "cfg:hkclear:<slot>"
	if strings.HasPrefix(id, "cfg:hk:") {
		slot := strings.TrimPrefix(id, "cfg:hk:")
		if f.recordingHotkeySlot == slot {
			f.cancelHotkeyRecording()
		} else {
			f.startHotkeyRecording(slot)
		}
		return true
	}
	if strings.HasPrefix(id, "cfg:hkclear:") {
		slot := strings.TrimPrefix(id, "cfg:hkclear:")
		f.cancelHotkeyRecording()
		_ = f.cfg.SetHotkeyFor(slot, "")
		if f.onHotkeysChanged != nil {
			f.onHotkeysChanged()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	}

	// Cancel hotkey recording when clicking any other settings control
	if f.recordingHotkeySlot != "" {
		f.cancelHotkeyRecording()
	}

	switch id {
	case "cfg:back", "cfg:back:foot":
		if f.settingsHiddenView {
			f.settingsHiddenView = false
			f.scrollY = 0
			f.hoverID = ""
			f.repositionAndResize(false)
			procInvalidateRect.Call(f.hwnd, 0, 0)
			return true
		}
		f.settingsMode = false
		f.settingsHiddenView = false
		f.scrollY = 0
		f.hoverID = ""
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true

	case "cfg:hiddenback", "cfg:hiddenback:foot":
		f.settingsHiddenView = false
		f.scrollY = 0
		f.hoverID = ""
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true

	case "cfg:openhidden":
		f.settingsHiddenView = true
		f.scrollY = 0
		f.hoverID = ""
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true

	case "cfg:tab:0":
		f.settingsTab = settingsTabGeneral
		f.scrollY = 0
		f.hoverID = ""
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:tab:1":
		f.settingsTab = settingsTabVisual
		f.scrollY = 0
		f.hoverID = ""
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:tab:2":
		f.settingsTab = settingsTabAlerts
		f.scrollY = 0
		f.hoverID = ""
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:tab:3":
		f.settingsTab = settingsTabSystem
		f.scrollY = 0
		f.hoverID = ""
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
	case "cfg:vyltlogo":
		_ = f.cfg.SetTaskbarHideLogo(!c.TaskbarHideLogo)
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:brandbadge":
		_ = f.cfg.SetTaskbarBrandBadge(!c.TaskbarBrandBadge)
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true

	case "cfg:mon:primary":
		_ = f.cfg.SetTaskbarMonitor("primary")
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:mon:all":
		_ = f.cfg.SetTaskbarMonitor("all")
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:mon:next":
		monCount := len(enumerateTaskbars())
		cur := strings.ToLower(strings.TrimSpace(c.TaskbarMonitor))
		next := "monitor:2"
		if strings.HasPrefix(cur, "monitor:") {
			var idx int
			if _, err := fmt.Sscanf(cur, "monitor:%d", &idx); err == nil {
				if idx < monCount {
					next = fmt.Sprintf("monitor:%d", idx+1)
				} else {
					next = "monitor:2"
				}
			}
		}
		_ = f.cfg.SetTaskbarMonitor(next)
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

	case "cfg:lockbar":
		_ = f.cfg.SetTaskbarLocked(!c.TaskbarLocked)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true

	case "cfg:resetbar":
		_ = f.cfg.SetTaskbarWidgetX(-1)
		if f.onWidgetRefresh != nil {
			f.onWidgetRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true

	case "cfg:mediabar":
		_ = f.cfg.SetMediaWidget(!c.MediaWidget)
		if f.onMediaRefresh != nil {
			f.onMediaRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:mediacompact":
		_ = f.cfg.SetMediaCompact(!c.MediaCompact)
		if f.onMediaRefresh != nil {
			f.onMediaRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:mediavinyl":
		_ = f.cfg.SetMediaVinylMode(!c.MediaVinylMode)
		if f.onMediaRefresh != nil {
			f.onMediaRefresh()
		}
		if activeMediaFlyout != nil {
			activeMediaFlyout.RefreshTheme()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:mediaaudiobatt":
		_ = f.cfg.SetMediaAudioBattery(!c.MediaAudioBattery)
		if f.onMediaRefresh != nil {
			f.onMediaRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:mediamicbadge":
		_ = f.cfg.SetMediaShowMicBadge(!c.MediaShowMicBadge)
		if f.onMediaRefresh != nil {
			f.onMediaRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:mediaautohide":
		_ = f.cfg.SetMediaAutoHide(!c.MediaAutoHide)
		if f.onMediaRefresh != nil {
			f.onMediaRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:resetmedia":
		_ = f.cfg.SetMediaWidgetX(-1)
		if f.onMediaRefresh != nil {
			f.onMediaRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true

	case "cfg:hwbar":
		_ = f.cfg.SetHardwareWidget(!c.HardwareWidget)
		if f.onHwRefresh != nil {
			f.onHwRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:hwcompact":
		_ = f.cfg.SetHardwareCompact(!c.HardwareCompact)
		if f.onHwRefresh != nil {
			f.onHwRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:hwtemps":
		_ = f.cfg.SetHardwareShowTemps(!c.HardwareShowTemps)
		if f.onHwRefresh != nil {
			f.onHwRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:hwpolldec":
		next := nextInSteps(c.HardwarePollSec, hwPollSteps, -1)
		_ = f.cfg.SetHardwarePollSec(next)
		if f.onHwRefresh != nil {
			f.onHwRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:hwpollinc":
		next := nextInSteps(c.HardwarePollSec, hwPollSteps, 1)
		_ = f.cfg.SetHardwarePollSec(next)
		if f.onHwRefresh != nil {
			f.onHwRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:resethw":
		_ = f.cfg.SetHardwareWidgetX(-1)
		if f.onHwRefresh != nil {
			f.onHwRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true

	case "cfg:studybar":
		_ = f.cfg.SetStudyWidget(!c.StudyWidget)
		if f.onStudyRefresh != nil {
			f.onStudyRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:studycompact":
		_ = f.cfg.SetStudyCompact(!c.StudyCompact)
		if f.onStudyRefresh != nil {
			f.onStudyRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:resetstudy":
		_ = f.cfg.SetStudyWidgetX(-1)
		if f.onStudyRefresh != nil {
			f.onStudyRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:studydnd":
		_ = f.cfg.SetStudyDND(!c.StudyDND)
		if f.onStudyRefresh != nil {
			f.onStudyRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:studysound":
		_ = f.cfg.SetStudySound(!c.StudySound)
		if f.onStudyRefresh != nil {
			f.onStudyRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:studyautostart":
		_ = f.cfg.SetStudyAutoStart(!c.StudyAutoStart)
		if f.onStudyRefresh != nil {
			f.onStudyRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:studymutemic":
		_ = f.cfg.SetStudyMuteMic(!c.StudyMuteMic)
		if f.onStudyRefresh != nil {
			f.onStudyRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:studyautomedia":
		_ = f.cfg.SetStudyAutoMedia(!c.StudyAutoMedia)
		if f.onStudyRefresh != nil {
			f.onStudyRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:studyducking":
		_ = f.cfg.SetStudyFocusDucking(!c.StudyFocusDucking)
		if f.onStudyRefresh != nil {
			f.onStudyRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:studygoaldec":
		_ = f.cfg.SetStudyDailyGoal(c.StudyDailyGoal - 1)
		if f.onStudyRefresh != nil {
			f.onStudyRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:studygoalinc":
		_ = f.cfg.SetStudyDailyGoal(c.StudyDailyGoal + 1)
		if f.onStudyRefresh != nil {
			f.onStudyRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:devmode":
		_ = f.cfg.SetDevMode(!c.DevMode)
		if f.onStudyRefresh != nil {
			f.onStudyRefresh()
		}
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:gh_widget":
		_ = f.cfg.SetGitHubWidget(!c.GitHubWidget)
		if f.onStudyRefresh != nil {
			f.onStudyRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:gh_compact":
		_ = f.cfg.SetGitHubCompact(!c.GitHubCompact)
		if f.onStudyRefresh != nil {
			f.onStudyRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:gh_resetpos":
		_ = f.cfg.SetGitHubWidgetX(-1)
		if f.onStudyRefresh != nil {
			f.onStudyRefresh()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:pawnio":
		if !appenv.IsStoreManaged() && !f.pawnInstalling && f.onInstallPawnIO != nil {
			f.onInstallPawnIO()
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
		err := autostart.SetEnabled(!autostart.IsEnabled())
		f.autostartErr = err
		if err != nil {
			msg, canOpen := formatAutostartStatusMessage(autostart.CurrentStatus(), err)
			if msg != "" {
				actLbl, actID := "", ""
				if canOpen {
					actLbl = i18n.T().AutostartOpenWin
					actID = "banner:openstartup"
				}
				f.showBanner(msg, actLbl, actID, true, 6*time.Second)
			}
		} else {
			f.clearBanner()
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:openstartup":
		autostart.OpenWindowsStartupSettings()
		return true
	case "cfg:reportdevice":
		f.reportMissingDevice()
		return true
	case "cfg:exportmd":
		f.exportGitHubIssueMarkdown()
		return true
	case "cfg:autoupd":
		if appenv.IsStoreManaged() {
			return true
		}
		_ = f.cfg.SetAutoCheckUpdates(!c.AutoCheckUpdates)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:checkupd":
		if appenv.IsStoreManaged() {
			return true
		}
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

	case "cfg:theme:auto", "cfg:theme:dark", "cfg:theme:light":
		pref := strings.TrimPrefix(id, "cfg:theme:")
		_ = f.cfg.SetTheme(pref)
		f.RefreshTheme()
		if f.onThemeChanged != nil {
			f.onThemeChanged()
		}
		return true
	case "cfg:tbstyle:auto", "cfg:tbstyle:transparent", "cfg:tbstyle:glass":
		pref := strings.TrimPrefix(id, "cfg:tbstyle:")
		_ = f.cfg.SetTaskbarStyle(pref)
		invalidateTransparentTaskbarCache()
		if f.onThemeChanged != nil {
			f.onThemeChanged()
		} else {
			if f.onWidgetRefresh != nil {
				f.onWidgetRefresh()
			}
			if f.onMediaRefresh != nil {
				f.onMediaRefresh()
			}
			if f.onHwRefresh != nil {
				f.onHwRefresh()
			}
			if f.onStudyRefresh != nil {
				f.onStudyRefresh()
			}
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:theme":
		next := nextThemePref(c.Theme)
		_ = f.cfg.SetTheme(next)
		f.RefreshTheme()
		if f.onThemeChanged != nil {
			f.onThemeChanged()
		}
		return true

	case "cfg:lang:auto", "cfg:lang:pt", "cfg:lang:en":
		pref := strings.TrimPrefix(id, "cfg:lang:")
		_ = f.cfg.SetLanguage(pref)
		i18n.Apply(pref)
		if f.onLangChanged != nil {
			f.onLangChanged()
		} else {
			if f.onWidgetRefresh != nil {
				f.onWidgetRefresh()
			}
			if f.onMediaRefresh != nil {
				f.onMediaRefresh()
			}
			if f.onHwRefresh != nil {
				f.onHwRefresh()
			}
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:lang":
		next := nextLanguagePref(c.Language)
		_ = f.cfg.SetLanguage(next)
		i18n.Apply(next)
		if f.onLangChanged != nil {
			f.onLangChanged()
		} else {
			if f.onWidgetRefresh != nil {
				f.onWidgetRefresh()
			}
			if f.onMediaRefresh != nil {
				f.onMediaRefresh()
			}
			if f.onHwRefresh != nil {
				f.onHwRefresh()
			}
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true

	case "cfg:unhide", "cfg:unhideall":
		_ = f.cfg.UnhideAll()
		if f.mgr != nil {
			f.mgr.TriggerRefresh()
		}
		f.hoverID = ""
		f.repositionAndResize(false)
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true

	case "cfg:install":
		if appenv.IsStoreManaged() {
			return true
		}
		f.suppressHide = true
		err := installer.Install(false)
		f.suppressHide = false
		if err != nil {
			installer.ShowError(i18n.T().InstErrInstallTitle, err.Error())
		}
		procInvalidateRect.Call(f.hwnd, 0, 0)
		return true
	case "cfg:uninstall":
		if appenv.IsStoreManaged() {
			return true
		}
		f.Hide()
		cmd := exec.Command(installer.TargetExePath(), "--uninstall")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = cmd.Start()
		if f.onQuit != nil {
			f.onQuit()
		}
		return true
	}
	return false
}

func (f *Flyout) startHotkeyRecording(slot string) {
	if f == nil || slot == "" {
		return
	}
	f.recordingHotkeySlot = slot
	if f.hotkeys != nil && f.cfg != nil {
		f.hotkeys.SetPaused(true, f.cfg.Get())
	}
	if f.hwnd != 0 {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *Flyout) cancelHotkeyRecording() {
	if f == nil || f.recordingHotkeySlot == "" {
		return
	}
	f.recordingHotkeySlot = ""
	if f.hotkeys != nil && f.cfg != nil {
		f.hotkeys.SetPaused(false, f.cfg.Get())
	}
	if f.hwnd != 0 {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *Flyout) handleHotkeyRecordKey(vk uint32, isSysKey bool) bool {
	if f == nil || f.recordingHotkeySlot == "" {
		return false
	}
	if vk == vkEscape {
		f.cancelHotkeyRecording()
		return true
	}
	ctrl, alt, shift, win := currentModifierFlags()
	if isSysKey {
		alt = true
	}
	if (vk == vkBack || vk == vkDelete) && !ctrl && !alt && !shift && !win {
		slot := f.recordingHotkeySlot
		f.recordingHotkeySlot = ""
		if f.cfg != nil {
			_ = f.cfg.SetHotkeyFor(slot, "")
		}
		if f.hotkeys != nil && f.cfg != nil {
			f.hotkeys.SetPaused(false, f.cfg.Get())
		}
		if f.onHotkeysChanged != nil {
			f.onHotkeysChanged()
		}
		if f.hwnd != 0 {
			procInvalidateRect.Call(f.hwnd, 0, 0)
		}
		return true
	}
	if isModifierVK(vk) {
		return true
	}
	combo, ok := HotkeyFromVK(vk, ctrl, alt, shift, win)
	if !ok {
		return true
	}
	slot := f.recordingHotkeySlot
	f.recordingHotkeySlot = ""
	if f.cfg != nil {
		_ = f.cfg.SetHotkeyFor(slot, combo)
	}
	if f.hotkeys != nil && f.cfg != nil {
		f.hotkeys.SetPaused(false, f.cfg.Get())
	}
	if f.onHotkeysChanged != nil {
		f.onHotkeysChanged()
	}
	if f.hwnd != 0 {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
	return true
}
