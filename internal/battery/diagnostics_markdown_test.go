//go:build windows

package battery

import (
	"strings"
	"testing"
	"time"

	"vylt/internal/hid"
)

func TestSanitizeDiagnosticTextAndHIDPath(t *testing.T) {
	raw := `File C:\Users\JohnDoe\AppData\Local\Vylt\config.json | BT AA:BB:CC:DD:EE:FF | id=bt:a1b2c3d4e5f6 | {4d1e55b2-f16f-11cf-88cb-001111000030}`
	san := SanitizeDiagnosticText(raw)
	for _, leak := range []string{"JohnDoe", "AA:BB:CC:DD:EE:FF", "a1b2c3d4e5f6", "4d1e55b2"} {
		if strings.Contains(san, leak) {
			t.Fatalf("expected %q to be redacted in %q", leak, san)
		}
	}
	if !strings.Contains(san, `C:\Users\<redacted>\AppData`) {
		t.Fatalf("expected redacted user path, got %q", san)
	}

	hidPath := `\\?\hid#vid_1d57&pid_fa60&mi_02&col01#7&1234abcd&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`
	sanPath := SanitizeHIDPath(hidPath)
	if !strings.Contains(sanPath, "vid_1d57&pid_fa60&mi_02&col01") {
		t.Fatalf("expected VID/PID/MI/COL to be preserved in %q", sanPath)
	}
	if strings.Contains(sanPath, "1234abcd") || strings.Contains(sanPath, "4d1e55b2") {
		t.Fatalf("expected instance serial & GUID to be redacted in %q", sanPath)
	}
}

func TestFormatGitHubIssueMarkdown(t *testing.T) {
	now := time.Date(2026, 12, 14, 19, 0, 0, 0, time.UTC)
	devs := []DeviceBattery{
		{
			Name:          "ATK A9 Air Ultimate",
			Type:          TypeMouse,
			Connection:    "2.4 GHz",
			Level:         80,
			LastKnown:     80,
			Protocol:      "Compx 17B",
			DPI:           4000,
			PollingRateHz: 1000,
		},
	}
	eps := []hid.DeviceInfo{
		{VendorID: 0x1D57, ProductID: 0xFA60, UsagePage: 0x000A, Usage: 0x0001, InputReportLen: 5, Manufacturer: "Delux", Product: "M400"},
	}
	failed := []string{`\\?\hid#vid_248a&pid_5b2f#8&deadbeef&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`}
	bt := []string{"Delux M400 [bt:112233445566] AA:BB:CC:DD:EE:FF"}

	mdPT := FormatGitHubIssueMarkdown("1.6.0", "pt", devs, eps, failed, bt, now)
	if !strings.Contains(mdPT, "## Solicitação de Suporte a Dispositivo") ||
		!strings.Contains(mdPT, "4000 DPI · 1 kHz") ||
		!strings.Contains(mdPT, "`1D57:FA60`") ||
		strings.Contains(mdPT, "deadbeef") ||
		strings.Contains(mdPT, "AA:BB:CC:DD:EE:FF") ||
		strings.Contains(mdPT, "112233445566") {
		t.Fatalf("unexpected PT Markdown output:\n%s", mdPT)
	}

	mdEN := FormatGitHubIssueMarkdown("1.6.0", "en", devs, eps, nil, nil, now)
	if !strings.Contains(mdEN, "## Device Support Request") || !strings.Contains(mdEN, "### USB HID Endpoints") {
		t.Fatalf("unexpected EN Markdown output:\n%s", mdEN)
	}
}
