import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, fireEvent } from '@testing-library/react';
import { AppearanceProvider, useAppearance } from './AppearanceContext';
import { DEFAULT_APPEARANCE } from '../lib/fonts';

const getConfig = vi.fn();
const updateConfig = vi.fn().mockResolvedValue(undefined);

vi.mock('../api/client', () => ({
  api: {
    getConfig: () => getConfig(),
    updateConfig: (patch: unknown) => updateConfig(patch),
  },
}));

function Probe() {
  const { appearance, setAppearance, resetFonts } = useAppearance();
  return (
    <div>
      <span data-testid="icon">{appearance.sidebarIconSize}</span>
      <span data-testid="width">{appearance.workspaceWidth}</span>
      <span data-testid="density">{appearance.density}</span>
      <span data-testid="show-version">{String(appearance.showVersion)}</span>
      <span data-testid="skin">{appearance.skin}</span>
      <span data-testid="extras">{[appearance.cardFont, appearance.cardFontSize, appearance.labelCustom, appearance.labelAi, appearance.labelState, appearance.backgroundGlyphs].join(' ')}</span>
      <button onClick={() => setAppearance({ skin: 'tarot' })}>tarot</button>
      <button onClick={resetFonts}>reset-fonts</button>
      <button onClick={() => setAppearance({ sidebarIconSize: 'large' })}>grow</button>
      <button onClick={() => setAppearance({ density: 'compact' })}>compact</button>
      <button onClick={() => setAppearance({ showVersion: false })}>hide-version</button>
    </div>
  );
}

describe('AppearanceContext layout settings', () => {
  beforeEach(() => {
    getConfig.mockReset();
    updateConfig.mockClear();
    document.documentElement.removeAttribute('style');
    document.documentElement.removeAttribute('data-density');
  });

  it('hydrates the new layout fields from server config and applies CSS vars', async () => {
    getConfig.mockResolvedValue({
      appearance: {
        ui_font: 'inter',
        ui_font_size: 16,
        code_font: 'fira-code',
        code_font_size: 13,
        terminal_font: 'hack',
        terminal_font_size: 13,
        sidebar_icon_size: 'large',
        workspace_width: 'extra-wide',
        density: 'compact',
        show_version: false,
        card_style: 'tarot',
        card_font: 'palatino',
        card_font_size: 22,
        label_ai: false,
        background_glyphs: 'arcane',
      },
    });

    render(
      <AppearanceProvider>
        <Probe />
      </AppearanceProvider>,
    );

    await waitFor(() => expect(screen.getByTestId('icon')).toHaveTextContent('large'));
    expect(screen.getByTestId('width')).toHaveTextContent('extra-wide');
    expect(screen.getByTestId('density')).toHaveTextContent('compact');
    expect(screen.getByTestId('show-version')).toHaveTextContent('false');
    expect(screen.getByTestId('skin')).toHaveTextContent('tarot');
    expect(document.documentElement.getAttribute('data-skin')).toBe('tarot');
    expect(screen.getByTestId('extras')).toHaveTextContent('palatino 22 true false true arcane');
    await waitFor(() => {
      expect(document.documentElement.style.getPropertyValue('--arc-dock-item')).toBe('60px');
      expect(document.documentElement.getAttribute('data-density')).toBe('compact');
    });
  });

  it('persists the layout fields back to the server config shape', async () => {
    getConfig.mockResolvedValue({});

    render(
      <AppearanceProvider>
        <Probe />
      </AppearanceProvider>,
    );

    fireEvent.click(screen.getByText('grow'));

    await waitFor(() => expect(updateConfig).toHaveBeenCalled());
    const payload = updateConfig.mock.calls.at(-1)?.[0] as { appearance: Record<string, unknown> };
    expect(payload.appearance.sidebar_icon_size).toBe('large');
    expect(payload.appearance.workspace_width).toBe('comfortable');
    expect(payload.appearance.density).toBe('comfortable');
    expect(screen.getByTestId('icon')).toHaveTextContent('large');

    fireEvent.click(screen.getByText('compact'));
    await waitFor(() => {
      const next = updateConfig.mock.calls.at(-1)?.[0] as { appearance: Record<string, unknown> };
      expect(next.appearance.density).toBe('compact');
    });
    expect(screen.getByTestId('density')).toHaveTextContent('compact');

    // show_version defaults to true and round-trips when toggled off.
    expect(screen.getByTestId('show-version')).toHaveTextContent('true');
    fireEvent.click(screen.getByText('hide-version'));
    await waitFor(() => {
      const next = updateConfig.mock.calls.at(-1)?.[0] as { appearance: Record<string, unknown> };
      expect(next.appearance.show_version).toBe(false);
    });
    expect(screen.getByTestId('show-version')).toHaveTextContent('false');
  });

  it.each<[string, Record<string, string>, string]>([
    ['a config with neither key', {}, 'tarot'],
    ['an old tarot card style', { card_style: 'tarot' }, 'tarot'],
    ['an old ledger card style', { card_style: 'ledger' }, 'ledger'],
    ['an unknown card style', { card_style: 'grimoire' }, 'ledger'],
    ['a skin, which wins over the card style', { skin: 'ledger', card_style: 'tarot' }, 'ledger'],
    ['an unknown skin', { skin: 'grimoire' }, 'tarot'],
  ])('takes the skin from %s', async (_name, stored, want) => {
    localStorage.clear();
    getConfig.mockResolvedValue({ appearance: stored });

    render(
      <AppearanceProvider>
        <Probe />
      </AppearanceProvider>,
    );

    await waitFor(() => expect(getConfig).toHaveBeenCalled());
    await waitFor(() => expect(document.documentElement.getAttribute('data-skin')).toBe(want));
    expect(screen.getByTestId('skin')).toHaveTextContent(want);
  });

  it.each<[string, Record<string, string>, string]>([
    ['nothing about cards', { density: 'compact' }, 'tarot'],
    ['a tarot card style', { cardStyle: 'tarot' }, 'tarot'],
    ['a ledger card style', { cardStyle: 'ledger' }, 'ledger'],
    ['a skin', { skin: 'ledger' }, 'ledger'],
  ])('migrates a browser store holding %s, and never writes the old keys', async (_name, stored, want) => {
    localStorage.clear();
    localStorage.setItem('arcanum-appearance', JSON.stringify(stored));

    render(
      <AppearanceProvider>
        <Probe />
      </AppearanceProvider>,
    );

    expect(screen.getByTestId('skin')).toHaveTextContent(want);
    expect(getConfig).not.toHaveBeenCalled();

    fireEvent.click(screen.getByText('grow'));
    await waitFor(() => expect(updateConfig).toHaveBeenCalled());
    const payload = updateConfig.mock.calls.at(-1)?.[0] as { appearance: Record<string, unknown> };
    expect(payload.appearance.skin).toBe(want);
    expect(payload.appearance).not.toHaveProperty('card_style');
    const saved = JSON.parse(localStorage.getItem('arcanum-appearance') ?? '{}') as Record<string, unknown>;
    expect(saved.skin).toBe(want);
    expect(saved).not.toHaveProperty('cardStyle');
  });
});

describe('AppearanceContext font reset', () => {
  beforeEach(() => {
    getConfig.mockReset();
    updateConfig.mockClear();
    localStorage.clear();
  });

  it('restores every font and size, and keeps every other setting', async () => {
    const others = {
      skin: 'ledger',
      sidebarIconSize: 'large',
      workspaceWidth: 'wide',
      density: 'compact',
      showVersion: false,
      labelCustom: false,
      labelAi: false,
      labelState: false,
      backgroundGlyphs: 'arcane',
    };
    const fonts = {
      uiFont: 'inter',
      uiFontSize: 16,
      codeFont: 'fira-code',
      codeFontSize: 15,
      terminalFont: 'hack',
      terminalFontSize: 15,
      cardFont: 'palatino',
      cardFontSize: 22,
    };
    localStorage.setItem('arcanum-appearance', JSON.stringify({ ...others, ...fonts }));
    render(
      <AppearanceProvider>
        <Probe />
      </AppearanceProvider>,
    );

    fireEvent.click(screen.getByText('reset-fonts'));

    await waitFor(() => expect(updateConfig).toHaveBeenCalled());
    const saved = JSON.parse(localStorage.getItem('arcanum-appearance') ?? '{}') as Record<string, unknown>;
    const defaults = Object.fromEntries(
      Object.keys(fonts).map((key) => [key, DEFAULT_APPEARANCE[key as keyof typeof fonts]]),
    );
    expect(saved).toMatchObject({ ...others, ...defaults });
  });
});
