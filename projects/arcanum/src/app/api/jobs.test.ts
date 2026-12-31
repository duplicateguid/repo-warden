import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, ApiError } from './client';
import { encodedRepoId, expectLastFetch, mockJsonResponse, repoId, stubFetch } from './clientFixture';
import { jobsApi, streamJobOutput, type JobOutputHandlers } from './jobs';

const handlers = (): JobOutputHandlers => ({ onLines: vi.fn(), onDone: vi.fn(), onError: vi.fn(), onCut: vi.fn(), onHeartbeat: vi.fn() });

function sse(...chunks: string[]): Response {
  const encoder = new TextEncoder();
  return new Response(
    new ReadableStream({
      start(controller) {
        for (const chunk of chunks) controller.enqueue(encoder.encode(chunk));
        controller.close();
      },
    }),
  );
}

const output = (line: string, offset: number) => `event: output\ndata: ${JSON.stringify({ line, offset })}\n\n`;
const settled = () => new Promise((resolve) => setTimeout(resolve, 0));

describe('jobsApi', () => {
  afterEach(() => vi.unstubAllGlobals());

  it.each([
    { run: () => jobsApi.listJobs(), path: '/jobs', method: undefined },
    { run: () => jobsApi.getJobRuntime(), path: '/jobs/runtime', method: undefined },
    { run: () => jobsApi.cancelJob('a/b'), path: '/jobs/a%2Fb/cancel', method: 'POST' },
    { run: () => jobsApi.deleteJob('a'), path: '/jobs/a', method: 'DELETE' },
  ])('asks $path', async ({ run, path, method }) => {
    stubFetch(mockJsonResponse({}));
    await run();
    expectLastFetch(path, { method });
  });
});

describe('streamJobOutput', () => {
  afterEach(() => vi.unstubAllGlobals());

  const follow = async (response: () => Response | Promise<Response>, from = 0) => {
    const fetchMock = vi.fn(async () => response());
    vi.stubGlobal('fetch', fetchMock);
    const got = handlers();
    streamJobOutput('j1', from, got);
    await settled();
    await settled();
    return { got, fetchMock };
  };

  it('passes on lines, heartbeats and the end, from the offset asked for', async () => {
    const whole = `${output('one', 4)}: heartbeat\n\n${output('two', 8)}`;
    const { got, fetchMock } = await follow(() => sse(whole.slice(0, 10), whole.slice(10), 'event: done\ndata: {"id":"j1"}\n\n'), 7);
    expect((fetchMock.mock.calls[0] as unknown[])[0]).toBe('/api/jobs/j1/output?from=7');
    expect(vi.mocked(got.onLines).mock.calls.flatMap(([lines]) => lines)).toEqual([
      { line: 'one', offset: 4 },
      { line: 'two', offset: 8 },
    ]);
    expect(got.onHeartbeat).toHaveBeenCalled();
    expect(got.onDone).toHaveBeenCalledWith({ id: 'j1' });
    expect(got.onCut).not.toHaveBeenCalled();
  });

  it('gives the lines before the end of the same piece first', async () => {
    const order: string[] = [];
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(sse(`${output('a', 2)}event: done\ndata: {}\n\n`)));
    streamJobOutput('j1', 0, { ...handlers(), onLines: () => order.push('lines'), onDone: () => order.push('done') });
    await settled();
    await settled();
    expect(order).toEqual(['lines', 'done']);
  });

  it('reports the error the stream ends with, and passes over what it cannot read', async () => {
    const { got } = await follow(() => sse('event: output\ndata: {\n\n', 'event: other\ndata: {}\n\n', 'event: error\ndata: {"message":"gone"}\n\n'));
    expect(got.onError).toHaveBeenCalledWith('gone');
    expect(got.onLines).not.toHaveBeenCalled();
    expect(got.onCut).not.toHaveBeenCalled();
  });

  it.each([
    { name: 'ends without a last event', response: () => sse(output('a', 2)) },
    { name: 'has no body', response: () => new Response(null) },
    { name: 'fails to open', response: () => Promise.reject(new Error('offline')) },
  ])('is cut off when it $name', async ({ response }) => {
    const { got } = await follow(response);
    expect(got.onCut).toHaveBeenCalledOnce();
    expect(got.onError).not.toHaveBeenCalled();
  });

  it.each([
    { body: JSON.stringify({ error: 'job not found' }), want: 'job not found' },
    { body: 'nonsense', want: 'Not Found' },
  ])('reports a refusal as $want', async ({ body, want }) => {
    const { got } = await follow(() => new Response(body, { status: 404, statusText: 'Not Found' }));
    expect(got.onError).toHaveBeenCalledWith(want);
  });

  it('says nothing once it is closed', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn((_url: string, init: RequestInit) =>
        new Promise((_, reject) => init.signal!.addEventListener('abort', () => reject(new Error('aborted')))),
      ),
    );
    const got = handlers();
    const close = streamJobOutput('j1', 0, got);
    await settled();
    close();
    await settled();
    expect(got.onCut).not.toHaveBeenCalled();
  });

  it('takes a refused token for a cut, since a restarted daemon has a new one', async () => {
    stubFetch(mockJsonResponse({}, { ok: false, status: 401, statusText: 'Unauthorized' }));
    const got = handlers();
    streamJobOutput('j1', 0, got);
    await settled();
    expect(got.onCut).toHaveBeenCalledOnce();
    expect(got.onError).not.toHaveBeenCalled();
  });
});

describe('the jobs of the api', () => {
  afterEach(() => vi.unstubAllGlobals());

  it.each([
    ['of a repository', repoId, `/jobs?repo=${encodedRepoId}`],
    ['of all', undefined, '/jobs'],
  ])('lists the jobs %s', async (_name, id, path) => {
    stubFetch(mockJsonResponse({ jobs: [] }));
    expect(await api.listJobs(id)).toEqual({ jobs: [] });
    expectLastFetch(path);
  });

  it('opens the output of a job from an offset', async () => {
    const response = mockJsonResponse();
    stubFetch(response);
    expect(await api.openJobOutput('a/b', 7)).toBe(response);
    expectLastFetch('/jobs/a%2Fb/output?from=7');
  });

  it.each([
    ['its reason', { error: 'job not found' }, 'job not found'],
    ['the status text without one', {}, 'Not Found'],
  ])('fails with %s', async (_name, body, message) => {
    stubFetch(mockJsonResponse(body, { ok: false, status: 404, statusText: 'Not Found' }));
    const failed = api.openJobOutput('x', 0);
    await expect(failed).rejects.toBeInstanceOf(ApiError);
    await expect(failed).rejects.toMatchObject({ status: 404, message });
  });
});
