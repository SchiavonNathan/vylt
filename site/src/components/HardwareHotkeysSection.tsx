import React, { useState } from 'react';
import {
  Cpu,
  HardDrive,
  Headphones,
  Keyboard,
  MemoryStick,
  Mic,
  MicOff,
  Monitor,
  Music2,
  Thermometer,
} from 'lucide-react';
import { Translation } from '../i18n';
import { VyltMark } from './VyltMark';

interface HardwareHotkeysSectionProps {
  t: Translation['hardware'];
}

type MetricKey = 'cpu' | 'ram' | 'gpu' | 'vram' | 'ssd';

type OsdKind = 'mic_muted' | 'mic_live' | 'output' | 'input' | 'media';

interface OsdState {
  kind: OsdKind;
  seq: number;
}

const IDLE_DATA = {
  cpuPct: 9,
  cpuTemp: 45,
  cpuSub: '4650 MHz · 16T',
  cpuBars: [16, 18, 16, 18, 16, 18, 22, 18, 16, 18, 20, 16, 18, 16],
  ramPct: 55,
  ramSub: '17.4 / 32 GB',
  ramBars: [54, 54, 55, 55, 54, 55, 56, 55, 55, 56, 55, 55, 55, 55],
  gpuPct: 3,
  gpuTemp: 47,
  gpuMeta: '42 W · 1840 MHz · 1120 RPM',
  gpuBars: [34, 32, 30, 28, 26, 24, 22, 20, 18, 16, 14, 10, 10, 10],
  vramPct: 26,
  vramSub: '3.9 / 16 GB (26%)',
  ssd1Temp: 44,
  ssd2Temp: 39,
};

const GAMING_DATA = {
  cpuPct: 64,
  cpuTemp: 82,
  cpuSub: '5150 MHz · 16T',
  cpuBars: [52, 58, 62, 60, 68, 72, 65, 64, 70, 68, 62, 66, 65, 64],
  ramPct: 78,
  ramSub: '25.0 / 32 GB',
  ramBars: [66, 68, 71, 73, 75, 76, 77, 77, 78, 78, 78, 79, 78, 78],
  gpuPct: 96,
  gpuTemp: 74,
  gpuMeta: '248 W · 2430 MHz · 1980 RPM',
  gpuBars: [82, 86, 90, 94, 92, 95, 97, 96, 95, 98, 96, 95, 97, 96],
  vramPct: 79,
  vramSub: '12.6 / 16 GB (79%)',
  ssd1Temp: 66,
  ssd2Temp: 52,
};

const OSD_OUTPUTS = [
  { name: 'MCHOSE V9 PRO', badge: '82% ⚡' },
  { name: 'Edifier MR4 Studio', badge: 'Line Out' },
  { name: 'LG UltraGear DP', badge: 'HDMI / DP' },
];

const OSD_INPUTS = [
  { name: 'Fifine K688 USB', badge: '84%' },
  { name: 'MCHOSE V9 PRO Mic', badge: '2.4 GHz' },
];

export const HardwareHotkeysSection: React.FC<HardwareHotkeysSectionProps> = ({ t }) => {
  const [gaming, setGaming] = useState(false);
  const [compact, setCompact] = useState(false);
  const [showTemps, setShowTemps] = useState(true);
  const [metrics, setMetrics] = useState<Record<MetricKey, boolean>>({
    cpu: true,
    ram: true,
    gpu: true,
    vram: true,
    ssd: true,
  });

  const [micMuted, setMicMuted] = useState(false);
  const [outIdx, setOutIdx] = useState(0);
  const [inIdx, setInIdx] = useState(0);
  const [osd, setOsd] = useState<OsdState>({
    kind: 'mic_muted',
    seq: 0,
  });

  const data = gaming ? GAMING_DATA : IDLE_DATA;

  const toggleMetric = (key: MetricKey) => {
    setMetrics((prev) => {
      const next = { ...prev, [key]: !prev[key] };
      if (!Object.values(next).some(Boolean)) return prev;
      return next;
    });
  };

  const cpuTone = data.cpuTemp >= 90 ? 'hot' : data.cpuTemp >= 80 ? 'warm' : 'normal';
  const gpuTone = data.gpuTemp >= 90 ? 'hot' : data.gpuTemp >= 80 ? 'warm' : 'normal';
  const ssd1Tone = data.ssd1Temp >= 75 ? 'hot' : data.ssd1Temp >= 65 ? 'warm' : 'normal';

  const triggerHotkey = (id: 'mic_mute' | 'cycle_output' | 'cycle_input' | 'open_media') => {
    if (id === 'mic_mute') {
      const nextMuted = !micMuted;
      setMicMuted(nextMuted);
      setOsd((prev) => ({
        kind: nextMuted ? 'mic_muted' : 'mic_live',
        seq: prev.seq + 1,
      }));
      return;
    }
    if (id === 'cycle_output') {
      setOutIdx((prev) => (prev + 1) % OSD_OUTPUTS.length);
      setOsd((prev) => ({
        kind: 'output',
        seq: prev.seq + 1,
      }));
      return;
    }
    if (id === 'cycle_input') {
      setInIdx((prev) => (prev + 1) % OSD_INPUTS.length);
      setOsd((prev) => ({
        kind: 'input',
        seq: prev.seq + 1,
      }));
      return;
    }
    setOsd((prev) => ({
      kind: 'media',
      seq: prev.seq + 1,
    }));
  };

  const osdView = (() => {
    switch (osd.kind) {
      case 'mic_muted':
        return { title: t.osdMicMuted, subtitle: OSD_INPUTS[inIdx].name, badge: t.hotkeys[0].combo };
      case 'mic_live':
        return { title: t.osdMicLive, subtitle: OSD_INPUTS[inIdx].name, badge: t.hotkeys[0].combo };
      case 'output':
        return { title: OSD_OUTPUTS[outIdx].name, subtitle: t.osdOutputLabel, badge: OSD_OUTPUTS[outIdx].badge };
      case 'input':
        return { title: OSD_INPUTS[inIdx].name, subtitle: t.osdInputLabel, badge: OSD_INPUTS[inIdx].badge };
      case 'media':
        return { title: t.osdMediaTitle, subtitle: t.osdMediaSub, badge: t.hotkeys[3].combo };
    }
  })();

  const renderOsdIcon = () => {
    switch (osd.kind) {
      case 'mic_muted':
        return <MicOff size={16} />;
      case 'mic_live':
        return <Mic size={16} />;
      case 'output':
        return <Headphones size={16} />;
      case 'input':
        return <Mic size={16} />;
      case 'media':
        return <Music2 size={16} />;
    }
  };

  const showVramOnBar = !compact && metrics.vram;
  const showSsdOnBar = !compact && metrics.ssd;

  return (
    <section id="hardware" className="section-dark">
      <div className="container">
        <div className="section-head">
          <div className="eyebrow">{t.eyebrow}</div>
          <h2 className="two-tone-h2">
            <span className="h2-muted">{t.h2Line1}</span>
            <span className="h2-bright">{t.h2Line2}</span>
          </h2>
          <p className="section-subtitle">{t.subtitle}</p>
        </div>

        <div className="hw-hotkeys-grid">
          {/* Left: Interactive Hardware Monitor Bento Showcase */}
          <div className="hw-showcase-card">
            <div className="hw-showcase-head">
              <div className="hw-showcase-title">
                <span className="hw-live-dot" aria-hidden="true" />
                <div>
                  <span className="hw-kicker">{t.kicker}</span>
                  <h3>Vylt Hardware</h3>
                </div>
              </div>

              <div className="hw-mode-controls">
                <div className="hw-seg" role="group" aria-label="Workload simulation">
                  <button
                    type="button"
                    className={!gaming ? 'is-active' : ''}
                    onClick={() => setGaming(false)}
                  >
                    {t.workloadIdle}
                  </button>
                  <button
                    type="button"
                    className={gaming ? 'is-active' : ''}
                    onClick={() => setGaming(true)}
                  >
                    {t.workloadGaming}
                  </button>
                </div>
              </div>
            </div>

            {/* Interactive Taskbar Hardware Island Preview */}
            <div className="hw-taskbar-box">
              <div className="hw-taskbar-top">
                <span className="hw-taskbar-label">{t.taskbarCaption}</span>
                <div className="hw-chip-toggles">
                  {(['cpu', 'ram', 'gpu', 'vram', 'ssd'] as MetricKey[]).map((key) => (
                    <button
                      key={key}
                      type="button"
                      className={`hw-chip-btn ${metrics[key] ? 'is-on' : ''}`}
                      onClick={() => toggleMetric(key)}
                    >
                      {key.toUpperCase()}
                    </button>
                  ))}
                  <button
                    type="button"
                    className={`hw-chip-btn ${showTemps ? 'is-on' : ''}`}
                    onClick={() => setShowTemps((v) => !v)}
                  >
                    <Thermometer size={11} /> {t.tempsToggle}
                  </button>
                  <button
                    type="button"
                    className={`hw-chip-btn ${compact ? 'is-on' : ''}`}
                    onClick={() => setCompact((v) => !v)}
                  >
                    {t.compactToggle}
                  </button>
                </div>
              </div>

              <div className="hw-taskbar-island">
                {metrics.cpu && (
                  <span className="hw-tb-pill">
                    <Cpu size={13} className="tone-cyan" />
                    <span className="hw-tb-key">CPU</span>
                    <strong>{data.cpuPct}%</strong>
                    {showTemps && (
                      <em className={`hw-temp hw-temp--${cpuTone}`}>{data.cpuTemp}°C</em>
                    )}
                  </span>
                )}
                {metrics.ram && (
                  <span className="hw-tb-pill">
                    <MemoryStick size={13} className="tone-violet" />
                    <span className="hw-tb-key">RAM</span>
                    <strong>{data.ramPct}%</strong>
                  </span>
                )}
                {metrics.gpu && (
                  <span className="hw-tb-pill">
                    <Monitor size={13} className="tone-emerald" />
                    <span className="hw-tb-key">GPU</span>
                    <strong>{data.gpuPct}%</strong>
                    {showTemps && (
                      <em className={`hw-temp hw-temp--${gpuTone}`}>{data.gpuTemp}°C</em>
                    )}
                  </span>
                )}
                {showVramOnBar && (
                  <span className="hw-tb-pill">
                    <span className="hw-tb-key">VRAM</span>
                    <strong>{data.vramPct}%</strong>
                  </span>
                )}
                {showSsdOnBar && (
                  <span className="hw-tb-pill">
                    <HardDrive size={12} className="tone-amber" />
                    <span className="hw-tb-key">SSD</span>
                    <em className={`hw-temp hw-temp--${ssd1Tone}`}>{data.ssd1Temp}°C</em>
                  </span>
                )}
              </div>
            </div>

            {/* Nordic Bento Telemetry Grid (mirrors hw_flyout_dark_150pct.png) */}
            <div className="hw-bento-top">
              <div className={`hw-tile ${!metrics.cpu ? 'hw-tile--dim' : ''}`}>
                <div className="hw-tile-head">
                  <div className="hw-tile-id">
                    <span className="hw-tile-ico"><Cpu size={15} /></span>
                    <span>CPU</span>
                  </div>
                  {showTemps && (
                    <span className={`hw-temp-badge hw-temp-badge--${cpuTone}`}>
                      {data.cpuTemp}°C
                    </span>
                  )}
                </div>
                <div className="hw-tile-val">{data.cpuPct}%</div>
                <div className="hw-tile-sub">{data.cpuSub}</div>
                <div className="hw-spark-bars" aria-hidden="true">
                  {data.cpuBars.map((h, i) => (
                    <span
                      key={i}
                      className={`hw-spark-col ${cpuTone === 'warm' ? 'hw-spark-col--amber' : ''}`}
                      style={{ height: `${h}%` }}
                    />
                  ))}
                </div>
              </div>

              <div className={`hw-tile ${!metrics.ram ? 'hw-tile--dim' : ''}`}>
                <div className="hw-tile-head">
                  <div className="hw-tile-id">
                    <span className="hw-tile-ico"><MemoryStick size={15} /></span>
                    <span>RAM</span>
                  </div>
                  <span className="hw-temp-badge hw-temp-badge--normal">DDR5</span>
                </div>
                <div className="hw-tile-val">{data.ramPct}%</div>
                <div className="hw-tile-sub">{data.ramSub}</div>
                <div className="hw-spark-bars" aria-hidden="true">
                  {data.ramBars.map((h, i) => (
                    <span key={i} className="hw-spark-col" style={{ height: `${h}%` }} />
                  ))}
                </div>
              </div>
            </div>

            <div className={`hw-tile hw-tile--gpu ${!metrics.gpu && !metrics.vram ? 'hw-tile--dim' : ''}`}>
              <div className="hw-gpu-top">
                <div className="hw-tile-id">
                  <span className="hw-tile-ico"><Monitor size={15} /></span>
                  <div>
                    <strong>AMD Radeon RX 7800 XT</strong>
                    <div className="hw-tile-sub">{data.gpuMeta}</div>
                  </div>
                </div>
                {showTemps && (
                  <span className={`hw-temp-badge hw-temp-badge--${gpuTone}`}>
                    {data.gpuTemp}°C
                  </span>
                )}
              </div>

              <div className="hw-gpu-body">
                <div className="hw-gpu-meters">
                  <div className="hw-meter-row">
                    <span>GPU</span>
                    <strong>{data.gpuPct}%</strong>
                  </div>
                  <div className="vylt-bar-track">
                    <div
                      className="vylt-bar-fill vylt-bar-fill--cyan"
                      style={{ width: `${data.gpuPct}%` }}
                    />
                  </div>
                  <div className="hw-meter-row hw-meter-row--vram">
                    <span>VRAM</span>
                    <strong>{data.vramSub}</strong>
                  </div>
                  <div className="vylt-bar-track">
                    <div
                      className="vylt-bar-fill vylt-bar-fill--cyan"
                      style={{ width: `${data.vramPct}%` }}
                    />
                  </div>
                </div>

                <div className="hw-spark-bars hw-spark-bars--gpu" aria-hidden="true">
                  {data.gpuBars.map((h, i) => (
                    <span key={i} className="hw-spark-col" style={{ height: `${h}%` }} />
                  ))}
                </div>
              </div>
            </div>

            <div className={`hw-tile hw-tile--ssd ${!metrics.ssd ? 'hw-tile--dim' : ''}`}>
              <div className="hw-ssd-title">
                <HardDrive size={14} /> {t.storageTitle}
              </div>
              <div className="hw-ssd-list">
                <div className="hw-ssd-row">
                  <span className="hw-bus-pill">NVMe</span>
                  <span className="hw-ssd-name">WD Black SN850X 2TB</span>
                  <span className={`hw-temp-badge hw-temp-badge--${ssd1Tone}`}>
                    {data.ssd1Temp}°C
                  </span>
                </div>
                <div className="hw-ssd-row">
                  <span className="hw-bus-pill">NVMe</span>
                  <span className="hw-ssd-name">Samsung 980 PRO 1TB</span>
                  <span className="hw-temp-badge hw-temp-badge--normal">
                    {data.ssd2Temp}°C
                  </span>
                </div>
              </div>
            </div>

            <p className="hw-sensor-footnote">{t.sensorFootnote}</p>
          </div>

          {/* Right: Interactive Global Hotkeys & Click-Through Floating OSD */}
          <div className="hotkeys-card">
            <div className="hotkeys-eyebrow">
              <Keyboard size={14} /> {t.hotkeysEyebrow}
            </div>
            <h3 className="hotkeys-title">{t.hotkeysTitle}</h3>
            <p className="hotkeys-desc">{t.hotkeysDesc}</p>

            <div className="hotkeys-hint">{t.hotkeysHint}</div>

            <div className="hotkeys-list">
              {t.hotkeys.map((hk) => {
                const isMicActive = hk.id === 'mic_mute' && micMuted;
                return (
                  <button
                    key={hk.id}
                    type="button"
                    className={`hotkey-row ${isMicActive ? 'hotkey-row--muted' : ''}`}
                    onClick={() => triggerHotkey(hk.id)}
                  >
                    <div className="hotkey-row-copy">
                      <strong>{hk.label}</strong>
                      <span>{hk.desc}</span>
                    </div>
                    <kbd className="hotkey-kbd">{hk.combo}</kbd>
                  </button>
                );
              })}
            </div>

            {/* Live Click-Through Floating OSD Pill Preview */}
            <div className="osd-stage">
              <div className="osd-stage-caption">{t.osdLabel}</div>
              <div
                key={osd.seq}
                className={`osd-floating-pill osd-floating-pill--${osd.kind}`}
                role="status"
                aria-live="polite"
              >
                <span className="osd-pill-ico">{renderOsdIcon()}</span>
                <div className="osd-pill-text">
                  <strong>{osdView.title}</strong>
                  <span>{osdView.subtitle}</span>
                </div>
                {osdView.badge && <span className="osd-pill-badge">{osdView.badge}</span>}
              </div>

              <div className="osd-bento-note">
                <VyltMark size={18} />
                <span>RegisterHotKey · F13–F24 · Media Keys</span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
};
