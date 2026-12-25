import { useEffect } from 'react';
import { useNavigate } from 'react-router';
import { subscribeDeepLink } from '../lib/deepLinkNavigation';

/**
 * Performs deep-link requests raised from outside the router — a clicked toast,
 * or a clicked OS notification. Mount once, inside `BrowserRouter`.
 *
 * See `lib/deepLinkNavigation` for why the request and the navigation are split
 * in the first place.
 */
export function useDeepLinkNavigation(): void {
  const navigate = useNavigate();
  useEffect(() => subscribeDeepLink((url) => navigate(url)), [navigate]);
}
