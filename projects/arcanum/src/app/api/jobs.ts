import { authHeaders, fetchWithAuth, HTTP_UNAUTHORIZED } from '../lib/authToken';
import { API_BASE, ApiError, request } from './request';
import { isSSEHeartbeat, parseSSEFrame } from './security';
import type { Job, JobOutputLine, JobRuntime, JobsResponse } from './types/jobs';

const JOBS_PATH = '/jobs';
const jobPath = (id: string) => `${JOBS_PATH}/${encodeURIComponent(id)}`;
const FRAME_END = '\n\n';

export const jobsApi = {
  /** The unfinished jobs and those that ended lately, newest first: of one repository, or all. */
  listJobs(repoId?: string): Promise<JobsResponse> {
    return request<JobsResponse>(repoId ? `${JOBS_PATH}?repo=${encodeURIComponent(repoId)}` : JOBS_PATH);
  },

  getJobRuntime(): Promise<JobRuntime> {
    return request<JobRuntime>(`${JOBS_PATH}/runtime`);
  },

  /** Ends a job, and answers with it as it ended. */
  cancelJob(id: string): Promise<Job> {
    return request<Job>(`${jobPath(id)}/cancel`, { method: 'POST' });
  },

  /** Dismisses a job that has ended, with its output. */
  deleteJob(id: string): Promise<void> {
    return request<void>(jobPath(id), { method: 'DELETE' });
  },

  /**
   * Opens the event stream of what a job prints, from a byte offset on. A stream
   * that ends with neither a `done` nor an `error` event was cut off: open it
   * again from the last offset.
   */
  async openJobOutput(id: string, from: number, signal?: AbortSignal): Promise<Response> {
    const res = await fetchWithAuth(`${API_BASE}${jobPath(id)}/output?from=${from}`, {
      headers: authHeaders(),
      signal,
    });
    if (res.ok) return res;
    const body = await res.json().catch(() => ({}));
    throw new ApiError(res.status, body.error || res.statusText);
  },
};

export interface JobOutputHandlers {
  /** The lines of one piece of the stream, never empty. */
  onLines: (lines: JobOutputLine[]) => void;
  /** The job has ended and all of its output has been passed on. */
  onDone: (job: Job) => void;
  /** The server cannot give the output. */
  onError: (message: string) => void;
  /** The stream ended without saying how: ask again from the last offset. */
  onCut: () => void;
  /** The stream is quiet and still there. */
  onHeartbeat?: () => void;
}

/** What one frame of the stream says. */
type Frame =
  | { type: 'output'; line: JobOutputLine }
  | { type: 'done'; job: Job }
  | { type: 'error'; message: string }
  | { type: 'heartbeat' }
  | null;

/** A frame, or null for one that is not of this stream or cannot be read. */
function readFrame(block: string): Frame {
  if (isSSEHeartbeat(block)) return { type: 'heartbeat' };
  const { event, data } = parseSSEFrame(block);
  try {
    const parsed = JSON.parse(data);
    if (event === 'output') return { type: 'output', line: parsed as JobOutputLine };
    if (event === 'done') return { type: 'done', job: parsed as Job };
    if (event === 'error') return { type: 'error', message: (parsed as { message: string }).message };
  } catch {
    return null;
  }
  return null;
}

/** Passes on the frames of one piece; true once the stream has had its last. */
function dispatch(blocks: string[], handlers: JobOutputHandlers): boolean {
  const lines: JobOutputLine[] = [];
  const flush = () => {
    if (lines.length > 0) handlers.onLines(lines.splice(0));
  };
  for (const block of blocks) {
    const frame = readFrame(block);
    if (frame?.type === 'output') {
      lines.push(frame.line);
    } else if (frame?.type === 'heartbeat') {
      handlers.onHeartbeat?.();
    } else if (frame) {
      flush();
      if (frame.type === 'done') handlers.onDone(frame.job);
      else handlers.onError(frame.message);
      return true;
    }
  }
  flush();
  return false;
}

/** Reads the body to its end; true if the stream said that it was over. */
async function readStream(body: ReadableStream<Uint8Array>, handlers: JobOutputHandlers): Promise<boolean> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  for (;;) {
    const { done, value } = await reader.read();
    if (done) return false;
    buffer += decoder.decode(value, { stream: true });
    const blocks = buffer.split(FRAME_END);
    buffer = blocks.pop() ?? '';
    if (dispatch(blocks, handlers)) return true;
  }
}

async function follow(id: string, from: number, signal: AbortSignal, handlers: JobOutputHandlers): Promise<void> {
  let res: Response;
  try {
    res = await jobsApi.openJobOutput(id, from, signal);
  } catch (err) {
    // A daemon that restarted has a new token, which the next attempt may get.
    if (!(err instanceof ApiError) || err.status === HTTP_UNAUTHORIZED) throw err;
    handlers.onError(err.message);
    return;
  }
  const finished = res.body ? await readStream(res.body, handlers) : false;
  if (!finished && !signal.aborted) handlers.onCut();
}

/**
 * Follows what a job prints, from a byte offset on. Returns a function that
 * closes the stream, after which no handler is called.
 */
export function streamJobOutput(id: string, from: number, handlers: JobOutputHandlers): () => void {
  const controller = new AbortController();
  follow(id, from, controller.signal, handlers).catch(() => {
    if (!controller.signal.aborted) handlers.onCut();
  });
  return () => controller.abort();
}
