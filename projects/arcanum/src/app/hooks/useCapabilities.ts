import { useEffect, useState } from 'react';
import { api } from '../api/client';
import type { PlatformCapabilities } from '../api/types/settings';

/**
 * What the server's platform supports. Undefined while it is not known: before
 * the answer arrives, when the request fails, and from a server too old to say.
 * Treat undefined as supported; the server refuses what it cannot do.
 */
export function useCapabilities(): PlatformCapabilities | undefined {
  const [capabilities, setCapabilities] = useState<PlatformCapabilities>();

  useEffect(() => {
    let cancelled = false;
    api.getVersion()
      .then((response) => {
        if (!cancelled) setCapabilities(response.capabilities);
      })
      .catch(() => {
        // Best-effort: stays unknown.
      });
    return () => {
      cancelled = true;
    };
  }, []);

  return capabilities;
}
