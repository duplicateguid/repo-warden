import { useCallback, useEffect, useRef, useState } from 'react';
import { api } from '../api/client';
import { subscribeToNotificationMessages } from '../api/notifications';
import { useVisibleInterval } from './useVisibleInterval';

const BUILD_VERSION_META_NAME = 'arc-build-version';
const SYSTEM_UPDATE_NOTIFICATION_TYPE = 'system.update';
const VERSION_POLL_INTERVAL_MS = 60_000;

interface WindowWithBuildVersion extends Window {
  __ARCANUM_BUILD_VERSION__?: string;
}

function normalizeVersion(version: string | null | undefined): string {
  return version?.trim().replace(/^v/, '') ?? '';
}

function readEmbeddedBuildVersion(): string {
  const meta = document.querySelector(`meta[name="${BUILD_VERSION_META_NAME}"]`);
  const metaVersion = normalizeVersion(meta?.getAttribute('content'));
  if (metaVersion) {
    return metaVersion;
  }

  const globalVersion = normalizeVersion((globalThis as unknown as WindowWithBuildVersion).__ARCANUM_BUILD_VERSION__);
  return globalVersion;
}

function isSystemUpdateNotification(message: { type: string; data: unknown }): boolean {
  if (message.type !== 'notification' || typeof message.data !== 'object' || message.data === null) {
    return false;
  }

  const notification = message.data as { type?: unknown };
  return notification.type === SYSTEM_UPDATE_NOTIFICATION_TYPE;
}

export interface VersionCheckState {
  isStale: boolean;
  serverVersion: string | null;
  buildVersion: string;
}

export function useVersionCheck(): VersionCheckState {
  const initialBuildVersion = readEmbeddedBuildVersion();
  const buildVersionRef = useRef(initialBuildVersion);
  const [buildVersion, setBuildVersion] = useState(initialBuildVersion);
  const [serverVersion, setServerVersion] = useState<string | null>(initialBuildVersion || null);
  const [isStale, setIsStale] = useState(false);

  const checkVersion = useCallback(async () => {
    try {
      const response = await api.getVersion();
      const nextServerVersion = normalizeVersion(response.version);
      if (!nextServerVersion) {
        return;
      }

      if (!buildVersionRef.current) {
        buildVersionRef.current = nextServerVersion;
        setBuildVersion(nextServerVersion);
      }

      setServerVersion(nextServerVersion);
      setIsStale(buildVersionRef.current !== nextServerVersion);
    } catch {
      // Best-effort version check.
    }
  }, []);

  useEffect(() => {
    void checkVersion();
  }, [checkVersion]);

  const pollVersion = useCallback(() => {
    void checkVersion();
  }, [checkVersion]);
  // Skipped while the tab is hidden; checks once when it is shown again.
  useVisibleInterval(pollVersion, VERSION_POLL_INTERVAL_MS);

  useEffect(() => {
    return subscribeToNotificationMessages((message) => {
      if (!isSystemUpdateNotification(message)) {
        return;
      }

      void checkVersion();
    });
  }, [checkVersion]);

  return {
    isStale,
    serverVersion,
    buildVersion,
  };
}
