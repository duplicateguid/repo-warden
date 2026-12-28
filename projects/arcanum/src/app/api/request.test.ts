import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { expectLastFetch, mockJsonResponse, setAuthToken, stubFetch } from './clientFixture';
import { ApiError, request } from './request';

beforeEach(() => {
  vi.restoreAllMocks();
  document.head.innerHTML = '';
  document.body.innerHTML = '';
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('ApiError', () => {
  it('exposes status, message, and name', () => {
    const error = new ApiError(418, 'short and stout');

    expect(error).toBeInstanceOf(Error);
    expect(error.name).toBe('ApiError');
    expect(error.status).toBe(418);
    expect(error.message).toBe('short and stout');
  });
});

describe('request', () => {
  it('does not parse the body of a 204', async () => {
    const response = mockJsonResponse(undefined, { status: 204 });
    stubFetch(response);

    await expect(request('/done', { method: 'POST' })).resolves.toBeUndefined();
    expect(response.json).not.toHaveBeenCalled();
  });

  it('returns parsed JSON and sends content type without a token', async () => {
    stubFetch(mockJsonResponse({ answer: 42 }));

    await expect(request<{ answer: number }>('/answer')).resolves.toEqual({ answer: 42 });
    expectLastFetch('/answer');
  });

  it('adds the authorization header when the auth token meta tag exists', async () => {
    setAuthToken('secret-token');
    stubFetch(mockJsonResponse({ answer: 42 }));

    await expect(request('/answer', { method: 'POST', body: JSON.stringify({ ok: true }) })).resolves.toEqual({ answer: 42 });
    expectLastFetch('/answer', { method: 'POST', body: { ok: true }, token: 'secret-token' });
  });

  it('throws ApiError with the server error message when the response is not ok', async () => {
    stubFetch(mockJsonResponse({ error: 'bad request' }, { ok: false, status: 400, statusText: 'Bad Request' }));

    await expect(request('/fails')).rejects.toMatchObject({ name: 'ApiError', status: 400, message: 'bad request' });
  });

  it('falls back to statusText when the error body has no error field', async () => {
    stubFetch(mockJsonResponse({}, { ok: false, status: 404, statusText: 'Not Found' }));

    await expect(request('/missing')).rejects.toMatchObject({ status: 404, message: 'Not Found' });
  });

  it('falls back to statusText when parsing the error body fails', async () => {
    const response = mockJsonResponse({}, { ok: false, status: 500, statusText: 'Server Error' });
    response.json.mockRejectedValue(new Error('invalid json'));
    stubFetch(response);

    await expect(request('/broken')).rejects.toMatchObject({ status: 500, message: 'Server Error' });
  });

  it.each([
    {
      name: 'carries a machine code when the server sends one',
      body: { error: 'operation refused', code: 'operation_refused' },
      wantCode: 'operation_refused',
    },
    { name: 'leaves the code undefined when the server sends none', body: { error: 'plain failure' }, wantCode: undefined },
  ])('$name', async ({ body, wantCode }) => {
    stubFetch(mockJsonResponse(body, { ok: false, status: 400, statusText: 'Bad Request' }));

    await expect(request('/refused')).rejects.toMatchObject({ name: 'ApiError', code: wantCode });
  });
});
