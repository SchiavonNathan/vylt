# Privacy Policy — Vylt

**Last updated:** December 2026

## English

Vylt is a local Windows 11 desktop utility that monitors wireless peripheral battery levels and media playback directly on your PC.

### Data Collection
- **Vylt does not collect, store, sell, or transmit any personal data, telemetry, analytics, or crash reports to any server.**
- All battery readings, user preferences, and device state are processed and stored exclusively on your local machine (`%AppData%\Vylt` / MSIX local app container).

### Hardware & System Permissions
- **USB HID & Bluetooth (`bluetooth` / `runFullTrust`):** Used solely to read battery percentages and charging status from your locally connected wireless peripherals (mice, headsets, keyboards, controllers, and earbuds). No device identifiers or Bluetooth addresses ever leave your PC.
- **Media Session & Audio Controls:** Used solely to display the currently playing track and adjust local Windows volume/audio outputs on your device.
- **Startup Task:** Optional, user-controlled setting allowing Vylt to start automatically when you sign in to Windows.

### Network Access
- The **Microsoft Store (MSIX)** version of Vylt makes **zero network requests**; updates are managed exclusively by the Microsoft Store.
- The standalone (portable / MSI) edition optionally queries GitHub's public Releases API only when checking for updates, without sending any personal or device identifiers.

### Contact
For privacy questions or support, open an issue at:  
https://github.com/SchiavonNathan/vylt/issues

---

## Português (BR)

O **Vylt** é um utilitário local para Windows 11 que monitora o nível de bateria de periféricos sem fio e controles de mídia diretamente no seu computador.

### Coleta de Dados
- **O Vylt não coleta, armazena, vende ou envia nenhum dado pessoal, telemetria ou análise para servidores externos.**
- Todas as leituras de bateria, preferências e histórico de descarga ficam armazenados exclusivamente no seu computador (`%AppData%\Vylt` ou container local MSIX).

### Permissões de Hardware e Sistema
- **USB HID e Bluetooth (`bluetooth` / `runFullTrust`):** utilizados exclusivamente para ler o percentual de bateria e o estado de carregamento dos seus periféricos sem fio conectados localmente. Nenhum identificador de hardware sai do seu PC.
- **Mídia e Áudio:** utilizados apenas para exibir a música em reprodução e controlar o volume/saídas de áudio locais do Windows.
- **Inicialização com o Windows (`StartupTask`):** opcional e controlado pelo usuário.

### Acesso à Rede
- A versão da **Microsoft Store (MSIX)** do Vylt **não faz nenhuma requisição de rede**; as atualizações são gerenciadas exclusivamente pela Microsoft Store.
- A versão avulsa (portátil / MSI) consulta opcionalmente a API pública de Releases do GitHub apenas para verificar novas versões, sem enviar dados pessoais ou identificadores do dispositivo.

### Contato
Dúvidas sobre privacidade ou suporte:  
https://github.com/SchiavonNathan/vylt/issues
