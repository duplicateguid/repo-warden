import { beforeEach, describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { chooseSkin, renderSettings, setupMocks, switchNearText } from './settingsFixture';
import { apiMock } from './settingsMocks';
import { PREVIEW_PRS } from './PRLayoutPreview';

describe('SettingsContent — PR list layout selector', () => {
  beforeEach(() => {
    setupMocks();
    chooseSkin('ledger');
  });

  it('persists the chosen layout via updateConfig', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Pull Requests'));

    await user.click(await screen.findByRole('button', { name: 'Cards' }));

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith({ pr_layout: 'b' });
    }, { timeout: 10000 });
  });

  it('renders all four layout options', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Pull Requests'));

    expect(await screen.findByRole('button', { name: 'Current' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Refined List' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Cards' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Status Grid' })).toBeInTheDocument();
  });

  it('redraws the preview in the chosen layout', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Pull Requests'));
    const preview = await screen.findByTestId('pr-layout-preview');
    expect(preview).toHaveAttribute('data-layout', 'current');
    expect(preview).toHaveAttribute('inert');
    expect(within(preview).queryByText('Diff · Age')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Status Grid' }));

    expect(preview).toHaveAttribute('data-layout', 'c');
    expect(within(preview).getByText('Diff · Age')).toBeInTheDocument();
  });

  it('shows description snippets in the preview only when Expanded view is on', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Pull Requests'));
    const preview = await screen.findByTestId('pr-layout-preview');
    const snippet = PREVIEW_PRS[0].bodySnippet;
    expect(within(preview).queryByText(snippet)).not.toBeInTheDocument();

    await user.click(switchNearText('Expanded view'));

    expect(within(preview).getByText(snippet)).toBeInTheDocument();
  });

  it('no longer offers the auto-open toggle, which nothing reads', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Pull Requests'));
    await screen.findByTestId('pr-layout-preview');
    expect(screen.queryByText('Auto-open on repo click')).not.toBeInTheDocument();
  });
});

describe('SettingsContent — a skin with its own pull request list', () => {
  beforeEach(() => {
    setupMocks();
  });

  it.each([
    { skin: 'ledger', shown: true },
    { skin: 'tarot', shown: false },
  ] as const)('offers the list layout and its preview under $skin: $shown', async ({ skin, shown }) => {
    const user = userEvent.setup();
    chooseSkin(skin);
    renderSettings();

    await user.click(await screen.findByText('Pull Requests'));

    expect(await screen.findByText('Display Fields')).toBeInTheDocument();
    expect(screen.queryByText('List Layout') !== null).toBe(shown);
    expect(screen.queryByTestId('pr-layout-preview') !== null).toBe(shown);
    expect(screen.queryByText(/the preview above updates/) !== null).toBe(shown);
    expect(screen.queryByText('Expanded view') !== null).toBe(shown);
    expect(screen.queryByText(/how much of each PR/) !== null).toBe(shown);
  });
});

describe('SettingsContent — extended settings coverage', () => {
  beforeEach(() => {
    setupMocks();
  });

  it('updates pull request display fields, preview badge, cache, and pane toggles', async () => {
    const user = userEvent.setup();
    chooseSkin('ledger');
    renderSettings();

    await user.click(await screen.findByText('Pull Requests'));
    expect(await screen.findByText('✓ Approved')).toBeInTheDocument();
    expect(screen.getByText('+42')).toBeInTheDocument();
    expect(screen.getAllByText('→ main')).toHaveLength(PREVIEW_PRS.length);

    await user.click(switchNearText('Review Decision'));
    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith(
        expect.objectContaining({ pr_display: expect.objectContaining({ review_decision: false }) }),
      );
    });
    expect(screen.queryByText('✓ Approved')).not.toBeInTheDocument();

    const ttlInput = screen.getByDisplayValue('120');
    await user.click(ttlInput);
    await user.keyboard('{Control>}a{/Control}3');
    await user.click(switchNearText('Expanded view'));

    await waitFor(() => {
      expect(apiMock.updateConfig).toHaveBeenCalledWith(expect.objectContaining({ pr_cache_ttl_minutes: 5 }));
      expect(apiMock.updateConfig).toHaveBeenCalledWith(expect.objectContaining({ pr_expanded_view: true }));
    });
  }, 15000);
});
