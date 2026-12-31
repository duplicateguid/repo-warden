import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Job } from '../api/client';
import { commandStreamEventFromSse, followCommand, resumedCommandLine, streamCommand } from './command-stream';

const JOB: Job = {
  id: 'job-1', kind: 'command', label: 'gol build', state: 'done', steps: [], exitCode: 0,
  createdAt: '2026-12-31T10:00:00Z', startedAt: '2026-12-31T10:00:00Z', finishedAt: '2026-12-31T10:00:02.500Z',
};

const frame = (event: string, data: unknown) => `event: ${event}\ndata: ${JSON.stringify(data)}\n\n`;
const NAMED = frame('job', JOB);
const DONE = frame('done', JOB);
const line = (text: string, offset: number) => frame('output', { line: text, offset });

/** A stream of these chunks, which then ends or breaks. */
function stream(chunks: string[], broken = false): Response {
  const left = chunks.map(chunk => ({ done: false, value: new TextEncoder().encode(chunk) }));
  const read = () => {
    const next = left.shift();
    if (next) return Promise.resolve(next);
    return broken ? Promise.reject(new Error('connection lost')) : Promise.resolve({ done: true, value: undefined });
  };
  return { ok: true, status: 200, body: { getReader: () => ({ read }) } } as unknown as Response;
}

const refusal = (status: number, error: string) => (
  { ok: false, status, statusText: '', json: () => Promise.resolve({ error }) } as unknown as Response
);

const fetchMock = vi.fn();
const urls = () => fetchMock.mock.calls.map(([url]) => url as string);

beforeEach(() => {
  vi.useFakeTimers();
  fetchMock.mockReset();
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('a command that runs as a job', () => {
  it.each([['ends', false], ['breaks', true]])('is picked up from the last offset when its stream %s', async (_name, broken) => {
    fetchMock
      .mockResolvedValueOnce(stream([NAMED, line('one', 4)], broken))
      .mockRejectedValueOnce(new Error('daemon is down'))
      .mockResolvedValueOnce(refusal(500, 'not yet'))
      .mockResolvedValueOnce(stream([line('two', 8)]))
      .mockResolvedValueOnce(stream([DONE]));
    const onDone = vi.fn();

    const running = streamCommand({ command: 'gol build', repo: '/repo', onDone });
    await vi.runAllTimersAsync();

    expect(await running).toEqual({
      entryId: 'job-1', exitCode: 0, duration: '2.5s',
      output: [{ text: 'one', stream: 'stdout' }, { text: 'two', stream: 'stdout' }],
    });
    expect(urls()).toEqual([
      '/api/command/run',
      ...Array(3).fill('/api/jobs/job-1/output?from=4'),
      '/api/jobs/job-1/output?from=8',
    ]);
    expect(onDone).toHaveBeenCalledExactlyOnceWith(0, '2.5s');
  });

  it('says once that it was started as a job', async () => {
    fetchMock.mockResolvedValueOnce(stream([NAMED, DONE]));
    const onJob = vi.fn();
    await streamCommand({ command: 'x', repo: 'r', onJob });
    expect(onJob).toHaveBeenCalledTimes(1);
  });

  it('is followed past a 401 of a daemon that restarted', async () => {
    fetchMock
      .mockResolvedValueOnce(refusal(401, 'unauthorized'))
      // The look for a newer token, which finds none yet.
      .mockResolvedValueOnce({ ok: false } as Response)
      .mockResolvedValueOnce(stream([line('one', 4), DONE]));
    const followed = followCommand({ job: JOB });
    await vi.runAllTimersAsync();
    expect((await followed).output).toEqual([{ text: 'one', stream: 'stdout' }]);
    expect(urls()).toEqual(['/api/jobs/job-1/output?from=0', '/', '/api/jobs/job-1/output?from=0']);
  });

  it('is not picked up once it has ended', async () => {
    fetchMock.mockResolvedValueOnce(stream([NAMED, frame('done', { entryId: 'job-1', exitCode: 0, duration: '1s' })]));
    expect((await streamCommand({ command: 'x', repo: 'r' })).entryId).toBe('job-1');
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('keeps an event that arrives in two pieces', async () => {
    fetchMock.mockResolvedValueOnce(stream(['event: output\n', 'data: {"line":"one","offset":4}\n\n', DONE]));
    const result = await followCommand({ job: JOB });
    expect(result.output).toEqual([{ text: 'one', stream: 'stdout' }]);
  });

  it('is given up when the server refuses it', async () => {
    fetchMock.mockResolvedValueOnce(refusal(404, 'job not found'));
    const onSettled = vi.fn();
    await expect(followCommand({ job: JOB, onSettled })).rejects.toThrow('job not found');
    expect(onSettled).toHaveBeenCalledTimes(1);
  });

  it('is given up when the server does not come back', async () => {
    fetchMock.mockRejectedValue(new Error('daemon is down'));
    const lost = expect(followCommand({ job: JOB })).rejects.toThrow('may still be running');
    await vi.runAllTimersAsync();
    await lost;
    expect(fetchMock).toHaveBeenCalledTimes(15);
  });

  it('is no longer followed once its pane is gone', async () => {
    const gone = new AbortController();
    fetchMock.mockResolvedValueOnce(stream([line('one', 4)])).mockRejectedValueOnce(new Error('aborted'));
    const followed = expect(followCommand({ job: JOB, signal: gone.signal })).rejects.toThrow('aborted');
    await vi.advanceTimersByTimeAsync(10);
    gone.abort();
    await followed;
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });
});

describe('the events of a job', () => {
  it.each([
    ['names the job', 'job', JOB, { type: 'job', jobId: 'job-1' }],
    ['has the offset', 'output', { line: 'a', stream: 'stdout', offset: 2 }, { type: 'output', line: 'a', stream: 'stdout', offset: 2 }],
    ['ends', 'done', JOB, { type: 'done', entryId: 'job-1', exitCode: 0, duration: '2.5s' }],
    [
      'ends without having run', 'done', { ...JOB, state: 'cancelled', startedAt: undefined, exitCode: undefined },
      { type: 'done', entryId: undefined, exitCode: -1, duration: '0.0s' },
    ],
  ])('%s', (_name, type, data, expected) => {
    expect(commandStreamEventFromSse(type, data)).toEqual(expected);
  });

  it('shows the command and when it started', () => {
    expect(resumedCommandLine(JOB)).toEqual({
      text: '$ gol build', stream: 'command', timestamp: expect.stringMatching(/^\d{2}:\d{2}:\d{2}$/),
    });
    expect(resumedCommandLine({ ...JOB, startedAt: undefined }).timestamp).toBeDefined();
  });
});
