/**
 * The Tarot pull request list: one line per pull request in paper tables, with
 * state chips and a choice of grouping. It takes the same props as the Ledger
 * list and fetches nothing; `layout` (`pr_layout`) does not apply here.
 */
import { useState } from 'react';
import { Bot, Check, EyeOff, GitPullRequest, Loader2, RefreshCw } from 'lucide-react';
import type { PRDisplayFields, SearchPRInfo } from '../../api/client';
import { Checkbox } from '../../components/Checkbox';
import { formatAge, isDependabotPR } from '../../components/pr/PRRows';
import { PRListSkeleton } from '../../components/pr/PRListSkeleton';
import { RepoSigil } from '../../components/RepoSigil';
import { accentAction, TOOLBAR_ICON, toolbarIconButton, toolbarToggle } from '../../lib/controls';
import type { BulkPRAction, PullRequestListProps } from '../../views/usePullRequests';
import { DataTable, type DataColumn } from '../primitives/DataTable';
import { Surface } from '../primitives/Surface';
import { SurfaceHeader } from '../primitives/SurfaceHeader';
import { groupPRs, PR_TEXT } from '../pullRequestShared';

type Props = Readonly<PullRequestListProps>;
type StateId = 'changes' | 'review' | 'approved' | 'draft' | 'open';
type GroupBy = 'owner' | 'repo' | 'state';

/** In the order chips and state groups are shown. */
const STATES: Record<StateId, { label: string; ink: string }> = {
  changes: { label: 'Changes requested', ink: 'text-[var(--arc-accent-red)]' },
  review: { label: 'Review required', ink: 'text-[var(--arc-accent-gold)]' },
  approved: { label: 'Approved', ink: 'text-[var(--arc-accent-green)]' },
  draft: { label: 'Draft', ink: 'text-[var(--arc-text-muted)]' },
  open: { label: 'Open', ink: 'text-[var(--arc-text-secondary)]' },
};
const STATE_IDS = Object.keys(STATES) as StateId[];
const REVIEW_STATES: Record<string, StateId> = {
  CHANGES_REQUESTED: 'changes',
  REVIEW_REQUIRED: 'review',
  APPROVED: 'approved',
};

const CHECKS: Record<string, { label: string; dot: string }> = {
  pass: { label: 'Passing', dot: 'bg-[var(--arc-accent-green)]' },
  fail: { label: 'Failing', dot: 'bg-[var(--arc-accent-red)]' },
  pending: { label: 'Pending', dot: 'bg-[var(--arc-accent-gold)]' },
};

const GROUP_LABELS: Record<GroupBy, string> = { owner: 'Mine/theirs', repo: 'Repository', state: 'State' };
const GROUP_IDS = Object.keys(GROUP_LABELS) as GroupBy[];
const MINE = 'Mine';
const THEIRS = 'Theirs';
const ALL_CHIP = 'All';
const GROUP_BY_LABEL = 'Group by';
const STATE_FILTER_LABEL = 'Filter by state';
const EMPTY_GROUP = 'No pull requests here';
const NONE = '—';

const prKey = (pr: SearchPRInfo) => `${pr.repoFullName}#${pr.number}`;
const shortName = (repo: string) => repo.slice(repo.lastIndexOf('/') + 1);

/** A pull request's state, using only what the display settings let it show. */
function stateOf(pr: SearchPRInfo, fields: PRDisplayFields): StateId {
  if (fields.draft && pr.isDraft) return 'draft';
  return (fields.review_decision && REVIEW_STATES[pr.reviewDecision]) || 'open';
}

function StateCell({ state }: Readonly<{ state: StateId }>) {
  return <span className={`font-semibold ${STATES[state].ink}`}>{STATES[state].label}</span>;
}

function RepositoryCell({ pr }: Readonly<{ pr: SearchPRInfo }>) {
  const name = shortName(pr.repoFullName);
  return (
    <span className="flex items-center gap-1.5" title={prKey(pr)}>
      <RepoSigil name={name} className="h-4 w-4 shrink-0 text-[var(--arc-accent-gold)]" />
      <span className="truncate">{name}</span>
      <span className="text-[var(--arc-text-muted)]">#{pr.number}</span>
    </span>
  );
}

function TitleCell({ pr, expanded }: Readonly<{ pr: SearchPRInfo; expanded: boolean }>) {
  return (
    <>
      <a href={pr.url} target="_blank" rel="noopener noreferrer" className="font-medium hover:underline">
        {pr.title}
      </a>
      {expanded && pr.bodySnippet && <span className="ml-2 text-[var(--arc-text-muted)]">{pr.bodySnippet}</span>}
    </>
  );
}

function AuthorCell({ pr }: Readonly<{ pr: SearchPRInfo }>) {
  return (
    <>
      {isDependabotPR(pr) && <Bot aria-hidden="true" className="mr-1 inline h-3 w-3" />}
      {pr.author}
    </>
  );
}

function ChecksCell({ status }: Readonly<{ status: string }>) {
  const check = CHECKS[status];
  if (!check) return <>{NONE}</>;
  return (
    <span className="inline-flex items-center gap-1.5">
      <span aria-hidden="true" className={`h-1.5 w-1.5 rounded-full ${check.dot}`} />
      {check.label}
    </span>
  );
}

function DiffCell({ pr }: Readonly<{ pr: SearchPRInfo }>) {
  return (
    <>
      <span className="text-[var(--arc-accent-green)]">+{pr.additions}</span>{' '}
      <span className="text-[var(--arc-accent-red)]">−{pr.deletions}</span>
    </>
  );
}

/** The table's columns; those the display settings turn off are left out. */
function prColumns({ displayFields: fields, expandedView, isSelected, onToggle }: Props): DataColumn<SearchPRInfo>[] {
  const columns: (DataColumn<SearchPRInfo> & { shown?: boolean })[] = [
    {
      id: 'select',
      header: <span className="sr-only">Selected</span>,
      cell: (pr) => (
        <Checkbox checked={isSelected(pr)} onChange={() => onToggle(pr)} aria-label={`Select ${prKey(pr)}`} />
      ),
    },
    {
      id: 'state',
      header: 'State',
      shown: fields.review_decision || fields.draft,
      cell: (pr) => <StateCell state={stateOf(pr, fields)} />,
    },
    { id: 'repository', header: 'Repository', cell: (pr) => <RepositoryCell pr={pr} /> },
    {
      id: 'title',
      header: 'Pull request',
      grow: true,
      title: (pr) => pr.title,
      cell: (pr) => <TitleCell pr={pr} expanded={expandedView} />,
    },
    { id: 'author', header: 'Author', title: (pr) => pr.author, cell: (pr) => <AuthorCell pr={pr} /> },
    { id: 'checks', header: 'Checks', shown: fields.ci_status, cell: (pr) => <ChecksCell status={pr.checkStatus} /> },
    { id: 'diff', header: 'Diff', numeric: true, shown: fields.diff_stats, cell: (pr) => <DiffCell pr={pr} /> },
    { id: 'age', header: 'Age', numeric: true, shown: fields.age, cell: (pr) => (pr.createdAt ? formatAge(pr.createdAt) : NONE) },
    { id: 'into', header: 'Into', shown: fields.target_branch, cell: (pr) => pr.baseBranch || NONE },
  ];
  return columns.filter((column) => column.shown !== false);
}

interface Group {
  name: string;
  rows: SearchPRInfo[];
}

/** Mine and theirs are both always shown; repositories and states only when they have rows. */
function groupRows(rows: SearchPRInfo[], groupBy: GroupBy, { isMine, displayFields }: Props): Group[] {
  if (groupBy === 'owner') {
    return [
      { name: MINE, rows: rows.filter(isMine) },
      { name: THEIRS, rows: rows.filter((pr) => !isMine(pr)) },
    ];
  }
  if (groupBy === 'repo') {
    return [...groupPRs(rows, (pr) => pr.repoFullName)].map(([name, grouped]) => ({ name, rows: grouped }));
  }
  const byState = groupPRs(rows, (pr) => stateOf(pr, displayFields));
  return STATE_IDS.filter((id) => byState.has(id)).map((id) => ({ name: STATES[id].label, rows: byState.get(id) ?? [] }));
}

interface ChipProps {
  label: string;
  pressed: boolean;
  onClick: () => void;
}

function Chip({ label, pressed, onClick }: Readonly<ChipProps>) {
  return (
    <button type="button" aria-pressed={pressed} onClick={onClick} className={`${toolbarToggle(pressed)} !h-7 !px-2.5 !text-[11px]`}>
      {label}
    </button>
  );
}

interface StateChipsProps {
  prs: readonly SearchPRInfo[];
  fields: PRDisplayFields;
  selected: StateId | null;
  onSelect: (state: StateId | null) => void;
}

/** Chips for the states present, plus the chosen one even once it has emptied. */
function StateChips({ prs, fields, selected, onSelect }: Readonly<StateChipsProps>) {
  const byState = groupPRs(prs, (pr) => stateOf(pr, fields));
  const count = (id: StateId) => byState.get(id)?.length ?? 0;
  return (
    <div role="group" aria-label={STATE_FILTER_LABEL} className="flex flex-wrap items-center gap-1">
      <Chip label={`${ALL_CHIP} ${prs.length}`} pressed={selected === null} onClick={() => onSelect(null)} />
      {STATE_IDS.filter((id) => count(id) > 0 || id === selected).map((id) => (
        <Chip
          key={id}
          label={`${STATES[id].label} ${count(id)}`}
          pressed={selected === id}
          onClick={() => onSelect(selected === id ? null : id)}
        />
      ))}
    </div>
  );
}

function GroupByControl({ value, onChange }: Readonly<{ value: GroupBy; onChange: (next: GroupBy) => void }>) {
  return (
    <div role="group" aria-label={GROUP_BY_LABEL} className="flex items-center gap-1">
      <span className="text-[11px] text-[var(--arc-text-tertiary)]">{GROUP_BY_LABEL}</span>
      {GROUP_IDS.map((id) => (
        <Chip key={id} label={GROUP_LABELS[id]} pressed={value === id} onClick={() => onChange(id)} />
      ))}
    </div>
  );
}

function ListActions({ hideFailing, onToggleHideFailing, loading, onRefresh }: Props) {
  return (
    <div className="ml-auto flex items-center gap-2">
      <button
        type="button"
        onClick={onToggleHideFailing}
        className={toolbarIconButton(hideFailing)}
        aria-pressed={hideFailing}
        aria-label={hideFailing ? PR_TEXT.showFailing : PR_TEXT.hideFailing}
        title={hideFailing ? PR_TEXT.showingPassingHint : PR_TEXT.hideFailingHint}
      >
        <EyeOff className={TOOLBAR_ICON} />
      </button>
      <button
        type="button"
        onClick={onRefresh}
        disabled={loading}
        className={toolbarIconButton()}
        aria-label={PR_TEXT.refresh}
        title={PR_TEXT.refreshHint}
      >
        <RefreshCw className={`${TOOLBAR_ICON} ${loading ? 'animate-spin' : ''}`} />
      </button>
    </div>
  );
}

interface BulkButtonsProps {
  count: number;
  busy: boolean;
  onAction: (action: BulkPRAction) => void;
}

function BulkButtons({ count, busy, onAction }: Readonly<BulkButtonsProps>) {
  if (count === 0) return null;
  const actions = [
    { id: 'auto-approve', label: PR_TEXT.approve, accent: 'green', Icon: Check },
    { id: 'auto-complete', label: PR_TEXT.autoMerge, accent: 'blue', Icon: GitPullRequest },
  ] as const;
  return (
    <>
      {actions.map(({ id, label, accent, Icon }) => (
        <button key={id} type="button" onClick={() => onAction(id)} disabled={busy} className={accentAction(accent, 'sm')}>
          {busy ? <Loader2 className="h-3 w-3 animate-spin" /> : <Icon className="h-3 w-3" />}
          {label} ({count})
        </button>
      ))}
    </>
  );
}

function DependabotToggle({ hasDependabot, dependabotOnly, onToggleDependabotOnly }: Props) {
  if (!hasDependabot) return null;
  return (
    <button
      type="button"
      aria-pressed={dependabotOnly}
      onClick={onToggleDependabotOnly}
      className={`${toolbarToggle(dependabotOnly)} !h-7 !px-2.5 !text-[11px]`}
    >
      <Bot className="h-3 w-3" />
      {PR_TEXT.dependabotOnly}
    </button>
  );
}

/** Why there is no list: loading, a failed load or nothing to show. */
function ListStatus({ prs, totalCount, loading, error, onRetry }: Props) {
  if (error) {
    return (
      <Surface className="text-center">
        <p className="text-xs text-[var(--arc-accent-red)]">{error}</p>
        <button type="button" onClick={onRetry} className="mt-2 text-xs underline">
          {PR_TEXT.retry}
        </button>
      </Surface>
    );
  }
  if (loading) return totalCount === 0 ? <PRListSkeleton /> : null;
  if (prs.length > 0) return null;
  return (
    <Surface className="text-center">
      <GitPullRequest aria-hidden="true" className="mx-auto mb-2 h-8 w-8 text-[var(--arc-text-muted)]" />
      <p className="text-xs">{totalCount > 0 ? PR_TEXT.noMatch : PR_TEXT.none}</p>
    </Surface>
  );
}

function PRGroups({ groups, props }: Readonly<{ groups: Group[]; props: Props }>) {
  const columns = prColumns(props);
  return (
    <>
      {groups.map(({ name, rows }) => (
        <Surface key={name} aria-label={name}>
          <SurfaceHeader title={`${name} (${rows.length})`} />
          <DataTable
            label={name}
            className="[&_table]:min-w-[56rem]"
            columns={columns}
            rows={rows}
            rowKey={prKey}
            isSelected={props.isSelected}
            empty={EMPTY_GROUP}
          />
        </Surface>
      ))}
    </>
  );
}

export function PullRequestList(props: Props) {
  const { prs, error, displayFields, isSelected, bulkLoading, onBulkAction } = props;
  const [chip, setChip] = useState<StateId | null>(null);
  const [groupBy, setGroupBy] = useState<GroupBy>('owner');
  const visible = prs.filter((pr) => chip === null || stateOf(pr, displayFields) === chip);
  const showRows = !error && prs.length > 0;

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-3 border-b border-[var(--arc-border)] px-4 py-2">
        <StateChips prs={prs} fields={displayFields} selected={chip} onSelect={setChip} />
        <GroupByControl value={groupBy} onChange={setGroupBy} />
        <DependabotToggle {...props} />
        <BulkButtons
          count={visible.filter(isSelected).length}
          busy={bulkLoading}
          onAction={(action) => onBulkAction(action, visible)}
        />
        <ListActions {...props} />
      </div>
      <div className="flex-1 space-y-4 overflow-y-auto px-4 py-3">
        <ListStatus {...props} />
        {showRows && <PRGroups groups={groupRows(visible, groupBy, props)} props={props} />}
      </div>
    </div>
  );
}
