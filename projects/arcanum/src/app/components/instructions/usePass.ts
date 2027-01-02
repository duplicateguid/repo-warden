import { useCallback, useEffect, useRef, useState } from 'react';
import { api, type InstructionPass, type InstructionPassResponse } from '../../api/client';
import { useVisibleInterval } from '../../hooks/useVisibleInterval';
import { errorMessage } from '../../lib/errorMessage';

export const PASS_POLL_MS = 1000;

export interface PassState {
  /**
   * The pass to show: the one that runs, or one that did not succeed and was
   * not dismissed. A succeeded one is shown as its proposal.
   */
  pass: InstructionPass | null;
  running: boolean;
  /** Why reading or stopping the pass failed. */
  error: string;
  /** Starts the pass that shortens the file; rejects with the server's reason. */
  start: (fileId: string) => Promise<void>;
  cancel: () => void;
  dismiss: () => void;
}

/**
 * The one agent pass of the daemon, read when first shown and on each return to
 * the window, and followed while it runs. `onEnded` is called once when a pass
 * that was seen running has ended, with that pass unless another is there by then.
 */
export function usePass(onEnded: (pass?: InstructionPass) => void): PassState {
  const [current, setCurrent] = useState<InstructionPass | null>(null);
  const [dismissed, setDismissed] = useState('');
  const [error, setError] = useState('');
  // Only the answer to the latest request counts.
  const latest = useRef(0);
  const watched = useRef('');

  const follow = useCallback(
    ({ pass }: InstructionPassResponse) => {
      setCurrent(pass ?? null);
      setError('');
      const running = pass?.status === 'running' ? pass.id : '';
      const before = watched.current;
      watched.current = running;
      if (before !== '' && before !== running) onEnded(pass?.id === before ? pass : undefined);
    },
    [onEnded],
  );

  const ask = useCallback(
    (request: () => Promise<InstructionPassResponse>) => {
      const mine = ++latest.current;
      return request().then((response) => {
        if (mine === latest.current) follow(response);
      });
    },
    [follow],
  );

  const read = useCallback(() => {
    ask(() => api.getInstructionPass()).catch((err: unknown) => setError(errorMessage(err)));
  }, [ask]);

  useEffect(() => {
    read();
    window.addEventListener('focus', read);
    return () => window.removeEventListener('focus', read);
  }, [read]);

  const running = current?.status === 'running';
  useVisibleInterval(read, PASS_POLL_MS, running);

  const start = useCallback(
    (fileId: string) => {
      setDismissed('');
      return ask(() => api.startInstructionPass(fileId));
    },
    [ask],
  );
  const cancel = useCallback(() => {
    ask(() => api.cancelInstructionPass()).catch((err: unknown) => {
      setError(errorMessage(err));
      read();
    });
  }, [ask, read]);
  const dismiss = useCallback(() => setDismissed(current?.id ?? ''), [current]);

  const shown = current && current.id !== dismissed && current.status !== 'succeeded' ? current : null;
  return { pass: shown, running, error, start, cancel, dismiss };
}
