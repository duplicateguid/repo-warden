import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { FakeWebSocket, installFakeWebSocket, sockets } from '../../testing/fakeWebSocket';
import { keepAttached } from './terminalSocket';

const auth = vi.hoisted(() => ({ token: 'old', refresh: vi.fn() }));
vi.mock('../lib/authToken', () => ({ getAuthToken: () => auth.token, refreshAuthToken: auth.refresh }));

const PATH = '/ws/terminal/agent?job=j1';
const last = () => sockets[sockets.length - 1];
const wait = (ms: number) => vi.advanceTimersByTimeAsync(ms);

function attach() {
  const handlers = {
    onSocket: vi.fn(),
    onOpen: vi.fn(),
    onOutput: vi.fn(),
    onAttached: vi.fn(),
    onLost: vi.fn(),
    onExit: vi.fn(),
    onTakenOver: vi.fn(),
  };
  return { ...handlers, stop: keepAttached(PATH, handlers) };
}

describe('keepAttached', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    installFakeWebSocket();
    auth.token = 'old';
    auth.refresh.mockReset().mockResolvedValue(false);
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it('attaches again after 1, 2 and 5 s, then every 5 s, and from 1 s once the session has answered', async () => {
    attach();
    for (const delay of [1000, 2000, 5000, 5000, 5000]) {
      const before = sockets.length;
      last().closeFromServer();
      await wait(delay - 1);
      expect(sockets).toHaveLength(before);
      await wait(1);
      expect(sockets).toHaveLength(before + 1);
    }
    const before = sockets.length;
    last().control('session');
    last().closeFromServer();
    await wait(1000);
    expect(sockets).toHaveLength(before + 1);
  });

  it('does not take an open socket for an answer of the session', async () => {
    attach();
    last().closeFromServer();
    await wait(1000);
    last().open();
    last().closeFromServer();
    await wait(1999);
    expect(sockets).toHaveLength(2);
    await wait(1);
    expect(sockets).toHaveLength(3);
  });

  it('asks for the token of a restarted daemon before it attaches again', async () => {
    const { onSocket } = attach();
    auth.refresh.mockImplementation(async () => {
      auth.token = 'new';
      return true;
    });
    expect(last().url).toMatch(/\?job=j1&token=old$/);
    last().closeFromServer();
    await wait(1000);
    expect(last().url).toMatch(/\?job=j1&token=new$/);
    expect(onSocket.mock.calls.map(([socket]) => socket)).toEqual(sockets);
  });

  it.each([
    { what: 'with the reason of the server', say: () => last().control('error', 'no such session'), want: 'no such session' },
    { what: 'without one', say: () => {}, want: null },
  ])('says that it was cut off, $what', ({ say, want }) => {
    const { onLost, onExit } = attach();
    say();
    last().closeFromServer();
    expect(onLost).toHaveBeenCalledExactlyOnceWith(want);
    expect(onExit).not.toHaveBeenCalled();
  });

  it('passes on output, and nothing of a message that it does not know', () => {
    const { onOutput, onOpen, onAttached, onLost } = attach();
    last().open();
    expect(onOpen).toHaveBeenCalledOnce();
    expect(onAttached).not.toHaveBeenCalled();
    last().message(new Uint8Array([104, 105]).buffer);
    last().message('not json');
    last().control('news');
    expect(onOutput).toHaveBeenCalledExactlyOnceWith(new Uint8Array([104, 105]));
    expect(onLost).not.toHaveBeenCalled();
  });

  it.each([
    { end: 'the session ends', over: () => last().control('exit'), exits: 1, taken: 0 },
    { end: 'another page takes it over', over: () => last().control('taken_over', 'elsewhere'), exits: 0, taken: 1 },
  ])('is done once $end', async ({ over, exits, taken }) => {
    const { onExit, onTakenOver, onLost, onOutput, onOpen } = attach();
    over();
    expect(last().readyState).toBe(FakeWebSocket.CLOSED);
    last().open();
    last().message(new Uint8Array([1]).buffer);
    over();
    last().closeFromServer();
    await wait(60_000);
    expect([onExit.mock.calls.length, onTakenOver.mock.calls.length]).toEqual([exits, taken]);
    for (const spy of [onLost, onOutput, onOpen]) expect(spy).not.toHaveBeenCalled();
    expect(sockets).toHaveLength(1);
  });

  it.each([
    { when: 'while it waits', at: 500 },
    { when: 'while it asks for the token', at: 1000 },
  ])('does not attach again when it is stopped $when', async ({ at }) => {
    let answer = (_changed: boolean) => {};
    auth.refresh.mockReturnValue(new Promise<boolean>((resolve) => { answer = resolve; }));
    const { stop } = attach();
    last().closeFromServer();
    await wait(at);
    stop();
    answer(true);
    await wait(60_000);
    expect(sockets).toHaveLength(1);
  });
});
