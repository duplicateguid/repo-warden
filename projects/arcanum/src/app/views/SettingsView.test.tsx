import { beforeEach, describe, expect, it, vi } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ShellProvider, useShell } from '../shell/ShellContext';
import { SettingsView } from './SettingsView';
import type { AnimationLayers } from '../components/BackgroundAnimation';

const apiMock = vi.hoisted(() => ({
  getChangelog: vi.fn(),
}));

vi.mock('../components/SettingsContent', () => ({
  SettingsContent: ({ searchQuery }: { searchQuery?: string }) => (
    <div data-testid="settings-content">settings{searchQuery}</div>
  ),
}));

vi.mock('../api/client', () => ({
  api: apiMock,
}));

function TitleProbe() {
  const { topbarMeta, setSearchQuery } = useShell();
  return (
    <>
      <span data-testid="title">{topbarMeta.title ?? 'none'}</span>
      <input
        aria-label="query"
        placeholder={topbarMeta.showSearch ? topbarMeta.searchPlaceholder : ''}
        onChange={(e) => setSearchQuery(e.target.value)}
      />
    </>
  );
}

const noopLayers = {} as AnimationLayers;

function renderView(buildVersion: string | undefined = '1.2.3') {
  return render(
    <ShellProvider>
      <TitleProbe />
      <SettingsView
        animationEnabled
        onAnimationToggle={vi.fn()}
        animationLayers={noopLayers}
        onLayersChange={vi.fn()}
        onConfigChanged={vi.fn()}
        buildVersion={buildVersion}
      />
    </ShellProvider>,
  );
}

describe('SettingsView', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    apiMock.getChangelog.mockResolvedValue({ body: '## Highlights\n\nNew stuff.' });
  });

  it('renders the settings content', () => {
    renderView();
    expect(screen.getByTestId('settings-content')).toBeInTheDocument();
  });

  it('publishes the Settings topbar title', () => {
    renderView();
    expect(screen.getByTestId('title')).toHaveTextContent('Settings');
  });

  it('turns on the header search and passes the query to the settings', async () => {
    const user = userEvent.setup();
    renderView();

    await user.type(screen.getByPlaceholderText('Search settings…'), 'port');

    expect(screen.getByTestId('settings-content')).toHaveTextContent('settingsport');
  });

  it('renders the build version in the bottom-left corner', () => {
    renderView();
    expect(screen.getByRole('button', { name: 'v1.2.3' })).toBeInTheDocument();
  });

  it('does not render a version button when the build version is unknown', () => {
    renderView('');
    expect(screen.queryByRole('button', { name: /^v/ })).not.toBeInTheDocument();
  });

  it('opens the release notes pane and fetches the changelog when the version is clicked', async () => {
    const user = userEvent.setup();
    renderView();

    await user.click(screen.getByRole('button', { name: 'v1.2.3' }));

    expect(await screen.findByTestId('release-notes-pane')).toBeInTheDocument();
    await waitFor(() => expect(apiMock.getChangelog).toHaveBeenCalledWith('v1.2.3'));
    expect(await screen.findByText('New stuff.')).toBeInTheDocument();
  });

  it('closes the release notes pane on a second version click', async () => {
    const user = userEvent.setup();
    renderView();

    const versionButton = screen.getByRole('button', { name: 'v1.2.3' });
    await user.click(versionButton);
    expect(await screen.findByTestId('release-notes-pane')).toBeInTheDocument();

    await user.click(versionButton);
    expect(screen.queryByTestId('release-notes-pane')).not.toBeInTheDocument();
  });

  it('closes the release notes pane via its close button', async () => {
    const user = userEvent.setup();
    renderView();

    await user.click(screen.getByRole('button', { name: 'v1.2.3' }));
    expect(await screen.findByTestId('release-notes-pane')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Close release notes' }));
    expect(screen.queryByTestId('release-notes-pane')).not.toBeInTheDocument();
  });

  it('links to the correct GitHub release tag', async () => {
    const user = userEvent.setup();
    renderView();

    await user.click(screen.getByRole('button', { name: 'v1.2.3' }));

    const link = await screen.findByRole('link', { name: /View on GitHub/ });
    expect(link).toHaveAttribute('href', 'https://github.com/duplicateguid/repo-warden/releases/tag/v1.2.3');
  });
});
