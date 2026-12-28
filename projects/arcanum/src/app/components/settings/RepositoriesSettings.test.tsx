import { beforeEach, describe, expect, it } from 'vitest';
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
