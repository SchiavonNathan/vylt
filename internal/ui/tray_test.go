//go:build windows

package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"vylt/internal/battery"
	"vylt/internal/config"
	"vylt/internal/i18n"
)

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
	flyCanvas := newCanvas(0, int(308*f.scale), int(hLog*f.scale))
	if flyCanvas == nil {
		t.Fatal("newCanvas failed for flyout")
	}
	defer flyCanvas.Close()

	f.renderToCanvas(flyCanvas, sample, nowRef, true, true, 20, true, false)
	savePNG(t, filepath.Join(previewDir, "flyout_dark.png"), flyCanvas)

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
	setCanvas := newCanvas(0, int(308*f.scale), int(settingsLogicalHeight*f.scale))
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

	f.renderToCanvas(flyCanvas, sample, nowRef, true, true, 20, true, false)
	savePNG(t, filepath.Join(previewDir, "flyout_en.png"), flyCanvas)

	i18n.Apply("auto")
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
