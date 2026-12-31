//go:build windows

package ui

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"vylt/internal/config"
	"vylt/internal/github"
	"vylt/internal/i18n"
	"vylt/internal/study"
)

const (
	githubFlyoutWidthLog  float32 = 364
	timerGitHubFlyoutAnim         = 65
	timerGitHubFlyoutBlink        = 66

	ghFieldNone  = 0
	ghFieldUser  = 1
	ghFieldToken = 2

	ghHeatmapCommits = 0
	ghHeatmapFocus   = 1
	ghHeatmapAll     = 2

	githubCreateTokenURL = "https://github.com/settings/tokens/new?scopes=read:user,repo&description=Vylt"
)

// GitHubFlyout renders Vylt's dedicated Nordic Bento GitHub panel (364px),
// anchored cleanly above the taskbar GitHubWidget, featuring the inline account
// connection form, live metrics, clickable CI / PRs / recent activity, and a
// unified 28-day Commits | Focus | All heatmap.
type GitHubFlyout struct {
	hwnd           uintptr
	hInstance      uintptr
	ghMgr          *github.Manager
	cfg            *config.Store
	ghSnap         github.Snapshot
	studySnap      study.Snapshot
	onHide         func()
	onImportGH     func()
	onSaveGH       func(username, token string)
	onRefreshGH    func()
	onDisconnectGH func()

	// Unified 28-day heatmap mode: 0=Commits, 1=Focus, 2=All
	ghHeatmapMode int

	// Inline GitHub setup/edit form state
	ghEditing     bool
	ghActiveField int
	ghUserDraft   string
	ghTokenDraft  string
	ghSelectAll   bool
	ghFormError   string
	ghImporting   bool

	// Blinking caret state for inline inputs
	caretVisible bool
	blinkTimerOn bool

	scale        float32
	hitAreas     []hitArea
	hoverID      string
	focusIdx     int
	tracking     bool
	lastHideTime time.Time
	anchorX      int32
	anchorY      int32
	anchorMonH   uintptr
	lastWinH     int32
	backbuf      *canvas

	// Smooth Windows 11 slide + fade open animation (~120ms)
	animActive  bool
	animStart   time.Time
	animTargetX int32
	animTargetY int32
	animSlidePx int32
}

var activeGitHubFlyout *GitHubFlyout

func newGitHubFlyout(hInstance uintptr, ghMgr *github.Manager, cfg *config.Store) (*GitHubFlyout, error) {
	f := &GitHubFlyout{
		hInstance: hInstance,
		ghMgr:     ghMgr,
		cfg:       cfg,
		scale:     1.0,
		focusIdx:  -1,
	}
	if ghMgr != nil {
		f.ghSnap = ghMgr.Snapshot()
	}
	activeGitHubFlyout = f

	className, _ := syscall.UTF16PtrFromString("VyltGitHubFlyoutWnd")
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   syscall.NewCallback(githubFlyoutWndProc),
		HInstance:     hInstance,
		HCursor:       cursor,
		LpszClassName: className,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	title, _ := syscall.UTF16PtrFromString("Vylt GitHub")
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWin,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		wsPopup,
		0, 0, 364, 420,
		0, 0, hInstance, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW github flyout failed: %w", err)
	}
	f.hwnd = hwnd
	f.applyStyling()
	return f, nil
}

// formatShortDate formats an ISO date ("2006-01-02") as a short localized date (e.g. "30 dez" / "30 Dec").
func formatShortDate(isoDate string) string {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(isoDate))
	if err != nil {
		return isoDate
	}
	ptMonths := [12]string{"jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"}
	enMonths := [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	m := int(t.Month()) - 1
	if m < 0 || m >= 12 {
		return isoDate
	}
	if i18n.Current() == "pt" {
		return fmt.Sprintf("%02d %s", t.Day(), ptMonths[m])
	}
	return fmt.Sprintf("%02d %s", t.Day(), enMonths[m])
}

// sanitizeGitHubUsername extracts a clean GitHub username candidate from raw user input
// or a pasted profile URL (e.g. "https://github.com/octocat" -> "octocat", "@octocat" -> "octocat").
func sanitizeGitHubUsername(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	for _, prefix := range []string{
		"https://www.github.com/",
		"http://www.github.com/",
		"https://github.com/",
		"http://github.com/",
		"www.github.com/",
		"github.com/",
	} {
		if strings.HasPrefix(lower, prefix) {
			s = s[len(prefix):]
			if idx := strings.IndexAny(s, "/?#"); idx >= 0 {
				s = s[:idx]
			}
			break
		}
	}
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "@")
	return strings.TrimSpace(s)
}

// isValidGitHubUsername checks GitHub's official username rules:
// 1..39 ASCII alphanumeric characters or single hyphens, no leading/trailing hyphen, no "--".
func isValidGitHubUsername(user string) bool {
	if len(user) == 0 || len(user) > 39 {
		return false
	}
	if user[0] == '-' || user[len(user)-1] == '-' {
		return false
	}
	prevHyphen := false
	for i := 0; i < len(user); i++ {
		c := user[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if isAlphaNum {
			prevHyphen = false
			continue
		}
		if c == '-' {
			if prevHyphen {
				return false
			}
			prevHyphen = true
			continue
		}
		return false
	}
	return true
}

func maskGitHubToken(tok string) string {
	if tok == "" {
		return ""
	}
	for _, pref := range []string{"github_pat_", "ghp_", "gho_", "ghu_", "ghs_", "ghr_"} {
		if strings.HasPrefix(tok, pref) {
			rest := len(tok) - len(pref)
			if rest > 10 {
				rest = 10
			}
			if rest < 1 {
				return pref
			}
			return pref + strings.Repeat("•", rest)
		}
	}
	n := len(tok)
	if n > 14 {
		n = 14
	}
	return strings.Repeat("•", n)
}

func localizeGitHubError(code string, tr i18n.Strings) string {
	switch strings.TrimSpace(code) {
	case "":
		return ""
	case github.ErrUserNotFound.Error():
		return tr.GitHubErrNotFound
	case github.ErrInvalidToken.Error():
		return tr.GitHubErrInvalidToken
	case github.ErrRateLimited.Error():
		return tr.GitHubErrRateLimit
	case github.ErrNetwork.Error():
		return tr.GitHubErrNetwork
	default:
		return code
	}
}

func focusMinutesToHeatmapLevel(mins int) int {
	switch {
	case mins <= 0:
		return 0
	case mins <= 24:
		return 1
	case mins <= 49:
		return 2
	case mins <= 99:
		return 3
	default:
		return 4
	}
}

func githubHeatmapColor(level int, light bool) rgba {
	if light {
		switch level {
		case 1:
			return rgb(167, 243, 208)
		case 2:
			return rgb(52, 211, 153)
		case 3:
			return rgb(16, 185, 129)
		case 4:
			return rgb(5, 150, 105)
		default:
			return rgbaCol(15, 23, 42, 18)
		}
	}
	switch level {
	case 1:
		return rgbaCol(16, 185, 129, 72)
	case 2:
		return rgbaCol(16, 185, 129, 130)
	case 3:
		return rgb(16, 185, 129)
	case 4:
		return rgb(52, 211, 153)
	default:
		return rgbaCol(255, 255, 255, 18)
	}
}

func focusHeatmapColor(level int, light bool) rgba {
	if light {
		switch level {
		case 1:
			return rgb(199, 210, 254)
		case 2:
			return rgb(129, 140, 248)
		case 3:
			return rgb(99, 102, 241)
		case 4:
			return rgb(67, 56, 202)
		default:
			return rgbaCol(15, 23, 42, 18)
		}
	}
	switch level {
	case 1:
		return rgbaCol(129, 140, 248, 72)
	case 2:
		return rgbaCol(129, 140, 248, 130)
	case 3:
		return rgb(99, 102, 241)
	case 4:
		return rgb(129, 140, 248)
	default:
		return rgbaCol(255, 255, 255, 18)
	}
}

func combinedHeatmapColor(level int, light bool) rgba {
	if light {
		switch level {
		case 1:
			return rgb(165, 243, 252)
		case 2:
			return rgb(34, 211, 238)
		case 3:
			return rgb(6, 182, 212)
		case 4:
			return rgb(13, 148, 136)
		default:
			return rgbaCol(15, 23, 42, 18)
		}
	}
	switch level {
	case 1:
		return rgbaCol(34, 211, 238, 72)
	case 2:
		return rgbaCol(34, 211, 238, 130)
	case 3:
		return rgb(20, 184, 166)
	case 4:
		return rgb(45, 212, 191)
	default:
		return rgbaCol(255, 255, 255, 18)
	}
}

func heatmapColorForMode(mode, level int, light bool) rgba {
	switch mode {
	case ghHeatmapFocus:
		return focusHeatmapColor(level, light)
	case ghHeatmapAll:
		return combinedHeatmapColor(level, light)
	default:
		return githubHeatmapColor(level, light)
	}
}

func (f *GitHubFlyout) applyStyling() {
	if f == nil || f.hwnd == 0 {
		return
	}
	pal := flyoutPaletteForTheme(effectiveThemePref(f.cfg), isEffectiveAppsLightTheme(f.cfg), false)
	dark := pal.dwmDark
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)
	round := int32(dwmwcpRound)
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&round)), 4)
	defBdr := uint32(dwmwaColorDefault)
	procDwmSetWindowAttribute.Call(f.hwnd, dwmwaBorderColor, uintptr(unsafe.Pointer(&defBdr)), 4)
}

func (f *GitHubFlyout) RefreshTheme() {
	if f == nil {
		return
	}
	f.applyStyling()
	if f.IsVisible() {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *GitHubFlyout) IsVisible() bool {
	return f != nil && f.hwnd != 0 && isWinVisible(f.hwnd)
}

func (f *GitHubFlyout) RefreshUI() {
	if f == nil || !f.IsVisible() {
		return
	}
	f.syncWindowHeight()
	procInvalidateRect.Call(f.hwnd, 0, 0)
}

// SetSnapshot updates the cached GitHub snapshot and refreshes the flyout if visible.
func (f *GitHubFlyout) SetSnapshot(sn github.Snapshot) {
	if f == nil {
		return
	}
	wasConfigured := f.ghSnap.Configured
	f.ghSnap = sn.Clone()
	if f.ghSnap.Configured && !wasConfigured {
		f.ghEditing = false
		f.ghActiveField = ghFieldNone
		f.ghFormError = ""
		f.ghImporting = false
		f.syncCaretBlinkTimer()
	}
	if !f.ghSnap.Configured && f.ghUserDraft == "" && f.cfg != nil {
		f.ghUserDraft = sanitizeGitHubUsername(f.cfg.Get().GitHubUsername)
	}
	if f.IsVisible() {
		f.syncWindowHeight()
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

// SetStudySnapshot updates the cached Study snapshot (Last28Days) for the unified heatmap.
func (f *GitHubFlyout) SetStudySnapshot(sn study.Snapshot) {
	if f == nil {
		return
	}
	f.studySnap = sn
	if f.IsVisible() {
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

// SetFormError displays an inline validation or import error inside the GitHub setup form.
func (f *GitHubFlyout) SetFormError(msg string) {
	if f == nil {
		return
	}
	f.ghFormError = strings.TrimSpace(msg)
	f.ghImporting = false
	if f.IsVisible() {
		f.syncWindowHeight()
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

// SetImportResult completes an async gh CLI import attempt on the UI thread.
func (f *GitHubFlyout) SetImportResult(errMsg string) {
	if f == nil {
		return
	}
	f.ghImporting = false
	if strings.TrimSpace(errMsg) != "" {
		f.ghFormError = strings.TrimSpace(errMsg)
	} else {
		f.ghFormError = ""
		f.ghEditing = false
		f.ghActiveField = ghFieldNone
		f.ghTokenDraft = ""
		f.syncCaretBlinkTimer()
	}
	if f.IsVisible() {
		f.syncWindowHeight()
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
}

func (f *GitHubFlyout) showingForm() bool {
	return !f.ghSnap.Configured || f.ghEditing
}

func (f *GitHubFlyout) isTextInputActive() bool {
	return f != nil && f.showingForm() && f.ghActiveField != ghFieldNone
}

func (f *GitHubFlyout) syncCaretBlinkTimer() {
	if f == nil {
		return
	}
	want := f.isTextInputActive()
	if want {
		f.caretVisible = true
		if f.hwnd != 0 && !f.blinkTimerOn {
			procSetTimer.Call(f.hwnd, timerGitHubFlyoutBlink, 530, 0)
			f.blinkTimerOn = true
		}
		return
	}
	f.caretVisible = false
	if f.hwnd != 0 && f.blinkTimerOn {
		procKillTimer.Call(f.hwnd, timerGitHubFlyoutBlink)
		f.blinkTimerOn = false
	}
}

func (f *GitHubFlyout) releaseBackbuf() {
	if f.backbuf != nil {
		f.backbuf.Close()
		f.backbuf = nil
	}
}

func (f *GitHubFlyout) Hide() {
	if f == nil || f.hwnd == 0 {
		return
	}
	if !f.IsVisible() {
		f.releaseBackbuf()
		return
	}
	f.animActive = false
	f.focusIdx = -1
	f.ghActiveField = ghFieldNone
	f.blinkTimerOn = false
	f.caretVisible = false
	procKillTimer.Call(f.hwnd, timerGitHubFlyoutAnim)
	procKillTimer.Call(f.hwnd, timerGitHubFlyoutBlink)
	procShowWindow.Call(f.hwnd, swHide)
	f.lastHideTime = time.Now()
	f.releaseBackbuf()
	if f.onHide != nil {
		f.onHide()
	}
}

func (f *GitHubFlyout) ToggleAt(anchorX, anchorY int32, monH uintptr) {
	if f == nil || f.hwnd == 0 {
		return
	}
	if f.IsVisible() {
		f.Hide()
		return
	}
	if time.Since(f.lastHideTime) < 220*time.Millisecond {
		return
	}
	if activeGitHubWidget != nil {
		activeGitHubWidget.HideTooltip()
	}
	f.ShowAt(anchorX, anchorY, monH)
}

func (f *GitHubFlyout) desiredLogicalHeight() float32 {
	// header(48) + gap(6) = 54
	const topH float32 = 54

	if f.showingForm() {
		errExtra := float32(0)
		if f.ghFormError != "" {
			errExtra = 24
		}
		// SetupFormCard(248 + errExtra) + botPad(12)
		return topH + 248 + errExtra + 12
	}

	ciExtra := float32(0)
	if f.ghSnap.LatestCI != nil {
		ciExtra = 26
	}
	errExtra := float32(0)
	if f.ghSnap.Error != "" {
		errExtra = 28
	}
	prExtra := float32(0)
	if len(f.ghSnap.OpenPRItems) > 0 {
		prRows := len(f.ghSnap.OpenPRItems)
		if prRows > 2 {
			prRows = 2
		}
		prExtra = 10 + float32(30+prRows*24)
	}
	recentRows := len(f.ghSnap.Recent)
	if recentRows == 0 {
		recentRows = 1
	}
	if recentRows > 3 {
		recentRows = 3
	}
	// ProfileMetricsCard(132+ciExtra+errExtra) + gap(10) + HeatmapCard(114) + prExtra + gap(10) + RecentCard(34 + recentRows*26) + botPad(12)
	return topH + 132 + ciExtra + errExtra + 10 + 114 + prExtra + 10 + float32(34+recentRows*26) + 12
}

func (f *GitHubFlyout) syncWindowHeight() {
	if f == nil || f.hwnd == 0 {
		return
	}
	wantH := int32(f.desiredLogicalHeight() * f.scale)
	if wantH == f.lastWinH {
		return
	}
	w := int32(githubFlyoutWidthLog * f.scale)
	wa := workAreaForMonitor(f.anchorMonH)
	edge := inferAnchorEdge(wa, f.anchorX, f.anchorY)
	x, y := computeAnchoredPopupPos(wa, w, wantH, f.anchorX, f.anchorY, edge, int32(10*f.scale), int32(8*f.scale))
	f.lastWinH = wantH
	f.animTargetX = x
	f.animTargetY = y
	procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(x), uintptr(y), uintptr(w), uintptr(wantH), swpNoActivate)
}

func (f *GitHubFlyout) ShowAt(anchorX, anchorY int32, monH uintptr) {
	if f == nil || f.hwnd == 0 {
		return
	}
	f.anchorX = anchorX
	f.anchorY = anchorY
	f.anchorMonH = monH
	f.focusIdx = -1

	if !f.ghSnap.Configured && f.ghUserDraft == "" && f.cfg != nil {
		f.ghUserDraft = sanitizeGitHubUsername(f.cfg.Get().GitHubUsername)
	}

	s := dpiScaleForHwnd(f.hwnd)
	if s <= 0 {
		s = 1.0
	}
	f.scale = s
	f.applyStyling()

	w := int32(githubFlyoutWidthLog * s)
	h := int32(f.desiredLogicalHeight() * s)
	f.lastWinH = h

	wa := workAreaForMonitor(monH)
	edge := inferAnchorEdge(wa, anchorX, anchorY)
	x, y := computeAnchoredPopupPos(wa, w, h, anchorX, anchorY, edge, int32(10*s), int32(8*s))

	slide := int32(10 * s)
	startY := y + slide
	if edge == taskbarEdgeTop {
		startY = y - slide
	}
	f.animActive = true
	f.animStart = time.Now()
	f.animTargetX = x
	f.animTargetY = y
	f.animSlidePx = startY - y

	procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(x), uintptr(startY), uintptr(w), uintptr(h), swpShowWindow)
	procSetForegroundWindow.Call(f.hwnd)
	procSetTimer.Call(f.hwnd, timerGitHubFlyoutAnim, 16, 0)
	f.syncCaretBlinkTimer()
	procInvalidateRect.Call(f.hwnd, 0, 0)
	procUpdateWindow.Call(f.hwnd)
}

type unifiedHeatmapDay struct {
	Date     string
	Commits  int
	CommitLv int
	FocusMin int
	FocusLv  int
}

func (f *GitHubFlyout) buildUnifiedHeatmapDays() [28]unifiedHeatmapDay {
	var days [28]unifiedHeatmapDay
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	ghByDate := make(map[string]github.ContributionDay, len(f.ghSnap.Heatmap))
	for _, d := range f.ghSnap.Heatmap {
		if d.Date != "" {
			ghByDate[d.Date] = d
		}
	}
	stByDate := make(map[string]study.DayRecord, len(f.studySnap.Last28Days))
	for _, d := range f.studySnap.Last28Days {
		if d.Date != "" {
			stByDate[d.Date] = d
		}
	}

	for i := 0; i < 28; i++ {
		dateStr := today.AddDate(0, 0, -(27 - i)).Format("2006-01-02")
		if i < len(f.ghSnap.Heatmap) && f.ghSnap.Heatmap[i].Date != "" {
			dateStr = f.ghSnap.Heatmap[i].Date
		} else if i < len(f.studySnap.Last28Days) && f.studySnap.Last28Days[i].Date != "" {
			dateStr = f.studySnap.Last28Days[i].Date
		}
		day := unifiedHeatmapDay{Date: dateStr}
		if g, ok := ghByDate[dateStr]; ok {
			day.Commits = g.Count
			day.CommitLv = g.Level
		} else if i < len(f.ghSnap.Heatmap) {
			day.Commits = f.ghSnap.Heatmap[i].Count
			day.CommitLv = f.ghSnap.Heatmap[i].Level
		}
		if s, ok := stByDate[dateStr]; ok {
			day.FocusMin = s.FocusMinutes
			day.FocusLv = focusMinutesToHeatmapLevel(s.FocusMinutes)
		} else if i < len(f.studySnap.Last28Days) {
			day.FocusMin = f.studySnap.Last28Days[i].FocusMinutes
			day.FocusLv = focusMinutesToHeatmapLevel(f.studySnap.Last28Days[i].FocusMinutes)
		}
		days[i] = day
	}
	return days
}

func (d unifiedHeatmapDay) levelForMode(mode int) int {
	switch mode {
	case ghHeatmapFocus:
		return d.FocusLv
	case ghHeatmapAll:
		lvl := d.CommitLv
		if d.FocusLv > lvl {
			lvl = d.FocusLv
		}
		if d.CommitLv > 0 && d.FocusLv > 0 && lvl < 4 {
			lvl++
		}
		return lvl
	default:
		return d.CommitLv
	}
}

func (f *GitHubFlyout) renderToCanvas(c *canvas, light bool) {
	s := f.scale
	if s <= 0 {
		s = 1.0
	}
	cw := float32(c.w)
	f.hitAreas = f.hitAreas[:0]

	pal := flyoutPaletteForTheme(effectiveThemePref(f.cfg), light, false)
	tr := i18n.T()
	ghGreen := rgb(52, 211, 153)
	accent := rgb(129, 140, 248)
	if light {
		ghGreen = rgb(16, 185, 129)
		accent = rgb(99, 102, 241)
	}

	c.FillAmbientBackdrop(pal, nil, nil)
	padX := 16 * s
	cardW := cw - padX*2

	// ── Header (48px) ──
	headerH := 48 * s
	iconBox := 26 * s
	iconY := (headerH - iconBox) / 2
	c.FillRoundedRect(padX, iconY, iconBox, iconBox, 8*s, pal.iconBoxBg)
	c.DrawGitBranchIcon(padX+5*s, iconY+5*s, 16*s, ghGreen)

	titleX := padX + iconBox + 8*s
	c.DrawUIText(tr.GitHubTitle, titleX, 6*s, cardW-iconBox-120*s, 18*s, 13.0*s, fwBold, pal.fg, dtLeft)
	subHdr := tr.DevModeLabel
	if f.ghSnap.Configured && strings.TrimSpace(f.ghSnap.Username) != "" {
		subHdr = "@" + sanitizeGitHubUsername(f.ghSnap.Username)
	}
	c.DrawUIText(subHdr, titleX, 25*s, cardW-iconBox-120*s, 15*s, 9.2*s, fwMedium, pal.muted, dtLeft)

	// Right header pill: CI status when configured
	if f.ghSnap.Configured && f.ghSnap.LatestCI != nil {
		ciCol := githubCIStatusColor(f.ghSnap.LatestCI, light)
		ciLbl := githubCIStatusLabel(f.ghSnap.LatestCI, tr)
		ciW := c.MeasureUIText(ciLbl, 8.8*s, fwSemibold) + 22*s
		if ciW < 64*s {
			ciW = 64 * s
		}
		if ciW > 106*s {
			ciW = 106 * s
		}
		ciH := 22 * s
		ciR := rectF{X: cw - padX - ciW, Y: (headerH - ciH) / 2, W: ciW, H: ciH}
		c.FillRoundedRect(ciR.X, ciR.Y, ciR.W, ciR.H, ciR.H/2, rgbaCol(ciCol.R, ciCol.G, ciCol.B, 28))
		c.StrokeRoundedRect(ciR.X, ciR.Y, ciR.W, ciR.H, ciR.H/2, 1*s, rgbaCol(ciCol.R, ciCol.G, ciCol.B, 96))
		c.FillCircle(ciR.X+9*s, ciR.Y+ciR.H/2, 2.8*s, ciCol)
		c.DrawUIText(ciLbl, ciR.X+14*s, ciR.Y, ciR.W-18*s, ciR.H, 8.8*s, fwSemibold, ciCol, dtCenter)
	}

	curY := headerH + 6*s

	if f.showingForm() {
		f.renderForm(c, pal, tr, accent, padX, cardW, curY, s, light)
	} else {
		f.renderConnected(c, pal, tr, accent, ghGreen, padX, cardW, curY, s, light)
	}

	if f.focusIdx >= 0 && f.focusIdx < len(f.hitAreas) && !f.isTextInputActive() {
		fr := f.hitAreas[f.focusIdx].R
		c.StrokeRoundedRect(fr.X-1*s, fr.Y-1*s, fr.W+2*s, fr.H+2*s, 8*s, 1.5*s, accent)
	}
}

func (f *GitHubFlyout) renderConnected(c *canvas, pal uiPalette, tr i18n.Strings, accent, ghGreen rgba, padX, cardW, curY, s float32, light bool) {
	gh := f.ghSnap
	innerX := padX + 12*s
	innerW := cardW - 24*s

	// ── Card 1: Profile & Metrics ──
	ciExtra := float32(0)
	if gh.LatestCI != nil {
		ciExtra = 26 * s
	}
	errExtra := float32(0)
	if gh.Error != "" {
		errExtra = 28 * s
	}
	metricsH := 132*s + ciExtra + errExtra
	c.FillElevatedCard(padX, curY, cardW, metricsH, pal.heroRadius*s, pal.heroBg, pal.heroBgBottom, pal.heroBorder, rgbaCol(0, 0, 0, 0), pal.heroBorderWidth*s)

	// Row 1: Clickable @username + mode badge
	userClean := sanitizeGitHubUsername(gh.Username)
	userLbl := "@" + userClean
	modeTxt := tr.GitHubModePublic
	modeCol := pal.heroMuted
	modeBg := rgbaCol(255, 255, 255, 14)
	if gh.Loading {
		modeTxt = tr.GitHubLoading
		modeCol = accent
		modeBg = rgbaCol(accent.R, accent.G, accent.B, 28)
	} else if gh.HasToken {
		modeTxt = tr.GitHubModePrivate
		modeCol = ghGreen
		modeBg = rgbaCol(ghGreen.R, ghGreen.G, ghGreen.B, 28)
	}
	badgeW := c.MeasureUIText(modeTxt, 8.2*s, fwSemibold) + 14*s
	if badgeW < 58*s {
		badgeW = 58 * s
	}
	if badgeW > 108*s {
		badgeW = 108 * s
	}
	badgeH := 18 * s
	badgeX := padX + cardW - 12*s - badgeW
	badgeY := curY + 12*s
	c.FillRoundedRect(badgeX, badgeY, badgeW, badgeH, badgeH/2, modeBg)
	c.DrawUIText(modeTxt, badgeX, badgeY, badgeW, badgeH, 8.2*s, fwSemibold, modeCol, dtCenter)

	profR := rectF{X: innerX, Y: curY + 10*s, W: badgeX - innerX - 6*s, H: 22 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "gh:openprofile", R: profR})
	userCol := pal.heroFg
	if f.hoverID == "gh:openprofile" {
		userCol = accent
	}
	c.DrawUIText(userLbl, profR.X, profR.Y, profR.W, profR.H, 12.6*s, fwBold, userCol, dtLeft)

	// Row 2: Action buttons (Editar | Atualizar | Desconectar)
	actY := curY + 38*s
	actH := 23 * s
	actGap := 6 * s
	actW := (innerW - actGap*2) / 3
	editR := rectF{X: innerX, Y: actY, W: actW, H: actH}
	refR := rectF{X: innerX + actW + actGap, Y: actY, W: actW, H: actH}
	discR := rectF{X: innerX + (actW+actGap)*2, Y: actY, W: actW, H: actH}
	f.hitAreas = append(f.hitAreas,
		hitArea{ID: "gh:edit", R: editR},
		hitArea{ID: "gh:refresh", R: refR},
		hitArea{ID: "gh:disconnect", R: discR},
	)

	editBg := rgbaCol(255, 255, 255, 14)
	if f.hoverID == "gh:edit" {
		editBg = rgbaCol(255, 255, 255, 26)
	}
	c.FillRoundedRect(editR.X, editR.Y, editR.W, editR.H, 6.5*s, editBg)
	c.StrokeRoundedRect(editR.X, editR.Y, editR.W, editR.H, 6.5*s, 1*s, rgbaCol(255, 255, 255, 20))
	c.DrawUIText(tr.GitHubEditBtn, editR.X, editR.Y, editR.W, editR.H, 8.8*s, fwSemibold, pal.heroFg, dtCenter)

	refBg := rgbaCol(255, 255, 255, 14)
	if f.hoverID == "gh:refresh" {
		refBg = rgbaCol(255, 255, 255, 26)
	}
	c.FillRoundedRect(refR.X, refR.Y, refR.W, refR.H, 6.5*s, refBg)
	c.StrokeRoundedRect(refR.X, refR.Y, refR.W, refR.H, 6.5*s, 1*s, rgbaCol(255, 255, 255, 20))
	c.DrawUIText(tr.GitHubRefreshNow, refR.X, refR.Y, refR.W, refR.H, 8.8*s, fwSemibold, pal.heroFg, dtCenter)

	discBg := rgbaCol(244, 63, 94, 22)
	if f.hoverID == "gh:disconnect" {
		discBg = rgbaCol(244, 63, 94, 42)
	}
	c.FillRoundedRect(discR.X, discR.Y, discR.W, discR.H, 6.5*s, discBg)
	c.StrokeRoundedRect(discR.X, discR.Y, discR.W, discR.H, 6.5*s, 1*s, rgbaCol(244, 63, 94, 64))
	c.DrawUIText(tr.GitHubDisconnect, discR.X, discR.Y, discR.W, discR.H, 8.8*s, fwSemibold, rgb(251, 113, 133), dtCenter)

	// Row 3: Metrics tiles
	tileY := curY + 70*s
	tileH := 50 * s
	tileGap := 8 * s
	leftW := innerW*0.70 - tileGap/2
	rightW := innerW*0.30 - tileGap/2

	c.FillRoundedRect(innerX, tileY, leftW, tileH, 8*s, rgbaCol(255, 255, 255, 10))
	c.StrokeRoundedRect(innerX, tileY, leftW, tileH, 8*s, 1*s, rgbaCol(255, 255, 255, 18))
	todayTxt := fmt.Sprintf(tr.GitHubTodayFmt, gh.TodayCommits)
	weekTxt := fmt.Sprintf(tr.GitHubWeekFmt, gh.WeekCommits, gh.OpenPRs)
	c.DrawUIText(todayTxt, innerX+10*s, tileY+7*s, leftW-20*s, 18*s, 11.4*s, fwBold, ghGreen, dtLeft)
	c.DrawUIText(weekTxt, innerX+10*s, tileY+27*s, leftW-20*s, 15*s, 9.2*s, fwMedium, pal.heroMuted, dtLeft)

	stX := innerX + leftW + tileGap
	c.FillRoundedRect(stX, tileY, rightW, tileH, 8*s, rgbaCol(255, 255, 255, 10))
	c.StrokeRoundedRect(stX, tileY, rightW, tileH, 8*s, 1*s, rgbaCol(255, 255, 255, 18))
	c.DrawUIText(fmt.Sprintf("%dd", gh.StreakDays), stX, tileY+6*s, rightW, 20*s, 13.5*s, fwBold, accent, dtCenter)
	c.DrawUIText("streak", stX, tileY+28*s, rightW, 14*s, 8.6*s, fwMedium, pal.heroMuted, dtCenter)

	// Optional clickable Latest CI status row
	nextRowY := curY + 126*s
	if gh.LatestCI != nil {
		ci := gh.LatestCI
		ciR := rectF{X: innerX, Y: nextRowY, W: innerW, H: 22 * s}
		f.hitAreas = append(f.hitAreas, hitArea{ID: "gh:ci", R: ciR})

		ciDotCol := githubCIStatusColor(ci, light)
		ciStatusTxt := githubCIStatusLabel(ci, tr)
		ciBg := rgbaCol(ciDotCol.R, ciDotCol.G, ciDotCol.B, 22)
		if f.hoverID == "gh:ci" {
			ciBg = rgbaCol(ciDotCol.R, ciDotCol.G, ciDotCol.B, 38)
		}
		c.FillRoundedRect(ciR.X, ciR.Y, ciR.W, ciR.H, 6*s, ciBg)
		c.StrokeRoundedRect(ciR.X, ciR.Y, ciR.W, ciR.H, 6*s, 1*s, rgbaCol(ciDotCol.R, ciDotCol.G, ciDotCol.B, 78))
		c.FillCircle(ciR.X+9*s, ciR.Y+ciR.H/2, 3.0*s, ciDotCol)

		stW := c.MeasureUIText(ciStatusTxt, 8.2*s, fwBold) + 10*s
		if stW < 46*s {
			stW = 46 * s
		}
		wfTxt := strings.TrimSpace(ci.Workflow)
		if wfTxt == "" {
			wfTxt = tr.GitHubCILabel
		}
		c.DrawUIText(wfTxt, ciR.X+17*s, ciR.Y, ciR.W-17*s-stW-4*s, ciR.H, 8.6*s, fwSemibold, pal.heroFg, dtLeft)
		c.DrawUIText(ciStatusTxt, ciR.X+ciR.W-stW-4*s, ciR.Y, stW, ciR.H, 8.2*s, fwBold, ciDotCol, dtRight)
		nextRowY += 26 * s
	}

	// Friendly localized error banner if API returned an error
	if gh.Error != "" {
		errY := nextRowY
		errH := 22 * s
		c.FillRoundedRect(innerX, errY, innerW, errH, 6*s, rgbaCol(245, 158, 11, 28))
		c.StrokeRoundedRect(innerX, errY, innerW, errH, 6*s, 1*s, rgbaCol(245, 158, 11, 96))
		c.DrawUIText(localizeGitHubError(gh.Error, tr), innerX+8*s, errY, innerW-16*s, errH, 8.6*s, fwSemibold, rgb(251, 191, 36), dtLeft)
	}

	curY += metricsH + 10*s

	// ── Card 2: Unified 28-Day Heatmap (114px) with Commits | Focus | All toggle ──
	heatH := 114 * s
	c.FillElevatedCard(padX, curY, cardW, heatH, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, pal.cardTopSheen, pal.borderWidth*s)

	// Top row: Title + Hover readout OR Less ■■■■■ More legend
	c.DrawUIText(tr.GitHubHeatmapTitle, innerX, curY+8*s, innerW*0.44, 15*s, 9.8*s, fwSemibold, pal.muted, dtLeft)

	days := f.buildUnifiedHeatmapDays()
	hoverDayIdx := -1
	if strings.HasPrefix(f.hoverID, "gh:day:") {
		var parsed int
		if _, err := fmt.Sscanf(f.hoverID, "gh:day:%d", &parsed); err == nil && parsed >= 0 && parsed < 28 {
			hoverDayIdx = parsed
		}
	}

	modeAccent := ghGreen
	if f.ghHeatmapMode == ghHeatmapFocus {
		modeAccent = accent
	} else if f.ghHeatmapMode == ghHeatmapAll {
		modeAccent = rgb(45, 212, 191)
		if light {
			modeAccent = rgb(13, 148, 136)
		}
	}

	if hoverDayIdx >= 0 && hoverDayIdx < len(days) {
		day := days[hoverDayIdx]
		shortD := formatShortDate(day.Date)
		var dayTxt string
		switch f.ghHeatmapMode {
		case ghHeatmapFocus:
			dayTxt = fmt.Sprintf(tr.GitHubDayFocusFmt, shortD, day.FocusMin)
		case ghHeatmapAll:
			dayTxt = fmt.Sprintf(tr.GitHubDayAllFmt, shortD, day.Commits, day.FocusMin)
		default:
			dayTxt = fmt.Sprintf(tr.GitHubDayCommitsFmt, shortD, day.Commits)
		}
		c.DrawUIText(dayTxt, innerX+innerW*0.42, curY+8*s, innerW*0.58, 15*s, 8.6*s, fwSemibold, modeAccent, dtRight)
	} else {
		moreW := c.MeasureUIText(tr.GitHubHeatmapMore, 7.8*s, fwMedium) + 2*s
		lessW := c.MeasureUIText(tr.GitHubHeatmapLess, 7.8*s, fwMedium) + 2*s
		sqSz := 7.2 * s
		sqGap := 2.4 * s
		sqTotalW := 5*sqSz + 4*sqGap
		moreX := padX + cardW - 12*s - moreW
		sqStartX := moreX - 4*s - sqTotalW
		lessX := sqStartX - 4*s - lessW
		legY := curY + 9*s
		c.DrawUIText(tr.GitHubHeatmapLess, lessX, legY, lessW, 13*s, 7.8*s, fwMedium, pal.faint, dtRight)
		for lvl := 0; lvl <= 4; lvl++ {
			sx := sqStartX + float32(lvl)*(sqSz+sqGap)
			c.FillRoundedRect(sx, legY+2.5*s, sqSz, sqSz, 2*s, heatmapColorForMode(f.ghHeatmapMode, lvl, light))
		}
		c.DrawUIText(tr.GitHubHeatmapMore, moreX, legY, moreW, 13*s, 7.8*s, fwMedium, pal.faint, dtLeft)
	}

	// Row 2: Segmented mode switcher (Commits | Foco | Tudo)
	segY := curY + 27*s
	segH := 20 * s
	segGap := 4 * s
	segW := (innerW - segGap*2) / 3
	hmModes := []struct {
		mode  int
		id    string
		label string
	}{
		{ghHeatmapCommits, "gh:hm:commits", tr.GitHubHeatmapCommits},
		{ghHeatmapFocus, "gh:hm:focus", tr.GitHubHeatmapFocus},
		{ghHeatmapAll, "gh:hm:all", tr.GitHubHeatmapAll},
	}
	for i, hm := range hmModes {
		mr := rectF{X: innerX + float32(i)*(segW+segGap), Y: segY, W: segW, H: segH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: hm.id, R: mr})
		active := f.ghHeatmapMode == hm.mode
		bg := pal.subtleBtnBg
		bdr := pal.cardBorder
		fg := pal.muted
		if active {
			bg = rgbaCol(modeAccent.R, modeAccent.G, modeAccent.B, 30)
			bdr = rgbaCol(modeAccent.R, modeAccent.G, modeAccent.B, 110)
			fg = modeAccent
		} else if f.hoverID == hm.id {
			bg = pal.hoverBg
			fg = pal.fg
		}
		c.FillRoundedRect(mr.X, mr.Y, mr.W, mr.H, 6*s, bg)
		c.StrokeRoundedRect(mr.X, mr.Y, mr.W, mr.H, 6*s, 1*s, bdr)
		c.DrawUIText(hm.label, mr.X+2*s, mr.Y, mr.W-4*s, mr.H, 8.4*s, fwSemibold, fg, dtCenter)
	}

	// 14×2 grid of rounded squares with per-day hover hitAreas
	cols := 14
	rows := 2
	cellGap := 3.5 * s
	cellSz := (innerW - float32(cols-1)*cellGap) / float32(cols)
	if cellSz > 18*s {
		cellSz = 18 * s
	}
	gridW := float32(cols)*cellSz + float32(cols-1)*cellGap
	gridX := innerX + (innerW-gridW)/2
	gridY := curY + 55*s
	for i := 0; i < cols*rows; i++ {
		lvl := days[i].levelForMode(f.ghHeatmapMode)
		cx := gridX + float32(i%cols)*(cellSz+cellGap)
		cy := gridY + float32(i/cols)*(cellSz+cellGap)
		dayID := fmt.Sprintf("gh:day:%d", i)
		f.hitAreas = append(f.hitAreas, hitArea{ID: dayID, R: rectF{X: cx, Y: cy, W: cellSz, H: cellSz}})
		c.FillRoundedRect(cx, cy, cellSz, cellSz, 3.5*s, heatmapColorForMode(f.ghHeatmapMode, lvl, light))
		if i == hoverDayIdx {
			c.StrokeRoundedRect(cx, cy, cellSz, cellSz, 3.5*s, 1.5*s, modeAccent)
		}
	}

	curY += heatH + 10*s

	// ── Optional Card 3: Open Pull Requests (up to 2 clickable rows) ──
	if len(gh.OpenPRItems) > 0 {
		prs := gh.OpenPRItems
		if len(prs) > 2 {
			prs = prs[:2]
		}
		prCardH := float32(30+len(prs)*24) * s
		c.FillElevatedCard(padX, curY, cardW, prCardH, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, pal.cardTopSheen, pal.borderWidth*s)
		c.DrawUIText(tr.GitHubOpenPRsTitle, innerX, curY+8*s, innerW, 15*s, 10.0*s, fwSemibold, pal.muted, dtLeft)
		py := curY + 26*s
		for i, pr := range prs {
			prID := fmt.Sprintf("gh:pr:%d", i)
			prR := rectF{X: padX + 6*s, Y: py, W: cardW - 12*s, H: 22 * s}
			f.hitAreas = append(f.hitAreas, hitArea{ID: prID, R: prR})
			if f.hoverID == prID {
				c.FillRoundedRect(prR.X, prR.Y, prR.W, prR.H, 6*s, pal.hoverBg)
			}
			c.FillCircle(innerX+4*s, py+11*s, 2.6*s, accent)
			prLine := fmt.Sprintf("#%d %s", pr.Number, pr.Title)
			c.DrawUIText(prLine, innerX+12*s, py, innerW-16*s, 22*s, 9.2*s, fwMedium, pal.fg, dtLeft)
			py += 24 * s
		}
		curY += prCardH + 10*s
	}

	// ── Card 4: Recent Activity (clickable rows) ──
	rec := gh.Recent
	if len(rec) > 3 {
		rec = rec[:3]
	}
	recRows := len(rec)
	if recRows == 0 {
		recRows = 1
	}
	recH := float32(34+recRows*26) * s
	c.FillElevatedCard(padX, curY, cardW, recH, pal.cardRadius*s, pal.cardBg, pal.cardBgBottom, pal.cardBorder, pal.cardTopSheen, pal.borderWidth*s)
	c.DrawUIText(tr.GitHubRecentTitle, innerX, curY+9*s, innerW, 15*s, 10.0*s, fwSemibold, pal.muted, dtLeft)

	ry := curY + 28*s
	if len(rec) == 0 {
		c.DrawUIText("—", innerX, ry, innerW, 20*s, 9.6*s, fwRegular, pal.faint, dtLeft)
	} else {
		for i, ev := range rec {
			recID := fmt.Sprintf("gh:recent:%d", i)
			recR := rectF{X: padX + 6*s, Y: ry, W: cardW - 12*s, H: 22 * s}
			f.hitAreas = append(f.hitAreas, hitArea{ID: recID, R: recR})
			if f.hoverID == recID && ev.URL != "" {
				c.FillRoundedRect(recR.X, recR.Y, recR.W, recR.H, 6*s, pal.hoverBg)
			}
			repo := ev.Repo
			if idx := strings.IndexByte(repo, '/'); idx >= 0 && idx+1 < len(repo) {
				repo = repo[idx+1:]
			}
			line := repo
			if ev.Message != "" {
				line = repo + " · " + ev.Message
			}
			c.FillCircle(innerX+4*s, ry+11*s, 2.6*s, ghGreen)
			c.DrawUIText(line, innerX+12*s, ry, innerW-16*s, 22*s, 9.4*s, fwMedium, pal.fg, dtLeft)
			ry += 26 * s
		}
	}
}

func (f *GitHubFlyout) renderForm(c *canvas, pal uiPalette, tr i18n.Strings, accent rgba, padX, cardW, curY, s float32, light bool) {
	innerX := padX + 14*s
	innerW := cardW - 28*s
	errExtra := float32(0)
	if f.ghFormError != "" {
		errExtra = 24 * s
	}
	cardH := 248*s + errExtra
	c.FillElevatedCard(padX, curY, cardW, cardH, pal.heroRadius*s, pal.heroBg, pal.heroBgBottom, pal.heroBorder, rgbaCol(0, 0, 0, 0), pal.heroBorderWidth*s)

	// Title + subtitle
	c.DrawUIText(tr.GitHubSetupTitle, innerX, curY+14*s, innerW, 18*s, 12.6*s, fwBold, pal.heroFg, dtLeft)
	c.DrawUIText(tr.GitHubSetupSubtitle, innerX, curY+34*s, innerW, 15*s, 9.2*s, fwRegular, pal.heroMuted, dtLeft)

	inputBg := rgbaCol(0, 0, 0, 48)
	inputBdrIdle := rgbaCol(255, 255, 255, 28)
	if light {
		inputBg = rgbaCol(255, 255, 255, 22)
		inputBdrIdle = rgbaCol(255, 255, 255, 42)
	}

	// ── Input 1: GitHub Username ──
	uLblY := curY + 58*s
	c.DrawUIText(tr.GitHubUserLabel, innerX, uLblY, innerW, 14*s, 9.0*s, fwSemibold, pal.heroFg, dtLeft)

	uBoxY := curY + 75*s
	boxH := 30 * s
	uBoxR := rectF{X: innerX, Y: uBoxY, W: innerW, H: boxH}
	uFocused := f.ghActiveField == ghFieldUser
	uBdr := inputBdrIdle
	uBdrW := 1.0 * s
	if uFocused {
		uBdr = accent
		uBdrW = 1.4 * s
	} else if f.hoverID == "gh:field:user" {
		uBdr = rgbaCol(255, 255, 255, 56)
	}
	c.FillRoundedRect(uBoxR.X, uBoxR.Y, uBoxR.W, uBoxR.H, 8*s, inputBg)
	c.StrokeRoundedRect(uBoxR.X, uBoxR.Y, uBoxR.W, uBoxR.H, 8*s, uBdrW, uBdr)

	atCol := pal.heroMuted
	if uFocused {
		atCol = accent
	}
	c.DrawUIText("@", uBoxR.X+9*s, uBoxR.Y, 14*s, boxH, 10.4*s, fwBold, atCol, dtLeft)

	uRightPad := 10 * s
	if f.ghUserDraft != "" {
		clrSz := 18 * s
		clrR := rectF{X: uBoxR.X + uBoxR.W - 6*s - clrSz, Y: uBoxR.Y + (boxH-clrSz)/2, W: clrSz, H: clrSz}
		f.hitAreas = append(f.hitAreas, hitArea{ID: "gh:clear:user", R: clrR})
		clrCol := pal.heroMuted
		if f.hoverID == "gh:clear:user" {
			c.FillRoundedRect(clrR.X, clrR.Y, clrR.W, clrR.H, 5*s, rgbaCol(255, 255, 255, 22))
			clrCol = pal.heroFg
		}
		c.DrawUIText("×", clrR.X, clrR.Y-0.5*s, clrR.W, clrR.H, 11.0*s, fwBold, clrCol, dtCenter)
		uRightPad = clrSz + 10*s
	}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "gh:field:user", R: rectF{X: uBoxR.X, Y: uBoxR.Y, W: uBoxR.W - uRightPad, H: uBoxR.H}})

	uText := f.ghUserDraft
	uTxtCol := pal.heroFg
	if uText == "" {
		if uFocused && f.caretVisible {
			uText = "|"
			uTxtCol = accent
		} else {
			uText = tr.GitHubUserPlaceholder
			uTxtCol = pal.heroMuted
		}
	} else if uFocused && f.caretVisible {
		uText += "|"
	}
	c.DrawUIText(uText, uBoxR.X+23*s, uBoxR.Y, uBoxR.W-23*s-uRightPad, boxH, 9.8*s, fwMedium, uTxtCol, dtLeft)

	// ── Input 2: Optional PAT Token + "Criar token ↗" link ──
	tLblY := curY + 114*s
	linkW := c.MeasureUIText(tr.GitHubCreateTokenLink, 8.6*s, fwSemibold) + 8*s
	if linkW < 70*s {
		linkW = 70 * s
	}
	linkR := rectF{X: innerX + innerW - linkW, Y: tLblY - 1*s, W: linkW, H: 16 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "gh:createtoken", R: linkR})
	linkCol := accent
	if f.hoverID == "gh:createtoken" {
		linkCol = blendRGB(accent, rgb(255, 255, 255), 0.22)
	}
	c.DrawUIText(tr.GitHubTokenLabel, innerX, tLblY, innerW-linkW-4*s, 14*s, 9.0*s, fwSemibold, pal.heroFg, dtLeft)
	c.DrawUIText(tr.GitHubCreateTokenLink, linkR.X, linkR.Y, linkR.W, linkR.H, 8.6*s, fwSemibold, linkCol, dtRight)

	tBoxY := curY + 131*s
	tBoxR := rectF{X: innerX, Y: tBoxY, W: innerW, H: boxH}
	tFocused := f.ghActiveField == ghFieldToken
	tBdr := inputBdrIdle
	tBdrW := 1.0 * s
	if tFocused {
		tBdr = accent
		tBdrW = 1.4 * s
	} else if f.hoverID == "gh:field:token" {
		tBdr = rgbaCol(255, 255, 255, 56)
	}
	c.FillRoundedRect(tBoxR.X, tBoxR.Y, tBoxR.W, tBoxR.H, 8*s, inputBg)
	c.StrokeRoundedRect(tBoxR.X, tBoxR.Y, tBoxR.W, tBoxR.H, 8*s, tBdrW, tBdr)

	tRightPad := 10 * s
	if f.ghTokenDraft != "" {
		clrSz := 18 * s
		clrR := rectF{X: tBoxR.X + tBoxR.W - 6*s - clrSz, Y: tBoxR.Y + (boxH-clrSz)/2, W: clrSz, H: clrSz}
		f.hitAreas = append(f.hitAreas, hitArea{ID: "gh:clear:token", R: clrR})
		clrCol := pal.heroMuted
		if f.hoverID == "gh:clear:token" {
			c.FillRoundedRect(clrR.X, clrR.Y, clrR.W, clrR.H, 5*s, rgbaCol(255, 255, 255, 22))
			clrCol = pal.heroFg
		}
		c.DrawUIText("×", clrR.X, clrR.Y-0.5*s, clrR.W, clrR.H, 11.0*s, fwBold, clrCol, dtCenter)
		tRightPad = clrSz + 10*s
	}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "gh:field:token", R: rectF{X: tBoxR.X, Y: tBoxR.Y, W: tBoxR.W - tRightPad, H: tBoxR.H}})

	tText := maskGitHubToken(f.ghTokenDraft)
	tTxtCol := pal.heroFg
	if tText == "" {
		if tFocused && f.caretVisible {
			tText = "|"
			tTxtCol = accent
		} else {
			tText = tr.GitHubTokenPlaceholder
			tTxtCol = pal.heroMuted
		}
	} else if tFocused && f.caretVisible {
		tText += "|"
	}
	c.DrawUIText(tText, tBoxR.X+10*s, tBoxR.Y, tBoxR.W-10*s-tRightPad, boxH, 9.6*s, fwMedium, tTxtCol, dtLeft)

	btnY := curY + 172*s
	if f.ghFormError != "" {
		errR := rectF{X: innerX, Y: curY + 168*s, W: innerW, H: 20 * s}
		c.FillRoundedRect(errR.X, errR.Y, errR.W, errR.H, 6*s, rgbaCol(244, 63, 94, 28))
		c.StrokeRoundedRect(errR.X, errR.Y, errR.W, errR.H, 6*s, 1*s, rgbaCol(244, 63, 94, 96))
		c.DrawUIText(f.ghFormError, errR.X+8*s, errR.Y, errR.W-16*s, errR.H, 8.4*s, fwSemibold, rgb(251, 113, 133), dtLeft)
		btnY = curY + 196*s
	}

	// ── Action Buttons ──
	btnH := 28 * s
	btnGap := 6 * s
	if f.ghSnap.Configured && f.ghEditing {
		canW := innerW * 0.36
		saveW := innerW - canW - btnGap
		saveR := rectF{X: innerX, Y: btnY, W: saveW, H: btnH}
		canR := rectF{X: innerX + saveW + btnGap, Y: btnY, W: canW, H: btnH}
		f.hitAreas = append(f.hitAreas,
			hitArea{ID: "gh:save", R: saveR},
			hitArea{ID: "gh:cancel", R: canR},
		)
		saveBg := accent
		if f.hoverID == "gh:save" {
			saveBg = blendRGB(accent, rgb(255, 255, 255), 0.14)
		}
		c.FillRoundedRect(saveR.X, saveR.Y, saveR.W, saveR.H, 8*s, saveBg)
		c.DrawUIText(tr.GitHubConnectBtn, saveR.X, saveR.Y, saveR.W, saveR.H, 10.0*s, fwBold, rgb(15, 18, 28), dtCenter)

		canBg := rgbaCol(255, 255, 255, 14)
		if f.hoverID == "gh:cancel" {
			canBg = rgbaCol(255, 255, 255, 26)
		}
		c.FillRoundedRect(canR.X, canR.Y, canR.W, canR.H, 8*s, canBg)
		c.StrokeRoundedRect(canR.X, canR.Y, canR.W, canR.H, 8*s, 1*s, rgbaCol(255, 255, 255, 24))
		c.DrawUIText(tr.GitHubCancelBtn, canR.X, canR.Y, canR.W, canR.H, 9.6*s, fwSemibold, pal.heroFg, dtCenter)
	} else {
		saveR := rectF{X: innerX, Y: btnY, W: innerW, H: btnH}
		f.hitAreas = append(f.hitAreas, hitArea{ID: "gh:save", R: saveR})
		saveBg := accent
		if f.hoverID == "gh:save" {
			saveBg = blendRGB(accent, rgb(255, 255, 255), 0.14)
		}
		c.FillRoundedRect(saveR.X, saveR.Y, saveR.W, saveR.H, 8*s, saveBg)
		c.DrawUIText(tr.GitHubConnectBtn, saveR.X, saveR.Y, saveR.W, saveR.H, 10.2*s, fwBold, rgb(15, 18, 28), dtCenter)
	}

	// Row 2: Secondary button "Importar do gh CLI"
	impY := btnY + btnH + 7*s
	impR := rectF{X: innerX, Y: impY, W: innerW, H: 26 * s}
	f.hitAreas = append(f.hitAreas, hitArea{ID: "gh:import", R: impR})
	impBg := rgbaCol(255, 255, 255, 12)
	if f.hoverID == "gh:import" {
		impBg = rgbaCol(255, 255, 255, 24)
	}
	c.FillRoundedRect(impR.X, impR.Y, impR.W, impR.H, 7.5*s, impBg)
	c.StrokeRoundedRect(impR.X, impR.Y, impR.W, impR.H, 7.5*s, 1*s, rgbaCol(255, 255, 255, 22))
	impLbl := tr.GitHubImportGH
	if f.ghImporting {
		impLbl = tr.GitHubLoading
	}
	c.DrawUIText(impLbl, impR.X, impR.Y, impR.W, impR.H, 9.4*s, fwSemibold, pal.heroFg, dtCenter)
}

func (f *GitHubFlyout) submitForm() bool {
	if f == nil {
		return false
	}
	user := sanitizeGitHubUsername(f.ghUserDraft)
	if !isValidGitHubUsername(user) {
		f.ghFormError = i18n.T().GitHubInvalidUser
		f.ghActiveField = ghFieldUser
		f.syncCaretBlinkTimer()
		if f.hwnd != 0 {
			f.syncWindowHeight()
			procInvalidateRect.Call(f.hwnd, 0, 0)
		}
		return false
	}
	tok := strings.TrimSpace(f.ghTokenDraft)
	f.ghUserDraft = user
	f.ghTokenDraft = ""
	f.ghFormError = ""
	f.ghEditing = false
	f.ghActiveField = ghFieldNone
	f.ghSelectAll = false
	f.syncCaretBlinkTimer()

	if f.onSaveGH != nil {
		f.onSaveGH(user, tok)
	}
	if f.hwnd != 0 {
		f.syncWindowHeight()
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
	return true
}

func (f *GitHubFlyout) handleTextChar(ch rune) bool {
	if f == nil || !f.showingForm() || f.ghActiveField == ghFieldNone {
		return false
	}
	switch ch {
	case 0x08, 0x09, 0x0D, 0x1B:
		return true
	case 0x01: // Ctrl+A
		f.ghSelectAll = true
		return true
	case 0x7F: // Ctrl+Backspace
		if f.ghActiveField == ghFieldUser {
			f.ghUserDraft = ""
		} else if f.ghActiveField == ghFieldToken {
			f.ghTokenDraft = ""
		}
		f.ghSelectAll = false
		f.ghFormError = ""
		f.caretVisible = true
		if f.hwnd != 0 {
			procInvalidateRect.Call(f.hwnd, 0, 0)
		}
		return true
	case 0x16: // Ctrl+V paste
		return f.pasteIntoActiveField(readClipboardText())
	}

	if ch < 0x20 {
		return true
	}

	if f.ghActiveField == ghFieldUser {
		if ch == '@' && (f.ghUserDraft == "" || f.ghSelectAll) {
			return true
		}
		isValidChar := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-'
		if !isValidChar {
			return true
		}
		if f.ghSelectAll {
			f.ghUserDraft = ""
			f.ghSelectAll = false
		}
		if len(f.ghUserDraft) < 39 {
			f.ghUserDraft += string(ch)
			f.ghFormError = ""
			f.caretVisible = true
			if f.hwnd != 0 {
				procInvalidateRect.Call(f.hwnd, 0, 0)
			}
		}
		return true
	}

	if f.ghActiveField == ghFieldToken {
		if ch < 0x21 || ch > 0x7E {
			return true
		}
		if f.ghSelectAll {
			f.ghTokenDraft = ""
			f.ghSelectAll = false
		}
		if len(f.ghTokenDraft) < 120 {
			f.ghTokenDraft += string(ch)
			f.ghFormError = ""
			f.caretVisible = true
			if f.hwnd != 0 {
				procInvalidateRect.Call(f.hwnd, 0, 0)
			}
		}
		return true
	}

	return false
}

func (f *GitHubFlyout) pasteIntoActiveField(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	if f.ghActiveField == ghFieldUser {
		san := sanitizeGitHubUsername(raw)
		if !isValidGitHubUsername(san) {
			f.ghFormError = i18n.T().GitHubInvalidUser
			if f.hwnd != 0 {
				f.syncWindowHeight()
				procInvalidateRect.Call(f.hwnd, 0, 0)
			}
			return true
		}
		f.ghUserDraft = san
		f.ghSelectAll = false
		f.ghFormError = ""
		f.caretVisible = true
		if f.hwnd != 0 {
			f.syncWindowHeight()
			procInvalidateRect.Call(f.hwnd, 0, 0)
		}
		return true
	}
	if f.ghActiveField == ghFieldToken {
		var b strings.Builder
		for i := 0; i < len(raw) && b.Len() < 120; i++ {
			c := raw[i]
			if c >= 0x21 && c <= 0x7E {
				b.WriteByte(c)
			}
		}
		if b.Len() > 0 {
			f.ghTokenDraft = b.String()
			f.ghSelectAll = false
			f.ghFormError = ""
			f.caretVisible = true
			if f.hwnd != 0 {
				procInvalidateRect.Call(f.hwnd, 0, 0)
			}
		}
		return true
	}
	return false
}

func (f *GitHubFlyout) handleTextKeyDown(vk uintptr) bool {
	if f == nil || !f.showingForm() {
		return false
	}
	switch vk {
	case vkTab:
		if f.ghActiveField == ghFieldUser {
			f.ghActiveField = ghFieldToken
		} else {
			f.ghActiveField = ghFieldUser
		}
		f.ghSelectAll = false
		f.syncCaretBlinkTimer()
		if f.hwnd != 0 {
			procInvalidateRect.Call(f.hwnd, 0, 0)
		}
		return true
	case vkReturn:
		if f.ghActiveField != ghFieldNone || f.ghUserDraft != "" {
			f.submitForm()
			return true
		}
	case vkEscape:
		if f.ghSnap.Configured && f.ghEditing {
			f.ghEditing = false
			f.ghActiveField = ghFieldNone
			f.ghTokenDraft = ""
			f.ghFormError = ""
			f.syncCaretBlinkTimer()
			if f.hwnd != 0 {
				f.syncWindowHeight()
				procInvalidateRect.Call(f.hwnd, 0, 0)
			}
			return true
		}
		if f.ghActiveField != ghFieldNone {
			f.ghActiveField = ghFieldNone
			f.ghSelectAll = false
			f.syncCaretBlinkTimer()
			if f.hwnd != 0 {
				procInvalidateRect.Call(f.hwnd, 0, 0)
			}
			return true
		}
	case vkBack:
		if f.ghActiveField == ghFieldUser {
			if f.ghSelectAll || isKeyDownNow(vkControl) {
				f.ghUserDraft = ""
				f.ghSelectAll = false
			} else if len(f.ghUserDraft) > 0 {
				f.ghUserDraft = f.ghUserDraft[:len(f.ghUserDraft)-1]
			}
			f.ghFormError = ""
			f.caretVisible = true
			if f.hwnd != 0 {
				procInvalidateRect.Call(f.hwnd, 0, 0)
			}
			return true
		}
		if f.ghActiveField == ghFieldToken {
			if f.ghSelectAll || isKeyDownNow(vkControl) {
				f.ghTokenDraft = ""
				f.ghSelectAll = false
			} else if len(f.ghTokenDraft) > 0 {
				f.ghTokenDraft = f.ghTokenDraft[:len(f.ghTokenDraft)-1]
			}
			f.ghFormError = ""
			f.caretVisible = true
			if f.hwnd != 0 {
				procInvalidateRect.Call(f.hwnd, 0, 0)
			}
			return true
		}
	}
	return false
}

func (f *GitHubFlyout) handleClick(id string) bool {
	if f == nil || id == "" {
		return false
	}
	switch {
	case id == "gh:field:user":
		f.ghActiveField = ghFieldUser
		f.ghSelectAll = false
		f.ghFormError = ""
		f.syncCaretBlinkTimer()
	case id == "gh:field:token":
		f.ghActiveField = ghFieldToken
		f.ghSelectAll = false
		f.ghFormError = ""
		f.syncCaretBlinkTimer()
	case id == "gh:clear:user":
		f.ghUserDraft = ""
		f.ghActiveField = ghFieldUser
		f.ghSelectAll = false
		f.ghFormError = ""
		f.syncCaretBlinkTimer()
	case id == "gh:clear:token":
		f.ghTokenDraft = ""
		f.ghActiveField = ghFieldToken
		f.ghSelectAll = false
		f.ghFormError = ""
		f.syncCaretBlinkTimer()
	case id == "gh:createtoken":
		openURLInBrowser(githubCreateTokenURL)
	case id == "gh:openprofile":
		if u := sanitizeGitHubUsername(f.ghSnap.Username); isValidGitHubUsername(u) {
			openURLInBrowser("https://github.com/" + u)
		}
	case id == "gh:edit":
		f.ghEditing = true
		f.ghUserDraft = sanitizeGitHubUsername(f.ghSnap.Username)
		f.ghTokenDraft = ""
		f.ghFormError = ""
		f.ghActiveField = ghFieldUser
		f.ghSelectAll = false
		f.syncCaretBlinkTimer()
	case id == "gh:cancel":
		f.ghEditing = false
		f.ghTokenDraft = ""
		f.ghFormError = ""
		f.ghActiveField = ghFieldNone
		f.syncCaretBlinkTimer()
	case id == "gh:save":
		f.submitForm()
		return true
	case id == "gh:import":
		f.ghFormError = ""
		f.ghImporting = true
		if f.onImportGH != nil {
			f.onImportGH()
		}
	case id == "gh:refresh":
		if f.onRefreshGH != nil {
			f.onRefreshGH()
		}
	case id == "gh:disconnect":
		f.ghEditing = false
		f.ghUserDraft = ""
		f.ghTokenDraft = ""
		f.ghFormError = ""
		f.ghActiveField = ghFieldNone
		f.syncCaretBlinkTimer()
		if f.onDisconnectGH != nil {
			f.onDisconnectGH()
		}
	case id == "gh:hm:commits":
		f.ghHeatmapMode = ghHeatmapCommits
	case id == "gh:hm:focus":
		f.ghHeatmapMode = ghHeatmapFocus
	case id == "gh:hm:all":
		f.ghHeatmapMode = ghHeatmapAll
	case id == "gh:ci":
		if f.ghSnap.LatestCI != nil && f.ghSnap.LatestCI.URL != "" {
			openURLInBrowser(f.ghSnap.LatestCI.URL)
		}
	case strings.HasPrefix(id, "gh:pr:"):
		var idx int
		if _, err := fmt.Sscanf(id, "gh:pr:%d", &idx); err == nil && idx >= 0 && idx < len(f.ghSnap.OpenPRItems) {
			if f.ghSnap.OpenPRItems[idx].URL != "" {
				openURLInBrowser(f.ghSnap.OpenPRItems[idx].URL)
			}
		}
	case strings.HasPrefix(id, "gh:recent:"):
		var idx int
		if _, err := fmt.Sscanf(id, "gh:recent:%d", &idx); err == nil && idx >= 0 && idx < len(f.ghSnap.Recent) {
			if f.ghSnap.Recent[idx].URL != "" {
				openURLInBrowser(f.ghSnap.Recent[idx].URL)
			}
		}
	case strings.HasPrefix(id, "gh:day:"):
		return true
	default:
		return false
	}

	if f.hwnd != 0 {
		f.syncWindowHeight()
		procInvalidateRect.Call(f.hwnd, 0, 0)
	}
	return true
}

func (f *GitHubFlyout) paint(hdc uintptr, w, h int) {
	if f.backbuf == nil || f.backbuf.w != w || f.backbuf.h != h {
		if f.backbuf != nil {
			f.backbuf.Close()
		}
		f.backbuf = newCanvas(hdc, w, h)
	}
	if f.backbuf == nil {
		return
	}
	f.renderToCanvas(f.backbuf, isEffectiveAppsLightTheme(f.cfg))
	f.backbuf.BlitTo(hdc)
}

func githubFlyoutWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	f := activeGitHubFlyout
	if f == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return ret
	}

	switch msg {
	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		var rc rect
		procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		if rc.Right > 0 && rc.Bottom > 0 {
			f.paint(hdc, int(rc.Right), int(rc.Bottom))
		}
		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0

	case wmDestroy:
		f.releaseBackbuf()
		return 0

	case wmEraseBkgnd:
		return 1

	case wmActivate:
		if (wParam & 0xFFFF) == waInactive {
			f.Hide()
		}
		return 0

	case wmChar:
		if f.handleTextChar(rune(wParam)) {
			return 0
		}

	case wmKeyDown:
		if f.handleTextKeyDown(wParam) {
			return 0
		}
		switch wParam {
		case vkEscape:
			f.Hide()
			return 0
		case vkTab:
			if len(f.hitAreas) > 0 {
				if isKeyDownNow(vkShift) {
					f.focusIdx--
					if f.focusIdx < 0 {
						f.focusIdx = len(f.hitAreas) - 1
					}
				} else {
					f.focusIdx = (f.focusIdx + 1) % len(f.hitAreas)
				}
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		case vkReturn, vkSpace:
			if f.focusIdx >= 0 && f.focusIdx < len(f.hitAreas) {
				f.handleClick(f.hitAreas[f.focusIdx].ID)
			}
			return 0
		}

	case wmTimer:
		if wParam == timerGitHubFlyoutAnim && f.animActive {
			elapsed := float64(time.Since(f.animStart).Milliseconds())
			const dur = 120.0
			t := elapsed / dur
			if t >= 1.0 {
				t = 1.0
				f.animActive = false
				procKillTimer.Call(f.hwnd, timerGitHubFlyoutAnim)
			}
			ease := 1.0 - (1.0-t)*(1.0-t)*(1.0-t)
			curY := f.animTargetY + int32(float64(f.animSlidePx)*(1.0-ease))
			procSetWindowPos.Call(f.hwnd, hwndTopmost, uintptr(f.animTargetX), uintptr(curY), 0, 0, swpNoSize|swpNoActivate)
			return 0
		}
		if wParam == timerGitHubFlyoutBlink && f.IsVisible() {
			f.caretVisible = !f.caretVisible
			procInvalidateRect.Call(f.hwnd, 0, 0)
			return 0
		}

	case wmMouseMove:
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
		if !f.tracking {
			f.tracking = true
			tme := trackMouseEventStruct{CbSize: uint32(unsafe.Sizeof(trackMouseEventStruct{})), DwFlags: tmeLeave, HwndTrack: hwnd}
			procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		}
		hit := ""
		for _, ha := range f.hitAreas {
			if ha.contains(mx, my) {
				hit = ha.ID
				break
			}
		}
		if hit != f.hoverID {
			f.hoverID = hit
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

	case wmLButtonUp:
		mx := float32(int16(lParam & 0xFFFF))
		my := float32(int16((lParam >> 16) & 0xFFFF))
		for _, ha := range f.hitAreas {
			if ha.contains(mx, my) {
				f.handleClick(ha.ID)
				return 0
			}
		}
		if f.ghActiveField != ghFieldNone {
			f.ghActiveField = ghFieldNone
			f.syncCaretBlinkTimer()
			procInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}
