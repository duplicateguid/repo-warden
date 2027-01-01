import { useCallback, useEffect, useRef, useState } from 'react';
import { api, ApiError, type InstructionProposalDetail } from '../../api/client';
import { errorMessage } from '../../lib/errorMessage';
import { isPreview } from './proposalText';

export type ProposalActionName = 'apply' | 'discard' | 'undo';

const ACTIONS: Record<ProposalActionName, (id: string) => Promise<InstructionProposalDetail | void>> = {
  apply: (id) => api.applyInstructionProposal(id),
  discard: (id) => api.discardInstructionProposal(id),
  undo: (id) => api.undoInstructionProposal(id),
};

const NOT_FOUND = 404;

type Loaded = Pick<ProposalState, 'data' | 'loadError'>;

/**
 * After a read that failed. An open proposal that is gone was deleted because
 * its files changed or another took its place: what it was is still shown, out
 * of date, so that it can be made again.
 */
function afterFailedRead({ data }: Loaded, err: unknown): Loaded {
  const gone = err instanceof ApiError && err.status === NOT_FOUND;
  if (gone && data?.status === 'open') return { data: { ...data, stale: true }, loadError: '' };
  return { data: null, loadError: errorMessage(err) };
}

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
 * after an action, also a failed one, which may have written something, and
 * `onDone` after one that worked, with the proposal as it is then, if there
 * still is one.
 */
export function useProposal(
  id: string,
  onChanged?: (action: ProposalActionName) => void,
  onDone?: (action: ProposalActionName, id: string, after?: InstructionProposalDetail) => void,
): ProposalState {
  const [loaded, setLoaded] = useState<Loaded>({ data: null, loadError: '' });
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
      (err: unknown) => read === latest.current && setLoaded((before) => afterFailedRead(before, err)),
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
          setLoaded({ data: data ?? null, loadError: '' });
          settle();
          onDone?.(action, id, data ?? undefined);
        },
        (err: unknown) => {
          setActionError(errorMessage(err));
          settle();
          reload();
        },
      );
    },
    [id, onChanged, onDone, reload],
  );

  return { ...loaded, actionError, busy, act };
}

/**
 * Deletes the preview of a fix once its diff is no longer the one that is open.
 * The dialog says with the returned function which preview it shows, or '' while
 * that is not to be deleted.
 */
export function useClosedPreview(proposalId: string | null): (previewId: string) => void {
  const shown = useRef('');
  useEffect(() => {
    const left = shown.current;
    if (!left || left === proposalId) return;
    shown.current = '';
    // One that is gone already, or was approved meanwhile, needs nothing.
    api.discardInstructionProposal(left).catch(() => undefined);
  }, [proposalId]);
  return useCallback((previewId: string) => {
    shown.current = previewId;
  }, []);
}

/** The id to give to `useClosedPreview`, or null before the proposal is read. */
export const previewShown = ({ data, busy }: ProposalState): string | null =>
  data && (isPreview(data) && busy === null ? data.id : '');
