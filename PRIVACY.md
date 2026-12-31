# Privacy Policy — Vylt

**Last updated:** December 2026

## English

Vylt is a local Windows 11 desktop utility that monitors wireless peripheral battery levels, system hardware telemetry (CPU, RAM, GPU, VRAM, SSD), local media/audio controls, and Pomodoro study sessions directly on your PC.

### Data Collection
- **Vylt does not collect, store, sell, or transmit any personal data, telemetry, analytics, or crash reports to any server.**
- All battery readings, hardware metrics, user preferences, and device state are processed and stored exclusively on your local machine (`%AppData%\Vylt` / MSIX local app container).
- **Pomodoro & Study Hub (`study.json`):** All Pomodoro sessions, study task lists, daily goals, streaks, and 7-day focus statistics are stored **100% locally** in `%AppData%\Vylt\study.json` (or the MSIX local app container) with zero cloud sync, zero accounts, and zero telemetry.

### Hardware & System Permissions
- **USB HID & Bluetooth (`bluetooth` / `runFullTrust`):** Used solely to read battery percentages and charging status from your locally connected wireless peripherals (mice, headsets, keyboards, controllers, and earbuds). No device identifiers or Bluetooth addresses ever leave your PC.
- **Hardware Telemetry Sensors (CPU, RAM, GPU, VRAM, SSD):** Read locally via Windows APIs (DXGI/D3DKMT, PDH, `IOCTL_STORAGE_QUERY_PROPERTY`, vendor NVML/ADL DLLs, HWiNFO64 shared memory, or optional user-installed signed PawnIO modules). Zero hardware specs or telemetry leave your PC.
- **Media Session, Audio Outputs & Microphone Controls:** Used solely to display the currently playing track, adjust local Windows volume/per-app mixer/mic gain, toggle microphone mute, and switch default audio output or input devices. **Vylt never records, listens to, or captures audio from your microphone.**
- **Global Hotkeys (`RegisterHotKey`):** Registers only the specific keyboard shortcuts you explicitly configure in Settings (mic mute, cycle output/input, open media panel, start/pause Pomodoro, open Study Hub). **Vylt never logs keystrokes or monitors keyboard input.**
- **UI Automation (`IUIAutomation`):** Used read-only on the Windows taskbar to measure icon bounds so Vylt widgets avoid overlapping your taskbar buttons.
- **Startup Task:** Optional, user-controlled setting allowing Vylt to start automatically when you sign in to Windows.

### Network Access
- The **Microsoft Store (MSIX)** version of Vylt makes **zero background network requests** by default; updates are managed exclusively by the Microsoft Store and external driver downloads are disabled.
- The standalone (portable / MSI) edition optionally queries GitHub's public Releases API only when checking for Vylt updates (verified with SHA-256) or when you explicitly click to install the optional signed **PawnIO** CPU temperature driver (verified over HTTPS against official GitHub release hosts and Windows Authenticode `WinVerifyTrust`), without sending any personal or device identifiers.

### Optional Developer Mode & GitHub Integration (Opt-in)
- **Developer Mode** (the 5th dedicated GitHub taskbar island, GitHub Actions CI alerts, PR/Issue Pomodoro import, and unified 28-day heatmap) is **disabled by default**. Until you explicitly enable Developer Mode and configure a GitHub `@username` (`-github-user` or Settings), Vylt makes **zero external calls** to GitHub.
- When enabled, Vylt makes **direct HTTPS requests exclusively to `api.github.com`** — no proxy, backend, or third-party server ever sits between your PC and GitHub.
- If you choose to supply an optional Personal Access Token (PAT, e.g., from `gh auth token`) for private contribution counts or higher rate limits, Vylt encrypts it locally at rest using **Windows DPAPI (`CryptProtectData`)**, bound to your local Windows user profile. The token is never logged, exported in diagnostics, or sent anywhere except `api.github.com`.

### Contact
For privacy questions or support, open an issue at:  
https://github.com/SchiavonNathan/vylt/issues

---

## Português (BR)

O **Vylt** é um utilitário local para Windows 11 que monitora o nível de bateria de periféricos sem fio, telemetria de hardware (CPU, RAM, GPU, VRAM, SSD), controles locais de mídia e áudio e sessões de estudo Pomodoro diretamente no seu computador.

### Coleta de Dados
- **O Vylt não coleta, armazena, vende ou envia nenhum dado pessoal, telemetria ou análise para servidores externos.**
- Todas as leituras de bateria, métricas de hardware, preferências e histórico de descarga ficam armazenados exclusivamente no seu computador (`%AppData%\Vylt` ou container local MSIX).
- **Pomodoro & Hub de Estudos (`study.json`):** Todas as sessões Pomodoro, tarefas de estudo, metas diárias, ofensivas (streaks) e estatísticas de foco ficam armazenadas **100% localmente** em `%AppData%\Vylt\study.json` (ou no container local MSIX), sem nuvem, sem conta e sem telemetria.

### Permissões de Hardware e Sistema
- **USB HID e Bluetooth (`bluetooth` / `runFullTrust`):** utilizados exclusivamente para ler o percentual de bateria e o estado de carregamento dos seus periféricos sem fio conectados localmente. Nenhum identificador de hardware sai do seu PC.
- **Sensores de Hardware (CPU, RAM, GPU, VRAM, SSD):** lidos localmente via APIs do Windows (DXGI/D3DKMT, PDH, `IOCTL_STORAGE_QUERY_PROPERTY`, DLLs NVML/ADL, memória compartilhada do HWiNFO64 ou driver opcional PawnIO assinado instalado pelo usuário). Nenhum dado de hardware sai do seu computador.
- **Mídia, Saídas de Áudio e Microfone:** utilizados apenas para exibir a música em reprodução, ajustar volume/mixer por aplicativo/ganho do microfone, mutar/desmutar o microfone e alternar saídas ou entradas padrão do Windows. **O Vylt nunca grava, escuta nem captura áudio do seu microfone.**
- **Atalhos Globais (`RegisterHotKey`):** registra apenas as combinações exatas que você configurar em Configurações (mutar microfone, alternar saída/entrada, abrir mídia, iniciar/pausar Pomodoro, abrir Hub de Estudos). **O Vylt nunca registra teclas digitadas (sem keylogging).**
- **UI Automation (`IUIAutomation`):** usado apenas em modo leitura na barra de tarefas do Windows para posicionar os widgets sem sobrepor seus ícones.
- **Inicialização com o Windows (`StartupTask`):** opcional e controlado pelo usuário.

### Acesso à Rede
- A versão da **Microsoft Store (MSIX)** do Vylt **não faz nenhuma requisição de rede em segundo plano** por padrão; as atualizações são gerenciadas exclusivamente pela Microsoft Store e downloads externos ficam desativados.
- A versão avulsa (portátil / MSI) consulta opcionalmente a API pública de Releases do GitHub apenas para verificar atualizações do Vylt (verificadas com SHA-256) ou quando você solicita explicitamente a instalação opcional do driver assinado **PawnIO** para temperatura da CPU (verificado via HTTPS nos domínios oficiais do GitHub e assinatura Authenticode `WinVerifyTrust`), sem enviar dados pessoais ou identificadores do dispositivo.

### Modo Desenvolvedor e Integração Opcional com GitHub (Opt-in)
- O **Modo Desenvolvedor / GitHub** (5ª ilha dedicada do GitHub na barra de tarefas, alertas de CI do GitHub Actions, importação de PRs/Issues no Pomodoro e heatmap unificado de 28 dias) vem **desligado por padrão**. Enquanto não for ativado explicitamente pelo usuário (com um `@username` via `-github-user` ou nas Configurações), o Vylt faz **zero chamadas externas** ao GitHub.
- Quando ativado pelo usuário, o Vylt faz **requisições HTTPS diretas exclusivamente para `api.github.com`** — sem nenhum servidor intermediário, proxy ou telemetria.
- Caso você opte por informar um Personal Access Token (PAT, por exemplo via `gh auth token`), ele é armazenado localmente criptografado com **Windows DPAPI (`CryptProtectData`)**, vinculado à sua conta local do Windows. O token nunca é gravado em texto puro, nunca aparece em diagnósticos e nunca é enviado para nenhum destino além de `api.github.com`.

### Contato
Dúvidas sobre privacidade ou suporte:  
https://github.com/SchiavonNathan/vylt/issues
