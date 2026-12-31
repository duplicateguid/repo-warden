import type { ReactNode } from 'react';
import type { InstructionFile, InstructionFindingKind, InstructionsReport, InstructionTool } from '../../api/client';
import { DataTable, type DataColumn } from '../../skins/primitives/DataTable';
import { FileName, FindingSummary, Nothing, ToolBadges } from './cells';
import { loadsLabel, toolsWithoutUserFiles, userFileRows, type FileRow } from './instructionRows';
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
}

/** A tool that is set up with no file of the user's; it is not selectable. */
interface NoFileRow {
  tool: InstructionTool;
  dir: string;
}

type Row = FileRow | NoFileRow;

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

const columns = (onOpenFile: (id: string) => void): DataColumn<Row>[] => [
  {
    id: 'tool',
    width: '6%',
    header: <span className="sr-only">Tool</span>,
    cell: (row) => <ToolBadges tools={'file' in row ? row.file.tools : [row.tool]} />,
  },
  {
    id: 'file',
    width: '40%',
    header: 'File',
    title: (row) => ('file' in row ? [`${row.file.dir}/${row.file.name}`, row.file.linkTarget].filter(Boolean).join(' → ') : row.dir),
    cell: (row) =>
      'file' in row ? (
        <FileCell name={<FileName name={row.file.name} id={row.file.id} onOpenFile={onOpenFile} />} sub={place(row.file)} />
      ) : (
        <FileCell name={<span className="truncate text-[var(--arc-text-muted)]">{NO_USER_INSTRUCTIONS}</span>} sub={row.dir} />
      ),
  },
  { id: 'loads', width: '21%', header: 'Loads', cell: (row) => ('file' in row ? loadsLabel(row.file) : <Nothing />) },
  {
    id: 'tokens',
    width: '12%',
    header: 'Tokens',
    numeric: true,
    cell: (row) => ('file' in row ? <Tokens tokens={row.file.tokens} /> : <Nothing />),
  },
  {
    id: 'findings',
    width: '21%',
    header: 'Findings',
    cell: (row) => ('file' in row ? <FindingSummary findings={row.findings} /> : <Nothing />),
  },
];

const rowId = (row: Row) => ('file' in row ? row.file.id : `none-${row.tool}`);

/** The user's own instruction files, the ones with findings first. */
export function UserFilesTable({ report, kind, selected, onSelect, onOpenFile }: Readonly<UserFilesTableProps>) {
  const files = userFileRows(report, kind);
  const without = kind === null ? toolsWithoutUserFiles(report) : [];
  const rows: Row[] = [...files, ...without.map((tool) => ({ tool, dir: report.homes[tool].dir }))];
  const rowProps = useSelectableRows(files.map(({ file }) => file.id), selected, onSelect);
  return (
    <DataTable
      className={TABLE_CLASS}
      label={USER_FILES_LABEL}
      columns={columns(onOpenFile)}
      rows={rows}
      rowKey={rowId}
      isSelected={(row) => rowId(row) === selected}
      rowProps={(row) => ('file' in row ? rowProps(row.file.id) : {})}
      empty={kind === null ? NO_USER_FILES : NO_FILES_OF_KIND}
    />
  );
}
