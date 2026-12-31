/**
 * The daemon mints a fresh auth token every time it starts and injects it into
 * index.html as a meta tag. A tab that outlives the daemon (a reboot, a service
 * restart, a browser session restore) therefore holds a token the new daemon
 * rejects. This module is the single reader of that tag, and can replace a
 * stale token with the current one without a page reload.
 */

const AUTH_TOKEN_META_NAME = 'arc-auth-token';
const AUTH_TOKEN_SELECTOR = `meta[name="${AUTH_TOKEN_META_NAME}"]`;
const AUTHORIZATION_HEADER = 'Authorization';
export const HTTP_UNAUTHORIZED = 401;
const INDEX_PATH = '/';

let refreshInFlight: Promise<boolean> | null = null;

/** Read the auth token injected into index.html by the server. */
export function getAuthToken(): string | null {
  return document.querySelector(AUTH_TOKEN_SELECTOR)?.getAttribute('content') ?? null;
}

/** JSON request headers, carrying the auth token when one is available. */
export function authHeaders(): Record<string, string> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' };
  const token = getAuthToken();
  if (token) headers[AUTHORIZATION_HEADER] = `Bearer ${token}`;
  return headers;
}

/** Extract the injected token from an index.html document, if it has one. */
export function parseAuthToken(html: string): string | null {
  const doc = new DOMParser().parseFromString(html, 'text/html');
  return doc.querySelector(AUTH_TOKEN_SELECTOR)?.getAttribute('content') ?? null;
}

function storeAuthToken(token: string): void {
  let meta = document.querySelector(AUTH_TOKEN_SELECTOR);
  if (!meta) {
    meta = document.createElement('meta');
    meta.setAttribute('name', AUTH_TOKEN_META_NAME);
    document.head.appendChild(meta);
  }
  meta.setAttribute('content', token);
}

async function fetchCurrentToken(): Promise<boolean> {
  try {
    const res = await fetch(INDEX_PATH, { cache: 'no-store' });
    if (!res.ok) return false;
    const token = parseAuthToken(await res.text());
    if (!token || token === getAuthToken()) return false;
    storeAuthToken(token);
    return true;
  } catch {
    return false;
  }
}

/**
 * Re-read the token from the running daemon. Resolves true only when the token
 * changed, so a caller can tell a stale token from a genuine rejection.
 * Concurrent callers share one request.
 */
export function refreshAuthToken(): Promise<boolean> {
  refreshInFlight ??= fetchCurrentToken().finally(() => {
    refreshInFlight = null;
  });
  return refreshInFlight;
}

function withCurrentToken(init: RequestInit | undefined): RequestInit {
  const headers = new Headers(init?.headers);
  const token = getAuthToken();
  if (token) headers.set(AUTHORIZATION_HEADER, `Bearer ${token}`);
  return { ...init, headers };
}

/**
 * `fetch` that recovers from a stale token: on a 401 it re-reads the token
 * from the daemon and, if it changed, repeats the request once.
 */
export async function fetchWithAuth(input: string, init?: RequestInit): Promise<Response> {
  const res = await fetch(input, init);
  if (res.status !== HTTP_UNAUTHORIZED) return res;
  if (!(await refreshAuthToken())) return res;
  return fetch(input, withCurrentToken(init));
}
