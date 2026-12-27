import { useMemo } from 'react';
import { X } from 'lucide-react';
import { type Familiar, type Repository, type WorktreeState } from '../api/client';
import { CleanUp } from '../components/familiar/CleanUp';
import { FamiliarFreshness } from '../components/familiar/FamiliarFreshness';
import { FAMILIAR_GROUPINGS, matchesFamiliar, type FamiliarGroupBy } from '../components/familiar/familiarRows';
import { Pill } from '../components/familiar/Pill';
import { useTopbar } from '../shell/ShellContext';
import { SkinSlot } from '../skins/SkinSlot';
import { useFamiliarActions } from './useFamiliarActions';
import { useFamiliarsParams, useSearchInUrl } from './useFamiliarsParams';
import type { FamiliarsState } from './useFamiliars';

const GROUP_BY_LABEL = 'Group by';
const GROUP_LABELS: Record<FamiliarGroupBy, string> = { state: 'State', repo: 'Repository', origin: 'Origin', lineage: 'Lineage' };
const NONE: ReadonlyArray<Familiar> = [];
const NO_REPOS: ReadonlyArray<Pick<Repository, 'id' | 'name'>> = [];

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

/** The `repo` filter, as a chip that removes it. */
function RepoChip({ name, onRemove }: Readonly<{ name: string; onRemove: () => void }>) {
  return (
    <button
      type="button"
      onClick={onRemove}
      aria-label={`Remove repository filter: ${name}`}
      title="Show every repository"
      className="inline-flex h-7 max-w-full items-center gap-1.5 rounded-full border border-[var(--arc-accent-blue)]/40 bg-[var(--arc-accent-blue)]/10 px-2.5 text-xs text-[var(--arc-text-primary)] hover:bg-[var(--arc-accent-blue)]/20"
    >
      <span className="truncate">Repository: {name}</span>
      <X aria-hidden="true" className="h-3 w-3 shrink-0" />
    </button>
  );
}

const inRepo = (rows: ReadonlyArray<Familiar>, repo: string | null) =>
  repo === null ? rows : rows.filter((row) => row.repoId === repo);

/** The repository's searched rows, then those of the chosen state. */
function filterRows(rows: ReadonlyArray<Familiar>, query: string, state: WorktreeState | null) {
  const searched = rows.filter((row) => matchesFamiliar(row, query));
  return { searched, shown: searched.filter((row) => state === null || row.state === state) };
}

/**
 * Familiars destination: every live agent session and linked worktree across the
 * repos. The active skin draws the state filter and the table; "Group by" is
 * the same in every skin. The filters are the URL's (see `familiarsLink`).
 * `repos` names the repository of the `repo` filter.
 */
export function FamiliarsView({ familiars, repos = NO_REPOS }: Readonly<{
  familiars: FamiliarsState;
  repos?: ReadonlyArray<Pick<Repository, 'id' | 'name'>>;
}>) {
  const { data, loading, error, reload } = familiars;
  const { state, repo, group, q, set } = useFamiliarsParams();
  useSearchInUrl(q, set);
  const { actions, dialog } = useFamiliarActions(reload);

  const rows = data?.rows ?? NONE;
  const unattached = data?.unattached ?? NONE;
  const repoRows = inRepo(rows, repo);
  const repoName = repos.find((each) => each.id === repo)?.name ?? repoRows.find((row) => row.repoName)?.repoName;
  const tracked = filterRows(repoRows, q, state);
  const loose = filterRows(inRepo(unattached, repo), q, state);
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
        <SkinSlot name="familiarStateFilter" rows={[...tracked.searched, ...loose.searched]} selected={state} onSelect={(next) => set({ state: next })} />
        {/* One block, so that in a tight header the two stack beside the filter instead of adding a line under it. */}
        <div className="flex flex-1 flex-wrap items-end gap-x-3 gap-y-1">
          {repo !== null && <RepoChip name={repoName ?? repo} onRemove={() => set({ repo: null })} />}
          <GroupByControl value={group} onChange={(next) => set({ group: next })} />
          <FamiliarFreshness
            sessionsCheckedAt={data?.sessionsCheckedAt}
            worktreesReadAt={data?.worktreesReadAt}
            onReload={reload}
          >
            <CleanUp rows={repoRows} repoName={repo === null ? undefined : (repoName ?? repo)} onDone={reload} />
          </FamiliarFreshness>
        </div>
      </div>
      <div className="flex-1 overflow-y-auto px-4 py-3">
        <SkinSlot
          name="familiarList"
          rows={tracked.shown}
          unattached={loose.shown}
          allRows={allRows}
          groupBy={group}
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
