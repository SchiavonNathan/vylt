import React, { useState } from 'react';
import { Minus, Plus, ShieldCheck } from 'lucide-react';
import { Translation } from '../i18n';
import { ISSUES_URL, PRIVACY_URL } from '../data/devices';

interface FaqSectionProps {
  t: Translation['faq'];
}

export const FaqSection: React.FC<FaqSectionProps> = ({ t }) => {
  const [openIdx, setOpenIdx] = useState<number | null>(0);

  return (
    <section id="duvidas" className="band-dark">
      <div className="wrap">
        <div className="faq-grid">
          <div className="faq-aside">
            <div className="section-eyebrow">{t.kicker}</div>
            <h2 className="section-h2">{t.title}</h2>
            <p className="section-lead">{t.subtitle}</p>

            <div className="privacy-box">
              <div className="privacy-head">
                <ShieldCheck size={16} aria-hidden="true" />
                <strong>{t.privacyTitle}</strong>
              </div>
              <p>{t.privacyBody}</p>
              <div className="privacy-links">
                <a href={PRIVACY_URL} target="_blank" rel="noreferrer">{t.privacyLink}</a>
                <a href={ISSUES_URL} target="_blank" rel="noreferrer">{t.issueLink}</a>
              </div>
            </div>
          </div>

          <div className="faq-list">
            {t.items.map((item, idx) => {
              const isOpen = openIdx === idx;
              const btnId = `faq-trigger-${idx}`;
              const panelId = `faq-panel-${idx}`;
              return (
                <div key={idx} className={`faq-entry ${isOpen ? 'is-open' : ''}`}>
                  <button
                    id={btnId}
                    type="button"
                    className="faq-trigger"
                    aria-expanded={isOpen}
                    aria-controls={panelId}
                    onClick={() => setOpenIdx(isOpen ? null : idx)}
                  >
                    <span>{item.q}</span>
                    <span className="faq-sign" aria-hidden="true">
                      {isOpen ? <Minus size={16} /> : <Plus size={16} />}
                    </span>
                  </button>
                  {isOpen && (
                    <div id={panelId} className="faq-answer" role="region" aria-labelledby={btnId}>
                      <p>{item.a}</p>
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        </div>
      </div>
    </section>
  );
};
