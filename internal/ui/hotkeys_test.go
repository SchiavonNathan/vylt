//go:build windows

package ui

import (
	"testing"
	"time"

	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/media"
)

func TestParseAndFormatHotkey(t *testing.T) {
	cases := []struct {
		in       string
		wantOK   bool
		wantStr  string
		wantMods uint32
		wantVK   uint32
	}{
		{"Ctrl+Alt+M", true, "Ctrl+Alt+M", modControl | modAlt, 'M'},
		{"alt+shift+ctrl+o", true, "Ctrl+Alt+Shift+O", modControl | modAlt | modShift, 'O'},
		{"Win+F9", true, "Win+F9", modWin, 0x78},
		{"F13", true, "F13", 0, 0x7C},
		{"Pause", true, "Pause", 0, 0x13},
		{"Ctrl+Num+", true, "Ctrl+Num+", modControl, 0x6B},
		{"M", false, "", 0, 0},              // requires modifier for normal letter
		{"Ctrl+Shift", false, "", 0, 0},     // modifier-only invalid
		{"", false, "", 0, 0},               // empty
		{"Ctrl+Alt+Bogus", false, "", 0, 0}, // unknown key
	}

	for _, tc := range cases {
		mods, vk, canon, ok := ParseHotkey(tc.in)
		if ok != tc.wantOK {
			t.Errorf("ParseHotkey(%q) ok=%v, want %v", tc.in, ok, tc.wantOK)
			continue
		}
		if !ok {
			continue
		}
		if canon != tc.wantStr || mods != tc.wantMods || vk != tc.wantVK {
			t.Errorf("ParseHotkey(%q) = (%#x, %#x, %q), want (%#x, %#x, %q)",
				tc.in, mods, vk, canon, tc.wantMods, tc.wantVK, tc.wantStr)
		}
	}
}

func TestHotkeyFromVK(t *testing.T) {
	if s, ok := HotkeyFromVK('M', true, true, false, false); !ok || s != "Ctrl+Alt+M" {
		t.Fatalf("expected Ctrl+Alt+M, got (%q, %v)", s, ok)
	}
	if _, ok := HotkeyFromVK(vkControl, true, false, false, false); ok {
		t.Fatalf("expected bare modifier VK to be rejected")
	}
	if _, ok := HotkeyFromVK(vkEscape, true, false, false, false); ok {
		t.Fatalf("expected Escape to be rejected")
	}
	if _, ok := HotkeyFromVK('A', false, false, false, false); ok {
		t.Fatalf("expected unmodified letter to be rejected")
	}
	if s, ok := HotkeyFromVK(0x7C, false, false, false, false); !ok || s != "F13" {
		t.Fatalf("expected F13 without modifiers to be allowed, got (%q, %v)", s, ok)
	}
}

func TestMediaFlyoutMicDrawerAndHitAreas(t *testing.T) {
	nowRef := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	devs := battery.DemoDevices(nowRef)
	sn := makeDemoMediaSnapshot(nowRef)
	sn.MicMuted = true

	for _, light := range []bool{false, true} {
		mf := &MediaFlyout{scale: 1.5, panelMode: mediaPanelInputs}
		hLog := mf.desiredHeight(sn)
		wPx := int(mediaFlyoutWidthLog * mf.scale)
		hPx := int(hLog * mf.scale)
		c := newCanvas(0, wPx, hPx)
		if c == nil {
			t.Fatalf("newCanvas failed")
		}
		mf.renderToCanvas(c, sn, devs, light)
		assertHitAreasInBounds(t, "media_flyout_inputs", mf.hitAreas, float32(wPx), float32(hPx), false)
		c.Close()

		got := map[string]bool{}
		for _, ha := range mf.hitAreas {
			got[ha.ID] = true
		}
		for _, want := range []string{"media:micmute", "media:micvol", "media:toggle_inputs", "media:in:0", "media:in:1"} {
			if !got[want] {
				t.Errorf("light=%v: missing expected hitArea %q (got %v)", light, want, got)
			}
		}
	}
}

func TestMediaWidgetMutedMicBadgeAndAutoHideWake(t *testing.T) {
	dir := t.TempDir()
	cfg := config.LoadFromDir(dir)
	_ = cfg.SetMediaAutoHide(true)
	_ = cfg.SetMediaShowMicBadge(true)

	mw := &MediaWidget{cfg: cfg, enabled: true, scale: 1.25}
	idleUnmuted := media.Snapshot{
		InputID:   "mic-1",
		InputName: "Microphone (MCHOSE V9 PRO)",
		Inputs:    []media.AudioInput{{ID: "mic-1", Name: "Microphone (MCHOSE V9 PRO)", ShortName: "MCHOSE V9 PRO", IsDefault: true}},
		MicMuted:  false,
	}
	if mw.shouldShow(idleUnmuted) {
		t.Fatalf("expected auto-hidden media widget to stay hidden when idle and mic unmuted")
	}

	idleMuted := idleUnmuted
	idleMuted.MicMuted = true
	if !mw.shouldShow(idleMuted) {
		t.Fatalf("expected auto-hidden media widget to wake when mic is muted and badge enabled")
	}

	// Render idle muted pill and verify clickable micBadgeR is populated within bounds
	c := newCanvas(0, int(124*mw.scale), int(34*mw.scale))
	if c == nil {
		t.Fatalf("newCanvas failed")
	}
	mw.renderToCanvasEx(c, idleMuted, false, false, mw.scale, false, "")
	c.Close()
	if mw.micBadgeR.W <= 0 || mw.micBadgeR.H <= 0 {
		t.Fatalf("expected non-empty micBadgeR on idle muted widget, got %+v", mw.micBadgeR)
	}

	// Render active muted widget and verify clickable micBadgeR is populated
	activeMuted := makeDemoMediaSnapshot(time.Now())
	activeMuted.MicMuted = true
	c2 := newCanvas(0, int(252*mw.scale), int(36*mw.scale))
	if c2 == nil {
		t.Fatalf("newCanvas failed")
	}
	mw.renderToCanvasEx(c2, activeMuted, false, false, mw.scale, false, "")
	c2.Close()
	if mw.micBadgeR.W <= 0 || mw.micBadgeR.H <= 0 {
		t.Fatalf("expected non-empty micBadgeR on active muted widget, got %+v", mw.micBadgeR)
	}

	// Disabling MediaShowMicBadge hides idle widget again
	_ = cfg.SetMediaShowMicBadge(false)
	if mw.shouldShow(idleMuted) {
		t.Fatalf("expected idle widget to stay hidden when MediaShowMicBadge is disabled")
	}
}

func TestSettingsSystemHotkeysCardAndOSD(t *testing.T) {
	dir := t.TempDir()
	cfgStore := config.LoadFromDir(dir)
	_ = cfgStore.SetHotkeyMicMute("Ctrl+Alt+M")
	_ = cfgStore.SetHotkeyCycleOutput("Ctrl+Alt+O")

	f := &Flyout{
		cfg:          cfgStore,
		scale:        1.0,
		settingsMode: true,
		settingsTab:  settingsTabSystem,
		scrollY:      280, // scroll down to Hotkeys card
		dragRow:      -1,
		dragTarget:   -1,
		focusIdx:     -1,
	}
	hLog, maxScroll := settingsDesiredHeight(settingsTabSystem, false, 0)
	if maxScroll <= 0 {
		t.Fatalf("expected System tab to be scrollable with Hotkeys section")
	}
	c := newCanvas(0, int(flyoutWidth), int(hLog))
	if c == nil {
		t.Fatalf("newCanvas failed")
	}
	f.renderSettingsToCanvas(c, cfgStore.Get(), true, nil, false)
	c.Close()

	got := map[string]bool{}
	for _, ha := range f.hitAreas {
		got[ha.ID] = true
	}
	for _, want := range []string{"cfg:hk:mic_mute", "cfg:hkclear:mic_mute", "cfg:hk:cycle_output", "cfg:hkclear:cycle_output", "cfg:hk:cycle_input", "cfg:hk:open_media"} {
		if !got[want] {
			t.Errorf("missing expected hotkey hitArea %q (got %v)", want, got)
		}
	}

	// Render HotkeyOSD across all icon kinds cleanly
	osd := &HotkeyOSD{cfg: cfgStore, scale: 1.5}
	for _, kind := range []osdIconKind{osdIconMicMuted, osdIconMicActive, osdIconOutput, osdIconInput} {
		osd.kind = kind
		osd.devType = battery.TypeHeadset
		osd.title = "MCHOSE V9 PRO"
		osd.subtitle = "Audio output"
		osd.badgeTxt = "82%"
		ow, oh := osd.measureSize(osd.scale)
		oc := newCanvas(0, int(ow), int(oh))
		if oc == nil {
			t.Fatalf("osd newCanvas failed")
		}
		osd.render(oc, false)
		assertImageNotBlank(t, "hotkey_osd", oc.ToImage())
		oc.Close()
	}
}
