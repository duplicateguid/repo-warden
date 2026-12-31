import type { InstructionFindingKind, InstructionTool, InstructionsReport } from '../../api/client';
import { DataTable, type DataColumn } from '../../skins/primitives/DataTable';
import { FindingKinds } from './cells';
import { aboutTokens, kindCounts, repoRows, TOOL_LABELS, type RepoNames, type RepoRow } from './instructionRows';
import { KindGlyph } from './KindGlyph';
import { useSelectableRows } from './useSelectableRows';

export const REPOS_LABEL = 'Repositories';
export const NO_REPOS = 'No repositories';
export const NO_REPOS_OF_KIND = 'No repository has this finding';
export const NO_INSTRUCTIONS = 'No instruction files';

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

const columns = (tool: InstructionTool): DataColumn<RepoRow>[] => [
  {
    id: 'kind',
    header: (
      <span className="arc-wt-glyph block w-[20px]">
        <span className="sr-only">Finding kind</span>
      </span>
    ),
    cell: ({ findings }) => {
      const [first] = kindCounts(findings);
      return (
        <span className="arc-wt-glyph flex w-[20px] justify-center">
          {first && <KindGlyph kind={first.kind} />}
        </span>
      );
    },
  },
  {
    id: 'repo',
    header: 'Repository',
    grow: true,
    title: (row) => `${row.name}: ${contents(row)}`,
    cell: (row) => (
      <span className="arc-wt-lines block min-w-0">
        <span className="block truncate font-semibold text-[var(--arc-text-primary)]">{row.name}</span>
        <span className="block truncate text-[11.5px] font-normal text-[var(--arc-text-muted)]">{contents(row)}</span>
      </span>
    ),
  },
  {
    id: 'sessions',
    header: 'Sessions 30d',
    numeric: true,
    cell: ({ repo }) => <span className="block w-[5.5rem]">{repo.sessions30d}</span>,
  },
  {
    id: 'tokens',
    header: <span title={`What a ${TOOL_LABELS[tool]} session starts with`}>Tokens</span>,
    numeric: true,
    cell: ({ repo }) => <span className="block w-[5.5rem] whitespace-nowrap">{aboutTokens(repo.tokens[tool])}</span>,
  },
  { id: 'findings', header: 'Findings', cell: ({ findings }) => <FindingKinds findings={findings} /> },
];

/** Every repository, the ones with findings first and then the most used. */
export function ReposTable({ report, repos, kind, selected, onSelect, tool }: Readonly<ReposTableProps>) {
  const rows = repoRows(report, repos, kind);
  const rowProps = useSelectableRows(rows.map(({ repo }) => repo.repoId), selected, onSelect);
  return (
    <DataTable
      label={REPOS_LABEL}
      columns={columns(tool)}
      rows={rows}
      rowKey={({ repo }) => repo.repoId}
      isSelected={({ repo }) => repo.repoId === selected}
      rowProps={({ repo }) => rowProps(repo.repoId)}
      empty={kind === null ? NO_REPOS : NO_REPOS_OF_KIND}
    />
  );
}
