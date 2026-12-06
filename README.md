<p align="center">
  <img src="assets/vylt-wordmark.svg" alt="Vylt" width="280" />
</p>

<p align="center">
  <strong>Minimalist wireless peripheral battery monitor for the Windows 11 taskbar.</strong><br/>
  Pure Go · Single ~2.6 MB executable · Zero external dependencies · Auto Light/Dark &amp; EN/PT-BR
</p>

---

## Features

- **Distraction-free Windows 11 UI:** ultra-minimalist flyout and seamless taskbar strip that automatically match Windows Light/Dark themes (`AppsUseLightTheme` / `SystemUsesLightTheme`).
- **Live Taskbar Bar (2 density modes):**
  - **All active devices:** shows each active peripheral's icon and percentage directly on the taskbar.
  - **Ultra-compact mode:** shows only the Vylt mark + lowest battery percentage (`middle-click` on the bar to toggle).
  - Drag horizontally anywhere along the taskbar; auto-hides in fullscreen apps/games and respects Windows auto-hide taskbar & multi-monitor setups.
- **In-app native Settings & per-device controls:**
  - Drag device rows up/down inside the panel to customize order (synced with the taskbar bar).
  - Right-click any device to **Show on Taskbar**, **Rename**, or **Hide**.
  - Full in-panel **Settings** screen (no manual JSON editing required).
- **Smart telemetry & persistence:**
  - Persists last known percentages across reboots (`%AppData%\Vylt\state.json`).
  - Estimates remaining battery runtime (`~14h`) and tracks time since last recharge (`charged 3d ago` / `carga há 3d`).
  - Smart idle-aware polling (`GetLastInputInfo`) and auto-hide for offline peripherals after `N` minutes.
  - Native Windows notifications for **Low Battery** (`<20%`) and **Full Charge (`100%`)**.
- **Automatic language detection:** follows Windows UI language (**English** / **Português BR**) with live switching in Settings.
- **Built-in installer:** `Vylt.exe --install` installs to `%LocalAppData%\Vylt\`, adds a Start Menu shortcut, registers in Windows Installed Apps, and configures startup.

## Supported Devices

| Category | Protocols / Brands |
| :--- | :--- |
| **2.4 GHz Mice** | Compx / ATK / VXE / MCHOSE / Zaopin / Attack Shark (`UP=0xFF02` 17B), Logitech (`HID++ 2.0` Unifying / Lightspeed / Bolt), Razer Wireless |
| **2.4 GHz Headsets** | MCHOSE (`V9 PRO`, `S9 PRO`, `G9 PRO`, `X9` BLK), HyperX Wireless, SteelSeries, Corsair |
| **Keyboards** | SONiX / Aula / Ajazz 2.4 GHz & Bluetooth keyboards |
| **Controllers** | Sony DualSense / DualSense Edge / DualShock 4 (USB & BT), 8BitDo 2.4G, XInput Wireless |
| **Bluetooth & System** | Native Windows Bluetooth PnP (`DEVPKEY_Bluetooth_Battery`), BLE GATT Battery Service (`0x180F`/`0x2A19`), Laptop ACPI battery |

## Installation

Download `Vylt.exe` from [Releases](../../releases) and run:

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

### CLI Diagnostics

```powershell
go run . --scan   # print live battery readings in terminal
go run . --diag   # enumerate all USB HID endpoints (VID/PID/UsagePage)
```

## Releases (GitHub Actions)

Pushing a version tag (e.g., `git tag v1.0.0 && git push origin v1.0.0`) automatically tests, builds `Vylt.exe` + `Vylt.exe.sha256`, and publishes a GitHub Release.

## License

[MIT](LICENSE)
