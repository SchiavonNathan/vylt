export interface BrandLogo {
  id: string;
  name: string;
  file: string;
  /** Slight visual optical scale adjustment for wide wordmarks vs compact marks */
  wide?: boolean;
}

/**
 * Exact 35 official monochrome brand emblems bundled inside Vylt (internal/ui/brands),
 * arranged in a crisp 7x5 grid.
 */
export const BRAND_GRID: BrandLogo[] = [
  // Row 1
  { id: 'mchose', name: 'MCHOSE', file: 'mchose.png' },
  { id: 'atk', name: 'ATK', file: 'atk.png' },
  { id: '8bitdo', name: '8BitDo', file: '8bitdo.png', wide: true },
  { id: 'logitech', name: 'Logitech G', file: 'logitech.png' },
  { id: 'razer', name: 'Razer', file: 'razer.png' },
  { id: 'steelseries', name: 'SteelSeries', file: 'steelseries.png' },
  { id: 'corsair', name: 'Corsair', file: 'corsair.png' },

  // Row 2
  { id: 'hyperx', name: 'HyperX', file: 'hyperx.png', wide: true },
  { id: 'playstation', name: 'PlayStation', file: 'playstation.png' },
  { id: 'sony', name: 'Sony', file: 'sony.png', wide: true },
  { id: 'xbox', name: 'Xbox', file: 'xbox.png' },
  { id: 'apple', name: 'Apple', file: 'apple.png' },
  { id: 'samsung', name: 'Samsung', file: 'samsung.png', wide: true },
  { id: 'google', name: 'Google', file: 'google.png' },

  // Row 3
  { id: 'keychron', name: 'Keychron', file: 'keychron.png' },
  { id: 'asus', name: 'ASUS ROG', file: 'asus.png', wide: true },
  { id: 'jbl', name: 'JBL', file: 'jbl.png' },
  { id: 'nintendo', name: 'Nintendo', file: 'nintendo.png' },
  { id: 'pulsar', name: 'Pulsar', file: 'pulsar.png' },
  { id: 'lamzu', name: 'Lamzu', file: 'lamzu.png', wide: true },
  { id: 'glorious', name: 'Glorious', file: 'glorious.png', wide: true },

  // Row 4
  { id: 'rapoo', name: 'Rapoo', file: 'rapoo.png', wide: true },
  { id: 'astro', name: 'Astro', file: 'astro.png', wide: true },
  { id: 'redragon', name: 'Redragon', file: 'redragon.png' },
  { id: 'attackshark', name: 'Attack Shark', file: 'attackshark.png' },
  { id: 'aula', name: 'Aula', file: 'aula.png' },
  { id: 'ajazz', name: 'Ajazz', file: 'ajazz.png' },
  { id: 'wooting', name: 'Wooting', file: 'wooting.png' },

  // Row 5
  { id: 'zaopin', name: 'Zaopin', file: 'zaopin.png', wide: true },
  { id: 'endgamegear', name: 'Endgame Gear', file: 'endgamegear.png' },
  { id: 'edifier', name: 'Edifier', file: 'edifier.png', wide: true },
  { id: 'fifine', name: 'Fifine', file: 'fifine.png', wide: true },
  { id: 'sennheiser', name: 'Sennheiser', file: 'sennheiser.png' },
  { id: 'bose', name: 'Bose', file: 'bose.png', wide: true },
  { id: 'dareu', name: 'Dareu', file: 'dareu.png' },
];

export const REPO_URL = 'https://github.com/SchiavonNathan/vylt';
export const RELEASES_URL = 'https://github.com/SchiavonNathan/vylt/releases/latest';
export const MSI_DOWNLOAD_URL =
  'https://github.com/SchiavonNathan/vylt/releases/latest/download/Vylt-Setup.msi';
export const EXE_DOWNLOAD_URL =
  'https://github.com/SchiavonNathan/vylt/releases/latest/download/Vylt.exe';
export const ISSUES_URL = 'https://github.com/SchiavonNathan/vylt/issues';
export const PRIVACY_URL = 'https://github.com/SchiavonNathan/vylt/blob/main/PRIVACY.md';
export const LICENSE_URL = 'https://github.com/SchiavonNathan/vylt/blob/main/LICENSE';
export const DEVICES_README_URL = 'https://github.com/SchiavonNathan/vylt#supported-devices';
