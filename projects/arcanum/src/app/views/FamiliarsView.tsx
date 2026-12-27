import { useMemo, useState, type KeyboardEvent } from 'react';
import { X } from 'lucide-react';
import { type Familiar, type Repository, type WorktreeState } from '../api/client';
import { CleanUp } from '../components/familiar/CleanUp';
import { FamiliarDetails, type StartedBy } from '../components/familiar/FamiliarDetails';
import { FamiliarBulkSelection } from '../components/familiar/FamiliarBulkSelection';
import { FamiliarFreshness } from '../components/familiar/FamiliarFreshness';
import { FAMILIAR_GROUPINGS, familiarName, matchesFamiliar, type FamiliarGroupBy } from '../components/familiar/familiarRows';
import { Pill } from '../components/familiar/Pill';
import { useTopbar } from '../shell/ShellContext';
import { SkinSlot } from '../skins/SkinSlot';
import { useFamiliarActions, type FamiliarActions } from './useFamiliarActions';
import { useFamiliarSelection } from './useFamiliarSelection';
import { useFamiliarsParams, useSearchInUrl } from './useFamiliarsParams';
import type { FamiliarsState } from './useFamiliars';
import { useIsWide } from './useIsWide';

const GROUP_BY_LABEL = 'Group by';
const GROUP_LABELS: Record<FamiliarGroupBy, string> = { state: 'State', repo: 'Repository', origin: 'Origin', lineage: 'Lineage' };
const NONE: ReadonlyArray<Familiar> = [];
const NO_REPOS: ReadonlyArray<Pick<Repository, 'id' | 'name'>> = [];
/**
 * From this width of the page the table has a "Why" column and the details pane
 * is broader. At the default workspace width the page is about 1220px wide in a
 * 1440px window, which has both, and 960px in an 1100px one, which has neither.
 */
export const WIDE_PAGE_PX = 1200;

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

type Selection = ReturnType<typeof useFamiliarSelection>;

/** Who started the selected row, as its details name it. */
function startedBy({ selected, parent, parentShown, select }: Selection): StartedBy | undefined {
  const name = parent ? familiarName(parent) : selected?.parentName;
  if (!name) return undefined;
  return { name, onShow: parent && parentShown ? () => select(parent) : undefined };
}

const onEscape = ({ markedIds, clearMarks }: Selection) => (event: KeyboardEvent) => {
  if (event.key === 'Escape' && markedIds) clearMarks();
};

interface PaneProps {
  selection: Selection;
  actions: FamiliarActions;
  wide: boolean;
}

/** The pane beside the table: the selected row's details, or what is selected together. */
function Pane({ selection, actions, wide }: Readonly<PaneProps>) {
  const [busy, setBusy] = useState(false);
  const { selected, several, mark } = selection;
  const className = `sticky top-0 max-h-[100cqh] shrink-0 overflow-y-auto ${wide ? 'w-[380px]' : 'w-[340px]'}`;

  const removeMany = async (force: boolean) => {
    if (!several) return;
    setBusy(true);
    try {
      // Only the failures stay selected, to be retried or forced.
      const failed = await actions.onRemoveMany(several, force);
      if (failed) mark(failed);
    } finally {
      setBusy(false);
    }
  };

  if (several) {
    return <FamiliarBulkSelection rows={several} busy={busy} onRemove={(force) => void removeMany(force)} className={className} />;
  }
  if (!selected) return null;
  return <FamiliarDetails row={selected} actions={actions} startedBy={startedBy(selection)} className={className} />;
}

/**
 * Familiars destination: every live agent session and linked worktree across the
 * repos. The active skin draws the state filter and the table, beside the
 * selected row's details; "Group by" is the same in every skin. The filters and
 * the selected row are the URL's (see `familiarsLink`).
 * `repos` names the repository of the `repo` filter.
 */
export function FamiliarsView({ familiars, repos = NO_REPOS }: Readonly<{
  familiars: FamiliarsState;
  repos?: ReadonlyArray<Pick<Repository, 'id' | 'name'>>;
}>) {
  const { data, loading, error, reload } = familiars;
  const { state, repo, group, q, row: urlRow, set } = useFamiliarsParams();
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
  const selection = useFamiliarSelection({
    allRows,
    matching: [...tracked.shown, ...loose.shown],
    group,
    urlRow,
    writeRow: (row) => set({ row }),
  });
  const { selected } = selection;
  const [measure, wide] = useIsWide(WIDE_PAGE_PX);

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
    <div ref={measure} className="flex h-full min-h-0 flex-col">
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
      {/* A size container, so that the pane is never taller than the room it sticks in. */}
      <div className="flex-1 overflow-y-auto px-4 py-3 [container-type:size]">
        <div className="flex items-start gap-3" onKeyDown={onEscape(selection)}>
          <div className="min-w-0 flex-1">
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
              selectedId={selected?.id}
              onSelect={selection.select}
              markedIds={selection.markedIds}
              onToggleMark={selection.toggleMark}
              onMarkRange={selection.markRange}
              collapsed={selection.collapsed}
              onToggleCollapsed={selection.toggle}
              wide={wide}
            />
          </div>
          <Pane selection={selection} actions={actions} wide={wide} />
        </div>
      </div>
      {dialog}
    </div>
  );
}
