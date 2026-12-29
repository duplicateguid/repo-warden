import { beforeEach, describe, expect, it, vi } from 'vitest';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { darwinCapabilities, linuxCapabilities, renderSettings, setupMocks, switchNearText } from './settingsFixture';
import { apiMock, autoReloadMock } from './settingsMocks';

describe('SettingsContent — extended settings coverage', () => {
  beforeEach(() => {
    setupMocks();
  });

  it('covers software update toggles and manual update outcomes', async () => {
    const user = userEvent.setup();
    renderSettings();

    await user.click(await screen.findByText('Updates'));
    await user.click(switchNearText('Auto-update'));
    await user.click(switchNearText('Auto-reload after update'));

    apiMock.forceUpdate.mockResolvedValueOnce({ status: 'updated', version: '9.9.9' });
    await user.click(screen.getByRole('button', { name: /Check for Updates/ }));
    expect(await screen.findByText('Updated to 9.9.9. Reloading...')).toBeInTheDocument();

    apiMock.forceUpdate.mockResolvedValueOnce({ status: 'noop', version: '9.9.9' });
    await user.click(screen.getByRole('button', { name: /Check for Updates/ }));
    expect(await screen.findByText('Already up to date.')).toBeInTheDocument();

    apiMock.forceUpdate.mockRejectedValueOnce(new Error('network down'));
    await user.click(screen.getByRole('button', { name: /Check for Updates/ }));
    expect(await screen.findByText('network down')).toBeInTheDocument();
    expect(autoReloadMock.setAutoReloadEnabled).toHaveBeenCalledWith(false);
    expect(apiMock.updateConfig).toHaveBeenCalledWith({ auto_update: false });
  }, 15000);

  it.each([
    { platform: 'macOS', capabilities: darwinCapabilities },
    { platform: 'this platform', capabilities: { ...darwinCapabilities, os: 'freebsd' } },
  ])('disables in-app updates and names the command on $platform', async ({ platform, capabilities }) => {
    apiMock.getVersion.mockResolvedValue({ version: '1.10.0', capabilities });
    const user = userEvent.setup();
    renderSettings();
    await user.click(await screen.findByText('Updates'));

    const reason = await screen.findByText(new RegExp(`cannot update itself on ${platform}`));
    expect(reason).toHaveTextContent('arc update');
    const button = screen.getByRole('button', { name: /Check for Updates/ });
    const autoUpdate = switchNearText('Auto-update');
    for (const control of [button, autoUpdate]) {
      expect(control).toBeDisabled();
      expect(control).toHaveAttribute('aria-describedby', reason.id);
    }
    expect(autoUpdate).not.toBeChecked();
    expect(screen.getByText('Never')).toBeInTheDocument();
    expect(switchNearText('Auto-reload after update')).toBeEnabled();
  });

  it.each([
    { server: 'a Linux server', response: { version: '1.10.0', capabilities: linuxCapabilities } },
    { server: 'a server without capabilities', response: { version: '1.9.10' } },
  ])('keeps in-app updates for $server', async ({ response }) => {
    apiMock.getVersion.mockResolvedValue(response);
    const user = userEvent.setup();
    renderSettings();
    await user.click(await screen.findByText('Updates'));

    expect(screen.getByRole('button', { name: /Check for Updates/ })).toBeEnabled();
    expect(switchNearText('Auto-update')).toBeEnabled();
    expect(switchNearText('Auto-update')).toBeChecked();
    expect(screen.queryByText(/cannot update itself/)).not.toBeInTheDocument();
    expect(screen.getByText('Every 24 hours')).toBeInTheDocument();
  });

  // Both cases check that every deferred reload timer the component schedules is
  // cleared before it goes away. They record the timer ids: waiting to see whether
  // `reload` is called would be slow and could only show that it has not fired yet.
  // The number of scheduled timers is asserted too, so that a component which
  // schedules none fails.
  it.each([
    { label: 'on unmount so it cannot fire into a torn-down document', updates: ['9.9.9'] },
    { label: 'for every run of the re-entrant handler, not just the most recent', updates: ['9.9.9', '9.9.10'] },
  ])('clears the deferred reload timer $label', async ({ updates }) => {
    const RELOAD_DELAY_MS = 2000;
    const scheduled = new Set<unknown>();
    const cleared = new Set<unknown>();

    // Delegate to the real implementations: userEvent and RTL both schedule
    // their own timers through these, so replacing rather than wrapping them
    // would change the behaviour under test.
    const realSetTimeout = globalThis.setTimeout;
    const realClearTimeout = globalThis.clearTimeout;
    const setTimeoutSpy = vi
      .spyOn(globalThis, 'setTimeout')
      .mockImplementation(((handler: TimerHandler, timeout?: number, ...args: unknown[]) => {
        const id = realSetTimeout(handler as () => void, timeout, ...args);
        if (timeout === RELOAD_DELAY_MS) scheduled.add(id);
        return id;
      }) as typeof globalThis.setTimeout);
    const clearTimeoutSpy = vi
      .spyOn(globalThis, 'clearTimeout')
      .mockImplementation(((id?: ReturnType<typeof setTimeout>) => {
        cleared.add(id);
        realClearTimeout(id);
      }) as typeof globalThis.clearTimeout);

    const user = userEvent.setup();
    const reloadSpy = vi.fn();
    const originalLocation = globalThis.location;
    Object.defineProperty(globalThis, 'location', {
      configurable: true,
      value: { ...originalLocation, reload: reloadSpy },
    });

    try {
      const { unmount } = renderSettings();
      await user.click(await screen.findByText('Updates'));

      // `finally { setUpdating(false) }` re-enables the button while the first
      // timer is still pending, so the handler is re-entrant and a second run
      // must not overwrite the ref and strand its predecessor past unmount.
      for (const version of updates) {
        apiMock.forceUpdate.mockResolvedValueOnce({ status: 'updated', version });
        await user.click(screen.getByRole('button', { name: /Check for Updates/ }));
        expect(await screen.findByText(`Updated to ${version}. Reloading...`)).toBeInTheDocument();
      }

      // Fails if the component ever stops scheduling, so the clearing
      // assertion below cannot be satisfied by an empty set.
      expect(scheduled.size).toBe(updates.length);

      unmount();

      expect([...scheduled].filter((id) => !cleared.has(id))).toEqual([]);
      expect(reloadSpy).not.toHaveBeenCalled();
    } finally {
      setTimeoutSpy.mockRestore();
      clearTimeoutSpy.mockRestore();
      Object.defineProperty(globalThis, 'location', {
        configurable: true,
        value: originalLocation,
      });
    }
  });

  it('reloads after an update only once the server reports the new version', async () => {
    const versions = [new Error('restarting'), '1.0.0', 'v9.9.9'];
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const reloadSpy = vi.fn();
    const originalLocation = globalThis.location;
    Object.defineProperty(globalThis, 'location', {
      configurable: true,
      value: { ...originalLocation, reload: reloadSpy },
    });
    try {
      const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
      renderSettings();
      await user.click(await screen.findByText('Updates'));
      // Queued after the capabilities read on mount, so these answer the reload checks.
      apiMock.getVersion.mockClear();
      for (const version of versions) {
        if (version instanceof Error) apiMock.getVersion.mockRejectedValueOnce(version);
        else apiMock.getVersion.mockResolvedValueOnce({ version, capabilities: linuxCapabilities });
      }
      apiMock.forceUpdate.mockResolvedValueOnce({ status: 'updated', version: '9.9.9' });
      await user.click(screen.getByRole('button', { name: /Check for Updates/ }));
      expect(await screen.findByText('Updated to 9.9.9. Reloading...')).toBeInTheDocument();

      // First check after 2s fails, the second sees the old version.
      await vi.advanceTimersByTimeAsync(3000);
      expect(apiMock.getVersion).toHaveBeenCalledTimes(2);
      expect(reloadSpy).not.toHaveBeenCalled();

      await vi.advanceTimersByTimeAsync(1000);
      expect(apiMock.getVersion).toHaveBeenCalledTimes(3);
      expect(reloadSpy).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
      Object.defineProperty(globalThis, 'location', {
        configurable: true,
        value: originalLocation,
      });
    }
  });
});
