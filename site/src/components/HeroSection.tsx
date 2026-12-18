import React from 'react';
import {
  Check,
  Cpu,
  Gamepad2,
  Headphones,
  Keyboard,
  MemoryStick,
  Monitor,
  Mouse,
  Pause,
  RefreshCw,
  Settings,
  SkipBack,
  SkipForward,
  Zap,
} from 'lucide-react';
import { Translation } from '../i18n';
import { MSI_DOWNLOAD_URL } from '../data/devices';
import { PixelMosaic } from './PixelMosaic';
import { VyltMark } from './VyltMark';

interface HeroSectionProps {
  t: Translation['hero'];
}

export const HeroSection: React.FC<HeroSectionProps> = ({ t }) => {
  return (
    <section id="hero" className="hero-section">
      <div className="hero-ambient" aria-hidden="true" />

      <div className="container hero-copy">
        <a href="#download" className="hero-promo-pill">
          <span className="hero-promo-dot" aria-hidden="true" />
          <span className="hero-promo-tag">{t.badgeTag}</span>
          <span className="hero-promo-text">{t.badgeText}</span>
          <span className="hero-promo-arrow" aria-hidden="true">↓</span>
        </a>

        <h1 className="hero-h1">
          <span className="h1-bright">{t.h1Line1}</span>
          <span className="h1-muted">{t.h1Line2}</span>
        </h1>

        <p className="hero-subtitle">{t.subtitle}</p>

        <div className="hero-cta-row">
          <a href={MSI_DOWNLOAD_URL} className="btn-cyan-glow">
            {t.ctaPrimary}
          </a>
          <a href="#como-funciona" className="btn-text-arrow">
            {t.ctaSecondary}
          </a>
        </div>

        <div className="hero-proof-row">
          <span className="proof-avatars" aria-hidden="true">
            <span className="proof-dot proof-dot--1"><Mouse size={11} /></span>
            <span className="proof-dot proof-dot--2"><Headphones size={11} /></span>
            <span className="proof-dot proof-dot--3"><Cpu size={11} /></span>
          </span>
          <span className="proof-item"><strong>{t.proof1}</strong></span>
          <span className="proof-sep" aria-hidden="true">·</span>
          <span className="proof-item">{t.proof2}</span>
          <span className="proof-sep" aria-hidden="true">·</span>
          <span className="proof-item">{t.proof3}</span>
        </div>
      </div>

      {/* Signature FinBot-inspired Pixel-Mosaic Stage + Overlapping Vylt Flyout & 3-Island Taskbar */}
      <div className="container hero-stage-wrap">
        <div className="hero-stage">
          <div className="hero-mosaic-backdrop">
            <PixelMosaic variant="hero" />
          </div>

          <div className="hero-mockup-cluster">
            {/* Authentic Vylt Nordic Bento Flyout */}
            <div className="vylt-flyout-card" aria-label="Vylt Battery Flyout Preview">
              <div className="vylt-flyout-top">
                <div className="vylt-flyout-brand">
                  <VyltMark size={20} />
                  <strong>Vylt</strong>
                  <span className="vylt-flyout-count">{t.flyoutActive}</span>
                </div>
                <div className="vylt-flyout-tools">
                  <span className="vylt-icon-btn"><RefreshCw size={13} /></span>
                  <span className="vylt-icon-btn"><Settings size={13} /></span>
                </div>
              </div>

              {/* Hero Lowest-Battery Card with Emerald Sparkline */}
              <div className="vylt-lowest-card">
                <div className="vylt-lowest-main">
                  <div className="vylt-lowest-meta">
                    <span className="vylt-lowest-badge-icon"><Mouse size={13} /></span>
                    <span className="vylt-lowest-label">{t.lowestBattery}</span>
                    <span className="vylt-brand-chip">⚡ ATK</span>
                  </div>
                  <div className="vylt-lowest-title">
                    ATK / Compx Wireless <span>· 35%</span>
                  </div>
                  <div className="vylt-lowest-sub">2.4 GHz</div>
                </div>
                <svg className="vylt-sparkline" viewBox="0 0 110 42" aria-hidden="true">
                  <defs>
                    <linearGradient id="sparkFill" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stopColor="#34D399" stopOpacity="0.34" />
                      <stop offset="100%" stopColor="#34D399" stopOpacity="0" />
                    </linearGradient>
                  </defs>
                  <path d="M4,6 Q52,18 102,34 L102,42 L4,42 Z" fill="url(#sparkFill)" />
                  <path d="M4,6 Q52,18 102,34" fill="none" stroke="#34D399" strokeWidth="2.4" strokeLinecap="round" />
                  <circle cx="102" cy="34" r="3.5" fill="#34D399" />
                </svg>
                <div className="vylt-bar-track vylt-bar-track--full">
                  <div className="vylt-bar-fill vylt-bar-fill--amber" style={{ width: '35%' }} />
                </div>
              </div>

              {/* 2x2 Nordic Bento Grid */}
              <div className="vylt-bento-grid">
                <div className="vylt-dev-card">
                  <div className="vylt-dev-head">
                    <div className="vylt-dev-icons">
                      <span className="vylt-dev-ico"><Headphones size={14} /></span>
                      <span className="vylt-emblem">MC</span>
                    </div>
                    <div className="vylt-dev-pct">
                      <strong>82%</strong>
                      <span className="tone-cyan">{t.charging}</span>
                    </div>
                  </div>
                  <div className="vylt-dev-name">MCHOSE V9 PRO</div>
                  <div className="vylt-dev-sub">{t.charging} · 2.4 GHz</div>
                  <div className="vylt-bar-track">
                    <div className="vylt-bar-fill vylt-bar-fill--cyan" style={{ width: '82%' }} />
                  </div>
                </div>

                <div className="vylt-dev-card">
                  <div className="vylt-dev-head">
                    <div className="vylt-dev-icons">
                      <span className="vylt-dev-ico">🎧</span>
                      <span className="vylt-emblem">G</span>
                    </div>
                    <div className="vylt-dev-pct">
                      <strong>75%</strong>
                      <span className="tone-emerald">{t.twsLabel}</span>
                    </div>
                  </div>
                  <div className="vylt-dev-name">Pixel Buds Pro</div>
                  <div className="vylt-dev-sub">Bluetooth LE</div>
                  <div className="vylt-tws-pills">
                    <span>{t.twsPills[0]}</span>
                    <span>{t.twsPills[1]}</span>
                    <span className="vylt-tws-case">{t.twsPills[2]}</span>
                  </div>
                </div>

                <div className="vylt-dev-card">
                  <div className="vylt-dev-head">
                    <div className="vylt-dev-icons">
                      <span className="vylt-dev-ico"><Keyboard size={14} /></span>
                      <span className="vylt-emblem">K</span>
                    </div>
                    <div className="vylt-dev-pct">
                      <strong>100%</strong>
                      <span className="tone-emerald">✓</span>
                    </div>
                  </div>
                  <div className="vylt-dev-name">Keychron Q1 Max</div>
                  <div className="vylt-dev-sub">{t.fullCharge}</div>
                  <div className="vylt-bar-track">
                    <div className="vylt-bar-fill vylt-bar-fill--emerald" style={{ width: '100%' }} />
                  </div>
                </div>

                <div className="vylt-dev-card">
                  <div className="vylt-dev-head">
                    <div className="vylt-dev-icons">
                      <span className="vylt-dev-ico"><Gamepad2 size={14} /></span>
                      <span className="vylt-emblem">8B</span>
                    </div>
                    <div className="vylt-dev-pct">
                      <strong className="tone-muted">65%</strong>
                      <span className="tone-muted">{t.standby}</span>
                    </div>
                  </div>
                  <div className="vylt-dev-name">8BitDo Ultimate 2.4G</div>
                  <div className="vylt-dev-sub">{t.standby}</div>
                  <div className="vylt-bar-track">
                    <div className="vylt-bar-fill vylt-bar-fill--slate" style={{ width: '65%' }} />
                  </div>
                </div>
              </div>

              <div className="vylt-flyout-note">{t.notFoundLink}</div>
              <div className="vylt-flyout-foot">
                <span>{t.footerHint}</span>
                <span>{t.quitLabel}</span>
              </div>
            </div>

            {/* Floating White Notification Toast */}
            <div className="hero-floating-toast" role="status">
              <div className="toast-icon-box">
                <VyltMark size={20} />
              </div>
              <div className="toast-body">
                <div className="toast-head">
                  <strong>{t.toastTitle}</strong>
                  <span>{t.toastTime}</span>
                </div>
                <p>{t.toastBody}</p>
              </div>
            </div>
          </div>

          {/* Realistic Windows 11 Taskbar Preview showing all 3 Vylt Islands */}
          <div className="win11-taskbar-bar" aria-label="Windows 11 Taskbar with Vylt Widgets">
            <div className="win11-media-island">
              <div className="win11-album-art" aria-hidden="true">
                <div className="album-sun" />
              </div>
              <div className="win11-track-meta">
                <strong>{t.nowPlaying}</strong>
                <span>M83 · Spotify</span>
              </div>
              <div className="win11-media-btns" aria-hidden="true">
                <SkipBack size={12} />
                <Pause size={13} />
                <SkipForward size={12} />
              </div>
              <span className="win11-headset-chip">
                <Headphones size={10} /> 82%
              </span>
              <div className="win11-media-progress">
                <span style={{ width: '44%' }} />
              </div>
            </div>

            <div className="win11-hw-island">
              <span className="win11-hw-pill">
                <Cpu size={12} className="tone-cyan" /> 9% <em className="tone-muted">45°C</em>
              </span>
              <span className="win11-hw-pill">
                <MemoryStick size={12} className="tone-violet" /> 55%
              </span>
              <span className="win11-hw-pill">
                <Monitor size={12} className="tone-emerald" /> 47°C
              </span>
            </div>

            <div className="win11-battery-island">
              <VyltMark size={16} />
              <span className="win11-divider" />
              <span className="win11-pill tone-amber">
                <Mouse size={13} /> 35%
              </span>
              <span className="win11-pill tone-cyan">
                <Headphones size={13} /> 82% <Zap size={10} />
              </span>
              <span className="win11-pill tone-emerald">
                <Keyboard size={13} /> 100% <Check size={11} />
              </span>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
};
