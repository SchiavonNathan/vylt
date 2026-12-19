import React, { useState } from 'react';
import { Translation } from '../i18n';

interface FootprintSectionProps {
  t: Translation['footprint'];
}

type ShotKey = 'dark' | 'light' | 'hardware' | 'media' | 'settings';

const SHOTS: Record<ShotKey, string> = {
  dark: './assets/screenshots/flyout-dark.png',
  light: './assets/screenshots/flyout-light.png',
  hardware: './assets/screenshots/hw-flyout.png',
  media: './assets/screenshots/media-flyout.png',
  settings: './assets/screenshots/settings.png',
};

export const FootprintSection: React.FC<FootprintSectionProps> = ({ t }) => {
  const [shot, setShot] = useState<ShotKey>('dark');
  const keys: ShotKey[] = ['dark', 'light', 'hardware', 'media', 'settings'];

  return (
    <section id="visao-geral" className="band-dark">
      <div className="wrap">
        <div className="sec-head">
          <div className="sec-eyebrow">{t.kicker}</div>
          <h2 className="sec-h2">
            {t.titleBefore} <em>{t.titleItalic}</em> {t.titleAfter}
          </h2>
        </div>

        <div className="footprint-split">
          {/* Left: Bloatware Comparison + 3 Engineering Pillars */}
          <div className="footprint-col">
            <div className="compare-card">
              <div className="compare-row compare-row--vylt">
                <div className="compare-top">
                  <span className="compare-tag">
                    <i className="pulse-dot" aria-hidden="true" /> VYLT.EXE
                  </span>
                  <strong className="compare-big c-emerald">{t.vyltBig}</strong>
                </div>
                <p>{t.vyltCaption}</p>
                <div className="compare-bar" aria-hidden="true">
                  <span className="compare-fill compare-fill--vylt" style={{ width: '5%' }} />
                </div>
              </div>

              <div className="compare-row compare-row--bloat">
                <div className="compare-top">
                  <span className="compare-tag compare-tag--muted">VENDOR SUITES</span>
                  <strong className="compare-big c-muted">{t.bloatBig}</strong>
                </div>
                <p>{t.bloatCaption}</p>
                <div className="compare-bar" aria-hidden="true">
                  <span className="compare-fill compare-fill--bloat" style={{ width: '92%' }} />
                </div>
                <div className="compare-apps">{t.bloatList}</div>
              </div>
            </div>

            <div className="eng-rows">
              {t.rows.map((row, idx) => (
                <div key={idx} className="eng-row">
                  <span className="eng-label">{row.label}</span>
                  <h3>{row.title}</h3>
                  <p>{row.desc}</p>
                </div>
              ))}
            </div>
          </div>

          {/* Right: Always-Visible Real Windows 11 Captures Showcase */}
          <div className="captures-card">
            <div className="captures-top">
              <span className="captures-kicker">{t.galleryLabel}</span>
              <div className="captures-tabs" role="tablist" aria-label={t.galleryLabel}>
                {keys.map((key) => (
                  <button
                    key={key}
                    type="button"
                    role="tab"
                    aria-selected={shot === key}
                    className={shot === key ? 'is-on' : ''}
                    onClick={() => setShot(key)}
                  >
                    {t.galleryTabs[key]}
                  </button>
                ))}
              </div>
            </div>

            <div className={`captures-stage ${shot === 'light' ? 'is-light' : ''}`}>
              <img
                src={SHOTS[shot]}
                alt={`Vylt — ${t.galleryTabs[shot]}`}
                className="captures-img"
              />
            </div>
          </div>
        </div>
      </div>
    </section>
  );
};
