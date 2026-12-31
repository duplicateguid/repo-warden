import { type OutputLine, formatExitLine, formatTime } from './session-output';
import { authHeaders, fetchWithAuth } from './authToken';
import { ApiError, api, type Job } from '../api/client';

/** What is told of a command while it runs. */
export interface StreamCallbacks {
  /** The command was started as a job; not called for one that is picked up later. */
  onJob?: () => void;
  onOutput?: (text: string, stream: string) => void;
  onDone?: (exitCode: number, duration: string) => void;
  onError?: (message: string) => void;
  /** Called last, once, however the command or its stream ended, and before the promise settles. */
  onSettled?: () => void;
}

export interface StreamCommandOptions extends StreamCallbacks {
  command: string;
  repo: string;
  tab?: string;
  source?: string;
}

export interface FollowCommandOptions extends StreamCallbacks {
  /** The job that runs the command. */
  job: Pick<Job, 'id' | 'label'>;
  signal?: AbortSignal;
}

export interface StreamResult {
  /** ID of the session entry the server recorded; absent if the command never ran to an end. */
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
  | { type: 'job'; jobId: string }
  | { type: 'output'; line: string; stream: string; offset?: number }
  | { type: 'done'; entryId?: string; exitCode: number; duration: string }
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

/** What the server reports for a command that did not end by itself. */
const EXIT_CODE_STOPPED = -1;

/** The end of a command as the stream of its job tells it, in the form of the command's own stream. */
function doneEventOfJob(job: Job): CommandStreamEvent {
  const ran = job.startedAt && job.finishedAt ? Date.parse(job.finishedAt) - Date.parse(job.startedAt) : 0;
  return {
    type: 'done',
    // A command that never started is not in the history.
    entryId: job.startedAt ? job.id : undefined,
    exitCode: job.exitCode ?? EXIT_CODE_STOPPED,
    duration: `${(ran / 1000).toFixed(1)}s`,
  };
}

const isJob = (data: unknown): data is Job => typeof data === 'object' && data !== null && 'state' in data;

export function commandStreamEventFromSse(eventType: string, data: unknown): CommandStreamEvent | null {
  try {
    if (eventType === 'done' && isJob(data)) return doneEventOfJob(data);
    const payload = data as { id: string; line: string; stream?: string; offset?: number; entryId: string; exitCode: number; duration: string; message: string };
    switch (eventType) {
      case 'job':
        return { type: 'job', jobId: payload.id };
      case 'output':
        return { type: 'output', line: payload.line, stream: payload.stream ?? 'stdout', offset: payload.offset };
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

/** A command being followed, over as many streams as that takes. */
interface FollowedCommand {
  command: string;
  callbacks: StreamCallbacks;
  result: StreamResult;
  /** The job that runs the command; without one, the command ends with its stream. */
  jobId?: string;
  /** How much of the job's output has arrived. */
  offset: number;
  /** A `done` or an `error` event has arrived. */
  ended: boolean;
}

function followedCommand(command: string, callbacks: StreamCallbacks, jobId?: string): FollowedCommand {
  return { command, callbacks, jobId, offset: 0, ended: false, result: { exitCode: 0, duration: '0s', output: [] } };
}

function handleCommandStreamEvent(event: CommandStreamEvent, followed: FollowedCommand): void {
  const { callbacks, result } = followed;
  switch (event.type) {
    case 'job':
      followed.jobId = event.jobId;
      callbacks.onJob?.();
      return;
    case 'output':
      callbacks.onOutput?.(event.line, event.stream);
      result.output.push({ text: event.line, stream: event.stream });
      followed.offset = event.offset ?? followed.offset;
      return;
    case 'done':
      followed.ended = true;
      callbacks.onDone?.(event.exitCode, event.duration);
      notifyIfHidden(followed.command, event.exitCode, event.duration);
      if (event.entryId) result.entryId = event.entryId;
      result.exitCode = event.exitCode;
      result.duration = event.duration;
      return;
    case 'error':
      followed.ended = true;
      callbacks.onError?.(event.message);
  }
}

/**
 * Stream a command execution via SSE.
 * Calls onOutput/onDone/onError during streaming for live UI updates.
 * Returns collected output, entryId, exitCode, and duration on completion.
 *
 * A command that the server runs as a job goes on when its stream is cut off, as
 * by a restart of the daemon. It is then picked up again where it was.
 */
export async function streamCommand(opts: StreamCommandOptions): Promise<StreamResult> {
  try {
    return await readCommandStream(opts);
  } finally {
    opts.onSettled?.();
  }
}

/**
 * Streams a command that already runs as a job, from the start of its output,
 * with the callbacks and the result of streamCommand.
 */
export async function followCommand(opts: FollowCommandOptions): Promise<StreamResult> {
  const followed = followedCommand(opts.job.label, opts, opts.job.id);
  try {
    await followJob(followed, opts.job.id, opts.signal);
    return followed.result;
  } finally {
    opts.onSettled?.();
  }
}

async function readCommandStream(opts: StreamCommandOptions): Promise<StreamResult> {
  ensureNotifPermission();
  const followed = followedCommand(opts.command, opts);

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

  try {
    await readEvents(res, followed);
  } catch (err) {
    if (!followed.jobId) throw err;
  }
  if (followed.jobId && !followed.ended) {
    await pause(RECONNECT_BASE_MS);
    await followJob(followed, followed.jobId);
  }
  return followed.result;
}

/** Handles the events of one stream until it ends. */
async function readEvents(res: Response, followed: FollowedCommand): Promise<void> {
  const reader = res.body?.getReader();
  if (!reader) throw new Error('No response body');

  const decoder = new TextDecoder();
  let buffer = '';

  while (true) {
    const { done, value } = await reader.read();
    if (done) return;

    const { lines, remainder } = splitSseBuffer(buffer, decoder.decode(value, { stream: true }));
    // An event whose data has not arrived yet waits for it.
    const cut = lines.at(-1)?.startsWith('event: ') ? lines.pop() : undefined;
    buffer = cut === undefined ? remainder : `${cut}\n${remainder}`;

    for (const event of commandStreamEventsFromSseLines(lines)) handleCommandStreamEvent(event, followed);
  }
}

/** Wait before a cut stream is opened again; each failure to do so doubles it. */
const RECONNECT_BASE_MS = 1_000;
const RECONNECT_MAX_MS = 10_000;
/** Failures in a row, about two minutes of them, after which the command is given up on. */
const RECONNECT_ATTEMPTS = 15;
const SERVER_ERROR_STATUS = 500;
/** A daemon that restarted has a new token, which the next attempt may get. */
const UNAUTHORIZED_STATUS = 401;

/** Reads the output of a job, over as many streams as it takes, until the job ends. */
async function followJob(followed: FollowedCommand, jobId: string, signal?: AbortSignal): Promise<void> {
  let failures = 0;
  while (true) {
    try {
      const res = await api.openJobOutput(jobId, followed.offset, signal);
      failures = 0;
      await readEvents(res, followed);
    } catch (err) {
      failures += 1;
      const refused = err instanceof ApiError && err.status < SERVER_ERROR_STATUS && err.status !== UNAUTHORIZED_STATUS;
      if (refused || signal?.aborted) throw err;
      if (failures >= RECONNECT_ATTEMPTS) {
        throw new Error('Lost the connection to the command, which may still be running', { cause: err });
      }
    }
    if (followed.ended) return;
    await pause(Math.min(RECONNECT_BASE_MS * 2 ** failures, RECONNECT_MAX_MS), signal);
  }
}

/** Waits, at most until `signal` is aborted. */
function pause(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const timer = setTimeout(resolve, ms);
    signal?.addEventListener('abort', () => {
      clearTimeout(timer);
      resolve();
    }, { once: true });
  });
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

/** The line that shows a command that was started earlier and is picked up again. */
export function resumedCommandLine(job: Job): OutputLine {
  return { text: `$ ${job.label}`, stream: 'command', timestamp: formatTime(job.startedAt ?? job.createdAt) };
}

/** Create a timestamp string for the current time (HH:MM:SS). */
export function nowTimestamp(): string {
  return new Date().toLocaleTimeString('en-US', { hour12: false });
}
