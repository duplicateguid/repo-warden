import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import {
  AppearanceSettings,
  DEFAULT_APPEARANCE,
  applyAppearanceToDOM,
  clampFontSize,
  resolveFontStack,
  resolveSidebarIconSize,
  resolveWorkspaceWidth,
  resolveDensity,
  resolveBackgroundGlyphs,
  migrateSkin,
} from '../lib/fonts';
import { api, type AppearanceConfig } from '../api/client';

interface AppearanceContextValue {
  appearance: AppearanceSettings;
  /** Resolved terminal font-family stack (for xterm.js). */
  terminalFontStack: string;
  setAppearance: (patch: Partial<AppearanceSettings>) => void;
  /** Restores the fonts and font sizes; every other setting is kept. */
  resetFonts: () => void;
}

const AppearanceContext = createContext<AppearanceContextValue>({
  appearance: DEFAULT_APPEARANCE,
  terminalFontStack: resolveFontStack('terminal', DEFAULT_APPEARANCE.terminalFont),
  setAppearance: () => {},
  resetFonts: () => {},
});

const STORAGE_KEY = 'arcanum-appearance';

const FONT_DEFAULTS: Partial<AppearanceSettings> = {
  uiFont: DEFAULT_APPEARANCE.uiFont,
  uiFontSize: DEFAULT_APPEARANCE.uiFontSize,
  codeFont: DEFAULT_APPEARANCE.codeFont,
  codeFontSize: DEFAULT_APPEARANCE.codeFontSize,
  terminalFont: DEFAULT_APPEARANCE.terminalFont,
  terminalFontSize: DEFAULT_APPEARANCE.terminalFontSize,
  cardFont: DEFAULT_APPEARANCE.cardFont,
  cardFontSize: DEFAULT_APPEARANCE.cardFontSize,
};

function fromConfig(c: AppearanceConfig): AppearanceSettings {
  return {
    uiFont: c.ui_font || DEFAULT_APPEARANCE.uiFont,
    uiFontSize: clampFontSize('ui', c.ui_font_size || DEFAULT_APPEARANCE.uiFontSize),
    codeFont: c.code_font || DEFAULT_APPEARANCE.codeFont,
    codeFontSize: clampFontSize('code', c.code_font_size || DEFAULT_APPEARANCE.codeFontSize),
    terminalFont: c.terminal_font || DEFAULT_APPEARANCE.terminalFont,
    terminalFontSize: clampFontSize('terminal', c.terminal_font_size || DEFAULT_APPEARANCE.terminalFontSize),
    cardFont: c.card_font || DEFAULT_APPEARANCE.cardFont,
    cardFontSize: clampFontSize('card', c.card_font_size || DEFAULT_APPEARANCE.cardFontSize),
    sidebarIconSize: resolveSidebarIconSize(c.sidebar_icon_size || DEFAULT_APPEARANCE.sidebarIconSize),
    workspaceWidth: resolveWorkspaceWidth(c.workspace_width || DEFAULT_APPEARANCE.workspaceWidth),
    density: resolveDensity(c.density || DEFAULT_APPEARANCE.density),
    showVersion: c.show_version ?? DEFAULT_APPEARANCE.showVersion,
    skin: migrateSkin(c.skin, c.card_style),
    labelCustom: c.label_custom ?? DEFAULT_APPEARANCE.labelCustom,
    labelAi: c.label_ai ?? DEFAULT_APPEARANCE.labelAi,
    labelState: c.label_state ?? DEFAULT_APPEARANCE.labelState,
    backgroundGlyphs: resolveBackgroundGlyphs(c.background_glyphs || DEFAULT_APPEARANCE.backgroundGlyphs),
  };
}

function toConfig(s: AppearanceSettings): AppearanceConfig {
  return {
    ui_font: s.uiFont,
    ui_font_size: s.uiFontSize,
    code_font: s.codeFont,
    code_font_size: s.codeFontSize,
    terminal_font: s.terminalFont,
    terminal_font_size: s.terminalFontSize,
    sidebar_icon_size: s.sidebarIconSize,
    workspace_width: s.workspaceWidth,
    density: s.density,
    show_version: s.showVersion,
    skin: s.skin,
    card_font: s.cardFont,
    card_font_size: s.cardFontSize,
    label_custom: s.labelCustom,
    label_ai: s.labelAi,
    label_state: s.labelState,
    background_glyphs: s.backgroundGlyphs,
  };
}

function readStored(): AppearanceSettings | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    // `cardStyle` is the key stored before skins: read, never written back.
    const { cardStyle, ...parsed } = JSON.parse(raw) as Partial<AppearanceSettings> & { cardStyle?: string };
    return { ...DEFAULT_APPEARANCE, ...parsed, skin: migrateSkin(parsed.skin, cardStyle) };
  } catch {
    return null;
  }
}

export function AppearanceProvider({ children }: Readonly<{ children: React.ReactNode }>) {
  const [appearance, setAppearance] = useState<AppearanceSettings>(() => readStored() ?? DEFAULT_APPEARANCE);

  // Load from server only when localStorage has no preference (localStorage is authoritative).
  useEffect(() => {
    if (readStored()) return;
    api.getConfig().then((cfg) => {
      if (cfg.appearance) {
        setAppearance(fromConfig(cfg.appearance));
      }
    }).catch(() => { /* server not available — use defaults */ });
  }, []);

  useEffect(() => {
    applyAppearanceToDOM(appearance);
  }, [appearance]);

  const persist = useCallback((next: AppearanceSettings) => {
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
    } catch {
      // Ignore storage errors and keep the in-memory preference.
    }
    api.updateConfig({ appearance: toConfig(next) }).catch(() => { /* best-effort persist */ });
  }, []);

  const updateAppearance = useCallback((patch: Partial<AppearanceSettings>) => {
    setAppearance((prev) => {
      const next = { ...prev, ...patch };
      persist(next);
      return next;
    });
  }, [persist]);

  const resetFonts = useCallback(() => updateAppearance(FONT_DEFAULTS), [updateAppearance]);

  const value = useMemo<AppearanceContextValue>(() => ({
    appearance,
    terminalFontStack: resolveFontStack('terminal', appearance.terminalFont),
    setAppearance: updateAppearance,
    resetFonts,
  }), [appearance, updateAppearance, resetFonts]);

  return (
    <AppearanceContext.Provider value={value}>
      {children}
    </AppearanceContext.Provider>
  );
}

export function useAppearance(): AppearanceContextValue {
  return useContext(AppearanceContext);
}
