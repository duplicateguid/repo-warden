import { ReadableStream as NodeReadableStream } from 'node:stream/web';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from './api';
import { encodedRepoId, mockJsonResponse, repoId, setAuthToken, stubFetch } from './clientFixture';
import { isSSEHeartbeat, parseSSEFrame } from './security';
import type { FixStatusHandlers } from './types/security';

type HandlerMocks = Required<{
  [Key in keyof FixStatusHandlers]: NonNullable<FixStatusHandlers[Key]>;
}>;

const ReadableStreamCtor = (globalThis.ReadableStream ?? NodeReadableStream) as typeof globalThis.ReadableStream;

function streamFromChunks(chunks: string[]): ReadableStream<Uint8Array> {
  const encoder = new TextEncoder();
  let index = 0;

  return new ReadableStreamCtor<Uint8Array>({
    pull(controller) {
      if (index < chunks.length) {
        controller.enqueue(encoder.encode(chunks[index]));
        index += 1;
        return;
      }
      controller.close();
    },
  });
}

function createHandlers(): HandlerMocks {
  return {
    onStep: vi.fn(),
    onOutput: vi.fn(),
    onDone: vi.fn(),
    onError: vi.fn(),
    onHeartbeat: vi.fn(),
  };
}

function responseFromChunks(chunks: string[]): { ok: true; body: ReadableStream<Uint8Array> } {
  return { ok: true, body: streamFromChunks(chunks) };
}

function mockFetchWithResponse(response: unknown): ReturnType<typeof vi.fn> {
  const fetchMock = vi.fn().mockResolvedValue(response);
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

async function waitForDone(handlers: HandlerMocks): Promise<void> {
  await vi.waitFor(() => {
    expect(handlers.onDone).toHaveBeenCalled();
  });
}

beforeEach(() => {
  vi.restoreAllMocks();
  document.head.innerHTML = '';
  document.body.innerHTML = '';
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('api security methods with direct fetch', () => {
  it.each([
    { name: 'getSecurityResults', call: () => api.getSecurityResults(repoId), path: `/repos/${encodedRepoId}/security` },
    { name: 'getSecurityFixState', call: () => api.getSecurityFixState(repoId), path: `/repos/${encodedRepoId}/security/fix/state` },
  ])('returns parsed JSON for $name when the response is ok', async ({ call, path }) => {
    setAuthToken('security-token');
    stubFetch(mockJsonResponse({ status: 'complete' }));

    await expect(call()).resolves.toEqual({ status: 'complete' });

    const [url, init] = vi.mocked(fetch).mock.calls[0] as [string, RequestInit | undefined];
    expect(url).toBe(`/api${path}`);
    expect(init?.headers).toEqual({ 'Content-Type': 'application/json', Authorization: 'Bearer security-token' });
  });

  it.each([
    { name: 'getSecurityResults', call: () => api.getSecurityResults(repoId) },
    { name: 'getSecurityFixState', call: () => api.getSecurityFixState(repoId) },
  ])('returns null for $name when the response is not ok', async ({ call }) => {
    const response = mockJsonResponse({ status: 'ignored' }, { ok: false, status: 503, statusText: 'Unavailable' });
    stubFetch(response);

    await expect(call()).resolves.toBeNull();
    expect(response.json).not.toHaveBeenCalled();
  });
});

describe('SSE helpers', () => {
  it.each([
    [': keep-alive', true],
    ['   : padded heartbeat', true],
    ['event: step', false],
    ['', false],
  ])('classifies %j as heartbeat=%s', (block, expected) => {
    expect(isSSEHeartbeat(block)).toBe(expected);
  });

  it.each([
    ['event: step\ndata: {"step":1}', { event: 'step', data: '{"step":1}' }],
    ['id: 1\nretry: 1000', { event: '', data: '' }],
    ['event: first\nevent: done\ndata: old\ndata: new', { event: 'done', data: 'new' }],
    ['event:no-space\ndata: value:with:colons', { event: '', data: 'value:with:colons' }],
  ])('parses SSE frame %j', (block, expected) => {
    expect(parseSSEFrame(block)).toEqual(expected);
  });
});

describe('isSSEHeartbeat', () => {
  it.each([
    [': keep-alive', true],
    ['   : padded comment', true],
    [':', true],
    ['event: step', false],
    ['data: {}', false],
    ['', false],
  ])('classifies %j as heartbeat=%s', (block, expected) => {
    expect(isSSEHeartbeat(block)).toBe(expected);
  });
});

describe('parseSSEFrame', () => {
  it('extracts event and data fields from a well-formed block', () => {
    expect(parseSSEFrame('event: step\ndata: {"step":1}')).toEqual({
      event: 'step',
      data: '{"step":1}',
    });
  });

  it('returns empty strings when fields are absent', () => {
    expect(parseSSEFrame('id: 7\nretry: 1000')).toEqual({ event: '', data: '' });
  });

  it('keeps the last value when a field repeats', () => {
    expect(parseSSEFrame('data: first\ndata: second')).toEqual({ event: '', data: 'second' });
  });

  it('ignores lines that lack the exact field prefix', () => {
    expect(parseSSEFrame('event:no-space\ndata: ok')).toEqual({ event: '', data: 'ok' });
  });

  it('preserves embedded colons and JSON in the data payload', () => {
    expect(parseSSEFrame('event: done\ndata: {"prURL":"https://x/y","status":"ok"}')).toEqual({
      event: 'done',
      data: '{"prURL":"https://x/y","status":"ok"}',
    });
  });
});

describe('api.streamSecurityFixStatus', () => {
  it('dispatches step, output, heartbeat, and done frames from a readable stream', async () => {
    const handlers = createHandlers();
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      body: streamFromChunks([
        ': keep-alive\n\nevent: step\ndata: {"step":2,"status":"running","message":"fixing"}\n\nevent: out',
        'put\ndata: {"line":"patched"}\n\nevent: done\ndata: {"status":"ok","prURL":"https://example/pr"}\n\n',
      ]),
    });
    vi.stubGlobal('fetch', fetchMock);

    const abort = api.streamSecurityFixStatus(repoId, handlers);

    await vi.waitFor(() => {
      expect(handlers.onDone).toHaveBeenCalledWith({ status: 'ok', prURL: 'https://example/pr', error: undefined });
    });
    expect(fetchMock).toHaveBeenCalledWith(`/api/repos/${encodedRepoId}/security/fix/status`, {
      headers: {},
      signal: expect.any(AbortSignal),
    });
    expect(handlers.onHeartbeat).toHaveBeenCalledTimes(1);
    expect(handlers.onStep).toHaveBeenCalledWith({ step: 2, status: 'running', message: 'fixing' });
    expect(handlers.onOutput).toHaveBeenCalledWith('patched');
    expect(handlers.onError).not.toHaveBeenCalled();
    expect(() => abort()).not.toThrow();
  });

  it('sends stream authorization when the auth token meta tag exists', async () => {
    setAuthToken('stream-token');
    const handlers = createHandlers();
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
      ok: true,
      body: streamFromChunks(['event: done\ndata: {"status":"ok"}\n\n']),
    }));

    const abort = api.streamSecurityFixStatus(repoId, handlers);

    await vi.waitFor(() => {
      expect(handlers.onDone).toHaveBeenCalled();
    });
    const [, init] = vi.mocked(fetch).mock.calls[0] as [string, RequestInit | undefined];
    expect(init?.headers).toEqual({ Authorization: 'Bearer stream-token' });
    abort();
  });

  it.each([
    { name: 'malformed JSON', block: 'event: step\ndata: not-json\n\n' },
    { name: 'unknown event', block: 'event: mystery\ndata: {"ignored":true}\n\n' },
    { name: 'missing event and data', block: 'id: 1\nretry: 1000\n\n' },
  ])('ignores $name frames and keeps reading', async ({ block }) => {
    const handlers = createHandlers();
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
      ok: true,
      body: streamFromChunks([
        block,
        'event: done\ndata: {"status":"ok"}\n\n',
      ]),
    }));

    const abort = api.streamSecurityFixStatus(repoId, handlers);

    await vi.waitFor(() => {
      expect(handlers.onDone).toHaveBeenCalledWith({ status: 'ok', prURL: undefined, error: undefined });
    });
    expect(handlers.onStep).not.toHaveBeenCalled();
    expect(handlers.onOutput).not.toHaveBeenCalled();
    expect(handlers.onError).not.toHaveBeenCalled();
    abort();
  });

  it.each([
    { name: 'not ok', response: { ok: false, body: streamFromChunks([]) } },
    { name: 'missing body', response: { ok: true, body: null } },
  ])('calls onError when the response is $name', async ({ response }) => {
    const handlers = createHandlers();
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(response));

    const abort = api.streamSecurityFixStatus(repoId, handlers);

    await vi.waitFor(() => {
      expect(handlers.onError).toHaveBeenCalledTimes(1);
    });
    expect(handlers.onDone).not.toHaveBeenCalled();
    abort();
  });

  it('returns an abort function that aborts the in-flight request', async () => {
    const handlers = createHandlers();
    const neverResolves = new Promise(() => {});
    vi.stubGlobal('fetch', vi.fn().mockReturnValue(neverResolves));

    const abort = api.streamSecurityFixStatus(repoId, handlers);
    await vi.waitFor(() => {
      expect(fetch).toHaveBeenCalled();
    });
    const [, init] = vi.mocked(fetch).mock.calls[0] as [string, RequestInit | undefined];

    abort();

    expect(init?.signal).toBeInstanceOf(AbortSignal);
    expect(init?.signal?.aborted).toBe(true);
    expect(handlers.onError).not.toHaveBeenCalled();
  });

  it('calls onError when fetch rejects before being aborted', async () => {
    const handlers = createHandlers();
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('network down')));

    const abort = api.streamSecurityFixStatus(repoId, handlers);

    await vi.waitFor(() => {
      expect(handlers.onError).toHaveBeenCalledTimes(1);
    });
    abort();
  });
});

describe('api.streamSecurityFixStatus', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('dispatches split step, output, and done frames from a chunked stream', async () => {
    const handlers = createHandlers();
    const fetchMock = mockFetchWithResponse(responseFromChunks([
      'event: step\ndata: {"step":1,"status":"running","message":"go"}\n\nevent: out',
      'put\ndata: {"line":"hello"}\n\nevent: done\ndata: {"status":"ok","prURL":"https://x/y"}\n\n',
    ]));

    const abort = api.streamSecurityFixStatus('repo/one', handlers);

    expect(abort).toEqual(expect.any(Function));
    await waitForDone(handlers);
    expect(fetchMock).toHaveBeenCalledWith('/api/repos/repo%2Fone/security/fix/status', {
      headers: {},
      signal: expect.any(AbortSignal),
    });
    expect(handlers.onStep).toHaveBeenCalledWith({ step: 1, status: 'running', message: 'go' });
    expect(handlers.onOutput).toHaveBeenCalledWith('hello');
    expect(handlers.onDone).toHaveBeenCalledWith({ status: 'ok', prURL: 'https://x/y' });
    expect(handlers.onError).not.toHaveBeenCalled();
    expect(() => abort()).not.toThrow();
  });

  it('routes heartbeat blocks and continues to the done frame', async () => {
    const handlers = createHandlers();
    mockFetchWithResponse(responseFromChunks([
      ': keep-alive\n\n',
      'event: done\ndata: {"status":"ok"}\n\n',
    ]));

    const abort = api.streamSecurityFixStatus('repo-heartbeat', handlers);

    await waitForDone(handlers);
    expect(handlers.onHeartbeat).toHaveBeenCalledTimes(1);
    expect(handlers.onDone).toHaveBeenCalledWith({ status: 'ok', prURL: undefined, error: undefined });
    abort();
  });

  it.each([
    {
      name: 'malformed JSON data',
      block: 'event: step\ndata: not-json\n\n',
      absentHandler: 'onStep' as const,
    },
    {
      name: 'missing event and data fields',
      block: 'id: 7\nretry: 1000\n\n',
      absentHandler: 'onHeartbeat' as const,
    },
    {
      name: 'unknown events',
      block: 'event: mystery\ndata: {}\n\n',
      absentHandler: 'onOutput' as const,
    },
  ])('ignores $name and keeps reading until done', async ({ block, absentHandler }) => {
    const handlers = createHandlers();
    mockFetchWithResponse(responseFromChunks([
      block,
      'event: done\ndata: {"status":"ok"}\n\n',
    ]));

    const abort = api.streamSecurityFixStatus('repo-ignored', handlers);

    await waitForDone(handlers);
    expect(handlers[absentHandler]).not.toHaveBeenCalled();
    expect(handlers.onDone).toHaveBeenCalledWith({ status: 'ok', prURL: undefined, error: undefined });
    expect(handlers.onError).not.toHaveBeenCalled();
    abort();
  });

  it.each([
    {
      name: 'response is not ok',
      response: { ok: false, body: null },
    },
    {
      name: 'response body is missing',
      response: { ok: true, body: null },
    },
  ])('calls onError when $name', async ({ response }) => {
    const handlers = createHandlers();
    mockFetchWithResponse(response);

    const abort = api.streamSecurityFixStatus('repo-error', handlers);

    await vi.waitFor(() => {
      expect(handlers.onError).toHaveBeenCalledTimes(1);
    });
    expect(handlers.onDone).not.toHaveBeenCalled();
    abort();
  });

  it('calls onError when fetch rejects before the request is aborted', async () => {
    const handlers = createHandlers();
    const fetchMock = vi.fn().mockRejectedValue(new Error('network down'));
    vi.stubGlobal('fetch', fetchMock);

    const abort = api.streamSecurityFixStatus('repo-network-error', handlers);

    await vi.waitFor(() => {
      expect(handlers.onError).toHaveBeenCalledTimes(1);
    });
    abort();
  });

  it('does not call onError when fetch rejects after the request is aborted', async () => {
    const handlers = createHandlers();
    let rejectFetch: (reason?: unknown) => void = () => {};
    const fetchPromise = new Promise((_resolve, reject) => {
      rejectFetch = reject;
    });
    const fetchMock = vi.fn().mockReturnValue(fetchPromise);
    vi.stubGlobal('fetch', fetchMock);

    const abort = api.streamSecurityFixStatus('repo-aborted', handlers);
    abort();
    rejectFetch(new DOMException('aborted', 'AbortError'));

    await vi.waitFor(() => {
      expect(fetchMock).toHaveBeenCalled();
    });
    await Promise.resolve();
    await Promise.resolve();
    expect(handlers.onError).not.toHaveBeenCalled();
  });

  it.each([
    { name: 'nothing', chunks: [] },
    { name: 'progress but no done frame', chunks: ['event: output\ndata: {"line":"hello"}\n\n'] },
  ])('calls onError when the stream ends after $name', async ({ chunks }) => {
    const handlers = createHandlers();
    mockFetchWithResponse(responseFromChunks(chunks));

    api.streamSecurityFixStatus('repo-cut-off', handlers);

    await vi.waitFor(() => {
      expect(handlers.onError).toHaveBeenCalledTimes(1);
    });
    expect(handlers.onDone).not.toHaveBeenCalled();
  });

  it('does not call onError when the stream ends after an abort', async () => {
    const handlers = createHandlers();
    mockFetchWithResponse(responseFromChunks([': keep-alive\n\n']));

    const abort = api.streamSecurityFixStatus('repo-aborted-end', handlers);
    abort();

    await vi.waitFor(() => {
      expect(handlers.onHeartbeat).toHaveBeenCalled();
    });
    await new Promise((resolve) => { setTimeout(resolve, 0); });
    expect(handlers.onError).not.toHaveBeenCalled();
  });
});
