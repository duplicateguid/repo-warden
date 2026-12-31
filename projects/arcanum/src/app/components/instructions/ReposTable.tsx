import { useState } from 'react';
import type { InstructionFindingKind, InstructionTool, InstructionsReport } from '../../api/client';
import { DataTable, type DataColumn } from '../../skins/primitives/DataTable';
import { FindingSummary, KindName, Nothing } from './cells';
import { kindCounts, repoRows, splitBareRepos, TOOL_LABELS, type RepoNames, type RepoRow } from './instructionRows';
import { KindGlyph } from './KindGlyph';
import { NUMERALS, TABLE_CLASS, Tokens } from './tableCells';
import { useSelectableRows } from './useSelectableRows';

export const REPOS_LABEL = 'Repositories';
export const NO_REPOS = 'No repositories';
export const NO_REPOS_OF_KIND = 'No repository has this finding';
export const NO_INSTRUCTIONS = 'No instruction file';
export const SHOW_FEWER = 'Show fewer';

export interface ReposTableProps {
  report: InstructionsReport;
  repos: RepoNames;
  kind: InstructionFindingKind | null;
  selected: string | null;
  onSelect: (id: string) => void;
  /** The tool whose starting tokens the table shows. */
  tool: InstructionTool;
}

/** The names of the repository's files, or that it has none. */
export const contents = ({ files }: RepoRow) => files.map((file) => file.name).join(', ') || NO_INSTRUCTIONS;

/** The row that stands for the repositories that are not listed, and lists them. */
interface MoreRow {
  more: ReadonlyArray<RepoRow>;
  expanded: boolean;
  toggle: () => void;
}

type Row = RepoRow | MoreRow;

function MoreCell({ more, expanded, toggle, sortedBy }: Readonly<MoreRow & { sortedBy: string }>) {
  return (
    <span className="block min-w-0">
      <button
        type="button"
        onClick={toggle}
        aria-expanded={expanded}
        className="max-w-full truncate text-left font-medium [font-size:inherit] [line-height:inherit] text-[var(--arc-text-primary)] underline underline-offset-2"
      >
        {expanded ? SHOW_FEWER : `${more.length} more with no instruction file`}
      </button>
      <span className="block truncate text-[11.5px] font-normal text-[var(--arc-text-muted)]">{sortedBy}</span>
    </span>
  );
}

const moreMissing = ({ more }: MoreRow) => {
  const count = more.reduce((sum, row) => sum + row.findings.length, 0);
  return count > 0 ? <KindName kind="missing" count={count} /> : <Nothing />;
};

/** Sessions are Claude's: without Claude here the column would only hold zeros. */
const sessionColumn: DataColumn<Row> = {
  id: 'sessions',
  width: '20%',
  header: 'Last 30 days',
  cell: (row) => {
    if ('more' in row) return <Nothing />;
    const { sessions30d } = row.repo;
    return <span className={NUMERALS}>{`${sessions30d} ${sessions30d === 1 ? 'session' : 'sessions'}`}</span>;
  },
};

function columns(tool: InstructionTool, sessions: boolean): DataColumn<Row>[] {
  const sortedBy = sessions ? 'Sorted by sessions in the last 30 days' : 'Sorted by name';
  return [
    {
      id: 'kind',
      width: '6%',
      header: <span className="sr-only">Finding kind</span>,
      cell: (row) => {
        if ('more' in row) return null;
        const [first] = kindCounts(row.findings);
        return first ? <KindGlyph kind={first.kind} /> : null;
      },
    },
    {
      id: 'repo',
      width: sessions ? '41%' : '61%',
      header: 'Repository',
      title: (row) => ('more' in row ? undefined : `${row.name}: ${contents(row)}`),
      cell: (row) =>
        'more' in row ? (
          <MoreCell {...row} sortedBy={sortedBy} />
        ) : (
          <span className="block min-w-0">
            <span className="block truncate font-medium text-[var(--arc-text-primary)]">{row.name}</span>
            <span className="block truncate text-[11.5px] font-normal text-[var(--arc-text-muted)]">{contents(row)}</span>
          </span>
        ),
    },
    ...(sessions ? [sessionColumn] : []),
    {
      id: 'tokens',
      width: '12%',
      header: <span title={`What a ${TOOL_LABELS[tool]} session starts with`}>Tokens</span>,
      numeric: true,
      cell: (row) => ('more' in row || row.files.length === 0 ? <Nothing /> : <Tokens tokens={row.repo.tokens[tool]} />),
    },
    {
      id: 'findings',
      width: '21%',
      header: 'Findings',
      cell: (row) => ('more' in row ? moreMissing(row) : <FindingSummary findings={row.findings} />),
    },
  ];
}

const rowId = (row: Row) => ('more' in row ? 'more' : row.repo.repoId);

/**
 * Every repository, the ones with findings first and then the most used. Unless
 * a kind is chosen, one row stands for most of those with no instruction file.
 */
export function ReposTable({ report, repos, kind, selected, onSelect, tool }: Readonly<ReposTableProps>) {
  const [expanded, setExpanded] = useState(false);
  const all = repoRows(report, repos, kind);
  const { listed, hidden } = splitBareRepos(all, kind === null ? selected : null);
  const collapsible = kind === null && hidden.length > 0;
  const shown = collapsible && !expanded ? listed : all;
  const rows: Row[] = collapsible ? [...shown, { more: hidden, expanded, toggle: () => setExpanded(!expanded) }] : shown;
  const rowProps = useSelectableRows(shown.map(({ repo }) => repo.repoId), selected, onSelect);
  return (
    <DataTable
      className={TABLE_CLASS}
      label={REPOS_LABEL}
      columns={columns(tool, report.homes.claude.found)}
      rows={rows}
      rowKey={rowId}
      isSelected={(row) => rowId(row) === selected}
      rowProps={(row) => ('more' in row ? {} : rowProps(row.repo.repoId))}
      empty={kind === null ? NO_REPOS : NO_REPOS_OF_KIND}
    />
  );
}
