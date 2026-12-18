import React, { useState } from 'react';
import {
  Disc3,
  Headphones,
  Mic,
  MicOff,
  Monitor,
  Pause,
  Play,
  Repeat,
  Shuffle,
  SkipBack,
  SkipForward,
  SlidersHorizontal,
  Speaker,
  Volume2,
  Zap,
} from 'lucide-react';
import { Translation } from '../i18n';
import { PixelMosaic } from './PixelMosaic';
import { VyltMark } from './VyltMark';

interface MediaMixerSectionProps {
  t: Translation['media'];
}

interface SessionItem {
  id: 'spotify' | 'chrome';
  label: string;
  track: string;
  artist: string;
  duration: string;
  current: string;
  accent: string;
}

const SESSIONS: SessionItem[] = [
  {
    id: 'spotify',
    label: 'Spotify',
    track: 'Midnight City',
    artist: "M83 · Hurry Up, We're Dreaming",
    duration: '4:03',
    current: '1:42',
    accent: '#F97316',
  },
  {
    id: 'chrome',
    label: 'Chrome',
    track: 'Synthwave Radio — Lofi Beats',
    artist: 'YouTube · 24/7 Focus Stream',
    duration: 'LIVE',
    current: '12:08',
    accent: '#38BDF8',
  },
];

const OUTPUTS = [
  { id: 'headset', name: 'MCHOSE V9 PRO', sub: '2.4 GHz · 82%', icon: Headphones, battery: '82%' },
  { id: 'monitor', name: 'LG UltraGear DisplayPort', sub: 'HDMI / DP Audio', icon: Monitor, battery: null },
  { id: 'speakers', name: 'Edifier MR4 Studio', sub: 'Realtek Line Out', icon: Speaker, battery: null },
];

const INPUTS = [
  { id: 'fifine', name: 'Fifine K688 USB', sub: 'USB Dynamic Mic · Default' },
  { id: 'headset-mic', name: 'MCHOSE V9 PRO Mic', sub: '2.4 GHz Wireless' },
];

type AudioTab = 'outputs' | 'inputs' | 'mixer';

export const MediaMixerSection: React.FC<MediaMixerSectionProps> = ({ t }) => {
  const [sessionId, setSessionId] = useState<'spotify' | 'chrome'>('spotify');
  const [playing, setPlaying] = useState(true);
  const [vinylMode, setVinylMode] = useState(false);
  const [progress, setProgress] = useState(42);
  const [masterVol, setMasterVol] = useState(74);
  const [outputIdx, setOutputIdx] = useState(0);
  const [inputIdx, setInputIdx] = useState(0);
  const [micMuted, setMicMuted] = useState(false);
  const [micGain, setMicGain] = useState(84);
  const [audioTab, setAudioTab] = useState<AudioTab>('mixer');
  const [appVols, setAppVols] = useState([
    { id: 'spotify', name: 'Spotify', val: 85, active: true },
    { id: 'discord', name: 'Discord', val: 65, active: true },
    { id: 'chrome', name: 'Chrome', val: 50, active: true },
    { id: 'valorant', name: 'VALORANT', val: 72, active: false },
  ]);

  const activeSession = SESSIONS.find((s) => s.id === sessionId) ?? SESSIONS[0];
  const currentOutput = OUTPUTS[outputIdx];
  const OutputIcon = currentOutput.icon;

  const updateAppVol = (id: string, val: number) => {
    setAppVols((prev) => prev.map((a) => (a.id === id ? { ...a, val } : a)));
  };

  return (
    <section id="multimidia" className="section-dark">
      <div className="container">
        <div className="section-head">
          <div className="eyebrow">{t.eyebrow}</div>
          <h2 className="two-tone-h2">
            <span className="h2-muted">{t.h2Line1}</span>
            <span className="h2-bright">{t.h2Line2}</span>
          </h2>
        </div>

        {/* Signature White Showcase Card with Pixel-Mosaic Header */}
        <div className="showcase-white-card">
          <div className="showcase-card-banner">
            <PixelMosaic variant="header" />
            <div className="showcase-card-banner-inner">
              <div className="showcase-banner-badge">
                <VyltMark size={20} />
              </div>
              <div>
                <div className="showcase-banner-title">Vylt Multimídia</div>
                <div className="showcase-banner-sub">{t.headerStatus}</div>
              </div>
              <div className="showcase-session-tabs">
                {SESSIONS.map((s) => (
                  <button
                    key={s.id}
                    type="button"
                    className={`showcase-session-pill ${sessionId === s.id ? 'showcase-session-pill--active' : ''}`}
                    onClick={() => setSessionId(s.id)}
                  >
                    {s.label}
                  </button>
                ))}
              </div>
            </div>
          </div>

          <div className="showcase-white-body">
            <div className="media-demo-grid">
              {/* Left: Now Playing Card with Interactive Vinyl Spin Mode */}
              <div className="media-now-card">
                <div className="media-now-top">
                  {vinylMode ? (
                    <div className={`media-vinyl-wrap ${playing ? 'media-vinyl-wrap--spin' : ''}`}>
                      <div className="media-vinyl-disc">
                        <div className="media-vinyl-grooves" />
                        <div
                          className="media-vinyl-label"
                          style={{
                            background:
                              sessionId === 'spotify'
                                ? 'linear-gradient(155deg, #FBBF24 0%, #FB7185 100%)'
                                : 'linear-gradient(155deg, #38BDF8 0%, #34D399 100%)',
                          }}
                        >
                          <span className="media-vinyl-spindle" />
                        </div>
                      </div>
                      <span className={`media-vinyl-arm ${playing ? 'is-engaged' : ''}`} aria-hidden="true" />
                    </div>
                  ) : (
                    <div
                      className="media-cover-art"
                      style={{
                        background:
                          sessionId === 'spotify'
                            ? 'linear-gradient(155deg, #312E81 0%, #4338CA 45%, #1E1B4B 100%)'
                            : 'linear-gradient(155deg, #0C4A6E 0%, #0284C7 55%, #0F172A 100%)',
                      }}
                    >
                      <div
                        className="media-cover-sun"
                        style={{
                          background:
                            sessionId === 'spotify'
                              ? 'linear-gradient(180deg, #FBBF24 0%, #FB7185 100%)'
                              : 'linear-gradient(180deg, #38BDF8 0%, #34D399 100%)',
                        }}
                      />
                    </div>
                  )}

                  <div className="media-now-info">
                    <div className="media-now-badges">
                      <span
                        className="media-eq-badge"
                        style={{ color: activeSession.accent, background: `${activeSession.accent}18` }}
                      >
                        <span className={`eq-bars ${playing ? 'eq-bars--playing' : ''}`}>
                          <i /><i /><i />
                        </span>
                        {t.nowPlayingPill}
                      </span>
                      <button
                        type="button"
                        className={`vinyl-toggle-pill ${vinylMode ? 'vinyl-toggle-pill--active' : ''}`}
                        onClick={() => setVinylMode((v) => !v)}
                      >
                        <Disc3 size={12} /> {vinylMode ? t.vinylOn : t.vinylToggle}
                      </button>
                    </div>
                    <h3>{activeSession.track}</h3>
                    <p>{activeSession.artist}</p>
                  </div>
                </div>

                <div className="media-seek-wrap">
                  <input
                    type="range"
                    min={0}
                    max={100}
                    value={progress}
                    onChange={(e) => setProgress(Number(e.target.value))}
                    className="vylt-slider vylt-slider--orange"
                    aria-label="Track progress"
                  />
                  <div className="media-seek-times">
                    <span>{activeSession.current}</span>
                    <span>{activeSession.duration}</span>
                  </div>
                </div>

                <div className="media-transport">
                  <button type="button" className="transport-btn" aria-label="Shuffle">
                    <Shuffle size={16} />
                  </button>
                  <button
                    type="button"
                    className="transport-btn"
                    aria-label="Previous"
                    onClick={() => setSessionId(sessionId === 'spotify' ? 'chrome' : 'spotify')}
                  >
                    <SkipBack size={18} />
                  </button>
                  <button
                    type="button"
                    className="transport-play"
                    aria-label={playing ? 'Pause' : 'Play'}
                    onClick={() => setPlaying((p) => !p)}
                  >
                    {playing ? <Pause size={20} /> : <Play size={20} />}
                  </button>
                  <button
                    type="button"
                    className="transport-btn"
                    aria-label="Next"
                    onClick={() => setSessionId(sessionId === 'spotify' ? 'chrome' : 'spotify')}
                  >
                    <SkipForward size={18} />
                  </button>
                  <button type="button" className="transport-btn" aria-label="Repeat">
                    <Repeat size={16} />
                  </button>
                </div>

                <div className="media-hint-pill">
                  <span>{t.tryHint}</span>
                </div>
              </div>

              {/* Right: Audio Output, Microphone & Per-App Core Audio Mixer */}
              <div className="media-mixer-card">
                <div className="mixer-output-head">
                  <div className="mixer-output-id">
                    <span className="mixer-output-icon">
                      <OutputIcon size={18} />
                    </span>
                    <div>
                      <strong>{currentOutput.name}</strong>
                      <span>{currentOutput.sub}</span>
                    </div>
                  </div>
                  <div className="mixer-head-right">
                    {currentOutput.battery && (
                      <span className="mixer-battery-chip">
                        {currentOutput.battery} <Zap size={12} />
                      </span>
                    )}
                    <button
                      type="button"
                      className={`mixer-mic-quick ${micMuted ? 'mixer-mic-quick--muted' : ''}`}
                      onClick={() => setMicMuted((m) => !m)}
                      aria-label={micMuted ? t.micMuted : t.micLive}
                      title={micMuted ? t.micMuted : t.micLive}
                    >
                      {micMuted ? <MicOff size={15} /> : <Mic size={15} />}
                    </button>
                  </div>
                </div>

                <div className="mixer-master-row">
                  <Volume2 size={16} className="mixer-vol-ico" />
                  <input
                    type="range"
                    min={0}
                    max={100}
                    value={masterVol}
                    onChange={(e) => setMasterVol(Number(e.target.value))}
                    className="vylt-slider vylt-slider--cyan"
                    aria-label="Master volume"
                  />
                  <span className="mixer-pct">{masterVol}%</span>
                </div>

                <div className="mixer-tab-row mixer-tab-row--3">
                  <button
                    type="button"
                    className={`mixer-tab-btn ${audioTab === 'outputs' ? 'mixer-tab-btn--active' : ''}`}
                    onClick={() => setAudioTab('outputs')}
                  >
                    <Headphones size={13} /> {t.outputsBtn} ({OUTPUTS.length})
                  </button>
                  <button
                    type="button"
                    className={`mixer-tab-btn ${audioTab === 'inputs' ? 'mixer-tab-btn--active' : ''}`}
                    onClick={() => setAudioTab('inputs')}
                  >
                    {micMuted ? <MicOff size={13} /> : <Mic size={13} />} {t.inputsBtn} ({INPUTS.length})
                  </button>
                  <button
                    type="button"
                    className={`mixer-tab-btn ${audioTab === 'mixer' ? 'mixer-tab-btn--active' : ''}`}
                    onClick={() => setAudioTab('mixer')}
                  >
                    <SlidersHorizontal size={13} /> {t.mixerBtn} ({appVols.length})
                  </button>
                </div>

                {audioTab === 'outputs' && (
                  <div className="mixer-outputs-list">
                    {OUTPUTS.map((out, idx) => {
                      const Icon = out.icon;
                      return (
                        <button
                          key={out.id}
                          type="button"
                          className={`output-choice ${idx === outputIdx ? 'output-choice--active' : ''}`}
                          onClick={() => setOutputIdx(idx)}
                        >
                          <Icon size={16} />
                          <div className="output-choice-text">
                            <strong>{out.name}</strong>
                            <span>{out.sub}</span>
                          </div>
                          {idx === outputIdx && <span className="output-dot" />}
                        </button>
                      );
                    })}
                  </div>
                )}

                {audioTab === 'inputs' && (
                  <div className="mixer-inputs-panel">
                    <div className="mixer-mic-gain-box">
                      <div className="mixer-app-top">
                        <span className="mixer-app-name">
                          <span className={`mic-status-dot ${micMuted ? 'is-muted' : ''}`} />
                          {micMuted ? t.micMuted : t.micGainLabel}
                        </span>
                        <span className="mixer-app-pct">{micMuted ? '0%' : `${micGain}%`}</span>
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
                        className={`vylt-slider ${micMuted ? 'vylt-slider--coral' : 'vylt-slider--cyan'} vylt-slider--thin`}
                        aria-label={t.micGainLabel}
                      />
                    </div>

                    <div className="mixer-outputs-list">
                      {INPUTS.map((inp, idx) => (
                        <button
                          key={inp.id}
                          type="button"
                          className={`output-choice ${idx === inputIdx ? 'output-choice--active' : ''}`}
                          onClick={() => setInputIdx(idx)}
                        >
                          {micMuted && idx === inputIdx ? <MicOff size={16} /> : <Mic size={16} />}
                          <div className="output-choice-text">
                            <strong>{inp.name}</strong>
                            <span>{inp.sub}</span>
                          </div>
                          {idx === inputIdx && <span className="output-dot" />}
                        </button>
                      ))}
                    </div>
                  </div>
                )}

                {audioTab === 'mixer' && (
                  <div className="mixer-apps-list">
                    {appVols.map((app) => (
                      <div key={app.id} className="mixer-app-row">
                        <div className="mixer-app-top">
                          <span className="mixer-app-name">
                            {app.active && <i className="mixer-active-dot" />}
                            {app.name}
                          </span>
                          <span className="mixer-app-pct">{app.val}%</span>
                        </div>
                        <input
                          type="range"
                          min={0}
                          max={100}
                          value={app.val}
                          onChange={(e) => updateAppVol(app.id, Number(e.target.value))}
                          className="vylt-slider vylt-slider--cyan vylt-slider--thin"
                          aria-label={`${app.name} volume`}
                        />
                      </div>
                    ))}
                  </div>
                )}

                <div className="mixer-card-foot">
                  <span>
                    {t.activeSession}: <strong>{activeSession.label}</strong>
                  </span>
                  <a href="#playground" className="mixer-foot-link">
                    {t.viewBatteries}
                  </a>
                </div>
              </div>
            </div>
          </div>
        </div>

        {/* 4-column feature strip right underneath */}
        <div className="feature-strip-4">
          {t.strip.map((item, idx) => (
            <div key={idx} className="feature-strip-item">
              <div className="feature-strip-dot" />
              <h3>{item.title}</h3>
              <p>{item.desc}</p>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
};
