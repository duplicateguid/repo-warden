import { act, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { FakeWebSocket, installFakeWebSocket, sentPayloads, sockets } from '../../testing/fakeWebSocket';

const mockState = vi.hoisted(() => {
  type TerminalInstance = {
    options: Record<string, unknown>;
    open: ReturnType<typeof vi.fn>;
    loadAddon: ReturnType<typeof vi.fn>;
    write: ReturnType<typeof vi.fn>;
    onData: ReturnType<typeof vi.fn>;
    dispose: ReturnType<typeof vi.fn>;
    focus: ReturnType<typeof vi.fn>;
    emitData: (data: string) => void;
  };

  type FitAddonInstance = {
    fit: ReturnType<typeof vi.fn>;
    proposeDimensions: ReturnType<typeof vi.fn>;
  };

  const state = {
    terminalInstances: [] as TerminalInstance[],
    fitAddonInstances: [] as FitAddonInstance[],
    nextDimensions: { cols: 120, rows: 40 } as { cols: number; rows: number } | undefined,
    appearance: {
      appearance: { terminalFontSize: 15 },
      terminalFontStack: 'MockMono, monospace',
      setAppearance: vi.fn(),
      resetFonts: vi.fn(),
    },
  };

  return state;
});

vi.mock('@xterm/xterm', () => ({
  Terminal: vi.fn(function (options: Record<string, unknown>) {
    let dataHandler: ((data: string) => void) | undefined;
    const terminal = {
      options: { ...options },
      open: vi.fn(),
      loadAddon: vi.fn(),
      write: vi.fn(),
      onData: vi.fn((handler: (data: string) => void) => {
        dataHandler = handler;
      }),
      dispose: vi.fn(),
      focus: vi.fn(),
      emitData: (data: string) => dataHandler?.(data),
    };
    mockState.terminalInstances.push(terminal);
    return terminal;
  }),
}));

vi.mock('@xterm/addon-fit', () => ({
  FitAddon: vi.fn(function () {
    const addon = {
      fit: vi.fn(),
      proposeDimensions: vi.fn(() => mockState.nextDimensions),
    };
    mockState.fitAddonInstances.push(addon);
    return addon;
  }),
}));

vi.mock('@xterm/addon-web-links', () => ({
  WebLinksAddon: vi.fn(function () { return {}; }),
}));

vi.mock('@xterm/xterm/css/xterm.css', () => ({}));

vi.mock('../context/AppearanceContext', () => ({
  useAppearance: () => mockState.appearance,
}));

import XTerminal, { getAuthToken, getThemeColors } from './XTerminal';

type ResizeObserverInstance = {
  observe: ReturnType<typeof vi.fn>;
  disconnect: ReturnType<typeof vi.fn>;
  trigger: () => void;
};

const resizeObservers: ResizeObserverInstance[] = [];

function installResizeObserver(): void {
  class TestResizeObserver {
    private readonly callback: ResizeObserverCallback;
    observe = vi.fn();
    disconnect = vi.fn();

    constructor(callback: ResizeObserverCallback) {
      this.callback = callback;
      resizeObservers.push({
        observe: this.observe,
        disconnect: this.disconnect,
        trigger: () => this.callback([], this as unknown as ResizeObserver),
      });
    }
  }

  globalThis.ResizeObserver = TestResizeObserver as unknown as typeof ResizeObserver;
}

function clearThemeVariables(): void {
  [
    '--arc-bg',
    '--arc-text',
    '--arc-accent',
    '--arc-selection',
    '--arc-ansi-black',
    '--arc-ansi-red',
    '--arc-ansi-green',
    '--arc-ansi-yellow',
    '--arc-ansi-blue',
    '--arc-ansi-magenta',
    '--arc-ansi-cyan',
    '--arc-ansi-white',
    '--arc-ansi-bright-black',
    '--arc-ansi-bright-red',
    '--arc-ansi-bright-green',
    '--arc-ansi-bright-yellow',
    '--arc-ansi-bright-blue',
    '--arc-ansi-bright-magenta',
    '--arc-ansi-bright-cyan',
    '--arc-ansi-bright-white',
  ].forEach((name) => document.documentElement.style.removeProperty(name));
}

function addAuthMeta(content: string): HTMLMetaElement {
  const meta = document.createElement('meta');
  meta.setAttribute('name', 'arc-auth-token');
  meta.setAttribute('content', content);
  document.head.append(meta);
  return meta;
}

beforeEach(() => {
  vi.useFakeTimers();
  installResizeObserver();
  mockState.terminalInstances.length = 0;
  mockState.fitAddonInstances.length = 0;
  mockState.nextDimensions = { cols: 120, rows: 40 };
  mockState.appearance.appearance = { terminalFontSize: 15 };
  mockState.appearance.terminalFontStack = 'MockMono, monospace';
  resizeObservers.length = 0;
  document.head.querySelectorAll('meta[name="arc-auth-token"]').forEach((node) => node.remove());
  clearThemeVariables();
  installFakeWebSocket();
});

afterEach(() => {
  vi.runOnlyPendingTimers();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('XTerminal helpers', () => {
  it('reads the auth token meta tag when present', () => {
    expect(getAuthToken()).toBeNull();

    addAuthMeta('token with spaces');

    expect(getAuthToken()).toBe('token with spaces');
  });

  it('uses fallback theme colors when CSS variables are unset', () => {
    expect(getThemeColors()).toEqual({
      background: '#1a1b26',
      foreground: '#a9b1d6',
      cursor: '#7aa2f7',
      cursorAccent: '#1a1b26',
      selectionBackground: 'rgba(122,162,247,0.3)',
      black: '#15161e',
      red: '#f7768e',
      green: '#9ece6a',
      yellow: '#e0af68',
      blue: '#7aa2f7',
      magenta: '#bb9af7',
      cyan: '#7dcfff',
      white: '#a9b1d6',
      brightBlack: '#414868',
      brightRed: '#f7768e',
      brightGreen: '#9ece6a',
      brightYellow: '#e0af68',
      brightBlue: '#7aa2f7',
      brightMagenta: '#bb9af7',
      brightCyan: '#7dcfff',
      brightWhite: '#c0caf5',
    });
  });

  it('maps CSS variables into xterm theme colors', () => {
    const root = document.documentElement;
    root.style.setProperty('--arc-bg', ' #010203 ');
    root.style.setProperty('--arc-text', '#111111');
    root.style.setProperty('--arc-accent', '#222222');
    root.style.setProperty('--arc-selection', 'rgba(1, 2, 3, 0.5)');
    root.style.setProperty('--arc-ansi-black', '#000001');
    root.style.setProperty('--arc-ansi-red', '#000002');
    root.style.setProperty('--arc-ansi-green', '#000003');
    root.style.setProperty('--arc-ansi-yellow', '#000004');
    root.style.setProperty('--arc-ansi-blue', '#000005');
    root.style.setProperty('--arc-ansi-magenta', '#000006');
    root.style.setProperty('--arc-ansi-cyan', '#000007');
    root.style.setProperty('--arc-ansi-white', '#000008');
    root.style.setProperty('--arc-ansi-bright-black', '#000009');
    root.style.setProperty('--arc-ansi-bright-red', '#00000a');
    root.style.setProperty('--arc-ansi-bright-green', '#00000b');
    root.style.setProperty('--arc-ansi-bright-yellow', '#00000c');
    root.style.setProperty('--arc-ansi-bright-blue', '#00000d');
    root.style.setProperty('--arc-ansi-bright-magenta', '#00000e');
    root.style.setProperty('--arc-ansi-bright-cyan', '#00000f');
    root.style.setProperty('--arc-ansi-bright-white', '#000010');

    expect(getThemeColors()).toEqual({
      background: '#010203',
      foreground: '#111111',
      cursor: '#222222',
      cursorAccent: '#010203',
      selectionBackground: 'rgba(1, 2, 3, 0.5)',
      black: '#000001',
      red: '#000002',
      green: '#000003',
      yellow: '#000004',
      blue: '#000005',
      magenta: '#000006',
      cyan: '#000007',
      white: '#000008',
      brightBlack: '#000009',
      brightRed: '#00000a',
      brightGreen: '#00000b',
      brightYellow: '#00000c',
      brightBlue: '#00000d',
      brightMagenta: '#00000e',
      brightCyan: '#00000f',
      brightWhite: '#000010',
    });
  });
});

describe('XTerminal component wiring', () => {
  it('does not connect while hidden or when repoPath is empty', () => {
    const { rerender } = render(<XTerminal repoPath="/repo" visible={false} />);

    expect(mockState.terminalInstances).toHaveLength(0);
    expect(sockets).toHaveLength(0);

    rerender(<XTerminal repoPath="" visible />);

    expect(mockState.terminalInstances).toHaveLength(0);
    expect(sockets).toHaveLength(0);
    expect(screen.getByText('Disconnected')).toBeInTheDocument();
  });

  it('mounts xterm addons, opens a tokenized websocket, and cleans up', () => {
    addAuthMeta('secret token');
    const { unmount } = render(<XTerminal repoPath="/repo with spaces" visible />);

    expect(mockState.terminalInstances).toHaveLength(1);
    expect(mockState.fitAddonInstances).toHaveLength(1);
    expect(mockState.terminalInstances[0].loadAddon).toHaveBeenCalledTimes(2);
    expect(mockState.terminalInstances[0].open).toHaveBeenCalledWith(expect.any(HTMLDivElement));
    expect(mockState.fitAddonInstances[0].fit).toHaveBeenCalled();
    expect(sockets[0].url).toContain('/ws/terminal?repo=%2Frepo%20with%20spaces&token=secret%20token');
    expect(sockets[0].binaryType).toBe('arraybuffer');
    expect(resizeObservers[0].observe).toHaveBeenCalledWith(expect.any(HTMLDivElement));

    unmount();

    expect(resizeObservers[0].disconnect).toHaveBeenCalled();
    expect(sockets[0].readyState).toBe(FakeWebSocket.CLOSED);
    expect(mockState.terminalInstances[0].dispose).toHaveBeenCalled();
  });

  it('handles websocket open, resize, terminal input, messages, and close/error states', () => {
    render(<XTerminal repoPath="/repo" visible />);
    const terminal = mockState.terminalInstances[0];
    const fitAddon = mockState.fitAddonInstances[0];
    const ws = sockets[0];

    act(() => ws.open());

    expect(screen.getByText('Connected')).toBeInTheDocument();
    expect(sentPayloads).toContain(JSON.stringify({ type: 'resize', data: { cols: 120, rows: 40 } }));

    act(() => terminal.emitData('ls\r'));
    expect(new TextDecoder().decode(sentPayloads.at(-1) as Uint8Array)).toBe('ls\r');

    const bytes = new Uint8Array([65, 66]).buffer;
    act(() => ws.message(bytes));
    expect(terminal.write).toHaveBeenCalledWith(new Uint8Array(bytes));

    act(() => ws.message('plain output'));
    expect(terminal.write).toHaveBeenCalledWith('plain output');

    act(() => ws.message(JSON.stringify({ type: 'exit' })));
    expect(terminal.write).toHaveBeenCalledWith('\r\n\x1b[90m[Session ended. Press Enter to reconnect]\x1b[0m\r\n');
    expect(screen.getByText('Disconnected')).toBeInTheDocument();

    act(() => {
      ws.readyState = FakeWebSocket.OPEN;
      resizeObservers[0].trigger();
    });
    expect(fitAddon.fit).toHaveBeenCalled();
    expect(sentPayloads.at(-1)).toBe(JSON.stringify({ type: 'resize', data: { cols: 120, rows: 40 } }));

    act(() => ws.closeFromServer());
    expect(screen.getByText('Disconnected')).toBeInTheDocument();

    act(() => ws.error());
    expect(screen.getByText('WebSocket connection failed')).toBeInTheDocument();
  });

  it('sends initial and updated commands when the websocket is open', () => {
    const { rerender } = render(
      <XTerminal repoPath="/repo" visible initialCommand="echo first" commandKey={1} />,
    );
    const ws = sockets[0];

    act(() => ws.open());
    act(() => vi.advanceTimersByTime(250));

    expect(new TextDecoder().decode(sentPayloads.at(-1) as Uint8Array)).toBe('echo first\n');

    rerender(<XTerminal repoPath="/repo" visible initialCommand="echo second" commandKey={2} />);

    expect(new TextDecoder().decode(sentPayloads.at(-1) as Uint8Array)).toBe('echo second\n');
  });

  it('applies live font changes and re-fits the visible terminal', () => {
    const { rerender } = render(<XTerminal repoPath="/repo" visible />);
    const ws = sockets[0];
    const terminal = mockState.terminalInstances[0];

    act(() => ws.open());
    mockState.appearance.appearance = { terminalFontSize: 19 };
    mockState.appearance.terminalFontStack = 'ChangedMono, monospace';

    rerender(<XTerminal repoPath="/repo" visible />);
    act(() => vi.advanceTimersByTime(50));

    expect(terminal.options.fontFamily).toBe('ChangedMono, monospace');
    expect(terminal.options.fontSize).toBe(19);
    expect(mockState.fitAddonInstances[0].fit).toHaveBeenCalled();
    expect(sentPayloads.at(-1)).toBe(JSON.stringify({ type: 'resize', data: { cols: 120, rows: 40 } }));
  });

  it('reconnects on Enter after the terminal input arrives while disconnected', () => {
    render(<XTerminal repoPath="/repo" visible />);
    const firstTerminal = mockState.terminalInstances[0];
    sockets[0].readyState = FakeWebSocket.CLOSED;

    act(() => firstTerminal.emitData('\r'));

    expect(sockets).toHaveLength(2);
    expect(firstTerminal.dispose).toHaveBeenCalled();
  });

  it('shows an error that the server sends', () => {
    render(<XTerminal repoPath="/repo" visible />);
    act(() => sockets[0].open());
    act(() => sockets[0].message(JSON.stringify({ type: 'error', data: 'claude was not found' })));
    expect(screen.getByRole('alert')).toHaveTextContent('claude was not found');
  });
});

describe('XTerminal with a session of its own', () => {
  const PATH = '/ws/terminal/agent?repoId=kite&kind=work';

  const open = () => {
    const onEnd = vi.fn();
    const view = render(<XTerminal socketPath={PATH} visible onEnd={onEnd} />);
    return { onEnd, view, ws: sockets[0], terminal: mockState.terminalInstances[0] };
  };

  it('connects to the path it is given, with the token, and sends no command', () => {
    addAuthMeta('secret');
    const { ws } = open();
    expect(ws.url).toContain(`${PATH}&token=secret`);
    act(() => ws.open());
    act(() => vi.advanceTimersByTime(250));
    expect(sentPayloads).toEqual([JSON.stringify({ type: 'resize', data: { cols: 120, rows: 40 } })]);
  });

  it.each([
    { over: 'the program ends', end: (ws: FakeWebSocket) => ws.message(JSON.stringify({ type: 'exit' })) },
    { over: 'the server sends an error', end: (ws: FakeWebSocket) => ws.message(JSON.stringify({ type: 'error', data: 'no' })) },
    { over: 'the socket closes', end: (ws: FakeWebSocket) => ws.closeFromServer() },
    { over: 'the connection fails', end: (ws: FakeWebSocket) => ws.error() },
  ])('closes the socket and says so once when $over, and does not reconnect', ({ end }) => {
    const { onEnd, ws, terminal } = open();
    act(() => end(ws));
    act(() => ws.closeFromServer());
    expect(ws.readyState).toBe(FakeWebSocket.CLOSED);
    expect(onEnd).toHaveBeenCalledTimes(1);
    expect(terminal.write).toHaveBeenCalledWith('\r\n\x1b[90m[Session ended]\x1b[0m\r\n');
    act(() => terminal.emitData('\r'));
    expect(sockets).toHaveLength(1);
  });

  it('says nothing when it is taken away', () => {
    const { onEnd, view, ws } = open();
    view.unmount();
    act(() => ws.closeFromServer());
    expect(onEnd).not.toHaveBeenCalled();
  });
});

describe('XTerminal on a hosted session', () => {
  const PATH = '/ws/terminal/agent?job=j1';
  const SESSION_ENDED = '\r\n\x1b[90m[Session ended]\x1b[0m\r\n';

  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false }));
  });

  const attach = () => {
    const onEnd = vi.fn();
    const hosted = { onReconnecting: vi.fn(), onTakenOver: vi.fn() };
    const view = render(<XTerminal socketPath={PATH} visible onEnd={onEnd} hosted={hosted} />);
    act(() => sockets[0].open());
    act(() => sockets[0].control('session'));
    return { onEnd, hosted, view, terminal: mockState.terminalInstances[0] };
  };
  const wait = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

  it('sends its size and shows what the session printed and prints', () => {
    const { hosted, terminal } = attach();
    expect(sockets[0].url).toContain(PATH);
    expect(sentPayloads).toEqual([JSON.stringify({ type: 'resize', data: { cols: 120, rows: 40 } })]);
    expect(screen.getByText('Connected')).toBeInTheDocument();
    expect(hosted.onReconnecting).toHaveBeenLastCalledWith(false);
    act(() => sockets[0].message(new Uint8Array([65]).buffer));
    expect(terminal.write).toHaveBeenCalledExactlyOnceWith(new Uint8Array([65]));
  });

  it('opens a lost socket again in the same terminal, without calling the session over', async () => {
    const { onEnd, hosted, terminal } = attach();
    act(() => sockets[0].control('error', 'the daemon stops'));
    act(() => sockets[0].closeFromServer());
    expect(hosted.onReconnecting).toHaveBeenLastCalledWith(true);
    expect(screen.getByRole('alert')).toHaveTextContent('the daemon stops');
    expect(screen.getByText('Disconnected')).toBeInTheDocument();

    await wait(1000);
    act(() => sockets[1].open());
    act(() => sockets[1].control('session'));
    expect(hosted.onReconnecting).toHaveBeenLastCalledWith(false);
    expect(screen.queryByRole('alert')).toBeNull();
    act(() => terminal.emitData('y'));
    expect(new TextDecoder().decode(sentPayloads.at(-1) as Uint8Array)).toBe('y');
    expect(mockState.terminalInstances).toHaveLength(1);
    expect(onEnd).not.toHaveBeenCalled();
  });

  it('ends once the program has ended, and does not connect again', async () => {
    const { onEnd, hosted, terminal } = attach();
    act(() => sockets[0].control('exit'));
    act(() => sockets[0].closeFromServer());
    await wait(60_000);
    act(() => terminal.emitData('\r'));
    expect(onEnd).toHaveBeenCalledOnce();
    expect(hosted.onReconnecting).toHaveBeenLastCalledWith(false);
    expect(terminal.write).toHaveBeenCalledWith(SESSION_ENDED);
    expect(sockets).toHaveLength(1);
  });

  it('lets go of a session that another window takes over, which goes on', async () => {
    const { onEnd, hosted, terminal } = attach();
    act(() => sockets[0].control('taken_over', 'Another window shows it.'));
    act(() => sockets[0].closeFromServer());
    await wait(60_000);
    expect(hosted.onTakenOver).toHaveBeenCalledExactlyOnceWith('Another window shows it.');
    expect(screen.getByText('Disconnected')).toBeInTheDocument();
    expect(onEnd).not.toHaveBeenCalled();
    expect(terminal.write).not.toHaveBeenCalled();
    expect(sockets).toHaveLength(1);
  });

  it('only lets go of the session when it is taken away', async () => {
    const { onEnd, hosted, view } = attach();
    view.unmount();
    act(() => sockets[0].closeFromServer());
    await wait(60_000);
    expect(sockets[0].readyState).toBe(FakeWebSocket.CLOSED);
    expect(onEnd).not.toHaveBeenCalled();
    expect(hosted.onReconnecting).not.toHaveBeenCalledWith(true);
    expect(sockets).toHaveLength(1);
  });
});

type Run = { command: string; key: number };

const FIRST_RUN: Run = { command: 'echo first', key: 1 };
const SECOND_RUN: Run = { command: 'echo second', key: 2 };
const REPEAT_RUN: Run = { command: FIRST_RUN.command, key: 2 };

/**
 * Drives XTerminal as the repository page does: it is mounted while hidden with no
 * command, a cantrip run selects the terminal tab and passes the command at once,
 * and changing tab drops the command again.
 */
function mountTerminalTab() {
  const view = render(<XTerminal repoPath="/repo" visible={false} />);
  const onCommandSent = vi.fn();
  const draw = (visible: boolean, run?: Run) =>
    view.rerender(
      <XTerminal repoPath="/repo" visible={visible} initialCommand={run?.command} commandKey={run?.key} onCommandSent={onCommandSent} />,
    );
  return {
    onCommandSent,
    show: (run?: Run) => draw(true, run),
    leave: () => draw(false),
    open: () => act(() => sockets[sockets.length - 1].open()),
    prompt: () => act(() => vi.advanceTimersByTime(250)),
    reconnect: () => {
      sockets[sockets.length - 1].readyState = FakeWebSocket.CLOSED;
      act(() => mockState.terminalInstances[mockState.terminalInstances.length - 1].emitData('\r'));
    },
  };
}

function sentCommands(): string[] {
  return sentPayloads
    .filter((payload) => typeof payload !== 'string')
    .map((payload) => new TextDecoder().decode(payload as Uint8Array));
}

describe('XTerminal commands', () => {
  it.each<{ name: string; drive: (tab: ReturnType<typeof mountTerminalTab>) => void; sent: Run[] }>([
    {
      name: 'sends a command run from another tab',
      drive: (tab) => { tab.show(FIRST_RUN); tab.open(); tab.prompt(); },
      sent: [FIRST_RUN],
    },
    {
      name: 'sends a command run after the terminal was used and left',
      drive: (tab) => {
        tab.show(FIRST_RUN); tab.open(); tab.prompt(); tab.leave();
        tab.show(SECOND_RUN); tab.open(); tab.prompt();
      },
      sent: [FIRST_RUN, SECOND_RUN],
    },
    {
      name: 'does not replay an earlier command on coming back',
      drive: (tab) => {
        tab.show(FIRST_RUN); tab.open(); tab.prompt(); tab.show(SECOND_RUN); tab.leave();
        tab.show(); tab.open(); tab.prompt();
      },
      sent: [FIRST_RUN, SECOND_RUN],
    },
    {
      name: 'sends the same command again for a new key',
      drive: (tab) => { tab.show(FIRST_RUN); tab.open(); tab.prompt(); tab.show(REPEAT_RUN); tab.prompt(); },
      sent: [FIRST_RUN, REPEAT_RUN],
    },
    {
      name: 'sends only the newest command when the key changes while connecting',
      drive: (tab) => { tab.show(FIRST_RUN); tab.show(SECOND_RUN); tab.open(); tab.prompt(); },
      sent: [SECOND_RUN],
    },
    {
      name: 'sends only the newest command when the key changes before the prompt is ready',
      drive: (tab) => { tab.show(FIRST_RUN); tab.open(); tab.show(SECOND_RUN); tab.prompt(); },
      sent: [SECOND_RUN],
    },
    {
      name: 'sends on the next socket when the tab is left before the prompt is ready',
      drive: (tab) => {
        tab.show(FIRST_RUN); tab.open(); tab.leave(); tab.prompt();
        tab.show(FIRST_RUN); tab.open(); tab.prompt();
      },
      sent: [FIRST_RUN],
    },
    {
      name: 'does not replay a sent command on reconnect',
      drive: (tab) => {
        tab.show(FIRST_RUN); tab.open(); tab.prompt(); tab.reconnect(); tab.open(); tab.prompt();
      },
      sent: [FIRST_RUN],
    },
  ])('$name', ({ drive, sent }) => {
    const tab = mountTerminalTab();
    drive(tab);

    expect(sentCommands()).toEqual(sent.map((run) => `${run.command}\n`));
    // Reported once per write, and never for a command still waiting to be sent.
    expect(tab.onCommandSent).toHaveBeenCalledTimes(sent.length);
  });
});
