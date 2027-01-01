import { useCallback, useEffect, useRef, useState } from 'react';
import { api, type InstructionProposalList } from '../../api/client';
import { errorMessage } from '../../lib/errorMessage';

export interface ProposalsState extends InstructionProposalList {
  /** Why the last read failed; the list then stays as it was. */
  error: string;
  reload: () => void;
  /** Forgets the notice of a deleted draft. */
  dismissDropped: (id: string) => void;
}

const NOTHING: InstructionProposalList = { proposals: [], undoLost: [], dropped: [] };

/** The listed proposals, read when first shown and on each return to the window. */
export function useProposals(): ProposalsState {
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

  const dismissDropped = useCallback(
    (id: string) => {
      api.dismissInstructionProposalNotice(id).then(reload, (err: unknown) => setError(errorMessage(err)));
    },
    [reload],
  );

  return { ...list, error, reload, dismissDropped };
}
