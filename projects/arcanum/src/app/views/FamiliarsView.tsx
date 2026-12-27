import { useMemo, useState } from 'react';
import { useSearchParams } from 'react-router';
import { WORKTREE_STATES, type Familiar, type WorktreeState } from '../api/client';
import { CleanUp } from '../components/familiar/CleanUp';
import { FamiliarFreshness } from '../components/familiar/FamiliarFreshness';
import { FAMILIAR_GROUPINGS, matchesFamiliar, type FamiliarGroupBy } from '../components/familiar/familiarRows';
import { Pill } from '../components/familiar/Pill';
import { useShell, useTopbar } from '../shell/ShellContext';
import { SkinSlot } from '../skins/SkinSlot';
import { useFamiliarActions } from './useFamiliarActions';
import type { FamiliarsState } from './useFamiliars';

/** Query parameter that preselects a state filter; other parts of the app link to it. */
const STATE_PARAM = 'state';
const GROUP_BY_LABEL = 'Group by';
const GROUP_LABELS: Record<FamiliarGroupBy, string> = { state: 'State', repo: 'Repository', origin: 'Origin', lineage: 'Lineage' };
const NONE: ReadonlyArray<Familiar> = [];

const isState = (value: string | null): value is WorktreeState =>
  (WORKTREE_STATES as ReadonlyArray<string | null>).includes(value);

/** The chosen state, kept in the URL so that it can be linked to. */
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

/** The searched rows, then those of the chosen state. */
function filterRows(rows: ReadonlyArray<Familiar>, query: string, state: WorktreeState | null) {
  const searched = rows.filter((row) => matchesFamiliar(row, query));
  return { searched, shown: searched.filter((row) => state === null || row.state === state) };
}

/**
 * Familiars destination: every live agent session and linked worktree across the
 * repos. The active skin draws the state filter and the table; "Group by" is
 * the same in every skin.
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
  const allRows = useMemo(() => [...rows, ...unattached], [rows, unattached]);
  const sessions = allRows.filter((row) => row.session).length;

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
      <div className="flex flex-wrap items-end gap-3 border-b border-[var(--arc-border)] px-4 py-2">
        <SkinSlot name="familiarStateFilter" rows={[...tracked.searched, ...loose.searched]} selected={state} onSelect={setState} />
        {/* One block, so that in a tight header the two stack beside the filter instead of adding a line under it. */}
        <div className="flex flex-1 flex-wrap items-end gap-x-3 gap-y-1">
          <GroupByControl value={groupBy} onChange={setGroupBy} />
          <FamiliarFreshness
            sessionsCheckedAt={data?.sessionsCheckedAt}
            worktreesReadAt={data?.worktreesReadAt}
            onReload={reload}
          >
            <CleanUp rows={rows} onDone={reload} />
          </FamiliarFreshness>
        </div>
      </div>
      <div className="flex-1 overflow-y-auto px-4 py-3">
        <SkinSlot
          name="familiarList"
          rows={tracked.shown}
          unattached={loose.shown}
          allRows={allRows}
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
