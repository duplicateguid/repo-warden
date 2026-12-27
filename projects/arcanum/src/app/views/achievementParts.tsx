/** What the Achievements destination and a repository's Achievements tab share. */
import { useSearchParams } from 'react-router';
import { ChoicePills } from '../components/ChoicePills';
import { BADGE_PARAM, GOLEM_WINDOWS } from '../lib/achievements';
import { describeWindow } from '../lib/golemStats';
import { MUTED_NOTE } from '../skins/golemParts';
import { SkinSlot } from '../skins/SkinSlot';
import type { AchievementsState } from './useAchievements';

const WINDOW_LABEL = 'Period';
const NOTHING_SAVED = 'Golem has not saved any runs or security scans for this repository on this machine.';
const OWN_NOTE = "worked out by Arcanum, since golem's stats plugin did not answer";
const RETRY = 'Try again';
const LOADING = <p className={MUTED_NOTE}>Loading…</p>;

/** The choice of the window the achievements are worked out over. */
export function PeriodPills({ days, onSelect }: Readonly<{ days: number; onSelect: (days: number) => void }>) {
  return (
    <ChoicePills
      label={WINDOW_LABEL}
      choices={GOLEM_WINDOWS.map((option) => ({ value: option.days, label: option.label }))}
      selected={days}
      onSelect={onSelect}
    />
  );
}

/** The badge picked, kept in the address so that a reload or a link shows it. */
function useBadgeSelection() {
  const [params, setParams] = useSearchParams();
  const select = (id: string | null) => {
    const next = new URLSearchParams(params);
    if (id) next.set(BADGE_PARAM, id);
    else next.delete(BADGE_PARAM);
    setParams(next, { replace: true });
  };
  return { selected: params.get(BADGE_PARAM), select };
}

interface AchievementsBodyProps {
  state: AchievementsState;
  days: number;
  compact?: boolean;
}

/**
 * The window and the achievements as the active skin draws them, or why there
 * are none: still loading, the load failed, or golem saved nothing.
 */
export function AchievementsBody({ state, days, compact }: Readonly<AchievementsBodyProps>) {
  const { selected, select } = useBadgeSelection();
  const { achievements, available, fromGolem, loading, error, reload } = state;
  if (loading) return LOADING;
  if (error) {
    return (
      <p className={MUTED_NOTE}>
        {error}{' '}
        <button type="button" onClick={reload} className="underline hover:text-[var(--arc-text-primary)]">{RETRY}</button>
      </p>
    );
  }
  if (!available) return <p className={MUTED_NOTE}>{NOTHING_SAVED}</p>;
  const source = fromGolem ? '' : ` · ${OWN_NOTE}`;
  return (
    <>
      <p className={`${MUTED_NOTE} first-letter:uppercase`}>{`${describeWindow(days)}${source}`}</p>
      <SkinSlot name="achievementList" fallback={LOADING} achievements={achievements} selected={selected} onSelect={select} compact={compact} />
    </>
  );
}
