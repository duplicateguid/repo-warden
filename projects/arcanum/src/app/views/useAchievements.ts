import { useCallback, useEffect, useRef, useState } from 'react';
import { api, type GolemAchievement } from '../api/client';

const LOAD_FAILED = 'Could not read the achievements.';
const NONE: ReadonlyArray<GolemAchievement> = [];

/**
 * Everything an achievements presenter draws from. The presenter fetches
 * nothing; choosing the repository and the window is the view's.
 */
export interface AchievementListProps {
  achievements: ReadonlyArray<GolemAchievement>;
  /** The id of the badge picked, as the address names it; it may name none. */
  selected: string | null;
  onSelect: (id: string | null) => void;
  /** A repository's tab has less room than the destination. */
  compact?: boolean;
}

export interface AchievementsState {
  achievements: ReadonlyArray<GolemAchievement>;
  /** False when golem has saved nothing for the repository. */
  available: boolean;
  /** False when Arcanum worked the achievements out itself, without golem's stats plugin. */
  fromGolem: boolean;
  loading: boolean;
  /** Why the last load failed; empty when it succeeded. */
  error: string;
  reload: () => void;
}

interface Loaded {
  /** The repository and window the answer is for. */
  key: string;
  achievements: ReadonlyArray<GolemAchievement>;
  available: boolean;
  fromGolem: boolean;
  error: string;
}

/**
 * The achievements of one repository over the last `days` days (0 is all
 * time). They come with the golem stats today; a later source only has to keep
 * the shape of {@link AchievementsState}.
 */
export function useAchievements(repoId: string | null, days: number): AchievementsState {
  const [loaded, setLoaded] = useState<Loaded | null>(null);
  // Only the newest request may publish, so a slow one cannot undo a later one.
  const latest = useRef(0);
  const key = `${repoId ?? ''}:${days}`;

  const load = useCallback(async () => {
    const request = ++latest.current;
    if (!repoId) return;
    const answer: Loaded = { key, achievements: NONE, available: false, fromGolem: false, error: '' };
    try {
      const stats = await api.getGolemStats(repoId, days);
      answer.achievements = stats.summary.achievements;
      answer.available = stats.available;
      answer.fromGolem = stats.golem !== undefined;
    } catch {
      answer.error = LOAD_FAILED;
    }
    if (request === latest.current) setLoaded(answer);
  }, [repoId, days, key]);

  const reload = useCallback(() => { void load(); }, [load]);
  useEffect(reload, [reload]);

  // An answer for another repository or window is not shown.
  const current = loaded?.key === key ? loaded : null;
  return {
    achievements: current?.achievements ?? NONE,
    available: current?.available ?? false,
    fromGolem: current?.fromGolem ?? false,
    loading: repoId !== null && current === null,
    error: current?.error ?? '',
    reload,
  };
}
