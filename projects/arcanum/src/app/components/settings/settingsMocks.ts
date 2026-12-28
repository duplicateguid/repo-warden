import { vi } from 'vitest';

/** The mocked modules' functions; `settingsFixture` installs them. */
export const apiMock = {
  getConfig: vi.fn(),
  updateConfig: vi.fn(),
  getCopilotModels: vi.fn(),
  forceUpdate: vi.fn(),
  getVersion: vi.fn(),
  scan: vi.fn(),
};

export const notificationMock = {
  getNotificationPreferences: vi.fn(),
  updateNotificationPreferences: vi.fn(),
  getNotificationMetadata: vi.fn(),
  syncPreferences: vi.fn(),
};

export const autoReloadMock = {
  isAutoReloadEnabled: vi.fn(() => true),
  setAutoReloadEnabled: vi.fn(),
};
