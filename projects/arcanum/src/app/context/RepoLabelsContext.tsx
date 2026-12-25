import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { api, type RepoLabel } from '../api/client';
import { EMPTY_LABEL } from '../lib/repoLabel';

export interface RepoLabels {
  /** Stored labels by repo id; a repo with no entry has no stored label. */
  labels: Record<string, RepoLabel>;
  /** Repo ids with an AI suggestion in flight. */
  suggesting: ReadonlySet<string>;
  /** Save or clear parts of a repo's label. Rejects when the save fails. */
  update: (repoId: string, patch: Partial<RepoLabel>) => Promise<RepoLabel>;
  /** Ask the AI CLI for a suggestion and store it. Rejects when it fails. */
  suggest: (repoId: string) => Promise<RepoLabel>;
}

const NOOP_LABELS: RepoLabels = {
  labels: {},
  suggesting: new Set(),
  update: async () => EMPTY_LABEL,
  suggest: async () => EMPTY_LABEL,
};

const RepoLabelsContext = createContext<RepoLabels>(NOOP_LABELS);

function withoutId(ids: ReadonlySet<string>, repoId: string): Set<string> {
  const next = new Set(ids);
  next.delete(repoId);
  return next;
}

/**
 * Holds every repository's card label so the cards, the repo detail pane and
 * Settings all agree, and a label saved in one shows up in the others at once.
 */
export function RepoLabelsProvider({ children }: Readonly<{ children: ReactNode }>) {
  const [labels, setLabels] = useState<Record<string, RepoLabel>>({});
  const [suggesting, setSuggesting] = useState<ReadonlySet<string>>(() => new Set());

  useEffect(() => {
    let live = true;
    api.getRepoLabels()
      .then((loaded) => { if (live) setLabels(loaded); })
      .catch(() => { /* cards fall back to the state title */ });
    return () => { live = false; };
  }, []);

  const store = useCallback((repoId: string, label: RepoLabel) => {
    setLabels((prev) => ({ ...prev, [repoId]: label }));
    return label;
  }, []);

  const update = useCallback(
    async (repoId: string, patch: Partial<RepoLabel>) => store(repoId, await api.updateRepoLabel(repoId, patch)),
    [store],
  );

  const suggest = useCallback(async (repoId: string) => {
    setSuggesting((prev) => new Set(prev).add(repoId));
    try {
      return store(repoId, await api.suggestRepoLabel(repoId));
    } finally {
      setSuggesting((prev) => withoutId(prev, repoId));
    }
  }, [store]);

  const value = useMemo<RepoLabels>(() => ({ labels, suggesting, update, suggest }), [labels, suggesting, update, suggest]);

  return <RepoLabelsContext.Provider value={value}>{children}</RepoLabelsContext.Provider>;
}

export function useRepoLabels(): RepoLabels {
  return useContext(RepoLabelsContext);
}
