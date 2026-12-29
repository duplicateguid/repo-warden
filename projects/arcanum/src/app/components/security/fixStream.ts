import type { FixStatusHandlers } from '../../api/client';
import { api } from '../../api/client';
import { reconnectDelay } from '../../lib/backoff';

type StreamHandlers = Required<FixStatusHandlers>;

export interface FixStreamHandlers extends Pick<StreamHandlers, 'onStep'> {
  /**
   * The fix has ended. `stepKnown` is false when this connection never reported
   * a step, which the server leaves out for a fix that had already ended: the
   * last step seen, on an earlier connection, may then be out of date.
   */
  onDone: (data: Parameters<StreamHandlers['onDone']>[0], stepKnown: boolean) => void;
  /**
   * One line of output. The server replays the output from its first line on
   * every connection, so `replayed` is true for the line that starts it again.
   */
  onOutput: (line: string, replayed: boolean) => void;
  /** Something arrived, if only a heartbeat, so the connection works. */
  onAlive: () => void;
}

/**
 * Follows a running fix until it is done, reconnecting with backoff when the
 * stream breaks: the fix itself goes on in the daemon meanwhile. Returns a
 * function that stops following.
 */
export function followFixStream(repoId: string, handlers: FixStreamHandlers): () => void {
  let stopped = false;
  let attempt = 0;
  let retryTimer: ReturnType<typeof setTimeout> | undefined;
  let abort: () => void = () => {};

  const alive = () => {
    attempt = 0;
    handlers.onAlive();
  };

  const connect = () => {
    let firstLine = true;
    let stepKnown = false;
    abort = api.streamSecurityFixStatus(repoId, {
      onStep: (data) => {
        alive();
        stepKnown = true;
        handlers.onStep(data);
      },
      onOutput: (line) => {
        alive();
        handlers.onOutput(line, firstLine);
        firstLine = false;
      },
      onHeartbeat: alive,
      onDone: (data) => {
        stopped = true;
        handlers.onDone(data, stepKnown);
      },
      onError: () => {
        if (stopped) return;
        retryTimer = setTimeout(connect, reconnectDelay(attempt));
        attempt += 1;
      },
    });
  };

  connect();
  return () => {
    stopped = true;
    clearTimeout(retryTimer);
    abort();
  };
}
