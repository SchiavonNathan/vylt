import React, { useState } from 'react';
import { ChevronDown, ChevronUp, Eye, X } from 'lucide-react';
import { Translation } from '../i18n';

interface ManifestoSectionProps {
  t: Translation['manifesto'];
}

type GalleryKey = 'dark' | 'light' | 'hardware' | 'media' | 'settings';

const SCREENSHOTS: Record<GalleryKey, string> = {
  dark: './assets/screenshots/flyout-dark.png',
  light: './assets/screenshots/flyout-light.png',
  hardware: './assets/screenshots/hw-flyout.png',
  media: './assets/screenshots/media-flyout.png',
  settings: './assets/screenshots/settings.png',
};

export const ManifestoSection: React.FC<ManifestoSectionProps> = ({ t }) => {
  const [expanded, setExpanded] = useState(false);
  const [galleryOpen, setGalleryOpen] = useState(false);
  const [shot, setShot] = useState<GalleryKey>('dark');

  return (
    <section id="manifesto" className="section-black">
      <div className="container">
        <div className="manifesto-cinema-card">
          <div className="manifesto-top-bar">
            <span className="manifesto-eyebrow">{t.eyebrow}</span>
            <span className="manifesto-stamp">{t.stamp}</span>
          </div>

          <div className="manifesto-center">
            <h2 className="manifesto-headline">
              {t.headline}
              <span className="square-period" aria-hidden="true">.</span>
            </h2>
            <p className="manifesto-quote">{t.quote}</p>

            <button
              type="button"
              className="btn-white-pill"
              onClick={() => setGalleryOpen((v) => !v)}
            >
              {galleryOpen ? <X size={16} /> : <Eye size={16} />}
              {galleryOpen ? t.closeGallery : t.ctaGallery}
            </button>
          </div>

          {galleryOpen && (
            <div className="manifesto-gallery">
              <div className="gallery-tabs">
                {(['dark', 'light', 'hardware', 'media', 'settings'] as GalleryKey[]).map((key) => (
                  <button
                    key={key}
                    type="button"
                    className={`gallery-tab ${shot === key ? 'gallery-tab--active' : ''}`}
                    onClick={() => setShot(key)}
                  >
                    {t.galleryTabs[key]}
                  </button>
                ))}
              </div>
              <div className="gallery-stage">
                <img
                  src={SCREENSHOTS[shot]}
                  alt={`Vylt — ${t.galleryTabs[shot]}`}
                  className="gallery-img"
                />
              </div>
            </div>
          )}
        </div>

        <div className="manifesto-expand-wrap">
          <button
            type="button"
            className="manifesto-expand-btn"
            onClick={() => setExpanded((v) => !v)}
          >
            {expanded ? t.readLess : t.readMore}
            {expanded ? <ChevronUp size={16} /> : <ChevronDown size={16} />}
          </button>

          {expanded && (
            <div className="manifesto-story">
              {t.paragraphs.map((p, idx) => (
                <p key={idx}>{p}</p>
              ))}
            </div>
          )}
        </div>
      </div>
    </section>
  );
};
