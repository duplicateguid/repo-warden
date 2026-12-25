/**
 * Routing a notification click from outside the router.
 *
 * The notification provider is mounted *above* `BrowserRouter` (see main.tsx),
 * so the code that raises a toast or an OS notification cannot call
 * `useNavigate`. That is why only the notification panel — which renders deep
 * inside the routed tree — could ever follow an `actionUrl`, and why the two
 * louder delivery surfaces were dead ends: a mention could interrupt you and
 * then refuse to take you anywhere.
 *
 * Rather than move the provider (which would put the notification socket under
 * the router's lifecycle for no reason), the intent travels as a request and a
 * subscriber inside the router performs it. The provider says *where to go*; the
 * routed tree owns *going*.
 */

type DeepLinkListener = (url: string) => void;

const listeners = new Set<DeepLinkListener>();

/**
 * The app-relative path a notification names, or `undefined` when it names none
 * that may be followed.
 *
 * The rule is narrow on purpose, because this is the single gate in front of
 * three delivery surfaces and the failure is not a harmless no-op: react-router
 * hands an unroutable path to `history.pushState`, which throws for a
 * cross-origin result, and its catch falls through to `location.assign` — a real
 * external navigation.
 *
 * So a followable link is a path, and a path is `/` followed by something that
 * is not another separator. That covers the obvious `https://host/…`, the
 * protocol-relative `//host/path` that passes a naive "starts with /" test, and
 * `/\host` — which the WHATWG parser resolves exactly like `//host` because it
 * treats a backslash as a separator for special schemes. Control characters are
 * refused outright rather than trimmed, since the parser strips embedded tabs
 * and newlines before resolving, so `/<TAB>/host` is another spelling of the
 * same thing.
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
