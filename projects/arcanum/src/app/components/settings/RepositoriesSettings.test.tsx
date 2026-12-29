import { beforeEach, describe, expect, it, vi } from 'vitest';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { baseConfig, renderSettings, setupMocks } from './settingsFixture';
import { apiMock } from './settingsMocks';

describe('SettingsContent — tracked repositories list', () => {
  beforeEach(() => {
    setupMocks({ ...baseConfig, repos: [{ path: '/home/dev/projects/arcanum' }] as never[] });
  });

  it('fills the height of the tab instead of scrolling inside a fixed box', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Repositories'));
    const list = (await screen.findAllByTitle('Remove repository'))[0].closest('.overflow-y-auto');

    expect(list).toHaveClass('flex-1', 'min-h-0');
    expect(list?.className).not.toMatch(/max-h-/);
  });
});

describe('SettingsContent — scan root concurrency guard', () => {
  beforeEach(() => {
    setupMocks();
  });

  it('does not start a second scan when Enter is pressed while one is in progress', async () => {
    const user = userEvent.setup();
    let resolveScan: (value: { found: number; added: number }) => void = () => {};
    apiMock.scan.mockImplementation(
      () =>
        new Promise<{ found: number; added: number }>((resolve) => {
          resolveScan = resolve;
        }),
    );

    renderSettings();

    await user.click(await screen.findByRole('tab', { name: 'Repositories' }));

    const input = await screen.findByLabelText('Scan Roots');
    await user.type(input, '/home/user/projects');

    // First Enter kicks off the scan and clears the input. Re-typing and pressing
    // Enter again while the scan is still in progress must be ignored because the
    // handler now short-circuits on scanningRoot (matching the disabled button).
    await user.type(input, '{Enter}');
    await user.type(input, '/home/user/projects');
    await user.type(input, '{Enter}');

    expect(apiMock.scan).toHaveBeenCalledTimes(1);

    resolveScan({ found: 0, added: 0 });
    await waitFor(() => {
      expect(apiMock.getConfig).toHaveBeenCalled();
    });
  }, 15000);
});

describe('SettingsContent — refetching the repository list after a save', () => {
  const repos = [{ path: '/home/dev/projects/arcanum' }] as never[];

  beforeEach(() => {
    setupMocks({ ...baseConfig, repos, scan_roots: ['/home/dev/projects'] as never[] });
  });

  async function openRepositories(onConfigChanged: () => void) {
    const user = userEvent.setup();
    renderSettings({ onConfigChanged });
    await user.click(await screen.findByRole('tab', { name: 'Repositories' }));
    return user;
  }

  it.each([
    { removed: 'Remove repository', saved: { repos: [] }, refetches: 1 },
    { removed: 'Remove scan root', saved: { scan_roots: [] }, refetches: 0 },
  ])('$removed refetches $refetches times', async ({ removed, saved, refetches }) => {
    const onConfigChanged = vi.fn();
    const user = await openRepositories(onConfigChanged);

    await user.click(await screen.findByTitle(removed));

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalledWith(saved));
    expect(onConfigChanged).toHaveBeenCalledTimes(refetches);
  });

  it('refetches after adding a scan root', async () => {
    const onConfigChanged = vi.fn();
    const user = await openRepositories(onConfigChanged);

    await user.type(await screen.findByLabelText('Scan Roots'), '/home/dev/other{Enter}');

    await waitFor(() => expect(onConfigChanged).toHaveBeenCalledTimes(1));
  }, 15000);

  it('does not refetch when the save fails', async () => {
    apiMock.updateConfig.mockRejectedValue(new Error('disk full'));
    const onConfigChanged = vi.fn();
    const user = await openRepositories(onConfigChanged);

    await user.click(await screen.findByTitle('Remove repository'));

    await waitFor(() => expect(apiMock.updateConfig).toHaveBeenCalled());
    expect(onConfigChanged).not.toHaveBeenCalled();
  });
});
