import { useCallback, useEffect, useRef, useState } from 'react';
import { api, type InstructionProposalDetail } from '../../api/client';
import { errorMessage } from '../../lib/errorMessage';

export type ProposalActionName = 'apply' | 'discard' | 'undo';

const ACTIONS: Record<ProposalActionName, (id: string) => Promise<InstructionProposalDetail>> = {
  apply: (id) => api.applyInstructionProposal(id),
  discard: (id) => api.discardInstructionProposal(id),
  undo: (id) => api.undoInstructionProposal(id),
};

export interface ProposalState {
  data: InstructionProposalDetail | null;
  /** Why the last read failed; there is no proposal then. */
  loadError: string;
  /** Why the last action failed. */
  actionError: string;
  /** The action under way, if any. */
  busy: ProposalActionName | null;
  act: (action: ProposalActionName) => void;
}

/**
 * One proposal, read when it is first shown and on each return to the window,
 * since the files it changes can be edited meanwhile. `onChanged` is called
 * after an action, also a failed one, which may have written something.
 */
export function useProposal(id: string, onChanged?: (action: ProposalActionName) => void): ProposalState {
  const [loaded, setLoaded] = useState<Pick<ProposalState, 'data' | 'loadError'>>({ data: null, loadError: '' });
  const [actionError, setActionError] = useState('');
  const [busy, setBusy] = useState<ProposalActionName | null>(null);
  // Only the answer to the latest read counts.
  const latest = useRef(0);
  const acting = useRef(false);

  const reload = useCallback(() => {
    if (acting.current) return;
    const read = ++latest.current;
    api.getInstructionProposal(id).then(
      (data) => read === latest.current && setLoaded({ data, loadError: '' }),
      (err: unknown) => read === latest.current && setLoaded({ data: null, loadError: errorMessage(err) }),
    );
  }, [id]);

  useEffect(() => {
    reload();
    window.addEventListener('focus', reload);
    return () => window.removeEventListener('focus', reload);
  }, [reload]);

  const act = useCallback(
    (action: ProposalActionName) => {
      if (acting.current) return;
      acting.current = true;
      latest.current++;
      setBusy(action);
      setActionError('');
      const settle = () => {
        acting.current = false;
        setBusy(null);
        onChanged?.(action);
      };
      ACTIONS[action](id).then(
        (data) => {
          setLoaded({ data, loadError: '' });
          settle();
        },
        (err: unknown) => {
          setActionError(errorMessage(err));
          settle();
          reload();
        },
      );
    },
    [id, onChanged, reload],
  );

  return { ...loaded, actionError, busy, act };
}
