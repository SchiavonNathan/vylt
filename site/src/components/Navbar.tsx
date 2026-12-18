import React, { useEffect, useState } from 'react';
import { Menu, X } from 'lucide-react';
import { Lang, Translation } from '../i18n';
import { REPO_URL } from '../data/devices';
import { VyltMark } from './VyltMark';

interface NavbarProps {
  lang: Lang;
  onChangeLang: (lang: Lang) => void;
  t: Translation['nav'];
}

const SECTION_IDS = ['multimidia', 'hardware', 'playground', 'dispositivos', 'download', 'duvidas'] as const;

export const Navbar: React.FC<NavbarProps> = ({ lang, onChangeLang, t }) => {
  const [activeId, setActiveId] = useState<string>('');
  const [mobileOpen, setMobileOpen] = useState(false);

  useEffect(() => {
    const handleScroll = () => {
      const scrollY = window.scrollY + 180;
      let current = '';
      for (const id of SECTION_IDS) {
        const el = document.getElementById(id);
        if (el && el.offsetTop <= scrollY) {
          current = id;
        }
      }
      setActiveId(current);
    };

    handleScroll();
    window.addEventListener('scroll', handleScroll, { passive: true });
    return () => window.removeEventListener('scroll', handleScroll);
  }, []);

  const navItems = [
    { id: 'multimidia', label: t.features },
    { id: 'hardware', label: t.hardware },
    { id: 'playground', label: t.playground },
    { id: 'dispositivos', label: t.devices },
    { id: 'download', label: t.download },
    { id: 'duvidas', label: t.faq },
  ];

  return (
    <header className="nav-shell">
      <nav className="nav-pill" aria-label="Main navigation">
        <a href="#hero" className="nav-brand">
          <span className="nav-brand-icon">
            <VyltMark size={20} />
          </span>
          <span className="nav-brand-name">Vylt</span>
        </a>

        <div className="nav-capsule" role="list">
          {navItems.map((item) => (
            <a
              key={item.id}
              href={`#${item.id}`}
              className={`nav-link ${activeId === item.id ? 'nav-link--active' : ''}`}
            >
              {item.label}
            </a>
          ))}
        </div>

        <div className="nav-actions">
          <div className="lang-toggle" role="group" aria-label="Language switcher">
            <button
              type="button"
              className={`lang-btn ${lang === 'pt' ? 'lang-btn--active' : ''}`}
              onClick={() => onChangeLang('pt')}
            >
              PT
            </button>
            <button
              type="button"
              className={`lang-btn ${lang === 'en' ? 'lang-btn--active' : ''}`}
              onClick={() => onChangeLang('en')}
            >
              EN
            </button>
          </div>

          <a
            href={REPO_URL}
            target="_blank"
            rel="noreferrer"
            className="nav-ghost-link"
          >
            {t.github}
          </a>

          <a href="#download" className="nav-cta-white">
            {t.cta}
          </a>

          <button
            type="button"
            className="nav-mobile-toggle"
            aria-label="Toggle navigation menu"
            onClick={() => setMobileOpen((v) => !v)}
          >
            {mobileOpen ? <X size={18} /> : <Menu size={18} />}
          </button>
        </div>
      </nav>

      {mobileOpen && (
        <div className="nav-mobile-drawer">
          {navItems.map((item) => (
            <a
              key={item.id}
              href={`#${item.id}`}
              className={`nav-mobile-link ${activeId === item.id ? 'nav-mobile-link--active' : ''}`}
              onClick={() => setMobileOpen(false)}
            >
              {item.label}
            </a>
          ))}
          <div className="nav-mobile-footer">
            <div className="lang-toggle">
              <button
                type="button"
                className={`lang-btn ${lang === 'pt' ? 'lang-btn--active' : ''}`}
                onClick={() => onChangeLang('pt')}
              >
                PT-BR
              </button>
              <button
                type="button"
                className={`lang-btn ${lang === 'en' ? 'lang-btn--active' : ''}`}
                onClick={() => onChangeLang('en')}
              >
                EN
              </button>
            </div>
            <a href={REPO_URL} target="_blank" rel="noreferrer" className="nav-ghost-link">
              GitHub ↗
            </a>
          </div>
        </div>
      )}
    </header>
  );
};
