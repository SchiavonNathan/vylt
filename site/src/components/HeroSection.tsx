import React, { useState } from 'react';
import {
  ArrowDownToLine,
  ArrowUpRight,
  BellOff,
  Check,
  Cpu,
  Flame,
  Gamepad2,
  GitCommitHorizontal,
  HardDrive,
  Headphones,
  Keyboard,
  MemoryStick,
  Mic,
  Monitor,
  Mouse,
  Pause,
  Play,
  RefreshCw,
  Repeat,
  Settings,
  Shuffle,
  SkipBack,
  SkipForward,
  SlidersHorizontal,
  Timer,
  Volume2,
  Zap,
} from 'lucide-react';
import { Translation } from '../i18n';
import { MSI_DOWNLOAD_URL, REPO_URL } from '../data/devices';
import { AuroraBackdrop } from './AuroraBackdrop';
import { VyltMark } from './VyltMark';

interface HeroSectionProps {
  t: Translation['hero'];
}

type ActiveIsland = 'battery' | 'media' | 'hardware' | 'study';

const BATTERY_BARS = [74, 70, 68, 65, 62, 58, 54, 49, 44, 39, 35];
const CPU_BARS = [14, 16, 12, 18, 16, 14, 22, 18, 15, 16, 18, 14, 16, 14];
const RAM_BARS = [54, 54, 55, 55, 54, 55, 56, 55, 55, 56, 55, 55, 55, 55];
const GPU_BARS = [38, 36, 34, 32, 30, 28, 26, 24, 20, 18, 16, 14, 10, 10];

export const HeroSection: React.FC<HeroSectionProps> = ({ t }) => {
  const [island, setIsland] = useState<ActiveIsland>('battery');
  const [playing, setPlaying] = useState(true);

  const toast = t.toasts[island];

  return (
    <section id="hero" className="hero-section">
      {/* Sweeping Northern Lights Aurora behind Hero */}
      <AuroraBackdrop variant="hero" />

      <div className="wrap hero-header">
        <a href="#download" className="hero-pill">
          <span className="hero-pill-dot" aria-hidden="true" />
          <span className="hero-pill-tag">WINDOWS 11</span>
          <span className="hero-pill-text">{t.specLine}</span>
        </a>

        <h1 className="hero-h1">
          {t.h1Before} <em>{t.h1Italic}</em>
          <span className="hero-h1-line2">{t.h1After}</span>
        </h1>

        <p className="hero-lead">{t.subtitle}</p>

        <div className="hero-actions">
          <a href={MSI_DOWNLOAD_URL} className="btn-aurora">
            <ArrowDownToLine size={16} aria-hidden="true" />
            <span>{t.ctaPrimary}</span>
          </a>
          <a href={REPO_URL} target="_blank" rel="noreferrer" className="btn-glass">
            <span>{t.ctaGithub}</span>
            <ArrowUpRight size={15} aria-hidden="true" />
          </a>
        </div>

        <div className="hero-meta-strip">
          <span>35+ {t.metaBrands}</span>
          <i aria-hidden="true" />
          <span>{t.metaFootprint}</span>
          <i aria-hidden="true" />
          <span>{t.metaLocal}</span>
        </div>
      </div>

      {/* Signature Overlapping Nordic Aurora Stage + Interactive Flyout + Floating White Toast + 4-Island Taskbar */}
      <div className="wrap hero-stage-outer">
        <div className="hero-stage">
          <div className="hero-aurora-frame">
            <AuroraBackdrop variant="stage" />
          </div>

          <div className="hero-cluster">
            {/* Overlapping Vylt Flyout popping ABOVE the Aurora backdrop */}
            {island === 'battery' && (
              <div className="hero-flyout" aria-label={t.aria.batteryFlyout}>
                <div className="hf-head">
                  <div className="hf-brand">
                    <VyltMark size={20} mood="idle" />
                    <strong>Vylt</strong>
                    <span className="hf-count">{t.flyout.activeCount}</span>
                  </div>
                  <div className="hf-tools">
                    <span className="hf-icon-btn" aria-hidden="true"><RefreshCw size={13} /></span>
                    <span className="hf-icon-btn" aria-hidden="true"><Settings size={13} /></span>
                  </div>
                </div>

                <div className="hf-lowest">
                  <div className="hf-lowest-top">
                    <span className="hf-lowest-tag">
                      <Mouse size={12} className="c-cyan" aria-hidden="true" /> {t.flyout.lowest}
                    </span>
                    <span className="hf-chip">⚡ ATK</span>
                  </div>
                  <div className="hf-lowest-mid">
                    <div>
                      <div className="hf-lowest-title">
                        ATK / Compx Wireless <span>· 35%</span>
                      </div>
                      <div className="hf-lowest-sub">2.4 GHz · 8K</div>
                    </div>
                    <div className="hf-bars" aria-hidden="true">
                      {BATTERY_BARS.map((h, i) => (
                        <span key={i} className="hf-bar hf-bar--cyan">
                          <i style={{ height: `${h}%` }} />
                        </span>
                      ))}
                    </div>
                  </div>
                  <div className="hf-track">
                    <span className="hf-fill hf-fill--cyan" style={{ width: '35%' }} />
                  </div>
                </div>

                <div className="hf-grid">
                  <div className="hf-card">
                    <div className="hf-card-top">
                      <div className="hf-card-icos">
                        <span className="hf-ico"><Headphones size={13} aria-hidden="true" /></span>
                        <img src="./assets/brands/mchose.png" alt="MCHOSE" className="hf-brand-img" />
                      </div>
                      <div className="hf-pct">
                        <strong>82%</strong>
                        <span className="c-cyan">{t.flyout.charging}</span>
                      </div>
                    </div>
                    <div className="hf-name">MCHOSE V9 PRO</div>
                    <div className="hf-sub">{t.flyout.charging} · 2.4 GHz</div>
                    <div className="hf-track">
                      <span className="hf-fill hf-fill--cyan" style={{ width: '82%' }} />
                    </div>
                  </div>

                  <div className="hf-card">
                    <div className="hf-card-top">
                      <div className="hf-card-icos">
                        <span className="hf-ico"><Headphones size={13} aria-hidden="true" /></span>
                        <img src="./assets/brands/google.png" alt="Google" className="hf-brand-img" />
                      </div>
                      <div className="hf-pct">
                        <strong>75%</strong>
                        <span className="c-emerald">{t.flyout.tws}</span>
                      </div>
                    </div>
                    <div className="hf-name">Pixel Buds Pro</div>
                    <div className="hf-sub">Bluetooth LE</div>
                    <div className="hf-tws">
                      <span>{t.flyout.twsPills[0]}</span>
                      <span>{t.flyout.twsPills[1]}</span>
                      <span className="is-case">{t.flyout.twsPills[2]}</span>
                    </div>
                  </div>

                  <div className="hf-card">
                    <div className="hf-card-top">
                      <div className="hf-card-icos">
                        <span className="hf-ico"><Keyboard size={13} aria-hidden="true" /></span>
                        <img src="./assets/brands/keychron.png" alt="Keychron" className="hf-brand-img" />
                      </div>
                      <div className="hf-pct">
                        <strong>100%</strong>
                        <span className="c-emerald">✓</span>
                      </div>
                    </div>
                    <div className="hf-name">Keychron Q1 Max</div>
                    <div className="hf-sub">{t.flyout.full}</div>
                    <div className="hf-track">
                      <span className="hf-fill hf-fill--emerald" style={{ width: '100%' }} />
                    </div>
                  </div>

                  <div className="hf-card">
                    <div className="hf-card-top">
                      <div className="hf-card-icos">
                        <span className="hf-ico"><Gamepad2 size={13} aria-hidden="true" /></span>
                        <img src="./assets/brands/8bitdo.png" alt="8BitDo" className="hf-brand-img is-wide" />
                      </div>
                      <div className="hf-pct">
                        <strong className="c-muted">65%</strong>
                        <span className="c-muted">{t.flyout.standby}</span>
                      </div>
                    </div>
                    <div className="hf-name">8BitDo Ultimate 2.4G</div>
                    <div className="hf-sub">{t.flyout.standby}</div>
                    <div className="hf-track">
                      <span className="hf-fill hf-fill--slate" style={{ width: '65%' }} />
                    </div>
                  </div>
                </div>

                <div className="hf-note">{t.flyout.notFound}</div>
                <div className="hf-foot">
                  <span>{t.flyout.clickHint}</span>
                  <span>{t.flyout.quit}</span>
                </div>
              </div>
            )}

            {island === 'media' && (
              <div className="hero-flyout" aria-label={t.aria.mediaFlyout}>
                <div className="hf-head">
                  <div className="hf-brand">
                    <VyltMark size={20} mood="media" />
                    <strong>{t.stageTabs.media}</strong>
                  </div>
                  <span className="hf-session-pill">Spotify</span>
                </div>

                <div className="hf-media-box">
                  <div className="hf-media-top">
                    <div className="hf-cover" aria-hidden="true" />
                    <div className="hf-media-meta">
                      <span className="hf-now-tag">{t.flyout.nowPlaying}</span>
                      <strong>Midnight City</strong>
                      <span>M83 · Hurry Up, We&apos;re Dreaming</span>
                    </div>
                  </div>
                  <div className="hf-track hf-track--seek">
                    <span className="hf-fill hf-fill--cyan" style={{ width: '44%' }} />
                  </div>
                  <div className="hf-seek-row">
                    <span>1:42</span>
                    <span>4:03</span>
                  </div>
                  <div className="hf-transport">
                    <Shuffle size={14} className="c-muted" aria-hidden="true" />
                    <SkipBack size={15} aria-hidden="true" />
                    <button
                      type="button"
                      className="hf-play-btn"
                      aria-label={playing ? t.aria.pause : t.aria.play}
                      onClick={() => setPlaying((v) => !v)}
                    >
                      {playing ? <Pause size={15} /> : <Play size={15} />}
                    </button>
                    <SkipForward size={15} aria-hidden="true" />
                    <Repeat size={14} className="c-muted" aria-hidden="true" />
                  </div>
                </div>

                <div className="hf-mixer-box">
                  <div className="hf-out-row">
                    <span className="hf-ico"><Headphones size={14} className="c-cyan" aria-hidden="true" /></span>
                    <div className="hf-out-copy">
                      <strong>MCHOSE V9 PRO</strong>
                      <span>2.4 GHz</span>
                    </div>
                    <span className="hf-batt-pill">82% ⚡</span>
                    <span className="hf-icon-btn" aria-hidden="true"><Mic size={13} /></span>
                  </div>

                  <div className="hf-vol-line">
                    <Volume2 size={13} className="c-muted" aria-hidden="true" />
                    <div className="hf-track"><span className="hf-fill hf-fill--cyan" style={{ width: '72%' }} /></div>
                    <span>72%</span>
                  </div>

                  <div className="hf-tabs-3">
                    <span><Headphones size={11} aria-hidden="true" /> {t.flyout.outputs} (2)</span>
                    <span><Mic size={11} aria-hidden="true" /> Mic (2)</span>
                    <span className="is-on"><SlidersHorizontal size={11} aria-hidden="true" /> Mixer (2)</span>
                  </div>

                  <div className="hf-app-bar">
                    <div><span>Spotify</span><strong>85%</strong></div>
                    <div className="hf-track"><span className="hf-fill hf-fill--cyan" style={{ width: '85%' }} /></div>
                  </div>
                  <div className="hf-app-bar">
                    <div><span>Discord</span><strong>65%</strong></div>
                    <div className="hf-track"><span className="hf-fill hf-fill--emerald" style={{ width: '65%' }} /></div>
                  </div>
                </div>
              </div>
            )}

            {island === 'hardware' && (
              <div className="hero-flyout" aria-label={t.aria.hardwareFlyout}>
                <div className="hf-head">
                  <div className="hf-brand">
                    <VyltMark size={20} mood="charging" />
                    <strong>{t.stageTabs.hardware}</strong>
                  </div>
                  <span className="hf-chip">1s · LOCAL</span>
                </div>

                <div className="hf-grid">
                  <div className="hf-card">
                    <div className="hf-card-top">
                      <span className="hf-hw-id"><Cpu size={13} className="c-cyan" aria-hidden="true" /> CPU</span>
                      <span className="hf-chip">45°C</span>
                    </div>
                    <div className="hf-hw-big">9%</div>
                    <div className="hf-sub">4650 MHz · 16T</div>
                    <div className="hf-bars hf-bars--sm" aria-hidden="true">
                      {CPU_BARS.map((h, i) => (
                        <span key={i} className="hf-bar hf-bar--cyan"><i style={{ height: `${h}%` }} /></span>
                      ))}
                    </div>
                  </div>

                  <div className="hf-card">
                    <div className="hf-card-top">
                      <span className="hf-hw-id"><MemoryStick size={13} className="c-violet" aria-hidden="true" /> RAM</span>
                      <span className="hf-chip">DDR5</span>
                    </div>
                    <div className="hf-hw-big">55%</div>
                    <div className="hf-sub">17.4 / 32 GB</div>
                    <div className="hf-bars hf-bars--sm" aria-hidden="true">
                      {RAM_BARS.map((h, i) => (
                        <span key={i} className="hf-bar hf-bar--cyan"><i style={{ height: `${h}%` }} /></span>
                      ))}
                    </div>
                  </div>
                </div>

                <div className="hf-card hf-card--wide">
                  <div className="hf-card-top">
                    <div>
                      <div className="hf-name">AMD Radeon RX 7800 XT</div>
                      <div className="hf-sub">42 W · 1840 MHz · 1120 RPM</div>
                    </div>
                    <span className="hf-chip">47°C</span>
                  </div>
                  <div className="hf-gpu-split">
                    <div className="hf-gpu-bars">
                      <div className="hf-app-bar">
                        <div><span>GPU</span><strong>3%</strong></div>
                        <div className="hf-track"><span className="hf-fill hf-fill--cyan" style={{ width: '9%' }} /></div>
                      </div>
                      <div className="hf-app-bar">
                        <div><span>VRAM</span><strong>3.9 / 16 GB</strong></div>
                        <div className="hf-track"><span className="hf-fill hf-fill--emerald" style={{ width: '26%' }} /></div>
                      </div>
                    </div>
                    <div className="hf-bars hf-bars--sm" aria-hidden="true">
                      {GPU_BARS.map((h, i) => (
                        <span key={i} className="hf-bar hf-bar--cyan"><i style={{ height: `${h}%` }} /></span>
                      ))}
                    </div>
                  </div>
                </div>

                <div className="hf-card hf-card--wide">
                  <div className="hf-ssd-line">
                    <HardDrive size={12} className="c-amber" aria-hidden="true" />
                    <span className="hf-chip">NVMe</span>
                    <span className="hf-ssd-name">WD Black SN850X 2TB</span>
                    <strong>44°C</strong>
                  </div>
                  <div className="hf-ssd-line">
                    <HardDrive size={12} className="c-muted" aria-hidden="true" />
                    <span className="hf-chip">NVMe</span>
                    <span className="hf-ssd-name">Samsung 980 PRO 1TB</span>
                    <strong>39°C</strong>
                  </div>
                </div>
              </div>
            )}

            {island === 'study' && (
              <div className="hero-flyout" aria-label={t.aria.studyFlyout}>
                <div className="hf-head">
                  <div className="hf-brand">
                    <VyltMark size={20} mood="focus" />
                    <strong>{t.stageTabs.study}</strong>
                  </div>
                  <span className="hf-chip">{t.flyout.studyCycle}</span>
                </div>

                <div className="hf-study-hero">
                  <div className="hf-ring-wrap" aria-hidden="true">
                    <svg viewBox="0 0 88 88" width="84" height="84" className="hf-ring-svg">
                      <circle cx="44" cy="44" r="37" className="hf-ring-bg" />
                      <circle
                        cx="44"
                        cy="44"
                        r="37"
                        className="hf-ring-fg"
                        strokeDasharray={232.48}
                        strokeDashoffset={58.12}
                      />
                    </svg>
                    <span className="hf-ring-time">25:00</span>
                  </div>
                  <div className="hf-study-meta">
                    <span className="hf-study-phase">{t.flyout.studyPhase}</span>
                    <strong>{t.flyout.studyTask}</strong>
                    <span>{t.flyout.studyGoal}</span>
                    <div className="hf-study-badges">
                      <span className="hf-gh-badge">
                        <GitCommitHorizontal size={11} aria-hidden="true" /> {t.flyout.studyCommitsBadge}
                      </span>
                    </div>
                  </div>
                </div>

                <div className="hf-grid">
                  <div className="hf-card">
                    <div className="hf-card-top">
                      <span className="hf-hw-id"><Flame size={13} className="c-amber" aria-hidden="true" /> Streak</span>
                      <span className="hf-chip">7d</span>
                    </div>
                    <div className="hf-name">{t.flyout.studyStreak}</div>
                    <div className="hf-sub">100% local · study.json</div>
                  </div>
                  <div className="hf-card">
                    <div className="hf-card-top">
                      <span className="hf-hw-id"><BellOff size={13} className="c-violet" aria-hidden="true" /> DND</span>
                      <span className="hf-chip">ON</span>
                    </div>
                    <div className="hf-name">{t.flyout.studyMode}</div>
                    <div className="hf-sub">{t.flyout.studyModeOn}</div>
                  </div>
                </div>

                <div className="hf-card hf-card--wide">
                  <div className="hf-app-bar" style={{ marginTop: 0 }}>
                    <div><span>{t.flyout.studyGoal}</span><strong>75%</strong></div>
                    <div className="hf-track"><span className="hf-fill hf-fill--violet" style={{ width: '75%' }} /></div>
                  </div>
                </div>
              </div>
            )}

            {/* Signature Floating Crisp White Windows 11 Notification Toast */}
            <div key={island} className="hero-toast" role="status">
              <div className="hero-toast-ico">
                <VyltMark
                  size={20}
                  mood={
                    island === 'study'
                      ? 'focus'
                      : island === 'media'
                        ? 'media'
                        : island === 'hardware'
                          ? 'charging'
                          : 'idle'
                  }
                />
              </div>
              <div className="hero-toast-body">
                <div className="hero-toast-head">
                  <strong>{toast.title}</strong>
                  <span>{toast.time}</span>
                </div>
                <p>{toast.body}</p>
              </div>
            </div>
          </div>

          {/* Interactive 4-Island Windows 11 Taskbar at Base of Aurora Stage */}
          <div className="hero-taskbar" role="group" aria-label={t.aria.taskbar}>
            <button
              type="button"
              className={`htb-island htb-island--media ${island === 'media' ? 'is-active' : ''}`}
              aria-pressed={island === 'media'}
              onClick={() => setIsland('media')}
            >
              <span className="htb-art" aria-hidden="true" />
              <span className="htb-track">
                <strong>Midnight City</strong>
                <em>M83 · Spotify</em>
              </span>
              <span className="htb-ctrl" aria-hidden="true">
                <SkipBack size={11} />
                {playing ? <Pause size={12} /> : <Play size={12} />}
                <SkipForward size={11} />
              </span>
              <span className="htb-hs-chip">
                <Headphones size={10} aria-hidden="true" /> 82%
              </span>
            </button>

            <button
              type="button"
              className={`htb-island htb-island--hw ${island === 'hardware' ? 'is-active' : ''}`}
              aria-pressed={island === 'hardware'}
              onClick={() => setIsland('hardware')}
            >
              <span><Cpu size={12} className="c-cyan" aria-hidden="true" /> 9% <em>45°C</em></span>
              <span><MemoryStick size={12} className="c-violet" aria-hidden="true" /> 55%</span>
              <span><Monitor size={12} className="c-emerald" aria-hidden="true" /> 47°C</span>
            </button>

            <button
              type="button"
              className={`htb-island htb-island--study ${island === 'study' ? 'is-active' : ''}`}
              aria-pressed={island === 'study'}
              onClick={() => setIsland('study')}
            >
              <Timer size={12} className="c-violet" aria-hidden="true" />
              <span>25:00</span>
              <em className="htb-study-tag">{t.stageTabs.study}</em>
            </button>

            <button
              type="button"
              className={`htb-island htb-island--batt ${island === 'battery' ? 'is-active' : ''}`}
              aria-pressed={island === 'battery'}
              onClick={() => setIsland('battery')}
            >
              <VyltMark size={15} />
              <span className="htb-sep" aria-hidden="true" />
              <span className="c-cyan"><Mouse size={12} aria-hidden="true" /> 35%</span>
              <span className="c-cyan"><Headphones size={12} aria-hidden="true" /> 82% <Zap size={9} aria-hidden="true" /></span>
              <span className="c-emerald"><Keyboard size={12} aria-hidden="true" /> 100% <Check size={10} aria-hidden="true" /></span>
            </button>
          </div>
        </div>
        <p className="hero-stage-caption">{t.taskbarHint}</p>
      </div>
    </section>
  );
};
