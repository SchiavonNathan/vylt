//go:build windows

package battery

import "testing"

func TestFormatMouseTelemetry(t *testing.T) {
	if got := FormatMouseTelemetry(1600, 1000); got != "1600 DPI · 1 kHz" {
		t.Fatalf("unexpected format: %q", got)
	}
	if got := FormatMouseTelemetry(4000, 4000); got != "4000 DPI · 4 kHz" {
		t.Fatalf("unexpected 4kHz format: %q", got)
	}
	if got := FormatMouseTelemetry(800, 500); got != "800 DPI · 500 Hz" {
		t.Fatalf("unexpected 500Hz format: %q", got)
	}
	if got := FormatMouseTelemetry(1200, 0); got != "1200 DPI" {
		t.Fatalf("unexpected DPI-only format: %q", got)
	}
	if got := FormatMouseTelemetry(0, 8000); got != "8 kHz" {
		t.Fatalf("unexpected rate-only format: %q", got)
	}
	if got := FormatMouseTelemetry(0, 0); got != "" {
		t.Fatalf("expected empty format for zero telemetry, got %q", got)
	}
	if got := FormatMouseTelemetry(10, 9999); got != "" {
		t.Fatalf("expected out-of-range telemetry to be ignored, got %q", got)
	}
}

func TestLogitechHIDPPTelemetryParsers(t *testing.T) {
	// 1600 DPI = 0x0640
	dpiResp := []byte{0x11, 0xFF, 0x09, 0x1A, 0x00, 0x06, 0x40, 0x03, 0x20}
	if dpi, ok := parseLogitechHIDPPDpi(dpiResp); !ok || dpi != 1600 {
		t.Fatalf("expected 1600 DPI, got ok=%v dpi=%d", ok, dpi)
	}
	// Classic report rate 0x8060: 1ms -> 1000 Hz, 2ms -> 500 Hz
	if hz, ok := parseLogitechHIDPPRate(0x8060, []byte{0x11, 0xFF, 0x0A, 0x1A, 0x01}); !ok || hz != 1000 {
		t.Fatalf("expected 1000 Hz, got ok=%v hz=%d", ok, hz)
	}
	if hz, ok := parseLogitechHIDPPRate(0x8060, []byte{0x11, 0xFF, 0x0A, 0x1A, 0x02}); !ok || hz != 500 {
		t.Fatalf("expected 500 Hz, got ok=%v hz=%d", ok, hz)
	}
	// Extended report rate 0x8061: index 5 -> 4000 Hz, index 6 -> 8000 Hz
	if hz, ok := parseLogitechHIDPPRate(0x8061, []byte{0x11, 0xFF, 0x0A, 0x2A, 0x05}); !ok || hz != 4000 {
		t.Fatalf("expected 4000 Hz, got ok=%v hz=%d", ok, hz)
	}
	if hz, ok := parseLogitechHIDPPRate(0x8061, []byte{0x11, 0xFF, 0x0A, 0x2A, 0x06}); !ok || hz != 8000 {
		t.Fatalf("expected 8000 Hz, got ok=%v hz=%d", ok, hz)
	}
}

func TestRazerTelemetryParsers(t *testing.T) {
	// 3200 DPI = 0x0C80 at resp[10..11]
	dpiResp := make([]byte, 20)
	dpiResp[1] = 0x02
	dpiResp[10], dpiResp[11] = 0x0C, 0x80
	if dpi, ok := parseRazerDpi(dpiResp); !ok || dpi != 3200 {
		t.Fatalf("expected 3200 DPI, got ok=%v dpi=%d", ok, dpi)
	}
	// Extended poll rate: 0x10 = 8000 Hz, 0x40 = 2000 Hz
	rateResp := make([]byte, 12)
	rateResp[9] = 0x10
	if hz, ok := parseRazerPollRate(true, rateResp); !ok || hz != 8000 {
		t.Fatalf("expected 8000 Hz, got ok=%v hz=%d", ok, hz)
	}
	rateResp[9] = 0x01
	if hz, ok := parseRazerPollRate(false, rateResp); !ok || hz != 1000 {
		t.Fatalf("expected 1000 Hz classic, got ok=%v hz=%d", ok, hz)
	}
}

func TestCompxTelemetryParsers(t *testing.T) {
	if hz, ok := parseCompxPollingCode(0x01); !ok || hz != 1000 {
		t.Fatalf("expected 1000 Hz, got ok=%v hz=%d", ok, hz)
	}
	if hz, ok := parseCompxPollingCode(0x40); !ok || hz != 8000 {
		t.Fatalf("expected 8000 Hz, got ok=%v hz=%d", ok, hz)
	}
	// 4000 DPI: raw = 4000/50 - 1 = 79 (0x4F), slot = [0x4F, 0x4F, 0x00, 0xB7] -> sum & 0xFF == 0x55
	slot := []byte{0x4F, 0x4F, 0x00, 0xB7}
	if dpi, ok := parseCompxDpiSlot(slot); !ok || dpi != 4000 {
		t.Fatalf("expected 4000 DPI, got ok=%v dpi=%d", ok, dpi)
	}
	// Corrupt checksum rejected
	badSlot := []byte{0x4F, 0x4F, 0x00, 0x00}
	if _, ok := parseCompxDpiSlot(badSlot); ok {
		t.Fatal("expected corrupt Compx DPI slot checksum to be rejected")
	}
}
