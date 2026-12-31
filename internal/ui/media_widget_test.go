//go:build windows

package ui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/media"
)

func TestComputeMediaWidgetXY(t *testing.T) {
	target := taskbarTarget{
		Index:     1,
		IsPrimary: true,
		TrayRc:    rect{Left: 0, Top: 1032, Right: 1920, Bottom: 1080},
		MonRc:     rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080},
	}

	// Default auto-placement: left side of taskbar, detached from battery bar on the right
	x, y := computeMediaWidgetXY(target, 252, 36, 1.0, -1, true)
	if x != 14 {
		t.Fatalf("expected auto left x=14, got %d", x)
	}
	if y != 1038 {
		t.Fatalf("expected centered y=1038, got %d", y)
	}

	// User-dragged X is preserved independently
	x2, _ := computeMediaWidgetXY(target, 252, 36, 1.0, 420, true)
	if x2 != 420 {
		t.Fatalf("expected saved x=420, got %d", x2)
	}

	// Clamped cleanly inside right edge
	x3, _ := computeMediaWidgetXY(target, 252, 36, 1.0, 2000, true)
	if x3 != 1920-252-6 {
		t.Fatalf("expected clamped x=%d, got %d", 1920-252-6, x3)
	}
}

func TestMediaWidgetHitTest(t *testing.T) {
	w := &MediaWidget{scale: 1.0}
	cw, ch := float32(252), float32(36)
	prevR, playR, nextR := w.buttonRects(cw, ch, 1.0, false)

	if got := w.hitTestBtn(prevR.X+prevR.W/2, prevR.Y+prevR.H/2, cw, ch, 1.0, false); got != "prev" {
		t.Fatalf("expected prev, got %q", got)
	}
	if got := w.hitTestBtn(playR.X+playR.W/2, playR.Y+playR.H/2, cw, ch, 1.0, false); got != "play" {
		t.Fatalf("expected play, got %q", got)
	}
	if got := w.hitTestBtn(nextR.X+nextR.W/2, nextR.Y+nextR.H/2, cw, ch, 1.0, false); got != "next" {
		t.Fatalf("expected next, got %q", got)
	}
	if got := w.hitTestBtn(40, 16, cw, ch, 1.0, false); got != "body" {
		t.Fatalf("expected body, got %q", got)
	}
}

func TestMediaHeadlessRenderPreviews(t *testing.T) {
	mgr := media.NewManager()
	mgr.SetDemoMode(true)
	sn := mgr.Snapshot()

	devs := []battery.DeviceBattery{
		{ID: "m1", Name: "ATK Dragonfly A9", Type: battery.TypeMouse, Level: 84, State: battery.StateDischarging},
		{ID: "h1", Name: "MCHOSE V9 PRO", Vendor: "MCHOSE", Type: battery.TypeHeadset, Connection: "2.4 GHz", Level: 62, State: battery.StateCharging},
		{ID: "k1", Name: "Aula F75", Type: battery.TypeKeyboard, Level: 100, State: battery.StateFull},
	}

	outDir := os.Getenv("VYLT_MEDIA_PREVIEW_DIR")

	saveComposite := func(name string, c *canvas, bg color.NRGBA) {
		if outDir == "" {
			return
		}
		_ = os.MkdirAll(outDir, 0o755)
		img := image.NewNRGBA(image.Rect(0, 0, c.w, c.h))
		for y := 0; y < c.h; y++ {
			for x := 0; x < c.w; x++ {
				off := (y*c.w + x) * 4
				sb, sg, sr, sa := c.pixels[off], c.pixels[off+1], c.pixels[off+2], c.pixels[off+3]
				a := float64(sa) / 255.0
				r := uint8(float64(sr)*a + float64(bg.R)*(1-a) + 0.5)
				g := uint8(float64(sg)*a + float64(bg.G)*(1-a) + 0.5)
				b := uint8(float64(sb)*a + float64(bg.B)*(1-a) + 0.5)
				img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
			}
		}
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		defer f.Close()
		_ = png.Encode(f, img)
	}

	// 1. Taskbar MediaWidget renders (2x HiDPI crispness)
	w := &MediaWidget{scale: 2.0, animTick: 4}
	for _, tc := range []struct {
		name    string
		light   bool
		compact bool
		hover   bool
		btn     string
		bg      color.NRGBA
	}{
		{"widget_dark_default.png", false, false, false, "", color.NRGBA{28, 31, 38, 255}},
		{"widget_dark_hover.png", false, false, true, "play", color.NRGBA{28, 31, 38, 255}},
		{"widget_dark_compact.png", false, true, false, "", color.NRGBA{28, 31, 38, 255}},
		{"widget_light_default.png", true, false, false, "", color.NRGBA{235, 240, 246, 255}},
	} {
		pw, ph := w.computeSizeForScale(tc.compact, 2.0)
		c := newCanvas(0, int(pw), int(ph))
		if c == nil {
			t.Fatalf("newCanvas failed for %s", tc.name)
		}
		w.renderToCanvasEx(c, sn, tc.light, tc.compact, 2.0, tc.hover, tc.btn)
		saveComposite(tc.name, c, tc.bg)
		c.Close()
	}

	// 2. MediaFlyout renders (Dark & Light — BitBlt opaque window surface)
	saveOpaque := func(name string, c *canvas) {
		if outDir == "" {
			return
		}
		_ = os.MkdirAll(outDir, 0o755)
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		defer f.Close()
		_ = png.Encode(f, c.ToImage())
	}

	mf := &MediaFlyout{scale: 2.0, eqTick: 3}
	hLog := mf.desiredHeight(sn)
	for _, tc := range []struct {
		name  string
		light bool
		mode  int
	}{
		{"flyout_dark.png", false, mediaPanelClosed},
		{"flyout_light.png", true, mediaPanelClosed},
		{"flyout_outputs_dark.png", false, mediaPanelOutputs},
		{"flyout_mixer_dark.png", false, mediaPanelMixer},
		{"flyout_mixer_light.png", true, mediaPanelMixer},
	} {
		mf.panelMode = tc.mode
		hCur := mf.desiredHeight(sn)
		c := newCanvas(0, int(mediaFlyoutWidthLog*2), int(hCur*2))
		if c == nil {
			t.Fatalf("newCanvas failed for %s", tc.name)
		}
		mf.renderToCanvas(c, sn, devs, tc.light)
		saveOpaque(tc.name, c)
		c.Close()
	}
	mf.panelMode = mediaPanelClosed
	_ = hLog

	// 3. MediaTooltip render (BitBlt opaque window surface)
	mt := &MediaTooltip{scale: 2.0}
	cTip := newCanvas(0, int(mediaTipWidthLog*2), int(mediaTipHeightLog*2))
	if cTip == nil {
		t.Fatalf("newCanvas failed for tooltip")
	}
	mt.renderToCanvas(cTip, sn, false)
	saveOpaque("tooltip_dark.png", cTip)
	cTip.Close()
}

func TestMediaWidgetIdleCompactAndFocusHitArea(t *testing.T) {
	target := taskbarTarget{
		Index:     1,
		IsPrimary: true,
		TrayRc:    rect{Left: 0, Top: 1032, Right: 1920, Bottom: 1080},
		MonRc:     rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080},
	}
	w := &MediaWidget{scale: 1.0}
	activeW, _ := w.computeSizeForState(false, false, target, 1.0)
	idleW, idleH := w.computeSizeForState(false, true, target, 1.0)
	if idleW >= activeW {
		t.Fatalf("expected idle width (%d) < active width (%d)", idleW, activeW)
	}

	// Render idle pill without panic
	idleSnap := media.Snapshot{Volume: 0.68, OutputName: "Fones de ouvido (MCHOSE V9 PRO)"}
	cIdle := newCanvas(0, int(idleW), int(idleH))
	if cIdle == nil {
		t.Fatalf("newCanvas failed for idle widget")
	}
	w.renderToCanvasOriented(cIdle, idleSnap, false, false, 1.0, true, "body", "", false)
	cIdle.Close()

	// Verify MediaFlyout registers media:focus hit area and smooth seek preview works
	mgr := media.NewManager()
	mgr.SetDemoMode(true)
	sn := mgr.Snapshot()
	mf := &MediaFlyout{scale: 1.0, mediaMgr: mgr}
	hCur := mf.desiredHeight(sn)
	cFly := newCanvas(0, int(mediaFlyoutWidthLog), int(hCur))
	if cFly == nil {
		t.Fatalf("newCanvas failed for flyout")
	}
	defer cFly.Close()
	mf.renderToCanvas(cFly, sn, nil, false)

	foundFocus := false
	for _, ha := range mf.hitAreas {
		if ha.ID == "media:focus" {
			foundFocus = true
			break
		}
	}
	if !foundFocus {
		t.Fatalf("expected media:focus hit area on active flyout")
	}

	midX := mf.seekRect.X + mf.seekRect.W*0.5
	if !mf.previewSeekAt(midX) {
		t.Fatalf("expected previewSeekAt to succeed")
	}
	if !mf.seekPreviewActive || mf.seekPreviewFrac < 0.49 || mf.seekPreviewFrac > 0.51 {
		t.Fatalf("unexpected seek preview state: active=%v frac=%v", mf.seekPreviewActive, mf.seekPreviewFrac)
	}
}

func TestVinylSpinPhysicsAndAudioBatteryCombo(t *testing.T) {
	// 1. Verify smooth turntable spin-up and coast-down physics
	var vs vinylState
	t0 := time.Date(2026, 12, 15, 16, 0, 0, 0, time.UTC)
	if !vs.step(true, t0) {
		t.Fatalf("expected vinyl to need animation when playing starts")
	}
	if vs.armPos < 0.99 || vs.velocity <= 0 {
		t.Fatalf("expected engaged arm and positive velocity on initial play, got arm=%v vel=%v", vs.armPos, vs.velocity)
	}

	angleBefore := vs.angleRad
	vs.step(true, t0.Add(200*time.Millisecond))
	if vs.angleRad <= angleBefore {
		t.Fatalf("expected disc angle to advance while playing")
	}

	// Pause: velocity should smoothly decelerate and tonearm should retract to 0
	cur := t0.Add(200 * time.Millisecond)
	for i := 0; i < 40; i++ {
		cur = cur.Add(50 * time.Millisecond)
		vs.step(false, cur)
	}
	if vs.velocity != 0 {
		t.Fatalf("expected vinyl velocity to settle to 0 after coast-down, got %v", vs.velocity)
	}
	if vs.armPos != 0 {
		t.Fatalf("expected tonearm to retract to 0 after pause, got %v", vs.armPos)
	}
	if vs.needsAnim(false) {
		t.Fatalf("expected needsAnim(false) to be false once stopped")
	}

	// 2. Headless render of Vinyl Spin + Headset Battery combo in MediaWidget & MediaFlyout
	t.Setenv("APPDATA", t.TempDir())
	store := config.Load()
	if err := store.SetMediaVinylMode(true); err != nil {
		t.Fatalf("SetMediaVinylMode: %v", err)
	}
	if err := store.SetMediaAudioBattery(true); err != nil {
		t.Fatalf("SetMediaAudioBattery: %v", err)
	}

	mgr := media.NewManager()
	mgr.SetDemoMode(true)
	sn := mgr.Snapshot()
	devs := []battery.DeviceBattery{
		{ID: "h1", Name: "MCHOSE V9 PRO", Vendor: "MCHOSE", Type: battery.TypeHeadset, Connection: "2.4 GHz", Level: 68, State: battery.StateDischarging},
	}

	w := &MediaWidget{
		scale:       1.5,
		cfg:         store,
		testDevices: devs,
		vinyl:       vinylState{angleRad: 1.2, velocity: vinylTargetRadPerSec, armPos: 1.0},
	}
	for _, compact := range []bool{false, true} {
		pw, ph := w.computeSizeForScale(compact, 1.5)
		c := newCanvas(0, int(pw), int(ph))
		if c == nil {
			t.Fatalf("newCanvas failed (compact=%v)", compact)
		}
		w.renderToCanvasOriented(c, sn, false, compact, 1.5, true, "body", "", false)
		c.Close()
	}

	mf := &MediaFlyout{
		scale:    1.5,
		cfg:      store,
		mediaMgr: mgr,
		vinyl:    vinylState{angleRad: 0.8, velocity: vinylTargetRadPerSec, armPos: 1.0},
	}
	hCur := mf.desiredHeight(sn)
	cFly := newCanvas(0, int(mediaFlyoutWidthLog*1.5), int(hCur*1.5))
	if cFly == nil {
		t.Fatalf("newCanvas failed for vinyl flyout")
	}
	defer cFly.Close()
	mf.renderToCanvas(cFly, sn, devs, false)

	// Verify both the footer button and the matched headset battery chip register "media:batteries"
	battHits := 0
	for _, ha := range mf.hitAreas {
		if ha.ID == "media:batteries" {
			battHits++
		}
	}
	if battHits < 2 {
		t.Fatalf("expected clickable headset battery chip + footer link (>=2 media:batteries hit areas), got %d", battHits)
	}
}

func TestMediaQuickWinsUXAndOutputsFiltering(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	store := config.Load()

	mgr := media.NewManager()
	mgr.SetDemoMode(true)
	sn := mgr.Snapshot()

	// 1. Widget inline volume OSD renders cleanly in standard, compact, and vertical modes
	w := &MediaWidget{scale: 1.5, cfg: store, mediaMgr: mgr}
	w.triggerVolumeOSD(0.75, false)
	if !w.isVolumeOSDActive(time.Now()) {
		t.Fatalf("expected inline volume OSD to be active right after trigger")
	}
	for _, tc := range []struct {
		compact  bool
		vertical bool
		cw, ch   int
	}{
		{false, false, 378, 54},
		{true, false, 252, 51},
		{false, true, 90, 153},
	} {
		c := newCanvas(0, tc.cw, tc.ch)
		if c == nil {
			t.Fatalf("newCanvas failed for OSD render")
		}
		w.renderToCanvasOriented(c, sn, false, tc.compact, 1.5, true, "body", "", tc.vertical)
		c.Close()
	}

	// 2. Flyout disables unsupported controls (CanShuffle/CanRepeat/CanSeek = false)
	limited := sn
	act := *sn.Active
	act.CanShuffle = false
	act.CanRepeat = false
	act.CanSeek = false
	limited.Active = &act

	mf := &MediaFlyout{scale: 1.0, cfg: store, mediaMgr: mgr}
	cFly := newCanvas(0, int(mediaFlyoutWidthLog), int(mf.desiredHeight(limited)))
	if cFly == nil {
		t.Fatalf("newCanvas failed for limited flyout")
	}
	mf.renderToCanvas(cFly, limited, nil, false)
	cFly.Close()
	for _, ha := range mf.hitAreas {
		if ha.ID == "media:shuffle" || ha.ID == "media:repeat" || ha.ID == "media:seek" {
			t.Fatalf("expected unsupported control %q not to register a hitArea", ha.ID)
		}
	}

	// 3. Flyout hover seekbar preview & keyboard shortcuts
	mf.seekHoverActive = true
	mf.seekHoverFrac = 0.5
	mf.hoverID = "media:seek"
	cFly2 := newCanvas(0, int(mediaFlyoutWidthLog), int(mf.desiredHeight(sn)))
	if cFly2 == nil {
		t.Fatalf("newCanvas failed for seek hover flyout")
	}
	mf.renderToCanvas(cFly2, sn, nil, false)
	cFly2.Close()

	origPos := mgr.Snapshot().Active.Position
	mf.handleKeyDownWithMods(vkRight, false, false)
	if gotPos := mgr.Snapshot().Active.Position; gotPos <= origPos {
		t.Fatalf("expected vkRight to seek forward, before=%v after=%v", origPos, gotPos)
	}
	origVol := mgr.Snapshot().Volume
	mf.handleKeyDownWithMods(vkUp, false, false)
	if gotVol := mgr.Snapshot().Volume; gotVol <= origVol {
		t.Fatalf("expected vkUp to raise volume, before=%v after=%v", origVol, gotVol)
	}
	mf.handleKeyDownWithMods('M', false, false)
	if !mgr.Snapshot().Muted {
		t.Fatalf("expected M key to mute master audio")
	}
	mf.handleKeyDownWithMods('M', false, true)
	if !mgr.Snapshot().MicMuted {
		t.Fatalf("expected Shift+M key to mute microphone")
	}
	mf.handleKeyDownWithMods('S', false, false)
	if !mgr.Snapshot().Active.Shuffle {
		t.Fatalf("expected S key to toggle shuffle")
	}
	mf.handleKeyDownWithMods('R', false, false)
	if mgr.Snapshot().Active.Repeat == media.RepeatNone {
		t.Fatalf("expected R key to cycle repeat mode")
	}

	// 4. Outputs favorite + hide sorting and Mic voice level meter render
	if fav, err := store.ToggleMediaFavoriteOutput("demo-edifier"); err != nil || !fav {
		t.Fatalf("ToggleMediaFavoriteOutput failed: fav=%v err=%v", fav, err)
	}
	if hid, err := store.ToggleMediaHiddenOutput("demo-mon"); err != nil || !hid {
		t.Fatalf("ToggleMediaHiddenOutput failed: hid=%v err=%v", hid, err)
	}
	outs, visCount, hidCount := mf.sortedVisibleOutputs(sn)
	if hidCount != 1 || visCount != len(sn.Outputs)-1 {
		t.Fatalf("unexpected output counts: vis=%d hid=%d", visCount, hidCount)
	}
	if len(outs) < 2 || outs[0].ID != "demo-v9" || outs[1].ID != "demo-edifier" {
		t.Fatalf("expected default first then favorite second, got %+v", outs)
	}

	for _, mode := range []int{mediaPanelOutputs, mediaPanelInputs} {
		mf.panelMode = mode
		cPanel := newCanvas(0, int(mediaFlyoutWidthLog), int(mf.desiredHeight(sn)))
		if cPanel == nil {
			t.Fatalf("newCanvas failed for panelMode=%d", mode)
		}
		mf.renderToCanvas(cPanel, sn, nil, false)
		cPanel.Close()
	}
}

func TestMediaAppBadgeAndLogos(t *testing.T) {
	cases := []struct {
		sess      media.SessionInfo
		wantIcon  string
		wantLabel string
	}{
		{media.SessionInfo{ID: "Spotify.exe", AppName: "Spotify"}, "spotify", "Spotify"},
		{media.SessionInfo{ID: "chrome.exe", AppName: "Chrome", Album: "YouTube Music"}, "ytmusic", "YT Music"},
		{media.SessionInfo{ID: "chrome.exe", AppName: "Chrome", Album: "YouTube"}, "youtube", "YouTube"},
		{media.SessionInfo{ID: "chrome.exe", AppName: "Chrome", Title: "Podcast"}, "chrome", "Chrome"},
		{media.SessionInfo{ID: "msedge.exe", AppName: "Edge"}, "edge", "Edge"},
		{media.SessionInfo{ID: "firefox.exe", AppName: "Firefox"}, "firefox", "Firefox"},
		{media.SessionInfo{ID: "vlc.exe", AppName: "VLC"}, "vlc", "VLC"},
		{media.SessionInfo{ID: "AppleMusic.exe", AppName: "Apple Music"}, "applemusic", "Apple Music"},
		{media.SessionInfo{ID: "unknown.exe", AppName: "Foobar"}, "generic", "Foobar"},
	}

	c := newCanvas(0, 64, 64)
	if c == nil {
		t.Fatalf("newCanvas failed")
	}
	defer c.Close()

	for _, tc := range cases {
		gotIcon, gotLbl := ResolveMediaAppBadge(tc.sess)
		if gotIcon != tc.wantIcon || gotLbl != tc.wantLabel {
			t.Errorf("ResolveMediaAppBadge(%+v) = (%q, %q), want (%q, %q)", tc.sess, gotIcon, gotLbl, tc.wantIcon, tc.wantLabel)
		}
		c.DrawMediaAppLogo(gotIcon, 8, 8, 28, rgb(56, 189, 248))
	}
	for _, extra := range []string{"opera", "brave", "deezer", "tidal", "soundcloud", "discord", "amazonmusic"} {
		c.DrawMediaAppLogo(extra, 8, 8, 28, rgb(56, 189, 248))
	}
}
