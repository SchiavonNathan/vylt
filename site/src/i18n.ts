export type Lang = 'pt' | 'en';

export interface FaqItem {
  q: string;
  a: string;
}

export interface Translation {
  meta: {
    title: string;
  };
  nav: {
    features: string;
    hardware: string;
    playground: string;
    devices: string;
    download: string;
    faq: string;
    github: string;
    cta: string;
  };
  hero: {
    badgeTag: string;
    badgeText: string;
    h1Line1: string;
    h1Line2: string;
    subtitle: string;
    ctaPrimary: string;
    ctaSecondary: string;
    proof1: string;
    proof2: string;
    proof3: string;
    toastTitle: string;
    toastTime: string;
    toastBody: string;
    flyoutActive: string;
    lowestBattery: string;
    charging: string;
    fullCharge: string;
    standby: string;
    twsLabel: string;
    twsPills: [string, string, string];
    footerHint: string;
    quitLabel: string;
    notFoundLink: string;
    nowPlaying: string;
  };
  media: {
    eyebrow: string;
    h2Line1: string;
    h2Line2: string;
    headerStatus: string;
    nowPlayingPill: string;
    vinylToggle: string;
    vinylOn: string;
    defaultOutput: string;
    outputsBtn: string;
    inputsBtn: string;
    mixerBtn: string;
    micGainLabel: string;
    micMuted: string;
    micLive: string;
    activeSession: string;
    viewBatteries: string;
    tryHint: string;
    strip: [
      { title: string; desc: string },
      { title: string; desc: string },
      { title: string; desc: string },
      { title: string; desc: string },
    ];
  };
  hardware: {
    eyebrow: string;
    h2Line1: string;
    h2Line2: string;
    subtitle: string;
    kicker: string;
    workloadIdle: string;
    workloadGaming: string;
    compactToggle: string;
    tempsToggle: string;
    taskbarCaption: string;
    storageTitle: string;
    thermalNormal: string;
    thermalWarm: string;
    thermalHot: string;
    sensorFootnote: string;
    hotkeysEyebrow: string;
    hotkeysTitle: string;
    hotkeysDesc: string;
    hotkeysHint: string;
    osdLabel: string;
    osdMicMuted: string;
    osdMicLive: string;
    osdOutputLabel: string;
    osdInputLabel: string;
    osdMediaTitle: string;
    osdMediaSub: string;
    hotkeys: [
      { id: 'mic_mute'; label: string; desc: string; combo: string },
      { id: 'cycle_output'; label: string; desc: string; combo: string },
      { id: 'cycle_input'; label: string; desc: string; combo: string },
      { id: 'open_media'; label: string; desc: string; combo: string },
    ];
  };
  playground: {
    eyebrow: string;
    h2Line1: string;
    h2Line2: string;
    subtitle: string;
    simTitle: string;
    simSubtitle: string;
    sliderLabel: string;
    presetCritical: string;
    presetLow: string;
    presetNormal: string;
    presetFull: string;
    statusCritical: string;
    statusLow: string;
    statusNormal: string;
    statusFull: string;
    etaCritical: string;
    etaLow: string;
    etaNormal: string;
    etaFull: string;
    taskbarPreviewLabel: string;
    modeAll: string;
    modeCompact: string;
    themeDark: string;
    themeLight: string;
    gameModeOn: string;
    gameModeOff: string;
    gameModeToastSuppressed: string;
    gameModeToastActive: string;
    leftCards: [
      { title: string; badge: string; sub: string; actionLabel: string },
      { title: string; badge: string; sub: string; actionLabel: string },
      { title: string; badge: string; sub: string; actionLabel: string },
    ];
    rightCards: [
      { title: string; badge: string; sub: string },
      { title: string; badge: string; sub: string },
      { title: string; badge: string; sub: string },
    ];
  };
  howItWorks: {
    eyebrow: string;
    h2Line1: string;
    h2Line2: string;
    subtitle: string;
    step1Title: string;
    step1App: string;
    step1Time: string;
    step1Body: string;
    step2Title: string;
    step2Chips: [
      { key: string; val: string },
      { key: string; val: string },
      { key: string; val: string },
    ];
    step3Title: string;
    ticketTime: string;
    ticketDevice: string;
    ticketTag: string;
    ticketMeta: string;
    ticketVerified: string;
    ticketFooter: string;
    setupTitle: string;
    setupCard1Title: string;
    setupCard1Desc: string;
    setupCard2Title: string;
    setupCard2Desc: string;
    cta: string;
    footnote: string;
  };
  devices: {
    eyebrow: string;
    h2: string;
    p1: string;
    p2: string;
    securityNote: string;
    githubLink: string;
  };
  manifesto: {
    eyebrow: string;
    stamp: string;
    headline: string;
    quote: string;
    ctaGallery: string;
    closeGallery: string;
    readMore: string;
    readLess: string;
    galleryTabs: {
      dark: string;
      light: string;
      hardware: string;
      media: string;
      settings: string;
    };
    paragraphs: string[];
  };
  install: {
    eyebrow: string;
    h2Line1: string;
    h2Line2: string;
    subtitle: string;
    freePill: string;
    standalone: {
      name: string;
      tag: string;
      price: string;
      priceSub: string;
      desc: string;
      features: string[];
      ctaPrimary: string;
      ctaSecondary: string;
    };
    store: {
      badge: string;
      cornerPill: string;
      name: string;
      tag: string;
      price: string;
      priceSub: string;
      desc: string;
      features: string[];
      ctaPrimary: string;
      ctaNote: string;
    };
    trust: [
      { title: string; desc: string },
      { title: string; desc: string },
      { title: string; desc: string },
    ];
  };
  faq: {
    h2Line1: string;
    h2Line2: string;
    items: FaqItem[];
    showAll: string;
    showLess: string;
    privacyStatement: string;
    privacyLink: string;
    cta: string;
  };
  banner: {
    h2Line1: string;
    h2Line2: string;
    subtitle: string;
    btnMsi: string;
    btnExe: string;
    btnReleases: string;
    trustNote: string;
  };
  footer: {
    tagline: string;
    supportLink: string;
    colProduct: string;
    colResources: string;
    colLegal: string;
    links: {
      features: string;
      hardware: string;
      playground: string;
      devices: string;
      download: string;
      releases: string;
      reportDevice: string;
      sourceCode: string;
      privacy: string;
      license: string;
    };
    copyright: string;
    backToTop: string;
    trademark: string;
  };
}

export const translations: Record<Lang, Translation> = {
  pt: {
    meta: {
      title: 'Vylt — Bateria de periféricos, mídia, mixer e monitor de hardware no Windows 11',
    },
    nav: {
      features: 'Mídia & Áudio',
      hardware: 'Hardware',
      playground: 'Interativo',
      devices: 'Marcas',
      download: 'Download',
      faq: 'Dúvidas',
      github: 'GitHub',
      cta: 'Baixar →',
    },
    hero: {
      badgeTag: 'WINDOWS 11',
      badgeText: 'Gratuito · 3 ilhas na barra · 100% no seu PC',
      h1Line1: 'Bateria, mídia e hardware.',
      h1Line2: 'Tudo vivo na barra de tarefas.',
      subtitle:
        'Acompanhe a carga dos seus periféricos sem fio, controle música, microfone e volume por app, monitore CPU/RAM/GPU/SSD e dispare atalhos globais direto no Windows 11.',
      ctaPrimary: 'Baixar grátis ↗',
      ctaSecondary: 'Ver como funciona →',
      proof1: '35+ marcas nativas',
      proof2: '3 widgets independentes',
      proof3: 'Zero telemetria',
      toastTitle: 'Vylt',
      toastTime: 'agora',
      toastBody: 'Keychron Q1 Max chegou a 100% — carga completa. Seu mouse ATK está em 35% (~14h restantes).',
      flyoutActive: '4/5 ativos',
      lowestBattery: 'MENOR BATERIA',
      charging: 'Carregando',
      fullCharge: 'Carga completa',
      standby: 'Em espera',
      twsLabel: 'Fones',
      twsPills: ['E 75', 'D 80', 'C 95'],
      footerHint: 'Clique num card p/ ações',
      quitLabel: 'Sair',
      notFoundLink: 'Não encontrou seu dispositivo? Avise no GitHub ↗',
      nowPlaying: 'Midnight City',
    },
    media: {
      eyebrow: 'MÍDIA, MICROFONE & MIXER',
      h2Line1: 'Controle música, mic e áudio.',
      h2Line2: 'Sem sair do jogo nem abrir menus.',
      headerStatus: 'Spotify, YouTube e qualquer player · Modo Vinil · Bateria do fone na barra',
      nowPlayingPill: 'TOCANDO AGORA',
      vinylToggle: 'Modo Vinil',
      vinylOn: 'Vinil ativo',
      defaultOutput: 'Saída padrão · Sem fio',
      outputsBtn: 'Saídas',
      inputsBtn: 'Mic',
      mixerBtn: 'Mixer',
      micGainLabel: 'Ganho do microfone',
      micMuted: 'Microfone mutado',
      micLive: 'Microfone ativo',
      activeSession: 'Sessão ativa',
      viewBatteries: 'Ver Baterias →',
      tryHint: 'Interativo — teste o Modo Vinil, mute o microfone ou arraste o mixer',
      strip: [
        {
          title: 'Modo Vinil & mini player',
          desc: 'Disco giratório com anel de progresso e agulha, capa do álbum, foco no player ao clicar e volume na rodinha do mouse.',
        },
        {
          title: 'Saídas, Microfone & Mixer',
          desc: 'Troque fone/caixas, alterne o microfone com controle de ganho e mute em 1 clique, e ajuste o volume de cada app.',
        },
        {
          title: 'Bateria do fone & selo de mic',
          desc: 'Veja a carga do seu headset ativo e um selo vermelho de microfone mutado diretamente na ilha de mídia.',
        },
        {
          title: 'Fica fora do caminho',
          desc: 'Modo compacto quando ocioso, opção de ocultar sem mídia e sumiço automático em jogos de tela cheia.',
        },
      ],
    },
    hardware: {
      eyebrow: 'MONITOR DE HARDWARE & ATALHOS GLOBAIS',
      h2Line1: 'CPU, GPU e temperaturas na barra.',
      h2Line2: 'Atalhos instantâneos com OSD.',
      subtitle:
        'Uma terceira ilha leve para acompanhar CPU, RAM, GPU, VRAM e SSD NVMe em tempo real — somada a atalhos globais com aviso flutuante que nunca rouba o foco do jogo.',
      kicker: 'AO VIVO · TELEMETRIA LOCAL',
      workloadIdle: 'Uso normal',
      workloadGaming: 'Em jogo',
      compactToggle: 'Compacto',
      tempsToggle: 'Mostrar °C',
      taskbarCaption: 'PRÉVIA DA ILHA DE HARDWARE NA BARRA',
      storageTitle: 'Armazenamento / SSD',
      thermalNormal: 'Normal',
      thermalWarm: 'Quente',
      thermalHot: 'Crítico',
      sensorFootnote:
        'GPU/VRAM (DXGI, NVML, ADL) e SSD NVMe/SATA funcionam sem administrador. Temperatura de CPU usa HWiNFO64, ACPI ou PawnIO assinado (1 clique em Config.).',
      hotkeysEyebrow: 'ATALHOS GLOBAIS + OSD FLUTUANTE',
      hotkeysTitle: 'Controle o áudio no teclado, até em tela cheia',
      hotkeysDesc:
        'Configure qualquer combinação (incluindo F13–F24 e teclas de mídia). O OSD click-through confirma a troca sem minimizar nem tirar o foco do jogo.',
      hotkeysHint: 'Clique em um atalho abaixo para testar o OSD ao vivo:',
      osdLabel: 'OSD CLICK-THROUGH · NÃO ROUBA FOCO',
      osdMicMuted: 'Microfone mutado',
      osdMicLive: 'Microfone ativo',
      osdOutputLabel: 'Saída de áudio',
      osdInputLabel: 'Microfone ativo',
      osdMediaTitle: 'Painel Multimídia',
      osdMediaSub: 'Aberto acima da barra de tarefas',
      hotkeys: [
        {
          id: 'mic_mute',
          label: 'Mutar / desmutar microfone',
          desc: 'Alterna o mudo global do microfone padrão',
          combo: 'Ctrl+Alt+M',
        },
        {
          id: 'cycle_output',
          label: 'Alternar saída de áudio',
          desc: 'Cicla entre headset, caixas de som e monitor',
          combo: 'Ctrl+Alt+O',
        },
        {
          id: 'cycle_input',
          label: 'Alternar microfone',
          desc: 'Troca o dispositivo de entrada padrão',
          combo: 'Ctrl+Alt+I',
        },
        {
          id: 'open_media',
          label: 'Abrir painel de mídia',
          desc: 'Abre ou fecha o flyout multimídia e mixer',
          combo: 'Ctrl+Alt+P',
        },
      ],
    },
    playground: {
      eyebrow: 'TESTE AO VIVO',
      h2Line1: 'Do jeito que você usa.',
      h2Line2: 'Experimente o Vylt agora.',
      subtitle:
        'Troque entre tema Claro e Escuro, deixe a barra compacta ou mexa na bateria do mouse para ver o Vylt e o Bento-Bot reagirem na hora.',
      simTitle: 'Simulador ao vivo',
      simSubtitle: 'Funciona igual na sua tela',
      sliderLabel: 'Simular bateria do mouse',
      presetCritical: '5% Crítico',
      presetLow: '15% Baixa',
      presetNormal: '35% Normal',
      presetFull: '100% Cheio',
      statusCritical: 'Quase acabando · conecte o cabo',
      statusLow: 'Bateria baixa · aviso enviado',
      statusNormal: 'Tudo certo · ritmo normal',
      statusFull: 'Carga completa · ✓ na barra',
      etaCritical: '~40 min restantes',
      etaLow: '~5h restantes',
      etaNormal: '~14h restantes',
      etaFull: 'Carregado agora',
      taskbarPreviewLabel: 'PRÉVIA NA BARRA DE TAREFAS',
      modeAll: 'Todos ativos',
      modeCompact: 'Compacto',
      themeDark: 'Escuro',
      themeLight: 'Claro',
      gameModeOn: 'Ligado',
      gameModeOff: 'Deslig.',
      gameModeToastSuppressed: 'Modo Jogo ligado — aviso adiado para não atrapalhar',
      gameModeToastActive: 'Aviso de bateria baixa enviado no Windows',
      leftCards: [
        {
          title: 'Claro ou Escuro',
          badge: 'Automático',
          sub: 'Acompanha o tema do Windows 11 automaticamente com Bento-Bot reativo.',
          actionLabel: 'Alternar tema',
        },
        {
          title: 'Modo Compacto',
          badge: 'Clique do meio',
          sub: 'Mostra só o emblema e a menor bateria — com opção de selo da marca.',
          actionLabel: 'Alternar barra',
        },
        {
          title: 'Modo Jogo',
          badge: 'Tela cheia',
          sub: 'Segura alertas de bateria enquanto você joga e entrega ao sair.',
          actionLabel: 'Alternar Modo Jogo',
        },
      ],
      rightCards: [
        {
          title: 'Fones TWS & Personalização',
          badge: 'E / D / Estojo',
          sub: 'Leitura separada por lado/estojo, renomear inline e trocar ícone ou marca.',
        },
        {
          title: 'Vínculo Dual-Mode',
          badge: '2.4 GHz + BT',
          sub: 'Junta dongle e Bluetooth do mesmo aparelho em um só card com Desfazer.',
        },
        {
          title: 'Alinhamento UIA Inteligente',
          badge: 'Multi-monitor',
          sub: 'Detecta os ícones da barra do Windows 11 para nunca sobrepor, com trava de posição.',
        },
      ],
    },
    howItWorks: {
      eyebrow: 'SIMPLES ASSIM',
      h2Line1: 'Sem programas pesados. Sem conta.',
      h2Line2: 'O Vylt mostra tudo sozinho.',
      subtitle:
        'Troque vários aplicativos pesados abertos o tempo todo por um único executável leve (~9 MB) que monitora periféricos, áudio e hardware assim que você liga o PC.',
      step1Title: 'Ligue seu periférico',
      step1App: 'Mouse sem fio',
      step1Time: 'agora',
      step1Body: 'Conectou o mouse, headset, teclado ou controle no PC? O Vylt encontra na hora, sem configurar nada.',
      step2Title: 'O Vylt entende na hora',
      step2Chips: [
        { key: 'Dispositivo', val: 'ATK Wireless' },
        { key: 'Conexão', val: 'Sem fio (2.4 GHz)' },
        { key: 'Estimativa', val: '~14h restantes' },
      ],
      step3Title: 'Você só olha na barra',
      ticketTime: 'agora',
      ticketDevice: 'ATK Wireless',
      ticketTag: 'Mouse sem fio',
      ticketMeta: 'Última recarga há 2 dias',
      ticketVerified: 'Visível na barra de tarefas',
      ticketFooter: 'Avisa você quando baixar de 20% — sem te tirar do jogo.',
      setupTitle: 'Feito para ficar aberto o dia todo sem você nem sentir',
      setupCard1Title: 'Leve de verdade',
      setupCard1Desc: 'Executável único em Go puro, quase zero de RAM com limpeza automática em idle e zero peso na inicialização.',
      setupCard2Title: 'Inteligente na barra de tarefas',
      setupCard2Desc: 'Alinhamento via UI Automation do Windows 11, âncoras por monitor, trava de posição e navegação completa por teclado.',
      cta: 'Baixar agora →',
      footnote: 'Feito para Windows 11. 100% gratuito para uso pessoal.',
    },
    devices: {
      eyebrow: 'ECOSSISTEMA · 35 MARCAS',
      h2: '35 marcas com suporte nativo.',
      p1: 'Acompanhe mouses, headsets, teclados, controles e fones Bluetooth de várias marcas no mesmo lugar — sem precisar deixar o programa pesado de cada fabricante aberto.',
      p2: 'Além dessas 35 marcas com emblema oficial, o Vylt também suporta Delux (M400/M800/M900), Machenike M7 Pro, Zowie, Cooler Master, ROCCAT, Turtle Beach, Ninjutso, fones Bluetooth comuns e bateria de notebook.',
      securityNote: 'Só lê o nível de bateria. Nada sai do seu computador.',
      githubLink: 'Ver lista completa de modelos no GitHub →',
    },
    manifesto: {
      eyebrow: 'POR QUE O VYLT EXISTE',
      stamp: 'LEVE · SEM ANÚNCIOS',
      headline: 'Menos ruído',
      quote:
        '“Você não deveria precisar de quatro programas gigantes em segundo plano só para ver a bateria do mouse, controlar o áudio e checar a temperatura da GPU.”',
      ctaGallery: 'Ver telas reais do app',
      closeGallery: 'Fechar galeria',
      readMore: 'Ler a história completa',
      readLess: 'Recolher texto',
      galleryTabs: {
        dark: 'Bateria (Escuro)',
        light: 'Bateria (Claro)',
        hardware: 'Hardware',
        media: 'Mídia & Mic',
        settings: 'Configurações',
      },
      paragraphs: [
        'Cada fabricante de mouse, teclado, headset ou placa-mãe quer instalar um programa gigante que abre junto com o Windows — cheio de anúncios, contas obrigatórias e processos rodando sem você pedir.',
        'O Vylt nasceu do jeito oposto: um app nativo, limpo e discreto feito em Go puro para resolver o essencial direto na barra de tarefas do Windows 11 — bateria real dos periféricos sem fio, controle completo de mídia/microfone/mixer com atalhos globais e telemetria ao vivo de CPU, RAM, GPU, VRAM e SSD.',
        'Sem assinatura, sem coleta de dados e com o código aberto no GitHub para quem quiser auditar.',
      ],
    },
    install: {
      eyebrow: 'GRATUITO · SEM CADASTRO',
      h2Line1: 'Escolha como instalar.',
      h2Line2: 'Comece em segundos.',
      subtitle: 'Sem criar conta, sem cartão e sem propagandas. Escolha o instalador direto ou a Microsoft Store.',
      freePill: 'Gratuito para uso pessoal',
      standalone: {
        name: 'Instalador direto',
        tag: 'Baixar agora',
        price: 'Grátis',
        priceSub: 'instala em segundos',
        desc: 'Baixe o instalador, clique duas vezes e pronto — funciona sem pedir permissão de administrador.',
        features: [
          'Instalação rápida em 2 cliques ou versão portátil (.exe)',
          'Verifica e instala atualizações no app com verificação SHA-256',
          'Instalação opcional em 1 clique do PawnIO assinado para temp. de CPU desktop',
          'Inicia junto com o Windows automaticamente, se você quiser',
          'Desinstalação limpa pelas Configurações do Windows',
        ],
        ctaPrimary: 'Baixar instalador (.msi) ↗',
        ctaSecondary: 'Ou baixar versão portátil (.exe)',
      },
      store: {
        badge: 'Recomendado',
        cornerPill: 'Windows 11',
        name: 'Microsoft Store',
        tag: 'Loja oficial do Windows',
        price: 'Grátis',
        priceSub: 'atualiza sozinho',
        desc: 'Instale direto pela loja oficial da Microsoft com atualizações automáticas e zero acesso à rede.',
        features: [
          'Atualizações automáticas gerenciadas pelo próprio Windows',
          'Zero acesso à internet — roda 100% offline no seu PC',
          'Controle de inicialização nativo do Windows 11 (StartupTask)',
          'Compatível com PCs x64 e notebooks com chip ARM64',
          'Instalação e remoção em 1 clique sem deixar arquivos para trás',
        ],
        ctaPrimary: 'Ver pacote da loja no GitHub →',
        ctaNote: 'Já usa o instalador direto? Desinstale ele primeiro em Configurações → Aplicativos.',
      },
      trust: [
        {
          title: '100% offline e local',
          desc: 'Baterias, sensores de hardware e preferências ficam apenas no seu PC.',
        },
        {
          title: 'Código aberto p/ conferir',
          desc: 'Qualquer pessoa pode ler o código no GitHub para ter certeza de que é seguro.',
        },
        {
          title: 'Gratuito p/ uso pessoal',
          desc: 'Sem planos pagos escondidos, sem propagandas e sem assinatura.',
        },
      ],
    },
    faq: {
      h2Line1: 'Perguntas',
      h2Line2: 'frequentes.',
      showAll: 'Ver todas as perguntas',
      showLess: 'Mostrar menos',
      privacyStatement: 'O Vylt roda 100% no seu computador e não coleta nenhum dado seu.',
      privacyLink: 'Ler a política de privacidade →',
      cta: 'Baixar o Vylt ↗',
      items: [
        {
          q: 'O Vylt substitui o G Hub, Razer Synapse ou o app da fabricante?',
          a: 'Para acompanhar a bateria no dia a dia, sim! Você só precisa abrir o programa da fabricante quando quiser mudar DPI, macros ou iluminação. No resto do tempo, pode desativar todos eles da inicialização e deixar só o Vylt aberto.',
        },
        {
          q: 'Como funciona o Monitor de Hardware? Precisa de permissão de administrador?',
          a: 'Uso de CPU, RAM, GPU, VRAM (DXGI/PDH, NVIDIA NVML, AMD ADL) e temperaturas de GPU e SSD NVMe/SATA funcionam sem administrador. Para temperatura de CPU em desktops Ryzen/Intel, o Vylt lê automaticamente do HWiNFO64 (se aberto), de sensores ACPI ou do driver opcional PawnIO assinado, que pode ser instalado em 1 clique nas Configurações (versão avulsa).',
        },
        {
          q: 'O Vylt grava o microfone ou registra o que eu digito pelos atalhos globais?',
          a: 'Nunca. O controle de microfone acessa apenas o estado de mudo, o ganho e a seleção do dispositivo padrão no Windows Core Audio — nenhum áudio é capturado. Já os atalhos globais usam a API nativa RegisterHotKey apenas para as combinações exatas que você configurar.',
        },
        {
          q: 'O Vylt pesa no PC ou atrapalha o desempenho em jogos?',
          a: 'Não. Ele foi escrito em Go puro (~9 MB no disco, limpeza de memória ociosa), some automaticamente em tela cheia, adia alertas de bateria no Modo Jogo e exibe um OSD click-through nos atalhos que nunca rouba o foco da partida.',
        },
        {
          q: 'Meu mouse, fone ou teclado não apareceu. O que eu faço?',
          a: 'Abra o Vylt e clique em Gerar .md (ou rode --diag-md) para criar um relatório sanitizado pronto para colar na aba Issues do GitHub. Novos modelos e drivers HID são adicionados constantemente.',
        },
        {
          q: 'Qual a diferença entre o instalador direto e a Microsoft Store?',
          a: 'Os recursos de bateria, mídia, mixer, hardware e atalhos são os mesmos. A versão Microsoft Store atualiza sozinha pelo Windows e faz zero requisições de rede. A versão avulsa (.msi/.exe) inclui auto-atualizador com verificação SHA-256 e instalação em 1 clique do PawnIO.',
        },
        {
          q: 'Sou usuário avançado — tem integração com YASB, Rainmeter ou linha de comando?',
          a: 'Sim! O Vylt exporta um status.json atômico atualizado continuamente e oferece comandos como --scan, --hw, --hw --json, --json, --text, --diag e --diag-md. Todos os detalhes estão no README do GitHub.',
        },
      ],
    },
    banner: {
      h2Line1: 'Leve o Vylt',
      h2Line2: 'pra sua barra',
      subtitle:
        'Bateria dos seus periféricos, mídia com mixer e microfone, monitor de hardware e atalhos globais direto no Windows 11 — grátis e leve.',
      btnMsi: 'Baixar para Windows 11',
      btnExe: 'Versão portátil',
      btnReleases: 'Ver no GitHub',
      trustNote: 'Gratuito para uso pessoal · ~9 MB · Sem conta e sem telemetria',
    },
    footer: {
      tagline:
        'Monitor minimalista de bateria sem fio, controle de mídia/áudio e telemetria de hardware para a barra de tarefas do Windows 11.',
      supportLink: 'Precisa de ajuda? Abrir issue no GitHub →',
      colProduct: 'PRODUTO',
      colResources: 'LINKS',
      colLegal: 'LEGAL',
      links: {
        features: 'Mídia, Mic & Mixer',
        hardware: 'Hardware & Atalhos',
        playground: 'Testar ao vivo',
        devices: 'Marcas suportadas',
        download: 'Download',
        releases: 'GitHub Releases',
        reportDevice: 'Pedir novo dispositivo',
        sourceCode: 'Código fonte no GitHub',
        privacy: 'Política de Privacidade',
        license: 'Licença de Uso',
      },
      copyright: '© 2026 Vylt · Nathan Schiavon · Windows 11',
      backToTop: 'Voltar ao topo ↑',
      trademark:
        'Marcas registradas: todos os nomes e emblemas pertencem aos seus respectivos proprietários e são usados apenas para identificar os aparelhos conectados.',
    },
  },
  en: {
    meta: {
      title: 'Vylt — Wireless peripheral battery, media mixer & hardware monitor for Windows 11',
    },
    nav: {
      features: 'Media & Audio',
      hardware: 'Hardware',
      playground: 'Try live',
      devices: 'Brands',
      download: 'Download',
      faq: 'FAQ',
      github: 'GitHub',
      cta: 'Download →',
    },
    hero: {
      badgeTag: 'WINDOWS 11',
      badgeText: 'Free · 3 taskbar islands · 100% on your PC',
      h1Line1: 'Battery, media & hardware.',
      h1Line2: 'All live on your taskbar.',
      subtitle:
        'Track wireless peripheral battery levels, control music, mic & per-app volume, monitor live CPU/RAM/GPU/SSD temps, and trigger global hotkeys right on Windows 11.',
      ctaPrimary: 'Download free ↗',
      ctaSecondary: 'See how it works →',
      proof1: '35+ native brands',
      proof2: '3 independent widgets',
      proof3: 'Zero telemetry',
      toastTitle: 'Vylt',
      toastTime: 'now',
      toastBody: 'Keychron Q1 Max reached 100% — full charge. Your ATK mouse is at 35% (~14h left).',
      flyoutActive: '4/5 active',
      lowestBattery: 'LOWEST BATTERY',
      charging: 'Charging',
      fullCharge: 'Full charge',
      standby: 'Standby',
      twsLabel: 'Earbuds',
      twsPills: ['L 75', 'R 80', 'C 95'],
      footerHint: 'Click a card for actions',
      quitLabel: 'Quit',
      notFoundLink: 'Missing your device? Let us know on GitHub ↗',
      nowPlaying: 'Midnight City',
    },
    media: {
      eyebrow: 'MEDIA, MIC & AUDIO MIXER',
      h2Line1: 'Control music, mic & audio.',
      h2Line2: 'Without ever alt-tabbing.',
      headerStatus: 'Spotify, YouTube & any Windows player · Vinyl Spin Mode · Headset battery pill',
      nowPlayingPill: 'NOW PLAYING',
      vinylToggle: 'Vinyl Mode',
      vinylOn: 'Vinyl active',
      defaultOutput: 'Default output · Wireless',
      outputsBtn: 'Outputs',
      inputsBtn: 'Mic',
      mixerBtn: 'Mixer',
      micGainLabel: 'Microphone level',
      micMuted: 'Microphone muted',
      micLive: 'Microphone live',
      activeSession: 'Active session',
      viewBatteries: 'Batteries →',
      tryHint: 'Interactive — try Vinyl Mode, mute the mic, or drag sliders live',
      strip: [
        {
          title: 'Vinyl Spin & mini player',
          desc: 'Spinning record cover with progress ring & tonearm, album art, click-to-focus player, and scroll-wheel volume.',
        },
        {
          title: 'Outputs, Mic & Mixer',
          desc: 'Switch headsets or speakers, pick your microphone with gain slider & 1-click mute, and balance every app volume.',
        },
        {
          title: 'Headset battery & mic badge',
          desc: 'Displays your active wireless headset charge and a red muted-mic indicator right on the taskbar media island.',
        },
        {
          title: 'Stays out of your way',
          desc: 'Compact idle pill, optional auto-hide when nothing plays, and automatic hiding in fullscreen games.',
        },
      ],
    },
    hardware: {
      eyebrow: 'HARDWARE MONITOR & GLOBAL HOTKEYS',
      h2Line1: 'CPU, GPU & temps on your taskbar.',
      h2Line2: 'Instant hotkeys with OSD.',
      subtitle:
        'A third lightweight taskbar island tracking live CPU, RAM, GPU, VRAM & NVMe SSD sensors — paired with system-wide hotkeys and a click-through OSD that never steals game focus.',
      kicker: 'LIVE · LOCAL TELEMETRY',
      workloadIdle: 'Idle',
      workloadGaming: 'Gaming',
      compactToggle: 'Compact',
      tempsToggle: 'Show °C',
      taskbarCaption: 'HARDWARE TASKBAR ISLAND PREVIEW',
      storageTitle: 'Storage / SSD',
      thermalNormal: 'Normal',
      thermalWarm: 'Warm',
      thermalHot: 'Hot',
      sensorFootnote:
        'GPU/VRAM (DXGI, NVML, ADL) and NVMe/SATA SSD temps work with zero admin. Desktop CPU temp reads from HWiNFO64, ACPI, or optional signed PawnIO (1-click setup in Settings).',
      hotkeysEyebrow: 'GLOBAL HOTKEYS + FLOATING OSD',
      hotkeysTitle: 'Keyboard audio control, even in fullscreen games',
      hotkeysDesc:
        'Bind any shortcut (including F13–F24 and media keys) with conflict detection. A sleek click-through OSD confirms switches without minimizing or stealing focus.',
      hotkeysHint: 'Click any hotkey below to trigger the live OSD preview:',
      osdLabel: 'CLICK-THROUGH OSD · NEVER STEALS FOCUS',
      osdMicMuted: 'Microphone muted',
      osdMicLive: 'Microphone live',
      osdOutputLabel: 'Audio output',
      osdInputLabel: 'Active microphone',
      osdMediaTitle: 'Multimedia Panel',
      osdMediaSub: 'Toggled cleanly above the taskbar',
      hotkeys: [
        {
          id: 'mic_mute',
          label: 'Toggle mic mute',
          desc: 'Mute or unmute your default microphone globally',
          combo: 'Ctrl+Alt+M',
        },
        {
          id: 'cycle_output',
          label: 'Cycle audio output',
          desc: 'Jump between headset, speakers, and monitor',
          combo: 'Ctrl+Alt+O',
        },
        {
          id: 'cycle_input',
          label: 'Cycle microphone',
          desc: 'Switch your default capture input device',
          combo: 'Ctrl+Alt+I',
        },
        {
          id: 'open_media',
          label: 'Open media panel',
          desc: 'Show or hide the multimedia & audio flyout',
          combo: 'Ctrl+Alt+P',
        },
      ],
    },
    playground: {
      eyebrow: 'TRY IT LIVE',
      h2Line1: 'Built around your setup.',
      h2Line2: 'Try Vylt right here.',
      subtitle:
        'Switch Light or Dark mode, try the compact bar, or drag the mouse battery slider to watch Vylt and Bento-Bot react instantly.',
      simTitle: 'Live Simulator',
      simSubtitle: 'Just like on your screen',
      sliderLabel: 'Simulate mouse battery',
      presetCritical: '5% Critical',
      presetLow: '15% Low',
      presetNormal: '35% Normal',
      presetFull: '100% Full',
      statusCritical: 'Almost empty · plug in cable',
      statusLow: 'Low battery · alert sent',
      statusNormal: 'All good · steady pace',
      statusFull: 'Full charge · ✓ on taskbar',
      etaCritical: '~40 min left',
      etaLow: '~5h left',
      etaNormal: '~14h left',
      etaFull: 'Charged just now',
      taskbarPreviewLabel: 'TASKBAR PREVIEW',
      modeAll: 'All active',
      modeCompact: 'Compact',
      themeDark: 'Dark',
      themeLight: 'Light',
      gameModeOn: 'ON',
      gameModeOff: 'OFF',
      gameModeToastSuppressed: 'Game Mode on — alert held until you leave fullscreen',
      gameModeToastActive: 'Windows low-battery alert sent',
      leftCards: [
        {
          title: 'Light or Dark',
          badge: 'Automatic',
          sub: 'Matches your Windows 11 theme automatically with reactive Bento-Bot.',
          actionLabel: 'Toggle theme',
        },
        {
          title: 'Compact Bar',
          badge: 'Middle-click',
          sub: 'Shows just the Vylt mark & lowest battery — plus optional brand badges.',
          actionLabel: 'Toggle bar',
        },
        {
          title: 'Game Mode',
          badge: 'Fullscreen',
          sub: 'Holds battery alerts while you play and delivers them once you exit.',
          actionLabel: 'Toggle Game Mode',
        },
      ],
      rightCards: [
        {
          title: 'TWS & Custom Styling',
          badge: 'L / R / Case',
          sub: 'Separate bud & case levels, inline rename, and custom icon or brand overrides.',
        },
        {
          title: 'Dual-Mode Linking',
          badge: '2.4 GHz + BT',
          sub: 'Merges dongle and Bluetooth from the same device into one card with Undo.',
        },
        {
          title: 'Smart UIA Alignment',
          badge: 'Multi-monitor',
          sub: 'Reads Windows 11 taskbar button bounds so widgets never overlap, with position lock.',
        },
      ],
    },
    howItWorks: {
      eyebrow: 'JUST LIKE THAT',
      h2Line1: 'No bloated apps. No accounts.',
      h2Line2: 'Vylt handles everything automatically.',
      subtitle:
        'Replace multiple heavy vendor apps running in the background with one lightweight (~9 MB) tool covering peripherals, audio, and live PC hardware.',
      step1Title: 'Turn on your gear',
      step1App: 'Wireless Mouse',
      step1Time: 'now',
      step1Body: 'Connected a mouse, headset, keyboard, or controller? Vylt spots it right away — zero setup required.',
      step2Title: 'Vylt reads it instantly',
      step2Chips: [
        { key: 'Device', val: 'ATK Wireless' },
        { key: 'Connection', val: 'Wireless (2.4 GHz)' },
        { key: 'Estimated', val: '~14h left' },
      ],
      step3Title: 'Glance at your taskbar',
      ticketTime: 'now',
      ticketDevice: 'ATK Wireless',
      ticketTag: 'Wireless mouse',
      ticketMeta: 'Last charged 2 days ago',
      ticketVerified: 'Live on your taskbar',
      ticketFooter: 'Notifies you below 20% — without pulling you out of a game.',
      setupTitle: 'Built to stay open all day without you even noticing',
      setupCard1Title: 'Truly lightweight',
      setupCard1Desc: 'Single pure-Go executable, idle RAM trimming, and zero slowdown at Windows startup.',
      setupCard2Title: 'Smart on your taskbar',
      setupCard2Desc: 'Windows 11 UI Automation spacing, per-monitor anchors, lock position, and full keyboard navigation.',
      cta: 'Download now →',
      footnote: 'Made for Windows 11. 100% free for personal use.',
    },
    devices: {
      eyebrow: 'ECOSYSTEM · 35 BRANDS',
      h2: '35 brands with native support.',
      p1: 'Track mice, headsets, keyboards, controllers, and Bluetooth earbuds across brands in one spot — without keeping each manufacturer’s heavy software running.',
      p2: 'Beyond these 35 brands with official emblems, Vylt also supports Delux (M400/M800/M900), Machenike M7 Pro, Zowie, Cooler Master, ROCCAT, Turtle Beach, Ninjutso, everyday Bluetooth audio devices, and laptop batteries.',
      securityNote: 'Only reads battery level. Nothing ever leaves your PC.',
      githubLink: 'See full supported models list on GitHub →',
    },
    manifesto: {
      eyebrow: 'WHY VYLT EXISTS',
      stamp: 'LIGHTWEIGHT · AD-FREE',
      headline: 'Less noise',
      quote:
        '“You shouldn’t need four massive background apps and cloud logins just to check mouse battery, control audio, and watch GPU temps.”',
      ctaGallery: 'View real app screenshots',
      closeGallery: 'Close gallery',
      readMore: 'Read the full story',
      readLess: 'Collapse',
      galleryTabs: {
        dark: 'Battery (Dark)',
        light: 'Battery (Light)',
        hardware: 'Hardware',
        media: 'Media & Mic',
        settings: 'Settings',
      },
      paragraphs: [
        'Every mouse, keyboard, headset, or motherboard vendor wants its own giant app launching with Windows — packed with ads, mandatory accounts, and background services you never asked for.',
        'Vylt takes the opposite path: a clean, unobtrusive pure-Go Windows 11 utility built to nail the essentials right on your taskbar — real wireless battery levels, full media/mic/mixer controls with global hotkeys, and live CPU, RAM, GPU, VRAM & SSD telemetry.',
        'No subscriptions, no tracking, and open source on GitHub for anyone who wants to audit it.',
      ],
    },
    install: {
      eyebrow: 'FREE · NO SIGN-UP',
      h2Line1: 'Pick how you install.',
      h2Line2: 'Ready in seconds.',
      subtitle: 'No account, no subscription, no ads. Choose the direct installer or the Microsoft Store.',
      freePill: 'Free for personal use',
      standalone: {
        name: 'Direct Installer',
        tag: 'Download now',
        price: 'Free',
        priceSub: 'installs in seconds',
        desc: 'Download the installer, double-click, and you’re set — no administrator password required.',
        features: [
          'Quick 2-click install or portable single .exe',
          'In-app GitHub updates verified with SHA-256 checksums',
          'Optional 1-click signed PawnIO setup for desktop CPU temps',
          'Optional start with Windows whenever you want',
          'Clean uninstall directly from Windows Settings',
        ],
        ctaPrimary: 'Download installer (.msi) ↗',
        ctaSecondary: 'Or get portable version (.exe)',
      },
      store: {
        badge: 'Recommended',
        cornerPill: 'Windows 11',
        name: 'Microsoft Store',
        tag: 'Official Windows store',
        price: 'Free',
        priceSub: 'auto-updates',
        desc: 'Install through Microsoft’s official store with automatic background updates and zero network requests.',
        features: [
          'Automatic background updates handled by Windows',
          'Zero internet access — runs 100% offline on your PC',
          'Built-in Windows 11 StartupTask control',
          'Native x64 and ARM64 support for modern laptops',
          '1-click install and removal with zero leftovers',
        ],
        ctaPrimary: 'View store package on GitHub →',
        ctaNote: 'Switching from the direct installer? Uninstall it first in Windows Settings → Apps.',
      },
      trust: [
        {
          title: '100% offline and local',
          desc: 'Your devices, hardware sensors, and preferences stay strictly on your PC.',
        },
        {
          title: 'Open source to verify',
          desc: 'Anyone can inspect the full Go source code on GitHub for peace of mind.',
        },
        {
          title: 'Free for personal use',
          desc: 'No hidden paywalls, no ads, and no subscriptions.',
        },
      ],
    },
    faq: {
      h2Line1: 'Frequently asked',
      h2Line2: 'questions.',
      showAll: 'Show all questions',
      showLess: 'Show less',
      privacyStatement: 'Vylt runs 100% locally on your PC and collects zero data.',
      privacyLink: 'Read the privacy policy →',
      cta: 'Download Vylt ↗',
      items: [
        {
          q: 'Does Vylt replace G Hub, Razer Synapse, or vendor software?',
          a: 'For everyday battery tracking, yes! You only need to open your vendor software when changing DPI, macros, or lighting. The rest of the time you can disable them from startup and keep only Vylt running.',
        },
        {
          q: 'How does the Hardware Monitor work? Does it require admin rights?',
          a: 'CPU/RAM usage, GPU/VRAM (DXGI/PDH, NVIDIA NVML, AMD ADL), and GPU & NVMe/SATA SSD temperatures all work with zero admin. For desktop Ryzen/Intel CPU temps, Vylt reads automatically from HWiNFO64 (if open), ACPI sensors, or the optional signed PawnIO driver with 1-click setup in Settings (standalone).',
        },
        {
          q: 'Does Vylt record my microphone or log keystrokes for global hotkeys?',
          a: 'Never. Microphone controls only toggle mute, adjust endpoint gain, and switch default input via Windows Core Audio — zero audio is ever captured. Global hotkeys use Windows RegisterHotKey strictly for the exact shortcuts you configure.',
        },
        {
          q: 'Does Vylt impact gaming performance or steal focus?',
          a: 'No. Written in pure Go (~9 MB on disk, idle working-set trimming), it auto-hides in fullscreen apps, defers battery alerts in Game Mode, and shows a click-through OSD on hotkeys that never steals focus.',
        },
        {
          q: 'My mouse, headset, or keyboard was not detected. What should I do?',
          a: 'Open Vylt and click Export .md (or run --diag-md) to generate a sanitized diagnostics report ready to paste into a GitHub Issue. New HID drivers and models are added regularly.',
        },
        {
          q: 'What is the difference between the direct installer and the Microsoft Store?',
          a: 'All battery, media, mic, hardware, and hotkey features are identical. The Microsoft Store edition auto-updates via Windows and makes zero network requests. The standalone edition (.msi/.exe) adds SHA-256 verified self-updates and 1-click PawnIO setup.',
        },
        {
          q: 'I’m a power user — does Vylt support YASB, Rainmeter, or CLI integration?',
          a: 'Yes! Vylt continuously writes an atomic local status.json and provides CLI flags including --scan, --hw, --hw --json, --json, --text, --diag, and --diag-md. Full details are documented in the GitHub README.',
        },
      ],
    },
    banner: {
      h2Line1: 'Bring Vylt',
      h2Line2: 'to your taskbar',
      subtitle:
        'Peripheral batteries, media with mic & mixer, live hardware telemetry, and global hotkeys right on Windows 11 — free and lightweight.',
      btnMsi: 'Download for Windows 11',
      btnExe: 'Portable version',
      btnReleases: 'View on GitHub',
      trustNote: 'Free for personal use · ~9 MB · No account & zero telemetry',
    },
    footer: {
      tagline:
        'Minimalist wireless peripheral battery monitor, media/audio controller & hardware monitor for the Windows 11 taskbar.',
      supportLink: 'Need help? Open an issue on GitHub →',
      colProduct: 'PRODUCT',
      colResources: 'LINKS',
      colLegal: 'LEGAL',
      links: {
        features: 'Media, Mic & Mixer',
        hardware: 'Hardware & Hotkeys',
        playground: 'Try live',
        devices: 'Supported brands',
        download: 'Download',
        releases: 'GitHub Releases',
        reportDevice: 'Request a device',
        sourceCode: 'Source code on GitHub',
        privacy: 'Privacy Policy',
        license: 'License',
      },
      copyright: '© 2026 Vylt · Nathan Schiavon · Windows 11',
      backToTop: 'Back to top ↑',
      trademark:
        'Trademarks: all brand names and logos belong to their respective owners and are used solely to identify connected hardware peripherals.',
    },
  },
};
