/** A WebSocket that a test opens, feeds and closes by hand, and a list of those that were made. */
import { vi } from 'vitest';

export class FakeWebSocket {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSING = 2;
  static readonly CLOSED = 3;

  binaryType: BinaryType = 'blob';
  readyState = FakeWebSocket.CONNECTING;
  onopen: (() => void) | null = null;
  onmessage: ((event: MessageEvent) => void) | null = null;
  onclose: (() => void) | null = null;
  onerror: (() => void) | null = null;

  constructor(readonly url: string) {
    sockets.push(this);
  }

  send(data: unknown): void {
    sentPayloads.push(data);
  }

  /** As a browser does, it reports the close later, if at all: see closeFromServer. */
  close(): void {
    this.readyState = FakeWebSocket.CLOSED;
  }

  open(): void {
    this.readyState = FakeWebSocket.OPEN;
    this.onopen?.();
  }

  message(data: unknown): void {
    this.onmessage?.({ data } as MessageEvent);
  }

  /** A control message of the server. */
  control(type: string, data?: string): void {
    this.message(JSON.stringify({ type, data }));
  }

  error(): void {
    this.onerror?.();
  }

  closeFromServer(): void {
    this.readyState = FakeWebSocket.CLOSED;
    this.onclose?.();
  }
}

/** The sockets made since the last install, oldest first. */
export const sockets: FakeWebSocket[] = [];
/** What was sent on any of them. */
export const sentPayloads: unknown[] = [];

/** Puts the fake in place of the browser's. `vi.unstubAllGlobals` takes it away. */
export function installFakeWebSocket(): void {
  sockets.length = 0;
  sentPayloads.length = 0;
  vi.stubGlobal('WebSocket', FakeWebSocket);
}
