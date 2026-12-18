import React from 'react';
import { Check, Download, ShieldCheck } from 'lucide-react';
import { Translation } from '../i18n';
import { EXE_DOWNLOAD_URL, MSI_DOWNLOAD_URL, RELEASES_URL } from '../data/devices';
import { PixelMosaic } from './PixelMosaic';

interface InstallSectionProps {
  t: Translation['install'];
}

export const InstallSection: React.FC<InstallSectionProps> = ({ t }) => {
  return (
    <section id="download" className="section-dark">
      <div className="container">
        <div className="section-head">
          <div className="eyebrow">{t.eyebrow}</div>
          <h2 className="two-tone-h2">
            <span className="h2-muted">{t.h2Line1}</span>
            <span className="h2-bright">{t.h2Line2}</span>
          </h2>
          <p className="section-subtitle">{t.subtitle}</p>
          <div className="install-free-pill">{t.freePill}</div>
        </div>

        {/* 2 Side-by-Side Elevated Edition Cards (FinBot #planos architecture) */}
        <div className="editions-grid">
          {/* Card 1: Direct Installer */}
          <div className="edition-card">
            <div className="edition-head">
              <div>
                <span className="edition-tag">{t.standalone.tag}</span>
                <h3>{t.standalone.name}</h3>
              </div>
              <span className="edition-icon-box">
                <Download size={18} />
              </span>
            </div>

            <div className="edition-price-row">
              <strong>{t.standalone.price}</strong>
              <span>{t.standalone.priceSub}</span>
            </div>

            <p className="edition-desc">{t.standalone.desc}</p>

            <ul className="edition-list">
              {t.standalone.features.map((feat, idx) => (
                <li key={idx}>
                  <Check size={15} className="edition-check" />
                  <span>{feat}</span>
                </li>
              ))}
            </ul>

            <div className="edition-actions">
              <a href={MSI_DOWNLOAD_URL} className="btn-edition-dark">
                <Download size={16} /> {t.standalone.ctaPrimary}
              </a>
              <a href={EXE_DOWNLOAD_URL} className="edition-sub-link">
                {t.standalone.ctaSecondary} →
              </a>
            </div>
          </div>

          {/* Card 2: Microsoft Store — Elevated + Pixel-Mosaic Top Glow */}
          <div className="edition-card edition-card--featured">
            <div className="edition-mosaic-cap">
              <PixelMosaic variant="card" />
              <div className="edition-mosaic-overlay">
                <span className="edition-rec-pill">{t.store.badge}</span>
                <span className="edition-arch-pill">{t.store.cornerPill}</span>
              </div>
            </div>

            <div className="edition-featured-body">
              <div className="edition-head">
                <div>
                  <span className="edition-tag edition-tag--cyan">{t.store.tag}</span>
                  <h3>{t.store.name}</h3>
                </div>
                <span className="edition-icon-box edition-icon-box--cyan">
                  <ShieldCheck size={18} />
                </span>
              </div>

              <div className="edition-price-row">
                <strong>{t.store.price}</strong>
                <span>{t.store.priceSub}</span>
              </div>

              <p className="edition-desc">{t.store.desc}</p>

              <ul className="edition-list">
                {t.store.features.map((feat, idx) => (
                  <li key={idx}>
                    <Check size={15} className="edition-check edition-check--cyan" />
                    <span>{feat}</span>
                  </li>
                ))}
              </ul>

              <div className="edition-actions">
                <a href={RELEASES_URL} target="_blank" rel="noreferrer" className="btn-edition-cyan">
                  {t.store.ctaPrimary}
                </a>
                <p className="edition-upgrade-note">{t.store.ctaNote}</p>
              </div>
            </div>
          </div>
        </div>

        {/* 3-Column Trust Strip */}
        <div className="trust-strip-3">
          {t.trust.map((item, idx) => (
            <div key={idx} className="trust-strip-item">
              <strong>{item.title}</strong>
              <p>{item.desc}</p>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
};
