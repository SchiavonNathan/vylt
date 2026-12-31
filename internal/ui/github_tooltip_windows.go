//go:build windows

package ui

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"vylt/internal/config"
	"vylt/internal/github"
	"vylt/internal/i18n"
)

const (
	ghTipWidthLog  float32 = 256
	ghTipHeightLog float32 = 104
)

// GitHubTooltip is a lightweight floating Nordic Bento preview shown above the
// taskbar GitHubWidget when hovering, displaying @username, latest CI status,
// today/week commits, open PRs, and last active repository.
type GitHubTooltip struct {
	hwnd    uintptr
	cfg     *config.Store
	ghMgr   *github.Manager
	scale   float32
	snap    github.Snapshot
	visible bool
}

var activeGitHubTooltip *GitHubTooltip

func newGitHubTooltip(hInstance uintptr, cfg *config.Store, ghMgr *github.Manager) (*GitHubTooltip, error) {
	t := &GitHubTooltip{
		cfg:   cfg,
		ghMgr: ghMgr,
		scale: 1.0,
	}
	activeGitHubTooltip = t

	className, _ := syscall.UTF16PtrFromString("VyltGitHubTipWnd")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(githubTooltipWndProc),
		HInstance:     hInstance,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title, _ := syscall.UTF16PtrFromString("Vylt GitHub Tip")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin|wsExNoActivate,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 256, 104,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW github tooltip failed: %w", err)
	}
	t.hwnd = hwnd
	t.applyStyling()
	return t, nil
}

func (t *GitHubTooltip) SetSnapshot(sn github.Snapshot) {
	if t == nil {
		return
	}
	t.snap = sn.Clone()
	if t.visible && t.hwnd != 0 {
		procInvalidateRect.Call(t.hwnd, 0, 0)
	}
}

func (t *GitHubTooltip) applyStyling() {
	if t == nil || t.hwnd == 0 {
		return
	}
	pal := flyoutPaletteForTheme(effectiveThemePref(t.cfg), isEffectiveAppsLightTheme(t.cfg), false)
	dark := pal.dwmDark
	procDwmSetWindowAttribute.Call(t.hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)
	round := int32(dwmwcpRoundSm)
	procDwmSetWindowAttribute.Call(t.hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&round)), 4)
	defBdr := uint32(dwmwaColorDefault)
	procDwmSetWindowAttribute.Call(t.hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&defBdr)), 4)
}

func (t *GitHubTooltip) RefreshTheme() {
	if t == nil {
		return
	}
	t.applyStyling()
	if t.visible {
		procInvalidateRect.Call(t.hwnd, 0, 0)
	}
}

func (t *GitHubTooltip) IsVisible() bool {
	return t != nil && t.visible
}

func (t *GitHubTooltip) Hide() {
	if t == nil || !t.visible {
		return
	}
	t.visible = false
	if t.hwnd != 0 {
		procShowWindow.Call(t.hwnd, swHide)
	}
}

func (t *GitHubTooltip) Show(sn github.Snapshot, anchorCenterX, anchorTopY int32, monH uintptr, scale float32) {
	if t == nil || t.hwnd == 0 {
		return
	}
	if scale <= 0 {
		scale = 1.0
	}
	t.scale = scale
	t.snap = sn.Clone()
	t.applyStyling()

	w := int32(ghTipWidthLog * scale)
	h := int32(ghTipHeightLog * scale)
	wa := workAreaForMonitor(monH)
	edge := inferAnchorEdge(wa, anchorCenterX, anchorTopY)
	x, y := computeAnchoredPopupPos(wa, w, h, anchorCenterX, anchorTopY, edge, int32(10*scale), int32(8*scale))

	procSetWindowPos.Call(t.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoActivate|swpShowWindow)
	t.visible = true
	procInvalidateRect.Call(t.hwnd, 0, 0)
	procUpdateWindow.Call(t.hwnd)
}

func (t *GitHubTooltip) render(hdc uintptr, w, h int) {
	c := newCanvas(hdc, w, h)
	if c == nil {
		return
	}
	defer c.Close()

	t.renderToCanvas(c, t.snap, isEffectiveAppsLightTheme(t.cfg))
	c.BlitTo(hdc)
}

func (t *GitHubTooltip) renderToCanvas(c *canvas, sn github.Snapshot, light bool) {
	s := t.scale
	if s <= 0 {
		s = 1.0
	}
	cw := float32(c.w)
	ch := float32(c.h)
	pal := flyoutPaletteForTheme(effectiveThemePref(t.cfg), light, false)
	tr := i18n.T()

	c.FillAmbientBackdrop(pal, nil, nil)
	c.StrokeRoundedRect(0.5, 0.5, cw-1, ch-1, 10*s, 1*s, pal.cardBorder)

	ghGreen := rgb(52, 211, 153)
	if light {
		ghGreen = rgb(16, 185, 129)
	}
	ciCol := githubCIStatusColor(sn.LatestCI, light)

	padX := 12 * s
	padY := 11 * s

	// Left Git branch icon badge
	iconBox := 32 * s
	c.FillRoundedRect(padX, padY, iconBox, iconBox, 9*s, pal.iconBoxBg)
	c.DrawGitBranchIcon(padX+7*s, padY+7*s, 18*s, ghGreen)

	textX := padX + iconBox + 10*s

	// Top row: @username (or GitHub) + CI status pill
	titleTxt := tr.GitHubTitle
	if sn.Configured && strings.TrimSpace(sn.Username) != "" {
		titleTxt = "@" + sanitizeGitHubUsername(sn.Username)
	}

	if sn.Configured && sn.LatestCI != nil {
		ciLbl := githubCIStatusLabel(sn.LatestCI, tr)
		ciW := c.MeasureUIText(ciLbl, 8.6*s, fwBold) + 20*s
		if ciW < 54*s {
			ciW = 54 * s
		}
		if ciW > 96*s {
			ciW = 96 * s
		}
		ciH := 18 * s
		ciX := cw - padX - ciW
		ciY := padY
		c.FillRoundedRect(ciX, ciY, ciW, ciH, ciH/2, rgbaCol(ciCol.R, ciCol.G, ciCol.B, 28))
		c.FillCircle(ciX+8*s, ciY+ciH/2, 2.6*s, ciCol)
		c.DrawUIText(ciLbl, ciX+13*s, ciY, ciW-16*s, ciH, 8.6*s, fwBold, ciCol, dtCenter)
		c.DrawUIText(titleTxt, textX, padY-1*s, ciX-textX-6*s, 18*s, 11.4*s, fwBold, pal.fg, dtLeft)
	} else {
		c.DrawUIText(titleTxt, textX, padY-1*s, cw-textX-padX, 18*s, 11.4*s, fwBold, pal.fg, dtLeft)
	}

	// Subtitle: last repo or setup hint
	subTxt := tr.GitHubNotConfigured
	if sn.Configured {
		if strings.TrimSpace(sn.LastRepo) != "" {
			subTxt = sn.LastRepo
		} else {
			subTxt = fmt.Sprintf(tr.GitHubTodayFmt, sn.TodayCommits)
		}
	}
	c.DrawUIText(subTxt, textX, padY+16*s, cw-textX-padX, 14*s, 9.4*s, fwRegular, pal.muted, dtLeft)

	// Bottom summary card: Today commits + Week & Open PRs
	barY := padY + iconBox + 10*s
	barH := ch - barY - 10*s
	if barH < 28*s {
		barH = 28 * s
	}
	c.FillRoundedRect(padX, barY, cw-padX*2, barH, 9*s, pal.cardBg)
	c.StrokeRoundedRect(padX, barY, cw-padX*2, barH, 9*s, 1*s, pal.cardBorder)

	if !sn.Configured {
		c.DrawUIText(tr.GitHubSetupSubtitle, padX+9*s, barY, cw-padX*2-18*s, barH, 9.2*s, fwMedium, pal.muted, dtLeft)
		return
	}

	todayTxt := fmt.Sprintf(tr.GitHubTodayFmt, sn.TodayCommits)
	weekTxt := fmt.Sprintf(tr.GitHubWeekFmt, sn.WeekCommits, sn.OpenPRs)
	todayW := c.MeasureUIText(todayTxt, 9.4*s, fwBold) + 12*s
	if todayW < 70*s {
		todayW = 70 * s
	}
	if todayW > (cw-padX*2)*0.48 {
		todayW = (cw - padX*2) * 0.48
	}
	c.DrawUIText(todayTxt, padX+9*s, barY, todayW, barH, 9.4*s, fwBold, ghGreen, dtLeft)
	c.DrawUIText(weekTxt, padX+9*s+todayW, barY, cw-padX*2-todayW-18*s, barH, 9.0*s, fwMedium, pal.muted, dtRight)
}

func githubTooltipWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	t := activeGitHubTooltip
	switch msg {
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if t != nil {
			var rc rect
			procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			if rc.Right > 0 && rc.Bottom > 0 {
				t.render(hdc, int(rc.Right), int(rc.Bottom))
			}
		}
		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0

	case wmEraseBkgnd:
		return 1
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}
