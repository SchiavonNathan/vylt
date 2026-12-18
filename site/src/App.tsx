import React, { useEffect, useState } from 'react';
import { Lang, translations } from './i18n';
import { Navbar } from './components/Navbar';
import { HeroSection } from './components/HeroSection';
import { MediaMixerSection } from './components/MediaMixerSection';
import { HardwareHotkeysSection } from './components/HardwareHotkeysSection';
import { PlaygroundSection } from './components/PlaygroundSection';
import { HowItWorksSection } from './components/HowItWorksSection';
import { DevicesSection } from './components/DevicesSection';
import { ManifestoSection } from './components/ManifestoSection';
import { InstallSection } from './components/InstallSection';
import { FaqSection } from './components/FaqSection';
import { DownloadBanner } from './components/DownloadBanner';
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
  }, [lang, t.meta.title]);

  return (
    <div className="vylt-page">
      <Navbar lang={lang} onChangeLang={handleChangeLang} t={t.nav} />
      <main>
        <HeroSection t={t.hero} />
        <MediaMixerSection t={t.media} />
        <HardwareHotkeysSection t={t.hardware} />
        <PlaygroundSection t={t.playground} />
        <HowItWorksSection t={t.howItWorks} />
        <DevicesSection t={t.devices} />
        <ManifestoSection t={t.manifesto} />
        <InstallSection t={t.install} />
        <FaqSection t={t.faq} />
        <DownloadBanner t={t.banner} />
      </main>
      <Footer lang={lang} onChangeLang={handleChangeLang} t={t.footer} />
    </div>
  );
};

export default App;
