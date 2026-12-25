import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, waitFor, fireEvent } from '@testing-library/react';
import { ThemeProvider, useTheme } from './ThemeContext';
import { DEFAULT_THEME_ID } from '../lib/themes';

const getConfig = vi.fn();
const updateConfig = vi.fn();

function createStorage(): Storage {
  const store = new Map<string, string>();
  return {
    get length() {
      return store.size;
    },
    clear: () => store.clear(),
    getItem: (key: string) => store.get(key) ?? null,
    key: (index: number) => Array.from(store.keys())[index] ?? null,
    removeItem: (key: string) => {
      store.delete(key);
    },
    setItem: (key: string, value: string) => {
      store.set(key, value);
    },
  };
}

vi.mock('../api/client', () => ({
  api: {
    getConfig: () => getConfig(),
    updateConfig: (patch: unknown) => updateConfig(patch),
  },
}));

function ProviderProbe() {
  const { themeId, setThemeId } = useTheme();
  return (
    <div>
      <span data-testid="theme-id">{themeId}</span>
      <button onClick={() => setThemeId('not-a-theme')}>invalid</button>
      <button onClick={() => setThemeId('synthwave')}>synthwave</button>
    </div>
  );
}

function DefaultProbe() {
  const { themeId, theme, setThemeId } = useTheme();
  setThemeId('synthwave');
  return (
    <div>
      <span data-testid="default-theme-id">{themeId}</span>
      <span data-testid="default-theme-label">{theme.label}</span>
    </div>
  );
}

describe('ThemeContext branch coverage', () => {
  beforeEach(() => {
    vi.stubGlobal('localStorage', createStorage());
    localStorage.clear();
    getConfig.mockReset();
    updateConfig.mockReset();
    getConfig.mockResolvedValue({});
    updateConfig.mockResolvedValue(undefined);
    document.documentElement.removeAttribute('data-theme');
    document.documentElement.className = '';
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('ignores invalid theme ids and swallows best-effort persistence failures for valid ids', async () => {
    updateConfig.mockRejectedValueOnce(new Error('server unavailable'));

    render(
      <ThemeProvider>
        <ProviderProbe />
      </ThemeProvider>,
    );

    await waitFor(() => expect(getConfig).toHaveBeenCalled());
    expect(screen.getByTestId('theme-id')).toHaveTextContent(DEFAULT_THEME_ID);

    fireEvent.click(screen.getByText('invalid'));

    expect(screen.getByTestId('theme-id')).toHaveTextContent(DEFAULT_THEME_ID);
    expect(localStorage.getItem('arcanum-theme')).toBeNull();
    expect(updateConfig).not.toHaveBeenCalled();

    fireEvent.click(screen.getByText('synthwave'));

    expect(screen.getByTestId('theme-id')).toHaveTextContent('synthwave');
    expect(localStorage.getItem('arcanum-theme')).toBe('synthwave');
    await waitFor(() => expect(updateConfig).toHaveBeenCalledWith({ theme: 'synthwave' }));
  });

  it('uses a valid localStorage preference without asking the server for config', async () => {
    localStorage.setItem('arcanum-theme', 'neon-arcana');

    render(
      <ThemeProvider>
        <ProviderProbe />
      </ThemeProvider>,
    );

    expect(screen.getByTestId('theme-id')).toHaveTextContent('neon-arcana');
    expect(getConfig).not.toHaveBeenCalled();
  });

  it('hydrates a valid server theme when localStorage has no preference', async () => {
    getConfig.mockResolvedValueOnce({ theme: 'synthwave' });

    render(
      <ThemeProvider>
        <ProviderProbe />
      </ThemeProvider>,
    );

    await waitFor(() => expect(screen.getByTestId('theme-id')).toHaveTextContent('synthwave'));
    expect(localStorage.getItem('arcanum-theme')).toBe('synthwave');
  });

  it('returns the default context value outside ThemeProvider', () => {
    render(<DefaultProbe />);

    expect(screen.getByTestId('default-theme-id')).toHaveTextContent(DEFAULT_THEME_ID);
    expect(screen.getByTestId('default-theme-label')).toHaveTextContent('Tokyo Night');
  });
});
