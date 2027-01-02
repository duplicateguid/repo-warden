import { useEffect, useRef, useCallback, useState, type RefObject } from 'react';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { WebLinksAddon } from '@xterm/addon-web-links';
import '@xterm/xterm/css/xterm.css';
import { useAppearance } from '../context/AppearanceContext';
import { getAuthToken } from '../lib/authToken';
import { connectOnce, keepAttached } from './terminalSocket';

/** What the socket is to: the shell of a repository, or a path the caller gives. */
type XTerminalTarget =
  | { repoPath: string; socketPath?: never }
  | { socketPath: string; repoPath?: never };

type XTerminalProps = XTerminalTarget & {
  visible: boolean;
  /** Shell command to execute once the PTY session is ready. */
  initialCommand?: string;
  /** Bump to re-send the same initialCommand (e.g. running the same cantrip twice). */
  commandKey?: number;
  /** Called once a command has been written to the shell, so it can be discarded. */
  onCommandSent?: () => void;
  /**
   * Makes the socket one session: it is called once when that is over (the
   * program ended, an error, or the socket closed), the socket is closed, and
   * nothing reconnects.
   */
  onEnd?: () => void;
  /**
   * The session goes on without the socket: only its exit calls `onEnd`, and a
   * socket that is lost is opened again. Read when the terminal connects.
   */
  hosted?: HostedTerminal;
};

/** What the owner of a terminal on a hosted session is told. */
export interface HostedTerminal {
  /** Whether the socket was lost and is tried again. */
  onReconnecting: (reconnecting: boolean) => void;
  /** Another page shows the session now, and this one has let go of it. */
  onTakenOver: (text: string) => void;
}

const SHELL_ENDED = '[Session ended. Press Enter to reconnect]';
const SESSION_ENDED = '[Session ended]';

const ended = (text: string) => `\r\n\x1b[90m${text}\x1b[0m\r\n`;

/** The path and query of the shell of a repository; empty for no repository. */
const shellSocketPath = (repoPath: string) => (repoPath ? `/ws/terminal?repo=${encodeURIComponent(repoPath)}` : '');

export { getAuthToken };

export function getThemeColors(): Record<string, string> {
  const style = getComputedStyle(document.documentElement);
  const get = (v: string) => style.getPropertyValue(v).trim();
  return {
    background: get('--arc-bg') || '#1a1b26',
    foreground: get('--arc-text') || '#a9b1d6',
    cursor: get('--arc-accent') || '#7aa2f7',
    cursorAccent: get('--arc-bg') || '#1a1b26',
    selectionBackground: get('--arc-selection') || 'rgba(122,162,247,0.3)',
    black: get('--arc-ansi-black') || '#15161e',
    red: get('--arc-ansi-red') || '#f7768e',
    green: get('--arc-ansi-green') || '#9ece6a',
    yellow: get('--arc-ansi-yellow') || '#e0af68',
    blue: get('--arc-ansi-blue') || '#7aa2f7',
    magenta: get('--arc-ansi-magenta') || '#bb9af7',
    cyan: get('--arc-ansi-cyan') || '#7dcfff',
    white: get('--arc-ansi-white') || '#a9b1d6',
    brightBlack: get('--arc-ansi-bright-black') || '#414868',
    brightRed: get('--arc-ansi-bright-red') || '#f7768e',
    brightGreen: get('--arc-ansi-bright-green') || '#9ece6a',
    brightYellow: get('--arc-ansi-bright-yellow') || '#e0af68',
    brightBlue: get('--arc-ansi-bright-blue') || '#7aa2f7',
    brightMagenta: get('--arc-ansi-bright-magenta') || '#bb9af7',
    brightCyan: get('--arc-ansi-bright-cyan') || '#7dcfff',
    brightWhite: get('--arc-ansi-bright-white') || '#c0caf5',
  };
}

/** How long after the socket opens the shell prompt is taken to be ready for input. */
const PROMPT_DELAY_MS = 250;

/**
 * Sends the command once per commandKey, when the current socket's prompt is
 * ready. The command is read through a ref, so a socket opened by a memoised
 * `connect` still gets the latest one. Returns the socket's `onopen` hook.
 */
function useTerminalCommand(
  wsRef: RefObject<WebSocket | null>,
  { initialCommand: command, commandKey, onCommandSent }: Readonly<XTerminalProps>,
) {
  const latestRef = useRef({ command, commandKey, onCommandSent });
  latestRef.current = { command, commandKey, onCommandSent };
  const sentKeyRef = useRef<number | undefined>(undefined);
  const readySocketRef = useRef<WebSocket | null>(null);

  const sendPending = useCallback(() => {
    const ws = wsRef.current;
    const latest = latestRef.current;
    if (!latest.command || sentKeyRef.current === latest.commandKey) return;
    if (ws?.readyState !== WebSocket.OPEN || ws !== readySocketRef.current) return;
    sentKeyRef.current = latest.commandKey;
    ws.send(new TextEncoder().encode(latest.command + '\n'));
    latest.onCommandSent?.();
  }, [wsRef]);

  useEffect(() => sendPending(), [command, commandKey, sendPending]);

  return useCallback((ws: WebSocket) => {
    setTimeout(() => {
      readySocketRef.current = ws;
      sendPending();
    }, PROMPT_DELAY_MS);
  }, [sendPending]);
}

export default function XTerminal(props: Readonly<XTerminalProps>) {
  const { visible, onEnd, hosted } = props;
  const path = props.socketPath ?? shellSocketPath(props.repoPath);
  const onEndRef = useRef(onEnd);
  onEndRef.current = onEnd;
  const hostedRef = useRef(hosted);
  hostedRef.current = hosted;
  const containerRef = useRef<HTMLDivElement>(null);
  const termRef = useRef<Terminal | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const fitRef = useRef<FitAddon | null>(null);
  const [connected, setConnected] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const awaitPrompt = useTerminalCommand(wsRef, props);

  const { appearance, terminalFontStack } = useAppearance();
  // Latest font values, read by connect() without forcing a reconnect on change.
  const fontRef = useRef({ family: terminalFontStack, size: appearance.terminalFontSize });
  fontRef.current = { family: terminalFontStack, size: appearance.terminalFontSize };

  const connect = useCallback(() => {
    if (!containerRef.current || !path) return;

    // Clean up previous
    if (wsRef.current) {
      wsRef.current.close();
      wsRef.current = null;
    }
    if (termRef.current) {
      termRef.current.dispose();
      termRef.current = null;
    }

    const colors = getThemeColors();
    const term = new Terminal({
      cursorBlink: true,
      cursorStyle: 'block',
      fontSize: fontRef.current.size,
      fontFamily: fontRef.current.family,
      scrollback: 10000,
      theme: colors,
      allowProposedApi: true,
    });

    const fitAddon = new FitAddon();
    const webLinksAddon = new WebLinksAddon();

    term.loadAddon(fitAddon);
    term.loadAddon(webLinksAddon);

    term.open(containerRef.current);
    fitAddon.fit();
    fitRef.current = fitAddon;
    termRef.current = term;

    setError(null);

    /** The socket of this terminal, while it is the one shown. */
    const openSocket = () => {
      const ws = termRef.current === term ? wsRef.current : null;
      return ws?.readyState === WebSocket.OPEN ? ws : null;
    };
    const sendSize = () => {
      const dims = fitAddon.proposeDimensions();
      if (dims) openSocket()?.send(JSON.stringify({ type: 'resize', data: { cols: dims.cols, rows: dims.rows } }));
    };

    const connectSession = () => {
      // Set once the session is over, or this socket is given up.
      let over = false;
      const ws = connectOnce(path, {
        onOpen: () => {
          setConnected(true);
          sendSize();
          // Run the pending command after the shell prompt initialises
          awaitPrompt(ws);
        },
        onOutput: (data) => term.write(data),
        onError: setError,
        onExit: () => {
          if (!onEndRef.current) term.write(ended(SHELL_ENDED));
        },
        onOver: () => {
          setConnected(false);
          const done = onEndRef.current;
          if (over || !done) return;
          over = true;
          term.write(ended(SESSION_ENDED));
          ws.close();
          done();
        },
      });
      wsRef.current = ws;
      return () => {
        over = true;
      };
    };

    // The terminal stays from one socket to the next: what the session printed is sent again.
    const connectHosted = () =>
      keepAttached(path, {
        onSocket: (ws) => {
          wsRef.current = ws;
        },
        onOpen: sendSize,
        onOutput: (data) => term.write(data),
        onAttached: () => {
          setConnected(true);
          setError(null);
          hostedRef.current?.onReconnecting(false);
        },
        onLost: (reason) => {
          setConnected(false);
          setError(reason);
          hostedRef.current?.onReconnecting(true);
        },
        onExit: () => {
          setConnected(false);
          setError(null);
          hostedRef.current?.onReconnecting(false);
          term.write(ended(SESSION_ENDED));
          onEndRef.current?.();
        },
        onTakenOver: (text) => {
          setConnected(false);
          hostedRef.current?.onTakenOver(text);
        },
      });

    const giveUp = hostedRef.current ? connectHosted() : connectSession();

    // Terminal input → WebSocket
    term.onData((data) => {
      const ws = openSocket();
      if (ws) {
        // Send as binary for raw terminal data
        ws.send(new TextEncoder().encode(data));
      } else if (!onEndRef.current && data === '\r') {
        // Reconnect on Enter when disconnected
        connect();
      }
    });

    // Handle resize
    const resizeObserver = new ResizeObserver(() => {
      if (!fitRef.current || !containerRef.current) return;
      fitRef.current.fit();
      sendSize();
    });
    resizeObserver.observe(containerRef.current);

    return () => {
      giveUp();
      resizeObserver.disconnect();
    };
  }, [path, awaitPrompt]);

  useEffect(() => {
    if (visible && path) {
      const cleanup = connect();
      return () => {
        cleanup?.();
        wsRef.current?.close();
        termRef.current?.dispose();
      };
    }
    return undefined;
  }, [visible, path, connect]);

  // Re-fit when visibility changes
  useEffect(() => {
    if (visible && fitRef.current) {
      setTimeout(() => fitRef.current?.fit(), 50);
    }
  }, [visible]);

  // Apply font changes live to the running terminal and re-fit.
  useEffect(() => {
    const term = termRef.current;
    if (!term) return;
    term.options.fontFamily = terminalFontStack;
    term.options.fontSize = appearance.terminalFontSize;
    if (fitRef.current) {
      fitRef.current.fit();
      const dims = fitRef.current.proposeDimensions();
      const ws = wsRef.current;
      if (dims && ws?.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify({ type: 'resize', data: { cols: dims.cols, rows: dims.rows } }));
      }
    }
  }, [terminalFontStack, appearance.terminalFontSize]);

  return (
    <div className="flex flex-col h-full">
      <div className="flex items-center gap-2 px-3 py-1.5 text-xs border-b"
           style={{ borderColor: 'var(--arc-border)', color: 'var(--arc-text-secondary)' }}>
        <span className={`w-2 h-2 rounded-full ${connected ? 'bg-green-500' : 'bg-red-500'}`} />
        <span>{connected ? 'Connected' : 'Disconnected'}</span>
        {error && <span role="alert" className="ml-2 break-words text-[var(--arc-text-primary)]">{error}</span>}
      </div>
      <div ref={containerRef} className="flex-1 min-h-0" />
    </div>
  );
}
