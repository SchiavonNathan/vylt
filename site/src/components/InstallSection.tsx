import React, { useEffect, useRef, useState } from 'react';
import { ArrowDownToLine, ArrowUpRight, Check, Copy, FolderDown, Terminal } from 'lucide-react';
import { Translation } from '../i18n';
import { EXE_DOWNLOAD_URL, MSI_DOWNLOAD_URL, RELEASES_URL } from '../data/devices';
import { AuroraBackdrop } from './AuroraBackdrop';

interface InstallSectionProps {
  t: Translation['install'];
}

type CliKey = 'silent' | 'portable' | 'diag';

const CLI_CMD: Record<CliKey, string> = {
  silent: 'msiexec /i Vylt-Setup.msi /qn',
  portable: '.\\Vylt.exe --install --quiet',
  diag: '.\\Vylt.exe --diag-md',
};

export const InstallSection: React.FC<InstallSectionProps> = ({ t }) => {
  const [tab, setTab] = useState<CliKey>('silent');
  const [copied, setCopied] = useState(false);
  const copyTimerRef = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
      }
    };
  }, []);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(CLI_CMD[tab]);
      setCopied(true);
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
      }
      copyTimerRef.current = window.setTimeout(() => {
        setCopied(false);
        copyTimerRef.current = null;
      }, 1800);
    } catch {
      // ignore clipboard errors
    }
  };

  return (
    <section id="download" className="band-dark">
      <div className="wrap">
        <div className="aurora-download-card">
          <AuroraBackdrop variant="banner" />

          <div className="aurora-dl-inner">
            <div className="aurora-dl-copy">
              <div className="aurora-dl-eyebrow">{t.kicker}</div>
              <h2 className="aurora-dl-h2">
                {t.titleBefore} <em>{t.titleItalic}</em>
              </h2>
              <p className="aurora-dl-lead">{t.subtitle}</p>

              <div className="aurora-dl-btns">
                <a href={MSI_DOWNLOAD_URL} className="btn-white">
                  <ArrowDownToLine size={16} aria-hidden="true" />
                  <span>{t.btnMsi}</span>
                </a>
                <a href={EXE_DOWNLOAD_URL} className="btn-glass-light">
                  <FolderDown size={15} aria-hidden="true" />
                  <span>{t.btnExe}</span>
                </a>
                <a
                  href={RELEASES_URL}
                  target="_blank"
                  rel="noreferrer"
                  className="btn-glass-light"
                >
                  <ArrowUpRight size={15} aria-hidden="true" />
                  <span>{t.btnStore}</span>
                </a>
              </div>

              {/* Copyable CLI Block inside the Aurora Card */}
              <div className="cli-block">
                <div className="cli-bar">
                  <span className="cli-label">
                    <Terminal size={13} aria-hidden="true" /> {t.cliTitle}
                  </span>
                  <div className="cli-switcher">
                    {(['silent', 'portable', 'diag'] as CliKey[]).map((key) => (
                      <button
                        key={key}
                        type="button"
                        className={tab === key ? 'is-on' : ''}
                        onClick={() => {
                          setTab(key);
                          setCopied(false);
                        }}
                      >
                        {t.cliTabs[key]}
                      </button>
                    ))}
                  </div>
                </div>
                <div className="cli-line">
                  <code>
                    <span className="cli-sig">PS&gt;</span> {CLI_CMD[tab]}
                  </code>
                  <button type="button" className="cli-copy" onClick={handleCopy}>
                    {copied ? <Check size={13} aria-hidden="true" /> : <Copy size={13} aria-hidden="true" />}
                    <span>{copied ? t.copied : t.copy}</span>
                  </button>
                </div>
              </div>

              <p className="aurora-dl-note">{t.storeNote}</p>
            </div>

            <div className="aurora-dl-visual">
              <div className="dl-shot-wrap">
                <img
                  src="./assets/screenshots/flyout-dark.png"
                  alt="Vylt Windows 11 Flyout"
                  className="dl-shot-img"
                />
              </div>

              <dl className="dl-spec-list">
                {t.specs.map((item, idx) => (
                  <div key={idx} className="dl-spec-row">
                    <dt>{item.k}</dt>
                    <dd>{item.v}</dd>
                  </div>
                ))}
              </dl>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
};
