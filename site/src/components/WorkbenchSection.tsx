import React, { useEffect, useMemo, useState } from 'react';
import {
  AudioLines,
  BellOff,
  BellRing,
  Check,
  CheckCircle2,
  CloudRain,
  Code2,
  Cpu,
  Disc3,
  Flame,
  Gamepad2,
  GitBranch,
  GitCommitHorizontal,
  GitPullRequest,
  HardDrive,
  Headphones,
  Keyboard,
  MemoryStick,
  Mic,
  MicOff,
  Minimize2,
  Monitor,
  Moon,
  Mouse,
  Music2,
  Pause,
  Play,
  Plus,
  RotateCcw,
  SkipBack,
  SkipForward,
  SlidersHorizontal,
  Speaker,
  Sun,
  Thermometer,
  Timer,
  Volume2,
  VolumeX,
  Zap,
} from 'lucide-react';
import { Translation } from '../i18n';
import { BentoBotMood, VyltMark } from './VyltMark';

interface WorkbenchSectionProps {
  t: Translation['workbench'];
}

type DeckMode = 'battery' | 'media' | 'hardware' | 'study';
type AudioPane = 'outputs' | 'inputs' | 'mixer';
type MetricKey = 'cpu' | 'ram' | 'gpu' | 'vram' | 'ssd';
type OsdKind = 'mic_muted' | 'mic_live' | 'output' | 'input' | 'media';
type StudyPresetId = 'classic' | 'deep' | 'sprint';
type StudyPhase = 'focus' | 'short_break' | 'long_break';
type AmbientSoundId = 'off' | 'brown' | 'pink' | 'rain';
type HeatmapMode = 'commits' | 'focus' | 'all';

interface StudyTask {
  id: string;
  title: string;
  done: boolean;
}

const STUDY_PRESETS: Record<StudyPresetId, { focusMin: number; shortMin: number; longMin: number }> = {
  classic: { focusMin: 25, shortMin: 5, longMin: 15 },
  deep: { focusMin: 50, shortMin: 10, longMin: 20 },
  sprint: { focusMin: 15, shortMin: 3, longMin: 10 },
};

const WEEK_HISTORY = [
  { day: 'S', mins: 50 },
  { day: 'T', mins: 75 },
  { day: 'Q', mins: 45 },
  { day: 'Q', mins: 100 },
  { day: 'S', mins: 60 },
  { day: 'S', mins: 85 },
];

const GITHUB_28D_HISTORY = [
  1, 2, 0, 3, 2, 1, 0,
  2, 4, 3, 1, 2, 0, 1,
  3, 2, 4, 3, 1, 2, 0,
  2, 3, 1, 4, 2, 3,
];

const GITHUB_28D_COMMIT_COUNTS = [
  1, 3, 0, 6, 4, 2, 0,
  3, 8, 5, 1, 4, 0, 2,
  6, 3, 9, 5, 2, 3, 0,
  4, 6, 1, 8, 3, 5,
];

const GITHUB_28D_FOCUS_MINS = [
  25, 50, 50, 75, 0, 25, 0,
  50, 100, 75, 25, 50, 50, 0,
  75, 50, 125, 75, 0, 50, 25,
  50, 75, 25, 100, 50, 75,
];

function focusMinutesToLevel(mins: number): number {
  if (mins <= 0) return 0;
  if (mins <= 25) return 1;
  if (mins <= 50) return 2;
  if (mins <= 75) return 3;
  return 4;
}

function formatTimer(totalSec: number): string {
  const safe = Math.max(0, totalSec);
  const mins = Math.floor(safe / 60);
  const secs = safe % 60;
  return `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`;
}

const SESSIONS = [
  { id: 'spotify' as const, label: 'Spotify', track: 'Midnight City', artist: "M83 · Hurry Up, We're Dreaming", cur: '1:42', dur: '4:03' },
  { id: 'chrome' as const, label: 'Chrome', track: 'Synthwave Radio — Lofi Beats', artist: 'YouTube · Live Stream', cur: '12:08', dur: 'LIVE' },
];

const OUTPUTS = [
  { id: 'hs', name: 'MCHOSE V9 PRO', sub: '2.4 GHz · 82%', icon: Headphones, batt: '82%' },
  { id: 'mon', name: 'LG UltraGear DP', sub: 'HDMI / DisplayPort', icon: Monitor, batt: null },
  { id: 'spk', name: 'Edifier MR4 Studio', sub: 'Realtek Line Out', icon: Speaker, batt: null },
];

const INPUTS = [
  { id: 'fifine', name: 'Fifine K688 USB', sub: 'USB Dynamic · Default' },
  { id: 'hsmic', name: 'MCHOSE V9 PRO Mic', sub: '2.4 GHz Wireless' },
];

const HW_IDLE = {
  cpuPct: 9, cpuTemp: 45, cpuSub: '4650 MHz · 16T',
  ramPct: 55, ramSub: '17.4 / 32 GB',
  gpuPct: 3, gpuTemp: 47, gpuMeta: '42 W · 1840 MHz',
  vramPct: 26, vramSub: '3.9 / 16 GB',
  ssd1: 44, ssd2: 39,
};

const HW_GAMING = {
  cpuPct: 64, cpuTemp: 82, cpuSub: '5150 MHz · 16T',
  ramPct: 78, ramSub: '25.0 / 32 GB',
  gpuPct: 96, gpuTemp: 74, gpuMeta: '248 W · 2430 MHz',
  vramPct: 79, vramSub: '12.6 / 16 GB',
  ssd1: 66, ssd2: 52,
};

export const WorkbenchSection: React.FC<WorkbenchSectionProps> = ({ t }) => {
  const [deck, setDeck] = useState<DeckMode>('battery');

  // Battery & Bento-Bot state
  const [simTheme, setSimTheme] = useState<'dark' | 'light'>('dark');
  const [compactBar, setCompactBar] = useState(false);
  const [gameMode, setGameMode] = useState(false);
  const [mousePct, setMousePct] = useState(35);
  const [isCharging, setIsCharging] = useState(false);

  // Media & Mixer state
  const [sessionId, setSessionId] = useState<'spotify' | 'chrome'>('spotify');
  const [playing, setPlaying] = useState(true);
  const [vinylMode, setVinylMode] = useState(true);
  const [masterVol, setMasterVol] = useState(74);
  const [audioPane, setAudioPane] = useState<AudioPane>('mixer');
  const [outIdx, setOutIdx] = useState(0);
  const [inIdx, setInIdx] = useState(0);
  const [micMuted, setMicMuted] = useState(false);
  const [micGain, setMicGain] = useState(84);
  const [appVols, setAppVols] = useState([
    { id: 'spotify', name: 'Spotify', val: 85, active: true },
    { id: 'discord', name: 'Discord', val: 65, active: true },
    { id: 'chrome', name: 'Chrome', val: 50, active: true },
    { id: 'valorant', name: 'VALORANT', val: 72, active: false },
  ]);

  // Hardware & OSD state
  const [gaming, setGaming] = useState(false);
  const [showTemps, setShowTemps] = useState(true);
  const [hwCompact, setHwCompact] = useState(false);
  const [metrics, setMetrics] = useState<Record<MetricKey, boolean>>({
    cpu: true, ram: true, gpu: true, vram: true, ssd: true,
  });
  const [osd, setOsd] = useState<{ kind: OsdKind; seq: number }>({ kind: 'mic_live', seq: 0 });

  // Pomodoro & Study Hub state
  const [studyPreset, setStudyPreset] = useState<StudyPresetId>('classic');
  const [studyPhase, setStudyPhase] = useState<StudyPhase>('focus');
  const [studyRunning, setStudyRunning] = useState(false);
  const [studyTotalSec, setStudyTotalSec] = useState(25 * 60);
  const [studyRemainingSec, setStudyRemainingSec] = useState(25 * 60);
  const [studyCycle, setStudyCycle] = useState(3);
  const [completedBlocks, setCompletedBlocks] = useState(3);
  const [todayFocusMin, setTodayFocusMin] = useState(75);
  const [studyDnd, setStudyDnd] = useState(true);
  const [studyTasks, setStudyTasks] = useState<StudyTask[]>(() => [
    { id: 't1', title: t.study.defaultTasks[0], done: false },
    { id: 't2', title: t.study.defaultTasks[1], done: false },
    { id: 't3', title: t.study.defaultTasks[2], done: true },
  ]);
  const [activeTaskId, setActiveTaskId] = useState('t1');
  const [newTaskTitle, setNewTaskTitle] = useState('');
  const [commitsToday, setCommitsToday] = useState(4);
  const [devMode, setDevMode] = useState(true);
  const [heatmapMode, setHeatmapMode] = useState<HeatmapMode>('all');
  const [prImported, setPrImported] = useState(false);
  const [ambientSound, setAmbientSound] = useState<AmbientSoundId>('brown');
  const [hoveredHeatmapIdx, setHoveredHeatmapIdx] = useState<number | null>(null);

  useEffect(() => {
    setStudyTasks((prev) =>
      prev.map((item) => {
        if (item.id === 't1') return { ...item, title: t.study.defaultTasks[0] };
        if (item.id === 't2') return { ...item, title: t.study.defaultTasks[1] };
        if (item.id === 't3') return { ...item, title: t.study.defaultTasks[2] };
        return item;
      }),
    );
  }, [t.study.defaultTasks]);

  const advanceStudyPhase = (countedAsDone: boolean) => {
    const presetCfg = STUDY_PRESETS[studyPreset];
    if (studyPhase === 'focus') {
      if (countedAsDone) {
        setCompletedBlocks((b) => b + 1);
        setTodayFocusMin((m) => m + presetCfg.focusMin);
      }
      const nextPhase: StudyPhase = studyCycle >= 4 ? 'long_break' : 'short_break';
      const nextSecs = (nextPhase === 'long_break' ? presetCfg.longMin : presetCfg.shortMin) * 60;
      setStudyPhase(nextPhase);
      setStudyTotalSec(nextSecs);
      setStudyRemainingSec(nextSecs);
    } else {
      const nextSecs = presetCfg.focusMin * 60;
      setStudyPhase('focus');
      setStudyCycle((c) => (c >= 4 ? 1 : c + 1));
      setStudyTotalSec(nextSecs);
      setStudyRemainingSec(nextSecs);
    }
  };

  useEffect(() => {
    if (!studyRunning) return;
    const id = window.setInterval(() => {
      setStudyRemainingSec((prev) => {
        if (prev <= 1) {
          advanceStudyPhase(true);
          return 0;
        }
        return prev - 1;
      });
    }, 1000);
    return () => window.clearInterval(id);
  }, [studyRunning, studyPhase, studyPreset, studyCycle]);

  const selectStudyPreset = (preset: StudyPresetId) => {
    const secs = STUDY_PRESETS[preset].focusMin * 60;
    setStudyPreset(preset);
    setStudyPhase('focus');
    setStudyRunning(false);
    setStudyTotalSec(secs);
    setStudyRemainingSec(secs);
  };

  const resetStudyTimer = () => {
    const cfg = STUDY_PRESETS[studyPreset];
    const secs =
      (studyPhase === 'focus'
        ? cfg.focusMin
        : studyPhase === 'short_break'
          ? cfg.shortMin
          : cfg.longMin) * 60;
    setStudyRunning(false);
    setStudyTotalSec(secs);
    setStudyRemainingSec(secs);
  };

  const extendStudyTimer = () => {
    setStudyTotalSec((prev) => prev + 5 * 60);
    setStudyRemainingSec((prev) => prev + 5 * 60);
  };

  const addStudyTask = (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = newTaskTitle.trim();
    if (!trimmed) return;
    const id = `t-${Date.now()}`;
    setStudyTasks((prev) => [{ id, title: trimmed, done: false }, ...prev]);
    setActiveTaskId(id);
    setNewTaskTitle('');
  };

  const toggleStudyTask = (id: string) => {
    setStudyTasks((prev) => prev.map((task) => (task.id === id ? { ...task, done: !task.done } : task)));
  };

  const importSamplePr = () => {
    if (prImported) return;
    const id = 't-pr42';
    setStudyTasks((prev) => [{ id, title: t.study.devContextPrTask, done: false }, ...prev]);
    setActiveTaskId(id);
    setPrImported(true);
  };

  const githubTodayCommitLevel = Math.min(4, Math.max(0, Math.ceil(commitsToday / 2)));
  const githubTodayFocusLevel = focusMinutesToLevel(todayFocusMin);
  const githubPastDates = useMemo(() => {
    const now = new Date();
    return GITHUB_28D_HISTORY.map((_, idx) => {
      const d = new Date(now);
      d.setDate(now.getDate() - (GITHUB_28D_HISTORY.length - idx));
      const dd = String(d.getDate()).padStart(2, '0');
      const mm = String(d.getMonth() + 1).padStart(2, '0');
      return `${dd}/${mm}`;
    });
  }, []);
  const githubHeatmapDays = [
    ...GITHUB_28D_HISTORY.map((commitLevel, idx) => {
      const focusMins = GITHUB_28D_FOCUS_MINS[idx];
      return {
        commitLevel,
        focusLevel: focusMinutesToLevel(focusMins),
        commits: GITHUB_28D_COMMIT_COUNTS[idx],
        focusMins,
        dateLabel: githubPastDates[idx],
        isToday: false,
      };
    }),
    {
      commitLevel: githubTodayCommitLevel,
      focusLevel: githubTodayFocusLevel,
      commits: commitsToday,
      focusMins: todayFocusMin,
      dateLabel: t.study.githubToday,
      isToday: true,
    },
  ];

  const activeTask = studyTasks.find((task) => task.id === activeTaskId) ?? studyTasks[0];
  const studyPhaseLabel =
    studyPhase === 'focus'
      ? t.study.phaseFocus
      : studyPhase === 'short_break'
        ? t.study.phaseShortBreak
        : t.study.phaseLongBreak;
  const studyProgress = studyTotalSec > 0 ? Math.min(1, Math.max(0, 1 - studyRemainingSec / studyTotalSec)) : 0;
  const goalPct = Math.min(100, Math.round((completedBlocks / 4) * 100));

  // Derived battery values
  const mood: Exclude<BentoBotMood, 'media' | 'focus'> = gameMode
    ? 'game'
    : isCharging
      ? 'charging'
      : mousePct <= 10
        ? 'critical'
        : mousePct <= 20
          ? 'low'
          : mousePct === 100
            ? 'full'
            : 'idle';

  const moodText = t.battery.moods[mood];
  const battTone = isCharging
    ? 'cyan'
    : mousePct <= 10
      ? 'coral'
      : mousePct <= 25
        ? 'amber'
        : mousePct === 100
          ? 'emerald'
          : 'cyan';

  const etaText = isCharging
    ? t.battery.etaCharging
    : mousePct <= 10
      ? t.battery.etaCritical
      : mousePct <= 25
        ? t.battery.etaLow
        : mousePct === 100
          ? t.battery.etaFull
          : t.battery.etaNormal;

  const activeSession = SESSIONS.find((s) => s.id === sessionId) ?? SESSIONS[0];
  const currentOut = OUTPUTS[outIdx];
  const OutIcon = currentOut.icon;
  const hw = gaming ? HW_GAMING : HW_IDLE;

  const toggleMetric = (k: MetricKey) => {
    setMetrics((prev) => {
      const next = { ...prev, [k]: !prev[k] };
      return Object.values(next).some(Boolean) ? next : prev;
    });
  };

  const triggerHotkey = (id: 'mic_mute' | 'cycle_output' | 'cycle_input' | 'open_media') => {
    if (id === 'mic_mute') {
      const next = !micMuted;
      setMicMuted(next);
      setOsd((p) => ({ kind: next ? 'mic_muted' : 'mic_live', seq: p.seq + 1 }));
    } else if (id === 'cycle_output') {
      setOutIdx((p) => (p + 1) % OUTPUTS.length);
      setOsd((p) => ({ kind: 'output', seq: p.seq + 1 }));
    } else if (id === 'cycle_input') {
      setInIdx((p) => (p + 1) % INPUTS.length);
      setOsd((p) => ({ kind: 'input', seq: p.seq + 1 }));
    } else {
      setOsd((p) => ({ kind: 'media', seq: p.seq + 1 }));
    }
  };

  const osdView = (() => {
    const ActiveOutIcon = OUTPUTS[outIdx].icon;
    switch (osd.kind) {
      case 'mic_muted':
        return { title: t.hardware.osdMicMuted, sub: INPUTS[inIdx].name, badge: 'Ctrl+Alt+M', icon: <MicOff size={15} /> };
      case 'mic_live':
        return { title: t.hardware.osdMicLive, sub: INPUTS[inIdx].name, badge: 'Ctrl+Alt+M', icon: <Mic size={15} /> };
      case 'output':
        return { title: OUTPUTS[outIdx].name, sub: t.hardware.osdOutput, badge: OUTPUTS[outIdx].batt ?? 'Line Out', icon: <ActiveOutIcon size={15} /> };
      case 'input':
        return { title: INPUTS[inIdx].name, sub: t.hardware.osdInput, badge: 'Input', icon: <Mic size={15} /> };
      case 'media':
        return { title: t.hardware.osdMedia, sub: t.hardware.osdMediaSub, badge: 'Ctrl+Alt+P', icon: <Music2 size={15} /> };
    }
  })();

  const compactHasPrimary = metrics.cpu || metrics.ram || metrics.gpu;

  return (
    <section id="bancada" className="band-dark">
      <div className="wrap">
        <div className="bench-header">
          <div>
            <div className="section-eyebrow">{t.kicker}</div>
            <h2 className="section-h2">
              {t.titleBefore} <em>{t.titleItalic}</em>
            </h2>
            <p className="section-lead">{t.subtitle}</p>
          </div>

          {/* Physical-feeling Mode Selector */}
          <div className="deck-switcher" role="tablist" aria-label={t.ariaModules}>
            {(['battery', 'media', 'hardware', 'study'] as DeckMode[]).map((mode, idx) => (
              <button
                key={mode}
                type="button"
                role="tab"
                aria-selected={deck === mode}
                className={`deck-tab ${deck === mode ? 'is-active' : ''}`}
                onClick={() => setDeck(mode)}
              >
                <span className="deck-tab-num">0{idx + 1}</span>
                <span>{t.tabs[mode]}</span>
              </button>
            ))}
          </div>
        </div>

        {/* Tactile Hardware Control Deck */}
        <div className="hardware-deck">
          {deck === 'battery' && (
            <div className="deck-body deck-body--split">
              {/* Left Control Console */}
              <div className="deck-controls">
                <div className="oled-well">
                  <div className="oled-top">
                    <span>{t.battery.botLabel}</span>
                    <span className={`oled-status oled-status--${battTone}`}>{etaText}</span>
                  </div>
                  <div className="oled-bot-row">
                    <VyltMark size={64} mood={mood} />
                    <div>
                      <div className="oled-pct">{mousePct}%{isCharging ? ' ⚡' : ''}</div>
                      <div className="oled-mood">{moodText}</div>
                    </div>
                  </div>
                </div>

                <div className="ctrl-group">
                  <div className="ctrl-row-head">
                    <label htmlFor="batt-range">{t.battery.sliderLabel}</label>
                    <strong>{mousePct}%</strong>
                  </div>
                  <input
                    id="batt-range"
                    type="range"
                    min={5}
                    max={100}
                    value={mousePct}
                    onChange={(e) => {
                      setIsCharging(false);
                      setMousePct(Number(e.target.value));
                    }}
                    className="tactile-slider"
                  />
                  <div className="preset-strip">
                    {[
                      { pct: 5, chg: false, label: t.battery.presets.critical },
                      { pct: 15, chg: false, label: t.battery.presets.low },
                      { pct: 35, chg: false, label: t.battery.presets.normal },
                      { pct: 82, chg: true, label: t.battery.presets.charging },
                      { pct: 100, chg: false, label: t.battery.presets.full },
                    ].map((p) => (
                      <button
                        key={p.label}
                        type="button"
                        className={mousePct === p.pct && isCharging === p.chg ? 'is-on' : ''}
                        onClick={() => {
                          setMousePct(p.pct);
                          setIsCharging(p.chg);
                        }}
                      >
                        {p.label}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="switch-grid">
                  <div className="switch-cell">
                    <span>{t.battery.themeLabel}</span>
                    <div className="seg-pair">
                      <button type="button" className={simTheme === 'dark' ? 'is-on' : ''} onClick={() => setSimTheme('dark')}>
                        <Moon size={12} aria-hidden="true" /> {t.battery.themeDark}
                      </button>
                      <button type="button" className={simTheme === 'light' ? 'is-on' : ''} onClick={() => setSimTheme('light')}>
                        <Sun size={12} aria-hidden="true" /> {t.battery.themeLight}
                      </button>
                    </div>
                  </div>

                  <div className="switch-cell">
                    <span>{t.battery.barLabel}</span>
                    <div className="seg-pair">
                      <button type="button" className={!compactBar ? 'is-on' : ''} onClick={() => setCompactBar(false)}>
                        {t.battery.barAll}
                      </button>
                      <button type="button" className={compactBar ? 'is-on' : ''} onClick={() => setCompactBar(true)}>
                        <Minimize2 size={11} aria-hidden="true" /> {t.battery.barCompact}
                      </button>
                    </div>
                  </div>

                  <div className="switch-cell">
                    <span>{t.battery.gameLabel}</span>
                    <button
                      type="button"
                      className={`game-switch ${gameMode ? 'is-on' : ''}`}
                      onClick={() => setGameMode((v) => !v)}
                    >
                      <BellOff size={12} aria-hidden="true" />
                      <span>{gameMode ? t.battery.gameOn : t.battery.gameOff}</span>
                    </button>
                  </div>
                </div>

                {mousePct <= 20 && !isCharging && (
                  <div className={`alert-strip ${gameMode ? 'is-held' : 'is-fired'}`}>
                    {gameMode ? <BellOff size={14} aria-hidden="true" /> : <BellRing size={14} aria-hidden="true" />}
                    <span>{gameMode ? t.battery.toastHeld : t.battery.toastSent}</span>
                  </div>
                )}
              </div>

              {/* Right Live OS Preview */}
              <div className={`deck-stage ${simTheme === 'light' ? 'is-light' : ''}`}>
                <div className={`mini-flyout ${simTheme === 'light' ? 'is-light' : ''}`}>
                  <div className="mf-head">
                    <span className="mf-brand"><VyltMark size={18} mood={mood} /> Vylt</span>
                    <span className="mf-count">4/5</span>
                  </div>

                  <div className="mf-hero">
                    <div className="mf-hero-top">
                      <span><Mouse size={12} aria-hidden="true" /> {t.battery.lowestBattery}</span>
                      <span className="mf-chip">ATK</span>
                    </div>
                    <div className="mf-hero-val">
                      <strong>{mousePct}%{isCharging ? ' ⚡' : ''}</strong>
                      <span>ATK / Compx Wireless</span>
                    </div>
                    <div className="mf-bar">
                      <span className={`mf-fill mf-fill--${battTone}`} style={{ width: `${mousePct}%` }} />
                    </div>
                  </div>

                  <div className="mf-grid">
                    <div className="mf-tile">
                      <div className="mf-tile-top">
                        <Headphones size={13} aria-hidden="true" />
                        <strong>82%</strong>
                      </div>
                      <div className="mf-tile-name">MCHOSE V9 PRO</div>
                      <div className="mf-bar"><span className="mf-fill mf-fill--cyan" style={{ width: '82%' }} /></div>
                    </div>
                    <div className="mf-tile">
                      <div className="mf-tile-top">
                        <Keyboard size={13} aria-hidden="true" />
                        <strong>100%</strong>
                      </div>
                      <div className="mf-tile-name">Keychron Q1 Max</div>
                      <div className="mf-bar"><span className="mf-fill mf-fill--emerald" style={{ width: '100%' }} /></div>
                    </div>
                  </div>
                </div>

                <div className="deck-tb-wrap">
                  <span className="deck-tb-cap">{t.battery.taskbarLabel}</span>
                  <div className={`deck-tb ${simTheme === 'light' ? 'is-light' : ''}`}>
                    <VyltMark size={15} mood={mood} />
                    <span className="tb-sep" aria-hidden="true" />
                    {compactBar ? (
                      <span className={`tb-val tb-val--${battTone}`}>
                        <Mouse size={12} aria-hidden="true" /> {mousePct}%
                      </span>
                    ) : (
                      <>
                        <span className={`tb-val tb-val--${battTone}`}><Mouse size={12} aria-hidden="true" /> {mousePct}%</span>
                        <span className="tb-val tb-val--cyan"><Headphones size={12} aria-hidden="true" /> 82% <Zap size={9} aria-hidden="true" /></span>
                        <span className="tb-val tb-val--emerald"><Keyboard size={12} aria-hidden="true" /> 100% <Check size={10} aria-hidden="true" /></span>
                        <span className="tb-val"><Gamepad2 size={12} aria-hidden="true" /> 65%</span>
                      </>
                    )}
                  </div>
                </div>
              </div>
            </div>
          )}

          {deck === 'media' && (
            <div className="deck-body deck-body--split">
              {/* Left: Now Playing + Vinyl Spin */}
              <div className="deck-controls">
                <div className="ctrl-row-head">
                  <span>{t.media.sessionLabel}</span>
                  <div className="seg-pair">
                    {SESSIONS.map((s) => (
                      <button
                        key={s.id}
                        type="button"
                        className={sessionId === s.id ? 'is-on' : ''}
                        onClick={() => setSessionId(s.id)}
                      >
                        {s.label}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="vinyl-panel">
                  <div className="vinyl-row">
                    {vinylMode ? (
                      <div className={`vinyl-unit ${playing ? 'is-spinning' : ''}`}>
                        <div className="vinyl-platter">
                          <div className="vinyl-ring" />
                          <div className="vinyl-core" />
                        </div>
                        <span className={`vinyl-stylus ${playing ? 'is-engaged' : ''}`} aria-hidden="true" />
                      </div>
                    ) : (
                      <div className="cover-box" aria-hidden="true" />
                    )}

                    <div className="vinyl-meta">
                      <div className="vinyl-tags">
                        <span className="oled-pill">{t.media.nowPlaying}</span>
                        <button
                          type="button"
                          className={`vinyl-switch ${vinylMode ? 'is-on' : ''}`}
                          onClick={() => setVinylMode((v) => !v)}
                        >
                          <Disc3 size={12} aria-hidden="true" /> {vinylMode ? t.media.vinylOn : t.media.vinylOff}
                        </button>
                      </div>
                      <h3>{activeSession.track}</h3>
                      <p>{activeSession.artist}</p>
                    </div>
                  </div>

                  <div className="vinyl-transport">
                    <button
                      type="button"
                      className="tr-btn"
                      aria-label={t.media.ariaPrevious}
                      onClick={() => setSessionId(sessionId === 'spotify' ? 'chrome' : 'spotify')}
                    >
                      <SkipBack size={16} />
                    </button>
                    <button
                      type="button"
                      className="tr-play"
                      aria-label={playing ? t.media.ariaPause : t.media.ariaPlay}
                      onClick={() => setPlaying((p) => !p)}
                    >
                      {playing ? <Pause size={17} /> : <Play size={17} />}
                    </button>
                    <button
                      type="button"
                      className="tr-btn"
                      aria-label={t.media.ariaNext}
                      onClick={() => setSessionId(sessionId === 'spotify' ? 'chrome' : 'spotify')}
                    >
                      <SkipForward size={16} />
                    </button>
                    <span className="tr-time">{activeSession.cur} / {activeSession.dur}</span>
                  </div>
                </div>
              </div>

              {/* Right: Core Audio Output, Mic & Per-App Mixer */}
              <div className="deck-stage deck-stage--audio">
                <div className="audio-surface">
                  <div className="audio-top-row">
                    <div className="audio-dev">
                      <span className="audio-ico"><OutIcon size={15} aria-hidden="true" /></span>
                      <div>
                        <strong>{currentOut.name}</strong>
                        <span>{currentOut.sub}</span>
                      </div>
                    </div>
                    <button
                      type="button"
                      className={`mic-toggle ${micMuted ? 'is-muted' : ''}`}
                      onClick={() => setMicMuted((v) => !v)}
                      aria-label={micMuted ? t.media.micMuted : t.media.micLive}
                    >
                      {micMuted ? <MicOff size={14} /> : <Mic size={14} />}
                    </button>
                  </div>

                  <div className="audio-vol-row">
                    <Volume2 size={14} aria-hidden="true" />
                    <input
                      type="range"
                      min={0}
                      max={100}
                      value={masterVol}
                      onChange={(e) => setMasterVol(Number(e.target.value))}
                      className="tactile-slider"
                      aria-label={t.media.masterVol}
                    />
                    <span>{masterVol}%</span>
                  </div>

                  <div className="audio-pane-tabs">
                    <button type="button" className={audioPane === 'outputs' ? 'is-on' : ''} onClick={() => setAudioPane('outputs')}>
                      <Headphones size={12} aria-hidden="true" /> {t.media.outputs}
                    </button>
                    <button type="button" className={audioPane === 'inputs' ? 'is-on' : ''} onClick={() => setAudioPane('inputs')}>
                      {micMuted ? <MicOff size={12} aria-hidden="true" /> : <Mic size={12} aria-hidden="true" />} {t.media.mic}
                    </button>
                    <button type="button" className={audioPane === 'mixer' ? 'is-on' : ''} onClick={() => setAudioPane('mixer')}>
                      <SlidersHorizontal size={12} aria-hidden="true" /> {t.media.mixer}
                    </button>
                  </div>

                  {audioPane === 'mixer' && (
                    <div className="audio-mixer-rows">
                      {appVols.map((app) => (
                        <div key={app.id} className="am-row">
                          <div className="am-head">
                            <span>
                              <i className={`am-dot ${app.active ? 'is-live' : ''}`} />
                              {app.name}
                            </span>
                            <strong>{app.val}%</strong>
                          </div>
                          <input
                            type="range"
                            min={0}
                            max={100}
                            value={app.val}
                            onChange={(e) => {
                              const v = Number(e.target.value);
                              setAppVols((prev) => prev.map((a) => (a.id === app.id ? { ...a, val: v } : a)));
                            }}
                            className="tactile-slider"
                            aria-label={`${app.name} volume`}
                          />
                        </div>
                      ))}
                    </div>
                  )}

                  {audioPane === 'outputs' && (
                    <div className="audio-choice-list">
                      {OUTPUTS.map((o, idx) => (
                        <button
                          key={o.id}
                          type="button"
                          className={`ac-item ${idx === outIdx ? 'is-on' : ''}`}
                          onClick={() => setOutIdx(idx)}
                        >
                          <div>
                            <strong>{o.name}</strong>
                            <span>{o.sub}</span>
                          </div>
                          {idx === outIdx && <span className="led-dot" />}
                        </button>
                      ))}
                    </div>
                  )}

                  {audioPane === 'inputs' && (
                    <div className="audio-choice-list">
                      <div className="am-row">
                        <div className="am-head">
                          <span>{micMuted ? t.media.micMuted : t.media.micGain}</span>
                          <strong>{micMuted ? '0%' : `${micGain}%`}</strong>
                        </div>
                        <input
                          type="range"
                          min={0}
                          max={100}
                          value={micMuted ? 0 : micGain}
                          onChange={(e) => {
                            setMicMuted(false);
                            setMicGain(Number(e.target.value));
                          }}
                          className="tactile-slider"
                          aria-label={t.media.micGain}
                        />
                      </div>
                      {INPUTS.map((inp, idx) => (
                        <button
                          key={inp.id}
                          type="button"
                          className={`ac-item ${idx === inIdx ? 'is-on' : ''}`}
                          onClick={() => setInIdx(idx)}
                        >
                          <div>
                            <strong>{inp.name}</strong>
                            <span>{inp.sub}</span>
                          </div>
                          {idx === inIdx && <span className="led-dot" />}
                        </button>
                      ))}
                    </div>
                  )}
                </div>
              </div>
            </div>
          )}

          {deck === 'hardware' && (
            <div className="deck-body deck-body--split">
              {/* Left: Hardware Island & Telemetry */}
              <div className="deck-controls">
                <div className="ctrl-row-head">
                  <span>{t.hardware.workloadLabel}</span>
                  <div className="seg-pair">
                    <button type="button" className={!gaming ? 'is-on' : ''} onClick={() => setGaming(false)}>
                      {t.hardware.idle}
                    </button>
                    <button type="button" className={gaming ? 'is-on' : ''} onClick={() => setGaming(true)}>
                      {t.hardware.gaming}
                    </button>
                  </div>
                </div>

                <div className="preset-strip">
                  {(['cpu', 'ram', 'gpu', 'vram', 'ssd'] as MetricKey[]).map((k) => (
                    <button
                      key={k}
                      type="button"
                      className={metrics[k] ? 'is-on' : ''}
                      onClick={() => toggleMetric(k)}
                    >
                      {k.toUpperCase()}
                    </button>
                  ))}
                  <button type="button" className={showTemps ? 'is-on' : ''} onClick={() => setShowTemps((v) => !v)}>
                    <Thermometer size={11} aria-hidden="true" /> {t.hardware.temps}
                  </button>
                  <button type="button" className={hwCompact ? 'is-on' : ''} onClick={() => setHwCompact((v) => !v)}>
                    {t.hardware.compact}
                  </button>
                </div>

                <div className="hw-oled-grid">
                  <div className={`hw-oled-cell ${!metrics.cpu ? 'is-dim' : ''}`}>
                    <div className="hw-c-top">
                      <span><Cpu size={12} aria-hidden="true" /> CPU</span>
                      {showTemps && <b className={hw.cpuTemp >= 80 ? 'is-warm' : ''}>{hw.cpuTemp}°C</b>}
                    </div>
                    <strong>{hw.cpuPct}%</strong>
                    <em>{hw.cpuSub}</em>
                  </div>

                  <div className={`hw-oled-cell ${!metrics.ram ? 'is-dim' : ''}`}>
                    <div className="hw-c-top">
                      <span><MemoryStick size={12} aria-hidden="true" /> RAM</span>
                      <b>DDR5</b>
                    </div>
                    <strong>{hw.ramPct}%</strong>
                    <em>{hw.ramSub}</em>
                  </div>

                  <div className={`hw-oled-cell hw-oled-cell--wide ${!metrics.gpu && !metrics.vram ? 'is-dim' : ''}`}>
                    <div className="hw-c-top">
                      <span><Monitor size={12} aria-hidden="true" /> AMD Radeon RX 7800 XT</span>
                      {showTemps && <b>{hw.gpuTemp}°C</b>}
                    </div>
                    <div className="hw-gpu-line">
                      <span className={!metrics.gpu ? 'is-dim' : ''}>GPU <strong>{hw.gpuPct}%</strong></span>
                      <span className={!metrics.vram ? 'is-dim' : ''}>VRAM <strong>{hw.vramSub}</strong></span>
                      <em>{hw.gpuMeta}</em>
                    </div>
                  </div>

                  <div className={`hw-oled-cell hw-oled-cell--wide ${!metrics.ssd ? 'is-dim' : ''}`}>
                    <div className="hw-c-top">
                      <span><HardDrive size={12} aria-hidden="true" /> {t.hardware.storage}</span>
                      <b>NVMe</b>
                    </div>
                    <div className="hw-gpu-line">
                      <span>SN850X 2TB <strong className={hw.ssd1 >= 65 ? 'is-warm' : ''}>{hw.ssd1}°C</strong></span>
                      <span>980 PRO 1TB <strong>{hw.ssd2}°C</strong></span>
                    </div>
                  </div>
                </div>

                <div className="deck-tb">
                  {metrics.cpu && (
                    <span className="tb-val tb-val--cyan">
                      <Cpu size={12} aria-hidden="true" /> {hw.cpuPct}% {showTemps && `${hw.cpuTemp}°C`}
                    </span>
                  )}
                  {metrics.ram && <span className="tb-val"><MemoryStick size={12} aria-hidden="true" /> {hw.ramPct}%</span>}
                  {metrics.gpu && (
                    <span className="tb-val tb-val--emerald">
                      <Monitor size={12} aria-hidden="true" /> {hw.gpuPct}% {showTemps && `${hw.gpuTemp}°C`}
                    </span>
                  )}
                  {(!hwCompact || !compactHasPrimary) && metrics.vram && <span className="tb-val">VRAM {hw.vramPct}%</span>}
                  {(!hwCompact || !compactHasPrimary) && metrics.ssd && <span className="tb-val tb-val--amber">SSD {hw.ssd1}°C</span>}
                </div>
              </div>

              {/* Right: Global Hotkeys & Floating OSD */}
              <div className="deck-stage deck-stage--audio">
                <div className="audio-surface">
                  <div className="hk-head">
                    <Keyboard size={15} aria-hidden="true" />
                    <strong>{t.hardware.hotkeysTitle}</strong>
                  </div>
                  <p className="hk-hint">{t.hardware.hotkeysHint}</p>

                  <div className="hk-list">
                    {t.hardware.hotkeys.map((hk) => (
                      <button
                        key={hk.id}
                        type="button"
                        className={`hk-row ${hk.id === 'mic_mute' && micMuted ? 'is-muted' : ''}`}
                        onClick={() => triggerHotkey(hk.id)}
                      >
                        <span>{hk.label}</span>
                        <kbd>{hk.combo}</kbd>
                      </button>
                    ))}
                  </div>

                  <div className="osd-zone">
                    <span className="osd-label">{t.hardware.osdCaption}</span>
                    <div key={osd.seq} className={`osd-chip osd-chip--${osd.kind}`} role="status" aria-live="polite">
                      <span className="osd-chip-ico">{osdView.icon}</span>
                      <div className="osd-chip-copy">
                        <strong>{osdView.title}</strong>
                        <span>{osdView.sub}</span>
                      </div>
                      <span className="osd-chip-tag">{osdView.badge}</span>
                    </div>
                    <p className="osd-foot">{t.hardware.sensorNote}</p>
                  </div>
                </div>
              </div>
            </div>
          )}

          {deck === 'study' && (
            <div className="deck-body deck-body--split">
              {/* Left: Pomodoro Controls, Presets, Study Checklist & DND */}
              <div className="deck-controls">
                <div className="ctrl-row-head">
                  <span>{t.study.presetLabel}</span>
                  <span className="oled-pill oled-pill--violet">{studyPhaseLabel} · #{studyCycle}/4</span>
                </div>

                <div className="preset-strip">
                  {(['classic', 'deep', 'sprint'] as StudyPresetId[]).map((preset) => (
                    <button
                      key={preset}
                      type="button"
                      className={studyPreset === preset ? 'is-on' : ''}
                      onClick={() => selectStudyPreset(preset)}
                    >
                      {t.study.presets[preset]}
                    </button>
                  ))}
                </div>

                <div className="study-timer-panel">
                  <div className="study-clock-big">{formatTimer(studyRemainingSec)}</div>
                  <div className="study-actions">
                    <button
                      type="button"
                      className="study-btn-primary"
                      onClick={() => setStudyRunning((r) => !r)}
                    >
                      {studyRunning ? <Pause size={15} aria-hidden="true" /> : <Play size={15} aria-hidden="true" />}
                      <span>{studyRunning ? t.study.pause : t.study.play}</span>
                    </button>
                    <button type="button" className="study-btn" onClick={resetStudyTimer} title={t.study.reset}>
                      <RotateCcw size={14} aria-hidden="true" />
                      <span>{t.study.reset}</span>
                    </button>
                    <button
                      type="button"
                      className="study-btn"
                      onClick={() => advanceStudyPhase(false)}
                      title={t.study.skip}
                    >
                      <SkipForward size={14} aria-hidden="true" />
                      <span>{t.study.skip}</span>
                    </button>
                    <button type="button" className="study-btn" onClick={extendStudyTimer}>
                      <span>{t.study.plusFive}</span>
                    </button>
                  </div>
                </div>

                <div className="study-ambient-box">
                  <div className="ctrl-row-head">
                    <span className="study-ambient-label">
                      <AudioLines size={12} className="c-cyan" aria-hidden="true" />
                      {t.study.ambientLabel}
                    </span>
                    <span className="study-ambient-badge">{t.study.ambientBadge}</span>
                  </div>
                  <div className="study-ambient-strip" role="group" aria-label={t.study.ambientLabel}>
                    {(['off', 'brown', 'pink', 'rain'] as AmbientSoundId[]).map((mode) => (
                      <button
                        key={mode}
                        type="button"
                        aria-pressed={ambientSound === mode}
                        className={`study-ambient-btn ${ambientSound === mode ? 'is-on' : ''}`}
                        onClick={() => setAmbientSound(mode)}
                      >
                        {mode === 'off' && <VolumeX size={11} aria-hidden="true" />}
                        {mode === 'rain' && <CloudRain size={11} aria-hidden="true" />}
                        {(mode === 'brown' || mode === 'pink') && <AudioLines size={11} aria-hidden="true" />}
                        <span>{t.study.ambientOptions[mode]}</span>
                      </button>
                    ))}
                  </div>
                  <p className="study-ambient-hint">{t.study.ambientHint}</p>
                </div>

                <div className="study-tasks-box">
                  <div className="ctrl-row-head">
                    <span>{t.study.tasksTitle}</span>
                    <strong>{studyTasks.filter((task) => task.done).length}/{studyTasks.length}</strong>
                  </div>

                  <form className="study-add-form" onSubmit={addStudyTask}>
                    <input
                      type="text"
                      value={newTaskTitle}
                      onChange={(e) => setNewTaskTitle(e.target.value)}
                      placeholder={t.study.taskPlaceholder}
                      aria-label={t.study.taskPlaceholder}
                    />
                    <button type="submit" aria-label={t.study.addTask}>
                      <Plus size={14} aria-hidden="true" />
                      <span>{t.study.addTask}</span>
                    </button>
                  </form>

                  <div className="study-task-list">
                    {studyTasks.map((task) => {
                      const isActive = task.id === activeTaskId;
                      return (
                        <div
                          key={task.id}
                          className={`study-task-item ${isActive ? 'is-active' : ''} ${task.done ? 'is-done' : ''}`}
                        >
                          <button
                            type="button"
                            className={`study-check ${task.done ? 'is-checked' : ''}`}
                            aria-pressed={task.done}
                            aria-label={task.title}
                            onClick={() => toggleStudyTask(task.id)}
                          >
                            {task.done && <Check size={11} aria-hidden="true" />}
                          </button>
                          <button
                            type="button"
                            className="study-task-select"
                            onClick={() => setActiveTaskId(task.id)}
                          >
                            <span>{task.title}</span>
                            {isActive && <em className="study-active-pill">{t.study.activeBadge}</em>}
                          </button>
                        </div>
                      );
                    })}
                  </div>
                </div>

                <div className="study-dnd-row">
                  <div>
                    <strong>{t.study.dndLabel}</strong>
                    <p>{t.study.dndHint}</p>
                  </div>
                  <button
                    type="button"
                    className={`game-switch ${studyDnd ? 'is-on' : ''}`}
                    aria-pressed={studyDnd}
                    onClick={() => setStudyDnd((v) => !v)}
                  >
                    <BellOff size={12} aria-hidden="true" />
                    <span>{studyDnd ? t.study.dndOn : t.study.dndOff}</span>
                  </button>
                </div>

                <div className="study-dnd-row study-dev-row">
                  <div>
                    <div className="study-dev-title-row">
                      <strong>{t.study.devModeLabel}</strong>
                      <span className="gh-optin-pill">{t.study.devModeBadge}</span>
                    </div>
                    <p>{t.study.devModeHint}</p>
                  </div>
                  <button
                    type="button"
                    className={`game-switch study-dev-switch ${devMode ? 'is-on' : ''}`}
                    aria-pressed={devMode}
                    onClick={() => setDevMode((v) => !v)}
                  >
                    <Code2 size={12} aria-hidden="true" />
                    <span>{devMode ? t.study.devModeOn : t.study.devModeOff}</span>
                  </button>
                </div>
              </div>

              {/* Right: Live Study Flyout Preview + Pomodoro Taskbar Island */}
              <div className="deck-stage">
                <div className="mini-flyout mini-flyout--study">
                  <div className="mf-head">
                    <span className="mf-brand">
                      <VyltMark size={20} mood="focus" /> {t.study.flyoutTitle}
                    </span>
                    <span className="mf-chip">{studyDnd ? 'DND ON' : 'DND OFF'}</span>
                  </div>

                  <div className="study-flyout-ring">
                    <div className="hf-ring-wrap" aria-hidden="true">
                      <svg viewBox="0 0 88 88" width="88" height="88" className="hf-ring-svg">
                        <circle cx="44" cy="44" r="37" className="hf-ring-bg" />
                        <circle
                          cx="44"
                          cy="44"
                          r="37"
                          className="hf-ring-fg"
                          strokeDasharray={232.48}
                          strokeDashoffset={232.48 * (1 - studyProgress)}
                        />
                      </svg>
                      <span className="hf-ring-time">{formatTimer(studyRemainingSec)}</span>
                    </div>
                    <div className="study-flyout-meta">
                      <span className="hf-study-phase">{studyPhaseLabel}</span>
                      <strong>{activeTask ? activeTask.title : t.study.defaultTasks[0]}</strong>
                      <div className="study-flyout-stats">
                        <span><Flame size={12} className="c-amber" aria-hidden="true" /> 5d {t.study.streakLabel}</span>
                        <span>{completedBlocks}/4 {t.study.goalLabel}</span>
                      </div>
                    </div>
                  </div>

                  {devMode && (
                    <div className="study-dev-context">
                      <div className="study-dev-context-info">
                        <span className="study-dev-repo">
                          <GitBranch size={11} className="c-emerald" aria-hidden="true" />
                          {t.study.devContextRepo}
                        </span>
                        <span className="gh-ci-pill">
                          <CheckCircle2 size={10} aria-hidden="true" />
                          {t.study.devContextCi}
                        </span>
                      </div>
                      <button
                        type="button"
                        className={`study-dev-import-btn ${prImported ? 'is-done' : ''}`}
                        onClick={importSamplePr}
                        disabled={prImported}
                      >
                        <GitPullRequest size={10} aria-hidden="true" />
                        <span>{prImported ? t.study.devContextPrImported : t.study.devContextImportPr}</span>
                      </button>
                    </div>
                  )}

                  <div className="study-goal-bar">
                    <div className="study-goal-head">
                      <span>{t.study.goalLabel}</span>
                      <strong>{goalPct}%</strong>
                    </div>
                    <div className="mf-bar">
                      <span className="mf-fill mf-fill--violet" style={{ width: `${goalPct}%` }} />
                    </div>
                  </div>

                  <div className="study-week-box">
                    <div className="study-goal-head">
                      <span>{t.study.weekLabel}</span>
                      <strong>{todayFocusMin} min</strong>
                    </div>
                    <div className="study-week-bars" aria-hidden="true">
                      {[...WEEK_HISTORY, { day: 'D', mins: todayFocusMin }].map((entry, idx, arr) => {
                        const pct = Math.min(100, Math.max(12, Math.round((entry.mins / 120) * 100)));
                        const isToday = idx === arr.length - 1;
                        return (
                          <div key={idx} className={`sw-col ${isToday ? 'is-today' : ''}`}>
                            <span className="sw-track">
                              <i style={{ height: `${pct}%` }} />
                            </span>
                            <em>{entry.day}</em>
                          </div>
                        );
                      })}
                    </div>
                  </div>

                  {devMode && (
                    <div className="gh-card">
                      <div className="gh-head">
                        <span className="gh-title">
                          <GitCommitHorizontal size={12} className="c-emerald" aria-hidden="true" />
                          <span>{t.study.githubTitle}</span>
                          <span className="gh-handle">{t.study.githubHandle}</span>
                        </span>
                        <div className="gh-mode-tabs" role="tablist" aria-label={t.study.heatmapAriaMode}>
                          {(['commits', 'focus', 'all'] as HeatmapMode[]).map((mode) => (
                            <button
                              key={mode}
                              type="button"
                              role="tab"
                              aria-selected={heatmapMode === mode}
                              className={`gh-mode-tab gh-mode-tab--${mode} ${heatmapMode === mode ? 'is-on' : ''}`}
                              onClick={() => setHeatmapMode(mode)}
                            >
                              {t.study.heatmapModes[mode]}
                            </button>
                          ))}
                        </div>
                      </div>
                      <div className="gh-stats">
                        <div className="gh-stats-nums">
                          <span><strong>{commitsToday}</strong> {t.study.githubCommitsToday}</span>
                          <span>
                            <GitPullRequest size={11} className="c-cyan" aria-hidden="true" /> <strong>2</strong> {t.study.githubOpenPrs}
                          </span>
                        </div>
                        <button
                          type="button"
                          className="gh-commit-btn"
                          onClick={() => setCommitsToday((c) => c + 1)}
                        >
                          <Plus size={11} aria-hidden="true" /> {t.study.githubAddCommit}
                        </button>
                      </div>
                      <div className="gh-heatmap" role="list" aria-label={t.study.githubHeatmapAria}>
                        {githubHeatmapDays.map((day, idx) => {
                          const col = idx % 14;
                          const alignClass =
                            col <= 2 ? 'gh-tooltip--left' : col >= 11 ? 'gh-tooltip--right' : '';
                          const commitText =
                            day.commits === 0
                              ? t.study.githubNoCommits
                              : `${day.commits} ${day.commits === 1 ? t.study.githubCommitSingular : t.study.githubCommitPlural}`;
                          const focusText =
                            day.focusMins === 0
                              ? t.study.heatmapNoFocus
                              : `${day.focusMins} ${t.study.heatmapFocusUnit}`;

                          let cellClass = 'gh-cell--0';
                          let tooltipDetail = '';
                          if (heatmapMode === 'commits') {
                            cellClass = `gh-cell--commits-${day.commitLevel}`;
                            tooltipDetail = commitText;
                          } else if (heatmapMode === 'focus') {
                            cellClass = `gh-cell--focus-${day.focusLevel}`;
                            tooltipDetail = focusText;
                          } else {
                            if (day.commits > 0 && day.focusMins > 0) {
                              const combinedLevel = Math.min(4, Math.max(1, Math.round((day.commitLevel + day.focusLevel) / 2)));
                              cellClass = `gh-cell--all-${combinedLevel}`;
                              tooltipDetail = `${commitText} · ${focusText}`;
                            } else if (day.commits > 0) {
                              cellClass = `gh-cell--commits-${day.commitLevel}`;
                              tooltipDetail = commitText;
                            } else if (day.focusMins > 0) {
                              cellClass = `gh-cell--focus-${day.focusLevel}`;
                              tooltipDetail = focusText;
                            } else {
                              cellClass = 'gh-cell--0';
                              tooltipDetail = t.study.heatmapNoActivity;
                            }
                          }

                          return (
                            <button
                              key={idx}
                              type="button"
                              role="listitem"
                              className={`gh-cell ${cellClass} ${day.isToday ? 'is-today' : ''}`}
                              aria-label={`${day.dateLabel}: ${tooltipDetail}`}
                              onMouseEnter={() => setHoveredHeatmapIdx(idx)}
                              onMouseLeave={() => setHoveredHeatmapIdx((cur) => (cur === idx ? null : cur))}
                              onFocus={() => setHoveredHeatmapIdx(idx)}
                              onBlur={() => setHoveredHeatmapIdx((cur) => (cur === idx ? null : cur))}
                            >
                              {hoveredHeatmapIdx === idx && (
                                <span className={`gh-tooltip ${alignClass}`} role="tooltip">
                                  <strong>{day.dateLabel}</strong> · {tooltipDetail}
                                </span>
                              )}
                            </button>
                          );
                        })}
                      </div>
                    </div>
                  )}
                </div>

                <div className="deck-tb-wrap">
                  <span className="deck-tb-cap">{t.study.taskbarLabel}</span>
                  <div className="study-tb-islands">
                    <div className="deck-tb">
                      <VyltMark size={15} mood="focus" />
                      <span className="tb-sep" aria-hidden="true" />
                      <span className="tb-val tb-val--violet">
                        <Timer size={12} aria-hidden="true" /> {formatTimer(studyRemainingSec)}
                      </span>
                      <span className="tb-val">{studyPhaseLabel}</span>
                      {ambientSound !== 'off' && (
                        <span className="tb-val tb-val--cyan">
                          {ambientSound === 'rain' ? (
                            <CloudRain size={11} aria-hidden="true" />
                          ) : (
                            <AudioLines size={11} aria-hidden="true" />
                          )}{' '}
                          {t.study.ambientOptions[ambientSound]}
                        </span>
                      )}
                      {studyDnd && (
                        <span className="tb-val tb-val--violet">
                          <BellOff size={11} aria-hidden="true" /> DND
                        </span>
                      )}
                    </div>
                    {devMode && (
                      <div className="deck-tb deck-tb--github">
                        <span className="tb-val tb-val--emerald">
                          <GitCommitHorizontal size={12} aria-hidden="true" /> {commitsToday}
                        </span>
                        <span className="tb-val tb-val--emerald">
                          <CheckCircle2 size={11} aria-hidden="true" /> CI ✓
                        </span>
                        <span className="tb-val tb-val--cyan">
                          <GitPullRequest size={11} aria-hidden="true" /> 2
                        </span>
                      </div>
                    )}
                  </div>
                </div>
              </div>
            </div>
          )}
        </div>
      </div>
    </section>
  );
};
