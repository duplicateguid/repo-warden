import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { THEMES, DEFAULT_THEME_ID, applyThemeToDOM, type ArcanumTheme } from '../lib/themes';
import { api } from '../api/client';

interface ThemeContextValue {
  themeId: string;
  theme: ArcanumTheme;
  setThemeId: (id: string) => void;
}

const ThemeContext = createContext<ThemeContextValue>({
  themeId: DEFAULT_THEME_ID,
  theme: THEMES[DEFAULT_THEME_ID],
  setThemeId: () => {},
});

const STORAGE_KEY = 'arcanum-theme';

/** The theme chosen in this browser, or the default when there is none to read. */
function savedThemeId(): string {
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    return saved && THEMES[saved] ? saved : DEFAULT_THEME_ID;
  } catch {
    return DEFAULT_THEME_ID;
  }
}

/**
 * Applies the saved theme before anything renders, so that the colour tokens
 * exist even when the first render crashes and no provider effect ever runs.
 */
export function applySavedTheme(): void {
  applyThemeToDOM(THEMES[savedThemeId()]);
}

export function ThemeProvider({ children }: Readonly<{ children: React.ReactNode }>) {
  const [themeId, setThemeId] = useState<string>(savedThemeId);

  const theme = THEMES[themeId] ?? THEMES[DEFAULT_THEME_ID];

  // Load theme from server config on mount ONLY if localStorage has no preference.
  useEffect(() => {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (saved && THEMES[saved]) {
      return; // localStorage is authoritative — don't override with server value
    }

    api.getConfig().then((cfg) => {
      if (cfg.theme && THEMES[cfg.theme]) {
        setThemeId(cfg.theme);
        localStorage.setItem(STORAGE_KEY, cfg.theme);
      }
    }).catch(() => { /* server not available — use default */ });
  }, []);

  useEffect(() => {
    applyThemeToDOM(theme);
  }, [theme]);

  const updateThemeId = useCallback((id: string) => {
    if (!THEMES[id]) return;
    setThemeId(id);
    localStorage.setItem(STORAGE_KEY, id);
    api.updateConfig({ theme: id }).catch(() => { /* best-effort persist */ });
  }, []);

  const value = useMemo<ThemeContextValue>(() => ({
    themeId,
    theme,
    setThemeId: updateThemeId,
  }), [themeId, theme, updateThemeId]);

  return (
    <ThemeContext.Provider value={value}>
      {children}
    </ThemeContext.Provider>
  );
}

export function useTheme(): ThemeContextValue {
  return useContext(ThemeContext);
}
