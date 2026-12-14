//go:build windows

package battery

import (
	"fmt"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"vylt/internal/hid"
)

var (
	reWinUserPath = regexp.MustCompile(`(?i)([A-Z]:\\Users\\)([^\\/\s]+)`)
	reMacColon    = regexp.MustCompile(`(?i)\b([0-9a-f]{2}[:-]){5}[0-9a-f]{2}\b`)
	reBtHexID     = regexp.MustCompile(`(?i)\b(bt:|ble:|dev_)([0-9a-f]{12})\b`)
	reGUID        = regexp.MustCompile(`(?i)\{[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\}`)
)

// SanitizeDiagnosticText strips personally identifiable tokens (Windows usernames in paths,
// Bluetooth MAC addresses, 12-hex BT device IDs, and device GUIDs) from diagnostic output
// before sharing it in a public GitHub issue.
func SanitizeDiagnosticText(s string) string {
	if s == "" {
		return ""
	}
	out := reWinUserPath.ReplaceAllString(s, `${1}<redacted>`)
	out = reMacColon.ReplaceAllString(out, "XX:XX:XX:XX:XX:XX")
	out = reBtHexID.ReplaceAllString(out, "${1}<redacted-mac>")
	out = reGUID.ReplaceAllString(out, "{<redacted-guid>}")
	return out
}

// SanitizeHIDPath preserves VID/PID/MI/COL hardware identifiers from a Windows HID device path
// while redacting the unique per-device instance serial number and interface GUID.
func SanitizeHIDPath(p string) string {
	if p == "" {
		return ""
	}
	// Typical Windows HID path: \\?\hid#vid_1d57&pid_fa60&mi_02&col01#7&1234abcd&0&0000#{4d1e55b2-...}
	parts := strings.Split(p, "#")
	if len(parts) >= 3 {
		parts[2] = "<redacted-instance>"
		if len(parts) >= 4 {
			parts[3] = "{<redacted-guid>}"
		}
		return SanitizeDiagnosticText(strings.Join(parts, "#"))
	}
	return SanitizeDiagnosticText(p)
}

func escapeMarkdownCell(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

// FormatGitHubIssueMarkdown builds a sanitized, copy-paste-ready Markdown diagnostic report
// tailored for GitHub "Request Device Support" issues.
func FormatGitHubIssueMarkdown(version, lang string, devs []DeviceBattery, endpoints []hid.DeviceInfo, failed []string, btLines []string, now time.Time) string {
	if now.IsZero() {
		now = time.Now()
	}
	isPT := strings.HasPrefix(strings.ToLower(strings.TrimSpace(lang)), "pt")

	var sb strings.Builder
	if isPT {
		sb.WriteString("## Solicitação de Suporte a Dispositivo\n\n")
		sb.WriteString("### Informações do dispositivo\n")
		sb.WriteString("- **Marca e modelo:** *(ex.: Delux M400, Logitech G Pro X, Razer Barracuda X)*\n")
		sb.WriteString("- **Tipo:** *(Mouse / Teclado / Headset / Controle / Fone TWS)*\n")
		sb.WriteString("- **Conexão:** *(Dongle 2.4 GHz / Bluetooth / Cabo USB)*\n")
		sb.WriteString("- **Software oficial instalado:** *(ex.: DELUX, G HUB, Synapse, nenhum)*\n")
		fmt.Fprintf(&sb, "- **Vylt:** `v%s` (`%s/%s`)\n", version, runtime.GOOS, runtime.GOARCH)
		fmt.Fprintf(&sb, "- **Gerado em:** `%s`\n\n", now.UTC().Format("2006-01-02 15:04 UTC"))
		sb.WriteString("> *Relatório sanitizado automaticamente (nomes de usuário, endereços MAC e seriais de instância removidos).*\n\n")
	} else {
		sb.WriteString("## Device Support Request\n\n")
		sb.WriteString("### Device Information\n")
		sb.WriteString("- **Brand & model:** *(e.g., Delux M400, Logitech G Pro X, Razer Barracuda X)*\n")
		sb.WriteString("- **Device type:** *(Mouse / Keyboard / Headset / Controller / TWS Earbuds)*\n")
		sb.WriteString("- **Connection:** *(2.4 GHz Dongle / Bluetooth / USB Cable)*\n")
		sb.WriteString("- **Official software installed:** *(e.g., DELUX, G HUB, Synapse, none)*\n")
		fmt.Fprintf(&sb, "- **Vylt:** `v%s` (`%s/%s`)\n", version, runtime.GOOS, runtime.GOARCH)
		fmt.Fprintf(&sb, "- **Generated:** `%s`\n\n", now.UTC().Format("2006-01-02 15:04 UTC"))
		sb.WriteString("> *Automatically sanitized (Windows usernames, Bluetooth MAC addresses, and instance serials removed).*\n\n")
	}

	// Detected devices
	if isPT {
		fmt.Fprintf(&sb, "### Dispositivos detectados (%d)\n\n", len(devs))
	} else {
		fmt.Fprintf(&sb, "### Detected Devices (%d)\n\n", len(devs))
	}
	if len(devs) == 0 {
		if isPT {
			sb.WriteString("_Nenhum dispositivo sem fio detectado._\n\n")
		} else {
			sb.WriteString("_No wireless devices detected._\n\n")
		}
	} else {
		if isPT {
			sb.WriteString("| Dispositivo | Tipo | Conexão | Bateria | Protocolo | Telemetria |\n")
		} else {
			sb.WriteString("| Device | Type | Connection | Battery | Protocol | Telemetry |\n")
		}
		sb.WriteString("| :--- | :--- | :--- | :---: | :--- | :--- |\n")
		for _, d := range devs {
			lvl := "—"
			if d.EffectiveLevel() >= 0 {
				lvl = fmt.Sprintf("%d%%", d.EffectiveLevel())
			}
			tele := FormatMouseTelemetry(d.DPI, d.PollingRateHz)
			if tele == "" {
				tele = "—"
			}
			fmt.Fprintf(&sb, "| %s | `%s` | %s | %s | `%s` | %s |\n",
				escapeMarkdownCell(SanitizeDiagnosticText(d.Name)),
				d.Type,
				escapeMarkdownCell(d.Connection),
				lvl,
				escapeMarkdownCell(d.Protocol),
				escapeMarkdownCell(tele),
			)
		}
		sb.WriteString("\n")
	}

	// HID endpoints sorted deterministically by VID, PID, UsagePage, Usage
	sorted := make([]hid.DeviceInfo, len(endpoints))
	copy(sorted, endpoints)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].VendorID != sorted[j].VendorID {
			return sorted[i].VendorID < sorted[j].VendorID
		}
		if sorted[i].ProductID != sorted[j].ProductID {
			return sorted[i].ProductID < sorted[j].ProductID
		}
		if sorted[i].UsagePage != sorted[j].UsagePage {
			return sorted[i].UsagePage < sorted[j].UsagePage
		}
		return sorted[i].Usage < sorted[j].Usage
	})

	if isPT {
		fmt.Fprintf(&sb, "### Endpoints USB HID (%d acessíveis, %d falhas)\n\n", len(sorted), len(failed))
		sb.WriteString("<details>\n<summary>Expandir tabela HID completa</summary>\n\n")
	} else {
		fmt.Fprintf(&sb, "### USB HID Endpoints (%d accessible, %d open failures)\n\n", len(sorted), len(failed))
		sb.WriteString("<details>\n<summary>Expand full HID table</summary>\n\n")
	}

	if len(sorted) == 0 {
		sb.WriteString("_None_\n\n")
	} else {
		sb.WriteString("| VID:PID | UsagePage | Usage | In | Out | Feat | Manufacturer | Product |\n")
		sb.WriteString("| :---: | :---: | :---: | :---: | :---: | :---: | :--- | :--- |\n")
		for _, d := range sorted {
			fmt.Fprintf(&sb, "| `%04X:%04X` | `0x%04X` | `0x%04X` | %d | %d | %d | %s | %s |\n",
				d.VendorID, d.ProductID, d.UsagePage, d.Usage,
				d.InputReportLen, d.OutputReportLen, d.FeatureReportLen,
				escapeMarkdownCell(SanitizeDiagnosticText(d.Manufacturer)),
				escapeMarkdownCell(SanitizeDiagnosticText(d.Product)),
			)
		}
		sb.WriteString("\n")
	}

	if len(failed) > 0 {
		if isPT {
			sb.WriteString("#### Falhas de abertura HID (sanitizadas)\n\n```text\n")
		} else {
			sb.WriteString("#### HID Open Failures (sanitized)\n\n```text\n")
		}
		for _, p := range failed {
			sb.WriteString(SanitizeHIDPath(p))
			sb.WriteByte('\n')
		}
		sb.WriteString("```\n\n")
	}
	sb.WriteString("</details>\n\n")

	// Bluetooth PnP / BLE GATT
	if isPT {
		fmt.Fprintf(&sb, "### Bluetooth PnP / BLE GATT (%d)\n\n", len(btLines))
	} else {
		fmt.Fprintf(&sb, "### Bluetooth PnP / BLE GATT (%d)\n\n", len(btLines))
	}
	if len(btLines) == 0 {
		if isPT {
			sb.WriteString("_Nenhum dispositivo Bluetooth PnP/BLE encontrado._\n")
		} else {
			sb.WriteString("_No Bluetooth PnP/BLE devices found._\n")
		}
	} else {
		sb.WriteString("```text\n")
		for _, line := range btLines {
			sb.WriteString(SanitizeDiagnosticText(line))
			sb.WriteByte('\n')
		}
		sb.WriteString("```\n")
	}

	return sb.String()
}

// BuildGitHubIssueMarkdown collects live device, HID, and Bluetooth diagnostics and renders
// a sanitized Markdown report ready to paste into a GitHub "Device Support" issue.
func (m *Manager) BuildGitHubIssueMarkdown(version, lang string) string {
	devs, _ := m.Snapshot()
	endpoints, failed, _ := hid.EnumerateWithDiagnostics()
	btLines := DiagnoseBluetooth()
	return FormatGitHubIssueMarkdown(version, lang, devs, endpoints, failed, btLines, time.Now())
}
