import { useCallback, useEffect, useRef, useState } from 'react';
import { toast } from 'sonner';
import { api, type InstructionFinding, type InstructionFindingKind, type InstructionsReport } from '../../api/client';
import { useVisibleInterval } from '../../hooks/useVisibleInterval';
import { errorMessage } from '../../lib/errorMessage';

/**
 * No event announces a report built after a repository scan, so the page reads
 * it again from time to time.
 */
export const INSTRUCTIONS_RELOAD_MS = 30_000;
const LOAD_FAILED = 'Failed to load instruction files';
export const REFRESH_FAILED = 'Failed to refresh instruction files';

/** What a finding filter presenter renders from and calls back into. */
export interface InstructionKindFilterProps {
  findings: ReadonlyArray<InstructionFinding>;
  selected: InstructionFindingKind | null;
  onSelect: (kind: InstructionFindingKind | null) => void;
  /** Greys every option, with no counts: there is nothing to read. */
  unavailable?: boolean;
}

export interface InstructionsState {
  /** The newest report received; a failed load keeps it. */
  data: InstructionsReport | null;
  /** True until the first load has succeeded or failed. */
  loading: boolean;
  /** Why the last load failed; empty when it succeeded. */
  error: string;
  /** True while the server is reading the files again. */
  refreshing: boolean;
  /** Fetches the last report again. */
  reload: () => void;
  /** Has the server read the files again. */
  refresh: () => Promise<void>;
}

/**
 * A slow answer must not replace a report that was checked later than it, as a
 * reload during a refresh would.
 */
const newer = (shown: InstructionsReport | null, next: InstructionsReport) =>
  shown && Date.parse(shown.checkedAt) >= Date.parse(next.checkedAt) ? shown : next;

/** The instruction files of every tool and repository, and what is wrong with them. */
export function useInstructions(): InstructionsState {
  const [data, setData] = useState<InstructionsReport | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [refreshing, setRefreshing] = useState(false);
  // The first report can take long to build; reloads do not pile up behind it.
  const reading = useRef(false);

  const publish = useCallback((report: InstructionsReport) => {
    setData((shown) => newer(shown, report));
    setError('');
  }, []);

  const load = useCallback(async () => {
    if (reading.current) return;
    reading.current = true;
    try {
      publish(await api.getInstructions());
    } catch (err) {
      setError(errorMessage(err, LOAD_FAILED));
    }
    reading.current = false;
    setLoading(false);
  }, [publish]);

  const reload = useCallback(() => void load(), [load]);

  const refresh = useCallback(async () => {
    setRefreshing(true);
    try {
      publish(await api.refreshInstructions());
    } catch (err) {
      toast.error(`${REFRESH_FAILED}: ${errorMessage(err, String(err))}`);
    }
    setRefreshing(false);
  }, [publish]);

  useEffect(reload, [reload]);
  useVisibleInterval(reload, INSTRUCTIONS_RELOAD_MS);

  return { data, loading, error, refreshing, reload, refresh };
}
