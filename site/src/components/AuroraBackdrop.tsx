import React from 'react';

interface AuroraBackdropProps {
  variant?: 'hero' | 'stage' | 'banner';
  className?: string;
}

/**
 * Vylt Nordic Aurora — flowing boreal mesh lighting (emerald, arctic cyan, deep cobalt)
 * with soft optical glass refraction and subtle telemetry horizon lines.
 * Respects prefers-reduced-motion via CSS.
 */
export const AuroraBackdrop: React.FC<AuroraBackdropProps> = ({
  variant = 'stage',
  className = '',
}) => {
  if (variant === 'hero') {
    return (
      <div className={`aurora-sky ${className}`} aria-hidden="true">
        <div className="aurora-ribbon aurora-ribbon--1" />
        <div className="aurora-ribbon aurora-ribbon--2" />
        <div className="aurora-ribbon aurora-ribbon--3" />
        <div className="aurora-vignette" />
      </div>
    );
  }

  return (
    <div className={`aurora-panel aurora-panel--${variant} ${className}`} aria-hidden="true">
      <div className="aurora-mesh aurora-mesh--a" />
      <div className="aurora-mesh aurora-mesh--b" />
      <div className="aurora-mesh aurora-mesh--c" />
      <div className="aurora-sheen" />
      <div className="aurora-dots" />
    </div>
  );
};
