import React, { useEffect, useState } from 'react';
import { Lang, translations } from './i18n';
import { Navbar } from './components/Navbar';
import { HeroSection } from './components/HeroSection';
import { FootprintSection } from './components/FootprintSection';
import { WorkbenchSection } from './components/WorkbenchSection';
import { DevicesSection } from './components/DevicesSection';
import { InstallSection } from './components/InstallSection';
import { FaqSection } from './components/FaqSection';
import { Footer } from './components/Footer';

function detectInitialLang(): Lang {
  try {
    const saved = window.localStorage.getItem('vylt-lang');
    if (saved === 'pt' || saved === 'en') return saved;
  } catch {
    // ignore storage errors
  }
  const navLang = (navigator.language || 'pt').toLowerCase();
  return navLang.startsWith('pt') ? 'pt' : 'en';
}

export const App: React.FC = () => {
  const [lang, setLang] = useState<Lang>(detectInitialLang);
  const t = translations[lang];

  const handleChangeLang = (next: Lang) => {
    setLang(next);
    try {
      window.localStorage.setItem('vylt-lang', next);
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    document.documentElement.lang = lang === 'pt' ? 'pt-BR' : 'en';
    document.title = t.meta.title;
    const metaDesc = document.querySelector('meta[name="description"]');
    if (metaDesc) {
      metaDesc.setAttribute('content', t.meta.description);
    }
  }, [lang, t.meta.title, t.meta.description]);

  return (
    <div className="vylt-shell">
      <Navbar lang={lang} onChangeLang={handleChangeLang} t={t.nav} />
      <main>
        <HeroSection t={t.hero} />
        <FootprintSection t={t.footprint} />
        <WorkbenchSection t={t.workbench} />
        <DevicesSection t={t.devices} />
        <InstallSection t={t.install} />
        <FaqSection t={t.faq} />
      </main>
      <Footer lang={lang} onChangeLang={handleChangeLang} t={t.footer} />
    </div>
  );
};

export default App;
