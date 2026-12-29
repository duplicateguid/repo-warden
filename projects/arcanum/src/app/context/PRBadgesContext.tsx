import { createContext, useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { api, type PRBadges } from '../api/client';
import { useLiveRefresh } from '../hooks/useLiveRefresh';
import { NOTIFICATION_PR_REFRESH_COMPLETE } from '../lib/familiar-constants';

/** The events after which a card's pull request may differ. */
const BADGE_EVENTS = [NOTIFICATION_PR_REFRESH_COMPLETE, 'refresh.complete'];

const NO_BADGES: PRBadges = {};

/**
 * The cached pull request badges of the repository cards, undefined while they
 * are awaited. Outside a provider there are none, and each badge asks for its
 * own.
 */
export const PRBadgesContext = createContext<PRBadges | undefined>(NO_BADGES);

/** Loads the badges of every card in one request, and again on live-refresh events. */
export function PRBadgesProvider({ children }: Readonly<{ children: ReactNode }>) {
  const [badges, setBadges] = useState<PRBadges>();
  // Only the newest request may publish, so a slow one cannot undo a later one.
  const latest = useRef(0);

  const load = useCallback(() => {
    const request = ++latest.current;
    const publish = (next: PRBadges) => {
      if (request === latest.current) setBadges(next);
    };
    // A failed load leaves each badge to ask for itself.
    api.listPRBadges().then(
      (result) => publish(result.badges),
      () => publish(NO_BADGES),
    );
  }, []);

  useEffect(() => {
    load();
  }, [load]);
  useLiveRefresh(BADGE_EVENTS, load, { visibilityGated: true });

  return <PRBadgesContext.Provider value={badges}>{children}</PRBadgesContext.Provider>;
}
