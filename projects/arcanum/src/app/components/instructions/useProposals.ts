import { useCallback, useEffect, useRef, useState } from 'react';
import { api, type InstructionProposalList } from '../../api/client';
import { useVisibleInterval } from '../../hooks/useVisibleInterval';
import { errorMessage } from '../../lib/errorMessage';

export interface ProposalsState extends InstructionProposalList {
  /** Why the last read failed; the list then stays as it was. */
  error: string;
  reload: () => void;
  /** Forgets the notice of a deleted draft. */
  dismissDropped: (id: string) => void;
}

const NOTHING: InstructionProposalList = { proposals: [], undoLost: [], dropped: [], agentRepoIds: [] };

/** No event says that an agent session started or ended, in this window or another. */
export const AGENT_POLL_MS = 2000;

/**
 * The listed proposals, read when first shown and on each return to the window,
 * and again and again while an agent session is open: `watched`, here, or as the
 * list says.
 */
export function useProposals(watched = false): ProposalsState {
  const [list, setList] = useState(NOTHING);
  const [error, setError] = useState('');
  // Only the answer to the latest read counts.
  const latest = useRef(0);

  const reload = useCallback(() => {
    const read = ++latest.current;
    api.listInstructionProposals().then(
      (next) => {
        if (read !== latest.current) return;
        setList(next);
        setError('');
      },
      (err: unknown) => {
        if (read === latest.current) setError(errorMessage(err));
      },
    );
  }, []);

  useEffect(() => {
    reload();
    window.addEventListener('focus', reload);
    return () => window.removeEventListener('focus', reload);
  }, [reload]);

  useVisibleInterval(reload, AGENT_POLL_MS, watched || list.agentRepoIds.length > 0);

  const dismissDropped = useCallback(
    (id: string) => {
      api.dismissInstructionProposalNotice(id).then(reload, (err: unknown) => setError(errorMessage(err)));
    },
    [reload],
  );

  return { ...list, error, reload, dismissDropped };
}
