import React, { useState } from 'react';
import {
  BellOff,
  BellRing,
  Check,
  Cpu,
  Disc3,
  Gamepad2,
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
  SkipBack,
  SkipForward,
  SlidersHorizontal,
  Speaker,
  Sun,
  Thermometer,
  Volume2,
  Zap,
} from 'lucide-react';
import { Translation } from '../i18n';
import { BentoBotMood, VyltMark } from './VyltMark';

interface WorkbenchSectionProps {
  t: Translation['workbench'];
}

type DeckMode = 'battery' | 'media' | 'hardware';
type AudioPane = 'outputs' | 'inputs' | 'mixer';
type MetricKey = 'cpu' | 'ram' | 'gpu' | 'vram' | 'ssd';
type OsdKind = 'mic_muted' | 'mic_live' | 'output' | 'input' | 'media';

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
  const [osd, setOsd] = useState<{ kind: OsdKind; seq: number }>({ kind: 'mic_muted', seq: 0 });
  const [osdOutIdx, setOsdOutIdx] = useState(0);
  const [osdInIdx, setOsdInIdx] = useState(0);

  // Derived battery values
  const mood: Exclude<BentoBotMood, 'media'> = gameMode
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
      setOsdOutIdx((p) => (p + 1) % OUTPUTS.length);
      setOsd((p) => ({ kind: 'output', seq: p.seq + 1 }));
    } else if (id === 'cycle_input') {
      setOsdInIdx((p) => (p + 1) % INPUTS.length);
      setOsd((p) => ({ kind: 'input', seq: p.seq + 1 }));
    } else {
      setOsd((p) => ({ kind: 'media', seq: p.seq + 1 }));
    }
  };

  const osdView = (() => {
    switch (osd.kind) {
      case 'mic_muted':
        return { title: t.hardware.osdMicMuted, sub: INPUTS[osdInIdx].name, badge: 'Ctrl+Alt+M', icon: <MicOff size={15} /> };
      case 'mic_live':
        return { title: t.hardware.osdMicLive, sub: INPUTS[osdInIdx].name, badge: 'Ctrl+Alt+M', icon: <Mic size={15} /> };
      case 'output':
        return { title: OUTPUTS[osdOutIdx].name, sub: t.hardware.osdOutput, badge: OUTPUTS[osdOutIdx].batt ?? 'Line Out', icon: <Headphones size={15} /> };
      case 'input':
        return { title: INPUTS[osdInIdx].name, sub: t.hardware.osdInput, badge: 'Input', icon: <Mic size={15} /> };
      case 'media':
        return { title: t.hardware.osdMedia, sub: t.hardware.osdMediaSub, badge: 'Ctrl+Alt+P', icon: <Music2 size={15} /> };
    }
  })();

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
          <div className="deck-switcher" role="tablist" aria-label="Interactive modules">
            {(['battery', 'media', 'hardware'] as DeckMode[]).map((mode, idx) => (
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
                      aria-label="Previous"
                      onClick={() => setSessionId(sessionId === 'spotify' ? 'chrome' : 'spotify')}
                    >
                      <SkipBack size={16} />
                    </button>
                    <button
                      type="button"
                      className="tr-play"
                      aria-label={playing ? 'Pause' : 'Play'}
                      onClick={() => setPlaying((p) => !p)}
                    >
                      {playing ? <Pause size={17} /> : <Play size={17} />}
                    </button>
                    <button
                      type="button"
                      className="tr-btn"
                      aria-label="Next"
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
                      className="tactile-slider tactile-slider--dark"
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
                            className="tactile-slider tactile-slider--dark"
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
                          className="tactile-slider tactile-slider--dark"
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
                      <span>GPU <strong>{hw.gpuPct}%</strong></span>
                      <span>VRAM <strong>{hw.vramSub}</strong></span>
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
                  {!hwCompact && metrics.vram && <span className="tb-val">VRAM {hw.vramPct}%</span>}
                  {!hwCompact && metrics.ssd && <span className="tb-val tb-val--amber">SSD {hw.ssd1}°C</span>}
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
        </div>
      </div>
    </section>
  );
};
