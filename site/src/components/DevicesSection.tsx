import React from 'react';
import { Lock } from 'lucide-react';
import { BRAND_GRID, DEVICES_README_URL } from '../data/devices';
import { Translation } from '../i18n';

interface DevicesSectionProps {
  t: Translation['devices'];
}

export const DevicesSection: React.FC<DevicesSectionProps> = ({ t }) => {
  return (
    <section id="dispositivos" className="section-light-band">
      <div className="container">
        <div className="brands-header-split">
          <div className="brands-header-left">
            <div className="eyebrow-light">{t.eyebrow}</div>
            <h2 className="light-band-h2">{t.h2}</h2>
          </div>

          <div className="brands-header-right">
            <p className="light-band-p">{t.p1}</p>
            <div className="light-security-note">
              <Lock size={14} />
              <span>{t.securityNote}</span>
            </div>
            <a
              href={DEVICES_README_URL}
              target="_blank"
              rel="noreferrer"
              className="light-action-link"
            >
              {t.githubLink}
            </a>
          </div>
        </div>

        {/* Crisp 7x5 Monochrome Brand Emblem Grid (35 official Vylt emblems) */}
        <div className="brands-grid-surface" role="list" aria-label={t.h2}>
          {BRAND_GRID.map((brand) => (
            <div key={brand.id} className="brand-grid-cell" role="listitem">
              <div className="brand-logo-wrap">
                <img
                  src={`./assets/brands/${brand.file}`}
                  alt={brand.name}
                  loading="lazy"
                  className={`brand-logo-img ${brand.wide ? 'brand-logo-img--wide' : ''}`}
                />
              </div>
              <span className="brand-logo-name">{brand.name}</span>
            </div>
          ))}
        </div>

        <p className="brands-grid-footnote">{t.p2}</p>
      </div>
    </section>
  );
};
