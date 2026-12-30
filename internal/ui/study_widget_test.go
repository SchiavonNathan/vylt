//go:build windows

package ui

import (
	"testing"

	"vylt/internal/brand"
	"vylt/internal/config"
	"vylt/internal/i18n"
	"vylt/internal/study"
)

func TestStudyTaskbarWidgetRenderModesAndDPI(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	sn := study.DemoSnapshot()
	w := &StudyWidget{}
	target := taskbarTarget{
		Index:     1,
		IsPrimary: true,
		TrayRc:    rect{Left: 0, Top: 1032, Right: 1920, Bottom: 1080},
		MonRc:     rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080},
	}

	for _, compact := range []bool{false, true} {
		cfg := config.Default()
		cfg.StudyCompact = compact
		for _, scale := range []float32{1.0, 1.5} {
			bw, bh := w.computeSizeForConfig(sn, cfg, target, scale)
			if bw <= 40 || bh <= 18 {
				t.Fatalf("unexpected study bar size compact=%v scale=%.2f: %dx%d", compact, scale, bw, bh)
			}
			for _, light := range []bool{false, true} {
				c := newCanvas(0, int(bw), int(bh))
				if c == nil {
					t.Fatal("newCanvas failed")
				}
				renderStudyTaskbarToCanvas(c, sn, cfg, light, scale, true, false)
				c.PremultiplyAlpha()
				bg := rgb(20, 22, 26)
				if light {
					bg = rgb(238, 240, 244)
				}
				assertImageNotBlank(t, "study_bar", compositeOverSolid(c, bg))
				c.Close()
			}
		}
	}

	// Tooltip render (Dark & Light)
	tip := &StudyTooltip{scale: 1.5}
	for _, light := range []bool{false, true} {
		tc := newCanvas(0, int(studyTipWidthLog*1.5), int(studyTipHeightLog*1.5))
		if tc == nil {
			t.Fatal("newCanvas tooltip failed")
		}
		tip.renderToCanvas(tc, sn, light)
		assertImageNotBlank(t, "study_tooltip", tc.ToImage())
		tc.Close()
	}
}

func TestStudyFlyoutRenderHitAreasAndInteractions(t *testing.T) {
	i18n.Apply("pt")
	defer i18n.Apply("auto")

	dir := t.TempDir()
	cfgStore := config.LoadFromDir(dir)
	sm := study.NewManager(dir)

	// 1. Render Dark & Light with DemoSnapshot and verify all hitAreas stay in bounds
	demo := study.DemoSnapshot()
	for _, light := range []bool{false, true} {
		sf := &StudyFlyout{cfg: cfgStore, studyMgr: sm, scale: 1.5}
		wPx := int(studyFlyoutWidthLog * sf.scale)
		hPx := int(sf.desiredLogicalHeight(demo) * sf.scale)
		c := newCanvas(0, wPx, hPx)
		if c == nil {
			t.Fatal("newCanvas study flyout failed")
		}
		sf.renderToCanvas(c, demo, light)
		assertHitAreasInBounds(t, "study_flyout", sf.hitAreas, float32(wPx), float32(hPx), false)
		assertImageNotBlank(t, "study_flyout", c.ToImage())
		c.Close()

		seen := map[string]bool{}
		for _, ha := range sf.hitAreas {
			seen[ha.ID] = true
		}
		for _, want := range []string{
			"study:dnd",
			"study:toggle",
			"study:reset",
			"study:skip",
			"study:extend5",
			"study:preset:classic",
			"study:preset:deep",
			"study:preset:sprint",
			"study:sound",
			"study:autostart",
			"study:task:addquick",
			"study:task:cleardone",
		} {
			if !seen[want] {
				t.Errorf("light=%v: missing expected StudyFlyout hitArea %q", light, want)
			}
		}
	}

	// 2. Simulated clicks on live study.Manager
	sf := &StudyFlyout{cfg: cfgStore, studyMgr: sm, scale: 1.0}

	// study:toggle -> starts focus
	if !sf.handleClick("study:toggle") {
		t.Fatal("study:toggle click not handled")
	}
	if sn := sm.Snapshot(); sn.Phase != study.PhaseFocus || !sn.Running {
		t.Fatalf("expected running focus after study:toggle, got phase=%s running=%v", sn.Phase, sn.Running)
	}

	// study:preset:deep -> 50/10
	if !sf.handleClick("study:preset:deep") {
		t.Fatal("study:preset:deep click not handled")
	}
	if sn := sm.Snapshot(); sn.Preset != string(study.PresetDeep) || sn.FocusMin != 50 {
		t.Fatalf("expected deep preset (50m), got preset=%s focusMin=%d", sn.Preset, sn.FocusMin)
	}
	if cfgStore.Get().StudyPreset != string(study.PresetDeep) {
		t.Fatalf("expected config StudyPreset=deep, got %q", cfgStore.Get().StudyPreset)
	}

	// study:task:addquick -> adds quick preset task
	if !sf.handleClick("study:task:addquick") {
		t.Fatal("study:task:addquick click not handled")
	}
	if sn := sm.Snapshot(); len(sn.Tasks) != 1 {
		t.Fatalf("expected 1 task after study:task:addquick, got %d", len(sn.Tasks))
	}

	// study:dnd -> flips DNDEnabled
	prevDND := sm.Snapshot().DNDEnabled
	if !sf.handleClick("study:dnd") {
		t.Fatal("study:dnd click not handled")
	}
	if sn := sm.Snapshot(); sn.DNDEnabled == prevDND {
		t.Fatalf("expected DNDEnabled to flip from %v", prevDND)
	}
}

func TestStudyHotkeysOSDAndToastMood(t *testing.T) {
	// Verify all 3 study hotkey slots exist in hotkeySlotDefs
	wantSlots := map[string]bool{
		hotkeySlotPomodoro:  false,
		hotkeySlotOpenStudy: false,
		hotkeySlotStudyDND:  false,
	}
	for _, def := range hotkeySlotDefs {
		if _, ok := wantSlots[def.Slot]; ok {
			wantSlots[def.Slot] = true
		}
	}
	for slot, found := range wantSlots {
		if !found {
			t.Fatalf("hotkeySlotDefs missing slot %q", slot)
		}
	}

	if got := toastMoodFromTag("study_focus_done"); got != brand.MoodFocus {
		t.Fatalf("expected brand.MoodFocus for study_ tag, got %v", got)
	}

	// Render HotkeyOSD for the 3 new study icon kinds
	dir := t.TempDir()
	cfgStore := config.LoadFromDir(dir)
	osd := &HotkeyOSD{cfg: cfgStore, scale: 1.5}
	for _, kind := range []osdIconKind{osdIconPomodoro, osdIconBreak, osdIconStudyDND} {
		osd.kind = kind
		osd.title = "Foco"
		osd.subtitle = "Matemática · Exercícios"
		osd.badgeTxt = "25:00"
		ow, oh := osd.measureSize(osd.scale)
		oc := newCanvas(0, int(ow), int(oh))
		if oc == nil {
			t.Fatalf("newCanvas OSD failed for kind %d", kind)
		}
		osd.render(oc, false)
		assertImageNotBlank(t, "study_osd", oc.ToImage())
		oc.Close()
	}
}
