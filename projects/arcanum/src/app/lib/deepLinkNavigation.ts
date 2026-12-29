/**
 * Routing a notification click from outside the router.
 *
 * The notification provider is mounted *above* `BrowserRouter` (see main.tsx), so
 * the code that raises a toast or an OS notification cannot call `useNavigate`. The
 * intent travels as a request instead, and a subscriber inside the router performs
 * it. Moving the provider would tie the notification socket to the router.
 */

type DeepLinkListener = (url: string) => void;

const listeners = new Set<DeepLinkListener>();

/**
 * The app-relative path a notification names, or `undefined` when it names none that
 * may be followed.
 *
 * This is the only gate in front of three delivery surfaces. A path that leaves the
 * origin makes react-router fall back to `location.assign`, a real external
 * navigation, so only `/` followed by something that is not another separator is
 * accepted. That refuses `https://host/…`, `//host/path` and `/\host`, which
 * browsers resolve like `//host`. Control characters are refused rather than
 * trimmed: the URL parser strips tabs and newlines, so `/<TAB>/host` is another
 * spelling of the same.
 */
export function notificationDeepLink(actionUrl: string | undefined): string | undefined {
  const url = actionUrl?.trim() ?? '';
  if (!url.startsWith('/')) return undefined;
  if (url[1] === '/' || url[1] === '\\') return undefined;
  if (hasControlCharacter(url)) return undefined;
  return url;
}

/**
 * Whether the value carries a character the URL parser would strip or treat as a
 * delimiter. Whitespace inside a path has no legitimate unescaped use — a real
 * one arrives percent-encoded — so its only purpose here is to smuggle a
 * separator past the prefix check.
 */
function hasControlCharacter(value: string): boolean {
  // eslint-disable-next-line no-control-regex
  return /[\u0000-\u0020\u007F]/.test(value);
}

/**
 * Ask the routed tree to navigate. Returns whether anybody was listening, so a
 * caller can tell "navigated" from "no listener received the request" — which is the
 * state during the first paint, before `AppInner` has mounted.
 */
export function requestDeepLink(url: string): boolean {
  const link = notificationDeepLink(url);
  if (link === undefined || listeners.size === 0) return false;
  // Dispatch from a snapshot, not from the live Set. A listener may unsubscribe
  // itself — `subscribeDeepLink` hands back the unsubscriber precisely so it
  // can — or subscribe another, and mutating the set mid-iteration would decide
  // which of its peers this dispatch reaches. Taking the copy first makes the
  // recipient list the one that existed when the link arrived.
  const recipients = [...listeners];
  for (const listener of recipients) listener(link);
  return true;
}

/** Subscribe to deep-link requests. Returns the unsubscribe. */
export function subscribeDeepLink(listener: DeepLinkListener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}
