<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="assets/vylt-wordmark-light.svg" />
    <source media="(prefers-color-scheme: dark)" srcset="assets/vylt-wordmark.svg" />
    <img src="assets/vylt-wordmark.svg" alt="Vylt" width="280" />
  </picture>
</p>

<p align="center">
  <strong>Minimalist wireless peripheral battery monitor, multimedia/audio controller, live hardware monitor &amp; Pomodoro Study Hub for the Windows 11 taskbar.</strong><br/>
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
  <img src="assets/screenshots/flyout-dark.png" alt="Vylt Battery Flyout (Dark)" width="260" />
  &nbsp;
  <img src="assets/screenshots/flyout-light.png" alt="Vylt Battery Flyout (Light)" width="260" />
  &nbsp;
  <img src="assets/screenshots/hw-flyout.png" alt="Vylt Hardware Monitor Flyout" width="260" />
</p>

<p align="center">
  <img src="assets/screenshots/media-flyout.png" alt="Vylt Media Flyout, Mic & Audio Mixer" width="280" />
  &nbsp;
  <img src="assets/screenshots/settings.png" alt="Vylt Native Settings" width="280" />
</p>

---

## Features

- **Distraction-free Windows 11 UI & Reactive Bento-Bot:**
  - Nordic Bento 2×2 device grid with **35 official monochrome brand emblems** (plus per-device custom icon and brand overrides), crisp vector icons, transparent layered taskbar widgets (`WS_EX_LAYERED` + `UpdateLayeredWindow`), and **Auto / Dark / Light** appearance modes synced with Windows (`AppsUseLightTheme` / `SystemUsesLightTheme`).
  - **Reactive Bento-Bot** mascot with 9 animated moods (breathing/blinking default, charging bolt wave, low-battery sleepy amber, empty-state radar search, neon media equalizer, focus/study indigo visor, playful hover hop/wink, curious peek toward hovered peripherals, and plug-in celebration).
- **Live Taskbar Battery Bar (2 density modes):**
  - **All active devices:** shows each active peripheral's icon, percentage, charging bolt, and green full-charge checkmark (`✓`) directly on the taskbar, with optional **Vylt logo toggle** and **mini brand logo badge** on peripheral icons, per-device hover tooltips, and direct click to open Device Details.
  - **Ultra-compact mode:** shows only the Vylt mark + lowest battery percentage (`middle-click` on the bar to toggle).
- **Independent Taskbar Multimedia Widget, Mic Control & Audio Mixer:**
  - Detached **Now Playing** taskbar island powered by Windows GSMTC with album art, **Vinyl Spin Mode** (spinning vinyl record cover, progress ring & animated tonearm), **active wireless headset battery pill**, **muted-microphone red indicator badge**, compact idle pill, focus player on click, smooth seekbar, scroll-wheel volume, auto-hide when idle, and hover tooltip.
  - Dedicated **Media Flyout** with session switcher, interactive seekbar, system master volume slider, **Audio Output switcher**, **Microphone / Input switcher with live gain slider & 1-click mute**, and **Per-App Windows Core Audio Volume Mixer**.
- **Real-Time Taskbar Hardware Monitor & Telemetry Flyout:**
  - Third independent Windows 11 taskbar island displaying live **CPU, RAM, GPU, VRAM & SSD/NVMe temperatures** with per-metric toggles (`CPU`, `RAM`, `GPU`, `VRAM`, `SSD`, `°C`), **Compact mode** (`CPU / RAM / GPU`), configurable refresh rate (`1–10s`), thermal alert colors (CPU/GPU: `80°C` warm / `90°C` hot; SSD: `65°C` warm / `75°C` hot), and rich hover tooltips.
  - Dedicated **Hardware Flyout** featuring 60-sample live sparkline graphs, CPU clock/threads, RAM used/total GB, GPU power (`W`), clock (`MHz`), fan (`RPM`), VRAM used/total GB, and per-drive NVMe/SATA storage temperatures.
  - **Zero-admin sensors out of the box:** universal DXGI/D3DKMT + Windows PDH GPU Engine + NVIDIA NVML + AMD ADL for GPU/VRAM, `IOCTL_STORAGE_QUERY_PROPERTY` for NVMe/SATA SSD temps, and a **3-tier CPU temperature reader** (HWiNFO64 shared memory → optional signed **PawnIO** kernel driver with 1-click Authenticode-verified installer in standalone Settings → Windows ACPI PDH).
- **Pomodoro & Study Hub (4th Taskbar Island):**
  - Fourth independent Windows 11 taskbar island displaying your live **Pomodoro countdown**, current phase (`Focus` / `Short Break` / `Long Break`), and active study task without switching windows — 100% clean and distraction-free for non-developers.
  - Dedicated **Study Flyout** with Bento-Bot in **Focus mood**, circular progress ring, quick presets (`25/5 Classic`, `50/10 Deep`, `15/3 Sprint`) plus **custom Focus/Break duration steppers**, `+5m` extend / skip / reset controls, **inline custom study tasks** (scrollable checklist with add, inline rename, active selection, and completion), daily focus goal, 7-day history bars, and daily streak tracking.
  - **100% Offline Procedural Ambient Soundscapes (`Off` / `Brown Noise` / `Pink Noise` / `Rain`):** synthesized in real time in pure Go via Windows `winmm.dll` — **0 KB of bundled audio files** inside `Vylt.exe`, zero external dependencies, and instant playback during focus blocks.
  - **Focus ↔ Media & Audio Mixer Integration:** optionally **auto-play/pause music** when focus sessions start or pause, and enable **Focus Ducking** to automatically lower the volume of distracting apps in the Windows Core Audio mixer during focus blocks.
  - **Study Mode (DND):** defers distracting battery and CI toasts during focus blocks and optionally auto-mutes your microphone while studying. 100% local persistence in `%AppData%\Vylt\study.json` (zero cloud, zero account).
- **Developer Mode (Opt-in, Off by Default) & 5th Dedicated GitHub Taskbar Island:**
  - **Disabled by default:** non-programmers see only the clean Pomodoro & Study Hub with zero developer clutter and zero external GitHub requests.
  - **5th Dedicated GitHub Taskbar Island (`GitHubWidget` + `GitHubFlyout`):** enabling **Developer Mode** unlocks a dedicated GitHub island on the Windows 11 taskbar showing live **GitHub Actions CI status**, today's commits, and open PRs — with **middle-click instant Refresh** and native Windows 11 **Toast alerts when GitHub Actions CI finishes** (automatically respecting Study Mode DND).
  - **GitHub ↔ Pomodoro Integration:** **1-click import of open PRs & Issues** directly into your Pomodoro task checklist, a **Dev context strip** in the Study Hub, a **combined commits summary** at the end of each completed focus block, and a **unified 28-day heatmap (`Commits | Focus | All`)** switching between emerald commits, indigo focus minutes, and combined productivity with exact date tooltips.
  - Works with a public `@username` or an optional Personal Access Token (including `gh` CLI / `gh auth token`) stored locally encrypted with **Windows DPAPI (`CryptProtectData`)**.
- **Global Hotkeys, Quick Taskbar Profiles & Click-Through Floating OSD:**
  - System-wide configurable Windows shortcuts (`RegisterHotKey` — supports modifier combos plus modifier-free `F13–F24`, `Pause`, `ScrollLock`, `PrintScreen`, and media keys with conflict detection):
    - **Toggle Microphone Mute**
    - **Cycle Audio Output Device** (headset / speakers / monitor)
    - **Cycle Audio Input / Microphone**
    - **Open / Close Media Panel**
    - **Start / Pause Pomodoro Timer**
    - **Open / Close Study Hub**
    - **Cycle Taskbar Profile** (`Full` / `Study` / `Dev` / `Game`)
  - **Quick Taskbar Profiles (`Full`, `Study`, `Dev`, `Game`):** switch which taskbar islands are visible in one click or via global hotkey to match your current workflow (with the **Dev** profile highlighting the 5th GitHub island alongside Pomodoro & Hardware when Developer Mode is active).
  - Sleek **click-through, non-activating floating OSD pill** confirms mic mute, audio device switches, Pomodoro state changes, and taskbar profile switches without ever stealing focus from fullscreen apps or games.
- **Smart Taskbar Alignment (UIA), Multi-Monitor & Layout Persistence:**
  - Pure-Go Win32 **UI Automation (`IUIAutomation`)** detects real Windows 11 taskbar buttons (Widgets, Start, Search, pinned & running apps) so all active widgets (Battery, Media, Hardware, Study, and optional GitHub) automatically sit in clean open space without overlapping icons.
  - Drag any widget horizontally along primary or secondary taskbars with DPI- and resolution-resilient **per-monitor anchors**, quick position presets (`Auto` / `Left` / `Right`), **Lock position** toggle to prevent accidental drags, multi-monitor target (`Primary` / `All` / specific monitor), fullscreen auto-hide, and Explorer restart survival.
- **In-app Native Settings (General / Visual / Alerts / System), Usability & Diagnostics:**
  - **First-run Quick Tips** card introducing gestures (dragging widgets, middle-click compact toggle, reordering cards, and Windows tray `^` overflow), dismissible in one click.
  - **Actionable Empty State** with troubleshooting checklist, direct shortcut to hidden devices, manual refresh, 1-click plain **Diagnostics** (`vylt-diagnostics.txt`), and **sanitized GitHub Issue Markdown export** (`--diag-md` / Settings button).
  - **Full keyboard navigation** (`Tab`/`Shift+Tab`, arrows, `Enter`/`Space`, `F5`, `Esc`) across Home, Device Details, Settings, and Hidden Devices.
  - **Safe 2-step Quit** confirmation on the Home footer (while Device Details keeps a Back-only footer to prevent accidental exits).
  - **Dual-mode linking with compatibility guard & Undo:** merge 2.4 GHz + Bluetooth readings of the same peripheral safely (blocks mismatched device types and laptop battery) with an inline **Undo** banner on link/hide actions.
  - **Clear system feedback:** detects when Windows Task Manager or Group Policy blocks **Start with Windows** (with direct link to Startup Apps) and surfaces specific error causes on standalone update checks/downloads (connection, GitHub API rate limit, SHA-256 verification, or write permissions) with 1-click **Retry**.
- **Smart Battery Telemetry, Reliability & Persistence:**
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
| **2.4 GHz Mice** | Compx / ATK / VXE / MCHOSE / Zaopin / Attack Shark / Kysona (`UP=0xFF02` 17B), **Delux** (`M400` / **Machenike M7 Pro** via Shinetek `1A2C:8FFF`/`9046`/`9016`, `M500`, `M600`, `M700`, `M800` / `M800 Pro`, `M900 Pro`, M-series & Xenta `1D57` / `248A` / `3554` siblings including Attack Shark `X3/X6/X8/X11/V3/V6/R1`, Ajazz `AJ139/AJ159/AJ179/AJ199`, Redragon `King Pro / M916`, Inphic `IN10`, Ninjutso Sora), Logitech (`HID++ 2.0` Unifying / Lightspeed / Bolt with `0x0005` Device Name), Razer Wireless (`txID 0x1F/0x3F` incl. Viper V3 Pro / DeathAdder V3 Pro / HyperPolling 8K), SteelSeries (`Aerox 3/5/9`, `Prime`, `Rival 3/650`), Corsair Slipstream / Bragi (`Harpoon`, `Dark Core`, `Katar`, `Ironclaw`, `Sabre`, `M75`), HyperX (`Pulsefire Haste`, `Haste 2`, `Dart`), Glorious, ASUS ROG, Rapoo, ROCCAT (`Kone Pro Air`, `Burst Pro Air`, `Kone XP Air`, `Kain 200`), Cooler Master (`MM712`, `MM731`, `MM831`), Zowie (`EC2-CW`, `U2`, `DW` series), Nordic 65B (Pulsar / Lamzu / Endgame Gear / Darmoshark / Redragon / Delux) |
| **2.4 GHz Headsets** | MCHOSE (`V9 PRO`, `S9 PRO`, `G9 PRO`, `X9` BLK), Logitech G (`G PRO X / PRO X 2`, `G733`, `G535`, `G435`, `G533`, `G933 / G935` via HID++ `0x1F20`), HyperX Wireless (`Cloud Flight`, `Cloud Flight S`, `Cloud II`, `Cloud Alpha`, `Cloud III / III S`, `Cloud Core`, `Cloud Stinger Core / 2 / 3`), SteelSeries (`Arctis 1`, `Arctis 7 / 7+`, `Arctis 9`, `Arctis Pro`, `Arctis Nova 5 / 7 / Pro`), Corsair (`HS80 / HS80 Max`, `Virtuoso`, `HS55 / HS65`, `Void v2` via Bragi + legacy `Void / HS70`), Razer (`BlackShark V2 Pro`, `Barracuda / X / Pro`, `Kraken V3 Pro`, `Nari`), Sony INZONE & PlayStation (`Pulse 3D`, `Pulse Elite`), ASUS ROG (`Delta S`, `Strix Go 2.4`, `Pelta`), ROCCAT / Turtle Beach (`Elo 7.1 Air`, `Syn Pro Air`, `Stealth 600 / 700`), JBL Quantum, Astro |
| **Keyboards** | Keychron (VIA Raw HID), SONiX / Aula / Ajazz 2.4 GHz & Bluetooth keyboards |
| **Controllers** | Sony DualSense / DualSense Edge / DualShock 4 (USB & BT), Nintendo Switch Pro, 8BitDo 2.4G, XInput Wireless |
| **Universal & Bluetooth** | Standard USB HID Battery Strength (`UP=0x06`/`U=0x20`, `0x84`/`0x85`), Native Windows Bluetooth PnP (`DEVPKEY_Bluetooth_Battery` keyed by `ContainerId`), BLE GATT Battery Service (`0x180F`/`0x2A19`), Google Fast Pair (`0xFE2C`) & Apple Continuity (`0x004C`) TWS decoders, Laptop ACPI battery |

## Installation

### Microsoft Store (MSIX)

Install Vylt from the **Microsoft Store** for automatic background updates managed by Windows, native `StartupTask` integration, and zero external network requests.

> **Upgrading from Standalone/MSI:** uninstall the standalone copy first (`Windows Settings → Apps → Vylt`) so the legacy startup entry doesn't run alongside the Store version.

### Windows Installer (Standalone — No Admin Required)

Download `Vylt-Setup.msi` from [Releases](https://github.com/SchiavonNathan/vylt/releases) and double-click to install (per-user installation to `%LocalAppData%\Vylt`, Start Menu shortcut, auto-start with Windows, clean upgrades & uninstall, plus in-app GitHub Release updates verified with SHA-256).

For silent installation:

```powershell
msiexec /i Vylt-Setup.msi /qn
```

### Portable / Self-Installing Executable

Download `Vylt.exe` from [Releases](https://github.com/SchiavonNathan/vylt/releases) and run directly, or install via CLI:

```powershell
.\Vylt.exe --install
# Silent install / uninstall without dialogs:
.\Vylt.exe --install --quiet
```

To uninstall cleanly (or remove from **Windows Settings → Apps → Installed apps → Vylt**):

```powershell
.\Vylt.exe --uninstall
```

## Build from Source

Requires Go 1.25+ on Windows (optional `windres` from MinGW/TDM-GCC to embed `assets/vylt.ico` and version info):

```powershell
.\build.ps1
```

To build the Windows MSI installer (`Vylt-Setup.msi`, automatically bootstraps portable WiX v6 using the .NET runtime if `wix` is not on `PATH`):

```powershell
.\installer\build-msi.ps1 -Version 1.9.0
```

To build the Microsoft Store MSIX bundle (`x64` + `arm64`, compiled with `-tags store` to disable external self-updates and PawnIO downloads, and use `Windows.ApplicationModel.StartupTask`):

```powershell
.\packaging\msix\build-msix.ps1 -Version 1.9.0 -Arch both
```

### CLI Diagnostics & Integration

```powershell
go run . --scan                  # print live wireless peripheral battery readings in terminal
go run . --hw                    # print live hardware telemetry (CPU, RAM, GPU, VRAM, SSD)
go run . --hw --json             # print machine-readable hardware telemetry JSON snapshot
go run . --study                 # print Pomodoro & Study Hub status, active task, daily goal & streak
go run . --study --json          # print machine-readable Pomodoro & Study Hub JSON snapshot
go run . -github                 # print opt-in GitHub commits today, open PRs & 28-day activity
go run . -github -json           # print machine-readable GitHub activity JSON snapshot
go run . -github-user <user>     # configure public GitHub @username for Study Hub integration
go run . -github-token <pat>     # store optional GitHub PAT encrypted locally via Windows DPAPI
go run . --json                  # print machine-readable peripheral battery JSON snapshot
go run . --text                  # print single-line battery summary (for YASB / external bars)
go run . --diag                  # list USB HID endpoints, open failures, and Bluetooth PnP/BLE devices
go run . --diag-md               # print sanitized Markdown diagnostics report (ready for GitHub Issues)
go run . --demo                  # launch UI (or --hw/--study/--json/--text) with sample data
go run . --quit                  # cleanly close a running Vylt instance
```

## Releases (GitHub Actions)

Pushing a version tag (e.g., `git tag v1.9.0 && git push origin v1.9.0`) automatically tests, builds `Vylt.exe`, `Vylt-Setup.msi`, and SHA-256 checksums, and publishes a GitHub Release.

## Privacy

- **Privacy Policy:** [PRIVACY.md](PRIVACY.md) — zero personal data collection, zero analytics, zero external telemetry.

## License

<p align="center">
  <a href="LICENSE">
    <img src="assets/gplv3.png" alt="GNU GPL v3 License" title="GNU GPL v3 License" />
  </a>
  <br/>
  <strong><a href="https://www.gnu.org/licenses/gpl-3.0.en.html">GNU General Public License v3.0 (GPL-3.0)</a></strong><br/>
  Free and open-source software — see <a href="LICENSE">LICENSE</a> for details.
</p>

> **Trademarks:** All brand names and logos belong to their respective owners and are used solely to visually identify connected hardware peripherals.
