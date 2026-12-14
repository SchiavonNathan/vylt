<p align="center">
  <img src="assets/vylt-wordmark.svg" alt="Vylt" width="280" />
</p>

<p align="center">
  <strong>Minimalist wireless peripheral battery monitor &amp; media widget for the Windows 11 taskbar.</strong><br/>
  Pure Go · Single executable · Zero external dependencies · Auto Light/Dark &amp; EN/PT-BR · 100% Local
</p>

---

## Screenshots

<p align="center">
  <img src="assets/screenshots/taskbar-battery.png" alt="Vylt Taskbar Battery Bar" height="44" />
  &nbsp;&nbsp;&nbsp;
  <img src="assets/screenshots/taskbar-media.png" alt="Vylt Taskbar Multimedia Widget" height="44" />
</p>

<p align="center">
  <img src="assets/screenshots/flyout-dark.png" alt="Vylt Battery Flyout (Dark)" width="280" />
  &nbsp;
  <img src="assets/screenshots/flyout-light.png" alt="Vylt Battery Flyout (Light)" width="280" />
</p>

<p align="center">
  <img src="assets/screenshots/media-flyout.png" alt="Vylt Media Flyout & Audio Mixer" width="280" />
  &nbsp;
  <img src="assets/screenshots/settings.png" alt="Vylt Native Settings" width="280" />
</p>

---

## Features

- **Distraction-free Windows 11 UI:**
  - Nordic Bento 2×2 device grid with 35 official monochrome brand emblems, crisp vector icons, transparent layered taskbar widgets (`WS_EX_LAYERED` + `UpdateLayeredWindow`), and **Auto / Dark / Light** appearance modes synced with Windows (`AppsUseLightTheme` / `SystemUsesLightTheme`).
- **Live Taskbar Battery Bar (2 density modes):**
  - **All active devices:** shows each active peripheral's icon, percentage, charging bolt, and green full-charge checkmark (`✓`) directly on the taskbar, with per-device hover tooltips and direct click to open Device Details.
  - **Ultra-compact mode:** shows only the Vylt mark + lowest battery percentage (`middle-click` on the bar to toggle).
  - **Multi-monitor & Lock Position:** drag horizontally along primary and secondary taskbars (position persisted per monitor), toggle **Lock position** to prevent accidental drags, auto-hide in fullscreen apps/games, and survive Explorer restarts.
- **Independent Taskbar Multimedia Widget & Audio Mixer:**
  - Detached **Now Playing** taskbar island powered by Windows GSMTC (album art, track title, playback controls, scroll-wheel volume, compact mode, auto-hide when idle, and hover tooltip).
  - Dedicated **Media Flyout** with session switcher, interactive seekbar, system volume slider, **default audio output switcher**, and **per-app Windows Core Audio volume mixer**.
- **In-app Native Settings, Usability & Error Prevention:**
  - **First-run Quick Tips** card introducing gestures (dragging widgets, middle-click compact toggle, reordering cards, and Windows tray `^` overflow), dismissible in one click.
  - **Actionable Empty State** with troubleshooting checklist, direct shortcut to hidden devices, manual refresh, and 1-click **Diagnostics** export (`vylt-diagnostics.txt`).
  - **Full keyboard navigation** (`Tab`/`Shift+Tab`, arrows, `Enter`/`Space`, `F5`, `Esc`) across Home, Device Details, Settings, and Hidden Devices.
  - **Safe 2-step Quit** confirmation on the Home footer (while Device Details keeps a Back-only footer to prevent accidental exits).
  - **Dual-mode linking with compatibility guard & Undo:** merge 2.4 GHz + Bluetooth readings of the same peripheral safely (blocks mismatched device types and laptop battery) with an inline **Undo** banner on link/hide actions.
  - **Clear system feedback:** detects when Windows Task Manager or Group Policy blocks **Start with Windows** (with direct link to Startup Apps) and surfaces specific error causes on standalone update checks/downloads (connection, GitHub API rate limit, SHA-256 verification, or write permissions) with 1-click **Retry**.
- **Smart Telemetry, Reliability & Persistence:**
  - Battery level stabilizer (`LevelStabilizer`), persistent last-known percentages & discharge curves across reboots (`%AppData%\Vylt\state.json`), and atomic `%LocalAppData%\Vylt\status.json` export for external bars (YASB, Rainmeter, scripts).
  - Tracks time since last recharge (`Charged 3d ago` / `Carga há 3d`), drain rate / ETA, and TWS sub-batteries (`L / R / Case`).
  - Staggered burst re-polling after startup, Windows sleep/resume (`WM_POWERBROADCAST`), and hardware arrival (`WM_DEVICECHANGE`), plus passive read-only HID & BLE watchers.
  - Tiered native Windows 11 Toast notifications for **Low Battery**, **Critical (`10%`)**, **Emergency (`5%`)** (with **Snooze 1h**, **Mute**, and **Game Mode** fullscreen deferral), and **Full Charge (`100%`)**.
  - Idle working-set trimming (`SetProcessWorkingSetSize`) to keep background RAM usage minimal.
- **Automatic Language Detection:** follows Windows UI language (**English** / **Português BR**) with live switching in Settings.
- **Privacy-first:** 100% local execution with zero telemetry or analytics — see [PRIVACY.md](PRIVACY.md).

## Supported Devices

| Category | Protocols / Brands |
| :--- | :--- |
| **2.4 GHz Mice** | Compx / ATK / VXE / MCHOSE / Zaopin / Attack Shark / Kysona (`UP=0xFF02` 17B), **Delux** (`M400`, `M500`, `M600`, `M700`, `M800` / `M800 Pro`, `M900 Pro`, M-series & Xenta `1D57` / `248A` / `3554` siblings including Attack Shark `X3/X6/X8/X11/V3/V6/R1`, Ajazz `AJ139/AJ159/AJ179/AJ199`, Redragon `King Pro / M916`, Inphic `IN10`, Ninjutso Sora), Logitech (`HID++ 2.0` Unifying / Lightspeed / Bolt with `0x0005` Device Name), Razer Wireless (`txID 0x1F/0x3F` incl. Viper V3 Pro / DeathAdder V3 Pro / HyperPolling 8K), SteelSeries (`Aerox 3/5/9`, `Prime`, `Rival 3/650`), Corsair Slipstream / Bragi (`Harpoon`, `Dark Core`, `Katar`, `Ironclaw`, `Sabre`, `M75`), HyperX (`Pulsefire Haste`, `Haste 2`, `Dart`), Glorious, ASUS ROG, Rapoo, ROCCAT (`Kone Pro Air`, `Burst Pro Air`, `Kone XP Air`, `Kain 200`), Cooler Master (`MM712`, `MM731`, `MM831`), Zowie (`EC2-CW`, `U2`, `DW` series), Nordic 65B (Pulsar / Lamzu / Endgame Gear / Darmoshark / Redragon / Delux) |
| **2.4 GHz Headsets** | MCHOSE (`V9 PRO`, `S9 PRO`, `G9 PRO`, `X9` BLK), Logitech G (`G PRO X / PRO X 2`, `G733`, `G535`, `G435`, `G533`, `G933 / G935` via HID++ `0x1F20`), HyperX Wireless (`Cloud Flight`, `Cloud Flight S`, `Cloud II`, `Cloud Alpha`, `Cloud III / III S`, `Cloud Core`, `Cloud Stinger Core / 2 / 3`), SteelSeries (`Arctis 1`, `Arctis 7 / 7+`, `Arctis 9`, `Arctis Pro`, `Arctis Nova 5 / 7 / Pro`), Corsair (`HS80 / HS80 Max`, `Virtuoso`, `HS55 / HS65`, `Void v2` via Bragi + legacy `Void / HS70`), Razer (`BlackShark V2 Pro`, `Barracuda / X / Pro`, `Kraken V3 Pro`, `Nari`), Sony INZONE & PlayStation (`Pulse 3D`, `Pulse Elite`), ASUS ROG (`Delta S`, `Strix Go 2.4`, `Pelta`), ROCCAT / Turtle Beach (`Elo 7.1 Air`, `Syn Pro Air`, `Stealth 600 / 700`), JBL Quantum, Astro |
| **Keyboards** | Keychron (VIA Raw HID), SONiX / Aula / Ajazz 2.4 GHz & Bluetooth keyboards |
| **Controllers** | Sony DualSense / DualSense Edge / DualShock 4 (USB & BT), Nintendo Switch Pro, 8BitDo 2.4G, XInput Wireless |
| **Universal & Bluetooth** | Standard USB HID Battery Strength (`UP=0x06`/`U=0x20`, `0x84`/`0x85`), Native Windows Bluetooth PnP (`DEVPKEY_Bluetooth_Battery` keyed by `ContainerId`), BLE GATT Battery Service (`0x180F`/`0x2A19`), Google Fast Pair (`0xFE2C`) & Apple Continuity (`0x004C`) TWS decoders, Laptop ACPI battery |

## Installation

### Microsoft Store (MSIX)

Install Vylt from the **Microsoft Store** for automatic background updates managed by Windows, native `StartupTask` integration, and zero external network requests.

> **Upgrading from Standalone/MSI:** uninstall the standalone copy first (`Windows Settings → Apps → Vylt`) so the legacy startup entry doesn't run alongside the Store version.

### Windows Installer (Standalone — No Admin Required)

Download `Vylt-Setup.msi` from [Releases](../../releases) and double-click to install (per-user installation to `%LocalAppData%\Vylt`, Start Menu shortcut, auto-start with Windows, clean upgrades & uninstall, plus in-app GitHub Release updates verified with SHA-256).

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
.\installer\build-msi.ps1 -Version 1.6.0
```

To build the Microsoft Store MSIX bundle (`x64` + `arm64`, compiled with `-tags store` to disable external self-updates and use `Windows.ApplicationModel.StartupTask`):

```powershell
.\packaging\msix\build-msix.ps1 -Version 1.6.0 -Arch both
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

Pushing a version tag (e.g., `git tag v1.6.0 && git push origin v1.6.0`) automatically tests, builds `Vylt.exe`, `Vylt-Setup.msi`, and SHA-256 checksums, and publishes a GitHub Release.

## Privacy & License

- **Privacy Policy:** [PRIVACY.md](PRIVACY.md) — zero personal data collection, zero analytics, zero external telemetry.
- **License:** [PolyForm Noncommercial License 1.0.0](LICENSE) — free for personal and noncommercial use; source code is publicly readable for transparency and security verification. All commercial rights reserved.

> **Trademarks:** All brand names and logos belong to their respective owners and are used solely to visually identify connected hardware peripherals.
