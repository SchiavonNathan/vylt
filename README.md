<p align="center">
  <img src="assets/vylt-wordmark.svg" alt="Vylt" width="280" />
</p>

<p align="center">
  <strong>Minimalist wireless peripheral battery monitor for the Windows 11 taskbar.</strong><br/>
  Pure Go · Single executable · Zero external dependencies · Auto Light/Dark &amp; EN/PT-BR
</p>

---

## Features

- **Distraction-free Windows 11 UI:** refined Fluent cards, crisp vector device icons, transparent layered taskbar widget (`WS_EX_LAYERED` + `UpdateLayeredWindow`) over real Windows 11 Mica/Acrylic, and automatic Light/Dark theme sync (`AppsUseLightTheme` / `SystemUsesLightTheme`).
- **Live Taskbar Bar (2 density modes):**
  - **All active devices:** shows each active peripheral's icon, percentage, charging bolt, and green full-charge checkmark (`✓`) directly on the taskbar.
  - **Ultra-compact mode:** shows only the Vylt mark + lowest battery percentage (`middle-click` on the bar to toggle).
  - Drag horizontally anywhere along the taskbar; auto-hides in fullscreen apps/games and respects Windows auto-hide taskbar & multi-monitor setups.
- **In-app native Settings & per-device controls:**
  - Drag device rows up/down inside the panel to customize order (synced with the taskbar bar).
  - Right-click any device to **Show on Taskbar**, **Mute alerts**, **Rename**, or **Hide**.
  - Full in-panel **Settings** screen with background GitHub Release update checks (`Vylt.exe.sha256` verification).
- **Smart telemetry, reliability & persistence:**
  - Persists last known percentages across reboots (`%AppData%\Vylt\state.json`) and exports atomic `%LocalAppData%\Vylt\status.json` for external bars (YASB, Rainmeter, scripts).
  - Tracks time since last recharge (`Charged 3d ago` / `Carga há 3d`) and TWS sub-batteries (`L / R / Case`).
  - Staggered burst re-polling after startup, Windows sleep/resume (`WM_POWERBROADCAST`), and hardware arrival (`WM_DEVICECHANGE`), plus a passive read-only HID event listener for instant wake detection.
  - Tiered Windows notifications for **Low Battery**, **Critical (`10%`)**, **Emergency (`5%`)** (with hysteresis & per-device mute), and **Full Charge (`100%`)**.
  - Idle working-set trimming (`SetProcessWorkingSetSize`) to keep background RAM usage minimal.
- **Automatic language detection:** follows Windows UI language (**English** / **Português BR**) with live switching in Settings.
- **Built-in installer:** `Vylt.exe --install` installs to `%LocalAppData%\Vylt\`, adds a Start Menu shortcut, registers in Windows Installed Apps, and configures startup.

## Supported Devices

| Category | Protocols / Brands |
| :--- | :--- |
| **2.4 GHz Mice** | Compx / ATK / VXE / MCHOSE / Zaopin / Attack Shark / Kysona (`UP=0xFF02` 17B), Logitech (`HID++ 2.0` Unifying / Lightspeed / Bolt), Razer Wireless, Glorious, ASUS ROG, Rapoo, Nordic 65B (Pulsar / Lamzu / Endgame Gear) |
| **2.4 GHz Headsets** | MCHOSE (`V9 PRO`, `S9 PRO`, `G9 PRO`, `X9` BLK), HyperX Wireless, SteelSeries, Corsair, JBL Quantum, Astro, Sony INZONE |
| **Keyboards** | Keychron (VIA Raw HID), SONiX / Aula / Ajazz 2.4 GHz & Bluetooth keyboards |
| **Controllers** | Sony DualSense / DualSense Edge / DualShock 4 (USB & BT), Nintendo Switch Pro, 8BitDo 2.4G, XInput Wireless |
| **Universal & Bluetooth** | Standard USB HID Battery Strength (`UP=0x06`/`U=0x20`, `0x84`/`0x85`), Native Windows Bluetooth PnP (`DEVPKEY_Bluetooth_Battery` keyed by `ContainerId`), BLE GATT Battery Service (`0x180F`/`0x2A19`), Google Fast Pair (`0xFE2C`) & Apple Continuity (`0x004C`) TWS decoders, Laptop ACPI battery |

## Installation

### Windows Installer (Recommended — No Admin Required)

Download `Vylt-Setup.msi` from [Releases](../../releases) and double-click to install (per-user installation to `%LocalAppData%\Vylt`, Start Menu shortcut, auto-start with Windows, clean upgrades & uninstall).

For silent installation:

```powershell
msiexec /i Vylt-Setup.msi /qn
```

### Portable / Self-Installing Executable

Download `Vylt.exe` from [Releases](../../releases) and run directly, or install via CLI:

```powershell
.\Vylt.exe --install
```

To uninstall cleanly (or remove from **Windows Settings → Apps → Installed apps → Vylt**):

```powershell
.\Vylt.exe --uninstall
```

## Build from Source

Requires Go 1.22+ on Windows (optional `windres` from MinGW/TDM-GCC to embed `assets/vylt.ico` and version info):

```powershell
.\build.ps1
```

To build the Windows MSI installer (`Vylt-Setup.msi`, automatically bootstraps portable WiX v6 using the .NET runtime if `wix` is not on `PATH`):

```powershell
.\installer\build-msi.ps1 -Version 1.1.0
```

### CLI Diagnostics & Integration

```powershell
go run . --scan   # print live battery readings in terminal
go run . --json   # print machine-readable JSON snapshot
go run . --text   # print single-line taskbar summary (for YASB / external bars)
go run . --diag   # list USB HID endpoints, open failures, and Bluetooth PnP/BLE devices
go run . --demo   # launch UI (or --json/--text) with sample peripherals
go run . --quit   # cleanly close a running Vylt instance
```

## Releases (GitHub Actions)

Pushing a version tag (e.g., `git tag v1.0.0 && git push origin v1.0.0`) automatically tests, builds `Vylt.exe` + `Vylt.exe.sha256`, and publishes a GitHub Release.

## License

[MIT](LICENSE)
