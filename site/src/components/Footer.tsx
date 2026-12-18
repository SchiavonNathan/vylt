import React from 'react';
import { Lang, Translation } from '../i18n';
import {
  ISSUES_URL,
  LICENSE_URL,
  PRIVACY_URL,
  RELEASES_URL,
  REPO_URL,
} from '../data/devices';
import { VyltMark } from './VyltMark';

interface FooterProps {
  lang: Lang;
  onChangeLang: (lang: Lang) => void;
  t: Translation['footer'];
}

export const Footer: React.FC<FooterProps> = ({ lang, onChangeLang, t }) => {
  return (
    <footer className="site-footer">
      <div className="container">
        <div className="footer-grid">
          <div className="footer-brand-col">
            <a href="#hero" className="footer-logo">
              <VyltMark size={22} />
              <strong>Vylt</strong>
            </a>
            <p className="footer-tagline">{t.tagline}</p>
            <a href={ISSUES_URL} target="_blank" rel="noreferrer" className="footer-support-link">
              {t.supportLink}
            </a>
          </div>

          <div className="footer-col">
            <h4>{t.colProduct}</h4>
            <a href="#multimidia">{t.links.features}</a>
            <a href="#hardware">{t.links.hardware}</a>
            <a href="#playground">{t.links.playground}</a>
            <a href="#dispositivos">{t.links.devices}</a>
            <a href="#download">{t.links.download}</a>
          </div>

          <div className="footer-col">
            <h4>{t.colResources}</h4>
            <a href={RELEASES_URL} target="_blank" rel="noreferrer">{t.links.releases}</a>
            <a href={ISSUES_URL} target="_blank" rel="noreferrer">{t.links.reportDevice}</a>
            <a href={REPO_URL} target="_blank" rel="noreferrer">{t.links.sourceCode}</a>
          </div>

          <div className="footer-col">
            <h4>{t.colLegal}</h4>
            <a href={PRIVACY_URL} target="_blank" rel="noreferrer">{t.links.privacy}</a>
            <a href={LICENSE_URL} target="_blank" rel="noreferrer">{t.links.license}</a>
          </div>
        </div>

        <div className="footer-bottom">
          <div className="footer-meta-left">
            <span>{t.copyright}</span>
          </div>

          <div className="footer-meta-right">
            <div className="footer-langs">
              <button
                type="button"
                className={lang === 'pt' ? 'is-active' : ''}
                onClick={() => onChangeLang('pt')}
              >
                Português (BR)
              </button>
              <span>·</span>
              <button
                type="button"
                className={lang === 'en' ? 'is-active' : ''}
                onClick={() => onChangeLang('en')}
              >
                English
              </button>
            </div>
            <a href="#hero" className="footer-top-btn">
              {t.backToTop}
            </a>
          </div>
        </div>

        <p className="footer-trademark">{t.trademark}</p>
      </div>
    </footer>
  );
};
