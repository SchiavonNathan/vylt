import React, { useId } from 'react';

interface VyltLogoProps {
  size?: number;
  className?: string;
}

export const VyltMark: React.FC<VyltLogoProps> = ({ size = 24, className = '' }) => {
  const uid = useId().replace(/:/g, '');
  const idBand = `bb-band-${uid}`;
  const idBody = `bb-body-${uid}`;
  const idBar = `bb-bar-${uid}`;
  const idCup = `bb-cup-${uid}`;

  return (
    <svg
      viewBox="0 0 128 128"
      width={size}
      height={size}
      fill="none"
      className={className}
      aria-hidden="true"
    >
      <defs>
        <linearGradient id={idBand} x1="20" y1="16" x2="108" y2="74" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#38BDF8" />
          <stop offset="100%" stopColor="#06B6D4" />
        </linearGradient>
        <linearGradient id={idBody} x1="22" y1="36" x2="106" y2="116" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#223047" />
          <stop offset="100%" stopColor="#111827" />
        </linearGradient>
        <linearGradient id={idBar} x1="38" y1="47" x2="90" y2="47" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#34D399" />
          <stop offset="60%" stopColor="#38BDF8" />
          <stop offset="100%" stopColor="#06B6D4" />
        </linearGradient>
        <linearGradient id={idCup} x1="8" y1="54" x2="22" y2="94" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#38BDF8" />
          <stop offset="100%" stopColor="#0284C7" />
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
      <rect x="22" y="34" width="84" height="82" rx="22" fill={`url(#${idBody})`} stroke="#38BDF8" strokeWidth="3" />
      <rect x="38" y="45" width="52" height="6" rx="3" fill={`url(#${idBar})`} />
      <rect x="30" y="57" width="68" height="49" rx="15" fill="#070B14" />
      <path d="M42 84C45 74 55 74 58 84" stroke="#34D399" strokeWidth="6" strokeLinecap="round" />
      <path d="M70 84C73 74 83 74 86 84" stroke="#34D399" strokeWidth="6" strokeLinecap="round" />
      <circle cx="42" cy="94" r="2.5" fill="#38BDF8" fillOpacity="0.7" />
      <circle cx="86" cy="94" r="2.5" fill="#38BDF8" fillOpacity="0.7" />
    </svg>
  );
};
