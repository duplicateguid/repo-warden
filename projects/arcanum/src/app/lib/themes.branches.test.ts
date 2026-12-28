import { describe, expect, it } from 'vitest';

import { THEMES, applyThemeToDOM } from './themes';

describe('theme DOM helpers', () => {
  it('removes the dark class when applying a light theme', () => {
    document.documentElement.classList.add('dark');

    applyThemeToDOM(THEMES['obligatory-light']);

    expect(document.documentElement.classList.contains('dark')).toBe(false);
    expect(document.documentElement.getAttribute('data-theme')).toBe('obligatory-light');
    expect(document.documentElement.style.getPropertyValue('--arc-bg-deep')).toBe(THEMES['obligatory-light'].bgDeep);
  });

  it('adds the dark class and sets the theme properties for dark themes', () => {
    applyThemeToDOM(THEMES['tokyo-night']);

    expect(document.documentElement.classList.contains('dark')).toBe(true);
    expect(document.documentElement.getAttribute('data-theme')).toBe('tokyo-night');
    expect(document.documentElement.style.getPropertyValue('--arc-accent-blue')).toBe(THEMES['tokyo-night'].accentBlue);
  });
});
