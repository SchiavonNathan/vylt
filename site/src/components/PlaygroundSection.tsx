import React, { useState } from 'react';
import {
  BellOff,
  Check,
  Gamepad2,
  Headphones,
  Keyboard,
  Link2,
  Minimize2,
  Monitor,
  Moon,
  Mouse,
  Sun,
  Zap,
} from 'lucide-react';
import { Translation } from '../i18n';
import { VyltMark } from './VyltMark';

interface PlaygroundSectionProps {
  t: Translation['playground'];
}

export const PlaygroundSection: React.FC<PlaygroundSectionProps> = ({ t }) => {
  const [simTheme, setSimTheme] = useState<'dark' | 'light'>('dark');
  const [compactBar, setCompactBar] = useState(false);
  const [gameMode, setGameMode] = useState(false);
  const [mousePct, setMousePct] = useState(35);

  const levelTone =
    mousePct <= 10
      ? 'coral'
      : mousePct <= 25
        ? 'amber'
        : mousePct === 100
          ? 'emerald'
          : 'cyan';

  const statusText =
    mousePct <= 10
      ? t.statusCritical
      : mousePct <= 25
        ? t.statusLow
        : mousePct === 100
          ? t.statusFull
          : t.statusNormal;

  const etaText =
    mousePct <= 10
      ? t.etaCritical
      : mousePct <= 25
        ? t.etaLow
        : mousePct === 100
          ? t.etaFull
          : t.etaNormal;

  const sparkEndY = 36 - (mousePct / 100) * 28;

  return (
    <section id="playground" className="section-dark">
      <div className="container">
        <div className="section-head">
          <div className="eyebrow">{t.eyebrow}</div>
          <h2 className="two-tone-h2">
            <span className="h2-muted">{t.h2Line1}</span>
            <span className="h2-bright">{t.h2Line2}</span>
          </h2>
          <p className="section-subtitle">{t.subtitle}</p>
        </div>

        {/* Signature FinBot 3-Column Symmetrical Stage: 3 Left Cards + Center Interactive Simulator + 3 Right Cards */}
        <div className="playground-stage">
          {/* Left 3 Interactive Toggle Cards */}
          <div className="playground-col">
            <button
              type="button"
              className={`glass-goal-card glass-goal-card--sky ${simTheme === 'light' ? 'glass-goal-card--lit' : ''}`}
              onClick={() => setSimTheme((m) => (m === 'dark' ? 'light' : 'dark'))}
            >
              <div className="glass-folder-art glass-folder-art--sky">
                <div className="folder-tab" />
                <div className="folder-sheet">
                  {simTheme === 'dark' ? <Moon size={22} /> : <Sun size={22} />}
                </div>
              </div>
              <div className="glass-goal-head">
                <strong>{t.leftCards[0].title}</strong>
                <span className="tone-cyan">{simTheme === 'dark' ? t.themeDark : t.themeLight}</span>
              </div>
              <div className="glass-goal-bar">
                <span style={{ width: simTheme === 'dark' ? '45%' : '100%', background: '#38BDF8' }} />
              </div>
              <div className="glass-goal-foot">
                <span>{t.leftCards[0].sub}</span>
                <span className="corner-dots" aria-hidden="true"><i /><i /></span>
              </div>
            </button>

            <button
              type="button"
              className={`glass-goal-card glass-goal-card--violet ${compactBar ? 'glass-goal-card--lit' : ''}`}
              onClick={() => setCompactBar((v) => !v)}
            >
              <div className="glass-folder-art glass-folder-art--violet">
                <div className="folder-tab" />
                <div className="folder-sheet">
                  <Minimize2 size={22} />
                </div>
              </div>
              <div className="glass-goal-head">
                <strong>{t.leftCards[1].title}</strong>
                <span className="tone-violet">{compactBar ? t.modeCompact : t.modeAll}</span>
              </div>
              <div className="glass-goal-bar">
                <span style={{ width: compactBar ? '100%' : '58%', background: '#A78BFA' }} />
              </div>
              <div className="glass-goal-foot">
                <span>{t.leftCards[1].sub}</span>
                <span className="corner-dots" aria-hidden="true"><i /><i /></span>
              </div>
            </button>

            <button
              type="button"
              className={`glass-goal-card glass-goal-card--emerald ${gameMode ? 'glass-goal-card--lit' : ''}`}
              onClick={() => setGameMode((v) => !v)}
            >
              <div className="glass-folder-art glass-folder-art--emerald">
                <div className="folder-tab" />
                <div className="folder-sheet">
                  <BellOff size={22} />
                </div>
              </div>
              <div className="glass-goal-head">
                <strong>{t.leftCards[2].title}</strong>
                <span className="tone-emerald">{gameMode ? t.gameModeOn : t.gameModeOff}</span>
              </div>
              <div className="glass-goal-bar">
                <span style={{ width: gameMode ? '100%' : '30%', background: '#34D399' }} />
              </div>
              <div className="glass-goal-foot">
                <span>{t.leftCards[2].sub}</span>
                <span className="corner-dots" aria-hidden="true"><i /><i /></span>
              </div>
            </button>
          </div>

          {/* Center Interactive Vylt Simulator */}
          <div className={`sim-frame ${simTheme === 'light' ? 'sim-frame--light' : ''}`}>
            <div className="sim-top-pills">
              <div className="sim-seg-control">
                <button
                  type="button"
                  className={simTheme === 'dark' ? 'is-active' : ''}
                  onClick={() => setSimTheme('dark')}
                >
                  <Moon size={12} /> {t.themeDark}
                </button>
                <button
                  type="button"
                  className={simTheme === 'light' ? 'is-active' : ''}
                  onClick={() => setSimTheme('light')}
                >
                  <Sun size={12} /> {t.themeLight}
                </button>
              </div>
              <button
                type="button"
                className="sim-density-pill"
                onClick={() => setCompactBar((v) => !v)}
              >
                {compactBar ? t.modeCompact : t.modeAll}
              </button>
            </div>

            <div className="sim-emblem-ring">
              <div className={`sim-emblem-core sim-emblem-core--${levelTone}`}>
                <VyltMark size={30} />
              </div>
            </div>

            <div className="sim-readout-block">
              <span className="sim-readout-label">ATK Wireless</span>
              <div className={`sim-big-pct sim-tone-${levelTone}`}>{mousePct}%</div>
              <div className="sim-eta">{etaText}</div>
            </div>

            {/* Rhythm / Discharge Curve Box */}
            <div className="sim-rhythm-box">
              <div className="sim-rhythm-head">
                <span>Status</span>
                <span className={`sim-tone-${levelTone}`}>{statusText}</span>
              </div>
              <div className="sim-rhythm-track">
                <div
                  className={`sim-rhythm-fill sim-bg-${levelTone}`}
                  style={{ width: `${mousePct}%` }}
                />
              </div>
              <svg viewBox="0 0 220 42" className="sim-mini-curve" aria-hidden="true">
                <path
                  d={`M4,8 Q110,${(8 + sparkEndY) / 2 + 4} 214,${sparkEndY}`}
                  fill="none"
                  stroke={
                    levelTone === 'coral'
                      ? '#F87171'
                      : levelTone === 'amber'
                        ? '#F59E0B'
                        : levelTone === 'emerald'
                          ? '#34D399'
                          : '#38BDF8'
                  }
                  strokeWidth="2.5"
                  strokeLinecap="round"
                />
                <circle
                  cx="214"
                  cy={sparkEndY}
                  r="4"
                  fill={
                    levelTone === 'coral'
                      ? '#F87171'
                      : levelTone === 'amber'
                        ? '#F59E0B'
                        : levelTone === 'emerald'
                          ? '#34D399'
                          : '#38BDF8'
                  }
                />
              </svg>
            </div>

            {/* Interactive Battery Slider + Quick Presets (FinBot's "E se eu gastar hoje?" pattern!) */}
            <div className="sim-control-box">
              <div className="sim-control-head">
                <span>{t.sliderLabel}</span>
                <strong>{mousePct}%</strong>
              </div>
              <input
                type="range"
                min={5}
                max={100}
                value={mousePct}
                onChange={(e) => setMousePct(Number(e.target.value))}
                className={`vylt-slider vylt-slider--${levelTone === 'coral' ? 'coral' : levelTone === 'amber' ? 'orange' : 'cyan'}`}
                aria-label={t.sliderLabel}
              />
              <div className="sim-presets">
                <button type="button" onClick={() => setMousePct(5)} className={mousePct === 5 ? 'is-active' : ''}>
                  {t.presetCritical}
                </button>
                <button type="button" onClick={() => setMousePct(15)} className={mousePct === 15 ? 'is-active' : ''}>
                  {t.presetLow}
                </button>
                <button type="button" onClick={() => setMousePct(35)} className={mousePct === 35 ? 'is-active' : ''}>
                  {t.presetNormal}
                </button>
                <button type="button" onClick={() => setMousePct(100)} className={mousePct === 100 ? 'is-active' : ''}>
                  {t.presetFull}
                </button>
              </div>
            </div>

            {/* Live Windows 11 Taskbar Preview inside simulator */}
            <div className="sim-taskbar-wrap">
              <div className="sim-taskbar-caption">{t.taskbarPreviewLabel}</div>
              <div className={`sim-taskbar-strip ${simTheme === 'light' ? 'sim-taskbar-strip--light' : ''}`}>
                <VyltMark size={14} />
                <span className="sim-tb-sep" />
                {compactBar ? (
                  <span className={`sim-tb-item sim-tone-${levelTone}`}>
                    <Mouse size={13} /> {mousePct}% {mousePct === 100 && <Check size={11} />}
                  </span>
                ) : (
                  <>
                    <span className={`sim-tb-item sim-tone-${levelTone}`}>
                      <Mouse size={13} /> {mousePct}% {mousePct === 100 && <Check size={11} />}
                    </span>
                    <span className="sim-tb-item tone-cyan">
                      <Headphones size={13} /> 82% <Zap size={10} />
                    </span>
                    <span className="sim-tb-item tone-emerald">
                      <Keyboard size={13} /> 100% <Check size={11} />
                    </span>
                    <span className="sim-tb-item tone-muted">
                      <Gamepad2 size={13} /> 65%
                    </span>
                  </>
                )}
              </div>
              {mousePct <= 15 && (
                <div className={`sim-toast-note ${gameMode ? 'sim-toast-note--muted' : 'sim-toast-note--warn'}`}>
                  {gameMode ? t.gameModeToastSuppressed : t.gameModeToastActive}
                </div>
              )}
            </div>
          </div>

          {/* Right 3 Capability Cards */}
          <div className="playground-col">
            <div className="glass-goal-card glass-goal-card--amber">
              <div className="glass-folder-art glass-folder-art--amber">
                <div className="folder-tab" />
                <div className="folder-sheet">
                  <Headphones size={22} />
                </div>
              </div>
              <div className="glass-goal-head">
                <strong>{t.rightCards[0].title}</strong>
                <span className="tone-amber">{t.rightCards[0].badge}</span>
              </div>
              <div className="glass-goal-bar">
                <span style={{ width: '78%', background: '#F59E0B' }} />
              </div>
              <div className="glass-goal-foot">
                <span>{t.rightCards[0].sub}</span>
                <span className="corner-dots" aria-hidden="true"><i /><i /></span>
              </div>
            </div>

            <div className="glass-goal-card glass-goal-card--coral">
              <div className="glass-folder-art glass-folder-art--coral">
                <div className="folder-tab" />
                <div className="folder-sheet">
                  <Link2 size={22} />
                </div>
              </div>
              <div className="glass-goal-head">
                <strong>{t.rightCards[1].title}</strong>
                <span className="tone-coral">{t.rightCards[1].badge}</span>
              </div>
              <div className="glass-goal-bar">
                <span style={{ width: '90%', background: '#FB7185' }} />
              </div>
              <div className="glass-goal-foot">
                <span>{t.rightCards[1].sub}</span>
                <span className="corner-dots" aria-hidden="true"><i /><i /></span>
              </div>
            </div>

            <div className="glass-goal-card glass-goal-card--teal">
              <div className="glass-folder-art glass-folder-art--teal">
                <div className="folder-tab" />
                <div className="folder-sheet">
                  <Monitor size={22} />
                </div>
              </div>
              <div className="glass-goal-head">
                <strong>{t.rightCards[2].title}</strong>
                <span className="tone-emerald">{t.rightCards[2].badge}</span>
              </div>
              <div className="glass-goal-bar">
                <span style={{ width: '100%', background: '#2DD4BF' }} />
              </div>
              <div className="glass-goal-foot">
                <span>{t.rightCards[2].sub}</span>
                <span className="corner-dots" aria-hidden="true"><i /><i /></span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
};
