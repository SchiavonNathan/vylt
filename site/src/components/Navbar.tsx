import React, { useEffect, useState } from 'react';
import { ArrowDownToLine, Github, Menu, X } from 'lucide-react';
import { Lang, Translation } from '../i18n';
import { MSI_DOWNLOAD_URL, REPO_URL } from '../data/devices';
import { VyltMark } from './VyltMark';

interface NavbarProps {
  lang: Lang;
  onChangeLang: (lang: Lang) => void;
  t: Translation['nav'];
}

const SECTION_IDS = ['visao-geral', 'bancada', 'marcas', 'download', 'duvidas'] as const;

export const Navbar: React.FC<NavbarProps> = ({ lang, onChangeLang, t }) => {
  const [activeId, setActiveId] = useState<string>('');
  const [mobileOpen, setMobileOpen] = useState(false);

  useEffect(() => {
    const onScroll = () => {
      const y = window.scrollY + 160;
      let current = '';
      for (const id of SECTION_IDS) {
        const el = document.getElementById(id);
        if (el && el.offsetTop <= y) current = id;
      }
      setActiveId(current);
    };
    onScroll();
    window.addEventListener('scroll', onScroll, { passive: true });
    return () => window.removeEventListener('scroll', onScroll);
  }, []);

  useEffect(() => {
    if (!mobileOpen) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setMobileOpen(false);
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [mobileOpen]);

  const items = [
    { id: 'visao-geral', label: t.overview },
    { id: 'bancada', label: t.workbench },
    { id: 'marcas', label: t.brands },
    { id: 'download', label: t.download },
    { id: 'duvidas', label: t.faq },
  ];

  return (
    <header className="nav-wrap">
      <nav className="nav-glass" aria-label={t.ariaNav}>
        <a href="#hero" className="brand-lockup">
          <span className="brand-badge">
            <VyltMark size={20} />
          </span>
          <span className="brand-word">Vylt</span>
        </a>

        <div className="nav-links" role="list">
          {items.map((item) => (
            <span key={item.id} role="listitem">
              <a
                href={`#${item.id}`}
                className={`nav-link ${activeId === item.id ? 'is-active' : ''}`}
              >
                {item.label}
              </a>
            </span>
          ))}
        </div>

        <div className="nav-right">
          <div className="lang-pill" role="group" aria-label={t.ariaLang}>
            <button
              type="button"
              className={lang === 'pt' ? 'is-on' : ''}
              aria-pressed={lang === 'pt'}
              onClick={() => onChangeLang('pt')}
            >
              PT
            </button>
            <button
              type="button"
              className={lang === 'en' ? 'is-on' : ''}
              aria-pressed={lang === 'en'}
              onClick={() => onChangeLang('en')}
            >
              EN
            </button>
          </div>

          <a
            href={REPO_URL}
            target="_blank"
            rel="noreferrer"
            className="nav-gh"
            aria-label={t.github}
            title="GitHub"
          >
            <Github size={15} />
          </a>

          <a href={MSI_DOWNLOAD_URL} className="nav-cta">
            <ArrowDownToLine size={14} aria-hidden="true" />
            <span>{t.cta}</span>
          </a>

          <button
            type="button"
            className="nav-burger"
            aria-label={t.ariaToggleMenu}
            aria-expanded={mobileOpen}
            aria-controls="mobile-nav-drawer"
            onClick={() => setMobileOpen((v) => !v)}
          >
            {mobileOpen ? <X size={18} /> : <Menu size={18} />}
          </button>
        </div>
      </nav>

      {mobileOpen && (
        <div id="mobile-nav-drawer" className="nav-drawer">
          {items.map((item) => (
            <a
              key={item.id}
              href={`#${item.id}`}
              className={`drawer-link ${activeId === item.id ? 'is-active' : ''}`}
              onClick={() => setMobileOpen(false)}
            >
              {item.label}
            </a>
          ))}
          <div className="drawer-foot">
            <div className="lang-pill">
              <button
                type="button"
                className={lang === 'pt' ? 'is-on' : ''}
                onClick={() => onChangeLang('pt')}
              >
                PT-BR
              </button>
              <button
                type="button"
                className={lang === 'en' ? 'is-on' : ''}
                onClick={() => onChangeLang('en')}
              >
                EN
              </button>
            </div>
            <a href={REPO_URL} target="_blank" rel="noreferrer" className="drawer-gh">
              <Github size={15} /> GitHub ↗
            </a>
          </div>
        </div>
      )}
    </header>
  );
};
