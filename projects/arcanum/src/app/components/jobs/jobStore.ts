/**
 * The jobs and the job runtime, read once for everything that shows them. While
 * a job is unfinished and the page is visible, the list is read again every
 * JOBS_POLL_MS, since no event says that a job started or changed step. No two
 * reads of the list run at once, and none repeats while nothing is unfinished.
 */
import { useCallback, useSyncExternalStore } from 'react';
import { api, type Job, type JobRuntime } from '../../api/client';
import { useLiveRefresh } from '../../hooks/useLiveRefresh';
import { documentVisible } from '../../hooks/useVisibleInterval';
import { errorMessage } from '../../lib/errorMessage';
import { NOTIFICATION_COMMAND_COMPLETE, NOTIFICATION_JOB_ENDED } from '../../api/generated/notificationValues';
import { isUnfinished } from './jobModel';

export const JOBS_POLL_MS = 3000;
export const JOBS_LOAD_FAILED = 'Failed to load jobs';
const END_EVENTS = [NOTIFICATION_JOB_ENDED, NOTIFICATION_COMMAND_COMPLETE];
const END_EVENT_DEBOUNCE_MS = 200;

export interface JobsSnapshot {
  /** Newest first. */
  jobs: ReadonlyArray<Job>;
  /** Null until it has been read. */
  runtime: JobRuntime | null;
  /** True once the list has been read, or failed to be. */
  loaded: boolean;
  /** Why the last read of the list failed; empty when it succeeded. */
  error: string;
}

const EMPTY: JobsSnapshot = { jobs: [], runtime: null, loaded: false, error: '' };

let snapshot = EMPTY;
const listeners = new Set<() => void>();
let timer: ReturnType<typeof setTimeout> | undefined;
let reading: Promise<void> | null = null;
let again = false;

function publish(change: Partial<JobsSnapshot>): void {
  snapshot = { ...snapshot, ...change };
  for (const listener of listeners) listener();
}

function schedule(): void {
  clearTimeout(timer);
  if (listeners.size === 0 || !documentVisible() || !snapshot.jobs.some(isUnfinished)) return;
  timer = setTimeout(() => void refreshJobs(), JOBS_POLL_MS);
}

async function readList(): Promise<void> {
  do {
    again = false;
    try {
      const { jobs } = await api.listJobs();
      publish({ jobs, loaded: true, error: '' });
    } catch (err) {
      publish({ loaded: true, error: errorMessage(err, JOBS_LOAD_FAILED) });
    }
  } while (again);
  reading = null;
  schedule();
}

/**
 * Reads the list now. Call it after this page starts or cancels a job. Asked
 * while a read is under way, one more follows it.
 */
export function refreshJobs(): Promise<void> {
  if (reading) {
    again = true;
    return reading;
  }
  clearTimeout(timer);
  reading = readList();
  return reading;
}

/** Reads what runs jobs. A failure leaves what was read before. */
export async function refreshJobRuntime(): Promise<void> {
  try {
    publish({ runtime: await api.getJobRuntime() });
  } catch {
    // Without an answer the jobs stay hidden, or as they were.
  }
}

function onVisibility(): void {
  if (!documentVisible()) {
    clearTimeout(timer);
    return;
  }
  void refreshJobRuntime();
  void refreshJobs();
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  if (listeners.size === 1) {
    document.addEventListener('visibilitychange', onVisibility);
    void refreshJobRuntime();
    void refreshJobs();
  }
  return () => {
    listeners.delete(listener);
    if (listeners.size > 0) return;
    document.removeEventListener('visibilitychange', onVisibility);
    clearTimeout(timer);
    snapshot = EMPTY;
  };
}

const getSnapshot = () => snapshot;

/** The jobs, kept up to date for as long as something uses them. */
export function useJobs(): JobsSnapshot {
  const onEnd = useCallback(() => void refreshJobs(), []);
  useLiveRefresh(END_EVENTS, onEnd, { debounceMs: END_EVENT_DEBOUNCE_MS });
  return useSyncExternalStore(subscribe, getSnapshot);
}
