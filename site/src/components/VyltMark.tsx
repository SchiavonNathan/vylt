import React, { useId } from 'react';

export type BentoBotMood = 'idle' | 'charging' | 'low' | 'critical' | 'media' | 'full' | 'game' | 'focus';

interface VyltLogoProps {
  size?: number;
  mood?: BentoBotMood;
  className?: string;
}

/**
 * Reactive Bento-Bot SVG mark — supports Vylt's authentic expressive moods
 * (idle, charging, low, critical, media equalizer, full charge, and game mode).
 */
export const VyltMark: React.FC<VyltLogoProps> = ({
  size = 24,
  mood = 'idle',
  className = '',
}) => {
  const uid = useId().replace(/:/g, '');
  const idBand = `bb-band-${uid}`;
  const idBody = `bb-body-${uid}`;
  const idBar = `bb-bar-${uid}`;
  const idCup = `bb-cup-${uid}`;

  const palette = (() => {
    switch (mood) {
      case 'low':
        return {
          stroke: '#F59E0B',
          eye: '#FBBF24',
          bandA: '#F59E0B',
          bandB: '#D97706',
          barA: '#F59E0B',
          barB: '#FDE047',
        };
      case 'critical':
        return {
          stroke: '#F87171',
          eye: '#FB7185',
          bandA: '#F87171',
          bandB: '#DC2626',
          barA: '#EF4444',
          barB: '#FB7185',
        };
      case 'charging':
        return {
          stroke: '#38BDF8',
          eye: '#7DD3FC',
          bandA: '#38BDF8',
          bandB: '#06B6D4',
          barA: '#38BDF8',
          barB: '#34D399',
        };
      case 'full':
        return {
          stroke: '#34D399',
          eye: '#34D399',
          bandA: '#34D399',
          bandB: '#10B981',
          barA: '#34D399',
          barB: '#6EE7B7',
        };
      case 'game':
        return {
          stroke: '#A78BFA',
          eye: '#C4B5FD',
          bandA: '#A78BFA',
          bandB: '#38BDF8',
          barA: '#A78BFA',
          barB: '#38BDF8',
        };
      case 'focus':
        return {
          stroke: '#818CF8',
          eye: '#C4B5FD',
          bandA: '#818CF8',
          bandB: '#A78BFA',
          barA: '#818CF8',
          barB: '#C084FC',
        };
      case 'media':
        return {
          stroke: '#38BDF8',
          eye: '#34D399',
          bandA: '#38BDF8',
          bandB: '#34D399',
          barA: '#34D399',
          barB: '#38BDF8',
        };
      default:
        return {
          stroke: '#38BDF8',
          eye: '#34D399',
          bandA: '#38BDF8',
          bandB: '#06B6D4',
          barA: '#34D399',
          barB: '#38BDF8',
        };
    }
  })();

  return (
    <svg
      viewBox="0 0 128 128"
      width={size}
      height={size}
      fill="none"
      className={`bento-bot-svg bento-bot--${mood} ${className}`}
      aria-hidden="true"
    >
      <defs>
        <linearGradient id={idBand} x1="20" y1="16" x2="108" y2="74" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor={palette.bandA} />
          <stop offset="100%" stopColor={palette.bandB} />
        </linearGradient>
        <linearGradient id={idBody} x1="22" y1="36" x2="106" y2="116" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#1B2533" />
          <stop offset="100%" stopColor="#0D1219" />
        </linearGradient>
        <linearGradient id={idBar} x1="38" y1="47" x2="90" y2="47" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor={palette.barA} />
          <stop offset="100%" stopColor={palette.barB} />
        </linearGradient>
        <linearGradient id={idCup} x1="8" y1="54" x2="22" y2="94" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor={palette.bandA} />
          <stop offset="100%" stopColor={palette.bandB} />
        </linearGradient>
      </defs>

      <path
        d="M18 72V60C18 33.49 38.6 14 64 14C89.4 14 110 33.49 110 60V72"
        stroke={`url(#${idBand})`}
        strokeWidth="10"
        strokeLinecap="round"
      />
      <rect x="8" y="58" width="16" height="34" rx="8" fill={`url(#${idCup})`} />
      <rect x="104" y="58" width="16" height="34" rx="8" fill={`url(#${idCup})`} />
      <rect
        x="22"
        y="34"
        width="84"
        height="82"
        rx="22"
        fill={`url(#${idBody})`}
        stroke={palette.stroke}
        strokeWidth="3"
      />
      <rect x="38" y="45" width="52" height="6" rx="3" fill={`url(#${idBar})`} />
      <rect x="30" y="57" width="68" height="49" rx="15" fill="#06090D" />

      {/* Visor expression by mood */}
      {mood === 'low' && (
        <>
          <line x1="40" y1="84" x2="58" y2="84" stroke={palette.eye} strokeWidth="6" strokeLinecap="round" />
          <line x1="70" y1="84" x2="88" y2="84" stroke={palette.eye} strokeWidth="6" strokeLinecap="round" />
          <circle cx="86" cy="69" r="2.5" fill={palette.eye} fillOpacity="0.6" />
        </>
      )}

      {mood === 'critical' && (
        <>
          <line x1="49" y1="70" x2="49" y2="84" stroke={palette.eye} strokeWidth="6" strokeLinecap="round" />
          <circle cx="49" cy="94" r="3.5" fill={palette.eye} />
          <line x1="79" y1="70" x2="79" y2="84" stroke={palette.eye} strokeWidth="6" strokeLinecap="round" />
          <circle cx="79" cy="94" r="3.5" fill={palette.eye} />
        </>
      )}

      {mood === 'charging' && (
        <>
          <path
            d="M68 65L54 83H64L60 99L74 80H64L68 65Z"
            fill={palette.eye}
          />
        </>
      )}

      {mood === 'media' && (
        <>
          <rect x="41" y="79" width="7" height="16" rx="3.5" fill="#34D399" className="bb-eq bb-eq-1" />
          <rect x="53" y="69" width="7" height="26" rx="3.5" fill="#38BDF8" className="bb-eq bb-eq-2" />
          <rect x="65" y="74" width="7" height="21" rx="3.5" fill="#34D399" className="bb-eq bb-eq-3" />
          <rect x="77" y="71" width="7" height="24" rx="3.5" fill="#38BDF8" className="bb-eq bb-eq-4" />
        </>
      )}

      {mood === 'game' && (
        <>
          <rect x="39" y="77" width="50" height="11" rx="5.5" fill={palette.eye} fillOpacity="0.22" stroke={palette.eye} strokeWidth="2.5" />
          <circle cx="51" cy="82.5" r="3" fill={palette.eye} />
          <circle cx="77" cy="82.5" r="3" fill={palette.eye} />
        </>
      )}

      {mood === 'focus' && (
        <>
          {/* Indigo-violet focus glasses / visor */}
          <rect x="36" y="72" width="24" height="18" rx="6" fill="#818CF8" fillOpacity="0.22" stroke={palette.eye} strokeWidth="3" />
          <rect x="68" y="72" width="24" height="18" rx="6" fill="#818CF8" fillOpacity="0.22" stroke={palette.eye} strokeWidth="3" />
          <line x1="60" y1="81" x2="68" y2="81" stroke={palette.eye} strokeWidth="3" strokeLinecap="round" />
          <circle cx="48" cy="81" r="3" fill="#E0E7FF" />
          <circle cx="80" cy="81" r="3" fill="#E0E7FF" />
          <line x1="42" y1="76" x2="46" y2="76" stroke="#E0E7FF" strokeWidth="1.5" strokeLinecap="round" strokeOpacity="0.7" />
          <line x1="74" y1="76" x2="78" y2="76" stroke="#E0E7FF" strokeWidth="1.5" strokeLinecap="round" strokeOpacity="0.7" />
        </>
      )}

      {(mood === 'idle' || mood === 'full') && (
        <>
          <path
            d="M42 84C45 74 55 74 58 84"
            stroke={palette.eye}
            strokeWidth="6"
            strokeLinecap="round"
          />
          <path
            d="M70 84C73 74 83 74 86 84"
            stroke={palette.eye}
            strokeWidth="6"
            strokeLinecap="round"
          />
          <circle cx="42" cy="94" r="2.5" fill={palette.stroke} fillOpacity="0.75" />
          <circle cx="86" cy="94" r="2.5" fill={palette.stroke} fillOpacity="0.75" />
        </>
      )}
    </svg>
  );
};
