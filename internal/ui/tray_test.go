//go:build windows

package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"
	"unsafe"

	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/i18n"
)

func TestFlyoutQuietMetaNoETAAndCapitalized(t *testing.T) {
	nowRef := time.Date(2026, 12, 5, 12, 55, 10, 0, time.Local)
	cases := []battery.DeviceBattery{
		{State: battery.StateCharging, Level: 82, LastKnown: 82, EstMinutes: 90},
		{State: battery.StateFull, Level: 100, LastKnown: 100},
		{State: battery.StateDischarging, Level: 40, LastKnown: 40, EstMinutes: 150, LastChargedAt: nowRef.Add(-2 * time.Minute)},
		{State: battery.StateDischarging, Level: 35, LastKnown: 35, EstMinutes: 840, VoltageMV: 3854, LastChargedAt: nowRef.Add(-74 * time.Hour)},
		{State: battery.StateDischarging, Level: 60, LastKnown: 60, EstMinutes: 300},
		{State: battery.StateSleeping, Level: -1, LastKnown: 65, EstMinutes: 200, LastChargedAt: nowRef.Add(-3 * time.Hour)},
		{State: battery.StateSleeping, Level: -1, LastKnown: -1},
		{State: battery.StateOffline, Level: -1, LastKnown: 50, LastChargedAt: nowRef.Add(-48 * time.Hour)},
		{State: battery.StateOffline, Level: -1, LastKnown: -1},
		{State: battery.StateUnknown, Level: -1, LastKnown: -1},
	}

	for _, lang := range []string{"pt", "en"} {
		i18n.Apply(lang)
		for _, dev := range cases {
			meta := quietMeta(dev, nowRef)
			if strings.Contains(meta, "~") {
				t.Fatalf("[%s] unexpected remaining-time ETA in meta %q for %+v", lang, meta, dev)
			}
			for _, seg := range strings.Split(meta, " · ") {
				runes := []rune(seg)
				if len(runes) == 0 {
					continue
				}
				if unicode.IsLetter(runes[0]) && !unicode.IsUpper(runes[0]) {
					t.Fatalf("[%s] meta segment %q does not start with uppercase (full=%q)", lang, seg, meta)
				}
			}
		}
	}
	i18n.Apply("auto")
}

func TestFlyoutFooterExcludesBarAndAutostart(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	sample := []battery.DeviceBattery{
		{ID: "m1", Name: "Mouse", Type: battery.TypeMouse, Level: 50, LastKnown: 50, State: battery.StateDischarging},
	}
	hLog, _ := flyoutDesiredHeight(len(sample))
	f := &Flyout{scale: 1.0, dragRow: -1, dragTarget: -1}
	c := newCanvas(0, int(flyoutWidth), int(hLog))
	if c == nil {
		t.Fatal("newCanvas failed")
	}
	defer c.Close()

	f.renderToCanvas(c, sample, time.Now(), false)
	seen := make(map[string]bool)
	for _, ha := range f.hitAreas {
		seen[ha.ID] = true
	}
	if seen["bar"] || seen["autostart"] {
		t.Fatalf("main flyout should not expose bar or autostart toggles, got hitAreas=%v", seen)
	}
	if !seen["config"] || !seen["exit"] || !seen["refresh"] {
		t.Fatalf("main flyout missing expected controls, got hitAreas=%v", seen)
	}
}

func TestTrayIconAndFlyoutRender(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) == 8 && unsafe.Sizeof(notifyIconDataW{}) != 976 {
		t.Fatalf("expected sizeof(notifyIconDataW)==976 on amd64, got %d", unsafe.Sizeof(notifyIconDataW{}))
	}

	// Verify native HICON creation succeeds and produces non-empty pixels
	hIcon := createTrayBatteryIcon(78, false)
	if hIcon == 0 {
		t.Fatalf("createTrayBatteryIcon returned 0")
	}
	procDestroyIcon.Call(hIcon)

	// Render preview PNGs when PREVIEW_DIR is provided
	previewDir := os.Getenv("PREVIEW_DIR")
	if previewDir == "" {
		return
	}
	_ = os.MkdirAll(previewDir, 0o755)

	// 1) Tray icon preview (32x32)
	iconCanvas := newCanvas(0, 32, 32)
	if iconCanvas == nil {
		t.Fatal("newCanvas failed for icon")
	}
	defer iconCanvas.Close()
	renderTrayBatteryCanvas(iconCanvas, 78, false)
	savePNG(t, filepath.Join(previewDir, "tray_icon.png"), iconCanvas)

	// 2) Full Windows 11 Flyout preview
	nowRef := time.Date(2026, 12, 5, 12, 55, 10, 0, time.Local)
	sample := []battery.DeviceBattery{
		{
			ID:            "hid:373B:11D9",
			Name:          "ATK / Compx Wireless Mouse (8K)",
			Type:          battery.TypeMouse,
			Connection:    "2.4 GHz",
			Protocol:      "Compx 17B",
			Level:         35,
			LastKnown:     35,
			EstMinutes:    840, // ~14h
			LastChargedAt: nowRef.Add(-74 * time.Hour), // carga há 3d
			State:         battery.StateDischarging,
			VoltageMV:     3854,
		},
		{
			ID:         "hid:291D:385D",
			Name:       "MCHOSE V9 PRO",
			Type:       battery.TypeHeadset,
			Connection: "2.4 GHz",
			Protocol:   "MCHOSE BLK",
			Level:      82,
			LastKnown:  82,
			State:      battery.StateCharging,
		},
		{
			ID:         "hid:2DC8:3109",
			Name:       "8BitDo Wireless Controller",
			Type:       battery.TypeGamepad,
			Connection: "2.4 GHz",
			Protocol:   "8BitDo 2.4G",
			Level:      -1,
			LastKnown:  65,
			State:      battery.StateSleeping,
		},
		{
			ID:         "hid:05AC:024F",
			Name:       "Teclado SONiX Wireless",
			Type:       battery.TypeKeyboard,
			Connection: "USB / 2.4 GHz",
			Protocol:   "SONiX FF13",
			Level:      -1,
			LastKnown:  -1,
			State:      battery.StateUnknown,
			Note:       "Use Bluetooth para %",
		},
	}

	hLog, _ := flyoutDesiredHeight(len(sample))
	f := &Flyout{scale: 1.5, dragRow: -1, dragTarget: -1}
	flyCanvas := newCanvas(0, int(flyoutWidth*f.scale), int(hLog*f.scale))
	if flyCanvas == nil {
		t.Fatal("newCanvas failed for flyout")
	}
	defer flyCanvas.Close()

	i18n.Apply("pt")
	f.renderToCanvas(flyCanvas, sample, nowRef, false)
	savePNG(t, filepath.Join(previewDir, "flyout_dark.png"), flyCanvas)

	f.renderToCanvas(flyCanvas, sample, nowRef, true)
	savePNG(t, filepath.Join(previewDir, "flyout_light.png"), flyCanvas)

	// 2-device compact flyout preview matching user's setup
	twoDev := []battery.DeviceBattery{
		sample[0],
		{
			ID:            "hid:291D:385D",
			Name:          "MCHOSE V9 PRO",
			Type:          battery.TypeHeadset,
			Connection:    "2.4 GHz",
			Protocol:      "MCHOSE BLK",
			Level:         40,
			LastKnown:     40,
			EstMinutes:    150,
			LastChargedAt: nowRef.Add(-2 * time.Minute),
			State:         battery.StateDischarging,
		},
	}
	hTwo, _ := flyoutDesiredHeight(len(twoDev))
	twoCanvas := newCanvas(0, int(flyoutWidth*f.scale), int(hTwo*f.scale))
	if twoCanvas != nil {
		defer twoCanvas.Close()
		f.renderToCanvas(twoCanvas, twoDev, nowRef, false)
		savePNG(t, filepath.Join(previewDir, "flyout_2dev_dark.png"), twoCanvas)
	}

	// 2b) Full DemoDevices preview (shows TWS sub-batteries, Full Charge checkmark, Charging bolt)
	demoDevs := battery.DemoDevices(nowRef)
	hDemo, _ := flyoutDesiredHeight(len(demoDevs))
	demoCanvas := newCanvas(0, int(flyoutWidth*f.scale), int(hDemo*f.scale))
	if demoCanvas != nil {
		defer demoCanvas.Close()
		f.renderToCanvas(demoCanvas, demoDevs, nowRef, false)
		savePNG(t, filepath.Join(previewDir, "flyout_demo_dark.png"), demoCanvas)
	}

	// 3) Compact Windows 11 Taskbar Widget previews (all-active & ultra-compact)
	tw := &TaskbarWidget{scale: 1.5}
	ww, wh := tw.computeSizeMode(sample, false)
	barCanvas := newCanvas(0, int(ww), int(wh))
	if barCanvas == nil {
		t.Fatal("newCanvas failed for taskbar widget")
	}
	defer barCanvas.Close()
	tw.renderToCanvas(barCanvas, sample, false, false)
	savePNG(t, filepath.Join(previewDir, "taskbar_full.png"), barCanvas)

	cw, ch := tw.computeSizeMode(sample, true)
	compactCanvas := newCanvas(0, int(cw), int(ch))
	if compactCanvas == nil {
		t.Fatal("newCanvas failed for compact widget")
	}
	defer compactCanvas.Close()
	tw.renderToCanvas(compactCanvas, sample, false, true)
	savePNG(t, filepath.Join(previewDir, "taskbar_compact.png"), compactCanvas)

	// 4) In-panel native Settings previews (PT-BR dark & EN dark)
	setCanvas := newCanvas(0, int(flyoutWidth*f.scale), int(settingsLogicalHeight*f.scale))
	if setCanvas == nil {
		t.Fatal("newCanvas failed for settings")
	}
	defer setCanvas.Close()
	sampleCfg := config.Default()
	sampleCfg.TaskbarWidgetX = 1200

	i18n.Apply("pt")
	f.renderSettingsToCanvas(setCanvas, sampleCfg, true, 1, false)
	savePNG(t, filepath.Join(previewDir, "settings_pt.png"), setCanvas)

	i18n.Apply("en")
	sampleCfg.Language = "en"
	f.renderSettingsToCanvas(setCanvas, sampleCfg, true, 1, false)
	savePNG(t, filepath.Join(previewDir, "settings_en.png"), setCanvas)

	f.renderToCanvas(flyCanvas, sample, nowRef, false)
	savePNG(t, filepath.Join(previewDir, "flyout_en.png"), flyCanvas)

	i18n.Apply("auto")
}

func TestExpandedDetailDrawerAndSparklineHitAreas(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	nowRef := time.Date(2026, 12, 6, 12, 0, 0, 0, time.Local)
	devs := battery.DemoDevices(nowRef)
	hLog, _ := flyoutDesiredHeightEx(len(devs), true)
	f := &Flyout{
		scale:      1.5,
		dragRow:    -1,
		dragTarget: -1,
		focusIdx:   0,
		expandedID: devs[0].ID,
	}
	c := newCanvas(0, int(flyoutWidth*f.scale), int(hLog*f.scale))
	if c == nil {
		t.Fatal("newCanvas failed")
	}
	defer c.Close()

	f.renderToCanvas(c, devs, nowRef, false)
	seen := make(map[string]bool)
	for _, ha := range f.hitAreas {
		seen[ha.ID] = true
	}
	for _, want := range []string{"act:bar:0", "act:alert:0", "act:icon:0", "act:rename:0", "act:link:0", "act:hide:0"} {
		if !seen[want] {
			t.Fatalf("expanded detail drawer missing action pill %q (hitAreas=%v)", want, seen)
		}
	}

	if previewDir := os.Getenv("PREVIEW_DIR"); previewDir != "" {
		_ = os.MkdirAll(previewDir, 0o755)
		savePNG(t, filepath.Join(previewDir, "flyout_expanded_dark.png"), c)
		f.renderToCanvas(c, devs, nowRef, true)
		savePNG(t, filepath.Join(previewDir, "flyout_expanded_light.png"), c)
	}
}

func TestThemeMultiMonitorAndToastHelpers(t *testing.T) {
	if !resolveLightTheme("light", false) {
		t.Fatal("expected forced light theme")
	}
	if resolveLightTheme("dark", true) {
		t.Fatal("expected forced dark theme")
	}
	if resolveLightTheme("auto", true) != true || resolveLightTheme("auto", false) != false {
		t.Fatal("expected auto theme to follow system")
	}

	bars := []taskbarTarget{{Index: 1, IsPrimary: true}, {Index: 2, IsPrimary: false}}
	if got := selectTaskbars(bars, "primary"); len(got) != 1 || got[0].Index != 1 {
		t.Fatalf("expected primary taskbar, got %+v", got)
	}
	if got := selectTaskbars(bars, "all"); len(got) != 2 {
		t.Fatalf("expected all 2 taskbars, got %d", len(got))
	}
	if got := selectTaskbars(bars, "monitor:2"); len(got) != 1 || got[0].Index != 2 {
		t.Fatalf("expected monitor 2, got %+v", got)
	}

	act, id := parseToastArguments("snooze:hid:373B:11D9")
	if act != "snooze" || id != "hid:373B:11D9" {
		t.Fatalf("unexpected toast args parse: act=%q id=%q", act, id)
	}
	xml := buildToastXML("Vylt & Test", "Mouse <15%>", "open", []toastButton{{Label: "Adiar 1h", Arguments: "snooze:m1"}})
	if !strings.Contains(xml, "Vylt &amp; Test") || !strings.Contains(xml, "Mouse &lt;15%&gt;") || !strings.Contains(xml, `arguments="snooze:m1"`) {
		t.Fatalf("unexpected toast XML: %s", xml)
	}
}

func savePNG(t *testing.T, path string, c *canvas) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, c.ToImage()); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
}
