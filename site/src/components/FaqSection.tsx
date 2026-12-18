import React, { useState } from 'react';
import { ChevronDown, ShieldCheck } from 'lucide-react';
import { Translation } from '../i18n';
import { MSI_DOWNLOAD_URL, PRIVACY_URL } from '../data/devices';

interface FaqSectionProps {
  t: Translation['faq'];
}

export const FaqSection: React.FC<FaqSectionProps> = ({ t }) => {
  const [openIdx, setOpenIdx] = useState<number | null>(0);
  const [showAll, setShowAll] = useState(false);

  const visibleItems = showAll ? t.items : t.items.slice(0, 5);

  return (
    <section id="duvidas" className="section-dark section-faq">
      <div className="container container--narrow">
        <div className="section-head">
          <h2 className="two-tone-h2">
            <span className="h2-muted">{t.h2Line1}</span>
            <span className="h2-bright">{t.h2Line2}</span>
          </h2>
        </div>

        <div className="faq-list">
          {visibleItems.map((item, idx) => {
            const isOpen = openIdx === idx;
            return (
              <div key={idx} className={`faq-item ${isOpen ? 'faq-item--open' : ''}`}>
                <button
                  type="button"
                  className="faq-trigger"
                  aria-expanded={isOpen}
                  onClick={() => setOpenIdx(isOpen ? null : idx)}
                >
                  <span>{item.q}</span>
                  <ChevronDown size={18} className="faq-chevron" />
                </button>
                {isOpen && (
                  <div className="faq-answer">
                    <p>{item.a}</p>
                  </div>
                )}
              </div>
            );
          })}
        </div>

        {t.items.length > 5 && (
          <div className="faq-more-wrap">
            <button
              type="button"
              className="btn-ghost-pill"
              onClick={() => setShowAll((v) => !v)}
            >
              {showAll ? t.showLess : t.showAll}
            </button>
          </div>
        )}

        {/* Privacy Shield Statement + Glowing Cyan CTA Bar (FinBot pattern) */}
        <div className="faq-privacy-bar">
          <div className="faq-privacy-copy">
            <div className="faq-privacy-line">
              <ShieldCheck size={18} className="faq-shield-ico" />
              <span>{t.privacyStatement}</span>
            </div>
            <a href={PRIVACY_URL} target="_blank" rel="noreferrer" className="faq-privacy-link">
              {t.privacyLink}
            </a>
          </div>

          <a href={MSI_DOWNLOAD_URL} className="btn-cyan-glow">
            {t.cta}
          </a>
        </div>
      </div>
    </section>
  );
};
