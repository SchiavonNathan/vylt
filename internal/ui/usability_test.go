//go:build windows

package ui

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"vylt/internal/appenv"
	"vylt/internal/autostart"
	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/i18n"
)

func newTempConfigStore(t *testing.T) *config.Store {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	return config.Load()
}

func TestEmptyStateAndFirstRunOnboardingTips(t *testing.T) {
	cfg := newTempConfigStore(t)
	if !cfg.IsFirstRun() || cfg.Get().OnboardingDone {
		t.Fatalf("expected fresh config store to have firstRun=true and OnboardingDone=false")
	}
	_ = cfg.SetHidden("hid:1234:5678", true)

	hLog, _ := flyoutDesiredHeightWithExtras(0, false, true, cfg.HiddenCount())
	f := &Flyout{scale: 1.0, cfg: cfg}
	c := newCanvas(0, int(flyoutWidth), int(hLog))
	if c == nil {
		t.Fatal("newCanvas failed")
	}
	defer c.Close()

	f.renderToCanvas(c, nil, time.Now(), false)

	seen := map[string]bool{}
	for _, ha := range f.hitAreas {
		seen[ha.ID] = true
	}
	for _, want := range []string{"tip:dismiss", "empty:hidden", "empty:diag", "refresh"} {
		if !seen[want] {
			t.Fatalf("expected hitArea %q in empty/onboarding view, got %v", want, seen)
		}
	}

	// Dismissing tips persists OnboardingDone=true
	f.handleClick("tip:dismiss")
	if !cfg.Get().OnboardingDone {
		t.Fatal("expected tip:dismiss to mark OnboardingDone=true")
	}
}

func TestTwoStepQuitAndNoQuitInDetails(t *testing.T) {
	cfg := newTempConfigStore(t)
	_ = cfg.SetOnboardingDone(true)

	quitCalls := 0
	f := &Flyout{
		scale: 1.0,
		cfg:   cfg,
		onQuit: func() {
			quitCalls++
		},
	}

	// 1st click on exit arms 2-step confirmation and must not quit yet
	f.handleClick("exit")
	if quitCalls != 0 || !f.isConfirmQuitActive() {
		t.Fatalf("expected 1st exit click to arm confirmation without quitting (quitCalls=%d active=%v)", quitCalls, f.isConfirmQuitActive())
	}

	// Clicking something else cancels quit confirmation
	f.handleClick("config")
	if f.isConfirmQuitActive() {
		t.Fatal("expected clicking another control to cancel quit confirmation")
	}

	// Re-arm and confirm with 2nd click -> calls onQuit once
	f.handleClick("exit")
	f.handleClick("exit")
	if quitCalls != 1 {
		t.Fatalf("expected 2nd exit click to invoke onQuit once, got %d", quitCalls)
	}

	// Details screen must never render an "exit" button (footer is "Back")
	dev := battery.DeviceBattery{ID: "mouse-1", Name: "ATK F1", Type: battery.TypeMouse, Level: 72, State: battery.StateDischarging}
	cDet := newCanvas(0, int(flyoutWidth), int(detailLogicalHeight))
	if cDet == nil {
		t.Fatal("newCanvas failed for details screen")
	}
	defer cDet.Close()

	f.settingsMode = false
	f.expandedID = dev.ID
	f.renderDeviceDetailScreen(cDet, 0, dev, time.Now(), false)
	hasBack, hasBackFoot := false, false
	var hideRect, footBackRect rectF
	for _, ha := range f.hitAreas {
		if ha.ID == "exit" {
			t.Fatal("device details screen must not expose exit hitArea")
		}
		if ha.ID == "det:back" {
			hasBack = true
		}
		if ha.ID == "det:back:foot" {
			hasBackFoot = true
			footBackRect = ha.R
		}
		if ha.ID == "act:hide:0" {
			hideRect = ha.R
		}
	}
	if !hasBack || !hasBackFoot {
		t.Fatalf("expected distinct det:back (%v) and det:back:foot (%v) hitAreas in device details screen", hasBack, hasBackFoot)
	}
	if hideRect.Y+hideRect.H+8 > footBackRect.Y {
		t.Fatalf("expected clean clearance between Hide button (bottom=%.1f) and footer Back (top=%.1f)", hideRect.Y+hideRect.H, footBackRect.Y)
	}
}

func TestDualModeCompatibilityGuardAndUndoBanner(t *testing.T) {
	mouse24 := battery.DeviceBattery{ID: "hid:mouse", Name: "Mouse 2.4G", Type: battery.TypeMouse, Connection: "2.4 GHz"}
	mouseBT := battery.DeviceBattery{ID: "bt:mouse", Name: "Mouse BT", Type: battery.TypeMouse, Connection: "Bluetooth"}
	mouse24B := battery.DeviceBattery{ID: "hid:mouse2", Name: "Mouse 2", Type: battery.TypeMouse, Connection: "2.4 GHz"}
	headset := battery.DeviceBattery{ID: "hid:hs", Name: "Headset", Type: battery.TypeHeadset, Connection: "2.4 GHz"}
	laptop := battery.DeviceBattery{ID: "sys:bat", Name: "Laptop", Type: battery.TypeLaptop, Connection: "Internal"}

	if isDualModeLinkCompatible(mouse24, headset) {
		t.Fatal("mouse must not be link-compatible with headset")
	}
	if isDualModeLinkCompatible(mouse24, laptop) {
		t.Fatal("mouse must not be link-compatible with laptop battery")
	}
	if isDualModeLinkCompatible(mouse24, mouse24) {
		t.Fatal("device must not be link-compatible with itself")
	}
	if !isDualModeLinkCompatible(mouse24, mouseBT) {
		t.Fatal("mouse 2.4G and mouse BT should be link-compatible")
	}

	targets := compatibleLinkTargets(mouse24, []battery.DeviceBattery{mouse24, headset, laptop, mouse24B, mouseBT})
	if len(targets) != 2 {
		t.Fatalf("expected 2 compatible targets, got %d", len(targets))
	}
	// Different transport (Bluetooth) must be prioritized first over same transport (2.4 GHz)
	if targets[0].ID != mouseBT.ID {
		t.Fatalf("expected different-transport target %q first, got %q", mouseBT.ID, targets[0].ID)
	}

	// Undo banner reverses link and hide cleanly
	cfg := newTempConfigStore(t)
	_ = cfg.LinkDevice(mouseBT.ID, mouse24.ID)
	_ = cfg.SetHidden(headset.ID, true)
	f := &Flyout{cfg: cfg}
	if !f.handleBannerAction("banner:undo:link:" + mouse24.ID) {
		t.Fatal("expected banner:undo:link to be handled")
	}
	if len(cfg.LinkedAliases(mouse24.ID)) != 0 {
		t.Fatal("expected dual-mode link to be removed after undo")
	}
	if !f.handleBannerAction("banner:undo:hide:" + headset.ID) {
		t.Fatal("expected banner:undo:hide to be handled")
	}
	if cfg.HiddenCount() != 0 {
		t.Fatal("expected hidden device to be restored after undo")
	}
}

func TestMultiMonitorPositionsAndLockPositionToggle(t *testing.T) {
	cfg := newTempConfigStore(t)
	if cfg.HasCustomTaskbarPos() || cfg.HasCustomMediaPos() {
		t.Fatal("expected no custom positions initially")
	}

	// Secondary monitor X persists independently from primary X
	_ = cfg.SetTaskbarWidgetXFor(2, false, 2400)
	if x, ok := cfg.TaskbarWidgetXFor(2, false); !ok || x != 2400 {
		t.Fatalf("expected secondary taskbar X=2400, got %d (ok=%v)", x, ok)
	}
	if !cfg.HasCustomTaskbarPos() {
		t.Fatal("expected HasCustomTaskbarPos=true when secondary monitor has saved X")
	}
	_ = cfg.SetTaskbarWidgetX(-1)
	if cfg.HasCustomTaskbarPos() {
		t.Fatal("expected SetTaskbarWidgetX(-1) to reset primary and secondary positions")
	}

	_ = cfg.SetMediaWidgetXFor(2, false, 2100)
	if x, ok := cfg.MediaWidgetXFor(2, false); !ok || x != 2100 {
		t.Fatalf("expected secondary media X=2100, got %d (ok=%v)", x, ok)
	}
	_ = cfg.SetMediaWidgetX(-1)
	if cfg.HasCustomMediaPos() {
		t.Fatal("expected SetMediaWidgetX(-1) to reset primary and secondary media positions")
	}

	// Lock position toggle in Settings General tab
	f := &Flyout{scale: 1.0, cfg: cfg, settingsMode: true, settingsTab: settingsTabGeneral}
	if !f.handleSettingsClick("cfg:lockbar") || !cfg.Get().TaskbarLocked {
		t.Fatal("expected cfg:lockbar to enable TaskbarLocked")
	}
}

func TestKeyboardFocusCyclesAcrossSettingsAndDetails(t *testing.T) {
	restore := appenv.SetStoreManagedOverrideForTest(false)
	defer restore()

	cfg := newTempConfigStore(t)
	hGen, maxScroll := settingsDesiredHeight(settingsTabGeneral, false, 0)
	f := &Flyout{scale: 1.0, cfg: cfg, settingsMode: true, settingsTab: settingsTabGeneral, maxScrollY: maxScroll}
	cGen := newCanvas(0, int(flyoutWidth), int(hGen))
	if cGen == nil {
		t.Fatal("newCanvas failed")
	}
	defer cGen.Close()

	f.renderSettingsToCanvas(cGen, cfg.Get(), false, nil, false)
	ids := f.focusableHitIDs()
	if len(ids) < 5 {
		t.Fatalf("expected multiple focusable controls in Settings General tab, got %v", ids)
	}
	if !f.moveKeyboardFocus(1) || f.focusHitID != ids[0] {
		t.Fatalf("expected first Tab to focus %q, got %q", ids[0], f.focusHitID)
	}
	if !f.moveKeyboardFocus(1) || f.focusHitID != ids[1] {
		t.Fatalf("expected second Tab to focus %q, got %q", ids[1], f.focusHitID)
	}
	if !f.moveKeyboardFocus(-1) || f.focusHitID != ids[0] {
		t.Fatalf("expected Shift+Tab to return to %q, got %q", ids[0], f.focusHitID)
	}

	// Also verify Details screen focus traversal covers quick actions
	dev := battery.DeviceBattery{ID: "hs-1", Name: "HyperX", Type: battery.TypeHeadset, Level: 55, State: battery.StateDischarging}
	cDet := newCanvas(0, int(flyoutWidth), int(detailLogicalHeight))
	if cDet == nil {
		t.Fatal("newCanvas failed for details")
	}
	defer cDet.Close()

	f.settingsMode = false
	f.expandedID = dev.ID
	f.focusHitID = ""
	f.renderDeviceDetailScreen(cDet, 0, dev, time.Now(), false)
	detIDs := f.focusableHitIDs()
	if len(detIDs) < 7 {
		t.Fatalf("expected header + 6 quick action focusable IDs in details, got %v", detIDs)
	}
	if !f.moveKeyboardFocus(1) || f.focusHitID != detIDs[0] {
		t.Fatalf("expected first Details Tab to focus %q, got %q", detIDs[0], f.focusHitID)
	}
}

func TestAutostartBlockedFeedbackMessages(t *testing.T) {
	prevLang := i18n.Current()
	defer i18n.Apply(string(prevLang))

	i18n.Apply("pt")
	msg, canOpen := formatAutostartStatusMessage(autostart.StatusDisabledByUser, nil)
	if msg != i18n.T().AutostartBlockedUser || !canOpen {
		t.Fatalf("unexpected PT user-blocked message: msg=%q canOpen=%v", msg, canOpen)
	}
	msg, canOpen = formatAutostartStatusMessage(autostart.StatusDisabled, autostart.ErrDisabledByPolicy)
	if msg != i18n.T().AutostartBlockedPolicy || canOpen {
		t.Fatalf("unexpected PT policy-blocked message: msg=%q canOpen=%v", msg, canOpen)
	}

	i18n.Apply("en")
	msg, canOpen = formatAutostartStatusMessage(autostart.StatusDisabled, autostart.ErrDisabledByUser)
	if msg != i18n.T().AutostartBlockedUser || !canOpen {
		t.Fatalf("unexpected EN user-blocked message: msg=%q canOpen=%v", msg, canOpen)
	}
	msg, canOpen = formatAutostartStatusMessage(autostart.StatusDisabled, errors.New("reg error"))
	if msg != i18n.T().AutostartErrGeneric || canOpen {
		t.Fatalf("unexpected EN generic error message: msg=%q canOpen=%v", msg, canOpen)
	}
}

func TestReportMissingDeviceGitHubIssue(t *testing.T) {
	// 1. Verify pre-filled GitHub Issue URL in PT and EN
	urlPT := BuildMissingDeviceIssueURL("1.4.0", i18n.LangPT, "VID=046D PID=C547 (Logitech)")
	parsedPT, err := url.Parse(urlPT)
	if err != nil {
		t.Fatalf("invalid PT issue URL: %v", err)
	}
	if parsedPT.Host != "github.com" || parsedPT.Path != "/SchiavonNathan/vylt/issues/new" {
		t.Fatalf("unexpected GitHub URL target: %s", urlPT)
	}
	if parsedPT.Query().Get("labels") != "device-support" {
		t.Fatalf("expected labels=device-support, got %q", parsedPT.Query().Get("labels"))
	}
	if !strings.Contains(parsedPT.Query().Get("body"), "VID=046D PID=C547") {
		t.Fatalf("expected diagnostics summary embedded in PT body")
	}

	// Verify long diagnostics are safely truncated to stay well within browser URL limits
	hugeDiag := strings.Repeat("VID=1234 PID=5678\n", 300)
	urlEN := BuildMissingDeviceIssueURL("1.4.0", i18n.LangEN, hugeDiag)
	if len(urlEN) > 5500 {
		t.Fatalf("expected truncated GitHub URL under 5500 chars, got %d", len(urlEN))
	}
	if !strings.Contains(urlEN, "truncated") {
		t.Fatalf("expected truncation notice in long diagnostics URL")
	}

	// 2. Verify UI entry points exist in Empty State, Home Device List, and Settings -> System
	cfg := newTempConfigStore(t)
	_ = cfg.SetOnboardingDone(true)
	f := &Flyout{scale: 1.0, cfg: cfg}

	// Empty state
	hEmpty, _ := flyoutDesiredHeightWithExtras(0, false, false, 0)
	cEmpty := newCanvas(0, int(flyoutWidth), int(hEmpty))
	defer cEmpty.Close()
	f.renderToCanvas(cEmpty, nil, time.Now(), false)
	seenEmpty := make(map[string]bool)
	for _, ha := range f.hitAreas {
		seenEmpty[ha.ID] = true
	}
	if !seenEmpty["empty:reportdevice"] {
		t.Fatalf("empty state missing empty:reportdevice hitArea, got %v", seenEmpty)
	}

	// Non-empty Home device list
	devs := []battery.DeviceBattery{
		{ID: "m1", Name: "Logitech G Pro", Type: battery.TypeMouse, Level: 78, State: battery.StateDischarging},
	}
	hHome, _ := flyoutDesiredHeightWithExtras(len(devs), false, false, 0)
	cHome := newCanvas(0, int(flyoutWidth), int(hHome))
	defer cHome.Close()
	f.renderToCanvas(cHome, devs, time.Now(), false)
	seenHome := make(map[string]bool)
	for _, ha := range f.hitAreas {
		seenHome[ha.ID] = true
	}
	if !seenHome["home:reportdevice"] {
		t.Fatalf("home view missing home:reportdevice hitArea, got %v", seenHome)
	}

	// Settings -> System tab
	f.settingsMode = true
	f.settingsTab = settingsTabSystem
	hSys, _ := settingsDesiredHeight(settingsTabSystem, false, 0)
	cSys := newCanvas(0, int(flyoutWidth), int(hSys))
	defer cSys.Close()
	f.renderSettingsToCanvas(cSys, cfg.Get(), false, nil, false)
	seenSys := make(map[string]bool)
	for _, ha := range f.hitAreas {
		seenSys[ha.ID] = true
	}
	if !seenSys["cfg:reportdevice"] {
		t.Fatalf("settings system tab missing cfg:reportdevice hitArea, got %v", seenSys)
	}
}
