import React from 'react';
import { Download, FolderDown, Github } from 'lucide-react';
import { Translation } from '../i18n';
import { EXE_DOWNLOAD_URL, MSI_DOWNLOAD_URL, RELEASES_URL } from '../data/devices';
import { PixelMosaic } from './PixelMosaic';

interface DownloadBannerProps {
  t: Translation['banner'];
}

export const DownloadBanner: React.FC<DownloadBannerProps> = ({ t }) => {
  return (
    <section className="section-dark section-banner">
      <div className="container">
        <div className="download-banner-card">
          <PixelMosaic variant="banner" />

          <div className="download-banner-grid">
            <div className="download-banner-copy">
              <h2 className="banner-h2">
                {t.h2Line1}
                <br />
                {t.h2Line2}
                <span className="square-period square-period--amber" aria-hidden="true">.</span>
              </h2>
              <p className="banner-subtitle">{t.subtitle}</p>

              <div className="banner-btns">
                <a href={MSI_DOWNLOAD_URL} className="btn-white-pill btn-white-pill--lg">
                  <Download size={16} /> {t.btnMsi}
                </a>
                <a href={EXE_DOWNLOAD_URL} className="btn-white-pill btn-white-pill--lg">
                  <FolderDown size={16} /> {t.btnExe}
                </a>
                <a
                  href={RELEASES_URL}
                  target="_blank"
                  rel="noreferrer"
                  className="btn-banner-outline"
                >
                  <Github size={16} /> {t.btnReleases}
                </a>
              </div>

              <div className="banner-cli-note">
                <span>{t.trustNote}</span>
              </div>
            </div>

            <div className="download-banner-visual">
              <div className="banner-shot-frame">
                <img
                  src="./assets/screenshots/flyout-dark.png"
                  alt="Vylt Windows 11 Battery Flyout"
                  className="banner-shot-img"
                />
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
};
