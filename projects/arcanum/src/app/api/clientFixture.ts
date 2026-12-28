import { expect, vi } from 'vitest';

type FetchMock = ReturnType<typeof vi.fn>;

export const jsonPayload = { ok: true, value: 'payload' };
export const repoId = 'repo/one';
export const encodedRepoId = 'repo%2Fone';

export function mockJsonResponse(body: unknown = jsonPayload, init: { ok?: boolean; status?: number; statusText?: string } = {}) {
  return {
    ok: init.ok ?? true,
    status: init.status ?? 200,
    statusText: init.statusText ?? 'OK',
    json: vi.fn().mockResolvedValue(body),
  };
}

export function stubFetch(response = mockJsonResponse()): FetchMock {
  const fetchMock = vi.fn().mockResolvedValue(response);
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

export function expectLastFetch(expectedPath: string, expected: { method?: string; body?: unknown; token?: string } = {}): void {
  const fetchMock = vi.mocked(fetch);
  expect(fetchMock).toHaveBeenCalledTimes(1);
  const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit | undefined];
  expect(url).toBe(`/api${expectedPath}`);
  expect(init?.method).toBe(expected.method);
  const headers = expected.token
    ? { 'Content-Type': 'application/json', Authorization: `Bearer ${expected.token}` }
    : { 'Content-Type': 'application/json' };
  expect(init?.headers).toEqual(headers);
  expect(init?.body).toBe(expected.body === undefined ? undefined : JSON.stringify(expected.body));
}

export function setAuthToken(token: string): void {
  const meta = document.createElement('meta');
  meta.setAttribute('name', 'arc-auth-token');
  meta.setAttribute('content', token);
  document.head.appendChild(meta);
}
