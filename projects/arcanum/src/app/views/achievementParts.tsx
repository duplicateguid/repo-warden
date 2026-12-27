/** What the Achievements destination and a repository's Achievements tab share. */
import { GOLEM_WINDOWS } from '../lib/achievements';
import { toolbarToggle } from '../lib/controls';
import { describeWindow } from '../lib/golemStats';
import { earnedText, MUTED_NOTE } from '../skins/golemParts';
import { SkinSlot } from '../skins/SkinSlot';
import type { AchievementsState } from './useAchievements';

const WINDOW_LABEL = 'Period';
const NOTHING_SAVED = 'Golem has not saved any runs or security scans for this repository on this machine.';
const OWN_NOTE = "worked out by Arcanum, since golem's stats plugin did not answer";
const RETRY = 'Try again';
const PILL = '!h-7 !gap-1.5 !px-2.5 !text-[11px]';
const LOADING = <p className={MUTED_NOTE}>Loading…</p>;

interface Choice<T> {
  value: T;
  label: string;
}

interface ChoicePillsProps<T> {
  label: string;
  choices: ReadonlyArray<Choice<T>>;
  selected: T | null;
  onSelect: (value: T) => void;
}

/** A row of toggles of which one is pressed. */
export function ChoicePills<T extends string | number>({ label, choices, selected, onSelect }: Readonly<ChoicePillsProps<T>>) {
  return (
    <div role="group" aria-label={label} className="flex flex-wrap items-center gap-1">
      {choices.map((choice) => (
        <button
          key={choice.value}
          type="button"
          aria-pressed={choice.value === selected}
          onClick={() => onSelect(choice.value)}
          className={`${toolbarToggle(choice.value === selected)} ${PILL}`}
        >
          {choice.label}
        </button>
      ))}
    </div>
  );
}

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

/**
 * How many are earned and the list the active skin draws, or why there is none:
 * still loading, the load failed, or golem saved nothing.
 */
export function AchievementsBody({ state, days }: Readonly<{ state: AchievementsState; days: number }>) {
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
      <p className={MUTED_NOTE}>{`${earnedText(achievements)} · ${describeWindow(days)}${source}`}</p>
      <SkinSlot name="achievementList" fallback={LOADING} achievements={achievements} />
    </>
  );
}
