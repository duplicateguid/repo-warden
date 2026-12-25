import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  authHeaders,
  fetchWithAuth,
  getAuthToken,
  parseAuthToken,
  refreshAuthToken,
} from './authToken';

const META_SELECTOR = 'meta[name="arc-auth-token"]';
const STALE_TOKEN = 'stale-token';
const FRESH_TOKEN = 'fresh-token';
const API_URL = '/api/repos';

function indexHtml(token?: string): string {
  const meta = token ? `<meta name="arc-auth-token" content="${token}">` : '';
  return `<!DOCTYPE html><html><head>${meta}</head><body></body></html>`;
}

function setToken(token: string): void {
  const meta = document.createElement('meta');
  meta.setAttribute('name', 'arc-auth-token');
  meta.setAttribute('content', token);
  document.head.appendChild(meta);
}

function response(status: number, body = ''): Response {
  return { ok: status >= 200 && status < 300, status, text: () => Promise.resolve(body) } as Response;
}

/** Stubs fetch: `/` serves the index document, anything else the API replies in order. */
function stubFetch(index: Response | Error, apiReplies: Response[] = []) {
  const replies = [...apiReplies];
  const fetchMock = vi.fn((input: string, _init?: RequestInit) => {
    if (input !== '/') return Promise.resolve(replies.shift() ?? response(200));
    return index instanceof Error ? Promise.reject(index) : Promise.resolve(index);
  });
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

function authorizationOf(call: [string, RequestInit?]): string | null {
  return new Headers(call[1]?.headers).get('Authorization');
}

describe('authToken', () => {
  beforeEach(() => {
    document.head.querySelectorAll(META_SELECTOR).forEach((el) => el.remove());
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('reads the injected token and builds bearer headers from it', () => {
    expect(getAuthToken()).toBeNull();
    expect(authHeaders()).toEqual({ 'Content-Type': 'application/json' });

    setToken(STALE_TOKEN);
    expect(getAuthToken()).toBe(STALE_TOKEN);
    expect(authHeaders().Authorization).toBe(`Bearer ${STALE_TOKEN}`);
  });

  it.each([
    { name: 'a document with a token', html: indexHtml(FRESH_TOKEN), want: FRESH_TOKEN },
    { name: 'a document without a token', html: indexHtml(), want: null },
    { name: 'an empty document', html: '', want: null },
  ])('parses $name', ({ html, want }) => {
    expect(parseAuthToken(html)).toBe(want);
  });

  it.each([
    { name: 'replaces a stale token', current: STALE_TOKEN, index: response(200, indexHtml(FRESH_TOKEN)), changed: true, after: FRESH_TOKEN },
    { name: 'adds a token when none was injected', current: null, index: response(200, indexHtml(FRESH_TOKEN)), changed: true, after: FRESH_TOKEN },
    { name: 'reports no change for the same token', current: FRESH_TOKEN, index: response(200, indexHtml(FRESH_TOKEN)), changed: false, after: FRESH_TOKEN },
    { name: 'keeps the token when the daemon serves none', current: STALE_TOKEN, index: response(200, indexHtml()), changed: false, after: STALE_TOKEN },
    { name: 'keeps the token when the index request fails', current: STALE_TOKEN, index: response(503), changed: false, after: STALE_TOKEN },
    { name: 'keeps the token when the daemon is unreachable', current: STALE_TOKEN, index: new Error('offline'), changed: false, after: STALE_TOKEN },
  ])('refresh $name', async ({ current, index, changed, after }) => {
    if (current) setToken(current);
    stubFetch(index);
    await expect(refreshAuthToken()).resolves.toBe(changed);
    expect(getAuthToken()).toBe(after);
  });

  it('shares one index request between concurrent refreshes', async () => {
    setToken(STALE_TOKEN);
    const fetchMock = stubFetch(response(200, indexHtml(FRESH_TOKEN)));
    const results = await Promise.all([refreshAuthToken(), refreshAuthToken()]);
    expect(results).toEqual([true, true]);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('passes a successful response straight through', async () => {
    const fetchMock = stubFetch(response(200), [response(200)]);
    const res = await fetchWithAuth(API_URL, { headers: authHeaders() });
    expect(res.status).toBe(200);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('retries once with the fresh token after a 401 from a stale one', async () => {
    setToken(STALE_TOKEN);
    const fetchMock = stubFetch(response(200, indexHtml(FRESH_TOKEN)), [response(401), response(200)]);

    const res = await fetchWithAuth(API_URL, { method: 'POST', headers: authHeaders(), body: '{}' });

    expect(res.status).toBe(200);
    const apiCalls = fetchMock.mock.calls.filter(([input]) => input === API_URL);
    expect(apiCalls).toHaveLength(2);
    expect(authorizationOf(apiCalls[0])).toBe(`Bearer ${STALE_TOKEN}`);
    expect(authorizationOf(apiCalls[1])).toBe(`Bearer ${FRESH_TOKEN}`);
    expect(apiCalls[1][1]?.method).toBe('POST');
    expect(apiCalls[1][1]?.body).toBe('{}');
  });

  it('returns the 401 when the token is already current', async () => {
    setToken(FRESH_TOKEN);
    const fetchMock = stubFetch(response(200, indexHtml(FRESH_TOKEN)), [response(401)]);
    const res = await fetchWithAuth(API_URL);
    expect(res.status).toBe(401);
    expect(fetchMock.mock.calls.filter(([input]) => input === API_URL)).toHaveLength(1);
  });
});
