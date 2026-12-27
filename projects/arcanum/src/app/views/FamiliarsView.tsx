import { useMemo, useState, type ReactNode } from 'react';
import { useSearchParams } from 'react-router';
import { WORKTREE_STATES, type Familiar, type WorktreeState } from '../api/client';
import { FamiliarFreshness } from '../components/familiar/FamiliarFreshness';
import { FAMILIAR_GROUPINGS, matchesFamiliar, type FamiliarGroupBy } from '../components/familiar/familiarRows';
import { StateGlyph } from '../components/familiar/StateGlyph';
import { STATE_META } from '../components/familiar/stateMeta';
import { toolbarToggle } from '../lib/controls';
import { useShell, useTopbar } from '../shell/ShellContext';
import { SkinSlot } from '../skins/SkinSlot';
import { useFamiliarActions } from './useFamiliarActions';
import type { FamiliarsState } from './useFamiliars';

/** Query parameter that preselects a state pill; other parts of the app link to it. */
const STATE_PARAM = 'state';
const ALL_PILL = 'All';
const GROUP_BY_LABEL = 'Group by';
const STATE_FILTER_LABEL = 'Filter by state';
const GROUP_LABELS: Record<FamiliarGroupBy, string> = { state: 'State', repo: 'Repository', origin: 'Origin' };
const NONE: ReadonlyArray<Familiar> = [];

const isState = (value: string | null): value is WorktreeState =>
  (WORKTREE_STATES as ReadonlyArray<string | null>).includes(value);

/** The pressed pill, kept in the URL so that it can be linked to. */
function useStateFilter() {
  const [params, setParams] = useSearchParams();
  const value = params.get(STATE_PARAM);
  const select = (state: WorktreeState | null) => {
    const next = new URLSearchParams(params);
    if (state) next.set(STATE_PARAM, state);
    else next.delete(STATE_PARAM);
    setParams(next, { replace: true });
  };
  return [isState(value) ? value : null, select] as const;
}

interface PillProps {
  pressed: boolean;
  onClick: () => void;
  children: ReactNode;
}

function Pill({ pressed, onClick, children }: Readonly<PillProps>) {
  return (
    <button type="button" aria-pressed={pressed} onClick={onClick} className={`${toolbarToggle(pressed)} !h-7 !gap-1.5 !px-2.5 !text-[11px]`}>
      {children}
    </button>
  );
}

interface StatePillsProps {
  rows: ReadonlyArray<Familiar>;
  selected: WorktreeState | null;
  onSelect: (state: WorktreeState | null) => void;
}

/** A pill for each state present, plus the chosen one even once it has emptied. */
function StatePills({ rows, selected, onSelect }: Readonly<StatePillsProps>) {
  const count = (state: WorktreeState) => rows.filter((row) => row.state === state).length;
  return (
    <div role="group" aria-label={STATE_FILTER_LABEL} className="flex flex-wrap items-center gap-1">
      <Pill pressed={selected === null} onClick={() => onSelect(null)}>
        {ALL_PILL} {rows.length}
      </Pill>
      {WORKTREE_STATES.filter((state) => count(state) > 0 || state === selected).map((state) => (
        <Pill key={state} pressed={selected === state} onClick={() => onSelect(selected === state ? null : state)}>
          {/* The label beside it already names the state. */}
          <span aria-hidden="true" className="flex">
            <StateGlyph state={state} />
          </span>
          {STATE_META[state].label} {count(state)}
        </Pill>
      ))}
    </div>
  );
}

function GroupByControl({ value, onChange }: Readonly<{ value: FamiliarGroupBy; onChange: (next: FamiliarGroupBy) => void }>) {
  return (
    <div role="group" aria-label={GROUP_BY_LABEL} className="flex items-center gap-1">
      <span className="text-[11px] text-[var(--arc-text-tertiary)]">{GROUP_BY_LABEL}</span>
      {FAMILIAR_GROUPINGS.map((id) => (
        <Pill key={id} pressed={value === id} onClick={() => onChange(id)}>
          {GROUP_LABELS[id]}
        </Pill>
      ))}
    </div>
  );
}

const sessionCount = (count: number) => `${count} agent ${count === 1 ? 'session' : 'sessions'}`;

/** The searched rows, then those of the pressed pill. */
function filterRows(rows: ReadonlyArray<Familiar>, query: string, state: WorktreeState | null) {
  const searched = rows.filter((row) => matchesFamiliar(row, query));
  return { searched, shown: searched.filter((row) => state === null || row.state === state) };
}

/**
 * Familiars destination: every live agent session and linked worktree across the
 * repos. The filter bar is the same in every skin; the active skin draws the table.
 */
export function FamiliarsView({ familiars }: Readonly<{ familiars: FamiliarsState }>) {
  const { data, loading, error, reload } = familiars;
  const { searchQuery } = useShell();
  const [state, setState] = useStateFilter();
  const [groupBy, setGroupBy] = useState<FamiliarGroupBy>('state');
  const { actions, dialog } = useFamiliarActions(reload);

  const rows = data?.rows ?? NONE;
  const unattached = data?.unattached ?? NONE;
  const tracked = filterRows(rows, searchQuery, state);
  const loose = filterRows(unattached, searchQuery, state);
  const sessions = [...rows, ...unattached].filter((row) => row.session).length;

  useTopbar(
    useMemo(
      () => ({
        subtitle: data ? sessionCount(sessions) : undefined,
        showSearch: true,
        searchPlaceholder: 'Filter familiars…',
      }),
      [data, sessions],
    ),
  );

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-3 border-b border-[var(--arc-border)] px-4 py-2">
        <StatePills rows={[...tracked.searched, ...loose.searched]} selected={state} onSelect={setState} />
        <GroupByControl value={groupBy} onChange={setGroupBy} />
        <FamiliarFreshness
          sessionsCheckedAt={data?.sessionsCheckedAt}
          worktreesReadAt={data?.worktreesReadAt}
          onReload={reload}
        />
      </div>
      <div className="flex-1 overflow-y-auto px-4 py-3">
        <SkinSlot
          name="familiarList"
          rows={tracked.shown}
          unattached={loose.shown}
          groupBy={groupBy}
          totalCount={rows.length + unattached.length}
          available={data?.available !== false}
          loading={loading}
          error={error}
          onRetry={reload}
          actions={actions}
        />
      </div>
      {dialog}
    </div>
  );
}
