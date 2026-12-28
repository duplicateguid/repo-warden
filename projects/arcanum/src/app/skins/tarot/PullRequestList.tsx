/**
 * The Tarot pull request list: one line per pull request in a paper table, with
 * review state chips and a choice of grouping. It takes the same props as the Ledger
 * list and fetches nothing; `layout` (`pr_layout`) does not apply here.
 */
import { useState } from 'react';
import { Bot, Check, Clock, EyeOff, GitPullRequest, Loader2, RefreshCw, X, type LucideIcon } from 'lucide-react';
import type { SearchPRInfo } from '../../api/client';
import { Checkbox } from '../../components/Checkbox';
import { isDependabotPR } from '../../components/pr/PRRows';
import { PRListSkeleton } from '../../components/pr/PRListSkeleton';
import { RepoSigil } from '../../components/RepoSigil';
import { accentAction, TOOLBAR_ICON, toolbarIconButton, toolbarToggle } from '../../lib/controls';
import { formatRelativeTime, PR_AGE_SHORT } from '../../lib/relativeTime';
import type { BulkPRAction, PullRequestListProps } from '../../views/usePullRequests';
import { GroupedDataTable, type DataColumn, type DataGroup } from '../primitives/DataTable';
import { Surface } from '../primitives/Surface';
import { groupPRs, offersBulkActions, PR_TEXT } from '../pullRequestShared';
import { REVIEW_STATE_IDS, REVIEW_STATES, reviewStateOf, type ReviewState } from './reviewState';

type Props = Readonly<PullRequestListProps>;
type GroupBy = 'owner' | 'repo' | 'state';

const CHECKS: Record<string, { label: string; ink: string; Icon: LucideIcon }> = {
  pass: { label: 'Passing', ink: 'text-[var(--arc-accent-green)]', Icon: Check },
  fail: { label: 'Failing', ink: 'text-[var(--arc-accent-red)]', Icon: X },
  pending: { label: 'Pending', ink: 'text-[var(--arc-accent-gold)]', Icon: Clock },
};

const GROUP_LABELS: Record<GroupBy, string> = { owner: 'Mine/theirs', repo: 'Repository', state: 'State' };
const GROUP_IDS = Object.keys(GROUP_LABELS) as GroupBy[];
const MINE = 'Mine';
const THEIRS = 'Theirs';
const ALL_CHIP = 'All';
const GROUP_BY_LABEL = 'Group by';
const STATE_FILTER_LABEL = 'Filter by state';
const EMPTY_GROUP = 'No pull requests here';
const TABLE_LABEL = 'Pull requests';
const NONE = '—';

const prKey = (pr: SearchPRInfo) => `${pr.repoFullName}#${pr.number}`;
const shortName = (repo: string) => repo.slice(repo.lastIndexOf('/') + 1);

function StateCell({ state }: Readonly<{ state: ReviewState }>) {
  return (
    <span className={`inline-flex items-center gap-1.5 font-semibold ${REVIEW_STATES[state].ink}`}>
      <span aria-hidden="true" className="h-2 w-2 shrink-0 rounded-full bg-current" />
      {REVIEW_STATES[state].label}
    </span>
  );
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

function TitleCell({ pr }: Readonly<{ pr: SearchPRInfo }>) {
  return (
    <a href={pr.url} target="_blank" rel="noopener noreferrer" className="font-medium hover:underline">
      {pr.title}
    </a>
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
    <span className={`inline-flex items-center gap-1 rounded border border-current px-1.5 py-0.5 text-xs font-medium leading-none ${check.ink}`}>
      <check.Icon aria-hidden="true" className="h-3 w-3" />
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
function prColumns({ displayFields: fields, isSelected, onToggle }: Props): DataColumn<SearchPRInfo>[] {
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
      cell: (pr) => <StateCell state={reviewStateOf(pr)} />,
    },
    { id: 'repository', header: 'Repository', cell: (pr) => <RepositoryCell pr={pr} /> },
    {
      id: 'title',
      header: 'Pull request',
      grow: true,
      title: (pr) => pr.title,
      cell: (pr) => <TitleCell pr={pr} />,
    },
    { id: 'author', header: 'Author', title: (pr) => pr.author, cell: (pr) => <AuthorCell pr={pr} /> },
    { id: 'checks', header: 'Checks', shown: fields.ci_status, cell: (pr) => <ChecksCell status={pr.checkStatus} /> },
    { id: 'diff', header: 'Diff', numeric: true, shown: fields.diff_stats, cell: (pr) => <DiffCell pr={pr} /> },
    { id: 'age', header: 'Age', numeric: true, shown: fields.age, cell: (pr) => (pr.createdAt ? formatRelativeTime(pr.createdAt, PR_AGE_SHORT) : NONE) },
    { id: 'into', header: 'Into', shown: fields.target_branch, cell: (pr) => pr.baseBranch || NONE },
  ];
  return columns.filter((column) => column.shown !== false);
}

/** Mine and theirs are both always shown; repositories and states only when they have rows. */
function groupRows(rows: SearchPRInfo[], groupBy: GroupBy, { isMine }: Props): DataGroup<SearchPRInfo>[] {
  if (groupBy === 'owner') {
    return [
      { name: MINE, rows: rows.filter(isMine) },
      { name: THEIRS, rows: rows.filter((pr) => !isMine(pr)) },
    ];
  }
  if (groupBy === 'repo') {
    return [...groupPRs(rows, (pr) => pr.repoFullName)].map(([name, grouped]) => ({ name, rows: grouped }));
  }
  const byState = groupPRs(rows, reviewStateOf);
  return REVIEW_STATE_IDS.filter((id) => byState.has(id)).map((id) => ({
    name: REVIEW_STATES[id].label,
    rows: byState.get(id) ?? [],
  }));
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
  selected: ReviewState | null;
  onSelect: (state: ReviewState | null) => void;
}

/** Chips for the states present, plus the chosen one even once it has emptied. */
function StateChips({ prs, selected, onSelect }: Readonly<StateChipsProps>) {
  const byState = groupPRs(prs, reviewStateOf);
  const count = (id: ReviewState) => byState.get(id)?.length ?? 0;
  return (
    <div role="group" aria-label={STATE_FILTER_LABEL} className="flex flex-wrap items-center gap-1">
      <Chip label={`${ALL_CHIP} ${prs.length}`} pressed={selected === null} onClick={() => onSelect(null)} />
      {REVIEW_STATE_IDS.filter((id) => count(id) > 0 || id === selected).map((id) => (
        <Chip
          key={id}
          label={`${REVIEW_STATES[id].label} ${count(id)}`}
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
  hasDependabot: boolean;
  count: number;
  busy: boolean;
  onAction: (action: BulkPRAction) => void;
}

function BulkButtons({ hasDependabot, count, busy, onAction }: Readonly<BulkButtonsProps>) {
  if (!offersBulkActions(hasDependabot, count)) return null;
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

function PRTable({ groups, props }: Readonly<{ groups: DataGroup<SearchPRInfo>[]; props: Props }>) {
  return (
    <Surface aria-label={TABLE_LABEL}>
      <GroupedDataTable
        label={TABLE_LABEL}
        className="[&_table]:min-w-[56rem]"
        columns={prColumns(props)}
        groups={groups}
        rowKey={prKey}
        isSelected={props.isSelected}
        empty={EMPTY_GROUP}
      />
    </Surface>
  );
}

export function PullRequestList(props: Props) {
  const { prs, error, isSelected, bulkLoading, onBulkAction } = props;
  const [chip, setChip] = useState<ReviewState | null>(null);
  const [groupBy, setGroupBy] = useState<GroupBy>('owner');
  const visible = prs.filter((pr) => chip === null || reviewStateOf(pr) === chip);
  const showRows = !error && prs.length > 0;

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-3 border-b border-[var(--arc-border)] px-4 py-2">
        <StateChips prs={prs} selected={chip} onSelect={setChip} />
        <GroupByControl value={groupBy} onChange={setGroupBy} />
        <DependabotToggle {...props} />
        <BulkButtons
          hasDependabot={props.hasDependabot}
          count={visible.filter(isSelected).length}
          busy={bulkLoading}
          onAction={(action) => onBulkAction(action, visible)}
        />
        <ListActions {...props} />
      </div>
      <div className="flex-1 space-y-4 overflow-y-auto px-4 py-3">
        <ListStatus {...props} />
        {showRows && <PRTable groups={groupRows(visible, groupBy, props)} props={props} />}
      </div>
    </div>
  );
}
