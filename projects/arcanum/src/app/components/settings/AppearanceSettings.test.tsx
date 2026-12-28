import { beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { chooseSkin, openAppearanceSections, renderSettings, setupMocks, switchNearText } from './settingsFixture';
import { apiMock } from './settingsMocks';
import { SKINS, type SkinId } from '../../skins/registry';

describe('SettingsContent — Appearance style panel', () => {
  beforeEach(() => {
    setupMocks();
    openAppearanceSections();
  });

  it('names the Style section once', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));

    expect(await screen.findAllByText('Style')).toHaveLength(1);
  });

  it('keeps the skin when the fonts are reset', async () => {
    const user = userEvent.setup();
    chooseSkin('ledger');
    renderSettings();

    await user.click(await screen.findByText('Appearance'));
    await user.click(screen.getByLabelText('Increase Interface size'));
    await user.click(screen.getByRole('button', { name: /Reset/ }));

    expect(screen.getByRole('button', { name: SKINS.ledger.label })).toHaveAttribute('aria-pressed', 'true');
    expect(JSON.parse(localStorage.getItem('arcanum-appearance') ?? '{}').skin).toBe('ledger');
  });
});

describe('SettingsContent — Appearance repo-card version toggle', () => {
  beforeEach(() => {
    setupMocks();
  });

  it('keeps the Style section collapsed by default', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));

    // Trigger is present, but its content (the toggle) is hidden until expanded.
    expect(await screen.findByRole('button', { name: 'Style' })).toBeInTheDocument();
    expect(screen.queryByLabelText('Show repo version on cards')).not.toBeInTheDocument();
  });

  it('persists the skin via updateConfig when expanded', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));
    await user.click(await screen.findByRole('button', { name: 'Style' }));
    await user.click(await screen.findByRole('button', { name: 'Ledger' }));

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith(
        expect.objectContaining({ appearance: expect.objectContaining({ skin: 'ledger' }) }),
      );
    });
  });

  it('offers a Card title font beside the other font groups', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));
    await user.click(await screen.findByRole('button', { name: /Fonts/ }));

    expect(await screen.findByText('Card title')).toBeInTheDocument();
  });

  it.each([
    { skin: 'tarot', shown: true },
    { skin: 'ledger', shown: false },
  ])('shows the card font and card labels under $skin: $shown', async ({ skin, shown }) => {
    const user = userEvent.setup();
    openAppearanceSections();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));
    await user.click(await screen.findByRole('button', { name: SKINS[skin as SkinId].label }));

    expect(screen.queryByText('Card title') !== null).toBe(shown);
    expect(screen.queryByText('Card labels') !== null).toBe(shown);
  });

  it('draws the settings blocks open on a paper skin, without a frame each', async () => {
    renderSettings();

    const block = (await screen.findByLabelText('Server Port')).closest('.arc-block');

    expect(block).not.toBeNull();
    expect(screen.queryByTestId('surface-frame')).not.toBeInTheDocument();
  });

  it('persists the background glyph set', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));
    await user.click(await screen.findByRole('button', { name: /Background Animation/ }));
    await user.click(await screen.findByRole('button', { name: 'Arcane' }));

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith(
        expect.objectContaining({ appearance: expect.objectContaining({ background_glyphs: 'arcane' }) }),
      );
    });
  });

  it('persists the version toggle via updateConfig when expanded', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));
    await user.click(await screen.findByRole('button', { name: 'Style' }));

    const toggle = await screen.findByLabelText('Show repo version on cards');
    await user.click(toggle);

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith(
        expect.objectContaining({ appearance: expect.objectContaining({ show_version: false }) }),
      );
    });
  });

  it('describes version resolution order', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Appearance'));
    await user.click(await screen.findByRole('button', { name: 'Style' }));

    const commandName = await screen.findByText('gol repo-version');
    expect(commandName.closest('p')).toHaveTextContent(
      'Display the resolved repo version (from version.yaml, falling back to gol repo-version) on each card',
    );
  });
});

describe('SettingsContent — extended settings coverage', () => {
  beforeEach(() => {
    setupMocks();
  });

  it('renders expanded appearance settings and persists theme, fonts, layout, cards, and layers', async () => {
    const user = userEvent.setup();
    const onAnimationToggle = vi.fn();
    const onLayersChange = vi.fn();
    openAppearanceSections();

    renderSettings({ onAnimationToggle, onLayersChange });
    await user.click(await screen.findByText('Appearance'));

    await user.click(await screen.findByRole('button', { name: /Synthwave/ }));
    await user.click(screen.getByLabelText('Increase Interface size'));
    await user.click(screen.getByLabelText('Decrease Code & Output size'));
    await user.click(screen.getByRole('button', { name: /Reset/ }));
    await user.click(screen.getByRole('button', { name: 'Medium' }));
    await user.click(screen.getByRole('button', { name: 'Extra Wide' }));
    await user.click(screen.getByLabelText('Compact density'));
    await user.click(screen.getByLabelText('Show repo version on cards'));
    await user.click(switchNearText('Background Animation', 1));
    await user.click(switchNearText('Glyphs'));
    await user.click(switchNearText('Constellation Flare'));

    expect(screen.getByText('The quick brown fox jumps over the lazy dog')).toBeInTheDocument();
    expect(screen.getByText("$ git status --short | grep '^??'")).toBeInTheDocument();
    expect(onAnimationToggle).toHaveBeenCalledWith(false);
    expect(onLayersChange).toHaveBeenCalledWith(expect.objectContaining({ glyphs: false }));
    expect(onLayersChange).toHaveBeenCalledWith(expect.objectContaining({ constellationFlare: false }));
    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith(expect.objectContaining({ theme: 'synthwave' }));
      expect(apiMock.updateConfig).toHaveBeenCalledWith(
        expect.objectContaining({ appearance: expect.objectContaining({ sidebar_icon_size: 'medium' }) }),
      );
    });
  }, 15000);
});
