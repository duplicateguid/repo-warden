import { type OutputLine, formatExitLine } from './session-output';
import { authHeaders, fetchWithAuth } from './authToken';

export interface StreamCommandOptions {
  command: string;
  repo: string;
  tab?: string;
  source?: string;
  onOutput?: (text: string, stream: string) => void;
  onDone?: (exitCode: number, duration: string) => void;
  onError?: (message: string) => void;
  /** Called last, once, however the command or its stream ended, and before the promise settles. */
  onSettled?: () => void;
}

export interface StreamResult {
  /** ID of the session entry the server recorded; absent if the command never finished. */
  entryId?: string;
  exitCode: number;
  duration: string;
  output: OutputLine[];
}

export type ParsedSseLine =
  | { kind: 'event'; eventType: string }
  | { kind: 'data'; data: unknown }
  | { kind: 'ignored' }
  | { kind: 'malformed-data' };

export type CommandStreamEvent =
  | { type: 'output'; line: string; stream: string }
  | { type: 'done'; entryId: string; exitCode: number; duration: string }
  | { type: 'error'; message: string };

export interface SseBufferSplit {
  lines: string[];
  remainder: string;
}

/** Request notification permission (called once on first command). */
let notifPermRequested = false;
function ensureNotifPermission(): void {
  if (notifPermRequested || typeof Notification === 'undefined') return;
  notifPermRequested = true;
  if (Notification.permission === 'default') {
    Notification.requestPermission();
  }
}

/** Send browser notification if tab is not focused. */
function notifyIfHidden(command: string, exitCode: number, duration: string): void {
  if (typeof Notification === 'undefined' || Notification.permission !== 'granted') return;
  if (!document.hidden) return;
  const icon = exitCode === 0 ? '✓' : '✗';
  const n = new Notification(`${icon} ${command}`, {
    body: `Finished in ${duration}`,
    tag: 'arc-cmd-done',
  });
  n.onclick = () => {
    try {
      globalThis.focus();
    } catch {
      // focus() may be unavailable in some environments; closing must still happen
    }
    n.close();
  };
}

export function parseSseLine(line: string): ParsedSseLine {
  if (line.startsWith('event: ')) {
    return { kind: 'event', eventType: line.slice(7) };
  }

  if (!line.startsWith('data: ')) {
    return { kind: 'ignored' };
  }

  try {
    return { kind: 'data', data: JSON.parse(line.slice(6)) };
  } catch {
    return { kind: 'malformed-data' };
  }
}

export function splitSseBuffer(buffer: string, decodedChunk: string): SseBufferSplit {
  const lines = `${buffer}${decodedChunk}`.split('\n');
  return {
    lines: lines.slice(0, -1),
    remainder: lines.at(-1) ?? '',
  };
}

export function commandStreamEventFromSse(eventType: string, data: unknown): CommandStreamEvent | null {
  try {
    const payload = data as { line: string; stream: string; entryId: string; exitCode: number; duration: string; message: string };
    switch (eventType) {
      case 'output':
        return { type: 'output', line: payload.line, stream: payload.stream };
      case 'done':
        return { type: 'done', entryId: payload.entryId, exitCode: payload.exitCode, duration: payload.duration };
      case 'error':
        return { type: 'error', message: payload.message };
      default:
        return null;
    }
  } catch {
    return null;
  }
}

export function commandStreamEventsFromSseLines(lines: string[]): CommandStreamEvent[] {
  const events: CommandStreamEvent[] = [];
  let eventType = '';

  for (const line of lines) {
    const parsed = parseSseLine(line);
    if (parsed.kind === 'event') {
      eventType = parsed.eventType;
      continue;
    }

    if (parsed.kind !== 'data') {
      continue;
    }

    const event = commandStreamEventFromSse(eventType, parsed.data);
    if (event) {
      events.push(event);
    }
  }

  return events;
}

function handleCommandStreamEvent(
  event: CommandStreamEvent,
  result: StreamResult,
  opts: StreamCommandOptions,
): StreamResult {
  switch (event.type) {
    case 'output':
      opts.onOutput?.(event.line, event.stream);
      result.output.push({ text: event.line, stream: event.stream });
      return result;
    case 'done':
      opts.onDone?.(event.exitCode, event.duration);
      notifyIfHidden(opts.command, event.exitCode, event.duration);
      return { ...result, entryId: event.entryId, exitCode: event.exitCode, duration: event.duration };
    case 'error':
      opts.onError?.(event.message);
      return result;
  }
}

/**
 * Stream a command execution via SSE.
 * Calls onOutput/onDone/onError during streaming for live UI updates.
 * Returns collected output, entryId, exitCode, and duration on completion.
 */
export async function streamCommand(opts: StreamCommandOptions): Promise<StreamResult> {
  try {
    return await readCommandStream(opts);
  } finally {
    opts.onSettled?.();
  }
}

async function readCommandStream(opts: StreamCommandOptions): Promise<StreamResult> {
  ensureNotifPermission();
  let result: StreamResult = { exitCode: 0, duration: '0s', output: [] };

  const res = await fetchWithAuth('/api/command/run', {
    method: 'POST',
    headers: authHeaders(),
    body: JSON.stringify({
      command: opts.command,
      repo: opts.repo,
      ...(opts.tab && { tab: opts.tab }),
      ...(opts.source && { source: opts.source }),
    }),
  });

  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: 'Request failed' }));
    throw new Error(err.error || 'Request failed');
  }

  const reader = res.body?.getReader();
  if (!reader) throw new Error('No response body');

  const decoder = new TextDecoder();
  let buffer = '';

  while (true) {
    const { done, value } = await reader.read();
    if (done) break;

    const split = splitSseBuffer(buffer, decoder.decode(value, { stream: true }));
    buffer = split.remainder;

    for (const event of commandStreamEventsFromSseLines(split.lines)) {
      result = handleCommandStreamEvent(event, result, opts);
    }
  }

  return result;
}

/**
 * Helper to build common callbacks that append lines to output state. Reduces
 * boilerplate in consumers.
 *
 * Output lines are collected and appended once per animation frame: appending
 * copies the whole output and re-renders the pane, too much to do for each line
 * of a chatty command. A hidden tab gets no frames, so its lines wait until it is
 * shown or the command ends. Pass every callback to streamCommand: `onSettled`
 * appends what a broken stream left behind, ahead of the caller's own error line.
 */
export function buildStreamCallbacks(
  setOutput: (fn: (prev: OutputLine[]) => OutputLine[]) => void,
) {
  let waiting: OutputLine[] = [];
  let frame: number | undefined;

  const append = (...last: OutputLine[]) => {
    if (frame !== undefined) cancelAnimationFrame(frame);
    frame = undefined;
    const lines = [...waiting, ...last];
    waiting = [];
    if (lines.length > 0) setOutput(prev => [...prev, ...lines]);
  };

  return {
    onOutput: (text: string, stream: string) => {
      waiting.push({ text, stream });
      frame ??= requestAnimationFrame(() => append());
    },
    onDone: (exitCode: number, dur: string) => append(formatExitLine(exitCode, dur)),
    onError: (message: string) => append({ text: `Error: ${message}`, stream: 'stderr' }),
    onSettled: () => append(),
  };
}

/** Create a timestamp string for the current time (HH:MM:SS). */
export function nowTimestamp(): string {
  return new Date().toLocaleTimeString('en-US', { hour12: false });
}
