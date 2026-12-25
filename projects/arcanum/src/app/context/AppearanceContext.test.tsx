import { describe, expect, it, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, fireEvent } from '@testing-library/react';
import { AppearanceProvider, useAppearance } from './AppearanceContext';

const getConfig = vi.fn();
const updateConfig = vi.fn().mockResolvedValue(undefined);

vi.mock('../api/client', () => ({
  api: {
    getConfig: () => getConfig(),
    updateConfig: (patch: unknown) => updateConfig(patch),
  },
}));

function Probe() {
  const { appearance, setAppearance } = useAppearance();
  return (
    <div>
      <span data-testid="icon">{appearance.sidebarIconSize}</span>
      <span data-testid="width">{appearance.workspaceWidth}</span>
      <span data-testid="density">{appearance.density}</span>
      <span data-testid="show-version">{String(appearance.showVersion)}</span>
      <span data-testid="card-style">{appearance.cardStyle}</span>
      <span data-testid="extras">{[appearance.cardFont, appearance.cardFontSize, appearance.labelCustom, appearance.labelAi, appearance.labelState, appearance.backgroundGlyphs].join(' ')}</span>
      <button onClick={() => setAppearance({ cardStyle: 'tarot' })}>tarot</button>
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
    expect(screen.getByTestId('card-style')).toHaveTextContent('tarot');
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

  it('defaults to the ledger card style, ignores an unknown one, and persists a change', async () => {
    localStorage.clear();
    getConfig.mockResolvedValue({ appearance: { card_style: 'grimoire' } });

    render(
      <AppearanceProvider>
        <Probe />
      </AppearanceProvider>,
    );

    await waitFor(() => expect(getConfig).toHaveBeenCalled());
    expect(screen.getByTestId('card-style')).toHaveTextContent('ledger');

    fireEvent.click(screen.getByText('tarot'));
    expect(screen.getByTestId('card-style')).toHaveTextContent('tarot');
    await waitFor(() => {
      expect(updateConfig).toHaveBeenLastCalledWith(
        expect.objectContaining({ appearance: expect.objectContaining({ card_style: 'tarot' }) }),
      );
    });
  });
});
