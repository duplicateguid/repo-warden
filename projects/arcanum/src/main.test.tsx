import { act, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { CSS_VAR_MAP, DEFAULT_THEME_ID, THEMES } from './app/lib/themes';

const crash = vi.hoisted(() => ({ app: false, provider: false }));
const reportUsage = vi.hoisted(() => vi.fn());

type Children = Readonly<{ children: React.ReactNode }>;

vi.mock('./app/api/client', () => ({
  reportUsage,
  api: { getConfig: () => Promise.resolve({}) },
}));
vi.mock('./app/App', () => ({
  default: () => {
    if (crash.app) throw new Error('app boom');
    return <div>app</div>;
  },
}));
vi.mock('./app/context/AppearanceContext', () => ({
  AppearanceProvider: ({ children }: Children) => {
    if (crash.provider) throw new Error('provider boom');
    return children;
  },
}));
vi.mock('./app/context/SessionContext', () => ({ SessionProvider: ({ children }: Children) => children }));
vi.mock('./app/context/NotificationContext', () => ({ NotificationProvider: ({ children }: Children) => children }));
vi.mock('./app/context/RepoLabelsContext', () => ({ RepoLabelsProvider: ({ children }: Children) => children }));

const THEME_KEY = 'arcanum-theme';

/** Runs the entry point against a fresh page. */
async function start() {
  document.body.innerHTML = '<div id="root"></div>';
  document.documentElement.removeAttribute('style');
  vi.resetModules();
  await act(async () => { await import('./main'); });
}

function expectTheme(id: string) {
  const { style } = document.documentElement;
  for (const [name, key] of CSS_VAR_MAP) {
    expect(style.getPropertyValue(name), name).toBe(THEMES[id][key]);
  }
}

describe('main', () => {
  beforeEach(() => {
    crash.app = false;
    crash.provider = false;
    localStorage.clear();
    reportUsage.mockReset();
    vi.spyOn(console, 'error').mockImplementation(() => {});
  });

  afterEach(() => {
    vi.restoreAllMocks();
    document.body.innerHTML = '';
  });

  it('renders the app', async () => {
    await start();
    expect(screen.getByText('app')).toBeInTheDocument();
  });

  it.each([
    { part: 'app' as const, message: 'app boom' },
    { part: 'provider' as const, message: 'provider boom' },
  ])('shows a themed fallback with a reload action when the $part crashes', async ({ part, message }) => {
    crash[part] = true;
    localStorage.setItem(THEME_KEY, 'synthwave');

    await start();

    expect(screen.getByRole('alert')).toHaveTextContent('Arcanum crashed');
    expect(screen.getByText(message)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Reload' })).toBeInTheDocument();
    expect(reportUsage).toHaveBeenCalledWith({ kind: 'error', source: 'UI', message });
    expectTheme('synthwave');
  });

  it('falls back to the default theme when the saved one cannot be read', async () => {
    crash.provider = true;
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error('denied'); });

    await start();

    expect(screen.getByRole('alert')).toBeInTheDocument();
    expectTheme(DEFAULT_THEME_ID);
  });
});
