export type Lang = 'pt' | 'en';

export interface FaqItem {
  q: string;
  a: string;
}

export interface Translation {
  meta: {
    title: string;
    description: string;
  };
  nav: {
    overview: string;
    workbench: string;
    brands: string;
    download: string;
    faq: string;
    github: string;
    cta: string;
    ariaNav: string;
    ariaLang: string;
    ariaToggleMenu: string;
  };
  hero: {
    specLine: string;
    h1Before: string;
    h1Italic: string;
    h1After: string;
    subtitle: string;
    ctaPrimary: string;
    ctaGithub: string;
    metaBrands: string;
    metaFootprint: string;
    metaLocal: string;
    stageTabs: {
      battery: string;
      media: string;
      hardware: string;
      study: string;
    };
    flyout: {
      activeCount: string;
      lowest: string;
      charging: string;
      tws: string;
      twsPills: [string, string, string];
      full: string;
      standby: string;
      notFound: string;
      clickHint: string;
      quit: string;
      outputs: string;
      nowPlaying: string;
      studyPhase: string;
      studyTask: string;
      studyStreak: string;
      studyGoal: string;
      studyMode: string;
      studyModeOn: string;
      studyCycle: string;
      studyCommitsBadge: string;
    };
    toasts: {
      battery: { title: string; time: string; body: string };
      media: { title: string; time: string; body: string };
      hardware: { title: string; time: string; body: string };
      study: { title: string; time: string; body: string };
    };
    aria: {
      taskbar: string;
      batteryFlyout: string;
      mediaFlyout: string;
      hardwareFlyout: string;
      studyFlyout: string;
      play: string;
      pause: string;
    };
    taskbarHint: string;
  };
  footprint: {
    kicker: string;
    titleBefore: string;
    titleItalic: string;
    titleAfter: string;
    vyltBig: string;
    vyltCaption: string;
    bloatTag: string;
    bloatBig: string;
    bloatCaption: string;
    bloatList: string;
    galleryLabel: string;
    galleryTabs: {
      dark: string;
      light: string;
      hardware: string;
      media: string;
      settings: string;
    };
    rows: { label: string; title: string; desc: string }[];
  };
  workbench: {
    kicker: string;
    titleBefore: string;
    titleItalic: string;
    subtitle: string;
    ariaModules: string;
    tabs: {
      battery: string;
      media: string;
      hardware: string;
      study: string;
    };
    battery: {
      botLabel: string;
      moods: {
        idle: string;
        charging: string;
        low: string;
        critical: string;
        full: string;
        game: string;
      };
      sliderLabel: string;
      presets: {
        critical: string;
        low: string;
        normal: string;
        charging: string;
        full: string;
      };
      themeLabel: string;
      themeDark: string;
      themeLight: string;
      barLabel: string;
      barAll: string;
      barCompact: string;
      gameLabel: string;
      gameOn: string;
      gameOff: string;
      toastHeld: string;
      toastSent: string;
      etaCritical: string;
      etaLow: string;
      etaNormal: string;
      etaCharging: string;
      etaFull: string;
      taskbarLabel: string;
      lowestBattery: string;
      charging: string;
      full: string;
    };
    media: {
      sessionLabel: string;
      vinylOn: string;
      vinylOff: string;
      nowPlaying: string;
      outputs: string;
      mic: string;
      mixer: string;
      micGain: string;
      micMuted: string;
      micLive: string;
      masterVol: string;
      ariaPrevious: string;
      ariaNext: string;
      ariaPlay: string;
      ariaPause: string;
    };
    hardware: {
      workloadLabel: string;
      idle: string;
      gaming: string;
      temps: string;
      compact: string;
      storage: string;
      hotkeysTitle: string;
      hotkeysHint: string;
      osdCaption: string;
      osdMicMuted: string;
      osdMicLive: string;
      osdOutput: string;
      osdInput: string;
      osdMedia: string;
      osdMediaSub: string;
      sensorNote: string;
      hotkeys: [
        { id: 'mic_mute'; label: string; combo: string },
        { id: 'cycle_output'; label: string; combo: string },
        { id: 'cycle_input'; label: string; combo: string },
        { id: 'open_media'; label: string; combo: string },
      ];
    };
    study: {
      presetLabel: string;
      presets: {
        classic: string;
        deep: string;
        sprint: string;
      };
      phaseFocus: string;
      phaseShortBreak: string;
      phaseLongBreak: string;
      play: string;
      pause: string;
      reset: string;
      skip: string;
      plusFive: string;
      tasksTitle: string;
      taskPlaceholder: string;
      addTask: string;
      activeBadge: string;
      dndLabel: string;
      dndOn: string;
      dndOff: string;
      dndHint: string;
      flyoutTitle: string;
      goalLabel: string;
      streakLabel: string;
      weekLabel: string;
      taskbarLabel: string;
      defaultTasks: [string, string, string];
      githubTitle: string;
      githubHandle: string;
      githubOptIn: string;
      githubCiBadge: string;
      githubCommitsToday: string;
      githubOpenPrs: string;
      githubAddCommit: string;
      githubToday: string;
      githubCommitSingular: string;
      githubCommitPlural: string;
      githubNoCommits: string;
      githubHeatmapAria: string;
      devModeLabel: string;
      devModeOn: string;
      devModeOff: string;
      devModeBadge: string;
      devModeHint: string;
      devContextRepo: string;
      devContextCi: string;
      devContextImportPr: string;
      devContextPrImported: string;
      devContextPrTask: string;
      devIslandBadge: string;
      heatmapModes: {
        commits: string;
        focus: string;
        all: string;
      };
      heatmapAriaMode: string;
      heatmapFocusUnit: string;
      heatmapNoFocus: string;
      heatmapNoActivity: string;
      ambientLabel: string;
      ambientBadge: string;
      ambientHint: string;
      ambientOptions: {
        off: string;
        brown: string;
        pink: string;
        rain: string;
      };
    };
  };
  devices: {
    kicker: string;
    titleBefore: string;
    titleItalic: string;
    subtitle: string;
    ariaCategories: string;
    searchPlaceholder: string;
    countSingular: string;
    countPlural: string;
    emptyState: string;
    categories: {
      all: string;
      mouse: string;
      headset: string;
      keyboard: string;
      controller: string;
      audio: string;
    };
    protocolsTitle: string;
    footnote: string;
    githubLink: string;
  };
  install: {
    kicker: string;
    titleBefore: string;
    titleItalic: string;
    subtitle: string;
    btnMsi: string;
    btnExe: string;
    btnStore: string;
    specs: { k: string; v: string }[];
    cliTitle: string;
    cliTabs: {
      silent: string;
      portable: string;
      diag: string;
    };
    copy: string;
    copied: string;
    storeNote: string;
  };
  faq: {
    kicker: string;
    title: string;
    subtitle: string;
    privacyTitle: string;
    privacyBody: string;
    privacyLink: string;
    issueLink: string;
    items: FaqItem[];
  };
  footer: {
    tagline: string;
    copyright: string;
    trademark: string;
    links: {
      releases: string;
      report: string;
      source: string;
      privacy: string;
      license: string;
    };
  };
}

export const translations: Record<Lang, Translation> = {
  pt: {
    meta: {
      title: 'Vylt — Bateria, mídia, hardware e Pomodoro na barra do Windows 11',
      description:
        'Monitor nativo de bateria de periféricos sem fio, controle multimídia com mixer e microfone, telemetria de hardware (CPU, RAM, GPU, VRAM, SSD) e Hub de Estudos Pomodoro para a barra de tarefas do Windows 11. Em Go puro, 100% local e código aberto.',
    },
    nav: {
      overview: 'O App',
      workbench: 'Testar',
      brands: '35 Marcas',
      download: 'Download',
      faq: 'Dúvidas',
      github: 'GitHub',
      cta: 'Baixar .msi',
      ariaNav: 'Navegação principal',
      ariaLang: 'Seletor de idioma',
      ariaToggleMenu: 'Abrir ou fechar menu',
    },
    hero: {
      specLine: 'Gratuito · 4 ilhas na barra · 100% local',
      h1Before: 'Bateria, áudio, hardware e foco,',
      h1Italic: 'vivos',
      h1After: 'direto na sua barra de tarefas.',
      subtitle:
        'Acompanhe a carga real de periféricos sem fio, controle mídia com mixer por app, monitore CPU, GPU e SSD e estude com Pomodoro nativo no Windows 11 — tudo em um único binário leve.',
      ctaPrimary: 'Baixar Vylt-Setup.msi',
      ctaGithub: 'Código no GitHub',
      metaBrands: 'marcas nativas',
      metaFootprint: '~9 MB · Go puro',
      metaLocal: 'Zero telemetria',
      stageTabs: {
        battery: 'Bateria',
        media: 'Multimídia',
        hardware: 'Hardware',
        study: 'Estudos',
      },
      flyout: {
        activeCount: '4/5 ativos',
        lowest: 'MENOR BATERIA',
        charging: 'Carregando',
        tws: 'Fones',
        twsPills: ['E 75', 'D 80', 'C 95'],
        full: 'Carga completa',
        standby: 'Em espera',
        notFound: 'Não encontrou seu dispositivo? Avise no GitHub ↗',
        clickHint: 'Clique num card p/ ações',
        quit: 'Sair',
        outputs: 'Saídas',
        nowPlaying: 'TOCANDO AGORA',
        studyPhase: 'FOCO · 25/5',
        studyTask: 'Revisar Cálculo II — Derivadas',
        studyStreak: '5 dias seguidos',
        studyGoal: '3 / 4 blocos hoje',
        studyMode: 'Modo Estudo (DND)',
        studyModeOn: 'Alertas retidos',
        studyCycle: 'Ciclo 3 de 4',
        studyCommitsBadge: '4 commits hoje',
      },
      toasts: {
        battery: {
          title: 'Vylt',
          time: 'agora',
          body: 'Keychron Q1 Max chegou a 100% — carga completa. Seu mouse ATK está em 35% (~14h restantes).',
        },
        media: {
          title: 'Vylt Multimídia',
          time: 'Ctrl+Alt+O',
          body: 'Saída trocada para MCHOSE V9 PRO (82% ⚡) · Spotify 85% · Discord 65% sem sair do jogo.',
        },
        hardware: {
          title: 'Vylt Hardware',
          time: '1s · local',
          body: 'CPU 9% (45°C) · GPU 3% (47°C) · NVMe SN850X 44°C — leitura local sem permissão de admin.',
        },
        study: {
          title: 'Vylt Estudos',
          time: 'Pomodoro',
          body: 'Bloco de 25 min iniciado · Modo Estudo (DND) ativo · Ofensiva de 5 dias salva localmente.',
        },
      },
      aria: {
        taskbar: 'Barra de tarefas interativa do Windows 11',
        batteryFlyout: 'Painel de Bateria do Vylt',
        mediaFlyout: 'Painel Multimídia do Vylt',
        hardwareFlyout: 'Painel de Hardware do Vylt',
        studyFlyout: 'Painel Pomodoro e Estudos do Vylt',
        play: 'Reproduzir',
        pause: 'Pausar',
      },
      taskbarHint: 'Clique nas 4 ilhas da barra de tarefas acima para alternar entre Bateria, Multimídia, Hardware e Estudos',
    },
    footprint: {
      kicker: 'ENGENHARIA & TELAS REAIS',
      titleBefore: 'Um executável de 9 MB no lugar de',
      titleItalic: 'quatro suítes gigantes',
      titleAfter: 'na inicialização.',
      vyltBig: '~10 MB',
      vyltCaption: 'RAM em idle · Vylt.exe (Go puro + Win32 nativo · 0 telemetria)',
      bloatTag: 'SUÍTES DAS MARCAS',
      bloatBig: '~1.2 GB',
      bloatCaption: 'RAM somada · 14+ processos em segundo plano · contas obrigatórias',
      bloatList: 'G HUB + Razer Synapse + Corsair iCUE + Armoury Crate',
      galleryLabel: 'CAPTURAS REAIS DO WINDOWS 11',
      galleryTabs: {
        dark: 'Bateria (Escuro)',
        light: 'Bateria (Claro)',
        hardware: 'Hardware',
        media: 'Mídia & Mixer',
        settings: 'Ajustes',
      },
      rows: [
        {
          label: '01 · BARRA INTELIGENTE',
          title: 'Alinhamento via UI Automation do Windows 11',
          desc: 'Consulta os limites reais dos botões da barra (Iniciar, Busca, apps fixados) para estacionar as 4 ilhas (Bateria, Mídia, Hardware e Estudos) no espaço livre — com âncoras por monitor e trava de posição.',
        },
        {
          label: '02 · SENSORES SEM ADMIN',
          title: 'Telemetria local sem driver intrusivo obrigatório',
          desc: 'GPU/VRAM (DXGI, NVIDIA NVML, AMD ADL) e temperaturas de SSD NVMe/SATA rodam sem administrador. Em desktops, a CPU lê HWiNFO64, ACPI ou PawnIO assinado.',
        },
        {
          label: '03 · POWER USERS & ESTUDOS',
          title: 'JSON atômico local, Pomodoro offline e CLI',
          desc: 'Escreve %LocalAppData%\\Vylt\\status.json continuamente para YASB/Rainmeter, salva sessões Pomodoro em %AppData%\\Vylt\\study.json e expõe --scan, --hw --json, --study --json e --diag-md.',
        },
      ],
    },
    workbench: {
      kicker: 'BANCADA INTERATIVA',
      titleBefore: 'Teste os controles',
      titleItalic: 'antes de baixar.',
      subtitle:
        'Alterne entre os quatro módulos para experimentar o Bento-Bot reativo, o Modo Vinil com mixer por app, os atalhos globais com OSD e o Hub de Estudos Pomodoro.',
      ariaModules: 'Módulos interativos da bancada',
      tabs: {
        battery: 'Bateria & Bento-Bot',
        media: 'Mídia, Vinil & Mixer',
        hardware: 'Hardware & OSD',
        study: 'Pomodoro & Estudos',
      },
      battery: {
        botLabel: 'BENTO-BOT · ESTADO AO VIVO',
        moods: {
          idle: 'Vigilante · operação normal',
          charging: 'Carregando · pulso USB-C ativo',
          low: 'Sonolento âmbar · bateria baixa (≤20%)',
          critical: 'Alerta crítico · conecte o cabo!',
          full: 'Celebrando · carga completa 100%',
          game: 'Modo Jogo · toasts retidos em tela cheia',
        },
        sliderLabel: 'Carga simulada (ATK Wireless)',
        presets: {
          critical: '5% Crítico',
          low: '15% Baixa',
          normal: '35% Normal',
          charging: '82% Carregando',
          full: '100% Cheio',
        },
        themeLabel: 'Aparência',
        themeDark: 'Escuro',
        themeLight: 'Claro',
        barLabel: 'Densidade',
        barAll: 'Todos',
        barCompact: 'Compacto',
        gameLabel: 'Modo Jogo',
        gameOn: 'Ligado',
        gameOff: 'Desligado',
        toastHeld: 'Modo Jogo ativo — alerta adiado até você sair da tela cheia',
        toastSent: 'Toast nativo do Windows 11 disparado (Soneca 1h / Silenciar)',
        etaCritical: '~40 min restantes',
        etaLow: '~5h restantes',
        etaNormal: '~14h restantes',
        etaCharging: '~22 min p/ 100%',
        etaFull: 'Carregado agora',
        taskbarLabel: 'ILHA DE BATERIA NA BARRA',
        lowestBattery: 'Menor bateria · 2.4 GHz',
        charging: 'Carregando',
        full: 'Cheio',
      },
      media: {
        sessionLabel: 'Sessão',
        vinylOn: 'Vinil ligado',
        vinylOff: 'Modo Vinil',
        nowPlaying: 'TOCANDO AGORA',
        outputs: 'Saídas',
        mic: 'Mic',
        mixer: 'Mixer',
        micGain: 'Ganho do microfone',
        micMuted: 'Microfone mutado',
        micLive: 'Microfone ativo',
        masterVol: 'Volume geral',
        ariaPrevious: 'Faixa anterior',
        ariaNext: 'Próxima faixa',
        ariaPlay: 'Reproduzir',
        ariaPause: 'Pausar',
      },
      hardware: {
        workloadLabel: 'Carga',
        idle: 'Idle',
        gaming: 'Em jogo',
        temps: 'Mostrar °C',
        compact: 'Compacto',
        storage: 'Armazenamento / SSD',
        hotkeysTitle: 'Atalhos globais + OSD click-through',
        hotkeysHint: 'Clique em qualquer atalho para disparar o OSD sem roubar foco:',
        osdCaption: 'OSD FLUTUANTE · NÃO ROUBA FOCO EM JOGOS',
        osdMicMuted: 'Microfone mutado',
        osdMicLive: 'Microfone ativo',
        osdOutput: 'Saída de áudio',
        osdInput: 'Microfone padrão',
        osdMedia: 'Painel Multimídia',
        osdMediaSub: 'Alternado sobre a barra de tarefas',
        sensorNote: 'Suporta F13–F24, Pause, ScrollLock e teclas de mídia com detecção de conflito.',
        hotkeys: [
          { id: 'mic_mute', label: 'Mutar / desmutar microfone', combo: 'Ctrl+Alt+M' },
          { id: 'cycle_output', label: 'Alternar saída de áudio', combo: 'Ctrl+Alt+O' },
          { id: 'cycle_input', label: 'Alternar microfone', combo: 'Ctrl+Alt+I' },
          { id: 'open_media', label: 'Abrir painel Multimídia', combo: 'Ctrl+Alt+P' },
        ],
      },
      study: {
        presetLabel: 'Ritmo Pomodoro',
        presets: {
          classic: '25/5 Clássico',
          deep: '50/10 Profundo',
          sprint: '15/3 Sprint',
        },
        phaseFocus: 'Foco',
        phaseShortBreak: 'Pausa curta',
        phaseLongBreak: 'Pausa longa',
        play: 'Iniciar',
        pause: 'Pausar',
        reset: 'Reiniciar',
        skip: 'Pular fase',
        plusFive: '+5m',
        tasksTitle: 'Checklist de estudo',
        taskPlaceholder: 'Nova tarefa de estudo...',
        addTask: 'Adicionar',
        activeBadge: 'Ativa',
        dndLabel: 'Modo Estudo (DND)',
        dndOn: 'Ligado',
        dndOff: 'Desligado',
        dndHint: 'Segura alertas de bateria, ativa Focus Ducking no mixer e pode pausar/tocar sua música automaticamente.',
        flyoutTitle: 'Hub de Estudos',
        goalLabel: 'Meta diária',
        streakLabel: 'Ofensiva',
        weekLabel: 'Últimos 7 dias (min)',
        taskbarLabel: 'ILHA POMODORO NA BARRA',
        defaultTasks: [
          'Revisar Cálculo II — Derivadas',
          'Resumo de Biologia Celular',
          'Lista de exercícios de Física',
        ],
        githubTitle: 'GitHub (28 dias)',
        githubHandle: '@username',
        githubOptIn: 'Opt-in · DPAPI',
        githubCiBadge: 'Actions ✓',
        githubCommitsToday: 'commits hoje',
        githubOpenPrs: 'PRs abertos',
        githubAddCommit: '1 Commit',
        githubToday: 'Hoje',
        githubCommitSingular: 'commit',
        githubCommitPlural: 'commits',
        githubNoCommits: 'Sem commits',
        githubHeatmapAria: 'Mapa de contribuições dos últimos 28 dias',
        devModeLabel: 'Modo Desenvolvedor',
        devModeOn: 'Ligado',
        devModeOff: 'Desligado',
        devModeBadge: 'Opt-in · Off por padrão',
        devModeHint: 'Libera a 5ª ilha do GitHub, alertas de Actions CI, importação de PRs e o heatmap unificado. Desligue para ver o Pomodoro 100% limpo.',
        devContextRepo: 'vylt · main',
        devContextCi: 'Actions CI ✓',
        devContextImportPr: '+ Importar PR #42',
        devContextPrImported: 'PR #42 na lista',
        devContextPrTask: 'PR #42 · Corrigir escala DPI da barra',
        devIslandBadge: '5ª ilha',
        heatmapModes: {
          commits: 'Commits',
          focus: 'Foco',
          all: 'Tudo',
        },
        heatmapAriaMode: 'Modo do heatmap de 28 dias',
        heatmapFocusUnit: 'min foco',
        heatmapNoFocus: 'Sem foco',
        heatmapNoActivity: 'Sem atividade',
        ambientLabel: 'Som ambiente',
        ambientBadge: '0 KB · Go puro',
        ambientHint: 'Ruído Marrom, Pink Noise e Chuva sintetizados offline via winmm.dll — 0 KB de áudio no .exe.',
        ambientOptions: {
          off: 'Off',
          brown: 'Brown',
          pink: 'Pink',
          rain: 'Chuva',
        },
      },
    },
    devices: {
      kicker: 'ECOSSISTEMA · 35 MARCAS',
      titleBefore: '35 marcas com emblema oficial',
      titleItalic: 'e leitura nativa.',
      subtitle:
        'Filtre por categoria ou pesquise seu periférico. O Vylt conversa direto com dongles 2.4 GHz, HID++ 2.0, USB HID, Bluetooth LE, Fast Pair e Apple Continuity.',
      ariaCategories: 'Categorias de periféricos',
      searchPlaceholder: 'Buscar marca (Logitech, ATK...)',
      countSingular: 'marca',
      countPlural: 'marcas',
      emptyState: 'Nenhuma marca com esse termo — o Vylt também lê USB HID genérico e Bluetooth nativo do Windows.',
      categories: {
        all: 'Todas (35)',
        mouse: 'Mouses',
        headset: 'Headsets',
        keyboard: 'Teclados',
        controller: 'Controles',
        audio: 'Áudio / TWS',
      },
      protocolsTitle: 'PROTOCOLOS',
      footnote:
        'Também suporta Delux (M400/M800/M900), Machenike M7 Pro, Zowie, Cooler Master, ROCCAT, Turtle Beach, Ninjutso, fones Bluetooth genéricos e bateria ACPI de notebook.',
      githubLink: 'Tabela completa de modelos no GitHub',
    },
    install: {
      kicker: 'DOWNLOAD GRATUITO',
      titleBefore: 'Leve o Vylt',
      titleItalic: 'pra sua barra.',
      subtitle:
        '100% gratuito e open source (GPL v3). Escolha o instalador Windows sem admin, o executável portátil único ou o pacote da Microsoft Store.',
      btnMsi: 'Baixar Vylt-Setup.msi',
      btnExe: 'Portátil (Vylt.exe)',
      btnStore: 'Ver Releases no GitHub',
      specs: [
        { k: 'SISTEMA', v: 'Windows 11 (x64 / ARM64 na Store)' },
        { k: 'TAMANHO', v: '~9 MB · Binário Go puro' },
        { k: 'ATUALIZAÇÃO', v: 'In-app verificada por SHA-256' },
        { k: 'PRIVACIDADE', v: '100% local · Zero telemetria' },
      ],
      cliTitle: 'INSTALAÇÃO SILENCIOSA & CLI',
      cliTabs: {
        silent: 'MSI Silencioso',
        portable: 'CLI Portátil',
        diag: 'Diagnóstico',
      },
      copy: 'Copiar',
      copied: 'Copiado',
      storeNote:
        'Trocando do instalador direto para a Microsoft Store? Remova a cópia avulsa antes em Configurações → Aplicativos.',
    },
    faq: {
      kicker: 'PERGUNTAS FREQUENTES',
      title: 'Dúvidas diretas.',
      subtitle: 'Compatibilidade, privacidade, sensores de hardware e integração externa.',
      privacyTitle: 'Código aberto e 100% offline',
      privacyBody:
        'Nenhum dado sai do seu computador. O controle de microfone nunca grava áudio e os atalhos usam apenas RegisterHotKey.',
      privacyLink: 'Ler PRIVACY.md ↗',
      issueLink: 'Pedir suporte a um dispositivo ↗',
      items: [
        {
          q: 'O Vylt substitui o G Hub, Razer Synapse ou iCUE?',
          a: 'Para acompanhar bateria no dia a dia, sim. Você só abre o software da fabricante quando quiser ajustar DPI, macros ou RGB. No resto do tempo, pode removê-los da inicialização e deixar apenas o Vylt aberto.',
        },
        {
          q: 'O Monitor de Hardware exige permissão de administrador?',
          a: 'CPU/RAM, GPU/VRAM (DXGI, NVIDIA NVML, AMD ADL) e temperaturas de GPU e SSD NVMe/SATA funcionam sem administrador. Para temperatura de CPU desktop, o Vylt lê automaticamente de HWiNFO64, ACPI ou do driver assinado PawnIO (instalável em 1 clique nas Configurações).',
        },
        {
          q: 'O Vylt grava o microfone ou registra teclas digitadas?',
          a: 'Nunca. O painel de microfone apenas alterna o estado de mudo, ganho e entrada padrão no Windows Core Audio. Os atalhos globais registram somente as combinações exatas escolhidas via RegisterHotKey.',
        },
        {
          q: 'Ele atrapalha desempenho ou foco em jogos em tela cheia?',
          a: 'Não. Escrito em Go puro com limpeza automática de memória ociosa, recolhe as barras em tela cheia, segura alertas de bateria no Modo Jogo e usa um OSD click-through que nunca rouba foco.',
        },
        {
          q: 'Meu periférico não apareceu — como adicionar suporte?',
          a: 'Clique em Gerar .md dentro do app (ou rode .\\Vylt.exe --diag-md) para gerar um diagnóstico sanitizado pronto para abrir uma Issue no GitHub.',
        },
        {
          q: 'O modo Estudos / Pomodoro precisa de conta ou salva dados na nuvem?',
          a: 'Não. Todas as sessões Pomodoro, tarefas de estudo, metas diárias e estatísticas dos últimos 7 dias ficam 100% locais em %AppData%\\Vylt\\study.json — sem login, sem nuvem e sem telemetria.',
        },
        {
          q: 'O Modo Desenvolvedor / GitHub é obrigatório ou envia dados pessoais?',
          a: 'Não — o Modo Desenvolvedor vem desligado por padrão (zero chamadas externas e interface 100% limpa para quem não programa). Quando você ativa, ele libera a 5ª ilha do GitHub na barra e consulta diretamente apenas api.github.com usando seu @username público ou um Personal Access Token opcional criptografado localmente com Windows DPAPI (CryptProtectData), sem servidores intermediários.',
        },
        {
          q: 'Qual a diferença entre o instalador avulso e a Microsoft Store?',
          a: 'Os recursos são idênticos. A versão da Microsoft Store atualiza pelo Windows e faz zero requisições de rede; o instalador avulso (.msi/.exe) inclui auto-update verificado por SHA-256 e setup em 1 clique do PawnIO.',
        },
      ],
    },
    footer: {
      tagline: 'Utilitário nativo de barra de tarefas para Windows 11. Em Go puro.',
      copyright: '© 2026 Vylt · Nathan Schiavon',
      trademark:
        'Marcas e emblemas pertencem aos seus respectivos proprietários e são usados exclusivamente para identificar dispositivos conectados.',
      links: {
        releases: 'Releases',
        report: 'Reportar dispositivo',
        source: 'GitHub',
        privacy: 'Privacidade',
        license: 'Licença',
      },
    },
  },
  en: {
    meta: {
      title: 'Vylt — Wireless battery, media, hardware & Pomodoro for Windows 11',
      description:
        'Native wireless peripheral battery monitor, multimedia & per-app audio mixer, hardware telemetry (CPU, RAM, GPU, VRAM, SSD), and Pomodoro Study Hub for the Windows 11 taskbar. Pure Go, 100% local, open source.',
    },
    nav: {
      overview: 'Overview',
      workbench: 'Try live',
      brands: '35 Brands',
      download: 'Download',
      faq: 'FAQ',
      github: 'GitHub',
      cta: 'Get .msi',
      ariaNav: 'Main navigation',
      ariaLang: 'Language switcher',
      ariaToggleMenu: 'Toggle navigation menu',
    },
    hero: {
      specLine: 'Free · 4 taskbar islands · 100% local',
      h1Before: 'Battery, audio, hardware & focus,',
      h1Italic: 'alive',
      h1After: 'right on your taskbar.',
      subtitle:
        'Track real wireless battery levels, control media & per-app audio, monitor CPU, GPU & SSD temps, and study with a native Pomodoro hub on Windows 11 — all in one tiny binary.',
      ctaPrimary: 'Download Vylt-Setup.msi',
      ctaGithub: 'Source on GitHub',
      metaBrands: 'native brands',
      metaFootprint: '~9 MB · Pure Go',
      metaLocal: 'Zero telemetry',
      stageTabs: {
        battery: 'Battery',
        media: 'Multimedia',
        hardware: 'Hardware',
        study: 'Study',
      },
      flyout: {
        activeCount: '4/5 active',
        lowest: 'LOWEST BATTERY',
        charging: 'Charging',
        tws: 'Earbuds',
        twsPills: ['L 75', 'R 80', 'C 95'],
        full: 'Full charge',
        standby: 'Standby',
        notFound: 'Missing your device? Let us know on GitHub ↗',
        clickHint: 'Click a card for actions',
        quit: 'Quit',
        outputs: 'Outputs',
        nowPlaying: 'NOW PLAYING',
        studyPhase: 'FOCUS · 25/5',
        studyTask: 'Review Calculus II — Derivatives',
        studyStreak: '5-day streak',
        studyGoal: '3 / 4 blocks today',
        studyMode: 'Study Mode (DND)',
        studyModeOn: 'Alerts deferred',
        studyCycle: 'Cycle 3 of 4',
        studyCommitsBadge: '4 commits today',
      },
      toasts: {
        battery: {
          title: 'Vylt',
          time: 'now',
          body: 'Keychron Q1 Max reached 100% — full charge. Your ATK mouse is at 35% (~14h left).',
        },
        media: {
          title: 'Vylt Multimedia',
          time: 'Ctrl+Alt+O',
          body: 'Switched output to MCHOSE V9 PRO (82% ⚡) · Spotify 85% · Discord 65% without alt-tabbing.',
        },
        hardware: {
          title: 'Vylt Hardware',
          time: '1s · local',
          body: 'CPU 9% (45°C) · GPU 3% (47°C) · NVMe SN850X 44°C — zero-admin local telemetry.',
        },
        study: {
          title: 'Vylt Study Hub',
          time: 'Pomodoro',
          body: '25-min focus block started · Study Mode (DND) active · 5-day streak saved locally.',
        },
      },
      aria: {
        taskbar: 'Interactive Windows 11 Taskbar',
        batteryFlyout: 'Vylt Battery Flyout',
        mediaFlyout: 'Vylt Multimedia Flyout',
        hardwareFlyout: 'Vylt Hardware Flyout',
        studyFlyout: 'Vylt Pomodoro Study Flyout',
        play: 'Play',
        pause: 'Pause',
      },
      taskbarHint: 'Click any of the 4 taskbar islands above to switch between Battery, Multimedia, Hardware & Study',
    },
    footprint: {
      kicker: 'ENGINEERING & REAL CAPTURES',
      titleBefore: 'One 9 MB binary instead of',
      titleItalic: 'four massive suites',
      titleAfter: 'at startup.',
      vyltBig: '~10 MB',
      vyltCaption: 'Idle RAM · Vylt.exe (Pure Go + native Win32 · 0 telemetry)',
      bloatTag: 'VENDOR SUITES',
      bloatBig: '~1.2 GB',
      bloatCaption: 'Combined RAM · 14+ background processes · mandatory logins',
      bloatList: 'G HUB + Razer Synapse + Corsair iCUE + Armoury Crate',
      galleryLabel: 'REAL WINDOWS 11 CAPTURES',
      galleryTabs: {
        dark: 'Battery (Dark)',
        light: 'Battery (Light)',
        hardware: 'Hardware',
        media: 'Media & Mixer',
        settings: 'Settings',
      },
      rows: [
        {
          label: '01 · SMART TASKBAR',
          title: 'Windows 11 UI Automation alignment',
          desc: 'Reads real Windows 11 taskbar button bounds (Start, Search, pinned apps) to park all 4 islands (Battery, Media, Hardware & Study) in open space — with per-monitor anchors and position lock.',
        },
        {
          label: '02 · ZERO-ADMIN SENSORS',
          title: 'Local telemetry without intrusive drivers',
          desc: 'GPU/VRAM (DXGI, NVIDIA NVML, AMD ADL) and NVMe/SATA SSD temps run without admin. Desktop CPU reads HWiNFO64, ACPI, or optional signed PawnIO.',
        },
        {
          label: '03 · POWER USERS & STUDY',
          title: 'Atomic local JSON, offline Pomodoro & CLI',
          desc: 'Continuously writes %LocalAppData%\\Vylt\\status.json for YASB/Rainmeter, stores Pomodoro logs locally in %AppData%\\Vylt\\study.json, and exposes --scan, --hw --json, --study --json, and --diag-md.',
        },
      ],
    },
    workbench: {
      kicker: 'INTERACTIVE BENCH',
      titleBefore: 'Try the controls',
      titleItalic: 'before you install.',
      subtitle:
        'Switch between the four modules to test the reactive Bento-Bot, Vinyl Spin Mode with per-app mixer, global hotkeys with OSD, and the Pomodoro Study Hub.',
      ariaModules: 'Interactive workbench modules',
      tabs: {
        battery: 'Battery & Bento-Bot',
        media: 'Media, Vinyl & Mixer',
        hardware: 'Hardware & OSD',
        study: 'Pomodoro & Study',
      },
      battery: {
        botLabel: 'BENTO-BOT · LIVE STATE',
        moods: {
          idle: 'Alert · steady operation',
          charging: 'Charging · USB-C pulse active',
          low: 'Sleepy amber · low battery (≤20%)',
          critical: 'Critical alert · plug in cable!',
          full: 'Celebrating · full charge 100%',
          game: 'Game Mode · fullscreen toasts held',
        },
        sliderLabel: 'Simulated charge (ATK Wireless)',
        presets: {
          critical: '5% Critical',
          low: '15% Low',
          normal: '35% Normal',
          charging: '82% Charging',
          full: '100% Full',
        },
        themeLabel: 'Appearance',
        themeDark: 'Dark',
        themeLight: 'Light',
        barLabel: 'Density',
        barAll: 'All',
        barCompact: 'Compact',
        gameLabel: 'Game Mode',
        gameOn: 'ON',
        gameOff: 'OFF',
        toastHeld: 'Game Mode active — alert deferred until you leave fullscreen',
        toastSent: 'Native Windows 11 toast triggered (Snooze 1h / Mute)',
        etaCritical: '~40 min left',
        etaLow: '~5h left',
        etaNormal: '~14h left',
        etaCharging: '~22 min to 100%',
        etaFull: 'Charged just now',
        taskbarLabel: 'TASKBAR BATTERY ISLAND',
        lowestBattery: 'Lowest battery · 2.4 GHz',
        charging: 'Charging',
        full: 'Full',
      },
      media: {
        sessionLabel: 'Session',
        vinylOn: 'Vinyl active',
        vinylOff: 'Vinyl Mode',
        nowPlaying: 'NOW PLAYING',
        outputs: 'Outputs',
        mic: 'Mic',
        mixer: 'Mixer',
        micGain: 'Microphone gain',
        micMuted: 'Microphone muted',
        micLive: 'Microphone live',
        masterVol: 'Master volume',
        ariaPrevious: 'Previous track',
        ariaNext: 'Next track',
        ariaPlay: 'Play',
        ariaPause: 'Pause',
      },
      hardware: {
        workloadLabel: 'Load',
        idle: 'Idle',
        gaming: 'Gaming',
        temps: 'Show °C',
        compact: 'Compact',
        storage: 'Storage / SSD',
        hotkeysTitle: 'Global hotkeys + click-through OSD',
        hotkeysHint: 'Click any shortcut to trigger the non-activating OSD:',
        osdCaption: 'FLOATING OSD · NEVER STEALS GAME FOCUS',
        osdMicMuted: 'Microphone muted',
        osdMicLive: 'Microphone live',
        osdOutput: 'Audio output',
        osdInput: 'Default microphone',
        osdMedia: 'Multimedia Panel',
        osdMediaSub: 'Toggled cleanly above the taskbar',
        sensorNote: 'Supports F13–F24, Pause, ScrollLock, and media keys with conflict detection.',
        hotkeys: [
          { id: 'mic_mute', label: 'Toggle mic mute', combo: 'Ctrl+Alt+M' },
          { id: 'cycle_output', label: 'Cycle audio output', combo: 'Ctrl+Alt+O' },
          { id: 'cycle_input', label: 'Cycle microphone', combo: 'Ctrl+Alt+I' },
          { id: 'open_media', label: 'Open media panel', combo: 'Ctrl+Alt+P' },
        ],
      },
      study: {
        presetLabel: 'Pomodoro Rhythm',
        presets: {
          classic: '25/5 Classic',
          deep: '50/10 Deep',
          sprint: '15/3 Sprint',
        },
        phaseFocus: 'Focus',
        phaseShortBreak: 'Short Break',
        phaseLongBreak: 'Long Break',
        play: 'Start',
        pause: 'Pause',
        reset: 'Reset',
        skip: 'Skip phase',
        plusFive: '+5m',
        tasksTitle: 'Study checklist',
        taskPlaceholder: 'Add a study task...',
        addTask: 'Add',
        activeBadge: 'Active',
        dndLabel: 'Study Mode (DND)',
        dndOn: 'ON',
        dndOff: 'OFF',
        dndHint: 'Defers battery alerts, enables Focus Ducking in the mixer, and can auto-play/pause your music.',
        flyoutTitle: 'Study Hub',
        goalLabel: 'Daily goal',
        streakLabel: 'Streak',
        weekLabel: 'Last 7 days (min)',
        taskbarLabel: 'TASKBAR POMODORO ISLAND',
        defaultTasks: [
          'Review Calculus II — Derivatives',
          'Cell Biology chapter summary',
          'Physics problem set',
        ],
        githubTitle: 'GitHub (28 days)',
        githubHandle: '@username',
        githubOptIn: 'Opt-in · DPAPI',
        githubCiBadge: 'Actions ✓',
        githubCommitsToday: 'commits today',
        githubOpenPrs: 'open PRs',
        githubAddCommit: '1 Commit',
        githubToday: 'Today',
        githubCommitSingular: 'commit',
        githubCommitPlural: 'commits',
        githubNoCommits: 'No commits',
        githubHeatmapAria: '28-day contribution heatmap',
        devModeLabel: 'Developer Mode',
        devModeOn: 'ON',
        devModeOff: 'OFF',
        devModeBadge: 'Opt-in · Off by default',
        devModeHint: 'Unlocks the 5th GitHub taskbar island, Actions CI alerts, 1-click PR import & unified heatmap. Turn off to see the 100% clean Pomodoro.',
        devContextRepo: 'vylt · main',
        devContextCi: 'Actions CI ✓',
        devContextImportPr: '+ Import PR #42',
        devContextPrImported: 'PR #42 added',
        devContextPrTask: 'PR #42 · Fix taskbar DPI scaling',
        devIslandBadge: '5th island',
        heatmapModes: {
          commits: 'Commits',
          focus: 'Focus',
          all: 'All',
        },
        heatmapAriaMode: '28-day heatmap mode',
        heatmapFocusUnit: 'min focus',
        heatmapNoFocus: 'No focus',
        heatmapNoActivity: 'No activity',
        ambientLabel: 'Ambient sound',
        ambientBadge: '0 KB · Pure Go',
        ambientHint: 'Brown Noise, Pink Noise & Rain synthesized offline via winmm.dll — 0 KB of audio bundled in .exe.',
        ambientOptions: {
          off: 'Off',
          brown: 'Brown',
          pink: 'Pink',
          rain: 'Rain',
        },
      },
    },
    devices: {
      kicker: 'ECOSYSTEM · 35 BRANDS',
      titleBefore: '35 brands with official emblems',
      titleItalic: 'and native reading.',
      subtitle:
        'Filter by peripheral category or search your brand. Vylt talks directly to 2.4 GHz dongles, HID++ 2.0, USB HID, Bluetooth LE, Fast Pair, and Apple Continuity.',
      ariaCategories: 'Peripheral categories',
      searchPlaceholder: 'Search brand (Logitech, ATK...)',
      countSingular: 'brand',
      countPlural: 'brands',
      emptyState: 'No brand matched — Vylt also reads generic USB HID and native Windows Bluetooth.',
      categories: {
        all: 'All (35)',
        mouse: 'Mice',
        headset: 'Headsets',
        keyboard: 'Keyboards',
        controller: 'Controllers',
        audio: 'Audio / TWS',
      },
      protocolsTitle: 'PROTOCOLS',
      footnote:
        'Also supports Delux (M400/M800/M900), Machenike M7 Pro, Zowie, Cooler Master, ROCCAT, Turtle Beach, Ninjutso, standard Bluetooth audio, and ACPI laptop batteries.',
      githubLink: 'Full supported models table on GitHub',
    },
    install: {
      kicker: 'FREE DOWNLOAD',
      titleBefore: 'Bring Vylt',
      titleItalic: 'to your taskbar.',
      subtitle:
        '100% free and open source (GPL v3). Pick the zero-admin Windows installer, the portable single executable, or the Microsoft Store edition.',
      btnMsi: 'Download Vylt-Setup.msi',
      btnExe: 'Portable (Vylt.exe)',
      btnStore: 'View GitHub Releases',
      specs: [
        { k: 'PLATFORM', v: 'Windows 11 (x64 / ARM64 on Store)' },
        { k: 'FOOTPRINT', v: '~9 MB · Pure Go binary' },
        { k: 'UPDATES', v: 'SHA-256 verified in-app updates' },
        { k: 'PRIVACY', v: '100% local · Zero telemetry' },
      ],
      cliTitle: 'SILENT INSTALL & CLI',
      cliTabs: {
        silent: 'Silent MSI',
        portable: 'Portable CLI',
        diag: 'Diagnostics',
      },
      copy: 'Copy',
      copied: 'Copied',
      storeNote:
        'Switching from standalone to Microsoft Store? Uninstall the standalone copy first in Windows Settings → Apps.',
    },
    faq: {
      kicker: 'FAQ',
      title: 'Straight answers.',
      subtitle: 'Compatibility, privacy, zero-admin hardware sensors, and external bar hooks.',
      privacyTitle: 'Open source & 100% offline',
      privacyBody:
        'Nothing leaves your PC. Microphone controls never record audio and global shortcuts strictly use RegisterHotKey.',
      privacyLink: 'Read PRIVACY.md ↗',
      issueLink: 'Request a device on GitHub ↗',
      items: [
        {
          q: 'Does Vylt replace G Hub, Razer Synapse, or iCUE?',
          a: 'For everyday battery tracking, yes. You only need vendor apps when changing DPI, macros, or RGB lighting. The rest of the time you can disable them from startup and keep only Vylt running.',
        },
        {
          q: 'Does the Hardware Monitor require administrator rights?',
          a: 'CPU/RAM, GPU/VRAM (DXGI, NVIDIA NVML, AMD ADL), and GPU & NVMe/SATA SSD temps all run without admin. Desktop CPU temps read from HWiNFO64, ACPI, or the optional signed PawnIO driver (1-click in Settings).',
        },
        {
          q: 'Does Vylt capture microphone audio or log keystrokes?',
          a: 'Never. Microphone controls only toggle mute, gain, and default input via Windows Core Audio. Global hotkeys strictly register your chosen shortcuts via RegisterHotKey.',
        },
        {
          q: 'Does it hurt gaming performance or steal focus?',
          a: 'No. Written in pure Go with idle memory trimming, it auto-hides in fullscreen games, defers battery toasts in Game Mode, and uses a click-through OSD that never steals focus.',
        },
        {
          q: 'My peripheral was not detected — how do I request support?',
          a: 'Click Export .md inside Settings (or run .\\Vylt.exe --diag-md) to generate a sanitized diagnostics file ready for a GitHub Issue.',
        },
        {
          q: 'Does Pomodoro / Study Mode require an account or cloud sync?',
          a: 'No. Every Pomodoro session, study task, daily goal, and 7-day focus chart is stored 100% locally in %AppData%\\Vylt\\study.json — zero accounts, zero cloud, zero telemetry.',
        },
        {
          q: 'Is Developer Mode / GitHub integration required or does it send personal data?',
          a: 'No — Developer Mode is 100% opt-in and disabled by default (zero external requests and a completely clean Pomodoro UI for non-developers). When enabled, it unlocks the 5th GitHub taskbar island and connects directly only to api.github.com using your public @username or an optional Personal Access Token encrypted locally with Windows DPAPI (CryptProtectData), with zero intermediary servers.',
        },
        {
          q: 'What is the difference between standalone and Microsoft Store?',
          a: 'All features are identical. Microsoft Store auto-updates via Windows with zero network requests; standalone (.msi/.exe) adds SHA-256 self-updates and 1-click PawnIO setup.',
        },
      ],
    },
    footer: {
      tagline: 'Native Windows 11 taskbar utility written in pure Go.',
      copyright: '© 2026 Vylt · Nathan Schiavon',
      trademark:
        'Brand names and logos belong to their respective owners and are used solely to identify connected hardware.',
      links: {
        releases: 'Releases',
        report: 'Request device',
        source: 'GitHub',
        privacy: 'Privacy',
        license: 'License',
      },
    },
  },
};
