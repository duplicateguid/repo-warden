import { afterEach, describe, expect, it, vi } from 'vitest';
import { ReadableStream as NodeReadableStream } from 'node:stream/web';
import { api, type FixStatusHandlers } from './client';

type HandlerMocks = Required<{
  [Key in keyof FixStatusHandlers]: NonNullable<FixStatusHandlers[Key]>;
}>;

const ReadableStreamCtor = (globalThis.ReadableStream ?? NodeReadableStream) as typeof globalThis.ReadableStream;

function streamFromChunks(chunks: string[]): ReadableStream<Uint8Array> {
  const enc = new TextEncoder();
  let i = 0;

  return new ReadableStreamCtor<Uint8Array>({
    pull(controller) {
      if (i < chunks.length) {
        controller.enqueue(enc.encode(chunks[i]));
        i += 1;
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
});
