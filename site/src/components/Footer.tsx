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
    <footer className="colophon">
      <div className="wrap">
        <div className="colophon-top">
          <div className="colophon-id">
            <a href="#hero" className="brand-lockup">
              <VyltMark size={22} />
              <span className="brand-word">Vylt</span>
            </a>
            <p>{t.tagline}</p>
          </div>

          <div className="colophon-links">
            <a href={RELEASES_URL} target="_blank" rel="noreferrer">{t.links.releases}</a>
            <a href={ISSUES_URL} target="_blank" rel="noreferrer">{t.links.report}</a>
            <a href={REPO_URL} target="_blank" rel="noreferrer">{t.links.source}</a>
            <a href={PRIVACY_URL} target="_blank" rel="noreferrer">{t.links.privacy}</a>
            <a href={LICENSE_URL} target="_blank" rel="noreferrer">{t.links.license}</a>
          </div>
        </div>

        <div className="colophon-bottom">
          <span>{t.copyright}</span>

          <div className="colophon-lang">
            <button type="button" className={lang === 'pt' ? 'is-on' : ''} onClick={() => onChangeLang('pt')}>
              Português (BR)
            </button>
            <span>/</span>
            <button type="button" className={lang === 'en' ? 'is-on' : ''} onClick={() => onChangeLang('en')}>
              English
            </button>
          </div>
        </div>

        <p className="colophon-tm">{t.trademark}</p>
      </div>
    </footer>
  );
};
