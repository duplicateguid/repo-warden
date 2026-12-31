import { useCallback, useEffect, useState } from 'react';
import { streamJobOutput, type JobOutputLine } from '../../api/client';
import { reconnectDelay } from '../../lib/backoff';
import { refreshJobs } from './jobStore';

/** How many lines of a job's output the page holds; the newest are kept. */
export const MAX_OUTPUT_LINES = 5000;

export interface JobOutput {
  lines: ReadonlyArray<JobOutputLine>;
  /** True once lines were let go to stay within MAX_OUTPUT_LINES. */
  truncated: boolean;
  /** True once the job has ended and all of its output is here. */
  ended: boolean;
  /** Why the server cannot give the output; empty while it can. */
  error: string;
  retry: () => void;
}

interface Received {
  lines: JobOutputLine[];
  truncated: boolean;
  ended: boolean;
  error: string;
}

const NOTHING: Received = { lines: [], truncated: false, ended: false, error: '' };

function append(shown: Received, lines: JobOutputLine[]): Received {
  const all = [...shown.lines, ...lines];
  const dropped = all.length - MAX_OUTPUT_LINES;
  if (dropped <= 0) return { ...shown, lines: all };
  return { ...shown, lines: all.slice(dropped), truncated: true };
}

/**
 * Follows the output of a job from its start, which is how a reload picks it up,
 * and reconnects from the last offset when the stream is cut off.
 */
export function useJobOutput(id: string): JobOutput {
  const [state, setState] = useState<Received>(NOTHING);
  const [attemptKey, setAttemptKey] = useState(0);

  useEffect(() => {
    let offset = 0;
    let failures = 0;
    let close = () => {};
    let timer: ReturnType<typeof setTimeout> | undefined;
    const alive = () => {
      failures = 0;
    };
    const connect = () => {
      close = streamJobOutput(id, offset, {
        onLines: (lines) => {
          alive();
          offset = lines[lines.length - 1].offset;
          setState((shown) => append(shown, lines));
        },
        onHeartbeat: alive,
        onDone: () => {
          setState((shown) => ({ ...shown, ended: true }));
          void refreshJobs();
        },
        onError: (error) => setState((shown) => ({ ...shown, error })),
        onCut: () => {
          timer = setTimeout(connect, reconnectDelay(failures++));
        },
      });
    };
    setState(NOTHING);
    connect();
    return () => {
      clearTimeout(timer);
      close();
    };
  }, [id, attemptKey]);

  const retry = useCallback(() => setAttemptKey((key) => key + 1), []);
  return { ...state, retry };
}
