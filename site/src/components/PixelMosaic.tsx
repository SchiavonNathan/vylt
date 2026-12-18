import React from 'react';

interface PixelMosaicProps {
  variant?: 'hero' | 'header' | 'card' | 'divider' | 'banner';
  className?: string;
}

/**
 * Signature 8-bit pixel-cloud / signal mosaic backdrop inspired by finbot.online,
 * reimagined in Vylt's electric-cyan, deep ocean blue, and emerald palette.
 */
export const PixelMosaic: React.FC<PixelMosaicProps> = ({ variant = 'hero', className = '' }) => {
  if (variant === 'divider') {
    return (
      <div className={`pixel-divider ${className}`} aria-hidden="true">
        <svg viewBox="0 0 1200 120" preserveAspectRatio="none" className="pixel-svg">
          <defs>
            <linearGradient id="vyltDivGrad" x1="0%" y1="0%" x2="100%" y2="0%">
              <stop offset="0%" stopColor="#030712" stopOpacity="0" />
              <stop offset="25%" stopColor="#06B6D4" stopOpacity="0.38" />
              <stop offset="50%" stopColor="#38BDF8" stopOpacity="0.65" />
              <stop offset="75%" stopColor="#34D399" stopOpacity="0.38" />
              <stop offset="100%" stopColor="#030712" stopOpacity="0" />
            </linearGradient>
            <pattern id="vyltDivGrid" width="16" height="16" patternUnits="userSpaceOnUse">
              <rect x="1" y="1" width="14" height="14" rx="2" fill="url(#vyltDivGrad)" opacity="0.6" />
            </pattern>
            <radialGradient id="vyltDivMask" cx="50%" cy="50%" r="52%">
              <stop offset="0%" stopColor="white" stopOpacity="1" />
              <stop offset="100%" stopColor="white" stopOpacity="0" />
            </radialGradient>
            <mask id="divFadeMask">
              <rect width="1200" height="120" fill="url(#vyltDivMask)" />
            </mask>
          </defs>
          <rect width="1200" height="120" fill="url(#vyltDivGrid)" mask="url(#divFadeMask)" />
          {/* Crisp bright accent pixels */}
          {[
            [260, 48, 0.35], [276, 48, 0.55], [292, 32, 0.45], [308, 48, 0.7],
            [520, 32, 0.6], [536, 48, 0.85], [552, 48, 0.95], [568, 32, 0.75], [584, 48, 0.65],
            [600, 64, 0.55], [616, 48, 0.85], [632, 48, 0.7], [648, 32, 0.5],
            [860, 48, 0.65], [876, 32, 0.5], [892, 48, 0.45],
          ].map(([x, y, o], idx) => (
            <rect
              key={idx}
              x={x}
              y={y}
              width="14"
              height="14"
              rx="2"
              fill={idx % 3 === 0 ? '#34D399' : '#7DD3FC'}
              opacity={o}
            />
          ))}
        </svg>
      </div>
    );
  }

  const gradId = `vyltMosaic-${variant}`;
  const gridId = `vyltGrid-${variant}`;

  return (
    <div className={`pixel-mosaic pixel-mosaic--${variant} ${className}`} aria-hidden="true">
      <svg viewBox="0 0 1200 420" preserveAspectRatio="xMidYMid slice" className="pixel-svg">
        <defs>
          <linearGradient id={gradId} x1="0%" y1="0%" x2="100%" y2="100%">
            <stop offset="0%" stopColor="#0284C7" />
            <stop offset="48%" stopColor="#0369A1" />
            <stop offset="100%" stopColor="#0891B2" />
          </linearGradient>
          <pattern id={gridId} width="18" height="18" patternUnits="userSpaceOnUse">
            <rect x="0.75" y="0.75" width="16.5" height="16.5" rx="2" fill="#38BDF8" fillOpacity="0.11" />
            <rect x="0.75" y="0.75" width="16.5" height="16.5" rx="2" fill="none" stroke="#BAE6FD" strokeOpacity="0.09" strokeWidth="1" />
          </pattern>
          <radialGradient id={`${gradId}-glow1`} cx="18%" cy="22%" r="42%">
            <stop offset="0%" stopColor="#7DD3FC" stopOpacity="0.52" />
            <stop offset="100%" stopColor="#38BDF8" stopOpacity="0" />
          </radialGradient>
          <radialGradient id={`${gradId}-glow2`} cx="82%" cy="68%" r="45%">
            <stop offset="0%" stopColor="#34D399" stopOpacity="0.32" />
            <stop offset="100%" stopColor="#06B6D4" stopOpacity="0" />
          </radialGradient>
        </defs>

        <rect width="1200" height="420" fill={`url(#${gradId})`} />
        <rect width="1200" height="420" fill={`url(#${gradId}-glow1)`} />
        <rect width="1200" height="420" fill={`url(#${gradId}-glow2)`} />
        <rect width="1200" height="420" fill={`url(#${gridId})`} />

        {/* Pixel Cloud Cluster Left */}
        {[
          [54, 72, 0.25], [72, 54, 0.45], [90, 54, 0.72], [108, 54, 0.52],
          [36, 90, 0.35], [54, 90, 0.65], [72, 90, 0.92], [90, 90, 0.96], [108, 90, 0.85], [126, 90, 0.55], [144, 90, 0.3],
          [54, 108, 0.45], [72, 108, 0.72], [90, 108, 0.78], [108, 108, 0.6], [126, 108, 0.35],
          [180, 198, 0.3], [198, 180, 0.55], [216, 180, 0.82], [234, 180, 0.65], [252, 198, 0.42],
          [162, 216, 0.38], [180, 216, 0.7], [198, 216, 0.92], [216, 216, 0.95], [234, 216, 0.82], [252, 216, 0.58], [270, 216, 0.28],
          [180, 234, 0.42], [198, 234, 0.66], [216, 234, 0.72], [234, 234, 0.5],
        ].map(([x, y, o], idx) => (
          <rect key={`l-${idx}`} x={x} y={y} width="16.5" height="16.5" rx="2" fill="#E0F2FE" opacity={o * 0.75} />
        ))}

        {/* Pixel Cloud Cluster Right */}
        {[
          [918, 90, 0.3], [936, 72, 0.55], [954, 72, 0.85], [972, 72, 0.65], [990, 90, 0.38],
          [900, 108, 0.45], [918, 108, 0.78], [936, 108, 0.95], [954, 108, 0.98], [972, 108, 0.86], [990, 108, 0.62], [1008, 108, 0.35],
          [918, 126, 0.48], [936, 126, 0.75], [954, 126, 0.78], [972, 126, 0.52],
          [1044, 234, 0.35], [1062, 216, 0.62], [1080, 216, 0.88], [1098, 216, 0.72], [1116, 234, 0.45],
          [1026, 252, 0.48], [1044, 252, 0.8], [1062, 252, 0.96], [1080, 252, 0.98], [1098, 252, 0.85], [1116, 252, 0.62], [1134, 252, 0.34],
          [1044, 270, 0.5], [1062, 270, 0.72], [1080, 270, 0.75], [1098, 270, 0.54],
        ].map(([x, y, o], idx) => (
          <rect key={`r-${idx}`} x={x} y={y} width="16.5" height="16.5" rx="2" fill="#E0F2FE" opacity={o * 0.78} />
        ))}

        {/* Emerald signal sparkles */}
        {[
          [324, 126, 0.5], [342, 126, 0.75], [846, 252, 0.65], [864, 234, 0.5], [774, 90, 0.45],
        ].map(([x, y, o], idx) => (
          <rect key={`e-${idx}`} x={x} y={y} width="16.5" height="16.5" rx="2" fill="#6EE7B7" opacity={o} />
        ))}
      </svg>
    </div>
  );
};
