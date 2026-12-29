import { beforeEach, describe, expect, it, vi } from 'vitest';

const encoded = (text: string) => new TextEncoder().encode(text);

function streamFromChunks(chunks: string[]) {
  return new ReadableStream<Uint8Array>({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(encoded(chunk));
      controller.close();
    },
  });
}

function response({ ok = true, body, json }: { ok?: boolean; body?: ReadableStream<Uint8Array> | null; json?: () => Promise<unknown> }) {
  return {
    ok,
    body,
    json: json ?? vi.fn().mockResolvedValue({}),
  } as unknown as Response;
}

async function loadModule() {
  vi.resetModules();
  return import('./command-stream');
}

function setDocumentHidden(hidden: boolean) {
  Object.defineProperty(document, 'hidden', { configurable: true, value: hidden });
}

function installNotification(permission: NotificationPermission) {
  const instances: Array<{ title: string; options?: NotificationOptions; close: ReturnType<typeof vi.fn>; onclick: (() => void) | null }> = [];
  class FakeNotification {
    static permission = permission;
    static requestPermission = vi.fn();
    title: string;
    options?: NotificationOptions;
    close = vi.fn();
    onclick: (() => void) | null = null;

    constructor(title: string, options?: NotificationOptions) {
      this.title = title;
      this.options = options;
      instances.push(this);
    }
  }
  Object.defineProperty(globalThis, 'Notification', {
    configurable: true,
    writable: true,
    value: FakeNotification as unknown as typeof Notification,
  });
  return { FakeNotification, instances };
}

describe('streamCommand', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    document.head.innerHTML = '';
    setDocumentHidden(false);
    Object.defineProperty(globalThis, 'fetch', { configurable: true, writable: true, value: vi.fn() });
    Object.defineProperty(globalThis, 'Notification', { configurable: true, writable: true, value: undefined });
  });

  it('posts command details with auth and streams chunked output through callbacks', async () => {
    const meta = document.createElement('meta');
    meta.name = 'arc-auth-token';
    meta.content = 'secret-token';
    document.head.append(meta);
    const { streamCommand } = await loadModule();
    const onOutput = vi.fn();
    const onDone = vi.fn();
    const onError = vi.fn();
    vi.mocked(fetch).mockResolvedValue(response({
      body: streamFromChunks([
        'event: output\ndata: {"line":"hello","stream":"stdout"}\n',
        'event: output\ndata: {"line":"warn","stream":"stderr"}\n',
        'event: done\ndata: {"entryId":"entry-9","exitCode":0,"duration":"1s"}\n',
      ]),
    }));

    const result = await streamCommand({ command: 'echo hello', repo: 'repo-a', tab: 'build', source: 'test', onOutput, onDone, onError });

    expect(fetch).toHaveBeenCalledWith('/api/command/run', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Authorization: 'Bearer secret-token' },
      body: JSON.stringify({ command: 'echo hello', repo: 'repo-a', tab: 'build', source: 'test' }),
    });
    expect(result).toEqual({
      entryId: 'entry-9',
      exitCode: 0,
      duration: '1s',
      output: [{ text: 'hello', stream: 'stdout' }, { text: 'warn', stream: 'stderr' }],
    });
    expect(onOutput).toHaveBeenCalledTimes(2);
    expect(onDone).toHaveBeenCalledWith(0, '1s');
    expect(onError).not.toHaveBeenCalled();
  });

  it('requests notification permission once when permission is default', async () => {
    const { FakeNotification } = installNotification('default');
    const { streamCommand } = await loadModule();
    vi.mocked(fetch)
      .mockResolvedValueOnce(response({ body: streamFromChunks([]) }))
      .mockResolvedValueOnce(response({ body: streamFromChunks([]) }));

    await streamCommand({ command: 'one', repo: 'repo-a' });
    await streamCommand({ command: 'two', repo: 'repo-a' });

    expect(FakeNotification.requestPermission).toHaveBeenCalledTimes(1);
  });

  it('sends a browser notification for completed commands when the document is hidden', async () => {
    const { instances } = installNotification('granted');
    const focus = vi.spyOn(globalThis, 'focus').mockImplementation(() => undefined);
    setDocumentHidden(true);
    const { streamCommand } = await loadModule();
    vi.mocked(fetch).mockResolvedValue(response({
      body: streamFromChunks(['event: done\ndata: {"exitCode":7,"duration":"9s"}\n']),
    }));

    await streamCommand({ command: 'task dev', repo: 'repo-a' });
    instances[0].onclick?.();

    expect(instances).toHaveLength(1);
    expect(instances[0].title).toBe('✗ task dev');
    expect(instances[0].options).toMatchObject({ body: 'Finished in 9s', tag: 'arc-cmd-done' });
    expect(focus).toHaveBeenCalledTimes(1);
    expect(instances[0].close).toHaveBeenCalledTimes(1);
  });

  it.each([
    ['server error body', () => Promise.resolve({ error: 'bad command' }), 'bad command'],
    ['unreadable error body', () => Promise.reject(new Error('no json')), 'Request failed'],
  ] as const)('throws the %s response message', async (_name, json, message) => {
    const { streamCommand } = await loadModule();
    vi.mocked(fetch).mockResolvedValue(response({ ok: false, body: null, json }));

    await expect(streamCommand({ command: 'nope', repo: 'repo-a' })).rejects.toThrow(message);
  });

  it('throws when the response has no readable body', async () => {
    const { streamCommand } = await loadModule();
    vi.mocked(fetch).mockResolvedValue(response({ body: null }));

    await expect(streamCommand({ command: 'no-body', repo: 'repo-a' })).rejects.toThrow('No response body');
  });

  it('reports error events and ignores malformed JSON frames', async () => {
    const { streamCommand } = await loadModule();
    const onError = vi.fn();
    vi.mocked(fetch).mockResolvedValue(response({
      body: streamFromChunks([
        'event: error\ndata: {"message":"boom"}\n',
        'event: output\ndata: not-json\n',
      ]),
    }));

    const result = await streamCommand({ command: 'bad', repo: 'repo-a', onError });

    expect(onError).toHaveBeenCalledWith('boom');
    expect(result).toEqual({ exitCode: 0, duration: '0s', output: [] });
  });
});

describe('stream helper utilities', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it('builds output callbacks that append live, done, and error lines', async () => {
    const { buildStreamCallbacks } = await loadModule();
    const output: Array<{ text: string; stream: string }> = [];
    const setOutput = vi.fn((fn: (prev: typeof output) => typeof output) => {
      output.splice(0, output.length, ...fn(output));
    });

    const callbacks = buildStreamCallbacks(setOutput);
    callbacks.onOutput('line one', 'stdout');
    callbacks.onDone(2, '3s');
    callbacks.onError('kaput');

    expect(output).toEqual([
      { text: 'line one', stream: 'stdout' },
      { text: '✗ Exit 2 (3s)', stream: 'error' },
      { text: 'Error: kaput', stream: 'stderr' },
    ]);
    // The line and the exit line go in together.
    expect(setOutput).toHaveBeenCalledTimes(2);
  });

  it('appends the lines of one frame together, and nothing for an empty end', async () => {
    const { buildStreamCallbacks } = await loadModule();
    const frames: (() => void)[] = [];
    vi.stubGlobal('requestAnimationFrame', (run: () => void) => frames.push(run));
    let output: Array<{ text: string; stream: string }> = [];
    const setOutput = vi.fn((fn: (prev: typeof output) => typeof output) => { output = fn(output); });

    const callbacks = buildStreamCallbacks(setOutput);
    callbacks.onOutput('one', 'stdout');
    callbacks.onOutput('two', 'stderr');
    expect(setOutput).not.toHaveBeenCalled();
    expect(frames).toHaveLength(1);

    frames[0]();
    callbacks.onSettled();

    expect(setOutput).toHaveBeenCalledTimes(1);
    expect(output).toEqual([{ text: 'one', stream: 'stdout' }, { text: 'two', stream: 'stderr' }]);
    vi.unstubAllGlobals();
  });

  it('shows the lines of a broken stream before the caller reports the error', async () => {
    const { buildStreamCallbacks, streamCommand } = await loadModule();
    let output: string[] = [];
    const callbacks = buildStreamCallbacks((fn) => {
      output = fn(output.map((text) => ({ text, stream: '' }))).map((line) => line.text);
    });
    const read = vi.fn()
      .mockResolvedValueOnce({ done: false, value: new TextEncoder().encode('event: output\ndata: {"line":"last","stream":"stdout"}\n') })
      .mockRejectedValueOnce(new Error('connection lost'));
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, body: { getReader: () => ({ read }) } }));

    await expect(streamCommand({ command: 'x', repo: 'r', ...callbacks })).rejects.toThrow('connection lost');

    expect(output).toEqual(['last']);
    vi.unstubAllGlobals();
  });

  it('formats the current timestamp as a locale time string', async () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-06-27T12:34:56Z'));
    const { nowTimestamp } = await loadModule();

    expect(nowTimestamp()).toMatch(/^\d{2}:\d{2}:\d{2}$/);

    vi.useRealTimers();
  });

  it.each([
    ['event line', 'event: output', { kind: 'event', eventType: 'output' }],
    ['data line', 'data: {"line":"hello","stream":"stdout"}', { kind: 'data', data: { line: 'hello', stream: 'stdout' } }],
    ['ignored line', ': keepalive', { kind: 'ignored' }],
    ['malformed data', 'data: not-json', { kind: 'malformed-data' }],
  ] as const)('parses an SSE %s', async (_name, line, expected) => {
    const { parseSseLine } = await loadModule();

    expect(parseSseLine(line)).toEqual(expected);
  });

  it.each([
    [
      'output',
      'output',
      { line: 'hello', stream: 'stdout' },
      { type: 'output', line: 'hello', stream: 'stdout' },
    ],
    [
      'done',
      'done',
      { entryId: 'entry-3', exitCode: 3, duration: '2s' },
      { type: 'done', entryId: 'entry-3', exitCode: 3, duration: '2s' },
    ],
    [
      'error',
      'error',
      { message: 'boom' },
      { type: 'error', message: 'boom' },
    ],
    ['unknown', 'connected', { ok: true }, null],
  ] as const)('converts an SSE %s event into a command stream event', async (_name, eventType, data, expected) => {
    const { commandStreamEventFromSse } = await loadModule();

    expect(commandStreamEventFromSse(eventType, data)).toEqual(expected);
  });

  it('splits decoded chunks into complete lines and a remainder', async () => {
    const { splitSseBuffer } = await loadModule();

    expect(splitSseBuffer('event: out', 'put\ndata: {"x":1}')).toEqual({
      lines: ['event: output'],
      remainder: 'data: {"x":1}',
    });
  });

  it('builds command stream events from complete SSE lines and ignores malformed frames', async () => {
    const { commandStreamEventsFromSseLines } = await loadModule();

    expect(commandStreamEventsFromSseLines([
      'event: output',
      'data: {"line":"one","stream":"stdout"}',
      'event: error',
      'data: not-json',
      'data: {"message":"boom"}',
      'event: connected',
      'data: {"ok":true}',
    ])).toEqual([
      { type: 'output', line: 'one', stream: 'stdout' },
      { type: 'error', message: 'boom' },
    ]);
  });
});
