import { describe, expect, it, beforeEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import {
  CARD_FONT_BUNDLED,
  UI_FONT_BUNDLED,
  UI_FONTS,
  CARD_FONT_INTERFACE,
  FONT_GROUPS,
  SIZE_LIMITS,
  effectiveGlyphSet,
  resolveBackgroundGlyphs,
  resolveFontStack,
  type BackgroundGlyphs,
  DEFAULT_APPEARANCE,
  DENSITIES,
  SIDEBAR_ICON_SIZES,
  WORKSPACE_WIDTHS,
  applyAppearanceToDOM,
  migrateSkin,
  resolveDensity,
  resolveSidebarIconSize,
  resolveWorkspaceWidth,
  type AppearanceSettings,
  type Density,
  type SidebarIconSize,
  type WorkspaceWidth,
} from './fonts';

describe('appearance defaults', () => {
  it('defaults sidebar icons to small and workspace width to comfortable', () => {
    expect(DEFAULT_APPEARANCE.sidebarIconSize).toBe('small');
    expect(DEFAULT_APPEARANCE.workspaceWidth).toBe('comfortable');
  });

  it('defaults density to comfortable (unchanged rhythm)', () => {
    expect(DEFAULT_APPEARANCE.density).toBe('comfortable');
    expect(DENSITIES).toEqual(['comfortable', 'compact']);
  });

  it('keeps the historical small icon sizing so the default layout is unchanged', () => {
    expect(SIDEBAR_ICON_SIZES.small).toEqual({ item: 44, icon: 20 });
  });

  it.each<[WorkspaceWidth, string]>([
    ['compact', 'clamp(960px, 78vw, 1100px)'],
    ['comfortable', 'clamp(960px, 85vw, 1500px)'],
    ['wide', 'clamp(960px, 90vw, 1800px)'],
    ['extra-wide', 'clamp(960px, 94vw, 2200px)'],
  ])('maps the %s preset to its capped-float clamp', (preset, clamp) => {
    expect(WORKSPACE_WIDTHS[preset]).toBe(clamp);
  });

  /*
   * The design invariant is not "the cap is <= some number we bump each time" —
   * that is a ratchet, not a test. It is that the panel stays a *bounded
   * centered float*: even on a 3840px 4K display it must leave real gutters on
   * both sides rather than growing to fill. Asserting the ceiling stays under
   * 70% of 3840px pins that (>=30% of the width survives as gutter) and keeps
   * failing for the case that actually matters — a preset that abandons the
   * float. A preset written without an `Npx` ceiling parses to NaN, and NaN
   * fails this comparison too, so an unbounded `clamp()` cannot sneak through.
   */
  const FOUR_K_WIDTH = 3840;
  const MAX_FLOAT_FRACTION_OF_4K = 0.7;

  it.each(Object.entries(WORKSPACE_WIDTHS))(
    'keeps the %s preset a bounded float with real gutters on a 4K display',
    (_preset, value) => {
      const cap = Number(/,\s*(\d+)px\)$/.exec(value)?.[1]);
      expect(cap).toBeLessThan(FOUR_K_WIDTH * MAX_FLOAT_FRACTION_OF_4K);
    },
  );

  /*
   * `--arc-workspace-max` in theme.css is the first-paint value, used before
   * `applyAppearanceToDOM` runs and overwrites it from WORKSPACE_WIDTHS. If the
   * two drift, nothing throws — the panel just renders at the stale width for
   * one frame and then snaps, a flash that is easy to ship and hard to notice.
   * Pin them together so the drift is a red test instead of a silent reflow.
   * (Vitest runs with the package root as cwd — see vite.config.ts `root`.)
   */
  it('keeps the theme.css first-paint fallback in sync with the comfortable preset', () => {
    const themeCss = readFileSync(resolve(process.cwd(), 'src/styles/theme.css'), 'utf8');
    const declared = /^\s*--arc-workspace-max:\s*(.+?);\s*$/m.exec(themeCss)?.[1];

    expect(
      declared,
      'theme.css must declare --arc-workspace-max as the pre-hydration fallback',
    ).toBeDefined();
    expect(
      declared,
      'theme.css --arc-workspace-max must equal WORKSPACE_WIDTHS.comfortable: it is the ' +
        'first-paint value before applyAppearanceToDOM overwrites it, so any drift renders ' +
        'the panel at the stale width for a frame and then snaps. Update both together.',
    ).toBe(WORKSPACE_WIDTHS.comfortable);
  });
});

describe('resolveSidebarIconSize', () => {
  it.each<[string, SidebarIconSize]>([
    ['small', 'small'],
    ['medium', 'medium'],
    ['large', 'large'],
  ])('passes through the known value %s', (input, expected) => {
    expect(resolveSidebarIconSize(input)).toBe(expected);
  });

  it('falls back to the default for unknown values', () => {
    expect(resolveSidebarIconSize('humongous')).toBe('small');
    expect(resolveSidebarIconSize('')).toBe('small');
  });
});

describe('resolveWorkspaceWidth', () => {
  it.each<[string, WorkspaceWidth]>([
    ['compact', 'compact'],
    ['comfortable', 'comfortable'],
    ['wide', 'wide'],
    ['extra-wide', 'extra-wide'],
  ])('passes through the known value %s', (input, expected) => {
    expect(resolveWorkspaceWidth(input)).toBe(expected);
  });

  it('falls back to the default for unknown values', () => {
    expect(resolveWorkspaceWidth('ultra')).toBe('comfortable');
    expect(resolveWorkspaceWidth('')).toBe('comfortable');
  });
});

describe('resolveDensity', () => {
  it.each<[string, Density]>([
    ['comfortable', 'comfortable'],
    ['compact', 'compact'],
  ])('passes through the known value %s', (input, expected) => {
    expect(resolveDensity(input)).toBe(expected);
  });

  it('falls back to comfortable for unknown values', () => {
    expect(resolveDensity('cozy')).toBe('comfortable');
    expect(resolveDensity('')).toBe('comfortable');
  });
});

describe('migrateSkin', () => {
  it.each<[string | undefined, string | undefined, string]>([
    ['ledger', 'tarot', 'ledger'],
    ['tarot', undefined, 'tarot'],
    [undefined, 'tarot', 'tarot'],
    [undefined, 'ledger', 'ledger'],
    [undefined, 'grimoire', 'ledger'],
    ['grimoire', 'ledger', 'ledger'],
    ['grimoire', undefined, 'tarot'],
    ['', '', 'tarot'],
    [undefined, undefined, 'tarot'],
  ])('reads skin %j and card style %j as %s', (skin, cardStyle, want) => {
    expect(migrateSkin(skin, cardStyle)).toBe(want);
  });

  it('defaults to the Tarot skin', () => {
    expect(DEFAULT_APPEARANCE.skin).toBe('tarot');
  });
});

describe('applyAppearanceToDOM layout vars', () => {
  beforeEach(() => {
    document.documentElement.removeAttribute('style');
    document.documentElement.removeAttribute('data-density');
  });

  function withLayout(patch: Partial<AppearanceSettings>): AppearanceSettings {
    return { ...DEFAULT_APPEARANCE, ...patch };
  }

  it('writes the dock + workspace CSS custom properties for the medium preset', () => {
    applyAppearanceToDOM(withLayout({ sidebarIconSize: 'medium', workspaceWidth: 'wide' }));
    const root = document.documentElement;
    expect(root.style.getPropertyValue('--arc-dock-item')).toBe('52px');
    expect(root.style.getPropertyValue('--arc-dock-icon')).toBe('24px');
    expect(root.style.getPropertyValue('--arc-workspace-max')).toBe(WORKSPACE_WIDTHS.wide);
  });

  it('falls back to defaults when given unknown layout values', () => {
    applyAppearanceToDOM(withLayout({
      sidebarIconSize: 'enormous' as SidebarIconSize,
      workspaceWidth: 'nonsense' as WorkspaceWidth,
    }));
    const root = document.documentElement;
    expect(root.style.getPropertyValue('--arc-dock-item')).toBe('44px');
    expect(root.style.getPropertyValue('--arc-workspace-max')).toBe(WORKSPACE_WIDTHS.comfortable);
  });

  it('sets the data-density attribute and falls back for unknown values', () => {
    const root = document.documentElement;

    applyAppearanceToDOM(withLayout({ density: 'compact' }));
    expect(root.getAttribute('data-density')).toBe('compact');

    applyAppearanceToDOM(withLayout({ density: 'comfortable' }));
    expect(root.getAttribute('data-density')).toBe('comfortable');

    applyAppearanceToDOM(withLayout({ density: 'snug' as Density }));
    expect(root.getAttribute('data-density')).toBe('comfortable');
  });
});

describe('card title font', () => {
  it('offers serifs, the interface font and the interface families', () => {
    const ids = FONT_GROUPS.card.map((f) => f.id);
    expect(ids).toContain(DEFAULT_APPEARANCE.cardFont);
    expect(ids).toContain(CARD_FONT_INTERFACE);
    expect(new Set(ids).size).toBe(ids.length);
  });

  it('defaults to the bundled face, with system serifs behind it', () => {
    expect(DEFAULT_APPEARANCE.cardFont).toBe(CARD_FONT_BUNDLED);
    expect(resolveFontStack('card', CARD_FONT_BUNDLED)).toMatch(/^"IM Fell English", .*serif$/);
  });

  it('follows the interface font when asked to', () => {
    expect(resolveFontStack('card', CARD_FONT_INTERFACE)).toBe('var(--arc-ui-font)');
  });

  it('falls back to the default serif for an unknown id', () => {
    expect(resolveFontStack('card', 'nope')).toBe(resolveFontStack('card', DEFAULT_APPEARANCE.cardFont));
  });

  it('writes the card font variables, clamping the size', () => {
    applyAppearanceToDOM({ ...DEFAULT_APPEARANCE, cardFont: 'palatino', cardFontSize: 99 });
    const root = document.documentElement;
    expect(root.style.getPropertyValue('--arc-card-font')).toContain('Palatino');
    expect(root.style.getPropertyValue('--arc-card-font-size')).toBe(`${SIZE_LIMITS.card.max}px`);
  });
});

describe('background glyph set', () => {
  it.each<[string, string]>([
    ['auto', 'auto'],
    ['classic', 'classic'],
    ['arcane', 'arcane'],
    ['runes', 'auto'],
    ['', 'auto'],
  ])('resolves %j to %s', (value, want) => {
    expect(resolveBackgroundGlyphs(value)).toBe(want);
  });

  it.each<[BackgroundGlyphs, 'classic' | 'arcane', string]>([
    ['auto', 'arcane', 'arcane'],
    ['auto', 'classic', 'classic'],
    ['classic', 'arcane', 'classic'],
    ['arcane', 'classic', 'arcane'],
  ])('draws %s over a %s skin as %s', (setting, skinGlyphs, want) => {
    expect(effectiveGlyphSet(setting, skinGlyphs)).toBe(want);
  });

  it('defaults to following the skin, with every label source on', () => {
    expect(DEFAULT_APPEARANCE.backgroundGlyphs).toBe('auto');
    expect([DEFAULT_APPEARANCE.labelCustom, DEFAULT_APPEARANCE.labelAi, DEFAULT_APPEARANCE.labelState]).toEqual([true, true, true]);
  });

  it('defaults the interface to the bundled Inter, named as its package registers it', () => {
    expect(DEFAULT_APPEARANCE.uiFont).toBe(UI_FONT_BUNDLED);
    expect(UI_FONTS.find((font) => font.id === UI_FONT_BUNDLED)?.stack).toContain('"Inter Variable"');
  });
});

