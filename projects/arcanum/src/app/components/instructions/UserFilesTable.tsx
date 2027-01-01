import type { ReactNode } from 'react';
import type { InstructionFile, InstructionFindingKind, InstructionsReport, InstructionTool } from '../../api/client';
import { DataTable, type DataColumn } from '../../skins/primitives/DataTable';
import { FileName, FindingSummary, Nothing, ToolBadges } from './cells';
import { IgnoredToggle, readerLoads } from './IgnoredSection';
import { ignoredUserFiles, loadsLabel, toolsWithoutUserFiles, userFileRows, type FileRow } from './instructionRows';
import { TABLE_CLASS, Tokens } from './tableCells';
import { useSelectableRows } from './useSelectableRows';

export const USER_FILES_LABEL = 'Your instructions';
export const NO_USER_FILES = 'No instruction files of your own';
export const NO_FILES_OF_KIND = 'None of your files has this finding';
export const NO_USER_INSTRUCTIONS = 'No user instructions';

export interface UserFilesTableProps {
  report: InstructionsReport;
  kind: InstructionFindingKind | null;
  selected: string | null;
  onSelect: (id: string) => void;
  onOpenFile: (id: string) => void;
  /** Whether the files the active tool ignores are listed. */
  ignoredOpen: boolean;
  onToggleIgnored: () => void;
}

/** A tool that is set up with no file of the user's; it is not selectable. */
interface NoFileRow {
  tool: InstructionTool;
  dir: string;
}

/** The row that heads the files the active tool ignores, and shows them. */
interface ToggleRow {
  toggle: ReactNode;
}

/** A file only the other tool reads: listed dimmed, with no findings. */
interface IgnoredRow extends FileRow {
  activeTool: InstructionTool;
}

type Row = FileRow | NoFileRow | ToggleRow | IgnoredRow;
type ColumnRow = Exclude<Row, ToggleRow>;

/** The toggle row spans the table, so the columns never draw it. */
const inColumns = (cell: (row: ColumnRow) => ReactNode) => (row: Row) => ('toggle' in row ? null : cell(row));

const isIgnoredRow = (row: Row): row is IgnoredRow => 'activeTool' in row;

const MUTED = 'text-[var(--arc-text-muted)]';

/** The directory the file is in, and the one it links to. */
function place({ dir, linkTarget }: InstructionFile): string {
  if (!linkTarget) return dir;
  return `${dir} · link to ${linkTarget.slice(0, linkTarget.lastIndexOf('/')) || '/'}`;
}

function FileCell({ name, sub }: Readonly<{ name: ReactNode; sub: string }>) {
  return (
    <span className="block min-w-0">
      <span className="flex min-w-0">{name}</span>
      <span className="block truncate text-[11.5px] font-normal text-[var(--arc-text-muted)]">{sub}</span>
    </span>
  );
}

function fileCell(row: ColumnRow, onOpenFile: (id: string) => void) {
  if (!('file' in row)) {
    return <FileCell name={<span className={`truncate ${MUTED}`}>{NO_USER_INSTRUCTIONS}</span>} sub={row.dir} />;
  }
  const { file } = row;
  const name = <FileName name={file.name} id={file.id} onOpenFile={onOpenFile} muted={isIgnoredRow(row)} />;
  return <FileCell name={name} sub={place(file)} />;
}

function loadsCell(row: ColumnRow) {
  if (!('file' in row)) return <Nothing />;
  if (!isIgnoredRow(row)) return loadsLabel(row.file);
  return <span className={MUTED}>{readerLoads(row.file, row.activeTool)}</span>;
}

function tokensCell(row: ColumnRow) {
  if (!('file' in row)) return <Nothing />;
  return (
    <span className={isIgnoredRow(row) ? MUTED : undefined}>
      <Tokens tokens={row.file.tokens} />
    </span>
  );
}

const title = (row: Row) => {
  if ('toggle' in row) return undefined;
  return 'file' in row ? [`${row.file.dir}/${row.file.name}`, row.file.linkTarget].filter(Boolean).join(' → ') : row.dir;
};

const columns = (onOpenFile: (id: string) => void): DataColumn<Row>[] => [
  {
    id: 'tool',
    width: '6%',
    header: <span className="sr-only">Tool</span>,
    cell: inColumns((row) => <ToolBadges tools={'file' in row ? row.file.tools : [row.tool]} muted={isIgnoredRow(row)} />),
  },
  { id: 'file', width: '40%', header: 'File', title, cell: inColumns((row) => fileCell(row, onOpenFile)) },
  { id: 'loads', width: '21%', header: 'Loads', cell: inColumns(loadsCell) },
  { id: 'tokens', width: '12%', header: 'Tokens', numeric: true, cell: inColumns(tokensCell) },
  {
    id: 'findings',
    width: '21%',
    header: 'Findings',
    cell: inColumns((row) => ('file' in row ? <FindingSummary findings={row.findings} /> : <Nothing />)),
  },
];

function rowId(row: Row) {
  if ('toggle' in row) return 'ignored-toggle';
  return 'file' in row ? row.file.id : `none-${row.tool}`;
}

/** The user's own instruction files, the ones with findings first. */
export function UserFilesTable({
  report,
  kind,
  selected,
  onSelect,
  onOpenFile,
  ignoredOpen,
  onToggleIgnored,
}: Readonly<UserFilesTableProps>) {
  const files = userFileRows(report, kind);
  const without = kind === null ? toolsWithoutUserFiles(report) : [];
  // A chosen kind leaves no section: an ignored file has no findings to show.
  const ignored = kind === null ? ignoredUserFiles(report) : [];
  const listed: IgnoredRow[] = ignoredOpen
    ? ignored.map((file) => ({ file, findings: [], activeTool: report.activeTool }))
    : [];
  const toggle = <IgnoredToggle tool={report.activeTool} files={ignored} open={ignoredOpen} onToggle={onToggleIgnored} />;
  const rows: Row[] = [
    ...files,
    ...without.map((tool) => ({ tool, dir: report.homes[tool].dir })),
    ...(ignored.length > 0 ? [{ toggle }, ...listed] : []),
  ];
  const rowProps = useSelectableRows([...files, ...listed].map(({ file }) => file.id), selected, onSelect);
  return (
    <DataTable
      className={TABLE_CLASS}
      label={USER_FILES_LABEL}
      columns={columns(onOpenFile)}
      rows={rows}
      rowKey={rowId}
      fullRow={(row) => ('toggle' in row ? row.toggle : undefined)}
      isSelected={(row) => rowId(row) === selected}
      rowProps={(row) => ('file' in row ? rowProps(row.file.id) : {})}
      empty={kind === null ? NO_USER_FILES : NO_FILES_OF_KIND}
    />
  );
}
