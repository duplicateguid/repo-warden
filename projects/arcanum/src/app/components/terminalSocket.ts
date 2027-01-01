/**
 * The browser terminal's socket: its address, its control messages, and keeping
 * one attached to a hosted session, which goes on without it.
 */
import { getAuthToken, refreshAuthToken } from '../lib/authToken';

type ControlMessage = { type?: string; data?: unknown };

/** The types of the messages that the server sends as text. */
const MESSAGE_SESSION = 'session';
const MESSAGE_EXIT = 'exit';
const MESSAGE_ERROR = 'error';
const MESSAGE_TAKEN_OVER = 'taken_over';

const CONNECT_FAILED = 'WebSocket connection failed';

/** How long to wait before each attempt to attach again; the last one repeats. */
const REATTACH_DELAYS_MS = [1000, 2000, 5000];

/** The address of a path that already has a query. */
function socketUrl(path: string): string {
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const token = getAuthToken();
  return `${proto}//${location.host}${path}${token ? `&token=${encodeURIComponent(token)}` : ''}`;
}

/** A text message is a control message, or else output to show. */
function parseControl(text: string): ControlMessage | null {
  try {
    return JSON.parse(text) as ControlMessage;
  } catch {
    return null;
  }
}

/** What becomes of a socket that is opened once. */
export interface SocketHandlers {
  onOpen: () => void;
  onOutput: (data: Uint8Array | string) => void;
  /** The server's reason, or that the connection failed. `onOver` follows. */
  onError: (text: string) => void;
  /** The program has ended. `onOver` follows. */
  onExit: () => void;
  /** Nothing more is to come. It may be said more than once. */
  onOver: () => void;
}

/** Opens a socket that is the session: a new one starts another. */
export function connectOnce(path: string, handlers: SocketHandlers): WebSocket {
  const ws = new WebSocket(socketUrl(path));
  ws.binaryType = 'arraybuffer';
  const fail = (text: string) => {
    handlers.onError(text);
    handlers.onOver();
  };

  const onText = (text: string) => {
    const msg = parseControl(text);
    if (!msg) {
      handlers.onOutput(text);
    } else if (msg.type === MESSAGE_ERROR) {
      fail(String(msg.data));
    } else if (msg.type === MESSAGE_EXIT) {
      handlers.onExit();
      handlers.onOver();
    }
  };

  ws.onopen = handlers.onOpen;
  ws.onmessage = ({ data }) => {
    if (data instanceof ArrayBuffer) handlers.onOutput(new Uint8Array(data));
    else if (typeof data === 'string') onText(data);
  };
  ws.onclose = handlers.onOver;
  ws.onerror = () => fail(CONNECT_FAILED);
  return ws;
}

/** What becomes of a socket to a hosted session. The last two come once, and nothing after them. */
export interface HostedSocketHandlers {
  /** Called with each new socket, before it opens. */
  onSocket: (ws: WebSocket) => void;
  onOpen: () => void;
  onOutput: (data: Uint8Array) => void;
  /** The session answers: what it printed so far comes next, from a full reset on. */
  onAttached: () => void;
  /** Cut off, with the server's reason if it gave one. It is tried again. */
  onLost: (reason: string | null) => void;
  /** The session is over. */
  onExit: () => void;
  /** Another page shows the session now; the server's sentence says so. */
  onTakenOver: (text: string) => void;
}

/**
 * Attaches to a hosted session, and again whenever the socket is lost, until the
 * session ends, another page takes it over, or the returned function is called.
 */
export function keepAttached(path: string, handlers: HostedSocketHandlers): () => void {
  // A browser reports a close after `close()` has returned, so this is asked by every handler.
  let over = false;
  let attempt = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let socket: WebSocket;

  const stop = () => {
    over = true;
    clearTimeout(timer);
    socket.close();
  };

  const attachAgain = async () => {
    // A restarted daemon refuses the token of the one before.
    await refreshAuthToken();
    if (!over) attach();
  };

  const attach = () => {
    let reason: string | null = null;
    const ws = new WebSocket(socketUrl(path));
    ws.binaryType = 'arraybuffer';
    socket = ws;
    handlers.onSocket(ws);

    const control = ({ type, data }: ControlMessage) => {
      if (type === MESSAGE_SESSION) {
        attempt = 0;
        handlers.onAttached();
      } else if (type === MESSAGE_ERROR) {
        reason = String(data);
        ws.close();
      } else if (type === MESSAGE_EXIT) {
        stop();
        handlers.onExit();
      } else if (type === MESSAGE_TAKEN_OVER) {
        stop();
        handlers.onTakenOver(String(data));
      }
    };

    ws.onopen = () => {
      if (!over) handlers.onOpen();
    };
    ws.onmessage = ({ data }) => {
      if (over) return;
      if (data instanceof ArrayBuffer) handlers.onOutput(new Uint8Array(data));
      else control(parseControl(String(data)) ?? {});
    };
    // An error is followed by a close.
    ws.onclose = () => {
      if (over) return;
      handlers.onLost(reason);
      const delay = REATTACH_DELAYS_MS[Math.min(attempt, REATTACH_DELAYS_MS.length - 1)];
      attempt += 1;
      timer = setTimeout(() => void attachAgain(), delay);
    };
  };

  attach();
  return stop;
}
