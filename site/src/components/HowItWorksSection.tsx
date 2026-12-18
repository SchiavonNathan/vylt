import React from 'react';
import { CheckCircle2, Feather, Mouse, ShieldCheck, Sparkles } from 'lucide-react';
import { Translation } from '../i18n';
import { PixelMosaic } from './PixelMosaic';
import { VyltMark } from './VyltMark';

interface HowItWorksSectionProps {
  t: Translation['howItWorks'];
}

export const HowItWorksSection: React.FC<HowItWorksSectionProps> = ({ t }) => {
  return (
    <section id="como-funciona" className="section-dark section-how">
      <PixelMosaic variant="divider" />

      <div className="container">
        <div className="section-head">
          <div className="eyebrow">{t.eyebrow}</div>
          <h2 className="two-tone-h2">
            <span className="h2-muted">{t.h2Line1}</span>
            <span className="h2-bright">{t.h2Line2}</span>
          </h2>
          <p className="section-subtitle">{t.subtitle}</p>
        </div>

        {/* Large Dark Rounded 3-Step Pipeline Card (FinBot #registro-automatico pattern!) */}
        <div className="pipeline-card">
          <div className="pipeline-grid">
            {/* Step 1 */}
            <div className="pipeline-step">
              <div className="step-header">
                <span className="step-num">1</span>
                <span className="step-label">{t.step1Title}</span>
              </div>
              <div className="step-event-box">
                <div className="step-event-icon">
                  <Mouse size={17} />
                </div>
                <div className="step-event-copy">
                  <div className="step-event-top">
                    <strong>{t.step1App}</strong>
                    <span>{t.step1Time}</span>
                  </div>
                  <p>{t.step1Body}</p>
                </div>
              </div>
            </div>

            <div className="pipeline-connector" aria-hidden="true" />

            {/* Step 2 */}
            <div className="pipeline-step">
              <div className="step-header">
                <span className="step-num">2</span>
                <span className="step-label">{t.step2Title}</span>
              </div>
              <div className="step-chips-stack">
                {t.step2Chips.map((chip, idx) => (
                  <div key={idx} className="protocol-chip">
                    <span className="protocol-chip-key">{chip.key}</span>
                    <strong className="protocol-chip-val">{chip.val}</strong>
                  </div>
                ))}
              </div>
            </div>

            <div className="pipeline-connector" aria-hidden="true" />

            {/* Step 3: Serrated White Telemetry / Receipt Card */}
            <div className="pipeline-step">
              <div className="step-header">
                <span className="step-num">3</span>
                <span className="step-label">{t.step3Title}</span>
              </div>

              <div className="receipt-stack">
                <div className="serrated-ticket">
                  <div className="ticket-top">
                    <strong className="ticket-brand">Vylt</strong>
                    <span className="ticket-time">{t.ticketTime}</span>
                  </div>
                  <div className="ticket-divider" />
                  <div className="ticket-device">{t.ticketDevice}</div>
                  <div className="ticket-big-readout">35%</div>
                  <div className="ticket-meta-row">
                    <span className="ticket-tag">{t.ticketTag}</span>
                    <span className="ticket-path">{t.ticketMeta}</span>
                  </div>
                  <div className="ticket-verified">
                    <CheckCircle2 size={14} /> {t.ticketVerified}
                  </div>
                </div>

                <div className="ticket-bot-note">
                  <span className="ticket-bot-icon">
                    <VyltMark size={16} />
                  </span>
                  <span>{t.ticketFooter}</span>
                </div>
              </div>
            </div>
          </div>
        </div>

        {/* 2 Horizontal Setup / Highlight Cards underneath */}
        <div className="setup-cards-wrap">
          <p className="setup-cards-caption">{t.setupTitle}</p>
          <div className="setup-cards-grid">
            <div className="setup-card">
              <span className="setup-card-icon setup-card-icon--cyan">
                <Feather size={18} />
              </span>
              <div>
                <strong>{t.setupCard1Title}</strong>
                <p>{t.setupCard1Desc}</p>
              </div>
            </div>

            <div className="setup-card">
              <span className="setup-card-icon setup-card-icon--emerald">
                <Sparkles size={18} />
              </span>
              <div>
                <strong>{t.setupCard2Title}</strong>
                <p>{t.setupCard2Desc}</p>
              </div>
            </div>
          </div>

          <div className="setup-cta-wrap">
            <a href="#download" className="btn-cyan-glow">
              {t.cta}
            </a>
            <p className="setup-footnote">
              <ShieldCheck size={14} /> {t.footnote}
            </p>
          </div>
        </div>
      </div>
    </section>
  );
};
