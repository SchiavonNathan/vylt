import React, { useMemo, useState } from 'react';
import { ArrowUpRight, Search } from 'lucide-react';
import { BRAND_GRID, DeviceCategory, DEVICES_README_URL } from '../data/devices';
import { Translation } from '../i18n';

interface DevicesSectionProps {
  t: Translation['devices'];
}

const PROTOCOLS = [
  'HID++ 2.0',
  'Compx / Nordic 2.4 GHz',
  'Razer · Corsair · SteelSeries',
  'VIA Raw HID',
  'USB HID Battery',
  'BLE GATT 0x180F',
  'Google Fast Pair',
  'Apple Continuity',
  'DualSense / XInput',
];

export const DevicesSection: React.FC<DevicesSectionProps> = ({ t }) => {
  const [category, setCategory] = useState<DeviceCategory>('all');
  const [query, setQuery] = useState('');

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return BRAND_GRID.filter((b) => {
      const catOk = category === 'all' || b.categories.includes(category);
      const qOk = !q || b.name.toLowerCase().includes(q) || b.id.includes(q);
      return catOk && qOk;
    });
  }, [category, query]);

  const categories: DeviceCategory[] = ['all', 'mouse', 'headset', 'keyboard', 'controller', 'audio'];

  return (
    <section id="marcas" className="band-light">
      <div className="wrap">
        <div className="catalog-head">
          <div>
            <div className="section-eyebrow">{t.kicker}</div>
            <h2 className="section-h2">
              {t.titleBefore} <em>{t.titleItalic}</em>
            </h2>
            <p className="section-lead">{t.subtitle}</p>
          </div>

          <a
            href={DEVICES_README_URL}
            target="_blank"
            rel="noreferrer"
            className="btn-link-mono"
          >
            <span>{t.githubLink}</span>
            <ArrowUpRight size={14} aria-hidden="true" />
          </a>
        </div>

        <div className="catalog-controls">
          <div className="catalog-cats" role="tablist" aria-label="Peripheral categories">
            {categories.map((cat) => (
              <button
                key={cat}
                type="button"
                role="tab"
                aria-selected={category === cat}
                className={`cat-btn ${category === cat ? 'is-on' : ''}`}
                onClick={() => setCategory(cat)}
              >
                {t.categories[cat]}
              </button>
            ))}
          </div>

          <div className="catalog-search">
            <Search size={14} className="catalog-search-ico" aria-hidden="true" />
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={t.searchPlaceholder}
              aria-label={t.searchPlaceholder}
            />
            <span className="catalog-count">
              {filtered.length} {filtered.length === 1 ? t.countSingular : t.countPlural}
            </span>
          </div>
        </div>

        {/* Seamless Swiss Hairline Catalog Grid */}
        {filtered.length > 0 ? (
          <div className="swiss-brand-grid" role="list" aria-label={t.kicker}>
            {filtered.map((brand) => (
              <div key={brand.id} className="swiss-brand-cell" role="listitem">
                <div className="swiss-logo-slot">
                  <img
                    src={`./assets/brands/${brand.file}`}
                    alt={brand.name}
                    loading="lazy"
                    className={`swiss-logo-img ${brand.wide ? 'is-wide' : ''}`}
                  />
                </div>
                <span className="swiss-brand-name">{brand.name}</span>
              </div>
            ))}
          </div>
        ) : (
          <div className="catalog-empty">{t.emptyState}</div>
        )}

        <div className="proto-strip">
          <span className="proto-title">{t.protocolsTitle}</span>
          <div className="proto-list">
            {PROTOCOLS.map((p) => (
              <span key={p}>{p}</span>
            ))}
          </div>
        </div>

        <p className="catalog-footnote">{t.footnote}</p>
      </div>
    </section>
  );
};
