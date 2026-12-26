import { describe, expect, it, beforeEach } from 'vitest';
import {
  THEMES,
  THEME_IDS,
  DEFAULT_THEME_ID,
  makeTheme,
  applyThemeToDOM,
  clearThemeFromDOM,
  type ArcanumTheme,
} from './themes';

const UI_TOKEN_KEYS: (keyof ArcanumTheme)[] = [
  'bgDeep', 'bgAlt', 'bgSurface', 'bgHover', 'border',
  'textMuted', 'textSecondary', 'textPrimary',
  'accentBlue', 'accentCyan', 'accentPurple', 'accentGreen', 'accentGold',
  'accentRed', 'accentOrange', 'accentTeal', 'accentBright',
  'gradientFrom', 'gradientVia', 'gradientTo',
  'sheetGlowFrom', 'sheetGlowTo',
];

describe('makeTheme', () => {
  const palette = [
    '#000001', '#000002', '#000003', '#000004', '#000005',
    '#000006', '#000007', '#000008',
    '#000009', '#00000a', '#00000b', '#00000c', '#00000d',
    '#00000e', '#00000f', '#000010', '#000011',
    '#000012', '#000013', '#000014',
    '#000015', '#000016',
  ] as const;

  it('zips the positional palette into the matching named fields in order', () => {
    const theme = makeTheme(
      { id: 't', label: 'T', description: 'desc' },
      palette,
      [[1, 2, 3]],
      [[4, 5, 6]],
    );

    UI_TOKEN_KEYS.forEach((key, i) => {
      expect(theme[key]).toBe(palette[i]);
    });
    expect(theme.animBase).toEqual([[1, 2, 3]]);
    expect(theme.animAccent).toEqual([[4, 5, 6]]);
  });

  it.each([
    { name: 'defaults light to undefined', meta: { id: 'a', label: 'A', description: 'd' }, wantLight: undefined },
    { name: 'passes light through', meta: { id: 'b', label: 'B', description: 'd', light: true }, wantLight: true },
  ])('$name', ({ meta, wantLight }) => {
    const theme = makeTheme(meta, palette, [[1, 2, 3]], [[4, 5, 6]]);
    expect(theme.id).toBe(meta.id);
    expect(theme.label).toBe(meta.label);
    expect(theme.description).toBe(meta.description);
    expect(theme.light).toBe(wantLight);
  });
});

describe('THEMES registry', () => {
  it('exposes a default theme that exists in the registry', () => {
    expect(THEME_IDS).toContain(DEFAULT_THEME_ID);
    expect(THEMES[DEFAULT_THEME_ID]).toBeDefined();
    expect(DEFAULT_THEME_ID).toBe('arcanum');
  });

  it.each(Object.entries(THEMES))('theme %s has all colour tokens populated', (id, theme) => {
    expect(theme.id).toBe(id);
    for (const key of UI_TOKEN_KEYS) {
      expect(typeof theme[key], `${id}.${String(key)}`).toBe('string');
      expect((theme[key] as string).length).toBeGreaterThan(0);
    }
    expect(theme.animBase.length).toBeGreaterThan(0);
    expect(theme.animAccent.length).toBeGreaterThan(0);
  });
});

describe('applyThemeToDOM / clearThemeFromDOM', () => {
  beforeEach(() => {
    document.documentElement.removeAttribute('style');
    document.documentElement.removeAttribute('data-theme');
    document.documentElement.classList.remove('dark');
  });

  it('sets CSS custom properties and toggles the dark class for dark themes', () => {
    applyThemeToDOM(THEMES['tokyo-night']);
    const root = document.documentElement;
    expect(root.style.getPropertyValue('--arc-bg-deep')).toBe('#1a1b26');
    expect(root.getAttribute('data-theme')).toBe('tokyo-night');
    expect(root.classList.contains('dark')).toBe(true);
  });

  it('removes the dark class for light themes', () => {
    document.documentElement.classList.add('dark');
    applyThemeToDOM(THEMES['obligatory-light']);
    expect(document.documentElement.classList.contains('dark')).toBe(false);
  });

  it('clears custom properties and the theme attribute', () => {
    applyThemeToDOM(THEMES['tokyo-night']);
    clearThemeFromDOM();
    const root = document.documentElement;
    expect(root.style.getPropertyValue('--arc-bg-deep')).toBe('');
    expect(root.getAttribute('data-theme')).toBeNull();
  });
});
