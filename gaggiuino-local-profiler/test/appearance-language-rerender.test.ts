import { describe, it, expect, beforeEach, vi } from 'vitest';

// #2286: switching the language on the Appearance page rebuilds the mobile nav
// editor, so its accessible names follow the new language.

// Every module the appearance boot step imports is mocked, so only its own
// wiring runs; the language select is a fake driven through a stub document.
vi.mock('../public-src/state/index.js', () => ({ S: {} }));
vi.mock('../public-src/i18n.js', () => ({
  setLang: vi.fn((_lang: string, onApplied?: () => void) => { onApplied?.(); }),
}));
vi.mock('../public-src/utils.js', () => ({ onThemeChange: vi.fn(), applyChartTheme: vi.fn() }));
vi.mock('../public-src/theme.js', () => ({
  THEME_STORAGE_KEY: 'glp_theme',
  applyTheme: vi.fn(),
  migrateLegacyAccent: vi.fn(() => 'amber-americano'),
}));
vi.mock('../public-src/components/machines-settings.js', () => ({
  applyActiveMachineAccentTheme: vi.fn(),
  renderAccentSwatches: vi.fn(),
  renderMachineSwitcher: vi.fn(),
}));
vi.mock('../public-src/components/shot-defaults-settings.js', () => ({ renderShotDefaultsSettingsCard: vi.fn() }));
vi.mock('../public-src/components/status.js', () => ({ updateStatus: vi.fn() }));
vi.mock('../public-src/components/topbar-machine-icon.js', () => ({ renderSettingsVerdict: vi.fn() }));
vi.mock('../public-src/storage.js', () => ({
  safeLocalStorage: { getItem: () => null, setItem: () => {} },
}));
vi.mock('../public-src/boot/home-country.js', () => ({
  renderHomeCountrySelect: vi.fn(),
  wireHomeCountrySetting: vi.fn(),
}));
vi.mock('../public-src/components/bottom-nav.js', () => ({ renderBottomNavSettings: vi.fn() }));

const g = globalThis as unknown as Record<string, unknown>;

const listeners: Record<string, () => void> = {};
const langSelect = {
  value: 'fr',
  addEventListener: (type: string, fn: () => void) => { listeners[type] = fn; },
};
g.document = {
  querySelectorAll: () => [],
  getElementById: (id: string) => (id === 'settingsLang' ? langSelect : null),
  documentElement: { dataset: {} },
};

const { wireAppearance } = await import('../public-src/boot/appearance.js');
const { setLang } = await import('../public-src/i18n.js');
const { renderHomeCountrySelect } = await import('../public-src/boot/home-country.js');
const { renderBottomNavSettings } = await import('../public-src/components/bottom-nav.js');
const { updateStatus } = await import('../public-src/components/status.js');
const { renderSettingsVerdict } = await import('../public-src/components/topbar-machine-icon.js');
const { renderMachineSwitcher, renderAccentSwatches } = await import('../public-src/components/machines-settings.js');
const { renderShotDefaultsSettingsCard } = await import('../public-src/components/shot-defaults-settings.js');

const setLangMock = vi.mocked(setLang);
const renderHomeCountrySelectMock = vi.mocked(renderHomeCountrySelect);
const renderBottomNavSettingsMock = vi.mocked(renderBottomNavSettings);
const renderMachineSwitcherMock = vi.mocked(renderMachineSwitcher);
const renderShotDefaultsSettingsCardMock = vi.mocked(renderShotDefaultsSettingsCard);

function fireChange(): void {
  const fn = listeners.change;
  if (!fn) throw new Error('the language select has no change listener');
  fn();
}

beforeEach(() => {
  vi.clearAllMocks();
  for (const key of Object.keys(listeners)) delete listeners[key];
});

describe('language switch on the Appearance page (#2286)', () => {
  it('rebuilds the nav editor after setting the new language', () => {
    wireAppearance();
    fireChange();

    expect(setLangMock).toHaveBeenCalledTimes(1);
    expect(setLangMock).toHaveBeenCalledWith('fr', expect.any(Function));
    expect(renderBottomNavSettingsMock).toHaveBeenCalledTimes(1);
    expect(renderBottomNavSettingsMock.mock.invocationCallOrder[0] ?? 0)
      .toBeGreaterThan(setLangMock.mock.invocationCallOrder[0] ?? 0);
  });

  it('still rebuilds the Home country select', () => {
    wireAppearance();
    fireChange();

    expect(renderHomeCountrySelectMock).toHaveBeenCalledTimes(1);
    expect(renderHomeCountrySelectMock.mock.invocationCallOrder[0] ?? 0)
      .toBeGreaterThan(setLangMock.mock.invocationCallOrder[0] ?? 0);
  });

  it('rebuilds the machine switcher and the shot logging defaults in the new language (#2465)', () => {
    wireAppearance();
    fireChange();

    const langAt = setLangMock.mock.invocationCallOrder[0] ?? 0;
    expect(renderMachineSwitcherMock).toHaveBeenCalledTimes(1);
    expect(renderMachineSwitcherMock.mock.invocationCallOrder[0] ?? 0).toBeGreaterThan(langAt);
    expect(renderShotDefaultsSettingsCardMock).toHaveBeenCalledTimes(1);
    expect(renderShotDefaultsSettingsCardMock.mock.invocationCallOrder[0] ?? 0).toBeGreaterThan(langAt);
  });

  it('wiring alone does not rebuild the nav editor', () => {
    wireAppearance();

    expect(setLangMock).not.toHaveBeenCalled();
    expect(renderBottomNavSettingsMock).not.toHaveBeenCalled();
    expect(renderMachineSwitcherMock).not.toHaveBeenCalled();
    expect(renderShotDefaultsSettingsCardMock).not.toHaveBeenCalled();
  });

  it('redraws the accent names and the machine display (#2585)', () => {
    wireAppearance();
    vi.mocked(renderAccentSwatches).mockClear();
    fireChange();

    expect(renderAccentSwatches).toHaveBeenCalledTimes(1);
    expect(updateStatus).toHaveBeenCalledTimes(1);
    // #2618: the status poll skips the settings heading while the live stream runs.
    expect(renderSettingsVerdict).toHaveBeenCalledTimes(1);
  });
});
