import { authHeaders, fetchWithAuth } from '../lib/authToken';
import { API_BASE, request } from './request';
import { isSSEHeartbeat, parseSSEFrame } from './security';
import type { Job, JobOutputLine, JobRuntime, JobsResponse } from './types/jobs';

const JOBS_PATH = '/jobs';
const jobPath = (id: string) => `${JOBS_PATH}/${encodeURIComponent(id)}`;
const FRAME_END = '\n\n';

export const jobsApi = {
  /** The unfinished jobs and those that ended lately, newest first. */
  listJobs(): Promise<JobsResponse> {
    return request<JobsResponse>(JOBS_PATH);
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

async function refusal(res: Response): Promise<string> {
  const body = await res.json().catch(() => ({}));
  return body.error || res.statusText;
}

async function follow(url: string, signal: AbortSignal, handlers: JobOutputHandlers): Promise<void> {
  const res = await fetchWithAuth(url, { headers: authHeaders(), signal });
  if (!res.ok) {
    handlers.onError(await refusal(res));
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
  const url = `${API_BASE}${jobPath(id)}/output?from=${from}`;
  follow(url, controller.signal, handlers).catch(() => {
    if (!controller.signal.aborted) handlers.onCut();
  });
  return () => controller.abort();
}
