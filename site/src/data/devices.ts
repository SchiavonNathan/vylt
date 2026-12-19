export type DeviceCategory = 'all' | 'mouse' | 'headset' | 'keyboard' | 'controller' | 'audio';

export interface BrandLogo {
  id: string;
  name: string;
  file: string;
  categories: Exclude<DeviceCategory, 'all'>[];
  /** Slight visual optical scale adjustment for wide wordmarks vs compact marks */
  wide?: boolean;
}

/**
 * Exact 35 official monochrome brand emblems bundled inside Vylt (internal/ui/brands),
 * tagged by supported peripheral categories for instant filtering.
 */
export const BRAND_GRID: BrandLogo[] = [
  { id: 'mchose', name: 'MCHOSE', file: 'mchose.png', categories: ['mouse', 'headset', 'keyboard'] },
  { id: 'atk', name: 'ATK', file: 'atk.png', categories: ['mouse', 'keyboard'] },
  { id: '8bitdo', name: '8BitDo', file: '8bitdo.png', wide: true, categories: ['controller', 'keyboard'] },
  { id: 'logitech', name: 'Logitech G', file: 'logitech.png', categories: ['mouse', 'headset', 'keyboard'] },
  { id: 'razer', name: 'Razer', file: 'razer.png', categories: ['mouse', 'headset', 'keyboard'] },
  { id: 'steelseries', name: 'SteelSeries', file: 'steelseries.png', categories: ['mouse', 'headset'] },
  { id: 'corsair', name: 'Corsair', file: 'corsair.png', categories: ['mouse', 'headset', 'keyboard'] },

  { id: 'hyperx', name: 'HyperX', file: 'hyperx.png', wide: true, categories: ['mouse', 'headset'] },
  { id: 'playstation', name: 'PlayStation', file: 'playstation.png', categories: ['controller', 'headset'] },
  { id: 'sony', name: 'Sony', file: 'sony.png', wide: true, categories: ['headset', 'audio', 'controller'] },
  { id: 'xbox', name: 'Xbox', file: 'xbox.png', categories: ['controller', 'headset'] },
  { id: 'apple', name: 'Apple', file: 'apple.png', categories: ['audio'] },
  { id: 'samsung', name: 'Samsung', file: 'samsung.png', wide: true, categories: ['audio'] },
  { id: 'google', name: 'Google', file: 'google.png', categories: ['audio'] },

  { id: 'keychron', name: 'Keychron', file: 'keychron.png', categories: ['keyboard', 'mouse'] },
  { id: 'asus', name: 'ASUS ROG', file: 'asus.png', wide: true, categories: ['mouse', 'headset', 'keyboard'] },
  { id: 'jbl', name: 'JBL', file: 'jbl.png', categories: ['headset', 'audio'] },
  { id: 'nintendo', name: 'Nintendo', file: 'nintendo.png', categories: ['controller'] },
  { id: 'pulsar', name: 'Pulsar', file: 'pulsar.png', categories: ['mouse'] },
  { id: 'lamzu', name: 'Lamzu', file: 'lamzu.png', wide: true, categories: ['mouse'] },
  { id: 'glorious', name: 'Glorious', file: 'glorious.png', wide: true, categories: ['mouse', 'keyboard'] },

  { id: 'rapoo', name: 'Rapoo', file: 'rapoo.png', wide: true, categories: ['mouse', 'keyboard'] },
  { id: 'astro', name: 'Astro', file: 'astro.png', wide: true, categories: ['headset'] },
  { id: 'redragon', name: 'Redragon', file: 'redragon.png', categories: ['mouse', 'keyboard', 'headset'] },
  { id: 'attackshark', name: 'Attack Shark', file: 'attackshark.png', categories: ['mouse', 'keyboard'] },
  { id: 'aula', name: 'Aula', file: 'aula.png', categories: ['keyboard', 'mouse'] },
  { id: 'ajazz', name: 'Ajazz', file: 'ajazz.png', categories: ['mouse', 'keyboard'] },
  { id: 'wooting', name: 'Wooting', file: 'wooting.png', categories: ['keyboard'] },

  { id: 'zaopin', name: 'Zaopin', file: 'zaopin.png', wide: true, categories: ['mouse'] },
  { id: 'endgamegear', name: 'Endgame Gear', file: 'endgamegear.png', categories: ['mouse'] },
  { id: 'edifier', name: 'Edifier', file: 'edifier.png', wide: true, categories: ['audio', 'headset'] },
  { id: 'fifine', name: 'Fifine', file: 'fifine.png', wide: true, categories: ['audio', 'headset'] },
  { id: 'sennheiser', name: 'Sennheiser', file: 'sennheiser.png', categories: ['audio', 'headset'] },
  { id: 'bose', name: 'Bose', file: 'bose.png', wide: true, categories: ['audio'] },
  { id: 'dareu', name: 'Dareu', file: 'dareu.png', categories: ['mouse', 'keyboard'] },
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
